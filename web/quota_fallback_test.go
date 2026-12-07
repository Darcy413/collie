package web

import (
	"testing"
)

func TestQuotaFallbackSelectionAndCalmVisuals(t *testing.T) {
	t.Parallel()

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");

const jsSrc = fs.readFileSync("quota.js", "utf8");
const cssSrc = fs.readFileSync("quota.css", "utf8");
const i18nSrc = fs.readFileSync("i18n.js", "utf8");

// 1. Static CSS guardrails: calm neutral fallback ring tokens across themes, no red/amber alarm,
// and red center dot explicitly gated off for .is-fallback.
assert.ok((cssSrc.match(/--q-fallback-ring:/g) || []).length >= 3, "light + media dark + data-theme dark must define --q-fallback-ring");
assert.ok((cssSrc.match(/--q-fallback-track:/g) || []).length >= 3, "light + media dark + data-theme dark must define --q-fallback-track");
const fbRule = cssSrc.match(/progress\.q-ring\.is-fallback\s*\{[^}]*\}/);
assert.ok(fbRule && !/danger|attn/i.test(fbRule[0]), "progress.q-ring.is-fallback must remain neutral gray without danger/attn");
assert.ok(cssSrc.includes(".q-ring-box:has(> progress.q-ring.is-exhausted:not(.is-fallback))::after"), "red center dot rule must exclude .is-fallback");

function makeClassList() {
  const s = new Set();
  return {
    add: (...xs) => xs.forEach((x) => x && s.add(x)),
    remove: (...xs) => xs.forEach((x) => s.delete(x)),
    toggle: (x, f) => {
      const on = f === undefined ? !s.has(x) : !!f;
      if (on) s.add(x);
      else s.delete(x);
      return on;
    },
    contains: (x) => s.has(x),
  };
}

function makeEl(id = "") {
  const attrs = new Map(), styles = new Map();
  let popOpen = false;
  return {
    id, textContent: "", innerHTML: "", title: "", hidden: false, disabled: false,
    classList: makeClassList(),
    style: {
      setProperty(k, v) { styles.set(k, String(v)); },
      getPropertyValue(k) { return styles.get(k) || ""; },
      left: "", right: "", top: "", bottom: "", opacity: "", transform: "", willChange: "",
    },
    addEventListener() {},
    setAttribute(k, v) { attrs.set(k, String(v)); },
    getAttribute(k) { return attrs.get(k) ?? ""; },
    matches(sel) { return sel === ":popover-open" ? popOpen : false; },
    showPopover() { popOpen = true; },
    hidePopover() { popOpen = false; },
    getBoundingClientRect() { return { left: 12, right: 44, top: 700, bottom: 732, width: 32, height: 32 }; },
    focus() {},
    contains() { return false; },
  };
}

const nowMs = Date.parse("2026-12-07T08:00:00Z");
class FixedDate extends Date {
  constructor(...args) { super(...(args.length ? args : [nowMs])); }
  static now() { return nowMs; }
}

const els = new Map();
const getEl = (sel) => { if (!els.has(sel)) els.set(sel, makeEl(sel)); return els.get(sel); };
const ctx = {
  console, Math, Date: FixedDate, JSON, Set, Map, Array, Object, Number, String, Boolean, URL, Promise,
  setInterval: () => 1, clearInterval() {}, setTimeout: () => 1, clearTimeout() {},
  CSS: { supports: (q) => q === "position-area: block-start" },
  matchMedia: () => ({ matches: false }),
  localStorage: { getItem: () => "zh", setItem() {} },
  navigator: { language: "zh-CN" },
  document: {
    documentElement: { lang: "zh-CN", dataset: {}, setAttribute() {} },
    querySelector: getEl,
    querySelectorAll: () => [],
    createElement: makeEl,
    body: { append() {} },
    addEventListener() {},
  },
};
ctx.window = {
  innerWidth: 1280, innerHeight: 800,
  localStorage: ctx.localStorage,
  navigator: ctx.navigator,
  addEventListener() {},
};
vm.createContext(ctx);
vm.runInContext(i18nSrc, ctx);
vm.runInContext(jsSrc, ctx);

