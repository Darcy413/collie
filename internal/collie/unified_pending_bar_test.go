package collie

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestUnifiedPendingBarA1A2A3ContractsAndBehaviorJS verifies Batch 1 A1–A3:
//  1. Extracted high-cohesion module web/js/06a-pending-queue.js (<800 lines,
//     hoisted functions / var state, zero TDZ, cache.js reversible preservation).
//  2. A1 Unified single number: blocked terminal approvals join #pending-bar
//     at rank 0 (ahead of irreversible opt > reversible opt > check > later),
//     stream-tail .needs cards are gone, sidebar #live-count drops "N 等你",
//     and document.title / PWA badge / #nav-pending / #pending-bar / Notebook
//     all reflect the exact same count.
//  3. A2 In-place decisions: clicking --opt, terminal approval choices, or
//     inline "补一句" (sync focus in click gesture + IME-safe Enter with
//     isComposing/keyCode=229) resolves inside the queue WITHOUT jumping
//     #super-thread or closing open worker/thread drawers.
//  4. A3 Apply recommended + overflow popover menu: "按推荐处理 N 项" appears
//     only when >=1 reversible opt exists and submits ONLY reversible IDs;
//     "全部不处理 / Dismiss all" lives inside #pending-more-menu[popover="auto"].
func TestUnifiedPendingBarA1A2A3ContractsAndBehaviorJS(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	script := `
const fs = require("fs");
const vm = require("vm");
const assert = require("assert");

const i18nSrc = fs.readFileSync("web/i18n.js", "utf8");
const cacheSrc = fs.readFileSync("web/cache.js", "utf8");
const pqModSrc = fs.readFileSync("web/js/06a-pending-queue.js", "utf8");
const webAppSrc = require("./scripts/web-bundle.cjs").readWebAppJS();
const demoAppSrc = fs.readFileSync("docs/demo/app.js", "utf8");
const webCssSrc = require("./scripts/web-bundle.cjs").readWebAppCSS();
const demoCssSrc = fs.readFileSync("docs/demo/app.css", "utf8");

// 1) Module extraction & cache.js contracts
const pqLines = pqModSrc.split("\n").length;
assert.ok(pqLines <= 800, "06a-pending-queue.js must stay <= 800 lines, got " + pqLines);
assert.ok(!/^  (?:const|let)\s+/m.test(pqModSrc), "06a-pending-queue.js must avoid top-level const/let to prevent TDZ");
assert.ok(cacheSrc.includes("if (e.reversible) out.reversible = true;"), "cache.js must preserve entry.reversible");
assert.ok(cacheSrc.includes("if (p.reversible) item.reversible = true;"), "cache.js must preserve pending.reversible");
assert.ok(webCssSrc.includes("@supports (position-area: block-end)") && demoCssSrc.includes("@supports (position-area: block-end)"), "popover anchor positioning gated behind @supports in web & demo CSS");
assert.ok(webCssSrc.includes(".pq-note-input { font-size: 16px;"), "mobile coarse/narrow inline note uses 16px to prevent Safari auto-zoom");

async function runSuite(label, appSrc) {
  function makeClassList() {
    const set = new Set();
    return {
      add: (...cs) => cs.forEach((c) => c && set.add(c)),
      remove: (...cs) => cs.forEach((c) => set.delete(c)),
      toggle: (c, f) => { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); return on; },
      contains: (c) => set.has(c),
      toString: () => [...set].join(" "),
    };
  }
  function makeEl(id = "") {
    const attrs = new Map();
    const listeners = new Map();
    const el = {
      id, tagName: "DIV", hidden: false, disabled: false, open: false,
      value: "", textContent: "", _innerHTML: "", className: "", title: "",
      style: { setProperty() {}, removeProperty() {}, getPropertyValue: () => "" }, dataset: {},
      classList: makeClassList(), children: [], selectedOptions: [], options: [],
      parentElement: null, parentNode: null,
      scrollTop: 180, scrollLeft: 0, scrollHeight: 1600, clientHeight: 500,
      offsetWidth: 400, offsetHeight: 40, offsetParent: {}, isConnected: true,
      get firstElementChild() { return el.children[0] || null; },
      get lastElementChild() { return el.children[el.children.length - 1] || null; },
      focused: false, selectionStart: 0, selectionEnd: 0,
      get innerHTML() { return el._innerHTML; },
      set innerHTML(v) { el._innerHTML = String(v ?? ""); },
      setAttribute(k, v) { attrs.set(k, String(v)); if (k === "title") el.title = String(v); },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      removeAttribute(k) { attrs.delete(k); },
      hasAttribute(k) { return attrs.has(k); },
      addEventListener(t, fn) { if (!listeners.has(t)) listeners.set(t, []); listeners.get(t).push(fn); },
      removeEventListener() {},
      append(...ns) { for (const n of ns) if (n && typeof n === "object") { n.parentNode = n.parentElement = el; el.children.push(n); } },
      appendChild(n) { el.append(n); return n; },
      prepend(...ns) { for (const n of ns) if (n && typeof n === "object") { n.parentNode = n.parentElement = el; el.children.unshift(n); } },
      insertBefore(n) { el.append(n); return n; },
      removeChild(n) { const i = el.children.indexOf(n); if (i >= 0) el.children.splice(i, 1); return n; },
      remove() {},
      replaceChildren(...ns) { el.children = []; el.append(...ns); },
      dispatch(t, ev = {}) {
        let def = false, stop = false;
        const e = Object.assign({
          type: t, target: el,
          preventDefault() { def = true; },
          stopPropagation() { stop = true; },
          composedPath: () => [el],
          get defaultPrevented() { return def; },
          get stopped() { return stop; },
        }, ev);
        for (const fn of listeners.get(t) || []) fn(e);
        return e;
      },
      focus() { el.focused = true; sandbox.document.activeElement = el; },
      blur() { el.focused = false; },
      setSelectionRange(a, b) { el.selectionStart = a; el.selectionEnd = b; },
      closest() { return null; },
      matches() { return false; },
      contains(x) { return x === el; },
      _qs: Object.create(null),
      querySelector(sel) {
        if (!sel || sel === "dialog[open]") return null;
        if (sel.includes("data-pq-note-input")) return getEl("__pq_note_input__");
        if (sel.includes("data-pq-note-toggle")) return getEl("__pq_note_toggle__");
        if (sel.startsWith("#")) return getEl(sel);
        if (!el._qs[sel]) el._qs[sel] = makeEl();
        return el._qs[sel];
      },
      querySelectorAll() { return []; },
      getBoundingClientRect: () => ({ top: 600, bottom: 640, left: 0, right: 400, width: 400, height: 40 }),
      scrollTo(o) { if (o && typeof o.top === "number") el.scrollTop = o.top; },
    };
    return el;
  }
  const els = new Map();
  const getEl = (sel) => {
    if (!els.has(sel)) {
      const e = makeEl(sel.replace(/^#/, ""));
      e.parentElement = makeEl("parent");
      els.set(sel, e);
    }
    return els.get(sel);
  };
  for (const [formSel, inputSel] of [["#super-composer", "#super-input"], ["#composer", "#input"], ["#x-composer", "#x-input"], ["#td-composer", "#td-input"]]) {
    const f = getEl(formSel);
    const origQs = f.querySelector;
    f.querySelector = (s) => {
      if (s === "textarea") return getEl(inputSel);
      if (s === ".send" || s === ".files" || s === ".attach" || s === 'input[type="file"]') return getEl(formSel + " " + s);
      return origQs(s);
    };
  }
  const threadEl = getEl("#super-thread");
  const scroller = makeEl("scroller");
  scroller.scrollTop = 180;
  scroller.scrollHeight = 1600;
  scroller.clientHeight = 500;
  threadEl.parentElement = scroller;
  getEl("#thread-drawer").hidden = true;
  getEl("#thread-scrim").hidden = true;
  getEl("#file-view").hidden = true;

  const badgeCalls = [];
  const fetchCalls = [];
  const storage = new Map();
  const localStorage = {
    getItem: (k) => (storage.has(k) ? storage.get(k) : null),
    setItem: (k, v) => storage.set(k, String(v)),
    removeItem: (k) => storage.delete(k),
  };
  const sandbox = {
    console,
    setTimeout: (fn, ms = 0) => (ms <= 500 ? setTimeout(fn, 1) : 1), clearTimeout, setInterval: () => 1, clearInterval() {},
    requestAnimationFrame: (fn) => { fn(Date.now()); return 1; }, cancelAnimationFrame() {},
    Promise, Map, Set, WeakMap, Array, Object, Number, String, Boolean, JSON, Math, Date, RegExp, Error, TypeError, Uint8Array, Intl, URLSearchParams, URL,
    TextEncoder, TextDecoder, AbortController, encodeURIComponent, decodeURIComponent,
    Event: typeof Event !== "undefined" ? Event : class { constructor(t) { this.type = t; } },
    CustomEvent: typeof CustomEvent !== "undefined" ? CustomEvent : class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    HTMLDialogElement: { prototype: {} },
    performance: { now: () => Date.now() },
    CSS: { escape: (s) => String(s || ""), supports: () => true },
    location: { hash: "#/collie", origin: "http://127.0.0.1:7788", href: "http://127.0.0.1:7788/#/collie", pathname: "/", search: "", protocol: "http:", host: "127.0.0.1:7788" },
    history: { state: { collieIdx: 0 }, replaceState() {}, pushState() {} },
    navigator: {
      language: "zh-CN",
      userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_3 like Mac OS X) AppleWebKit/605.1.15",
      clipboard: { writeText: async () => {} },
      setAppBadge: (n) => { badgeCalls.push(["set", n]); return Promise.resolve(); },
      clearAppBadge: () => { badgeCalls.push(["clear"]); return Promise.resolve(); },
    },
    localStorage,
    sessionStorage: localStorage,
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    fetch: async (url, init = {}) => {
      const body = init.body ? JSON.parse(init.body) : null;
      fetchCalls.push({ url, method: init.method || "GET", body });
      const mk = (d, status = 200) => ({ ok: status >= 200 && status < 300, status, headers: { get: () => "application/json" }, json: async () => d, text: async () => JSON.stringify(d) });
      if (url.includes("/ask")) {
        return mk({
          asking: true,
          approval: {
            question: "Allow running git push origin main?",
            choices: [
              { text: "1", label: "Allow once", current: true, keys: ["1", "enter"] },
              { text: "2", label: "Deny", keys: ["2", "enter"] },
            ],
          },
        });
      }
      if (url.includes("/keys") || url.includes("/text")) return mk({ ok: true });
      if (url === "/api/super/apply-recommended") {
        return mk({ ok: true, applied: (body?.ids || []).map((id) => ({ id, option: "0.85" })), count: (body?.ids || []).length });
      }
      if (url === "/api/super/say") return mk({ entry: "e999", trigger: "t999", picked: !!body?.pick, in_place: !!body?.in_place });
      if (url === "/api/super/dismiss" || url === "/api/super/dismiss-all") return mk({ ok: true, count: 1 });
      return mk({}, 401);
    },
    EventSource: function () { return { addEventListener() {}, close() {} }; },
    document: {
      documentElement: makeEl("html"),
      body: makeEl("body"),
      hidden: false,
      title: "Collie",
      activeElement: null,
      head: makeEl("head"),
      hasFocus: () => true,
      querySelector: (sel) => (sel === "dialog[open]" ? null : getEl(sel)),
      querySelectorAll: () => [],
      getElementById: (id) => getEl("#" + id),
      createElement: (tag) => { const e = makeEl(); e.tagName = tag.toUpperCase(); return e; },
      createDocumentFragment: () => makeEl("frag"),
      addEventListener() {},
      removeEventListener() {},
    },
    addEventListener() {}, removeEventListener() {}, dispatchEvent() { return true; },
    innerWidth: 1280, innerHeight: 860,
  };
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;

  const hook = [
    "globalThis.__pqTest = {",
    "  setSup: (s) => { sup = normSup(s); },",
    "  setState: (st) => { localState = st; state = mergedState(); },",
    "  setView: (v) => { view = v; },",
    "  setDrawers: (th, wk) => { activeThreadRoot = th; activeWorkerKey = wk; },",
    "  getDrawers: () => ({ activeThreadRoot, activeWorkerKey }),",
    "  setPendingOpen: (v) => { pendingOpen = !!v; renderPendingBar(); },",
    "  getPendingOpen: () => pendingOpen,",
    "  setAsk: (pane, a) => { superAsks.set(pane, { at: Date.now(), a }); superAsksGen++; },",
    "  unifiedPendingQueue, unifiedPendingCount, reversiblePendingItems,",
    "  renderSuper, renderSide, renderPendingBar, syncNavPendingBadge,",
    "  applyRecommendedPending, pickPendingQueueOpt, submitPendingQueueNote, answerPendingAsk,",
    "};",
  ].join("\n");
  const idx = appSrc.lastIndexOf("})();");
  assert.ok(idx > 0);
  const ctx = vm.createContext(sandbox);
  vm.runInContext(i18nSrc, ctx);
  vm.runInContext(appSrc.slice(0, idx) + hook + appSrc.slice(idx), ctx, { filename: label });
  const T = sandbox.__pqTest;
  sandbox.CollieI18n.setLang("zh");
  T.setView("collie");

  const now = Date.now();
  const ts = (m) => new Date(now - m * 60000).toISOString();

  // Seed: 1 blocked worker (ask) + 1 irreversible opt + 2 reversible opts + 1 check + 1 later = 6 total.
  T.setState({
    ok: true,
    agents: [
      { pane_id: "w8:p1", name: "deploy-wk", label: "部署检查", kind: "codex", status: "blocked", is_agent: true, cwd: "/repo", created_at: ts(2) },
      { pane_id: "w9:p1", name: "bench-wk", label: "压测中", kind: "claude", status: "working", is_agent: true, cwd: "/repo", created_at: ts(5) },
    ],
    shells: [],
    machines: [],
  });
  T.setAsk("w8:p1", {
    question: "Run deployment dry-run command?",
    choices: [
      { text: "1", label: "Allow once", current: true, keys: ["1", "enter"] },
      { text: "2", label: "Deny", keys: ["2", "enter"] },
    ],
  });
  T.setSup({
    router: { alive: true, status: "idle" },
    entries: [
      { id: "e1", role: "collie", text: "是否合并上线 v1.5？", topic: "正式发版", at: ts(10), options: ["上线", "再等等"] },
      { id: "e2", role: "collie", text: "去重阈值定 0.85？", topic: "语料去重", at: ts(6), options: ["0.85", "0.9"], reversible: true },
      { id: "e3", role: "collie", text: "清理旧分支？", topic: "分支维护", at: ts(4), options: ["清理", "保留"], reversible: true },
      { id: "e4", role: "collie", text: "控制台手动续签证书", topic: "证书", at: ts(3), check: true },
      { id: "e5", role: "collie", text: "长报告稍后细看", topic: "报告", at: ts(1) },
    ],
    pending: [
      { id: "e1", at: ts(10), summary: "是否合并上线 v1.5？", topic: "正式发版", options: ["上线", "再等等"], kind: "opt" },
      { id: "e2", at: ts(6), summary: "去重阈值定 0.85？", topic: "语料去重", options: ["0.85", "0.9"], kind: "opt", reversible: true },
      { id: "e3", at: ts(4), summary: "清理旧分支？", topic: "分支维护", options: ["清理", "保留"], kind: "opt", reversible: true },
      { id: "e4", at: ts(3), summary: "控制台手动续签证书", topic: "证书", check: true, kind: "check" },
      { id: "e5", at: ts(1), summary: "长报告稍后细看", topic: "报告", kind: "later" },
    ],
    workers: [
      { name: "deploy-wk", label: "部署检查", kind: "codex", pane_id: "w8:p1", status: "blocked", topic: "正式发版", created_at: ts(2) },
      { name: "bench-wk", label: "压测中", kind: "claude", pane_id: "w9:p1", status: "working", created_at: ts(5) },
    ],
  });

  T.renderSide();
  T.renderSuper({ force: true });

  // ── A1: Single unified count & cost order & zero duplicate stream/sidebar reminders ──
  const q = T.unifiedPendingQueue();
  assert.deepEqual(q.map((x) => x.id), ["ask:w8:p1", "e1", "e3", "e2", "e4", "e5"], label + ": cost priority order ask > irrev opt > rev opt > check > later");
  assert.equal(T.unifiedPendingCount(), 6, label + ": unified count is 6");
  assert.equal(sandbox.document.title, "(6) Collie", label + ": title shows unified 6");
  assert.deepEqual(badgeCalls[badgeCalls.length - 1], ["set", 6], label + ": PWA app badge shows unified 6");
  assert.equal(getEl("#nav-pending").textContent, "6", label + ": sidebar Collie capsule shows unified 6");
  assert.ok(!getEl("#live-count").textContent.includes("等你"), label + ": sidebar working count removes duplicate 等你 suffix");
  assert.ok(!threadEl.innerHTML.includes('class="needs"'), label + ": main stream no longer pins duplicate .needs approval cards");
  assert.ok(getEl("#pending-bar").innerHTML.includes('class="pending-count">6<'), label + ": bottom pending bar shows unified 6");
  assert.equal(getEl("#open-notes-dot").hidden, false, label + ": Notebook dot reflects unified pending");
  assert.equal(getEl("#open-notes-btn").dataset.pendingCount, "6", label + ": Notebook button tracks unified count 6");

  // ── A2 & A3: Expanded list shows in-place choices, apply-recommended (2), and ⋯ popover 全部不处理 ──
  T.setPendingOpen(true);
  const listHtml = getEl("#pending-list").innerHTML;
  assert.ok(listHtml.includes('data-apply-recommended') && listHtml.includes("按推荐处理 2 项"), label + ": shows apply-recommended for 2 reversible items only");
  assert.ok(listHtml.includes('id="pending-more-btn"') && listHtml.includes('id="pending-more-menu" popover="auto"') && listHtml.includes(">全部不处理<"), label + ": 全部不处理 tucked inside native popover menu");
  assert.ok(listHtml.includes('data-pq-ask-pane="w8:p1" data-pq-ask-choice="0"') && listHtml.includes("Allow once"), label + ": blocked terminal approval exposes inline choice buttons");
  assert.ok(listHtml.includes('data-pq-opt-entry="e1" data-pq-opt="上线"'), label + ": Collie opt exposes inline option buttons");
  assert.ok(listHtml.includes('data-pq-note-toggle="e1"') && listHtml.includes("补一句"), label + ": Collie opt exposes inline 补一句 button");

  // ── A2: Open drawers & scrolled-up main chat stay intact during in-place option pick & note & ask ──
  T.setDrawers("e1", "bench-wk");
  scroller.scrollTop = 180;
  fetchCalls.length = 0;

  // 1) Inline 补一句 click synchronously focuses input (Safari WebKit gesture contract) + IME Enter guard
  const noteToggleBtn = makeEl("note-tog");
  noteToggleBtn.dataset.pqNoteToggle = "e1";
  noteToggleBtn.closest = (sel) => (sel === "[data-pq-note-toggle]" ? noteToggleBtn : null);
  const noteInputEl = getEl("__pq_note_input__");
  noteInputEl.dataset.pqNoteInput = "e1";
  noteInputEl.closest = (sel) => (sel === "[data-pq-note-input]" ? noteInputEl : null);
  getEl("#pending-wrap").dispatch("click", { target: noteToggleBtn });
  assert.equal(noteInputEl.focused, true, label + ": clicking 补一句 synchronously focuses input in click gesture");
  assert.ok(getEl("#pending-list").innerHTML.includes('data-pq-note-input="e1"'), label + ": inline note input rendered inside pending list");
  assert.ok(!getEl("#pending-list").innerHTML.includes("<form"), label + ": no nested <form> inside #super-composer");

  // IME composing Enter (isComposing=true OR Safari keyCode=229) must NOT submit!
  noteInputEl.value = "明天再发";
  getEl("#pending-wrap").dispatch("keydown", { target: noteInputEl, key: "Enter", isComposing: true, keyCode: 13 });
  getEl("#pending-wrap").dispatch("keydown", { target: noteInputEl, key: "Enter", isComposing: false, keyCode: 229 });
  assert.equal(fetchCalls.filter((c) => c.url === "/api/super/say").length, 0, label + ": IME Enter must not submit prematurely");

  // Real Enter submits in-place WITHOUT jumping scrollTop or closing drawers!
  getEl("#pending-wrap").dispatch("keydown", { target: noteInputEl, key: "Enter", isComposing: false, keyCode: 13 });
  await new Promise((r) => setTimeout(r, 10));
  const sayCall = fetchCalls.find((c) => c.url === "/api/super/say");
  assert.ok(sayCall && sayCall.body.re === "e1" && sayCall.body.text === "明天再发" && sayCall.body.in_place === true, label + ": inline note submits /api/super/say in_place");
  assert.equal(scroller.scrollTop, 180, label + ": inline note must NOT jump #super-thread scrollTop");
  assert.deepEqual(T.getDrawers(), { activeThreadRoot: "e1", activeWorkerKey: "bench-wk" }, label + ": inline note must NOT close thread/worker drawers");

  // 2) Batch apply-recommended submits ONLY reversible IDs [e3, e2] (never ask:w8:p1, e4, e5!) and keeps drawers open
  fetchCalls.length = 0;
  await T.applyRecommendedPending();
  const recCall = fetchCalls.find((c) => c.url === "/api/super/apply-recommended");
  assert.ok(recCall && recCall.method === "POST", label + ": applyRecommendedPending POSTs /api/super/apply-recommended");
  assert.deepEqual(recCall.body.ids.slice().sort(), ["e2", "e3"], label + ": apply-recommended sends ONLY reversible opt IDs");
  assert.equal(scroller.scrollTop, 180, label + ": batch apply must NOT jump #super-thread");
  assert.deepEqual(T.getDrawers(), { activeThreadRoot: "e1", activeWorkerKey: "bench-wk" }, label + ": batch apply must NOT close drawers");
  assert.ok(!getEl("#pending-list").innerHTML.includes("data-apply-recommended"), label + ": apply-recommended button hides once 0 reversible items remain");

  // 3) Terminal approval choice click posts /keys in-place without closing drawers or jumping!
  fetchCalls.length = 0;
  await T.answerPendingAsk("w8:p1", 0, "");
  const askCall = fetchCalls.find((c) => c.url.includes("/keys"));
  assert.ok(askCall && Array.isArray(askCall.body?.keys) && askCall.body.keys[0] === "1", label + ": terminal approval choice sends keys directly");
  assert.equal(scroller.scrollTop, 180, label + ": terminal approval answer must NOT jump #super-thread");
  assert.deepEqual(T.getDrawers(), { activeThreadRoot: "e1", activeWorkerKey: "bench-wk" }, label + ": terminal approval answer must NOT close drawers");

  // 4) EN copy parity
  sandbox.CollieI18n.setLang("en");
  T.setSup({
    router: { alive: true, status: "idle" },
    entries: [{ id: "e20", role: "collie", text: "Use 0.85 threshold?", at: ts(1), options: ["0.85", "0.9"], reversible: true }],
    pending: [{ id: "e20", at: ts(1), summary: "Use 0.85 threshold?", options: ["0.85", "0.9"], kind: "opt", reversible: true }],
    workers: [],
  });
  T.setState({ ok: true, agents: [], shells: [], machines: [] });
  T.setPendingOpen(true);
  const enList = getEl("#pending-list").innerHTML;
  assert.ok(enList.includes("Apply 1 recommended") && enList.includes("Add note") && enList.includes("Reversible") && enList.includes("Dismiss all"), label + ": EN unified pending bar copy parity: " + enList);

  // 5) Clicking an inline --opt resolves in-place without jumping or closing drawers
  fetchCalls.length = 0;
  T.setDrawers("e20", "bench-wk");
  scroller.scrollTop = 180;
  await T.pickPendingQueueOpt("e20", "0.85", "");
  const optCall = fetchCalls.find((c) => c.url === "/api/super/say");
  assert.ok(optCall && optCall.body.re === "e20" && optCall.body.text === "0.85" && optCall.body.pick === true, label + ": inline opt pick posts /api/super/say with pick=true");
  assert.equal(scroller.scrollTop, 180, label + ": inline opt pick must NOT jump #super-thread");
  assert.deepEqual(T.getDrawers(), { activeThreadRoot: "e20", activeWorkerKey: "bench-wk" }, label + ": inline opt pick must NOT close drawers");
}

(async () => {
  await runSuite("web/app.js", webAppSrc);
  await runSuite("docs/demo/app.js", demoAppSrc);
  console.log("ALL UNIFIED PENDING BAR A1-A3 TESTS PASSED");
})().catch((err) => { console.error(err); process.exit(1); });
`
	cmd := exec.Command("node", "-e", script)
	cmd.Dir = filepath.Join("..", "..")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("unified pending bar A1-A3 test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "ALL UNIFIED PENDING BAR A1-A3 TESTS PASSED") {
		t.Fatalf("unified pending bar A1-A3 test exited without completion marker:\n%s", string(out))
	}
	t.Logf("%s", string(out))
}
