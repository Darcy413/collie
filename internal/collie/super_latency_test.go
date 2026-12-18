package collie

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRouterLatencyJSONLForNativeMidTurn(t *testing.T) {
	_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
		{name: routerName, paneID: "w0:p0", wsID: "w0", kind: "agy", status: "working", cwd: t.TempDir(), screen: "❯ "},
	})
	stop := sync.OnceFunc(sp.startRouterLatencyLog())
	t.Cleanup(stop)
	ctx := context.Background()
	clock := time.Now().Add(-2 * time.Second)
	sp.nowFn = func() time.Time { return clock }
	low := sp.Ingest("timer", mainThread, "tm1", "patrol", "", routerName, "tm1")
	human := sp.Ingest("chat", mainThread, "you", "private prompt", "", routerName, "")
	clock = clock.Add(1750 * time.Millisecond)
	sp.tick(ctx)
	_, prompt := mock.lastPrompt()
	if !strings.Contains(prompt, "private prompt") || strings.Contains(prompt, "patrol") || human.Status != "delivered" || low.Status != "queued" {
		t.Fatalf("native mid-turn dispatch: human=%s low=%s", human.Status, low.Status)
	}

	delivered := clock
	clock = clock.Add(100 * time.Millisecond)
	if notice, _ := sp.ReplyWithSource(mainThread, "channel alert", "", nil, false, nil, SourceMeta{Label: "系统 · 通道哨兵"}); notice == nil {
		t.Fatal("sentinel notice was not accepted")
	}
	assertRouterLatencyPending(t, sp, human, true)
	clock = clock.Add(150 * time.Millisecond)
	reply, _ := sp.Reply(mainThread, "private response", "#"+human.ID, nil)
	if reply == nil {
		t.Fatal("first reply was not accepted")
	}
	sp.Reply(mainThread, "later response", "#"+human.ID, nil)
	stop()
	rows := readRouterLatency(t, filepath.Join(sp.dir, "cache", "router-latency.jsonl"))
	if len(rows) != 2 || rows[0].Stage != "delivered" || rows[1].Stage != "first_reply" {
		t.Fatalf("unexpected dispatch order: %+v", rows)
	}
	for _, row := range rows {
		if row.Trigger != human.ID || row.QueueMS != 1750 || !row.MidTurn || !row.Delivered.Equal(delivered) {
			t.Fatalf("unexpected latency sample: %+v", row)
		}
	}
	first := rows[1]
	if !reply.At.Equal(clock) || first.ProcessMS == nil || first.TotalMS == nil || *first.ProcessMS != 250 || *first.TotalMS != 2000 {
		t.Fatalf("unexpected first reply: %+v", first)
	}
}

func readRouterLatency(t *testing.T, path string) []routerLatency {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || bytes.Contains(data, []byte("private")) || !bytes.HasSuffix(data, []byte("\n")) {
		t.Fatalf("invalid latency log, err=%v", err)
	}
	var rows []routerLatency
	for line := range bytes.Lines(data) {
		var sample routerLatency
		if err := json.Unmarshal(line, &sample); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, sample)
	}
	return rows
}

