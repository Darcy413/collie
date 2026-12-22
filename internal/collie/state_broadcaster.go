package collie

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	superResyncInterval          = 30 * time.Second
	defaultSuperCoalesceInterval = 1500 * time.Millisecond
	stateBroadcasterCacheMaxAge  = 2 * time.Second
)

type stateCacheKey struct {
	herdrRev  uint64
	serverRev uint64
	superGen  uint64
}

func (s *Server) stateCacheKey() stateCacheKey {
	if s == nil {
		return stateCacheKey{}
	}
	return stateCacheKey{
		herdrRev:  s.herdr.metadataRev(),
		serverRev: s.stateRev.Load(),
		superGen:  s.sup.sseGeneration(),
	}
}

func (s *Server) freshBroadcasterState() (stateSnapshot, bool) {
	if !s.broadcasterRunning() {
		return stateSnapshot{}, false
	}
	snap := s.broadcaster().snapshot()
	if !snap.hasState || !snap.stateCacheValid || len(snap.stateJSON) == 0 || snap.stateETag == "" {
		return stateSnapshot{}, false
	}
	if snap.stateAt.IsZero() || time.Since(snap.stateAt) > stateBroadcasterCacheMaxAge {
		return stateSnapshot{}, false
	}
	if snap.stateKey != s.stateCacheKey() {
		return stateSnapshot{}, false
	}
	return snap, true
}

func (s *Server) freshBroadcasterSuper(tasksSig string, now time.Time) (stateSnapshot, bool) {
	if s == nil || s.sup == nil || !s.broadcasterRunning() {
		return stateSnapshot{}, false
	}
	snap := s.broadcaster().snapshot()
	if !snap.hasSuper || !snap.superCacheValid || snap.superHasTTL || len(snap.superJSON) == 0 || snap.superETag == "" {
		return stateSnapshot{}, false
	}
	if snap.superAt.IsZero() || time.Since(snap.superAt) > stateBroadcasterCacheMaxAge {
		return stateSnapshot{}, false
	}
	var (
		routerAlive  bool
		routerStatus string
	)
	if s.herdr != nil {
		var liveFresh bool
		_, routerAlive, routerStatus, liveFresh = s.sup.freshLiveDigestWithRouter(now, stateBroadcasterCacheMaxAge)
		if !liveFresh {
			return stateSnapshot{}, false
		}
	}
	if snap.superBcastRev != s.computeSuperBroadcasterRev(tasksSig, routerAlive, routerStatus, now) {
		return stateSnapshot{}, false
	}
	return snap, true
}

type broadcastRefreshKind int

const (
	refreshFull broadcastRefreshKind = iota
	refreshTick
	refreshSuper
	refreshState
	refreshQuota
)

type superLiveDigest struct {
	routerAlive   bool
	routerPane    string
	routerStatus  string
	routerKind    string
	routerSession string
	routerHealth  string
}

func computeSuperLiveDigest(live map[string]liveAgent) superLiveDigest {
	return computeSuperLiveDigestWithHealth(live, "")
}

func computeSuperLiveDigestWithHealth(live map[string]liveAgent, routerHealth string) superLiveDigest {
	lr, ok := live[routerName]
	if !ok {
		return superLiveDigest{}
	}
	return superLiveDigest{
		routerAlive:   true,
		routerPane:    lr.Pane,
		routerStatus:  lr.Status,
		routerKind:    lr.Kind,
		routerSession: lr.Session,
		routerHealth:  routerHealth,
	}
}

func superViewHasEphemeralTTL(v *superView) bool {
	if v == nil {
		return false
	}
	if v.Router.SilentAck != nil || v.UpdateError != nil {
		return true
	}
	for _, w := range v.Workers {
		if w != nil && w.AskSilenced {
			return true
		}
	}
	return false
}

// superUrgentDigest captures human-facing state fields that must flush to SSE
// immediately (0ms delay), while pure worker/background status churn is
// smoothly coalesced over coalesceInterval (default 1.5s).
type superUrgentDigest struct {
	chatRev              int
	entriesHash          [16]byte
	lastReadEntryID      string
	pinsHash             [16]byte
	settingsHash         [16]byte
	dismissedLen         int
	pendingIDsLen        int
	hasDeleteHold        bool
	silentAckSeq         uint64
	pendingSwitchSeq     uint64
	routerErrPtr         *RouterErrorView
	handover             bool
	dream                bool
	routerLaunching      bool
	routerRetrying       bool
	routerNudged         bool
	pendingUpdateState   string
	pendingUpdateDLState string
	pendingUpdateVersion string
	hasUpdateErr         bool
}

// superBroadcasterRev captures every urgent, structural, and router state
// dimension that must immediately invalidate the broadcaster's cached
// /api/super snapshot, while deliberately excluding high-frequency background
// noise that does not invalidate the broadcaster snapshot (SQLite dirty flag,
// dirtyGen, watchRouter screen sample counter/timestamps, router token usage
// samples, unrelated pane liveDigest/TerminalTitle churn, and non-urgent
// worker sseGen churn inside coalesceWin).
type superBroadcasterRev struct {
	herdrRev           uint64
	serverRev          uint64
	tasksSig           string
	urgent             superUrgentDigest
	notifyConfigured   bool
	stallMinutes       int
	timersLen          int
	enabledTimers      int
	workersLen         int
	workerGen          uint64
	endedWorkers       int
	stoppedWorkers     int
	askSilencedWorkers int
	routerAlive        bool
	routerStatus       string
	routerHealth       string
	integrations       IntegrationsSummary
	hasIntegrations    bool
	peers              PeersSummary
	hasPeers           bool
	plugins            LocalPluginsSummary
	hasPlugins         bool
	pairedBrowsers     int
}

func (s *Server) computeSuperBroadcasterRev(tasksSig string, routerAlive bool, routerStatus string, now time.Time) superBroadcasterRev {
	if s == nil || s.sup == nil {
		return s.computeSuperBroadcasterRevLocked(superExternalSummaries{}, tasksSig, routerAlive, routerStatus, now)
	}
	ext := s.collectSuperExternalSummaries()
	s.sup.mu.Lock()
	rev := s.computeSuperBroadcasterRevLocked(ext, tasksSig, routerAlive, routerStatus, now)
	s.sup.mu.Unlock()
	return rev
}

func (s *Server) computeSuperBroadcasterRevLocked(ext superExternalSummaries, tasksSig string, routerAlive bool, routerStatus string, now time.Time) superBroadcasterRev {
	rev := superBroadcasterRev{
		tasksSig:        tasksSig,
		routerAlive:     routerAlive,
		routerStatus:    routerStatus,
		integrations:    ext.integrations,
		hasIntegrations: ext.hasIntegrations,
		peers:           ext.peers,
		hasPeers:        ext.hasPeers,
		plugins:         ext.plugins,
		hasPlugins:      ext.hasPlugins,
		pairedBrowsers:  ext.pairedBrowsers,
	}
	if s == nil {
		return rev
	}
	rev.herdrRev = s.herdr.metadataRev()
	rev.serverRev = s.stateRev.Load()
	sp := s.sup
	if sp == nil {
		return rev
	}
	rev.urgent = s.computeSuperUrgentDigestLocked(now)
	rev.workerGen = sp.workerGeneration
	effStatus := "asleep"
	if routerAlive {
		effStatus = routerStatus
	} else if sp.routerLaunching {
		effStatus = "starting"
	}
	if sp.dream != nil {
		effStatus = "dreaming"
	}
	retrying := sp.routerRetrying && routerAlive && sp.dream == nil && sp.handover == nil && (effStatus == "idle" || effStatus == "done")
	if retrying {
		effStatus = "working"
	}
	rev.routerHealth = sp.routerHealthLocked(routerAlive, effStatus, retrying, now).Health
	if sp.st != nil {
		rev.stallMinutes = sp.st.Settings.StallMinutes
		rev.notifyConfigured = sp.st.Settings.NotifyLark || strings.TrimSpace(sp.st.Settings.NotifyWebhook) != ""
		rev.timersLen = len(sp.st.Timers)
		for _, t := range sp.st.Timers {
			if t != nil && t.Enabled {
				rev.enabledTimers++
			}
		}
		rev.workersLen = len(sp.st.Workers)
		for _, w := range sp.st.Workers {
			if w == nil {
				continue
			}
			if w.Ended {
				rev.endedWorkers++
			}
			if w.Stopped {
				rev.stoppedWorkers++
			}
			if !w.Ended && !w.Stopped && sp.workerAskSilencedLocked(w, now) {
				rev.askSilencedWorkers++
			}
		}
	}
	return rev
}

