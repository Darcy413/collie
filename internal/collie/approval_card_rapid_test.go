package collie

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"pgregory.net/rapid"
)

const rapidSideThread = "thread:rapid-side"

type oracleCardKind string

const (
	oracleKindFYI           oracleCardKind = "fyi"
	oracleKindOpt           oracleCardKind = "opt"
	oracleKindCheck         oracleCardKind = "check"
	oracleKindPureApproval  oracleCardKind = "pure_approval"
	oracleKindMixedApproval oracleCardKind = "mixed_approval"
)

type oracleCardPhase string

const (
	oraclePhaseFYI        oracleCardPhase = "fyi"
	oraclePhaseOpen       oracleCardPhase = "open"
	oraclePhasePicked     oracleCardPhase = "picked"
	oraclePhaseCustom     oracleCardPhase = "custom"
	oraclePhaseDismissed  oracleCardPhase = "dismissed"
	oraclePhaseSuperseded oracleCardPhase = "superseded"
)

type oracleCard struct {
	id            string
	thread        string
	topic         string // canonical normalized topic key
	parentID      string // optional Re.Entry parent ID for reply-chain modeling
	kind          oracleCardKind
	options       []string
	check         bool
	phase         oracleCardPhase
	pickedText    string
	supersededBy  string
	hasToken      bool
	token         string
	tokenStatus   string // pending | active | used | revoked
	action        string // "" for unscoped opt, else normalized approval_action
	target        string
	payloadSHA256 string
	approveOpts   []string // resolved option labels
	consumeCount  int
}

func (c *oracleCard) isTerminal() bool {
	switch c.phase {
	case oraclePhasePicked, oraclePhaseCustom, oraclePhaseDismissed, oraclePhaseSuperseded:
		return true
	default:
		return false
	}
}

func (c *oracleCard) isApprovingLabel(label string) bool {
	picked := strings.TrimSpace(label)
	if picked == "" || isDelegateDecisionOptionMatch(picked, "") {
		return false
	}
	if len(c.approveOpts) > 0 {
		return containsApprovalOption(c.approveOpts, picked)
	}
	if len(c.options) == 1 || len(c.options) == 2 {
		first := strings.TrimSpace(c.options[0])
		return first != "" && strings.EqualFold(first, picked) && !isDeclineApprovalOption(picked)
	}
	// Unscoped 3+ options fail closed; scoped 3+ options always bind approveOpts.
	return false
}

type approvalCardSMStats struct {
	checks       atomic.Int64
	steps        atomic.Int64
	checkCalls   atomic.Int64
	actionCounts map[string]*atomic.Int64
}

func newApprovalCardSMStats() *approvalCardSMStats {
	names := []string{
		"CreateFYIReply",
		"CreateOptCard",
		"CreateCheckCard",
		"CreatePureApprovalCard",
		"CreateMixedApprovalCard",
		"DismissSingle",
		"DismissBatch",
		"HumanPickOption",
		"HumanQuotedTextReply",
		"ConsumeApprovalToken",
		"VerifyPersistence",
	}
	m := make(map[string]*atomic.Int64, len(names))
	for _, n := range names {
		m[n] = &atomic.Int64{}
	}
	return &approvalCardSMStats{actionCounts: m}
}

func (s *approvalCardSMStats) record(action string) {
	if s == nil {
		return
	}
	s.steps.Add(1)
	if c, ok := s.actionCounts[action]; ok {
		c.Add(1)
	}
}

type approvalCardSM struct {
	dir              string
	db               *sql.DB
	sp               *Super
	mux              *http.ServeMux
	token            string
	stats            *approvalCardSMStats
	seq              int
	steps            int
	cards            []*oracleCard          // creation order
	byID             map[string]*oracleCard // entryID -> card
	byToken          map[string]*oracleCard // token -> card
	dismissedUnknown map[string]bool        // nonexistent IDs already passed to dismiss
	// entryThreadSeq tracks all entries appended to sp.st.Entries (both collie
	// replies and user replies) in chronological order so auto-supersede window
	// modeling (dupOptScanEntries = 20 same-thread entries) matches production.
	entryLog []oracleLogEntry
}

type oracleLogEntry struct {
	id     string
	thread string
	role   string
}

func buildRapidTemplateDB(t *testing.T) []byte {
	t.Helper()
	tplDir := t.TempDir()
	tplPath := filepath.Join(tplDir, "template.db")
	db, err := openDB(tplPath)
	if err != nil {
		t.Fatalf("openDB template: %v", err)
	}
	// Checkpoint WAL into the main DB file so a single byte copy reproduces the
	// exact migrated production schema.
	_, _ = db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	if err := db.Close(); err != nil {
		t.Fatalf("close template DB: %v", err)
	}
	b, err := os.ReadFile(tplPath)
	if err != nil {
		t.Fatalf("read template DB: %v", err)
	}
	return b
}

