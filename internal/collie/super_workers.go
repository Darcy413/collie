package collie

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------- workers

func (sp *Super) workerSpawnOriginLocked(ref, fallback string) string {
	id := strings.TrimPrefix(ref, "#")
	var w *Worker
	if e := sp.findEntryLocked(id); e != nil {
		if e.Role != "event" || e.WorkerID == "" {
			return fallback
		}
		w = sp.workerForIdentityLocked(e.Ref, e.WorkerID, e.At)
	} else if t := sp.findTriggerLocked(id); t != nil && t.Source == "worker" && t.Meta[triggerMetaWorkerID] != "" {
		w = sp.workerForTriggerLocked(t)
	} else {
		return fallback
	}
	if w == nil {
		return ""
	}
	return strings.TrimSpace(w.OriginEntry)
}

func workerBriefMatches(t *Trigger, w *Worker) bool {
	id := t.Meta[triggerMetaWorkerID]
	return t.Meta[triggerMetaKind] != workerTriggerBrief || id == "" || workerIDMatches(w, id)
}

var workerNameRe = regexp.MustCompile(`[^a-z0-9_-]+`)

const (
	workerTriggerReport       = "report"
	workerTriggerTurn         = "turn"
	workerTriggerBlocked      = "blocked"
	workerTriggerError        = "error"
	workerTriggerStartFailure = "start_failed"
	workerTriggerExited       = "exited"
	workerTriggerRestored     = "restored"
	workerTriggerHibernated   = "hibernated"
	workerTriggerWatchdog     = "watchdog"
	workerTriggerBrief        = "brief"
)

func workerTriggerMeta(w *Worker, kind, summary string) map[string]string {
	return map[string]string{
		triggerMetaKind:     kind,
		triggerMetaWorkerID: w.ID,
		triggerMetaSummary:  clip(strings.TrimSpace(strings.ToValidUTF8(summary, "\ufffd")), 600),
	}
}

// Spawn starts a worker session asynchronously (start() returns at once; the
// outcome arrives later as a trigger — the async ReAct pattern).
// model and effort are launch choices for this worker; "" falls back to the
// default worker settings when kind is the default kind, else the agent's own.
// resumeFrom is what `spawn --resume` carries over from a stopped worker:
// where it ran and the conversation to open again.
func (sp *Super) resumeFrom(name string) (*Worker, error) {
	sp.mu.Lock()
	w := sp.st.Workers[name]
	switch {
	case w != nil && w.Hibernating:
		sp.mu.Unlock()
		return nil, fmt.Errorf("%s is hibernating; retry in a moment", name)
	case w != nil && !w.Ended:
		sp.mu.Unlock()
		return nil, fmt.Errorf("%s is still running: `send` it instead", name)
	case w != nil && w.Session != "":
		c := *w
		sp.mu.Unlock()
		return &c, nil
	}
	var fallback *Worker
	if w != nil {
		cp := *w
		fallback = &cp
	}
	srv := sp.s
	sp.mu.Unlock()

	if e := srv.findEndedByName(name); e != nil {
		res := &Worker{
			Name:      e.Name,
			Label:     e.Label,
			Kind:      e.Kind,
			Machine:   e.Machine,
			Cwd:       e.Cwd,
			Model:     e.Model,
			Effort:    e.Effort,
			Thread:    e.Thread,
			CreatedBy: e.CreatedBy,
			Session:   e.Session,
			Ended:     true,
		}
		if fallback != nil {
			if res.Label == "" {
				res.Label = fallback.Label
			}
			if res.Model == "" && res.Effort == "" {
				res.Model, res.Effort = fallback.Model, fallback.Effort
				res.Run = fallback.Run
			}
			if res.Thread == "" {
				res.Thread = fallback.Thread
			}
			if res.CreatedBy == "" {
				res.CreatedBy = fallback.CreatedBy
			}
		}
		return res, nil
	}
	if fallback != nil {
		return nil, fmt.Errorf("%s left no conversation to resume; spawn a fresh worker", name)
	}
	return nil, fmt.Errorf("no worker named %s", name)
}

func (sp *Super) Spawn(kind, cwd, task, thread, name, label, by, machine, model, effort string, subscribe bool, resume string, origin ...string) (*Worker, <-chan error, error) {
	var explicitOrigin string
	if len(origin) > 0 {
		explicitOrigin = strings.TrimSpace(origin[0])
	}
	return sp.SpawnWithTopic(kind, cwd, task, thread, name, label, by, machine, model, effort, subscribe, resume, explicitOrigin, "")
}

var errWorkerResumeConflict = errors.New("worker state changed during resume")

type spawnOpts struct {
	oneShot            bool
	requireEndedResume bool
	expectedEndedGen   uint64
}

func (sp *Super) verifyEndedResumeTargetLocked(name string, opts spawnOpts) error {
	if !opts.requireEndedResume {
		return nil
	}
	w := sp.st.Workers[name]
	if w == nil || !(w.Ended || w.Stopped) || w.Hibernating || sp.workerStopLocked(w) != nil ||
		w.Status == workerStatusFailed || w.Status == workerStatusError || strings.TrimSpace(w.Session) == "" {
		return errWorkerResumeConflict
	}
	if opts.expectedEndedGen != 0 && w.generation != opts.expectedEndedGen {
		return errWorkerResumeConflict
	}
	return nil
}

func (sp *Super) SpawnWithTopic(kind, cwd, task, thread, name, label, by, machine, model, effort string, subscribe bool, resume, explicitOrigin, explicitTopic string) (*Worker, <-chan error, error) {
	return sp.spawnWithOptions(kind, cwd, task, thread, name, label, by, machine, model, effort, subscribe, resume, explicitOrigin, explicitTopic, spawnOpts{})
}

func (sp *Super) releaseAutoInFlightLocked(machineID string) {
	if sp == nil || sp.autoInFlight == nil {
		return
	}
	if n := sp.autoInFlight[machineID] - 1; n > 0 {
		sp.autoInFlight[machineID] = n
	} else {
		delete(sp.autoInFlight, machineID)
	}
}

func (sp *Super) machineSupportsKindLocked(m Machine, kind string) bool {
	if kind == "" {
		kind = sp.st.Settings.WorkerKind
	}
	canon, isBuiltin := kinds[kind]
	if !isBuiltin {
		norm := strings.ToLower(strings.TrimSpace(kind))
		if norm == "" {
			return false
		}
		if m.Local {
			if sp.s == nil {
				return false
			}
			p := sp.s.localStandalonePlugin(norm)
			return p != nil && resolvePluginCommand(p.Command, sp.s.home) != ""
		}
		return slices.Contains(m.PluginAgents, norm)
	}
	have := m.Agents
	if m.Local && sp.s != nil && have == nil {
		have = localAgents(sp.s.home, false)
	}
	hasOverride := false
	if !isBridgeKind(canon) {
		if m.Local && sp.s != nil {
			if ov, ok := sp.st.Settings.EngineOverrides[canon]; ok && strings.TrimSpace(ov.Command) != "" && resolvePluginCommand(ov.Command, sp.s.home) != "" {
				hasOverride = true
			} else if fp := sp.s.localBuiltinOverridePlugin(canon); fp != nil && resolvePluginCommand(fp.Command, sp.s.home) != "" {
				hasOverride = true
			}
		} else if ov, ok := sp.st.Settings.EngineOverrides[canon]; ok && strings.TrimSpace(ov.Command) != "" {
			hasOverride = true
		}
	}
	if hasOverride || have == nil {
		return true
	}
	return slices.Contains(have, canon)
}

