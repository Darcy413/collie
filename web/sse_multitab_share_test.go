package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSSEMultiTabSharingAndLifecycle deterministically verifies multi-tab SSE
// sharing, failover, slim-delta synchronization, fallback modes, and auxiliary
// stream lifecycle hygiene across both modular web/app.js and docs/demo/app.js:
//  1. 8 concurrent tabs in Web Locks + BroadcastChannel mode share strictly 1
//     active /api/events EventSource and all 8 receive super/state/quota frames.
//  2. Slim super deltas (topics_unchanged / topics_patch / threads_unchanged /
//     ended_worker_index_unchanged) apply cleanly on synced Followers, while a
//     late/out-of-sync Follower detects prevEtag mismatch and receives an
//     expanded full snapshot from the Leader without corrupting topics/threads.
//  3. Graceful Leader close (pagehide) transfers leadership in milliseconds with
//     zero offline flash, passes latest ETags, and keeps all surviving tabs live.
//  4. Hard Leader crash (lock release without bye) triggers automatic takeover.
//  5. Frozen Leader (unresponsive to ping beyond silence window) triggers
//     steal:true takeover, and thawing old Leader converges split-brain back to 1.
//  6. Non-secure LAN HTTP fallback (BroadcastChannel without navigator.locks)
//     elects 1 Leader via lease+claim, fails over cleanly, and converges splits.
//  7. Graceful direct fallback when BroadcastChannel is absent or __collieDemo
//     is active.
//  8. Remote Hub /api/events sharing across tabs, showLogin() closing all
//     streams (including remote hubs and extStream), and hidden-tab aux release.
func TestSSEMultiTabSharingAndLifecycle(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	demoJSPath := filepath.Join("..", "docs", "demo", "app.js")

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const webAppSrc = fs.readFileSync(process.argv[1], "utf8");
const demoAppSrc = fs.readFileSync(process.argv[2], "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const marker = "  boot();\n})();";

function makeResponse(body, opts = {}) {
  const status = opts.status ?? 200;
  const ok = opts.ok ?? (status >= 200 && status < 300);
  const etag = opts.etag ?? "";
  const raw = body == null ? "" : (typeof body === "string" ? body : JSON.stringify(body));
  return {
    status,
    ok,
    statusText: opts.statusText || "",
    headers: {
      get(k) {
        const low = String(k || "").toLowerCase();
        if (opts.headers && low in opts.headers) return opts.headers[low];
        if (low === "etag") return etag || null;
        if (low === "content-type") return "application/json";
        return null;
      },
    },
    async text() { return raw; },
    async json() { return raw ? JSON.parse(raw) : {}; },
  };
}

function makeClassList() {
  const set = new Set();
  return {
    add(...cs) { for (const c of cs) if (c) set.add(c); },
    remove(...cs) { for (const c of cs) set.delete(c); },
    toggle(c, f) { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); return on; },
    contains(c) { return set.has(c); },
    toString() { return Array.from(set).join(" "); },
  };
}

function makeEl(id = "", tagName = "DIV") {
  const attrs = new Map(), styles = new Map();
  const cl = makeClassList();
  let html = "";
  const el = {
    id, tagName, localName: tagName.toLowerCase(), nodeType: 1,
    hidden: false, disabled: false, checked: false, open: false, inert: false, tabIndex: 0,
    value: "", textContent: "", title: "", href: "",
    get innerHTML() { return html; },
    set innerHTML(v) { html = String(v); },
    get className() { return cl.toString(); },
    set className(v) {
      for (const c of cl.toString().split(/\s+/).filter(Boolean)) cl.remove(c);
      for (const c of String(v || "").split(/\s+/).filter(Boolean)) cl.add(c);
    },
    style: {
      setProperty(k, v) { styles.set(k, String(v)); },
      getPropertyValue(k) { return styles.get(k) || ""; },
      removeProperty(k) { styles.delete(k); },
    },
    dataset: {}, classList: cl, children: [], selectedOptions: [], options: [],
    scrollTop: 0, scrollHeight: 400, clientHeight: 400, scrollWidth: 400, clientWidth: 400,
    offsetWidth: 320, offsetHeight: 42, offsetParent: {}, isConnected: true,
    _qs: {}, _qsa: {},
    addEventListener() {}, removeEventListener() {},
    querySelector(sel) { if (el._qs[sel]) return el._qs[sel]; const c = makeEl(id + ":" + sel); el._qs[sel] = c; return c; },
    querySelectorAll(sel) { return el._qsa[sel] || []; },
    setAttribute(k, v) { attrs.set(k, String(v)); if (k === "title") el.title = String(v); },
    getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
    removeAttribute(k) { attrs.delete(k); },
    hasAttribute(k) { return attrs.has(k); },
    closest() { return null; }, contains(n) { return n === el; }, matches() { return false; },
    append(...ns) { for (const n of ns) if (n && typeof n === "object") { n.parentNode = el; el.children.push(n); } },
    prepend(...ns) { for (const n of ns.reverse()) if (n && typeof n === "object") { n.parentNode = el; el.children.unshift(n); } },
    appendChild(c) { if (c && typeof c === "object") { c.parentNode = el; el.children.push(c); } return c; },
    removeChild(c) { const i = el.children.indexOf(c); if (i >= 0) el.children.splice(i, 1); return c; },
    replaceChildren(...ns) { el.children.length = 0; el.append(...ns); },
    get firstChild() { return el.children[0] || null; },
    get firstElementChild() { return el.children[0] || null; },
    remove() {}, after() {}, focus() {}, blur() {}, click() {}, scrollIntoView() {},
    getBoundingClientRect() { return { top: 0, bottom: 40, left: 0, right: 300, width: 300, height: 40 }; },
  };
  for (const k of ["parentNode", "parentElement"]) {
    Object.defineProperty(el, k, { value: null, writable: true, enumerable: false, configurable: true });
  }
  return el;
}

