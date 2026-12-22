package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPeerDetailSafeBasicMarkdownVM(t *testing.T) {
	appJS := string(AppJS())
	appCSS := string(AppCSS())
	i18nBytes, err := rawFS.ReadFile("i18n.js")
	if err != nil {
		t.Fatalf("read web/i18n.js: %v", err)
	}
	demoAppBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.js"))
	if err != nil {
		t.Fatalf("read docs/demo/app.js: %v", err)
	}
	demoCSSBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.css"))
	if err != nil {
		t.Fatalf("read docs/demo/app.css: %v", err)
	}

	for _, pair := range []struct {
		name string
		src  string
	}{
		{"web/app.js", appJS},
		{"docs/demo/app.js", string(demoAppBytes)},
	} {
		for _, needle := range []string{
			"mdUntrustedBasicCache",
			"function sanitizeBasicHttpUrl(",
			"md(bodyText, { untrustedBasic: true })",
		} {
			if !strings.Contains(pair.src, needle) {
				t.Fatalf("%s missing expected safe-markdown contract %q", pair.name, needle)
			}
		}
	}
	for _, pair := range []struct {
		name string
		css  string
	}{
		{"web/app.css", appCSS},
		{"docs/demo/app.css", string(demoCSSBytes)},
	} {
		for _, needle := range []string{
			".ev-peer-detail-body {",
			"overflow-x: hidden;",
			".ev-peer-detail-body pre {",
			".ev-peer-detail-body .md-table {",
		} {
			if !strings.Contains(pair.css, needle) {
				t.Fatalf("%s missing expected compact peer markdown CSS %q", pair.name, needle)
			}
		}
	}

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	i18nJSPath := filepath.Join(tmpDir, "i18n.js")
	if err := os.WriteFile(appJSPath, []byte(appJS), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	if err := os.WriteFile(i18nJSPath, i18nBytes, 0o600); err != nil {
		t.Fatalf("write i18n.js: %v", err)
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");

const i18nSrc = fs.readFileSync(process.argv[1], "utf8");
const appSrc = fs.readFileSync(process.argv[2], "utf8");

function makeClassList() {
  const set = new Set();
  return {
    add: (...cs) => cs.forEach((c) => c && set.add(c)),
    remove: (...cs) => cs.forEach((c) => set.delete(c)),
    toggle: (c, f) => { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); return on; },
    contains: (c) => set.has(c),
  };
}

function makeStubEl(id = "") {
  const noop = () => {};
  const attrs = new Map();
  return {
    id,
    tagName: "DIV",
    hidden: false,
    disabled: false,
    open: false,
    value: "",
    textContent: "",
    innerHTML: "",
    className: "",
    title: "",
    dataset: {},
    style: { setProperty: noop, removeProperty: noop },
    classList: makeClassList(),
    setAttribute(k, v) { attrs.set(k, String(v)); },
    getAttribute(k) { return attrs.get(k) || ""; },
    removeAttribute(k) { attrs.delete(k); },
    hasAttribute(k) { return attrs.has(k); },
    addEventListener: noop,
    removeEventListener: noop,
    querySelector: () => makeStubEl(),
    querySelectorAll: () => [],
    appendChild: noop,
    append: noop,
    after: noop,
    closest: () => null,
    contains: () => false,
    getBoundingClientRect: () => ({ top: 0, bottom: 0, left: 0, right: 0, width: 400, height: 400 }),
    insertBefore: noop,
    remove: noop,
    focus: noop,
    blur: noop,
    click: noop,
    scrollIntoView: noop,
    options: [],
    selectedOptions: [],
    children: [],
  };
}

const bySel = new Map();
function getEl(sel) {
  if (!bySel.has(sel)) {
    const el = makeStubEl(String(sel).replace(/^#/, ""));
    el.parentElement = makeStubEl(sel + ":parent");
    bySel.set(sel, el);
  }
  return bySel.get(sel);
}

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
  URL,
  URLSearchParams,
  TextDecoder,
  TextEncoder,
  Uint8Array,
  AbortController,
  Intl,
  performance: { now: () => 1000 },
  requestAnimationFrame: () => 0,
  cancelAnimationFrame: noop,
  setTimeout: () => 0,
  clearTimeout: noop,
  setInterval: () => 0,
  clearInterval: noop,
  queueMicrotask,
  addEventListener: noop,
  removeEventListener: noop,
  dispatchEvent: noop,
  Event: class Event { constructor(t) { this.type = t; } },
  CustomEvent: class CustomEvent { constructor(t, d) { this.type = t; this.detail = d?.detail; } },
  HTMLDialogElement: { prototype: {} },
  HTMLElement: { prototype: {} },
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  getSelection: () => ({ isCollapsed: true, toString: () => "" }),
  fetch: () => Promise.reject(new Error("no network")),
  innerWidth: 1280,
  innerHeight: 860,
  visualViewport: { height: 860, offsetTop: 0, addEventListener: noop },
  document: {
    body: makeStubEl("body"),
    documentElement: makeStubEl("html"),
    head: makeStubEl("head"),
    activeElement: makeStubEl("active"),
    hidden: false,
    visibilityState: "visible",
    hasFocus: () => true,
    getElementById: (id) => getEl("#" + id),
    querySelector: (s) => getEl(s),
    querySelectorAll: () => [],
    createElement: (tag) => makeStubEl(tag),
    createTextNode: (t) => ({ nodeValue: String(t || "") }),
    createDocumentFragment: () => makeStubEl("frag"),
    addEventListener: noop,
    removeEventListener: noop,
  },
  location: { href: "http://127.0.0.1:7788/#/collie", origin: "http://127.0.0.1:7788", hostname: "127.0.0.1", protocol: "http:", pathname: "/", search: "", hash: "#/collie" },
  navigator: { language: "zh-CN", languages: ["zh-CN"], userAgent: "node-test", clipboard: { writeText: async () => {} } },
  history: { state: null, pushState: noop, replaceState: noop, back: noop },
  localStorage: { getItem: () => null, setItem: noop, removeItem: noop },
  sessionStorage: { getItem: () => null, setItem: noop, removeItem: noop },
  matchMedia: () => ({ matches: false, addEventListener: noop, removeEventListener: noop }),
  ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
  IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  EventSource: class { addEventListener() {} close() {} },
  CSS: { escape: (s) => String(s), supports: () => false },
  customElements: { define: noop, get: () => undefined },
};
ctx.window = ctx;
ctx.globalThis = ctx;

vm.runInNewContext(i18nSrc, ctx, { filename: "web/i18n.js" });
const marker = "  boot();\n})();";
assert.ok(appSrc.includes(marker), "expected boot() tail in web/app.js");
const instrumented = appSrc.replace(
  marker,
  "  globalThis.__t = { md, mdRender, buildSuperEventItem, peerEventExpandedIds, peerEventBodyCache, setSup: (s) => { sup = normSup(s); }, setState: (s) => { state = s; } };\n})();"
);
vm.runInNewContext(instrumented, ctx, { filename: "web/app.js" });
ctx.CollieI18n.setLang("zh");
const T = ctx.__t;

// Seed active local worker & chat entry to verify untrusted mode never links local workers or #eID entries.
T.setSup({
  router: { status: "idle", alive: true },
  entries: [
    { id: "e123", role: "collie", text: "Earlier decision card", options: ["Approve", "Hold"], at: "2026-12-22T10:00:00Z" },
  ],
  workers: [
    { name: "worker-alpha", label: "Alpha Builder", kind: "codex", status: "working", pane_id: "w1:p1" },
  ],
});
T.setState({
  agents: [
    { pane_id: "w1:p1", name: "worker-alpha", kind: "codex", is_agent: true, status: "working" },
  ],
});

const bt3 = "\x60\x60\x60";

// ─── 1. Basic safe Markdown rendering allowlist ───
{
  const basicInput = [
    "# Section Title",
    "### Sub Title",
    "",
    "Paragraph with **bold text**, *italic*, _also italic_, ~~removed~~, and \x60inline_code()\x60.",
    "",
    "1. First **ordered** step with \x60flag=true\x60",
    "   continuation line on step 1",
    "2. Second ordered step",
    "",
    "- Bullet one",
    "+ Bullet two",
    "  * Nested bullet",
    "",
    "> Quoted note line",
    "> [!NOTE] Quiet quote without callout card",
    "",
    bt3 + "go",
    "func add(a, b int) int { return a + b }",
    bt3,
    "",
    "| Field | Count | Align |",
    "| :--- | ---: | :-: |",
    "| alpha | 42 | ok |",
    "",
    "Visit [Project Docs](https://example.com/docs?v=1&lang=zh) or http://example.org/status and https://github.com/org/repo/pull/99.",
  ].join("\n");

  const html = T.md(basicInput, { untrustedBasic: true });

  // Headings
  assert.ok(html.includes("<h2>Section Title</h2>"), "renders # heading: " + html);
  assert.ok(html.includes("<h4>Sub Title</h4>"), "renders ### heading: " + html);

  // Inline emphasis & inline code
  assert.ok(html.includes("<strong>bold text</strong>"), "renders **bold**: " + html);
  assert.ok(html.includes("<em>italic</em>"), "renders *italic*: " + html);
  assert.ok(html.includes("<em>also italic</em>"), "renders _italic_: " + html);
  assert.ok(html.includes("<del>removed</del>"), "renders ~~del~~: " + html);
  assert.ok(html.includes("<code>inline_code()</code>"), "renders inline code: " + html);

  // Lists
  assert.ok(html.includes("<ol><li>First <strong>ordered</strong> step with <code>flag=true</code><br>continuation line on step 1</li><li>Second ordered step</li></ol>"), "renders ordered list with continuation: " + html);
  assert.ok(html.includes("<ul><li>Bullet one</li><li>Bullet two<ul><li>Nested bullet</li></ul></li></ul>"), "renders unordered + nested list: " + html);

  // Blockquotes (no .md-callout box chrome)
  assert.ok(html.includes("<blockquote>"), "renders blockquote: " + html);
  assert.ok(!html.includes("md-callout"), "does not promote > [!NOTE] to boxed callout: " + html);

  // Ordinary code block (<pre><code>, no floating copy/fold toolbar)
  assert.ok(html.includes('<pre><code data-lang="go">func add(a, b int) int { return a + b }</code></pre>'), "renders clean pre/code block: " + html);
  assert.ok(!html.includes("md-code-bar") && !html.includes("data-copy-code"), "omits heavy code toolbar in untrustedBasic: " + html);

  // Basic table (semantic table inside .md-table scroll wrapper, no floating copy toolbar)
  assert.ok(html.includes('<div class="md-table"'), "wraps table in scrollable .md-table: " + html);
  assert.ok(html.includes("<table><thead><tr>") && html.includes("<tbody><tr>"), "renders semantic table: " + html);
  assert.ok(html.includes('<th scope="col">Field</th>'), "renders col header: " + html);
  assert.ok(html.includes('style="text-align:right"'), "preserves table alignment: " + html);
  assert.ok(!html.includes("data-copy-table") && !html.includes("md-float-acts"), "omits floating table toolbar in untrustedBasic: " + html);

  // Safe http:// and https:// links with target="_blank" rel="noopener noreferrer" (and no SVG entity pill)
  assert.ok(html.includes('<a href="https://example.com/docs?v=1&amp;lang=zh" target="_blank" rel="noopener noreferrer">Project Docs</a>'), "renders safe https markdown link: " + html);
  assert.ok(html.includes('href="http://example.org/status" target="_blank" rel="noopener noreferrer"'), "autolinks safe http URL: " + html);
  assert.ok(html.includes('href="https://github.com/org/repo/pull/99" target="_blank" rel="noopener noreferrer"'), "autolinks GitHub URL safely: " + html);
  assert.ok(!html.includes("entity-pill") && !html.includes("<svg"), "does not emit SVG entity pill in untrustedBasic: " + html);
}

// ─── 2. XSS, privileged fence, protocol, tracking image, local path, #eID & worker escape protection ───
{
  const hostileInput = [
    "Raw script: <script>alert('xss')</script>",
    "Raw img: <img src=x onerror=alert(1)>",
    "Raw svg: <svg onload=alert(2)><circle r=5/></svg>",
    "Raw details: <details open ontoggle=alert(3)><summary>Trap</summary>Body</details>",
    "Raw kbd/br/iframe: <kbd>Ctrl</kbd> <br> <iframe src=\"https://evil.example\"></iframe>",
    "",
    "Bad schemes: [js1](javascript:alert(1)) [js2](JAVASCRIPT:alert(2)) [js3](javascript:https://example.com) [data](data:text/html,<script>alert(4)</script>) [file](file:///etc/passwd) [vb](vbscript:msgbox(1))",
    "Attr breakout attempt: [quote](https://example.com/\"onclick=\"alert(5)) [angle](<javascript:alert(6)>)",
    "",
    "Images disabled: ![pixel](https://tracker.example/1x1.gif) ![](https://tracker.example/empty.png) ![local](/etc/passwd.png) ![rel](./secret.png)",
    "",
    "Local cite & hash routes disabled: [cite](#e123) [pane](#/p/w1:p1) [workerHash](#/w/worker-alpha)",
    "Local paths disabled: /etc/passwd /Users/demo/app.go:42 \x60/etc/hosts\x60 \x60web/app.js#L15\x60 [openLocal](/etc/shadow) ./config.yaml",
    "Local worker names disabled: worker-alpha and \x60worker-alpha\x60",
    "",
    bt3 + "html-card title=\"Trap\"",
    "<script>window.top.alert('card')</script>",
    bt3,
    "",
    bt3 + "html preview",
    "<img src=x onerror=alert('preview')>",
    bt3,
    "",
    bt3 + "svg",
    "<svg xmlns=\"http://www.w3.org/2000/svg\" onload=\"alert('svg')\"></svg>",
    bt3,
    "",
    bt3 + "mermaid",
    "graph TD; A-->B;",
    bt3,
    "",
    bt3 + "metrics",
    "QPS: 9999",
    bt3,
    "",
    bt3 + "steps",
    "[x] Compromised step",
    bt3,
  ].join("\n");

  // Pass includePathImages & basePath alongside untrustedBasic to verify untrustedBasic strictly overrides both.
  const safeHtml = T.md(hostileInput, { untrustedBasic: true, includePathImages: true, basePath: "/workspace/project" });

  const forbiddenSubstrings = [
    "<script",
    "<img",
    "<svg",
    "<iframe",
    "<details",
    "<summary",
    "<kbd",
    "<mark",
    "<button",
    'href="javascript:',
    'href="JAVASCRIPT:',
    'href="data:',
    'href="file:',
    'href="vbscript:',
    'href="#',
    "rv-card",
    "rv-html-card",
    "rv-svg",
    "rv-mermaid",
    "data-rv-kind",
    "md-metrics",
    "md-steps",
    "md-gallery",
    "md-img-btn",
    "md-thumb",
    "data-img",
    "data-thumb-path",
    "cite-pill",
    "data-goto",
    "worker-link",
    "data-open-worker",
    "fpath",
    "code-link",
    "data-path=",
    "data-open-file",
    "data-raw-path",
  ];
  for (const bad of forbiddenSubstrings) {
    assert.equal(safeHtml.includes(bad), false, "untrustedBasic output MUST NOT contain " + JSON.stringify(bad) + "\nGot:\n" + safeHtml);
  }

  // Structural tag & attribute allowlist audit across every real HTML element in safeHtml.
  const allowedTags = new Set(["p", "br", "h2", "h3", "h4", "h5", "h6", "ul", "ol", "li", "blockquote", "pre", "code", "div", "table", "thead", "tbody", "tr", "th", "td", "hr", "strong", "em", "del", "a"]);
  for (const m of safeHtml.matchAll(/<([a-zA-Z][a-zA-Z0-9]*)\b([^>]*)>/g)) {
    const tag = m[1].toLowerCase();
    const attrs = m[2] || "";
    assert.ok(allowedTags.has(tag), "disallowed HTML tag <" + tag + "> in untrustedBasic output: " + m[0]);
    assert.equal(/\bon[a-z]+\s*=/i.test(attrs), false, "event handler attribute leaked in <" + tag + ">: " + m[0]);
    if (tag === "a") {
      assert.ok(attrs.includes('target="_blank"') && attrs.includes('rel="noopener noreferrer"'), "<a> missing safe external target/rel: " + m[0]);
      const hm = attrs.match(/\bhref="([^"]*)"/);
      assert.ok(hm && /^https?:\/\//i.test(hm[1]), "<a> href must strictly use http(s)://: " + m[0]);
    }
  }

  // Verify degraded plain-text / ordinary <pre><code> representations remain readable and escaped.
  assert.ok(safeHtml.includes("&lt;script&gt;alert(&#39;xss&#39;)&lt;/script&gt;"), "escapes raw <script>");
  assert.ok(safeHtml.includes("&lt;img src=x onerror=alert(1)&gt;"), "escapes raw <img>");
  assert.ok(safeHtml.includes("[js1](javascript:alert(1))"), "degrades javascript: link to plain text");
  assert.ok(safeHtml.includes("[file](file:///etc/passwd)"), "degrades file: link to plain text");
  assert.ok(safeHtml.includes("![pixel](https://tracker.example/1x1.gif)"), "degrades external image to plain text");
  assert.ok(safeHtml.includes("![local](/etc/passwd.png)"), "degrades local image to plain text");
  assert.ok(safeHtml.includes("[cite](#e123)"), "degrades #eID cite link to plain text");
  assert.ok(safeHtml.includes("<code>/etc/hosts</code>"), "keeps inline-code path as plain <code>");
  assert.ok(safeHtml.includes("<code>worker-alpha</code>"), "keeps inline-code worker name as plain <code>");
  assert.ok(safeHtml.includes("<pre><code>&lt;script&gt;window.top.alert(&#39;card&#39;)&lt;/script&gt;</code></pre>"), "degrades html-card fence to escaped <pre><code>");
  assert.ok(safeHtml.includes("<pre><code data-lang=\"xml\">&lt;svg xmlns="), "degrades svg fence to escaped <pre><code>");
  assert.ok(safeHtml.includes("<pre><code>graph TD; A--&gt;B;</code></pre>"), "degrades mermaid fence to escaped <pre><code>");
  assert.ok(safeHtml.includes("<pre><code>QPS: 9999</code></pre>"), "degrades metrics fence to escaped <pre><code>");
  assert.ok(safeHtml.includes("<pre><code>[x] Compromised step</code></pre>"), "degrades steps fence to escaped <pre><code>");
}

// ─── 3. Cache isolation: zero cross-pollution between trusted md() and untrustedBasic md() ───
{
  const dualPayloadA = [
    "Check [card](#e123) by \x60worker-alpha\x60 in /tmp/service.go:18 <kbd>Enter</kbd>",
    "",
    bt3 + "mermaid",
    "graph LR; X-->Y;",
    bt3,
  ].join("\n");

  // Order 1: Trusted first -> Untrusted second
  const trustedFirst = T.md(dualPayloadA);
  assert.ok(trustedFirst.includes("cite-pill"), "trusted mode renders cite-pill");
  assert.ok(trustedFirst.includes("worker-link"), "trusted mode renders worker-link");
  assert.ok(trustedFirst.includes('data-path="/tmp/service.go"'), "trusted mode renders local file link");
  assert.ok(trustedFirst.includes("md-kbd"), "trusted mode renders <kbd>");
  assert.ok(trustedFirst.includes("rv-mermaid"), "trusted mode renders mermaid card");

  const untrustedAfterTrusted = T.md(dualPayloadA, { untrustedBasic: true });
  assert.ok(!untrustedAfterTrusted.includes("cite-pill"), "untrusted cache not polluted by prior trusted render (cite-pill)");
  assert.ok(!untrustedAfterTrusted.includes("worker-link"), "untrusted cache not polluted by prior trusted render (worker-link)");
  assert.ok(!untrustedAfterTrusted.includes("data-path=") && !untrustedAfterTrusted.includes("fpath"), "untrusted cache not polluted by prior trusted render (file)");
  assert.ok(!untrustedAfterTrusted.includes("md-kbd"), "untrusted cache not polluted by prior trusted render (kbd)");
  assert.ok(!untrustedAfterTrusted.includes("rv-mermaid"), "untrusted cache not polluted by prior trusted render (mermaid)");
  assert.equal(T.md(dualPayloadA, { untrustedBasic: true }), untrustedAfterTrusted, "untrusted cache hit stays identical");
  assert.equal(T.md(dualPayloadA, { untrustedBasic: true, noCache: true }), untrustedAfterTrusted, "untrusted noCache matches cached result");

  // Order 2: Untrusted first -> Trusted second
  const dualPayloadB = dualPayloadA.replace("service.go:18", "handler.go:29");
  const untrustedFirst = T.md(dualPayloadB, { untrustedBasic: true });
  assert.ok(!untrustedFirst.includes("cite-pill") && !untrustedFirst.includes("worker-link") && !untrustedFirst.includes("rv-mermaid") && !untrustedFirst.includes("data-path="), "untrusted first render stays restricted");

  const trustedAfterUntrusted = T.md(dualPayloadB);
  assert.ok(trustedAfterUntrusted.includes("cite-pill"), "trusted cache not polluted by prior untrusted render (cite-pill)");
  assert.ok(trustedAfterUntrusted.includes("worker-link"), "trusted cache not polluted by prior untrusted render (worker-link)");
  assert.ok(trustedAfterUntrusted.includes('data-path="/tmp/handler.go"'), "trusted cache not polluted by prior untrusted render (file)");
  assert.ok(trustedAfterUntrusted.includes("rv-mermaid"), "trusted cache not polluted by prior untrusted render (mermaid)");

  // Order 3: Adversarial control-char prefixes cannot collide across caches
  for (const prefix of ["\u0002", "\u0004/tmp\u0005", "\u0006"]) {
    const s = prefix + "[ref](#e123) \x60worker-alpha\x60";
    const u = T.md(s, { untrustedBasic: true });
    const tr = T.md(s);
    assert.ok(!u.includes("cite-pill") && !u.includes("worker-link"), "control-prefixed untrusted stays restricted");
    assert.ok(tr.includes("cite-pill") && tr.includes("worker-link"), "control-prefixed trusted stays rich");
  }
}

// ─── 4. .ev-peer-detail-body integration via buildSuperEventItem ───
{
  const evEntry = {
    id: "e880",
    role: "event",
    ref: "peer:alice:sync-check",
    tone: "info",
    text: "Alice sent an ask: status check",
    at: "2026-12-22T11:20:00Z",
  };
  T.peerEventExpandedIds.add("e880");
  T.peerEventBodyCache.set("e880", {
    state: "ready",
    seq: 1,
    err: "",
    msg: {
      msg_id: "pm_safe_1",
      peer_id: "alice",
      topic_id: "sync-check",
      direction: "in",
      kind: "ask",
      subject: "Batch verification",
      body: [
        "All three checks completed:",
        "1. **5 jobs \x60v32\x60 stalled**: canceled and re-queued on [Dashboard](https://example.com/jobs)",
        "2. Blocked payloads: <script>alert(1)</script> [bad](javascript:alert(2)) [cite](#e123) worker-alpha /etc/passwd",
        "",
        bt3 + "html-card",
        "<img src=x onerror=alert(9)>",
        bt3,
      ].join("\n"),
      created_at: "2026-12-22T11:20:00Z",
    },
  });

  const itemHtml = T.buildSuperEventItem(evEntry, "e880", evEntry.at, new Map()).render();
  assert.ok(itemHtml.includes('<div class="ev-peer-detail-subj">Batch verification</div>'), "renders distinct subject");
  assert.ok(itemHtml.includes('<div class="ev-peer-detail-body">'), "renders .ev-peer-detail-body container");
  assert.ok(itemHtml.includes("<strong>5 jobs <code>v32</code> stalled</strong>"), "renders nested bold + inline code inside peer detail body: " + itemHtml);
  assert.ok(itemHtml.includes('<a href="https://example.com/jobs" target="_blank" rel="noopener noreferrer">Dashboard</a>'), "renders safe external link inside peer detail body");
  assert.ok(itemHtml.includes("<ol><li>"), "renders ordered list inside peer detail body");
  assert.ok(itemHtml.includes("<pre><code>&lt;img src=x onerror=alert(9)&gt;</code></pre>"), "degrades html-card inside peer detail body to escaped pre/code");
  assert.ok(!itemHtml.includes("<script") && !itemHtml.includes("<img") && !itemHtml.includes('href="javascript:'), "blocks XSS inside peer detail body");
  for (const m of itemHtml.matchAll(/<([a-zA-Z][a-zA-Z0-9]*)\b([^>]*)>/g)) {
    assert.equal(/\bon[a-z]+\s*=/i.test(m[2] || ""), false, "zero event handler attributes in rendered peer row: " + m[0]);
  }
  assert.ok(!itemHtml.includes("cite-pill") && !itemHtml.includes("worker-link") && !itemHtml.includes("data-path=") && !itemHtml.includes("fpath") && !itemHtml.includes("rv-card"), "blocks privileged local widgets inside peer detail body");
}
`
	if out, err := runNodeScript(t, "", script, i18nJSPath, appJSPath); err != nil {
		t.Fatalf("peer safe markdown VM test failed: %v\n%s", err, string(out))
	}
}