// selectAutoMachine picks the least loaded eligible online machine using
// score = (active_workers + in_flight + load1) / max(1, effective_cpus),
// skipping mem_guard Critical machines and breaking ties round-robin.
// The returned release func decrements the in-flight reservation if the spawn
// aborts before registering the worker in st.Workers.
func (sp *Super) selectAutoMachine(kind string) (string, func(), error) {
	if sp == nil || sp.s == nil || sp.s.herdr == nil {
		return "", nil, fmt.Errorf("no machines available for --machine auto")
	}
	machines := sp.s.herdr.Machines()
	metrics := sp.snapshotMachineMetrics()

	sp.mu.Lock()
	if kind == "" {
		kind = sp.st.Settings.WorkerKind
	}
	activeByMachine := sp.snapshotActiveWorkersByMachineLocked()

	type candidate struct {
		m     Machine
		score float64
	}
	var cands []candidate
	var skippedCrit []string
	var skippedKind []string
	onlineCount := 0
	for _, m := range machines {
		if !m.Local && !m.Online {
			continue
		}
		onlineCount++
		if !sp.machineSupportsKindLocked(m, kind) {
			skippedKind = append(skippedKind, routerNodeLabel(m))
			continue
		}
		ms := metrics[m.ID]
		if ms.valid && ms.critical {
			skippedCrit = append(skippedCrit, routerNodeLabel(m))
			continue
		}
		cpus := max(1, ms.sample.EffectiveCPUs)
		load1 := 0.0
		if ms.valid && (ms.sample.Load1Sampled || ms.sample.Load1 > 0) && ms.sample.Load1 >= 0 {
			load1 = ms.sample.Load1
		}
		effWorkers := activeByMachine[m.ID] + sp.autoInFlight[m.ID]
		score := (float64(effWorkers) + load1) / float64(cpus)
		cands = append(cands, candidate{m: m, score: score})
	}
	if len(cands) == 0 {
		sp.mu.Unlock()
		var reasons []string
		if len(skippedCrit) > 0 {
			reasons = append(reasons, fmt.Sprintf("%d memory-critical (%s)", len(skippedCrit), strings.Join(skippedCrit, ", ")))
		}
		if len(skippedKind) > 0 {
			reasons = append(reasons, fmt.Sprintf("%d missing %s (%s)", len(skippedKind), kind, strings.Join(skippedKind, ", ")))
		}
		if len(reasons) == 0 {
			return "", nil, fmt.Errorf("no online machine available for --machine auto")
		}
		return "", nil, fmt.Errorf("no available machine for --machine auto (kind %q, %d online): %s", kind, onlineCount, strings.Join(reasons, "; "))
	}

	const scoreTieEps = 1e-9
	minScore := cands[0].score
	for _, c := range cands[1:] {
		if c.score < minScore {
			minScore = c.score
		}
	}
	var tied []int
	for i, c := range cands {
		if math.Abs(c.score-minScore) <= scoreTieEps {
			tied = append(tied, i)
		}
	}
	pickIdx := tied[0]
	if len(tied) > 1 {
		pickIdx = tied[int(sp.autoRRSeq%uint64(len(tied)))]
	}
	sp.autoRRSeq++
	pickedID := cands[pickIdx].m.ID
	if sp.autoInFlight == nil {
		sp.autoInFlight = map[string]int{}
	}
	sp.autoInFlight[pickedID]++
	sp.mu.Unlock()

	released := false
	release := func() {
		sp.mu.Lock()
		if !released {
			released = true
			sp.releaseAutoInFlightLocked(pickedID)
		}
		sp.mu.Unlock()
	}
	return pickedID, release, nil
}

// resolveDefaultWorkerCwd aligns omitted --cwd across machines: exact default
// machine keeps defCwd verbatim; other machines map home-relative paths (~/...
// or paths under default/local home) to ~/... so target expands against m.Home,
// and fall back safely to target home ("") when defCwd sits outside home.
func resolveDefaultWorkerCwd(target *Machine, defMachine, defCwd, defMachineHome, localHome, localRealHome string) string {
	defCwd = strings.TrimSpace(defCwd)
	if defCwd == "" || target == nil {
		return ""
	}
	if !isAutoMachine(defMachine) && (target.ID == defMachine || (target.Local && defMachine == "")) {
		return defCwd
	}
	if defCwd == "~" {
		return "~"
	}
	if strings.HasPrefix(defCwd, "~/") {
		rel := path.Clean(strings.TrimPrefix(defCwd, "~/"))
		if rel == "." || rel == "" {
			return "~"
		}
		if rel == ".." || strings.HasPrefix(rel, "../") {
			return ""
		}
		return "~/" + rel
	}
	if !strings.HasPrefix(defCwd, "/") {
		rel := path.Clean(defCwd)
		if rel == "." || rel == "" {
			return "~"
		}
		if rel == ".." || strings.HasPrefix(rel, "../") {
			return ""
		}
		return "~/" + rel
	}
	clean := path.Clean(defCwd)
	for _, h := range []string{defMachineHome, localHome, localRealHome} {
		h = strings.TrimRight(strings.TrimSpace(h), "/")
		if h == "" {
			continue
		}
		if clean == h {
			return "~"
		}
		if strings.HasPrefix(clean, h+"/") {
			return "~" + clean[len(h):]
		}
	}
	return ""
}

