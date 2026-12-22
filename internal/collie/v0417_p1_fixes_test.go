package collie

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestV0417P1BackendQuotaTriggerAndTruncatedEndedFlag(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC)
	resetLater := now.Add(6 * time.Hour).Format(time.RFC3339)
	snap := QuotaSnapshot{
		UpdatedAt: now.Format(time.RFC3339),
		Agents: []AgentQuota{
			{
				Kind:   "agy",
				Name:   "Antigravity",
				Status: "ok",
				Pools: []QuotaPool{
					{
						Group:  "Gemini",
						Models: []string{"gemini-4-neon-high"},
						Windows: []QuotaWindow{
							{ID: "5h", Label: "5 小时", RemainingPct: 74, ResetsAt: &resetLater},
							{ID: "weekly", Label: "周额度", RemainingPct: 66, ResetsAt: &resetLater},
						},
					},
					{
						Group:  "Claude / GPT",
						Models: []string{"claude-sonnet-4-6"},
						Windows: []QuotaWindow{
							{ID: "5h", Label: "5 小时", RemainingPct: 100},
							{ID: "weekly", Label: "周额度", RemainingPct: 0, Over: true, ResetsAt: &resetLater},
						},
					},
				},
			},
			{
				Kind:   "claude",
				Name:   "Claude Code",
				Status: "ok",
				Pools: []QuotaPool{
					{
						Windows: []QuotaWindow{
							{ID: "5h", Label: "5 小时", RemainingPct: 14, ResetsAt: &resetLater},
						},
					},
				},
			},
			{
				Kind:   "codex",
				Name:   "Codex",
				Status: "degraded",
			},
		},
	}

	// 1) Model-scoped Gemini router (66% normal) + dispatch bar claude (14% low)
	s1 := snap
	projectQuotaDisplay(&s1, now, []string{"gemini-4-neon-high", "claude-sonnet-4-6"})
	trGemini := projectQuotaTrigger(&s1, now, "agy", "gemini-4-neon-high", false)
	if trGemini == nil || trGemini.Min != 66 || trGemini.Level != "normal" || trGemini.Scope != "model" || trGemini.Fallback {
		t.Fatalf("gemini trigger=%+v, want min=66 normal model non-fallback", trGemini)
	}

	// 2) Model-scoped Claude/GPT on agy -> 0% exhausted Over Limit
	trClaudeOnAgy := projectQuotaTrigger(&s1, now, "agy", "claude-sonnet-4-6", false)
	if trClaudeOnAgy == nil || trClaudeOnAgy.Min != 0 || !trClaudeOnAgy.Over || trClaudeOnAgy.Level != "exhausted" || trClaudeOnAgy.Scope != "model" {
		t.Fatalf("claude-on-agy trigger=%+v, want min=0 over exhausted model", trClaudeOnAgy)
	}

	// 3) Degraded active engine (codex) falls back to healthiest ok engine with Fallback=true
	trFallback := projectQuotaTrigger(&s1, now, "codex", "", false)
	if trFallback == nil || !trFallback.Fallback || trFallback.Scope != "fallback" || trFallback.Min <= 0 {
		t.Fatalf("codex fallback trigger=%+v, want healthy fallback", trFallback)
	}

	// 4) Direct-only dispatch trigger returns nil for degraded engine and 14% low for claude
	if got := projectQuotaTrigger(&s1, now, "codex", "", true); got != nil {
		t.Fatalf("directOnly codex dispatch trigger=%+v, want nil", got)
	}
	trDispatch := projectQuotaTrigger(&s1, now, "claude", "", true)
	if trDispatch == nil || trDispatch.Min != 14 || trDispatch.Level != "low" || trDispatch.Fallback {
		t.Fatalf("dispatch claude trigger=%+v, want min=14 low non-fallback", trDispatch)
	}

	// 5) P1-2 backend: ended_workers_truncated marks BOTH >12h aged-out workers AND >120 index overflow,
	//    while staying false when all ended workers fit in default payload or when ?workers=all is requested.
	sp, _, call := newPendingTestEnv(t)
	sp.nowFn = func() time.Time { return now }

	// Case A: only 3 recent ended workers (<12h) -> NOT truncated
	sp.mu.Lock()
	for i := 1; i <= 3; i++ {
		name := fmt.Sprintf("wk-recent-%02d", i)
		sp.st.Workers[name] = &Worker{
			Name: name, Kind: "claude", Status: "done", Ended: true, Stopped: true,
			CreatedAt: now.Add(-time.Duration(i*10) * time.Minute),
			EndedAt:   now.Add(-time.Duration(i*5) * time.Minute),
			Thread:    mainThread,
		}
	}
	sp.mu.Unlock()
	var vA superView
	if err := json.Unmarshal(call(http.MethodGet, "/api/super", nil).Body.Bytes(), &vA); err != nil {
		t.Fatal(err)
	}
	if vA.EndedWorkersTruncated {
		t.Fatalf("expected ended_workers_truncated=false when only 3 recent ended workers exist")
	}

	// Case B: adding 1 ended worker >24h ago -> default /api/super sets ended_workers_truncated=true
	sp.mu.Lock()
	sp.st.Workers["wk-ancient-24h"] = &Worker{
		Name: "wk-ancient-24h", Label: "Yesterday job", Kind: "codex", Status: "done", Ended: true, Stopped: true,
		CreatedAt: now.Add(-26 * time.Hour),
		EndedAt:   now.Add(-25 * time.Hour),
		Thread:    mainThread,
	}
	sp.mu.Unlock()
	var vB superView
	if err := json.Unmarshal(call(http.MethodGet, "/api/super", nil).Body.Bytes(), &vB); err != nil {
		t.Fatal(err)
	}
	if !vB.EndedWorkersTruncated {
		t.Fatalf("expected ended_workers_truncated=true when >12h ended worker exists")
	}

	// Case C: ?workers=all includes ancient worker and clears ended_workers_truncated
	var vAll superView
	if err := json.Unmarshal(call(http.MethodGet, "/api/super?workers=all", nil).Body.Bytes(), &vAll); err != nil {
		t.Fatal(err)
	}
	if vAll.EndedWorkersTruncated {
		t.Fatalf("?workers=all must set ended_workers_truncated=false")
	}
	foundAncient := false
	for _, w := range vAll.Workers {
		if w.Name == "wk-ancient-24h" {
			foundAncient = true
			break
		}
	}
	if !foundAncient {
		t.Fatalf("?workers=all missing wk-ancient-24h")
	}
}

