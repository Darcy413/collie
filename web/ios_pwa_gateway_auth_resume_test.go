package web

import (
	"os"
	"path/filepath"
	"testing"
)

// TestIOSPWAGatewayAuthResume verifies the two-part gateway-auth resilience fix:
//  1. Headerless gateway 401 (e.g. {"error":"auth_required"}), 3xx/opaqueredirect,
//     200 non-JSON HTML, and headerless 403 auth_required/login_required/unauthenticated
//     are normalized into localized gatewayAuth errors with a deduplicated
//     key:"gateway-auth" toast + manual "立即刷新"/"Reload now" action, without
//     clearing authBackup or kicking the user to #login.
//  2. Genuine Collie 401 (X-Collie-Auth: required|revoked) keeps its exact
//     restore/revocation behavior unchanged.
//  3. An already-synced foreground session hitting gateway 401 on resume
//     (silentRevalidateOnResume or EventSource onerror /api/session probe) flushes
//     the main composer draft and snapshot cache before firing a single top-level
//     location.reload(), enforces a 60s sessionStorage cooldown against reload loops,
//     and clears the cooldown on /api/session 200 or live snapshot receipt.
//  4. Cold-start / unsynced sessions (liveSuperSynced === false) never auto-reload
//     and keep showing #boot-offline on gateway/network outage.
func TestIOSPWAGatewayAuthResume(t *testing.T) {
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
const cacheSrc = fs.readFileSync(path.join(process.cwd(), "cache.js"), "utf8");
const demoAppSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.js"), "utf8");
const demoThreadSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app-thread.js"), "utf8");
const demoI18nSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "i18n.js"), "utf8");

assert.ok(demoAppSrc.includes("isGatewayAuthChallenge"), "docs/demo/app.js synced with gateway auth classifier");
assert.ok(demoAppSrc.includes("tryAutoReloadOnGatewayAuth"), "docs/demo/app.js synced with auto-reload self-heal");
assert.ok(demoThreadSrc.includes("err?.toastOpts"), "docs/demo/app-thread.js synced with toastOpts passthrough");
assert.equal(demoI18nSrc, i18nSrc, "docs/demo/i18n.js synced with web/i18n.js");

function mkJSON(status, body, extraHeaders = {}) {
  const hdrs = new Map([["content-type", "application/json"]]);
  for (const [k, v] of Object.entries(extraHeaders)) hdrs.set(k.toLowerCase(), v);
  return {
    ok: status >= 200 && status < 300,
    status,
    statusText: status === 200 ? "OK" : status === 401 ? "Unauthorized" : status === 403 ? "Forbidden" : "ERR",
    headers: { get: (k) => (hdrs.has(String(k).toLowerCase()) ? hdrs.get(String(k).toLowerCase()) : null) },
    text: async () => JSON.stringify(body),
    json: async () => body,
    clone() { return mkJSON(status, body, extraHeaders); },
  };
}

function mkHTML(status, html = "<html><body>Gateway Sign In</body></html>", extraHeaders = {}) {
  const hdrs = new Map([["content-type", "text/html; charset=utf-8"]]);
  for (const [k, v] of Object.entries(extraHeaders)) hdrs.set(k.toLowerCase(), v);
  return {
    ok: status >= 200 && status < 300,
    status,
    statusText: status === 200 ? "OK" : status === 302 ? "Found" : "ERR",
    headers: { get: (k) => (hdrs.has(String(k).toLowerCase()) ? hdrs.get(String(k).toLowerCase()) : null) },
    text: async () => html,
    json: async () => { throw new SyntaxError("Unexpected token <"); },
    clone() { return mkHTML(status, html, extraHeaders); },
  };
}

function mkRedirect(status = 302, type = "basic") {
  return {
    ok: false,
    type,
    status,
    statusText: status === 302 ? "Found" : "",
    headers: { get: () => null },
    text: async () => "",
    json: async () => { throw new SyntaxError("empty"); },
    clone() { return mkRedirect(status, type); },
  };
}

