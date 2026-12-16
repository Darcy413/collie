package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRouterTypingHealthUIAndNicknameBinding(t *testing.T) {
	t.Parallel()

	// Static guards: zero "主 Agent" in shipped frontend copy/markup/scripts,
	// required ARIA / power-saving / motion / mobile CSS contracts present.
	appJS := string(AppJS())
	appCSS := string(AppCSS())
	i18nBytes, err := os.ReadFile("i18n.js")
	if err != nil {
		t.Fatalf("read i18n.js: %v", err)
	}
	i18nSrc := string(i18nBytes)
	htmlBytes, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	htmlSrc := string(htmlBytes)

	for name, body := range map[string]string{
		"web/i18n.js":    i18nSrc,
		"web/index.html": htmlSrc,
		"web/app.js":     appJS,
	} {
		if strings.Contains(body, "主 Agent") {
			t.Fatalf("%s must not contain hardcoded label \"主 Agent\"; use dynamic Collie nickname placeholder {name}", name)
		}
	}
	if !strings.Contains(htmlSrc, `id="td-working" role="status" aria-live="polite" aria-atomic="true" hidden`) {
		t.Fatal("web/index.html must mount #td-working with role=status and aria-live=polite inside #td-body")
	}
	for _, cssMarker := range []string{
		"html.is-bg .im-dots span",
		"html.is-idle .im-dots span",
		".td-working",
		".im-bubble.is-compact[data-tip]::after",
		".im-bubble.is-slow",
		".im-bubble.is-stuck",
		".im-bubble.is-offline",
		"@keyframes im-dot-bounce",
		"@media (prefers-reduced-motion: reduce)",
		"@media (forced-colors: active)",
		".th-pop-cue.is-collie-slow",
		".th-pop-cue.is-collie-stuck",
	} {
		if !strings.Contains(appCSS, cssMarker) {
			t.Fatalf("AppCSS missing expected router typing/health rule %q", cssMarker)
		}
	}
	if strings.Contains(appCSS, ".td-working[hidden]") {
		t.Fatal("AppCSS should rely on global [hidden] rule instead of redundant .td-working[hidden]")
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
const cacheSrc = fs.readFileSync(path.join(process.cwd(), "cache.js"), "utf8");

function makeClassList(el) {
  const set = new Set();
  const sync = () => { el._className = [...set].join(" "); };
  return {
    _setFromString(s) { set.clear(); for (const c of String(s || "").trim().split(/\s+/)) if (c) set.add(c); sync(); },
    add: (...cs) => { for (const c of cs) if (c) set.add(c); sync(); },
    remove: (...cs) => { for (const c of cs) if (c) set.delete(c); sync(); },
    toggle: (c, f) => { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); sync(); return on; },
    contains: (c) => set.has(c),
    toString: () => [...set].join(" "),
  };
}
function makeEl(id = "", tag = "DIV") {
  const subBySel = new Map();
  const el = {
    id, tagName: tag, hidden: false, _className: "", _html: "", textContent: "", value: "", checked: false, disabled: false, open: false,
    scrollTop: 0, scrollHeight: 400, clientHeight: 400,
    dataset: {}, style: { setProperty() {}, removeProperty() {}, getPropertyValue() { return ""; } }, attrs: {}, children: [],
    setAttribute(k, v) {
      this.attrs[k] = String(v);
      if (k === "class") this.classList._setFromString(v);
      if (k.startsWith("data-")) {
        const dk = k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
        this.dataset[dk] = String(v);
      }
    },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; },
    removeAttribute(k) { delete this.attrs[k]; },
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    append() {}, prepend() {}, appendChild(c) { return c; }, removeChild(c) { return c; }, insertBefore(c) { return c; }, remove() {}, replaceWith() {},
    focus() {}, blur() {}, scrollTo() {}, scrollIntoView() {},
    querySelector(sel) {
      if (!subBySel.has(sel)) subBySel.set(sel, makeEl("", "DIV"));
      return subBySel.get(sel);
    },
    querySelectorAll() { return []; },
    closest() { return null; }, contains() { return false; },
    matches() { return false; },
    getBoundingClientRect() { return { top: 0, bottom: 400, left: 0, right: 320, width: 320, height: 400 }; },
    get className() { return this._className; },
    set className(v) { this.classList._setFromString(v); },
    get innerHTML() { return this._html; },
    set innerHTML(v) {
      this._html = String(v || "");
      this._innerHTMLSets = (this._innerHTMLSets || 0) + 1;
      subBySel.clear();
      const dtMatch = this._html.match(/data-tip="([^"]*)"/);
      const arMatch = this._html.match(/aria-label="([^"]*)"/);
      if (this._html.includes("im-bubble") && this._html.includes("is-compact")) {
        const b = makeEl("", "DIV");
        if (dtMatch) b.setAttribute("data-tip", dtMatch[1]);
        if (arMatch) b.setAttribute("aria-label", arMatch[1]);
        subBySel.set(".im-bubble.is-compact", b);
      }
      if (this._html.includes("im-dots")) {
        subBySel.set(".im-dots", makeEl("", "SPAN"));
      }
      if (this._html.includes("im-meta-tag is-slow")) {
        const m = makeEl("", "SPAN");
        const mm = this._html.match(/im-meta-tag is-slow"[^>]*>([^<]*)</);
        if (mm) m.textContent = mm[1];
        subBySel.set(".im-meta-tag.is-slow", m);
      }
      if (this._html.includes('class="im-text"')) {
        const t = makeEl("", "SPAN");
        const tm = this._html.match(/class="im-text">([^<]*)</);
        if (tm) t.textContent = tm[1];
        subBySel.set(".im-text", t);
      }
      if (this._html.includes("data-router-term")) {
        subBySel.set("[data-router-term]", makeEl("", "A"));
      }
      if (this._html.includes("data-router-nudge")) {
        subBySel.set("[data-router-nudge]", makeEl("", "BUTTON"));
      }
    },
  };
  el.classList = makeClassList(el);
  return el;
}

