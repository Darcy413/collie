package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWebNotebookLeftDrawerSwitchContracts verifies default-right Notebook
// preservation (zero auto-collapse when no right drawer is open), dynamic
// left-slot shift & mutual exclusion when a right drawer opens on wide desktop
// (54px rail + 256px left Notebook <-> 300px sidebar, never 4 cols), automatic
// return to right slot + sidebar restore on drawer close, and the Topic Drawer
// header dropdown switcher across both web/ and docs/demo/.
func TestWebNotebookLeftDrawerSwitchContracts(t *testing.T) {
	t.Parallel()

	appJS := string(AppJS())
	appCSS := string(AppCSS())
	htmlBytes, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatalf("read web/index.html: %v", err)
	}
	htmlSrc := string(htmlBytes)
	i18nBytes, err := os.ReadFile("i18n.js")
	if err != nil {
		t.Fatalf("read web/i18n.js: %v", err)
	}
	i18nSrc := string(i18nBytes)

	demoDir := filepath.Join("..", "docs", "demo")
	demoHTMLBytes, err := os.ReadFile(filepath.Join(demoDir, "index.html"))
	if err != nil {
		t.Fatalf("read docs/demo/index.html: %v", err)
	}
	demoCSSBytes, err := os.ReadFile(filepath.Join(demoDir, "app.css"))
	if err != nil {
		t.Fatalf("read docs/demo/app.css: %v", err)
	}
	demoHTML := string(demoHTMLBytes)
	demoCSS := string(demoCSSBytes)

	// 0. KISS architecture contracts: no legacy 600px remaining-width gate, shared topic-row visual helper present
	for _, removed := range []string{"computeNotesMainRemainW", "canCoexistNotesWithDrawer"} {
		if strings.Contains(appJS, removed) {
			t.Fatalf("web/app.js must not retain removed 600px width-gate helper %q", removed)
		}
	}
	if !strings.Contains(appJS, "function notebookTopicRowVisual(") {
		t.Fatalf("web/app.js must expose shared notebookTopicRowVisual helper")
	}

	// 1. Static HTML contracts (web/ + docs/demo/)
	for _, pair := range [][2]string{{"web/index.html", htmlSrc}, {"docs/demo/index.html", demoHTML}} {
		label, src := pair[0], pair[1]
		for _, marker := range []string{
			`id="td-topic-switch-btn"`,
			`class="td-title-trig"`,
			`aria-haspopup="listbox"`,
			`aria-expanded="false"`,
			`aria-controls="td-topic-switch-pop"`,
			`class="td-switch-chev"`,
			`id="td-topic-switch-pop"`,
			`popover="auto"`,
			`id="td-topic-switch-list"`,
			`role="listbox"`,
			`id="td-rename-btn"`,
		} {
			if !strings.Contains(src, marker) {
				t.Fatalf("%s missing expected topic-switch marker %q", label, marker)
			}
		}
		tdHeadIdx := strings.Index(src, `id="td-title-row"`)
		tdPopEnd := strings.Index(src, `id="td-topic-switch-list"`)
		if tdHeadIdx < 0 || tdPopEnd <= tdHeadIdx {
			t.Fatalf("%s missing #td-title-row / #td-topic-switch-list structure", label)
		}
		if strings.Contains(src[tdHeadIdx:tdPopEnd+80], "<select") {
			t.Fatalf("%s must not use native <select> for topic switcher", label)
		}
		if strings.Contains(src, `role="menu"`) || strings.Contains(src, `aria-haspopup="menu"`) {
			t.Fatalf("%s must use listbox semantics rather than menu role", label)
		}
	}

	// 2. Static CSS contracts (web/ + docs/demo/)
	for _, pair := range [][2]string{{"web/app.css", appCSS}, {"docs/demo/app.css", demoCSS}} {
		label, src := pair[0], pair[1]
		for _, marker := range []string{
			"right: var(--notes-right, 24px);",
			"transform-origin: right top;",
			"translate3d(10px, 0, 0) scale(.988)",
			"--notes-left-gap: 28px;",
			"--notes-dock-w: calc(var(--notes-w) + var(--notes-left-gap));",
			"--notes-chat-col: var(--col);",
			"#v-collie.has-drawer-col-cap {",
			"#v-collie.notes-left .notepane {",
			"calc((100% - var(--notes-stage-pr, 0px) - var(--notes-dock-w) - var(--notes-chat-col)) / 2)",
			"left: var(--notes-left, 16px);",
			"transform-origin: left top;",
			"translate3d(-10px, 0, 0) scale(.988)",
			".app.has-drawer #v-collie.has-notes.notes-left",
			"@keyframes np-slot-exit-right",
			"@keyframes np-slot-exit-left",
			"@keyframes np-slot-enter-left",
			"@keyframes np-slot-enter-right",
			".notepane.is-slot-exit-right",
			".notepane.is-slot-exit-left",
			".notepane.is-slot-enter-left",
			".notepane.is-slot-enter-right",
			".td-title-trig {",
			".td-switch-chev {",
			".td-topic-pop[popover]",
			"@supports (position-area: block-end)",
			"@supports not (position-area: block-end)",
			"transition-behavior: allow-discrete;",
			"@starting-style {",
			`.td-topic-item[aria-selected="true"]`,
		} {
			if !strings.Contains(src, marker) {
				t.Fatalf("%s missing expected layout/dropdown CSS rule %q", label, marker)
			}
		}
		for _, forbidden := range []string{
			".np-th-active-scroll",
			"#v-collie .d-head-acts > #super-search-btn",
		} {
			if strings.Contains(src, forbidden) {
				t.Fatalf("%s must not retain removed unsolicited rule %q", label, forbidden)
			}
		}
	}

	// 3. Static i18n contracts (both ZH and EN)
	for _, key := range []string{
		`"drawer.switchTopicAria"`,
		`"drawer.switchTopicTitle"`,
		`"drawer.switchTopicMenuAria"`,
		`"drawer.switchTopicActive"`,
		`"drawer.switchTopicHistory"`,
		`"drawer.switchTopicEmpty"`,
	} {
		if strings.Count(i18nSrc, key) < 2 {
			t.Fatalf("web/i18n.js must define both zh and en translations for %s", key)
		}
	}

	// 4. Runtime VM suite (left-slot mutual exclusion 3 core chains, height-capped active scroll, drawer dropdown)
	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	threadJSPath := filepath.Join(tmpDir, "app-thread.js")
	if err := os.WriteFile(appJSPath, []byte(appJS), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	if err := os.WriteFile(threadJSPath, AppThreadJS(), 0o600); err != nil {
		t.Fatalf("write app-thread.js: %v", err)
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const appSrc = fs.readFileSync(process.argv[1], "utf8");
const threadSrc = fs.readFileSync(process.argv[2], "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const cacheSrc = fs.readFileSync(path.join(process.cwd(), "cache.js"), "utf8");

function makeClassList(el) {
  const set = new Set();
  const sync = () => { el._className = [...set].join(" "); };
  return {
    _setFromString(s) { set.clear(); for (const c of String(s || "").trim().split(/\s+/)) if (c) set.add(c); sync(); },
    add: (...cs) => { for (const c of cs) if (c) set.add(c); sync(); },
    remove: (...cs) => { for (const c of cs) if (c) set.delete(c); sync(); },
    toggle: (c, f) => { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); sync(); return on; },
    contains: (c) => set.has(c),
    toString: () => [...set].join(" "),
  };
}

function makeEl(id = "", tag = "DIV") {
  const listeners = new Map();
  const subBySel = new Map();
  const styleProps = new Map();
  let popOpen = false;
  const el = {
    id, tagName: tag, hidden: false, _className: "", _html: "", textContent: "", value: "",
    placeholder: "", checked: false, disabled: false, open: false, inert: false, tabIndex: 0,
    scrollTop: 0, scrollHeight: 400, clientHeight: 400, clientWidth: 640, offsetWidth: 640, offsetHeight: 48,
    isConnected: true, dataset: {}, attrs: {}, children: [],
    style: {
      setProperty(k, v) { styleProps.set(k, String(v)); },
      removeProperty(k) { styleProps.delete(k); },
      getPropertyValue(k) { return styleProps.get(k) || ""; },
      _map: styleProps,
    },
    setAttribute(k, v) {
      this.attrs[k] = String(v);
      if (k === "class") this.classList._setFromString(v);
      if (k.startsWith("data-")) {
        const dk = k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
        this.dataset[dk] = String(v);
      }
    },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; },
    hasAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k); },
    removeAttribute(k) { delete this.attrs[k]; },
    addEventListener(t, fn) {
      if (!listeners.has(t)) listeners.set(t, []);
      listeners.get(t).push(fn);
    },
    removeEventListener(t, fn) {
      const l = listeners.get(t);
      if (!l) return;
      const i = l.indexOf(fn);
      if (i >= 0) l.splice(i, 1);
    },
    dispatchEvent(ev) {
      const e = { defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, target: this, currentTarget: this, ...ev };
      for (const fn of [...(listeners.get(e.type) || [])]) fn(e);
      return e;
    },
    showPopover() {
      if (popOpen) return;
      popOpen = true;
      this.dispatchEvent({ type: "toggle", newState: "open", oldState: "closed" });
    },
    hidePopover() {
      if (!popOpen) return;
      popOpen = false;
      this.dispatchEvent({ type: "toggle", newState: "closed", oldState: "open" });
    },
    matches(sel) {
      if (sel === ":popover-open") return popOpen;
      if (sel === ".is-open") return this.classList.contains("is-open");
      return false;
    },
    append(...cs) { for (const c of cs) this.appendChild(c); },
    prepend() {},
    appendChild(c) { if (c && typeof c === "object") { c.parentNode = this; this.children.push(c); } return c; },
    removeChild(c) { const i = this.children.indexOf(c); if (i >= 0) this.children.splice(i, 1); if (c) c.parentNode = null; return c; },
    insertBefore(c, ref) {
      if (!c || typeof c !== "object") return c;
      c.parentNode = this;
      const idx = ref ? this.children.indexOf(ref) : -1;
      if (idx >= 0) this.children.splice(idx, 0, c);
      else this.children.push(c);
      return c;
    },
    remove() { this.parentNode?.removeChild?.(this); },
    replaceWith() {}, replaceChildren() { this.children = []; },
    focus() { doc.activeElement = this; }, blur() {}, select() {}, scrollTo() {}, scrollIntoView() {},
    querySelector(sel) {
      if (sel && sel.startsWith("#")) return getEl(sel.slice(1));
      if (sel && sel.includes('[aria-selected="true"]')) {
        return this._qsaOpts?.find((o) => o.getAttribute("aria-selected") === "true") || null;
      }
      if (sel === ".td-topic-item") return this._qsaOpts?.[0] || null;
      if (!subBySel.has(sel)) subBySel.set(sel, makeEl("", "DIV"));
      return subBySel.get(sel);
    },
    querySelectorAll(sel) {
      if (sel === ".td-topic-item") return this._qsaOpts || [];
      return [];
    },
    closest(sel) {
      let cur = this;
      while (cur) {
        if (sel && sel.split(",").some((part) => {
          const s = part.trim();
          if (s.startsWith("#")) return cur.id === s.slice(1);
          if (s.startsWith(".")) return cur.classList?.contains?.(s.slice(1));
          if (s === "[data-th-pick]") return cur.hasAttribute?.("data-th-pick");
          return false;
        })) return cur;
        cur = cur.parentNode;
      }
      return null;
    },
    contains(node) {
      let cur = node;
      while (cur) { if (cur === this) return true; cur = cur.parentNode; }
      return false;
    },
    getBoundingClientRect() { return { top: 12, bottom: 44, left: 1380, right: 1620, width: 240, height: 32 }; },
    get className() { return this._className; },
    set className(v) { this.classList._setFromString(v); },
    get innerHTML() { return this._html; },
    set innerHTML(v) {
      this._html = String(v || "");
      if (this.id === "td-topic-switch-list") {
        const opts = [];
        const re = /<button([^>]*)class="td-topic-item[^"]*"([^>]*)>([\s\S]*?)<\/button>/g;
        let m;
        while ((m = re.exec(this._html))) {
          const attrsStr = (m[1] || "") + " " + (m[2] || "");
          const opt = makeEl("", "BUTTON");
          opt.classList.add("td-topic-item");
          opt.parentNode = this;
          const attrRe = /([a-zA-Z0-9_-]+)="([^"]*)"/g;
          let am;
          while ((am = attrRe.exec(attrsStr))) opt.setAttribute(am[1], am[2]);
          opt.textContent = m[3].replace(/<[^>]+>/g, " ").trim();
          opts.push(opt);
        }
        this._qsaOpts = opts;
      }
    },
    get parentElement() { return this.parentNode; },
    get firstChild() { return this.children[0] || null; },
    get firstElementChild() { return this.children[0] || null; },
    get lastChild() { return this.children[this.children.length - 1] || null; },
  };
  Object.defineProperty(el, "parentNode", { value: null, writable: true, enumerable: false, configurable: true });
  Object.defineProperty(el, Symbol.for("nodejs.util.inspect.custom"), { value: () => "<DomNode " + el.tagName + (el.id ? "#" + el.id : "") + ">", enumerable: false });
  el.classList = makeClassList(el);
  return el;
}

