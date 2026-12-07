package web

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestConsecutiveCollieMsgBoundaryPlanA(t *testing.T) {
	t.Parallel()

	assembledCSS, err := AssembleAppCSS(rawFS)
	if err != nil {
		t.Fatalf("AssembleAppCSS: %v", err)
	}
	assembledJS, err := AssembleAppJS(rawFS)
	if err != nil {
		t.Fatalf("AssembleAppJS: %v", err)
	}
	demoCSS, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.css"))
	if err != nil {
		t.Fatalf("read docs/demo/app.css: %v", err)
	}

	desktopContRe := regexp.MustCompile(`(?s)#v-collie \.thread > \.say:not\(\.working-row\) \+ \.say\.cont\s*\{\s*--say-cont-pt:\s*(\d+)px;\s*margin-top:\s*calc\((\d+)px - var\(--thread-gap\)\);\s*padding-top:\s*var\(--say-cont-pt\);\s*\}`)
	mobileContRe := regexp.MustCompile(`(?s)@media\s*\(max-width:\s*760px\)\s*\{[^@]*?#v-collie \.thread > \.say:not\(\.working-row\) \+ \.say\.cont\s*\{\s*--say-cont-pt:\s*(\d+)px;\s*margin-top:\s*calc\((\d+)px - var\(--thread-gap\)\);\s*\}`)
	hairlineRe := regexp.MustCompile(`(?m)^#v-collie \.thread > \.say:not\(\.working-row\) \+ \.say\.cont::after\s*\{([^}]*)\}`)
	activeThreadCompRe := regexp.MustCompile(`(?s)#v-collie \.thread > \.say:not\(\.working-row\) \+ \.say\.cont\.in-active-thread::before\s*\{([^}]*)\}`)
	forcedColorsRe := regexp.MustCompile(`(?s)@media\s*\(forced-colors:\s*active\)\s*\{[^@]*?#v-collie \.thread > \.say:not\(\.working-row\) \+ \.say\.cont::after\s*\{([^}]*)\}`)
	hoverFlickerRe := regexp.MustCompile(`(?s)(?::hover|:focus-within)[^{]*\.say\.cont::after`)
	leakedContRe := regexp.MustCompile(`(?m)^(?:\.thread\s*>\s*)?\.say\.cont\s*\{`)

	// Minimalist Plan A must never emit or style meta header rows or left-rail anchor dots.
	jsSrc := string(assembledJS)
	for _, forbidden := range []string{"msg-meta-row", "cont-anchor"} {
		if strings.Contains(jsSrc, forbidden) {
			t.Fatalf("web/app.js must omit minimalist-cut class %q", forbidden)
		}
	}

	for _, tc := range []struct {
		name string
		css  string
	}{
		{"web/app.css", string(assembledCSS)},
		{"docs/demo/app.css", string(demoCSS)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			css := tc.css
			noComments := stripCSSComments(css)

			for _, forbidden := range []string{".msg-meta-row", ".cont-anchor"} {
				if strings.Contains(noComments, forbidden) {
					t.Fatalf("%s must omit minimalist-cut selector %q", tc.name, forbidden)
				}
			}
			if leakedContRe.MatchString(noComments) {
				t.Fatalf("%s must scope consecutive .say.cont rules to #v-collie .thread adjacent siblings", tc.name)
			}

			// 1. Desktop spacing clears 21px floating .msg-acts with breathing room above & below hairline.
			dm := desktopContRe.FindStringSubmatch(noComments)
			if len(dm) < 3 {
				t.Fatalf("%s missing desktop #v-collie .thread > .say:not(.working-row) + .say.cont rule", tc.name)
			}
			deskPadTop, _ := strconv.Atoi(dm[1])
			deskAbove, _ := strconv.Atoi(dm[2])
			if deskAbove < 26 || deskAbove > 28 {
				t.Fatalf("%s desktop gap above hairline must be 26-28px (clears 21px .msg-acts), got %dpx", tc.name, deskAbove)
			}
			if deskPadTop < 16 || deskPadTop > 18 {
				t.Fatalf("%s desktop padding-top below hairline must be 16-18px, got %dpx", tc.name, deskPadTop)
			}

			// 2. Mobile <=760px compacts cleanly while still clearing 21-22px .msg-acts without overflow.
			mm := mobileContRe.FindStringSubmatch(noComments)
			if len(mm) < 3 {
				t.Fatalf("%s missing @media (max-width: 760px) .say.cont spacing override", tc.name)
			}
			mobPadTop, _ := strconv.Atoi(mm[1])
			mobAbove, _ := strconv.Atoi(mm[2])
			if mobAbove < 22 || mobAbove > 26 {
				t.Fatalf("%s mobile gap above hairline must be 22-26px (clears mobile .msg-acts), got %dpx", tc.name, mobAbove)
			}
			if mobPadTop < 14 || mobPadTop > 18 {
				t.Fatalf("%s mobile padding-top below hairline must be 14-18px, got %dpx", tc.name, mobPadTop)
			}

			// 3. 1px body-column-aligned fading hairline on ::after (never crosses avatar rail, no scroll ghosting).
			hm := hairlineRe.FindStringSubmatch(noComments)
			if len(hm) < 2 {
				t.Fatalf("%s missing 1px hairline rule on .say:not(.working-row) + .say.cont::after", tc.name)
			}
			hBody := hm[1]
			for _, want := range []string{
				"position: absolute;",
				"top: 0;",
				"left: calc(var(--say-av, 26px) + var(--say-gap, 12px));",
				"right: 0;",
				"height: 1px;",
				"pointer-events: none;",
				"linear-gradient(",
				"var(--line-2)",
				"var(--line)",
			} {
				if !strings.Contains(hBody, want) {
					t.Fatalf("%s hairline ::after missing %q in:\n%s", tc.name, want, hBody)
				}
			}
			for _, bad := range []string{"transition:", "animation:", "transform:", "will-change:"} {
				if strings.Contains(hBody, bad) {
					t.Fatalf("%s hairline ::after must stay static without %q (prevents scroll ghosting)", tc.name, bad)
				}
			}
			if hoverFlickerRe.MatchString(noComments) {
				t.Fatalf("%s hairline ::after must not toggle on hover/focus", tc.name)
			}

			// 4. Active-thread ::before rail indicator must coexist without collision and offset by padding-top.
			am := activeThreadCompRe.FindStringSubmatch(noComments)
			if len(am) < 2 || !strings.Contains(am[1], "top: calc(var(--say-cont-pt, 17px) + 4px);") {
				t.Fatalf("%s missing active-thread ::before top compensation for .say.cont padding-top", tc.name)
			}

			// 5. High-contrast forced-colors fallback and theme token coverage across light/dark + 6 coats.
			if !forcedColorsRe.MatchString(noComments) {
				t.Fatalf("%s missing @media (forced-colors: active) fallback for consecutive hairline", tc.name)
			}
			for _, coatSel := range []string{
				`:root[data-coat="shiba"]`,
				`:root[data-coat="husky"]`,
				`:root[data-coat="russian-blue"]`,
				`:root[data-coat="ragdoll"]`,
				`:root[data-coat="black-cat"]`,
				`:root[data-theme="dark"]`,
				`:root[data-theme="dark"][data-coat="shiba"]`,
				`:root[data-theme="dark"][data-coat="husky"]`,
				`:root[data-theme="dark"][data-coat="russian-blue"]`,
				`:root[data-theme="dark"][data-coat="ragdoll"]`,
				`:root[data-theme="dark"][data-coat="black-cat"]`,
			} {
				idx := strings.Index(noComments, coatSel+" {")
				if idx < 0 {
					t.Fatalf("%s missing theme block %s", tc.name, coatSel)
				}
				end := strings.Index(noComments[idx:], "}")
				if end < 0 {
					t.Fatalf("%s unterminated theme block %s", tc.name, coatSel)
				}
				blk := noComments[idx : idx+end]
				if !strings.Contains(blk, "--line:") || !strings.Contains(blk, "--line-2:") {
					t.Fatalf("%s theme block %s must define both --line and --line-2 for hairline gradient", tc.name, coatSel)
				}
			}
		})
	}
}
