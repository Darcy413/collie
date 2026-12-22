package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaintPopoverFocusedSubviewUIContracts(t *testing.T) {
	t.Parallel()

	css := string(AppCSS())
	for _, want := range []string{
		`.chp-pop.is-maint-open :is(.pop-sec-models, .pop-sec-effort, .pop-sec-ctx),`,
		`.chp-pop.is-maint-open .chp-maint-sum::after { display: none; }`,
		`.chp-pop.is-maint-open .pop-sec { border-top: 0; }`,
		`.chp-pop.is-maint-open .chp-update-queued-sec + .chp-maint-fold { border-top: 1px solid var(--line); }`,
		`.chp-pop .chp-maint-fold { padding: 0; flex: none; }`,
		`.chp-pop .chp-update-queued-sec { padding: 8px 12px; }`,
		`:is(.chp-maint-sum, .chp-maint-btn):focus-visible { outline: 2px solid CanvasText; outline-offset: -2px; }`,
		`.is-maint-open .chp-maint-sum { border-radius: 0; border-bottom: 1px solid var(--line);`,
		`.is-maint-open .chp-maint-lbl::before { transform: rotate(135deg);`,
		`.is-maint-open .chp-maint-back { display: inline; }`,
		`.chp-maint-div { border: 0; height: 1px; background: var(--line);`,
		`.chp-maint-btn.is-nav::after`,
		`@media (pointer: coarse), (max-width: 430px)`,
		`:is(.chp-maint-sum, .chp-maint-btn) { min-height: 40px; }`,
		`max-height: min(540px, calc(var(--vh, 100dvh) - var(--head-h, 54px) - env(safe-area-inset-top, 0px) - 16px));`,
	} {
		if !strings.Contains(css, want) {
			t.Fatalf("AppCSS() missing maint popover contract %q", want)
		}
	}
	for _, forbid := range []string{
		`.chp-maint-sum::after)`,
		`.chp-maint-lbl::before)`,
	} {
		if strings.Contains(css, forbid) {
			t.Fatalf("AppCSS() must not put pseudo-element inside :is(): found %q", forbid)
		}
	}

	tmpDir := t.TempDir()
	rawPath := filepath.Join(tmpDir, "app.raw.js")
	if err := os.WriteFile(rawPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.raw.js: %v", err)
	}
	servedBytes, err := FS.ReadFile("app.js")
	if err != nil {
		t.Fatalf("FS.ReadFile(app.js): %v", err)
	}
	servedPath := filepath.Join(tmpDir, "app.served.js")
	if err := os.WriteFile(servedPath, servedBytes, 0o600); err != nil {
		t.Fatalf("write app.served.js: %v", err)
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");

function runSuite(label, bundlePath) {
  const appSrc = fs.readFileSync(bundlePath, "utf8");
  const storage = new Map();
  const bySel = new Map();
  const timers = [];
  let activeElement = null;
  let radioClicks = 0;

  function makeClassList() {
    const set = new Set();
    return {
      add(...cs) { for (const c of cs) if (c) set.add(c); },
      remove(...cs) { for (const c of cs) set.delete(c); },
      toggle(c, f) { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); return on; },
      contains(c) { return set.has(c); },
      toString() { return Array.from(set).join(" "); },
    };
  }

  function makeEl(id, tagName = "DIV") {
    const listeners = new Map();
    const attrs = new Map();
    const el = {
      id, tagName, value: "", textContent: "", innerHTML: "",
      hidden: false, disabled: false, checked: false, open: false, inert: false,
      className: "", title: "",
      style: { setProperty() {}, removeProperty() {}, getPropertyValue() { return ""; }, transform: "", opacity: "" },
      dataset: {}, classList: makeClassList(), children: [],
      scrollTop: 0, scrollHeight: 400, clientHeight: 200, clientWidth: 336,
      offsetWidth: 336, offsetHeight: 40, offsetParent: {}, isConnected: true,
      _qs: {}, _qsa: {}, _popoverOpen: false,
      addEventListener(type, fn, opts) {
        const key = (opts === true || opts?.capture) ? type + ":cap" : type;
        if (!listeners.has(key)) listeners.set(key, []);
        listeners.get(key).push(fn);
      },
      removeEventListener() {},
      dispatch(type, ev = {}, capture = false) {
        const key = capture ? type + ":cap" : type;
        const e = {
          type, target: el, currentTarget: el, defaultPrevented: false,
          preventDefault() { this.defaultPrevented = true; },
          stopPropagation() {},
          stopImmediatePropagation() {},
          composedPath() { return [el]; },
          ...ev,
        };
        for (const fn of (listeners.get(key) || []).slice()) fn(e);
        return e;
      },
      querySelector(sel) {
        if (Object.prototype.hasOwnProperty.call(el._qs, sel)) return el._qs[sel];
        const c = makeEl(id + ":" + sel);
        el._qs[sel] = c;
        return c;
      },
      querySelectorAll(sel) { return el._qsa[sel] || []; },
      setAttribute(k, v) { attrs.set(k, String(v)); if (k === "title") el.title = String(v); },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : ""; },
      removeAttribute(k) { attrs.delete(k); if (k === "title") el.title = ""; },
      hasAttribute(k) { return attrs.has(k); },
      closest() { return null; },
      contains(n) { return n === el || Object.values(el._qs).includes(n); },
      append() {}, remove() {}, after() {}, click() {}, scrollIntoView() {},
      showPopover() { el._popoverOpen = true; }, hidePopover() { el._popoverOpen = false; },
      matches(sel) { return sel === ":popover-open" ? el._popoverOpen : false; },
      focus() { activeElement = el; },
      getBoundingClientRect() { return { top: 48, bottom: 520, left: 16, right: 352, width: 336, height: 472 }; },
    };
    for (const k of ["parentNode", "parentElement"]) {
      Object.defineProperty(el, k, { value: null, writable: true, enumerable: false, configurable: true });
    }
    return el;
  }

  function getEl(sel) {
    if (!bySel.has(sel)) {
      const el = makeEl(sel);
      el.parentElement = makeEl(sel + ":parent");
      bySel.set(sel, el);
    }
    return bySel.get(sel);
  }

  const doc = {
    documentElement: makeEl("html"),
    body: makeEl("body"),
    hidden: false, title: "Collie",
    get activeElement() { return activeElement; },
    hasFocus() { return true; },
    createElement(tag) { return makeEl(tag, tag.toUpperCase()); },
    getElementById(id) { return getEl("#" + id); },
    querySelector(sel) { return sel === "dialog[open]" ? null : getEl(sel); },
    querySelectorAll() { return []; },
    addEventListener() {}, removeEventListener() {},
  };

  const ctx = {
    console: { log() {}, info() {}, warn() {}, error(...a) { console.error(...a); } },
    document: doc, window: null, globalThis: null,
    location: { hash: "#/collie", search: "", pathname: "/", origin: "http://127.0.0.1:7788", href: "http://127.0.0.1:7788/#/collie" },
    history: { state: {}, replaceState() {}, pushState() {}, back() {} },
    navigator: { userAgent: "NodeTest", platform: "Linux", language: "zh-CN", languages: ["zh-CN", "zh"] },
    localStorage: {
      getItem(k) { return storage.has(k) ? storage.get(k) : null; },
      setItem(k, v) { storage.set(k, String(v)); },
      removeItem(k) { storage.delete(k); },
    },
    matchMedia() { return { matches: false, addEventListener() {}, addListener() {}, removeEventListener() {} }; },
    MutationObserver: class { observe() {} disconnect() {} },
    ResizeObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} disconnect() {} },
    EventSource: class { addEventListener() {} close() {} },
    Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
    isSecureContext: true, innerWidth: 1440, innerHeight: 900,
    CSS: { escape(s) { return String(s); }, supports() { return true; } },
    URL, URLSearchParams, Blob, Uint8Array, TextEncoder, atob, AbortController,
    crypto: { randomUUID() { return "test-uuid"; } },
    performance: { now() { return 1000; } },
    requestAnimationFrame(fn) { try { fn(1000); } catch {} return 0; },
    cancelAnimationFrame() {},
    setTimeout(fn) { const id = timers.push(fn); return id; },
    clearTimeout(id) { if (id > 0 && timers[id - 1]) timers[id - 1] = null; },
    setInterval() { return 0; }, clearInterval() {},
    queueMicrotask,
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    Event, CustomEvent,
    HTMLDialogElement: { prototype: {} },
    HTMLElement: { prototype: { popover: "", showPopover() {}, hidePopover() {} } },
    getComputedStyle() { return { getPropertyValue() { return ""; } }; },
    getSelection() { return { isCollapsed: true, toString() { return ""; } }; },
    fetch: async () => ({ ok: true, status: 200, headers: { get: () => "" }, json: async () => ({ models: [], engines: [] }) }),
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;

  for (const [formSel, inputSel] of [
    ["#super-composer", "#super-input"],
    ["#composer", "#input"],
    ["#x-composer", "#x-input"],
    ["#td-composer", "#td-input"],
    ["#wd-composer", "#wd-input"],
  ]) {
    const f = getEl(formSel);
    f._qs["textarea"] = getEl(inputSel);
    f._qs[".send"] = makeEl(formSel + " .send");
    f._qs[".files"] = makeEl(formSel + " .files");
    f._qs[".attach"] = makeEl(formSel + " .attach");
    f._qs['input[type="file"]'] = makeEl(formSel + " input[type=file]");
  }
  getEl("#re-draft")._qs[".re-t"] = makeEl("#re-draft .re-t");
  getEl("#re-draft")._qs["button"] = makeEl("#re-draft button");

  vm.runInNewContext(i18nSrc, ctx, { filename: "i18n.js" });
  const tailIdx = appSrc.lastIndexOf("boot();");
  assert.ok(tailIdx > 0, label + ": expected boot() call");
  const patched = appSrc.slice(0, tailIdx) + [
    "window.__T = {",
    "  setSup(s) { sup = normSup(s); },",
    "  setModels(info) { chpModelsInfo = info; chpModelsKind = 'agy'; },",
    "  setEngines(list) { chpEngines = list; chpEnginesLoaded = true; },",
    "  open() { const p = $('#collie-head-pop'); p.showPopover(); p.dispatch('beforetoggle', { newState: 'open' }); p.dispatch('toggle', { newState: 'open' }); },",
    "  renderCollieHeadPop() { chpPopSig = ''; renderCollieHeadPop(); },",
    "  chpFocusInsidePop(f) { chpFocusInsidePop(f); },",
    "  chpChooseEngine(k) { return chpChooseEngine(k); },",
    "  closeCollieHeadPop() { closeCollieHeadPop(); },",
    "  state() { return { chpOpen, chpMaintOpen, chpEnginePreview }; },",
    "};",
    "initCollieHeadPop();",
    "})();",
  ].join("\n");

  vm.runInNewContext(patched, ctx, { filename: bundlePath });
  const T = ctx.__T;
  const pop = getEl("#collie-head-pop");
  const radioOpt = makeEl("radio-0", "BUTTON");
  radioOpt.click = () => { radioClicks++; };
  const maintSum = makeEl("maint-sum", "SUMMARY");
  maintSum.classList.add("chp-maint-sum");
  const maintPauseBtn = makeEl("maint-pause", "BUTTON");
  maintPauseBtn.dataset.chpMaint = "pause";
  pop._qsa['[role="radio"]'] = [radioOpt];
  pop._qs['.model-opt[aria-checked="true"]'] = radioOpt;
  pop._qs[".chp-maint-sum"] = maintSum;
  pop._qs['[data-chp-maint="pause"]'] = maintPauseBtn;

  T.setSup({
    paused: false,
    router: { kind: "agy", model: "gemini-4-neon-high", alive: true, status: "working", context: 19, context_used: 100000, context_window: 512000, rotate_at: 60 },
  });
  T.setModels({
    default: "gemini-4-neon-xhigh",
    models: [
      { id: "gemini-4-neon-high", label: "Gemini Neon (High)" },
      { id: "gemini-4-neon-xhigh", label: "Gemini Neon (XHigh)" },
      { id: "gemini-4-neon-medium", label: "Gemini Neon (Medium)" },
      { id: "gemini-4-neon-low", label: "Gemini Neon (Low)" },
    ],
  });
  T.setEngines([
    { kind: "antigravity", label: "Antigravity", installed: true },
    { kind: "codex", label: "Codex", installed: true },
  ]);

  // 1. Collapsed state keeps main view clean without is-maint-open
  T.open();
  assert.equal(T.state().chpMaintOpen, false, label + ": starts collapsed");
  assert.equal(pop.classList.contains("is-maint-open"), false, label + ": collapsed pop omits is-maint-open");
  assert.ok(pop.innerHTML.includes('<details class="pop-sec chp-maint-fold">'), label + ": collapsed renders closed details");
  assert.ok(pop.innerHTML.includes('id="chp-quota-sub"'), label + ": #chp-quota-sub mounted in DOM even when collapsed");
  assert.ok(pop.innerHTML.includes('class="chp-maint-div"'), label + ": semantic hairline dividers rendered");
  assert.ok(pop.innerHTML.includes('class="chp-maint-btn is-nav" data-chp-maint="router-open"'), label + ": terminal row has nav affordance");
  assert.ok(pop.innerHTML.includes('class="chp-maint-btn is-nav is-prefs" data-chp-maint="open-prefs"'), label + ": settings row has nav + prefs affordance");

  // 2. Expanding <details> activates focused maintenance sub-view, resets scrollTop, and animates cleanly
  pop.scrollTop = 96;
  const fakeDetails = makeEl("maint-fold", "DETAILS");
  fakeDetails.classList.add("chp-maint-fold");
  fakeDetails.open = true;
  pop.dispatch("toggle", { target: fakeDetails }, true);
  assert.equal(T.state().chpMaintOpen, true, label + ": toggle open updates chpMaintOpen");
  assert.equal(pop.classList.contains("is-maint-open"), true, label + ": open adds is-maint-open");
  assert.equal(pop.classList.contains("is-maint-anim"), true, label + ": user toggle triggers brief entrance anim");
  assert.equal(pop.scrollTop, 0, label + ": entering maint view resets scrollTop to 0");
  // Flush entrance animation cleanup timer
  for (const fn of timers.splice(0)) if (typeof fn === "function") fn();
  assert.equal(pop.classList.contains("is-maint-anim"), false, label + ": entrance anim class clears after timeout");

  // 3. ArrowDown / ArrowUp while maint view is open must NOT click hidden model radio options
  radioClicks = 0;
  pop.dispatch("keydown", { key: "ArrowDown" });
  pop.dispatch("keydown", { key: "ArrowUp" });
  assert.equal(radioClicks, 0, label + ": ArrowDown/ArrowUp must not click hidden model radios in maint mode");

  // 4. Async focus helper keeps focus on .chp-maint-sum rather than hidden .model-opt
  activeElement = null;
  T.chpFocusInsidePop(true);
  assert.equal(activeElement, maintSum, label + ": chpFocusInsidePop targets .chp-maint-sum in maint mode");

  // 5. SSE re-render preserves open details, is-maint-open, focused maint control, and paused status cue
  activeElement = maintPauseBtn;
  T.setSup({
    paused: true,
    router: { kind: "agy", model: "gemini-4-neon-high", alive: true, status: "idle", context: 22, context_used: 112000, context_window: 512000, rotate_at: 60 },
  });
  T.renderCollieHeadPop();
  assert.equal(pop.classList.contains("is-maint-open"), true, label + ": SSE re-render keeps is-maint-open");
  assert.ok(pop.innerHTML.includes('<details class="pop-sec chp-maint-fold" open>'), label + ": SSE re-render keeps details open");
  assert.ok(pop.innerHTML.includes("恢复投递") && pop.innerHTML.includes("已暂停"), label + ": paused state shows resume label and paused cue");
  assert.equal(activeElement, maintPauseBtn, label + ": SSE re-render restores focus on focused maint action");

  // 6. Choosing an engine from .pop-head automatically exits maint mode to reveal engine preview
  T.chpChooseEngine("codex");
  assert.equal(T.state().chpMaintOpen, false, label + ": picking engine exits maint mode");
  assert.equal(pop.classList.contains("is-maint-open"), false, label + ": picking engine clears is-maint-open");
  assert.equal(T.state().chpEnginePreview, "codex", label + ": engine preview enters codex");

  // 7. Re-open maint, then closing popover clears is-maint-open and chpMaintOpen
  fakeDetails.open = true;
  pop.dispatch("toggle", { target: fakeDetails }, true);
  assert.equal(pop.classList.contains("is-maint-open"), true, label + ": re-entered maint mode");
  T.closeCollieHeadPop();
  assert.equal(T.state().chpMaintOpen, false, label + ": closeCollieHeadPop resets chpMaintOpen");
  assert.equal(pop.classList.contains("is-maint-open"), false, label + ": closeCollieHeadPop clears is-maint-open");
  assert.equal(pop.classList.contains("is-maint-anim"), false, label + ": closeCollieHeadPop clears is-maint-anim");
}

runSuite("raw", process.argv[1]);
runSuite("served", process.argv[2]);
console.log("OK: maint popover focused subview contracts verified");
`

	out, err := runNodeScriptOutput(t, "", script, rawPath, servedPath)
	if err != nil {
		t.Fatalf("maint popover runtime test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "OK: maint popover focused subview contracts verified") {
		t.Fatalf("unexpected test output:\n%s", string(out))
	}
}
