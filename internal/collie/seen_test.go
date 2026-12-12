package collie

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestSeenPanes(t *testing.T) {
	t.Parallel()
	var sp seenPanes
	if got := sp.status("p1", "done"); got != "done" {
		t.Fatalf("unseen done: %s", got)
	}
	time.Sleep(time.Millisecond)
	sp.mark("p1")
	if got := sp.status("p1", "done"); got != "idle" {
		t.Fatalf("seen done: %s", got)
	}
	// It works again and finishes again: new news, not seen yet.
	sp.status("p1", "working")
	time.Sleep(time.Millisecond)
	if got := sp.status("p1", "done"); got != "done" {
		t.Fatalf("done again: %s", got)
	}
	// Open while it is still working: finishing after that is still news.
	sp.status("p2", "working")
	sp.mark("p2")
	time.Sleep(time.Millisecond)
	if got := sp.status("p2", "done"); got != "done" {
		t.Fatalf("seen before it finished: %s", got)
	}
}

func TestSeenPanesPersistenceAndErrorSeen(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "collie.db")
	db, err := openDB(dbPath)
	if err != nil {
		t.Fatalf("openDB: %v", err)
	}
	defer db.Close()

	var sp seenPanes
	sp.attachDB(db)

	if got := sp.status("p-done", "done"); got != "done" {
		t.Fatalf("unseen done = %q, want done", got)
	}
	if sp.observeError("p-err", workerStatusError, time.Time{}) {
		t.Fatal("unseen error should report seen=false")
	}
	time.Sleep(2 * time.Millisecond)
	sp.mark("p-done")
	sp.mark("p-err")

	if got := sp.status("p-done", "done"); got != "idle" {
		t.Fatalf("seen done = %q, want idle", got)
	}
	if !sp.observeError("p-err", workerStatusError, time.Time{}) {
		t.Fatal("seen error should report seen=true")
	}

	// Simulate Hub restart with a fresh seenPanes attached to the same SQLite DB.
	var restarted seenPanes
	restarted.attachDB(db)
	if got := restarted.status("p-done", "done"); got != "idle" {
		t.Fatalf("after restart seen done = %q, want idle", got)
	}
	if !restarted.observeError("p-err", workerStatusError, time.Time{}) {
		t.Fatal("after restart seen error should remain seen=true")
	}
	// Retrying and failing again re-arms error seen=false.
	if restarted.observeError("p-err", workerStatusWorking, time.Time{}) {
		t.Fatal("working status must clear error seen")
	}
	time.Sleep(2 * time.Millisecond)
	if restarted.observeError("p-err", workerStatusError, time.Time{}) {
		t.Fatal("new error episode after working must report seen=false")
	}
}

func TestSeenPaneAndMarkChatReadWakeSSE(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	db, err := openDB(filepath.Join(dir, "collie.db"))
	if err != nil {
		t.Fatalf("openDB: %v", err)
	}
	defer db.Close()
	st, err := loadState(db, dir)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	srv := &Server{}
	srv.seen.attachDB(db)
	sp := &Super{s: srv, db: db, dir: dir, st: st, subs: map[chan struct{}]bool{}}
	srv.sup = sp

	beforeSeenGen := sp.sseGeneration()
	req := httptest.NewRequest(http.MethodPost, "/api/seen", bytes.NewBufferString(`{"pane":"w1:p1"}`))
	rec := httptest.NewRecorder()
	srv.seenPane(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/seen status = %d, want 200", rec.Code)
	}
	if sp.sseGeneration() <= beforeSeenGen {
		t.Fatalf("POST /api/seen must bump SSE generation so other devices sync immediately")
	}

	beforeReadGen := sp.sseGeneration()
	got, changed, err := sp.MarkChatRead("e42")
	if err != nil || !changed || got != "e42" {
		t.Fatalf("MarkChatRead(e42) = (%q, %v, %v), want (e42, true, nil)", got, changed, err)
	}
	if sp.sseGeneration() <= beforeReadGen {
		t.Fatalf("MarkChatRead must bump SSE generation so other devices sync last_read_entry_id and topics[].unread")
	}
}
