package collie

import (
	"slices"
	"strings"
	"time"
)

// Quota display references index the pools and windows in the same response.
// Windows are ordered by severity so a client can skip a window after reset.
type quotaWindowRef struct {
	Pool   int `json:"pool"`
	Window int `json:"window"`
}

type quotaModelDisplay struct {
	Windows []quotaWindowRef `json:"windows"`
	Scoped  bool             `json:"scoped,omitempty"`
}

type quotaAgentDisplay struct {
	Default     []quotaWindowRef             `json:"default,omitempty"`
	ModelScoped bool                         `json:"model_scoped,omitempty"`
	Models      map[string]quotaModelDisplay `json:"models,omitempty"`
}

type quotaWorkerDisplay struct {
	Kind string `json:"kind"`
	quotaWindowRef
	WindowScoped bool `json:"window_scoped,omitempty"`
}

func quotaDisplayWindows(entries []quotaPoolEntry) []quotaWindowRef {
	ordered := slices.Clone(entries)
	slices.SortFunc(ordered, func(a, b quotaPoolEntry) int {
		if quotaEntryMoreSevere(a, b) {
			return -1
		}
		if quotaEntryMoreSevere(b, a) {
			return 1
		}
		return 0
	})
	var refs []quotaWindowRef
	for _, entry := range ordered {
		refs = append(refs, quotaWindowRef{Pool: entry.poolIdx, Window: entry.winIdx})
	}
	return refs
}

func defaultQuotaDisplayEntries(entries []quotaPoolEntry) []quotaPoolEntry {
	unscoped := unscopedQuotaEntries(entries)
	if len(unscoped) == 0 || !slices.ContainsFunc(entries, func(e quotaPoolEntry) bool { return e.poolIsScoped }) {
		return entries
	}
	// An account window is the default when separate model pools exist.
	// Keep exhausted windows visible in the agent-wide summary.
	for _, entry := range entries {
		if entry.over && len(entry.allScopes) > 0 {
			unscoped = append(unscoped, entry)
		}
	}
	return unscoped
}

func resolveWorkerQuotaEntry(ag *AgentQuota, entries []quotaPoolEntry, model string) *quotaPoolEntry {
	if best, _ := bindingQuotaEntry(entries, model, ""); best != nil {
		return best
	}
	if len(entries) == 0 {
		return nil
	}
	if strings.TrimSpace(model) != "" {
		if entries[0].poolIdx == entries[len(entries)-1].poolIdx {
			return bestQuotaEntry(entries)
		}
		return nil
	}

	// With no explicit model, prefer a healthy in-use pool over an idle or
	// exhausted sibling. Each pool is represented by its binding window.
	var best *quotaPoolEntry
	for len(entries) > 0 {
		end := 1
		for end < len(entries) && entries[end].poolIdx == entries[0].poolIdx {
			end++
		}
		candidate := bestQuotaEntry(entries[:end])
		if best == nil || preferDefaultWorkerPool(ag, *candidate, *best) {
			best = candidate
		}
		entries = entries[end:]
	}
	return best
}

func preferDefaultWorkerPool(ag *AgentQuota, a, b quotaPoolEntry) bool {
	aHealthy, bHealthy := a.effectivePct > 0, b.effectivePct > 0
	if aHealthy != bHealthy {
		return aHealthy
	}
	aUsed := aHealthy && a.effectivePct < 100 && !ag.Pools[a.poolIdx].CompactFull
	bUsed := bHealthy && b.effectivePct < 100 && !ag.Pools[b.poolIdx].CompactFull
	if aUsed != bUsed {
		return aUsed
	}
	return aUsed && a.effectivePct < b.effectivePct
}

func projectQuotaDisplay(snap *QuotaSnapshot, now time.Time, models []string) {
	if len(snap.Machines) == 0 {
		projectMachineQuotaDisplay(snap.Agents, snap.RecentWorkerUsage, "", now, models)
		return
	}
	for _, machine := range snap.Machines {
		if machine.Online {
			projectMachineQuotaDisplay(machine.Agents, snap.RecentWorkerUsage, machine.Machine, now, models)
		}
	}
}

