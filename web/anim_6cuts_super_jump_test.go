package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAnim6CutsAndSuperJumpContracts verifies all 6 KISS animation/style
// performance cuts plus the .super-jump anti-overlap fix across web/ and docs/demo/:
//  1. Cut 1: Subtree-invalidating :has() rules removed from #v-collie, #thread-drawer,
//     .viewer.chatbg, and .say rows; static .has-tight-next / .has-sep-next classes
//     computed during render & in-place promotion, and #thread-drawer.is-inline-focus
//     maintained cleanly by syncCollieInlineFocus().
//  2. Cut 2: Programmatic scroll on #v-collie .viewer.chatbg never arms .is-scrolling.
//  3. Cut 3: Drawer open/close preserves parked offscreen rows through setSideCollapsed
//     and defers #td-workers _syncScrollFade while gliding.
//  4. Cut 4: Drawer widen/narrow drops per-frame scrollHeight forced reflow, removes
//     transition: padding on .is-drawer-widening/.is-drawer-narrowing, and skips
//     tdBodyEl scroll work during layout glide.
//  5. Cut 5: cm-ink-block / cm-ink-line / cm-wk-in / cm-wk-in-pick use pure GPU
//     compositor properties (no mask-position); npScrollRO stays silent during
//     _npTrans / _inNotebookTransition.
//  6. Cut 6: Switching Notebook tabs triggers 0 class mutations on #v-collie;
//     1440px drawer left-slot entry/exit and manual sidebar recall with stale lock
//     preserve 0px reading anchor shift.
//  7. Cut 7: .super-jump remains centered over composer while avoiding overlap with
//     #super-working (.is-jump-clear) and bottom bubbles in 3-column / mobile layouts.
func TestAnim6CutsAndSuperJumpContracts(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	appCSSPath := filepath.Join(tmpDir, "app.css")
	threadJSPath := filepath.Join(tmpDir, "app-thread.js")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	if err := os.WriteFile(appCSSPath, AppCSS(), 0o600); err != nil {
		t.Fatalf("write app.css: %v", err)
	}
	if err := os.WriteFile(threadJSPath, AppThreadJS(), 0o600); err != nil {
		t.Fatalf("write app-thread.js: %v", err)
	}

	script := `
"use strict";
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const appSrc = fs.readFileSync(process.argv[1], "utf8");
const cssSrc = fs.readFileSync(process.argv[2], "utf8");
const threadSrc = fs.readFileSync(process.argv[3], "utf8");
const demoCssSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.css"), "utf8");
const demoAppSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.js"), "utf8");
const demoThreadSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app-thread.js"), "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const cacheSrc = fs.readFileSync(path.join(process.cwd(), "cache.js"), "utf8");

// ── 1. Static CSS & JS Contracts (web/ + docs/demo/ parity) ──
for (const [label, css] of [["web/app.css", cssSrc], ["docs/demo/app.css", demoCssSrc]]) {
  // Cut 1: Subtree :has() bombs removed
  assert.equal(css.includes("#v-collie:is(.is-inline-focus, :has("), false, label + ": #v-collie must not use :has() fallback");
  assert.equal(css.includes("#thread-drawer:has(#td-list form.reply-inline"), false, label + ": #thread-drawer must use .is-inline-focus class");
  assert.equal(css.includes(".viewer.chatbg:has(.reply-inline:not([hidden]))"), false, label + ": redundant .viewer.chatbg:has(.reply-inline) removed");
  assert.equal(css.includes(":not(:has(+ :is(.say.cont"), false, label + ": .say sibling :not(:has(+ ...)) replaced by static classes");
  assert.ok(css.includes("#v-collie.is-inline-focus #super-jump {"), label + ": #v-collie.is-inline-focus hides #super-jump");
  assert.ok(css.includes("#thread-drawer.is-inline-focus #td-jump:not(.has-unread) {"), label + ": #thread-drawer.is-inline-focus hides #td-jump");
  assert.ok(css.includes(":not([data-tight-next], [data-sep-next]) .msg-acts"), label + ": desktop .say uses [data-tight-next] / [data-sep-next]");
  assert.ok(css.includes(":not([data-tight-next]) .msg-acts"), label + ": touch .say uses [data-tight-next]");

  // Cut 4: No transition: padding on widening/narrowing drawers
  assert.equal(css.includes("transition: padding 300ms"), false, label + ": drawer resize must not transition padding");

  // Cut 5: Compositor-only ink/working keyframes (zero mask-position)
  for (const kf of ["cm-ink-block", "cm-ink-line", "cm-wk-in", "cm-wk-in-pick"]) {
    const m = css.match(new RegExp("@keyframes " + kf + "\\s*\\{[\\s\\S]*?\\n\\}"));
    assert.ok(m, label + ": defines @keyframes " + kf);
    assert.equal(m[0].includes("mask-position"), false, label + ": " + kf + " must not animate non-composited mask-position");
  }

  // Cut 7: Centered .super-jump + working-row & 3-col / mobile tail clearance
  assert.ok(css.includes("#v-collie .working-row.say.is-jump-clear {\n  padding-bottom: 54px;\n}"), label + ": #super-working.is-jump-clear reserves 54px below thinking row");
  assert.ok(css.includes(".app #v-collie.has-notes.notes-left > .viewer.chatbg > #super-thread:not(:has(+ .working-row:not([hidden]))) {\n    padding-bottom: 56px;\n  }"), label + ": 3-column mode reserves 56px below last bubble");
  assert.ok(css.includes(".super-jump.stage-return {\n    bottom: calc(100% + 12px);\n  }\n  #v-collie > .viewer.chatbg > #super-thread:not(:has(+ .working-row:not([hidden]))) {\n    padding-bottom: 52px;\n  }"), label + ": mobile reserves 52px below last bubble");
}

for (const [label, js] of [["web/app.js", appSrc], ["docs/demo/app.js", demoAppSrc]]) {
  assert.ok(js.includes("if (_parkedSuperRows.length && !opts.fromNotebook) flushParkedSuperRows();"), label + ": Cut 3 preserves parked rows across notebook sidebar collapse");
  assert.ok(js.includes("if (!isLayoutGliding() && !_npTrans && !_inNotebookTransition) scheduleNotebookScrollEdge();"), label + ": Cut 5 silences npScrollRO during notebook transitions");
  assert.ok(js.includes("function syncSuperJumpWorkingClearance("), label + ": Cut 7 syncs #super-working.is-jump-clear");
  const resizeBlock = js.slice(js.indexOf("const applyResizeFrame = (e) => {"), js.indexOf("_drawerGlideCleanup = (snap) => {"));
  assert.ok(resizeBlock.length > 0 && !resizeBlock.includes("drawerScroller.scrollHeight"), label + ": Cut 4 removes per-frame drawerScroller.scrollHeight forced reflow");
}

for (const [label, js] of [["web/app-thread.js", threadSrc], ["docs/demo/app-thread.js", demoThreadSrc]]) {
  assert.ok(js.includes("if (!deferFade && !isLayoutGliding()) tdWorkersEl._syncScrollFade?.();"), label + ": Cut 3 defers tdWorkersEl._syncScrollFade during desktop glide");
  assert.ok(js.includes('tdBodyEl.addEventListener("scroll", () => {\n        if (isLayoutGliding()) return;'), label + ": Cut 4 skips tdBodyEl scroll work while gliding");
}

// ── 2. Runtime Node VM Verification across Cuts 1, 2, 3, 5, 6, 7 ──
function makeClassList(el, onMutate) {
  const set = new Set();
  const sync = () => { el._className = [...set].join(" "); };
  return {
    add(...xs) { for (const x of xs) if (x) { set.add(x); onMutate?.(el, "add", x); } sync(); },
    remove(...xs) { for (const x of xs) { set.delete(x); onMutate?.(el, "remove", x); } sync(); },
    toggle(x, force) {
      const on = force === undefined ? !set.has(x) : !!force;
      if (on) set.add(x); else set.delete(x);
      onMutate?.(el, "toggle", x);
      sync();
      return on;
    },
    contains(x) { return set.has(x); },
    _setFromString(s) {
      set.clear();
      for (const tok of String(s || "").trim().split(/\s+/)) if (tok) set.add(tok);
      sync();
    },
    toString() { return [...set].join(" "); },
  };
}

let colClassMutations = 0;
function makeEl(id = "", tag = "DIV") {
  const attrs = new Map();
  const listeners = new Map();
  const styleProps = new Map();
  const qsCache = new Map();
  const el = {
    id, tagName: tag, nodeType: 1, hidden: false, inert: false, isConnected: true,
    _className: "", textContent: "", value: "", innerHTML: "",
    dataset: {}, children: [], parentElement: null, parentNode: null,
    _scrollTop: 0, scrollHeight: 1600, scrollWidth: 400, clientHeight: 734, clientWidth: 1140,
    offsetWidth: 1140, offsetHeight: 48,
    style: {
      transform: "", opacity: "", width: "", height: "", willChange: "", transformOrigin: "",
      containIntrinsicBlockSize: "", clipPath: "",
      setProperty(k, v) { styleProps.set(k, String(v)); },
      removeProperty(k) { styleProps.delete(k); },
      getPropertyValue(k) { return styleProps.get(k) || ""; },
    },
    setAttribute(k, v) {
      attrs.set(k, String(v));
      if (k === "class") el.classList._setFromString(v);
      if (k.startsWith("data-")) {
        const dk = k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
        el.dataset[dk] = String(v);
      }
    },
    getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
    removeAttribute(k) { attrs.delete(k); },
    hasAttribute(k) { return attrs.has(k); },
    addEventListener(t, fn) { if (!listeners.has(t)) listeners.set(t, []); listeners.get(t).push(fn); },
    removeEventListener(t, fn) { const a = listeners.get(t); if (a) { const i = a.indexOf(fn); if (i >= 0) a.splice(i, 1); } },
    dispatchEvent(ev) {
      const e = { defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, target: el, currentTarget: el, ...ev };
      for (const fn of [...(listeners.get(e.type) || [])]) fn(e);
      return e;
    },
    append(...ns) { for (const n of ns) if (n && typeof n === "object") el.appendChild(n); },
    prepend() {},
    appendChild(c) { c.parentElement = el; c.parentNode = el; el.children.push(c); return c; },
    removeChild(c) { const i = el.children.indexOf(c); if (i >= 0) el.children.splice(i, 1); c.parentElement = null; c.parentNode = null; return c; },
    insertBefore(c, ref) { c.parentElement = el; c.parentNode = el; const idx = ref ? el.children.indexOf(ref) : -1; if (idx >= 0) el.children.splice(idx, 0, c); else el.children.push(c); return c; },
    remove() { if (el.parentElement) el.parentElement.removeChild(el); },
    replaceWith() {}, replaceChildren(...ns) { el.children = []; for (const n of ns) if (n && typeof n === "object") el.appendChild(n); },
    contains(other) { let cur = other; while (cur) { if (cur === el) return true; cur = cur.parentElement; } return false; },
    closest(sel) {
      let cur = el;
      while (cur) {
        if (String(sel || "").split(",").some((part) => {
          const s = part.trim();
          if (s === "form.reply-inline[data-inline-box]") return cur.tagName === "FORM" && cur.classList.contains("reply-inline") && cur.hasAttribute("data-inline-box");
          if (s.startsWith("#")) return cur.id === s.slice(1);
          if (s.startsWith(".")) return cur.classList.contains(s.slice(1));
          return false;
        })) return cur;
        cur = cur.parentElement;
      }
      return null;
    },
    matches() { return false; },
    querySelector(s) {
      if (s && s.startsWith("#") && !s.includes(" ")) return getEl(s.slice(1));
      if (!qsCache.has(s)) qsCache.set(s, makeEl("", "DIV"));
      return qsCache.get(s);
    },
    querySelectorAll() { return []; },
    getBoundingClientRect() { return { top: 0, bottom: 48, left: 0, right: 400, width: 400, height: 48 }; },
    animate() {
      const a = { onfinish: null, oncancel: null, cancel() {}, effect: { getComputedTiming: () => ({ progress: 0.5 }) } };
      return a;
    },
    focus() { doc.activeElement = el; }, blur() {}, scrollTo(arg) { if (arg && typeof arg.top === "number") el.scrollTop = arg.top; },
    scrollIntoView() {},
  };
  el.classList = makeClassList(el, (node) => {
    if (node.id === "v-collie") colClassMutations++;
  });
  Object.defineProperty(el, "className", { get() { return el._className; }, set(v) { el.classList._setFromString(v); } });
  Object.defineProperty(el, "scrollTop", {
    get() { return el._scrollTop; },
    set(v) {
      const maxTop = Math.max(0, (el.scrollHeight || 0) - (el.clientHeight || 0));
      el._scrollTop = Math.max(0, Math.min(maxTop, Number(v) || 0));
    },
  });
  return el;
}

const byId = new Map();
const getEl = (id, tag = "DIV") => {
  if (!byId.has(id)) byId.set(id, makeEl(id, tag));
  return byId.get(id);
};

const appEl = getEl("app");
const colEl = getEl("v-collie", "SECTION");
const sideEl = makeEl("side", "ASIDE"); sideEl.classList.add("side");
const sideFullEl = makeEl("side-full", "DIV"); const sideRailEl = makeEl("side-rail", "DIV");
sideEl.appendChild(sideFullEl); sideEl.appendChild(sideRailEl);
sideEl.querySelector = (s) => (s === ".side-full" ? sideFullEl : s === ".side-rail" ? sideRailEl : makeEl("", "DIV"));
sideEl.getBoundingClientRect = () => ({ top: 0, bottom: 900, left: 0, right: appEl.classList.contains("side-collapsed") ? 54 : 300, width: appEl.classList.contains("side-collapsed") ? 54 : 300, height: 900 });
appEl.getBoundingClientRect = () => ({ top: 0, bottom: 900, left: 0, right: 1440, width: 1440, height: 900 });

const scroller = makeEl("super-scroller", "DIV");
scroller.classList.add("viewer", "chatbg");
scroller.clientHeight = 734;
const superThread = getEl("super-thread");
const superWorking = getEl("super-working");
superWorking.classList.add("working-row", "say");
superWorking.hidden = true;
scroller.appendChild(superThread);
scroller.appendChild(superWorking);
colEl.appendChild(scroller);
const notesPane = getEl("notes-pane", "ASIDE");
notesPane.classList.add("notepane", "is-hidden");
notesPane.getBoundingClientRect = () => ({ top: 64, bottom: 464, left: 1140, right: 1420, width: 280, height: 400 });
colEl.appendChild(notesPane);
const superJump = getEl("super-jump", "BUTTON");
superJump.classList.add("super-jump");
superJump.hidden = true;
const superJumpBadge = getEl("super-jump-badge", "SPAN");
superJump.appendChild(superJumpBadge);
const superComposer = getEl("super-composer", "FORM");
superComposer.appendChild(superJump);
colEl.appendChild(superComposer);
appEl.appendChild(colEl);

const tdDrawer = getEl("thread-drawer", "ASIDE");
tdDrawer.hidden = true;
const tdBody = getEl("td-body"); tdBody.clientHeight = 700;
const tdList = getEl("td-list"); tdBody.appendChild(tdList);
const tdWorkers = getEl("td-workers"); tdWorkers.hidden = true;
tdDrawer.appendChild(tdWorkers);
tdDrawer.appendChild(tdBody);
appEl.appendChild(tdDrawer);

// 1440px realistic layout width + line-wrap height model
const ROW_COUNT = 36;
const ROW_GAP = 28;
const TOP_PAD = 32;
const SCROLLER_TOP = 56;
function currentStageW() {
  const sideW = appEl.classList.contains("side-collapsed") ? 54 : 300;
  const drawerW = (appEl.classList.contains("has-drawer") && !appEl.classList.contains("is-drawer-opening")) ? 490 : 0;
  return Math.max(320, 1440 - sideW - drawerW);
}
function currentEffColW() {
  const stageW = currentStageW();
  const leftDock = (appEl.classList.contains("has-drawer") && colEl.classList.contains("has-notes") && colEl.classList.contains("notes-left")) ? 272 : 0;
  if (colEl.classList.contains("has-drawer-col-cap")) {
    const cap = parseFloat(colEl.style.getPropertyValue("--drawer-col-cap"));
    if (cap > 0) return Math.min(780, cap);
  }
  return Math.min(780, Math.max(240, stageW - leftDock - 40));
}
function rowHeight(row) {
  if (row.classList.contains("is-layout-parked")) {
    return (parseFloat(row.style.containIntrinsicBlockSize) || 210);
  }
  return Math.round(210 * (780 / currentEffColW()));
}
function computeScrollHeight() {
  let h = TOP_PAD;
  for (let i = 0; i < superThread.children.length; i++) {
    h += rowHeight(superThread.children[i]);
    if (i < superThread.children.length - 1) h += ROW_GAP;
  }
  if (!superWorking.hidden) h += superWorking.classList.contains("is-jump-clear") ? 86 : 36;
  return h + 30;
}
function clampScrollTop() {
  const maxTop = Math.max(0, computeScrollHeight() - scroller.clientHeight);
  if (scroller._scrollTop > maxTop) scroller._scrollTop = maxTop;
}
Object.defineProperty(scroller, "scrollHeight", { get() { clampScrollTop(); return computeScrollHeight(); } });
Object.defineProperty(scroller, "clientWidth", { get() { return currentStageW(); } });
Object.defineProperty(scroller, "offsetWidth", { get() { return currentStageW(); } });
scroller.getBoundingClientRect = () => ({ top: SCROLLER_TOP, bottom: SCROLLER_TOP + scroller.clientHeight, left: 0, right: currentStageW(), width: currentStageW(), height: scroller.clientHeight });

const msgById = new Map();
const entries = [];
const topicIds = [];
for (let i = 1; i <= ROW_COUNT; i++) {
  const id = "e" + i;
  topicIds.push(id);
  entries.push({ id, role: "collie", topic: "Topic Perf", text: "Message " + i + " wrapping body", at: "2026-12-22T10:00:00Z", ...(i > 1 ? { re: { entry: "e1", who: "Collie", text: "Root" } } : null) });
  const row = makeEl("row-" + id, "DIV");
  row.classList.add("say");
  const msg = makeEl("msg-" + id, "DIV");
  msg.classList.add("msg", "assistant");
  msg.dataset.id = id;
  row.appendChild(msg);
  Object.defineProperty(row, "offsetHeight", { get() { return rowHeight(row); } });
  const docTopOf = () => {
    let y = TOP_PAD;
    for (const ch of superThread.children) {
      if (ch === row) return y;
      y += rowHeight(ch) + ROW_GAP;
    }
    return y;
  };
  const rectFn = () => {
    clampScrollTop();
    const h = rowHeight(row);
    const top = SCROLLER_TOP + docTopOf() - scroller._scrollTop;
    return { top, bottom: top + h, left: 40, right: 40 + currentEffColW(), width: currentEffColW(), height: h };
  };
  row.getBoundingClientRect = rectFn;
  msg.getBoundingClientRect = rectFn;
  row.querySelector = (s) => (s.includes(".msg") ? msg : null);
  msg.closest = (s) => (s.includes(".say") ? row : null);
  superThread.appendChild(row);
  msgById.set(id, msg);
}
superThread.querySelector = (sel) => {
  const m = /data-id="([^"]+)"/.exec(String(sel || ""));
  return m ? (msgById.get(m[1]) || null) : null;
};
superThread.querySelectorAll = (sel) => (String(sel || "").includes(".msg[data-id]") ? [...msgById.values()] : []);

let mockNow = 1000;
let nextTimerId = 1;
const timers = new Map();
let nextRafId = 1;
const rafQueue = new Map();
const idleQueue = [];
const resizeObservers = [];
function drainMotion(ms = 650) {
  const target = mockNow + ms;
  while (mockNow < target) {
    mockNow += 16;
    for (const [id, fn] of [...rafQueue.entries()]) { rafQueue.delete(id); fn(mockNow); }
    for (const [id, t] of [...timers.entries()]) { if (t.at <= mockNow) { timers.delete(id); t.fn(); } }
    while (idleQueue.length) { idleQueue.shift()({ didTimeout: true, timeRemaining: () => 50 }); }
  }
}

const docListeners = new Map();
const doc = {
  documentElement: makeEl("html", "HTML"), body: makeEl("body", "BODY"), head: makeEl("head", "HEAD"),
  hidden: false, visibilityState: "visible", activeElement: null,
  getElementById: (id) => getEl(id),
  querySelector: (sel) => {
    if (sel === ".side") return sideEl;
    if (sel === "#v-collie .viewer.chatbg") return scroller;
    if (sel === "dialog[open]") return null;
    if (sel && sel.startsWith("#") && !sel.includes(" ")) return getEl(sel.slice(1));
    return getEl(sel);
  },
  querySelectorAll: () => [],
  createElement: (tag) => makeEl("", String(tag).toUpperCase()),
  createTextNode: (t) => ({ nodeType: 3, textContent: String(t) }),
  createDocumentFragment: () => makeEl("", "FRAG"),
  addEventListener(t, fn) { if (!docListeners.has(t)) docListeners.set(t, []); docListeners.get(t).push(fn); },
  removeEventListener() {},
  dispatchEvent(ev) {
    const e = { defaultPrevented: false, preventDefault() {}, stopPropagation() {}, ...ev };
    for (const fn of [...(docListeners.get(e.type) || [])]) fn(e);
    return e;
  },
};

const store = new Map();
const ctx = {
  console,
  setTimeout: (fn, delay = 0) => { const id = nextTimerId++; timers.set(id, { at: mockNow + Math.max(0, Number(delay) || 0), fn }); return id; },
  clearTimeout: (id) => { timers.delete(id); },
  setInterval: () => 1, clearInterval() {},
  requestAnimationFrame: (fn) => { const id = nextRafId++; rafQueue.set(id, fn); return id; },
  cancelAnimationFrame: (id) => { rafQueue.delete(id); },
  requestIdleCallback: (fn) => { idleQueue.push(fn); return idleQueue.length; },
  cancelIdleCallback() {},
  queueMicrotask, Promise, URL, URLSearchParams, Date, Math, JSON, Map, Set, RegExp, Error, Number, String, Array, Object,
  CSS: { escape: (s) => String(s), supports: (p, v) => !(p === "animation-timeline") },
  performance: { now: () => mockNow },
  innerWidth: 1440, innerHeight: 900, devicePixelRatio: 2, visualViewport: null,
  location: { href: "http://127.0.0.1/#/collie", origin: "http://127.0.0.1", pathname: "/", search: "", hash: "#/collie", protocol: "http:", host: "127.0.0.1" },
  navigator: { language: "zh-CN", languages: ["zh-CN"], userAgent: "Mozilla/5.0" },
  history: { replaceState() {}, pushState() {} },
  localStorage: { getItem: (k) => (store.has(k) ? store.get(k) : null), setItem: (k, v) => { store.set(k, String(v)); }, removeItem: (k) => { store.delete(k); } },
  sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  matchMedia: (q) => ({ matches: q.includes("min-width: 1281px") || q.includes("min-width: 1280px") || q.includes("min-width: 1px"), addEventListener() {}, removeEventListener() {} }),
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  fetch: async () => ({ ok: true, status: 200, headers: { get: () => "application/json" }, json: async () => ({ ok: true }), text: async () => '{"ok":true}' }),
  Event: class { constructor(t) { this.type = t; } },
  CustomEvent: class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
  EventSource: class { close() {} addEventListener() {} },
  ResizeObserver: class {
    constructor(cb) { this.cb = cb; this.targets = new Set(); resizeObservers.push(this); }
    observe(el) { this.targets.add(el); }
    disconnect() { this.targets.clear(); }
  },
  IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  HTMLDialogElement: { prototype: {} }, HTMLElement: class {}, Element: class {}, Node: { ELEMENT_NODE: 1 },
  document: doc,
};
ctx.window = ctx; ctx.self = ctx; ctx.globalThis = ctx;
vm.createContext(ctx);
vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });
vm.runInContext(cacheSrc, ctx, { filename: "web/cache.js" });

const marker = "  boot();\n})();";
const expose = [
  "  globalThis.__T = {",
  "    setView: (v) => { view = v; },",
  "    setSup: (s) => { sup = normSup(s); },",
  "    setUnreadAnchorApplied: (v) => { unreadAnchorApplied = !!v; },",
  "    setSideCollapsed: (c, o) => setSideCollapsed(c, o),",
  "    setSidePanePref: (p) => { sidePanePref = p; },",
  "    syncNotebookVisibility: (o) => syncNotebookVisibility(o),",
  "    switchNotebookTab: (t) => switchNotebookTab(t),",
  "    openThreadDrawer: (r, a, f, o) => openThreadDrawer(r, a, f, o),",
  "    closeThreadDrawer: (o) => closeThreadDrawer(o),",
  "    buildSuperThreadItems: (c) => buildSuperThreadItems(c),",
  "    syncCollieInlineFocus: (o) => syncCollieInlineFocus(o),",
  "    markProgrammaticScroll: (ms) => markProgrammaticScroll(ms),",
  "    updateSuperJump: (o) => updateSuperJump(o),",
  "    captureColliePos: (s, o) => captureColliePos(s, o),",
  "    beginCollieLayoutLock: (s, o) => beginCollieLayoutLock(s, o),",
  "    getParkedCount: () => _parkedSuperRows.length,",
  "    isLayoutGliding: () => isLayoutGliding(),",
  "    getNpTrans: () => _npTrans,",
  "    ScrollController,",
  "  };",
  "})();",
].join("\n");
vm.runInContext(appSrc.replace(marker, expose), ctx, { filename: "web/app.js" });
vm.runInContext(threadSrc, ctx, { filename: "web/app-thread.js" });

const T = ctx.__T;
T.setView("collie");
T.setUnreadAnchorApplied(true);
T.setSup({
  router: { alive: true, status: "idle" },
  entries,
  topics: [{ root_id: "e1", latest_id: "e36", entry_ids: topicIds, count: topicIds.length, topic: "Topic Perf" }],
  workers: [{ name: "wk-1", label: "Worker 1", status: "working", pane: "p1", thread_root: "e1" }],
  pending: [], pinned: [],
});

// ── Test A (Cut 1): buildSuperThreadItems sets .has-tight-next / .has-sep-next accurately ──
{
  const eList = [
    { id: "m1", role: "collie", text: "first", at: "2026-12-22T10:00:00Z" },
    { id: "m2", role: "collie", text: "second cont", at: "2026-12-22T10:00:10Z" },
    { id: "m3", role: "collie", text: "after gap", at: "2026-12-22T10:25:00Z" },
    { id: "m4", role: "user", text: "user reply", at: "2026-12-22T10:25:05Z" },
  ];
  const emptyThreadInfo = { threads: new Map(), allThreads: new Map(), msgToRoot: new Map(), allMsgToRoot: new Map() };
  const items = T.buildSuperThreadItems({
    r: { alive: true, status: "idle" },
    allEntries: eList, knownEntries: eList, onbActiveNow: false, isEmptyChat: false,
    curThreadInfo: emptyThreadInfo, knownThreadInfo: emptyThreadInfo,
    pendList: [], actionPendIds: new Set(), pinList: [], curDayStamp: "2026-12-22",
    msgCtx: { sig: "ok", byId: new Map() }, routerAuthErr: null, routerRegionErr: null,
  });
  const m1 = items.find((x) => x.entryId === "m1");
  const m2 = items.find((x) => x.entryId === "m2");
  const m3 = items.find((x) => x.entryId === "m3");
  assert.equal(m1.tightNext, true, "Cut 1: .say before .say.cont gets tightNext=true");
  assert.equal(m1.sepNext, false, "Cut 1: .say before .say.cont has sepNext=false");
  assert.ok(m1.render().includes('data-tight-next="1"'), "Cut 1: renders data-tight-next attribute");
  assert.equal(m2.tightNext, false, "Cut 1: .say before .time-sep has tightNext=false");
  assert.equal(m2.sepNext, true, "Cut 1: .say before .time-sep gets sepNext=true");
  assert.ok(m2.render().includes('data-sep-next="1"'), "Cut 1: renders data-sep-next attribute");
  assert.equal(m3.tightNext, false, "Cut 1: .say before .mine has tightNext=false");
  assert.equal(m3.sepNext, false, "Cut 1: .say before .mine has sepNext=false");
  assert.equal(m3.render().includes("data-tight-next") || m3.render().includes("data-sep-next"), false, "Cut 1: .say before .mine has neither attribute");
}

// ── Test B (Cut 1): #thread-drawer.is-inline-focus tracked cleanly without polluting #v-collie ──
{
  tdDrawer.hidden = false;
  const tdForm = makeEl("td-ri", "FORM");
  tdForm.classList.add("reply-inline");
  tdForm.setAttribute("data-inline-box", "e1");
  const tdTa = makeEl("td-ri-ta", "TEXTAREA");
  tdTa.dataset.inlineInput = "e1";
  tdForm.appendChild(tdTa);
  tdList.appendChild(tdForm);
  T.syncCollieInlineFocus({ targetEl: tdTa });
  assert.equal(tdDrawer.classList.contains("is-inline-focus"), true, "Cut 1: drawer inline focus sets #thread-drawer.is-inline-focus");
  assert.equal(colEl.classList.contains("is-inline-focus"), false, "Cut 1: drawer inline focus never sets #v-collie.is-inline-focus");
  T.syncCollieInlineFocus({ targetEl: doc.body });
  assert.equal(tdDrawer.classList.contains("is-inline-focus"), false, "Cut 1: blur clears #thread-drawer.is-inline-focus");
  tdDrawer.hidden = true;
}

// ── Test C (Cut 2): programmatic scroll never arms .is-scrolling on #v-collie .viewer.chatbg ──
{
  T.markProgrammaticScroll(400);
  doc.dispatchEvent({ type: "scroll", target: scroller });
  assert.equal(scroller.classList.contains("is-scrolling"), false, "Cut 2: programmatic scroll on main viewer must not add .is-scrolling");
}

// ── Test D (Cut 6A): switching Notebook tabs causes 0 class mutations on #v-collie ──
{
  T.setSidePanePref("threads");
  T.syncNotebookVisibility({ immediate: true });
  drainMotion();
  colClassMutations = 0;
  T.switchNotebookTab("pins");
  assert.equal(colClassMutations, 0, "Cut 6A: switching threads->pins causes 0 class mutations on #v-collie");
  T.switchNotebookTab("threads");
  assert.equal(colClassMutations, 0, "Cut 6A: switching pins->threads causes 0 class mutations on #v-collie");
}

// ── Test E (Cut 3 + Cut 6B): 1440px drawer open/close keeps parked rows alive + 0px anchor jump + manual sidebar recall with stale lock ──
{
  function pickAnchor() {
    const snap = T.captureColliePos(scroller, { pinScreen: true });
    assert.ok(snap && snap.anchorId, "captureColliePos returns anchor");
    return { id: snap.anchorId, top: msgById.get(snap.anchorId).getBoundingClientRect().top };
  }
  scroller.scrollTop = 3200;
  T.ScrollController.setBottomStick(false);
  T.ScrollController.rememberReadingPosition(scroller);
  const ancOpen = pickAnchor();

  let workerFadeCallsDuringGlide = 0;
  const origSyncFade = tdWorkers._syncScrollFade;
  tdWorkers._syncScrollFade = () => {
    if (T.isLayoutGliding()) workerFadeCallsDuringGlide++;
    origSyncFade?.();
  };

  T.openThreadDrawer("e1", "e18", "e18");
  assert.ok(T.getParkedCount() > 0, "Cut 3: openThreadDrawer preserves parked offscreen rows across autoCollapseSide");
  assert.equal(workerFadeCallsDuringGlide, 0, "Cut 3: #td-workers syncFade skipped during open glide");
  assert.equal(Math.abs(msgById.get(ancOpen.id).getBoundingClientRect().top - ancOpen.top), 0, "Cut 6B: 1440 fromDrawer open frame 0 has 0px anchor shift");
  drainMotion(800);
  assert.equal(Math.abs(msgById.get(ancOpen.id).getBoundingClientRect().top - ancOpen.top), 0, "Cut 6B: 1440 fromDrawer open settled has 0px anchor shift");
  assert.equal(T.getParkedCount(), 0, "Cut 3: parked rows cleanly unparked after glide");

  // Manual sidebar expand -> collapse with a STALE collieLayoutLock present -> still 0px anchor jump!
  scroller.scrollTop = 4100;
  T.ScrollController.rememberReadingPosition(scroller);
  const ancSide = pickAnchor();
  T.beginCollieLayoutLock({ atBottom: false, anchorId: "e2", anchorOffset: 0, scrollTop: 200 }, { duration: 600, skipInitialApply: true });
  T.setSideCollapsed(false);
  assert.equal(Math.abs(msgById.get(ancSide.id).getBoundingClientRect().top - ancSide.top), 0, "Cut 6B: manual sidebar expand ignores stale lock (frame 0 = 0px)");
  drainMotion(800);
  assert.equal(Math.abs(msgById.get(ancSide.id).getBoundingClientRect().top - ancSide.top), 0, "Cut 6B: manual sidebar expand settled = 0px");

  T.beginCollieLayoutLock({ atBottom: false, anchorId: "e2", anchorOffset: 0, scrollTop: 200 }, { duration: 600, skipInitialApply: true });
  T.setSideCollapsed(true);
  assert.equal(Math.abs(msgById.get(ancSide.id).getBoundingClientRect().top - ancSide.top), 0, "Cut 6B: manual sidebar collapse recall ignores stale lock (frame 0 = 0px)");
  drainMotion(800);
  assert.equal(Math.abs(msgById.get(ancSide.id).getBoundingClientRect().top - ancSide.top), 0, "Cut 6B: manual sidebar collapse recall settled = 0px");

  // Close drawer back to right slot -> 0px anchor jump + parked rows preserved during close
  const ancClose = pickAnchor();
  T.closeThreadDrawer();
  assert.equal(Math.abs(msgById.get(ancClose.id).getBoundingClientRect().top - ancClose.top), 0, "Cut 6B: 1440 fromDrawer close frame 0 = 0px");
  drainMotion(800);
  assert.equal(Math.abs(msgById.get(ancClose.id).getBoundingClientRect().top - ancClose.top), 0, "Cut 6B: 1440 fromDrawer close settled = 0px");
}

// ── Test F (Cut 7): #super-working gets .is-jump-clear when #super-jump is visible ──
{
  superWorking.hidden = false;
  scroller.scrollTop = 1000; // scrolled up -> #super-jump becomes visible
  T.updateSuperJump();
  assert.equal(superJump.hidden, false, "Cut 7: #super-jump visible when scrolled up");
  assert.equal(superWorking.classList.contains("is-jump-clear"), true, "Cut 7: #super-working adds .is-jump-clear while #super-jump is visible");
  scroller.scrollTop = scroller.scrollHeight;
  T.updateSuperJump({ dist: 0 });
  assert.equal(superWorking.classList.contains("is-jump-clear"), false, "Cut 7: #super-working clears .is-jump-clear when #super-jump hides");
}

console.log("ALL_ANIM_6CUTS_SUPER_JUMP_OK");
`

	out, err := runNodeScript(t, ".", script, appJSPath, appCSSPath, threadJSPath)
	if err != nil {
		t.Fatalf("anim 6 cuts & super-jump test failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "ALL_ANIM_6CUTS_SUPER_JUMP_OK") {
		t.Fatalf("expected completion marker, got:\n%s", out)
	}
}