func (s *Server) computeSuperRevs(allWorkers bool, tasksSig string, liveDigest [16]byte, routerAlive bool, routerStatus string, now time.Time) (superStateRev, superBroadcasterRev) {
	ext := s.collectSuperExternalSummaries()
	if s == nil || s.sup == nil {
		return superStateRev{allWorkers: allWorkers, tasksSig: tasksSig, liveDigest: liveDigest},
			superBroadcasterRev{tasksSig: tasksSig, routerAlive: routerAlive, routerStatus: routerStatus}
	}
	s.sup.mu.Lock()
	stateRev := s.computeSuperStateRevLocked(ext, allWorkers, tasksSig, liveDigest, routerAlive, routerStatus, now)
	bcastRev := s.computeSuperBroadcasterRevLocked(ext, tasksSig, routerAlive, routerStatus, now)
	s.sup.mu.Unlock()
	return stateRev, bcastRev
}

func (s *Server) computeSuperUrgentDigest(now time.Time) superUrgentDigest {
	if s == nil || s.sup == nil {
		return superUrgentDigest{}
	}
	sp := s.sup
	sp.mu.Lock()
	defer sp.mu.Unlock()
	return s.computeSuperUrgentDigestLocked(now)
}

func (s *Server) computeSuperUrgentDigestLocked(now time.Time) superUrgentDigest {
	var d superUrgentDigest
	if s == nil || s.sup == nil {
		return d
	}
	sp := s.sup
	d.hasDeleteHold = now.Before(sp.lastChatDeleteUntil)
	d.silentAckSeq = sp.routerSilentAckSeq
	d.pendingSwitchSeq = sp.pendingEngineSwitchSeq
	d.routerErrPtr = sp.routerErr
	d.handover = sp.handover != nil
	d.dream = sp.dream != nil
	d.routerLaunching = sp.routerLaunching
	d.routerRetrying = sp.routerRetrying
	d.routerNudged = sp.routerNudged
	if sp.pendingUpdate != nil {
		d.pendingUpdateState = sp.pendingUpdate.state
		d.pendingUpdateDLState = sp.pendingUpdate.dlState
		d.pendingUpdateVersion = sp.pendingUpdate.version
	}
	d.hasUpdateErr = sp.lastUpdateErrorViewLocked(now) != nil
	if sp.st == nil {
		return d
	}
	d.chatRev = sp.st.ChatRevision
	d.lastReadEntryID = sp.st.LastReadEntryID
	d.dismissedLen = len(sp.st.Dismissed)
	d.pendingIDsLen = len(sp.st.PendingIDs)

	eh := sha256.New()
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], uint64(len(sp.st.Entries)))
	eh.Write(buf[:])
	start := max(0, len(sp.st.Entries)-60)
	for _, e := range sp.st.Entries[start:] {
		if e == nil {
			continue
		}
		eh.Write([]byte(e.ID))
		eh.Write([]byte{0})
		binary.LittleEndian.PutUint64(buf[:], uint64(len(e.Text)))
		eh.Write(buf[:])
		eh.Write([]byte(e.Topic))
		eh.Write([]byte{0})
		if e.Pick != nil {
			eh.Write([]byte(e.Pick.State))
			eh.Write([]byte{0})
			eh.Write([]byte(e.Pick.Text))
		}
		eh.Write([]byte{0})
		binary.LittleEndian.PutUint64(buf[:], uint64(len(e.Reactions)))
		eh.Write(buf[:])
		for _, r := range e.Reactions {
			eh.Write([]byte(r.Kind))
			eh.Write([]byte{0})
			eh.Write([]byte(r.By))
			binary.LittleEndian.PutUint64(buf[:], uint64(r.Count))
			eh.Write(buf[:])
			eh.Write([]byte(r.Note))
		}
		if e.SilentAck {
			eh.Write([]byte{'1'})
		} else {
			eh.Write([]byte{'0'})
		}
		eh.Write([]byte{'\n'})
	}
	copy(d.entriesHash[:], eh.Sum(nil)[:16])

	ph := sha256.New()
	for _, id := range sp.st.Pinned {
		ph.Write([]byte(id))
		ph.Write([]byte{0})
	}
	ph.Write([]byte{1})
	for _, tp := range sp.st.PinnedTopics {
		ph.Write([]byte(tp))
		ph.Write([]byte{0})
	}
	if len(sp.st.ClosedTopics) > 0 {
		ph.Write([]byte{2})
		ckeys := make([]string, 0, len(sp.st.ClosedTopics))
		for k := range sp.st.ClosedTopics {
			ckeys = append(ckeys, k)
		}
		sort.Strings(ckeys)
		for _, k := range ckeys {
			ph.Write([]byte(k))
			ph.Write([]byte{0})
			ph.Write([]byte(sp.st.ClosedTopics[k]))
			ph.Write([]byte{0})
		}
	}
	copy(d.pinsHash[:], ph.Sum(nil)[:16])

	sh := sha256.New()
	st := sp.st.Settings
	if st.Paused {
		sh.Write([]byte{'1'})
	} else {
		sh.Write([]byte{'0'})
	}
	if st.delegateDecisionEnabled() {
		sh.Write([]byte{'1'})
	} else {
		sh.Write([]byte{'0'})
	}
	sh.Write([]byte(st.delegateDecisionLabel()))
	sh.Write([]byte{0})
	uip := st.uiPrefsView()
	binary.LittleEndian.PutUint64(buf[:], uint64(uip.UpdatedAt))
	sh.Write(buf[:])
	sh.Write([]byte(uip.Coat))
	sh.Write([]byte{0})
	sh.Write([]byte(uip.PhrasePack))
	sh.Write([]byte{0})
	sh.Write([]byte(uip.PhraseCustom))
	sh.Write([]byte{0})
	if uip.ComposerDispatchBarEnabled {
		sh.Write([]byte{'1'})
	} else {
		sh.Write([]byte{'0'})
	}
	sh.Write([]byte(st.RouterKind))
	sh.Write([]byte{0})
	sh.Write([]byte(st.RouterModel))
	sh.Write([]byte{0})
	sh.Write([]byte(st.RouterEffort))
	copy(d.settingsHash[:], sh.Sum(nil)[:16])
	return d
}

func endedWorkerIndexEqual(a, b []EndedWorkerIndexEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := &a[i], &b[i]
		if x.Name != y.Name || x.Label != y.Label || x.Kind != y.Kind ||
			x.Machine != y.Machine || x.Status != y.Status ||
			x.Ended != y.Ended || x.Stopped != y.Stopped || x.Aborted != y.Aborted ||
			x.Session != y.Session || x.SessionKey != y.SessionKey ||
			x.CreatedBy != y.CreatedBy || x.Topic != y.Topic ||
			!x.CreatedAt.Equal(y.CreatedAt) || !x.EndedAt.Equal(y.EndedAt) {
			return false
		}
	}
	return true
}

type superSectionHashes struct {
	pinned      string
	workers     string
	entries     string
	topics      string
	threads     string
	endedWorker string
}

type superWorkerEntry struct {
	name string
	hash string
	raw  []byte
}

type superWorkerKey struct {
	name string
	hash string
}

func snapshotWorkerKeys(entries []superWorkerEntry) []superWorkerKey {
	if len(entries) == 0 {
		return nil
	}
	out := make([]superWorkerKey, len(entries))
	for i, e := range entries {
		out[i] = superWorkerKey{name: e.name, hash: e.hash}
	}
	return out
}

// buildWorkersPatchJSON returns a compact JSON array containing only the
// changed worker objects when worker list structure (count, order, and name
// per slot) is unchanged — e.g. 1–4 active workers updating status, note, or
// report while historical/idle workers remain untouched.
func buildWorkersPatchJSON(cur []superWorkerEntry, prev []superWorkerKey) ([]byte, bool) {
	if len(cur) < 2 || len(cur) != len(prev) {
		return nil, false
	}
	maxPatch := min(4, len(cur)/2)
	if maxPatch < 1 {
		maxPatch = 1
	}
	var changedIdx [4]int
	nChanged := 0
	size := 2 // '[' + ']'
	for i := range cur {
		if cur[i].name == "" || cur[i].name != prev[i].name {
			return nil, false
		}
		if cur[i].hash == prev[i].hash {
			continue
		}
		if nChanged >= maxPatch {
			return nil, false
		}
		changedIdx[nChanged] = i
		nChanged++
		size += len(cur[i].raw) + 1
	}
	if nChanged == 0 {
		return nil, false
	}
	buf := make([]byte, 0, size)
	buf = append(buf, '[')
	for k := 0; k < nChanged; k++ {
		if k > 0 {
			buf = append(buf, ',')
		}
		buf = append(buf, cur[changedIdx[k]].raw...)
	}
	buf = append(buf, ']')
	return buf, true
}

