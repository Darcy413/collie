package collie

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lihuanyu0w0/collie/web"
)

func TestWriteRouterFilesSingleEngineMirrorAndStaleCleanup(t *testing.T) {
	t.Parallel()

	cases := []struct {
		kind       string
		wantMirror string
	}{
		{"claude", "CLAUDE.md"},
		{"", "CLAUDE.md"},
		{"antigravity", "GEMINI.md"},
		{"agy", "GEMINI.md"},
		{"codex", "AGENTS.md"},
		{"cursor", "AGENTS.md"},
		{"cursor-agent", "AGENTS.md"},
		{"doubao", "AGENTS.md"},
		{"pi", "AGENTS.md"},
		{"omp", "AGENTS.md"},
		{"oh-my-pi", "AGENTS.md"},
		{"custom-acp", "AGENTS.md"},
	}
	for _, tc := range cases {
		if got := routerInstructionFile(tc.kind); got != tc.wantMirror {
			t.Errorf("routerInstructionFile(%q) = %q, want %q", tc.kind, got, tc.wantMirror)
		}
	}

	sp, _, _ := newPendingTestEnv(t)
	sp.bin = "collie"
	dir := sp.routerDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Seed all legacy mirrors to verify upgrade cleanup removes stale duplicates.
	for _, f := range routerInstructionMirrors {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("legacy-"+f), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	assertOnlyMirror := func(label, want string) {
		t.Helper()
		rb, err := os.ReadFile(filepath.Join(dir, "ROUTER.md"))
		if err != nil {
			t.Fatalf("%s: read ROUTER.md: %v", label, err)
		}
		mb, err := os.ReadFile(filepath.Join(dir, want))
		if err != nil {
			t.Fatalf("%s: read %s: %v", label, want, err)
		}
		if !bytes.Equal(rb, mb) {
			t.Fatalf("%s: %s content diverged from ROUTER.md", label, want)
		}
		for _, other := range routerInstructionMirrors {
			if other == want {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, other)); !os.IsNotExist(err) {
				t.Fatalf("%s: stale duplicate mirror %s still present alongside %s", label, other, want)
			}
		}
	}

	// Switch antigravity -> claude -> codex and ensure only 1 mirror exists at all times.
	sp.st.Settings.RouterKind = "antigravity"
	if err := sp.writeRouterFiles(); err != nil {
		t.Fatalf("writeRouterFiles(antigravity): %v", err)
	}
	assertOnlyMirror("antigravity", "GEMINI.md")

	sp.st.Settings.RouterKind = "claude"
	if err := sp.writeRouterFiles(); err != nil {
		t.Fatalf("writeRouterFiles(claude): %v", err)
	}
	assertOnlyMirror("claude", "CLAUDE.md")

	sp.st.Settings.RouterKind = "codex"
	if err := sp.writeRouterFiles(); err != nil {
		t.Fatalf("writeRouterFiles(codex): %v", err)
	}
	assertOnlyMirror("codex", "AGENTS.md")

	// Active temporary router fallback must drive the effective mirror file.
	sp.mu.Lock()
	sp.st.Settings.RouterKind = "antigravity"
	sp.routerFallback = &routerFallbackState{Active: true, ToKind: "claude"}
	sp.routerFallbackLoaded = true
	sp.mu.Unlock()
	if err := sp.writeRouterFiles(); err != nil {
		t.Fatalf("writeRouterFiles(fallback->claude): %v", err)
	}
	assertOnlyMirror("fallback->claude", "CLAUDE.md")
}

