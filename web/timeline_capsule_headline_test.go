package web

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTimelineCapsuleHeadlineAndLiveTimerAttribution(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const appSrc = fs.readFileSync(process.argv[1], "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");

function createHarness() {
  const width = 1440;
  const height = 900;
  let nowMs = 500_000;
  let timerSeq = 1;
  let intervalSeq = 1;
  let rafSeq = 1;
  const timers = new Map();
  const intervals = new Map();
  let rafQueue = [];
  const microtasks = [];
  const storeMap = new Map();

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
      const isSelfClose = hm[4] === "/" || tag === "IMG" || tag === "INPUT" || tag === "BR" || tag === "HR" || tag === "PATH" || tag === "CIRCLE";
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

  function matchesSimple(node, sel) {
    if (!node || !sel) return false;
    for (const rawPart of sel.split(",")) {
      const part = rawPart.trim();
      if (!part) continue;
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

  function makeEl(id = "", tagName = "DIV") {
    const listeners = new Map(), attrs = new Map(), styles = new Map();
    const el = {
      id, tagName, nodeType: 1, _className: "", _textOnly: "",
      value: "", hidden: false, disabled: false, checked: false, open: false, inert: false, tabIndex: 0,
      title: "", href: "",
      dataset: {}, children: [], parentElement: null, parentNode: null,
      scrollTop: 0, clientHeight: 760, scrollWidth: 480, clientWidth: 480, offsetWidth: 480,
      style: {
        transform: "", opacity: "", transition: "", overflowAnchor: "", willChange: "", width: "", height: "",
        setProperty(k, v) { styles.set(k, String(v)); },
        getPropertyValue(k) { return styles.get(k) || ""; },
        removeProperty(k) { styles.delete(k); },
      },
      get childNodes() { return el.children; },
      get offsetHeight() { return el.clientHeight || 40; },
      get scrollHeight() { return Math.max(el.clientHeight, (el.children.length || 1) * 260); },
      get isConnected() {
        let cur = el;
        while (cur) {
          if (cur.id === "wd-thread" || cur.id === "thread" || cur.id === "body" || cur.id === "html") return true;
          cur = cur.parentElement || cur.parentNode;
        }
        return false;
      },
      get firstElementChild() { return el.children[0] || null; },
      get lastElementChild() { return el.children[el.children.length - 1] || null; },
      get childElementCount() { return el.children.length; },
      get nextElementSibling() {
        const p = el.parentElement; if (!p) return null;
        const i = p.children.indexOf(el); return i >= 0 ? (p.children[i + 1] || null) : null;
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
      set innerHTML(v) { parseHtmlInto(el, String(v ?? "")); },
      get outerHTML() {
        const tag = el.tagName.toLowerCase();
        const parts = [];
        if (el.id) parts.push('id="' + escAttr(el.id) + '"');
        if (el._className) parts.push('class="' + escAttr(el._className) + '"');
        if (el.open && tag === "details") parts.push("open");
        const seenData = new Set();
        for (const [k, v] of attrs.entries()) {
          if (k === "id" || k === "class" || k === "open") continue;
          if (k.startsWith("data-")) seenData.add(k);
          parts.push(k + '="' + escAttr(v) + '"');
        }
        for (const [dk, dv] of Object.entries(el.dataset)) {
          if (dv === undefined) continue;
          const attrName = "data-" + dk.replace(/[A-Z]/g, (m) => "-" + m.toLowerCase());
          if (!seenData.has(attrName)) parts.push(attrName + '="' + escAttr(dv) + '"');
        }
        const attrOut = parts.length ? " " + parts.join(" ") : "";
        return "<" + tag + attrOut + ">" + el.innerHTML + "</" + tag + ">";
      },
      setAttribute(k, v) {
        attrs.set(k, String(v));
        if (k === "class") el.classList._setFromString(v);
        else if (k === "id") el.id = String(v);
        else if (k === "open") el.open = true;
        else if (k === "inert") el.inert = true;
        else if (k.startsWith("data-")) {
          const ck = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
          el.dataset[ck] = String(v);
        }
      },
      getAttribute(k) {
        if (k === "class") return el._className;
        if (k === "id") return el.id;
        if (k.startsWith("data-")) {
          const ck = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
          if (ck in el.dataset && el.dataset[ck] !== undefined) return String(el.dataset[ck]);
        }
        return attrs.has(k) ? attrs.get(k) : null;
      },
      hasAttribute(k) {
        if (k === "open" && el.open) return true;
        if (attrs.has(k)) return true;
        if (k.startsWith("data-")) {
          const ck = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
          return ck in el.dataset && el.dataset[ck] !== undefined;
        }
        return false;
      },
      removeAttribute(k) {
        attrs.delete(k);
        if (k === "open") el.open = false;
        if (k === "inert") el.inert = false;
        if (k.startsWith("data-")) {
          const ck = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
          delete el.dataset[ck];
        }
      },
      appendChild(child) {
        if (!child) return child;
        if (child.parentElement) child.parentElement.removeChild(child);
        child.parentElement = el; child.parentNode = el;
        el.children.push(child);
        return child;
      },
      insertBefore(child, ref) {
        if (!child) return child;
        if (child.parentElement) child.parentElement.removeChild(child);
        child.parentElement = el; child.parentNode = el;
        const idx = ref ? el.children.indexOf(ref) : -1;
        if (idx >= 0) el.children.splice(idx, 0, child); else el.children.push(child);
        return child;
      },
      insertAdjacentHTML(pos, html) {
        const tmp = makeEl("", "TEMPLATE");
        parseHtmlInto(tmp, html);
        const nodes = [...tmp.children];
        if (pos === "afterbegin") {
          const first = el.children[0] || null;
          for (const n of nodes) el.insertBefore(n, first);
        } else {
          for (const n of nodes) el.appendChild(n);
        }
      },
      removeChild(child) {
        const i = el.children.indexOf(child);
        if (i >= 0) { el.children.splice(i, 1); child.parentElement = null; child.parentNode = null; }
        return child;
      },
      remove() { if (el.parentElement) el.parentElement.removeChild(el); },
      replaceWith(next) {
        const p = el.parentElement; if (!p) return;
        const i = p.children.indexOf(el);
        if (i >= 0) {
          if (next.parentElement) next.parentElement.removeChild(next);
          p.children[i] = next; next.parentElement = p; next.parentNode = p;
          el.parentElement = null; el.parentNode = null;
        }
      },
      addEventListener(type, fn) { if (!listeners.has(type)) listeners.set(type, new Set()); listeners.get(type).add(fn); },
      removeEventListener(type, fn) { listeners.get(type)?.delete(fn); },
      closest(sel) {
        let cur = el;
        while (cur) { if (matchesSimple(cur, sel)) return cur; cur = cur.parentElement; }
        return null;
      },
      querySelector(sel) {
        if (sel.startsWith(":scope > ")) {
          const sub = sel.slice(9).trim();
          if (sub.includes(" ")) {
            const sp = sub.indexOf(" ");
            const direct = sub.slice(0, sp), rest = sub.slice(sp + 1).trim();
            for (const c of el.children) if (matchesSimple(c, direct)) { const h = c.querySelector(rest); if (h) return h; }
            return null;
          }
          return el.children.find((c) => matchesSimple(c, sub)) || null;
        }
        return walk(el, (n) => matchesSimple(n, sel));
      },
      querySelectorAll(sel) {
        if (sel.startsWith(":scope > ")) {
          const sub = sel.slice(9).trim();
          return el.children.filter((c) => matchesSimple(c, sub));
        }
        return collect(el, (n) => matchesSimple(n, sel));
      },
      getBoundingClientRect() { return { top: 60, bottom: 700, height: 640, left: 0, right: width, width }; },
      append(...ns) { for (const n of ns) if (n && typeof n === "object") el.appendChild(n); },
      after() {}, click() {}, scrollIntoView() {},
      showModal() { el.open = true; }, close() { el.open = false; },
      matches(sel) { return matchesSimple(el, sel); },
      contains(other) { let cur = other; while (cur) { if (cur === el) return true; cur = cur.parentElement; } return false; },
      focus() {}, blur() {}, scrollTo() {},
    };
    el.classList = makeClassList(el);
    if (tagName === "TEMPLATE") {
      el.content = { get children() { return el.children; } };
    }
    return el;
  }

  const els = new Map();
  function getEl(sel) {
    if (!els.has(sel)) {
      const e = makeEl(sel.startsWith("#") ? sel.slice(1) : sel);
      e.parentElement = makeEl(e.id + ":parent");
      els.set(sel, e);
    }
    return els.get(sel);
  }
  const body = getEl("#body"); body.id = "body";
  const htmlEl = getEl("#html"); htmlEl.id = "html";
  const wdEl = getEl("#worker-drawer"); wdEl.hidden = false;
  const wdChat = getEl("#wd-chat");
  const wdThread = getEl("#wd-thread");
  wdChat.appendChild(wdThread);
  wdEl.appendChild(wdChat);
  const viewerEl = getEl("#viewer");
  viewerEl.classList.add("viewer", "chatbg");
  const detailThread = getEl("#thread");
  viewerEl.appendChild(detailThread);

  const noop = () => {};
  const ctx = {
    console,
    Date: Object.assign(function (...a) { return new Date(...a); }, { now: () => nowMs }),
    setTimeout: (fn, ms = 0) => { const id = timerSeq++; timers.set(id, { fn, due: nowMs + Math.max(0, Number(ms) || 0) }); return id; },
    clearTimeout: (id) => { timers.delete(id); },
    setInterval: (fn, ms = 0) => { const id = intervalSeq++; intervals.set(id, { fn, ms }); return id; },
    clearInterval: (id) => { intervals.delete(id); },
    requestAnimationFrame: (fn) => { const id = rafSeq++; rafQueue.push({ id, fn }); return id; },
    cancelAnimationFrame: (id) => { rafQueue = rafQueue.filter((r) => r.id !== id); },
    queueMicrotask: (fn) => microtasks.push(fn),
    performance: { now: () => nowMs },
    innerWidth: width, innerHeight: height, devicePixelRatio: 2,
    visualViewport: { height, width, offsetTop: 0, scale: 1, addEventListener: noop, removeEventListener: noop },
    navigator: { userAgent: "Mozilla/5.0", platform: "MacIntel", language: "zh-CN", languages: ["zh-CN"], clipboard: { writeText: async () => {} } },
    location: { hash: "#/collie", origin: "http://127.0.0.1:7788", pathname: "/", search: "" },
    history: { state: {}, replaceState: noop, pushState: noop },
    localStorage: {
      getItem: (k) => (storeMap.has(k) ? storeMap.get(k) : null),
      setItem: (k, v) => { storeMap.set(k, String(v)); },
      removeItem: (k) => { storeMap.delete(k); },
    },
    sessionStorage: { getItem: () => null, setItem: noop, removeItem: noop },
    matchMedia: () => ({ matches: false, addEventListener: noop }),
    CSS: { escape: (s) => String(s), supports: () => true },
    URL, URLSearchParams,
    Event: class { constructor(t) { this.type = t; } },
    HTMLElement: { prototype: {} }, HTMLDialogElement: { prototype: {} },
    ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    EventSource: class { close() {} addEventListener() {} removeEventListener() {} },
    getComputedStyle: () => ({ opacity: "1", marginTop: "0px", marginBottom: "0px", paddingLeft: "12px", paddingRight: "12px", getPropertyValue: () => "" }),
    fetch: async () => ({ ok: true, status: 200, headers: { get: () => "application/json" }, json: async () => ({ ok: true }), text: async () => "{}" }),
    addEventListener: noop, removeEventListener: noop, dispatchEvent: noop,
    document: {
      documentElement: htmlEl,
      head: makeEl("head", "HEAD"),
      body,
      activeElement: null, hidden: false, visibilityState: "visible",
      querySelector: (sel) => (sel.includes(".in-active-thread") ? null : getEl(sel)),
      querySelectorAll: () => [],
      createElement: (tag) => makeEl("", String(tag || "DIV").toUpperCase()),
      addEventListener: noop, removeEventListener: noop,
    },
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;

  vm.runInNewContext(i18nSrc, ctx, { filename: "web/i18n.js" });
  ctx.CollieI18n.setLang("zh", { persist: false, notify: false });

  const marker = "  boot();\n})();";
  assert.ok(appSrc.includes(marker), "boot marker must match");
  const expose = [
    "  globalThis.__tlCap = {",
    "    drawThread, ensureTlState, tlActiveLiveHeadline,",
    "    setView: (v, cur = null) => { view = v; current = cur; },",
    "    setState: (s) => { state = { ok: true, machines: [], agents: [], shells: [], ...s }; },",
    "    setSup: (s) => { sup = { router: { alive: true, status: 'idle' }, entries: [], workers: [], ...s }; },",
    "    setLastLive: (v) => { lastLive = v; },",
    "    setLang: (lang) => ctxLang(lang),",
    "  };",
    "  function ctxLang(l) { globalThis.CollieI18n.setLang(l, { persist: false, notify: false }); }",
    "})();",
  ].join("\n");
  vm.runInNewContext(appSrc.replace(marker, expose), ctx, { filename: "web/app.js" });

  return {
    T: ctx.__tlCap,
    ctx,
    getEl,
    intervals,
    nowMs: () => nowMs,
    advanceMs: (delta) => { nowMs += delta; },
    tickInterval: (id) => {
      const entry = intervals.get(id);
      assert.ok(entry, "expected active interval " + id);
      entry.fn();
    },
  };
}

// 1. Direct helper check: tlActiveLiveHeadline returns null when no step is running.
{
  const H = createHarness();
  const nonRunningSteps = [
    { kind: "thought", running: false, target: "Analyzing Batched Events", startedAt: 1000 },
    { kind: "tool", category: "command", rawName: "Bash", running: false, target: "collie reply --re t102", cmd: "collie reply --re t102", startedAt: 2000 },
  ];
  assert.equal(H.T.tlActiveLiveHeadline(nonRunningSteps), null, "must not fall back to completed steps when none are running");
}

// 2. End-to-end #thread timeline capsule lifecycle:
//    (a) Running step -> single-step liveHead + step startedAt (no 0.1s vs 2m24s mismatch)
//    (b) All steps done while agent still working -> "正在思考 · <counts>" + user.started_at + 100ms ticker stays alive
//    (c) Fallback to turnStartedAt when user.started_at is missing + bilingual (en) check
//    (d) Waiting & Done transitions stop the 100ms ticker cleanly
{
  const H = createHarness();
  const th = H.getEl("#thread");
  H.T.setView("pane", "router:0");
  H.T.setState({
    agents: [{ pane_id: "router:0", name: "collie", kind: "claude", status: "working", is_agent: true, cwd: "/workspace/app" }],
  });
  H.T.setLastLive({ status: "working", tail: "Doodling...", meta: "2m 43s · 14.8k tokens" });

  // Timeline timestamps:
  // nowMs = 500_000
  // user.started_at = 337_000 (elapsed = 163_000ms = 2m 43s)
  // first step started_at = 356_000 (elapsed = 144_000ms = 2m 24s)
  // active reply command started_at = 499_700 (elapsed = 300ms = 0.3s)
  const userStartedAt = H.nowMs() - 163_000;
  const firstStepStartedAt = H.nowMs() - 144_000;
  const activeCmdStartedAt = H.nowMs() - 300;

  // Expand capsule so both header .tl-cap-dur and step .tl-dur are mounted simultaneously.
  H.T.ensureTlState(th).openTurnIds.add("t-main");

  const msgsRunning = [
    { kind: "user", turn_id: "t-main", started_at: userStartedAt, text: "Check batched updates" },
    { kind: "thought", turn_id: "t-main", step_id: "s-1", status: "done", started_at: firstStepStartedAt, duration_ms: 13_500, summary: "Analyzing Batched Events", text: "Checking batched events." },
    { kind: "tool", turn_id: "t-main", step_id: "s-2", name: "Read", status: "done", started_at: firstStepStartedAt + 14_000, duration_ms: 40, input: JSON.stringify({ file_path: "/workspace/app/README.md" }), output: "ok" },
    { kind: "tool", turn_id: "t-main", step_id: "s-3", name: "Read", status: "done", started_at: firstStepStartedAt + 14_100, duration_ms: 35, input: JSON.stringify({ file_path: "/workspace/app/REPORT.md" }), output: "ok" },
    { kind: "tool", turn_id: "t-main", step_id: "s-4", name: "Bash", status: "done", started_at: firstStepStartedAt + 15_000, duration_ms: 180, input: JSON.stringify({ command: "collie search --limit 10" }), output: "found" },
    { kind: "tool", turn_id: "t-main", step_id: "s-5", name: "Bash", status: "running", started_at: activeCmdStartedAt, input: JSON.stringify({ command: "collie reply --re t102 --topic \"Release Check\"" }) },
  ];

  H.T.drawThread(msgsRunning, th, "empty", { noBirthPace: true });

  const capRun = th.querySelector('.tl-capsule[data-capsule="t-main"]');
  assert.ok(capRun && capRun.classList.contains("is-live"), "active turn renders live capsule");
  const shimRun = capRun.querySelector(".shimmer-phrase");
  const sumRun = capRun.querySelector(".tl-cap-summary");
  const capDurRun = capRun.querySelector(".tl-cap-dur");
  const stepDurRun = capRun.querySelector('.tl-step.is-running .tl-dur');

  assert.equal(shimRun.textContent, "运行", "running command uses liveRun verb");
  assert.ok(sumRun.classList.contains("is-live-target"), "running command renders live target class");
  assert.ok(sumRun.textContent.includes("collie reply --re t102"), "running command shows active command target");
  assert.equal(capDurRun.dataset.startedAt, String(activeCmdStartedAt), "capsule timer binds to the running step startedAt rather than earliest step");
  assert.equal(capDurRun.textContent, "0.3s", "capsule timer displays 0.3s matching the running step, not 2m 24s");
  assert.equal(stepDurRun.textContent, "0.3s", "expanded running step timer matches capsule timer");
  assert.equal(th._hasRunningStep, true, "_hasRunningStep is true while command is running");
  assert.equal(th._hasTimedLiveDur, true, "_hasTimedLiveDur is true while command is running");
  assert.ok(th._tlTicker > 0 && H.intervals.has(th._tlTicker), "100ms ticker interval is active");

  // Advance 400ms -> both capsule timer and step timer tick to 0.7s.
  H.advanceMs(400);
  H.tickInterval(th._tlTicker);
  assert.equal(capDurRun.textContent, "0.7s", "capsule timer ticks while step runs");
  assert.equal(stepDurRun.textContent, "0.7s", "step timer ticks in lockstep");

  // (b) Command finishes (0.1s), agent remains working (inter-step thinking / wrap-up before next flush).
  // Reset clock to exact 500_000 so userStartedAt elapsed is 163_000ms = 2m 43s.
  H.advanceMs(-400);
  const msgsInterStep = [
    ...msgsRunning.slice(0, -1),
    { kind: "tool", turn_id: "t-main", step_id: "s-5", name: "Bash", status: "done", started_at: activeCmdStartedAt, duration_ms: 130, input: JSON.stringify({ command: "collie reply --re t102 --topic \"Release Check\"" }), output: "replied" },
  ];

  H.T.drawThread(msgsInterStep, th, "empty", { noBirthPace: true });

  const capThink = th.querySelector('.tl-capsule[data-capsule="t-main"]');
  assert.equal(capThink, capRun, "capsule patched in place without remounting");
  assert.ok(capThink.classList.contains("is-live"), "capsule stays live while agent is still working");
  const shimThink = capThink.querySelector(".shimmer-phrase");
  const sumThink = capThink.querySelector(".tl-cap-summary");
  const capDurThink = capThink.querySelector(".tl-cap-dur");

  assert.equal(shimThink.textContent, "正在思考", "inter-step active capsule switches headline to 正在思考");
  assert.equal(sumThink.classList.contains("is-live-target"), false, "inter-step summary drops is-live-target class");
  assert.equal(sumThink.textContent, "· 读 2 文件、运行 2 命令", "inter-step summary shows semantic counts instead of completed command");
  assert.ok(!sumThink.textContent.includes("collie reply"), "must not display completed command in active headline");
  assert.equal(capDurThink.dataset.startedAt, String(userStartedAt), "inter-step capsule timer binds to turn.user.msg.started_at");
  assert.equal(capDurThink.textContent, "2m 43s", "inter-step capsule timer aligns with whole-turn elapsed time (2m 43s)");
  assert.equal(th._hasRunningStep, false, "_hasRunningStep clears when all known steps are done");
  assert.equal(th._hasTimedLiveDur, true, "_hasTimedLiveDur stays true for live capsule timer");
  const thinkTickerId = th._tlTicker;
  assert.ok(thinkTickerId > 0 && H.intervals.has(thinkTickerId), "100ms ticker stays alive during inter-step thinking");

  // Identical poll hits dataSigAll short-circuit and MUST keep ticker alive!
  H.T.drawThread(msgsInterStep, th, "empty", { noBirthPace: true });
  assert.equal(th._hasTimedLiveDur, true, "short-circuit preserves _hasTimedLiveDur");
  assert.equal(th._tlTicker, thinkTickerId, "short-circuit preserves active 100ms ticker");

  // Advance 5s -> 100ms ticker updates .tl-cap-dur smoothly from 2m 43s to 2m 48s (never freezes at 2m 24s!).
  H.advanceMs(5_000);
  H.tickInterval(th._tlTicker);
  assert.equal(capDurThink.textContent, "2m 48s", "inter-step capsule timer keeps ticking without freezing");

  // (c) Verify English i18n rendering & fallback to turnStartedAt when user.started_at is absent.
  H.T.setLang("en");
  const msgsNoUserTs = [
    { kind: "user", turn_id: "t-main", text: "Check batched updates" },
    ...msgsInterStep.slice(1),
  ];
  H.T.drawThread(msgsNoUserTs, th, "empty", { noBirthPace: true });
  assert.equal(capThink.querySelector(".shimmer-phrase").textContent, "Thinking", "English i18n renders Thinking");
  assert.equal(capThink.querySelector(".tl-cap-summary").textContent, "· read 2 files, 2 cmds", "English i18n renders semantic counts");
  assert.equal(capThink.querySelector(".tl-cap-dur").dataset.startedAt, String(firstStepStartedAt), "falls back to earliest step turnStartedAt when user.started_at is missing");
  assert.ok(th._tlTicker > 0 && H.intervals.has(th._tlTicker), "ticker remains active on turnStartedAt fallback");

  // Switch back to zh and test waiting state -> ticker stops while quietly waiting on background task.
  H.T.setLang("zh");
  H.T.setState({
    agents: [{ pane_id: "router:0", name: "collie", kind: "claude", status: "waiting", is_agent: true, cwd: "/workspace/app" }],
  });
  H.T.setLastLive({ status: "waiting", tail: "" });
  H.T.drawThread(msgsInterStep, th, "empty", { noBirthPace: true });
  assert.equal(capThink.querySelector(".shimmer-phrase").textContent, "等待后台任务", "waiting state renders phaseWaiting");
  assert.equal(th._hasRunningStep, false);
  assert.equal(th._hasTimedLiveDur, false, "waiting state without running step clears _hasTimedLiveDur");
  assert.equal(th._tlTicker, 0, "100ms ticker stops during passive waiting state");

  // Resume working briefly, then complete turn -> ticker stops cleanly on done capsule.
  H.T.setState({
    agents: [{ pane_id: "router:0", name: "collie", kind: "claude", status: "working", is_agent: true, cwd: "/workspace/app" }],
  });
  H.T.setLastLive({ status: "working", tail: "Wrapping up..." });
  H.T.drawThread(msgsInterStep, th, "empty", { noBirthPace: true });
  const resumedTicker = th._tlTicker;
  assert.ok(resumedTicker > 0 && H.intervals.has(resumedTicker), "ticker resumes when working resumes");

  H.T.setState({
    agents: [{ pane_id: "router:0", name: "collie", kind: "claude", status: "idle", is_agent: true, cwd: "/workspace/app" }],
  });
  H.T.setLastLive({ status: "idle", tail: "" });
  const msgsDone = [
    ...msgsInterStep,
    { kind: "assistant", turn_id: "t-main", phase: "final", text: "All updates processed." },
  ];
  H.T.drawThread(msgsDone, th, "empty", { noBirthPace: true });
  assert.ok(capThink.classList.contains("is-done"), "completed turn marks capsule is-done");
  assert.equal(th._hasRunningStep, false);
  assert.equal(th._hasTimedLiveDur, false);
  assert.equal(th._tlTicker, 0, "ticker stops cleanly once turn is done");
  assert.equal(H.intervals.has(resumedTicker), false, "interval cleared on completion");
}

console.log("TIMELINE_CAPSULE_HEADLINE_AND_TIMER_OK");
`

	out, err := runNodeScript(t, ".", script, appJSPath)
	if err != nil {
		t.Fatalf("timeline capsule headline & timer test failed: %v\n%s", err, string(out))
	}
	t.Log(string(out))
}