type superTopicEntry struct {
	rootID   string
	latestID string
	hash     string
	raw      []byte
}

type superTopicKey struct {
	rootID   string
	latestID string
	hash     string
}

func snapshotTopicKeys(entries []superTopicEntry) []superTopicKey {
	if len(entries) == 0 {
		return nil
	}
	out := make([]superTopicKey, len(entries))
	for i, e := range entries {
		out[i] = superTopicKey{rootID: e.rootID, latestID: e.latestID, hash: e.hash}
	}
	return out
}

// buildTopicsPatchJSON returns a compact JSON array containing only the
// changed topic rows when the topic list structure (count, order, root_id, and
// latest_id per row) is unchanged — e.g. pure live status churn such as
// active_workers, router_busy, stuck, or progress updates — and at most a
// small subset of rows changed. Returns (nil, false) when a full topics array
// should be emitted instead (new chat entries, reorder, add/drop, or bulk edit).
func buildTopicsPatchJSON(cur []superTopicEntry, prev []superTopicKey) ([]byte, bool) {
	if len(cur) < 2 || len(cur) != len(prev) {
		return nil, false
	}
	maxPatch := min(4, len(cur)/2)
	if maxPatch < 1 {
		maxPatch = 1
	}
	var changedIdx [4]int
	nChanged := 0
	size := 2 // '[' + ']'
	for i := range cur {
		if cur[i].rootID == "" || cur[i].rootID != prev[i].rootID || cur[i].latestID != prev[i].latestID {
			return nil, false
		}
		if cur[i].hash == prev[i].hash {
			continue
		}
		if nChanged >= maxPatch {
			return nil, false
		}
		changedIdx[nChanged] = i
		nChanged++
		size += len(cur[i].raw) + 1
	}
	if nChanged == 0 {
		return nil, false
	}
	buf := make([]byte, 0, size)
	buf = append(buf, '[')
	for k := 0; k < nChanged; k++ {
		if k > 0 {
			buf = append(buf, ',')
		}
		buf = append(buf, cur[changedIdx[k]].raw...)
	}
	buf = append(buf, ']')
	return buf, true
}

type superMarshaledPayload struct {
	fullJSON      []byte
	fullETag      string
	baseJSON      []byte
	slimJSON      []byte
	pinnedRaw     []byte
	workersRaw    []byte
	workerEntries []superWorkerEntry
	entriesRaw    []byte
	topicsRaw     []byte
	topicEntries  []superTopicEntry
	threadsRaw    []byte
	endedRaw      []byte
	hashes        superSectionHashes
}

func superSectionHash(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:12])
}

// compactSuperTopics prunes historical off-snapshot (>12h ended) workers and
// worker_links from visible topics in /api/super without mutating cached topic
// groups. Active workers and any workers present in the current snapshot
// (v.Workers or v.EndedWorkerIndex) stay intact; full history loads on demand
// via /api/super/topics/view when opening the topic drawer.
func compactSuperTopics(
	topics []SuperTopicView,
	workers []*Worker,
	endedIdx []EndedWorkerIndexEntry,
) []SuperTopicView {
	if len(topics) == 0 {
		return topics
	}
	snapWorkers := make(map[string]struct{}, len(workers)+len(endedIdx))
	for _, w := range workers {
		if w != nil && w.Name != "" {
			snapWorkers[w.Name] = struct{}{}
		}
	}
	for i := range endedIdx {
		if endedIdx[i].Name != "" {
			snapWorkers[endedIdx[i].Name] = struct{}{}
		}
	}

	out := make([]SuperTopicView, len(topics))
	for i, tp := range topics {
		if len(tp.Workers) == 0 && len(tp.WorkerLinks) == 0 {
			out[i] = tp
			continue
		}
		var activeSet map[string]struct{}
		if len(tp.ActiveWorkers) > 0 {
			activeSet = make(map[string]struct{}, len(tp.ActiveWorkers))
			for _, name := range tp.ActiveWorkers {
				activeSet[name] = struct{}{}
			}
		}
		keep := func(name string) bool {
			if _, ok := snapWorkers[name]; ok {
				return true
			}
			if activeSet != nil {
				_, ok := activeSet[name]
				return ok
			}
			return false
		}
		pruned := false
		for _, name := range tp.Workers {
			if !keep(name) {
				pruned = true
				break
			}
		}
		if !pruned {
			for name := range tp.WorkerLinks {
				if !keep(name) {
					pruned = true
					break
				}
			}
		}
		if !pruned {
			out[i] = tp
			continue
		}
		var keptWorkers []string
		for _, name := range tp.Workers {
			if keep(name) {
				keptWorkers = append(keptWorkers, name)
			}
		}
		var keptLinks map[string]topicWorkerLink
		for name, link := range tp.WorkerLinks {
			if keep(name) {
				if keptLinks == nil {
					keptLinks = make(map[string]topicWorkerLink)
				}
				keptLinks[name] = link
			}
		}
		tp.Workers = keptWorkers
		tp.WorkerLinks = keptLinks
		tp.WorkerLinksTrimmed = true
		out[i] = tp
	}
	return out
}

// compactColdSuperThreads trims off-window redundant payload from non-visible
// historical threads in /api/super without mutating cached topic groups.
// Threads overlapping the visible chat window stay 100% intact; cold threads
// keep core search/drawer identity and links to workers present in the current
// snapshot, while full history/worker_links load on demand via /api/super/topics/view.
func compactColdSuperThreads(
	threads []SuperTopicView,
	entries []*Entry,
	workers []*Worker,
	endedIdx []EndedWorkerIndexEntry,
) []SuperTopicView {
	if len(threads) == 0 {
		return threads
	}
	entryIDs := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		if e != nil && e.ID != "" {
			entryIDs[e.ID] = struct{}{}
		}
	}
	snapWorkers := make(map[string]struct{}, len(workers)+len(endedIdx))
	for _, w := range workers {
		if w != nil && w.Name != "" {
			snapWorkers[w.Name] = struct{}{}
		}
	}
	for i := range endedIdx {
		if endedIdx[i].Name != "" {
			snapWorkers[endedIdx[i].Name] = struct{}{}
		}
	}

	out := make([]SuperTopicView, len(threads))
	for i, th := range threads {
		overlaps := false
		if _, ok := entryIDs[th.RootID]; ok {
			overlaps = true
		} else if _, ok := entryIDs[th.LatestID]; ok {
			overlaps = true
		} else {
			for _, id := range th.EntryIDs {
				if _, ok := entryIDs[id]; ok {
					overlaps = true
					break
				}
			}
		}
		if overlaps {
			out[i] = th
			continue
		}
		th.EntryIDs = nil
		th.ParentIDs = nil
		th.WorkerReports = nil
		th.MissingRoot = nil
		if th.FocusID == th.LatestID {
			th.FocusID = ""
		}
		if len(th.Workers) > 0 || len(th.WorkerLinks) > 0 {
			var keptWorkers []string
			for _, name := range th.Workers {
				if _, ok := snapWorkers[name]; ok {
					keptWorkers = append(keptWorkers, name)
				}
			}
			var keptLinks map[string]topicWorkerLink
			for name, link := range th.WorkerLinks {
				if _, ok := snapWorkers[name]; ok {
					if keptLinks == nil {
						keptLinks = make(map[string]topicWorkerLink)
					}
					keptLinks[name] = link
				}
			}
			if len(keptWorkers) < len(th.Workers) || len(keptLinks) < len(th.WorkerLinks) {
				th.WorkerLinksTrimmed = true
			}
			th.Workers = keptWorkers
			th.WorkerLinks = keptLinks
		}
		out[i] = th
	}
	return out
}

