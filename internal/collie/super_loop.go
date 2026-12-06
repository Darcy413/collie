package collie

import (
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// ---------------------------------------------------------------- run loop

func (sp *Super) Run(ctx context.Context) {
	// A new build may change the router's instructions: the next session
	// (a handover, a dream, a restart) reads them fresh.
	if err := sp.writeRouterFiles(); err != nil {
		log.Printf("router files: %v", err)
	}
	sp.recoverActiveDream(ctx)
	sp.recoverStartingWorkers(ctx)
	if sp.integrations != nil {
		sp.integrations.Start(ctx)
	}
	if sp.peers != nil {
		sp.peers.Start(ctx)
	}
	if sp.plugins != nil {
		sp.plugins.StartWarmup(ctx)
	}
	tick := time.NewTicker(1500 * time.Millisecond)
	defer tick.Stop()
	save := time.NewTicker(2 * time.Second)
	defer save.Stop()
	walTick := time.NewTicker(walPassiveInterval)
	defer walTick.Stop()
	runTick := func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("super tick panic: %v", r)
			}
		}()
		sp.tick(ctx)
	}
	for {
		select {
		case <-ctx.Done():
			sp.stopRouterDebounceTimer()
			sp.cancelAllWorkerRetries()
			sp.cancelRouterRetry()
			// Abort a running index backfill so shutdown never waits on it and a
			// half-built index is never marked complete.
			sp.stopSearchBackfill()
			if sp.feishuOnboard != nil {
				sp.feishuOnboard.Close()
			}
			if sp.integrations != nil {
				sp.integrations.Stop(3 * time.Second)
			}
			if sp.peers != nil {
				sp.peers.Stop(3 * time.Second)
			}
			if sp.plugins != nil {
				sp.plugins.Stop(2 * time.Second)
			}
			sp.flush()
			if sp.db != nil {
				_, _ = walCheckpoint(sp.db, "TRUNCATE")
			}
			return
		case <-save.C:
			sp.flush()
			sp.sendNotifications()
		case <-walTick.C:
			sp.maybeCheckpointWAL(sp.now())
		case <-sp.routerWakeCh:
			runTick()
		case <-tick.C:
			runTick()
		}
	}
}

const (
	workerStartGrace    = 8 * time.Second
	workerMissThreshold = 3
)

type liveAgent struct {
	Name          string
	Pane          string
	Status        string
	Ready         bool
	Kind          string
	Session       string
	TerminalTitle string
	LaunchPending bool
}

var uuidRe = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// sessionID is what an agent's conversation is resumed by. herdr gives some
// (Codex) as the path of their log, whose name ends in the id.
func sessionID(kind, value string) string {
	if kind != "path" {
		return value
	}
	ids := uuidRe.FindAllString(filepath.Base(value), -1)
	if len(ids) == 0 {
		return ""
	}
	return ids[len(ids)-1]
}

func (sp *Super) liveAgents(ctx context.Context) (map[string]liveAgent, bool) {
	live, _, ok := sp.liveAgentsWithStatus(ctx)
	return live, ok
}

func (sp *Super) liveAgentsWithStatus(ctx context.Context) (map[string]liveAgent, map[string]bool, bool) {
	live, _, answered, ok := sp.liveSnapshot(ctx)
	return live, answered, ok
}

func (sp *Super) liveSnapshot(ctx context.Context) (map[string]liveAgent, map[string]liveAgent, map[string]bool, bool) {
	live, byPane, _, answered, ok := sp.liveSnapshotWithRouters(ctx)
	return live, byPane, answered, ok
}

func (sp *Super) liveSnapshotWithRouters(ctx context.Context) (map[string]liveAgent, map[string]liveAgent, []liveAgent, map[string]bool, bool) {
	if sp.s == nil || sp.s.herdr == nil {
		return nil, nil, nil, nil, false
	}
	list, answered, err := sp.s.herdr.AgentsWithStatus(ctx)
	if err != nil {
		return nil, nil, nil, answered, false
	}
	m, byPane, routerCandidates := sp.liveAgentsFromList(ctx, list)
	return m, byPane, routerCandidates, answered, true
}

func (sp *Super) liveAgentsFromList(ctx context.Context, list []Agent) (map[string]liveAgent, map[string]liveAgent, []liveAgent) {
	sp.s.recordLiveHerdrSessions(list)
	m := map[string]liveAgent{}
	byPane := map[string]liveAgent{}
	var routerCandidates []liveAgent
	var byMachine map[string]map[string]paneSession
	for _, a := range list {
		name := ""
		if a.Name != nil {
			name = *a.Name
		}
		la := liveAgent{
			Name:          name,
			Pane:          a.PaneID,
			Status:        a.AgentStatus,
			Ready:         a.Ready,
			Kind:          deref(a.Agent),
			TerminalTitle: a.TerminalTitle,
			LaunchPending: a.LaunchPending,
		}
		if a.Session != nil {
			la.Session = sessionID(a.Session.Kind, a.Session.Value)
		}
		if name == "" {
			if a.PaneID != "" {
				byPane[a.PaneID] = la
			}
			continue
		}
		// Router and Dream are strictly Hub-local system sessions: ignore
		// any same-named leftover pane on remote nodes.
		if isHubSystemName(name) && !isHubLocalPane(a.PaneID) {
			continue
		}
		isBridgeOrPlugin := isBridgeKind(la.Kind) || (la.Kind != "" && la.Kind != "claude" && la.Kind != "codex" && la.Kind != "agy" && la.Kind != "antigravity")
		if la.Session == "" && la.Kind == "claude" {
			local, machine := split(a.PaneID)
			if machine == "" {
				if p, _ := sp.s.findTranscript("claude", "", "", local, deref(a.Cwd)); p != "" {
					la.Session = claudeSessionID(p)
				}
			} else {
				if byMachine == nil {
					byMachine = map[string]map[string]paneSession{}
				}
				ts, ok := byMachine[machine]
				if !ok {
					ts = sp.s.titlesFor(machine, ctx)
					byMachine[machine] = ts
				}
				if ps := ts[local]; ps.Session != "" {
					la.Session = ps.Session
				}
			}
		} else if la.Session == "" && (la.Kind == "codex" || la.Kind == "agy" || la.Kind == "antigravity" || isBridgeOrPlugin) {
			local, machine := split(a.PaneID)
			if byMachine == nil {
				byMachine = map[string]map[string]paneSession{}
			}
			ts, ok := byMachine[machine]
			if !ok {
				ts = sp.s.titlesFor(machine, ctx)
				byMachine[machine] = ts
			}
			if ps := ts[local]; ps.Session != "" {
				la.Session = ps.Session
			} else if machine == "" && la.Kind == "codex" {
				if p, _ := sp.s.findTranscript("codex", "", "", local, deref(a.Cwd)); p != "" {
					la.Session = codexSessionID(p)
				}
			} else if machine == "" && isBridgeOrPlugin {
				if meta, ok := readACPPaneMeta(sp.s.bridgeTranscriptDir(la.Kind), local); ok {
					la.Session = meta.SessionID
				}
			}
		}
		if name == routerName {
			routerCandidates = append(routerCandidates, la)
		} else {
			m[name] = la
		}
		if a.PaneID != "" {
			byPane[a.PaneID] = la
		}
	}
	if len(routerCandidates) == 1 {
		m[routerName] = routerCandidates[0]
	} else if len(routerCandidates) > 1 {
		winner, _ := sp.partitionRouterCandidates(routerCandidates)
		if winner.Pane != "" {
			m[routerName] = winner
			sp.s.herdr.Remember(winner.Pane, routerName)
		}
	}
	return m, byPane, routerCandidates
}

// partitionRouterCandidates selects the canonical router winner among multiple
// local router panes, demoting already-handed-over and stale handover panes so
// duplicate router panes never hijack routing. Must be called WITHOUT sp.mu.
func (sp *Super) partitionRouterCandidates(candidates []liveAgent) (winner liveAgent, obsolete []liveAgent) {
	if len(candidates) == 0 {
		return liveAgent{}, nil
	}
	ended := make([]bool, len(candidates))
	for i, c := range candidates {
		if c.Session != "" && sp.isEndedRouterSession(c.Kind, c.Session) {
			ended[i] = true
		}
	}

	sp.mu.Lock()
	var hCopy *handover
	if sp.handover != nil {
		cp := *sp.handover
		hCopy = &cp
	}
	var canonCopy *routerCanonicalState
	if c := sp.routerCanonicalLocked(); c != nil {
		cp := *c
		canonCopy = &cp
	}
	verified := make(map[string]bool, len(sp.bypassVerified))
	for k, v := range sp.bypassVerified {
		verified[k] = v
	}
	sp.mu.Unlock()

	if hCopy == nil {
		if hm, ok := sp.loadActiveHandover(); ok {
			hCopy = &handover{
				at:      hm.At,
				kind:    hm.Kind,
				session: hm.Session,
				pane:    hm.Pane,
				pct:     hm.Pct,
				worked:  hm.Worked,
			}
		}
	}

	bestIdx := -1
	bestScore := -1
	for i, c := range candidates {
		if ended[i] {
			continue
		}
		score := 1000
		if hCopy == nil || !hCopy.matchesPaneOrSession(c.Pane, c.Kind, c.Session) {
			score += 500
		}
		if canonCopy != nil {
			if canonCopy.PaneID != "" && c.Pane == canonCopy.PaneID {
				score += 200
			}
			if canonCopy.Session != "" && c.Session != "" && c.Session == canonCopy.Session {
				score += 150
			}
		}
		if verified[c.Pane] {
			score += 80
		}
		if c.Ready {
			score += 20
		}
		if c.Status != "" && c.Status != "unknown" {
			score += 10
		}
		score += i
		if score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}

	if bestIdx >= 0 {
		winner = candidates[bestIdx]
	}
	for i, c := range candidates {
		if i == bestIdx {
			continue
		}
		obsolete = append(obsolete, c)
	}
	return winner, obsolete
}

// reconcileRouterHandoverAndDuplicates resolves duplicate local router panes,
// cleans up obsolete handover markers across Hub restarts, and keeps persisted
// canonical router state aligned with the active healthy router.
func (sp *Super) reconcileRouterHandoverAndDuplicates(ctx context.Context, live map[string]liveAgent, routerCandidates []liveAgent, localOK bool, now time.Time) {
	if sp == nil || !localOK {
		return
	}
	if len(routerCandidates) > 1 {
		winner, obsolete := sp.partitionRouterCandidates(routerCandidates)
		if winner.Pane != "" {
			live[routerName] = winner
			if sp.s != nil && sp.s.herdr != nil {
				sp.s.herdr.Remember(winner.Pane, routerName)
			}
		} else {
			delete(live, routerName)
		}
		for _, dup := range obsolete {
			if dup.Pane == "" || dup.Pane == winner.Pane {
				continue
			}
			sp.closeRouterPaneOnly(ctx, dup.Pane, winner.Pane)
			log.Printf("router dedup: retired obsolete duplicate router pane=%s session=%s (canonical pane=%s session=%s)", dup.Pane, dup.Session, winner.Pane, winner.Session)
		}
	}

	sp.mu.Lock()
	var hCopy *handover
	if sp.handover != nil {
		cp := *sp.handover
		hCopy = &cp
	}
	launching := sp.routerLaunching
	dreaming := sp.dream != nil
	fresh := sp.routerFresh
	var canonCopy *routerCanonicalState
	if c := sp.routerCanonicalLocked(); c != nil {
		cp := *c
		canonCopy = &cp
	}
	sp.mu.Unlock()

	// Pick up a persisted active_handover marker if present in SQLite (e.g. after Hub restart).
	if hCopy == nil {
		if hm, ok := sp.loadActiveHandover(); ok {
			restored := &handover{
				at:      hm.At,
				kind:    hm.Kind,
				session: hm.Session,
				pane:    hm.Pane,
				pct:     hm.Pct,
				worked:  hm.Worked,
			}
			if ra, alive := live[routerName]; alive && !restored.matchesPaneOrSession(ra.Pane, ra.Kind, ra.Session) && !sp.isEndedRouterSession(ra.Kind, ra.Session) {
				sp.retireSupersededHandover(ctx, restored, ra, now)
				return
			}
			sp.mu.Lock()
			if sp.handover == nil {
				sp.handover = restored
			}
			cp := *sp.handover
			hCopy = &cp
			sp.mu.Unlock()
		}
	}

	ra, alive := live[routerName]
	if hCopy != nil {
		if alive {
			if !hCopy.matchesPaneOrSession(ra.Pane, ra.Kind, ra.Session) &&
				((hCopy.pane != "" && ra.Pane != "" && ra.Pane != hCopy.pane) || (hCopy.session != "" && ra.Session != "" && ra.Session != hCopy.session)) &&
				!sp.isEndedRouterSession(ra.Kind, ra.Session) {
				sp.retireSupersededHandover(ctx, hCopy, ra, now)
			}
		} else if !launching && !dreaming {
			// The old router pane undergoing handover is already gone (e.g. closed
			// during a Hub restart): archive its session and clear the handover guard
			// so a fresh canonical router can launch cleanly without wedging.
			if hCopy.session != "" && sp.s != nil && !sp.isEndedRouterSession(hCopy.kind, hCopy.session) {
				endedAt := now
				if endedAt.IsZero() {
					endedAt = time.Now()
				}
				hAt := hCopy.at
				if hAt.IsZero() {
					hAt = endedAt
				}
				sp.s.remember(&Ended{
					Kind:    hCopy.kind,
					Cwd:     sp.routerDir(),
					Name:    routerName,
					Session: hCopy.session,
					Ended:   endedAt,
					Title:   "Collie · 交接前的会话（" + hAt.Format("01-02 15:04") + "）",
				})
			}
			if hCopy.pane != "" {
				sp.closeRouterPaneOnly(ctx, hCopy.pane, "")
			}
			sp.mu.Lock()
			if sp.handover != nil && sp.handover.matchesPaneOrSession(hCopy.pane, hCopy.kind, hCopy.session) {
				sp.handover = nil
			}
			sp.routerUsage = ctxUsage{}
			sp.routerPrevUnflushed = nil
			sp.resetRouterBaselineLocked(true)
			sp.routerLaunchAt = time.Time{}
			sp.mu.Unlock()
			sp.clearActiveHandover()
			log.Printf("handover: cleared orphaned handover for gone pane=%s session=%s", hCopy.pane, hCopy.session)
		}
		return
	}

	if alive && !fresh && ra.Session != "" && sp.isEndedRouterSession(ra.Kind, ra.Session) && canonCopy != nil &&
		((canonCopy.Session != "" && canonCopy.Session != ra.Session) || (canonCopy.PaneID != "" && canonCopy.PaneID != ra.Pane)) {
		// An already-handed-over router pane superseded by a newer canonical router
		// reappeared alone (e.g. herdr restored an old pane after restart): retire it
		// so a fresh canonical session starts instead of resurrecting the old one.
		sp.closeRouterPaneOnly(ctx, ra.Pane, "")
		delete(live, routerName)
		log.Printf("router recovery: retired superseded ended router pane=%s session=%s (canonical pane=%s session=%s)", ra.Pane, ra.Session, canonCopy.PaneID, canonCopy.Session)
		return
	}

	if alive && !launching {
		sp.mu.Lock()
		if !sp.routerLaunching && sp.handover == nil {
			sp.observeCanonicalRouterLocked(ra, now)
		}
		sp.mu.Unlock()
	}
}

type tickFinishedWorker struct {
	w             *Worker
	blocked       bool
	settledStatus string
	turnAt        time.Time
	errorOnly     bool
	fromWaiting   bool
}

type tickWorkerAckCheck struct {
	w   *Worker
	ack pendingWorkerDelivery
	a   liveAgent
}

type tickNoAgentCheck struct {
	w     *Worker
	a     liveAgent
	since time.Time
}

type tickGoneArchive struct {
	wk   Worker
	subs []string
}

type tickStaleWorkingCheck struct {
	w        *Worker
	a        liveAgent
	mark     workerStaleWorkingMark
	prev     string
	sentAt   time.Time
	inFlight bool
	hasTimer bool
	turnAt   time.Time
}