const byId = new Map();
const getEl = (id, tag = "DIV") => {
  if (!byId.has(id)) byId.set(id, makeEl(id, tag));
  return byId.get(id);
};
const tdWorkingEl = getEl("td-working");
tdWorkingEl.hidden = true;
const tdBodyEl = getEl("td-body");
const thPopList = getEl("collie-threads-list");

let currentNow = Date.parse("2026-12-16T14:30:00.000Z");
class FixedDate extends Date {
  constructor(...a) { super(...(a.length ? a : [currentNow])); }
  static now() { return currentNow; }
}
const store = new Map();
const docListeners = new Map();
let activeTimers = new Map();
let nextTimerId = 1;
const doc = {
  documentElement: makeEl("html", "HTML"),
  body: makeEl("body", "BODY"),
  hidden: false,
  visibilityState: "visible",
  title: "Collie",
  hasFocus: () => !doc.hidden,
  getElementById: (id) => getEl(id),
  querySelector: (sel) => (sel && sel.startsWith("#") ? getEl(sel.slice(1)) : null),
  querySelectorAll: () => [],
  addEventListener(t, fn) {
    if (!docListeners.has(t)) docListeners.set(t, []);
    docListeners.get(t).push(fn);
  },
  removeEventListener() {},
  dispatchEvent(ev) {
    const list = docListeners.get(ev?.type) || [];
    for (const fn of list) fn(ev);
  },
  createElement: (tag) => makeEl("", String(tag || "DIV").toUpperCase()),
  createDocumentFragment: () => makeEl("", "#FRAG"),
};
const win = {
  document: doc,
  location: { hash: "#/collie", href: "http://127.0.0.1/#/collie", origin: "http://127.0.0.1", pathname: "/", search: "" },
  history: { replaceState() {}, pushState() {} },
  navigator: { userAgent: "node", language: "zh-CN", languages: ["zh-CN"] },
  localStorage: {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => { store.set(k, String(v)); },
    removeItem: (k) => { store.delete(k); },
  },
  sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
  addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  Event: class { constructor(t) { this.type = t; } },
  CustomEvent: class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
  setTimeout: (fn, ms) => { const id = nextTimerId++; activeTimers.set(id, { fn, ms }); return id; },
  clearTimeout: (id) => { activeTimers.delete(id); },
  setInterval: () => 1, clearInterval() {},
  requestAnimationFrame: () => 1, cancelAnimationFrame() {},
  ResizeObserver: class { observe() {} disconnect() {} },
  IntersectionObserver: class { observe() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  HTMLDialogElement: class {},
  EventSource: class { close() {} addEventListener() {} },
  CSS: { escape: (s) => String(s) },
  fetch: () => new Promise(() => {}),
  Date: FixedDate,
  URL, URLSearchParams, Map, Set, WeakMap, WeakSet, Promise, Error, RegExp, JSON, Math, Number, String, Boolean, Array, Object, Symbol, Intl,
  console,
  innerWidth: 1280, innerHeight: 800, devicePixelRatio: 1,
  performance: { now: () => 0 },
};
win.window = win;
win.self = win;
win.globalThis = win;

const ctx = vm.createContext(win);
vm.runInContext(i18nSrc, ctx);
win.CollieI18n.setLang("zh", { persist: false, notify: false });
vm.runInContext(cacheSrc, ctx);

const hookCode = "\n  window.__testHook = {\n" +
  "    setSup(v) { sup = v; liveSuperSynced = true; hydratedFromCache = false; },\n" +
  "    setState(v) { state = v; },\n" +
  "    setActiveRoot(id) { activeThreadRoot = id; },\n" +
  "    setNickname(n) { identityProfile.assistant_name = n; identityProfile.rev++; },\n" +
  "    setOffline(off) { setSseStreamOffline(off); },\n" +
  "    renderMenu: () => renderCollieThreadsMenu(),\n" +
  "    syncDrawerWorking(th, opts) { return syncThreadWorkingRow(th, opts); },\n" +
  "    headState(r) { return chpHeadState(r); },\n" +
  "    resolveSuper(r, es) { return resolveSuperBusy(r, es, { immediate: true }); },\n" +
  "    threads(es) { return computeReplyThreads(es); },\n" +
  "    healthTimerId() { return routerHealthTickTimer; },\n" +
  "    setView(v) { view = v; },\n" +
  "  };\n})();";
const patched = appSrc.replace(/\}\)\(\);\s*$/, hookCode);
assert.ok(patched.includes("__testHook"), "failed to inject test hook");
vm.runInContext(patched, ctx);