func TestRouterLatencyConcurrentRotation(t *testing.T) {
	sp := &Super{dir: t.TempDir()}
	path := filepath.Join(sp.dir, "cache", "router-latency.jsonl")
	appendRouterLatency(sp.dir, routerLatency{Trigger: "old"})
	if err := os.Truncate(path, routerLatencyLimit); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".1", 0700); err != nil {
		t.Fatal(err)
	}
	appendRouterLatency(sp.dir, routerLatency{Trigger: "unrotatable"})
	if fi, err := os.Stat(path); err != nil || fi.Size() != routerLatencyLimit {
		t.Fatal("failed rotation bypassed the limit")
	}
	if err := os.Remove(path + ".1"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".1", []byte("old backup"), 0600); err != nil {
		t.Fatal(err)
	}
	stop := sp.startRouterLatencyLog()
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Go(func() {
			for _, stage := range []string{"delivered", "first_reply"} {
				sp.mu.Lock()
				sp.logRouterLatencyLocked(routerLatency{Trigger: fmt.Sprint(i), Stage: stage})
				sp.mu.Unlock()
			}
		})
	}
	wg.Wait()
	stop()
	if fi, err := os.Stat(path + ".1"); err != nil || fi.Size() != routerLatencyLimit {
		t.Fatalf("backup was not replaced: %v, %v", fi, err)
	}
	stages := map[string][]string{}
	for _, row := range readRouterLatency(t, path) {
		stages[row.Trigger] = append(stages[row.Trigger], row.Stage)
	}
	for i := range 64 {
		if got := strings.Join(stages[fmt.Sprint(i)], ","); got != "delivered,first_reply" {
			t.Errorf("trigger %d: %s", i, got)
		}
	}
	// A stopped or saturated writer must never hold up the next prompt.
	sp.logRouterLatencyLocked(routerLatency{})
	sp.routerLatencyLog = make(chan routerLatency, 1)
	sp.logRouterLatencyLocked(routerLatency{Trigger: "kept"})
	sp.logRouterLatencyLocked(routerLatency{Trigger: "dropped"})
	if got := <-sp.routerLatencyLog; got.Trigger != "kept" {
		t.Fatalf("backlog overwritten: %+v", got)
	}
}

func TestRouterLatencySystemReplyDoesNotSettle(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		name := "unquoted"
		if explicit {
			name = "explicit"
		}
		t.Run(name, func(t *testing.T) {
			_, sp, _ := newWorkerErrTestEnv(t, nil)
			sp.mu.Lock()
			user := sp.addEntryLocked("user", mainThread, "human question", "", "")
			human := sp.ingestLocked("chat", mainThread, "you", user.Text, "", routerName, user.ID)
			seedRouterLatencyTurnLocked(sp, human)
			sp.mu.Unlock()

			re := ""
			if explicit {
				re = "#" + human.ID
			}
			const label = "系统 · 通道哨兵"
			notice, warn := sp.ReplyWithTopic(mainThread, "channel alert", re, nil, false, nil, SourceMeta{Label: label}, true, "后台例行巡检")
			if notice == nil || notice.Thread != mainThread || notice.SourceLabel != label || warn != "" {
				t.Fatalf("expected sentinel to be posted to chat:main, got %+v, warning %q", notice, warn)
			}
			assertRouterLatencyPending(t, sp, human, true)
		})
	}
}

func TestRouterLatencyExplicitMidTurnReplySettlesOnlyTarget(t *testing.T) {
	_, sp, _ := newWorkerErrTestEnv(t, nil)
	sp.mu.Lock()
	// A chat trigger can lack an entry link; its --re quote then has no
	// entry ID. The turn-wide classifier alone cannot distinguish A from B.
	a := sp.ingestLocked("chat", mainThread, "you", "question A", "", routerName, "")
	b := sp.ingestLocked("chat", mainThread, "you", "question B", "", routerName, "")
	a.Topic, b.Topic = "发布计划", "值班排查"
	seedRouterLatencyTurnLocked(sp, a, b)
	sp.mu.Unlock()

	if reply, warn := sp.Reply(mainThread, "answer A", "#"+a.ID, nil); reply == nil || warn != "" {
		t.Fatalf("explicit reply to A was not accepted: %+v, warning %q", reply, warn)
	}
	assertRouterLatencyPending(t, sp, a, false)
	assertRouterLatencyPending(t, sp, b, true)

	if reply, warn := sp.Reply(mainThread, "answer B", "#"+b.ID, nil); reply == nil || warn != "" {
		t.Fatalf("explicit reply to B was not accepted: %+v, warning %q", reply, warn)
	}
	assertRouterLatencyPending(t, sp, b, false)
}

