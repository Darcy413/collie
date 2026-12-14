package collie

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWorkerBriefRequiresReportWhenDoneOrAwaitingConfirmation(t *testing.T) {
	t.Parallel()

	t.Run("standard worker brief requires report without optional softening", func(t *testing.T) {
		t.Parallel()
		w := &Worker{
			Name:   "codex-research",
			Kind:   "codex",
			Thread: mainThread,
			Task:   "Investigate cache eviction and propose a fix plan.",
		}
		brief := workerBrief("/usr/local/bin/collie", w)
		if strings.Contains(strings.ToLower(brief), "optional status update") {
			t.Fatalf("workerBrief must not label collie report as optional:\n%s", brief)
		}
		for _, want := range []string{
			workerBriefFooterHeading + ` for worker "codex-research" (thread ` + mainThread + `):`,
			workerBriefDefaultScopeNote,
			"Required when done or awaiting confirmation (including read-only findings/proposals): run `/usr/local/bin/collie report` with a brief summary of your result.",
			"prefixed with BLOCKED: and your suggested option.",
		} {
			if !strings.Contains(brief, want) {
				t.Fatalf("workerBrief missing %q:\n%s", want, brief)
			}
		}
		if idx := workerBriefFooterIndex(brief); idx <= 0 {
			t.Fatalf("workerBriefFooterIndex failed to match updated footer:\n%s", brief)
		}
	})

	t.Run("windows codex brief requires report while preserving approval guardrail", func(t *testing.T) {
		t.Parallel()
		w := &Worker{
			Name:   "win-codex-1",
			Kind:   windowsCodexKind,
			Thread: mainThread,
			Task:   "Inspect Windows build logs and propose options.",
		}
		brief := workerBrief("/opt/bin/collie", w)
		if strings.Contains(strings.ToLower(brief), "optional status update") {
			t.Fatalf("windows-codex brief must not label report as optional:\n%s", brief)
		}
		for _, want := range []string{
			"Required when done or awaiting confirmation:",
			"wsl.exe --distribution",
			"report --worker 'win-codex-1'",
			"BLOCKED:",
			"do not bypass approvals.",
		} {
			if !strings.Contains(brief, want) {
				t.Fatalf("windows-codex brief missing %q:\n%s", want, brief)
			}
		}
	})
}

