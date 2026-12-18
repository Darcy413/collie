package web

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTopicLabelSchemeBContractsAndRuntime verifies the restrained Scheme B
// frameless topic-label hierarchy:
//   - Base .re.is-topic-bar uses --fg-2, 12.5px, 6px low-saturation dot, and
//     remains frameless (padding-left: 0; border-left: 0; no draft toggles).
//   - First appearance / topic switch promotes .re.is-topic-bar one notch up
//     (13.5px, 7px dot, restrained 560-570 weight with dark & <=760px at 560).
//   - Intra-day same-topic continuation after a time separator gets
//     .is-topic-cont so it stays lightweight, while topic switches and new days
//     promote again.
//   - Real quote bars carry data-topic-tone for a subtle left-border tint
//     without emitting hidden .re-topic-dot spans.
func TestTopicLabelSchemeBContractsAndRuntime(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	appCSSPath := filepath.Join(tmpDir, "app.css")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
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
const cssSrc = fs.readFileSync(process.argv[2], "utf8");
const demoCSSSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.css"), "utf8");
const demoJSSrc = fs.readFileSync(path.join(process.cwd(), "..", "docs", "demo", "app.js"), "utf8");

function hexSaturation(hex) {
  const m = /^#([0-9a-f]{6})$/i.exec(hex.trim());
  assert.ok(m, "valid 6-digit hex color: " + hex);
  const r = parseInt(m[1].slice(0, 2), 16) / 255;
  const g = parseInt(m[1].slice(2, 4), 16) / 255;
  const b = parseInt(m[1].slice(4, 6), 16) / 255;
  const max = Math.max(r, g, b), min = Math.min(r, g, b);
  if (max === min) return 0;
  const l = (max + min) / 2;
  return (max - min) / (l > 0.5 ? (2 - max - min) : (max + min));
}

function checkCSS(src, label) {
  assert.equal(src.includes("data-topic-draft"), false, label + ": no draft-toggle selectors left behind");
  assert.equal(src.includes("font-weight: 590"), false, label + ": no overly heavy 590 weight");

  // Verify 8 low-saturation topic dot tokens (light + dark) never look like bright status LEDs.
  const dotRe = /--topic-dot-([0-7]):\s*(#[0-9a-f]{6})\s*;/gi;
  const seen = new Map();
  let m;
  while ((m = dotRe.exec(src))) {
    const idx = m[1], hex = m[2].toLowerCase();
    const sat = hexSaturation(hex);
    assert.ok(sat <= 0.30, label + ": --topic-dot-" + idx + " (" + hex + ") saturation " + (sat * 100).toFixed(1) + "% must stay <= 30%");
    seen.set(idx, (seen.get(idx) || 0) + 1);
  }
  for (let i = 0; i < 8; i++) {
    assert.ok((seen.get(String(i)) || 0) >= 3, label + ": --topic-dot-" + i + " defined for light, [data-theme=dark], and prefers-color-scheme:dark");
  }

  // Verify restrained lead weight in 560..570 and dark/mobile at 560.
  const leadWRe = /--topic-lead-weight:\s*(\d+)\s*;/g;
  const weights = [];
  while ((m = leadWRe.exec(src))) weights.push(Number(m[1]));
  assert.ok(weights.length >= 3, label + ": --topic-lead-weight defined for light and dark");
  for (const w of weights) {
    assert.ok(w >= 560 && w <= 570, label + ": --topic-lead-weight " + w + " stays in restrained 560-570 range");
  }
  assert.ok(weights.includes(560), label + ": dark mode dials lead weight to 560");

  // Verify base vs promoted dot specificity: base uses :where([data-topic-tone]) so promoted 7px dot wins.
  assert.ok(src.includes("#v-collie .re.is-topic-bar:where([data-topic-tone]) .re-topic-dot"),
    label + ": base dot selector uses :where([data-topic-tone]) so promoted 7px dot wins specificity");
  assert.ok(src.includes("#v-collie :where(.say:not(.is-same-topic)) .re.is-topic-bar:where(:not(.is-topic-cont)) .re-topic-dot"),
    label + ": promoted first/switch dot selector present");
  assert.ok(src.includes("#v-collie :where(.say:not(.is-same-topic)) .re.is-topic-bar:where(:not(.is-topic-cont)) .re-topic {\n  color: var(--topic-lead-fg);\n  font-weight: var(--topic-lead-weight);"),
    label + ": promoted topic text uses restrained --topic-lead-fg and --topic-lead-weight");
  assert.ok(src.includes("#v-collie .re.is-topic-bar .re-topic {\n  color: var(--fg-2);"),
    label + ": base topic bar raises ink to --fg-2");
  assert.ok(src.includes("#v-collie :where(.say:not(.is-same-topic)) .re.is-topic-bar:where(:not(.is-topic-cont)) .re-topic { font-weight: 560; }"),
    label + ": mobile <=760px keeps promoted topic weight restrained at 560");
  assert.ok(src.includes("#v-collie .re[data-topic-tone]:where(:not(.is-topic-bar):not(.is-excerpt):not(.active))"),
    label + ": real quote bars tint left border without overriding excerpt or active states");
}

checkCSS(cssSrc, "web/app.css");
checkCSS(demoCSSSrc, "docs/demo/app.css");
assert.ok(demoJSSrc.includes("function topicDotTone(") && demoJSSrc.includes("is-topic-cont"),
  "docs/demo/app.js synced with topicDotTone and is-topic-cont");

// ─── Runtime checks: topicDotTone, pure topic bar vs same-topic continuation vs switch vs real quote ───
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const cacheSrc = fs.readFileSync(path.join(process.cwd(), "cache.js"), "utf8");

function makeStubEl(id = "", tag = "DIV") {
  const qsCache = new Map();
  const el = {
    id, tagName: tag, hidden: false, className: "", textContent: "", value: "", innerHTML: "",
    dataset: {}, style: { setProperty() {}, removeProperty() {}, getPropertyValue() { return ""; } },
    children: [],
    classList: { add() {}, remove() {}, toggle() {}, contains() { return false; } },
    setAttribute() {}, getAttribute() { return null; }, removeAttribute() {},
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    querySelector(s) { if (!qsCache.has(s)) qsCache.set(s, makeStubEl("", "DIV")); return qsCache.get(s); },
    querySelectorAll() { return []; },
    closest() { return null; }, matches() { return false; }, contains() { return false; },
    append() {}, prepend() {}, appendChild(c) { return c; }, removeChild(c) { return c; },
    insertBefore(c) { return c; }, remove() {}, replaceWith() {},
    getBoundingClientRect() { return { top: 0, bottom: 0, left: 0, right: 0, width: 0, height: 0 }; },
    focus() {}, blur() {}, scrollTo() {}, scrollIntoView() {},
  };
  return el;
}

const byId = new Map();
const getEl = (id) => {
  if (!byId.has(id)) byId.set(id, makeStubEl(id));
  return byId.get(id);
};
const ctx = {
  console, setTimeout: () => 1, clearTimeout() {}, setInterval: () => 1, clearInterval() {},
  queueMicrotask, Promise, URL, URLSearchParams, Date, Math, JSON, Map, Set, RegExp, Error, Number, String, Array, Object,
  requestAnimationFrame: () => 1, cancelAnimationFrame() {},
  performance: { now: () => 0 },
  innerWidth: 1440, innerHeight: 900, devicePixelRatio: 2, visualViewport: null,
  location: { href: "http://127.0.0.1/", origin: "http://127.0.0.1", pathname: "/", search: "", hash: "#/collie", protocol: "http:", host: "127.0.0.1" },
  navigator: { language: "zh-CN", languages: ["zh-CN"], userAgent: "Mozilla/5.0" },
  history: { replaceState() {}, pushState() {} },
  localStorage: { _m: new Map(), getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }, setItem(k, v) { this._m.set(k, String(v)); }, removeItem(k) { this._m.delete(k); } },
  sessionStorage: { getItem() { return null; }, setItem() {}, removeItem() {} },
  matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
  getComputedStyle: () => ({ getPropertyValue() { return ""; } }),
  addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  fetch: async () => ({ ok: true, status: 200, json: async () => ({}), text: async () => "{}" }),
  Event: class { constructor(t) { this.type = t; } },
  CustomEvent: class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
  EventSource: class { close() {} addEventListener() {} },
  ResizeObserver: class { observe() {} disconnect() {} },
  IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  HTMLDialogElement: { prototype: {} },
  HTMLElement: class {},
  Element: class {},
  Node: { ELEMENT_NODE: 1 },
  document: {
    documentElement: makeStubEl("html", "HTML"),
    body: makeStubEl("body", "BODY"),
    head: makeStubEl("head", "HEAD"),
    hidden: false, visibilityState: "visible", activeElement: null,
    getElementById: (id) => getEl(id),
    querySelector: (s) => getEl(s),
    querySelectorAll: () => [],
    createElement: (tag) => makeStubEl("", String(tag).toUpperCase()),
    createDocumentFragment: () => makeStubEl("", "FRAG"),
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  },
};
ctx.window = ctx;
ctx.self = ctx;
ctx.globalThis = ctx;
vm.createContext(ctx);
vm.runInContext(i18nSrc, ctx, { filename: "i18n.js" });
vm.runInContext(cacheSrc, ctx, { filename: "cache.js" });

const marker = "  boot();\n})();";
const expose = [
  "  globalThis.__T = {",
  "    topicDotTone,",
  "    buildSuperThreadItems,",
  "    computeReplyThreads,",
  "    setSup: (s) => { sup = s; },",
  "  };",
  "})();",
].join("\n");
assert.ok(appSrc.includes(marker), "boot marker exists");
vm.runInContext(appSrc.replace(marker, expose), ctx, { filename: "app.js" });

const T = ctx.__T;

// 1. Deterministic hash tone 0..7 with case/space normalization
const toneA = T.topicDotTone("Release Checklist");
const toneA2 = T.topicDotTone("  release   checklist ");
assert.ok(/^[0-7]$/.test(toneA), "topicDotTone returns string in 0..7");
assert.equal(toneA, toneA2, "topicDotTone normalizes case and whitespace");
assert.equal(T.topicDotTone(""), "", "empty topic returns empty tone");

// 2. First appearance, same-topic contiguous suppression, intra-day time-sep continuation, topic switch, real quote, and next-day reset
const entries = [
  { id: "e1", role: "collie", topic: "Build Pipeline", text: "First update on build pipeline.", at: "2026-12-17T09:00:00.000Z" },
  { id: "e2", role: "collie", topic: "Build Pipeline", text: "Immediate follow-up same topic.", at: "2026-12-17T09:02:00.000Z" },
  // 20 minutes later -> triggers intra-day time-sep; still same topic -> lightweight .is-topic-cont
  { id: "e3", role: "collie", topic: "Build Pipeline", text: "Update after 20 min gap on same topic.", at: "2026-12-17T09:22:00.000Z" },
  // User starts a new topic (no quote bar on user bubble), then Collie replies -> promoted topic bar
  { id: "e4", role: "user", topic: "Mobile Gestures", text: "Can we check swipe back on 390px?", at: "2026-12-17T09:24:00.000Z" },
  { id: "e5", role: "collie", topic: "Mobile Gestures", text: "Checked swipe back on 390px.", at: "2026-12-17T09:25:00.000Z", re: { entry: "e4", who: "You", text: "Can we check swipe back on 390px?" } },
  // Direct switch back to Build Pipeline -> promoted (NOT is-topic-cont)
  { id: "e6", role: "collie", topic: "Build Pipeline", text: "Switching back to build pipeline.", at: "2026-12-17T09:26:00.000Z" },
  // Real quote referencing earlier message in Mobile Gestures -> keeps data-topic-tone, NO .is-topic-bar, NO .re-topic-dot
  { id: "e7", role: "collie", topic: "Mobile Gestures", text: "Extra note on swipe gesture.", at: "2026-12-17T09:27:00.000Z", re: { entry: "e4", who: "You", text: "Can we check swipe back on 390px?" } },
  // Next day, continuing Mobile Gestures -> day-sep resets lastDayShownTopicId, so promoted again!
  { id: "e8", role: "collie", topic: "Mobile Gestures", text: "Fresh morning check on gestures.", at: "2026-12-18T09:00:00.000Z" },
];

const s = { router: { alive: true, status: "idle" }, entries, workers: [], pending: [], pinned: [] };
T.setSup(s);
const thInfo = T.computeReplyThreads(entries);
const items = T.buildSuperThreadItems({
  r: s.router,
  allEntries: entries,
  knownEntries: entries,
  onbActiveNow: false,
  isEmptyChat: false,
  curThreadInfo: thInfo,
  knownThreadInfo: thInfo,
  pendList: [],
  pinList: [],
  curDayStamp: "2026-12-18",
  msgCtx: { msgStates: {}, recentAck: new Set() },
  routerAuthErr: null,
  routerRegionErr: null,
});
const byEntryId = new Map(items.filter((it) => it.entryId).map((it) => [it.entryId, it]));

const q1 = byEntryId.get("e1").renderQuote();
assert.ok(q1.includes('class="re is-topic-bar"') && !q1.includes("is-topic-cont"), "e1 first appearance: promoted pure topic bar");
assert.ok(q1.includes('data-topic-tone="' + T.topicDotTone("Build Pipeline") + '"') && q1.includes('<span class="re-topic-dot" aria-hidden="true"></span>'),
  "e1 includes deterministic data-topic-tone and dot span");

assert.equal(byEntryId.get("e2").renderQuote(), "", "e2 contiguous same topic: omits duplicate topic bar");
assert.equal(byEntryId.get("e2").sameTopic, true, "e2 gets sameTopic rhythm");

const q3 = byEntryId.get("e3").renderQuote();
assert.ok(q3.includes('class="re is-topic-bar is-topic-cont"'), "e3 intra-day post-time-sep same-topic continuation gets lightweight is-topic-cont");
assert.ok(byEntryId.get("e3").quoteSig.includes("|tc:1"), "e3 quoteSig encodes topicCont so DOM patch reacts to prepends");

const q5 = byEntryId.get("e5").renderQuote();
assert.ok(q5.includes('class="re is-topic-bar"') && !q5.includes("is-topic-cont"), "e5 switching to Mobile Gestures promotes topic bar");
assert.ok(q5.includes('data-topic-tone="' + T.topicDotTone("Mobile Gestures") + '"'), "e5 uses Mobile Gestures tone");

const q6 = byEntryId.get("e6").renderQuote();
assert.ok(q6.includes('class="re is-topic-bar"') && !q6.includes("is-topic-cont"), "e6 switching back to Build Pipeline promotes topic bar");

const q7 = byEntryId.get("e7").renderQuote();
assert.ok(q7.includes('data-topic-tone="' + T.topicDotTone("Mobile Gestures") + '"') && !q7.includes("is-topic-bar") && !q7.includes("re-topic-dot"),
  "e7 real quote carries data-topic-tone for tinted border without .is-topic-bar or hidden .re-topic-dot");

const q8 = byEntryId.get("e8").renderQuote();
assert.ok(q8.includes('class="re is-topic-bar"') && !q8.includes("is-topic-cont"), "e8 new day promotes topic bar cleanly");

console.log("ALL_TOPIC_LABEL_SCHEME_B_TESTS_OK");
`

	out, err := runNodeScript(t, "", script, appJSPath, appCSSPath)
	if err != nil {
		t.Fatalf("topic label scheme B test failed: %v\n%s", err, string(out))
	}
	t.Log(string(out))
}
