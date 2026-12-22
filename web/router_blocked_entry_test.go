package web

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRouterBlockedNoAskCardDirectTerminalEntry(t *testing.T) {
	t.Parallel()

	appJS := string(AppJS())
	appCSS := string(AppCSS())
	i18nBytes, err := os.ReadFile("i18n.js")
	if err != nil {
		t.Fatalf("read web/i18n.js: %v", err)
	}
	i18nSrc := string(i18nBytes)

	demoJSBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.js"))
	if err != nil {
		t.Fatalf("read docs/demo/app.js: %v", err)
	}
	demoJS := string(demoJSBytes)

	demoCSSBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.css"))
	if err != nil {
		t.Fatalf("read docs/demo/app.css: %v", err)
	}
	demoCSS := string(demoCSSBytes)

	demoI18nBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "i18n.js"))
	if err != nil {
		t.Fatalf("read docs/demo/i18n.js: %v", err)
	}
	if string(demoI18nBytes) != i18nSrc {
		t.Fatal("docs/demo/i18n.js out of sync with web/i18n.js (run sh scripts/demo.sh)")
	}

	// 1. Bilingual i18n parity check (once in D.zh and once in D.en).
	for _, key := range []string{
		"collie.banner.blockedTerm",
		"collie.head.blockedTermHint",
		"collie.typing.viewTerminal",
	} {
		if n := strings.Count(i18nSrc, `"`+key+`":`); n != 2 {
			t.Errorf("i18n key %s must appear once in D.zh and once in D.en, got %d", key, n)
		}
	}

	// 2. Frameless KISS visual restraint check on both web/app.css and docs/demo/app.css.
	for _, pair := range []struct {
		name string
		src  string
	}{
		{"web/app.css", appCSS},
		{"docs/demo/app.css", demoCSS},
	} {
		for _, reStr := range []string{
			`\.chp-state-hit\.is-term-trig\s*\{([^}]*)\}`,
			`\.wk-act\.is-term\.is-blocked-term\s*\{([^}]*)\}`,
		} {
			m := regexp.MustCompile(reStr).FindStringSubmatch(pair.src)
			if len(m) < 2 {
				t.Fatalf("%s missing rule matching %s", pair.name, reStr)
			}
			body := m[1]
			for _, banned := range []string{"border", "background", "box-shadow", "padding"} {
				if strings.Contains(body, banned) {
					t.Fatalf("%s visual restraint violation: %s must stay frameless without %q, got %q", pair.name, reStr, banned, body)
				}
			}
		}
	}

	// 3. Hoisted helpers for regular chat session open vs emergency blocked-without-ask terminal peek (zero TDZ).
	for _, jsPair := range []struct {
		name string
		src  string
	}{
		{"web/app.js", appJS},
		{"docs/demo/app.js", demoJS},
	} {
		for _, want := range []string{
			"function resolveRouterPaneId(",
			"function hasVisibleRouterAskCard(",
			"function isRouterBlockedNoAskCard(",
			"function openRouterSession(",
			"function openRouterTerminal(",
			"function resetDetailSessionMode(",
			"function openDetailChat(",
			"function openDetailScreenPeek(",
			"function syncDetailEntryPeek(",
			"function renderRouterBlockedTermActionHTML(",
		} {
			if !strings.Contains(jsPair.src, want) {
				t.Fatalf("%s missing expected helper %q", jsPair.name, want)
			}
		}
	}

	// 4. Runtime Node VM behavioral contracts against BOTH web/app.js and docs/demo/app.js.
	tmpDir := t.TempDir()
	webAppPath := filepath.Join(tmpDir, "web-app.js")
	if err := os.WriteFile(webAppPath, []byte(appJS), 0o600); err != nil {
		t.Fatalf("write web-app.js: %v", err)
	}
	webWorkerPath := filepath.Join(tmpDir, "web-worker.js")
	if err := os.WriteFile(webWorkerPath, AppWorkerJS(), 0o600); err != nil {
		t.Fatalf("write web-worker.js: %v", err)
	}
	demoAppPath := filepath.Join(tmpDir, "demo-app.js")
	if err := os.WriteFile(demoAppPath, []byte(demoJS), 0o600); err != nil {
		t.Fatalf("write demo-app.js: %v", err)
	}
	demoWorkerBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app-worker.js"))
	if err != nil {
		t.Fatalf("read docs/demo/app-worker.js: %v", err)
	}
	demoWorkerPath := filepath.Join(tmpDir, "demo-worker.js")
	if err := os.WriteFile(demoWorkerPath, demoWorkerBytes, 0o600); err != nil {
		t.Fatalf("write demo-worker.js: %v", err)
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const webAppSrc = fs.readFileSync(process.argv[1], "utf8");
const demoAppSrc = fs.readFileSync(process.argv[2], "utf8");
const webWorkerSrc = fs.readFileSync(process.argv[3], "utf8");
const demoWorkerSrc = fs.readFileSync(process.argv[4], "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");

function makeClassList(el) {
  const set = new Set();
  return {
    add(...cs) { for (const c of cs) if (c) set.add(c); el._className = [...set].join(" "); },
    remove(...cs) { for (const c of cs) set.delete(c); el._className = [...set].join(" "); },
    toggle(c, f) {
      const on = f === undefined ? !set.has(c) : !!f;
      if (on) set.add(c); else set.delete(c);
      el._className = [...set].join(" ");
      return on;
    },
    contains(c) { return set.has(c); },
    toString() { return [...set].join(" "); },
  };
}

function makeEl(id = "", tag = "DIV") {
  const attrs = new Map();
  const listeners = new Map();
  const dataset = {};
  let _html = "";
  let _text = "";
  const el = {
    id,
    tagName: tag,
    nodeType: 1,
    hidden: false,
    disabled: false,
    open: false,
    value: "",
    children: [],
    parentElement: null,
    parentNode: null,
    dataset,
    _className: "",
    _qs: Object.create(null),
    style: {
      setProperty(k, v) { this[k] = v; },
      removeProperty(k) { delete this[k]; },
    },
    get className() { return this._className; },
    set className(v) {
      const next = String(v || "").trim().split(/\s+/).filter(Boolean);
      this.classList = makeClassList(this);
      this.classList.add(...next);
    },
    get firstChild() { return this.children[0] || null; },
    get firstElementChild() { return this.children[0] || null; },
    get lastElementChild() { return this.children[this.children.length - 1] || null; },
    get textContent() { return _text; },
    set textContent(v) { _text = String(v == null ? "" : v); },
    get innerHTML() { return _html; },
    set innerHTML(v) {
      _html = String(v == null ? "" : v);
      this.children = [];
      if (this.id === "super-working") {
        const tm = _html.match(/<span class="wk-t">([^<]*)<\/span>/);
        const wrap = makeEl("", "SPAN");
        wrap.className = "wk-wrap";
        const tEl = makeEl("", "SPAN");
        tEl.className = "wk-t";
        tEl.textContent = tm ? tm[1] : "";
        wrap.appendChild(tEl);
        this.appendChild(wrap);
      }
    },
    append(...nodes) { for (const n of nodes) if (n && typeof n === "object") this.appendChild(n); },
    prepend(...nodes) { for (let i = nodes.length - 1; i >= 0; i--) { const n = nodes[i]; if (n && typeof n === "object") this.insertBefore(n, this.children[0] || null); } },
    remove() { if (this.parentNode && typeof this.parentNode.removeChild === "function") this.parentNode.removeChild(this); },
    after() {},
    click() {},
    showPopover() { this._popoverOpen = true; },
    hidePopover() { this._popoverOpen = false; },
    matches(sel) { return sel === ":popover-open" ? !!this._popoverOpen : false; },
    appendChild(child) {
      if (!child) return child;
      child.parentNode = this;
      child.parentElement = this;
      this.children.push(child);
      return child;
    },
    removeChild(child) {
      const idx = this.children.indexOf(child);
      if (idx >= 0) this.children.splice(idx, 1);
      if (child) { child.parentNode = null; child.parentElement = null; }
      return child;
    },
    replaceChild(next, cur) {
      const idx = this.children.indexOf(cur);
      if (idx >= 0) {
        this.children[idx] = next;
        if (next) { next.parentNode = this; next.parentElement = this; }
        if (cur) { cur.parentNode = null; cur.parentElement = null; }
      }
      return cur;
    },
    insertBefore(node, ref) {
      if (!node) return node;
      const idx = ref ? this.children.indexOf(ref) : -1;
      if (idx >= 0) this.children.splice(idx, 0, node);
      else this.children.push(node);
      node.parentNode = this;
      node.parentElement = this;
      return node;
    },
    getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
    setAttribute(k, v) { attrs.set(k, String(v)); if (k === "title") this.title = String(v); },
    hasAttribute(k) { return attrs.has(k); },
    removeAttribute(k) { attrs.delete(k); if (k === "title") this.title = ""; },
    addEventListener(type, fn, opts) {
      const capture = typeof opts === "boolean" ? opts : !!opts?.capture;
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push({ fn, capture });
    },
    removeEventListener() {},
    dispatch(type, ev = {}) {
      let stopped = false, immediateStopped = false, prevented = false;
      const e = {
        type,
        target: ev.target || this,
        button: ev.button ?? 0,
        detail: ev.detail ?? 1,
        key: ev.key || "",
        metaKey: !!ev.metaKey,
        ctrlKey: !!ev.ctrlKey,
        shiftKey: !!ev.shiftKey,
        altKey: !!ev.altKey,
        preventDefault() { prevented = true; this.defaultPrevented = true; },
        stopPropagation() { stopped = true; },
        stopImmediatePropagation() { stopped = true; immediateStopped = true; },
        defaultPrevented: false,
      };
      const list = (listeners.get(type) || []).slice();
      for (const h of list) {
        if (h.capture) {
          h.fn.call(this, e);
          if (immediateStopped) return { ...e, stopped };
        }
      }
      for (const h of list) {
        if (!h.capture) {
          h.fn.call(this, e);
          if (immediateStopped) return { ...e, stopped };
        }
      }
      return { ...e, stopped, defaultPrevented: prevented };
    },
    contains(other) {
      if (!other) return false;
      if (other === this) return true;
      for (const ch of this.children) {
        if (ch.contains?.(other)) return true;
      }
      return false;
    },
    closest(sel) {
      let cur = this;
      while (cur) {
        if (sel.startsWith("#") && cur.id === sel.slice(1)) return cur;
        if (sel.startsWith(".") && cur.classList?.contains(sel.slice(1))) return cur;
        if (sel === "[data-router-term]" && cur.dataset?.routerTerm !== undefined) return cur;
        if (sel === "[data-router-nudge]" && cur.dataset?.routerNudge !== undefined) return cur;
        if (sel === "[data-chp-maint]" && cur.dataset?.chpMaint !== undefined) return cur;
        if (sel === "[data-act]" && cur.dataset?.act !== undefined) return cur;
        cur = cur.parentElement;
      }
      return null;
    },
    querySelector(sel) {
      if (this._qs[sel]) return this._qs[sel];
      const norm = sel.replace(/^:scope\s*>\s*/, "");
      for (const ch of this.children) {
        if (norm.startsWith(".") && ch.classList?.contains(norm.slice(1))) return ch;
        if (norm === "[data-router-term]" && ch.dataset?.routerTerm !== undefined) return ch;
        const deep = ch.querySelector?.(norm);
        if (deep) return deep;
      }
      if (this.id === "super-working" || this.classList?.contains("wk-wrap") || norm === "[data-router-term]" || norm === ".wk-health-extra" || norm === ".wk-t" || norm === ".wk-wrap" || norm === ".ack-paw, .react-svg") {
        return null;
      }
      const stub = makeEl(this.id + ":" + sel, "DIV");
      this._qs[sel] = stub;
      return stub;
    },
    querySelectorAll(sel) {
      const out = [];
      const walk = (n) => {
        for (const ch of n.children || []) {
          if (sel.startsWith(".") && ch.classList?.contains(sel.slice(1))) out.push(ch);
          walk(ch);
        }
      };
      walk(this);
      return out;
    },
    getBoundingClientRect() { return { top: 0, bottom: 40, left: 0, right: 320, width: 320, height: 40 }; },
    focus() {},
    blur() {},
    scrollIntoView() {},
    title: "",
  };
  el.classList = makeClassList(el);
  return el;
}

function parseTinyHtmlNode(html) {
  const s = String(html || "").trim();
  const root = makeEl("", "SPAN");
  const clsM = s.match(/^<\w+[^>]*class="([^"]*)"/);
  if (clsM) root.className = clsM[1];
  root._rawHtml = s;
  const aM = s.match(/<a\b[^>]*href="([^"]*)"[^>]*data-router-term="([^"]*)"[^>]*>([\s\S]*?)<\/a>/);
  if (aM) {
    const a = makeEl("", "A");
    a.className = (s.match(/<a\b[^>]*class="([^"]*)"/) || [])[1] || "";
    a.setAttribute("href", aM[1]);
    a.dataset.routerTerm = aM[2];
    a.textContent = aM[3].replace(/<[^>]+>/g, "");
    root.appendChild(a);
  }
  return root;
}

