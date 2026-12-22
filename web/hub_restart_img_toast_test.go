package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHubRestartImageAutoHealAndDisconnectToast(t *testing.T) {
	t.Parallel()

	// 1) CSS guard: single user attachment .thumb.broken and img:not([src]) must
	//    override .mine-media.is-single .thumb img { display: block } so no empty
	//    broken-image box renders alongside "图片读不到".
	demoCSS, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.css"))
	if err != nil {
		t.Fatalf("read docs/demo/app.css: %v", err)
	}
	for _, pair := range []struct {
		label string
		src   string
	}{
		{"web/app.css", string(AppCSS())},
		{"docs/demo/app.css", string(demoCSS)},
	} {
		if !strings.Contains(pair.src, ".mine-media.is-single .thumb.broken img") {
			t.Fatalf("%s missing .mine-media.is-single .thumb.broken img display:none guard", pair.label)
		}
		if !strings.Contains(pair.src, ".mine-media.is-single .thumb img:not([src])") {
			t.Fatalf("%s missing .mine-media.is-single .thumb img:not([src]) display:none guard", pair.label)
		}
	}

	tmpDir := t.TempDir()
	modJSPath := filepath.Join(tmpDir, "app-mod.js")
	if err := os.WriteFile(modJSPath, AppJS(), 0o644); err != nil {
		t.Fatalf("write modular app.js: %v", err)
	}
	demoJSPath := filepath.Join("docs", "demo", "app.js")
	i18nJSPath := filepath.Join("web", "i18n.js")

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");

const i18nSrc = fs.readFileSync(process.argv[3], "utf8");

function makeEl(tag = "div") {
  const attrs = new Map();
  const listeners = new Map();
  const el = {
    tagName: String(tag).toUpperCase(),
    nodeType: 1,
    className: "",
    textContent: "",
    innerHTML: "",
    title: "",
    type: "",
    hidden: false,
    dataset: {},
    style: { setProperty() {}, removeProperty() {} },
    children: [],
    parentNode: null,
    parentElement: null,
    isConnected: true,
    _gone: false,
    classList: {
      add(...cs) {
        const set = new Set((el.className || "").split(/\s+/).filter(Boolean));
        for (const c of cs) if (c) set.add(c);
        el.className = [...set].join(" ");
      },
      remove(...cs) {
        const drop = new Set(cs);
        el.className = (el.className || "").split(/\s+/).filter((c) => c && !drop.has(c)).join(" ");
      },
      contains(c) {
        return (el.className || "").split(/\s+/).includes(c);
      },
      toggle(c, force) {
        const has = el.classList.contains(c);
        const on = force === undefined ? !has : !!force;
        if (on) el.classList.add(c);
        else el.classList.remove(c);
        return on;
      },
    },
    setAttribute(k, v) { attrs.set(k, String(v)); },
    getAttribute(k) {
      if (k === "src" && el._src !== undefined) return el._src;
      return attrs.get(k) ?? null;
    },
    removeAttribute(k) {
      if (k === "src") el._src = undefined;
      attrs.delete(k);
    },
    hasAttribute(k) { return attrs.has(k); },
    get src() { return el._src || ""; },
    set src(v) { el._src = String(v); attrs.set("src", String(v)); },
    addEventListener(ev, fn) {
      if (!listeners.has(ev)) listeners.set(ev, []);
      listeners.get(ev).push(fn);
    },
    removeEventListener(ev, fn) {
      const list = listeners.get(ev);
      if (!list) return;
      listeners.set(ev, list.filter((f) => f !== fn));
    },
    append(...nodes) {
      for (const n of nodes) {
        if (!n) continue;
        n.parentNode = el;
        n.parentElement = el;
        n.isConnected = true;
        el.children.push(n);
      }
    },
    appendChild(n) { el.append(n); return n; },
    insertBefore(n, ref) {
      n.parentNode = el;
      n.parentElement = el;
      n.isConnected = true;
      const idx = ref ? el.children.indexOf(ref) : -1;
      if (idx >= 0) el.children.splice(idx, 0, n);
      else el.children.push(n);
      return n;
    },
    remove() {
      if (!el.parentNode) return;
      el.parentNode.children = el.parentNode.children.filter((c) => c !== el);
      el.parentNode = null;
      el.parentElement = null;
      el.isConnected = false;
    },
    contains(other) {
      if (other === el) return true;
      return el.children.some((c) => c.contains && c.contains(other));
    },
    closest(sel) {
      let cur = el;
      while (cur) {
        if (sel === ".file-gallery" && cur.classList.contains("file-gallery")) return cur;
        if (sel === "[data-file-gallery-wrap]" && cur.dataset?.fileGalleryWrap) return cur;
        cur = cur.parentElement;
      }
      return null;
    },
    querySelector(sel) {
      if (sel === "img") return el.children.find((c) => c.tagName === "IMG") || null;
      if (sel === ".file-gallery-fallbacks") return el.children.find((c) => c.classList.contains("file-gallery-fallbacks")) || null;
      return makeEl("div");
    },
    querySelectorAll(sel) {
      const out = [];
      const walk = (n) => {
        for (const c of n.children || []) {
          if (sel === ".thumb[data-img]" && c.classList.contains("thumb") && c.dataset?.img) out.push(c);
          else if (sel === ".thumb[data-img] img" && c.tagName === "IMG" && c.parentElement?.classList?.contains("thumb") && c.parentElement?.dataset?.img) out.push(c);
          else if (sel === ".snap-chip[data-open-file]" && c.classList.contains("snap-chip") && c.dataset?.openFile) out.push(c);
          else if (sel === ".gal-tile" && c.classList.contains("gal-tile")) out.push(c);
          else if (sel === ".gal-hidden-item" && c.classList.contains("gal-hidden-item")) out.push(c);
          walk(c);
        }
      };
      walk(el);
      return out;
    },
    matches() { return false; },
    focus() {},
    get nextElementSibling() { return null; },
    get previousElementSibling() { return null; },
  };
  return el;
}

function mkResp(status, body, headersObj = {}) {
  const headers = new Map(Object.entries(headersObj).map(([k, v]) => [k.toLowerCase(), String(v)]));
  const raw = typeof body === "string" ? body : JSON.stringify(body);
  return {
    ok: status >= 200 && status < 300,
    status,
    statusText: status === 502 ? "Bad Gateway" : status === 404 ? "Not Found" : "OK",
    type: "basic",
    headers: { get: (k) => headers.get(String(k).toLowerCase()) ?? null },
    text: async () => raw,
    json: async () => JSON.parse(raw),
    blob: async () => new Blob([raw]),
  };
}

async function runSuite(label, appPath) {
  const appSrc = fs.readFileSync(appPath, "utf8");
  const toastsHost = makeEl("div");
  toastsHost.id = "toasts";
  const threadEl = makeEl("div");
  threadEl.id = "super-thread";
  const connEl = makeEl("span");
  connEl.id = "conn";
  const loginEl = makeEl("div");
  loginEl.id = "login";
  loginEl.hidden = true;
  const bodyEl = makeEl("body");
  bodyEl.append(toastsHost, threadEl, connEl, loginEl);

  let nextTimerId = 1;
  const timers = new Map();
  let fetchImpl = async () => mkResp(200, { ok: true }, { "Content-Type": "application/json", "X-Collie-Web": "b1" });
  let blobSeq = 0;

  const noop = () => {};
  const ctx = {
    console,
    setTimeout: (fn, ms) => {
      const id = nextTimerId++;
      timers.set(id, { fn, ms: Number(ms) || 0 });
      return id;
    },
    clearTimeout: (id) => { timers.delete(id); },
    setInterval: () => 0,
    clearInterval: noop,
    requestAnimationFrame: (fn) => fn(),
    addEventListener: noop,
    removeEventListener: noop,
    dispatchEvent: noop,
    Event,
    Blob,
    HTMLDialogElement: { prototype: {} },
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    fetch: (url, init) => fetchImpl(url, init),
    innerWidth: 1440,
    innerHeight: 900,
    devicePixelRatio: 2,
    navigator: { language: "zh-CN", languages: ["zh-CN"], onLine: true, userAgent: "node-test", clipboard: { writeText: async () => {} } },
    location: { href: "http://127.0.0.1:17788/", origin: "http://127.0.0.1:17788", pathname: "/", search: "", hash: "#/collie", reload: noop },
    history: { pushState: noop, replaceState: noop },
    localStorage: { getItem: () => null, setItem: noop, removeItem: noop },
    sessionStorage: { getItem: () => null, setItem: noop, removeItem: noop },
    matchMedia: () => ({ matches: false, addEventListener: noop, removeEventListener: noop, addListener: noop, removeListener: noop }),
    ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    EventSource: class { addEventListener() {} close() {} },
    CSS: { escape: (s) => String(s) },
    customElements: { define: noop, get: () => undefined },
    Intl,
    document: {
      body: bodyEl,
      head: makeEl("head"),
      activeElement: null,
      hidden: false,
      visibilityState: "visible",
      documentElement: makeEl("html"),
      createElement: (tag) => makeEl(tag),
      createTextNode: (t) => ({ nodeValue: String(t || "") }),
      createDocumentFragment: () => makeEl("frag"),
      getElementById: (id) => (id === "toasts" ? toastsHost : id === "super-thread" ? threadEl : id === "conn" ? connEl : id === "login" ? loginEl : makeEl("div")),
      querySelector: (sel) => (sel === "#toasts" ? toastsHost : sel === "#super-thread" ? threadEl : sel === "#conn" ? connEl : sel === "#login" ? loginEl : makeEl("div")),
      querySelectorAll: (sel) => bodyEl.querySelectorAll(sel),
      addEventListener: noop,
      removeEventListener: noop,
    },
    window: null,
    URL: Object.assign(URL, {
      createObjectURL: () => "blob:test-img-" + (++blobSeq),
      revokeObjectURL: noop,
    }),
    URLSearchParams,
    Map, Set, WeakMap, WeakSet, RegExp, Date, Math, JSON, Object, Array, String, Number, Boolean, Error, TypeError, Promise,
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;

  vm.runInNewContext(i18nSrc, ctx, { filename: "i18n.js" });

  const marker = "  boot();\n})();";
  assert.ok(appSrc.includes(marker), label + ": expected boot() tail");
  const wrapped = appSrc.replace(
    marker,
    "  globalThis.__T = { api, toast, dismissHubOfflineToast, setConnDotState, setSseStreamOffline, loadThumb, retryBrokenThumbs, thumbRetryState: () => thumbRetryState, thumbs, failedFileGalleryImgs };\n})();"
  );
  vm.runInNewContext(wrapped, ctx, { filename: label });
  const T = ctx.__T;

  const flushNextRetryTimer = async () => {
    const first = [...timers.entries()].find(([, v]) => v.ms >= 500 && v.ms <= 2500);
    assert.ok(first, label + ": expected a scheduled thumb retry timer");
    timers.delete(first[0]);
    first[1].fn();
    await new Promise((r) => setImmediate(r));
    await new Promise((r) => setImmediate(r));
  };

  // ── Case 1: api() normalizes old Mac proxy raw dial-tcp 502, new structured 502, and HTML 502, while keeping real Hub business 502 ──
  const rawLegacyProxyErr = "连不上 hub（http://192.0.2.10:7788）：dial tcp 192.0.2.10:7788: connect: connection refused";
  fetchImpl = async () => mkResp(502, { error: rawLegacyProxyErr }, { "Content-Type": "application/json" });
  await assert.rejects(
    () => T.api("/api/super"),
    (err) => {
      assert.equal(err.hubUnreachable, true, label + ": legacy proxy 502 flagged hubUnreachable");
      assert.equal(err.transient, true);
      assert.equal(err.code, "hub_unreachable");
      assert.equal(err.toastOpts?.key, "hub-offline");
      assert.ok(!/dial tcp|connection refused|192\.0\.2\.10/i.test(err.message), label + ": raw dial tcp stripped: " + err.message);
      return true;
    }
  );

  fetchImpl = async () => mkResp(502, { error: "暂时连不上 Hub，正在等待恢复…", code: "hub_unreachable" }, { "Content-Type": "application/json" });
  await assert.rejects(
    () => T.api("/api/super"),
    (err) => err.hubUnreachable === true && err.toastOpts?.key === "hub-offline"
  );

  fetchImpl = async () => mkResp(502, "<html><body>502 Bad Gateway</body></html>", { "Content-Type": "text/html" });
  await assert.rejects(
    () => T.api("/api/super"),
    (err) => err.hubUnreachable === true && !/<html>/i.test(err.message)
  );

  // Real Hub business 502 (carries X-Collie-Web + specific business message) MUST NOT be hijacked.
  fetchImpl = async () => mkResp(502, { error: "更新失败：checksum mismatch" }, { "Content-Type": "application/json", "X-Collie-Web": "build-1" });
  await assert.rejects(
    () => T.api("/api/update", { body: {} }),
    (err) => {
      assert.equal(err.message, "更新失败：checksum mismatch", label + ": real hub 502 message preserved");
      assert.ok(!err.hubUnreachable, label + ": real hub 502 not misclassified as hubUnreachable");
      return true;
    }
  );

  // ── Case 2: toast() sanitizes raw dial tcp strings, deduplicates onto hub-offline, and auto-dismisses on reconnect ──
  T.toast("已复制");
  T.toast(rawLegacyProxyErr, "attn");
  T.toast(rawLegacyProxyErr, "attn");
  T.toast("暂时连不上 Hub，正在等待恢复…", "attn");
  T.toast("网络连接中断，请检查服务是否在线后重试", "attn");
  assert.equal(toastsHost.children.length, 2, label + ": unrelated toast + single deduplicated hub-offline toast");
  const offToast = toastsHost.children.find((el) => el.dataset.toastKey === "hub-offline");
  assert.ok(offToast, label + ": hub-offline toast key applied");
  assert.ok(!/dial tcp|connection refused|192\.0\.2\.10/i.test(offToast.dataset.msg), label + ": toast text sanitized");

  // Reconnect via setConnDotState(true) auto-dismisses hub-offline toast while keeping unrelated toast.
  T.setConnDotState(true);
  assert.equal(toastsHost.children.length, 1, label + ": setConnDotState(true) auto-dismisses hub-offline toast");
  assert.equal(toastsHost.children[0].dataset.msg, "已复制", label + ": unrelated toast preserved");

  // Reconnect via setSseStreamOffline(false) also auto-dismisses hub-offline toast.
  T.setSseStreamOffline(true);
  T.toast(rawLegacyProxyErr, "attn");
  assert.equal(toastsHost.children.length, 2);
  T.setSseStreamOffline(false);
  assert.equal(toastsHost.children.length, 1, label + ": setSseStreamOffline(false) auto-dismisses hub-offline toast");

  // Reconnect via successful main-hub api() also auto-dismisses hub-offline toast.
  T.toast(rawLegacyProxyErr, "attn");
  assert.equal(toastsHost.children.length, 2);
  fetchImpl = async () => mkResp(200, { ok: true }, { "Content-Type": "application/json", "X-Collie-Web": "build-1" });
  await T.api("/api/session");
  assert.equal(toastsHost.children.length, 1, label + ": successful main-hub api() auto-dismisses hub-offline toast");

  // ── Case 3: Attachment thumbnail transient 502 heals via short backoff without prematurely marking .broken ──
  const mkThumb = (path, extraBtnCls = "") => {
    const btn = makeEl("button");
    btn.className = "thumb" + (extraBtnCls ? " " + extraBtnCls : "");
    btn.dataset.img = path;
    const img = makeEl("img");
    btn.append(img);
    threadEl.append(btn);
    return { btn, img };
  };

  let shortCalls = 0;
  fetchImpl = async () => {
    shortCalls++;
    if (shortCalls === 1) {
      return mkResp(502, { error: rawLegacyProxyErr }, { "Content-Type": "application/json" });
    }
    return mkResp(200, "JPEGDATA", {
      "Content-Type": "application/octet-stream",
      "X-File-Kind": "image",
      "X-File-Size": "2048",
      "X-File-Path": "/tmp/short-heal.jpg",
      "X-File-Thumb": "1",
      "X-Thumb-Mime": "image/jpeg",
      "X-Image-Width": "800",
      "X-Image-Height": "400",
    });
  };
  const tShort = mkThumb("/tmp/short-heal.jpg");
  tShort.img.dataset.asked = "1";
  await T.loadThumb(tShort.img);
  assert.equal(shortCalls, 1);
  assert.equal(tShort.btn.classList.contains("broken"), false, label + ": transient 502 stays on skeleton during quick backoff");
  await flushNextRetryTimer();
  assert.equal(shortCalls, 2, label + ": scheduled short backoff retry fired");
  assert.ok(tShort.img.src.startsWith("blob:test-img-"), label + ": thumb healed on short retry");
  assert.equal(tShort.btn.classList.contains("broken"), false);

  // ── Case 4: Long hub restart (> quick backoff) marks .broken, then SSE reconnect auto-heals it ──
  let longCalls = 0;
  let hubUp = false;
  fetchImpl = async () => {
    longCalls++;
    if (!hubUp) {
      throw new TypeError("Failed to fetch");
    }
    return mkResp(200, "JPEGDATA", {
      "Content-Type": "application/octet-stream",
      "X-File-Kind": "image",
      "X-File-Size": "4096",
      "X-File-Path": "/tmp/long-heal.jpg",
    });
  };
  const tLong = mkThumb("/tmp/long-heal.jpg");
  tLong.img.dataset.asked = "1";
  await T.loadThumb(tLong.img);
  assert.equal(longCalls, 1);
  assert.equal(tLong.btn.classList.contains("broken"), false);
  // Exhaust all 3 quick retries while hub is still down.
  await flushNextRetryTimer();
  await flushNextRetryTimer();
  await flushNextRetryTimer();
  assert.equal(longCalls, 4, label + ": initial attempt + 3 quick retries");
  assert.equal(tLong.btn.classList.contains("broken"), true, label + ": exhausted retries fall back cleanly to .broken");

  // Hub comes back online -> SSE reconnect triggers retryBrokenThumbs() and heals the broken card.
  hubUp = true;
  const retried = T.retryBrokenThumbs("sse-open");
  assert.equal(retried, 1, label + ": retryBrokenThumbs re-queues transiently broken thumb");
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.equal(longCalls, 5, label + ": SSE reconnect re-fetched previously broken thumb");
  assert.equal(tLong.btn.classList.contains("broken"), false, label + ": .broken cleared after SSE recovery");
  assert.ok(tLong.img.src.startsWith("blob:test-img-"), label + ": real image blob restored after SSE recovery");

  // ── Case 5: Permanent 404 marks .broken immediately, schedules ZERO retries, and is ignored by SSE reconnect ──
  let missCalls = 0;
  fetchImpl = async () => {
    missCalls++;
    return mkResp(404, { error: "找不到这个文件" }, { "Content-Type": "application/json", "X-Collie-Web": "build-1" });
  };
  const tMiss = mkThumb("/tmp/really-missing.jpg");
  tMiss.img.dataset.asked = "1";
  timers.clear();
  await T.loadThumb(tMiss.img);
  assert.equal(missCalls, 1);
  assert.equal(tMiss.btn.classList.contains("broken"), true, label + ": permanent 404 marks .broken immediately");
  assert.equal(timers.size, 0, label + ": permanent 404 schedules no retry timer");
  assert.equal(T.retryBrokenThumbs("sse-open"), 0, label + ": SSE reconnect does not spam permanent 404 thumbs");
  assert.equal(missCalls, 1);

  // ── Case 6: File gallery tile (.file-gal-tile) keeps tile recoverable on transient 502 (not banned in failedFileGalleryImgs) ──
  let galUp = false;
  fetchImpl = async () => {
    if (!galUp) return mkResp(502, { error: rawLegacyProxyErr }, { "Content-Type": "application/json" });
    return mkResp(200, "PNGDATA", { "Content-Type": "application/octet-stream", "X-File-Kind": "image", "X-File-Size": "512", "X-File-Path": "/tmp/gal-heal.png" });
  };
  const tGal = mkThumb("/tmp/gal-heal.png", "file-gal-tile");
  await T.loadThumb(tGal.img);
  await flushNextRetryTimer();
  await flushNextRetryTimer();
  await flushNextRetryTimer();
  assert.equal(T.failedFileGalleryImgs.has("/tmp/gal-heal.png"), false, label + ": transient 502 does not permanently ban file-gal-tile");
  assert.equal(tGal.btn.isConnected, true, label + ": transient 502 keeps file-gal-tile in DOM for recovery");
  galUp = true;
  assert.equal(T.retryBrokenThumbs("sse-open"), 1);
  await new Promise((r) => setImmediate(r));
  await new Promise((r) => setImmediate(r));
  assert.equal(tGal.btn.classList.contains("broken"), false);
  assert.ok(tGal.img.src.startsWith("blob:test-img-"), label + ": file-gal-tile heals on SSE reconnect");
}

(async () => {
  await runSuite("web/app.js", process.argv[1]);
  await runSuite("docs/demo/app.js", process.argv[2]);
  console.log("OK: hub restart image self-heal and disconnect toast verified across web and docs/demo");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	if out, err := runNodeScript(t, filepath.Join(".."), script, modJSPath, demoJSPath, i18nJSPath); err != nil {
		t.Fatalf("node verification failed: %v\n%s", err, string(out))
	}
}
