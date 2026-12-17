package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebTopicRenameUIAndReconcile(t *testing.T) {
	t.Parallel()

	appJS := string(AppJS())
	appCSS := string(AppCSS())
	i18nBytes, err := os.ReadFile("i18n.js")
	if err != nil {
		t.Fatalf("read i18n.js: %v", err)
	}
	i18nSrc := string(i18nBytes)
	htmlBytes, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	htmlSrc := string(htmlBytes)

	// Static DOM, CSS, and i18n guards
	for _, marker := range []string{
		`id="td-rename-btn"`,
		`id="td-rename-form"`,
		`id="td-title-input"`,
		`id="td-merge-bar"`,
		`id="np-merge-bar"`,
		`id="td-locate-root"`,
		`id="td-widen"`,
		`id="td-close"`,
	} {
		if !strings.Contains(htmlSrc, marker) {
			t.Fatalf("web/index.html missing expected marker %q", marker)
		}
	}
	for _, cssMarker := range []string{
		".td-rename-btn",
		".td-title-input",
		".td-rename-form",
		".topic-merge-bar",
		".th-rename-btn",
		".th-inline-input",
		"@media (hover: none), (pointer: coarse)",
		"@media (prefers-reduced-motion: reduce)",
		"@media (forced-colors: active)",
	} {
		if !strings.Contains(appCSS, cssMarker) {
			t.Fatalf("AppCSS missing expected topic rename rule %q", cssMarker)
		}
	}
	for _, key := range []string{
		`"topic.renameAria"`,
		`"topic.nameAria"`,
		`"topic.mergeConfirm"`,
		`"topic.mergePartAgents"`,
		`"topic.errEmpty"`,
		`"topic.errDateOnly"`,
		`"topic.errReserved"`,
		`"topic.renamedToast"`,
		`"topic.namedToast"`,
		`"topic.mergedToast"`,
	} {
		if strings.Count(i18nSrc, key) < 2 {
			t.Fatalf("web/i18n.js must define zh and en translations for %s", key)
		}
	}
	if strings.Contains(i18nSrc, "主 Agent") || strings.Contains(appJS, "主 Agent") {
		t.Fatal("shipped topic rename copy must never contain hardcoded \"主 Agent\"")
	}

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

function makeClassList(el) {
  const set = new Set();
  const sync = () => { el._className = [...set].join(" "); };
  return {
    _setFromString(s) { set.clear(); for (const c of String(s || "").trim().split(/\s+/)) if (c) set.add(c); sync(); },
    add: (...cs) => { for (const c of cs) if (c) set.add(c); sync(); },
    remove: (...cs) => { for (const c of cs) set.delete(c); sync(); },
    toggle: (c, f) => { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); sync(); return on; },
    contains: (c) => set.has(c),
    toString: () => [...set].join(" "),
  };
}
function makeEl(id = "", tag = "DIV") {
  const listeners = new Map();
  const subBySel = new Map();
  const el = {
    id, tagName: tag, hidden: false, _className: "", _html: "", textContent: "", value: "", placeholder: "", checked: false, disabled: false, open: false,
    scrollTop: 0, scrollHeight: 400, clientHeight: 400, parentNode: null,
    dataset: {}, style: { setProperty() {}, removeProperty() {}, getPropertyValue() { return ""; } }, attrs: {}, children: [],
    setAttribute(k, v) {
      this.attrs[k] = String(v);
      if (k === "class") this.classList._setFromString(v);
      if (k.startsWith("data-")) {
        const dk = k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase());
        this.dataset[dk] = String(v);
      }
    },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; },
    removeAttribute(k) { delete this.attrs[k]; },
    addEventListener(t, fn) {
      if (!listeners.has(t)) listeners.set(t, []);
      listeners.get(t).push(fn);
    },
    removeEventListener() {},
    dispatchEvent(ev) {
      const e = { defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, target: this, currentTarget: this, ...ev };
      for (const fn of listeners.get(e.type) || []) fn(e);
      return e;
    },
    append(...cs) { for (const c of cs) this.appendChild(c); },
    prepend() {},
    appendChild(c) { if (c && typeof c === "object") { c.parentNode = this; this.children.push(c); } return c; },
    removeChild(c) { const i = this.children.indexOf(c); if (i >= 0) this.children.splice(i, 1); if (c) c.parentNode = null; return c; },
    insertBefore(c) { return this.appendChild(c); },
    remove() { this.parentNode?.removeChild?.(this); },
    replaceWith() {}, replaceChildren() { this.children = []; },
    focus() { doc.activeElement = this; }, blur() {}, select() {}, scrollTo() {}, scrollIntoView() {},
    querySelector(sel) {
      if (sel && sel.startsWith("#")) return getEl(sel.slice(1));
      if (!subBySel.has(sel)) subBySel.set(sel, makeEl("", "DIV"));
      return subBySel.get(sel);
    },
    querySelectorAll() { return []; },
    closest() { return null; }, contains(node) { return node === this || this.children.includes(node); },
    matches() { return false; },
    getBoundingClientRect() { return { top: 0, bottom: 400, left: 0, right: 320, width: 320, height: 400 }; },
    get className() { return this._className; },
    set className(v) { this.classList._setFromString(v); },
    get innerHTML() { return this._html; },
    set innerHTML(v) { this._html = String(v || ""); },
  };
  el.classList = makeClassList(el);
  return el;
}

