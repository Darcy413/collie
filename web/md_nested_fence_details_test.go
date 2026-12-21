package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMarkdownNestedFenceInDetails verifies that:
//  1. A ```markdown / ```md / ```mdx / ~~~markdown fence containing nested
//     typed fences (e.g. ```swift ... ```) does not prematurely close on the
//     inner closing fence, preventing </details> from being swallowed.
//  2. Standard 4-backtick outer fences continue to work unchanged.
//  3. Non-streaming orphan bare fences right before </details> do not swallow
//     the closing tag, while streaming unclosed fences remain untouched.
//  4. Non-markdown fences keep CommonMark first-close behavior.
//  5. splitSafeMarkdownStream stays aligned during streaming.
func TestMarkdownNestedFenceInDetails(t *testing.T) {
	t.Parallel()

	appJS := string(AppJS())
	demoAppBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.js"))
	if err != nil {
		t.Fatalf("read docs/demo/app.js: %v", err)
	}
	for _, needle := range []string{"isMarkdownFenceInfo", "isNestedFenceOpenLine"} {
		if !strings.Contains(string(demoAppBytes), needle) {
			t.Fatalf("docs/demo/app.js out of sync (run sh scripts/demo.sh); missing %q", needle)
		}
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
    appendChild: noop,
    append: noop,
    after: noop,
    closest: () => null,
    contains: () => false,
    getBoundingClientRect: () => ({ top: 0, bottom: 0, left: 0, right: 0, width: 0, height: 0 }),
    insertBefore: noop,
    remove: noop,
    focus: noop,
    scrollIntoView: noop,
    options: [],
    selectedOptions: [],
    children: [],
    blur: noop,
    click: noop,
    textContent: "",
    innerHTML: "",
  };
}

function makeBaseCtx() {
  const noop = () => {};
  const ctx = {
    console,
    Math,
    Date,
    JSON,
    RegExp,
    Error,
    Promise,
    Map,
    Set,
    WeakMap,
    WeakSet,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Symbol,
    parseInt,
    parseFloat,
    isNaN,
    isFinite,
    encodeURIComponent,
    decodeURIComponent,
    encodeURI,
    decodeURI,
    escape,
    unescape,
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
    document: {
      body: makeStubEl(),
      documentElement: makeStubEl(),
      head: makeStubEl(),
      activeElement: makeStubEl(),
      hidden: false,
      visibilityState: "visible",
      getElementById: () => makeStubEl(),
      querySelector: () => makeStubEl(),
      querySelectorAll: () => [],
      createElement: () => makeStubEl(),
      createTextNode: (t) => ({ nodeValue: String(t || "") }),
      createDocumentFragment: () => makeStubEl(),
      addEventListener: noop,
      removeEventListener: noop,
    },
    location: { href: "http://127.0.0.1/", origin: "http://127.0.0.1", pathname: "/", search: "", hash: "" },
    navigator: { userAgent: "node-test", clipboard: { writeText: async () => {} } },
    history: { pushState: noop, replaceState: noop },
    localStorage: { getItem: () => null, setItem: noop, removeItem: noop },
    sessionStorage: { getItem: () => null, setItem: noop, removeItem: noop },
    matchMedia: () => ({ matches: false, addEventListener: noop, removeEventListener: noop, addListener: noop, removeListener: noop }),
    ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    EventSource: class { addEventListener() {} close() {} },
    CSS: { escape: (s) => String(s) },
    customElements: { define: noop, get: () => undefined },
    Intl,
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
  "  globalThis.__t = { mdRender, splitSafeMarkdownStream };\n})();"
);
vm.runInNewContext(instrumented, appCtx, { filename: "web/app.js" });
const { mdRender, splitSafeMarkdownStream } = appCtx.__t;

const bt3 = "\x60\x60\x60";
const bt4 = "\x60\x60\x60\x60";
const til3 = "~~~";

// 1. Exact reproducer: <details> containing markdown fence with nested swift fence
{
  const md = [
    "<details>",
    "<summary>Draft Preview</summary>",
    "",
    bt3 + "markdown",
    "# Notes",
    "",
    bt3 + "swift",
    "let greeting = \"hello\"",
    bt3,
    "",
    "After snippet",
    bt3,
    "",
    "</details>",
  ].join("\n");

  const html = mdRender(md);
  assert.ok(html.includes('<details class="md-fold"><summary>Draft Preview</summary>'), "details/summary must render cleanly: " + html);
  assert.ok(!html.includes("&lt;details&gt;"), "must not leak escaped <details>");
  assert.ok(!html.includes("&lt;summary&gt;"), "must not leak escaped <summary>");
  assert.ok(!html.includes("&lt;/details&gt;"), "must not trap </details> in code block");
  assert.ok(html.includes("let greeting"), "nested swift code must remain inside the markdown block");
  assert.ok(html.includes("After snippet"), "trailing draft content must remain inside the markdown block");
  assert.equal((html.match(/class="md-code(?:\s|")/g) || []).length, 1, "must produce exactly one code block");
}