// marshalSuperViewWithSlim serializes sv in a single json.Marshal pass for all
// non-heavy fields and splices or omits Pinned, Workers, Entries, Topics,
// Threads, and EndedWorkerIndex in O(1). fullJSON is byte-for-byte identical
// to json.Marshal(sv) so ETag matches GET /api/super.
func marshalSuperViewWithSlim(
	sv superView,
	prevIdx []EndedWorkerIndexEntry,
	prevIdxJSON []byte,
	prevIdxHash string,
) (res superMarshaledPayload, idx []EndedWorkerIndexEntry, idxJSON []byte, idxHash string, err error) {
	pinned := sv.Pinned
	workers := sv.Workers
	entries := sv.Entries
	topics := sv.Topics
	threads := sv.Threads
	idx = sv.EndedWorkerIndex

	sv.Pinned = nil
	sv.PinnedUnchanged = false
	sv.Workers = nil
	sv.WorkersUnchanged = false
	sv.WorkersPatch = nil
	sv.Entries = nil
	sv.EntriesUnchanged = false
	sv.Topics = nil
	sv.TopicsUnchanged = false
	sv.TopicsPatch = nil
	sv.Threads = nil
	sv.ThreadsUnchanged = false
	sv.EndedWorkerIndex = nil
	sv.EndedWorkerIndexUnchanged = false

	rawBaseJSON, err := json.Marshal(sv)
	if err != nil {
		return superMarshaledPayload{}, nil, nil, "", err
	}
	const tailNullSuffix = `,"pinned":null,"workers":null,"entries":null}`
	if !bytes.HasSuffix(rawBaseJSON, []byte(tailNullSuffix)) {
		sv.Pinned = pinned
		sv.Workers = workers
		sv.Entries = entries
		sv.Topics = topics
		sv.Threads = threads
		sv.EndedWorkerIndex = idx
		full, mErr := json.Marshal(sv)
		if mErr != nil {
			return superMarshaledPayload{}, nil, nil, "", mErr
		}
		res = superMarshaledPayload{fullJSON: full, baseJSON: full, slimJSON: full}
		return res, nil, nil, "", nil
	}
	basePrefix := rawBaseJSON[:len(rawBaseJSON)-len(tailNullSuffix)]
	baseJSON := make([]byte, len(basePrefix)+1)
	copy(baseJSON, basePrefix)
	baseJSON[len(basePrefix)] = '}'

	var pinnedJSON []byte
	var pinnedHash string
	if len(pinned) > 0 {
		pinnedJSON, err = json.Marshal(pinned)
		if err != nil {
			return superMarshaledPayload{}, nil, nil, "", err
		}
		pinnedHash = superSectionHash(pinnedJSON)
	} else if pinned != nil {
		pinnedJSON = []byte("[]")
	} else {
		pinnedJSON = []byte("null")
	}

	var workersJSON []byte
	var workerEntries []superWorkerEntry
	var workersHash string
	if len(workers) > 0 {
		workerEntries = make([]superWorkerEntry, len(workers))
		totalLen := 2 // '[' + ']'
		for i := range workers {
			raw, mErr := json.Marshal(workers[i])
			if mErr != nil {
				return superMarshaledPayload{}, nil, nil, "", mErr
			}
			wName := ""
			if workers[i] != nil {
				wName = workers[i].Name
			}
			workerEntries[i] = superWorkerEntry{
				name: wName,
				hash: superSectionHash(raw),
				raw:  raw,
			}
			totalLen += len(raw) + 1
		}
		workersJSON = make([]byte, 0, totalLen)
		workersJSON = append(workersJSON, '[')
		for i := range workerEntries {
			if i > 0 {
				workersJSON = append(workersJSON, ',')
			}
			workersJSON = append(workersJSON, workerEntries[i].raw...)
		}
		workersJSON = append(workersJSON, ']')
		workersHash = superSectionHash(workersJSON)
	} else if workers != nil {
		workersJSON = []byte("[]")
	} else {
		workersJSON = []byte("null")
	}

	var entriesJSON []byte
	var entriesHash string
	if len(entries) > 0 {
		entriesJSON, err = json.Marshal(entries)
		if err != nil {
			return superMarshaledPayload{}, nil, nil, "", err
		}
		entriesHash = superSectionHash(entriesJSON)
	} else if entries != nil {
		entriesJSON = []byte("[]")
	} else {
		entriesJSON = []byte("null")
	}

	var topicsJSON []byte
	var topicEntries []superTopicEntry
	var topicsHash string
	if len(topics) > 0 {
		topicEntries = make([]superTopicEntry, len(topics))
		totalLen := 2 // '[' + ']'
		for i := range topics {
			raw, mErr := json.Marshal(&topics[i])
			if mErr != nil {
				return superMarshaledPayload{}, nil, nil, "", mErr
			}
			topicEntries[i] = superTopicEntry{
				rootID:   topics[i].RootID,
				latestID: topics[i].LatestID,
				hash:     superSectionHash(raw),
				raw:      raw,
			}
			totalLen += len(raw) + 1
		}
		topicsJSON = make([]byte, 0, totalLen)
		topicsJSON = append(topicsJSON, '[')
		for i := range topicEntries {
			if i > 0 {
				topicsJSON = append(topicsJSON, ',')
			}
			topicsJSON = append(topicsJSON, topicEntries[i].raw...)
		}
		topicsJSON = append(topicsJSON, ']')
		topicsHash = superSectionHash(topicsJSON)
	}

	var threadsJSON []byte
	var threadsHash string
	if len(threads) > 0 {
		threadsJSON, err = json.Marshal(threads)
		if err != nil {
			return superMarshaledPayload{}, nil, nil, "", err
		}
		threadsHash = superSectionHash(threadsJSON)
	}

	if len(idx) > 0 {
		if endedWorkerIndexEqual(idx, prevIdx) && len(prevIdxJSON) > 0 && prevIdxHash != "" {
			idxJSON = prevIdxJSON
			idxHash = prevIdxHash
		} else {
			idxJSON, err = json.Marshal(idx)
			if err != nil {
				return superMarshaledPayload{}, nil, nil, "", err
			}
			idxHash = superSectionHash(idxJSON)
		}
	} else {
		idx = nil
	}

	const (
		pinnedPrefix     = `,"pinned":`
		pinnedUnchanged  = `,"pinned_unchanged":true`
		workersPrefix    = `,"workers":`
		workersUnchanged = `,"workers_unchanged":true`
		entriesPrefix    = `,"entries":`
		entriesUnchanged = `,"entries_unchanged":true`
		topicsPrefix     = `,"topics":`
		topicsUnchanged  = `,"topics_unchanged":true`
		threadsPrefix    = `,"threads":`
		threadsUnchanged = `,"threads_unchanged":true`
		idxFieldPrefix   = `,"ended_worker_index":`
		idxUnchanged     = `,"ended_worker_index_unchanged":true`
	)

	fullSize := len(basePrefix) + len(pinnedPrefix) + len(pinnedJSON) + len(workersPrefix) + len(workersJSON) + len(entriesPrefix) + len(entriesJSON) + 1
	slimSize := len(basePrefix) + 1
	if pinnedHash != "" {
		slimSize += len(pinnedUnchanged)
	} else {
		slimSize += len(pinnedPrefix) + len(pinnedJSON)
	}
	if workersHash != "" {
		slimSize += len(workersUnchanged)
	} else {
		slimSize += len(workersPrefix) + len(workersJSON)
	}
	if entriesHash != "" {
		slimSize += len(entriesUnchanged)
	} else {
		slimSize += len(entriesPrefix) + len(entriesJSON)
	}
	if topicsHash != "" {
		fullSize += len(topicsPrefix) + len(topicsJSON)
		slimSize += len(topicsUnchanged)
	}
	if threadsHash != "" {
		fullSize += len(threadsPrefix) + len(threadsJSON)
		slimSize += len(threadsUnchanged)
	}
	if idxHash != "" {
		fullSize += len(idxFieldPrefix) + len(idxJSON)
		slimSize += len(idxUnchanged)
	}

	fullJSON := make([]byte, 0, fullSize)
	fullJSON = append(fullJSON, basePrefix...)
	fullJSON = append(fullJSON, pinnedPrefix...)
	fullJSON = append(fullJSON, pinnedJSON...)
	fullJSON = append(fullJSON, workersPrefix...)
	fullJSON = append(fullJSON, workersJSON...)
	fullJSON = append(fullJSON, entriesPrefix...)
	fullJSON = append(fullJSON, entriesJSON...)
	if topicsHash != "" {
		fullJSON = append(fullJSON, topicsPrefix...)
		fullJSON = append(fullJSON, topicsJSON...)
	}
	if threadsHash != "" {
		fullJSON = append(fullJSON, threadsPrefix...)
		fullJSON = append(fullJSON, threadsJSON...)
	}
	if idxHash != "" {
		fullJSON = append(fullJSON, idxFieldPrefix...)
		fullJSON = append(fullJSON, idxJSON...)
	}
	fullJSON = append(fullJSON, '}')

	if pinnedHash == "" && workersHash == "" && entriesHash == "" && topicsHash == "" && threadsHash == "" && idxHash == "" {
		res = superMarshaledPayload{
			fullJSON:   fullJSON,
			baseJSON:   baseJSON,
			slimJSON:   fullJSON,
			pinnedRaw:  pinnedJSON,
			workersRaw: workersJSON,
			entriesRaw: entriesJSON,
		}
		return res, nil, nil, "", nil
	}

	slimJSON := make([]byte, 0, slimSize)
	slimJSON = append(slimJSON, basePrefix...)
	if pinnedHash != "" {
		slimJSON = append(slimJSON, pinnedUnchanged...)
	} else {
		slimJSON = append(slimJSON, pinnedPrefix...)
		slimJSON = append(slimJSON, pinnedJSON...)
	}
	if workersHash != "" {
		slimJSON = append(slimJSON, workersUnchanged...)
	} else {
		slimJSON = append(slimJSON, workersPrefix...)
		slimJSON = append(slimJSON, workersJSON...)
	}
	if entriesHash != "" {
		slimJSON = append(slimJSON, entriesUnchanged...)
	} else {
		slimJSON = append(slimJSON, entriesPrefix...)
		slimJSON = append(slimJSON, entriesJSON...)
	}
	if topicsHash != "" {
		slimJSON = append(slimJSON, topicsUnchanged...)
	}
	if threadsHash != "" {
		slimJSON = append(slimJSON, threadsUnchanged...)
	}
	if idxHash != "" {
		slimJSON = append(slimJSON, idxUnchanged...)
	}
	slimJSON = append(slimJSON, '}')

	res = superMarshaledPayload{
		fullJSON:      fullJSON,
		baseJSON:      baseJSON,
		slimJSON:      slimJSON,
		pinnedRaw:     pinnedJSON,
		workersRaw:    workersJSON,
		workerEntries: workerEntries,
		entriesRaw:    entriesJSON,
		topicsRaw:     topicsJSON,
		topicEntries:  topicEntries,
		threadsRaw:    threadsJSON,
		endedRaw:      idxJSON,
		hashes: superSectionHashes{
			pinned:      pinnedHash,
			workers:     workersHash,
			entries:     entriesHash,
			topics:      topicsHash,
			threads:     threadsHash,
			endedWorker: idxHash,
		},
	}
	return res, idx, idxJSON, idxHash, nil
}