func newApprovalCardSM(tplDB []byte, stats *approvalCardSMStats) (*approvalCardSM, error) {
	dir, err := os.MkdirTemp("", "collie-rapid-apv-*")
	if err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dir, "herd.db")
	var db *sql.DB
	if len(tplDB) > 0 {
		if err := os.WriteFile(dbPath, tplDB, 0o600); err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
		db, err = sql.Open("sqlite", "file:"+dbPath+"?_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
		if err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
		db.SetMaxOpenConns(1)
	} else {
		db, err = openDB(dbPath)
		if err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
	}
	st, err := loadState(db, dir)
	if err != nil {
		_ = db.Close()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	tok := "rapid-owner-tok"
	srv := &Server{token: tok, home: dir, web: fstest.MapFS{}}
	sp := &Super{s: srv, db: db, dir: dir, st: st, subs: map[chan struct{}]bool{}}
	srv.sup = sp
	mux := http.NewServeMux()
	srv.superRoutes(mux)

	return &approvalCardSM{
		dir:              dir,
		db:               db,
		sp:               sp,
		mux:              mux,
		token:            tok,
		stats:            stats,
		byID:             map[string]*oracleCard{},
		byToken:          map[string]*oracleCard{},
		dismissedUnknown: map[string]bool{},
	}, nil
}

func (sm *approvalCardSM) close() {
	if sm == nil {
		return
	}
	sm.sp.stopRouterDebounceTimer()
	if sm.db != nil {
		_ = sm.db.Close()
	}
	if sm.dir != "" {
		_ = os.RemoveAll(sm.dir)
	}
}

func (sm *approvalCardSM) doJSON(rt *rapid.T, method, path string, payload any) (int, []byte) {
	var bodyReader *bytes.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			rt.Fatalf("marshal %s %s: %v", method, path, err)
		}
		bodyReader = bytes.NewReader(raw)
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	req.Header.Set("Authorization", "Bearer "+sm.token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	sm.mux.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func (sm *approvalCardSM) drawTopic(rt *rapid.T) string {
	return rapid.SampledFrom([]string{"", "alpha", "beta"}).Draw(rt, "topic")
}

func (sm *approvalCardSM) drawThread(rt *rapid.T) string {
	// Bias heavily toward chat:main while still exercising side-thread isolation.
	if rapid.IntRange(0, 9).Draw(rt, "thread_roll") == 0 {
		return rapidSideThread
	}
	return mainThread
}

// drawSupersedes draws 0..3 supersede tokens exercising: none, single target,
// multi-target, duplicates, # prefix, comma-joined lists, already-closed cards,
// FYI entries, cross-thread cards, and nonexistent IDs.
func (sm *approvalCardSM) drawSupersedes(rt *rapid.T) []string {
	mode := rapid.IntRange(0, 5).Draw(rt, "supersedes_mode")
	if mode == 0 {
		return nil
	}
	candidates := []string{"e999999"}
	for _, c := range sm.cards {
		candidates = append(candidates, c.id)
	}
	n := rapid.IntRange(1, 3).Draw(rt, "supersedes_count")
	raw := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id := rapid.SampledFrom(candidates).Draw(rt, fmt.Sprintf("supersede_id_%d", i))
		if rapid.Bool().Draw(rt, fmt.Sprintf("supersede_hash_%d", i)) {
			id = "#" + id
		}
		raw = append(raw, id)
	}
	// Occasionally inject an explicit duplicate or comma-joined format.
	if len(raw) >= 2 && rapid.Bool().Draw(rt, "supersede_comma_join") {
		joined := strings.Join(raw, ",")
		if rapid.Bool().Draw(rt, "supersede_dup_elem") {
			return []string{joined, raw[0]}
		}
		return []string{joined}
	}
	if len(raw) >= 1 && rapid.Bool().Draw(rt, "supersede_dup_single") {
		raw = append(raw, raw[0])
	}
	return raw
}

func (sm *approvalCardSM) oracleMarkSuperseded(old *oracleCard, newerID string) bool {
	if old == nil || old.phase != oraclePhaseOpen || newerID == "" || newerID == old.id {
		return false
	}
	if newer, ok := sm.byID[newerID]; ok && newer.phase == oraclePhaseSuperseded {
		return false
	}
	old.phase = oraclePhaseSuperseded
	old.supersededBy = newerID
	if old.hasToken && old.tokenStatus == approvalStatusPending {
		old.tokenStatus = approvalStatusRevoked
	}
	// Chain compression mirrors dup_opts.go:215-223.
	for _, x := range sm.cards {
		if x != old && x.id != newerID && x.phase == oraclePhaseSuperseded && x.supersededBy == old.id {
			x.supersededBy = newerID
		}
	}
	return true
}

func oracleApprovalScopesConflict(old, newCard *oracleCard) bool {
	if old == nil || newCard == nil {
		return false
	}
	oldAction, oldTarget := strings.TrimSpace(old.action), strings.TrimSpace(old.target)
	newAction, newTarget := strings.TrimSpace(newCard.action), strings.TrimSpace(newCard.target)
	if oldAction == "" && oldTarget == "" && newAction == "" && newTarget == "" {
		return false
	}
	if oldAction == "" || oldTarget == "" || newAction == "" || newTarget == "" {
		return true
	}
	return oldAction != newAction || oldTarget != newTarget
}

// oracleApplyWriteHooks mirrors postReplyWithGroundingAndSupersedes hooks:
// 1. supersedeExplicitOnWriteLocked
// 2. supersedeDuplicatesOnWriteLocked (within dupOptScanEntries = 20 same-thread entries)
func (sm *approvalCardSM) oracleApplyWriteHooks(newCard *oracleCard, supersedes []string) []string {
	var explicitClosed []string
	for _, id := range cleanEntryIDList(supersedes) {
		if id == newCard.id {
			continue
		}
		old := sm.byID[id]
		if old == nil || old.thread != newCard.thread {
			continue
		}
		if sm.oracleMarkSuperseded(old, newCard.id) {
			explicitClosed = append(explicitClosed, old.id)
		}
	}
	if len(newCard.options) > 0 {
		// Find newCard's index in entryLog and scan backwards dupOptScanEntries same-thread entries.
		newIdx := len(sm.entryLog) - 1
		sameThreadScanned := 0
		for i := newIdx - 1; i >= 0 && sameThreadScanned < dupOptScanEntries; i-- {
			le := sm.entryLog[i]
			if le.thread != newCard.thread {
				continue
			}
			sameThreadScanned++
			old := sm.byID[le.id]
			if old == nil || old.phase != oraclePhaseOpen || len(old.options) == 0 {
				continue
			}
			if old.topic != newCard.topic {
				continue
			}
			if oracleApprovalScopesConflict(old, newCard) {
				continue
			}
			if optionSetsDuplicate(old.options, newCard.options) {
				sm.oracleMarkSuperseded(old, newCard.id)
			}
		}
	}
	return explicitClosed
}

// oracleSweepExactPeersOnPick mirrors dup_opts.go:supersedeExactPeersOnPickLocked.
func (sm *approvalCardSM) oracleSweepExactPeersOnPick(target *oracleCard) {
	if target == nil || len(target.options) == 0 {
		return
	}
	if target.phase != oraclePhasePicked && target.phase != oraclePhaseCustom {
		return
	}
	targetIdx := -1
	for i := len(sm.entryLog) - 1; i >= 0; i-- {
		if sm.entryLog[i].id == target.id {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return
	}
	consider := func(id string) {
		old := sm.byID[id]
		if old == nil || old.id == target.id || old.thread != target.thread {
			return
		}
		if old.phase != oraclePhaseOpen || len(old.options) == 0 {
			return
		}
		if old.topic != target.topic {
			return
		}
		if oracleApprovalScopesConflict(old, target) {
			return
		}
		if sameOptionSet(old.options, target.options) {
			sm.oracleMarkSuperseded(old, target.id)
		}
	}
	scanned := 0
	for i := targetIdx - 1; i >= 0 && scanned < dupOptScanEntries; i-- {
		if sm.entryLog[i].thread == target.thread {
			scanned++
			consider(sm.entryLog[i].id)
		}
	}
	scanned = 0
	for i := targetIdx + 1; i < len(sm.entryLog) && scanned < dupOptScanEntries; i++ {
		if sm.entryLog[i].thread == target.thread {
			scanned++
			consider(sm.entryLog[i].id)
		}
	}
}

func (sm *approvalCardSM) postReplyCard(
	rt *rapid.T,
	kind oracleCardKind,
	thread, topic, reID string,
	opts []string,
	check bool,
	supersedes []string,
	action, target, payloadSHA string,
	approveOptSpec []string,
	resolvedApproveOpts []string,
) {
	sm.seq++
	payload := map[string]any{
		"text":   fmt.Sprintf("[%s #%d] decision/update", kind, sm.seq),
		"thread": thread,
	}
	if reID != "" {
		payload["re"] = reID
	}
	if topic != "" {
		payload["topic"] = topic
	}
	if len(opts) > 0 {
		payload["options"] = opts
	}
	if check {
		payload["check"] = true
	}
	if len(supersedes) > 0 {
		payload["supersedes"] = supersedes
	}
	if action != "" {
		payload["approval_action"] = action
	}
	if target != "" {
		payload["approval_target"] = target
	}
	if payloadSHA != "" {
		payload["approval_payload_sha256"] = payloadSHA
	}
	if len(approveOptSpec) > 0 {
		payload["approval_options"] = approveOptSpec
	}

	code, raw := sm.doJSON(rt, http.MethodPost, "/api/super/reply", payload)
	if code != http.StatusOK {
		rt.Fatalf("POST /api/super/reply (%s) failed: HTTP %d body=%s payload=%+v", kind, code, raw, payload)
	}
	var resp struct {
		OK         bool     `json:"ok"`
		Entry      string   `json:"entry"`
		Superseded []string `json:"superseded"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil || !resp.OK || resp.Entry == "" {
		rt.Fatalf("decode reply response: err=%v body=%s", err, raw)
	}

	phase := oraclePhaseFYI
	if len(opts) > 0 || check {
		phase = oraclePhaseOpen
	}
	card := &oracleCard{
		id:            resp.Entry,
		thread:        normalizeThreadID(thread),
		topic:         normalizeTopicKey(topic),
		parentID:      reID,
		kind:          kind,
		options:       slices.Clone(opts),
		check:         check,
		phase:         phase,
		action:        action,
		target:        target,
		payloadSHA256: payloadSHA,
		approveOpts:   slices.Clone(resolvedApproveOpts),
	}
	if len(opts) > 0 {
		rec, ok := sm.sp.approvalStatusForEntry(resp.Entry)
		if !ok || rec.Token == "" {
			rt.Fatalf("I2/I6: option card %s (%s) missing issued approval token", resp.Entry, kind)
		}
		if rec.Status != approvalStatusPending {
			rt.Fatalf("I2: newly issued approval token for %s has status=%q, want pending", resp.Entry, rec.Status)
		}
		card.hasToken = true
		card.token = rec.Token
		card.tokenStatus = approvalStatusPending
		sm.byToken[rec.Token] = card
	} else {
		if rec, ok := sm.sp.approvalStatusForEntry(resp.Entry); ok {
			rt.Fatalf("I6: non-option entry %s (%s) unexpectedly got approval token %+v", resp.Entry, kind, rec)
		}
	}

	sm.cards = append(sm.cards, card)
	sm.byID[card.id] = card
	sm.entryLog = append(sm.entryLog, oracleLogEntry{id: card.id, thread: card.thread, role: "collie"})

	wantExplicit := sm.oracleApplyWriteHooks(card, supersedes)
	if !slices.Equal(resp.Superseded, wantExplicit) {
		rt.Fatalf("reply %s explicit superseded = %v, want %v (supersedes=%v)", card.id, resp.Superseded, wantExplicit, supersedes)
	}
}

// --- Rapid State Machine Actions ---

func (sm *approvalCardSM) CreateFYIReply(rt *rapid.T) {
	sm.stats.record("CreateFYIReply")
	sm.steps++
	thread := sm.drawThread(rt)
	topic := sm.drawTopic(rt)
	supersedes := sm.drawSupersedes(rt)
	// When untagged, occasionally chain the FYI onto an earlier untagged card in
	// the same thread so HumanQuotedTextReply also exercises reply-chain ancestor
	// closure (resolvePendingChainForUserReplyLocked) without triggering
	// named-topic progression recede rules on unrelated cards.
	var reID string
	if normalizeTopicKey(topic) == "" {
		normThread := normalizeThreadID(thread)
		var parents []string
		for _, c := range sm.cards {
			if c.thread == normThread && c.topic == "" {
				parents = append(parents, c.id)
			}
		}
		if len(parents) > 0 && rapid.Bool().Draw(rt, "fyi_chain_parent") {
			reID = rapid.SampledFrom(parents).Draw(rt, "fyi_parent_id")
		}
	}
	sm.postReplyCard(rt, oracleKindFYI, thread, topic, reID, nil, false, supersedes, "", "", "", nil, nil)
}

func (sm *approvalCardSM) CreateOptCard(rt *rapid.T) {
	sm.stats.record("CreateOptCard")
	sm.steps++
	thread := sm.drawThread(rt)
	topic := sm.drawTopic(rt)
	supersedes := sm.drawSupersedes(rt)

	// Mix unique 2-opt, unique 3-opt (fail-closed unscoped), decline-first 2-opt,
	// and shared option sets (to exercise automatic duplicate supersession).
	variant := rapid.IntRange(0, 3).Draw(rt, "opt_variant")
	tag := sm.seq + 1
	var opts []string
	switch variant {
	case 0:
		opts = []string{fmt.Sprintf("继续执行 #%d", tag), fmt.Sprintf("先等等 #%d", tag)}
	case 1:
		// 3-option unscoped card: fails closed on any pick.
		opts = []string{fmt.Sprintf("查看详情 #%d", tag), fmt.Sprintf("方案A #%d", tag), fmt.Sprintf("取消 #%d", tag)}
	case 2:
		// Shared option set to trigger auto-dedup when same thread & topic.
		opts = []string{"继续推进", "暂缓处理"}
	case 3:
		// Decline-first unscoped 2-option card: must never activate even on opt 1.
		opts = []string{fmt.Sprintf("查看草稿 #%d", tag), fmt.Sprintf("继续 #%d", tag)}
	}
	sm.postReplyCard(rt, oracleKindOpt, thread, topic, "", opts, false, supersedes, "", "", "", nil, nil)
}

func (sm *approvalCardSM) CreateCheckCard(rt *rapid.T) {
	sm.stats.record("CreateCheckCard")
	sm.steps++
	thread := sm.drawThread(rt)
	topic := sm.drawTopic(rt)
	supersedes := sm.drawSupersedes(rt)
	sm.postReplyCard(rt, oracleKindCheck, thread, topic, "", nil, true, supersedes, "", "", "", nil, nil)
}

func (sm *approvalCardSM) CreatePureApprovalCard(rt *rapid.T) {
	sm.stats.record("CreatePureApprovalCard")
	sm.steps++
	thread := sm.drawThread(rt)
	topic := sm.drawTopic(rt)
	supersedes := sm.drawSupersedes(rt)

	tag := sm.seq + 1
	reuseOpts := rapid.IntRange(0, 3).Draw(rt, "pure_reuse_opts") == 0
	var opts []string
	if reuseOpts {
		opts = []string{"确认发送", "取消"}
	} else {
		opts = []string{fmt.Sprintf("确认发送 #%d", tag), fmt.Sprintf("取消 #%d", tag)}
	}
	action := rapid.SampledFrom([]string{
		approvalActionFeishuReply,
		approvalActionForgeComment,
		approvalActionPeerSend,
		"plugin:mail:send",
	}).Draw(rt, "pure_action")
	target := fmt.Sprintf("tgt:%d", tag)
	var payloadSHA string
	if rapid.Bool().Draw(rt, "pure_bind_payload") {
		payloadSHA = testSHA256Hex(fmt.Sprintf("pure-draft-%d", tag))
	}
	var approveSpec, resolved []string
	if rapid.Bool().Draw(rt, "pure_explicit_approve_opt") {
		approveSpec = []string{"1"}
		resolved = []string{opts[0]}
	}
	sm.postReplyCard(rt, oracleKindPureApproval, thread, topic, "", opts, false, supersedes, action, target, payloadSHA, approveSpec, resolved)
}

func (sm *approvalCardSM) CreateMixedApprovalCard(rt *rapid.T) {
	sm.stats.record("CreateMixedApprovalCard")
	sm.steps++
	thread := sm.drawThread(rt)
	topic := sm.drawTopic(rt)
	supersedes := sm.drawSupersedes(rt)

	tag := sm.seq + 1
	threeOpts := rapid.Bool().Draw(rt, "mixed_three_opts")
	var opts, approveSpec, resolved []string
	if threeOpts {
		viewOpt := fmt.Sprintf("查看草稿 #%d", tag)
		sendOpt := fmt.Sprintf("确认发送 #%d", tag)
		cancelOpt := fmt.Sprintf("取消 #%d", tag)
		opts = []string{viewOpt, sendOpt, cancelOpt}
		if rapid.Bool().Draw(rt, "mixed_use_index") {
			approveSpec = []string{"2"}
		} else {
			approveSpec = []string{sendOpt}
		}
		resolved = []string{sendOpt}
	} else {
		viewOpt := fmt.Sprintf("查看草稿 #%d", tag)
		sendOpt := fmt.Sprintf("确认发送 #%d", tag)
		opts = []string{viewOpt, sendOpt}
		approveSpec = []string{"2"}
		resolved = []string{sendOpt}
	}
	action := rapid.SampledFrom([]string{
		approvalActionFeishuReply,
		approvalActionPeerSend,
		"plugin:mail:send",
	}).Draw(rt, "mixed_action")
	target := fmt.Sprintf("mixed-tgt:%d", tag)
	var payloadSHA string
	if rapid.Bool().Draw(rt, "mixed_bind_payload") {
		payloadSHA = testSHA256Hex(fmt.Sprintf("mixed-draft-%d", tag))
	}
	sm.postReplyCard(rt, oracleKindMixedApproval, thread, topic, "", opts, false, supersedes, action, target, payloadSHA, approveSpec, resolved)
}

func (sm *approvalCardSM) DismissSingle(rt *rapid.T) {
	sm.stats.record("DismissSingle")
	sm.steps++
	candidates := []string{"e999999"}
	for _, c := range sm.cards {
		candidates = append(candidates, c.id)
	}
	id := rapid.SampledFrom(candidates).Draw(rt, "dismiss_id")
	wireID := id
	if rapid.Bool().Draw(rt, "dismiss_hash_prefix") {
		wireID = "#" + id
	}
	code, raw := sm.doJSON(rt, http.MethodPost, "/api/super/dismiss", map[string]any{"id": wireID})
	if code != http.StatusOK {
		rt.Fatalf("POST /api/super/dismiss (%s): HTTP %d %s", wireID, code, raw)
	}
	if card, ok := sm.byID[id]; ok {
		if card.phase == oraclePhaseOpen {
			card.phase = oraclePhaseDismissed
			if card.hasToken && card.tokenStatus == approvalStatusPending {
				card.tokenStatus = approvalStatusRevoked
			}
		}
	} else {
		sm.dismissedUnknown[id] = true
	}
}

func (sm *approvalCardSM) DismissBatch(rt *rapid.T) {
	sm.stats.record("DismissBatch")
	sm.steps++
	thread := mainThread
	if rapid.IntRange(0, 4).Draw(rt, "dismiss_all_thread_roll") == 0 {
		thread = rapidSideThread
	}
	clearAll := rapid.Bool().Draw(rt, "dismiss_all_empty_ids")
	if clearAll {
		code, raw := sm.doJSON(rt, http.MethodPost, "/api/super/dismiss-all", map[string]any{"thread": thread})
		if code != http.StatusOK {
			rt.Fatalf("POST /api/super/dismiss-all (%s): HTTP %d %s", thread, code, raw)
		}
		var resp struct {
			OK        bool     `json:"ok"`
			Dismissed []string `json:"dismissed"`
			Count     int      `json:"count"`
		}
		if err := json.Unmarshal(raw, &resp); err != nil || !resp.OK || resp.Count != len(resp.Dismissed) {
			rt.Fatalf("decode dismiss-all response: err=%v body=%s", err, raw)
		}
		var want []string
		for _, card := range sm.cards {
			if card.thread == thread && card.phase == oraclePhaseOpen {
				card.phase = oraclePhaseDismissed
				if card.hasToken && card.tokenStatus == approvalStatusPending {
					card.tokenStatus = approvalStatusRevoked
				}
				want = append(want, card.id)
			}
		}
		got := slices.Clone(resp.Dismissed)
		sort.Strings(got)
		sort.Strings(want)
		if !slices.Equal(got, want) {
			rt.Fatalf("dismiss-all(%s) dismissed=%v, want %v", thread, got, want)
		}
		return
	}

	candidates := []string{"e999999"}
	for _, c := range sm.cards {
		candidates = append(candidates, c.id)
	}
	n := rapid.IntRange(1, 4).Draw(rt, "dismiss_batch_count")
	rawIDs := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id := rapid.SampledFrom(candidates).Draw(rt, fmt.Sprintf("dismiss_batch_id_%d", i))
		if rapid.Bool().Draw(rt, fmt.Sprintf("dismiss_batch_hash_%d", i)) {
			id = "#" + id
		}
		rawIDs = append(rawIDs, id)
	}
	code, raw := sm.doJSON(rt, http.MethodPost, "/api/super/dismiss-all", map[string]any{
		"thread": thread,
		"ids":    rawIDs,
	})
	if code != http.StatusOK {
		rt.Fatalf("POST /api/super/dismiss-all (%s, %v): HTTP %d %s", thread, rawIDs, code, raw)
	}
	var resp struct {
		OK        bool     `json:"ok"`
		Dismissed []string `json:"dismissed"`
		Count     int      `json:"count"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil || !resp.OK || resp.Count != len(resp.Dismissed) {
		rt.Fatalf("decode dismiss-all explicit response: err=%v body=%s", err, raw)
	}
	var want []string
	seen := map[string]bool{}
	for _, id := range cleanEntryIDList(rawIDs) {
		if seen[id] {
			continue
		}
		seen[id] = true
		if card, ok := sm.byID[id]; ok {
			if card.thread == thread && card.phase == oraclePhaseOpen {
				card.phase = oraclePhaseDismissed
				if card.hasToken && card.tokenStatus == approvalStatusPending {
					card.tokenStatus = approvalStatusRevoked
				}
				want = append(want, id)
			}
		} else if !sm.dismissedUnknown[id] {
			sm.dismissedUnknown[id] = true
			want = append(want, id)
		}
	}
	got := slices.Clone(resp.Dismissed)
	sort.Strings(got)
	sort.Strings(want)
	if !slices.Equal(got, want) {
		rt.Fatalf("dismiss-all(%s, %v) dismissed=%v, want %v", thread, rawIDs, got, want)
	}
}

func (sm *approvalCardSM) HumanPickOption(rt *rapid.T) {
	var optIDs []string
	for _, c := range sm.cards {
		if c.thread == mainThread && len(c.options) > 0 {
			optIDs = append(optIDs, c.id)
		}
	}
	if len(optIDs) == 0 {
		rt.Skip("no chat:main option cards yet")
	}
	sm.stats.record("HumanPickOption")
	sm.steps++

	cardID := rapid.SampledFrom(optIDs).Draw(rt, "pick_card_id")
	card := sm.byID[cardID]
	// Offer every declared option plus the delegate label so approving,
	// preview/decline, and delegate clicks are all exercised.
	choices := append(slices.Clone(card.options), defaultDelegateDecisionLabelZH)
	chosen := rapid.SampledFrom(choices).Draw(rt, "pick_label")

	sm.sp.mu.Lock()
	beforeTriggers := len(sm.sp.st.Triggers)
	sm.sp.mu.Unlock()

	code, raw := sm.doJSON(rt, http.MethodPost, "/api/super/say", map[string]any{
		"re":   card.id,
		"pick": true,
		"text": chosen,
	})

	sm.sp.mu.Lock()
	afterTriggers := len(sm.sp.st.Triggers)
	sm.sp.mu.Unlock()

	// Only an open card transitions; an already-terminal card MUST be rejected
	// with 409 Conflict, leave Pick and approval token immutable (I1/I2/I4/I5),
	// and dispatch zero new Router triggers.
	if card.phase == oraclePhaseOpen {
		if code != http.StatusOK {
			rt.Fatalf("open card %s pick (%q) rejected: HTTP %d %s", card.id, chosen, code, raw)
		}
		if afterTriggers != beforeTriggers+1 {
			rt.Fatalf("open card %s pick trigger delta=%d, want 1", card.id, afterTriggers-beforeTriggers)
		}
		card.phase = oraclePhasePicked
		card.pickedText = chosen
		if card.hasToken {
			if card.isApprovingLabel(chosen) {
				card.tokenStatus = approvalStatusActive
			} else {
				card.tokenStatus = approvalStatusRevoked
			}
		}
		sm.oracleSweepExactPeersOnPick(card)
	} else {
		if code != http.StatusConflict {
			rt.Fatalf("I1: terminal card %s (phase=%s) silent pick (%q) returned HTTP %d (%s), want 409", card.id, card.phase, chosen, code, raw)
		}
		var errResp struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal(raw, &errResp); err != nil || errResp.Code != "card_already_resolved" {
			rt.Fatalf("I1: terminal card %s pick 409 body=%s, want code=card_already_resolved", card.id, raw)
		}
		if afterTriggers != beforeTriggers {
			rt.Fatalf("I1: terminal card %s (phase=%s) silent pick dispatched %d extra triggers", card.id, card.phase, afterTriggers-beforeTriggers)
		}
	}
}

func (sm *approvalCardSM) HumanQuotedTextReply(rt *rapid.T) {
	// Quote any chat:main pending/closed card (opt or check) OR a chained FYI
	// entry whose ancestor chain reaches an earlier card (exercising Bug #3).
	var cardIDs []string
	for _, c := range sm.cards {
		if c.thread == mainThread && (len(c.options) > 0 || c.check || c.parentID != "") {
			cardIDs = append(cardIDs, c.id)
		}
	}
	if len(cardIDs) == 0 {
		rt.Skip("no chat:main cards yet")
	}
	sm.stats.record("HumanQuotedTextReply")
	sm.steps++

	cardID := rapid.SampledFrom(cardIDs).Draw(rt, "quote_card_id")
	card := sm.byID[cardID]
	note := fmt.Sprintf("先按我的备注处理 #%d", sm.steps)

	code, raw := sm.doJSON(rt, http.MethodPost, "/api/super/say", map[string]any{
		"re":   card.id,
		"pick": false,
		"text": note,
	})
	if code != http.StatusOK {
		rt.Fatalf("POST /api/super/say quoted (%s): HTTP %d %s", card.id, code, raw)
	}
	var resp struct {
		Entry string `json:"entry"`
	}
	if err := json.Unmarshal(raw, &resp); err == nil && resp.Entry != "" {
		sm.entryLog = append(sm.entryLog, oracleLogEntry{id: resp.Entry, thread: mainThread, role: "user"})
	}
	if (len(card.options) > 0 || card.check) && card.phase == oraclePhaseOpen {
		card.phase = oraclePhaseCustom
		card.pickedText = note
		// I4: closing an unpicked approval card via quoted reply MUST revoke its
		// pending approval token so a closed card can never later be activated.
		if card.hasToken && card.tokenStatus == approvalStatusPending {
			card.tokenStatus = approvalStatusRevoked
		}
		if len(card.options) > 0 {
			sm.oracleSweepExactPeersOnPick(card)
		}
	}
	// Mirror resolvePendingChainForUserReplyLocked: close any open ancestor
	// opt/check cards along the reply chain and revoke their pending tokens.
	cur := card.parentID
	for step := 0; step < 64 && cur != ""; step++ {
		anc := sm.byID[cur]
		if anc == nil {
			break
		}
		if anc.thread == mainThread && anc.phase == oraclePhaseOpen && !topicsConflict(anc.topic, card.topic) {
			anc.phase = oraclePhaseCustom
			anc.pickedText = note
			if anc.hasToken && anc.tokenStatus == approvalStatusPending {
				anc.tokenStatus = approvalStatusRevoked
			}
		}
		cur = anc.parentID
	}
}

func (sm *approvalCardSM) ConsumeApprovalToken(rt *rapid.T) {
	sm.stats.record("ConsumeApprovalToken")
	sm.steps++

	var tokenCardIDs []string
	for _, c := range sm.cards {
		if c.hasToken {
			tokenCardIDs = append(tokenCardIDs, c.id)
		}
	}

	// Occasionally attempt a bogus nonexistent token.
	if len(tokenCardIDs) == 0 || rapid.IntRange(0, 7).Draw(rt, "consume_bogus_roll") == 0 {
		code, raw := sm.doJSON(rt, http.MethodPost, "/api/super/approvals/consume", map[string]any{
			"token":  "apv_00000000000000000000000000000000",
			"action": approvalActionFeishuReply,
		})
		if code != http.StatusForbidden {
			rt.Fatalf("I2: bogus token consume returned HTTP %d (%s), want 403", code, raw)
		}
		return
	}

	cardID := rapid.SampledFrom(tokenCardIDs).Draw(rt, "consume_card_id")
	card := sm.byID[cardID]
	useStrictAPI := rapid.Bool().Draw(rt, "consume_use_strict_api")
	mismatchKind := rapid.IntRange(0, 5).Draw(rt, "consume_mismatch")
	// 0..2: exact match, 3: wrong action, 4: wrong target, 5: wrong payload

	reqAction := card.action
	if reqAction == "" {
		reqAction = approvalActionPeerSend
	}
	reqTarget := card.target
	reqPayload := card.payloadSHA256
	switch mismatchKind {
	case 3:
		if reqAction == approvalActionFeishuReply {
			reqAction = approvalActionForgeComment
		} else {
			reqAction = approvalActionFeishuReply
		}
	case 4:
		reqTarget = reqTarget + ":wrong"
	case 5:
		reqPayload = testSHA256Hex("tampered-payload")
	}

	if useStrictAPI {
		code, raw := sm.doJSON(rt, http.MethodPost, "/api/super/approvals/consume", map[string]any{
			"token":          card.token,
			"action":         reqAction,
			"target":         reqTarget,
			"payload_sha256": reqPayload,
		})
		wantOK := card.tokenStatus == approvalStatusActive &&
			card.action != "" &&
			reqAction == card.action &&
			reqTarget == card.target &&
			reqPayload == card.payloadSHA256
		if wantOK {
			if code != http.StatusOK {
				rt.Fatalf("I5/I6: active scoped token (card=%s phase=%s) failed strict consume: HTTP %d %s",
					card.id, card.phase, code, raw)
			}
			card.tokenStatus = approvalStatusUsed
			card.consumeCount++
			if card.consumeCount > 1 {
				rt.Fatalf("I3: card %s token consumed %d times", card.id, card.consumeCount)
			}
		} else {
			if code == http.StatusOK {
				rt.Fatalf("I2/I3/I4: disallowed strict consume SUCCEEDED for card=%s (phase=%s tokenStatus=%s action=%q/%q target=%q/%q payloadMatch=%v)",
					card.id, card.phase, card.tokenStatus, card.action, reqAction, card.target, reqTarget, card.payloadSHA256 == reqPayload)
			}
		}
		return
	}

	// Legacy built-in consumeApprovalToken path (feishu_reply / forge_comment / peer_send).
	err := sm.sp.consumeApprovalToken(card.token, reqAction, reqTarget)
	wantOK := card.tokenStatus == approvalStatusActive &&
		card.payloadSHA256 == "" &&
		(card.action == "" || reqAction == "" || card.action == reqAction) &&
		(card.target == "" || reqTarget == "" || strings.EqualFold(card.target, reqTarget))
	if wantOK {
		if err != nil {
			rt.Fatalf("I5/I6: active token (card=%s phase=%s) failed legacy consumeApprovalToken: %v",
				card.id, card.phase, err)
		}
		card.tokenStatus = approvalStatusUsed
		card.consumeCount++
		if card.consumeCount > 1 {
			rt.Fatalf("I3: card %s token consumed %d times", card.id, card.consumeCount)
		}
	} else {
		if err == nil {
			rt.Fatalf("I2/I3/I4: disallowed legacy consumeApprovalToken SUCCEEDED for card=%s (phase=%s tokenStatus=%s action=%q/%q target=%q/%q payload=%q)",
				card.id, card.phase, card.tokenStatus, card.action, reqAction, card.target, reqTarget, card.payloadSHA256)
		}
	}
}

func (sm *approvalCardSM) VerifyPersistence(rt *rapid.T) {
	sm.stats.record("VerifyPersistence")
	sm.steps++
	sm.verifySQLiteReload(rt)
}

func (sm *approvalCardSM) verifySQLiteReload(rt *rapid.T) {
	sm.sp.flush()

	reloaded, err := loadState(sm.db, sm.dir)
	if err != nil {
		rt.Fatalf("I6: loadState failed: %v", err)
	}
	now := time.Now()
	for _, thread := range []string{mainThread, rapidSideThread} {
		reloadedPending, _ := pendingForThread(reloaded, thread, now, pendingMaxAge, func(id string) *Entry {
			return loadEntryByID(sm.db, id)
		})
		gotIDs := make([]string, 0, len(reloadedPending))
		for _, p := range reloadedPending {
			gotIDs = append(gotIDs, p.ID)
		}
		wantIDs := sm.oracleOpenIDsForThread(thread)
		sort.Strings(gotIDs)
		sort.Strings(wantIDs)
		if !slices.Equal(gotIDs, wantIDs) {
			rt.Fatalf("I6(persist): reloaded pending for %s = %v, want %v", thread, gotIDs, wantIDs)
		}
	}

	reloadedTracked := slices.Clone(reloaded.PendingIDs)
	wantTracked := sm.oracleAllOpenIDs()
	sort.Strings(reloadedTracked)
	sort.Strings(wantTracked)
	if !slices.Equal(reloadedTracked, wantTracked) {
		rt.Fatalf("I6(persist): reloaded PendingIDs = %v, want %v", reloadedTracked, wantTracked)
	}

	for _, card := range sm.cards {
		dbEntry := loadEntryByID(sm.db, card.id)
		if dbEntry == nil {
			rt.Fatalf("I6(persist): entry %s missing from SQLite after flush", card.id)
		}
		sm.assertEntryMatchesOracle(rt, "sqlite", card, dbEntry, reloaded.Dismissed[card.id])
	}
}

func (sm *approvalCardSM) oracleOpenIDsForThread(thread string) []string {
	var out []string
	for _, c := range sm.cards {
		if c.thread == thread && c.phase == oraclePhaseOpen {
			out = append(out, c.id)
		}
	}
	return out
}

func (sm *approvalCardSM) oracleAllOpenIDs() []string {
	var out []string
	for _, c := range sm.cards {
		if c.phase == oraclePhaseOpen {
			out = append(out, c.id)
		}
	}
	return out
}

func fmtPickStable(p *DecisionPick) string {
	if p == nil {
		return "<nil>"
	}
	return fmt.Sprintf("{State:%q Text:%q By:%q}", p.State, p.Text, p.By)
}

func (sm *approvalCardSM) assertEntryMatchesOracle(rt *rapid.T, layer string, card *oracleCard, e *Entry, dismissed bool) {
	switch card.phase {
	case oraclePhaseFYI:
		if e.Pick != nil {
			rt.Fatalf("I1(%s): FYI entry %s mutated Pick=%s, want nil", layer, card.id, fmtPickStable(e.Pick))
		}
		if dismissed {
			rt.Fatalf("I1(%s): FYI entry %s marked dismissed", layer, card.id)
		}
	case oraclePhaseOpen:
		if e.Pick != nil {
			rt.Fatalf("I1(%s): open card %s has unexpected Pick=%s", layer, card.id, fmtPickStable(e.Pick))
		}
		if dismissed {
			rt.Fatalf("I6(%s): open card %s marked dismissed", layer, card.id)
		}
	case oraclePhasePicked:
		if e.Pick == nil || e.Pick.State != "picked" {
			rt.Fatalf("I1(%s): picked card %s Pick=%s, want state=picked text=%q", layer, card.id, fmtPickStable(e.Pick), card.pickedText)
		}
		if e.Pick.Text != card.pickedText {
			rt.Fatalf("I1(%s): picked card %s Pick.Text=%q mutated, want immutable %q", layer, card.id, e.Pick.Text, card.pickedText)
		}
		if dismissed {
			rt.Fatalf("I1(%s): picked card %s must not be marked dismissed", layer, card.id)
		}
	case oraclePhaseCustom:
		if e.Pick == nil || e.Pick.State != "custom" {
			rt.Fatalf("I1(%s): custom-settled card %s Pick=%s, want state=custom text=%q", layer, card.id, fmtPickStable(e.Pick), card.pickedText)
		}
		if e.Pick.Text != card.pickedText {
			rt.Fatalf("I1(%s): custom-settled card %s Pick.Text=%q mutated, want immutable %q", layer, card.id, e.Pick.Text, card.pickedText)
		}
		if !dismissed {
			rt.Fatalf("I6(%s): custom-settled card %s missing Dismissed flag", layer, card.id)
		}
	case oraclePhaseDismissed:
		if e.Pick == nil || e.Pick.State != "dismissed" {
			rt.Fatalf("I1(%s): dismissed card %s Pick=%s, want state=dismissed", layer, card.id, fmtPickStable(e.Pick))
		}
		if !dismissed {
			rt.Fatalf("I6(%s): dismissed card %s missing Dismissed flag", layer, card.id)
		}
	case oraclePhaseSuperseded:
		if e.Pick == nil || e.Pick.State != PickStateSuperseded {
			rt.Fatalf("I1(%s): superseded card %s Pick=%s, want state=superseded by=%s", layer, card.id, fmtPickStable(e.Pick), card.supersededBy)
		}
		if e.Pick.By != card.supersededBy {
			rt.Fatalf("I1(%s): superseded card %s Pick.By=%q, want %q", layer, card.id, e.Pick.By, card.supersededBy)
		}
		if e.Pick.By == card.id {
			rt.Fatalf("I1(%s): superseded card %s points to itself", layer, card.id)
		}
		if !dismissed {
			rt.Fatalf("I6(%s): superseded card %s missing Dismissed flag", layer, card.id)
		}
	}
}

// Check runs BEFORE the first action and AFTER EVERY SINGLE ACTION, enforcing
// invariants I1 through I6 across in-memory state and SQLite approval_tokens.
func (sm *approvalCardSM) Check(rt *rapid.T) {
	sm.stats.checkCalls.Add(1)
	now := time.Now()

	sm.sp.mu.Lock()
	// Snapshot everything under sp.mu so assertions stay race-free.
	entriesByID := make(map[string]*Entry, len(sm.sp.st.Entries))
	for _, e := range sm.sp.st.Entries {
		if e != nil && e.ID != "" {
			entriesByID[e.ID] = cloneEntry(e)
		}
	}
	trackedPending := slices.Clone(sm.sp.st.PendingIDs)
	dismissedMap := make(map[string]bool, len(sm.sp.st.Dismissed))
	for k, v := range sm.sp.st.Dismissed {
		dismissedMap[k] = v
	}
	mainPendingItems := sm.sp.pendingForThreadLocked(mainThread, now)
	sidePendingItems := sm.sp.pendingForThreadLocked(rapidSideThread, now)
	sm.sp.ensureApprovalTokensLoadedLocked()
	memTokens := make(map[string]approvalToken, len(sm.sp.approvalTokens))
	for tok, rec := range sm.sp.approvalTokens {
		if rec != nil {
			memTokens[tok] = *rec
		}
	}
	sm.sp.mu.Unlock()

	// I1: Entry terminal monotonicity & per-card state accuracy.
	for _, card := range sm.cards {
		e := entriesByID[card.id]
		if e == nil {
			rt.Fatalf("I6: tracked entry %s missing from sp.st.Entries", card.id)
		}
		sm.assertEntryMatchesOracle(rt, "mem", card, e, dismissedMap[card.id])
	}

	// I6: PendingIDs uniqueness and exact set equality with Oracle open cards.
	seenTracked := map[string]bool{}
	for _, id := range trackedPending {
		if seenTracked[id] {
			rt.Fatalf("I6: duplicate entry %s in sp.st.PendingIDs: %v", id, trackedPending)
		}
		seenTracked[id] = true
		if c, ok := sm.byID[id]; !ok || c.phase != oraclePhaseOpen {
			rt.Fatalf("I1/I6: non-open entry %s leaked in sp.st.PendingIDs (oracle=%+v)", id, c)
		}
	}
	wantAllOpen := sm.oracleAllOpenIDs()
	gotTrackedSorted := slices.Clone(trackedPending)
	sort.Strings(gotTrackedSorted)
	sort.Strings(wantAllOpen)
	if !slices.Equal(gotTrackedSorted, wantAllOpen) {
		rt.Fatalf("I6: sp.st.PendingIDs=%v != oracle open=%v", gotTrackedSorted, wantAllOpen)
	}

	// I6: pendingForThreadLocked exact set & count equality per thread.
	for _, tc := range []struct {
		thread string
		items  []PendingItem
	}{
		{mainThread, mainPendingItems},
		{rapidSideThread, sidePendingItems},
	} {
		gotIDs := make([]string, 0, len(tc.items))
		for _, p := range tc.items {
			gotIDs = append(gotIDs, p.ID)
		}
		wantIDs := sm.oracleOpenIDsForThread(tc.thread)
		sort.Strings(gotIDs)
		sort.Strings(wantIDs)
		if !slices.Equal(gotIDs, wantIDs) {
			rt.Fatalf("I6: pendingForThread(%s)=%v != oracle open=%v", tc.thread, gotIDs, wantIDs)
		}
	}

	// I2, I3, I4, I5, I6: Approval token status 100% consistent across Oracle,
	// in-memory map, and SQLite approval_tokens table.
	// Note: omit random crypto/rand token hex from Fatalf messages so rapid's
	// shrinker sees identical failure signatures on deterministic replays.
	wantActiveCount := 0
	for _, card := range sm.cards {
		if !card.hasToken {
			continue
		}
		if card.consumeCount > 1 {
			rt.Fatalf("I3: card %s consumeCount=%d > 1", card.id, card.consumeCount)
		}
		if card.tokenStatus == approvalStatusActive {
			wantActiveCount++
		}
		memRec, ok := memTokens[card.token]
		if !ok {
			rt.Fatalf("I6: card %s token missing from in-memory approvalTokens", card.id)
		}
		if memRec.Status != card.tokenStatus {
			rt.Fatalf("I2/I4/I5(mem): card %s (kind=%s phase=%s) token status=%q, want %q",
				card.id, card.kind, card.phase, memRec.Status, card.tokenStatus)
		}
		row := sm.db.QueryRow(`SELECT `+approvalTokenSelectCols+` FROM approval_tokens WHERE token = ?`, card.token)
		dbRec, err := scanApprovalTokenRowErr(row)
		if err != nil {
			rt.Fatalf("I6(sqlite): read approval_tokens for card %s: %v", card.id, err)
		}
		if dbRec.Status != card.tokenStatus {
			rt.Fatalf("I2/I4/I5(sqlite): card %s (kind=%s phase=%s) token status=%q, want %q",
				card.id, card.kind, card.phase, dbRec.Status, card.tokenStatus)
		}
		if dbRec.Status != memRec.Status {
			rt.Fatalf("I6(mem-vs-sqlite): card %s token mem=%q != sqlite=%q", card.id, memRec.Status, dbRec.Status)
		}
	}

	// Count conservation on approval_tokens (no orphan or leaked tokens).
	memActiveCount := 0
	for tok, rec := range memTokens {
		if _, known := sm.byToken[tok]; !known {
			rt.Fatalf("I6: orphan token in memory approvalTokens (entry=%s status=%s)", rec.EntryID, rec.Status)
		}
		if rec.Status == approvalStatusActive {
			memActiveCount++
		}
	}
	if memActiveCount != wantActiveCount {
		rt.Fatalf("I6: in-memory active token count=%d != oracle=%d", memActiveCount, wantActiveCount)
	}

	var dbTotal, dbActive int
	if err := sm.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(CASE WHEN status = 'active' THEN 1 ELSE 0 END), 0) FROM approval_tokens`).Scan(&dbTotal, &dbActive); err != nil {
		rt.Fatalf("I6: count approval_tokens in SQLite: %v", err)
	}
	if dbTotal != len(sm.byToken) || dbActive != wantActiveCount {
		rt.Fatalf("I6: SQLite approval_tokens total=%d active=%d, want total=%d active=%d",
			dbTotal, dbActive, len(sm.byToken), wantActiveCount)
	}

	// Cross-check GET /api/super/pins pending view periodically.
	if sm.steps > 0 && sm.steps%5 == 0 {
		code, raw := sm.doJSON(rt, http.MethodGet, "/api/super/pins", nil)
		if code != http.StatusOK {
			rt.Fatalf("I6: GET /api/super/pins HTTP %d %s", code, raw)
		}
		var view superPinsView
		if err := json.Unmarshal(raw, &view); err != nil {
			rt.Fatalf("I6: decode /api/super/pins: %v", err)
		}
		gotPins := make([]string, 0, len(view.Pending))
		for _, p := range view.Pending {
			gotPins = append(gotPins, p.ID)
		}
		wantMain := sm.oracleOpenIDsForThread(mainThread)
		sort.Strings(gotPins)
		sort.Strings(wantMain)
		if !slices.Equal(gotPins, wantMain) {
			rt.Fatalf("I6: GET /api/super/pins pending=%v != oracle=%v", gotPins, wantMain)
		}
	}
}

func configureDefaultRapidChecks(t *testing.T) {
	t.Helper()
	explicit := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "rapid.checks" {
			explicit = true
		}
	})
	if explicit {
		return
	}
	if _, envSet := os.LookupEnv("RAPID_CHECKS"); envSet {
		return
	}
	f := flag.Lookup("rapid.checks")
	if f == nil {
		return
	}
	prev := f.Value.String()
	want := "30"
	if testing.Short() {
		want = "15"
	}
	if err := f.Value.Set(want); err != nil {
		t.Fatalf("set default rapid.checks=%s: %v", want, err)
	}
	t.Cleanup(func() {
		_ = f.Value.Set(prev)
	})
}

func TestApprovalCardStateMachineRapid(t *testing.T) {
	configureDefaultRapidChecks(t)
	t.Parallel()
	tplDB := buildRapidTemplateDB(t)
	stats := newApprovalCardSMStats()
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		parts := make([]string, 0, len(stats.actionCounts))
		for k, v := range stats.actionCounts {
			parts = append(parts, fmt.Sprintf("%s=%d", k, v.Load()))
		}
		sort.Strings(parts)
		t.Logf("rapid summary: checks=%d steps=%d invariant_checks=%d elapsed=%s actions=[%s]",
			stats.checks.Load(), stats.steps.Load(), stats.checkCalls.Load(), elapsed.Round(time.Millisecond), strings.Join(parts, " "))
	}()

	rapid.Check(t, func(rt *rapid.T) {
		stats.checks.Add(1)
		sm, err := newApprovalCardSM(tplDB, stats)
		if err != nil {
			rt.Fatalf("init approvalCardSM: %v", err)
		}
		defer sm.close()

		rt.Repeat(rapid.StateMachineActions(sm))
		// Final persistence verification at the end of every trace.
		sm.verifySQLiteReload(rt)
	})
}

// TestApprovalCardStateMachineRegressions locks in deterministic regressions for
// all 4 outbound approval/pending card state-machine defects and the 4-step
// approval-token bypass chain uncovered by rapid state-machine testing.
func TestApprovalCardStateMachineRegressions(t *testing.T) {
	t.Parallel()

	newEnv := func(t *testing.T) (*Super, *sql.DB, func(string, string, any) (int, []byte)) {
		t.Helper()
		dir := t.TempDir()
		db, err := openDB(filepath.Join(dir, "herd.db"))
		if err != nil {
			t.Fatalf("openDB: %v", err)
		}
		t.Cleanup(func() { _ = db.Close() })
		st, err := loadState(db, dir)
		if err != nil {
			t.Fatalf("loadState: %v", err)
		}
		const tok = "regression-owner-tok"
		srv := &Server{token: tok, home: dir, web: fstest.MapFS{}}
		sp := &Super{s: srv, db: db, dir: dir, st: st, subs: map[chan struct{}]bool{}}
		srv.sup = sp
		t.Cleanup(sp.stopRouterDebounceTimer)
		mux := http.NewServeMux()
		srv.superRoutes(mux)
		call := func(method, path string, payload any) (int, []byte) {
			t.Helper()
			var body *bytes.Reader
			if payload != nil {
				raw, err := json.Marshal(payload)
				if err != nil {
					t.Fatalf("marshal %s %s: %v", method, path, err)
				}
				body = bytes.NewReader(raw)
			} else {
				body = bytes.NewReader(nil)
			}
			req := httptest.NewRequest(method, path, body)
			req.Header.Set("Authorization", "Bearer "+tok)
			if payload != nil {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			return rec.Code, rec.Body.Bytes()
		}
		return sp, db, call
	}

	mustPostReply := func(t *testing.T, call func(string, string, any) (int, []byte), payload map[string]any) string {
		t.Helper()
		code, raw := call(http.MethodPost, "/api/super/reply", payload)
		if code != http.StatusOK {
			t.Fatalf("POST /api/super/reply failed: HTTP %d %s", code, raw)
		}
		var out struct {
			OK    bool   `json:"ok"`
			Entry string `json:"entry"`
		}
		if err := json.Unmarshal(raw, &out); err != nil || !out.OK || out.Entry == "" {
			t.Fatalf("decode reply response: err=%v body=%s", err, raw)
		}
		return out.Entry
	}

	assertTokenStatus := func(t *testing.T, sp *Super, db *sql.DB, entryID, wantStatus string) string {
		t.Helper()
		memRec, ok := sp.approvalStatusForEntry(entryID)
		if !ok || memRec.Token == "" {
			t.Fatalf("entry %s missing approval token", entryID)
		}
		if memRec.Status != wantStatus {
			t.Fatalf("entry %s mem token status=%q, want %q", entryID, memRec.Status, wantStatus)
		}
		row := db.QueryRow(`SELECT `+approvalTokenSelectCols+` FROM approval_tokens WHERE token = ?`, memRec.Token)
		dbRec, err := scanApprovalTokenRowErr(row)
		if err != nil {
			t.Fatalf("entry %s sqlite approval_tokens lookup: %v", entryID, err)
		}
		if dbRec.Status != wantStatus {
			t.Fatalf("entry %s sqlite token status=%q, want %q", entryID, dbRec.Status, wantStatus)
		}
		return memRec.Token
	}

	t.Run("bug1_silent_pick_terminal_guard_rejects_resolved_cards_and_keeps_receded_and_dedup", func(t *testing.T) {
		t.Parallel()
		sp, db, call := newEnv(t)

		// (a) Dismissed card rejects silent pick with 409, zero trigger, token stays revoked.
		dismissedID := mustPostReply(t, call, map[string]any{
			"text":            "Draft A ready to send?",
			"options":         []string{"Confirm send", "Cancel"},
			"approval_action": approvalActionFeishuReply,
			"approval_target": "chat:a",
		})
		if code, raw := call(http.MethodPost, "/api/super/dismiss", map[string]any{"id": dismissedID}); code != http.StatusOK {
			t.Fatalf("dismiss A: HTTP %d %s", code, raw)
		}
		assertTokenStatus(t, sp, db, dismissedID, approvalStatusRevoked)
		sp.mu.Lock()
		trigBefore := len(sp.st.Triggers)
		sp.mu.Unlock()
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   dismissedID,
			"pick": true,
			"text": "Confirm send",
		}); code != http.StatusConflict || !strings.Contains(string(raw), `"code":"card_already_resolved"`) {
			t.Fatalf("silent pick on dismissed card: HTTP %d %s, want 409 card_already_resolved", code, raw)
		}
		sp.mu.Lock()
		eA := cloneEntry(sp.findEntryLocked(dismissedID))
		trigAfter := len(sp.st.Triggers)
		sp.mu.Unlock()
		if eA.Pick == nil || eA.Pick.State != "dismissed" {
			t.Fatalf("dismissed card Pick mutated: %+v", eA.Pick)
		}
		if trigAfter != trigBefore {
			t.Fatalf("dismissed card silent pick dispatched %d extra triggers", trigAfter-trigBefore)
		}
		assertTokenStatus(t, sp, db, dismissedID, approvalStatusRevoked)

		// (b) Superseded card rejects silent pick with 409.
		oldID := mustPostReply(t, call, map[string]any{
			"text":            "Draft B v1?",
			"options":         []string{"Confirm send", "Cancel"},
			"approval_action": approvalActionPeerSend,
			"approval_target": "peer:b",
		})
		newID := mustPostReply(t, call, map[string]any{
			"text":            "Draft B v2?",
			"options":         []string{"Confirm send", "Cancel"},
			"supersedes":      []string{oldID},
			"approval_action": approvalActionPeerSend,
			"approval_target": "peer:b",
		})
		sp.mu.Lock()
		trigBefore = len(sp.st.Triggers)
		sp.mu.Unlock()
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   oldID,
			"pick": true,
			"text": "Confirm send",
		}); code != http.StatusConflict {
			t.Fatalf("silent pick on superseded card: HTTP %d %s, want 409", code, raw)
		}
		sp.mu.Lock()
		eOld := cloneEntry(sp.findEntryLocked(oldID))
		trigAfter = len(sp.st.Triggers)
		sp.mu.Unlock()
		if eOld.Pick == nil || eOld.Pick.State != PickStateSuperseded || eOld.Pick.By != newID {
			t.Fatalf("superseded card Pick mutated: %+v", eOld.Pick)
		}
		if trigAfter != trigBefore {
			t.Fatalf("superseded card silent pick dispatched %d extra triggers", trigAfter-trigBefore)
		}
		assertTokenStatus(t, sp, db, oldID, approvalStatusRevoked)
		assertTokenStatus(t, sp, db, newID, approvalStatusPending)

		// (c) Already-picked card rejects second pick with 409 (both decline->approve
		// and approve->decline), while exact client_msg_id retry still returns 200 duplicate.
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":            newID,
			"pick":          true,
			"text":          "Cancel",
			"client_msg_id": "pick-cancel-1",
		}); code != http.StatusOK {
			t.Fatalf("first pick Cancel: HTTP %d %s", code, raw)
		}
		assertTokenStatus(t, sp, db, newID, approvalStatusRevoked)
		// Legitimate same client_msg_id retry stays idempotent 200.
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":            newID,
			"pick":          true,
			"text":          "Cancel",
			"client_msg_id": "pick-cancel-1",
		}); code != http.StatusOK || !strings.Contains(string(raw), `"duplicate":true`) {
			t.Fatalf("client_msg_id retry: HTTP %d %s, want 200 duplicate:true", code, raw)
		}
		sp.mu.Lock()
		trigBefore = len(sp.st.Triggers)
		sp.mu.Unlock()
		// Different pick on already-picked card MUST return 409 without overwriting Pick.
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   newID,
			"pick": true,
			"text": "Confirm send",
		}); code != http.StatusConflict {
			t.Fatalf("second pick on already-picked card: HTTP %d %s, want 409", code, raw)
		}
		sp.mu.Lock()
		eNew := cloneEntry(sp.findEntryLocked(newID))
		trigAfter = len(sp.st.Triggers)
		sp.mu.Unlock()
		if eNew.Pick == nil || eNew.Pick.State != "picked" || eNew.Pick.Text != "Cancel" {
			t.Fatalf("picked card overwritten: %+v", eNew.Pick)
		}
		if trigAfter != trigBefore {
			t.Fatalf("second pick dispatched %d extra triggers", trigAfter-trigBefore)
		}
		assertTokenStatus(t, sp, db, newID, approvalStatusRevoked)

		// Approve first, then attempt to overwrite with Cancel -> 409, token stays active (I5).
		approvedID := mustPostReply(t, call, map[string]any{
			"text":            "Draft C ready?",
			"options":         []string{"Confirm send", "Cancel"},
			"approval_action": approvalActionForgeComment,
			"approval_target": "pr:42",
		})
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   approvedID,
			"pick": true,
			"text": "Confirm send",
		}); code != http.StatusOK {
			t.Fatalf("approve C: HTTP %d %s", code, raw)
		}
		assertTokenStatus(t, sp, db, approvedID, approvalStatusActive)
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   approvedID,
			"pick": true,
			"text": "Cancel",
		}); code != http.StatusConflict {
			t.Fatalf("re-pick Cancel on active card: HTTP %d %s, want 409", code, raw)
		}
		assertTokenStatus(t, sp, db, approvedID, approvalStatusActive)

		// (d) Receded (non-terminal) card MUST still accept late silent pick and activate token.
		recededID := mustPostReply(t, call, map[string]any{
			"text":            "Draft D ready?",
			"options":         []string{"Confirm send", "Cancel"},
			"approval_action": approvalActionFeishuReply,
			"approval_target": "chat:d",
		})
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"text": "quick unrelated note",
		}); code != http.StatusOK {
			t.Fatalf("unquoted note to recede D: HTTP %d %s", code, raw)
		}
		sp.mu.Lock()
		eRec := cloneEntry(sp.findEntryLocked(recededID))
		sp.mu.Unlock()
		if eRec.Pick == nil || eRec.Pick.State != PickStateReceded {
			t.Fatalf("expected D receded, got %+v", eRec.Pick)
		}
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   recededID,
			"pick": true,
			"text": "Confirm send",
		}); code != http.StatusOK {
			t.Fatalf("late pick on receded card: HTTP %d %s, want 200", code, raw)
		}
		assertTokenStatus(t, sp, db, recededID, approvalStatusActive)
	})

	t.Run("bug2_quoted_text_reply_revokes_token_and_blocks_4step_bypass_chain", func(t *testing.T) {
		t.Parallel()
		sp, db, call := newEnv(t)

		payloadSHA := testSHA256Hex("outbound-draft-body")
		// Step 1: Create scoped approval card (token = pending).
		cardID := mustPostReply(t, call, map[string]any{
			"text":                    "Approve sending draft?",
			"options":                 []string{"Confirm send", "Cancel"},
			"approval_action":         approvalActionFeishuReply,
			"approval_target":         "chat:bypass",
			"approval_payload_sha256": payloadSHA,
		})
		tok := assertTokenStatus(t, sp, db, cardID, approvalStatusPending)

		// Step 2: Human closes card via quoted plain-text reply (pick: false).
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   cardID,
			"pick": false,
			"text": "Hold off, revise the numbers first",
		}); code != http.StatusOK {
			t.Fatalf("quoted reply: HTTP %d %s", code, raw)
		}
		// Token MUST immediately transition to revoked in both memory and SQLite.
		assertTokenStatus(t, sp, db, cardID, approvalStatusRevoked)
		sp.mu.Lock()
		eAfterQuote := cloneEntry(sp.findEntryLocked(cardID))
		isDismissed := sp.st.Dismissed[cardID]
		trigBefore := len(sp.st.Triggers)
		sp.mu.Unlock()
		if eAfterQuote.Pick == nil || eAfterQuote.Pick.State != "custom" || !isDismissed {
			t.Fatalf("card after quoted reply: Pick=%+v dismissed=%v", eAfterQuote.Pick, isDismissed)
		}

		// Step 3: Replayed silent pick against the custom-closed card MUST be rejected (409).
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   cardID,
			"pick": true,
			"text": "Confirm send",
		}); code != http.StatusConflict {
			t.Fatalf("bypass step 3 silent pick: HTTP %d %s, want 409", code, raw)
		}
		sp.mu.Lock()
		trigAfter := len(sp.st.Triggers)
		sp.mu.Unlock()
		if trigAfter != trigBefore {
			t.Fatalf("bypass step 3 dispatched %d extra triggers", trigAfter-trigBefore)
		}
		assertTokenStatus(t, sp, db, cardID, approvalStatusRevoked)

		// Step 4: Consuming the token via strict API AND legacy path MUST fail.
		if code, raw := call(http.MethodPost, "/api/super/approvals/consume", map[string]any{
			"token":          tok,
			"action":         approvalActionFeishuReply,
			"target":         "chat:bypass",
			"payload_sha256": payloadSHA,
		}); code != http.StatusForbidden {
			t.Fatalf("bypass step 4 strict consume: HTTP %d %s, want 403", code, raw)
		}
		if err := sp.consumeApprovalToken(tok, approvalActionFeishuReply, "chat:bypass"); err == nil {
			t.Fatal("bypass step 4 legacy consumeApprovalToken unexpectedly succeeded")
		}

		// Reload from SQLite and verify durability.
		sp.flush()
		reloaded, err := loadState(db, sp.dir)
		if err != nil {
			t.Fatalf("loadState: %v", err)
		}
		if !reloaded.Dismissed[cardID] || slices.Contains(reloaded.PendingIDs, cardID) {
			t.Fatalf("reloaded state mismatch: dismissed=%v pending=%v", reloaded.Dismissed[cardID], reloaded.PendingIDs)
		}
		dbEntry := loadEntryByID(db, cardID)
		if dbEntry == nil || dbEntry.Pick == nil || dbEntry.Pick.State != "custom" {
			t.Fatalf("reloaded entry Pick=%+v, want custom", dbEntry)
		}

		// Also verify quoting a receded approval card (receded -> custom) revokes its pending token.
		recededID := mustPostReply(t, call, map[string]any{
			"text":            "Approve receded draft?",
			"options":         []string{"Confirm receded", "Cancel receded"},
			"approval_action": approvalActionFeishuReply,
			"approval_target": "chat:receded-quote",
		})
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"text": "side remark to recede card",
		}); code != http.StatusOK {
			t.Fatalf("recede card: HTTP %d %s", code, raw)
		}
		assertTokenStatus(t, sp, db, recededID, approvalStatusPending)
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   recededID,
			"pick": false,
			"text": "Do not send, cancel via text",
		}); code != http.StatusOK {
			t.Fatalf("quote receded card: HTTP %d %s", code, raw)
		}
		assertTokenStatus(t, sp, db, recededID, approvalStatusRevoked)
	})

	t.Run("bug3_reply_chain_ancestor_closure_revokes_approvals_and_persists_pick", func(t *testing.T) {
		t.Parallel()
		sp, db, call := newEnv(t)

		// (a) Single named-topic ancestor approval card closed via descendant FYI quote:
		//   namedApv (topic: release-note) <- namedNote (FYI, re=namedApv) <- human reply
		namedApvID := mustPostReply(t, call, map[string]any{
			"text":            "Approve sending release note?",
			"topic":           "release-note",
			"options":         []string{"Confirm release", "Cancel release"},
			"approval_action": approvalActionFeishuReply,
			"approval_target": "chat:release",
		})
		namedNoteID := mustPostReply(t, call, map[string]any{
			"text":  "Extra context about the release note.",
			"topic": "release-note",
			"re":    namedApvID,
		})
		namedTok := assertTokenStatus(t, sp, db, namedApvID, approvalStatusPending)

		namedReplyText := "Hold release note until tomorrow"
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   namedNoteID,
			"pick": false,
			"text": namedReplyText,
		}); code != http.StatusOK {
			t.Fatalf("reply quoting namedNoteID: HTTP %d %s", code, raw)
		}
		assertTokenStatus(t, sp, db, namedApvID, approvalStatusRevoked)
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   namedApvID,
			"pick": true,
			"text": "Confirm release",
		}); code != http.StatusConflict {
			t.Fatalf("silent pick on named chain-closed card: HTTP %d %s, want 409", code, raw)
		}
		if code, raw := call(http.MethodPost, "/api/super/approvals/consume", map[string]any{
			"token":  namedTok,
			"action": approvalActionFeishuReply,
			"target": "chat:release",
		}); code != http.StatusForbidden {
			t.Fatalf("consume named chain-closed token: HTTP %d %s, want 403", code, raw)
		}

		// (b) Multi-ancestor chain (untagged so both stay open until the reply):
		//   grandApv (approval) <- midApv (approval, re=grandApv) <- noteFYI (FYI, re=midApv) <- human reply
		grandID := mustPostReply(t, call, map[string]any{
			"text":            "Step 1: approve sending summary?",
			"options":         []string{"Confirm summary", "Cancel summary"},
			"approval_action": approvalActionFeishuReply,
			"approval_target": "chat:grand",
		})
		midID := mustPostReply(t, call, map[string]any{
			"text":            "Step 2: approve posting comment?",
			"re":              grandID,
			"options":         []string{"Confirm comment", "Cancel comment"},
			"approval_action": approvalActionForgeComment,
			"approval_target": "pr:mid",
		})
		noteID := mustPostReply(t, call, map[string]any{
			"text": "Extra context about both drafts.",
			"re":   midID,
		})
		// (c) Conflicting-topic ancestor card must stay open & pending.
		otherTopicID := mustPostReply(t, call, map[string]any{
			"text":            "Unrelated topic approval?",
			"topic":           "billing",
			"options":         []string{"Approve billing", "Cancel billing"},
			"approval_action": approvalActionPeerSend,
			"approval_target": "peer:billing",
		})
		conflictNoteID := mustPostReply(t, call, map[string]any{
			"text":  "Note on different topic referencing billing",
			"topic": "release-note",
			"re":    otherTopicID,
		})

		grandTok := assertTokenStatus(t, sp, db, grandID, approvalStatusPending)
		midTok := assertTokenStatus(t, sp, db, midID, approvalStatusPending)
		assertTokenStatus(t, sp, db, otherTopicID, approvalStatusPending)

		// Human replies quoting noteID -> closes both ancestor approval cards & revokes both tokens.
		replyText := "Wait until tomorrow, do not send yet"
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   noteID,
			"pick": false,
			"text": replyText,
		}); code != http.StatusOK {
			t.Fatalf("reply quoting noteID: HTTP %d %s", code, raw)
		}

		for _, tc := range []struct {
			id, tok, action, target string
		}{
			{grandID, grandTok, approvalActionFeishuReply, "chat:grand"},
			{midID, midTok, approvalActionForgeComment, "pr:mid"},
		} {
			assertTokenStatus(t, sp, db, tc.id, approvalStatusRevoked)
			sp.mu.Lock()
			e := cloneEntry(sp.findEntryLocked(tc.id))
			dismissed := sp.st.Dismissed[tc.id]
			inPending := slices.Contains(sp.st.PendingIDs, tc.id)
			sp.mu.Unlock()
			if !dismissed || inPending {
				t.Fatalf("ancestor %s: dismissed=%v inPending=%v, want true/false", tc.id, dismissed, inPending)
			}
			if e.Pick == nil || e.Pick.State != "custom" || e.Pick.Text != replyText {
				t.Fatalf("ancestor %s Pick=%+v, want custom %q", tc.id, e.Pick, replyText)
			}
			// Silent pick against chain-closed ancestor MUST return 409.
			if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
				"re":   tc.id,
				"pick": true,
				"text": e.Options[0],
			}); code != http.StatusConflict {
				t.Fatalf("silent pick on chain-closed %s: HTTP %d %s, want 409", tc.id, code, raw)
			}
			// Token consume MUST fail.
			if code, raw := call(http.MethodPost, "/api/super/approvals/consume", map[string]any{
				"token":  tc.tok,
				"action": tc.action,
				"target": tc.target,
			}); code != http.StatusForbidden {
				t.Fatalf("consume on chain-closed %s: HTTP %d %s, want 403", tc.id, code, raw)
			}
		}

		// SQLite reload confirms Pick, Dismissed, PendingIDs, and revoked tokens persist.
		sp.flush()
		reloaded, err := loadState(db, sp.dir)
		if err != nil {
			t.Fatalf("loadState: %v", err)
		}
		for _, tc := range []struct {
			id, wantText string
		}{
			{namedApvID, namedReplyText},
			{grandID, replyText},
			{midID, replyText},
		} {
			if !reloaded.Dismissed[tc.id] || slices.Contains(reloaded.PendingIDs, tc.id) {
				t.Fatalf("reloaded ancestor %s state invalid: dismissed=%v pending=%v", tc.id, reloaded.Dismissed[tc.id], reloaded.PendingIDs)
			}
			dbE := loadEntryByID(db, tc.id)
			if dbE == nil || dbE.Pick == nil || dbE.Pick.State != "custom" || dbE.Pick.Text != tc.wantText {
				t.Fatalf("reloaded ancestor %s Pick=%+v, want custom %q", tc.id, dbE, tc.wantText)
			}
		}

		// Conflicting-topic reply along conflictNoteID must NOT close otherTopicID or revoke its token.
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":    conflictNoteID,
			"topic": "release-note",
			"text":  "release-note only comment",
		}); code != http.StatusOK {
			t.Fatalf("conflicting-topic reply: HTTP %d %s", code, raw)
		}
		assertTokenStatus(t, sp, db, otherTopicID, approvalStatusPending)
	})

	t.Run("bug4_dismiss_and_dismiss_all_skip_picked_cards_and_preserve_i5", func(t *testing.T) {
		t.Parallel()
		sp, db, call := newEnv(t)

		// Wire fake outbound adapter to assert zero duplicate SyncResolved on picked cards.
		sec, err := openSecretStore(sp.dir)
		if err != nil {
			t.Fatalf("openSecretStore: %v", err)
		}
		mgr := newIntegrationManager(sp, db, sec)
		adapter := &fakeSyncResolvedAdapter{kind: feishuKind, ch: make(chan fakeSyncResolvedCall, 8)}
		mgr.Register(adapter)
		sp.mu.Lock()
		sp.integrations = mgr
		sp.mu.Unlock()

		pickedID := mustPostReply(t, call, map[string]any{
			"text":            "Send external reply A?",
			"options":         []string{"Confirm send A", "Cancel A"},
			"approval_action": approvalActionFeishuReply,
			"approval_target": "chat:picked",
		})
		openID := mustPostReply(t, call, map[string]any{
			"text":            "Send external reply B?",
			"options":         []string{"Confirm send B", "Cancel B"},
			"approval_action": approvalActionFeishuReply,
			"approval_target": "chat:open",
		})
		for i, id := range []string{pickedID, openID} {
			if err := saveIntegrationMessage(db, IntegrationMessage{
				EntryID:    id,
				Kind:       feishuKind,
				ChatID:     "oc_bug4",
				ExternalID: fmt.Sprintf("om_bug4_%d", i),
				CreatedAt:  time.Now().Unix(),
			}); err != nil {
				t.Fatalf("saveIntegrationMessage: %v", err)
			}
		}

		// Human picks Confirm send A on pickedID -> activates token.
		if code, raw := call(http.MethodPost, "/api/super/say", map[string]any{
			"re":   pickedID,
			"pick": true,
			"text": "Confirm send A",
		}); code != http.StatusOK {
			t.Fatalf("pick pickedID: HTTP %d %s", code, raw)
		}
		// Drain the single legitimate SyncResolved from the pick itself.
		select {
		case got := <-adapter.ch:
			if got.receipt.ExternalID != "om_bug4_0" {
				t.Fatalf("unexpected initial SyncResolved receipt: %+v", got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for initial SyncResolved on pick")
		}
		pickedTok := assertTokenStatus(t, sp, db, pickedID, approvalStatusActive)

		// Attach a surfaced dream skill suggestion bound to pickedID (sentinel) to
		// prove Dismiss/DismissAll do NOT invoke resolveDreamSkillsForEntryLocked on
		// already-picked cards.
		sp.mu.Lock()
		store := sp.loadDreamSkillStoreLocked()
		store.Items = append(store.Items, DreamSkillSuggestion{
			Key:           "fix:sentinel-picked",
			Status:        dreamSkillStatusSurfaced,
			SurfacedEntry: pickedID,
		})
		sp.saveDreamSkillStoreLocked(store)
		sp.mu.Unlock()

		// 1) Explicit single Dismiss on already-picked card must be a complete no-op.
		if code, raw := call(http.MethodPost, "/api/super/dismiss", map[string]any{"id": pickedID}); code != http.StatusOK {
			t.Fatalf("dismiss pickedID: HTTP %d %s", code, raw)
		}
		sp.mu.Lock()
		if sp.st.Dismissed[pickedID] {
			sp.mu.Unlock()
			t.Fatal("Dismiss marked already-picked card Dismissed=true")
		}
		if e := sp.findEntryLocked(pickedID); e == nil || e.Pick == nil || e.Pick.State != "picked" {
			sp.mu.Unlock()
			t.Fatalf("Dismiss mutated picked card Pick: %+v", e)
		}
		if it := sp.loadDreamSkillStoreLocked().Items[0]; it.Status != dreamSkillStatusSurfaced {
			sp.mu.Unlock()
			t.Fatalf("Dismiss unexpectedly triggered resolveDreamSkillsForEntryLocked on picked card: %+v", it)
		}
		sp.mu.Unlock()
		assertTokenStatus(t, sp, db, pickedID, approvalStatusActive)

		// 2) Explicit DismissAll hitting [pickedID, openID] must ONLY dismiss openID.
		code, raw := call(http.MethodPost, "/api/super/dismiss-all", map[string]any{
			"thread": mainThread,
			"ids":    []string{pickedID, openID},
		})
		if code != http.StatusOK {
			t.Fatalf("dismiss-all mixed: HTTP %d %s", code, raw)
		}
		var batchResp struct {
			OK        bool     `json:"ok"`
			Dismissed []string `json:"dismissed"`
			Count     int      `json:"count"`
		}
		if err := json.Unmarshal(raw, &batchResp); err != nil {
			t.Fatalf("decode dismiss-all: %v", err)
		}
		if !batchResp.OK || batchResp.Count != 1 || !slices.Equal(batchResp.Dismissed, []string{openID}) {
			t.Fatalf("dismiss-all([picked, open]) = %+v, want count=1 dismissed=[%s]", batchResp, openID)
		}
		// Only openID should receive SyncResolved.
		select {
		case got := <-adapter.ch:
			if got.receipt.ExternalID != "om_bug4_1" {
				t.Fatalf("unexpected SyncResolved external ID=%q, want om_bug4_1", got.receipt.ExternalID)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for SyncResolved on openID")
		}

		// 3) Explicit DismissAll hitting ONLY [pickedID] must return count=0, empty dismissed.
		code2, raw2 := call(http.MethodPost, "/api/super/dismiss-all", map[string]any{
			"thread": mainThread,
			"ids":    []string{pickedID},
		})
		if code2 != http.StatusOK {
			t.Fatalf("dismiss-all picked only: HTTP %d %s", code2, raw2)
		}
		var batchResp2 struct {
			OK        bool     `json:"ok"`
			Dismissed []string `json:"dismissed"`
			Count     int      `json:"count"`
		}
		if err := json.Unmarshal(raw2, &batchResp2); err != nil {
			t.Fatalf("decode dismiss-all 2: %v", err)
		}
		if !batchResp2.OK || batchResp2.Count != 0 || len(batchResp2.Dismissed) != 0 {
			t.Fatalf("dismiss-all([picked]) = %+v, want count=0 dismissed=[]", batchResp2)
		}

		// Confirm zero stray SyncResolved arrived for pickedID and sentinel dream skill untouched.
		select {
		case extra := <-adapter.ch:
			t.Fatalf("unexpected duplicate SyncResolved for picked card: %+v", extra)
		case <-time.After(100 * time.Millisecond):
		}
		sp.mu.Lock()
		if sp.st.Dismissed[pickedID] {
			sp.mu.Unlock()
			t.Fatal("DismissAll marked already-picked card Dismissed=true")
		}
		if it := sp.loadDreamSkillStoreLocked().Items[0]; it.Status != dreamSkillStatusSurfaced {
			sp.mu.Unlock()
			t.Fatalf("DismissAll unexpectedly triggered resolveDreamSkillsForEntryLocked on picked card: %+v", it)
		}
		sp.mu.Unlock()

		// I5: pickedID's active approval token remains consumable once and rejects replay.
		assertTokenStatus(t, sp, db, pickedID, approvalStatusActive)
		assertTokenStatus(t, sp, db, openID, approvalStatusRevoked)
		if code, raw := call(http.MethodPost, "/api/super/approvals/consume", map[string]any{
			"token":  pickedTok,
			"action": approvalActionFeishuReply,
			"target": "chat:picked",
		}); code != http.StatusOK {
			t.Fatalf("I5: consume active token after Dismiss/DismissAll failed: HTTP %d %s", code, raw)
		}
		assertTokenStatus(t, sp, db, pickedID, approvalStatusUsed)
		if code, raw := call(http.MethodPost, "/api/super/approvals/consume", map[string]any{
			"token":  pickedTok,
			"action": approvalActionFeishuReply,
			"target": "chat:picked",
		}); code != http.StatusConflict {
			t.Fatalf("I3: replay used token: HTTP %d %s, want 409", code, raw)
		}

		// Reload from SQLite and verify pickedID is still not Dismissed.
		sp.flush()
		reloaded, err := loadState(db, sp.dir)
		if err != nil {
			t.Fatalf("loadState: %v", err)
		}
		if reloaded.Dismissed[pickedID] {
			t.Fatal("SQLite reload has pickedID marked Dismissed=true")
		}
		if !reloaded.Dismissed[openID] {
			t.Fatal("SQLite reload missing openID Dismissed=true")
		}
	})
}
