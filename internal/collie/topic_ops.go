package collie

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	topicListPath        = "/api/super/topics"
	topicOrganizePath    = topicListPath + "/organize"
	defaultTopicLimit    = 50
	topicOrganizeTimeout = 10 * time.Second
)

type topicSummary struct {
	Topic   string     `json:"topic"`
	Entries int        `json:"entries"`
	Workers int        `json:"workers"`
	Timers  int        `json:"timers"`
	Pinned  bool       `json:"pinned"`
	LastAt  *time.Time `json:"last_at"`
}

type topicListResult struct {
	Topics []topicSummary `json:"topics"`
}

type topicOrganizeRequest struct {
	From    string   `json:"from,omitempty"`
	To      string   `json:"to"`
	Entries []string `json:"entries,omitempty"`
	Workers []string `json:"workers,omitempty"`
	Timers  []string `json:"timers,omitempty"`
	DryRun  bool     `json:"dry_run,omitempty"`
}

type topicOrganizeResult struct {
	From    string `json:"from,omitempty"`
	To      string `json:"to"`
	Entries int    `json:"entries"`
	Workers int    `json:"workers"`
	Timers  int    `json:"timers"`
	Pinned  bool   `json:"pinned"`
	DryRun  bool   `json:"dry_run"`
	Warning string `json:"warning,omitempty"`
}

func (req *topicOrganizeRequest) validate() error {
	hasIDs := len(req.Entries)+len(req.Workers)+len(req.Timers) > 0
	if (req.From != "") == hasIDs {
		return errors.New("specify either from or one or more entry, worker, or timer IDs")
	}
	if req.From != "" && strings.TrimSpace(req.From) == "" {
		return errors.New("from must be a non-empty topic")
	}
	rawTo := strings.TrimSpace(req.To)
	to, err := normalizeTopicInput(rawTo)
	if err != nil {
		return err
	}
	if to == "" {
		return errors.New("to must be a non-empty topic")
	}
	if req.From != "" && req.From == rawTo {
		// Preserve the no-op for historical titles that normalize differently.
		req.To = req.From
		return nil
	}
	if cleanPinnedTopicName(to) != to || strings.HasPrefix(topicDocID(to), "topic:thread:") {
		return errors.New("to uses a reserved topic prefix")
	}
	req.To = to
	for _, ids := range [][]string{req.Entries, req.Workers, req.Timers} {
		for i, id := range ids {
			ids[i] = strings.TrimSpace(id)
			if ids[i] == "" {
				return errors.New("entry, worker, and timer IDs must be non-empty")
			}
		}
	}
	return nil
}

func (s *Server) superTopicList(w http.ResponseWriter, r *http.Request) {
	limit := defaultTopicLimit
	if q := r.URL.Query(); q.Has("limit") {
		var err error
		limit, err = strconv.Atoi(q.Get("limit"))
		if err != nil || limit < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "limit must be a positive integer"})
			return
		}
	}
	topics, err := s.sup.listTopics(r.Context(), limit)
	if err != nil {
		log.Printf("list topics: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not list topics"})
		return
	}
	writeJSON(w, http.StatusOK, topicListResult{Topics: topics})
}

var errTopicTargetNotFound = errors.New("topic target not found")

func (s *Server) superTopicOrganize(w http.ResponseWriter, r *http.Request) {
	var req topicOrganizeRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(new(json.RawMessage)) != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if err := req.validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	result, err := s.sup.organizeTopics(r.Context(), req)
	switch {
	case errors.Is(err, errTopicTargetNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, context.DeadlineExceeded):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "topic organization timed out"})
	case err != nil:
		log.Printf("organize topics: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not organize topics"})
	default:
		writeJSON(w, http.StatusOK, result)
	}
}

type topicItem struct {
	id, topic, thread string
	at                time.Time
}

type topicInventory struct {
	entries, workers, timers []topicItem
	pins                     []string
}

