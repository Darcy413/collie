package collie

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestDiscoverAgentPluginsCacheAndInvalidation(t *testing.T) {
	dir := t.TempDir()
	pluginsDir := filepath.Join(dir, "plugins")
	agentsDir := filepath.Join(dir, "agents")
	plugADir := filepath.Join(pluginsDir, "bridge-a")
	if err := os.MkdirAll(plugADir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestA := `{"id":"bridge-a","name":"Bridge A","description":"Bridge A test plugin","kind":"bridge","version":"1.0.0","agent":{"id":"bridge-a","label":"Bridge A","protocol":"acp","command":"echo"}}`
	if err := os.WriteFile(filepath.Join(plugADir, "plugin.json"), []byte(manifestA), 0o600); err != nil {
		t.Fatal(err)
	}
	legacyB := `{"id":"legacy-b","label":"Legacy B","protocol":"tui","command":"echo","detect_as":"codex"}`
	if err := os.WriteFile(filepath.Join(agentsDir, "legacy-b.json"), []byte(legacyB), 0o600); err != nil {
		t.Fatal(err)
	}

	invalidateAgentPluginCatalogCache()
	before := agentPluginCatalogScans.Load()

	cat1 := DiscoverAgentPlugins(dir)
	if len(cat1.Plugins) != 2 {
		t.Fatalf("first scan plugins = %d, want 2 (%+v)", len(cat1.Plugins), cat1.Errors)
	}
	afterFirst := agentPluginCatalogScans.Load()
	if afterFirst-before != 1 {
		t.Fatalf("first scan incremented scans by %d, want 1", afterFirst-before)
	}

	// Repeated and concurrent lookups with unchanged mtimes must hit cache with 0 extra disk scans.
	srv := &Server{dataDir: dir}
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				c := DiscoverAgentPlugins(dir)
				if len(c.Plugins) != 2 {
					t.Errorf("concurrent cached plugins = %d, want 2", len(c.Plugins))
				}
				if got := srv.resolveTranscriptKind("legacy-b"); got != "codex" {
					t.Errorf("resolveTranscriptKind(legacy-b) = %q, want codex", got)
				}
				if got := srv.resolveTranscriptKind("bridge-a"); got != "bridge-a" {
					t.Errorf("resolveTranscriptKind(bridge-a) = %q, want bridge-a", got)
				}
			}
		}()
	}
	wg.Wait()
	if got := agentPluginCatalogScans.Load(); got != afterFirst {
		t.Fatalf("cached concurrent calls triggered %d extra scans, want 0", got-afterFirst)
	}

	// Adding a new file to agents/ (with explicit mtime bump for coarse filesystems) invalidates immediately.
	legacyC := `{"id":"legacy-c","label":"Legacy C","protocol":"acp","command":"echo"}`
	if err := os.WriteFile(filepath.Join(agentsDir, "legacy-c.json"), []byte(legacyC), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(agentsDir, future, future); err != nil {
		t.Fatal(err)
	}
	cat2 := DiscoverAgentPlugins(dir)
	if len(cat2.Plugins) != 3 {
		t.Fatalf("after adding legacy-c plugins = %d, want 3", len(cat2.Plugins))
	}
	if got := agentPluginCatalogScans.Load(); got != afterFirst+1 {
		t.Fatalf("agents/ mtime change scan count = %d, want %d", got, afterFirst+1)
	}

	// Disabling a bridge plugin via writeLocalPluginMeta invalidates cache immediately even without plugins/ dir mtime change.
	if err := writeLocalPluginMeta(plugADir, LocalPluginMeta{Disabled: true}); err != nil {
		t.Fatal(err)
	}
	cat3 := DiscoverAgentPlugins(dir)
	for _, p := range cat3.Plugins {
		if p.ID == "bridge-a" {
			t.Fatalf("disabled plugin bridge-a still returned from cache")
		}
	}
	if len(cat3.Plugins) != 2 {
		t.Fatalf("after disabling bridge-a plugins = %d, want 2", len(cat3.Plugins))
	}
}