const byId = new Map();
const getEl = (id, tag = "DIV") => {
  if (!byId.has(id)) byId.set(id, makeEl(id, tag));
  return byId.get(id);
};
const tdDrawer = getEl("thread-drawer", "ASIDE");
const tdTitleEl = getEl("td-title", "H2");
const tdRenameBtn = getEl("td-rename-btn", "BUTTON");
const tdRenameForm = getEl("td-rename-form", "FORM");
const tdTitleInput = getEl("td-title-input", "INPUT");
const tdRenameCount = getEl("td-rename-count", "SPAN");
const tdRenameSave = getEl("td-rename-save", "BUTTON");
const tdRenameCancel = getEl("td-rename-cancel", "BUTTON");
const tdMergeBar = getEl("td-merge-bar", "DIV");
const tdMergeTitle = getEl("td-merge-title", "DIV");
const tdMergeDesc = getEl("td-merge-desc", "DIV");
const tdMergeConfirm = getEl("td-merge-confirm", "BUTTON");
const tdMergeEdit = getEl("td-merge-edit", "BUTTON");
const tdMergeCancel = getEl("td-merge-cancel", "BUTTON");
const tdMetaEl = getEl("td-meta", "DIV");
const thPopList = getEl("collie-threads-list", "DIV");
tdRenameForm.hidden = true;
tdMergeBar.hidden = true;
getEl("np-merge-bar", "DIV").hidden = true;

const store = new Map();
const docListeners = new Map();
const doc = {
  documentElement: makeEl("html", "HTML"),
  body: makeEl("body", "BODY"),
  activeElement: null,
  hidden: false,
  visibilityState: "visible",
  title: "Collie",
  hasFocus: () => true,
  getElementById: (id) => getEl(id),
  querySelector: (sel) => {
    if (!sel) return null;
    if (sel === "dialog[open]") return null;
    if (sel.startsWith("#")) return getEl(sel.slice(1));
    return null;
  },
  querySelectorAll: () => [],
  addEventListener(t, fn) {
    if (!docListeners.has(t)) docListeners.set(t, []);
    docListeners.get(t).push(fn);
  },
  removeEventListener() {},
  dispatchEvent(ev) {
    const e = { defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, ...ev };
    for (const fn of docListeners.get(e.type) || []) fn(e);
    return e;
  },
  createElement: (tag) => makeEl("", String(tag || "DIV").toUpperCase()),
  createDocumentFragment: () => makeEl("", "#FRAG"),
};

