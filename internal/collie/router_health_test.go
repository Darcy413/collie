package collie

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestComputeRouterHealthTiersAndRestartGuard(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 12, 16, 14, 0, 0, 0, time.UTC)
	hubStart := base.Add(-1 * time.Hour)

	// 1. Idle / asleep / dreaming / handover / staleWorking -> empty Health.
	idle := computeRouterHealth("idle", true, false, false, false, false, false, false, time.Time{}, time.Time{}, time.Time{}, hubStart, 0, 12, base)
	if idle.Health != "" || idle.TurnStartedAt != nil || idle.LastProgressAt != nil || idle.StallMinutes != 12 {
		t.Fatalf("idle health unexpected: %+v", idle)
	}
	stale := computeRouterHealth("working", true, false, false, false, true, false, false, base.Add(-5*time.Minute), base.Add(-5*time.Minute), base.Add(-5*time.Minute), hubStart, 4, 12, base)
	if stale.Health != "" {
		t.Fatalf("staleWorking must not report active health, got %+v", stale)
	}

	// 2. Normal active turn (< 2m, recent screen change).
	act := computeRouterHealth("working", true, false, false, false, false, false, false, base.Add(-30*time.Second), base.Add(-30*time.Second), base.Add(-5*time.Second), hubStart, 3, 12, base)
	if act.Health != routerHealthActive || act.TurnStartedAt == nil || act.LastProgressAt == nil {
		t.Fatalf("expected active health, got %+v", act)
	}

	// 3. Long active turn (>= 2m) with fresh screen output -> "slow" (NOT "stuck").
	longActive := computeRouterHealth("working", true, false, false, false, false, false, false, base.Add(-9*time.Minute), base.Add(-9*time.Minute), base.Add(-10*time.Second), hubStart, 10, 12, base)
	if longActive.Health != routerHealthSlow {
		t.Fatalf("long turn with fresh screen output should be slow (not stuck), got %+v", longActive)
	}

	// 4. Retrying -> "slow".
	retry := computeRouterHealth("working", true, false, false, true, false, false, false, base.Add(-10*time.Second), base.Add(-10*time.Second), base.Add(-10*time.Second), hubStart, 1, 12, base)
	if retry.Health != routerHealthSlow {
		t.Fatalf("retrying turn should be slow, got %+v", retry)
	}

	// 5. Screen silent >= 30% of StallMinutes (12m * 30% = 3m36s) with >= 2 samples -> "slow".
	slowSilent := computeRouterHealth("working", true, false, false, false, false, false, false, base.Add(-4*time.Minute), base.Add(-4*time.Minute), base.Add(-4*time.Minute), hubStart, 2, 12, base)
	if slowSilent.Health != routerHealthSlow {
		t.Fatalf("expected slow at 30%% silence, got %+v", slowSilent)
	}

	// 6. Screen silent >= 60% of StallMinutes (12m * 60% = 7m12s) with >= 2 samples -> "stuck".
	stuckSilent := computeRouterHealth("working", true, false, false, false, false, false, false, base.Add(-8*time.Minute), base.Add(-8*time.Minute), base.Add(-8*time.Minute), hubStart, 3, 12, base)
	if stuckSilent.Health != routerHealthStuck {
		t.Fatalf("expected stuck at 60%% silence, got %+v", stuckSilent)
	}

	// 7. Already nudged + silent >= 30% with >= 2 samples -> "stuck".
	nudgedStuck := computeRouterHealth("working", true, false, false, false, false, true, false, base.Add(-4*time.Minute), base.Add(-4*time.Minute), base.Add(-4*time.Minute), hubStart, 2, 12, base)
	if nudgedStuck.Health != routerHealthStuck || !nudgedStuck.Nudged {
		t.Fatalf("expected stuck after nudge + 30%% silence, got %+v", nudgedStuck)
	}

	// 8. Hub restart anti-false-positive: turn started 8m ago, Hub restarted 10s ago, 0 or 1 sample -> NOT stuck!
	recentHubStart := base.Add(-10 * time.Second)
	postRestart0 := computeRouterHealth("working", true, false, false, false, false, false, false, base.Add(-8*time.Minute), base.Add(-8*time.Minute), time.Time{}, recentHubStart, 0, 12, base)
	if postRestart0.Health == routerHealthStuck {
		t.Fatalf("post-restart turn with 0 samples must not falsely report stuck: %+v", postRestart0)
	}
	if postRestart0.LastProgressAt == nil || !postRestart0.LastProgressAt.Equal(recentHubStart) {
		t.Fatalf("post-restart LastProgressAt should clamp to hubStartAt=%v, got %v", recentHubStart, postRestart0.LastProgressAt)
	}
	postRestart1 := computeRouterHealth("working", true, false, false, false, false, false, false, base.Add(-8*time.Minute), base.Add(-8*time.Minute), base.Add(-8*time.Minute), recentHubStart, 2, 12, base)
	if postRestart1.Health == routerHealthStuck {
		t.Fatalf("post-restart silence must be bounded by hubStartAt (10s), got %+v", postRestart1)
	}

	// 9. StallMinutes == 0 (watchdog disabled): never escalates to stuck on silence alone.
	disabled := computeRouterHealth("working", true, false, false, false, false, false, false, base.Add(-20*time.Minute), base.Add(-20*time.Minute), base.Add(-20*time.Minute), hubStart, 5, 0, base)
	if disabled.Health != routerHealthSlow {
		t.Fatalf("with StallMinutes=0, expected slow (never stuck), got %+v", disabled)
	}
}

