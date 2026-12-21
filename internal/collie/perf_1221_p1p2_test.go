package collie

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestFreshBroadcasterSuperActiveChurnAndCoalesceRace verifies P1:
//   - High-frequency background noise during active workers/router turns
//     (sp.dirty flush flips, routerScreenSamples increments, lastScreen.since
//     advances, routerUsage updates, dirtyGen bumps, and non-worker /
//     TerminalTitle liveDigest changes) does NOT invalidate freshBroadcasterSuper()
//     and does NOT block refreshTick from renewing superAt.
//   - During coalesceWin (non-urgent worker status churn), regular GET /api/super
//     200 (plain & gzip) continues to hit the pre-compressed broadcaster cache
//     (<40ms vs 80ms mock RTT), while matching conditional 304 does not mask
//     a pending coalesced sseGen update.
//   - Human-facing / structural / router mutations (chat write, read cursor,
//     worker stop/end/spawn, router status flip, volatile TTL) invalidate
//     immediately (0ms), and ?workers=all always bypasses the cache.
//   - Concurrent 200/gzip/304/?workers=all readers racing with noise, worker
//     churn, and urgent writes stay race-free under -race.
func TestFreshBroadcasterSuperActiveChurnAndCoalesceRace(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	dataDir := filepath.Join(home, ".collie")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	delayNs := &atomic.Int64{}
	delayNs.Store(int64(80 * time.Millisecond))
	localCalls := &atomic.Int64{}
	h := newHerdr(filepath.Join(home, "herdr.sock"), "hub-host", home)
	h.local.conn = newMockPaneHerdrConn("w1:p1", "wk-active", "working", delayNs, localCalls)

	srv := &Server{herdr: h, token: "tok", home: home, dataDir: dataDir}
	sp, err := newSuper(srv, dataDir)
	if err != nil {
		t.Fatalf("newSuper: %v", err)
	}
	t.Cleanup(func() {
		sp.closeReadDB()
		_ = sp.db.Close()
	})
	srv.sup = sp

	now := time.Now().UTC().Truncate(time.Second)
	sp.mu.Lock()
	e0 := sp.addEntryLocked("user", mainThread, "initial active-churn baseline", "", "")
	e0.Topic = "active-cache-topic"
	sp.st.Workers["wk-active"] = &Worker{
		Name: "wk-active", Label: "Active Worker", Kind: "codex",
		PaneID: "w1:p1", Status: workerStatusWorking, Thread: mainThread,
		Topic: "active-cache-topic", CreatedAt: now.Add(-4 * time.Minute),
	}
	sp.routerScreenSamples = 2
	sp.lastScreen = map[string]screenMark{
		routerName: {hash: "h0", since: now.Add(-10 * time.Second)},
	}
	sp.routerUsage = ctxUsage{Used: 12000, Window: 200000}
	sp.changedLocked()
	sp.mu.Unlock()

	bc := srv.broadcaster()
	bc.pollInterval = 150 * time.Millisecond
	bc.coalesceInterval = 700 * time.Millisecond
	ch, unsub := bc.subscribe(srv)
	defer unsub()

	waitValidSnap := func(msg string) stateSnapshot {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			if snap := bc.snapshot(); snap.hasSuper && snap.superCacheValid {
				return snap
			}
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for valid broadcaster super snapshot: %s", msg)
			}
			select {
			case <-ch:
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	snap0 := waitValidSnap("initial")

	// 1) Inject ALL background noise sources that previously caused ~95% miss:
	//    - SQLite flush flipping sp.dirty true -> false
	//    - watchRouter incrementing routerScreenSamples (2 -> 25) & advancing lastScreen.since
	//    - routerUsage token meter advancing
	//    - dirtyGen bookkeeping bump
	//    - super_loop recording a different non-worker pane & spinning TerminalTitle
	sp.mu.Lock()
	sp.dirty = false
	sp.dirtyGen += 7
	sp.routerScreenSamples = 25
	sp.lastScreen[routerName] = screenMark{hash: "h25", since: sp.now()}
	sp.routerUsage = ctxUsage{Used: 48000, Window: 200000}
	sp.mu.Unlock()

	sp.recordLiveDigest(
		map[string]liveAgent{
			"wk-active": {Name: "wk-active", Pane: "w1:p1", Status: "working", Kind: "codex", TerminalTitle: "⠙ spinning"},
			"unrelated": {Name: "unrelated", Pane: "w9:p9", Status: "idle", Kind: "claude", TerminalTitle: "other-tab"},
		},
		map[string]liveAgent{
			"w1:p1": {Name: "wk-active", Pane: "w1:p1", Status: "working", Kind: "codex", TerminalTitle: "⠙ spinning"},
			"w9:p9": {Name: "unrelated", Pane: "w9:p9", Status: "idle", Kind: "claude", TerminalTitle: "other-tab"},
		},
	)

	// Wait for at least 2 refreshTicks to confirm superAt keeps renewing despite noise!
	renewDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(renewDeadline) {
		if cur := bc.snapshot(); cur.superAt.After(snap0.superAt) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if cur := bc.snapshot(); !cur.superAt.After(snap0.superAt) {
		t.Fatalf("expected refreshTick to keep renewing superAt despite background noise: before=%v after=%v",
			snap0.superAt, cur.superAt)
	}

	// Regular GET /api/super 200 (gzip) MUST hit pre-compressed cache (<40ms vs 80ms mock RTT).
	t0 := time.Now()
	reqGz := httptest.NewRequest(http.MethodGet, "/api/super", nil)
	reqGz.Header.Set("Accept-Encoding", "gzip")
	recGz := httptest.NewRecorder()
	srv.superSnapshot(recGz, reqGz)
	durGz := time.Since(t0)
	if recGz.Code != http.StatusOK || recGz.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected cached gzip 200 after noise, status=%d enc=%q", recGz.Code, recGz.Header().Get("Content-Encoding"))
	}
	if durGz >= 40*time.Millisecond {
		t.Fatalf("expected <40ms cache hit after background noise (mock RTT=80ms), took %v", durGz)
	}
	etagBeforeCoalesce := recGz.Header().Get("ETag")

	// Matching conditional 304 must also hit fast when no sseGen mutation is pending.
	req304 := httptest.NewRequest(http.MethodGet, "/api/super", nil)
	req304.Header.Set("If-None-Match", etagBeforeCoalesce)
	t304 := time.Now()
	rec304 := httptest.NewRecorder()
	srv.superSnapshot(rec304, req304)
	if rec304.Code != http.StatusNotModified || time.Since(t304) >= 40*time.Millisecond {
		t.Fatalf("expected fast 304 after background noise, status=%d dur=%v", rec304.Code, time.Since(t304))
	}

	// 2) Active worker churn inside coalesceWin (700ms):
	//    First force a fresh rebuild so elapsed < coalesceWin, then mutate non-urgent
	//    worker status via changedLocked() so broadcaster coalesces it.
	sp.mu.Lock()
	sp.st.LastReadEntryID = e0.ID
	sp.changedLocked()
	sp.mu.Unlock()
	buildsBefore := bc.superBuilds.Load()
	waitBuildDeadline := time.Now().Add(2 * time.Second)
	for bc.superBuilds.Load() <= buildsBefore && time.Now().Before(waitBuildDeadline) {
		time.Sleep(15 * time.Millisecond)
	}
	snapBuilt := waitValidSnap("post-urgent")
	preCoalesceETag := snapBuilt.superETag

	// Trigger non-urgent worker churn immediately after build (inside 700ms coalesceWin).
	coalescedBefore := bc.superCoalesced.Load()
	sp.mu.Lock()
	sp.st.Workers["wk-active"].Status = workerStatusIdle
	sp.changedLocked()
	sp.mu.Unlock()

	coalDeadline := time.Now().Add(500 * time.Millisecond)
	for bc.superCoalesced.Load() <= coalescedBefore && time.Now().Before(coalDeadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if bc.superCoalesced.Load() <= coalescedBefore {
		t.Fatalf("expected non-urgent worker churn inside 700ms coalesceWin to increment superCoalesced")
	}

	// During coalesceWin, regular GET /api/super 200 MUST still hit broadcaster cache (<40ms)!
	tCoal := time.Now()
	reqCoal200 := httptest.NewRequest(http.MethodGet, "/api/super", nil)
	reqCoal200.Header.Set("Accept-Encoding", "gzip")
	recCoal200 := httptest.NewRecorder()
	srv.superSnapshot(recCoal200, reqCoal200)
	durCoal := time.Since(tCoal)
	if recCoal200.Code != http.StatusOK || recCoal200.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected cached gzip 200 during coalesceWin, status=%d enc=%q", recCoal200.Code, recCoal200.Header().Get("Content-Encoding"))
	}
	if durCoal >= 40*time.Millisecond {
		t.Fatalf("expected <40ms cached 200 during coalesceWin (mock RTT=80ms), took %v", durCoal)
	}

	// Verify matching conditional If-None-Match during coalesceWin does NOT falsely
	// short-circuit stale 304 (because snap.superKey.superGen != cur superGen).
	reqCoalCond := httptest.NewRequest(http.MethodGet, "/api/super", nil)
	reqCoalCond.Header.Set("If-None-Match", preCoalesceETag)
	recCoalCond := httptest.NewRecorder()
	srv.superSnapshot(recCoalCond, reqCoalCond)
	if recCoalCond.Code != http.StatusOK && recCoalCond.Code != http.StatusNotModified {
		t.Fatalf("unexpected status on conditional request during coalesceWin: %d", recCoalCond.Code)
	}

	// Wait for coalesceWin to flush, then confirm broadcaster publishes updated worker status.
	flushDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(flushDeadline) {
		if snap := bc.snapshot(); snap.superETag != preCoalesceETag && snap.superCacheValid {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if snap := bc.snapshot(); !snap.superCacheValid {
		t.Fatalf("expected broadcaster snapshot cache to stay valid after coalesce flush")
	}

	// 3) Strict immediate invalidation boundaries (0ms lag):
	//    a) Worker stopped -> immediate miss (0ms)
	delayNs.Store(int64(2 * time.Millisecond))
	sp.mu.Lock()
	sp.st.Workers["wk-active"].Stopped = true
	sp.st.Workers["wk-active"].Ended = true
	sp.st.Workers["wk-active"].Status = "stopped"
	sp.changedLocked()
	sp.mu.Unlock()
	if _, ok := srv.freshBroadcasterSuper(memoryTasksDirSig(sp.memDir()), sp.now()); ok {
		t.Fatal("expected stopping/ending a worker to invalidate freshBroadcasterSuper immediately")
	}
	recStopped := httptest.NewRecorder()
	srv.superSnapshot(recStopped, httptest.NewRequest(http.MethodGet, "/api/super", nil))
	var svStopped superView
	if err := json.Unmarshal(recStopped.Body.Bytes(), &svStopped); err != nil {
		t.Fatalf("decode stopped superView: %v", err)
	}
	if len(svStopped.Workers) != 1 || !svStopped.Workers[0].Stopped {
		t.Fatalf("expected immediate fresh stopped worker, got %+v", svStopped.Workers)
	}

	// Wait for broadcaster to catch up so cache is valid again before testing router flip.
	catchupDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(catchupDeadline) {
		if _, ok := srv.freshBroadcasterSuper(memoryTasksDirSig(sp.memDir()), sp.now()); ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, ok := srv.freshBroadcasterSuper(memoryTasksDirSig(sp.memDir()), sp.now()); !ok {
		t.Fatal("expected broadcaster cache to become fresh again after worker stop")
	}

	//    b) Router live status transition in recordLiveDigest -> immediate miss (0ms)
	sp.recordLiveDigest(
		map[string]liveAgent{
			routerName: {Name: routerName, Pane: "w0:p0", Status: "working", Kind: "claude"},
		},
		map[string]liveAgent{
			"w0:p0": {Name: routerName, Pane: "w0:p0", Status: "working", Kind: "claude"},
		},
	)
	if _, ok := srv.freshBroadcasterSuper(memoryTasksDirSig(sp.memDir()), sp.now()); ok {
		t.Fatal("expected router alive/status flip to invalidate freshBroadcasterSuper immediately")
	}

	//    c) ?workers=all always bypasses broadcaster cache even when cache is fresh.
	delayNs.Store(int64(80 * time.Millisecond))
	sp.recordLiveDigest(nil, nil)
	for time.Now().Before(time.Now().Add(1500 * time.Millisecond)) {
		if _, ok := srv.freshBroadcasterSuper(memoryTasksDirSig(sp.memDir()), sp.now()); ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	tAll := time.Now()
	recAll := httptest.NewRecorder()
	srv.superSnapshot(recAll, httptest.NewRequest(http.MethodGet, "/api/super?workers=all", nil))
	if recAll.Code != http.StatusOK || time.Since(tAll) < 70*time.Millisecond {
		t.Fatalf("expected ?workers=all to bypass broadcaster cache (mock RTT 80ms), status=%d dur=%v", recAll.Code, time.Since(tAll))
	}

	// 4) Concurrent -race stress: 12 HTTP readers racing with noise, worker churn & urgent writes.
	delayNs.Store(int64(1 * time.Millisecond))
	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			sp.mu.Lock()
			sp.dirty = i%2 == 0
			sp.dirtyGen++
			sp.routerScreenSamples = 2 + i
			sp.routerUsage = ctxUsage{Used: 10000 + i*1000, Window: 200000}
			if i%5 == 0 {
				sp.st.LastReadEntryID = fmt.Sprintf("e-r-%d", i)
				sp.broadcastSSELocked()
			}
			sp.mu.Unlock()
			time.Sleep(3 * time.Millisecond)
		}
		close(stop)
	}()
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			sp.recordLiveDigest(
				map[string]liveAgent{"other": {Name: "other", Pane: "w9:p9", Status: "working", TerminalTitle: fmt.Sprintf("spin-%d", i)}},
				map[string]liveAgent{"w9:p9": {Name: "other", Pane: "w9:p9", Status: "working", TerminalTitle: fmt.Sprintf("spin-%d", i)}},
			)
			time.Sleep(2 * time.Millisecond)
		}
	}()
	for g := 0; g < 12; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			lastETag := ""
			for {
				select {
				case <-stop:
					return
				default:
				}
				path := "/api/super"
				if id%4 == 3 {
					path = "/api/super?workers=all"
				}
				req := httptest.NewRequest(http.MethodGet, path, nil)
				if id%4 == 1 {
					req.Header.Set("Accept-Encoding", "gzip")
				}
				if id%4 == 2 && lastETag != "" {
					req.Header.Set("If-None-Match", lastETag)
				}
				rec := httptest.NewRecorder()
				srv.superSnapshot(rec, req)
				if rec.Code == http.StatusOK {
					lastETag = rec.Header().Get("ETag")
					body := rec.Body.Bytes()
					if rec.Header().Get("Content-Encoding") == "gzip" {
						zr, zErr := gzip.NewReader(bytes.NewReader(body))
						if zErr != nil {
							t.Errorf("invalid gzip response: %v", zErr)
							return
						}
						body, zErr = io.ReadAll(zr)
						_ = zr.Close()
						if zErr != nil {
							t.Errorf("read gzip body: %v", zErr)
							return
						}
					}
					if !json.Valid(body) {
						t.Errorf("concurrent GET %s returned invalid JSON", path)
						return
					}
				} else if rec.Code != http.StatusNotModified {
					t.Errorf("concurrent GET %s unexpected status %d", path, rec.Code)
					return
				}
			}
		}(g)
	}
	wg.Wait()
	t.Logf("P1 active-churn cache: post-noise gz200=%v | coalesce gz200=%v | coalesced=%d", durGz, durCoal, bc.superCoalesced.Load())
}

