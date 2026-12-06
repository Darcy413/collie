package collie

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestSidebarErrorWorkerRetire locks the quiet terminal-error sidebar behavior:
//   - a worker whose last turn died on a terminal API error (status "error")
//     immediately drops quietly out of 工作中 into 散养的 without waiting to be
//     read or superseded (except when its pane or worker drawer is currently open);
//   - the card under 散养的 renders as a calm neutral row (no red wash, no glaring
//     red error subline) with a small red dot, gentle gray badge, concise prompt
//     ("已中断，点开查看" / "Interrupted · click to view"), and full last_error
//     preserved in tooltips and drawer/timeline;
//   - "retrying" is NOT terminal and stays in 工作中.
func TestSidebarErrorWorkerRetire(t *testing.T) {
	requireNode(t)

	script := `
const fs = require("fs");
const vm = require("vm");
const assert = require("assert/strict");

const i18nSrc = fs.readFileSync("web/i18n.js", "utf8");
const appSrc = require("./scripts/web-bundle.cjs").readWebAppJS();
const cssSrc = require("./scripts/web-bundle.cjs").readWebAppCSS();
const demoAppSrc = fs.readFileSync("docs/demo/app.js", "utf8");
const demoCssSrc = fs.readFileSync("docs/demo/app.css", "utf8");

function makeClassList() {
  const set = new Set();
  return {
    add(...cs) { cs.forEach((c) => { if (c) set.add(c); }); },
    remove(...cs) { cs.forEach((c) => set.delete(c)); },
    toggle(c, force) {
      const on = force === undefined ? !set.has(c) : !!force;
      if (on) set.add(c); else set.delete(c);
      return on;
    },
    contains(c) { return set.has(c); },
    toString() { return [...set].join(" "); },
  };
}
function makeEl(id, tag = "DIV") {
  const attrs = new Map();
  const styles = new Map();
  let _html = "";
  let _text = "";
  const cl = makeClassList();
  const el = {
    id, tagName: tag, localName: tag.toLowerCase(), nodeType: 1,
    hidden: false, disabled: false, checked: false, open: true, inert: false, tabIndex: 0,
    value: "", title: "", href: "",
    get innerHTML() { return _html; },
    set innerHTML(v) { _html = String(v); },
    get textContent() { return _text; },
    set textContent(v) { _text = String(v); },
    get className() { return cl.toString(); },
    set className(v) {
      for (const c of cl.toString().split(/\s+/).filter(Boolean)) cl.remove(c);
      for (const c of String(v || "").split(/\s+/).filter(Boolean)) cl.add(c);
    },
    style: {
      transform: "", opacity: "", transition: "", top: "", left: "", right: "", width: "", height: "",
      setProperty(k, v) { styles.set(k, String(v)); },
      getPropertyValue(k) { return styles.get(k) || ""; },
      removeProperty(k) { styles.delete(k); },
    },
    dataset: {}, classList: cl, children: [], selectedOptions: [], options: [],
    scrollTop: 0, scrollHeight: 1200, clientHeight: 600, scrollWidth: 400, clientWidth: 400,
    offsetWidth: 400, offsetHeight: 98, offsetParent: {}, isConnected: true,
    _qs: {}, _qsa: {},
    addEventListener() {}, removeEventListener() {},
    dispatch(t, ev = {}) {
      const e = { type: t, target: el, currentTarget: el, defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, composedPath: () => [el], ...ev };
      return e;
    },
    querySelector(sel) { if (el._qs[sel]) return el._qs[sel]; const c = makeEl(id + ":" + sel); el._qs[sel] = c; return c; },
    querySelectorAll(sel) { return el._qsa[sel] || []; },
    setAttribute(k, v) { attrs.set(k, String(v)); if (k === "href") el.href = String(v); if (k === "title") el.title = String(v); },
    getAttribute(k) { return attrs.get(k) ?? ""; },
    removeAttribute(k) { attrs.delete(k); },
    hasAttribute(k) { return attrs.has(k); },
    toggleAttribute(k, force) { const on = force === undefined ? !attrs.has(k) : !!force; if (on) attrs.set(k, ""); else attrs.delete(k); return on; },
    closest() { return null; }, contains(n) { return n === el || el.children.includes(n); },
    append(...ns) { for (const n of ns) if (n) { n.parentNode = el; el.children.push(n); } },
    appendChild(c) { c.parentNode = el; el.children.push(c); return c; },
    remove() { if (el.parentNode) el.parentNode.children = el.parentNode.children.filter((x) => x !== el); },
    after() {}, focus() {}, blur() {}, click() {}, scrollIntoView() {},
    showModal() { el.open = true; }, close() { el.open = false; },
    getBoundingClientRect() { return { top: 0, bottom: 40, left: 0, right: 300, width: 300, height: 40 }; },
  };
  for (const _k of ["parentNode", "parentElement"]) Object.defineProperty(el, _k, Object.prototype.hasOwnProperty.call(el, _k) ? { enumerable: false } : { value: null, writable: true, enumerable: false, configurable: true });
  Object.defineProperty(el, Symbol.for("nodejs.util.inspect.custom"), { value: () => "<DomNode " + (el.tagName || "") + (el.id ? "#" + el.id : "") + ">", enumerable: false, configurable: true });
  return el;
}
const bySel = new Map();
function getEl(sel) {
  if (!bySel.has(sel)) {
    const el = makeEl(sel);
    el.parentElement = makeEl(sel + ":parent");
    bySel.set(sel, el);
  }
  return bySel.get(sel);
}
for (const [formSel, inputSel] of [["#super-composer", "#super-input"], ["#composer", "#input"], ["#x-composer", "#x-input"], ["#td-composer", "#td-input"], ["#wd-composer", "#wd-input"]]) {
  const f = getEl(formSel);
  f._qs["textarea"] = getEl(inputSel);
  f._qs[".send"] = makeEl(formSel + " .send");
  f._qs[".files"] = makeEl(formSel + " .files");
  f._qs[".attach"] = makeEl(formSel + " .attach");
  f._qs['input[type="file"]'] = makeEl(formSel + " input[type=file]");
}
getEl("#re-draft")._qs[".re-t"] = makeEl("#re-draft .re-t");
getEl("#re-draft")._qs["button"] = makeEl("#re-draft button");
for (const hid of ["#super-search", "#file-view", "#thread-drawer", "#worker-drawer", "#worker-scrim", "#collie-head-pop"]) getEl(hid).hidden = true;

const storage = new Map();
const doc = {
  documentElement: makeEl("html"),
  body: makeEl("body"),
  hidden: false,
  activeElement: null,
  hasFocus: () => true,
  createElement: (tag) => makeEl(tag, tag.toUpperCase()),
  createDocumentFragment: () => makeEl("frag", "FRAGMENT"),
  getElementById: (id) => getEl("#" + id),
  querySelector: (sel) => (sel === "dialog[open]" ? null : getEl(sel)),
  querySelectorAll: () => [],
  addEventListener() {}, removeEventListener() {},
};
const ctx = {
  console, Math, Date, JSON, Set, Map, RegExp, Error, Promise, URL, URLSearchParams, Object, Array, Number, String, Boolean, Intl,
  setTimeout: () => 1, clearTimeout() {}, setInterval: () => 1, clearInterval() {}, queueMicrotask,
  requestAnimationFrame: (fn) => { fn(Date.now()); return 1; },
  cancelAnimationFrame() {},
  document: doc,
  location: { hash: "#/collie", origin: "http://127.0.0.1:7788", href: "http://127.0.0.1:7788/#/collie", pathname: "/", search: "" },
  history: { state: null, pushState() {}, replaceState(_, __, u) { if (typeof u === "string" && u.startsWith("#")) ctx.location.hash = u; }, back() {} },
  navigator: { platform: "MacIntel", language: "zh-CN", languages: ["zh-CN"], clipboard: { writeText: async () => {} } },
  isSecureContext: true, innerWidth: 1440, innerHeight: 900,
  visualViewport: { height: 900, offsetTop: 0, addEventListener() {} },
  CSS: { escape: (s) => String(s), supports: () => true },
  HTMLDialogElement: { prototype: {} },
  Blob, Uint8Array, TextEncoder, TextDecoder, atob, AbortController,
  crypto: { randomUUID: () => "err-retire-uuid" },
  performance: { now: () => 1000 },
  Event: class Event { constructor(t) { this.type = t; } },
  CustomEvent: class CustomEvent { constructor(t, d) { this.type = t; this.detail = d?.detail; } },
  ResizeObserver: class { observe() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  IntersectionObserver: class { observe() {} disconnect() {} },
  EventSource: class { addEventListener() {} close() {} },
  Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
  localStorage: { getItem: (k) => (storage.has(k) ? storage.get(k) : null), setItem: (k, v) => storage.set(k, String(v)), removeItem: (k) => storage.delete(k) },
  matchMedia: () => ({ matches: false, addEventListener() {} }),
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  getSelection: () => ({ isCollapsed: true, toString: () => "" }),
  addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  fetch: async () => ({ ok: true, status: 200, json: async () => ({ ok: true, settings: {}, hooks: [], plugins: [], entries: [] }) }),
};
ctx.window = ctx;
ctx.globalThis = ctx;

vm.runInNewContext(i18nSrc, ctx, { filename: "web/i18n.js" });
const marker = "  boot();\n})();";
const hook = [
  "  globalThis.__T = {",
  "    setState: (s) => { state = s; },",
  "    setSup: (s) => { sup = normSup(s); },",
  "    setExt: (e) => { ext = e; },",
  "    setView: (v, cur) => { view = v; current = cur === undefined ? null : cur; },",
  "    renderSide,",
  "    markHerdSeenForPane,",
  "    openWorkerDrawer,",
  "    closeWorkerDrawer,",
  "  };",
  "})();",
].join("\n");
vm.runInNewContext(appSrc.replace(marker, hook), ctx, { filename: "web/app.js" });
const T = ctx.__T;
const I = ctx.CollieI18n;

const hrefIds = (html) => [...String(html || "").matchAll(/href="#\/[pxh]\/([^"]+)"/g)].map((m) => decodeURIComponent(m[1]));
const rowOf = (html, pane) => String(html || "").match(new RegExp("<li[^>]*>(?:(?!</li>)[\\s\\S])*" + pane.replace(":", "%3A") + "(?:(?!</li>)[\\s\\S])*</li>"))?.[0] || "";

const base = Date.parse("2026-12-05T10:00:00Z");
const ts = (min) => new Date(base + min * 60000).toISOString();
const ERR = "exceeded retry limit, last status: 429 Too Many Requests";

const errAgent = { pane_id: "w2:p1", name: "wk-err", kind: "codex", status: "idle", is_agent: true, cwd: "/tmp/api", created_at: ts(10), topic: "issue token" };
const errWorker = { name: "wk-err", kind: "codex", pane_id: "w2:p1", status: "error", ended: false, created_at: ts(10), topic: "issue token", last_error: ERR, task: "issue write token" };
const routerAgent = { pane_id: "w1:p1", name: "collie", kind: "claude", status: "idle", is_agent: true, cwd: "/tmp/router" };
const machines = [{ id: "", name: "devbox", local: true, online: true }];

const render = (agents, workers) => {
  T.setState({ ok: true, agents, shells: [], machines });
  T.setSup({ router: { status: "idle", alive: true }, entries: [], workers });
  T.setExt([]);
  T.renderSide();
  return { live: getEl("#live-list").innerHTML, recent: getEl("#recent-list").innerHTML, rail: getEl("#rail-live").innerHTML };
};

// ── 1) Terminal error worker drops straight & quietly into 散养的 (even unread, no successor) ──
let r = render([routerAgent, errAgent], [errWorker]);
assert.deepEqual(hrefIds(r.live), [], "terminal error worker leaves 工作中 immediately");
assert.deepEqual(hrefIds(r.rail), [], "terminal error worker leaves the icon rail too");
assert.deepEqual(hrefIds(r.recent), ["w2:p1"], "terminal error worker lands quietly under 散养的");

const quietRow = rowOf(r.recent, "w2:p1");
assert.ok(quietRow.includes("item-st-badge is-error"), "row keeps gentle status badge: " + quietRow);
assert.ok(quietRow.includes('class="dot error"'), "row keeps small red dot indicator: " + quietRow);
assert.ok(!quietRow.includes("is-err-danger"), "row drops glaring red error subline class: " + quietRow);
assert.ok(quietRow.includes('<div class="sub" title="' + ERR + '">已中断，点开查看</div>'), "subline shows concise prompt while preserving full last_error in tooltip: " + quietRow);
assert.ok(quietRow.includes('title="') && quietRow.includes(ERR), "card/dot tooltips preserve full last_error");

// English locale parity for concise interrupted subline
I.setLang("en");
r = render([routerAgent, errAgent], [errWorker]);
assert.ok(rowOf(r.recent, "w2:p1").includes(">Interrupted · click to view</div>"), "EN subline shows concise interrupted prompt");
I.setLang("zh");

// ── 2) "retrying" is still running: stays in 工作中 (even after being read) ──
const retryAgent = { ...errAgent, pane_id: "w3:p1", name: "wk-retry", created_at: ts(11) };
const retryWorker = { ...errWorker, name: "wk-retry", pane_id: "w3:p1", status: "retrying", created_at: ts(11) };
r = render([routerAgent, errAgent, retryAgent], [errWorker, retryWorker]);
T.markHerdSeenForPane("w3:p1");
T.renderSide();
assert.deepEqual(hrefIds(getEl("#live-list").innerHTML), ["w3:p1"], "retrying worker stays in 工作中 while terminal error stays in 散养的");
assert.deepEqual(hrefIds(getEl("#rail-live").innerHTML), ["w3:p1"], "retrying worker stays in icon rail");
assert.ok(rowOf(getEl("#live-list").innerHTML, "w3:p1").includes("sub is-err") && rowOf(getEl("#live-list").innerHTML, "w3:p1").includes(ERR), "retrying row still surfaces retry reason");

// ── 3) Exceptions: currently open pane or worker drawer keeps its row in 工作中 until closed ──
T.setView("pane", "w2:p1");
T.renderSide();
assert.ok(hrefIds(getEl("#live-list").innerHTML).includes("w2:p1"), "currently open error pane stays in 工作中");
assert.ok(!hrefIds(getEl("#recent-list").innerHTML).includes("w2:p1"), "currently open error pane is not duplicated under 散养的");
T.setView("collie", null);

T.openWorkerDrawer({ worker: "wk-err", immediate: true });
T.renderSide();
assert.ok(hrefIds(getEl("#live-list").innerHTML).includes("w2:p1"), "error worker stays in 工作中 while its drawer is open");
T.closeWorkerDrawer({ immediate: true });
T.renderSide();
assert.ok(!hrefIds(getEl("#live-list").innerHTML).includes("w2:p1"), "error worker returns quietly to 散养的 after drawer closes");
assert.ok(hrefIds(getEl("#recent-list").innerHTML).includes("w2:p1"), "error worker stays reviewable under 散养的 after drawer closes");

// ── 4) CSS + generated docs/demo bundles stay synced (no red row wash, calm gray badge) ──
for (const [name, css] of [["web/app.css", cssSrc], ["docs/demo/app.css", demoCssSrc]]) {
  const errRow = css.match(/\.item\.is-error\s*\{([^}]*)\}/);
  const errHover = css.match(/\.item\.is-error:hover\s*\{([^}]*)\}/);
  const errBadge = css.match(/\.item \.name \.item-st-badge\.is-error\s*\{([^}]*)\}/);
  assert.ok(errRow && errRow[1].includes("background: transparent") && !errRow[1].includes("danger-soft"), name + ": .item.is-error must be neutral");
  assert.ok(errHover && errHover[1].includes("var(--bg-3)") && !errHover[1].includes("danger-soft"), name + ": .item.is-error:hover must be neutral");
  assert.ok(errBadge && errBadge[1].includes("var(--fg-3)") && errBadge[1].includes("var(--bg-2)") && !errBadge[1].includes("danger"), name + ": .item-st-badge.is-error must be gentle gray");
}
assert.ok(demoAppSrc.includes("shouldRetireErrorWorker") && demoAppSrc.includes("side.errInterruptedSub"), "docs/demo/app.js synced with quiet error retirement");
assert.ok(!demoAppSrc.includes("ERR_TAKEOVER_STATUS"), "obsolete ERR_TAKEOVER_STATUS removed from docs/demo/app.js");

console.log("OK: terminal error cards quietly drop into 散养的 with neutral styling while retrying/open items stay in 工作中");
`
	out, err := runNodeTest(t, filepath.Join("..", ".."), script)
	if err != nil {
		t.Fatalf("sidebar error worker retire test failed: %v\n%s", err, string(out))
	}
	t.Logf("%s", string(out))
}

