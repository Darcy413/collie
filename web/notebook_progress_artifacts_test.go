package web

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNotebookProgressAndArtifactsContracts(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	threadJSPath := filepath.Join(tmpDir, "app-thread.js")
	panelsJSPath := filepath.Join(tmpDir, "app-panels.js")
	workerJSPath := filepath.Join(tmpDir, "app-worker.js")
	viewerJSPath := filepath.Join(tmpDir, "app-viewer.js")
	appCSSPath := filepath.Join(tmpDir, "app.css")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	if err := os.WriteFile(threadJSPath, AppThreadJS(), 0o600); err != nil {
		t.Fatalf("write app-thread.js: %v", err)
	}
	if err := os.WriteFile(panelsJSPath, AppPanelsJS(), 0o600); err != nil {
		t.Fatalf("write app-panels.js: %v", err)
	}
	if err := os.WriteFile(workerJSPath, AppWorkerJS(), 0o600); err != nil {
		t.Fatalf("write app-worker.js: %v", err)
	}
	if err := os.WriteFile(viewerJSPath, AppViewerJS(), 0o600); err != nil {
		t.Fatalf("write app-viewer.js: %v", err)
	}
	if err := os.WriteFile(appCSSPath, AppCSS(), 0o600); err != nil {
		t.Fatalf("write app.css: %v", err)
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const appSrc = fs.readFileSync(process.argv[1], "utf8");
const threadSrc = fs.readFileSync(process.argv[2], "utf8");
const panelsSrc = fs.readFileSync(process.argv[3], "utf8");
const cssSrc = fs.readFileSync(process.argv[4], "utf8");
const workerSrc = fs.readFileSync(process.argv[5], "utf8");
const viewerSrc = fs.readFileSync(process.argv[6], "utf8");
const htmlSrc = fs.readFileSync(path.join(process.cwd(), "index.html"), "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const demoJSSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.js"), "utf8");
const demoViewerSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app-viewer.js"), "utf8");
const demoThreadSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app-thread.js"), "utf8");
const demoCSSSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.css"), "utf8");

// ── 1) HTML / CSS / Demo / i18n structural contracts ──────────────────────
assert.ok(htmlSrc.includes('id="td-urgent-hint"'), "index.html must include #td-urgent-hint");
assert.ok(htmlSrc.includes('id="td-progress"'), "index.html must include #td-progress");
assert.ok(htmlSrc.includes('id="td-artifacts"'), "index.html must include #td-artifacts");
assert.ok(htmlSrc.includes('id="td-sync-progress"'), "index.html must include #td-sync-progress");
assert.ok(htmlSrc.includes('data-i18n="notes.todayFiles">近期产物<'), "notebook artifacts title updated to 近期产物");

// P0-3 compact mode must NOT hide .np-task-ring!
assert.ok(
  !/\.notepane:not\(\.is-expanded\)\s+\.th-pop-main\s*>\s*\.np-task-ring/.test(cssSrc),
  "compact notebook CSS must not hide .np-task-ring"
);
assert.ok(cssSrc.includes(".td-prog-panel") && cssSrc.includes(".td-artifacts") && cssSrc.includes(".td-sync-progress") && cssSrc.includes(".mem-done-steps"), "app.css must include P0-2/P0-3/P0-4/P1-1 rules");
assert.ok(cssSrc.includes(".np-file.is-cur::before"), "app.css must include current-topic left bar highlight for .np-file.is-cur");
assert.ok(demoCSSSrc.includes(".td-artifacts") && demoCSSSrc.includes(".td-sync-progress"), "docs/demo/app.css must be synced");
assert.ok((demoJSSrc.includes("findSmartProgressAnchor") || demoViewerSrc.includes("findSmartProgressAnchor")) && demoThreadSrc.includes("renderThreadProgress"), "docs/demo JS bundles must be synced");
for (const key of [
  "drawer.threadArtifactsAria",
  "drawer.threadProgressCur",
  "drawer.viewTaskNote",
  "drawer.earlierOptHint",
  "drawer.syncProgress",
  "drawer.syncProgressPrompt",
  "mem.foldedDoneSteps",
]) {
  assert.ok(i18nSrc.includes('"' + key + '"'), "i18n.js missing key " + key);
}

// ── 2) P0-1 source contracts: no scrollTop=0 switch fallback, worker return uses tail ──
assert.ok(
  !threadSrc.includes("if (!focusAlreadyAligned && switched) {\n            setTdScrollTop(0, 120);"),
  "thread drawer switch fallback must not reset to scrollTop=0"
);
assert.ok(
  threadSrc.includes("computeDrawerBottomAnchorScrollTop()"),
  "thread drawer must use computeDrawerBottomAnchorScrollTop for bottom anchor & tall-node protection"
);
assert.ok(
  workerSrc.includes("defaultBottom: true") && !workerSrc.includes('openThreadDrawer(rootId, "", rootId, { preserveReturnStack: true })'),
  "worker drawer linked thread return must pass defaultBottom and latest anchor instead of rootId"
);
assert.ok(
  threadSrc.includes('fetchOpts?.tail ? "&tail=1" : ""'),
  "fetchThreadTopic must pass &tail=1 for tail-anchored page opens"
);

// ── 3) P0-2 behavioral tests: findSmartProgressAnchor + isProgressMarkdownPath ──
function extractFn(src, name) {
  const re = new RegExp("\\n( {2,4})function " + name + "\\(");
  const m = re.exec(src);
  assert.ok(m, "function not found: " + name);
  const indent = m[1];
  const start = m.index + 1;
  const endMarker = "\n" + indent + "}";
  const end = src.indexOf(endMarker, start);
  assert.ok(end > start, "unclosed function: " + name);
  return src.slice(start, end + endMarker.length);
}

const p02Ctx = vm.createContext({
  String, RegExp, Number, Math, Array, Object,
});
vm.runInContext(
  extractFn(viewerSrc, "normalizeMdAnchorText") + "\n" +
  extractFn(viewerSrc, "stripMdLineForAnchor") + "\n" +
  extractFn(viewerSrc, "isProgressMarkdownPath") + "\n" +
  extractFn(viewerSrc, "findSmartProgressAnchor"),
  p02Ctx
);

assert.equal(p02Ctx.isProgressMarkdownPath("~/.collie/router/memory/okr.md"), true);
assert.equal(p02Ctx.isProgressMarkdownPath("~/.collie/router/memory/tasks/release-v2.md"), true);
assert.equal(p02Ctx.isProgressMarkdownPath("~/.collie/router/memory/tasks/index.md"), false);
assert.equal(p02Ctx.isProgressMarkdownPath("~/docs/DESIGN.md"), false);

const sampleTaskDoc = [
  "# 示例任务",
  "- [x] 步骤 1",
  "- [x] 步骤 2",
  "- [x] 步骤 3",
  "- [x] 步骤 4",
  "- [x] 步骤 5",
  "- [~] 跑临时库演练",
  "- [ ] 灰度切换",
  "- [ ] 清理收尾",
].join("\n");
const doingAnchor = p02Ctx.findSmartProgressAnchor(sampleTaskDoc);
assert.equal(doingAnchor.line, 7, "must target first [~] line (7)");
assert.equal(doingAnchor.title, "跑临时库演练");

const todoOnlyDoc = "# OKR\n- [x] 已完成 A\n- [ ] 待办 B\n- [ ] 待办 C\n";
const todoAnchor = p02Ctx.findSmartProgressAnchor(todoOnlyDoc);
assert.equal(todoAnchor.line, 3, "must target first [ ] when no [~] exists");
assert.equal(todoAnchor.title, "待办 b");

const doneOnlyDoc = "# OKR Done\n- [x] 已完成 A\n- [x] 已完成 B\n";
assert.equal(p02Ctx.findSmartProgressAnchor(doneOnlyDoc), null, "all-done doc stays at top");
assert.equal(p02Ctx.findSmartProgressAnchor("# 普通文档\n正文段落\n"), null, "plain doc stays at top");

// ── 4) P0-2 Memory page leading [x] folding behavioral test ──
const memCtx = vm.createContext({
  String, RegExp, Array, Object,
  esc: (s) => String(s || "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c])),
  tx: (_k, fb, vars) => String(fb || "").replace(/\{(\w+)\}/g, (_, k) => (vars && vars[k] !== undefined ? String(vars[k]) : "")),
  md: (s) => "<md>" + s + "</md>",
  stripLeadingMemHeading: (s) => s,
});
vm.runInContext(
  'const MEM_TASK_FILE_RE = /^tasks\\/(?!index\\.md$)[^/]+\\.md$/i;\n' +
  'const MEM_CHK_DONE_RE = /^[-*+•]\\s+` + "`" + `?\\[[xX]\\]` + "`" + `?\\s+/;\n' +
  'const MEM_CHK_OPEN_RE = /^[-*+•]\\s+` + "`" + `?\\[[ ~/]\\]` + "`" + `?\\s+/;\n' +
  extractFn(panelsSrc, "renderMemoryFileBodyHtml"),
  memCtx
);

const foldedTaskHtml = memCtx.renderMemoryFileBodyHtml("tasks/demo.md", sampleTaskDoc, false, false);
assert.ok(foldedTaskHtml.includes('<details class="mem-done-steps"><summary>已完成 5 项</summary>'), "tasks/*.md must fold 5 leading [x] items into native <details>: " + foldedTaskHtml);
assert.ok(foldedTaskHtml.includes("- [~] 跑临时库演练"), "in-progress item must remain outside fold");
const plainNoteHtml = memCtx.renderMemoryFileBodyHtml("notes/spec.md", sampleTaskDoc, false, false);
assert.ok(!plainNoteHtml.includes("mem-done-steps"), "regular notes/*.md must not be folded");
const searchTaskHtml = memCtx.renderMemoryFileBodyHtml("tasks/demo.md", sampleTaskDoc, false, true);
assert.ok(!searchTaskHtml.includes("mem-done-steps"), "searching mode must not hide matches inside fold");

// ── 5) P0-4 Thread drawer client-side artifact extraction & URL dedup behavioral test ──
const artCtx = vm.createContext({
  String, RegExp, Array, Object, Map, Set, URL, Date, Number,
  __S: { notebookData: { artifacts: [] } },
  activeThreadTopic: () => ({
    root_id: "e1",
    artifacts: [
      { kind: "link", url: "https://example.com/docs/spec?utm_source=old#s1", name: "example.com", title: "技术方案 v1", ext: "doc", entry_id: "e2", at: "2026-12-20T10:00:00Z" },
    ],
  }),
  toValidTs: (v) => { const t = Date.parse(v || ""); return Number.isFinite(t) ? t : 0; },
  entryIdNum: (id) => Number(String(id || "").replace(/^e/, "")) || 0,
  normalizeTopicKey: (s) => String(s || "").trim().toLowerCase(),
});
vm.runInContext(
  extractFn(threadSrc, "tdNormalizeArtifactUrl") + "\n" +
  extractFn(threadSrc, "extractThreadArtifacts"),
  artCtx
);

const extracted = artCtx.extractThreadArtifacts({
  rootId: "e1",
  topicKey: "archspec",
  list: [
    {
      id: "e3",
      role: "collie",
      at: "2026-12-22T09:00:00Z",
      source_url: "https://example.com/chat/source-only",
      files: ["~/docs/DESIGN.md"],
      text: [
        "更新了 [技术方案 v2](https://example.com/docs/spec/?from=share#top)",
        "来源：https://example.com/chat/source-only",
        "图片：![pic](https://cdn.example.com/a/b.png)",
        "裸链噪声：https://example.com/hello",
        "PR：https://github.com/org/repo/pull/99",
      ].join("\n"),
    },
  ],
});
assert.equal(extracted.length, 3, "expect 3 clean artifacts (deduped spec v2, DESIGN.md, PR #99): " + JSON.stringify(extracted));
const specItem = extracted.find((a) => a.kind === "link" && a.url.includes("/docs/spec"));
assert.ok(specItem && specItem.title === "技术方案 v2", "dedup must preserve latest title: " + JSON.stringify(specItem));
assert.ok(extracted.some((a) => a.kind === "file" && a.path === "~/docs/DESIGN.md"), "local file must be included");
assert.ok(extracted.some((a) => a.kind === "link" && a.url.includes("/pull/99")), "PR bare URL must be included");
assert.ok(!extracted.some((a) => String(a.url).includes("source-only") || String(a.url).includes(".png") || String(a.url).includes("/hello")), "noise URLs must be excluded");

// ── 6) P0-1 / P0-3 / P1-1 DOM behavior tests (urgent hint, tall bottom anchor, progress timeline, sync btn) ──
const makeMiniEl = () => {
  const cls = new Set();
  return {
    hidden: true,
    innerHTML: "",
    value: "",
    scrollTop: 0,
    scrollHeight: 2400,
    clientHeight: 600,
    classList: { toggle(k, f) { if (f) cls.add(k); else cls.delete(k); }, contains(k) { return cls.has(k); } },
    querySelectorAll() { return []; },
    getBoundingClientRect() { return { top: 0, height: 600 }; },
  };
};
const tdUrgentHintEl = makeMiniEl();
const tdProgressEl = makeMiniEl();
const tdWorkersEl = makeMiniEl();
const tdArtifactsEl = makeMiniEl();
const tdBodyEl = makeMiniEl();
const tdWorkingEl = makeMiniEl();
const tdSyncProgressBtn = makeMiniEl();
const tdTargetReset = makeMiniEl();
const tdInput = makeMiniEl();
const lastTallNode = { getBoundingClientRect: () => ({ top: 200, height: 1100 }) };
const tdListEl = { querySelectorAll: () => [lastTallNode], lastElementChild: lastTallNode };
const tdCtx = vm.createContext({
  String, RegExp, Array, Object, Map, Set, Number, Math, Date, JSON,
  __S: {
    activeThreadRoot: "e1",
    activeThreadAnchor: "e80",
    sup: {
      topics: [{
        root_id: "e1",
        pending_kind: "opt",
        pending_ids: ["e5"],
        focus_id: "e5",
        progress: {
          task_id: "demo",
          file_path: "~/.collie/router/memory/tasks/demo.md",
          done: 3, doing: 1, total: 5,
          current: "跑临时库演练",
          phases: [
            { text: "步骤 1", status: "done" },
            { text: "跑临时库演练", status: "doing" },
            { text: "灰度发布", status: "todo" },
          ],
        },
      }],
    },
  },
  tdDrawer: { querySelector: () => ({ classList: { toggle() {} } }) },
  tdUrgentHintEl, tdProgressEl, tdWorkersEl, tdArtifactsEl, tdBodyEl, tdListEl, tdWorkingEl,
  tdSyncProgressBtn, tdTargetReset, tdInput, tdComposer: { _files: [] },
  tdUrgentHintSig: "", tdUrgentHintDismissedRoot: "", tdProgSig: "", tdProgExpandedRoot: "",
  tdOpenUrgentCtx: null, tdSyncProgressSending: false, tdSyncProgressCooldownByRoot: new Map(),
  ICON_TD_STEP_DONE: "<svg/>",
  esc: (s) => String(s || "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c])),
  tx: (_k, fb, vars) => String(fb || "").replace(/\{(\w+)\}/g, (_, k) => (vars && vars[k] !== undefined ? String(vars[k]) : "")),
  curLang: () => "zh",
  activePending: () => [{ id: "e5" }],
  isPendingChatDelete: () => false,
  entryKey: (m) => m?.id || "",
  extractThreadWorkers: () => [],
  taskRingSVG: () => '<svg class="np-task-ring"/>',
  isHubDisconnected: () => false,
  computeReplyThreads: () => ({ allThreads: new Map() }),
  allKnownEntries: () => [],
  activeThreadTopic: () => null,
  resolveThread: () => null,
});
vm.runInContext(
  extractFn(threadSrc, "syncTdHeadStripState") + "\n" +
  extractFn(threadSrc, "resolveThreadUrgentTarget") + "\n" +
  extractFn(threadSrc, "renderThreadUrgentHint") + "\n" +
  extractFn(threadSrc, "renderThreadProgress") + "\n" +
  extractFn(threadSrc, "computeDrawerBottomAnchorScrollTop") + "\n" +
  extractFn(threadSrc, "syncThreadSyncProgressBtn"),
  tdCtx
);

// Far-away urgent item (e5 in 10-msg list) -> renders frameless hint, not near tail.
const thFar = {
  rootId: "e1", closed: false, hasNewer: false, routerBusy: false,
  latest: { id: "e80" },
  list: [{ id: "e5" }, { id: "e76" }, { id: "e77" }, { id: "e78" }, { id: "e79" }, { id: "e80" }],
};
tdCtx.renderThreadUrgentHint(thFar);
assert.equal(tdUrgentHintEl.hidden, false, "far-away pending card must render #td-urgent-hint");
assert.ok(tdUrgentHintEl.innerHTML.includes("有更早待拍板") && tdUrgentHintEl.innerHTML.includes('data-td-urgent-goto="e5"'));

// Near-tail urgent item (within last 3) -> does NOT render #td-urgent-hint (gets in-place pulse instead).
const thNear = {
  rootId: "e1", closed: false, hasNewer: false, routerBusy: false,
  latest: { id: "e80" },
  list: [{ id: "e77" }, { id: "e5" }, { id: "e80" }],
};
tdCtx.renderThreadUrgentHint(thNear);
assert.equal(tdUrgentHintEl.hidden, true, "near-tail urgent item must not render far-away hint");

// Tall final message (> 1.5x viewport): idle aligns top of tall message; live working stays at scrollHeight.
tdWorkingEl.hidden = true;
assert.equal(tdCtx.computeDrawerBottomAnchorScrollTop(), 184, "idle tall final node (>1.5x viewport) aligns top cleanly");
tdWorkingEl.hidden = false;
assert.equal(tdCtx.computeDrawerBottomAnchorScrollTop(), 2400, "live #td-working must stay anchored to bottom scrollHeight");

// P0-3 progress strip: collapsed by default, expands .md-steps + task note link; idle chat has 0px hidden.
tdCtx.renderThreadProgress(thFar, true);
assert.equal(tdProgressEl.hidden, false, "topic with progress renders #td-progress");
assert.ok(tdProgressEl.innerHTML.includes("3/5") && tdProgressEl.innerHTML.includes("当前：跑临时库演练") && tdProgressEl.innerHTML.includes('id="td-prog-panel" hidden'));
tdCtx.tdProgExpandedRoot = "e1";
tdCtx.renderThreadProgress(thFar, true);
assert.ok(tdProgressEl.innerHTML.includes("ol class=\"md-steps td-prog-steps\"") && tdProgressEl.innerHTML.includes("查看任务笔记") && !tdProgressEl.innerHTML.includes('id="td-prog-panel" hidden'));
tdCtx.renderThreadProgress({ rootId: "e999", list: [] }, true);
assert.equal(tdProgressEl.hidden, true, "normal chat topic without progress keeps #td-progress hidden");

// P1-1 sync progress button: empty idle -> visible; typing text -> hidden; busy -> hidden.
tdInput.value = "";
tdTargetReset.hidden = true;
tdCtx.syncThreadSyncProgressBtn(thFar);
assert.equal(tdSyncProgressBtn.hidden, false, "empty idle composer must show #td-sync-progress");
tdInput.value = "hello";
tdCtx.syncThreadSyncProgressBtn(thFar);
assert.equal(tdSyncProgressBtn.hidden, true, "non-empty composer must hide #td-sync-progress");
tdInput.value = "";
tdCtx.syncThreadSyncProgressBtn({ ...thFar, routerBusy: true });
assert.equal(tdSyncProgressBtn.hidden, true, "routerBusy topic must hide #td-sync-progress");

assert.ok(
  threadSrc.includes("tdSyncProgressCooldownByRoot"),
  "P1-1 sync progress button must enforce anti-double-click cooldown"
);

console.log("ALL_NOTEBOOK_PROGRESS_ARTIFACTS_CONTRACTS_OK");
`

	out, err := runNodeScript(t, ".", script, appJSPath, threadJSPath, panelsJSPath, appCSSPath, workerJSPath, viewerJSPath)
	if err != nil {
		t.Fatalf("node contract test failed: %v\n%s", err, out)
	}
}
