package collie

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"sort"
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

type broadcastRefreshKind int

const (
	refreshFull broadcastRefreshKind = iota
	refreshTick
	refreshSuper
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

func (s *Server) computeSuperUrgentDigest(now time.Time) superUrgentDigest {
	var d superUrgentDigest
	if s == nil || s.sup == nil {
		return d
	}
	sp := s.sup
	sp.mu.Lock()
	defer sp.mu.Unlock()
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
	topics      string
	threads     string
	endedWorker string
}

type superMarshaledPayload struct {
	fullJSON   []byte
	baseJSON   []byte
	slimJSON   []byte
	topicsRaw  []byte
	threadsRaw []byte
	endedRaw   []byte
	hashes     superSectionHashes
}

func superSectionHash(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:12])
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
// non-heavy fields and splices or omits Topics, Threads, and EndedWorkerIndex
// in O(1). fullJSON is byte-for-byte identical to json.Marshal(sv) so ETag
// matches GET /api/super.
func marshalSuperViewWithSlim(
	sv superView,
	prevIdx []EndedWorkerIndexEntry,
	prevIdxJSON []byte,
	prevIdxHash string,
) (res superMarshaledPayload, idx []EndedWorkerIndexEntry, idxJSON []byte, idxHash string, err error) {
	topics := sv.Topics
	threads := sv.Threads
	idx = sv.EndedWorkerIndex

	sv.Topics = nil
	sv.TopicsUnchanged = false
	sv.Threads = nil
	sv.ThreadsUnchanged = false
	sv.EndedWorkerIndex = nil
	sv.EndedWorkerIndexUnchanged = false

	baseJSON, err := json.Marshal(sv)
	if err != nil {
		return superMarshaledPayload{}, nil, nil, "", err
	}
	if len(baseJSON) < 2 || baseJSON[len(baseJSON)-1] != '}' {
		res = superMarshaledPayload{fullJSON: baseJSON, baseJSON: baseJSON, slimJSON: baseJSON}
		return res, nil, nil, "", nil
	}

	var topicsJSON []byte
	var topicsHash string
	if len(topics) > 0 {
		topicsJSON, err = json.Marshal(topics)
		if err != nil {
			return superMarshaledPayload{}, nil, nil, "", err
		}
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

	if topicsHash == "" && threadsHash == "" && idxHash == "" {
		res = superMarshaledPayload{fullJSON: baseJSON, baseJSON: baseJSON, slimJSON: baseJSON}
		return res, nil, nil, "", nil
	}

	const (
		topicsPrefix     = `,"topics":`
		topicsUnchanged  = `,"topics_unchanged":true`
		threadsPrefix    = `,"threads":`
		threadsUnchanged = `,"threads_unchanged":true`
		idxFieldPrefix   = `,"ended_worker_index":`
		idxUnchanged     = `,"ended_worker_index_unchanged":true`
	)

	fullSize := len(baseJSON)
	slimSize := len(baseJSON)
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
	fullJSON = append(fullJSON, baseJSON[:len(baseJSON)-1]...)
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

	slimJSON := make([]byte, 0, slimSize)
	slimJSON = append(slimJSON, baseJSON[:len(baseJSON)-1]...)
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
		fullJSON:   fullJSON,
		baseJSON:   baseJSON,
		slimJSON:   slimJSON,
		topicsRaw:  topicsJSON,
		threadsRaw: threadsJSON,
		endedRaw:   idxJSON,
		hashes: superSectionHashes{
			topics:      topicsHash,
			threads:     threadsHash,
			endedWorker: idxHash,
		},
	}
	return res, idx, idxJSON, idxHash, nil
}