const byId = new Map();
const getEl = (id, tag = "DIV") => {
  if (!byId.has(id)) byId.set(id, makeEl(id, tag));
  return byId.get(id);
};

// Pre-wire key elements
const tdDrawer = getEl("thread-drawer", "ASIDE");
tdDrawer.hidden = true;
const wdDrawer = getEl("worker-drawer", "ASIDE");
wdDrawer.hidden = true;
const fvPane = getEl("file-view", "ASIDE");
fvPane.hidden = true;
const tdRenameForm = getEl("td-rename-form", "FORM");
tdRenameForm.hidden = true;
const tdTopicBtn = getEl("td-topic-switch-btn", "BUTTON");
const tdTopicPop = getEl("td-topic-switch-pop", "DIV");
const tdTopicList = getEl("td-topic-switch-list", "DIV");
tdTopicPop.appendChild(tdTopicList);
const superScroller = makeEl("super-scroller", "DIV");
superScroller.appendChild(getEl("super-thread", "DIV"));
const sideEl = makeEl("side-nav", "ASIDE");
sideEl.classList.add("side");
const sideFullEl = makeEl("side-full", "DIV");
sideFullEl.classList.add("side-full");
const sideRailEl = makeEl("side-rail", "DIV");
sideRailEl.classList.add("side-rail");
sideEl.appendChild(sideFullEl);
sideEl.appendChild(sideRailEl);
const origSideQS = sideEl.querySelector.bind(sideEl);
sideEl.querySelector = (sel) => {
  if (sel === ".side-full") return sideFullEl;
  if (sel === ".side-rail") return sideRailEl;
  return origSideQS(sel);
};
const collieHeadTitle = makeEl("collie-head-title", "DIV");
const collieHeadActs = makeEl("collie-head-acts", "DIV");

