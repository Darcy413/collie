package collie

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

func TestQueueRoutingDiscardsTerminalWorkerTargets(t *testing.T) {
	sp, _, call := newPendingTestEnv(t)
	now := sp.now()
	sp.st.Workers["stopped"] = &Worker{Name: "stopped", Status: workerStatusGone, Ended: true, Stopped: true}
	sp.st.Workers["failed"] = &Worker{Name: "failed", Status: workerStatusFailed, Ended: true}
	sp.st.Workers["ended-error"] = &Worker{Name: "ended-error", Status: workerStatusError, Ended: true}
	sp.st.Workers["retryable-error"] = &Worker{Name: "retryable-error", Status: workerStatusError}
	sp.st.Workers["starting"] = &Worker{Name: "starting", Status: workerStatusStarting}
	sp.st.Threads["events"] = &Thread{ID: "events", Subscribers: []string{"stopped", "failed", "starting"}}

	for _, source := range []string{"router", "system", "chat", "worker", "webhook:example", "peer:example"} {
		sp.Ingest(source, mainThread, "", "follow-up", "", "stopped", "")
	}
	timers := []*Timer{
		addDueTimerForTest(sp, "m1", "every 1h", "stopped", "check", now),
		addDueTimerForTest(sp, "m2", "every 1h", "failed", "check", now),
	}
	sp.mu.Lock()
	sp.fireDueTimersLocked(now)
	terminal := slices.Clone(sp.st.Triggers)
	fanout := sp.ingestLocked("webhook:example", "events", "service", "update", "", "", "")
	fanout.Targets = []string{"stopped", routerName, "ended-error", "starting"}
	subscribed := sp.ingestLocked("webhook:example", "events", "service", "new update", "", "", "")
	retryable := sp.ingestLocked("router", mainThread, routerName, "retry", "", "retryable-error", "")
	chat := sp.ingestLocked("chat", "events", "human", "message", "", "", "")
	worker := sp.ingestLocked("worker", "events", "starting", "report", "", "", "")
	plan := tickPlan{}
	sp.routeQueuedTriggersLocked(&plan)
	sp.mu.Unlock()

	for _, tr := range terminal {
		if tr.Status != "ignored" || len(tr.Targets) != 0 {
			t.Errorf("%s trigger %s = %s %v, want ignored", tr.Source, tr.ID, tr.Status, tr.Targets)
		}
	}
	for i, want := range []string{timerRunStatusSkipped, timerRunStatusFailed} {
		if run := timers[i].Runs[0]; run.Status != want || run.EndedAt == nil {
			t.Errorf("run = %+v, want %s with an end time", run, want)
		}
	}
	if !slices.Equal(fanout.Targets, []string{routerName, "starting"}) ||
		!slices.Equal(plan.deliveries["starting"], []*Trigger{fanout, subscribed}) ||
		!slices.Equal(plan.deliveries[routerName], []*Trigger{fanout, chat, worker}) ||
		!slices.Equal(plan.deliveries["retryable-error"], []*Trigger{retryable}) {
		t.Fatalf("routing = %+v, fanout targets = %v", plan.deliveries, fanout.Targets)
	}
	if resp := call(http.MethodPost, "/api/super/send", map[string]string{"to": "stopped", "text": "follow-up"}); resp.Code != http.StatusNotFound {
		t.Fatalf("send to stopped worker = %d, want 404", resp.Code)
	}
}

func TestQueueRoutingPreservesUncommittedStop(t *testing.T) {
	sp, db, _ := newPendingTestEnv(t)
	now := sp.now()
	w := &Worker{Name: "worker", Status: workerStatusIdle}
	sp.st.Workers[w.Name] = w
	tr := sp.Ingest("router", mainThread, routerName, "follow-up", "", w.Name, "")

	sp.mu.Lock()
	stop := sp.beginWorkerStopLocked(w, now)
	plan := tickPlan{}
	sp.routeQueuedTriggersLocked(&plan)
	sp.mu.Unlock()
	if stop == nil || len(plan.deliveries) != 0 || tr.Status != "queued" {
		t.Fatalf("pending stop routed or discarded its trigger: %+v %+v", plan.deliveries, tr)
	}
	if err := sp.flushErr(); err != nil {
		t.Fatal(err)
	}
	saved, err := loadState(db, sp.dir)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Workers[w.Name].Stopped || saved.trigger(tr.ID).Status != "queued" {
		t.Fatal("an interrupted stop must restore the worker and its queued trigger")
	}

	sp.mu.Lock()
	rolledBack := sp.rollbackWorkerStopLocked(w, stop, "", "", nil, now)
	sp.finishWorkerStopAttemptLocked(stop, http.StatusBadGateway, nil)
	sp.routeQueuedTriggersLocked(&plan)
	sp.mu.Unlock()
	if !rolledBack || !slices.Equal(plan.deliveries[w.Name], []*Trigger{tr}) {
		t.Fatalf("trigger did not survive stop rollback: %+v", plan.deliveries)
	}
}

func TestQueueRoutingDiscardsStoppedTargetsBeforeNameReuse(t *testing.T) {
	sp, _, _ := newPendingTestEnv(t)
	name := "worker"
	sp.st.Workers[name] = &Worker{Name: name, Status: workerStatusGone, Ended: true, Stopped: true}
	old := sp.Ingest("router", mainThread, routerName, "old follow-up", "", name, "")
	quarantined := sp.Ingest("router", mainThread, routerName, "historical follow-up", "", name, "")

	sp.mu.Lock()
	sp.workerRecoveryBlocked = true
	sp.quarantinedTriggers = map[string]bool{quarantined.ID: true}
	sp.installWorkerGenerationLocked(&Worker{Name: name, Status: workerStatusStarting})
	fresh := sp.ingestLocked("router", mainThread, routerName, "new follow-up", "", name, "")
	plan := tickPlan{}
	sp.routeQueuedTriggersLocked(&plan)
	sp.mu.Unlock()
	if old.Status != "ignored" || quarantined.Status != "queued" ||
		!slices.Equal(plan.deliveries[name], []*Trigger{fresh}) {
		t.Fatalf("old trigger = %+v, quarantined = %+v, replacement delivery plan = %+v", old, quarantined, plan.deliveries)
	}
}

