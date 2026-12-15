package web

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInlineCiteInputAndHashAutocomplete(t *testing.T) {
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
const htmlSrc = fs.readFileSync(path.join(process.cwd(), "index.html"), "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const cacheSrc = fs.readFileSync(path.join(process.cwd(), "cache.js"), "utf8");
const demoCssSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.css"), "utf8");
const demoJsSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.js"), "utf8");
const demoHtmlSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "index.html"), "utf8");
const demoI18nSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "i18n.js"), "utf8");

// ─── 1. Static HTML, CSS, i18n & docs/demo parity contracts ───
for (const [name, src] of [["web/index.html", htmlSrc], ["docs/demo/index.html", demoHtmlSrc]]) {
  assert.equal(src.includes('id="cite-suggest"'), true, name + ": must include #cite-suggest listbox container");
  assert.equal(src.includes('role="listbox"'), true, name + ": #cite-suggest must use listbox semantics");
}
for (const [name, src] of [["web/app.css", cssSrc], ["docs/demo/app.css", demoCssSrc]]) {
  assert.equal(src.includes("--z-cite-suggest:"), true, name + ": must declare --z-cite-suggest token");
  assert.equal(src.includes("z-index: var(--z-cite-suggest)"), true, name + ": .cite-suggest must use --z-cite-suggest token");
  assert.equal(src.includes(".cite-suggest-item"), true, name + ": must style .cite-suggest-item");
  assert.equal(src.includes("min-height: 44px"), true, name + ": mobile/coarse touch target must reach 44px");
  assert.equal(src.includes(':root[data-theme="dark"] .cite-suggest'), true, name + ": must style dark theme .cite-suggest");
  assert.equal(src.includes("#super-composer:has(.cite-suggest:not([hidden])) .super-jump"), true, name + ": must hide #super-jump while #cite-suggest is open");
}
assert.equal(demoJsSrc.includes("initSuperCiteSuggest"), true, "docs/demo/app.js must include initSuperCiteSuggest");
assert.equal(demoJsSrc.includes("cite-act-btn"), true, "docs/demo/app.js must include .cite-act-btn");
assert.equal(demoI18nSrc === i18nSrc, true, "docs/demo/i18n.js must stay byte-identical to web/i18n.js");