// Shared virtual browser cluster simulating N same-origin tabs with a single
// clock, BroadcastChannel bus, optional Web Locks manager, shared localStorage,
// and an inspectable Hub-side EventSource registry.
function createCluster(opts = {}) {
  let fakeNow = Date.parse("2026-12-21T07:00:00Z");
  const RealDate = Date;
  class FakeDate extends RealDate {
    constructor(...args) { super(...(args.length ? args : [fakeNow])); }
    static now() { return fakeNow; }
  }

  let timerSeq = 1;
  const timers = new Map();
  const sharedStorage = new Map();
  const bcByName = new Map();
  const esAll = [];
  let bcSyncReqCount = 0;

  // Mock Web Locks manager supporting exclusive queuing + { steal: true }.
  const locksByName = new Map();
  const getLockState = (name) => {
    let st = locksByName.get(name);
    if (!st) { st = { holder: null, queue: [] }; locksByName.set(name, st); }
    return st;
  };
  const pumpLock = (name) => {
    const st = getLockState(name);
    if (st.holder || !st.queue.length) return;
    const next = st.queue.shift();
    if (next.tab.crashed) { pumpLock(name); return; }
    st.holder = next;
    Promise.resolve().then(() => {
      if (st.holder !== next) return;
      let res;
      try { res = next.cb({ name, mode: "exclusive" }); }
      catch (err) {
        if (st.holder === next) st.holder = null;
        next.reject(err);
        pumpLock(name);
        return;
      }
      Promise.resolve(res).then(
        (val) => {
          if (st.holder === next) {
            st.holder = null;
            pumpLock(name);
          }
          next.resolve(val);
        },
        (err) => {
          if (st.holder === next) {
            st.holder = null;
            pumpLock(name);
          }
          next.reject(err);
        }
      );
    });
  };
  const releaseLocksForTab = (tab) => {
    for (const [name, st] of locksByName) {
      st.queue = st.queue.filter((x) => x.tab !== tab);
      if (st.holder && st.holder.tab === tab) {
        st.holder = null;
        pumpLock(name);
      }
    }
  };

  function makeBroadcastChannelForTab(tab) {
    return class FakeBroadcastChannel {
      constructor(name) {
        this.name = String(name);
        this.onmessage = null;
        this.closed = false;
        this._tab = tab;
        if (!bcByName.has(this.name)) bcByName.set(this.name, new Set());
        bcByName.get(this.name).add(this);
        tab._channels.add(this);
      }
      postMessage(data) {
        if (this.closed || this._tab.frozen || this._tab.crashed) return;
        if (data && data.t === "sync-req") bcSyncReqCount++;
        const cloned = JSON.parse(JSON.stringify(data));
        const peers = bcByName.get(this.name);
        if (!peers) return;
        for (const peer of [...peers]) {
          if (peer === this || peer.closed || peer._tab.frozen || peer._tab.crashed) continue;
          Promise.resolve().then(() => {
            if (peer.closed || peer._tab.frozen || peer._tab.crashed) return;
            try { peer.onmessage?.({ data: JSON.parse(JSON.stringify(cloned)) }); } catch {}
          });
        }
      }
      close() {
        this.closed = true;
        this.onmessage = null;
        bcByName.get(this.name)?.delete(this);
        this._tab._channels.delete(this);
      }
    };
  }

  function makeEventSourceForTab(tab) {
    class FakeEventSource {
      static CONNECTING = 0;
      static OPEN = 1;
      static CLOSED = 2;
      constructor(url) {
        this.url = String(url);
        this.readyState = FakeEventSource.CONNECTING;
        this.closed = false;
        this.tab = tab;
        this._listeners = new Map();
        esAll.push(this);
        tab._esList.push(this);
        if (!opts.manualOpen) {
          Promise.resolve().then(() => {
            if (this.closed || tab.crashed) return;
            this.readyState = FakeEventSource.OPEN;
            try { this.onopen?.({ type: "open" }); } catch {}
          });
        }
      }
      addEventListener(type, fn) {
        if (!this._listeners.has(type)) this._listeners.set(type, []);
        this._listeners.get(type).push(fn);
      }
      emit(type, payload, lastEventId = "") {
        if (this.closed || tab.crashed || tab.frozen) return;
        const data = typeof payload === "string" ? payload : JSON.stringify(payload);
        for (const fn of [...(this._listeners.get(type) || [])]) {
          fn({ data, lastEventId });
        }
      }
      triggerOpen() {
        if (this.closed || tab.crashed) return;
        this.readyState = FakeEventSource.OPEN;
        this.onopen?.({ type: "open" });
      }
      triggerError(nextState = FakeEventSource.CONNECTING) {
        if (this.closed || tab.crashed) return;
        this.readyState = nextState;
        this.onerror?.({ type: "error" });
      }
      close() {
        this.closed = true;
        this.readyState = FakeEventSource.CLOSED;
      }
    }
    return FakeEventSource;
  }

  const flushMicrotasks = async (n = 24) => {
    for (let i = 0; i < n; i++) await Promise.resolve();
  };

  const advanceTime = async (ms) => {
    const target = fakeNow + ms;
    for (let guard = 0; guard < 2000; guard++) {
      let next = null;
      for (const t of timers.values()) {
        if (t.at <= target && (!next || t.at < next.at)) next = t;
      }
      if (!next) break;
      fakeNow = next.at;
      if (next.interval > 0) next.at += next.interval;
      else timers.delete(next.id);
      if (next.tab && (next.tab.frozen || next.tab.crashed)) continue;
      next.fn();
      await flushMicrotasks(8);
    }
    fakeNow = target;
    await flushMicrotasks(12);
  };

  const openTabs = [];

  function spawnTab(tabOpts = {}) {
    const src = tabOpts.src || webAppSrc;
    assert.equal(src.includes(marker), true, "boot marker missing");
    const tab = {
      name: tabOpts.name || ("tab-" + (openTabs.length + 1)),
      frozen: false,
      crashed: false,
      hidden: !!tabOpts.hidden,
      _channels: new Set(),
      _esList: [],
      quotaEvents: [],
      fetchCalls: [],
    };
    const bySel = new Map();
    const getEl = (sel) => {
      if (!bySel.has(sel)) {
        const el = makeEl(sel);
        el.parentElement = makeEl(sel + ":parent");
        bySel.set(sel, el);
      }
      return bySel.get(sel);
    };
    for (const [f, inp] of [
      ["#super-composer", "#super-input"],
      ["#composer", "#input"],
      ["#x-composer", "#x-input"],
      ["#td-composer", "#td-input"],
      ["#wd-composer", "#wd-input"],
    ]) {
      const fm = getEl(f);
      fm._qs["textarea"] = getEl(inp);
      fm._qs[".send"] = makeEl(f + " .send");
      fm._qs[".files"] = makeEl(f + " .files");
      fm._qs[".attach"] = makeEl(f + " .attach");
      fm._qs['input[type="file"]'] = makeEl(f + " input[type=file]");
    }
    getEl("#re-draft")._qs[".re-t"] = makeEl("#re-draft .re-t");
    getEl("#re-draft")._qs["button"] = makeEl("#re-draft button");
    getEl("#login").hidden = true;
    getEl("#app").hidden = false;

    const winListeners = new Map();
    const docListeners = new Map();
    const addL = (m, t, fn) => { if (!m.has(t)) m.set(t, new Set()); m.get(t).add(fn); };
    const remL = (m, t, fn) => { m.get(t)?.delete(fn); };
    const fireL = (m, t, ev = {}) => { for (const fn of [...(m.get(t) || [])]) fn({ type: t, ...ev }); };

    const doc = {
      documentElement: makeEl("html", "HTML"),
      body: makeEl("body", "BODY"),
      activeElement: null,
      get hidden() { return tab.hidden; },
      get visibilityState() { return tab.hidden ? "hidden" : "visible"; },
      hasFocus: () => !tab.hidden,
      createElement: (tag) => makeEl(tag, tag.toUpperCase()),
      createDocumentFragment: () => makeEl("frag", "FRAGMENT"),
      getElementById: (id) => getEl("#" + id),
      querySelector: (sel) => (sel === "dialog[open]" ? null : getEl(sel)),
      querySelectorAll: () => [],
      addEventListener: (t, fn) => addL(docListeners, t, fn),
      removeEventListener: (t, fn) => remL(docListeners, t, fn),
    };

    const useWebLocks = tabOpts.webLocks !== undefined ? tabOpts.webLocks : (opts.webLocks !== false);
    const useBroadcastChannel = tabOpts.broadcastChannel !== undefined ? tabOpts.broadcastChannel : (opts.broadcastChannel !== false);

    const nav = {
      platform: "Linux",
      userAgent: "Linux Chrome",
      language: "zh-CN",
      languages: ["zh-CN"],
      clipboard: { writeText: async () => {} },
    };
    if (useWebLocks) {
      nav.locks = {
        request(name, optionsOrCb, maybeCb) {
          const hasOpts = typeof optionsOrCb === "object" && optionsOrCb !== null;
          const lockOpts = hasOpts ? optionsOrCb : {};
          const cb = hasOpts ? maybeCb : optionsOrCb;
          if (lockOpts.steal && lockOpts.signal) {
            return Promise.reject(Object.assign(new Error("steal and signal are mutually exclusive"), { name: "NotSupportedError" }));
          }
          if (lockOpts.signal?.aborted) {
            return Promise.reject(Object.assign(new Error("lock aborted"), { name: "AbortError" }));
          }
          return new Promise((resolve, reject) => {
            const key = String(name);
            const st = getLockState(key);
            const entry = { tab, cb, resolve, reject, signal: lockOpts.signal || null };
            if (lockOpts.signal) {
              const onAbort = () => {
                const idx = st.queue.indexOf(entry);
                if (idx >= 0) {
                  st.queue.splice(idx, 1);
                  reject(Object.assign(new Error("lock aborted"), { name: "AbortError" }));
                }
              };
              lockOpts.signal.addEventListener("abort", onAbort, { once: true });
            }
            if (lockOpts.steal) {
              // W3C Web Locks spec: stealing breaks the held lock and rejects its promise with AbortError.
              if (st.holder) {
                const prev = st.holder;
                st.holder = null;
                prev.reject(Object.assign(new Error("lock stolen"), { name: "AbortError" }));
              }
              st.queue.unshift(entry);
            } else {
              st.queue.push(entry);
            }
            pumpLock(key);
          });
        },
      };
    }

    const fetchHandler = tabOpts.fetchHandler || opts.fetchHandler || (async (url) => {
      if (url.startsWith("/api/session")) return makeResponse({ ok: true });
      if (url.startsWith("/api/super")) return makeResponse({ router: { status: "idle" }, entries: [], workers: [], topics: [], threads: [], ended_worker_index: [], pending: [], pinned: [], queued: 0 }, { etag: '"etag-1"' });
      if (url.startsWith("/api/state")) return makeResponse({ ok: true, agents: [], shells: [], machines: [{ id: "", name: "local", local: true, online: true }] }, { etag: '"st-1"' });
      if (url.startsWith("/api/hubs")) return makeResponse({ hubs: opts.hubs || [] });
      return makeResponse({ ok: true });
    });

    const ctx = {
      console, Math, Date: FakeDate, JSON, Set, Map, WeakMap, RegExp, Error, TypeError, ReferenceError,
      Promise, URL, URLSearchParams, Object, Array, Number, String, Boolean, Intl,
      setTimeout(fn, ms = 0) {
        const id = timerSeq++;
        timers.set(id, { id, tab, fn, at: fakeNow + Math.max(0, Number(ms) || 0), interval: 0 });
        return id;
      },
      clearTimeout(id) { timers.delete(id); },
      setInterval(fn, ms = 1000) {
        const id = timerSeq++;
        const iv = Math.max(1, Number(ms) || 1);
        timers.set(id, { id, tab, fn, at: fakeNow + iv, interval: iv });
        return id;
      },
      clearInterval(id) { timers.delete(id); },
      queueMicrotask,
      requestAnimationFrame: (fn) => { fn(fakeNow); return 1; },
      cancelAnimationFrame() {},
      document: doc,
      location: {
        hash: "#/collie",
        origin: tabOpts.origin || "http://127.0.0.1:7788",
        href: (tabOpts.origin || "http://127.0.0.1:7788") + "/#/collie",
        pathname: "/",
        search: "",
      },
      history: { state: null, pushState() {}, replaceState() {}, back() {} },
      navigator: nav,
      isSecureContext: tabOpts.isSecureContext !== undefined ? tabOpts.isSecureContext : useWebLocks,
      innerWidth: 1440, innerHeight: 900,
      visualViewport: { height: 900, offsetTop: 0, addEventListener() {}, removeEventListener() {} },
      CSS: { escape: (s) => String(s), supports: () => true },
      HTMLDialogElement: { prototype: {} },
      Blob, Uint8Array, TextEncoder, TextDecoder, atob, btoa, AbortController,
      crypto: { randomUUID: () => "uuid-" + tab.name },
      performance: { now: () => fakeNow },
      Event: class Event { constructor(t) { this.type = t; } },
      CustomEvent: class CustomEvent { constructor(t, d) { this.type = t; this.detail = d?.detail; } },
      ResizeObserver: class { observe() {} disconnect() {} unobserve() {} },
      MutationObserver: class { observe() {} disconnect() {} takeRecords() { return []; } },
      IntersectionObserver: class { observe() {} disconnect() {} unobserve() {} },
      EventSource: makeEventSourceForTab(tab),
      Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
      localStorage: {
        getItem: (k) => (sharedStorage.has(k) ? sharedStorage.get(k) : null),
        setItem: (k, v) => sharedStorage.set(k, String(v)),
        removeItem: (k) => sharedStorage.delete(k),
      },
      matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
      getComputedStyle: () => ({ getPropertyValue: () => "" }),
      getSelection: () => ({ isCollapsed: true, toString: () => "" }),
      addEventListener: (t, fn) => addL(winListeners, t, fn),
      removeEventListener: (t, fn) => remL(winListeners, t, fn),
      dispatchEvent() {},
      __collieDemo: !!tabOpts.demo,
      __collieQuota: {
        init() {},
        onEvent(d) { tab.quotaEvents.push(d); },
      },
      fetch: (url, init) => {
        const u = String(url);
        tab.fetchCalls.push({ url: u, method: init?.method || "GET" });
        return fetchHandler(u, init || {}, tab);
      },
    };
    if (useBroadcastChannel) {
      ctx.BroadcastChannel = makeBroadcastChannelForTab(tab);
    }
    ctx.window = ctx;
    ctx.globalThis = ctx;
    ctx.self = ctx;

    vm.createContext(ctx);
    vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });
    const hook = [
      "  globalThis.__T = {",
      "    boot, connect, showLogin, loadHubs, openExt, closeExt, openStream, closeStream,",
      "    silentRevalidateOnResume,",
      "    apiEtags, createSharedEventSource, isMainSSEHealthy,",,
      "    getLiveEv: () => liveEv,",
      "    getExtStream: () => extStream,",
      "    getStream: () => stream,",
      "    getRemote: () => remote,",
      "    getSup: () => sup,",
      "    getState: () => state,",
      "    getSseOffline: () => sseStreamOffline,",
      "    setView: (v, cur) => { view = v; if (cur !== undefined) current = cur; },",
      "    setBooted: (v) => { booted = !!v; cachePreAuth = false; },",
      "  };",
      "})();",
    ].join("\n");
    vm.runInContext(src.replace(marker, hook), ctx, { filename: tab.name + "/app.js" });

    tab.T = ctx.__T;
    tab.ctx = ctx;
    tab.getEl = getEl;
    tab.dispatchWin = (t, ev) => fireL(winListeners, t, ev);
    tab.dispatchDoc = (t, ev) => fireL(docListeners, t, ev);
    tab.setHidden = (v) => {
      tab.hidden = !!v;
      fireL(docListeners, "visibilitychange");
    };
    tab.closeGraceful = () => {
      fireL(winListeners, "pagehide", { persisted: false });
      tab.crashed = true;
      for (const ch of [...tab._channels]) ch.close();
      releaseLocksForTab(tab);
    };
    tab.crashHard = () => {
      tab.crashed = true;
      for (const es of tab._esList) es.close();
      for (const ch of [...tab._channels]) ch.close();
      releaseLocksForTab(tab);
    };
    openTabs.push(tab);
    return tab;
  }

  const activeES = (urlPred) => esAll.filter((e) => !e.closed && (!urlPred || urlPred(e.url)));
  const activeMainES = () => activeES((u) => u.startsWith("/api/events"));

  return {
    spawnTab,
    openTabs,
    esAll,
    activeES,
    activeMainES,
    flushMicrotasks,
    advanceTime,
    now: () => fakeNow,
    sharedStorage,
    lockQueueLen: (name) => (locksByName.get(String(name))?.queue.length || 0),
    getSyncReqCount: () => bcSyncReqCount,
  };
}

