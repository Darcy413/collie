package web

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLayer3RouterTopicAttributionAntiCrosstalkUI(t *testing.T) {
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
	threadJSPath := filepath.Join(tmpDir, "app-thread.js")
	if err := os.WriteFile(threadJSPath, AppThreadJS(), 0o600); err != nil {
		t.Fatalf("write app-thread.js: %v", err)
	}
	demoJSPath := filepath.Join("..", "docs", "demo", "app.js")
	demoCSSPath := filepath.Join("..", "docs", "demo", "app.css")
	demoThreadJSPath := filepath.Join("..", "docs", "demo", "app-thread.js")

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const webAppSrc = fs.readFileSync(process.argv[1], "utf8");
const webCssSrc = fs.readFileSync(process.argv[2], "utf8");
const demoAppSrc = fs.readFileSync(process.argv[3], "utf8");
const demoCssSrc = fs.readFileSync(process.argv[4], "utf8");
const webThreadSrc = fs.readFileSync(process.argv[5], "utf8");
const demoThreadSrc = fs.readFileSync(process.argv[6], "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const cacheSrc = fs.readFileSync(path.join(process.cwd(), "cache.js"), "utf8");

// 1. Static CSS & strict scope contracts across web/ and docs/demo/.
for (const [label, css] of [["web/app.css", webCssSrc], ["docs/demo/app.css", demoCssSrc]]) {
  const mTopic = css.match(/\.dl-topic\s*\{([^}]*)\}/);
  assert.ok(mTopic, label + ": defines .dl-topic");
  assert.ok(
    mTopic[1].includes("color: var(--fg-3)") &&
    mTopic[1].includes("min-width: 0") &&
    mTopic[1].includes("overflow: hidden") &&
    mTopic[1].includes("text-overflow: ellipsis"),
    label + ": .dl-topic uses muted single-line ellipsis"
  );
  assert.ok(
    !mTopic[1].includes("border") && !mTopic[1].includes("background") && !mTopic[1].includes("box-shadow"),
    label + ": .dl-topic must stay frameless with zero border/background/shadow"
  );
  const mSw = css.match(/\.event\.is-dispatch\.is-topic-switch\s*\{([^}]*)\}/);
  assert.ok(mSw && mSw[1].includes("margin-top: 10px"), label + ": .event.is-dispatch.is-topic-switch adds 10px breathing top margin");
}
for (const [label, js] of [["web/app.js", webAppSrc], ["docs/demo/app.js", demoAppSrc]]) {
  assert.ok(!js.includes("正处理 ") && !js.includes("wk-meta"), label + ": #super-working must NOT inject topic counters or elapsed timers");
}

