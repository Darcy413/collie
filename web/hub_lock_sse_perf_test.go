package web

import (
	"strings"
	"testing"
)

// TestSSESlimEndedWorkerIndexFrontendCompatibility verifies that both modular
// web/app.js and built docs/demo/app.js cleanly preserve, update, and clear
// sup.ended_worker_index across full and slim (ended_worker_index_unchanged)
// SSE frames with zero regression to worker lookup, sidebar filtering, task
// search, inline worker chips, and crew index.
func TestSSESlimEndedWorkerIndexFrontendCompatibility(t *testing.T) {
	t.Parallel()

	script := `
const fs = require("node:fs");
const vm = require("node:vm");
const assert = require("node:assert/strict");
const bundle = require("./scripts/web-bundle.cjs");

const i18nSrc = fs.readFileSync("web/i18n.js", "utf8");
const cacheSrc = fs.readFileSync("web/cache.js", "utf8");

function verifyBundle(label, appSrc, panelsSrc) {
  const idxEnd = appSrc.lastIndexOf("})();");
  assert.ok(idxEnd > 0, label + ": missing IIFE closing");
  const bootNeedle = "  boot();\n";
  const bootPos = appSrc.lastIndexOf(bootNeedle, idxEnd);
  assert.ok(bootPos > 0, label + ": missing boot() call");

  const expose = [
    "  globalThis.__T = {",
    "    normSup: (s, opts) => { sup = normSup(s, opts); return sup; },",
    "    getSup: () => sup,",
    "    setState: (s) => { state = s; localState = s; },",
    "    setExt: (x) => { ext = x; },",
    "    setHist: (h) => { hist = h; },",
    "    mountAppPanelsIfRegistered,",
    "    allKnownWorkers,",
    "    buildCollieSessionFilter,",
    "    collectSearchableTasks,",
    "    resolveInlineWorker,",
    "  };",
  ].join("\n");
  const injectedApp = appSrc.slice(0, bootPos) + expose + "\n" + appSrc.slice(idxEnd);

  const makeEl = () => {
    const sub = new Map();
    const el = {
      hidden: false,
      textContent: "",
      innerHTML: "",
      value: "",
      children: [],
      style: { setProperty() {}, removeProperty() {}, getPropertyValue() { return ""; } },
      dataset: {},
      classList: { add() {}, remove() {}, toggle() {}, contains() { return false; } },
      setAttribute() {},
      getAttribute() { return ""; },
      removeAttribute() {},
      addEventListener() {},
      removeEventListener() {},
      querySelector(s) {
        if (!sub.has(s)) sub.set(s, makeEl());
        return sub.get(s);
      },
      querySelectorAll() { return []; },
      closest() { return null; },
      contains() { return false; },
      appendChild(c) { return c; },
      insertBefore(c) { return c; },
      replaceChildren() {},
      append() {},
      focus() {},
      blur() {},
      click() {},
      remove() {},
      getBoundingClientRect() { return { top: 0, left: 0, width: 0, height: 0, right: 0, bottom: 0 }; },
    };
    return el;
  };

  const ctx = {
    console,
    Math, Date, JSON, RegExp, Array, Object, String, Number, Boolean, Set, Map, WeakMap, Promise, Error,
    URL, URLSearchParams,
    encodeURIComponent, decodeURIComponent, parseInt, parseFloat, isNaN, isFinite,
    setTimeout: () => 1, clearTimeout() {}, setInterval: () => 1, clearInterval() {},
    requestAnimationFrame: (fn) => { fn(0); return 1; }, cancelAnimationFrame() {},
    queueMicrotask: (fn) => Promise.resolve().then(fn),
    performance: { now: () => 0 },
    innerWidth: 1440, innerHeight: 900, devicePixelRatio: 2,
    navigator: { clipboard: { writeText: async () => {} }, userAgent: "Mozilla/5.0" },
    location: { protocol: "http:", host: "127.0.0.1:7788", origin: "http://127.0.0.1:7788", pathname: "/", search: "", hash: "#/collie" },
    history: { replaceState() {}, pushState() {} },
    localStorage: { getItem() { return null; }, setItem() {}, removeItem() {} },
    sessionStorage: { getItem() { return null; }, setItem() {}, removeItem() {} },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    HTMLDialogElement: { prototype: { closedBy: "any" } },
    HTMLElement: class {},
    Element: class {},
    Node: class {},
    Event: class { constructor(t) { this.type = t; } },
    CustomEvent: class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
    EventSource: class { addEventListener() {} close() {} },
    fetch: async () => ({ ok: true, status: 200, headers: { get: () => "application/json" }, text: async () => "{}", json: async () => ({}) }),
    ResizeObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    document: {
      hidden: false,
      visibilityState: "visible",
      activeElement: null,
      hasFocus() { return true; },
      head: makeEl(),
      body: makeEl(),
      documentElement: makeEl(),
      title: "Collie",
      addEventListener() {},
      removeEventListener() {},
      querySelector() { return makeEl(); },
      querySelectorAll() { return []; },
      getElementById() { return makeEl(); },
      createElement() { return makeEl(); },
      createTextNode(s) { return { textContent: s }; },
      createDocumentFragment() { return makeEl(); },
    },
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  ctx.self = ctx;

  vm.createContext(ctx);
  vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });
  vm.runInContext(cacheSrc, ctx, { filename: "web/cache.js" });
  vm.runInContext(injectedApp, ctx, { filename: label + "/app.js" });
  vm.runInContext(
    panelsSrc.replace("  return __panelsExport;\n};", "  Object.assign(globalThis.__T, { getCrewIndex });\n  return __panelsExport;\n};"),
    ctx,
    { filename: label + "/app-panels.js" }
  );
  ctx.__T.mountAppPanelsIfRegistered();

  const T = ctx.__T;
  assert.ok(T && typeof T.getCrewIndex === "function", label + ": __T hooks not exposed");

  const nowIso = new Date().toISOString();
  const topWorkers = [
    { name: "wk-live-1", label: "实时任务", kind: "codex", status: "working", ended: false, session: "sess-live-1", created_by: "collie", created_at: nowIso },
  ];
  const initialIndex = [
    {
      name: "wk-arch-1", label: "历史归档任务", kind: "claude", status: "failed", ended: true,
      session: "sess-arch-1", session_key: JSON.stringify(["", "", "sess-arch-1"]),
      created_by: "collie", created_at: nowIso, ended_at: nowIso,
    },
  ];
  T.setState({ agents: [], shells: [], machines: [{ id: "", name: "local", local: true, online: true }] });
  T.setExt([{ id: "ext-1", session: "sess-arch-1", title: "ordinary", live: false }]);
  T.setHist([{ id: "h-1", name: "wk-arch-1", session: "sess-arch-1", kind: "claude", ended: nowIso }]);

  // 1) Initial full snapshot populates ended_worker_index.
  T.normSup({
    router: { status: "idle", alive: true },
    entries: [],
    workers: topWorkers,
    ended_worker_index: initialIndex,
    ended_workers_total: 16,
    ended_workers_omitted: 1,
    pending: [], pinned: [], topics: [],
  });
  assert.equal(T.getSup().ended_worker_index.length, 1, label + ": initial ended_worker_index populated");

  // 2) Incremental slim SSE frame (ended_worker_index omitted + ended_worker_index_unchanged: true)
  //    MUST preserve ended_worker_index, strip the transient flag, and keep all worker lookups intact.
  const slimApplied = T.normSup({
    router: { status: "idle", alive: true },
    entries: [],
    workers: [{ ...topWorkers[0], status: "idle" }],
    ended_worker_index_unchanged: true,
    ended_workers_total: 16,
    ended_workers_omitted: 1,
    pending: [], pinned: [], topics: [],
  });
  assert.equal(slimApplied.ended_worker_index.length, 1, label + ": slim frame preserves ended_worker_index");
  assert.equal(slimApplied.ended_worker_index[0].name, "wk-arch-1", label + ": slim frame preserves archived worker entry");
  assert.equal("ended_worker_index_unchanged" in slimApplied, false, label + ": transient unchanged flag deleted before cache persistence");
  assert.equal(T.allKnownWorkers().length, 2, label + ": allKnownWorkers includes both active and preserved archived worker");
  assert.equal(T.buildCollieSessionFilter().isCollieExternal({ id: "ext-1", session: "sess-arch-1", title: "ordinary" }), true, label + ": sidebar filter stays intact after slim frame");
  assert.equal(T.collectSearchableTasks().some((x) => x.matchSlug === "wk-arch-1"), true, label + ": task search stays intact after slim frame");
  assert.equal(T.resolveInlineWorker("wk-arch-1")?.label, "历史归档任务", label + ": inline worker chip stays intact after slim frame");
  assert.equal(T.getCrewIndex().wordMap.get("wk-arch-1")?.status, "failed", label + ": crew index stays intact after slim frame");

  // 3) Archive-changed full frame replaces ended_worker_index cleanly.
  const updatedApplied = T.normSup({
    router: { status: "idle", alive: true },
    entries: [],
    workers: topWorkers,
    ended_worker_index: [
      ...initialIndex,
      { name: "wk-arch-2", label: "新归档任务", kind: "codex", status: "done", ended: true, session: "sess-arch-2", created_by: "collie", created_at: nowIso, ended_at: nowIso },
    ],
    ended_workers_total: 17,
    ended_workers_omitted: 2,
    pending: [], pinned: [], topics: [],
  });
  assert.equal(updatedApplied.ended_worker_index.length, 2, label + ": full updated frame updates ended_worker_index to 2");

  // 4) Archive-cleared full frame (neither ended_worker_index nor unchanged flag) clears array to [].
  const clearedApplied = T.normSup({
    router: { status: "idle", alive: true },
    entries: [],
    workers: topWorkers,
    pending: [], pinned: [], topics: [],
  });
  assert.equal(clearedApplied.ended_worker_index.length, 0, label + ": full frame without unchanged flag clears stale archive index");
}

verifyBundle("web", bundle.readWebAppJS("."), bundle.readWebAppPanelsJS("."));
verifyBundle("docs/demo", fs.readFileSync("docs/demo/app.js", "utf8"), fs.readFileSync("docs/demo/app-panels.js", "utf8"));
console.log("OK: web + docs/demo SSE slim ended_worker_index compatibility verified");
`
	out, err := runNodeScript(t, "..", script)
	if err != nil {
		t.Fatalf("node verification failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "OK:") {
		t.Fatalf("unexpected node output: %s", string(out))
	}
}