const H = win.__testHook;
H.setState({ machines: [], agents: [] });
H.setView("collie");

const baseEntries = [
  { id: "e1", role: "user", thread: "chat:main", topic: "Order Pagination", text: "check pagination", at: "2026-12-16T14:25:00Z" },
  { id: "e2", role: "collie", thread: "chat:main", topic: "Order Pagination", text: "on it", at: "2026-12-16T14:26:00Z", re: { entry: "e1" } },
  { id: "e3", role: "user", thread: "chat:main", topic: "Order Pagination", text: "add release note?", at: "2026-12-16T14:29:36Z", re: { entry: "e2" } },
  { id: "e4", role: "user", thread: "chat:main", topic: "Deploy Watch", text: "remind later", at: "2026-12-16T14:20:00Z" },
  { id: "e5", role: "collie", thread: "chat:main", topic: "Deploy Watch", text: "timer set", at: "2026-12-16T14:21:00Z", re: { entry: "e4" } },
];

// 1) Stage 1 active + default nickname "Collie" (zh)
H.setSup({
  router: {
    alive: true, status: "working", pane_id: "w1:p1", turn_kind: "chat",
    health: "active", stall_minutes: 12,
    turn_started_at: "2026-12-16T14:29:36Z",
    last_progress_at: "2026-12-16T14:29:50Z",
  },
  entries: baseEntries,
  pending: [], pinned: [], workers: [],
  msg_states: { e3: { state: "processing", since: "2026-12-16T14:29:36Z" } },
  topics: [
    { root_id: "e1", latest_id: "e3", latest_role: "user", latest_at: "2026-12-16T14:29:36Z", topic: "Order Pagination", total_count: 3, entry_ids: ["e1", "e2", "e3"], router_busy: true, router_busy_since: "2026-12-16T14:29:36Z" },
    { root_id: "e4", latest_id: "e5", latest_role: "collie", latest_at: "2026-12-16T14:21:00Z", topic: "Deploy Watch", total_count: 2, entry_ids: ["e4", "e5"], router_busy: false, has_waiting_timer: true, waiting_timer_next_run: "2026-12-16T15:00:00Z" },
  ],
  threads: [],
});
H.setActiveRoot("e1");
const info1 = H.threads(baseEntries);
const thA = info1.allThreads.get("e1");
const thTimer = info1.allThreads.get("e4");