async function runSuiteForBundle(label, src) {
  // ── 1) 8 tabs open concurrently (Web Locks + BroadcastChannel) => strictly 1 /api/events ES
  {
    const baseSup = {
      router: { status: "idle", alive: true },
      chat_revision: 1,
      entries: [{ id: "e1", role: "user", text: "boot msg", at: "2026-12-21T07:00:00Z" }],
      workers: [],
      topics: [{ root_id: "e1", latest_id: "e1", topic: "alpha", title: "Alpha", total_count: 1 }],
      threads: [{ root_id: "e99", latest_id: "e99", topic: "cold", title: "Cold", total_count: 1 }],
      ended_worker_index: [{ name: "wk-old", label: "Old", ended: true, status: "done" }],
      pending: [], pinned: [], queued: 0,
    };
    const baseState = {
      ok: true,
      agents: [{ pane_id: "p1", name: "alpha-worker", status: "working", is_agent: true }],
      shells: [],
      machines: [{ id: "", name: "local", local: true, online: true }],
    };

    const cluster = createCluster({
      webLocks: true,
      broadcastChannel: true,
      fetchHandler: async (url) => {
        if (url.startsWith("/api/session")) return makeResponse({ ok: true });
        if (url.startsWith("/api/super")) return makeResponse(baseSup, { etag: '"sup-1"' });
        if (url.startsWith("/api/state")) return makeResponse(baseState, { etag: '"st-1"' });
        if (url.startsWith("/api/hubs")) return makeResponse({ hubs: [] });
        return makeResponse({ ok: true });
      },
    });

    const tabs = [];
    for (let i = 0; i < 8; i++) {
      tabs.push(cluster.spawnTab({ src, name: "t" + (i + 1) }));
    }
    const boots = tabs.map((t) => t.T.boot());
    await cluster.advanceTime(80);
    await Promise.all(boots);
    await cluster.advanceTime(80);

    // Strictly ONE active /api/events EventSource across all 8 tabs!
    const mainESList = cluster.activeMainES();
    assert.equal(mainESList.length, 1, label + " [1]: 8 tabs must share strictly 1 active /api/events EventSource");
    const leaders = tabs.filter((t) => t.T.getLiveEv()?.isLeader);
    const followers = tabs.filter((t) => t.T.getLiveEv()?.isSharedFollower);
    assert.equal(leaders.length, 1, label + " [1]: strictly 1 Leader");
    assert.equal(followers.length, 7, label + " [1]: strictly 7 Followers");
    for (const t of tabs) {
      assert.equal(t.T.getLiveEv().readyState, 1, label + " [1]: " + t.name + " readyState OPEN");
      assert.equal(t.T.getSseOffline(), false, label + " [1]: " + t.name + " not offline");
    }

    // Broadcast super + state + quota from single Leader ES -> all 8 tabs sync!
    const leaderES = mainESList[0];
    const sup2 = {
      ...baseSup,
      chat_revision: 2,
      entries: [...baseSup.entries, { id: "e2", role: "collie", text: "live broadcast", at: "2026-12-21T07:00:05Z" }],
    };
    leaderES.emit("super", sup2, '"sup-2"');
    leaderES.emit("state", {
      ...baseState,
      agents: [{ pane_id: "p1", name: "alpha-worker", status: "done", is_agent: true }],
    }, '"st-2"');
    leaderES.emit("quota", { ok: true, machines: [{ id: "", pct: 42 }] });
    await cluster.flushMicrotasks(24);

    for (const t of tabs) {
      assert.equal(t.T.getSup().entries.length, 2, label + " [1]: " + t.name + " got e2");
      assert.equal(t.T.getSup().entries[1].id, "e2", label + " [1]: " + t.name + " e2 id");
      assert.equal(t.T.apiEtags.get("super"), '"sup-2"', label + " [1]: " + t.name + " super ETag updated");
      assert.equal(t.T.getState().agents[0].status, "done", label + " [1]: " + t.name + " got state update");
      assert.equal(t.quotaEvents.length, 1, label + " [1]: " + t.name + " got quota event");
      assert.equal(t.quotaEvents[0].machines[0].pct, 42, label + " [1]: " + t.name + " quota payload");
    }

    // ── 2) Slim super delta applies on synced Followers AND expands cleanly for stale/late Follower
    const slim3 = {
      router: { status: "idle", alive: true },
      chat_revision: 3,
      entries: [...sup2.entries, { id: "e3", role: "collie", text: "slim delta", at: "2026-12-21T07:00:10Z" }],
      workers: [],
      topics_unchanged: true,
      topics_patch: [{ root_id: "e1", latest_id: "e3", topic: "alpha-patched", title: "Alpha Patched", total_count: 3 }],
      threads_unchanged: true,
      ended_worker_index_unchanged: true,
      pending: [], pinned: [], queued: 0,
    };
    leaderES.emit("super", slim3, '"sup-3"');
    await cluster.flushMicrotasks(24);

    for (const t of tabs) {
      assert.equal(t.T.getSup().entries.length, 3, label + " [2]: " + t.name + " applied slim e3");
      assert.equal(t.T.getSup().topics[0].title, "Alpha Patched", label + " [2]: " + t.name + " applied topics_patch");
      assert.equal(t.T.getSup().threads.length, 1, label + " [2]: " + t.name + " preserved threads");
      assert.equal(t.T.getSup().ended_worker_index.length, 1, label + " [2]: " + t.name + " preserved ended_worker_index");
    }

    // Spawn late Tab 9 whose boot REST still returned stale sup-1 (simulating race with live sup-3).
    const tab9 = cluster.spawnTab({ src, name: "t9" });
    const boot9 = tab9.T.boot();
    await cluster.advanceTime(80);
    await boot9;
    await cluster.advanceTime(80);

    // Tab 9 must NOT open a 2nd EventSource; Leader must expand slim sup-3 -> full and sync Tab 9!
    assert.equal(cluster.activeMainES().length, 1, label + " [2]: Tab 9 still shares the 1 Leader EventSource");
    assert.equal(tab9.T.getSup().entries.length, 3, label + " [2]: Tab 9 caught up to e3 via expanded sync-res");
    assert.equal(tab9.T.getSup().topics[0].title, "Alpha Patched", label + " [2]: Tab 9 got expanded topics (not stale Alpha)");
    assert.equal(tab9.T.getSup().threads.length, 1, label + " [2]: Tab 9 got expanded threads");
    assert.equal(tab9.T.getSup().ended_worker_index.length, 1, label + " [2]: Tab 9 got expanded ended_worker_index");

    // Also test direct prevEtag mismatch during live slim frame (Follower artificially behind).
    tab9.T.apiEtags.set("super", '"sup-old"');
    const slim4 = {
      router: { status: "idle", alive: true },
      chat_revision: 4,
      entries: [...slim3.entries, { id: "e4", role: "collie", text: "slim 4", at: "2026-12-21T07:00:15Z" }],
      workers: [],
      topics_unchanged: true,
      threads_unchanged: true,
      ended_worker_index_unchanged: true,
      pending: [], pinned: [], queued: 0,
    };
    leaderES.emit("super", slim4, '"sup-4"');
    await cluster.flushMicrotasks(30);
    assert.equal(tab9.T.getSup().entries.length, 4, label + " [2]: out-of-sync Follower recovered via sync-req on slim frame");
    assert.equal(tab9.T.getSup().topics[0].title, "Alpha Patched", label + " [2]: recovered Follower kept patched topics");
    assert.equal(tab9.T.apiEtags.get("super"), '"sup-4"', label + " [2]: recovered Follower updated ETag to sup-4");

    // ── 3) Graceful Leader close (pagehide) -> fast takeover, zero offline flash, latest ETags passed
    const oldLeader = leaders[0];
    const survivors = [...tabs.filter((t) => t !== oldLeader), tab9];
    oldLeader.closeGraceful();
    await cluster.advanceTime(40);

    const postCloseES = cluster.activeMainES();
    assert.equal(postCloseES.length, 1, label + " [3]: after Leader pagehide, strictly 1 new EventSource opened");
    assert.notEqual(postCloseES[0], leaderES, label + " [3]: replacement ES is new");
    assert.ok(postCloseES[0].url.includes("super_etag=" + encodeURIComponent('"sup-4"')), label + " [3]: new Leader passes latest super_etag");
    for (const t of survivors) {
      assert.equal(t.T.getSseOffline(), false, label + " [3]: " + t.name + " did NOT flash offline during handover");
    }

    // Gap event arrives on new Leader -> all 8 survivors receive it!
    const sup5 = {
      ...baseSup,
      chat_revision: 5,
      entries: [...slim4.entries, { id: "e5", role: "collie", text: "after failover", at: "2026-12-21T07:00:20Z" }],
    };
    postCloseES[0].emit("super", sup5, '"sup-5"');
    await cluster.flushMicrotasks(24);
    for (const t of survivors) {
      assert.equal(t.T.getSup().entries.length, 5, label + " [3]: " + t.name + " got e5 after failover");
    }

    // ── 4) Hard crash of Leader (no bye) -> Web Lock releases and next tab takes over immediately
    const leader2 = survivors.find((t) => t.T.getLiveEv()?.isLeader);
    assert.ok(leader2, label + " [4]: found 2nd Leader");
    const survivors2 = survivors.filter((t) => t !== leader2);
    leader2.crashHard();
    await cluster.advanceTime(40);

    const postCrashES = cluster.activeMainES();
    assert.equal(postCrashES.length, 1, label + " [4]: after hard Leader crash, strictly 1 new EventSource opened");
    const sup6 = {
      ...sup5,
      chat_revision: 6,
      entries: [...sup5.entries, { id: "e6", role: "collie", text: "after crash", at: "2026-12-21T07:00:25Z" }],
    };
    postCrashES[0].emit("super", sup6, '"sup-6"');
    await cluster.flushMicrotasks(24);
    for (const t of survivors2) {
      assert.equal(t.T.getSup().entries.length, 6, label + " [4]: " + t.name + " got e6 after hard crash");
    }

    // ── 5) Frozen Leader -> visible Follower steals lock -> thawing old Leader converges split-brain to 1
    const leader3 = survivors2.find((t) => t.T.getLiveEv()?.isLeader);
    assert.ok(leader3, label + " [5]: found 3rd Leader");
    leader3.frozen = true;
    // Advance past LOCK_SILENT_MS (22000) + WATCH_MS (2000) + PROBE_WAIT_MS (1500)
    await cluster.advanceTime(26000);
    const activeAfterSteal = cluster.activeMainES().filter((e) => !e.tab.frozen);
    assert.equal(activeAfterSteal.length, 1, label + " [5]: surviving tab stole lock and opened 1 live ES");
    const leader4 = survivors2.find((t) => !t.frozen && t.T.getLiveEv()?.isLeader);
    assert.ok(leader4 && leader4 !== leader3, label + " [5]: new Leader elected after freeze");

    // Thaw old frozen Leader -> its stolen lock rejected with AbortError; it MUST stay in "locks" mode
    // (never downgrade to heartbeat split-brain!) and converge cleanly back to strictly 1 active ES!
    leader3.frozen = false;
    await cluster.advanceTime(9000);
    assert.equal(cluster.activeMainES().length, 1, label + " [5]: split-brain converged back to strictly 1 active ES");
    assert.equal(leader3.T.getLiveEv().isSharedFollower, true, label + " [5]: thawed old Leader stepped down to Follower");
    assert.equal(leader3.T.getLiveEv().electionMode, "locks", label + " [5]: stolen Leader stayed in locks mode (no heartbeat downgrade)");
    // Advance another 5s to confirm zero ping-pong thrashing between tabs.
    await cluster.advanceTime(5000);
    assert.equal(cluster.activeMainES().length, 1, label + " [5]: steady 1 active ES with zero split-brain thrashing");
  }

  // ── 6) Non-secure LAN HTTP fallback (BroadcastChannel WITHOUT navigator.locks)
  {
    const cluster = createCluster({
      webLocks: false,
      broadcastChannel: true,
    });
    const tabs = [];
    for (let i = 0; i < 6; i++) {
      tabs.push(cluster.spawnTab({
        src,
        name: "lan-" + (i + 1),
        origin: "http://192.168.1.50:7788",
        isSecureContext: false,
        webLocks: false,
      }));
    }
    const boots = tabs.map((t) => t.T.boot());
    await cluster.advanceTime(300);
    await Promise.all(boots);
    await cluster.advanceTime(300);

    assert.equal(cluster.activeMainES().length, 1, label + " [6]: 6 LAN HTTP tabs share strictly 1 /api/events ES");
    for (const t of tabs) {
      assert.equal(t.T.getLiveEv().electionMode, "heartbeat", label + " [6]: " + t.name + " uses heartbeat election");
    }
    const lanLeader = tabs.find((t) => t.T.getLiveEv()?.isLeader);
    assert.ok(lanLeader, label + " [6]: 1 LAN Leader elected");
    cluster.activeMainES()[0].emit("super", {
      router: { status: "idle" },
      chat_revision: 2,
      entries: [{ id: "e10", role: "collie", text: "lan broadcast", at: "2026-12-21T07:01:00Z" }],
      workers: [], topics: [], threads: [], ended_worker_index: [], pending: [], pinned: [], queued: 0,
    }, '"lan-2"');
    await cluster.flushMicrotasks(20);
    for (const t of tabs) {
      assert.equal(t.T.getSup().entries[0]?.id, "e10", label + " [6]: " + t.name + " got LAN event");
    }

    // Graceful close of LAN Leader -> remaining 5 tabs elect 1 new Leader quickly
    const rest = tabs.filter((t) => t !== lanLeader);
    lanLeader.closeGraceful();
    await cluster.advanceTime(350);
    assert.equal(cluster.activeMainES().length, 1, label + " [6]: LAN failover elects strictly 1 new Leader");
    cluster.activeMainES()[0].emit("super", {
      router: { status: "idle" },
      chat_revision: 3,
      entries: [{ id: "e11", role: "collie", text: "lan failover ok", at: "2026-12-21T07:01:05Z" }],
      workers: [], topics: [], threads: [], ended_worker_index: [], pending: [], pinned: [], queued: 0,
    }, '"lan-3"');
    await cluster.flushMicrotasks(20);
    for (const t of rest) {
      assert.equal(t.T.getSup().entries[0]?.id, "e11", label + " [6]: " + t.name + " got e11 after LAN failover");
    }
  }

  // ── 7) Graceful direct fallback (no BroadcastChannel & demo mode)
  {
    const cNoBC = createCluster({ webLocks: false, broadcastChannel: false });
    const tDirect = cNoBC.spawnTab({ src, name: "no-bc", broadcastChannel: false, webLocks: false });
    await tDirect.T.boot();
    assert.equal(Boolean(tDirect.T.getLiveEv()._isShared), false, label + " [7]: no BroadcastChannel falls back to native EventSource");
    assert.equal(cNoBC.activeMainES().length, 1, label + " [7]: direct fallback opens 1 native EventSource");

    const cDemo = createCluster({ webLocks: true, broadcastChannel: true });
    const tDemo = cDemo.spawnTab({ src, name: "demo-tab", demo: true });
    await tDemo.T.boot();
    assert.equal(Boolean(tDemo.T.getLiveEv()._isShared), false, label + " [7]: __collieDemo bypasses cross-tab sharing");
  }

  // ── 8) Remote Hub sharing + showLogin() leak cleanup + hidden-tab aux stream release
  {
    const remoteHubs = [{ key: "mac-studio", name: "Mac Studio", url: "http://10.0.0.2:7788", token: "tok-test" }];
    const cluster = createCluster({
      webLocks: true,
      broadcastChannel: true,
      hubs: remoteHubs,
    });
    const t1 = cluster.spawnTab({ src, name: "hub-t1" });
    const t2 = cluster.spawnTab({ src, name: "hub-t2" });
    await Promise.all([t1.T.boot(), t2.T.boot()]);
    await cluster.advanceTime(80);

    const activeRemoteES = cluster.activeES((u) => u.startsWith("http://10.0.0.2:7788/api/events"));
    assert.equal(activeRemoteES.length, 1, label + " [8]: remote Hub /api/events also shared across tabs (1 active ES)");
    activeRemoteES[0].emit("state", {
      ok: true,
      agents: [{ pane_id: "rp1", name: "remote-agent", status: "working", is_agent: true }],
      shells: [],
      machines: [{ id: "", name: "Mac Studio", local: true, online: true }],
    });
    await cluster.flushMicrotasks(20);
    assert.equal(t1.T.getRemote().get("mac-studio")?.online, true, label + " [8]: tab 1 received remote state");
    assert.equal(t2.T.getRemote().get("mac-studio")?.online, true, label + " [8]: tab 2 received remote state");

    // Emit 1 initial main quota frame, then leave BOTH main Hub and remote Hub completely idle.
    cluster.activeMainES()[0].emit("quota", { ok: true, machines: [{ id: "", pct: 77 }] });
    await cluster.flushMicrotasks(20);
    assert.equal(t1.quotaEvents.length, 1, label + " [8]: tab 1 received initial quota");
    assert.equal(t2.quotaEvents.length, 1, label + " [8]: tab 2 received initial quota");

    // Late Follower joins while BOTH remote Hub and main Hub are completely idle (no new SSE frames!).
    await cluster.advanceTime(5000);
    const t3 = cluster.spawnTab({ src, name: "hub-t3-late" });
    await t3.T.boot();
    await cluster.advanceTime(80);
    assert.equal(cluster.activeMainES().length, 1, label + " [8]: late tab shares 1 main ES");
    assert.equal(cluster.activeES((u) => u.startsWith("http://10.0.0.2:7788/api/events")).length, 1, label + " [8]: late tab shares 1 remote ES");
    assert.equal(t3.T.getRemote().get("mac-studio")?.online, true, label + " [8]: late Follower synced idle remote Hub state from Leader");
    assert.equal(t3.T.getRemote().get("mac-studio")?.raw?.agents?.[0]?.name, "remote-agent", label + " [8]: late Follower received remote agent list");
    assert.equal(t3.quotaEvents.length, 1, label + " [8]: late Follower synced idle main quota snapshot from Leader");
    assert.equal(t3.quotaEvents[0].machines[0].pct, 77, label + " [8]: late Follower quota pct matches");

    // Open aux extStream on t1, hide tab for 5s -> extStream releases automatically; visible restores it!
    t1.T.setView("ext");
    t1.T.openExt("ext-sess-1");
    await cluster.flushMicrotasks(10);
    assert.equal(cluster.activeES((u) => u.includes("/api/external/ext-sess-1/chat")).length, 1, label + " [8]: extStream opened");
    t1.setHidden(true);
    await cluster.advanceTime(5100);
    assert.equal(cluster.activeES((u) => u.includes("/api/external/ext-sess-1/chat")).length, 0, label + " [8]: hidden tab released extStream after 5s grace");
    t1.setHidden(false);
    await cluster.advanceTime(50);
    assert.equal(cluster.activeES((u) => u.includes("/api/external/ext-sess-1/chat")).length, 1, label + " [8]: returning to foreground restored extStream");

    // showLogin() must close liveEv, remote hub ES, and extStream cleanly with zero leaks!
    t1.T.showLogin();
    t2.T.showLogin();
    t3.T.showLogin();
    await cluster.advanceTime(50);
    assert.equal(cluster.activeES().length, 0, label + " [8]: showLogin() closed all main, remote, and aux EventSources");
  }

  // ── 9) Safari/WebKit bfcache (pagehide) & freeze Follower queued-lock abort + hidden tab never steals
  {
    const cluster = createCluster({ webLocks: true, broadcastChannel: true });
    const t1 = cluster.spawnTab({ src, name: "lk-t1" });
    const t2 = cluster.spawnTab({ src, name: "lk-t2" });
    const t3 = cluster.spawnTab({ src, name: "lk-t3", hidden: true });
    await Promise.all([t1.T.boot(), t2.T.boot(), t3.T.boot()]);
    await cluster.advanceTime(80);
    assert.equal(cluster.activeMainES().length, 1, label + " [9]: 3 tabs share 1 ES");
    assert.equal(cluster.lockQueueLen("collie:sse:v1:main"), 2, label + " [9]: 2 Followers queued on Web Lock");

    // Freeze Follower t2 -> queued Web Lock request MUST abort immediately (no orphan lock!)
    t2.dispatchDoc("freeze");
    await cluster.flushMicrotasks(12);
    assert.equal(cluster.lockQueueLen("collie:sse:v1:main"), 1, label + " [9]: frozen Follower aborted queued Web Lock");

    // Close Follower t3 via pagehide (bfcache) -> queued Web Lock request MUST abort immediately!
    t3.dispatchWin("pagehide", { persisted: true });
    await cluster.flushMicrotasks(12);
    assert.equal(cluster.lockQueueLen("collie:sse:v1:main"), 0, label + " [9]: pagehide Follower aborted queued Web Lock");

    // Resume t2 -> re-enqueues cleanly
    t2.dispatchDoc("resume");
    await cluster.flushMicrotasks(12);
    assert.equal(cluster.lockQueueLen("collie:sse:v1:main"), 1, label + " [9]: resumed Follower re-queued Web Lock");

    // Hidden Follower MUST never steal lock even if Leader freezes!
    t2.setHidden(true);
    t1.frozen = true;
    await cluster.advanceTime(28000);
    assert.equal(t2.T.getLiveEv().isLeader, false, label + " [9]: hidden Follower must NOT steal Web Lock");
  }

  // ── 10) 401 auth expiration & 503 CLOSED zero-storm backoff + hidden Leader recovery
  {
    let sessionMode = "ok";
    const cluster = createCluster({
      webLocks: true,
      broadcastChannel: true,
      fetchHandler: async (url) => {
        if (url.startsWith("/api/session")) {
          if (sessionMode === "401") return makeResponse({ error: "unauthorized" }, { status: 401, ok: false, headers: { "x-collie-auth": "revoked" } });
          if (sessionMode === "503") return makeResponse({ error: "restarting" }, { status: 503, ok: false });
          return makeResponse({ ok: true });
        }
        if (url.startsWith("/api/local-ui/restore")) {
          if (sessionMode === "401") return makeResponse({ error: "revoked" }, { status: 404, ok: false });
          return makeResponse({ ok: true });
        }
        if (url.startsWith("/api/super")) return makeResponse({ router: { status: "idle" }, entries: [], workers: [], topics: [], threads: [], ended_worker_index: [], pending: [], pinned: [], queued: 0 }, { etag: '"sup-1"' });
        if (url.startsWith("/api/state")) return makeResponse({ ok: true, agents: [], shells: [], machines: [{ id: "", name: "local", local: true, online: true }] }, { etag: '"st-1"' });
        if (url.startsWith("/api/hubs")) return makeResponse({ hubs: [] });
        return makeResponse({ ok: true });
      },
    });
    const tabs = [1, 2, 3, 4].map((i) => cluster.spawnTab({ src, name: "storm-" + i }));
    await Promise.all(tabs.map((t) => t.T.boot()));
    await cluster.advanceTime(80);
    const esCountBefore = cluster.esAll.filter((e) => e.url.startsWith("/api/events")).length;
    assert.equal(esCountBefore, 1, label + " [10]: 1 initial ES");

    // Simulate transient 503 CLOSED while Leader is HIDDEN and Followers are VISIBLE.
    const leaderTab = tabs.find((t) => t.T.getLiveEv().isLeader);
    leaderTab.setHidden(true);
    sessionMode = "503";
    const es1 = cluster.activeMainES()[0];
    es1.triggerError(2); // EventSource.CLOSED
    await cluster.advanceTime(500);
    // CRITICAL: Must NOT immediately reconnect-storm on CLOSED!
    const esCountAt500ms = cluster.esAll.filter((e) => e.url.startsWith("/api/events")).length;
    assert.equal(esCountAt500ms, 1, label + " [10]: zero immediate reconnect storm on CLOSED");

    // After exponential backoff (~2300ms for visible Follower nudge), hidden Leader recovers with strictly 1 reconnect!
    sessionMode = "ok";
    await cluster.advanceTime(2500);
    const esCountAfterBackoff = cluster.esAll.filter((e) => e.url.startsWith("/api/events")).length;
    assert.equal(esCountAfterBackoff, 2, label + " [10]: hidden Leader recovered once via debounced Follower backoff");
    assert.equal(cluster.activeMainES().length, 1, label + " [10]: strictly 1 active ES after recovery");

    // Now simulate genuine 401 auth revocation -> all visible tabs go to login with ZERO reconnects!
    sessionMode = "401";
    const es2 = cluster.activeMainES()[0];
    es2.triggerError(2); // EventSource.CLOSED
    await cluster.advanceTime(5000);
    for (const t of tabs.filter((x) => !x.hidden)) {
      assert.equal(t.getEl("#login").hidden, false, label + " [10]: visible " + t.name + " switched to login on 401");
    }
    const esCountAfter401 = cluster.esAll.filter((e) => e.url.startsWith("/api/events")).length;
    assert.equal(esCountAfter401, 2, label + " [10]: zero reconnect attempts after 401 showLogin()");
  }

  // ── 11) Hidden Follower deferred needRest resync + background-booted aux release
  {
    let serverSupRev = 2;
    const cluster = createCluster({
      webLocks: true,
      broadcastChannel: true,
      fetchHandler: async (url, _init, tab) => {
        if (url.startsWith("/api/session")) return makeResponse({ ok: true });
        if (url.startsWith("/api/super")) {
          // Background tab initially receives stale rev 1 during boot, then rev 2 on resync.
          const stale = tab.name === "bg-late" && tab.fetchCalls.filter((c) => c.url.startsWith("/api/super")).length === 1;
          const rev = stale ? 1 : serverSupRev;
          return makeResponse({
            router: { status: "idle" },
            chat_revision: rev,
            entries: [{ id: "e" + rev, role: "collie", text: "rev-" + rev, at: "2026-12-21T07:05:00Z" }],
            workers: [], topics: [], threads: [], ended_worker_index: [], pending: [], pinned: [], queued: 0,
          }, { etag: '"sup-' + rev + '"' });
        }
        if (url.startsWith("/api/state")) return makeResponse({ ok: true, agents: [], shells: [], machines: [{ id: "", name: "local", local: true, online: true }] }, { etag: '"st-1"' });
        if (url.startsWith("/api/hubs")) return makeResponse({ hubs: [] });
        return makeResponse({ ok: true });
      },
    });
    const tLeader = cluster.spawnTab({ src, name: "fg-lead" });
    await tLeader.T.boot();
    await cluster.advanceTime(60);
    // Leader has NO lastRaw.super (server matched super_etag="sup-2" and sent nothing).
    // Now a background tab boots with stale sup-1; Leader replies needRest:true while tab is hidden.
    const tBg = cluster.spawnTab({ src, name: "bg-late", hidden: true });
    await tBg.T.boot();
    await cluster.advanceTime(80);
    assert.equal(tBg.T.getSup().chat_revision, 1, label + " [11]: hidden tab stayed at rev 1 until visible");
    // Open aux extStream on background-booted tab -> after 5s grace it releases automatically!
    tBg.T.setView("ext");
    tBg.T.openExt("ext-bg-1");
    await cluster.advanceTime(5100);
    assert.equal(cluster.activeES((u) => u.includes("/api/external/ext-bg-1/chat")).length, 0, label + " [11]: background-booted tab released extStream");
    // Switching to bg tab even briefly (500ms after hide) triggers deferred pendingSseResync!
    tBg.setHidden(false);
    await cluster.advanceTime(80);
    assert.equal(tBg.T.getSup().chat_revision, 2, label + " [11]: hidden Follower caught up via deferred needRest on becoming visible");

    // Verify expandMainSSESnapshot refuses to splice mismatched sup.topics into older slim lastRaw:
    // Leader receives slim rev 2, then advances via REST to rev 3 (without a new SSE frame).
    // Late Follower asks for sync -> Leader must set needRest:true instead of serving a rev-2/rev-3 hybrid!
    const leadES = cluster.activeMainES()[0];
    leadES.emit("super", {
      router: { status: "idle" },
      chat_revision: 2,
      entries: [{ id: "e2", role: "collie", text: "rev-2-sse", at: "2026-12-21T07:05:01Z" }],
      workers: [], topics_unchanged: true, threads_unchanged: true, ended_worker_index_unchanged: true,
      pending: [], pinned: [], queued: 0,
    }, '"sup-2b"');
    await cluster.flushMicrotasks(12);
    serverSupRev = 3;
    // Simulate Leader advancing locally to rev 3 (e.g. via REST) while lastRaw.super is still slim rev 2.
    tLeader.T.apiEtags.set("super", '"sup-3"');
    tLeader.T.getSup().chat_revision = 3;
    const tLate3 = cluster.spawnTab({ src, name: "bg-late" });
    await tLate3.T.boot();
    await cluster.advanceTime(120);
    assert.equal(tLate3.T.getSup().chat_revision, 3, label + " [11]: mismatched slim expansion fell back to REST rev 3 (no hybrid)");
  }

  // ── 12) Leader REST refresh after FULL SSE frame: old rec.lid must NOT shadow new myEtag or cause sync-req infinite loop
  {
    let restRev = 1;
    let restAgentStatus = "idle";
    const cluster = createCluster({
      webLocks: true,
      broadcastChannel: true,
      fetchHandler: async (url) => {
        if (url.startsWith("/api/session")) return makeResponse({ ok: true });
        if (url.startsWith("/api/super")) {
          return makeResponse({
            router: { status: "idle" },
            chat_revision: restRev,
            entries: [{ id: "e" + restRev, role: "collie", text: "rest-rev-" + restRev, at: "2026-12-21T07:10:00Z" }],
            workers: [], topics: [], threads: [], ended_worker_index: [], pending: [], pinned: [], queued: 0,
          }, { etag: '"sup-' + restRev + '"' });
        }
        if (url.startsWith("/api/state")) {
          return makeResponse({
            ok: true,
            agents: [{ pane_id: "p1", name: "wk-1", status: restAgentStatus, is_agent: true }],
            shells: [],
            machines: [{ id: "", name: "local", local: true, online: true }],
          }, { etag: '"st-' + restRev + '"' });
        }
        if (url.startsWith("/api/hubs")) return makeResponse({ hubs: [] });
        return makeResponse({ ok: true });
      },
    });
    const tA = cluster.spawnTab({ src, name: "rest-lead" });
    const tB = cluster.spawnTab({ src, name: "rest-fol" });
    await Promise.all([tA.T.boot(), tB.T.boot()]);
    await cluster.advanceTime(80);
    const lead = tA.T.getLiveEv().isLeader ? tA : tB;
    const fol = lead === tA ? tB : tA;

    // Emit FULL (non-slim) SSE frames for rev 2 so Leader caches lastRaw with lid="sup-2" / "st-2" and slim=false.
    const es = cluster.activeMainES()[0];
    es.emit("super", {
      router: { status: "idle" },
      chat_revision: 2,
      entries: [{ id: "e2", role: "collie", text: "sse-full-2", at: "2026-12-21T07:10:02Z" }],
      workers: [], topics: [], threads: [], ended_worker_index: [], pending: [], pinned: [], queued: 0,
    }, '"sup-2"');
    es.emit("state", {
      ok: true,
      agents: [{ pane_id: "p1", name: "wk-1", status: "working", is_agent: true }],
      shells: [],
      machines: [{ id: "", name: "local", local: true, online: true }],
    }, '"st-2"');
    await cluster.flushMicrotasks(24);
    assert.equal(fol.T.getSup().chat_revision, 2, label + " [12]: Follower synced to full SSE rev 2");
    assert.equal(fol.T.getState().agents[0].status, "working", label + " [12]: Follower synced to SSE state working");

    // Server advances to rev 3 and Leader refreshes via REST (no new SSE frame yet -> lastRaw still holds lid="sup-2"/"st-2").
    restRev = 3;
    restAgentStatus = "done";
    await cluster.advanceTime(1200);
    await lead.T.silentRevalidateOnResume("manual");
    await cluster.flushMicrotasks(24);
    assert.equal(lead.T.apiEtags.get("super"), '"sup-3"', label + " [12]: Leader REST updated super ETag to sup-3");
    assert.equal(lead.T.apiEtags.get("state"), '"st-3"', label + " [12]: Leader REST updated state ETag to st-3");

    // Next Leader heartbeat advertises sup-3/st-3: Leader must NOT shadow sup-3 with old rec.lid="sup-2"
    // and must NOT serve stale rev-2 payload under sup-3; Follower must resync via REST to rev 3 once!
    await cluster.advanceTime(8500);
    assert.equal(fol.T.getSup().chat_revision, 3, label + " [12]: Follower caught up to REST rev 3 (not shadowed by old rec.lid)");
    assert.equal(fol.T.getSup().entries[0].text, "rest-rev-3", label + " [12]: Follower got fresh rev-3 body (not stale lastRaw rev-2)");
    assert.equal(fol.T.apiEtags.get("super"), '"sup-3"', label + " [12]: Follower super ETag converged to sup-3");
    assert.equal(fol.T.getState().agents[0].status, "done", label + " [12]: Follower state converged to st-3");

    // Advance across 2 more heartbeat intervals (18s): zero further sync-req or /api/super + /api/state fetches!
    const countSnapFetches = (t) => t.fetchCalls.filter((c) => c.url === "/api/super" || c.url.startsWith("/api/super?") || c.url === "/api/state" || c.url.startsWith("/api/state?")).length;
    const syncReqsAfterCatchup = cluster.getSyncReqCount();
    const folSnapFetchesAfterCatchup = countSnapFetches(fol);
    await cluster.advanceTime(18000);
    assert.equal(cluster.getSyncReqCount(), syncReqsAfterCatchup, label + " [12]: zero sync-req loop after Follower caught up");
    assert.equal(countSnapFetches(fol), folSnapFetchesAfterCatchup, label + " [12]: zero extra /api/super or /api/state fetches on subsequent heartbeats");
  }
}

(async () => {
  await runSuiteForBundle("web/app.js", webAppSrc);
  await runSuiteForBundle("docs/demo/app.js", demoAppSrc);
  console.log("OK: multi-tab SSE sharing, failover, slim-delta sync, LAN fallback & lifecycle verified");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	out, err := runNodeScript(t, "", script, appJSPath, demoJSPath)
	if err != nil {
		t.Fatalf("node multi-tab SSE verification failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "OK:") {
		t.Fatalf("unexpected output: %s", string(out))
	}
}