const store = new Map();
const docListeners = new Map();
const doc = {
  documentElement: makeEl("html", "HTML"),
  body: makeEl("body", "BODY"),
  activeElement: null,
  hidden: false,
  visibilityState: "visible",
  title: "Collie",
  hasFocus: () => true,
  getElementById: (id) => getEl(id),
  querySelector: (sel) => {
    if (!sel || sel === "dialog[open]") return null;
    if (sel === ".side") return sideEl;
    if (sel === ".side .side-full") return sideFullEl;
    if (sel === "#v-collie .d-head .d-title") return collieHeadTitle;
    if (sel === "#v-collie .d-head-acts") return collieHeadActs;
    if (sel === "#v-collie .viewer.chatbg") return superScroller;
    if (sel.startsWith("#")) return getEl(sel.slice(1));
    return null;
  },
  querySelectorAll: () => [],
  addEventListener(t, fn) {
    if (!docListeners.has(t)) docListeners.set(t, []);
    docListeners.get(t).push(fn);
  },
  removeEventListener() {},
  dispatchEvent(ev) {
    const e = { defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, ...ev };
    for (const fn of [...(docListeners.get(e.type) || [])]) fn(e);
    return e;
  },
  createElement: (tag) => makeEl("", String(tag || "DIV").toUpperCase()),
  createDocumentFragment: () => makeEl("", "#FRAG"),
};

let mockNow = 1000;
let asyncMotion = false;
let reducedMotionMock = false;
let nextTimerId = 1;
const timers = new Map();
let nextRafId = 1;
const rafQueue = new Map();
function advanceClock(ms) {
  const target = mockNow + ms;
  while (mockNow < target) {
    const step = Math.min(16, target - mockNow);
    mockNow += step;
    for (const [id, fn] of [...rafQueue.entries()]) {
      rafQueue.delete(id);
      fn(mockNow);
    }
    for (const [id, t] of [...timers.entries()]) {
      if (t.at <= mockNow) {
        timers.delete(id);
        t.fn();
      }
    }
  }
}
const win = {
  document: doc,
  location: { hash: "#/collie", href: "http://127.0.0.1/#/collie", origin: "http://127.0.0.1", pathname: "/", search: "" },
  history: { replaceState() {}, pushState() {} },
  navigator: { userAgent: "node", language: "zh-CN", languages: ["zh-CN"] },
  localStorage: {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => { store.set(k, String(v)); },
    removeItem: (k) => { store.delete(k); },
  },
  sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  matchMedia: (q) => ({ matches: reducedMotionMock && String(q).includes("prefers-reduced-motion: reduce"), addEventListener() {}, removeEventListener() {} }),
  addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  Event: class { constructor(t) { this.type = t; } },
  CustomEvent: class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
  setTimeout: (fn, delay = 0) => {
    const id = nextTimerId++;
    if (asyncMotion) timers.set(id, { at: mockNow + Math.max(0, Number(delay) || 0), fn });
    return id;
  },
  clearTimeout: (id) => { timers.delete(id); },
  setInterval: () => 1, clearInterval() {},
  queueMicrotask,
  requestAnimationFrame: (fn) => {
    const id = nextRafId++;
    if (asyncMotion) { rafQueue.set(id, fn); return id; }
    fn(mockNow);
    return id;
  },
  cancelAnimationFrame: (id) => { rafQueue.delete(id); },
  ResizeObserver: class { observe() {} disconnect() {} },
  IntersectionObserver: class { observe() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  HTMLDialogElement: class {},
  EventSource: class { close() {} addEventListener() {} },
  CSS: { escape: (s) => String(s), supports: () => true },
  performance: { now: () => mockNow },
  innerWidth: 1920,
  innerHeight: 1080,
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  fetch: async () => ({ ok: true, status: 200, headers: { get: () => "application/json" }, json: async () => ({ ok: true }), text: async () => '{"ok":true}' }),
};
win.window = win;
win.globalThis = win;
win.self = win;

const ctx = vm.createContext(win);
vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });
vm.runInContext(cacheSrc, ctx, { filename: "web/cache.js" });

const marker = "  boot();\n})();";
const hook = [
  "  globalThis.__N = {",
  "    setView: (v) => { view = v; },",
  "    setSup: (s) => { sup = normSup(s); },",
  "    setSideCollapsed: (c, opts) => setSideCollapsed(c, opts),",
  "    setSidePanePref: (p) => { sidePanePref = p; },",
  "    getSidePanePref: () => sidePanePref,",
  "    getDrawerLeftSlot: () => drawerLeftSlot,",
  "    setDrawerLeftSlot: (v) => setDrawerLeftSlot(v),",
  "    syncNotebookVisibility: (opts) => syncNotebookVisibility(opts),",
  "    renderCollieThreadsMenu: () => renderCollieThreadsMenu(),",
  "    openThreadDrawer: (r, a, f, o) => openThreadDrawer(r, a, f, o),",
  "    closeThreadDrawer: (o) => closeThreadDrawer(o),",
  "    showFilePane: (o) => showFilePane(o),",
  "    closeFilePane: (o) => closeFilePane(o),",
  "    openWorkerDrawer: (o) => openWorkerDrawer(o),",
  "    closeWorkerDrawer: (o) => closeWorkerDrawer(o),",
  "    setThreadWide: (w) => setThreadWide(w),",
  "    getNotesOpen: () => notesOpen,",
  "    getSideCollapsed: () => sideCollapsed,",
  "    getSidebarAutoCollapsedByNotes: () => sidebarAutoCollapsedByNotes,",
  "    getActiveThreadRoot: () => activeThreadRoot,",
  "    isLayoutGliding: () => isLayoutGliding(),",
  "  };",
  "})();",
].join("\n");
assert.ok(appSrc.includes(marker), "expected boot marker in web/app.js");
vm.runInContext(appSrc.replace(marker, hook), ctx, { filename: "web/app.js" });
vm.runInContext(threadSrc, ctx, { filename: "web/app-thread.js" });

const N = ctx.__N;
ctx.window.CollieI18n.setLang("zh");
N.setView("collie");

// Seed 15 active topics + 3 historical topics
const nowMs = Date.now();
const isoAgo = (min) => new Date(nowMs - min * 60000).toISOString();
const entries = [];
const topics = [];
for (let i = 1; i <= 15; i++) {
  const rId = "e" + (i * 10);
  const mId = "e" + (i * 10 + 1);
  const lId = "e" + (i * 10 + 2);
  const name = i % 2 === 0 ? ("API Perf Sprint " + i) : ("小本本话题 " + i);
  entries.push(
    { id: rId, role: "user", text: "启动 " + name, at: isoAgo(i + 2), topic: name },
    { id: mId, role: "collie", text: "正在推进 " + name, at: isoAgo(i + 1), re: { entry: rId }, topic: name },
    { id: lId, role: "user", text: "确认继续 " + name, at: isoAgo(i), re: { entry: mId }, topic: name },
  );
  topics.push({ root_id: rId, latest_id: lId, latest_role: "user", latest_at: isoAgo(i), total_count: 3, reply_count: 2, topic: name, title: name, entry_ids: [rId, mId, lId] });
}
for (let j = 1; j <= 3; j++) {
  const rId = "h" + j;
  const lId = "hl" + j;
  topics.push({ root_id: rId, latest_id: lId, latest_role: "collie", latest_at: isoAgo(300 + j), total_count: 3, reply_count: 2, topic: "历史话题 " + j, title: "历史话题 " + j, entry_ids: [rId, lId] });
}
N.setSup({ router: { status: "idle", alive: true }, entries, topics, workers: [], pending: [] });
N.syncNotebookVisibility({ immediate: true });
N.renderCollieThreadsMenu();

