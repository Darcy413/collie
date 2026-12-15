package web

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFeedUXUnreadDockAndInlineThreadlet(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	appCSSPath := filepath.Join(tmpDir, "app.css")
	if err := os.WriteFile(appCSSPath, AppCSS(), 0o600); err != nil {
		t.Fatalf("write app.css: %v", err)
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const appSrc = fs.readFileSync(process.argv[1], "utf8");
const cssSrc = fs.readFileSync(process.argv[2], "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const cacheSrc = fs.readFileSync(path.join(process.cwd(), "cache.js"), "utf8");

// ─── 1. CSS static contracts for Unread Dock & 1px Threadlet ───
{
  assert.ok(cssSrc.includes(".unread-sep-dot {"), "CSS must define gentle dot for .unread-sep");
  assert.ok(cssSrc.includes(".unread-sep.is-read {"), "CSS must soften .unread-sep once caught up");
  assert.ok(cssSrc.includes(".inplace-receipts::before {"), "CSS must render 1px vertical hairline for .inplace-receipts");
  assert.ok(cssSrc.includes(".inplace-threadlet {"), "CSS must style .inplace-threadlet pair container");
  assert.ok(cssSrc.includes(".inplace-reply {"), "CSS must style compact Collie reply link row");
  assert.ok(cssSrc.includes(".inplace-reply .ir-reply-sum {"), "CSS must truncate Collie reply summary to one line");
}

function createEnv(opts = {}) {
  let fakeNow = Date.parse("2026-12-15T10:00:00.000Z");
  let timerSeq = 1;
  let rafSeq = 1;
  const timers = new Map();
  let rafQueue = [];
  const docListeners = new Map();
  const winListeners = new Map();
  const viewportHeight = opts.viewportHeight || 520;
  const baseRowH = opts.baseRowH || 110;
  const replyExtraH = opts.replyExtraH || 28;
  let focused = opts.focused !== undefined ? !!opts.focused : true;
  let superThread = null;
  let scroller = null;

  function escAttr(s) {
    return String(s || "").replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  }
  function decodeAttr(s) {
    return String(s || "").replace(/&quot;/g, '"').replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&");
  }
  function makeClassList(el) {
    const set = new Set();
    const sync = () => { el._className = [...set].join(" "); };
    return {
      _setFromString(s) { set.clear(); for (const c of String(s || "").trim().split(/\s+/)) if (c) set.add(c); sync(); },
      add: (...cs) => { for (const c of cs) if (c) set.add(c); sync(); },
      remove: (...cs) => { for (const c of cs) if (c) set.delete(c); sync(); },
      toggle: (c, f) => { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); sync(); return on; },
      contains: (c) => set.has(c),
      [Symbol.iterator]: () => set.values(),
      toString: () => [...set].join(" "),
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
        if (cur && cur.children.length === 0) cur._textOnly = (cur._textOnly || "") + m[2];
        continue;
      }
      const full = m[1];
      const hm = full.match(/^<(\/?)([a-zA-Z][a-zA-Z0-9-]*)([\s\S]*?)(\/?)>$/);
      if (!hm) continue;
      const isClose = hm[1] === "/";
      const tag = hm[2].toUpperCase();
      const attrStr = hm[3] || "";
      const isSelfClose = hm[4] === "/" || tag === "IMG" || tag === "INPUT" || tag === "BR" || tag === "HR" || tag === "PATH" || tag === "ELLIPSE" || tag === "CIRCLE";
      if (isClose) {
        if (stack.length > 1) stack.pop();
        continue;
      }
      const node = makeEl("", tag);
      const attrRe = /([a-zA-Z0-9:-]+)(?:="([^"]*)")?/g;
      let am;
      while ((am = attrRe.exec(attrStr))) {
        const k = am[1];
        const v = am[2] !== undefined ? decodeAttr(am[2]) : "";
        node.setAttribute(k, v);
        if (k === "disabled") node.disabled = true;
      }
      stack[stack.length - 1].appendChild(node);
      if (!isSelfClose) stack.push(node);
    }
  }
  function matchesSimple(node, sel) {
    if (!node || !sel) return false;
    for (const rawPart of sel.split(",")) {
      const part = rawPart.trim();
      if (!part) continue;
      if (part.includes(":hover")) continue;
      if (part.includes(">")) {
        const parts = part.split(">").map((s) => s.trim()).filter(Boolean);
        if (parts.length === 2) {
          if (matchesSimple(node, parts[1]) && node.parentElement && matchesSimple(node.parentElement, parts[0])) return true;
          continue;
        }
      }
      if (part.includes(" ")) {
        const tokens = part.split(/\s+/).filter(Boolean);
        if (!matchesSimple(node, tokens[tokens.length - 1])) continue;
        let cur = node.parentElement, ti = tokens.length - 2;
        while (cur && ti >= 0) { if (matchesSimple(cur, tokens[ti])) ti--; cur = cur.parentElement; }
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
      for (const am of attrs) {
        const eq = am.indexOf("=");
        if (eq >= 0) {
          const k = am.slice(0, eq).trim();
          const v = am.slice(eq + 1).trim().replace(/^["']|["']$/g, "");
          if (node.getAttribute(k) !== v) ok = false;
        } else if (!node.hasAttribute(am.trim())) ok = false;
      }
      if (ok) return true;
    }
    return false;
  }
  function walk(root, pred) {
    for (const ch of root.children || []) {
      if (pred(ch)) return ch;
      const hit = walk(ch, pred);
      if (hit) return hit;
    }
    return null;
  }
  function collect(root, pred, out = []) {
    for (const ch of root.children || []) {
      if (pred(ch)) out.push(ch);
      collect(ch, pred, out);
    }
    return out;
  }
  function rowHeightOf(row) {
    if (!row) return baseRowH;
    if (row.id === "unread-sep") return 28;
    if (row.classList?.contains("time-sep") || row.classList?.contains("day-sep")) return 24;
    const replyLinks = collect(row, (n) => n.tagName === "A" && n.classList?.contains("inplace-reply"));
    const receipts = collect(row, (n) => n.tagName === "BUTTON" && n.classList?.contains("inplace-receipt"));
    return baseRowH + receipts.length * 26 + replyLinks.length * replyExtraH;
  }
  function rowTopAndHeight(target) {
    if (!superThread) return { top: 0, height: baseRowH };
    const rows = superThread.children || [];
    let row = target;
    if (!rows.includes(row)) {
      row = target.closest(".say, .mine, .unread-sep, .time-sep, .day-sep");
    }
    let y = 0;
    for (const r of rows) {
      const h = rowHeightOf(r);
      if (r === row) return { top: y, height: h };
      y += h + 20;
    }
    return { top: 0, height: baseRowH };
  }
  function totalThreadHeight() {
    if (!superThread) return viewportHeight;
    let y = 0;
    for (const r of superThread.children || []) y += rowHeightOf(r) + 20;
    return Math.max(viewportHeight, y);
  }

  function makeEl(id = "", tagName = "DIV") {
    const listeners = new Map(), attrs = new Map(), styles = new Map();
    const el = {
      id, tagName, nodeType: 1, _className: "", _textOnly: "",
      value: "", hidden: false, disabled: false, checked: false, open: false, inert: false, tabIndex: 0,
      title: "", href: "",
      dataset: {}, children: [],
      _scrollTop: 0, clientHeight: viewportHeight, scrollWidth: 600, clientWidth: 600, offsetWidth: 600,
      get scrollTop() { return el._scrollTop; },
      set scrollTop(v) {
        const maxTop = Math.max(0, el.scrollHeight - el.clientHeight);
        el._scrollTop = Math.max(0, Math.min(maxTop, Number(v) || 0));
      },
      style: {
        transform: "", opacity: "", transition: "", overflowAnchor: "", willChange: "", width: "", height: "",
        setProperty(k, v) { styles.set(k, String(v)); },
        getPropertyValue(k) { return styles.get(k) || ""; },
        removeProperty(k) { styles.delete(k); },
      },
      get childNodes() { return el.children; },
      get childElementCount() { return el.children.length; },
      get offsetHeight() { return rowHeightOf(el); },
      get scrollHeight() {
        if (el.id === "super-scroller" || el.id === "super-thread") return totalThreadHeight();
        return Math.max(el.clientHeight, (el.children.length || 1) * baseRowH);
      },
      get isConnected() { return true; },
      get firstElementChild() { return el.children[0] || null; },
      get firstChild() { return el.children[0] || null; },
      get lastElementChild() { return el.children[el.children.length - 1] || null; },
      get nextElementSibling() {
        const p = el.parentElement;
        if (!p) return null;
        const idx = p.children.indexOf(el);
        return idx >= 0 ? (p.children[idx + 1] || null) : null;
      },
      get className() { return el._className; },
      set className(v) { el.classList._setFromString(v); },
      get textContent() {
        if (el.children.length) return el.children.map((c) => c.textContent).join("");
        return el._textOnly || "";
      },
      set textContent(v) { el.children = []; el._textOnly = String(v ?? ""); },
      get innerHTML() {
        if (el.children.length) return el.children.map((c) => c.outerHTML).join("");
        return el._textOnly || "";
      },
      set innerHTML(v) { parseHtmlInto(el, v); },
      get outerHTML() {
        const tag = el.tagName.toLowerCase();
        const parts = [];
        if (el.id) parts.push('id="' + escAttr(el.id) + '"');
        if (el._className) parts.push('class="' + escAttr(el._className) + '"');
        for (const [k, v] of attrs.entries()) {
          if (k === "id" || k === "class") continue;
          parts.push(k + '="' + escAttr(v) + '"');
        }
        for (const [dk, dv] of Object.entries(el.dataset)) {
          if (dv === undefined) continue;
          const ak = "data-" + dk.replace(/[A-Z]/g, (m) => "-" + m.toLowerCase());
          if (!attrs.has(ak)) parts.push(ak + '="' + escAttr(dv) + '"');
        }
        return (parts.length ? "<" + tag + " " + parts.join(" ") + ">" : "<" + tag + ">") + el.innerHTML + "</" + tag + ">";
      },
      get content() {
        if (el.tagName === "TEMPLATE") return { children: el.children, childNodes: el.children, get firstElementChild() { return el.children[0] || null; } };
        return el._metaContent || "";
      },
      set content(v) { el._metaContent = String(v ?? ""); },
      appendChild(child) {
        if (!child) return child;
        if (child.tagName === "FRAGMENT") { for (const sub of [...child.children]) el.appendChild(sub); return child; }
        if (child.parentElement) child.parentElement.removeChild(child);
        child.parentElement = el; child.parentNode = el;
        el.children.push(child);
        return child;
      },
      insertBefore(child, ref) {
        if (!child) return child;
        if (child.tagName === "FRAGMENT") { for (const sub of [...child.children]) el.insertBefore(sub, ref); return child; }
        if (child.parentElement) child.parentElement.removeChild(child);
        child.parentElement = el; child.parentNode = el;
        const idx = ref ? el.children.indexOf(ref) : -1;
        if (idx >= 0) el.children.splice(idx, 0, child);
        else el.children.push(child);
        return child;
      },
      removeChild(child) {
        const idx = el.children.indexOf(child);
        if (idx >= 0) { el.children.splice(idx, 1); child.parentElement = null; child.parentNode = null; }
        return child;
      },
      replaceChild(next, old) {
        const idx = el.children.indexOf(old);
        if (idx < 0) return old;
        if (next.parentElement) next.parentElement.removeChild(next);
        next.parentElement = el; next.parentNode = el;
        el.children[idx] = next;
        old.parentElement = null; old.parentNode = null;
        return old;
      },
      replaceChildren(...ns) {
        for (const c of el.children) { c.parentElement = null; c.parentNode = null; }
        el.children = [];
        for (const n of ns) if (n && typeof n === "object") el.appendChild(n);
      },
      remove() { if (el.parentElement) el.parentElement.removeChild(el); },
      append(...ns) { for (const n of ns) if (n && typeof n === "object") el.appendChild(n); },
      after() {},
      contains(target) { let cur = target; while (cur) { if (cur === el) return true; cur = cur.parentElement; } return false; },
      setAttribute(k, v) {
        const sv = String(v);
        if (k === "id") { el.id = sv; return; }
        if (k === "class") { el.className = sv; return; }
        if (k === "title") { el.title = sv; }
        attrs.set(k, sv);
        if (k.startsWith("data-")) {
          const dk = k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
          el.dataset[dk] = sv;
        }
      },
      getAttribute(k) {
        if (k === "id") return el.id || null;
        if (k === "class") return el._className || null;
        if (k === "title") return el.title || (attrs.has(k) ? attrs.get(k) : null);
        if (k.startsWith("data-")) {
          const dk = k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
          if (el.dataset[dk] !== undefined) return String(el.dataset[dk]);
        }
        return attrs.has(k) ? attrs.get(k) : null;
      },
      hasAttribute(k) { return el.getAttribute(k) !== null; },
      removeAttribute(k) {
        attrs.delete(k);
        if (k === "title") el.title = "";
        if (k.startsWith("data-")) {
          const dk = k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
          delete el.dataset[dk];
        }
      },
      matches(sel) { return matchesSimple(el, sel); },
      closest(sel) { let cur = el; while (cur) { if (matchesSimple(cur, sel)) return cur; cur = cur.parentElement; } return null; },
      querySelector(sel) {
        if (sel.startsWith(":scope >")) {
          const sub = sel.split(",").map((p) => p.trim().replace(/^:scope\s*>\s*/, "")).join(", ");
          return el.children.find((c) => matchesSimple(c, sub)) || null;
        }
        return walk(el, (n) => matchesSimple(n, sel));
      },
      querySelectorAll(sel) {
        if (sel.startsWith(":scope >")) {
          const sub = sel.split(",").map((p) => p.trim().replace(/^:scope\s*>\s*/, "")).join(", ");
          return el.children.filter((c) => matchesSimple(c, sub));
        }
        return collect(el, (n) => matchesSimple(n, sel));
      },
      addEventListener(type, fn) { if (!listeners.has(type)) listeners.set(type, []); listeners.get(type).push(fn); },
      removeEventListener(type, fn) { const arr = listeners.get(type); if (arr) listeners.set(type, arr.filter((f) => f !== fn)); },
      dispatchEvent(ev) { for (const fn of [...(listeners.get(ev.type) || [])]) fn(ev); },
      getAnimations() { return []; },
      scrollTo(arg) { el.scrollTop = typeof arg === "object" ? Number(arg.top) : Number(arg); },
      getBoundingClientRect() {
        if (el.id === "super-scroller") {
          return { top: 0, bottom: el.clientHeight, left: 0, right: el.clientWidth, width: el.clientWidth, height: el.clientHeight };
        }
        const geom = rowTopAndHeight(el);
        const top = geom.top - scroller.scrollTop;
        return { top, bottom: top + geom.height, left: 40, right: 560, width: 520, height: geom.height };
      },
      focus() {}, blur() {}, scrollIntoView() {}, showModal() { el.open = true; }, close() { el.open = false; },
    };
    el.classList = makeClassList(el);
    Object.defineProperties(el, {
      parentNode: { value: null, writable: true, enumerable: false, configurable: true },
      parentElement: { value: null, writable: true, enumerable: false, configurable: true },
    });
    return el;
  }

  const els = new Map();
  const getEl = (sel) => {
    if (!els.has(sel)) {
      const id = sel.startsWith("#") ? sel.slice(1) : sel;
      els.set(sel, makeEl(id, sel.includes("input") ? "TEXTAREA" : "DIV"));
    }
    return els.get(sel);
  };
  const body = makeEl("body", "BODY");
  const htmlEl = makeEl("html", "HTML");
  htmlEl.appendChild(body);
  const vCollie = getEl("#v-collie");
  scroller = makeEl("super-scroller", "DIV");
  superThread = getEl("#super-thread");
  const superWorking = getEl("#super-working");
  superWorking.hidden = true;
  scroller.appendChild(superThread);
  scroller.appendChild(superWorking);
  vCollie.appendChild(scroller);
  const superJump = getEl("#super-jump");
  const superJumpBadge = makeEl("super-jump-badge", "SPAN");
  superJump.appendChild(superJumpBadge);
  body.appendChild(vCollie);
  body.appendChild(superJump);
  for (const s of [
    "#app", "#login", "#super-composer", "#super-input", "#router-kind", "#router-status",
    "#router-queue", "#router-ctx", "#re-draft", "#crew", "#file-view",
    "#thread-drawer", "#td-body", "#td-list", "#td-title", "#td-meta", "#td-locate-root",
    "#td-input", "#td-send", "#td-workers", "#td-target", "#td-target-text", "#td-target-reset",
    "#td-close", "#td-scrim", "#td-handle", "#td-widen", "#np-threads-cnt", "#collie-threads-list",
    "#worker-drawer",
  ]) {
    const e = getEl(s);
    if (!e.parentElement) body.appendChild(e);
  }
  getEl("#re-draft").appendChild(makeEl("", "BUTTON"));
  getEl("#thread-drawer").hidden = true;
  getEl("#file-view").hidden = true;
  getEl("#worker-drawer").hidden = true;
  getEl("#login").hidden = true;
  getEl("#app").hidden = false;

  const ls = new Map([["collie.lang", JSON.stringify("zh")]]);
  const storage = {
    getItem(k) { return ls.has(k) ? ls.get(k) : null; },
    setItem(k, v) { ls.set(k, String(v)); },
    removeItem(k) { ls.delete(k); },
  };
  const document = {
    head: makeEl("head", "HEAD"),
    hidden: false, visibilityState: "visible",
    hasFocus() { return focused; },
    documentElement: htmlEl, body, title: "Collie", activeElement: null,
    getElementById(id) { return walk(htmlEl, (n) => n.id === id); },
    querySelector(sel) {
      if (sel === "#unread-sep") return walk(htmlEl, (n) => n.id === "unread-sep");
      if (sel.startsWith("#") && !sel.includes(" ") && !sel.includes("[") && !sel.includes(",")) return getEl(sel);
      if (sel === "#re-draft button") return getEl("#re-draft").firstElementChild;
      return walk(htmlEl, (n) => matchesSimple(n, sel));
    },
    querySelectorAll(sel) { return collect(htmlEl, (n) => matchesSimple(n, sel)); },
    createElement(tag) { return makeEl("", tag.toUpperCase()); },
    createTextNode(txt) { const n = makeEl("", "#TEXT"); n._textOnly = String(txt ?? ""); return n; },
    createDocumentFragment() { return makeEl("", "FRAGMENT"); },
    addEventListener(type, fn) { if (!docListeners.has(type)) docListeners.set(type, []); docListeners.get(type).push(fn); },
    removeEventListener() {},
  };

  function FakeDate(...args) {
    if (!(this instanceof FakeDate)) return new Date(fakeNow).toString();
    if (args.length === 0) return new Date(fakeNow);
    return new Date(...args);
  }
  FakeDate.now = () => fakeNow;
  FakeDate.parse = Date.parse;
  FakeDate.UTC = Date.UTC;
  FakeDate.prototype = Date.prototype;

  const ctx = {
    window: null, self: null, globalThis: null, document,
    innerWidth: 1440, innerHeight: 900, devicePixelRatio: 1, scrollTo() {},
    navigator: { userAgent: "Mozilla/5.0", language: "zh-CN", languages: ["zh-CN"] },
    location: { hash: "#/collie", origin: "http://127.0.0.1:7799", pathname: "/", search: "", hostname: "127.0.0.1", reload() {} },
    history: { replaceState() {}, pushState() {} },
    localStorage: storage, sessionStorage: storage,
    Date: FakeDate,
    performance: { now: () => fakeNow },
    CSS: { escape: (s) => String(s), supports: () => true },
    URLSearchParams, URL, AbortController,
    Event: class { constructor(t) { this.type = t; } },
    CustomEvent: function(t, o) { this.type = t; this.detail = o?.detail; },
    HTMLElement: { prototype: {} }, HTMLDialogElement: { prototype: {} },
    ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    EventSource: Object.assign(function() { this.readyState = 1; this.addEventListener = () => {}; this.close = () => {}; }, { OPEN: 1, CLOSED: 2 }),
    matchMedia: (q) => ({ matches: q === "(prefers-reduced-motion: reduce)" ? true : false, addEventListener() {} }),
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    requestAnimationFrame(fn) { const id = rafSeq++; rafQueue.push({ id, fn }); return id; },
    cancelAnimationFrame(id) { rafQueue = rafQueue.filter((r) => r.id !== id); },
    setTimeout(fn, ms = 0) { const id = timerSeq++; timers.set(id, { fn, at: fakeNow + Math.max(0, Number(ms) || 0) }); return id; },
    clearTimeout(id) { timers.delete(id); },
    setInterval(fn, ms = 1000) { const id = timerSeq++; timers.set(id, { fn, at: fakeNow + ms, interval: ms }); return id; },
    clearInterval(id) { timers.delete(id); },
    fetch: async () => ({ ok: true, status: 200, headers: { get: () => "application/json" }, json: async () => ({ ok: true }), text: async () => '{"ok":true}' }),
    confirm: () => true, console,
  };
  ctx.window = ctx; ctx.self = ctx; ctx.globalThis = ctx;
  ctx.addEventListener = (type, fn) => { if (!winListeners.has(type)) winListeners.set(type, []); winListeners.get(type).push(fn); };
  ctx.removeEventListener = () => {};
  ctx.dispatchEvent = () => {};

  vm.createContext(ctx);
  vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });
  vm.runInContext(cacheSrc, ctx, { filename: "web/cache.js" });
  const marker = "  boot();\n})();";
  const expose = [
    "  globalThis.__T = {",
    "    setView: (v) => { view = v; },",
    "    setReadCursorId: (id) => { readCursorId = id; },",
    "    setUnreadAnchorApplied: (v) => { unreadAnchorApplied = !!v; },",
    "    applyLiveSuper: (s, o) => applyLiveSuper(s, o),",
    "    renderSuper: (o) => renderSuper(o),",
    "    commitChatRead: (id, o) => commitChatRead(id, o),",
    "    getState: () => ({",
    "      readCursorId,",
    "      sessionUnreadMarkerId,",
    "      initialAnchorMode: collieInitialAnchor?.mode || '',",
    "      jumpReturnOrigin,",
    "      activeJump: activeJump ? { targetId: activeJump.targetId } : null,",
    "    }),",
    "  };",
    "})();",
  ].join("\n");
  vm.runInContext(appSrc.replace(marker, expose), ctx, { filename: "app.js" });

  function flushRAF() {
    for (let g = 0; g < 12 && rafQueue.length; g++) {
      const q = rafQueue; rafQueue = [];
      for (const item of q) item.fn(fakeNow);
    }
  }
  function advanceTime(ms) {
    const target = fakeNow + ms;
    for (let g = 0; g < 100; g++) {
      let nextId = null, nextT = null;
      for (const [id, t] of timers.entries()) {
        if (t.at <= target && (!nextT || t.at < nextT.at)) { nextId = id; nextT = t; }
      }
      if (!nextT) break;
      fakeNow = nextT.at;
      if (nextT.interval) nextT.at = fakeNow + nextT.interval;
      else timers.delete(nextId);
      nextT.fn();
      flushRAF();
    }
    fakeNow = target;
    flushRAF();
  }
  async function flushMicrotasks(n = 8) { for (let i = 0; i < n; i++) await Promise.resolve(); }
  function clickOn(target) {
    const ev = {
      type: "click", target, button: 0, detail: 1,
      defaultPrevented: false, propagationStopped: false,
      preventDefault() { this.defaultPrevented = true; },
      stopPropagation() { this.propagationStopped = true; },
    };
    let cur = target;
    while (cur && !ev.propagationStopped) { cur.dispatchEvent(ev); cur = cur.parentElement; }
    if (!ev.propagationStopped) {
      for (const fn of [...(docListeners.get("click") || [])]) fn(ev);
    }
    return ev;
  }

  ctx.__T.setView("collie");
  return { ctx, T: ctx.__T, document, scroller, superThread, superJump, flushRAF, advanceTime, flushMicrotasks, clickOn };
}

function mkEntry(id, role, text, extra = {}) {
  const n = Number(String(id).replace(/\D+/g, "")) || 1;
  return Object.assign({
    id, role, text,
    at: new Date(Date.parse("2026-12-15T09:00:00.000Z") + n * 60000).toISOString(),
  }, extra);
}

(async () => {
  // ─── 2. Unread Dock threshold: 0–1 unread sticks to bottom silently; >=2 unread docks with count & fades when read ───
  {
    const baseEntries = [
      mkEntry("e1", "user", "Morning status?"),
      mkEntry("e2", "collie", "All green so far."),
      mkEntry("e3", "user", "Check latency too."),
      mkEntry("e4", "collie", "Old reply."),
      mkEntry("e5", "collie", "Single new unread."),
    ];
    // 1 unread -> no #unread-sep, sticks to bottom
    const E1 = createEnv({ viewportHeight: 360 });
    E1.T.applyLiveSuper({
      router: { alive: true, status: "idle" },
      last_read_entry_id: "e4",
      entries: baseEntries,
      workers: [], pending: [], pinned: [],
    });
    E1.flushRAF();
    assert.equal(E1.T.getState().sessionUnreadMarkerId, "", "1 unread must not arm sessionUnreadMarkerId");
    assert.equal(E1.document.querySelector("#unread-sep"), null, "1 unread must not render #unread-sep");
    assert.equal(E1.T.getState().initialAnchorMode, "bottom", "1 unread must stick directly to bottom");
    assert.equal(E1.scroller.scrollTop, Math.max(0, E1.scroller.scrollHeight - E1.scroller.clientHeight), "1 unread scrollTop is at bottom");

    // 4 unread -> docks at #unread-sep above e5 with count copy (ZH & EN)
    const manyEntries = [
      ...baseEntries,
      mkEntry("e6", "collie", "Second unread update."),
      mkEntry("e7", "collie", "Third unread update."),
      mkEntry("e8", "collie", "Fourth unread update."),
    ];
    const E2 = createEnv({ viewportHeight: 340 });
    E2.T.applyLiveSuper({
      router: { alive: true, status: "idle" },
      last_read_entry_id: "e4",
      entries: manyEntries,
      workers: [], pending: [], pinned: [],
    });
    E2.flushRAF();
    const sep = E2.document.querySelector("#unread-sep");
    assert.ok(sep, ">= 2 unread must render #unread-sep");
    assert.equal(sep.dataset.firstUnread, "e5", "#unread-sep anchors above first unread e5");
    assert.equal(sep.dataset.unreadCount, "4", "#unread-sep records unread count 4");
    assert.ok(sep.querySelector(".unread-sep-dot"), "#unread-sep renders gentle dot");
    assert.equal(sep.querySelector(".unread-sep-txt")?.textContent, "以下 4 条新动态", "ZH copy shows 以下 4 条新动态");
    assert.equal(E2.T.getState().initialAnchorMode, "unread", "overflowing >= 2 unread docks in unread mode");
    assert.ok(E2.scroller.scrollTop < E2.scroller.scrollHeight - E2.scroller.clientHeight, "docked scrollTop is above bottom");

    // New 5th unread arrives -> patches #unread-sep in-place preserving exact DOM node
    E2.T.applyLiveSuper({
      router: { alive: true, status: "idle" },
      last_read_entry_id: "e4",
      entries: [...manyEntries, mkEntry("e9", "collie", "Fifth unread update.")],
      workers: [], pending: [], pinned: [],
    });
    E2.flushRAF();
    const sepAfter = E2.document.querySelector("#unread-sep");
    assert.equal(sepAfter === sep, true, "updating unread count patches #unread-sep DOM node in-place");
    assert.equal(sepAfter.querySelector(".unread-sep-txt")?.textContent, "以下 5 条新动态", "count updates live to 5");

    // EN copy check
    E2.ctx.CollieI18n.setLang("en");
    E2.T.renderSuper({ force: true });
    E2.flushRAF();
    assert.equal(E2.document.querySelector("#unread-sep .unread-sep-txt")?.textContent, "5 new below", "EN copy shows 5 new below");

    // Catching up read cursor adds .is-read without turning count into 0
    E2.ctx.CollieI18n.setLang("zh");
    E2.T.commitChatRead("e9", { immediate: true });
    E2.T.renderSuper({ force: true });
    E2.flushRAF();
    const sepRead = E2.document.querySelector("#unread-sep");
    assert.ok(sepRead && sepRead.classList.contains("is-read"), "caught-up #unread-sep gets .is-read");
    assert.equal(sepRead.querySelector(".unread-sep-txt")?.textContent, "以下 5 条新动态", "caught-up #unread-sep retains batch count label");
  }

  // ─── 3. Inline Reply 1px Threadlet: async Collie receipt + anti-jump anchor + click-to-jump + stage-return ───
  {
    const E = createEnv({ viewportHeight: 360, baseRowH: 110, replyExtraH: 30 });
    const entries = [
      mkEntry("e1", "user", "Kick off benchmark"),
      mkEntry("e2", "collie", "Gateway pool warmup finished at 96.4% reuse."),
      mkEntry("e3", "user", "What about cache shards?"),
      mkEntry("e4", "collie", "Shard locks split across 16 buckets cleanly."),
      mkEntry("e5", "user", "Check memory watermark"),
      mkEntry("e6", "collie", "RSS dropped 14.2% to 1.27 GB."),
      mkEntry("e7", "user", "Run integration flake loop"),
      mkEntry("e8", "collie", "20 consecutive runs green."),
      mkEntry("e9", "user", "Any doc lint issues?"),
      mkEntry("e10", "collie", "64 docs scanned, 3 deprecated examples found."),
      mkEntry("e11", "user", "Raise upstream timeout to 1500ms and recheck hit rate", {
        in_place: true,
        re: { entry: "e2", who: "Collie", text: "Gateway pool warmup finished" },
      }),
    ];

    E.T.applyLiveSuper({
      router: { alive: true, status: "idle" },
      last_read_entry_id: "e10",
      entries,
      workers: [], pending: [], pinned: [],
    });
    E.flushRAF();

    const msgE2 = E.superThread.querySelector('.msg.assistant[data-id="e2"]');
    const btnBefore = msgE2?.querySelector('button.inplace-receipt[data-focus-msg="e11"]');
    assert.ok(btnBefore, "e2 renders Row 1 button.inplace-receipt for in-place comment e11");
    assert.equal(msgE2.querySelector("a.inplace-reply"), null, "before Collie replies, no Row 2 a.inplace-reply exists");

    // Advance past initial boot anchor window, then user scrolls up to middle reading e6 (so e2 is ABOVE viewport!)
    E.advanceTime(2500);
    const msgE6 = E.superThread.querySelector('.msg.assistant[data-id="e6"]');
    const e6DocTop = msgE6.getBoundingClientRect().top + E.scroller.scrollTop;
    E.scroller.dispatchEvent({ type: "wheel", deltaY: -120 });
    E.scroller.scrollTop = e6DocTop - 48;
    E.scroller.dispatchEvent({ type: "scroll" });
    E.advanceTime(250);
    const e6ScreenTopBefore = msgE6.getBoundingClientRect().top;
    const scrollTopBefore = E.scroller.scrollTop;
    assert.ok(msgE2.getBoundingClientRect().bottom < 0, "e2 is strictly above the reading viewport");

    // Async Collie reply e12 arrives quoting e11 with Markdown noise -> mounts Row 2 on e2!
    const collieReply = mkEntry("e12", "collie", "### 复测完成\n\n已调至 **1500ms** 并完成复测，回源超时归零，\x60hit_rate\x60 稳定在 [94.8%](https://example.com)。", {
      re: { entry: "e11", who: "你", text: "Raise upstream timeout to 1500ms and recheck hit rate" },
    });
    E.T.applyLiveSuper({
      router: { alive: true, status: "idle" },
      last_read_entry_id: "e10",
      entries: [...entries, collieReply],
      workers: [], pending: [], pinned: [],
    });
    E.flushRAF();

    // 3a) Row 1 button DOM node preserved in-place; Row 2 mounted cleanly with stripped Markdown summary
    const btnAfter = msgE2.querySelector('button.inplace-receipt[data-focus-msg="e11"]');
    assert.equal(btnAfter === btnBefore, true, "mounting Collie reply preserves exact Row 1 button.inplace-receipt DOM node");
    const replyLink = msgE2.querySelector('a.inplace-reply[data-goto="e12"]');
    assert.ok(replyLink, "Row 2 a.inplace-reply automatically mounts pointing to e12");
    assert.ok(replyLink.querySelector(".ir-reply-ico"), "Row 2 includes monochrome bent-corner SVG arrow");
    assert.equal(replyLink.querySelector(".ir-reply-who")?.textContent, "Collie", "Row 2 shows Collie label");
    const sumText = replyLink.querySelector(".ir-reply-sum")?.textContent || "";
    assert.ok(sumText.includes("复测完成") && sumText.includes("1500ms") && sumText.includes("94.8%"), "Row 2 summary keeps clean text: " + sumText);
    assert.equal(/[#*\x60\[\]]/.test(sumText), false, "Row 2 summary strips Markdown noise: " + sumText);
    assert.ok(replyLink.querySelector(".ir-reply-time"), "Row 2 renders reply timestamp");
    assert.ok(replyLink.querySelector(".ir-reply-chev svg"), "Row 2 renders trailing chevron");

    // 3b) Anti-jump scroll compensation: e2 grew by +30px above viewport -> scrollTop compensated by +30px, e6 did not move!
    const e6ScreenTopAfter = msgE6.getBoundingClientRect().top;
    assert.equal(E.scroller.scrollTop - scrollTopBefore, 30, "scrollTop compensated by exact +30px height growth above viewport");
    assert.equal(e6ScreenTopAfter, e6ScreenTopBefore, "currently read message e6 stayed pixel-pinned without downward push");

    // 3c) Click a.inplace-reply on e2 -> jumps to e12, flashes e12, activates .super-jump.stage-return
    E.scroller.scrollTop = 0;
    const ev = E.clickOn(replyLink);
    await E.flushMicrotasks();
    E.flushRAF();
    await E.flushMicrotasks();
    E.flushRAF();
    assert.equal(ev.defaultPrevented, true, "clicking a.inplace-reply prevents default anchor jump");
    const msgE12 = E.superThread.querySelector('.msg.assistant[data-id="e12"]');
    assert.ok(msgE12, "target bottom reply e12 exists in stream");
    assert.equal(msgE12.classList.contains("flash"), true, "target bottom reply e12 receives flash highlight");
    assert.ok(E.T.getState().jumpReturnOrigin, "clicking a.inplace-reply records jumpReturnOrigin");
    assert.equal(E.superJump.classList.contains("stage-return"), true, ".super-jump enters stage-return for one-tap return");
  }

  console.log("ALL_FEED_UX_UNREAD_DOCK_AND_THREADLET_TESTS_OK");
})().catch((err) => { console.error(err); process.exit(1); });
`

	out, err := runNodeScript(t, "", script, appJSPath, appCSSPath)
	if err != nil {
		t.Fatalf("feed ux unread dock & threadlet test failed: %v\n%s", err, string(out))
	}
	t.Log(string(out))
}