const Q = ctx.window.__collieQuota;
Q.init({ api: async () => ({ updated_at: "2026-12-07T08:00:00Z", agents: [] }), toast() {} });

const navBtn = getEl("#nav-quota");
const railBtn = getEl("#rail-quota");
const navRing = getEl("#nav-quota-ring");
const railRing = getEl("#rail-quota-ring");
const chpSub = getEl("#chp-quota-sub");

// 2. Highest remaining_pct wins over 0% and low engines; local-first beats higher remote; ties preserve order.
const multiSnap = {
  updated_at: "2026-12-07T08:00:00Z",
  machines: [
    {
      machine: "node-b", name: "Workstation", local: false, online: true, updated_at: "2026-12-07T08:00:00Z",
      agents: [
        { kind: "agy", name: "Antigravity", status: "ok", pools: [{ group: "Gemini", windows: [{ id: "5h", label: "5 小时", remaining_pct: 98 }] }] },
      ],
    },
    {
      machine: "", name: "Hub", local: true, online: true, updated_at: "2026-12-07T08:00:00Z",
      agents: [
        { kind: "claude", name: "Claude Code", status: "degraded", note: "API mode" },
        { kind: "zero-eng", name: "Zero Engine", status: "ok", pools: [{ group: "", windows: [{ id: "5h", label: "5 小时", remaining_pct: 0, over: true, enforcing: true }] }] },
        { kind: "low-eng", name: "Low Engine", status: "ok", pools: [{ group: "", windows: [{ id: "5h", label: "5 小时", remaining_pct: 14 }] }] },
        { kind: "first-84", name: "First 84", status: "ok", pools: [{ group: "", windows: [{ id: "5h", label: "5 小时", remaining_pct: 84 }] }] },
        { kind: "second-84", name: "Second 84", status: "ok", pools: [{ group: "", windows: [{ id: "5h", label: "5 小时", remaining_pct: 84 }] }] },
      ],
    },
  ],
};
Q.onEvent(multiSnap);
Q.setContext({ kind: "claude", model: "sonnet", source: "router" });
Q.open(navBtn);
assert.equal(navBtn.hidden, false);
assert.equal(navRing.style.getPropertyValue("--q-val"), "84");
assert.equal(navRing.classList.contains("is-fallback"), true);
assert.equal(navRing.classList.contains("is-low"), false);
assert.equal(navRing.classList.contains("is-exhausted"), false);
assert.equal(railRing.classList.contains("is-fallback"), true);
assert.equal(railRing.classList.contains("is-exhausted"), false);
assert.equal(chpSub.classList.contains("is-fallback"), true);
assert.equal(chpSub.classList.contains("is-low"), false);
assert.equal(chpSub.classList.contains("is-exhausted"), false);
assert.ok(navBtn.title.includes("Hub/first-84") && navBtn.title.includes("84%"), "tooltip must identify local machine + first tied engine: " + navBtn.title);
assert.ok(getEl("#qp-body").innerHTML.includes("Hub/first-84") && getEl("#qp-body").innerHTML.includes(">兜底</span>"), "popover must show machine+engine fallback disclosure and 兜底 tag");

// 3. When local only has 0%, remote healthy engine wins over local 0%.
const localZeroRemoteOkSnap = {
  updated_at: "2026-12-07T08:00:00Z",
  machines: [
    {
      machine: "", name: "Hub", local: true, online: true, updated_at: "2026-12-07T08:00:00Z",
      agents: [
        { kind: "claude", name: "Claude Code", status: "degraded", note: "API mode" },
        { kind: "zero-eng", name: "Zero Engine", status: "ok", pools: [{ group: "", windows: [{ id: "5h", label: "5 小时", remaining_pct: 0, over: true }] }] },
      ],
    },
    {
      machine: "node-b", name: "Workstation", local: false, online: true, updated_at: "2026-12-07T08:00:00Z",
      agents: [
        { kind: "codex", name: "Codex", status: "ok", pools: [{ group: "", windows: [{ id: "5h", label: "5 小时", remaining_pct: 15 }] }] },
      ],
    },
  ],
};
Q.onEvent(localZeroRemoteOkSnap);
Q.setContext({ kind: "claude", model: "sonnet", source: "router" });
assert.equal(navRing.style.getPropertyValue("--q-val"), "15");
assert.equal(navRing.classList.contains("is-fallback"), true);
assert.equal(navRing.classList.contains("is-low"), false, "15% fallback must NOT trigger amber is-low");
assert.equal(navRing.classList.contains("is-exhausted"), false, "15% fallback must NOT trigger red is-exhausted");
assert.ok(navBtn.title.includes("Workstation/codex") && navBtn.title.includes("15%"));