assert.equal(H.syncDrawerWorking(thA, { allowAutoScroll: true }), true);
assert.equal(tdWorkingEl.hidden, false);
assert.ok(tdWorkingEl.className.includes("is-compact"), "active stage must use compact progressive-disclosure layout");
assert.ok(tdWorkingEl.innerHTML.includes("im-bubble is-active is-compact"), "active stage must render compact 3-dot pill");
assert.ok(tdWorkingEl.innerHTML.includes("im-dots"), "active stage must render iMessage 3-dot wave");
assert.equal(tdWorkingEl.innerHTML.includes("im-text"), false, "active stage must omit visible text label");
assert.equal(tdWorkingEl.innerHTML.includes("im-badge"), false, "active stage must omit green active badge");
assert.equal(tdWorkingEl.innerHTML.includes("td-wk-top"), false, "active stage must omit redundant sender name row");
assert.equal(tdWorkingEl.innerHTML.includes('title="'), false, "compact pill must not emit native title attribute (avoid double tooltip)");
assert.ok(tdWorkingEl.innerHTML.includes('data-tip="Collie 正在处理… · 24s"'), "active stage data-tip must carry dynamic nickname + elapsed, got: " + tdWorkingEl.innerHTML);
assert.ok(tdWorkingEl.innerHTML.includes('aria-label="Collie 正在处理… · 24s"'), "active stage aria-label must carry dynamic nickname + elapsed, got: " + tdWorkingEl.innerHTML);
assert.equal(tdWorkingEl.innerHTML.includes("主 Agent"), false);

// 1b) Consecutive live 1s ticks MUST NOT rewrite innerHTML or replace the bubble DOM node;
//     data-tip and aria-label update in place so instant CSS hover tooltip & 3-dot animation never flicker!
const setsBeforeTicks = tdWorkingEl._innerHTMLSets;
const bubbleRefBefore = tdWorkingEl.querySelector(".im-bubble.is-compact");
assert.ok(bubbleRefBefore, "compact bubble element must exist");
currentNow += 1000;
H.syncDrawerWorking(thA, { allowAutoScroll: false });
assert.equal(tdWorkingEl._innerHTMLSets, setsBeforeTicks, "1s tick must NOT rewrite innerHTML");
assert.equal(tdWorkingEl.querySelector(".im-bubble.is-compact"), bubbleRefBefore, "1s tick must keep exact bubble DOM node reference");
assert.equal(bubbleRefBefore.getAttribute("data-tip"), "Collie 正在处理… · 25s", "1s tick must update data-tip in place");
assert.equal(bubbleRefBefore.getAttribute("aria-label"), "Collie 正在处理… · 25s", "1s tick must update aria-label in place");
currentNow += 2000;
H.syncDrawerWorking(thA, { allowAutoScroll: false });
assert.equal(tdWorkingEl._innerHTMLSets, setsBeforeTicks, "subsequent ticks must keep zero innerHTML rebuilds");
assert.equal(tdWorkingEl.querySelector(".im-bubble.is-compact"), bubbleRefBefore, "bubble DOM node must stay stable across ticks");
assert.equal(bubbleRefBefore.getAttribute("data-tip"), "Collie 正在处理… · 27s");
assert.equal(bubbleRefBefore.getAttribute("aria-label"), "Collie 正在处理… · 27s");
currentNow = Date.parse("2026-12-16T14:30:00.000Z");