func TestRouterLatencyExplicitMidTurnReplyIncludesSameEntryAttachment(t *testing.T) {
	_, sp, _ := newWorkerErrTestEnv(t, nil)
	sp.mu.Lock()
	user := sp.addEntryLocked("user", mainThread, "human question", "", "")
	a := sp.ingestLocked("chat", mainThread, "you", user.Text, "", routerName, user.ID)
	attachment := sp.ingestLocked("chat", mainThread, "you", "附件：\ndiagram.png", "", routerName, user.ID)
	seedRouterLatencyTurnLocked(sp, a, attachment)
	sp.mu.Unlock()

	if reply, warn := sp.Reply(mainThread, "answer with attachment context", "#"+a.ID, nil); reply == nil || warn != "" {
		t.Fatalf("explicit reply to A was not accepted: %+v, warning %q", reply, warn)
	}
	assertRouterLatencyPending(t, sp, a, false)
	assertRouterLatencyPending(t, sp, attachment, false)
}

func TestRouterLatencyDoesNotReattributeEarlierNotice(t *testing.T) {
	_, sp, _ := newWorkerErrTestEnv(t, nil)
	sp.mu.Lock()
	userA := sp.addEntryLocked("user", mainThread, "question A", "", "")
	userB := sp.addEntryLocked("user", mainThread, "question B", "", "")
	userA.Topic, userB.Topic = "发布计划", "值班排查"
	a := sp.ingestLocked("chat", mainThread, "you", userA.Text, "", routerName, userA.ID)
	b := sp.ingestLocked("chat", mainThread, "you", userB.Text, "", routerName, userB.ID)
	seedRouterLatencyTurnLocked(sp, a, b)
	sp.mu.Unlock()

	// A saved notice may still match B by topic when classifying the whole turn.
	if notice, _ := sp.ReplyWithTopic(mainThread, "channel alert", "", nil, false, nil, SourceMeta{Label: "系统 · 通道哨兵"}, true, userB.Topic); notice == nil {
		t.Fatal("sentinel notice was not accepted")
	}
	assertRouterLatencyPending(t, sp, b, true)
	if reply, _ := sp.ReplyWithTopic(mainThread, "answer A", "", nil, false, nil, SourceMeta{}, false, userA.Topic); reply == nil {
		t.Fatal("answer was not accepted")
	}
	assertRouterLatencyPending(t, sp, a, false)
	assertRouterLatencyPending(t, sp, b, true)
}

func seedRouterLatencyTurnLocked(sp *Super, triggers ...*Trigger) {
	sp.routerAskedAt = time.Now()
	sp.routerAskedChat = true
	sp.routerTurnTriggers = triggerIDSlice(triggers)
	sp.routerTurnDeliverAfter = make(map[string]int64, len(triggers))
	for _, trg := range triggers {
		removeTriggerTarget(trg, routerName)
		sp.routerTurnDeliverAfter[trg.ID] = idNum(chatTriggerEntryID(trg))
	}
	sp.recordRouterDispatchLocked(triggers, sp.routerAskedAt, true)
}

func assertRouterLatencyPending(t *testing.T, sp *Super, trigger *Trigger, want bool) {
	t.Helper()
	sp.mu.Lock()
	defer sp.mu.Unlock()
	_, pending := sp.routerLatency[trigger.ID]
	if pending != want {
		t.Errorf("trigger %s: latency pending=%t, want %t", trigger.ID, pending, want)
	}
}

func TestRouterLatencyFailedPromptAndRetry(t *testing.T) {
	_, sp, mock, _ := newRouterAckTestEnv(t, "agy", "idle", "", false)
	low := sp.Ingest("timer", mainThread, "timer", "low priority", "", routerName, "")
	human := sp.Ingest("chat", mainThread, "you", "question", "", routerName, "")
	batch := []*Trigger{low, human}
	mock.promptErr = &HerdrError{Code: "agent_not_ready", Message: "try again"}
	sp.deliver(t.Context(), routerName, batch)
	if mock.promptCount() != 1 || len(sp.routerDeferredLow) != 0 || len(sp.routerLatency) != 0 || human.Status != "queued" {
		t.Fatal("failed prompt changed dispatch state")
	}
	mock.mu.Lock()
	mock.promptErr = nil
	mock.mu.Unlock()
	sp.routerDeferredLow = map[string]time.Time{"expired": sp.now().Add(-routerLowPrioDeferMaxAge)}
	sp.deliver(t.Context(), routerName, batch)
	if human.Status != "delivered" || low.Status != "queued" || len(sp.routerDeferredLow) != 1 || !sp.routerDeferredLow[low.ID].Equal(low.At) {
		t.Fatal("retry did not defer exactly once")
	}
	assertRouterLatencyPending(t, sp, human, true)
	sp.deliver(t.Context(), routerName, batch)
	if low.Status != "delivered" || len(sp.routerDeferredLow) != 0 {
		t.Fatal("deferred work did not drain")
	}
}

