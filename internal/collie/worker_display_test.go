package collie

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWorkerDisplayRESTUsesSamePrecedence(t *testing.T) {
	name, kind := "task", "claude"
	s, sp := newWorkerGCTestEnv(t, &gcMockNode{
		panes: []gcMockPane{{name: name, paneID: "ws:p1", wsID: "ws", kind: kind, status: "idle", sess: "session"}},
	}, nil)
	now := time.Now()
	sp.mu.Lock()
	worker := &Worker{Name: name, Label: "task label", Kind: kind, PaneID: "ws:p1", WorkspaceID: "ws", Session: "session",
		CreatedAt: now.Add(-time.Minute), Status: workerStatusRetrying, LastError: "temporary failure", RetryCount: 2}
	sp.installWorkerGenerationLocked(worker)
	sp.mu.Unlock()

	super := httptest.NewRecorder()
	s.superSnapshot(super, httptest.NewRequest(http.MethodGet, "/api/super", nil))
	state := httptest.NewRecorder()
	s.getState(state, httptest.NewRequest(http.MethodGet, "/api/state", nil))
	var sv superView
	var ps PaneState
	if err := json.Unmarshal(super.Body.Bytes(), &sv); err != nil || super.Code != http.StatusOK || len(sv.Workers) != 1 {
		t.Fatalf("super response: code=%d workers=%d err=%v", super.Code, len(sv.Workers), err)
	}
	if err := json.Unmarshal(state.Body.Bytes(), &ps); err != nil || state.Code != http.StatusOK || len(ps.Agents) != 1 {
		t.Fatalf("state response: code=%d agents=%d err=%v", state.Code, len(ps.Agents), err)
	}
	w, a := sv.Workers[0], ps.Agents[0]
	if a.Status != workerStatusRetrying || w.Status != a.Status || a.LastError != w.LastError ||
		a.RetryCount != w.RetryCount || a.PaneID != w.PaneID || a.Session != w.Session || a.Label != w.Label {
		t.Fatalf("REST worker snapshots disagree: super=%+v state=%+v", w, a)
	}
}

func TestWorkerDisplayStatusPrecedence(t *testing.T) {
	cases := []struct {
		name, worker, live, want string
		stale, quiet, ended      bool
		silenced                 bool
	}{
		{name: "retry beats idle", worker: "retrying", live: "idle", want: "retrying"},
		{name: "error beats unknown", worker: "error", live: "unknown", want: "error"},
		{name: "verified stale working", worker: "retrying", live: "working", want: "retrying", stale: true},
		{name: "fresh work", worker: "retrying", live: "working", want: "working"},
		{name: "waiting beats done", worker: "waiting", live: "done", want: "waiting"},
		{name: "live ask", worker: "retrying", live: "blocked", want: "blocked"},
		{name: "silenced ask", worker: "starting", live: "blocked", want: "blocked", quiet: true, silenced: true},
		{name: "booting shell", worker: "", live: "shell", want: "starting"},
		{name: "startup detector drop", worker: "starting", live: "unknown", want: "starting"},
		{name: "stopped", worker: "gone", live: "working", want: "gone", ended: true},
		{name: "hibernated history", worker: "done", live: "blocked", want: "done", ended: true, quiet: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			worker := &Worker{Kind: "claude", Status: tc.worker, Ended: tc.ended}
			got := resolveWorkerDisplayStatus(worker, tc.live, tc.stale, tc.quiet)
			if got.status != tc.want || got.askSilenced != tc.silenced {
				t.Fatalf("display = %+v, want status=%q ask_silenced=%v", got, tc.want, tc.silenced)
			}
		})
	}
}

