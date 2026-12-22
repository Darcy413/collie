package collie

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInPlaceReceiptAttachments(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	lightboxSrc, err := os.ReadFile(filepath.Join(root, "web", "js", "14-files-lightbox.js"))
	if err != nil {
		t.Fatalf("read 14-files-lightbox.js: %v", err)
	}
	if !strings.Contains(string(lightboxSrc), `det.classList?.contains("reply-receipt")`) || !strings.Contains(string(lightboxSrc), `if (det.open) observeThumbs(det)`) {
		t.Fatal("14-files-lightbox.js toggle handler must hydrate thumbnails when details.reply-receipt opens")
	}
	cssSrc, err := os.ReadFile(filepath.Join(root, "web", "css", "06-rich-rendering-motion.css"))
	if err != nil {
		t.Fatalf("read 06-rich-rendering-motion.css: %v", err)
	}
	for _, needle := range []string{".rr-media {", ".rr-media .thumbs", ".rr-media .thumb", ".rr-media .att"} {
		if !strings.Contains(string(cssSrc), needle) {
			t.Fatalf("06-rich-rendering-motion.css missing %q", needle)
		}
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const root = process.cwd();
const bundle = require(path.resolve(root, "scripts/web-bundle.cjs"));
const webI18nSrc = fs.readFileSync(path.join(root, "web/i18n.js"), "utf8");
const demoI18nSrc = fs.readFileSync(path.join(root, "docs/demo/i18n.js"), "utf8");
const webAppSrc = bundle.readWebAppJS(root);
const demoAppSrc = fs.readFileSync(path.join(root, "docs/demo/app.js"), "utf8");

function makeClassList(initial = "") {
  const s = new Set(String(initial || "").split(/\s+/).filter(Boolean));
  return {
    add(...cs) { cs.forEach((c) => c && s.add(c)); },
    remove(...cs) { cs.forEach((c) => s.delete(c)); },
    contains(c) { return s.has(c); },
    toggle(c, f) { const on = f === undefined ? !s.has(c) : !!f; if (on) s.add(c); else s.delete(c); return on; },
    toString() { return [...s].join(" "); },
  };
}

function makeEl(id = "", tag = "DIV", lookup = null) {
  const attrs = new Map();
  const el = {
    id, tagName: tag, nodeType: 1, hidden: false, disabled: false, open: false, textContent: "", innerHTML: "", value: "",
    dataset: {}, style: { setProperty() {}, removeProperty() {}, getPropertyValue: () => "" },
    children: [], childNodes: [], parentNode: null, parentElement: null, classList: makeClassList(""),
    get className() { return this.classList.toString(); },
    set className(v) { this.classList = makeClassList(v); },
    setAttribute(k, v) { attrs.set(k, String(v)); },
    getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
    hasAttribute(k) { return attrs.has(k); },
    removeAttribute(k) { attrs.delete(k); },
    append(...cs) { cs.forEach((c) => { if (c && typeof c === "object") this.appendChild(c); }); },
    prepend(...cs) { cs.reverse().forEach((c) => { if (c && typeof c === "object") this.insertBefore(c, this.children[0] || null); }); },
    appendChild(c) { c.parentNode = this; c.parentElement = this; this.children.push(c); this.childNodes.push(c); return c; },
    insertBefore(c, ref) {
      c.parentNode = this; c.parentElement = this;
      const i = ref ? this.children.indexOf(ref) : -1;
      if (i >= 0) { this.children.splice(i, 0, c); this.childNodes.splice(i, 0, c); }
      else { this.children.push(c); this.childNodes.push(c); }
      return c;
    },
    replaceChild(n, o) {
      const i = this.children.indexOf(o);
      if (i >= 0) { this.children[i] = n; this.childNodes[i] = n; n.parentNode = this; n.parentElement = this; o.parentNode = null; o.parentElement = null; }
      return o;
    },
    removeChild(c) {
      const i = this.children.indexOf(c);
      if (i >= 0) { this.children.splice(i, 1); this.childNodes.splice(i, 1); c.parentNode = null; c.parentElement = null; }
      return c;
    },
    remove() { if (this.parentNode) this.parentNode.removeChild(this); },
    contains(c) { return c === this || this.children.includes(c); },
    matches() { return false; },
    focus() {}, blur() {}, click() {}, scrollTo() {}, setSelectionRange() {},
    querySelector(s) { return lookup ? lookup(s) : null; },
    querySelectorAll() { return []; },
    addEventListener() {}, removeEventListener() {},
    closest() { return null; },
    cloneNode() { return makeEl(this.id, this.tagName, lookup); },
    getBoundingClientRect() { return { top: 0, bottom: 0, left: 0, right: 0, width: 0, height: 0 }; },
  };
  return el;
}

function runSuite(label, appSrc, i18nSrc) {
  const els = new Map();
  const getEl = (sel) => { if (!els.has(sel)) els.set(sel, makeEl(sel, "DIV", getEl)); return els.get(sel); };
  const scroller = getEl("#super-scroller");
  scroller.clientHeight = 700; scroller.scrollHeight = 700; scroller.scrollTop = 0;
  getEl("#super-thread").parentElement = scroller;
  getEl("#td-list").parentElement = getEl("#td-body");
  const store = new Map();
  const observed = [];
  const doc = {
    documentElement: makeEl("html", "HTML", getEl),
    body: makeEl("body", "BODY", getEl),
    hidden: false, visibilityState: "visible", activeElement: null, title: "Collie",
    getElementById: (id) => getEl("#" + id),
    querySelector: (sel) => (sel === "dialog[open]" ? null : getEl(sel)),
    querySelectorAll: () => [],
    createElement: (tag) => makeEl("", String(tag).toUpperCase(), getEl),
    createDocumentFragment: () => makeEl("", "#FRAGMENT", getEl),
    createTextNode: (t) => ({ nodeType: 3, textContent: String(t) }),
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  };
  const sandbox = {
    console,
    setTimeout: (fn, ms = 0) => (ms <= 500 ? setTimeout(fn, 1) : 1), clearTimeout, setInterval: () => 1, clearInterval() {},
    queueMicrotask, URL, URLSearchParams, Date, Math, JSON, RegExp, Map, Set, WeakMap, WeakSet, Promise, Uint8Array, Intl, Array, Object, Number, String, Boolean, Error, TypeError,
    TextEncoder, TextDecoder, AbortController, encodeURIComponent, decodeURIComponent,
    localStorage: {
      getItem: (k) => (store.has(k) ? store.get(k) : null),
      setItem: (k, v) => store.set(k, String(v)),
      removeItem: (k) => store.delete(k),
    },
    sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    navigator: { userAgent: "node-test", language: "zh-CN", maxTouchPoints: 0, clipboard: { writeText: async () => {} } },
    location: { protocol: "http:", host: "127.0.0.1:7788", hostname: "127.0.0.1", origin: "http://127.0.0.1:7788", href: "http://127.0.0.1:7788/#/collie", pathname: "/", search: "", hash: "#/collie" },
    history: { state: { collieIdx: 0 }, replaceState() {}, pushState() {} },
    innerWidth: 1440, innerHeight: 900, devicePixelRatio: 2,
    matchMedia: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    requestAnimationFrame: (fn) => { fn(0); return 1; }, cancelAnimationFrame() {},
    performance: { now: () => Date.now() },
    document: doc,
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
    Event: class Event { constructor(t) { this.type = t; } },
    CustomEvent: class CustomEvent { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
    EventSource: class { constructor() {} close() {} addEventListener() {} },
    CSS: { escape: (s) => String(s || ""), supports: () => true },
    ResizeObserver: class { observe() {} unobserve() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
    HTMLDialogElement: { prototype: {} },
    fetch: async (url) => ({
      ok: true, status: 200, headers: { get: () => "application/json" },
      text: async () => (String(url).includes("/api/state") ? '{"ok":true,"agents":[],"shells":[],"machines":[]}' : "{}"),
    }),
  };
  sandbox.window = sandbox;
  sandbox.globalThis = sandbox;

  const hook = [
    ";window.__rrTest = {",
    "  replyOptsMarkup,",
    "  replyOptsSig,",
    "  resolveDecisionInfo,",
    "  patchReplyReceiptInPlace,",
    "  pickedReplyOpts,",
    "  extractReceiptMedia,",
    "  setObserveThumbsSpy(fn) { observeThumbs = fn; },",
    "};",
  ].join("\n");
  const idx = appSrc.lastIndexOf("})();");
  assert.ok(idx > 0, label + ": IIFE end");
  const ctx = vm.createContext(sandbox);
  vm.runInContext(i18nSrc, ctx);
  vm.runInContext(appSrc.slice(0, idx) + hook + appSrc.slice(idx), ctx, { filename: label });
  const T = sandbox.__rrTest;
  sandbox.CollieI18n.setLang("zh");
  T.setObserveThumbsSpy((el) => observed.push(el));

  const now = "2026-12-22T08:50:00Z";
  const imgA = "/tmp/collie-up/shot-a.png";
  const imgB = "/tmp/collie-up/shot-b.jpg";
  const pdfA = "/tmp/collie-up/report.pdf";
  const txtA = "/tmp/collie-up/notes.txt";

  // 1) 文字 + 图片（服务端回读态，e.pick.text 含完整附件块 + 关联 user entry 去重）
  const c1 = {
    id: "e1", role: "collie", text: "选哪个方案？", at: now, options: ["方案 A", "方案 B"],
    pick: { state: "custom", text: "按截图这样改\n附件：\n" + imgA, at: now, in_place: true },
  };
  const u1 = {
    id: "u1", role: "user", text: "按截图这样改\n附件：\n" + imgA, at: now, in_place: true,
    re: { entry: "e1", who: "Collie", text: "选哪个方案？" },
  };
  const h1 = T.replyOptsMarkup(c1, 0, [c1, u1], new Set());
  assert.ok(h1.includes('<div class="rr-custom-note">按截图这样改</div>'), label + ": text+img note rendered");
  assert.ok(h1.includes('<div class="rr-media">'), label + ": text+img rr-media rendered");
  assert.equal((h1.match(/data-img="/g) || []).length, 1, label + ": deduplicated single image thumb");
  assert.ok(h1.includes('data-img="' + imgA + '"'), label + ": image path matches");
  assert.ok(h1.includes('<span class="rr-val">按截图这样改</span>'), label + ": summary stays compact text");
  assert.ok(h1.indexOf("rr-custom-note") < h1.indexOf("rr-media"), label + ": rr-media sits below note");
  assert.ok(h1.indexOf("rr-media") < h1.indexOf("rr-body-cap"), label + ": rr-media sits above origOptions");

  // 2) 纯图片无文字（summary 显示「附件消息」，不渲染重复的「附件消息」note）
  const c2 = {
    id: "e2", role: "collie", text: "请看效果", at: now, options: ["OK", "再调"],
    pick: { state: "custom", text: "附件：\n" + imgA + "\n" + imgB, at: now, in_place: true },
  };
  const h2 = T.replyOptsMarkup(c2, 0, [c2], new Set());
  assert.ok(h2.includes('<span class="rr-val">附件消息</span>'), label + ": img-only summary falls back to 附件消息");
  assert.ok(!h2.includes('class="rr-custom-note"'), label + ": img-only omits redundant 附件消息 note box");
  assert.equal((h2.match(/data-img="/g) || []).length, 2, label + ": img-only renders both thumbs");

  // 3) 非图片文件（复用 .att / .snap-chip[data-open-file]）
  const c3 = {
    id: "e3", role: "collie", text: "请给资料", at: now, options: ["已发", "稍后"],
    pick: { state: "custom", text: "资料放这里\n附件：\n" + pdfA + "\n" + txtA, at: now, in_place: true },
  };
  const h3 = T.replyOptsMarkup(c3, 0, [c3], new Set());
  assert.ok(h3.includes('<div class="rr-custom-note">资料放这里</div>'), label + ": file note rendered");
  assert.ok(h3.includes('<div class="att">'), label + ": file chips wrapped in .att");
  assert.ok(h3.includes('data-open-file="' + pdfA + '"'), label + ": pdf chip rendered");
  assert.ok(h3.includes('data-open-file="' + txtA + '"'), label + ": txt chip rendered");
  assert.ok(!h3.includes('data-img="'), label + ": non-image files do not render img thumb");

  // 4) e.pick.text 被剥离/缺失附件块时，仍从关联 user entry (replyByTarget) 合并恢复附件
  const c4 = {
    id: "e4", role: "collie", text: "确认吗？", at: now, options: ["是", "否"],
    pick: { state: "custom", text: "看这张图", at: now, in_place: true },
  };
  const u4 = {
    id: "u4", role: "user", text: "看这张图\n附件：\n" + imgB, at: now, in_place: true,
    re: { entry: "e4", who: "Collie", text: "确认吗？" },
  };
  const h4 = T.replyOptsMarkup(c4, 0, [c4, u4], new Set());
  assert.ok(h4.includes('data-img="' + imgB + '"'), label + ": fallback merges attachment from replyByTarget user entry");

  // 5) 乐观态 pickedReplyOpts（sending: true, inPlace: true）提交瞬间保留图片
  const c5 = { id: "e5", role: "collie", text: "选一个", at: now, options: ["A", "B"] };
  T.pickedReplyOpts.set("e5", { state: "custom", text: "刚上传\n附件：\n" + imgA, at: now, sending: true, inPlace: true });
  const h5 = T.replyOptsMarkup(c5, 0, [c5], new Set());
  assert.ok(h5.includes("is-sending"), label + ": optimistic state has is-sending");
  assert.ok(h5.includes('<div class="rr-custom-note">刚上传</div>'), label + ": optimistic note rendered");
  assert.ok(h5.includes('data-img="' + imgA + '"'), label + ": optimistic image rendered immediately");
  const sig5a = T.replyOptsSig(c5, 0, [c5], new Set());
  T.pickedReplyOpts.set("e5", { state: "custom", text: "刚上传\n附件：\n" + imgA + "\n" + imgB, at: now, sending: true, inPlace: true });
  const sig5b = T.replyOptsSig(c5, 0, [c5], new Set());
  assert.notEqual(sig5a, sig5b, label + ": replyOptsSig changes when attachment list changes");
  T.pickedReplyOpts.delete("e5");

  // 6) patchReplyReceiptInPlace 原地更新 .rr-media 并保留 open + 触发 observeThumbs
  const mkBody = (noteText, imgPaths) => {
    const body = makeEl("", "DIV");
    body.className = "rr-body";
    body.classList = makeClassList("rr-body");
    const cap = makeEl("", "DIV");
    cap.classList = makeClassList("rr-body-cap");
    const note = noteText ? makeEl("", "DIV") : null;
    if (note) { note.classList = makeClassList("rr-custom-note"); note.textContent = noteText; body.appendChild(note); }
    const media = imgPaths.length ? makeEl("", "DIV") : null;
    if (media) {
      media.classList = makeClassList("rr-media");
      const thumbs = imgPaths.map((p) => { const b = makeEl("", "BUTTON"); b.classList = makeClassList("thumb"); b.dataset.img = p; return b; });
      media.querySelectorAll = (sel) => (sel === ".thumb[data-img]" ? thumbs : []);
      body.appendChild(media);
    }
    body.appendChild(cap);
    body.querySelector = (sel) => {
      if (sel === ".rr-custom-note") return note;
      if (sel === ".rr-media") return media;
      if (sel === ".rr-body-cap") return cap;
      return null;
    };
    return { body, note, media, cap };
  };
  const mkRec = (id, valText, noteText, imgPaths, isOpen) => {
    const r = makeEl("", "DETAILS");
    r.open = !!isOpen;
    r.dataset.entry = id;
    r.classList = makeClassList("reply-receipt is-replied");
    const sum = makeEl("", "SUMMARY");
    const val = makeEl("", "SPAN");
    val.textContent = valText;
    const { body, note, media } = mkBody(noteText, imgPaths);
    r.querySelector = (sel) => {
      if (sel === ".rr-val") return val;
      if (sel === ".rr-body") return body;
      if (sel === ".rr-custom-note") return note;
      if (sel === ".rr-media") return media;
      if (sel.includes("summary")) return sum;
      return null;
    };
    return { r, body };
  };
  const oldRec = mkRec("e6", "看图", "看图", [], true);
  const newRec = mkRec("e6", "看图", "看图", [imgA], false);
  observed.length = 0;
  const patched = T.patchReplyReceiptInPlace(oldRec.r, newRec.r);
  assert.ok(patched && patched.layoutChanged === true, label + ": patch reports layoutChanged when media added");
  assert.equal(oldRec.r.open, true, label + ": patch preserves open state");
  assert.equal(oldRec.body.children.length, 3, label + ": media inserted between note and cap");
  assert.equal(observed.length, 1, label + ": observeThumbs called for newly patched media while open");
}

runSuite("web/app.js", webAppSrc, webI18nSrc);
runSuite("docs/demo/app.js", demoAppSrc, demoI18nSrc);
console.log("ALL IN-PLACE RECEIPT ATTACHMENT TESTS PASSED");
`
	out, err := runNodeTest(t, root, script)
	if err != nil {
		t.Fatalf("in-place receipt attachment JS test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "ALL IN-PLACE RECEIPT ATTACHMENT TESTS PASSED") {
		t.Fatalf("missing completion marker:\n%s", string(out))
	}
}