func (sp *Super) spawnWithOptions(kind, cwd, task, thread, name, label, by, machine, model, effort string, subscribe bool, resume, explicitOrigin, explicitTopic string, opts spawnOpts) (*Worker, <-chan error, error) {
	by = normalizeWorkerCreatedBy(by)
	if by == "" {
		by = routerName
	}
	var releaseAutoInFlight func()
	var autoPickedMachine string
	if isAutoMachine(machine) {
		picked, release, pickErr := sp.selectAutoMachine(kind)
		if pickErr != nil {
			return nil, nil, pickErr
		}
		machine = picked
		autoPickedMachine = picked
		releaseAutoInFlight = release
		defer func() {
			if releaseAutoInFlight != nil {
				releaseAutoInFlight()
			}
		}()
	}
	m, err := sp.s.herdr.machine(machine)
	if err != nil {
		return nil, nil, fmt.Errorf("machine %q is not connected", machine)
	}
	if memErr := sp.checkMachineMemoryForSpawn(m); memErr != nil {
		return nil, nil, memErr
	}
	var localHome, localRealHome, defMachineHome string
	if strings.TrimSpace(cwd) == "" && sp.s != nil {
		localHome = sp.s.home
		localRealHome = sp.s.realHome()
		if defM := strings.TrimSpace(sp.settings().WorkerMachine); defM != "" && !isAutoMachine(defM) && sp.s.herdr != nil {
			for _, mc := range sp.s.herdr.Machines() {
				if mc.ID == defM {
					defMachineHome = mc.Home
					break
				}
			}
		}
	}
	sp.mu.Lock()
	if kind == "" {
		kind = sp.st.Settings.WorkerKind
	}
	canon, isBuiltin := kinds[kind]
	var localPlugin *AgentPluginSpec
	var remotePlugin *AgentPluginView
	if !isBuiltin {
		norm := strings.ToLower(strings.TrimSpace(kind))
		if m.Local {
			localPlugin = sp.s.localStandalonePlugin(norm)
			if localPlugin == nil {
				sp.mu.Unlock()
				return nil, nil, fmt.Errorf("unknown kind %q (claude, codex, antigravity, doubao, cursor, pi, omp, or a local plugin id)", kind)
			}
			if resolvePluginCommand(localPlugin.Command, sp.s.home) == "" {
				sp.mu.Unlock()
				return nil, nil, fmt.Errorf("%s has no %s installed (command %q not found)", m.Name, localPlugin.Label, localPlugin.Command)
			}
			canon = localPlugin.ID
			kind = localPlugin.ID
		} else {
			sp.mu.Unlock()
			rlist, rerr := sp.s.remoteAgentPlugins(context.Background(), m.ID)
			sp.mu.Lock()
			if rerr == nil {
				for i := range rlist {
					if !rlist[i].BuiltinOverride && rlist[i].ID == norm {
						cp := rlist[i]
						remotePlugin = &cp
						break
					}
				}
			}
			if remotePlugin == nil {
				sp.mu.Unlock()
				return nil, nil, fmt.Errorf("unknown kind %q on %s (claude, codex, antigravity, doubao, cursor, pi, omp, or a registered plugin id)", kind, m.Name)
			}
			if !remotePlugin.Installed {
				sp.mu.Unlock()
				return nil, nil, fmt.Errorf("%s has no %s installed (command %q not found)", m.Name, remotePlugin.Label, remotePlugin.Command)
			}
			canon = remotePlugin.ID
			kind = remotePlugin.ID
		}
	} else {
		// Say so now, while the router can still pick another computer or kind.
		have := m.Agents
		if m.Local {
			have = localAgents(sp.s.home, false)
		}
		hasOverride := false
		if !isBridgeKind(canon) {
			if m.Local {
				if ov, ok := sp.st.Settings.EngineOverrides[canon]; ok && strings.TrimSpace(ov.Command) != "" && resolvePluginCommand(ov.Command, sp.s.home) != "" {
					hasOverride = true
				} else if fp := sp.s.localBuiltinOverridePlugin(canon); fp != nil && resolvePluginCommand(fp.Command, sp.s.home) != "" {
					hasOverride = true
				}
			} else if ov, ok := sp.st.Settings.EngineOverrides[canon]; ok && strings.TrimSpace(ov.Command) != "" {
				hasOverride = true
			}
		}
		if !hasOverride && have != nil && !slices.Contains(have, canon) {
			sp.mu.Unlock()
			return nil, nil, fmt.Errorf("%s has no %s installed (it has: %s); pick another computer or kind", m.Name, kind, strings.Join(append(have, "none")[:max(len(have), 1)], ", "))
		}
	}
	if strings.TrimSpace(cwd) == "" {
		cwd = resolveDefaultWorkerCwd(m, sp.st.Settings.WorkerMachine, sp.st.Settings.WorkerCwd, defMachineHome, localHome, localRealHome)
	}
	if thread == "" {
		thread = mainThread
	}
	if name == "" {
		base := kind
		if base == "antigravity" {
			base = "agy"
		} else if base == "cursor-agent" {
			base = "cursor"
		} else if base == "oh-my-pi" {
			base = "omp"
		}
		for i := 1; ; i++ {
			n := fmt.Sprintf("%s-%d", base, i)
			if w := sp.st.Workers[n]; w == nil || (w.Ended && !w.Hibernating) {
				name = n
				break
			}
		}
	}
	name = strings.Trim(workerNameRe.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if !nameRe.MatchString(name) || isHubSystemName(name) {
		sp.mu.Unlock()
		return nil, nil, fmt.Errorf("invalid worker name %q", name)
	}
	if err := sp.verifyEndedResumeTargetLocked(name, opts); err != nil {
		sp.mu.Unlock()
		return nil, nil, err
	}
	if w := sp.st.Workers[name]; w != nil && (!w.Ended || w.Hibernating) {
		sp.mu.Unlock()
		return nil, nil, fmt.Errorf("worker %s already exists", name)
	}
	dir := expandIn(m.Home, cwd)
	var cwdFallbackNote string
	var cwdCreatedEmpty bool
	if m.Local {
		resolved, created, fbNote, derr := ensureWorkerDirLocal(dir, m.Home)
		if derr != nil {
			sp.mu.Unlock()
			return nil, nil, derr
		}
		if created {
			log.Printf("spawn: created missing worker cwd %s for %s", resolved, name)
		}
		dir = resolved
		cwdFallbackNote = fbNote
	} else {
		sp.mu.Unlock()
		rctx, rcancel := context.WithTimeout(context.Background(), 5*time.Second)
		resolved, created, fbNote, handled := sp.s.ensureRemoteDir(rctx, m.ID, dir)
		rcancel()
		sp.mu.Lock()
		if err := sp.verifyEndedResumeTargetLocked(name, opts); err != nil {
			sp.mu.Unlock()
			return nil, nil, err
		}
		if w := sp.st.Workers[name]; w != nil && (!w.Ended || w.Hibernating) {
			sp.mu.Unlock()
			return nil, nil, fmt.Errorf("worker %s already exists", name)
		}
		if handled {
			if created {
				log.Printf("spawn: created missing worker cwd %s on %s for %s", resolved, m.Name, name)
				cleanResolved := path.Clean(strings.TrimSpace(resolved))
				cleanHome := path.Clean(strings.TrimSpace(m.Home))
				if cleanResolved != "" && cleanResolved != "~" && (cleanHome == "" || cleanResolved != cleanHome) {
					cwdCreatedEmpty = true
				}
			}
			dir = resolved
			cwdFallbackNote = fbNote
		}
	}
	explicitOrigin = strings.TrimSpace(explicitOrigin)
	var retiredKind, retiredMachine, retiredSession string
	var prevPane, prevWS, prevSess string
	var prevHist []string
	if prev := sp.st.Workers[name]; prev != nil {
		prevHist = appendUniqueWorkspace(prev.WorkspaceHistory, prev.WorkspaceID)
		// A workspace owned by a pending stop may already be closing.
		if sp.workerStopLocked(prev) == nil {
			if prev.Session != "" && prev.Session != resume {
				retiredKind, retiredMachine, retiredSession = prev.Kind, prev.Machine, prev.Session
			}
			prevPane, prevWS, prevSess = prev.PaneID, prev.WorkspaceID, prev.Session
		}
	}
	originEntry := sp.resolveSpawnOriginLocked(thread, name, by, resume, explicitOrigin)
	if explicitOrigin != "" {
		// A worker event can be an explicit --origin. Use its stored ID even
		// when a replacement has the same creation timestamp.
		originEntry = sp.workerSpawnOriginLocked(explicitOrigin, originEntry)
	}
	topic, topicWarn := sp.resolveSpawnTopicWithGuardLocked(name, resume, explicitOrigin, originEntry, explicitTopic)
	w := &Worker{Name: name, Label: cleanWorkerLabel(label), Kind: kind, Model: model, Effort: effort, Machine: m.ID, Cwd: dir, Task: task, Thread: thread, WorkspaceHistory: prevHist, CreatedBy: by, CreatedAt: sp.now(), Status: workerStatusStarting, OneShot: opts.oneShot, OriginEntry: originEntry, Topic: topic, Session: resume, cwdFallbackNote: cwdFallbackNote, cwdCreatedEmpty: cwdCreatedEmpty, topicLockWarning: topicWarn}
	if topic != "" && originEntry != "" {
		sp.bindEntryTopicLocked(originEntry, topic)
	}
	if normalizeThreadID(thread) == mainThread {
		sp.reviveClosedTopicLocked(topic, originEntry, "", true)
	}
	spawnRef := sp.installWorkerGenerationLocked(w)
	if releaseAutoInFlight != nil {
		sp.releaseAutoInFlightLocked(autoPickedMachine)
		releaseAutoInFlight = nil
	}
	if explicitOrigin == "" && (by == "" || isRouterCreatedBy(by)) {
		if trig := sp.uniqueRunningTimerTurnTriggerLocked(); trig != nil {
			sp.markTimerRunDispatchedLocked(trig, name, cleanIntentSummary(task), sp.now())
		}
	}
	if subscribe {
		th := sp.threadLocked(thread)
		if !contains(th.Subscribers, name) {
			th.Subscribers = append(th.Subscribers, name)
		}
	}
	where := ""
	if !m.Local {
		where = " @ " + m.Name
	}
	verb := "派出"
	if resume != "" {
		verb = "续上"
	}
	sp.addEntryLocked("event", thread, fmt.Sprintf("%s %s（%s%s）：%s", verb, name, kind, where, clip(cleanIntentSummary(task), 120)), name, "spawn")
	if cwdFallbackNote != "" {
		log.Printf("spawn: %s: %s", name, cwdFallbackNote)
		sp.addEntryLocked("event", thread, name+"："+cwdFallbackNote, name, "info")
	}
	spDir := sp.dir
	sp.mu.Unlock()
	if topic != "" && spDir != "" {
		sp.writeMessages()
	}
	sp.forgetWorkerTranscripts(name)
	if retiredSession != "" && retiredMachine == "" && sp.s != nil {
		sp.s.excludeSession(retiredKind, retiredSession)
	}
	if resume != "" && sp.s != nil {
		sp.s.forgetSession(canon, m.ID, resume)
		if m.Local {
			sp.s.unexcludeSession(canon, resume)
		}
	}

	// The default model applies to the default kind of worker.
	sp.mu.Lock()
	defWorkerCanon := kinds[sp.st.Settings.WorkerKind]
	if defWorkerCanon == "" {
		defWorkerCanon = sp.st.Settings.WorkerKind
	}
	if canon == defWorkerCanon {
		if model == "" {
			model = sp.st.Settings.WorkerModel
		}
		if effort == "" {
			effort = sp.st.Settings.WorkerEffort
		}
	}
	if localPlugin != nil {
		if !localPlugin.supportsEffort() {
			effort = ""
		}
	} else if remotePlugin != nil {
		if !remotePlugin.supportsEffort() {
			effort = ""
		}
	} else {
		effort = resolveEngineEffort(kind, model, effort, sp.st.Settings.EngineDefaultEfforts)
	}
	w.Run = &[2]string{model, effort}
	ask := sp.st.Settings.AskPermissions
	sp.mu.Unlock()

	var wargs []string
	switch {
	case localPlugin != nil:
		wargs = withBypassPlugin(modelArgsForPlugin(localPlugin, model, effort), localPlugin, ask)
	case remotePlugin != nil:
		if remotePlugin.Protocol == "acp" {
			if strings.TrimSpace(model) != "" {
				wargs = append(wargs, "--model", strings.TrimSpace(model))
			}
			if strings.TrimSpace(effort) != "" {
				wargs = append(wargs, "--effort", strings.TrimSpace(effort))
			}
			if !ask {
				wargs = append(wargs, "-y")
			}
		}
	default:
		wargs = withBypass(modelArgs(kind, model, effort), kind, ask)
	}

	// started answers whoever is still waiting on the spawn (superSpawn waits
	// a few seconds): a failure it hears it can say at once, as the spawn's
	// own error, instead of as an event after it already said "started".
	started := make(chan error)
	tell := func(err error) bool {
		select {
		case started <- err:
			return true
		default:
			return false
		}
	}
	spawnCtx, spawnCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	sp.mu.Lock()
	if sp.spawningWorkerLocked(spawnRef) != nil {
		sp.registerWorkerSpawnLocked(spawnRef, spawnCancel)
	} else {
		spawnCancel()
	}
	sp.mu.Unlock()
	go func() {
		defer func() {
			spawnCancel()
			sp.mu.Lock()
			sp.clearWorkerSpawnLocked(name, spawnRef.generation)
			sp.mu.Unlock()
		}()
		if spawnCtx.Err() != nil {
			tell(errors.New("worker stopped"))
			return
		}
		var createdMu sync.Mutex
		var createdPane, createdWS string
		ctx := withWorkspaceCreatedCallback(spawnCtx, func(pID, wID string) {
			createdMu.Lock()
			if pID != "" {
				createdPane = pID
			}
			if wID != "" {
				createdWS = wID
			}
			createdMu.Unlock()

			sp.mu.Lock()
			w := sp.waitForSpawningWorkerLocked(spawnRef)
			stoppedOrGone := w == nil
			if !stoppedOrGone {
				sp.bindWorkerLocked(w, pID, wID, "")
				sp.changedLocked()
			}
			hasDB := sp.db != nil
			sp.mu.Unlock()

			if stoppedOrGone {
				if wID != "" && wID != prevWS && sp.s != nil && sp.s.herdr != nil {
					closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
					_ = sp.s.herdr.Call(closeCtx, "workspace.close", map[string]any{"workspace_id": wID}, nil)
					closeCancel()
				}
				if pID != "" && pID != prevPane && sp.s != nil && sp.s.herdr != nil {
					sp.s.herdr.ForgetPane(pID)
				}
				return
			}
			if hasDB {
				sp.flush()
			}
		})
		bin := sp.bin
		if !m.Local && m.Bin != "" {
			bin = m.Bin
		} else if !m.Local {
			bin = "collie"
		}
		var pane, ws string
		var rebound bool
		var err error
		initialPrompt := ""
		if resume == "" {
			initialPrompt = task
		}
		anchor := startAgentAnchor{
			paneID:    prevPane,
			wsID:      prevWS,
			sessionID: firstNonEmpty(resume, prevSess),
			resume:    resume != "",
		}
		launchIn := func(launchDir string) (string, string, bool, error) {
			switch {
			case remotePlugin != nil && remotePlugin.Protocol == "acp":
				args := append(resumeArgs(canon, resume), wargs...)
				p, wsID, e := sp.s.startBridgeAgent(ctx, m.ID, canon, name, launchDir, name, args)
				return p, wsID, false, e
			case remotePlugin != nil && remotePlugin.Protocol == "tui":
				rargs := resumeArgs(canon, resume)
				if strings.EqualFold(strings.TrimSpace(remotePlugin.DetectAs), "codex") {
					rargs = withCodexNoUpdateCheck(rargs)
				}
				p, wsID, e := sp.s.launchRemoteNodeAgent(ctx, m.ID, canon, name, launchDir, name, rargs, model, effort, !ask)
				if p != "" {
					sp.s.markCustomCommandPane(p)
				}
				return p, wsID, false, e
			case localPlugin != nil && localPlugin.Protocol == "tui":
				ov := applyTUIPluginEnv(localPlugin.toLaunchOverride(), localPlugin, model, effort, !ask)
				args := append(resumeArgs(canon, resume), wargs...)
				p, wsID, e := sp.s.startCustomCommandAgentWithPrompt(ctx, "", canon, ov, name, launchDir, name, args, initialPrompt)
				return p, wsID, false, e
			default:
				// codex's resume is a subcommand: it goes first, the flags after it.
				args := append(resumeArgs(canon, resume), wargs...)
				if canon == "claude" {
					// Reporting back is part of the job; don't make it a permission prompt.
					args = append(args, "--allowedTools", strings.Join(collieAllow(bin), ","))
				}
				return sp.s.startAgentWithAnchor(ctx, m.ID, canon, name, launchDir, name, args, initialPrompt, anchor)
			}
		}
		pane, ws, rebound, err = launchIn(dir)
		createdMu.Lock()
		if pane == "" {
			pane = createdPane
		}
		if ws == "" {
			ws = createdWS
		}
		createdMu.Unlock()
		if err != nil && !m.Local && isMissingDirErr(err) && m.Home != "" && dir != m.Home {
			if ws != "" && ws != prevWS && sp.s != nil && sp.s.herdr != nil {
				closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
				_ = sp.s.herdr.Call(closeCtx, "workspace.close", map[string]any{"workspace_id": ws}, nil)
				closeCancel()
				if pane != "" && pane != prevPane {
					sp.s.herdr.ForgetPane(pane)
				}
			}
			createdMu.Lock()
			createdPane, createdWS = "", ""
			createdMu.Unlock()
			origDir := dir
			dir = m.Home
			pane, ws, rebound, err = launchIn(dir)
			createdMu.Lock()
			if pane == "" {
				pane = createdPane
			}
			if ws == "" {
				ws = createdWS
			}
			createdMu.Unlock()
			var retryHE *HerdrError
			if err == nil || (errors.As(err, &retryHE) && retryHE.Code == "agent_not_ready") {
				fbNote := fmt.Sprintf("目录 %s 在 %s 上不存在，已自动回退到家目录 %s", origDir, m.Name, dir)
				log.Printf("spawn: %s: %s", name, fbNote)
				sp.mu.Lock()
				if w := sp.spawningWorkerLocked(spawnRef); w != nil {
					w.Cwd = dir
					w.cwdFallbackNote = fbNote
				}
				sp.addEntryLocked("event", thread, name+"："+fbNote, name, "info")
				sp.mu.Unlock()
			}
		}
		var he *HerdrError
		var authErr *CLIAuthRequiredError
		var quotaErr *WorkerQuotaExhaustedError
		blocked := err != nil && errors.As(err, &he) && he.Code == "agent_not_ready"
		if blocked && pane != "" && sp.s != nil && sp.s.herdr != nil {
			sp.mu.Lock()
			var obs workerObservation
			var wSnap *Worker
			if w := sp.spawningWorkerLocked(spawnRef); w != nil {
				obs = sp.observeWorkerLocked(w)
				cp := Worker{Name: w.Name, Task: w.Task}
				wSnap = &cp
			}
			sp.mu.Unlock()
			authOpts := sp.workerAuthDetectOptions(wSnap)
			rctx, rcancel := context.WithTimeout(context.Background(), 3*time.Second)
			rr, rerr := sp.s.herdr.Read(rctx, pane, "detection", "text", 0)
			rcancel()
			if rerr == nil {
				switch wall, res := sp.evaluateWorkerAuthWall(obs, pane, rr.Text, sp.now()); res {
				case workerAuthConfirmed:
					err = &CLIAuthRequiredError{Kind: canon, Reason: wall.Reason, Rule: wall.Rule, Waiting: wall.Waiting}
					blocked = false
				default:
					if qMsg, qReset, qOK := detectWorkerStartupQuotaScreen(rr.Text, authOpts); qOK {
						err = &WorkerQuotaExhaustedError{Kind: canon, Reason: qMsg, ResetHint: qReset, Phase: "init"}
						blocked = false
					}
				}
			}
		}
		isCLIAuthErr := errors.As(err, &authErr)
		isQuotaErr := errors.As(err, &quotaErr)

		// Re-check worker state before tearing down the workspace: if the
		// startup watchdog already escalated a live dialog to "blocked" and
		// cancelled spawnCtx, keep the workspace open and proceed to brief queuing.
		sp.mu.Lock()
		curPre := sp.spawningWorkerLocked(spawnRef)
		alreadyBlocked := curPre != nil && curPre.Status == workerStatusBlocked
		alreadyStoppedOrEnded := curPre == nil
		if alreadyBlocked && err != nil && !isCLIAuthErr && !isQuotaErr {
			blocked = true
		}
		sp.mu.Unlock()

		if pane != "" && (err == nil || blocked) {
			sp.s.herdr.RememberRun(pane, model, effort)
		}
		closedFailedWS := false
		if err != nil && !blocked && !alreadyStoppedOrEnded && ws != "" && ws != prevWS && sp.s != nil && sp.s.herdr != nil {
			closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
			cerr := sp.s.herdr.Call(closeCtx, "workspace.close", map[string]any{"workspace_id": ws}, nil)
			closeCancel()
			if cerr == nil || isHerdrNotFoundErr(cerr) {
				closedFailedWS = true
				if pane != "" && pane != prevPane {
					sp.s.herdr.ForgetPane(pane)
				}
			} else {
				log.Printf("spawn %s: cleanup failed workspace %s: %v", name, ws, cerr)
			}
		}
		sp.mu.Lock()
		w := sp.waitForSpawningWorkerLocked(spawnRef)
		if w == nil {
			cur := sp.st.Workers[name]
			stopped := cur != nil && cur.generation == spawnRef.generation && cur.Stopped
			sp.mu.Unlock()
			if ws != "" && ws != prevWS && !closedFailedWS && (!rebound || stopped) && sp.s != nil && sp.s.herdr != nil {
				closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
				_ = sp.s.herdr.Call(closeCtx, "workspace.close", map[string]any{"workspace_id": ws}, nil)
				closeCancel()
				if pane != "" && pane != prevPane {
					sp.s.herdr.ForgetPane(pane)
				}
			}
			tell(errors.New("worker stopped"))
			return
		}
		if err != nil && !blocked {
			// Preserve the prior pane/workspace anchor when a spawn/resume fails
			// so a follow-up stop or resume never loses track of the original pane.
			// If cleanup failed to close the new workspace, retain its pane/ws so
			// follow-up stop/GC can still clean it up; if cleanup succeeded, clear
			// the early-bound IDs so we don't keep pointers to a closed workspace.
			failedPane, failedWS, history := pane, ws, w.WorkspaceHistory
			if prevPane != "" || prevWS != "" {
				failedPane, failedWS = prevPane, prevWS
				if ws != "" && ws != prevWS {
					if closedFailedWS {
						history = remove(history, ws)
					} else {
						history = appendUniqueWorkspace(history, ws)
					}
				}
			} else if !closedFailedWS {
				history = appendUniqueWorkspace(history, ws)
			} else {
				failedPane, failedWS = "", ""
				if ws != "" {
					history = remove(history, ws)
				}
			}
			errText := err.Error()
			transition := workerTransitionSpawnFailed
			if isCLIAuthErr {
				errText = formatWorkerCLIAuthError(canon)
			} else if isQuotaErr {
				transition = workerTransitionHardQuota
				errText = fmt.Sprintf("额度已耗尽（初始化期）：%s", clip(quotaErr.Reason, 200))
			}
			now := sp.now()
			if !sp.endWorkerLocked(w, transition, failedPane, failedWS, history, errText, now) {
				sp.mu.Unlock()
				tell(errors.New("worker state changed during spawn"))
				return
			}
			if !tell(err) {
				if isQuotaErr {
					sp.ingestLocked("worker", w.Thread, w.Name, formatWorkerHardQuotaTrigger(name, canon, quotaErr.Reason), "", "", w.Name,
						workerQuotaTriggerMeta(w, canon, errText, quotaErr.ResetHint, orStr(quotaErr.Phase, "init")))
				} else {
					trigBody := fmt.Sprintf("worker %s failed to start: %v", name, err)
					if isCLIAuthErr {
						trigBody = formatWorkerCLIAuthTrigger(name, canon, firstNonEmpty(authErr.Rule, authErr.Reason))
					}
					sp.ingestWorkerTriggerLocked(w, workerTriggerStartFailure, trigBody, "启动失败："+errText)
				}
			}
			sp.changedLocked()
			sp.mu.Unlock()
			if isQuotaErr && sp.s != nil {
				sp.s.onWorkerSettledQuota(canon)
			}
			return
		}
		session := ""
		if rebound {
			if w.Session == "" {
				session = prevSess
			}
			log.Printf("spawn %s: re-bound existing live pane %s (ws %s) on agent_name_taken", name, pane, ws)
		}
		sp.bindWorkerLocked(w, pane, ws, session)
		now := sp.now()
		if rebound {
			if sp.noAgent == nil {
				sp.noAgent = map[string]time.Time{}
			}
			sp.noAgent[w.Name] = now
		}
		if sp.workerReadyAt == nil {
			sp.workerReadyAt = map[string]time.Time{}
		}
		sp.initWorkerRetryMapsLocked()
		sp.workerReadyAt[w.Name] = now
		delete(sp.workerMissed, w.Name)
		delete(sp.workerPendingAck, w.Name)
		if resume != "" {
			// Mark resumed baseline before unlocking so startup working->idle
			// jitter cannot settle and replay a prior turn's final reply.
			ref := sp.workerRefLocked(w)
			cp := *cloneWorker(w)
			sp.mu.Unlock()
			resumeBase := sp.captureLocalWorkerBaseline(ctx, &cp)
			resumeBase.resumed = true
			sp.mu.Lock()
			if sp.activeWorkerForRefLocked(ref) == nil {
				sp.mu.Unlock()
				tell(errors.New("worker stopped"))
				return
			}
			sp.initWorkerRetryMapsLocked()
			sp.workerBaseline[w.Name] = resumeBase
		} else {
			delete(sp.workerBaseline, w.Name)
		}
		status, reason := workerStatusIdle, workerTransitionSpawnReady
		if blocked {
			status, reason = workerStatusBlocked, workerTransitionSpawnBlocked
		}
		if !sp.transitionWorkerLiveLocked(w, status, reason, "", now) {
			sp.mu.Unlock()
			tell(errors.New("worker state changed during spawn"))
			return
		}
		// Queue the task brief under sp.mu before signalling started so a fast
		// stopWorker or respawn cannot race ahead and leave an orphan queued
		// brief (or inject this generation's brief into a successor). The brief
		// is delivered like any other trigger, so it waits politely if the
		// worker is stuck on a startup dialog.
		sp.ingestLocked("system", thread, routerName, workerBrief(bin, w), "", name, name, workerTriggerMeta(w, workerTriggerBrief, w.Task))
		ref := sp.workerRefLocked(w)
		sp.changedLocked()
		sp.mu.Unlock()
		tell(nil)
		if sp.s != nil {
			sp.s.notifyQuotaWorkerUsage()
			// Stale same-topic error workers are cleaned up only after the spawn
			// has been acknowledged and its brief delivered, and off the spawn
			// path entirely, so stopping stale panes never delays `collie spawn`
			// returning. Use a fresh context: this goroutine's 2-minute spawn ctx
			// is cancelled as soon as it returns.
			go func() {
				cctx, ccancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer ccancel()
				sp.s.cleanupSupersededErrorWorkers(cctx, ref)
			}()
		}
	}()
	return w, started, nil
}

// waitForSpawningWorkerLocked lets a launch commit after an unsuccessful Stop.
// The caller holds Super.mu and receives it back after the bounded stop attempt.
func (sp *Super) waitForSpawningWorkerLocked(ref workerRef) *Worker {
	for {
		w := sp.workerForGenerationLocked(ref)
		stop := sp.workerStopLocked(w)
		if stop == nil {
			return sp.spawningWorkerLocked(ref)
		}
		sp.mu.Unlock()
		<-stop.done
		sp.mu.Lock()
	}
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

var (
	intentFenceRe     = regexp.MustCompile("(?s)```.*?```")
	intentImgRe       = regexp.MustCompile(`\[image:[^\]]+\]|!\[[^\]\n]*\]\([^)\n]+\)`)
	intentMdLinkRe    = regexp.MustCompile(`\[([^\]\n]+)\]\([^)\n]+\)`)
	intentLeadMdRe    = regexp.MustCompile(`^\s*(?:[#>*•\-]+|\d+[.)])\s+`)
	intentHeadingRe   = regexp.MustCompile(`^\s*(?:#{1,6}\s+.*|\*\*[^*]{1,28}\*\*\s*[:：]?|【[^】]{1,18}】|\[[^\]]{1,18}\])$`)
	intentGoalOnlyRe  = regexp.MustCompile(`(?i)^(?:任务目标|核心目标|目标|任务说明|目的|需求|工作目标|Goal|Objective|Task)\s*[:：]?\s*$`)
	intentSecOnlyRe   = regexp.MustCompile(`(?i)^(?:背景|上下文|约束|注意|安全红线|交付物|要求|前置条件|验收标准|Context|Background|Constraints|Requirements|Deliverables)\s*[:：]?\s*$`)
	intentInlineGoalR = regexp.MustCompile(`(?i)^(?:任务目标|核心目标|目标|任务说明|目的|Goal|Objective)\s*[:：]\s*(.+)$`)
)

// cleanIntentSummary extracts the first meaningful human-readable intent line
// from a worker task brief, skipping Markdown heading shells like "### 目标"
// and bare section headers while promoting the line immediately following a
// goal heading.
func cleanIntentSummary(task string) string {
	raw := strings.TrimSpace(task)
	if raw == "" {
		return ""
	}
	if idx := strings.Index(raw, workerBriefFooterHeading); idx >= 0 {
		raw = strings.TrimSpace(raw[:idx])
	}
	raw = intentFenceRe.ReplaceAllString(raw, " ")
	raw = intentImgRe.ReplaceAllString(raw, " ")
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return firstLine(task)
	}
	stripLine := func(line string) string {
		s := intentLeadMdRe.ReplaceAllString(line, "")
		s = intentMdLinkRe.ReplaceAllString(s, "$1")
		s = strings.NewReplacer("**", "", "__", "", "~~", "", "`", "").Replace(s)
		return strings.Join(strings.Fields(s), " ")
	}
	var goalCands, bodyCands []string
	expectGoalNext := false
	for _, rawLine := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" {
			continue
		}
		plain := stripLine(trimmed)
		if plain == "" {
			continue
		}
		if m := intentInlineGoalR.FindStringSubmatch(plain); len(m) > 1 && strings.TrimSpace(m[1]) != "" {
			goalCands = append(goalCands, strings.TrimSpace(m[1]))
			expectGoalNext = false
			continue
		}
		isMdHeading := strings.HasPrefix(trimmed, "#") && intentLeadMdRe.MatchString(trimmed)
		if intentGoalOnlyRe.MatchString(plain) {
			expectGoalNext = true
			continue
		}
		if intentSecOnlyRe.MatchString(plain) || (isMdHeading && len([]rune(plain)) <= 16) || intentHeadingRe.MatchString(trimmed) {
			expectGoalNext = false
			continue
		}
		if expectGoalNext {
			goalCands = append(goalCands, plain)
			expectGoalNext = false
		} else {
			bodyCands = append(bodyCands, plain)
		}
	}
	if len(goalCands) > 0 {
		return goalCands[0]
	}
	if len(bodyCands) > 0 {
		return bodyCands[0]
	}
	return firstLine(task)
}