function createEnv(opts = {}) {
  let fakeNow = Date.parse("2026-12-14T03:50:00.000Z");
  let timerSeq = 1;
  let rafSeq = 1;
  const timers = new Map();
  let rafQueue = [];
  const docListeners = new Map();
  const apiCalls = [];
  let submitCount = 0;
  let focusCalls = 0;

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
      const isSelfClose = hm[4] === "/" || tag === "IMG" || tag === "INPUT" || tag === "BR" || tag === "HR" || tag === "PATH" || tag === "CIRCLE" || tag === "RECT";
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
      }
      stack[stack.length - 1].appendChild(node);
      if (!isSelfClose) stack.push(node);
    }
  }
  function matchesSimple(node, sel) {
    if (!node || !sel) return false;
    for (const rawPart of sel.split(",")) {
      const part = rawPart.trim();
      if (!part || part.includes(":hover")) continue;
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
      const notHidden = rest.includes(":not([hidden])");
      if (notHidden) {
        if (node.hidden) ok = false;
        rest = rest.replace(/:not\(\[hidden\]\)/g, "");
      }
      const attrs = [];
      rest = rest.replace(/\[([^\]]+)\]/g, (_, inner) => { attrs.push(inner); return ""; });
      const idM = rest.match(/#([a-zA-Z0-9_-]+)/);
      if (idM) { if (node.id !== idM[1]) ok = false; rest = rest.replace(idM[0], ""); }
      const classes = [];
      rest = rest.replace(/\.([a-zA-Z0-9_-]+)/g, (_, c) => { classes.push(c); return ""; });
      const tag = rest.trim().toUpperCase();
      if (tag && tag !== "*" && node.tagName !== tag) ok = false;
      for (const c of classes) if (!node.classList.contains(c)) ok = false;
      for (const a of attrs) {
        const eq = a.indexOf("=");
        if (eq < 0) { if (!node.hasAttribute(a)) ok = false; }
        else {
          const k = a.slice(0, eq).trim();
          const want = a.slice(eq + 1).trim().replace(/^["']|["']$/g, "");
          if (node.getAttribute(k) !== want) ok = false;
        }
      }
      if (ok) return true;
    }
    return false;
  }
  function walk(node, fn) {
    if (!node) return null;
    for (const c of node.children) {
      if (fn(c)) return c;
      const hit = walk(c, fn);
      if (hit) return hit;
    }
    return null;
  }
  function collect(node, fn, out = []) {
    if (!node) return out;
    for (const c of node.children) {
      if (fn(c)) out.push(c);
      collect(c, fn, out);
    }
    return out;
  }
  function serializeNode(node) {
    if (!node) return "";
    const tag = (node.tagName || "div").toLowerCase();
    const attrs = [];
    if (node.id) attrs.push('id="' + escAttr(node.id) + '"');
    if (node._className) attrs.push('class="' + escAttr(node._className) + '"');
    for (const [k, v] of Object.entries(node._attrs)) {
      if (k === "id" || k === "class") continue;
      attrs.push(k + '="' + escAttr(v) + '"');
    }
    const inner = node.children.length ? node.children.map(serializeNode).join("") : (node._textOnly || "");
    return "<" + tag + (attrs.length ? " " + attrs.join(" ") : "") + ">" + inner + "</" + tag + ">";
  }

  function makeEl(id = "", tagName = "DIV") {
    const listeners = new Map();
    const el = {
      id, tagName, nodeType: 1,
      children: [],
      dataset: {},
      _attrs: {},
      _className: "",
      _textOnly: "",
      style: { height: "", setProperty() {}, removeProperty() {} },
      hidden: false,
      value: "",
      selectionStart: 0,
      selectionEnd: 0,
      scrollTop: 0,
      scrollLeft: 0,
      clientWidth: 960,
      clientHeight: 600,
      offsetHeight: 40,
      offsetWidth: 520,
      get scrollHeight() {
        if (el === superInput) {
          const lines = Math.max(1, String(el.value || "").split("\n").length + Math.floor(String(el.value || "").length / 36));
          return 24 + lines * 22;
        }
        return Math.max(600, el.children.length * 140);
      },
      get isConnected() {
        let p = el;
        while (p) { if (p === htmlEl) return true; p = p.parentElement; }
        return false;
      },
      get childNodes() { return el.children; },
      get firstElementChild() { return el.children[0] || null; },
      get firstChild() { return el.children[0] || null; },
      get lastElementChild() { return el.children[el.children.length - 1] || null; },
      get nextElementSibling() {
        const p = el.parentElement;
        if (!p) return null;
        const i = p.children.indexOf(el);
        return i >= 0 && i + 1 < p.children.length ? p.children[i + 1] : null;
      },
      get className() { return el._className; },
      set className(v) { el.classList._setFromString(v); },
      get title() { return el._attrs.title || ""; },
      set title(v) { el.setAttribute("title", String(v || "")); },
      get innerHTML() { return el.children.length ? el.children.map(serializeNode).join("") : (el._textOnly || ""); },
      set innerHTML(v) { parseHtmlInto(el, v); },
      get textContent() {
        if (el.children.length) return el.children.map((c) => c.textContent).join("");
        return el._textOnly || "";
      },
      set textContent(v) { el.children = []; el._textOnly = String(v ?? ""); },
      setAttribute(k, v) {
        const key = String(k), val = String(v ?? "");
        el._attrs[key] = val;
        if (key === "id") el.id = val;
        else if (key === "class") el.classList._setFromString(val);
        else if (key === "hidden") el.hidden = true;
        else if (key.startsWith("data-")) {
          const camel = key.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
          el.dataset[camel] = val;
        }
      },
      getAttribute(k) {
        const key = String(k);
        if (key === "id") return el.id || null;
        if (key === "class") return el._className || null;
        if (key === "hidden") return el.hidden ? "" : null;
        return Object.prototype.hasOwnProperty.call(el._attrs, key) ? el._attrs[key] : null;
      },
      hasAttribute(k) { return el.getAttribute(k) !== null; },
      removeAttribute(k) {
        const key = String(k);
        delete el._attrs[key];
        if (key === "hidden") el.hidden = false;
        if (key.startsWith("data-")) {
          const camel = key.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
          delete el.dataset[camel];
        }
      },
      appendChild(child) {
        if (!child) return child;
        if (child.tagName === "FRAGMENT") {
          for (const g of child.children.slice()) el.appendChild(g);
          child.children = [];
          return child;
        }
        if (child.parentElement) child.parentElement.removeChild(child);
        child.parentElement = el;
        child.parentNode = el;
        el.children.push(child);
        return child;
      },
      append(...nodes) {
        for (const n of nodes) {
          if (typeof n === "string") el._textOnly += n;
          else if (n && n.nodeType === 3) el._textOnly += n.textContent || "";
          else if (n) el.appendChild(n);
        }
      },
      contains(other) {
        let cur = other;
        while (cur) { if (cur === el) return true; cur = cur.parentElement; }
        return false;
      },
      insertBefore(child, ref) {
        if (!ref) return el.appendChild(child);
        if (child.parentElement) child.parentElement.removeChild(child);
        const i = el.children.indexOf(ref);
        if (i < 0) return el.appendChild(child);
        child.parentElement = el;
        child.parentNode = el;
        el.children.splice(i, 0, child);
        return child;
      },
      removeChild(child) {
        const i = el.children.indexOf(child);
        if (i >= 0) el.children.splice(i, 1);
        child.parentElement = null;
        child.parentNode = null;
        return child;
      },
      replaceChild(next, old) {
        const i = el.children.indexOf(old);
        if (i < 0) return old;
        if (next.parentElement) next.parentElement.removeChild(next);
        next.parentElement = el;
        next.parentNode = el;
        old.parentElement = null;
        old.parentNode = null;
        el.children.splice(i, 1, next);
        return old;
      },
      replaceChildren(...nodes) {
        for (const c of el.children.slice()) el.removeChild(c);
        for (const n of nodes) {
          if (typeof n === "string") el._textOnly += n;
          else if (n && n.nodeType === 3) el._textOnly += n.textContent || "";
          else if (n) el.appendChild(n);
        }
      },
      remove() { if (el.parentElement) el.parentElement.removeChild(el); },
      matches(sel) { return matchesSimple(el, sel); },
      closest(sel) {
        let cur = el;
        while (cur) { if (matchesSimple(cur, sel)) return cur; cur = cur.parentElement; }
        return null;
      },
      querySelector(sel) { return walk(el, (n) => matchesSimple(n, sel)); },
      querySelectorAll(sel) { return collect(el, (n) => matchesSimple(n, sel)); },
      addEventListener(type, fn) {
        if (!listeners.has(type)) listeners.set(type, []);
        listeners.get(type).push(fn);
      },
      removeEventListener(type, fn) {
        const arr = listeners.get(type);
        if (arr) listeners.set(type, arr.filter((x) => x !== fn));
      },
      dispatchEvent(ev) {
        if (!ev.target) ev.target = el;
        if (!ev.preventDefault) ev.preventDefault = () => { ev.defaultPrevented = true; };
        if (!ev.stopPropagation) ev.stopPropagation = () => { ev.propagationStopped = true; };
        if (!ev.stopImmediatePropagation) ev.stopImmediatePropagation = () => { ev.immediateStopped = true; ev.propagationStopped = true; };
        for (const fn of (listeners.get(ev.type) || []).slice()) {
          fn.call(el, ev);
          if (ev.immediateStopped) break;
        }
        return !ev.defaultPrevented;
      },
      setSelectionRange(s, e) {
        el.selectionStart = s;
        el.selectionEnd = e;
      },
      requestSubmit() {
        submitCount++;
        el.dispatchEvent({ type: "submit", target: el });
      },
      focus() {
        document.activeElement = el;
        if (el === superInput) focusCalls++;
      },
      blur() {
        if (document.activeElement === el) document.activeElement = null;
        el.dispatchEvent({ type: "blur", target: el });
      },
      getBoundingClientRect() { return { top: 0, bottom: 60, left: 0, right: 600, width: 600, height: 60 }; },
      getAnimations() { return []; },
      scrollIntoView() {}, showModal() { el.open = true; }, close() { el.open = false; },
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
      const tag = sel.includes("input") ? "TEXTAREA" : sel === "#super-composer" ? "FORM" : "DIV";
      els.set(sel, makeEl(id, tag));
    }
    return els.get(sel);
  };
  const body = makeEl("body", "BODY");
  const htmlEl = makeEl("html", "HTML");
  htmlEl.appendChild(body);
  const vCollie = getEl("#v-collie");
  const scroller = makeEl("super-scroller", "DIV");
  const superThread = getEl("#super-thread");
  const superWorking = getEl("#super-working");
  superWorking.hidden = true;
  scroller.appendChild(superThread);
  scroller.appendChild(superWorking);
  vCollie.appendChild(scroller);

  const superComposer = getEl("#super-composer");
  const superJump = getEl("#super-jump");
  superJump.hidden = true;
  const superJumpBadge = getEl("#super-jump-badge");
  superJumpBadge.hidden = true;
  superJump.appendChild(superJumpBadge);
  const pendingWrap = getEl("#pending-wrap");
  const pendingList = getEl("#pending-list");
  const pendingBar = getEl("#pending-bar");
  pendingWrap.appendChild(pendingList);
  pendingWrap.appendChild(pendingBar);
  const citeSuggestWrap = getEl("#cite-suggest-wrap");
  const citeSuggest = getEl("#cite-suggest");
  citeSuggest.hidden = true;
  citeSuggestWrap.appendChild(citeSuggest);
  const cbox = makeEl("", "DIV");
  cbox.className = "cbox";
  const reDraft = getEl("#re-draft");
  reDraft.hidden = true;
  const reWho = makeEl("", "SPAN"); reWho.className = "re-who";
  const reTopic = makeEl("", "SPAN"); reTopic.className = "re-topic";
  const reT = makeEl("", "SPAN"); reT.className = "re-t";
  const reBtnClose = makeEl("", "BUTTON");
  reDraft.appendChild(reWho); reDraft.appendChild(reTopic); reDraft.appendChild(reT); reDraft.appendChild(reBtnClose);
  const superInput = getEl("#super-input");
  const sendBtn = makeEl("", "BUTTON");
  sendBtn.className = "send";
  cbox.appendChild(reDraft);
  cbox.appendChild(superInput);
  cbox.appendChild(sendBtn);
  superComposer.appendChild(superJump);
  superComposer.appendChild(pendingWrap);
  superComposer.appendChild(citeSuggestWrap);
  superComposer.appendChild(cbox);
  vCollie.appendChild(superComposer);
  body.appendChild(vCollie);

  for (const s of [
    "#app", "#login", "#router-kind", "#router-status", "#router-queue", "#router-ctx",
    "#crew", "#file-view", "#thread-drawer", "#td-title", "#td-meta", "#td-locate-root",
    "#td-input", "#td-send", "#td-workers", "#td-target", "#td-target-text", "#td-target-reset",
    "#td-close", "#td-scrim", "#td-handle", "#td-widen", "#np-threads-cnt", "#collie-threads-list",
  ]) {
    const e = getEl(s);
    if (!e.parentElement) body.appendChild(e);
  }
  getEl("#file-view").hidden = true;
  getEl("#thread-drawer").hidden = true;
  getEl("#login").hidden = true;
  getEl("#app").hidden = false;

  const lang = opts.lang || "zh";
  const ls = new Map([["collie.lang", JSON.stringify(lang)]]);
  const storage = {
    getItem(k) { return ls.has(k) ? ls.get(k) : null; },
    setItem(k, v) { ls.set(k, String(v)); },
    removeItem(k) { ls.delete(k); },
  };
  const document = {
    head: makeEl("head", "HEAD"),
    hidden: false, visibilityState: "visible", documentElement: htmlEl, body,
    title: "Collie", activeElement: null,
    hasFocus: () => true,
    getElementById(id) { return getEl("#" + id); },
    querySelector(sel) {
      if (sel.startsWith("#") && !sel.includes(" ") && !sel.includes("[") && !sel.includes(",")) return getEl(sel);
      if (sel === "#re-draft button") return reBtnClose;
      return walk(htmlEl, (n) => matchesSimple(n, sel));
    },
    querySelectorAll(sel) { return collect(htmlEl, (n) => matchesSimple(n, sel)); },
    createElement(tag) {
      const node = makeEl("", tag.toUpperCase());
      if (node.tagName === "TEMPLATE") {
        node.content = makeEl("", "FRAGMENT");
        Object.defineProperty(node, "innerHTML", {
          get() { return node.content.innerHTML; },
          set(v) { parseHtmlInto(node.content, v); },
        });
      }
      return node;
    },
    createTextNode(txt) { return { nodeType: 3, textContent: String(txt ?? "") }; },
    createDocumentFragment() { return makeEl("", "FRAGMENT"); },
    addEventListener(type, fn) {
      if (!docListeners.has(type)) docListeners.set(type, []);
      docListeners.get(type).push(fn);
    },
    removeEventListener() {},
    dispatchEvent(ev) {
      for (const fn of (docListeners.get(ev.type) || []).slice()) fn(ev);
      return true;
    },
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
    navigator: { userAgent: "Mozilla/5.0", language: lang === "en" ? "en-US" : "zh-CN", languages: [lang === "en" ? "en-US" : "zh-CN"] },
    location: { hash: "#/collie", origin: "http://127.0.0.1:7788", pathname: "/", search: "", hostname: "127.0.0.1", reload() {} },
    history: { replaceState() {}, pushState() {} },
    localStorage: storage, sessionStorage: storage,
    Date: FakeDate,
    performance: { now: () => fakeNow },
    // Force JS mirror fallback path for grow() so textarea height updates are directly observable in VM tests.
    CSS: { escape: (s) => String(s), supports: (prop) => prop === "field-sizing" ? false : true },
    URLSearchParams, URL, AbortController,
    Event: class { constructor(t) { this.type = t; } },
    CustomEvent: function(t, o) { this.type = t; this.detail = o?.detail; },
    HTMLElement: { prototype: {} }, HTMLDialogElement: { prototype: {} },
    ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    EventSource: Object.assign(function() { this.readyState = 1; this.addEventListener = () => {}; this.close = () => {}; }, { OPEN: 1, CLOSED: 2 }),
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    getComputedStyle: () => ({
      boxSizing: "border-box", fontFamily: "sans-serif", fontSize: "14px", fontWeight: "400", fontStyle: "normal",
      letterSpacing: "normal", paddingTop: "12px", paddingRight: "16px", paddingBottom: "4px", paddingLeft: "16px",
      borderTopWidth: "0px", borderRightWidth: "0px", borderBottomWidth: "0px", borderLeftWidth: "0px", borderStyle: "none",
      lineHeight: "21px", textIndent: "0px", wordBreak: "normal", overflowWrap: "break-word", whiteSpace: "pre-wrap",
      minHeight: "44px", getPropertyValue: () => "",
    }),
    requestAnimationFrame(fn) { const id = rafSeq++; rafQueue.push({ id, fn }); return id; },
    cancelAnimationFrame(id) { rafQueue = rafQueue.filter((r) => r.id !== id); },
    setTimeout(fn, ms = 0) { const id = timerSeq++; timers.set(id, { fn, at: fakeNow + Math.max(0, Number(ms) || 0), interval: null }); return id; },
    clearTimeout(id) { timers.delete(id); },
    setInterval(fn, ms = 1000) { const id = timerSeq++; const step = Math.max(1, Number(ms) || 1000); timers.set(id, { fn, at: fakeNow + step, interval: step }); return id; },
    clearInterval(id) { timers.delete(id); },
    fetch: async (url, init = {}) => {
      apiCalls.push({ url: String(url), method: init.method || (init.body ? "POST" : "GET") });
      return {
        ok: true, status: 200,
        headers: { get: () => "application/json" },
        json: async () => ({ ok: true }), text: async () => '{"ok":true}',
      };
    },
    confirm: () => true,
    console,
  };
  ctx.window = ctx; ctx.self = ctx; ctx.globalThis = ctx;
  ctx.window.addEventListener = () => {};
  ctx.window.removeEventListener = () => {};
  ctx.window.dispatchEvent = () => {};

  vm.createContext(ctx);
  vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });
  vm.runInContext(cacheSrc, ctx, { filename: "web/cache.js" });
  const marker = "  boot();\n})();";
  const expose = [
    "  globalThis.__T = {",
    "    setView: (v) => { view = v; },",
    "    applyLiveSuper: (s, o) => applyLiveSuper(s, o),",
    "    renderSuper: (o) => renderSuper(o),",
    "    md: (s, o) => md(s, o),",
    "    parseUserParts: (s) => parseUserParts(s),",
    "    setReply: (e, o) => setReply(e, o),",
    "    getReplyTo: () => replyTo,",
    "    setPendingOpen: (v) => { pendingOpen = !!v; renderPendingBar(); },",
    "    getPendingOpen: () => pendingOpen,",
    "    sanitizeCiteLabel: (s) => sanitizeCiteLabel(s),",
    "    clipCiteLabel: (s, u) => clipCiteLabel(s, u),",
    "    buildCiteShortLabel: (e, o) => buildCiteShortLabel(e, o),",
    "    insertCiteTokenIntoValue: (v, s, e, l, id, o) => insertCiteTokenIntoValue(v, s, e, l, id, o),",
    "    extractHashCiteTrigger: (v, s, e) => extractHashCiteTrigger(v, s, e),",
    "    rankCiteCandidates: (es, q, o) => rankCiteCandidates(es, q, o),",
    "    isSuperCiteSuggestOpen: () => isSuperCiteSuggestOpen(),",
    "    getCiteSuggestState: () => ({ open: citeSuggestState.open, activeIdx: citeSuggestState.activeIdx, count: citeSuggestState.items.length, ids: citeSuggestState.items.map((x) => x.id) }),",
    "    setLang: (l) => { if (typeof window.CollieI18n?.setLang === 'function') window.CollieI18n.setLang(l); else ls.set('collie.lang', JSON.stringify(l)); },",
    "    composerMenus: () => window.__collieComposerMenus,",
    "  };",
    "})();",
  ].join("\n");
  assert.equal(appSrc.includes(marker), true, "failed to locate boot() marker");
  vm.runInContext(appSrc.replace(marker, expose), ctx, { filename: "app.js" });

  function flushRAF() {
    for (let guard = 0; guard < 12 && rafQueue.length; guard++) {
      const q = rafQueue;
      rafQueue = [];
      for (const item of q) item.fn(fakeNow);
    }
  }
  function clickOn(target) {
    const ev = {
      type: "click", target, button: 0, detail: 1,
      defaultPrevented: false, propagationStopped: false, immediateStopped: false,
      preventDefault() { this.defaultPrevented = true; },
      stopPropagation() { this.propagationStopped = true; },
      stopImmediatePropagation() { this.immediateStopped = true; this.propagationStopped = true; },
    };
    let cur = target;
    while (cur && !ev.propagationStopped) {
      cur.dispatchEvent(ev);
      cur = cur.parentElement;
    }
    if (!ev.propagationStopped) {
      for (const fn of (docListeners.get("click") || []).slice()) fn(ev);
    }
    return ev;
  }
  function fireDoc(type, target, extra = {}) {
    const ev = {
      type, target,
      defaultPrevented: false, propagationStopped: false,
      preventDefault() { this.defaultPrevented = true; },
      stopPropagation() { this.propagationStopped = true; },
      ...extra,
    };
    for (const fn of (docListeners.get(type) || []).slice()) fn(ev);
    return ev;
  }
  function typeInput(val, caret = val.length, caretEnd = caret, extra = {}) {
    superInput.value = val;
    superInput.selectionStart = caret;
    superInput.selectionEnd = caretEnd;
    superInput.dispatchEvent({ type: "input", target: superInput, ...extra });
  }
  function keydownInput(key, extra = {}) {
    const ev = {
      type: "keydown", key, target: superInput, timeStamp: fakeNow,
      shiftKey: false, metaKey: false, ctrlKey: false, altKey: false, isComposing: false, keyCode: 0,
      defaultPrevented: false, propagationStopped: false, immediateStopped: false,
      preventDefault() { this.defaultPrevented = true; },
      stopPropagation() { this.propagationStopped = true; },
      stopImmediatePropagation() { this.immediateStopped = true; this.propagationStopped = true; },
      ...extra,
    };
    superInput.dispatchEvent(ev);
    return ev;
  }

  return {
    T: ctx.__T, ctx, document, body, superThread, superComposer, superInput, citeSuggest, reDraft,
    apiCalls, flushRAF, clickOn, fireDoc, typeInput, keydownInput,
    getSubmitCount: () => submitCount,
    getFocusCalls: () => focusCalls,
    advanceNow: (ms) => { fakeNow += ms; },
    getNow: () => fakeNow,
    makeEl,
  };
}

