package collie

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLayer1RouterDocPerTopicPacingAndSpawnAttribution(t *testing.T) {
	t.Parallel()

	sp, _, _ := newPendingTestEnv(t)
	sp.bin = "collie"
	if err := sp.writeRouterFiles(); err != nil {
		t.Fatalf("writeRouterFiles: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(sp.routerDir(), "ROUTER.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > 4864 {
		t.Fatalf("ROUTER.md size = %d > 4864", len(b))
	}
	doc := string(b)
	turnStart := strings.Index(doc, "## Turn & Reply\n")
	turnEnd := strings.Index(doc, "\n## Memory ")
	if turnStart < 0 || turnEnd <= turnStart {
		t.Fatalf("missing ## Turn & Reply bounds:\n%s", doc)
	}
	turnSec := strings.TrimSpace(doc[turnStart:turnEnd])
	if len(turnSec) > 1060 {
		t.Fatalf("Turn & Reply size = %d > 1060:\n%s", len(turnSec), turnSec)
	}
	turnLower := strings.ToLower(turnSec)
	for _, neg := range []string{"never", "don't", "do not", "avoid", "instead of"} {
		if strings.Contains(turnLower, neg) {
			t.Fatalf("Turn & Reply must stay strictly positive (found %q):\n%s", neg, turnSec)
		}
	}
	for _, want := range []string{
		"Per human topic: dispatch+`collie reply` as handled before next; stop/memory/ after; [spilled; run ...]->show ID.",
		"`spawn [--cwd/machine/name] [--label L] [--topic \"t\"] [--origin ID] [--oneshot] [--resume W] - <<'EOF'`",
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("ROUTER.md missing %q:\n%s", want, doc)
		}
	}

	// Long binary path + full defaults must also stay <= 4864 B.
	sp.bin = "/usr/local/bin/collie"
	sp.mu.Lock()
	sp.st.Settings.WorkerKind = "codex"
	sp.st.Settings.WorkerCwd = sp.s.home
	sp.st.Settings.WorkerMachine = "macbook"
	sp.st.Settings.WorkerModel = "o4-mini"
	sp.st.Settings.WorkerEffort = "high"
	sp.mu.Unlock()
	if err := sp.writeRouterFiles(); err != nil {
		t.Fatalf("writeRouterFiles long defaults: %v", err)
	}
	bLong, err := os.ReadFile(filepath.Join(sp.routerDir(), "ROUTER.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(bLong) > 4864 {
		t.Fatalf("ROUTER.md with long defaults = %d > 4864", len(bLong))
	}
}

func TestLayer2SpawnReAlias(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		wantOrigin string
		wantTopic  string
	}{
		{
			name:       "re before brief",
			args:       []string{"--re", "t123", "--topic", "反馈对账", "Investigate issue"},
			wantOrigin: "t123",
			wantTopic:  "反馈对账",
		},
		{
			name:       "re after brief",
			args:       []string{"Investigate issue", "--re", "e456"},
			wantOrigin: "e456",
		},
		{
			name:       "explicit origin wins over re",
			args:       []string{"--origin", "e10", "--re", "t99", "Investigate issue"},
			wantOrigin: "e10",
		},
		{
			name:       "blank origin falls back to re",
			args:       []string{"--origin", "  ", "--re", "t77", "Investigate issue"},
			wantOrigin: "t77",
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body, err := parseSpawn(tc.args, nil, true)
			if err != nil {
				t.Fatalf("parseSpawn(%v): %v", tc.args, err)
			}
			if got, _ := body["origin"].(string); got != tc.wantOrigin {
				t.Fatalf("origin = %q, want %q (body=%+v)", got, tc.wantOrigin, body)
			}
			if tc.wantTopic != "" {
				if got, _ := body["topic"].(string); got != tc.wantTopic {
					t.Fatalf("topic = %q, want %q", got, tc.wantTopic)
				}
			}
		})
	}
}