func selectSSESuperPayload(snap stateSnapshot, hasSentSuper bool, last superSectionHashes, lastTopics []superTopicKey, lastWorkers []superWorkerKey) []byte {
	if !hasSentSuper || len(snap.superBaseJSON) < 2 || snap.superBaseJSON[len(snap.superBaseJSON)-1] != '}' {
		return snap.superJSON
	}
	cur := snap.superHashes
	samePinned := cur.pinned != "" && cur.pinned == last.pinned
	sameWorkers := cur.workers != "" && cur.workers == last.workers
	sameEntries := cur.entries != "" && cur.entries == last.entries
	sameTopics := cur.topics != "" && cur.topics == last.topics
	sameThreads := cur.threads != "" && cur.threads == last.threads
	sameEnded := cur.endedWorker != "" && cur.endedWorker == last.endedWorker

	var workersPatchJSON []byte
	useWorkersPatch := false
	if !sameWorkers && cur.workers != "" {
		workersPatchJSON, useWorkersPatch = buildWorkersPatchJSON(snap.superWorkerEntries, lastWorkers)
	}
	var topicsPatchJSON []byte
	useTopicsPatch := false
	if !sameTopics && cur.topics != "" {
		topicsPatchJSON, useTopicsPatch = buildTopicsPatchJSON(snap.superTopicEntries, lastTopics)
	}
	if !samePinned && !sameWorkers && !useWorkersPatch && !sameEntries && !sameTopics && !useTopicsPatch && !sameThreads && !sameEnded {
		return snap.superJSON
	}
	allNonEmptySame := (cur.pinned == "" || samePinned) &&
		(cur.workers == "" || sameWorkers) &&
		(cur.entries == "" || sameEntries) &&
		(cur.topics == "" || sameTopics) &&
		(cur.threads == "" || sameThreads) &&
		(cur.endedWorker == "" || sameEnded)
	if allNonEmptySame && len(snap.superSlimJSON) > 0 {
		return snap.superSlimJSON
	}

	const (
		pinnedPrefix       = `,"pinned":`
		pinnedUnchanged    = `,"pinned_unchanged":true`
		workersPrefix      = `,"workers":`
		workersUnchanged   = `,"workers_unchanged":true`
		workersPatchPrefix = `,"workers_patch":`
		entriesPrefix      = `,"entries":`
		entriesUnchanged   = `,"entries_unchanged":true`
		topicsPrefix       = `,"topics":`
		topicsUnchanged    = `,"topics_unchanged":true`
		topicsPatchPrefix  = `,"topics_patch":`
		threadsPrefix      = `,"threads":`
		threadsUnchanged   = `,"threads_unchanged":true`
		idxFieldPrefix     = `,"ended_worker_index":`
		idxUnchanged       = `,"ended_worker_index_unchanged":true`
	)
	pinnedRaw := snap.superPinnedRaw
	if len(pinnedRaw) == 0 {
		pinnedRaw = []byte("[]")
	}
	workersRaw := snap.superWorkersRaw
	if len(workersRaw) == 0 {
		workersRaw = []byte("[]")
	}
	entriesRaw := snap.superEntriesRaw
	if len(entriesRaw) == 0 {
		entriesRaw = []byte("[]")
	}
	size := len(snap.superBaseJSON)
	if samePinned {
		size += len(pinnedUnchanged)
	} else {
		size += len(pinnedPrefix) + len(pinnedRaw)
	}
	if sameWorkers {
		size += len(workersUnchanged)
	} else if useWorkersPatch {
		size += len(workersUnchanged) + len(workersPatchPrefix) + len(workersPatchJSON)
	} else {
		size += len(workersPrefix) + len(workersRaw)
	}
	if sameEntries {
		size += len(entriesUnchanged)
	} else {
		size += len(entriesPrefix) + len(entriesRaw)
	}
	if cur.topics != "" {
		if sameTopics {
			size += len(topicsUnchanged)
		} else if useTopicsPatch {
			size += len(topicsUnchanged) + len(topicsPatchPrefix) + len(topicsPatchJSON)
		} else {
			size += len(topicsPrefix) + len(snap.superTopicsRaw)
		}
	}
	if cur.threads != "" {
		if sameThreads {
			size += len(threadsUnchanged)
		} else {
			size += len(threadsPrefix) + len(snap.superThreadsRaw)
		}
	}
	if cur.endedWorker != "" {
		if sameEnded {
			size += len(idxUnchanged)
		} else {
			size += len(idxFieldPrefix) + len(snap.superEndedRaw)
		}
	}
	buf := make([]byte, 0, size)
	buf = append(buf, snap.superBaseJSON[:len(snap.superBaseJSON)-1]...)
	if samePinned {
		buf = append(buf, pinnedUnchanged...)
	} else {
		buf = append(buf, pinnedPrefix...)
		buf = append(buf, pinnedRaw...)
	}
	if sameWorkers {
		buf = append(buf, workersUnchanged...)
	} else if useWorkersPatch {
		buf = append(buf, workersUnchanged...)
		buf = append(buf, workersPatchPrefix...)
		buf = append(buf, workersPatchJSON...)
	} else {
		buf = append(buf, workersPrefix...)
		buf = append(buf, workersRaw...)
	}
	if sameEntries {
		buf = append(buf, entriesUnchanged...)
	} else {
		buf = append(buf, entriesPrefix...)
		buf = append(buf, entriesRaw...)
	}
	if cur.topics != "" {
		if sameTopics {
			buf = append(buf, topicsUnchanged...)
		} else if useTopicsPatch {
			buf = append(buf, topicsUnchanged...)
			buf = append(buf, topicsPatchPrefix...)
			buf = append(buf, topicsPatchJSON...)
		} else {
			buf = append(buf, topicsPrefix...)
			buf = append(buf, snap.superTopicsRaw...)
		}
	}
	if cur.threads != "" {
		if sameThreads {
			buf = append(buf, threadsUnchanged...)
		} else {
			buf = append(buf, threadsPrefix...)
			buf = append(buf, snap.superThreadsRaw...)
		}
	}
	if cur.endedWorker != "" {
		if sameEnded {
			buf = append(buf, idxUnchanged...)
		} else {
			buf = append(buf, idxFieldPrefix...)
			buf = append(buf, snap.superEndedRaw...)
		}
	}
	buf = append(buf, '}')
	return buf
}

