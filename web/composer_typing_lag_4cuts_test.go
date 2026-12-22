package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestComposerTypingLag4CutsContracts verifies all 4 KISS composer typing & IME
// latency cuts across web/ and docs/demo/ both statically and in a Node VM:
//  1. P0-1: #v-collie drops subtree-invalidating :has() fallback and relies on
//     JS-maintained .is-inline-focus across focusin, focusout, and parking.
//  2. P0-2: bindCompositionGuard onEnd schedules live updates asynchronously via
//     scheduleLiveUpdates(0) (zero synchronous flush inside compositionend),
//     liveComposeTimer fallback is relaxed to 1200ms, and pending SSE masks are
//     never dropped even if scroll/viewport/sheet deferral is active.
//  3. P1-3: Global _scrollKeys ignores INPUT/TEXTAREA/contentEditable targets,
//     programmatic & unprompted scrolls exit before touching scrollHeight, and
//     non-wheel scroll on #v-collie .viewer.chatbg defers .is-scrolling to rAF.
//  4. P1-4: Focusing #super-input toggles html.is-composer-focus to pause
//     non-essential sidebar/notebook/in-thread spinner animations, resumes them
//     on blur/park/tab-hide, and leaves Collie's header dot, thinking shimmer,
//     and paw-print breathing intact.
func TestComposerTypingLag4CutsContracts(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	appCSSPath := filepath.Join(tmpDir, "app.css")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	if err := os.WriteFile(appCSSPath, AppCSS(), 0o600); err != nil {
		t.Fatalf("write app.css: %v", err)
	}

	script := `
"use strict";
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const appSrc = fs.readFileSync(process.argv[1], "utf8");
const cssSrc = fs.readFileSync(process.argv[2], "utf8");
const demoAppSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.js"), "utf8");
const demoCssSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.css"), "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const cacheSrc = fs.readFileSync(path.join(process.cwd(), "cache.js"), "utf8");

// ── 1. Static CSS & JS Parity (web/ + docs/demo/) ──
for (const [label, css] of [["web/app.css", cssSrc], ["docs/demo/app.css", demoCssSrc]]) {
  // P0-1: Zero :has() inline-focus rules on #v-collie; all 4 #v-collie.is-inline-focus rules present
  assert.equal(css.includes("#v-collie:is(.is-inline-focus, :has("), false, label + ": must not use #v-collie :has() inline-focus fallback");
  const inlineMatches = css.match(/#v-collie\.is-inline-focus\s+#super-jump/g) || [];
  assert.ok(inlineMatches.length >= 4, label + ": expected 4 #v-collie.is-inline-focus #super-jump rules, got " + inlineMatches.length);

  // P1-4: html.is-composer-focus pauses sidebar/notebook/in-thread spinners without touching brand cues
  const focusRuleMatch = css.match(/html\.is-composer-focus[\s\S]*?animation:\s*none;\s*\}/);
  assert.ok(focusRuleMatch, label + ": missing html.is-composer-focus peripheral animation pause block");
  const focusBlock = focusRuleMatch[0];
  for (const wantSel of [
    "html.is-composer-focus .side .dot.working::after",
    "html.is-composer-focus .side .dot.waiting::after",
    "html.is-composer-focus .side.is-plan-a .nav-auto-slim .auto-meta.is-queued::before",
    "html.is-composer-focus .notepane .dot.working::after",
    "html.is-composer-focus .th-pop-dot.is-worker::after",
    "html.is-composer-focus .th-pop-dot.is-collie-busy",
    "html.is-composer-focus #super-thread .dl-spin::after",
  ]) {
    assert.ok(focusBlock.includes(wantSel), label + ": html.is-composer-focus block missing " + wantSel);
  }
  for (const keepCue of [".ms-paw", "#collie-head-btn", ".working-row", ".rr-ico"]) {
    assert.equal(focusBlock.includes(keepCue), false, label + ": html.is-composer-focus must preserve Collie cue " + keepCue);
  }
}

for (const [label, js] of [["web/app.js", appSrc], ["docs/demo/app.js", demoAppSrc]]) {
  assert.ok(js.includes("const LIVE_COMPOSE_FALLBACK_MS = 1200;"), label + ": P0-2 sets LIVE_COMPOSE_FALLBACK_MS = 1200");
  assert.ok(js.includes("if (liveUpdateMask) scheduleLiveUpdates(0);"), label + ": P0-2 defers compositionend flush via scheduleLiveUpdates(0)");
  assert.ok(js.includes('if (tag === "INPUT" || tag === "TEXTAREA" || t?.isContentEditable) return;'), label + ": P1-3 skips editable targets in _scrollKeys");
  assert.ok(js.includes("function bindComposerFocusGuard(el)"), label + ": P1-4 binds #super-input focus guard");
}

// ── 2. Runtime Node VM Verification across all 4 cuts ──
function makeClassList(el) {
  const set = new Set();
  const sync = () => { el._className = [...set].join(" "); };
  return {
    add(...xs) { for (const x of xs) if (x) set.add(x); sync(); },
    remove(...xs) { for (const x of xs) set.delete(x); sync(); },
    toggle(x, force) {
      const on = force === undefined ? !set.has(x) : !!force;
      if (on) set.add(x); else set.delete(x);
      sync();
      return on;
    },
    contains(x) { return set.has(x); },
    _setFromString(s) { set.clear(); for (const t of String(s || "").trim().split(/\s+/)) if (t) set.add(t); sync(); },
    toString() { return [...set].join(" "); },
  };
}

function makeEl(id = "", tag = "DIV") {
  const attrs = new Map();
  const listeners = new Map();
  const styleProps = new Map();
  const qsCache = new Map();
  const el = {
    id, tagName: tag, localName: tag.toLowerCase(), nodeType: 1,
    hidden: false, inert: false, disabled: false, readOnly: false, isConnected: true,
    isContentEditable: false,
    _className: "", textContent: "", value: "", innerHTML: "",
    dataset: {}, children: [], parentElement: null, parentNode: null,
    scrollTop: 0, scrollLeft: 0, _scrollHeight: 2000, scrollWidth: 400, clientHeight: 700, clientWidth: 1140,
    offsetWidth: 1140, offsetHeight: 48,
    style: {
      transform: "", opacity: "", width: "", height: "",
      setProperty(k, v) { styleProps.set(k, String(v)); },
      removeProperty(k) { styleProps.delete(k); },
      getPropertyValue(k) { return styleProps.get(k) || ""; },
    },
    setAttribute(k, v) { attrs.set(k, String(v)); if (k === "class") el.classList._setFromString(v); },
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
    appendChild(c) { c.parentElement = el; c.parentNode = el; el.children.push(c); return c; },
    removeChild(c) { const i = el.children.indexOf(c); if (i >= 0) el.children.splice(i, 1); c.parentElement = null; c.parentNode = null; return c; },
    replaceWith() {}, replaceChildren() {}, remove() {},
    contains(other) { let cur = other; while (cur) { if (cur === el) return true; cur = cur.parentElement; } return false; },
    closest(sel) {
      let cur = el;
      while (cur) {
        if (String(sel || "").split(",").some((part) => {
          const s = part.trim();
          if (s === "form.reply-inline[data-inline-box]") return cur.tagName === "FORM" && cur.classList.contains("reply-inline") && cur.hasAttribute("data-inline-box");
          if (s === "#v-collie .viewer.chatbg") return cur.classList.contains("viewer") && cur.classList.contains("chatbg") && cur.parentElement?.id === "v-collie";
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
    focus() { doc.activeElement = el; el.dispatchEvent({ type: "focus", target: el }); doc.dispatchEvent({ type: "focusin", target: el }); },
    blur() {
      const prev = doc.activeElement;
      if (prev === el) doc.activeElement = doc.body;
      el.dispatchEvent({ type: "blur", target: el });
      doc.dispatchEvent({ type: "focusout", target: el, relatedTarget: doc.body });
    },
    scrollTo() {}, scrollIntoView() {},
  };
  el.classList = makeClassList(el);
  Object.defineProperty(el, "className", { get() { return el._className; }, set(v) { el.classList._setFromString(v); } });
  Object.defineProperty(el, "scrollHeight", {
    configurable: true,
    get() { return el._scrollHeight; },
    set(v) { el._scrollHeight = v; },
  });
  return el;
}

const byId = new Map();
const getEl = (id, tag = "DIV") => {
  if (!byId.has(id)) byId.set(id, makeEl(id, tag));
  return byId.get(id);
};

const htmlEl = makeEl("html", "HTML");
const bodyEl = makeEl("body", "BODY");
const appEl = getEl("app");
const colEl = getEl("v-collie", "SECTION");
const viewerEl = makeEl("collie-viewer", "DIV");
viewerEl.classList.add("viewer", "chatbg");
const superThread = getEl("super-thread");
const superInput = getEl("super-input", "TEXTAREA");
const superComposer = getEl("super-composer", "FORM");
superComposer.appendChild(superInput);
viewerEl.appendChild(superThread);
colEl.appendChild(viewerEl);
colEl.appendChild(superComposer);
appEl.appendChild(colEl);

// Inline reply form inside #super-thread for P0-1 test
const inlineForm = makeEl("inline-box-1", "FORM");
inlineForm.classList.add("reply-inline");
inlineForm.setAttribute("data-inline-box", "e1");
const inlineTa = makeEl("inline-ta-1", "TEXTAREA");
inlineTa.dataset.inlineInput = "e1";
inlineForm.appendChild(inlineTa);
superThread.appendChild(inlineForm);

let mockNow = 1000;
let seq = 0;
const timers = new Map();
const rafs = new Map();

function runRafs() {
  const batch = [...rafs.entries()];
  rafs.clear();
  for (const [, fn] of batch) fn(mockNow);
}
function advanceTimers(ms) {
  const end = mockNow + ms;
  while (true) {
    let nextId = 0, nextAt = Infinity;
    for (const [id, item] of timers.entries()) {
      if (item.at <= end && item.at < nextAt) { nextAt = item.at; nextId = id; }
    }
    if (!nextId) break;
    mockNow = nextAt;
    const item = timers.get(nextId);
    timers.delete(nextId);
    item.fn();
  }
  mockNow = end;
}

const docListeners = new Map();
const doc = {
  documentElement: htmlEl,
  head: makeEl("head", "HEAD"),
  body: bodyEl,
  activeElement: bodyEl,
  hidden: false,
  visibilityState: "visible",
  hasFocus: () => true,
  createElement: (tag) => makeEl("", tag),
  createDocumentFragment: () => makeEl("frag", "FRAGMENT"),
  getElementById: (id) => getEl(id),
  querySelector: (sel) => {
    if (sel === "dialog[open]") return null;
    if (sel === "#v-collie .viewer.chatbg") return viewerEl;
    if (sel && sel.startsWith("#") && !sel.includes(" ")) return getEl(sel.slice(1));
    return getEl("qs:" + sel);
  },
  querySelectorAll: () => [],
  addEventListener(t, fn) { if (!docListeners.has(t)) docListeners.set(t, []); docListeners.get(t).push(fn); },
  removeEventListener(t, fn) { const a = docListeners.get(t); if (a) { const i = a.indexOf(fn); if (i >= 0) a.splice(i, 1); } },
  dispatchEvent(ev) {
    const e = { defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, target: bodyEl, currentTarget: doc, ...ev };
    for (const fn of [...(docListeners.get(e.type) || [])]) fn(e);
    return e;
  },
};

const storage = new Map();
const ctx = {
  console, Math, Date, JSON, RegExp, Error, TypeError, Map, Set, WeakMap, WeakSet, Promise, Array, Object, Number, String, Boolean,
  parseInt, parseFloat, isNaN, isFinite, encodeURIComponent, decodeURIComponent, URL, URLSearchParams,
  innerWidth: 1440, innerHeight: 900,
  location: { hash: "#/collie", origin: "http://127.0.0.1:7788", pathname: "/", search: "", href: "http://127.0.0.1:7788/#/collie" },
  history: { replaceState() {}, pushState() {} },
  navigator: { clipboard: { writeText: async () => {} }, userAgent: "Mozilla/5.0" },
  performance: { now: () => mockNow },
  requestAnimationFrame: (fn) => { const id = ++seq; rafs.set(id, fn); return id; },
  cancelAnimationFrame: (id) => rafs.delete(id),
  setTimeout: (fn, ms = 0) => { const id = ++seq; timers.set(id, { fn, at: mockNow + ms }); return id; },
  clearTimeout: (id) => timers.delete(id),
  setInterval: () => 0,
  clearInterval: () => {},
  Event: class { constructor(t) { this.type = t; } },
  CustomEvent: class { constructor(t, d) { this.type = t; this.detail = d?.detail; } },
  Element: class {},
  HTMLElement: { prototype: { onbeforematch: null } },
  HTMLDialogElement: { prototype: {} },
  CSS: { escape: (s) => String(s) },
  Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
  ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
  EventSource: class { addEventListener() {} close() {} },
  localStorage: {
    getItem: (k) => (storage.has(k) ? storage.get(k) : null),
    setItem: (k, v) => storage.set(k, String(v)),
    removeItem: (k) => storage.delete(k),
  },
  matchMedia: () => ({ matches: false, addEventListener() {} }),
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  getSelection: () => ({ isCollapsed: true, toString: () => "" }),
  addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  fetch: async () => ({ ok: true, status: 200, json: async () => ({ ok: true }) }),
  document: doc,
};
ctx.window = ctx;
ctx.globalThis = ctx;

vm.runInNewContext(i18nSrc, ctx, { filename: "web/i18n.js" });
vm.runInNewContext(cacheSrc, ctx, { filename: "web/cache.js" });
ctx.CollieI18n.setLang("zh", { persist: false, notify: false });

const marker = "  boot();\n})();";
assert.ok(appSrc.includes(marker), "app.js must end with boot() marker");
const expose = [
  "  let _testSuperRenders = 0, _testSideRenders = 0;",
  "  const _origRenderSuper = renderSuper;",
  "  const _origRenderSide = renderSide;",
  "  renderSuper = (...args) => { _testSuperRenders++; };",
  "  renderSide = (...args) => { _testSideRenders++; };",
  "  globalThis.__t = {",
  "    LIVE_SUPER, LIVE_SIDE, LIVE_COMPOSE_FALLBACK_MS,",
  "    setView: (v) => { view = v; },",
  "    setCollieScrolling: (v) => { collieScrolling = !!v; },",
  "    setCollieMounted: (v) => { collieMounted = !!v; },",
  "    getCounts: () => ({ superRenders: _testSuperRenders, sideRenders: _testSideRenders, liveUpdateMask, deferredScrollMask, superComposing }),",
  "    resetCounts: () => { _testSuperRenders = 0; _testSideRenders = 0; },",
  "    scheduleLiveUpdates, flushLiveUpdates, endCollieUserScroll,",
  "    syncCollieInlineFocus, syncComposerFocusClass, syncAnimPowerState,",
  "    setCollieParked, markProgrammaticScroll,",
  "    _origRenderSuper, _origRenderSide,",
  "  };",
  "})();",
].join("\n");
vm.runInNewContext(appSrc.replace(marker, expose), ctx, { filename: "web/app.js" });
const T = ctx.__t;
T.setView("collie");
T.setCollieMounted(true);

// ── Test A (P0-1): Inline focus class lifecycle incl. view parking ──
assert.equal(colEl.classList.contains("is-inline-focus"), false, "starts without .is-inline-focus");
inlineTa.focus();
assert.equal(colEl.classList.contains("is-inline-focus"), true, "focusing inline textarea sets #v-collie.is-inline-focus");
T.setCollieParked(true);
assert.equal(colEl.classList.contains("is-inline-focus"), false, "parking #v-collie clears #v-collie.is-inline-focus");
T.setCollieParked(false);
inlineTa.focus();
assert.equal(colEl.classList.contains("is-inline-focus"), true, "re-focusing inline textarea re-sets .is-inline-focus");
inlineTa.blur();
assert.equal(colEl.classList.contains("is-inline-focus"), false, "blurring inline textarea clears .is-inline-focus");

// ── Test B (P0-2): IME compositionend async rAF flush + 1200ms fallback + no lost SSE updates ──
T.resetCounts();
assert.equal(T.LIVE_COMPOSE_FALLBACK_MS, 1200, "LIVE_COMPOSE_FALLBACK_MS must be 1200ms");
superInput.dispatchEvent({ type: "compositionstart", target: superInput });
assert.equal(T.getCounts().superComposing, true, "compositionstart enables superComposing");

// SSE arrives during composition
T.scheduleLiveUpdates(T.LIVE_SUPER | T.LIVE_SIDE);
assert.equal(T.getCounts().superRenders, 0, "SSE during composition does not flush immediately");
assert.equal(T.getCounts().sideRenders, 0, "sidebar SSE during composition does not flush immediately");

// At 600ms (> old 450ms, < new 1200ms), composition timer must NOT fire yet
advanceTimers(600);
assert.equal(T.getCounts().superRenders, 0, "600ms into composition does not prematurely flush DOM");

// compositionupdate resets the 1200ms fallback window
superInput.dispatchEvent({ type: "compositionupdate", target: superInput });
advanceTimers(700);
assert.equal(T.getCounts().superRenders, 0, "compositionupdate extends 1200ms fallback window");

// compositionend MUST NOT synchronously call flushLiveUpdates(); it schedules rAF instead
superInput.dispatchEvent({ type: "compositionend", target: superInput });
assert.equal(T.getCounts().superComposing, false, "compositionend clears superComposing");
assert.equal(T.getCounts().superRenders, 0, "compositionend must NOT flush renderSuper synchronously");
assert.equal(T.getCounts().sideRenders, 0, "compositionend must NOT flush renderSide synchronously");
assert.equal(rafs.size > 0, true, "compositionend queues next-frame rAF for pending SSE updates");

runRafs();
assert.equal(T.getCounts().superRenders, 1, "rAF flushes queued LIVE_SUPER cleanly with zero dropped updates");
assert.equal(T.getCounts().sideRenders, 1, "rAF flushes queued LIVE_SIDE cleanly with zero dropped updates");
assert.equal(T.getCounts().liveUpdateMask, 0, "liveUpdateMask drains to 0 after rAF flush");

// Fallback check: stalled composition > 1200ms still flushes so updates never starve
T.resetCounts();
superInput.dispatchEvent({ type: "compositionstart", target: superInput });
T.scheduleLiveUpdates(T.LIVE_SUPER);
advanceTimers(1250);
assert.equal(T.getCounts().superRenders, 1, "stalled composition flushes once 1200ms fallback elapses");
superInput.dispatchEvent({ type: "compositionend", target: superInput });

// Edge case: compositionend while collieScrolling is active must defer LIVE_SUPER cleanly (never lose it)
T.resetCounts();
superInput.dispatchEvent({ type: "compositionstart", target: superInput });
T.scheduleLiveUpdates(T.LIVE_SUPER | T.LIVE_SIDE);
T.setCollieScrolling(true);
superInput.dispatchEvent({ type: "compositionend", target: superInput });
assert.equal(T.getCounts().deferredScrollMask & T.LIVE_SUPER, T.LIVE_SUPER, "scheduleLiveUpdates(0) preserves LIVE_SUPER into deferredScrollMask during scroll");
runRafs();
assert.equal(T.getCounts().sideRenders, 1, "non-deferred LIVE_SIDE flushes on rAF");
assert.equal(T.getCounts().superRenders, 0, "deferred LIVE_SUPER waits for scroll end");
T.endCollieUserScroll(false);
runRafs();
assert.equal(T.getCounts().superRenders, 1, "deferred LIVE_SUPER flushes once scroll ends (0 lost SSE updates)");

// ── Test C (P1-3): _scrollKeys skips inputs, programmatic/unprompted scroll avoids scrollHeight read, rAF .is-scrolling ──
let viewerScrollHeightReads = 0;
Object.defineProperty(viewerEl, "scrollHeight", {
  configurable: true,
  get() { viewerScrollHeightReads++; return 2000; },
});
advanceTimers(3000); // expire any prior scroll intent

const plainInput = makeEl("plain-in", "INPUT");
const editableDiv = makeEl("ce-div", "DIV");
editableDiv.isContentEditable = true;

// Spacebar / arrows in TEXTAREA, INPUT, contentEditable must NOT mark scroll intent
for (const target of [superInput, plainInput, editableDiv]) {
  for (const key of [" ", "ArrowDown", "ArrowUp", "PageDown", "Home", "End"]) {
    doc.dispatchEvent({ type: "keydown", key, target });
  }
}
viewerScrollHeightReads = 0;
doc.dispatchEvent({ type: "scroll", target: viewerEl });
assert.equal(viewerEl.classList.contains("is-scrolling"), false, "typing space/arrows in editable fields must not arm .is-scrolling");
assert.equal(viewerScrollHeightReads, 0, "unprompted scroll after editable-field keydown must not read scrollHeight");

// Programmatic scroll (even with fresh scroll intent) must exit BEFORE reading scrollHeight
doc.dispatchEvent({ type: "keydown", key: "PageDown", target: bodyEl });
T.markProgrammaticScroll(300);
viewerScrollHeightReads = 0;
doc.dispatchEvent({ type: "scroll", target: viewerEl });
assert.equal(viewerEl.classList.contains("is-scrolling"), false, "programmatic scroll must not arm .is-scrolling");
assert.equal(viewerScrollHeightReads, 0, "programmatic scroll must return before touching scrollHeight");

// Real keyboard PageDown outside inputs on #v-collie .viewer.chatbg defers .is-scrolling write to rAF
advanceTimers(400);
doc.dispatchEvent({ type: "keydown", key: "PageDown", target: bodyEl });
doc.dispatchEvent({ type: "scroll", target: viewerEl });
assert.equal(viewerEl.classList.contains("is-scrolling"), false, "capture-phase scroll defers adding .is-scrolling on #v-collie viewer until rAF (no bubble reflow thrash)");
runRafs();
assert.equal(viewerEl.classList.contains("is-scrolling"), true, "rAF applies .is-scrolling on #v-collie viewer after bubbling scroll reads finish");
advanceTimers(260);
assert.equal(viewerEl.classList.contains("is-scrolling"), false, ".is-scrolling clears cleanly after 240ms settle");

// ── Test D (P1-4): html.is-composer-focus lifecycle ──
assert.equal(htmlEl.classList.contains("is-composer-focus"), false, "starts without html.is-composer-focus");
superInput.focus();
assert.equal(htmlEl.classList.contains("is-composer-focus"), true, "focusing #super-input adds html.is-composer-focus");

// Tab background clears html.is-composer-focus; returning visible while still focused restores it
doc.hidden = true;
T.syncAnimPowerState();
assert.equal(htmlEl.classList.contains("is-composer-focus"), false, "hidden tab clears html.is-composer-focus");
doc.hidden = false;
T.syncAnimPowerState();
assert.equal(htmlEl.classList.contains("is-composer-focus"), true, "visible tab restores html.is-composer-focus while #super-input focused");

// Parking #v-collie clears html.is-composer-focus; unparking restores if still focused
T.setCollieParked(true);
assert.equal(htmlEl.classList.contains("is-composer-focus"), false, "parking #v-collie clears html.is-composer-focus");
T.setCollieParked(false);
assert.equal(htmlEl.classList.contains("is-composer-focus"), true, "unparking #v-collie restores html.is-composer-focus when #super-input remains focused");

// Blurring #super-input immediately clears html.is-composer-focus (resuming peripheral animations)
superInput.blur();
assert.equal(htmlEl.classList.contains("is-composer-focus"), false, "blurring #super-input clears html.is-composer-focus so animations resume");

console.log("OK: all 4 composer typing lag KISS cuts verified");
`
	out, err := runNodeScript(t, "", script, appJSPath, appCSSPath)
	if err != nil {
		t.Fatalf("composer typing lag 4-cuts test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "OK: all 4 composer typing lag KISS cuts verified") {
		t.Fatalf("unexpected output:\n%s", out)
	}
}
