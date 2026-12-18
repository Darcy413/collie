package collie

import (
	"context"
	"encoding/json"
	"log"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	kvRouterGuardianKey = "router_guardian"
	guardWaitBudget     = time.Minute
	guardMinDwell       = 30 * time.Minute
	guardRateCount      = 3
	guardRateWindow     = time.Minute
	guardRecoveryProbes = 5
)

// RouterGuardConfig is opt-in. Observation, failover and recovery can be enabled separately.
type RouterGuardConfig struct {
	Enabled     bool `json:"enabled"`
	AutoSwitch  bool `json:"auto_switch"`
	AutoRestore bool `json:"auto_restore"`
}

type guardTarget struct {
	Pane, Session, Kind, Model string
	Generation                 uint64
}

type guardEvidence struct {
	Target                                                guardTarget
	Rate429Times, BridgeFailTimes, EmptySettleTimes       []time.Time
	WaitingSince, Round, ObservedAt, TaintSince, SignalAt time.Time
	Trigger, ObservedModel, Reason                        string
	ChainExhausted                                        bool
}

type routerGuardianState struct {
	guardEvidence
	AutoSwitchPaused bool        `json:"auto_switch_paused,omitempty"`
	ProbeBackoff     bool        `json:"probe_backoff,omitempty"`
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
		sp.st.guardian = &routerGuardianState{}
		if raw := sp.st.routerKV[kvRouterGuardianKey]; raw != "" && (json.Unmarshal([]byte(raw), &sp.st.guardian) != nil || sp.st.guardian == nil) {
			log.Printf("router_guardian: invalid state, resetting with automatic switching paused")
			sp.st.guardian = &routerGuardianState{AutoSwitchPaused: true}
			sp.saveGuardianLocked()
		}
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
	guardRate   = regexp.MustCompile(`(?i)\b(?:api error:\s*|http(?:\s+error)?\s+|status(?:\s+code)?[\s:=]+)429\b|\b429\s+too\s+many\s+requests\b|\brate[_ -]limit(?:ed|ing|_error)?\b`)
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
	g.CircuitOpenedAt, g.Reason, g.SignalAt = now, reason, now
}

func (g *routerGuardianState) halfOpen(now time.Time) bool {
	return !g.CircuitOpenedAt.IsZero() && now.Sub(g.CircuitOpenedAt) >= 5*time.Minute
}