const apiCalls = [];
let nextOrganizeResp = null;
const win = {
  document: doc,
  location: { hash: "#/collie", href: "http://127.0.0.1/#/collie", origin: "http://127.0.0.1", pathname: "/", search: "" },
  history: { replaceState() {}, pushState() {} },
  navigator: { userAgent: "node", language: "zh-CN", languages: ["zh-CN"] },
  localStorage: {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => { store.set(k, String(v)); },
    removeItem: (k) => { store.delete(k); },
  },
  sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
  addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  Event: class { constructor(t) { this.type = t; } },
  CustomEvent: class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
  setTimeout: () => 1, clearTimeout() {},
  setInterval: () => 1, clearInterval() {},
  requestAnimationFrame: () => 1, cancelAnimationFrame() {},
  ResizeObserver: class { observe() {} disconnect() {} },
  IntersectionObserver: class { observe() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  HTMLDialogElement: class {},
  EventSource: class { close() {} addEventListener() {} },
  CSS: { escape: (s) => String(s) },
  fetch: (url, init = {}) => {
    const body = init.body ? JSON.parse(init.body) : null;
    apiCalls.push({ url: String(url), method: init.method || "GET", body });
    if (String(url).includes("/api/super/topics/organize")) {
      const resp = typeof nextOrganizeResp === "function" ? nextOrganizeResp(body) : nextOrganizeResp;
      const status = resp?.status || 200;
      const payload = resp?.body ?? resp ?? {};
      return Promise.resolve({
        ok: status >= 200 && status < 300,
        status,
        statusText: status === 409 ? "Conflict" : "OK",
        headers: { get: () => "" },
        text: async () => JSON.stringify(payload),
      });
    }
    return new Promise(() => {});
  },
  Date, URL, URLSearchParams, Map, Set, WeakMap, WeakSet, Promise, Error, RegExp, JSON, Math, Number, String, Boolean, Array, Object, Symbol, Intl,
  console,
  innerWidth: 1280, innerHeight: 800, devicePixelRatio: 1,
  performance: { now: () => 0 },
};
win.window = win;
win.self = win;
win.globalThis = win;

const ctx = vm.createContext(win);
vm.runInContext(i18nSrc, ctx);
win.CollieI18n.setLang("zh", { persist: false, notify: false });
vm.runInContext(cacheSrc, ctx);

const injected = appSrc.replace(
  /\n\}\)\(\);\s*$/,
  "\n  globalThis.__TR = {\n" +
  "    setSup(next) {\n" +
  "      sup = { chat_revision: 1, entries: [], pending: [], pinned: [], pinned_topics: [], workers: [], topics: [], threads: [], msg_states: {}, router: {}, ...next };\n" +
  "      liveSuperSynced = true;\n" +
  "      hydratedFromCache = false;\n" +
  "      view = \"collie\";\n" +
  "      if (typeof _topicInfoCache !== \"undefined\") _topicInfoCache = null;\n" +
  "      if (typeof _topicRenderKeyCache !== \"undefined\") _topicRenderKeyCache = null;\n" +
  "    },\n" +
  "    getSup: () => sup,\n" +
  "    openDrawer(rootId) { openThreadDrawer(rootId, rootId, rootId, { immediate: true, _loaded: true }); },\n" +
  "    getActiveRoot: () => activeThreadRoot,\n" +
  "    validate: (raw, from) => validateTopicRenameValue(raw, from),\n" +
  "    startDrawerRename: () => startThreadTitleRename(),\n" +
  "    isEditing: () => isThreadTitleEditing(),\n" +
  "    submit: (surface, ctx, raw, opts) => submitTopicRename(surface, ctx, raw, opts),\n" +
  "    renderMenu: () => renderCollieThreadsMenu(),\n" +
  "    reconcile: (nextSnap) => reconcileChatDeletion(nextSnap),\n" +
  "    setReplyTo(e) { setReply(e, { focus: false }); },\n" +
  "    getReplyTo: () => replyTo,\n" +
  "  };\n})();\n"
);
vm.runInContext(injected, ctx);
const H = win.__TR;
assert.ok(H, "test harness must attach");

