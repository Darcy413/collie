package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTopicPillMicroMotionContracts verifies the two compositor-only
// micro-interactions on #v-collie .re.is-topic-bar (hover/focus tail nudge and
// active press scale), the prefers-reduced-motion and is-scrolling guards, and
// that docs/demo/app.css stays synced with web.AppCSS().
func TestTopicPillMicroMotionContracts(t *testing.T) {
	t.Parallel()

	appCSS := string(AppCSS())
	demoCSSPath := filepath.Join("..", "docs", "demo", "app.css")
	demoCSSBytes, err := os.ReadFile(demoCSSPath)
	if err != nil {
		t.Fatalf("read %s: %v", demoCSSPath, err)
	}
	demoCSS := string(demoCSSBytes)

	required := []struct {
		name string
		want string
	}{
		{
			name: "tail hover transition",
			want: "#v-collie .re.is-topic-bar .re-tail {\n    transform: translateX(0);\n    transition: opacity .14s ease, color .14s ease, transform 140ms cubic-bezier(.22, 1, .36, 1);\n  }",
		},
		{
			name: "tail hover/focus-visible nudge",
			want: "#v-collie .re.is-topic-bar:is(:hover, :focus-visible) .re-tail {\n    transform: translateX(1.5px);\n  }",
		},
		{
			name: "pill transform transition",
			want: "#v-collie :where(.say:not(.is-same-topic)) .re.is-topic-bar:where(:not(.is-topic-cont):not(.is-topic-with-quote)),\n  #v-collie .re.is-topic-bar.is-topic-with-quote .re-topic-pill {\n    transition: background-color .14s ease, color .14s ease, transform 140ms cubic-bezier(.22, 1, .36, 1);\n  }",
		},
		{
			name: "pill active press scale",
			want: "#v-collie :where(.say:not(.is-same-topic)) .re.is-topic-bar:where(:not(.is-topic-cont):not(.is-topic-with-quote)):active,\n  #v-collie .re.is-topic-bar.is-topic-with-quote:active .re-topic-pill {\n    transform: scale(.98);\n  }",
		},
		{
			name: "reduced motion guard",
			want: "@media (prefers-reduced-motion: reduce) {\n  #v-collie .re.is-topic-bar .re-tail,\n  #v-collie :where(.say:not(.is-same-topic)) .re.is-topic-bar:where(:not(.is-topic-cont):not(.is-topic-with-quote)),\n  #v-collie .re.is-topic-bar.is-topic-with-quote .re-topic-pill {\n    transform: none;\n    transition: none;\n  }\n}",
		},
		{
			name: "is-scrolling freeze guard",
			want: "#v-collie .viewer.chatbg.is-scrolling :is(.msg-acts, .msg-acts > *, .re, .re-tail, .re-topic-pill) { transition: none !important; }",
		},
	}

	for _, tc := range required {
		if !strings.Contains(appCSS, tc.want) {
			t.Errorf("web/app.css missing %s", tc.name)
		}
		if !strings.Contains(demoCSS, tc.want) {
			t.Errorf("docs/demo/app.css missing %s (run sh scripts/demo.sh)", tc.name)
		}
	}
}