func TestLayer2PublishEntryLockedWorkerTopicFallback(t *testing.T) {
	t.Parallel()

	sp, _, _ := newPendingTestEnv(t)
	now := time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC)
	sp.mu.Lock()
	sp.st.Entries = append(sp.st.Entries, &Entry{
		ID:     "e10",
		Role:   "user",
		Thread: mainThread,
		Text:   "帮我核对巡检清单",
		Topic:  "清单对账",
		At:     now,
	})
	sp.st.Workers["wk-origin-only"] = &Worker{
		ID:          "w1",
		Name:        "wk-origin-only",
		Thread:      mainThread,
		OriginEntry: "e10",
		Topic:       "",
		CreatedAt:   now.Add(2 * time.Second),
	}
	sp.st.Workers["wk-explicit"] = &Worker{
		ID:          "w2",
		Name:        "wk-explicit",
		Thread:      mainThread,
		OriginEntry: "e10",
		Topic:       "显式话题",
		CreatedAt:   now.Add(2 * time.Second),
	}
	eFallback := sp.addEntryLocked("event", mainThread, "派出 wk-origin-only", "wk-origin-only", "spawn")
	eExplicit := sp.addEntryLocked("event", mainThread, "派出 wk-explicit", "wk-explicit", "spawn")
	sp.mu.Unlock()

	if eFallback.Topic != "清单对账" {
		t.Fatalf("eFallback.Topic = %q, want %q via workerTopicLocked", eFallback.Topic, "清单对账")
	}
	if eExplicit.Topic != "显式话题" {
		t.Fatalf("eExplicit.Topic = %q, want %q", eExplicit.Topic, "显式话题")
	}
}

