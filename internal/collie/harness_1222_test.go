package collie

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// 1. tickRouter settlement-before-dispatch & hard auto-compact red line (P0)
// ---------------------------------------------------------------------------

func TestHarness1222TickRouterSettlementAndHardCompactRedLine(t *testing.T) {
	t.Parallel()

	newTickRouterEnv := func(t *testing.T, used, window, autoCompact int, screen string) (*Super, *workerErrMockHerdr, string, time.Time) {
		t.Helper()
		_, sp, mock, _ := newQuotaFallbackTestEnv(t, screen)
		now := time.Now()
		sp.nowFn = func() time.Time { return now }
		sp.routerDebounceDisabled = true
		sp.st.Settings.RouterKind = "cursor"
		sp.st.Settings.RotatePct = 75
		sp.routerLaunchAt = now.Add(-15 * time.Minute)
		sp.routerLaunching = false

		sid := "cur-tick-1222"
		curDir := filepath.Join(sp.dir, "transcripts", "cursor")
		if err := os.MkdirAll(curDir, 0o700); err != nil {
			t.Fatal(err)
		}
		logPath := filepath.Join(curDir, sid+".jsonl")
		lines := []string{
			`{"type":"user","text":"previous turn"}`,
			`{"type":"assistant","text":"previous turn done"}`,
			fmt.Sprintf(`{"type":"usage","used":%d,"window":%d}`, used, window),
		}
		if err := os.WriteFile(logPath, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := writeACPPaneMeta(curDir, acpPaneMeta{
			PaneID: "w1:p1", SessionID: sid, Path: logPath, Cwd: sp.routerDir(),
		}); err != nil {
			t.Fatal(err)
		}
		if autoCompact > 0 {
			sp.st.Settings.EngineOverrides = map[string]EngineLaunchOverride{
				"cursor": {
					ContextWindow:     window,
					AutoCompactWindow: autoCompact,
				},
			}
		}
		mock.mu.Lock()
		mock.panes[0].kind = "cursor"
		mock.panes[0].status = "idle"
		mock.panes[0].session = sid
		mock.mu.Unlock()
		return sp, mock, sid, now
	}

	t.Run("0-tick concurrent traffic settles routerAskedAt and refreshes routerUsage before dispatch", func(t *testing.T) {
		t.Parallel()
		// 280K >= 272K default soft ceiling, no AutoCompactWindow set.
		sp, mock, _, now := newTickRouterEnv(t, 280000, 1000000, 0, "❯ \n")

		// Simulate just-finished turn: routerAskedAt is still non-zero (>4s old),
		// and cached sp.routerUsage is stale (0) while disk transcript holds 280K.
		sp.mu.Lock()
		sp.routerAskedAt = now.Add(-10 * time.Second)
		sp.routerUsage = ctxUsage{}
		bg := sp.ingestLocked("worker", mainThread, "wk-bg", "report from wk-bg:\nall green", "", routerName, "wk-bg")
		sp.mu.Unlock()

		sp.tickRouter(context.Background())

		sp.mu.Lock()
		ho := sp.handover
		bgStatus := bg.Status
		usageUsed := sp.routerUsage.Used
		askedZero := sp.routerAskedAt.IsZero()
		sp.mu.Unlock()

		if !askedZero {
			t.Fatal("expected routerSettled to clear routerAskedAt before dispatchRouterTick")
		}
		if usageUsed != 280000 {
			t.Fatalf("expected refreshed routerUsage.Used=280000, got %d", usageUsed)
		}
		if ho == nil {
			t.Fatal("expected handover to start immediately instead of being starved by 0-tick background traffic")
		}
		if bgStatus != "queued" {
			t.Fatalf("background trigger must remain queued during handover, got status=%q", bgStatus)
		}
		mock.mu.Lock()
		prompts := append([]struct{ target, text string }(nil), mock.prompts...)
		mock.mu.Unlock()
		if len(prompts) != 1 || !strings.Contains(prompts[0].text, "[collie] Handover.") {
			t.Fatalf("expected single handover prompt, got %+v", prompts)
		}
	})

	t.Run("hard auto-compact red line preempts queued human messages while soft-cap band keeps human priority", func(t *testing.T) {
		t.Parallel()
		// AutoCompactWindow=400K -> safeAutoCompactTokens(400000) = 328000.
		// Soft cap = 272000.
		if got := safeAutoCompactTokens(400000); got != 328000 {
			t.Fatalf("safeAutoCompactTokens(400000) = %d, want 328000", got)
		}

		// Case A: 280K (above 272K soft cap, below 328K hard red line) -> human message still goes first.
		spSoft, mockSoft, _, nowSoft := newTickRouterEnv(t, 280000, 1000000, 400000, "❯ \n")
		spSoft.mu.Lock()
		spSoft.routerAskedAt = nowSoft.Add(-10 * time.Second)
		humanSoft := spSoft.ingestLocked("chat", mainThread, "you", "quick question", "", routerName, "")
		spSoft.mu.Unlock()

		spSoft.tickRouter(context.Background())

		spSoft.mu.Lock()
		hoSoft := spSoft.handover
		hSoftStatus := humanSoft.Status
		spSoft.mu.Unlock()
		if hoSoft != nil {
			t.Fatalf("soft-cap band must keep human message priority over handover, got handover=%+v", hoSoft)
		}
		if hSoftStatus != "delivered" {
			t.Fatalf("human message in soft-cap band status = %q, want delivered", hSoftStatus)
		}
		mockSoft.mu.Lock()
		softPrompts := len(mockSoft.prompts)
		mockSoft.mu.Unlock()
		if softPrompts != 1 {
			t.Fatalf("expected 1 delivered human prompt, got %d", softPrompts)
		}

		// Case B: 330K (>= 328K hard auto-compact red line) -> handover unconditionally preempts queued human message.
		spHard, mockHard, _, nowHard := newTickRouterEnv(t, 330000, 1000000, 400000, "❯ \n")
		spHard.mu.Lock()
		spHard.routerAskedAt = nowHard.Add(-10 * time.Second)
		humanHard := spHard.ingestLocked("chat", mainThread, "you", "urgent ask", "", routerName, "")
		spHard.mu.Unlock()

		spHard.tickRouter(context.Background())

		spHard.mu.Lock()
		hoHard := spHard.handover
		hHardStatus := humanHard.Status
		spHard.mu.Unlock()
		if hoHard == nil {
			t.Fatal("hard auto-compact red line must trigger handover even with queued human message")
		}
		if hHardStatus != "queued" {
			t.Fatalf("human message must stay queued in SQLite during hard-red-line handover, got status=%q", hHardStatus)
		}
		mockHard.mu.Lock()
		hardPrompts := append([]struct{ target, text string }(nil), mockHard.prompts...)
		mockHard.mu.Unlock()
		if len(hardPrompts) != 1 || !strings.Contains(hardPrompts[0].text, "[collie] Handover.") {
			t.Fatalf("expected only handover prompt above hard red line, got %+v", hardPrompts)
		}
	})

	t.Run("zero-regression: 4s debounce, routerPendingAck lock, and routerRetrying hold background triggers", func(t *testing.T) {
		t.Parallel()
		errScreen := "reply with collie reply if needed.\nAPI Error: 503 Service Unavailable\n❯ \n"
		sp, mock, _, now := newTickRouterEnv(t, 50000, 1000000, 0, errScreen)
		t.Cleanup(sp.cancelRouterRetry)
		sp.routerQuickRetryWaits = []time.Duration{time.Hour}
		// Remove clean assistant transcript so routerSettled inspects PTY error screen.
		logPath := filepath.Join(sp.dir, "transcripts", "cursor", "cur-tick-1222.jsonl")
		_ = os.WriteFile(logPath, []byte(`{"type":"user","text":"prev"}`+"\n"), 0o600)

		// 1) Within 4s debounce: routerSettled must NOT clear routerAskedAt.
		sp.mu.Lock()
		recentAsked := now.Add(-1 * time.Second)
		sp.routerAskedAt = recentAsked
		sp.mu.Unlock()
		sp.routerSettled(context.Background(), "w1:p1")
		sp.mu.Lock()
		stillAsked := sp.routerAskedAt
		sp.mu.Unlock()
		if !stillAsked.Equal(recentAsked) {
			t.Fatalf("4s debounce violated: routerAskedAt changed from %v to %v", recentAsked, stillAsked)
		}

		// 2) Non-empty routerPendingAck: routerSettled must NOT clear routerAskedAt.
		sp.mu.Lock()
		oldAsked := now.Add(-10 * time.Second)
		sp.routerAskedAt = oldAsked
		sp.routerPendingAck = []pendingRouterDelivery{{Seq: 1, DeliveredAt: oldAsked, PaneID: "w1:p1"}}
		sp.mu.Unlock()
		sp.routerSettled(context.Background(), "w1:p1")
		sp.mu.Lock()
		stillLocked := sp.routerAskedAt
		sp.routerPendingAck = nil
		sp.mu.Unlock()
		if !stillLocked.Equal(oldAsked) {
			t.Fatalf("routerPendingAck lock violated: routerAskedAt = %v, want %v", stillLocked, oldAsked)
		}

		// 3) Past 4s debounce with transient 503 error: tickRouter runs routerSettled
		//    which sets routerRetrying=true, and dispatchRouterTick must NOT preemptively
		//    dispatch the queued background trigger (even if routerStale were true).
		sp.mu.Lock()
		bg := sp.ingestLocked("timer", mainThread, "tm-1", "periodic check", "", routerName, "")
		sp.mu.Unlock()

		sp.tickRouter(context.Background())

		sp.mu.Lock()
		retrying := sp.routerRetrying
		bgStatus := bg.Status
		sp.mu.Unlock()
		if !retrying {
			t.Fatal("expected routerSettled to arm silent retry (routerRetrying=true)")
		}
		if bgStatus != "queued" {
			t.Fatalf("dispatchRouterTick must hold background trigger when routerRetrying=true, got %q", bgStatus)
		}
		// Even with stale=true directly into dispatchRouterTick, retrying=true still holds background triggers.
		live := map[string]liveAgent{routerName: {Name: routerName, Pane: "w1:p1", Kind: "cursor", Status: "working"}}
		sp.dispatchRouterTick(context.Background(), context.Background(), live, []*Trigger{bg}, true, now)
		mock.mu.Lock()
		pCount := len(mock.prompts)
		mock.mu.Unlock()
		if pCount != 0 {
			t.Fatalf("expected 0 prompts dispatched while routerRetrying=true, got %d", pCount)
		}
	})
}

// ---------------------------------------------------------------------------
// 2. --oneshot ceremony removal, transcript fallback, send auto-resume, 64ch name
// ---------------------------------------------------------------------------

func TestHarness1222OneShotCeremonyAndHibernationContinuity(t *testing.T) {
	t.Parallel()

	t.Run("oneshot report header tags auto-hibernating vs hibernated and excludes BLOCKED", func(t *testing.T) {
		t.Parallel()
		sp, _, _ := newPendingTestEnv(t)
		now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
		sp.nowFn = func() time.Time { return now }

		sp.mu.Lock()
		wkOS := &Worker{
			Name: "wk-oneshot", Kind: "codex", Cwd: sp.dir, Thread: mainThread,
			PaneID: "w1:p1", WorkspaceID: "w1", Session: "sess-os", Status: workerStatusWorking,
			OneShot: true, CreatedAt: now.Add(-time.Minute),
		}
		sp.installWorkerGenerationLocked(wkOS)
		wkNormal := &Worker{
			Name: "wk-normal", Kind: "codex", Cwd: sp.dir, Thread: mainThread,
			PaneID: "w2:p1", WorkspaceID: "w2", Session: "sess-norm", Status: workerStatusWorking,
			OneShot: false, CreatedAt: now.Add(-time.Minute),
		}
		sp.installWorkerGenerationLocked(wkNormal)
		sp.mu.Unlock()

		// 1) Normal report from --oneshot worker while active -> oneshot(auto-hibernating).
		if err := sp.reportWorkerWithOpts("wk-oneshot", "", "patch verified", false); err != nil {
			t.Fatalf("report oneshot: %v", err)
		}
		sp.mu.Lock()
		trOS := sp.st.Triggers[len(sp.st.Triggers)-1]
		if got := sp.resolveRouterReportOneShotStateLocked(trOS); got != "auto-hibernating" {
			sp.mu.Unlock()
			t.Fatalf("active oneshot report state = %q, want auto-hibernating", got)
		}
		sp.mu.Unlock()
		promptAuto := formatDeliverPrompt(routerName, false, "", 0, "collie", []*Trigger{trOS})
		if !strings.Contains(promptAuto, " · oneshot(auto-hibernating) · ") {
			t.Fatalf("expected oneshot(auto-hibernating) header tag, got:\n%s", promptAuto)
		}

		// 2) Once the worker finishes hibernating -> oneshot(hibernated).
		sp.mu.Lock()
		wkOS.Ended = true
		wkOS.Stopped = false
		wkOS.Hibernating = false
		wkOS.Status = workerStatusDone
		wkOS.PaneID = ""
		wkOS.WorkspaceID = ""
		resolved := sp.resolveRouterReportOneShotStateLocked(trOS)
		sp.mu.Unlock()
		if resolved != "hibernated" {
			t.Fatalf("hibernated oneshot report state = %q, want hibernated", resolved)
		}
		cpHib := *trOS
		cpHib.Meta = cloneStringMap(trOS.Meta)
		cpHib.Meta[triggerMetaOneShotState] = resolved
		promptHib := formatDeliverPrompt(routerName, false, "", 0, "collie", []*Trigger{&cpHib})
		if !strings.Contains(promptHib, " · oneshot(hibernated) · ") {
			t.Fatalf("expected oneshot(hibernated) header tag, got:\n%s", promptHib)
		}

		// 2b) Ended + failed worker must NOT resolve as hibernated.
		sp.mu.Lock()
		wkOS.Status = workerStatusFailed
		failedState := sp.resolveRouterReportOneShotStateLocked(trOS)
		wkOS.Status = workerStatusDone
		sp.mu.Unlock()
		if failedState != "" {
			t.Fatalf("ended+failed worker must not tag hibernated, got %q", failedState)
		}

		// 3) BLOCKED report from --oneshot worker -> MUST NOT tag auto-hibernating.
		sp.mu.Lock()
		wkOS.Ended = false
		wkOS.Status = workerStatusWorking
		wkOS.PaneID = "w1:p1"
		sp.mu.Unlock()
		if err := sp.reportWorkerWithOpts("wk-oneshot", "", "BLOCKED: need prod permission", false); err != nil {
			t.Fatalf("report blocked: %v", err)
		}
		sp.mu.Lock()
		trBlocked := sp.st.Triggers[len(sp.st.Triggers)-1]
		blockedState := sp.resolveRouterReportOneShotStateLocked(trBlocked)
		sp.mu.Unlock()
		if blockedState != "" || trBlocked.Meta[triggerMetaOneShotState] != "" {
			t.Fatalf("BLOCKED report must not set oneshot state: resolved=%q meta=%v", blockedState, trBlocked.Meta)
		}
		promptBlocked := formatDeliverPrompt(routerName, false, "", 0, "collie", []*Trigger{trBlocked})
		if strings.Contains(promptBlocked, "oneshot(") {
			t.Fatalf("BLOCKED report header must not include oneshot tag:\n%s", promptBlocked)
		}

		// 4) Non-oneshot normal report -> no tag; report --done -> auto-hibernating tag.
		if err := sp.reportWorkerWithOpts("wk-normal", "", "progress update", false); err != nil {
			t.Fatalf("report normal: %v", err)
		}
		sp.mu.Lock()
		trNorm := sp.st.Triggers[len(sp.st.Triggers)-1]
		sp.mu.Unlock()
		if strings.Contains(formatDeliverPrompt(routerName, false, "", 0, "collie", []*Trigger{trNorm}), "oneshot(") {
			t.Fatal("non-oneshot regular report must not emit oneshot tag")
		}
		if err := sp.reportWorkerWithOpts("wk-normal", "", "all done", true); err != nil {
			t.Fatalf("report --done: %v", err)
		}
		sp.mu.Lock()
		trDone := sp.st.Triggers[len(sp.st.Triggers)-1]
		sp.mu.Unlock()
		if !strings.Contains(formatDeliverPrompt(routerName, false, "", 0, "collie", []*Trigger{trDone}), " · oneshot(auto-hibernating) · ") {
			t.Fatal("report --done should emit oneshot(auto-hibernating) tag")
		}

		// 5) ROUTER.md explicitly states stopping only non-oneshot done workers.
		if err := sp.writeRouterFiles(); err != nil {
			t.Fatalf("writeRouterFiles: %v", err)
		}
		docBytes, err := os.ReadFile(filepath.Join(sp.routerDir(), "ROUTER.md"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(docBytes), "`stop` only non-oneshot done workers") {
			t.Fatalf("ROUTER.md missing non-oneshot stop guidance:\n%s", string(docBytes))
		}
	})

	t.Run("readWorkerScreen falls back to local transcript for done/gone workers with owner auth and Show hints", func(t *testing.T) {
		t.Parallel()
		sp, _, _ := newPendingTestEnv(t)
		srv := sp.s
		srv.token = "owner-tok"
		now := time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC)
		sp.nowFn = func() time.Time { return now }

		sess := "pi-done-fallback-1"
		writeACPTestTranscript(t, sp, "pi", sess, "w9:p1", []map[string]any{
			{"type": "user", "text": "check build pipeline"},
			{"type": "tool", "id": "t1", "title": "Bash", "kind": "command", "input": "go test ./...", "output": "ok", "status": "completed"},
			{"type": "assistant", "text": "Build green across all packages.\nLine two summary."},
		})

		sp.mu.Lock()
		sp.st.Workers["wk-done-fb"] = &Worker{
			Name: "wk-done-fb", Kind: "pi", Cwd: sp.dir, Thread: mainThread,
			Session: sess, Status: workerStatusDone, Ended: true, CreatedAt: now.Add(-10 * time.Minute),
		}
		sp.st.Workers["wk-gone-notx"] = &Worker{
			Name: "wk-gone-notx", Kind: "pi", Cwd: sp.dir, Thread: mainThread,
			Session: "", Status: workerStatusGone, Ended: true, Stopped: true, CreatedAt: now.Add(-10 * time.Minute),
		}
		sp.mu.Unlock()

		// 1) Show() for hibernated/ended workers prints transcript/resume hint instead of live terminal hint.
		showDone, ok := sp.Show("wk-done-fb")
		if !ok {
			t.Fatal("Show(wk-done-fb) failed")
		}
		if !strings.Contains(showDone, "transcript: collie show --screen wk-done-fb --lines 80") ||
			!strings.Contains(showDone, "collie send wk-done-fb") ||
			strings.Contains(showDone, "terminal: ") {
			t.Fatalf("ended worker Show() hint mismatch:\n%s", showDone)
		}
		showNoSess, ok := sp.Show("wk-gone-notx")
		if !ok || !strings.Contains(showNoSess, "no resumable session") {
			t.Fatalf("sessionless ended worker Show() hint mismatch:\n%s", showNoSess)
		}

		// 2) Owner request to ?screen=1 gets 200 with [transcript fallback] + structured lines.
		mux := http.NewServeMux()
		mux.HandleFunc("GET /api/super/show/{id}", srv.superShow)

		reqOwner := httptest.NewRequest(http.MethodGet, "/api/super/show/wk-done-fb?screen=1&lines=20", nil)
		reqOwner.Header.Set("Authorization", "Bearer owner-tok")
		recOwner := httptest.NewRecorder()
		mux.ServeHTTP(recOwner, reqOwner)
		if recOwner.Code != http.StatusOK {
			t.Fatalf("owner ?screen=1 = %d body=%s, want 200", recOwner.Code, recOwner.Body.String())
		}
		body := recOwner.Body.String()
		for _, want := range []string{
			"[transcript fallback] worker wk-done-fb has no live terminal pane",
			"[user] check build pipeline",
			"[tool] Bash: go test ./...",
			"[assistant] Build green across all packages.",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("transcript fallback missing %q:\n%s", want, body)
			}
		}

		// 3) ?with_screen=1 includes screen (transcript, ...) section.
		reqWith := httptest.NewRequest(http.MethodGet, "/api/super/show/wk-done-fb?with_screen=1", nil)
		reqWith.Header.Set("Authorization", "Bearer owner-tok")
		recWith := httptest.NewRecorder()
		mux.ServeHTTP(recWith, reqWith)
		if recWith.Code != http.StatusOK || !strings.Contains(recWith.Body.String(), "screen (transcript,") ||
			!strings.Contains(recWith.Body.String(), "[transcript fallback]") {
			t.Fatalf("owner ?with_screen=1 = %d body=%s", recWith.Code, recWith.Body.String())
		}

		// 4) Non-owner request (no owner token / guest) MUST still be rejected with 403.
		reqGuest := httptest.NewRequest(http.MethodGet, "/api/super/show/wk-done-fb?screen=1", nil)
		recGuest := httptest.NewRecorder()
		mux.ServeHTTP(recGuest, reqGuest)
		if recGuest.Code != http.StatusForbidden {
			t.Fatalf("non-owner ?screen=1 = %d, want 403", recGuest.Code)
		}

		// 5) Worker without local transcript still returns 409 Conflict.
		reqNoTx := httptest.NewRequest(http.MethodGet, "/api/super/show/wk-gone-notx?screen=1", nil)
		reqNoTx.Header.Set("Authorization", "Bearer owner-tok")
		recNoTx := httptest.NewRecorder()
		mux.ServeHTTP(recNoTx, reqNoTx)
		if recNoTx.Code != http.StatusConflict {
			t.Fatalf("sessionless worker ?screen=1 = %d body=%s, want 409", recNoTx.Code, recNoTx.Body.String())
		}

		// 6) Ended sessionless native worker with stale PaneID must NOT heuristically guess another transcript in Cwd.
		claudeProj := filepath.Join(srv.home, ".claude", "projects", claudeProjectSlug(sp.dir))
		if err := os.MkdirAll(claudeProj, 0o700); err != nil {
			t.Fatal(err)
		}
		unrelated := filepath.Join(claudeProj, "unrelated-sess.jsonl")
		if err := os.WriteFile(unrelated, []byte(`{"type":"user","message":{"role":"user","content":"secret other session"}}`+"\n"+
			`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"private answer"}]}}`+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		sp.mu.Lock()
		sp.st.Workers["wk-native-nosess"] = &Worker{
			Name: "wk-native-nosess", Kind: "claude", Cwd: sp.dir, Thread: mainThread,
			PaneID: "w77:p1", Session: "", Status: workerStatusGone, Ended: true, CreatedAt: now.Add(-10 * time.Minute),
		}
		sp.mu.Unlock()
		reqNativeNoSess := httptest.NewRequest(http.MethodGet, "/api/super/show/wk-native-nosess?screen=1", nil)
		reqNativeNoSess.Header.Set("Authorization", "Bearer owner-tok")
		recNativeNoSess := httptest.NewRecorder()
		mux.ServeHTTP(recNativeNoSess, reqNativeNoSess)
		if recNativeNoSess.Code != http.StatusConflict {
			t.Fatalf("sessionless ended native worker must not guess unrelated transcript: code=%d body=%s", recNativeNoSess.Code, recNativeNoSess.Body.String())
		}

		// 7) Oversized assistant transcript output is bounded cleanly to valid UTF-8 tail.
		huge := formatWorkerTranscriptFallback(&Worker{Name: "wk-big", Status: workerStatusDone, Ended: true}, "s-big", []*Message{
			{Kind: "assistant", Text: strings.Repeat("中", 90000) + "TAIL_MARKER"},
		}, 80)
		if len(huge) > 132<<10 || !strings.Contains(huge, "... (truncated)") || !strings.Contains(huge, "TAIL_MARKER") {
			t.Fatalf("oversized fallback not properly tail-bounded: len=%d", len(huge))
		}
	})

	t.Run("superSend transparently resumes hibernated worker with session, preserves 404/409 boundaries", func(t *testing.T) {
		t.Parallel()
		local := &gcMockNode{}
		srv, sp := newWorkerGCTestEnv(t, local, nil)
		// Configure a local standalone TUI plugin so spawnWithOptions launches cleanly against mock herdr.
		binDir := filepath.Join(srv.home, "bin")
		if err := os.MkdirAll(binDir, 0o700); err != nil {
			t.Fatal(err)
		}
		exe := writeExecutable(t, binDir, "fake-send-tui", "#!/bin/sh\nexit 0\n")
		agentsDir := filepath.Join(sp.dir, "agents")
		if err := os.MkdirAll(agentsDir, 0o700); err != nil {
			t.Fatal(err)
		}
		manifest := `{"id":"mocktui","label":"Mock TUI","protocol":"tui","command":"` + exe + `"}`
		if err := os.WriteFile(filepath.Join(agentsDir, "mocktui.json"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}

		// Upgrade mock herdr socket to handle workspace.create + pane.send_text + agent.get for spawn.
		sock := filepath.Join(t.TempDir(), "resume-herdr.sock")
		ln, err := net.Listen("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		var rpcMu sync.Mutex
		var launchCmd string
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go func(conn net.Conn) {
					defer conn.Close()
					sc := bufio.NewScanner(conn)
					sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
					for sc.Scan() {
						var req struct {
							ID     any            `json:"id"`
							Method string         `json:"method"`
							Params map[string]any `json:"params"`
						}
						if json.Unmarshal(sc.Bytes(), &req) != nil {
							continue
						}
						var res any = map[string]any{"ok": true}
						switch req.Method {
						case "workspace.create":
							res = map[string]any{
								"workspace": map[string]any{"workspace_id": "w-res"},
								"root_pane": map[string]any{"pane_id": "w-res:p1"},
							}
						case "pane.send_input", "pane.send_text":
							rpcMu.Lock()
							launchCmd, _ = req.Params["text"].(string)
							rpcMu.Unlock()
						case "agent.get":
							res = map[string]any{"agent": map[string]any{"pane_id": "w-res:p1", "agent": "mocktui", "agent_status": "idle"}}
						case "pane.read":
							res = map[string]any{"read": map[string]any{"text": "❯ \n"}}
						}
						resp, _ := json.Marshal(map[string]any{"id": req.ID, "ok": true, "result": res})
						_, _ = conn.Write(append(resp, '\n'))
					}
				}(c)
			}
		}()
		srv.herdr = newHerdr(sock, "hub", srv.home)

		now := time.Now()
		sp.mu.Lock()
		sp.st.Workers["wk-hib"] = &Worker{
			Name: "wk-hib", Kind: "mocktui", Cwd: sp.dir, Thread: mainThread,
			Session: "sess-resume-42", Status: workerStatusDone, Ended: true, OneShot: true,
			CreatedAt: now.Add(-5 * time.Minute),
		}
		sp.st.Workers["wk-nosess"] = &Worker{
			Name: "wk-nosess", Kind: "mocktui", Cwd: sp.dir, Thread: mainThread,
			Session: "", Status: workerStatusDone, Ended: true,
			CreatedAt: now.Add(-5 * time.Minute),
		}
		wkStopping := &Worker{
			Name: "wk-stopping", Kind: "mocktui", Cwd: sp.dir, Thread: mainThread,
			Session: "sess-stop-1", Status: workerStatusWorking, PaneID: "w-s:p1", WorkspaceID: "w-s",
			CreatedAt: now.Add(-5 * time.Minute),
		}
		sp.installWorkerGenerationLocked(wkStopping)
		sp.beginWorkerStopLocked(wkStopping, now)
		sp.mu.Unlock()

		postSend := func(to, text string) *httptest.ResponseRecorder {
			payload, _ := json.Marshal(map[string]any{"to": to, "text": text})
			req := httptest.NewRequest(http.MethodPost, "/api/super/send", bytes.NewReader(payload))
			rec := httptest.NewRecorder()
			srv.superSend(rec, req)
			return rec
		}

		// 1) No session -> still 404.
		if rec := postSend("wk-nosess", "follow up"); rec.Code != http.StatusNotFound {
			t.Fatalf("send to sessionless hibernated worker = %d body=%s, want 404", rec.Code, rec.Body.String())
		}

		// 1b) Failed/error ended worker even WITH session -> must NOT auto-resume (still 404).
		sp.mu.Lock()
		sp.st.Workers["wk-failed-sess"] = &Worker{
			Name: "wk-failed-sess", Kind: "mocktui", Cwd: sp.dir, Thread: mainThread,
			Session: "sess-fail-1", Status: workerStatusFailed, Ended: true, CreatedAt: now.Add(-5 * time.Minute),
		}
		sp.st.Workers["wk-error-sess"] = &Worker{
			Name: "wk-error-sess", Kind: "mocktui", Cwd: sp.dir, Thread: mainThread,
			Session: "sess-err-1", Status: workerStatusError, Ended: true, CreatedAt: now.Add(-5 * time.Minute),
		}
		sp.mu.Unlock()
		if rec := postSend("wk-failed-sess", "retry"); rec.Code != http.StatusNotFound {
			t.Fatalf("send to failed ended worker = %d body=%s, want 404", rec.Code, rec.Body.String())
		}
		if rec := postSend("wk-error-sess", "retry"); rec.Code != http.StatusNotFound {
			t.Fatalf("send to error ended worker = %d body=%s, want 404", rec.Code, rec.Body.String())
		}

		// 1c) Concurrent superSend while another auto-resume is in-flight -> 409 Conflict.
		sp.mu.Lock()
		sp.workerSendResuming = map[string]bool{"wk-hib": true}
		sp.mu.Unlock()
		if rec := postSend("wk-hib", "concurrent msg"); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "resuming") {
			t.Fatalf("concurrent send while resuming = %d body=%s, want 409 resuming", rec.Code, rec.Body.String())
		}
		sp.mu.Lock()
		delete(sp.workerSendResuming, "wk-hib")
		sp.mu.Unlock()

		// 2) Same-generation stop in flight -> still 409 stopping.
		if rec := postSend("wk-stopping", "follow up"); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "stopping") {
			t.Fatalf("send to stopping worker = %d body=%s, want 409 stopping", rec.Code, rec.Body.String())
		}

		// 3) Hibernated worker with valid session -> transparently resumed (202) and brief queued.
		rec := postSend("wk-hib", "please also verify edge case")
		if rec.Code != http.StatusAccepted {
			t.Fatalf("send to hibernated worker = %d body=%s, want 202", rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode send resume resp: %v", err)
		}
		if out["resumed"] != true || out["status"] != "resumed" || out["session"] != "sess-resume-42" {
			t.Fatalf("unexpected auto-resume response: %+v", out)
		}
		sp.mu.Lock()
		resumedWk := sp.st.Workers["wk-hib"]
		resumedActive := resumedWk != nil && !resumedWk.Ended && resumedWk.Session == "sess-resume-42" && resumedWk.OneShot
		sp.mu.Unlock()
		if !resumedActive {
			t.Fatalf("expected wk-hib to be active with preserved session/oneshot, got %+v", resumedWk)
		}
		rpcMu.Lock()
		gotCmd := launchCmd
		rpcMu.Unlock()
		if !strings.Contains(gotCmd, "fake-send-tui") {
			t.Fatalf("expected resumed launch command, got %q", gotCmd)
		}
	})

	t.Run("nameRe accepts up to 64 chars and rejects 65 chars", func(t *testing.T) {
		t.Parallel()
		name50 := "a" + strings.Repeat("b", 49)
		name64 := "a" + strings.Repeat("c", 63)
		name65 := "a" + strings.Repeat("d", 64)
		if !nameRe.MatchString(name50) || !nameRe.MatchString(name64) {
			t.Fatalf("expected 50-char and 64-char names to match nameRe")
		}
		if nameRe.MatchString(name65) {
			t.Fatalf("expected 65-char name to fail nameRe")
		}

		srv := &Server{home: t.TempDir()}
		payload, _ := json.Marshal(map[string]any{"kind": "codex", "name": name65, "cwd": srv.home})
		req := httptest.NewRequest(http.MethodPost, "/api/agents", bytes.NewReader(payload))
		rec := httptest.NewRecorder()
		srv.launchAgent(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "max 64") {
			t.Fatalf("65-char launchAgent = %d body=%s, want 400 (max 64)", rec.Code, rec.Body.String())
		}
	})
}

// ---------------------------------------------------------------------------
// 3. Remote plugin bypass/effort, Pi/ACP multimodal & -32603, worker self-heal
// ---------------------------------------------------------------------------

func TestHarness1222RemotePluginBypassArgOrderAndSupportsEffort(t *testing.T) {
	t.Parallel()

	remoteHome := t.TempDir()
	remoteData := filepath.Join(remoteHome, ".collie")
	remoteAgents := filepath.Join(remoteData, "agents")
	remoteBin := filepath.Join(remoteHome, "bin")
	workDir := filepath.Join(remoteHome, "repo")
	for _, d := range []string{remoteAgents, remoteBin, workDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	exe := writeExecutable(t, remoteBin, "custom-tui-cli", "#!/bin/sh\nexit 0\n")
	// Plugin defines effort_flag WITHOUT a static efforts slice!
	manifest := map[string]any{
		"id":          "remote-tui",
		"label":       "Remote TUI",
		"protocol":    "tui",
		"command":     exe,
		"model_flag":  "--model",
		"effort_flag": "--reasoning",
		"bypass_args": []string{"--yolo"},
		"bypass_env":  map[string]string{"REMOTE_BYPASS_MODE": "1"},
		"detect_as":   "codex",
	}
	mb, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(remoteAgents, "remote-tui.json"), mb, 0o600); err != nil {
		t.Fatal(err)
	}

	sock := filepath.Join(t.TempDir(), "remote-node-herdr.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var cmdMu sync.Mutex
	var sentCmds []string
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				sc := bufio.NewScanner(conn)
				sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
				for sc.Scan() {
					var req struct {
						ID     any            `json:"id"`
						Method string         `json:"method"`
						Params map[string]any `json:"params"`
					}
					if json.Unmarshal(sc.Bytes(), &req) != nil {
						continue
					}
					var res any = map[string]any{"ok": true}
					switch req.Method {
					case "workspace.create":
						res = map[string]any{
							"workspace": map[string]any{"workspace_id": "rw1"},
							"root_pane": map[string]any{"pane_id": "rw1:p1"},
						}
					case "pane.send_input", "pane.send_text":
						txt, _ := req.Params["text"].(string)
						cmdMu.Lock()
						sentCmds = append(sentCmds, txt)
						cmdMu.Unlock()
					case "agent.get":
						res = map[string]any{"agent": map[string]any{"pane_id": "rw1:p1", "agent": "codex", "agent_status": "idle"}}
					case "pane.read":
						res = map[string]any{"read": map[string]any{"text": "❯ \n"}}
					}
					resp, _ := json.Marshal(map[string]any{"id": req.ID, "ok": true, "result": res})
					_, _ = conn.Write(append(resp, '\n'))
				}
			}(c)
		}
	}()

	remoteSrv := &Server{
		herdr:   newHerdr(sock, "remotebox", remoteHome),
		home:    remoteHome,
		dataDir: remoteData,
		node:    true,
	}
	remoteTS := httptest.NewServer(remoteSrv.NodeRoutes())
	defer remoteTS.Close()

	tunnelClient := &http.Client{
		Transport: pluginRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			u := *req.URL
			base, _ := req.URL.Parse(remoteTS.URL)
			u.Scheme = base.Scheme
			u.Host = base.Host
			out := req.Clone(req.Context())
			out.URL = &u
			out.RequestURI = ""
			return remoteTS.Client().Transport.RoundTrip(out)
		}),
	}

	hubHome := t.TempDir()
	hubData := filepath.Join(hubHome, ".collie")
	_ = os.MkdirAll(hubData, 0o700)
	hubSrv := &Server{
		herdr:   newHerdr(filepath.Join(hubHome, "unused.sock"), "hub", hubHome),
		home:    hubHome,
		dataDir: hubData,
		token:   "tok",
	}
	hubSrv.herdr.attach(&Machine{
		ID:           "node-r1",
		Name:         "buildbox",
		Home:         remoteHome,
		Online:       true,
		PluginAgents: []string{"remote-tui"},
		client:       tunnelClient,
	})

	// 1) /api/agent-plugins exposes supports_effort=true even when efforts slice is empty.
	views, err := hubSrv.remoteAgentPlugins(context.Background(), "node-r1")
	if err != nil {
		t.Fatalf("remoteAgentPlugins: %v", err)
	}
	if len(views) != 1 || views[0].SupportsEffort == nil || !*views[0].SupportsEffort || !views[0].supportsEffort() {
		t.Fatalf("expected SupportsEffort=true in AgentPluginView, got %+v", views)
	}

	// 2) launchRemoteNodeAgent with bypass=true + resume subcommand in args:
	//    must apply bypass_env, bypass_args, AND put body.Args ("resume sess-9") BEFORE mArgs (--model / --reasoning / --yolo).
	_, _, err = hubSrv.launchRemoteNodeAgent(context.Background(), "node-r1", "remote-tui", "wk-r1", workDir, "wk-r1",
		[]string{"resume", "sess-9"}, "m-pro", "high", true)
	if err != nil {
		t.Fatalf("launchRemoteNodeAgent bypass=true: %v", err)
	}
	cmdMu.Lock()
	cmdBypass := sentCmds[len(sentCmds)-1]
	cmdMu.Unlock()
	for _, want := range []string{"REMOTE_BYPASS_MODE=1", "resume sess-9", "--model m-pro", "--reasoning high", "--yolo"} {
		if !strings.Contains(cmdBypass, want) {
			t.Fatalf("bypass=true remote cmd %q missing %q", cmdBypass, want)
		}
	}
	if strings.Index(cmdBypass, "resume sess-9") > strings.Index(cmdBypass, "--model m-pro") {
		t.Fatalf("body.Args (resume) must precede mArgs (--model): %q", cmdBypass)
	}

	// 3) Legacy/manual POST /api/agents omitting bypass defaults to bypass=false (no bypass_env / bypass_args).
	legacyBody := `{"kind":"remote-tui","name":"wk-manual","cwd":"` + workDir + `","model":"m-pro","effort":"high"}`
	reqManual := httptest.NewRequest(http.MethodPost, "/api/agents", strings.NewReader(legacyBody))
	recManual := httptest.NewRecorder()
	remoteSrv.launchAgent(recManual, reqManual)
	if recManual.Code != http.StatusOK {
		t.Fatalf("manual launchAgent = %d body=%s, want 200", recManual.Code, recManual.Body.String())
	}
	cmdMu.Lock()
	cmdManual := sentCmds[len(sentCmds)-1]
	cmdMu.Unlock()
	if strings.Contains(cmdManual, "REMOTE_BYPASS_MODE") || strings.Contains(cmdManual, "--yolo") {
		t.Fatalf("default bypass=false launch must not inject bypass_env/bypass_args: %q", cmdManual)
	}

	// 4) End-to-end spawnWithOptions on remote TUI plugin preserves --effort (despite empty Efforts slice) and forwards bypass=!ask.
	hubSp := &Super{
		s:    hubSrv,
		dir:  hubData,
		st:   defaultState(hubHome),
		subs: map[chan struct{}]bool{},
	}
	hubSp.st.Settings.AskPermissions = false
	hubSrv.sup = hubSp
	wk, started, err := hubSp.spawnWithOptions("remote-tui", workDir, "check remote build", mainThread, "wk-remote-spawn", "", routerName, "node-r1", "m-pro", "high", false, "", "", "", spawnOpts{})
	if err != nil {
		t.Fatalf("spawnWithOptions remote-tui: %v", err)
	}
	select {
	case serr := <-started:
		if serr != nil {
			t.Fatalf("remote spawn failed: %v", serr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for remote spawn")
	}
	if wk.Run == nil || wk.Run[0] != "m-pro" || wk.Run[1] != "high" {
		t.Fatalf("remote plugin spawn stripped effort: wk.Run=%v, want [m-pro high]", wk.Run)
	}
	cmdMu.Lock()
	cmdSpawn := sentCmds[len(sentCmds)-1]
	cmdMu.Unlock()
	for _, want := range []string{"REMOTE_BYPASS_MODE=1", "--model m-pro", "--reasoning high", "--yolo"} {
		if !strings.Contains(cmdSpawn, want) {
			t.Fatalf("remote spawnWithOptions cmd %q missing %q", cmdSpawn, want)
		}
	}
}

func TestHarness1222ExtractImagePathsAndPiMultimodalAndIdleEsc(t *testing.T) {
	t.Parallel()

	// 1) extractACPPromptImagePaths supports backticks and same-line 附件：/path.
	sample := "请看 `/tmp/shot-1.png` 和 `~/.collie/uploads/shot-2.webp`，另外\n" +
		"附件：/tmp/inline-1.png\n" +
		"补充 附件: `/tmp/inline-2.jpg` 请帮我分析\n" +
		"Attached file: /tmp/inline-3.gif\n" +
		"附件：\n- `/tmp/list-1.png`\n"
	got := extractACPPromptImagePaths(sample)
	for _, want := range []string{
		"/tmp/shot-1.png",
		"~/.collie/uploads/shot-2.webp",
		"/tmp/inline-1.png",
		"/tmp/inline-2.jpg",
		"/tmp/inline-3.gif",
		"/tmp/list-1.png",
	} {
		if !slices.Contains(got, want) {
			t.Fatalf("extractACPPromptImagePaths missing %q; got=%v", want, got)
		}
	}

	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not installed")
	}

	// 2) End-to-end Pi RPC bridge: multimodal images payload + idle Esc re-reports idle + case "idle" race guard.
	tmp := t.TempDir()
	collieHome := filepath.Join(tmp, ".collie")
	if err := os.MkdirAll(collieHome, 0o700); err != nil {
		t.Fatal(err)
	}
	pngBytes := makeTinyPNGBytes(t)
	imgPath := filepath.Join(tmp, "screen.png")
	if err := os.WriteFile(imgPath, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	fakeSock := filepath.Join(tmp, "herdr.sock")
	ln, err := net.Listen("unix", fakeSock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var rpcMu sync.Mutex
	var reportedStates []string
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				r := bufio.NewReader(conn)
				line, err := r.ReadBytes('\n')
				if err != nil {
					return
				}
				var req map[string]any
				if json.Unmarshal(line, &req) == nil {
					if params, _ := req["params"].(map[string]any); params != nil {
						if st, _ := params["state"].(string); st != "" {
							rpcMu.Lock()
							reportedStates = append(reportedStates, st)
							rpcMu.Unlock()
						}
					}
					resp, _ := json.Marshal(map[string]any{"id": req["id"], "result": map[string]any{"type": "ok"}})
					_, _ = conn.Write(append(resp, '\n'))
				}
			}(c)
		}
	}()

	fakePi := filepath.Join(tmp, "fake-pi-mm")
	b64PNG := base64.StdEncoding.EncodeToString(pngBytes)
	script := fmt.Sprintf(`#!/usr/bin/env python3
import json, sys

def send(obj):
    sys.stdout.write(json.dumps(obj) + "\n")
    sys.stdout.flush()

for raw in sys.stdin:
    raw = raw.strip()
    if not raw:
        continue
    m = json.loads(raw)
    t = m.get("type")
    mid = m.get("id")
    if t == "get_state":
        send({"id": mid, "type": "response", "command": "get_state", "success": True, "data": {"sessionId": "pi-mm-1"}})
    elif t == "get_messages":
        send({"id": mid, "type": "response", "command": "get_messages", "success": True, "data": {"messages": []}})
    elif t == "prompt":
        imgs = m.get("images") or []
        if len(imgs) != 1 or imgs[0].get("type") != "image" or imgs[0].get("mimeType") != "image/png" or imgs[0].get("data") != %q:
            send({"id": mid, "type": "response", "command": "prompt", "success": False, "error": f"bad images: {imgs}"})
            continue
        send({"id": mid, "type": "response", "command": "prompt", "success": True})
        send({"type": "agent_start"})
        send({"type": "message_start", "message": {"role": "assistant"}})
        send({"type": "message_update", "assistantMessageEvent": {"type": "text_delta", "contentIndex": 0, "delta": "saw png ok"}})
        send({"type": "message_end", "message": {"role": "assistant", "stopReason": "stop"}})
        send({"type": "agent_end", "messages": [], "willRetry": False})
        send({"type": "agent_settled"})
`, b64PNG)
	if err := os.WriteFile(fakePi, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	inR, inW := ioPipe(t)
	var out syncTestBuffer
	b := &piRPCBridge{
		cfg:           acpBridgeConfig{Bin: fakePi, Cwd: tmp, CollieHome: collieHome},
		herdrSock:     fakeSock,
		paneID:        "w1:p1",
		transcriptDir: filepath.Join(collieHome, "transcripts", "pi"),
		stdin:         inR,
		stdout:        &out,
		stderr:        &out,
		tty:           false,
		endGraceDelay: 20 * time.Millisecond,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.run(ctx) }()

	// Wait until initial idle state reported.
	waitUntil := func(desc string, cond func() bool) {
		t.Helper()
		dl := time.Now().Add(4 * time.Second)
		for time.Now().Before(dl) {
			if cond() {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s; out=%s", desc, out.String())
	}
	countState := func(want string) int {
		rpcMu.Lock()
		defer rpcMu.Unlock()
		n := 0
		for _, s := range reportedStates {
			if s == want {
				n++
			}
		}
		return n
	}

	waitUntil("initial idle", func() bool { return countState("idle") >= 1 })

	// Send multimodal prompt using inline 附件：/path.
	_, _ = inW.Write([]byte("分析这张图 附件：" + imgPath + "\n"))
	waitUntil("turn idle after multimodal prompt", func() bool {
		return strings.Contains(out.String(), "saw png ok") && countState("idle") >= 2
	})

	// Send idle Esc -> must re-report idle once more!
	idleBeforeEsc := countState("idle")
	_, _ = inW.Write([]byte{0x1b})
	waitUntil("idle re-report on Esc", func() bool { return countState("idle") > idleBeforeEsc })

	// Race guard: while b.working=true, calling reportAgent("idle", "") must be suppressed by allow().
	idleBeforeGuard := countState("idle")
	b.stateMu.Lock()
	b.working = true
	b.stateMu.Unlock()
	b.reportAgent("idle", "")
	b.stateMu.Lock()
	b.working = false
	b.stateMu.Unlock()
	if countState("idle") != idleBeforeGuard {
		t.Fatalf("case \"idle\" allow guard failed: idle count grew from %d to %d while working=true", idleBeforeGuard, countState("idle"))
	}

	_ = inW.Close()
	if err := <-runDone; err != nil {
		t.Fatalf("piRPCBridge run failed: %v", err)
	}
}

func TestHarness1222ACPMultimodal32603FallbackRetry(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not installed")
	}

	runCase := func(t *testing.T, mode string) (outStr string, promptCalls int) {
		t.Helper()
		dir := t.TempDir()
		collieHome := filepath.Join(dir, ".collie")
		_ = os.MkdirAll(collieHome, 0o700)
		imgPath := filepath.Join(dir, "pic.png")
		if err := os.WriteFile(imgPath, makeTinyPNGBytes(t), 0o600); err != nil {
			t.Fatal(err)
		}
		countFile := filepath.Join(dir, "calls.txt")
		bin := filepath.Join(dir, "mock-acp-32603")
		script := fmt.Sprintf(`#!/usr/bin/env python3
import json, sys

mode = %q
count_file = %q
calls = 0

for raw in sys.stdin:
    m = json.loads(raw)
    method = m.get("method")
    mid = m.get("id")
    if method == "initialize":
        print(json.dumps({"jsonrpc":"2.0","id":mid,"result":{"protocolVersion":1,"agentCapabilities":{"promptCapabilities":{"image":True}}}}), flush=True)
    elif method == "session/new":
        print(json.dumps({"jsonrpc":"2.0","id":mid,"result":{"sessionId":"sid-fb"}}), flush=True)
    elif method == "session/prompt":
        calls += 1
        with open(count_file, "w") as f:
            f.write(str(calls))
        blocks = m["params"]["prompt"]
        if mode == "retry-before-output":
            if len(blocks) > 1:
                print(json.dumps({"jsonrpc":"2.0","id":mid,"error":{"code":-32603,"message":"internal image decode failure"}}), flush=True)
            else:
                print(json.dumps({"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sid-fb","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"text fallback succeeded"}}}}), flush=True)
                print(json.dumps({"jsonrpc":"2.0","id":mid,"result":{"stopReason":"end_turn"}}), flush=True)
        elif mode == "no-retry-after-chunk":
            print(json.dumps({"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sid-fb","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"partial chunk"}}}}), flush=True)
            print(json.dumps({"jsonrpc":"2.0","id":mid,"error":{"code":-32603,"message":"mid-stream crash"}}), flush=True)
        elif mode == "no-retry-non-32603":
            print(json.dumps({"jsonrpc":"2.0","id":mid,"error":{"code":-32602,"message":"invalid params"}}), flush=True)
        elif mode == "no-retry-after-usage":
            print(json.dumps({"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"sid-fb","update":{"sessionUpdate":"usage_update","used":1200,"size":200000}}}), flush=True)
            print(json.dumps({"jsonrpc":"2.0","id":mid,"error":{"code":-32603,"message":"post-usage error"}}), flush=True)
        elif mode == "no-retry-after-server-req":
            print(json.dumps({"jsonrpc":"2.0","id":999,"method":"session/request_permission","params":{"sessionId":"sid-fb","toolCall":{"toolCallId":"tc1","title":"Bash"},"options":[{"optionId":"allow","kind":"allow_once"}]}}), flush=True)
            print(json.dumps({"jsonrpc":"2.0","id":mid,"error":{"code":-32603,"message":"post-perm error"}}), flush=True)
`, mode, countFile)
		if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		b := &acpBridge{
			provider:      cursorProvider{},
			cfg:           acpBridgeConfig{Bin: bin, Cwd: dir, CollieHome: collieHome},
			transcriptDir: filepath.Join(collieHome, "transcripts", "cursor"),
			stdin:         strings.NewReader("Describe `" + imgPath + "`\n"),
			stdout:        &out,
			stderr:        &out,
		}
		if err := b.run(ctx); err != nil {
			t.Fatalf("acpBridge run (%s) failed: %v\n%s", mode, err, out.String())
		}
		rawCalls, _ := os.ReadFile(countFile)
		fmt.Sscanf(strings.TrimSpace(string(rawCalls)), "%d", &promptCalls)
		return out.String(), promptCalls
	}

	t.Run("retries text-only once on -32603 before any streaming chunk", func(t *testing.T) {
		t.Parallel()
		out, calls := runCase(t, "retry-before-output")
		if calls != 2 {
			t.Fatalf("prompt calls = %d, want 2 (1 multimodal + 1 text-only retry); out=%s", calls, out)
		}
		if !strings.Contains(out, "text fallback succeeded") || strings.Contains(out, "⚠ Error:") {
			t.Fatalf("expected clean fallback success, got:\n%s", out)
		}
	})

	t.Run("does not retry when streaming output already began before -32603", func(t *testing.T) {
		t.Parallel()
		out, calls := runCase(t, "no-retry-after-chunk")
		if calls != 1 {
			t.Fatalf("must NOT retry after streaming chunk started: prompt calls = %d, want 1; out=%s", calls, out)
		}
		if !strings.Contains(out, "mid-stream crash") {
			t.Fatalf("expected surfaced error, got:\n%s", out)
		}
	})

	t.Run("does not retry on non--32603 RPC error", func(t *testing.T) {
		t.Parallel()
		_, calls := runCase(t, "no-retry-non-32603")
		if calls != 1 {
			t.Fatalf("must NOT retry on -32602: prompt calls = %d, want 1", calls)
		}
	})

	t.Run("does not retry after usage_update or server request before -32603", func(t *testing.T) {
		t.Parallel()
		if _, calls := runCase(t, "no-retry-after-usage"); calls != 1 {
			t.Fatalf("must NOT retry after usage_update: prompt calls = %d, want 1", calls)
		}
		if _, calls := runCase(t, "no-retry-after-server-req"); calls != 1 {
			t.Fatalf("must NOT retry after server request: prompt calls = %d, want 1", calls)
		}
	})
}

func TestHarness1222WorkerBridgeStaleWorkingSelfHeal(t *testing.T) {
	t.Parallel()

	newSelfHealEnv := func(t *testing.T, kind, screen string, txEntries []map[string]any) (*Super, func() int) {
		t.Helper()
		home := t.TempDir()
		dataDir := filepath.Join(home, ".collie")
		_ = os.MkdirAll(dataDir, 0o700)

		sock := filepath.Join(t.TempDir(), "sh-herdr.sock")
		ln, err := net.Listen("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ln.Close() })

		var mu sync.Mutex
		escCount := 0
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go func(conn net.Conn) {
					defer conn.Close()
					sc := bufio.NewScanner(conn)
					for sc.Scan() {
						var req struct {
							ID     any            `json:"id"`
							Method string         `json:"method"`
							Params map[string]any `json:"params"`
						}
						if json.Unmarshal(sc.Bytes(), &req) != nil {
							continue
						}
						var res any = map[string]any{"ok": true}
						switch req.Method {
						case "pane.read":
							res = map[string]any{"read": map[string]any{"text": screen}}
						case "pane.send_keys":
							mu.Lock()
							if ks, ok := req.Params["keys"].([]any); ok {
								for _, k := range ks {
									if s, ok := k.(string); ok && s == "esc" {
										escCount++
									}
								}
							}
							mu.Unlock()
						}
						resp, _ := json.Marshal(map[string]any{"id": req.ID, "ok": true, "result": res})
						_, _ = conn.Write(append(resp, '\n'))
					}
				}(c)
			}
		}()

		srv := &Server{
			herdr:   newHerdr(sock, "hub", home),
			home:    home,
			dataDir: dataDir,
		}
		sp := &Super{
			s:    srv,
			dir:  dataDir,
			st:   defaultState(home),
			subs: map[chan struct{}]bool{},
			workerRuntime: workerRuntime{
				workerBridgeStaleThreshold: 10 * time.Second,
				workerBridgeEscCooldown:    20 * time.Second,
			},
		}
		srv.sup = sp

		sess := "sess-sh-1"
		if len(txEntries) > 0 {
			writeACPTestTranscript(t, sp, kind, sess, "w5:p1", txEntries)
		}
		sp.mu.Lock()
		w := &Worker{
			Name: "wk-sh", Kind: kind, Cwd: dataDir, Thread: mainThread,
			PaneID: "w5:p1", WorkspaceID: "w5", Session: sess, Status: workerStatusWorking,
			CreatedAt: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC),
		}
		sp.installWorkerGenerationLocked(w)
		sp.mu.Unlock()
		return sp, func() int {
			mu.Lock()
			defer mu.Unlock()
			return escCount
		}
	}

	settledTx := []map[string]any{
		{"type": "user", "text": "run audit"},
		{"type": "tool", "id": "tc1", "title": "Bash", "kind": "command", "input": "ls", "output": "ok", "status": "completed"},
		{"type": "assistant", "text": "Audit complete."},
	}
	runningTx := []map[string]any{
		{"type": "user", "text": "run audit"},
		{"type": "tool", "id": "tc1", "title": "Bash", "kind": "command", "input": "sleep 60", "status": "running"},
	}

	t.Run("bridge/Pi worker past threshold with settled transcript and clean bottom prompt sends Esc once with cooldown", func(t *testing.T) {
		t.Parallel()
		sp, escCount := newSelfHealEnv(t, "pi", "Audit complete.\n\n❯ \n", settledTx)
		base := time.Date(2026, 12, 22, 12, 1, 0, 0, time.UTC)
		a := liveAgent{Name: "wk-sh", Pane: "w5:p1", Kind: "pi", Status: workerStatusWorking, Session: "sess-sh-1"}

		sp.mu.Lock()
		obs := sp.observeWorkerLocked(sp.st.Workers["wk-sh"])
		sp.mu.Unlock()

		// t=0s: initializes observation; no Esc yet.
		sp.watchWorker(context.Background(), obs, a, 12*time.Minute, base)
		if n := escCount(); n != 0 {
			t.Fatalf("t=0s: expected 0 Esc, got %d", n)
		}
		// t=5s (<10s threshold): still no Esc.
		sp.watchWorker(context.Background(), obs, a, 12*time.Minute, base.Add(5*time.Second))
		if n := escCount(); n != 0 {
			t.Fatalf("t=5s: expected 0 Esc below threshold, got %d", n)
		}
		// t=11s (>=10s threshold): sends Esc once!
		sp.watchWorker(context.Background(), obs, a, 12*time.Minute, base.Add(11*time.Second))
		if n := escCount(); n != 1 {
			t.Fatalf("t=11s: expected 1 Esc self-heal, got %d", n)
		}
		// t=15s (within 20s cooldown): must NOT spam Esc.
		sp.watchWorker(context.Background(), obs, a, 12*time.Minute, base.Add(15*time.Second))
		if n := escCount(); n != 1 {
			t.Fatalf("t=15s: cooldown violated, got %d Esc", n)
		}
	})

	t.Run("does NOT send Esc to native TUI, running-tool transcript, or non-clean prompt", func(t *testing.T) {
		t.Parallel()
		base := time.Date(2026, 12, 22, 12, 1, 0, 0, time.UTC)

		// 1) Native TUI (claude / codex) never gets Esc even with clean ❯.
		spNative, escNative := newSelfHealEnv(t, "codex", "done\n❯ \n", nil)
		aNative := liveAgent{Name: "wk-sh", Pane: "w5:p1", Kind: "codex", Status: workerStatusWorking}
		spNative.mu.Lock()
		obsNative := spNative.observeWorkerLocked(spNative.st.Workers["wk-sh"])
		spNative.mu.Unlock()
		spNative.watchWorker(context.Background(), obsNative, aNative, 12*time.Minute, base)
		spNative.watchWorker(context.Background(), obsNative, aNative, 12*time.Minute, base.Add(30*time.Second))
		if n := escNative(); n != 0 {
			t.Fatalf("native TUI worker must never receive Esc self-heal, got %d", n)
		}

		// 2) Bridge worker with running tool in transcript must NOT receive Esc.
		spRunning, escRunning := newSelfHealEnv(t, "pi", "working...\n❯ \n", runningTx)
		aPi := liveAgent{Name: "wk-sh", Pane: "w5:p1", Kind: "pi", Status: workerStatusWorking, Session: "sess-sh-1"}
		spRunning.mu.Lock()
		obsRunning := spRunning.observeWorkerLocked(spRunning.st.Workers["wk-sh"])
		spRunning.mu.Unlock()
		spRunning.watchWorker(context.Background(), obsRunning, aPi, 12*time.Minute, base)
		spRunning.watchWorker(context.Background(), obsRunning, aPi, 12*time.Minute, base.Add(30*time.Second))
		if n := escRunning(); n != 0 {
			t.Fatalf("bridge worker with running tool in transcript must not receive Esc, got %d", n)
		}

		// 3) Bridge worker without clean bottom ❯ (unsent text or spinner) must NOT receive Esc.
		spDirty, escDirty := newSelfHealEnv(t, "pi", "Audit complete.\n❯ draft prompt not submitted\n", settledTx)
		spDirty.mu.Lock()
		obsDirty := spDirty.observeWorkerLocked(spDirty.st.Workers["wk-sh"])
		spDirty.mu.Unlock()
		spDirty.watchWorker(context.Background(), obsDirty, aPi, 12*time.Minute, base)
		spDirty.watchWorker(context.Background(), obsDirty, aPi, 12*time.Minute, base.Add(30*time.Second))
		if n := escDirty(); n != 0 {
			t.Fatalf("bridge worker with non-clean prompt must not receive Esc, got %d", n)
		}

		// 4) Standalone ACP plugin qualifies for self-heal while standalone TUI plugin does NOT.
		spPlug, _ := newSelfHealEnv(t, "pi", "done\n❯ \n", nil)
		agentsDir := filepath.Join(spPlug.dir, "agents")
		_ = os.MkdirAll(agentsDir, 0o700)
		_ = os.WriteFile(filepath.Join(agentsDir, "plug-acp.json"), []byte(`{"id":"plug-acp","label":"Plug ACP","protocol":"acp","command":"echo"}`), 0o600)
		_ = os.WriteFile(filepath.Join(agentsDir, "plug-tui.json"), []byte(`{"id":"plug-tui","label":"Plug TUI","protocol":"tui","command":"echo"}`), 0o600)
		if !isBridgeOrACPWorkerKind(spPlug.s, "plug-acp") {
			t.Fatal("standalone ACP plugin must qualify for bridge/ACP stale-working self-heal")
		}
		if isBridgeOrACPWorkerKind(spPlug.s, "plug-tui") || isBridgeOrACPWorkerKind(spPlug.s, "shell") || isBridgeOrACPWorkerKind(spPlug.s, "claude") || isBridgeOrACPWorkerKind(spPlug.s, windowsCodexKind) {
			t.Fatal("standalone TUI plugin, windows-codex, and native TUIs must NOT qualify for bridge/ACP stale-working self-heal")
		}

		// 5) Bridge worker with pending delivery ack must NOT receive Esc.
		spAck, escAck := newSelfHealEnv(t, "pi", "Audit complete.\n\n❯ \n", settledTx)
		spAck.mu.Lock()
		spAck.workerPendingAck = map[string]pendingWorkerDelivery{"wk-sh": {deliveredAt: base}}
		obsAck := spAck.observeWorkerLocked(spAck.st.Workers["wk-sh"])
		spAck.mu.Unlock()
		spAck.watchWorker(context.Background(), obsAck, aPi, 12*time.Minute, base)
		spAck.watchWorker(context.Background(), obsAck, aPi, 12*time.Minute, base.Add(30*time.Second))
		if n := escAck(); n != 0 {
			t.Fatalf("bridge worker with pending ack must not receive Esc, got %d", n)
		}
	})
}

type syncTestBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncTestBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncTestBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func ioPipe(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = r.Close()
		_ = w.Close()
	})
	return r, w
}