// 1) Original active-topic list layout restored (no .np-th-active-scroll; +N fold pill preserved)
assert.equal(getEl("np-threads-cnt").textContent, "15", "badge counts 15 active topics");
assert.equal(getEl("np-threads-more").hidden, false, "compact active topics keeps original +N fold pill");
assert.equal(getEl("np-threads-more").textContent, "+12", "compact +N pill matches 3 primary + 12 folded");
const listHtml = getEl("collie-threads-list").innerHTML;
assert.ok(!listHtml.includes("np-th-active-scroll"), "must not wrap active topics in removed height-capped .np-th-active-scroll");
assert.ok(listHtml.includes("np-fold-more") && listHtml.includes("小本本话题 15"), "overflow active topics live in original .np-fold-more");
assert.ok(listHtml.includes("np-th-inactive-fold") && listHtml.includes('<span class="np-sub">3</span>'), "3 historical topics render in original .np-th-inactive-fold");

// 2) All 4 core chains across BOTH 1920px and 1440px:
//    ① Default state (no right drawer): Notebook sits on RIGHT (!notes-left) & NEVER auto-collapses sidebar!
//    ② Open right drawer: Notebook moves LEFT (notes-left) & auto-collapses expanded sidebar to 54px rail (without persisting); closed Notebook stays closed without collapsing sidebar!
//    ③ Manual expand sidebar while right drawer open: left-slot mutual exclusion auto-closes Notebook; top-bar toggle reopens left Notebook & collapses sidebar; × closes Notebook & restores sidebar!
//    ④ Close right drawer: Notebook returns RIGHT (!notes-left) & auto-restores expanded sidebar (manually collapsed sidebar stays collapsed)!
for (const vw of [1920, 1440]) {
  win.innerWidth = vw;
  store.delete("collie.sideCollapsed");
  store.delete("collie.drawerLeftSlot");
  N.setDrawerLeftSlot("notes");
  N.closeThreadDrawer({ immediate: true });
  N.setSideCollapsed(false, { immediate: true, skipPersist: true });
  N.setSidePanePref("threads");
  N.syncNotebookVisibility({ immediate: true });

  // Chain ①: Default state — Notebook on RIGHT, sidebar stays EXPANDED, toggling sidebar never closes right Notebook or mutates drawerLeftSlot
  assert.equal(N.getNotesOpen(), true, vw + "px default state opens Notebook");
  assert.equal(getEl("v-collie").classList.contains("has-notes"), true, vw + "px default #v-collie has .has-notes");
  assert.equal(getEl("v-collie").classList.contains("notes-left"), false, vw + "px default state keeps Notebook on RIGHT (!notes-left)");
  assert.equal(N.getSideCollapsed(), false, vw + "px default state NEVER auto-collapses left sidebar");
  assert.equal(getEl("app").classList.contains("side-collapsed"), false, vw + "px default #app does not have .side-collapsed");
  assert.equal(N.getSidebarAutoCollapsedByNotes(), false, vw + "px default state keeps sidebarAutoCollapsedByNotes=false");
  assert.equal(N.getDrawerLeftSlot(), "notes", vw + "px default drawerLeftSlot is notes");
  // Manually collapsing then expanding sidebar in default state keeps right-docked Notebook open & leaves drawerLeftSlot untouched
  N.setSideCollapsed(true, { immediate: true });
  assert.equal(N.getNotesOpen(), true, vw + "px collapsing sidebar in default state keeps right Notebook open");
  assert.equal(N.getDrawerLeftSlot(), "notes", vw + "px normal-state collapse must not mutate drawerLeftSlot");
  N.setSideCollapsed(false, { immediate: true });
  assert.equal(N.getNotesOpen(), true, vw + "px expanding sidebar in default state keeps right Notebook open");
  assert.equal(N.getDrawerLeftSlot(), "notes", vw + "px normal-state expand must not mutate drawerLeftSlot");
  store.delete("collie.sideCollapsed");

  // Chain ②: Open right drawer with Notebook open -> moves LEFT + auto-collapses expanded sidebar (no persist)
  N.openThreadDrawer("e10", "e11", "e11", { immediate: true });
  assert.equal(N.getActiveThreadRoot(), "e10", vw + "px opened topic drawer e10");
  assert.equal(N.getNotesOpen(), true, vw + "px Notebook stays open in 3-col coexistence");
  assert.equal(getEl("v-collie").classList.contains("notes-left"), true, vw + "px opening right drawer moves Notebook to LEFT (.notes-left)");
  assert.equal(N.getSideCollapsed(), true, vw + "px opening right drawer auto-collapses expanded sidebar to 54px rail");
  assert.equal(getEl("app").classList.contains("side-collapsed"), true, vw + "px #app gains .side-collapsed");
  assert.equal(N.getSidebarAutoCollapsedByNotes(), true, vw + "px records sidebarAutoCollapsedByNotes=true");
  assert.equal(store.get("collie.sideCollapsed"), undefined, vw + "px must NOT overwrite persisted sideCollapsed preference");
  assert.equal(getEl("td-return").hidden, true, vw + "px coexisting left Notebook suppresses redundant ← 小本本");

  // Widening drawer never hides Notebook (600px gate removed)
  N.setThreadWide(true);
  assert.equal(N.getNotesOpen(), true, vw + "px widened drawer still keeps left Notebook open");
  N.setThreadWide(false);

  // 1-step topic switch from left Notebook
  const pick2 = makeEl("pick2", "BUTTON");
  pick2.setAttribute("data-th-pick", "e20");
  pick2.setAttribute("data-th-latest", "e21");
  pick2.setAttribute("data-th-focus", "e21");
  getEl("collie-threads-list").dispatchEvent({ type: "click", target: pick2 });
  assert.equal(N.getActiveThreadRoot(), "e20", vw + "px 1-step click in left Notebook switches drawer directly");
  assert.equal(N.getNotesOpen(), true, vw + "px left Notebook stays open after 1-step switch");
  assert.equal(getEl("v-collie").classList.contains("notes-left"), true, vw + "px left Notebook stays in left slot after switch");

  // Chain ④a: Close right drawer -> Notebook returns RIGHT + auto-restores expanded sidebar!
  N.closeThreadDrawer({ immediate: true });
  assert.equal(N.getActiveThreadRoot(), null, vw + "px closed right drawer");
  assert.equal(N.getNotesOpen(), true, vw + "px Notebook remains open after closing drawer");
  assert.equal(getEl("v-collie").classList.contains("notes-left"), false, vw + "px closing drawer moves Notebook back to RIGHT (!notes-left)");
  assert.equal(N.getSideCollapsed(), false, vw + "px closing drawer auto-restores expanded sidebar");
  assert.equal(getEl("app").classList.contains("side-collapsed"), false);
  assert.equal(N.getSidebarAutoCollapsedByNotes(), false, vw + "px closing drawer resets sidebarAutoCollapsedByNotes=false");

  // Chain ④b: Manually collapsed sidebar is respected across drawer open & close!
  N.setSideCollapsed(true, { immediate: true });
  assert.equal(store.get("collie.sideCollapsed"), "true", vw + "px manual collapse persists");
  N.openThreadDrawer("e10", "e11", "e11", { immediate: true });
  assert.equal(getEl("v-collie").classList.contains("notes-left"), true);
  assert.equal(N.getSidebarAutoCollapsedByNotes(), false, vw + "px already-collapsed sidebar must NOT set auto flag");
  N.closeThreadDrawer({ immediate: true });
  assert.equal(getEl("v-collie").classList.contains("notes-left"), false, vw + "px Notebook returns RIGHT on close");
  assert.equal(N.getSideCollapsed(), true, vw + "px closing drawer keeps manually collapsed sidebar collapsed");

  // Chain ②b: When Notebook is already CLOSED (sidePanePref === "none"), opening right drawer does NOT open Notebook or collapse sidebar!
  store.delete("collie.sideCollapsed");
  N.setSideCollapsed(false, { immediate: true, skipPersist: true });
  N.setSidePanePref("none");
  N.syncNotebookVisibility({ immediate: true });
  assert.equal(N.getNotesOpen(), false);
  N.openThreadDrawer("e20", "e21", "e21", { immediate: true });
  assert.equal(N.getNotesOpen(), false, vw + "px closed Notebook stays closed when right drawer opens");
  assert.equal(N.getSideCollapsed(), false, vw + "px opening right drawer with closed Notebook keeps sidebar expanded");
  assert.equal(N.getSidebarAutoCollapsedByNotes(), false);

  // Chain ③a: While drawer open & Notebook closed & sidebar expanded, clicking top-bar #open-notes-btn opens left Notebook & auto-collapses sidebar (keeping drawer open)
  getEl("open-notes-btn").dispatchEvent({ type: "click" });
  assert.equal(N.getActiveThreadRoot(), "e20", vw + "px right drawer stays open when opening Notebook from top bar");
  assert.equal(N.getNotesOpen(), true, vw + "px Notebook opens on LEFT");
  assert.equal(getEl("v-collie").classList.contains("notes-left"), true);
  assert.equal(N.getSideCollapsed(), true, vw + "px opening left Notebook while drawer open auto-collapses sidebar");
  assert.equal(N.getSidebarAutoCollapsedByNotes(), true);

  // Chain ③b: Clicking #np-close while drawer open closes Notebook & auto-restores sidebar (keeping drawer open)
  getEl("np-close").dispatchEvent({ type: "click" });
  assert.equal(N.getNotesOpen(), false, vw + "px #np-close hides left Notebook");
  assert.equal(N.getSidebarAutoCollapsedByNotes(), false, vw + "px #np-close clears auto flag");
  assert.equal(N.getSideCollapsed(), false, vw + "px #np-close auto-restores expanded sidebar");
  assert.equal(N.getActiveThreadRoot(), "e20", vw + "px right drawer stays open after #np-close");

  // Chain ③c: Re-open left Notebook, then manually expand sidebar -> hides left Notebook, persists drawerLeftSlot="sidebar", preserves sidePanePref!
  getEl("open-notes-btn").dispatchEvent({ type: "click" });
  assert.equal(N.getNotesOpen(), true);
  assert.equal(N.getSideCollapsed(), true);
  assert.equal(N.getSidebarAutoCollapsedByNotes(), true);
  assert.equal(N.getDrawerLeftSlot(), "notes");
  N.setSideCollapsed(false, { immediate: true });
  assert.equal(N.getSideCollapsed(), false, vw + "px sidebar expands to 300px");
  assert.equal(N.getNotesOpen(), false, vw + "px manually expanding sidebar hides left Notebook (NEVER 4 columns!)");
  assert.equal(getEl("notes-pane").classList.contains("is-hidden"), true);
  assert.equal(getEl("v-collie").classList.contains("notes-left"), false, vw + "px hiding left Notebook clears .notes-left");
  assert.equal(N.getSidebarAutoCollapsedByNotes(), false, vw + "px manual expand clears auto flag");
  assert.equal(N.getDrawerLeftSlot(), "sidebar", vw + "px manual expand during drawer persists drawerLeftSlot=sidebar");
  assert.equal(store.get("collie.drawerLeftSlot"), '"sidebar"', vw + "px localStorage persists collie.drawerLeftSlot=sidebar");
  assert.equal(N.getSidePanePref(), "threads", vw + "px manual expand during drawer MUST NOT corrupt normal sidePanePref");
  assert.equal(N.getActiveThreadRoot(), "e20", vw + "px right Topic Drawer stays open for header dropdown switching");

  // Chain ③d (Req 1): Close & re-open right drawer -> Notebook returns RIGHT on close, then reopening obeys drawerLeftSlot="sidebar" (NO auto-collapse)!
  N.closeThreadDrawer({ immediate: true });
  assert.equal(N.getNotesOpen(), true, vw + "px closing drawer restores right-docked Notebook because sidePanePref was preserved");
  assert.equal(getEl("v-collie").classList.contains("notes-left"), false, vw + "px restored Notebook sits on RIGHT");
  assert.equal(N.getSideCollapsed(), false, vw + "px sidebar remains expanded after closing drawer");
  N.openThreadDrawer("e20", "e21", "e21", { immediate: true });
  assert.equal(N.getSideCollapsed(), false, vw + "px reopening drawer respects drawerLeftSlot=sidebar and does NOT auto-collapse sidebar");
  assert.equal(N.getSidebarAutoCollapsedByNotes(), false, vw + "px reopening drawer with sidebar pref keeps auto-collapse flag false");
  assert.equal(N.getNotesOpen(), false, vw + "px reopening drawer with sidebar pref hides Notebook while drawer is open");
  assert.equal(N.getSidePanePref(), "threads", vw + "px sidePanePref still preserved across drawer reopen");

  // Chain ③e (Req 2): While drawer open & sidebar expanded & sidePanePref!=="none", manually collapsing sidebar immediately recalls left Notebook & switches drawerLeftSlot back to "notes"!
  N.setSideCollapsed(true, { immediate: true });
  assert.equal(N.getSideCollapsed(), true, vw + "px manual collapse collapses sidebar to 54px rail");
  assert.equal(N.getSidebarAutoCollapsedByNotes(), false, vw + "px manual collapse does not set auto-collapse flag");
  assert.equal(N.getNotesOpen(), true, vw + "px manual sidebar collapse during drawer IMMEDIATELY recalls left Notebook");
  assert.equal(getEl("notes-pane").classList.contains("is-hidden"), false);
  assert.equal(getEl("v-collie").classList.contains("has-notes"), true);
  assert.equal(getEl("v-collie").classList.contains("notes-left"), true, vw + "px recalled Notebook docks in LEFT slot");
  assert.equal(N.getDrawerLeftSlot(), "notes", vw + "px manual collapse switches drawerLeftSlot back to notes");
  assert.equal(store.get("collie.drawerLeftSlot"), '"notes"', vw + "px localStorage persists collie.drawerLeftSlot=notes");
  // Closing drawer after manual collapse keeps sidebar collapsed & returns Notebook to RIGHT
  N.closeThreadDrawer({ immediate: true });
  assert.equal(N.getNotesOpen(), true, vw + "px Notebook stays open on RIGHT after drawer close");
  assert.equal(getEl("v-collie").classList.contains("notes-left"), false, vw + "px Notebook returns RIGHT after drawer close");
  assert.equal(N.getSideCollapsed(), true, vw + "px closing drawer respects manual sidebar collapse");
  // Re-expand sidebar in normal state, then reopen drawer -> drawerLeftSlot="notes" now auto-collapses sidebar again!
  N.setSideCollapsed(false, { immediate: true });
  N.openThreadDrawer("e20", "e21", "e21", { immediate: true });
  assert.equal(N.getNotesOpen(), true, vw + "px reopening drawer after pref reset to notes opens left Notebook");
  assert.equal(getEl("v-collie").classList.contains("notes-left"), true);
  assert.equal(N.getSideCollapsed(), true, vw + "px reopening drawer with notes pref auto-collapses expanded sidebar");
  assert.equal(N.getSidebarAutoCollapsedByNotes(), true);
  N.closeThreadDrawer({ immediate: true });
  assert.equal(N.getSideCollapsed(), false, vw + "px closing drawer auto-restores auto-collapsed sidebar");

  // Chain ③f (Req 2 edge): When sidePanePref==="none", manual collapse during drawer MUST NOT recall closed Notebook
  N.setSidePanePref("none");
  N.syncNotebookVisibility({ immediate: true });
  N.openThreadDrawer("e20", "e21", "e21", { immediate: true });
  N.setSideCollapsed(true, { immediate: true });
  assert.equal(N.getNotesOpen(), false, vw + "px manual collapse with sidePanePref=none must NOT reopen closed Notebook");
  N.setSideCollapsed(false, { immediate: true, skipPersist: true });
  N.closeThreadDrawer({ immediate: true });
  // Restore drawer e20 open with sidebar expanded for topic dropdown suite below
  N.setSidePanePref("threads");
  N.setDrawerLeftSlot("sidebar");
  N.syncNotebookVisibility({ immediate: true });
  N.openThreadDrawer("e20", "e21", "e21", { immediate: true });
}