type broadcasterRunState struct {
	lastHerdrSnap      herdrSnapshot
	lastHerdrWallAt    time.Time
	hasHerdrSnap       bool
	lastLive           map[string]liveAgent
	lastLiveByPane     map[string]liveAgent
	lastSuperBuilt     bool
	lastSuperGen       uint64
	lastSuperLive      superLiveDigest
	lastUrgentDigest   superUrgentDigest
	lastSuperBcastRev  superBroadcasterRev
	lastWorkerView     map[string]workerPaneDisplay
	lastTasksSig       string
	lastSuperHasTTL    bool
	lastSuperBuildAt   time.Time
	lastSuperWallAt    time.Time
	pendingSuper       bool
	lastEndedIdx       []EndedWorkerIndexEntry
	lastEndedIdxJSON   []byte
	lastEndedIdxHash   string
	lastStateBuilt     bool
	lastStateReadID    string
	lastStateWorkers   map[string]workerPaneDisplay
	lastStateHerdrRev  uint64
	lastStateServerRev uint64
}

func jsonContentETag(b []byte) string {
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:12]) + `"`
}

type herdrSnapshot struct {
	at       time.Time
	ws       []Workspace
	wsErr    error
	panes    []Pane
	panesErr error
	agents   []Agent
	answered map[string]bool
	agentsOK bool
}

// fetchHerdrSnapshot queries workspaces, panes, and agents concurrently so
// cross-machine RPC round-trips overlap in a single RTT instead of stacking 3x.
func (s *Server) fetchHerdrSnapshot(ctx context.Context) herdrSnapshot {
	if s == nil || s.herdr == nil {
		err := errors.New("herdr unavailable")
		return herdrSnapshot{wsErr: err, panesErr: err}
	}
	snap := herdrSnapshot{at: time.Now()}
	if s.sup != nil {
		snap.at = s.sup.now()
	}
	fastCtx := withRemoteFastListPolicy(ctx)
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		snap.ws, snap.wsErr = s.herdr.Workspaces(fastCtx)
	}()
	go func() {
		defer wg.Done()
		snap.panes, snap.panesErr = s.herdr.Panes(fastCtx)
	}()
	go func() {
		defer wg.Done()
		agents, answered, err := s.herdr.AgentsWithStatus(fastCtx)
		if err == nil {
			snap.agents = agents
			snap.answered = answered
			snap.agentsOK = true
		}
	}()
	wg.Wait()
	return snap
}

type superSnapshotMeta struct {
	at         time.Time
	key        stateCacheKey
	rev        superStateRev
	bcastRev   superBroadcasterRev
	hasTTL     bool
	cacheValid bool
	refreshAge bool
}

type stateSnapshot struct {
	seq                uint64
	hasSuper           bool
	superJSON          []byte
	superBaseJSON      []byte
	superSlimJSON      []byte
	superPinnedRaw     []byte
	superWorkersRaw    []byte
	superWorkerEntries []superWorkerEntry
	superEntriesRaw    []byte
	superTopicsRaw     []byte
	superTopicEntries  []superTopicEntry
	superThreadsRaw    []byte
	superEndedRaw      []byte
	superETag          string
	superHashes        superSectionHashes
	superAt            time.Time
	superKey           stateCacheKey
	superRev           superStateRev
	superBcastRev      superBroadcasterRev
	superHasTTL        bool
	superCacheValid    bool
	hasState           bool
	stateJSON          []byte
	stateETag          string
	stateAt            time.Time
	stateKey           stateCacheKey
	stateCacheValid    bool
	hasQuota           bool
	quotaJSON          []byte
}

// stateBroadcaster fans out one shared periodic/event-driven snapshot across
// all active /api/events and /api/super/events SSE clients. It starts lazily
// on the first subscriber and stops automatically when the last client leaves.
type stateBroadcaster struct {
	mu               sync.Mutex
	gen              uint64
	snap             stateSnapshot
	subs             map[chan struct{}]struct{}
	stateSubs        int
	stateWakeCh      chan struct{}
	running          bool
	stopCancel       context.CancelFunc
	pollInterval     time.Duration
	coalesceInterval time.Duration // 0 => auto (1.5s for normal pollInterval >= 500ms); <0 disables

	herdrFetches   atomic.Uint64
	superBuilds    atomic.Uint64
	superSkips     atomic.Uint64
	superCoalesced atomic.Uint64
	stateBuilds    atomic.Uint64
	quotaBuilds    atomic.Uint64

	superGzMu   sync.Mutex
	superGzETag string
	superGzBody []byte
}

func (b *stateBroadcaster) cachedSuperGzip(etag string, raw []byte) []byte {
	if b == nil || etag == "" || len(raw) == 0 {
		return nil
	}
	b.superGzMu.Lock()
	if b.superGzETag == etag && len(b.superGzBody) > 0 {
		out := b.superGzBody
		b.superGzMu.Unlock()
		return out
	}
	b.superGzMu.Unlock()

	var buf bytes.Buffer
	buf.Grow(max(1024, len(raw)/4))
	zw := apiGzipWriterPool.Get().(*gzip.Writer)
	zw.Reset(&buf)
	_, err1 := zw.Write(raw)
	_, err2 := zw.Write([]byte{'\n'})
	err3 := zw.Close()
	zw.Reset(io.Discard)
	apiGzipWriterPool.Put(zw)
	if err1 != nil || err2 != nil || err3 != nil || buf.Len() == 0 {
		return nil
	}
	gz := buf.Bytes()

	b.superGzMu.Lock()
	b.superGzETag = etag
	b.superGzBody = gz
	b.superGzMu.Unlock()
	return gz
}

func (s *Server) broadcaster() *stateBroadcaster {
	s.bcastMu.Lock()
	defer s.bcastMu.Unlock()
	if s.bcast == nil {
		s.bcast = &stateBroadcaster{
			subs:         map[chan struct{}]struct{}{},
			pollInterval: 1 * time.Second,
		}
	}
	return s.bcast
}

func (b *stateBroadcaster) effectiveCoalesceInterval(pollInterval time.Duration) time.Duration {
	if b.coalesceInterval > 0 {
		return b.coalesceInterval
	}
	if b.coalesceInterval < 0 {
		return 0
	}
	if pollInterval < 500*time.Millisecond {
		return 0
	}
	return defaultSuperCoalesceInterval
}

func (b *stateBroadcaster) hasStateSubscribers() bool {
	b.mu.Lock()
	n := b.stateSubs
	b.mu.Unlock()
	return n > 0
}

func (b *stateBroadcaster) subscribe(s *Server) (<-chan struct{}, func()) {
	return b.subscribeMode(s, true)
}

func (b *stateBroadcaster) subscribeMode(s *Server, wantState bool) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	b.mu.Lock()
	if b.subs == nil {
		b.subs = map[chan struct{}]struct{}{}
	}
	b.subs[ch] = struct{}{}
	if wantState {
		b.stateSubs++
	}
	if !b.running {
		ctx, cancel := context.WithCancel(context.Background())
		b.gen++
		runGen := b.gen
		b.stopCancel = cancel
		stateWakeCh := make(chan struct{}, 1)
		b.stateWakeCh = stateWakeCh
		b.running = true
		b.snap = stateSnapshot{}
		interval := b.pollInterval
		if interval <= 0 {
			interval = 1 * time.Second
		}
		coalesceWin := b.effectiveCoalesceInterval(interval)
		go b.run(ctx, s, runGen, interval, coalesceWin, stateWakeCh)
	} else {
		if wantState && !b.snap.hasState && b.stateWakeCh != nil {
			select {
			case b.stateWakeCh <- struct{}{}:
			default:
			}
		}
		if b.snap.seq > 0 {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
	b.mu.Unlock()

	unsub := func() {
		b.mu.Lock()
		if _, exists := b.subs[ch]; exists {
			delete(b.subs, ch)
			if wantState && b.stateSubs > 0 {
				b.stateSubs--
			}
		}
		if len(b.subs) == 0 && b.running {
			cancel := b.stopCancel
			b.stopCancel = nil
			b.stateWakeCh = nil
			b.running = false
			b.gen++
			b.snap = stateSnapshot{}
			b.mu.Unlock()
			if cancel != nil {
				cancel()
			}
			return
		}
		b.mu.Unlock()
	}
	return ch, unsub
}

func (b *stateBroadcaster) snapshot() stateSnapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.snap
}