func TestQueueRoutingWaitsForWorkerReconciliation(t *testing.T) {
	const name = "worker"
	for _, tc := range []struct {
		name      string
		worker    *Worker
		livePane  string
		unnamed   bool
		wantTo    string
		delivered bool
	}{
		{name: "starting", worker: &Worker{Status: workerStatusStarting}, wantTo: name},
		{name: "hibernation in progress", worker: &Worker{Status: workerStatusIdle, Hibernating: true}, wantTo: name},
		{name: "worker machine offline", worker: &Worker{Status: workerStatusGone, Ended: true, Machine: "remote", PaneID: "w1:p1@remote"}, wantTo: name},
		{name: "gone with restored pane", worker: &Worker{Status: workerStatusGone, Ended: true, PaneID: "w1:p1"}, livePane: "w1:p1", delivered: true},
		{name: "gone with restored unnamed pane", worker: &Worker{Status: workerStatusGone, Ended: true, PaneID: "w1:p1"}, livePane: "w1:p1", unnamed: true, delivered: true},
		{name: "gone with unrelated pane", worker: &Worker{Status: workerStatusGone, Ended: true, PaneID: "w1:p1"}, livePane: "w2:p1", wantTo: routerName},
		{name: "gone and still missing", worker: &Worker{Status: workerStatusGone, Ended: true, PaneID: "w1:p1"}, wantTo: routerName},
		{name: "hibernation complete", worker: &Worker{Status: workerStatusDone, Ended: true, Session: "session"}, livePane: "w2:p1"},
		{name: "untracked live agent", livePane: "w1:p1", delivered: true},
		{name: "unknown target", wantTo: routerName},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := &stabilityMockHerdr{screens: map[string]string{tc.livePane: "❯ "}}
			if tc.livePane != "" {
				liveName := name
				if tc.unnamed {
					liveName = ""
				}
				mock.agents = []map[string]any{{
					"name": liveName, "pane_id": tc.livePane, "workspace_id": tc.livePane[:2],
					"agent": "claude", "agent_status": "idle", "interactive_ready": true,
				}}
			}
			_, sp := newStabilitySuperEnv(t, mock)
			sp.st.Settings.AskPermissions = true
			// Pin time so the startup watchdog does not interfere with a launch in progress.
			now := time.Now()
			sp.nowFn = func() time.Time { return now }
			if w := tc.worker; w != nil {
				w.Name, w.Kind, w.CreatedAt = name, "codex", now
				sp.st.Workers[name] = w
			}
			tr := sp.Ingest("router", mainThread, routerName, "follow-up", "", name, "")
			if tc.worker != nil && tc.worker.Hibernating {
				sp.mu.Lock()
				plan := tickPlan{}
				sp.routeQueuedTriggersLocked(&plan)
				sp.mu.Unlock()
				if len(plan.deliveries) != 0 {
					t.Fatalf("planned deliveries during hibernation: %+v", plan.deliveries)
				}
				// A tick may already have selected a delivery before the close began.
				ref := sp.testWorkerObservation(tc.worker).workerRef
				sp.rerouteToRouter(name, []*Trigger{tr}, ref)
				if !slices.Equal(tr.Targets, []string{name}) {
					t.Fatalf("hibernation in progress rerouted %+v", tr)
				}
				return
			}

			sp.tickWorkers(t.Context(), false)
			if tc.delivered {
				if tr.Status != "delivered" || len(mock.prompts[tc.livePane]) != 1 {
					t.Fatalf("trigger = %+v, prompts = %v", tr, mock.prompts)
				}
			} else if tc.wantTo == "" {
				if tr.Status != "ignored" || len(tr.Targets) != 0 || len(mock.prompts) != 0 {
					t.Fatalf("trigger = %+v, prompts = %v, want ignored", tr, mock.prompts)
				}
			} else if tr.Status != "queued" || !slices.Equal(tr.Targets, []string{tc.wantTo}) || len(mock.prompts) != 0 {
				t.Fatalf("trigger = %+v, prompts = %v, want queued for %q", tr, mock.prompts, tc.wantTo)
			}
		})
	}
}

func TestQueueRoutingWaitsForRunningWorkerMissThreshold(t *testing.T) {
	mock := &stabilityMockHerdr{}
	_, sp := newStabilitySuperEnv(t, mock)
	now := time.Now()
	sp.nowFn = func() time.Time { return now }
	w := &Worker{Name: "worker", Status: workerStatusIdle, PaneID: "w1:p1", CreatedAt: now.Add(-time.Hour)}
	sp.st.Workers[w.Name] = w
	tr := sp.Ingest("router", mainThread, routerName, "follow-up", "", w.Name, "")
	for i := 1; i < workerMissThreshold; i++ {
		sp.tickWorkers(t.Context(), false)
		if w.Ended || !slices.Equal(tr.Targets, []string{w.Name}) {
			t.Fatalf("missing observation %d: worker = %+v, targets = %v", i, w, tr.Targets)
		}
	}
	sp.tickWorkers(t.Context(), false)
	if !w.Ended || !slices.Equal(tr.Targets, []string{routerName}) {
		t.Fatalf("after %d misses: worker = %+v, targets = %v", workerMissThreshold, w, tr.Targets)
	}
}
