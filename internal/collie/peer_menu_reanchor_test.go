package collie

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestWebPeerMenuReanchorContracts(t *testing.T) {
	t.Parallel()
	requireNode(t)

	script := `
const fs = require("fs");
const vm = require("vm");
const assert = require("assert");

const bundle = require("./scripts/web-bundle.cjs");
const peersSrc = fs.readFileSync("web/js/08-peers.js", "utf8");
const demoPanelsSrc = fs.readFileSync("docs/demo/app-panels.js", "utf8");

// 1. Static parity between web/js/08-peers.js and docs/demo/app-panels.js
for (const [label, src] of [["web/js/08-peers.js", peersSrc], ["docs/demo/app-panels.js", demoPanelsSrc]]) {
  assert(src.includes("function reanchorOpenPeerPopovers(slot)"), label + ": missing reanchorOpenPeerPopovers");
  assert(src.includes("const restoreToggleFocus ="), label + ": missing restoreToggleFocus");
  const calls = (src.match(/reanchorOpenPeerPopovers\(slot\);/g) || []).length;
  assert.strictEqual(calls, 2, label + ": expected 2 reanchorOpenPeerPopovers(slot) calls (empty + list), got " + calls);
}

// 2. Extract reanchorOpenPeerPopovers and verify behavior in VM
const start = peersSrc.indexOf("function reanchorOpenPeerPopovers(slot) {");
assert(start >= 0, "cannot find reanchorOpenPeerPopovers start");
const endMarker = "\n  let peerPopGlobalBound = false;";
const end = peersSrc.indexOf(endMarker, start);
assert(end > start, "cannot find reanchorOpenPeerPopovers end");
const fnSrc = peersSrc.slice(start, end);

function makeBtn(attrs) {
  const styles = new Map();
  const attrMap = new Map();
  return {
    dataset: { ...attrs },
    isConnected: true,
    style: {
      setProperty(k, v) { styles.set(k, v); },
      removeProperty(k) { styles.delete(k); },
      getPropertyValue(k) { return styles.get(k) || ""; },
    },
    setAttribute(k, v) { attrMap.set(k, String(v)); },
    getAttribute(k) { return attrMap.get(k) || ""; },
  };
}

function makePop(cls = "") {
  const classes = new Set(cls ? cls.split(/\s+/) : []);
  return {
    open: false,
    _lastOpenRect: null,
    classList: {
      contains(c) { return classes.has(c); },
    },
    getBoundingClientRect() { return { left: 420, top: 240, width: 260, height: 320 }; },
  };
}

function makeHarness({ nativeAnchor = true } = {}) {
  const actionPop = makePop("");
  const modePop = makePop("");
  const calls = { clearAnchor: 0, clearInline: 0, fallback: [], hide: [] };
  const ctx = {
    __S: {
      intModalKind: "peers",
      intModalDraft: {
        activeActionPeerId: "",
        activeModeTarget: null,
      },
    },
    intModal: { open: true },
    peerPopAnchorEl: null,
    peerPopOpenMeta: { pop: null, trigger: null, fromPointer: true },
    $: (sel) => (sel === "#peer-action-popover" ? actionPop : sel === "#peer-mode-popover" ? modePop : null),
    isPeerPopOpen: (p) => !!(p && p.open),
    supportsPeerNativeAnchor: () => nativeAnchor,
    clearPeerPopAnchor() {
      calls.clearAnchor++;
      if (ctx.peerPopAnchorEl) {
        ctx.peerPopAnchorEl.style.removeProperty("anchor-name");
        ctx.peerPopAnchorEl.setAttribute("aria-expanded", "false");
        ctx.peerPopAnchorEl = null;
      }
    },
    clearPeerPopoverInlinePos() { calls.clearInline++; },
    positionPeerPopoverFallback(pop, trig, matchWidth, alignStart) {
      calls.fallback.push({ pop, trig, matchWidth, alignStart });
    },
    hidePeerPopovers(opts) {
      calls.hide.push(opts);
      actionPop.open = false;
      modePop.open = false;
      ctx.clearPeerPopAnchor();
      ctx.peerPopOpenMeta = { pop: null, trigger: null, fromPointer: false };
    },
    actionPop,
    modePop,
    calls,
  };
  vm.createContext(ctx);
  vm.runInContext(fnSrc, ctx);
  return ctx;
}

// Scenario A: action popover re-anchors to newly rendered button after detached anchor (native anchor)
{
  const h = makeHarness({ nativeAnchor: true });
  const oldBtn = makeBtn({ peerMore: "p1" });
  oldBtn.style.setProperty("anchor-name", "--pm-anchor");
  oldBtn.setAttribute("aria-expanded", "true");
  oldBtn.isConnected = false;

  const newBtn = makeBtn({ peerMore: "p1" });
  h.actionPop.open = true;
  h.__S.intModalDraft.activeActionPeerId = "p1";
  h.peerPopAnchorEl = oldBtn;
  h.peerPopOpenMeta = { pop: h.actionPop, trigger: oldBtn, fromPointer: true };

  const slot = { querySelectorAll: (s) => (s === "[data-peer-more]" ? [newBtn] : []) };
  h.reanchorOpenPeerPopovers(slot);

  assert.strictEqual(oldBtn.style.getPropertyValue("anchor-name"), "");
  assert.strictEqual(oldBtn.getAttribute("aria-expanded"), "false");
  assert.strictEqual(newBtn.style.getPropertyValue("anchor-name"), "--pm-anchor");
  assert.strictEqual(newBtn.getAttribute("aria-expanded"), "true");
  assert.strictEqual(h.peerPopAnchorEl, newBtn);
  assert.strictEqual(h.peerPopOpenMeta.trigger, newBtn);
  assert.strictEqual(h.calls.clearInline, 1);
  assert.strictEqual(h.calls.hide.length, 0);
  assert.deepStrictEqual(
    JSON.parse(JSON.stringify(h.actionPop._lastOpenRect)),
    { left: 420, top: 240, width: 260, height: 320 }
  );
}

// Scenario B: fallback mode calls positionPeerPopoverFallback with new connected button
{
  const h = makeHarness({ nativeAnchor: false });
  const oldBtn = makeBtn({ peerMore: "p1" });
  oldBtn.isConnected = false;
  const newBtn = makeBtn({ peerMore: "p1" });
  h.actionPop.open = true;
  h.__S.intModalDraft.activeActionPeerId = "p1";
  h.peerPopAnchorEl = oldBtn;
  h.peerPopOpenMeta = { pop: h.actionPop, trigger: oldBtn, fromPointer: true };

  const slot = { querySelectorAll: (s) => (s === "[data-peer-more]" ? [newBtn] : []) };
  h.reanchorOpenPeerPopovers(slot);

  assert.strictEqual(h.calls.fallback.length, 1);
  assert.strictEqual(h.calls.fallback[0].trig, newBtn);
  assert.strictEqual(h.peerPopAnchorEl, newBtn);
}

// Scenario C: removed peer closes popover cleanly instead of leaving it at (0,0)
{
  const h = makeHarness({ nativeAnchor: true });
  const oldBtn = makeBtn({ peerMore: "p-gone" });
  oldBtn.isConnected = false;
  const otherBtn = makeBtn({ peerMore: "p-other" });
  h.actionPop.open = true;
  h.__S.intModalDraft.activeActionPeerId = "p-gone";
  h.peerPopAnchorEl = oldBtn;
  h.peerPopOpenMeta = { pop: h.actionPop, trigger: oldBtn, fromPointer: true };

  const slot = { querySelectorAll: (s) => (s === "[data-peer-more]" ? [otherBtn] : []) };
  h.reanchorOpenPeerPopovers(slot);

  assert.strictEqual(h.calls.hide.length, 1);
  assert.strictEqual(h.calls.hide[0].instant, true);
  assert.strictEqual(h.actionPop.open, false);
  assert.strictEqual(h.peerPopAnchorEl, null);
}

// Scenario D: mode popover re-anchors by kind + peerId and updates triggerEl
{
  const h = makeHarness({ nativeAnchor: true });
  const oldBtn = makeBtn({ peerModeTarget: "peer", peerId: "p2" });
  oldBtn.isConnected = false;
  const newBtn = makeBtn({ peerModeTarget: "peer", peerId: "p2" });
  h.modePop.open = true;
  h.__S.intModalDraft.activeModeTarget = { kind: "peer", peerId: "p2", triggerEl: oldBtn };
  h.peerPopAnchorEl = oldBtn;
  h.peerPopOpenMeta = { pop: h.modePop, trigger: oldBtn, fromPointer: true };

  const slot = { querySelectorAll: (s) => (s === "[data-peer-mode-target]" ? [newBtn] : []) };
  h.reanchorOpenPeerPopovers(slot);

  assert.strictEqual(h.peerPopAnchorEl, newBtn);
  assert.strictEqual(h.__S.intModalDraft.activeModeTarget.triggerEl, newBtn);
  assert.strictEqual(newBtn.style.getPropertyValue("anchor-name"), "--pm-anchor");
}

console.log("ok: peer menu reanchor contracts passed");
`

	out, err := runNodeTest(t, filepath.Join("..", ".."), script)
	if err != nil {
		t.Fatalf("node contract test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "ok: peer menu reanchor contracts passed") {
		t.Fatalf("unexpected output: %s", string(out))
	}
}
