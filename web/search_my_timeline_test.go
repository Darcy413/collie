package web

import (
	"strings"
	"testing"
)

func TestSearchPersonalTimelineAndScopeToggle(t *testing.T) {
	t.Parallel()

	root := ".."
	script := `
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const assert = require("assert/strict");

const rootDir = process.argv[1];
const webBundle = require(path.resolve(rootDir, "scripts/web-bundle.cjs"));
const webHTML = fs.readFileSync(path.join(rootDir, "web", "index.html"), "utf8");
const demoHTML = fs.readFileSync(path.join(rootDir, "docs", "demo", "index.html"), "utf8");
const webCSS = webBundle.readWebAppCSS(rootDir);
const demoCSS = fs.readFileSync(path.join(rootDir, "docs", "demo", "app.css"), "utf8");
const webAppJS = webBundle.readWebAppJS(rootDir);
const demoAppJS = fs.readFileSync(path.join(rootDir, "docs", "demo", "app.js"), "utf8");
const demoMockJS = fs.readFileSync(path.join(rootDir, "docs", "demo", "demo.js"), "utf8");
const i18nSrc = fs.readFileSync(path.join(rootDir, "web", "i18n.js"), "utf8");

// ─── 1. Static HTML, CSS, i18n, Split-Budget, and Demo Mock Contracts ───
for (const [label, html] of [["web/index.html", webHTML], ["docs/demo/index.html", demoHTML]]) {
  assert.ok(html.includes('id="super-search-scopes"'), label + ": missing 3-state #super-search-scopes tablist");
  assert.ok(html.includes('data-ss-scope="all"') && html.includes('data-ss-scope="mine"') && html.includes('data-ss-scope="topic"'),
    label + ": #super-search-scopes must render all/mine/topic tabs");
  assert.ok(!html.includes('id="super-search-scope"') && !html.includes('ss-scope-chip'),
    label + ": redundant #super-search-scope / .ss-scope-chip must be removed");
}

for (const [label, css] of [["web/app.css", webCSS], ["docs/demo/app.css", demoCSS]]) {
  assert.ok(css.includes(".ss-scopes {"), label + ": missing .ss-scopes rule");
  assert.ok(!css.includes(".ss-scope-chip"), label + ": redundant .ss-scope-chip CSS must be removed");
  assert.ok(!css.includes(".ss-group-cnt"), label + ": engineering-style .ss-group-cnt counter CSS must be removed");
  assert.ok(css.includes('.ss-scope-tab[aria-selected="true"]::after'), label + ": active tab indicator uses border pseudo-element");
  assert.ok(css.includes("border-block-end: 1.5px solid var(--fg);"), label + ": active tab indicator uses 1.5px monochrome hairline");
  assert.ok(css.includes(".ss-item.is-timeline"), label + ": missing compact timeline item style");
  assert.ok(css.includes(".ss-tl-text") && css.includes("text-overflow: ellipsis; white-space: nowrap;"), label + ": timeline text must truncate cleanly on 1 line");
  assert.ok(css.includes(".ss-topic-tag"), label + ": missing quiet 1px topic badge");
  assert.ok(css.includes(".ss-load-more"), label + ": missing load-older button style");
  assert.ok(/@media\s*\(forced-colors:\s*active\)\s*\{[\s\S]*?\.ss-scope-tab\[aria-selected="true"\]::after[\s\S]*?border-block-end-color:\s*Highlight;[\s\S]*?\.ss-topic-tag/.test(css),
    label + ": forced-colors must cover active scope tab underline, active item, and topic tag");
}

for (const rel of ["web/js/05a-collie-search-timeline.js", "web/js/05a-collie-search.js"]) {
  const lines = fs.readFileSync(path.join(rootDir, rel), "utf8").trimEnd().split("\n").length;
  assert.ok(lines < 800, rel + " must stay under 800-line hotspot cap, got " + lines);
}

for (const key of [
  "search.scopesAria", "search.scopeAll", "search.scopeMine", "search.scopeTopic", "search.attachName",
  "search.placeholderMine", "search.groupMyRecent", "search.loadOlder", "search.loadingOlder",
  "search.emptyMine", "search.emptyMineTimeline", "search.hintMyRecent", "search.hintMineJump", "search.hintMineEmpty",
]) {
  const count = (i18nSrc.match(new RegExp('"' + key.replace(/\./g, "\\.") + '":', "g")) || []).length;
  assert.ok(count >= 2, "i18n key " + key + " must exist in both zh and en (found " + count + ")");
}

const searchHandlerIdx = demoMockJS.indexOf('if (p === "/api/super/search")');
assert.ok(searchHandlerIdx > 0, "docs/demo/demo.js must define /api/super/search handler");
const searchHandlerSlice = demoMockJS.slice(searchHandlerIdx, searchHandlerIdx + 4500);
assert.ok(searchHandlerSlice.includes('roleFilter === "user"') && searchHandlerSlice.includes("next_cursor") && !searchHandlerSlice.includes('q.get("offset")'),
  "docs/demo/demo.js /api/super/search must support cursor-only role=user pagination without legacy offset fallback");

// ─── 2. Runtime VM Suite (run on both web/app.js and docs/demo/app.js) ───
async function runSuite(label, appSrc) {
  let fakeNow = Date.parse("2026-12-16T02:00:00Z");
  const iso = (minAgo) => new Date(fakeNow - minAgo * 60000).toISOString();
  let timerSeq = 1;
  const timers = new Map();

  function makeClassList(el) {
    const set = new Set();
    return {
      _set: set,
      add: (...cs) => { cs.forEach((c) => c && set.add(c)); el._className = [...set].join(" "); },
      remove: (...cs) => { cs.forEach((c) => set.delete(c)); el._className = [...set].join(" "); },
      toggle: (c, f) => {
        const on = f === undefined ? !set.has(c) : !!f;
        if (on) set.add(c); else set.delete(c);
        el._className = [...set].join(" ");
        return on;
      },
      contains: (c) => set.has(c),
    };
  }

  let activeEl = null;
  function makeEl(id = "", tag = "DIV") {
    const attrs = new Map();
    const listeners = new Map();
    const el = {
      id, tagName: tag.toUpperCase(), nodeType: 1,
      hidden: false, inert: false, disabled: false, readOnly: false, open: false, tabIndex: 0,
      value: "", textContent: "", _innerHTML: "", _className: "", title: "", placeholder: "",
      dataset: {}, children: [], _qs: {}, _qsa: {},
      scrollTop: 0, scrollHeight: 1600, clientHeight: 400, scrollWidth: 500, clientWidth: 500,
      offsetHeight: 36, offsetWidth: 300, offsetParent: {}, isConnected: true,
      style: { setProperty() {}, removeProperty() {}, getPropertyValue() { return ""; } },
      get innerHTML() { return el._innerHTML; },
      set innerHTML(v) { el._innerHTML = String(v || ""); el.scrollTop = 0; },
      get className() { return el._className; },
      set className(v) {
        el._className = String(v || "");
        el.classList._set.clear();
        for (const c of el._className.split(/\s+/).filter(Boolean)) el.classList._set.add(c);
      },
      setAttribute(k, v) {
        attrs.set(k, String(v));
        if (k === "placeholder") el.placeholder = String(v);
        if (k === "title") el.title = String(v);
      },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      hasAttribute(k) { return attrs.has(k); },
      removeAttribute(k) { attrs.delete(k); },
      appendChild(c) { if (c) { c.parentElement = el; el.children.push(c); } return c; },
      append(...ns) { for (const n of ns) el.appendChild(n); },
      removeChild(c) { const i = el.children.indexOf(c); if (i >= 0) el.children.splice(i, 1); return c; },
      replaceChildren() { el.children = []; el._innerHTML = ""; el.scrollTop = 0; },
      remove() {}, after() {}, insertBefore() {},
      addEventListener(t, fn) { if (!listeners.has(t)) listeners.set(t, []); listeners.get(t).push(fn); },
      removeEventListener(t, fn) { const l = listeners.get(t); if (l) listeners.set(t, l.filter((x) => x !== fn)); },
      dispatch(t, ev = {}) {
        const e = {
          type: t, target: el, defaultPrevented: false, cancelable: true,
          preventDefault() { this.defaultPrevented = true; },
          stopPropagation() {},
          ...ev,
        };
        for (const fn of [...(listeners.get(t) || [])]) fn(e);
        return e;
      },
      focus() { activeEl = el; el._focused = true; },
      blur() { if (activeEl === el) activeEl = null; el._focused = false; },
      select() {},
      scrollIntoView() {},
      closest(sel) {
        if (sel === "#" + el.id) return el;
        if (sel === "[data-ss-scope]" && el.dataset.ssScope) return el;
        return null;
      },
      matches() { return false; },
      contains(x) { return x === el || el.children.includes(x); },
      querySelector(sel) {
        if (el._qs[sel]) return el._qs[sel];
        if (sel && sel.startsWith("#")) return getEl(sel);
        return null;
      },
      querySelectorAll(sel) { return el._qsa[sel] || []; },
      getBoundingClientRect: () => ({ top: 0, bottom: el.clientHeight, left: 0, right: el.clientWidth, width: el.clientWidth, height: el.clientHeight }),
      getAnimations: () => [],
      scrollTo(o) { if (o && typeof o.top === "number") el.scrollTop = o.top; },
    };
    el.classList = makeClassList(el);
    return el;
  }

  const els = new Map();
  const getEl = (sel) => {
    if (!els.has(sel)) {
      const tag = sel === "#super-search-input" ? "INPUT" : /input$/i.test(sel) ? "TEXTAREA" : "DIV";
      const el = makeEl(sel.replace(/^[#.]/, ""), tag);
      if (tag === "INPUT") el.type = "search";
      if (["#super-search", "#super-search-panel", "#super-search-clear", "#super-search-meta", "#super-search-head"].includes(sel)) {
        el.hidden = true;
      }
      els.set(sel, el);
    }
    return els.get(sel);
  };

  // Wire #super-search-scopes with 3 real tab elements
  const scopesWrap = getEl("#super-search-scopes");
  const tabAll = makeEl("ss-tab-all", "BUTTON"); tabAll.dataset.ssScope = "all"; tabAll.setAttribute("aria-selected", "true");
  const tabMine = makeEl("ss-tab-mine", "BUTTON"); tabMine.dataset.ssScope = "mine"; tabMine.setAttribute("aria-selected", "false");
  const tabTopic = makeEl("ss-tab-topic", "BUTTON"); tabTopic.dataset.ssScope = "topic"; tabTopic.setAttribute("aria-selected", "false");
  scopesWrap.append(tabAll, tabMine, tabTopic);
  scopesWrap._qsa["[data-ss-scope]"] = [tabAll, tabMine, tabTopic];

  const searchWrap = getEl("#super-search");
  const searchCard = getEl("#super-search-card");
  const searchPanel = getEl("#super-search-panel");
  const searchList = getEl("#super-search-list");
  const searchInput = getEl("#super-search-input");
  const searchBtn = getEl("#super-search-btn");
  const searchMeta = getEl("#super-search-meta");
  searchWrap.append(searchCard);
  searchCard.append(searchPanel);
  searchPanel.append(searchList);

  // Build 45 total historical user messages (e2..e90 even IDs) across 2 server pages;
  // only the newest 5 (e82..e90) plus an in-place reply (e89) live in initial sup.entries.
  const allServerMine = [];
  for (let i = 45; i >= 1; i--) {
    const id = "e" + (i * 2);
    allServerMine.push({
      id,
      role: "user",
      at: iso((46 - i) * 15),
      snippet: i === 45
        ? "架构评审：搜索空态直出个人时间线目录"
        : i === 10
          ? "很久以前的架构评审：确认跨历史跳楼能力"
          : "我发过的消息记录 #" + i,
      topic: i % 5 === 0 ? "专题-" + i : "",
    });
  }

  const fetchCalls = [];
  let page1Hold = null;
  let holdNextTimeline = true;
  const jumpCalls = [];

  const docListeners = new Map();
  const doc = {
    documentElement: makeEl("html", "HTML"),
    body: makeEl("body", "BODY"),
    head: makeEl("head", "HEAD"),
    hidden: false,
    title: "Collie",
    get activeElement() { return activeEl || doc.body; },
    set activeElement(v) { activeEl = v; },
    hasFocus: () => true,
    querySelector: (sel) => (sel === "dialog[open]" ? null : getEl(sel)),
    querySelectorAll: () => [],
    getElementById: (id) => getEl("#" + id),
    createElement: (tag) => makeEl("", tag),
    createDocumentFragment: () => makeEl("frag", "FRAGMENT"),
    addEventListener(t, fn) { if (!docListeners.has(t)) docListeners.set(t, []); docListeners.get(t).push(fn); },
    removeEventListener() {},
    dispatch(t, ev = {}) {
      const e = { type: t, target: doc.body, defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, ...ev };
      for (const fn of [...(docListeners.get(t) || [])]) fn(e);
      return e;
    },
  };

  const storage = new Map();
  const sandbox = {
    console,
    setTimeout(fn, ms) { const id = timerSeq++; timers.set(id, { fn, ms: Number(ms) || 0 }); return id; },
    clearTimeout(id) { timers.delete(id); },
    setInterval: () => 0, clearInterval() {},
    requestAnimationFrame: (fn) => { fn(fakeNow); return 0; },
    cancelAnimationFrame() {},
    Promise, Map, Set, WeakMap, Array, Object, Number, String, Boolean, JSON, Math, RegExp, Error, TypeError, Uint8Array, Intl,
    Date: Object.assign(function (...a) { return a.length ? new Date(...a) : new Date(fakeNow); }, { now: () => fakeNow, parse: Date.parse, UTC: Date.UTC }),
    URL, URLSearchParams, TextEncoder, TextDecoder, AbortController, encodeURIComponent, decodeURIComponent, atob, btoa,
    Event, CustomEvent,
    HTMLDialogElement: { prototype: {} },
    ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    EventSource: class { addEventListener() {} close() {} },
    Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
    CSS: { escape: (s) => String(s || ""), supports: () => true },
    performance: { now: () => fakeNow },
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    getSelection: () => ({ isCollapsed: true, toString: () => "" }),
    location: { hash: "#/collie", origin: "http://127.0.0.1:7788", href: "http://127.0.0.1:7788/#/collie", pathname: "/", search: "" },
    history: { state: {}, replaceState() {}, pushState() {}, back() {} },
    navigator: { userAgent: "NodeTest", platform: "MacIntel", language: "zh-CN", languages: ["zh-CN", "zh"] },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    matchMedia: (q) => ({ matches: q.includes("pointer: fine") || q.includes("reduced-motion"), addEventListener() {}, removeEventListener() {} }),
    innerWidth: 1440, innerHeight: 900, scrollY: 0, scrollX: 0,
    scrollTo() {},
    document: doc,
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    fetch: (url) => {
      const u = String(url);
      if (u.startsWith("/api/super/search")) {
        const params = new URL(u, "https://example.test").searchParams;
        const q = params.get("q") || "";
        const scope = params.get("scope") || "";
        const role = params.get("role") || "";
        const cursor = params.get("cursor") || "";
        const limit = Number(params.get("limit") || 30);
        fetchCalls.push({ q, scope, role, cursor, limit, url: u });

        if (!q && role === "user") {
          const offset = cursor === "p2" ? 30 : 0;
          const slice = allServerMine.slice(offset, offset + limit);
          const hasMore = offset + slice.length < allServerMine.length;
          const payload = {
            query: "",
            scope: "chat",
            results: slice,
            total: allServerMine.length,
            has_more: hasMore,
            next_cursor: hasMore ? "p2" : "",
          };
          const respond = () => ({ ok: true, status: 200, headers: { get: () => "" }, json: async () => payload });
          if (holdNextTimeline && offset === 0) {
            holdNextTimeline = false;
            return new Promise((resolve) => { page1Hold = () => resolve(respond()); });
          }
          return Promise.resolve(respond());
        }
        if (q && role === "user") {
          const low = q.toLowerCase();
          const matched = allServerMine.filter((h) => h.snippet.toLowerCase().includes(low));
          const offset = cursor === "mq2" ? 1 : 0;
          const pageLim = q === "我发过的消息记录" ? 1 : limit;
          const slice = matched.slice(offset, offset + pageLim);
          const hasMore = offset + slice.length < matched.length;
          return Promise.resolve({
            ok: true, status: 200, headers: { get: () => "" },
            json: async () => ({
              query: q, scope: "chat", results: slice, total: matched.length, has_more: hasMore,
              next_cursor: hasMore ? "mq2" : "",
            }),
          });
        }
        if (scope === "topic") {
          return Promise.resolve({ ok: true, status: 200, headers: { get: () => "" }, json: async () => ({ results: [], total: 0, has_more: false }) });
        }
        return Promise.resolve({
          ok: true, status: 200, headers: { get: () => "" },
          json: async () => ({
            query: q,
            results: [{ id: "e87", role: "collie", at: iso(2), snippet: "Collie 回复里才有 " + q }],
            total: 1,
            has_more: false,
          }),
        });
      }
      return Promise.resolve({ ok: true, status: 200, headers: { get: () => "" }, json: async () => ({ ok: true }) });
    },
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  sandbox.globalThis = sandbox;

  const ctx = vm.createContext(sandbox);
  vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });
  const marker = "  boot();\n})();";
  const idx = appSrc.lastIndexOf(marker);
  assert.ok(idx > 0, label + ": boot marker present");
  const patched = appSrc.slice(0, idx) +
    "  jumpToEntry = async (id, opts) => { globalThis.__jumps.push({ id, opts }); };\n" +
    "  globalThis.__MT = {\n" +
    "    setView: (v) => { view = v; },\n" +
    "    setSup: (s) => { sup = normSup(s); },\n" +
    "    setHist: (h) => { hist = h || []; },\n" +
    "    setPendingDelete: (ids) => { pendingChatDelete = ids ? { ids, idSet: new Set(ids) } : null; },\n" +
    "    getScope: () => searchScopeMode,\n" +
    "    getFlat: () => searchFlat,\n" +
    "    getIdx: () => searchIdx,\n" +
    "    closeSearch: () => closeSuperSearchFn(false),\n" +
    "  };\n})();";
  sandbox.__jumps = jumpCalls;
  vm.runInContext(patched, ctx, { filename: label });
  const MT = sandbox.__MT;

  const flush180 = async () => {
    for (const [id, t] of Array.from(timers.entries())) {
      if (t.ms === 180) { timers.delete(id); t.fn(); }
    }
    await new Promise((r) => setImmediate(r));
    await new Promise((r) => setImmediate(r));
  };

  MT.setView("collie");
  MT.setSup({
    entries: [
      { id: "e85", role: "collie", at: iso(14), topic: "前端体验", text: "Collie 的长回复不应出现在我最近发过的列表里" },
      { id: "e84", role: "user", at: iso(13), text: "附件：\n/home/alex/.collie/uploads/20261207/ec2cd5-demo_clip.mp4" },
      { id: "e86", role: "user", at: iso(12), topic: "专题-43", text: "【经飞书 Flag 静默标记触发（研发群 · 小明）】我发过的消息记录 #43" },
      { id: "e88", role: "user", at: iso(10), topic: "待删消息", text: "这条正在撤回删除" },
      { id: "e89", role: "user", at: iso(8), in_place: true, re: { entry: "e85", who: "Collie" }, text: "就地回复：同意前端方案" },
      { id: "e90", role: "user", at: iso(5), topic: "专题-45", text: "【调研】架构评审：搜索空态直出个人时间线目录" },
    ],
    topics: [
      { root_id: "e85", latest_id: "e90", topic: "专题-45", title: "专题-45", latest_at: iso(5), total_count: 2 },
    ],
    workers: [],
    pending: [],
    pinned: [],
    earlier: true,
    router: { status: "idle", alive: true },
  });
  MT.setPendingDelete(["e88"]);
  MT.setHist([
    { id: "h-arch-1", name: "old-worker", label: "归档任务甲", created_by: "collie", kind: "codex", session: "s1", ended: iso(120) },
  ]);

  // ── 2a. Open empty search in "all" mode: 0ms local render (no Collie, no pending-delete, includes in-place + topic) ──
  searchBtn.dispatch("click");
  assert.equal(searchWrap.hidden, false, label + ": search opens");
  assert.equal(searchPanel.hidden, false, label + ": empty search opens panel immediately at 0ms");
  assert.equal(MT.getScope(), "all");
  const zeroMsHtml = searchList.innerHTML;
  assert.ok(zeroMsHtml.includes("我最近发过的"), label + ": 0ms renders My recent messages group heading");
  assert.ok(zeroMsHtml.includes("【调研】架构评审：搜索空态直出个人时间线目录"), label + ": 0ms preserves legitimate human bracket tag");
  assert.ok(zeroMsHtml.includes("附件：demo_clip.mp4") && !zeroMsHtml.includes("📎") && !zeroMsHtml.includes("/home/alex/.collie/uploads"),
    label + ": 0ms strips paperclip emoji and local upload path cleanly");
  assert.ok(zeroMsHtml.includes("我发过的消息记录 #43") && !zeroMsHtml.includes("经飞书 Flag 静默标记触发"),
    label + ": 0ms strips verbose machine trigger prefix");
  assert.ok(zeroMsHtml.includes('data-hit-id="e89"') && zeroMsHtml.includes('data-target-id="e85"') && zeroMsHtml.includes("前端体验"),
    label + ": 0ms includes in-place user reply with resolved target-id and inherited topic tag");
  assert.ok(!zeroMsHtml.includes("Collie 的长回复"), label + ": 0ms excludes Collie messages");
  assert.ok(!zeroMsHtml.includes("这条正在撤回删除"), label + ": 0ms excludes pending-delete user messages");
  assert.ok(zeroMsHtml.includes("已归档任务"), label + ": all-mode empty search keeps archived tasks separated below timeline");
  assert.equal(fetchCalls.length, 1, label + ": kicks off single role=user timeline fetch");
  assert.equal(fetchCalls[0].role, "user");
  assert.equal(fetchCalls[0].q, "");
  assert.ok(!fetchCalls[0].url.includes("offset="), label + ": must never send legacy offset= param");

  // ── 2b. Resolve page 1 while user scrolled -> preserves scrollTop, renders load-older, ZERO 30/45 counter ──
  searchList.scrollTop = 180;
  page1Hold();
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.equal(searchList.scrollTop, 180, label + ": page 1 sync must preserve scrollTop");
  assert.ok(searchList.innerHTML.includes('data-act="ss-load-more"'), label + ": renders unified load-older button when has_more=true");
  assert.ok(!searchList.innerHTML.includes("30/45") && !searchList.innerHTML.includes("ss-group-cnt"),
    label + ": personal timeline header must omit engineering loaded/total counter");

  // ── 2c. Click Load older -> fetches cursor=p2 (no offset=), appends older SQLite history beyond initial sup.entries ──
  const loadMoreTarget = { closest: (sel) => (sel === "[data-act=ss-load-more]" ? loadMoreTarget : null) };
  searchList.dispatch("click", { target: loadMoreTarget });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.equal(fetchCalls.length, 2, label + ": clicking load-more triggers page 2 fetch");
  assert.equal(fetchCalls[1].cursor, "p2");
  assert.ok(!fetchCalls[1].url.includes("offset="), label + ": page 2 uses cursor only");
  assert.ok(searchList.innerHTML.includes('data-hit-id="e20"'), label + ": older historical user entry e20 appears after pagination");
  assert.ok(!searchList.innerHTML.includes('data-act="ss-load-more"'), label + ": load-older button hides once all pages loaded");
  assert.equal(searchList.scrollTop, 180, label + ": loading page 2 preserves scrollTop");

  // ── 2d. Switch to "我发的" tab -> pure personal timeline (no archived tasks), aria-selected synced ──
  scopesWrap.dispatch("click", { target: tabMine });
  assert.equal(MT.getScope(), "mine");
  assert.equal(tabMine.getAttribute("aria-selected"), "true");
  assert.equal(tabAll.getAttribute("aria-selected"), "false");
  assert.ok(searchList.innerHTML.includes("我最近发过的") && !searchList.innerHTML.includes("已归档任务"),
    label + ": mine empty state shows pure personal timeline without archived tasks");

  // ── 2e. Keyword search in "我发的" -> ONLY role=user request, zero topic/worker/memory noise, supports unified cursor pagination ──
  fetchCalls.length = 0;
  searchInput.value = "架构评审";
  searchInput.dispatch("input");
  await flush180();
  assert.equal(fetchCalls.length, 1, label + ": mine keyword search issues single role=user request only");
  assert.equal(fetchCalls[0].role, "user");
  assert.equal(fetchCalls[0].scope, "");
  assert.equal(MT.getFlat().length, 2, label + ": mine keyword search returns both recent e90 and historical e20 user hits");
  assert.ok(searchList.innerHTML.includes("<mark>架构评审</mark>"), label + ": highlights matched terms in mine search");

  // Keyword pagination in mine mode (unified ss-load-more)
  searchInput.value = "我发过的消息记录";
  searchInput.dispatch("input");
  await flush180();
  assert.ok(searchList.innerHTML.includes('data-act="ss-load-more"'), label + ": renders unified load-more in mine keyword search");
  const hitsMoreTarget = { closest: (sel) => (sel === "[data-act=ss-load-more]" ? hitsMoreTarget : null) };
  searchList.dispatch("click", { target: hitsMoreTarget });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.ok(MT.getFlat().length > 1, label + ": mine keyword load-more appends next page of user hits");

  // 0-hit in mine mode renders widen-to-all button -> clicking widens back to "all" with Collie hit
  searchInput.value = "仅Collie提过的词";
  searchInput.dispatch("input");
  await flush180();
  assert.ok(searchList.innerHTML.includes('data-act="ss-widen-all"'), label + ": 0-hit mine search offers widen-to-all button");
  const widenTarget = { closest: (sel) => (sel === "[data-act=ss-widen-all]" ? widenTarget : null) };
  searchList.dispatch("click", { target: widenTarget });
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.equal(MT.getScope(), "all", label + ": widen switches scope back to all");
  assert.ok(searchList.innerHTML.includes("Collie 回复里才有"), label + ": widened search surfaces Collie reply");

  // ── 2f. Keyboard navigation on #super-search-scopes (ArrowRight -> mine -> topic) ──
  searchInput.value = "";
  searchInput.dispatch("input");
  scopesWrap.dispatch("keydown", { key: "ArrowRight" });
  assert.equal(MT.getScope(), "mine", label + ": ArrowRight from all selects mine");
  scopesWrap.dispatch("keydown", { key: "ArrowRight" });
  assert.equal(MT.getScope(), "topic", label + ": ArrowRight from mine selects topic");
  assert.equal(tabTopic.getAttribute("aria-selected"), "true", label + ": topic tab is active without redundant chip");
  assert.ok(searchList.innerHTML.includes("专题-45"), label + ": topic scope preserves empty-input topic browse");

  // ── 2g. Live EN switch updates scope tabs & timeline labels ──
  scopesWrap.dispatch("click", { target: tabMine });
  sandbox.CollieI18n.setLang("en", { notify: false, persist: false });
  sandbox.window.__collieRefreshSearchLang();
  assert.equal(tabAll.textContent, "All");
  assert.equal(tabMine.textContent, "Mine");
  assert.equal(tabTopic.textContent, "Topics");
  assert.ok(searchList.innerHTML.includes("My recent messages"), label + ": EN locale renders My recent messages");

  // ── 2h. Clicking older timeline item jumps with recordReturn: true (arming .super-jump.stage-return) ──
  const oldHitEl = {
    dataset: { hitId: "e20", targetId: "" },
    closest: (sel) => (sel === ".ss-item[data-hit-id]" ? oldHitEl : null),
  };
  searchList.dispatch("click", { target: oldHitEl });
  assert.equal(searchWrap.hidden, true, label + ": clicking timeline item closes search");
  assert.equal(MT.getScope(), "all", label + ": closing search resets scope to all");
  assert.equal(jumpCalls.length, 1);
  assert.equal(jumpCalls[0].id, "e20");
  assert.equal(jumpCalls[0].opts.recordReturn, true, label + ": search/timeline jump records origin for .super-jump.stage-return");

  // ── 2i. Reopening search after closing from mine keyword query must re-query in "all" scope (never reuse stale mine results) ──
  searchBtn.dispatch("click");
  scopesWrap.dispatch("click", { target: tabMine });
  searchInput.value = "架构评审";
  searchInput.dispatch("input");
  await flush180();
  assert.equal(MT.getScope(), "mine");
  MT.closeSearch();
  assert.equal(MT.getScope(), "all");
  fetchCalls.length = 0;
  searchBtn.dispatch("click");
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.ok(fetchCalls.some((c) => c.q === "架构评审" && c.role === ""),
    label + ": reopening search with residual query after closing from mine scope must re-fetch in all scope");
  assert.ok(searchList.innerHTML.includes("Collie 回复里才有"),
    label + ": reopened all-scope search replaces stale mine-only hits");
}

(async () => {
  await runSuite("web/app.js", webAppJS);
  await runSuite("docs/demo/app.js", demoAppJS);
  console.log("SEARCH_MY_TIMELINE_ALL_OK");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`

	out, err := runNodeScript(t, root, script, ".")
	if err != nil {
		t.Fatalf("search personal timeline test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "SEARCH_MY_TIMELINE_ALL_OK") {
		t.Fatalf("missing completion marker:\n%s", string(out))
	}
}
