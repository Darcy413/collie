package collie

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestWebEngineSwitchContracts is the node-side frontend contract for #t16563
// (ultra-light header engine switcher) and #t16566/#t16571 (strictly
// concentric Plan-B thinking ring). The Go HTTP/behavior contract lives in
// engine_switch_test.go; this test pins the web/CSS/i18n wiring that the
// browser matrix then exercises end to end.
func TestWebEngineSwitchContracts(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	script := `
const fs = require("fs");
const vm = require("vm");
const assert = require("assert");

const app = fs.readFileSync("web/app.js", "utf8");
const css = fs.readFileSync("web/app.css", "utf8");
const i18nSrc = fs.readFileSync("web/i18n.js", "utf8");
const engGo = fs.readFileSync("internal/collie/engine_switch.go", "utf8");
const apiGo = fs.readFileSync("internal/collie/superapi.go", "utf8");
const srvGo = fs.readFileSync("internal/collie/server.go", "utf8");

const WARN_ZH = "切换引擎将交接并重启新会话（记忆自动保留）";
const NEW_KEYS = [
  "collie.head.engineSwitchAria",
  "collie.head.enginePreviewTitle",
  "collie.head.enginePreviewSection",
  "collie.head.enginePreviewAria",
  "collie.head.engineSwitchConfirm",
  "collie.head.engineCancel",
  "collie.head.engineConfirm",
  "collie.head.engineSwitching",
  "collie.head.engineSwitched",
  "collie.head.engineSwitchFailed",
  "collie.head.engineErrInvalid",
  "collie.head.engineErrNotInstalled",
  "collie.head.engineErrConfirm",
];

// ─── 1. Frontend API contract ────────────────────────────────────────────
assert.ok(app.includes('api("/api/super/engines")'), "ensureChpEngines must GET /api/super/engines");
assert.ok(app.includes('api("/api/super/router/engine", {'), "chpConfirmEngineSwitch must POST /api/super/router/engine");
assert.ok(app.includes("body: { kind, model, effort: \"\", confirm: true }"), "switch POST must send kind/model/effort and explicit confirm:true");
assert.ok(app.includes(WARN_ZH), "app.js inline default must carry the exact mandated Chinese warning");
assert.ok(i18nSrc.includes('"collie.head.engineSwitchConfirm": "' + WARN_ZH + '"'), "zh i18n must carry the exact mandated warning wording");

// ─── 2. DOM hooks, state machine and safety gates ─────────────────────────
for (const hook of ["data-engine-pill", "data-preview-model", "data-engine-confirm", "data-engine-cancel"]) {
  assert.ok(app.includes(hook), "missing DOM hook " + hook);
}
for (const fn of [
  "async function ensureChpEngines",
  "function chpEngineLabel",
  "function chpCurrentWebKind",
  "function chpEngineErrText",
  "async function chpSelectEnginePill",
  "function chpPickPreviewModel",
  "function chpCancelEnginePreview",
  "async function chpConfirmEngineSwitch",
]) {
  assert.ok(app.includes(fn), "missing engine-switch function: " + fn);
}
// Only 2+ installed engines render pills; 0/1 keeps the exact static slot.
assert.ok(app.includes("if (engineList.length > 1)"), "pills must be gated on more than one installed engine");
assert.ok(
  app.includes('tx("collie.head.engine", "引擎 · {engine}", { engine })'),
  "single-engine/loading fallback must keep the static 引擎 · {engine} label",
);
// Clicking the current engine's pill dismisses preview instead of switching.
assert.match(app, /if \(kind === cur\) \{ chpCancelEnginePreview\(\); return; \}/);
// Async catalog loads are superseded by newer pill/cancel actions.
assert.ok(app.includes("if (chpEnginePreview !== kind) return;"), "stale preview catalog load must not overwrite newer state");
// Document-level delegation must scope clicks to the live pop and respect disabled.
assert.ok(app.includes('e.target.closest("[data-engine-pill]")') && app.includes("pop.contains(pill)"), "pill clicks must be delegated and pop-scoped");
assert.ok(app.includes('e.target.closest("[data-engine-confirm]")') && app.includes("!engConfirm.disabled"), "confirm delegation must respect disabled state");
assert.ok(app.includes('e.target.closest("[data-engine-cancel]")') && app.includes("!engCancel.disabled"), "cancel delegation must respect disabled state");
// Focus/scroll preservation across wholesale re-renders covers every new control.
assert.ok(app.includes('data-preview-model="${chpCssEsc(activeEl.dataset.previewModel)}"'), "focus restore must cover preview model rows");
assert.ok(app.includes('data-engine-pill="${chpCssEsc(activeEl.dataset.enginePill)}"'), "focus restore must cover engine pills");
assert.ok(app.includes('activeSel = "[data-engine-confirm]"') && app.includes('activeSel = "[data-engine-cancel]"'), "focus restore must cover confirm/cancel");
// Success path: bilingual toast + settings adoption + catalog cache invalidation.
assert.ok(app.includes('tx("collie.head.engineSwitched"'), "success must show the bilingual engine-switched toast key");
assert.ok(app.includes("chpModelsInfo = null;") && app.includes('ensureChpEngines(true)'), "after switch the model catalog cache and engine list must refresh");
// The long-badge compaction class is driven by the locale-aware width estimate.
assert.ok(app.includes('class="pop-head${longBadge ? " is-long-badge" : ""}"'), "pop-head must receive is-long-badge for wide badges");
assert.ok(app.includes('class="pop-state-badge-txt"'), "badge text must be wrapped for ellipsis guarding");

// ─── 3. CSS: strictly concentric thinking ring (#t16566) ────────────────
assert.match(
  css,
  /@keyframes chp-head-ring-spin\s*\{\s*to\s*\{\s*transform:\s*rotate\(360deg\);\s*\}\s*\}/,
  "must define chp-head-ring-spin keyframes",
);
assert.match(
  css,
  /#collie-head-btn \.dot\.sm\.working,\s*#collie-head-btn \.dot\.sm\.starting\s*\{[^}]*--chp-ring-size:\s*11px;[^}]*--chp-ring-bw:\s*1\.5px;[^}]*box-shadow:\s*none;[^}]*border:\s*var\(--chp-ring-bw\) solid var\(--line-2\);[^}]*border-radius:\s*50%;/,
  "header thinking dot must become a thin track ring with no inset hollow shadow",
);
assert.match(
  css,
  /#collie-head-btn \.dot\.sm\.working::after,\s*#collie-head-btn \.dot\.sm\.starting::after\s*\{[\s\S]*?left:\s*50%;[\s\S]*?top:\s*50%;[\s\S]*?width:\s*var\(--chp-ring-size\);[\s\S]*?height:\s*var\(--chp-ring-size\);[\s\S]*?margin-left:\s*calc\(var\(--chp-ring-size\)\s*\/\s*-2\);[\s\S]*?margin-top:\s*calc\(var\(--chp-ring-size\)\s*\/\s*-2\);[\s\S]*?border:\s*var\(--chp-ring-bw\) solid transparent;[\s\S]*?border-top-color:\s*var\(--fg\);[\s\S]*?transform-origin:\s*50% 50%;[\s\S]*?contain:\s*none;/,
  "header arc ::after must be center-anchored and exactly co-sized with the track ring",
);
assert.ok(
  /@media \(prefers-reduced-motion: no-preference\) \{[^@]*#collie-head-btn \.dot\.sm\.working::after[\s\S]*?animation:\s*chp-head-ring-spin \.85s linear infinite;/.test(css),
  "header ring spin must only animate under prefers-reduced-motion: no-preference",
);
assert.ok(css.includes(".chp-pop .pop-state-badge .dot.sm.working"), "pop badge must get the same concentric ring treatment");
assert.match(
  css,
  /\.chp-pop \.pop-state-badge \.dot\.sm\.working::after[\s\S]*?animation:\s*chp-head-ring-spin/,
  "pop badge arc must reuse the shared keyframes",
);
// The global .dot.working composite must remain untouched for sidebar/crew surfaces.
assert.match(
  css,
  /\.dot\.working, \.dot\.starting \{ box-shadow: inset 0 0 0 1\.5px var\(--fg\); \}/,
  "global .dot.working rule must stay as-is (header override is scoped)",
);
assert.ok(css.includes("contain: strict; animation: spin .9s linear infinite;"), "global spinner must keep its original strict-contain spin");

// ─── 4. CSS: engine pills + confirm bar + fit guards ──────────────────────
for (const sel of [
  ".chp-engines",
  ".chp-eng-pill",
  ".chp-eng-pill.is-active",
  ".chp-eng-pill.is-preview",
  ".chp-eng-confirm",
  ".chp-eng-confirm-title",
  ".chp-eng-confirm-warn",
  ".chp-eng-confirm-err",
  ".chp-eng-confirm-acts",
  ".chp-eng-confirm-primary",
  ".chp-pop .pop-head.is-long-badge .chp-eng-pill",
  ".chp-pop .pop-state-badge-txt",
]) {
  assert.ok(css.includes(sel), "CSS missing selector " + sel);
}
assert.match(
  css,
  /\.chp-pop\s*\{[^}]*width:\s*min\(336px, calc\(100vw - 24px\)\);/,
  "pop width must accommodate three pills beside common badges",
);
assert.match(
  css,
  /\.chp-eng-pill\s*\{[^}]*flex:\s*none;/,
  "engine pills must keep natural width; only the badge text may ellipsize",
);
assert.ok(
  css.includes("@media (max-width: 430px) {\n  .chp-pop { width: calc(100vw - 24px); max-height: min(440px, calc(100dvh - 24px)); }"),
  "phone media query must keep the full-viewport pop width",
);

// ─── 5. i18n dictionaries: all 13 keys bilingual with placeholder parity ─
function loadI18n() {
  const storage = new Map();
  const doc = {
    documentElement: { lang: "", dataset: {}, setAttribute() {}, getAttribute() { return null; } },
    title: "Collie",
    querySelectorAll: () => [],
    querySelector: () => null,
    getElementById: () => null,
  };
  const win = {
    navigator: { language: "zh-CN", languages: ["zh-CN"] },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => storage.set(k, String(v)),
      removeItem: (k) => storage.delete(k),
    },
    document: doc,
    addEventListener() {},
    dispatchEvent() {},
    console, Math, Date, JSON, Set, Map, RegExp, Object, Array, String, Number, Boolean, Error,
    Intl: { DateTimeFormat: function () { return { resolvedOptions: () => ({ locale: "zh-CN" }) }; } },
  };
  win.window = win;
  win.globalThis = win;
  vm.runInNewContext(i18nSrc, win, { filename: "web/i18n.js" });
  return win.CollieI18n;
}
const I = loadI18n();
for (const k of NEW_KEYS) {
  assert.ok(Object.prototype.hasOwnProperty.call(I.D.zh, k), "missing zh key " + k);
  assert.ok(Object.prototype.hasOwnProperty.call(I.D.en, k), "missing en key " + k);
  assert.ok(typeof I.D.zh[k] === "string" && I.D.zh[k].length > 0, "zh key empty: " + k);
  assert.ok(typeof I.D.en[k] === "string" && I.D.en[k].length > 0, "en key empty: " + k);
  const zp = [...I.D.zh[k].matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();
  const ep = [...I.D.en[k].matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();
  assert.deepEqual(zp, ep, "placeholder mismatch for " + k);
}
assert.equal(I.D.zh["collie.head.engineSwitchConfirm"], WARN_ZH);
assert.ok(
  I.D.en["collie.head.engineSwitchConfirm"].includes("hands over and restarts a new session")
    && I.D.en["collie.head.engineSwitchConfirm"].includes("memory is kept automatically"),
  "en warning must convey handover/restart + memory preservation",
);
assert.ok(I.D.zh["collie.head.enginePreviewTitle"].includes("{engine}"), "preview title must parameterize engine");
assert.ok(I.D.en["collie.head.enginePreviewTitle"].includes("{engine}"), "en preview title must parameterize engine");

// ─── 6. Go route + handler wiring ─────────────────────────────────────────
assert.ok(apiGo.includes('api("GET /api/super/engines", s.superRouterEngines)'), "superapi must register GET /api/super/engines");
assert.ok(apiGo.includes('api("POST /api/super/router/engine", s.superSwitchRouterEngine)'), "superapi must register POST /api/super/router/engine");
assert.ok(engGo.includes("func (s *Server) superRouterEngines"), "engine_switch.go must implement superRouterEngines");
assert.ok(engGo.includes("func (s *Server) superSwitchRouterEngine"), "engine_switch.go must implement superSwitchRouterEngine");
assert.ok(engGo.includes('var routerEngineWebKinds = []string{"claude", "codex", "antigravity"}'), "router engine web kinds must be fixed to claude/codex/antigravity");
for (const code of ["invalid_engine", "confirm_required", "engine_not_installed", "handover_in_progress", "router_busy", "hub_updating", "router_down", "handover_failed"]) {
  assert.ok(engGo.includes('"' + code + '"'), "engine_switch.go must emit error code " + code);
}
assert.ok(srvGo.includes("engineLookup func(binName string) string"), "Server must carry the injectable engineLookup seam");
// The shared handover error mapper must be used by both the legacy handover route and the new switch.
assert.ok(apiGo.includes("writeHandoverError(w, err)"), "legacy superHandover must reuse writeHandoverError");

console.log("engine switch frontend contract ok (" + NEW_KEYS.length + " i18n keys, ring + pills + routes)");
`
	cmd := exec.Command("node", "-e", script)
	cmd.Dir = filepath.Join("..", "..")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("engine switch frontend contract failed: %v\n%s", err, string(out))
	}
	t.Logf("%s", strings.TrimSpace(string(out)))
}
