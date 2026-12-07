package collie

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseTaskMarkdownProgressAndStages(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		stem      string
		raw       string
		wantTitle string
		wantNote  string
		wantDone  int
		wantDoing int
		wantTotal int
	}{
		{
			name: "parses okr-style checkboxes including backticks and ignores fenced code",
			stem: "orders-rollout",
			raw: "# 订单分页灰度上线\n" +
				"- **Thread**: chat:main (#t101) · **Workers**: wk-a, wk-b\n" +
				"- **阶段**：正在跑 200 轮并发压测并比对 P99\n" +
				"- [x] 定位复合游标排序抖动\n" +
				"- `[X]` 修复 SQL 排序键\n" +
				"- `[~]` 执行 200 轮压测回归\n" +
				"- [/] 核对监控指标\n" +
				"- [ ] 切换 100% 流量\n" +
				"```markdown\n" +
				"- [x] code-block checkbox should be ignored\n" +
				"- [ ] also ignored\n" +
				"```\n",
			wantTitle: "订单分页灰度上线",
			wantNote:  "正在跑 200 轮并发压测并比对 P99",
			wantDone:  2,
			wantDoing: 2,
			wantTotal: 5,
		},
		{
			name: "supports current and section-heading stage extraction",
			stem: "index-upgrade",
			raw: "# 检索索引升级\n\n" +
				"## 当前\n" +
				"全量切片已导入完成，正在做抽样对账。\n\n" +
				"## 下一步\n" +
				"切换只读流量验证延迟。\n",
			wantTitle: "检索索引升级",
			wantNote:  "全量切片已导入完成，正在做抽样对账。",
			wantDone:  0,
			wantDoing: 0,
			wantTotal: 0,
		},
		{
			name: "falls back to in-progress checklist item when no explicit stage exists",
			stem: "cache-warmup",
			raw: "# 缓存预热改造\n" +
				"- [x] 整理热点键分布\n" +
				"- [~] 实现启动异步预热队列\n" +
				"- [ ] 补充冷启动回归单测\n",
			wantTitle: "缓存预热改造",
			wantNote:  "实现启动异步预热队列",
			wantDone:  1,
			wantDoing: 1,
			wantTotal: 3,
		},
		{
			name: "falls back to next unchecked item when only done and todo items exist",
			stem: "docs-sync",
			raw: "# 文档同步流水线\n" +
				"- [x] 校验构建脚本\n" +
				"- [ ] 核对中英文示例链接\n",
			wantTitle: "文档同步流水线",
			wantNote:  "核对中英文示例链接",
			wantDone:  1,
			wantDoing: 0,
			wantTotal: 2,
		},
		{
			name: "supports English stage and goal fields cleanly",
			stem: "sdk-v2",
			raw: "# SDK v2 Migration\n" +
				"- **Goal**: Replace legacy HTTP retries\n" +
				"- **Stage**: Running integration tests on macOS\n" +
				"- [x] Implement backoff\n" +
				"- [ ] Tag release\n",
			wantTitle: "SDK v2 Migration",
			wantNote:  "Running integration tests on macOS",
			wantDone:  1,
			wantDoing: 0,
			wantTotal: 2,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := parseTaskMarkdownDetail(tc.stem, tc.raw)
			if got.Title != tc.wantTitle {
				t.Fatalf("title = %q, want %q", got.Title, tc.wantTitle)
			}
			if got.Note != tc.wantNote {
				t.Fatalf("note = %q, want %q", got.Note, tc.wantNote)
			}
			if got.ProgressDone != tc.wantDone || got.ProgressInProgress != tc.wantDoing || got.ProgressTotal != tc.wantTotal {
				t.Fatalf("progress = (%d done, %d in_progress, %d total), want (%d, %d, %d)",
					got.ProgressDone, got.ProgressInProgress, got.ProgressTotal,
					tc.wantDone, tc.wantDoing, tc.wantTotal)
			}
			// Legacy 2-return wrapper remains 100% compatible.
			t2, n2 := parseTaskMarkdown(tc.stem, tc.raw)
			if t2 != got.Title || n2 != got.Note {
				t.Fatalf("parseTaskMarkdown wrapper mismatch: (%q, %q) vs (%q, %q)", t2, n2, got.Title, got.Note)
			}
		})
	}
}

