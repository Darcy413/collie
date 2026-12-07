package web

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShareCardEmbeddedAndDemoSynced(t *testing.T) {
	t.Parallel()

	for _, rel := range []string{"share-card.js", "share-card.css"} {
		embedded, err := fs.ReadFile(FS, rel)
		if err != nil {
			t.Fatalf("web.FS missing %s: %v", rel, err)
		}
		if len(embedded) < 1024 {
			t.Fatalf("embedded web/%s unexpectedly small (%d bytes)", rel, len(embedded))
		}
		demoPath := filepath.Join("..", "docs", "demo", rel)
		demoBytes, err := os.ReadFile(demoPath)
		if err != nil {
			t.Fatalf("read %s: %v (run `sh scripts/demo.sh`)", demoPath, err)
		}
		if !bytes.Equal(embedded, demoBytes) {
			t.Fatalf("docs/demo/%s is out of sync with web/%s; run `sh scripts/demo.sh`", rel, rel)
		}
	}

	if out, err := runNodeCheck(t, "", "share-card.js"); err != nil {
		t.Fatalf("node --check web/share-card.js failed: %v\n%s", err, string(out))
	}

	htmlBytes, err := fs.ReadFile(FS, "index.html")
	if err != nil {
		t.Fatalf("read served index.html: %v", err)
	}
	html := string(htmlBytes)
	for _, needle := range []string{
		`href="/share-card.css?v=`,
		`src="/share-card.js?v=`,
		`id="share-card-modal"`,
		`closedby="any"`,
	} {
		if !strings.Contains(html, needle) {
			t.Fatalf("served index.html missing %q", needle)
		}
	}
	if strings.Index(html, `href="/share-card.css`) >= strings.Index(html, `href="/custom.css"`) {
		t.Fatalf("index.html must mount /share-card.css before /custom.css")
	}
	if strings.Index(html, `src="/share-card.js`) >= strings.Index(html, `src="/app.js`) {
		t.Fatalf("index.html must mount /share-card.js before /app.js")
	}
}

func TestShareCardCoreRenderingRedactionAndSafariPipeline(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}

	// Strictly follows Node v22 assert/strict anti-OOM rules:
	// - scalar & boolean assertions only (never pass fake DOM trees to assert)
	// - parentNode / parentElement defined non-enumerable
	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const appSrc = fs.readFileSync(process.argv[1], "utf8");
