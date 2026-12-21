package collie

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestHarness1221OneShotSettleTimingAndTranscriptIdle(t *testing.T) {
	resetHistoryForTest(t)

	newFastOneShotEnv := func(t *testing.T, grace time.Duration) (*Server, *Super, *gcMockNode) {
		t.Helper()
		local := &gcMockNode{}
		srv, sp := newWorkerGCTestEnv(t, local, nil)
		sp.workerOneShotGrace = grace
		stopDrainTimingsMu.Lock()
		stopDrainTimingsOverride[sp] = stopDrainTimings{
			freshWindow: 90 * time.Second,
			maxWait:     250 * time.Millisecond,
			poll:        10 * time.Millisecond,
			idleSettle:  15 * time.Millisecond,
			escSettle:   10 * time.Millisecond,
		}
		stopDrainTimingsMu.Unlock()
		t.Cleanup(func() {
			sp.cancelAllWorkerOneShotRetires()
			stopDrainTimingsMu.Lock()
			delete(stopDrainTimingsOverride, sp)
			stopDrainTimingsMu.Unlock()
		})
		return srv, sp, local
	}

	waitCond := func(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			if cond() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for: %s", desc)
	}

	t.Run("closing reply taking >6s after report settles then auto-hibernates despite rt.screenWorked", func(t *testing.T) {
		_, sp, local := newFastOneShotEnv(t, 45*time.Millisecond)
		t0 := time.Date(2026, 12, 21, 20, 0, 0, 0, time.UTC)
		curNow := t0
		sp.nowFn = func() time.Time { return curNow }

		sess := "sess-slow-close-1"
		ws := "ws-wk-slow"
		pid := ws + ":p1"
		local.mu.Lock()
		local.panes = append(local.panes, gcMockPane{
			name: "wk-slow", paneID: pid, wsID: ws, kind: "doubao", status: "working", sess: sess, screen: "writing closing summary...",
		})
		local.mu.Unlock()

		// Local structured ACP transcript: brief -> collie report tool -> closing assistant reply (no post-report tools).
		writeACPTestTranscript(t, sp, "doubao", sess, pid, []map[string]any{
			{"type": "user", "text": "audit repo and report"},
			{"type": "tool", "id": "tc-rep", "title": "Bash", "kind": "command", "input": `collie report "audit complete"`, "output": `{"ok":true}`, "status": "done"},
			{"type": "assistant", "text": "已通过 collie report 提交完整审计摘要。"},
		})

		sp.mu.Lock()
		w := &Worker{
			Name: "wk-slow", Kind: "doubao", Cwd: sp.dir, Thread: mainThread,
			PaneID: pid, WorkspaceID: ws, Session: sess, CreatedBy: routerName,
			CreatedAt: t0.Add(-2 * time.Minute), Status: workerStatusWorking,
			OneShot: true,
		}
		sp.installWorkerGenerationLocked(w)
		sp.workerTurnAt[w.Name] = t0.Add(-time.Minute)
		sp.mu.Unlock()

		// Worker calls collie report while still working.
		if err := sp.Report("wk-slow", "audit complete"); err != nil {
			t.Fatalf("Report: %v", err)
		}

		// Simulate >6s closing reply streaming on PTY (17s) triggering rt.screenWorked=true.
		curNow = t0.Add(2 * time.Second)
		sp.mu.Lock()
		sp.observeWorkerPostReportScreenLocked("wk-slow", pid, ReadResult{Text: "Drafting closing summary paragraph", Revision: 1}, curNow)
		curNow = t0.Add(9 * time.Second)
		sp.observeWorkerPostReportScreenLocked("wk-slow", pid, ReadResult{Text: "Formatting final verification table", Revision: 2}, curNow)
		curNow = t0.Add(17 * time.Second)
		sp.observeWorkerPostReportScreenLocked("wk-slow", pid, ReadResult{Text: "Wrapping up final response text", Revision: 3}, curNow)
		rt := sp.workerReportState["wk-slow"]
		sp.mu.Unlock()
		if !rt.screenWorked {
			t.Fatalf("expected rt.screenWorked=true after >6s closing output, got %+v", rt)
		}

		// Must NOT have auto-hibernated prematurely before workerSettled.
		time.Sleep(110 * time.Millisecond)
		sp.mu.Lock()
		prematureEnded := sp.st.Workers["wk-slow"].Ended || sp.st.Workers["wk-slow"].Hibernating
		sp.mu.Unlock()
		if prematureEnded {
			t.Fatal("oneshot worker must not retire before workerSettled confirms turn closed")
		}

		// Closing reply finishes after 17s -> pane transitions to idle -> workerSettled runs.
		local.mu.Lock()
		local.panes[0].status = "idle"
		local.panes[0].screen = "❯ "
		local.mu.Unlock()
		sp.testSettleWorker(context.Background(), w, false, workerStatusIdle, false)

		// Closing report was suppressed (no duplicate finished-a-turn trigger), and grace timer now fires.
		waitCond(t, 3*time.Second, "wk-slow auto-hibernated after settle", func() bool {
			sp.mu.Lock()
			defer sp.mu.Unlock()
			cur := sp.st.Workers["wk-slow"]
			return cur != nil && cur.Ended && !cur.Hibernating
		})

		sp.mu.Lock()
		got := cloneWorker(sp.st.Workers["wk-slow"])
		turnTrigs := 0
		for _, tr := range sp.st.Triggers {
			if strings.Contains(tr.Text, "finished a turn") {
				turnTrigs++
			}
		}
		sp.mu.Unlock()
		if turnTrigs != 0 {
			t.Fatalf("expected suppressSettled to suppress duplicate finished-a-turn, got %d triggers", turnTrigs)
		}
		if got.Status != workerStatusDone || got.Stopped || got.Session != sess || got.WorkspaceID != "" {
			t.Fatalf("unexpected auto-hibernated state: %+v", got)
		}
		if res, err := sp.resumeFrom("wk-slow"); err != nil || res.Session != sess {
			t.Fatalf("resumeFrom(wk-slow) = (%+v, %v), want session %s", res, err, sess)
		}
	})

	t.Run("report while already idle arms immediately and local transcript overrides screenWorked veto", func(t *testing.T) {
		_, sp, local := newFastOneShotEnv(t, 45*time.Millisecond)
		sess := "sess-idle-tx-2"
		ws := "ws-wk-idle-tx"
		pid := ws + ":p1"
		local.mu.Lock()
		local.panes = append(local.panes, gcMockPane{
			name: "wk-idle-tx", paneID: pid, wsID: ws, kind: "doubao", status: "idle", sess: sess, screen: "❯ ",
		})
		local.mu.Unlock()
		writeACPTestTranscript(t, sp, "doubao", sess, pid, []map[string]any{
			{"type": "user", "text": "quick check"},
			{"type": "tool", "id": "tc-1", "title": "Bash", "kind": "command", "input": `collie report "all green"`, "output": `{"ok":true}`, "status": "done"},
			{"type": "assistant", "text": "已回报。"},
		})

		sp.mu.Lock()
		w := &Worker{
			Name: "wk-idle-tx", Kind: "doubao", Cwd: sp.dir, Thread: mainThread,
			PaneID: pid, WorkspaceID: ws, Session: sess, CreatedBy: routerName,
			CreatedAt: time.Now().Add(-time.Minute), Status: workerStatusIdle,
			OneShot: true,
		}
		sp.installWorkerGenerationLocked(w)
		sp.mu.Unlock()

		if err := sp.Report("wk-idle-tx", "all green"); err != nil {
			t.Fatalf("Report: %v", err)
		}
		// Inject screenWorked=true on the active tracker; local structured transcript must prevent veto.
		sp.mu.Lock()
		rt := sp.workerReportState["wk-idle-tx"]
		rt.screenWorked = true
		sp.workerReportState["wk-idle-tx"] = rt
		sp.mu.Unlock()

		waitCond(t, 3*time.Second, "wk-idle-tx auto-hibernated despite screenWorked", func() bool {
			sp.mu.Lock()
			defer sp.mu.Unlock()
			cur := sp.st.Workers["wk-idle-tx"]
			return cur != nil && cur.Ended && !cur.Hibernating
		})
	})

	t.Run("no local transcript keeps screenWorked veto active and real post-report tool work vetoes", func(t *testing.T) {
		_, sp, local := newFastOneShotEnv(t, 40*time.Millisecond)
		// 1) Local pane with NO transcript + screenWorked=true -> must NOT auto-hibernate.
		local.mu.Lock()
		local.panes = append(local.panes,
			gcMockPane{name: "wk-notx", paneID: "ws-notx:p1", wsID: "ws-notx", kind: "claude", status: "idle", sess: "sess-notx", screen: "❯ "},
			gcMockPane{name: "wk-moretool", paneID: "ws-more:p1", wsID: "ws-more", kind: "doubao", status: "idle", sess: "sess-more", screen: "❯ "},
		)
		local.mu.Unlock()
		writeACPTestTranscript(t, sp, "doubao", "sess-more", "ws-more:p1", []map[string]any{
			{"type": "user", "text": "multi step"},
			{"type": "tool", "id": "tc-rep", "title": "Bash", "kind": "command", "input": `collie report "step 1 done"`, "output": `{"ok":true}`, "status": "done"},
			{"type": "tool", "id": "tc-next", "title": "Bash", "kind": "command", "input": `go test ./...`, "output": `PASS`, "status": "done"},
			{"type": "assistant", "text": "step 2 done"},
		})

		sp.mu.Lock()
		sp.installWorkerGenerationLocked(&Worker{
			Name: "wk-notx", Kind: "claude", Cwd: sp.dir, Thread: mainThread,
			PaneID: "ws-notx:p1", WorkspaceID: "ws-notx", Session: "sess-notx",
			CreatedBy: routerName, CreatedAt: time.Now().Add(-time.Minute),
			Status: workerStatusIdle, OneShot: true,
		})
		sp.installWorkerGenerationLocked(&Worker{
			Name: "wk-moretool", Kind: "doubao", Cwd: sp.dir, Thread: mainThread,
			PaneID: "ws-more:p1", WorkspaceID: "ws-more", Session: "sess-more",
			CreatedBy: routerName, CreatedAt: time.Now().Add(-time.Minute),
			Status: workerStatusIdle, OneShot: true,
		})
		sp.mu.Unlock()

		if err := sp.Report("wk-notx", "mid report"); err != nil {
			t.Fatalf("Report wk-notx: %v", err)
		}
		if err := sp.Report("wk-moretool", "step 1 done"); err != nil {
			t.Fatalf("Report wk-moretool: %v", err)
		}
		sp.mu.Lock()
		rt1 := sp.workerReportState["wk-notx"]
		rt1.screenWorked = true
		sp.workerReportState["wk-notx"] = rt1
		sp.mu.Unlock()

		time.Sleep(180 * time.Millisecond)
		sp.mu.Lock()
		notxEnded := sp.st.Workers["wk-notx"].Ended || sp.st.Workers["wk-notx"].Hibernating
		moreEnded := sp.st.Workers["wk-moretool"].Ended || sp.st.Workers["wk-moretool"].Hibernating
		sp.mu.Unlock()
		if notxEnded {
			t.Fatal("worker without transcript must still respect rt.screenWorked veto")
		}
		if moreEnded {
			t.Fatal("worker with post-report non-report tool call in transcript must not auto-hibernate")
		}
	})
}