func (sp *Super) topicInventoryLocked(forSearch bool) topicInventory {
	inv := topicInventory{pins: slices.Clone(sp.st.PinnedTopics)}
	for _, e := range sp.st.Entries {
		if e != nil {
			inv.entries = append(inv.entries, topicItem{e.ID, e.Topic, e.Thread, e.At})
		}
	}
	// The state loads all workers and timers, including ended ones.
	for _, w := range sp.st.Workers {
		if w != nil {
			at := w.CreatedAt
			if !forSearch {
				at = endedWorkerRefTime(w)
			}
			inv.workers = append(inv.workers, topicItem{w.Name, w.Topic, w.Thread, at})
		}
	}
	for _, timer := range sp.st.Timers {
		if timer == nil {
			continue
		}
		var at time.Time
		if timer.LastRun != nil {
			at = *timer.LastRun
		}
		inv.timers = append(inv.timers, topicItem{timer.ID, timer.Topic, timer.Thread, at})
	}
	return inv
}

type topicQuery func(string, ...any) (*sql.Rows, error)

func (sp *Super) topicQuery(ctx context.Context) topicQuery {
	return func(q string, args ...any) (*sql.Rows, error) {
		return sp.db.QueryContext(ctx, q, args...)
	}
}

// Read just the topic metadata for cold entries. The working set wins for
// overlapping rows and also includes objects that have yet to be flushed.
func (inv topicInventory) walkEntries(query topicQuery, visit func(topicItem)) error {
	live := make(map[string]topicItem, len(inv.entries))
	for _, item := range inv.entries {
		live[item.id] = item
	}
	rows, err := query(`SELECT id, COALESCE(json_extract(data,'$.topic'),''), thread, at,
		COALESCE(json_extract(data,'$.at'),'') FROM entries WHERE json_valid(data)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item topicItem
		var seconds int64
		var rawAt string
		if err := rows.Scan(&item.id, &item.topic, &item.thread, &seconds, &rawAt); err != nil {
			return err
		}
		if current, ok := live[item.id]; ok {
			visit(current)
			delete(live, item.id)
			continue
		}
		item.at, err = time.Parse(time.RFC3339Nano, rawAt)
		if err != nil && seconds != 0 {
			item.at = time.Unix(seconds, 0).UTC()
		}
		visit(item)
	}
	for _, item := range live {
		visit(item)
	}
	return rows.Err()
}

func (sp *Super) readTopicInventory(ctx context.Context, read func(topicInventory, topicQuery) error) error {
	ctx, cancel := context.WithTimeout(ctx, topicOrganizeTimeout)
	defer cancel()
	sp.flushMu.Lock()
	defer sp.flushMu.Unlock()
	sp.mu.Lock()
	inv := sp.topicInventoryLocked(false)
	sp.mu.Unlock()
	return read(inv, sp.topicQuery(ctx))
}

func (sp *Super) listTopics(ctx context.Context, limit int) ([]topicSummary, error) {
	byTopic := map[string]*topicSummary{}
	get := func(item topicItem) *topicSummary {
		row := byTopic[item.topic]
		if row == nil {
			row = &topicSummary{Topic: item.topic}
			byTopic[item.topic] = row
		}
		if !item.at.IsZero() && (row.LastAt == nil || item.at.After(*row.LastAt)) {
			at := item.at.UTC()
			row.LastAt = &at
		}
		return row
	}
	err := sp.readTopicInventory(ctx, func(inv topicInventory, query topicQuery) error {
		if err := inv.walkEntries(query, func(item topicItem) { get(item).Entries++ }); err != nil {
			return err
		}
		for _, item := range inv.workers {
			get(item).Workers++
		}
		for _, item := range inv.timers {
			get(item).Timers++
		}
		pins := normalizePinnedTopics(inv.pins)
		seen := make([]bool, len(pins))
		for _, row := range byTopic {
			if i := slices.IndexFunc(pins, func(pin string) bool { return pinnedTopicEqual(pin, row.Topic) }); i >= 0 {
				row.Pinned = true
				seen[i] = true
			}
		}
		for i, pin := range pins {
			if !seen[i] {
				get(topicItem{topic: pin}).Pinned = true
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]topicSummary, 0, len(byTopic))
	for _, item := range byTopic {
		out = append(out, *item)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.LastAt != nil && b.LastAt != nil && !a.LastAt.Equal(*b.LastAt) {
			return a.LastAt.After(*b.LastAt)
		}
		if (a.LastAt == nil) != (b.LastAt == nil) {
			return a.LastAt != nil
		}
		return a.Topic < b.Topic
	})
	return out[:min(len(out), limit)], nil
}

type topicChanges struct {
	entries, workers, timers map[string]bool
	pins                     []string
	affected                 map[string]bool
	aggs                     map[string]*topicAgg
}

func (p topicChanges) any() bool {
	return len(p.entries)+len(p.workers)+len(p.timers) > 0 || p.pins != nil
}

func (p topicChanges) result(req topicOrganizeRequest) topicOrganizeResult {
	return topicOrganizeResult{From: req.From, To: req.To, DryRun: req.DryRun,
		Entries: len(p.entries), Workers: len(p.workers), Timers: len(p.timers), Pinned: p.pins != nil}
}

func topicIDSet(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func (inv topicInventory) plan(req topicOrganizeRequest, query topicQuery) (topicChanges, error) {
	p := topicChanges{
		entries: map[string]bool{}, workers: map[string]bool{}, timers: map[string]bool{},
		affected: map[string]bool{normalizeTopicKey(req.To): true}, aggs: map[string]*topicAgg{},
	}
	entries, workers, timers := topicIDSet(req.Entries), topicIDSet(req.Workers), topicIDSet(req.Timers)
	move := func(it topicItem, missing, changes map[string]bool) string {
		match := missing[it.id] || (req.From != "" && it.topic == req.From)
		delete(missing, it.id)
		if match && it.topic != req.To {
			changes[it.id] = true
			p.affected[normalizeTopicKey(it.topic)] = true
			return req.To
		}
		return it.topic
	}
	if err := inv.walkEntries(query, func(it topicItem) {
		topic := move(it, entries, p.entries)
		if !req.DryRun {
			addTopicAgg(p.aggs, topic, it.at, it.thread, it.id)
		}
	}); err != nil {
		return p, err
	}
	for _, it := range inv.workers {
		topic := move(it, workers, p.workers)
		if !req.DryRun {
			addTopicAgg(p.aggs, topic, it.at, it.thread, it.id)
		}
	}
	for _, it := range inv.timers {
		move(it, timers, p.timers)
	}
	var absent []string
	for _, group := range []struct {
		kind string
		ids  map[string]bool
	}{{"entry", entries}, {"worker", workers}, {"timer", timers}} {
		var ids []string
		for id := range group.ids {
			ids = append(ids, strconv.Quote(id))
		}
		if len(ids) > 0 {
			slices.Sort(ids)
			absent = append(absent, group.kind+" "+strings.Join(ids, ", "))
		}
	}
	if len(absent) > 0 {
		return p, fmt.Errorf("%w: %s", errTopicTargetNotFound, strings.Join(absent, ", "))
	}
	if req.From != "" {
		next := slices.Clone(inv.pins)
		for i, pin := range next {
			if pinnedTopicEqual(pin, req.From) {
				next[i] = req.To
			}
		}
		if !slices.Equal(next, inv.pins) {
			p.pins = normalizePinnedTopics(next)
			p.affected[normalizeTopicKey(req.From)] = true
		}
	}
	if !req.DryRun {
		maps.DeleteFunc(p.aggs, func(key string, _ *topicAgg) bool { return !p.affected[key] })
	}
	return p, nil
}

func (sp *Super) organizeTopics(ctx context.Context, req topicOrganizeRequest) (topicOrganizeResult, error) {
	result := topicOrganizeResult{From: req.From, To: req.To, DryRun: req.DryRun}
	if req.From == req.To {
		return result, nil
	}
	ctx, cancel := context.WithTimeout(ctx, topicOrganizeTimeout)
	defer cancel()
	if req.DryRun {
		err := sp.readTopicInventory(ctx, func(inv topicInventory, query topicQuery) error {
			plan, err := inv.plan(req, query)
			result = plan.result(req)
			return err
		})
		return result, err
	}
	// The startup backfill bypasses searchSyncMu. Wait before taking writer
	// locks so its old topic documents cannot be published after this commit.
	if sp.searchBackfillDone != nil {
		select {
		case <-sp.searchBackfillDone:
		case <-ctx.Done():
			return result, ctx.Err()
		}
	}
	result, err := sp.commitTopicChanges(ctx, req)
	if err == nil && result.Entries+result.Workers > 0 {
		if err := sp.writeMessages(); err != nil {
			log.Printf("refresh messages.md after topic organization: %v", err)
			result.Warning = "topics committed; could not refresh messages.md"
		}
	}
	return result, err
}

func (sp *Super) commitTopicChanges(ctx context.Context, req topicOrganizeRequest) (topicOrganizeResult, error) {
	// Maintenance removes disabled timers before reconciling live state. Keep
	// that gap outside this write, then follow the chat history writer order.
	sp.dbMaintMu.Lock()
	defer sp.dbMaintMu.Unlock()
	sp.flushMu.Lock()
	defer sp.flushMu.Unlock()

	// Scan historical metadata without holding mu. flushMu keeps the window
	// from trimming while the scan is in progress. A live mutation that can
	// change membership increments dirtyGen and forces an in-transaction replan.
	sp.mu.Lock()
	inv, gen := sp.topicInventoryLocked(true), sp.dirtyGen
	sp.mu.Unlock()
	plan, planErr := inv.plan(req, sp.topicQuery(ctx))
	if planErr != nil && !errors.Is(planErr, errTopicTargetNotFound) {
		return plan.result(req), planErr
	}

	sp.searchSyncMu.Lock()
	defer sp.searchSyncMu.Unlock()
	sp.mu.Lock()
	defer sp.mu.Unlock()

	stale := sp.dirtyGen != gen
	if !stale && (planErr != nil || !plan.any()) {
		return plan.result(req), planErr
	}
	searchDelta := map[string]string{}
	revision := sp.st.ChatRevision + 1
	applied, err := withSQLiteWrite(ctx, sp.db, topicOrganizeTimeout, func(tx sqlExecer) (bool, error) {
		if stale {
			plan, planErr = sp.topicInventoryLocked(true).plan(req, tx.Query)
			if planErr != nil || !plan.any() {
				return false, planErr
			}
		}
		return true, sp.writeTopicChangesLocked(tx, req.To, plan, revision, searchDelta)
	})
	if applied {
		sp.publishTopicChangesLocked(req.To, plan, revision, searchDelta)
	}
	if err != nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	return plan.result(req), err
}

// Patch existing JSON in place so unknown fields and the separate columns for
// provenance, reactions, and timestamps survive reclassification.
func updateTopicRow(tx sqlExecer, table, key, id, to string) (bool, error) {
	result, err := tx.Exec("UPDATE "+table+" SET data=json_set(data,'$.topic',?) WHERE "+key+"=?", to, id)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (sp *Super) writeTopicChangesLocked(tx sqlExecer, to string, p topicChanges, revision int, searchDelta map[string]string) error {
	index := func(doc searchDoc) error {
		searchDelta[doc.DocID] = doc.Hash
		return upsertSearchDoc(tx, doc)
	}
	pinned := sp.pinnedSetLocked()
	live := make(map[string]*Entry, len(sp.st.Entries))
	for _, e := range sp.st.Entries {
		if e != nil && p.entries[e.ID] {
			live[e.ID] = e
		}
	}
	newIDs := false
	for id := range p.entries {
		stored, err := updateTopicRow(tx, "entries", "id", id, to)
		if err != nil {
			return err
		}
		e := live[id]
		if e == nil {
			var raw, label, url string
			var handoff int
			if err := tx.QueryRow(`SELECT data, source_label, source_url, source_handoff
				FROM entries WHERE id=?`, id).Scan(&raw, &label, &url, &handoff); err != nil {
				return err
			}
			var ok bool
			e, ok = hydrateEntryRow(raw, label, url, handoff)
			if !ok || e.ID != id {
				return fmt.Errorf("invalid stored entry %q", id)
			}
		}
		next := *e
		next.Topic = to
		if !stored {
			newIDs = true
			if err := writeEntryWithSearch(tx, insertEntrySQL, &next, pinned); err != nil {
				return err
			}
			if searchEntryIndexable(&next) {
				doc := searchDocForEntry(&next, pinned)
				searchDelta[doc.DocID] = doc.Hash
			}
			for _, doc := range searchDocsForEntryFiles(&next) {
				if err := index(doc); err != nil {
					return err
				}
			}
		} else if searchEntryIndexable(&next) {
			if err := index(searchDocForEntry(&next, pinned)); err != nil {
				return err
			}
		}
	}
	for name := range p.workers {
		next := *sp.st.Workers[name]
		next.Topic = to
		stored, err := updateTopicRow(tx, "workers", "name", name, to)
		if err != nil {
			return err
		}
		if !stored {
			raw, err := json.Marshal(&next)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO workers(name,created_at,label,origin_entry,data) VALUES(?,?,?,?,?)`,
				name, next.CreatedAt.Unix(), next.Label, next.OriginEntry, string(raw)); err != nil {
				return err
			}
		}
		if err := index(searchDocForWorker(&next)); err != nil {
			return err
		}
	}
	for _, timer := range sp.st.Timers {
		if timer == nil || !p.timers[timer.ID] {
			continue
		}
		stored, err := updateTopicRow(tx, "timers", "id", timer.ID, to)
		if err != nil {
			return err
		}
		if !stored {
			newIDs = true
			next := *timer
			next.Topic = to
			raw, err := json.Marshal(&next)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO timers(id,data) VALUES(?,?)`, next.ID, string(raw)); err != nil {
				return err
			}
		}
	}
	if newIDs {
		if _, err := tx.Exec(upsertKVSQL, "seq", strconv.Itoa(sp.st.Seq)); err != nil {
			return err
		}
	}
	if p.pins != nil {
		raw, err := json.Marshal(p.pins)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(upsertKVSQL, "pinned_topics", string(raw)); err != nil {
			return err
		}
	}
	// The existing revision invalidates earlier pages and in-flight pagers.
	if _, err := tx.Exec(upsertKVSQL, "chat_revision", strconv.Itoa(revision)); err != nil {
		return err
	}
	if agg := p.aggs[normalizeTopicKey(to)]; agg != nil {
		agg.label = to
	}
	for _, doc := range topicDocsFromAggs(p.aggs) {
		if err := index(doc); err != nil {
			return err
		}
	}
	for key := range p.affected {
		if key == "" || p.aggs[key] != nil {
			continue
		}
		id := "topic:" + key
		if strings.HasPrefix(key, "thread:") {
			// Older labels can share a document ID with a thread. Keep
			// thread documents, whose routes have no explicit topic.
			var explicit bool
			if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM search_docs WHERE doc_id=?
				AND json_extract(route_json,'$.topic') IS NOT NULL)`, id).Scan(&explicit); err != nil {
				return err
			}
			if !explicit {
				continue
			}
		}
		if err := deleteSearchDoc(tx, id); err != nil {
			return err
		}
		searchDelta[id] = ""
	}
	return nil
}