func TestWorkerDisplaySharesBindingAcrossSnapshots(t *testing.T) {
	sp, _, _ := newPendingTestEnv(t)
	s := sp.s
	s.herdr = newHerdr("", "local", t.TempDir())
	now := time.Now()
	sp.nowFn = func() time.Time { return now }

	name, kind := "task", "claude"
	oldPane, newPane := "old:p1", "new:p1"
	old := &Worker{Name: name, Kind: kind, PaneID: oldPane, WorkspaceID: "old", Session: "old-session", CreatedAt: now.Add(-time.Minute), Status: workerStatusIdle}
	sp.mu.Lock()
	sp.installWorkerGenerationLocked(old)
	ref := sp.workerRefLocked(old)
	if !sp.transitionWorkerAPIErrorLocked(old, "temporary failure", true, time.Hour) {
		t.Fatal("old worker did not enter retrying")
	}
	sp.workerStaleWorking[name] = workerStaleWorkingMark{paneID: oldPane}
	sp.mu.Unlock()

	pane := func(id, ws, status string) Pane {
		return Pane{ID: id, WorkspaceID: ws, Agent: &kind, AgentStatus: status}
	}
	agent := func(p Pane, session string) Agent {
		return Agent{
			Name: &name, PaneID: p.ID, WorkspaceID: p.WorkspaceID, Agent: &kind, AgentStatus: p.AgentStatus,
			Session: &struct {
				Kind  string `json:"kind"`
				Value string `json:"value"`
			}{Kind: "id", Value: session},
		}
	}
	makeSnap := func(at time.Time, p Pane, session string) herdrSnapshot {
		return herdrSnapshot{at: at, panes: []Pane{p}, agents: []Agent{agent(p, session)}}
	}
	assertView := func(snap herdrSnapshot, expectedPane, expectedStatus string, expectedSilence bool) PaneState {
		t.Helper()
		var workers workerStateSnap
		sv := s.superStateFromLive(t.Context(), nil, snap.workerLiveSnapshot(), superStateOpts{}, &workers)
		ps := s.stateFromSnapshotWithWorkers(t.Context(), snap, false, workers, now)
		rest := s.stateFromSnapshotWithPrune(t.Context(), snap, false)
		if len(sv.Workers) != 1 {
			t.Fatalf("super view has %d workers, want 1", len(sv.Workers))
		}
		if sv.Workers[0].PaneID != expectedPane ||
			sv.Workers[0].Status != expectedStatus || sv.Workers[0].AskSilenced != expectedSilence {
			t.Fatalf("super view = %+v, want pane=%q status=%q ask_silenced=%v", sv.Workers[0], expectedPane, expectedStatus, expectedSilence)
		}
		if len(ps.Agents) != len(rest.Agents) {
			t.Fatalf("shared view and REST have different agents: %+v / %+v", ps.Agents, rest.Agents)
		}
		for i, a := range ps.Agents {
			if a.Status != rest.Agents[i].Status || a.AskSilenced != rest.Agents[i].AskSilenced ||
				a.RetryCount != rest.Agents[i].RetryCount || a.Label != rest.Agents[i].Label {
				t.Fatalf("shared view and REST state disagree: %+v / %+v", a, rest.Agents[i])
			}
			if _, ok := workers.byPane[a.PaneID]; ok && a.PaneID == expectedPane &&
				(a.Status != expectedStatus || a.AskSilenced != expectedSilence ||
					a.LastError != sv.Workers[0].LastError || a.RetryCount != sv.Workers[0].RetryCount ||
					a.Session != sv.Workers[0].Session || a.CreatedAt == nil || !a.CreatedAt.Equal(sv.Workers[0].CreatedAt)) {
				t.Fatalf("matched state disagrees with super: %+v / %+v", a, sv.Workers[0])
			}
		}
		return ps
	}
	oldObservation := makeSnap(now, pane(oldPane, "old", workerStatusWorking), "old-session")
	if ps := assertView(oldObservation, oldPane, workerStatusRetrying, false); ps.Agents[0].RetryCount != 1 {
		t.Fatalf("old pane lost its retry state: %+v", ps.Agents[0])
	}

	now = now.Add(time.Second)
	sp.mu.Lock()
	sp.bindWorkerLocked(old, newPane, "new", "same-generation-session")
	sp.mu.Unlock()
	if ps := assertView(oldObservation, newPane, workerStatusRetrying, false); ps.Agents[0].Status != workerStatusWorking || ps.Agents[0].RetryCount != 0 {
		t.Fatalf("old pane inherited retry overlay after rebind: %+v", ps.Agents[0])
	}

	now = now.Add(time.Second)
	sp.mu.Lock()
	stop := sp.beginWorkerStopLocked(old, now)
	sp.completeWorkerStopLocked(stop, old.Session, nil, now)
	sp.finishWorkerStopAttemptLocked(stop, 200, nil)
	fresh := &Worker{Name: name, Kind: kind, PaneID: oldPane, WorkspaceID: "old", Session: "new-session",
		Label: "new task", Model: "new model", CreatedAt: now, Status: workerStatusIdle}
	sp.installWorkerGenerationLocked(fresh)
	sp.recordWorkerBlockedAtLocked(name, now)
	if sp.workerForRefLocked(ref) != nil {
		t.Fatal("old worker reference resolves to the replacement")
	}
	sp.mu.Unlock()
	if ps := assertView(oldObservation, oldPane, workerStatusIdle, false); ps.Agents[0].Label != "" || ps.Agents[0].Status != workerStatusWorking {
		t.Fatalf("cached snapshot of reused pane inherited successor state: %+v", ps.Agents[0])
	}
	mismatchedSession := makeSnap(now, pane(oldPane, "old", workerStatusBlocked), "old-session")
	if ps := assertView(mismatchedSession, oldPane, workerStatusIdle, false); ps.Agents[0].AskSilenced || ps.Agents[0].Label != "" {
		t.Fatalf("mismatched session inherited successor state: %+v", ps.Agents[0])
	}

	current := makeSnap(now, pane(oldPane, "old", workerStatusBlocked), "new-session")
	current.panes = append(current.panes, pane(newPane, "new", workerStatusWorking))
	current.agents = append(current.agents, agent(current.panes[1], "same-generation-session"))
	ps := assertView(current, oldPane, workerStatusBlocked, true)
	for _, a := range ps.Agents {
		if a.PaneID == newPane && (a.AskSilenced || a.Label != "" || a.Model == "new model") {
			t.Fatalf("duplicate name inherited successor fields: %+v", a)
		}
	}
	sp.mu.Lock()
	persisted, _ := json.Marshal(fresh)
	status, silenced := fresh.Status, fresh.AskSilenced
	sp.mu.Unlock()
	if status != workerStatusIdle || silenced {
		t.Fatalf("view mutated worker storage: %s", persisted)
	}
}
