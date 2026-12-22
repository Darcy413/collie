package web

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMobileToastDedupAndImageURLFilter(t *testing.T) {
	appJSPath := filepath.Join(t.TempDir(), "app.js")
	if err := os.WriteFile(appJSPath, AppJS(), 0o644); err != nil {
		t.Fatalf("write app.js: %v", err)
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");

const appSrc = fs.readFileSync(process.argv[1], "utf8");

function makeEl(tag = "div") {
  const attrs = new Map();
  const listeners = new Map();
  const el = {
    tagName: String(tag).toUpperCase(),
    className: "",
    textContent: "",
    innerHTML: "",
    title: "",
    type: "",
    dataset: {},
    style: { setProperty() {}, removeProperty() {} },
    children: [],
    parentNode: null,
    parentElement: null,
    isConnected: true,
    _gone: false,
    classList: {
      add(...cs) {
        const set = new Set((el.className || "").split(/\s+/).filter(Boolean));
        for (const c of cs) if (c) set.add(c);
        el.className = [...set].join(" ");
      },
      remove(...cs) {
        const drop = new Set(cs);
        el.className = (el.className || "").split(/\s+/).filter((c) => c && !drop.has(c)).join(" ");
      },
      contains(c) {
        return (el.className || "").split(/\s+/).includes(c);
      },
      toggle(c, force) {
        const has = el.classList.contains(c);
        const on = force === undefined ? !has : !!force;
        if (on) el.classList.add(c);
        else el.classList.remove(c);
        return on;
      },
    },
    setAttribute(k, v) { attrs.set(k, String(v)); },
    getAttribute(k) { return attrs.get(k) ?? null; },
    addEventListener(ev, fn) {
      if (!listeners.has(ev)) listeners.set(ev, []);
      listeners.get(ev).push(fn);
    },
    append(...nodes) {
      for (const n of nodes) {
        if (!n) continue;
        n.parentNode = el;
        n.parentElement = el;
        el.children.push(n);
      }
    },
    appendChild(n) { el.append(n); return n; },
    remove() {
      if (!el.parentNode) return;
      el.parentNode.children = el.parentNode.children.filter((c) => c !== el);
      el.parentNode = null;
      el.parentElement = null;
      el.isConnected = false;
    },
    contains(other) {
      if (other === el) return true;
      return el.children.some((c) => c.contains && c.contains(other));
    },
    querySelector() { return makeEl("div"); },
    querySelectorAll() { return []; },
    matches() { return false; },
    focus() {},
    get nextElementSibling() { return null; },
    get previousElementSibling() { return null; },
  };
  return el;
}

const toastsHost = makeEl("div");
toastsHost.id = "toasts";
const bodyEl = makeEl("body");
bodyEl.append(toastsHost);

const noop = () => {};
const ctx = {
  console,
  setTimeout: () => 1,
  clearTimeout: noop,
  setInterval: () => 0,
  clearInterval: noop,
  requestAnimationFrame: (fn) => fn(),
  addEventListener: noop,
  removeEventListener: noop,
  dispatchEvent: noop,
  Event,
  HTMLDialogElement: { prototype: {} },
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  fetch: () => Promise.reject(new Error("no network")),
  innerWidth: 390,
  innerHeight: 844,
  navigator: { userAgent: "node-test", clipboard: { writeText: async () => {} } },
  location: { href: "http://127.0.0.1/", origin: "http://127.0.0.1", pathname: "/", search: "", hash: "#/collie" },
  history: { pushState: noop, replaceState: noop },
  localStorage: { getItem: () => null, setItem: noop, removeItem: noop },
  sessionStorage: { getItem: () => null, setItem: noop, removeItem: noop },
  matchMedia: () => ({ matches: false, addEventListener: noop, removeEventListener: noop, addListener: noop, removeListener: noop }),
  ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
  IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  EventSource: class { addEventListener() {} close() {} },
  CSS: { escape: (s) => String(s) },
  customElements: { define: noop, get: () => undefined },
  Intl,
  document: {
    body: bodyEl,
    head: makeEl("head"),
    activeElement: null,
    hidden: false,
    visibilityState: "visible",
    documentElement: makeEl("html"),
    createElement: (tag) => makeEl(tag),
    createTextNode: (t) => ({ nodeValue: String(t || "") }),
    createDocumentFragment: () => makeEl("frag"),
    getElementById: (id) => (id === "toasts" ? toastsHost : makeEl("div")),
    querySelector: (sel) => (sel === "#toasts" ? toastsHost : makeEl("div")),
    querySelectorAll: () => [],
    addEventListener: noop,
    removeEventListener: noop,
  },
  window: null,
  URL,
  URLSearchParams,
  Map, Set, RegExp, Date, Math, JSON, Object, Array, String, Number, Boolean, Error, Promise,
};
ctx.window = ctx;
ctx.globalThis = ctx;

const marker = "  boot();\n})();";
assert.ok(appSrc.includes(marker), "expected boot() tail in app.js");
const wrapped = appSrc.replace(
  marker,
  "  globalThis.__t = { toast, isLocalDiskPathToken, extractImagePaths };\n})();"
);
vm.runInNewContext(wrapped, ctx, { filename: "app.js" });

const { toast, isLocalDiskPathToken, extractImagePaths } = ctx.__t;

// 1) Duplicate keyless toasts with same text + kind must collapse to one toast.
toast("auth_required", "attn");
toast("auth_required", "attn");
assert.equal(toastsHost.children.length, 1, "two identical keyless attn toasts must dedupe to 1");
assert.equal(toastsHost.children[0].dataset.msg, "auth_required");
assert.equal(toastsHost.children[0].dataset.toastKind, "attn");

// 2) Different kind or different message can coexist.
toast("auth_required", "");
assert.equal(toastsHost.children.length, 2, "same text with different kind coexists");
toast("other_error", "attn");
assert.equal(toastsHost.children.length, 3, "different text with same kind coexists");

// 3) Keyed toast dedup continues to work without touching keyless toasts.
toast("first", "attn", { key: "k1" });
toast("second", "attn", { key: "k1" });
assert.equal(toastsHost.children.length, 4, "keyed toast replaces previous entry with same key");
assert.equal(toastsHost.children[3].dataset.msg, "second");

// 4) Remote HTTP(S) image links and // protocol-relative fragments must never become local disk paths.
assert.equal(isLocalDiskPathToken("//example.com/a/b.png"), false, "protocol-relative // path rejected");
assert.equal(isLocalDiskPathToken("/tmp/shot.png"), true, "absolute local path accepted");
assert.equal(isLocalDiskPathToken("~/uploads/shot.jpg"), true, "home-relative local path accepted");
assert.equal(isLocalDiskPathToken("/icon.svg"), false, "single-segment root web route rejected");

const mdWithExternalLinks = [
  "Feedback ([view screenshot](https://example.com/obj/bucket/deploy/bug-20261222-IMG_1318.png)).",
  "Plain link: https://example.com/assets/preview.webp",
  "HTTP link: http://example.com/assets/old.jpg",
  "Protocol-relative: //example.com/assets/rel.png",
  "Inline external image: ![alt](https://example.com/inline.png)",
  "Real local shot: /tmp/local-verify.png",
].join("\n");
assert.deepEqual(
  [...extractImagePaths(mdWithExternalLinks)],
  ["/tmp/local-verify.png"],
  "extractImagePaths must skip http(s):// and // image URLs while preserving local paths"
);

console.log("OK: toast dedup and external image URL filtering verified");
`
	if out, err := runNodeScript(t, filepath.Join(".."), script, appJSPath); err != nil {
		t.Fatalf("node verification failed: %v\n%s", err, string(out))
	}
}