func TestWatchWorkerProgressHashShortCircuitAndRescan(t *testing.T) {
	t.Parallel()

	paneID := "ws1:p1"
	mock := newCLIAuthMockHerdr()
	mock.panes[paneID] = &workerErrMockPane{
		paneID: paneID,
		wsID:   "ws1",
		kind:   "codex",
		name:   "wk-perf",
		status: workerStatusWorking,
		screen: "Compiling crate foo...\nThinking (3s · esc to interrupt)",
	}
	_, sp := newCLIAuthTestSuper(t, mock, "codex")
	sp.authWallConfirmDelay = 2 * time.Second
	sp.authWallPending = map[string]authWallPendingHit{}

	baseNow := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	w := &Worker{
		Name:   "wk-perf",
		Kind:   "codex",
		PaneID: paneID,
		Status: workerStatusWorking,
		Thread: "chat:main",
	}
	sp.st.Workers[w.Name] = w
	obs := sp.observeWorkerLocked(w)
	la := liveAgent{Name: w.Name, Pane: paneID, Kind: w.Kind, Status: workerStatusWorking}
	setScreen := func(s string) {
		mock.mu.Lock()
		mock.panes[paneID].screen = s
		mock.mu.Unlock()
	}

	// Tick 1 at t0: initial observation must run regex scan (scans: 0 -> 1).
	sp.watchWorker(context.Background(), obs, la, 12*time.Minute, baseNow)
	if got := sp.watchdogRegexScans.Load(); got != 1 {
		t.Fatalf("tick 1 regex scans = %d, want 1", got)
	}

	// Tick 2 at t0+2s: only timer digits changed on interrupt line -> same progressHash & workingHint -> skip regex.
	setScreen("Compiling crate foo...\nThinking (5s · esc to interrupt)")
	sp.watchWorker(context.Background(), obs, la, 12*time.Minute, baseNow.Add(2*time.Second))
	if got := sp.watchdogRegexScans.Load(); got != 1 {
		t.Fatalf("tick 2 (unchanged hash within 15s) regex scans = %d, want 1", got)
	}

	// Tick 3 at t0+10s: still within 15s rescan interval -> skip regex.
	sp.watchWorker(context.Background(), obs, la, 12*time.Minute, baseNow.Add(10*time.Second))
	if got := sp.watchdogRegexScans.Load(); got != 1 {
		t.Fatalf("tick 3 (t+10s) regex scans = %d, want 1", got)
	}

	// Tick 4 at t0+16s: >= 15s elapsed -> periodic time-based stale rescan must run (scans: 1 -> 2).
	sp.watchWorker(context.Background(), obs, la, 12*time.Minute, baseNow.Add(16*time.Second))
	if got := sp.watchdogRegexScans.Load(); got != 2 {
		t.Fatalf("tick 4 (t+16s periodic rescan) regex scans = %d, want 2", got)
	}

	// Tick 5 at t0+18s: interrupt hint disappears while rest of screen has same progressHash -> must NOT wait 15s!
	setScreen("Compiling crate foo...\n")
	sp.watchWorker(context.Background(), obs, la, 12*time.Minute, baseNow.Add(18*time.Second))
	if got := sp.watchdogRegexScans.Load(); got != 3 {
		t.Fatalf("tick 5 (workingHint flipped true->false) regex scans = %d, want 3", got)
	}

	// Tick 6 at t0+20s: auth wall appears -> hash changes -> immediate scan + authWallPending armed.
	setScreen(realAgyLoginSelectorScreen)
	sp.watchWorker(context.Background(), obs, la, 12*time.Minute, baseNow.Add(20*time.Second))
	if got := sp.watchdogRegexScans.Load(); got != 4 {
		t.Fatalf("tick 6 (auth wall appeared) regex scans = %d, want 4", got)
	}
	sp.mu.Lock()
	_, pending := sp.authWallPending[w.Name]
	sp.mu.Unlock()
	if !pending {
		t.Fatalf("expected authWallPending to be armed after first auth wall observation")
	}

	// Tick 7 at t0+23s: SAME auth-wall screen (< 15s, hash unchanged, but authWallPending non-empty) -> must run & confirm!
	sp.watchWorker(context.Background(), obs, la, 12*time.Minute, baseNow.Add(23*time.Second))
	if got := sp.watchdogRegexScans.Load(); got != 5 {
		t.Fatalf("tick 7 (auth wall confirmation) regex scans = %d, want 5", got)
	}
	sp.mu.Lock()
	ended, status := w.Ended, w.Status
	sp.mu.Unlock()
	if !ended || status != workerStatusError {
		t.Fatalf("after auth wall confirmation: ended=%v status=%q, want ended=true status=%q", ended, status, workerStatusError)
	}
}

func TestExternalSessionsCacheTTL(t *testing.T) {
	if externalCacheTTL < 12*time.Second || externalCacheTTL > 15*time.Second {
		t.Fatalf("externalCacheTTL = %v, want within [12s, 15s]", externalCacheTTL)
	}
	sentinel := []*External{{ID: "codex-999999", Kind: "codex", Title: "cached-within-ttl"}}
	prev := externalCache.snapshot.Swap(&externalSnapshot{
		at:   time.Now().Add(-8 * time.Second), // older than legacy 4s, fresher than 12s TTL
		list: sentinel,
	})
	t.Cleanup(func() { externalCache.snapshot.Store(prev) })

	s := &Server{home: t.TempDir()}
	got := s.externalSessions()
	if len(got) != 1 || got[0].ID != "codex-999999" {
		t.Fatalf("8s-old externalCache snapshot missed cache: got %+v, want sentinel", got)
	}

	// Snapshot older than externalCacheTTL must miss and refresh snapshot timestamp.
	staleAt := time.Now().Add(-(externalCacheTTL + 2*time.Second))
	externalCache.snapshot.Store(&externalSnapshot{at: staleAt, list: sentinel})
	_ = s.externalSessions()
	refreshed := externalCache.snapshot.Load()
	if refreshed == nil || !refreshed.at.After(staleAt) {
		t.Fatalf("expired externalCache snapshot did not refresh (at=%v, staleAt=%v)", refreshed, staleAt)
	}
}