func TestRouterRotationAbsoluteTokenCapAndIdleColdCache(t *testing.T) {
	t.Parallel()

	t.Run("shouldRotateForSize enforces min(RotatePct, 150K tokens)", func(t *testing.T) {
		t.Parallel()
		// 1M window: 105K and 149K (14%) stay; 150K (15%) rotates via absolute cap instead of waiting for 600K.
		if ok, _ := shouldRotateForSize(ctxUsage{Used: 105000, Window: 1000000}, 60); ok {
			t.Fatal("105K/1M should not rotate yet under 150K cap")
		}
		if ok, _ := shouldRotateForSize(ctxUsage{Used: 149000, Window: 1000000}, 60); ok {
			t.Fatal("149K/1M should not rotate yet")
		}
		if ok, why := shouldRotateForSize(ctxUsage{Used: 150000, Window: 1000000}, 60); !ok || why != "tokens" {
			t.Fatalf("150K/1M = (%v, %q), want (true, tokens)", ok, why)
		}
		// 512K window: 150K (29%) rotates via absolute cap.
		if ok, why := shouldRotateForSize(ctxUsage{Used: 150000, Window: 512000}, 60); !ok || why != "tokens" {
			t.Fatalf("150K/512K = (%v, %q), want (true, tokens)", ok, why)
		}
		// 200K window: 120K (60%) rotates via pct before reaching 150K.
		if ok, why := shouldRotateForSize(ctxUsage{Used: 120000, Window: 200000}, 60); !ok || why != "pct" {
			t.Fatalf("120K/200K = (%v, %q), want (true, pct)", ok, why)
		}
		// 128K window: 77K (60%) rotates via pct before reaching 150K.
		if ok, why := shouldRotateForSize(ctxUsage{Used: 77000, Window: 128000}, 60); !ok || why != "pct" {
			t.Fatalf("77K/128K = (%v, %q), want (true, pct)", ok, why)
		}
		// Disabled rotation (rotatePct == 0) never rotates.
		if ok, _ := shouldRotateForSize(ctxUsage{Used: 250000, Window: 1000000}, 0); ok {
			t.Fatal("disabled rotation must not rotate")
		}
	})

	t.Run("checkHandoverAt triggers on 150K cap for 1M context window", func(t *testing.T) {
		t.Parallel()
		now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
		_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: routerName, paneID: "w0:p0", wsID: "w0", kind: "cursor", status: "idle", cwd: "/tmp", screen: "❯ "},
		})
		sp.nowFn = func() time.Time { return now }
		sp.routerLaunching = false
		sp.routerLaunchAt = now.Add(-10 * time.Minute)
		sp.st.Settings.RouterKind = "cursor"
		sp.st.Settings.RotatePct = 60

		// Write Cursor/ACP bridge transcript showing 155K / 1M (only 15%, but >= 150K cap).
		sid := "cur-cap-1m"
		curDir := filepath.Join(sp.dir, "transcripts", "cursor")
		if err := os.MkdirAll(curDir, 0o700); err != nil {
			t.Fatal(err)
		}
		logPath := filepath.Join(curDir, sid+".jsonl")
		if err := os.WriteFile(logPath, []byte(`{"type":"usage","used":155000,"window":1000000}`+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := writeACPPaneMeta(curDir, acpPaneMeta{
			PaneID: "w0:p0", SessionID: sid, Path: logPath, Cwd: sp.routerDir(),
		}); err != nil {
			t.Fatal(err)
		}

		sp.checkHandoverAt(context.Background(), map[string]liveAgent{
			routerName: {Name: routerName, Pane: "w0:p0", Kind: "cursor", Status: "idle", Session: sid},
		}, false, now)

		sp.mu.Lock()
		h := sp.handover
		entries := append([]*Entry(nil), sp.st.Entries...)
		sp.mu.Unlock()
		if h == nil {
			t.Fatal("expected checkHandoverAt to start handover at 155K/1M via absolute token cap")
		}
		if mock.promptCount() != 1 {
			t.Fatalf("expected 1 handover prompt, got %d", mock.promptCount())
		}
		_, promptText := mock.lastPrompt()
		if !strings.Contains(promptText, "155K tokens") {
			t.Fatalf("handover prompt missing token count hint: %s", promptText)
		}
		if len(entries) == 0 || !strings.Contains(entries[len(entries)-1].Text, "155K tokens") {
			t.Fatalf("expected token-cap handover event in timeline, got %+v", entries)
		}
	})

	t.Run("idle cache expiry triggers lightweight rotation before next wakeup without cold flush", func(t *testing.T) {
		t.Parallel()
		now := time.Date(2026, 12, 3, 14, 0, 0, 0, time.UTC)
		var clockMu sync.Mutex
		curNow := now
		getNow := func() time.Time {
			clockMu.Lock()
			defer clockMu.Unlock()
			return curNow
		}
		setNow := func(ts time.Time) {
			clockMu.Lock()
			curNow = ts
			clockMu.Unlock()
		}

		_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: routerName, paneID: "w0:p0", wsID: "w0", kind: "cursor", status: "idle", cwd: "/tmp", screen: "❯ "},
		})
		sp.nowFn = getNow
		sp.routerLaunching = false
		sp.routerLaunchAt = now.Add(-20 * time.Minute)
		sp.st.Settings.RouterKind = "cursor"
		sp.st.Settings.RotatePct = 60

		sid := "cur-cold-55k"
		curDir := filepath.Join(sp.dir, "transcripts", "cursor")
		if err := os.MkdirAll(curDir, 0o700); err != nil {
			t.Fatal(err)
		}
		logPath := filepath.Join(curDir, sid+".jsonl")
		writeUsage := func(used int) {
			t.Helper()
			line := `{"type":"usage","used":` + jsonNumber(used) + `,"window":1000000}` + "\n"
			if err := os.WriteFile(logPath, []byte(line), 0o600); err != nil {
				t.Fatal(err)
			}
			// Touch mtime so usageCache refreshes deterministically.
			ts := getNow().Add(time.Second)
			_ = os.Chtimes(logPath, ts, ts)
		}
		if err := writeACPPaneMeta(curDir, acpPaneMeta{
			PaneID: "w0:p0", SessionID: sid, Path: logPath, Cwd: sp.routerDir(),
		}); err != nil {
			t.Fatal(err)
		}
		writeUsage(55000)

		// Tick 1 at t=0 (idle, no triggers): records routerIdleSince without rotating eagerly.
		sp.tick(context.Background())
		if mock.promptCount() != 0 {
			t.Fatalf("idle router with 55K must not prompt eagerly, got %d", mock.promptCount())
		}

		// At t=4m50s (under 5m TTL): checkHandover must NOT rotate.
		setNow(now.Add(4*time.Minute + 50*time.Second))
		sp.tick(context.Background())
		sp.mu.Lock()
		idleSince := sp.routerIdleSince
		sp.mu.Unlock()
		if !idleSince.Equal(now) {
			t.Fatalf("routerIdleSince = %v, want %v", idleSince, now)
		}

		// At t=5m10s with LIGHT context (40K < 48K): shouldRotateIdleColdCache is false.
		if shouldRotateIdleColdCache(ctxUsage{Used: 40000, Window: 1000000}, 60, 6*time.Minute) {
			t.Fatal("40K context should not trigger idle cold-cache rotation")
		}
		if shouldRotateIdleColdCache(ctxUsage{Used: 60000, Window: 1000000}, 0, 6*time.Minute) {
			t.Fatal("disabled rotation must not trigger idle cold-cache rotation")
		}

		// At t=5m10s with HEAVY context (55K >= 48K) and NO triggers: still dormant, 0 prompts.
		setNow(now.Add(5*time.Minute + 10*time.Second))
		sp.tick(context.Background())
		if mock.promptCount() != 0 {
			t.Fatalf("dormant cold-cache router with no events must stay quiet, got %d prompts", mock.promptCount())
		}

		// Now a human message arrives -> pre-wake lightweight rotation fires BEFORE delivering!
		trig := sp.Ingest("chat", mainThread, "you", "新任务来了", "", "", "e1")
		sp.tick(context.Background())

		// Wait briefly for RestartRouter's async ensureRouter goroutine to settle.
		waitUntil(t, 2*time.Second, "lightweight rotation launch settled", func() bool {
			sp.mu.Lock()
			defer sp.mu.Unlock()
			return !sp.routerLaunching
		})

		// Zero cold-cache flush prompt and zero delivery to old pane!
		if mock.promptCount() != 0 {
			t.Fatalf("lightweight idle-cache rotation must send 0 prompts to old cold session, got %d", mock.promptCount())
		}
		sp.mu.Lock()
		trigStatus := trig.Status
		entries := append([]*Entry(nil), sp.st.Entries...)
		sp.mu.Unlock()
		if trigStatus != "queued" {
			t.Fatalf("incoming trigger status = %q, want queued for fresh router session", trigStatus)
		}
		foundNotice := false
		for _, e := range entries {
			if strings.Contains(e.Text, "轻量切换新会话") && strings.Contains(e.Text, "55K tokens") {
				foundNotice = true
				break
			}
		}
		if !foundNotice {
			t.Fatalf("expected lightweight cold-cache rotation timeline notice, got %+v", entries)
		}
	})
}