// 2b) Req 3: Animated choreographed transitions (Right->Left, Left->Right, rapid reversal, sidebar expand/collapse, reduced motion) leave ZERO dirty classes!
{
  const SLOT_CLASSES = ["is-slot-exit-right", "is-slot-exit-left", "is-slot-enter-left", "is-slot-enter-right", "is-slot-delayed"];
  const assertCleanMotion = (label) => {
    const np = getEl("notes-pane");
    for (const cls of SLOT_CLASSES) {
      assert.equal(np.classList.contains(cls), false, label + ": no dirty " + cls);
    }
    assert.equal(np.style.getPropertyValue("--np-exit-dx"), "", label + ": --np-exit-dx cleared");
    assert.equal(getEl("v-collie").style.getPropertyValue("--notes-stage-pr"), "", label + ": --notes-stage-pr cleared");
    assert.equal(sideEl.classList.contains("is-side-closing"), false, label + ": .side.is-side-closing cleared");
    assert.equal(getEl("app").classList.contains("is-side-opening"), false, label + ": #app.is-side-opening cleared");
    assert.equal(getEl("app").classList.contains("is-side-closing"), false, label + ": #app.is-side-closing cleared");
    assert.equal(N.isLayoutGliding(), false, label + ": glide settled");
  };

  win.innerWidth = 1920;
  N.closeThreadDrawer({ immediate: true });
  N.setSideCollapsed(false, { immediate: true, skipPersist: true });
  N.setSidePanePref("threads");
  N.setDrawerLeftSlot("notes");
  N.syncNotebookVisibility({ immediate: true });
  assertCleanMotion("baseline");

  asyncMotion = true;
  // Open drawer (Right -> Left): exit-right + synchronized .side.is-side-closing -> enter-left -> clean
  N.openThreadDrawer("e10", "e11", "e11");
  assert.equal(getEl("v-collie").classList.contains("notes-left"), true, "animated open toggles .notes-left synchronously");
  assert.equal(getEl("notes-pane").classList.contains("is-slot-exit-right"), true, "animated open begins smooth exit on right");
  assert.equal(sideEl.classList.contains("is-side-closing"), true, "animated open glides left sidebar synchronously");
  advanceClock(120);
  assert.equal(getEl("notes-pane").classList.contains("is-slot-exit-right"), false, "exit-right completes before enter-left");
  assert.equal(getEl("notes-pane").classList.contains("is-slot-enter-left"), true, "enter-left runs smoothly on target edge");
  advanceClock(400);
  assertCleanMotion("after animated open");

  // Close drawer (Left -> Right): exit-left with --np-exit-dx + #app.is-side-opening -> enter-right -> clean
  N.closeThreadDrawer();
  assert.equal(getEl("v-collie").classList.contains("notes-left"), false, "animated close clears .notes-left synchronously");
  assert.equal(getEl("notes-pane").classList.contains("is-slot-exit-left"), true, "animated close begins smooth exit on left");
  assert.ok(parseInt(getEl("notes-pane").style.getPropertyValue("--np-exit-dx"), 10) < 0, "animated close anchors exit-left at old viewport X");
  assert.equal(getEl("app").classList.contains("is-side-opening"), true, "animated close glides left sidebar back open");
  advanceClock(120);
  assert.equal(getEl("notes-pane").classList.contains("is-slot-exit-left"), false);
  assert.equal(getEl("notes-pane").classList.contains("is-slot-enter-right"), true, "enter-right glides smoothly back onto right edge");
  advanceClock(400);
  assertCleanMotion("after animated close");

  // Rapid reversal mid-exit (open then close after 40ms): skips opposite exit, enters right directly, settles clean
  N.openThreadDrawer("e10", "e11", "e11");
  assert.equal(getEl("notes-pane").classList.contains("is-slot-exit-right"), true);
  advanceClock(40);
  N.closeThreadDrawer();
  assert.equal(getEl("notes-pane").classList.contains("is-slot-exit-left"), false, "rapid reversal skips left exit");
  assert.equal(getEl("notes-pane").classList.contains("is-slot-enter-right"), true, "rapid reversal fades right back in on right");
  advanceClock(450);
  assertCleanMotion("after rapid reversal");

  // Animated manual expand & manual collapse while drawer open -> both settle cleanly
  N.openThreadDrawer("e10", "e11", "e11");
  advanceClock(500);
  assertCleanMotion("ready for sidebar expand");
  N.setSideCollapsed(false);
  assert.equal(getEl("notes-pane").classList.contains("is-slot-exit-left"), true, "animated manual expand fades left Notebook out in place");
  advanceClock(450);
  assertCleanMotion("after animated manual expand");
  assert.equal(N.getNotesOpen(), false);
  assert.equal(N.getDrawerLeftSlot(), "sidebar");

  N.setSideCollapsed(true);
  assert.equal(N.getNotesOpen(), true, "animated manual collapse recalls left Notebook immediately");
  assert.equal(getEl("notes-pane").classList.contains("is-slot-enter-left"), true, "recalled left Notebook plays delayed enter-left");
  assert.equal(getEl("notes-pane").classList.contains("is-slot-delayed"), true);
  advanceClock(500);
  assertCleanMotion("after animated manual collapse recall");
  assert.equal(N.getDrawerLeftSlot(), "notes");

  // prefers-reduced-motion: reduce -> zero slot animation classes
  N.closeThreadDrawer({ immediate: true });
  N.setSideCollapsed(false, { immediate: true, skipPersist: true });
  reducedMotionMock = true;
  N.openThreadDrawer("e10", "e11", "e11");
  assertCleanMotion("reduced-motion open");
  N.closeThreadDrawer();
  assertCleanMotion("reduced-motion close");
  reducedMotionMock = false;
  asyncMotion = false;

  // Restore main ctx drawer e20 for dropdown tests below
  N.setDrawerLeftSlot("sidebar");
  N.setSideCollapsed(false, { immediate: true, skipPersist: true });
  N.openThreadDrawer("e20", "e21", "e21", { immediate: true });
}

