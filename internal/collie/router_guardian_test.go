package collie

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestContextServedModel(t *testing.T) {
	for kind, data := range map[string]string{
		"claude": `{"type":"assistant","message":{"model":"old"}}
{"type":"assistant","message":{"model":"test","usage":{"input_tokens":12,"cache_creation":{"ephemeral_1h_input_tokens":2,"ephemeral_5m_input_tokens":1}}}}
{"type":"assistant","isSidechain":true,"message":{"model":"other"}}
{"type":"assistant","message":{"usage":{"cache_creation_input_tokens":12,"ephemeral_5m_input_tokens":1}}}`,
		"codex": `{"type":"turn_context","payload":{"model":"test"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"total_tokens":12}}}}
{"model":`,
		"acp": `{"type":"usage_update","model":"test","usage":{"used":12,"size":400}}
{"type":"usage","used":12}
{"type":"other","usage":{}}`,
	} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "log")
			if err := os.WriteFile(path, []byte("bad\n"+data), 0600); err != nil {
				t.Fatal(err)
			}
			u := contextUsage(path, kind, 0)
			raw, _ := json.Marshal(u)
			if u.ServedModel != "test" || u.Used != 12 || strings.Contains(string(raw), "test") {
				t.Fatalf("usage %+v JSON %s", u, raw)
			}
			usageCache.Lock()
			m := usageCache.m[path]
			m.u.ServedModel = "cached"
			usageCache.m[path] = m
			usageCache.Unlock()
			if contextUsage(path, kind, 1).ServedModel != "cached" {
				t.Fatal("rescanned unchanged transcript")
			}
		})
	}
	if got := contextUsage(filepath.Join(t.TempDir(), "missing"), "claude", 0); got.Used != 0 {
		t.Fatal(got)
	}
	if got := readUsage("missing", "claude", 0); got.Used != 0 {
		t.Fatal(got)
	}
}

type guardReplay struct {
	*Super
	t     *testing.T
	mock  *workerErrMockHerdr
	clock time.Time
	agent liveAgent
	g     *routerGuardianState
}

