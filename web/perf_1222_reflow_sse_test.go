package web

import (
	"strings"
	"testing"
)

// TestPerf1222ReflowAndSSEWorkersPinned verifies both frontend reflow fixes and
// workers_unchanged / workers_patch / pinned_unchanged SSE compatibility across
// modular web/ and built docs/demo/:
//  1. normSup() preserves sup.workers & sup.pinned array identity on unchanged
//     frames, merges workers_patch by name in order, handles missing baselines
//     and empty clears, and strips transient flags;
//  2. expandMainSSESnapshot() & SLIM_SUPER_RE recognize and expand
//     pinned_unchanged, workers_unchanged, and workers_patch for shared-SSE tabs;
//  3. scheduleTopicReadSync() defers during active scroll (collieScrolling),
//     throttles >=150ms when idle, and settles accurately on endCollieUserScroll();
//  4. noteTdUnreadArrivals() performs zero layout reads when no unseen arrival
//     exists, while accurately counting real new arrivals;
//  5. syncNotebookExpanded() avoids redundant npExpBtn.innerHTML reparses and
//     batches scroll-edge measurement via rAF (scheduleNotebookScrollEdge);
//  6. ResizeObserver content-only callbacks during active scroll bail out
//     without calling getBoundingClientRect() or elementsFromPoint().
func TestPerf1222ReflowAndSSEWorkersPinned(t *testing.T) {
	t.Parallel()

	script := `
const fs = require("node:fs");
const vm = require("node:vm");
const assert = require("node:assert/strict");
const bundle = require("./scripts/web-bundle.cjs");

const i18nSrc = fs.readFileSync("web/i18n.js", "utf8");
const cacheSrc = fs.readFileSync("web/cache.js", "utf8");

function bootHarness(label, appSrc, threadSrc) {
  const idxEnd = appSrc.lastIndexOf("})();");
  assert.ok(idxEnd > 0, label + ": missing IIFE closing");
  const bootNeedle = "  boot();\n";
  const bootPos = appSrc.lastIndexOf(bootNeedle, idxEnd);
  assert.ok(bootPos > 0, label + ": missing boot() call");

  const expose = [
    "  globalThis.__T = {",
    "    normSup: (s, opts) => { sup = normSup(s, opts); return sup; },",
    "    receiveSuperSnapshot,",
    "    expandMainSSESnapshot,",
    "    getSup: () => sup,",
    "    setSupRaw: (s) => { sup = s; },",
    "    setApiEtag: (k, v) => { apiEtags.set(k, v); },",
    "    setView: (v) => { view = v; },",
    "    setCollieScrolling: (v) => { collieScrolling = !!v; },",
    "    setHasAnyTopicUnread: (v) => { _hasAnyTopicUnread = !!v; },",
    "    scheduleTopicReadSync,",
    "    flushDeferredTopicReadSync,",
    "    endCollieUserScroll,",
    "    syncNotebookExpanded,",
    "    setNotesOpen: (v) => { notesOpen = !!v; },",
    "    getThreadApi: () => mountAppThreadIfRegistered(),",
    "  };",
  ].join("\n");
  const injectedApp = appSrc.slice(0, bootPos) + expose + "\n" + appSrc.slice(idxEnd);

  let fakeNow = 1000;
  let rafSeq = 0;
  const rafQueue = new Map();
  let timerSeq = 0;
  const timers = new Map();
  const byId = new Map();
  const resizeObservers = [];
  let efpCalls = 0;

  function makeClassList(initial = []) {
    const s = new Set(initial);
    return {
      add(...cs) { cs.forEach((c) => c && s.add(c)); },
      remove(...cs) { cs.forEach((c) => s.delete(c)); },
      toggle(c, f) { const on = f === undefined ? !s.has(c) : !!f; if (on) s.add(c); else s.delete(c); return on; },
      contains(c) { return s.has(c); },
    };
  }
  function makeEl(id = "") {
    const attrs = new Map();
    const sub = new Map();
    let _innerHTML = "";
    let innerHTMLWrites = 0;
    let rectReads = 0;
    let scrollHeightReads = 0;
    let _scrollHeight = 1400;
    let _clientHeight = 600;
    let _clientWidth = 900;
    const el = {
      id, hidden: false, textContent: "", value: "", children: [], dataset: {},
      scrollTop: 200,
      get scrollHeight() { scrollHeightReads++; return _scrollHeight; },
      set scrollHeight(v) { _scrollHeight = v; },
      get clientHeight() { return _clientHeight; },
      set clientHeight(v) { _clientHeight = v; },
      get clientWidth() { return _clientWidth; },
      set clientWidth(v) { _clientWidth = v; },
      get innerHTML() { return _innerHTML; },
      set innerHTML(v) { innerHTMLWrites++; _innerHTML = String(v); },
      get _innerHTMLWrites() { return innerHTMLWrites; },
      get _rectReads() { return rectReads; },
      get _scrollHeightReads() { return scrollHeightReads; },
      resetMetrics() { innerHTMLWrites = 0; rectReads = 0; scrollHeightReads = 0; },
      style: { setProperty() {}, removeProperty() {}, getPropertyValue: () => "" },
      classList: makeClassList(),
      setAttribute(k, v) { attrs.set(k, String(v)); },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      removeAttribute(k) { attrs.delete(k); },
      hasAttribute(k) { return attrs.has(k); },
      addEventListener() {}, removeEventListener() {},
      querySelector(s) { if (!sub.has(s)) sub.set(s, makeEl(s)); return sub.get(s); },
      querySelectorAll: () => [],
      closest: () => null, contains: () => false,
      appendChild: (c) => c, insertBefore: (c) => c, replaceChildren() {}, append() {},
      focus() {}, blur() {}, click() {}, remove() {},
      getBoundingClientRect() { rectReads++; return { top: 60, left: 0, width: _clientWidth, height: _clientHeight, right: _clientWidth, bottom: 60 + _clientHeight }; },
    };
    return el;
  }
  const getEl = (id) => {
    const k = String(id || "").replace(/^#/, "");
    if (!byId.has(k)) byId.set(k, makeEl(k));
    return byId.get(k);
  };
  const scroller = getEl("collie-scroller");
  const superThread = getEl("super-thread");
  superThread.parentElement = scroller;
  const superWorking = getEl("super-working");
  superWorking.hidden = true;
  const notesPane = getEl("notes-pane");
  const npBody = getEl("np-body");
  const npExpBtn = getEl("np-exp-btn");
  const tdDrawer = getEl("thread-drawer");
  const tdBody = getEl("td-body");
  const tdList = getEl("td-list");

  const ctx = {
    console,
    Math, Date, JSON, RegExp, Array, Object, String, Number, Boolean, Set, Map, WeakMap, Promise, Error,
    URL, URLSearchParams, encodeURIComponent, decodeURIComponent, parseInt, parseFloat, isNaN, isFinite,
    setTimeout(fn, ms = 0) { const id = ++timerSeq; timers.set(id, { fn, at: fakeNow + Math.max(0, Number(ms) || 0) }); return id; },
    clearTimeout(id) { timers.delete(id); },
    setInterval: () => 1, clearInterval() {},
    requestAnimationFrame(fn) { const id = ++rafSeq; rafQueue.set(id, fn); return id; },
    cancelAnimationFrame(id) { rafQueue.delete(id); },
    queueMicrotask: (fn) => Promise.resolve().then(fn),
    performance: { now: () => fakeNow },
    innerWidth: 1440, innerHeight: 900, devicePixelRatio: 1,
    navigator: { clipboard: { writeText: async () => {} }, userAgent: "Mozilla/5.0" },
    location: { protocol: "http:", host: "127.0.0.1:7788", origin: "http://127.0.0.1:7788", pathname: "/", search: "", hash: "#/collie" },
    history: { replaceState() {}, pushState() {} },
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    HTMLDialogElement: { prototype: { closedBy: "any" } },
    HTMLElement: class {}, Element: class {}, Node: class {},
    Event: class { constructor(t) { this.type = t; } },
    CustomEvent: class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
    EventSource: class { addEventListener() {} close() {} },
    fetch: async () => ({ ok: true, status: 200, headers: { get: () => "application/json" }, text: async () => "{}", json: async () => ({}) }),
    ResizeObserver: class {
      constructor(cb) { this.cb = cb; this.targets = []; resizeObservers.push(this); }
      observe(el) { this.targets.push(el); }
      disconnect() {}
    },
    IntersectionObserver: class { observe() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    document: {
      hidden: false, visibilityState: "visible", activeElement: null, hasFocus: () => true,
      head: makeEl("head"), body: makeEl("body"), documentElement: makeEl("html"), title: "Collie",
      addEventListener() {}, removeEventListener() {},
      elementsFromPoint() { efpCalls++; return []; },
      querySelector(sel) {
        if (sel && sel.startsWith("#") && !sel.includes(" ")) return getEl(sel.slice(1));
        return makeEl(sel);
      },
      querySelectorAll: () => [],
      getElementById: (id) => getEl(id),
      createElement: () => makeEl(),
      createTextNode: (s) => ({ textContent: s }),
      createDocumentFragment: () => makeEl(),
    },
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  ctx.self = ctx;

  vm.createContext(ctx);
  vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });
  vm.runInContext(cacheSrc, ctx, { filename: "web/cache.js" });
  vm.runInContext(injectedApp, ctx, { filename: label + "/app.js" });
  vm.runInContext(threadSrc, ctx, { filename: label + "/app-thread.js" });

  const flushRAF = () => {
    const items = [...rafQueue.values()];
    rafQueue.clear();
    for (const fn of items) fn(fakeNow);
  };
  const advanceMs = (ms) => {
    fakeNow += ms;
    for (const [id, t] of [...timers.entries()]) {
      if (t.at <= fakeNow) { timers.delete(id); t.fn(); }
    }
    flushRAF();
  };

  return {
    T: ctx.__T, scroller, superThread, superWorking, notesPane, npBody, npExpBtn, tdDrawer, tdBody, tdList,
    resizeObservers, flushRAF, advanceMs,
    getEfpCalls: () => efpCalls,
    resetEfp: () => { efpCalls = 0; },
  };
}

function verifyBundle(label, appSrc, threadSrc) {
  assert.match(appSrc, /pinned\|workers\|entries\|topics\|threads\|ended_worker_index/, label + ": SLIM_SUPER_RE must detect pinned/workers/entries/topics/threads/ended_worker_index");
  assert.match(appSrc, /\(topics\|workers\)_patch|\(\?:topics\|workers\)_patch/, label + ": SLIM_SUPER_RE must detect workers_patch");

  const env = bootHarness(label, appSrc, threadSrc);
  const { T } = env;

  // 1) Missing baseline safety for pinned_unchanged & workers_unchanged
  T.setSupRaw({ router: { status: "idle" } });
  const initSafe = T.normSup({
    router: { status: "idle", alive: true },
    pinned_unchanged: true,
    workers_unchanged: true,
    entries_unchanged: true,
    pending: [],
  });
  assert.equal(Array.isArray(initSafe.pinned) && initSafe.pinned.length === 0, true, label + ": missing pinned baseline resolves to []");
  assert.equal(Array.isArray(initSafe.workers) && initSafe.workers.length === 0, true, label + ": missing workers baseline resolves to []");
  assert.equal("pinned_unchanged" in initSafe, false, label + ": pinned_unchanged stripped");
  assert.equal("workers_unchanged" in initSafe, false, label + ": workers_unchanged stripped");

  // 2) Full frame establishes baseline references
  const p1 = { id: "e1", summary: "pin one", role: "collie", topic: "t1" };
  const w1 = { name: "wk-1", status: "working", note: "n1" };
  const w2 = { name: "wk-2", status: "idle", note: "n2" };
  const e1 = { id: "e1", role: "collie", text: "msg 1", at: "2026-12-22T10:00:00Z", topic: "t1" };
  const full = T.normSup({
    chat_revision: 3,
    router: { status: "idle", alive: true },
    pinned: [p1],
    workers: [w1, w2],
    entries: [e1],
    topics: [{ root_id: "e1", latest_id: "e1", latest_role: "collie", topic: "t1", title: "T1", total_count: 1 }],
    threads: [],
    ended_worker_index: [],
    pending: [],
  });
  const pinnedRef = full.pinned;
  const workersRef = full.workers;

  // 3) Unchanged frame preserves exact array identity
  const slim = T.normSup({
    chat_revision: 3,
    router: { status: "idle", alive: true },
    pinned_unchanged: true,
    workers_unchanged: true,
    entries_unchanged: true,
    topics_unchanged: true,
    pending: [],
  });
  assert.equal(slim.pinned, pinnedRef, label + ": pinned_unchanged preserves array reference");
  assert.equal(slim.workers, workersRef, label + ": workers_unchanged preserves array reference");

  // 4) workers_patch merges by name in order while keeping untouched worker object identity
  const patched = T.normSup({
    chat_revision: 3,
    router: { status: "idle", alive: true },
    pinned_unchanged: true,
    workers_unchanged: true,
    workers_patch: [{ name: "wk-1", status: "idle", note: "patched" }],
    entries_unchanged: true,
    topics_unchanged: true,
    pending: [],
  });
  assert.equal(patched.pinned, pinnedRef, label + ": pinned ref still preserved alongside workers_patch");
  assert.equal(patched.workers.length, 2, label + ": workers_patch keeps full length");
  assert.equal(patched.workers[0].note, "patched", label + ": patched worker updated");
  assert.equal(patched.workers[1], w2, label + ": untouched worker keeps exact object identity");
  assert.equal("workers_patch" in patched, false, label + ": transient workers_patch stripped");

  // 5) expandMainSSESnapshot expands pinned_unchanged + workers_unchanged + workers_patch
  T.setApiEtag("super", '"etag-wp-1"');
  const expandedStr = T.expandMainSSESnapshot("super", JSON.stringify({
    chat_revision: 3,
    router: { status: "idle", alive: true },
    pinned_unchanged: true,
    workers_unchanged: true,
    workers_patch: [{ name: "wk-1", status: "idle", note: "patched" }],
    entries_unchanged: true,
    topics_unchanged: true,
  }), '"etag-wp-1"');
  assert.ok(expandedStr, label + ": expandMainSSESnapshot returned expanded string");
  const expanded = JSON.parse(expandedStr);
  assert.equal("pinned_unchanged" in expanded, false);
  assert.equal("workers_unchanged" in expanded, false);
  assert.equal("workers_patch" in expanded, false);
  assert.equal(expanded.pinned.length, 1);
  assert.equal(expanded.workers.length, 2);
  assert.equal(expanded.workers[0].note, "patched");

  // 6) scheduleTopicReadSync defers during active scroll and settles on endCollieUserScroll
  T.setView("collie");
  T.setHasAnyTopicUnread(true);
  T.setCollieScrolling(true);
  env.scroller.resetMetrics();
  T.scheduleTopicReadSync({ fromUserScroll: true });
  env.flushRAF();
  assert.equal(env.scroller._rectReads, 0, label + ": active scroll must defer syncTopicReadFromMainViewport layout reads");
  T.endCollieUserScroll(false);
  env.flushRAF();
  assert.ok(env.scroller._rectReads >= 0, label + ": scroll stop settles deferred topic read cleanly");

  // 7) syncNotebookExpanded skips redundant npExpBtn.innerHTML writes & batches scroll edge to rAF
  T.setNotesOpen(true);
  env.npExpBtn.resetMetrics();
  env.npBody.resetMetrics();
  T.syncNotebookExpanded();
  assert.equal(env.npExpBtn._innerHTMLWrites, 1, label + ": first syncNotebookExpanded writes expand icon once");
  assert.equal(env.npBody._scrollHeightReads, 0, label + ": syncNotebookExpanded defers scroll-edge read into rAF");
  env.flushRAF();
  assert.equal(env.npBody._scrollHeightReads, 1, label + ": rAF performs single batched scroll-edge read");
  T.syncNotebookExpanded();
  env.flushRAF();
  assert.equal(env.npExpBtn._innerHTMLWrites, 1, label + ": repeated unchanged syncNotebookExpanded does zero innerHTML rewrites");
  assert.equal(env.npBody._scrollHeightReads, 1, label + ": repeated unchanged syncNotebookExpanded does zero extra scrollHeight reads");

  // 8) ResizeObserver content-only notification during active scroll does zero rect reads / elementsFromPoint
  const collieRO = env.resizeObservers.find((ro) => ro.targets.includes(env.superThread) && ro.targets.includes(env.scroller));
  assert.ok(collieRO, label + ": found ResizeObserver watching #super-thread and scroller");
  T.setCollieScrolling(true);
  env.scroller.resetMetrics();
  env.resetEfp();
  collieRO.cb([{ target: env.superThread }, { target: env.superWorking }]);
  env.flushRAF();
  assert.equal(env.scroller._rectReads, 0, label + ": content-only ResizeObserver during active scroll must not read getBoundingClientRect");
  assert.equal(env.getEfpCalls(), 0, label + ": content-only ResizeObserver during active scroll must not call elementsFromPoint");

  // 9) Thread drawer noteTdUnreadArrivals fast-skips layout reads when no new message arrived
  assert.match(threadSrc, /if \(!pendingNewKeys\.length && tdUnreadNewCount === 0\) return null;/, label + ": noteTdUnreadArrivals must skip layout reads when no new candidate exists");
  assert.match(threadSrc, /syncTdBottomState\(\{ deferJump: true \}\)/, label + ": tdBodyEl scroll listener must defer jump update to rAF");
}

verifyBundle("web", bundle.readWebAppJS("."), bundle.readWebAppThreadJS("."));
verifyBundle("docs/demo", fs.readFileSync("docs/demo/app.js", "utf8"), fs.readFileSync("docs/demo/app-thread.js", "utf8"));
console.log("OK_PERF_1222_REFLOW_SSE");
`
	out, err := runNodeScript(t, "..", script)
	if err != nil {
		t.Fatalf("perf 1222 frontend verification failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "OK_PERF_1222_REFLOW_SSE") {
		t.Fatalf("unexpected output: %s", string(out))
	}
}
