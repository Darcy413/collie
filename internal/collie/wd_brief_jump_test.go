package collie

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWorkerDrawerBriefNoUnexpectedJump(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	script := `
const fs = require("fs");
const vm = require("vm");
const assert = require("assert/strict");

const i18nSrc = fs.readFileSync("web/i18n.js", "utf8");
const appSrc = fs.readFileSync("web/app.js", "utf8");
const demoAppSrc = fs.readFileSync("docs/demo/app.js", "utf8");

// ─── 1. Static & docs/demo sync contracts ───
for (const [name, src] of [["web/app.js", appSrc], ["docs/demo/app.js", demoAppSrc]]) {
  assert.ok(src.includes("function shouldAutoExpandStartupBrief("), name + " must define shouldAutoExpandStartupBrief");
  assert.ok(src.includes("function isMatureLiveWorker("), name + " must define isMatureLiveWorker");
  assert.ok(src.includes("_hadRealProgress"), name + " must track _hadRealProgress across SSE resets");
  assert.ok(src.includes("_matureStartupGraceTimer"), name + " must guard mature live workers during transient startup meta/empty patch");
  assert.ok(!src.includes("else if (!curExp && nextExp && nextFold.classList.contains(\"is-startup-open\"))"), name + " must never auto-re-expand a collapsed task brief in patchTurnInPlace");
}

function createHarness({ width = 1194, height = 834, coarse = true, hoverNone = true, reducedMotion = false } = {}) {
  let nowMs = 1000;
  let timerSeq = 1;
  let rafSeq = 1;
  const timers = new Map();
  let rafQueue = [];
  const mkResp = (obj) => {
    const raw = JSON.stringify(obj);
    return { ok: true, status: 200, headers: { get: () => "application/json" }, json: async () => obj, text: async () => raw };
  };
  let fetchHandler = async () => mkResp({ ok: true, sessions: [], messages: [], earlier: 0, models: [] });

  function makeClassList(el) {
    const set = new Set();
    const sync = () => { el._className = [...set].join(" "); };
    return {
      _setFromString(s) {
        set.clear();
        for (const c of String(s || "").trim().split(/\s+/)) if (c) set.add(c);
        sync();
      },
      add: (...cs) => { for (const c of cs) if (c) set.add(c); sync(); },
      remove: (...cs) => { for (const c of cs) if (c) set.delete(c); sync(); },
      toggle: (c, f) => { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); sync(); return on; },
      contains: (c) => set.has(c),
      [Symbol.iterator]: () => set.values(),
      toString: () => [...set].join(" "),
    };
  }

  function decodeAttr(s) {
    return String(s || "").replace(/&quot;/g, '"').replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&");
  }

  function parseHtmlInto(parent, html) {
    parent.children = [];
    const src = String(html || "");
    const tagRe = /<\/?([a-zA-Z][a-zA-Z0-9-]*)([^>]*)>/g;
    const stack = [parent];
    let m;
    while ((m = tagRe.exec(src))) {
      const full = m[0];
      const tag = m[1].toUpperCase();
      const attrStr = m[2] || "";
      const isClose = full.startsWith("</");
      const isSelfClose = full.endsWith("/>") || tag === "IMG" || tag === "INPUT" || tag === "BR" || tag === "HR" || tag === "PATH";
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
      const top = stack[stack.length - 1];
      top.appendChild(node);
      if (!isSelfClose) stack.push(node);
    }
  }

  function matchesSimple(node, sel) {
    if (!node || !sel) return false;
    for (const rawPart of sel.split(",")) {
      const part = rawPart.trim();
      if (!part) continue;
      if (part.includes(" ")) {
        const tokens = part.split(/\s+/).filter(Boolean);
        if (!matchesSimple(node, tokens[tokens.length - 1])) continue;
        let cur = node.parentElement;
        let ti = tokens.length - 2;
        while (cur && ti >= 0) {
          if (matchesSimple(cur, tokens[ti])) ti--;
          cur = cur.parentElement;
        }
        if (ti < 0) return true;
        continue;
      }
      let ok = true;
      let rest = part;
      const attrMatches = [];
      rest = rest.replace(/\[([^\]]+)\]/g, (_, inner) => { attrMatches.push(inner); return ""; });
      const idM = rest.match(/#([a-zA-Z0-9_-]+)/);
      if (idM) {
        if (node.id !== idM[1]) ok = false;
        rest = rest.replace(idM[0], "");
      }
      const clsMatches = rest.match(/\.[a-zA-Z0-9_-]+/g) || [];
      for (const cm of clsMatches) {
        if (!node.classList?.contains(cm.slice(1))) ok = false;
        rest = rest.replace(cm, "");
      }
      if (rest && rest !== "*" && node.tagName !== rest.toUpperCase()) ok = false;
      for (const am of attrMatches) {
        const eq = am.indexOf("=");
        if (eq >= 0) {
          const k = am.slice(0, eq).trim();
          const v = am.slice(eq + 1).trim().replace(/^["']|["']$/g, "");
          if (node.getAttribute(k) !== v) ok = false;
        } else if (!node.hasAttribute(am.trim())) {
          ok = false;
        }
      }
      if (ok) return true;
    }
    return false;
  }

  function walkDescendants(root, pred) {
    for (const ch of root.children || []) {
      if (pred(ch)) return ch;
      const hit = walkDescendants(ch, pred);
      if (hit) return hit;
    }
    return null;
  }
  function collectDescendants(root, pred, out = []) {
    for (const ch of root.children || []) {
      if (pred(ch)) out.push(ch);
      collectDescendants(ch, pred, out);
    }
    return out;
  }

  function makeEl(id = "", tagName = "DIV") {
    const listeners = new Map(), attrs = new Map(), styles = new Map();
    let _innerHTML = "";
    const el = {
      id, tagName, _className: "", value: "", textContent: "",
      hidden: false, disabled: false, checked: false, open: false, inert: false, tabIndex: 0,
      title: "", href: "",
      dataset: {}, children: [], parentElement: null, parentNode: null,
      scrollTop: 0, scrollHeight: 1600, clientHeight: 720, scrollWidth: width, clientWidth: 620,
      offsetWidth: 620, offsetHeight: 720, offsetLeft: 0, offsetParent: {},
      _qs: {}, _qsa: {},
      style: {
        transform: "", opacity: "", transition: "", top: "", right: "", left: "", overflowAnchor: "", willChange: "",
        setProperty(k, v) { styles.set(k, String(v)); },
        getPropertyValue(k) { return styles.get(k) || ""; },
        removeProperty(k) { styles.delete(k); },
      },
      get isConnected() {
        let cur = el;
        while (cur) {
          if (cur.id === "wd-thread" || cur.id === "thread" || cur.id === "body" || cur.id === "html") return true;
          cur = cur.parentElement || cur.parentNode;
        }
        return false;
      },
      get className() { return el._className; },
      set className(v) { el.classList._setFromString(v); },
      get innerHTML() { return _innerHTML; },
      set innerHTML(v) {
        _innerHTML = String(v);
        if (tagName === "TEMPLATE" || id === "wd-thread" || id === "thread") {
          parseHtmlInto(tagName === "TEMPLATE" ? el.content : el, _innerHTML);
        }
      },
      get childElementCount() { return el.children.length || (_innerHTML ? 1 : 0); },
      get firstElementChild() { return el.children[0] || null; },
      get lastElementChild() { return el.children[el.children.length - 1] || null; },
      get nextElementSibling() {
        const p = el.parentElement;
        if (!p) return null;
        const i = p.children.indexOf(el);
        return i >= 0 && i + 1 < p.children.length ? p.children[i + 1] : null;
      },
      get outerHTML() { return "<" + tagName.toLowerCase() + ' class="' + el._className + '">' + _innerHTML + "</" + tagName.toLowerCase() + ">"; },
      setAttribute(k, v) {
        const val = String(v);
        attrs.set(k, val);
        if (k === "id") el.id = val;
        if (k === "class") el.classList._setFromString(val);
        if (k === "href") el.href = val;
        if (k === "title") el.title = val;
        if (k.startsWith("data-")) {
          const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
          el.dataset[camel] = val;
        }
      },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : ""; },
      removeAttribute(k) { attrs.delete(k); },
      hasAttribute(k) { return attrs.has(k); },
      addEventListener(type, fn) { if (!listeners.has(type)) listeners.set(type, []); listeners.get(type).push(fn); },
      removeEventListener(type, fn) { const l = listeners.get(type); if (l) listeners.set(type, l.filter((x) => x !== fn)); },
      dispatch(type, ev = {}) {
        const e = { type, target: el, currentTarget: el, defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, composedPath: () => [el], ...ev };
        for (const fn of [...(listeners.get(type) || [])]) fn(e);
        return e;
      },
      appendChild(c) {
        if (c.parentElement) c.parentElement.removeChild(c);
        c.parentElement = el; c.parentNode = el;
        el.children.push(c);
        return c;
      },
      insertBefore(c, ref) {
        if (c.parentElement) c.parentElement.removeChild(c);
        c.parentElement = el; c.parentNode = el;
        const idx = ref ? el.children.indexOf(ref) : -1;
        if (idx >= 0) el.children.splice(idx, 0, c);
        else el.children.push(c);
        return c;
      },
      insertAdjacentHTML(pos, html) {
        const tmp = makeEl("", "DIV");
        parseHtmlInto(tmp, html);
        if (pos === "afterbegin") {
          for (let i = tmp.children.length - 1; i >= 0; i--) el.insertBefore(tmp.children[i], el.firstElementChild);
        } else {
          for (const ch of [...tmp.children]) el.appendChild(ch);
        }
      },
      removeChild(c) {
        const idx = el.children.indexOf(c);
        if (idx >= 0) el.children.splice(idx, 1);
        c.parentElement = null; c.parentNode = null;
        return c;
      },
      replaceWith(next) {
        const p = el.parentElement;
        if (!p) return;
        const idx = p.children.indexOf(el);
        if (idx >= 0) {
          if (next.parentElement) next.parentElement.removeChild(next);
          next.parentElement = p; next.parentNode = p;
          p.children.splice(idx, 1, next);
          el.parentElement = null; el.parentNode = null;
        }
      },
      remove() { if (el.parentElement) el.parentElement.removeChild(el); },
      append(...ns) { for (const n of ns) if (n && typeof n === "object") el.appendChild(n); },
      querySelector(sel) {
        if (sel.startsWith(":scope > ")) {
          const rest = sel.slice(9).trim();
          const parts = rest.split(/\s+/);
          const direct = el.children.find((c) => matchesSimple(c, parts[0]));
          if (!direct) return null;
          return parts.length > 1 ? direct.querySelector(parts.slice(1).join(" ")) : direct;
        }
        const treeHit = walkDescendants(el, (n) => matchesSimple(n, sel));
        if (treeHit) return treeHit;
        if (sel === ".thread-skel") return _innerHTML.includes("thread-skel") ? makeEl("skel") : null;
        if (sel === ".wd-startup-note" || sel === ".wd-startup-fallback" || sel.includes("is-task-fold") || sel.includes("wd-startup-term")) return null;
        if (el._qs[sel]) return el._qs[sel];
        const c = makeEl(id + ":" + sel);
        el._qs[sel] = c;
        return c;
      },
      querySelectorAll(sel) {
        const treeHits = collectDescendants(el, (n) => matchesSimple(n, sel));
        if (treeHits.length) return treeHits;
        return el._qsa[sel] || [];
      },
      closest(sel) {
        let cur = el;
        while (cur) {
          if (matchesSimple(cur, sel)) return cur;
          cur = cur.parentElement || cur.parentNode;
        }
        return null;
      },
      contains(node) { return node === el || !!walkDescendants(el, (n) => n === node); },
      after() {}, focus() {}, blur() {}, click() { el.dispatch("click"); }, scrollIntoView() {},
      showModal() { el.open = true; }, close() { el.open = false; },
      matches(sel) { return matchesSimple(el, sel); },
      getBoundingClientRect() { return { top: 0, bottom: 56, left: 0, right: 480, width: 480, height: 56 }; },
    };
    el.classList = makeClassList(el);
    if (tagName === "TEMPLATE") el.content = makeEl("tpl-content", "FRAGMENT");
    return el;
  }

  const bySel = new Map();
  function getEl(sel) {
    if (!bySel.has(sel)) {
      const id = sel.startsWith("#") ? sel.slice(1) : sel;
      const el = makeEl(id);
      if (id === "wd-thread" || id === "thread") el.classList.add("thread");
      el.parentElement = makeEl(id + ":parent");
      bySel.set(sel, el);
    }
    return bySel.get(sel);
  }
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
  for (const hiddenId of ["#worker-drawer", "#worker-scrim", "#thread-drawer", "#file-view", "#super-search", "#collie-menu", "#wd-live", "#live", "#wd-summary"]) {
    getEl(hiddenId).hidden = true;
  }

  const docListeners = new Map();
  const storage = new Map();
  const openedES = [];
  class FakeEventSource {
    constructor(url) { this.url = String(url); this.closed = false; this._ls = new Map(); openedES.push(this); }
    addEventListener(type, fn) { if (!this._ls.has(type)) this._ls.set(type, []); this._ls.get(type).push(fn); }
    emit(type, payload) {
      if (this.closed) return;
      const data = typeof payload === "string" ? payload : JSON.stringify(payload);
      for (const fn of [...(this._ls.get(type) || [])]) fn({ type, data });
    }
    close() { this.closed = true; }
  }

  const doc = {
    documentElement: makeEl("html", "HTML"),
    body: makeEl("body", "BODY"),
    activeElement: null,
    hidden: false,
    hasFocus: () => true,
    createElement: (tag) => makeEl("", tag.toUpperCase()),
    createDocumentFragment: () => makeEl("frag", "FRAGMENT"),
    getElementById: (id) => getEl("#" + id),
    querySelector: (sel) => (sel === "dialog[open]" ? null : getEl(sel)),
    querySelectorAll: () => [],
    addEventListener(type, fn) { if (!docListeners.has(type)) docListeners.set(type, []); docListeners.get(type).push(fn); },
    removeEventListener() {},
  };
  doc.activeElement = doc.body;

  const evalMQ = (q) => {
    if (q.includes("prefers-reduced-motion: reduce")) return reducedMotion;
    if (q.includes("prefers-reduced-motion: no-preference")) return !reducedMotion;
    if (q.includes("min-width: 1px")) return true;
    if (q.includes("min-width: 1281px") && q.includes("pointer: fine")) return width >= 1281 && !coarse && !hoverNone;
    if (q.includes("max-width: 1000px")) return width <= 1000;
    if (q.includes("max-width: 760px")) return width <= 760;
    return false;
  };

  const ctx = {
    console, Math, Date, JSON, Set, Map, RegExp, Error, Promise, URL, URLSearchParams, Object, Array, Number, String, Boolean,
    setTimeout: (fn, ms = 0) => { const id = timerSeq++; timers.set(id, { id, fn, at: nowMs + (Number(ms) || 0) }); return id; },
    clearTimeout: (id) => { timers.delete(id); },
    setInterval: () => 1, clearInterval() {}, queueMicrotask,
    requestAnimationFrame: (fn) => { const id = rafSeq++; rafQueue.push({ id, fn }); return id; },
    cancelAnimationFrame: (id) => { rafQueue = rafQueue.filter((r) => r.id !== id); },
    document: doc,
    location: { hash: "#/collie", origin: "http://127.0.0.1:7788", href: "http://127.0.0.1:7788/#/collie", pathname: "/", search: "" },
    history: { state: null, pushState() {}, replaceState() {}, back() {} },
    navigator: { platform: "MacIntel", language: "zh-CN", clipboard: { writeText: async () => {} } },
    isSecureContext: true, innerWidth: width, innerHeight: height,
    CSS: { escape: (s) => String(s), supports: () => false },
    HTMLDialogElement: { prototype: {} },
    Blob, Uint8Array, TextEncoder, TextDecoder, atob, AbortController,
    crypto: { randomUUID: () => "wd-brief-uuid" },
    performance: { now: () => nowMs },
    Event: class Event { constructor(t) { this.type = t; } },
    CustomEvent: class CustomEvent { constructor(t, d) { this.type = t; this.detail = d?.detail; } },
    ResizeObserver: class { observe() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} disconnect() {} },
    EventSource: FakeEventSource,
    Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
    localStorage: { getItem: (k) => (storage.has(k) ? storage.get(k) : null), setItem: (k, v) => storage.set(k, String(v)), removeItem: (k) => storage.delete(k) },
    matchMedia: (q) => ({ matches: evalMQ(q), addEventListener() {} }),
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    getSelection: () => ({ isCollapsed: true, toString: () => "" }),
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    fetch: (url, init) => fetchHandler(String(url), init),
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;

  vm.runInNewContext(i18nSrc, ctx, { filename: "web/i18n.js" });
  const marker = "  boot();\n})();";
  const instrumented = appSrc.replace(
    marker,
    "  globalThis.__test = { setView: (v) => { view = v; }, setSup: (s) => { sup = normSup(s); }, setState: (s) => { state = s; }, setHist: (h) => { hist = h; }, openWorkerDrawer, closeWorkerDrawer, drawThread, threadCache, keepThread };\n})();",
  );
  vm.runInNewContext(instrumented, ctx, { filename: "web/app.js" });

  function flushRAF(rounds = 1) {
    for (let i = 0; i < rounds; i++) {
      nowMs += 16;
      const batch = rafQueue.splice(0, rafQueue.length);
      for (const item of batch) item.fn(nowMs);
    }
  }
  function advanceTimers(ms) {
    nowMs += ms;
    let guard = 0;
    while (guard++ < 128) {
      const due = [...timers.values()].filter((t) => t.at <= nowMs).sort((a, b) => a.at - b.at || a.id - b.id);
      if (!due.length) break;
      const item = due[0];
      timers.delete(item.id);
      item.fn();
    }
  }
  function clickDoc(target) {
    const ev = { type: "click", target, currentTarget: doc, defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {} };
    for (const fn of [...(docListeners.get("click") || [])]) fn(ev);
  }
  async function flushMicrotasks(n = 24) {
    for (let i = 0; i < n; i++) await new Promise((r) => setImmediate(r));
  }

  return { ctx, T: ctx.__test, getEl, openedES, flushRAF, advanceTimers, clickDoc, flushMicrotasks, mkResp, setFetch: (fn) => { fetchHandler = fn; } };
}

const taskGoalText = [
  "请先阅读 ~/.agents/skills/guide/SKILL.md 规范。",
  "",
  "### 任务目标",
  "排查并根治 iPad Worker 抽屉打开与切换时任务目标跳出来的问题。",
  "",
  "### 验收要求",
  "1. 已有对话的 Worker 打开时任务背景保持折叠且贴底。",
  "2. 刚派出的新 Worker 首条进展落地后平滑收起。",
].join("\n");

(async () => {
  // ─── Case 1: Mature live worker receiving meta{structured:false} + log holds skeleton 950ms, never expands brief ───
  {
    const H = createHarness({ width: 1194, height: 834 });
    const oldCreatedAt = new Date(Date.now() - 6 * 60_000).toISOString();
    H.T.setView("collie");
    H.T.setState({
      agents: [{ pane_id: "w1:p1", name: "wk-mature", kind: "codex", status: "working", is_agent: true, cwd: "/tmp/demo" }],
      shells: [], machines: [],
    });
    H.T.setSup({
      router: { status: "idle", alive: true },
      workers: [{ name: "wk-mature", pane_id: "w1:p1", kind: "codex", status: "working", task: taskGoalText, created_at: oldCreatedAt, cwd: "/tmp/demo", ended: false }],
      entries: [],
    });

    H.T.openWorkerDrawer({ worker: "wk-mature" });
    const wd = H.getEl("#worker-drawer");
    const th = H.getEl("#wd-thread");
    const es = H.openedES[H.openedES.length - 1];

    // Tick 1 emits structured:false + log while /chat attaches transcript
    es.emit("meta", { kind: "codex", status: "working", structured: false });
    es.emit("log", { text: "still connecting..." });
    H.flushRAF(2);
    wd.dispatch("transitionend", { propertyName: "transform" });
    assert.ok(th.querySelector(".thread-skel"), "mature live worker holds calm skeleton during transient structured:false grace window");
    assert.equal(th.querySelector(".msg.user.is-task-fold"), null, "mature live worker does NOT flash task brief before real transcript tick");

    // Tick 2 (700ms) emits reset + structured patch with real messages -> mounts directly collapsed
    H.advanceTimers(700);
    es.emit("reset", {});
    es.emit("meta", { kind: "codex", status: "working", structured: true });
    es.emit("patch", {
      base: 0, from: 0,
      msgs: [
        { kind: "user", turn_id: "t1", text: taskGoalText },
        { kind: "tool", turn_id: "t1", step_id: "s1", name: "Read", category: "read", input: "web/app.js", output: "ok" },
        { kind: "assistant", turn_id: "t1", phase: "interim", text: "已经定位关键调用链，正在验证修复方案。" },
      ],
    });
    const fold = th.querySelector('.msg.user.is-task-fold[data-initial-task="1"]');
    assert.ok(fold, "real transcript renders folded task brief row");
    assert.equal(fold.classList.contains("is-expanded"), false, "mature worker task brief stays collapsed on arrival");
    assert.equal(fold.classList.contains("is-startup-open"), false, "mature worker task brief never gets is-startup-open");
    assert.equal(th._hadRealProgress, true, "real transcript marks _hadRealProgress");

    // Even if a subsequent SSE reconnect emits reset + structured:false + empty patch, brief never pops open!
    es.emit("reset", {});
    es.emit("meta", { kind: "codex", status: "working", structured: false });
    es.emit("patch", { base: 0, from: 0, msgs: [] });
    H.advanceTimers(1000);
    const foldAfterGrace = th.querySelector('.msg.user.is-task-fold[data-initial-task="1"]');
    assert.ok(foldAfterGrace, "after grace expiry without transcript, fallback task brief renders");
    assert.equal(foldAfterGrace.classList.contains("is-expanded"), false, "mature worker grace fallback keeps task brief calmly collapsed (never auto-expanded)");
    assert.equal(foldAfterGrace.classList.contains("is-startup-open"), false, "mature worker grace fallback carries no is-startup-open");
    H.T.closeWorkerDrawer({ immediate: true });
  }

  // ─── Case 2: Mature live worker receiving empty patch([]) during iPad is-sheet-prep does NOT flash brief ───
  {
    const H = createHarness({ width: 1194, height: 834 });
    const oldCreatedAt = new Date(Date.now() - 8 * 60_000).toISOString();
    H.T.setView("collie");
    H.T.setState({
      agents: [{ pane_id: "w2:p1", name: "wk-empty", kind: "claude", status: "working", is_agent: true, cwd: "/tmp/demo" }],
      shells: [], machines: [],
    });
    H.T.setSup({
      router: { status: "idle", alive: true },
      workers: [{ name: "wk-empty", pane_id: "w2:p1", kind: "claude", status: "working", task: taskGoalText, created_at: oldCreatedAt, cwd: "/tmp/demo", ended: false }],
      entries: [],
    });
    H.T.openWorkerDrawer({ worker: "wk-empty" });
    const wd = H.getEl("#worker-drawer");
    const th = H.getEl("#wd-thread");
    const es = H.openedES[H.openedES.length - 1];
    assert.equal(wd.classList.contains("is-sheet-prep"), true, "iPad open begins in is-sheet-prep");

    es.emit("meta", { kind: "claude", status: "working", structured: true });
    es.emit("patch", { base: 0, from: 0, msgs: [] });
    assert.ok(th.querySelector(".thread-skel"), "empty patch during is-sheet-prep keeps Frame-0 skeleton");
    assert.equal(th.querySelector(".wd-startup-note"), null, "empty patch on mature worker never mounts startup note immediately");
    H.flushRAF(2);
    wd.dispatch("transitionend", { propertyName: "transform" });
    assert.ok(th.querySelector(".thread-skel"), "skeleton remains calm while real messages arrive within grace window");

    H.advanceTimers(500);
    es.emit("patch", {
      base: 0, from: 0,
      msgs: [
        { kind: "user", turn_id: "t1", text: taskGoalText },
        { kind: "assistant", turn_id: "t1", phase: "final", text: "修复验证通过。" },
      ],
    });
    const fold = th.querySelector('.msg.user.is-task-fold[data-initial-task="1"]');
    assert.ok(fold && !fold.classList.contains("is-expanded"), "real patch renders collapsed brief with zero pop-out");
    H.T.closeWorkerDrawer({ immediate: true });
  }

  // ─── Case 3: Booting worker receiving bulk/completed transcript directly mounts collapsed without +317px re-expand ───
  {
    const H = createHarness({ width: 1194, height: 834 });
    const freshCreatedAt = new Date(Date.now() - 2000).toISOString();
    H.T.setView("collie");
    H.T.setState({
      agents: [{ pane_id: "w3:p1", name: "wk-boot-bulk", kind: "claude", status: "starting", is_agent: true, cwd: "/tmp/demo" }],
      shells: [], machines: [],
    });
    H.T.setSup({
      router: { status: "idle", alive: true },
      workers: [{ name: "wk-boot-bulk", pane_id: "w3:p1", kind: "claude", status: "starting", task: taskGoalText, created_at: freshCreatedAt, cwd: "/tmp/demo", ended: false }],
      entries: [],
    });
    H.T.openWorkerDrawer({ worker: "wk-boot-bulk", immediate: true });
    const th = H.getEl("#wd-thread");
    const es = H.openedES[H.openedES.length - 1];

    es.emit("meta", { kind: "claude", status: "starting", structured: false });
    const fold0 = th.querySelector('.msg.user.is-task-fold[data-initial-task="1"]');
    assert.equal(fold0.classList.contains("is-expanded"), true, "truly booting worker still auto-expands brief while empty");

    // Bulk transcript with reply lands -> must NOT re-expand via scheduleStartupBriefAutoCollapse!
    es.emit("reset", {});
    es.emit("patch", {
      base: 0, from: 0,
      msgs: [
        { kind: "user", turn_id: "t1", text: taskGoalText },
        { kind: "tool", turn_id: "t1", step_id: "s1", name: "Read", category: "read", input: "a.go", output: "ok" },
        { kind: "tool", turn_id: "t1", step_id: "s2", name: "Read", category: "read", input: "b.go", output: "ok" },
        { kind: "assistant", turn_id: "t1", phase: "final", text: "已经完成全部改动并跑通测试。" },
      ],
    });
    const fold1 = th.querySelector('.msg.user.is-task-fold[data-initial-task="1"]');
    assert.equal(fold1.classList.contains("is-expanded"), false, "bulk/completed transcript mounts directly collapsed without Frame-0 re-expand");
    assert.equal(fold1.classList.contains("is-startup-open"), false, "bulk/completed transcript never attaches is-startup-open");
    H.T.closeWorkerDrawer({ immediate: true });
  }

  // ─── Case 4: patchTurnInPlace never auto-re-expands an already collapsed brief on idle -> working status flip ───
  {
    const H = createHarness({ width: 1440, height: 900, coarse: false, hoverNone: false });
    H.T.setView("collie");
    H.T.setState({
      agents: [{ pane_id: "w4:p1", name: "wk-flip", kind: "claude", status: "idle", is_agent: true, cwd: "/tmp/demo" }],
      shells: [], machines: [],
    });
    H.T.setSup({
      router: { status: "idle", alive: true },
      workers: [{ name: "wk-flip", pane_id: "w4:p1", kind: "claude", status: "idle", task: taskGoalText, cwd: "/tmp/demo", ended: false }],
      entries: [],
    });
    H.T.openWorkerDrawer({ worker: "wk-flip", immediate: true });
    const th = H.getEl("#wd-thread");
    const es = H.openedES[H.openedES.length - 1];

    es.emit("patch", { base: 0, from: 0, msgs: [{ kind: "user", turn_id: "t1", text: taskGoalText }] });
    const foldIdle = th.querySelector('.msg.user.is-task-fold[data-initial-task="1"]');
    assert.equal(foldIdle.classList.contains("is-expanded"), false, "idle [user]-only turn starts collapsed");

    // Flip worker to working -> patchTurnInPlace must NEVER auto-pop-open the already-collapsed fold!
    H.T.setState({
      agents: [{ pane_id: "w4:p1", name: "wk-flip", kind: "claude", status: "working", is_agent: true, cwd: "/tmp/demo" }],
      shells: [], machines: [],
    });
    H.T.setSup({
      router: { status: "idle", alive: true },
      workers: [{ name: "wk-flip", pane_id: "w4:p1", kind: "claude", status: "working", task: taskGoalText, cwd: "/tmp/demo", ended: false }],
      entries: [],
    });
    es.emit("live", { status: "working", tail: "thinking" });
    await H.flushMicrotasks();
    const foldAfterFlip = th.querySelector('.msg.user.is-task-fold[data-initial-task="1"]');
    assert.equal(foldAfterFlip.classList.contains("is-expanded"), false, "status flip idle->working must NOT auto-re-expand a collapsed task brief");
    H.T.closeWorkerDrawer({ immediate: true });
  }

  // ─── Case 5: Ended worker before /api/history refreshes never splashes raw supW.task as assistant bubble ───
  {
    const H = createHarness({ width: 1194, height: 834 });
    let resolveHist;
    const histPromise = new Promise((r) => { resolveHist = r; });
    H.setFetch(async (url) => {
      if (url.includes("/api/history")) {
        const sessions = await histPromise;
        return H.mkResp({ sessions });
      }
      if (url.includes("/api/transcript")) {
        return H.mkResp({
          messages: [
            { kind: "user", turn_id: "e1", text: taskGoalText },
            { kind: "assistant", turn_id: "e1", phase: "final", text: "历史记录加载完成。" },
          ],
          earlier: 0,
        });
      }
      return H.mkResp({ ok: true });
    });
    H.T.setView("collie");
    H.T.setState({ agents: [], shells: [], machines: [] });
    H.T.setHist([]);
    H.T.setSup({
      router: { status: "idle", alive: true },
      workers: [{ name: "wk-slow-hist", kind: "claude", status: "done", task: taskGoalText, last_report: "", cwd: "/tmp/demo", ended: true }],
      entries: [],
    });

    H.T.openWorkerDrawer({ worker: "wk-slow-hist" });
    const wd = H.getEl("#worker-drawer");
    const th = H.getEl("#wd-thread");
    assert.ok(th.querySelector(".thread-skel"), "ended worker without last_report holds calm skeleton while /api/history catches up");
    assert.equal(th.innerHTML.includes("任务目标"), false, "raw supW.task must NEVER flash as assistant message before /api/history resolves");

    H.flushRAF(2);
    wd.dispatch("transitionend", { propertyName: "transform" });
    resolveHist([{ id: "h-slow", name: "wk-slow-hist", kind: "claude", session: "s-slow", cwd: "/tmp/demo", title: "慢历史" }]);
    await H.flushMicrotasks(12);
    const fold = th.querySelector('.msg.user.is-task-fold[data-initial-task="1"]');
    assert.ok(fold && !fold.classList.contains("is-expanded"), "resolved history mounts cleanly with collapsed task brief");
    H.T.closeWorkerDrawer({ immediate: true });

    // Subcase 5b: when /api/history confirms genuinely no transcript and no last_report, supW.task renders collapsed (not raw assistant msg)
    H.setFetch(async () => H.mkResp({ sessions: [] }));
    H.T.setHist([]);
    H.T.setSup({
      router: { status: "idle", alive: true },
      workers: [{ name: "wk-no-hist", kind: "claude", status: "done", task: taskGoalText, last_report: "", cwd: "/tmp/demo", ended: true }],
      entries: [],
    });
    H.T.openWorkerDrawer({ worker: "wk-no-hist", immediate: true });
    await H.flushMicrotasks(12);
    assert.equal(th.querySelector(":scope > .msg.assistant"), null, "missing-history fallback never renders supW.task as an assistant bubble");
    const foldFallback = th.querySelector('.msg.user.is-task-fold[data-initial-task="1"]');
    assert.ok(foldFallback && !foldFallback.classList.contains("is-expanded"), "missing-history fallback renders supW.task cleanly collapsed");
    H.T.closeWorkerDrawer({ immediate: true });
  }

  // ─── Case 6: #wd-summary stability on iPad (no flash on empty supW.task cold open or preamble notebook title) ───
  {
    const H = createHarness({ width: 1194, height: 834 });
    H.setFetch(async (url) => {
      if (url.includes("/api/transcript")) {
        return H.mkResp({
          messages: [
            { kind: "user", turn_id: "h1", text: taskGoalText },
            { kind: "assistant", turn_id: "h1", phase: "final", text: "完成。" },
          ],
          earlier: 0,
        });
      }
      return H.mkResp({ ok: true });
    });
    H.T.setView("collie");
    H.T.setState({ agents: [], shells: [], machines: [] });
    H.T.setHist([{ id: "h-notask", name: "wk-notask", kind: "claude", session: "s-notask", cwd: "/tmp/demo", title: "无任务字段" }]);
    H.T.setSup({
      router: { status: "idle", alive: true },
      workers: [
        { name: "wk-notask", kind: "claude", status: "done", task: "", last_report: "任务目标：修复头部摘要闪现", cwd: "/tmp/demo", ended: true },
        { name: "wk-preamble", kind: "claude", status: "done", task: taskGoalText, last_report: "已完成", cwd: "/tmp/demo", ended: true },
      ],
      entries: [],
    });
    const wdSummary = H.getEl("#wd-summary");
    H.T.openWorkerDrawer({ worker: "wk-notask" });
    assert.equal(wdSummary.hidden, true, "cold open of history worker without supW.task keeps #wd-summary hidden during load (0 header flash)");
    H.flushRAF(2);
    H.getEl("#worker-drawer").dispatch("transitionend", { propertyName: "transform" });
    await H.flushMicrotasks(12);
    assert.equal(wdSummary.hidden, true, "#wd-summary stays hidden after transcript renders 任务背景 fold row");
    H.T.closeWorkerDrawer({ immediate: true });

    // Notebook click whose title matches the extracted 任务目标 inside a preamble-prefixed supW.task -> hidden from Frame 0
    H.T.openWorkerDrawer({ worker: "wk-preamble", title: "排查并根治 iPad Worker 抽屉打开与切换时任务目标跳出来的问题。" });
    assert.equal(wdSummary.hidden, true, "notebook title matching extractCleanIntent(supW.task) hides duplicate #wd-summary from Frame 0");
    H.T.closeWorkerDrawer({ immediate: true });
  }

  // ─── Case 7: iPad warm reopen after display:none scrollTop=0 reset keeps _fresh=true & resume pins on rAF #1 ───
  {
    const H = createHarness({ width: 1194, height: 834 });
    H.T.setView("collie");
    H.T.setState({
      agents: [{ pane_id: "w7:p1", name: "wk-warm", kind: "claude", status: "working", is_agent: true, cwd: "/tmp/demo" }],
      shells: [], machines: [],
    });
    H.T.setSup({
      router: { status: "idle", alive: true },
      workers: [{ name: "wk-warm", pane_id: "w7:p1", kind: "claude", status: "working", task: taskGoalText, created_at: new Date(Date.now() - 5 * 60_000).toISOString(), cwd: "/tmp/demo", ended: false }],
      entries: [],
    });
    const wd = H.getEl("#worker-drawer");
    const th = H.getEl("#wd-thread");
    H.T.openWorkerDrawer({ worker: "wk-warm" });
    const es1 = H.openedES[H.openedES.length - 1];
    H.flushRAF(2);
    wd.dispatch("transitionend", { propertyName: "transform" });
    es1.emit("patch", {
      base: 0, from: 0,
      msgs: [
        { kind: "user", turn_id: "t1", text: taskGoalText },
        { kind: "assistant", turn_id: "t1", phase: "interim", text: "第一段输出" },
      ],
    });
    assert.equal(th.scrollTop, th.scrollHeight, "initial open pins to bottom");

    // Close completely (display:none resets scrollTop to 0 on WebKit/Safari)
    H.T.closeWorkerDrawer();
    wd.dispatch("transitionend", { propertyName: "transform" });
    assert.equal(wd.hidden, true, "drawer hidden after close");
    th.scrollTop = 0;

    // Warm reopen -> _fresh restored to true so an SSE patch before pin finishes still sticks to bottom
    H.T.openWorkerDrawer({ worker: "wk-warm" });
    assert.equal(th._fresh, true, "warm reopen sets _fresh=true when trackedAtBottom so display:none scrollTop=0 cannot stall at top");
    H.flushRAF(1);
    assert.equal(th.scrollTop, th.scrollHeight, "rAF #1 prep frame pins warm reopen back to bottom before slide");
    H.flushRAF(1);
    wd.dispatch("transitionend", { propertyName: "transform" });

    // Mid-close reopen (resume: true) -> rAF #1 pins immediately instead of waiting 270ms
    H.T.closeWorkerDrawer();
    H.advanceTimers(80);
    th.scrollTop = 0;
    H.T.openWorkerDrawer({ worker: "wk-warm" });
    assert.equal(wd.classList.contains("is-sheet-prep"), false, "mid-close reopen uses resume path");
    H.flushRAF(1);
    assert.equal(th.scrollTop, th.scrollHeight, "mid-close resume pins to bottom on rAF #1");
    H.T.closeWorkerDrawer({ immediate: true });
  }

  console.log("ALL_WD_BRIEF_JUMP_TESTS_OK");
})().catch((err) => { console.error(err); process.exit(1); });
`
	cmd := exec.Command("node", "-e", script)
	cmd.Dir = filepath.Join("..", "..")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("worker drawer brief jump regression test failed: %v\n%s", err, out)
	}
	t.Log(string(out))
}