func TestRouterLatencyExpiryAndClockSkew(t *testing.T) {
	_, sp, _ := newWorkerErrTestEnv(t, nil)
	human := sp.Ingest("chat", mainThread, "you", "question", "", routerName, "")
	sp.mu.Lock()
	defer sp.mu.Unlock()
	now := sp.now()
	sp.recordRouterDispatchLocked([]*Trigger{nil, {Source: "chat", ID: "t0"}, {Source: "chat", ID: "future", At: now.Add(time.Second)}}, now, false)
	if len(sp.routerLatency) != 0 {
		t.Fatal("invalid dispatch recorded")
	}
	seedRouterLatencyTurnLocked(sp, human)
	initial := sp.routerLatency[human.ID]
	sp.recordRouterDispatchLocked([]*Trigger{human}, now.Add(time.Second), false)
	if sp.routerLatency[human.ID] != initial {
		t.Fatal("duplicate dispatch replaced sample")
	}
	reply := sp.addEntryLocked("collie", mainThread, "reply", "", "")
	sp.accountRouterReplyLocked(reply, &Trigger{Source: "timer"})
	future := initial
	future.Delivered = reply.At.Add(time.Second)
	sp.routerLatency[human.ID] = future
	sp.accountRouterReplyLocked(reply, nil)
	if len(sp.routerLatency) != 1 {
		t.Fatal("non-chat or negative latency settled a sample")
	}
	sp.routerTurnTriggers = append(sp.routerTurnTriggers, make([]string, 39)...)
	sp.routerTurnDeliverAfter = nil
	sp.recordRouterDeliveryLocked(nil, &routerDeliveryAttempt{At: now, Triggers: []string{"next"}}, sp.messageHistoryLocked())
	if len(sp.routerLatency) != 0 || len(sp.routerTurnTriggers) != 40 {
		t.Fatal("trim retained obsolete sample")
	}
	sp.routerLatency = map[string]routerLatency{human.ID: initial}
	sp.recordRouterDeliveryLocked(nil, &routerDeliveryAttempt{At: now, NewTurn: true}, sp.messageHistoryLocked())
	if len(sp.routerLatency) != 0 {
		t.Fatal("new turn retained obsolete sample")
	}
}

func TestRouterLatencyWriteRecovery(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	path := filepath.Join(cache, "router-latency.jsonl")
	sample := routerLatency{Trigger: "t1", Stage: "delivered"}
	if err := os.WriteFile(cache, nil, 0600); err != nil {
		t.Fatal(err)
	}
	appendRouterLatency(dir, sample)
	if err := os.Remove(cache); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	appendRouterLatency(dir, sample)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	appendRouterLatency(dir, routerLatency{Enqueued: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)})
	appendRouterLatency(dir, sample)
	b, err := os.ReadFile(path)
	if err != nil || !json.Valid(b) || !strings.Contains(string(b), `"trigger_id":"t1"`) {
		t.Fatalf("retry: %q %v", b, err)
	}
}

func TestRouterLatencyEligibleBatch(t *testing.T) {
	now := time.Now()
	human := &Trigger{ID: "h", Source: "chat", At: now}
	aged := &Trigger{ID: "old", Source: "timer", At: now.Add(-routerLowPrioDeferMaxAge)}
	fresh := &Trigger{ID: "reused", Source: "timer", At: now}
	batch, held := routerBatchForDelivery([]*Trigger{nil, fresh, human, aged, {Source: "timer", At: now}, {ID: "zero", Source: "timer"}}, now, 0, map[string]time.Time{"reused": now.Add(-time.Second)})
	if len(batch) != 4 || batch[0] != human || batch[1] != aged || len(held) != 1 || held[0] != fresh {
		t.Fatalf("batch=%v held=%v", batch, held)
	}
}