func (b *stateBroadcaster) run(ctx context.Context, s *Server, runGen uint64, interval, coalesceWin time.Duration, stateWakeCh <-chan struct{}) {
	var supCh <-chan struct{}
	if s.sup != nil {
		c, done := s.sup.subscribe()
		defer done()
		supCh = c
	}
	var quotaCh <-chan struct{}
	if qm := s.quotaMgr(); qm != nil {
		c, done := qm.subscribe()
		defer done()
		quotaCh = c
	}
	tick := time.NewTicker(interval)
	defer tick.Stop()

	var rs broadcasterRunState
	var coalesceTimer *time.Timer
	var coalesceC <-chan time.Time
	stopCoalesce := func() {
		if coalesceTimer != nil {
			if !coalesceTimer.Stop() {
				select {
				case <-coalesceTimer.C:
				default:
				}
			}
			coalesceTimer = nil
			coalesceC = nil
		}
		rs.pendingSuper = false
	}
	armCoalesce := func(wait time.Duration) {
		rs.pendingSuper = true
		if coalesceTimer != nil {
			return
		}
		if wait <= 0 {
			wait = time.Millisecond
		}
		coalesceTimer = time.NewTimer(wait)
		coalesceC = coalesceTimer.C
	}
	defer stopCoalesce()

	b.refresh(ctx, s, runGen, refreshFull, &rs, coalesceWin, armCoalesce, stopCoalesce)
	for {
		select {
		case <-ctx.Done():
			return
		case <-supCh:
			if coalesceWin > 0 && rs.lastSuperBuilt && !rs.lastSuperHasTTL && s.sup != nil {
				now := s.sup.now()
				urgent := s.computeSuperUrgentDigest(now)
				elapsed := time.Since(rs.lastSuperWallAt)
				if urgent == rs.lastUrgentDigest && elapsed < coalesceWin {
					b.superCoalesced.Add(1)
					armCoalesce(coalesceWin - elapsed)
					continue
				}
			}
			stopCoalesce()
			b.refresh(ctx, s, runGen, refreshSuper, &rs, coalesceWin, armCoalesce, stopCoalesce)
		case <-coalesceC:
			coalesceTimer = nil
			coalesceC = nil
			rs.pendingSuper = false
			b.refresh(ctx, s, runGen, refreshSuper, &rs, coalesceWin, armCoalesce, stopCoalesce)
		case <-stateWakeCh:
			b.refresh(ctx, s, runGen, refreshState, &rs, coalesceWin, armCoalesce, stopCoalesce)
		case <-quotaCh:
			b.refresh(ctx, s, runGen, refreshQuota, &rs, coalesceWin, armCoalesce, stopCoalesce)
		case <-tick.C:
			b.refresh(ctx, s, runGen, refreshTick, &rs, coalesceWin, armCoalesce, stopCoalesce)
		}
	}
}

func (b *stateBroadcaster) refresh(
	ctx context.Context,
	s *Server,
	runGen uint64,
	kind broadcastRefreshKind,
	rs *broadcasterRunState,
	coalesceWin time.Duration,
	armCoalesce func(time.Duration),
	stopCoalesce func(),
) {
	if kind == refreshQuota {
		var hasQuota bool
		var quotaJSON []byte
		if qm := s.quotaMgr(); qm != nil {
			if snap, ok := qm.CachedSnapshot(); ok {
				s.attachRecentWorkerUsage(&snap, qm.nowTime())
				quotaJSON, _ = json.Marshal(snap)
				hasQuota = true
				b.quotaBuilds.Add(1)
			}
		}
		b.commitSnapshotWithMeta(runGen, false, superMarshaledPayload{}, superSnapshotMeta{}, hasQuota, quotaJSON, false, nil, time.Time{}, stateCacheKey{}, false, false, false)
		return
	}

	qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var (
		hsnap       herdrSnapshot
		haveHerdr   bool
		prune       bool
		stateWallAt time.Time
	)
	stateKeyBefore := s.stateCacheKey()
	switch kind {
	case refreshFull, refreshTick:
		if s.herdr != nil {
			hsnap = s.fetchHerdrSnapshot(qctx)
			b.herdrFetches.Add(1)
			rs.lastHerdrSnap = hsnap
			rs.lastHerdrWallAt = time.Now()
			rs.hasHerdrSnap = true
			haveHerdr = true
			prune = true
			stateWallAt = rs.lastHerdrWallAt
		}
		if s.sup != nil {
			if haveHerdr && hsnap.agentsOK {
				rs.lastLive, rs.lastLiveByPane, _ = s.sup.liveAgentsFromList(qctx, hsnap.agents)
			} else {
				rs.lastLive = nil
				rs.lastLiveByPane = nil
			}
		}
	case refreshSuper, refreshState:
		if s.herdr != nil && rs.hasHerdrSnap {
			hsnap = rs.lastHerdrSnap
			haveHerdr = true
			prune = false
			stateWallAt = rs.lastHerdrWallAt
		}
	}

	var (
		hasSuper     bool
		superPayload superMarshaledPayload
		superMeta    superSnapshotMeta
		hasQuota     bool
		quotaJSON    []byte
		hasState     bool
		stateJSON    []byte
		stateKey     stateCacheKey
		stateCacheOK bool
	)
	now := time.Now()
	var workers workerStateSnap
	if s.sup != nil {
		now = s.sup.now()
		workerLive := hsnap.workerLiveSnapshot()
		if kind == refreshState {
			workers = s.workerStateSnapshot(workerLive, now)
		} else {
			lr, routerAlive := rs.lastLive[routerName]
			curTasksSig := memoryTasksDirSig(s.sup.memDir())
			extBefore := s.collectSuperExternalSummaries()

			var (
				curBcastRev       superBroadcasterRev
				curDigest         superLiveDigest
				rebuildSuper      = kind != refreshTick
				coalescedThisTick bool
			)
			if kind == refreshTick {
				s.sup.mu.Lock()
				workers = s.workerStateSnapshotLocked(workerLive, now)
				curBcastRev = s.computeSuperBroadcasterRevLocked(extBefore, curTasksSig, routerAlive, lr.Status, now)
				s.sup.mu.Unlock()
				curUrgent := curBcastRev.urgent
				curDigest = computeSuperLiveDigestWithHealth(rs.lastLive, curBcastRev.routerHealth)

				urgentChanged := !rs.lastSuperBuilt || rs.lastSuperHasTTL ||
					curUrgent != rs.lastUrgentDigest ||
					curBcastRev != rs.lastSuperBcastRev ||
					curDigest != rs.lastSuperLive ||
					curTasksSig != rs.lastTasksSig ||
					now.Sub(rs.lastSuperBuildAt) >= superResyncInterval ||
					now.Before(rs.lastSuperBuildAt)
				workerOrBgChanged := workers.generation != rs.lastSuperGen || !maps.Equal(workers.byPane, rs.lastWorkerView)

				rebuildSuper = urgentChanged
				if !rebuildSuper && (workerOrBgChanged || rs.pendingSuper) {
					if coalesceWin > 0 {
						if elapsed := time.Since(rs.lastSuperWallAt); elapsed < coalesceWin {
							b.superCoalesced.Add(1)
							armCoalesce(coalesceWin - elapsed)
							coalescedThisTick = true
						} else {
							rebuildSuper = true
						}
					} else {
						rebuildSuper = true
					}
				}
			}

			superHerdrOK := s.herdr == nil || (haveHerdr && hsnap.agentsOK)
			superWallAt := stateWallAt
			if s.herdr == nil {
				superWallAt = time.Now()
			}

			if rebuildSuper {
				stopCoalesce()
				liveDigest := computeAllLiveDigest(rs.lastLive, rs.lastLiveByPane)
				superKeyBefore := s.stateCacheKey()
				var revBefore superStateRev
				var bcastRevBefore superBroadcasterRev
				sv := s.superStateFromLive(qctx, rs.lastLive, workerLive, superStateOpts{
					hasTasksSig: true,
					tasksSig:    curTasksSig,
					hasExt:      true,
					ext:         extBefore,
					now:         now,
					liveDigest:  liveDigest,
					outStateRev: &revBefore,
					outBcastRev: &bcastRevBefore,
				}, &workers)
				superKeyBefore.superGen = workers.generation
				curDigest = computeSuperLiveDigestWithHealth(rs.lastLive, bcastRevBefore.routerHealth)
				var err error
				var nextIdx []EndedWorkerIndexEntry
				var nextIdxJSON []byte
				var endedIdxHash string
				superPayload, nextIdx, nextIdxJSON, endedIdxHash, err = marshalSuperViewWithSlim(
					sv, rs.lastEndedIdx, rs.lastEndedIdxJSON, rs.lastEndedIdxHash,
				)
				hasTTL := superViewHasVolatileTTL(&sv)
				if err == nil {
					hasSuper = true
					superPayload.fullETag = jsonContentETag(superPayload.fullJSON)
					rs.lastEndedIdx = nextIdx
					rs.lastEndedIdxJSON = nextIdxJSON
					rs.lastEndedIdxHash = endedIdxHash
					revAfter, bcastRevAfter := s.computeSuperRevs(false, curTasksSig, liveDigest, routerAlive, lr.Status, now)
					superMeta.hasTTL = hasTTL
					if revAfter == revBefore {
						s.storeSuperETagCache(false, revAfter, superPayload.fullETag, hasTTL, now)
					}
					if !hasTTL && superHerdrOK && bcastRevAfter == bcastRevBefore && !superWallAt.IsZero() {
						superMeta.at = superWallAt
						superMeta.key = superKeyBefore
						superMeta.rev = revAfter
						superMeta.bcastRev = bcastRevAfter
						superMeta.cacheValid = true
					}
				}
				rs.lastSuperBuilt = true
				rs.lastSuperGen = workers.generation
				rs.lastSuperLive = curDigest
				rs.lastUrgentDigest = bcastRevBefore.urgent
				rs.lastSuperBcastRev = bcastRevBefore
				rs.lastWorkerView = workers.byPane
				rs.lastTasksSig = sv.TasksSig
				rs.lastSuperHasTTL = hasTTL
				rs.lastSuperBuildAt = now
				rs.lastSuperWallAt = time.Now()
				b.superBuilds.Add(1)
			} else {
				if !coalescedThisTick {
					b.superSkips.Add(1)
				}
				if rs.lastSuperBuilt && !rs.lastSuperHasTTL && superHerdrOK && !superWallAt.IsZero() {
					superMeta = superSnapshotMeta{
						at:         superWallAt,
						bcastRev:   curBcastRev,
						refreshAge: true,
					}
				}
			}
		}
	}
	if kind == refreshFull {
		if qm := s.quotaMgr(); qm != nil {
			if snap, ok := qm.CachedSnapshot(); ok {
				s.attachRecentWorkerUsage(&snap, qm.nowTime())
				quotaJSON, _ = json.Marshal(snap)
				hasQuota = true
				b.quotaBuilds.Add(1)
			}
		}
	}
	var stateKeyRefresh, stateInvalidate bool
	if s.herdr != nil && haveHerdr {
		buildState := true
		if kind == refreshSuper || kind == refreshState {
			stateInputsUnchanged := rs.lastStateBuilt &&
				workers.lastReadEntryID == rs.lastStateReadID &&
				maps.Equal(workers.byPane, rs.lastStateWorkers) &&
				stateKeyBefore.herdrRev == rs.lastStateHerdrRev &&
				stateKeyBefore.serverRev == rs.lastStateServerRev
			if stateInputsUnchanged {
				buildState = false
				stateKeyRefresh = true
				stateKey = stateCacheKey{
					herdrRev:  stateKeyBefore.herdrRev,
					serverRev: stateKeyBefore.serverRev,
					superGen:  workers.generation,
				}
			} else if !b.hasStateSubscribers() {
				buildState = false
				rs.lastStateBuilt = false
				stateInvalidate = true
			}
		}
		if buildState {
			st := s.stateFromSnapshotWithWorkers(qctx, hsnap, prune, workers, now)
			if bState, err := json.Marshal(st); err == nil {
				stateJSON = bState
				hasState = true
				b.stateBuilds.Add(1)
				stateKeyAfter := s.stateCacheKey()
				if st.OK && stateKeyAfter == stateKeyBefore && !stateWallAt.IsZero() {
					stateKey = stateKeyAfter
					stateCacheOK = true
					rs.lastStateBuilt = true
					rs.lastStateReadID = workers.lastReadEntryID
					rs.lastStateWorkers = workers.byPane
					rs.lastStateHerdrRev = stateKeyAfter.herdrRev
					rs.lastStateServerRev = stateKeyAfter.serverRev
				} else if !st.OK {
					rs.lastStateBuilt = false
				}
			}
		}
	}

	b.commitSnapshotWithMeta(runGen, hasSuper, superPayload, superMeta, hasQuota, quotaJSON, hasState, stateJSON, stateWallAt, stateKey, stateCacheOK, stateKeyRefresh, stateInvalidate)
}

