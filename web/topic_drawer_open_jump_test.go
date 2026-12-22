package web

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTopicDrawerOpenJumpZeroRegression covers the root causes behind #t82469
// ("clicking a .re.is-topic-bar capsule to expand the right-side thread drawer
// causes a data-loading jump"):
//  1. Delayed programmatic scroll event (>120ms) matching tdLastProgTop must NOT
//     wipe tdOpenFocus; mid-glide SSE sync preserves coldSlice; mid-glide
//     fromRootLoad defers cleanly until post-glide on full viewports; and root
//     upgrade reuses existing mounted DOM nodes in place (0 full rebuilds, 0px).
//  2. Short local fragment (e.g. 1 local message, total_count=19) bottom-anchors
//     via #td-list.is-tail-anchor on Frame 0 so prepending earlier history keeps
//     the focused message at 0px vertical drift and reuses its DOM node.
//  3. Async #td-workers unhide (0px -> 38px, shifting #td-body.top down +32px)
//     preserves viewport top at 0px for both focused mid-topic jumps and
//     user-scrolled reading positions, and ResizeObserver does not undo it.
//  4. Complete local topic under sup.earlier=true uses silent background check:
//     no "已加载 N 条" -> "共 N 条消息" meta flicker and tdLoadingRoot stays false.
//  5. Tail-focused short-row coldSlice pads Frame 0 until scrollHeight covers
//     clientHeight so post-glide mountNextChunk backfill causes 0px drift.
func TestTopicDrawerOpenJumpZeroRegression(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	appThreadJSPath := filepath.Join(tmpDir, "app-thread.js")
	appCSSPath := filepath.Join(tmpDir, "app.css")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	if err := os.WriteFile(appThreadJSPath, AppThreadJS(), 0o600); err != nil {
		t.Fatalf("write app-thread.js: %v", err)
	}
	if err := os.WriteFile(appCSSPath, AppCSS(), 0o600); err != nil {
		t.Fatalf("write app.css: %v", err)
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const appSrc = fs.readFileSync(process.argv[1], "utf8");
const threadSrc = fs.readFileSync(process.argv[2], "utf8");
const cssSrc = fs.readFileSync(process.argv[3], "utf8");
const demoCSSSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.css"), "utf8");
const demoThreadSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app-thread.js"), "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const cacheSrc = fs.readFileSync(path.join(process.cwd(), "cache.js"), "utf8");

// ── 0. Static CSS & docs/demo sync contracts ──
for (const [label, css] of [["web/app.css", cssSrc], ["docs/demo/app.css", demoCSSSrc]]) {
  assert.ok(
    css.includes("#td-list.is-tail-anchor {\n  min-height: 100%;\n  justify-content: flex-end;\n}"),
    label + ": #td-list.is-tail-anchor keeps short loading tails anchored at final bottom position",
  );
  assert.ok(
    css.includes(".td-page-status.td-older.is-loading {\n  animation: td-older-fade .18s ease .28s both;\n}"),
    label + ": .td-older.is-loading delays subtle fade-in past fast loads",
  );
}
assert.ok(
  demoThreadSrc.includes("hasSharedThreadNode") && demoThreadSrc.includes("_postRootLoad") && demoThreadSrc.includes("is-tail-anchor"),
  "docs/demo/app-thread.js synced with open-jump fixes",
);

function deferred() {
  let resolve, reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

function createEnv(opts = {}) {
  const desktop = opts.desktop !== false;
  let fakeNow = Date.parse("2026-12-22T09:00:00.000Z");
  let timerSeq = 1;
  let rafSeq = 1;
  const timers = new Map();
  let rafQueue = [];
  const docListeners = new Map();
  const pendingTopicFetches = new Map();
  const resizeObservers = [];
  const rowStep = opts.rowStep || 120;
  const rowHeight = opts.rowHeight || 96;
  const olderH = 44;
  const baseBodyTop = opts.baseBodyTop || 59;
  const baseClientH = opts.clientHeight || 715;
  const workersShift = opts.workersShift || 32;

  function decodeAttr(s) {
    return String(s || "").replace(/&quot;/g, '"').replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&");
  }
  function makeClassList(el) {
    const set = new Set();
    const sync = () => { el._className = [...set].join(" "); };
    return {
      _setFromString(s) { set.clear(); for (const c of String(s || "").trim().split(/\s+/)) if (c) set.add(c); sync(); },
      add(...cs) { for (const c of cs) if (c) set.add(c); sync(); },
      remove(...cs) { for (const c of cs) if (c) set.delete(c); sync(); },
      toggle(c, f) {
        const on = f === undefined ? !set.has(c) : !!f;
        if (on) set.add(c); else set.delete(c);
        sync();
        return on;
      },
      contains(c) { return set.has(c); },
      [Symbol.iterator]: () => set.values(),
    };
  }
  function parseHtmlInto(parent, html) {
    parent.children = [];
    parent._textOnly = "";
    const src = String(html || "");
    const tokRe = /(<\/?[a-zA-Z][a-zA-Z0-9-]*(?:[^>"']|"[^"]*"|'[^']*')*\/?>)|([^<]+)/g;
    const stack = [parent];
    let m;
    while ((m = tokRe.exec(src))) {
      if (m[2] !== undefined) {
        const cur = stack[stack.length - 1];
        if (cur) cur._textOnly = (cur._textOnly || "") + decodeAttr(m[2]);
        continue;
      }
      const full = m[1];
      const hm = full.match(/^<(\/?)([a-zA-Z][a-zA-Z0-9-]*)([\s\S]*?)(\/?)>$/);
      if (!hm) continue;
      const isClose = hm[1] === "/";
      const tag = hm[2].toUpperCase();
      const attrStr = hm[3] || "";
      const isSelfClose = hm[4] === "/" || tag === "IMG" || tag === "INPUT" || tag === "BR" || tag === "HR" || tag === "PATH" || tag === "CIRCLE" || tag === "RECT";
      if (isClose) { if (stack.length > 1) stack.pop(); continue; }
      const node = makeEl("", tag);
      const attrRe = /([a-zA-Z0-9:-]+)(?:="([^"]*)")?/g;
      let am;
      while ((am = attrRe.exec(attrStr))) {
        const k = am[1];
        const v = am[2] !== undefined ? decodeAttr(am[2]) : "";
        node.setAttribute(k, v);
      }
      stack[stack.length - 1].appendChild(node);
      if (!isSelfClose) stack.push(node);
    }
  }
  function matchesSimple(node, sel) {
    if (!node || !sel) return false;
    for (const rawPart of sel.split(",")) {
      const part = rawPart.trim().replace(/^:scope\s*>\s*/, "");
      if (!part) continue;
      if (part.includes(" ")) {
        const toks = part.split(/\s+/).filter(Boolean);
        if (!matchesSimple(node, toks[toks.length - 1])) continue;
        let cur = node.parentElement, ti = toks.length - 2;
        while (cur && ti >= 0) { if (matchesSimple(cur, toks[ti])) ti--; cur = cur.parentElement; }
        if (ti < 0) return true;
        continue;
      }
      let ok = true, rest = part;
      const attrs = [];
      rest = rest.replace(/\[([^\]]+)\]/g, (_, inner) => { attrs.push(inner); return ""; });
      const idM = rest.match(/#([a-zA-Z0-9_-]+)/);
      if (idM) { if (node.id !== idM[1]) ok = false; rest = rest.replace(idM[0], ""); }
      const clss = rest.match(/\.[a-zA-Z0-9_-]+/g) || [];
      for (const cm of clss) { if (!node.classList?.contains(cm.slice(1))) ok = false; rest = rest.replace(cm, ""); }
      if (rest && rest !== "*" && node.tagName !== rest.toUpperCase()) ok = false;
      for (const a of attrs) {
        const eq = a.indexOf("=");
        if (eq >= 0) {
          const ak = a.slice(0, eq).trim();
          const av = a.slice(eq + 1).trim().replace(/^["']|["']$/g, "");
          if (node.getAttribute(ak) !== av) ok = false;
        } else if (!node.hasAttribute(a.trim())) {
          ok = false;
        }
      }
      if (ok) return true;
    }
    return false;
  }
  function queryAll(root, sel, out = []) {
    for (const ch of root.children || []) {
      if (matchesSimple(ch, sel)) out.push(ch);
      queryAll(ch, sel, out);
    }
    return out;
  }

  let tdDrawer, tdBody, tdList, tdWorkers;
  function currentBodyGeom() {
    const wkShown = !!(tdWorkers && !tdWorkers.hidden && tdWorkers.children.length > 0);
    const top = baseBodyTop + (wkShown ? workersShift : 0);
    const ch = tdDrawer?.hidden ? 0 : (baseClientH - (wkShown ? workersShift : 0));
    return { top, ch };
  }
  function tdMetrics(listEl) {
    const { ch } = currentBodyGeom();
    const padTop = 16, padBot = 24;
    let contentH = 0;
    const itemHeights = [];
    for (const chEl of listEl.children || []) {
      const isStatus = chEl.classList?.contains("td-page-status");
      const h = isStatus ? olderH : rowHeight;
      const step = isStatus ? olderH : rowStep;
      itemHeights.push({ el: chEl, h, step });
      contentH += step;
    }
    const minContentH = Math.max(0, ch - padTop - padBot);
    const tailAnchor = !!(listEl.classList?.contains("is-tail-anchor") && ch > 0 && contentH < minContentH);
    let y = padTop + (tailAnchor ? (minContentH - contentH) : 0);
    const offsets = new Map();
    for (const item of itemHeights) {
      offsets.set(item.el, { top: y, height: item.h });
      y += item.step;
    }
    const scrollH = Math.max(ch, padTop + Math.max(contentH, tailAnchor ? minContentH : 0) + padBot);
    return { offsets, scrollH };
  }

  function makeEl(id = "", tag = "DIV") {
    const attrs = new Map();
    const listeners = new Map();
    const styleProps = new Map();
    const el = {
      id, tagName: tag, nodeType: 1, hidden: false, inert: false, disabled: false,
      _className: "", _textOnly: "", value: "", children: [],
      parentElement: null, parentNode: null, _scrollTop: 0,
      clientWidth: 460, offsetWidth: 460, offsetHeight: 40,
      style: {
        transform: "", opacity: "", width: "", height: "", willChange: "", transformOrigin: "",
        setProperty(k, v) { styleProps.set(k, String(v)); },
        removeProperty(k) { styleProps.delete(k); },
        getPropertyValue(k) { return styleProps.get(k) || ""; },
      },
      get isConnected() {
        let cur = el;
        while (cur) { if (cur === rootBody) return true; cur = cur.parentElement; }
        return false;
      },
      get firstChild() { return el.children[0] || null; },
      get firstElementChild() { return el.children[0] || null; },
      get lastElementChild() { return el.children[el.children.length - 1] || null; },
      get childElementCount() { return el.children.length; },
      get nextElementSibling() {
        const p = el.parentElement;
        if (!p) return null;
        const i = p.children.indexOf(el);
        return i >= 0 ? (p.children[i + 1] || null) : null;
      },
      get nextSibling() { return el.nextElementSibling; },
      get className() { return el._className; },
      set className(v) { el.classList._setFromString(v); },
      get textContent() { return el.children.length ? el.children.map((c) => c.textContent).join("") : (el._textOnly || ""); },
      set textContent(v) { el.children = []; el._textOnly = String(v ?? ""); },
      get innerHTML() { return el._rawHtml || ""; },
      set innerHTML(v) {
        el._rawHtml = String(v || "");
        if (el.tagName === "TEMPLATE") {
          el.content = makeEl("", "FRAGMENT");
          parseHtmlInto(el.content, el._rawHtml);
          return;
        }
        parseHtmlInto(el, el._rawHtml);
      },
      get clientHeight() {
        if (el === tdBody) return currentBodyGeom().ch;
        return 600;
      },
      get scrollHeight() {
        if (el === tdBody && tdList) return tdMetrics(tdList).scrollH;
        return 600;
      },
      get scrollTop() { return el._scrollTop; },
      set scrollTop(v) {
        const maxTop = Math.max(0, (el.scrollHeight || 0) - (el.clientHeight || 0));
        el._scrollTop = Math.max(0, Math.min(maxTop, Number(v) || 0));
      },
      dataset: new Proxy({}, {
        get(_, prop) { return attrs.get("data-" + String(prop).replace(/[A-Z]/g, (m) => "-" + m.toLowerCase())); },
        set(_, prop, val) { attrs.set("data-" + String(prop).replace(/[A-Z]/g, (m) => "-" + m.toLowerCase()), String(val)); return true; },
        deleteProperty(_, prop) { attrs.delete("data-" + String(prop).replace(/[A-Z]/g, (m) => "-" + m.toLowerCase())); return true; },
      }),
      setAttribute(k, v) {
        const key = String(k), val = String(v ?? "");
        attrs.set(key, val);
        if (key === "id") el.id = val;
        if (key === "class") el.classList._setFromString(val);
      },
      getAttribute(k) {
        if (k === "id") return el.id || null;
        if (k === "class") return el._className || null;
        return attrs.has(k) ? attrs.get(k) : null;
      },
      hasAttribute(k) { return attrs.has(k) || (k === "id" && !!el.id) || (k === "class" && !!el._className); },
      removeAttribute(k) { attrs.delete(k); if (k === "class") el.classList._setFromString(""); },
      addEventListener(t, fn) { if (!listeners.has(t)) listeners.set(t, []); listeners.get(t).push(fn); },
      removeEventListener(t, fn) { const a = listeners.get(t); if (!a) return; const i = a.indexOf(fn); if (i >= 0) a.splice(i, 1); },
      dispatchEvent(ev) { for (const fn of [...(listeners.get(ev.type) || [])]) fn(ev); },
      append(...ns) { for (const n of ns) if (n && typeof n === "object") el.appendChild(n); },
      prepend(...ns) { for (const n of ns.reverse()) if (n && typeof n === "object") el.insertBefore(n, el.firstChild); },
      replaceChildren(...ns) { el.children = []; el._textOnly = ""; for (const n of ns) if (n && typeof n === "object") el.appendChild(n); },
      appendChild(c) {
        if (!c) return c;
        if (c.nodeType === 11 || c.tagName === "FRAGMENT") {
          for (const sub of [...c.children]) el.appendChild(sub);
          c.children = [];
          return c;
        }
        if (c.parentElement && c.parentElement !== el) c.parentElement.removeChild(c);
        if (!el.children.includes(c)) el.children.push(c);
        c.parentElement = el; c.parentNode = el;
        return c;
      },
      insertBefore(c, ref) {
        if (!c) return c;
        if (!ref) return el.appendChild(c);
        if (c.nodeType === 11 || c.tagName === "FRAGMENT") {
          for (const sub of [...c.children]) el.insertBefore(sub, ref);
          c.children = [];
          return c;
        }
        if (c.parentElement) c.parentElement.removeChild(c);
        const i = el.children.indexOf(ref);
        if (i >= 0) el.children.splice(i, 0, c); else el.children.push(c);
        c.parentElement = el; c.parentNode = el;
        return c;
      },
      replaceChild(fresh, old) {
        const i = el.children.indexOf(old);
        if (i >= 0) {
          if (fresh.parentElement) fresh.parentElement.removeChild(fresh);
          old.parentElement = null; old.parentNode = null;
          fresh.parentElement = el; fresh.parentNode = el;
          el.children[i] = fresh;
        }
        return old;
      },
      removeChild(c) {
        const i = el.children.indexOf(c);
        if (i >= 0) el.children.splice(i, 1);
        c.parentElement = null; c.parentNode = null;
        return c;
      },
      remove() { if (el.parentElement) el.parentElement.removeChild(el); },
      querySelector(s) { return queryAll(el, s)[0] || null; },
      querySelectorAll(s) { return queryAll(el, s); },
      closest(s) { let cur = el; while (cur) { if (matchesSimple(cur, s)) return cur; cur = cur.parentElement; } return null; },
      contains(other) { let cur = other; while (cur) { if (cur === el) return true; cur = cur.parentElement; } return false; },
      matches(s) { return matchesSimple(el, s); },
      getBoundingClientRect() {
        const g = currentBodyGeom();
        if (el === tdBody) {
          return { top: g.top, left: 950, right: 1440, bottom: g.top + g.ch, width: 490, height: g.ch };
        }
        if (el.parentElement === tdList && tdBody) {
          const m = tdMetrics(tdList);
          const info = m.offsets.get(el) || { top: 0, height: rowHeight };
          const top = g.top + info.top - tdBody.scrollTop;
          return { top, left: 968, right: 1422, bottom: top + info.height, width: 454, height: info.height };
        }
        return { top: 0, left: 0, right: 400, bottom: 40, width: 400, height: 40 };
      },
      scrollTo(arg) { if (typeof arg === "object" && typeof arg.top === "number") el.scrollTop = arg.top; },
      focus() {}, blur() {}, click() {}, select() {}, setSelectionRange() {}, scrollIntoView() {},
    };
    el.classList = makeClassList(el);
    return el;
  }

  const rootBody = makeEl("body", "BODY");
  const byId = new Map();
  const reg = (id, tag = "DIV", parent = rootBody) => {
    const el = makeEl(id, tag);
    if (id) byId.set("#" + id, el);
    if (parent) parent.appendChild(el);
    return el;
  };
  const appEl = reg("app");
  const vCollie = reg("v-collie", "SECTION", appEl);
  const viewer = reg("super-viewer", "DIV", vCollie);
  viewer.classList.add("viewer");
  reg("super-thread", "DIV", viewer);
  reg("super-working", "DIV", viewer);
  reg("super-composer", "FORM", vCollie);
  reg("super-input", "TEXTAREA", vCollie);
  tdDrawer = reg("thread-drawer", "ASIDE", appEl);
  tdDrawer.hidden = true;
  tdDrawer.inert = true;
  const tdHead = makeEl("", "DIV");
  tdHead.className = "td-head";
  tdDrawer.appendChild(tdHead);
  reg("td-title", "H2", tdHead);
  reg("td-meta", "DIV", tdHead);
  tdWorkers = reg("td-workers", "NAV", tdDrawer);
  tdWorkers.hidden = true;
  tdBody = reg("td-body", "DIV", tdDrawer);
  tdList = reg("td-list", "DIV", tdBody);
  const tdWorking = reg("td-working", "DIV", tdBody);
  tdWorking.hidden = true;
  const tdComposer = reg("td-composer", "FORM", tdDrawer);
  reg("td-input", "TEXTAREA", tdComposer);
  reg("td-send", "BUTTON", tdComposer);
  reg("td-target-text", "SPAN", tdComposer);
  reg("td-target-reset", "BUTTON", tdComposer);
  reg("td-hint", "SPAN", tdComposer);
  reg("td-locate-root", "BUTTON", tdDrawer);
  reg("td-widen", "BUTTON", tdDrawer);
  reg("td-close", "BUTTON", tdDrawer);
  reg("thread-scrim", "DIV", appEl);
  const reDraft = reg("re-draft", "DIV", vCollie);
  reDraft.appendChild(makeEl("", "BUTTON"));
  reg("login", "DIV", rootBody).hidden = true;
  reg("file-view", "DIV", appEl).hidden = true;

  const getEl = (sel) => {
    if (byId.has(sel)) return byId.get(sel);
    if (sel.startsWith("#")) {
      const m = sel.match(/^#([a-zA-Z0-9_-]+)$/);
      if (m) return reg(m[1]);
    }
    return rootBody.querySelector(sel);
  };
  const fakeDoc = {
    body: rootBody,
    documentElement: makeEl("html", "HTML"),
    hidden: false, activeElement: null, head: makeEl("head", "HEAD"),
    querySelector: (s) => getEl(s),
    querySelectorAll: (s) => rootBody.querySelectorAll(s),
    getElementById: (id) => getEl("#" + id),
    createElement: (tag) => {
      const el = makeEl("", String(tag || "DIV").toUpperCase());
      if (el.tagName === "TEMPLATE") el.content = makeEl("", "FRAGMENT");
      return el;
    },
    createDocumentFragment: () => ({ nodeType: 11, children: [], appendChild(c) { this.children.push(c); return c; } }),
    addEventListener: (t, fn) => { if (!docListeners.has(t)) docListeners.set(t, []); docListeners.get(t).push(fn); },
    removeEventListener: () => {},
    hasFocus: () => true,
  };
  const ls = new Map([["collie.lang", JSON.stringify("zh")]]);
  const ctx = vm.createContext({
    console, Math, Date, JSON, Object, Array, Map, Set, WeakMap, WeakSet, Promise, RegExp, Error, Number, String, Boolean, URL, URLSearchParams,
    encodeURIComponent, decodeURIComponent, parseInt, parseFloat, isNaN, isFinite,
    CSS: { escape: (s) => String(s), supports: () => false },
    performance: { now: () => fakeNow },
    document: fakeDoc,
    navigator: { platform: "MacIntel", userAgent: "Chrome/130", language: "zh-CN", languages: ["zh-CN"], maxTouchPoints: desktop ? 0 : 5 },
    location: { hash: "#/collie", origin: "http://127.0.0.1:7788", href: "http://127.0.0.1:7788/#/collie", search: "", pathname: "/" },
    history: { replaceState() {}, pushState() {}, state: null },
    innerWidth: desktop ? 1440 : 390,
    innerHeight: desktop ? 900 : 844,
    matchMedia: (q) => ({
      matches: q.includes("min-width: 1281px") ? desktop
        : q.includes("hover: hover") ? desktop
        : q.includes("pointer: fine") ? desktop
        : q.includes("prefers-reduced-motion: reduce") ? !!opts.reducedMotion
        : false,
      addEventListener() {}, removeEventListener() {},
    }),
    localStorage: { getItem(k) { return ls.get(k) ?? null; }, setItem(k, v) { ls.set(k, String(v)); }, removeItem(k) { ls.delete(k); } },
    sessionStorage: { getItem() { return null; }, setItem() {}, removeItem() {} },
    requestAnimationFrame: (fn) => { const id = rafSeq++; rafQueue.push({ id, fn }); return id; },
    cancelAnimationFrame: (id) => { rafQueue = rafQueue.filter((r) => r.id !== id); },
    setTimeout: (fn, ms = 0) => { const id = timerSeq++; timers.set(id, { fn, at: fakeNow + Math.max(0, Number(ms) || 0) }); return id; },
    clearTimeout: (id) => { timers.delete(id); },
    setInterval: () => 0, clearInterval: () => {},
    addEventListener: () => {}, removeEventListener: () => {}, dispatchEvent: () => {},
    HTMLElement: class {}, HTMLDialogElement: { prototype: {} }, Node: { ELEMENT_NODE: 1 },
    getComputedStyle: () => ({ getPropertyValue: () => "", paddingLeft: "0px", paddingRight: "0px" }),
    Event: class { constructor(t) { this.type = t; } },
    CustomEvent: class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
    ResizeObserver: class {
      constructor(cb) { this.cb = cb; this.targets = new Set(); resizeObservers.push(this); }
      observe(el) { this.targets.add(el); }
      unobserve(el) { this.targets.delete(el); }
      disconnect() { this.targets.clear(); }
    },
    MutationObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    EventSource: class { close() {} addEventListener() {} },
    fetch: (url) => {
      const u = String(url);
      if (u.startsWith("/api/super/topics/view")) {
        const entryM = u.match(/[?&]entry=([^&]+)/);
        const key = entryM ? decodeURIComponent(entryM[1]) : u;
        const d = deferred();
        pendingTopicFetches.set(key, d);
        return d.promise.then((body) => ({
          ok: true, status: 200,
          headers: { get: () => "application/json" },
          json: async () => body,
          text: async () => JSON.stringify(body),
        }));
      }
      return Promise.resolve({ ok: true, status: 200, headers: { get: () => "application/json" }, json: async () => ({}), text: async () => "{}" });
    },
  });
  ctx.window = ctx; ctx.globalThis = ctx; ctx.self = ctx;

  vm.runInContext(i18nSrc, ctx, { filename: "i18n.js" });
  vm.runInContext(cacheSrc, ctx, { filename: "cache.js" });
  const appMarker = "  boot();\n})();";
  const appExpose = [
    "  globalThis.__A = { setView: (v) => { view = v; }, applyLiveSuper, isLayoutGliding, mountThread: () => mountAppThreadIfRegistered() };",
    "})();",
  ].join("\n");
  assert.ok(appSrc.includes(appMarker), "app.js boot marker present");
  vm.runInContext(appSrc.replace(appMarker, appExpose), ctx, { filename: "app.js" });

  const thMarker = "return __threadExport;";
  assert.ok(threadSrc.includes(thMarker), "app-thread.js export marker present");
  const patchedThread = threadSrc.replace(
    thMarker,
    "globalThis.__T = { openThreadDrawer, closeThreadDrawer, syncThreadDrawer, getActiveThread: () => __S.activeThreadRoot, getTdOpenFocus: () => activeTdOpenFocus(), getTdLoadingRoot: () => tdLoadingRoot, getTdColdSlice: () => tdColdSlice };\n  " + thMarker,
  );
  vm.runInContext(patchedThread, ctx, { filename: "app-thread.js" });
  ctx.__A.setView("collie");
  ctx.__A.mountThread();

  function flushRAF(max = 20, stepMs = 16) {
    for (let i = 0; i < max && rafQueue.length; i++) {
      fakeNow += stepMs;
      const batch = rafQueue.splice(0, rafQueue.length);
      for (const r of batch) r.fn(fakeNow);
    }
  }
  function advanceTimers(ms) {
    const target = fakeNow + ms;
    for (let guard = 0; guard < 120; guard++) {
      let nextId = null, nextAt = Infinity;
      for (const [id, rec] of timers.entries()) {
        if (rec.at <= target && rec.at < nextAt) { nextAt = rec.at; nextId = id; }
      }
      if (nextId === null) break;
      const rec = timers.get(nextId);
      timers.delete(nextId);
      fakeNow = rec.at;
      rec.fn();
    }
    fakeNow = target;
  }
  async function flushMicrotasks(n = 12) {
    for (let i = 0; i < n; i++) await Promise.resolve();
  }
  function triggerResizeObserver(el) {
    for (const ro of resizeObservers) {
      if (ro.targets.has(el)) ro.cb([{ target: el }]);
    }
  }
  function nodeViewportTop(id) {
    const n = tdList.querySelector('.td-node[data-td-id="' + id + '"]');
    assert.ok(n, "node present in #td-list: " + id);
    return n.getBoundingClientRect().top;
  }
  function nodeRelTop(id) {
    return nodeViewportTop(id) - tdBody.getBoundingClientRect().top;
  }
  return {
    A: ctx.__A, T: ctx.__T, ctx, getEl, tdDrawer, tdBody, tdList, tdWorkers,
    pendingTopicFetches,
    advanceNow: (ms) => { fakeNow += ms; },
    flushRAF, advanceTimers, flushMicrotasks, triggerResizeObserver, nodeViewportTop, nodeRelTop,
  };
}

function mkChain(startNum, topic, count) {
  const entries = [];
  for (let i = 0; i < count; i++) {
    const id = "e" + (startNum + i);
    const prev = i > 0 ? entries[i - 1] : null;
    entries.push({
      id,
      role: i % 2 === 0 ? "user" : "collie",
      topic,
      text: topic + " #" + (i + 1) + " message content",
      ...(prev ? { re: { entry: prev.id, who: prev.role === "user" ? "你" : "Collie", text: prev.text } } : {}),
      at: new Date(Date.parse("2026-12-22T01:00:00.000Z") + i * 60000).toISOString(),
    });
  }
  return entries;
}
function mkTopic(topic, entries, extra = {}) {
  const ids = entries.map((e) => e.id);
  const parents = {};
  for (let i = 1; i < entries.length; i++) {
    if (entries[i].re?.entry) parents[entries[i].id] = entries[i].re.entry;
  }
  const latest = entries[entries.length - 1];
  return {
    root_id: ids[0],
    latest_id: latest.id,
    latest_role: latest.role,
    latest_at: latest.at,
    title: topic,
    full_title: topic,
    topic,
    total_count: ids.length,
    reply_count: Math.max(0, ids.length - 1),
    entry_ids: ids,
    parent_ids: parents,
    ...extra,
  };
}

(async () => {
  // ── Case 1: Delayed scroll (>120ms) + mid-glide SSE + mid-glide root upgrade (e120 -> e100) = 0px shift & 0 DOM rebuild ──
  {
    const E = createEnv({ desktop: true, rowStep: 180, rowHeight: 160, clientHeight: 680 });
    const full46 = mkChain(100, "长对话历史验收", 46); // e100..e145
    const localTail = full46.slice(36); // e136..e145 (10 local entries; root in /api/super is e120!)
    const partialTopic = mkTopic("长对话历史验收", full46.slice(20), {
      root_id: "e120",
      total_count: 26,
      missing_root: { id: "e120", who: "你", text: full46[20].text },
    });
    E.A.applyLiveSuper({
      router: { alive: true, status: "idle" },
      earlier: true,
      entries: localTail,
      topics: [partialTopic],
      workers: [], pending: [], pinned: [],
    });
    E.flushRAF();

    E.T.openThreadDrawer("e120", "e145", "e145");
    assert.equal(E.A.isLayoutGliding(), true, "Case 1: desktop drawer open starts glide");
    assert.equal(E.pendingTopicFetches.has("e145"), true, "Case 1: background topics/view fetch started");
    const nodeRef0 = E.tdList.querySelector('.td-node[data-td-id="e145"]');
    const top0 = E.nodeViewportTop("e145");
    const count0 = E.tdList.querySelectorAll(".td-node").length;
    const rebuilds0 = E.tdList._tdPatchStats.fullRebuilds;
    assert.ok(count0 < 10 && E.tdBody.scrollHeight > E.tdBody.clientHeight, "Case 1: coldSlice fills viewport on frame 0");

    // 1a) Browser dispatches delayed programmatic scroll event at +145ms (>120ms tdProgScrollUntil!)
    E.advanceNow(145);
    E.tdBody.dispatchEvent(new E.ctx.Event("scroll"));
    assert.ok(E.T.getTdOpenFocus() && E.T.getTdOpenFocus().msgId === "e145", "Case 1: delayed programmatic scroll at tdLastProgTop must NOT clear tdOpenFocus");

    // 1b) Mid-glide SSE syncThreadDrawer() ping must preserve coldSlice & 0px position
    E.T.syncThreadDrawer();
    assert.equal(E.tdList.querySelectorAll(".td-node").length, count0, "Case 1: mid-glide SSE sync does not blow up coldSlice");
    assert.equal(Math.abs(E.nodeViewportTop("e145") - top0), 0, "Case 1: mid-glide SSE sync keeps 0px shift");

    // 1c) /api/super/topics/view resolves mid-glide with upgraded root e100 (46 entries)
    E.pendingTopicFetches.get("e145").resolve({ topic: mkTopic("长对话历史验收", full46), entries: full46, has_older: false, has_newer: false });
    await E.flushMicrotasks();
    assert.equal(E.tdList.querySelectorAll(".td-node").length, count0, "Case 1: full-viewport mid-glide root load defers DOM merge until glide settles");

    // 1d) Settle glide -> deferred _postRootLoad commits cleanly with 0 full rebuilds & 0px shift
    for (let i = 0; i < 12; i++) {
      E.flushRAF(4, 30);
      E.advanceTimers(40);
    }
    assert.equal(E.tdList.querySelectorAll(".td-node").length, 46, "Case 1: all 46 messages mounted after glide");
    assert.equal(E.tdList._tdPatchStats.fullRebuilds, rebuilds0, "Case 1: root upgrade e120->e100 reuses mounted DOM without full rebuild");
    assert.strictEqual(E.tdList.querySelector('.td-node[data-td-id="e145"]'), nodeRef0, "Case 1: e145 DOM element reference preserved in place");
    assert.equal(Math.abs(E.nodeViewportTop("e145") - top0), 0, "Case 1: e145 viewport top stays at exact 0px shift");
  }

  // ── Case 2: Short 1-message local fragment (total=19) -> is-tail-anchor on Frame 0 & 0px shift when 18 earlier messages arrive ──
  {
    const E = createEnv({ desktop: true, rowStep: 260, rowHeight: 240, clientHeight: 680 });
    const full19 = mkChain(200, "短尾历史话题", 19); // e200..e218
    E.A.applyLiveSuper({
      router: { alive: true, status: "idle" },
      earlier: true,
      entries: [full19[18]], // only e218 in local tail
      topics: [mkTopic("短尾历史话题", full19, { missing_root: { id: "e200", who: "你", text: full19[0].text } })],
      workers: [], pending: [], pinned: [],
    });
    E.flushRAF();

    E.T.openThreadDrawer("e200", "e218", "e218");
    assert.equal(E.tdList.classList.contains("is-tail-anchor"), true, "Case 2: Frame 0 enables #td-list.is-tail-anchor for short loading tail");
    assert.equal(E.T.getTdLoadingRoot(), true, "Case 2: tdLoadingRoot active");
    const nodeRef0 = E.tdList.querySelector('.td-node[data-td-id="e218"]');
    const rel0 = E.nodeRelTop("e218");
    const top0 = E.nodeViewportTop("e218");

    E.pendingTopicFetches.get("e218").resolve({ topic: mkTopic("短尾历史话题", full19), entries: full19, has_older: false, has_newer: false });
    await E.flushMicrotasks();
    for (let i = 0; i < 10; i++) {
      E.flushRAF(4, 30);
      E.advanceTimers(40);
    }
    assert.equal(E.tdList.classList.contains("is-tail-anchor"), false, "Case 2: is-tail-anchor cleared after history loads");
    assert.equal(E.tdList.querySelectorAll(".td-node").length, 19, "Case 2: all 19 messages mounted");
    assert.strictEqual(E.tdList.querySelector('.td-node[data-td-id="e218"]'), nodeRef0, "Case 2: e218 DOM node reused in place");
    assert.equal(Math.abs(E.nodeRelTop("e218") - rel0), 0, "Case 2: e218 relTop delta === 0px (got " + (E.nodeRelTop("e218") - rel0) + ")");
    assert.equal(Math.abs(E.nodeViewportTop("e218") - top0), 0, "Case 2: e218 viewport top delta === 0px");
  }

  // ── Case 3: Async #td-workers unhide (0px -> 38px, bTop +32px) preserves 0px viewport top for both focused & scrolled states ──
  {
    const E = createEnv({ desktop: true, reducedMotion: true, rowStep: 120, rowHeight: 96, baseBodyTop: 59, clientHeight: 715, workersShift: 32 });
    const chain = mkChain(300, "含Worker话题", 18); // e300..e317
    const workers = [{ name: "wk-alpha", label: "巡检任务", status: "done", ended: true }];
    E.A.applyLiveSuper({
      router: { alive: true, status: "idle" },
      earlier: true,
      entries: chain,
      topics: [mkTopic("含Worker话题", chain, { workers: [], worker_links: {}, worker_links_trimmed: true })],
      workers, pending: [], pinned: [],
    });
    E.flushRAF();

    // 3a) Mid-topic focused message e308
    E.T.openThreadDrawer("e300", "e308", "e308");
    E.flushRAF(10);
    assert.equal(E.tdWorkers.hidden, true, "Case 3a: #td-workers starts hidden");
    assert.equal(E.tdBody.getBoundingClientRect().top, 59, "Case 3a: initial bTop = 59");
    const top308Before = E.nodeViewportTop("e308");

    E.pendingTopicFetches.get("e308").resolve({
      topic: mkTopic("含Worker话题", chain, { workers: ["wk-alpha"], worker_links: { "wk-alpha": { owns: true } }, worker_links_trimmed: false }),
      entries: chain,
      has_older: false,
      has_newer: false,
    });
    await E.flushMicrotasks();
    assert.equal(E.tdWorkers.hidden, false, "Case 3a: #td-workers unhid after topics/view");
    assert.equal(E.tdBody.getBoundingClientRect().top, 91, "Case 3a: bTop shifted +32px to 91");
    assert.equal(Math.abs(E.nodeViewportTop("e308") - top308Before), 0, "Case 3a: e308 viewport top stays at 0px despite +32px header growth");

    // ResizeObserver firing right after must NOT undo the 0px viewport anchor
    E.triggerResizeObserver(E.tdBody);
    E.flushRAF(10);
    assert.equal(Math.abs(E.nodeViewportTop("e308") - top308Before), 0, "Case 3a: ResizeObserver preserves 0px viewport anchor");

    // 3b) User-scrolled reading state (tdOpenFocus cleared) when #td-workers unhides
    E.T.closeThreadDrawer({ immediate: true });
    E.A.applyLiveSuper({
      router: { alive: true, status: "idle" },
      earlier: true,
      entries: chain,
      topics: [mkTopic("含Worker话题", chain, { workers: [], worker_links: {}, worker_links_trimmed: true })],
      workers, pending: [], pinned: [],
    });
    E.pendingTopicFetches.clear();
    E.T.openThreadDrawer("e300", "e306", "e306");
    E.flushRAF(10);
    // Simulate user wheel scroll -> clears tdOpenFocus
    E.tdBody.dispatchEvent(new E.ctx.Event("wheel"));
    E.tdBody.scrollTop = 420;
    E.tdBody.dispatchEvent(new E.ctx.Event("scroll"));
    assert.equal(E.T.getTdOpenFocus(), null, "Case 3b: user scroll cleared tdOpenFocus");
    const topAnchorBefore = E.nodeViewportTop("e304");

    E.pendingTopicFetches.get("e306").resolve({
      topic: mkTopic("含Worker话题", chain, { workers: ["wk-alpha"], worker_links: { "wk-alpha": { owns: true } }, worker_links_trimmed: false }),
      entries: chain,
      has_older: false,
      has_newer: false,
    });
    await E.flushMicrotasks();
    assert.equal(E.tdWorkers.hidden, false, "Case 3b: #td-workers unhid");
    assert.equal(Math.abs(E.nodeViewportTop("e304") - topAnchorBefore), 0, "Case 3b: reading anchor viewport top stays at 0px despite +32px header growth");
  }

  // ── Case 4: Complete local topic under sup.earlier=true does NOT flicker "已加载 4 条" -> "共 4 条消息" ──
  {
    const E = createEnv({ desktop: true, reducedMotion: true });
    const chain4 = mkChain(400, "完整本地话题", 4);
    E.A.applyLiveSuper({
      router: { alive: true, status: "idle" },
      earlier: true,
      entries: chain4,
      topics: [mkTopic("完整本地话题", chain4)],
      workers: [], pending: [], pinned: [],
    });
    E.flushRAF();

    E.T.openThreadDrawer("e400", "e403", "e403");
    assert.equal(E.T.getTdLoadingRoot(), false, "Case 4: complete local topic runs silent background check (tdLoadingRoot=false)");
    assert.equal(E.getEl("#td-meta").textContent, "共 4 条消息", "Case 4: Frame 0 meta already shows final count without 已加载 flicker");
    assert.equal(E.pendingTopicFetches.has("e403"), true, "Case 4: silent background check still runs for older SQLite history");

    E.pendingTopicFetches.get("e403").resolve({ topic: mkTopic("完整本地话题", chain4), entries: chain4, has_older: false, has_newer: false });
    await E.flushMicrotasks();
    assert.equal(E.getEl("#td-meta").textContent, "共 4 条消息", "Case 4: meta remains unchanged after silent check resolves");
  }

  // ── Case 5: Short-row tail-focused coldSlice pads Frame 0 so mountNextChunk causes 0px drift ──
  {
    const E = createEnv({ desktop: true, rowStep: 68, rowHeight: 64, clientHeight: 680 });
    const chain14 = mkChain(500, "短消息尾部话题", 14); // e500..e513
    E.A.applyLiveSuper({
      router: { alive: true, status: "idle" },
      earlier: false,
      entries: chain14,
      topics: [mkTopic("短消息尾部话题", chain14)],
      workers: [], pending: [], pinned: [],
    });
    E.flushRAF();

    E.T.openThreadDrawer("e500", "e513", "e513");
    const rel0 = E.nodeRelTop("e513");
    assert.ok(E.tdBody.scrollHeight > E.tdBody.clientHeight, "Case 5: tail coldSlice padPass fills viewport on Frame 0");
    for (let i = 0; i < 15; i++) {
      E.flushRAF(4, 30);
      E.advanceTimers(60);
      assert.equal(Math.abs(E.nodeRelTop("e513") - rel0), 0, "Case 5: step " + i + " backfill keeps e513 at 0px drift");
    }
    assert.equal(E.tdList.querySelectorAll(".td-node").length, 14, "Case 5: all 14 rows mounted after backfill");
  }

  console.log("ALL_TOPIC_DRAWER_OPEN_JUMP_TESTS_OK");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`

	out, err := runNodeScript(t, "", script, appJSPath, appThreadJSPath, appCSSPath)
	if err != nil {
		t.Fatalf("topic drawer open jump regression test failed: %v\n%s", err, string(out))
	}
	t.Log(string(out))
}