(async () => {
  const baseEntries = [
    { id: "e1", role: "user", thread: "chat:main", topic: "Release", text: "Old release notes", at: "2026-12-16T10:00:00Z" },
    { id: "e10", role: "user", thread: "chat:main", topic: "Old Topic", text: "Pagination bug", at: "2026-12-16T11:00:00Z" },
    { id: "e11", role: "collie", thread: "chat:main", topic: "Old Topic", text: "Investigating", re: { entry: "e10" }, at: "2026-12-16T11:01:00Z" },
    { id: "e20", role: "user", thread: "chat:main", text: "帮我看看昨天的构建日志为什么失败了", at: "2026-12-16T12:00:00Z" },
    { id: "e21", role: "collie", thread: "chat:main", text: "正在查看构建日志", re: { entry: "e20" }, at: "2026-12-16T12:01:00Z" },
  ];
  H.setSup({
    chat_revision: 5,
    entries: baseEntries,
    pinned_topics: ["Old Topic"],
    workers: [
      { name: "build-agent", thread: "chat:main", origin_entry: "e20", status: "working", created_at: "2026-12-16T12:00:30Z" },
    ],
    topics: [
      { root_id: "e1", latest_id: "e1", latest_role: "user", latest_at: "2026-12-16T10:00:00Z", topic: "Release", title: "Release", total_count: 1, entry_ids: ["e1"] },
      { root_id: "e10", latest_id: "e11", latest_role: "collie", latest_at: "2026-12-16T11:01:00Z", topic: "Old Topic", title: "Old Topic", total_count: 2, entry_ids: ["e10", "e11"], pinned: true },
      { root_id: "e20", latest_id: "e21", latest_role: "collie", latest_at: "2026-12-16T12:01:00Z", topic: "", title: "帮我看看昨天的构建日志为什么失败了", total_count: 3, entry_ids: ["e20", "e21"], active_workers: ["build-agent"], workers: ["build-agent"], worker_links: { "build-agent": { entry_id: "e21", owns: true } } },
    ],
    threads: [],
  });

  // 1) Notes sidebar renders hover dual-action pair on named rows and pencil-only on unnamed rows
  H.renderMenu();
  assert.ok(thPopList.innerHTML.includes('data-th-rename-root="e10"') && thPopList.innerHTML.includes('data-th-pin-root="e10"'), "named topic row must render both rename and pin hover actions");
  assert.ok(thPopList.innerHTML.includes('data-th-rename-root="e20"') && !thPopList.innerHTML.includes('data-th-pin-root="e20"'), "unnamed thread row must render rename (name) action without pin button");

  // 2) Validation boundaries match backend normalizeTopicInput
  assert.equal(H.validate("   ", "Old Topic").reason, "empty");
  assert.equal(H.validate("2026-12-17", "Old Topic").reason, "date_only");
  assert.equal(H.validate("worker:foo", "Old Topic").reason, "reserved");
  assert.equal(H.validate("a".repeat(41), "Old Topic").reason, "too_long");
  const caseOnly = H.validate("old topic", "Old Topic");
  assert.equal(caseOnly.ok, true);
  assert.equal(caseOnly.localConflict, "", "case-only rename of own topic must not report local collision");
  const collision = H.validate("release", "Old Topic");
  assert.equal(collision.localConflict, "Release", "case-insensitive collision with another topic must be detected");

  // 3) Drawer inline rename + Escape exits editing WITHOUT closing the drawer
  H.openDrawer("e10");
  assert.equal(H.getActiveRoot(), "e10");
  assert.equal(tdDrawer.hidden, false);
  assert.equal(tdRenameBtn.hidden, false);
  tdRenameBtn.dispatchEvent({ type: "click" });
  assert.equal(H.isEditing(), true);
  assert.equal(tdRenameForm.hidden, false);
  assert.equal(tdTitleEl.hidden, true);
  assert.equal(tdTitleInput.value, "Old Topic");

  // Pressing Escape cancels editing ONLY and keeps drawer open!
  doc.dispatchEvent({ type: "keydown", key: "Escape" });
  assert.equal(H.isEditing(), false, "Escape must exit inline edit mode");
  assert.equal(tdRenameForm.hidden, true);
  assert.equal(tdTitleEl.hidden, false);
  assert.equal(H.getActiveRoot(), "e10", "Escape during inline edit must NOT close the thread drawer");
  assert.equal(tdDrawer.hidden, false);

  // Double-clicking #td-title enters edit mode
  tdTitleEl.dispatchEvent({ type: "dblclick" });
  assert.equal(H.isEditing(), true, "double-clicking #td-title must enter inline rename mode");

  // 4) 409 Conflict shows amber merge bar with dry-run counts & Agent copy; Escape closes bar without closing drawer; Confirm merges
  nextOrganizeResp = {
    status: 409,
    body: {
      error: "target topic already exists",
      code: "merge_conflict",
      from: "Old Topic",
      to: "Release",
      entries: 2,
      workers: 1,
      timers: 1,
      pinned: true,
      dry_run: true,
      merge_target: "Release",
      target_entries: 14,
      root_id: "e1",
    },
  };
  const organizeCalls = () => apiCalls.filter((c) => c.url.includes("/api/super/topics/organize"));
  await H.submit("drawer", { rootId: "e10", fromTopic: "Old Topic" }, "Release");
  assert.equal(organizeCalls()[organizeCalls().length - 1].body.reject_merge, true, "initial submit must send reject_merge: true");
  assert.equal(tdMergeBar.hidden, false, "409 conflict must display #td-merge-bar");
  assert.ok(tdMergeTitle.textContent.includes("Release") && tdMergeTitle.textContent.includes("14"), "merge bar title must show target and count: " + tdMergeTitle.textContent);
  assert.ok(tdMergeDesc.textContent.includes("1 个 Agent"), "merge bar must label executors as Agent: " + tdMergeDesc.textContent);

  // Escape dismisses merge bar without closing drawer
  doc.dispatchEvent({ type: "keydown", key: "Escape" });
  assert.equal(tdMergeBar.hidden, true, "Escape must dismiss merge confirmation bar");
  assert.equal(H.getActiveRoot(), "e10", "Escape on merge bar must NOT close thread drawer");

  // Re-trigger 409 then confirm merge
  await H.submit("drawer", { rootId: "e10", fromTopic: "Old Topic" }, "Release");
  assert.equal(tdMergeBar.hidden, false);
  nextOrganizeResp = {
    status: 200,
    body: {
      from: "Old Topic",
      to: "Release",
      entries: 2,
      workers: 1,
      timers: 1,
      pinned: true,
      merge_target: "Release",
      target_entries: 14,
      root_id: "e1",
    },
  };
  tdMergeConfirm.dispatchEvent({ type: "click" });
  await new Promise((r) => setTimeout(r, 0));
  const mergeCall = organizeCalls()[organizeCalls().length - 1];
  assert.equal(mergeCall.body.from, "Old Topic");
  assert.equal(mergeCall.body.to, "Release");
  assert.equal(mergeCall.body.reject_merge, undefined, "confirmed merge must omit reject_merge");
  assert.equal(tdMergeBar.hidden, true);
  assert.equal(H.getActiveRoot(), "e1", "confirmed merge must re-anchor open drawer to surviving root_id e1");

  // 5) Non-deletion chat_revision bump in reconcileChatDeletion keeps drawer OPEN, re-anchors root_id, and syncs replyTo.topic
  H.setReplyTo(baseEntries[1]); // e10
  H.openDrawer("e10");
  const nextSnap = {
    chat_revision: 6,
    deleted_entries: [],
    entries: [
      { id: "e1", role: "user", thread: "chat:main", topic: "Release", text: "Old release notes", at: "2026-12-16T10:00:00Z" },
      { id: "e10", role: "user", thread: "chat:main", topic: "Release", text: "Pagination bug", at: "2026-12-16T11:00:00Z" },
      { id: "e11", role: "collie", thread: "chat:main", topic: "Release", text: "Investigating", re: { entry: "e10" }, at: "2026-12-16T11:01:00Z" },
    ],
    topics: [
      { root_id: "e1", latest_id: "e11", latest_role: "collie", latest_at: "2026-12-16T11:01:00Z", topic: "Release", title: "Release", total_count: 3, entry_ids: ["e1", "e10", "e11"] },
    ],
    threads: [],
  };
  H.reconcile(nextSnap);
  assert.equal(H.getActiveRoot(), "e1", "non-deletion chat_revision must keep drawer open and re-anchor to surviving merged root_id");
  assert.equal(tdDrawer.hidden, false);
  assert.equal(H.getReplyTo()?.topic, "Release", "replyTo draft topic must sync after rename/merge revision");

  // Real chat deletion targeting the active root still closes the drawer
  H.reconcile({ chat_revision: 7, deleted_entries: ["e1"], entries: [], topics: [], threads: [] });
  assert.equal(H.getActiveRoot(), null, "actual deletion of activeThreadRoot must still close drawer");

  // 6) Unnamed thread: input starts EMPTY (not prefilled with message excerpt) and submits Mode B (entries + workers)
  H.openDrawer("e20");
  tdRenameBtn.dispatchEvent({ type: "click" });
  assert.equal(tdTitleInput.value, "", "unnamed thread rename input MUST start empty");
  nextOrganizeResp = {
    status: 200,
    body: { to: "构建排查", entries: 2, workers: 1, timers: 0, pinned: false, root_id: "e20" },
  };
  await H.submit("drawer", { rootId: "e20", fromTopic: "" }, "构建排查");
  const modeBCall = organizeCalls()[organizeCalls().length - 1].body;
  assert.equal(modeBCall.from, undefined, "unnamed thread upgrade must use Mode B without from");
  assert.equal(modeBCall.to, "构建排查");
  assert.deepEqual(modeBCall.entries, ["e20", "e21"]);
  assert.deepEqual(modeBCall.workers, ["build-agent"]);
  assert.equal(modeBCall.reject_merge, true);

  console.log("web topic rename UI and reconcile tests passed!");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`

	out, err := runNodeScript(t, ".", script, appJSPath)
	if err != nil {
		t.Fatalf("web topic rename UI test failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "web topic rename UI and reconcile tests passed!") {
		t.Fatalf("expected Node VM completion marker in output, got:\n%s", out)
	}
}
