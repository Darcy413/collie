package collie

import (
	"path/filepath"
	"testing"
)

// TestWebDrawerWidenFlipAndWorkerStartupLayout locks the drawer resize & polish contracts:
//   - #t24295: desktop widened drawer splits remaining space after sidebar 50:50 (avail * 0.50, floor 540px, safe minMain).
//   - Direct pure-CSS widen/narrow width updates across Worker/Thread/File drawers (0 manual rAF glide,
//     0 inline transform/width/clip-path residue, stationary right chrome, and reduced-motion parity).
//   - #t24499/#t24504: Worker startup stays naturally top-aligned (no vertical centering spacers) while preserving --wd-col: 680px.
//   - #t24475: notifyTransitions never fires a bare-path completion toast when a Collie worker stops.
func TestWebDrawerWidenFlipAndWorkerStartupLayout(t *testing.T) {
	t.Parallel()
	requireNode(t)
	script := `
const fs = require("fs");
const vm = require("vm");
const assert = require("assert/strict");

const cssSrc = require("./scripts/web-bundle.cjs").readWebAppCSS();
const appSrc = require("./scripts/web-bundle.cjs").readWebAppJS();
const i18nSrc = fs.readFileSync("web/i18n.js", "utf8");
const demoCssSrc = fs.readFileSync("docs/demo/app.css", "utf8");
const demoAppSrc = fs.readFileSync("docs/demo/app.js", "utf8");

// ─── 1. Static CSS & JS + Demo Sync Contracts ───
for (const [name, src] of [["web/app.css", cssSrc], ["docs/demo/app.css", demoCssSrc]]) {
  assert.ok(
    !src.includes(".is-drawer-widening")
      && !src.includes(".is-drawer-narrowing")
      && !src.includes("--drawer-widen-delta"),
    name + " must not keep deprecated rAF widen/narrow staging CSS",
  );
  assert.ok(
    src.includes("border-left: 1px solid var(--line);")
      && src.includes("backface-visibility: hidden;")
      && !src.includes("will-change: clip-path;"),
    name + " must keep crisp 1px left seam, zero clip-path jump, and Safari backface shield",
  );
  assert.ok(
    /\.app\.drawer-wide \.sd-head,[\s\S]{0,80}padding-right:\s*12px;/.test(src),
    name + " must keep right-edge drawer controls stationary at padding-right: 12px across widen & narrow",
  );
  assert.ok(
    src.includes("--wd-col: 680px;")
      && src.includes("padding: 28px max(20px, calc((100% - var(--wd-col)) / 2)) 28px;")
      && src.includes("padding: 32px max(28px, calc((100% - var(--wd-col, 680px)) / 2)) 32px;")
      && src.includes("padding: 20px 16px 24px;"),
    name + " must give .wd-thread comfortable top breathing room and centered 680px reading column across viewports",
  );
  assert.ok(
    !src.includes("#wd-thread.is-startup-stage"),
    name + " must not vertically float/center Worker startup stage (#t24504)",
  );
  assert.ok(
    !/\.side-drawer[^{]*\{[^}]*backdrop-filter/i.test(src),
    name + " must never introduce backdrop-filter on .side-drawer",
  );
}
for (const [name, src] of [["web/app.js", appSrc], ["docs/demo/app.js", demoAppSrc]]) {
  assert.ok(src.includes("Math.round(avail * 0.50)"), name + " drawerWideW must compute 50:50 remaining-space width");
  assert.ok(!src.includes("function runDesktopDrawerGlide(") && !src.includes("function captureDrawerResizeSnapshot("), name + " must remove manual rAF drawer glide engine");
  assert.ok(!src.includes("function syncWdStartupStage("), name + " must remove syncWdStartupStage (#t24504)");
}

// ─── 2. Runtime VM Harness ───
function createEnv({ width = 1440, height = 900, sideW = 300, reducedMotion = false } = {}) {
  let mockNow = 1000;
  let rafSeq = 0;
  let rafQueue = [];
  let layoutReads = 0;
  const esInstances = [];

  function makeClassList() {
    const set = new Set();
    return {
      add: (...cs) => cs.forEach((c) => c && set.add(c)),
      remove: (...cs) => cs.forEach((c) => set.delete(c)),
      toggle: (c, f) => {
        const on = f === undefined ? !set.has(c) : !!f;
        if (on) set.add(c);
        else set.delete(c);
        return on;
      },
      contains: (c) => set.has(c),
      toString: () => [...set].join(" "),
    };
  }

  function makeEl(id = "", tagName = "DIV") {
    const listeners = new Map(), attrs = new Map(), styles = new Map();
    let _html = "", _text = "", _offsetW = 300, _clientW = 480;
    const el = {
      id, tagName, localName: tagName.toLowerCase(), nodeType: 1,
      hidden: false, inert: false, disabled: false, value: "", tabIndex: 0,
      title: "", href: "", className: "",
      scrollTop: 0, scrollLeft: 0, clientHeight: height - 100, scrollWidth: 480, scrollHeight: 1600,
      offsetHeight: 48, offsetLeft: 0, offsetParent: {}, isConnected: true,
      dataset: {}, children: [], parentElement: null,
      classList: makeClassList(),
      _qs: {}, _qsa: {}, _rect: null,
      get offsetWidth() { layoutReads++; return _offsetW; },
      set offsetWidth(v) { _offsetW = v; },
      get clientWidth() { layoutReads++; return _clientW; },
      set clientWidth(v) { _clientW = v; },
      style: {
        transform: "", transformOrigin: "", clipPath: "", opacity: "", transition: "", width: "", height: "", willChange: "", overflowAnchor: "",
        setProperty: (k, v) => styles.set(k, String(v)),
        removeProperty: (k) => styles.delete(k),
        getPropertyValue: (k) => styles.get(k) || "",
      },
      get innerHTML() { return _html; },
      set innerHTML(v) { _html = String(v); },
      get textContent() { return _text; },
      set textContent(v) { _text = String(v); },
      get childElementCount() { return el.children.length || (_html ? 1 : 0); },
      get lastElementChild() { return el.children[el.children.length - 1] || null; },
      setAttribute: (k, v) => { attrs.set(k, String(v)); if (k === "title") el.title = String(v); },
      getAttribute: (k) => (attrs.has(k) ? attrs.get(k) : ""),
      removeAttribute: (k) => attrs.delete(k),
      hasAttribute: (k) => attrs.has(k),
      addEventListener: (t, fn) => { if (!listeners.has(t)) listeners.set(t, []); listeners.get(t).push(fn); },
      removeEventListener: (t, fn) => { const a = listeners.get(t); if (a) listeners.set(t, a.filter((f) => f !== fn)); },
      dispatch: (type, ev = {}) => {
        const e = { type, target: el, currentTarget: el, detail: 1, preventDefault() {}, stopPropagation() {}, composedPath: () => [el], ...ev };
        for (const fn of [...(listeners.get(type) || [])]) fn(e);
        return e;
      },
      querySelector: (sel) => {
        if (el._qs[sel]) return el._qs[sel];
        if (sel === ".thread-skel" || sel === ".wd-startup-note" || sel === ".wd-startup-fallback" || sel.includes("is-task-fold") || sel.includes("wd-startup-term")) return null;
        const c = makeEl(id + ":" + sel);
        el._qs[sel] = c;
        return c;
      },
      querySelectorAll: (sel) => el._qsa[sel] || [],
      closest: () => null,
      contains: (n) => n === el,
      focus: () => {},
      blur: () => {},
      setPointerCapture: () => {},
      append: (...xs) => xs.forEach((x) => { if (x && typeof x === "object") { x.parentElement = el; el.children.push(x); } }),
      appendChild: (c) => { c.parentElement = el; el.children.push(c); return c; },
      remove: () => {},
      matches: () => false,
      getBoundingClientRect: () => {
        layoutReads++;
        if (el._rect) return el._rect;
        return { top: 0, bottom: el.clientHeight, left: 0, right: _clientW, width: _clientW, height: el.clientHeight };
      },
    };
    for (const _k of ["parentNode", "parentElement"]) Object.defineProperty(el, _k, Object.prototype.hasOwnProperty.call(el, _k) ? { enumerable: false } : { value: null, writable: true, enumerable: false, configurable: true });
    Object.defineProperty(el, Symbol.for("nodejs.util.inspect.custom"), { value: () => "<DomNode " + (el.tagName || "") + (el.id ? "#" + el.id : "") + ">", enumerable: false, configurable: true });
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
    f._qs[".td-cbox"] = makeEl(formSel + " .td-cbox");
  }
  getEl("#re-draft")._qs[".re-t"] = makeEl("#re-draft .re-t");
  getEl("#re-draft")._qs["button"] = makeEl("#re-draft button");
  for (const hiddenId of ["#file-view", "#file-scrim", "#thread-drawer", "#thread-scrim", "#worker-drawer", "#worker-scrim", "#wd-live", "#wd-gone", "#wd-composer"]) {
    getEl(hiddenId).hidden = true;
  }
  getEl("#wd-peek-foot").hidden = false;
  getEl(".side").offsetWidth = sideW;

  const scroller = getEl("#v-collie .viewer");
  scroller.offsetWidth = width - sideW;
  scroller.clientWidth = width - sideW;
  scroller.clientHeight = height - 100;
  scroller.scrollHeight = 1600;
  scroller.scrollTop = 800;
  scroller._rect = { top: 60, bottom: height - 90, left: sideW, right: width, width: width - sideW, height: height - 150 };
  getEl("#v-collie")._qs[".viewer"] = scroller;
  getEl("#v-collie")._qs[".d-head-acts"] = getEl("#v-collie .d-head-acts");
  getEl("#super-thread").parentElement = scroller;

  // Populate #super-thread with a visible .say and a visible .mine bubble
  const sayNode = makeEl("msg-say");
  sayNode.classList.add("say");
  sayNode._rect = { top: 120, bottom: 260, left: sideW + 20, right: width - 20, width: 400, height: 140 };
  const mineNode = makeEl("msg-mine");
  mineNode.classList.add("mine");
  mineNode._rect = { top: 280, bottom: 340, left: sideW + 200, right: width - 20, width: 220, height: 60 };
  getEl("#super-thread").appendChild(sayNode);
  getEl("#super-thread").appendChild(mineNode);

  const storage = new Map();
  const ctx = {
    console, Math, Date, JSON, Set, Map, RegExp, Error, Promise, URL, URLSearchParams, Object, Array, Number, String, Boolean,
    setTimeout: () => 1, clearTimeout() {}, setInterval: () => 1, clearInterval() {}, queueMicrotask,
    requestAnimationFrame: (fn) => { const id = ++rafSeq; rafQueue.push({ id, fn }); return id; },
    cancelAnimationFrame: (id) => { rafQueue = rafQueue.filter((r) => r.id !== id); },
    location: { hash: "#/collie", origin: "http://127.0.0.1:7788", href: "http://127.0.0.1:7788/#/collie", pathname: "/", search: "" },
    history: { state: null, pushState() {}, replaceState() {}, back() {} },
    navigator: { platform: "MacIntel", language: "zh-CN", languages: ["zh-CN"], clipboard: { writeText: async () => {} } },
    isSecureContext: true, innerWidth: width, innerHeight: height,
    visualViewport: { height, offsetTop: 0, addEventListener() {} },
    CSS: { escape: (s) => String(s), supports: () => true },
    HTMLDialogElement: { prototype: {} },
    Blob, Uint8Array, TextEncoder, TextDecoder, atob, AbortController,
    crypto: { randomUUID: () => "widen-flip-uuid" },
    performance: { now: () => mockNow },
    Event: class Event { constructor(t) { this.type = t; } },
    CustomEvent: class CustomEvent { constructor(t, d) { this.type = t; this.detail = d?.detail; } },
    ResizeObserver: class { observe() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} disconnect() {} },
    EventSource: class {
      constructor(url) { this.url = String(url); this._ls = new Map(); esInstances.push(this); }
      addEventListener(t, fn) { if (!this._ls.has(t)) this._ls.set(t, []); this._ls.get(t).push(fn); }
      emit(t, payload) {
        const data = typeof payload === "string" ? payload : JSON.stringify(payload);
        for (const fn of [...(this._ls.get(t) || [])]) fn({ type: t, data });
      }
      close() { this.closed = true; }
    },
    Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    matchMedia: (q) => ({
      matches: q.includes("prefers-reduced-motion: reduce")
        ? !!reducedMotion
        : (q.includes("min-width: 1px") || (q.includes("min-width: 1281px") && ctx.innerWidth >= 1281) || q.includes("hover: hover") || q.includes("pointer: fine")),
      addEventListener() {},
    }),
    getComputedStyle: (el) => ({ getPropertyValue: (k) => el?.style?.getPropertyValue?.(k) || "" }),
    getSelection: () => ({ isCollapsed: true, toString: () => "" }),
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    fetch: async () => ({ ok: true, status: 200, json: async () => ({ ok: true }) }),
    document: {
      documentElement: makeEl("html", "HTML"),
      head: makeEl("head", "HEAD"),
      body: makeEl("body", "BODY"),
      hidden: false,
      hasFocus: () => true,
      createElement: (tag) => makeEl("", tag),
      createDocumentFragment: () => makeEl("frag", "FRAGMENT"),
      getElementById: (id) => getEl("#" + id),
      querySelector: (sel) => (sel === "dialog[open]" ? null : getEl(sel)),
      querySelectorAll: () => [],
      addEventListener() {}, removeEventListener() {},
    },
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;

  vm.runInNewContext(i18nSrc, ctx, { filename: "web/i18n.js" });
  ctx.CollieI18n.setLang("zh", { persist: false, notify: false });
  const marker = "  boot();\n})();";
  const expose = [
    "  globalThis.__t = {",
    "    setView: (v) => { view = v; },",
    "    setState: (s) => { state = s; },",
    "    setSup: (s) => { sup = normSup(s); },",
    "    drawerAvail, drawerDefaultW, drawerWideW, drawerGripWideCut, unifiedDrawerW, setUnifiedDrawerWide,",
    "    openWorkerDrawer, closeWorkerDrawer, showFilePane, closeFilePane, openThreadDrawer, closeThreadDrawer,",
    "    renderStartupPlaceholder, renderPlainShellFallback, drawThread, isLayoutGliding,",
    "    setThreadWide, notifyTransitions, renderSuper, store,",
    "  };",
    "  toast = (msg, kind) => { globalThis.__toasts.push({ msg, kind: kind || '' }); };",
    "})();",
  ].join("\n");
  ctx.__toasts = [];
  vm.runInNewContext(appSrc.replace(marker, expose), ctx, { filename: "web/app.js" });

  function stepRaf(dtMs) {
    mockNow += dtMs;
    const batch = rafQueue.splice(0, rafQueue.length);
    for (const r of batch) r.fn(mockNow);
  }
  function drainGlide() {
    let guard = 0;
    while (ctx.__t.isLayoutGliding() && guard++ < 40) stepRaf(16.67);
  }
  function parseTx(tr) {
    const m = String(tr || "").match(/translate3d\(\s*([+-]?\d+(?:\.\d+)?)px/);
    return m ? parseFloat(m[1]) : 0;
  }
  function parseSx(tr) {
    const m = String(tr || "").match(/scaleX\(\s*([+-]?\d+(?:\.\d+)?)\s*\)/);
    return m ? parseFloat(m[1]) : 1;
  }
  function parseWidth(w) {
    const m = String(w || "").match(/^\s*([+-]?\d+(?:\.\d+)?)px\s*$/);
    return m ? parseFloat(m[1]) : null;
  }
  return {
    ctx, T: ctx.__t, getEl, scroller, mineNode, esInstances, stepRaf, drainGlide, parseTx, parseSx, parseWidth,
    getLayoutReads: () => layoutReads,
    resetLayoutReads: () => { layoutReads = 0; },
  };
}

// ─── 2a. #t24295: Remaining-space 50:50 split (expanded + collapsed sidebar) ───
{
  const E = createEnv({ width: 1440, sideW: 300 });
  for (const [vw, collapsed, sideW, wantWide] of [
    [1281, false, 300, 540],
    [1360, false, 300, 540],
    [1400, false, 300, 550],
    [1440, false, 300, 570],
    [1512, false, 300, 606],
    [1600, false, 300, 650],
    [1728, false, 300, 714],
    [1920, false, 300, 810],
    [2560, false, 300, 1130],
    [1281, true, 54, 614],
    [1440, true, 54, 693],
    [1600, true, 54, 773],
    [1920, true, 54, 933],
  ]) {
    E.ctx.innerWidth = vw;
    E.getEl("#app").classList.toggle("side-collapsed", collapsed);
    E.getEl(".side").offsetWidth = sideW;
    const avail = vw - sideW;
    const wide = E.T.drawerWideW();
    assert.equal(wide, wantWide, vw + "px (collapsed=" + collapsed + ") drawerWideW");
    assert.ok(avail - wide >= 320, vw + "px preserves safe minMain");
    assert.ok(E.T.drawerGripWideCut() < wide, vw + "px grip wide threshold stays below drawerWideW");
    if (avail * 0.5 >= 540) {
      assert.ok(Math.abs((avail - wide) - wide) <= 1, vw + "px achieves exact 50:50 split");
    }
  }
}

// ─── 2b. Clean zero-rAF 50:50 widen & narrow at 1440px, 1920px, 2560px ───
for (const [vw, defW, wideW] of [
  [1440, 490, 570],
  [1920, 540, 810],
  [2560, 540, 1130],
]) {
  const E = createEnv({ width: vw, sideW: 300 });
  E.T.setView("collie");
  E.T.setState({
    agents: [{ pane_id: "w1:p1", name: "wk-flip", kind: "claude", status: "working", is_agent: true, cwd: "/work/repo" }],
    shells: [],
    machines: [],
  });
  E.T.setSup({
    router: { status: "idle", alive: true },
    workers: [{ name: "wk-flip", pane_id: "w1:p1", kind: "claude", status: "working", task: "Test widen" }],
    entries: [],
  });
  E.T.openWorkerDrawer({ worker: "wk-flip", immediate: true });

  const appEl = E.getEl("#app");
  const wdDrawer = E.getEl("#worker-drawer");
  const wdViewer = E.getEl("#wd-viewer");
  const headActs = E.getEl("#v-collie .d-head-acts");
  const compEl = E.getEl("#super-composer");
  const wdWiden = E.getEl("#wd-widen");

  // Widen click commits exact 50:50 --drawer-w immediately with zero rAF glide or inline style residue
  wdWiden.dispatch("click", { detail: 1 });
  assert.equal(appEl.classList.contains("drawer-wide"), true, vw + " widen toggles .drawer-wide");
  assert.equal(appEl.style.getPropertyValue("--drawer-w"), wideW + "px", vw + " widen commits exact --drawer-w");
  assert.equal(E.T.isLayoutGliding(), false, vw + " widen runs zero manual rAF glide");
  assert.equal(wdDrawer.style.width, "", vw + " widen leaves zero inline width on drawer");
  assert.equal(wdDrawer.style.transform, "", vw + " widen leaves zero inline transform on drawer");
  assert.equal(wdDrawer.style.clipPath, "", vw + " widen leaves zero inline clipPath on drawer");
  assert.equal(wdViewer.style.transform, "", vw + " widen leaves zero inline transform on #wd-viewer");
  assert.equal(headActs.style.transform, "", vw + " widen leaves zero inline transform on .d-head-acts");
  assert.equal(compEl.style.transform, "", vw + " widen leaves zero inline transform on #super-composer");
  assert.equal(E.scroller.style.transform, "", vw + " widen leaves zero inline transform on .viewer.chatbg");
  assert.equal(E.mineNode.style.transform, "", vw + " widen leaves zero inline transform on .mine");

  // Narrow click commits exact default --drawer-w immediately with zero rAF glide or inline style residue
  wdWiden.dispatch("click", { detail: 1 });
  assert.equal(appEl.classList.contains("drawer-wide"), false, vw + " narrow removes .drawer-wide");
  assert.equal(appEl.style.getPropertyValue("--drawer-w"), defW + "px", vw + " narrow restores exact default --drawer-w");
  assert.equal(E.T.isLayoutGliding(), false, vw + " narrow runs zero manual rAF glide");
  assert.equal(wdDrawer.style.width, "", vw + " narrow leaves zero inline width");
  assert.equal(wdDrawer.style.transform, "", vw + " narrow leaves zero inline transform");
  assert.equal(wdDrawer.style.clipPath, "", vw + " narrow leaves zero inline clipPath");
  assert.equal(compEl.style.transform, "", vw + " narrow leaves zero inline transform on #super-composer");
}

// ─── 2c. File/MD + Thread drawer widen/narrow parity & prefers-reduced-motion: reduce ───
{
  const E = createEnv({ width: 1440, sideW: 300 });
  E.T.setView("collie");
  E.T.setState({ agents: [{ pane_id: "w1:p1", name: "wk-flip", kind: "claude", status: "working", is_agent: true }], shells: [], machines: [] });
  E.T.setSup({ router: { status: "idle", alive: true }, workers: [{ name: "wk-flip", pane_id: "w1:p1", kind: "claude", status: "working", task: "Rapid" }], entries: [
    { id: "e1", role: "user", text: "Root thread message", at: new Date().toISOString() },
    { id: "e2", role: "collie", text: "Reply message", re: { entry: "e1", who: "你", text: "Root thread message" }, at: new Date().toISOString() },
  ] });

  // File/MD drawer widen & narrow
  E.T.showFilePane({ immediate: true });
  E.getEl("#fv-widen").dispatch("click", { detail: 1 });
  assert.equal(E.getEl("#app").style.getPropertyValue("--drawer-w"), "570px", "file drawer widen commits 570px");
  assert.equal(E.T.isLayoutGliding(), false, "file drawer widen runs zero rAF glide");
  assert.equal(E.getEl("#file-view").style.width, "");
  assert.equal(E.getEl("#file-view").style.transform, "");
  E.getEl("#fv-widen").dispatch("click", { detail: 1 });
  assert.equal(E.getEl("#app").style.getPropertyValue("--drawer-w"), "490px", "file drawer narrow restores 490px");
  assert.equal(E.getEl("#file-view").style.width, "");

  // Thread drawer widen & narrow
  E.T.openThreadDrawer("e1", "", "e1", { immediate: true });
  E.getEl("#td-widen").dispatch("click", { detail: 1 });
  assert.equal(E.getEl("#app").style.getPropertyValue("--drawer-w"), "570px", "thread drawer widen commits 570px");
  assert.equal(E.T.isLayoutGliding(), false, "thread drawer widen runs zero rAF glide");
  assert.equal(E.getEl("#thread-drawer").style.width, "");
  assert.equal(E.getEl("#thread-drawer").style.transform, "");
  E.getEl("#td-widen").dispatch("click", { detail: 1 });
  assert.equal(E.getEl("#app").style.getPropertyValue("--drawer-w"), "490px", "thread drawer narrow restores 490px");
  assert.equal(E.getEl("#thread-drawer").style.width, "");
}
{
  const E = createEnv({ width: 1440, sideW: 300, reducedMotion: true });
  E.T.setView("collie");
  E.T.setState({ agents: [{ pane_id: "w1:p1", name: "wk-rm", kind: "claude", status: "working", is_agent: true }], shells: [], machines: [] });
  E.T.setSup({ router: { status: "idle", alive: true }, workers: [{ name: "wk-rm", pane_id: "w1:p1", kind: "claude", status: "working", task: "RM" }], entries: [] });
  E.T.openWorkerDrawer({ worker: "wk-rm", immediate: true });
  E.getEl("#wd-widen").dispatch("click", { detail: 1 });
  assert.equal(E.getEl("#app").style.getPropertyValue("--drawer-w"), "570px", "reduced-motion updates width cleanly");
  assert.equal(E.T.isLayoutGliding(), false, "reduced-motion runs zero rAF glide");
  assert.equal(E.getEl("#worker-drawer").style.width, "");
  assert.equal(E.getEl("#worker-drawer").style.transform, "");
  assert.equal(E.getEl("#worker-drawer").style.clipPath, "");
}

// ─── 2d. #t24499/#t24504: Worker startup stays naturally top-aligned (no is-startup-stage vertical float) ───
{
  const E = createEnv({ width: 1440, sideW: 300 });
  E.T.setView("collie");
  E.T.setState({
    agents: [{ pane_id: "w2:p1", name: "wk-boot", kind: "claude", status: "starting", is_agent: true, cwd: "/work/repo" }],
    shells: [],
    machines: [],
  });
  E.T.setSup({
    router: { status: "idle", alive: true },
    workers: [{ name: "wk-boot", pane_id: "w2:p1", kind: "claude", status: "starting", task: "Check top-aligned startup", ended: false }],
    entries: [],
  });
  E.T.openWorkerDrawer({ worker: "wk-boot", immediate: true });
  const wdThread = E.getEl("#wd-thread");
  const es = E.esInstances[E.esInstances.length - 1];
  es.emit("meta", { kind: "claude", status: "starting", structured: false });
  assert.equal(wdThread.classList.contains("is-startup-stage"), false, "booting placeholder stays top-aligned without is-startup-stage");
  E.T.renderStartupPlaceholder(wdThread, "");
  assert.equal(wdThread.classList.contains("is-startup-stage"), false, "solo booting placeholder stays top-aligned");
  es.emit("reset", {});
  es.emit("patch", { base: 0, from: 0, msgs: [{ kind: "user", turn_id: "t1", text: "Check top-aligned startup" }] });
  assert.equal(wdThread.classList.contains("is-startup-stage"), false, "user-only transcript stays top-aligned with 0 jump on first CoT step");
}

// ─── 2e. #t24475: notifyTransitions never fires bare-path done toast when a Collie worker stops ───
{
  const E = createEnv({ width: 1440, sideW: 300 });
  E.T.setSup({
    router: { status: "idle", alive: true },
    workers: [
      { name: "wk-stop-1", pane_id: "w9:p1", kind: "claude", status: "working", ended: false },
      { name: "wk-stop-2", pane_id: "w9:p2", kind: "claude", status: "working", ended: false },
    ],
    entries: [],
  });
  // Frame 1: both Collie workers + one standalone user agent are working
  E.T.notifyTransitions({
    agents: [
      { pane_id: "w9:p1", name: "wk-stop-1", kind: "claude", status: "working", is_agent: true, cwd: "/home/dev/repo-a" },
      { pane_id: "w9:p2", name: "wk-stop-2", kind: "claude", status: "working", is_agent: true, cwd: "/home/dev/repo-b" },
      { pane_id: "w9:p3", name: "claude-1", kind: "claude", status: "working", is_agent: true, cwd: "/home/dev/my-app" },
    ],
  });
  assert.equal(E.ctx.__toasts.length, 0);

  // Frame 2: collie stop marks wk-stop-1 ended=true AND prunes wk-stop-2 before panes disappear;
  // panes briefly flip working -> idle/done while standalone claude-1 also finishes.
  E.T.setSup({
    router: { status: "idle", alive: true },
    workers: [
      { name: "wk-stop-1", pane_id: "w9:p1", kind: "claude", status: "done", ended: true },
    ],
    entries: [],
  });
  E.T.notifyTransitions({
    agents: [
      { pane_id: "w9:p1", name: "claude-91", kind: "claude", status: "idle", is_agent: true, cwd: "/home/dev/repo-a" },
      { pane_id: "w9:p2", name: "claude-92", kind: "claude", status: "done", is_agent: true, cwd: "/home/dev/repo-b" },
      { pane_id: "w9:p3", name: "claude-1", kind: "claude", status: "done", is_agent: true, cwd: "/home/dev/my-app" },
    ],
  });
  assert.equal(E.ctx.__toasts.length, 1, "only standalone user agent fires completion toast, never stopped Collie workers");
  assert.ok(E.ctx.__toasts[0].msg.includes("my-app"), "standalone toast references my-app: " + E.ctx.__toasts[0].msg);
}

// ─── 2f. #t24554/#t24557: freshly spawned dispatch capsule never flashes "已完成" before worker SSE/working settles ───
{
  const E = createEnv({ width: 1440, sideW: 300 });
  E.T.setView("collie");
  const nowIso = new Date().toISOString();
  const oldIso = new Date(Date.now() - 120000).toISOString();
  E.T.setState({
    agents: [
      { pane_id: "w8:p1", name: "wk-boot-idle", kind: "claude", status: "idle", is_agent: true },
    ],
    shells: [],
    machines: [],
  });
  E.T.setSup({
    router: { status: "idle", alive: true },
    workers: [
      { name: "wk-boot-idle", pane_id: "w8:p1", kind: "claude", status: "starting", ended: false, created_at: nowIso },
      { name: "wk-ended-fast", pane_id: "w8:p2", kind: "claude", status: "done", ended: true, created_at: nowIso },
    ],
    entries: [
      { id: "u0", role: "user", text: "Start workers", at: oldIso },
      { id: "sp1", role: "event", tone: "spawn", ref: "wk-unsynced", text: "派出 wk-unsynced", at: nowIso },
      { id: "sp2", role: "event", tone: "spawn", ref: "wk-boot-idle", text: "派出 wk-boot-idle", at: nowIso },
      { id: "sp3", role: "event", tone: "spawn", ref: "wk-ended-fast", text: "派出 wk-ended-fast", at: nowIso },
      { id: "sp4", role: "event", tone: "spawn", ref: "wk-ancient", text: "派出 wk-ancient", at: oldIso },
    ],
  });
  E.T.renderSuper();
  const html = E.getEl("#super-thread").innerHTML;
  assert.ok(html.includes('wk-unsynced') && /is-dispatch state-running[\s\S]{0,400}wk-unsynced/.test(html), "fresh spawn without synced worker stays running (never flashes done)");
  assert.ok(html.includes('wk-boot-idle') && /is-dispatch state-running[\s\S]{0,400}wk-boot-idle/.test(html), "fresh spawn with non-ended transient idle pane stays running");
  assert.ok(html.includes('wk-ended-fast') && /is-dispatch state-done[\s\S]{0,400}wk-ended-fast/.test(html), "explicitly ended worker shows done immediately");
  assert.ok(html.includes('wk-ancient') && /is-dispatch state-done[\s\S]{0,400}wk-ancient/.test(html), "old unsynced historical spawn still renders done");
}

console.log("OK: drawer 50:50 widen, right-pinned zero-clip GPU glide (worker/file/thread), top-aligned startup, stop-toast & spawn-capsule guards passed");
`
	out, err := runNodeTest(t, filepath.Join("..", ".."), script)
	if err != nil {
		t.Fatalf("drawer widen FLIP & worker startup layout contract test failed: %v\n%s", err, string(out))
	}
	t.Logf("%s", string(out))
}