func newGuardReplay(t *testing.T) *guardReplay {
	_, sp, m, _ := newQuotaFallbackTestEnv(t, "")
	r := &guardReplay{sp, t, m, time.Date(2024, 1, 1, 9, 0, 0, 0, time.UTC), liveAgent{Pane: "w1:p1", Kind: "claude", Session: "test-session", Status: "idle", Ready: true}, nil}
	m.panes[0].kind, m.panes[0].session = "claude", r.agent.Session
	sp.nowFn = func() time.Time { return r.clock }
	cfg := &sp.st.Settings
	cfg.RouterKind, cfg.RouterModel = "claude", "sonnet"
	cfg.RouterFallbackKind, cfg.RouterFallbackModel = "codex", "gpt-5.4"
	cfg.RouterGuard = &RouterGuardConfig{Enabled: true, AutoSwitch: true, AutoRestore: true}
	sp.recordCanonicalRouterLaunchLocked(r.agent.Pane, r.agent.Kind, r.agent.Session, r.clock)
	r.g = sp.guardianLocked()
	r.quota(50, 50)
	t.Cleanup(func() {
		sp.cancelRouterRetry()
		waitRouterLaunchSettled(t, sp)
		if cfg.RouterKind != "claude" || cfg.RouterModel != "sonnet" {
			t.Fatal("changed primary")
		}
		if sp.routerFallbackLocked() == nil && len(r.g.SwitchTimes) == 0 && (m.promptCount() != 0 || len(m.closedWorkspaces()) != 0) {
			t.Error("unexpected router action")
		}
	})
	return r
}
func (r *guardReplay) quota(primary, backup int) {
	snap := QuotaSnapshot{UpdatedAt: r.clock.Format(time.RFC3339)}
	for i, kind := range []string{"claude", "codex"} {
		snap.Agents = append(snap.Agents, AgentQuota{Kind: kind, Status: "ok", Pools: []QuotaPool{{Windows: []QuotaWindow{{ID: "5h", RemainingPct: []int{primary, backup}[i]}}}}})
	}
	seedTestQuotaSnapshot(r.s, r.dir, snap, r.clock)
	r.s.quota.now = r.now
}
func (r *guardReplay) advance(d time.Duration) { r.clock = r.clock.Add(d) }
func (r *guardReplay) watch() {
	r.watchRouter(r.t.Context(), map[string]liveAgent{routerName: r.agent}, 0, false, r.clock)
}
func (r *guardReplay) ask(d time.Duration, screen string) *Trigger {
	r.advance(time.Second)
	r.cancelRouterRetry()
	r.mock.setPane(routerName, "idle", screen)
	e := r.addEntryLocked("user", mainThread, "question", "", "")
	e.At = r.clock
	tr := r.ingestLocked("chat", mainThread, "you", "question", "", "", e.ID)
	tr.Status, tr.Targets, tr.At = "delivered", nil, r.clock
	r.routerTurnTriggers = []string{tr.ID}
	r.routerAskedAt, r.routerAskedChat, r.routerTurnSession = r.clock, true, r.agent.Session
	r.advance(d)
	return tr
}
func (r *guardReplay) reply(model string) {
	r.replyWithUsage(model, 100)
}
func (r *guardReplay) replyWithUsage(model string, tokens int) {
	r.ask(10*time.Second, "")
	e := r.addEntryLocked("collie", mainThread, "answer", "", "")
	e.At = r.clock
	path := filepath.Join(r.s.claudeConfigDir(), "projects", claudeProjectSlug(r.routerDir()), r.agent.Session+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		r.t.Fatal(err)
	}
	line := fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"model":%q,"usage":{"input_tokens":%d}}}`, r.clock.Format(time.RFC3339Nano), model, tokens)
	if err := os.WriteFile(path, []byte(line), 0600); err != nil {
		r.t.Fatal(err)
	}
	r.finalizeRouterTick(r.t.Context(), map[string]liveAgent{routerName: r.agent}, &tickPlan{}, false, r.clock)
	waitRouterLaunchSettled(r.t, r.Super)
}
func (r *guardReplay) assertSwitch(reason string) {
	r.t.Helper()
	fb := r.routerFallbackLocked()
	if reason == "" {
		if fb != nil || len(r.g.SwitchTimes) > 0 {
			r.t.Fatalf("unexpected switch %+v", fb)
		}
		return
	}
	eff := r.effectiveRouterSettingsLocked()
	if fb == nil || !fb.Active || fb.Reason != reason || eff.RouterKind != "codex" || eff.RouterModel != "gpt-5.4" || len(r.g.SwitchTimes) != 1 {
		r.t.Fatalf("want %s, got %+v guard %+v", reason, fb, r.g)
	}
	if fb.TaintSince.IsZero() && reason != "model_mismatch" && (r.handover == nil || r.mock.promptCount() != 1 || len(r.mock.closedWorkspaces()) != 0) {
		r.t.Fatal("expected a single handover without a restart")
	}
}

const guard429Screen = "API Error: 429 Too Many Requests\n❯ "

func (r *guardReplay) rateLimit() {
	r.ask(15*time.Second, guard429Screen)
	r.routerSettled(r.t.Context(), r.agent.Pane)
	if len(r.g.Rate429Times) != 1 || !r.routerRetrying || r.routerRetries != 1 {
		r.t.Fatalf("first retry: %+v retries=%d", r.g, r.routerRetries)
	}
	r.advance(29 * time.Second)
	r.watch()
	r.assertSwitch("")
	r.advance(2 * time.Second)
	r.watch()
	if r.g.CircuitOpenedAt.IsZero() || r.g.halfOpen(r.clock) {
		r.t.Fatalf("expected open: %+v", r.g)
	}
}

func TestRouterGuardianReplay(t *testing.T) {
	for _, test := range []struct {
		name string
		run  func(*testing.T, *guardReplay)
	}{
		{"R1", func(t *testing.T, r *guardReplay) {
			r.mock.panes = append(r.mock.panes, workerErrMockPane{name: routerLabel, wsID: "w1"})
			r.reply("anthropic/claude-haiku-4-5-20251001")
			first := r.clock
			r.watch()
			r.assertSwitch("")
			r.reply("claude-haiku-4-5")
			r.assertSwitch("model_mismatch")
			if launch := r.routerLaunchLocked(); launch == nil || launch.Model != "gpt-5.4" {
				t.Fatalf("launch %+v", launch)
			}
			if !r.routerFallbackLocked().TaintSince.Equal(first) || r.mock.promptCount() != 0 || len(r.mock.closedWorkspaces()) == 0 || !r.isEndedRouterSession("claude", r.agent.Session) {
				t.Fatalf("taint %v want %v prompts %d closed %v archived %t", r.routerFallbackLocked().TaintSince, first, r.mock.promptCount(), r.mock.closedWorkspaces(), r.isEndedRouterSession("claude", r.agent.Session))
			}
			for _, e := range r.st.Entries {
				if strings.Contains(e.Text, "请复核") {
					return
				}
			}
			t.Fatal("missing review warning")
		}},
		{"R2", func(t *testing.T, r *guardReplay) {
			r.rateLimit()
			r.assertSwitch("rate_limit")
			if !r.hasQueuedRouterChatLocked() || r.routerRetrying {
				t.Fatal("lost question or retained retry")
			}
		}},
		{"R3", func(t *testing.T, r *guardReplay) {
			for i := range 25 {
				elapsed := 10 * time.Second
				if i >= 20 {
					elapsed = time.Second
				}
				r.guardTurnLocked(r.g.Target, r.clock.Add(-elapsed), "", nil, true)
				r.watch()
			}
			for range 2 {
				e := r.addEntryLocked("collie", mainThread, "answer", "", "")
				e.At = r.clock
				w := httptest.NewRecorder()
				r.s.superDownvote(w, httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"entry_id":%q}`, e.ID))))
				if w.Code != 200 {
					t.Fatalf("downvote %d", w.Code)
				}
			}
			r.ask(61*time.Second, "API Error: 502 Bad Gateway\n❯ ")
			r.watch()
			r.routerSettled(t.Context(), r.agent.Pane)
			r.watch()
			if !r.g.CircuitOpenedAt.IsZero() {
				t.Fatal("weak signals opened the circuit")
			}
			r.assertSwitch("")
		}},
		{"R4", func(t *testing.T, r *guardReplay) {
			r.rateLimit()
			r.assertSwitch("rate_limit")
			r.handover = nil
			r.agent.Kind, r.agent.Session = "codex", "backup"
			r.mock.panes[0].kind, r.mock.panes[0].session = "codex", "backup"
			r.recordCanonicalRouterLaunchLocked(r.agent.Pane, "codex", "backup", r.clock)
			r.st.Triggers = nil
			probe := func(after time.Duration, pct, want int) {
				t.Helper()
				r.advance(after)
				r.quota(pct, 50)
				r.watch()
				r.runPrimaryRecoveryProbe(t.Context(), r.agent, r.clock)
				if r.g.StableCount != want {
					t.Fatalf("want %d stable: %+v", want, r.g)
				}
			}
			probe(1799*time.Second, 50, 0)
			probe(time.Second, 20, 1)
			for i := 2; i <= 4; i++ {
				probe(6*time.Minute, 30, i)
			}
			probe(6*time.Minute, 19, 0)
			if !r.g.ProbeBackoff || r.g.Backoff != 1 {
				t.Fatal("missing backoff")
			}
			probe(6*time.Minute, 50, 0)
			probe(6*time.Minute, 50, 1)
			for i := 2; i <= 4; i++ {
				probe(12*time.Minute, 30, i)
			}
			r.agent.Status = "working"
			probe(12*time.Minute, 30, 5)
			if r.routerFallbackLocked() == nil {
				t.Fatal("busy restore")
			}
			r.agent.Status = "idle"
			probe(12*time.Minute, 30, 0)
			if r.handover == nil || r.mock.promptCount() != 2 || r.routerFallbackLocked() != nil || r.g.ReturnedAt.IsZero() {
				t.Fatal("no safe handback")
			}
		}},
		{"R5", func(t *testing.T, r *guardReplay) {
			r.quota(0, 0)
			r.rateLimit()
			n := len(r.st.Entries)
			for range 10 {
				r.advance(time.Second)
				r.watch()
			}
			if !r.g.ChainExhausted || len(r.st.Entries) != n || r.st.Entries[n-1].Role != "event" ||
				r.hasCollieReplySinceLocked(r.g.WaitingSince) || len(r.pendingLocked(r.clock)) != 0 || !r.routerRetrying {
				t.Fatal("repeated or missing recovery card")
			}
			r.recordCanonicalRouterLaunchLocked(r.agent.Pane, r.agent.Kind, "new", r.clock)
			r.watch()
			if r.g.ChainExhausted {
				t.Fatal("generation latch leaked")
			}
			r.assertSwitch("")
		}},
		{"R6", func(t *testing.T, r *guardReplay) {
			r.g.AutoSwitchPaused = true
			r.reply("haiku")
			r.reply("haiku")
			if r.g.Reason != "model_mismatch" {
				t.Fatalf("missing signal %+v", r.g)
			}
			r.rateLimit()
			r.assertSwitch("")
		}},
	} {
		t.Run(test.name, func(t *testing.T) { test.run(t, newGuardReplay(t)) })
	}
}

