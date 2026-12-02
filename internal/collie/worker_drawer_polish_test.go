package collie

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWebWorkerDrawerPaperPolishContracts(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	script := `
const fs = require("fs");
const vm = require("vm");
const assert = require("assert/strict");

const htmlSrc = fs.readFileSync("web/index.html", "utf8");
const cssSrc = fs.readFileSync("web/app.css", "utf8");
const appSrc = fs.readFileSync("web/app.js", "utf8");
const i18nSrc = fs.readFileSync("web/i18n.js", "utf8");
const demoHtmlSrc = fs.readFileSync("docs/demo/index.html", "utf8");
const demoCssSrc = fs.readFileSync("docs/demo/app.css", "utf8");
const demoAppSrc = fs.readFileSync("docs/demo/app.js", "utf8");
const demoI18nSrc = fs.readFileSync("docs/demo/i18n.js", "utf8");

// ─── 1. Static HTML / CSS / i18n / Demo Sync Contracts ───
for (const [name, src] of [["web/index.html", htmlSrc], ["docs/demo/index.html", demoHtmlSrc]]) {
  assert.ok(
    src.includes('id="wd-peek-foot"')
      && src.includes('id="wd-interject-btn"')
      && src.includes('id="wd-composer"')
      && src.includes('id="wd-composer-collapse"'),
    name + " must preserve peek-foot -> on-demand composer jump markup (never permanent composer)",
  );
}

for (const [name, src] of [["web/app.css", cssSrc], ["docs/demo/app.css", demoCssSrc]]) {
  // 1a) Frameless #wd-interject-btn (no stiff white bordered box)
  const pillMatch = src.match(/\.wd-pill-btn\s*\{([^}]*)\}/);
  assert.ok(pillMatch && pillMatch[1].includes("border: 0;") && pillMatch[1].includes("background: transparent;"), name + " .wd-pill-btn must be frameless transparent text entry");
  const interjectMatch = src.match(/\.wd-interject-btn\s*\{([^}]*)\}/);
  assert.ok(interjectMatch && interjectMatch[1].includes("border: 0;") && interjectMatch[1].includes("background: transparent;"), name + " .wd-interject-btn must remove stiff white-box border");

  // 1b) Header noise reduction: hide stacked .wd-kind and .wd-role pills globally, keep dot separators
  assert.ok(src.includes(".wd-head .wd-kind,\n.wd-head .wd-role { display: none !important; }"), name + " must hide redundant gray header pills globally");
  assert.ok(src.includes(".wd-meta > #wd-model .wd-model-effort { display: none; }"), name + " must keep subtitle model compact without effort clutter");
  assert.ok(src.includes(".wd-meta > .wd-cwd:not([hidden]):not(:empty)::before"), name + " must separate leaf cwd with quiet dot");

  // 1c) Inline 1px vertical step rail + auto-lightened all-done fold, zero :has() / height transitions
  assert.ok(src.includes(".wd-plan-inline") && src.includes(".wd-step-rail") && src.includes(".wd-plan-fold"), name + " must declare inline step rail and auto-lightened all-done disclosure styles");
  assert.ok(!/\.wd-plan-[^{]*\{[^}]*transition:[^;]*(?:max-height|height|block-size)/i.test(src), name + " must never animate layout height on inline plan");
  assert.ok(!/\.wd-step-[^{]*:has\(/.test(src), name + " must not use :has() on inline step rail selectors");
}

for (const [name, src] of [["web/i18n.js", i18nSrc], ["docs/demo/i18n.js", demoI18nSrc]]) {
  const sbox = { window: {}, globalThis: {}, localStorage: { getItem: () => null, setItem() {} } };
  vm.runInNewContext(src, sbox, { filename: name });
  const D = sbox.globalThis.CollieI18n.D;
  for (const key of [
    "tl.donePriorSteps", "tl.doneChangedFiles", "tl.doneChangedOneFile",
    "worker.inlinePlanTitle", "worker.inlinePlanAllDone", "worker.inlinePlanAllDoneOne",
  ]) {
    assert.ok(D.zh[key], name + " missing zh key " + key);
    assert.ok(D.en[key], name + " missing en key " + key);
  }
}
assert.equal(i18nSrc, demoI18nSrc, "docs/demo/i18n.js must stay synced");
for (const sym of [
  "function tlFormatCompactDurMs(",
  "function isWdLastTurnShortBody(",
  "function computeWdInlinePlanState(",
  "function renderWdInlinePlanHtml(",
  "function wdCompactCwdLabel(",
]) {
  assert.ok(appSrc.includes(sym), "web/app.js must declare hoisted " + sym);
  assert.ok(demoAppSrc.includes(sym), "docs/demo/app.js must stay synced with " + sym);
}

// ─── 2. Runtime VM Harness ───
function makeClassList(initial = "") {
  const set = new Set(String(initial).split(/\s+/).filter(Boolean));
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
  let _html = "", _text = "";
  const el = {
    id, tagName, localName: tagName.toLowerCase(), nodeType: 1,
    hidden: false, inert: false, disabled: false, open: false, value: "", tabIndex: 0,
    title: "", href: "", className: "",
    scrollTop: 0, scrollLeft: 0, clientWidth: 520, clientHeight: 740, scrollWidth: 520, scrollHeight: 740,
    dataset: {}, children: [], parentElement: null, isConnected: true,
    classList: makeClassList(),
    style: {
      setProperty: (k, v) => styles.set(k, String(v)),
      removeProperty: (k) => styles.delete(k),
      getPropertyValue: (k) => styles.get(k) || "",
      transform: "", opacity: "", width: "", height: "", willChange: "", overflowAnchor: "",
    },
    get innerHTML() { return _html; },
    set innerHTML(v) { _html = String(v); },
    get textContent() { return _text; },
    set textContent(v) { _text = String(v); },
    get childElementCount() { return el.children.length || (_html ? 1 : 0); },
    setAttribute: (k, v) => { attrs.set(k, String(v)); if (k === "inert") el.inert = true; },
    getAttribute: (k) => (attrs.has(k) ? attrs.get(k) : null),
    removeAttribute: (k) => { attrs.delete(k); if (k === "inert") el.inert = false; },
    hasAttribute: (k) => attrs.has(k),
    addEventListener: (t, fn) => { if (!listeners.has(t)) listeners.set(t, []); listeners.get(t).push(fn); },
    removeEventListener: (t, fn) => { const arr = listeners.get(t); if (arr) listeners.set(t, arr.filter((f) => f !== fn)); },
    dispatch: (type, ev = {}) => {
      const e = { type, target: el, currentTarget: el, preventDefault() {}, stopPropagation() {}, ...ev };
      for (const fn of [...(listeners.get(type) || [])]) fn(e);
      return e;
    },
    querySelector: (sel) => (sel === ".in-active-thread" || sel === ".thread-skel" ? null : getEl(id + ":" + sel)),
    querySelectorAll: () => [],
    closest: () => null,
    contains: (n) => n === el,
    focus: () => {},
    blur: () => {},
    append: (...ns) => { for (const n of ns) if (n && typeof n === "object") { n.parentElement = el; el.children.push(n); } },
    appendChild: (n) => { if (n && typeof n === "object") { n.parentElement = el; el.children.push(n); } return n; },
    removeChild: (n) => { el.children = el.children.filter((x) => x !== n); return n; },
    getBoundingClientRect: () => ({ top: 0, left: 0, right: 520, bottom: 740, width: 520, height: 740 }),
  };
  return el;
}

const bySel = new Map();
const getEl = (sel) => {
  const key = String(sel || "");
  if (!bySel.has(key)) bySel.set(key, makeEl(key.startsWith("#") ? key.slice(1) : key));
  return bySel.get(key);
};
for (const id of [
  "app", "v-collie", "worker-drawer", "worker-scrim", "wd-thread", "wd-live",
  "wd-title", "wd-kind", "wd-meta-kind", "wd-role", "wd-status", "wd-model", "wd-cwd",
  "wd-dock-wrap", "wd-todo-sheet", "wd-todo-list", "wd-todo-trigger", "wd-todo-count", "wd-todo-cur",
  "wd-peek-foot", "wd-peek-note", "wd-interject-btn", "wd-composer", "wd-input", "wd-send", "wd-composer-collapse",
]) {
  getEl("#" + id);
}
getEl("#wd-composer").hidden = true;
getEl("#wd-peek-foot").hidden = false;

const noop = () => {};
const storeMap = new Map();
const ctx = {
  console,
  queueMicrotask: (fn) => fn(),
  setTimeout: () => 1, clearTimeout: noop,
  setInterval: () => 1, clearInterval: noop,
  requestAnimationFrame: (fn) => { fn(1000); return 1; },
  cancelAnimationFrame: noop,
  performance: { now: () => 1000 },
  innerWidth: 1194, innerHeight: 834, devicePixelRatio: 2,
  isSecureContext: true,
  navigator: { userAgent: "Mozilla/5.0", platform: "MacIntel", language: "zh-CN", languages: ["zh-CN"], clipboard: { writeText: async () => {} } },
  location: { hash: "#/collie", origin: "http://127.0.0.1:7788", pathname: "/", search: "" },
  history: { state: {}, replaceState: noop, pushState: noop },
  localStorage: {
    getItem: (k) => (storeMap.has(k) ? storeMap.get(k) : null),
    setItem: (k, v) => storeMap.set(k, String(v)),
    removeItem: (k) => storeMap.delete(k),
  },
  sessionStorage: { getItem: () => null, setItem: noop, removeItem: noop },
  matchMedia: () => ({ matches: false, addEventListener: noop }),
  CSS: { escape: (s) => String(s), supports: () => true },
  URL, URLSearchParams,
  Event: class { constructor(t) { this.type = t; } },
  HTMLElement: { prototype: {} },
  HTMLDialogElement: { prototype: {} },
  ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
  EventSource: class { addEventListener() {} close() {} },
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  fetch: async () => ({ ok: true, json: async () => ({}), text: async () => "{}" }),
  addEventListener: noop, removeEventListener: noop, dispatchEvent: noop,
  document: {
    documentElement: makeEl("html", "HTML"),
    head: makeEl("head", "HEAD"),
    body: makeEl("body", "BODY"),
    activeElement: null, hidden: false, visibilityState: "visible",
    querySelector: (sel) => (sel.includes(".in-active-thread") ? null : getEl(sel)),
    querySelectorAll: () => [],
    createElement: (tag) => makeEl("", tag),
    addEventListener: noop, removeEventListener: noop,
  },
};
ctx.window = ctx;
ctx.globalThis = ctx;

vm.runInNewContext(i18nSrc, ctx, { filename: "web/i18n.js" });
const marker = "  boot();\n})();";
const expose = [
  "  globalThis.__wdPolish = {",
  "    drawThread, syncWorkerDrawerMeta, syncWorkerComposerUI, openWorkerDrawer, closeWorkerDrawer,",
  "    wdCompactCwdLabel, tlFormatCompactDurMs, refreshAllForLang,",
  "    setWorkerEnv: ({ status, cwd, ended = false, machines = [{ id: '', name: 'hub', home: '/home/dev', local: true, online: true }], machine = '' }) => {",
  "      activeWorkerKey = 'wk-polish'; wdWorkerName = 'wk-polish'; wdPaneId = ended ? '' : 'w9:p1';",
  "      wdWasLive = !ended; wdComposerOpen = false;",
  "      state = { ok: true, machines, agents: ended ? [] : [{ pane_id: 'w9:p1', name: 'wk-polish', label: '构建跨平台发布包', kind: 'agy', status, is_agent: true, cwd, machine }], shells: [] };",
  "      sup = { router: { alive: true, status: 'idle' }, entries: [], workers: [{ name: 'wk-polish', label: '构建跨平台发布包', pane_id: ended ? '' : 'w9:p1', kind: 'agy', status, cwd, machine, ended }] };",
  "      wdLastLive = status === 'working' ? { status: 'working', tail: 'building' } : null;",
  "    },",
  "  };",
  "})();",
].join("\n");
vm.runInNewContext(appSrc.replace(marker, expose), ctx, { filename: "web/app.js" });
const T = ctx.__wdPolish;
const wd = getEl("#wd-thread");

function resetWd() {
  wd._tlState = null; wd._sig = ""; wd._dataSigAll = ""; wd._blocks = null;
  wd._turnIds = null; wd._turnDataSigs = null; wd._turnContentKeys = null;
  wd.innerHTML = "";
}

// ─── 3. Header Noise Reduction: Hidden Pills + Leaf CWD + Full Path Tooltip ───
T.setWorkerEnv({ status: "waiting", cwd: "/home/dev/agent-workspace/open-release/collie-cli" });
T.syncWorkerDrawerMeta({ skipThreadRedraw: true });
assert.equal(getEl("#wd-kind").hidden, true, "#wd-kind gray badge stays hidden");
assert.equal(getEl("#wd-role").hidden, true, "#wd-role gray badge stays hidden");
assert.equal(getEl("#wd-cwd").textContent, "collie-cli", "#wd-cwd displays compact leaf directory name");
assert.equal(getEl("#wd-cwd").title, "/home/dev/agent-workspace/open-release/collie-cli", "#wd-cwd title preserves full path tooltip");

// Multi-machine compact cwd keeps machine prefix + leaf dir
assert.deepEqual(
  { ...T.wdCompactCwdLabel("/Users/alex/code/shop-web", "~/code/shop-web", "mac", [{ id: "", name: "hub" }, { id: "mac", name: "mac" }]) },
  { label: "mac · shop-web", fullTitle: "mac · /Users/alex/code/shop-web" },
);

// Compact done duration helper: 35m 46s -> 35m, 0ms -> ""
assert.equal(T.tlFormatCompactDurMs((35 * 60 + 46) * 1000), "35m");
assert.equal(T.tlFormatCompactDurMs(4200), "4.2s");
assert.equal(T.tlFormatCompactDurMs(30), "");

// ─── 4. Waiting State + Short Body: Inline 1px Step Rail, Zero Monitoring Noise, Bottom Bar Dedup ───
resetWd();
const waitingMsgs = [
  { kind: "user", turn_id: "t1", text: "构建发布包并跑通双端冒烟" },
  { kind: "thought", turn_id: "t1", step_id: "s1", summary: "检查构建脚本", duration_ms: 35 * 60 * 1000 + 46000, text: "确认打包配置" },
  { kind: "tool", turn_id: "t1", step_id: "s2", name: "edit_file", category: "edit", input: "scripts/build.sh", output: "ok", diff_stat: { added: 148, removed: 4 } },
  { kind: "tool", turn_id: "t1", step_id: "s3", name: "edit_file", category: "edit", input: "packaging/checksums.ts", output: "ok", diff_stat: { added: 96, removed: 0 } },
  { kind: "tool", turn_id: "t1", step_id: "s4", name: "update_steps", input: "3/6", detail: [
    "[x] 校验版本标签与多平台构建配置",
    "[x] 编译 Linux / macOS 发行包并生成校验和",
    "[>] 等待云端构建流水线完成",
    "[ ] 拉取双端产物并执行冒烟测试",
    "[ ] 比对离线包体积与首屏性能基线",
    "[ ] 汇总验收报告并回传主会话",
  ].join("\n") },
  { kind: "assistant", turn_id: "t1", text: "已设 15 分钟定时器巡检云端构建流水线进展，产出就绪后自动接续双端冒烟验收。" },
];
T.drawThread(waitingMsgs, wd);
const htmlWait = wd.innerHTML;

// Quiet collapsed prior-turn summary: "已完成前置步骤 · 35m · 变更 2 文件", zero IDE count spam, zero .turn-foot-meta
assert.ok(htmlWait.includes("已完成前置步骤 · 35m · 变更 2 文件"), "collapsed done capsule renders quiet single paper line: " + htmlWait);
assert.ok(!htmlWait.includes("查阅 ") && !htmlWait.includes("修改 ") && !htmlWait.includes("运行 "), "no verbose IDE count string in collapsed summary");
assert.ok(!htmlWait.includes('class="turn-foot-meta"'), "no standalone diff stat row");

// Unfolded 1px vertical step rail below short reply, zero monitoring noise
assert.ok(htmlWait.includes('class="wd-plan-inline"') && htmlWait.includes('class="wd-step-rail is-waiting"'), "waiting state with short reply unfolds 1px vertical step rail");
assert.ok(htmlWait.includes("执行步骤") && htmlWait.includes("3 / 6"), "step rail header displays step ratio");
assert.ok(htmlWait.includes('class="wd-step-item is-active" aria-current="step"') && htmlWait.includes('class="tl-node-live"'), "active step shows breathing dot and aria-current=step");
assert.ok(htmlWait.includes("等待云端构建流水线完成") && htmlWait.includes("汇总验收报告并回传主会话"), "real step titles rendered");
assert.ok(!htmlWait.includes("下次巡检") && !htmlWait.includes("已等待") && !htmlWait.includes("00:18") && !htmlWait.includes("#build-"), "strictly zero monitoring noise (no per-step duration, countdown, or task ID)");

// Bottom bar dedup + preserved on-demand interject flow
assert.equal(getEl("#wd-todo-trigger").hidden, true, "bottom #wd-todo-trigger hides when inline step rail is shown");
assert.equal(getEl("#wd-peek-note").hidden, false, "calm #wd-peek-note stays visible when inline step rail is shown");
assert.equal(getEl("#wd-peek-note").textContent, "由 Collie 持续盯控");
assert.equal(getEl("#wd-peek-foot").hidden, false, "peek footer stays visible by default");
assert.equal(getEl("#wd-composer").hidden, true, "composer is NEVER permanently visible");

// Click frameless 直接插话 -> opens #wd-composer, click 收起 -> restores #wd-peek-foot
getEl("#wd-interject-btn").dispatch("click");
assert.equal(getEl("#wd-composer").hidden, false, "clicking #wd-interject-btn reveals #wd-composer");
assert.equal(getEl("#wd-peek-foot").hidden, true, "peek footer hides while composer is open");
getEl("#wd-composer-collapse").dispatch("click");
assert.equal(getEl("#wd-composer").hidden, true, "clicking collapse hides #wd-composer");
assert.equal(getEl("#wd-peek-foot").hidden, false, "peek footer returns cleanly");

// ─── 5. Long Reply Suppresses Inline Step Rail -> Bottom Dock Shows #wd-todo-trigger On Demand ───
resetWd();
const longReplyMsgs = waitingMsgs.slice(0, -1).concat([
  { kind: "assistant", turn_id: "t1", text: "详细构建报告：\n\n" + "这是一段很长的验收详情说明，涵盖了所有平台产物校验、依赖审计与性能基线对比结果。".repeat(18) },
]);
T.drawThread(longReplyMsgs, wd);
assert.ok(!wd.innerHTML.includes('class="wd-plan-inline"'), "long reply suppresses inline step rail");
assert.equal(getEl("#wd-todo-trigger").hidden, false, "bottom #wd-todo-trigger shows on demand when step rail is not inline");
assert.equal(getEl("#wd-peek-note").hidden, true, "#wd-peek-note yields to on-demand #wd-todo-trigger");

// ─── 6. All Steps Completed -> Auto-Lightens Into Collapsed <details class="wd-plan-fold"> + EN Bilingual Parity ───
resetWd();
T.setWorkerEnv({ status: "done", cwd: "/home/dev/agent-workspace/open-release/collie-cli" });
const allDoneMsgs = [
  { kind: "user", turn_id: "t1", text: "构建发布包并跑通双端冒烟" },
  { kind: "tool", turn_id: "t1", step_id: "s4", name: "update_steps", input: "6/6", detail: [
    "[x] 校验版本标签与多平台构建配置",
    "[x] 编译 Linux / macOS 发行包并生成校验和",
    "[x] 等待云端构建流水线完成",
    "[x] 拉取双端产物并执行冒烟测试",
    "[x] 比对离线包体积与首屏性能基线",
    "[x] 汇总验收报告并回传主会话",
  ].join("\n") },
  { kind: "assistant", turn_id: "t1", text: "v2.4.0 跨平台发布包已全部验收通过。" },
];
T.drawThread(allDoneMsgs, wd);
assert.ok(!wd.innerHTML.includes('class="wd-plan-inline"'), "all-done worker automatically recedes expanded inline step rail");
assert.ok(wd.innerHTML.includes('<details class="wd-plan-fold"') && wd.innerHTML.includes("已完成全部 6 个步骤"), "all-done worker renders auto-lightened collapsed disclosure");
assert.ok(!wd.innerHTML.includes("总耗时"), "all-done disclosure has zero fabricated total duration noise");
assert.equal(getEl("#wd-todo-trigger").hidden, true, "bottom dock stays clean without redundant 6/6 trigger");

// English locale check for both inline waiting rail and all-done fold
ctx.CollieI18n.setLang("en", { persist: false, notify: false });
resetWd();
T.setWorkerEnv({ status: "waiting", cwd: "/home/dev/agent-workspace/open-release/collie-cli" });
T.drawThread(waitingMsgs, wd);
assert.ok(wd.innerHTML.includes("Completed prior steps · 35m · 2 files changed"), "EN collapsed summary matches quiet paper format");
assert.ok(wd.innerHTML.includes(">Steps</span>") && wd.innerHTML.includes(">3 / 6</span>"), "EN inline step rail uses localized Steps header");

resetWd();
T.setWorkerEnv({ status: "done", cwd: "/home/dev/agent-workspace/open-release/collie-cli" });
T.drawThread(allDoneMsgs, wd);
assert.ok(wd.innerHTML.includes("Completed all 6 steps"), "EN all-done fold uses localized label");

console.log("ALL_WORKER_DRAWER_PAPER_POLISH_TESTS_OK");
`
	cmd := exec.Command("node", "-e", script)
	cmd.Dir = filepath.Join("..", "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("worker drawer paper polish contract test failed: %v\n%s", err, out)
	}
}