// tickPlan carries the immutable/owned work items computed under Super.mu during
// Phase 1 so subsequent phases execute herdr/file I/O strictly outside the lock.
type tickPlan struct {
	paused                bool
	askPermissions        bool
	routerAlive           bool
	wakeRouterAfterHerdr  bool
	blockedRouterPane     string
	blockedRouterKind     string
	rememberPanes         [][2]string
	fin                   []tickFinishedWorker
	staleWorkingChecks    []tickStaleWorkingCheck
	goneArchives          []tickGoneArchive
	noAgentChecks         []tickNoAgentCheck
	trustWorkers          []*Worker
	blockedAuthWorkers    []*Worker
	blockedSurfaceWorkers []*Worker
	reconcile             []gcReconcile
	pendingAcks           []tickWorkerAckCheck
	startingChecks        []*Worker
	deliveries            map[string][]*Trigger
}

func (sp *Super) tick(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	snapAt := sp.now()
	live, liveByPane, routerCandidates, answered, ok := sp.liveSnapshotWithRouters(ctx)
	if !ok {
		sp.mu.Lock()
		sp.herdrWasDown = true
		sp.mu.Unlock()
		return // herdr unavailable; keep everything queued
	}
	if sp.hasStartingRecoveryPending() {
		sp.recoverStartingWorkers(ctx)
		if l2, lbp2, rc2, ans2, ok2 := sp.liveSnapshotWithRouters(ctx); ok2 {
			live, liveByPane, routerCandidates, answered = l2, lbp2, rc2, ans2
		}
	}
	now := sp.now()
	localOK := answered[""]
	sp.reconcileRouterHandoverAndDuplicates(ctx, live, routerCandidates, localOK, now)

	// Phase 1 (lock-only snapshot & pure state transitions, zero external I/O):
	// fire due timers, reconcile worker lifecycle state, route queued triggers,
	// and update router presence/idle watermarks.
	plan := sp.snapshotTickState(live, liveByPane, answered, localOK, snapAt, now)

	// Phase 2 (lock-free I/O + narrow lock commits):
	// remember unnamed panes, screen-check blocked router/worker panes for CLI
	// auth walls, auto-trust folders, and commit blocked-dialog activity/surfacing.
	sp.processBlockedTickPanes(ctx, live, &plan, now)

	// Phase 3 (lock-free worker I/O):
	// archive gone sessions, reconcile hibernating workers, settle completed turns,
	// verify post-delivery worker acks, and cross-check no-agent/startup timeouts.
	sp.runWorkerTickIO(ctx, live, &plan, now)

	if plan.paused {
		return
	}

	// Phase 4 (router health + lock-free delivery dispatch):
	// recover router after herdr restart, reconcile bypass launch flags, detect
	// stale-working & verify router acks, then deliver trigger batches.
	routerStale := sp.dispatchTickDeliveries(ctx, live, answered, localOK, &plan, now)

	// Phase 5 (post-delivery router settlement, lifecycle hooks, watchdog & GC):
	sp.finalizeTickMaintenance(parent, ctx, live, answered, &plan, routerStale, now)
}

// snapshotTickState executes Phase 1 of tick() under Super.mu with zero I/O,
// updating pure in-memory state transitions and collecting the lock-free work
// plan for Phases 2–5.
func (sp *Super) snapshotTickState(live, liveByPane map[string]liveAgent, answered map[string]bool, localOK bool, snapAt, now time.Time) tickPlan {
	plan := tickPlan{
		deliveries: map[string][]*Trigger{},
	}

	sp.mu.Lock()
	defer sp.mu.Unlock()

	plan.paused = sp.st.Settings.Paused
	plan.askPermissions = sp.st.Settings.AskPermissions
	herdrRecovered := false
	if !localOK {
		sp.herdrWasDown = true
	} else if sp.herdrWasDown {
		sp.herdrWasDown = false
		sp.routerLaunchAt = time.Time{} // allow immediate router recovery after herdr restarts
		sp.bypassVerified = nil         // re-verify live bypass/model flags on panes herdr restored
		herdrRecovered = true
		log.Printf("super: local herdr reconnected")
	}

	sp.fireDueTimersLocked(now)
	sp.reconcileWorkersTickLocked(live, liveByPane, answered, snapAt, now, &plan)
	sp.routeQueuedTriggersLocked(&plan)
	sp.updateRouterPresenceLocked(live, localOK, herdrRecovered, now, &plan)
	return plan
}

func (sp *Super) fireDueTimersLocked(now time.Time) {
	for _, t := range sp.st.Timers {
		if t.Enabled && !t.NextRun.After(now) {
			at := now
			t.LastRun = &at
			t.advance(now)
			trig := sp.ingestLocked("timer", t.Thread, t.ID, t.Text, "", t.Target, t.ID)
			if trig != nil {
				t.FireCount++
				run := TimerRun{
					TriggerID: trig.ID,
					FiredAt:   at,
					Status:    timerRunStatusRunning,
				}
				if trig.Status == "ignored" {
					end := at
					run.EndedAt = &end
					run.Status = timerRunStatusSilent
				}
				t.Runs = prependTimerRun(t.Runs, run)
				sp.changedLocked()
			}
		}
	}
}

func (sp *Super) recordWorkerBlockedAtLocked(name string, now time.Time) {
	if sp.workerBlockedAt == nil {
		sp.workerBlockedAt = map[string]time.Time{}
	}
	if sp.workerBlockedAt[name].IsZero() {
		sp.workerBlockedAt[name] = now
	}
}

func (sp *Super) noteWorkerEnteredWorkingLocked(name string, now time.Time) {
	sp.initWorkerRetryMapsLocked()
	sp.workerTurnAt[name] = now
	delete(sp.workerPromptAt, name)
	delete(sp.workerPendingAck, name)
	delete(sp.workerWatchdog, name)
	delete(sp.lastScreen, name)
	sp.markWorkerPostReportWorkLocked(name)
}

func (sp *Super) reconcileWorkersTickLocked(live, liveByPane map[string]liveAgent, answered map[string]bool, snapAt, now time.Time, plan *tickPlan) {
	for _, w := range sp.st.Workers {
		sp.reconcileWorkerTickLocked(w, live, liveByPane, answered, snapAt, now, plan)
	}
}

func (sp *Super) reconcileWorkerTickLocked(w *Worker, live, liveByPane map[string]liveAgent, answered map[string]bool, snapAt, now time.Time, plan *tickPlan) {
	wMachine := w.Machine
	if wMachine == "" && w.PaneID != "" {
		wMachine = machineOf(w.PaneID)
	}
	if !answered[wMachine] {
		// That machine's herdr is restarting or unreachable right now:
		// leave worker state and queued triggers intact until it answers again.
		return
	}
	if w.Hibernating {
		if !sp.isWorkerGCClosingLocked(w) {
			_, alive := live[w.Name]
			plan.reconcile = append(plan.reconcile, gcReconcile{name: w.Name, worker: w, createdAt: w.CreatedAt, alive: alive})
		}
		return
	}
	if w.Stopped {
		delete(sp.noAgent, w.Name)
		delete(sp.workerBgCheckAt, w.Name)
		delete(sp.workerReadyAt, w.Name)
		delete(sp.workerSeenLive, w.Name)
		delete(sp.workerMissed, w.Name)
		delete(sp.workerWatchdog, w.Name)
		delete(sp.workerStartupWarned, w.Name)
		delete(sp.lastScreen, w.Name)
		delete(sp.workerReportState, w.Name)
		delete(sp.workerStaleWorking, w.Name)
		sp.clearWorkerBlockedLocked(w.Name)
		return
	}
	if w.Ended {
		// herdr restored its pane (a herdr restart or update): it's back.
		if a, ok := live[w.Name]; ok && w.Status == "gone" && w.PaneID != "" && !sp.isRecentlyClosedPaneLocked(a.Pane, now) && (a.Pane == w.PaneID || machineOf(a.Pane) == wMachine) {
			w.Ended, w.Status, w.PaneID = false, a.Status, a.Pane
			if sp.workerSeenLive == nil {
				sp.workerSeenLive = map[string]bool{}
			}
			sp.workerSeenLive[w.Name] = true
			delete(sp.workerMissed, w.Name)
			sp.ingestWorkerEventLocked(w.Thread, w.Name, fmt.Sprintf("worker %s is back: herdr restored its pane (status %s).", w.Name, a.Status), w.Name+" 回来了（herdr 恢复了它的窗格）", "info")
			if a.Status == "blocked" {
				plan.blockedAuthWorkers = append(plan.blockedAuthWorkers, w)
				sp.recordWorkerBlockedAtLocked(w.Name, now)
				if !plan.askPermissions {
					plan.trustWorkers = append(plan.trustWorkers, w)
					plan.blockedSurfaceWorkers = append(plan.blockedSurfaceWorkers, w)
				} else if sp.markWorkerBlockedLocked(w.Name, now, plan.askPermissions) {
					sp.addEntryLocked("event", w.Thread, w.Name+" 等你确认", w.Name, "blocked")
				}
			} else {
				sp.clearWorkerBlockedLocked(w.Name)
			}
			sp.changedLocked()
		}
		return
	}
	a, alive := live[w.Name]
	if !alive && w.PaneID != "" {
		if pa, ok := liveByPane[w.PaneID]; ok && (pa.Name == "" || pa.Name == w.Name) {
			a, alive = pa, true
			live[w.Name] = pa
			if pa.Name == "" {
				plan.rememberPanes = append(plan.rememberPanes, [2]string{w.PaneID, w.Name})
			}
		}
	}
	if !alive {
		sp.reconcileMissingWorkerLocked(w, snapAt, now, plan)
		return
	}
	if w.Status == "starting" {
		if sp.isWorkerSpawningLocked(w) {
			return
		}
		if a.Kind == "" || a.Status == "" || a.Status == "unknown" || a.Status == "starting" {
			return
		}
	}
	if sp.workerSeenLive == nil {
		sp.workerSeenLive = map[string]bool{}
	}
	sp.workerSeenLive[w.Name] = true
	delete(sp.workerMissed, w.Name)
	// No agent in the pane for a while: cross-check liveness outside the
	// lock before marking failed, so a transient herdr detector drop never
	// kills or misreports a still-running worker.
	if a.Kind == "" {
		since, seen := sp.noAgent[w.Name]
		if !seen {
			sp.noAgent[w.Name], since = now, now
		}
		if now.Sub(since) > 30*time.Second && now.Sub(w.CreatedAt) > 45*time.Second {
			plan.noAgentChecks = append(plan.noAgentChecks, tickNoAgentCheck{w: w, a: a, since: since})
		}
		return
	}
	delete(sp.noAgent, w.Name)
	if a.Status != "working" {
		delete(sp.workerStaleWorking, w.Name)
	}
	if a.Session != "" && a.Session != w.Session {
		if !sp.sessionOwnedByOtherWorkerLocked(wMachine, w.Kind, a.Session, w.Name) {
			w.Session = a.Session
			sp.dirty = true
		}
	}
	prev := w.Status
	if a.Status == "blocked" && now.Sub(sp.lastAnswer[a.Pane]) < 2*time.Second {
		return // give a just-answered dialog a moment to clear (or show the next one)
	}
	if prev == "error" || prev == "retrying" {
		sp.reconcileWorkerErrorOrRetryingLocked(w, a, prev, now, plan)
		return
	}
	if prev == "waiting" {
		sp.reconcileWorkerWaitingLocked(w, a, now, plan)
		return
	}
	if a.Status != prev {
		sp.reconcileWorkerStatusChangeLocked(w, a, prev, now, plan)
		return
	}
	sp.reconcileWorkerSteadyStateLocked(w, a, now, plan)
}

func (sp *Super) reconcileMissingWorkerLocked(w *Worker, snapAt, now time.Time, plan *tickPlan) {
	if sp.bypassRelaunching[w.Name] {
		return
	}
	if w.Status == "starting" {
		if !w.CreatedAt.IsZero() && !snapAt.Before(w.CreatedAt) && now.Sub(w.CreatedAt) >= sp.startupSoftTimeout() {
			plan.startingChecks = append(plan.startingChecks, w)
		}
		return
	}
	if w.Status == "failed" {
		return
	}
	readyAt := sp.workerReadyAt[w.Name]
	// Causality guard: if this live snapshot started before the worker
	// was created or before startAgent completed, the snapshot cannot
	// prove the pane is gone.
	if (!w.CreatedAt.IsZero() && snapAt.Before(w.CreatedAt)) ||
		(!readyAt.IsZero() && snapAt.Before(readyAt)) {
		return
	}
	// Startup grace: before we have seen a new worker alive at least
	// once, allow a brief window for herdr/remote nodes to surface it.
	if !sp.workerSeenLive[w.Name] {
		ref := readyAt
		if ref.IsZero() {
			ref = w.CreatedAt
		}
		if !ref.IsZero() && now.Sub(ref) < workerStartGrace {
			return
		}
	}
	// Consecutive-miss debounce (3 ticks ≈ 4.5s) absorbs single-frame
	// herdr/tunnel glitches without falsely emitting exited -> is back.
	if sp.workerMissed == nil {
		sp.workerMissed = map[string]int{}
	}
	sp.workerMissed[w.Name]++
	if sp.workerMissed[w.Name] < workerMissThreshold {
		return
	}
	delete(sp.workerMissed, w.Name)
	delete(sp.workerReadyAt, w.Name)
	delete(sp.workerSeenLive, w.Name)
	sp.cancelWorkerRetryLocked(w.Name)
	delete(sp.workerBgCheckAt, w.Name)
	delete(sp.workerBaseline, w.Name)
	delete(sp.workerPendingAck, w.Name)
	delete(sp.workerWatchdog, w.Name)
	delete(sp.lastScreen, w.Name)
	delete(sp.workerReportState, w.Name)
	delete(sp.workerStaleWorking, w.Name)
	sp.clearWorkerBlockedLocked(w.Name)
	w.Ended, w.Status = true, "gone"
	if strings.TrimSpace(w.Session) != "" {
		plan.goneArchives = append(plan.goneArchives, tickGoneArchive{wk: *w, subs: sp.workerSubscribersLocked(w.Name)})
	}
	sp.ingestWorkerEventLocked(w.Thread, w.Name, fmt.Sprintf("worker %s exited (its herdr pane is gone).", w.Name), w.Name+" 已退出", "info")
}

func (sp *Super) reconcileWorkerErrorOrRetryingLocked(w *Worker, a liveAgent, prev string, now time.Time, plan *tickPlan) {
	w.PaneID = a.Pane
	staleMark, hasStale := sp.workerStaleWorking[w.Name]
	validStale := hasStale && (staleMark.paneID == "" || a.Pane == "" || staleMark.paneID == a.Pane)
	if hasStale && !validStale {
		delete(sp.workerStaleWorking, w.Name)
	}
	switch a.Status {
	case "working":
		if validStale {
			plan.staleWorkingChecks = append(plan.staleWorkingChecks, tickStaleWorkingCheck{
				w:        w,
				a:        a,
				mark:     staleMark,
				prev:     prev,
				sentAt:   sp.workerRetrySentAt[w.Name],
				inFlight: sp.workerRetryInFlight[w.Name],
				hasTimer: sp.workerRetryTimers[w.Name] != nil,
				turnAt:   sp.workerTurnAt[w.Name],
			})
			return
		}
		if prev == "error" {
			sp.cancelWorkerRetryLocked(w.Name)
			w.LastError = ""
			w.RetryCount = 0
		} else if !sp.workerRetryInFlight[w.Name] && sp.workerRetrySentAt[w.Name].IsZero() {
			// Someone manually woke the worker during backoff wait: cancel our retry timer.
			sp.cancelWorkerRetryLocked(w.Name)
			w.LastError = ""
			w.RetryCount = 0
		} else {
			// Our scheduled retry started executing; keep RetryCount until this turn settles cleanly.
			delete(sp.workerRetryInFlight, w.Name)
			delete(sp.workerRetrySentAt, w.Name)
			w.LastError = ""
		}
		w.Status = "working"
		w.IdleSince = nil
		sp.noteWorkerEnteredWorkingLocked(w.Name, now)
		sp.changedLocked()
	case "blocked":
		sp.cancelWorkerRetryLocked(w.Name)
		sp.markWorkerPostReportWorkLocked(w.Name)
		w.Status = "blocked"
		w.IdleSince = nil
		sp.recordWorkerBlockedAtLocked(w.Name, now)
		sp.changedLocked()
		plan.fin = append(plan.fin, tickFinishedWorker{w: w, blocked: true})
	default:
		// Keep "error" or "retrying" sticky while herdr reports "idle"/"done"/"unknown"
		// so an errored worker is never mislabeled as "done".
		if prev == "retrying" {
			sentAt := sp.workerRetrySentAt[w.Name]
			if !sentAt.IsZero() && now.Sub(sentAt) >= sp.fastSettleDelay() && (a.Status == "idle" || a.Status == "done") {
				turnAt := sp.workerTurnAt[w.Name]
				delete(sp.workerRetrySentAt, w.Name)
				delete(sp.workerRetryInFlight, w.Name)
				// Always route through workerSettled so API error detection and
				// post-report work verification are never bypassed by `collie report`.
				plan.fin = append(plan.fin, tickFinishedWorker{w: w, blocked: false, settledStatus: a.Status, turnAt: turnAt})
			} else if sentAt.IsZero() && !sp.workerRetryInFlight[w.Name] && sp.workerRetryTimers[w.Name] == nil && !plan.paused {
				// Orphaned "retrying" restored across a hub restart: resume backoff or fail cleanly.
				waits := sp.workerRetryWaitsFor(classifyWorkerAPIError(w.LastError))
				if w.RetryCount > 0 && w.RetryCount <= len(waits) {
					sp.scheduleWorkerRetryLocked(w.Name, waits[w.RetryCount-1], w.LastError)
				} else {
					sp.failWorkerAPIErrorLocked(w, w.LastError, "", w.RetryCount)
				}
			}
		}
	}
}