func TestTopicRouterBusyMultiTopicAndNonChatAttribution(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 16, 14, 30, 0, 0, time.UTC)
	askedAt := now.Add(-45 * time.Second)

	makeState := func(includeReplyA bool, triggers []*Trigger, turnIDs []string) (*State, []SuperTopicView, routerMessageView) {
		entries := []*Entry{
			{ID: "e1", Role: "user", Thread: mainThread, Topic: "Order Pagination", Text: "check order pagination", At: now.Add(-5 * time.Minute)},
			{ID: "e2", Role: "collie", Thread: mainThread, Topic: "Order Pagination", Text: "spawned worker", Re: &Quote{Entry: "e1"}, At: now.Add(-4 * time.Minute)},
			{ID: "e3", Role: "user", Thread: mainThread, Topic: "Release Notes", Text: "update release notes", At: now.Add(-3 * time.Minute)},
			{ID: "e4", Role: "collie", Thread: mainThread, Topic: "Release Notes", Text: "on it", Re: &Quote{Entry: "e3"}, At: now.Add(-2 * time.Minute)},
			{ID: "e5", Role: "user", Thread: mainThread, Topic: "Order Pagination", Text: "any update on pagination?", Re: &Quote{Entry: "e2"}, At: askedAt.Add(-2 * time.Second)},
			{ID: "e6", Role: "user", Thread: mainThread, Topic: "Release Notes", Text: "add migration note too", Re: &Quote{Entry: "e4"}, At: askedAt.Add(-1 * time.Second)},
		}
		if includeReplyA {
			entries = append(entries, &Entry{
				ID: "e7", Role: "collie", Thread: mainThread, Topic: "Order Pagination",
				Text: "Pagination fix is verified.", Re: &Quote{Entry: "e5"}, At: now.Add(-10 * time.Second),
			})
		}
		st := &State{
			Entries:  entries,
			Triggers: triggers,
			Workers: map[string]*Worker{
				"fix-pagination": {
					Name: "fix-pagination", Topic: "Order Pagination", OriginEntry: "e1",
					Status: workerStatusWorking, CreatedAt: now.Add(-4 * time.Minute),
				},
			},
		}
		h := indexHistory(st, nil)
		groups := buildTopicGroups(st.Entries, st.Workers)
		m := routerMessageView{
			askedAt:      askedAt,
			askedChat:    true,
			turnTriggers: turnIDs,
			deliverAfter: map[string]int64{},
		}
		for _, id := range turnIDs {
			m.deliverAfter[id] = 6
		}
		_ = h
		return st, groups, m
	}

	routerWorking := routerView{Alive: true, Status: "working", TurnKind: "chat", Health: routerHealthActive}

	// Subtest 1: Multi-topic same turn -> both topics busy, then Topic A replies and clears while Topic B stays busy.
	trigs := []*Trigger{
		{ID: "t1", Source: "chat", Thread: mainThread, Entry: "e5", Ref: "e5", Status: "delivered", At: askedAt},
		{ID: "t2", Source: "chat", Thread: mainThread, Entry: "e6", Ref: "e6", Status: "delivered", At: askedAt},
	}
	st1, groups1, m1 := makeState(false, trigs, []string{"t1", "t2"})
	hist1 := indexHistory(st1, nil).reader(st1.Workers)
	ms1, _ := m1.msgStates(st1, hist1, routerWorking, false, now)
	busy1 := m1.topicRouterBusy(st1, hist1, routerWorking, ms1, false)
	topics1, _ := projectTopicsWithBusy(groups1, now, st1, nil, busy1, nil, nil)
	byTopic := func(list []SuperTopicView, name string) *SuperTopicView {
		for i := range list {
			if list[i].Topic == name {
				return &list[i]
			}
		}
		return nil
	}
	tpA := byTopic(topics1, "Order Pagination")
	tpB := byTopic(topics1, "Release Notes")
	if tpA == nil || !tpA.RouterBusy || tpA.RouterBusySource != "chat" || tpA.RouterBusySince == nil {
		t.Fatalf("expected Order Pagination busy (chat), got %+v", tpA)
	}
	if tpB == nil || !tpB.RouterBusy || tpB.RouterBusySource != "chat" {
		t.Fatalf("expected Release Notes busy (chat), got %+v", tpB)
	}

	// After Topic A is answered mid-turn, only Topic B remains busy.
	st2, groups2, m2 := makeState(true, trigs, []string{"t1", "t2"})
	hist2 := indexHistory(st2, nil).reader(st2.Workers)
	ms2, _ := m2.msgStates(st2, hist2, routerWorking, false, now)
	busy2 := m2.topicRouterBusy(st2, hist2, routerWorking, ms2, false)
	topics2, _ := projectTopicsWithBusy(groups2, now, st2, nil, busy2, nil, nil)
	if a := byTopic(topics2, "Order Pagination"); a == nil || a.RouterBusy {
		t.Fatalf("expected Order Pagination cleared after mid-turn reply, got %+v", a)
	}
	if b := byTopic(topics2, "Release Notes"); b == nil || !b.RouterBusy || b.RouterBusySource != "chat" {
		t.Fatalf("expected Release Notes still busy, got %+v", b)
	}

	// Subtest 2: Non-chat worker & topic-timer triggers attribute accurately, while global unattributed timers never attach.
	bgTrigs := []*Trigger{
		{ID: "t_wk", Source: "worker", Thread: mainThread, From: "fix-pagination", Ref: "fix-pagination", Status: "delivered", At: askedAt},
		{ID: "t_tm", Source: "timer", Thread: mainThread, Topic: "Release Notes", Status: "delivered", At: askedAt},
		{ID: "t_global_tm", Source: "timer", Thread: mainThread, Topic: "", Status: "delivered", At: askedAt},
		{ID: "t_sys", Source: "system", Thread: mainThread, From: "collie", Text: "ROUTER.md changed", Status: "delivered", At: askedAt},
	}
	routerBg := routerView{Alive: true, Status: "working", TurnKind: "background", Health: routerHealthActive}
	st3, groups3, m3 := makeState(false, bgTrigs, []string{"t_wk", "t_tm", "t_global_tm", "t_sys"})
	m3.askedChat = false
	hist3 := indexHistory(st3, nil).reader(st3.Workers)
	ms3, _ := m3.msgStates(st3, hist3, routerBg, false, now)
	busy3 := m3.topicRouterBusy(st3, hist3, routerBg, ms3, false)
	topics3, _ := projectTopicsWithBusy(groups3, now, st3, nil, busy3, nil, nil)
	if a := byTopic(topics3, "Order Pagination"); a == nil || !a.RouterBusy || a.RouterBusySource != "worker" || a.RouterBusySince == nil {
		t.Fatalf("expected Order Pagination busy from worker trigger, got %+v", a)
	}
	if b := byTopic(topics3, "Release Notes"); b == nil || !b.RouterBusy || b.RouterBusySource != "timer" || b.RouterBusySince == nil {
		t.Fatalf("expected Release Notes busy from topic timer trigger, got %+v", b)
	}

	// Subtest 3: ONLY global unattributed triggers -> zero topics marked RouterBusy.
	onlyGlobal := []*Trigger{
		{ID: "t_global_tm", Source: "timer", Thread: mainThread, Topic: "", Status: "delivered", At: askedAt},
		{ID: "t_sys", Source: "system", Thread: mainThread, From: "collie", Text: "ROUTER.md changed", Status: "delivered", At: askedAt},
	}
	st4, groups4, m4 := makeState(false, onlyGlobal, []string{"t_global_tm", "t_sys"})
	m4.askedChat = false
	hist4 := indexHistory(st4, nil).reader(st4.Workers)
	ms4, _ := m4.msgStates(st4, hist4, routerBg, false, now)
	busy4 := m4.topicRouterBusy(st4, hist4, routerBg, ms4, false)
	topics4, _ := projectTopicsWithBusy(groups4, now, st4, nil, busy4, nil, nil)
	for _, tp := range topics4 {
		if tp.RouterBusy {
			t.Fatalf("global unattributed triggers must not mark topic %q busy: %+v", tp.Topic, tp)
		}
	}
}