func (sp *Super) guardTurnLocked(id guardTarget, asked time.Time, msg string, unanswered []string, replied bool) {
	g, fb := sp.guardianLocked(), sp.routerFallbackLocked()
	if g == nil || (fb != nil && fb.Active) || g.Target != id || id.Pane == "" || id.Session == "" || sp.routerNudged ||
		sp.herdrWasDown || sp.dream != nil || sp.hubUpdating || sp.handoverBusyLocked() {
		return
	}
	now := sp.now()
	defer sp.saveGuardianLocked()
	if replied && msg == "" {
		g.Reason, g.Round, g.WaitingSince = "", asked, time.Time{}
		return
	}
	rate, bridge := guardRate.MatchString(msg), guardBridge.MatchString(msg)
	if (!g.CircuitOpenedAt.IsZero() && !g.halfOpen(now)) || (!rate && !bridge && classifyRouterTurnError(msg) == routerErrQuickTransient) {
		return
	}
	if len(unanswered) > 0 && (rate || bridge || msg == "") {
		if g.Trigger == unanswered[0] {
			return
		}
		g.Trigger, g.WaitingSince = unanswered[0], time.Time{}
	}
	trip := g.halfOpen(now) && msg != ""
	switch {
	case rate:
		if !replied && len(unanswered) > 0 {
			g.WaitingSince = asked
		}
		g.Rate429Times = append(recentGuardTimes(g.Rate429Times, now, guardRateWindow), now)
		trip = trip || len(g.Rate429Times) >= guardRateCount
	case bridge:
		g.BridgeFailTimes = append(recentGuardTimes(g.BridgeFailTimes, now, 15*time.Minute), now)
		trip = trip || len(g.BridgeFailTimes) >= 2
	case msg == "" && !replied && len(unanswered) > 0 && now.Sub(asked) < 45*time.Second:
		g.EmptySettleTimes = append(recentGuardTimes(g.EmptySettleTimes, now, 10*time.Minute), now)
		trip = trip || g.halfOpen(now) || len(g.EmptySettleTimes) >= 2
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
	if model != "" && want != "" {
		if u.servedAt.Before(asked) || u.servedAt.After(now) || now.Sub(u.servedAt) > 120*time.Second || !u.servedAt.After(g.ObservedAt) {
			return
		}
		previous := g.ObservedModel
		g.ObservedModel, g.ObservedAt = model, u.servedAt
		if model != want && !(slices.Contains([]string{"opus", "sonnet", "haiku"}, want) && strings.HasPrefix(model, want+"-")) {
			if g.TaintSince.IsZero() {
				g.TaintSince = u.servedAt
			} else if previous == model {
				g.Reason, g.SignalAt = "model_mismatch", u.servedAt
			}
			return
		}
		g.TaintSince = time.Time{}
	}
	// A successful trial also counts on engines without model metadata.
	if g.halfOpen(now) {
		g.CircuitOpenedAt, g.BridgeFailTimes, g.EmptySettleTimes = time.Time{}, nil, nil
	}
}

// Defer memory writes while a settled reply is awaiting inspection or tainted.
func (sp *Super) guardHoldLocked() bool {
	g := sp.guardianLocked()
	return g != nil && sp.st.Settings.RouterGuard.AutoSwitch && !g.AutoSwitchPaused && (!g.Round.IsZero() || !g.TaintSince.IsZero())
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
	g, fb := sp.guardianLocked(), sp.routerFallbackLocked()
	if g == nil || (fb != nil && fb.Active) || sp.routerLaunching || sp.routerDeliveryBlockedLocked() || sp.hubUpdating ||
		sp.herdrWasDown || sp.st.Settings.Paused || len(sp.routerPendingAck) > 0 {
		sp.mu.Unlock()
		return false
	}
	id := g.Target
	down := a.Pane == "" && len(g.BridgeFailTimes) >= 2
	if id.Pane == "" || id.Session == "" || (!down && (a.Pane != id.Pane || a.Session != id.Session)) ||
		!sameRouterTarget(id.Kind, id.Model, sp.st.Settings.RouterKind, sp.st.Settings.RouterModel) {
		sp.mu.Unlock()
		return false
	}
	if asked := g.WaitingSince; !asked.IsZero() && now.Sub(asked) >= guardWaitBudget-15*time.Second && (g.CircuitOpenedAt.IsZero() || g.halfOpen(now)) &&
		len(g.Rate429Times) > 0 && slices.Contains(sp.routerTurnTriggers, g.Trigger) && !sp.hasCollieReplySinceLocked(asked) {
		last := g.Rate429Times[len(g.Rate429Times)-1]
		if !last.Before(asked) && now.Sub(last) <= guardRateWindow {
			g.open("rate_limit", now)
			sp.saveGuardianLocked()
		}
	}
	reason, age := g.Reason, now.Sub(g.SignalAt)
	ready := reason != "" && sp.st.Settings.RouterGuard.AutoSwitch && !g.AutoSwitchPaused && age >= 0 && age <= 120*time.Second &&
		a.Status != "working" && (reason != "rate_limit" || !sp.hasCollieReplySinceLocked(g.WaitingSince)) && g.canSwitch(now)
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
	g, fb := sp.guardianLocked(), sp.routerFallbackLocked()
	if g == nil || !sp.st.Settings.RouterGuard.AutoRestore || g.AutoSwitchPaused || fb == nil || !fb.Active ||
		sp.st.Settings.Paused || sp.hubUpdating || sp.handoverBusyLocked() || sp.dream != nil || sp.herdrWasDown {
		sp.mu.Unlock()
		return
	}
	interval := 6 * time.Minute
	if g.ProbeBackoff {
		interval *= 2
	}
	if now.Before(fb.CooldownUntil) || now.Before(g.DwellUntil) || now.Sub(fb.ActivatedAt) < guardMinDwell || now.Sub(g.LastProbeAt) < interval {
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
	if !healthy || (!g.CircuitOpenedAt.IsZero() && now.Sub(g.CircuitOpenedAt) < guardMinDwell) {
		g.StableCount, g.ProbeBackoff = 0, true
	} else {
		g.StableCount++
	}
	restore := g.StableCount >= guardRecoveryProbes && a.Status == "idle" && a.Pane != "" && a.Session != "" &&
		a.Pane == id.Pane && a.Session == id.Session && sameRouterTarget(id.Kind, id.Model, fb.ToKind, fb.ToModel) &&
		sp.routerAskedAt.IsZero() && !sp.routerHandoverBlockedLocked() && !sp.hasQueuedRouterChatLocked() && len(sp.pendingLocked(now)) == 0
	sp.saveGuardianLocked()
	sp.mu.Unlock()
	if restore {
		if _, _, mode, err := sp.RestorePrimaryRouter(ctx); err == nil && mode != "noop" {
			sp.mu.Lock()
			if sp.st.guardian == g {
				g.ReturnedAt, g.StableCount = now, 0
				sp.saveGuardianLocked()
			}
			sp.mu.Unlock()
		}
	}
}