function createHarness(opts = {}) {
  const origin = opts.origin || "https://hub.example.com";
  const hostname = opts.hostname || "hub.example.com";
  const lang = opts.lang || "zh-CN";
  const storage = new Map();
  const sessStorage = new Map();
  const elements = new Map();
  const docListeners = new Map();
  const winListeners = new Map();
  const timers = new Map();
  const events = [];
  const reloadCalls = [];
  const esInstances = [];
  let timerSeq = 1;
  let nowMs = 1796100000000;
  let docHidden = !!opts.hidden;
  let navOnLine = opts.onLine !== false;
  let fetchHandler = async () => mkJSON(200, { ok: true });

  function makeEl(id, tag = "DIV") {
    const attrs = new Map();
    const listeners = new Map();
    const classes = new Set();
    const el = {
      id,
      tagName: tag,
      hidden: id === "#login" || id === "#app" || id === "#login-tip",
      value: "",
      textContent: "",
      innerHTML: "",
      disabled: false,
      checked: false,
      open: false,
      className: "",
      title: "",
      type: "",
      scrollTop: 0,
      scrollHeight: 400,
      clientHeight: 400,
      offsetParent: {},
      isConnected: true,
      parentNode: null,
      parentElement: null,
      dataset: {},
      style: { setProperty() {}, removeProperty() {}, getPropertyValue: () => "" },
      classList: {
        add: (...cs) => cs.forEach((c) => classes.add(c)),
        remove: (...cs) => cs.forEach((c) => classes.delete(c)),
        toggle: (c, f) => (f === undefined ? (classes.has(c) ? (classes.delete(c), false) : (classes.add(c), true)) : (f ? classes.add(c) : classes.delete(c), !!f)),
        contains: (c) => classes.has(c),
      },
      children: [],
      get firstElementChild() { return el.children[0] || null; },
      setAttribute(k, v) { attrs.set(k, String(v)); },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      removeAttribute(k) { attrs.delete(k); },
      hasAttribute(k) { return attrs.has(k); },
      toggleAttribute(k, f) { const on = f === undefined ? !attrs.has(k) : !!f; if (on) attrs.set(k, ""); else attrs.delete(k); return on; },
      addEventListener(type, fn) { (listeners.get(type) || listeners.set(type, []).get(type)).push(fn); },
      removeEventListener(type, fn) {
        const arr = listeners.get(type);
        if (!arr) return;
        const idx = arr.indexOf(fn);
        if (idx >= 0) arr.splice(idx, 1);
      },
      querySelector(sel) {
        if (sel === ".toast-act") return el.children.find((c) => c.className === "toast-act") || null;
        if (sel === ".toast-msg") return el.children.find((c) => c.className === "toast-msg") || null;
        if (sel === ".toast-x") return el.children.find((c) => c.className === "toast-x") || null;
        if (sel.startsWith("#")) return getEl(sel);
        return getEl(id + ":" + sel);
      },
      querySelectorAll: () => [],
      append(...nodes) {
        for (const n of nodes) {
          if (!n) continue;
          n.parentNode = el;
          n.parentElement = el;
          el.children.push(n);
          if (n.id) elements.set("#" + n.id, n);
        }
      },
      appendChild(n) { el.append(n); return n; },
      removeChild(n) { el.children = el.children.filter((c) => c !== n); return n; },
      replaceChildren(...nodes) { el.children = []; el.append(...nodes); },
      after() {},
      remove() {
        if (!el.parentNode) return;
        el.parentNode.children = el.parentNode.children.filter((c) => c !== el);
        el.parentNode = null;
        el.parentElement = null;
        el.isConnected = false;
      },
      focus() {},
      blur() {},
      click() { el.dispatch("click", { preventDefault() {}, stopPropagation() {} }); },
      scrollIntoView() {},
      getBoundingClientRect: () => ({ top: 0, bottom: 40, left: 0, right: 300, width: 300, height: 40 }),
      closest: () => null,
      contains: (o) => o === el || el.children.some((c) => c.contains && c.contains(o)),
      dispatch(type, ev = {}) {
        const res = [];
        for (const fn of [...(listeners.get(type) || [])]) res.push(fn(ev));
        return res;
      },
    };
    return el;
  }

  function getEl(sel) {
    if (!elements.has(sel)) {
      const el = makeEl(sel);
      el.parentElement = makeEl(sel + ":parent");
      elements.set(sel, el);
    }
    return elements.get(sel);
  }

  const toastsEl = getEl("#toasts");
  toastsEl.id = "toasts";

  class FakeDate extends Date {
    constructor(...args) {
      if (args.length === 0) super(nowMs);
      else super(...args);
    }
    static now() { return nowMs; }
  }

  class FakeEventSource {
    static CONNECTING = 0;
    static OPEN = 1;
    static CLOSED = 2;
    constructor(url) {
      this.url = url;
      this.readyState = 1;
      this._listeners = new Map();
      esInstances.push(this);
    }
    addEventListener(type, fn) {
      (this._listeners.get(type) || this._listeners.set(type, []).get(type)).push(fn);
    }
    close() { this.readyState = 2; }
  }

  const doc = {
    get hidden() { return docHidden; },
    documentElement: makeEl("html", "HTML"),
    body: makeEl("body", "BODY"),
    querySelector: (s) => (s === "dialog[open]" ? null : getEl(s)),
    querySelectorAll: () => [],
    getElementById: (id) => (elements.has("#" + id) ? elements.get("#" + id) : null),
    createElement: (tag) => makeEl("", tag.toUpperCase()),
    addEventListener(type, fn) { (docListeners.get(type) || docListeners.set(type, []).get(type)).push(fn); },
    removeEventListener() {},
    hasFocus: () => !docHidden,
    dispatchDoc(type, ev = {}) { for (const fn of [...(docListeners.get(type) || [])]) fn(ev); },
  };
  doc.body.append(toastsEl);

  const FakeAbortSignal = { prototype: AbortSignal.prototype };

  const ctx = {
    console, Math, JSON, Set, Map, RegExp, Error, TypeError, SyntaxError, Promise,
    Date: FakeDate,
    URL, URLSearchParams, Object, Array, Number, String, Boolean, Blob, Uint8Array,
    TextEncoder, TextDecoder, atob, btoa, AbortController, AbortSignal: FakeAbortSignal, DOMException,
    encodeURIComponent, decodeURIComponent,
    setTimeout: (fn, ms = 0) => {
      const id = timerSeq++;
      timers.set(id, { id, fn, ms: Number(ms) || 0, due: nowMs + (Number(ms) || 0) });
      return id;
    },
    clearTimeout: (id) => { timers.delete(id); },
    setInterval: () => 0,
    clearInterval() {},
    queueMicrotask,
    requestAnimationFrame: (fn) => { fn(nowMs); return 1; },
    cancelAnimationFrame() {},
    document: doc,
    location: {
      hash: "#/collie", origin, host: hostname, hostname, protocol: "https:",
      href: origin + "/#/collie", pathname: "/", search: "",
      reload() {
        events.push("reload");
        reloadCalls.push({ at: nowMs, draftStored: storage.get("collie.draft.main") || null });
      },
    },
    history: { state: null, pushState() {}, replaceState() {}, back() {} },
    navigator: {
      platform: "iPhone",
      userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Safari/604.1",
      maxTouchPoints: 5,
      language: lang,
      languages: [lang],
      get onLine() { return navOnLine; },
    },
    isSecureContext: true, innerWidth: 390, innerHeight: 844,
    visualViewport: { height: 844, offsetTop: 0, addEventListener() {} },
    CSS: { escape: (s) => String(s), supports: () => true },
    HTMLDialogElement: { prototype: {} },
    HTMLElement: { prototype: {} },
    crypto: { randomUUID: () => "gw-auth-test-uuid" },
    performance: { now: () => nowMs },
    Event: class Event { constructor(t) { this.type = t; } },
    CustomEvent: class CustomEvent { constructor(t, d) { this.type = t; this.detail = d && d.detail; } },
    ResizeObserver: class { observe() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    EventSource: FakeEventSource,
    Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => {
        storage.set(k, String(v));
        if (k === "collie.draft.main") events.push("draft-write:" + String(v));
      },
      removeItem: (k) => storage.delete(k),
      get length() { return storage.size; },
      key: (i) => [...storage.keys()][i] ?? null,
    },
    sessionStorage: {
      getItem: (k) => (sessStorage.has(k) ? sessStorage.get(k) : null),
      setItem: (k, v) => sessStorage.set(k, String(v)),
      removeItem: (k) => sessStorage.delete(k),
    },
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    getSelection: () => ({ isCollapsed: true, toString: () => "" }),
    addEventListener(type, fn) { (winListeners.get(type) || winListeners.set(type, []).get(type)).push(fn); },
    removeEventListener() {},
    dispatchEvent(ev) { for (const fn of [...(winListeners.get(ev.type) || [])]) fn(ev); },
    fetch: (url, init) => fetchHandler(String(url), init || {}),
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  ctx.URL.createObjectURL = () => "blob:mock";
  ctx.URL.revokeObjectURL = () => {};

  vm.runInNewContext(i18nSrc, ctx, { filename: "web/i18n.js" });
  vm.runInNewContext(cacheSrc, ctx, { filename: "web/cache.js" });
  const origFlush = ctx.__collieCache.flush;
  ctx.__collieCache.flush = function(...args) {
    events.push("snap-flush");
    return origFlush.apply(this, args);
  };

  const marker = "  boot();\n})();";
  const expose = [
    "  globalThis.__T = {",
    "    api, authFetch, boot, connect, showLogin, toast, authBackup,",
    "    isGatewayAuthChallenge, makeGatewayAuthError, reloadForGatewayAuth, tryAutoReloadOnGatewayAuth, clearGatewayAuthReloadCooldown,",
    "    silentRevalidateOnResume, receiveSuperSnapshot, setMainComposerDraft, flushMainComposerDraft,",
    "    getLiveEv: () => liveEv,",
    "    setBooted: (v) => { booted = !!v; },",
    "    setLiveSuperSynced: (v) => { liveSuperSynced = !!v; },",
    "    getState: () => ({ booted, liveSuperSynced, offlineBootPending }),",
    "  };",
    "})();",
  ].join("\n");
  assert.ok(appSrc.includes(marker), "boot marker present");
  vm.runInNewContext(appSrc.replace(marker, expose), ctx, { filename: "web/app.js" });

  async function flushMicrotasks(rounds = 8) {
    for (let i = 0; i < rounds; i++) await new Promise((r) => setImmediate(r));
  }

  return {
    ctx,
    T: ctx.__T,
    getEl,
    toastsEl,
    storage,
    sessStorage,
    events,
    reloadCalls,
    esInstances,
    setNow(ms) { nowMs = ms; },
    advanceNow(ms) { nowMs += ms; },
    setHidden(v) { docHidden = !!v; },
    setOnLine(v) { navOnLine = !!v; },
    setFetch(fn) { fetchHandler = fn; },
    flushMicrotasks,
    defaultAppAPI(u) {
      if (u === "/api/session") return mkJSON(200, { ok: true });
      if (u === "/api/super") return mkJSON(200, { router: { status: "idle" }, entries: [], workers: [], pending: [], pinned: [] });
      if (u === "/api/state") return mkJSON(200, { ok: true, agents: [], shells: [], machines: [] });
      if (u === "/api/hubs") return mkJSON(200, { hubs: [] });
      if (u === "/api/external" || u === "/api/history") return mkJSON(200, { sessions: [] });
      return mkJSON(200, { ok: true });
    },
  };
}

(async () => {
  // ── 1. Non-Collie 401 {"error":"auth_required"} converges to friendly Chinese toast + reload action, keeps authBackup & #app ──
  {
    const h = createHarness({ lang: "zh-CN" });
    h.T.authBackup.set("keep-tok-1");
    h.getEl("#app").hidden = false;
    h.getEl("#login").hidden = true;

    // Pure classifier assertions
    assert.equal(h.T.isGatewayAuthChallenge(mkJSON(401, { error: "auth_required" }), { error: "auth_required" }, true), true);
    assert.equal(h.T.isGatewayAuthChallenge(mkJSON(401, { error: "unauthorized" }, { "X-Collie-Auth": "required" }), { error: "unauthorized" }, true), false);
    assert.equal(h.T.isGatewayAuthChallenge(mkRedirect(302), {}, false), true);
    assert.equal(h.T.isGatewayAuthChallenge(mkRedirect(0, "opaqueredirect"), {}, false), true);
    assert.equal(h.T.isGatewayAuthChallenge(mkHTML(200), {}, false), true);
    assert.equal(h.T.isGatewayAuthChallenge(mkJSON(403, { error: "auth_required" }), { error: "auth_required" }, true), true);
    assert.equal(h.T.isGatewayAuthChallenge(mkJSON(403, { code: "login_required" }), { code: "login_required" }, true), true);
    assert.equal(h.T.isGatewayAuthChallenge(mkJSON(403, { error: "unauthenticated" }), { error: "unauthenticated" }, true), true);
    assert.equal(h.T.isGatewayAuthChallenge(mkJSON(403, { code: "owner_required", error: "forbidden" }), { code: "owner_required", error: "forbidden" }, true), false);
    assert.equal(h.T.isGatewayAuthChallenge(mkJSON(403, { error: "auth_required" }, { "X-Collie-Auth": "forbidden" }), { error: "auth_required" }, true), false);

    // api() hitting headerless 401 {"error":"auth_required"}
    h.setFetch(async () => mkJSON(401, { error: "auth_required" }));
    let apiErr = null;
    try { await h.T.api("/api/super/say", { body: { text: "hi" } }); } catch (e) { apiErr = e; }
    assert.ok(apiErr, "api() must reject on gateway 401");
    assert.equal(apiErr.status, 401);
    assert.equal(apiErr.transient, true);
    assert.equal(apiErr.gateway, true);
    assert.equal(apiErr.gatewayAuth, true);
    assert.equal(apiErr.message.includes("auth_required"), false, "must never leak raw English auth_required");
    assert.equal(apiErr.message, "访问网关登录态已过期，请刷新页面恢复连接");
    assert.equal(apiErr.toastOpts?.key, "gateway-auth");
    assert.equal(apiErr.toastOpts?.action?.label, "立即刷新");
    assert.equal(typeof apiErr.toastOpts?.action?.onClick, "function");
    assert.equal(h.T.authBackup.get(), "keep-tok-1", "gateway 401 must preserve authBackup");
    assert.equal(h.getEl("#login").hidden, true, "gateway 401 must NOT kick to #login");

    // authFetch() hitting headerless 401 {"error":"auth_required"} and 403 {"error":"login_required"}
    let afErr = null;
    try { await h.T.authFetch("/api/super/search?q=test"); } catch (e) { afErr = e; }
    assert.ok(afErr && afErr.gatewayAuth === true && afErr.status === 401);
    assert.equal(afErr.message.includes("auth_required"), false, "authFetch must never leak raw auth_required");
    assert.equal(afErr.toastOpts?.key, "gateway-auth");

    h.setFetch(async () => mkJSON(403, { error: "login_required" }));
    let af403Err = null;
    try { await h.T.authFetch("/api/super/search?q=test"); } catch (e) { af403Err = e; }
    assert.ok(af403Err && af403Err.gatewayAuth === true && af403Err.status === 403);
    assert.equal(af403Err.toastOpts?.key, "gateway-auth");

    // Toast deduplication via key:"gateway-auth" + clicking "立即刷新" flushes draft and reloads
    h.T.toast(apiErr.message, "attn", apiErr.toastOpts);
    h.T.toast(afErr.message, "attn", afErr.toastOpts);
    assert.equal(h.toastsEl.children.length, 1, "gateway-auth toasts must dedupe to 1");
    const toastNode = h.toastsEl.children[0];
    assert.equal(toastNode.dataset.toastKey, "gateway-auth");
    const actBtn = toastNode.querySelector(".toast-act");
    assert.ok(actBtn, "toast must render .toast-act reload button");
    assert.equal(actBtn.textContent, "立即刷新");

    h.T.setLiveSuperSynced(true);
    h.T.setMainComposerDraft("待发送草稿");
    h.events.length = 0;
    actBtn.click();
    assert.equal(h.reloadCalls.length, 1, "clicking 立即刷新 triggers location.reload()");
    assert.equal(h.reloadCalls[0].draftStored, JSON.stringify("待发送草稿"), "manual reload flushes draft before reload");
    assert.ok(h.events.indexOf("draft-write:" + JSON.stringify("待发送草稿")) < h.events.indexOf("reload"));
    assert.ok(h.events.indexOf("snap-flush") < h.events.indexOf("reload"));

    // English i18n check
    const hEn = createHarness({ lang: "en-US" });
    hEn.setFetch(async () => mkJSON(401, { error: "auth_required" }));
    let enErr = null;
    try { await hEn.T.api("/api/super/say", { body: { text: "hi" } }); } catch (e) { enErr = e; }
    assert.equal(enErr.message, "Access gateway session expired — reload to reconnect");
    assert.equal(enErr.toastOpts?.action?.label, "Reload now");
  }

  // ── 2. Genuine Collie 401 with X-Collie-Auth: required keeps exact existing behavior ──
  {
    const h = createHarness();
    h.T.authBackup.set("revoked-tok");
    h.getEl("#app").hidden = false;
    h.getEl("#login").hidden = true;
    h.setFetch(async (u) => {
      if (u === "/api/login") return mkJSON(401, { error: "invalid token" }, { "X-Collie-Auth": "revoked" });
      return mkJSON(401, { error: "unauthorized" }, { "X-Collie-Auth": "required" });
    });
    let err = null;
    try { await h.T.api("/api/super/say", { body: { text: "hi" } }); } catch (e) { err = e; }
    assert.ok(err, "genuine Collie 401 rejects");
    assert.equal(err.message, "unauthorized");
    assert.equal(err.authRevoked, true);
    assert.equal(err.gatewayAuth, undefined, "genuine Collie 401 must NOT be flagged gatewayAuth");
    assert.equal(h.T.authBackup.get(), "", "revoked Collie token clears authBackup");
    assert.equal(h.getEl("#login").hidden, false, "revoked Collie 401 kicks back to #login");
    assert.equal(h.reloadCalls.length, 0, "genuine Collie 401 must NOT auto-reload");
  }

  // ── 3. Synced foreground resume hitting gateway 401 flushes draft -> single reload -> 60s cooldown -> cleared on 200/snapshot ──
  {
    const h = createHarness();
    h.T.authBackup.set("valid-tok");
    h.getEl("#app").hidden = false;
    h.getEl("#login").hidden = true;
    h.T.setBooted(true);
    h.T.setLiveSuperSynced(true);

    // 3a. silentRevalidateOnResume() hitting gateway 401 flushes pending draft & snap cache, then reloads once
    h.T.setMainComposerDraft("。ddd");
    h.setFetch(async () => mkJSON(401, { error: "auth_required" }));
    h.events.length = 0;
    await h.T.silentRevalidateOnResume("visible");
    assert.equal(h.reloadCalls.length, 1, "silentRevalidateOnResume triggers single reload on gateway 401");
    assert.equal(h.reloadCalls[0].draftStored, JSON.stringify("。ddd"), "draft persisted before auto-reload");
    assert.ok(h.events.indexOf("draft-write:" + JSON.stringify("。ddd")) < h.events.indexOf("reload"), "draft flush happens before reload");
    assert.ok(h.events.indexOf("snap-flush") < h.events.indexOf("reload"), "snap cache flush happens before reload");
    assert.ok(Number(h.sessStorage.get("collie.gwAuthReloadAt")) > 0, "cooldown timestamp recorded in sessionStorage");
    assert.equal(h.T.authBackup.get(), "valid-tok", "auto-reload preserves authBackup");
    assert.equal(h.getEl("#login").hidden, true, "auto-reload keeps #login hidden");

    // 3b. Second hit within 60s cooldown is blocked (no infinite reload loop)
    h.advanceNow(15000);
    await h.T.silentRevalidateOnResume("visible");
    assert.equal(h.reloadCalls.length, 1, "second gateway 401 within 60s must NOT reload again");

    // 3c. ev.onerror /api/session probe within cooldown is ALSO blocked
    h.T.connect();
    const ev = h.T.getLiveEv();
    await ev.onerror();
    assert.equal(h.reloadCalls.length, 1, "ev.onerror gateway 401 within 60s is blocked by cooldown");

    // 3d. Normal /api/session 200 clears cooldown immediately -> next ev.onerror gateway 401 CAN auto-reload again
    h.setFetch(async (u) => (u === "/api/session" ? mkJSON(200, { ok: true }) : h.defaultAppAPI(u)));
    await h.T.api("/api/session");
    assert.equal(h.sessStorage.has("collie.gwAuthReloadAt"), false, "/api/session 200 clears cooldown key");

    h.setFetch(async () => mkJSON(401, { error: "auth_required" }));
    await ev.onerror();
    assert.equal(h.reloadCalls.length, 2, "ev.onerror triggers auto-reload once cooldown was cleared by /api/session 200");
    assert.ok(h.sessStorage.has("collie.gwAuthReloadAt"), "cooldown re-armed after reload #2");

    // 3e. Receiving a live snapshot clears cooldown immediately
    h.T.receiveSuperSnapshot({ router: { status: "idle" }, entries: [], workers: [], pending: [], pinned: [], chat_revision: 1 });
    assert.equal(h.sessStorage.has("collie.gwAuthReloadAt"), false, "receiveSuperSnapshot clears cooldown key");

    // 3f. After 60s cooldown naturally expires, auto-reload works again; guards (hidden / offline / demo) block it
    h.T.tryAutoReloadOnGatewayAuth();
    assert.equal(h.reloadCalls.length, 3);
    h.advanceNow(59999);
    assert.equal(h.T.tryAutoReloadOnGatewayAuth(), false, "59.999s still inside cooldown");
    h.advanceNow(1);
    assert.equal(h.T.tryAutoReloadOnGatewayAuth(), true, "60.000s expires cooldown");
    assert.equal(h.reloadCalls.length, 4);

    h.T.clearGatewayAuthReloadCooldown();
    h.setHidden(true);
    assert.equal(h.T.tryAutoReloadOnGatewayAuth(), false, "hidden tab must not auto-reload");
    h.setHidden(false);
    h.setOnLine(false);
    assert.equal(h.T.tryAutoReloadOnGatewayAuth(), false, "offline navigator must not auto-reload");
    h.setOnLine(true);
    h.ctx.__collieDemo = true;
    assert.equal(h.T.tryAutoReloadOnGatewayAuth(), false, "demo mode must not auto-reload");
    h.ctx.__collieDemo = false;
  }

  // ── 4. Cold-start / unsynced session (liveSuperSynced=false) NEVER auto-reloads & keeps #boot-offline ──
  {
    const h = createHarness();
    h.T.authBackup.set("cold-tok");
    h.setFetch(async (u) => {
      if (u === "/api/session") return mkJSON(401, { error: "auth_required" });
      return h.defaultAppAPI(u);
    });
    await h.T.boot();
    assert.equal(h.T.getState().liveSuperSynced, false);
    assert.equal(h.T.getState().offlineBootPending, true, "cold-start gateway 401 enters offlineBootPending");
    assert.equal(h.getEl("#boot-offline").hidden, false, "cold-start gateway 401 shows #boot-offline");
    assert.equal(h.getEl("#login").hidden, true, "cold-start gateway 401 keeps #login hidden");
    assert.equal(h.T.authBackup.get(), "cold-tok", "cold-start gateway 401 preserves authBackup");
    assert.equal(h.reloadCalls.length, 0, "cold-start unsynced session must NEVER auto-reload");

    // Even if silentRevalidateOnResume is called while booted=true but liveSuperSynced=false, it must NOT reload.
    h.getEl("#app").hidden = false;
    h.T.setBooted(true);
    h.setFetch(async () => mkJSON(401, { error: "auth_required" }));
    assert.equal(h.T.tryAutoReloadOnGatewayAuth(), false, "liveSuperSynced=false blocks tryAutoReloadOnGatewayAuth");
    await h.T.silentRevalidateOnResume("visible");
    assert.equal(h.reloadCalls.length, 0, "unsynced silentRevalidateOnResume must NEVER auto-reload");
  }

  console.log("OK: iOS PWA gateway auth resume tests passed");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`

	out, err := runNodeScript(t, ".", script, appJSPath)
	if err != nil {
		t.Fatalf("iOS PWA gateway auth resume node tests failed: %v\n%s", err, out)
	}
}