func projectMachineQuotaDisplay(agents []AgentQuota, usage []QuotaWorkerUsage, machine string, now time.Time, models []string) {
	byAgent := make(map[*AgentQuota][]quotaPoolEntry, len(agents))
	for i := range agents {
		ag := &agents[i]
		entries := activeQuotaEntries(ag, now)
		if len(entries) == 0 {
			ag.Display = nil
			continue
		}
		byAgent[ag] = entries
		display := &quotaAgentDisplay{
			Default:     quotaDisplayWindows(defaultQuotaDisplayEntries(entries)),
			ModelScoped: slices.ContainsFunc(entries, func(e quotaPoolEntry) bool { return len(e.allScopes) > 0 }),
		}
		if display.ModelScoped && len(models) > 0 {
			display.Models = make(map[string]quotaModelDisplay, len(models))
			unmatched := display.Default
			if unscoped := unscopedQuotaEntries(entries); len(unscoped) > 0 {
				unmatched = quotaDisplayWindows(unscoped)
			}
			for _, model := range models {
				matched := matchingQuotaEntries(entries, model, "")
				selection := quotaModelDisplay{Windows: unmatched}
				if len(matched) > 0 {
					selection = quotaModelDisplay{Windows: quotaDisplayWindows(matched), Scoped: true}
				}
				display.Models[model] = selection
			}
		}
		ag.Display = display
	}
	for i := range usage {
		u := &usage[i]
		if u.Machine != machine {
			continue
		}
		ag := matchQuotaAgent(agents, u.QuotaKind)
		if ag == nil {
			ag = matchQuotaAgent(agents, u.Kind)
		}
		if ag == nil {
			continue
		}
		if selected := resolveWorkerQuotaEntry(ag, byAgent[ag], u.Model); selected != nil {
			u.Display = &quotaWorkerDisplay{
				Kind:           ag.Kind,
				quotaWindowRef: quotaWindowRef{Pool: selected.poolIdx, Window: selected.winIdx},
				WindowScoped:   selected.winIsScoped,
			}
		}
	}
}

func quotaTriggerLevel(min int, over bool) string {
	if over || min <= 0 {
		return "exhausted"
	}
	if min < 20 {
		return "low"
	}
	return "normal"
}