// workerBriefDefaultScopeNote is the positive default delivery boundary appended
// inside the "Local collaboration notes" footer of every freshly spawned worker.
// Carrying this baseline at runtime keeps routine spawn briefs slim without
// conflicting with tasks that explicitly request push, deploy, external sends,
// or standalone summary files.
const workerBriefDefaultScopeNote = "- Default scope: local edits and local verification; perform git push, production deploys/restarts, external messages, or standalone summary files only when explicitly requested in the task above."

// workerBrief builds the first task prompt handed to a freshly spawned
// Worker. The task body leads; the closing notes are plain, neutral local CLI
// collaboration guidance (keeping the stable "Local collaboration notes" footer
// anchor without bracketed control headers or exfiltration-shaped wording).
func workerBrief(bin string, w *Worker) string {
	bin = orStr(strings.TrimSpace(bin), "collie")
	task := strings.TrimSpace(w.Task)
	var b strings.Builder
	b.WriteString(task)
	b.WriteString("\n\n")
	fmt.Fprintf(&b, "%s for worker %q (thread %s):\n", workerBriefFooterHeading, w.Name, w.Thread)
	b.WriteString(workerBriefDefaultScopeNote)
	b.WriteByte('\n')
	if canonicalSessionKind(w.Kind) == windowsCodexKind {
		// The backend shell is native Windows, not the Herdr/WSL shell.
		// The bridge exports the originating distro and Collie data directory.
		psQuote := func(v string) string { return "'" + strings.ReplaceAll(v, "'", "''") + "'" }
		cmd := fmt.Sprintf(`wsl.exe --distribution $env:COLLIE_WSL_DISTRO --exec env "COLLIE_HOME=$env:COLLIE_WSL_HOME" %s report --worker %s`, psQuote(bin), psQuote(w.Name))
		fmt.Fprintf(&b, "- Required when done or awaiting confirmation: from Windows PowerShell, if permitted, run `%s` followed by your quoted summary. Prefix blocked updates with BLOCKED:. If the environment or permission is unavailable, just reply in this chat; do not bypass approvals.\n", cmd)
		return b.String()
	}
	fmt.Fprintf(&b, "- Required when done or awaiting confirmation (including read-only findings/proposals): run `%s report` with a brief summary of your result.\n", bin)
	fmt.Fprintf(&b, "- If you are blocked on a user decision or missing access, note it via `%s report` prefixed with BLOCKED: and your suggested option.\n", bin)
	return b.String()
}