// TestSuperSpawnAutoStopsSameTopicErrorWorkers verifies that when the router
// spawns a new relay worker on the same normalized topic, lingering terminal
// "error" workers on that topic are deterministically auto-stopped while
// unrelated topics, non-error workers, untagged spawns, non-router spawns, and
// failed spawns are left untouched.
func TestSuperSpawnAutoStopsSameTopicErrorWorkers(t *testing.T) {
	t.Parallel()
	now := time.Now()

	t.Run("stops_same_normalized_topic_error_workers_only", func(t *testing.T) {
		t.Parallel()
		mock := &livenessMockHerdr{
			panes: []livenessMockPane{
				{name: "wk-err-1", paneID: "ws-err-1:p1", wsID: "ws-err-1", kind: "codex", status: "idle", cwd: "/tmp/repo"},
				{name: "wk-err-2", paneID: "ws-err-2:p1", wsID: "ws-err-2", kind: "codex", status: "idle", cwd: "/tmp/repo"},
				{name: "wk-other-topic", paneID: "ws-other:p1", wsID: "ws-other", kind: "codex", status: "idle", cwd: "/tmp/repo"},
				{name: "wk-retrying", paneID: "ws-retry:p1", wsID: "ws-retry", kind: "codex", status: "idle", cwd: "/tmp/repo"},
				{name: "wk-working", paneID: "ws-work:p1", wsID: "ws-work", kind: "claude", status: "working", cwd: "/tmp/repo"},
			},
		}
		srv, sp := newLivenessTestEnv(t, mock)
		sp.mu.Lock()
		sp.st.Workers["wk-err-1"] = &Worker{
			Name: "wk-err-1", Kind: "codex", Cwd: srv.home, Thread: mainThread,
			PaneID: "ws-err-1:p1", WorkspaceID: "ws-err-1", Topic: "Write Token",
			CreatedBy: routerName, CreatedAt: now.Add(-5 * time.Minute),
			Status: "error", LastError: "exceeded retry limit, last status: 429 Too Many Requests",
		}
		sp.st.Workers["wk-err-2"] = &Worker{
			Name: "wk-err-2", Kind: "codex", Cwd: srv.home, Thread: mainThread,
			PaneID: "ws-err-2:p1", WorkspaceID: "ws-err-2", Topic: "  write   token ",
			CreatedBy: routerName, CreatedAt: now.Add(-3 * time.Minute),
			Status: "error", LastError: "API Error: 503",
		}
		sp.st.Workers["wk-other-topic"] = &Worker{
			Name: "wk-other-topic", Kind: "codex", Cwd: srv.home, Thread: mainThread,
			PaneID: "ws-other:p1", WorkspaceID: "ws-other", Topic: "Other Topic",
			CreatedBy: routerName, CreatedAt: now.Add(-4 * time.Minute),
			Status: "error", LastError: "API Error: 503",
		}
		sp.st.Workers["wk-retrying"] = &Worker{
			Name: "wk-retrying", Kind: "codex", Cwd: srv.home, Thread: mainThread,
			PaneID: "ws-retry:p1", WorkspaceID: "ws-retry", Topic: "write token",
			CreatedBy: routerName, CreatedAt: now.Add(-2 * time.Minute),
			Status: "retrying", LastError: "429 Too Many Requests",
		}
		sp.st.Workers["wk-working"] = &Worker{
			Name: "wk-working", Kind: "claude", Cwd: srv.home, Thread: mainThread,
			PaneID: "ws-work:p1", WorkspaceID: "ws-work", Topic: "write token",
			CreatedBy: routerName, CreatedAt: now.Add(-1 * time.Minute),
			Status: "working",
		}
		sp.mu.Unlock()

		rec := callSuperSpawn(t, srv, map[string]any{
			"name":  "wk-relay",
			"kind":  "claude",
			"cwd":   srv.home,
			"task":  "take over write token implementation",
			"topic": "  WRITE   token  ",
		})
		if rec.Code != 202 {
			t.Fatalf("relay superSpawn status=%d body=%s, want 202", rec.Code, rec.Body.String())
		}

		// Cleanup now runs asynchronously after the spawn is acknowledged and its
		// brief delivered, so wait for it instead of assuming it finished inline.
		waitUntil(t, 5*time.Second, "superseded same-topic error workers auto-stopped", func() bool {
			sp.mu.Lock()
			defer sp.mu.Unlock()
			for _, name := range []string{"wk-err-1", "wk-err-2"} {
				w := sp.st.Workers[name]
				if w == nil || !w.Stopped || !w.Ended || w.Status != "gone" || w.PaneID != "" || w.WorkspaceID != "" {
					return false
				}
			}
			return true
		})

		sp.mu.Lock()
		for _, stoppedName := range []string{"wk-err-1", "wk-err-2"} {
			w := sp.st.Workers[stoppedName]
			if !w.Stopped || !w.Ended || w.Status != "gone" || w.PaneID != "" || w.WorkspaceID != "" {
				sp.mu.Unlock()
				t.Fatalf("old same-topic error worker %s must be auto-stopped, got %+v", stoppedName, w)
			}
		}
		for _, keptName := range []string{"wk-other-topic", "wk-retrying", "wk-working", "wk-relay"} {
			w := sp.st.Workers[keptName]
			if w == nil || w.Stopped || w.Ended {
				sp.mu.Unlock()
				t.Fatalf("worker %s must remain untouched, got %+v", keptName, w)
			}
		}
		sp.mu.Unlock()

		mock.mu.Lock()
		closed := append([]string(nil), mock.closedWS...)
		mock.mu.Unlock()
		if !slices.Contains(closed, "ws-err-1") || !slices.Contains(closed, "ws-err-2") {
			t.Fatalf("expected ws-err-1 and ws-err-2 closed via workspace.close, got %v", closed)
		}
		for _, keptWS := range []string{"ws-other", "ws-retry", "ws-work"} {
			if slices.Contains(closed, keptWS) {
				t.Fatalf("unexpected workspace.close for %s: %v", keptWS, closed)
			}
		}
	})

	t.Run("guards_untagged_failed_and_non_router_spawns", func(t *testing.T) {
		t.Parallel()
		failStart := false
		mock := &livenessMockHerdr{
			panes: []livenessMockPane{
				{name: "wk-untagged-err", paneID: "ws-u:p1", wsID: "ws-u", kind: "codex", status: "idle", cwd: "/tmp/repo"},
				{name: "wk-topic-err", paneID: "ws-t:p1", wsID: "ws-t", kind: "codex", status: "idle", cwd: "/tmp/repo"},
			},
			onAgentStart: func(m *livenessMockHerdr, params map[string]any) (any, error) {
				if failStart {
					// Non-HerdrError breaks out of startAgentWithAnchor's retry loop
					// immediately, so the spawn handler can report the 502 within its
					// wait window (a retryable HerdrError would keep retrying past it).
					return nil, fmt.Errorf("boom")
				}
				pid, _ := params["pane_id"].(string)
				name, _ := params["name"].(string)
				kind, _ := params["kind"].(string)
				m.mu.Lock()
				for i := range m.panes {
					if m.panes[i].paneID == pid {
						m.panes[i].name = name
						m.panes[i].kind = kind
						m.panes[i].status = "idle"
					}
				}
				m.mu.Unlock()
				return map[string]any{"ok": true}, nil
			},
		}
		srv, sp := newLivenessTestEnv(t, mock)
		sp.mu.Lock()
		sp.st.Workers["wk-untagged-err"] = &Worker{
			Name: "wk-untagged-err", Kind: "codex", Cwd: srv.home, Thread: mainThread,
			PaneID: "ws-u:p1", WorkspaceID: "ws-u", Topic: "",
			CreatedBy: routerName, CreatedAt: now.Add(-5 * time.Minute), Status: "error", LastError: "boom",
		}
		sp.st.Workers["wk-topic-err"] = &Worker{
			Name: "wk-topic-err", Kind: "codex", Cwd: srv.home, Thread: mainThread,
			PaneID: "ws-t:p1", WorkspaceID: "ws-t", Topic: "deploy fix",
			CreatedBy: routerName, CreatedAt: now.Add(-5 * time.Minute), Status: "error", LastError: "boom",
		}
		sp.mu.Unlock()

		// 1) Untagged spawn must NOT stop untagged error worker.
		rec1 := callSuperSpawn(t, srv, map[string]any{
			"name": "wk-untagged-new", "kind": "claude", "cwd": srv.home, "task": "unrelated task",
		})
		if rec1.Code != 202 {
			t.Fatalf("untagged spawn status=%d body=%s", rec1.Code, rec1.Body.String())
		}

		// 2) Non-router spawn on same topic must NOT stop router's error worker.
		rec2 := callSuperSpawn(t, srv, map[string]any{
			"name": "wk-sub", "kind": "claude", "cwd": srv.home, "task": "helper", "topic": "deploy fix", "by": "helper-owner",
		})
		if rec2.Code != 202 {
			t.Fatalf("non-router spawn status=%d body=%s", rec2.Code, rec2.Body.String())
		}

		// 3) Failed router spawn on same topic must NOT stop the old error worker.
		failStart = true
		rec3 := callSuperSpawn(t, srv, map[string]any{
			"name": "wk-relay-fail", "kind": "claude", "cwd": srv.home, "task": "retry deploy fix", "topic": "deploy fix",
		})
		if rec3.Code != 502 {
			t.Fatalf("failed relay spawn status=%d body=%s, want 502", rec3.Code, rec3.Body.String())
		}

		sp.mu.Lock()
		for _, name := range []string{"wk-untagged-err", "wk-topic-err"} {
			w := sp.st.Workers[name]
			if w.Stopped || w.Ended || w.Status != "error" {
				sp.mu.Unlock()
				t.Fatalf("guard violated: worker %s should still be untouched error, got %+v", name, w)
			}
		}
		sp.mu.Unlock()
	})
}