func TestLayer2ReplyBackfillsMentionedBareWorkers(t *testing.T) {
	t.Parallel()

	sp, _, _ := newPendingTestEnv(t)
	base := time.Date(2026, 12, 22, 15, 2, 30, 0, time.UTC)
	curNow := base
	sp.nowFn = func() time.Time { return curNow }

	sp.mu.Lock()
	u1 := &Entry{ID: "e100", Role: "user", Thread: mainThread, Text: "处理社区反馈和 v0.2.3", Topic: "反馈对账", At: base.Add(-20 * time.Second)}
	u2 := &Entry{ID: "e101", Role: "user", Thread: mainThread, Text: "顺便看巡检清单", Topic: "清单对账", At: base.Add(-10 * time.Second)}
	sp.st.Entries = append(sp.st.Entries, u1, u2)
	sp.st.Triggers = append(sp.st.Triggers,
		&Trigger{ID: "t100", Source: "chat", Thread: mainThread, From: "you", Ref: u1.ID, Entry: u1.ID, Topic: u1.Topic, Text: u1.Text, At: u1.At, Status: "delivered"},
		&Trigger{ID: "t101", Source: "chat", Thread: mainThread, From: "you", Ref: u2.ID, Entry: u2.ID, Topic: u2.Topic, Text: u2.Text, At: u2.At, Status: "delivered"},
	)

	// Bare worker spawned 10s ago with empty Topic & OriginEntry.
	wBare := &Worker{ID: "w-bare", Name: "wk-1", Thread: mainThread, CreatedAt: base}
	// Word-boundary neighbor that must NOT match "wk-1" mention.
	wNeighbor := &Worker{ID: "w-10", Name: "wk-10", Thread: mainThread, CreatedAt: base}
	// Stale bare worker (>90s old) that must NOT be backfilled even when mentioned.
	wOld := &Worker{ID: "w-old", Name: "wk-old", Thread: mainThread, CreatedAt: base.Add(-120 * time.Second)}
	// Conflicting-topic worker with empty OriginEntry: must NOT get OriginEntry from a different topic reply.
	wConflict := &Worker{ID: "w-conf", Name: "wk-other", Thread: mainThread, Topic: "清单对账", CreatedAt: base}
	// Worker with Topic already set and empty OriginEntry: gets ONLY OriginEntry backfilled on same-topic reply.
	wPartial := &Worker{ID: "w-part", Name: "wk-part", Thread: mainThread, Topic: "反馈对账", CreatedAt: base}

	sp.st.Workers[wBare.Name] = wBare
	sp.st.Workers[wNeighbor.Name] = wNeighbor
	sp.st.Workers[wOld.Name] = wOld
	sp.st.Workers[wConflict.Name] = wConflict
	sp.st.Workers[wPartial.Name] = wPartial

	spBareOrig := &Entry{ID: "e110", Role: "event", Tone: "spawn", Thread: mainThread, Ref: "wk-1", WorkerID: "w-bare", Text: "派出 wk-1", At: base}
	spNeighborOrig := &Entry{ID: "e111", Role: "event", Tone: "spawn", Thread: mainThread, Ref: "wk-10", WorkerID: "w-10", Text: "派出 wk-10", At: base}
	spOldOrig := &Entry{ID: "e112", Role: "event", Tone: "spawn", Thread: mainThread, Ref: "wk-old", WorkerID: "w-old", Text: "派出 wk-old", At: base.Add(-120 * time.Second)}
	sp.st.Entries = append(sp.st.Entries, spBareOrig, spNeighborOrig, spOldOrig)
	sp.mu.Unlock()

	curNow = base.Add(15 * time.Second)
	// Reply with --re t100 (inherits Topic from u1 even when --topic is omitted), mentioning wk-1, wk-part, wk-old, wk-other.
	_, _, _, err := sp.postReplyWithGroundingAndSupersedes(
		mainThread,
		"已派wk-1去处理回复，顺便让 `wk-part` 核对版本；注意旧的 wk-old 和另一话题的 wk-other 不用动。",
		"t100", "", nil, false, nil, SourceMeta{}, false, "", nil, nil, approvalScope{},
	)
	if err != nil {
		t.Fatalf("postReply: %v", err)
	}

	sp.mu.Lock()
	gotBareTopic, gotBareOrig := sp.st.Workers["wk-1"].Topic, sp.st.Workers["wk-1"].OriginEntry
	gotNeighborTopic, gotNeighborOrig := sp.st.Workers["wk-10"].Topic, sp.st.Workers["wk-10"].OriginEntry
	gotOldTopic, gotOldOrig := sp.st.Workers["wk-old"].Topic, sp.st.Workers["wk-old"].OriginEntry
	gotConfTopic, gotConfOrig := sp.st.Workers["wk-other"].Topic, sp.st.Workers["wk-other"].OriginEntry
	gotPartTopic, gotPartOrig := sp.st.Workers["wk-part"].Topic, sp.st.Workers["wk-part"].OriginEntry
	var spBareNow, spNeighborNow, spOldNow *Entry
	for _, ent := range sp.st.Entries {
		switch ent.ID {
		case "e110":
			spBareNow = ent
		case "e111":
			spNeighborNow = ent
		case "e112":
			spOldNow = ent
		}
	}
	sp.mu.Unlock()

	if gotBareTopic != "反馈对账" || gotBareOrig != "e100" {
		t.Fatalf("wk-1 = (%q, %q), want (%q, %q)", gotBareTopic, gotBareOrig, "反馈对账", "e100")
	}
	if spBareNow == nil || spBareNow.Topic != "反馈对账" {
		t.Fatalf("spawn entry e110 topic = %v, want 反馈对账", spBareNow)
	}
	if spBareOrig.Topic != "" {
		t.Fatalf("spawn entry e110 must use copy-on-write, original pointer was mutated to %q", spBareOrig.Topic)
	}
	if gotNeighborTopic != "" || gotNeighborOrig != "" || (spNeighborNow != nil && spNeighborNow.Topic != "") {
		t.Fatalf("wk-10 must not match wk-1 mention: worker=(%q,%q) entry=%v", gotNeighborTopic, gotNeighborOrig, spNeighborNow)
	}
	if gotOldTopic != "" || gotOldOrig != "" || (spOldNow != nil && spOldNow.Topic != "") {
		t.Fatalf("stale wk-old (>90s) must not be backfilled: worker=(%q,%q) entry=%v", gotOldTopic, gotOldOrig, spOldNow)
	}
	if gotConfTopic != "清单对账" || gotConfOrig != "" {
		t.Fatalf("conflicting-topic wk-other must not bridge OriginEntry: (%q,%q)", gotConfTopic, gotConfOrig)
	}
	if gotPartTopic != "反馈对账" || gotPartOrig != "e100" {
		t.Fatalf("wk-part partial backfill = (%q,%q), want (反馈对账, e100)", gotPartTopic, gotPartOrig)
	}

	// Verify backfilled fields survive SQLite flush & reload.
	sp.flush()
	reloaded, err := loadState(sp.db, sp.dir)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if rw := reloaded.Workers["wk-1"]; rw == nil || rw.Topic != "反馈对账" || rw.OriginEntry != "e100" {
		t.Fatalf("reloaded wk-1 = %+v, want persisted Topic and OriginEntry", rw)
	}
	var foundE110 *Entry
	for _, ent := range reloaded.Entries {
		if ent.ID == "e110" {
			foundE110 = ent
			break
		}
	}
	if foundE110 == nil || foundE110.Topic != "反馈对账" {
		t.Fatalf("reloaded e110 = %+v, want persisted Topic", foundE110)
	}
}