func (sp *Super) Report(name, text string) error {
	return sp.reportWorker(name, "", text)
}

func (sp *Super) reportWorker(name, pane, text string) error {
	return sp.reportWorkerWithOpts(name, pane, text, false)
}

func (sp *Super) reportWorkerWithOpts(name, pane, text string, done bool) error {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	w := sp.st.Workers[name]
	if name == "" && pane != "" {
		for _, candidate := range sp.st.Workers {
			if candidate != nil && candidate.PaneID == pane && !candidate.Ended {
				w = candidate
				break
			}
		}
	}
	if w == nil {
		if name == "" {
			return errWorkerReportUnknownPane
		}
		return fmt.Errorf("unknown worker %s", name)
	}
	name = w.Name
	now := sp.now()
	if !sp.recordWorkerReportLocked(w, text, now) {
		return fmt.Errorf("worker %s changed before report", name)
	}
	tr := sp.ingestWorkerEventLocked(w, workerTriggerReport, fmt.Sprintf("report from %s:\n%s", name, text),
		text, name+" 回报："+clip(text, 160), "done")
	if isBlockedWorkerReport(text) {
		sp.cancelWorkerOneShotRetireLocked(w.Name)
	} else if w.OneShot || done {
		if tr != nil && !w.Keep {
			if tr.Meta == nil {
				tr.Meta = map[string]string{}
			}
			tr.Meta[triggerMetaOneShotState] = "auto-hibernating"
		}
		if done {
			if rt, ok := sp.workerReportState[w.Name]; ok && rt.reportAt.Equal(now) {
				rt.oneShotDone = true
				sp.workerReportState[w.Name] = rt
			}
		}
		// Arm immediately only when the worker is already idle/done at report
		// time; while still working, defer until workerSettled confirms
		// suppressSettled==true so closing replies >6s are not raced or vetoed.
		if w.Status == workerStatusIdle || w.Status == workerStatusDone {
			sp.scheduleWorkerOneShotRetireLocked(w, now)
		}
	}
	return nil
}