func TestRouterGuardianSignals(t *testing.T) {
	t.Run("empty settlements", func(t *testing.T) {
		r := newGuardReplay(t)
		for _, d := range []int{46, 45, 10, 10} {
			r.ask(time.Duration(d)*time.Second, "")
			r.routerSettled(t.Context(), r.agent.Pane)
			if d >= 45 && len(r.g.EmptySettleTimes) != 0 {
				t.Fatal("long turn counted")
			}
		}
		r.watch()
		r.assertSwitch("circuit_open")
	})
	t.Run("429 deduplication and half open", func(t *testing.T) {
		r := newGuardReplay(t)
		r.st.Settings.RouterGuard.AutoSwitch = false
		for range 3 {
			tr := r.ask(10*time.Second, guard429Screen)
			asked := r.routerAskedAt
			r.routerSettled(t.Context(), r.agent.Pane)
			r.guardTurnLocked(r.g.Target, asked, "HTTP 429", []string{tr.ID}, false)
		}
		if len(r.g.Rate429Times) != 3 || r.g.CircuitOpenedAt.IsZero() || r.g.halfOpen(r.clock) {
			t.Fatalf("%+v", r.g)
		}
		r.advance(299 * time.Second)
		r.watch()
		if r.g.CircuitOpenedAt.IsZero() || r.g.halfOpen(r.clock) {
			t.Fatal("opened too early")
		}
		r.advance(time.Second)
		r.watch()
		if !r.g.halfOpen(r.clock) {
			t.Fatal("probe not allowed")
		}
		r.reply("anthropic/claude-sonnet-4-5-20250929")
		if !r.g.CircuitOpenedAt.IsZero() || !r.g.TaintSince.IsZero() {
			t.Fatal("alias mismatch")
		}
		r.g.CircuitOpenedAt = r.clock.Add(-5 * time.Minute)
		r.guardTurnLocked(r.g.Target, r.clock, "502", nil, false)
		if r.g.CircuitOpenedAt.IsZero() || r.g.halfOpen(r.clock) {
			t.Fatal("failed trial")
		}
	})
	t.Run("bridge window and busy handover", func(t *testing.T) {
		r := newGuardReplay(t)
		for _, minutes := range []int{0, 16, 14} {
			r.advance(time.Duration(minutes) * time.Minute)
			r.guardTurnLocked(r.g.Target, r.clock, "ACP initialization timeout", nil, false)
		}
		if len(r.g.BridgeFailTimes) != 2 || r.g.CircuitOpenedAt.IsZero() || r.g.halfOpen(r.clock) {
			t.Fatal("bridge window")
		}
		r.quota(50, 50)
		r.mock.setPane(routerName, "working", "busy")
		r.watch()
		r.assertSwitch("")
		if r.mock.promptCount() != 0 || len(r.mock.closedWorkspaces()) != 0 {
			t.Fatal("interrupted busy router")
		}
		r.mock.setPane(routerName, "idle", "")
		r.watch()
		r.assertSwitch("circuit_open")
	})
	t.Run("stale or superseded", func(t *testing.T) {
		r := newGuardReplay(t)
		old := r.g.Target
		for _, d := range []int{120, 121, -1} {
			r.g.Round = r.clock.Add(-130 * time.Second)
			r.g.observeModel(ctxUsage{ServedModel: "haiku", servedAt: r.clock.Add(-time.Duration(d) * time.Second)}, r.clock)
			if !r.g.TaintSince.Equal(r.clock.Add(-120*time.Second)) || !r.g.ObservedAt.Equal(r.g.TaintSince) {
				t.Fatalf("freshness %d", d)
			}
		}
		r.recordCanonicalRouterLaunchLocked(r.agent.Pane, r.agent.Kind, r.agent.Session, r.clock)
		r.guardTurnLocked(old, r.clock, "HTTP 429", nil, false)
		r.guardTurnLocked(r.g.Target, r.clock, "agent executor error: expected pending step 429 canceled", nil, false)
		if len(r.g.Rate429Times) != 0 {
			t.Fatal("invalid signal")
		}
		r.g.open("rate_limit", r.clock)
		r.advance(121 * time.Second)
		r.watch()
		r.assertSwitch("")
	})
	t.Run("new reply and new message invalidate 429", func(t *testing.T) {
		r := newGuardReplay(t)
		r.ask(15*time.Second, guard429Screen)
		r.routerSettled(t.Context(), r.agent.Pane)
		r.advance(time.Second)
		r.addEntryLocked("collie", mainThread, "answer", "", "").At = r.clock
		r.advance(31 * time.Second)
		r.watch()
		r.ask(time.Second, "")
		r.watch()
		r.assertSwitch("")
	})
}

