package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPeersMobileWrapContract guards the Automation -> Integrations paired
// peers card (.peer-ov-card) and Pals management modal (.pm-friend-main)
// against narrow-viewport horizontal crushing (e.g. 4-button revoked peer rows
// squeezing metadata into a 1-character vertical column on 390px phones or
// 768px tablets).
func TestPeersMobileWrapContract(t *testing.T) {
	t.Parallel()

	cssBytes, err := AssembleAppCSS(rawFS)
	if err != nil {
		t.Fatalf("assemble app.css: %v", err)
	}
	appCSS := string(cssBytes)

	demoBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.css"))
	if err != nil {
		t.Fatalf("read docs/demo/app.css: %v", err)
	}
	demoCSS := string(demoBytes)

	required := []string{
		"container: peer-ov / inline-size;",
		"@container peer-ov (inline-size <= 660px)",
		"grid-template-columns: minmax(0, 1fr);",
		".peer-ov-acts {",
		"flex-wrap: wrap;",
		".peer-ov-acts .btn.pm-repair-btn",
		"color: var(--pm-attn, var(--attn));",
		".pm-friend-main:not(.is-single-act)",
		".pm-friend-main:not(.is-single-act) .pm-friend-controls",
	}
	for _, needle := range required {
		if !strings.Contains(appCSS, needle) {
			t.Errorf("assembled web app.css missing %q", needle)
		}
		if !strings.Contains(demoCSS, needle) {
			t.Errorf("docs/demo/app.css out of sync (run sh scripts/demo.sh); missing %q", needle)
		}
	}
}