var errWorkerReportUnknownPane = errors.New("could not tell which worker you are; pass --worker <name>")

// relaunchWorkerWithBypass losslessly relaunches an idle/done native CLI
// worker whose live process argv lost its bypass flag (for example after herdr
// restarts and restores a bare `agy --conversation <id>` pane). Requires a
// known sessionID so conversation history is never lost.
func (sp *Super) relaunchWorkerWithBypass(ctx context.Context, ref workerRef, canon, sessionID string) bool {
	name, oldPane := ref.name, ref.paneID
	sessionID = strings.TrimSpace(sessionID)
	if sp == nil || sp.s == nil || sp.s.herdr == nil || name == "" || oldPane == "" || sessionID == "" || !isNativeBypassCheckedKind(canon) {
		return false
	}
	now := sp.now()
	sp.mu.Lock()
	w := sp.activeWorkerForRefLocked(ref)
	if w == nil || (w.Status != workerStatusIdle && w.Status != workerStatusDone) || sp.isQuarantinedWorkerLocked(w) {
		sp.mu.Unlock()
		return false
	}
	if sp.bypassRelaunching[name] {
		sp.mu.Unlock()
		return false
	}
	if sp.bypassRelaunchAt == nil {
		sp.bypassRelaunchAt = map[string]time.Time{}
	}
	if last := sp.bypassRelaunchAt[name]; !last.IsZero() && now.Sub(last) < 45*time.Second {
		sp.mu.Unlock()
		return false
	}
	if sp.bypassRelaunching == nil {
		sp.bypassRelaunching = map[string]bool{}
	}
	sp.bypassRelaunching[name] = true
	sp.bypassRelaunchAt[name] = now
	delete(sp.workerNeedsBypassRelaunch, name)
	obs := sp.observeWorkerLocked(w)
	wsID, cwd, machine := w.WorkspaceID, w.Cwd, workerMachineID(w)
	wKind, wModel, wEffort := w.Kind, w.Model, w.Effort
	if wModel == "" && wEffort == "" && w.Run != nil {
		wModel, wEffort = w.Run[0], w.Run[1]
	}
	engDefaults := maps.Clone(sp.st.Settings.EngineDefaultEfforts)
	sp.mu.Unlock()
	bin := sp.binForTarget(name)

	defer func() {
		sp.mu.Lock()
		delete(sp.bypassRelaunching, name)
		sp.mu.Unlock()
	}()

	if wsID == "" {
		var p Pane
		if sp.s.herdr.Call(ctx, "pane.get", map[string]any{"pane_id": oldPane}, &struct {
			Pane *Pane `json:"pane"`
		}{&p}) == nil && p.WorkspaceID != "" {
			wsID = p.WorkspaceID
		}
	}
	if !sp.workerObservationCurrent(obs) {
		return false
	}
	if wsID != "" {
		closeCtx, closeCancel := context.WithTimeout(ctx, 8*time.Second)
		_ = sp.s.herdr.Call(closeCtx, "workspace.close", map[string]any{"workspace_id": wsID}, nil)
		closeCancel()
	}
	if !sp.workerObservationCurrent(obs) {
		return false
	}

	wargs := withBypass(modelArgsWithDefaults(wKind, wModel, wEffort, engDefaults), wKind, false)
	args := append(resumeArgs(canon, sessionID), wargs...)
	if canon == "claude" {
		args = append(args, "--allowedTools", strings.Join(collieAllow(bin), ","))
	}
	lctx, lcancel := context.WithTimeout(ctx, 90*time.Second)
	newPane, newWS, err := sp.s.startAgent(lctx, machine, canon, name, cwd, name, args)
	lcancel()

	var he *HerdrError
	if err != nil && !(errors.As(err, &he) && he.Code == "agent_not_ready") {
		log.Printf("worker %s bypass relaunch failed (kind=%s session=%s): %v", name, canon, sessionID, err)
		sp.mu.Lock()
		if sp.observedWorkerLocked(obs) != nil {
			if sp.workerNeedsBypassRelaunch == nil {
				sp.workerNeedsBypassRelaunch = map[string]bool{}
			}
			sp.workerNeedsBypassRelaunch[name] = true
		}
		sp.mu.Unlock()
		return false
	}

	sp.mu.Lock()
	if cur := sp.observedWorkerLocked(obs); cur != nil {
		sp.bindWorkerLocked(cur, newPane, newWS, sessionID)
		if sp.workerReadyAt == nil {
			sp.workerReadyAt = map[string]time.Time{}
		}
		sp.workerReadyAt[name] = time.Now()
		delete(sp.workerMissed, name)
		sp.clearWorkerBlockedLocked(name)
		sp.changedLocked()
	} else {
		sp.mu.Unlock()
		if newWS != "" && newWS != wsID {
			closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = sp.s.herdr.Call(closeCtx, "workspace.close", map[string]any{"workspace_id": newWS}, nil)
			cancel()
		}
		return false
	}
	if sp.bypassVerified == nil {
		sp.bypassVerified = map[string]bool{}
	}
	delete(sp.bypassVerified, oldPane)
	if newPane != "" {
		sp.bypassVerified[newPane] = true
	}
	hasDB := sp.db != nil
	sp.mu.Unlock()
	if hasDB {
		sp.flush()
	}
	log.Printf("worker %s bypass relaunch succeeded: kind=%s pane=%s->%s session=%s", name, canon, oldPane, newPane, sessionID)
	return true
}