func TestWorkerSilentWaitingReminderWithCodexTranscript(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	var clkMu sync.Mutex
	curNow := t0
	setNow := func(ts time.Time) { clkMu.Lock(); curNow = ts; clkMu.Unlock() }

	_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
		{name: "wk-codex", paneID: "w1:p1", wsID: "w1", kind: "codex", status: "working", cwd: "/tmp/repo", screen: "Analyzing..."},
	})
	sp.bin = "/usr/local/bin/collie"
	sp.nowFn = func() time.Time { clkMu.Lock(); defer clkMu.Unlock(); return curNow }
	sp.workerBgRecheckInterval = 5 * time.Second
	sp.workerWaitingNotifyDelay = 30 * time.Second
	sp.workerFlushGrace = -1

	codexHome := filepath.Join(sp.s.home, ".codex")
	t.Setenv("CODEX_HOME", codexHome)
	sid := "01955555-1111-7222-8333-444444444444"
	sessDir := filepath.Join(codexHome, "sessions", "2026", "12", "14")
	if err := os.MkdirAll(sessDir, 0o700); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(sessDir, "rollout-2026-12-14T10-00-00-"+sid+".jsonl")
	proposal := "Read-only research complete: Option A trims lock hold time; awaiting confirmation before edits."
	lines := []string{
		codexAssistantLine(t0.Add(5*time.Second), proposal),
	}
	writeJSONLLines(t, logPath, lines)

	sp.mu.Lock()
	sp.st.Workers["wk-codex"] = &Worker{
		Name: "wk-codex", Kind: "codex", Cwd: "/tmp/repo", Task: "Research lock contention",
		Thread: mainThread, PaneID: "w1:p1", WorkspaceID: "w1", Session: sid,
		CreatedBy: routerName, CreatedAt: t0.Add(-5 * time.Minute), Status: workerStatusWorking,
	}
	sp.initWorkerRetryMapsLocked()
	sp.workerTurnAt["wk-codex"] = t0
	sp.workerBaseline["wk-codex"] = workerTurnBaseline{deliveredAt: t0}
	sp.mu.Unlock()

	// 1. Worker outputs proposal in terminal & transcript, skips `collie report`,
	//    and enters `waiting` (background terminal still open). Immediate tick stays quiet.
	setNow(t0.Add(10 * time.Second))
	mock.setPane("wk-codex", "done", proposal+"\n› \n  1 background terminal running · /ps to view\n")
	sp.tick(ctx)

	sp.mu.Lock()
	if got := sp.st.Workers["wk-codex"].Status; got != workerStatusWaiting {
		sp.mu.Unlock()
		t.Fatalf("status = %q, want waiting", got)
	}
	if len(sp.st.Triggers) != 0 || len(sp.st.Entries) != 0 {
		sp.mu.Unlock()
		t.Fatalf("entering waiting must stay quiet immediately: triggers=%+v entries=%+v", sp.st.Triggers, sp.st.Entries)
	}
	sp.mu.Unlock()

	// 2. Within debounce window (<30s since entering waiting at t0+10s): still 0 reminders.
	setNow(t0.Add(35 * time.Second)) // 25s in waiting
	sp.tick(ctx)
	sp.mu.Lock()
	if len(sp.st.Triggers) != 0 {
		sp.mu.Unlock()
		t.Fatalf("expected 0 reminders before debounce window expires, got %+v", sp.st.Triggers)
	}
	sp.mu.Unlock()

	// 3. Past debounce window (30s in waiting): emits 1 lightweight low-priority reminder.
	setNow(t0.Add(40 * time.Second)) // 30s in waiting
	sp.tick(ctx)
	sp.mu.Lock()
	if sp.st.Workers["wk-codex"].Status != workerStatusWaiting {
		sp.mu.Unlock()
		t.Fatalf("reminder must keep worker in waiting status, got %q", sp.st.Workers["wk-codex"].Status)
	}
	if len(sp.st.Triggers) != 1 {
		sp.mu.Unlock()
		t.Fatalf("expected 1 silent-waiting reminder trigger, got %d: %+v", len(sp.st.Triggers), sp.st.Triggers)
	}
	trig := sp.st.Triggers[0]
	if trig.Source != "worker" || trig.Meta[triggerMetaKind] != workerTriggerTurn {
		sp.mu.Unlock()
		t.Fatalf("unexpected trigger metadata: source=%q meta=%+v", trig.Source, trig.Meta)
	}
	if routerTriggerPriority(trig) != routerTriggerPrioLow {
		sp.mu.Unlock()
		t.Fatalf("waiting reminder priority = %d, want low (%d)", routerTriggerPriority(trig), routerTriggerPrioLow)
	}
	if len(sp.st.Entries) != 0 {
		sp.mu.Unlock()
		t.Fatalf("waiting reminder must not add noisy timeline entries, got %+v", sp.st.Entries)
	}
	for _, want := range []string{
		"worker wk-codex has been in 'waiting' for 30s without calling `/usr/local/bin/collie report`",
		"/usr/local/bin/collie show --screen wk-codex --source recent-unwrapped --lines 80",
		"Last message:\n" + proposal,
	} {
		if !strings.Contains(trig.Text, want) {
			sp.mu.Unlock()
			t.Fatalf("waiting reminder missing %q:\n%s", want, trig.Text)
		}
	}
	sp.mu.Unlock()

	// 4. Further ticks in the same waiting round MUST NOT repeat the reminder.
	setNow(t0.Add(75 * time.Second))
	sp.tick(ctx)
	setNow(t0.Add(120 * time.Second))
	sp.tick(ctx)
	sp.mu.Lock()
	if len(sp.st.Triggers) != 1 {
		sp.mu.Unlock()
		t.Fatalf("same waiting round must emit at most 1 reminder, got %d: %+v", len(sp.st.Triggers), sp.st.Triggers)
	}
	sp.mu.Unlock()

	// 5. Background terminal later exits with NO new assistant message in transcript:
	//    transitions cleanly to done without duplicating the already-reminded proposal.
	setNow(t0.Add(150 * time.Second))
	mock.setPane("wk-codex", "done", proposal+"\n› \n  gpt-5 · 90% left · ~/repo\n")
	sp.tick(ctx)
	sp.mu.Lock()
	if sp.st.Workers["wk-codex"].Status != workerStatusDone {
		sp.mu.Unlock()
		t.Fatalf("status after bg cleared = %q, want done", sp.st.Workers["wk-codex"].Status)
	}
	if len(sp.st.Triggers) != 1 {
		sp.mu.Unlock()
		t.Fatalf("unchanged transcript clearing after waiting reminder must not duplicate turn trigger, got %d: %+v", len(sp.st.Triggers), sp.st.Triggers)
	}
	sp.mu.Unlock()

	// 6. A genuinely new turn later works and notifies normally.
	setNow(t0.Add(160 * time.Second))
	mock.setPane("wk-codex", "working", "Applying approved edits...")
	sp.tick(ctx)
	followReply := "Applied Option A and verified go test ./..."
	lines = append(lines,
		`{"type":"response_item","timestamp":"`+t0.Add(160*time.Second).Format(time.RFC3339Nano)+`","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Proceed with Option A"}]}}`,
		codexAssistantLine(t0.Add(165*time.Second), followReply),
	)
	writeJSONLLines(t, logPath, lines)
	setNow(t0.Add(170 * time.Second))
	mock.setPane("wk-codex", "done", followReply+"\n› \n")
	sp.tick(ctx)
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if len(sp.st.Triggers) != 2 || !strings.Contains(sp.st.Triggers[1].Text, followReply) {
		t.Fatalf("subsequent turn must still deliver normal finished-a-turn, got %+v", sp.st.Triggers)
	}
}