func TestStateBroadcasterRouterHealthZeroChurnAndTierTransition(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 16, 14, 0, 0, 0, time.UTC)
	sp := &Super{
		st:         &State{Settings: Settings{StallMinutes: 12}},
		hubStartAt: now.Add(-1 * time.Hour),
		workerRuntime: workerRuntime{
			lastScreen: map[string]screenMark{
				routerName: {hash: "h1", since: now.Add(-10 * time.Second)},
			},
		},
		routerRuntime: routerRuntime{
			routerAskedAt:       now.Add(-20 * time.Second),
			routerWorkingSince:  now.Add(-20 * time.Second),
			routerScreenSamples: 2,
		},
	}
	live := map[string]liveAgent{
		routerName: {Name: routerName, Pane: "w1:p1", Status: "working", Kind: "claude", Session: "s1"},
	}

	d1 := computeSuperLiveDigestWithHealth(live, sp.routerHealthDigest(live, now))
	if d1.routerHealth != routerHealthActive {
		t.Fatalf("expected active digest, got %+v", d1)
	}

	// Screen moves 10s later (total elapsed 30s): digest MUST remain identical (zero per-second SSE churn).
	sp.lastScreen[routerName] = screenMark{hash: "h2", since: now.Add(5 * time.Second)}
	sp.routerScreenSamples = 3
	d2 := computeSuperLiveDigestWithHealth(live, sp.routerHealthDigest(live, now.Add(10*time.Second)))
	if d2 != d1 {
		t.Fatalf("digest must stay stable within active tier (no SSE churn): d1=%+v d2=%+v", d1, d2)
	}

	// Silence crosses 30% of StallMinutes (4m) -> digest flips to "slow".
	d3 := computeSuperLiveDigestWithHealth(live, sp.routerHealthDigest(live, now.Add(5*time.Minute)))
	if d3.routerHealth != routerHealthSlow || d3 == d2 {
		t.Fatalf("expected transition to slow digest, got %+v", d3)
	}

	// Silence crosses 60% of StallMinutes (8m) -> digest flips to "stuck".
	d4 := computeSuperLiveDigestWithHealth(live, sp.routerHealthDigest(live, now.Add(9*time.Minute)))
	if d4.routerHealth != routerHealthStuck || d4 == d3 {
		t.Fatalf("expected transition to stuck digest, got %+v", d4)
	}
}

