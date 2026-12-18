package collie

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"sort"
	"sync"
	"time"
)

// herdr says "done" (finished, not looked at yet) until its own TUI focuses
// the pane. Opening it in Collie is looking at it too, so the hub keeps that
// here: a pane that finished before you last opened it reads "idle", and a
// terminal-error pane viewed by a human carries seen=true across devices and
// restarts. Asking herdr to focus it instead would move your terminal's focus.

const (
	seenPanesKVKey      = "seen_panes"
	seenPanesMaxEntries = 128
)

type seenPanesDisk struct {
	At         map[string]time.Time `json:"at,omitempty"`
	DoneSince  map[string]time.Time `json:"done_since,omitempty"`
	ErrorSince map[string]time.Time `json:"error_since,omitempty"`
}

type seenPanes struct {
	mu         sync.Mutex
	persistMu  sync.Mutex
	db         *sql.DB
	at         map[string]time.Time // pane → when you last had it open in Collie
	doneSince  map[string]time.Time // pane → when it turned "done"
	errorSince map[string]time.Time // pane → when it turned "error"
}

func (sp *seenPanes) ensureMapsLocked() {
	if sp.at == nil {
		sp.at = map[string]time.Time{}
	}
	if sp.doneSince == nil {
		sp.doneSince = map[string]time.Time{}
	}
	if sp.errorSince == nil {
		sp.errorSince = map[string]time.Time{}
	}
}

// attachDB binds seenPanes to the hub's SQLite kv table and restores any
// persisted watermarks so seen panes survive hub restarts.
func (sp *seenPanes) attachDB(db *sql.DB) {
	if sp == nil || db == nil {
		return
	}
	var disk seenPanesDisk
	var raw string
	if db.QueryRow(`SELECT v FROM kv WHERE k = ?`, seenPanesKVKey).Scan(&raw) == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &disk)
	}
	sp.mu.Lock()
	sp.ensureMapsLocked()
	sp.db = db
	for k, t := range disk.At {
		if k != "" && !t.IsZero() && t.After(sp.at[k]) {
			sp.at[k] = t
		}
	}
	for k, t := range disk.DoneSince {
		if k != "" && !t.IsZero() && sp.doneSince[k].IsZero() {
			sp.doneSince[k] = t
		}
	}
	for k, t := range disk.ErrorSince {
		if k != "" && !t.IsZero() && sp.errorSince[k].IsZero() {
			sp.errorSince[k] = t
		}
	}
	sp.mu.Unlock()
}

func pruneSeenTimeMap(m map[string]time.Time, limit int) {
	if len(m) <= limit {
		return
	}
	type pair struct {
		k string
		t time.Time
	}
	items := make([]pair, 0, len(m))
	for k, t := range m {
		items = append(items, pair{k, t})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].t.After(items[j].t) })
	for i := limit; i < len(items); i++ {
		delete(m, items[i].k)
	}
}

func (sp *seenPanes) snapshotDiskLocked() (*sql.DB, []byte) {
	if sp.db == nil {
		return nil, nil
	}
	pruneSeenTimeMap(sp.at, seenPanesMaxEntries)
	pruneSeenTimeMap(sp.doneSince, seenPanesMaxEntries)
	pruneSeenTimeMap(sp.errorSince, seenPanesMaxEntries)
	disk := seenPanesDisk{
		At:         sp.at,
		DoneSince:  sp.doneSince,
		ErrorSince: sp.errorSince,
	}
	b, err := json.Marshal(disk)
	if err != nil {
		return nil, nil
	}
	return sp.db, b
}

func (sp *seenPanes) writeDisk(db *sql.DB, payload []byte) {
	if db == nil || len(payload) == 0 {
		return
	}
	sp.persistMu.Lock()
	defer sp.persistMu.Unlock()
	_, _ = db.Exec(upsertKVSQL, seenPanesKVKey, string(payload))
}

// status is what to show for a pane herdr reports as status.
func (sp *seenPanes) status(pane, status string) string {
	return sp.statusSince(pane, status, time.Time{})
}

func (sp *seenPanes) statusSince(pane, status string, createdAt time.Time) string {
	sp.mu.Lock()
	sp.ensureMapsLocked()
	dirty := false
	res := status
	if status != "done" {
		if _, ok := sp.doneSince[pane]; ok {
			delete(sp.doneSince, pane)
			dirty = true
		}
	} else {
		since, ok := sp.doneSince[pane]
		if !ok || since.Before(createdAt) {
			since = time.Now()
			sp.doneSince[pane] = since
			dirty = true
		}
		if seen := sp.at[pane]; !seen.IsZero() && !seen.Before(since) {
			res = "idle"
		}
	}
	var db *sql.DB
	var payload []byte
	if dirty {
		db, payload = sp.snapshotDiskLocked()
	}
	sp.mu.Unlock()
	if dirty {
		sp.writeDisk(db, payload)
	}
	return res
}

// observeError tracks when a pane entered terminal "error" and reports whether
// a human has already viewed it since then.
func (sp *seenPanes) observeError(pane, status string, createdAt time.Time) bool {
	if pane == "" {
		return false
	}
	sp.mu.Lock()
	sp.ensureMapsLocked()
	dirty := false
	seen := false
	if status != workerStatusError {
		if _, ok := sp.errorSince[pane]; ok {
			delete(sp.errorSince, pane)
			dirty = true
		}
	} else {
		since, ok := sp.errorSince[pane]
		if !ok || since.Before(createdAt) {
			since = time.Now()
			sp.errorSince[pane] = since
			dirty = true
		}
		if at := sp.at[pane]; !at.IsZero() && !at.Before(since) {
			seen = true
		}
	}
	var db *sql.DB
	var payload []byte
	if dirty {
		db, payload = sp.snapshotDiskLocked()
	}
	sp.mu.Unlock()
	if dirty {
		sp.writeDisk(db, payload)
	}
	return seen
}

func (sp *seenPanes) mark(pane string) {
	if pane == "" {
		return
	}
	sp.mu.Lock()
	sp.ensureMapsLocked()
	sp.at[pane] = time.Now()
	db, payload := sp.snapshotDiskLocked()
	sp.mu.Unlock()
	sp.writeDisk(db, payload)
}

// seenPane: the page has this pane open in front of you.
func (s *Server) seenPane(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Pane string `json:"pane"`
	}
	if !decode(w, r, &body) || body.Pane == "" {
		return
	}
	s.seen.mark(body.Pane)
	s.stateRev.Add(1)
	if s.sup != nil {
		s.sup.mu.Lock()
		s.sup.broadcastSSELocked()
		s.sup.mu.Unlock()
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
