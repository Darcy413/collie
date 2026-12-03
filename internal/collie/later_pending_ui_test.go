package collie

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestLaterPendingWebUIContractsAndBehaviorJS verifies the unified "Later"
// (稍后看) bookmark UX across both web/ and docs/demo/:
//  1. Bookmark button replaces old pin only on Collie messages (incl. file cards),
//     is hidden on Collie messages already in opt/check pending, and is removed
//     from human user messages.
//  2. Unified #pending-bar drops pinsOnly / pin-only / separator / data-unpin,
//     sorts opt > check > later, renders muted gray dot + subtle label for later,
//     and shares one-click done + Dismiss all across all three kinds.
//  3. Topic list lights only a pale gray dot (.th-pop-dot.is-later, no cue pill,
//     no urgent header dot) for later-only topics; thread drawer renders direct ✓
//     (.td-later-done[data-dismiss]) and optimistic quote/drawer reply clears later.
//  4. Bilingual zh/en i18n and web/cache.js kind="later" round-trip stay intact.
func TestLaterPendingWebUIContractsAndBehaviorJS(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	script := `
const fs = require("fs");
const vm = require("vm");
const assert = require("assert");

const webAppSrc = require("./scripts/web-bundle.cjs").readWebAppJS();
const webCssSrc = require("./scripts/web-bundle.cjs").readWebAppCSS();
const webI18nSrc = fs.readFileSync("web/i18n.js", "utf8");
const webCacheSrc = fs.readFileSync("web/cache.js", "utf8");
const demoAppSrc = fs.readFileSync("docs/demo/app.js", "utf8");
const demoCssSrc = fs.readFileSync("docs/demo/app.css", "utf8");
const demoI18nSrc = fs.readFileSync("docs/demo/i18n.js", "utf8");
const demoMockSrc = fs.readFileSync("docs/demo/demo.js", "utf8");

// 1) Static parity contracts (web/ <-> docs/demo/)
assert.equal(webI18nSrc, demoI18nSrc, "docs/demo/i18n.js must match web/i18n.js");
for (const [name, css] of [["web/app.css", webCssSrc], ["docs/demo/app.css", demoCssSrc]]) {
  assert.ok(css.includes(".pending-dot.is-later"), name + " must style .pending-dot.is-later");
  assert.ok(css.includes(".pending-kind.is-later"), name + " must style .pending-kind.is-later");
  assert.ok(css.includes(".th-pop-dot.is-later"), name + " must style .th-pop-dot.is-later");
  assert.ok(css.includes(".td-later-bar"), name + " must style .td-later-bar");
  assert.ok(!css.includes(".pending-list-sep"), name + " must drop .pending-list-sep");
}
for (const [name, js] of [["web/app.js", webAppSrc], ["docs/demo/app.js", demoAppSrc]]) {
  assert.ok(js.includes('"/api/super/later"'), name + " must call /api/super/later");
  assert.ok(!js.includes("pinsOnly"), name + " must drop pinsOnly");
  assert.ok(!js.includes("pin-only"), name + " must drop pin-only");
  assert.ok(!js.includes("data-unpin"), name + " must drop data-unpin");
}
assert.ok(demoMockSrc.includes('"/api/super/later"'), "docs/demo/demo.js must support /api/super/later");

// 2) web/cache.js preserves PendingItem.kind="later"
{
  const cacheCtx = { window: null, TextEncoder, TextDecoder, Date, Math, Array, Object, String, Number, Boolean, JSON, Uint32Array, Uint8Array, RegExp, Map, Set };
  cacheCtx.window = cacheCtx;
  cacheCtx.globalThis = cacheCtx;
  vm.runInNewContext(webCacheSrc, cacheCtx, { filename: "web/cache.js" });
  const C = cacheCtx.window.__collieCache;
  const map = new Map();
  const st = {
    get length() { return map.size; },
    key: (i) => [...map.keys()][i] ?? null,
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => { map.set(k, String(v)); },
    removeItem: (k) => { map.delete(k); },
  };
  const nowIso = new Date().toISOString();
  C.writeNow({
    sup: {
      router: { status: "idle", alive: true },
      entries: [{ id: "e1", role: "collie", text: "架构评审纪要", at: nowIso }],
      pending: [{ id: "e1", at: nowIso, summary: "架构评审纪要", topic: "架构评审", kind: "later" }],
      workers: [],
    },
    state: null,
  }, { origin: "http://127.0.0.1:7788", token: "tok-later", storage: st });
  const snap = C.read({ origin: "http://127.0.0.1:7788", token: "tok-later", storage: st });
  assert.equal(snap.sup.pending.length, 1);
  assert.equal(snap.sup.pending[0].kind, "later", "cache.js must preserve kind='later'");
}

// 3) Full VM behavioral verification across web/app.js and docs/demo/app.js
class DomNode {
  constructor(tag = "div", id = "") {
    this.tagName = tag.toUpperCase();
    this.id = id;
    this.style = { setProperty() {}, removeProperty() {}, getPropertyValue: () => "" };
    this.dataset = {};
    this.attributes = new Map();
    this._qs = {};
    this._cls = new Set();
    this.classList = {
      add: (...cs) => cs.forEach((c) => c && this._cls.add(c)),
      remove: (...cs) => cs.forEach((c) => this._cls.delete(c)),
      toggle: (c, f) => (f === undefined ? (this._cls.has(c) ? (this._cls.delete(c), false) : (this._cls.add(c), true)) : (f ? (this._cls.add(c), true) : (this._cls.delete(c), false))),
      contains: (c) => this._cls.has(c),
    };
    this.hidden = false;
    this.disabled = false;
    this.isConnected = true;
    this.offsetParent = {};
    this._innerHTML = "";
    this._textContent = "";
    this.children = [];
    this.parentElement = null;
    this.parentNode = null;
    this._listeners = new Map();
    this.value = "";
    this.scrollTop = 0;
    this.scrollHeight = 400;
    this.clientHeight = 400;
    this.clientWidth = 900;
    this.offsetWidth = 300;
    this.offsetHeight = 40;
  }
  get className() { return [...this._cls].join(" "); }
  set className(v) { this._cls = new Set(String(v || "").split(/\s+/).filter(Boolean)); }
  get innerHTML() { return this._innerHTML; }
  set innerHTML(v) { this._innerHTML = String(v || ""); }
  get textContent() { return this._textContent; }
  set textContent(v) { this._textContent = String(v || ""); }
  get firstElementChild() { return this.children[0] || null; }
  get lastElementChild() { return this.children[this.children.length - 1] || null; }
  setAttribute(k, v) { this.attributes.set(k, String(v)); if (k === "class") this.className = v; }
  getAttribute(k) { return this.attributes.get(k) ?? null; }
  removeAttribute(k) { this.attributes.delete(k); }
  hasAttribute(k) { return this.attributes.has(k); }
  addEventListener(t, fn) { if (!this._listeners.has(t)) this._listeners.set(t, []); this._listeners.get(t).push(fn); }
  removeEventListener() {}
  append(...ns) { for (const n of ns) if (n && typeof n === "object") { n.parentNode = n.parentElement = this; this.children.push(n); } }
  appendChild(n) { this.append(n); return n; }
  insertBefore(n) { this.append(n); return n; }
  removeChild(n) { const i = this.children.indexOf(n); if (i >= 0) this.children.splice(i, 1); return n; }
  remove() {}
  replaceChildren(...ns) { this.children = []; this.append(...ns); }
  querySelector(sel) {
    if (sel === "dialog[open]") return null;
    if (!this._qs[sel]) this._qs[sel] = new DomNode("div");
    return this._qs[sel];
  }
  querySelectorAll() { return []; }
  closest() { return null; }
  contains() { return false; }
  focus() {}
  blur() {}
  getBoundingClientRect() { return { top: 0, bottom: 40, left: 0, right: 320, width: 320, height: 40 }; }
}

async function runSuite(label, appSrc) {
  const bySel = new Map();
  const getEl = (sel) => {
    const key = String(sel || "");
    if (!bySel.has(key)) {
      const id = key.startsWith("#") ? key.slice(1) : "";
      const el = new DomNode(key.includes("input") ? "textarea" : "div", id);
      el.parentElement = new DomNode("div");
      bySel.set(key, el);
    }
    return bySel.get(key);
  };
  for (const [formSel, inputSel] of [["#super-composer", "#super-input"], ["#composer", "#input"], ["#x-composer", "#x-input"], ["#td-composer", "#td-input"]]) {
    const f = getEl(formSel);
    f._qs["textarea"] = getEl(inputSel);
    f._qs[".send"] = new DomNode("button");
    f._qs[".files"] = new DomNode("div");
    f._qs[".attach"] = new DomNode("button");
    f._qs['input[type="file"]'] = new DomNode("input");
  }
  const threadEl = getEl("#super-thread");
  const scroller = new DomNode("div", "super-scroll");
  threadEl.parentElement = scroller;
  const tdListEl = getEl("#td-list");
  const tdBodyEl = getEl("#td-body");
  tdListEl.parentElement = tdBodyEl;
  getEl("#thread-drawer").hidden = true;
  getEl("#thread-scrim").hidden = true;
  getEl("#file-view").hidden = true;
  const storage = new Map();
  const localStorage = {
    getItem: (k) => (storage.has(k) ? storage.get(k) : null),
    setItem: (k, v) => storage.set(k, String(v)),
    removeItem: (k) => storage.delete(k),
  };
  const fetchCalls = [];
  const doc = {
    documentElement: new DomNode("html"),
    body: new DomNode("body"),
    hidden: false,
    title: "Collie",
    hasFocus: () => true,
    activeElement: null,
    querySelector: (sel) => (sel === "dialog[open]" ? null : getEl(sel)),
    querySelectorAll: () => [],
    getElementById: (id) => getEl("#" + id),
    createElement: (tag) => new DomNode(tag),
    createDocumentFragment: () => new DomNode("frag"),
    addEventListener() {},
    removeEventListener() {},
  };
  const ctx = {
    console, document: doc, localStorage, sessionStorage: localStorage,
    location: { hash: "#/collie", origin: "http://127.0.0.1:7788", href: "http://127.0.0.1:7788/#/collie", pathname: "/", search: "" },
    history: { state: null, replaceState() {}, pushState() {} },
    navigator: { userAgent: "Mozilla/5.0", language: "zh-CN", clipboard: { writeText: async () => {} } },
    innerWidth: 1280, innerHeight: 900,
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    requestAnimationFrame: (fn) => { fn(Date.now()); return 1; },
    cancelAnimationFrame() {},
    setTimeout: () => 1, clearTimeout() {}, setInterval: () => 1, clearInterval() {},
    addEventListener() {}, removeEventListener() {}, dispatchEvent() { return true; },
    Event: typeof Event !== "undefined" ? Event : class { constructor(t) { this.type = t; } },
    CustomEvent: typeof CustomEvent !== "undefined" ? CustomEvent : class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
    TextEncoder, TextDecoder, AbortController,
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    ResizeObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    EventSource: class { addEventListener() {} close() {} },
    fetch: async (url, init) => {
      fetchCalls.push({ url: String(url || ""), method: init?.method || "GET", body: init?.body || "" });
      const u = String(url || "");
      if (u.includes("/api/super/later") || u.includes("/api/super/dismiss") || u.includes("/api/super/say")) {
        return { ok: true, status: 200, headers: { get: () => "application/json" }, json: async () => ({ ok: true, entry: "e99" }), text: async () => '{"ok":true,"entry":"e99"}' };
      }
      return { ok: false, status: 401, headers: { get: () => "application/json" }, json: async () => ({}), text: async () => "{}" };
    },
    URL, URLSearchParams, Date, Math, Map, Set, WeakMap, Array, Object, String, Number, Boolean, RegExp, JSON, Promise, Error, TypeError, Uint8Array, Intl,
    performance: { now: () => Date.now() },
    encodeURIComponent, decodeURIComponent,
    CSS: { escape: (s) => String(s).replace(/([^\w-])/g, "\\$1") },
    HTMLDialogElement: { prototype: {} }, HTMLElement: DomNode, Element: DomNode, Node: DomNode,
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  vm.createContext(ctx);
  vm.runInContext(webI18nSrc, ctx, { filename: "i18n.js" });

  const hook = [
    "window.__laterTest = {",
    "  setView: (v) => { view = v; },",
    "  setSup: (s) => { sup = normSup(s); dismissedLocal.clear(); laterLocal.clear(); pickedReplyOpts.clear(); pendingSays.length = 0; },",
    "  setPendingOpen: (v) => { pendingOpen = !!v; renderPendingBar(); },",
    "  renderSuper: (o) => renderSuper(o),",
    "  renderPendingBar: (o) => renderPendingBar(o),",
    "  activePending: () => activePending(),",
    "  toggleLater: (id, v) => toggleLater(id, v),",
    "  dismissPending: (id) => dismissPending(id),",
    "  dismissAllPending: () => dismissAllPending(),",
    "  openThreadDrawer: (r, a, f) => openThreadDrawer(r, a, f),",
    "  renderThreadDrawer: (o) => renderThreadDrawer(o),",
    "  sendSuper: (t, r, a, m, o) => sendSuper(t, r, a, m, o),",
    "};",
  ].join("\n");
  const idx = appSrc.lastIndexOf("})();");
  assert.ok(idx > 0);
  vm.runInContext(appSrc.slice(0, idx) + hook + appSrc.slice(idx), ctx, { filename: label });
  const T = ctx.window.__laterTest;

  const now = Date.now();
  const ts = (m) => new Date(now - m * 60000).toISOString();
  const entries = [
    { id: "u1", role: "user", text: "帮我看下性能报告", at: ts(20), topic: "性能复盘" },
    { id: "cPlain", role: "collie", text: "已经整理好了结论和关键数据。", at: ts(15), re: { entry: "u1", who: "你", text: "帮我看下性能报告" }, topic: "性能复盘" },
    { id: "cFile", role: "collie", text: "附上完整分析文件。", files: ["~/demo/report.pdf"], at: ts(12), re: { entry: "cPlain", who: "Collie", text: "已经整理好了结论" }, topic: "性能复盘" },
    { id: "cOpt", role: "collie", text: "是否立即切流？", at: ts(10), topic: "切流拍板", options: ["切流", "暂缓"] },
    { id: "cChk", role: "collie", text: "线下确认工单审批。", at: ts(8), topic: "工单核对", check: true },
  ];

  T.setView("collie");
  ctx.window.CollieI18n.setLang("zh");
  T.setSup({
    router: { status: "idle", alive: true },
    entries,
    workers: [],
    pending: [
      { id: "cOpt", at: ts(10), summary: "是否立即切流？", topic: "切流拍板", options: ["切流", "暂缓"], kind: "opt" },
      { id: "cChk", at: ts(8), summary: "线下确认工单审批。", topic: "工单核对", check: true, kind: "check" },
    ],
  });
  T.renderSuper({ force: true });

  const threadHtml = threadEl.innerHTML;
  // A) Action row visibility rules:
  assert.ok(!threadHtml.includes('data-later="u1"'), label + ": human user message must NOT have later button");
  assert.ok(!threadHtml.includes('data-pin='), label + ": legacy data-pin button must be gone");
  assert.ok(threadHtml.includes('class="later-btn" data-later="cPlain"'), label + ": plain Collie message must have bookmark later button");
  assert.ok(threadHtml.includes('class="later-btn" data-later="cFile"'), label + ": file-card Collie message must have bookmark later button");
  assert.ok(!threadHtml.includes('data-later="cOpt"'), label + ": Collie --opt already in pending must NOT duplicate later button");
  assert.ok(!threadHtml.includes('data-later="cChk"'), label + ": Collie --check already in pending must NOT duplicate later button");

  // B) Clicking bookmark posts /api/super/later {id, on: true} and joins unified pending queue
  fetchCalls.length = 0;
  await T.toggleLater("cFile", true);
  const laterCall = fetchCalls.find((c) => c.url === "/api/super/later");
  assert.ok(laterCall && laterCall.method === "POST" && laterCall.body === JSON.stringify({ id: "cFile", on: true }), label + ": toggleLater must POST /api/super/later {id,on}");
  assert.deepEqual(T.activePending().map((p) => p.id), ["cOpt", "cChk", "cFile"], label + ": unified queue sorts opt > check > later");

  // Expanded pending list shows all 3 in priority order without separator or data-unpin
  T.setPendingOpen(true);
  const listHtml = getEl("#pending-list").innerHTML;
  assert.ok(!listHtml.includes("pending-list-sep") && !listHtml.includes("data-unpin"), label + ": no legacy separator or data-unpin");
  assert.ok(listHtml.indexOf('data-goto-pending="cOpt"') < listHtml.indexOf('data-goto-pending="cChk"') && listHtml.indexOf('data-goto-pending="cChk"') < listHtml.indexOf('data-goto-pending="cFile"'), label + ": expanded list preserves opt > check > later order");
  assert.ok(listHtml.includes('class="pending-dot is-later"') && listHtml.includes('class="pending-kind is-later">稍后看<'), label + ": later row uses muted gray dot and subtle 稍后看 label");

  // C) Single later item only -> bar uses weak gray dot, subtle 稍后看/Later tag, and unified ✓ done button
  T.setSup({
    router: { status: "idle", alive: true },
    entries,
    workers: [],
    pending: [{ id: "cFile", at: ts(12), summary: "附上完整分析文件。", topic: "性能复盘", kind: "later" }],
  });
  T.renderSuper({ force: true });
  const zhSingleBar = getEl("#pending-bar").innerHTML;
  assert.ok(zhSingleBar.includes('class="pending-dot is-later"') && zhSingleBar.includes('class="pending-kind is-later">稍后看<'), label + ": zh single later bar");
  assert.ok(zhSingleBar.includes('class="pending-done" data-dismiss="cFile"'), label + ": single later bar uses unified .pending-done");
  assert.ok(!getEl("#pending-wrap").classList.contains("pin-only"), label + ": pin-only class never applied");

  // Topic list shows pale gray dot ONLY (no cue pill, no urgent header dot) for later-only topic
  const topicsHtml = getEl("#collie-threads-list").innerHTML;
  assert.ok(topicsHtml.includes('data-th-pick="u1"') && topicsHtml.includes('data-th-later="1"') && topicsHtml.includes('class="th-pop-dot is-later"'), label + ": topic with later item lights pale gray dot");
  assert.ok(!topicsHtml.includes("th-pop-cue"), label + ": later-only topic must NOT show urgent cue pill");
  assert.equal(getEl("#notes-btn").classList.contains("has-pending"), false, label + ": later-only topic must NOT trigger urgent has-pending state on notes button");

  // English copy check
  ctx.window.CollieI18n.setLang("en");
  T.renderSuper({ force: true });
  assert.ok(getEl("#pending-bar").innerHTML.includes('class="pending-kind is-later">Later<'), label + ": en later tag must read Later");
  assert.ok(threadEl.innerHTML.includes('title="Remove from Later"'), label + ": en active bookmark title");
  ctx.window.CollieI18n.setLang("zh");

  // D) Thread drawer shows direct ✓ (.td-later-done[data-dismiss]) and clears on dismiss
  T.openThreadDrawer("u1", "cFile", "cFile");
  T.renderThreadDrawer({ force: true });
  const tdHtml = tdListEl.innerHTML;
  assert.ok(tdHtml.includes('class="td-later-bar" data-later-entry="cFile"') && tdHtml.includes('class="td-later-done" data-dismiss="cFile"'), label + ": thread drawer renders direct ✓ on later item: " + tdHtml);
  fetchCalls.length = 0;
  await T.dismissPending("cFile");
  assert.ok(fetchCalls.some((c) => c.url === "/api/super/dismiss" && c.body === JSON.stringify({ id: "cFile" })), label + ": drawer ✓ calls /api/super/dismiss");
  assert.equal(T.activePending().length, 0, label + ": later cleared after direct ✓");

  // E) Unquoted main-chat message does NOT clear later, while quoted/drawer reply DOES clear later
  T.setSup({
    router: { status: "idle", alive: true },
    entries,
    workers: [],
    pending: [{ id: "cFile", at: ts(12), summary: "附上完整分析文件。", topic: "性能复盘", kind: "later" }],
  });
  await T.sendSuper("顺便问个别的", null, false);
  assert.deepEqual(T.activePending().map((p) => p.id), ["cFile"], label + ": unquoted chat must NOT clear later");
  await T.sendSuper("这份报告第 2 节我看了，继续优化吧", { entry: "cFile", who: "Collie", text: "附上完整分析文件。" }, false);
  assert.equal(T.activePending().length, 0, label + ": quoted follow-up/reply must optimistically clear corresponding later");
}

(async () => {
  await runSuite("web/app.js", webAppSrc);
  await runSuite("docs/demo/app.js", demoAppSrc);
  console.log("ALL LATER PENDING WEB UI TESTS PASSED");
})().catch((err) => { console.error(err); process.exit(1); });
`
	cmd := exec.Command("node", "-e", script)
	cmd.Dir = filepath.Join("..", "..")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("later pending web UI test failed: %v\n%s", err, out)
	}
}