func TestSuperViewRouterHealthJSONAndNudgeConflict(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	sp := &Super{
		st: &State{
			Settings: Settings{RouterKind: "claude", StallMinutes: 10},
			Workers:  map[string]*Worker{},
		},
		hubStartAt: now.Add(-1 * time.Hour),
		nowFn:      func() time.Time { return now },
		workerRuntime: workerRuntime{
			lastScreen: map[string]screenMark{
				routerName: {hash: "abc", since: now.Add(-7 * time.Minute)},
			},
		},
		routerRuntime: routerRuntime{
			routerAskedAt:       now.Add(-7 * time.Minute),
			routerWorkingSince:  now.Add(-7 * time.Minute),
			routerScreenSamples: 4,
		},
	}
	srv := &Server{sup: sp}
	live := map[string]liveAgent{
		routerName: {Name: routerName, Pane: "w1:p1", Status: "working", Kind: "claude"},
	}
	sv := srv.superStateFromLive(context.Background(), live, workerLiveSnapshot{at: now}, superStateOpts{}, nil)
	if sv.Router.Health != routerHealthStuck || sv.Router.StallMinutes != 10 || sv.Router.TurnStartedAt == nil || sv.Router.LastProgressAt == nil {
		t.Fatalf("unexpected router health view: %+v", sv.Router)
	}
	raw, err := json.Marshal(sv.Router)
	if err != nil {
		t.Fatalf("marshal routerView: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal routerView: %v", err)
	}
	for _, key := range []string{"turn_started_at", "last_progress_at", "stall_minutes", "health"} {
		if _, ok := m[key]; !ok {
			t.Fatalf("routerView JSON missing expected key %q: %s", key, string(raw))
		}
	}

	// POST /api/super/router/nudge returns 409 when herdr/router is unavailable.
	req := httptest.NewRequest(http.MethodPost, "/api/super/router/nudge", nil)
	rec := httptest.NewRecorder()
	srv.superNudgeRouter(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 when router unavailable, got %d (%s)", rec.Code, rec.Body.String())
	}
}