async function runSuite(label, appSrc, workerSrc) {
  const els = new Map();
  const getEl = (sel, tag = "DIV") => {
    const k = sel.startsWith("#") ? sel.slice(1) : sel;
    if (!els.has(k)) els.set(k, makeEl(k, tag));
    return els.get(k);
  };

  // Mount minimal DOM skeleton for Collie view, header, pending bar, and pane detail view.
  const vCollie = getEl("#v-collie", "SECTION");
  const viewer = makeEl("super-viewer", "DIV");
  const superThread = getEl("#super-thread", "DIV");
  const superWorking = getEl("#super-working", "DIV");
  superWorking.hidden = true;
  viewer.appendChild(superThread);
  viewer.appendChild(superWorking);
  vCollie.appendChild(viewer);

  const headBtn = getEl("#collie-head-btn", "BUTTON");
  const headPop = getEl("#collie-head-pop", "DIV");
  const stateHit = getEl("#collie-head-state-hit", "SPAN");
  const headDot = getEl("#collie-head-dot", "SPAN");
  const headHuman = getEl("#collie-head-human", "SPAN");
  stateHit.appendChild(headDot);
  stateHit.appendChild(headHuman);
  headBtn.appendChild(stateHit);
  getEl("#pending-wrap", "DIV").hidden = true;
  getEl("#pending-bar", "DIV");
  getEl("#pending-list", "DIV").hidden = true;
  getEl("#router-status", "SPAN");
  getEl("#router-kind", "SPAN");
  getEl("#router-queue", "SPAN");
  getEl("#router-ctx", "SPAN");
  getEl("#router-model", "SPAN");
  getEl("#collie-pending-bar", "DIV").hidden = true;
  getEl("#settings-pending-bar", "DIV").hidden = true;
  getEl("#peer-req-bar", "DIV").hidden = true;
  getEl("#super-jump", "BUTTON").hidden = true;
  getEl("#nav-collie-sub", "DIV");
  getEl("#nav-collie-dot", "SPAN");
  getEl("#nav-pending", "SPAN").hidden = true;
  getEl("#viewer", "DIV");
  getEl("#detail", "SECTION");
  getEl("#gone", "DIV").hidden = true;
  getEl("#log", "PRE");
  getEl("#thread", "DIV");
  getEl("#screen", "DIV");
  getEl("#input", "TEXTAREA");
  getEl("#mode-seg", "DIV").hidden = true;
  const modeChatBtn = makeEl("mode-chat", "BUTTON"); modeChatBtn.dataset.mode = "chat";
  const modeScreenBtn = makeEl("mode-screen", "BUTTON"); modeScreenBtn.dataset.mode = "screen";
  const modeLogBtn = makeEl("mode-log", "BUTTON"); modeLogBtn.dataset.mode = "log";
  getEl("#mode-seg").appendChild(modeChatBtn);
  getEl("#mode-seg").appendChild(modeScreenBtn);
  getEl("#mode-seg").appendChild(modeLogBtn);
  getEl("#toasts", "DIV");
  getEl("#worker-drawer", "ASIDE").hidden = true;
  getEl("#thread-drawer", "ASIDE").hidden = true;
  getEl("#file-view", "ASIDE").hidden = true;

  for (const [formSel, inputSel] of [
    ["#super-composer", "#super-input"],
    ["#composer", "#input"],
    ["#x-composer", "#x-input"],
    ["#td-composer", "#td-input"],
    ["#wd-composer", "#wd-input"],
  ]) {
    const f = getEl(formSel, "FORM");
    f._qs["textarea"] = getEl(inputSel, "TEXTAREA");
    f._qs[".send"] = makeEl(formSel + " .send", "BUTTON");
    f._qs[".files"] = makeEl(formSel + " .files");
    f._qs[".attach"] = makeEl(formSel + " .attach");
    f._qs['input[type="file"]'] = makeEl(formSel + " input[type=file]");
  }
  getEl("#re-draft")._qs[".re-t"] = makeEl("#re-draft .re-t");
  getEl("#re-draft")._qs["button"] = makeEl("#re-draft button");

  const storage = new Map([
    ["collie.devMode", "true"],
    ["collie.mode2", '"screen"'],
    ["collie.wdMode", '"screen"'],
  ]);
  const openedES = [];
  const docListeners = new Map();
  const winListeners = new Map();
  let askResponses = Object.create(null);

  const locationObj = {
    _hash: "#/collie",
    href: "http://127.0.0.1/#/collie",
    origin: "http://127.0.0.1",
    pathname: "/",
    search: "",
    get hash() { return this._hash; },
    set hash(v) {
      const next = String(v || "");
      if (next === this._hash) return;
      this._hash = next;
      this.href = this.origin + "/" + next;
      for (const fn of (winListeners.get("hashchange") || [])) fn({ type: "hashchange" });
    },
  };

  const doc = {
    documentElement: makeEl("html", "HTML"),
    body: makeEl("body", "BODY"),
    hidden: false,
    visibilityState: "visible",
    title: "Collie",
    activeElement: null,
    hasFocus: () => true,
    getElementById: (id) => getEl("#" + id),
    querySelector: (sel) => {
      if (sel.startsWith("#")) return getEl(sel);
      if (sel === "#mode-seg button") return modeChatBtn;
      return getEl(sel);
    },
    querySelectorAll: (sel) => {
      if (sel === "#mode-seg button") return [modeChatBtn, modeScreenBtn, modeLogBtn];
      return [];
    },
    addEventListener(t, fn) {
      if (!docListeners.has(t)) docListeners.set(t, []);
      docListeners.get(t).push(fn);
    },
    dispatchClick(target) {
      const ev = { target, button: 0, detail: 1, preventDefault() {}, stopPropagation() {} };
      for (const fn of (docListeners.get("click") || []).slice()) fn(ev);
      return ev;
    },
    removeEventListener() {},
    createElement(tag) {
      const t = String(tag || "DIV").toUpperCase();
      if (t === "TEMPLATE") {
        const tpl = makeEl("", "TEMPLATE");
        tpl.content = {
          get firstElementChild() { return tpl._parsed || null; },
          get children() { return tpl._parsed ? [tpl._parsed] : []; },
        };
        Object.defineProperty(tpl, "innerHTML", {
          get() { return tpl._raw || ""; },
          set(v) { tpl._raw = String(v || ""); tpl._parsed = parseTinyHtmlNode(tpl._raw); },
        });
        return tpl;
      }
      return makeEl("", t);
    },
    createDocumentFragment: () => makeEl("", "#FRAG"),
  };

  const sandbox = {
    document: doc,
    location: locationObj,
    history: { state: { collieIdx: 0 }, replaceState() {}, pushState() {} },
    navigator: { userAgent: "node", language: "zh-CN", languages: ["zh-CN"] },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => { storage.set(k, String(v)); },
      removeItem: (k) => { storage.delete(k); },
    },
    sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
    addEventListener(t, fn) {
      if (!winListeners.has(t)) winListeners.set(t, []);
      winListeners.get(t).push(fn);
    },
    removeEventListener() {},
    dispatchEvent() {},
    Event: class { constructor(t) { this.type = t; } },
    CustomEvent: class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
    setTimeout: () => 1,
    clearTimeout() {},
    setInterval: () => 1,
    clearInterval() {},
    requestAnimationFrame: (fn) => { fn(); return 1; },
    cancelAnimationFrame() {},
    ResizeObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    HTMLDialogElement: { prototype: {} },
    HTMLElement: { prototype: { popover: "", showPopover() {}, hidePopover() {} } },
    Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
    EventSource: class {
      constructor(url) { this.url = url; openedES.push(this); }
      close() {}
      addEventListener() {}
    },
    CSS: { escape: (s) => String(s), supports: () => true },
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    getSelection: () => ({ isCollapsed: true, toString: () => "" }),
    Blob, Uint8Array, TextEncoder, atob, AbortController, queueMicrotask,
    crypto: { randomUUID: () => "test-uuid" },
    isSecureContext: true,
    fetch: async (url) => {
      const m = String(url).match(/\/api\/panes\/([^/]+)\/ask/);
      if (m) {
        const pane = decodeURIComponent(m[1]);
        const body = askResponses[pane] || { asking: false };
        return { ok: true, status: 200, json: async () => body, text: async () => JSON.stringify(body), headers: { get: () => "" } };
      }
      return { ok: true, status: 200, json: async () => ({}), text: async () => "{}", headers: { get: () => "" } };
    },
    Date, URL, URLSearchParams, Map, Set, WeakMap, WeakSet, Promise, Error, RegExp, JSON, Math, Number, String, Boolean, Array, Object, Symbol, Intl, console,
    innerWidth: 1440,
    innerHeight: 900,
    devicePixelRatio: 1,
    performance: { now: () => 1000 },
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  sandbox.globalThis = sandbox;

  const hook = [
    "  window.__T = {",
    "    store, prefs,",
    "    setView(v) { view = v; },",
    "    getView: () => view,",
    "    getCurrent: () => current,",
    "    curMode: () => curMode(),",
    "    curWdMode: () => curWdMode(),",
    "    setMode: (m) => setMode(m),",
    "    getDetailPeekMode: () => detailPeekMode,",
    "    setDevMode(on) { store.set('devMode', !!on); },",
    "    setModePref(m) { mode = m; store.set('mode2', m); },",
    "    setState(s) { state = s; },",
    "    setSup(s) { sup = normSup(s); liveSuperSynced = true; hydratedFromCache = false; },",
    "    setNickname(n) { identityProfile.assistant_name = n; identityProfile.rev++; },",
    "    setAsk(pane, entry) { const m = pqAsksMap(); if (entry == null) m.delete(pane); else m.set(pane, entry); },",
    "    loadSuperAsk: (pane, force) => loadSuperAsk(pane, force),",
    "    isRouterBlockedNoAskCard: (r) => isRouterBlockedNoAskCard(r),",
    "    openRouterSession: (p) => openRouterSession(p),",
    "    openRouterTerminal: (p) => openRouterTerminal(p),",
    "    openPendingAskContext: (p) => openPendingAskContext(p),",
    "    openWorkerDrawer: (o) => openWorkerDrawer(o),",
    "    closeWorkerDrawer: (o) => closeWorkerDrawer(o),",
    "    switchWorkerMode: (m) => DrawerShell.switchWorkerMode(m),",
    "    renderSuper: () => renderSuper({ force: true }),",
    "    renderPendingBar: () => renderPendingBar({ skipJump: true }),",
    "    renderCollieHead: () => renderCollieHead(),",
    "    setSideCollapsed: (v, opts) => setSideCollapsed(v, opts),",
    "    syncWorking() { const wk = $('#super-working'); syncSuperWorkingRow(wk, $('#router-status'), sup.router || {}, chatEntries(), { immediate: true }, { wasWorking: !wk.hidden, wasSilentAck: false, prevBusy: wk.querySelector?.('.wk-t')?.textContent || '', drawerSideBySide: false, ensureLiveAnchor() {} }); },",
    "    route: () => route(),",
    "    mountAppWorkerIfRegistered,",
    "  };",
  ].join("\n");
  const marker = "  boot();\n})();";
  const instrumented = appSrc.replace(marker, hook + "\n})();");
  assert.notEqual(instrumented, appSrc, label + ": boot() marker found");

  const ctx = vm.createContext(sandbox);
  vm.runInContext(i18nSrc, ctx);
  vm.runInContext(instrumented, ctx, { filename: label });
  vm.runInContext(workerSrc, ctx, { filename: label + ":worker" });
  sandbox.__T.mountAppWorkerIfRegistered();
  const T = sandbox.__T;

  const ts = "2026-12-22T09:00:00Z";
  const oneMachine = [{ id: "", name: "local", local: true, online: true }];
  const routerBlockedAgent = { pane_id: "w1:p1", name: "collie", kind: "codex", status: "blocked", is_agent: true, cwd: "/repo", created_at: ts };
  const workerWorkingAgent = { pane_id: "w2:p1", name: "wk-1", kind: "claude", status: "working", is_agent: true, cwd: "/repo", created_at: ts };
  const workerBlockedAgent = { pane_id: "w3:p1", name: "wk-ask", kind: "claude", status: "blocked", is_agent: true, cwd: "/repo", created_at: ts };
  const plainShell = { pane_id: "sh1:p1", name: "zsh", kind: "", status: "shell", is_agent: false, cwd: "/repo", created_at: ts };

  // ── Case 0: Cold boot with devMode=true + historical localStorage mode2='screen' / wdMode='screen' still defaults Collie & worker sessions to chat ──
  assert.equal(T.prefs.devMode(), true, label + ": pre-seeded devMode=true loaded");
  assert.equal(T.store.get("mode2"), "screen", label + ": historical mode2='screen' present in localStorage");
  assert.equal(T.store.get("wdMode"), "screen", label + ": historical wdMode='screen' present in localStorage");
  T.setState({ ok: true, agents: [{ ...routerBlockedAgent, status: "working" }, workerWorkingAgent, workerBlockedAgent], shells: [plainShell], machines: oneMachine });
  T.setSup({
    router: { alive: true, status: "working", pane_id: "w1:p1", kind: "codex" },
    entries: [], pending: [], pinned: [],
    workers: [
      { name: "wk-1", pane_id: "w2:p1", kind: "claude", status: "working", created_at: ts },
      { name: "wk-ask", pane_id: "w3:p1", kind: "claude", status: "blocked", created_at: ts },
    ],
  });

  // Opening Collie via regular router-open ([data-chp-maint="router-open"] and [data-act="router-open"]) defaults to chat
  const bootMaintBtn = makeEl("boot-maint-router-open", "BUTTON");
  bootMaintBtn.dataset.chpMaint = "router-open";
  headPop.appendChild(bootMaintBtn);
  doc.dispatchClick(bootMaintBtn);
  assert.equal(locationObj.hash, "#/p/w1%3Ap1", label + ": cold-boot router-open navigates to router pane");
  assert.equal(T.curMode(), "chat", label + ": devMode + historical mode2='screen' still opens Collie session in chat");
  assert.equal(T.getDetailPeekMode(), "", label + ": regular router-open keeps detailPeekMode empty");

  // User manually switches to terminal inside Collie session, then opens a worker session -> worker still defaults to chat
  T.setMode("screen");
  assert.equal(T.curMode(), "screen", label + ": manual setMode('screen') inside session switches to terminal");
  locationObj.hash = "#/p/w2%3Ap1";
  assert.equal(T.curMode(), "chat", label + ": opening worker pane after manual screen switch resets default to chat");

  // Settings [data-act="router-open"] also opens Collie session in chat
  T.setMode("screen");
  assert.equal(T.curMode(), "screen", label + ": worker pane manually switched to terminal");
  const actRouterBtn = makeEl("settings-router-open", "BUTTON");
  actRouterBtn.dataset.act = "router-open";
  doc.dispatchClick(actRouterBtn);
  assert.equal(locationObj.hash, "#/p/w1%3Ap1", label + ": data-act=router-open navigates to router pane");
  assert.equal(T.curMode(), "chat", label + ": data-act=router-open opens Collie session in chat");

  // Plain non-agent shell still opens in terminal screen
  locationObj.hash = "#/p/sh1%3Ap1";
  assert.equal(T.curMode(), "screen", label + ": plain shell still defaults to terminal screen");

  // Worker drawer also ignores historical wdMode='screen' and manual screen switch across workers
  locationObj.hash = "#/collie";
  T.openWorkerDrawer({ worker: "wk-1", paneId: "w2:p1", immediate: true });
  assert.equal(T.curWdMode(), "chat", label + ": worker drawer defaults to chat despite devMode + historical wdMode='screen'");
  T.switchWorkerMode("screen");
  assert.equal(T.curWdMode(), "screen", label + ": manual switch inside worker drawer enters terminal screen");
  T.openWorkerDrawer({ worker: "wk-ask", paneId: "w3:p1", immediate: true });
  assert.equal(T.curWdMode(), "chat", label + ": switching to another worker resets worker drawer back to chat");
  T.closeWorkerDrawer({ immediate: true });

  sandbox.CollieI18n.setLang("zh", { persist: false, notify: false });
  T.setDevMode(false);
  T.setView("collie");
  T.setState({ ok: true, agents: [routerBlockedAgent, workerWorkingAgent], shells: [], machines: oneMachine });
  T.setSup({ router: { alive: true, status: "blocked", pane_id: "w1:p1", kind: "codex" }, entries: [], pending: [], pinned: [], workers: [] });

  // ── Case 1: blocked + asking:true -> #pending-wrap visible, NO duplicate bottom link or header trigger ──
  T.setAsk("w1:p1", { at: Date.now(), asking: true, a: { question: "Allow command?", choices: [{ label: "Yes", current: true }] }, loading: false, sending: false });
  T.renderPendingBar();
  T.syncWorking();
  T.renderCollieHead();

  assert.equal(getEl("#pending-wrap").hidden, false, label + ": asking:true keeps #pending-wrap visible");
  assert.equal(T.isRouterBlockedNoAskCard(), false, label + ": asking:true isRouterBlockedNoAskCard is false");
  assert.equal(superWorking.hidden, false, label + ": asking:true still shows blocked status row");
  assert.equal(superWorking.classList.contains("is-blocked-term"), false, label + ": asking:true must NOT set is-blocked-term");
  assert.equal(superWorking.querySelector(".wk-t").textContent, "Collie 在等你在电脑上确认", label + ": asking:true keeps original blocked copy");
  assert.equal(superWorking.querySelector("[data-router-term]"), null, label + ": asking:true must NOT render duplicate terminal link");
  assert.equal(stateHit.classList.contains("is-term-trig"), false, label + ": asking:true must NOT turn header state into term trigger");
  assert.equal(stateHit.hasAttribute("role"), false, label + ": asking:true header state has no button role");

  // Regular ask card on Router (devMode OFF) must NOT force screen on direct #/p/<routerPane>, openPendingAskContext, or router-open
  locationObj.hash = "#/p/w1%3Ap1";
  assert.equal(T.curMode(), "chat", label + ": non-devMode router with regular ask card opens in chat (no auto screen peek)");
  assert.equal(T.getDetailPeekMode(), "", label + ": regular ask card leaves detailPeekMode empty");
  locationObj.hash = "#/collie";
  T.openPendingAskContext("w1:p1");
  assert.equal(locationObj.hash, "#/p/w1%3Ap1", label + ": openPendingAskContext navigates to router pane");
  assert.equal(T.curMode(), "chat", label + ": openPendingAskContext for regular ask card enters chat instead of forcing terminal");
  locationObj.hash = "#/collie";
  T.setView("collie");

  // ── Case 2: /ask returns {asking:false} -> #pending-wrap hides, bottom link + topbar trigger appear ──
  askResponses["w1:p1"] = { asking: false };
  await T.loadSuperAsk("w1:p1", true);
  T.renderPendingBar();
  T.syncWorking();
  T.renderCollieHead();

  assert.equal(getEl("#pending-wrap").hidden, true, label + ": asking:false hides #pending-wrap");
  assert.equal(T.isRouterBlockedNoAskCard(), true, label + ": asking:false activates isRouterBlockedNoAskCard");
  assert.equal(superWorking.hidden, false, label + ": asking:false shows #super-working");
  assert.equal(superWorking.classList.contains("is-blocked-term"), true, label + ": asking:false adds is-blocked-term class");
  assert.equal(superWorking.querySelector(".wk-t").textContent, "Collie 正在终端等你确认", label + ": asking:false renders clear terminal guidance copy");
  const termLink = superWorking.querySelector("[data-router-term]");
  assert.ok(termLink, label + ": asking:false renders clickable [data-router-term] link");
  assert.equal(termLink.dataset.routerTerm, "w1:p1", label + ": term link carries router pane id");
  assert.equal(termLink.getAttribute("href"), "#/p/w1%3Ap1", label + ": term link has semantic pane href");
  assert.ok(termLink.textContent.includes("查看终端"), label + ": ZH term link label is 查看终端");

  assert.equal(stateHit.classList.contains("is-term-trig"), true, label + ": asking:false activates header .is-term-trig");
  assert.equal(stateHit.classList.contains("is-side-trig"), false, label + ": header .is-term-trig does not collide with .is-side-trig");
  assert.equal(headHuman.textContent, "等你确认", label + ": header status text remains 等你确认");
  assert.equal(stateHit.getAttribute("role"), "button", label + ": header term trigger sets role=button");
  assert.equal(stateHit.getAttribute("tabindex"), "0", label + ": header term trigger sets tabindex=0");
  assert.equal(stateHit.title, "等你确认 · 点击查看终端", label + ": ZH header term trigger tooltip");

  // EN locale parity + custom nickname binding
  sandbox.CollieI18n.setLang("en", { persist: false, notify: false });
  T.setNickname("Nova");
  T.syncWorking();
  T.renderCollieHead();
  assert.equal(superWorking.querySelector(".wk-t").textContent, "Nova is waiting in the terminal", label + ": EN custom nickname copy");
  assert.ok(superWorking.querySelector("[data-router-term]").textContent.includes("View terminal"), label + ": EN term link label");
  assert.equal(stateHit.title, "Needs input · Click to view terminal", label + ": EN header term trigger tooltip");

  sandbox.CollieI18n.setLang("zh", { persist: false, notify: false });
  T.setNickname("Collie");
  T.syncWorking();
  T.renderCollieHead();

  // Unrelated blocked worker with asking:true must NOT suppress router's blocked+asking:false direct entry
  T.setState({ ok: true, agents: [routerBlockedAgent, workerBlockedAgent], shells: [], machines: oneMachine });
  T.setAsk("w3:p1", { at: Date.now(), asking: true, a: { question: "Worker prompt?", choices: [{ label: "OK", current: true }] }, loading: false, sending: false });
  T.renderPendingBar();
  T.syncWorking();
  T.renderCollieHead();
  assert.equal(getEl("#pending-wrap").hidden, false, label + ": unrelated worker ask keeps #pending-wrap visible for worker");
  assert.equal(T.isRouterBlockedNoAskCard(), true, label + ": unrelated worker ask does NOT suppress router direct terminal entry");
  assert.ok(superWorking.querySelector("[data-router-term]"), label + ": router bottom terminal entry remains visible alongside worker ask");
  assert.equal(stateHit.classList.contains("is-term-trig"), true, label + ": router topbar terminal entry remains active alongside worker ask");
  T.setState({ ok: true, agents: [routerBlockedAgent, workerWorkingAgent], shells: [], machines: oneMachine });
  T.setAsk("w3:p1", null);

  // ── Case 3: Clicking bottom [data-router-term] opens Router terminal directly in screen mode (devMode OFF) ──
  openedES.length = 0;
  const termClick = superWorking.dispatch("click", { target: superWorking.querySelector("[data-router-term]"), button: 0, detail: 1 });
  assert.equal(termClick.defaultPrevented, true, label + ": clicking bottom terminal link intercepts and routes via openRouterTerminal");
  assert.equal(locationObj.hash, "#/p/w1%3Ap1", label + ": navigates to router pane hash");
  assert.equal(T.getView(), "pane", label + ": enters pane view");
  assert.equal(T.getCurrent(), "w1:p1", label + ": opens router pane");
  assert.equal(T.curMode(), "screen", label + ": enters screen mode directly with devMode OFF");
  assert.ok(openedES.some((es) => es.url.includes("/api/panes/w1%3Ap1/stream?mode=screen")), label + ": connects to screen stream");

  // ── Case 4: Clicking header #collie-head-state-hit opens Router terminal in screen mode even with devMode ON + mode=chat (without mutating mode2 pref) ──
  locationObj.hash = "#/collie";
  T.setView("collie");
  T.setDevMode(true);
  T.setModePref("chat");
  T.renderCollieHead();
  openedES.length = 0;

  // Clicking Collie title still leaves popover toggle intact
  const titleClick = headBtn.dispatch("click", { target: makeEl("plan-title", "SPAN"), button: 0, detail: 1 });
  assert.equal(titleClick.defaultPrevented, false, label + ": clicking Collie title preserves model popover");

  // Clicking header status opens Router terminal in screen mode without clobbering saved mode2="chat"
  const headClick = headBtn.dispatch("click", { target: headHuman, button: 0, detail: 1 });
  assert.equal(headClick.defaultPrevented, true, label + ": clicking header blocked state cancels model popover");
  assert.equal(locationObj.hash, "#/p/w1%3Ap1", label + ": header click navigates to router pane");
  assert.equal(T.curMode(), "screen", label + ": devMode ON + mode=chat still enters screen peek directly");
  assert.equal(T.store.get("mode2"), "chat", label + ": devMode saved mode2 preference stays untouched");

  // Keyboard Enter on header state trigger also opens Router terminal
  locationObj.hash = "#/collie";
  T.setView("collie");
  T.renderCollieHead();
  const keyEv = stateHit.dispatch("keydown", { target: stateHit, key: "Enter" });
  assert.equal(keyEv.defaultPrevented, true, label + ": Enter on header state trigger activates terminal open");
  assert.equal(locationObj.hash, "#/p/w1%3Ap1", label + ": keyboard Enter navigates to router pane");
  assert.equal(T.curMode(), "screen", label + ": keyboard Enter opens screen view");

  // Regular header maintenance "router-open" opens chat (NOT emergency terminal), and returns to chat if already peeking screen
  const maintBtn = makeEl("maint-router-open", "BUTTON");
  maintBtn.dataset.chpMaint = "router-open";
  headPop.appendChild(maintBtn);
  doc.dispatchClick(maintBtn);
  assert.equal(locationObj.hash, "#/p/w1%3Ap1", label + ": data-chp-maint=router-open stays on router pane");
  assert.equal(T.curMode(), "chat", label + ": data-chp-maint=router-open switches active screen peek back to chat");
  locationObj.hash = "#/collie";
  T.setView("collie");
  T.setModePref("screen");
  doc.dispatchClick(maintBtn);
  assert.equal(locationObj.hash, "#/p/w1%3Ap1", label + ": data-chp-maint=router-open from collie navigates to router pane");
  assert.equal(T.curMode(), "chat", label + ": data-chp-maint=router-open enters chat even when blocked without ask card and mode2='screen'");

  // Mobile 390px viewport keeps .is-term-trig active (unlike desktop-only .is-side-trig)
  locationObj.hash = "#/collie";
  T.setView("collie");
  sandbox.innerWidth = 390;
  T.renderCollieHead();
  assert.equal(stateHit.classList.contains("is-term-trig"), true, label + ": mobile 390px keeps header term trigger active");
  sandbox.innerWidth = 1440;

  // ── Case 5: Transition to working & idle leaves ZERO residue ──
  T.setState({ ok: true, agents: [{ ...routerBlockedAgent, status: "working" }, workerWorkingAgent], shells: [], machines: oneMachine });
  T.setSup({ router: { alive: true, status: "working", pane_id: "w1:p1", turn_kind: "chat", kind: "codex" }, entries: [], pending: [], pinned: [], workers: [] });
  T.syncWorking();
  T.renderCollieHead();
  assert.equal(T.isRouterBlockedNoAskCard(), false, label + ": working state clears isRouterBlockedNoAskCard");
  assert.equal(superWorking.classList.contains("is-blocked-term"), false, label + ": working state removes is-blocked-term");
  assert.equal(superWorking.querySelector("[data-router-term]"), null, label + ": working state has no leftover terminal link");
  assert.equal(stateHit.classList.contains("is-term-trig"), false, label + ": working state clears header .is-term-trig");
  assert.equal(stateHit.hasAttribute("role"), false, label + ": working state removes header button role");

  T.setState({ ok: true, agents: [{ ...routerBlockedAgent, status: "idle" }], shells: [], machines: oneMachine });
  T.setSup({ router: { alive: true, status: "idle", pane_id: "w1:p1", kind: "codex" }, entries: [], pending: [], pinned: [], workers: [] });
  T.syncWorking();
  T.renderCollieHead();
  assert.equal(superWorking.hidden, true, label + ": idle state hides #super-working");
  assert.equal(superWorking.querySelector("[data-router-term]"), null, label + ": idle state leaves no terminal link residue");
  assert.equal(stateHit.classList.contains("is-term-trig"), false, label + ": idle state clears header .is-term-trig");
  assert.equal(stateHit.hasAttribute("role"), false, label + ": idle state leaves no role residue");
  assert.equal(stateHit.title, "", label + ": idle state clears title");
}

(async () => {
  await runSuite("web/app.js", webAppSrc, webWorkerSrc);
  await runSuite("docs/demo/app.js", demoAppSrc, demoWorkerSrc);
  console.log("ROUTER_BLOCKED_DIRECT_ENTRY_OK");
})().catch((err) => { console.error(err); process.exit(1); });
`

	out, err := runNodeScript(t, "", script, webAppPath, demoAppPath, webWorkerPath, demoWorkerPath)
	if err != nil {
		t.Fatalf("router blocked entry node test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "ROUTER_BLOCKED_DIRECT_ENTRY_OK") {
		t.Fatalf("missing completion marker:\n%s", string(out))
	}
}
