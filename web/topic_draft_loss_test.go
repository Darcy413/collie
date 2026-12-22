package web

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTopicDraftLossRegressions(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..")
	script := `
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const assert = require("node:assert/strict");

const receiptsSrc = fs.readFileSync(path.resolve("web/js/04b-collie-chat-receipts.js"), "utf8");
const drawerSrc = fs.readFileSync(path.resolve("web/js/17-thread-drawer.js"), "utf8");
const bootSrc = fs.readFileSync(path.resolve("web/js/20-input-menus-boot.js"), "utf8");

function sliceBetween(src, startMarker, endMarker, label) {
  const s = src.indexOf(startMarker);
  assert.ok(s >= 0, "missing start marker for " + label + ": " + startMarker);
  const e = src.indexOf(endMarker, s + startMarker.length);
  assert.ok(e >= 0, "missing end marker for " + label + ": " + endMarker);
  return src.slice(s, e);
}

// Extract real production code blocks for C1-C4.
const storeHelpersSrc = sliceBetween(
  receiptsSrc,
  "  function readDraftMapFromStore(key) {",
  "  function hydrateInlineDraftsFromStore() {",
  "readDraftMapFromStore/writeDraftMapToStore",
);

const draftHelpersSrc = sliceBetween(
  drawerSrc,
  "  var _threadDraftsMap;",
  "  function focusThreadDrawerInput() {",
  "thread draft helpers",
);

const openSwitchSrc = sliceBetween(
  drawerSrc,
  "    const switchedRoot = __S.activeThreadRoot !== realRoot;",
  "    __S.activeThreadAnchor = anchorId || targetId;",
  "openThreadDrawer draft/file swap",
);

const openReplyResetSrc = sliceBetween(
  drawerSrc,
  "      hideTopicMergeBar(\"drawer\");\n      if (switchedRoot) restoreThreadReply(realRoot);",
  "      __S.tdLastSig = \"\";",
  "openThreadDrawer reply reset",
);

const closeFnSrc = drawerSrc.slice(drawerSrc.indexOf("  function closeThreadDrawer("));
const closeReplySrc = sliceBetween(
  closeFnSrc,
  "    const closingReplyRoot = __S.activeThreadRoot;",
  "    __S.tdLastSig = \"\";",
  "closeThreadDrawer reply clear",
);

const tdTargetResetHandlerSrc = sliceBetween(
  drawerSrc,
  "    tdTargetReset?.addEventListener(\"click\", () => {",
  "    tdSyncProgressBtn?.addEventListener(\"click\"",
  "tdTargetReset handler",
);

const tdComposerBindSrc = sliceBetween(
  drawerSrc,
  "      tdComposerCtrl = bindComposer(tdComposer, tdInput, async (text, ctx) => {",
  "    tdGripEl?.addEventListener(\"pointerdown\"",
  "tdComposer bindComposer call",
);

const bindComposerSrc = sliceBetween(
  bootSrc,
  "  function bindComposer(form, input, send, machine, opts = {}) {",
  "  bindComposer($(\"#composer\")",
  "bindComposer",
);

function makeStore() {
  const data = new Map();
  return {
    get(k, fallback) { return data.has(k) ? JSON.parse(JSON.stringify(data.get(k))) : fallback; },
    set(k, v) { data.set(k, JSON.parse(JSON.stringify(v))); },
    del(k) { data.delete(k); },
    _raw: data,
  };
}

function makeForm() {
  const listeners = new Map();
  const form = {
    _files: [],
    revoked: [],
    cleared: 0,
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    dispatch(type, ev = {}) {
      for (const fn of (listeners.get(type) || [])) fn({ preventDefault() {}, ...ev });
    },
    _takeFiles() {
      const taken = form._files;
      form._files = [];
      return taken;
    },
    _restoreFiles(files) {
      if (!files?.length) return;
      form._files = [...files, ...form._files];
    },
    _revokeFiles(files) {
      for (const f of (files || [])) {
        form.revoked.push(f.name || f.path || f);
      }
    },
    _clearFiles() {
      form.cleared++;
      for (const f of form._files) { f.removed = true; }
      form._revokeFiles(form._files);
      form._files = [];
    },
  };
  return form;
}

function makeHarness(sendImpl) {
  const store = makeStore();
  const tdComposer = makeForm();
  const tdInput = { value: "", id: "td-input", focus() {}, addEventListener() {} };
  const tdSendBtn = { disabled: false, dataset: {}, classList: { toggle() {} }, addEventListener() {} };
  const tdTargetResetListeners = [];
  const tdTargetReset = {
    addEventListener(type, fn) {
      if (type === "click") tdTargetResetListeners.push(fn);
    },
    click() {
      for (const fn of tdTargetResetListeners) fn({ preventDefault() {} });
    },
  };

  let activeThreadRoot = null;
  let activeThreadAnchor = "";
  let tdDraftRoot = null;
  let drawerReplyTarget = null;
  let drawerReplyExcerpt = "";
  let activeTopicDetail = null;
  let threadsByRoot = new Map();
  const sup = { topics: [], threads: [] };
  const toasts = [];
  let syncCalls = 0;

  const __S = {
    get activeThreadRoot() { return activeThreadRoot; }, set activeThreadRoot(v) { activeThreadRoot = v; },
    get activeThreadAnchor() { return activeThreadAnchor; }, set activeThreadAnchor(v) { activeThreadAnchor = v; },
    get tdDraftRoot() { return tdDraftRoot; }, set tdDraftRoot(v) { tdDraftRoot = v; },
    get drawerReplyTarget() { return drawerReplyTarget; }, set drawerReplyTarget(v) { drawerReplyTarget = v; },
    get drawerReplyExcerpt() { return drawerReplyExcerpt; }, set drawerReplyExcerpt(v) { drawerReplyExcerpt = v; },
    get view() { return "collie"; },
    get anchorWin() { return null; },
    get replyTo() { return null; },
    get sup() { return sup; },
    superBusyShown: null,
    tdForceScroll: false,
    tdLastSig: "",
    tdLastCount: 0,
  };

  const sandbox = {
    store,
    __S,
    toasts,
    threadsByRoot,
    setActiveTopicDetail: (v) => { activeTopicDetail = v; },
    getActiveTopicDetail: () => activeTopicDetail,
    tdComposer,
    tdInput,
    tdSendBtn,
    tdTargetReset,
    tdSyncProgressBtn: null,
    tdBodyEl: null,
    tdDrawer: { hidden: false },
    tdComposerCtrl: null,
    tdOpenSeq: 1,
    AT_BOTTOM_PX: 60,
    document: { activeElement: null, hidden: false },
    performance: { now: () => 0 },
    requestAnimationFrame: (fn) => fn(),
    cleanTopicText: (raw) => typeof raw === "string" ? raw.replace(/\s+/g, " ").trim() : "",
    normalizeTopicKey: (raw) => (typeof raw === "string" ? raw.replace(/\s+/g, " ").trim().toLowerCase() : ""),
    cleanSelectionQuoteText: (raw) => typeof raw === "string" ? raw.trim() : "",
    activeThreadTopic: () => activeTopicDetail,
    growThreadInput: () => {},
    syncThreadSendBtn: () => {},
    resetTdJumpState: () => {},
    resetTdUnreadBaseline: () => {},
    cancelThreadTitleRename: () => {},
    hideTopicMergeBar: () => {},
    resetThreadPaging: () => { activeTopicDetail = null; },
    stopRouterHealthTick: () => {},
    scheduleRouterHealthTick: () => {},
    clearTdOpenFocus: () => {},
    computeUnreadInfo: () => ({ count: 0 }),
    isCollieNearBottom: () => true,
    viewScroller: () => null,
    targetNow: () => ({ machine: "local" }),
    bindFiles: () => {},
    trackIME: () => ({ composing: false }),
    resetCompositionGuard: () => {},
    isIMEComposing: () => false,
    isPostCompositionSafariEnter: () => false,
    pulseSuperTyping: () => {},
    formatWithFiles: (files, draft) => (draft ? draft + "\n" : "") + files.map((f) => f.path).join(","),
    withFiles: async (files, draft) => (draft ? draft + "\n" : "") + files.map((f) => f.path).join(","),
    seedUploadedThumbs: () => {},
    fileErrHint: () => "err",
    tx: (_k, d) => d,
    toast: (msg) => toasts.push(msg),
    sendSuper: (...args) => sendImpl(...args),
    allKnownEntries: () => [],
    computeReplyThreads: () => ({
      allThreads: threadsByRoot,
      byId: new Map([...threadsByRoot.values()].flatMap((th) => th.list.map((m) => [m.id, m]))),
    }),
    resolveThread: (_info, rootId) => threadsByRoot.get(rootId) || null,
    resolveQuoteEntryTopic: (m) => m?.topic || "",
    threadWhoLabel: (m) => m?.who || "user",
    setReply: () => {},
    updateThreadTargetBanner: () => {},
    shouldAutoFocusInput: () => false,
    syncThreadDrawer: () => { syncCalls++; },
    tdAutoStickUntil: 0,
    $: () => null,
    tdRenameState: null,
    tdProgExpandedRoot: "",
  };
  sandbox.globalThis = sandbox;
  sandbox.send = (...args) => sandbox.sendSuper(...args);

  const code = [
    "function getTdDraftRootGlobal() { return tdDraftRoot; }",
    // expose tdDraftRoot as var so writeDraftMapToStore reads the real var
    "var tdDraftRoot = null;",
    "Object.defineProperty(__S, 'tdDraftRoot', { get() { return tdDraftRoot; }, set(v) { tdDraftRoot = v; } });",
    storeHelpersSrc,
    draftHelpersSrc,
    bindComposerSrc,
    "function _openDrawer(realRoot, topic, opts = {}) {",
    "  if (opts.paged) {",
    "    // Mirrors openTopicByTitle / needsPage where fetchThreadTopic sets activeThreadTopic to the NEW topic before openThreadDrawer runs.",
    "    setActiveTopicDetail({ root_id: realRoot, topic: topic || '' });",
    "  } else {",
    "    resetThreadPaging();",
    "  }",
    "  const resolved = threadsByRoot.get(realRoot) || { rootId: realRoot, topic: topic || '', list: [{ id: realRoot + '-e1', text: 'hi', topic: topic || '' }], latest: { id: realRoot + '-e1', text: 'hi', topic: topic || '' } };",
    "  threadsByRoot.set(realRoot, resolved);",
    "  const info = computeReplyThreads(allKnownEntries());",
    "  const targetId = opts.focusMsgId || (realRoot + '-e1');",
    "  const anchorId = opts.anchorId || targetId;",
    "  const hadThread = !!__S.activeThreadRoot;",
    openSwitchSrc,
    "  __S.activeThreadAnchor = anchorId || targetId;",
    "  if (switched) {",
    openReplyResetSrc,
    "  }",
    "}",
    "function _closeDrawer() {",
    closeReplySrc,
    "}",
    "function _initHandlers() {",
    tdTargetResetHandlerSrc,
    "  if (tdComposer && tdInput) {",
    tdComposerBindSrc,
    "}",
    "_initHandlers();",
    "globalThis._test = { _openDrawer, _closeDrawer, getThreadDraft, setThreadDraft, clearThreadDraft, migrateThreadDraft, getThreadDraftMap, getThreadDraftTopicsMap, writeDraftMapToStore, readDraftMapFromStore, tdComposer, tdInput, tdTargetReset, __S, toasts, threadsByRoot, store, getSyncCalls: () => syncCalls };",
  ].join("\n");

  const ctx = vm.createContext(sandbox);
  try {
    vm.runInContext(code, ctx, { filename: "topic-draft-loss-harness.js" });
  } catch (e) {
    console.error("HARNESS ERROR:", e.stack);
    throw e;
  }
  return sandbox._test;
}

(async () => {
  const failures = [];
  async function runCase(name, fn) {
    try {
      await fn();
      console.log("PASS:", name);
    } catch (err) {
      console.log("FAIL:", name, "->", err.message);
      failures.push(name + ": " + err.message);
    }
  }

  // C1a: non-paged topic root_id changed -> recover & migrate draft, files, and reply target via normalized topic fallback
  await runCase("C1a_topic_fallback_migrates_orphaned_draft_files_and_reply", async () => {
    const T = makeHarness(async () => {});
    const fileA = { name: "alpha.png", path: "/tmp/alpha.png" };
    // Non-paged short topic (activeThreadTopic() is null)
    T._openDrawer("root-old", "Alpha Topic");
    T.tdInput.value = "unsent alpha";
    T.setThreadDraft("root-old", "unsent alpha");
    T.tdComposer._files = [fileA];
    T.__S.drawerReplyTarget = "root-old-e1";
    T.__S.drawerReplyExcerpt = "quote old";

    // Switch to another topic so files & reply are stashed under root-old
    T._openDrawer("root-other", "Other Topic");
    assert.equal(T.tdComposer._files.length, 0);

    // Simulate hub replacing root-old with root-new for the same topic
    T.threadsByRoot.delete("root-old");
    T._openDrawer("root-new", "  alpha topic  ");

    assert.equal(T.tdInput.value, "unsent alpha", "draft should be recovered via normalized topic fallback for non-paged topics");
    assert.equal(T.getThreadDraft("root-new"), "unsent alpha", "draft should migrate to new root_id");
    assert.equal(T.getThreadDraft("root-old"), "", "old root_id draft should be removed after migration");
    assert.deepEqual(T.tdComposer._files.map((f) => f.name), ["alpha.png"], "stashed files should migrate and restore immediately on same open");
    assert.equal(T.__S.drawerReplyTarget, "root-old-e1", "stashed reply target should migrate and restore");
    assert.equal(T.__S.drawerReplyExcerpt, "quote old", "stashed reply excerpt should migrate and restore");

    // Switching away and back must keep migrated files intact
    T._openDrawer("root-other", "Other Topic");
    T._openDrawer("root-new", "Alpha Topic");
    assert.deepEqual(T.tdComposer._files.map((f) => f.name), ["alpha.png"], "migrated files must survive subsequent switches");
  });

  // C1b: paged topic switch (activeThreadTopic already holds new topic) must NOT poison topic map or steal prev draft
  await runCase("C1b_paged_topic_switch_no_draft_theft", async () => {
    const T = makeHarness(async () => {});
    const fileA = { name: "a.png", path: "/tmp/a.png" };
    T._openDrawer("root-a", "Alpha");
    T.tdInput.value = "secret alpha draft";
    T.setThreadDraft("root-a", "secret alpha draft");
    T.tdComposer._files = [fileA];

    // Switch to Topic B via paged fetch path (activeThreadTopic already points to root-b / Beta)
    T._openDrawer("root-b", "Beta", { paged: true });

    assert.equal(T.tdInput.value, "", "new paged topic B must open with empty input, never stealing topic A draft");
    assert.equal(T.tdComposer._files.length, 0, "new paged topic B must not steal topic A files");
    assert.equal(T.getThreadDraft("root-a"), "secret alpha draft", "topic A draft must stay under root-a");
    assert.equal(T.getThreadDraft("root-b"), "", "topic B must have no draft");
    assert.equal(T.getThreadDraftTopicsMap().get("alpha"), "root-a", "alpha topic pointer must point to root-a");
    assert.equal(T.getThreadDraftTopicsMap().get("beta"), undefined, "beta topic pointer must not be poisoned by root-a");
  });

  // C1c: renamed live thread must NOT have its draft stolen by a new thread reusing the old topic name
  await runCase("C1c_renamed_live_topic_not_stolen", async () => {
    const T = makeHarness(async () => {});
    T._openDrawer("root-a", "Alpha");
    T.tdInput.value = "draft on renamed topic";
    T.setThreadDraft("root-a", "draft on renamed topic");
    T._closeDrawer();

    // root-a is still live but now has topic Beta
    T.threadsByRoot.set("root-a", {
      rootId: "root-a",
      topic: "Beta",
      list: [{ id: "root-a-e1", text: "hi", topic: "Beta" }],
      latest: { id: "root-a-e1", text: "hi", topic: "Beta" },
    });

    // A brand-new thread root-c opens with topic Alpha
    T._openDrawer("root-c", "Alpha");
    assert.equal(T.tdInput.value, "", "new thread with old topic name must not steal draft of live renamed thread");
    assert.equal(T.getThreadDraft("root-a"), "draft on renamed topic", "live renamed thread draft must stay intact");
  });

  // C2: switching topics stashes pending files instead of clearing them
  await runCase("C2_switch_topic_preserves_pending_files", async () => {
    const T = makeHarness(async () => {});
    const fileA = { name: "a.png", path: "/tmp/a.png" };
    const fileB = { name: "b.png", path: "/tmp/b.png" };

    T._openDrawer("root-a", "Topic A");
    T.tdComposer._files = [fileA];
    T._closeDrawer();

    T._openDrawer("root-b", "Topic B");
    assert.equal(T.tdComposer._files.length, 0, "opening topic B must not leak topic A files");
    assert.equal(T.tdComposer.cleared, 0, "switching topics must not call _clearFiles");
    assert.equal(T.tdComposer.revoked.length, 0, "switching topics must not revoke topic A files");

    T.tdComposer._files = [fileB];
    T._openDrawer("root-a", "Topic A");
    assert.deepEqual(T.tdComposer._files.map((f) => f.name), ["a.png"], "reopening topic A must restore topic A files");

    T._openDrawer("root-b", "Topic B");
    assert.deepEqual(T.tdComposer._files.map((f) => f.name), ["b.png"], "reopening topic B must restore topic B files");
  });

  // C3a: async send failure must write back to source submitDraftKey only
  await runCase("C3a_async_send_failure_no_cross_topic_clobber", async () => {
    let rejectSend;
    const T = makeHarness(() => new Promise((_res, rej) => { rejectSend = rej; }));
    const fileA = { name: "a.png", path: "/tmp/a.png" };

    T._openDrawer("root-a", "Topic A");
    T.tdInput.value = "msg for A";
    T.setThreadDraft("root-a", "msg for A");
    T.tdComposer._files = [fileA];
    T.__S.drawerReplyTarget = "root-a-e1";
    T.__S.drawerReplyExcerpt = "quote A";

    // Submit topic A (stays in flight)
    T.tdComposer.dispatch("submit");
    await new Promise((r) => setImmediate(r));
    assert.equal(typeof rejectSend, "function", "send should be in flight");

    // Switch to topic B and type a draft
    T._openDrawer("root-b", "Topic B");
    T.tdInput.value = "draft for B";
    T.setThreadDraft("root-b", "draft for B");

    // Fail topic A's send
    rejectSend(new Error("network timeout"));
    await new Promise((r) => setImmediate(r));
    await new Promise((r) => setImmediate(r));

    assert.equal(T.tdInput.value, "draft for B", "topic B input must not be overwritten by topic A failed send");
    assert.equal(T.getThreadDraft("root-b"), "draft for B", "topic B draft must remain intact");
    assert.equal(T.getThreadDraft("root-a"), "msg for A", "topic A failed draft must be written back to draft.threads[root-a]");
    assert.equal(T.tdComposer._files.length, 0, "topic A failed files must not appear in topic B composer");

    // Reopen topic A and verify draft, files, and reply target were restored
    T._openDrawer("root-a", "Topic A");
    assert.equal(T.tdInput.value, "msg for A", "reopening topic A should show failed draft");
    assert.deepEqual(T.tdComposer._files.map((f) => f.name), ["a.png"], "reopening topic A should restore failed files");
    assert.equal(T.__S.drawerReplyTarget, "root-a-e1", "reopening topic A should restore reply target");
    assert.equal(T.__S.drawerReplyExcerpt, "quote A", "reopening topic A should restore reply excerpt");
  });

  // C3b: async send failure after closing drawer preserves draft, files, and reply target on reopen or topic switch
  await runCase("C3b_async_send_failure_while_drawer_closed", async () => {
    let rejectSend;
    const T = makeHarness(() => new Promise((_res, rej) => { rejectSend = rej; }));
    const fileA = { name: "closed.png", path: "/tmp/closed.png" };

    T._openDrawer("root-a", "Topic A");
    T.tdInput.value = "msg before close";
    T.setThreadDraft("root-a", "msg before close");
    T.tdComposer._files = [fileA];
    T.__S.drawerReplyTarget = "root-a-e1";
    T.__S.drawerReplyExcerpt = "quote before close";

    T.tdComposer.dispatch("submit");
    await new Promise((r) => setImmediate(r));

    // Close drawer before send rejects
    T._closeDrawer();
    rejectSend(new Error("offline"));
    await new Promise((r) => setImmediate(r));
    await new Promise((r) => setImmediate(r));

    // Open topic B first, then return to topic A
    T._openDrawer("root-b", "Topic B");
    assert.equal(T.tdInput.value, "", "topic B must stay clean");
    assert.equal(T.tdComposer._files.length, 0, "topic B must not see topic A files");

    T._openDrawer("root-a", "Topic A");
    assert.equal(T.tdInput.value, "msg before close", "reopening topic A must restore failed draft");
    assert.deepEqual(T.tdComposer._files.map((f) => f.name), ["closed.png"], "reopening topic A must restore failed files");
    assert.equal(T.__S.drawerReplyTarget, "root-a-e1", "reopening topic A must restore reply target");
    assert.equal(T.__S.drawerReplyExcerpt, "quote before close", "reopening topic A must restore reply excerpt");
  });

  // C3c: async send failure after in-flight root_id migration restores directly into migrated active topic
  await runCase("C3c_async_send_failure_after_inflight_root_migration", async () => {
    let rejectSend;
    const T = makeHarness(() => new Promise((_res, rej) => { rejectSend = rej; }));
    const fileA = { name: "mig.png", path: "/tmp/mig.png" };

    T._openDrawer("root-old", "Topic M");
    T.tdInput.value = "msg during migration";
    T.setThreadDraft("root-old", "msg during migration");
    T.tdComposer._files = [fileA];
    T.__S.drawerReplyTarget = "root-old-e1";
    T.__S.drawerReplyExcerpt = "quote M";

    T.tdComposer.dispatch("submit");
    await new Promise((r) => setImmediate(r));

    // Simulate hub migrating root-old -> root-new while request is in flight
    T.migrateThreadDraft("root-old", "root-new");
    T.__S.tdDraftRoot = "root-new";
    T.__S.activeThreadRoot = "root-new";

    rejectSend(new Error("reconnect reset"));
    await new Promise((r) => setImmediate(r));
    await new Promise((r) => setImmediate(r));

    assert.equal(T.tdInput.value, "msg during migration", "failed draft must restore directly into migrated active composer");
    assert.equal(T.getThreadDraft("root-new"), "msg during migration", "draft must be stored under migrated root-new");
    assert.equal(T.getThreadDraft("root-old"), "", "dead root-old must not be repopulated");
    assert.deepEqual(T.tdComposer._files.map((f) => f.name), ["mig.png"], "files must restore into migrated active composer");
    assert.equal(T.__S.drawerReplyTarget, "root-old-e1", "reply target must restore into migrated active drawer");
    assert.equal(T.__S.drawerReplyExcerpt, "quote M", "reply excerpt must restore into migrated active drawer");
  });

  // C4a: reply target/excerpt retained across close/reclose/switch & in-topic jumps, cleared on explicit cancel
  await runCase("C4a_reply_state_preserved_across_close_switch_and_jump", async () => {
    const T = makeHarness(async () => {});
    T._openDrawer("root-a", "Topic A");
    T.__S.drawerReplyTarget = "root-a-e1";
    T.__S.drawerReplyExcerpt = "quoted snippet";

    // Close -> repeated idempotent close -> open B -> open A must preserve A's reply state
    T._closeDrawer();
    T._closeDrawer();
    T._openDrawer("root-b", "Topic B");
    assert.equal(T.__S.drawerReplyTarget, null, "topic B must not inherit topic A reply target");
    assert.equal(T.__S.drawerReplyExcerpt, "", "topic B must not inherit topic A reply excerpt");

    T._openDrawer("root-a", "Topic A");
    assert.equal(T.__S.drawerReplyTarget, "root-a-e1", "reply target must survive close -> open B -> open A");
    assert.equal(T.__S.drawerReplyExcerpt, "quoted snippet", "reply excerpt must survive close -> open B -> open A");

    // In-topic focus jump within same open root must not clobber live reply target
    T._openDrawer("root-a", "Topic A", { focusMsgId: "root-a-e2" });
    assert.equal(T.__S.drawerReplyTarget, "root-a-e1", "in-topic jump must preserve live reply target");
    assert.equal(T.__S.drawerReplyExcerpt, "quoted snippet", "in-topic jump must preserve live reply excerpt");

    // Direct close -> reopen same topic
    T._closeDrawer();
    T._openDrawer("root-a", "Topic A");
    assert.equal(T.__S.drawerReplyTarget, "root-a-e1", "reply target must survive close/reopen");
    assert.equal(T.__S.drawerReplyExcerpt, "quoted snippet", "reply excerpt must survive close/reopen");

    // Explicit cancel clears it permanently
    T.tdTargetReset.click();
    T._closeDrawer();
    T._openDrawer("root-a", "Topic A");
    assert.equal(T.__S.drawerReplyTarget, null, "explicit cancel must clear stashed reply target");
    assert.equal(T.__S.drawerReplyExcerpt, "", "explicit cancel must clear stashed reply excerpt");
  });

  // C4b: 24-entry LRU eviction boundary cases
  await runCase("C4b_lru_eviction_boundaries", async () => {
    const T = makeHarness(async () => {});
    T.__S.tdDraftRoot = "root-active";

    // Exactly 24 entries -> nothing evicted
    const exact24 = new Map();
    exact24.set("root-active", "active");
    for (let i = 1; i <= 23; i++) exact24.set("e-" + i, "draft " + i);
    T.writeDraftMapToStore("draft.threads", exact24);
    assert.equal(exact24.size, 24, "exact 24 entries must not evict");
    assert.equal(exact24.has("root-active"), true);
    assert.equal(exact24.has("e-1"), true);

    // 25 entries with tdDraftRoot oldest -> tdDraftRoot preserved, oldest non-active evicted
    const map25 = new Map();
    map25.set("root-active", "active unsent draft");
    for (let i = 1; i <= 24; i++) map25.set("r-" + i, "draft " + i);
    T.writeDraftMapToStore("draft.threads", map25);
    assert.equal(map25.size, 24, "map should be trimmed to 24 entries");
    assert.equal(map25.has("root-active"), true, "active tdDraftRoot must NOT be evicted");
    assert.equal(map25.has("r-1"), false, "oldest non-active draft should be evicted instead");

    // 25 entries when tdDraftRoot is NOT in map -> oldest evicted cleanly
    T.__S.tdDraftRoot = "not-in-map";
    const mapNoActive = new Map();
    for (let i = 1; i <= 25; i++) mapNoActive.set("k-" + i, "draft " + i);
    T.writeDraftMapToStore("draft.threads", mapNoActive);
    assert.equal(mapNoActive.size, 24, "map without tdDraftRoot should trim to 24");
    assert.equal(mapNoActive.has("k-1"), false, "oldest entry should be evicted when tdDraftRoot absent");
    assert.equal(mapNoActive.has("k-25"), true);

    // 25 entries in draft.threads.topics -> pointer for active tdDraftRoot preserved
    T.__S.tdDraftRoot = "root-active";
    const topicMap25 = new Map();
    topicMap25.set("active topic", "root-active");
    for (let i = 1; i <= 24; i++) topicMap25.set("topic " + i, "r-" + i);
    T.writeDraftMapToStore("draft.threads.topics", topicMap25);
    assert.equal(topicMap25.size, 24, "topic pointer map should trim to 24 entries");
    assert.equal(topicMap25.get("active topic"), "root-active", "topic pointer for active tdDraftRoot must NOT be evicted");
    assert.equal(topicMap25.has("topic 1"), false, "oldest non-active topic pointer should be evicted");
  });

  if (failures.length) {
    console.error("FAILURES (" + failures.length + "):\n" + failures.join("\n"));
    process.exit(1);
  }
  console.log("OK: all C1-C4 topic draft loss regressions passed");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	out, err := runNodeScript(t, root, script)
	if err != nil {
		t.Fatalf("topic draft loss regression test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "OK: all C1-C4 topic draft loss regressions passed") {
		t.Fatalf("unexpected test output:\n%s", string(out))
	}
}