// 4. Only when EVERY valid engine is 0% does fallback degrade to 0% — still with calm is-fallback and zero red alert.
const allZeroSnap = {
  updated_at: "2026-12-07T08:00:00Z",
  machines: [
    {
      machine: "node-b", name: "Workstation", local: false, online: true, updated_at: "2026-12-07T08:00:00Z",
      agents: [
        { kind: "remote-zero", name: "Remote Zero", status: "ok", pools: [{ group: "", windows: [{ id: "5h", label: "5 小时", remaining_pct: 0, over: true }] }] },
      ],
    },
    {
      machine: "", name: "Hub", local: true, online: true, updated_at: "2026-12-07T08:00:00Z",
      agents: [
        { kind: "claude", name: "Claude Code", status: "degraded", note: "API mode" },
        { kind: "local-zero", name: "Local Zero", status: "ok", pools: [{ group: "", windows: [{ id: "5h", label: "5 小时", remaining_pct: 0, over: true, enforcing: true }] }] },
      ],
    },
  ],
};
Q.onEvent(allZeroSnap);
Q.setContext({ kind: "claude", model: "sonnet", source: "router" });
assert.equal(navBtn.hidden, false);
assert.equal(navRing.style.getPropertyValue("--q-val"), "0");
assert.equal(navRing.classList.contains("is-fallback"), true);
assert.equal(navRing.classList.contains("is-exhausted"), false, "0% fallback must NEVER trigger red is-exhausted");
assert.equal(navRing.classList.contains("is-low"), false);
assert.equal(railRing.classList.contains("is-fallback"), true);
assert.equal(railRing.classList.contains("is-exhausted"), false);
assert.equal(chpSub.classList.contains("is-exhausted"), false);
assert.ok(navBtn.title.includes("Hub/local-zero"), "all-0% fallback still prefers local machine: " + navBtn.title);

// 5. Direct primary engine hits keep original normal / low (amber) / exhausted (red) semantics unchanged.
Q.setContext({ kind: "local-zero", model: "", machine: "", source: "router" });
assert.equal(navRing.classList.contains("is-fallback"), false);
assert.equal(navRing.classList.contains("is-exhausted"), true, "direct primary 0% must keep red is-exhausted");
assert.equal(chpSub.classList.contains("is-exhausted"), true);

Q.onEvent(localZeroRemoteOkSnap);
Q.setContext({ kind: "codex", model: "", machine: "node-b", source: "pane" });
assert.equal(navRing.classList.contains("is-fallback"), false);
assert.equal(navRing.classList.contains("is-low"), true, "direct primary 15% must keep amber is-low");
assert.equal(navRing.classList.contains("is-exhausted"), false);

// 6. When NO engine has valid numeric data, footer/rail triggers stay hidden.
Q.onEvent({
  updated_at: "2026-12-07T08:00:00Z",
  agents: [{ kind: "claude", name: "Claude Code", status: "degraded", note: "API mode" }],
  machines: [
    {
      machine: "", name: "Hub", local: true, online: true, updated_at: "2026-12-07T08:00:00Z",
      agents: [{ kind: "claude", name: "Claude Code", status: "degraded", note: "API mode" }],
    },
  ],
});
Q.setContext({ kind: "claude", model: "sonnet", source: "router" });
assert.equal(navBtn.hidden, true);
assert.equal(railBtn.hidden, true);

console.log("web quota fallback calm tests ok");
`
	if out, err := runNodeScript(t, "", script); err != nil {
		t.Fatalf("web quota fallback test failed: %v\n%s", err, string(out))
	}
}
