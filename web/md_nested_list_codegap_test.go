package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMarkdownNestedListsAndCodeBlockSpacing verifies that:
//  1. 2-space, 3-space, 4-space, and tab-indented unordered/ordered lists parse
//     into true nested <ul>/<ol> trees instead of flattening to level 1.
//  2. Fenced code blocks indented inside (or tightly attached to) list items
//     stay bound inside their owning <li> without breaking the parent list stack,
//     while standalone top-level fences after a blank line remain outside lists.
//  3. Code block micro-bars (.md-code-bar) live inside .md-code-surface with
//     tight spacing relative to preceding prose and list items.
//  4. Streaming splitSafeMarkdownStream, plain-text copy, task lists, callouts,
//     tables, metrics, and steps stay regression-free.
func TestMarkdownNestedListsAndCodeBlockSpacing(t *testing.T) {
	t.Parallel()

	appJS := string(AppJS())
	appCSS := string(AppCSS())
	demoAppBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.js"))
	if err != nil {
		t.Fatalf("read docs/demo/app.js: %v", err)
	}
	demoCSSBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.css"))
	if err != nil {
		t.Fatalf("read docs/demo/app.css: %v", err)
	}

	// 1. Static CSS contracts across web and synced docs/demo bundles.
	for _, pair := range []struct {
		name string
		src  string
	}{
		{"web/app.css", appCSS},
		{"docs/demo/app.css", string(demoCSSBytes)},
	} {
		if !strings.Contains(pair.src, ".msg.assistant ol:not([class]) {\n  --ol-start: 0;\n  counter-reset: cm-ol var(--ol-start, 0);\n}") {
			t.Fatalf("%s must reset --ol-start: 0 on nested ordered lists", pair.name)
		}
		if !strings.Contains(pair.src, ".msg.assistant :is(ul, ol):not([class]) :is(ul, ol):not([class]) > li {") {
			t.Fatalf("%s missing compact nested list item rhythm", pair.name)
		}
		if !strings.Contains(pair.src, ".msg.assistant > :is(p, ul, ol) + .md-code {\n  margin-top: -.45em;\n}") {
			t.Fatalf("%s missing tight top spacing for code blocks following prose or lists", pair.name)
		}
		if !strings.Contains(pair.src, ":is(.msg, .td-text, .mem-body, .fv-md, .rv-md) li > .md-code {\n  margin: 5px 0 8px;\n}") {
			t.Fatalf("%s missing tight list-item code block margins", pair.name)
		}
		if strings.Contains(pair.src, ".md-code:has(") {
			t.Fatalf("%s must not introduce forbidden .md-code:has() selector", pair.name)
		}
		if strings.Contains(pair.src, ".md-code-head") {
			t.Fatalf("%s must not reintroduce legacy .md-code-head bar", pair.name)
		}
	}
	if !strings.Contains(string(demoAppBytes), "measureMdIndent") {
		t.Fatalf("docs/demo/app.js out of sync with web/js/19-markdown-visuals.js (missing measureMdIndent)")
	}

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	if err := os.WriteFile(appJSPath, []byte(appJS), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");

const appSrc = fs.readFileSync(process.argv[1], "utf8");

function makeStubEl() {
  const noop = () => {};
  return {
    hidden: false,
    className: "",
    dataset: {},
    style: { setProperty: noop },
    classList: { add: noop, remove: noop, toggle: noop, contains: () => false },
    setAttribute: noop,
    getAttribute: () => "",
    addEventListener: noop,
    removeEventListener: noop,
    querySelector: () => makeStubEl(),
    querySelectorAll: () => [],
    append: noop,
    after: noop,
    closest: () => null,
    contains: () => false,
    getBoundingClientRect: () => ({ top: 0, bottom: 0, left: 0, right: 0, width: 0, height: 0 }),
    focus: noop,
    scrollIntoView: noop,
    options: [],
    selectedOptions: [],
    children: [],
  };
}

function makeBaseCtx() {
  const noop = () => {};
  const doc = {
    documentElement: makeStubEl(),
    body: makeStubEl(),
    hidden: false,
    createElement: () => makeStubEl(),
    getElementById: () => makeStubEl(),
    querySelector: () => makeStubEl(),
    querySelectorAll: () => [],
    addEventListener: noop,
    hasFocus: () => false,
  };
  const ctx = {
    console: { log: noop, info: noop, warn: noop, error: noop },
    document: doc,
    window: null,
    location: { hash: "", search: "", pathname: "/", origin: "http://127.0.0.1", hostname: "127.0.0.1" },
    history: { state: {}, replaceState: noop, back: noop },
    navigator: { userAgent: "NodeTest" },
    localStorage: { getItem: () => null, setItem: noop },
    matchMedia: () => ({ matches: false, addEventListener: noop }),
    MutationObserver: class { observe() {} },
    EventSource: class { addEventListener() {} close() {} },
    CSS: { escape: (s) => String(s) },
    URL,
    URLSearchParams,
    performance: { now: () => 0 },
    requestAnimationFrame: () => 0,
    setTimeout: () => 0,
    clearTimeout: noop,
    setInterval: () => 0,
    clearInterval: noop,
    addEventListener: noop,
    removeEventListener: noop,
    dispatchEvent: noop,
    Event,
    HTMLDialogElement: { prototype: {} },
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    fetch: () => Promise.reject(new Error("no network")),
    innerWidth: 1440,
    innerHeight: 900,
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  return ctx;
}

const appCtx = makeBaseCtx();
const marker = "  boot();\n})();";
assert.ok(appSrc.includes(marker), "expected boot() tail in web/app.js");
const instrumented = appSrc.replace(
  marker,
  "  globalThis.__t = { mdRender, splitSafeMarkdownStream, markdownToChatPlainText };\n})();"
);
vm.runInNewContext(instrumented, appCtx, { filename: "web/app.js" });
const { mdRender, splitSafeMarkdownStream, markdownToChatPlainText } = appCtx.__t;

const bt3 = "\x60\x60\x60";

// ─── 2. 2-space, 4-space, tab-indented, and mixed nested lists ───
{
  const md2 = [
    "- **Local paths:**",
    "  - Clean export:",
    "  - Reference export:",
    "- **Summary:**",
    "  - Done",
  ].join("\n");
  assert.equal(
    mdRender(md2),
    "<ul><li><strong>Local paths:</strong><ul><li>Clean export:</li><li>Reference export:</li></ul></li><li><strong>Summary:</strong><ul><li>Done</li></ul></li></ul>",
    "2-space nested unordered list must preserve parent-child <ul> hierarchy"
  );

  const md4 = [
    "- Level 1A",
    "    - Level 2A",
    "        - Level 3A",
    "    - Level 2B",
    "- Level 1B",
  ].join("\n");
  assert.equal(
    mdRender(md4),
    "<ul><li>Level 1A<ul><li>Level 2A<ul><li>Level 3A</li></ul></li><li>Level 2B</li></ul></li><li>Level 1B</li></ul>",
    "4-space 3-level nested unordered list must nest cleanly"
  );

  const mdTab = "- Root\n\t- Child\n\t\t- Leaf";
  assert.equal(
    mdRender(mdTab),
    "<ul><li>Root<ul><li>Child<ul><li>Leaf</li></ul></li></ul></li></ul>",
    "tab-indented list must nest cleanly"
  );

  const mdMixed = [
    "1. Prepare release",
    "   - Run unit tests",
    "   - Build artifacts",
    "     1. Verify light theme",
    "     2. Verify dark theme",
    "2. Tag version",
  ].join("\n");
  assert.equal(
    mdRender(mdMixed),
    "<ol><li>Prepare release<ul><li>Run unit tests</li><li>Build artifacts<ol><li>Verify light theme</li><li>Verify dark theme</li></ol></li></ul></li><li>Tag version</li></ol>",
    "mixed ol -> ul -> ol hierarchy must stay intact"
  );

  const mdStart = [
    "3. Outer third",
    "   1. Inner first",
    "   2. Inner second",
    "4. Outer fourth",
  ].join("\n");
  assert.equal(
    mdRender(mdStart),
    '<ol start="3" style="--ol-start:2"><li>Outer third<ol><li>Inner first</li><li>Inner second</li></ol></li><li>Outer fourth</li></ol>',
    "nested ol inside non-1 start ol must not receive start attribute"
  );

  // Accidental 1-space indent stays sibling at level 0
  const mdOneSpace = "- Alpha\n - Beta";
  assert.equal(
    mdRender(mdOneSpace),
    "<ul><li>Alpha</li><li>Beta</li></ul>",
    "1-space accidental indent stays sibling instead of falsely nesting"
  );

  // Continuation line inside list item stays in <li> without breaking list
  const mdCont = [
    "- First item",
    "  continued detail",
    "  - Child item",
  ].join("\n");
  assert.equal(
    mdRender(mdCont),
    "<ul><li>First item<br>continued detail<ul><li>Child item</li></ul></li></ul>",
    "indented continuation line must remain inside <li>"
  );
}

// ─── 3. Fenced code blocks inside / adjacent to nested lists ───
{
  // 3a) 4-space indented code fences under 2-space nested list items
  const md4Fence = [
    "- **Local paths:**",
    "  - Clean export:",
    "    " + bt3 + "text",
    "    /var/data/exports/sample_clean.csv",
    "    " + bt3,
    "  - Reference export (with labels):",
    "    " + bt3 + "text",
    "    /var/data/exports/sample_ref.csv",
    "    " + bt3,
  ].join("\n");
  const html4 = mdRender(md4Fence);
  assert.equal((html4.match(/<ul>/g) || []).length, 2, "must emit exactly outer <ul> + one nested <ul>: " + html4);
  assert.equal((html4.match(/class="md-code has-tag"/g) || []).length, 2, "must render both 4-space indented code blocks: " + html4);
  assert.ok(html4.includes("<li>Clean export:<div class=\"md-code has-tag\""), "first code block must attach inside first child <li>: " + html4);
  assert.ok(html4.includes("<li>Reference export (with labels):<div class=\"md-code has-tag\""), "second code block must attach inside second child <li>: " + html4);
  assert.ok(html4.includes("<code>/var/data/exports/sample_clean.csv</code>"), "4-space body indent must be stripped from code content: " + html4);

  // 3b) 2-space indented code fences aligned with nested bullets (with blank lines)
  const md2Loose = [
    "- **Local paths:**",
    "",
    "  - Clean export:",
    "",
    "  " + bt3 + "text",
    "  /var/data/exports/sample_clean.csv",
    "  " + bt3,
    "",
    "  - Reference export:",
    "",
    "  " + bt3 + "text",
    "  /var/data/exports/sample_ref.csv",
    "  " + bt3,
  ].join("\n");
  const html2 = mdRender(md2Loose);
  assert.equal((html2.match(/<ul>/g) || []).length, 2, "loose nested list with 2-space fences must stay one nested <ul>: " + html2);
  assert.ok(html2.includes("<li>Clean export:<div class=\"md-code has-tag\""), "first loose code block attaches to child <li>: " + html2);
  assert.ok(html2.includes("<li>Reference export:<div class=\"md-code has-tag\""), "second loose code block attaches to child <li>: " + html2);

  // 3c) 0-space fences directly placed between nested list items stay symmetrically attached
  const mdZeroFence = [
    "- **Local paths:**",
    "  - Clean export:",
    bt3 + "text",
    "/var/data/exports/sample_clean.csv",
    bt3,
    "  - Reference export:",
    bt3 + "text",
    "/var/data/exports/sample_ref.csv",
    bt3,
    "",
    "Follow-up paragraph.",
  ].join("\n");
  const htmlZero = mdRender(mdZeroFence);
  assert.equal((htmlZero.match(/<ul>/g) || []).length, 2, "0-space fences between nested items must not break nested <ul>: " + htmlZero);
  assert.ok(htmlZero.includes("<li>Clean export:<div class=\"md-code has-tag\""), "first 0-space fence attaches to child <li>: " + htmlZero);
  assert.ok(htmlZero.includes("<li>Reference export:<div class=\"md-code has-tag\""), "second 0-space fence attaches symmetrically: " + htmlZero);
  assert.ok(htmlZero.endsWith("</ul></li></ul><p>Follow-up paragraph.</p>"), "paragraph after blank line exits list cleanly: " + htmlZero);

  // 3d) Standalone top-level fence after blank line remains outside list
  const mdStandalone = [
    "- Summary:",
    "  - Item A",
    "  - Item B",
    "",
    bt3 + "go",
    "package main",
    bt3,
  ].join("\n");
  const htmlStandalone = mdRender(mdStandalone);
  assert.ok(htmlStandalone.includes("</ul></li></ul><div class=\"md-code has-tag\""), "standalone code block after blank line must stay outside list: " + htmlStandalone);

  // 3e) Ordered list with indented code blocks keeps single <ol>
  const mdOlCode = [
    "1. Install deps:",
    "   " + bt3 + "sh",
    "   go mod download",
    "   " + bt3,
    "2. Run tests:",
    "   " + bt3 + "sh",
    "   go test ./...",
    "   " + bt3,
  ].join("\n");
  const htmlOlCode = mdRender(mdOlCode);
  assert.equal((htmlOlCode.match(/<ol>/g) || []).length, 1, "ordered list with indented code blocks must stay single <ol>: " + htmlOlCode);
  assert.equal((htmlOlCode.match(/class="md-code has-tag"/g) || []).length, 2, "both code blocks rendered inside <ol> items: " + htmlOlCode);

  // 3f) Indented 4-space fence inside 0-indent outer markdown fence must NOT close outer fence early
  const mdNestedFence = [
    bt3 + "markdown",
    "- Item",
    "    " + bt3 + "text",
    "    hello",
    "    " + bt3,
    bt3,
  ].join("\n");
  const htmlNestedFence = mdRender(mdNestedFence);
  assert.equal((htmlNestedFence.match(/data-code-block/g) || []).length, 1, "outer 0-indent fence must not close on 4-space inner fence: " + htmlNestedFence);
  assert.ok(htmlNestedFence.includes("hello"), "inner fence content preserved inside outer block: " + htmlNestedFence);

  // 3g) Standalone top-level 4-space indented fence (not inside any list) must NOT open a fenced block (CommonMark §4.5)
  const standaloneIndent4 = mdRender("    " + bt3 + "text\n    literal\n    " + bt3);
  assert.ok(!standaloneIndent4.includes("data-code-block"), "standalone 4-space fence outside list must not open a code block: " + standaloneIndent4);
}

// ─── 4. Integrated .md-code-bar inside .md-code-surface ───
{
  const codeHtml = mdRender(bt3 + "text\n/path/to/file.csv\n" + bt3);
  const surfIdx = codeHtml.indexOf('<div class="md-code-surface">');
  const barIdx = codeHtml.indexOf('<div class="md-code-bar">');
  const bodyIdx = codeHtml.indexOf('<div class="md-code-body">');
  assert.ok(surfIdx > 0 && barIdx > surfIdx && bodyIdx > barIdx, "md-code-bar must live inside md-code-surface directly above md-code-body: " + codeHtml);

  const longLines = Array.from({ length: 22 }, (_, i) => "line " + (i + 1)).join("\n");
  const longHtml = mdRender(bt3 + "js\n" + longLines + "\n" + bt3);
  const lSurf = longHtml.indexOf('<div class="md-code-surface">');
  const lBar = longHtml.indexOf('<div class="md-code-bar">');
  const lBody = longHtml.indexOf('<div class="md-code-body">');
  const lFold = longHtml.indexOf('class="md-code-fold-btn"');
  assert.ok(lSurf > 0 && lBar > lSurf && lBody > lBar && lFold > lBody, "foldable code block keeps bar, body, and fold button unified inside md-code-surface: " + longHtml);
}

// ─── 5. Non-regression: task lists, callouts, tables, metrics, steps, streaming, plain text ───
{
  // Nested task list inside regular list
  const mdNestedTask = [
    "- Checklist:",
    "  - [x] Unit tests passed",
    "  - [ ] Screenshots reviewed",
  ].join("\n");
  const htmlNestedTask = mdRender(mdNestedTask);
  assert.ok(htmlNestedTask.includes('<ul><li>Checklist:<ul class="md-task-list">'), "nested task list embeds inside parent <li>: " + htmlNestedTask);

  // Pure task list preserves data-depth
  const mdPureTask = "- [x] Top\n  - [ ] Sub\n    - [x] Deep";
  const htmlPureTask = mdRender(mdPureTask);
  assert.ok(htmlPureTask.startsWith('<ul class="md-task-list">') && htmlPureTask.includes('data-depth="1"') && htmlPureTask.includes('data-depth="2"'), "pure task list keeps flat md-task-list with data-depth: " + htmlPureTask);

  // Callout with nested list
  const mdCallout = [
    "> [!NOTE] Details",
    "> - Outer",
    ">   - Inner",
  ].join("\n");
  const htmlCallout = mdRender(mdCallout);
  assert.ok(htmlCallout.includes('class="md-callout is-note"') && htmlCallout.includes("<ul><li>Outer<ul><li>Inner</li></ul></li></ul>"), "callout supports nested lists: " + htmlCallout);

  // Streaming splitSafeMarkdownStream respects 4-space indented open/closed fences and loose nested lists
  const openIndented = "- Paths:\n  - Clean:\n    " + bt3 + "text\n    /tmp/a.csv";
  const openSplit = splitSafeMarkdownStream(openIndented);
  assert.ok(openSplit.openFence && openSplit.openFence.indent === 4, "stream detects 4-space open fence: " + JSON.stringify(openSplit));

  const closedIndented = openIndented + "\n    " + bt3 + "\n\nNext paragraph.";
  const closedSplit = splitSafeMarkdownStream(closedIndented);
  assert.equal(closedSplit.openFence, null, "stream closes 4-space fence cleanly");
  assert.ok(closedSplit.splitAt > 0 && closedSplit.activeTail.trim() === "Next paragraph.", "stream splits safely after closed nested list");

  const looseNested = "- Parent\n\n  - Child\n\n    " + bt3 + "text\n    val\n    " + bt3;
  const looseSplit = splitSafeMarkdownStream(looseNested);
  assert.equal(looseSplit.splitAt, 0, "stream must not split across blank lines before indented child items or fences");

  // Plain-text copy strips 4-space indented fences and preserves nested list indentation
  const plain = markdownToChatPlainText([
    "- **Local paths:**",
    "  - Clean export:",
    "    " + bt3 + "text",
    "    /var/data/sample_clean.csv",
    "    " + bt3,
  ].join("\n"));
  assert.ok(plain.includes("• Local paths:\n  • Clean export:\n/var/data/sample_clean.csv"), "plain text preserves nested list indent and strips 4-space fence: " + plain);
}

console.log("ALL_MD_NESTED_LIST_CODEGAP_OK");
`

	if out, err := runNodeScript(t, filepath.Join(".."), script, appJSPath); err != nil {
		t.Fatalf("markdown nested list & code gap regression test failed: %v\n%s", err, string(out))
	}
}