func (b *stateBroadcaster) commitSnapshot(runGen uint64, hasSuper bool, superJSON []byte, hasQuota bool, quotaJSON []byte, hasState bool, stateJSON []byte) {
	b.commitSnapshotWithMeta(runGen, hasSuper, superMarshaledPayload{fullJSON: superJSON, baseJSON: superJSON, slimJSON: superJSON}, superSnapshotMeta{}, hasQuota, quotaJSON, hasState, stateJSON, time.Time{}, stateCacheKey{}, false, false, false)
}

func (b *stateBroadcaster) commitSnapshotWithMeta(
	runGen uint64,
	hasSuper bool,
	superPayload superMarshaledPayload,
	superMeta superSnapshotMeta,
	hasQuota bool,
	quotaJSON []byte,
	hasState bool,
	stateJSON []byte,
	stateAt time.Time,
	stateKey stateCacheKey,
	stateCacheOK bool,
	stateKeyRefresh bool,
	stateInvalidate bool,
) {
	b.mu.Lock()
	if !b.running || b.gen != runGen {
		b.mu.Unlock()
		return
	}
	changed := b.snap.seq == 0
	if hasSuper {
		if !b.snap.hasSuper || !bytes.Equal(b.snap.superJSON, superPayload.fullJSON) {
			b.snap.hasSuper = true
			b.snap.superJSON = superPayload.fullJSON
			b.snap.superBaseJSON = superPayload.baseJSON
			b.snap.superSlimJSON = superPayload.slimJSON
			b.snap.superPinnedRaw = superPayload.pinnedRaw
			b.snap.superWorkersRaw = superPayload.workersRaw
			b.snap.superWorkerEntries = superPayload.workerEntries
			b.snap.superEntriesRaw = superPayload.entriesRaw
			b.snap.superTopicsRaw = superPayload.topicsRaw
			b.snap.superTopicEntries = superPayload.topicEntries
			b.snap.superThreadsRaw = superPayload.threadsRaw
			b.snap.superEndedRaw = superPayload.endedRaw
			etag := superPayload.fullETag
			if etag == "" {
				etag = jsonContentETag(superPayload.fullJSON)
			}
			b.snap.superETag = etag
			b.snap.superHashes = superPayload.hashes
			changed = true
		}
		b.snap.superAt = superMeta.at
		b.snap.superKey = superMeta.key
		b.snap.superRev = superMeta.rev
		b.snap.superBcastRev = superMeta.bcastRev
		b.snap.superHasTTL = superMeta.hasTTL
		b.snap.superCacheValid = superMeta.cacheValid
	} else if superMeta.refreshAge && b.snap.hasSuper && b.snap.superCacheValid && !b.snap.superHasTTL &&
		b.snap.superBcastRev == superMeta.bcastRev {
		b.snap.superAt = superMeta.at
	}
	if hasQuota && (!b.snap.hasQuota || !bytes.Equal(b.snap.quotaJSON, quotaJSON)) {
		b.snap.hasQuota = true
		b.snap.quotaJSON = quotaJSON
		changed = true
	}
	if hasState {
		if !b.snap.hasState || !bytes.Equal(b.snap.stateJSON, stateJSON) {
			b.snap.hasState = true
			b.snap.stateJSON = stateJSON
			b.snap.stateETag = jsonContentETag(stateJSON)
			changed = true
		}
		b.snap.stateAt = stateAt
		b.snap.stateKey = stateKey
		b.snap.stateCacheValid = stateCacheOK
	} else if stateInvalidate {
		b.snap.hasState = false
		b.snap.stateCacheValid = false
	} else if stateKeyRefresh && b.snap.hasState && b.snap.stateCacheValid &&
		b.snap.stateKey.herdrRev == stateKey.herdrRev && b.snap.stateKey.serverRev == stateKey.serverRev {
		b.snap.stateKey = stateKey
	}
	if changed {
		b.snap.seq++
		for ch := range b.subs {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
	b.mu.Unlock()
}