func TestWorkerSilentWaitingReminderGuardsAndBoundaries(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("no transcript falls back to screen tail and dedups unchanged screen on clear", func(t *testing.T) {
		t.Parallel()
		t0 := time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC)
		var clkMu sync.Mutex
		curNow := t0
		setNow := func(ts time.Time) { clkMu.Lock(); curNow = ts; clkMu.Unlock() }

		_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: "wk-screen", paneID: "w1:p1", wsID: "w1", kind: "agy", status: "working", cwd: "/tmp", screen: "Working..."},
		})
		sp.nowFn = func() time.Time { clkMu.Lock(); defer clkMu.Unlock(); return curNow }
		sp.workerBgRecheckInterval = 5 * time.Second
		sp.workerWaitingNotifyDelay = 30 * time.Second
		sp.st.Workers["wk-screen"] = &Worker{
			Name: "wk-screen", Kind: "agy", Cwd: "/tmp", Task: "audit config",
			Thread: mainThread, PaneID: "w1:p1", WorkspaceID: "w1",
			CreatedBy: routerName, CreatedAt: t0.Add(-time.Minute), Status: workerStatusWorking,
		}

		// Enter waiting via background footer.
		mock.setPane("wk-screen", "done", "Audit findings ready for confirmation.\n❯ \n? for shortcuts · 1 task(s) · /tasks\n")
		sp.tick(ctx)

		// Past 30s debounce -> emits 1 screen-tail reminder.
		setNow(t0.Add(30 * time.Second))
		sp.tick(ctx)

		sp.mu.Lock()
		if len(sp.st.Triggers) != 1 {
			sp.mu.Unlock()
			t.Fatalf("expected 1 waiting reminder, got %d: %+v", len(sp.st.Triggers), sp.st.Triggers)
		}
		if !strings.Contains(sp.st.Triggers[0].Text, "Screen tail:\n") || !strings.Contains(sp.st.Triggers[0].Text, "Audit findings ready for confirmation.") {
			sp.mu.Unlock()
			t.Fatalf("waiting reminder missing screen tail:\n%s", sp.st.Triggers[0].Text)
		}
		sp.mu.Unlock()

		// Background clears with updated completion message -> DOES notify Router.
		setNow(t0.Add(50 * time.Second))
		mock.setPane("wk-screen", "done", "Background build finished cleanly.\n❯ \n? for shortcuts\n")
		sp.tick(ctx)

		sp.mu.Lock()
		defer sp.mu.Unlock()
		if sp.st.Workers["wk-screen"].Status != workerStatusDone {
			t.Fatalf("status = %q, want done", sp.st.Workers["wk-screen"].Status)
		}
		if len(sp.st.Triggers) != 2 || !strings.Contains(sp.st.Triggers[1].Text, "Background build finished cleanly.") {
			t.Fatalf("expected updated completion after waiting reminder, got %+v", sp.st.Triggers)
		}
	})

	t.Run("already reported before waiting does not emit waiting reminder", func(t *testing.T) {
		t.Parallel()
		t0 := time.Date(2026, 12, 14, 11, 10, 0, 0, time.UTC)
		var clkMu sync.Mutex
		curNow := t0
		setNow := func(ts time.Time) { clkMu.Lock(); curNow = ts; clkMu.Unlock() }

		_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: "wk-rep-pre", paneID: "w2:p1", wsID: "w2", kind: "agy", status: "working", cwd: "/tmp", screen: "Working..."},
		})
		sp.nowFn = func() time.Time { clkMu.Lock(); defer clkMu.Unlock(); return curNow }
		sp.workerBgRecheckInterval = 5 * time.Second
		sp.workerWaitingNotifyDelay = 30 * time.Second
		sp.mu.Lock()
		sp.st.Workers["wk-rep-pre"] = &Worker{
			Name: "wk-rep-pre", Kind: "agy", Cwd: "/tmp", Task: "kick off job",
			Thread: mainThread, PaneID: "w2:p1", WorkspaceID: "w2",
			CreatedBy: routerName, CreatedAt: t0.Add(-time.Minute), Status: workerStatusWorking,
		}
		sp.initWorkerRetryMapsLocked()
		sp.workerTurnAt["wk-rep-pre"] = t0.Add(-10 * time.Second)
		sp.mu.Unlock()

		if err := sp.Report("wk-rep-pre", "Started long background build"); err != nil {
			t.Fatalf("Report: %v", err)
		}
		setNow(t0.Add(2 * time.Second))
		mock.setPane("wk-rep-pre", "done", "Build running.\n❯ \n? for shortcuts · 1 task(s) · /tasks\n")
		sp.tick(ctx)

		// Well past 30s debounce while still waiting -> MUST NOT send any waiting reminder.
		setNow(t0.Add(45 * time.Second))
		sp.tick(ctx)
		setNow(t0.Add(90 * time.Second))
		sp.tick(ctx)

		sp.mu.Lock()
		defer sp.mu.Unlock()
		if sp.st.Workers["wk-rep-pre"].Status != workerStatusWaiting {
			t.Fatalf("status = %q, want waiting", sp.st.Workers["wk-rep-pre"].Status)
		}
		if len(sp.st.Triggers) != 1 || sp.st.Triggers[0].Meta[triggerMetaKind] != workerTriggerReport {
			t.Fatalf("already-reported waiting worker must not emit waiting reminder, got %+v", sp.st.Triggers)
		}
	})

	t.Run("report during waiting cancels pending waiting reminder", func(t *testing.T) {
		t.Parallel()
		t0 := time.Date(2026, 12, 14, 11, 20, 0, 0, time.UTC)
		var clkMu sync.Mutex
		curNow := t0
		setNow := func(ts time.Time) { clkMu.Lock(); curNow = ts; clkMu.Unlock() }

		_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: "wk-rep-mid", paneID: "w3:p1", wsID: "w3", kind: "agy", status: "working", cwd: "/tmp", screen: "Working..."},
		})
		sp.nowFn = func() time.Time { clkMu.Lock(); defer clkMu.Unlock(); return curNow }
		sp.workerBgRecheckInterval = 5 * time.Second
		sp.workerWaitingNotifyDelay = 30 * time.Second
		sp.st.Workers["wk-rep-mid"] = &Worker{
			Name: "wk-rep-mid", Kind: "agy", Cwd: "/tmp", Task: "research",
			Thread: mainThread, PaneID: "w3:p1", WorkspaceID: "w3",
			CreatedBy: routerName, CreatedAt: t0.Add(-time.Minute), Status: workerStatusWorking,
		}

		mock.setPane("wk-rep-mid", "done", "Waiting...\n❯ \n? for shortcuts · 1 task(s) · /tasks\n")
		sp.tick(ctx)

		setNow(t0.Add(10 * time.Second))
		if err := sp.Report("wk-rep-mid", "Done with research"); err != nil {
			t.Fatalf("Report: %v", err)
		}

		sp.mu.Lock()
		if _, ok := sp.workerWaiting["wk-rep-mid"]; ok {
			sp.mu.Unlock()
			t.Fatalf("Report during waiting must immediately clear workerWaiting")
		}
		if sp.st.Workers["wk-rep-mid"].Status != workerStatusDone {
			sp.mu.Unlock()
			t.Fatalf("Report during waiting status = %q, want done", sp.st.Workers["wk-rep-mid"].Status)
		}
		sp.mu.Unlock()

		// Even if the background footer stays visible past the debounce window,
		// no silent-waiting reminder is emitted after the explicit report.
		setNow(t0.Add(60 * time.Second))
		sp.tick(ctx)
		setNow(t0.Add(100 * time.Second))
		sp.tick(ctx)

		sp.mu.Lock()
		defer sp.mu.Unlock()
		if len(sp.st.Triggers) != 1 || sp.st.Triggers[0].Meta[triggerMetaKind] != workerTriggerReport {
			t.Fatalf("expected only the explicit report trigger, got %+v", sp.st.Triggers)
		}
	})

	t.Run("brief working-waiting-working jitter resets debounce and never false-fires", func(t *testing.T) {
		t.Parallel()
		t0 := time.Date(2026, 12, 14, 11, 30, 0, 0, time.UTC)
		var clkMu sync.Mutex
		curNow := t0
		setNow := func(ts time.Time) { clkMu.Lock(); curNow = ts; clkMu.Unlock() }

		_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: "wk-jitter", paneID: "w4:p1", wsID: "w4", kind: "claude", status: "working", cwd: "/tmp", screen: "Running tool..."},
		})
		sp.nowFn = func() time.Time { clkMu.Lock(); defer clkMu.Unlock(); return curNow }
		sp.workerBgRecheckInterval = 5 * time.Second
		sp.workerWaitingNotifyDelay = 30 * time.Second
		sp.st.Workers["wk-jitter"] = &Worker{
			Name: "wk-jitter", Kind: "claude", Cwd: "/tmp", Task: "run checks",
			Thread: mainThread, PaneID: "w4:p1", WorkspaceID: "w4",
			CreatedBy: routerName, CreatedAt: t0.Add(-time.Minute), Status: workerStatusWorking,
		}

		// Brief pause in waiting (20s < 30s) then back to working.
		mock.setPane("wk-jitter", "idle", "❯ \n  ⏵⏵ bypass permissions on · 1 background task · ↓ to manage")
		sp.tick(ctx)
		setNow(t0.Add(20 * time.Second))
		sp.tick(ctx)

		setNow(t0.Add(22 * time.Second))
		mock.setPane("wk-jitter", "working", "Continuing next tool...")
		sp.tick(ctx)

		sp.mu.Lock()
		if _, ok := sp.workerWaiting["wk-jitter"]; ok {
			sp.mu.Unlock()
			t.Fatalf("resuming working must clear workerWaiting")
		}
		if len(sp.st.Triggers) != 0 {
			sp.mu.Unlock()
			t.Fatalf("brief waiting jitter must emit 0 triggers, got %+v", sp.st.Triggers)
		}
		sp.mu.Unlock()

		// Re-enters waiting at t0+25s -> debounce starts fresh from t0+25s (not t0).
		setNow(t0.Add(25 * time.Second))
		mock.setPane("wk-jitter", "idle", "❯ \n  ⏵⏵ bypass permissions on · 1 background task · ↓ to manage")
		sp.tick(ctx)
		setNow(t0.Add(45 * time.Second)) // only 20s in the new waiting round
		sp.tick(ctx)

		sp.mu.Lock()
		defer sp.mu.Unlock()
		if len(sp.st.Triggers) != 0 {
			t.Fatalf("restarted waiting round must reset debounce window, got %+v", sp.st.Triggers)
		}
	})

	t.Run("blocked dialog during waiting does not also fire waiting reminder", func(t *testing.T) {
		t.Parallel()
		t0 := time.Date(2026, 12, 14, 11, 40, 0, 0, time.UTC)
		var clkMu sync.Mutex
		curNow := t0
		setNow := func(ts time.Time) { clkMu.Lock(); curNow = ts; clkMu.Unlock() }

		_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: "wk-blk-wait", paneID: "w5:p1", wsID: "w5", kind: "claude", status: "working", cwd: "/tmp", screen: "Working..."},
		})
		sp.nowFn = func() time.Time { clkMu.Lock(); defer clkMu.Unlock(); return curNow }
		sp.st.Settings.AskPermissions = true
		sp.workerBgRecheckInterval = 5 * time.Second
		sp.workerWaitingNotifyDelay = 30 * time.Second
		sp.st.Workers["wk-blk-wait"] = &Worker{
			Name: "wk-blk-wait", Kind: "claude", Cwd: "/tmp", Task: "deploy",
			Thread: mainThread, PaneID: "w5:p1", WorkspaceID: "w5",
			CreatedBy: routerName, CreatedAt: t0.Add(-time.Minute), Status: workerStatusWorking,
		}

		mock.setPane("wk-blk-wait", "idle", "❯ \n  ⏵⏵ bypass permissions on · 1 background task · ↓ to manage")
		sp.tick(ctx)

		setNow(t0.Add(15 * time.Second))
		mock.setPane("wk-blk-wait", "blocked", "Do you want to proceed?\n1. Yes\n2. No")
		sp.tick(ctx)

		setNow(t0.Add(60 * time.Second))
		sp.tick(ctx)

		sp.mu.Lock()
		defer sp.mu.Unlock()
		if sp.st.Workers["wk-blk-wait"].Status != workerStatusBlocked {
			t.Fatalf("status = %q, want blocked", sp.st.Workers["wk-blk-wait"].Status)
		}
		if _, ok := sp.workerWaiting["wk-blk-wait"]; ok {
			t.Fatalf("blocked transition must clear workerWaiting")
		}
		if len(sp.st.Triggers) != 1 || sp.st.Triggers[0].Meta[triggerMetaKind] != workerTriggerBlocked {
			t.Fatalf("expected only 1 BLOCKED trigger, got %+v", sp.st.Triggers)
		}
	})

	t.Run("pure background monitor heartbeat entering waiting stays quiet", func(t *testing.T) {
		t.Parallel()
		t0 := time.Date(2026, 12, 14, 11, 50, 0, 0, time.UTC)
		var clkMu sync.Mutex
		curNow := t0
		setNow := func(ts time.Time) { clkMu.Lock(); curNow = ts; clkMu.Unlock() }

		_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: "wk-mon", paneID: "w6:p1", wsID: "w6", kind: "claude", status: "working", cwd: "/tmp/proj", session: "mon-sess"},
		})
		sp.nowFn = func() time.Time { clkMu.Lock(); defer clkMu.Unlock(); return curNow }
		sp.workerBgRecheckInterval = 5 * time.Second
		sp.workerWaitingNotifyDelay = 30 * time.Second
		sp.workerFlushGrace = -1

		logPath := filepath.Join(sp.s.home, ".claude", "projects", "-tmp-proj", "mon-sess.jsonl")
		writeJSONLLines(t, logPath, []string{
			claudeUserTextLine(t0.Add(-5*time.Minute), "monitor job"),
			claudeAssistantTextLine(t0.Add(-4*time.Minute), "m0", "Monitoring started"),
			claudeMonitorNotificationLine(t0.Add(-5*time.Second), "monitor-event"),
			claudeEmptyAssistantLine(t0.Add(-4 * time.Second)),
		})
		sp.mu.Lock()
		sp.st.Workers["wk-mon"] = &Worker{
			Name: "wk-mon", Kind: "claude", Cwd: "/tmp/proj", Task: "monitor job",
			Thread: mainThread, PaneID: "w6:p1", WorkspaceID: "w6", Session: "mon-sess",
			CreatedBy: routerName, CreatedAt: t0.Add(-5 * time.Minute), Status: workerStatusWorking,
		}
		sp.initWorkerRetryMapsLocked()
		sp.workerTurnAt["wk-mon"] = t0.Add(-10 * time.Second)
		sp.workerBaseline["wk-mon"] = workerTurnBaseline{
			deliveredAt:       t0.Add(-10 * time.Second),
			lastAssistantAt:   t0.Add(-4 * time.Minute).UnixMilli(),
			msgCount:          2,
			userCount:         1,
			rawAssistantCount: 1,
		}
		sp.mu.Unlock()

		mock.setPane("wk-mon", "idle", "❯ \n  ⏵⏵ bypass permissions on · 1 background task · ↓ to manage")
		sp.tick(ctx)
		setNow(t0.Add(45 * time.Second))
		sp.tick(ctx)

		sp.mu.Lock()
		defer sp.mu.Unlock()
		if sp.st.Workers["wk-mon"].Status != workerStatusWaiting {
			t.Fatalf("status = %q, want waiting", sp.st.Workers["wk-mon"].Status)
		}
		if len(sp.st.Triggers) != 0 {
			t.Fatalf("pure monitor heartbeat must not fire waiting reminder, got %+v", sp.st.Triggers)
		}
	})

	t.Run("turn 2 waiting after turn 1 report still reminds and empty turn 2 alerts", func(t *testing.T) {
		t.Parallel()
		t0 := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
		var clkMu sync.Mutex
		curNow := t0
		setNow := func(ts time.Time) { clkMu.Lock(); curNow = ts; clkMu.Unlock() }

		_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: "wk-t2", paneID: "w7:p1", wsID: "w7", kind: "agy", status: "working", cwd: "/tmp", screen: "Turn 1..."},
		})
		sp.nowFn = func() time.Time { clkMu.Lock(); defer clkMu.Unlock(); return curNow }
		sp.workerBgRecheckInterval = 5 * time.Second
		sp.workerWaitingNotifyDelay = 30 * time.Second
		sp.st.Workers["wk-t2"] = &Worker{
			Name: "wk-t2", Kind: "agy", Cwd: "/tmp", Task: "multi-turn",
			Thread: mainThread, PaneID: "w7:p1", WorkspaceID: "w7",
			CreatedBy: routerName, CreatedAt: t0.Add(-2 * time.Minute), Status: workerStatusWorking,
		}

		// Turn 1 reports and finishes cleanly.
		if err := sp.Report("wk-t2", "Turn 1 complete"); err != nil {
			t.Fatalf("Report: %v", err)
		}
		setNow(t0.Add(2 * time.Second))
		mock.setPane("wk-t2", "done", "Turn 1 done.\n❯ \n? for shortcuts\n")
		sp.tick(ctx)

		// Turn 2 starts working without calling report and enters waiting.
		setNow(t0.Add(60 * time.Second))
		mock.setPane("wk-t2", "working", "Running Turn 2...")
		sp.tick(ctx)
		setNow(t0.Add(70 * time.Second))
		mock.setPane("wk-t2", "done", "Turn 2 proposal ready.\n❯ \n? for shortcuts · 1 task(s) · /tasks\n")
		sp.tick(ctx)

		setNow(t0.Add(105 * time.Second))
		sp.tick(ctx)

		sp.mu.Lock()
		if len(sp.st.Triggers) != 2 {
			sp.mu.Unlock()
			t.Fatalf("expected Turn 1 report + Turn 2 waiting reminder, got %d: %+v", len(sp.st.Triggers), sp.st.Triggers)
		}
		if !strings.Contains(sp.st.Triggers[1].Text, "Turn 2 proposal ready.") {
			sp.mu.Unlock()
			t.Fatalf("Turn 2 waiting reminder missing output:\n%s", sp.st.Triggers[1].Text)
		}
		sp.mu.Unlock()

		// Direct unit check on shouldAlertEmptyTurn: Turn 1 report before Turn 2 must not silence Turn 2.
		if !shouldAlertEmptyTurn(workerTurnActivity{hasUserTurn: true}, true, true, t0, t0.Add(60*time.Second), workerTurnBaseline{}) {
			t.Fatalf("Turn 1 report before Turn 2 turnAt must not suppress Turn 2 empty-output alert")
		}
		if shouldAlertEmptyTurn(workerTurnActivity{hasUserTurn: true}, true, true, t0.Add(70*time.Second), t0.Add(60*time.Second), workerTurnBaseline{}) {
			t.Fatalf("report during current turn must still suppress empty-output alert")
		}
	})

	t.Run("persisted waiting after hub restart arms and reminds once", func(t *testing.T) {
		t.Parallel()
		t0 := time.Date(2026, 12, 14, 12, 20, 0, 0, time.UTC)
		var clkMu sync.Mutex
		curNow := t0
		setNow := func(ts time.Time) { clkMu.Lock(); curNow = ts; clkMu.Unlock() }

		_, sp, _ := newWorkerErrTestEnv(t, []workerErrMockPane{
			{name: "wk-restart", paneID: "w8:p1", wsID: "w8", kind: "agy", status: "done", cwd: "/tmp", screen: "Proposal ready.\n❯ \n? for shortcuts · 1 task(s) · /tasks\n"},
		})
		sp.nowFn = func() time.Time { clkMu.Lock(); defer clkMu.Unlock(); return curNow }
		sp.workerBgRecheckInterval = 5 * time.Second
		sp.workerWaitingNotifyDelay = 30 * time.Second
		sp.st.Workers["wk-restart"] = &Worker{
			Name: "wk-restart", Kind: "agy", Cwd: "/tmp", Task: "research",
			Thread: mainThread, PaneID: "w8:p1", WorkspaceID: "w8",
			CreatedBy: routerName, CreatedAt: t0.Add(-10 * time.Minute), Status: workerStatusWaiting,
		}

		// First tick arms workerWaiting without firing immediately.
		sp.tick(ctx)
		sp.mu.Lock()
		if len(sp.st.Triggers) != 0 {
			sp.mu.Unlock()
			t.Fatalf("first recheck after restart should only arm debounce, got %+v", sp.st.Triggers)
		}
		sp.mu.Unlock()

		// Past 30s -> reminds once.
		setNow(t0.Add(30 * time.Second))
		sp.tick(ctx)
		setNow(t0.Add(60 * time.Second))
		sp.tick(ctx)

		sp.mu.Lock()
		defer sp.mu.Unlock()
		if len(sp.st.Triggers) != 1 || !strings.Contains(sp.st.Triggers[0].Text, "has been in 'waiting'") {
			t.Fatalf("expected 1 reminder for persisted waiting worker, got %+v", sp.st.Triggers)
		}
	})

	t.Run("fsm invariant validates and clears workerWaiting when leaving waiting", func(t *testing.T) {
		t.Parallel()
		now := time.Date(2026, 12, 14, 12, 30, 0, 0, time.UTC)
		sp := &Super{st: &State{Workers: map[string]*Worker{}}}
		sp.initWorkerRetryMapsLocked()
		w := &Worker{Name: "wk-fsm", Status: workerStatusWaiting}
		sp.st.Workers[w.Name] = w
		sp.workerBgCheckAt[w.Name] = now
		sp.workerWaiting[w.Name] = workerWaitingTrack{enteredAt: now}

		if errs := sp.checkWorkerStatusInvariantsLocked(w); len(errs) != 0 {
			t.Fatalf("waiting worker should satisfy invariants, got %v", errs)
		}
		if !sp.transitionWorkerLiveLocked(w, workerStatusWorking, workerTransitionLiveWorking, "", now.Add(time.Second)) {
			t.Fatalf("waiting -> working transition failed")
		}
		if _, ok := sp.workerWaiting[w.Name]; ok {
			t.Fatalf("leaving waiting must clear workerWaiting")
		}
		sp.workerWaiting[w.Name] = workerWaitingTrack{enteredAt: now}
		errs := sp.checkWorkerStatusInvariantsLocked(w)
		if len(errs) == 0 || !strings.Contains(strings.Join(errs, "; "), "must clear workerWaiting") {
			t.Fatalf("stale workerWaiting outside waiting must fail invariant, got %v", errs)
		}
	})

	t.Run("local child process waiting reminds once and dedups unchanged screen on exit", func(t *testing.T) {
		if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
			t.Skip("requires local Unix process inspection")
		}
		t.Parallel()
		pctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		t.Cleanup(cancel)
		cmd := exec.CommandContext(pctx, "sh", "-c", "sleep 30 & child=$!; echo \"$child\"; read _; kill \"$child\" 2>/dev/null; wait \"$child\" 2>/dev/null")
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = stdin.Close()
			_ = cmd.Wait()
		})
		line, err := bufio.NewReader(stdout).ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if pid, perr := strconv.Atoi(strings.TrimSpace(line)); perr != nil || pid <= 1 {
			t.Fatalf("child PID = %q, err=%v", line, perr)
		}

		t0 := time.Date(2026, 12, 14, 12, 40, 0, 0, time.UTC)
		var clkMu sync.Mutex
		curNow := t0
		setNow := func(ts time.Time) { clkMu.Lock(); curNow = ts; clkMu.Unlock() }

		const pane = "w9:p1"
		node := &gcMockNode{
			panes: []gcMockPane{{
				name: "wk-proc", paneID: pane, wsID: "w9", kind: "codex", status: "done",
				screen: "Finished read-only analysis.\n› \n",
			}},
			processInfo: map[string]PaneProcessInfo{pane: {ShellPID: cmd.Process.Pid}},
		}
		_, sp := newWorkerGCTestEnv(t, node, nil)
		sp.nowFn = func() time.Time { clkMu.Lock(); defer clkMu.Unlock(); return curNow }
		sp.workerBgRecheckInterval = 5 * time.Second
		sp.workerWaitingNotifyDelay = 30 * time.Second
		sp.st.Workers["wk-proc"] = &Worker{
			Name: "wk-proc", Kind: "codex", Cwd: "/tmp", Task: "read-only check",
			Thread: mainThread, PaneID: pane, WorkspaceID: "w9",
			CreatedBy: routerName, CreatedAt: t0.Add(-time.Minute), Status: workerStatusWorking,
		}

		// Settles into waiting because of live local child process (no background footer).
		sp.tick(pctx)
		sp.mu.Lock()
		if sp.st.Workers["wk-proc"].Status != workerStatusWaiting || len(sp.st.Triggers) != 0 {
			sp.mu.Unlock()
			t.Fatalf("expected silent waiting entry, got status=%q triggers=%+v", sp.st.Workers["wk-proc"].Status, sp.st.Triggers)
		}
		sp.mu.Unlock()

		// Past 30s -> emits 1 reminder carrying screen tail.
		setNow(t0.Add(30 * time.Second))
		sp.tick(pctx)
		sp.mu.Lock()
		if len(sp.st.Triggers) != 1 || !strings.Contains(sp.st.Triggers[0].Text, "Finished read-only analysis.") {
			sp.mu.Unlock()
			t.Fatalf("expected 1 reminder with screen tail, got %+v", sp.st.Triggers)
		}
		sp.mu.Unlock()

		// Stop the child process so paneHasLocalWork returns false while screen stays unchanged.
		_ = stdin.Close()
		_ = cmd.Wait()
		setNow(t0.Add(45 * time.Second))
		sp.tick(pctx)

		sp.mu.Lock()
		defer sp.mu.Unlock()
		if sp.st.Workers["wk-proc"].Status != workerStatusDone {
			t.Fatalf("status after child exit = %q, want done", sp.st.Workers["wk-proc"].Status)
		}
		if len(sp.st.Triggers) != 1 {
			t.Fatalf("unchanged screen after waiting reminder must not duplicate finished-a-turn, got %d: %+v", len(sp.st.Triggers), sp.st.Triggers)
		}
	})
}