func TestRouterGuardianLimits(t *testing.T) {
	r := newGuardReplay(t)
	for _, tc := range []struct {
		ages    []int
		allowed bool
	}{
		{[]int{299}, false}, {[]int{300}, true}, {[]int{600, 3599}, false}, {[]int{600, 3600}, true},
		{[]int{3601, 7200, 10800, 86399}, false}, {[]int{3601, 7200, 10800, 86401}, true},
	} {
		r.g.SwitchTimes = nil
		for _, age := range tc.ages {
			r.g.SwitchTimes = append(r.g.SwitchTimes, r.clock.Add(-time.Duration(age)*time.Second))
		}
		if r.g.canSwitch(r.clock) != tc.allowed {
			t.Fatal(tc)
		}
	}
	for _, want := range []int{1, 2, 4, 4} {
		if int(r.g.backoff(r.clock, true)) != want {
			t.Fatal(want)
		}
	}
	if r.g.backoff(r.clock.AddDate(0, 0, 1), true) != 1 {
		t.Fatal("day reset")
	}
	r.g.AutoSwitchPaused = true
	r.saveGuardianLocked()
	r.flush()
	st, err := loadState(r.db, r.dir)
	if err != nil {
		t.Fatal(err)
	}
	restarted := &Super{st: st}
	if g := restarted.guardianLocked(); g == nil || !g.AutoSwitchPaused || len(g.SwitchTimes) != 3 {
		t.Fatalf("restart %+v", g)
	}
	for _, kind := range []string{"", "cursor", "missing"} {
		if r.guardHealthy(kind, "", nil, r.clock) {
			t.Fatal(kind)
		}
	}
	if r.guardHealthy("claude", "haiku", map[string]bool{"claude|sonnet": true}, r.clock) {
		t.Fatal("shared pool")
	}
	r.s.quota.snapshot.UpdatedAt = "bad"
	if r.guardHealthy("claude", "haiku", nil, r.clock) {
		t.Fatal("bad timestamp")
	}
	r.s.quota.snapshot.UpdatedAt = r.clock.Add(-11 * time.Minute).Format(time.RFC3339)
	if r.guardHealthy("claude", "haiku", nil, r.clock) {
		t.Fatal("old quota")
	}
}