// 3) Topic Drawer top-bar minimalist header dropdown switcher (desktop sidebar-open & mobile 390px)
win.innerWidth = 1920;
tdTopicBtn.dispatchEvent({ type: "click" });
assert.equal(tdTopicBtn.getAttribute("aria-expanded"), "true", "clicking drawer title trigger opens topic switcher dropdown");
assert.equal(tdTopicPop.matches(":popover-open"), true, "dropdown opens in top-layer popover");
assert.ok(tdTopicList.innerHTML.includes('role="option"'), "dropdown renders listbox options");
assert.ok(tdTopicList.innerHTML.includes('data-td-switch-root="e20"') && tdTopicList.innerHTML.includes('aria-selected="true"'), "current topic e20 marked aria-selected=true");
assert.ok(tdTopicList.innerHTML.includes('data-td-switch-root="e30"'), "other active topics listed in dropdown");
assert.ok(tdTopicList.innerHTML.includes('data-td-switch-root="h1"'), "historical topics listed below divider");

// Click option e30 -> switches drawer in 1 step & closes dropdown
const opt30 = tdTopicList.querySelectorAll(".td-topic-item").find((o) => o.getAttribute("data-td-switch-root") === "e30");
assert.ok(opt30, "option node for e30 exists");
tdTopicList.dispatchEvent({ type: "click", target: opt30 });
assert.equal(N.getActiveThreadRoot(), "e30", "clicking dropdown item switches right drawer to e30 in 1 step");
assert.equal(tdTopicPop.matches(":popover-open"), false, "dropdown closes after selecting topic");
assert.equal(tdTopicBtn.getAttribute("aria-expanded"), "false");

