package web

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMobileBottomQuoteReply covers Plan 2 mobile bottom quote-reply UX:
//  1. Narrow viewports (<=760px) route both message reply (.re-btn) and
//     selection quote directly to the lightweight 1-line #re-draft quote bar
//     above #super-input — never inserting a temporary mid-timeline inline box.
//  2. Submitting sends the exact backend-equivalent context (re, quote_text,
//     topic, and in_place when scrolled up), clears #super-input + #re-draft
//     immediately, keeps #super-input focused for steady soft keyboard &
//     rapid back-to-back sending, and locks scroll position with zero jump.
//  3. Canceling via × (with empty draft on mobile) or tapping timeline blank
//     space / swiping timeline vertically naturally blurs #super-input so the
//     keyboard dismisses cleanly without interfering with buttons or selection.
//  4. Desktop viewports (>760px) preserve existing mid-timeline inline comment
//     and inline selection quote behavior untouched; crossing 760px migrates
//     an active inline box cleanly into #re-draft.
func TestMobileBottomQuoteReply(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	appJSPath := filepath.Join(tmpDir, "app.js")
	if err := os.WriteFile(appJSPath, AppJS(), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	appCSSPath := filepath.Join(tmpDir, "app.css")
	if err := os.WriteFile(appCSSPath, AppCSS(), 0o600); err != nil {
		t.Fatalf("write app.css: %v", err)
	}
	htmlPath := filepath.Join("index.html")
	demoJSPath := filepath.Join("..", "docs", "demo", "app.js")
	demoCSSPath := filepath.Join("..", "docs", "demo", "app.css")
	demoHTMLPath := filepath.Join("..", "docs", "demo", "index.html")

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const webJsSrc = fs.readFileSync(process.argv[1], "utf8");
const webCssSrc = fs.readFileSync(process.argv[2], "utf8");
const webHtmlSrc = fs.readFileSync(process.argv[3], "utf8");
const demoJsSrc = fs.readFileSync(process.argv[4], "utf8");
const demoCssSrc = fs.readFileSync(process.argv[5], "utf8");
const demoHtmlSrc = fs.readFileSync(process.argv[6], "utf8");
const i18nSrc = fs.readFileSync(path.join(process.cwd(), "i18n.js"), "utf8");
const cacheSrc = fs.readFileSync(path.join(process.cwd(), "cache.js"), "utf8");

// ─── 1. Static HTML & CSS contracts (web + docs/demo parity) ───
for (const [label, html] of [["web/index.html", webHtmlSrc], ["docs/demo/index.html", demoHtmlSrc]]) {
  assert.ok(
    html.includes('id="re-draft"') && html.includes('data-i18n-aria="collie.unquote"'),
    label + ": #re-draft close button has accessible aria-label binding",
  );
}
for (const [label, css] of [["web/app.css", webCssSrc], ["docs/demo/app.css", demoCssSrc]]) {
  assert.ok(
    css.includes(".re-draft button::after { content: \"\"; position: absolute; inset: -10px; }"),
    label + ": coarse pointer extends .re-draft close target to 44x44",
  );
  assert.ok(
    css.includes(".re-draft .re-who { max-width: 32%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }"),
    label + ": mobile <=760px caps .re-who so .re-t and × never clip",
  );
  assert.ok(
    css.includes(".re-draft .re-topic { max-width: min(8.5em, 34%); }"),
    label + ": mobile <=760px caps .re-topic so .re-t and × never clip",
  );
  const pawIdx = css.indexOf("\n.inplace-receipt .rr-ico {");
  assert.ok(pawIdx >= 0 && css.slice(pawIdx, css.indexOf("}", pawIdx)).includes("fill: var(--ok-muted)"),
    label + ": green brand paw preserved");
}

function createEnv(appSrc, opts = {}) {
  let fakeNow = Date.parse("2026-12-17T12:00:00.000Z");
  let timerSeq = 1, rafSeq = 1, saySeq = 900;
  const timers = new Map();
  let rafQueue = [];
  const docListeners = new Map(), winListeners = new Map();
  const narrowListeners = [];
  const vvListeners = new Map();
  const vv = {
    get width() { return curWidth; },
    height: opts.innerHeight || 844,
    offsetTop: 0,
    scale: 1,
    addEventListener(type, fn) { if (!vvListeners.has(type)) vvListeners.set(type, []); vvListeners.get(type).push(fn); },
    removeEventListener() {},
    _emit(type) { for (const fn of (vvListeners.get(type) || []).slice()) fn(); },
  };
  const fetchLog = [];
  let curWidth = opts.innerWidth || 390;
  let activeSelection = { isCollapsed: true, rangeCount: 0, toString: () => "", removeAllRanges() { this.isCollapsed = true; this.rangeCount = 0; } };
  const baseRowH = 120;

  function escAttr(s) { return String(s || "").replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;").replace(/>/g, "&gt;"); }
  function decodeAttr(s) { return String(s || "").replace(/&quot;/g, '"').replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&amp;/g, "&"); }
  const VOID_TAGS = new Set(["AREA","BASE","BR","COL","EMBED","HR","IMG","INPUT","LINK","META","PARAM","SOURCE","TRACK","WBR"]);

  function makeClassList(el) {
    const set = new Set();
    const sync = () => { el._className = [...set].join(" "); };
    return {
      add: (...cs) => { cs.forEach((c) => { if (c) set.add(c); }); sync(); },
      remove: (...cs) => { cs.forEach((c) => set.delete(c)); sync(); },
      toggle: (c, f) => { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); sync(); return on; },
      contains: (c) => set.has(c),
      _reset: (s) => { set.clear(); String(s || "").split(/\s+/).filter(Boolean).forEach((c) => set.add(c)); sync(); },
      toString: () => [...set].join(" "),
    };
  }
  function matchSimple(el, sel) {
    if (!el || el.nodeType !== 1) return false;
    sel = sel.trim();
    if (!sel) return false;
    const parts = [];
    let cur = "", depth = 0;
    for (let i = 0; i < sel.length; i++) {
      const ch = sel[i];
      if (ch === "(" || ch === "[") depth++;
      else if (ch === ")" || ch === "]") depth--;
      if (ch === ":" && depth === 0 && (sel.startsWith(":not(", i) || sel.startsWith(":scope", i))) {
        if (cur) parts.push(cur);
        cur = ch;
      } else cur += ch;
    }
    if (cur) parts.push(cur);
    let base = parts[0] || "";
    const pseudos = parts.slice(1);
    if (base === ":scope") base = "";
    for (const ps of pseudos) {
      if (ps === ":scope") continue;
      if (ps.startsWith(":not(") && ps.endsWith(")")) {
        const inner = ps.slice(5, -1).split(",").map((x) => x.trim()).filter(Boolean);
        if (inner.some((sub) => matchSimple(el, sub))) return false;
      }
    }
    if (!base) return true;
    const attrs = [];
    base = base.replace(/\[([^\]=]+)(?:=(?:"([^"]*)"|'([^']*)'|([^\]]*)))?\]/g, (_, k, v1, v2, v3) => {
      attrs.push([k.trim(), v1 !== undefined ? v1 : v2 !== undefined ? v2 : v3]);
      return "";
    });
    const tokens = base.match(/^[a-zA-Z0-9_-]+|[#.][a-zA-Z0-9_-]+/g) || [];
    for (const tok of tokens) {
      if (tok[0] === "#") { if (el.id !== tok.slice(1)) return false; }
      else if (tok[0] === ".") { if (!el.classList.contains(tok.slice(1))) return false; }
      else { if (el.tagName !== tok.toUpperCase()) return false; }
    }
    for (const [k, v] of attrs) {
      if (k === "hidden") { if (!el.hidden) return false; continue; }
      if (k === "disabled") { if (!el.disabled) return false; continue; }
      const got = el.getAttribute(k);
      if (got === null) return false;
      if (v !== undefined && got !== v) return false;
    }
    return true;
  }
  function matchSelector(el, sel, scopeEl) {
    for (const branch of sel.split(",")) {
      const b = branch.trim();
      if (!b) continue;
      const steps = [];
      let buf = "", depth = 0, comb = " ";
      const flush = () => { if (buf.trim()) { steps.push({ comb, sel: buf.trim() }); buf = ""; } };
      for (let i = 0; i < b.length; i++) {
        const ch = b[i];
        if (ch === "(" || ch === "[") depth++;
        else if (ch === ")" || ch === "]") depth--;
        if (depth === 0 && ch === ">") { flush(); comb = ">"; }
        else if (depth === 0 && /\s/.test(ch)) { flush(); if (comb !== ">") comb = " "; }
        else buf += ch;
      }
      flush();
      if (!steps.length) continue;
      const check = (node, idx) => {
        const st = steps[idx];
        if (st.sel === ":scope") return node === scopeEl;
        if (!matchSimple(node, st.sel)) return false;
        if (idx === 0) return true;
        if (st.comb === ">") return !!node.parentElement && check(node.parentElement, idx - 1);
        let p = node.parentElement;
        while (p) { if (check(p, idx - 1)) return true; p = p.parentElement; }
        return false;
      };
      if (check(el, steps.length - 1)) return true;
    }
    return false;
  }
  function parseHtmlInto(parent, html) {
    parent.children = [];
    parent._textOnly = "";
    const stack = [parent];
    const re = /<!--[\s\S]*?-->|<\/([a-zA-Z0-9_-]+)\s*>|<([a-zA-Z0-9_-]+)((?:\s+[^<>]*?)?)(\/?)\s*>|([^<]+)/g;
    let m;
    while ((m = re.exec(String(html || "")))) {
      const cur = stack[stack.length - 1];
      if (m[5] !== undefined) {
        if (!m[5]) continue;
        const txt = decodeAttr(m[5]);
        if (cur.children.length === 0 && !cur._textOnly) cur._textOnly = txt;
        else { const tn = makeEl("", "#TEXT"); tn.nodeType = 3; tn._textOnly = txt; cur.appendChild(tn); }
      } else if (m[1]) {
        const closing = m[1].toUpperCase();
        for (let i = stack.length - 1; i >= 1; i--) {
          if (stack[i].tagName === closing) { stack.length = i; break; }
        }
      } else if (m[2]) {
        const tag = m[2].toUpperCase();
        const el = makeEl("", tag);
        const are = /([a-zA-Z0-9_:-]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>]+)))?/g;
        let am;
        while ((am = are.exec(m[3] || ""))) {
          const val = am[2] !== undefined ? decodeAttr(am[2]) : am[3] !== undefined ? decodeAttr(am[3]) : am[4] !== undefined ? decodeAttr(am[4]) : "";
          el.setAttribute(am[1], val);
        }
        cur.appendChild(el);
        if (!m[4] && !VOID_TAGS.has(tag)) stack.push(el);
      }
    }
  }

  let superThread, scroller;
  function rowTopAndHeight(target) {
    if (!superThread) return { top: 0, height: baseRowH };
    const rows = superThread.children || [];
    let row = rows.includes(target) ? target : target.closest?.(".say, .mine, .time-sep, .day-sep");
    let y = 0;
    for (const r of rows) {
      const receipts = r.querySelectorAll ? r.querySelectorAll(".inplace-receipt").length : 0;
      const h = baseRowH + receipts * 26;
      if (r === row) return { top: y, height: h };
      y += h + 16;
    }
    return { top: 0, height: baseRowH };
  }
  function totalThreadHeight() {
    if (!superThread) return 420;
    let y = 0;
    for (const r of superThread.children || []) {
      const receipts = r.querySelectorAll ? r.querySelectorAll(".inplace-receipt").length : 0;
      y += baseRowH + receipts * 26 + 16;
    }
    return Math.max(420, y);
  }

  function makeEl(id = "", tagName = "DIV") {
    const listeners = new Map(), attrs = new Map(), styles = new Map();
    const dataset = new Proxy({}, {
      get: (_, k) => attrs.get("data-" + String(k).replace(/[A-Z]/g, (c) => "-" + c.toLowerCase())),
      set: (_, k, v) => { attrs.set("data-" + String(k).replace(/[A-Z]/g, (c) => "-" + c.toLowerCase()), String(v)); return true; },
      deleteProperty: (_, k) => { attrs.delete("data-" + String(k).replace(/[A-Z]/g, (c) => "-" + c.toLowerCase())); return true; },
    });
    const el = {
      id, tagName, localName: tagName.toLowerCase(), nodeType: 1,
      hidden: false, inert: false, disabled: false, readOnly: false, open: false, tabIndex: 0,
      value: "", _textOnly: "", _className: "", title: "", href: "", type: "",
      children: [], parentElement: null,
      _scrollTop: 0, clientHeight: 420, scrollWidth: 390, clientWidth: 390, offsetHeight: 36, offsetWidth: 360,
      _focusCount: 0, _blurCount: 0,
      dataset,
      style: {
        height: "",
        setProperty: (k, v) => styles.set(k, String(v)),
        getPropertyValue: (k) => styles.get(k) || "",
        removeProperty: (k) => styles.delete(k),
      },
      get scrollTop() { return this._scrollTop; },
      set scrollTop(v) {
        const maxTop = Math.max(0, this.scrollHeight - this.clientHeight);
        this._scrollTop = Math.max(0, Math.min(maxTop, Number(v) || 0));
      },
      get scrollHeight() {
        if (this === scroller || this === superThread) return totalThreadHeight();
        return Math.max(this.clientHeight, (this.children.length || 1) * baseRowH);
      },
      get content() {
        if (this.tagName === "TEMPLATE") return { children: this.children, childNodes: this.children, get firstElementChild() { return this.children[0] || null; } };
        return this._metaContent || "";
      },
      set content(v) { this._metaContent = String(v ?? ""); },
      get isConnected() { let cur = this; while (cur) { if (cur === document.body || cur === document.documentElement) return true; cur = cur.parentElement; } return false; },
      get className() { return this._className; },
      set className(v) { this.classList._reset(v); },
      get firstElementChild() { return this.children.find((c) => c.nodeType === 1) || null; },
      get lastElementChild() { for (let i = this.children.length - 1; i >= 0; i--) if (this.children[i].nodeType === 1) return this.children[i]; return null; },
      get nextElementSibling() {
        if (!this.parentElement) return null;
        const sibs = this.parentElement.children.filter((c) => c.nodeType === 1);
        const idx = sibs.indexOf(this);
        return idx >= 0 && idx + 1 < sibs.length ? sibs[idx + 1] : null;
      },
      appendChild(c) {
        if (!c) return c;
        if (c.tagName === "FRAGMENT") { for (const sub of [...c.children]) this.appendChild(sub); return c; }
        if (c.parentElement) c.parentElement.removeChild(c);
        c.parentElement = this;
        this.children.push(c);
        if (this.tagName === "TEXTAREA" && c.nodeType === 3) this.value = this.textContent;
        return c;
      },
      append(...nodes) { for (const n of nodes) if (n && typeof n === "object") this.appendChild(n); },
      prepend(...nodes) { for (let i = nodes.length - 1; i >= 0; i--) if (nodes[i]) this.insertBefore(nodes[i], this.children[0] || null); },
      insertBefore(c, ref) {
        if (!c) return c;
        if (c.tagName === "FRAGMENT") { for (const sub of [...c.children]) this.insertBefore(sub, ref); return c; }
        if (c.parentElement) c.parentElement.removeChild(c);
        c.parentElement = this;
        const idx = ref ? this.children.indexOf(ref) : -1;
        if (idx >= 0) this.children.splice(idx, 0, c); else this.children.push(c);
        return c;
      },
      removeChild(c) { const i = this.children.indexOf(c); if (i >= 0) { this.children.splice(i, 1); c.parentElement = null; } return c; },
      replaceChild(next, old) {
        const i = this.children.indexOf(old);
        if (i < 0) return old;
        if (next.parentElement) next.parentElement.removeChild(next);
        next.parentElement = this;
        this.children[i] = next;
        old.parentElement = null;
        return old;
      },
      remove() { if (this.parentElement) this.parentElement.removeChild(this); },
      replaceChildren(...ns) { this.children.forEach((c) => { c.parentElement = null; }); this.children = []; ns.forEach((n) => this.appendChild(n)); },
      setAttribute(k, v) {
        const sv = String(v);
        attrs.set(k, sv);
        if (k === "id") this.id = sv;
        else if (k === "class") this.classList._reset(sv);
        else if (k === "hidden") this.hidden = true;
        else if (k === "disabled") this.disabled = true;
        else if (k === "title") this.title = sv;
        else if (k === "href") this.href = sv;
        else if (k === "type") this.type = sv;
        else if (k === "value") this.value = sv;
      },
      getAttribute(k) {
        if (k === "id") return this.id || null;
        if (k === "class") return this._className || null;
        if (k === "hidden") return this.hidden ? "" : null;
        if (k === "disabled") return this.disabled ? "" : null;
        return attrs.has(k) ? attrs.get(k) : null;
      },
      hasAttribute(k) { return this.getAttribute(k) !== null; },
      removeAttribute(k) { attrs.delete(k); if (k === "hidden") this.hidden = false; if (k === "disabled") this.disabled = false; },
      addEventListener(type, fn) { if (!listeners.has(type)) listeners.set(type, []); listeners.get(type).push(fn); },
      removeEventListener(type, fn) { const a = listeners.get(type); if (a) listeners.set(type, a.filter((f) => f !== fn)); },
      dispatchEvent(ev) {
        if (!ev.target) ev.target = this;
        for (const fn of (listeners.get(ev.type) || []).slice()) fn(ev);
        return !ev.defaultPrevented;
      },
      requestSubmit() {
        const ev = { type: "submit", target: this, defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {} };
        return this.dispatchEvent(ev);
      },
      focus() {
        const prev = document.activeElement;
        if (prev && prev !== this) {
          prev._blurCount++;
          fireDoc("focusout", { target: prev, relatedTarget: this });
        }
        this._focusCount++;
        document.activeElement = this;
        fireDoc("focusin", { target: this, relatedTarget: prev });
      },
      blur() {
        if (document.activeElement !== this) return;
        this._blurCount++;
        document.activeElement = document.body;
        fireDoc("focusout", { target: this, relatedTarget: null });
      },
      setSelectionRange() {},
      contains(node) { let cur = node; while (cur) { if (cur === this) return true; cur = cur.parentElement; } return false; },
      matches(sel) { return matchSelector(this, sel, this); },
      closest(sel) { let cur = this; while (cur && cur.nodeType === 1) { if (matchSelector(cur, sel, cur)) return cur; cur = cur.parentElement; } return null; },
      querySelector(sel) { return this.querySelectorAll(sel)[0] || null; },
      querySelectorAll(sel) {
        const out = [];
        const walk = (n) => {
          for (const c of n.children) {
            if (c.nodeType !== 1) continue;
            if (matchSelector(c, sel, this)) out.push(c);
            walk(c);
          }
        };
        walk(this);
        return out;
      },
      getBoundingClientRect() {
        if (this === scroller) return { top: 0, bottom: this.clientHeight, left: 0, right: curWidth, width: curWidth, height: this.clientHeight };
        const g = rowTopAndHeight(this);
        const top = g.top - (scroller ? scroller.scrollTop : 0);
        return { top, bottom: top + g.height, left: 16, right: curWidth - 16, width: curWidth - 32, height: g.height };
      },
      scrollTo(arg) { if (typeof arg === "object" && typeof arg.top === "number") this.scrollTop = arg.top; },
      getAnimations: () => [],
      get textContent() { return this.children.length ? this.children.map((c) => c.textContent).join("") : this._textOnly; },
      set textContent(v) { this.children = []; this._textOnly = String(v ?? ""); if (this.tagName === "TEXTAREA") this.value = this._textOnly; },
      get innerHTML() { return this.children.length ? this.children.map((c) => c.outerHTML).join("") : escAttr(this._textOnly); },
      set innerHTML(v) { parseHtmlInto(this, v); if (this.tagName === "TEXTAREA") this.value = this.textContent; },
      get outerHTML() {
        if (this.nodeType === 3) return escAttr(this._textOnly);
        const tag = this.tagName.toLowerCase();
        const parts = [];
        if (this.id) parts.push('id="' + escAttr(this.id) + '"');
        if (this._className) parts.push('class="' + escAttr(this._className) + '"');
        for (const [k, v] of attrs.entries()) {
          if (k === "id" || k === "class") continue;
          if ((k === "hidden" && !this.hidden) || (k === "disabled" && !this.disabled)) continue;
          parts.push(k + '="' + escAttr(v) + '"');
        }
        const open = "<" + tag + (parts.length ? " " + parts.join(" ") : "") + ">";
        return VOID_TAGS.has(this.tagName) ? open : open + this.innerHTML + "</" + tag + ">";
      },
    };
    el.classList = makeClassList(el);
    return el;
  }

  const byId = new Map();
  const reg = (id, tag = "DIV") => { const e = makeEl(id, tag); byId.set(id, e); return e; };
  const docEl = makeEl("", "HTML");
  const body = makeEl("", "BODY");
  docEl.appendChild(body);
  const app = reg("app", "DIV"); app.className = "app";
  const vCollie = reg("v-collie", "SECTION"); vCollie.className = "view";
  scroller = makeEl("super-scroller", "DIV"); scroller.className = "viewer chatbg";
  superThread = reg("super-thread", "DIV"); superThread.className = "thread";
  scroller.appendChild(superThread);
  vCollie.appendChild(scroller);

  const superComposer = reg("super-composer", "FORM"); superComposer.className = "composer";
  const selQuoteBar = reg("sel-quote-bar", "DIV"); selQuoteBar.className = "sel-quote-bar";
  const selQuoteBarText = reg("sel-quote-bar-text", "SPAN");
  const selQuoteBarBtn = reg("sel-quote-bar-btn", "BUTTON"); selQuoteBarBtn.className = "sqb-act";
  selQuoteBar.appendChild(selQuoteBarText);
  selQuoteBar.appendChild(selQuoteBarBtn);
  const cbox = makeEl("", "DIV"); cbox.className = "cbox";
  const reDraft = reg("re-draft", "DIV"); reDraft.className = "re-draft"; reDraft.hidden = true;
  const reWho = makeEl("", "SPAN"); reWho.className = "re-who"; reWho.textContent = "Collie";
  const reTopic = makeEl("", "SPAN"); reTopic.className = "re-topic"; reTopic.hidden = true;
  const reT = makeEl("", "SPAN"); reT.className = "re-t";
  const reCloseBtn = makeEl("", "BUTTON"); reCloseBtn.type = "button"; reCloseBtn.textContent = "×";
  reDraft.appendChild(reWho); reDraft.appendChild(reTopic); reDraft.appendChild(reT); reDraft.appendChild(reCloseBtn);
  const filesDiv = makeEl("", "DIV"); filesDiv.className = "files"; filesDiv.hidden = true;
  const superInput = reg("super-input", "TEXTAREA");
  const cbar = makeEl("", "DIV"); cbar.className = "cbar";
  const superSend = makeEl("", "BUTTON"); superSend.className = "send"; superSend.type = "submit";
  cbar.appendChild(superSend);
  cbox.appendChild(reDraft); cbox.appendChild(filesDiv); cbox.appendChild(superInput); cbox.appendChild(cbar);
  superComposer.appendChild(selQuoteBar);
  superComposer.appendChild(cbox);
  vCollie.appendChild(superComposer);
  app.appendChild(vCollie);
  body.appendChild(app);

  const selQuotePop = reg("sel-quote-pop", "DIV"); selQuotePop.className = "sel-quote-pop";
  const selQuotePopBtn = reg("sel-quote-btn", "BUTTON"); selQuotePopBtn.className = "sel-quote-btn";
  selQuotePop.appendChild(selQuotePopBtn);
  body.appendChild(selQuotePop);

  const getLazyById = (id) => {
    if (!id) return null;
    if (byId.has(id)) return byId.get(id);
    const found = body.querySelector("#" + id);
    if (found) return found;
    const tag = (id.endsWith("-input")) ? "TEXTAREA" : "DIV";
    const created = reg(id, tag);
    body.appendChild(created);
    return created;
  };
  const document = {
    head: makeEl("head", "HEAD"),
    documentElement: docEl,
    body,
    activeElement: body,
    visibilityState: "visible",
    hidden: false,
    hasFocus: () => true,
    getElementById: (id) => getLazyById(id),
    querySelector: (sel) => {
      if (sel === "#unread-sep") return body.querySelector("#unread-sep");
      if (sel === "#re-draft button") return reCloseBtn;
      if (/^#[a-zA-Z0-9_-]+$/.test(sel)) return getLazyById(sel.slice(1));
      return body.querySelector(sel);
    },
    querySelectorAll: (sel) => body.querySelectorAll(sel),
    createElement: (tag) => makeEl("", String(tag || "DIV").toUpperCase()),
    createTextNode: (t) => { const n = makeEl("", "#TEXT"); n.nodeType = 3; n._textOnly = String(t ?? ""); return n; },
    createDocumentFragment: () => makeEl("", "FRAGMENT"),
    addEventListener: (type, fn) => { if (!docListeners.has(type)) docListeners.set(type, []); docListeners.get(type).push(fn); },
    removeEventListener: (type, fn) => { const a = docListeners.get(type); if (a) docListeners.set(type, a.filter((f) => f !== fn)); },
    getSelection: () => activeSelection,
  };
  function fireDoc(type, ev = {}) {
    const full = {
      type, target: ev.target || body, relatedTarget: ev.relatedTarget !== undefined ? ev.relatedTarget : null,
      defaultPrevented: false, propagationStopped: false,
      preventDefault() { this.defaultPrevented = true; },
      stopPropagation() { this.propagationStopped = true; },
      ...ev,
    };
    for (const fn of (docListeners.get(type) || []).slice()) fn(full);
    return full;
  }
  function clickOn(el, extra = {}) {
    const ev = {
      type: "click", target: el, defaultPrevented: false, propagationStopped: false,
      preventDefault() { this.defaultPrevented = true; },
      stopPropagation() { this.propagationStopped = true; },
      ...extra,
    };
    let cur = el;
    while (cur && !ev.propagationStopped) { cur.dispatchEvent(ev); cur = cur.parentElement; }
    if (!ev.propagationStopped) fireDoc("click", ev);
    return ev;
  }
  function setTimer(fn, ms) {
    const id = timerSeq++;
    timers.set(id, { fn, due: fakeNow + Math.max(0, Number(ms) || 0) });
    return id;
  }
  function clearTimer(id) { timers.delete(id); }
  function advanceTime(ms) {
    fakeNow += ms;
    for (;;) {
      let nextId = null, nextDue = Infinity;
      for (const [id, rec] of timers.entries()) {
        if (rec.due <= fakeNow && rec.due < nextDue) { nextDue = rec.due; nextId = id; }
      }
      if (nextId === null) break;
      const rec = timers.get(nextId);
      timers.delete(nextId);
      rec.fn();
    }
  }
  function flushRAF(max = 20) {
    let n = 0;
    while (rafQueue.length && n++ < max) {
      const batch = rafQueue.splice(0);
      for (const item of batch) if (!item.canceled) item.fn(fakeNow);
    }
  }
  async function flushMicrotasks(n = 20) { for (let i = 0; i < n; i++) await Promise.resolve(); }

  const ctx = {
    console, Math, Date, JSON, RegExp, Error, TypeError, Map, Set, WeakMap, Array, Object, Number, String, Boolean, Promise, URL, URLSearchParams, Intl, Symbol,
    parseInt, parseFloat, isNaN, isFinite, encodeURIComponent, decodeURIComponent,
    document,
    navigator: { userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1", language: "zh-CN", languages: ["zh-CN"], clipboard: {}, maxTouchPoints: 5 },
    location: { href: "http://127.0.0.1:7788/", origin: "http://127.0.0.1:7788", protocol: "http:", host: "127.0.0.1:7788", pathname: "/", search: "", hash: "#/collie" },
    history: { replaceState() {}, pushState() {}, state: null },
    get innerWidth() { return curWidth; },
    innerHeight: opts.innerHeight || 844,
    visualViewport: vv,
    devicePixelRatio: 3,
    performance: { now: () => fakeNow },
    CSS: { escape: (s) => String(s || "").replace(/[^a-zA-Z0-9_-]/g, "\\$&"), supports: () => false },
    localStorage: { _m: new Map([["collie.lang", JSON.stringify("zh")]]), getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }, setItem(k, v) { this._m.set(k, String(v)); }, removeItem(k) { this._m.delete(k); } },
    sessionStorage: { _m: new Map(), getItem(k) { return this._m.has(k) ? this._m.get(k) : null; }, setItem(k, v) { this._m.set(k, String(v)); }, removeItem(k) { this._m.delete(k); } },
    matchMedia: (q) => ({
      get matches() {
        if (q.includes("max-width: 760px")) return curWidth <= 760;
        if (q.includes("pointer: coarse") || q.includes("hover: none")) return curWidth <= 760;
        return false;
      },
      addEventListener(type, fn) { if (q.includes("max-width: 760px") && type === "change") narrowListeners.push(fn); },
      removeEventListener() {},
    }),
    getComputedStyle: () => ({ getPropertyValue: () => "", overflowY: "auto" }),
    getSelection: () => activeSelection,
    requestAnimationFrame: (fn) => { const item = { id: rafSeq++, fn, canceled: false }; rafQueue.push(item); return item.id; },
    cancelAnimationFrame: (id) => { const it = rafQueue.find((x) => x.id === id); if (it) it.canceled = true; },
    setTimeout: setTimer, clearTimeout: clearTimer, setInterval: () => 0, clearInterval: () => {},
    addEventListener: (t, fn) => { if (!winListeners.has(t)) winListeners.set(t, []); winListeners.get(t).push(fn); },
    removeEventListener: () => {},
    dispatchEvent: () => true,
    scrollTo() {},
    Event: class { constructor(t) { this.type = t; } },
    CustomEvent: class { constructor(t, o) { this.type = t; this.detail = o?.detail; } },
    AbortController, HTMLElement: { prototype: {} }, HTMLDialogElement: { prototype: {} },
    fetch: async (url, init = {}) => {
      const bodyObj = init.body && typeof init.body === "string" ? (() => { try { return JSON.parse(init.body); } catch { return init.body; } })() : init.body;
      fetchLog.push({ url: String(url), method: init.method || "GET", body: bodyObj });
      if (String(url).includes("/api/super/say")) {
        const sid = "e" + (saySeq++);
        return { ok: true, status: 200, headers: new Map([["content-type", "application/json"]]), text: async () => JSON.stringify({ ok: true, entry: sid }), json: async () => ({ ok: true, entry: sid }) };
      }
      return { ok: true, status: 200, headers: new Map([["content-type", "application/json"]]), text: async () => JSON.stringify({ ok: true }), json: async () => ({ ok: true }) };
    },
    EventSource: class { addEventListener() {} close() {} },
    ResizeObserver: class { observe() {} disconnect() {} },
    IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
    MutationObserver: class { observe() {} disconnect() {} },
  };
  ctx.window = ctx; ctx.self = ctx; ctx.globalThis = ctx;

  vm.runInNewContext(i18nSrc, ctx, { filename: "i18n.js" });
  vm.runInNewContext(cacheSrc, ctx, { filename: "cache.js" });
  const instrumented = appSrc.replace(/boot\(\);\s*\n\}\)\(\);\s*$/, [
    '  window.__T = {',
    '    applyLiveSuper: (d) => { view = "collie"; $("#v-collie").hidden = false; sup = normSup(d); renderSuper({ force: true }); },',
    '    renderSuper: (o) => renderSuper(o),',
    '    canOpenInlineComment: (e, b) => canOpenInlineComment(e, b),',
    '    canOpenInlineQuoteComment: (e) => canOpenInlineQuoteComment(e),',
    '    openInlineQuoteComment: (e, ex, o) => openInlineQuoteComment(e, ex, o),',
    '    toggleInlineComment: (id, b) => toggleInlineComment(id, b),',
    '    getReplyTo: () => replyTo,',
    '    getOpenInline: () => openInlineDecisionId || "",',
    '  };',
    '})();',
  ].join("\n"));
  vm.runInNewContext(instrumented, ctx, { filename: "app.js" });

  return {
    T: ctx.__T, document, vCollie, scroller, superThread, superComposer, superInput, superSend,
    reDraft, reWho, reTopic, reT, reCloseBtn, selQuoteBar, selQuoteBarBtn,
    setWidth(w) { curWidth = w; narrowListeners.forEach((fn) => fn()); },
    shrinkKeyboard(nextH) {
      vv.height = nextH;
      const compH = 120;
      const headH = 52;
      scroller.clientHeight = Math.max(120, nextH - compH - headH);
      vv._emit("resize");
    },
    setSelection(s) { activeSelection = s; },
    fireDoc, clickOn, flushRAF, advanceTime, flushMicrotasks, fetchLog,
  };
}