func jsonNumber(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestWorkerFinishedTurnSuppressesNoNewOutputWake(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Use a Claude transcript so workerBaseline tracks the prior assistant turn cleanly.
	_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
		{name: "wk-quiet", paneID: "w1:p1", wsID: "w1", kind: "claude", status: "working", cwd: "/tmp/proj", screen: "❯ "},
	})
	sp.workerFlushGrace = -1 // deterministic 0ms settle without sleep

	projDir := filepath.Join(sp.s.home, ".claude", "projects", "-tmp-proj")
	if err := os.MkdirAll(projDir, 0o700); err != nil {
		t.Fatal(err)
	}
	sid := "sess-quiet-1"
	logPath := filepath.Join(projDir, sid+".jsonl")
	priorLine := `{"type":"assistant","timestamp":"2026-12-03T10:00:00Z","message":{"id":"m1","role":"assistant","content":[{"type":"text","text":"prior turn answer"}]}}` + "\n"
	if err := os.WriteFile(logPath, []byte(priorLine), 0o600); err != nil {
		t.Fatal(err)
	}

	t0 := time.Date(2026, 12, 3, 10, 5, 0, 0, time.UTC)
	sp.st.Workers["wk-quiet"] = &Worker{
		Name: "wk-quiet", Kind: "claude", Cwd: "/tmp/proj", Task: "check",
		Thread: mainThread, PaneID: "w1:p1", WorkspaceID: "w1", Session: sid,
		CreatedBy: routerName, CreatedAt: t0.Add(-time.Minute), Status: "working",
	}
	sp.mu.Lock()
	sp.initWorkerRetryMapsLocked()
	sp.workerBaseline["wk-quiet"] = workerTurnBaseline{
		deliveredAt:     t0,
		lastAssistantAt: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC).UnixMilli(),
		msgCount:        1,
	}
	sp.mu.Unlock()

	// Worker transitions working -> done with NO new assistant message in transcript (foundNew == false).
	mock.setPane("wk-quiet", "done", "❯ ")
	sp.tick(ctx)

	sp.mu.Lock()
	w := sp.st.Workers["wk-quiet"]
	if w.Status != "done" || w.IdleSince == nil {
		sp.mu.Unlock()
		t.Fatalf("worker must still settle cleanly: status=%q idle=%v", w.Status, w.IdleSince)
	}
	if len(sp.st.Triggers) != 0 {
		sp.mu.Unlock()
		t.Fatalf("foundNew=false must suppress router wakeup, got triggers=%+v", sp.st.Triggers)
	}
	if len(sp.st.Entries) != 0 {
		sp.mu.Unlock()
		t.Fatalf("foundNew=false must suppress '完成了一轮' noise entry, got %+v", sp.st.Entries)
	}
	sp.mu.Unlock()

	// Now worker actually produces a new assistant message -> MUST wake router.
	mock.setPane("wk-quiet", "working", "Working...")
	sp.tick(ctx)
	newLine := `{"type":"assistant","timestamp":"2026-12-03T10:06:00Z","message":{"id":"m2","role":"assistant","content":[{"type":"text","text":"all checks green"}]}}` + "\n"
	if err := os.WriteFile(logPath, []byte(priorLine+newLine), 0o600); err != nil {
		t.Fatal(err)
	}
	mock.setPane("wk-quiet", "done", "all checks green\n❯ ")
	sp.tick(ctx)

	sp.mu.Lock()
	defer sp.mu.Unlock()
	if len(sp.st.Triggers) != 1 || !strings.Contains(sp.st.Triggers[0].Text, "all checks green") {
		t.Fatalf("foundNew=true must emit finished-a-turn trigger, got %+v", sp.st.Triggers)
	}
}

