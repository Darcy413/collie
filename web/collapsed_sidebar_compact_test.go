package web

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestCollapsedSidebarMinimalAndTopbarTasksExpand(t *testing.T) {
	t.Parallel()

	rawHTML, err := rawFS.ReadFile("index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	htmlStr := string(rawHTML)
	for _, want := range []string{
		`<div class="sr-sep" id="rail-live-sep" aria-hidden="true" hidden></div>`,
		`<div class="sr-agents" id="rail-live" hidden></div>`,
		`id="live-list" tabindex="-1"`,
		`class="chp-state-hit" id="collie-head-state-hit"`,
	} {
		if !strings.Contains(htmlStr, want) {
			t.Fatalf("web/index.html missing %q", want)
		}
	}
	for _, forbidden := range []string{
		`id="rail-workers-btn"`,
		`id="rail-workers-dot"`,
		`sr-workers-btn`,
	} {
		if strings.Contains(htmlStr, forbidden) {
			t.Fatalf("web/index.html must not contain removed rail worker button/dot %q", forbidden)
		}
	}

	// Visual restraint redline: topbar tasks status hit target must remain pure frameless text (no border, background, or pill box).
	cssStr := string(AppCSS())
	if strings.Contains(cssStr, "sr-workers-btn") {
		t.Fatal("AppCSS() must not contain removed .sr-workers-btn styling")
	}
	for _, reStr := range []string{
		`\.chp-state-hit\s*\{([^}]*)\}`,
		`\.chp-state-hit\.is-side-trig\s*\{([^}]*)\}`,
		`\.chp-state-hit\.is-side-trig:hover\s*\{([^}]*)\}`,
	} {
		m := regexp.MustCompile(reStr).FindStringSubmatch(cssStr)
		if len(m) < 2 {
			t.Fatalf("AppCSS() missing rule matching %s", reStr)
		}
		body := m[1]
		for _, bannedProp := range []string{"border", "background", "box-shadow", "padding"} {
			if strings.Contains(body, bannedProp) {
				t.Fatalf("visual restraint violation: %s must stay frameless without %q, got %q", reStr, bannedProp, body)
			}
		}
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
    style: { setProperty() {}, removeProperty() {}, getPropertyValue() { return ""; }, transform: "", opacity: "" },
    dataset: {}, classList: makeClassList(), children: [],
    scrollTop: 0, scrollHeight: 400, clientHeight: 200, clientWidth: 300,
    offsetWidth: 300, offsetHeight: 40, offsetParent: {}, isConnected: true,
    _qs: {}, _qsa: {}, _popoverOpen: false,
    addEventListener(type, fn) { if (!listeners.has(type)) listeners.set(type, []); listeners.get(type).push(fn); },
    removeEventListener(type, fn) { const l = listeners.get(type); if (!l) return; const i = l.indexOf(fn); if (i >= 0) l.splice(i, 1); },
    dispatch(type, ev = {}) {
      let immediateStopped = false;
      const e = {
        type, target: el, currentTarget: el, defaultPrevented: false, propagationStopped: false,
        preventDefault() { this.defaultPrevented = true; },
        stopPropagation() { this.propagationStopped = true; },
        stopImmediatePropagation() { this.propagationStopped = true; immediateStopped = true; },
        composedPath() { return [el]; },
        ...ev,
      };
      for (const fn of (listeners.get(type) || []).slice()) {
        fn(e);
        if (immediateStopped) break;
      }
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
    removeAttribute(k) { attrs.delete(k); if (k === "title") el.title = ""; },
    hasAttribute(k) { return attrs.has(k); },
    closest() { return null; },
    contains(n) { return n === el; },
    append() {}, remove() {}, after() {}, click() {}, scrollIntoView() {},
    showPopover() { el._popoverOpen = true; }, hidePopover() { el._popoverOpen = false; },
    matches(sel) { return sel === ":popover-open" ? el._popoverOpen : false; },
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
const railSep = getEl("#rail-live-sep");
railLive.hidden = true;
railSep.hidden = true;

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
      get matches() {
        return q.includes("prefers-reduced-motion")
          || (q.includes("max-width: 760px") && ctx.innerWidth <= 760)
          || (q.includes("max-width: 1000px") && ctx.innerWidth <= 1000);
      },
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
  HTMLElement: { prototype: { popover: "", showPopover() {}, hidePopover() {} } },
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
    "    setSup(s) { sup = normSup(s); },",
    "    setExt(e) { ext = e; },",
    "    setHist(h) { hist = h; },",
    "    renderSessions() { renderSessions(); },",
    "    renderCollieHead() { renderCollieHead(); },",
    "    setSideCollapsed(v, opts) { setSideCollapsed(v, opts); },",
    "    setVH() { setVH(); },",
    "  };",
    "})();",
  ].join("\n")
);
vm.runInNewContext(patchedSrc, ctx, { filename: "app.js" });
const T = ctx.__T;
const oneMachine = [{ id: "", name: "local", local: true, online: true }];
const stateHit = getEl("#collie-head-state-hit");
const headBtn = getEl("#collie-head-btn");
const headHuman = getEl("#collie-head-human");
const headDot = getEl("#collie-head-dot");

// 1) Collapsed + idle (0 tasks): #rail-live stays completely empty & hidden, topbar state is NOT a sidebar trigger
T.setSideCollapsed(true, { immediate: true });
T.setState({ ok: true, agents: [], shells: [], machines: oneMachine });
T.setSup({ router: { status: "idle", alive: true }, entries: [], workers: [] });
T.setExt([]);
T.setHist([]);
T.renderSessions();
T.renderCollieHead();
assert.equal(railLive.innerHTML, "", "0 workers: #rail-live stays empty");
assert.equal(railLive.hidden, true, "0 workers: #rail-live stays hidden");
assert.equal(railSep.hidden, true, "0 workers: #rail-live-sep stays hidden");
assert.equal(stateHit.classList.contains("is-side-trig"), false, "idle online: topbar status is not clickable sidebar trigger");
assert.equal(stateHit.hasAttribute("role"), false);
assert.equal(stateHit.hasAttribute("aria-label"), false);

// 2) Multiple Chinese running workers while collapsed: #rail-live STILL empty & hidden (zero icons/dots), expanded #live-list intact, topbar • 4 个任务在跑 becomes frameless trigger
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
T.renderCollieHead();

assert.equal(railLive.innerHTML, "", "running workers: #rail-live remains completely empty (zero icon/dot redundancy)");
assert.equal(railLive.hidden, true, "running workers: #rail-live remains hidden");
assert.equal(railSep.hidden, true, "running workers: #rail-live-sep remains hidden");
for (const lbl of zhNames) {
  assert.ok(getEl("#live-list").innerHTML.includes(lbl), "expanded #live-list still renders full worker row for " + lbl);
}
assert.equal(headHuman.textContent, "4 个任务在跑");
assert.equal(stateHit.classList.contains("is-side-trig"), true, "collapsed + running tasks activates topbar status trigger");
assert.equal(stateHit.getAttribute("role"), "button");
assert.equal(stateHit.getAttribute("tabindex"), "0");
assert.equal(stateHit.getAttribute("aria-controls"), "side-full");
assert.equal(stateHit.getAttribute("aria-expanded"), "false");
assert.equal(stateHit.title, "4 个任务在跑 · 点击展开侧栏");
assert.equal(stateHit.getAttribute("aria-label"), "4 个任务在跑 · 点击展开侧栏");

// English locale parity
ctx.CollieI18n.setLang("en");
T.renderCollieHead();
assert.equal(headHuman.textContent, "4 tasks running");
assert.equal(stateHit.title, "4 tasks running · Click to expand sidebar");
assert.equal(stateHit.getAttribute("aria-label"), "4 tasks running · Click to expand sidebar");
ctx.CollieI18n.setLang("zh");
T.renderCollieHead();

// 3) Non-tasks status while collapsed (e.g. Collie thinking "在想…"): NOT a sidebar trigger, leaves #collie-head-btn popover intact
T.setSup({ router: { status: "working", alive: true }, entries: [], workers: runningWorkers });
T.renderCollieHead();
assert.equal(headHuman.textContent, "在想…");
assert.equal(stateHit.classList.contains("is-side-trig"), false, "thinking state must not hijack topbar click");
assert.equal(stateHit.hasAttribute("role"), false);
assert.equal(stateHit.title, "");
const thinkClick = headBtn.dispatch("click", { target: headHuman, button: 0, detail: 1 });
assert.equal(thinkClick.defaultPrevented, false, "clicking 在想… leaves #collie-head-btn native popover toggle intact");

// Restore idle router with 4 running workers
T.setSup({ router: { status: "idle", alive: true }, entries: [], workers: runningWorkers });
T.renderCollieHead();
assert.equal(stateHit.classList.contains("is-side-trig"), true);

// Clicking Collie title (.plan-title) on #collie-head-btn still opens model popover undisturbed
const titleClick = headBtn.dispatch("click", { target: makeEl("plan-title", "SPAN"), button: 0, detail: 1 });
assert.equal(titleClick.defaultPrevented, false, "clicking Collie title/model area still triggers #collie-head-pop normally");

// 4) Clicking topbar • 4 个任务在跑 (dot or text) smoothly expands sidebar, opens #live-group, scrolls .side-scroll to top, focuses #live-list, and immediately clears trigger attrs
getEl("#live-list")._qs["a.item, button"] = null;
getEl("#live-group").open = false;
getEl(".side-scroll").scrollTop = 180;
lastFocusedId = "";
const expandClick = headBtn.dispatch("click", { target: headHuman, button: 0, detail: 1 });
assert.equal(expandClick.defaultPrevented, true, "clicking • N 个任务在跑 while collapsed cancels #collie-head-pop toggle");
assert.equal(headBtn.getAttribute("aria-expanded"), "false", "clicking • N 个任务在跑 must not open #collie-head-pop");
assert.equal(getEl("#app").classList.contains("side-collapsed"), false, "clicking • N 个任务在跑 expands collapsed sidebar");
assert.equal(getEl("#live-group").open, true, "clicking • N 个任务在跑 opens #live-group if closed");
assert.equal(getEl(".side-scroll").scrollTop, 0, "clicking • N 个任务在跑 scrolls .side-scroll to top");
assert.equal(lastFocusedId, "#live-list", "pointer click focuses #live-list");
assert.equal(stateHit.classList.contains("is-side-trig"), false, "expanded sidebar immediately deactivates topbar status trigger");
assert.equal(stateHit.hasAttribute("role"), false);
assert.equal(stateHit.hasAttribute("tabindex"), false);
assert.equal(stateHit.title, "");

// When already expanded, clicking • 4 个任务在跑 falls right back to #collie-head-btn popover without intercepting
const expandedClick = headBtn.dispatch("click", { target: headDot, button: 0, detail: 1 });
assert.equal(expandedClick.defaultPrevented, false, "when sidebar is already expanded, clicking status text leaves #collie-head-btn popover untouched");

// 5) Keyboard activation (Enter & Space) on #collie-head-state-hit focuses first worker item in #live-list
T.setSideCollapsed(true, { immediate: true });
assert.equal(stateHit.classList.contains("is-side-trig"), true, "collapsing sidebar immediately re-enables topbar status trigger");
const firstWorkerLink = makeEl("first-worker-link", "A");
getEl("#live-list")._qs["a.item, button"] = firstWorkerLink;
lastFocusedId = "";
const enterEv = stateHit.dispatch("keydown", { target: stateHit, key: "Enter" });
assert.equal(enterEv.defaultPrevented, true);
assert.equal(getEl("#app").classList.contains("side-collapsed"), false);
assert.equal(lastFocusedId, "first-worker-link", "keyboard Enter focuses first worker row");

T.setSideCollapsed(true, { immediate: true });
lastFocusedId = "";
const spaceDown = stateHit.dispatch("keydown", { target: stateHit, key: " " });
assert.equal(spaceDown.defaultPrevented, true, "Space keydown prevents page scroll / parent button click");
assert.equal(getEl("#app").classList.contains("side-collapsed"), true, "Space waits for keyup like native button");
const spaceUp = stateHit.dispatch("keyup", { target: stateHit, key: " " });
assert.equal(spaceUp.defaultPrevented, true);
assert.equal(getEl("#app").classList.contains("side-collapsed"), false, "Space keyup expands sidebar");
assert.equal(lastFocusedId, "first-worker-link", "keyboard Space focuses first worker row");

// 6) Mobile phone viewport (<=760px) never intercepts #collie-head-btn
ctx.innerWidth = 390;
T.setVH();
T.setSideCollapsed(true, { immediate: true, skipPersist: true });
T.renderCollieHead();
assert.equal(stateHit.classList.contains("is-side-trig"), false, "mobile <=760px never hijacks topbar status");

console.log("COLLAPSED_SIDEBAR_MINIMAL_TOPBAR_OK");
`
	out, err := runNodeScript(t, "", script, appJSPath)
	if err != nil {
		t.Fatalf("collapsed sidebar minimal + topbar expand test failed: %v\n%s", err, string(out))
	}
}
