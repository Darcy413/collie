package collie

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSSESuperWorkersAndPinnedDeltaContract verifies incremental SSE delta
// handling for workers (workers_unchanged + workers_patch) and pinned
// (pinned_unchanged):
//   - marshalSuperViewWithSlim produces fullJSON byte-for-byte identical to
//     json.Marshal(sv) across nil, empty ([]), and non-empty Pinned & Workers;
//   - GET /api/super always emits full pinned & workers without *_unchanged/patch;
//   - SSE Frame 1 (initial connect) emits full pinned & workers;
//   - SSE frame with unchanged workers & pinned emits pinned_unchanged:true &
//     workers_unchanged:true and omits both raw arrays;
//   - SSE frame where 1 of N workers updates status/note emits workers_unchanged:true
//   - compact 1-item workers_patch and pinned_unchanged:true;
//   - Adding/removing a worker or modifying/clearing pinned emits full arrays with
//     corresponding *_unchanged=false so clients never hold stale state;
//   - ?super_etag dedup reconnect cleanly transitions into incremental deltas.
func TestSSESuperWorkersAndPinnedDeltaContract(t *testing.T) {
	t.Parallel()

	// 1) Byte-for-byte fullJSON fidelity across nil, empty, and non-empty slices.
	for _, tc := range []struct {
		name    string
		pinned  []PinnedItem
		workers []*Worker
		entries []*Entry
	}{
		{"all_nil", nil, nil, nil},
		{"all_empty", []PinnedItem{}, []*Worker{}, []*Entry{}},
		{
			"non_empty",
			[]PinnedItem{{ID: "e1", Summary: "pin 1", Role: "collie", Topic: "t1"}},
			[]*Worker{{Name: "wk-1", Status: workerStatusWorking, Topic: "t1"}},
			[]*Entry{{ID: "e1", Role: "collie", Thread: mainThread, Text: "hello"}},
		},
		{
			"mixed_empty_pinned",
			[]PinnedItem{},
			[]*Worker{{Name: "wk-1", Status: workerStatusIdle}},
			[]*Entry{{ID: "e1", Role: "user", Thread: mainThread, Text: "hi"}},
		},
	} {
		sv := superView{
			Router:  routerView{Status: "idle"},
			Pending: []PendingItem{},
			Pinned:  tc.pinned,
			Workers: tc.workers,
			Entries: tc.entries,
		}
		want, err := json.Marshal(sv)
		if err != nil {
			t.Fatalf("%s json.Marshal: %v", tc.name, err)
		}
		got, _, _, _, err := marshalSuperViewWithSlim(sv, nil, nil, "")
		if err != nil {
			t.Fatalf("%s marshalSuperViewWithSlim: %v", tc.name, err)
		}
		if !bytes.Equal(got.fullJSON, want) {
			t.Fatalf("%s fullJSON mismatch:\n got=%s\nwant=%s", tc.name, string(got.fullJSON), string(want))
		}
		if (len(tc.pinned) > 0) != (got.hashes.pinned != "") {
			t.Fatalf("%s unexpected pinned hash %q for len=%d", tc.name, got.hashes.pinned, len(tc.pinned))
		}
		if (len(tc.workers) > 0) != (got.hashes.workers != "") {
			t.Fatalf("%s unexpected workers hash %q for len=%d", tc.name, got.hashes.workers, len(tc.workers))
		}
	}

	// 2) End-to-end SSE stream with realistic workers + pinned + ended_worker_index.
	home := t.TempDir()
	dataDir := filepath.Join(home, ".collie")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	srv := &Server{token: "tok", home: home, dataDir: dataDir}
	sp, err := newSuper(srv, dataDir)
	if err != nil {
		t.Fatalf("newSuper: %v", err)
	}
	t.Cleanup(func() {
		sp.closeReadDB()
		_ = sp.db.Close()
	})
	srv.sup = sp

	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	now := time.Now().UTC().Truncate(time.Second)
	sp.mu.Lock()
	for i := 0; i < 30; i++ {
		e := sp.addEntryLocked("collie", mainThread, fmt.Sprintf("Pinned summary %02d: %s", i, strings.Repeat("details ", 20)), "", "")
		e.Topic = fmt.Sprintf("wp-topic-%02d", i%6)
		e.At = now.Add(-time.Duration(30-i) * time.Minute)
		sp.st.Pinned = append(sp.st.Pinned, e.ID)
	}
	for i := 0; i < 16; i++ {
		name := fmt.Sprintf("wk-live-%02d", i)
		sp.st.Workers[name] = &Worker{
			Name: name, Label: fmt.Sprintf("Worker %02d", i), Kind: "codex",
			PaneID: fmt.Sprintf("w1:p%d", i+1), Status: workerStatusIdle,
			Thread: mainThread, Topic: fmt.Sprintf("wp-topic-%02d", i%6),
			Task:      strings.Repeat("synthetic task prompt payload ", 60),
			CreatedAt: now.Add(-time.Duration(20+i) * time.Minute),
		}
	}
	for i := 0; i < 40; i++ {
		name := fmt.Sprintf("wk-arch-%02d", i)
		created := now.Add(-time.Duration(2*60+i) * time.Minute)
		ended := created.Add(5 * time.Minute)
		sp.st.Workers[name] = &Worker{
			Name: name, Label: fmt.Sprintf("Archive %02d", i), Kind: "claude",
			Status: "done", Ended: true, EndedAt: ended, CreatedAt: created,
			Thread: mainThread, Topic: fmt.Sprintf("wp-topic-%02d", i%6),
		}
	}
	sp.changedLocked()
	sp.mu.Unlock()
	if err := sp.flushErr(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	// REST GET /api/super must always return full workers + pinned without *_unchanged/patch.
	reqHTTP := httptest.NewRequest(http.MethodGet, "/api/super", nil)
	reqHTTP.Header.Set("Authorization", "Bearer tok")
	recHTTP := httptest.NewRecorder()
	srv.Routes().ServeHTTP(recHTTP, reqHTTP)
	if recHTTP.Code != http.StatusOK {
		t.Fatalf("GET /api/super status=%d", recHTTP.Code)
	}
	var httpView superView
	if err := json.Unmarshal(recHTTP.Body.Bytes(), &httpView); err != nil {
		t.Fatalf("decode GET /api/super: %v", err)
	}
	if httpView.PinnedUnchanged || httpView.WorkersUnchanged || len(httpView.WorkersPatch) > 0 {
		t.Fatalf("GET /api/super must not emit *_unchanged or workers_patch")
	}
	if len(httpView.Pinned) != 30 || len(httpView.Workers) != 31 {
		t.Fatalf("GET /api/super expected 30 pinned and 31 workers, got pinned=%d workers=%d",
			len(httpView.Pinned), len(httpView.Workers))
	}

	bc := srv.broadcaster()
	bc.coalesceInterval = -1
	frames, cancel := startSSETestReader(t, ts.URL+"/api/super/events", "tok")
	defer cancel()

	// Frame 1 (initial): full pinned + workers + entries + topics + ended_worker_index
	f1 := waitSSEFrame(t, frames, 3*time.Second, func(f sseFrame) bool { return f.event == "super" }, "initial full frame")
	var v1 superView
	if err := json.Unmarshal([]byte(f1.data), &v1); err != nil {
		t.Fatalf("unmarshal f1: %v", err)
	}
	if v1.PinnedUnchanged || v1.WorkersUnchanged || len(v1.Pinned) != 30 || len(v1.Workers) != 31 {
		t.Fatalf("f1 expected full pinned(30) & workers(31), got pinned=%v(%d) workers=%v(%d)",
			v1.PinnedUnchanged, len(v1.Pinned), v1.WorkersUnchanged, len(v1.Workers))
	}

	// Frame 2: read cursor change only -> ALL heavy slices unchanged (including pinned & workers!)
	sp.mu.Lock()
	sp.st.LastReadEntryID = "e5"
	sp.changedLocked()
	sp.mu.Unlock()
	f2 := waitSSEFrame(t, frames, 3*time.Second, func(f sseFrame) bool {
		return f.event == "super" && strings.Contains(f.data, `"last_read_entry_id":"e5"`)
	}, "read-cursor all-unchanged slim frame")
	var v2 superView
	if err := json.Unmarshal([]byte(f2.data), &v2); err != nil {
		t.Fatalf("unmarshal f2: %v", err)
	}
	if !v2.PinnedUnchanged || !v2.WorkersUnchanged || !v2.EntriesUnchanged || !v2.EndedWorkerIndexUnchanged {
		t.Fatalf("f2 expected pinned/workers/entries/ended unchanged=true, got pinned=%v workers=%v entries=%v ended=%v",
			v2.PinnedUnchanged, v2.WorkersUnchanged, v2.EntriesUnchanged, v2.EndedWorkerIndexUnchanged)
	}
	if len(v2.Pinned) != 0 || len(v2.Workers) != 0 || len(v2.WorkersPatch) != 0 {
		t.Fatalf("f2 expected empty raw slices, got pinned=%d workers=%d patch=%d",
			len(v2.Pinned), len(v2.Workers), len(v2.WorkersPatch))
	}
	var raw2 map[string]json.RawMessage
	if err := json.Unmarshal([]byte(f2.data), &raw2); err != nil {
		t.Fatalf("unmarshal f2 map: %v", err)
	}
	if _, has := raw2["pinned"]; has {
		t.Fatalf("f2 slim frame must omit top-level pinned field")
	}
	if _, has := raw2["workers"]; has {
		t.Fatalf("f2 slim frame must omit top-level workers field")
	}

	// Frame 3: single active worker updates Note -> workers_unchanged:true + 1-item workers_patch!
	sp.mu.Lock()
	sp.st.Workers["wk-live-00"].Note = "checkpoint-alpha-1222"
	sp.changedLocked()
	sp.mu.Unlock()
	f3 := waitSSEFrame(t, frames, 3*time.Second, func(f sseFrame) bool {
		return f.event == "super" && strings.Contains(f.data, "checkpoint-alpha-1222")
	}, "single-worker patch frame")
	var v3 superView
	if err := json.Unmarshal([]byte(f3.data), &v3); err != nil {
		t.Fatalf("unmarshal f3: %v", err)
	}
	if !v3.PinnedUnchanged || !v3.WorkersUnchanged || len(v3.WorkersPatch) != 1 || v3.WorkersPatch[0].Name != "wk-live-00" {
		t.Fatalf("f3 expected pinned_unchanged=true, workers_unchanged=true, workers_patch=[wk-live-00], got pinned=%v workers=%v patch=%d",
			v3.PinnedUnchanged, v3.WorkersUnchanged, len(v3.WorkersPatch))
	}
	var raw3 map[string]json.RawMessage
	if err := json.Unmarshal([]byte(f3.data), &raw3); err != nil {
		t.Fatalf("unmarshal f3 map: %v", err)
	}
	if _, has := raw3["workers"]; has {
		t.Fatalf("f3 patch frame must omit top-level workers array")
	}
	if _, has := raw3["pinned"]; has {
		t.Fatalf("f3 patch frame must omit top-level pinned array")
	}

	// Frame 4: ?super_etag dedup reconnect skips initial push and emits workers_patch on next mutation
	dedupFrames, dedupCancel := startSSETestReader(t, ts.URL+"/api/super/events?super_etag="+f3.id, "tok")
	defer dedupCancel()
	select {
	case unexpected := <-dedupFrames:
		t.Fatalf("expected matching ?super_etag to skip initial push, got %s", unexpected.event)
	case <-time.After(100 * time.Millisecond):
	}
	sp.mu.Lock()
	sp.st.Workers["wk-live-01"].Note = "checkpoint-beta-1222"
	sp.changedLocked()
	sp.mu.Unlock()
	f4 := waitSSEFrame(t, dedupFrames, 3*time.Second, func(f sseFrame) bool {
		return f.event == "super" && strings.Contains(f.data, "checkpoint-beta-1222")
	}, "post-dedup workers_patch frame")
	var v4 superView
	if err := json.Unmarshal([]byte(f4.data), &v4); err != nil {
		t.Fatalf("unmarshal f4: %v", err)
	}
	if !v4.PinnedUnchanged || !v4.WorkersUnchanged || len(v4.WorkersPatch) != 1 || v4.WorkersPatch[0].Name != "wk-live-01" {
		t.Fatalf("f4 post-dedup expected workers_patch=[wk-live-01], got pinned=%v workers=%v patch=%d",
			v4.PinnedUnchanged, v4.WorkersUnchanged, len(v4.WorkersPatch))
	}

	// Frame 5: clearing all pinned items -> MUST emit `"pinned":[]` with pinned_unchanged=false
	sp.mu.Lock()
	sp.st.Pinned = nil
	sp.changedLocked()
	sp.mu.Unlock()
	f5 := waitSSEFrame(t, frames, 3*time.Second, func(f sseFrame) bool {
		return f.event == "super" && strings.Contains(f.data, `"pinned":[]`)
	}, "cleared pinned frame")
	var v5 superView
	if err := json.Unmarshal([]byte(f5.data), &v5); err != nil {
		t.Fatalf("unmarshal f5: %v", err)
	}
	if v5.PinnedUnchanged || len(v5.Pinned) != 0 || !v5.WorkersUnchanged {
		t.Fatalf("f5 expected pinned_unchanged=false len=0 and workers_unchanged=true, got pinned=%v(%d) workers=%v",
			v5.PinnedUnchanged, len(v5.Pinned), v5.WorkersUnchanged)
	}

	// Frame 6: spawning a new worker changes count -> MUST emit full workers with workers_unchanged=false
	sp.mu.Lock()
	sp.st.Workers["wk-live-new"] = &Worker{
		Name: "wk-live-new", Label: "New Worker", Kind: "codex",
		Status: workerStatusWorking, Thread: mainThread, CreatedAt: now.Add(time.Minute),
	}
	sp.changedLocked()
	sp.mu.Unlock()
	f6 := waitSSEFrame(t, frames, 3*time.Second, func(f sseFrame) bool {
		return f.event == "super" && strings.Contains(f.data, "wk-live-new")
	}, "new worker full list frame")
	var v6 superView
	if err := json.Unmarshal([]byte(f6.data), &v6); err != nil {
		t.Fatalf("unmarshal f6: %v", err)
	}
	if v6.WorkersUnchanged || len(v6.WorkersPatch) != 0 || len(v6.Workers) != 32 {
		t.Fatalf("f6 expected full 32 workers & workers_unchanged=false, got unchanged=%v patch=%d len=%d",
			v6.WorkersUnchanged, len(v6.WorkersPatch), len(v6.Workers))
	}

	gzSize := func(s string) int {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, _ = zw.Write([]byte(s))
		_ = zw.Close()
		return buf.Len()
	}
	t.Logf("SSE workers+pinned delta: f1(full)=%d B (%d gz) -> f2(all_unchanged)=%d B (%d gz, -%.1f%% raw) -> f3(1-worker patch)=%d B (%d gz, -%.1f%% raw)",
		len(f1.data), gzSize(f1.data),
		len(f2.data), gzSize(f2.data), 100*float64(len(f1.data)-len(f2.data))/float64(len(f1.data)),
		len(f3.data), gzSize(f3.data), 100*float64(len(f1.data)-len(f3.data))/float64(len(f1.data)))
}