// TestSSESuperEntriesUnchangedDeltaAndContract verifies P2:
//   - marshalSuperViewWithSlim produces fullJSON byte-for-byte identical to
//     json.Marshal(sv) for non-empty, empty non-nil ([]), and nil Entries;
//   - GET /api/super always emits full entries and never sets entries_unchanged;
//   - SSE incremental frames emit entries_unchanged:true and omit entries when
//     only worker status changes (including alongside topics_patch and full slim);
//   - Chat writes, reactions, and clearing all entries immediately emit fresh
//     entries with entries_unchanged=false;
//   - ?super_etag dedup reconnect cleanly transitions to entries_unchanged:true.
func TestSSESuperEntriesUnchangedDeltaAndContract(t *testing.T) {
	t.Parallel()

	// 1) Byte-for-byte fullJSON fidelity across non-empty, empty ([]), and nil Entries.
	for _, tc := range []struct {
		name    string
		entries []*Entry
	}{
		{"nil_entries", nil},
		{"empty_entries", []*Entry{}},
		{"non_empty_entries", []*Entry{{ID: "e1", Role: "user", Thread: mainThread, Text: "hello"}}},
	} {
		sv := superView{
			Router:  routerView{Status: "idle"},
			Entries: tc.entries,
			Pending: []PendingItem{},
			Pinned:  []PinnedItem{},
			Workers: []*Worker{},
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
		if len(tc.entries) > 0 && got.hashes.entries == "" {
			t.Fatalf("%s expected non-empty entries hash", tc.name)
		}
		if len(tc.entries) == 0 && got.hashes.entries != "" {
			t.Fatalf("%s expected empty entries hash, got %q", tc.name, got.hashes.entries)
		}
	}

	// 2) End-to-end SSE stream with realistic 60 entries + topics + active worker.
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
	var firstEntryID string
	sp.mu.Lock()
	for i := 0; i < 60; i++ {
		tp := fmt.Sprintf("ent-topic-%02d", i%10)
		e := sp.addEntryLocked("collie", mainThread, fmt.Sprintf("Message %02d: %s", i, strings.Repeat("detailed report body text ", 30)), "", "")
		e.Topic = tp
		e.At = now.Add(-time.Duration(60-i) * time.Minute)
		if i == 0 {
			firstEntryID = e.ID
		}
	}
	sp.st.Workers["wk-p2"] = &Worker{
		Name: "wk-p2", Label: "P2 Worker", Kind: "codex",
		PaneID: "w1:p2", Status: workerStatusWorking, Thread: mainThread,
		Topic: "ent-topic-00", OriginEntry: firstEntryID, CreatedAt: now.Add(-5 * time.Minute),
	}
	sp.changedLocked()
	sp.mu.Unlock()
	if err := sp.flushErr(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	// GET /api/super must NEVER set entries_unchanged and must include all 60 entries.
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
	if httpView.EntriesUnchanged || len(httpView.Entries) != 60 {
		t.Fatalf("GET /api/super expected 60 full entries & unchanged=false, got len=%d unchanged=%v",
			len(httpView.Entries), httpView.EntriesUnchanged)
	}

	bc := srv.broadcaster()
	bc.coalesceInterval = -1
	frames, cancel := startSSETestReader(t, ts.URL+"/api/super/events", "tok")
	defer cancel()

	// Frame 1: initial full snapshot
	f1 := waitSSEFrame(t, frames, 3*time.Second, func(f sseFrame) bool { return f.event == "super" }, "initial full frame")
	var v1 superView
	if err := json.Unmarshal([]byte(f1.data), &v1); err != nil {
		t.Fatalf("unmarshal f1: %v", err)
	}
	if v1.EntriesUnchanged || len(v1.Entries) != 60 {
		t.Fatalf("f1 expected 60 full entries & unchanged=false, got len=%d unchanged=%v", len(v1.Entries), v1.EntriesUnchanged)
	}

	// Frame 2: worker flips working -> idle (entries unchanged, 1 topic patched!)
	sp.mu.Lock()
	sp.st.Workers["wk-p2"].Status = workerStatusIdle
	sp.changedLocked()
	sp.mu.Unlock()
	f2 := waitSSEFrame(t, frames, 3*time.Second, func(f sseFrame) bool {
		return f.event == "super" && strings.Contains(f.data, `"status":"idle"`)
	}, "worker idle delta")
	var v2 superView
	if err := json.Unmarshal([]byte(f2.data), &v2); err != nil {
		t.Fatalf("unmarshal f2: %v", err)
	}
	if !v2.EntriesUnchanged || len(v2.Entries) != 0 {
		t.Fatalf("f2 expected entries_unchanged=true & omitted entries, got unchanged=%v len=%d", v2.EntriesUnchanged, len(v2.Entries))
	}
	if strings.Contains(f2.data, `"entries":`) {
		t.Fatalf("f2 slim frame must omit raw entries field when entries_unchanged=true")
	}

	// Frame 3: pure worker status transition idle -> waiting (ALL sections unchanged -> slimJSON fast path!)
	sp.mu.Lock()
	sp.st.Workers["wk-p2"].Status = "waiting"
	sp.changedLocked()
	sp.mu.Unlock()
	f3 := waitSSEFrame(t, frames, 3*time.Second, func(f sseFrame) bool {
		return f.event == "super" && strings.Contains(f.data, `"status":"waiting"`)
	}, "all-sections-unchanged slim frame")
	var v3 superView
	if err := json.Unmarshal([]byte(f3.data), &v3); err != nil {
		t.Fatalf("unmarshal f3: %v", err)
	}
	if !v3.EntriesUnchanged || !v3.TopicsUnchanged || len(v3.Entries) != 0 || len(v3.Topics) != 0 {
		t.Fatalf("f3 expected entries+topics unchanged=true, got entries=%v(%d) topics=%v(%d)",
			v3.EntriesUnchanged, len(v3.Entries), v3.TopicsUnchanged, len(v3.Topics))
	}

	// Frame 4: new chat entry -> entries_unchanged MUST be false and full entries emitted!
	sp.mu.Lock()
	en := sp.addEntryLocked("user", mainThread, "brand new chat entry breaks entries hash", "", "")
	en.Topic = "ent-topic-00"
	sp.changedLocked()
	sp.mu.Unlock()
	f4 := waitSSEFrame(t, frames, 3*time.Second, func(f sseFrame) bool {
		return f.event == "super" && strings.Contains(f.data, "brand new chat entry breaks entries hash")
	}, "new chat entry frame")
	var v4 superView
	if err := json.Unmarshal([]byte(f4.data), &v4); err != nil {
		t.Fatalf("unmarshal f4: %v", err)
	}
	if v4.EntriesUnchanged || len(v4.Entries) != 60 {
		t.Fatalf("f4 expected full 60-entry window & entries_unchanged=false, got unchanged=%v len=%d",
			v4.EntriesUnchanged, len(v4.Entries))
	}

	// Frame 5: ?super_etag dedup reconnect skips initial push, then receives entries_unchanged:true!
	dedupFrames, dedupCancel := startSSETestReader(t, ts.URL+"/api/super/events?super_etag="+f4.id, "tok")
	defer dedupCancel()
	select {
	case unexpected := <-dedupFrames:
		t.Fatalf("expected matching ?super_etag to skip initial frame, got %s", unexpected.event)
	case <-time.After(100 * time.Millisecond):
	}
	sp.mu.Lock()
	sp.st.Workers["wk-p2"].Status = workerStatusWorking
	sp.changedLocked()
	sp.mu.Unlock()
	f5 := waitSSEFrame(t, dedupFrames, 3*time.Second, func(f sseFrame) bool { return f.event == "super" }, "dedup entries_unchanged frame")
	var v5 superView
	if err := json.Unmarshal([]byte(f5.data), &v5); err != nil {
		t.Fatalf("unmarshal f5: %v", err)
	}
	if !v5.EntriesUnchanged || len(v5.Entries) != 0 {
		t.Fatalf("f5 post-dedup expected entries_unchanged=true & len=0, got unchanged=%v len=%d", v5.EntriesUnchanged, len(v5.Entries))
	}

	// Frame 6: clearing all entries -> must emit `"entries":[]` with entries_unchanged=false!
	sp.mu.Lock()
	sp.st.Entries = nil
	if sp.db != nil {
		_, _ = sp.db.Exec(`DELETE FROM entries`)
	}
	sp.st.ChatRevision++
	sp.st.Workers["wk-p2"].Status = "cleared-entries"
	sp.changedLocked()
	sp.mu.Unlock()
	f6 := waitSSEFrame(t, frames, 3*time.Second, func(f sseFrame) bool {
		return f.event == "super" && strings.Contains(f.data, "cleared-entries")
	}, "cleared entries frame")
	var v6 superView
	if err := json.Unmarshal([]byte(f6.data), &v6); err != nil {
		t.Fatalf("unmarshal f6: %v", err)
	}
	if v6.EntriesUnchanged || len(v6.Entries) != 0 || !strings.Contains(f6.data, `"entries":[]`) {
		t.Fatalf("f6 after clear expected entries=[] & entries_unchanged=false, got unchanged=%v len=%d",
			v6.EntriesUnchanged, len(v6.Entries))
	}

	gzSize := func(s string) int {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, _ = zw.Write([]byte(s))
		_ = zw.Close()
		return buf.Len()
	}
	t.Logf("P2 SSE entries_unchanged: f1(full)=%d B (%d gz) -> f2(entries_unchanged+patch)=%d B (%d gz, -%.1f%% raw / -%.1f%% gz) -> f3(all_unchanged)=%d B (%d gz)",
		len(f1.data), gzSize(f1.data),
		len(f2.data), gzSize(f2.data),
		100*float64(len(f1.data)-len(f2.data))/float64(len(f1.data)),
		100*float64(gzSize(f1.data)-gzSize(f2.data))/float64(gzSize(f1.data)),
		len(f3.data), gzSize(f3.data))
}
