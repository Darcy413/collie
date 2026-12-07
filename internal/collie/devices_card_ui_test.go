package collie

import (
	"path/filepath"
	"testing"
)

// TestDevicesComputersCardUIContracts locks in the tight Computers card layout
// on #/devices across web/ and docs/demo/:
//   - Title row carries only status dot (first-line aligned), machine name + muted
//     pencil, borderless soft-fill hub micro-badge, and right-aligned status/remove
//     (no offline timestamp or green "up to date" clutter in the title row).
//   - Installed engines render as a compact single row with CSS ::after separators
//     (eliminating dangling trailing ·), width-aware +N overflow folding with
//     in-place expand/collapse, and clean single-line display on wide desktop.
//   - Empty or default home directories (~, ~/, /home/<u>, /Users/<u>) are omitted
//     from the secondary metadata row so rows read cleanly (e.g. dev-xxx · 已是最新),
//     while non-default paths still render in monospace.
//   - Version + interactive update-check status stay calm neutral monochrome.
func TestDevicesComputersCardUIContracts(t *testing.T) {
	t.Parallel()
	requireNode(t)
	script := `
(async () => {
  const fs = require("fs");
  const vm = require("vm");
  const assert = require("assert");

  const appSrc = require("./scripts/web-bundle.cjs").readWebAppJS();
  const cssSrc = require("./scripts/web-bundle.cjs").readWebAppCSS();
  const demoAppSrc = fs.readFileSync("docs/demo/app.js", "utf8");
  const demoCssSrc = fs.readFileSync("docs/demo/app.css", "utf8");
  const i18nSrc = fs.readFileSync("web/i18n.js", "utf8");
  const demoI18nSrc = fs.readFileSync("docs/demo/i18n.js", "utf8");

  assert.equal(i18nSrc, demoI18nSrc, "docs/demo/i18n.js must stay byte-identical to web/i18n.js");

  // ── A. CSS & JS structural tokens across web/ and docs/demo/ ─────────────
  for (const [label, css] of [["web/app.css", cssSrc], ["docs/demo/app.css", demoCssSrc]]) {
    for (const token of [
      ".dev-computers-card {",
      "container: dev-computers / inline-size;",
      ".dev-comp {",
      ".dev-comp-indicator {",
      ".dev-comp-head {",
      ".dev-hub-badge {",
      "border: 0;",
      ".dev-comp-right {",
      ".dev-comp-remove {",
      ".dev-comp-agents {",
      "flex-wrap: nowrap;",
      ".dev-comp-agents.is-expanded {",
      ".dev-agent-unit::after {",
      ".dev-agent-unit.is-folded-last::after {",
      ".dev-agent-unit.is-line-end::after {",
      ".dev-agent-name {",
      ".dev-agents-more {",
      ".dev-agents-more.is-collapse {",
      ".dev-comp-meta {",
      ".dev-meta-unit.is-line-end > .dev-meta-sep {",
      "@container dev-computers (inline-size < 420px) {",
    ]) {
      assert.equal(css.includes(token), true, label + " missing CSS token: " + token);
    }
    // Latest status must stay neutral monochrome (no green var(--ok) clash with online dot).
    const latestIdx = css.indexOf(".ver-recheck.is-latest .ver-state {");
    assert.equal(latestIdx >= 0, true, label + " missing .ver-recheck.is-latest .ver-state rule");
    const latestBlk = css.slice(latestIdx, css.indexOf("}", latestIdx) + 1);
    assert.equal(latestBlk.includes("--ok"), false, label + " .ver-recheck.is-latest .ver-state must not use green --ok");
  }

  for (const [label, src] of [["web/app.js", appSrc], ["docs/demo/app.js", demoAppSrc]]) {
    for (const token of [
      'class="card dev-computers-card"',
      'class="rows dev-comp-list" role="list"',
      'class="dev-hub-badge">hub</span>',
      'class="dev-comp-remove"',
      'class="dev-comp-agents"',
      'class="dev-agents-more"',
      'class="dev-comp-meta"',
      "function devHomeDisplay(home)",
      "function layoutDevAgentsRow(row)",
      "function toggleDevAgents(btn)",
      "data-dev-agents-toggle",
    ]) {
      assert.equal(src.includes(token), true, label + " missing markup/logic token: " + token);
    }
  }

  // ── B. Rendered DOM contract in real app.js (zh & en, online/offline, dirs) ──
  const storage = new Map();
  const els = new Map();
  function mkEl(tag, id) {
    const attrs = new Map();
    const classes = new Set();
    const listeners = new Map();
    let _innerHTML = "";
    let _textContent = "";
    let _hidden = false;
    const el = {
      tagName: String(tag || "DIV").toUpperCase(),
      id: id || "",
      title: "",
      dataset: {},
      style: {},
      clientWidth: 0,
      clientHeight: 600,
      scrollHeight: 600,
      scrollTop: 0,
      offsetTop: 0,
      disabled: false,
      get hidden() { return _hidden; },
      set hidden(v) { _hidden = Boolean(v); },
      get className() { return [...classes].join(" "); },
      set className(v) {
        classes.clear();
        for (const c of String(v || "").split(/\s+/).filter(Boolean)) classes.add(c);
      },
      classList: {
        add: (...cs) => cs.forEach((c) => classes.add(c)),
        remove: (...cs) => cs.forEach((c) => classes.delete(c)),
        toggle: (c, f) => { if (f === undefined) { if (classes.has(c)) classes.delete(c); else classes.add(c); } else if (f) classes.add(c); else classes.delete(c); },
        contains: (c) => classes.has(c),
      },
      get textContent() { return _textContent; },
      set textContent(v) { _textContent = String(v ?? ""); },
      get innerHTML() { return _innerHTML; },
      set innerHTML(v) { _innerHTML = String(v ?? ""); },
      setAttribute(k, v) { attrs.set(k, String(v)); },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      removeAttribute(k) { attrs.delete(k); },
      hasAttribute(k) { return attrs.has(k); },
      addEventListener(type, fn) {
        if (!listeners.has(type)) listeners.set(type, []);
        listeners.get(type).push(fn);
      },
      removeEventListener() {},
      dispatch(type, ev) {
        for (const fn of listeners.get(type) || []) fn(ev);
      },
      append() {}, remove() {}, after() {}, click() {}, focus() {}, blur() {},
      contains() { return false; },
      closest() { return null; },
      getBoundingClientRect() { return { top: 0, bottom: 40, left: 0, right: 300, width: 300, height: 40 }; },
      querySelector(sel) {
        if (!el._qs) el._qs = {};
        if (!el._qs[sel]) el._qs[sel] = mkEl("div", "");
        return el._qs[sel];
      },
      querySelectorAll() { return []; },
    };
    Object.defineProperty(el, "parentNode", { value: null, enumerable: false, configurable: true, writable: true });
    Object.defineProperty(el, "parentElement", { value: null, enumerable: false, configurable: true, writable: true });
    Object.defineProperty(el, Symbol.for("nodejs.util.inspect.custom"), { value: () => "<DomNode " + el.tagName + ">", enumerable: false, configurable: true });
    return el;
  }
  const getEl = (sel) => {
    const k = String(sel).replace(/^#/, "");
    if (!els.has(k)) {
      const e = mkEl(k === "update-all-btn" ? "button" : "div", k);
      if (k === "login" || k === "update-all-btn") e.hidden = true;
      els.set(k, e);
    }
    return els.get(k);
  };

  const i18nWin = {
    navigator: { language: "zh-CN", languages: ["zh-CN"] },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    document: { documentElement: { lang: "zh-CN", dataset: {}, setAttribute() {}, getAttribute() { return null; } }, title: "Collie", querySelectorAll: () => [], querySelector: () => null, getElementById: () => null },
    addEventListener() {}, dispatchEvent() {},
    console, Math, Date, JSON, Set, Map, RegExp, Object, Array, String, Number, Boolean, Error,
    Intl: { DateTimeFormat: function () { return { resolvedOptions: () => ({ locale: "zh-CN" }) }; } },
  };
  i18nWin.window = i18nWin; i18nWin.globalThis = i18nWin;
  vm.runInNewContext(i18nSrc, i18nWin, { filename: "web/i18n.js" });

  // Verify bilingual i18n keys exist for engine +N / collapse controls.
  for (const k of [
    "dev.agentsMoreAria",
    "dev.agentsMoreTip",
    "dev.agentsCollapse",
    "dev.agentsCollapseAria",
    "dev.agentsListSep",
  ]) {
    assert.equal(Object.prototype.hasOwnProperty.call(i18nWin.CollieI18n.D.zh, k), true, "missing zh i18n key: " + k);
    assert.equal(Object.prototype.hasOwnProperty.call(i18nWin.CollieI18n.D.en, k), true, "missing en i18n key: " + k);
  }

  const nowIso = new Date().toISOString();
  const payload = {
    hub: { name: "devbox", alias: "devbox", home: "/home/u", herdr: true, version: "v0.4.3", agents: ["claude", "codex", "agy", "doubao", "pi", "omp"] },
    devices: [
      { id: "m1", kind: "machine", name: "mac", alias: "", os: "darwin/arm64", online: false, home: "/Users/u", version: "v0.4.3", agents: ["claude"], last_seen: nowIso },
      { id: "m2", kind: "machine", name: "linux-box", alias: "", os: "linux/amd64", online: true, home: "/home/u/work/collie", version: "v0.4.3", agents: ["codex"], last_seen: nowIso },
      { id: "m3", kind: "machine", name: "srv-node", alias: "", os: "linux/amd64", online: true, home: "/opt/collie/", version: "v0.4.3", agents: ["claude", "codex"], last_seen: nowIso },
      { id: "m4", kind: "machine", name: "empty-home", alias: "", os: "linux/amd64", online: true, home: "", version: "v0.4.3", agents: ["codex"], last_seen: nowIso },
    ],
    addresses: ["http://127.0.0.1:7788"],
    latest: "v0.4.3",
  };

  const doc = {
    documentElement: mkEl("html", ""), body: mkEl("body", ""), title: "Collie", visibilityState: "visible", hidden: false,
    hasFocus: () => true, activeElement: null,
    getElementById: (id) => getEl(id),
    querySelector: (s) => (s === "dialog[open]" ? null : getEl(s)),
    querySelectorAll: () => [],
    createElement: (tag) => mkEl(tag, ""),
    addEventListener() {}, removeEventListener() {},
  };
  doc.documentElement.lang = "zh-CN";
  doc.documentElement.style.setProperty = () => {};

  const ctx = {
    console, Math, Date, JSON, Set, Map, RegExp, Object, Array, String, Number, Boolean, Error, Promise, Proxy,
    URL, URLSearchParams, encodeURIComponent, decodeURIComponent, queueMicrotask,
    setTimeout: () => 1, clearTimeout() {}, setInterval: () => 1, clearInterval() {},
    requestAnimationFrame: (fn) => { fn(Date.now()); return 1; }, cancelAnimationFrame() {},
    performance: { now: () => Date.now() },
    navigator: { platform: "Linux", language: "zh-CN", languages: ["zh-CN"], clipboard: { writeText: async () => {} } },
    isSecureContext: false, innerWidth: 390, innerHeight: 844,
    visualViewport: { height: 844, offsetTop: 0, addEventListener() {} },
    CSS: { escape: (s) => String(s), supports: () => true },
    HTMLDialogElement: { prototype: {} },
    Blob, Uint8Array, TextEncoder, atob, AbortController,
    crypto: { randomUUID: () => "card-ui-uuid" },
    Event: class Event { constructor(t) { this.type = t; } },
    CustomEvent: class CustomEvent { constructor(t, d) { this.type = t; this.detail = d && d.detail; } },
    location: { origin: "http://127.0.0.1:7788", host: "127.0.0.1:7788", href: "http://127.0.0.1:7788/#/devices", search: "", protocol: "http:", hash: "#/devices", pathname: "/", reload() {} },
    history: { state: null, replaceState() {}, pushState() {}, back() {} },
    document: doc,
    CollieI18n: i18nWin.CollieI18n,
    ResizeObserver: class { observe() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} disconnect() {} },
    EventSource: class { addEventListener() {} close() {} },
    Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    getComputedStyle: () => ({ getPropertyValue: () => "", columnGap: "5px" }),
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    fetch: async (url) => {
      const u = String(url);
      let body = {};
      if (u.startsWith("/api/devices")) body = payload;
      else if (u.startsWith("/api/version")) body = { version: "v0.4.3", latest: "v0.4.3", outdated: null, machines: [], check_status: "ok" };
      else if (u.startsWith("/api/pair/new")) body = { code: "PAIR0001", expires: new Date(Date.now() + 600000).toISOString(), kind: "browser" };
      else if (u.startsWith("/api/pair/status")) body = { code: "PAIR0001", kind: "browser", state: "active", expires: new Date(Date.now() + 600000).toISOString() };
      return { ok: true, status: 200, headers: { get: () => null }, text: async () => JSON.stringify(body), json: async () => body };
    },
  };
  ctx.window = ctx; ctx.globalThis = ctx;

  const marker = "  boot();\n})();";
  const instrumented = appSrc.replace(
    marker,
    "  globalThis.__test = { setView: (v) => { view = v; }, loadDevices, devHomeDisplay, layoutDevAgentsRow, layoutDevMetaRow, toggleDevAgents, devAgentsExpanded };\n})();"
  );
  vm.runInNewContext(instrumented, ctx, { filename: "web/app.js" });

  // ── C. devHomeDisplay unit checks (default ~ / empty hidden, non-default kept) ──
  const { devHomeDisplay, layoutDevAgentsRow, layoutDevMetaRow, toggleDevAgents } = ctx.__test;
  assert.equal(devHomeDisplay(""), "", "empty home hidden");
  assert.equal(devHomeDisplay("   "), "", "whitespace home hidden");
  assert.equal(devHomeDisplay("~"), "", "literal ~ hidden");
  assert.equal(devHomeDisplay("~/"), "", "trailing-slash ~/ hidden");
  assert.equal(devHomeDisplay("/home/alice"), "", "/home/<user> resolves to ~ and is hidden");
  assert.equal(devHomeDisplay("/home/alice/"), "", "/home/<user>/ resolves to ~ and is hidden");
  assert.equal(devHomeDisplay("/Users/alice"), "", "/Users/<user> resolves to ~ and is hidden");
  assert.equal(devHomeDisplay("/Users/alice/"), "", "/Users/<user>/ resolves to ~ and is hidden");
  assert.equal(devHomeDisplay("/home/alice/work/app"), "~/work/app", "subpath under home shown as ~/...");
  assert.equal(devHomeDisplay("/opt/collie/"), "/opt/collie", "non-home path shown without trailing slash");
  assert.equal(devHomeDisplay("/"), "/", "root path / preserved");

  ctx.__test.setView("devices");
  await ctx.__test.loadDevices();

  const html = getEl("#devices-body").innerHTML;
  const compStart = html.indexOf('<div class="card dev-computers-card">');
  const compEnd = html.indexOf("</ul></div>", compStart);
  assert.equal(compStart >= 0 && compEnd > compStart, true, "Computers card wrapper must render");
  const cardHtml = html.slice(compStart, compEnd + 11);

  // 1) No orphaned .text.mono ~ line inside Computers card.
  assert.equal(cardHtml.includes('class="text mono"'), false, "Computers card must not render orphaned .text.mono ~ row");

  // 2) Hub title row contains name + borderless hub badge + right-side Online, and NOT version/status.
  const hubHeadMatch = cardHtml.match(/<div class="dev-comp-head">([\s\S]*?)<\/div>\s*<div class="dev-comp-agents"/);
  assert.equal(Boolean(hubHeadMatch), true, "Hub row renders dev-comp-head followed by dev-comp-agents");
  const hubHead = hubHeadMatch[1];
  assert.equal(hubHead.includes('class="dev-hub-badge">hub</span>'), true, "Hub title row includes borderless hub micro-badge");
  assert.equal(hubHead.includes("data-ver-recheck"), false, "Hub version/status must live in metadata row, not title row");
  assert.equal(hubHead.includes('class="dev-comp-state is-online">在线</span>'), true, "Hub title row right side shows 在线");

  // 3) Engines render as atomic spans with NO DOM dev-meta-sep inside dev-comp-agents,
  //    plus an inline +N toggle button when >1 engine exists.
  const hubAgentsMatch = cardHtml.match(/<div class="dev-comp-agents"[^>]*>([\s\S]*?)<\/div>/);
  assert.equal(Boolean(hubAgentsMatch), true, "Hub renders dev-comp-agents container");
  assert.equal(hubAgentsMatch[1].includes('<span class="dev-agent-name">Oh My Pi</span>'), true, "Multi-word engine name rendered as atomic span");
  assert.equal(hubAgentsMatch[1].includes("dev-meta-sep"), false, "Engines row must not inject DOM dev-meta-sep nodes (eliminates dangling ·)");
  assert.equal(hubAgentsMatch[1].includes('class="dev-agents-more" data-dev-agents-toggle="hub"'), true, "Multi-engine row includes hidden +N toggle button");

  // 4) Hub metadata row omits default ~ and keeps clickable version/status cleanly.
  const hubMetaMatch = cardHtml.match(/<div class="dev-comp-meta">([\s\S]*?)<\/div>/);
  assert.equal(Boolean(hubMetaMatch), true, "Hub renders cohesive dev-comp-meta row");
  assert.equal(hubMetaMatch[1].includes('>~</span>'), false, "Hub metadata must hide default ~ directory");
  assert.equal(hubMetaMatch[1].includes('class="dev-meta-code is-path"'), false, "Hub metadata with default home must not render path span");
  assert.equal(hubMetaMatch[1].includes("data-ver-recheck"), true, "Hub metadata includes clickable version/status button");

  // 5) Offline remote machine with /Users/u omits default ~ while keeping aligned 离线 + 移除 and darwin/arm64 / v0.4.3 / 上次 ...
  assert.equal(cardHtml.includes('<li class="dev-comp is-offline">'), true, "Offline machine carries is-offline class");
  assert.equal(cardHtml.includes('<span class="dev-comp-state is-offline">离线</span><span class="dev-comp-sep" aria-hidden="true"></span><button type="button" class="dev-comp-remove" data-del-dev="m1" data-name="mac" aria-label="移除 mac">移除</button>'), true, "Offline machine places 离线 + hairline + restrained 移除 on right");
  assert.equal(cardHtml.includes("离线 · 上次"), false, "Offline title row must not cram 离线 · 上次 inline");
  assert.equal(cardHtml.includes('>~</span>'), false, "Default ~ must not appear anywhere in Computers card metadata");
  assert.equal(cardHtml.includes('>darwin/arm64</span>'), true, "Remote metadata includes platform");
  assert.equal(cardHtml.includes('<span class="dev-meta-time">上次 '), true, "Offline metadata includes last-seen time");

  // 6) Non-default directories render cleanly in metadata row; empty home stays hidden.
  assert.equal(cardHtml.includes('<span class="dev-meta-code is-path">~/work/collie</span>'), true, "Non-default subpath under home renders in metadata");
  assert.equal(cardHtml.includes('<span class="dev-meta-code is-path">/opt/collie</span>'), true, "Non-default absolute path renders in metadata");
  const emptyRowStart = cardHtml.indexOf('data-del-dev="m4"');
  assert.equal(emptyRowStart >= 0, true, "Empty-home machine renders");
  const emptyRowEnd = cardHtml.indexOf("</li>", emptyRowStart);
  const emptyRowHtml = cardHtml.slice(emptyRowStart, emptyRowEnd);
  assert.equal(emptyRowHtml.includes('class="dev-meta-code is-path"'), false, "Empty home does not render path span");
  assert.equal(emptyRowHtml.includes('class="dev-agents-more"'), false, "Single-engine machine omits +N toggle button");

  // 7) Online remote machine shows 在线 + 移除 on right.
  assert.equal(cardHtml.includes('<span class="dev-comp-state is-online">在线</span><span class="dev-comp-sep" aria-hidden="true"></span><button type="button" class="dev-comp-remove" data-del-dev="m2" data-name="linux-box" aria-label="移除 linux-box">移除</button>'), true, "Online remote machine places 在线 + restrained 移除 on right");

  // ── D. Engine single-line / width-aware +N folding & expand/collapse ─────
  function makeAgentsRowFixture(key, specs, availWidth) {
    let curAvail = availWidth;
    const row = mkEl("div", "");
    row.className = "dev-comp-agents";
    row.dataset.devAgentsKey = key;

    const units = specs.map((sp, idx) => {
      const u = mkEl("span", "");
      u.className = "dev-agent-unit";
      const nameEl = mkEl("span", "");
      nameEl.className = "dev-agent-name";
      nameEl.textContent = sp.label;
      nameEl.getBoundingClientRect = () => ({ top: 0, left: 0, right: sp.nameW, bottom: 18, width: sp.nameW, height: 18 });
      u.textContent = sp.label;
      u.querySelector = (sel) => (sel === ".dev-agent-name" ? nameEl : null);
      u.getBoundingClientRect = () => {
        const expanded = row.classList.contains("is-expanded");
        const top = expanded && sp.wrappedTop != null ? sp.wrappedTop : 0;
        const hasSep = idx < specs.length - 1 && !u.classList.contains("is-folded-last");
        const w = sp.nameW + (hasSep ? 10 : 0);
        return { top, left: 0, right: w, bottom: top + 18, width: w, height: 18 };
      };
      u.parentNode = row;
      return u;
    });

    const btn = mkEl("button", "");
    btn.className = "dev-agents-more";
    btn.dataset.devAgentsToggle = key;
    btn.hidden = true;
    btn.getBoundingClientRect = () => ({ top: 0, left: 0, right: 26, bottom: 18, width: 26, height: 18 });
    btn.closest = (sel) => (sel === ".dev-comp-agents" ? row : (sel === "button" ? btn : null));
    btn.parentNode = row;

    Object.defineProperty(row, "clientWidth", {
      get: () => curAvail,
      set: (v) => { curAvail = v; },
      configurable: true,
    });
    row.getBoundingClientRect = () => ({ top: 0, left: 0, right: curAvail, bottom: 18, width: curAvail, height: 18 });
    row.querySelectorAll = (sel) => (sel === ".dev-agent-unit" ? units : []);
    row.querySelector = (sel) => (sel === ".dev-agents-more" ? btn : null);

    return { row, units, btn, setAvail: (w) => { curAvail = w; } };
  }

  const sixEngines = [
    { label: "Claude Code", nameW: 68, wrappedTop: 0 },
    { label: "Codex", nameW: 36, wrappedTop: 0 },
    { label: "Antigravity", nameW: 62, wrappedTop: 0 },
    { label: "Doubao", nameW: 44, wrappedTop: 20 },
    { label: "Pi", nameW: 14, wrappedTop: 20 },
    { label: "Oh My Pi", nameW: 54, wrappedTop: 20 },
  ];

  // D1. Wide desktop (avail=560): all 6 engines fit on one single line, +N hidden.
  const fx = makeAgentsRowFixture("hub", sixEngines, 560);
  layoutDevAgentsRow(fx.row);
  assert.equal(fx.units.every((u) => u.hidden === false), true, "Wide desktop keeps all 6 engines visible");
  assert.equal(fx.btn.hidden, true, "Wide desktop hides +N toggle");
  assert.equal(fx.row.classList.contains("is-expanded"), false, "Wide desktop stays single-line");
  assert.equal(fx.units.some((u) => u.classList.contains("is-folded-last") || u.classList.contains("is-line-end")), false, "Wide desktop needs no fold or line-end markers");

  // D2. Narrow mobile (avail=260): fits 3 engines (78+46+62+15+26=227 <= 260; 4th would be 286 > 260) + "+3".
  fx.setAvail(260);
  layoutDevAgentsRow(fx.row);
  assert.equal(fx.units[0].hidden, false, "Engine 0 visible on 260px");
  assert.equal(fx.units[1].hidden, false, "Engine 1 visible on 260px");
  assert.equal(fx.units[2].hidden, false, "Engine 2 visible on 260px");
  assert.equal(fx.units[3].hidden, true, "Engine 3 folded on 260px");
  assert.equal(fx.units[4].hidden, true, "Engine 4 folded on 260px");
  assert.equal(fx.units[5].hidden, true, "Engine 5 folded on 260px");
  assert.equal(fx.units[2].classList.contains("is-folded-last"), true, "Last visible folded item suppresses trailing ·");
  assert.equal(fx.units[0].classList.contains("is-folded-last"), false, "Earlier visible items keep · separator");
  assert.equal(fx.units[1].classList.contains("is-folded-last"), false, "Earlier visible items keep · separator");
  assert.equal(fx.btn.hidden, false, "Narrow mobile shows +N toggle");
  assert.equal(fx.btn.textContent, "+3", "Toggle label shows exact remaining count +3");
  assert.equal(fx.btn.getAttribute("aria-expanded"), "false", "Collapsed toggle sets aria-expanded=false");
  assert.equal(fx.btn.getAttribute("aria-label"), "展开其余 3 个引擎", "Collapsed toggle sets accessible zh label");
  assert.equal(fx.btn.title.includes("Doubao") && fx.btn.title.includes("Oh My Pi"), true, "Collapsed toggle title lists hidden engines");

  // D3. Click +3 via delegated #devices-body click handler: expands in-place, hides wrapped line-1 trailing ·.
  getEl("#devices-body").dispatch("click", { target: fx.btn });
  assert.equal(fx.row.classList.contains("is-expanded"), true, "Clicking +3 expands row in-place");
  assert.equal(fx.units.every((u) => u.hidden === false), true, "Expanded row reveals all 6 engines");
  assert.equal(fx.units[2].classList.contains("is-folded-last"), false, "Expanded row clears is-folded-last");
  assert.equal(fx.units[2].classList.contains("is-line-end"), true, "Expanded row hides dangling · at end of line 1");
  assert.equal(fx.units[0].classList.contains("is-line-end"), false, "Mid-line engine keeps ·");
  assert.equal(fx.units[3].classList.contains("is-line-end"), false, "Line 2 engines keep ·");
  assert.equal(fx.btn.hidden, false, "Expanded row keeps collapse control visible");
  assert.equal(fx.btn.classList.contains("is-collapse"), true, "Expanded control carries is-collapse modifier");
  assert.equal(fx.btn.textContent, "收起", "Expanded control shows 收起");
  assert.equal(fx.btn.getAttribute("aria-expanded"), "true", "Expanded control sets aria-expanded=true");

  // D4. Click 收起 again: collapses cleanly back to single line +3.
  getEl("#devices-body").dispatch("click", { target: fx.btn });
  assert.equal(fx.row.classList.contains("is-expanded"), false, "Clicking 收起 collapses back to single line");
  assert.equal(fx.units[2].hidden, false, "Collapsed back keeps first 3 visible");
  assert.equal(fx.units[3].hidden, true, "Collapsed back hides remaining 3");
  assert.equal(fx.units[2].classList.contains("is-folded-last"), true, "Collapsed back restores is-folded-last");
  assert.equal(fx.units[2].classList.contains("is-line-end"), false, "Collapsed back clears is-line-end");
  assert.equal(fx.btn.textContent, "+3", "Collapsed back restores +3 text");
  assert.equal(fx.btn.getAttribute("aria-expanded"), "false", "Collapsed back restores aria-expanded=false");

  // D5. Widening to desktop while expanded resets to full clean single line without toggle.
  toggleDevAgents(fx.btn);
  assert.equal(fx.row.classList.contains("is-expanded"), true, "Re-expanded before resize");
  fx.setAvail(560);
  layoutDevAgentsRow(fx.row);
  assert.equal(fx.row.classList.contains("is-expanded"), false, "Widening clears expanded state when full list fits");
  assert.equal(fx.btn.hidden, true, "Widening hides toggle when full list fits");
  assert.equal(fx.units.every((u) => u.hidden === false), true, "Widening keeps all engines visible");

  // D6. Ultra-narrow viewport (avail=80): clamps first engine safely alongside +5.
  fx.setAvail(80);
  layoutDevAgentsRow(fx.row);
  assert.equal(fx.units[0].hidden, false, "Ultra-narrow still keeps first engine");
  assert.equal(fx.units[0].classList.contains("is-clamped"), true, "Ultra-narrow clamps first engine to prevent overflow");
  assert.equal(fx.units[1].hidden, true, "Ultra-narrow folds remaining 5 engines");
  assert.equal(fx.btn.textContent, "+5", "Ultra-narrow shows +5");

  // D7. Wrapped metadata row suppresses dangling separator at line wrap.
  const metaRow = mkEl("div", "");
  const m0 = mkEl("span", ""); m0.getBoundingClientRect = () => ({ top: 0, width: 140, height: 18, left: 0, right: 140, bottom: 18 });
  const m1 = mkEl("span", ""); m1.getBoundingClientRect = () => ({ top: 0, width: 80, height: 18, left: 145, right: 225, bottom: 18 });
  const m2 = mkEl("span", ""); m2.getBoundingClientRect = () => ({ top: 20, width: 90, height: 18, left: 0, right: 90, bottom: 38 });
  metaRow.querySelectorAll = (sel) => (sel === ".dev-meta-unit" ? [m0, m1, m2] : []);
  layoutDevMetaRow(metaRow);
  assert.equal(m0.classList.contains("is-line-end"), false, "Meta item 0 stays mid-line");
  assert.equal(m1.classList.contains("is-line-end"), true, "Meta item 1 suppresses trailing · at wrap");
  assert.equal(m2.classList.contains("is-line-end"), false, "Final meta item has no trailing ·");

  console.log("ALL_DEVICES_CARD_UI_CONTRACTS_OK");
})().catch((err) => { console.error(err); process.exit(1); });
`
	out, err := runNodeTest(t, filepath.Join("..", ".."), script)
	if err != nil {
		t.Fatalf("devices computers card UI contract test failed: %v\n%s", err, string(out))
	}
	t.Log(string(out))
}
