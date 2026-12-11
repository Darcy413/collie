package collie

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

func TestTranscriptGrounding(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	user := &Message{Kind: "user", Text: "#t2 Current request"}
	older := &Message{Kind: "user", Text: "#t1 Previous request"}
	live := &Message{Kind: "tool", Name: "Read", Category: "read", Input: "README.md", Status: "done"}
	for _, tc := range []struct {
		name  string
		after []*Message
		want  string
	}{
		{"unflushed", nil, ""},
		{"no tools", []*Message{{Kind: "assistant", Text: "Thanks"}}, GroundingModeNoCheck},
		{"memory", []*Message{{Kind: "tool", Name: "Read", Category: "read", Input: filepath.Join(dir, "memory", "notes", "topic.md"), Status: "done"}}, GroundingModeMemory},
		{"sibling memory", []*Message{{Kind: "tool", Name: "Read", Category: "read", Input: filepath.Join(filepath.Dir(dir), "memory", "topic.md"), Status: "done"}}, GroundingModeChecked},
		{"memory tool", []*Message{{Kind: "tool", Name: "memory/search", Status: "done"}}, GroundingModeMemory},
		{"live", []*Message{live}, GroundingModeChecked},
		{"shell is opaque", []*Message{{Kind: "tool", Name: "Bash", Category: "command", Input: "cat memory/notes/topic.md", Status: "done"}}, GroundingModeChecked},
		{"failed and pending", []*Message{{Kind: "tool", Status: "error"}, {Kind: "tool", Status: "running"}}, GroundingModeNoCheck},
		{"internal plan", []*Message{{Kind: "tool", Name: "update_plan", Status: "done"}}, GroundingModeNoCheck},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msgs := append([]*Message{older, live, user}, tc.after...)
			if got := transcriptGrounding(msgs, 2, 1, []string{"t2"}, dir); got != tc.want {
				t.Errorf("mode = %q, want %q", got, tc.want)
			}
			if got := transcriptGrounding(msgs, 2, 1, []string{"t3"}, dir); got != "" {
				t.Errorf("unrelated turn = %q", got)
			}
		})
	}
}

func TestReplyGroundingFromTranscript(t *testing.T) {
	t.Parallel()
	sp, _, call := newPendingTestEnv(t)
	now := time.Now()
	const session = "example-session"
	sp.st.Settings.RouterKind = "pi"
	run := sp.ingestLocked("chat", mainThread, "you", "Check the status", "", "", "")
	sp.routerAskedAt, sp.routerTurnSession = now, session
	sp.routerTurnTriggers = []string{run.ID}
	tr := filepath.Join(sp.s.bridgeTranscriptDir("pi"), session+".jsonl")
	mustWriteFileWithMod(t, tr, `{"type":"user","text":"#`+run.ID+` Check the status"}`+"\n"+
		`{"type":"tool","title":"Bash","kind":"execute","input":"collie reply","status":"in_progress"}`+"\n", now)

	rec := call(http.MethodPost, "/api/super/reply", map[string]any{
		"text": "Here is my answer.", "topic": "Status",
		"source_label": "Reference", "source_url": "https://example.com/status",
		"grounding": map[string]string{"mode": "checked"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("reply: %d %s", rec.Code, rec.Body.String())
	}
	var reply struct {
		Entry string `json:"entry"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	sp.mu.Lock()
	e := cloneEntry(sp.findEntryLocked(reply.Entry))
	sp.mu.Unlock()
	if e == nil || e.Grounding == nil || e.Grounding.Mode != GroundingModeNoCheck || e.SourceLabel != "Reference" {
		t.Fatalf("reply = %+v", e)
	}

	rec = call(http.MethodPost, "/api/super/say", map[string]string{
		"text": "Please verify this reply.", "topic": e.Topic, "reply_to": e.ID,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", rec.Code, rec.Body.String())
	}
	sp.mu.Lock()
	verified := cloneEntry(sp.st.Entries[len(sp.st.Entries)-1])
	sp.mu.Unlock()
	if verified.Re == nil || verified.Re.Entry != e.ID || verified.Topic != e.Topic {
		t.Fatalf("verification request = %+v", verified)
	}
}

func TestLegacyGroundingRoundTrip(t *testing.T) {
	t.Parallel()
	const raw = `{"id":"e1","role":"collie","thread":"chat:main","text":"Build passed","at":"2026-01-01T00:00:00Z","grounding":{"mode":"from_task","label":"Build","worker":"builder","evidence":[{"kind":"worker","summary":"Build passed","worker":"builder"}]}}`
	var e Entry
	if err := json.Unmarshal([]byte(raw), &e); err != nil {
		t.Fatal(err)
	}
	clone := cloneEntry(&e)
	clone.Grounding.Evidence[0].Summary = "Changed"
	got, err := json.Marshal(e)
	if err != nil || string(got) != raw {
		t.Fatalf("legacy entry = %s, %v", got, err)
	}
}
