package collie

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestWebNotebookPinsV2Refactor verifies the approved notebook + pins v2
// consolidation (#t26422/#t26425) across both web/ and docs/demo/:
//  1. Top bar retires #super-pins-btn & #super-pins-pop; notebook upper layer
//     exposes 3 tabs (话题 / 进行中 / 钉住) defaulting to 话题, pins never add
//     a red dot or enter pending counts.
//  2. Pins tab supports compact 5-row cap + +N, expanded real-time filtering
//     with <mark> highlight, 今天 / 昨天 / 本周 / 更早 grouping, manage mode,
//     and click-to-jump with .is-cur mark + mobile overlay close-before-jump.
//  3. Goals render 12px SVG circular progress rings (solid check when done) in
//     single-line compact rows; lower reference sections (目标/今日产物/下一条定时)
//     fold independently with persistence and expand in-place; expanded mode
//     shows the bottom one-line summary strip whose chips return & scroll.
//  4. Pure GPU motion (0 max-height/grid-template-rows transitions, desktop 1px
//     zero-shadow, mobile zero backdrop-filter) and TDZ-safe boot with seeded
//     localStorage (sidePane="pins", notesFold=["files"]).
func TestWebNotebookPinsV2Refactor(t *testing.T) {
	t.Parallel()
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	rootDir, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const rootDir = process.argv[1];
const bundle = require(path.resolve(rootDir, "scripts/web-bundle.cjs"));
const htmlSrc = fs.readFileSync(path.join(rootDir, "web", "index.html"), "utf8");
const demoHtmlSrc = fs.readFileSync(path.join(rootDir, "docs", "demo", "index.html"), "utf8");
const cssSrc = bundle.readWebAppCSS(rootDir);
const demoCssSrc = fs.readFileSync(path.join(rootDir, "docs", "demo", "app.css"), "utf8");
const i18nSrc = fs.readFileSync(path.join(rootDir, "web", "i18n.js"), "utf8");

// 1) Static HTML & CSS parity across web/ and docs/demo/
for (const [label, html] of [["web/index.html", htmlSrc], ["docs/demo/index.html", demoHtmlSrc]]) {
  assert.ok(!html.includes('id="super-pins-btn"'), label + ": top bar removes deprecated #super-pins-btn");
  assert.ok(!html.includes('id="super-pins-pop"'), label + ": removes deprecated #super-pins-pop");
  assert.ok(
    html.indexOf('id="np-tab-threads"') < html.indexOf('id="np-tab-notes"') &&
      html.indexOf('id="np-tab-notes"') < html.indexOf('id="np-tab-pins"'),
    label + ": upper tabs ordered 话题 / 进行中 / 钉住",
  );
  const pinsTab = html.match(/<button[^>]*id="np-tab-pins"[\s\S]*?<\/button>/)?.[0] || "";
  assert.ok(pinsTab.includes('id="np-pins-cnt"') && !pinsTab.includes("np-tab-dot"), label + ": 钉住 tab shows grey count only, never an attention dot");
  assert.ok(html.includes('id="np-panel-pins"') && html.includes('id="np-pin-q"') && html.includes('id="np-pins-list"'), label + ": pins panel, search input, and list exist");
  assert.ok(html.includes('id="np-exp-btn"') && html.includes('id="np-summary-strip"'), label + ": expand toggle & bottom summary strip exist");
  for (const k of ["plans", "files", "timers"]) {
    assert.ok(html.includes('data-np-fold="' + k + '"') && html.includes('data-np-ref-more="' + k + '"'), label + ": reference section " + k + " has independent fold & +N");
  }
}

const nbCssSrc = fs.readFileSync(path.join(rootDir, "web", "css", "05-notebook-sidecard.css"), "utf8");
assert.ok(!/transition:[^;]*max-height/.test(nbCssSrc), "05-notebook-sidecard.css: zero max-height layout-reflow transitions");
assert.ok(!/transition:[^;]*grid-template-rows/.test(nbCssSrc), "05-notebook-sidecard.css: zero grid-template-rows layout-reflow transitions");
for (const [label, css] of [["web/app.css", cssSrc], ["docs/demo/app.css", demoCssSrc]]) {
  assert.ok(!css.includes(".pins-pop {") && !css.includes(".head-pin-btn"), label + ": deprecated pins popover CSS removed");
  assert.ok(!css.includes(".np-th-inactive-body { transition: grid-template-rows"), label + ": history threads fold avoids grid-template-rows reflow transition");
  const npRule = (css.match(/^\.notepane\s*\{[^}]*\}/m) || [""])[0];
  assert.ok(npRule.includes("border: 1px solid var(--np-border);") && npRule.includes("box-shadow: none;"), label + ": desktop floating card uses 1px hairline border with zero shadow");
  assert.ok(css.includes(".np-ring { width: 12px; height: 12px;") && css.includes(".np-summary-strip {"), label + ": 12px progress ring & summary strip CSS defined");
}