func (sp *Super) reconcileWorkerWaitingLocked(w *Worker, a liveAgent, now time.Time, plan *tickPlan) {
	w.PaneID = a.Pane
	switch a.Status {
	case "working":
		delete(sp.workerBgCheckAt, w.Name)
		w.Status = "working"
		w.IdleSince = nil
		sp.noteWorkerEnteredWorkingLocked(w.Name, now)
		sp.changedLocked()
	case "blocked":
		delete(sp.workerBgCheckAt, w.Name)
		sp.markWorkerPostReportWorkLocked(w.Name)
		w.Status = "blocked"
		w.IdleSince = nil
		sp.recordWorkerBlockedAtLocked(w.Name, now)
		sp.changedLocked()
		plan.fin = append(plan.fin, tickFinishedWorker{w: w, blocked: true})
	case "idle", "done":
		turnAt := sp.workerTurnAt[w.Name]
		if lastCheck := sp.workerBgCheckAt[w.Name]; lastCheck.IsZero() || now.Sub(lastCheck) >= sp.bgRecheckInterval() {
			// Background task/timer may have finished without starting a new turn.
			// Re-check the footer via workerSettled so genuine completion is never missed.
			sp.initWorkerRetryMapsLocked()
			sp.workerBgCheckAt[w.Name] = now
			plan.fin = append(plan.fin, tickFinishedWorker{w: w, blocked: false, settledStatus: a.Status, turnAt: turnAt, fromWaiting: true})
		}
	}
}

func (sp *Super) reconcileWorkerStatusChangeLocked(w *Worker, a liveAgent, prev string, now time.Time, plan *tickPlan) {
	w.PaneID = a.Pane
	if prev == "starting" && a.Status != "starting" {
		delete(sp.workerStartupWarned, w.Name)
	}
	if prev == "working" && (a.Status == "done" || a.Status == "idle") {
		turnAt := sp.workerTurnAt[w.Name]
		delete(sp.workerPromptAt, w.Name)
		delete(sp.workerPendingAck, w.Name)
		if base, hasBase := sp.workerBaseline[w.Name]; hasBase && base.resumed && base.deliveredAt.IsZero() {
			// Startup/reconnect jitter during `spawn --resume` before the new
			// brief has even been delivered must never settle and emit a prior
			// turn's final message.
			w.Status = a.Status
			t := now
			w.IdleSince = &t
			sp.changedLocked()
			return
		}
		// Always defer settlement to workerSettled so model API error detection
		// always runs (never swallowed by `collie report`) and Hub can verify
		// whether `collie report` genuinely closed the turn or was followed by more work.
		plan.fin = append(plan.fin, tickFinishedWorker{w: w, blocked: false, settledStatus: a.Status, turnAt: turnAt})
		return
	}
	w.Status = a.Status
	if a.Status != "blocked" {
		sp.clearWorkerBlockedLocked(w.Name)
	}
	if a.Status == "working" {
		sp.noteWorkerEnteredWorkingLocked(w.Name, now)
	}
	if a.Status == "idle" || a.Status == "done" {
		t := now
		w.IdleSince = &t
		if a.Status == "done" {
			turnAt := sp.workerTurnAt[w.Name]
			base, hasBase := sp.workerBaseline[w.Name]
			if !(hasBase && base.resumed && base.deliveredAt.IsZero()) {
				plan.fin = append(plan.fin, tickFinishedWorker{w: w, blocked: false, settledStatus: a.Status, turnAt: turnAt, errorOnly: true})
			}
		}
	} else {
		w.IdleSince = nil
	}
	if a.Status == "blocked" {
		delete(sp.workerPendingAck, w.Name)
		sp.markWorkerPostReportWorkLocked(w.Name)
		sp.recordWorkerBlockedAtLocked(w.Name, now)
		plan.fin = append(plan.fin, tickFinishedWorker{w: w, blocked: true})
	}
	sp.changedLocked()
}

func (sp *Super) reconcileWorkerSteadyStateLocked(w *Worker, a liveAgent, now time.Time, plan *tickPlan) {
	if a.Status != "blocked" {
		sp.clearWorkerBlockedLocked(w.Name)
	}
	if (a.Status == "idle" || a.Status == "done") && w.IdleSince == nil {
		t := now
		w.IdleSince = &t
		sp.dirty = true
	} else if (a.Status == "working" || a.Status == "blocked" || a.Status == "starting") && w.IdleSince != nil {
		w.IdleSince = nil
		sp.dirty = true
	}
	if a.Status == "blocked" {
		w.PaneID = a.Pane
		plan.blockedAuthWorkers = append(plan.blockedAuthWorkers, w)
		sp.recordWorkerBlockedAtLocked(w.Name, now)
		if !plan.askPermissions {
			// A worker that started or recovered directly in "blocked" (e.g.
			// agent_not_ready on folder trust or herdr pane restore) did not
			// transition status; still check folder trust proactively.
			plan.trustWorkers = append(plan.trustWorkers, w)
			plan.blockedSurfaceWorkers = append(plan.blockedSurfaceWorkers, w)
		} else if sp.markWorkerBlockedLocked(w.Name, now, plan.askPermissions) {
			sp.addEntryLocked("event", w.Thread, w.Name+" 等你确认", w.Name, "blocked")
			sp.changedLocked()
		}
	}
	if a.Status == "idle" || a.Status == "done" {
		if asked := sp.workerPromptAt[w.Name]; !asked.IsZero() && now.Sub(asked) >= sp.fastSettleDelay() {
			turnAt := sp.workerTurnAt[w.Name]
			delete(sp.workerPromptAt, w.Name)
			plan.fin = append(plan.fin, tickFinishedWorker{w: w, blocked: false, settledStatus: a.Status, turnAt: turnAt, errorOnly: true})
		}
		if ack, ok := sp.workerPendingAck[w.Name]; ok && !plan.paused && sp.agentReadyForAckLocked(w.Name, a) {
			if sp.workerReportedSinceLocked(w, ack.deliveredAt, now) {
				delete(sp.workerPendingAck, w.Name)
			} else if now.Sub(ack.deliveredAt) >= sp.ackDelay() {
				w.PaneID = a.Pane
				plan.pendingAcks = append(plan.pendingAcks, tickWorkerAckCheck{w: w, ack: ack, a: a})
			}
		}
	}
}

func (sp *Super) routeQueuedTriggersLocked(plan *tickPlan) {
	// Route queued triggers to sessions: subscribed workers first (fast path), router otherwise.
	for _, t := range sp.st.Triggers {
		if t.Status != "queued" {
			continue
		}
		if len(t.Targets) == 0 {
			if t.Source != "worker" && t.Source != "chat" {
				if th := sp.st.Threads[t.Thread]; th != nil {
					for _, sub := range th.Subscribers {
						if w := sp.st.Workers[sub]; w != nil && !w.Ended && sub != t.From {
							t.Targets = append(t.Targets, sub)
						}
					}
				}
			}
			if len(t.Targets) == 0 {
				t.Targets = []string{routerName}
			}
		}
		for _, target := range t.Targets {
			plan.deliveries[target] = append(plan.deliveries[target], t)
		}
	}
}

func (sp *Super) updateRouterPresenceLocked(live map[string]liveAgent, localOK, herdrRecovered bool, now time.Time, plan *tickPlan) {
	ra, routerAlive := live[routerName]
	plan.routerAlive = routerAlive
	sp.reconcileRestoredRouterTurnLocked(live, localOK, now)
	sp.reconcileCrashedRouterTurnLocked(routerAlive, localOK, now)
	if routerAlive {
		sp.routerWasAlive = true
		if ra.Status == "blocked" {
			plan.blockedRouterPane = ra.Pane
			plan.blockedRouterKind = ra.Kind
		}
		if ra.Status == "working" && !sp.routerStaleWorking {
			sp.routerIdleSince = time.Time{}
		} else if (ra.Status == "idle" || ra.Status == "done") && sp.routerAskedAt.IsZero() && len(sp.routerPendingAck) == 0 && !sp.routerLaunching && !sp.routerRetrying && sp.handover == nil && sp.dream == nil {
			if sp.routerIdleSince.IsZero() {
				sp.routerIdleSince = now
			}
		}
	} else {
		sp.routerIdleSince = time.Time{}
		if localOK && herdrRecovered && sp.routerWasAlive {
			plan.wakeRouterAfterHerdr = true
		}
	}
	if !sp.routerDebounceDueAt.IsZero() && !now.Before(sp.routerDebounceDueAt) {
		sp.routerDebounceDueAt = time.Time{}
	}
}

// processBlockedTickPanes executes Phase 2 of tick() strictly outside Super.mu:
// herdr pane remember/read/trust/auth-wall I/O runs lock-free, followed by narrow
// lock commits for screen activity, answered dialogs, and blocked-dialog surfacing.
func (sp *Super) processBlockedTickPanes(ctx context.Context, live map[string]liveAgent, plan *tickPlan, now time.Time) {
	for _, p := range plan.rememberPanes {
		sp.s.herdr.Remember(p[0], p[1])
	}

	// Detect an underlying CLI sign-in wall on a blocked router pane before
	// auto-trusting folders or queuing delivery, and close it cleanly instead
	// of letting the user hit a misleading "Collie needs confirmation" loop.
	routerAuthStopped := false
	routerAuthPending := false
	if plan.blockedRouterPane != "" {
		if rr, rerr := sp.s.herdr.Read(ctx, plan.blockedRouterPane, "detection", "text", 0); rerr == nil {
			if wall, ok := detectCLIAuthWallEx(rr.Text, sp.routerAuthDetectOptions()); ok {
				if sp.confirmAuthWall(routerName, plan.blockedRouterPane, wall, now) {
					sp.handleRouterAuthWall(ctx, plan.blockedRouterPane, plan.blockedRouterKind, wall)
					routerAuthStopped = true
					delete(live, routerName)
					plan.routerAlive = false
				} else {
					routerAuthPending = true
				}
			} else {
				sp.clearAuthWallPending(routerName)
			}
		}
		if !routerAuthStopped && !routerAuthPending {
			sp.trustOwnDir(ctx, plan.blockedRouterPane)
		}
	}
	authStoppedWorkers := map[string]bool{}
	for _, w := range plan.blockedAuthWorkers {
		if w.PaneID == "" {
			continue
		}
		if rr, rerr := sp.s.herdr.Read(ctx, w.PaneID, "detection", "text", 0); rerr == nil {
			if wall, ok := detectCLIAuthWallEx(rr.Text, sp.workerAuthDetectOptions(w)); ok {
				if sp.confirmAuthWall(w.Name, w.PaneID, wall, now) {
					sp.failWorkerCLIAuthWall(ctx, w, wall)
				}
				authStoppedWorkers[w.Name] = true
			} else {
				sp.clearAuthWallPending(w.Name)
				sp.mu.Lock()
				if cur := sp.st.Workers[w.Name]; cur == w && !w.Stopped && !w.Ended && w.Status == "blocked" {
					sp.observeWorkerBlockedScreenLocked(w.Name, w.PaneID, rr, now)
				}
				sp.mu.Unlock()
			}
		}
	}
	for _, w := range plan.trustWorkers {
		if authStoppedWorkers[w.Name] {
			continue
		}
		if sp.answerTrust(ctx, w.PaneID, w.Cwd) {
			sp.mu.Lock()
			sp.noteAnsweredLocked(w)
			sp.mu.Unlock()
			log.Printf("worker %s: trusted its folder %s", w.Name, w.Cwd)
		}
	}
	for _, w := range plan.blockedSurfaceWorkers {
		if authStoppedWorkers[w.Name] {
			continue
		}
		sp.mu.Lock()
		if cur := sp.st.Workers[w.Name]; cur == w && !w.Stopped && !w.Ended && w.Status == "blocked" {
			if sp.markWorkerBlockedLocked(w.Name, now, sp.st.Settings.AskPermissions) {
				sp.addEntryLocked("event", w.Thread, w.Name+" 等你确认", w.Name, "blocked")
				sp.changedLocked()
			}
		}
		sp.mu.Unlock()
	}
}

// runWorkerTickIO executes Phase 3 of tick() outside Super.mu so worker session
// archiving, hibernation reconciliation, turn settlement, ack verification, and
// no-agent/startup liveness checks never hold the state mutex across file/herdr I/O.
func (sp *Super) runWorkerTickIO(ctx context.Context, live map[string]liveAgent, plan *tickPlan, now time.Time) {
	for _, ga := range plan.goneArchives {
		wk := ga.wk
		sp.archiveWorkerSession(&wk, ga.subs, "gone", now)
	}
	for _, r := range plan.reconcile {
		sp.reconcileHibernatingWorker(ctx, r, now)
	}
	for _, f := range plan.fin {
		sp.workerSettled(ctx, f.w, f.blocked, f.settledStatus, f.turnAt, f.errorOnly, f.fromWaiting)
	}
	for _, sc := range plan.staleWorkingChecks {
		sp.reconcileStaleWorkingWorker(ctx, sc, plan.paused, now)
	}
	for _, ck := range plan.pendingAcks {
		sp.verifyWorkerPendingAck(ctx, ck.w, ck.ack, ck.a)
	}
	for _, nc := range plan.noAgentChecks {
		sp.handleNoAgentTimeout(ctx, nc.w, nc.a, nc.since, now)
	}
	for _, sw := range plan.startingChecks {
		sp.checkStartingWorker(ctx, sw, live, now)
	}
}

