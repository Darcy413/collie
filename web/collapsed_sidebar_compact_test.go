package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollapsedSidebarCompactWorkersTrigger(t *testing.T) {
	t.Parallel()

	rawHTML, err := rawFS.ReadFile("index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	htmlStr := string(rawHTML)
	for _, want := range []string{
		`id="rail-live-sep"`,
		`id="rail-live"`,
		`class="sr-btn sr-workers-btn" id="rail-workers-btn"`,
		`id="rail-workers-dot"`,
		`id="live-list" tabindex="-1"`,
	} {
		if !strings.Contains(htmlStr, want) {
			t.Fatalf("web/index.html missing %q", want)
		}
	}
	if strings.Contains(htmlStr, `id="rail-live" role="list"`) {
		t.Fatal("web/index.html #rail-live must not carry role=\"list\" now that it renders a single summary trigger")
	}

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const appSrc = fs.readFileSync(process.argv[1], "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");

function makeClassList() {
  const set = new Set();
  return {
    add(...cs) { for (const c of cs) if (c) set.add(c); },
    remove(...cs) { for (const c of cs) set.delete(c); },
    toggle(c, f) { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); return on; },
    contains(c) { return set.has(c); },
    toString() { return Array.from(set).join(" "); },
  };
}

const storage = new Map();
const bySel = new Map();
let lastFocusedId = "";

function makeEl(id, tagName = "DIV") {
  const listeners = new Map();
  const attrs = new Map();
  const el = {
    id, tagName, value: "", textContent: "", innerHTML: "",
    hidden: false, disabled: false, checked: false, open: true, inert: false,
    className: "", title: "",
    style: { setProperty() {}, removeProperty() {}, transform: "", opacity: "" },
    dataset: {}, classList: makeClassList(), children: [],
    scrollTop: 0, scrollHeight: 400, clientHeight: 200, clientWidth: 300,
    offsetWidth: 300, offsetHeight: 40, offsetParent: {}, isConnected: true,
    _qs: {}, _qsa: {},
    addEventListener(type, fn) { if (!listeners.has(type)) listeners.set(type, []); listeners.get(type).push(fn); },
    removeEventListener(type, fn) { const l = listeners.get(type); if (!l) return; const i = l.indexOf(fn); if (i >= 0) l.splice(i, 1); },
    dispatch(type, ev = {}) {
      const e = {
        type, target: el, currentTarget: el, defaultPrevented: false,
        preventDefault() { this.defaultPrevented = true; },
        stopPropagation() {}, composedPath() { return [el]; },
        ...ev,
      };
      for (const fn of (listeners.get(type) || []).slice()) fn(e);
      return e;
    },
    querySelector(sel) {
      if (Object.prototype.hasOwnProperty.call(el._qs, sel)) return el._qs[sel];
      const c = makeEl(id + ":" + sel);
      el._qs[sel] = c;
      return c;
    },
    querySelectorAll(sel) { return el._qsa[sel] || []; },
    setAttribute(k, v) { attrs.set(k, String(v)); if (k === "title") el.title = String(v); },
    getAttribute(k) { return attrs.has(k) ? attrs.get(k) : ""; },
    removeAttribute(k) { attrs.delete(k); },
    hasAttribute(k) { return attrs.has(k); },
    closest() { return null; },
    contains() { return false; },
    append() {}, remove() {}, after() {}, click() {}, scrollIntoView() {},
    focus() { lastFocusedId = id; },
    getBoundingClientRect() { return { top: 0, bottom: 40, left: 0, right: 300, width: 300, height: 40 }; },
  };
  for (const k of ["parentNode", "parentElement"]) {
    Object.defineProperty(el, k, { value: null, writable: true, enumerable: false, configurable: true });
  }
  return el;
}

function getEl(sel) {
  if (!bySel.has(sel)) {
    const el = makeEl(sel);
    el.parentElement = makeEl(sel + ":parent");
    bySel.set(sel, el);
  }
  return bySel.get(sel);
}

const railLive = getEl("#rail-live");
const railBtn = getEl("#rail-workers-btn");
const railDot = getEl("#rail-workers-dot");
railBtn.id = "rail-workers-btn";
railDot.id = "rail-workers-dot";
railDot.hidden = true;
railLive.firstElementChild = railBtn;
railLive.children = [railBtn];

const doc = {
  documentElement: makeEl("html"),
  body: makeEl("body"),
  hidden: false,
  title: "Collie",
  hasFocus() { return true; },
  createElement(tag) { return makeEl(tag, tag.toUpperCase()); },
  getElementById(id) { return getEl("#" + id); },
  querySelector(sel) { return sel === "dialog[open]" ? null : getEl(sel); },
  querySelectorAll() { return []; },
  addEventListener() {},
  removeEventListener() {},
};

const ctx = {
  console: { log() {}, info() {}, warn() {}, error(...a) { console.error(...a); } },
  document: doc, window: null, globalThis: null,
  location: { hash: "#/collie", search: "", pathname: "/", origin: "http://127.0.0.1:7788", href: "http://127.0.0.1:7788/#/collie" },
  history: { state: {}, replaceState() {}, pushState() {}, back() {} },
  navigator: { userAgent: "NodeTest", platform: "Linux", language: "zh-CN", languages: ["zh-CN", "zh"] },
  localStorage: {
    getItem(k) { return storage.has(k) ? storage.get(k) : null; },
    setItem(k, v) { storage.set(k, String(v)); },
    removeItem(k) { storage.delete(k); },
  },
  matchMedia(q) {
    return {
      matches: q.includes("prefers-reduced-motion"),
      addEventListener() {}, addListener() {}, removeEventListener() {},
    };
  },
  MutationObserver: class { observe() {} disconnect() {} },
  ResizeObserver: class { observe() {} disconnect() {} },
  IntersectionObserver: class { observe() {} disconnect() {} },
  EventSource: class { addEventListener() {} close() {} },
  Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
  isSecureContext: true, innerWidth: 1440, innerHeight: 900,
  CSS: { escape(s) { return String(s); }, supports() { return true; } },
  URL, URLSearchParams, Blob, Uint8Array, TextEncoder, atob, AbortController,
  crypto: { randomUUID() { return "test-uuid"; } },
  performance: { now() { return 1000; } },
  requestAnimationFrame(fn) { try { fn(1000); } catch {} return 0; },
  cancelAnimationFrame() {},
  setTimeout() { return 0; }, clearTimeout() {},
  setInterval() { return 0; }, clearInterval() {},
  queueMicrotask,
  addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  Event, CustomEvent,
  HTMLDialogElement: { prototype: {} },
  getComputedStyle() { return { getPropertyValue() { return ""; } }; },
  getSelection() { return { isCollapsed: true, toString() { return ""; } }; },
  fetch: async () => ({ ok: true, status: 200, headers: { get: () => "" }, json: async () => ({}) }),
};
ctx.window = ctx;
ctx.globalThis = ctx;
for (const [formSel, inputSel] of [
  ["#super-composer", "#super-input"],
  ["#composer", "#input"],
  ["#x-composer", "#x-input"],
  ["#td-composer", "#td-input"],
  ["#wd-composer", "#wd-input"],
]) {
  const f = getEl(formSel);
  f._qs["textarea"] = getEl(inputSel);
  f._qs[".send"] = makeEl(formSel + " .send");
  f._qs[".files"] = makeEl(formSel + " .files");
  f._qs[".attach"] = makeEl(formSel + " .attach");
  f._qs['input[type="file"]'] = makeEl(formSel + " input[type=file]");
}
getEl("#re-draft")._qs[".re-t"] = makeEl("#re-draft .re-t");
getEl("#re-draft")._qs["button"] = makeEl("#re-draft button");

vm.runInNewContext(i18nSrc, ctx, { filename: "i18n.js" });
const patchedSrc = appSrc.replace(
  "  boot();\n})();",
  [
    "  window.__T = {",
    "    setState(s) { state = s; },",
    "    setSup(s) { sup = s; },",
    "    setExt(e) { ext = e; },",
    "    setHist(h) { hist = h; },",
    "    renderSessions() { renderSessions(); },",
    "    setSideCollapsed(v, opts) { setSideCollapsed(v, opts); },",
    "  };",
    "})();",
  ].join("\n")
);
vm.runInNewContext(patchedSrc, ctx, { filename: "app.js" });
const T = ctx.__T;
const oneMachine = [{ id: "", name: "local", local: true, online: true }];

// 1) All idle / empty: silent button with hidden dot (no badge, no dot)
T.setSideCollapsed(true, { immediate: true });
T.setState({ ok: true, agents: [], shells: [], machines: oneMachine });
T.setSup({ router: { status: "idle", alive: true }, entries: [], workers: [] });
T.setExt([]);
T.setHist([]);
T.renderSessions();
assert.equal(railDot.hidden, true, "0 active workers: status dot stays hidden");
assert.equal(railBtn.title, "工作中", "zh idle tooltip");
assert.equal(railBtn.getAttribute("aria-expanded"), "false", "aria-expanded reflects collapsed sidebar");

ctx.CollieI18n.setLang("en");
T.renderSessions();
assert.equal(railBtn.title, "Workers", "en idle tooltip");
assert.equal(railBtn.getAttribute("aria-label"), "Workers", "en idle aria-label");

// 2) Multiple Chinese running workers: 1 compact summary button, zero single-char monogram items, clean count tooltip
const zhNames = ["只读巡检·模块A", "只读巡检·模块B", "一次验收·接口", "补齐样本"];
const runningAgents = zhNames.map((lbl, i) => ({
  pane_id: "wk" + i + ":p1",
  name: "worker-" + i,
  label: lbl,
  kind: "codex",
  status: "working",
  is_agent: true,
  cwd: "/tmp/w" + i,
  created_at: new Date(1700000000000 + i * 1000).toISOString(),
}));
const runningWorkers = zhNames.map((lbl, i) => ({
  name: "worker-" + i,
  pane_id: "wk" + i + ":p1",
  kind: "codex",
  status: "working",
  ended: false,
  topic: lbl,
  created_at: new Date(1700000000000 + i * 1000).toISOString(),
}));
T.setState({ ok: true, agents: runningAgents, shells: [], machines: oneMachine });
T.setSup({ router: { status: "idle", alive: true }, entries: [], workers: runningWorkers });
T.renderSessions();

assert.equal(railLive.children.length, 1, "collapsed rail keeps exactly 1 consolidated button");
assert.equal(railDot.hidden, false, "running workers show semantic status dot");
assert.equal(railDot.className, "sr-dot working", "running workers use working dot");
assert.equal(railBtn.title, "Workers · 4 running", "en running summary tooltip");
for (const lbl of zhNames) {
  assert.ok(getEl("#live-list").innerHTML.includes(lbl), "expanded #live-list still renders full worker row for " + lbl);
}

ctx.CollieI18n.setLang("zh");
T.renderSessions();
assert.equal(railBtn.title, "工作中 · 4 个在跑", "zh running summary tooltip");

// 3) Blocked worker escalates dot to semantic blocked (amber) and appends blocked summary
const withBlockedAgents = [
  ...runningAgents,
  { pane_id: "wkb:p1", name: "worker-b", label: "待确认项", kind: "claude", status: "blocked", is_agent: true, cwd: "/tmp/wb", created_at: new Date(1700000010000).toISOString() },
];
const withBlockedWorkers = [
  ...runningWorkers,
  { name: "worker-b", pane_id: "wkb:p1", kind: "claude", status: "blocked", ended: false, topic: "待确认项", created_at: new Date(1700000010000).toISOString() },
];
T.setState({ ok: true, agents: withBlockedAgents, shells: [], machines: oneMachine });
T.setSup({ router: { status: "idle", alive: true }, entries: [], workers: withBlockedWorkers });
T.renderSessions();
assert.equal(railDot.hidden, false);
assert.equal(railDot.className, "sr-dot blocked", "blocked worker escalates dot to blocked");
assert.equal(railBtn.title, "工作中 · 4 个在跑 · 1 等你", "zh running + blocked summary tooltip");

// 4) Clicking #rail-workers-btn expands sidebar, opens #live-group, scrolls .side-scroll to top, and focuses Worker list
getEl("#live-list")._qs["a.item, button"] = null;
getEl("#live-group").open = false;
getEl(".side-scroll").scrollTop = 180;
railBtn.closest = (sel) => (sel.includes("#rail-workers-btn") ? railBtn : null);
lastFocusedId = "";
const clickEv = railLive.dispatch("click", { target: railBtn, button: 0, detail: 1 });
assert.equal(clickEv.defaultPrevented, true);
assert.equal(getEl("#app").classList.contains("side-collapsed"), false, "clicking #rail-workers-btn expands collapsed sidebar");
assert.equal(getEl("#live-group").open, true, "clicking #rail-workers-btn opens #live-group if closed");
assert.equal(getEl(".side-scroll").scrollTop, 0, "clicking #rail-workers-btn scrolls .side-scroll to Worker list top");
assert.equal(lastFocusedId, "#live-list", "pointer click focuses #live-list");
assert.equal(railBtn.getAttribute("aria-expanded"), "true", "aria-expanded updates to true on expand");

// Keyboard activation (detail === 0) focuses the first interactive item in #live-list
T.setSideCollapsed(true, { immediate: true });
const firstWorkerLink = makeEl("first-worker-link", "A");
getEl("#live-list")._qs["a.item, button"] = firstWorkerLink;
lastFocusedId = "";
railLive.dispatch("click", { target: railBtn, button: 0, detail: 0 });
assert.equal(getEl("#app").classList.contains("side-collapsed"), false);
assert.equal(lastFocusedId, "first-worker-link", "keyboard activation focuses first worker row");

console.log("COLLAPSED_SIDEBAR_COMPACT_OK");
`
	out, err := runNodeScript(t, "", script, appJSPath)
	if err != nil {
		t.Fatalf("collapsed sidebar compact test failed: %v\n%s", err, string(out))
	}
}