func TestLayer2MidTurnDeliveryHeaderAndParsers(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC)
	t1 := &Trigger{ID: "t1", Thread: mainThread, Source: "chat", From: "you", Text: "消息A", At: now}
	t2 := &Trigger{ID: "t2", Thread: mainThread, Source: "chat", From: "you", Text: "消息B", At: now.Add(time.Second)}
	meter := routerMeter{Turn: 3}

	newOne := formatDeliverPromptWithMode(routerName, false, "", 200, "collie", []*Trigger{t1}, meter, false)
	if !strings.HasPrefix(newOne, "[collie] 1 new event · ") {
		t.Fatalf("non-mid-turn single header = %q", firstLine(newOne))
	}
	newTwo := formatDeliverPromptWithMode(routerName, false, "", 200, "collie", []*Trigger{t1, t2}, meter, false)
	if !strings.HasPrefix(newTwo, "[collie] 2 new events (batched) · ") {
		t.Fatalf("non-mid-turn batch header = %q", firstLine(newTwo))
	}

	midOne := formatDeliverPromptWithMode(routerName, false, "", 200, "collie", []*Trigger{t1}, meter, true)
	if !strings.HasPrefix(midOne, "[collie] 1 mid-turn event · ") {
		t.Fatalf("mid-turn single header = %q", firstLine(midOne))
	}
	midTwo := formatDeliverPromptWithMode(routerName, false, "", 200, "collie", []*Trigger{t1, t2}, meter, true)
	if !strings.HasPrefix(midTwo, "[collie] 2 mid-turn events (batched) · ") {
		t.Fatalf("mid-turn batch header = %q", firstLine(midTwo))
	}

	// Fresh session preamble must never be labeled mid-turn.
	freshPrompt := formatDeliverPromptWithMode(routerName, true, "[collie] Session start.", 200, "collie", []*Trigger{t1}, meter, true)
	if !strings.Contains(freshPrompt, "[collie] 1 new event") || strings.Contains(freshPrompt, "mid-turn") {
		t.Fatalf("fresh session prompt must stay new event:\n%s", freshPrompt)
	}

	// Fallback parser & external transcript marker recognition must cover mid-turn envelopes.
	for _, hdr := range []string{
		"[collie] 1 new event",
		"[collie] 2 new events (batched)",
		"[collie] 1 mid-turn event",
		"[collie] 1 mid-turn event · ctx 24%",
		"[collie] 3 mid-turn events (batched) · ctx 24%",
	} {
		if !isCollieEventBatchHeader(hdr) {
			t.Fatalf("isCollieEventBatchHeader(%q) = false, want true", hdr)
		}
	}
	for _, content := range []string{midOne, midTwo} {
		p := filepath.Join(t.TempDir(), "tx.jsonl")
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if !collieTranscriptMarked(p) {
			t.Fatalf("collieTranscriptMarked failed for mid-turn transcript:\n%s", content)
		}
	}
}
