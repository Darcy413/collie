package web

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTopicDrawerJumpToLatestButton verifies the Topic Drawer (#thread-drawer)
// jump-to-latest floating button (#td-jump + #td-jump-badge):
//  1. HTML/CSS & docs/demo parity: reuses .super-jump + .sj-badge design tokens,
//     centered above #td-composer, desktop 1px zero-shadow, pure GPU motion,
//     and leaves main chat #super-jump and worker drawer #wd-jump untouched.
//  2. Hidden at bottom (short <=1-screen topic, newly opened topic at tail,
//     and after clicking #td-jump or scrolling manually back to bottom).
//  3. Threshold reveal on upward scroll (desktop >120px, mobile <=760px >180px)
//     and smooth scroll to latest message bottom on click.
//  4. Unread count badge (.sj-badge) when new messages arrive in the open topic
//     while scrolled up (ignoring arrivals in other topics), rolling count 1->2,
//     and clearing cleanly on jump-to-bottom or manual scroll to bottom.
//  5. Clean state reset across topic switching, drawer close/reopen, and mobile layout.
func TestTopicDrawerJumpToLatestButton(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	appCSSPath := filepath.Join(tmpDir, "app.css")
	threadJSPath := filepath.Join(tmpDir, "app-thread.js")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	if err := os.WriteFile(appCSSPath, AppCSS(), 0o600); err != nil {
		t.Fatalf("write app.css: %v", err)
	}
	if err := os.WriteFile(threadJSPath, AppThreadJS(), 0o600); err != nil {
		t.Fatalf("write app-thread.js: %v", err)
	}

	script := `
"use strict";
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const appSrc = fs.readFileSync(process.argv[1], "utf8");
const cssSrc = fs.readFileSync(process.argv[2], "utf8");
const threadSrc = fs.readFileSync(process.argv[3], "utf8");

const htmlSrc = fs.readFileSync(path.join(process.cwd(), "index.html"), "utf8");
const demoHTMLSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "index.html"), "utf8");
const demoCSSSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.css"), "utf8");
const demoThreadSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app-thread.js"), "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const cacheSrc = fs.readFileSync(path.join(process.cwd(), "cache.js"), "utf8");

// ── 1. Static HTML, CSS, and docs/demo zero-drift checks ──
for (const [label, html] of [["web/index.html", htmlSrc], ["docs/demo/index.html", demoHTMLSrc]]) {
  const tdCompIdx = html.indexOf('id="td-composer"');
  const tdJumpIdx = html.indexOf('id="td-jump"');
  const tdBadgeIdx = html.indexOf('id="td-jump-badge"');
  const wdCompIdx = html.indexOf('id="worker-drawer"');
  assert.ok(tdCompIdx > 0 && tdJumpIdx > tdCompIdx && tdJumpIdx < wdCompIdx, label + ": #td-jump placed inside #td-composer");
  assert.ok(tdBadgeIdx > tdJumpIdx && tdBadgeIdx < wdCompIdx, label + ": #td-jump-badge placed inside #td-jump");
  assert.ok(
    html.includes('class="super-jump td-jump" id="td-jump" data-i18n-title="collie.jumpBottom" data-i18n-aria="collie.jumpBottom"'),
    label + ": #td-jump reuses .super-jump class and collie.jumpBottom i18n keys",
  );
  assert.ok(
    html.includes('M12 6.5v11M7.25 12.75L12 17.5l4.75-4.75'),
    label + ": #td-jump uses matching down-arrow SVG",
  );
}
for (const [label, css] of [["web/app.css", cssSrc], ["docs/demo/app.css", demoCSSSrc]]) {
  assert.ok(css.includes(".super-jump {"), label + ": preserves base .super-jump block");
  assert.ok(css.includes("#thread-drawer .td-jump,\n  #thread-drawer .td-jump:hover {\n    box-shadow: none;\n  }"), label + ": desktop 1px zero-shadow on #thread-drawer .td-jump");
  assert.ok(css.includes("#td-composer:has(.sel-quote-bar.is-open) .td-jump"), label + ": hides .td-jump when selection quote bar is open");
}
assert.ok(demoThreadSrc.includes("updateThreadJump") && demoThreadSrc.includes("jumpThreadToBottom"), "docs/demo/app-thread.js synced");

// ── 2. Runtime VM harness against real assembled AppJS + AppThreadJS ──
function createRuntime(opts = {}) {
  let isMobile = !!opts.mobile;
  let nowMs = 1000;
  let rafSeq = 1;
  let rafQueue = [];
  let timerSeq = 1;
  const timers = new Map();
  const docListeners = new Map();

  function makeClassList(el) {
    const set = new Set();
    const sync = () => { el._className = [...set].join(" "); };
    return {
      add(...xs) { for (const x of xs) if (x) set.add(x); sync(); },
      remove(...xs) { for (const x of xs) set.delete(x); sync(); },
      toggle(x, force) {
        const on = force === undefined ? !set.has(x) : !!force;
        if (on) set.add(x); else set.delete(x);
        sync();
        return on;
      },
      contains(x) { return set.has(x); },
      _replaceFromString(s) {
        set.clear();
        for (const tok of String(s || "").trim().split(/\s+/)) if (tok) set.add(tok);
        el._className = [...set].join(" ");
      },
    };
  }

  function makeEl(id = "", tag = "DIV") {
    const attrs = new Map();
    const listeners = new Map();
    const styleProps = new Map();
    const qsCache = new Map();
    const el = {
      id, tagName: tag, nodeType: 1, hidden: false, inert: false, isConnected: true,
      _className: "", _textContent: "", value: "", _innerHTML: "",
      dataset: {}, children: [], parentElement: null, parentNode: null,
      _scrollTop: 0, clientHeight: 700, clientWidth: isMobile ? 390 : 460, offsetWidth: isMobile ? 390 : 460, offsetHeight: 0,
      style: {
        transform: "", opacity: "", width: "", height: "", willChange: "", transformOrigin: "",
        containIntrinsicBlockSize: "",
        setProperty(k, v) { styleProps.set(k, String(v)); },
        removeProperty(k) { styleProps.delete(k); },
        getPropertyValue(k) { return styleProps.get(k) || ""; },
      },
      setAttribute(k, v) {
        const sv = String(v);
        attrs.set(k, sv);
        if (k.startsWith("data-")) {
          const camel = k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
          el.dataset[camel] = sv;
        }
      },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      removeAttribute(k) {
        attrs.delete(k);
        if (k.startsWith("data-")) {
          const camel = k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
          delete el.dataset[camel];
        }
      },
      hasAttribute(k) { return attrs.has(k); },
      addEventListener(t, fn) {
        if (!listeners.has(t)) listeners.set(t, []);
        listeners.get(t).push(fn);
      },
      removeEventListener(t, fn) {
        const arr = listeners.get(t);
        if (!arr) return;
        const idx = arr.indexOf(fn);
        if (idx >= 0) arr.splice(idx, 1);
      },
      dispatchEvent(ev) {
        if (!ev.target) ev.target = el;
        if (!ev.currentTarget) ev.currentTarget = el;
        if (!ev.preventDefault) ev.preventDefault = () => { ev.defaultPrevented = true; };
        if (!ev.stopPropagation) ev.stopPropagation = () => {};
        const arr = [...(listeners.get(ev.type) || [])];
        for (const fn of arr) fn(ev);
      },
      append(...ns) { for (const n of ns) if (n && typeof n === "object") el.appendChild(n); },
      prepend(...ns) { for (const n of ns.reverse()) if (n && typeof n === "object") el.children.unshift(n); },
      insertBefore(c, ref) {
        if (!c || typeof c !== "object") return c;
        if (c.tagName === "FRAG") {
          for (const fc of [...c.children]) el.insertBefore(fc, ref);
          c.children.length = 0;
          return c;
        }
        if (c.parentElement && c.parentElement !== el) c.parentElement.removeChild(c);
        else if (c.parentElement === el) {
          const oldIdx = el.children.indexOf(c);
          if (oldIdx >= 0) el.children.splice(oldIdx, 1);
        }
        c.parentElement = el;
        c.parentNode = el;
        const idx = ref ? el.children.indexOf(ref) : -1;
        if (idx >= 0) el.children.splice(idx, 0, c);
        else el.children.push(c);
        return c;
      },
      replaceChild(newChild, oldChild) {
        const idx = el.children.indexOf(oldChild);
        if (idx >= 0) {
          oldChild.parentElement = null;
          oldChild.parentNode = null;
          newChild.parentElement = el;
          newChild.parentNode = el;
          el.children[idx] = newChild;
        }
        return oldChild;
      },
      replaceChildren(...nodes) {
        for (const c of el.children) { c.parentElement = null; c.parentNode = null; }
        el.children.length = 0;
        let txt = "";
        for (const n of nodes) {
          if (!n) continue;
          if (typeof n === "string") txt += n;
          else if (n.nodeType === 3) { txt += n.textContent || ""; el.children.push(n); }
          else {
            txt += n.textContent || "";
            n.parentElement = el;
            n.parentNode = el;
            el.children.push(n);
          }
        }
        el._textContent = txt;
      },
      remove() { if (el.parentElement) el.parentElement.removeChild(el); },
      replaceWith() {},
      appendChild(c) { return el.insertBefore(c, null); },
      removeChild(c) {
        const i = el.children.indexOf(c);
        if (i >= 0) el.children.splice(i, 1);
        if (c && typeof c === "object") { c.parentElement = null; c.parentNode = null; }
        return c;
      },
      get firstChild() { return el.children[0] || null; },
      get firstElementChild() { return el.children.find((c) => c.nodeType === 1) || null; },
      get nextElementSibling() {
        if (!el.parentElement) return null;
        const sibs = el.parentElement.children;
        const i = sibs.indexOf(el);
        for (let k = i + 1; k < sibs.length; k++) if (sibs[k].nodeType === 1) return sibs[k];
        return null;
      },
      get childElementCount() { return el.children.filter((c) => c.nodeType === 1).length; },
      contains(other) {
        let cur = other;
        while (cur) { if (cur === el) return true; cur = cur.parentElement; }
        return false;
      },
      closest(sel) {
        const s = String(sel || "");
        let cur = el;
        while (cur) {
          if (cur.id && s.includes("#" + cur.id)) return cur;
          cur = cur.parentElement;
        }
        return null;
      },
      matches() { return false; },
      querySelector(s) {
        const sel = String(s || "");
        if (sel === "#td-jump-badge") return byId.get("td-jump-badge") || null;
        if (sel === ".sj-n") return el.children.find((c) => c.classList?.contains?.("sj-n")) || null;
        const mTd = /\.td-node\[data-td-id="([^"]+)"\]/.exec(sel) || /\.td-node\[data-entry-id="([^"]+)"\]/.exec(sel);
        if (mTd) {
          return el.children.find((c) => c.dataset?.tdId === mTd[1] || c.dataset?.entryId === mTd[1]) || null;
        }
        if (sel === ".td-node[data-td-id]") {
          return el.children.find((c) => c.dataset?.tdId) || null;
        }
        if (!qsCache.has(sel)) qsCache.set(sel, makeEl("", "DIV"));
        return qsCache.get(sel);
      },
      querySelectorAll(s) {
        const sel = String(s || "");
        if (sel === ".td-node[data-td-id]") return el.children.filter((c) => c.dataset?.tdId);
        if (sel === ".td-node.is-focused") return el.children.filter((c) => c.classList?.contains?.("is-focused"));
        return [];
      },
      getBoundingClientRect() { return { top: 0, bottom: el.clientHeight || 0, left: 0, right: el.clientWidth || 0, width: el.clientWidth || 0, height: el.clientHeight || 0 }; },
      getAnimations() { return []; },
      focus() { ctx.document.activeElement = el; },
      blur() { if (ctx.document.activeElement === el) ctx.document.activeElement = null; },
      scrollTo(arg) {
        if (arg && typeof arg.top === "number") {
          el.scrollTop = arg.top;
          el.dispatchEvent({ type: "scroll" });
        }
      },
      scrollIntoView() {},
    };
    el.classList = makeClassList(el);
    Object.defineProperty(el, "className", {
      get() { return el._className; },
      set(v) { el.classList._replaceFromString(v); },
    });
    Object.defineProperty(el, "textContent", {
      get() {
        if (el.children.length) {
          return el.children.map((c) => c.textContent || "").join("");
        }
        return el._textContent;
      },
      set(v) {
        el.children.length = 0;
        el._textContent = String(v ?? "");
      },
    });
    Object.defineProperty(el, "innerHTML", {
      get() { return el._innerHTML; },
      set(v) {
        el._innerHTML = String(v ?? "");
        if (el._innerHTML === "") {
          el.children.length = 0;
          el._textContent = "";
        }
      },
    });
    Object.defineProperty(el, "scrollTop", {
      get() { return el._scrollTop; },
      set(v) {
        const maxTop = Math.max(0, (el.scrollHeight || 0) - (el.clientHeight || 0));
        el._scrollTop = Math.max(0, Math.min(maxTop, Number(v) || 0));
      },
    });
    return el;
  }

  const byId = new Map();
  const getEl = (id, tag = "DIV") => {
    if (!byId.has(id)) byId.set(id, makeEl(id, tag));
    return byId.get(id);
  };

  const appEl = getEl("app");
  const colEl = getEl("v-collie");
  const sideEl = makeEl("side", "ASIDE");
  sideEl.offsetWidth = isMobile ? 0 : 300;
  const scroller = makeEl("super-scroller", "DIV");
  scroller.clientHeight = 740;
  Object.defineProperty(scroller, "scrollHeight", { get() { return 740; } });
  const superThread = getEl("super-thread");
  scroller.appendChild(superThread);
  const superComposer = getEl("super-composer", "FORM");
  const superInput = getEl("super-input", "TEXTAREA");
  const superJump = getEl("super-jump", "BUTTON");
  superJump.className = "super-jump";
  superJump.hidden = true;
  const superJumpBadge = getEl("super-jump-badge", "SPAN");
  superJumpBadge.className = "sj-badge";
  superJumpBadge.hidden = true;
  superJump.appendChild(superJumpBadge);
  superComposer.appendChild(superJump);
  superComposer.appendChild(superInput);
  colEl.appendChild(scroller);
  colEl.appendChild(superComposer);
  appEl.appendChild(colEl);

  const tdDrawer = getEl("thread-drawer", "ASIDE");
  tdDrawer.hidden = true;
  const tdScrim = getEl("thread-scrim", "DIV");
  tdScrim.hidden = true;
  const tdTitle = getEl("td-title", "SPAN");
  const tdMeta = getEl("td-meta", "DIV");
  const tdWorkers = getEl("td-workers", "NAV");
  tdWorkers.hidden = true;
  const tdBody = getEl("td-body", "DIV");
  tdBody.clientHeight = 700;
  const tdList = getEl("td-list", "DIV");
  tdBody.appendChild(tdList);
  const tdWorking = getEl("td-working", "DIV");
  tdWorking.hidden = true;
  tdBody.appendChild(tdWorking);

  const tdComposer = getEl("td-composer", "FORM");
  const tdJump = getEl("td-jump", "BUTTON");
  tdJump.className = "super-jump td-jump";
  tdJump.hidden = true;
  const tdJumpBadge = getEl("td-jump-badge", "SPAN");
  tdJumpBadge.className = "sj-badge";
  tdJumpBadge.hidden = true;
  tdJump.appendChild(tdJumpBadge);
  const tdInput = getEl("td-input", "TEXTAREA");
  const tdSend = getEl("td-send", "BUTTON");
  tdComposer.appendChild(tdJump);
  tdComposer.appendChild(tdInput);
  tdComposer.appendChild(tdSend);
  tdDrawer.appendChild(tdTitle);
  tdDrawer.appendChild(tdMeta);
  tdDrawer.appendChild(tdWorkers);
  tdDrawer.appendChild(tdBody);
  tdDrawer.appendChild(tdComposer);
  appEl.appendChild(tdScrim);
  appEl.appendChild(tdDrawer);

  const ROW_H = 110;
  const PAD_V = 40;
  function computeTdScrollHeight() {
    const count = tdList.children.length;
    return count > 0 ? PAD_V + count * ROW_H : 0;
  }
  Object.defineProperty(tdBody, "scrollHeight", {
    get() { return computeTdScrollHeight(); },
  });
  tdBody.getBoundingClientRect = () => ({ top: 60, bottom: 60 + tdBody.clientHeight, left: 0, right: tdBody.clientWidth, width: tdBody.clientWidth, height: tdBody.clientHeight });

  // Parse <article class="td-node" data-td-id="..." data-entry-id="..."> into real mock elements with geometry
  const tplEl = {
    _html: "",
    content: { children: [] },
  };
  Object.defineProperty(tplEl, "innerHTML", {
    get() { return this._html; },
    set(html) {
      this._html = String(html || "");
      const kids = [];
      const re = /<article\b([^>]*)>/g;
      let m;
      while ((m = re.exec(this._html))) {
        const attrs = m[1] || "";
        const node = makeEl("", "ARTICLE");
        node.className = "td-node";
        const idM = /data-td-id="([^"]*)"/.exec(attrs);
        const eidM = /data-entry-id="([^"]*)"/.exec(attrs);
        if (idM) node.dataset.tdId = idM[1];
        if (eidM) node.dataset.entryId = eidM[1];
        node.getBoundingClientRect = () => {
          const idx = tdList.children.indexOf(node);
          const top = 60 + 16 + Math.max(0, idx) * ROW_H - tdBody._scrollTop;
          return { top, bottom: top + ROW_H, left: 0, right: tdBody.clientWidth, width: tdBody.clientWidth, height: ROW_H };
        };
        kids.push(node);
      }
      if (!kids.length && this._html.trim()) {
        const div = makeEl("", "DIV");
        kids.push(div);
      }
      this.content = { children: kids, firstElementChild: kids[0] || null };
    },
  });

  const ctx = {
    console,
    setTimeout: (fn, ms = 0) => { const id = timerSeq++; timers.set(id, { fn, at: nowMs + Number(ms || 0) }); return id; },
    clearTimeout: (id) => { timers.delete(id); },
    setInterval: () => 1,
    clearInterval() {},
    requestAnimationFrame: (fn) => { const id = rafSeq++; rafQueue.push({ id, fn }); return id; },
    cancelAnimationFrame: (id) => { rafQueue = rafQueue.filter((x) => x.id !== id); },
    requestIdleCallback: (fn) => { const id = timerSeq++; timers.set(id, { fn: () => fn({ didTimeout: true, timeRemaining: () => 50 }), at: nowMs }); return id; },
    cancelIdleCallback: (id) => { timers.delete(id); },
    queueMicrotask, Promise, URL, URLSearchParams, Date, Math, JSON, Map, Set, WeakMap, WeakSet, RegExp, Error, Number, String, Array, Object,
    CSS: { escape: (s) => String(s), supports: () => true },
    performance: { now: () => nowMs },
    innerWidth: isMobile ? 390 : 1440,
    innerHeight: isMobile ? 844 : 900,
    devicePixelRatio: 2,
    visualViewport: null,
    location: { href: "http://127.0.0.1/#/collie", origin: "http://127.0.0.1", pathname: "/", search: "", hash: "#/collie", protocol: "http:", host: "127.0.0.1" },
    navigator: { language: "zh-CN", languages: ["zh-CN"], userAgent: "Mozilla/5.0" },
    history: { replaceState() {}, pushState() {} },
    localStorage: { _m: new Map(), getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }, setItem(k, v) { this._m.set(k, String(v)); }, removeItem(k) { this._m.delete(k); } },
    sessionStorage: { getItem() { return null; }, setItem() {}, removeItem() {} },
    matchMedia: (q) => {
      const s = String(q || "");
      let matches = false;
      if (s.includes("prefers-reduced-motion: reduce")) matches = false;
      else if (s.includes("max-width: 760px")) matches = isMobile;
      else if (s.includes("max-width: 1280px")) matches = isMobile;
      else if (s.includes("pointer: coarse") || s.includes("hover: none")) matches = isMobile;
      else if (s.includes("min-width: 1281px") || s.includes("min-width: 1280px") || s.includes("min-width: 761px") || s.includes("hover: hover") || s.includes("pointer: fine")) matches = !isMobile;
      return { matches, addEventListener() {}, removeEventListener() {} };
    },
    getComputedStyle: () => ({ getPropertyValue() { return ""; } }),
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    fetch: async () => ({ ok: true, status: 200, json: async () => ({}), text: async () => "{}" }),
    Event: class { constructor(t) { this.type = t; } },
    CustomEvent: class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
    EventSource: class { close() {} addEventListener() {} },
    ResizeObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    HTMLDialogElement: { prototype: {} },
    HTMLElement: class {},
    Element: class {},
    Node: { ELEMENT_NODE: 1 },
    document: {
      documentElement: makeEl("html", "HTML"),
      body: makeEl("body", "BODY"),
      head: makeEl("head", "HEAD"),
      hidden: false, visibilityState: "visible", activeElement: null,
      getElementById: (id) => byId.get(id) || null,
      querySelector: (sel) => {
        const s = String(sel || "");
        if (s === ".side") return sideEl;
        if (s === "#v-collie .viewer.chatbg") return scroller;
        if (s.startsWith("#") && !s.includes(" ") && !s.includes(":")) return getEl(s.slice(1));
        return getEl(s);
      },
      querySelectorAll: () => [],
      createElement: (tag) => {
        const up = String(tag).toUpperCase();
        if (up === "TEMPLATE") return Object.create(tplEl);
        return makeEl("", up);
      },
      createTextNode: (txt) => ({ nodeType: 3, textContent: String(txt ?? "") }),
      createDocumentFragment: () => makeEl("", "FRAG"),
      addEventListener(t, fn) {
        if (!docListeners.has(t)) docListeners.set(t, []);
        docListeners.get(t).push(fn);
      },
      removeEventListener() {},
      dispatchEvent(ev) {
        for (const fn of (docListeners.get(ev.type) || [])) fn(ev);
      },
    },
  };
  ctx.window = ctx;
  ctx.self = ctx;
  ctx.globalThis = ctx;
  vm.createContext(ctx);
  vm.runInContext(i18nSrc, ctx, { filename: "i18n.js" });
  vm.runInContext(cacheSrc, ctx, { filename: "cache.js" });

  const marker = "  boot();\n})();";
  const expose = [
    "  globalThis.__T = {",
    "    setView: (v) => { view = v; },",
    "    getSup: () => sup,",
    "    setSup: (s) => { sup = s; },",
    "    openThreadDrawer,",
    "    closeThreadDrawer,",
    "    syncThreadDrawer,",
    "    renderThreadDrawer,",
    "  };",
    "})();",
  ].join("\n");
  assert.ok(appSrc.includes(marker), "boot marker exists");
  vm.runInContext(appSrc.replace(marker, expose), ctx, { filename: "app.js" });
  vm.runInContext(threadSrc, ctx, { filename: "app-thread.js" });

  async function flushFrames(steps = 25) {
    for (let i = 0; i < steps; i++) {
      nowMs += 32;
      const q = rafQueue.splice(0);
      for (const item of q) item.fn(nowMs);
      for (const [id, t] of [...timers.entries()]) {
        if (t.at <= nowMs) {
          timers.delete(id);
          t.fn();
        }
      }
      await Promise.resolve();
      await Promise.resolve();
    }
  }

  async function userScrollTo(top) {
    nowMs += 400; // past programmaticScrollUntil
    tdBody.scrollTop = top;
    tdBody.dispatchEvent({ type: "scroll" });
    await flushFrames(4);
  }

  ctx.__T.setView("collie");
  return {
    ctx,
    T: ctx.__T,
    tdDrawer,
    tdBody,
    tdList,
    tdJump,
    tdJumpBadge,
    superJump,
    flushFrames,
    userScrollTo,
    setMobile(v) {
      isMobile = !!v;
      ctx.innerWidth = isMobile ? 390 : 1440;
      ctx.innerHeight = isMobile ? 844 : 900;
    },
  };
}

function buildFixtures() {
  const entries = [];
  const shortIds = [];
  const alphaIds = [];
  const betaIds = [];

  // Short topic (< 1 screen: 3 * 110 + 40 = 370px <= 700px)
  for (let i = 1; i <= 3; i++) {
    const id = "e" + i;
    shortIds.push(id);
    entries.push({
      id,
      role: i % 2 === 1 ? "user" : "collie",
      topic: "Short Topic",
      text: "Short topic row " + i,
      at: "2026-12-20T09:00:0" + i + "Z",
      ...(i > 1 ? { re: { entry: "e1", who: "User", text: "Short topic row 1" } } : null),
    });
  }
  // Long Topic Alpha (24 rows: 24 * 110 + 40 = 2680px > 700px)
  for (let i = 10; i < 34; i++) {
    const id = "e" + i;
    alphaIds.push(id);
    entries.push({
      id,
      role: i % 2 === 0 ? "user" : "collie",
      topic: "Alpha Design",
      text: "Alpha message " + i,
      at: "2026-12-20T10:00:00Z",
      ...(i > 10 ? { re: { entry: "e10", who: "User", text: "Alpha message 10" } } : null),
    });
  }
  // Long Topic Beta (20 rows: 20 * 110 + 40 = 2240px > 700px)
  for (let i = 50; i < 70; i++) {
    const id = "e" + i;
    betaIds.push(id);
    entries.push({
      id,
      role: i % 2 === 0 ? "user" : "collie",
      topic: "Beta Architecture",
      text: "Beta message " + i,
      at: "2026-12-20T11:00:00Z",
      ...(i > 50 ? { re: { entry: "e50", who: "User", text: "Beta message 50" } } : null),
    });
  }
  return {
    entries,
    shortIds,
    alphaIds,
    betaIds,
    makeSup() {
      return {
        chat_revision: 1,
        router: { alive: true, status: "idle" },
        entries: entries.slice(),
        topics: [
          { root_id: "e1", latest_id: shortIds.at(-1), entry_ids: shortIds.slice(), total_count: shortIds.length, count: shortIds.length, topic: "Short Topic" },
          { root_id: "e10", latest_id: alphaIds.at(-1), entry_ids: alphaIds.slice(), total_count: alphaIds.length, count: alphaIds.length, topic: "Alpha Design" },
          { root_id: "e50", latest_id: betaIds.at(-1), entry_ids: betaIds.slice(), total_count: betaIds.length, count: betaIds.length, topic: "Beta Architecture" },
        ],
        workers: [], pending: [], pinned: [],
      };
    },
  };
}

(async () => {
  // ── Scenario A: Desktop threshold (120px), short topic, click smooth return, unread badge, topic switch & close ──
  const env = createRuntime({ mobile: false });
  const fx = buildFixtures();
  env.T.setSup(fx.makeSup());

  // A1) Short topic (< 1 screen): #td-jump stays hidden
  env.T.openThreadDrawer("e1", "e3", "e3", { immediate: true });
  await env.flushFrames();
  assert.equal(env.tdDrawer.hidden, false, "drawer opens for short topic");
  assert.ok(env.tdBody.scrollHeight <= env.tdBody.clientHeight, "short topic fits within 1 screen");
  assert.equal(env.tdJump.hidden, true, "short topic at bottom hides #td-jump");
  assert.equal(env.tdJumpBadge.hidden, true, "short topic hides #td-jump-badge");

  // A2) Newly opened long topic at tail (bottom): #td-jump stays hidden
  env.T.openThreadDrawer("e10", fx.alphaIds.at(-1), fx.alphaIds.at(-1), { immediate: true });
  await env.flushFrames();
  const alphaMaxTop = env.tdBody.scrollHeight - env.tdBody.clientHeight;
  assert.ok(alphaMaxTop > 1200, "long topic exceeds 1 screen: maxTop=" + alphaMaxTop);
  assert.equal(env.tdBody.scrollTop, alphaMaxTop, "newly opened long topic starts at bottom");
  assert.equal(env.tdJump.hidden, true, "newly opened long topic at bottom hides #td-jump");

  // A3) Scroll up within desktop threshold (dist = 100 <= 120): stays hidden
  await env.userScrollTo(alphaMaxTop - 100);
  assert.equal(env.tdJump.hidden, true, "scrolling up 100px (<= 120px desktop threshold) keeps #td-jump hidden");

  // A4) Scroll up past desktop threshold (dist = 420 > 120): smoothly reveals #td-jump without badge
  await env.userScrollTo(alphaMaxTop - 420);
  assert.equal(env.tdJump.hidden, false, "scrolling up 420px (> 120px) reveals #td-jump");
  assert.equal(env.tdJumpBadge.hidden, true, "no unread badge when no new messages arrived");
  assert.equal(env.tdJump.getAttribute("aria-label"), "回到底部", "default aria-label is 回到底部");
  assert.equal(env.superJump.hidden, true, "main chat #super-jump remains untouched");

  // A5) Click #td-jump -> scrolls smoothly to bottom and hides #td-jump
  env.tdJump.dispatchEvent({ type: "click" });
  await env.flushFrames(20);
  assert.equal(env.tdBody.scrollTop, alphaMaxTop, "clicking #td-jump lands at bottom of Topic Alpha");
  assert.equal(env.tdJump.hidden, true, "#td-jump hides after reaching bottom");

  // A6) New message arrivals while scrolled up -> .sj-badge increments for active topic only
  await env.userScrollTo(200); // far up in Topic Alpha
  assert.equal(env.tdJump.hidden, false, "#td-jump visible while reading history");
  assert.equal(env.tdJumpBadge.hidden, true, "badge initially hidden");

  // Arrival in OTHER topic (Beta) must NOT light up Alpha's badge
  fx.betaIds.push("e100");
  fx.entries.push({
    id: "e100", role: "collie", topic: "Beta Architecture",
    text: "Unrelated Beta update", at: "2026-12-20T12:00:00Z",
    re: { entry: "e50", who: "User", text: "Beta message 50" },
  });
  env.T.setSup(fx.makeSup());
  env.T.syncThreadDrawer();
  await env.flushFrames(4);
  assert.equal(env.tdJumpBadge.hidden, true, "new message in another topic must not trigger active topic badge");

  // 1st new arrival in active Topic Alpha -> badge shows "1"
  fx.alphaIds.push("e101");
  fx.entries.push({
    id: "e101", role: "collie", topic: "Alpha Design",
    text: "New Alpha reply 1", at: "2026-12-20T12:01:00Z",
    re: { entry: "e33", who: "User", text: "Alpha message 33" },
  });
  env.T.setSup(fx.makeSup());
  env.T.syncThreadDrawer();
  await env.flushFrames(4);
  assert.equal(env.tdJump.hidden, false, "#td-jump stays visible on new topic message");
  assert.equal(env.tdJump.classList.contains("has-unread"), true, "#td-jump carries .has-unread");
  assert.equal(env.tdJumpBadge.hidden, false, "#td-jump-badge reveals for new topic message");
  assert.equal(env.tdJumpBadge.textContent, "1", "#td-jump-badge shows 1");
  assert.equal(env.tdJump.getAttribute("aria-label"), "跳到最新，余 1 条未读", "aria-label announces 1 unread");

  // 2nd new arrival in active Topic Alpha -> badge increments to "2"
  fx.alphaIds.push("e102");
  fx.entries.push({
    id: "e102", role: "collie", topic: "Alpha Design",
    text: "New Alpha reply 2", at: "2026-12-20T12:02:00Z",
    re: { entry: "e101", who: "Collie", text: "New Alpha reply 1" },
  });
  env.T.setSup(fx.makeSup());
  env.T.syncThreadDrawer();
  await env.flushFrames(10);
  assert.equal(env.tdJumpBadge.hidden, false, "#td-jump-badge stays visible");
  assert.equal(env.tdJumpBadge.textContent, "2", "#td-jump-badge rolls to 2");
  assert.equal(env.tdJump.getAttribute("aria-label"), "跳到最新，余 2 条未读", "aria-label announces 2 unread");

  // Manual scroll to bottom clears unread badge & hides button; scrolling up again has 0 badge
  const newAlphaMaxTop = env.tdBody.scrollHeight - env.tdBody.clientHeight;
  await env.userScrollTo(newAlphaMaxTop);
  assert.equal(env.tdJump.hidden, true, "manual scroll to bottom hides #td-jump");
  assert.equal(env.tdJumpBadge.hidden, true, "manual scroll to bottom hides #td-jump-badge");
  assert.equal(env.tdJumpBadge.textContent, "", "manual scroll to bottom clears badge text");
  assert.equal(env.tdJump.classList.contains("has-unread"), false, "manual scroll to bottom clears .has-unread");

  await env.userScrollTo(180);
  assert.equal(env.tdJump.hidden, false, "scrolling up again shows bare #td-jump");
  assert.equal(env.tdJumpBadge.hidden, true, "no stale unread badge after already reaching bottom");

  // Receive 1 more arrival ("e103"), then click #td-jump -> clears badge & lands at bottom
  fx.alphaIds.push("e103");
  fx.entries.push({
    id: "e103", role: "collie", topic: "Alpha Design",
    text: "New Alpha reply 3", at: "2026-12-20T12:03:00Z",
    re: { entry: "e102", who: "Collie", text: "New Alpha reply 2" },
  });
  env.T.setSup(fx.makeSup());
  env.T.syncThreadDrawer();
  await env.flushFrames(4);
  assert.equal(env.tdJumpBadge.hidden, false, "badge lights up for e103");
  assert.equal(env.tdJumpBadge.textContent, "1", "badge shows 1 for e103");

  env.tdJump.dispatchEvent({ type: "click" });
  await env.flushFrames(20);
  assert.equal(env.tdBody.scrollTop, env.tdBody.scrollHeight - env.tdBody.clientHeight, "click lands at new bottom");
  assert.equal(env.tdJump.hidden, true, "click hides #td-jump");
  assert.equal(env.tdJumpBadge.hidden, true, "click hides #td-jump-badge");
  assert.equal(env.tdJumpBadge.textContent, "", "click clears badge text");

  // A7) Switching topics resets #td-jump & badge cleanly with zero residue
  await env.userScrollTo(120);
  fx.alphaIds.push("e104");
  fx.entries.push({
    id: "e104", role: "collie", topic: "Alpha Design",
    text: "New Alpha reply 4", at: "2026-12-20T12:04:00Z",
    re: { entry: "e103", who: "Collie", text: "New Alpha reply 3" },
  });
  env.T.setSup(fx.makeSup());
  env.T.syncThreadDrawer();
  await env.flushFrames(4);
  assert.equal(env.tdJump.hidden, false, "Alpha jump visible before topic switch");
  assert.equal(env.tdJumpBadge.textContent, "1", "Alpha badge=1 before topic switch");

  // Switch directly to Topic Beta at bottom
  env.T.openThreadDrawer("e50", fx.betaIds.at(-1), fx.betaIds.at(-1), { immediate: true });
  await env.flushFrames(6);
  assert.equal(env.tdJump.hidden, true, "switching to Topic Beta at bottom immediately hides #td-jump");
  assert.equal(env.tdJumpBadge.hidden, true, "switching topics clears #td-jump-badge");
  assert.equal(env.tdJumpBadge.textContent, "", "switching topics resets badge count to empty");
  assert.equal(env.tdJump.classList.contains("has-unread"), false, "switching topics removes .has-unread");

  // A8) Closing and reopening drawer resets #td-jump with zero residue
  await env.userScrollTo(100);
  assert.equal(env.tdJump.hidden, false, "Beta jump visible when scrolled up");
  env.T.closeThreadDrawer({ immediate: true });
  await env.flushFrames(4);
  assert.equal(env.tdDrawer.hidden, true, "drawer closed");
  assert.equal(env.tdJump.hidden, true, "closing drawer resets #td-jump to hidden");

  env.T.openThreadDrawer("e50", fx.betaIds.at(-1), fx.betaIds.at(-1), { immediate: true });
  await env.flushFrames(6);
  assert.equal(env.tdJump.hidden, true, "reopening drawer at bottom starts with #td-jump hidden");

  // ── Scenario B: Mobile <=760px threshold (180px) & bottom-sheet behavior ──
  const mobEnv = createRuntime({ mobile: true });
  const mobFx = buildFixtures();
  mobEnv.T.setSup(mobFx.makeSup());
  mobEnv.T.openThreadDrawer("e10", mobFx.alphaIds.at(-1), mobFx.alphaIds.at(-1), { immediate: true });
  await mobEnv.flushFrames(6);
  const mobMaxTop = mobEnv.tdBody.scrollHeight - mobEnv.tdBody.clientHeight;
  assert.equal(mobEnv.tdJump.hidden, true, "mobile drawer starts hidden at bottom");

  // Scroll up 150px (between desktop 120px and mobile 180px): stays hidden on mobile!
  await mobEnv.userScrollTo(mobMaxTop - 150);
  assert.equal(mobEnv.tdJump.hidden, true, "mobile <=760px uses 180px threshold (150px stays hidden)");

  // Scroll up 210px (> 180px): reveals on mobile
  await mobEnv.userScrollTo(mobMaxTop - 210);
  assert.equal(mobEnv.tdJump.hidden, false, "mobile <=760px reveals #td-jump past 180px threshold");

  mobEnv.tdJump.dispatchEvent({ type: "click" });
  await mobEnv.flushFrames(20);
  assert.equal(mobEnv.tdBody.scrollTop, mobMaxTop, "mobile click returns to bottom");
  assert.equal(mobEnv.tdJump.hidden, true, "mobile #td-jump hides at bottom");

  process.stdout.write("ALL_TOPIC_DRAWER_JUMP_BTN_TESTS_OK\n");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	out, err := runNodeScript(t, "", script, appJSPath, appCSSPath, threadJSPath)
	if err != nil {
		t.Fatalf("topic drawer jump button test failed: %v\n%s", err, string(out))
	}
}