func TestHarness1221TimerUpdateCLIAndStore(t *testing.T) {
	t.Run("CLI parseTimerUpdate and runTimerCLI", func(t *testing.T) {
		var out, errOut bytes.Buffer

		// Help exits cleanly with flag.ErrHelp and prints usage.
		if _, _, err := parseTimerUpdate([]string{"--help"}, &out, &errOut); !errors.Is(err, flag.ErrHelp) {
			t.Fatalf("parseTimerUpdate(--help) err = %v, want flag.ErrHelp", err)
		}
		if !strings.Contains(out.String(), "--check-cmd") {
			t.Fatalf("help output missing --check-cmd: %q", out.String())
		}
		out.Reset()
		if err := runTimerCLI([]string{"update", "--help"}, nil, &out, &errOut); err != nil {
			t.Fatalf("runTimerCLI(update --help) = %v, want nil", err)
		}
		if !strings.Contains(timerUsageText, "update <id>") {
			t.Fatalf("timerUsageText missing update subcommand:\n%s", timerUsageText)
		}

		// Single check-cmd update preserves omitted fields.
		id, body, err := parseTimerUpdate([]string{"m12", "--check-cmd", "git status --porcelain"}, &out, &errOut)
		if err != nil || id != "m12" || len(body) != 1 || body["check_cmd"] != "git status --porcelain" {
			t.Fatalf("parseTimerUpdate check-cmd: id=%q body=%+v err=%v", id, body, err)
		}

		// Empty --check-cmd "" and --check-cmd= explicitly send empty string to clear.
		for _, args := range [][]string{
			{"m12", "--check-cmd", ""},
			{"m12", "--check-cmd="},
		} {
			id, body, err := parseTimerUpdate(args, &out, &errOut)
			v, exists := body["check_cmd"]
			if err != nil || id != "m12" || !exists || v != "" {
				t.Fatalf("parseTimerUpdate(%q): id=%q body=%+v err=%v", args, id, body, err)
			}
		}

		// Reordered flags before <id> with multiple fields.
		id, body, err = parseTimerUpdate([]string{
			"--spec", "every 30m", "--text", "check queue", "--topic", "Ops", "--to", "wk-ops", "--check-cmd", "echo 1", "m7",
		}, &out, &errOut)
		if err != nil || id != "m7" || body["spec"] != "every 30m" || body["text"] != "check queue" ||
			body["topic"] != "Ops" || body["target"] != "wk-ops" || body["check_cmd"] != "echo 1" {
			t.Fatalf("parseTimerUpdate multi-flag: id=%q body=%+v err=%v", id, body, err)
		}

		// Missing flags rejected.
		if _, _, err := parseTimerUpdate([]string{"m12"}, &out, &errOut); err == nil {
			t.Fatal("expected error when no update flags are provided")
		}

		// runTimerCLI dispatches PATCH /api/super/timers/{id}.
		var gotMethod, gotPath string
		var gotBody map[string]any
		err = runTimerCLI([]string{"update", "m12", "--check-cmd", "true"}, func(method, path string, payload any) ([]byte, error) {
			gotMethod, gotPath = method, path
			if m, ok := payload.(map[string]any); ok {
				gotBody = m
			}
			return []byte(`{"id":"m12","check_cmd":"true"}`), nil
		}, &out, &errOut)
		if err != nil {
			t.Fatalf("runTimerCLI update: %v", err)
		}
		if gotMethod != http.MethodPatch || gotPath != "/api/super/timers/m12" || gotBody["check_cmd"] != "true" {
			t.Fatalf("unexpected CLI dispatch: %s %s body=%+v", gotMethod, gotPath, gotBody)
		}
	})

	t.Run("API PATCH /api/super/timers/{id}, auth boundary, and SQLite persistence", func(t *testing.T) {
		dir := t.TempDir()
		db, err := openDB(filepath.Join(dir, "herd.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		st, err := loadState(db, dir)
		if err != nil {
			t.Fatal(err)
		}
		auths := newAuth(db, "master-tok-update")
		codeM, _ := auths.newCode("machine")
		_, machineTok, err := auths.redeem(codeM, "machine", "remote-node", "linux")
		if err != nil {
			t.Fatal(err)
		}
		codeB, _ := auths.newCode("browser")
		_, browserTok, err := auths.redeem(codeB, "browser", "web-ui", "macOS")
		if err != nil {
			t.Fatal(err)
		}

		srv := &Server{token: "master-tok-update", auths: auths, home: dir, web: fstest.MapFS{}}
		sp := &Super{s: srv, db: db, dir: dir, bin: "collie", st: st, subs: map[chan struct{}]bool{}}
		srv.sup = sp
		mux := http.NewServeMux()
		srv.superRoutes(mux)

		// Seed existing timer m1 with history and FireCount.
		origRunAt := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
		sp.mu.Lock()
		sp.st.Timers = []*Timer{{
			ID:        "m1",
			Spec:      "every 1h",
			Thread:    mainThread,
			Topic:     "Daily Check",
			Text:      "original prompt",
			NextRun:   origRunAt.Add(time.Hour),
			Enabled:   true,
			Owner:     "router",
			FireCount: 7,
			Runs:      []TimerRun{{FiredAt: origRunAt, Status: timerRunStatusSilent, Summary: "ok"}},
		}}
		sp.changedLocked()
		sp.mu.Unlock()
		sp.flush()

		patch := func(tok, id string, payload map[string]any) *httptest.ResponseRecorder {
			raw, _ := json.Marshal(payload)
			req := httptest.NewRequest(http.MethodPatch, "/api/super/timers/"+id, bytes.NewReader(raw))
			req.Header.Set("Authorization", "Bearer "+tok)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			return rec
		}

		// Security boundary: paired machine/browser cannot touch check_cmd.
		if rec := patch(machineTok, "m1", map[string]any{"check_cmd": "echo hi"}); rec.Code != http.StatusForbidden {
			t.Fatalf("machine updating check_cmd = %d %s, want 403", rec.Code, rec.Body.String())
		}
		if rec := patch(browserTok, "m1", map[string]any{"check_cmd": ""}); rec.Code != http.StatusForbidden {
			t.Fatalf("browser clearing check_cmd = %d %s, want 403", rec.Code, rec.Body.String())
		}
		// Paired machine CAN update plain text/spec without check_cmd.
		if rec := patch(machineTok, "m1", map[string]any{"text": "refined prompt"}); rec.Code != http.StatusOK {
			t.Fatalf("machine updating text = %d %s, want 200", rec.Code, rec.Body.String())
		}

		// Validation errors.
		if rec := patch("master-tok-update", builtinTimerID(routineMorningBrief), map[string]any{"text": "x"}); rec.Code != http.StatusBadRequest {
			t.Fatalf("builtin timer update = %d, want 400", rec.Code)
		}
		if rec := patch("master-tok-update", "m999", map[string]any{"text": "x"}); rec.Code != http.StatusNotFound {
			t.Fatalf("missing timer update = %d, want 404", rec.Code)
		}
		if rec := patch("master-tok-update", "m1", map[string]any{}); rec.Code != http.StatusBadRequest {
			t.Fatalf("empty update = %d, want 400", rec.Code)
		}
		if rec := patch("master-tok-update", "m1", map[string]any{"spec": "not-a-spec"}); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad spec update = %d, want 400", rec.Code)
		}

		// Local master updates check_cmd + spec in place without changing ID or history.
		recSet := patch("master-tok-update", "m1", map[string]any{
			"check_cmd": "test -f /tmp/flag && echo changed",
			"spec":      "every 30m",
		})
		if recSet.Code != http.StatusOK {
			t.Fatalf("master update check_cmd = %d %s, want 200", recSet.Code, recSet.Body.String())
		}
		var updated Timer
		if err := json.Unmarshal(recSet.Body.Bytes(), &updated); err != nil {
			t.Fatal(err)
		}
		if updated.ID != "m1" || updated.CheckCmd != "test -f /tmp/flag && echo changed" ||
			updated.Spec != "every 30m" || updated.Text != "refined prompt" ||
			updated.FireCount != 7 || len(updated.Runs) != 1 {
			t.Fatalf("unexpected updated timer: %+v", updated)
		}

		// Flush to SQLite and reload to verify persistence.
		sp.flush()
		reloaded, err := loadState(db, dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(reloaded.Timers) != 1 || reloaded.Timers[0].ID != "m1" ||
			reloaded.Timers[0].CheckCmd != "test -f /tmp/flag && echo changed" ||
			reloaded.Timers[0].Spec != "every 30m" || reloaded.Timers[0].FireCount != 7 {
			t.Fatalf("reloaded timer mismatch: %+v", reloaded.Timers)
		}

		// Empty string clears check_cmd and persists cleanly.
		recClear := patch("master-tok-update", "m1", map[string]any{"check_cmd": ""})
		if recClear.Code != http.StatusOK {
			t.Fatalf("master clear check_cmd = %d %s, want 200", recClear.Code, recClear.Body.String())
		}
		sp.flush()
		reloaded2, err := loadState(db, dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(reloaded2.Timers) != 1 || reloaded2.Timers[0].ID != "m1" ||
			reloaded2.Timers[0].CheckCmd != "" || reloaded2.Timers[0].Text != "refined prompt" {
			t.Fatalf("reloaded cleared timer mismatch: %+v", reloaded2.Timers)
		}
	})
}

func TestHarness1221PaneHasLocalWorkACPBridge(t *testing.T) {
	t.Parallel()
	srv := &Server{}

	t.Run("idle ACP bridge panes with managed server and service hosts settle cleanly", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			kind string
			info PaneProcessInfo
			tree []procTreeEntry
			args map[int][]string
		}{
			{
				name: "doubao bridge with acp serve, file_utils_host, --type=service, and MCP",
				kind: "doubao",
				info: PaneProcessInfo{
					ShellPID: 10, ForegroundGroupID: 20,
					ForegroundProcesses: []PaneProcess{{PID: 20, Name: "collie", Argv: []string{"/home/u/.local/bin/collie", "_bridge", "doubao", "--name", "wk-db", "-y"}}},
				},
				tree: []procTreeEntry{
					{PID: 20, PPID: 10, PGID: 20},
					{PID: 30, PPID: 20, PGID: 30}, // doubao acp serve (separate PGID)
					{PID: 31, PPID: 30, PGID: 30}, // file_utils_host
					{PID: 32, PPID: 30, PGID: 30}, // doubao --type=service
					{PID: 33, PPID: 30, PGID: 33}, // persistent MCP helper
				},
				args: map[int][]string{
					20: {"/home/u/.local/bin/collie", "_bridge", "doubao", "--name", "wk-db", "-y"},
					30: {"/usr/local/bin/doubao", "acp", "serve", "-y", "--model", "auto"},
					31: {"/opt/doubao/file_utils_host"},
					32: {"/usr/local/bin/doubao", "--type=service"},
					33: {"node", "/opt/plugins/mcp/server.mjs", "--stdio"},
				},
			},
			{
				name: "cursor bridge with wrapper shell -> node cursor-agent acp -> node file_utils_host",
				kind: "cursor",
				info: PaneProcessInfo{ShellPID: 10, ForegroundGroupID: 20},
				tree: []procTreeEntry{
					{PID: 20, PPID: 10, PGID: 20},
					{PID: 30, PPID: 20, PGID: 30},
					{PID: 31, PPID: 30, PGID: 30},
					{PID: 32, PPID: 31, PGID: 30},
				},
				args: map[int][]string{
					20: {"collie", "_bridge", "cursor", "--name", "wk-cur", "--force"},
					30: {"/bin/sh", "/usr/local/bin/cursor-agent", "--force", "acp"},
					31: {"node", "/opt/cursor/index.js", "--force", "acp"},
					32: {"node", "/opt/cursor/dist/file_utils_host.js", "--type", "service"},
				},
			},
			{
				name: "pi bridge with pi --mode rpc",
				kind: "pi",
				info: PaneProcessInfo{ShellPID: 10, ForegroundGroupID: 20},
				tree: []procTreeEntry{
					{PID: 20, PPID: 10, PGID: 20},
					{PID: 30, PPID: 20, PGID: 30},
					{PID: 31, PPID: 30, PGID: 30},
				},
				args: map[int][]string{
					20: {"collie", "_bridge", "pi", "--approve"},
					30: {"/bin/sh", "/usr/local/bin/pi", "--mode", "rpc"},
					31: {"node", "/opt/pi/cli.js", "--mode", "rpc", "--approve"},
				},
			},
			{
				name: "env-wrapped custom ACP plugin bridge",
				kind: "custom-acp",
				info: PaneProcessInfo{ShellPID: 10, ForegroundGroupID: 20},
				tree: []procTreeEntry{
					{PID: 20, PPID: 10, PGID: 20},
					{PID: 30, PPID: 20, PGID: 30},
					{PID: 31, PPID: 30, PGID: 30},
				},
				args: map[int][]string{
					20: {"env", "FOO=1", "collie", "_bridge", "custom-acp", "--name", "wk-x"},
					30: {"/bin/sh", "/opt/custom/launcher.sh"},
					31: {"/opt/custom/custom-acp", "--acp"},
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if srv.paneHasWorkDescendant(tc.info, tc.kind, tc.tree, tc.args) {
					t.Fatalf("idle ACP bridge pane %q falsely reported active work", tc.name)
				}
			})
		}
	})

	t.Run("real user background jobs under ACP bridge or service host still count as active work", func(t *testing.T) {
		t.Parallel()
		baseInfo := PaneProcessInfo{
			ShellPID: 10, ForegroundGroupID: 20,
			ForegroundProcesses: []PaneProcess{{PID: 20, Name: "collie", Argv: []string{"collie", "_bridge", "doubao", "-y"}}},
		}
		baseTree := []procTreeEntry{
			{PID: 20, PPID: 10, PGID: 20},
			{PID: 30, PPID: 20, PGID: 30}, // doubao acp serve
			{PID: 31, PPID: 30, PGID: 30}, // file_utils_host
		}
		baseArgs := map[int][]string{
			20: {"collie", "_bridge", "doubao", "-y"},
			30: {"doubao", "acp", "serve", "-y"},
			31: {"/opt/doubao/file_utils_host"},
		}
		jobs := []struct {
			name string
			ppid int
			argv []string
		}{
			{"shell sleep under acp server", 30, []string{"sh", "-c", "sleep 60"}},
			{"go test under acp server", 30, []string{"go", "test", "./..."}},
			{"grep --type=service under acp server", 30, []string{"grep", "--type=service", "app.log"}},
			{"cat file_utils_host under acp server", 30, []string{"cat", "./file_utils_host"}},
			{"real command spawned beneath file_utils_host", 31, []string{"sleep", "30"}},
		}
		for _, tc := range jobs {
			t.Run(tc.name, func(t *testing.T) {
				tree := append(slices.Clone(baseTree), procTreeEntry{PID: 40, PPID: tc.ppid, PGID: 40})
				args := make(map[int][]string, len(baseArgs)+1)
				for k, v := range baseArgs {
					args[k] = slices.Clone(v)
				}
				args[40] = tc.argv
				if !srv.paneHasWorkDescendant(baseInfo, "doubao", tree, args) {
					t.Fatalf("real background job %q under ACP bridge was missed", tc.argv)
				}
			})
		}
	})
}

func TestHarness1221DreamBudgetSplitAndDynamicWindow(t *testing.T) {
	resetHistoryForTest(t)

	t.Run("dreamSessionLogBudget scales by window and preserves 240KiB small/unknown fallback", func(t *testing.T) {
		cases := []struct {
			win  int
			want int
		}{
			{0, 240 << 10},
			{128000, 240 << 10},
			{200000, 240 << 10},
			{400000, 384 << 10},
			{500000, 576 << 10},
			{512000, 576 << 10},
			{900000, 640 << 10},
			{1000000, 640 << 10},
		}
		for _, tc := range cases {
			if got := dreamSessionLogBudget(tc.win); got != tc.want {
				t.Fatalf("dreamSessionLogBudget(%d) = %d, want %d", tc.win, got, tc.want)
			}
		}
	})

	t.Run("routine event flood never evicts human or Collie chat messages", func(t *testing.T) {
		_, sp, _ := newWorkerErrTestEnv(t, nil)
		base := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
		sp.setLastDream(base.Add(-time.Hour))

		sp.mu.Lock()
		sp.st.Entries = append(sp.st.Entries,
			&Entry{ID: "e1", Role: "user", Thread: mainThread, At: base, Text: "MORNING_HUMAN_PRIORITY_NOTE"},
			&Entry{ID: "e2", Role: "collie", Thread: mainThread, At: base.Add(time.Minute), Text: "MORNING_COLLIE_REPLY_NOTE"},
		)
		// Add 650 routine event rows (more than old 500-line cap), including consecutive duplicates.
		for i := 0; i < 650; i++ {
			txt := fmt.Sprintf("worker w%d 完成了一轮", i)
			if i >= 100 && i < 110 {
				txt = "routine heartbeat ok"
			}
			sp.st.Entries = append(sp.st.Entries, &Entry{
				ID: fmt.Sprintf("ev%d", i), Role: "event", Thread: mainThread,
				At: base.Add(time.Duration(i+2) * time.Minute), Text: txt, Tone: "done",
			})
		}
		sp.st.Entries = append(sp.st.Entries,
			&Entry{ID: "e999", Role: "user", Thread: mainThread, At: base.Add(12 * time.Hour), Text: "EVENING_HUMAN_CHECKIN"},
		)
		sp.mu.Unlock()

		if err := sp.writeDreamInput(); err != nil {
			t.Fatalf("writeDreamInput: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(sp.routerDir(), "dream", "input.md"))
		if err != nil {
			t.Fatal(err)
		}
		content := string(raw)
		for _, want := range []string{
			"MORNING_HUMAN_PRIORITY_NOTE",
			"MORNING_COLLIE_REPLY_NOTE",
			"EVENING_HUMAN_CHECKIN",
			"older routine events omitted; human/Collie chat preserved",
		} {
			if !strings.Contains(content, want) {
				t.Fatalf("dream/input.md missing %q", want)
			}
		}
		// Consecutive identical routine events outside eviction window or within kept tail fold with (×N).
		// Verify earliest routine event was trimmed while newest survived.
		if strings.Contains(content, "worker w0 完成了一轮") {
			t.Fatal("oldest routine event should be trimmed by independent event cap")
		}
		if !strings.Contains(content, "worker w649 完成了一轮") {
			t.Fatal("newest routine event should be preserved")
		}
		// Check chronological order: morning human before evening human.
		if strings.Index(content, "MORNING_HUMAN_PRIORITY_NOTE") >= strings.Index(content, "EVENING_HUMAN_CHECKIN") {
			t.Fatal("merged chat/event lines lost chronological order")
		}
	})

	t.Run("large window retains daytime sessions while small window keeps 240KiB cap, and strips inline/timer noise", func(t *testing.T) {
		_, sp, _ := newWorkerErrTestEnv(t, nil)
		base := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
		sp.setLastDream(base.Add(-time.Hour))

		// Build 3 router sessions (~115 KiB each -> ~345 KiB total: >240 KiB, <576 KiB).
		// Session 1 also contains duplicate session_start_inline block and a no-op timer turn + actionable timer turn.
		inlineBlock := "[collie] Session start. Read memory.\n\n" +
			sessionStartInlineStartMarker + "\n=== memory/instructions.md ===\n" +
			strings.Repeat("REPEATED_INLINE_RULE_LINE\n", 80) +
			sessionStartInlineEndMarker + "\n\n[collie] 1 new event\n\n#t10 · chat:main · chat · from you · 09:05\n  SESSION_ONE_REAL_EVENT"

		makeBigMsgs := func(tag string, firstUser string) []map[string]any {
			msgs := []map[string]any{
				{"type": "user", "text": firstUser},
				{"type": "assistant", "text": tag + " initial reply"},
			}
			// No-op timer turn (read-only tool only, no reply/spawn/edit).
			msgs = append(msgs,
				map[string]any{"type": "user", "text": "[collie] 1 new event\n\n#t11 · chat:main · timer · from m1 · 09:30\n  NOOP_TIMER_POLL_" + tag},
				map[string]any{"type": "tool", "id": "t-ro-" + tag, "title": "Bash", "kind": "command", "input": "collie list", "output": "all idle", "status": "done"},
				map[string]any{"type": "assistant", "text": "静默无新增 " + tag},
			)
			// Actionable timer turn (runs collie reply).
			msgs = append(msgs,
				map[string]any{"type": "user", "text": "[collie] 1 new event\n\n#t12 · chat:main · timer · from m2 · 09:45\n  ACTIONABLE_TIMER_" + tag},
				map[string]any{"type": "tool", "id": "t-act-" + tag, "title": "Bash", "kind": "command", "input": `collie reply --re #t12 "alert"`, "output": `{"ok":true}`, "status": "done"},
				map[string]any{"type": "assistant", "text": "已汇报异常 " + tag},
			)
			// Pad to ~115 KiB with substantive user/assistant turns.
			chunk := strings.Repeat("substantive reasoning payload "+tag+" ", 35)
			for i := 0; i < 42; i++ {
				msgs = append(msgs,
					map[string]any{"type": "user", "text": fmt.Sprintf("[collie] 1 new event\n\n#t%d · chat:main · chat · from you\n  turn %d %s", 100+i, i, chunk)},
					map[string]any{"type": "assistant", "text": fmt.Sprintf("reply %d %s", i, chunk)},
				)
			}
			return msgs
		}

		for i, tag := range []string{"SESS_MORNING", "SESS_NOON", "SESS_EVENING"} {
			sid := fmt.Sprintf("router-dream-%d", i+1)
			firstU := "[collie] 1 new event\n\n#t1 · chat:main · chat · from you\n  start " + tag
			if i == 0 {
				firstU = inlineBlock
			}
			writeACPTestTranscript(t, sp, "cursor", sid, "", makeBigMsgs(tag, firstU))
			sp.s.remember(&Ended{
				Kind: "cursor", Cwd: sp.routerDir(), Name: routerName, Session: sid,
				Ended: base.Add(time.Duration(i+1) * 3 * time.Hour),
				Title: "Router " + tag,
			})
		}

		// 1) Small 200K window -> 240 KiB cap omits SESS_MORNING.
		sp.mu.Lock()
		sp.st.Settings.RouterKind = "cursor"
		sp.routerUsage = ctxUsage{Used: 90000, Window: 200000}
		sp.mu.Unlock()
		if err := sp.writeDreamInput(); err != nil {
			t.Fatalf("writeDreamInput(200K): %v", err)
		}
		smallRaw, err := os.ReadFile(filepath.Join(sp.routerDir(), "dream", "input.md"))
		if err != nil {
			t.Fatal(err)
		}
		smallTxt := string(smallRaw)
		if !strings.Contains(smallTxt, "older sessions left out for length") || strings.Contains(smallTxt, "### Router SESS_MORNING") {
			t.Fatalf("200K window should omit oldest session under 240KiB budget (len=%d)", len(smallTxt))
		}
		if !strings.Contains(smallTxt, "### Router SESS_EVENING") {
			t.Fatal("200K window should retain newest session")
		}

		// 2) Large 512K window -> 576 KiB cap retains ALL 3 sessions including SESS_MORNING,
		//    with repeated session_start_inline and no-op timer turns stripped.
		sp.mu.Lock()
		sp.routerUsage = ctxUsage{Used: 220000, Window: 512000}
		sp.mu.Unlock()
		if err := sp.writeDreamInput(); err != nil {
			t.Fatalf("writeDreamInput(512K): %v", err)
		}
		largeRaw, err := os.ReadFile(filepath.Join(sp.routerDir(), "dream", "input.md"))
		if err != nil {
			t.Fatal(err)
		}
		largeTxt := string(largeRaw)
		for _, want := range []string{
			"### Router SESS_MORNING",
			"### Router SESS_NOON",
			"### Router SESS_EVENING",
			"SESSION_ONE_REAL_EVENT",
			"ACTIONABLE_TIMER_SESS_MORNING",
			"(1 no-op timer turns omitted.)",
		} {
			if !strings.Contains(largeTxt, want) {
				t.Fatalf("512K dream/input.md missing %q", want)
			}
		}
		for _, forbid := range []string{
			"REPEATED_INLINE_RULE_LINE",
			sessionStartInlineStartMarker,
			"NOOP_TIMER_POLL_SESS_MORNING",
			"NOOP_TIMER_POLL_SESS_EVENING",
		} {
			if strings.Contains(largeTxt, forbid) {
				t.Fatalf("512K dream/input.md leaked stripped noise %q", forbid)
			}
		}
	})
}

func TestHarness1221RouterChinesePrefixAndTranscriptFirst(t *testing.T) {
	t.Run("Chinese prefix and error=null/error=0 never false-positive while 402/429/5xx still catch", func(t *testing.T) {
		for line, want := range map[string]bool{
			// Chinese prefixes and key=value zero/null fields -> false
			"已完成检查，状态正常（error=null，无需打扰）": false,
			"巡检通过，error=0，pending=0":      false,
			"error=null":                  false,
			"error=0":                     false,
			"  error=false, status=ok":    false,
			"巡检结果：API Error: 0 次":         false,
			"今天汇总说明包含 ⚠ Warning 示例":       false,
			"全部任务正常，error=null 且无新增阻塞":    false,

			// Real 402 / 429 / 5xx / CLI error banners -> true
			"API Error: 402 Payment Required":         true,
			"402 Payment Required":                    true,
			"unexpected status 402 Payment Required":  true,
			"Error 402: payment required":             true,
			"API Error: 429 RESOURCE_EXHAUSTED":       true,
			"429 Too Many Requests":                   true,
			"⎿  API Error: 500 Internal Server Error": true,
			"unexpected status 502 Bad Gateway":       true,
			"Error: 503 Service Unavailable":          true,
			"⎿  API Error: 529 overloaded":            true,
			"⚠ Error: upstream connection reset":      true,
			"Error: request failed":                   true,
			"● Error: invalid api key":                true,
		} {
			if got := isAgentErrLine(line); got != want {
				t.Errorf("isAgentErrLine(%q) = %v, want %v", line, got, want)
			}
		}

		// Multi-line screen with Chinese silent summary mentioning error=null must stay clean.
		zhScreen := strings.Join([]string{
			"[collie] 1 new event",
			"#t88 · chat:main · timer · from m5 · 21:00",
			"  检查服务状态",
			"已完成检查，状态正常（error=null，error=0，无需打扰）",
			"❯ ",
		}, "\n")
		if got := routerScreenError(zhScreen); got != "" {
			t.Fatalf("routerScreenError falsely matched Chinese error=null reply: %q", got)
		}

		// Real 402 / 429 / 5xx screens must still be caught.
		for _, errLine := range []string{
			"API Error: 402 Payment Required",
			"API Error: 429 RESOURCE_EXHAUSTED",
			"⎿  API Error: 503 Service Unavailable",
		} {
			scr := "[collie] 1 new event\n#t89 · chat:main · chat · from you\n  hi\n" + errLine + "\n❯ \n"
			if got := routerScreenError(scr); !strings.Contains(got, strings.TrimSpace(errLine)) {
				t.Fatalf("routerScreenError missed %q: got %q", errLine, got)
			}
		}
	})

	newRouterSettleEnv := func(t *testing.T, screen string) (*Super, string) {
		t.Helper()
		const pane = "r1:p1"
		_, sp, _ := newWorkerErrTestEnv(t, []workerErrMockPane{{
			name: routerName, paneID: pane, wsID: "r1", kind: "cursor", status: "idle",
			cwd: "/tmp", screen: screen,
		}})
		t.Cleanup(func() {
			sp.mu.Lock()
			sp.cancelRouterRetryLocked()
			sp.mu.Unlock()
		})
		sp.mu.Lock()
		sp.st.Settings.RouterKind = "cursor"
		sp.routerAskedAt = time.Now().Add(-10 * time.Second)
		sp.routerTurnPane = pane
		sp.mu.Unlock()
		return sp, pane
	}

	t.Run("routerSettled trusts clean local JSONL transcript over noisy PTY screen", func(t *testing.T) {
		sp, pane := newRouterSettleEnv(t, "API Error: 500 Internal Server Error\n❯ \n")
		sess := "cur-router-clean-1"
		writeACPTestTranscript(t, sp, "cursor", sess, pane, []map[string]any{
			{"type": "user", "text": "[collie] 1 new event\n\n#t201 · chat:main · timer · from m1\n  check health"},
			{"type": "assistant", "text": "已完成巡检，状态正常（error=null），保持静默。"},
		})
		sp.mu.Lock()
		sp.st.Triggers = []*Trigger{{ID: "t201", Source: "timer", Thread: mainThread, Status: "delivered"}}
		sp.routerTurnTriggers = []string{"t201"}
		sp.routerTurnSession = sess
		sp.routerTurnPreUserCnt = 0
		sp.mu.Unlock()

		sp.routerSettled(context.Background(), pane)

		sp.mu.Lock()
		defer sp.mu.Unlock()
		if sp.routerRetries != 0 || sp.routerErr != nil || sp.routerRetrying {
			t.Fatalf("clean local transcript should suppress PTY error false positive: retries=%d retrying=%v err=%+v",
				sp.routerRetries, sp.routerRetrying, sp.routerErr)
		}
		if sp.routerHandledTriggers["t201"].IsZero() {
			t.Fatalf("expected trigger t201 marked handled in routerHandledTriggers, got %+v", sp.routerHandledTriggers)
		}
	})

	t.Run("routerSettled falls back to PTY when transcript is missing, stale, or ends in error/tool", func(t *testing.T) {
		cases := []struct {
			name       string
			screen     string
			msgs       []map[string]any
			preUserCnt int
			trigID     string
			wantErrSub string
		}{
			{
				name:       "missing transcript catches 429 from PTY",
				screen:     "[collie] 1 new event\n#t301 · chat:main · chat · from you\n  ping\nAPI Error: 429 RESOURCE_EXHAUSTED\n❯ \n",
				msgs:       nil,
				trigID:     "t301",
				wantErrSub: "429",
			},
			{
				name:   "stale pre-turn transcript falls back to PTY 503",
				screen: "[collie] 1 new event\n#t302 · chat:main · chat · from you\n  ping\nAPI Error: 503 Service Unavailable\n❯ \n",
				msgs: []map[string]any{
					{"type": "user", "text": "[collie] 1 new event\n\n#t100 · chat:main · chat · from you\n  old turn"},
					{"type": "assistant", "text": "old reply"},
				},
				preUserCnt: 1,
				trigID:     "t302",
				wantErrSub: "503",
			},
			{
				name:   "transcript ending in structured error falls back to PTY 402",
				screen: "[collie] 1 new event\n#t303 · chat:main · chat · from you\n  ping\nAPI Error: 402 Payment Required\n❯ \n",
				msgs: []map[string]any{
					{"type": "user", "text": "[collie] 1 new event\n\n#t303 · chat:main · chat · from you\n  ping"},
					{"type": "turn_ended", "status": "error", "error": "API Error: 402 Payment Required"},
				},
				preUserCnt: 0,
				trigID:     "t303",
				wantErrSub: "402",
			},
			{
				name:   "transcript ending in plain API error text falls back to PTY 429",
				screen: "[collie] 1 new event\n#t304 · chat:main · chat · from you\n  ping\nAPI Error: 429 RESOURCE_EXHAUSTED\n❯ \n",
				msgs: []map[string]any{
					{"type": "user", "text": "[collie] 1 new event\n\n#t304 · chat:main · chat · from you\n  ping"},
					{"type": "assistant", "text": "API Error: 429 RESOURCE_EXHAUSTED"},
				},
				preUserCnt: 0,
				trigID:     "t304",
				wantErrSub: "429",
			},
			{
				name:   "transcript ending in tool without assistant reply falls back to PTY 502",
				screen: "[collie] 1 new event\n#t305 · chat:main · chat · from you\n  ping\nAPI Error: 502 Bad Gateway\n❯ \n",
				msgs: []map[string]any{
					{"type": "user", "text": "[collie] 1 new event\n\n#t305 · chat:main · chat · from you\n  ping"},
					{"type": "tool", "id": "tc-1", "title": "Bash", "kind": "command", "input": "collie list", "output": "ok", "status": "done"},
				},
				preUserCnt: 0,
				trigID:     "t305",
				wantErrSub: "502",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				sp, pane := newRouterSettleEnv(t, tc.screen)
				sess := "cur-router-fb-" + tc.trigID
				if tc.msgs != nil {
					writeACPTestTranscript(t, sp, "cursor", sess, pane, tc.msgs)
				}
				sp.mu.Lock()
				sp.st.Triggers = []*Trigger{{ID: tc.trigID, Source: "chat", Thread: mainThread, Status: "delivered"}}
				sp.routerTurnTriggers = []string{tc.trigID}
				sp.routerTurnSession = sess
				sp.routerTurnPreUserCnt = tc.preUserCnt
				sp.mu.Unlock()

				sp.routerSettled(context.Background(), pane)

				sp.mu.Lock()
				retrying := sp.routerRetrying
				retries := sp.routerRetries
				rErr := sp.routerErr
				sp.mu.Unlock()
				if !retrying && retries == 0 && rErr == nil {
					t.Fatalf("expected PTY fallback to detect %s error, but router settled silently", tc.wantErrSub)
				}
			})
		}
	})
}