func TestRouterGuardianFences(t *testing.T) {
	t.Run("disabled or corrupt", func(t *testing.T) {
		r := newGuardReplay(t)
		r.st.Settings.RouterGuard.Enabled = false
		r.watch()
		r.st.Settings.RouterGuard.Enabled = true
		for _, raw := range []string{"{", "null", `{"stable_count":4,"switch_times":"bad"}`} {
			r.st.guardian = nil
			r.st.routerKV[kvRouterGuardianKey] = raw
			g := r.guardianLocked()
			if g == nil || !g.AutoSwitchPaused || g.StableCount != 0 || !json.Valid([]byte(r.st.routerKV[kvRouterGuardianKey])) {
				t.Fatal("corrupt state enabled automatic actions or left partial data")
			}
			r.guardTurnLocked(g.Target, r.clock, "HTTP 429", nil, false)
			if len(g.Rate429Times) != 1 {
				t.Fatal("corrupt state disabled observation")
			}
		}
		r.setRouterCanonicalLocked(nil)
		if r.guardTargetLocked() != (guardTarget{}) {
			t.Fatal("missing canonical identity")
		}
	})
	t.Run("no bypass at execution", func(t *testing.T) {
		r := newGuardReplay(t)
		r.g.open("rate_limit", r.clock)
		r.g.SwitchTimes = []time.Time{r.clock}
		r.routerTurnTriggers = []string{"t1"}
		r.scheduleRouterRetryLocked(time.Minute, true)
		if r.activateTemporaryFallback(t.Context(), r.g.Target, "rate_limit", r.clock) || !r.routerRetrying {
			t.Fatal("cooldown bypass or lost retry")
		}
		r.cancelRouterRetry()
		r.g.SwitchTimes = nil
		r.setRouterFallbackLocked(&routerFallbackState{ExhaustedKeys: []string{"codex|gpt-5.4"}})
		r.watch()
		if !r.g.ChainExhausted {
			t.Fatal("reused exhausted target")
		}
		r.g.AutoSwitchPaused = true
		if r.activateTemporaryFallback(t.Context(), r.g.Target, "rate_limit", r.clock) {
			t.Fatal("pause bypass")
		}
	})
	t.Run("no action after model change", func(t *testing.T) {
		r := newGuardReplay(t)
		r.g.open("circuit_open", r.clock)
		r.setRouterLaunch(routerLaunchConfig{Kind: "claude", Model: "opus"})
		r.watch()
		r.assertSwitch("")
	})
	t.Run("downvote route and errors", func(t *testing.T) {
		r := newGuardReplay(t)
		r.reply("sonnet")
		id := r.st.Entries[len(r.st.Entries)-1].ID
		for body, want := range map[string]int{"{": 400, "{}": 400, `{"id":"e999999"}`: 404, `{"id":"e1"}`: 400, fmt.Sprintf(`{"id":%q}`, id): 200} {
			w := httptest.NewRecorder()
			r.s.superDownvote(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
			if w.Code != want {
				t.Errorf("%s: got %d, want %d", body, w.Code, want)
			}
		}
		r.assertSwitch("")
	})
	t.Run("down router", func(t *testing.T) {
		r := newGuardReplay(t)
		r.g.open("circuit_open", r.clock)
		r.mock.panes = nil
		r.watch()
		waitRouterLaunchSettled(t, r.Super)
		if fb := r.routerFallbackLocked(); fb == nil || !fb.Active || r.mock.promptCount() != 0 {
			t.Fatal("expected restart")
		}
	})
}

func TestRouterGuardianLifecycle(t *testing.T) {
	t.Run("interrupted read is not an empty settlement", func(t *testing.T) {
		r := newGuardReplay(t)
		r.ask(10*time.Second, "")
		r.mock.panes = nil
		r.routerSettled(t.Context(), r.agent.Pane)
		if len(r.g.EmptySettleTimes) != 0 || len(r.routerTurnTriggers) != 0 {
			t.Fatal("lost pane counted as a quiet turn")
		}
	})
	t.Run("legacy quota fallback", func(t *testing.T) {
		r := newGuardReplay(t)
		r.setRouterFallbackLocked(&routerFallbackState{Active: true, ToKind: "codex"})
		if r.routerFallbackLocked().effectiveReason() != "quota" || strings.Contains(r.st.routerKV[kvRouterFallbackKey], "reason") {
			t.Fatal("missing quota reason")
		}
		r.guardTurnLocked(r.guardTargetLocked(), r.clock, "HTTP 429", nil, false)
		if len(r.g.Rate429Times) != 0 {
			t.Fatal("charged primary for backup error")
		}
	})
	for _, confirmed := range []bool{true, false} {
		t.Run(fmt.Sprintf("startup auth wall confirmed=%t", confirmed), func(t *testing.T) {
			mock := newCLIAuthMockHerdr()
			mock.startMode, mock.startScreen = "not_ready", realClaudeLoginSelectorScreen
			_, sp := newCLIAuthTestSuper(t, mock, "claude")
			sp.st.Settings.RouterGuard = &RouterGuardConfig{Enabled: true, AutoSwitch: true}
			if confirmed {
				sp.authWallConfirmDelay = -1
			}
			sp.ensureRouter(t.Context())
			waitRouterLaunchSettled(t, sp)
			sp.mu.Lock()
			defer sp.mu.Unlock()
			if sp.routerFallbackLocked() != nil || len(sp.guardianLocked().BridgeFailTimes) != 0 {
				t.Fatal("login counted as bridge timeout")
			}
			if confirmed != (sp.routerErr != nil && sp.routerErr.Code == "auth") {
				t.Fatalf("unexpected auth result %+v", sp.routerErr)
			}
		})
	}
}

func TestRouterGuardianMemoryFence(t *testing.T) {
	r := newGuardReplay(t)
	r.st.Settings.DreamAt = "09:00"
	r.replyWithUsage("haiku", routerRotateMaxTokens)
	first := r.clock
	if r.routerUsage.Used != routerRotateMaxTokens || r.handover != nil || r.dream != nil || r.mock.promptCount() != 0 || !r.g.TaintSince.Equal(first) {
		t.Fatal("first drift must block both rotation and a due nightly dream")
	}
	r.advance(4 * time.Minute)
	r.finalizeRouterTick(t.Context(), map[string]liveAgent{routerName: r.agent}, &tickPlan{}, false, r.clock)
	if r.handover != nil || r.dream != nil || r.mock.promptCount() != 0 {
		t.Fatal("idle time released memory fence")
	}
	r.st.Settings.DreamAt = "off"
	r.ask(10*time.Second, "API Error: 502 Bad Gateway\n❯ ")
	r.routerSettled(t.Context(), r.agent.Pane)
	r.ask(46*time.Second, "")
	r.routerSettled(t.Context(), r.agent.Pane)
	r.reply("")
	if !r.g.TaintSince.Equal(first) {
		t.Fatal("error, empty settlement or missing metadata cleared taint")
	}
	r.advance(3 * time.Minute)
	r.quota(50, 50)
	r.reply("haiku")
	r.assertSwitch("model_mismatch")
	if !r.routerFallbackLocked().TaintSince.Equal(first) || r.mock.promptCount() != 0 {
		t.Fatal("lost first drift or asked suspect model to write memory")
	}
}

func TestRouterGuardianPatchAndSnapshots(t *testing.T) {
	s, sp, h := newMemoryTestServer(t)
	w := settingsRequest(h, s.token, "PATCH", "/api/super/settings", `{"plugin_safe_auto_update":false,"delegate_decision_label":"Ok","router_guard":{
		"enabled":true,"auto_switch":true,"auto_restore":true,"wait_budget_sec":10,"min_dwell_sec":60,
		"rate_429_count":1,"rate_429_window_sec":999,"recovery_probes":-1}}`)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	live := sp.st.Settings.RouterGuard
	raw, _ := json.Marshal(live)
	if string(raw) != `{"enabled":true,"auto_switch":true,"auto_restore":true}` {
		t.Fatalf("unexpected guard settings: %s", raw)
	}
	flush, api := cloneSettingsForFlush(sp.st.Settings), sp.settingsSnapshotLocked()
	live.AutoSwitch = false
	if !flush.RouterGuard.AutoSwitch || !api.RouterGuard.AutoSwitch || flush.RouterGuard == api.RouterGuard {
		t.Fatal("mutable guard leaked into snapshot")
	}
}

func TestRouterGuardianCompoundErrors(t *testing.T) {
	r := newGuardReplay(t)
	for _, msg := range []string{"429", "line 429", "step 429 failed", "request canceled"} {
		r.guardTurnLocked(r.g.Target, r.clock, msg, nil, false)
	}
	if len(r.g.Rate429Times) != 0 {
		t.Fatal("ordinary number counted as rate limit")
	}
	for _, msg := range []string{"429 Too Many Requests: request canceled", "HTTP 429: aborted", "ACP startup timeout: context canceled", "bridge EOF: request canceled"} {
		r.guardTurnLocked(r.g.Target, r.clock, msg, nil, false)
	}
	if len(r.g.Rate429Times) != 2 || len(r.g.BridgeFailTimes) != 2 || r.g.CircuitOpenedAt.IsZero() {
		t.Fatal("cancellation hid upstream error")
	}
}

func TestRouterGuardianHalfOpenReply(t *testing.T) {
	for _, tc := range []struct{ kind, model string }{
		{"antigravity", "gemini"}, {"cursor", "default"}, {"claude", ""}, {"codex", ""},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			r := newGuardReplay(t)
			cfg := &r.st.Settings
			defer func() { cfg.RouterKind, cfg.RouterModel = "claude", "sonnet" }()
			cfg.RouterKind, cfg.RouterModel = tc.kind, tc.model
			r.agent.Kind = tc.kind
			if tc.kind == "cursor" {
				r.s.dataDir = r.dir
				dir := filepath.Join(r.dir, "transcripts", "cursor")
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, r.agent.Session+".jsonl"), []byte(`{"type":"usage","used":18,"window":200000}`), 0600); err != nil {
					t.Fatal(err)
				}
			}
			r.recordCanonicalRouterLaunchLocked(r.agent.Pane, tc.kind, r.agent.Session, r.clock)
			r.g.EmptySettleTimes = []time.Time{r.clock, r.clock}
			r.g.open("circuit_open", r.clock)
			r.advance(5 * time.Minute)
			r.reply("claude-haiku")
			if !r.g.CircuitOpenedAt.IsZero() || !r.g.Round.IsZero() || !r.g.TaintSince.IsZero() {
				t.Fatalf("successful trial did not close: %+v", r.g)
			}
			if tc.kind == "cursor" && r.routerUsage.Used != 18 {
				t.Fatal("ACP usage was not read")
			}
			r.guardTurnLocked(r.g.Target, r.clock, "502 Bad Gateway", nil, false)
			r.guardTurnLocked(r.g.Target, r.clock, "", []string{"empty"}, false)
			if !r.g.CircuitOpenedAt.IsZero() {
				t.Fatal("single failure reopened closed circuit")
			}
		})
	}
}