// ─── 2. Pure auto-label sanitization, clipping & syntax safety tests ───
{
  const E = createEnv();
  const { T } = E;

  // Strip syntax-breaking chars [, ], (, ), \, newlines, markdown
  const clean1 = T.sanitizeCiteLabel("### **PR [37] (iOS)**\n\x60修复\x60 [链接](https://example.com)");
  assert.equal(/[\[\]()\\\n\r]/.test(clean1), false, "sanitizeCiteLabel must remove all syntax-breaking chars");
  assert.equal(clean1.includes("PR 37 iOS"), true, "sanitizeCiteLabel keeps readable core text");
  assert.equal(clean1.includes("链接"), true, "sanitizeCiteLabel unwraps markdown links");

  // Topic priority & natural 6-12 char clipping
  assert.equal(
    T.buildCiteShortLabel({ id: "e1042", role: "collie", topic: "v0.4.13 发布", text: "很长的正文内容在这里" }, { resolveTopic: false }),
    "v0.4.13 发布",
    "prefers explicit clean topic"
  );
  assert.equal(
    T.buildCiteShortLabel({ id: "e1043", role: "collie", topic: "PR [37] (iOS)\n修复", text: "正文" }, { resolveTopic: false }),
    "PR 37 iOS 修复",
    "sanitizes syntax-breaking chars in topic"
  );
  const clippedClause = T.buildCiteShortLabel({
    id: "e1044", role: "collie",
    text: "收到！先把 \x60orders\x60 复合索引的上线窗口排到今晚 23:00，用 \x60CONCURRENTLY\x60 建索引避免锁表。",
  }, { resolveTopic: false });
  assert.equal(/[\[\]()\\\n\r]/.test(clippedClause), false, "clipped body label is syntax-safe");
  assert.equal(clippedClause.startsWith("收到"), false, "strips leading pure ack phrase");
  assert.equal(clippedClause.length >= 6 && clippedClause.length <= 24, true, "clipped label stays compact (got: " + clippedClause + ")");

  // Preserves --flag prefix (not stripped as list bullet)
  const flagLbl = T.buildCiteShortLabel({
    id: "e1045", role: "collie", options: ["保留", "删除"],
    text: "--legacy-socket 怎么处理？",
  }, { resolveTopic: false });
  assert.equal(flagLbl.startsWith("--legacy-socket"), true, "preserves CLI flag leading dashes: " + flagLbl);

  // Fallbacks for unusable / media / code / noise entries
  assert.equal(T.buildCiteShortLabel({ id: "e1046", role: "collie", text: "\x60\x60\x60go\nfunc main(){}\n\x60\x60\x60" }, { resolveTopic: false }), "代码片段");
  assert.equal(T.buildCiteShortLabel({ id: "e1047", role: "user", text: "[image:/tmp/a.png]" }, { resolveTopic: false }), "图片消息");
  assert.equal(T.buildCiteShortLabel({ id: "e1048", role: "collie", text: "  [ ] ( ) \n  " }, { resolveTopic: false }), "历史消息");
  assert.equal(T.buildCiteShortLabel({ id: "e1049", role: "collie", options: ["A"], text: " [ ] ( ) " }, { resolveTopic: false }), "待拍板消息");

  // Round-trip safety: generated [label](#eID) MUST parse as .cite-pill in both md() and parseUserParts()
  const builtToken = "[" + clean1.slice(0, 12) + "](#e1042)";
  assert.equal(T.md("看看 " + builtToken).includes('a class="cite-pill"'), true, "sanitized token renders as .cite-pill in md()");
  assert.equal(T.parseUserParts("看看 " + builtToken).textHtml.includes('a class="cite-pill"'), true, "sanitized token renders as .cite-pill in parseUserParts()");
}