// Waiting-timer topic without router_busy must NOT show #td-working
assert.equal(H.syncDrawerWorking(thTimer, { allowAutoScroll: true }), false);
assert.equal(tdWorkingEl.hidden, true);

// Notebook topic menu keeps calm breathing dot + accessible nickname prefix when active, and waiting cue on Deploy Watch
H.renderMenu();
assert.ok(thPopList.innerHTML.includes("is-collie-busy"), "topic list must mark collie-busy dot class");
assert.ok(thPopList.innerHTML.includes("Collie 处理中，"), "topic list must include accessible Collie prefix, got: " + thPopList.innerHTML);
assert.ok(thPopList.innerHTML.includes("is-waiting"), "waiting timer topic must remain distinct");

// 2) Custom nickname ("小牧") dynamically propagates across drawer data-tip/aria-label, main timeline, and topic list!
H.setNickname("小牧");
H.syncDrawerWorking(thA, { allowAutoScroll: true });
assert.ok(tdWorkingEl.innerHTML.includes('data-tip="小牧 正在处理… · 24s"'), "custom nickname must update compact #td-working data-tip: " + tdWorkingEl.innerHTML);
assert.ok(tdWorkingEl.innerHTML.includes('aria-label="小牧 正在处理… · 24s"'), "custom nickname must update compact #td-working aria-label: " + tdWorkingEl.innerHTML);
assert.equal(tdWorkingEl.innerHTML.includes("Collie 正在处理"), false);
H.renderMenu();
assert.ok(thPopList.innerHTML.includes("小牧 处理中，"), "custom nickname must update topic list prefix: " + thPopList.innerHTML);

// 3) Stage 2 slow progressively expands with amber bubble + concise nickname copy + in-place meta tick (zero innerHTML rebuild)
const slowRouter = {
  alive: true, status: "working", pane_id: "w1:p1", turn_kind: "chat",
  health: "slow", stall_minutes: 12,
  turn_started_at: "2026-12-16T14:26:00Z",
  last_progress_at: "2026-12-16T14:26:20Z",
};
H.setSup({
  router: slowRouter,
  entries: baseEntries, pending: [], pinned: [], workers: [],
  msg_states: { e3: { state: "processing", since: "2026-12-16T14:26:00Z" } },
  topics: [
    { root_id: "e1", latest_id: "e3", latest_role: "user", latest_at: "2026-12-16T14:29:36Z", topic: "Order Pagination", total_count: 3, entry_ids: ["e1", "e2", "e3"], router_busy: true, router_busy_since: "2026-12-16T14:26:00Z" },
  ],
  threads: [],
});
H.syncDrawerWorking(H.threads(baseEntries).allThreads.get("e1"), { allowAutoScroll: true });
assert.equal(tdWorkingEl.className.includes("is-compact"), false, "slow stage must progressively expand out of compact mode");
assert.ok(tdWorkingEl.innerHTML.includes("is-slow"), "slow stage must render amber is-slow bubble");
assert.ok(tdWorkingEl.innerHTML.includes("im-text"), "slow stage must reveal visible text");
assert.ok(tdWorkingEl.innerHTML.includes("小牧 处理较久 · 暂无新输出"), "slow silent copy must use custom nickname: " + tdWorkingEl.innerHTML);
// Main timeline slow state must NOT carry .working class (which would trigger shimmer color:transparent override)
const supSlow = H.resolveSuper(slowRouter, baseEntries);
assert.equal(supSlow.health, "slow");
assert.equal(supSlow.cls, "working-row say is-health-slow", "main timeline slow must omit .working class so amber color renders cleanly");
// Slow live tick updates .im-meta-tag in place without rebuilding innerHTML or .im-dots
const slowSets = tdWorkingEl._innerHTMLSets;
const slowDotsRef = tdWorkingEl.querySelector(".im-dots");
const slowMetaRef = tdWorkingEl.querySelector(".im-meta-tag.is-slow");
currentNow += 5000;
H.syncDrawerWorking(H.threads(baseEntries).allThreads.get("e1"), { allowAutoScroll: false });
assert.equal(tdWorkingEl._innerHTMLSets, slowSets, "slow tick must NOT rewrite innerHTML");
assert.equal(tdWorkingEl.querySelector(".im-dots"), slowDotsRef, "slow tick must preserve .im-dots DOM node");
assert.equal(slowMetaRef.textContent, "已 4m 5s · 静默 3m", "slow tick must update elapsed meta in place: " + slowMetaRef.textContent);
currentNow = Date.parse("2026-12-16T14:30:00.000Z");