func TestRouterGuardianFallbackCommit(t *testing.T) {
	for _, change := range []string{"generation", "disable", "observe only", "busy", "cancel handover", "success"} {
		t.Run(change, func(t *testing.T) {
			r := newGuardReplay(t)
			r.setRouterFallbackLocked(&routerFallbackState{ExhaustedKeys: []string{"agy|old"}})
			tr := r.ask(15*time.Second, guard429Screen)
			r.routerSettled(t.Context(), r.agent.Pane)
			r.g.open("rate_limit", r.clock)
			if change != "busy" && change != "cancel handover" {
				r.g.TaintSince = r.clock.Add(-5 * time.Minute)
			}
			// Inject a state change during unlocked archive or preflight I/O.
			dial := r.s.herdr.local.conn.dial
			var once sync.Once
			r.s.herdr.local.conn.dial = func(ctx context.Context) (net.Conn, error) {
				once.Do(func() {
					r.mu.Lock()
					defer r.mu.Unlock()
					switch change {
					case "generation":
						r.recordCanonicalRouterLaunchLocked(r.agent.Pane, r.agent.Kind, "new", r.clock)
					case "disable":
						r.st.Settings.RouterGuard.Enabled = false
					case "observe only", "cancel handover":
						r.st.Settings.RouterGuard.AutoSwitch = false
					case "busy":
						r.routerPendingAck = append(r.routerPendingAck, pendingRouterDelivery{})
					}
				})
				return dial(ctx)
			}
			switched := r.activateTemporaryFallback(t.Context(), r.g.Target, "rate_limit", r.clock)
			waitRouterLaunchSettled(t, r.Super)
			fb := r.routerFallbackLocked()
			if !fb.hasExhausted("agy|old") || r.mock.promptCount() != 0 {
				t.Fatal("lost exhausted target or sent unsafe handover")
			}
			if change == "success" {
				r.assertSwitch("rate_limit")
				if !switched || fb.TaintSince.IsZero() || tr.Status != "queued" {
					t.Fatal("tainted retry did not restart with original question")
				}
				return
			}
			if switched || fb.Active || !r.g.DwellUntil.IsZero() || len(r.g.SwitchTimes) != 0 || tr.Status != "delivered" {
				t.Fatal("partial fallback after concurrent change")
			}
			if change != "generation" && !r.routerRetrying {
				t.Fatal("retry lost on failed commitment")
			}
		})
	}
}