func TestWatchdogExponentialBackoff12m30m60m(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Pure schedule check.
	base := 12 * time.Minute
	if got := workerWatchdogThreshold(base, 0); got != 12*time.Minute {
		t.Fatalf("alert 0 threshold = %v, want 12m", got)
	}
	if got := workerWatchdogThreshold(base, 1); got != 30*time.Minute {
		t.Fatalf("alert 1 threshold = %v, want 30m", got)
	}
	if got := workerWatchdogThreshold(base, 2); got != 60*time.Minute {
		t.Fatalf("alert 2 threshold = %v, want 60m", got)
	}
	if got := workerWatchdogThreshold(base, 5); got != 60*time.Minute {
		t.Fatalf("alert 5 threshold = %v, want capped 60m", got)
	}

	// Deterministic end-to-end watchdog progression across screen twitches.
	t0 := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	var clockMu sync.Mutex
	curNow := t0
	setNow := func(ts time.Time) {
		clockMu.Lock()
		curNow = ts
		clockMu.Unlock()
	}

	_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
		{name: "wk-long", paneID: "w1:p1", wsID: "w1", kind: "codex", status: "working", cwd: "/tmp", screen: "Running batch stage A..."},
	})
	sp.nowFn = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curNow
	}
	sp.st.Settings.StallMinutes = 12
	sp.st.Workers["wk-long"] = &Worker{
		Name: "wk-long", Kind: "codex", Cwd: "/tmp", Task: "ray batch",
		Thread: mainThread, PaneID: "w1:p1", WorkspaceID: "w1",
		CreatedBy: routerName, CreatedAt: t0, Status: "working",
	}
	sp.mu.Lock()
	sp.initWorkerRetryMapsLocked()
	sp.workerTurnAt["wk-long"] = t0
	sp.mu.Unlock()
	live := map[string]liveAgent{
		"wk-long": {Name: "wk-long", Pane: "w1:p1", Kind: "codex", Status: "working"},
	}

	watchdogCount := func() int {
		sp.mu.Lock()
		defer sp.mu.Unlock()
		n := 0
		for _, tr := range sp.st.Triggers {
			if tr.From == "watchdog" {
				n++
			}
		}
		return n
	}

	// Seed baseline hash at t0.
	sp.watchdogAt(ctx, live, false, false, t0)
	if watchdogCount() != 0 {
		t.Fatalf("expected 0 alerts at t0")
	}

	// t0 + 11m: still below 12m.
	setNow(t0.Add(11 * time.Minute))
	sp.watchdogAt(ctx, live, false, false, t0.Add(11*time.Minute))
	if watchdogCount() != 0 {
		t.Fatalf("expected 0 alerts at 11m")
	}

	// t0 + 12m: Alert #1 fires.
	setNow(t0.Add(12 * time.Minute))
	sp.watchdogAt(ctx, live, false, false, t0.Add(12*time.Minute))
	if watchdogCount() != 1 {
		t.Fatalf("expected 1 alert at 12m, got %d", watchdogCount())
	}

	// t0 + 13m: minor screen twitch changes hash during the same long-running turn.
	mock.setPane("wk-long", "working", "Running batch stage A (heartbeat)...")
	setNow(t0.Add(13 * time.Minute))
	sp.watchdogAt(ctx, live, false, false, t0.Add(13*time.Minute))

	// t0 + 26m (13m after twitch, 14m after Alert #1): MUST NOT re-alert at 12m!
	setNow(t0.Add(26 * time.Minute))
	sp.watchdogAt(ctx, live, false, false, t0.Add(26*time.Minute))
	if watchdogCount() != 1 {
		t.Fatalf("backoff failed: fired second alert too early at +13m after twitch (count=%d)", watchdogCount())
	}

	// t0 + 42m (29m after twitch): still under 30m backoff.
	setNow(t0.Add(42 * time.Minute))
	sp.watchdogAt(ctx, live, false, false, t0.Add(42*time.Minute))
	if watchdogCount() != 1 {
		t.Fatalf("expected still 1 alert at +29m after twitch, got %d", watchdogCount())
	}

	// t0 + 43m (30m after twitch and 31m after Alert #1): Alert #2 fires!
	setNow(t0.Add(43 * time.Minute))
	sp.watchdogAt(ctx, live, false, false, t0.Add(43*time.Minute))
	if watchdogCount() != 2 {
		t.Fatalf("expected alert #2 at 30m backoff, got %d", watchdogCount())
	}

	// t0 + 44m: another screen twitch; next threshold is now 60m!
	mock.setPane("wk-long", "working", "Running batch stage B...")
	setNow(t0.Add(44 * time.Minute))
	sp.watchdogAt(ctx, live, false, false, t0.Add(44*time.Minute))

	// t0 + 80m (+36m after twitch): still quiet under 60m backoff.
	setNow(t0.Add(80 * time.Minute))
	sp.watchdogAt(ctx, live, false, false, t0.Add(80*time.Minute))
	if watchdogCount() != 2 {
		t.Fatalf("expected 2 alerts at +36m under 60m backoff, got %d", watchdogCount())
	}

	// t0 + 104m (+60m after twitch and +61m after Alert #2): Alert #3 fires!
	setNow(t0.Add(104 * time.Minute))
	sp.watchdogAt(ctx, live, false, false, t0.Add(104*time.Minute))
	if watchdogCount() != 3 {
		t.Fatalf("expected alert #3 at 60m backoff, got %d", watchdogCount())
	}

	// Worker calls Report -> resets backoff back to 12m for subsequent stall.
	if err := sp.Report("wk-long", "stage B complete, starting stage C"); err != nil {
		t.Fatalf("Report: %v", err)
	}
	tReset := t0.Add(105 * time.Minute)
	setNow(tReset)
	sp.watchdogAt(ctx, live, false, false, tReset)
	setNow(tReset.Add(12 * time.Minute))
	sp.watchdogAt(ctx, live, false, false, tReset.Add(12*time.Minute))
	if watchdogCount() != 4 {
		t.Fatalf("expected backoff reset to 12m after Report, got count=%d", watchdogCount())
	}
}