func TestV0417P1FrontendColdQuotaSidebarLoadAllAndP2QuoteSpacing(t *testing.T) {
	t.Parallel()
	requireNode(t)
	root := filepath.Join("..", "..")

	// Static CSS checks for P2-2 (topic drawer quote spacing) & P1-2 (frameless load-all row)
	for _, rel := range []string{"web/css/02-drawers-files-lightbox.css", "docs/demo/app.css"} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		css := string(raw)
		for _, want := range []string{
			".td-text .re:not(.is-ext-quote) .re-who { color: var(--fg-2); font-weight: 500; }",
			".td-text .re:not(.is-ext-quote):not(.is-excerpt) .re-who:not(:empty) + .re-snip { margin-inline-start: 6px; }",
		} {
			if !strings.Contains(css, want) {
				t.Fatalf("%s missing P2-2 quote spacing rule %q", rel, want)
			}
		}
	}
	for _, rel := range []string{"web/css/03-responsive-views-pickers.css", "docs/demo/app.css"} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		css := string(raw)
		if !strings.Contains(css, ".side-load-all-workers:hover:not(:disabled) { color: var(--fg-2); background: transparent; }") {
			t.Fatalf("%s missing frameless transparent hover rule for .side-load-all-workers", rel)
		}
	}
	// Static CSS regression check: cold-boot & lazy quota rings must use border-area + closest-side mask fallback (2.1px thin stroke, never fat 4.7px farthest-corner donut)
	for _, rel := range []string{"web/css/07-header-onboarding-sidebar.css", "web/quota.css", "docs/demo/app.css", "docs/demo/quota.css"} {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		css := string(raw)
		for _, want := range []string{
			"background-clip: border-area",
			"@supports not (background-clip: border-area)",
			"closest-side",
			"calc(100% - var(--thickness))",
		} {
			if !strings.Contains(css, want) {
				t.Fatalf("%s missing thin quota ring rule %q", rel, want)
			}
		}
		if strings.Contains(css, "radial-gradient(transparent calc(50%") || strings.Contains(css, "radial-gradient(\n      transparent calc(50%") {
			t.Fatalf("%s must not use farthest-corner calc(50%% - ...) radial-gradient mask", rel)
		}
	}

	script := `
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const assert = require("node:assert/strict");

const rootDir = process.argv[1];
const bundle = require(path.resolve(rootDir, "scripts/web-bundle.cjs"));
const appSrc = bundle.readWebAppJS(rootDir);
const i18nSrc = fs.readFileSync(path.join(rootDir, "web/i18n.js"), "utf8");

function makeClassList(el) {
  const set = new Set();
  return {
    add(...cs) { cs.forEach((c) => c && set.add(c)); el._cls = [...set].join(" "); },
    remove(...cs) { cs.forEach((c) => set.delete(c)); el._cls = [...set].join(" "); },
    toggle(c, f) { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); el._cls = [...set].join(" "); return on; },
    contains(c) { return set.has(c); },
  };
}
function makeEl(id = "", tagName = "DIV") {
  const attrs = new Map(), listeners = new Map(), styles = new Map();
  const el = {
    id, tagName, localName: tagName.toLowerCase(), nodeType: 1,
    hidden: false, inert: false, disabled: false, open: false, value: "",
    textContent: "", innerHTML: "", className: "", title: "", href: "", src: "",
    scrollTop: 0, scrollHeight: 500, clientHeight: 500, scrollWidth: 400, clientWidth: 400,
    isConnected: true, children: [], dataset: {},
    style: {
      setProperty(k, v) { styles.set(k, String(v)); },
      getPropertyValue(k) { return styles.get(k) || ""; },
      removeProperty(k) { styles.delete(k); },
    },
    setAttribute(k, v) { attrs.set(k, String(v)); if (k === "href") el.href = String(v); if (k === "src") el.src = String(v); },
    getAttribute(k) { return attrs.has(k) ? attrs.get(k) : (k === "href" ? el.href || null : k === "src" ? el.src || null : null); },
    removeAttribute(k) { attrs.delete(k); },
    hasAttribute(k) { return attrs.has(k); },
    addEventListener(t, fn) { if (!listeners.has(t)) listeners.set(t, []); listeners.get(t).push(fn); },
    removeEventListener() {},
    dispatch(t, ev = {}) { for (const fn of [...(listeners.get(t) || [])]) fn({ type: t, target: el, currentTarget: el, preventDefault() {}, stopPropagation() {}, ...ev }); },
    querySelector: (sel) => (sel === ".in-active-thread" || sel === ".thread-skel" ? null : getEl(id + ":" + sel)),
    querySelectorAll: () => [],
    closest: () => null,
    contains: (n) => n === el,
    matches: () => false,
    focus() {}, blur() {},
    remove() {
      if (el.parentNode && Array.isArray(el.parentNode.children)) {
        const idx = el.parentNode.children.indexOf(el);
        if (idx >= 0) el.parentNode.children.splice(idx, 1);
      }
      el.parentNode = null;
    },
    appendChild(c) { c.parentNode = el; el.children.push(c); return c; },
    insertBefore(n, ref) {
      n.parentNode = el;
      const idx = ref ? el.children.indexOf(ref) : -1;
      if (idx >= 0) el.children.splice(idx, 0, n); else el.children.push(n);
      return n;
    },
    append(...ns) { for (const n of ns) if (n && typeof n === "object") el.appendChild(n); },
    getBoundingClientRect: () => ({ top: 0, left: 0, right: 400, bottom: 400, width: 400, height: 400 }),
  };
  el.classList = makeClassList(el);
  return el;
}

const bySel = new Map();
const getEl = (sel) => {
  if (!bySel.has(sel)) {
    const el = makeEl(sel.replace(/^#/, ""));
    if (["#nav-quota", "#rail-quota", "#t-quota", "#super-quota-alert"].includes(sel)) el.hidden = true;
    bySel.set(sel, el);
  }
  return bySel.get(sel);
};

const head = makeEl("head", "HEAD");
const iconLink = makeEl("", "LINK"); iconLink.setAttribute("rel", "icon"); iconLink.setAttribute("href", "/icon.svg?v=v0417");
const appCssLink = makeEl("", "LINK"); appCssLink.setAttribute("rel", "stylesheet"); appCssLink.setAttribute("href", "/app.css?v=v0417");
const appScriptEl = makeEl("", "SCRIPT"); appScriptEl.setAttribute("src", "/app.js?v=v0417");
head.appendChild(iconLink); head.appendChild(appCssLink); head.appendChild(appScriptEl);

const headAdded = [];
const origAppend = head.appendChild.bind(head);
head.appendChild = (node) => { headAdded.push(node); return origAppend(node); };

let workersAllFetches = 0;
let resolveWorkersAll = null;
const fullWorkersPayload = [
  { name: "wk-live-1", label: "Live worker", kind: "claude", status: "working", ended: false, created_at: "2026-12-23T00:55:00Z" },
  { name: "wk-recent-1", label: "Recent ended", kind: "codex", status: "done", ended: true, created_at: "2026-12-23T00:10:00Z", ended_at: "2026-12-23T00:20:00Z" },
  { name: "wk-idx-1", label: "Indexed ended", kind: "codex", status: "done", ended: true, created_at: "2026-12-22T21:46:40.123456+08:00", ended_at: "2026-12-22T21:56:40.654321+08:00" },
  { name: "wk-older-136", label: "Older task outside 120 cap", kind: "claude", status: "done", ended: true, created_at: "2026-12-22T17:00:00Z", ended_at: "2026-12-22T17:15:00Z" },
  { name: "wk-older-24h", label: "Historical task (>24h)", kind: "codex", status: "done", ended: true, created_at: "2026-12-21T09:00:00Z", ended_at: "2026-12-21T09:30:00Z" },
];

const doc = {
  head,
  documentElement: makeEl("html", "HTML"),
  body: makeEl("body", "BODY"),
  hidden: false, visibilityState: "visible", hasFocus: () => true,
  createElement: (tag) => makeEl("", tag.toUpperCase()),
  getElementById: (id) => getEl("#" + id),
  querySelector: (sel) => {
    if (sel.includes('link[rel="icon"]')) return iconLink;
    if (sel.includes('href*="app.css"')) return appCssLink;
    if (sel.includes('href*="quota.css"') || sel.includes("data-quota-css")) {
      return head.children.find((n) => n.tagName === "LINK" && (n.dataset?.quotaCss === "1" || String(n.href || "").includes("quota.css"))) || null;
    }
    if (sel.includes('src*="app.js"')) return appScriptEl;
    if (sel === "dialog[open]" || sel.includes('href*="custom.css"')) return null;
    return getEl(sel);
  },
  querySelectorAll: (sel) => sel.includes("script[src]") ? [appScriptEl] : [],
  addEventListener() {}, removeEventListener() {},
};

const ctx = {
  console, Math, JSON, Set, Map, WeakMap, WeakSet, Array, Object, String, Number, Boolean, RegExp, Error, Promise, URL, URLSearchParams, Date,
  document: doc,
  location: { hash: "#/collie", origin: "http://127.0.0.1:7788", pathname: "/", search: "", href: "http://127.0.0.1:7788/#/collie" },
  history: { state: {}, replaceState() {}, pushState() {}, back() {} },
  navigator: { userAgent: "NodeTest", language: "zh-CN", languages: ["zh-CN"] },
  localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  matchMedia: () => ({ matches: false, addEventListener() {} }),
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  performance: { now: () => 1000 },
  requestAnimationFrame: (fn) => { fn(1000); return 1; },
  cancelAnimationFrame() {},
  setTimeout: () => 1,
  clearTimeout() {},
  setInterval: () => 1,
  clearInterval() {},
  queueMicrotask,
  addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  Event: class { constructor(t) { this.type = t; } },
  CustomEvent: class { constructor(t, d) { this.type = t; this.detail = d?.detail; } },
  EventSource: class { addEventListener() {} close() {} },
  ResizeObserver: class { observe() {} disconnect() {} },
  IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  CSS: { escape: (s) => String(s), supports: () => true },
  HTMLElement: { prototype: {} },
  HTMLDialogElement: { prototype: {} },
  innerWidth: 1440, innerHeight: 900,
  fetch: (u) => {
    const s = String(u);
    if (s.includes("/api/super?workers=all")) {
      workersAllFetches++;
      return new Promise((resolve) => {
        resolveWorkersAll = () => resolve({
          ok: true, status: 200,
          headers: { get: () => "application/json" },
          json: async () => ({ workers: fullWorkersPayload }),
          text: async () => JSON.stringify({ workers: fullWorkersPayload }),
        });
      });
    }
    if (s.includes("/api/models")) {
      return Promise.resolve({
        ok: true, status: 200,
        headers: { get: () => "application/json" },
        json: async () => ({ models: [{ id: "claude-sonnet-4-6", label: "Sonnet 4.6" }] }),
        text: async () => JSON.stringify({ models: [{ id: "claude-sonnet-4-6", label: "Sonnet 4.6" }] }),
      });
    }
    return Promise.resolve({ ok: true, status: 200, headers: { get: () => "application/json" }, json: async () => ({ ok: true }), text: async () => "{}" });
  },
};
ctx.window = ctx; ctx.self = ctx; ctx.globalThis = ctx;
vm.createContext(ctx);
vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });

const marker = "  boot();\n})();";
const expose = [
  "  globalThis.__T = {",
  "    handleQuotaSSEEvent, openQuotaPopover, renderQuotaTriggersLite, syncQuotaContext,",
  "    setSup: (s) => { sup = normSup(s); },",
  "    setState: (s) => { state = s; },",
  "    setDispatchPref: (on) => { applyUIPrefsFromHub({ composer_dispatch_bar_enabled: !!on }, { fromSSE: true, deferSuperRender: true }); targetDefault = { machine: '', kind: 'claude', model: '', effort: '' }; },",
  "    openRecentFind, closeRecentFind, renderSessions, allKnownWorkers, loadAllWorkers, hasTruncatedEnded,",
  "    setRecentFindQuery: (q) => { recentFindOpen = true; recentFindQuery = q; allWk.err = false; renderSessions(); },",
  "    resetAllWk: () => { allWk = { ok: false, p: null, list: null, err: false }; _allKnownWorkersCache = null; },",
  "  };",
  "})();",
].join("\n");
vm.runInContext(appSrc.replace(marker, expose), ctx, { filename: "web/app.js" });
const T = ctx.__T;
const flush = async () => { for (let i = 0; i < 6; i++) await new Promise((r) => setImmediate(r)); };

(async () => {
  // ── 1) P1-1: Cold boot has ZERO lazy quota assets, yet triggers appear immediately on SSE / router quota status ──
  const lazyAssets = () => headAdded.filter((n) => n.tagName === "SCRIPT" || n.tagName === "LINK");
  assert.equal(lazyAssets().length, 0, "cold boot must load ZERO lazy assets");

  // 1a) Router quota error before SSE quota event arrives immediately reveals Over Limit alert & ring
  T.setSup({ router: { alive: true, kind: "agy", quota_kind: "agy", model: "gemini-4-neon-high", error: { code: "quota", message: "limit" } }, entries: [], workers: [] });
  T.syncQuotaContext();
  assert.equal(lazyAssets().length, 0, "syncQuotaContext must NOT download quota.js/css");
  assert.equal(getEl("#nav-quota").hidden, false, "#nav-quota visible on router quota error before SSE");
  assert.equal(getEl("#rail-quota").hidden, false, "#rail-quota visible on router quota error before SSE");
  assert.equal(getEl("#super-quota-alert").hidden, false, "#super-quota-alert visible on router quota error");
  assert.equal(getEl("#super-quota-alert").classList.contains("is-exhausted"), true, "#super-quota-alert marked exhausted");

  // 1b) Normal 66% server-projected SSE quota event updates ring to 66% and hides alert
  T.setSup({ router: { alive: true, kind: "agy", quota_kind: "agy", model: "gemini-4-neon-high" }, entries: [], workers: [] });
  T.handleQuotaSSEEvent({
    updated_at: "2026-12-23T01:00:00Z",
    trigger: { min: 66, level: "normal", kind: "agy", scope: "model" },
    agents: [{ kind: "agy", status: "ok", pools: [{ windows: [{ remaining_pct: 66 }] }] }],
  });
  assert.equal(lazyAssets().length, 0, "normal SSE quota event must NOT load quota.js/css");
  assert.equal(getEl("#nav-quota").hidden, false, "#nav-quota visible at 66%");
  assert.equal(getEl("#rail-quota").hidden, false, "#rail-quota visible at 66%");
  assert.equal(getEl("#nav-quota-ring").style.getPropertyValue("--q-val"), "66", "nav ring value updated to 66");
  assert.equal(getEl("#rail-quota-ring").style.getPropertyValue("--q-val"), "66", "rail ring value updated to 66");
  assert.equal(getEl("#super-quota-alert").hidden, true, "#super-quota-alert hidden at 66%");

  // 1c) Over Limit (0%) SSE quota event immediately lights up red ring & composer alert without loading quota.js
  T.handleQuotaSSEEvent({
    updated_at: "2026-12-23T01:01:00Z",
    trigger: { min: 0, over: true, level: "exhausted", kind: "agy", scope: "model" },
    agents: [{ kind: "agy", status: "ok", pools: [{ windows: [{ remaining_pct: 0, over: true }] }] }],
  });
  assert.equal(lazyAssets().length, 0, "exhausted SSE quota event must NOT load quota.js/css");
  assert.equal(getEl("#nav-quota").hidden, false, "#nav-quota visible at 0%");
  assert.equal(getEl("#nav-quota-ring").classList.contains("is-exhausted"), true, "nav ring marked is-exhausted");
  assert.equal(getEl("#rail-quota-ring").classList.contains("is-exhausted"), true, "rail ring marked is-exhausted");
  assert.equal(getEl("#super-quota-alert").hidden, false, "#super-quota-alert visible at 0%");
  assert.equal(getEl("#super-quota-alert").classList.contains("is-exhausted"), true, "#super-quota-alert marked is-exhausted");
  assert.ok(getEl("#super-quota-alert-text").textContent.length > 0, "#super-quota-alert-text populated");

  // 1d) Dispatch bar unification at cold boot: #t-quota shows 14% low and suppresses duplicate #super-quota-alert
  T.setDispatchPref(true);
  T.handleQuotaSSEEvent({
    updated_at: "2026-12-23T01:02:00Z",
    trigger: { min: 0, over: true, level: "exhausted", kind: "agy", scope: "model" },
    dispatch_trigger: { min: 14, level: "low", kind: "claude", scope: "agent" },
    agents: [{ kind: "claude", status: "ok", pools: [{ windows: [{ remaining_pct: 14 }] }] }],
  });
  assert.equal(getEl("#t-quota").hidden, false, "#t-quota visible when dispatch bar enabled");
  assert.equal(getEl("#t-quota").textContent, "14%", "#t-quota shows 14%");
  assert.equal(getEl("#t-quota").classList.contains("is-low"), true, "#t-quota marked is-low");
  assert.equal(getEl("#super-quota-alert").hidden, true, "#super-quota-alert suppressed when #t-quota visible");

  // 1e) Clicking #nav-quota lazily loads quota.css + quota.js, passes deferRender=true, replays latest event, opens once
  const initArgs = [], eventsReplayed = [], opens = [];
  const openP = T.openQuotaPopover(getEl("#nav-quota"));
  const qCss = head.children.find((n) => n.tagName === "LINK" && n.href.includes("/quota.css"));
  const qJs = head.children.find((n) => n.tagName === "SCRIPT" && n.src.includes("/quota.js"));
  assert.ok(qCss && qJs, "clicking #nav-quota lazily injects quota.css and quota.js");
  ctx.__collieQuota = {
    init(o) { initArgs.push(o); },
    onEvent(ev) { eventsReplayed.push(ev); },
    open(a) { opens.push(a); },
  };
  qCss.dispatch("load");
  qJs.dispatch("load");
  assert.equal(await openP, true, "openQuotaPopover resolves true after lazy load");
  assert.equal(initArgs.length, 1, "init called once");
  assert.equal(initArgs[0].deferRender, true, "deferRender=true prevents transient hide flicker before onEvent replay");
  assert.equal(eventsReplayed.length, 1, "latest SSE event replayed");
  assert.equal(opens.length, 1, "popover opened once");

  // ── 2) P1-2: Truncated ended workers -> sidebar keyword auto-fetches ?workers=all (deduped) + status-only load-all row ──
  T.setState({ ok: true, agents: [], machines: [] });
  T.setSup({
    router: { alive: true, status: "idle" },
    entries: [],
    workers: [
      { name: "wk-live-1", label: "Live worker", kind: "claude", status: "working", ended: false, created_at: "2026-12-23T00:55:00Z" },
      { name: "wk-recent-1", label: "Recent ended", kind: "codex", status: "done", ended: true, created_at: "2026-12-23T00:10:00Z", ended_at: "2026-12-23T00:20:00Z" },
    ],
    ended_worker_index: [
      { name: "wk-idx-1", label: "Indexed ended", kind: "codex", status: "done", created_at: 1766440000, ended_at: 1766440600 },
    ],
    ended_workers_total: 230,
    ended_workers_omitted: 215,
    ended_workers_truncated: true,
  });
  assert.equal(T.hasTruncatedEnded(), true, "truncated ended workers detected");
  assert.equal(workersAllFetches, 0, "cold boot must NOT fetch ?workers=all");

  // 2a) Status-only '已结束' browse does NOT auto-fetch ?workers=all and renders minimalist bottom load-all row
  T.setRecentFindQuery("已结束");
  assert.equal(workersAllFetches, 0, "status-only '已结束' browse must NOT auto-fetch ?workers=all");
  const endedHtml = getEl("#recent-list").innerHTML;
  assert.ok(endedHtml.includes('data-act="load-all-workers"'), "status-only '已结束' list shows bottom load-all row");
  assert.ok(endedHtml.includes("side-load-all-workers"), "load-all row uses frameless class");
  assert.ok(!/230|215|5161/.test(endedHtml.slice(endedHtml.indexOf("side-load-all-workers"))), "load-all row has zero engineering counts");

  // 2b) Typing keyword for truncated worker (#136 wk-older-136) auto-fetches ?workers=all with in-flight dedupe
  T.setRecentFindQuery("wk-older-1");
  T.setRecentFindQuery("wk-older-136");
  assert.equal(workersAllFetches, 1, "rapid keyword edits deduplicate to exactly 1 ?workers=all request");
  assert.ok(getEl("#recent-list").innerHTML.includes('aria-busy="true"'), "in-flight state shows calm loading status instead of false empty");

  resolveWorkersAll();
  await flush();
  assert.equal(T.hasTruncatedEnded(), false, "truncated flag clears once ?workers=all resolves");
  const found136Html = getEl("#recent-list").innerHTML;
  assert.ok(found136Html.includes('data-side-worker="wk-older-136"'), "re-filtered sidebar immediately shows #136 worker");
  assert.ok(!found136Html.includes('data-act="load-all-workers"'), "loading row clears immediately after keyword ?workers=all resolves");

  // 2c) Subsequent slim SSE super update MUST NOT wipe loaded historical workers (>24h stays searchable with 0 extra fetches)
  T.setSup({
    router: { alive: true, status: "idle" },
    entries: [],
    workers: [{ name: "wk-live-1", label: "Live worker", kind: "claude", status: "working", ended: false, created_at: "2026-12-23T00:55:00Z" }],
    ended_worker_index: [{ name: "wk-idx-1", label: "Indexed ended", kind: "codex", status: "done", created_at: 1766440000, ended_at: 1766440600 }],
    ended_workers_omitted: 215,
    ended_workers_truncated: true,
  });
  T.setRecentFindQuery("wk-older-24h");
  assert.equal(workersAllFetches, 1, "subsequent searches reuse loaded full workers with 0 extra fetches");
  assert.ok(getEl("#recent-list").innerHTML.includes('data-side-worker="wk-older-24h"'), ">24h worker persists across slim SSE ticks");

  // 2d) Clicking bottom load-all row in '已结束' mode fetches ?workers=all and removes the row once expanded
  T.resetAllWk();
  workersAllFetches = 0;
  T.setRecentFindQuery("已结束");
  assert.equal(workersAllFetches, 0, "reset state '已结束' waits for click");
  const loadP = T.loadAllWorkers({ force: true });
  assert.equal(workersAllFetches, 1, "clicking load-all triggers 1 ?workers=all fetch");
  resolveWorkersAll();
  assert.equal(await loadP, true, "loadAllWorkers resolves true");
  await flush();
  const expandedEndedHtml = getEl("#recent-list").innerHTML;
  assert.ok(expandedEndedHtml.includes('data-side-worker="wk-older-24h"'), "expanded '已结束' list includes >24h worker");
  assert.ok(!expandedEndedHtml.includes('data-act="load-all-workers"'), "load-all row disappears once full history is loaded");
  assert.equal((expandedEndedHtml.match(/data-side-worker="wk-idx-1"/g) || []).length, 1, "ended_worker_index entry with different RFC3339 sub-second timestamp must NOT duplicate after ?workers=all");

  console.log("OK_V0417_P1_P2_REGRESSION");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	out, err := runNodeScript(t, script, root)
	if err != nil {
		t.Fatalf("v0.4.17 P1/P2 frontend regression failed: %v\n%s", err, strings.TrimSpace(string(out)))
	}
	if !strings.Contains(string(out), "OK_V0417_P1_P2_REGRESSION") {
		t.Fatalf("missing completion marker:\n%s", string(out))
	}
}
