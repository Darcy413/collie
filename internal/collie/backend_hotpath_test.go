package collie

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTopicConflictScanDecouplingAndIndexedTail(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "herd.db")
	db, err := openDB(dbPath)
	if err != nil {
		t.Fatalf("openDB: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	roDB, err := openReadOnlyDB(dbPath)
	if err != nil {
		t.Fatalf("openReadOnlyDB: %v", err)
	}
	t.Cleanup(func() { _ = roDB.Close() })

	st, err := loadState(db, dir)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	sp := &Super{
		s:    &Server{home: dir, dataDir: dir},
		db:   db,
		roDB: roDB,
		dir:  dir,
		st:   st,
		subs: map[chan struct{}]bool{},
	}
	sec, err := openSecretStore(dir)
	if err != nil {
		t.Fatalf("openSecretStore: %v", err)
	}
	sp.secrets = sec
	sp.integrations = newIntegrationManager(sp, db, sec)
	sp.feishu = newFeishuAdapter(sp, sp.integrations)
	sp.integrations.Register(sp.feishu)

	now := time.Now().Truncate(time.Second)
	sp.nowFn = func() time.Time { return now }

	// Seed an off-window tagged entry (>600 entries ago, still within 24h)
	// plus 600+ newer entries so it trims to SQLite.
	sp.mu.Lock()
	offWindow := sp.addEntryLocked("user", mainThread, "off-window topic seed", "", "")
	offWindow.At = now.Add(-6 * time.Hour)
	offWindow.Topic = "OffWindowTopic"

	for i := 0; i < 610; i++ {
		e := sp.addEntryLocked("collie", mainThread, fmt.Sprintf("filler-%d", i), "", "")
		e.At = now.Add(-5*time.Hour + time.Duration(i)*time.Second)
		if i%3 == 0 {
			e.Topic = fmt.Sprintf("OtherTopic-%03d", i%40)
		}
	}

	// Entries carrying "BuildOps": 3 Web UI entries + 1 Feishu entry in chat oc_alpha.
	for i := 0; i < 3; i++ {
		w := sp.addEntryLocked("collie", mainThread, fmt.Sprintf("web buildops %d", i), "", "")
		w.At = now.Add(-10*time.Minute + time.Duration(i)*time.Second)
		w.Topic = "BuildOps"
	}
	feishuAlpha := sp.addEntryLocked("user", mainThread, "feishu alpha buildops", "", "")
	feishuAlpha.At = now.Add(-5 * time.Minute)
	feishuAlpha.Topic = "BuildOps"
	feishuAlpha.Channel = feishuKind

	targetSameChat := sp.addEntryLocked("user", mainThread, "same chat follow-up", "", "")
	targetSameChat.At = now.Add(-2 * time.Minute)
	targetSameChat.Channel = feishuKind

	targetOtherChat := sp.addEntryLocked("user", mainThread, "other chat message", "", "")
	targetOtherChat.At = now.Add(-1 * time.Minute)
	targetOtherChat.Channel = feishuKind
	sp.mu.Unlock()

	sp.flush()

	// Persist Feishu origins and then clear the in-memory origin map so lookups
	// must read SQLite via sp.roDB (never blocking on single-conn sp.db).
	sp.feishu.bindEntryOrigin(feishuAlpha.ID, feishuRoute{chatID: "oc_alpha", chatType: "group", messageID: "om_a1", at: now})
	sp.feishu.bindEntryOrigin(targetSameChat.ID, feishuRoute{chatID: "oc_alpha", chatType: "group", messageID: "om_a2", at: now})
	sp.feishu.bindEntryOrigin(targetOtherChat.ID, feishuRoute{chatID: "oc_beta", chatType: "group", messageID: "om_b1", at: now})
	sp.feishu.mu.Lock()
	sp.feishu.origins = nil
	sp.feishu.originOrder = nil
	sp.feishu.mu.Unlock()

	// Verify EXPLAIN QUERY PLAN uses entries_topic_at for the tail queries.
	var planLines []string
	qRows, err := roDB.Query(`EXPLAIN QUERY PLAN SELECT 1 FROM entries INDEXED BY entries_topic_at WHERE topic IS NOT NULL AND topic = ? AND at >= ? LIMIT 1`, "OffWindowTopic", now.Add(-recentTopicsWindow).Unix())
	if err != nil {
		t.Fatalf("explain exact query: %v", err)
	}
	for qRows.Next() {
		var id, parent, notused int
		var detail string
		if qRows.Scan(&id, &parent, &notused, &detail) == nil {
			planLines = append(planLines, detail)
		}
	}
	_ = qRows.Close()
	if !strings.Contains(strings.Join(planLines, " "), "entries_topic_at") {
		t.Fatalf("expected entries_topic_at in query plan, got: %v", planLines)
	}

	// Occupy the single-connection write handle sp.db with an active write tx.
	// Any query touching sp.db would deadlock; roDB reads succeed immediately.
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin write tx on sp.db: %v", err)
	}
	if _, err := tx.Exec(`INSERT INTO kv(k,v) VALUES('lock_probe','1') ON CONFLICT(k) DO UPDATE SET v='1'`); err != nil {
		_ = tx.Rollback()
		t.Fatalf("write tx probe: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	done := make(chan string, 1)
	go func() {
		sp.mu.Lock()
		defer sp.mu.Unlock()
		if sp.topicConflictsWithExternalEntryLocked("BrandNewTopic", targetSameChat) {
			done <- "brand new topic must not conflict"
			return
		}
		if sp.topicConflictsWithExternalEntryLocked("BuildOps", targetSameChat) {
			done <- "same Feishu chat must not conflict"
			return
		}
		if !sp.topicConflictsWithExternalEntryLocked("BuildOps", targetOtherChat) {
			done <- "different Feishu chat must conflict"
			return
		}
		if !sp.topicConflictsWithExternalEntryLocked("OffWindowTopic", targetOtherChat) {
			done <- "trimmed 24h off-window topic (exact) must conflict via entries_topic_at"
			return
		}
		if !sp.topicConflictsWithExternalEntryLocked("offwindowtopic", targetOtherChat) {
			done <- "trimmed 24h off-window topic (case-folded) must conflict via entries_topic_at"
			return
		}
		done <- ""
	}()

	select {
	case errMsg := <-done:
		if errMsg != "" {
			t.Fatal(errMsg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("topicConflictsWithExternalEntryLocked blocked on single-connection write DB sp.db while holding sp.mu")
	}

	// writeMessages must run the SQLite tail outside sp.mu and retain the off-window topic.
	if err := sp.writeMessages(); err != nil {
		t.Fatalf("writeMessages: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(sp.memDir(), "messages.md"))
	if err != nil {
		t.Fatalf("read messages.md: %v", err)
	}
	if !strings.Contains(string(b), "BuildOps") {
		t.Fatalf("messages.md missing active topic BuildOps:\n%s", string(b))
	}
}

func TestActiveHandoverSteadyStateSkipsDBPoll(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	mock := newRaceMockHerdr([]raceMockPane{
		{
			name: routerName, paneID: "w0:p0", wsID: "w0", kind: "claude", status: "idle",
			cwd: filepath.Join(dir, "router"), sess: "sess-steady",
		},
	})
	_, sp := newRaceTestSuper(t, dir, mock)

	// After startup with no persisted marker, memory state must be loaded & absent.
	sp.mu.Lock()
	loaded, present := sp.activeHandoverLoaded, sp.activeHandoverPresent
	sp.mu.Unlock()
	if !loaded || present {
		t.Fatalf("expected startup activeHandoverLoaded=true present=false, got loaded=%v present=%v", loaded, present)
	}

	// Insert a raw marker directly into SQLite bypassing setRouterKVLocked to prove
	// steady-state maybeLoadActiveHandover & tickRouter short-circuit in memory without hitting SQLite.
	rawMarker, _ := json.Marshal(activeHandoverMarker{
		At: time.Now(), Kind: "claude", Session: "sess-unseen", Pane: "w9:p9", Pct: 80,
	})
	if _, err := sp.db.Exec(`INSERT INTO kv(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, activeHandoverKVKey, string(rawMarker)); err != nil {
		t.Fatalf("seed raw kv: %v", err)
	}
	if _, ok := sp.maybeLoadActiveHandover(); ok {
		t.Fatal("steady-state maybeLoadActiveHandover must short-circuit in memory without querying SQLite")
	}
	// Direct loadActiveHandover stays authoritative against SQLite.
	if _, ok := sp.loadActiveHandover(); !ok {
		t.Fatal("direct loadActiveHandover must still observe persisted SQLite row")
	}

	// Writing via setActiveHandover flips activeHandoverPresent=true so maybeLoadActiveHandover sees it.
	sp.setActiveHandover(&handover{at: time.Now(), kind: "claude", session: "sess-live", pane: "w0:p0", pct: 78})
	hm, ok := sp.maybeLoadActiveHandover()
	if !ok || hm.Session != "sess-live" {
		t.Fatalf("expected maybeLoadActiveHandover to return sess-live, got ok=%v hm=%+v", ok, hm)
	}

	// Clearing via setRouterKVLocked + flush flips back to memory short-circuit (0 DB queries).
	sp.mu.Lock()
	sp.setRouterKVLocked(activeHandoverKVKey, "")
	sp.mu.Unlock()
	sp.flush()

	sp.mu.Lock()
	loaded, present = sp.activeHandoverLoaded, sp.activeHandoverPresent
	sp.mu.Unlock()
	if !loaded || present {
		t.Fatalf("expected cleared activeHandoverLoaded=true present=false, got loaded=%v present=%v", loaded, present)
	}
	if _, ok := sp.loadActiveHandover(); ok {
		t.Fatal("expected active_handover deleted in SQLite after clear+flush")
	}

	// Staging active_handover before sp.flush() must NOT allow a racing maybeLoadActiveHandover
	// DB miss to clear activeHandoverPresent back to false.
	sp.mu.Lock()
	sp.setRouterKVLocked(activeHandoverKVKey, string(rawMarker))
	sp.mu.Unlock()
	if _, ok := sp.maybeLoadActiveHandover(); ok {
		t.Fatal("expected pre-flush SQLite read to miss before sp.flush()")
	}
	sp.flush()
	if hm, ok := sp.maybeLoadActiveHandover(); !ok || hm.Session != "sess-unseen" {
		t.Fatalf("post-flush maybeLoadActiveHandover lost marker after pre-flush miss: ok=%v hm=%+v", ok, hm)
	}
	sp.mu.Lock()
	sp.setRouterKVLocked(activeHandoverKVKey, "")
	sp.mu.Unlock()
	sp.flush()

	// Concurrent stress under -race: maybeLoadActiveHandover racing with set/clear transitions.
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			_, _ = sp.maybeLoadActiveHandover()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			sp.mu.Lock()
			if i%2 == 0 {
				sp.setRouterKVLocked(activeHandoverKVKey, string(rawMarker))
			} else {
				sp.setRouterKVLocked(activeHandoverKVKey, "")
			}
			sp.mu.Unlock()
		}
	}()
	wg.Wait()
}

func TestBroadcasterRefreshSuperSkipsRedundantStateAndETagParity(t *testing.T) {
	t.Parallel()

	t.Run("super-only subscriber skips /api/state serialization on refreshSuper", func(t *testing.T) {
		t.Parallel()
		srv, sp, _, _, ts := newBroadcasterTestServer(t, 5*time.Millisecond, 30*time.Second)
		bc := srv.broadcaster()
		bc.coalesceInterval = -1

		frames, cancel := startSSETestReader(t, ts.URL+"/api/super/events", "tok")
		defer cancel()

		initFrame := waitSSEFrame(t, frames, 3*time.Second, func(f sseFrame) bool {
			return f.event == "super"
		}, "initial /api/super/events frame")
		if initFrame.id == "" {
			t.Fatal("expected ETag id on initial super frame")
		}

		// Snapshot ETag must match jsonContentETag(superJSON) identically (single hash).
		snap := bc.snapshot()
		if snap.superETag != jsonContentETag(snap.superJSON) {
			t.Fatalf("superETag = %q, want %q", snap.superETag, jsonContentETag(snap.superJSON))
		}

		stateBefore := bc.stateBuilds.Load()
		sp.mu.Lock()
		sp.st.LastReadEntryID = "e1"
		sp.st.Workers["wk-1"] = &Worker{
			Name: "wk-1", Label: "SuperOnly Worker", Kind: "codex",
			PaneID: "w1:p1", Status: "working", CreatedAt: time.Now().Add(-time.Minute),
		}
		sp.addEntryLocked("collie", mainThread, "super-only-marker", "", "")
		sp.mu.Unlock()

		waitSSEFrame(t, frames, 2*time.Second, func(f sseFrame) bool {
			return f.event == "super" && strings.Contains(f.data, "super-only-marker")
		}, "updated /api/super/events frame")

		if got := bc.stateBuilds.Load() - stateBefore; got != 0 {
			t.Fatalf("/api/super/events refreshSuper built /api/state %d times, want 0", got)
		}

		// A new /api/events subscriber arriving right after super-only skipped state
		// must immediately receive fresh state ("e1") rather than stale initial state.
		evFrames, cancelEv := startSSETestReader(t, ts.URL+"/api/events", "tok")
		defer cancelEv()
		firstState := waitSSEFrame(t, evFrames, 2*time.Second, func(f sseFrame) bool {
			return f.event == "state"
		}, "first /api/events state frame after super-only invalidation")
		if !strings.Contains(firstState.data, `"last_read_entry_id":"e1"`) {
			t.Fatalf("new /api/events subscriber received stale state frame: %s", firstState.data)
		}
	})

	t.Run("/api/events skips /api/state on pure chat refreshSuper and rebuilds on worker/cursor change", func(t *testing.T) {
		t.Parallel()
		srv, sp, rpcCount, _, ts := newBroadcasterTestServer(t, 5*time.Millisecond, 30*time.Second)
		bc := srv.broadcaster()
		bc.coalesceInterval = -1

		frames, cancel := startSSETestReader(t, ts.URL+"/api/events", "tok")
		defer cancel()

		var gotSuper, gotState bool
		for !gotSuper || !gotState {
			f := waitSSEFrame(t, frames, 3*time.Second, func(f sseFrame) bool {
				return f.event == "super" || f.event == "state"
			}, "initial /api/events super+state")
			if f.event == "super" {
				gotSuper = true
			}
			if f.event == "state" {
				gotState = true
			}
		}

		stateBefore := bc.stateBuilds.Load()
		sp.mu.Lock()
		sp.addEntryLocked("collie", mainThread, "chat-only-no-state-rebuild", "", "")
		sp.mu.Unlock()

		waitSSEFrame(t, frames, 2*time.Second, func(f sseFrame) bool {
			return f.event == "super" && strings.Contains(f.data, "chat-only-no-state-rebuild")
		}, "chat-only super update")

		if got := bc.stateBuilds.Load() - stateBefore; got != 0 {
			t.Fatalf("pure chat refreshSuper serialized /api/state %d times, want 0", got)
		}

		// GET /api/state must still hit the refreshed broadcaster state cache with 0 Herdr RPCs.
		rpcBefore := rpcCount.Load()
		rec := httptest.NewRecorder()
		srv.getState(rec, httptest.NewRequest(http.MethodGet, "/api/state", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/state status = %d", rec.Code)
		}
		if got := rpcCount.Load() - rpcBefore; got != 0 {
			t.Fatalf("cached GET /api/state executed %d Herdr RPCs after chat-only refreshSuper, want 0", got)
		}

		// Mutating LastReadEntryID MUST rebuild /api/state and push the updated state frame.
		sp.mu.Lock()
		sp.st.LastReadEntryID = "e99"
		sp.broadcastSSELocked()
		sp.mu.Unlock()

		waitSSEFrame(t, frames, 2*time.Second, func(f sseFrame) bool {
			return f.event == "state" && strings.Contains(f.data, `"last_read_entry_id":"e99"`)
		}, "cursor-change state frame")
		if got := bc.stateBuilds.Load() - stateBefore; got != 1 {
			t.Fatalf("expected exactly 1 /api/state rebuild on cursor change, got %d", got)
		}
	})
}

func TestSuperStateExternalSummariesLockOrderFree(t *testing.T) {
	t.Parallel()
	srv, sp, _, _, _ := newBroadcasterTestServer(t, 2*time.Millisecond, 30*time.Second)
	srv.auths = &Auth{
		devices: map[string]*Device{
			"tok-browser": {ID: "browser-1", Kind: "browser", CreatedAt: time.Now()},
			"tok-node":    {ID: "node-1", Kind: "machine", CreatedAt: time.Now()},
		},
	}

	// Stress opposite-direction lock patterns concurrently: if superStateFromLive
	// ever nested integrations.mu or auths.mu inside sp.mu, -race/deadlock would trip.
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < 60; i++ {
			sv := srv.superStateWithLive(nil)
			if sv.PairedBrowsers != 1 {
				t.Errorf("PairedBrowsers = %d, want 1", sv.PairedBrowsers)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 60; i++ {
			sp.integrations.mu.Lock()
			sp.mu.Lock()
			_ = len(sp.st.Entries)
			sp.mu.Unlock()
			sp.integrations.mu.Unlock()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 60; i++ {
			srv.auths.mu.Lock()
			sp.mu.Lock()
			_ = len(sp.st.Workers)
			sp.mu.Unlock()
			srv.auths.mu.Unlock()
		}
	}()
	wg.Wait()
}

func TestTickWorkersRestoresNoSSE304CacheHits(t *testing.T) {
	t.Parallel()

	srv, sp, rpcCount, routerStatus, _ := newBroadcasterTestServer(t, 80*time.Millisecond, 30*time.Second)
	t.Cleanup(func() { sp.closeReadDB() })

	var clockMu sync.Mutex
	curNow := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	sp.nowFn = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curNow
	}

	// Confirm NO SSE broadcaster is running, while Super.Run loop flag is active.
	if srv.broadcasterRunning() {
		t.Fatal("expected broadcaster not running in no-SSE test")
	}
	sp.liveLoopRunning.Store(true)
	t.Cleanup(func() { sp.liveLoopRunning.Store(false) })

	// Warm startup tick (matching Super.Run's initial runTick(true) before steady-state polls).
	sp.tick(context.Background())

	// 1) Initial GET /api/super populates ETag cache at t=0.
	rec1 := httptest.NewRecorder()
	srv.superSnapshot(rec1, httptest.NewRequest(http.MethodGet, "/api/super", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("initial GET /api/super = %d", rec1.Code)
	}
	etag1 := rec1.Header().Get("ETag")
	if etag1 == "" {
		t.Fatal("missing initial ETag")
	}

	// 2) Advance clock by 2s and run steady-state tickRouter + tickWorkers (no SSE).
	clockMu.Lock()
	curNow = curNow.Add(2 * time.Second)
	clockMu.Unlock()
	sp.tick(context.Background())

	// 3) Advance clock by another 2s (total 4s > 3s superLiveFastMaxAge since initial GET,
	//    but only 2s < 3s since tickWorkers refreshed recordLiveDigest!).
	clockMu.Lock()
	curNow = curNow.Add(2 * time.Second)
	clockMu.Unlock()

	rpcBefore := rpcCount.Load()
	req304 := httptest.NewRequest(http.MethodGet, "/api/super", nil)
	req304.Header.Set("If-None-Match", etag1)
	t0 := time.Now()
	rec304 := httptest.NewRecorder()
	srv.superSnapshot(rec304, req304)
	dur := time.Since(t0)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 fast-path hit without SSE after tickWorkers refresh, got %d", rec304.Code)
	}
	if got := rpcCount.Load() - rpcBefore; got != 0 {
		srv.superCacheMu.Lock()
		slot := srv.superCache[0]
		srv.superCacheMu.Unlock()
		d, ra, rs, fresh := sp.freshLiveDigestWithRouter(sp.now(), superLiveFastMaxAge)
		t.Fatalf("304 fast-path executed %d Herdr RPCs, want 0 (fresh=%v ra=%v rs=%q digestMatch=%v slotValid=%v)",
			got, fresh, ra, rs, d == slot.rev.liveDigest, slot.valid)
	}
	if dur >= 40*time.Millisecond {
		t.Fatalf("304 fast-path took %v, want <40ms (mock RTT=80ms)", dur)
	}

	// 4) Router live status transition observed by tickRouter alone immediately invalidates 304,
	//    and an in-flight tickWorkers snapshot from before the transition cannot resurrect stale 304.
	staleGen := sp.currentLiveDigestGen()
	staleList, _, err := srv.herdr.listAgents(context.Background(), false, false)
	if err != nil {
		t.Fatalf("listAgents stale snapshot: %v", err)
	}
	routerStatus.Store("working")
	sp.tickRouter(context.Background())
	sp.recordTickWorkersLiveDigest(staleList, nil, sp.now(), staleGen)
	reqAfter := httptest.NewRequest(http.MethodGet, "/api/super", nil)
	reqAfter.Header.Set("If-None-Match", etag1)
	recAfter := httptest.NewRecorder()
	srv.superSnapshot(recAfter, reqAfter)
	if recAfter.Code != http.StatusOK || !strings.Contains(recAfter.Body.String(), `"status":"working"`) {
		t.Fatalf("expected immediate 200 working after tickRouter observed status flip, got status=%d", recAfter.Code)
	}
}