// ─── 3. Pure insertion spacing & caret math ───
{
  const E = createEnv();
  const { T } = E;
  const r1 = T.insertCiteTokenIntoValue("", 0, 0, "周四冻结", "e1042");
  assert.equal(r1.value, "[周四冻结](#e1042) ");
  assert.equal(r1.caret, r1.value.length);

  const r2 = T.insertCiteTokenIntoValue(r1.value, r1.caret, r1.caret, "旧参数弃用", "e1044");
  assert.equal(r2.value, "[周四冻结](#e1042) [旧参数弃用](#e1044) ", "consecutive insert avoids double space");
  assert.equal(r2.caret, r2.value.length);

  const r3 = T.insertCiteTokenIntoValue("请看前文", 4, 4, "周四冻结", "e1042");
  assert.equal(r3.value, "请看前文 [周四冻结](#e1042) ", "adds gentle space after non-whitespace");

  const r4 = T.insertCiteTokenIntoValue("前文 后文", 2, 2, "周四冻结", "e1042");
  assert.equal(r4.value, "前文 [周四冻结](#e1042) 后文", "avoids duplicate space before existing trailing space");
  assert.equal(r4.value.slice(r4.caret), "后文", "caret lands right after the space before 后文");

  const r5 = T.insertCiteTokenIntoValue("（", 1, 1, "周四冻结", "e1042");
  assert.equal(r5.value, "（[周四冻结](#e1042) ", "no extra space after opening bracket");

  const r6 = T.insertCiteTokenIntoValue("合并处理这两项：", 8, 8, "周四冻结", "e1042");
  assert.equal(r6.value, "合并处理这两项：[周四冻结](#e1042) ", "no redundant space after CJK fullwidth colon");
}