assert.equal(H.headState({ status: "working", health: "slow" }).dot, "warn");
H.renderMenu();
assert.ok(thPopList.innerHTML.includes("小牧 耗时较久"), "topic list must show slow cue with custom nickname");

// 4) Stage 3 stuck -> progressively expands brick-red bubble, preserves action button DOM refs across ticks, uses dot="error", neutral nudged copy
win.CollieI18n.setLang("en", { persist: false, notify: false });
H.setNickname("Nova");
const stuckRouter = {
  alive: true, status: "working", pane_id: "w1:p9", turn_kind: "chat",
  health: "stuck", stall_minutes: 12,
  turn_started_at: "2026-12-16T14:22:00Z",
  last_progress_at: "2026-12-16T14:22:30Z",
};
H.setSup({
  router: stuckRouter,
  entries: baseEntries, pending: [], pinned: [], workers: [],
  msg_states: { e3: { state: "processing", since: "2026-12-16T14:22:00Z" } },
  topics: [
    { root_id: "e1", latest_id: "e3", latest_role: "user", latest_at: "2026-12-16T14:29:36Z", topic: "Order Pagination", total_count: 3, entry_ids: ["e1", "e2", "e3"], router_busy: true, router_busy_since: "2026-12-16T14:22:00Z" },
  ],
  threads: [],
});
H.syncDrawerWorking(H.threads(baseEntries).allThreads.get("e1"), { allowAutoScroll: true });
assert.equal(tdWorkingEl.className.includes("is-compact"), false, "stuck stage must progressively expand out of compact mode");
assert.ok(tdWorkingEl.innerHTML.includes("is-stuck"), "stuck stage must render is-stuck bubble");
assert.ok(tdWorkingEl.innerHTML.includes("Nova may be stuck"), "en stuck copy must use custom nickname: " + tdWorkingEl.innerHTML);
assert.ok(tdWorkingEl.innerHTML.includes("#/p/w1%3Ap9"), "stuck stage must link to router pane terminal");
assert.ok(tdWorkingEl.innerHTML.includes('data-router-nudge="1"'), "stuck stage must include interrupt & resume button");
// Stuck live ticks MUST NOT rebuild innerHTML or replace View terminal / Interrupt & resume button DOM nodes
const stuckSets = tdWorkingEl._innerHTMLSets;
const termBtnRef = tdWorkingEl.querySelector("[data-router-term]");
const nudgeBtnRef = tdWorkingEl.querySelector("[data-router-nudge]");
const stuckTxtRef = tdWorkingEl.querySelector(".im-text");
currentNow += 60000;
H.syncDrawerWorking(H.threads(baseEntries).allThreads.get("e1"), { allowAutoScroll: false });
assert.equal(tdWorkingEl._innerHTMLSets, stuckSets, "stuck tick must NOT rewrite innerHTML");
assert.equal(tdWorkingEl.querySelector("[data-router-term]"), termBtnRef, "stuck tick must preserve View terminal link DOM ref");
assert.equal(tdWorkingEl.querySelector("[data-router-nudge]"), nudgeBtnRef, "stuck tick must preserve Interrupt & resume button DOM ref");
assert.ok(stuckTxtRef.textContent.includes("8m without output"), "stuck tick must update silent minutes in place: " + stuckTxtRef.textContent);
currentNow = Date.parse("2026-12-16T14:30:00.000Z");

// Neutral nudged wording (does not say "auto-resumed" after a manual nudge)
const nudgedRouter = { ...stuckRouter, nudged: true };
const supNudged = H.resolveSuper(nudgedRouter, baseEntries);
assert.ok(supNudged.text.includes("still no output after resume"), "neutral en nudged copy expected: " + supNudged.text);
assert.equal(H.headState(stuckRouter).dot, "error", "topbar stuck dot must use error (--danger red), not gray failed");
H.renderMenu();
assert.ok(thPopList.innerHTML.includes("Nova stuck"), "topic list must show en stuck cue with custom nickname");