func TestDualTrackAndTypingAwareDebounce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("non-human events coalesce over 3.5s window and respect 6s cap", func(t *testing.T) {
		t.Parallel()
		t0 := time.Date(2026, 12, 3, 15, 0, 0, 0, time.UTC)
		var clockMu sync.Mutex
		curNow := t0
		setNow := func(ts time.Time) { clockMu.Lock(); curNow = ts; clockMu.Unlock() }

		_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: routerName, paneID: "w0:p0", wsID: "w0", kind: "agy", status: "idle", cwd: "/tmp", screen: "❯ "},
		})
		sp.routerDebounceDisabled = false
		sp.nowFn = func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); return curNow }

		sp.Ingest("worker", mainThread, "wk-a", "report from wk-a:\nstep 1 done", "", routerName, "wk-a")
		sp.tick(ctx)
		if mock.promptCount() != 0 {
			t.Fatalf("at t=0s background report must wait 3.5s, got %d prompts", mock.promptCount())
		}

		// At t=2.0s: second worker reports -> extends quiet window to 5.5s.
		setNow(t0.Add(2 * time.Second))
		sp.Ingest("worker", mainThread, "wk-b", "report from wk-b:\nstep 2 done", "", routerName, "wk-b")
		sp.tick(ctx)
		if mock.promptCount() != 0 {
			t.Fatalf("at t=2.0s coalescing background reports must stay held, got %d prompts", mock.promptCount())
		}

		// At t=4.0s (only 2.0s after wk-b): still held.
		setNow(t0.Add(4 * time.Second))
		sp.tick(ctx)
		if mock.promptCount() != 0 {
			t.Fatalf("at t=4.0s should still wait until t=5.5s, got %d prompts", mock.promptCount())
		}

		// At t=5.5s: both reports delivered together in 1 single router turn.
		setNow(t0.Add(5500 * time.Millisecond))
		sp.tick(ctx)
		if mock.promptCount() != 1 {
			t.Fatalf("at t=5.5s expected 1 coalesced router prompt, got %d", mock.promptCount())
		}
		_, prompt := mock.lastPrompt()
		if !strings.Contains(prompt, "step 1 done") || !strings.Contains(prompt, "step 2 done") {
			t.Fatalf("expected both worker reports in single prompt:\n%s", prompt)
		}

		// Burst cap check (pure): continuous 1s events cap at 6s.
		burst := []*Trigger{
			{ID: "b1", Source: "timer", At: t0},
			{ID: "b2", Source: "worker", At: t0.Add(2 * time.Second)},
			{ID: "b3", Source: "webhook:gh", At: t0.Add(4 * time.Second)},
			{ID: "b4", Source: "peer:sam", At: t0.Add(5500 * time.Millisecond)},
		}
		if w := routerDeliveryWait(burst, time.Time{}, t0.Add(5800*time.Millisecond)); w != 200*time.Millisecond {
			t.Fatalf("burst wait at 5.8s = %v, want 200ms (6s cap)", w)
		}
		if w := routerDeliveryWait(burst, time.Time{}, t0.Add(6*time.Second)); w != 0 {
			t.Fatalf("burst wait at 6.0s = %v, want 0", w)
		}
	})

	t.Run("option pick dispatches at 0ms and piggybacks queued background event", func(t *testing.T) {
		t.Parallel()
		t0 := time.Date(2026, 12, 3, 15, 10, 0, 0, time.UTC)
		srv, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: routerName, paneID: "w0:p0", wsID: "w0", kind: "agy", status: "idle", cwd: "/tmp", screen: "❯ "},
		})
		sp.routerDebounceDisabled = false
		sp.routerWakeCh = make(chan struct{}, 1)
		sp.nowFn = func() time.Time { return t0 }
		srv.token = "tok-debounce"
		mux := http.NewServeMux()
		srv.superRoutes(mux)

		// Seed a Collie option card and a freshly queued background report (at t0).
		sp.mu.Lock()
		optEntry := sp.addEntryReplyLocked("collie", mainThread, "选哪个方案？", "", "", nil, []string{"方案 A", "方案 B"}, false)
		sp.mu.Unlock()
		sp.Ingest("worker", mainThread, "wk-bg", "worker wk-bg finished a turn. Last message:\nprogress note", "", routerName, "wk-bg")

		// Click option button via POST /api/super/say with pick=true at the exact same instant t0.
		body, _ := json.Marshal(map[string]any{"text": "方案 A", "re": optEntry.ID, "pick": true})
		req := httptest.NewRequest(http.MethodPost, "/api/super/say", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer tok-debounce")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /api/super/say pick status = %d: %s", rec.Code, rec.Body.String())
		}

		// Option pick must also have poked routerWakeCh immediately.
		select {
		case <-sp.routerWakeCh:
		default:
			t.Fatal("option pick must signal routerWakeCh immediately for 0ms dispatch")
		}

		// Tick at exact t0 (0ms elapsed!) -> MUST deliver immediately and piggyback wk-bg.
		sp.tick(ctx)
		if mock.promptCount() != 1 {
			t.Fatalf("option pick must dispatch at 0ms, got %d prompts", mock.promptCount())
		}
		_, prompt := mock.lastPrompt()
		if !strings.Contains(prompt, "方案 A") || !strings.Contains(prompt, "progress note") {
			t.Fatalf("expected option pick + piggybacked background event in 1 prompt:\n%s", prompt)
		}
	})

	t.Run("Feishu external human messages coalesce text plus follow-up image in 1.8s window", func(t *testing.T) {
		t.Parallel()
		t0 := time.Date(2026, 12, 3, 15, 20, 0, 0, time.UTC)
		var clockMu sync.Mutex
		curNow := t0
		setNow := func(ts time.Time) { clockMu.Lock(); curNow = ts; clockMu.Unlock() }

		_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: routerName, paneID: "w0:p0", wsID: "w0", kind: "agy", status: "idle", cwd: "/tmp", screen: "❯ "},
		})
		sp.routerDebounceDisabled = false
		sp.nowFn = func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); return curNow }

		t1 := sp.Ingest("chat", mainThread, "feishu", "帮我看看这张图", "", routerName, "e1")
		t1.Channel = "feishu"
		sp.tick(ctx)
		if mock.promptCount() != 0 {
			t.Fatalf("Feishu msg at t=0s must wait 1.8s, got %d prompts", mock.promptCount())
		}

		// Follow-up image arrives at t=1.0s.
		setNow(t0.Add(1 * time.Second))
		t2 := sp.Ingest("chat", mainThread, "feishu", "附件：\n/tmp/shot.png", "", routerName, "e2")
		t2.Channel = "feishu"
		sp.tick(ctx)
		if mock.promptCount() != 0 {
			t.Fatalf("at t=1.0s Feishu follow-up must extend window to 2.8s, got %d prompts", mock.promptCount())
		}

		// At t=2.7s: still waiting 100ms.
		setNow(t0.Add(2700 * time.Millisecond))
		sp.tick(ctx)
		if mock.promptCount() != 0 {
			t.Fatalf("at t=2.7s Feishu burst should still wait 100ms, got %d prompts", mock.promptCount())
		}

		// At t=2.8s: both text and image delivered in 1 prompt!
		setNow(t0.Add(2800 * time.Millisecond))
		sp.tick(ctx)
		if mock.promptCount() != 1 {
			t.Fatalf("at t=2.8s expected 1 coalesced Feishu prompt, got %d", mock.promptCount())
		}
		_, prompt := mock.lastPrompt()
		if !strings.Contains(prompt, "帮我看看这张图") || !strings.Contains(prompt, "/tmp/shot.png") {
			t.Fatalf("expected Feishu text + image in single prompt:\n%s", prompt)
		}
	})

	t.Run("Web human message uses 1s window, extends while typing/uploading, dispatches on stop or 7s cap", func(t *testing.T) {
		t.Parallel()
		t0 := time.Date(2026, 12, 3, 15, 30, 0, 0, time.UTC)
		var clockMu sync.Mutex
		curNow := t0
		setNow := func(ts time.Time) { clockMu.Lock(); curNow = ts; clockMu.Unlock() }

		srv, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: routerName, paneID: "w0:p0", wsID: "w0", kind: "agy", status: "idle", cwd: "/tmp", screen: "❯ "},
		})
		sp.routerDebounceDisabled = false
		sp.routerWakeCh = make(chan struct{}, 1)
		sp.nowFn = func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); return curNow }
		srv.token = "tok-web-typing"
		mux := http.NewServeMux()
		srv.superRoutes(mux)

		postJSON := func(path string, payload any) {
			t.Helper()
			b, _ := json.Marshal(payload)
			req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
			req.Header.Set("Authorization", "Bearer tok-web-typing")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("POST %s status=%d body=%s", path, rec.Code, rec.Body.String())
			}
		}

		// Pre-send typing active before message #1 -> /api/super/say MUST clear stale typing!
		postJSON("/api/super/typing", map[string]any{"active": true})
		postJSON("/api/super/say", map[string]any{"text": "先看下第一条"})

		setNow(t0.Add(600 * time.Millisecond))
		sp.tick(ctx)
		if mock.promptCount() != 0 {
			t.Fatalf("at 0.6s Web msg should wait for 1s window, got %d", mock.promptCount())
		}

		// User does NOT type again -> dispatches cleanly at 1.0s!
		setNow(t0.Add(1 * time.Second))
		sp.tick(ctx)
		if mock.promptCount() != 1 {
			t.Fatalf("at 1.0s with no active typing Web msg must dispatch, got %d", mock.promptCount())
		}

		// Reset router turn state for Case 2: active typing extends past 1s, then stop dispatches immediately.
		sp.mu.Lock()
		sp.resetRouterTurnStateLocked()
		sp.mu.Unlock()
		t1 := t0.Add(10 * time.Second)
		setNow(t1)
		postJSON("/api/super/say", map[string]any{"text": "第一句"})

		// User starts typing follow-up at +0.4s -> extends window past 1.0s.
		setNow(t1.Add(400 * time.Millisecond))
		postJSON("/api/super/typing", map[string]any{"active": true})
		setNow(t1.Add(1500 * time.Millisecond))
		sp.tick(ctx)
		if mock.promptCount() != 1 {
			t.Fatalf("active typing must hold Web msg past 1s (prompts=%d)", mock.promptCount())
		}

		// User stops typing at +1.6s -> clears typing, wakes loop, dispatches immediately!
		// Drain any prior wake signal first.
		select {
		case <-sp.routerWakeCh:
		default:
		}
		setNow(t1.Add(1600 * time.Millisecond))
		postJSON("/api/super/typing", map[string]any{"active": false})
		select {
		case <-sp.routerWakeCh:
		default:
			t.Fatal("stopping typing with queued Web msg must poke routerWakeCh")
		}
		sp.tick(ctx)
		if mock.promptCount() != 2 {
			t.Fatalf("stopping typing must dispatch held Web msg immediately (prompts=%d)", mock.promptCount())
		}

		// Case 3: continuous typing/uploading hits hard 7s cap.
		sp.mu.Lock()
		sp.resetRouterTurnStateLocked()
		sp.mu.Unlock()
		t2 := t0.Add(30 * time.Second)
		setNow(t2)
		postJSON("/api/super/say", map[string]any{"text": "持续上传测试"})
		for sec := 1; sec <= 6; sec++ {
			setNow(t2.Add(time.Duration(sec) * time.Second))
			postJSON("/api/super/typing", map[string]any{"active": true, "uploading": true})
			sp.tick(ctx)
			if mock.promptCount() != 2 {
				t.Fatalf("at +%ds while uploading, msg must still be held under 7s cap (prompts=%d)", sec, mock.promptCount())
			}
		}
		setNow(t2.Add(7 * time.Second))
		sp.tick(ctx)
		if mock.promptCount() != 3 {
			t.Fatalf("at +7s hard cap must force-dispatch even while uploading (prompts=%d)", mock.promptCount())
		}

		// Case 4: concurrent typing + tick race safety check.
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 30; i++ {
				sp.SetWebTyping(i%2 == 0)
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 15; i++ {
				sp.tick(ctx)
			}
		}()
		wg.Wait()
	})
}

