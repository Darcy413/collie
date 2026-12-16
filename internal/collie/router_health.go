package collie

import (
	"context"
	"errors"
	"strings"
	"time"
)

const (
	routerHealthActive = "active"
	routerHealthSlow   = "slow"
	routerHealthStuck  = "stuck"

	// routerSlowTurnThreshold marks a long-running active turn as "slow" even
	// while terminal output keeps advancing (the UI distinguishes active output
	// from silent stalls using last_progress_at).
	routerSlowTurnThreshold = 2 * time.Minute
	routerSlowSilencePct    = 30
	routerStuckSilencePct   = 60
	// routerMinScreenSamples requires at least two progressHash samples before
	// escalating screen silence to slow/stuck, preventing false positives right
	// after a Hub restart or fresh turn start.
	routerMinScreenSamples = 2
)

var (
	errRouterNotLive      = errors.New("router is not currently running")
	errRouterNotWorking   = errors.New("router is not currently busy")
	errRouterNudgeBusy    = errors.New("router interrupt is already in progress")
	errRouterNudgeBlocked = errors.New("router cannot be interrupted during handover, dream, or update")
)

type routerHealthSnap struct {
	TurnStartedAt  *time.Time
	LastProgressAt *time.Time
	StallMinutes   int
	Health         string
	Nudged         bool
}

func maxTime(a, b time.Time) time.Time {
	if a.IsZero() {
		return b
	}
	if b.IsZero() || !b.After(a) {
		return a
	}
	return b
}

// computeRouterHealth derives the discrete 3-tier health state ("active" | "slow" | "stuck")
// from the router's turn start time and watchRouter's progressHash screen heartbeat.
// After a Hub restart, screen silence is bounded by max(hubStartAt, turnStart) and
// requires >= routerMinScreenSamples before escalating to silence-based slow/stuck.
func computeRouterHealth(
	status string,
	alive, dreaming, handover, retrying, staleWorking, nudged, stallFlag bool,
	askedAt, workingSince, lastScreenAt, hubStartAt time.Time,
	screenSamples, stallMinutes int,
	now time.Time,
) routerHealthSnap {
	if stallMinutes < 0 {
		stallMinutes = 0
	}
	out := routerHealthSnap{StallMinutes: stallMinutes}
	if !alive || dreaming || handover || staleWorking {
		return out
	}
	if status != "working" && !retrying {
		return out
	}

	turnStart := askedAt
	if turnStart.IsZero() {
		turnStart = workingSince
	}
	if !turnStart.IsZero() {
		ts := turnStart
		out.TurnStartedAt = &ts
	}

	sampled := !lastScreenAt.IsZero() && screenSamples >= routerMinScreenSamples
	progressAt := lastScreenAt
	if progressAt.IsZero() {
		progressAt = maxTime(turnStart, hubStartAt)
	}
	if !progressAt.IsZero() {
		pa := progressAt
		out.LastProgressAt = &pa
	}

	silentBase := progressAt
	if !hubStartAt.IsZero() && (silentBase.IsZero() || silentBase.Before(hubStartAt)) {
		silentBase = hubStartAt
	}
	var silent time.Duration
	if !silentBase.IsZero() && now.After(silentBase) {
		silent = now.Sub(silentBase)
	}
	var elapsed time.Duration
	if !turnStart.IsZero() && now.After(turnStart) {
		elapsed = now.Sub(turnStart)
	}

	stall := time.Duration(stallMinutes) * time.Minute
	slowSilent := stall * routerSlowSilencePct / 100
	stuckSilent := stall * routerStuckSilencePct / 100

	out.Nudged = nudged
	switch {
	case stallFlag || (sampled && stall > 0 && silent >= stuckSilent) || (nudged && sampled && stall > 0 && silent >= slowSilent):
		out.Health = routerHealthStuck
	case retrying || (sampled && stall > 0 && silent >= slowSilent) || elapsed >= routerSlowTurnThreshold:
		out.Health = routerHealthSlow
	default:
		out.Health = routerHealthActive
	}
	return out
}

func (sp *Super) routerHealthLocked(routerAlive bool, routerStatus string, retrying bool, now time.Time) routerHealthSnap {
	if sp == nil || sp.st == nil {
		return routerHealthSnap{}
	}
	var m screenMark
	if sp.lastScreen != nil {
		m = sp.lastScreen[routerName]
	}
	hubStart := sp.hubStartAt
	if hubStart.IsZero() {
		hubStart = sp.gc.startedAt
	}
	return computeRouterHealth(
		routerStatus,
		routerAlive,
		sp.dream != nil,
		sp.handover != nil,
		retrying,
		sp.routerStaleWorking,
		sp.routerNudged,
		m.flag,
		sp.routerAskedAt,
		sp.routerWorkingSince,
		m.since,
		hubStart,
		sp.routerScreenSamples,
		sp.st.Settings.StallMinutes,
		now,
	)
}