// 4b) visibilitychange pauses routerHealthTickTimer when hidden and resumes on foreground return
assert.ok(H.healthTimerId() > 0, "health tick timer should be armed while drawer is open and visible");
doc.hidden = true;
doc.dispatchEvent({ type: "visibilitychange" });
assert.equal(H.healthTimerId(), 0, "visibilitychange(hidden) must stop routerHealthTickTimer");
doc.hidden = false;
doc.dispatchEvent({ type: "visibilitychange" });
assert.ok(H.healthTimerId() > 0, "visibilitychange(visible) must resume routerHealthTickTimer while active");

// 5) Background worker turn on topic keeps clean compact 3-dot pill with dynamic nickname (KISS, no router_busy_source)
win.CollieI18n.setLang("zh", { persist: false, notify: false });
H.setSup({
  router: {
    alive: true, status: "working", pane_id: "w1:p9", turn_kind: "background",
    health: "active", stall_minutes: 12,
    turn_started_at: "2026-12-16T14:29:45Z",
    last_progress_at: "2026-12-16T14:29:55Z",
  },
  entries: baseEntries, pending: [], pinned: [], workers: [],
  msg_states: {},
  topics: [
    { root_id: "e1", latest_id: "e3", latest_role: "user", latest_at: "2026-12-16T14:29:36Z", topic: "Order Pagination", total_count: 3, entry_ids: ["e1", "e2", "e3"], router_busy: true, router_busy_since: "2026-12-16T14:29:45Z" },
  ],
  threads: [],
});
H.syncDrawerWorking(H.threads(baseEntries).allThreads.get("e1"), { allowAutoScroll: true });
assert.ok(tdWorkingEl.innerHTML.includes('data-tip="Nova 正在处理… · 15s"'), "background topic turn compact pill keeps clean nickname + elapsed in data-tip: " + tdWorkingEl.innerHTML);
assert.ok(tdWorkingEl.innerHTML.includes('aria-label="Nova 正在处理… · 15s"'), "background topic turn compact pill keeps clean nickname + elapsed in aria-label: " + tdWorkingEl.innerHTML);
assert.equal(tdWorkingEl.innerHTML.includes("im-text"), false, "background active stage must stay compact 3-dot pill");

// 6) atBottom scroll guard: when user scrolled up reading history, mounting #td-working must NOT hijack scrollTop
tdWorkingEl.hidden = true;
tdWorkingEl._tdWkSig = "";
tdBodyEl.scrollHeight = 1200;
tdBodyEl.clientHeight = 400;
tdBodyEl.scrollTop = 100; // far above bottom!
H.syncDrawerWorking(H.threads(baseEntries).allThreads.get("e1"), { allowAutoScroll: true });
assert.equal(tdBodyEl.scrollTop, 100, "mounting #td-working while scrolled up must NOT hijack scrollTop");

// 7) SSE disconnect freezes bubble into calm static gray offline state (zero bouncing im-dots)
H.setOffline(true);
H.syncDrawerWorking(H.threads(baseEntries).allThreads.get("e1"), { allowAutoScroll: false });
assert.ok(tdWorkingEl.innerHTML.includes("is-offline"), "SSE disconnect must render static offline bubble");
assert.ok(tdWorkingEl.innerHTML.includes("连接已断开，重连后同步 Nova 状态"), "offline copy must use custom nickname");
assert.equal(tdWorkingEl.innerHTML.includes("im-dots"), false, "offline state must freeze/hide bouncing dots");

console.log("router typing health UI & nickname tests passed!");
`

	out, err := runNodeScript(t, ".", script, appJSPath)
	if err != nil {
		t.Fatalf("router typing health UI test failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "router typing health UI & nickname tests passed!") {
		t.Fatalf("expected Node VM completion marker in output, got:\n%s", out)
	}
}