function runSuite(bundleLabel, appSrc, threadSrc) {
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
        node.setAttribute(am[1], am[2] !== undefined ? decodeAttr(am[2]) : "");
      }
      stack[stack.length - 1].appendChild(node);
      if (!isSelfClose) stack.push(node);
    }
  }
  function matchesSimple(node, sel, scopeRoot = null) {
    if (!node || !sel) return false;
    for (const rawPart of sel.split(",")) {
      const part = rawPart.trim();
      if (!part || part.includes(":hover")) continue;
      if (part.startsWith(":scope >")) {
        if (node.parentElement === scopeRoot && matchesSimple(node, part.slice(8).trim(), scopeRoot)) return true;
        continue;
      }
      if (part.includes(">")) {
        const parts = part.split(">").map((s) => s.trim()).filter(Boolean);
        if (parts.length === 2) {
          if (matchesSimple(node, parts[1], scopeRoot) && node.parentElement && matchesSimple(node.parentElement, parts[0], scopeRoot)) return true;
          continue;
        }
      }
      if (part.includes(" ")) {
        const tokens = part.split(/\s+/).filter(Boolean);
        if (!matchesSimple(node, tokens[tokens.length - 1], scopeRoot)) continue;
        let cur = node.parentElement, ti = tokens.length - 2;
        while (cur && ti >= 0) { if (matchesSimple(cur, tokens[ti], scopeRoot)) ti--; cur = cur.parentElement; }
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
  function setParent(child, parent) {
    Object.defineProperty(child, "parentElement", { value: parent, writable: true, configurable: true, enumerable: false });
    Object.defineProperty(child, "parentNode", { value: parent, writable: true, configurable: true, enumerable: false });
  }
  function makeEl(id = "", tagName = "DIV") {
    const attrs = new Map(), styles = new Map();
    const el = {
      id, tagName, nodeType: 1, _className: "", _textOnly: "",
      value: "", hidden: false, disabled: false, title: "", href: "",
      dataset: {}, children: [],
      scrollTop: 0, clientHeight: 760, scrollWidth: 600, clientWidth: 600, offsetWidth: 600,
      style: {
        transform: "", opacity: "", transition: "", overflowAnchor: "", willChange: "", width: "", height: "",
        setProperty(k, v) { styles.set(k, String(v)); },
        getPropertyValue(k) { return styles.get(k) || ""; },
        removeProperty(k) { styles.delete(k); },
      },
      get childNodes() { return el.children; },
      get childElementCount() { return el.children.length; },
      get offsetHeight() { return 40; },
      get scrollHeight() { return Math.max(el.clientHeight, (el.children.length || 1) * 160); },
      get isConnected() { return true; },
      get firstElementChild() { return el.children[0] || null; },
      get firstChild() { return el.children[0] || null; },
      get lastElementChild() { return el.children[el.children.length - 1] || null; },
      get nextSibling() { const p = el.parentElement; if (!p) return null; const i = p.children.indexOf(el); return i >= 0 ? (p.children[i + 1] || null) : null; },
      get nextElementSibling() { return el.nextSibling; },
      get className() { return el._className; },
      set className(v) { el.classList._setFromString(v); },
      get textContent() { return el.children.length ? el.children.map((c) => c.textContent).join("") : (el._textOnly || ""); },
      set textContent(v) { el.children = []; el._textOnly = String(v ?? ""); },
      get innerHTML() { return el.children.length ? el.children.map((c) => c.outerHTML).join("") : (el._textOnly || ""); },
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
        return (parts.length ? "<" + tag + " " + parts.join(" ") + ">" : "<" + tag + ">") + el.innerHTML + "</" + tag + ">";
      },
      get content() { return el.tagName === "TEMPLATE" ? { children: el.children, childNodes: el.children, get firstElementChild() { return el.children[0] || null; } } : (el._metaContent || ""); },
      set content(v) { el._metaContent = String(v ?? ""); },
      appendChild(child) {
        if (!child) return child;
        if (child.tagName === "FRAGMENT") { for (const sub of [...child.children]) el.appendChild(sub); return child; }
        if (child.parentElement) child.parentElement.removeChild(child);
        setParent(child, el);
        el.children.push(child);
        return child;
      },
      append(...nodes) { for (const n of nodes) if (n && typeof n === "object") el.appendChild(n); },
      prepend(...nodes) { for (let i = nodes.length - 1; i >= 0; i--) { const n = nodes[i]; if (n && typeof n === "object") el.insertBefore(n, el.firstChild); } },
      insertBefore(child, ref) {
        if (!child) return child;
        if (child.tagName === "FRAGMENT") { for (const sub of [...child.children]) el.insertBefore(sub, ref); return child; }
        if (child.parentElement) child.parentElement.removeChild(child);
        setParent(child, el);
        const idx = ref ? el.children.indexOf(ref) : -1;
        if (idx >= 0) el.children.splice(idx, 0, child);
        else el.children.push(child);
        return child;
      },
      removeChild(child) { const idx = el.children.indexOf(child); if (idx >= 0) { el.children.splice(idx, 1); setParent(child, null); } return child; },
      replaceChild(next, old) {
        const idx = el.children.indexOf(old);
        if (idx < 0) return old;
        if (next.parentElement) next.parentElement.removeChild(next);
        setParent(next, el);
        setParent(old, null);
        el.children[idx] = next;
        return old;
      },
      remove() { if (el.parentElement) el.parentElement.removeChild(el); },
      setAttribute(k, v) {
        const val = String(v ?? "");
        attrs.set(k, val);
        if (k === "id") el.id = val;
        if (k === "class") el.className = val;
        if (k === "title") el.title = val;
        if (k === "href") el.href = val;
        if (k === "hidden") el.hidden = true;
        if (k.startsWith("data-")) el.dataset[k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase())] = val;
      },
      getAttribute(k) {
        if (k === "class") return el._className;
        if (k === "id") return el.id || null;
        if (k.startsWith("data-")) {
          const dk = k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
          if (el.dataset[dk] !== undefined) return String(el.dataset[dk]);
        }
        return attrs.has(k) ? attrs.get(k) : null;
      },
      hasAttribute(k) {
        if (k.startsWith("data-")) {
          const dk = k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
          if (el.dataset[dk] !== undefined) return true;
        }
        return attrs.has(k);
      },
      removeAttribute(k) {
        attrs.delete(k);
        if (k === "hidden") el.hidden = false;
        if (k === "title") el.title = "";
        if (k === "href") el.href = "";
        if (k.startsWith("data-")) delete el.dataset[k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase())];
      },
      addEventListener() {}, removeEventListener() {},
      querySelector(s) { return walk(el, (n) => matchesSimple(n, s, el)); },
      querySelectorAll(s) { return collect(el, (n) => matchesSimple(n, s, el)); },
      closest(s) { let cur = el; while (cur) { if (matchesSimple(cur, s)) return cur; cur = cur.parentElement; } return null; },
      matches(s) { return matchesSimple(el, s); },
      contains(other) { let cur = other; while (cur) { if (cur === el) return true; cur = cur.parentElement; } return false; },
      focus() {}, blur() {}, scrollTo() {}, scrollIntoView() {},
      getBoundingClientRect() { return { top: 100, bottom: 200, left: 0, right: 600, width: 600, height: 100 }; },
      getAnimations() { return []; },
    };
    setParent(el, null);
    el.classList = makeClassList(el);
    return el;
  }

  const els = new Map();
  const root = makeEl("root", "HTML");
  const body = makeEl("body", "BODY");
  root.appendChild(body);
  const getEl = (sel) => {
    const key = String(sel || "").trim();
    const m = /^#([a-zA-Z0-9_-]+)$/.exec(key);
    if (m) {
      if (!els.has(m[1])) {
        const e = makeEl(m[1], m[1].includes("input") ? "TEXTAREA" : m[1].includes("btn") ? "BUTTON" : "DIV");
        els.set(m[1], e);
        body.appendChild(e);
      }
      return els.get(m[1]);
    }
    const found = body.querySelector(key);
    if (found) return found;
    if (!els.has(key)) els.set(key, makeEl("", "DIV"));
    return els.get(key);
  };

  const vCollie = getEl("#v-collie");
  const scroller = makeEl("super-scroller", "DIV");
  scroller.className = "viewer chatbg";
  vCollie.appendChild(scroller);
  const superThread = makeEl("super-thread", "DIV");
  superThread.className = "thread";
  els.set("super-thread", superThread);
  scroller.appendChild(superThread);
  const superWorking = makeEl("super-working", "DIV");
  superWorking.hidden = true;
  els.set("super-working", superWorking);
  scroller.appendChild(superWorking);

  const ls = new Map();
  const doc = {
    documentElement: root, body, head: makeEl("head", "HEAD"),
    hidden: false, activeElement: null, title: "Collie",
    querySelector: (s) => getEl(s),
    querySelectorAll: (s) => body.querySelectorAll(s),
    getElementById: (id) => getEl("#" + id),
    createElement: (tag) => makeEl("", String(tag || "DIV").toUpperCase()),
    createDocumentFragment: () => makeEl("", "FRAGMENT"),
    createTextNode: (t) => { const n = makeEl("", "#TEXT"); n.nodeType = 3; n._textOnly = String(t ?? ""); return n; },
    addEventListener() {}, removeEventListener() {},
  };
  const ctx = {
    console, Math, Date, JSON, RegExp, Error, TypeError, Set, Map, WeakMap, WeakSet, Array, Object, String, Number, Boolean, Promise, Symbol,
    URL, URLSearchParams, encodeURIComponent, decodeURIComponent, parseInt, parseFloat, isNaN, isFinite,
    navigator: { userAgent: "Mozilla/5.0", platform: "MacIntel", language: "zh-CN", languages: ["zh-CN"], clipboard: { writeText: async () => {} } },
    location: { hash: "#/collie", origin: "http://127.0.0.1:7788", pathname: "/", search: "", href: "http://127.0.0.1:7788/#/collie" },
    history: { replaceState() {}, pushState() {}, state: null },
    document: doc,
    CSS: { escape: (s) => String(s).replace(/([^a-zA-Z0-9_-])/g, "\\$1"), supports: () => true },
    innerWidth: 1440, innerHeight: 900, devicePixelRatio: 2,
    localStorage: { getItem: (k) => (ls.has(k) ? ls.get(k) : null), setItem: (k, v) => ls.set(k, String(v)), removeItem: (k) => ls.delete(k) },
    sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
    performance: { now: () => 1000 },
    setTimeout: () => 1, clearTimeout: () => {}, setInterval: () => 0, clearInterval: () => {},
    requestAnimationFrame: () => 1, cancelAnimationFrame: () => {},
    ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    EventSource: class { close() {} addEventListener() {} },
    Event: class Event { constructor(t) { this.type = t; } },
    CustomEvent: class CustomEvent { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
    HTMLDialogElement: { prototype: {} },
    HTMLElement: function() {},
    Node: { ELEMENT_NODE: 1, TEXT_NODE: 3 },
    getComputedStyle: () => ({ getPropertyValue: () => "", overflowY: "auto", fontSize: "15px", lineHeight: "26px" }),
    getSelection: () => ({ isCollapsed: true, toString: () => "" }),
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    fetch: async () => ({ ok: true, status: 200, json: async () => ({ ok: true, entries: [], workers: [], sessions: [] }) }),
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  vm.createContext(ctx);
  vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });
  vm.runInContext(cacheSrc, ctx, { filename: "web/cache.js" });

  const marker = "  boot();\n})();";
  const hook = [
    "  globalThis.__T = {",
    "    setView: (v) => { view = v; },",
    "    setSup: (s) => { sup = normSup(s); },",
    "    setState: (s) => { state = { agents: [], shells: [], machines: [], ...s }; },",
    "    renderSuper: (o) => renderSuper(o),",
    "  };",
    "})();",
  ].join("\n");
  vm.runInContext(appSrc.replace(marker, hook), ctx, { filename: bundleLabel });
  vm.runInContext(threadSrc, ctx, { filename: bundleLabel + ":thread" });

  const T = ctx.__T;
  T.setView("collie");
  T.setState({
    agents: [
      { pane_id: "w1:p1", name: "wk-feedback-1", kind: "codex", status: "working", is_agent: true },
      { pane_id: "w1:p2", name: "wk-feedback-2", kind: "codex", status: "working", is_agent: true },
      { pane_id: "w1:p3", name: "wk-audit", kind: "codex", status: "working", is_agent: true },
      { pane_id: "w1:p4", name: "wk-bare-named", kind: "codex", status: "working", is_agent: true },
      { pane_id: "w1:p5", name: "wk-bare-orphan", kind: "codex", status: "working", is_agent: true },
    ],
  });

  // Case A: Pre-reply window — 3 cross-topic spawns below an unrelated untagged user message u3 show muted frameless topic prefixes;
  // only the first dispatch immediately below u3 gets .is-topic-switch (10px breathing space).
  T.setSup({
    router: { status: "working", alive: true },
    workers: [
      { name: "wk-feedback-1", label: "回复群反馈", kind: "codex", status: "working", pane_id: "w1:p1", topic: "反馈对账", origin_entry: "u1" },
      { name: "wk-feedback-2", label: "准备新版本", kind: "codex", status: "working", pane_id: "w1:p2", topic: "反馈对账", origin_entry: "u1" },
      { name: "wk-audit", label: "复核三份清单", kind: "codex", status: "working", pane_id: "w1:p3", topic: "清单对账", origin_entry: "u2" },
    ],
    entries: [
      { id: "u1", role: "user", text: "处理群反馈与发版", topic: "反馈对账", at: "2026-12-22T06:59:28Z" },
      { id: "u2", role: "user", text: "三份清单都需要 review", topic: "清单对账", at: "2026-12-22T07:00:30Z" },
      { id: "u3", role: "user", text: "我们负责的后处理都在跑了吗", at: "2026-12-22T07:01:55Z" },
      { id: "sp1", role: "event", tone: "spawn", ref: "wk-feedback-1", topic: "反馈对账", text: "派出 wk-feedback-1", at: "2026-12-22T07:02:32Z" },
      { id: "sp2", role: "event", tone: "spawn", ref: "wk-feedback-2", topic: "反馈对账", text: "派出 wk-feedback-2", at: "2026-12-22T07:02:33Z" },
      { id: "sp3", role: "event", tone: "spawn", ref: "wk-audit", topic: "清单对账", text: "派出 wk-audit", at: "2026-12-22T07:02:34Z" },
    ],
  });
  T.renderSuper({ force: true });

  const preRows = superThread.querySelectorAll(".event.is-dispatch");
  assert.equal(preRows.length, 3, bundleLabel + ": pre-reply shows 3 standalone dispatch rows");
  assert.equal(preRows[0].querySelector(".dl-topic")?.textContent, "反馈对账", bundleLabel + ": sp1 prefixes cross-topic title");
  assert.equal(preRows[0].classList.contains("is-topic-switch"), true, bundleLabel + ": first cross-topic dispatch below user bubble gets .is-topic-switch");
  assert.equal(preRows[1].querySelector(".dl-topic")?.textContent, "反馈对账", bundleLabel + ": sp2 prefixes cross-topic title");
  assert.equal(preRows[1].classList.contains("is-topic-switch"), false, bundleLabel + ": second consecutive dispatch stays compact without extra gap");
  assert.equal(preRows[2].querySelector(".dl-topic")?.textContent, "清单对账", bundleLabel + ": sp3 prefixes its own topic title");
  assert.equal(preRows[2].classList.contains("is-topic-switch"), false, bundleLabel + ": third dispatch stays compact");

  // Case B: Replies arrive across an intervening user screenshot message (u4).
  // sp1/sp2 attach to c1; sp3 crosses c1 (other topic) AND u4 (unrelated user msg) to attach to c2!
  T.setSup({
    router: { status: "idle", alive: true },
    workers: [
      { name: "wk-feedback-1", label: "回复群反馈", kind: "codex", status: "working", pane_id: "w1:p1", topic: "反馈对账", origin_entry: "u1" },
      { name: "wk-feedback-2", label: "准备新版本", kind: "codex", status: "working", pane_id: "w1:p2", topic: "反馈对账", origin_entry: "u1" },
      { name: "wk-audit", label: "复核三份清单", kind: "codex", status: "working", pane_id: "w1:p3", topic: "清单对账", origin_entry: "u2" },
    ],
    topics: [
      { root_id: "u1", latest_id: "c1", topic: "反馈对账", total_count: 2, entry_ids: ["u1", "c1"], parent_ids: { c1: "u1" } },
      { root_id: "u2", latest_id: "c2", topic: "清单对账", total_count: 2, entry_ids: ["u2", "c2"], parent_ids: { c2: "u2" } },
    ],
    entries: [
      { id: "u1", role: "user", text: "处理群反馈与发版", topic: "反馈对账", at: "2026-12-22T06:59:28Z" },
      { id: "u2", role: "user", text: "三份清单都需要 review", topic: "清单对账", at: "2026-12-22T07:00:30Z" },
      { id: "u3", role: "user", text: "我们负责的后处理都在跑了吗", at: "2026-12-22T07:01:55Z" },
      { id: "sp1", role: "event", tone: "spawn", ref: "wk-feedback-1", topic: "反馈对账", text: "派出 wk-feedback-1", at: "2026-12-22T07:02:32Z" },
      { id: "sp2", role: "event", tone: "spawn", ref: "wk-feedback-2", topic: "反馈对账", text: "派出 wk-feedback-2", at: "2026-12-22T07:02:33Z" },
      { id: "sp3", role: "event", tone: "spawn", ref: "wk-audit", topic: "清单对账", text: "派出 wk-audit", at: "2026-12-22T07:02:34Z" },
      { id: "c1", role: "collie", text: "已派 wk-feedback-1 和 wk-feedback-2 处理。", topic: "反馈对账", re: { entry: "u1", who: "你", text: "处理群反馈与发版" }, at: "2026-12-22T07:03:04Z" },
      { id: "u4", role: "user", text: "为什么下面冒出无关任务？", at: "2026-12-22T07:03:08Z" },
      { id: "c2", role: "collie", text: "已派 wk-audit 复核三份清单。", topic: "清单对账", re: { entry: "u2", who: "你", text: "三份清单都需要 review" }, at: "2026-12-22T07:03:09Z" },
    ],
  });
  T.renderSuper();

  assert.equal(superThread.querySelectorAll(".event.is-dispatch").length, 0, bundleLabel + ": all 3 mixed-batch spawns attach into their proper replies with zero leftovers");
  const c1Refs = superThread.querySelector('.msg.assistant[data-id="c1"]').querySelectorAll(".msg-worker-row").map((el) => el.dataset.ref);
  const c2Refs = superThread.querySelector('.msg.assistant[data-id="c2"]').querySelectorAll(".msg-worker-row").map((el) => el.dataset.ref);
  assert.deepEqual(c1Refs, ["wk-feedback-1", "wk-feedback-2"], bundleLabel + ": c1 owns its 2 workers");
  assert.deepEqual(c2Refs, ["wk-audit"], bundleLabel + ": c2 recovers sp3 across c1 and u4");

  // Case C: Legacy bare worker (no topic, no origin) rescued by exact word-boundary body mention,
  // while an unmentioned bare worker NEVER blindly attaches across or into a mismatched topic reply!
  // Also verifies same-topic unattached spawn omits redundant prefix, identical topic==label omits stutter,
  // and a new spawn after a same-topic user message NEVER attaches backward to an older Collie reply.
  T.setSup({
    router: { status: "idle", alive: true },
    workers: [
      { name: "wk-bare-named", label: "点名兜底任务", kind: "codex", status: "working", pane_id: "w1:p4" },
      { name: "wk-bare-orphan", label: "真孤儿裸单", kind: "codex", status: "working", pane_id: "w1:p5" },
      { name: "wk-same-tp", label: "同话题未落盘", kind: "codex", status: "working", topic: "同话题验证", origin_entry: "u20" },
      { name: "wk-stutter", label: "定时例检", kind: "codex", status: "working", topic: "定时例检" },
    ],
    topics: [
      { root_id: "u10", latest_id: "c11", topic: "主题甲", total_count: 2, entry_ids: ["u10", "c11"], parent_ids: { c11: "u10" } },
      { root_id: "u19", latest_id: "u20", topic: "同话题验证", total_count: 3, entry_ids: ["u19", "c19", "u20"], parent_ids: { c19: "u19", u20: "c19" } },
    ],
    entries: [
      { id: "u10", role: "user", text: "帮我查甲", topic: "主题甲", at: "2026-12-22T07:10:00Z" },
      { id: "sp-bare-named", role: "event", tone: "spawn", ref: "wk-bare-named", text: "派出 wk-bare-named", at: "2026-12-22T07:10:02Z" },
      { id: "sp-bare-orphan", role: "event", tone: "spawn", ref: "wk-bare-orphan", text: "派出 wk-bare-orphan", at: "2026-12-22T07:10:03Z" },
      // Notice c10 mentions "wk-bare-named-2" (must NOT match "wk-bare-named"!).
      { id: "c10", role: "collie", text: "先说一下乙的情况，顺带提一下 wk-bare-named-2。", topic: "主题乙", at: "2026-12-22T07:10:08Z" },
      { id: "c11", role: "collie", text: "主题甲已交给 wk-bare-named 处理。", topic: "主题甲", re: { entry: "u10", who: "你", text: "帮我查甲" }, at: "2026-12-22T07:10:12Z" },
      // Same-topic backward guard + omit redundant topic prefix.
      { id: "u19", role: "user", text: "先查第一轮", topic: "同话题验证", at: "2026-12-22T07:20:00Z" },
      { id: "c19", role: "collie", text: "第一轮查完了。", topic: "同话题验证", re: { entry: "u19", who: "你", text: "先查第一轮" }, at: "2026-12-22T07:20:05Z" },
      { id: "u20", role: "user", text: "那再跑一轮", topic: "同话题验证", at: "2026-12-22T07:20:15Z" },
      { id: "sp-same", role: "event", tone: "spawn", ref: "wk-same-tp", topic: "同话题验证", text: "派出 wk-same-tp", at: "2026-12-22T07:20:17Z" },
      // Identical topic and label after another topic must NOT stutter "定时例检 · 定时例检".
      { id: "sp-stutter", role: "event", tone: "spawn", ref: "wk-stutter", topic: "定时例检", text: "派出 wk-stutter", at: "2026-12-22T07:20:19Z" },
    ],
  });
  T.renderSuper({ force: true });

  const c10Rows = superThread.querySelector('.msg.assistant[data-id="c10"]').querySelectorAll(".msg-worker-row");
  assert.equal(c10Rows.length, 0, bundleLabel + ": c10 mentioning wk-bare-named-2 must NOT steal wk-bare-named");
  const c11Refs = superThread.querySelector('.msg.assistant[data-id="c11"]').querySelectorAll(".msg-worker-row").map((el) => el.dataset.ref);
  assert.deepEqual(c11Refs, ["wk-bare-named"], bundleLabel + ": c11 recovers bare wk-bare-named by exact word-boundary body mention");
  const c19Rows = superThread.querySelector('.msg.assistant[data-id="c19"]').querySelectorAll(".msg-worker-row");
  assert.equal(c19Rows.length, 0, bundleLabel + ": sp-same spawned after u20 must NOT attach backward across u20 onto c19");

  const standaloneMap = new Map(superThread.querySelectorAll(".event.is-dispatch").map((el) => [el.dataset.id, el]));
  assert.deepEqual([...standaloneMap.keys()], ["sp-bare-orphan", "sp-same", "sp-stutter"], bundleLabel + ": unmentioned bare orphan, same-topic pending spawn, and timer spawn stay standalone");
  assert.equal(standaloneMap.get("sp-bare-orphan").querySelector(".dl-topic"), null, bundleLabel + ": bare orphan has no topic prefix");
  assert.equal(standaloneMap.get("sp-same").querySelector(".dl-topic"), null, bundleLabel + ": same-topic standalone spawn omits redundant prefix");
  assert.equal(standaloneMap.get("sp-same").classList.contains("is-topic-switch"), false, bundleLabel + ": same-topic standalone spawn has no topic-switch margin");
  assert.equal(standaloneMap.get("sp-stutter").querySelector(".dl-topic"), null, bundleLabel + ": topic==label omits stuttering prefix");

  // Case D: Incremental live patch — when a cross-topic standalone row transitions state running -> done,
  // DOM node is promoted in place while keeping its .dl-topic intact; when an untagged row receives a topic via SSE,
  // .dl-topic appears cleanly.
  T.setState({ agents: [{ pane_id: "w2:p1", name: "wk-live-prefix", kind: "codex", status: "working", is_agent: true }] });
  const baseLiveEntries = [
    { id: "u30", role: "user", text: "看另一个话题", topic: "话题甲", at: "2026-12-22T07:30:00Z" },
    { id: "sp-live", role: "event", tone: "spawn", ref: "wk-live-prefix", text: "派出 wk-live-prefix", at: "2026-12-22T07:30:02Z" },
  ];
  T.setSup({
    router: { status: "working", alive: true },
    workers: [{ name: "wk-live-prefix", label: "跨话题独立单", kind: "codex", status: "working", pane_id: "w2:p1" }],
    entries: baseLiveEntries,
  });
  T.renderSuper({ force: true });
  const row0 = superThread.querySelector('.event.is-dispatch[data-id="sp-live"]');
  assert.equal(row0.querySelector(".dl-topic"), null, bundleLabel + ": initially untagged standalone row has no prefix");

  // Topic arrives via SSE -> prefix appears cleanly.
  T.setSup({
    router: { status: "working", alive: true },
    workers: [{ name: "wk-live-prefix", label: "跨话题独立单", kind: "codex", status: "working", pane_id: "w2:p1", topic: "话题乙" }],
    entries: baseLiveEntries,
  });
  T.renderSuper();
  const row1 = superThread.querySelector('.event.is-dispatch[data-id="sp-live"]');
  assert.equal(row1.querySelector(".dl-topic")?.textContent, "话题乙", bundleLabel + ": SSE topic backfill renders .dl-topic prefix");
  assert.equal(row1.classList.contains("is-topic-switch"), true, bundleLabel + ": SSE topic backfill enables .is-topic-switch");

  // State changes running -> done while topic stays same -> node is promoted in place (zero flicker).
  T.setState({ agents: [] });
  T.setSup({
    router: { status: "idle", alive: true },
    workers: [{ name: "wk-live-prefix", label: "跨话题独立单", kind: "codex", status: "done", ended: true, topic: "话题乙" }],
    entries: baseLiveEntries,
  });
  T.renderSuper();
  const row2 = superThread.querySelector('.event.is-dispatch[data-id="sp-live"]');
  assert.equal(row2 === row1, true, bundleLabel + ": state transition promotes cross-topic dispatch row in place");
  assert.equal(row2.querySelector(".dl-topic")?.textContent, "话题乙", bundleLabel + ": .dl-topic preserved across in-place state update");
  assert.equal(row2.classList.contains("state-done"), true, bundleLabel + ": state updated to done");
}

runSuite("web/app.js", webAppSrc, webThreadSrc);
runSuite("docs/demo/app.js", demoAppSrc, demoThreadSrc);
console.log("OK: Layer 3 cross-batch spawn attachment & unattached cross-topic prefix verified across web/ and docs/demo/");
`

	out, err := runNodeScript(t, ".", script, appJSPath, appCSSPath, demoJSPath, demoCSSPath, threadJSPath, demoThreadJSPath)
	if err != nil {
		t.Fatalf("Layer 3 anti-crosstalk UI test failed: %v\n%s", err, string(out))
	}
	t.Logf("%s", string(out))
}