// ─── 4. Pure # trigger detection (anti-false-trigger iron rules) ───
{
  const E = createEnv();
  const { T } = E;
  assert.deepEqual({ ...T.extractHashCiteTrigger("#", 1) }, { start: 0, end: 1, query: "" });
  assert.deepEqual({ ...T.extractHashCiteTrigger("看下 #中启", 6) }, { start: 3, end: 6, query: "中启" });
  assert.deepEqual({ ...T.extractHashCiteTrigger("第一行\n#PR37", 9) }, { start: 4, end: 9, query: "PR37" });
  assert.deepEqual({ ...T.extractHashCiteTrigger("看下 #中启 后文", 6) }, { start: 3, end: 6, query: "中启" });
  assert.equal(T.extractHashCiteTrigger("# ", 2), null, "space after # (Markdown heading) must dismiss");
  assert.equal(T.extractHashCiteTrigger("# 标题", 4), null, "Markdown H1 heading must not trigger");
  assert.equal(T.extractHashCiteTrigger("##", 2), null, "Markdown H2 ## must not trigger");
  assert.equal(T.extractHashCiteTrigger("###", 3), null, "Markdown H3 ### must not trigger");
  assert.equal(T.extractHashCiteTrigger("#\n", 2), null, "newline after # must dismiss");
  assert.equal(T.extractHashCiteTrigger("[短标签](#e1042", 12), null, "inside markdown link (#eID must not trigger");
  assert.equal(T.extractHashCiteTrigger("https://example.com/#sec", 24), null, "URL fragment must not trigger");
  assert.equal(T.extractHashCiteTrigger("foo#bar", 7), null, "mid-word # must not trigger");
  assert.equal(T.extractHashCiteTrigger("/#foo", 5), null, "immediately after / must not trigger");
  assert.equal(T.extractHashCiteTrigger("#中启", 1, 3), null, "non-collapsed selection must not trigger");
}

