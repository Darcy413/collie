package collie

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFormatRouterMeter(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   routerMeter
		want string
	}{
		{
			name: "empty_zero_value",
			in:   routerMeter{},
			want: "",
		},
		{
			name: "full_200k_mixed_workers",
			in: routerMeter{
				Usage:   ctxUsage{Used: 84200, Window: 200000},
				Workers: routerWorkerCounts{Known: true, Working: 2, Idle: 1, Blocked: 1},
				Turn:    12,
			},
			want: "ctx 42% (84k/200k) · workers 2 working, 1 idle, 1 blocked · turn 12",
		},
		{
			name: "one_million_window_tokens_and_zero_workers",
			in: routerMeter{
				Usage:   ctxUsage{Used: 210000, Window: 1000000},
				Workers: routerWorkerCounts{Known: true},
				Turn:    27,
			},
			want: "ctx 21% (210k/1000k) · workers 0 · turn 27",
		},
		{
			name: "sub_1k_tokens_and_rounding",
			in: routerMeter{
				Usage: ctxUsage{Used: 500, Window: 200000},
			},
			want: "ctx 0% (500/200k)",
		},
		{
			name: "used_without_window_omits_pct",
			in: routerMeter{
				Usage: ctxUsage{Used: 84500},
				Turn:  3,
			},
			want: "ctx 85k · turn 3",
		},
		{
			name: "unsampled_usage_omits_ctx",
			in: routerMeter{
				Usage:   ctxUsage{Used: 0, Window: 200000},
				Workers: routerWorkerCounts{Known: true, Working: 1},
				Turn:    1,
			},
			want: "workers 1 working · turn 1",
		},
		{
			name: "errored_and_unknown_workers_omits_zero_buckets",
			in: routerMeter{
				Workers: routerWorkerCounts{Known: true, Blocked: 1, Errored: 2, Unknown: 1},
			},
			want: "workers 1 blocked, 2 errored, 1 unknown",
		},
		{
			name: "unknown_turn_and_workers_only_ctx",
			in: routerMeter{
				Usage: ctxUsage{Used: 128000, Window: 200000},
				Turn:  0,
			},
			want: "ctx 64% (128k/200k)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := formatRouterMeter(tc.in); got != tc.want {
				t.Fatalf("formatRouterMeter(%+v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestSnapshotRouterMeterLocked(t *testing.T) {
	t.Parallel()

	quarantined := &Worker{Name: "wk-quarantined", Kind: "claude", Status: workerStatusWorking}
	sp := &Super{
		st: &State{
			Workers: map[string]*Worker{
				routerName:       {Name: routerName, Kind: "claude", Status: workerStatusWorking},
				"wk-working":     {Name: "wk-working", Kind: "claude", Status: workerStatusWorking},
				"wk-starting":    {Name: "wk-starting", Kind: "codex", Status: workerStatusStarting},
				"wk-waiting":     {Name: "wk-waiting", Kind: "claude", Status: workerStatusWaiting},
				"wk-retrying":    {Name: "wk-retrying", Kind: "claude", Status: workerStatusRetrying},
				"wk-empty-agent": {Name: "wk-empty-agent", Kind: "agy", Status: ""},
				"wk-idle":        {Name: "wk-idle", Kind: "claude", Status: workerStatusIdle},
				"wk-done":        {Name: "wk-done", Kind: "codex", Status: workerStatusDone},
				"wk-blocked":     {Name: "wk-blocked", Kind: "claude", Status: workerStatusBlocked},
				"wk-error":       {Name: "wk-error", Kind: "claude", Status: workerStatusError},
				"wk-unknown":     {Name: "wk-unknown", Kind: "claude", Status: workerStatusUnknown},
				"wk-ended":       {Name: "wk-ended", Kind: "claude", Status: workerStatusDone, Ended: true},
				"wk-stopped":     {Name: "wk-stopped", Kind: "claude", Status: workerStatusIdle, Stopped: true},
				"wk-hibernating": {Name: "wk-hibernating", Kind: "claude", Status: workerStatusIdle, Hibernating: true},
				"wk-gone":        {Name: "wk-gone", Kind: "claude", Status: workerStatusGone},
				"wk-failed":      {Name: "wk-failed", Kind: "claude", Status: workerStatusFailed},
				"wk-quarantined": quarantined,
			},
		},
		workerRecoveryBlocked: true,
		quarantinedWorkers:    map[string]*Worker{"wk-quarantined": quarantined},
		routerRuntime: routerRuntime{
			routerUsage: ctxUsage{Used: 96000, Window: 200000},
		},
	}

	sp.mu.Lock()
	mid := sp.snapshotRouterMeterLocked(false)
	fresh := sp.snapshotRouterMeterLocked(true)
	sp.mu.Unlock()

	if mid.Usage.Used != 96000 || mid.Usage.Window != 200000 {
		t.Fatalf("mid-session usage = %+v, want 96000/200000", mid.Usage)
	}
	if fresh.Usage.Used != 0 || fresh.Usage.Window != 0 {
		t.Fatalf("fresh session must suppress stale routerUsage, got %+v", fresh.Usage)
	}
	wantWorkers := routerWorkerCounts{
		Known:   true,
		Working: 5, // working, starting, waiting, retrying, empty-agent
		Idle:    2, // idle, done
		Blocked: 1,
		Errored: 1,
		Unknown: 1,
	}
	if mid.Workers != wantWorkers {
		t.Fatalf("worker counts = %+v, want %+v", mid.Workers, wantWorkers)
	}
	if fresh.Workers != wantWorkers {
		t.Fatalf("fresh worker counts = %+v, want %+v", fresh.Workers, wantWorkers)
	}
}

func TestFormatDeliverPromptWithMeter(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 14, 14, 30, 0, 0, time.UTC)
	t1 := &Trigger{ID: "t57120", Thread: mainThread, Source: "chat", From: "you", Text: "check PR", At: at}
	t2 := &Trigger{ID: "t57121", Thread: mainThread, Source: "worker", From: "wk-a", Text: "done", At: at.Add(time.Minute)}
	meter := routerMeter{
		Usage:   ctxUsage{Used: 84000, Window: 200000},
		Workers: routerWorkerCounts{Known: true, Working: 2, Idle: 1},
		Turn:    9,
	}

	single := formatDeliverPromptWithMeter(routerName, false, "", 200, "collie", []*Trigger{t1}, meter)
	wantSingleHead := "[collie] 1 new event · ctx 42% (84k/200k) · workers 2 working, 1 idle · turn 9\n\n#t57120 · chat:main · chat · from you · 14:30\n"
	if !strings.HasPrefix(single, wantSingleHead) {
		t.Fatalf("single metered prompt mismatch:\nwant prefix:\n%s\ngot:\n%s", wantSingleHead, single)
	}

	batched := formatDeliverPromptWithMeter(routerName, false, "", 200, "collie", []*Trigger{t1, t2}, meter)
	wantBatchHead := "[collie] 2 new events (batched) · ctx 42% (84k/200k) · workers 2 working, 1 idle · turn 9\n\n#t57120 · "
	if !strings.HasPrefix(batched, wantBatchHead) {
		t.Fatalf("batched metered prompt mismatch:\nwant prefix:\n%s\ngot:\n%s", wantBatchHead, batched)
	}

	const preamble = "[collie] Session start. Read ROUTER.md.\nThere are no open tasks.\n"
	freshMeter := routerMeter{Workers: routerWorkerCounts{Known: true}, Turn: 1}
	freshPrompt := formatDeliverPromptWithMeter(routerName, true, preamble, 200, "collie", []*Trigger{t1}, freshMeter)
	if !strings.HasPrefix(freshPrompt, preamble+"\n[collie] 1 new event · workers 0 · turn 1\n\n#t57120 · ") {
		t.Fatalf("fresh prompt altered preamble or meter placement:\n%s", freshPrompt)
	}

	// Empty meter keeps legacy header verbatim.
	plain := formatDeliverPrompt(routerName, false, "", 200, "collie", []*Trigger{t1})
	if !strings.HasPrefix(plain, "[collie] 1 new event\n\n#t57120 · ") {
		t.Fatalf("empty-meter header changed:\n%s", plain)
	}

	// Worker prompts never carry the router meter.
	wkBrief := &Trigger{ID: "t57122", Thread: mainThread, Source: "system", From: routerName, Text: "Fix bug", At: at}
	if got := formatDeliverPromptWithMeter("wk-1", false, "", 200, "collie", []*Trigger{wkBrief}, meter); got != "Fix bug" {
		t.Fatalf("worker initial brief unexpectedly modified: %q", got)
	}
	wkFollow := &Trigger{ID: "t57123", Thread: mainThread, Source: "router", From: routerName, Text: "Add test", At: at}
	if got := formatDeliverPromptWithMeter("wk-1", false, "", 200, "collie", []*Trigger{wkFollow}, meter); strings.Contains(got, "ctx ") || strings.Contains(got, "workers ") {
		t.Fatalf("worker follow-up leaked router meter: %q", got)
	}
}

func TestDeliverRouterMeterEndToEnd(t *testing.T) {
	ctx := context.Background()

	t.Run("fresh_turn_1_omits_stale_ctx_and_subsequent_turn_uses_exact_transcript_count", func(t *testing.T) {
		_, sp, mock, logPath := newRouterAckTestEnv(t, "claude", "idle", "❯ ", true)
		sp.mu.Lock()
		sp.routerFresh = true
		sp.routerUsage = ctxUsage{Used: 150000, Window: 200000} // stale pre-handover sample
		sp.st.Workers["wk-run"] = &Worker{Name: "wk-run", Kind: "claude", Status: workerStatusWorking}
		sp.st.Workers["wk-idle"] = &Worker{Name: "wk-idle", Kind: "claude", Status: workerStatusIdle}
		sp.st.Workers["wk-blk"] = &Worker{Name: "wk-blk", Kind: "claude", Status: workerStatusBlocked}
		sp.st.Workers["wk-done-ended"] = &Worker{Name: "wk-done-ended", Kind: "claude", Status: workerStatusDone, Ended: true}
		sp.mu.Unlock()

		live := liveAgent{Name: routerName, Pane: mock.pane.paneID, Kind: "claude", Status: "idle", Ready: true, Session: mock.session}
		trig1 := sp.Ingest("chat", mainThread, "you", "first turn after handover", "", "", "")
		sp.deliverWithLive(ctx, routerName, []*Trigger{trig1}, &live, false)

		prompts := mock.promptTexts()
		if len(prompts) != 1 {
			t.Fatalf("prompts = %d, want 1", len(prompts))
		}
		if !strings.Contains(prompts[0], "\n[collie] 1 new event · workers 1 working, 1 idle, 1 blocked · turn 1\n") {
			t.Fatalf("fresh turn 1 meter mismatch:\n%s", prompts[0])
		}
		if strings.Contains(prompts[0], "ctx 75%") {
			t.Fatalf("fresh turn 1 leaked stale pre-handover ctx:\n%s", prompts[0])
		}

		// Record 3 turns in the session transcript (small file -> began == 0 -> exact)
		// and update sampled usage, then deliver turn 4.
		now := time.Now()
		appendRouterUserLog(t, logPath, prompts[0], now.Add(-3*time.Minute))
		appendRouterUserLog(t, logPath, "[collie] 1 new event\n\n#t2 · chat:main · chat · 10:01\n  turn 2", now.Add(-2*time.Minute))
		appendRouterUserLog(t, logPath, "[collie] 1 new event\n\n#t3 · chat:main · chat · 10:02\n  turn 3", now.Add(-time.Minute))

		sp.mu.Lock()
		sp.routerPendingAck = nil
		sp.routerUsage = ctxUsage{Used: 84000, Window: 200000}
		sp.st.Workers["wk-start"] = &Worker{Name: "wk-start", Kind: "codex", Status: workerStatusStarting}
		sp.mu.Unlock()

		trig2 := sp.Ingest("chat", mainThread, "you", "fourth turn", "", "", "")
		sp.deliverWithLive(ctx, routerName, []*Trigger{trig2}, &live, false)

		prompts = mock.promptTexts()
		if len(prompts) != 2 {
			t.Fatalf("prompts = %d, want 2", len(prompts))
		}
		wantLine := "[collie] 1 new event · ctx 42% (84k/200k) · workers 2 working, 1 idle, 1 blocked · turn 4\n"
		if !strings.HasPrefix(prompts[1], wantLine) {
			t.Fatalf("turn 4 meter mismatch:\nwant prefix: %q\ngot:\n%s", wantLine, prompts[1])
		}
	})

	t.Run("adopted_large_transcript_tail_seek_omits_inexact_turn_count", func(t *testing.T) {
		_, sp, mock, logPath := newRouterAckTestEnv(t, "claude", "idle", "❯ ", true)
		// Write >1 MiB transcript with >=30 messages inside the 1 MiB tail so
		// openTail() stops mid-file (began > 0) instead of expanding to byte 0.
		bigPayload := strings.Repeat("x", 32*1024)
		now := time.Now()
		for i := range 45 {
			appendRouterUserLog(t, logPath, "[collie] 1 new event\n\n#t0 · chat:main · chat · 10:00\n  "+bigPayload, now.Add(time.Duration(i-45)*time.Minute))
		}
		fi, err := os.Stat(logPath)
		if err != nil || fi.Size() <= 1<<20 {
			t.Fatalf("test transcript size = %d (err=%v), want >1 MiB", fi.Size(), err)
		}

		sp.mu.Lock()
		sp.routerUsage = ctxUsage{Used: 116000, Window: 200000}
		sp.mu.Unlock()

		live := liveAgent{Name: routerName, Pane: mock.pane.paneID, Kind: "claude", Status: "idle", Ready: true, Session: mock.session}
		trig := sp.Ingest("chat", mainThread, "you", "after hub restart", "", "", "")
		sp.deliverWithLive(ctx, routerName, []*Trigger{trig}, &live, false)

		prompts := mock.promptTexts()
		if len(prompts) != 1 {
			t.Fatalf("prompts = %d, want 1", len(prompts))
		}
		wantLine := "[collie] 1 new event · ctx 58% (116k/200k) · workers 0\n"
		if !strings.HasPrefix(prompts[0], wantLine) {
			t.Fatalf("adopted >1 MiB session must omit inexact turn count:\nwant prefix: %q\ngot:\n%s", wantLine, prompts[0])
		}
		if strings.Contains(prompts[0], " · turn ") {
			t.Fatalf("adopted >1 MiB session fabricated a turn count:\n%s", prompts[0])
		}
	})

	t.Run("missing_transcript_omits_turn_cleanly", func(t *testing.T) {
		_, sp, mock, _ := newRouterAckTestEnv(t, "claude", "idle", "❯ ", false)
		sp.mu.Lock()
		sp.routerUsage = ctxUsage{Used: 40000, Window: 200000}
		sp.mu.Unlock()

		live := liveAgent{Name: routerName, Pane: mock.pane.paneID, Kind: "claude", Status: "idle", Ready: true}
		trig := sp.Ingest("chat", mainThread, "you", "no transcript yet", "", "", "")
		sp.deliverWithLive(ctx, routerName, []*Trigger{trig}, &live, false)

		prompts := mock.promptTexts()
		if len(prompts) != 1 {
			t.Fatalf("prompts = %d, want 1", len(prompts))
		}
		wantLine := "[collie] 1 new event · ctx 20% (40k/200k) · workers 0\n"
		if !strings.HasPrefix(prompts[0], wantLine) {
			t.Fatalf("missing-transcript prompt mismatch:\nwant prefix: %q\ngot:\n%s", wantLine, prompts[0])
		}
	})
}

func TestRouterMeterPreservesEventParsersAndScreenDetectors(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	meter := routerMeter{
		Usage:   ctxUsage{Used: 120000, Window: 200000},
		Workers: routerWorkerCounts{Known: true, Working: 2, Idle: 1, Blocked: 1, Errored: 1},
		Turn:    17,
	}
	triggers := []*Trigger{
		{
			ID:     "t57201",
			Source: "worker",
			Thread: mainThread,
			From:   "wk-alpha",
			At:     now,
			Text:   "Worker log quoted:\n⎿  API Error: 529 overloaded\nNot logged in · Please run /login",
		},
		{
			ID:     "t57202",
			Source: "chat",
			Thread: mainThread,
			From:   "you",
			At:     now.Add(time.Second),
			Text:   "Please summarize status.",
		},
	}

	singlePrompt := formatDeliverPromptWithMeter(routerName, false, "", 200, "collie", triggers[:1], meter)
	batchPrompt := formatDeliverPromptWithMeter(routerName, false, "", 200, "collie", triggers, meter)

	// 1) Recovery header matching (msg_lifecycle.go).
	if !routerUserHasDeliveryHeaders(singlePrompt, []string{"t57201"}) {
		t.Fatalf("routerUserHasDeliveryHeaders rejected metered single prompt:\n%s", singlePrompt)
	}
	if !routerUserHasDeliveryHeaders(batchPrompt, []string{"t57201", "t57202"}) {
		t.Fatalf("routerUserHasDeliveryHeaders rejected metered batch prompt:\n%s", batchPrompt)
	}

	// 2) External session / transcript ownership markers (external.go).
	for _, p := range []string{singlePrompt, batchPrompt} {
		if !collieSession(firstLine(p)) {
			t.Fatalf("collieSession rejected metered header %q", firstLine(p))
		}
		tmp := filepath.Join(t.TempDir(), "router.jsonl")
		if err := os.WriteFile(tmp, []byte(p), 0o600); err != nil {
			t.Fatal(err)
		}
		if !collieTranscriptMarked(tmp) {
			t.Fatalf("collieTranscriptMarked rejected metered prompt:\n%s", p)
		}
	}

	// 3) Unsent composer check (super_worker_runtime.go).
	if !screenHasUnsentPrompt("● Done.\n❯ [collie] 1 new event\n  ? for shortcuts", singlePrompt) {
		t.Fatalf("screenHasUnsentPrompt failed to match metered prompt against composer line")
	}

	// 4) Unified screen boundary, auth-wall, and error detectors (cli_auth.go + super_router.go),
	//    including narrow 36-col wrapping (with "1 errored") and ACP clipped single-line echoes,
	//    both with and without LastPrompts.
	for _, tc := range []struct {
		name   string
		prompt string
	}{
		{"single", singlePrompt},
		{"batch", batchPrompt},
	} {
		rendered := "❯ " + strings.TrimRight(tc.prompt, "\n")
		wrapped36 := hardWrapForTest(rendered, 36)
		acpLine := "> " + clip(oneLine(tc.prompt), bridgePromptPreviewBytes)
		acpWrapped := hardWrapForTest(acpLine, 44)

		for _, shape := range []struct {
			name    string
			body    string
			prompts []string
		}{
			{"normal_with_prompt", rendered, []string{tc.prompt}},
			{"normal_no_prompt", rendered, nil},
			{"wrapped36_with_prompt", wrapped36, []string{tc.prompt}},
			{"wrapped36_no_prompt", wrapped36, nil},
			{"acp_with_prompt", acpLine, []string{tc.prompt}},
			{"acp_no_prompt", acpLine, nil},
			{"acp_wrapped_with_prompt", acpWrapped, []string{tc.prompt}},
			{"acp_wrapped_no_prompt", acpWrapped, nil},
		} {
			t.Run(tc.name+"/"+shape.name, func(t *testing.T) {
				if wall, hasWall, errMsg := inspectRouterScreen(shape.body+"\n❯ \n", shape.prompts); hasWall || errMsg != "" {
					t.Fatalf("clean metered screen false-positived: hasWall=%v wall=%+v err=%q\nscreen:\n%s", hasWall, wall, errMsg, shape.body)
				}
				if _, _, errMsg := inspectRouterScreen(shape.body+"\nAPI Error: 429 RESOURCE_EXHAUSTED\n", shape.prompts); !strings.Contains(errMsg, "429 RESOURCE_EXHAUSTED") {
					t.Fatalf("metered screen hid genuine post-prompt 429 error: got %q", errMsg)
				}
				if wall, hasWall, _ := inspectRouterScreen(shape.body+"\nNot logged in · Please run /login\n", shape.prompts); !hasWall || wall.Rule != cliAuthRuleLoginBanner {
					t.Fatalf("metered screen hid genuine post-prompt login wall: hasWall=%v wall=%+v", hasWall, wall)
				}
			})
		}
	}
}