// reconcileStaleWorkingWorker performs lock-free screen verification in Phase 3
// for an error/retrying worker whose herdr pane still reports "working".
func (sp *Super) reconcileStaleWorkingWorker(ctx context.Context, ck tickStaleWorkingCheck, paused bool, now time.Time) {
	if sp == nil || sp.s == nil || sp.s.herdr == nil || ck.w == nil || ck.a.Pane == "" {
		return
	}
	res, err := sp.s.herdr.Read(ctx, ck.a.Pane, "detection", "text", 0)
	if err != nil {
		return
	}
	screen := res.Text
	if screenLooksActivelyWorking(screen) {
		sp.mu.Lock()
		defer sp.mu.Unlock()
		cur := sp.st.Workers[ck.w.Name]
		if cur != ck.w || cur.Stopped || cur.Ended || (cur.Status != "error" && cur.Status != "retrying") {
			return
		}
		delete(sp.workerStaleWorking, cur.Name)
		if cur.Status == "error" {
			sp.cancelWorkerRetryLocked(cur.Name)
			cur.LastError = ""
			cur.RetryCount = 0
		} else if !sp.workerRetryInFlight[cur.Name] && sp.workerRetrySentAt[cur.Name].IsZero() {
			sp.cancelWorkerRetryLocked(cur.Name)
			cur.LastError = ""
			cur.RetryCount = 0
		} else {
			delete(sp.workerRetryInFlight, cur.Name)
			delete(sp.workerRetrySentAt, cur.Name)
			cur.LastError = ""
		}
		cur.Status = "working"
		cur.IdleSince = nil
		sp.noteWorkerEnteredWorkingLocked(cur.Name, now)
		sp.changedLocked()
		return
	}
	if ck.prev != "retrying" {
		return
	}
	retryAt := ck.sentAt
	if ck.mark.retriedAt.After(retryAt) {
		retryAt = ck.mark.retriedAt
	}
	if retryAt.IsZero() {
		if !ck.inFlight && !ck.hasTimer && !paused {
			sp.mu.Lock()
			defer sp.mu.Unlock()
			cur := sp.st.Workers[ck.w.Name]
			if cur != ck.w || cur.Stopped || cur.Ended || cur.Status != "retrying" || sp.st.Settings.Paused {
				return
			}
			if !sp.workerRetrySentAt[cur.Name].IsZero() || sp.workerRetryInFlight[cur.Name] || sp.workerRetryTimers[cur.Name] != nil {
				return
			}
			waits := sp.workerRetryWaitsFor(classifyWorkerAPIError(cur.LastError))
			if cur.RetryCount > 0 && cur.RetryCount <= len(waits) {
				sp.scheduleWorkerRetryLocked(cur.Name, waits[cur.RetryCount-1], cur.LastError)
			} else {
				sp.failWorkerAPIErrorLocked(cur, cur.LastError, "", cur.RetryCount)
			}
		}
		return
	}
	elapsed := now.Sub(retryAt)
	if elapsed < sp.fastSettleDelay() {
		return
	}
	screenHash := progressHash(screen)
	if screenLooksIdle(screen) {
		if errInfo, isErr := sp.detectWorkerStaleAPIError(ctx, ck.w, screen, ck.a.TerminalTitle); isErr {
			sp.mu.Lock()
			defer sp.mu.Unlock()
			cur := sp.st.Workers[ck.w.Name]
			if cur != ck.w || cur.Stopped || cur.Ended || cur.Status != "retrying" {
				return
			}
			delete(sp.workerRetryInFlight, cur.Name)
			delete(sp.workerRetrySentAt, cur.Name)
			sp.handleWorkerStaleWorkingErrorLocked(cur, ck.a.Pane, errInfo, screenHash, now)
			return
		}
		if ck.mark.hash != "" && screenHash != ck.mark.hash {
			sp.mu.Lock()
			cur := sp.st.Workers[ck.w.Name]
			if cur == ck.w && !cur.Stopped && !cur.Ended && cur.Status == "retrying" {
				delete(sp.workerRetryInFlight, cur.Name)
				delete(sp.workerRetrySentAt, cur.Name)
			}
			sp.mu.Unlock()
			sp.workerSettled(ctx, ck.w, false, "idle", ck.turnAt, false, false)
			return
		}
	}
	if elapsed >= workerStaleRetryStuckTimeout && (ck.mark.hash == "" || screenHash == ck.mark.hash) {
		fallbackMsg := firstNonEmpty(ck.mark.lastErr, ck.w.LastError, workerResendFallbackErrorText)
		errInfo := classifyWorkerAPIError(fallbackMsg)
		if errInfo.Message == "" {
			errInfo = workerAPIError{Message: workerResendFallbackErrorText, Retryable: true}
		}
		sp.mu.Lock()
		defer sp.mu.Unlock()
		cur := sp.st.Workers[ck.w.Name]
		if cur != ck.w || cur.Stopped || cur.Ended || cur.Status != "retrying" {
			return
		}
		delete(sp.workerRetryInFlight, cur.Name)
		delete(sp.workerRetrySentAt, cur.Name)
		sp.handleWorkerStaleWorkingErrorLocked(cur, ck.a.Pane, errInfo, screenHash, now)
	}
}

// dispatchTickDeliveries executes Phase 4 of tick() outside Super.mu:
// recovers the router after herdr reconnects, reconciles bypass launch flags,
// checks stale-working/router acks, and delivers queued trigger batches with
// human chat triggers prioritized ahead of background/remote targets.
func (sp *Super) dispatchTickDeliveries(ctx context.Context, live map[string]liveAgent, answered map[string]bool, localOK bool, plan *tickPlan, now time.Time) bool {
	if plan.wakeRouterAfterHerdr && !sp.handingOver() && !sp.dreaming() && !sp.isHubUpdating() {
		sp.ensureRouter(ctx)
	}

	if !plan.askPermissions && !sp.handingOver() && !sp.dreaming() && !sp.isHubUpdating() {
		if sp.reconcileLiveBypassFlags(ctx, live, localOK, now) {
			delete(live, routerName)
			plan.routerAlive = false
		}
	}

	routerStale := sp.detectRouterStaleWorking(ctx, live, now)
	routerAckActed := sp.verifyRouterPendingAck(ctx, live, routerStale, now)

	// Deliver batches to free sessions (deliver human router messages first so
	// slow remote worker RPCs never add latency ahead of chat:main replies).
	targets := make([]string, 0, len(plan.deliveries))
	for target := range plan.deliveries {
		targets = append(targets, target)
	}
	routerHasHuman := len(fromHuman(plan.deliveries[routerName])) > 0
	sort.Slice(targets, func(i, j int) bool {
		if routerHasHuman {
			if targets[i] == routerName {
				return true
			}
			if targets[j] == routerName {
				return false
			}
		}
		return targets[i] < targets[j]
	})
	for _, target := range targets {
		list := plan.deliveries[target]
		if target == routerName && (routerAckActed || !localOK || sp.handingOver() || sp.dreaming() || sp.isHubUpdating()) {
			continue // events wait for local herdr recovery, ack retry/handoff, fresh session, or hub restart
		}
		a, alive := live[target]
		if !alive {
			if target == routerName {
				sp.ensureRouter(ctx)
			} else {
				sp.mu.Lock()
				w := sp.st.Workers[target]
				wMachine := ""
				if w != nil {
					wMachine = w.Machine
					if wMachine == "" && w.PaneID != "" {
						wMachine = machineOf(w.PaneID)
					}
				}
				sp.mu.Unlock()
				if w != nil && !answered[wMachine] {
					continue // worker's machine herdr is mid-restart; keep queued
				}
				sp.rerouteToRouter(target, list)
			}
			continue
		}
		if target == routerName && a.Status == "blocked" {
			sp.trustOwnDir(ctx, a.Pane)
		}
		// Nothing is typed over a dialog or into an agent that is still
		// starting. Otherwise a message goes in mid-turn: Claude, Codex and agy
		// queue typed input and pick it up between steps, so corrections and
		// questions arrive now rather than after the current step. Collie's
		// other events (reports, timers) batch up while it works; the human's
		// own messages don't wait.
		if !sp.agentReadyForDelivery(ctx, target, a) {
			continue
		}
		retrying := false
		if target == routerName {
			sp.mu.Lock()
			retrying = sp.routerRetrying
			sp.mu.Unlock()
		}
		routerBusy := target == routerName && (a.Status == "working" || retrying) && !routerStale
		if routerBusy {
			if list = fromHuman(list); len(list) == 0 {
				continue
			}
		}
		if target == routerName {
			if wait := sp.routerDebounceRemaining(list, now); wait > 0 {
				sp.mu.Lock()
				sp.scheduleRouterDebounceWakeLocked(wait, now)
				sp.mu.Unlock()
				continue
			}
			if !routerBusy && sp.maybeRotateIdleColdRouter(ctx, live, routerStale, now) {
				continue
			}
			sp.deliverWithLive(ctx, target, list, &a, routerStale)
		} else {
			sp.deliverWithLive(ctx, target, list, nil, false)
		}
	}
	return routerStale
}

// finalizeTickMaintenance executes Phase 5 of tick() outside Super.mu:
// settles an idle router, runs handover/dream/routine checks, runs the stall
// watchdog, and schedules lossless worker hibernation GC.
func (sp *Super) finalizeTickMaintenance(parent, ctx context.Context, live map[string]liveAgent, answered map[string]bool, plan *tickPlan, routerStale bool, now time.Time) {
	if a, ok := live[routerName]; ok && (a.Status == "done" || a.Status == "idle" || routerStale) {
		sp.routerSettled(ctx, a.Pane)
	}
	hasRouterDeliveries := len(plan.deliveries[routerName]) > 0
	sp.checkHandoverAt(ctx, live, hasRouterDeliveries, now)
	sp.checkDream(ctx, live, hasRouterDeliveries, routerStale)
	sp.checkRoutines(ctx, live, hasRouterDeliveries)

	// Watchdog & lossless worker hibernation GC.
	sp.watchdogAt(ctx, live, plan.routerAlive, routerStale, now)
	sp.maybeRunWorkerGC(parent, live, answered, now)
}

// reconcileLiveBypassFlags inspects unverified native CLI (agy/claude/codex)
// router and worker panes in bypass mode via herdr's pane.process_info.
// When herdr restarted and restored a bare resume command (such as
// `agy --conversation <id>`) without bypass/model flags, idle panes are
// losslessly relaunched with full flags immediately while active panes are
// flagged to self-heal as soon as their current turn settles.
// Returns true if the router pane was relaunched during this tick.
func (sp *Super) reconcileLiveBypassFlags(ctx context.Context, live map[string]liveAgent, localOK bool, now time.Time) bool {
	if sp == nil || sp.s == nil || sp.s.herdr == nil {
		return false
	}
	type target struct {
		isRouter    bool
		name        string
		pane        string
		kind        string
		status      string
		session     string
		wantModel   string
		needsHeal   bool
		canRelaunch bool
	}
	var checkList []target

	sp.mu.Lock()
	eff := sp.effectiveRouterSettingsLocked()
	if eff.AskPermissions {
		sp.mu.Unlock()
		return false
	}
	if ra, ok := live[routerName]; ok && localOK && ra.Pane != "" && !sp.routerLaunching && !ra.LaunchPending {
		if sp.routerNeedsBypassRelaunch && sp.routerBypassPane != "" && sp.routerBypassPane != ra.Pane {
			// A newer router pane already replaced the pane that needed bypass self-heal.
			sp.routerNeedsBypassRelaunch = false
			sp.routerBypassPane = ""
			sp.routerBypassSession = ""
		}
		rk := kinds[ra.Kind]
		if rk == "" {
			rk = kinds[eff.RouterKind]
		}
		needsHeal := sp.routerNeedsBypassRelaunch && (sp.routerBypassPane == "" || sp.routerBypassPane == ra.Pane)
		if isStandaloneCustomKind(eff.RouterKind) {
			// Standalone plugin router is managed by its plugin manifest rather than native CLI relaunch.
		} else if isNativeBypassCheckedKind(rk) && (needsHeal || !sp.bypassVerified[ra.Pane]) {
			idle := (ra.Status == "idle" || ra.Status == "done") && sp.routerAskedAt.IsZero() && !sp.routerRetrying
			sess := strings.TrimSpace(ra.Session)
			if sess == "" && needsHeal && sp.routerBypassSession != "" {
				sess = sp.routerBypassSession
			}
			checkList = append(checkList, target{
				isRouter:    true,
				name:        routerName,
				pane:        ra.Pane,
				kind:        rk,
				status:      ra.Status,
				session:     sess,
				wantModel:   strings.TrimSpace(eff.RouterModel),
				needsHeal:   needsHeal,
				canRelaunch: idle,
			})
		}
	}
	for _, w := range sp.st.Workers {
		if w == nil || w.Ended || w.Hibernating || w.Stopped || w.PaneID == "" || sp.bypassRelaunching[w.Name] {
			continue
		}
		a, alive := live[w.Name]
		if !alive || a.Pane == "" || a.LaunchPending {
			continue
		}
		if isStandaloneCustomKind(w.Kind) {
			continue
		}
		wk := kinds[a.Kind]
		if wk == "" {
			wk = kinds[w.Kind]
		}
		if !isNativeBypassCheckedKind(wk) {
			continue
		}
		needs := sp.workerNeedsBypassRelaunch[w.Name]
		if !needs && sp.bypassVerified[a.Pane] {
			continue
		}
		sess := strings.TrimSpace(a.Session)
		if sess == "" {
			sess = strings.TrimSpace(w.Session)
		}
		idle := (a.Status == "idle" || a.Status == "done") && (w.Status == "idle" || w.Status == "done") && sess != ""
		checkList = append(checkList, target{
			name:        w.Name,
			pane:        a.Pane,
			kind:        wk,
			status:      a.Status,
			session:     sess,
			needsHeal:   needs,
			canRelaunch: idle,
		})
	}
	sp.mu.Unlock()

	routerRelaunched := false
	for _, c := range checkList {
		drifted := c.needsHeal
		if !drifted {
			pctx, pcancel := context.WithTimeout(ctx, 3*time.Second)
			pi, err := sp.s.herdr.ProcessInfo(pctx, c.pane)
			pcancel()
			if err != nil {
				continue
			}
			var matched *PaneProcess
			for i := range pi.ForegroundProcesses {
				if matchesNativeAgentProcess(c.kind, pi.ForegroundProcesses[i]) {
					matched = &pi.ForegroundProcesses[i]
					break
				}
			}
			if matched == nil {
				continue
			}
			argv := processArgv(*matched)
			if len(argv) == 0 {
				continue
			}
			if c.session == "" {
				c.session = explicitSessionArg(c.kind, argv)
			}
			drifted = liveArgvMissingBypass(c.kind, argv)
			if !drifted && c.isRouter {
				drifted = liveArgvBareRestoreMissingModel(c.kind, c.wantModel, argv)
			}
			if !drifted {
				sp.mu.Lock()
				if sp.bypassVerified == nil {
					sp.bypassVerified = map[string]bool{}
				}
				sp.bypassVerified[c.pane] = true
				sp.mu.Unlock()
				continue
			}
			log.Printf("bypass self-heal: detected stripped launch flags on %s (%s, pane=%s, status=%s, argv=%q)", c.name, c.kind, c.pane, c.status, strings.Join(argv, " "))
		}
		if c.isRouter {
			if c.canRelaunch {
				relaunched, retired, keep := sp.relaunchRouterWithFlagsResult(ctx, c.pane, c.kind, c.session)
				if relaunched || (retired && (keep == "" || live[routerName].Pane == c.pane)) {
					routerRelaunched = true
				}
			} else {
				if obsolete, reason, keep := sp.checkRouterSessionObsolete(ctx, c.pane, c.kind, c.session); obsolete {
					log.Printf("bypass self-heal: skipped deferring obsolete router (%s): pane=%s session=%s keep=%s", reason, c.pane, c.session, keep)
					sp.clearRouterBypassState(c.pane)
					continue
				}
				sp.mu.Lock()
				sp.routerNeedsBypassRelaunch = true
				sp.routerBypassPane = c.pane
				sp.routerBypassSession = c.session
				sp.mu.Unlock()
			}
		} else {
			if c.canRelaunch {
				sp.relaunchWorkerWithBypass(ctx, c.name, c.pane, c.kind, c.session)
			} else {
				sp.mu.Lock()
				if sp.workerNeedsBypassRelaunch == nil {
					sp.workerNeedsBypassRelaunch = map[string]bool{}
				}
				sp.workerNeedsBypassRelaunch[c.name] = true
				sp.mu.Unlock()
			}
		}
	}
	return routerRelaunched
}

// isStandaloneCustomKind reports whether rawKind names a non-built-in
// standalone agent plugin (e.g. a derived custom TUI plugin with detect_as="codex").
func isStandaloneCustomKind(rawKind string) bool {
	k := strings.ToLower(strings.TrimSpace(rawKind))
	if k == "" {
		return false
	}
	_, builtin := kinds[k]
	return !builtin
}