// ─── 5. End-to-end integration: message button click, multi-insert, # suggest, keyboard, IME, touch & / mutual exclusion ───
{
  const E = createEnv({ lang: "zh" });
  const { T } = E;
  const entries = [
    { id: "e201", role: "user", at: "2026-12-14T01:00:00.000Z", text: "帮我查 PR #37 的按钮回归问题" },
    { id: "e202", role: "collie", at: "2026-12-14T01:02:00.000Z", topic: "PR #37 插件按钮", text: "已定位 PR #37 的消息操作栏槽位，补了稳定性测试。" },
    { id: "e203", role: "user", at: "2026-12-14T01:10:00.000Z", text: "中启这周的发布节奏定了吗？" },
    { id: "e204", role: "collie", at: "2026-12-14T01:12:00.000Z", topic: "中启发布窗口", text: "周四 18:00 冻结分支，周五上午发灰度。" },
    { id: "e205", role: "collie", at: "2026-12-14T01:15:00.000Z", topic: "旧参数弃用拍板", text: "--legacy-socket 是否直接移除？", options: ["保留警告", "直接移除"] },
    { id: "e206", role: "user", at: "2026-12-14T01:20:00.000Z", text: "手机端 390px 样式有溢出吗？" },
    { id: "e207", role: "collie", at: "2026-12-14T01:21:00.000Z", topic: "移动端 390px 适配", text: "已验证 390px 零横向溢出。", check: true },
    { id: "e208", role: "user", at: "2026-12-14T01:25:00.000Z", text: "暗色主题边框对比度也看一眼" },
    { id: "e209", role: "collie", at: "2026-12-14T01:26:00.000Z", topic: "深无彩石墨主题", text: "纯用 --bg-2 与 --line-2，零重阴影。" },
    { id: "e210", role: "event", at: "2026-12-14T01:27:00.000Z", tone: "info", ref: "wk-1", text: "wk-1 完成了一轮" },
  ];

  T.setView("collie");
  T.applyLiveSuper({
    router: { kind: "claude", status: "idle", alive: true },
    entries,
    hasPending: true,
    pending: [
      { id: "e205", kind: "opt", options: ["保留警告", "直接移除"], at: "2026-12-14T01:15:00.000Z" },
      { id: "e207", kind: "check", check: true, at: "2026-12-14T01:21:00.000Z" },
    ],
  }, { force: true });
  E.flushRAF();

  const callsAtStart = E.apiCalls.length;

  // 5a. Message action bar cite button presence (both Collie and user messages, monochrome SVG, bilingual)
  const citeBtn204 = E.superThread.querySelector('.cite-act-btn[data-cite="e204"]');
  const citeBtn205 = E.superThread.querySelector('.cite-act-btn[data-cite="e205"]');
  const citeBtn203 = E.superThread.querySelector('.cite-act-btn[data-cite="e203"]');
  assert.equal(Boolean(citeBtn204), true, "Collie message renders .cite-act-btn");
  assert.equal(Boolean(citeBtn203), true, "user message renders .cite-act-btn");
  assert.equal(citeBtn204.title, "插入 # 引用");
  assert.equal(citeBtn204.getAttribute("aria-label"), "插入 # 引用");
  assert.equal(citeBtn203.title, "插入 # 引用");
  assert.equal(citeBtn203.getAttribute("aria-label"), "插入 # 引用");
  const citeSvg204 = citeBtn204.querySelector("svg.ic-cite");
  const citeSvg203 = citeBtn203.querySelector("svg.ic-cite");
  assert.equal(Boolean(citeSvg204), true, "cite button uses monochrome inline SVG");
  assert.equal(citeSvg204.querySelector("path")?.getAttribute("d"), "M5 9h14.5M4.5 15H19M10.5 4.5 8 19.5M16 4.5 13.5 19.5", "Collie cite button renders slanted # glyph");
  assert.equal(citeSvg204.querySelector("rect"), null, "Collie cite button no longer renders old pill rect");
  assert.equal(citeSvg203?.querySelector("path")?.getAttribute("d"), "M5 9h14.5M4.5 15H19M10.5 4.5 8 19.5M16 4.5 13.5 19.5", "user cite button renders slanted # glyph");

  // 5b. Click message cite buttons with existing draft & mid-text caret + consecutive multi-cite insertion
  E.superInput.value = "请结合这两条结论看看";
  E.superInput.setSelectionRange(3, 3); // "请结合|这两条结论看看"
  E.clickOn(citeBtn204);
  assert.equal(E.superInput.value, "请结合 [中启发布窗口](#e204) 这两条结论看看", "inserts at exact caret without losing draft");
  assert.equal(E.superInput.selectionStart, "请结合 [中启发布窗口](#e204) ".length, "caret positioned right after inserted cite + space");
  assert.equal(E.document.activeElement, E.superInput, "auto-focuses #super-input");
  assert.equal(E.getFocusCalls() >= 1, true, "focus() invoked");
  assert.equal(Boolean(E.superInput.style.height), true, "triggers textarea grow height adaptation");

  // Consecutive second cite click inserts immediately after first without double space
  E.clickOn(citeBtn205);
  assert.equal(E.superInput.value, "请结合 [中启发布窗口](#e204) [旧参数弃用拍板](#e205) 这两条结论看看", "consecutive cite click inserts second pill cleanly");
  assert.equal(E.superInput.selectionStart, "请结合 [中启发布窗口](#e204) [旧参数弃用拍板](#e205) ".length);

  // 5c. # autocomplete opens on bare # (capped at <=7, newest-first, zero events, zero network)
  E.typeInput("#", 1);
  assert.equal(T.isSuperCiteSuggestOpen(), true, "bare # opens cite suggest");
  assert.equal(E.citeSuggest.hidden, false);
  const stBare = T.getCiteSuggestState();
  assert.equal(stBare.count, 7, "capped at 7 compact items (6-8 range)");
  assert.equal(stBare.ids[0], "e209", "newest message ranked first on bare #");
  assert.equal(stBare.ids.includes("e210"), false, "event chatter excluded from cite candidates");
  assert.equal(E.superInput.getAttribute("aria-expanded"), "true");
  assert.equal(E.superInput.getAttribute("aria-activedescendant"), "cite-suggest-opt-0");

  // Pending card indicator dot appears on e205 option
  const opt205 = E.citeSuggest.querySelector('.cite-suggest-item[data-cite-id="e205"]');
  assert.equal(Boolean(opt205 && opt205.querySelector(".cite-pending-dot")), true, "open pending card displays 5px .cite-pending-dot");

  // 5d. Matching priority: #PR37 matches PR #37, #e204 matches exact ID, #中启 matches topic
  E.typeInput("参考 #PR37", 8);
  assert.equal(T.isSuperCiteSuggestOpen(), true, "#PR37 opens matches");
  assert.equal(T.getCiteSuggestState().ids[0], "e202", "#PR37 prioritizes topic match PR #37 over user body mention");

  E.typeInput("参考 #e204", 8);
  assert.equal(T.getCiteSuggestState().ids[0], "e204", "exact ID #e204 ranks #1");

  // Zero match silently hides
  E.typeInput("参考 #不存在的词xyz", 12);
  assert.equal(T.isSuperCiteSuggestOpen(), false, "0 matches silently closes popup");
  assert.equal(E.citeSuggest.hidden, true);

  // Space after # (Markdown heading) or newline immediately closes
  E.typeInput("#", 1);
  assert.equal(T.isSuperCiteSuggestOpen(), true);
  E.typeInput("# 标题", 4);
  assert.equal(T.isSuperCiteSuggestOpen(), false, "space after # closes immediately");
  E.typeInput("#", 1);
  assert.equal(T.isSuperCiteSuggestOpen(), true);
  E.typeInput("#\n", 2);
  assert.equal(T.isSuperCiteSuggestOpen(), false, "newline after # closes immediately");

  // 5e. Keyboard navigation: ArrowDown / ArrowUp / Enter (no form submit!) / Tab
  E.typeInput("看下 #", 4);
  assert.equal(T.getCiteSuggestState().activeIdx, 0);
  const evDown = E.keydownInput("ArrowDown");
  assert.equal(evDown.defaultPrevented, true);
  assert.equal(T.getCiteSuggestState().activeIdx, 1);
  assert.equal(E.superInput.getAttribute("aria-activedescendant"), "cite-suggest-opt-1");
  const evUp = E.keydownInput("ArrowUp");
  assert.equal(evUp.defaultPrevented, true);
  assert.equal(T.getCiteSuggestState().activeIdx, 0);
  E.keydownInput("ArrowUp"); // wrap to last
  assert.equal(T.getCiteSuggestState().activeIdx, 6);
  E.keydownInput("ArrowDown"); // wrap back to 0
  assert.equal(T.getCiteSuggestState().activeIdx, 0);

  const submitsBeforeEnter = E.getSubmitCount();
  const evEnter = E.keydownInput("Enter");
  assert.equal(evEnter.defaultPrevented, true);
  assert.equal(E.getSubmitCount(), submitsBeforeEnter, "Enter picking cite must NOT submit composer form");
  assert.equal(T.isSuperCiteSuggestOpen(), false, "Enter closes cite suggest");
  assert.equal(E.superInput.value, "看下 [深无彩石墨主题](#e209) ", "Enter replaces # token with cite pill + trailing space");
  assert.equal(E.superInput.selectionStart, E.superInput.value.length);

  // Tab also picks highlighted candidate
  E.typeInput(E.superInput.value + "#中启", (E.superInput.value + "#中启").length);
  assert.equal(T.isSuperCiteSuggestOpen(), true);
  const evTab = E.keydownInput("Tab");
  assert.equal(evTab.defaultPrevented, true);
  assert.equal(T.isSuperCiteSuggestOpen(), false);
  assert.equal(E.superInput.value, "看下 [深无彩石墨主题](#e209) [中启发布窗口](#e204) ", "Tab inserts second cite cleanly");

  // 5f. Escape closes cite suggest WITHOUT clearing active replyTo quote, and suppresses same # position
  T.setReply(entries[3], { mode: "quote", focus: false });
  assert.equal(T.getReplyTo()?.entry, "e204");
  E.typeInput("#中", 2);
  assert.equal(T.isSuperCiteSuggestOpen(), true);
  const evEsc = E.keydownInput("Escape");
  assert.equal(evEsc.defaultPrevented, true);
  assert.equal(T.isSuperCiteSuggestOpen(), false, "Escape closes cite suggest");
  assert.equal(T.getReplyTo()?.entry, "e204", "Escape closing cite suggest must NOT wipe replyTo");
  E.typeInput("#中启", 3);
  assert.equal(T.isSuperCiteSuggestOpen(), false, "continuing same dismissed # token stays quiet");
  E.typeInput("#中启 #PR", 7);
  assert.equal(T.isSuperCiteSuggestOpen(), true, "new # token at different position opens again");

  // Outside click closes
  E.fireDoc("pointerdown", E.body);
  assert.equal(T.isSuperCiteSuggestOpen(), false, "outside pointerdown closes cite suggest");

  // 5g. Touch / iOS Safari pointerdown -> pointerup -> blur -> click sequence still picks candidate cleanly
  E.typeInput("#PR37", 5);
  assert.equal(T.isSuperCiteSuggestOpen(), true);
  const firstOpt = E.citeSuggest.querySelector('.cite-suggest-item[data-cite-idx="0"]');
  assert.equal(Boolean(firstOpt), true);
  E.citeSuggest.dispatchEvent({ type: "pointerdown", target: firstOpt });
  E.fireDoc("pointerup", firstOpt);
  E.superInput.blur(); // iOS Safari blurs textarea between touchend and click!
  assert.equal(T.isSuperCiteSuggestOpen(), true, "touch blur during tap window must NOT prematurely close popup before click");
  E.clickOn(firstOpt);
  assert.equal(T.isSuperCiteSuggestOpen(), false);
  assert.equal(E.superInput.value, "[PR #37 插件按钮](#e202) ", "touch tap inserts selected cite");

  // 5h. IME composition safety (Chrome/Firefox isComposing/229 + macOS Pinyin space + Safari Bug 165004)
  E.typeInput("#", 1);
  assert.equal(T.isSuperCiteSuggestOpen(), true);
  E.superInput.dispatchEvent({ type: "compositionstart", target: E.superInput, timeStamp: E.getNow() });
  // macOS Pinyin puts temporary space inside underlined pinyin ("#zhong qi") during composition
  E.typeInput("#zhong qi", 9, 9, { isComposing: true });
  assert.equal(T.isSuperCiteSuggestOpen(), true, "temporary IME pinyin space must NOT prematurely kill open suggest");
  const evImeEnter = E.keydownInput("Enter", { isComposing: true, keyCode: 229 });
  assert.equal(evImeEnter.defaultPrevented, false, "IME confirming Enter (isComposing/229) must NOT be hijacked");
  assert.equal(E.superInput.value, "#zhong qi", "IME Enter must NOT replace raw pinyin");
  // Simulate Safari WebKit bug 165004: compositionend arrives 5ms BEFORE confirming Enter keydown!
  E.superInput.value = "#中启";
  E.superInput.setSelectionRange(3, 3);
  E.superInput.dispatchEvent({ type: "compositionend", target: E.superInput, timeStamp: E.getNow() });
  assert.equal(T.isSuperCiteSuggestOpen(), true, "compositionend filters candidates for committed Chinese text");
  assert.equal(T.getCiteSuggestState().ids[0], "e204");
  E.advanceNow(5);
  const submitsBeforeSafariEnter = E.getSubmitCount();
  const evSafariEnter = E.keydownInput("Enter", { isComposing: false, keyCode: 13 });
  assert.equal(evSafariEnter.defaultPrevented, true, "Safari post-composition Enter (<50ms) is prevented from submitting/picking");
  assert.equal(E.getSubmitCount(), submitsBeforeSafariEnter, "Safari post-composition Enter must NOT submit form");
  assert.equal(E.superInput.value, "#中启", "Safari post-composition Enter must NOT prematurely insert candidate");
  assert.equal(T.isSuperCiteSuggestOpen(), true, "menu remains open for explicit second Enter");
  // Now 120ms later, explicit Enter confirms the cite pick!
  E.advanceNow(120);
  E.keydownInput("Enter", { isComposing: false, keyCode: 13 });
  assert.equal(E.superInput.value, "[中启发布窗口](#e204) ", "explicit Enter after composition inserts cite cleanly");
  assert.equal(T.isSuperCiteSuggestOpen(), false);

  // 5i. Mutual exclusion with / slash menu and #pending-list
  E.typeInput("#中启", 3);
  assert.equal(T.isSuperCiteSuggestOpen(), true);
  // Opening slash menu closes # cite suggest immediately
  E.fireDoc("collie:composer-menu-open", E.document, { detail: { kind: "slash" } });
  assert.equal(T.isSuperCiteSuggestOpen(), false, "opening / menu immediately closes # cite suggest");
  // While / menu is active, typing # stays suppressed and never steals keyboard
  E.typeInput("text #中启", 8);
  assert.equal(T.isSuperCiteSuggestOpen(), false, "while / menu is active, # cite suggest stays suppressed");
  const evSlashDown = E.keydownInput("ArrowDown");
  assert.equal(evSlashDown.defaultPrevented, false, "suppressed # cite suggest does not steal ArrowDown from / menu");
  // Closing / menu restores # cite suggest
  E.fireDoc("collie:composer-menu-close", E.document, { detail: { kind: "slash" } });
  E.typeInput("text #中启", 8);
  assert.equal(T.isSuperCiteSuggestOpen(), true, "closing / menu allows # cite suggest again");

  // Also verify DOM-visible #slash-menu mutual exclusion
  const slashMenu = E.makeEl("slash-menu", "DIV");
  slashMenu.className = "slash-menu";
  slashMenu.hidden = false;
  E.superComposer.appendChild(slashMenu);
  E.typeInput("text #PR", 8);
  assert.equal(T.isSuperCiteSuggestOpen(), false, "visible #slash-menu DOM node suppresses # cite suggest");
  slashMenu.hidden = true;
  E.typeInput("text #PR", 8);
  assert.equal(T.isSuperCiteSuggestOpen(), true, "hiding #slash-menu restores # cite suggest");

  // Mutual exclusion with #pending-list
  T.setPendingOpen(true);
  assert.equal(T.getPendingOpen(), true);
  E.typeInput("#PR", 3);
  assert.equal(T.isSuperCiteSuggestOpen(), true);
  assert.equal(T.getPendingOpen(), false, "opening # cite suggest closes expanded #pending-list");

  // Switching to English updates button tooltip/aria-label and listbox aria-label
  T.setLang("en");
  E.flushRAF();
  const citeBtnEn = E.superThread.querySelector('.cite-act-btn[data-cite="e204"]');
  const citeBtnEnUser = E.superThread.querySelector('.cite-act-btn[data-cite="e203"]');
  assert.equal(citeBtnEn.title, "Cite with #", "English switch updates .cite-act-btn tooltip in place");
  assert.equal(citeBtnEn.getAttribute("aria-label"), "Cite with #", "English switch updates .cite-act-btn aria-label in place");
  assert.equal(citeBtnEnUser.title, "Cite with #", "English switch updates user .cite-act-btn tooltip in place");
  assert.equal(citeBtnEnUser.getAttribute("aria-label"), "Cite with #", "English switch updates user .cite-act-btn aria-label in place");
  assert.equal(E.citeSuggest.getAttribute("aria-label"), "Cite earlier message", "English switch updates listbox aria-label");

  // Zero network requests triggered by any cite/autocomplete operation!
  assert.equal(E.apiCalls.length, callsAtStart, "inline cite button and # autocomplete must fire zero network requests");
}

console.log("INLINE_CITE_INPUT_TEST_OK");
`

	out, err := runNodeScript(t, "", script, appJSPath, appCSSPath)
	if err != nil {
		t.Fatalf("inline cite input test failed: %v\n%s", err, string(out))
	}
}