// workerLabels returns the display labels of active workers, keyed by pane_id
// and ASCII worker name, so GET /api/state can expose them without holding
// sp.mu across herdr RPCs.
func cleanEffortForView(raw string) string {
	e := strings.TrimSpace(raw)
	if strings.EqualFold(e, "default") {
		return ""
	}
	return e
}

func resolveWorkerEffectiveRun(w *Worker) (model, effort string, run *[2]string) {
	if w == nil {
		return "", "", nil
	}
	if w.Run != nil {
		model = strings.TrimSpace(w.Run[0])
		effort = cleanEffortForView(w.Run[1])
	}
	if model == "" {
		model = strings.TrimSpace(w.Model)
	}
	if effort == "" {
		effort = cleanEffortForView(w.Effort)
	}
	if w.Run != nil || model != "" || effort != "" {
		r := [2]string{model, effort}
		run = &r
	}
	return model, effort, run
}

type workerSessionRef struct {
	Kind    string
	Session string
}

type workerMachineSessionKey struct {
	machine string
	session string
}

type workerDirRecord struct {
	dir string
	at  time.Time
}

func (sp *Super) localWorkerCreatedAt(pane, local string) (time.Time, bool) {
	if sp == nil {
		return time.Time{}, false
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.st == nil {
		return time.Time{}, false
	}
	for _, w := range sp.st.Workers {
		if w == nil || w.Ended || w.Machine != "" || w.PaneID == "" || w.CreatedAt.IsZero() {
			continue
		}
		wLocal, _ := split(w.PaneID)
		if w.PaneID == pane || wLocal == local {
			return w.CreatedAt, true
		}
	}
	return time.Time{}, false
}

func (sp *Super) knownWorkerPane(pane, local, machine string) (kind, status string, ok bool) {
	if sp == nil {
		return "", "", false
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.st == nil {
		return "", "", false
	}
	for _, w := range sp.st.Workers {
		if w == nil || w.Ended || w.PaneID == "" {
			continue
		}
		wLocal, _ := split(w.PaneID)
		if w.PaneID != pane && !(machine == "" && w.Machine == "" && wLocal == local) {
			continue
		}
		k := strings.TrimSpace(w.Kind)
		if k == "" || strings.EqualFold(k, "shell") {
			continue
		}
		st := strings.TrimSpace(w.Status)
		if st == "" || st == "shell" {
			st = "starting"
		}
		return k, st, true
	}
	return "", "", false
}

func (sp *Super) localWorkerSessionForPane(pane, local, kind string) string {
	if sp == nil {
		return ""
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.st == nil {
		return ""
	}
	for _, w := range sp.st.Workers {
		if w == nil || w.Ended || w.Session == "" || w.Machine != "" || w.PaneID == "" {
			continue
		}
		wLocal, _ := split(w.PaneID)
		if (w.PaneID == pane || wLocal == local) && canonicalSessionKind(w.Kind) == kind {
			return w.Session
		}
	}
	return ""
}

func (sp *Super) localWorkerInitialTask(pane, local, wantName string) string {
	if sp == nil {
		return ""
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.st == nil {
		return ""
	}
	for _, w := range sp.st.Workers {
		if w == nil || w.Ended || w.Machine != "" || strings.TrimSpace(w.Task) == "" {
			continue
		}
		// Resumed workers keep an earlier conversation whose first user
		// message is unrelated to the follow-up task.
		if w.Session != "" {
			continue
		}
		wLocal, _ := split(w.PaneID)
		if (w.PaneID != "" && (w.PaneID == pane || wLocal == local)) || (wantName != "" && w.Name == wantName) {
			return w.Task
		}
	}
	return ""
}

func (sp *Super) appendLocalWorkerClaimedSessions(out map[string]bool, kind, excludePane, excludeLocal string) {
	if sp == nil || out == nil {
		return
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.st == nil {
		return
	}
	for _, w := range sp.st.Workers {
		if w == nil || w.Session == "" || w.Machine != "" {
			continue
		}
		if canonicalSessionKind(w.Kind) != kind {
			continue
		}
		if !w.Ended && w.PaneID != "" {
			wLocal, _ := split(w.PaneID)
			if w.PaneID == excludePane || wLocal == excludeLocal {
				continue
			}
		}
		out[w.Session] = true
	}
}

func (sp *Super) workerSessionsForMachine(machine string) []workerSessionRef {
	if sp == nil || machine == "" {
		return nil
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.st == nil {
		return nil
	}
	var out []workerSessionRef
	for _, w := range sp.st.Workers {
		if w != nil && w.Machine == machine && w.Session != "" {
			out = append(out, workerSessionRef{Kind: w.Kind, Session: w.Session})
		}
	}
	return out
}

func (sp *Super) activeWorkerPaneContexts(machine string) []nodePaneContext {
	if sp == nil || machine == "" {
		return nil
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.st == nil {
		return nil
	}
	var out []nodePaneContext
	for _, w := range sp.st.Workers {
		if w == nil || w.Ended || w.Machine != machine || w.PaneID == "" {
			continue
		}
		local, _ := split(w.PaneID)
		pc := nodePaneContext{
			PaneID:          local,
			Name:            w.Name,
			Kind:            canonicalSessionKind(w.Kind),
			Cwd:             w.Cwd,
			ExplicitSession: w.Session,
		}
		if w.Session == "" && strings.TrimSpace(w.Task) != "" {
			pc.Prompt = w.Task
		}
		out = append(out, pc)
	}
	return out
}

func (sp *Super) recentWorkerDirs(machine string) []workerDirRecord {
	if sp == nil {
		return nil
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.st == nil {
		return nil
	}
	var out []workerDirRecord
	for _, w := range sp.st.Workers {
		if w == nil || w.Machine != machine || strings.TrimSpace(w.Cwd) == "" {
			continue
		}
		at := w.CreatedAt
		if w.ReportAt.After(at) {
			at = w.ReportAt
		}
		out = append(out, workerDirRecord{dir: w.Cwd, at: at})
	}
	st := sp.st.Settings
	if st.WorkerMachine == machine && strings.TrimSpace(st.WorkerCwd) != "" {
		out = append(out, workerDirRecord{dir: st.WorkerCwd})
	}
	return out
}

func (sp *Super) ownedWorkerSessions() (workerNames map[string]bool, sessions map[workerMachineSessionKey]bool) {
	workerNames = map[string]bool{}
	sessions = map[workerMachineSessionKey]bool{}
	if sp == nil {
		return workerNames, sessions
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.st == nil {
		return workerNames, sessions
	}
	for name, w := range sp.st.Workers {
		workerNames[name] = true
		if w != nil && w.Session != "" {
			sessions[workerMachineSessionKey{machine: w.Machine, session: w.Session}] = true
		}
	}
	return workerNames, sessions
}

func (sp *Super) storedWorkerLabel(name string) (string, bool) {
	rdb := sp.readDB()
	if rdb == nil || name == "" {
		return "", false
	}
	var wLabel string
	if err := rdb.QueryRow(`SELECT label FROM workers WHERE name=?`, name).Scan(&wLabel); err != nil {
		return "", false
	}
	return wLabel, true
}