func TestFrontendSuperTypingSignalContract(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}

	appJS := string(web.AppJS())
	i18nJS, err := web.FS.ReadFile("i18n.js")
	if err != nil {
		t.Fatalf("read web/i18n.js: %v", err)
	}
	script := `
const assert = require("assert");
const vm = require("vm");

function makeEl(id = "") {
  const listeners = new Map();
  const attrs = new Map();
  const classes = new Set();
  const el = {
    id, tagName: "DIV", value: "", innerHTML: "", textContent: "",
    hidden: false, disabled: false, scrollHeight: 40, scrollTop: 0, clientHeight: 400,
    dataset: {}, style: { setProperty() {}, removeProperty() {} }, className: "",
    classList: {
      add: (...cs) => cs.forEach((c) => classes.add(c)),
      remove: (...cs) => cs.forEach((c) => classes.delete(c)),
      toggle: (c, force) => { if (force === undefined) { classes.has(c) ? classes.delete(c) : classes.add(c); } else if (force) classes.add(c); else classes.delete(c); },
      contains: (c) => classes.has(c),
    },
    children: [], options: [], selectedOptions: [], parentElement: null, _qs: {},
    addEventListener(type, fn) { if (!listeners.has(type)) listeners.set(type, []); listeners.get(type).push(fn); },
    removeEventListener(type, fn) { const a = listeners.get(type) || []; listeners.set(type, a.filter((x) => x !== fn)); },
    dispatch(type, ev = {}) {
      const event = { type, defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, composedPath() { return [el]; }, target: el, ...ev };
      for (const fn of listeners.get(type) || []) fn(event);
      return event;
    },
    requestSubmit() { return el.dispatch("submit"); },
    querySelector(sel) { if (!el._qs[sel]) el._qs[sel] = makeEl(id + ":" + sel); return el._qs[sel]; },
    querySelectorAll: () => [],
    setAttribute(k, v) { attrs.set(k, String(v)); },
    getAttribute(k) { return attrs.get(k) ?? ""; },
    removeAttribute(k) { attrs.delete(k); },
    hasAttribute(k) { return attrs.has(k); },
    closest: () => null, contains: () => false, append() {}, prepend() {}, remove() {}, after() {},
    focus() {}, blur() {}, click() {}, scrollIntoView() {},
    getBoundingClientRect: () => ({ top: 0, bottom: 40, left: 0, right: 300, width: 300, height: 40 }),
  };
  return el;
}

const bySel = new Map();
function getEl(sel) {
  if (!bySel.has(sel)) {
    const el = makeEl(sel);
    el.parentElement = makeEl(sel + ":parent");
    bySel.set(sel, el);
  }
  return bySel.get(sel);
}
for (const [fSel, iSel] of [["#super-composer", "#super-input"], ["#composer", "#input"], ["#x-composer", "#x-input"]]) {
  const f = getEl(fSel);
  f._qs["textarea"] = getEl(iSel);
  f._qs[".send"] = makeEl(fSel + " .send");
  f._qs[".files"] = makeEl(fSel + " .files");
  f._qs[".attach"] = makeEl(fSel + " .attach");
  f._qs['input[type="file"]'] = makeEl(fSel + " input[type=file]");
}
getEl("#login").hidden = true;
getEl("#login-screen").hidden = true;

const fetchCalls = [];
const timers = [];
const doc = {
  documentElement: makeEl("html"),
  body: makeEl("body"),
  hidden: false,
  createElement: (tag) => makeEl(tag),
  getElementById: (id) => getEl("#" + id),
  querySelector: (sel) => getEl(sel),
  querySelectorAll: () => [],
  addEventListener() {},
  removeEventListener() {},
  hasFocus: () => true,
};

const ctx = {
  console: { log() {}, info() {}, warn() {}, error() {} },
  document: doc,
  window: null,
  location: { hash: "#/collie", search: "", pathname: "/", origin: "http://127.0.0.1", hostname: "127.0.0.1" },
  history: { state: {}, replaceState() {}, back() {} },
  navigator: { userAgent: "NodeTest" },
  localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  matchMedia: () => ({ matches: false, addEventListener() {} }),
  MutationObserver: class { observe() {} disconnect() {} },
  ResizeObserver: class { observe() {} disconnect() {} },
  IntersectionObserver: class { observe() {} disconnect() {} },
  EventSource: class { addEventListener() {} close() {} },
  CSS: { escape: (s) => String(s), supports: () => false },
  URL: { createObjectURL: () => "blob:x", revokeObjectURL() {} },
  URLSearchParams,
  AbortController,
  AbortSignal,
  crypto: { randomUUID: () => "cid-1" },
  performance: { now: () => 0 },
  requestAnimationFrame: () => 0,
  cancelAnimationFrame() {},
  setTimeout: (fn, ms) => { const id = timers.length + 1; timers.push({ id, fn, ms, cleared: false }); return id; },
  clearTimeout: (id) => { const t = timers[id - 1]; if (t) t.cleared = true; },
  setInterval: () => 0,
  clearInterval() {},
  addEventListener() {},
  removeEventListener() {},
  dispatchEvent() {},
  Event,
  HTMLDialogElement: { prototype: {} },
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  innerWidth: 1440,
  innerHeight: 900,
  fetch: async (url, init = {}) => {
    const u = String(url);
    fetchCalls.push({ url: u, method: init.method || "GET", body: init.body ? JSON.parse(init.body) : null, priority: init.priority, keepalive: !!init.keepalive });
    const ok = (obj) => ({ ok: true, status: 200, headers: { get: () => null }, text: async () => JSON.stringify(obj), json: async () => obj });
    if (u === "/api/super/say") return ok({ entry: "e1", trigger: "t1" });
    return ok({ ok: true });
  },
};
ctx.window = ctx;
ctx.globalThis = ctx;

const marker = "  boot();\n})();";
assert.ok(appCode.includes(marker), "expected boot() tail in web/app.js");
const instrumented = appCode.replace(marker, "  booted = true; globalThis.__test = { sup, sendSuper };\n})();");
vm.runInNewContext(i18nCode, ctx);
vm.runInNewContext(instrumented, ctx);

const flush = () => new Promise((r) => setImmediate(r));
const settle = async (n = 6) => { for (let i = 0; i < n; i++) await flush(); };

(async () => {
  const superForm = getEl("#super-composer");
  const superInput = getEl("#super-input");
  fetchCalls.length = 0;

  // 1) Typing BEFORE any Web send emits ZERO /api/super/typing calls.
  superInput.value = "hello before send";
  superInput.dispatch("input");
  await settle();
  assert.equal(fetchCalls.filter((c) => c.url === "/api/super/typing").length, 0, "no typing heartbeat before first send");

  // 2) Option pick emits ZERO /api/super/typing calls and does not open coalesce window.
  await ctx.__test.sendSuper("方案 A", { entry: "e0", who: "Collie", text: "选哪个？" }, false, "cid-opt", { pick: true });
  await settle();
  superInput.value = "after pick";
  superInput.dispatch("input");
  await settle();
  assert.equal(fetchCalls.filter((c) => c.url === "/api/super/typing").length, 0, "option pick must not emit typing heartbeats");

  // 3) Submit Web message #1 -> sends /api/super/say, 0 typing calls yet.
  superInput.value = "第一条消息";
  superForm.requestSubmit();
  await settle();
  assert.equal(fetchCalls.filter((c) => c.url === "/api/super/say").length, 2, "expected option pick + message #1");
  assert.equal(fetchCalls.filter((c) => c.url === "/api/super/typing").length, 0, "no typing heartbeat on bare send");

  // 4) Follow-up keystroke within post-send window -> emits low-priority { active: true }.
  superInput.value = "补充一句";
  superInput.dispatch("input");
  await settle();
  const pings1 = fetchCalls.filter((c) => c.url === "/api/super/typing");
  assert.equal(pings1.length, 1, "expected 1 typing active ping right after follow-up keystroke");
  assert.deepEqual(pings1[0].body, { active: true });
  assert.equal(pings1[0].priority, "low", "typing heartbeat must use fetch priority: low");

  // Rapid second keystroke within throttle window -> must NOT spam another POST.
  superInput.value = "补充一句细节";
  superInput.dispatch("input");
  await settle();
  assert.equal(fetchCalls.filter((c) => c.url === "/api/super/typing").length, 1, "typing heartbeat must be throttled");

  // 5) Clearing follow-up box -> immediately sends { active: false } with keepalive + priority: low.
  superInput.value = "";
  superInput.dispatch("input");
  await settle();
  const pings2 = fetchCalls.filter((c) => c.url === "/api/super/typing");
  assert.equal(pings2.length, 2, "clearing follow-up draft must send immediate stop signal");
  assert.deepEqual(pings2[1].body, { active: false });
  assert.equal(pings2[1].priority, "low");
  assert.equal(pings2[1].keepalive, true);
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	tmp := t.TempDir()
	runner := filepath.Join(tmp, "check_typing.js")
	harness := "const i18nCode = " + mustJSONString(t, string(i18nJS)) + ";\n" +
		"const appCode = " + mustJSONString(t, appJS) + ";\n" + script
	if err := os.WriteFile(runner, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", runner)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("frontend typing contract failed: %v\n%s", err, out)
	}
}

func mustJSONString(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