func TestRouterLatencyRunDrainsOnShutdown(t *testing.T) {
	latestRel.once.Do(func() {}) // no release lookup in the local loop
	t.Setenv("COLLIE_PLUGIN_UPDATE_CHECK", "off")
	oldInterval := autoUpdateCheckInterval
	autoUpdateCheckInterval = 100 * time.Millisecond
	defer func() { autoUpdateCheckInterval = oldInterval }()
	sp, _, _ := openRouterTurnTestSuper(t, t.TempDir())
	sp.st.Settings.AutoUpdate = new(bool)
	sp.st.Settings.PluginSafeAutoUpdate = new(bool)
	sp.st.Settings.AskPermissions = true
	sp.routerDebounceDisabled = true
	human := sp.Ingest("chat", mainThread, "you", "private prompt", "", routerName, "")
	ctx, cancel := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	wg.Go(func() { sp.Run(ctx) })
	defer func() { cancel(); wg.Wait() }()
	waitUntil(t, 5*time.Second, "router dispatch", func() bool {
		sp.mu.Lock()
		defer sp.mu.Unlock()
		return sp.routerLatency[human.ID].Trigger == human.ID
	})
	sp.wakeRouterLoop()
	sp.wakeAutoUpdate()
	notifyLatestTag("test")
	sp.Reply(mainThread, "private response", human.ID, nil)
	// A prompt commit can also flush state. Allow a full periodic save interval.
	start := time.Now()
	sp.mu.Lock()
	marker := sp.addSilentEntryLocked("event", mainThread, "periodic save", "", "info")
	sp.mu.Unlock()
	waitUntil(t, 6*time.Second, "periodic save", func() bool {
		var id string
		return time.Since(start) >= 2100*time.Millisecond && sp.db.QueryRow("SELECT id FROM entries WHERE id=?", marker.ID).Scan(&id) == nil
	})
	cancel()
	wg.Wait()
	rows := readRouterLatency(t, filepath.Join(sp.dir, "cache", "router-latency.jsonl"))
	if len(rows) != 2 || rows[0].Stage != "delivered" || rows[1].Stage != "first_reply" || sp.routerLatencyLog != nil {
		t.Fatalf("shutdown failed to drain the log: %+v", rows)
	}
}

func TestRouterLatencyDispatchPreflightAndRecovery(t *testing.T) {
	_, sp, mock, _ := newRouterAckTestEnv(t, "claude", "idle", "❯ ", true)
	human := sp.Ingest("chat", mainThread, "you", "question", "", routerName, "e10")
	send := func() { sp.deliver(t.Context(), routerName, []*Trigger{nil, human, human}) }
	sp.deliver(t.Context(), routerName, nil)
	sp.hubUpdating = true
	send()
	sp.hubUpdating = false
	sp.chatDeleteHold = map[string]time.Time{"e10": sp.now().Add(time.Minute)}
	send()
	delete(sp.chatDeleteHold, "e10")
	sp.routerDelivering = map[string]bool{human.ID: true}
	send()
	delete(sp.routerDelivering, human.ID)
	sp.flushSaveFn = func(*sql.DB, *State, []string, *flushCache) (map[string]string, error) {
		return nil, errors.New("unavailable")
	}
	send()
	if mock.promptCount() != 0 || len(sp.routerDelivering) != 0 || sp.routerInterruptedDelivery != nil || len(sp.routerLatency) != 0 {
		t.Fatal("rejected prompt left a reservation or timing sample")
	}
	sp.flushSaveFn = nil
	sp.routerFresh, sp.routerWorkingPane, sp.routerStaleWorking = true, "r1:p1", true
	mock.promptErr = &HerdrError{Code: "agent_blocked", Message: "agent is working"}
	send()
	if mock.enterCount() != 1 || human.Status != "delivered" || sp.routerFresh {
		t.Fatal("direct dispatch did not recover a stale busy pane")
	}
	assertRouterLatencyPending(t, sp, human, true)
}