function mkFeed() {
  const entries = [];
  for (let i = 1; i <= 10; i++) {
    entries.push({
      id: "e" + i,
      role: i % 2 ? "user" : "collie",
      text: i === 2
        ? "架构评审结论：保留绿爪印与极简无框原味，窄屏回复走底部轻引用条。"
        : (i % 2 ? "历史提问 " + i + " 的关键细节说明" : "历史回答 " + i + " 的完整摘要内容"),
      topic: i <= 4 ? "架构评审" : "常规对话",
      at: new Date(Date.parse("2026-12-17T09:00:00.000Z") + i * 60000).toISOString(),
    });
  }
  return {
    router: { alive: true, status: "idle" },
    last_read_entry_id: "e10",
    entries,
    workers: [],
    pending: [],
    pinned: [],
  };
}

async function runSuite(label, appSrc) {
  // ─── A. Mobile <=760px: reply button -> bottom quote bar -> send clears quote & keeps focus -> consecutive send ───
  {
    const E = createEnv(appSrc, { innerWidth: 390, innerHeight: 844 });
    const feed = mkFeed();
    E.T.applyLiveSuper(feed);
    E.flushRAF();

    // Scroll up above bottom so e2 is in view and off-bottom (!nearBot)
    E.scroller.scrollTop = 120;
    const msg2 = E.superThread.querySelector('.msg.assistant[data-id="e2"]');
    const y2Before = msg2.getBoundingClientRect().top;
    const reBtn2 = msg2.querySelector('.re-btn[data-re="e2"]');
    assert.equal(E.T.canOpenInlineComment(feed.entries[1], reBtn2), false, label + ": <=760px refuses mid-timeline inline comment");

    // Tap Reply on e2 (NO rAF flushed yet -> must focus synchronously for iOS Safari)
    E.clickOn(reBtn2);
    assert.equal(E.T.getOpenInline(), "", label + ": <=760px does not set openInlineDecisionId");
    assert.equal(msg2.querySelector("form.reply-inline"), null, label + ": <=760px inserts no mid-timeline inline box");
    assert.equal(E.vCollie.classList.contains("is-inline-focus"), false, label + ": <=760px never hides bottom composer via .is-inline-focus");
    assert.equal(E.reDraft.hidden, false, label + ": <=760px reveals bottom #re-draft quote bar");
    assert.equal(E.reWho.textContent, "Collie", label + ": #re-draft shows quoted speaker");
    assert.equal(E.reTopic.hidden, false, label + ": #re-draft shows resolved topic badge");
    assert.equal(E.reTopic.textContent, "架构评审", label + ": #re-draft topic matches entry topic");
    assert.ok(E.reT.textContent.includes("架构评审结论"), label + ": #re-draft shows quoted summary");
    assert.equal(E.document.activeElement, E.superInput, label + ": #super-input receives synchronous focus");

    // Type and submit via button (simulate focus landing on .send button right before submit to test focus recovery!)
    E.superInput.value = "按方案 2 落地，保持极简";
    const blursBefore = E.superInput._blurCount;
    E.superSend.focus(); // worst case: synthetic/AT tap moved focus onto button
    E.superComposer.requestSubmit();
    assert.equal(E.document.activeElement, E.superInput, label + ": submit immediately restores & keeps focus on #super-input");
    assert.equal(E.reDraft.hidden, true, label + ": submit immediately hides #re-draft");
    assert.equal(E.T.getReplyTo(), null, label + ": submit immediately clears replyTo");
    assert.equal(E.superInput.value, "", label + ": submit immediately clears #super-input");
    await E.flushMicrotasks(24);
    E.flushRAF();

    const say1 = E.fetchLog.filter((c) => c.url.includes("/api/super/say"))[0];
    assert.ok(say1 && say1.body, label + ": first mobile reply posted /api/super/say");
    assert.equal(say1.body.re, "e2", label + ": payload carries re=e2");
    assert.equal(say1.body.topic, "架构评审", label + ": payload carries topic=架构评审");
    assert.equal(say1.body.in_place, true, label + ": off-bottom mobile reply carries in_place=true");
    assert.equal(say1.body.text, "按方案 2 落地，保持极简", label + ": payload carries exact text");
    assert.equal(E.document.activeElement, E.superInput, label + ": focus stays on #super-input after send settles (steady keyboard)");
    const msg2After = E.superThread.querySelector('.msg.assistant[data-id="e2"]');
    assert.ok(msg2After, label + ": e2 remains mounted after send");
    assert.equal(E.scroller.scrollTop, 120, label + ": off-bottom send keeps scroller scrollTop locked");
    assert.equal(msg2After.getBoundingClientRect().top, y2Before, label + ": off-bottom quoted card stays pixel-pinned (zero screen jump)");
    assert.ok(msg2After.querySelector('.inplace-receipts .inplace-threadlet'), label + ": off-bottom reply lands on card with green-paw rail");

    // Immediately send a second follow-up message without re-focusing (steady keyboard连发)
    const blursBeforeSecond = E.superInput._blurCount;
    E.superInput.value = "顺手再补充第二句";
    E.superComposer.requestSubmit();
    await E.flushMicrotasks(24);
    E.flushRAF();
    const say2 = E.fetchLog.filter((c) => c.url.includes("/api/super/say"))[1];
    assert.ok(say2 && say2.body, label + ": second consecutive message sent");
    assert.equal(say2.body.re, "", label + ": second message carries no stale quote");
    assert.equal(say2.body.text, "顺手再补充第二句");
    assert.equal(E.document.activeElement, E.superInput, label + ": #super-input still focused after consecutive send");
    assert.equal(E.superInput._blurCount, blursBeforeSecond, label + ": zero blur events across consecutive send");
    assert.ok(blursBefore >= 0);

    // Tap timeline blank area naturally blurs #super-input (dismisses soft keyboard)
    const blankRow = E.superThread.querySelector('.msg.assistant[data-id="e2"]');
    E.clickOn(blankRow);
    assert.notEqual(E.document.activeElement, E.superInput, label + ": tapping non-interactive timeline area blurs #super-input");

    // Re-focus via .re-btn, then test vertical swipe (>14px) naturally blurs #super-input
    E.clickOn(E.superThread.querySelector('.msg.assistant[data-id="e2"] .re-btn[data-re="e2"]'));
    assert.equal(E.document.activeElement, E.superInput, label + ": re-tapping .re-btn re-focuses #super-input");
    // Tiny touch jitter (<14px) must NOT blur
    E.scroller.dispatchEvent({ type: "touchstart", touches: [{ clientX: 180, clientY: 300 }] });
    E.scroller.dispatchEvent({ type: "touchmove", touches: [{ clientX: 182, clientY: 308 }] });
    assert.equal(E.document.activeElement, E.superInput, label + ": small touch jitter (<14px) keeps keyboard open");
    // Active vertical swipe (>=14px) blurs
    E.scroller.dispatchEvent({ type: "touchmove", touches: [{ clientX: 182, clientY: 340 }] });
    E.scroller.dispatchEvent({ type: "touchend", changedTouches: [{ clientX: 182, clientY: 340 }] });
    assert.notEqual(E.document.activeElement, E.superInput, label + ": active vertical timeline swipe blurs #super-input");
  }

  // ─── B. Mobile <=760px: selection quote (Collie + User) & cancel × behavior ───
  {
    const E = createEnv(appSrc, { innerWidth: 390, innerHeight: 844 });
    const feed = mkFeed();
    E.T.applyLiveSuper(feed);
    E.flushRAF();

    assert.equal(E.T.canOpenInlineQuoteComment(feed.entries[1]), false, label + ": <=760px refuses mid-timeline inline quote on Collie entry");
    assert.equal(E.T.canOpenInlineQuoteComment(feed.entries[0]), false, label + ": <=760px refuses mid-timeline inline quote on user entry");
    assert.equal(E.T.openInlineQuoteComment(feed.entries[1], "保留绿爪印与极简无框原味"), false, label + ": openInlineQuoteComment returns false on <=760px");

    // Trigger selection quote via #sel-quote-bar-btn on historical user entry e1
    const msg1 = E.superThread.querySelector('.msg.user[data-id="e1"]');
    const span1 = E.document.createElement("span");
    msg1.appendChild(span1);
    E.setSelection({
      isCollapsed: false, rangeCount: 1, toString: () => "关键细节说明",
      getRangeAt: () => ({ commonAncestorContainer: span1, startContainer: span1, endContainer: span1, getBoundingClientRect: () => ({ top: 100, bottom: 120, left: 40, right: 200, width: 160, height: 20 }) }),
      removeAllRanges() { this.isCollapsed = true; this.rangeCount = 0; },
    });
    E.fireDoc("selectionchange");
    E.advanceTime(120);
    assert.equal(E.selQuoteBar.classList.contains("is-open"), true, label + ": selection opens touch #sel-quote-bar");
    E.selQuoteBarBtn.dispatchEvent({ type: "touchstart", touches: [{ clientX: 300, clientY: 700 }], preventDefault() {}, stopPropagation() {} });
    E.selQuoteBarBtn.dispatchEvent({ type: "touchend", changedTouches: [{ clientX: 300, clientY: 700 }], preventDefault() {}, stopPropagation() {} });
    assert.equal(E.T.getOpenInline(), "", label + ": mobile selection quote never mounts inline box");
    assert.equal(E.reDraft.hidden, false, label + ": mobile selection quote opens bottom #re-draft");
    assert.equal(E.reDraft.classList.contains("is-excerpt"), true, label + ": #re-draft marks .is-excerpt");
    assert.equal(E.reWho.textContent, "你", label + ": user message quote shows 你");
    assert.equal(E.reT.textContent, "“关键细节说明”", label + ": #re-draft renders excerpt text");
    assert.equal(E.document.activeElement, E.superInput, label + ": selection quote focuses #super-input");

    // Submit excerpt quote -> verifies re + quote_text + topic payload parity
    E.superInput.value = "针对这一段回复一下";
    E.superComposer.requestSubmit();
    await E.flushMicrotasks(24);
    E.flushRAF();
    const sayQ = E.fetchLog.filter((c) => c.url.includes("/api/super/say"))[0];
    assert.ok(sayQ && sayQ.body, label + ": selection quote submitted");
    assert.equal(sayQ.body.re, "e1", label + ": excerpt payload carries re=e1");
    assert.equal(sayQ.body.quote_text, "关键细节说明", label + ": excerpt payload carries quote_text");
    assert.equal(sayQ.body.topic, "架构评审", label + ": excerpt payload carries topic");
    assert.equal(E.reDraft.hidden, true, label + ": #re-draft hides after excerpt send");
    assert.equal(E.document.activeElement, E.superInput, label + ": #super-input remains focused after excerpt send");

    // Cancel × with empty draft clears quote AND naturally blurs #super-input on mobile
    E.clickOn(E.superThread.querySelector('.msg.assistant[data-id="e2"] .re-btn[data-re="e2"]'));
    assert.equal(E.reDraft.hidden, false);
    assert.equal(E.document.activeElement, E.superInput);
    E.clickOn(E.reCloseBtn);
    assert.equal(E.reDraft.hidden, true, label + ": clicking × hides #re-draft");
    assert.equal(E.T.getReplyTo(), null, label + ": clicking × clears replyTo");
    assert.notEqual(E.document.activeElement, E.superInput, label + ": clicking × with empty draft blurs #super-input on mobile");

    // Cancel × with non-empty draft clears quote while preserving typed draft
    E.clickOn(E.superThread.querySelector('.msg.assistant[data-id="e2"] .re-btn[data-re="e2"]'));
    E.superInput.value = "保留未发送文字";
    E.clickOn(E.reCloseBtn);
    assert.equal(E.reDraft.hidden, true, label + ": clicking × hides #re-draft with draft");
    assert.equal(E.T.getReplyTo(), null, label + ": clicking × clears replyTo with draft");
    assert.equal(E.superInput.value, "保留未发送文字", label + ": clicking × preserves typed draft");
  }

  // ─── C. Desktop >760px: preserves mid-timeline inline comment & inline quote + resize migration ───
  {
    const E = createEnv(appSrc, { innerWidth: 1440, innerHeight: 900 });
    const feed = mkFeed();
    E.T.applyLiveSuper(feed);
    E.flushRAF();

    const msg2 = E.superThread.querySelector('.msg.assistant[data-id="e2"]');
    const reBtn2 = msg2.querySelector('.re-btn[data-re="e2"]');
    assert.equal(E.T.canOpenInlineComment(feed.entries[1], reBtn2), true, label + ": >760px allows mid-timeline inline comment");
    E.clickOn(reBtn2);
    E.flushRAF();
    assert.equal(E.T.getOpenInline(), "e2", label + ": >760px opens inline comment on e2");
    const msg2Open = E.superThread.querySelector('.msg.assistant[data-id="e2"]');
    assert.ok(msg2Open.querySelector('form.reply-inline.is-comment[data-inline-box="e2"]'), label + ": >760px mounts inline comment form");
    assert.equal(E.reDraft.hidden, true, label + ": >760px does not hijack bottom #re-draft");

    // Desktop inline quote comment still works
    assert.equal(E.T.openInlineQuoteComment(feed.entries[1], "保留绿爪印与极简无框原味"), true, label + ": >760px opens inline quote comment");
    E.flushRAF();
    const msg2Quote = E.superThread.querySelector('.msg.assistant[data-id="e2"]');
    const ta2 = msg2Quote.querySelector('textarea[data-inline-input="e2"]');
    assert.ok(ta2, label + ": >760px inline quote textarea mounted");
    ta2.value = "跨断点保留草稿";
    E.fireDoc("input", { target: ta2 });

    // Resizing from 1440 -> 390 migrates active inline quote + draft cleanly to bottom #re-draft
    E.setWidth(390);
    E.flushRAF();
    assert.equal(E.T.getOpenInline(), "", label + ": resize <=760px clears openInlineDecisionId");
    assert.equal(E.vCollie.classList.contains("is-inline-focus"), false, label + ": resize <=760px clears .is-inline-focus");
    assert.equal(E.reDraft.hidden, false, label + ": resize <=760px migrates quote into bottom #re-draft");
    assert.equal(E.T.getReplyTo()?.entry, "e2", label + ": migrated replyTo targets e2");
    assert.equal(E.T.getReplyTo()?.excerpt, true, label + ": migrated replyTo preserves excerpt flag");
    assert.equal(E.T.getReplyTo()?.text, "保留绿爪印与极简无框原味", label + ": migrated replyTo preserves excerpt text");
    assert.equal(E.superInput.value, "跨断点保留草稿", label + ": migrated inline draft lands in #super-input");
  }

  // ─── D. Mobile <=760px: soft keyboard shrinking visualViewport scrolls lower-half reply target above composer/keyboard ───
  {
    const E = createEnv(appSrc, { innerWidth: 390, innerHeight: 844 });
    const feed = mkFeed();
    E.T.applyLiveSuper(feed);
    E.flushRAF();

    // Scroll to top so e6 sits in the lower half of the 844px viewport (y = 600..720)
    E.scroller.scrollTop = 0;
    const msg6 = E.superThread.querySelector('.msg.assistant[data-id="e6"]');
    const reBtn6 = msg6.querySelector('.re-btn[data-re="e6"]');
    assert.ok(msg6.getBoundingClientRect().bottom > 500, label + ": e6 starts in lower half before keyboard opens");

    // Tap comment on e6 -> opens bottom #re-draft and focuses #super-input
    E.clickOn(reBtn6);
    assert.equal(E.reDraft.hidden, false, label + ": tapping e6 reply reveals #re-draft");
    assert.equal(E.document.activeElement, E.superInput, label + ": #super-input focused");

    // Soft keyboard rises by 320px (visualViewport 844 -> 524px)
    E.shrinkKeyboard(524);
    E.flushRAF();
    E.advanceTime(360);
    E.flushRAF();

    const srAfter = E.scroller.getBoundingClientRect();
    const crAfter = E.superThread.querySelector('.msg.assistant[data-id="e6"]').getBoundingClientRect();
    assert.ok(E.scroller.scrollTop > 0, label + ": keyboard shrink scrolls scroller down to keep e6 visible");
    assert.ok(crAfter.bottom <= srAfter.bottom - 14, label + ": commented e6 bottom (" + crAfter.bottom + ") sits strictly above shrunk scroller bottom (" + srAfter.bottom + ")");
    assert.ok(crAfter.top >= srAfter.top, label + ": commented e6 top remains in viewport");
  }
}

(async () => {
  await runSuite("web/app.js", webJsSrc);
  await runSuite("docs/demo/app.js", demoJsSrc);
  console.log("ALL_MOBILE_BOTTOM_QUOTE_REPLY_TESTS_OK");
  process.exit(0);
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`

	out, err := runNodeScript(t, "", script, appJSPath, appCSSPath, htmlPath, demoJSPath, demoCSSPath, demoHTMLPath)
	if err != nil {
		t.Fatalf("mobile bottom quote reply test failed: %v\n%s", err, string(out))
	}
	t.Log(string(out))
}