func selectSSESuperPayload(snap stateSnapshot, hasSentSuper bool, last superSectionHashes) []byte {
	if !hasSentSuper || len(snap.superBaseJSON) < 2 || snap.superBaseJSON[len(snap.superBaseJSON)-1] != '}' {
		return snap.superJSON
	}
	cur := snap.superHashes
	sameTopics := cur.topics != "" && cur.topics == last.topics
	sameThreads := cur.threads != "" && cur.threads == last.threads
	sameEnded := cur.endedWorker != "" && cur.endedWorker == last.endedWorker
	if !sameTopics && !sameThreads && !sameEnded {
		return snap.superJSON
	}
	allNonEmptySame := (cur.topics == "" || sameTopics) &&
		(cur.threads == "" || sameThreads) &&
		(cur.endedWorker == "" || sameEnded)
	if allNonEmptySame && len(snap.superSlimJSON) > 0 {
		return snap.superSlimJSON
	}

	const (
		topicsPrefix     = `,"topics":`
		topicsUnchanged  = `,"topics_unchanged":true`
		threadsPrefix    = `,"threads":`
		threadsUnchanged = `,"threads_unchanged":true`
		idxFieldPrefix   = `,"ended_worker_index":`
		idxUnchanged     = `,"ended_worker_index_unchanged":true`
	)
	size := len(snap.superBaseJSON)
	if cur.topics != "" {
		if sameTopics {
			size += len(topicsUnchanged)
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
	if cur.topics != "" {
		if sameTopics {
			buf = append(buf, topicsUnchanged...)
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
	lastHerdrSnap    herdrSnapshot
	lastHerdrWallAt  time.Time
	hasHerdrSnap     bool
	lastLive         map[string]liveAgent
	lastLiveByPane   map[string]liveAgent
	lastSuperBuilt   bool
	lastSuperGen     uint64
	lastSuperLive    superLiveDigest
	lastUrgentDigest superUrgentDigest
	lastWorkerView   map[string]workerPaneDisplay
	lastTasksSig     string
	lastSuperHasTTL  bool
	lastSuperBuildAt time.Time
	lastSuperWallAt  time.Time
	pendingSuper     bool
	lastEndedIdx     []EndedWorkerIndexEntry
	lastEndedIdxJSON []byte
	lastEndedIdxHash string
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

type stateSnapshot struct {
	seq             uint64
	hasSuper        bool
	superJSON       []byte
	superBaseJSON   []byte
	superSlimJSON   []byte
	superTopicsRaw  []byte
	superThreadsRaw []byte
	superEndedRaw   []byte
	superETag       string
	superHashes     superSectionHashes
	hasState        bool
	stateJSON       []byte
	stateETag       string
	stateAt         time.Time
	stateKey        stateCacheKey
	stateCacheValid bool
	hasQuota        bool
	quotaJSON       []byte
}

// stateBroadcaster fans out one shared periodic/event-driven snapshot across
// all active /api/events and /api/super/events SSE clients. It starts lazily
// on the first subscriber and stops automatically when the last client leaves.
type stateBroadcaster struct {
	mu               sync.Mutex
	gen              uint64
	snap             stateSnapshot
	subs             map[chan struct{}]struct{}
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

func (b *stateBroadcaster) subscribe(s *Server) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	b.mu.Lock()
	if b.subs == nil {
		b.subs = map[chan struct{}]struct{}{}
	}
	b.subs[ch] = struct{}{}
	if !b.running {
		ctx, cancel := context.WithCancel(context.Background())
		b.gen++
		runGen := b.gen
		b.stopCancel = cancel
		b.running = true
		b.snap = stateSnapshot{}
		interval := b.pollInterval
		if interval <= 0 {
			interval = 1 * time.Second
		}
		coalesceWin := b.effectiveCoalesceInterval(interval)
		go b.run(ctx, s, runGen, interval, coalesceWin)
	} else if b.snap.seq > 0 {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	b.mu.Unlock()

	unsub := func() {
		b.mu.Lock()
		delete(b.subs, ch)
		if len(b.subs) == 0 && b.running {
			cancel := b.stopCancel
			b.stopCancel = nil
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

func (b *stateBroadcaster) run(ctx context.Context, s *Server, runGen uint64, interval, coalesceWin time.Duration) {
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
		b.commitSnapshotWithMeta(runGen, false, superMarshaledPayload{}, hasQuota, quotaJSON, false, nil, time.Time{}, stateCacheKey{}, false)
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
	case refreshSuper:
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
		if kind == refreshTick {
			workers = s.workerStateSnapshot(workerLive, now)
		}
		routerHealth := s.sup.routerHealthDigest(rs.lastLive, now)
		curDigest := computeSuperLiveDigestWithHealth(rs.lastLive, routerHealth)
		curTasksSig := memoryTasksDirSig(s.sup.memDir())
		curUrgent := s.computeSuperUrgentDigest(now)

		urgentChanged := !rs.lastSuperBuilt || rs.lastSuperHasTTL ||
			curUrgent != rs.lastUrgentDigest ||
			curDigest != rs.lastSuperLive ||
			curTasksSig != rs.lastTasksSig ||
			now.Sub(rs.lastSuperBuildAt) >= superResyncInterval ||
			now.Before(rs.lastSuperBuildAt)
		workerOrBgChanged := workers.generation != rs.lastSuperGen || !maps.Equal(workers.byPane, rs.lastWorkerView)

		rebuildSuper := kind != refreshTick || urgentChanged
		coalescedThisTick := false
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

		if rebuildSuper {
			stopCoalesce()
			liveDigest := computeAllLiveDigest(rs.lastLive, rs.lastLiveByPane)
			lr, routerAlive := rs.lastLive[routerName]
			revBefore := s.computeSuperStateRev(false, curTasksSig, liveDigest, routerAlive, lr.Status, now)
			sv := s.superStateFromLive(qctx, rs.lastLive, workerLive, superStateOpts{
				hasTasksSig: true,
				tasksSig:    curTasksSig,
			}, &workers)
			var err error
			var nextIdx []EndedWorkerIndexEntry
			var nextIdxJSON []byte
			var endedIdxHash string
			superPayload, nextIdx, nextIdxJSON, endedIdxHash, err = marshalSuperViewWithSlim(
				sv, rs.lastEndedIdx, rs.lastEndedIdxJSON, rs.lastEndedIdxHash,
			)
			if err == nil {
				hasSuper = true
				rs.lastEndedIdx = nextIdx
				rs.lastEndedIdxJSON = nextIdxJSON
				rs.lastEndedIdxHash = endedIdxHash
				revAfter := s.computeSuperStateRev(false, curTasksSig, liveDigest, routerAlive, lr.Status, now)
				if revAfter == revBefore {
					s.storeSuperETagCache(false, revAfter, jsonContentETag(superPayload.fullJSON), superViewHasVolatileTTL(&sv), now)
				}
			}
			rs.lastSuperBuilt = true
			rs.lastSuperGen = workers.generation
			rs.lastSuperLive = curDigest
			rs.lastUrgentDigest = curUrgent
			rs.lastWorkerView = workers.byPane
			rs.lastTasksSig = sv.TasksSig
			rs.lastSuperHasTTL = superViewHasVolatileTTL(&sv)
			rs.lastSuperBuildAt = now
			rs.lastSuperWallAt = time.Now()
			b.superBuilds.Add(1)
		} else if !coalescedThisTick {
			b.superSkips.Add(1)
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
	if s.herdr != nil && haveHerdr {
		st := s.stateFromSnapshotWithWorkers(qctx, hsnap, prune, workers, now)
		if bState, err := json.Marshal(st); err == nil {
			stateJSON = bState
			hasState = true
			b.stateBuilds.Add(1)
			stateKeyAfter := s.stateCacheKey()
			if st.OK && stateKeyAfter == stateKeyBefore && !stateWallAt.IsZero() {
				stateKey = stateKeyAfter
				stateCacheOK = true
			}
		}
	}

	b.commitSnapshotWithMeta(runGen, hasSuper, superPayload, hasQuota, quotaJSON, hasState, stateJSON, stateWallAt, stateKey, stateCacheOK)
}

func (b *stateBroadcaster) commitSnapshot(runGen uint64, hasSuper bool, superJSON []byte, hasQuota bool, quotaJSON []byte, hasState bool, stateJSON []byte) {
	b.commitSnapshotWithMeta(runGen, hasSuper, superMarshaledPayload{fullJSON: superJSON, baseJSON: superJSON, slimJSON: superJSON}, hasQuota, quotaJSON, hasState, stateJSON, time.Time{}, stateCacheKey{}, false)
}

func (b *stateBroadcaster) commitSnapshotWithMeta(
	runGen uint64,
	hasSuper bool,
	superPayload superMarshaledPayload,
	hasQuota bool,
	quotaJSON []byte,
	hasState bool,
	stateJSON []byte,
	stateAt time.Time,
	stateKey stateCacheKey,
	stateCacheOK bool,
) {
	b.mu.Lock()
	if !b.running || b.gen != runGen {
		b.mu.Unlock()
		return
	}
	changed := b.snap.seq == 0
	if hasSuper && (!b.snap.hasSuper || !bytes.Equal(b.snap.superJSON, superPayload.fullJSON)) {
		b.snap.hasSuper = true
		b.snap.superJSON = superPayload.fullJSON
		b.snap.superBaseJSON = superPayload.baseJSON
		b.snap.superSlimJSON = superPayload.slimJSON
		b.snap.superTopicsRaw = superPayload.topicsRaw
		b.snap.superThreadsRaw = superPayload.threadsRaw
		b.snap.superEndedRaw = superPayload.endedRaw
		b.snap.superETag = jsonContentETag(superPayload.fullJSON)
		b.snap.superHashes = superPayload.hashes
		changed = true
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