func TestRouterGuardianReplacementDuringRestore(t *testing.T) {
	r := newGuardReplay(t)
	r.setRouterFallbackLocked(&routerFallbackState{Active: true, ToKind: "codex", ToModel: "gpt-5.4", ActivatedAt: r.clock.Add(-time.Hour)})
	r.agent.Kind, r.agent.Session = "codex", "backup"
	r.mock.panes[0].kind, r.mock.panes[0].session = "codex", "backup"
	r.recordCanonicalRouterLaunchLocked(r.agent.Pane, r.agent.Kind, r.agent.Session, r.clock)
	r.g.SwitchTimes = []time.Time{r.clock.Add(-time.Hour)}
	r.g.StableCount, r.g.LastProbeAt = 4, r.clock.Add(-6*time.Minute)
	replacement := &routerGuardianState{AutoSwitchPaused: true}
	r.mock.onPrompt = func(_, _ string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.st.guardian = replacement
		r.saveGuardianLocked()
	}
	r.runPrimaryRecoveryProbe(t.Context(), r.agent, r.clock)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.st.guardian != replacement || !r.g.ReturnedAt.IsZero() || r.routerFallbackLocked() != nil {
		t.Fatal("old guardian committed a handback across replacement")
	}
	var saved routerGuardianState
	if json.Unmarshal([]byte(r.st.routerKV[kvRouterGuardianKey]), &saved) != nil || !saved.AutoSwitchPaused {
		t.Fatal("replacement state overwritten")
	}
}

