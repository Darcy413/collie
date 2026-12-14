package collie

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRouterDocInlineCiteGuidanceContract(t *testing.T) {
	t.Parallel()
	sp, _, _ := newPendingTestEnv(t)
	sp.bin = "collie"
	if err := sp.writeRouterFiles(); err != nil {
		t.Fatalf("writeRouterFiles: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(sp.routerDir(), "ROUTER.md"))
	if err != nil {
		t.Fatalf("read ROUTER.md: %v", err)
	}
	if len(b) > 4608 {
		t.Fatalf("ROUTER.md exceeded 4.5 KB (4608B) budget: %d", len(b))
	}
	doc := string(b)

	turnStart := strings.Index(doc, "## Turn & Reply\n")
	turnEnd := strings.Index(doc, "\n## Memory ")
	if turnStart < 0 || turnEnd <= turnStart {
		t.Fatalf("ROUTER.md missing ## Turn & Reply boundaries:\n%s", doc)
	}
	turnSec := strings.TrimSpace(doc[turnStart:turnEnd])
	if len(turnSec) > 1060 {
		t.Fatalf("ROUTER.md Turn & Reply exceeded 1060B budget: %d\n%s", len(turnSec), turnSec)
	}

	for _, want := range []string{
		"Inline cites: `[label](#eID)`",
		"≤2/msg",
		"`messages.md`/context",
		"cross-day reminders",
		"open pending cards",
		"async wrap-ups",
		"earlier decisions",
		"skip adjacent turns",
		"Cite label: 4-10 char phrase",
		"`Thu freeze rule`",
		"`legacy-flag card`",
		"skip bare `#eID`",
	} {
		if !strings.Contains(turnSec, want) {
			t.Fatalf("ROUTER.md Turn & Reply missing inline-cite rule %q:\n%s", want, turnSec)
		}
	}

	// Strictly positive framing in Turn & Reply (no prohibition stacking).
	turnLower := strings.ToLower(turnSec)
	for _, neg := range []string{"never", "don't", "do not", "avoid", "instead of"} {
		if strings.Contains(turnLower, neg) {
			t.Fatalf("ROUTER.md Turn & Reply must stay strictly positive (found %q):\n%s", neg, turnSec)
		}
	}

	// Active instruction mirror stays synced.
	activeMirror := routerInstructionFile(sp.st.Settings.RouterKind)
	mb, err := os.ReadFile(filepath.Join(sp.routerDir(), activeMirror))
	if err != nil {
		t.Fatalf("read %s: %v", activeMirror, err)
	}
	if string(mb) != doc {
		t.Fatalf("%s diverged from ROUTER.md", activeMirror)
	}
}
