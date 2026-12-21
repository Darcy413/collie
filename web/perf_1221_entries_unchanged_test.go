package web

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"strings"
	"testing"
)

// TestSSESlimEntriesUnchangedFrontendAndBudget verifies P2 on the frontend across
// both modular web/app.js and built docs/demo/app.js:
//  1. normSup() preserves sup.entries reference identity and strips the transient
//     entries_unchanged flag on slim SSE frames;
//  2. First-frame / missing-baseline safety: entries_unchanged:true without prior
//     entries safely resolves to [] without throwing or leaking the flag;
//  3. Full frames with updated or empty entries replace/clear sup.entries cleanly;
//  4. receiveSuperSnapshot() does not falsely trip scroll-spill handling on
//     entries_unchanged:true frames and preserves deferred cache tail state;
//  5. Multi-tab shared SSE (00b-shared-sse.js + expandMainSSESnapshot) recognizes
//     entries_unchanged:true as a slim delta and expands it to full entries for
//     late/out-of-sync Follower tabs;
//  6. First-screen 5-file gzip budget remains <= 885.00 KiB for both gz9 and wire.
func TestSSESlimEntriesUnchangedFrontendAndBudget(t *testing.T) {
	t.Parallel()

	// 1) Guard first-screen 5-file gzip budget (<= 885.00 KiB in both gz9 & wire).
	gzLen := func(b []byte, level int) int {
		var buf bytes.Buffer
		zw, err := gzip.NewWriterLevel(&buf, level)
		if err != nil {
			t.Fatalf("gzip.NewWriterLevel: %v", err)
		}
		if _, err := zw.Write(b); err != nil {
			t.Fatalf("gzip write: %v", err)
		}
		if err := zw.Close(); err != nil {
			t.Fatalf("gzip close: %v", err)
		}
		return buf.Len()
	}
	first5 := []string{"index.html", "app.css", "app.js", "icon.svg", "manifest.webmanifest"}
	totalBest, totalDef := 0, 0
	for _, f := range first5 {
		b, err := fs.ReadFile(FS, f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		totalBest += gzLen(b, gzip.BestCompression)
		totalDef += gzLen(b, gzip.DefaultCompression)
	}
	t.Logf("P2 first-5 gzip: gz9=%.2f KiB (headroom +%.2f KiB) | wire=%.2f KiB (headroom +%.2f KiB)",
		float64(totalBest)/1024, 885.0-float64(totalBest)/1024,
		float64(totalDef)/1024, 885.0-float64(totalDef)/1024)
	if totalBest > 885*1024 {
		t.Fatalf("first-5 gz9 = %.2f KiB, exceeds 885.00 KiB", float64(totalBest)/1024)
	}
	if totalDef > 885*1024 {
		t.Fatalf("first-5 wire = %.2f KiB, exceeds 885.00 KiB", float64(totalDef)/1024)
	}

	// 2) Frontend VM tests for normSup(), receiveSuperSnapshot(), and expandMainSSESnapshot()
	//    across both modular web/ and docs/demo/.
	script := `
const fs = require("node:fs");
const vm = require("node:vm");
const assert = require("node:assert/strict");
const bundle = require("./scripts/web-bundle.cjs");

const i18nSrc = fs.readFileSync("web/i18n.js", "utf8");
const cacheSrc = fs.readFileSync("web/cache.js", "utf8");

function bootHarness(label, appSrc) {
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
    "    setCacheDeferred: (floorId, olderArr, hasMore) => {",
    "      cacheTailFloorId = floorId; cacheDeferredOlder = olderArr; cacheDeferredHasMore = !!hasMore;",
    "    },",
    "    getCacheDeferred: () => ({ floorId: cacheTailFloorId, len: cacheDeferredOlder.length, hasMore: cacheDeferredHasMore }),",
    "    createSharedEventSource,",
    "  };",
  ].join("\n");
  const injectedApp = appSrc.slice(0, bootPos) + expose + "\n" + appSrc.slice(idxEnd);

  let rectReads = 0;
  const makeEl = () => {
    const sub = new Map();
    return {
      hidden: false, textContent: "", innerHTML: "", value: "", children: [],
      clientHeight: 600, scrollHeight: 1200, scrollTop: 600,
      style: { setProperty() {}, removeProperty() {}, getPropertyValue: () => "" },
      dataset: {},
      classList: { add() {}, remove() {}, toggle() {}, contains: () => false },
      setAttribute() {}, getAttribute: () => "", removeAttribute() {},
      addEventListener() {}, removeEventListener() {},
      querySelector(s) { if (!sub.has(s)) sub.set(s, makeEl()); return sub.get(s); },
      querySelectorAll: () => [],
      closest: () => null, contains: () => false,
      appendChild: (c) => c, insertBefore: (c) => c, replaceChildren() {}, append() {},
      focus() {}, blur() {}, click() {}, remove() {},
      getBoundingClientRect() { rectReads++; return { top: 0, left: 0, width: 300, height: 40, right: 300, bottom: 40 }; },
    };
  };

  const ctx = {
    console,
    Math, Date, JSON, RegExp, Array, Object, String, Number, Boolean, Set, Map, WeakMap, Promise, Error,
    URL, URLSearchParams, encodeURIComponent, decodeURIComponent, parseInt, parseFloat, isNaN, isFinite,
    setTimeout: () => 1, clearTimeout() {}, setInterval: () => 1, clearInterval() {},
    requestAnimationFrame: (fn) => { fn(0); return 1; }, cancelAnimationFrame() {},
    queueMicrotask: (fn) => Promise.resolve().then(fn),
    performance: { now: () => 0 },
    innerWidth: 1440, innerHeight: 900, devicePixelRatio: 2,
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
    ResizeObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    document: {
      hidden: false, visibilityState: "visible", activeElement: null, hasFocus: () => true,
      head: makeEl(), body: makeEl(), documentElement: makeEl(), title: "Collie",
      addEventListener() {}, removeEventListener() {},
      querySelector: () => makeEl(), querySelectorAll: () => [],
      getElementById: () => makeEl(), createElement: () => makeEl(),
      createTextNode: (s) => ({ textContent: s }), createDocumentFragment: () => makeEl(),
    },
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  ctx.self = ctx;

  vm.createContext(ctx);
  vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });
  vm.runInContext(cacheSrc, ctx, { filename: "web/cache.js" });
  vm.runInContext(injectedApp, ctx, { filename: label + "/app.js" });
  return { T: ctx.__T, getRectReads: () => rectReads, resetRectReads: () => { rectReads = 0; } };
}

function verifyBundle(label, appSrc) {
  // Confirm 00b-shared-sse.js SLIM_SUPER_RE includes entries_unchanged.
  assert.match(appSrc, /entries\|topics\|threads\|ended_worker_index/, label + ": SLIM_SUPER_RE must detect entries_unchanged");

  const { T, getRectReads, resetRectReads } = bootHarness(label, appSrc);

  // Case A: First-frame safety when no prior entries baseline exists (entries_unchanged: true).
  T.setSupRaw({ router: { status: "idle" } });
  const safeInit = T.normSup({
    router: { status: "idle", alive: true },
    entries_unchanged: true,
    workers: [], pending: [], pinned: [],
  });
  assert.equal(Array.isArray(safeInit.entries) && safeInit.entries.length === 0, true, label + ": missing baseline safely defaults entries to []");
  assert.equal("entries_unchanged" in safeInit, false, label + ": transient entries_unchanged stripped on missing baseline");

  // Case B: Full frame establishes entries baseline.
  const e1 = { id: "e101", role: "user", text: "first message", at: "2026-12-21T10:00:00Z", topic: "t1" };
  const e2 = { id: "e102", role: "collie", text: "second message", at: "2026-12-21T10:00:05Z", topic: "t1" };
  const full1 = T.normSup({
    chat_revision: 5,
    router: { status: "idle", alive: true },
    entries: [e1, e2],
    workers: [{ name: "wk-1", status: "working" }],
    topics: [{ root_id: "e101", latest_id: "e102", topic: "t1", title: "T1", total_count: 2 }],
    threads: [{ root_id: "e50", latest_id: "e51", topic: "cold", title: "Cold", total_count: 2 }],
    ended_worker_index: [{ name: "wk-old", status: "done", ended: true }],
    pending: [], pinned: [],
  });
  assert.equal(full1.entries.length, 2, label + ": full frame populates 2 entries");
  const prevEntriesRef = full1.entries;

  // Case C: Slim SSE frame with entries_unchanged: true preserves exact entries array ref
  //         and strips transient flag.
  const slim1 = T.normSup({
    chat_revision: 5,
    router: { status: "idle", alive: true },
    entries_unchanged: true,
    workers: [{ name: "wk-1", status: "idle" }],
    topics_unchanged: true,
    threads_unchanged: true,
    ended_worker_index_unchanged: true,
    pending: [], pinned: [],
  });
  assert.equal(slim1.entries, prevEntriesRef, label + ": slim frame preserves exact entries array reference");
  assert.equal(slim1.entries.length, 2, label + ": slim frame keeps all 2 entries");
  assert.equal("entries_unchanged" in slim1, false, label + ": transient entries_unchanged deleted");

  // Case D: receiveSuperSnapshot() with entries_unchanged: true does NOT falsely trip
  //         maybeSpilled scroll probing and preserves cacheDeferredOlder.
  T.setView("collie");
  T.setCacheDeferred("e101", [{ id: "e100", role: "user", text: "deferred older", at: "2026-12-21T09:59:00Z" }], true);
  resetRectReads();
  const applied = T.receiveSuperSnapshot({
    chat_revision: 5,
    router: { status: "idle", alive: true },
    earlier: false,
    entries_unchanged: true,
    workers: [{ name: "wk-1", status: "working" }],
    topics_unchanged: true,
    threads_unchanged: true,
    ended_worker_index_unchanged: true,
    pending: [], pinned: [],
  }, { source: "sse", etag: '"etag-slim-1"', skipRender: true });
  assert.equal(applied, true, label + ": receiveSuperSnapshot applied slim entries_unchanged frame");
  assert.equal(T.getSup().entries, prevEntriesRef, label + ": receiveSuperSnapshot preserved entries ref");
  assert.equal(T.getSup().earlier, true, label + ": receiveSuperSnapshot kept earlier=true while cacheDeferredOlder present");
  assert.equal(getRectReads(), 0, label + ": entries_unchanged frame must not trigger bogus maybeSpilled scroll probe");

  // Case E: expandMainSSESnapshot() expands entries_unchanged: true (including cacheDeferredOlder)
  //         into a full snapshot for late/out-of-sync Follower tabs.
  T.setApiEtag("super", '"etag-slim-1"');
  const expandedRaw = T.expandMainSSESnapshot("super", JSON.stringify({
    chat_revision: 5,
    router: { status: "idle", alive: true },
    entries_unchanged: true,
    topics_unchanged: true,
    threads_unchanged: true,
    ended_worker_index_unchanged: true,
    workers: [{ name: "wk-1", status: "working" }],
  }), '"etag-slim-1"');
  assert.ok(expandedRaw, label + ": expandMainSSESnapshot returned expanded JSON");
  const expandedObj = JSON.parse(expandedRaw);
  assert.equal("entries_unchanged" in expandedObj, false, label + ": expanded snapshot stripped entries_unchanged");
  assert.equal(expandedObj.entries.map((x) => x.id).join(","), "e100,e101,e102", label + ": expanded snapshot prepended cacheDeferredOlder + sup.entries");
  assert.equal(expandedObj.earlier, true, label + ": expanded snapshot restored cacheDeferredHasMore");

  // Also verify entries_unchanged-only slim frame (without topics/threads/ended flags) expands cleanly.
  const entriesOnlyExpanded = T.expandMainSSESnapshot("super", JSON.stringify({
    chat_revision: 5,
    router: { status: "idle", alive: true },
    entries_unchanged: true,
    topics: [{ root_id: "e101", latest_id: "e102", topic: "t1", title: "T1", total_count: 2 }],
    workers: [],
  }), '"etag-slim-1"');
  assert.ok(entriesOnlyExpanded, label + ": entries_unchanged-only frame expands");
  const entriesOnlyObj = JSON.parse(entriesOnlyExpanded);
  assert.equal("entries_unchanged" in entriesOnlyObj, false, label + ": entries_unchanged-only frame strips flag");
  assert.equal(entriesOnlyObj.entries.map((x) => x.id).join(","), "e100,e101,e102", label + ": entries_unchanged-only frame restores entries");

  // Case F: Full frame with new entry replaces entries; empty entries [] clears entries cleanly.
  T.setCacheDeferred("", [], false);
  const e3 = { id: "e103", role: "collie", text: "new msg", at: "2026-12-21T10:01:00Z", topic: "t1" };
  const updated = T.normSup({
    chat_revision: 5,
    router: { status: "idle", alive: true },
    entries: [e1, e2, e3],
    workers: [], pending: [], pinned: [],
  });
  assert.equal(updated.entries.length, 3, label + ": updated full frame replaces entries");

  const cleared = T.normSup({
    chat_revision: 6,
    router: { status: "idle", alive: true },
    entries: [],
    workers: [], pending: [], pinned: [],
  });
  assert.equal(cleared.entries.length, 0, label + ": full frame with entries=[] clears sup.entries");
}

verifyBundle("web", bundle.readWebAppJS("."));
verifyBundle("docs/demo", fs.readFileSync("docs/demo/app.js", "utf8"));
console.log("OK: web + docs/demo entries_unchanged compatibility verified");
`
	out, err := runNodeScript(t, "..", script)
	if err != nil {
		t.Fatalf("node verification failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "OK:") {
		t.Fatalf("unexpected node output: %s", string(out))
	}
}