func (sp *Super) publishTopicChangesLocked(to string, p topicChanges, revision int, searchDelta map[string]string) {
	for i, e := range sp.st.Entries {
		if e != nil && p.entries[e.ID] {
			next := *e
			next.Topic = to
			sp.st.Entries[i] = &next
		}
	}
	for id := range p.entries {
		delete(sp.entryCache, id)
	}
	for name := range p.workers {
		// Worker identity is shared with in-flight spawn and stop operations.
		sp.st.Workers[name].Topic = to
	}
	for _, timer := range sp.st.Timers {
		if timer != nil && p.timers[timer.ID] {
			timer.Topic = to
		}
	}
	if p.pins != nil {
		sp.st.PinnedTopics = p.pins
	}
	if sp.saved != nil {
		for id := range p.entries {
			delete(sp.saved.entries, id)
		}
		for name := range p.workers {
			delete(sp.saved.workers, name)
		}
		for id := range p.timers {
			delete(sp.saved.timers, id)
		}
		delete(sp.saved.kv, "pinned_topics")
		delete(sp.saved.kv, "chat_revision")
		delete(sp.saved.kv, "seq")
		sp.saved.ensureMaps()
		for id, hash := range searchDelta {
			if hash == "" {
				delete(sp.saved.search, id)
			} else {
				sp.saved.search[id] = hash
			}
		}
	}
	sp.st.ChatRevision = revision
	sp.lastChatDelete = nil
	sp.broadcastSSELocked()
}