func TestRouterLatencyReplyOrigins(t *testing.T) {
	sp, _, _ := newPendingTestEnv(t)
	sp.st.Settings.NotifyLark = true // inspect the in-memory outbox only
	sp.st.Settings.NotifyLevel = "all"
	human := sp.Ingest("chat", mainThread, "you", "question", "", routerName, "")
	seedRouterLatencyTurnLocked(sp, human)
	if _, warn := sp.ReplyWithTopicWorker(mainThread, "unrelated", "", "missing", nil, false, nil, SourceMeta{}, false, ""); warn == "" {
		t.Fatal("missing worker did not warn")
	}
	assertRouterLatencyPending(t, sp, human, true)
	if reply, _ := sp.Reply("peer:demo", "update", "", nil); reply.Ref != "peer:demo" {
		t.Fatal("missing peer fallback")
	}
	assertRouterLatencyPending(t, sp, human, true)
	peer := sp.Ingest("peer:demo", "peer:demo", "demo", "update", "", routerName, "")
	peer.Meta = map[string]string{triggerMetaKind: "fyi"}
	peer.Status = "delivered"
	if reply, _ := sp.Reply("peer:demo", "noted", peer.ID, nil); reply.Ref != peer.Thread || !reply.suppressFeishuMention {
		t.Fatalf("peer provenance lost: %+v", reply)
	}
	assertRouterLatencyPending(t, sp, human, true)
	user := sp.addEntryLocked("user", mainThread, "next question", "", "")
	user.Channel = feishuKind
	next := sp.Ingest("chat", mainThread, feishuKind, user.Text, "", routerName, user.ID)
	seedRouterLatencyTurnLocked(sp, next)
	sp.st.Workers["helper"] = &Worker{Name: "helper", Label: "Helper", OriginEntry: user.ID, Thread: mainThread}
	reply, warn := sp.ReplyWithTopicWorker(mainThread, "choose", "", "helper", []string{"first", "second"}, true, nil, SourceMeta{}, false, "queue")
	if warn != "" || reply.Re == nil || reply.Re.Entry != user.ID || reply.Check || reply.Topic != "queue" || sp.findEntryLocked(user.ID).Topic != "queue" {
		t.Fatalf("worker attribution lost: %+v, %q", reply.Re, warn)
	}
	assertRouterLatencyPending(t, sp, next, false)
	sp.integrations = newIntegrationManager(sp, sp.db, nil)
	again, _ := sp.ReplyWithTopic(mainThread, "choose", user.ID, []string{"first", "second"}, false, nil, SourceMeta{}, false, "queue")
	if again == nil || reply.Pick == nil || reply.Pick.State != PickStateSuperseded {
		t.Fatal("duplicate card did not supersede its predecessor")
	}
	assertRouterLatencyPending(t, sp, next, false)
	report := sp.Ingest("worker", mainThread, "helper", "done", "", routerName, "helper")
	deliverRouterTurnForTest(sp, report.ID)
	for _, ref := range []string{"", report.ID} {
		if e, _ := sp.Reply(mainThread, "report", ref, nil); e.Re == nil {
			t.Fatal("worker report lost its origin")
		}
	}
	notice := sp.Ingest("webhook:"+feishuKind, mainThread, "demo", "update", "", routerName, "")
	deliverRouterTurnForTest(sp, notice.ID)
	if reply, _ := sp.Reply(mainThread, "external response", notice.ID, nil); reply == nil {
		t.Fatal("external reply rejected")
	}
	timer := sp.Ingest("timer", mainThread, "m1", "check", "", routerName, "m1")
	timer.Topic = "check"
	deliverRouterTurnForTest(sp, timer.ID)
	for _, ref := range []string{"", timer.ID} {
		if e, _ := sp.Reply(mainThread, "status", ref, nil); e.Topic != timer.Topic {
			t.Fatal("timer attribution lost")
		}
	}
}
