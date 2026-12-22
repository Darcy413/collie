package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPerfP0FourFrontendContracts locks in the 4 P0 frontend performance fixes:
//  1. cm-wk-shimmer uses compositor-only opacity (no background-position / background-clip: text).
//  2. Typing fast paths: selectionchange/keyup early-exit for INPUT/TEXTAREA when closed,
//     setOpenState idempotence, syncSuperCiteSuggest '#' pre-check before querySelectorAll,
//     closeSuperCiteSuggest early-exit, and 250ms debounced main composer draft with flush on
//     blur / submit / pagehide / beforeunload / visibilitychange.
//  3. Memory viewport snapshot updated on resize / orientationchange / visualViewport.resize /
//     matchMedia.change with zero synchronous innerWidth/matchMedia/.side.offsetWidth reads on hot paths.
//  4. extTimer relaxed to 12000ms and gated on page visibility + expanded sidebar (or ext view).
func TestPerfP0FourFrontendContracts(t *testing.T) {
	t.Parallel()

	cssBytes, err := AssembleAppCSS(os.DirFS("."))
	if err != nil {
		t.Fatalf("AssembleAppCSS: %v", err)
	}
	demoCSSBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.css"))
	if err != nil {
		t.Fatalf("read demo app.css: %v", err)
	}
	for name, css := range map[string]string{"web/app.css": string(cssBytes), "docs/demo/app.css": string(demoCSSBytes)} {
		idx := strings.Index(css, "@keyframes cm-wk-shimmer")
		if idx < 0 {
			t.Fatalf("%s: missing @keyframes cm-wk-shimmer", name)
		}
		blockEnd := strings.Index(css[idx:], "}")
		// @keyframes block has nested braces; scan to matching brace.
		depth, endPos := 0, idx
		for i := idx; i < len(css); i++ {
			if css[i] == '{' {
				depth++
			} else if css[i] == '}' {
				depth--
				if depth == 0 {
					endPos = i + 1
					break
				}
			}
		}
		_ = blockEnd
		kf := css[idx:endPos]
		if strings.Contains(kf, "background-position") {
			t.Fatalf("%s: @keyframes cm-wk-shimmer must not animate non-composited background-position:\n%s", name, kf)
		}
		if !strings.Contains(kf, "opacity") {
			t.Fatalf("%s: @keyframes cm-wk-shimmer must use compositor-only opacity:\n%s", name, kf)
		}
		wkIdx := strings.Index(css, ".working-row.say.working .wk-t {")
		if wkIdx < 0 {
			t.Fatalf("%s: missing .working-row.say.working .wk-t rule", name)
		}
		wkEnd := strings.Index(css[wkIdx:], "}")
		wkRule := css[wkIdx : wkIdx+wkEnd+1]
		if strings.Contains(wkRule, "background-position") || strings.Contains(wkRule, "background-clip") {
			t.Fatalf("%s: .working-row.say.working .wk-t must not use background-position/background-clip shimmer:\n%s", name, wkRule)
		}
	}

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}

	script := `
const fs = require("fs");
const vm = require("vm");
const assert = require("assert");

const webAppSrc = fs.readFileSync(process.argv[1], "utf8");
const demoAppSrc = fs.readFileSync("../docs/demo/app.js", "utf8");
const i18nSrc = fs.readFileSync("i18n.js", "utf8");
const cacheSrc = fs.readFileSync("cache.js", "utf8");

function createBrowserEnv(appSrc, opts = {}) {
  let fakeNow = 1700000000000;
  let vpW = opts.width ?? 1440;
  let vpH = opts.height ?? 900;
  let hoverNone = !!opts.hoverNone;
  let pointerCoarse = !!opts.pointerCoarse;
  let reducedMotion = !!opts.reducedMotion;
  let innerWidthReads = 0;
  let innerHeightReads = 0;
  let matchMediaCalls = 0;
  let sideOffsetWidthReads = 0;
  let qsaCalls = 0;
  let qsaSels = [];
  let setItemCalls = 0;
  let removeItemCalls = 0;

  const ls = new Map();
  const storage = {
    getItem(k) { return ls.has(k) ? ls.get(k) : null; },
    setItem(k, v) { if (k === "collie.draft.main") setItemCalls++; ls.set(k, String(v)); },
    removeItem(k) { if (k === "collie.draft.main") removeItemCalls++; ls.delete(k); },
  };

  let timerSeq = 1;
  const timers = new Map();
  let intervalSeq = 1;
  const intervals = new Map();
  const winListeners = new Map();
  const docListeners = new Map();
  const vvListeners = new Map();
  const mqlRegistry = new Map();
  const fetchCalls = [];

  function evalMQ(q) {
    if (q === "(min-width: 1px)") return vpW >= 1;
    if (q === "(max-width: 760px)") return vpW <= 760;
    if (q === "(max-width: 1000px)") return vpW <= 1000;
    if (q === "(max-width: 1279px)") return vpW <= 1279;
    if (q.includes("min-width: 1281px")) return vpW >= 1281 && !hoverNone && !pointerCoarse;
    if (q.includes("min-width: 1280px")) return vpW >= 1280 && !hoverNone && !pointerCoarse;
    if (q === "(hover: none)") return hoverNone;
    if (q === "(pointer: coarse)") return pointerCoarse;
    if (q === "(any-pointer: coarse)") return pointerCoarse;
    if (q === "(prefers-reduced-motion: reduce)") return reducedMotion;
    return false;
  }

  function makeClassList(el) {
    const set = new Set();
    return {
      add(...cs) { cs.forEach((c) => c && set.add(c)); el._mutCount++; },
      remove(...cs) { cs.forEach((c) => set.delete(c)); el._mutCount++; },
      toggle(c, force) {
        el._mutCount++;
        const next = force === undefined ? !set.has(c) : !!force;
        if (next) set.add(c); else set.delete(c);
        return next;
      },
      contains(c) { return set.has(c); },
      toString() { return [...set].join(" "); },
    };
  }

  const byId = new Map();
  function makeEl(id, tag = "DIV") {
    const attrs = new Map();
    const listeners = new Map();
    const el = {
      id: id ? id.replace(/^#/, "") : "",
      tagName: tag.toUpperCase(),
      nodeType: 1,
      hidden: false,
      disabled: false,
      inert: false,
      value: "",
      selectionStart: 0,
      selectionEnd: 0,
      dataset: {},
      style: {
        setProperty(k, v) { this[k] = v; },
        removeProperty(k) { delete this[k]; },
      },
      children: [],
      childNodes: [],
      parentElement: null,
      parentNode: null,
      _mutCount: 0,
      _attrWrites: 0,
      _replaceCalls: 0,
      textContent: "",
      innerHTML: "",
      isConnected: true,
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      hasAttribute(k) { return attrs.has(k); },
      setAttribute(k, v) { this._attrWrites++; this._mutCount++; attrs.set(k, String(v)); },
      removeAttribute(k) { this._attrWrites++; this._mutCount++; attrs.delete(k); },
      appendChild(c) {
        if (typeof c === "string") return c;
        c.parentElement = this; c.parentNode = this;
        this.children.push(c); this.childNodes.push(c);
        return c;
      },
      append(...nodes) { for (const n of nodes) this.appendChild(n); },
      prepend(...nodes) { for (const n of nodes.reverse()) { if (typeof n !== "string") { n.parentElement = this; n.parentNode = this; this.children.unshift(n); this.childNodes.unshift(n); } } },
      insertBefore(n, ref) {
        if (!n) return n;
        n.parentElement = this; n.parentNode = this;
        const idx = ref ? this.childNodes.indexOf(ref) : -1;
        if (idx >= 0) { this.childNodes.splice(idx, 0, n); this.children.splice(idx, 0, n); }
        else { this.childNodes.push(n); this.children.push(n); }
        return n;
      },
      removeChild(c) {
        this.children = this.children.filter((x) => x !== c);
        this.childNodes = this.childNodes.filter((x) => x !== c);
        if (c) { c.parentElement = null; c.parentNode = null; }
        return c;
      },
      remove() { this.parentNode?.removeChild?.(this); },
      replaceChildren(...nodes) {
        this._replaceCalls++;
        this._mutCount++;
        this.children = []; this.childNodes = [];
        for (const n of nodes) this.appendChild(n);
      },
      addEventListener(t, fn) { if (!listeners.has(t)) listeners.set(t, []); listeners.get(t).push(fn); },
      removeEventListener() {},
      dispatchEvent(ev) {
        ev.target = ev.target || this;
        ev.preventDefault = ev.preventDefault || (() => { ev.defaultPrevented = true; });
        ev.stopPropagation = ev.stopPropagation || (() => {});
        for (const fn of [...(listeners.get(ev.type) || [])]) fn(ev);
        return !ev.defaultPrevented;
      },
      focus() { doc.activeElement = this; },
      blur() { if (doc.activeElement === this) doc.activeElement = body; this.dispatchEvent({ type: "blur" }); },
      closest(sel) {
        let cur = this;
        while (cur) {
          if (sel.includes(".msg") && cur.classList?.contains("msg")) return cur;
          if (sel.includes(".text") && cur.classList?.contains("text")) return cur;
          if (sel.includes(".viewer.chatbg") && cur.classList?.contains("chatbg")) return cur;
          if (sel.includes(".sel-quote-pop") && cur.classList?.contains("sel-quote-pop")) return cur;
          cur = cur.parentElement;
        }
        return null;
      },
      querySelector(sel) {
        if (sel.startsWith("#") && !sel.includes(" ") && !sel.includes(",")) {
          if (!byId.has(sel)) makeEl(sel, "DIV");
          return byId.get(sel);
        }
        if (sel === ".send") return sendBtn;
        if (sel === ".files") return filesEl;
        return makeEl("", "DIV");
      },
      querySelectorAll() { return []; },
      getBoundingClientRect() { return { top: 0, left: 0, right: 800, bottom: 600, width: 800, height: 600 }; },
      contains(n) {
        let cur = n;
        while (cur) { if (cur === this) return true; cur = cur.parentElement; }
        return false;
      },
    };
    el.classList = makeClassList(el);
    if (id) byId.set(id, el);
    return el;
  }

  const htmlEl = makeEl("", "HTML");
  const body = makeEl("", "BODY");
  const appEl = makeEl("#app", "DIV");
  const sideEl = makeEl("", "ASIDE");
  sideEl.classList.add("side");
  Object.defineProperty(sideEl, "offsetWidth", {
    get() { sideOffsetWidthReads++; return 300; },
  });
  const loginEl = makeEl("#login", "DIV");
  loginEl.hidden = true;
  const vCollie = makeEl("#v-collie", "SECTION");
  const chatBg = makeEl("", "DIV");
  chatBg.classList.add("viewer", "chatbg");
  const superThread = makeEl("#super-thread", "DIV");
  const msgEl = makeEl("", "DIV");
  msgEl.classList.add("msg");
  msgEl.dataset.id = "e1";
  const msgTextEl = makeEl("", "DIV");
  msgTextEl.classList.add("text");
  const msgTextNode = { nodeType: 3, textContent: "hello collie perf test", parentElement: msgTextEl };
  msgTextEl.childNodes.push(msgTextNode);
  msgEl.appendChild(msgTextEl);
  superThread.appendChild(msgEl);
  chatBg.appendChild(superThread);
  vCollie.appendChild(chatBg);

  const superComposer = makeEl("#super-composer", "FORM");
  superComposer.requestSubmit = () => superComposer.dispatchEvent({ type: "submit" });
  const filesEl = makeEl("", "DIV");
  filesEl.classList.add("files");
  const superInput = makeEl("#super-input", "TEXTAREA");
  const sendBtn = makeEl("", "BUTTON");
  sendBtn.classList.add("send");
  const citeSuggest = makeEl("#cite-suggest", "DIV");
  citeSuggest.hidden = true;
  superComposer.appendChild(citeSuggest);
  superComposer.appendChild(filesEl);
  superComposer.appendChild(superInput);
  superComposer.appendChild(sendBtn);
  vCollie.appendChild(superComposer);

  const selPop = makeEl("#sel-quote-pop", "DIV");
  selPop.classList.add("sel-quote-pop");
  const selPopBtn = makeEl("#sel-quote-btn", "BUTTON");
  const selPopShare = makeEl("#sel-quote-share", "BUTTON");
  selPop.appendChild(selPopBtn); selPop.appendChild(selPopShare);
  const mainBar = makeEl("#sel-quote-bar", "DIV");
  const mainBarBtn = makeEl("#sel-quote-bar-btn", "BUTTON");
  const mainBarShare = makeEl("#sel-quote-bar-share", "BUTTON");
  mainBar.appendChild(mainBarBtn); mainBar.appendChild(mainBarShare);
  const tdBar = makeEl("#td-sel-quote-bar", "DIV");
  const tdBarBtn = makeEl("#td-sel-quote-bar-btn", "BUTTON");
  const tdBarShare = makeEl("#td-sel-quote-bar-share", "BUTTON");
  tdBar.appendChild(tdBarBtn); tdBar.appendChild(tdBarShare);
  const notesPane = makeEl("#notes-pane", "ASIDE");
  const tdDrawer = makeEl("#thread-drawer", "ASIDE");
  tdDrawer.hidden = true;
  const fileView = makeEl("#file-view", "ASIDE");
  fileView.hidden = true;

  for (const el of [appEl, sideEl, loginEl, vCollie, selPop, mainBar, tdBar, notesPane, tdDrawer, fileView]) {
    body.appendChild(el);
  }

  const doc = {
    head: makeEl("", "HEAD"),
    documentElement: htmlEl,
    body,
    hidden: false,
    visibilityState: "visible",
    activeElement: body,
    title: "Collie",
    hasFocus: () => true,
    getElementById: (id) => byId.get("#" + id) || null,
    querySelector(sel) {
      if (byId.has(sel)) return byId.get(sel);
      if (sel === ".side") return sideEl;
      if (sel === "#v-collie .viewer.chatbg") return chatBg;
      if (sel === "#slash-menu" || sel.includes("dialog[open]") || sel.includes(".is-open")) return null;
      return makeEl(sel, "DIV");
    },
    querySelectorAll(sel) {
      qsaCalls++;
      qsaSels.push(sel);
      return [];
    },
    createElement: (t) => makeEl("", t),
    createTextNode: (txt) => ({ nodeType: 3, textContent: String(txt ?? "") }),
    createDocumentFragment: () => makeEl("", "FRAGMENT"),
    addEventListener(t, fn) { if (!docListeners.has(t)) docListeners.set(t, []); docListeners.get(t).push(fn); },
    removeEventListener() {},
    dispatchEvent(ev) {
      for (const fn of [...(docListeners.get(ev.type) || [])]) fn(ev);
      return true;
    },
  };

  let curSelection = { isCollapsed: true, rangeCount: 0, toString: () => "", removeAllRanges() { this.isCollapsed = true; this.rangeCount = 0; } };

  function FakeWindow() {}
  const sandbox = Object.create(FakeWindow.prototype);
  Object.defineProperty(FakeWindow, Symbol.hasInstance, { value: (x) => !!x && x.window === x });
  Object.assign(sandbox, {
    Window: FakeWindow,
    console, Math, JSON, Set, Map, WeakSet, WeakMap, Array, Object, Number, String, Boolean, RegExp, Error, Promise, URL, URLSearchParams,
    Date: class extends Date {
      constructor(...args) { super(...(args.length ? args : [fakeNow])); }
      static now() { return fakeNow; }
    },
    Event: class { constructor(type, init = {}) { this.type = type; Object.assign(this, init); } preventDefault() { this.defaultPrevented = true; } },
    CustomEvent: class { constructor(type, init = {}) { this.type = type; this.detail = init.detail; } },
    document: doc,
    localStorage: storage,
    sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    navigator: { platform: "MacIntel", userAgent: "Mozilla/5.0", maxTouchPoints: 0 },
    location: { hash: "#/collie", search: "", pathname: "/", origin: "http://localhost", href: "http://localhost/#/collie" },
    history: { state: null, replaceState() {}, pushState() {} },
    devicePixelRatio: 2,
    CSS: { escape: (s) => String(s || ""), supports: () => true },
    getComputedStyle: () => ({ direction: "ltr" }),
    performance: { now: () => fakeNow },
    visualViewport: {
      get width() { return vpW; },
      get height() { return vpH; },
      offsetTop: 0,
      scale: 1,
      addEventListener(t, fn) { if (!vvListeners.has(t)) vvListeners.set(t, []); vvListeners.get(t).push(fn); },
      removeEventListener() {},
    },
    matchMedia(q) {
      matchMediaCalls++;
      let entry = mqlRegistry.get(q);
      if (!entry) {
        const listeners = [];
        entry = {
          media: q,
          get matches() { return evalMQ(q); },
          addEventListener(t, fn) { if (t === "change") listeners.push(fn); },
          removeEventListener() {},
          _fire() { for (const fn of [...listeners]) fn({ matches: evalMQ(q), media: q }); },
        };
        mqlRegistry.set(q, entry);
      }
      return entry;
    },
    requestAnimationFrame(fn) { fn(fakeNow); return 1; },
    cancelAnimationFrame() {},
    setTimeout(fn, ms = 0) { const id = timerSeq++; timers.set(id, { fn, at: fakeNow + Math.max(0, ms) }); return id; },
    clearTimeout(id) { timers.delete(id); },
    setInterval(fn, ms = 0) { const id = intervalSeq++; intervals.set(id, { fn, ms }); return id; },
    clearInterval(id) { intervals.delete(id); },
    addEventListener(t, fn) { if (!winListeners.has(t)) winListeners.set(t, []); winListeners.get(t).push(fn); },
    removeEventListener() {},
    dispatchEvent(ev) { for (const fn of [...(winListeners.get(ev.type) || [])]) fn(ev); return true; },
    getSelection: () => curSelection,
    scrollTo() {},
    confirm: () => true,
    fetch: async (url) => {
      fetchCalls.push(String(url));
      const payload = { sessions: [], agents: [], shells: [], machines: [], ok: true, router: { status: "idle", alive: true }, entries: [], workers: [] };
      const body = JSON.stringify(payload);
      return { ok: true, status: 200, headers: new Map([["content-type", "application/json"]]), json: async () => payload, text: async () => body };
    },
    EventSource: class { constructor() { this.readyState = 1; } addEventListener() {} close() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    ResizeObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    AbortController: class { constructor() { this.signal = { aborted: false, addEventListener() {} }; } abort() {} },
    HTMLElement: class {},
    HTMLDialogElement: class {},
    Element: class {},
    Node: { ELEMENT_NODE: 1, TEXT_NODE: 3 },
  });
  Object.defineProperty(sandbox, "innerWidth", { get() { innerWidthReads++; return vpW; }, enumerable: true, configurable: true });
  Object.defineProperty(sandbox, "innerHeight", { get() { innerHeightReads++; return vpH; }, enumerable: true, configurable: true });
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  sandbox.globalThis = sandbox;

  const ctx = vm.createContext(sandbox);
  vm.runInContext(i18nSrc, ctx, { filename: "i18n.js" });
  vm.runInContext(cacheSrc, ctx, { filename: "cache.js" });
  const instrumented = appSrc.replace(
    /\}\)\(\);\s*$/,
    "  globalThis.__T = {\n" +
    "    getViewportSnap, refreshViewportSnap, vpWidth, narrow, isCoarsePrimary, prefersReducedMotion,\n" +
    "    isWideNotesViewport, isDesktopDrawerViewport, isOverlaySidebarViewport, isMobileWrappedTable, currentSideW,\n" +
    "    syncSuperCiteSuggest, closeSuperCiteSuggest, isSuperCiteSuggestOpen,\n" +
    "    setMainComposerDraft, getMainComposerDraft, flushMainComposerDraft,\n" +
    "    setView: (v) => { view = v; },\n" +
    "    setSup: (s) => { sup = normSup(s); },\n" +
    "    setSideCollapsedState: (v) => { sideCollapsed = !!v; $(\"#app\")?.classList?.toggle('side-collapsed', !!v); },\n" +
    "    getExtTimerId: () => extTimer,\n" +
    "  };\n})();"
  );
  vm.runInContext(instrumented, ctx, { filename: "app.js" });

  function advanceTimers(ms) {
    fakeNow += ms;
    for (const [id, item] of [...timers.entries()]) {
      if (item.at <= fakeNow) { timers.delete(id); item.fn(); }
    }
  }

  function setViewport({ width, height, hover, coarse, reduced }) {
    if (width !== undefined) vpW = width;
    if (height !== undefined) vpH = height;
    if (hover !== undefined) hoverNone = hover;
    if (coarse !== undefined) pointerCoarse = coarse;
    if (reduced !== undefined) reducedMotion = reduced;
    for (const mql of mqlRegistry.values()) mql._fire();
    sandbox.dispatchEvent({ type: "resize" });
  }

  return {
    T: ctx.__T,
    doc, body, appEl, superInput, superComposer, citeSuggest,
    selPop, selPopBtn, selPopShare, mainBar, tdBar, msgTextNode,
    sandbox, ls, intervals, fetchCalls,
    setSelection: (s) => { curSelection = s; },
    setViewport,
    advanceTimers,
    resetCounters() {
      innerWidthReads = 0; innerHeightReads = 0; matchMediaCalls = 0;
      sideOffsetWidthReads = 0; qsaCalls = 0; qsaSels = []; setItemCalls = 0; removeItemCalls = 0;
      for (const el of [superInput, citeSuggest, selPop, selPopBtn, selPopShare, mainBar, tdBar]) {
        el._mutCount = 0; el._attrWrites = 0; el._replaceCalls = 0;
      }
    },
    counts: () => ({
      innerWidthReads, innerHeightReads, matchMediaCalls, sideOffsetWidthReads,
      qsaCalls, qsaSels: qsaSels.slice(), setItemCalls, removeItemCalls,
      selMuts: selPop._mutCount + selPopBtn._mutCount + selPopShare._mutCount + mainBar._mutCount + tdBar._mutCount,
      citeMuts: citeSuggest._mutCount + superInput._attrWrites,
    }),
  };
}

async function runSuite(label, appSrc) {
  const E = createBrowserEnv(appSrc, { width: 1440, height: 900 });
  // Flush boot microtasks so extTimer is registered and initial fetch settles
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  E.T.setView("collie");
  E.T.setSup({
    router: { status: "idle", alive: true },
    entries: [{ id: "e1", role: "collie", text: "hello collie perf test", at: "2026-12-22T05:00:00Z" }],
    workers: [], pending: [], pinned: [],
  });

  // 1) Viewport cache: zero innerWidth / matchMedia / .side.offsetWidth reads on hot paths
  const table3Col = { getAttribute: (k) => k === "data-cols" ? "3" : null, classList: { contains: () => false } };
  E.resetCounters();
  for (let i = 0; i < 25; i++) {
    assert.equal(E.T.isWideNotesViewport(), true);
    assert.equal(E.T.isDesktopDrawerViewport(), true);
    assert.equal(E.T.isOverlaySidebarViewport(), false);
    assert.equal(E.T.isMobileWrappedTable(table3Col), false);
    assert.equal(E.T.currentSideW(), 300);
    assert.equal(E.T.narrow(), false);
    assert.equal(E.T.isCoarsePrimary(), false);
    assert.equal(E.T.prefersReducedMotion(), false);
  }
  let c = E.counts();
  assert.equal(c.innerWidthReads, 0, label + ": hot viewport paths must not read window.innerWidth");
  assert.equal(c.matchMediaCalls, 0, label + ": hot viewport paths must not call matchMedia");
  assert.equal(c.sideOffsetWidthReads, 0, label + ": currentSideW must not read .side.offsetWidth");

  // Resize + matchMedia.change updates snapshot cleanly to mobile (390px, coarse/hover:none)
  E.setViewport({ width: 390, height: 844, hover: true, coarse: true, reduced: true });
  E.resetCounters();
  assert.equal(E.T.isWideNotesViewport(), false, label + ": mobile updates wideNotes");
  assert.equal(E.T.isDesktopDrawerViewport(), false, label + ": mobile updates desktopDrawer");
  assert.equal(E.T.isOverlaySidebarViewport(), false, label + ": mobile <=760 is not overlay sidebar");
  assert.equal(E.T.isMobileWrappedTable(table3Col), true, label + ": mobile wraps 3-col table");
  assert.equal(E.T.currentSideW(), 0, label + ": mobile currentSideW is 0");
  assert.equal(E.T.narrow(), true, label + ": mobile narrow is true");
  assert.equal(E.T.isCoarsePrimary(), true, label + ": mobile coarsePrimary is true");
  assert.equal(E.T.prefersReducedMotion(), true, label + ": reducedMotion updates via MQL change");
  assert.equal(E.counts().innerWidthReads, 0, label + ": post-resize hot reads still cached");

  // Tablet overlay (900px) -> back to desktop (1440px)
  E.setViewport({ width: 900, height: 1024, hover: false, coarse: false, reduced: false });
  assert.equal(E.T.isOverlaySidebarViewport(), true, label + ": 900px enables overlay sidebar");
  assert.equal(E.T.currentSideW(), 54, label + ": 900px currentSideW is SIDE_RAIL_W=54");
  E.setViewport({ width: 1440, height: 900, hover: false, coarse: false, reduced: false });
  assert.equal(E.T.isWideNotesViewport(), true, label + ": returning to 1440 restores wideNotes");
  assert.equal(E.T.isDesktopDrawerViewport(), true, label + ": returning to 1440 restores desktopDrawer");

  // 2) Typing fast paths: selectionchange + keyup + syncSuperCiteSuggest + closeSuperCiteSuggest + debounced draft
  E.superInput.focus();
  E.resetCounters();
  let typed = "";
  for (let i = 0; i < 30; i++) {
    typed += "a";
    E.superInput.value = typed;
    E.superInput.selectionStart = typed.length;
    E.superInput.selectionEnd = typed.length;
    E.superInput.dispatchEvent({ type: "input", bubbles: true });
    E.doc.dispatchEvent({ type: "selectionchange" });
    E.doc.dispatchEvent({ type: "keyup", key: i % 5 === 0 ? "Shift" : "a" });
    E.advanceTimers(20);
  }
  c = E.counts();
  assert.equal(c.selMuts, 0, label + ": typing in textarea must do 0 selection-bar DOM mutations");
  assert.equal(c.matchMediaCalls, 0, label + ": typing selectionchange/keyup must do 0 matchMedia calls");
  assert.deepEqual(c.qsaSels.filter((s) => s.includes("slash")), [], label + ": typing without '#' must never run slash-menu querySelectorAll");
  assert.equal(c.citeMuts, 0, label + ": typing without '#' must do 0 cite-suggest DOM writes");
  assert.equal(c.setItemCalls, 0, label + ": rapid typing (<250ms spacing) must debounce localStorage.setItem");
  assert.equal(E.T.getMainComposerDraft(), typed, label + ": getMainComposerDraft reflects pending draft before flush");
  // Direct syncSuperCiteSuggest() loop without '#' must perform literally 0 document.querySelectorAll calls.
  E.resetCounters();
  for (let i = 0; i < 30; i++) assert.equal(E.T.syncSuperCiteSuggest(), false);
  assert.equal(E.counts().qsaCalls, 0, label + ": 30x syncSuperCiteSuggest without '#' must do 0 querySelectorAll calls");
  assert.equal(E.counts().citeMuts, 0, label + ": 30x syncSuperCiteSuggest without '#' must do 0 DOM writes");

  // After 250ms idle -> writes once to localStorage
  E.advanceTimers(250);
  assert.equal(E.counts().setItemCalls, 1, label + ": debounced draft flushes once after 250ms");
  assert.equal(JSON.parse(E.ls.get("collie.draft.main")), typed);

  // Typing then blur flushes immediately
  E.resetCounters();
  E.superInput.value = "blur flush draft";
  E.superInput.dispatchEvent({ type: "input", bubbles: true });
  assert.equal(E.counts().setItemCalls, 0);
  E.superInput.blur();
  assert.equal(E.counts().setItemCalls, 1, label + ": blur flushes pending draft immediately");
  assert.equal(JSON.parse(E.ls.get("collie.draft.main")), "blur flush draft");

  // Typing then pagehide flushes immediately
  E.resetCounters();
  E.superInput.focus();
  E.superInput.value = "pagehide flush draft";
  E.superInput.dispatchEvent({ type: "input", bubbles: true });
  assert.equal(E.counts().setItemCalls, 0);
  E.sandbox.dispatchEvent({ type: "pagehide" });
  assert.equal(E.counts().setItemCalls, 1, label + ": pagehide flushes pending draft immediately");
  assert.equal(JSON.parse(E.ls.get("collie.draft.main")), "pagehide flush draft");

  // Typing then visibilitychange(hidden) flushes immediately
  E.resetCounters();
  E.superInput.value = "hidden flush draft";
  E.superInput.dispatchEvent({ type: "input", bubbles: true });
  E.doc.hidden = true;
  E.doc.dispatchEvent({ type: "visibilitychange" });
  E.doc.hidden = false;
  assert.equal(E.counts().setItemCalls, 1, label + ": visibilitychange(hidden) flushes pending draft");
  assert.equal(JSON.parse(E.ls.get("collie.draft.main")), "hidden flush draft");

  // Submitting clears draft immediately and cancels pending debounce timer
  E.resetCounters();
  E.superInput.value = "submit clears me";
  E.superInput.dispatchEvent({ type: "input", bubbles: true });
  E.superComposer.dispatchEvent({ type: "submit" });
  assert.equal(E.T.getMainComposerDraft(), "", label + ": submit clears draft");
  assert.equal(E.ls.has("collie.draft.main"), false, label + ": submit removes draft from localStorage");
  E.advanceTimers(350);
  assert.equal(E.ls.has("collie.draft.main"), false, label + ": debounced timer does not resurrect sent draft");

  // '#' still triggers cite-suggest, and deleting '#' closes it cleanly with 0 further DOM writes
  E.superInput.value = "#";
  E.superInput.selectionStart = 1;
  E.superInput.selectionEnd = 1;
  E.T.syncSuperCiteSuggest();
  assert.equal(E.T.isSuperCiteSuggestOpen(), true, label + ": '#' opens cite suggest");
  assert.equal(E.citeSuggest.hidden, false);
  assert.equal(E.superInput.getAttribute("aria-expanded"), "true");
  E.superInput.value = "";
  E.superInput.selectionStart = 0;
  E.superInput.selectionEnd = 0;
  E.T.syncSuperCiteSuggest();
  assert.equal(E.T.isSuperCiteSuggestOpen(), false, label + ": clearing '#' closes cite suggest");
  assert.equal(E.citeSuggest.hidden, true);
  assert.equal(E.superInput.getAttribute("aria-expanded"), "false");
  E.resetCounters();
  E.T.closeSuperCiteSuggest();
  assert.equal(E.counts().citeMuts, 0, label + ": repeated closeSuperCiteSuggest is a zero-write no-op");

  // 3) extTimer: 12000ms interval + gated on document.hidden and expanded sidebar
  const extTimerId = E.T.getExtTimerId();
  assert.ok(extTimerId, label + ": extTimer registered after boot");
  const extEntry = E.intervals.get(extTimerId);
  assert.ok(extEntry, label + ": extTimer found in interval registry");
  assert.equal(extEntry.ms, 12000, label + ": extTimer interval must be 12000ms");

  const countExtFetches = () => E.fetchCalls.filter((u) => u.includes("/api/external")).length;
  // Collapsed desktop sidebar -> skip polling
  E.T.setSideCollapsedState(true);
  const beforeCollapsed = countExtFetches();
  extEntry.fn();
  assert.equal(countExtFetches(), beforeCollapsed, label + ": extTimer skips /api/external when sidebar collapsed");

  // Hidden tab -> skip polling even when expanded
  E.T.setSideCollapsedState(false);
  E.doc.hidden = true;
  const beforeHidden = countExtFetches();
  extEntry.fn();
  assert.equal(countExtFetches(), beforeHidden, label + ": extTimer skips /api/external when document.hidden");
  E.doc.hidden = false;

  // Mobile showing main view (sidebar hidden) -> skip polling
  E.setViewport({ width: 390, height: 844, hover: true, coarse: true });
  E.body.classList.add("show-main");
  const beforeMobileMain = countExtFetches();
  extEntry.fn();
  assert.equal(countExtFetches(), beforeMobileMain, label + ": extTimer skips /api/external on mobile show-main");
  E.body.classList.remove("show-main");

  // Visible desktop expanded sidebar -> polls /api/external
  E.setViewport({ width: 1440, height: 900, hover: false, coarse: false });
  const beforeExpanded = countExtFetches();
  extEntry.fn();
  assert.equal(countExtFetches(), beforeExpanded + 1, label + ": extTimer polls /api/external when visible & sidebar expanded");
}

(async () => {
  await runSuite("web/app.js", webAppSrc);
  await runSuite("docs/demo/app.js", demoAppSrc);
  console.log("ALL_PERF_P0_FOUR_FRONTEND_TESTS_OK");
  process.exit(0);
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	out, err := runNodeScript(t, ".", script, appJSPath)
	if err != nil {
		t.Fatalf("perf P0 frontend tests failed: %v\n%s", err, string(out))
	}
	t.Log(string(out))
}