const shareSrc = fs.readFileSync(path.join(process.cwd(), "share-card.js"), "utf8");
const shareCss = fs.readFileSync(path.join(process.cwd(), "share-card.css"), "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const htmlSrc = fs.readFileSync(path.join(process.cwd(), "index.html"), "utf8");

// ─── 1. Brand footer copy & CSS static contracts ───
assert.equal(i18nSrc.includes('"share.brandTitle": "Collie · 你的个人 Super Agent"'), true, "ZH brand title matches Super Agent positioning");
assert.equal(i18nSrc.includes('"share.brandSub": "开源 · 本地优先"'), true, "ZH brand subtitle matches");
assert.equal(i18nSrc.includes('"share.brandTitle": "Collie · Your Personal Super Agent"'), true, "EN brand title matches Super Agent positioning");
assert.equal(i18nSrc.includes('"share.brandSub": "Open-source · Local-first"'), true, "EN brand subtitle matches");
assert.equal(shareSrc.includes("多代理协同工作台") || i18nSrc.includes("多代理协同工作台"), false, "retired footer phrasing must not appear");
assert.equal(shareCss.includes("contain: style;") && shareCss.includes("transform: none;"), true, "dialog.sc-sheet uses iPad-safe contain:style + transform:none");
assert.equal(htmlSrc.includes('<dialog id="share-card-modal" class="sc-sheet" closedby="any"'), true, "dialog uses standalone .sc-sheet without slide-in .sheet class");

// ─── 2. Load i18n + share-card.js in clean sandbox with recording Canvas 2D mock ───
function createShareEnv({ lang = "zh", theme = "light", coat = "border-collie", secureContext = true, clipboardMode = "ok", iosStandalone = false } = {}) {
  const toasts = [];
  const downloads = [];
  const revokedUrls = [];
  const clipboardCalls = [];
  const canvasDrawLogs = [];
  const docElListeners = new Map();
  let urlSeq = 1;
  let blobCallbacks = [];
  let pendingBlobAsync = false;

  function makeClassList(el) {
    const set = new Set();
    const sync = () => { el._className = [...set].join(" "); };
    return {
      _setFromString(s) { set.clear(); for (const c of String(s || "").trim().split(/\s+/)) if (c) set.add(c); sync(); },
      add: (...cs) => { for (const c of cs) if (c) set.add(c); sync(); },
      remove: (...cs) => { for (const c of cs) if (c) set.delete(c); sync(); },
      toggle: (c, f) => { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); sync(); return on; },
      contains: (c) => set.has(c),
      toString: () => [...set].join(" "),
    };
  }

  function makeNode(tag = "DIV", id = "") {
    const attrs = new Map();
    const listeners = new Map();
    const el = {
      tagName: tag.toUpperCase(),
      id,
      children: [],
      dataset: {},
      style: {},
      hidden: false,
      disabled: false,
      checked: false,
      open: false,
      src: "",
      href: "",
      download: "",
      _text: "",
      _html: "",
      _className: "",
      get className() { return this._className; },
      set className(v) { this.classList._setFromString(v); },
      get textContent() { return this._text; },
      set textContent(v) { this._text = String(v ?? ""); },
      get innerHTML() { return this._html; },
      set innerHTML(v) { this._html = String(v ?? ""); },
      setAttribute(k, v) {
        const val = String(v ?? "");
        attrs.set(k, val);
        if (k === "id") this.id = val;
        if (k === "class") this.classList._setFromString(val);
        if (k.startsWith("data-")) {
          const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
          this.dataset[camel] = val;
        }
      },
      getAttribute(k) { return attrs.has(k) ? attrs.get(k) : null; },
      removeAttribute(k) { attrs.delete(k); if (k === "src") this.src = ""; },
      hasAttribute(k) { return attrs.has(k); },
      addEventListener(type, fn) {
        if (!listeners.has(type)) listeners.set(type, []);
        listeners.get(type).push(fn);
      },
      dispatchEvent(ev) {
        for (const fn of listeners.get(ev.type) || []) fn(ev);
        if (ev.bubbles && this.parentNode && typeof this.parentNode.dispatchEvent === "function") {
          this.parentNode.dispatchEvent(ev);
        }
      },
      appendChild(child) {
        if (child && typeof child === "object") {
          Object.defineProperty(child, "parentNode", { value: this, configurable: true, enumerable: false, writable: true });
          Object.defineProperty(child, "parentElement", { value: this, configurable: true, enumerable: false, writable: true });
          this.children.push(child);
        }
        return child;
      },
      remove() {},
      click() {
        if (this.tagName === "A") downloads.push({ href: this.href, download: this.download });
        this.dispatchEvent({ type: "click", target: this, bubbles: true, preventDefault() {} });
      },
      showModal() { this.open = true; },
      close() {
        if (!this.open) return;
        this.open = false;
        this.dispatchEvent({ type: "close", target: this });
      },
      closest(sel) {
        if (sel === "[data-sc-ctx]" && this.dataset.scCtx) return this;
        if (sel === "[data-sc-pick]" && this.dataset.scPick) return this;
        if (sel === "#sc-live-card [data-rid]" && this.dataset.rid) return this;
        return null;
      },
      getBoundingClientRect() { return { top: 0, left: 0, width: 800, height: 600 }; },
      querySelector(sel) { return queryOne(this, sel); },
      querySelectorAll(sel) { return queryAll(this, sel); },
    };
    Object.defineProperty(el, "parentNode", { value: null, configurable: true, enumerable: false, writable: true });
    Object.defineProperty(el, "parentElement", { value: null, configurable: true, enumerable: false, writable: true });
    el.classList = makeClassList(el);
    return el;
  }

  function matchSel(el, sel) {
    if (!el || !sel) return false;
    if (sel.startsWith("#")) return el.id === sel.slice(1);
    if (sel === "[data-sc-ctx]") return Boolean(el.dataset?.scCtx);
    const attrM = sel.match(/^\[data-sc-ctx="([^"]+)"\]$/);
    if (attrM) return el.dataset?.scCtx === attrM[1];
    return false;
  }
  function queryAll(root, sel, out = []) {
    for (const ch of root.children || []) {
      if (matchSel(ch, sel)) out.push(ch);
      queryAll(ch, sel, out);
    }
    return out;
  }
  function queryOne(root, sel) {
    const arr = queryAll(root, sel);
    return arr.length ? arr[0] : null;
  }

  // Build lightweight modal DOM tree
  const modal = makeNode("DIALOG", "share-card-modal");
  const ids = [
    "sc-theme-pill", "sc-modal-close", "sc-multi-box", "sc-multi-hint", "sc-multi-list",
    "sc-opt-eyebrow", "sc-opt-hide-user", "sc-opt-sanitize", "sc-opt-stamp",
    "sc-redact-counter", "sc-redact-reset", "sc-stage-tip-text",
    "sc-live-card", "sc-png-view", "sc-png-notice", "sc-png-img", "sc-png-meta",
    "sc-preview-toggle", "sc-copy-btn", "sc-download-btn",
  ];
  const byId = new Map([["share-card-modal", modal]]);
  for (const id of ids) {
    const tag = id.startsWith("sc-opt-") ? "INPUT" : (id === "sc-png-img" ? "IMG" : "DIV");
    const n = makeNode(tag, id);
    modal.appendChild(n);
    byId.set(id, n);
  }
  for (const mode of ["with-q", "reply-only", "multi"]) {
    const b = makeNode("BUTTON", "");
    b.setAttribute("data-sc-ctx", mode);
    modal.appendChild(b);
  }

  function makeCanvas() {
    const ops = { texts: [], rects: 0, lines: 0, clips: 0, scales: [], fillStyles: [] };
    canvasDrawLogs.push(ops);
    const ctx2d = {
      font: "",
      fillStyle: "",
      strokeStyle: "",
      lineWidth: 1,
      lineCap: "butt",
      lineJoin: "miter",
      globalAlpha: 1,
      textAlign: "left",
      textBaseline: "alphabetic",
      shadowColor: "",
      shadowBlur: 0,
      shadowOffsetY: 0,
      save() {},
      restore() {},
      translate() {},
      scale(sx, sy) { ops.scales.push([sx, sy]); },
      beginPath() {},
      closePath() {},
      moveTo() {},
      lineTo() { ops.lines++; },
      arcTo() {},
      arc() {},
      clip() { ops.clips++; },
      setLineDash() {},
      fill() { ops.fillStyles.push(this.fillStyle); },
      stroke() {},
      fillRect() { ops.rects++; ops.fillStyles.push(this.fillStyle); },
      fillText(str) { ops.texts.push(String(str)); },
      measureText(str) {
        let w = 0;
        for (const ch of String(str || "")) w += /[\u2e80-\uffff]/.test(ch) ? 13 : 7.2;
        return { width: w };
      },
    };
    return {
      width: 0,
      height: 0,
      _ops: ops,
      getContext(kind) { return kind === "2d" ? ctx2d : null; },
      toBlob(cb, mime) {
        const blob = { size: 48 * 1024, type: mime || "image/png" };
        if (pendingBlobAsync) {
          blobCallbacks.push(() => cb(blob));
        } else {
          Promise.resolve().then(() => cb(blob));
        }
      },
    };
  }

  const docEl = {
    lang: lang === "en" ? "en" : "zh-CN",
    dataset: { theme, coat, font: "sans" },
    setAttribute(k, v) { if (k === "lang") this.lang = String(v); },
    getAttribute(k) { return k === "lang" ? this.lang : null; },
  };
  const body = makeNode("BODY", "");
  body.appendChild(modal);

  class FakeClipboardItem {
    constructor(data) {
      this.types = Object.keys(data);
      this.data = data;
    }
  }

  const clipboardObj = clipboardMode === "unsupported" ? undefined : {
    write(items) {
      clipboardCalls.push({
        syncBeforeBlobResolve: blobCallbacks.length > 0,
        hasPngType: Array.isArray(items) && items.length === 1 && items[0].types.includes("image/png"),
        hasPromiseValue: Boolean(items?.[0]?.data?.["image/png"] && typeof items[0].data["image/png"].then === "function"),
      });
      if (clipboardMode === "reject") return Promise.reject(new Error("NotAllowedError"));
      return Promise.resolve();
    },
  };

  const ctx = {
    Math, Number, String, Boolean, Object, Array, Set, Map, Uint8Array, Promise, Date, RegExp, Error,
    TextEncoder,
    setTimeout: (fn) => { fn(); return 1; },
    clearTimeout: () => {},
    isSecureContext: secureContext,
    ClipboardItem: clipboardMode === "unsupported" ? undefined : FakeClipboardItem,
    navigator: {
      language: lang === "en" ? "en-US" : "zh-CN",
      languages: [lang === "en" ? "en-US" : "zh-CN"],
      userAgent: iosStandalone ? "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)" : "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0)",
      platform: iosStandalone ? "iPhone" : "MacIntel",
      maxTouchPoints: iosStandalone ? 5 : 0,
      standalone: iosStandalone,
      clipboard: clipboardObj,
    },
    URL: {
      createObjectURL() { return "blob:share-" + (urlSeq++); },
      revokeObjectURL(u) { revokedUrls.push(u); },
    },
    matchMedia: (q) => ({
      matches: q.includes("prefers-color-scheme: dark")
        ? (docEl.dataset.theme === "dark")
        : (q.includes("display-mode: standalone") ? iosStandalone : false),
      addEventListener() {},
    }),
    localStorage: {
      getItem: (k) => (k === "collie.lang" ? JSON.stringify(lang) : null),
      setItem() {},
    },
    addEventListener(type, fn) {
      if (!docElListeners.has(type)) docElListeners.set(type, []);
      docElListeners.get(type).push(fn);
    },
    dispatchEvent(ev) {
      for (const fn of docElListeners.get(ev.type) || []) fn(ev);
    },
    document: {
      documentElement: docEl,
      body,
      querySelector(sel) {
        if (sel === "#share-card-modal") return modal;
        return queryOne(body, sel);
      },
      querySelectorAll(sel) { return queryAll(body, sel); },
      createElement(tag) {
        if (String(tag).toLowerCase() === "canvas") return makeCanvas();
        return makeNode(tag);
      },
    },
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;

  vm.runInNewContext(i18nSrc, ctx, { filename: "web/i18n.js" });
  vm.runInNewContext(shareSrc, ctx, { filename: "web/share-card.js" });

  return {
    ctx,
    api: ctx.window.__collieShareCard,
    i18n: ctx.window.CollieI18n,
    modal,
    byId,
    docEl,
    toasts,
    downloads,
    revokedUrls,
    clipboardCalls,
    canvasDrawLogs,
    setPendingBlobAsync(v) { pendingBlobAsync = v; },
    flushBlobCallbacks() {
      const list = blobCallbacks.slice();
      blobCallbacks = [];
      for (const fn of list) fn();
    },
  };
}

// ─── 3. ISO/IEC 18004 QR Code independent round-trip decoder verification ───
{
  const env = createShareEnv();
  const { buildQrMatrix, qrToSvg, REPO_URL } = env.api._test;
  const mat = buildQrMatrix(REPO_URL);
  const N = mat.length;
  assert.equal(N, 29, "https://github.com/lihuanyu0w0/collie (37 bytes) encodes as QR Version 3-L (29x29)");

  // Verify 3 finder patterns (7x7 outer ring, 5x5 white ring, 3x3 dark core)
  for (const [r0, c0] of [[0, 0], [0, N - 7], [N - 7, 0]]) {
    for (let r = 0; r < 7; r++) {
      for (let c = 0; c < 7; c++) {
        const want = (r === 0 || r === 6 || c === 0 || c === 6 || (r >= 2 && r <= 4 && c >= 2 && c <= 4)) ? 1 : 0;
        assert.equal(mat[r0 + r][c0 + c], want, "finder module mismatch at (" + (r0 + r) + "," + (c0 + c) + ")");
      }
    }
  }
  // Verify Version 3 alignment pattern at (22, 22)
  for (let dr = -2; dr <= 2; dr++) {
    for (let dc = -2; dc <= 2; dc++) {
      const want = Math.max(Math.abs(dr), Math.abs(dc)) === 1 ? 0 : 1;
      assert.equal(mat[22 + dr][22 + dc], want, "alignment module mismatch");
    }
  }
  // Verify timing patterns & dark module (4*3+9, 8) = (21, 8)
  for (let i = 8; i < N - 8; i++) {
    assert.equal(mat[6][i], i % 2 === 0 ? 1 : 0, "horizontal timing pattern");
    assert.equal(mat[i][6], i % 2 === 0 ? 1 : 0, "vertical timing pattern");
  }
  assert.equal(mat[21][8], 1, "dark module must be 1");

  // Read both copies of 15-bit format info and verify BCH(15,5) syndrome === 0
  const c1Bits = [
    mat[8][0], mat[8][1], mat[8][2], mat[8][3], mat[8][4], mat[8][5],
    mat[8][7], mat[8][8], mat[7][8],
    mat[5][8], mat[4][8], mat[3][8], mat[2][8], mat[1][8], mat[0][8],
  ];
  const c2Bits = [
    mat[N - 1][8], mat[N - 2][8], mat[N - 3][8], mat[N - 4][8], mat[N - 5][8], mat[N - 6][8], mat[N - 7][8],
    mat[8][N - 8], mat[8][N - 7], mat[8][N - 6], mat[8][N - 5], mat[8][N - 4], mat[8][N - 3], mat[8][N - 2], mat[8][N - 1],
  ];
  let fmt1 = 0, fmt2 = 0;
  for (let i = 0; i < 15; i++) { fmt1 = (fmt1 << 1) | c1Bits[i]; fmt2 = (fmt2 << 1) | c2Bits[i]; }
  assert.equal(fmt1, fmt2, "format info copy 1 and copy 2 must match");
  const unmaskedFmt = fmt1 ^ 0x5412;
  let bch = unmaskedFmt;
  for (let b = 14; b >= 10; b--) if ((bch >> b) & 1) bch ^= (0x537 << (b - 10));
  assert.equal(bch, 0, "format info BCH(15,5) syndrome must be 0");
  const ecLevel = (unmaskedFmt >> 13) & 3;
  const maskId = (unmaskedFmt >> 10) & 7;
  assert.equal(ecLevel, 1, "EC level must be L (01)");

  // Reconstruct reserved mask, unmask data+EC stream, check RS syndromes, and decode UTF-8 payload!
  const isRes = (r, c) => {
    if (r <= 8 && c <= 8) return true;
    if (r <= 8 && c >= N - 8) return true;
    if (r >= N - 8 && c <= 8) return true;
    if (r === 6 || c === 6) return true;
    if (r >= 20 && r <= 24 && c >= 20 && c <= 24) return true;
    return false;
  };
  const maskPred = (m, r, c) => [
    (r + c) % 2 === 0,
    r % 2 === 0,
    c % 3 === 0,
    (r + c) % 3 === 0,
    (Math.floor(r / 2) + Math.floor(c / 3)) % 2 === 0,
    ((r * c) % 2) + ((r * c) % 3) === 0,
    (((r * c) % 2) + ((r * c) % 3)) % 2 === 0,
    (((r + c) % 2) + ((r * c) % 3)) % 2 === 0,
  ][m];

  const streamBits = [];
  let dir = -1;
  for (let col = N - 1; col > 0; col -= 2) {
    if (col === 6) col--;
    for (let step = 0; step < N; step++) {
      const r = dir === -1 ? (N - 1 - step) : step;
      for (let d = 0; d < 2; d++) {
        const c = col - d;
        if (isRes(r, c)) continue;
        const bit = mat[r][c] ^ (maskPred(maskId, r, c) ? 1 : 0);
        streamBits.push(bit);
      }
    }
    dir = -dir;
  }
  const cw = [];
  for (let i = 0; i + 8 <= streamBits.length && cw.length < 70; i += 8) {
    let b = 0;
    for (let k = 0; k < 8; k++) b = (b << 1) | streamBits[i + k];
    cw.push(b);
  }
  assert.equal(cw.length, 70, "Version 3-L has 70 total codewords (55 data + 15 EC)");

  // Verify all 15 Reed-Solomon syndromes === 0 over GF(256)
  const exp = new Uint8Array(512), log = new Uint8Array(256);
  for (let i = 0, x = 1; i < 255; i++) { exp[i] = x; log[x] = i; x <<= 1; if (x & 0x100) x ^= 0x11d; }
  for (let i = 255; i < 512; i++) exp[i] = exp[i - 255];
  const mul = (a, b) => (a === 0 || b === 0 ? 0 : exp[log[a] + log[b]]);
  for (let root = 0; root < 15; root++) {
    let syn = 0;
    for (let i = 0; i < cw.length; i++) syn = mul(syn, exp[root]) ^ cw[i];
    assert.equal(syn, 0, "RS syndrome at alpha^" + root + " must be 0");
  }

  // Decode Byte mode payload back to string
  const mode = (cw[0] >> 4) & 0xf;
  const byteLen = ((cw[0] & 0xf) << 4) | ((cw[1] >> 4) & 0xf);
  assert.equal(mode, 4, "Byte mode indicator (0100)");
  assert.equal(byteLen, REPO_URL.length, "decoded payload length matches REPO_URL");
  const decodedBytes = [];
  for (let i = 0; i < byteLen; i++) {
    decodedBytes.push(((cw[1 + i] & 0xf) << 4) | ((cw[2 + i] >> 4) & 0xf));
  }
  assert.equal(Buffer.from(decodedBytes).toString("utf8"), REPO_URL, "QR code decodes identically back to REPO_URL");
  const svgStr = qrToSvg(REPO_URL);
  assert.equal(svgStr.includes('viewBox="0 33 33"') || svgStr.includes('viewBox="0 0 33 33"'), true, "qrToSvg includes 2-module quiet zone");
}

// ─── 4. Rich Markdown AST, Context Modes (with-q / reply-only / multi), Redaction & Auto-Sanitize ───
{
  const env = createShareEnv({ lang: "zh", theme: "light", coat: "shiba" });
  const { parseMessageBlocks, resolveContextBundle, buildRenderModel, buildDomCardHtml, renderShareCanvas } = env.api._test;

  const BT = "\x60";
  const FENCE = BT + BT + BT;
  const sampleReplyText = [
    "## 排查结论",
    "已完成采样定位：根因在 " + BT + "src/orders/repo.go:142" + BT + "，访问 " + BT + "10.0.0.42:8080" + BT + " 使用密钥 " + BT + "sk-testsecret1234567890" + BT + "。",
    "",
    FENCE + "metrics",
    "P99 耗时 | 42 ms | +99% 提速",
    "扫描行数 | 240 | -98% 降低",
    FENCE,
    "",
    FENCE + "steps",
    "[x] 定位退化 | 捕获全表扫描",
    "[~] 在线建索 | CONCURRENTLY 执行中",
    "[!] 告警复查 | 已消除",
    "[ ] 清理旧索引",
    FENCE,
    "",
    FENCE + "sql",
    "CREATE INDEX CONCURRENTLY idx_orders ON public.orders (tenant_id);",
    "SET API_TOKEN=xyz987654321;",
    FENCE,
    "",
    "| 指标 | 变更前 | 变更后 |",
    "| --- | --- | --- |",
    "| P99 | 4820ms | 42ms |",
    "",
    "> 建议观察 24 小时后清理旧索引，联系人 alex@example.com。",
    "",
    "- 保持主库零锁表",
    "- 回滚分支 " + BT + "feat/secret-branch" + BT + " 已验证",
  ].join("\n");

  const entries = [
    { id: "e1", role: "user", at: "2026-12-07T06:26:00.000Z", text: "Attached files:\n- /Users/alex/private/secret.env\n\n帮忙查下 " + BT + "src/orders/repo.go:142" + BT + " 慢 SQL 根因" },
    { id: "e2", role: "collie", at: "2026-12-07T06:27:00.000Z", re: { entry: "e1" }, text: sampleReplyText },
    { id: "e3", role: "user", at: "2026-12-07T06:28:00.000Z", re: { entry: "e2" }, text: "写入 TPS 会不会明显下降？" },
    { id: "e4", role: "collie", at: "2026-12-07T06:29:00.000Z", re: { entry: "e3" }, text: "写入开销增加不到 2.4%，无需额外限流。" },
  ];

  // Parse blocks check
  const blocks = parseMessageBlocks(entries[1], "me2");
  const types = blocks.map((b) => b.type);
  assert.equal(types.includes("heading"), true, "parses heading");
  assert.equal(types.includes("paragraph"), true, "parses paragraph");
  assert.equal(types.includes("metrics"), true, "parses Collie metrics block");
  assert.equal(types.includes("steps"), true, "parses Collie steps block");
  assert.equal(types.includes("code"), true, "parses fenced code block");
  assert.equal(types.includes("table"), true, "parses GFM pipe table");
  assert.equal(types.includes("quote"), true, "parses blockquote");
  assert.equal(types.includes("list"), true, "parses bullet list");

  const userBlocks = parseMessageBlocks(entries[0], "me1");
  assert.equal(userBlocks.some((b) => b.type === "attach" && b.count === 1), true, "strips attachment header into clean attach chip");

  // Context resolution checks
  const bundle = resolveContextBundle({
    target: entries[1],
    entries,
    thread: { title: "排查订单慢查询", list: entries },
    assistantName: "Collie",
    userLabel: "我",
  });
  assert.equal(bundle.withQIds.join(","), "e1,e2", "with-q pairs preceding question with reply");
  assert.equal(bundle.replyOnlyIds.join(","), "e2", "reply-only isolates clicked reply");
  assert.equal(bundle.defaultMultiIds.join(","), "e1,e2,e3,e4", "multi defaults to full 4-msg conversation");

  // Clicking share on user message pairs its reply in with-q
  const userBundle = resolveContextBundle({ target: entries[0], entries, thread: { list: entries } });
  assert.equal(userBundle.withQIds.join(","), "e1,e2", "user message with-q pairs following Collie reply");

  // TRUE PIXEL REDACTION + AUTO-SANITIZATION verification on Canvas 2D
  const headingBlock = blocks.find((b) => b.type === "heading");
  const codeBlock = blocks.find((b) => b.type === "code");
  const redactedSet = new Set(["topic", headingBlock.rid, codeBlock.lines[0].rid]);

  const model = buildRenderModel(bundle, {
    contextMode: "multi",
    multiSelectedIds: new Set(["e1", "e2", "e3", "e4"]),
    showEyebrow: true,
    hideUser: false,
    sanitize: true,
    showStamp: true,
    redactedIds: redactedSet,
  });

  const domHtml = buildDomCardHtml(model);
  assert.equal(domHtml.includes("Collie · 你的个人 Super Agent"), true, "DOM colophon renders ZH Super Agent title");
  assert.equal(domHtml.includes("开源 · 本地优先"), true, "DOM colophon renders ZH subtitle");
  assert.equal(domHtml.includes("is-redacted"), true, "DOM marks redacted blocks");

  env.canvasDrawLogs.length = 0;
  const rendered = renderShareCanvas(model);
  assert.equal(rendered.scale, 2, "normal card renders at 2x Retina");
  assert.equal(rendered.width > 1200 && rendered.height > 800, true, "2x canvas dimensions are crisp Retina");

  const paintLog = env.canvasDrawLogs[env.canvasDrawLogs.length - 1];
  const allCanvasText = paintLog.texts.join("\n");

  // Redacted blocks MUST NEVER appear in Canvas fillText calls!
  assert.equal(allCanvasText.includes("排查订单慢查询"), false, "redacted topic never drawn to canvas");
  assert.equal(allCanvasText.includes("排查结论"), false, "redacted heading never drawn to canvas");
  assert.equal(allCanvasText.includes("CREATE INDEX CONCURRENTLY"), false, "redacted code line never drawn to canvas");
  assert.equal(allCanvasText.includes("REDACTED · 已隐私打码"), true, "redacted blocks render explicit REDACTED stamp");
  assert.equal(paintLog.clips >= 3, true, "redacted blocks clip diagonal hatch strokes");

  // Auto-sanitized secrets MUST NEVER appear in DOM OR Canvas fillText!
  for (const secret of [
    "sk-testsecret1234567890",
    "10.0.0.42:8080",
    "alex@example.com",
    "src/orders/repo.go:142",
    "public.orders",
    "feat/secret-branch",
    "API_TOKEN=xyz987654321",
    "/Users/alex/private/secret.env",
  ]) {
    assert.equal(domHtml.includes(secret), false, "auto-sanitize masks " + secret + " in DOM");
    assert.equal(allCanvasText.includes(secret), false, "auto-sanitize masks " + secret + " on Canvas 2D");
  }

  // Brand colophon text rendered on Canvas 2D
  assert.equal(allCanvasText.includes("Collie · 你的个人 Super Agent"), true, "Canvas renders ZH brand title");
  assert.equal(allCanvasText.includes("开源 · 本地优先"), true, "Canvas renders ZH brand subtitle");
  assert.equal(allCanvasText.includes("github.com/lihuanyu0w0/collie"), true, "Canvas renders open-source repo URL");

  // Toggle showStamp = false removes footer completely
  const noStampModel = buildRenderModel(bundle, {
    contextMode: "reply-only",
    showEyebrow: false,
    hideUser: true,
    sanitize: false,
    showStamp: false,
    redactedIds: new Set(),
  });
  env.canvasDrawLogs.length = 0;
  renderShareCanvas(noStampModel);
  const noStampText = env.canvasDrawLogs[env.canvasDrawLogs.length - 1].texts.join("\n");
  assert.equal(noStampText.includes("github.com/lihuanyu0w0/collie"), false, "showStamp=false omits brand colophon on Canvas");
}

// ─── 5. All 6 Official Coats × Light / Dark (12 Themes) + English Brand Footer + Safari Max Area Clamp ───
{
  const env = createShareEnv({ lang: "en", theme: "dark", coat: "husky" });
  const { PALETTE_PRESETS, resolvePalette, resolveContextBundle, buildRenderModel, renderShareCanvas } = env.api._test;
  const coats = ["border-collie", "shiba", "husky", "russian-blue", "ragdoll", "black-cat"];
  const seenCardBgs = new Set();

  for (const coat of coats) {
    for (const theme of ["light", "dark"]) {
      env.docEl.dataset.coat = coat;
      env.docEl.dataset.theme = theme;
      const pal = resolvePalette();
      assert.equal(pal.coat, coat, "resolvePalette tracks coat " + coat);
      assert.equal(pal.theme, theme, "resolvePalette tracks theme " + theme);
      assert.equal(pal.cardBg, PALETTE_PRESETS[coat][theme].cardBg, "cardBg matches preset for " + coat + "/" + theme);
      assert.equal(pal.accent, PALETTE_PRESETS[coat][theme].accent, "accent matches preset for " + coat + "/" + theme);
      seenCardBgs.add(pal.cardBg);
    }
  }
  assert.equal(seenCardBgs.size, 12, "all 12 coat x theme presets have distinct calibrated paper surfaces");

  // EN brand footer on Canvas
  const enEntry = { id: "en1", role: "collie", at: "2026-12-07T08:00:00.000Z", text: "All checks passed cleanly." };
  const enBundle = resolveContextBundle({ target: enEntry, entries: [enEntry] });
  const enModel = buildRenderModel(enBundle, {
    contextMode: "reply-only", showEyebrow: true, hideUser: false, sanitize: false, showStamp: true, redactedIds: new Set(),
  });
  env.canvasDrawLogs.length = 0;
  renderShareCanvas(enModel);
  const enCanvasText = env.canvasDrawLogs[env.canvasDrawLogs.length - 1].texts.join("\n");
  assert.equal(enCanvasText.includes("Collie · Your Personal Super Agent"), true, "Canvas renders EN brand title");
  assert.equal(enCanvasText.includes("Open-source · Local-first"), true, "Canvas renders EN brand subtitle");

  // Safari max-canvas-area clamp safety for very tall multi-message cards
  const hugeEntries = [];
  for (let i = 0; i < 8; i++) {
    hugeEntries.push({
      id: "h" + i,
      role: i % 2 === 0 ? "user" : "collie",
      at: "2026-12-07T08:00:00.000Z",
      text: Array.from({ length: 28 }, (_, k) => "Long line #" + k + " with enough prose content to wrap across multiple lines on the card canvas.").join("\n\n"),
    });
  }
  const hugeBundle = resolveContextBundle({ target: hugeEntries[1], entries: hugeEntries, thread: { list: hugeEntries } });
  const hugeModel = buildRenderModel(hugeBundle, {
    contextMode: "multi",
    multiSelectedIds: new Set(hugeEntries.map((e) => e.id)),
    showEyebrow: true, hideUser: false, sanitize: false, showStamp: true, redactedIds: new Set(),
  });
  const hugeRes = renderShareCanvas(hugeModel);
  assert.equal(hugeRes.width * hugeRes.height <= 16000000, true, "Safari canvas pixel area clamp stays <= 16M px");
  assert.equal(hugeRes.scale < 2, true, "scale smoothly steps down when card is extremely tall");
}

// ─── 6. Safari-Safe Synchronous ClipboardItem & Fallback Preview + Download Flows ───
(async () => {
  // 6a. Safari sync ClipboardItem with unresolved Promise<Blob>
  {
    const env = createShareEnv({ lang: "zh", clipboardMode: "ok", secureContext: true });
    const entry = { id: "c1", role: "collie", at: "2026-12-07T09:00:00.000Z", text: "测试剪贴板同步管线" };
    env.api.init({
      getContext: () => ({ target: entry, entries: [entry], assistantName: "Collie" }),
      toast: (msg, tone) => env.toasts.push({ msg, tone }),
    });
    assert.equal(env.api.open("c1"), true, "open() returns true and opens modal");
    assert.equal(env.modal.open, true, "modal.open is true");

    // Standalone single message disables with-q and multi
    const withQBtn = env.modal.querySelector('[data-sc-ctx="with-q"]');
    const multiBtn = env.modal.querySelector('[data-sc-ctx="multi"]');
    assert.equal(withQBtn.disabled, true, "standalone message disables with-q");
    assert.equal(multiBtn.disabled, true, "standalone message disables multi");

    env.setPendingBlobAsync(true);
    const ok = env.api.copyImage();
    assert.equal(ok, true, "copyImage() returns true on supported clipboard");
    assert.equal(env.clipboardCalls.length, 1, "clipboard.write called once");
    assert.equal(env.clipboardCalls[0].syncBeforeBlobResolve, true, "Safari requirement: clipboard.write invoked synchronously BEFORE toBlob resolves");
    assert.equal(env.clipboardCalls[0].hasPngType && env.clipboardCalls[0].hasPromiseValue, true, "ClipboardItem wraps image/png Promise<Blob>");
    env.flushBlobCallbacks();
    await Promise.resolve();
    await Promise.resolve();
    assert.equal(env.toasts.some((t) => t.msg.includes("已复制")), true, "success toast displayed after clipboard write resolves");
  }

  // 6b. Non-HTTPS / clipboard rejection gracefully degrades to PNG preview view
  {
    const env = createShareEnv({ lang: "zh", clipboardMode: "reject", secureContext: true });
    const entry = { id: "c2", role: "collie", at: "2026-12-07T09:00:00.000Z", text: "测试降级预览" };
    env.api.init({
      getContext: () => ({ target: entry, entries: [entry] }),
      toast: (msg, tone) => env.toasts.push({ msg, tone }),
    });
    env.api.open("c2");
    env.api.copyImage();
    await new Promise((r) => setTimeout(r, 10));
    assert.equal(env.byId.get("sc-png-view").hidden, false, "rejected clipboard opens PNG preview fallback view");
    assert.equal(env.byId.get("sc-png-img").src.startsWith("blob:share-"), true, "fallback PNG <img> gets real blob URL");
    assert.equal(env.byId.get("sc-png-notice").hidden, false, "fallback notice explaining long-press/download is shown");
    assert.equal(env.toasts.some((t) => t.tone === "attn"), true, "fallback triggers attn toast");

    // Closing modal releases blob URL cleanly
    env.api.close();
    assert.equal(env.revokedUrls.length >= 1, true, "closing modal revokes blob ObjectURL");
  }

  // 6c. Desktop download & iOS standalone preview fallback
  {
    const desk = createShareEnv({ lang: "zh", iosStandalone: false });
    const entry = { id: "d1", role: "collie", at: "2026-12-07T09:00:00.000Z", text: "桌面下载" };
    desk.api.init({
      getContext: () => ({ target: entry, entries: [entry] }),
      toast: (msg, tone) => desk.toasts.push({ msg, tone }),
    });
    desk.api.open("d1");
    desk.api.downloadImage();
    await new Promise((r) => setTimeout(r, 10));
    assert.equal(desk.downloads.length, 1, "desktop triggers <a download> click");
    assert.equal(/^collie-share-\d{8}-\d{4}-border-collie-light\.png$/.test(desk.downloads[0].download), true, "download filename includes timestamp, coat, and theme");

    const ios = createShareEnv({ lang: "zh", iosStandalone: true });
    ios.api.init({
      getContext: () => ({ target: entry, entries: [entry] }),
      toast: (msg, tone) => ios.toasts.push({ msg, tone }),
    });
    ios.api.open("d1");
    ios.api.downloadImage();
    await new Promise((r) => setTimeout(r, 10));
    assert.equal(ios.byId.get("sc-png-view").hidden, false, "iOS standalone opens long-pressable PNG preview");
    assert.equal(ios.byId.get("sc-png-notice").textContent.includes("长按"), true, "iOS standalone displays long-press save hint");
  }

  // 6d. Interactive click-to-redact, reset, multi-select guard, and live lang/theme sync
  {
    const env = createShareEnv({ lang: "zh", theme: "light", coat: "border-collie" });
    const entries = [
      { id: "m1", role: "user", at: "2026-12-07T09:00:00.000Z", text: "第一轮提问" },
      { id: "m2", role: "collie", at: "2026-12-07T09:01:00.000Z", re: { entry: "m1" }, text: "第一轮回复正文" },
      { id: "m3", role: "user", at: "2026-12-07T09:02:00.000Z", re: { entry: "m2" }, text: "第二轮追问" },
    ];
    env.api.init({
      getContext: () => ({ target: entries[1], entries, thread: { title: "交互测试", list: entries }, assistantName: "Collie" }),
      toast: (msg, tone) => env.toasts.push({ msg, tone }),
    });
    assert.equal(env.api.open("m2"), true, "opens modal on multi-turn thread");
    assert.equal(env.api._test.state.contextMode, "with-q", "defaults to with-q when paired prompt exists");

    // Click to redact a paragraph block, then click reset
    const fakeBlock = { dataset: { rid: "mm2-b0" }, closest(sel) { return sel === "#sc-live-card [data-rid]" ? this : null; } };
    env.modal.dispatchEvent({ type: "click", target: fakeBlock });
    assert.equal(env.api._test.state.redactedIds.has("mm2-b0"), true, "clicking [data-rid] adds block to redactedIds");
    assert.equal(env.byId.get("sc-redact-reset").disabled, false, "reset button enables after redaction");
    assert.equal(env.byId.get("sc-live-card").innerHTML.includes("is-redacted"), true, "live card updates with is-redacted class");

    env.byId.get("sc-redact-reset").click();
    assert.equal(env.api._test.state.redactedIds.size, 0, "reset button clears all manual redactions");
    assert.equal(env.byId.get("sc-redact-reset").disabled, true, "reset button disables again when empty");

    // Switch to multi mode and verify cannot uncheck last remaining message
    const multiBtn = env.modal.querySelector('[data-sc-ctx="multi"]');
    multiBtn.click();
    assert.equal(env.api._test.state.contextMode, "multi", "clicking multi switches contextMode");
    assert.equal(env.byId.get("sc-multi-box").hidden, false, "multi checklist becomes visible");
    assert.equal(env.api._test.state.multiSelectedIds.size, 3, "multi selects all 3 turns by default");

    const mkPick = (id, checked) => ({
      checked,
      dataset: { scPick: id },
      closest(sel) { return sel === "[data-sc-pick]" ? this : null; },
    });
    env.modal.dispatchEvent({ type: "change", target: mkPick("m1", false) });
    env.modal.dispatchEvent({ type: "change", target: mkPick("m3", false) });
    assert.equal(env.api._test.state.multiSelectedIds.size, 1, "unchecking 2 of 3 leaves 1 message selected");
    const lastPick = mkPick("m2", false);
    env.modal.dispatchEvent({ type: "change", target: lastPick });
    assert.equal(env.api._test.state.multiSelectedIds.size, 1, "refuses to uncheck the final remaining message");
    assert.equal(lastPick.checked, true, "restores checkbox to checked when trying to empty selection");

    // Live theme + coat switch & language switch
    env.docEl.dataset.coat = "ragdoll";
    env.docEl.dataset.theme = "dark";
    env.ctx.dispatchEvent({ type: "collie:theme" });
    assert.equal(env.byId.get("sc-theme-pill").textContent.includes("布偶") && env.byId.get("sc-theme-pill").textContent.includes("深色"), true, "theme event updates coat/theme badge");

    env.i18n.setLang("en", { persist: false, notify: false });
    env.api.onLangChange();
    assert.equal(env.byId.get("sc-theme-pill").textContent.includes("Ragdoll") && env.byId.get("sc-theme-pill").textContent.includes("Dark"), true, "onLangChange updates badge to English");
    assert.equal(env.byId.get("sc-live-card").innerHTML.includes("Collie · Your Personal Super Agent"), true, "onLangChange switches card footer to English");
  }

  // ─── 7. Verify app.js entry wiring (msgActs, mineActs, patchCollieActsInPlace, thread drawer, boot bridge) ───
  assert.equal(appSrc.includes("const ICON_SHARE ="), true, "app.js defines monochrome ICON_SHARE");
  assert.equal(appSrc.includes('class="share-btn" data-share="'), true, "msgActs/mineActs render restrained .share-btn");
  assert.equal(appSrc.includes("window.__collieShareCard?.open?.("), true, "click delegate dispatches [data-share] to __collieShareCard.open");
  assert.equal(appSrc.includes("window.__collieShareCard?.init?.({ getContext: resolveShareCardContext, toast })"), true, "boot initializes __collieShareCard bridge");
  assert.equal(appSrc.includes("window.__collieShareCard?.onLangChange?.()"), true, "language switch notifies __collieShareCard");
  assert.equal(appSrc.includes('.share-btn[data-share]'), true, "in-place action bar patchers sync .share-btn i18n labels");
  assert.equal(appSrc.includes('class="td-act" data-share="'), true, "thread drawer exposes restrained share action");

  // ─── 7b. Regression guard: paintedFromCache early init & resolveShareCardContext symbol resolution in assembled app.js ───
  {
    // SWR cache-paint path must wire __collieShareCard.init before /api/super completes
    const cacheStart = appSrc.indexOf("let paintedFromCache = false;");
    const cacheEnd = appSrc.indexOf("paintedFromCache = true;", cacheStart);
    assert.equal(cacheStart >= 0 && cacheEnd > cacheStart, true, "app.js contains SWR paintedFromCache boot block");
    const cacheBlock = appSrc.slice(cacheStart, cacheEnd);
    assert.equal(
      cacheBlock.includes("window.__collieShareCard?.init?.({ getContext: resolveShareCardContext, toast })"),
      true,
      "paintedFromCache path initializes __collieShareCard before /api/super completes"
    );

    // Extract full resolveShareCardContext(...) function source from assembled app.js
    const sigIdx = appSrc.indexOf("function resolveShareCardContext(");
    assert.equal(sigIdx >= 0, true, "assembled app.js defines resolveShareCardContext");
    const bodyOpen = appSrc.indexOf("{", sigIdx);
    assert.equal(bodyOpen > sigIdx, true, "resolveShareCardContext has opening brace");
    let depth = 0;
    let bodyClose = -1;
    let quote = "";
    for (let i = bodyOpen; i < appSrc.length; i++) {
      const ch = appSrc[i];
      if (quote) {
        if (ch === "\\") { i++; continue; }
        if (ch === quote) quote = "";
        continue;
      }
      if (ch === '"' || ch === "'" || ch === "\x60") { quote = ch; continue; }
      if (ch === "{") depth++;
      else if (ch === "}") {
        depth--;
        if (depth === 0) { bodyClose = i; break; }
      }
    }
    assert.equal(bodyClose > bodyOpen, true, "resolveShareCardContext has balanced closing brace");
    const fnSrc = appSrc.slice(sigIdx, bodyClose + 1);
    const fnBody = appSrc.slice(bodyOpen + 1, bodyClose);

    assert.equal(fnBody.includes("assistantDisplayName"), false, "resolveShareCardContext must not call non-existent assistantDisplayName");
    assert.equal(fnBody.includes("identityDisplayName()"), true, "resolveShareCardContext uses identityDisplayName()");
    assert.equal(fnBody.includes("allKnownEntries()"), true, "resolveShareCardContext reads allKnownEntries() to preserve thread-drawer history context");
    assert.equal(fnBody.includes("chatEntries()"), false, "resolveShareCardContext does not rely on viewport-only chatEntries()");

    const isDefinedInApp = (name) => {
      const escName = name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
      const fnDeclRe = new RegExp("\\b(?:async\\s+)?function\\s+" + escName + "\\s*\\(");
      const varDeclRe = new RegExp("\\b(?:const|let|var)\\s+" + escName + "\\s*=");
      return fnDeclRe.test(appSrc) || varDeclRe.test(appSrc);
    };

    const requiredHelpers = [
      "allKnownEntries",
      "findChatEntryById",
      "isHiddenSuperEntry",
      "computeReplyThreads",
      "entryKey",
      "threadTitleFromText",
      "threadEntryPlainText",
      "identityDisplayName",
      "tx",
    ];
    for (const helper of requiredHelpers) {
      assert.equal(fnBody.includes(helper + "("), true, "resolveShareCardContext references " + helper + "()");
      assert.equal(isDefinedInApp(helper), true, "assembled app.js defines " + helper + " referenced by resolveShareCardContext");
    }

    // Catch any future bare callee inside resolveShareCardContext that lacks a definition in assembled app.js
    const strippedBody = fnBody
      .replace(/\/\*[\s\S]*?\*\//g, " ")
      .replace(/\/\/[^\n]*/g, " ")
      .replace(/(["'\x60])(?:\\.|(?!\1)[^\\\n])*\1/g, '""');
    const jsBuiltinsAndKeywords = new Set([
      "if", "for", "while", "switch", "catch", "return", "function", "typeof",
      "String", "Number", "Boolean", "Array", "Object", "Map", "Set", "Math", "Date", "JSON", "RegExp", "Error", "Promise",
      "parseInt", "parseFloat", "isNaN", "isFinite", "encodeURIComponent", "decodeURIComponent",
    ]);
    const calleeRe = /(?:^|[^.\w$])([A-Za-z_$][\w$]*)\s*\(/g;
    let m;
    while ((m = calleeRe.exec(strippedBody)) !== null) {
      const callee = m[1];
      if (jsBuiltinsAndKeywords.has(callee)) continue;
      assert.equal(isDefinedInApp(callee), true, "bare callee " + callee + "() inside resolveShareCardContext must be defined in assembled app.js");
    }

    // Smoke-execute extracted resolveShareCardContext with a tdEntries-only historical thread
    const tdHistory = [
      { id: "td-1", role: "user", at: "2026-12-07T01:00:00.000Z", text: "历史话题抽屉里的原始提问" },
      { id: "td-2", role: "collie", at: "2026-12-07T01:01:00.000Z", re: { entry: "td-1" }, text: "仅存在于 tdEntries 的历史回复" },
    ];
    const resolvedCtx = vm.runInNewContext(
      fnSrc + "; resolveShareCardContext('td-2');",
      {
        String,
        allKnownEntries: () => tdHistory,
        findChatEntryById: (id) => tdHistory.find((x) => x.id === id) || null,
        isHiddenSuperEntry: () => false,
        computeReplyThreads: (list) => ({
          allMsgToRoot: new Map(list.map((e) => [e.id, "td-1"])),
          allThreads: new Map([["td-1", { title: "历史抽屉话题", list }]]),
        }),
        entryKey: (e) => e.id,
        threadTitleFromText: (s, fb) => s || fb,
        threadEntryPlainText: (e) => e.text || "",
        identityDisplayName: () => "Buddy",
        tx: (_k, zh) => zh,
      }
    );
    assert.equal(resolvedCtx !== null, true, "resolveShareCardContext resolves tdEntries-only entry");
    assert.equal(resolvedCtx.target.id, "td-2", "resolved target matches clicked entry");
    assert.equal(resolvedCtx.entries.length, 2, "resolved entries include paired history from allKnownEntries()");
    assert.equal(resolvedCtx.thread?.title, "历史抽屉话题", "resolved thread preserves drawer thread context");
    assert.equal(resolvedCtx.assistantName, "Buddy", "resolved assistantName comes from identityDisplayName()");

    // Verify share-card modal opens cleanly with the resolved context
    const tdEnv = createShareEnv({ lang: "zh" });
    tdEnv.api.init({ getContext: () => resolvedCtx, toast: () => {} });
    assert.equal(tdEnv.api.open("td-2"), true, "share-card opens cleanly with resolveShareCardContext output");
    assert.equal(tdEnv.api._test.state.contextMode, "with-q", "tdEntries-only reply preserves with-q paired question mode");
  }

  // ─── 8. Public-repo hygiene: zero external CDN links or unexpected URLs in share card assets ───
  const urlsInJs = shareSrc.match(/https?:\/\/[^\s"'\x60)]+/g) || [];
  assert.equal(urlsInJs.every((u) => u === "https://github.com/lihuanyu0w0/collie"), true, "share-card.js references only the public open-source GitHub repo URL");
  const urlsInCss = shareCss.match(/https?:\/\/[^\s"'\x60)]+/g) || [];
  assert.equal(urlsInCss.length, 0, "share-card.css contains zero external URLs / CDNs");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`

	if out, err := runNodeScript(t, "", script, appJSPath); err != nil {
		t.Fatalf("share card unit tests failed: %v\n%s", err, string(out))
	}
}