// 2. Variants: md, mdx, uppercase MARKDOWN, tilde ~~~markdown, multiple nested blocks
{
  for (const [fence, lang] of [[bt3, "md"], [bt3, "mdx"], [bt3, "MARKDOWN"], [til3, "markdown"]]) {
    const md = [
      "<details><summary>Case " + lang + "</summary>",
      fence + lang,
      fence + "swift",
      "let a = 1",
      fence,
      fence + "json",
      "{\"ok\":true}",
      fence,
      fence,
      "</details>",
    ].join("\n");
    const html = mdRender(md);
    assert.ok(html.includes('<details class="md-fold">'), "details must render for " + lang);
    assert.ok(!html.includes("&lt;/details&gt;"), "must not leak </details> for " + lang);
    assert.equal((html.match(/class="md-code(?:\s|")/g) || []).length, 1, "single code block for " + lang);
    assert.ok(html.includes("let a = 1") && html.includes("ok"), "both nested blocks preserved for " + lang);
  }
}

// 3. Regular 4-backtick outer fence containing 3-backtick swift fence
{
  const md = [
    "<details>",
    "<summary>Four ticks</summary>",
    bt4 + "markdown",
    bt3 + "swift",
    "struct Foo {}",
    bt3,
    bt4,
    "</details>",
  ].join("\n");
  const html = mdRender(md);
  assert.ok(html.includes('<details class="md-fold">'), "4-backtick details must render");
  assert.ok(!html.includes("&lt;/details&gt;"), "4-backtick must not leak </details>");
  assert.equal((html.match(/class="md-code(?:\s|")/g) || []).length, 1, "4-backtick must produce one code block");
}

// 4. Non-streaming orphan bare fence right before </details> does not swallow </details>
{
  const md = [
    "<details>",
    "<summary>Orphan fence</summary>",
    "Some text",
    bt3,
    "</details>",
  ].join("\n");
  const html = mdRender(md);
  assert.ok(html.includes('<details class="md-fold"><summary>Orphan fence</summary>'), "orphan fence must not break details");
  assert.ok(!html.includes("&lt;/details&gt;"), "orphan fence must not swallow </details>");
}

// 5. Streaming mode: unclosed fence remains open and does NOT trigger orphan </details> guard
{
  const mdStream = [
    "<details>",
    "<summary>Streaming</summary>",
    bt3 + "swift",
    "let x = 1",
    "</details>",
  ].join("\n");
  const html = mdRender(mdStream, { streaming: true });
  assert.ok(html.includes("let x = 1"), "streaming fence content must remain intact");
  assert.ok(html.includes("&lt;/details&gt;"), "streaming unclosed typed fence must stay open");
}

// 6. Normal non-markdown fence keeps CommonMark first-close behavior
{
  const md = [
    bt3 + "python",
    "print(1)",
    bt3 + "swift",
    "print(2)",
    bt3,
    "outside text",
  ].join("\n");
  const html = mdRender(md);
  assert.equal((html.match(/class="md-code(?:\s|")/g) || []).length, 1, "python fence closes on first bare fence");
  assert.ok(html.includes("<p>outside text</p>"), "text after closing fence renders as paragraph");
}

// 7. Streaming splitSafeMarkdownStream keeps outer markdown fence open across nested swift fence
{
  const partial = [
    bt3 + "markdown",
    bt3 + "swift",
    "let y = 2",
    bt3,
    "",
    "still inside outer markdown",
  ].join("\n");
  const split = splitSafeMarkdownStream(partial);
  assert.ok(split.openFence, "outer markdown fence must still be open after inner swift close");
  assert.equal(split.splitAt, 0, "must not freeze prefix mid-markdown fence");

  const closed = partial + "\n" + bt3 + "\n\nNext paragraph";
  const splitClosed = splitSafeMarkdownStream(closed);
  assert.equal(splitClosed.openFence, null, "outer markdown fence must close on matching outer close");
  assert.ok(splitClosed.splitAt > 0, "safe split must advance after outer markdown fence closes");
}

console.log("OK: nested markdown fence inside <details> verified");
`
	if out, err := runNodeScript(t, filepath.Join(".."), script, appJSPath); err != nil {
		t.Fatalf("node verification failed: %v\n%s", err, string(out))
	}
}