// isCustomCodexTargetLocked reports whether target (router or worker) runs
// Codex through a custom TUI plugin or built-in engine command override rather
// than Herdr's native `agent.start --kind codex` path. Caller holds sp.mu.
func (sp *Super) isCustomCodexTargetLocked(target string, a liveAgent) (custom bool, needLocalOverrideCheck bool) {
	if sp == nil {
		return false, false
	}
	if sp.s != nil && sp.s.isCustomCommandPane(a.Pane) {
		return true, false
	}
	if target == routerName {
		rk := strings.ToLower(strings.TrimSpace(sp.effectiveRouterSettingsLocked().RouterKind))
		if isStandaloneCustomKind(rk) {
			return true, false
		}
		if kinds[rk] == "codex" {
			if ov, ok := sp.st.Settings.EngineOverrides["codex"]; ok && strings.TrimSpace(ov.Command) != "" {
				return true, false
			}
			return false, true
		}
		return false, false
	}
	if w := sp.st.Workers[target]; w != nil {
		if sp.s != nil && sp.s.isCustomCommandPane(w.PaneID) {
			return true, false
		}
		if isStandaloneCustomKind(w.Kind) {
			return true, false
		}
		if kinds[strings.ToLower(strings.TrimSpace(w.Kind))] == "codex" {
			if ov, ok := sp.st.Settings.EngineOverrides["codex"]; ok && strings.TrimSpace(ov.Command) != "" {
				return true, false
			}
			if w.Machine == "" && machineOf(firstNonEmpty(a.Pane, w.PaneID)) == "" {
				return false, true
			}
		}
	}
	return false, false
}

func (sp *Super) isCustomCodexTarget(target string, a liveAgent) bool {
	if sp == nil {
		return false
	}
	sp.mu.Lock()
	custom, checkLocal := sp.isCustomCodexTargetLocked(target, a)
	sp.mu.Unlock()
	if custom {
		return true
	}
	if checkLocal && sp.s != nil && sp.s.localBuiltinOverridePlugin("codex") != nil {
		return true
	}
	return false
}

// agentReadyForAckLocked reports whether a live agent pane is ready for
// post-delivery consumption ACK verification. Caller holds sp.mu.
func (sp *Super) agentReadyForAckLocked(target string, a liveAgent) bool {
	if a.Kind == "" || a.Status == "blocked" || a.LaunchPending {
		return false
	}
	if a.Ready {
		return true
	}
	if a.Status == "unknown" || a.Status == "starting" || a.Status == "" {
		return false
	}
	if a.Kind != "codex" {
		return true
	}
	if a.Status == "done" {
		return true
	}
	custom, checkLocal := sp.isCustomCodexTargetLocked(target, a)
	if custom {
		return true
	}
	if checkLocal && sp.s != nil && sp.s.localBuiltinOverridePlugin("codex") != nil {
		return true
	}
	return false
}

// agentReadyForDelivery reports whether a live agent pane can safely receive a
// queued prompt on this tick. For custom Codex TUI plugins / overrides launched
// via shell input (HERDR_AGENT=codex), Herdr reports launch_pending=false and
// agent_status=idle|done with interactive_ready=false; once the detection
// screen is verified free of dialogs, auth walls, and boot banners, delivery
// proceeds reliably without stalling on interactive_ready.
func (sp *Super) agentReadyForDelivery(ctx context.Context, target string, a liveAgent) bool {
	if a.Kind == "" || a.Status == "blocked" || a.LaunchPending {
		return false
	}
	if a.Ready {
		return true
	}
	if a.Status == "unknown" || a.Status == "starting" || a.Status == "" {
		return false
	}
	if a.Kind != "codex" {
		return true
	}
	isCustom := sp.isCustomCodexTarget(target, a)
	if isCustom && sp.s != nil && sp.s.herdr != nil && a.Pane != "" {
		sp.s.herdr.MarkCustomCommand(a.Pane)
	}
	if isCustom && a.Status == "working" {
		return true
	}
	if target != routerName && a.Status == "working" {
		if _, stale := sp.workerStalePane(target); stale {
			return true
		}
	}
	if a.Status != "idle" && a.Status != "done" {
		return false
	}
	// Check live detection screen when Herdr leaves interactive_ready=false so
	// we never paste into a trust/approval dialog, auth wall, or booting TUI.
	var screen string
	var hasScreen bool
	if a.Pane != "" && sp.s != nil && sp.s.herdr != nil {
		rctx, rcancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		rr, rerr := sp.s.herdr.Read(rctx, a.Pane, "detection", "text", 0)
		rcancel()
		if rerr == nil && strings.TrimSpace(rr.Text) != "" {
			screen = rr.Text
			hasScreen = true
		}
	}
	if hasScreen {
		if screenAsks(screen) {
			return false
		}
		var authOpts cliAuthDetectOptions
		if target == routerName {
			authOpts = sp.routerAuthDetectOptions()
		} else {
			sp.mu.Lock()
			w := sp.st.Workers[target]
			sp.mu.Unlock()
			authOpts = sp.workerAuthDetectOptions(w)
		}
		if _, isAuth := detectCLIAuthWallEx(screen, authOpts); isAuth {
			return false
		}
		if screenLooksCodexBooting(screen) {
			return false
		}
	}
	if isCustom || a.Status == "done" {
		return true
	}
	// Native built-in Codex still in "idle" with interactive_ready=false:
	// require positive screen confirmation of the live interactive composer.
	return hasScreen && screenLooksCodexReady(screen)
}

// fromHuman keeps what the human said in the chat.
func fromHuman(list []*Trigger) []*Trigger {
	var out []*Trigger
	for _, t := range list {
		if t != nil && t.Source == "chat" {
			out = append(out, t)
		}
	}
	return out
}

const (
	routerTriggerPrioHumanMain  = 0
	routerTriggerPrioHumanOther = 1
	routerTriggerPrioNormal     = 2
	routerTriggerPrioLow        = 3

	routerLowPrioDeferMaxAge = 3 * time.Minute
	maxDeliverBatchSize      = 20

	// Dual-track & typing-aware router coalescing windows:
	// - Option picks: 0ms immediate dispatch
	// - Web human: ~1s quiet window, auto-extended while typing/uploading (cap 7s)
	// - External channel human (Feishu, bridges): 1.8s quiet window (cap 4.5s)
	// - Non-human events (worker/timer/watchdog/peer/webhook): 3.5s quiet window (cap 6s)
	routerDebounceBackground       = 3500 * time.Millisecond
	routerDebounceBackgroundMax    = 6 * time.Second
	routerDebounceExternalHuman    = 1800 * time.Millisecond
	routerDebounceExternalHumanMax = 4500 * time.Millisecond
	routerDebounceWebHuman         = 1000 * time.Millisecond
	routerDebounceWebHumanMax      = 7 * time.Second
	routerTypingTTL                = 2200 * time.Millisecond
)

type routerDeliveryTrack int

const (
	routerTrackOptionPick routerDeliveryTrack = iota
	routerTrackWebHuman
	routerTrackExternalHuman
	routerTrackBackground
)

func routerTriggerTrack(t *Trigger) routerDeliveryTrack {
	if t == nil || t.Source != "chat" {
		return routerTrackBackground
	}
	if t.Immediate || strings.HasPrefix(t.Text, "[The human picked option \"") {
		return routerTrackOptionPick
	}
	if t.Channel != "" || cleanSourceLabel(t.SourceLabel) != "" || (t.From != "" && t.From != "you" && t.From != "human") {
		return routerTrackExternalHuman
	}
	return routerTrackWebHuman
}

// routerDeliveryWait returns how long the router should hold a queued batch to
// coalesce bursts before waking up, or 0 when ready to deliver immediately.
func routerDeliveryWait(list []*Trigger, typingUntil, now time.Time) time.Duration {
	if len(list) == 0 {
		return 0
	}
	var (
		hasWeb, hasExt, hasBg bool
		webFirst, webLast     time.Time
		extFirst, extLast     time.Time
		bgFirst, bgLast       time.Time
	)
	updateBounds := func(ts time.Time, has *bool, first, last *time.Time) {
		if ts.IsZero() {
			return
		}
		if !*has {
			*has = true
			*first, *last = ts, ts
			return
		}
		if ts.Before(*first) {
			*first = ts
		}
		if ts.After(*last) {
			*last = ts
		}
	}
	for _, t := range list {
		if t == nil {
			continue
		}
		switch routerTriggerTrack(t) {
		case routerTrackOptionPick:
			return 0
		case routerTrackWebHuman:
			updateBounds(t.At, &hasWeb, &webFirst, &webLast)
		case routerTrackExternalHuman:
			updateBounds(t.At, &hasExt, &extFirst, &extLast)
		default:
			updateBounds(t.At, &hasBg, &bgFirst, &bgLast)
		}
	}
	windowWait := func(first, last time.Time, quiet, maxWait time.Duration, activeUntil time.Time) time.Duration {
		capAt := first.Add(maxWait)
		if !now.Before(capAt) {
			return 0
		}
		due := last.Add(quiet)
		if !activeUntil.IsZero() && activeUntil.After(due) {
			due = activeUntil
		}
		if due.After(capAt) {
			due = capAt
		}
		if !now.Before(due) {
			return 0
		}
		return due.Sub(now)
	}
	if hasWeb || hasExt {
		best := time.Duration(-1)
		if hasWeb {
			best = windowWait(webFirst, webLast, routerDebounceWebHuman, routerDebounceWebHumanMax, typingUntil)
		}
		if hasExt {
			w := windowWait(extFirst, extLast, routerDebounceExternalHuman, routerDebounceExternalHumanMax, time.Time{})
			if best < 0 || w < best {
				best = w
			}
		}
		if best < 0 {
			return 0
		}
		return best
	}
	if hasBg {
		return windowWait(bgFirst, bgLast, routerDebounceBackground, routerDebounceBackgroundMax, time.Time{})
	}
	return 0
}

func (sp *Super) routerDebounceRemaining(list []*Trigger, now time.Time) time.Duration {
	if sp == nil || len(list) == 0 {
		return 0
	}
	sp.mu.Lock()
	disabled := sp.routerDebounceDisabled
	typingUntil := sp.webTypingUntil
	sp.mu.Unlock()
	if disabled {
		return 0
	}
	return routerDeliveryWait(list, typingUntil, now)
}

func (sp *Super) wakeRouterLoop() {
	if sp == nil || sp.routerWakeCh == nil {
		return
	}
	select {
	case sp.routerWakeCh <- struct{}{}:
	default:
	}
}

func (sp *Super) scheduleRouterDebounceWakeLocked(wait time.Duration, now time.Time) {
	if sp == nil || sp.routerWakeCh == nil || sp.routerDebounceDisabled {
		return
	}
	if wait <= 0 {
		sp.wakeRouterLoop()
		return
	}
	due := now.Add(wait)
	if sp.routerDebounceTimer != nil && !sp.routerDebounceDueAt.IsZero() && !due.Before(sp.routerDebounceDueAt) {
		return
	}
	if sp.routerDebounceTimer != nil {
		sp.routerDebounceTimer.Stop()
	}
	sp.routerDebounceDueAt = due
	sp.routerDebounceTimer = time.AfterFunc(wait, sp.wakeRouterLoop)
}

func (sp *Super) stopRouterDebounceTimer() {
	if sp == nil {
		return
	}
	sp.mu.Lock()
	if sp.routerDebounceTimer != nil {
		sp.routerDebounceTimer.Stop()
		sp.routerDebounceTimer = nil
	}
	sp.routerDebounceDueAt = time.Time{}
	sp.mu.Unlock()
}

func (sp *Super) hasQueuedWebHumanLocked() bool {
	if sp == nil || sp.st == nil {
		return false
	}
	for _, t := range sp.st.Triggers {
		if t != nil && t.Status == "queued" && routerTriggerTrack(t) == routerTrackWebHuman {
			return true
		}
	}
	return false
}

// SetWebTyping updates the browser's active typing/uploading signal used to
// extend the Web human coalescing window (up to routerDebounceWebHumanMax).
// Clearing active while a Web human message is queued immediately pokes the
// router loop so dispatch happens without waiting for the next periodic tick.
func (sp *Super) SetWebTyping(active bool) {
	sp.setWebTypingAt(active, sp.now())
}

func (sp *Super) setWebTypingAt(active bool, now time.Time) {
	if sp == nil {
		return
	}
	sp.mu.Lock()
	wasActive := now.Before(sp.webTypingUntil)
	if active {
		sp.webTypingUntil = now.Add(routerTypingTTL)
		sp.mu.Unlock()
		return
	}
	sp.webTypingUntil = time.Time{}
	shouldWake := wasActive && sp.hasQueuedWebHumanLocked()
	sp.mu.Unlock()
	if shouldWake {
		sp.wakeRouterLoop()
	}
}

func isWorkerTurnFinishedTrigger(t *Trigger) bool {
	if t == nil || t.Source != "worker" {
		return false
	}
	if t.From != "" && strings.HasPrefix(t.Text, "worker "+t.From+" finished a turn.") {
		return true
	}
	return strings.HasPrefix(t.Text, "worker ") && strings.Contains(firstLine(t.Text), " finished a turn.")
}

func routerTriggerPriority(t *Trigger) int {
	if t == nil {
		return routerTriggerPrioLow
	}
	if t.Source == "chat" {
		if t.Thread == "" || t.Thread == mainThread {
			return routerTriggerPrioHumanMain
		}
		return routerTriggerPrioHumanOther
	}
	if t.Action == "candidate" || t.Source == "timer" || isWorkerTurnFinishedTrigger(t) {
		return routerTriggerPrioLow
	}
	return routerTriggerPrioNormal
}

// routerBatchForDelivery orders queued router triggers by priority (human chat:main
// first, then other human chat, then urgent/actionable events such as worker reports,
// BLOCKED, exits and system notices, and finally low-priority background pings) before
// applying the batch size cap. Whenever the router is being woken, ready low-priority
// events already sitting in the queue are piggybacked into the same batch rather than
// deferred into an artificial extra LLM turn; aged low-priority pings (>=
// routerLowPrioDeferMaxAge) sort ahead of fresh low-priority pings so burst truncation
// never starves them.
func routerBatchForDelivery(list []*Trigger, now time.Time, maxBatch int) []*Trigger {
	if len(list) == 0 {
		return nil
	}
	out := make([]*Trigger, 0, len(list))
	for _, t := range list {
		if t == nil {
			continue
		}
		out = append(out, t)
	}
	effPrio := func(t *Trigger) int {
		p := routerTriggerPriority(t)
		if p == routerTriggerPrioLow && !t.At.IsZero() && now.Sub(t.At) >= routerLowPrioDeferMaxAge {
			return routerTriggerPrioNormal
		}
		return p
	}
	sort.SliceStable(out, func(i, j int) bool {
		pi, pj := effPrio(out[i]), effPrio(out[j])
		if pi != pj {
			return pi < pj
		}
		return out[i].At.Before(out[j].At)
	})
	if maxBatch > 0 && len(out) > maxBatch {
		out = out[:maxBatch]
	}
	return out
}

func (sp *Super) rerouteToRouter(target string, list []*Trigger) {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	w := sp.st.Workers[target]
	if w != nil && !w.Ended && (w.Status == "starting" || time.Since(w.CreatedAt) < 2*time.Minute || sp.workerMissed[target] > 0) {
		return // still launching or transiently missing
	}
	for _, t := range list {
		t.Targets = replace(t.Targets, target, routerName)
	}
	sp.changedLocked()
}