// routerHealthDigest returns only the discrete router health enum ("", "active",
// "slow", "stuck") for stateBroadcaster's superLiveDigest so SSE pushes
// immediately on tier transitions with zero per-second churn.
func (sp *Super) routerHealthDigest(live map[string]liveAgent, now time.Time) string {
	if sp == nil {
		return ""
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.st == nil {
		return ""
	}
	lr, alive := live[routerName]
	status := "asleep"
	if alive {
		status = lr.Status
	} else if sp.routerLaunching {
		status = "starting"
	}
	if sp.dream != nil {
		status = "dreaming"
	}
	retrying := sp.routerRetrying && alive && sp.dream == nil && sp.handover == nil && (status == "idle" || status == "done")
	if retrying {
		status = "working"
	}
	return sp.routerHealthLocked(alive, status, retrying, now).Health
}

// NudgeRouter manually interrupts a live working router pane with Esc and sends
// a resume prompt, reusing watchRouter's single-flight nudge mechanism.
func (sp *Super) NudgeRouter(ctx context.Context) error {
	if sp == nil || sp.s == nil || sp.s.herdr == nil {
		return errRouterNotLive
	}
	live, _, ok := sp.routerTickSnapshot(ctx)
	if !ok {
		return errRouterNotLive
	}
	a, alive := live[routerName]
	if !alive || a.Pane == "" {
		return errRouterNotLive
	}

	sp.mu.Lock()
	if sp.hubUpdating || sp.handoverBusyLocked() || sp.dream != nil {
		sp.mu.Unlock()
		return errRouterNudgeBlocked
	}
	if sp.routerNudgeInFlight != nil {
		sp.mu.Unlock()
		return errRouterNudgeBusy
	}
	if a.Status != "working" && !sp.routerRetrying {
		sp.mu.Unlock()
		return errRouterNotWorking
	}
	now := sp.now()
	mins := 0
	if m, has := sp.lastScreen[routerName]; has && !m.since.IsZero() && now.After(m.since) {
		mins = int(now.Sub(m.since).Minutes())
	} else if !sp.routerAskedAt.IsZero() && now.After(sp.routerAskedAt) {
		mins = int(now.Sub(sp.routerAskedAt).Minutes())
	}
	if mins < 1 {
		mins = 1
	}
	attempt := a
	sp.routerNudgeInFlight = &attempt
	sp.hubDeliveries++
	sp.changedLocked()
	sp.mu.Unlock()

	go sp.nudgeStalledRouterManual(&attempt, mins)
	return nil
}

// ---------------------------------------------------------------- per-topic router busy attribution

type routerBusyMark struct {
	source string // "chat" | "worker" | "timer"
	since  time.Time
}

func routerBusySourcePrio(src string) int {
	switch src {
	case "chat":
		return 3
	case "worker":
		return 2
	case "timer":
		return 1
	default:
		return 0
	}
}

func mergeRouterBusyMark(cur, next routerBusyMark) routerBusyMark {
	if next.source == "" {
		return cur
	}
	if cur.source == "" {
		return next
	}
	cp, np := routerBusySourcePrio(cur.source), routerBusySourcePrio(next.source)
	if np > cp {
		return next
	}
	if np < cp {
		return cur
	}
	if !next.since.IsZero() && (cur.since.IsZero() || next.since.Before(cur.since)) {
		cur.since = next.since
	}
	return cur
}

type topicRouterBusyInfo struct {
	byEntry  map[string]routerBusyMark
	byTopic  map[string]routerBusyMark
	byWorker map[string]routerBusyMark
}

func topicRouterBusyFromProcessing(processing map[string]bool) topicRouterBusyInfo {
	if len(processing) == 0 {
		return topicRouterBusyInfo{}
	}
	byEntry := make(map[string]routerBusyMark, len(processing))
	for id, ok := range processing {
		if ok && id != "" {
			byEntry[id] = routerBusyMark{source: "chat"}
		}
	}
	return topicRouterBusyInfo{byEntry: byEntry}
}

func (b *topicRouterBusyInfo) addEntry(id string, mark routerBusyMark) {
	if id == "" || mark.source == "" {
		return
	}
	if b.byEntry == nil {
		b.byEntry = map[string]routerBusyMark{}
	}
	b.byEntry[id] = mergeRouterBusyMark(b.byEntry[id], mark)
}

func (b *topicRouterBusyInfo) addTopic(topicKey string, mark routerBusyMark) {
	if topicKey == "" || mark.source == "" {
		return
	}
	if b.byTopic == nil {
		b.byTopic = map[string]routerBusyMark{}
	}
	b.byTopic[topicKey] = mergeRouterBusyMark(b.byTopic[topicKey], mark)
}

func (b *topicRouterBusyInfo) addWorker(name string, mark routerBusyMark) {
	if name == "" || mark.source == "" {
		return
	}
	if b.byWorker == nil {
		b.byWorker = map[string]routerBusyMark{}
	}
	b.byWorker[name] = mergeRouterBusyMark(b.byWorker[name], mark)
}

// topicRouterBusy maps active router turn triggers onto topics so SuperTopicView
// reflects both human chat turns and explicitly-attributed worker/timer triggers
// without leaking unattributed global system events across topics.
func (m routerMessageView) topicRouterBusy(
	st *State,
	history messageHistory,
	router routerView,
	msgStates map[string]MsgStateView,
	retrying bool,
) topicRouterBusyInfo {
	var out topicRouterBusyInfo
	for eid, ms := range msgStates {
		if ms.State == "processing" && eid != "" {
			out.addEntry(eid, routerBusyMark{source: "chat", since: ms.Since})
		}
	}

	routerActiveTurn := retrying || len(m.pendingAckIDs) > 0 || len(m.delivering) > 0 ||
		(!m.askedAt.IsZero() && router.Alive && !router.Dreaming && !router.Handover &&
			(router.Status == "working" || router.Status == "starting"))
	if !routerActiveTurn || st == nil {
		return out
	}

	var activeIDs []string
	seen := map[string]bool{}
	addID := func(id string) {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			activeIDs = append(activeIDs, id)
		}
	}
	for id := range m.delivering {
		addID(id)
	}
	for _, id := range m.pendingAckIDs {
		addID(id)
	}
	for _, id := range m.turnTriggers {
		addID(id)
	}
	if len(activeIDs) == 0 {
		return out
	}

	hasTurnReplyFor := func(afterNum int64, tk, origID, wName string) bool {
		for i := len(st.Entries) - 1; i >= 0; i-- {
			e := st.Entries[i]
			if e == nil {
				continue
			}
			if afterNum > 0 {
				if en := idNum(e.ID); en > 0 && en <= afterNum {
					break
				}
			}
			if !m.askedAt.IsZero() && !e.At.IsZero() && e.At.Before(m.askedAt) {
				break
			}
			if !isCollieChatReplyEntry(e) || normalizeThreadID(e.Thread) != mainThread {
				continue
			}
			if wName != "" && e.Re != nil && strings.TrimSpace(e.Re.Worker) == wName {
				return true
			}
			if origID != "" && e.Re != nil && strings.TrimSpace(e.Re.Entry) == origID {
				return true
			}
			if tk != "" && normalizeTopicKey(history.topic(e)) == tk {
				return true
			}
		}
		return false
	}

	for _, tid := range activeIDs {
		t := history.trigger(tid)
		if t == nil || t.Status == "ignored" || t.Source == "chat" || normalizeThreadID(t.Thread) != mainThread {
			continue
		}
		if !m.delivering[t.ID] && !deliveredToRouter(t) {
			continue
		}
		since := m.askedAt
		if since.IsZero() {
			since = t.At
		}
		var afterNum int64
		if m.deliverAfter != nil {
			afterNum = m.deliverAfter[t.ID]
		}

		switch {
		case t.Source == "worker" || (t.Source == "system" && t.From == "watchdog"):
			wName := firstNonEmpty(strings.TrimSpace(t.Ref), strings.TrimSpace(t.From))
			tp := cleanTopic(t.Topic)
			origID := ""
			if wName != "" && st.Workers != nil {
				if w := st.Workers[wName]; w != nil {
					origID = strings.TrimSpace(w.OriginEntry)
					if tp == "" {
						tp = cleanTopic(w.Topic)
					}
					if tp == "" && origID != "" {
						if orig := history.entry(origID); orig != nil {
							tp = cleanTopic(history.topic(orig))
						}
					}
				}
			}
			tk := normalizeTopicKey(tp)
			if tk == "" && origID == "" && wName == "" {
				continue
			}
			if hasTurnReplyFor(afterNum, tk, origID, wName) {
				continue
			}
			mark := routerBusyMark{source: "worker", since: since}
			if tk != "" {
				out.addTopic(tk, mark)
			} else if origID != "" {
				out.addEntry(origID, mark)
			} else if wName != "" {
				out.addWorker(wName, mark)
			}

		case t.Source == "timer":
			tp := cleanTopic(t.Topic)
			tk := normalizeTopicKey(tp)
			// Global timers without an explicit topic must stay global-only and
			// never attach to an arbitrary topic conversation.
			if tk == "" {
				continue
			}
			if hasTurnReplyFor(afterNum, tk, "", "") {
				continue
			}
			out.addTopic(tk, routerBusyMark{source: "timer", since: since})
		}
	}
	return out
}