func TestSuperNotebookProgressAllWorkersAndAdHocLayering(t *testing.T) {
	t.Parallel()
	sp, _, call := newPendingTestEnv(t)
	sp.ensureMemory()
	tasksDir := filepath.Join(sp.memDir(), "tasks")

	mainWithChecklist := "# 联调发布主线\n" +
		"- **Workers**: wk-api, wk-ui, wk-verify\n" +
		"- **当前**：三路并行推进，等待验收排查权限\n" +
		"- [x] 完成接口字段改造\n" +
		"- [x] 补齐前端样式\n" +
		"- [~] 跑通集成验证\n"
	mainNoChecklist := "# 索引巡检主线\n" +
		"- **Workers**: wk-scan\n" +
		"- **下一步**：核对异常分片报告\n"
	if err := os.WriteFile(filepath.Join(tasksDir, "release-main.md"), []byte(mainWithChecklist), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tasksDir, "index-audit.md"), []byte(mainNoChecklist), 0o600); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	sp.mu.Lock()
	sp.st.Workers["wk-api"] = &Worker{
		Name: "wk-api", Label: "后端接口", Status: "working", Thread: mainThread, CreatedAt: now.Add(-15 * time.Minute),
	}
	sp.st.Workers["wk-ui"] = &Worker{
		Name: "wk-ui", Label: "前端交互", Status: "idle", Thread: mainThread, CreatedAt: now.Add(-12 * time.Minute),
	}
	sp.st.Workers["wk-verify"] = &Worker{
		Name: "wk-verify", Label: "集成验收", Status: "blocked", Thread: mainThread, CreatedAt: now.Add(-10 * time.Minute),
	}
	sp.st.Workers["wk-scan"] = &Worker{
		Name: "wk-scan", Label: "索引扫描", Status: "working", Thread: mainThread, CreatedAt: now.Add(-8 * time.Minute),
	}
	sp.st.Workers["wk-adhoc-1"] = &Worker{
		Name: "wk-adhoc-1", Label: "查构建日志", Status: "working", Thread: mainThread, CreatedAt: now.Add(-5 * time.Minute),
	}
	sp.st.Workers["wk-adhoc-2"] = &Worker{
		Name: "wk-adhoc-2", Label: "修 lint 告警", Status: "error", Thread: mainThread, CreatedAt: now.Add(-3 * time.Minute),
	}
	sp.st.Workers["wk-done-ignored"] = &Worker{
		Name: "wk-done-ignored", Label: "已完成", Status: "done", Ended: true, Thread: mainThread, CreatedAt: now.Add(-2 * time.Minute),
	}
	sp.mu.Unlock()

	rec := call(http.MethodGet, "/api/super/notebook", nil)
	if rec.Code != 200 {
		t.Fatalf("GET /api/super/notebook = %d: %s", rec.Code, rec.Body.String())
	}
	var nb notebookView
	if err := json.Unmarshal(rec.Body.Bytes(), &nb); err != nil {
		t.Fatalf("unmarshal notebook: %v", err)
	}

	byID := map[string]notebookTask{}
	for _, tk := range nb.Tasks {
		byID[tk.ID] = tk
	}

	// 1) Main task preserves ALL active workers sorted blocked > working > idle, plus progress & legacy Worker field.
	rel, ok := byID["release-main"]
	if !ok {
		t.Fatalf("release-main missing: %+v", nb.Tasks)
	}
	if rel.Kind != "task" || rel.AdHoc {
		t.Fatalf("release-main must be marked kind=task ad_hoc=false: %+v", rel)
	}
	if rel.ProgressDone != 2 || rel.ProgressInProgress != 1 || rel.ProgressTotal != 3 {
		t.Fatalf("release-main progress unexpected: %+v", rel)
	}
	if rel.Tone != "attn" || rel.Worker != "wk-verify" {
		t.Fatalf("release-main backward-compat worker/tone unexpected: %+v", rel)
	}
	if len(rel.Workers) != 3 {
		t.Fatalf("release-main workers len = %d, want 3: %+v", len(rel.Workers), rel.Workers)
	}
	if rel.Workers[0].Name != "wk-verify" || rel.Workers[0].Status != "blocked" || rel.Workers[0].Label != "集成验收" {
		t.Fatalf("release-main workers[0] should prioritize blocked worker: %+v", rel.Workers)
	}
	if rel.Workers[1].Name != "wk-api" || rel.Workers[1].Status != "working" || rel.Workers[2].Name != "wk-ui" || rel.Workers[2].Status != "idle" {
		t.Fatalf("release-main workers[1..2] unexpected order/fields: %+v", rel.Workers)
	}

	// 2) Main task without checkboxes omits progress fields (all 0) and keeps its single worker in Workers[].
	aud, ok := byID["index-audit"]
	if !ok || aud.Kind != "task" || aud.AdHoc || aud.ProgressTotal != 0 || len(aud.Workers) != 1 || aud.Workers[0].Name != "wk-scan" {
		t.Fatalf("index-audit unexpected: ok=%v card=%+v", ok, aud)
	}

	// 3) Uncovered active workers are explicitly tagged kind=ad_hoc, ad_hoc=true with single-item Workers[].
	ad1, ok := byID["w:wk-adhoc-1"]
	if !ok || ad1.Kind != "ad_hoc" || !ad1.AdHoc || ad1.Tone != "active" || len(ad1.Workers) != 1 || ad1.Workers[0].Name != "wk-adhoc-1" {
		t.Fatalf("w:wk-adhoc-1 unexpected: ok=%v card=%+v", ok, ad1)
	}
	ad2, ok := byID["w:wk-adhoc-2"]
	if !ok || ad2.Kind != "ad_hoc" || !ad2.AdHoc || ad2.Tone != "attn" || len(ad2.Workers) != 1 || ad2.Workers[0].Status != "error" {
		t.Fatalf("w:wk-adhoc-2 unexpected: ok=%v card=%+v", ok, ad2)
	}
	if _, bad := byID["w:wk-done-ignored"]; bad {
		t.Fatalf("ended worker must not appear in notebook")
	}
}