func projectQuotaTrigger(snap *QuotaSnapshot, now time.Time, kind, model string, directOnly bool) *QuotaTriggerSummary {
	if snap == nil {
		return nil
	}
	type grp struct {
		machine string
		local   bool
		online  bool
		agents  []AgentQuota
	}
	var groups []grp
	if len(snap.Machines) > 0 {
		for _, m := range snap.Machines {
			groups = append(groups, grp{machine: m.Machine, local: m.Local || m.Machine == "", online: m.Online, agents: m.Agents})
		}
	} else {
		groups = []grp{{local: true, online: true, agents: snap.Agents}}
	}
	winOf := func(ag *AgentQuota, ref quotaWindowRef) (int, bool, bool, bool) {
		if ag == nil || ref.Pool < 0 || ref.Pool >= len(ag.Pools) {
			return 0, false, false, false
		}
		ws := ag.Pools[ref.Pool].Windows
		if ref.Window < 0 || ref.Window >= len(ws) {
			return 0, false, false, false
		}
		w := ws[ref.Window]
		if w.ResetsAt != nil && *w.ResetsAt != "" {
			if t, err := time.Parse(time.RFC3339, *w.ResetsAt); err == nil && !t.After(now) {
				return 0, false, false, false
			}
		}
		over := w.Over || w.RemainingPct <= 0
		pct := w.RemainingPct
		if over || pct < 0 {
			pct = 0
		} else if pct > 100 {
			pct = 100
		}
		return pct, over, w.Enforcing, true
	}
	agSel := func(ag *AgentQuota, mod string) (int, bool, bool, string, bool) {
		if ag == nil || ag.Status != "ok" {
			return 0, false, false, "", false
		}
		if ag.Display != nil {
			need := mod != "" && ag.Display.ModelScoped
			var refs []quotaWindowRef
			scope := "agent"
			if need {
				ms, ok := ag.Display.Models[mod]
				if !ok {
					return 0, false, false, "", false
				}
				refs = ms.Windows
				if ms.Scoped {
					scope = "model"
				}
			} else {
				refs = ag.Display.Default
			}
			for _, ref := range refs {
				if pct, over, enf, ok := winOf(ag, ref); ok {
					return pct, over, enf, scope, true
				}
			}
			return 0, false, false, "", false
		}
		if entries := activeQuotaEntries(ag, now); len(entries) > 0 {
			best := bestQuotaEntry(entries)
			if best != nil {
				return best.effectivePct, best.over, best.enforcing, "agent", true
			}
		}
		return 0, false, false, "", false
	}
	kind = normalizeQuotaKind(kind)
	model = strings.TrimSpace(model)
	if kind != "" {
		var localGrp *grp
		for i := range groups {
			if groups[i].local {
				localGrp = &groups[i]
				break
			}
		}
		if localGrp == nil && len(groups) > 0 {
			localGrp = &groups[0]
		}
		if localGrp != nil {
			ag := matchQuotaAgent(localGrp.agents, kind)
			if pct, over, _, scope, ok := agSel(ag, model); ok {
				return &QuotaTriggerSummary{Min: pct, Over: over, Level: quotaTriggerLevel(pct, over), Kind: ag.Kind, Scope: scope}
			}
		}
		if directOnly {
			return nil
		}
		// Fallback 1: most frequent healthy recent worker pool.
		var bestW *QuotaTriggerSummary
		bestCnt, bestLocal := -1, false
		var bestAt time.Time
		for _, u := range snap.RecentWorkerUsage {
			if u.Display == nil || u.Count <= 0 {
				continue
			}
			var lu time.Time
			if u.LastUsedAt != "" {
				if t, err := time.Parse(time.RFC3339, u.LastUsedAt); err == nil {
					if now.Sub(t) > quotaRecentWorkerWindow {
						continue
					}
					lu = t
				}
			}
			var uGrp *grp
			for i := range groups {
				if groups[i].online && ((u.Machine != "" && groups[i].machine == u.Machine) || (u.Machine == "" && groups[i].local)) {
					uGrp = &groups[i]
					break
				}
			}
			if uGrp == nil {
				continue
			}
			var uAg *AgentQuota
			for i := range uGrp.agents {
				if uGrp.agents[i].Status == "ok" && uGrp.agents[i].Kind == u.Display.Kind {
					uAg = &uGrp.agents[i]
					break
				}
			}
			pct, over, _, ok := winOf(uAg, u.Display.quotaWindowRef)
			if !ok || over || pct <= 0 {
				continue
			}
			better := bestW == nil || u.Count > bestCnt ||
				(u.Count == bestCnt && (lu.After(bestAt) ||
					(lu.Equal(bestAt) && ((uGrp.local && !bestLocal) || (uGrp.local == bestLocal && pct > bestW.Min)))))
			if better {
				bestW = &QuotaTriggerSummary{Min: pct, Level: quotaTriggerLevel(pct, false), Kind: uAg.Kind, Scope: "fallback", Fallback: true}
				bestCnt, bestAt, bestLocal = u.Count, lu, uGrp.local
			}
		}
		if bestW != nil {
			return bestW
		}
		// Fallback 2: healthiest available engine across machines.
		var fb *QuotaTriggerSummary
		fbLocal := false
		for _, g := range groups {
			for i := range g.agents {
				pct, over, _, _, ok := agSel(&g.agents[i], "")
				if !ok {
					continue
				}
				candAvail := !over && pct > 0
				bestAvail := fb != nil && !fb.Over && fb.Min > 0
				better := fb == nil
				if !better {
					if candAvail != bestAvail {
						better = candAvail
					} else if g.local != fbLocal {
						better = g.local
					} else {
						better = pct > fb.Min
					}
				}
				if better {
					fb = &QuotaTriggerSummary{Min: pct, Over: over, Level: quotaTriggerLevel(pct, over), Kind: g.agents[i].Kind, Scope: "fallback", Fallback: true}
					fbLocal = g.local
				}
			}
		}
		return fb
	}
	if directOnly {
		return nil
	}
	var best *QuotaTriggerSummary
	bestEnf := false
	for _, g := range groups {
		for i := range g.agents {
			pct, over, enf, _, ok := agSel(&g.agents[i], "")
			if !ok {
				continue
			}
			if best == nil || pct < best.Min || (pct == best.Min && ((over && !best.Over) || (enf && !bestEnf))) {
				best = &QuotaTriggerSummary{Min: pct, Over: over, Level: quotaTriggerLevel(pct, over), Kind: g.agents[i].Kind, Scope: "all"}
				bestEnf = enf
			}
		}
	}
	return best
}