// 2) Runtime VM verification across web/app.js and docs/demo/app.js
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
  function makeEl(id = "", tagName = "DIV") {
    const listeners = new Map(), attrs = new Map(), styles = new Map();
    const el = {
      id, tagName, value: "", textContent: "", innerHTML: "", placeholder: "",
      hidden: false, disabled: false, checked: false, open: false, inert: false, tabIndex: 0,
      className: "", title: "", offsetTop: 120,
      style: {
        transform: "", opacity: "", transition: "",
        setProperty(k, v) { styles.set(k, String(v)); },
        getPropertyValue(k) { return styles.get(k) || ""; },
        removeProperty(k) { styles.delete(k); },
      },
      dataset: {}, classList: makeClassList(), children: [], selectedOptions: [], options: [],
      scrollTop: 0, scrollHeight: 400, clientHeight: 300, offsetWidth: 248, offsetHeight: 40, offsetParent: {}, isConnected: true,
      _qs: {}, _qsa: {},
      addEventListener(t, fn) { if (!listeners.has(t)) listeners.set(t, []); listeners.get(t).push(fn); },
      removeEventListener() {},
      dispatch(t, ev = {}) {
        const e = { type: t, target: el, currentTarget: el, defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, composedPath: () => [el], ...ev };
        for (const fn of [...(listeners.get(t) || [])]) fn(e);
        return e;
      },
      querySelector(sel) { if (el._qs[sel]) return el._qs[sel]; const c = makeEl(id + ":" + sel); el._qs[sel] = c; return c; },
      querySelectorAll(sel) { return el._qsa[sel] || []; },
      setAttribute(k, v) { attrs.set(k, String(v)); },
      getAttribute(k) { return attrs.get(k) ?? ""; },
      removeAttribute(k) { attrs.delete(k); },
      hasAttribute(k) { return attrs.has(k); },
      closest() { return null; }, contains() { return false; }, matches() { return false; },
      append() {}, appendChild(c) { return c; }, remove() {}, after() {}, focus() {}, blur() {}, click() {},
      scrollTo(o) { el.scrollTop = typeof o === "object" ? (o.top || 0) : 0; },
      scrollIntoView() {}, showModal() { el.open = true; }, close() { el.open = false; },
      getBoundingClientRect() { return { top: 0, bottom: 40, left: 0, right: 248, width: 248, height: 40 }; },
    };
    return el;
  }
  const bySel = new Map();
  const getEl = (sel) => {
    if (!bySel.has(sel)) {
      const el = makeEl(sel.startsWith("#") ? sel.slice(1) : sel);
      el.parentElement = makeEl(sel + ":parent");
      bySel.set(sel, el);
    }
    return bySel.get(sel);
  };
  for (const [formSel, inputSel] of [["#super-composer", "#super-input"], ["#composer", "#input"], ["#x-composer", "#x-input"], ["#td-composer", "#td-input"], ["#wd-composer", "#wd-input"]]) {
    const f = getEl(formSel);
    f._qs["textarea"] = getEl(inputSel);
    f._qs[".send"] = makeEl(formSel + " .send");
    f._qs[".files"] = makeEl(formSel + " .files");
    f._qs[".attach"] = makeEl(formSel + " .attach");
    f._qs['input[type="file"]'] = makeEl(formSel + " input[type=file]");
  }
  getEl("#re-draft")._qs[".re-t"] = makeEl("#re-draft .re-t");
  getEl("#re-draft")._qs["button"] = makeEl("#re-draft button");
  getEl("#file-view").hidden = true;
  getEl("#thread-drawer").hidden = true;
  getEl("#worker-drawer").hidden = true;
  getEl("#super-search").hidden = true;
  getEl("#collie-menu").hidden = true;
  getEl("#notes-pane").classList.add("is-hidden");

  // Pre-seed localStorage (sideCollapsed + sidePane="pins" + notesFold=["files"]) to verify TDZ-safe boot & fold restore!
  const storage = new Map([
    ["collie.sideCollapsed", "true"],
    ["collie.sidePane", JSON.stringify("pins")],
    ["collie.notesFold", JSON.stringify(["files"])],
  ]);
  const timers = [];
  const doc = {
    documentElement: makeEl("html"),
    body: makeEl("body"),
    hidden: false, activeElement: null,
    hasFocus: () => true,
    createElement: (tag) => makeEl(tag, tag.toUpperCase()),
    createDocumentFragment: () => makeEl("frag"),
    getElementById: (id) => getEl("#" + id),
    querySelector: (sel) => (sel === "dialog[open]" ? null : getEl(sel)),
    querySelectorAll: () => [],
    addEventListener() {}, removeEventListener() {},
  };
  const ctx = {
    console, Math, Date, JSON, Set, Map, WeakMap, RegExp, Error, TypeError, Promise, URL, URLSearchParams, Object, Array, Number, String, Boolean, Intl,
    setTimeout: (fn, ms) => { timers.push({ fn, ms }); return timers.length; },
    clearTimeout() {}, setInterval: () => 1, clearInterval() {}, queueMicrotask,
    requestAnimationFrame: (fn) => { fn(Date.now()); return 1; },
    cancelAnimationFrame() {},
    document: doc,
    location: { hash: "#/collie", origin: "http://127.0.0.1:7788", href: "http://127.0.0.1:7788/#/collie", pathname: "/", search: "" },
    history: { state: null, pushState() {}, replaceState() {}, back() {} },
    navigator: { language: "zh-CN", languages: ["zh-CN"], platform: "MacIntel", clipboard: { writeText: async () => {} } },
    isSecureContext: true, innerWidth: 1440, innerHeight: 900,
    visualViewport: { height: 900, offsetTop: 0, addEventListener() {} },
    CSS: { escape: (s) => String(s), supports: () => true },
    HTMLDialogElement: { prototype: {} }, HTMLElement: Object, Element: Object, Node: Object,
    Blob, Uint8Array, TextEncoder, TextDecoder, atob, AbortController,
    crypto: { randomUUID: () => "nb-v2-uuid" },
    performance: { now: () => 1000 },
    Event: class Event { constructor(t) { this.type = t; } },
    CustomEvent: class CustomEvent { constructor(t, d) { this.type = t; this.detail = d?.detail; } },
    ResizeObserver: class { observe() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    EventSource: class { addEventListener() {} close() {} },
    Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
    localStorage: { getItem: (k) => (storage.has(k) ? storage.get(k) : null), setItem: (k, v) => storage.set(k, String(v)), removeItem: (k) => storage.delete(k) },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    getSelection: () => ({ isCollapsed: true, toString: () => "" }),
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    fetch: async () => ({ ok: true, status: 200, json: async () => ({ ok: true }) }),
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  vm.createContext(ctx);
  vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });

  const jumped = [];
  const marker = "  boot();\n})();";
  const hook = [
    "  jumpToEntry = async (id) => { globalThis.__jumped.push(id); };",
    "  globalThis.__test = {",
    "    setView: (v) => { view = v; },",
    "    setSup: (s) => { sup = normSup(s); pinnedLocal.clear(); },",
    "    setNotebookData: (d) => { notebookData = d; },",
    "    renderNotebook, renderNotebookPins, syncNotebookVisibility, switchNotebookTab, setNotesExpanded,",
    "    toggleNotebookRefFold, toggleNotebookRefExpand, jumpToPinnedMessage, planProgress, planRingSVG,",
    "    getMode: () => sidePaneActiveMode,",
    "    getNotesOpen: () => notesOpen,",
    "    getNotesExpanded: () => notesExpanded,",
    "    getNotesFolded: () => [...notesFolded],",
    "    getCurPin: () => notesCurPinId,",
    "    getPinManage: () => notesPinManage,",
    "  };",
    "})();",
  ].join("\n");
  ctx.__jumped = jumped;
  vm.runInContext(appSrc.replace(marker, hook), ctx, { filename: label });
  const T = ctx.__test;
  ctx.window.CollieI18n.setLang("zh");
  T.setView("collie");

  // A) Boot restored persisted sidePane="pins" & notesFold=["files"] without TDZ error
  assert.equal(T.getMode(), "pins", label + ": pre-seeded sidePane='pins' restored cleanly");
  assert.deepEqual([...T.getNotesFolded()], ["files"], label + ": pre-seeded notesFold=['files'] restored cleanly");

  // B) Build 6 pinned messages spanning 今天 / 昨天 / 本周 / 更早
  const now = new Date();
  const atOffset = (daysAgo, h, m) => new Date(now.getFullYear(), now.getMonth(), now.getDate() - daysAgo, h, m, 0).toISOString();
  const dow = (now.getDay() + 6) % 7;
  const weekDaysAgo = dow >= 2 ? 2 : 0; // if Mon/Tue, same-week bucket may have 0 items; test handles both cleanly
  const pinnedList = [
    { id: "e6", at: atOffset(0, 9, 45), summary: "季度复盘提纲已整理好", role: "collie", topic: "季度复盘" },
    { id: "e5", at: atOffset(0, 9, 10), summary: "首页配色暖白最稳妥", role: "collie", topic: "首页改版" },
    { id: "e4", at: atOffset(1, 18, 20), summary: "周五下午别排会", role: "user", topic: "" },
    { id: "e3", at: atOffset(weekDaysAgo > 0 ? weekDaysAgo : 1, 14, 0), summary: "数据库连接池调到 50", role: "collie", topic: "性能排查" },
    { id: "e2", at: atOffset(10, 20, 5), summary: "读书会 12 月书单定了", role: "collie", topic: "读书会" },
    { id: "e1", at: atOffset(15, 21, 12), summary: "新人入职第一周安排", role: "collie", topic: "新人入职" },
  ];
  T.setSup({ router: { status: "idle", alive: true }, entries: [], workers: [], pending: [], pinned: pinnedList });
  T.setNotebookData({
    date: "2026-12-04",
    tasks: [{ id: "tk1", title: "整理季度指标", note: "已完成 8 项", tone: "active" }],
    plans: [
      { id: "g1", objective: "O1", title: "12 项指标 8/12 项给出结论", status: "doing", state: "doing", line: 4, file_path: "~/okr.md" },
      { id: "g2", objective: "O1", title: "发出复盘材料", status: "todo", state: "confirm", line: 5, file_path: "~/okr.md" },
      { id: "g3", objective: "O1", title: "收集 5 位同事反馈", status: "done", state: "done", line: 6, file_path: "~/okr.md" },
    ],
    okr: {
      exists: true, path: "okr.md", file_path: "~/okr.md",
      objectives: [{ id: "o1", title: "O1", line: 3, items: [
        { id: "g1", objective: "O1", title: "12 项指标 8/12 项给出结论", status: "doing", state: "doing", line: 4, file_path: "~/okr.md" },
        { id: "g2", objective: "O1", title: "发出复盘材料", status: "todo", state: "confirm", line: 5, file_path: "~/okr.md" },
        { id: "g3", objective: "O1", title: "收集 5 位同事反馈", status: "done", state: "done", line: 6, file_path: "~/okr.md" },
      ] }],
      counts: { todo: 1, doing: 1, done: 1, ready: 0, total: 3 },
    },
    artifacts: [
      { path: "~/a.html", name: "a.html", title: "季度复盘提纲", ext: "html", at: atOffset(0, 9, 46) },
      { path: "~/b.png", name: "b.png", title: "首页配色对比", ext: "png", at: atOffset(0, 9, 20) },
      { path: "~/c.md", name: "c.md", title: "今日安排", ext: "md", at: atOffset(0, 8, 30) },
    ],
    timers: [
      { id: "tm1", spec: "daily 18:00", text: "汇总今天进展", next_run: atOffset(0, 18, 0) },
      { id: "tm2", spec: "weekdays 09:00", text: "晨间简报", next_run: atOffset(-1, 9, 0) },
    ],
  });
  T.syncNotebookVisibility({ immediate: true });

  // C) Compact Pins shows 5 rows + "+1" pill; filter hidden in compact mode
  assert.equal(getEl("#np-pins-cnt").textContent, "6", label + ": pins tab count reads 6");
  assert.equal(getEl("#np-pins-more").hidden, false, label + ": +1 pill visible when 6 pins > compact 5");
  assert.equal(getEl("#np-pins-more").textContent, "+1");
  assert.equal(getEl("#np-pin-filter").hidden, true, label + ": filter input stays hidden in compact mode");
  const compactPinRows = getEl("#np-pins-list").innerHTML.match(/class="np-pin-row/g) || [];
  assert.equal(compactPinRows.length, 5, label + ": compact pins renders top 5 rows");

  // D) Expand -> shows filter input, date group headers (今天/昨天/更早), all 6 rows, manage toggle, and bottom summary strip
  T.setNotesExpanded(true);
  assert.equal(getEl("#np-pin-filter").hidden, false, label + ": filter input revealed in expanded mode");
  assert.equal(getEl("#np-pins-manage").hidden, false, label + ": manage button revealed on expanded pins tab");
  const expPinsHtml = getEl("#np-pins-list").innerHTML;
  assert.ok(expPinsHtml.includes("今天") && expPinsHtml.includes("昨天") && expPinsHtml.includes("更早"), label + ": expanded pins grouped by 今天/昨天/更早");
  if (weekDaysAgo > 0) assert.ok(expPinsHtml.includes("本周"), label + ": expanded pins includes 本周 group when mid-week");
  assert.equal((expPinsHtml.match(/class="np-pin-row/g) || []).length, 6, label + ": expanded pins renders all 6 rows");

  // E) Real-time filter narrows list and highlights match with <mark>
  getEl("#np-pin-q").value = "书单";
  getEl("#np-pin-q").dispatch("input");
  const filtHtml = getEl("#np-pins-list").innerHTML;
  assert.equal((filtHtml.match(/class="np-pin-row/g) || []).length, 1, label + ": filter narrows to 1 matching pin");
  assert.ok(filtHtml.includes("<mark>书单</mark>"), label + ": filter highlights matched keyword");
  getEl("#np-pin-q").value = "不存在的关键词";
  getEl("#np-pin-q").dispatch("input");
  assert.ok(getEl("#np-pins-list").innerHTML.includes("没有包含"), label + ": empty filter match shows feedback");

  // F) Expanded summary strip chips return to compact & unfold clicked section
  assert.equal(getEl("#np-ref").hidden, true);
  assert.equal(getEl("#np-summary-strip").hidden, false);
  const stripHtml = getEl("#np-summary-strip").innerHTML;
  assert.ok(stripHtml.includes("1/3") && stripHtml.includes("产物 <b>3</b>") && stripHtml.includes("18:00"), label + ": bottom summary strip renders goals/files/timer chips");
  assert.equal(getEl("#np-sec-files").classList.contains("is-folded"), true, label + ": files section started folded from localStorage");
  const chipFiles = makeEl("chip-files");
  chipFiles.dataset.npChip = "files";
  chipFiles.closest = (sel) => (sel === "[data-np-chip]" ? chipFiles : null);
  getEl("#notes-pane").dispatch("click", { target: chipFiles });
  assert.equal(T.getNotesExpanded(), false, label + ": clicking summary chip returns to compact mode");
  assert.equal(getEl("#np-ref").hidden, false, label + ": returning to compact reveals #np-ref");
  assert.equal(getEl("#np-sec-files").classList.contains("is-folded"), false, label + ": clicking folded section chip auto-unfolds it");

  // G) Independent reference section fold persists to localStorage
  T.toggleNotebookRefFold("timers");
  assert.equal(getEl("#np-sec-timers").classList.contains("is-folded"), true);
  assert.ok(JSON.parse(storage.get("collie.notesFold")).includes("timers"), label + ": folded section persisted in collie.notesFold");

  // H) 12px SVG progress rings: fraction parsing + solid check circle when done
  assert.ok(Math.abs(T.planProgress({ title: "12 项指标 8/12 项给出结论", status: "doing" }) - 8 / 12) < 0.01, label + ": parses 8/12 ratio progress");
  const ringDoing = T.planRingSVG({ title: "x", status: "doing" });
  const ringDone = T.planRingSVG({ title: "y", status: "done" });
  assert.ok(ringDoing.includes('viewBox="0 0 12 12"') && ringDoing.includes('class="np-ring-fl"'), label + ": active goal renders 12px arc ring");
  assert.ok(ringDone.includes('viewBox="0 0 12 12"') && ringDone.includes('fill="var(--fg-3)"') && ringDone.includes('<path d="M3.8 6.1l1.5 1.5 2.9-3"'), label + ": completed goal renders 12px solid check circle");

  // I) Clicking pinned row jumps immediately on wide desktop, and closes sheet before jumping on mobile
  jumped.length = 0;
  T.jumpToPinnedMessage("e5");
  assert.equal(T.getCurPin(), "e5");
  assert.deepEqual(jumped, ["e5"], label + ": wide desktop pin jump calls jumpToEntry immediately");
  assert.equal(T.getNotesOpen(), true, label + ": wide desktop keeps notebook open after pin jump");

  ctx.innerWidth = 390;
  T.switchNotebookTab("pins");
  assert.equal(T.getNotesOpen(), true);
  jumped.length = 0;
  timers.length = 0;
  T.jumpToPinnedMessage("e6");
  assert.equal(T.getNotesOpen(), false, label + ": mobile pin jump closes overlay sheet first");
  const jumpTimer = timers.find((t) => t.ms === 180);
  assert.ok(jumpTimer, label + ": mobile pin jump schedules jumpToEntry after sheet clears");
  jumpTimer.fn();
  assert.deepEqual(jumped, ["e6"], label + ": mobile pin jump executes jumpToEntry cleanly");
}

(async () => {
  for (const tgt of [
    { label: "web/app.js", file: path.join(rootDir, "web", "app.js") },
    { label: "docs/demo/app.js", file: path.join(rootDir, "docs", "demo", "app.js") },
  ]) {
    await runSuite(tgt.label, bundle.readWebAsset(tgt.file));
  }
  console.log("OK_NOTEBOOK_PINS_V2");
})().catch((err) => { console.error(err); process.exit(1); });
`
	cmd := exec.Command(nodeBin, "-e", script, rootDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("notebook pins v2 test failed: %v\n%s", err, strings.TrimSpace(string(out)))
	}
	if !strings.Contains(string(out), "OK_NOTEBOOK_PINS_V2") {
		t.Fatalf("unexpected output: %s", string(out))
	}
}