func TestRouterDocTaskChecklistConciseAndBudget(t *testing.T) {
	t.Parallel()
	sp, _, _ := newPendingTestEnv(t)
	sp.bin = "collie"
	if err := sp.writeRouterFiles(); err != nil {
		t.Fatalf("writeRouterFiles: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(sp.routerDir(), "ROUTER.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	if len(b) > 8200 {
		t.Fatalf("ROUTER.md exceeded 8200B budget: %d bytes", len(b))
	}
	for _, want := range []string{
		"1 card/task",
		"`[x]/[~]/[ ]`",
		"`tasks/<slug>.md`",
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("ROUTER.md Tasks guidance missing %q:\n%s", want, doc)
		}
	}
	// Verify Talking section (<=1250B) and format-mapping sub-budget (<=750B) remain untouched.
	talkStart := strings.Index(doc, "## Talking to the human\n")
	talkEnd := strings.Index(doc, "\n## Memory\n")
	if talkStart < 0 || talkEnd <= talkStart {
		t.Fatalf("missing Talking section")
	}
	talkSec := strings.TrimSpace(doc[talkStart:talkEnd])
	if len(talkSec) > 1250 {
		t.Fatalf("Talking section exceeded 1250B: %d", len(talkSec))
	}
	richStart := strings.Index(talkSec, "- Match format to shape:")
	richEnd := strings.Index(talkSec, "- Pass `--re t123`")
	if richStart < 0 || richEnd <= richStart {
		t.Fatalf("missing format-mapping guidance boundaries")
	}
	if richLen := len(strings.TrimSpace(talkSec[richStart:richEnd])); richLen > 750 {
		t.Fatalf("format-mapping guidance exceeded 750B: %d", richLen)
	}
}

func TestWebNotebookInProgressLightProgressAndLayeringContracts(t *testing.T) {
	t.Parallel()
	requireNode(t)
	rootDir, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const rootDir = process.argv[1];
const bundle = require(path.resolve(rootDir, "scripts/web-bundle.cjs"));
const webCss = bundle.readWebAppCSS(rootDir);
const demoCss = fs.readFileSync(path.join(rootDir, "docs", "demo", "app.css"), "utf8");
const nbCss = fs.readFileSync(path.join(rootDir, "web", "css", "05-notebook-sidecard.css"), "utf8");
const nbJs = fs.readFileSync(path.join(rootDir, "web", "js", "16-notebook.js"), "utf8");
const i18nSrc = fs.readFileSync(path.join(rootDir, "web", "i18n.js"), "utf8");

// ── 1) Static CSS & guardrail contracts (dual-theme tokens, 1px hairline guide, line-clamp:2, pure opacity motion, zero archive buttons) ──
assert.equal(nbJs.includes("mem-task-state"), false, "16-notebook.js must never add archive buttons");
assert.equal(nbJs.includes("mem-task-act"), false, "16-notebook.js must never add archive button styles");
assert.equal(/transition:[^;]*max-height/.test(nbCss), false, "05-notebook-sidecard.css must not transition max-height");
assert.equal(/transition:[^;]*grid-template-rows/.test(nbCss), false, "05-notebook-sidecard.css must not transition grid-template-rows");

for (const [label, css] of [["web/app.css", webCss], ["docs/demo/app.css", demoCss]]) {
  assert.equal(css.includes(".np-item .np-task-ring .np-ring-fl { stroke: var(--fg);"), true, label + ": task ring active stroke uses monochrome --fg");
  assert.equal(css.includes(".np-item.is-stuck .np-task-ring .np-ring-fl { stroke: var(--danger); }"), true, label + ": task ring stuck stroke uses --danger");
  assert.equal(css.includes(".np-item-stat {"), true, label + ": defines monospace .np-item-stat single-signal tail");
  assert.equal(css.includes("border-left: 1px solid var(--line);"), true, label + ": expanded task detail uses frameless 1px hairline guide");
  assert.equal(css.includes(".np-item-note.np-task-stage {") && css.includes("-webkit-line-clamp: 2; line-clamp: 2;"), true, label + ": expanded stage summary clamps to 2 lines");
  assert.equal(css.includes(".np-task-link.is-stuck { color: var(--danger);"), true, label + ": only stuck worker link turns red");
  assert.equal(css.includes(".np-adhoc-toggle {"), true, label + ": defines compact bottom ad-hoc toggle row");
  assert.equal(css.includes(".np-task-exp > .np-task-exp-inner,\n  .np-adhoc-body > .np-adhoc-body-inner"), true, label + ": pure opacity transition & reduced-motion coverage");
}

// ── 2) Runtime VM suite (Node v22 OOM-safe: scalar assertions only) ──
function runSuite(label, appSrc) {
  const storage = new Map();
  function makeClassList() {
    const set = new Set();
    return {
      add: (...cs) => { for (const c of cs) if (c) set.add(c); },
      remove: (...cs) => { for (const c of cs) set.delete(c); },
      toggle: (c, f) => { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); return on; },
      contains: (c) => set.has(c),
      toString: () => [...set].join(" "),
    };
  }
  function makeEl(id = "", tag = "DIV") {
    const listeners = new Map(), attrs = new Map();
    const el = {
      id, tagName: tag, value: "", textContent: "", innerHTML: "",
      hidden: false, disabled: false, open: false, inert: false, tabIndex: 0,
      className: "", title: "", dataset: {}, classList: makeClassList(), children: [],
      scrollTop: 0, scrollHeight: 400, clientHeight: 400, offsetWidth: 248, offsetHeight: 40,
      offsetParent: {}, isConnected: true, _qs: {}, _qsa: {},
      style: { setProperty() {}, removeProperty() {}, getPropertyValue: () => "" },
      addEventListener(t, fn) { if (!listeners.has(t)) listeners.set(t, []); listeners.get(t).push(fn); },
      removeEventListener() {},
      dispatch(t, ev = {}) {
        const e = { type: t, target: el, currentTarget: el, defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, composedPath: () => [el], ...ev };
        for (const fn of [...(listeners.get(t) || [])]) fn(e);
        return e;
      },
      querySelector(sel) { if (el._qs[sel]) return el._qs[sel]; const c = makeEl(id + ":" + sel); el._qs[sel] = c; return c; },
      querySelectorAll(sel) { return el._qsa[sel] || []; },
      setAttribute(k, v) { attrs.set(k, String(v)); },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      removeAttribute(k) { attrs.delete(k); },
      hasAttribute(k) { return attrs.has(k); },
      closest() { return null; }, contains() { return false; },
      append() {}, appendChild(c) { el.children.push(c); return c; }, remove() {}, after() {},
      focus() {}, blur() {}, click() {}, scrollTo() {}, scrollIntoView() {},
      showModal() { el.open = true; }, close() { el.open = false; },
      getBoundingClientRect() { return { top: 0, left: 0, right: 248, bottom: 40, width: 248, height: 40 }; },
    };
    return el;
  }
  const bySel = new Map();
  const getEl = (sel) => {
    if (!bySel.has(sel)) {
      const el = makeEl(sel.startsWith("#") ? sel.slice(1) : sel);
      el.parentElement = makeEl(sel + ":parent");
      bySel.set(sel, el);
    }
    return bySel.get(sel);
  };
  for (const [formSel, inputSel] of [["#super-composer", "#super-input"], ["#composer", "#input"], ["#x-composer", "#x-input"], ["#td-composer", "#td-input"]]) {
    const f = getEl(formSel);
    f._qs["textarea"] = getEl(inputSel);
    f._qs[".send"] = makeEl(formSel + " .send");
    f._qs[".files"] = makeEl(formSel + " .files");
    f._qs[".attach"] = makeEl(formSel + " .attach");
    f._qs['input[type="file"]'] = makeEl(formSel + " input[type=file]");
  }
  getEl("#thread-drawer").hidden = true;
  getEl("#file-view").hidden = true;
  getEl("#worker-drawer").hidden = true;

  const doc = {
    documentElement: makeEl("html"),
    body: makeEl("body"),
    hidden: false, activeElement: null, hasFocus: () => true,
    createElement: (tag) => makeEl(tag, tag.toUpperCase()),
    createDocumentFragment: () => makeEl("frag"),
    getElementById: (id) => getEl("#" + id),
    querySelector: (sel) => (sel === "dialog[open]" ? null : getEl(sel)),
    querySelectorAll: () => [],
    addEventListener() {}, removeEventListener() {},
  };
  const ctx = {
    console: { log() {}, info() {}, warn() {}, error() {} },
    document: doc, window: null, globalThis: null,
    location: { hash: "#/collie", search: "", pathname: "/", origin: "http://127.0.0.1:7788", hostname: "127.0.0.1" },
    history: { state: {}, replaceState() {}, pushState() {}, back() {} },
    navigator: { language: "zh-CN", languages: ["zh-CN"], userAgent: "NodeTest", platform: "Linux" },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    innerWidth: 1440, innerHeight: 900,
    matchMedia: () => ({ matches: false, addEventListener() {} }),
    requestAnimationFrame: (fn) => { fn(100); return 1; },
    cancelAnimationFrame() {},
    setTimeout: () => 1, clearTimeout() {}, setInterval: () => 0, clearInterval() {},
    addEventListener() {}, removeEventListener() {}, dispatchEvent() { return true; },
    Event: class { constructor(t) { this.type = t; } },
    CustomEvent: class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
    TextEncoder, TextDecoder, AbortController,
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    getSelection: () => ({ isCollapsed: true, toString: () => "" }),
    ResizeObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    EventSource: class { addEventListener() {} close() {} },
    fetch: async () => ({ ok: true, status: 200, headers: { get: () => "" }, json: async () => ({ ok: true }), text: async () => '{"ok":true}' }),
    URL, URLSearchParams, Date, Math, Map, Set, WeakMap, Array, Object, String, Number, Boolean, RegExp, JSON, Promise, Error, TypeError, Uint8Array, Intl,
    performance: { now: () => 100 },
    encodeURIComponent, decodeURIComponent,
    CSS: { escape: (s) => String(s).replace(/([^\w-])/g, "\\$1"), supports: () => true },
    HTMLDialogElement: { prototype: {} },
  };
  ctx.window = ctx; ctx.globalThis = ctx;
  vm.createContext(ctx);
  vm.runInContext(i18nSrc, ctx, { filename: "i18n.js" });

  const openedFiles = [];
  const openedWorkers = [];
  const marker = "  boot();\n})();";
  const hook = [
    "  openFile = (p, o) => { globalThis.__openedFiles.push({ path: String(p || ''), hasReturn: Boolean(o && o.returnTo) }); };",
    "  openWorkerDrawer = (o) => { globalThis.__openedWorkers.push({ worker: String(o && o.worker || ''), title: String(o && o.title || ''), hasReturn: Boolean(o && o.returnTo) }); };",
    "  globalThis.__T = {",
    "    setView: (v) => { view = v; },",
    "    setState: (st) => { localState = Object.assign({ agents: [], shells: [], workspaces: [], panes: [], ok: true }, st); state = mergedState(); },",
    "    setSup: (s) => { sup = normSup(s); },",
    "    setNotebookData: (d) => { notebookData = d; },",
    "    syncNotebookVisibility, switchNotebookTab, renderNotebook,",
    "    getNotesExpanded: () => notesExpanded,",
    "  };",
    "})();",
  ].join("\n");
  ctx.__openedFiles = openedFiles;
  ctx.__openedWorkers = openedWorkers;
  assert.equal(appSrc.includes(marker), true, label + ": expected boot marker");
  vm.runInContext(appSrc.replace(marker, hook), ctx, { filename: label });
  const T = ctx.__T;

  const parseAttrs = (tagHtml) => {
    const ds = {};
    for (const m of tagHtml.matchAll(/data-([a-z0-9-]+)="([^"]*)"/g)) {
      ds[m[1].replace(/-([a-z])/g, (_, c) => c.toUpperCase())] = m[2];
    }
    return ds;
  };
  const clickAttrInTasks = (attrName, attrVal) => {
    const html = getEl("#np-tasks-list").innerHTML;
    const re = new RegExp('<button[^>]*' + attrName + '="' + attrVal.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + '"[^>]*>[\\s\\S]*?<\\/button>');
    const m = html.match(re);
    assert.equal(Boolean(m), true, label + ": expected button " + attrName + "=" + attrVal + " in #np-tasks-list");
    const btn = makeEl("btn", "BUTTON");
    btn.dataset = parseAttrs(m[0]);
    btn.closest = (sel) => (sel === "[" + attrName + "]" ? btn : null);
    getEl("#notes-pane").dispatch("click", { target: btn });
  };
  const clickAdHocToggle = () => {
    const html = getEl("#np-tasks-list").innerHTML;
    const m = html.match(/<button[^>]*data-np-adhoc-toggle[^>]*>[\s\S]*?<\/button>/);
    assert.equal(Boolean(m), true, label + ": expected ad-hoc toggle button");
    const btn = makeEl("adhoc", "BUTTON");
    btn.dataset = parseAttrs(m[0]);
    btn.closest = (sel) => (sel === "[data-np-adhoc-toggle]" ? btn : null);
    getEl("#notes-pane").dispatch("click", { target: btn });
  };
  const cardHtmlOf = (taskId) => {
    const html = getEl("#np-tasks-list").innerHTML;
    const parts = html.split('<li class="np-task-card');
    for (const p of parts) if (p.includes('data-np-task-card="' + taskId + '"')) return '<li class="np-task-card' + p;
    return "";
  };
  const mainBtnOf = (taskId) => {
    const card = cardHtmlOf(taskId);
    const m = card.match(/<button[^>]*class="np-item[\s\S]*?<\/button>/);
    return m ? m[0] : "";
  };

  ctx.window.CollieI18n.setLang("zh");
  T.setView("collie");
  T.setState({ agents: [] });
  T.setSup({ router: { status: "idle", alive: true }, entries: [], workers: [], pending: [] });
  T.setNotebookData({
    date: "2026-12-07",
    tasks: [
      // 1) Stuck + checklist + 2 workers -> red 12px np-ring, single-signal tail MUST be 卡住 (NOT 2/3, NOT 2 在跑)
      {
        id: "t-stuck-ring",
        kind: "task",
        title: "发布灰度回归",
        note: "集成验收等待审批权限，先排查环境变量配置。",
        tone: "attn",
        worker: "wk-ver",
        workers: [
          { name: "wk-ver", label: "集成验收", status: "blocked" },
          { name: "wk-api", label: "后端接口", status: "working" },
        ],
        progress_done: 2,
        progress_in_progress: 1,
        progress_total: 3,
        path: "tasks/t-stuck-ring.md",
        file_path: "~/.collie/router/memory/tasks/t-stuck-ring.md",
      },
      // 2) Active + checklist + 3 workers -> monochrome 12px np-ring, single-signal tail MUST be 2/3 (NOT 3 在跑)
      {
        id: "t-prog-ring",
        kind: "task",
        title: "索引重构主线",
        note: "已完成切片写入，正在核对抽样精度。",
        tone: "active",
        worker: "wk-1",
        workers: [
          { name: "wk-1", label: "写入切片", status: "working" },
          { name: "wk-2", label: "抽样校验", status: "working" },
          { name: "wk-3", label: "压测对账", status: "working" },
        ],
        progress_done: 2,
        progress_in_progress: 0,
        progress_total: 3,
        path: "tasks/t-prog-ring.md",
        file_path: "~/.collie/router/memory/tasks/t-prog-ring.md",
      },
      // 3) Active + NO checklist + 3 workers -> degrades to .np-dot, single-signal tail MUST be 3 在跑
      {
        id: "t-workers-only",
        kind: "task",
        title: "日志采样清理",
        note: "三路并行扫描归档目录。",
        tone: "active",
        worker: "wk-s1",
        workers: [
          { name: "wk-s1", label: "节点 A", status: "working" },
          { name: "wk-s2", label: "节点 B", status: "working" },
          { name: "wk-s3", label: "节点 C", status: "working" },
        ],
        path: "tasks/t-workers-only.md",
        file_path: "~/.collie/router/memory/tasks/t-workers-only.md",
      },
      // 4) Two ad-hoc uncovered active workers (1 running, 1 stuck) -> folded at bottom
      {
        id: "w:wk-quick-1",
        kind: "ad_hoc",
        ad_hoc: true,
        title: "查构建日志",
        note: "正在检查失败步骤",
        tone: "active",
        worker: "wk-quick-1",
        workers: [{ name: "wk-quick-1", label: "查构建日志", status: "working" }],
      },
      {
        id: "w:wk-quick-2",
        kind: "ad_hoc",
        ad_hoc: true,
        title: "修 lint 告警",
        note: "等待确认依赖版本",
        tone: "attn",
        worker: "wk-quick-2",
        workers: [{ name: "wk-quick-2", label: "修 lint 告警", status: "blocked" }],
      },
    ],
    plans: [],
    artifacts: [],
    timers: [{ id: "tm1", spec: "daily 09:00", text: "每日巡检", next_run: "2026-12-08T09:00:00Z" }],
  });
  T.syncNotebookVisibility({ immediate: true });
  T.switchNotebookTab("notes");
  T.renderNotebook();

  // Badge reflects 3 main tasks (not inflated by 2 ad-hoc workers)
  assert.equal(getEl("#np-tasks-cnt").textContent, "3", label + ": tab badge shows 3 main tasks only");
  assert.equal(getEl("#np-tasks-more").hidden, true, label + ": 3 main tasks fit compact limit with no +N pill");

  // Single-signal tail & 12px np-ring vs .np-dot degradation
  const bStuck = mainBtnOf("t-stuck-ring");
  assert.equal(bStuck.includes('class="np-ring np-task-ring is-stuck"'), true, label + ": stuck checklist task renders red 12px np-ring");
  assert.equal(bStuck.includes('class="np-item-cue is-stuck"') && bStuck.includes(">卡住<"), true, label + ": stuck priority tail is 卡住");
  assert.equal(bStuck.includes("np-item-stat"), false, label + ": stuck row must NOT stack second tail (no 2/3 or N 在跑)");
  assert.equal((bStuck.match(/class="np-item-(?:cue|stat)/g) || []).length, 1, label + ": strictly 1 tail signal");

  const bProg = mainBtnOf("t-prog-ring");
  assert.equal(bProg.includes('class="np-ring np-task-ring"'), true, label + ": active checklist task renders monochrome 12px np-ring");
  assert.equal(bProg.includes('class="np-item-stat"') && bProg.includes(">2/3<"), true, label + ": checklist progress beats worker count (2/3)");
  assert.equal(bProg.includes("在跑"), false, label + ": progress row must NOT also render N 在跑");
  assert.equal((bProg.match(/class="np-item-(?:cue|stat)/g) || []).length, 1, label + ": strictly 1 tail signal on progress row");

  const bWorkers = mainBtnOf("t-workers-only");
  assert.equal(bWorkers.includes('class="np-dot"'), true, label + ": task without checklist degrades to .np-dot");
  assert.equal(bWorkers.includes("np-task-ring"), false, label + ": task without checklist renders no ring");
  assert.equal(bWorkers.includes('class="np-item-stat"') && bWorkers.includes(">3 在跑<"), true, label + ": non-checklist multi-worker task shows 3 在跑");

  // Unified row click expands in-place (not hijacked by worker drawer) & exposes stage + worker short links + 全文
  assert.equal(cardHtmlOf("t-stuck-ring").includes('class="np-task-card is-open"'), false, label + ": task starts collapsed");
  clickAttrInTasks("data-np-task-toggle", "t-stuck-ring");
  assert.equal(openedWorkers.length, 0, label + ": clicking main row must NOT hijack to worker drawer");
  assert.equal(openedFiles.length, 0, label + ": clicking main row must NOT immediately navigate away");
  const openCard = cardHtmlOf("t-stuck-ring");
  assert.equal(openCard.includes('class="np-task-card is-open"'), true, label + ": clicking main row opens card in-place");
  assert.equal(openCard.includes('aria-expanded="true"'), true, label + ": main row updates aria-expanded=true");
  assert.equal(openCard.includes('class="np-item-note np-task-stage"') && openCard.includes("集成验收等待审批权限"), true, label + ": expanded card shows 2-line stage sentence");
  assert.equal(openCard.includes('class="np-task-link is-stuck"') && openCard.includes(">集成验收<"), true, label + ": stuck worker short link highlighted in red");
  assert.equal(openCard.includes('class="np-task-link" data-np-task-worker="wk-api"') && openCard.includes(">后端接口<"), true, label + ": non-stuck worker short link stays calm monochrome");
  assert.equal(openCard.includes("np-task-doc") && openCard.includes(">全文<"), true, label + ": expanded card exposes 全文 markdown entry");
  assert.equal(openCard.includes("每日巡检"), false, label + ": expanded card must NOT duplicate timer rows");
  assert.equal(openCard.includes("归档"), false, label + ": expanded card must NOT contain archive buttons");
  const expSlice = openCard.slice(openCard.indexOf('class="np-task-exp"'));
  assert.equal(expSlice.includes("np-dot"), false, label + ": expanded worker links omit duplicate status dots");
  assert.equal(expSlice.includes("在跑"), false, label + ": expanded worker links omit redundant 在跑 wording");

  // Clicking worker #2 short link opens wk-api drawer; clicking 全文 opens task markdown preview
  clickAttrInTasks("data-np-task-worker", "wk-api");
  assert.equal(openedWorkers.length, 1, label + ": worker short link opens worker drawer");
  assert.equal(openedWorkers[0].worker, "wk-api", label + ": opens clicked second worker wk-api (not collapsed to first)");
  assert.equal(openedWorkers[0].hasReturn, true, label + ": preserves notebook returnTo");

  clickAttrInTasks("data-np-task-doc", "~/.collie/router/memory/tasks/t-stuck-ring.md");
  assert.equal(openedFiles.length, 1, label + ": 全文 link opens task markdown preview");
  assert.equal(openedFiles[0].path, "~/.collie/router/memory/tasks/t-stuck-ring.md", label + ": opens exact task markdown file");
  assert.equal(openedFiles[0].hasReturn, true, label + ": 全文 preserves notebook returnTo");

  // Clicking main row again collapses in-place
  clickAttrInTasks("data-np-task-toggle", "t-stuck-ring");
  assert.equal(cardHtmlOf("t-stuck-ring").includes('class="np-task-card is-open"'), false, label + ": second click collapses card in-place");

  // Bottom ad-hoc worker fold row: collapsed by default when main tasks exist, expands on click
  const listHtml = getEl("#np-tasks-list").innerHTML;
  assert.equal(listHtml.includes("另有 2 个临时任务在跑"), true, label + ": bottom fold shows 另有 2 个临时任务在跑");
  assert.equal(listHtml.includes('class="np-adhoc-row is-open"'), false, label + ": bottom ad-hoc row starts collapsed");
  clickAdHocToggle();
  const listAfterAdHoc = getEl("#np-tasks-list").innerHTML;
  assert.equal(listAfterAdHoc.includes('class="np-adhoc-row is-open"'), true, label + ": clicking ad-hoc row expands in-place");
  assert.equal(listAfterAdHoc.includes('data-np-task-worker="wk-quick-1"') && listAfterAdHoc.includes('class="np-task-link is-stuck" data-np-task-worker="wk-quick-2"'), true, label + ": ad-hoc expanded short links highlight stuck worker only");
  clickAttrInTasks("data-np-task-worker", "wk-quick-2");
  assert.equal(openedWorkers.length, 2, label + ": clicking ad-hoc short link opens worker drawer");
  assert.equal(openedWorkers[1].worker, "wk-quick-2");
  clickAdHocToggle();
  assert.equal(getEl("#np-tasks-list").innerHTML.includes('class="np-adhoc-row is-open"'), false, label + ": clicking ad-hoc row again collapses");

  // Bilingual switch to English updates tail, 全文 -> Doc, and ad-hoc fold copy cleanly
  ctx.window.CollieI18n.setLang("en");
  T.renderNotebook();
  const enHtml = getEl("#np-tasks-list").innerHTML;
  assert.equal(enHtml.includes(">3 live<"), true, label + ": English running count tail renders 3 live");
  assert.equal(enHtml.includes(">Doc<"), true, label + ": English full doc link renders Doc");
  assert.equal(enHtml.includes("2 more ad-hoc running"), true, label + ": English ad-hoc fold renders 2 more ad-hoc running");
  ctx.window.CollieI18n.setLang("zh");

  // Ad-hoc only (0 main tasks): badge shows ad-hoc count, omits empty placeholder
  T.setNotebookData({
    date: "2026-12-07",
    tasks: [
      { id: "w:wk-solo", kind: "ad_hoc", ad_hoc: true, title: "临时跑脚本", tone: "active", worker: "wk-solo", workers: [{ name: "wk-solo", label: "临时跑脚本", status: "working" }] },
    ],
    plans: [], artifacts: [], timers: [],
  });
  T.renderNotebook();
  assert.equal(getEl("#np-tasks-cnt").textContent, "1", label + ": ad-hoc-only state shows badge count 1");
  assert.equal(getEl("#np-tasks-list").innerHTML.includes("1 个临时任务在跑"), true, label + ": ad-hoc-only state renders concise ad-hoc row");
  assert.equal(getEl("#np-tasks-list").innerHTML.includes("暂无进行中事项"), false, label + ": ad-hoc-only state must not show empty placeholder");
}

runSuite("web/app.js", bundle.readWebAppJS(rootDir));
runSuite("docs/demo/app.js", fs.readFileSync(path.join(rootDir, "docs", "demo", "app.js"), "utf8"));
console.log("OK_NOTEBOOK_INPROGRESS_LIGHT_PROGRESS");
`

	out, err := runNodeScript(t, script, rootDir)
	if err != nil {
		t.Fatalf("notebook in-progress contract test failed: %v\n%s", err, strings.TrimSpace(string(out)))
	}
	if !strings.Contains(string(out), "OK_NOTEBOOK_INPROGRESS_LIGHT_PROGRESS") {
		t.Fatalf("unexpected output: %s", string(out))
	}
}