// A legacy working set must retain both the memory fence and human decisions.
// Error events and quoted/expired questions must not strand recovery after restart.
func TestRouterGuardianReloadWithPendingDecisions(t *testing.T) {
	r := newGuardReplay(t)
	r.reply("haiku")
	now := time.Now()
	r.st.Entries = []*Entry{
		{ID: "e1", Role: "user", At: now},
		{ID: "e2", Role: "collie", Check: true, At: now},
		{ID: "e3", Role: "user", Re: &Quote{Entry: "e2"}, At: now},
		{ID: "e4", Role: "collie", Check: true, At: now.Add(-48 * time.Hour)},
		{ID: "e5", Role: "collie", Check: true, At: now},
		{ID: "e6", Role: "event", Tone: "error", At: now},
		{ID: "e7", Role: "collie", Text: "reply", At: now},
		{ID: "e8", Role: "collie", Check: true, At: now},
	}
	r.st.Timers = []*Timer{{ID: "m1", Runs: []TimerRun{{TriggerID: "t1", FiredAt: now, Status: timerRunStatusRunning}}}}
	r.st.Triggers = []*Trigger{{ID: "t1", Status: "ignored"}}
	r.st.BuiltinTimers[routineMorningBrief] = &Timer{ID: builtinTimerID(routineMorningBrief)}
	r.st.Workers["test"] = &Worker{Name: "test"}
	r.st.Dismissed["e5"] = true
	r.st.LastReadEntryID = "e1"
	if err := saveState(r.db, r.st, nil); err != nil {
		t.Fatal(err)
	}
	for key, raw := range map[string]string{"pinned": `["e1"]`, "later": `["e1","e6","e8","e999"]`, "pinned_topics": `["task","task",""]`} {
		if err := r.saveKV(key, raw); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.db.Exec("DELETE FROM kv WHERE k='pending_ids'"); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if i == 1 {
			if err := r.saveKV("pending_ids", `["e2","e4","e5","e6","e7","e8","e8","e999"]`); err != nil {
				t.Fatal(err)
			}
		}
		st, err := loadState(r.db, r.dir)
		if err != nil {
			t.Fatal(err)
		}
		reloaded := &Super{st: st}
		if !reloaded.guardHoldLocked() || !slices.Equal(st.PendingIDs, []string{"e8"}) || !slices.Equal(st.Pinned, []string{"e1", "e8"}) ||
			len(st.PinnedTopics) != 1 || st.BuiltinTimers[routineMorningBrief] == nil || st.Timers[0].Runs[0].Status != timerRunStatusFailed {
			t.Fatalf("reload %d: hold=%t pending=%v pinned=%v topics=%v timers=%v", i, reloaded.guardHoldLocked(), st.PendingIDs, st.Pinned, st.PinnedTopics, st.Timers)
		}
	}
}

func TestRouterGuardianHandoverAfterMatch(t *testing.T) {
	for _, mode := range []string{"pending", "rotation", "missing session"} {
		t.Run(mode, func(t *testing.T) {
			_, sp, mock, _ := newQuotaFallbackTestEnv(t, "")
			now := time.Now()
			sp.st.Settings.RouterKind, sp.st.Settings.RouterModel = "claude", "sonnet"
			sp.st.Settings.RouterGuard = &RouterGuardConfig{Enabled: true, AutoSwitch: true}
			a := liveAgent{Pane: "w1:p1", Session: "test-session", Kind: "claude", Status: "idle", Ready: true}
			if mode == "missing session" {
				a.Session = ""
			}
			sp.recordCanonicalRouterLaunchLocked(a.Pane, a.Kind, a.Session, now)
			g := sp.guardianLocked()
			if mode != "rotation" {
				sp.setRouterLaunch(routerLaunchConfig{Kind: "claude", Model: "sonnet", Args: []string{"--verbose"}})
			}
			tick := func() { sp.checkHandoverAt(t.Context(), map[string]liveAgent{routerName: a}, false, now) }
			if a.Session == "" {
				tick()
				waitRouterLaunchSettled(t, sp)
				if sp.routerLaunchLocked().Model != "sonnet" || !sp.pendingHandoverRetryAfter.IsZero() || mock.promptCount() != 0 {
					t.Fatal("missing session should restart without a memory prompt")
				}
				return
			}
			path := filepath.Join(sp.s.claudeConfigDir(), "projects", claudeProjectSlug(sp.routerDir()), a.Session+".jsonl")
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			line := fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"model":"sonnet","usage":{"input_tokens":250000}}}`, now.Format(time.RFC3339Nano))
			if err := os.WriteFile(path, []byte(line), 0600); err != nil {
				t.Fatal(err)
			}
			g.TaintSince = now.Add(-time.Hour)
			tick()
			if sp.handover != nil || mock.promptCount() != 0 {
				t.Fatal("tainted session handed over")
			}
			g.Round = now.Add(-time.Second)
			a.LaunchPending = true
			tick()
			if !g.TaintSince.IsZero() || sp.handover != nil {
				t.Fatal("match must clear taint but still respect delivery readiness")
			}
			a.LaunchPending = false
			now = now.Add(31 * time.Second)
			tick()
			if sp.handover == nil || mock.promptCount() != 1 {
				t.Fatal("matching session did not resume handover")
			}
			a.Status = "working"
			tick()
			if !sp.handover.worked || mock.promptCount() != 1 {
				t.Fatal("lost handover marker or sent duplicate prompt")
			}
		})
	}
}