// Keyboard ArrowDown opens & focuses selected item; ArrowDown moves to next; Escape closes ONLY dropdown
tdTopicBtn.dispatchEvent({ type: "keydown", key: "ArrowDown" });
assert.equal(tdTopicPop.matches(":popover-open"), true, "ArrowDown on trigger opens dropdown");
assert.equal(doc.activeElement?.getAttribute?.("data-td-switch-root"), "e30", "ArrowDown focuses selected option e30");
tdTopicPop.dispatchEvent({ type: "keydown", key: "ArrowDown" });
assert.notEqual(doc.activeElement?.getAttribute?.("data-td-switch-root"), "e30", "ArrowDown moves focus to next option");
mockNow += 500;
doc.dispatchEvent({ type: "keydown", key: "Escape" });
assert.equal(tdTopicPop.matches(":popover-open"), false, "Escape closes dropdown");
assert.equal(N.getActiveThreadRoot(), "e30", "Escape while dropdown open MUST keep topic drawer open");

// Fallback mode (no native showPopover): outside pointerdown closes dropdown cleanly
const savedShowPop = tdTopicPop.showPopover;
const savedHidePop = tdTopicPop.hidePopover;
delete tdTopicPop.showPopover;
delete tdTopicPop.hidePopover;
tdTopicBtn.dispatchEvent({ type: "click" });
assert.equal(tdTopicPop.classList.contains("is-open"), true, "fallback mode opens dropdown via .is-open");
doc.dispatchEvent({ type: "pointerdown", target: getEl("super-thread") });
assert.equal(tdTopicPop.classList.contains("is-open"), false, "outside pointerdown closes fallback dropdown");
tdTopicPop.showPopover = savedShowPop;
tdTopicPop.hidePopover = savedHidePop;

// Entering rename via #td-rename-btn closes open dropdown cleanly
tdTopicBtn.dispatchEvent({ type: "click" });
assert.equal(tdTopicPop.matches(":popover-open"), true);
getEl("td-rename-btn").dispatchEvent({ type: "click" });
assert.equal(tdTopicPop.matches(":popover-open"), false, "starting inline rename closes open topic dropdown");
assert.equal(tdRenameForm.hidden, false, "inline rename form opens cleanly");
doc.dispatchEvent({ type: "keydown", key: "Escape" });

// 4) Narrow mobile (390px): dropdown switches topics seamlessly with Notebook hidden
win.innerWidth = 390;
N.syncNotebookVisibility({ immediate: true });
assert.equal(N.getNotesOpen(), false, "390px mobile hides Notebook when drawer open");
tdTopicBtn.dispatchEvent({ type: "click" });
assert.equal(tdTopicPop.matches(":popover-open"), true, "390px mobile opens top-bar topic dropdown");
const opt40 = tdTopicList.querySelectorAll(".td-topic-item").find((o) => o.getAttribute("data-td-switch-root") === "e40");
tdTopicList.dispatchEvent({ type: "click", target: opt40 });
assert.equal(N.getActiveThreadRoot(), "e40", "390px mobile dropdown switches drawer to e40 in 1 step");

// 5) Cold-reload persistence check: fresh VM seeded with collie.drawerLeftSlot="sidebar" keeps sidebar expanded on drawer open
{
  win.innerWidth = 1920;
  N.closeThreadDrawer({ immediate: true });
  getEl("app").classList.remove("side-collapsed", "has-thread", "has-drawer");
  const coldStore = new Map([["collie.drawerLeftSlot", '"sidebar"'], ["collie.sidePane", '"threads"']]);
  const coldWin = { ...win, localStorage: { getItem: (k) => (coldStore.has(k) ? coldStore.get(k) : null), setItem: (k, v) => coldStore.set(k, String(v)), removeItem: (k) => coldStore.delete(k) } };
  coldWin.window = coldWin; coldWin.globalThis = coldWin; coldWin.self = coldWin;
  const coldCtx = vm.createContext(coldWin);
  vm.runInContext(i18nSrc, coldCtx, { filename: "web/i18n.js" });
  vm.runInContext(cacheSrc, coldCtx, { filename: "web/cache.js" });
  vm.runInContext(appSrc.replace(marker, hook), coldCtx, { filename: "web/app.js" });
  vm.runInContext(threadSrc, coldCtx, { filename: "web/app-thread.js" });
  const CN = coldCtx.__N;
  CN.setView("collie");
  CN.setSup({ router: { status: "idle", alive: true }, entries, topics, workers: [], pending: [] });
  CN.syncNotebookVisibility({ immediate: true });
  assert.equal(CN.getDrawerLeftSlot(), "sidebar", "cold boot reads persisted drawerLeftSlot=sidebar");
  assert.equal(CN.getNotesOpen(), true, "cold boot keeps right Notebook open in normal state");
  CN.openThreadDrawer("e10", "e11", "e11", { immediate: true });
  assert.equal(CN.getSideCollapsed(), false, "cold boot respects persisted sidebar pref on first drawer open");
  assert.equal(CN.getNotesOpen(), false, "cold boot hides Notebook during drawer when sidebar pref is persisted");
  assert.equal(CN.getSidePanePref(), "threads", "cold boot preserves sidePanePref");
}

