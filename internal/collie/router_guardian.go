package collie

import (
	"cmp"
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const kvRouterGuardianKey = "router_guardian"

// RouterGuardConfig is opt-in. Observation, failover and recovery can be enabled separately.
type RouterGuardConfig struct {
	Enabled          bool `json:"enabled"`
	AutoSwitch       bool `json:"auto_switch"`
	AutoRestore      bool `json:"auto_restore"`
	WaitBudgetSec    int  `json:"wait_budget_sec,omitempty"`
	MinDwellSec      int  `json:"min_dwell_sec,omitempty"`
	Rate429Count     int  `json:"rate_429_count,omitempty"`
	Rate429WindowSec int  `json:"rate_429_window_sec,omitempty"`
	RecoveryProbes   int  `json:"recovery_probes,omitempty"`
}

type guardTarget struct {
	Pane, Session, Kind, Model string
	Generation                 uint64
}

type guardEvidence struct {
	Target                                                guardTarget
	Rate429Times, BridgeFailTimes, EmptySettleTimes       []time.Time
	WaitingSince, Round, ObservedAt, TaintSince, SignalAt time.Time
	Trigger, ObservedModel, Reason, Warning               string
	ChainExhausted                                        bool
	LastReply                                             string
	latency                                               []time.Duration
	bucket                                                string
	outlier                                               bool
}

type routerGuardianState struct {
	guardEvidence
	DownvoteTarget   guardTarget `json:"downvote_target,omitzero"`
	AutoSwitchPaused bool        `json:"auto_switch_paused,omitempty"`
	CircuitState     string      `json:"circuit_state"`
	CircuitOpenedAt  time.Time   `json:"circuit_opened_at,omitzero"`
	SwitchTimes      []time.Time `json:"switch_times,omitempty"`
	DwellUntil       time.Time   `json:"dwell_until,omitzero"`
	LastProbeAt      time.Time   `json:"last_probe_at,omitzero"`
	ReturnedAt       time.Time   `json:"returned_at,omitzero"`
	StableCount      int         `json:"stable_count,omitempty"`
	Backoff          int         `json:"backoff,omitempty"`
	BackoffDay       string      `json:"backoff_day,omitempty"`
}

func (sp *Super) guardTargetLocked() guardTarget {
	c := sp.routerCanonicalLocked()
	if c == nil {
		return guardTarget{}
	}
	k, m := sp.activeRouterTargetLocked()
	return guardTarget{c.PaneID, c.Session, k, m, c.Generation}
}

func (sp *Super) guardianLocked() *routerGuardianState {
	if cfg := sp.st.Settings.RouterGuard; cfg == nil || !cfg.Enabled {
		return nil
	}
	if sp.st.guardian == nil {
		g := &routerGuardianState{CircuitState: "closed"}
		if raw := sp.st.routerKV[kvRouterGuardianKey]; raw != "" && json.Unmarshal([]byte(raw), g) != nil {
			return nil
		}
		sp.st.guardian = g
	}
	g := sp.st.guardian
	if id := sp.guardTargetLocked(); g.Target != id {
		g.guardEvidence = guardEvidence{Target: id}
		sp.saveGuardianLocked()
	}
	return g
}

func (sp *Super) saveGuardianLocked() {
	raw, _ := json.Marshal(sp.st.guardian)
	sp.setRouterKVLocked(kvRouterGuardianKey, string(raw))
}

var (
	guardRate   = regexp.MustCompile(`(?i)\b429\b|\brate[_ -]limit(?:ed|ing|_error)?\b`)
	guardBridge = regexp.MustCompile(`(?i)(?:acp|bridge|initializ|startup).*(?:timeout|timed out|did not become ready in time|deadline exceeded|\beof\b)`)
	guardDate   = regexp.MustCompile(`-20\d\d-?\d\d-?\d\d$`)
)

func guardModel(model string) string {
	return strings.TrimPrefix(guardDate.ReplaceAllString(normalizeModelBaseKey(model), ""), "claude-")
}

func recentGuardTimes(times []time.Time, now time.Time, window time.Duration) []time.Time {
	return slices.DeleteFunc(times, func(at time.Time) bool { return now.Sub(at) > window })
}

func (g *routerGuardianState) open(reason string, now time.Time) {
	g.CircuitState, g.CircuitOpenedAt = "open", now
	g.Reason, g.SignalAt = reason, now
}

func (g *routerGuardianState) recordLatency(bucket string, elapsed time.Duration) {
	if g.bucket != bucket {
		g.bucket, g.latency, g.outlier = bucket, nil, false
	}
	if len(g.latency) == 20 {
		samples := slices.Clone(g.latency)
		slices.Sort(samples)
		median := (samples[9] + samples[10]) / 2
		odd := elapsed < median/2 || elapsed > max(2*median, samples[18])
		if odd && g.outlier {
			g.Warning = "latency"
		}
		g.outlier = odd
		g.latency = g.latency[1:]
	}
	g.latency = append(g.latency, elapsed)
}

func (sp *Super) guardTurnLocked(id guardTarget, asked time.Time, msg string, unanswered []string, replied bool) {
	g := sp.guardianLocked()
	if g == nil || g.Target != id || id.Pane == "" || id.Session == "" || sp.routerNudged ||
		sp.herdrWasDown || sp.dream != nil || sp.hubUpdating || sp.handoverBusyLocked() {
		return
	}
	now := sp.now()
	if fb := sp.routerFallbackLocked(); fb != nil && fb.Active {
		return
	}
	defer sp.saveGuardianLocked()
	if replied && msg == "" {
		for _, e := range slices.Backward(sp.st.Entries) {
			if e == nil || e.At.Before(asked) {
				break
			}
			if e.Thread == mainThread && isCollieChatReplyEntry(e) {
				g.LastReply = e.ID
				break
			}
		}
		g.Reason = ""
		g.Round = asked
		g.WaitingSince = time.Time{}
		g.recordLatency(sp.st.Settings.RouterEffort+":"+strconv.Itoa(sp.routerUsage.Used/32000), now.Sub(asked))
		return
	}
	g.TaintSince = time.Time{}
	if g.CircuitState == "open" || (msg != "" && routerQuickTransientErrRe.MatchString(msg)) {
		return
	}
	rate, bridge := guardRate.MatchString(msg), guardBridge.MatchString(msg)
	if len(unanswered) > 0 && (rate || bridge || msg == "") {
		if g.Trigger == unanswered[0] {
			return
		}
		g.Trigger = unanswered[0]
		g.WaitingSince = time.Time{}
	}
	cfg := sp.st.Settings.RouterGuard
	trip := g.CircuitState == "half_open" && msg != ""
	switch {
	case rate:
		if !replied && len(unanswered) > 0 {
			g.WaitingSince = asked
		}
		window := cmp.Or(cfg.Rate429WindowSec, 60)
		g.Rate429Times = append(recentGuardTimes(g.Rate429Times, now, time.Duration(window)*time.Second), now)
		trip = trip || len(g.Rate429Times) >= cmp.Or(cfg.Rate429Count, 3)
	case bridge:
		g.BridgeFailTimes = append(recentGuardTimes(g.BridgeFailTimes, now, 15*time.Minute), now)
		trip = trip || len(g.BridgeFailTimes) >= 2
	case msg == "" && !replied && len(unanswered) > 0 && now.Sub(asked) < 45*time.Second:
		g.EmptySettleTimes = append(recentGuardTimes(g.EmptySettleTimes, now, 10*time.Minute), now)
		trip = trip || g.CircuitState == "half_open" || len(g.EmptySettleTimes) >= 2
	case msg != "":
		g.Warning = "turn_error"
	}
	if trip {
		g.open("circuit_open", now)
	}
}

// A cache hit, a tool call or a new poll is not a new settled turn.
func (g *routerGuardianState) observeModel(u ctxUsage, now time.Time) {
	asked := g.Round
	g.Round = time.Time{}
	model, want := guardModel(u.ServedModel), guardModel(g.Target.Model)
	if model == "" || want == "" || u.servedAt.Before(asked) || u.servedAt.After(now) ||
		now.Sub(u.servedAt) > 120*time.Second || !u.servedAt.After(g.ObservedAt) {
		g.TaintSince = time.Time{}
		return
	}
	previous := g.ObservedModel
	g.ObservedModel, g.ObservedAt = model, u.servedAt
	if model == want || (slices.Contains([]string{"opus", "sonnet", "haiku"}, want) && strings.HasPrefix(model, want+"-")) {
		g.TaintSince = time.Time{}
		if g.CircuitState == "half_open" {
			g.CircuitState = "closed"
		}
	} else if previous == model && !g.TaintSince.IsZero() && now.Sub(g.TaintSince) <= 120*time.Second {
		g.Reason, g.SignalAt = "model_mismatch", u.servedAt
	} else {
		g.Warning, g.TaintSince = "model_drift", u.servedAt
	}
}

func (g *routerGuardianState) canSwitch(now time.Time) bool {
	g.SwitchTimes = recentGuardTimes(g.SwitchTimes, now, 24*time.Hour)
	hourly := 0
	for _, at := range g.SwitchTimes {
		if now.Sub(at) < 5*time.Minute {
			return false
		}
		if now.Sub(at) < time.Hour {
			hourly++
		}
	}
	return hourly < 2 && len(g.SwitchTimes) < 4
}

func (sp *Super) checkRouterGuard(ctx context.Context, a liveAgent, now time.Time) bool {
	sp.mu.Lock()
	g := sp.guardianLocked()
	if g == nil || sp.routerLaunching || sp.routerDeliveryBlockedLocked() || sp.hubUpdating ||
		sp.herdrWasDown || sp.st.Settings.Paused || len(sp.routerPendingAck) > 0 {
		sp.mu.Unlock()
		return false
	}
	id := g.Target
	cfg := *sp.st.Settings.RouterGuard
	if g.CircuitState == "open" && now.Sub(g.CircuitOpenedAt) >= 5*time.Minute {
		g.CircuitState = "half_open"
		sp.saveGuardianLocked()
	}
	if fb := sp.routerFallbackLocked(); fb != nil && fb.Active {
		sp.mu.Unlock()
		return false
	}
	down := a.Pane == "" && len(g.BridgeFailTimes) >= 2
	if id.Pane == "" || id.Session == "" || (!down && (a.Pane != id.Pane || a.Session != id.Session)) ||
		!sameRouterTarget(id.Kind, id.Model, sp.st.Settings.RouterKind, sp.st.Settings.RouterModel) {
		sp.mu.Unlock()
		return false
	}
	if !g.Round.IsZero() {
		g.observeModel(sp.routerUsage, now)
		sp.saveGuardianLocked()
	}
	budget := time.Duration(cmp.Or(cfg.WaitBudgetSec, 60)-15) * time.Second
	if asked := g.WaitingSince; !asked.IsZero() && now.Sub(asked) >= budget && g.CircuitState != "open" &&
		len(g.Rate429Times) > 0 && slices.Contains(sp.routerTurnTriggers, g.Trigger) && !sp.hasCollieReplySinceLocked(asked) {
		last := g.Rate429Times[len(g.Rate429Times)-1]
		if !last.Before(asked) && now.Sub(last) <= time.Minute {
			g.open("rate_limit", now)
			sp.saveGuardianLocked()
		}
	}
	if sp.routerAskedChat && !sp.routerAskedAt.IsZero() && now.Sub(sp.routerAskedAt) > time.Minute &&
		!sp.hasCollieReplySinceLocked(sp.routerAskedAt) && g.Warning != "waiting" {
		g.Warning = "waiting"
		sp.saveGuardianLocked()
	}
	reason := g.Reason
	ready := reason != "" && cfg.AutoSwitch && !g.AutoSwitchPaused && now.Sub(g.SignalAt) >= 0 && now.Sub(g.SignalAt) <= 120*time.Second && g.canSwitch(now)
	if a.Status == "working" || (reason == "rate_limit" && sp.hasCollieReplySinceLocked(g.WaitingSince)) {
		ready = false
	}
	sp.mu.Unlock()
	return ready && sp.activateTemporaryFallback(ctx, id, reason, now)
}

// Check only the local quota snapshot. Never refresh providers on a tick.
func (sp *Super) guardHealthy(kind, model string, excluded map[string]bool, now time.Time) bool {
	if sp.s == nil || sp.s.quota == nil || kind == "" {
		return false
	}
	canon, _, ok := sp.s.isRouterEngineInstalled(kind)
	if !ok {
		return false
	}
	snap, ok := sp.s.quota.CachedSnapshot()
	ag := matchQuotaAgent(snap.Agents, canon)
	if !ok || !isQuotaAgentFresh(snap, ag, now) {
		return false
	}
	stamp, err := time.Parse(time.RFC3339Nano, firstNonEmpty(ag.UpdatedAt, snap.UpdatedAt))
	if err != nil || stamp.After(now) {
		return false
	}
	// Multiple plugin aliases may refer to one provider account.
	for key := range excluded {
		source, from := parseRouterTargetKey(key)
		if source != canon && ag == matchQuotaAgent(snap.Agents, source) && sameQuotaPool(snap, true, canon, from, "", model, "", now) {
			return false
		}
	}
	pools, bases := deriveExhaustedQuotaSets(excluded, snap, true, nil, now)
	pool, pct, _ := resolveModelQuotaPool(snap, true, canon, model, "", now)
	return pct >= quotaCrossPoolHealthyFloor && !pools[pool] && !bases[canon+"|"+normalizeModelBaseKey(model)]
}

func (g *routerGuardianState) backoff(now time.Time, double bool) time.Duration {
	day := now.Format(time.DateOnly)
	if g.BackoffDay != day || g.Backoff == 0 {
		g.BackoffDay, g.Backoff = day, 1
	} else if double {
		g.Backoff = min(g.Backoff*2, 4)
	}
	return time.Duration(g.Backoff)
}

func (sp *Super) runPrimaryRecoveryProbe(ctx context.Context, a liveAgent, now time.Time) {
	sp.mu.Lock()
	g := sp.guardianLocked()
	fb := sp.routerFallbackLocked()
	if g == nil || !sp.st.Settings.RouterGuard.AutoRestore || g.AutoSwitchPaused || fb == nil || !fb.Active ||
		sp.st.Settings.Paused || sp.hubUpdating || sp.handoverBusyLocked() || sp.dream != nil || sp.herdrWasDown {
		sp.mu.Unlock()
		return
	}
	cfg := *sp.st.Settings.RouterGuard
	dwell := time.Duration(cmp.Or(cfg.MinDwellSec, 1800)) * time.Second
	// A successful sample expires after 15 minutes, even at maximum dwell.
	interval := min(6*time.Minute*g.backoff(now, false), 12*time.Minute)
	if now.Before(fb.CooldownUntil) || now.Before(g.DwellUntil) || now.Sub(fb.ActivatedAt) < dwell || now.Sub(g.LastProbeAt) < interval {
		sp.mu.Unlock()
		return
	}
	id := g.Target
	kind, model := sp.st.Settings.RouterKind, sp.st.Settings.RouterModel
	sp.mu.Unlock()
	healthy := sp.guardHealthy(kind, model, nil, now)
	sp.mu.Lock()
	if fb != sp.routerFallbackLocked() || id != sp.guardTargetLocked() || g.AutoSwitchPaused || sp.guardianLocked() != g ||
		!sp.st.Settings.RouterGuard.AutoRestore || !sameRouterTarget(kind, model, sp.st.Settings.RouterKind, sp.st.Settings.RouterModel) || now.Sub(g.LastProbeAt) < interval {
		sp.mu.Unlock()
		return
	}
	if now.Sub(g.LastProbeAt) > 15*time.Minute {
		g.StableCount = 0
	}
	g.LastProbeAt = now
	if !healthy || (g.CircuitState != "closed" && (g.CircuitState != "half_open" || now.Sub(g.CircuitOpenedAt) < 30*time.Minute)) {
		g.StableCount = 0
		g.backoff(now, true)
	} else {
		g.StableCount++
	}
	restore := g.StableCount >= cmp.Or(cfg.RecoveryProbes, 5) && a.Status == "idle" && a.Pane != "" && a.Session != "" &&
		a.Pane == id.Pane && a.Session == id.Session && sameRouterTarget(id.Kind, id.Model, fb.ToKind, fb.ToModel) &&
		sp.routerAskedAt.IsZero() && !sp.routerHandoverBlockedLocked() && !sp.hasQueuedRouterChatLocked() && len(sp.pendingLocked(now)) == 0
	sp.saveGuardianLocked()
	sp.mu.Unlock()
	if restore {
		if _, _, mode, err := sp.RestorePrimaryRouter(ctx); err == nil && mode != "noop" {
			sp.mu.Lock()
			g.ReturnedAt, g.StableCount = now, 0
			sp.saveGuardianLocked()
			sp.mu.Unlock()
		}
	}
}
