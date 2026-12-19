package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAvatarTopicPillCenterlineAlign verifies that pure topic-bar pills
// (.re.is-topic-bar:not(.is-topic-cont):not(.is-topic-with-quote)) use block-level
// flex layout instead of inline-flex so browser anonymous inline line-box baseline
// struts do not push the pill down relative to the Collie avatar on desktop or
// mobile, and optically hang left by their left padding (-7px desktop / -6px mobile)
// so the inner topic dot aligns flush with the assistant body text left edge without
// overflowing or colliding with the avatar. It also checks that non-topic messages
// and .say.cont remain untouched.
func TestAvatarTopicPillCenterlineAlign(t *testing.T) {
	t.Parallel()

	demoCSSBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.css"))
	if err != nil {
		t.Fatalf("read docs/demo/app.css: %v", err)
	}

	targets := []struct {
		name string
		src  string
	}{
		{"AppCSS", string(AppCSS())},
		{"docs/demo/app.css", string(demoCSSBytes)},
	}

	for _, tc := range targets {
		src := tc.src
		// 1. Pure topic pill overrides inline-flex with display: flex so it never
		// acquires an inline line-box baseline offset inside .msg.assistant, and
		// hangs left by its 7px left padding to optically align the inner dot.
		wantPureFlex := "#v-collie :where(.say:not(.is-same-topic)) .re.is-topic-bar:where(:not(.is-topic-cont):not(.is-topic-with-quote)) {\n  display: flex;\n  max-width: calc(100% + 7px);\n  margin: 0 0 6px -7px;\n}"
		if !strings.Contains(src, wantPureFlex) {
			t.Errorf("%s: missing display: flex + optical left-hang override on pure .re.is-topic-bar", tc.name)
		}

		// 2. Quoted topic pill also stays block-level flex with matching optical left-hang.
		wantWithQuoteFlex := "#v-collie .re.is-topic-bar.is-topic-with-quote {\n  display: flex;\n  align-items: center;\n  gap: 6px;\n  width: fit-content;\n  max-width: calc(100% + 7px);\n  min-width: 0;\n  margin: 0 0 6px -7px;"
		if !strings.Contains(src, wantWithQuoteFlex) {
			t.Errorf("%s: missing display: flex + optical left-hang on .re.is-topic-bar.is-topic-with-quote", tc.name)
		}

		// 2b. Mobile <= 760px tightens left padding/overhang to 6px while setting
		// --say-gap: 10px so the inner dot remains flush at 0px with a 4px breathing
		// gap beside the 22px avatar.
		wantMobilePad := "#v-collie :where(.say:not(.is-same-topic)) .re.is-topic-bar:where(:not(.is-topic-cont):not(.is-topic-with-quote)),\n  #v-collie .re.is-topic-bar.is-topic-with-quote .re-topic-pill { padding-left: 6px; padding-right: 7.5px; }"
		wantMobileHang := "#v-collie :where(.say:not(.is-same-topic)) .re.is-topic-bar:where(:not(.is-topic-cont):not(.is-topic-with-quote)),\n  #v-collie .re.is-topic-bar.is-topic-with-quote { margin-left: -6px; max-width: calc(100% + 6px); }"
		wantMobileGap := "#v-collie {\n    --say-av: 22px;\n    --say-gap: 10px;\n  }"
		if !strings.Contains(src, wantMobilePad) || !strings.Contains(src, wantMobileHang) {
			t.Errorf("%s: missing mobile 6px optical left-hang rules on promoted topic pills", tc.name)
		}
		if !strings.Contains(src, wantMobileGap) {
			t.Errorf("%s: missing mobile --say-gap: 10px breathing token beside 22px avatar", tc.name)
		}

		// 3. Avatar sits flush at top when message carries a quote/topic bar,
		// while plain messages keep their 2px optical offset for the first line.
		if !strings.Contains(src, "#v-collie .say.has-quote > .avatar { margin-top: 0; }") {
			t.Errorf("%s: missing #v-collie .say.has-quote > .avatar { margin-top: 0; }", tc.name)
		}
		if !strings.Contains(src, ".avatar { width: var(--say-av, 26px); height: var(--say-av, 26px); border-radius: 8px; border: 1px solid var(--line); display: grid; place-items: center; background: var(--bg); margin-top: 2px; }") {
			t.Errorf("%s: default .avatar margin-top: 2px changed unexpectedly", tc.name)
		}

		// 4. Desktop/mobile topic-bar top margins match avatar heights:
		//    desktop: 26px avatar (cy 13.0) vs 2px + 21.4px pill (cy 12.7) -> |Δcy| <= 0.5px
		//    mobile:  22px avatar (cy 11.0) vs 0px + 21.4px pill (cy 10.7) -> |Δcy| <= 0.5px
		if !strings.Contains(src, "#v-collie .say:not(.is-same-topic):not(.cont) .msg.assistant > .re.is-topic-bar:where(:not(.is-topic-cont)):first-child { margin-top: 2px; }") {
			t.Errorf("%s: missing desktop margin-top: 2px for first-child topic bar", tc.name)
		}
		if !strings.Contains(src, "#v-collie .say:not(.is-same-topic):not(.cont) .msg.assistant > .re.is-topic-bar:where(:not(.is-topic-cont)):first-child { margin-top: 0; }") {
			t.Errorf("%s: missing mobile margin-top: 0 for first-child topic bar", tc.name)
		}

		// 5. Continuation rows without visible avatars stay untouched.
		if !strings.Contains(src, ".say.cont .avatar { border-color: transparent; background: none; visibility: hidden; }") {
			t.Errorf("%s: .say.cont .avatar hidden rule changed unexpectedly", tc.name)
		}
	}
}