// 6) File drawer across route leave + File/Worker !opts.immediate guards
{
  win.innerWidth = 1920;
  asyncMotion = false;
  reducedMotionMock = false;
  store.delete("collie.sideCollapsed");
  store.delete("collie.drawerLeftSlot");
  N.closeThreadDrawer({ immediate: true });
  N.closeWorkerDrawer({ immediate: true });
  N.closeFilePane({ immediate: true });
  N.setView("collie");
  N.setDrawerLeftSlot("notes");
  N.setSideCollapsed(false, { immediate: true, skipPersist: true });
  N.setSidePanePref("threads");
  N.syncNotebookVisibility({ immediate: true });

  // 6a) Open File drawer in collie view -> left-docks Notebook & auto-collapses sidebar
  N.showFilePane({ immediate: true });
  assert.equal(getEl("app").classList.contains("has-file"), true, "File drawer opened");
  assert.equal(N.getNotesOpen(), true, "Notebook stays open on left with File drawer");
  assert.equal(getEl("v-collie").classList.contains("notes-left"), true, "Notebook docked left with File drawer");
  assert.equal(N.getSideCollapsed(), true, "opening File drawer auto-collapses sidebar");
  assert.equal(N.getSidebarAutoCollapsedByNotes(), true, "records sidebarAutoCollapsedByNotes=true");

  // Switch away from collie view (e.g. #/auto) while File drawer stays open on desktop:
  // sidebar MUST auto-restore (not remain stuck collapsed), #v-collie keeps parked DOM frozen
  // per v0.3.5 Item 11, and manual expand/collapse MUST NOT overwrite drawerLeftSlot!
  N.setView("auto");
  N.syncNotebookVisibility({ immediate: true });
  assert.equal(getEl("app").classList.contains("has-file"), true, "File drawer remains open across desktop route switch");
  assert.equal(N.getNotesOpen(), false, "Notebook closes outside collie view");
  assert.equal(getEl("v-collie").classList.contains("has-notes"), true, "parked #v-collie keeps .has-notes frozen (v0.3.5 Item 11)");
  assert.equal(getEl("notes-pane").classList.contains("is-hidden"), false, "parked #notes-pane stays frozen in-place (v0.3.5 Item 11)");
  assert.equal(doc.body.classList.contains("collie-has-notes"), false, "body drops collie-has-notes outside collie view");
  assert.equal(N.getSidebarAutoCollapsedByNotes(), false, "leaving collie view clears auto-collapse flag even with File drawer open");
  assert.equal(N.getSideCollapsed(), false, "leaving collie view with File drawer open restores expanded sidebar");
  assert.equal(getEl("app").classList.contains("side-collapsed"), false, "#app drops .side-collapsed outside collie view");

  // Manually collapsing & re-expanding sidebar outside collie view while File drawer is open MUST NOT mutate drawerLeftSlot!
  N.setSideCollapsed(true, { immediate: true });
  N.setSideCollapsed(false, { immediate: true });
  assert.equal(N.getDrawerLeftSlot(), "notes", "manual sidebar expand outside collie view preserves drawerLeftSlot=notes");
  assert.notEqual(store.get("collie.drawerLeftSlot"), '"sidebar"', "localStorage.drawerLeftSlot is NOT overwritten outside collie view");
  store.delete("collie.sideCollapsed");

  // Returning to collie view while File drawer is still open re-docks Notebook on left & re-auto-collapses sidebar
  N.setView("collie");
  N.syncNotebookVisibility({ immediate: true });
  assert.equal(N.getNotesOpen(), true, "returning to collie view with File drawer open restores left Notebook");
  assert.equal(getEl("v-collie").classList.contains("notes-left"), true, "restored Notebook docks on left");
  assert.equal(N.getSideCollapsed(), true, "returning to collie view re-auto-collapses sidebar");
  assert.equal(N.getSidebarAutoCollapsedByNotes(), true);
  N.closeFilePane({ immediate: true });
  assert.equal(N.getSideCollapsed(), false, "closing File drawer auto-restores sidebar");
  assert.equal(getEl("v-collie").classList.contains("notes-left"), false, "closing File drawer returns Notebook to right");

  // 6b) File & Worker drawers obey opts.immediate (zero desktop glide/stage/deferShift & zero mobile sheet/swap/willChange)
  asyncMotion = true;
  N.showFilePane({ immediate: true });
  assert.equal(N.isLayoutGliding(), false, "desktop showFilePane({ immediate: true }) must not start layout glide");
  assert.equal(getEl("app").classList.contains("is-drawer-opening"), false, "immediate File open must not leave is-drawer-opening");
  assert.equal(sideEl.classList.contains("is-side-closing"), false, "immediate File open must not animate sidebar");
  assert.equal(fvPane.classList.contains("is-entering"), false, "immediate File open must not play sd-enter");
  assert.equal(getEl("v-collie").classList.contains("is-collie-gliding"), false, "immediate File open settles shift without deferShift leak");
  N.closeFilePane({ immediate: true });

  N.openWorkerDrawer({ worker: "wk-imm", immediate: true });
  assert.equal(N.isLayoutGliding(), false, "desktop openWorkerDrawer({ immediate: true }) must not start layout glide");
  assert.equal(getEl("app").classList.contains("is-drawer-opening"), false, "immediate Worker open must not pre-stage is-drawer-opening");
  assert.equal(sideEl.classList.contains("is-side-closing"), false, "immediate Worker open must not animate sidebar");
  assert.equal(wdDrawer.classList.contains("is-entering"), false, "immediate Worker open must not play sd-enter");
  assert.equal(getEl("v-collie").classList.contains("is-collie-gliding"), false, "immediate Worker open settles shift without deferShift leak");
  N.closeWorkerDrawer({ immediate: true });

  win.innerWidth = 390;
  N.syncNotebookVisibility({ immediate: true });
  fvPane.style.willChange = "";
  N.showFilePane({ immediate: true, returnTo: { kind: "notes", tab: "threads" } });
  assert.equal(fvPane.classList.contains("is-sheet-opening"), false, "mobile immediate File open skips sheet-opening");
  assert.equal(fvPane.classList.contains("is-drill-in"), false, "mobile immediate File open skips mobileSwap drill-in");
  assert.equal(fvPane.style.willChange || "", "", "mobile immediate File open does not promote will-change");
  N.closeFilePane({ immediate: true });

  wdDrawer.style.willChange = "";
  N.openWorkerDrawer({ worker: "wk-imm-m", immediate: true, returnTo: { kind: "notes", tab: "threads" } });
  assert.equal(wdDrawer.classList.contains("is-sheet-opening"), false, "mobile immediate Worker open skips sheet-opening");
  assert.equal(wdDrawer.classList.contains("is-drill-in"), false, "mobile immediate Worker open skips mobileSwap drill-in");
  assert.equal(wdDrawer.style.willChange || "", "", "mobile immediate Worker open does not promote will-change");
  N.closeWorkerDrawer({ immediate: true });
  asyncMotion = false;
}

console.log("ALL_NOTEBOOK_LEFT_DRAWER_SWITCH_CONTRACTS_OK");
`

	out, err := runNodeScript(t, ".", script, appJSPath, threadJSPath)
	if err != nil {
		t.Fatalf("notebook left drawer switch contract test failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "ALL_NOTEBOOK_LEFT_DRAWER_SWITCH_CONTRACTS_OK") {
		t.Fatalf("expected completion marker, got:\n%s", out)
	}
}