func replace(list []string, from, to string) []string {
	out := []string{}
	for _, x := range list {
		if x == from {
			x = to
		}
		if !contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

const (
	defaultDeliverSpillRunes     = 700
	workerBriefDeliverSpillRunes = 6000
	// workerBriefFooterHeading is the plain heading that starts the local
	// collaboration notes appended after the task body of every Worker's
	// first brief. It is the stable anchor for the oversized-brief spill
	// logic and for the web drawer's prompt cleaner / agy transcript pairing.
	workerBriefFooterHeading = "Local collaboration notes"
	// workerBriefFooterMarker is the blank-line anchor immediately before
	// the footer heading.
	workerBriefFooterMarker = "\n\n" + workerBriefFooterHeading
)

func formatTriggerBody(target string, t *Trigger, bin string) string {
	bin = orStr(strings.TrimSpace(bin), "collie")
	text := strings.TrimSpace(t.Text)
	limit := defaultDeliverSpillRunes
	isWorkerSystem := target != routerName && t.Source == "system"
	if isWorkerSystem {
		limit = workerBriefDeliverSpillRunes
	}
	body := text
	runes := []rune(text)
	if len(runes) > limit {
		spillNote := fmt.Sprintf(" … [spilled; run `%s show %s`]", bin, t.ID)
		// For oversized worker initial briefs (>6000 runes), spill only the task body and
		// preserve the trailing collaboration footer so the worker never loses its
		// report/BLOCKED instructions.
		if isWorkerSystem {
			if idx := strings.Index(text, workerBriefFooterMarker); idx > 0 {
				head := []rune(text[:idx])
				foot := text[idx:]
				headLimit := limit - len([]rune(foot))
				if headLimit < 400 {
					headLimit = 400
				}
				if len(head) > headLimit {
					body = string(head[:headLimit]) + spillNote + foot
				}
			} else {
				body = string(runes[:limit]) + spillNote
			}
		} else {
			body = string(runes[:limit]) + spillNote
		}
	}
	if sc := cleanSourceContext(t.SourceContext); sc != "" {
		if body == "" {
			return "Quoted context:\n" + sc
		}
		return "Quoted context:\n" + sc + "\n\n" + body
	}
	return body
}

func formatDeliverPrompt(target string, fresh bool, sessionPreamble string, words int, bin string, list []*Trigger) string {
	bin = orStr(strings.TrimSpace(bin), "collie")
	// Worker agents receive a plain, task-first prompt: the spawn brief is
	// the task itself followed by local collaboration notes, and later
	// follow-ups use a light [collie] header. The Router keeps the historical
	// "[collie] N new event(s)" batch envelope exactly as before.
	if target != routerName {
		return formatWorkerDeliverPrompt(target, bin, list)
	}
	var b strings.Builder
	if fresh {
		b.WriteString(sessionPreamble)
		b.WriteString("\n")
	}
	if len(list) == 1 {
		b.WriteString("[collie] 1 new event\n")
	} else {
		fmt.Fprintf(&b, "[collie] %d new events (batched)\n", len(list))
	}
	for _, t := range list {
		fmt.Fprintf(&b, "\n#%s · %s · %s", t.ID, t.Thread, t.Source)
		if t.From != "" {
			fmt.Fprintf(&b, " · from %s", t.From)
		}
		if lbl := cleanSourceLabel(t.SourceLabel); lbl != "" {
			fmt.Fprintf(&b, " · via %s", lbl)
		}
		if tp := cleanTopic(t.Topic); tp != "" {
			fmt.Fprintf(&b, " · [topic: %s]", tp)
		}
		if t.Action == "candidate" {
			b.WriteString(" · candidate (act only if a rule or memory says so; otherwise stay silent)")
		}
		fmt.Fprintf(&b, " · %s\n", t.At.Format("15:04"))
		if tok := strings.TrimSpace(t.ApprovalToken); tok != "" {
			fmt.Fprintf(&b, "  [approval_token: %s — valid for one confirmed external send via --confirm=%s or --approval-token %s]\n", tok, tok, tok)
		}
		if timerID, rKinds := timerRunTargetsForTrigger(t); timerID != "" || len(rKinds) > 0 {
			fmt.Fprintf(&b, "  [if replying to this scheduled check, include `--re #%s`]\n", t.ID)
		}
		text := formatTriggerBody(target, t, bin)
		b.WriteString(indent(text, "  "))
		b.WriteString("\n")
	}
	if target == routerName {
		fmt.Fprintf(&b, "\nUse `%s reply` only when the human needs a response (usually ≤%d chars for plain updates).", bin, words)
	}
	return b.String()
}

// isWorkerInitialBrief reports whether a worker-directed trigger is the
// spawn-time first task brief. That brief is ingested as
// source=system/from=collie with the worker name as target and ref; no other
// worker-directed trigger shares the pair (send follow-ups are source
// "router", the stall watchdog is source "system" from "watchdog").
func isWorkerInitialBrief(t *Trigger) bool {
	return t != nil && t.Source == "system" && t.From == routerName
}

// formatWorkerDeliverPrompt renders prompts destined for a Worker agent
// without bracketed "[collie]" control headers or "#id · thread · source · from"
// metadata lines that tripped model safety classifiers as injected instructions.
// The lone initial brief is delivered verbatim (task body first, collaboration
// footer last); later follow-ups use a plain natural heading carrying only ref id.
func formatWorkerDeliverPrompt(target, bin string, list []*Trigger) string {
	if len(list) == 1 && isWorkerInitialBrief(list[0]) {
		return formatTriggerBody(target, list[0], bin)
	}
	var b strings.Builder
	if len(list) == 1 {
		t := list[0]
		fmt.Fprintf(&b, "Follow-up (ref #%s):\n%s\n", t.ID, formatTriggerBody(target, t, bin))
		return b.String()
	}
	fmt.Fprintf(&b, "Follow-ups (%d):\n", len(list))
	for _, t := range list {
		fmt.Fprintf(&b, "\nRef #%s:\n%s\n", t.ID, formatTriggerBody(target, t, bin))
	}
	return b.String()
}

// deliver submits pending triggers for one session as a single prompt.
func (sp *Super) deliver(ctx context.Context, target string, list []*Trigger) {
	sp.deliverWithLive(ctx, target, list, nil, false)
}

func (sp *Super) deliverWithLive(ctx context.Context, target string, list []*Trigger, routerLive *liveAgent, routerStale bool) {
	if target == routerName {
		list = routerBatchForDelivery(list, sp.now(), maxDeliverBatchSize)
	} else {
		list = append([]*Trigger(nil), list...)
		sort.SliceStable(list, func(i, j int) bool { return list[i].At.Before(list[j].At) })
		if len(list) > maxDeliverBatchSize {
			list = list[:maxDeliverBatchSize]
		}
	}
	if len(list) == 0 {
		return
	}
	sp.mu.Lock()
	fresh := target == routerName && sp.routerFresh
	words := sp.st.Settings.ReplyChars
	promptList := list
	var routerPane, routerKind, routerSession, routerDir string
	var wasMidTurn bool
	var freshRouterTurnBoundary bool
	if target == routerName {
		promptList = make([]*Trigger, len(list))
		for i, t := range list {
			if t == nil {
				continue
			}
			cp := *t
			if cleanTopic(cp.Topic) == "" {
				if tp := sp.workerEventTopicLocked(cp.Source, cp.From, cp.Ref); tp != "" {
					cp.Topic = tp
				}
			}
			promptList[i] = &cp
		}
		routerDir = sp.routerDir()
		routerKind = sp.effectiveRouterSettingsLocked().RouterKind
		routerPane = sp.routerWorkingPane
		if routerLive != nil {
			if routerLive.Pane != "" {
				routerPane = routerLive.Pane
			}
			if routerLive.Kind != "" {
				routerKind = routerLive.Kind
			}
			routerSession = routerLive.Session
			wasMidTurn = routerLive.Status == "working" && !routerStale
			freshRouterTurnBoundary = !wasMidTurn && (routerLive.Status == "idle" || routerLive.Status == "done" || routerStale)
		}
		routerKind = normalizeRouterLiveKind(routerKind)
	}
	var targetWorker *Worker
	var prevBase workerTurnBaseline
	if target != routerName {
		if w := sp.st.Workers[target]; w != nil && !w.Ended {
			cp := *w
			targetWorker = &cp
		}
		prevBase = sp.workerBaseline[target]
	}
	sp.mu.Unlock()

	preRouterUserCnt := 0
	if target == routerName {
		preRouterUserCnt = sp.readRouterTranscriptSnap(sp.s, routerKind, routerSession, routerPane, routerDir).userCount
	}
	var preBase workerTurnBaseline
	if targetWorker != nil {
		preBase = sp.captureLocalWorkerBaseline(ctx, targetWorker)
		if preBase.lastTurnID == "" && prevBase.lastTurnID != "" {
			preBase.lastTurnID = prevBase.lastTurnID
		}
		if preBase.lastAssistantAt == 0 && prevBase.lastAssistantAt > 0 {
			preBase.lastAssistantAt = prevBase.lastAssistantAt
		}
		if preBase.lastActivityAt == 0 && prevBase.lastActivityAt > 0 {
			preBase.lastActivityAt = prevBase.lastActivityAt
		}
		if preBase.msgCount == 0 && prevBase.msgCount > 0 {
			preBase.msgCount = prevBase.msgCount
		}
		if preBase.rawAssistantCount == 0 && prevBase.rawAssistantCount > 0 {
			preBase.rawAssistantCount = prevBase.rawAssistantCount
		}
	}

	preamble := ""
	if fresh {
		preamble = sp.sessionStart()
	}
	bin := sp.binForTarget(target)
	prompt := formatDeliverPrompt(target, fresh, preamble, words, bin, promptList)

	var deliverAfterEntryNum int64
	if target == routerName {
		sp.mu.Lock()
		if n := len(sp.st.Entries); n > 0 && sp.st.Entries[n-1] != nil {
			deliverAfterEntryNum = idNum(sp.st.Entries[n-1].ID)
		}
		if sp.routerDelivering == nil {
			sp.routerDelivering = map[string]bool{}
		}
		for _, t := range list {
			if t != nil && t.ID != "" {
				sp.routerDelivering[t.ID] = true
			}
		}
		sp.mu.Unlock()
		defer func() {
			sp.mu.Lock()
			for _, t := range list {
				if t != nil && t.ID != "" {
					delete(sp.routerDelivering, t.ID)
				}
			}
			sp.mu.Unlock()
		}()
	}

	err := sp.s.herdr.Prompt(ctx, target, prompt)
	var he *HerdrError
	if err != nil && target == routerName && errors.As(err, &he) && isAgentBlockedWorkingErr(he) {
		if pane, stale := sp.routerStalePane(); stale && pane != "" {
			if err2 := sp.s.herdr.PromptPaneDirect(ctx, pane, prompt); err2 == nil {
				log.Printf("deliver to %s: recovered from stale working status on %s via direct dispatch", target, pane)
				routerPane = pane
				wasMidTurn = false
				freshRouterTurnBoundary = true
				err = nil
			} else {
				err = err2
			}
		}
	} else if err != nil && target != routerName && errors.As(err, &he) && (isAgentBlockedWorkingErr(he) || he.Code == "agent_not_ready") {
		if pane, stale := sp.workerStalePane(target); stale && pane != "" {
			if err2 := sp.s.herdr.PromptPaneDirect(ctx, pane, prompt); err2 == nil {
				log.Printf("deliver to %s: recovered from stale working status on %s via direct dispatch", target, pane)
				err = nil
			} else {
				err = err2
			}
		}
	}
	if err != nil && errors.As(err, &he) && (he.Code == "agent_blocked" || he.Code == "agent_not_ready") {
		return
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if err != nil {
		log.Printf("deliver to %s: %v", target, err)
		return
	}
	if fresh {
		sp.routerFresh = false
		sp.routerPrevUnflushed = nil
		sp.resetRouterBaselineLocked(true)
	}
	if target == routerName {
		now := sp.now()
		sp.cancelRouterRetryLocked()
		sp.routerStaleWorking = false
		sp.routerIdleScreen = screenMark{}
		sp.routerIdleSince = time.Time{}
		sp.routerWorkingSince = now
		hasChat := false
		deliveredIDs := make([]string, 0, len(list))
		for _, t := range list {
			if t.ID != "" {
				deliveredIDs = append(deliveredIDs, t.ID)
			}
			if t.Source == "chat" {
				hasChat = true
			}
		}
		if hasChat {
			sp.routerSilentAck = nil
			sp.clearMissedForTriggersLocked(deliveredIDs)
		}
		sp.routerRestoredTurn = nil
		startNewTurn := sp.routerAskedAt.IsZero() || (freshRouterTurnBoundary && len(sp.routerPendingAck) == 0)
		if startNewTurn {
			sp.routerAskedAt = now // a message mid-turn keeps the turn's start
			sp.routerAskedChat = hasChat
			sp.routerTurnTriggers = deliveredIDs
			sp.routerTurnDeliverAfter = make(map[string]int64, len(deliveredIDs))
			sp.routerTurnPane = routerPane
			sp.routerTurnSession = routerSession
			sp.routerTurnPreUserCnt = preRouterUserCnt
		} else {
			if hasChat {
				sp.routerAskedChat = true
			}
			if routerPane != "" {
				sp.routerTurnPane = routerPane
			}
			if routerSession != "" {
				sp.routerTurnSession = routerSession
			}
			sp.routerTurnTriggers = append(sp.routerTurnTriggers, deliveredIDs...)
			if len(sp.routerTurnTriggers) > 40 {
				sp.routerTurnTriggers = append([]string(nil), sp.routerTurnTriggers[len(sp.routerTurnTriggers)-40:]...)
			}
			if sp.routerTurnDeliverAfter == nil {
				sp.routerTurnDeliverAfter = make(map[string]int64, len(deliveredIDs))
			}
		}
		for _, id := range deliveredIDs {
			sp.routerTurnDeliverAfter[id] = deliverAfterEntryNum
		}
		sp.saveActiveTurnCheckpointLocked()
		sp.recordRouterPromptLocked(prompt)
		sp.routerAckSeq++
		sp.routerPendingAck = append(sp.routerPendingAck, pendingRouterDelivery{
			seq:         sp.routerAckSeq,
			deliveredAt: now,
			paneID:      routerPane,
			kind:        routerKind,
			session:     routerSession,
			prompt:      prompt,
			triggerIDs:  append([]string(nil), deliveredIDs...),
			preUserCnt:  preRouterUserCnt,
			wasMidTurn:  wasMidTurn,
		})
		log.Printf("router delivered: triggers=%v pane=%s mid_turn=%v pre_user=%d", deliveredIDs, routerPane, wasMidTurn, preRouterUserCnt)
	}
	if target != routerName {
		now := sp.now()
		sp.touchWorkerActivityLocked(target, now, true)
		sp.cancelWorkerRetryLocked(target)
		sp.initWorkerRetryMapsLocked()
		delete(sp.workerStaleWorking, target)
		delete(sp.workerBgCheckAt, target)
		delete(sp.workerWatchdog, target)
		delete(sp.lastScreen, target)
		sp.markWorkerPostReportWorkLocked(target)
		sp.workerPromptAt[target] = now
		sp.workerTurnAt[target] = now
		preBase.deliveredAt = now
		preBase.resumed = false
		sp.workerBaseline[target] = preBase
		paneID := ""
		if w := sp.st.Workers[target]; w != nil && !w.Ended {
			paneID = w.PaneID
			if w.Status == "error" || w.Status == "retrying" || w.Status == "waiting" {
				w.Status = "idle"
			}
			w.LastError = ""
			w.RetryCount = 0
		}
		deliveredIDs := make([]string, 0, len(list))
		for _, t := range list {
			if t != nil && t.ID != "" {
				deliveredIDs = append(deliveredIDs, t.ID)
				if t.Source == "timer" {
					sp.markTimerRunDispatchedLocked(t, target, firstLine(t.Text), now)
				}
			}
		}
		sp.recordWorkerPromptLocked(target, prompt)
		sp.workerPendingAck[target] = pendingWorkerDelivery{
			deliveredAt: now,
			prompt:      prompt,
			paneID:      paneID,
			preUserCnt:  preBase.userCount,
			triggerIDs:  deliveredIDs,
		}
	}
	for _, t := range list {
		t.Targets = remove(t.Targets, target)
		if len(t.Targets) == 0 {
			t.Status = "delivered"
		}
	}
	sp.changedLocked()
}

func remove(list []string, v string) []string {
	out := list[:0:0]
	for _, x := range list {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func indent(s, p string) string {
	return p + strings.ReplaceAll(s, "\n", "\n"+p)
}

// ---------------------------------------------------------------- watchdog

// workerWatchdogThreshold returns the stall threshold for a worker's Nth
// reminder within the same continuous working turn, backing off exponentially
// (for the default 12m base: 12m → 30m → 60m, capped at 60m).
func workerWatchdogThreshold(base time.Duration, alerts int) time.Duration {
	if base <= 0 {
		return 0
	}
	switch {
	case alerts <= 0:
		return base
	case alerts == 1:
		return base * 5 / 2
	default:
		return base * 5
	}
}

// watchdog is the external control loop: it restarts the router when work is
// waiting and flags workers that look stuck (screen unchanged while working).
func (sp *Super) watchdog(ctx context.Context, live map[string]liveAgent, routerAlive, routerStale bool) {
	sp.watchdogAt(ctx, live, routerAlive, routerStale, sp.now())
}

func (sp *Super) watchdogAt(ctx context.Context, live map[string]liveAgent, routerAlive, routerStale bool, now time.Time) {
	sp.mu.Lock()
	stall := time.Duration(sp.st.Settings.StallMinutes) * time.Minute
	var watch []*Worker
	for _, w := range sp.st.Workers {
		if !w.Ended && w.Status == "working" {
			watch = append(watch, w)
		}
	}
	sp.mu.Unlock()
	for _, w := range watch {
		a, ok := live[w.Name]
		if !ok {
			continue
		}
		res, err := sp.s.herdr.Read(ctx, a.Pane, "detection", "text", 0)
		if err != nil {
			continue
		}
		if wall, ok := detectCLIAuthWallEx(res.Text, sp.workerAuthDetectOptions(w)); ok {
			if sp.confirmAuthWall(w.Name, a.Pane, wall, now) {
				sp.failWorkerCLIAuthWall(ctx, w, wall)
			}
			continue
		}
		if msg, ok := detectWorkerHardQuotaScreen(res.Text, w.Task); ok {
			// Hard quota exhaustion cannot be fixed by the CLI's built-in retries;
			// abort early so the Router can switch to a backup engine.
			if sp.confirmAuthWall(w.Name, a.Pane, cliAuthWall{Rule: workerHardQuotaRule, Reason: msg}, now) {
				sp.failWorkerHardQuota(ctx, w, msg)
			}
			continue
		}
		if errInfo, ok := sp.detectWorkerStaleAPIError(ctx, w, res.Text, a.TerminalTitle); ok {
			if sp.confirmAuthWall(w.Name, a.Pane, cliAuthWall{Rule: workerStaleAPIErrorRule, Reason: errInfo.Message}, now) {
				screenHash := progressHash(res.Text)
				sp.mu.Lock()
				if cur := sp.st.Workers[w.Name]; cur == w && !w.Stopped && !w.Ended && w.Status == "working" {
					sp.handleWorkerStaleWorkingErrorLocked(w, a.Pane, errInfo, screenHash, now)
				}
				sp.mu.Unlock()
			}
			continue
		}
		sp.clearAuthWallPending(w.Name)
		h := progressHash(res.Text)
		var fireMins int
		sp.mu.Lock()
		sp.observeWorkerPostReportScreenLocked(w.Name, a.Pane, res, now)
		if sp.lastScreen == nil {
			sp.lastScreen = map[string]screenMark{}
		}
		if sp.workerWatchdog == nil {
			sp.workerWatchdog = map[string]workerWatchdogState{}
		}
		turnAt := sp.workerTurnAt[w.Name]
		ws := sp.workerWatchdog[w.Name]
		if (!turnAt.IsZero() && !ws.turnAt.Equal(turnAt)) || (!w.ReportAt.IsZero() && !ws.lastAlertAt.IsZero() && w.ReportAt.After(ws.lastAlertAt)) {
			ws = workerWatchdogState{turnAt: turnAt}
		} else if ws.turnAt.IsZero() && !turnAt.IsZero() {
			ws.turnAt = turnAt
		}
		m := sp.lastScreen[w.Name]
		if m.hash != h {
			sp.lastScreen[w.Name] = screenMark{hash: h, since: now}
			sp.workerWatchdog[w.Name] = ws
			sp.mu.Unlock()
			continue
		}
		threshold := workerWatchdogThreshold(stall, ws.alerts)
		if threshold > 0 && now.Sub(m.since) >= threshold && (ws.lastAlertAt.IsZero() || now.Sub(ws.lastAlertAt) >= threshold) {
			ws.alerts++
			ws.lastAlertAt = now
			sp.workerWatchdog[w.Name] = ws
			m.flag = true
			sp.lastScreen[w.Name] = m
			fireMins = int(now.Sub(m.since).Minutes())
			if minTh := int(threshold.Minutes()); fireMins < minTh {
				fireMins = minTh
			}
		}
		sp.mu.Unlock()
		if fireMins > 0 {
			sp.Ingest("system", w.Thread, "watchdog",
				fmt.Sprintf("watchdog: worker %s has shown no visible progress for %d min while 'working'. Inspect with `%s show %s`; send guidance, stop it, or tell the human.", w.Name, fireMins, sp.cliBin(), w.Name), "", "", w.Name)
		}
	}
	sp.watchStartingWorkersAt(ctx, live, now)
	sp.watchRouter(ctx, live, stall, routerStale, now)
}

func (sp *Super) hasStartingRecoveryPending() bool {
	if sp == nil {
		return false
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	return sp.startingRecoveryPending
}

// recoverStartingWorkers reconciles DB-loaded workers stuck in "starting"
// across a Hub restart. For each non-ended, non-stopped starting worker whose
// machine answered, it locates the surviving herdr pane by PaneID, WorkspaceID,
// or workspace label (ws.Label == w.Name && machineOf(ws.ID) == w.Machine):
//   - Found: re-binds PaneID/WorkspaceID, calls agent.rename + herdr.Remember,
//     reads detection screen, and handles auth wall (fail), blocked/screenAsks
//     (workerSettled blocked=true), or adopts its live status.
//   - Not found: converges to failed/StartupFailed=true and notifies the Router.
func (sp *Super) recoverStartingWorkers(ctx context.Context) {
	if sp == nil || sp.s == nil || sp.s.herdr == nil || sp.st == nil {
		return
	}
	sp.mu.Lock()
	var candidates []*Worker
	claimedPane := map[string]string{}
	claimedWS := map[string]string{}
	for _, w := range sp.st.Workers {
		if w == nil || w.Ended || w.Stopped {
			continue
		}
		if w.PaneID != "" {
			claimedPane[w.PaneID] = w.Name
		}
		if w.WorkspaceID != "" {
			claimedWS[w.WorkspaceID] = w.Name
		}
		if w.Status == "starting" && !sp.isWorkerSpawningLocked(w) {
			candidates = append(candidates, w)
		}
	}
	if len(candidates) == 0 {
		sp.startingRecoveryPending = false
		sp.mu.Unlock()
		return
	}
	sp.mu.Unlock()

	qctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	agents, answered, agentsErr := sp.s.herdr.AgentsWithStatus(qctx)
	if agentsErr != nil {
		sp.mu.Lock()
		sp.startingRecoveryPending = true
		sp.mu.Unlock()
		return
	}
	wss, wsErr := sp.s.herdr.Workspaces(qctx)
	panes, paneErr := sp.s.herdr.Panes(qctx)
	if wsErr != nil && paneErr != nil {
		sp.mu.Lock()
		sp.startingRecoveryPending = true
		sp.mu.Unlock()
		return
	}

	agentByPane := make(map[string]Agent, len(agents))
	agentByNameMachine := make(map[string]Agent, len(agents))
	agentsByWS := make(map[string][]Agent, len(agents))
	for _, a := range agents {
		if a.PaneID != "" {
			agentByPane[a.PaneID] = a
		}
		if a.WorkspaceID != "" {
			agentsByWS[a.WorkspaceID] = append(agentsByWS[a.WorkspaceID], a)
		}
		if a.Name != nil && *a.Name != "" {
			agentByNameMachine[*a.Name+"\x00"+machineOf(a.PaneID)] = a
		}
	}
	paneByID := make(map[string]Pane, len(panes))
	panesByWS := make(map[string][]Pane, len(panes))
	for _, p := range panes {
		if p.ID != "" {
			paneByID[p.ID] = p
		}
		if p.WorkspaceID != "" {
			panesByWS[p.WorkspaceID] = append(panesByWS[p.WorkspaceID], p)
		}
	}

	now := sp.now()
	unanswered := false
	anyChanged := false

	for _, w := range candidates {
		sp.mu.Lock()
		if cur := sp.st.Workers[w.Name]; cur != w || w.Ended || w.Stopped || w.Status != "starting" || sp.isWorkerSpawningLocked(w) {
			sp.mu.Unlock()
			continue
		}
		wName := w.Name
		wCreatedAt := w.CreatedAt
		wPane := w.PaneID
		wWS := w.WorkspaceID
		wMachine := workerMachineID(w)
		sp.mu.Unlock()

		if !answered[wMachine] {
			unanswered = true
			continue
		}

		var foundPane, foundWS string
		var foundAgent *Agent
		var foundPaneObj *Pane

		// 1. Direct PaneID lookup.
		if wPane != "" {
			if ag, ok := agentByPane[wPane]; ok {
				cp := ag
				foundAgent = &cp
				foundPane = wPane
				foundWS = firstNonEmpty(ag.WorkspaceID, wWS)
			}
			if p, ok := paneByID[wPane]; ok {
				cp := p
				foundPaneObj = &cp
				foundPane = wPane
				foundWS = firstNonEmpty(foundWS, p.WorkspaceID, wWS)
			}
		}

		// 2. Direct WorkspaceID lookup.
		if foundPane == "" && wWS != "" {
			for _, p := range panesByWS[wWS] {
				if owner := claimedPane[p.ID]; owner != "" && owner != wName {
					continue
				}
				cp := p
				foundPaneObj = &cp
				foundPane = p.ID
				foundWS = wWS
				if ag, ok := agentByPane[p.ID]; ok {
					acp := ag
					foundAgent = &acp
				}
				break
			}
		}

		// 3. Fallback workspace lookup by label + machine (never stealing another active worker's ws).
		var emptyMatchedWS string
		if foundPane == "" && !isHubSystemName(wName) {
			for _, ws := range wss {
				if ws.ID == "" || ws.Label != wName || machineOf(ws.ID) != wMachine {
					continue
				}
				if owner := claimedWS[ws.ID]; owner != "" && owner != wName {
					continue
				}
				ownedByOther := false
				for _, ag := range agentsByWS[ws.ID] {
					if ag.Name != nil && *ag.Name != "" && *ag.Name != wName {
						ownedByOther = true
						break
					}
					if owner := claimedPane[ag.PaneID]; owner != "" && owner != wName {
						ownedByOther = true
						break
					}
				}
				if ownedByOther {
					continue
				}
				for _, p := range panesByWS[ws.ID] {
					if owner := claimedPane[p.ID]; owner != "" && owner != wName {
						ownedByOther = true
						break
					}
				}
				if ownedByOther {
					continue
				}
				if ps := panesByWS[ws.ID]; len(ps) > 0 {
					cp := ps[0]
					foundPaneObj = &cp
					foundPane = cp.ID
					foundWS = ws.ID
					if ag, ok := agentByPane[cp.ID]; ok {
						acp := ag
						foundAgent = &acp
					}
					break
				}
				if as := agentsByWS[ws.ID]; len(as) > 0 {
					acp := as[0]
					foundAgent = &acp
					foundPane = acp.PaneID
					foundWS = ws.ID
					break
				}
				if emptyMatchedWS == "" {
					emptyMatchedWS = ws.ID
				}
			}
		}

		// 4. Fallback live agent lookup by name + machine.
		if foundPane == "" {
			if ag, ok := agentByNameMachine[wName+"\x00"+wMachine]; ok && ag.PaneID != "" {
				if (claimedPane[ag.PaneID] == "" || claimedPane[ag.PaneID] == wName) &&
					(ag.WorkspaceID == "" || claimedWS[ag.WorkspaceID] == "" || claimedWS[ag.WorkspaceID] == wName) {
					acp := ag
					foundAgent = &acp
					foundPane = ag.PaneID
					foundWS = firstNonEmpty(ag.WorkspaceID, wWS)
					if p, ok := paneByID[foundPane]; ok {
						cp := p
						foundPaneObj = &cp
					}
				}
			}
		}

		if foundPane == "" {
			if emptyMatchedWS != "" && sp.workerMatchesGeneration(wName, w, wCreatedAt) {
				closeCtx, closeCancel := context.WithTimeout(qctx, 5*time.Second)
				_ = sp.s.herdr.Call(closeCtx, "workspace.close", map[string]any{"workspace_id": emptyMatchedWS}, nil)
				closeCancel()
			}
			sp.failStartingWorker(qctx, w, "worker pane was lost across hub restart during startup", "", false, now)
			anyChanged = true
			continue
		}

		claimedPane[foundPane] = wName
		if foundWS != "" {
			claimedWS[foundWS] = wName
		}

		sp.mu.Lock()
		if cur, ok := sp.workerMatchesGenerationLocked(wName, w, wCreatedAt); !ok || cur.Ended || cur.Stopped || cur.Status != "starting" {
			sp.mu.Unlock()
			continue
		}
		w.PaneID = foundPane
		if foundWS != "" {
			w.WorkspaceID = foundWS
			w.WorkspaceHistory = appendUniqueWorkspace(w.WorkspaceHistory, foundWS)
		}
		if foundAgent != nil && foundAgent.Session != nil {
			if sid := sessionID(foundAgent.Session.Kind, foundAgent.Session.Value); sid != "" && w.Session == "" &&
				!sp.sessionOwnedByOtherWorkerLocked(wMachine, w.Kind, sid, wName) {
				w.Session = sid
			}
		}
		sp.changedLocked()
		sp.mu.Unlock()
		anyChanged = true

		if !sp.workerMatchesGeneration(wName, w, wCreatedAt) {
			continue
		}
		_ = sp.s.herdr.Call(qctx, "agent.rename", map[string]any{"target": foundPane, "name": wName}, nil)
		if sp.workerMatchesGeneration(wName, w, wCreatedAt) {
			sp.s.herdr.Remember(foundPane, wName)
		}

		rr, rerr := sp.s.herdr.Read(qctx, foundPane, "detection", "text", 0)
		if rerr == nil {
			if wall, ok := detectCLIAuthWallEx(rr.Text, sp.workerAuthDetectOptions(w)); ok {
				sp.failWorkerCLIAuthWall(qctx, w, wall)
				continue
			}
		}

		liveKind, liveStatus := "", ""
		if foundAgent != nil {
			liveKind = deref(foundAgent.Agent)
			liveStatus = foundAgent.AgentStatus
		}
		if foundPaneObj != nil {
			if liveKind == "" {
				liveKind = deref(foundPaneObj.Agent)
			}
			if liveStatus == "" {
				liveStatus = foundPaneObj.AgentStatus
			}
		}

		if liveStatus == "blocked" || (rerr == nil && screenAsks(rr.Text)) {
			sp.mu.Lock()
			if cur, ok := sp.workerMatchesGenerationLocked(wName, w, wCreatedAt); ok && !cur.Ended && !cur.Stopped {
				w.Status = "blocked"
				w.IdleSince = nil
				sp.recordWorkerBlockedAtLocked(wName, now)
				delete(sp.workerStartupWarned, wName)
				sp.changedLocked()
			}
			sp.mu.Unlock()
			sp.workerSettled(qctx, w, true, "blocked", time.Time{}, false, false)
			continue
		}

		sp.mu.Lock()
		if cur, ok := sp.workerMatchesGenerationLocked(wName, w, wCreatedAt); ok && !cur.Ended && !cur.Stopped && cur.Status == "starting" {
			if sp.workerSeenLive == nil {
				sp.workerSeenLive = map[string]bool{}
			}
			sp.workerSeenLive[wName] = true
			delete(sp.workerMissed, wName)
			delete(sp.workerStartupWarned, wName)
			if liveKind != "" {
				switch liveStatus {
				case "working":
					w.Status = "working"
					w.IdleSince = nil
					sp.noteWorkerEnteredWorkingLocked(wName, now)
				case "idle", "done":
					w.Status = liveStatus
					t := now
					w.IdleSince = &t
					if sp.workerReadyAt == nil {
						sp.workerReadyAt = map[string]time.Time{}
					}
					sp.workerReadyAt[wName] = now
				}
			}
			sp.changedLocked()
		}
		sp.mu.Unlock()
	}

	sp.mu.Lock()
	sp.startingRecoveryPending = unanswered
	hasDB := sp.db != nil
	sp.mu.Unlock()
	if anyChanged && hasDB {
		sp.flush()
	}
}

func (sp *Super) failStartingWorker(ctx context.Context, w *Worker, reason, screenTail string, closeWS bool, now time.Time) {
	if sp == nil || w == nil {
		return
	}
	sp.mu.Lock()
	if cur := sp.st.Workers[w.Name]; cur != w || w.Stopped || w.Ended || w.Status != "starting" {
		sp.mu.Unlock()
		return
	}
	createdAt := w.CreatedAt
	name, thread, paneID, wsID, kind := w.Name, w.Thread, w.PaneID, w.WorkspaceID, w.Kind
	sp.cancelWorkerRetryLocked(name)
	sp.cancelWorkerSpawnLocked(name)
	delete(sp.noAgent, name)
	delete(sp.workerBgCheckAt, name)
	delete(sp.workerPendingAck, name)
	delete(sp.workerPromptAt, name)
	delete(sp.workerWatchdog, name)
	delete(sp.workerStartupWarned, name)
	delete(sp.lastScreen, name)
	delete(sp.workerReportState, name)
	delete(sp.workerStaleWorking, name)
	sp.clearWorkerBlockedLocked(name)

	errMsg := strings.TrimSpace(reason)
	if why := deathReason(screenTail); why != "" {
		errMsg = why
	}
	w.Status = "failed"
	w.Ended = true
	w.StartupFailed = true
	w.LastError = clip(errMsg, 200)
	w.Note = errMsg
	t := now
	w.IdleSince = &t
	for _, tr := range sp.st.Triggers {
		if tr != nil && tr.Status == "queued" && len(tr.Targets) == 1 && tr.Targets[0] == name {
			tr.Status = "ignored"
		}
	}
	trigBody := fmt.Sprintf("worker %s failed to start (%s): %s. Spawn a new worker to retry.", name, kind, reason)
	if tail := strings.TrimSpace(screenTail); tail != "" {
		trigBody = fmt.Sprintf("worker %s failed to start (%s): %s\nLast lines on its screen:\n%s\nFix the cause or tell the human; spawn a new worker to retry.", name, kind, reason, tail)
	}
	sp.ingestLocked("worker", thread, name, trigBody, "", "", name)
	sp.changedLocked()
	sp.mu.Unlock()

	if sp.s == nil || sp.s.herdr == nil {
		return
	}
	if !sp.workerMatchesGeneration(name, w, createdAt) {
		return
	}
	if closeWS && wsID != "" {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		cerr := sp.s.herdr.Call(closeCtx, "workspace.close", map[string]any{"workspace_id": wsID}, nil)
		closeCancel()
		if cerr == nil || isHerdrNotFoundErr(cerr) {
			if paneID != "" {
				sp.s.herdr.ForgetPane(paneID)
			}
			if sp.workerMatchesGeneration(name, w, createdAt) {
				sp.s.herdr.ForgetName(name)
			}
			sp.mu.Lock()
			if cur, ok := sp.workerMatchesGenerationLocked(name, w, createdAt); ok {
				cur.PaneID = ""
				cur.WorkspaceID = ""
				cur.WorkspaceHistory = remove(cur.WorkspaceHistory, wsID)
				sp.changedLocked()
			}
			sp.mu.Unlock()
		}
	} else if !closeWS && paneID == "" && sp.workerMatchesGeneration(name, w, createdAt) {
		sp.s.herdr.ForgetName(name)
	}
}

func (sp *Super) watchStartingWorkersAt(ctx context.Context, live map[string]liveAgent, now time.Time) {
	if sp == nil || sp.s == nil || sp.s.herdr == nil || sp.st == nil {
		return
	}
	sp.mu.Lock()
	var starting []*Worker
	for _, w := range sp.st.Workers {
		if w != nil && !w.Ended && !w.Stopped && w.Status == "starting" {
			starting = append(starting, w)
		}
	}
	sp.mu.Unlock()
	for _, w := range starting {
		sp.checkStartingWorker(ctx, w, live, now)
	}
}

// checkStartingWorker enforces soft (default 75s) and hard (default 3m) startup
// watchdog thresholds for workers stuck in "starting":
//   - Past soft threshold with no live pane → fail + notify Router.
//   - Past soft threshold with live pane → read detection screen:
//   - auth wall → failWorkerCLIAuthWall
//   - screenAsks / blocked dialog → escalate to "blocked" + workerSettled(..., blocked=true) (never blindly press keys)
//   - past hard threshold (3m) with no active agent → fail + close workspace + notify Router
//   - otherwise → emit a deduplicated startup watchdog warning with screen tail.
func (sp *Super) checkStartingWorker(ctx context.Context, w *Worker, live map[string]liveAgent, now time.Time) {
	if sp == nil || w == nil || sp.s == nil || sp.s.herdr == nil {
		return
	}
	sp.mu.Lock()
	if cur := sp.st.Workers[w.Name]; cur != w || w.Ended || w.Stopped || w.Status != "starting" {
		sp.mu.Unlock()
		return
	}
	soft := sp.startupSoftTimeout()
	hard := sp.startupHardTimeout()
	if hard < soft {
		hard = soft
	}
	createdAt := w.CreatedAt
	if createdAt.IsZero() || now.Sub(createdAt) < soft {
		sp.mu.Unlock()
		return
	}
	name := w.Name
	thread := w.Thread
	paneID := w.PaneID
	wsID := w.WorkspaceID
	wMachine := workerMachineID(w)
	spawning := sp.isWorkerSpawningLocked(w)
	bin := sp.cliBin()
	otherActiveWS := map[string]bool{}
	otherActivePane := map[string]bool{}
	for _, ow := range sp.st.Workers {
		if ow == nil || ow.Name == name || ow.Ended || ow.Stopped {
			continue
		}
		if ow.WorkspaceID != "" {
			otherActiveWS[ow.WorkspaceID] = true
		}
		if ow.PaneID != "" {
			otherActivePane[ow.PaneID] = true
		}
	}
	sp.mu.Unlock()

	var liveAg liveAgent
	var hasLiveAgent, paneExists, herdrReachable bool
	if live != nil {
		if a, ok := live[name]; ok && a.Pane != "" {
			paneID = a.Pane
			liveAg = a
			hasLiveAgent = a.Kind != ""
			paneExists = true
			herdrReachable = true
		}
	}
	if !paneExists || wsID == "" {
		if panes, perr := sp.s.herdr.PanesOnMachine(ctx, wMachine); perr == nil {
			herdrReachable = true
			for _, p := range panes {
				if (paneID != "" && p.ID == paneID) || (paneID == "" && wsID != "" && p.WorkspaceID == wsID && !otherActivePane[p.ID]) {
					paneID = p.ID
					if p.WorkspaceID != "" {
						wsID = p.WorkspaceID
					}
					paneExists = true
					if !hasLiveAgent && deref(p.Agent) != "" {
						hasLiveAgent = true
						liveAg = liveAgent{Name: name, Pane: p.ID, Status: p.AgentStatus, Kind: deref(p.Agent), TerminalTitle: deref(p.Title)}
					}
					break
				}
			}
			if !paneExists && !isHubSystemName(name) {
				if wss, werr := sp.s.herdr.Workspaces(ctx); werr == nil {
					for _, ws := range wss {
						if ws.ID == "" || ws.Label != name || machineOf(ws.ID) != wMachine || otherActiveWS[ws.ID] {
							continue
						}
						for _, p := range panes {
							if p.WorkspaceID == ws.ID && !otherActivePane[p.ID] {
								paneID = p.ID
								wsID = ws.ID
								paneExists = true
								if deref(p.Agent) != "" {
									hasLiveAgent = true
									liveAg = liveAgent{Name: name, Pane: p.ID, Status: p.AgentStatus, Kind: deref(p.Agent), TerminalTitle: deref(p.Title)}
								}
								break
							}
						}
						if paneExists {
							break
						}
					}
				}
			}
		}
	}

	var rr ReadResult
	var haveScreen bool
	if paneID != "" && (paneExists || !herdrReachable) {
		var rerr error
		rr, rerr = sp.s.herdr.Read(ctx, paneID, "detection", "text", 0)
		if rerr == nil {
			haveScreen = true
			paneExists = true
			herdrReachable = true
		} else if isHerdrNotFoundErr(rerr) {
			paneExists = false
			herdrReachable = true
		}
	}
	if !herdrReachable {
		return
	}

	if paneExists && paneID != "" {
		sp.mu.Lock()
		sameGen := false
		if cur, ok := sp.workerMatchesGenerationLocked(name, w, createdAt); ok && !cur.Ended && !cur.Stopped {
			sameGen = true
			boundChanged := false
			if w.PaneID == "" {
				w.PaneID = paneID
				boundChanged = true
			}
			if wsID != "" && w.WorkspaceID == "" {
				w.WorkspaceID = wsID
				w.WorkspaceHistory = appendUniqueWorkspace(w.WorkspaceHistory, wsID)
				boundChanged = true
			}
			if boundChanged {
				sp.changedLocked()
			}
		}
		sp.mu.Unlock()
		if sameGen {
			sp.s.herdr.Remember(paneID, name)
		}
	}

	if !paneExists {
		sp.failStartingWorker(ctx, w, fmt.Sprintf("no live pane found after %s in starting state", now.Sub(createdAt).Round(time.Second)), "", false, now)
		return
	}

	if haveScreen {
		if wall, ok := detectCLIAuthWallEx(rr.Text, sp.workerAuthDetectOptions(w)); ok {
			sp.failWorkerCLIAuthWall(ctx, w, wall)
			return
		}
	}

	if liveAg.Status == "blocked" || (haveScreen && screenAsks(rr.Text)) {
		sp.mu.Lock()
		if cur, ok := sp.workerMatchesGenerationLocked(name, w, createdAt); !ok || cur.Ended || cur.Stopped || cur.Status != "starting" {
			sp.mu.Unlock()
			return
		}
		w.Status = "blocked"
		w.IdleSince = nil
		if paneID != "" {
			w.PaneID = paneID
		}
		if wsID != "" {
			w.WorkspaceID = wsID
			w.WorkspaceHistory = appendUniqueWorkspace(w.WorkspaceHistory, wsID)
		}
		sp.recordWorkerBlockedAtLocked(name, now)
		delete(sp.workerStartupWarned, name)
		sp.cancelWorkerSpawnLocked(name)
		sp.changedLocked()
		sp.mu.Unlock()
		sp.workerSettled(ctx, w, true, "blocked", time.Time{}, false, false)
		return
	}

	if now.Sub(createdAt) >= hard {
		activeWorking := hasLiveAgent && (liveAg.Status == "working" || (haveScreen && screenLooksActivelyWorking(rr.Text)))
		readyIdle := hasLiveAgent && (liveAg.Status == "idle" || liveAg.Status == "done")
		if !activeWorking && !readyIdle {
			tail := ""
			if haveScreen {
				tail = tailLines(rr.Text, 12)
			}
			sp.failStartingWorker(ctx, w, fmt.Sprintf("startup timed out after %s with no active agent", now.Sub(createdAt).Round(time.Second)), tail, true, now)
			return
		}
		if !spawning {
			sp.mu.Lock()
			if cur, ok := sp.workerMatchesGenerationLocked(name, w, createdAt); ok && !cur.Ended && !cur.Stopped && cur.Status == "starting" {
				delete(sp.workerStartupWarned, name)
				if activeWorking {
					w.Status = "working"
					w.IdleSince = nil
					sp.noteWorkerEnteredWorkingLocked(name, now)
				} else {
					w.Status = liveAg.Status
					t := now
					w.IdleSince = &t
				}
				sp.changedLocked()
			}
			sp.mu.Unlock()
		}
		return
	}

	sp.mu.Lock()
	if cur := sp.st.Workers[name]; cur != w || w.Ended || w.Stopped || w.Status != "starting" {
		sp.mu.Unlock()
		return
	}
	if sp.workerStartupWarned != nil && !sp.workerStartupWarned[name].IsZero() {
		sp.mu.Unlock()
		return
	}
	if sp.workerStartupWarned == nil {
		sp.workerStartupWarned = map[string]time.Time{}
	}
	sp.workerStartupWarned[name] = now
	sp.mu.Unlock()

	tail := ""
	if haveScreen {
		tail = tailLines(rr.Text, 12)
	}
	secs := int(now.Sub(createdAt).Seconds())
	msg := fmt.Sprintf("watchdog: worker %s has been stuck in 'starting' for %ds without becoming ready. Inspect with `%s show %s`; send guidance, stop it, or tell the human.", name, secs, bin, name)
	if tail != "" {
		msg += "\nLast lines on its screen:\n" + tail
	}
	sp.Ingest("system", thread, "watchdog", msg, "", "", name)
}

// watchRouter catches Collie itself hanging mid-turn (a stream that never
// ends, a tool that never returns): nothing but the timer moves on its screen.
// The first time it interrupts and tells Collie to carry on; if that turn
// hangs again, it tells the human instead of looping.
func (sp *Super) watchRouter(ctx context.Context, live map[string]liveAgent, stall time.Duration, routerStale bool, now time.Time) {
	a, ok := live[routerName]
	if !ok || a.Status != "working" || routerStale {
		sp.mu.Lock()
		delete(sp.lastScreen, routerName)
		if !ok || (a.Status != "working" && a.Status != "blocked") {
			delete(sp.authWallPending, routerName)
		}
		if ok && (a.Status == "done" || a.Status == "idle" || routerStale) {
			sp.routerNudged = false
		}
		sp.mu.Unlock()
		return
	}
	res, err := sp.s.herdr.Read(ctx, a.Pane, "detection", "text", 0)
	if err != nil {
		return
	}
	// Catch an OAuth browser-wait screen ("Signing in... Your browser should
	// open automatically") without stalling for StallMinutes or pressing Esc
	// into an infinite Select-login-method loop, after a short re-scan confirms
	// the sign-in screen is persistent rather than transient command output.
	if wall, ok := detectCLIAuthWallEx(res.Text, sp.routerAuthDetectOptions()); ok {
		if sp.confirmAuthWall(routerName, a.Pane, wall, now) {
			sp.handleRouterAuthWall(ctx, a.Pane, a.Kind, wall)
		}
		return
	}
	sp.clearAuthWallPending(routerName)
	if stall <= 0 {
		return
	}
	h := progressHash(res.Text)
	sp.mu.Lock()
	m := sp.lastScreen[routerName]
	if m.hash != h {
		sp.lastScreen[routerName] = screenMark{hash: h, since: time.Now()}
		sp.mu.Unlock()
		return
	}
	if m.flag || time.Since(m.since) < stall {
		sp.mu.Unlock()
		return
	}
	m.flag = true
	sp.lastScreen[routerName] = m
	mins := int(time.Since(m.since).Minutes())
	if sp.routerNudged {
		sp.addEntryLocked("event", mainThread, fmt.Sprintf("Collie 又卡住了（%d 分钟没有动静，自动打断过一次没好）；可以在终端里看看它，或在 自动化 → 设置 里给 Collie 换一个 agent", mins), routerName, "error")
		sp.mu.Unlock()
		return
	}
	sp.routerNudged = true
	sp.addSilentEntryLocked("event", mainThread, fmt.Sprintf("Collie 卡住了 %d 分钟没有动静，已自动打断让它继续", mins), "", "info")
	sp.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		sp.s.herdr.Call(ctx, "pane.send_keys", map[string]any{"pane_id": a.Pane, "keys": []string{"esc"}}, nil)
		time.Sleep(2 * time.Second)
		if err := sp.s.herdr.Prompt(ctx, routerName, fmt.Sprintf("%s: nothing on your screen changed for %d min, so Collie interrupted it. Carry on with what you were doing; the events you had are still yours to handle. A command that hangs is a job for a worker: hand it over.", routerRetryMark, mins)); err != nil {
			log.Printf("router nudge: %v", err)
			return
		}
		sp.mu.Lock()
		if sp.routerAskedAt.IsZero() {
			sp.routerAskedAt = time.Now()
		}
		sp.mu.Unlock()
	}()
}

// progressHash fingerprints a pane's screen for the watchdog, leaving out what
// moves on its own while an agent waits: the spinner line ("✻ Thinking… (3m
// 21s · esc to interrupt)", "Working (12s • esc to interrupt)") and numbers.
func progressHash(screen string) string {
	var b strings.Builder
	for _, l := range strings.Split(screen, "\n") {
		if strings.Contains(strings.ToLower(l), "esc to interrupt") || strings.Contains(strings.ToLower(l), "esc to cancel") {
			continue
		}
		b.WriteString(strings.Map(func(r rune) rune {
			if unicode.IsDigit(r) {
				return -1
			}
			return r
		}, l))
		b.WriteByte('\n')
	}
	return fmt.Sprintf("%x", sha1.Sum([]byte(b.String())))
}
