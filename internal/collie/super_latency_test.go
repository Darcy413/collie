package collie

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRouterLatencyJSONLForNativeMidTurn(t *testing.T) {
	_, sp, mock := newWorkerErrTestEnv(t, []workerErrMockPane{
		{name: routerName, paneID: "w0:p0", wsID: "w0", kind: "agy", status: "working", cwd: t.TempDir(), screen: "❯ "},
	})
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
	path := filepath.Join(sp.dir, "cache", "router-latency.jsonl")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		b, _ := os.ReadFile(path)
		if strings.Count(string(b), "\n") >= 2 {
			rows := make(map[string]routerLatency)
			scanner := bufio.NewScanner(strings.NewReader(string(b)))
			for scanner.Scan() {
				var sample routerLatency
				if err := json.Unmarshal(scanner.Bytes(), &sample); err != nil {
					t.Fatal(err)
				}
				if _, exists := rows[sample.Stage]; exists || sample.Trigger != human.ID || sample.QueueMS != 1750 || !sample.MidTurn || !sample.Delivered.Equal(delivered) {
					t.Fatalf("unexpected latency sample: %+v", sample)
				}
				rows[sample.Stage] = sample
			}
			first := rows["first_reply"]
			if rows["delivered"].Trigger == "" || first.ProcessMS == nil || first.TotalMS == nil || *first.ProcessMS != reply.At.Sub(delivered).Milliseconds() || *first.TotalMS != reply.At.Sub(human.At).Milliseconds() || strings.Contains(string(b), "private") {
				t.Fatalf("unexpected JSONL metrics: %s", b)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for delivered and first_reply JSONL records")
}

func TestRouterLatencySystemReplyDoesNotSettle(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		name := "unquoted"
		if explicit {
			name = "explicit"
		}
		t.Run(name, func(t *testing.T) {
			_, sp, _ := newWorkerErrTestEnv(t, nil)
			sp.dir = "" // State-only assertions; the native mid-turn test checks JSONL.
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
	sp.dir = ""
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
	sp.dir = ""
	sp.mu.Lock()
	user := sp.addEntryLocked("user", mainThread, "human question", "", "")
	a := sp.ingestLocked("chat", mainThread, "you", user.Text, "", routerName, user.ID)
	attachment := sp.ingestLocked("chat", mainThread, "you", "附件：\n/tmp/diagram.png", "", routerName, user.ID)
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
	sp.dir = ""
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
	sp.dir = ""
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
	sample := []routerLatency{{Trigger: "t1", Stage: "delivered"}}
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
	appendRouterLatency(dir, []routerLatency{{Enqueued: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}})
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
