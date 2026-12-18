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
	if len(b) > 4864 {
		t.Fatalf("ROUTER.md exceeded 4.75 KB (4864B) budget: %d", len(b))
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
		"briefly anchor who/where/why in sentence 1 + cite for context",
		"Inline cites: `[label](#eID)`",
		"≤2/msg",
		"`messages.md`/context",
		"ONLY for non-adjacent/above",
		"reminders",
		"open pending cards",
		"earlier decisions",
		"adjacent: skip recap/cites, lead with conclusion",
		"4-10 char (`Thu freeze rule`)",
		"skip bare `#eID`/times/spam",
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
