package collie

import (
	"path/filepath"
	"testing"
)

// TestDevicesComputersCardUIContracts locks in the refined Computers card layout
// on #/devices across web/ and docs/demo/:
//   - Title row carries only status dot (first-line aligned), machine name + muted
//     pencil, borderless soft-fill hub micro-badge, and right-aligned status/remove
//     (no offline timestamp or green "up to date" clutter in the title row).
//   - Version + interactive update-check status live inside the cohesive secondary
//     metadata row alongside ~ and platform (eliminating the orphaned ~ row), with
//     restrained neutral styling for "up to date" that never competes with the
//     online status dot.
//   - Installed engines render as atomic non-wrapping units so multi-word names
//     such as "Oh My Pi" never split mid-name on 390px screens.
//   - Container query adapts padding/gap cleanly on narrow containers.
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
      ".dev-agent-name {",
      ".dev-comp-meta {",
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
      'class="dev-comp-meta"',
    ]) {
      assert.equal(src.includes(token), true, label + " missing markup token: " + token);
    }
  }

  // ── B. Rendered DOM contract in real app.js (zh & en, online & offline) ──
  const storage = new Map();
  const els = new Map();
  function mkEl(tag, id) {
    const attrs = new Map();
    const classes = new Set();
    let _innerHTML = "";
    let _textContent = "";
    let _hidden = false;
    const el = {
      tagName: String(tag || "DIV").toUpperCase(),
      id: id || "",
      title: "",
      dataset: {},
      style: {},
      clientHeight: 600,
      scrollHeight: 600,
      scrollTop: 0,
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
      addEventListener() {}, removeEventListener() {}, append() {}, remove() {}, after() {}, click() {}, focus() {}, blur() {},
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

  const nowIso = new Date().toISOString();
  const payload = {
    hub: { name: "devbox", alias: "devbox", home: "/home/u", herdr: true, version: "v0.4.3", agents: ["claude", "codex", "omp"] },
    devices: [
      { id: "m1", kind: "machine", name: "mac", alias: "", os: "darwin/arm64", online: false, home: "/Users/u", version: "v0.4.3", agents: ["claude"], last_seen: nowIso },
      { id: "m2", kind: "machine", name: "linux-box", alias: "", os: "linux/amd64", online: true, home: "/home/u", version: "v0.4.3", agents: ["codex"], last_seen: nowIso },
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
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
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
  const instrumented = appSrc.replace(marker, "  globalThis.__test = { setView: (v) => { view = v; }, loadDevices };\n})();");
  vm.runInNewContext(instrumented, ctx, { filename: "web/app.js" });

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

  // 3) Engines wrap as atomic non-splitting spans (including "Oh My Pi").
  assert.equal(cardHtml.includes('<span class="dev-agent-name">Oh My Pi</span>'), true, "Multi-word engine name rendered as atomic span");

  // 4) Hub metadata row holds ~ and interactive version/status button together.
  const hubMetaMatch = cardHtml.match(/<div class="dev-comp-meta">([\s\S]*?)<\/div>/);
  assert.equal(Boolean(hubMetaMatch), true, "Hub renders cohesive dev-comp-meta row");
  assert.equal(hubMetaMatch[1].includes('>~</span>'), true, "Hub metadata includes ~");
  assert.equal(hubMetaMatch[1].includes("data-ver-recheck"), true, "Hub metadata includes clickable version/status button");

  // 5) Offline remote machine places 离线 + 移除 cleanly in right slot, and ~ / darwin/arm64 / v0.4.3 / 上次 ... in metadata row.
  assert.equal(cardHtml.includes('<li class="dev-comp is-offline">'), true, "Offline machine carries is-offline class");
  assert.equal(cardHtml.includes('<span class="dev-comp-state is-offline">离线</span><span class="dev-comp-sep" aria-hidden="true"></span><button type="button" class="dev-comp-remove" data-del-dev="m1" data-name="mac" aria-label="移除 mac">移除</button>'), true, "Offline machine places 离线 + hairline + restrained 移除 on right");
  assert.equal(cardHtml.includes("离线 · 上次"), false, "Offline title row must not cram 离线 · 上次 inline");
  assert.equal(cardHtml.includes('>darwin/arm64</span>'), true, "Remote metadata includes platform");
  assert.equal(cardHtml.includes('<span class="dev-meta-time">上次 '), true, "Offline metadata includes last-seen time");

  // 6) Online remote machine shows 在线 + 移除 on right and keeps agents row.
  assert.equal(cardHtml.includes('<span class="dev-comp-state is-online">在线</span><span class="dev-comp-sep" aria-hidden="true"></span><button type="button" class="dev-comp-remove" data-del-dev="m2" data-name="linux-box" aria-label="移除 linux-box">移除</button>'), true, "Online remote machine places 在线 + restrained 移除 on right");

  console.log("ALL_DEVICES_CARD_UI_CONTRACTS_OK");
})().catch((err) => { console.error(err); process.exit(1); });
`
	out, err := runNodeTest(t, filepath.Join("..", ".."), script)
	if err != nil {
		t.Fatalf("devices computers card UI contract test failed: %v\n%s", err, string(out))
	}
	t.Log(string(out))
}
