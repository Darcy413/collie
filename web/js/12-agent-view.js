  // ───────────────────────────── one agent: header
  function renderHead() {
    const v = find(current);
    if (!v) {
      if (view === "pane" && current) {
        clearDetailLive();
        const th = $("#thread");
        if (th?._msgs?.length && typeof th._redraw === "function" && (th._lastLiveWorking || !th._isEnded)) {
          th._redraw();
        }
      }
      return;
    }
    markSeen(v);
    const curW = findWorkerForPane(current, v);
    const isKnown = isKnownAgentPane(current, v, curW);
    const dispKind = v.kind || curW?.kind || "";
    const wLabel = agentLabelOf(v) || (isKnown ? workerLabelOf(curW) : "");
    const hasAlias = !!(isKnown && v.name && v.name !== ROUTER && wLabel && wLabel !== v.name);
    $("#d-name").textContent = v.name === ROUTER ? tx("detail.collieTerm", "Collie 的终端") : isKnown ? (wLabel || title(v)) : v.workspace_label || base(tilde(v.cwd));
    $("#d-name").title = isKnown && v.name && v.name !== ROUTER
      ? (hasAlias ? `${wLabel} (${v.name})` : tx("detail.workerNamePrefix", "名字：{name}", { name: v.name }))
      : "";
    const wid = $("#d-worker-id");
    if (wid) {
      wid.hidden = !hasAlias;
      wid.textContent = hasAlias ? v.name : "";
      wid.title = hasAlias ? tx("detail.rawNameTitle", "底层名称：{name}", { name: v.name }) : "";
    }
    const dKindEl = $("#d-kind");
    if (dKindEl) {
      if (isKnown && dispKind) {
        const kb = renderEngineModelBadge({ kind: dispKind, allowCatalogDefault: false, className: "eng-meta-sm" });
        dKindEl.classList.add("is-eng-badge");
        dKindEl.innerHTML = kb.html;
        dKindEl.title = kb.tip || engineDisplayName(dispKind);
        dKindEl.hidden = false;
      } else {
        dKindEl.classList.remove("is-eng-badge");
        dKindEl.textContent = "";
        dKindEl.title = "";
        dKindEl.hidden = true;
      }
    }
    const role = (isWorker(v.name) || isActiveWorker(curW)) ? tx("side.byCollie", "Collie 派出") : "";
    $("#d-worker").hidden = !role;
    $("#d-worker").textContent = role;
    const st = $("#d-status");
    const stVal = (isKnown && !v.is_agent) ? resolveEffectiveWorkerStatus(curW, v) : effectiveAgentStatus(v);
    const stErr = (stVal === "error" || stVal === "retrying") ? effectiveAgentLastError(v, curW) : "";
    const stRetries = (stVal === "error" || stVal === "retrying") ? effectiveAgentRetryCount(v, curW) : 0;
    const stText = stVal === "blocked" ? blockedWorkerLabel(v) : formatWorkerRetryStatusLabel(stVal, stRetries, true);
    st.className = "status " + stVal;
    st.title = stErr ? `${stText}：${stErr}` : "";
    st.innerHTML = `<span class="dot ${esc(stVal)}" aria-hidden="true"></span>${esc(stText)}`;
    if (view === "pane" && (curW?.ended || stVal === "gone" || stVal === "stopped" || stVal === "failed" || (!v.is_agent && !isKnown))) {
      clearDetailLive();
      const th = $("#thread");
      if (th?._msgs?.length && typeof th._redraw === "function" && (th._lastLiveWorking || !th._isEnded)) {
        th._redraw();
      }
    }
    const ms = state.machines || [];
    const home = ms.find((m) => m.id === (v.machine || ""))?.home;
    const cwd = home && (v.cwd || "").startsWith(home) ? "~" + v.cwd.slice(home.length) : tilde(v.cwd);
    $("#d-cwd").textContent = (ms.length > 1 ? machineName(v.machine) + " · " : "") + cwd;
    const dh = $("#d-handoff");
    if (dh) dh.hidden = !(v.is_agent && !isCollieOwned(v) && v.name !== ROUTER && stVal !== "gone");
    renderWorkerModel(v);
    if (view === "pane" && $("#viewer").dataset.mode && $("#viewer").dataset.mode !== curMode()) { closeStream(); resetChat(); resetScreen(); openStream(); }
    if (view === "pane" && curMode() === "chat") syncStartupTask($("#thread"), curW?.task);
    $("#input").placeholder = v.name === ROUTER ? tx("detail.inputRouterPh", "直接在 Collie 的终端里输入…") : isKnown ? tx("detail.inputKindPh", "给 {kind} 发消息…", { kind: KIND_LABEL[dispKind] || dispKind }) : tx("detail.inputShellPh", "输入命令…");
    syncQuotaContext();
  }
  $("#d-handoff")?.addEventListener("click", () => {
    const v = find(current);
    if (!v || !v.is_agent || isCollieOwned(v) || v.name === ROUTER || effectiveAgentStatus(v) === "gone") return;
    handoffSessionToCollie({
      key: "p:" + v.pane_id,
      name: title(v),
      engine: KIND_LABEL[v.kind] || v.kind || "",
      cwdBase: v.cwd ? base(tilde(v.cwd)) : "",
      machine: v.machine ? machineName(v.machine) : "",
    });
  });

  function clearDetailModel(resetKey = false) {
    const el = $("#d-model");
    if (!el) return;
    if (resetKey) el._key = "";
    el.hidden = true;
    el.textContent = "";
    el.title = "";
    const dKindEl = $("#d-kind");
    if (dKindEl && dKindEl.innerHTML) dKindEl.hidden = false;
  }
  function applyDetailModelDisplay(el, disp, kind = "", info = null) {
    const badge = renderEngineModelBadge({
      kind,
      model: disp.rawModel || disp.model || "",
      effort: disp.effort || "",
      info: info || undefined,
      allowCatalogDefault: false,
    });
    if (badge.html) {
      el.innerHTML = badge.html;
    } else {
      el.textContent = disp.modelStr;
    }
    el.title = tx("detail.launchModelTitle", "启动时用的模型：{model}{effort}（之后在 agent 里换过的话这里不会变）", {
      model: [engineDisplayName(kind), disp.rawModel || disp.model || tx("collie.agentOwnSettingShort", "agent 自己的设置")].filter(Boolean).join(" · "),
      effort: disp.effort ? tx("collie.effortComma", "，思考强度 {effort}", { effort: compactEffortLabel(disp.effort) }) : "",
    });
    el.hidden = false;
    const dKindEl = $("#d-kind");
    if (dKindEl && kind) dKindEl.hidden = true;
  }
  async function renderWorkerModel(v) {
    const el = $("#d-model");
    if (!el) return;
    const w = isWorker(v.name) ? sup.workers.find((x) => x.name === v.name && !x.ended) : null;
    const run = resolveWorkerRunTuple(v, w, null);
    const kind = normModelKind(w?.kind || v.kind);
    const machine = v.run ? v.machine : (w?.machine ?? v.machine);
    const key = run ? [v.pane_id, kind, machine, ...run].join("|") : "";
    if (el._key === key) return;
    el._key = key;
    if (!key) { clearDetailModel(); return; }
    const isPeer = !!hubOf(v.pane_id);
    const cachedInfo = isPeer ? {} : modelInfoResolved[kind + "@" + (machine || "")];
    if (cachedInfo) {
      applyDetailModelDisplay(el, formatRunModelDisplay(run, kind, cachedInfo), kind, cachedInfo);
      syncQuotaContext();
      return;
    }
    if (run[0] || run[1]) {
      applyDetailModelDisplay(el, formatRunModelDisplay(run, kind, {}), kind, {});
    } else {
      clearDetailModel();
    }
    const info = await modelsFor(kind, machine || "", { passive: true }).catch(() => ({}));
    if (el._key !== key) return;
    applyDetailModelDisplay(el, formatRunModelDisplay(run, kind, info), kind, info);
    syncQuotaContext();
  }

  // ───────────────────────────── one agent: streams
  const TERM_SCROLLBACK = 600;
  const TERM_MIN_ROWS = 12;
  const TERM_MAX_ROWS = 80;
  let mode = "chat";
  let stream = null;
  let term = null;
  let size = { cols: 0, rows: 0 };
  let prevScreenLines = null;
  let pendingScreen = null;
  let screenFresh = true;
  let screenSeq = 0;
  let screenWriting = false;
  let screenQueuedFrame = null;
  let screenScrollRAF = 0;
  let screenBufLines = 0;
  let screenSelecting = false;
  let screenCursorOffBottom = false;
  let chatPatchDrawRAF = 0;
  let chatPatchDrawPending = false;
  let chatPatchDrawMsgs = null;
  let chatPatchDrawFlush = null;
  let _tlStateSigSeq = 0;
  const SYNTH_STEP_ID_RE = /^(.*):s\d+:[^:]*:[0-9a-f]+$/;

  const isKnownAgentPane = (paneId, v = find(paneId), w = findWorkerForPane(paneId, v)) =>
    !!((v && v.is_agent) || isActiveWorker(w));
  const isMetaPending = (v) => !v && !state.ok && !(state.agents?.length || state.shells?.length);
  const isShell = () => { const v = find(current); return !!v && !isKnownAgentPane(current, v); };
  let shellMode = null; // a shell's own pick; never overwrites the agent default
  let detailPeekMode = "";
  var pendingDetailPeekPane = "";
  function resetDetailSessionMode() {
    mode = "chat";
    shellMode = null;
    detailPeekMode = "";
  }
  function openDetailChat(paneId) {
    if (!paneId) return;
    pendingDetailPeekPane = "";
    const hash = "#/p/" + encodeURIComponent(paneId);
    if (view === "pane" && current === paneId) {
      if (!isShell() && curMode() !== "chat") setMode("chat");
      return;
    }
    if (location.hash === hash) route();
    else location.hash = hash;
  }
  function openDetailScreenPeek(paneId) {
    if (!paneId) return;
    pendingDetailPeekPane = paneId;
    const hash = "#/p/" + encodeURIComponent(paneId);
    if (view === "pane" && current === paneId) {
      pendingDetailPeekPane = "";
      if (curMode() !== "screen") {
        detailPeekMode = "screen";
        applyMode();
        closeStream();
        resetChat();
        resetScreen();
        openStream();
      }
      return;
    }
    if (location.hash === hash) route();
    else location.hash = hash;
  }
  function syncDetailEntryPeek(paneId) {
    const requested = !!paneId && pendingDetailPeekPane === paneId;
    pendingDetailPeekPane = "";
    if (isShell() || detailPeekMode === "screen") return;
    if (requested) {
      detailPeekMode = "screen";
    }
  }
  const curMode = () => {
    if (isShell()) return prefs.devMode() ? (shellMode || (mode === "chat" ? "screen" : mode)) : "screen";
    if (detailPeekMode === "screen") return "screen";
    if (prefs.devMode()) return mode;
    return "chat";
  };
  function applyMode() {
    const m = curMode();
    const showDevTabs = prefs.devMode() || (!isShell() && detailPeekMode === "screen");
    $("#viewer").dataset.mode = m;
    $("#detail").classList.toggle("chat-mode", m === "chat");
    $("#detail").classList.toggle("shell", isShell());
    if (m === "chat") hideJump();
    const modeSeg = $("#mode-seg");
    if (modeSeg) modeSeg.hidden = !showDevTabs;
    $$("#mode-seg button").forEach((b) => {
      const on = b.dataset.mode === m;
      b.classList.toggle("on", on);
      b.setAttribute("aria-pressed", on ? "true" : "false");
      if (b.dataset.mode === "chat") b.hidden = isShell();
      if (b.dataset.mode === "log") b.hidden = !prefs.devMode();
    });
  }
  function setMode(m) {
    if (view === "pane" && isShell()) shellMode = m;
    else if (prefs.devMode()) { detailPeekMode = ""; mode = m; }
    else { detailPeekMode = m === "screen" ? "screen" : ""; }
    applyMode();
    if (view === "pane" && current) { closeStream(); resetChat(); resetScreen(); openStream(); }
  }
  $$("#mode-seg button").forEach((b) => b.addEventListener("click", () => setMode(b.dataset.mode)));

  const screenNearBottom = () => {
    const buf = term?.buffer?.active;
    if (buf) return (buf.baseY - buf.viewportY) <= 2;
    const el = $("#screen");
    return el.scrollHeight - el.scrollTop - el.clientHeight < 40;
  };
  function desiredTermRows(el, paneRows, skipCachedCellH = false) {
    const fallback = Math.max(TERM_MIN_ROWS, Math.min(TERM_MAX_ROWS, paneRows || size.rows || 40));
    if (!el || !el.clientHeight) return fallback;
    const cs = typeof getComputedStyle === "function" ? getComputedStyle(el) : null;
    const padY = cs ? ((parseFloat(cs.paddingTop) || 0) + (parseFloat(cs.paddingBottom) || 0)) : 0;
    const avail = el.clientHeight - padY;
    if (avail <= 0) return fallback;
    const cellH = skipCachedCellH ? 0 : (term?._core?._renderService?.dimensions?.css?.cell?.height || 0);
    const estH = cellH > 4 ? cellH : Math.max(10, Math.ceil((term?.options?.fontSize || 13) * (term?.options?.lineHeight || 1.15) * 1.18));
    return Math.max(TERM_MIN_ROWS, Math.min(TERM_MAX_ROWS, Math.floor(avail / estH)));
  }
  function handleScreenScrollChange() {
    if (curMode() !== "screen") return;
    if (screenNearBottom()) {
      hideJump();
      if (pendingScreen) { const p = pendingScreen; pendingScreen = null; drawScreen(p); }
    } else {
      $("#jump").hidden = false;
    }
  }
  function hideJump() {
    const j = $("#jump");
    if (j.hidden) return;
    const hadFocus = document.activeElement === j;
    j.hidden = true;
    if (hadFocus) (curMode() === "screen" ? $("#screen") : $("#log"))?.focus({ preventScroll: true });
  }
  let preXtermScreenFrame = null;
  let preXtermWdFrame = null;
  let xtermPromise = null;
  let katexPromise = null;
  function ensureLazyStylesheet(href, key) {
    if (typeof document === "undefined" || !document.head || typeof document.head.appendChild !== "function") return;
    if (document.querySelector?.(`link[data-lazy-css="${key}"]`)) return;
    const link = document.createElement("link");
    link.rel = "stylesheet";
    link.href = href;
    if (link.dataset) link.dataset.lazyCss = key;
    document.head.appendChild(link);
  }
  function ensureXterm() {
    if (typeof window !== "undefined" && typeof window.Terminal === "function") return Promise.resolve(window.Terminal);
    if (typeof document === "undefined" || !document.head || typeof document.head.appendChild !== "function") return Promise.resolve(null);
    if (xtermPromise) return xtermPromise;
    ensureLazyStylesheet(versionedLazyAssetUrl("vendor/xterm.css", "css"), "xterm");
    xtermPromise = new Promise((resolve, reject) => {
      const existing = document.querySelector?.('script[data-lazy-js="xterm"]');
      if (existing) {
        if (typeof window.Terminal === "function") { resolve(window.Terminal); return; }
        existing.addEventListener("load", () => resolve(window.Terminal || null), { once: true });
        existing.addEventListener("error", (e) => { xtermPromise = null; reject(e); }, { once: true });
        return;
      }
      const s = document.createElement("script");
      s.src = versionedLazyAssetUrl("vendor/xterm.js", "js");
      s.async = true;
      if (s.dataset) s.dataset.lazyJs = "xterm";
      s.onload = () => {
        if (typeof window.Terminal === "function") resolve(window.Terminal);
        else { xtermPromise = null; reject(new Error("xterm failed to load")); }
      };
      s.onerror = (e) => { xtermPromise = null; reject(e); };
      document.head.appendChild(s);
    });
    return xtermPromise;
  }
  function ensureKaTeX() {
    const getK = () => (typeof katex !== "undefined" ? katex : (typeof globalThis !== "undefined" ? globalThis.katex : null));
    const cur = getK();
    if (cur && typeof cur.renderToString === "function") return Promise.resolve(cur);
    if (typeof document === "undefined" || !document.head || typeof document.head.appendChild !== "function") return Promise.resolve(null);
    if (katexPromise) return katexPromise;
    ensureLazyStylesheet(versionedLazyAssetUrl("vendor/katex/katex.min.css", "css"), "katex");
    katexPromise = new Promise((resolve, reject) => {
      const existing = document.querySelector?.('script[data-lazy-js="katex"]');
      if (existing) {
        const loaded = getK();
        if (loaded && typeof loaded.renderToString === "function") { resolve(loaded); return; }
        existing.addEventListener("load", () => resolve(getK()), { once: true });
        existing.addEventListener("error", (e) => { katexPromise = null; reject(e); }, { once: true });
        return;
      }
      const s = document.createElement("script");
      s.src = versionedLazyAssetUrl("vendor/katex/katex.min.js", "js");
      s.async = true;
      if (s.dataset) s.dataset.lazyJs = "katex";
      s.onload = () => {
        const loaded = getK();
        if (loaded && typeof loaded.renderToString === "function") resolve(loaded);
        else { katexPromise = null; reject(new Error("KaTeX failed to load")); }
      };
      s.onerror = (e) => { katexPromise = null; reject(e); };
      document.head.appendChild(s);
    });
    return katexPromise;
  }

  function resetScreen() {
    closeTermLinkMenu?.();
    screenSeq++;
    screenWriting = false;
    screenQueuedFrame = null;
    preXtermScreenFrame = null;
    if (screenScrollRAF && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(screenScrollRAF);
      screenScrollRAF = 0;
    }
    prevScreenLines = null;
    pendingScreen = null;
    screenFresh = true;
    screenBufLines = 0;
    screenSelecting = false;
    screenCursorOffBottom = false;
    size = { cols: 0, rows: 0 };
    hideJump();
    if (term) {
      termFrameWraps.delete(term);
      term.reset();
      const el = $("#screen");
      if (el) { el.scrollTop = 0; el.scrollLeft = 0; }
    }
  }

  const TERM_LINK_RE = /https?:\/\/[^\s<>"'`\x00-\x1f\x7f\u3000-\u303f\uff00-\uffef\u4e00-\u9fff]+/gi;
  const termFrameWraps = new WeakMap();
  const termColumnSelections = new WeakSet();
  function updateTermFrameWraps(t, wraps, offset) {
    termFrameWraps.set(t, { rows: wraps, bufferRows: new Set(wraps?.map((row) => row + offset)) });
  }
  function termCursorBlink() {
    return !(typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches);
  }
  function stripTermAnsi(s) {
    return String(s || "").replace(/\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[@-Z\\-_])/g, "");
  }
  function termCharWidth(cp) {
    if (cp < 0x20 || (cp >= 0x7f && cp < 0xa0)) return 0;
    if (
      (cp >= 0x0300 && cp <= 0x036f) ||
      (cp >= 0x200b && cp <= 0x200f) ||
      (cp >= 0xfe00 && cp <= 0xfe0f) ||
      (cp >= 0xe0100 && cp <= 0xe01ef)
    ) return 0;
    if (
      cp >= 0x1100 && (
        cp <= 0x115f || cp === 0x2329 || cp === 0x232a ||
        (cp >= 0x2e80 && cp <= 0xa4cf && cp !== 0x303f) ||
        (cp >= 0xac00 && cp <= 0xd7a3) ||
        (cp >= 0xf900 && cp <= 0xfaff) ||
        (cp >= 0xfe10 && cp <= 0xfe19) ||
        (cp >= 0xfe30 && cp <= 0xfe6f) ||
        (cp >= 0xff00 && cp <= 0xff60) ||
        (cp >= 0xffe0 && cp <= 0xffe6) ||
        (cp >= 0x1f300 && cp <= 0x1faff) ||
        (cp >= 0x20000 && cp <= 0x3fffd)
      )
    ) return 2;
    return 1;
  }
  function termDisplayWidth(line) {
    const plain = stripTermAnsi(line);
    let w = 0;
    for (const ch of plain) w += termCharWidth(ch.codePointAt(0));
    return w;
  }
  function screenCursorEndCol(line, cols) {
    const maxCol = Math.max(1, cols || 120);
    return Math.min(maxCol, Math.max(1, termDisplayWidth(line) + 1));
  }
  function resolveScreenCursor(lines, visRows, cols, cursor, alreadyAtLastLineEnd) {
    const N = lines.length;
    const vpStart = Math.max(0, N - visRows);
    const lastVpRow = Math.max(1, N - vpStart);
    const maxCol = Math.max(1, cols || 120);
    if (cursor && typeof cursor === "object") {
      if (cursor.visible === false) return { seq: "", offBottom: false };
      if (Number.isFinite(cursor.row) && Number.isFinite(cursor.col)) {
        const r = Math.max(1, Math.min(visRows, Math.trunc(cursor.row)));
        const c = Math.max(1, Math.min(maxCol, Math.trunc(cursor.col)));
        return { seq: `\x1b[${r};${c}H\x1b[?25h`, offBottom: r !== lastVpRow };
      }
    }
    if (alreadyAtLastLineEnd) return { seq: "\x1b[?25h", offBottom: false };
    const endCol = screenCursorEndCol(lines[N - 1] || "", maxCol);
    return { seq: `\x1b[${lastVpRow};${endCol}H\x1b[?25h`, offBottom: false };
  }
  function isTermCopyShortcut(e) {
    if (!e || e.altKey) return false;
    const k = typeof e.key === "string" ? e.key.toLowerCase() : "";
    if (k !== "c") return false;
    if (e.metaKey && !e.ctrlKey && !e.shiftKey) return true;
    if (e.ctrlKey && !e.metaKey) return true;
    return false;
  }
  function termSelectionText(t, selection) {
    const { start, end } = t.getSelectionPosition?.() || {};
    const wraps = termFrameWraps.get(t)?.bufferRows;
    if (!start || start.y === end.y || !wraps?.size || termColumnSelections.has(t)) return selection;
    const buf = t.buffer.active;
    let original = "", joined = "";
    for (let row = start.y; row <= end.y; row++) {
      const line = buf.getLine(row);
      if (!line) return selection;
      if (row > start.y && !line.isWrapped) {
        original += "\n";
        if (!wraps.has(row)) joined += "\n";
      }
      const text = line.translateToString(true, row === start.y ? start.x : 0, row === end.y ? end.x : undefined);
      original += text;
      joined += text;
    }
    // xterm also supports rectangular selection. Adjust only a normal
    // selection whose text matches these buffer ranges.
    return original.replace(/\u00a0/g, " ") === selection ? joined.replace(/\u00a0/g, " ") : selection;
  }
  function copyTermText(text) {
    if (!text) return false;
    Promise.resolve(copyText(text)).then((ok) => {
      if (ok) toast(tx("common.copied", "已复制"));
    });
    return true;
  }
  function copyTermSelection(t) {
    return copyTermText(termSelectionText(t, (t.getSelection?.() || "").replace(/\r\n/g, "\n")));
  }
  function trimTermUrlTail(raw) {
    let url = raw;
    while (url.length > 0) {
      const last = url[url.length - 1];
      if (/[.,;:!?'"`>»]/.test(last)) {
        url = url.slice(0, -1);
        continue;
      }
      if (last === ")" || last === "]" || last === "}") {
        const open = last === ")" ? "(" : last === "]" ? "[" : "{";
        let opens = 0, closes = 0;
        for (let i = 0; i < url.length; i++) {
          if (url[i] === open) opens++;
          else if (url[i] === last) closes++;
        }
        if (closes > opens) {
          url = url.slice(0, -1);
          continue;
        }
      }
      break;
    }
    return url;
  }
  function readTermBufferLine(line, withCols = true) {
    if (!line) return { text: "", startCol: null, endCol: null };
    if (typeof line.getCell === "function" && typeof line.length === "number") {
      let text = "";
      let contentEnd = 0;
      const startCol = withCols ? [] : null;
      const endCol = withCols ? [] : null;
      for (let col = 0; col < line.length; col++) {
        const cell = line.getCell(col);
        if (!cell) break;
        const w = typeof cell.getWidth === "function" ? cell.getWidth() : 1;
        if (w === 0) continue;
        const chars = typeof cell.getChars === "function" ? cell.getChars() : "";
        const ch = chars || " ";
        if (withCols) {
          for (let i = 0; i < ch.length; i++) {
            startCol.push(col);
            endCol.push(col + Math.max(1, w) - 1);
          }
        }
        text += ch;
        if (chars) contentEnd = text.length;
      }
      return { text: text.slice(0, contentEnd), startCol, endCol };
    }
    const text = typeof line.translateToString === "function" ? line.translateToString(true) : String(line || "");
    return { text, startCol: null, endCol: null };
  }
  function extractTermLinks(t, bufferLineNumber) {
    const buf = t?.buffer?.active;
    const row = bufferLineNumber - 1;
    if (!buf || typeof buf.getLine !== "function" || !buf.getLine(row)) return undefined;
    const wraps = termFrameWraps.get(t)?.bufferRows;
    const isWrapped = (r) => !!(wraps?.has(r) || buf.getLine(r)?.isWrapped);
    let first = row;
    while (first > 0 && isWrapped(first) && buf.getLine(first - 1)) first--;
    let text = "", offset = 0, visible;
    for (let r = first; ; r++) {
      const line = buf.getLine(r);
      if (!line) break;
      const part = readTermBufferLine(line, r === row);
      if (r === row) {
        offset = text.length;
        visible = part;
      }
      text += part.text;
      if (!isWrapped(r + 1)) break;
    }
    if (!visible || !text || !/https?:\/\//i.test(text)) return undefined;
    const links = [];
    TERM_LINK_RE.lastIndex = 0;
    let m;
    while ((m = TERM_LINK_RE.exec(text)) !== null) {
      const trimmed = trimTermUrlTail(m[0]);
      const parsedUrl = trimmed ? parseSafeExternalUrl(trimmed) : null;
      if (!parsedUrl || isNonUrlLocalHost(parsedUrl.hostname)) continue;
      const startIdx = Math.max(0, m.index - offset);
      const endIdx = Math.min(visible.text.length, m.index + trimmed.length - offset);
      if (endIdx <= startIdx) continue;
      const sx = visible.startCol ? visible.startCol[startIdx] + 1 : termDisplayWidth(visible.text.slice(0, startIdx)) + 1;
      const ex = visible.endCol ? visible.endCol[endIdx - 1] + 1 : termDisplayWidth(visible.text.slice(0, endIdx));
      if (sx < 1 || ex < sx) continue;
      links.push({
        range: { start: { x: sx, y: bufferLineNumber }, end: { x: ex, y: bufferLineNumber } },
        text: trimmed,
        wrapped: endIdx - startIdx < trimmed.length,
        decorations: { pointerCursor: true, underline: true },
        activate(ev, url) {
          if (ev && typeof ev.button === "number" && ev.button !== 0) return;
          if (t.hasSelection?.()) return;
          openSafeExternalUrl(url);
        },
      });
    }
    return links.length ? links : undefined;
  }
  function wrappedTermLinkAt(t, clientX, clientY) {
    const screen = t.element?.querySelector(".xterm-screen");
    if (!screen || t.hasSelection?.() || !t.cols || !t.rows) return;
    const rect = screen.getBoundingClientRect();
    if (!rect || rect.width <= 0 || rect.height <= 0) return;
    const x = Math.floor((clientX - rect.left) * t.cols / rect.width) + 1;
    const y = Math.floor((clientY - rect.top) * t.rows / rect.height);
    if (x < 1 || x > t.cols || y < 0 || y >= t.rows) return;
    const links = extractTermLinks(t, t.buffer.active.viewportY + y + 1);
    return links?.find(({ range, wrapped }) => wrapped && x >= range.start.x && x <= range.end.x);
  }
  let closeTermLinkMenu;
  function showWrappedTermLinkMenu(link, x, y) {
    const menu = document.createElement("div");
    closeTermLinkMenu?.();
    menu.className = "menu term-link-menu";
    const copy = document.createElement("button");
    copy.type = "button";
    copy.textContent = tx("common.copyLink", "复制链接");
    const dismiss = new AbortController();
    const close = () => {
      dismiss.abort();
      menu.remove();
      closeTermLinkMenu = null;
    };
    closeTermLinkMenu = close;
    copy.addEventListener("click", () => {
      copyTermText(link.text);
      close();
    });
    document.addEventListener("pointerdown", (e) => { if (!menu.contains(e.target)) close(); },
      { capture: true, signal: dismiss.signal });
    document.addEventListener("keydown", (e) => { if (e.key === "Escape") close(); }, { signal: dismiss.signal });
    document.addEventListener("wheel", close, { capture: true, passive: true, signal: dismiss.signal });
    document.addEventListener("scroll", close, { capture: true, passive: true, signal: dismiss.signal });
    addEventListener("resize", close, { passive: true, signal: dismiss.signal });
    addEventListener("blur", close, { passive: true, signal: dismiss.signal });
    menu.appendChild(copy);
    document.body.appendChild(menu);
    menu.style.left = Math.max(0, Math.min(x, innerWidth - (menu.offsetWidth || 0))) + "px";
    menu.style.top = Math.max(0, Math.min(y, innerHeight - (menu.offsetHeight || 0))) + "px";
  }
  function bindWrappedTermLinkMenu(t, el) {
    let hold;
    const cancelHold = () => { clearTimeout(hold?.timer); hold = null; };
    el.addEventListener("contextmenu", (e) => {
      const link = wrappedTermLinkAt(t, e.clientX, e.clientY);
      if (link) {
        e.preventDefault();
        e.stopPropagation();
        showWrappedTermLinkMenu(link, e.clientX, e.clientY);
      }
    }, true);
    el.addEventListener("touchstart", (e) => {
      cancelHold();
      if (e.touches.length !== 1) return;
      const { clientX: x, clientY: y } = e.touches[0];
      const link = wrappedTermLinkAt(t, x, y);
      if (!link) return;
      hold = { x, y, opened: false, timer: setTimeout(() => {
        if (wrappedTermLinkAt(t, x, y)?.text !== link.text) return;
        hold.opened = true;
        showWrappedTermLinkMenu(link, x, y);
      }, 500) };
    }, { passive: true });
    el.addEventListener("touchmove", (e) => {
      const touch = e.touches[0];
      if (hold && !hold.opened && (!touch || Math.hypot(touch.clientX - hold.x, touch.clientY - hold.y) > 10)) cancelHold();
    }, { capture: true, passive: true });
    el.addEventListener("touchend", (e) => {
      if (hold?.opened) e.preventDefault();
      cancelHold();
    }, { passive: false });
    el.addEventListener("touchcancel", cancelHold, { passive: true });
  }
  function bindTermUX(t, el, { setSelecting, isSelecting, onClearSelection }) {
    t.attachCustomKeyEventHandler?.((e) => {
      const isCopy = isTermCopyShortcut(e);
      const isCtrlShiftC = !!(e && e.ctrlKey && e.shiftKey && !e.metaKey && !e.altKey && typeof e.key === "string" && e.key.toLowerCase() === "c");
      if (isCopy && t.hasSelection?.()) {
        if (e.type === "keydown") {
          if (copyTermSelection(t)) {
            e.preventDefault?.();
            e.stopPropagation?.();
          }
        }
        return false;
      }
      if (isCtrlShiftC) return false;
      return true;
    });
    t.registerLinkProvider?.({
      provideLinks(bufferLineNumber, cb) {
        cb(extractTermLinks(t, bufferLineNumber));
      },
    });
    if (el) bindWrappedTermLinkMenu(t, el);
    el?.addEventListener?.("copy", (e) => {
      if (!e.clipboardData || !t.hasSelection?.()) return;
      const native = (t.getSelection?.() || "").replace(/\r\n/g, "\n");
      const text = termSelectionText(t, native);
      if (text === native) return;
      e.clipboardData.setData("text/plain", text);
      e.preventDefault();
      e.stopPropagation();
    }, true);
    const startSel = (e) => {
      if (e && typeof e.button === "number" && e.button !== 0) return;
      if (e?.altKey) termColumnSelections.add(t);
      else termColumnSelections.delete(t);
      setSelecting(true);
    };
    const endSel = () => {
      if (!isSelecting()) return;
      setSelecting(false);
      const flush = () => {
        if (!isSelecting() && !t.hasSelection?.()) onClearSelection();
      };
      if (typeof queueMicrotask === "function") queueMicrotask(flush);
      else flush();
    };
    el?.addEventListener?.("mousedown", startSel, { passive: true });
    addEventListener("mouseup", endSel, { passive: true });
    addEventListener("blur", endSel, { passive: true });
    t.onSelectionChange?.(() => {
      if (!isSelecting() && !t.hasSelection?.()) {
        termColumnSelections.delete(t);
        onClearSelection();
      }
    });
    matchMedia("(prefers-reduced-motion: reduce)")?.addEventListener?.("change", () => {
      t.options.cursorBlink = termCursorBlink();
    });
  }
  document.addEventListener("keydown", (e) => {
    if (e.defaultPrevented || !isTermCopyShortcut(e)) return;
    const ae = document.activeElement;
    if (ae && (ae === term?.textarea || ae === wdTerm?.textarea)) return;
    if (ae && (ae.tagName === "INPUT" || ae.tagName === "TEXTAREA" || ae.tagName === "SELECT" || ae.isContentEditable)) return;
    const domSel = typeof window !== "undefined" ? window.getSelection?.() : null;
    if (domSel && domSel.toString() && !domSel.anchorNode?.parentElement?.closest?.(".xterm")) return;
    const activeTerm = (activeWorkerKey && curWdMode() === "screen" && wdTerm?.hasSelection?.())
      ? wdTerm
      : (view === "pane" && curMode() === "screen" && term?.hasSelection?.())
        ? term
        : null;
    if (!activeTerm) return;
    if (copyTermSelection(activeTerm)) e.preventDefault();
  });

  function bindTermScrollUX(t, el) {
    t.attachCustomWheelEventHandler((e) => {
      if (e.shiftKey && e.deltaY && !e.deltaX && el && el.scrollWidth > el.clientWidth + 2) {
        el.scrollLeft += e.deltaY;
        syncScreenOverflowX(el);
        return false;
      }
      if (Math.abs(e.deltaX) > Math.abs(e.deltaY)) return false;
      return !!t?.buffer?.active?.baseY;
    });
    if (!el) return;
    let sx = 0, sy = 0, axis = "";
    el.addEventListener("touchstart", (e) => {
      if (e.touches.length !== 1) return;
      sx = e.touches[0].pageX; sy = e.touches[0].pageY; axis = "";
    }, { capture: true, passive: true });
    el.addEventListener("touchmove", (e) => {
      if (e.touches.length !== 1) return;
      if (!axis) {
        const dx = Math.abs(e.touches[0].pageX - sx), dy = Math.abs(e.touches[0].pageY - sy);
        if (dx > 6 || dy > 6) axis = dx > dy ? "x" : "y";
      }
      if (axis === "x" || !t?.buffer?.active?.baseY) e.stopPropagation();
    }, { capture: true, passive: true });
  }
  function ensureTerm() {
    if (term || !window.Terminal) return;
    const css = getComputedStyle(document.documentElement);
    const el = $("#screen");
    term = new Terminal({
      cols: 120, rows: desiredTermRows(el, 40), fontFamily: css.getPropertyValue("--mono"), fontSize: 13, lineHeight: 1.15,
      cursorBlink: termCursorBlink(), scrollback: TERM_SCROLLBACK, allowTransparency: false, minimumContrastRatio: 4.5, theme: termTheme(),
      linkHandler: {
        activate(ev, url) {
          if (ev && typeof ev.button === "number" && ev.button !== 0) return;
          if (term?.hasSelection?.()) return;
          if (parseSafeExternalUrl(url)) openSafeExternalUrl(url);
        },
      },
    });
    bindTermScrollUX(term, el);
    term.open(el);
    term.onData(typeIntoPane);
    term.onScroll(handleScreenScrollChange);
    el.querySelector(".xterm-viewport")?.addEventListener("scroll", handleScreenScrollChange, { passive: true });
    bindTermUX(term, el, {
      setSelecting: (v) => { screenSelecting = v; },
      isSelecting: () => screenSelecting,
      onClearSelection: () => {
        if (pendingScreen && curMode() === "screen") {
          const p = pendingScreen;
          pendingScreen = null;
          drawScreen(p);
        }
      },
    });
    el.addEventListener("click", () => { if (!term.hasSelection()) term.focus(); });
    term.textarea?.setAttribute("enterkeyhint", "enter");
    term.textarea?.addEventListener("focus", () => $("#viewer").classList.add("typing"));
    term.textarea?.addEventListener("blur", () => $("#viewer").classList.remove("typing"));
    darkMQ?.addEventListener?.("change", () => { term.options.theme = termTheme(); });
    addEventListener("collie:theme", () => { term.options.theme = termTheme(); });
    if (typeof ResizeObserver === "function") {
      let fitRAF = 0;
      const ro = new ResizeObserver(() => {
        if (view !== "pane" || curMode() !== "screen" || !size.cols) return;
        if (fitRAF) return;
        const run = () => { fitRAF = 0; if (view === "pane" && curMode() === "screen") fitTerm(); };
        if (typeof requestAnimationFrame === "function") fitRAF = requestAnimationFrame(run);
        else run();
      });
      try { ro.observe(el); } catch {}
    }
  }
  function isLightColorValue(raw) {
    const s = String(raw || "").trim(), m = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(s) || /^rgba?\(\s*(\d+)[,\s]+(\d+)[,\s]+(\d+)/i.exec(s);
    if (!m) { const th = document.documentElement?.getAttribute?.("data-theme"); return th ? th !== "dark" : !darkMQ?.matches; }
    const h = m[2] === undefined ? (m[1].length === 3 ? m[1].replace(/./g, "$&$&") : m[1]) : "";
    const [r, g, b] = h ? [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16)) : [+m[1], +m[2], +m[3]];
    return r * 299 + g * 587 + b * 114 > 155000;
  }
  function syncScreenOverflowX(el) {
    if (!el?.classList) return;
    const maxX = Math.max(0, (el.scrollWidth || 0) - (el.clientWidth || 0)), over = maxX > 2;
    el.classList.toggle("is-overflow", over);
    el.classList.toggle("more-start", over && (el.scrollLeft || 0) > 2);
    el.classList.toggle("more-end", over && (el.scrollLeft || 0) < maxX - 2);
  }
  function termTheme() {
    const cs = getComputedStyle(document.documentElement);
    const bg0 = cs.getPropertyValue("--term-bg").trim(), light = isLightColorValue(bg0);
    const bg = bg0 || (light ? "#fbfbfa" : "#131316"), fg = cs.getPropertyValue("--term-fg").trim() || (light ? "#1b1b1b" : "#e6e6e3");
    const base = "black red green yellow blue magenta cyan white".split(" ");
    const vals = (light
      ? "#1b1b1b #b91c1c #156a36 #855200 #1d4ed8 #7e22ce #0e6b7f #4b5563 #52525b #c81e1e #157347 #945a00 #2563eb #86198f #0369a1 #27272a"
      : "#27272a #f87171 #4ade80 #e5c07b #60a5fa #c084fc #38bdf8 #d4d4d8 #8e8e93 #fca5a5 #86efac #f3d289 #93c5fd #d8b4fe #7dd3fc #f4f4f5").split(" ");
    const out = { background: bg, foreground: fg, cursor: fg, cursorAccent: bg, selectionBackground: "rgba(127,127,127,.26)" };
    for (let i = 0; i < 8; i++) {
      out[base[i]] = vals[i];
      out["bright" + base[i][0].toUpperCase() + base[i].slice(1)] = vals[i + 8];
    }
    return out;
  }
  const narrowScreen = matchMedia("(max-width: 760px)");
  narrowScreen.addEventListener?.("change", () => {
    if (view !== "collie") return;
    const sc = viewScroller("collie");
    const nearBot = isCollieNearBottom(sc);
    if (narrowScreen.matches && openInlineDecisionId && !activeThreadRoot) {
      const id = openInlineDecisionId;
      const wasInlineFocused = isInlineInputEl(document.activeElement) && document.activeElement.dataset.inlineInput === id;
      const target = chatEntries().find((x) => x.id === id);
      const keepSnap = !nearBot ? (captureEntryAnchor(sc, id) || captureColliePos(sc)) : null;
      if (keepSnap) keepSnap.atBottom = false;
      const cmtQuote = getInlineCommentQuote(id);
      const isCommentBox = !!$("#super-thread")?.querySelector?.(`form.reply-inline.is-comment[data-inline-box="${CSS.escape(id)}"]`);
      openInlineDecisionId = null;
      lastInlineFocusMeta = null;
      clearInlineCommentQuote(id);
      clearCollieInlineFocusHold();
      syncCollieInlineFocus({ forceClear: true });
      if (target) {
        setReply(target, {
          mode: (isCommentBox || cmtQuote) ? "quote" : "supplement",
          ...(cmtQuote ? { excerptText: cmtQuote } : {}),
          focus: false,
        });
        const inp = $("#super-input");
        if (inp && !inp.value.trim()) {
          inp.value = getInlineDraft(id);
          grow(inp);
        }
      }
      renderSuper(keepSnap ? { restore: keepSnap, once: true } : undefined);
      if (wasInlineFocused) {
        const inp = $("#super-input");
        if (inp) {
          inp.focus?.({ preventScroll: true });
          const end = String(inp.value || "").length;
          inp.setSelectionRange?.(end, end);
        }
      }
    } else if (!narrowScreen.matches && replyTo?.mode === "supplement" && replyTo.entry) {
      const id = replyTo.entry;
      const inp = $("#super-input");
      const wasComposerFocused = !!inp && document.activeElement === inp;
      if (inp) {
        setInlineDraft(id, inp.value);
        inp.value = "";
        grow(inp);
      }
      const keepSnap = !nearBot ? (captureEntryAnchor(sc, id) || captureColliePos(sc)) : null;
      if (keepSnap) keepSnap.atBottom = false;
      setReply(null);
      openInlineDecisionId = id;
      renderSuper(keepSnap ? { restore: keepSnap, once: true } : undefined);
      if (wasComposerFocused) {
        focusInlineDecisionInput(id, { inDrawer: false });
      }
    }
  });
  function fitTerm() {
    if (!term || !size.cols) return;
    const el = $("#screen"), was = screenNearBottom();
    if (!el || !el.clientWidth) return;
    const pad = parseFloat(getComputedStyle(el).paddingLeft) * 2;
    const fitW = Math.floor(((el.clientWidth - pad) / size.cols / 0.602) * 2) / 2;
    const overview = store.get("term-overview", false);
    const fs = narrowScreen.matches && !overview ? Math.min(14, Math.max(fitW, 11)) : Math.max(4.5, Math.min(14, fitW));
    const fsChanged = term.options.fontSize !== fs;
    if (fsChanged) term.options.fontSize = fs;
    const wantRows = desiredTermRows(el, size.rows, fsChanged);
    const rowsChanged = term.rows !== wantRows;
    if (rowsChanged && !screenWriting && !screenSelecting && !term.hasSelection?.() && prevScreenLines) {
      const replay = { text: prevScreenLines.join("\n"), cols: size.cols, rows: size.rows, soft_wraps: termFrameWraps.get(term)?.rows };
      prevScreenLines = null;
      drawScreen(replay, was ? { atBottom: true } : { atBottom: false, termLine: term.buffer?.active?.viewportY || 0 });
    } else if (fsChanged && was) {
      term.scrollToBottom?.();
      hideJump();
    }
    $("#term-fit").textContent = overview ? tx("detail.termFitZoom", "放大") : tx("detail.termFitOverview", "全览");
    $("#term-fit").hidden = !narrowScreen.matches || fitW >= 11;
    syncScreenOverflowX(el);
  }
  let fitTermResizeRAF = 0;
  addEventListener("resize", () => {
    if (view !== "pane" || curMode() !== "screen" || !term || !size.cols) return;
    if (fitTermResizeRAF) return;
    if (typeof requestAnimationFrame === "function") {
      fitTermResizeRAF = requestAnimationFrame(() => {
        fitTermResizeRAF = 0;
        if (view === "pane" && curMode() === "screen") fitTerm();
      });
    } else {
      fitTerm();
    }
  }, { passive: true });
  $("#term-fit").addEventListener("click", () => { store.set("term-overview", !store.get("term-overview", false)); fitTerm(); });
  $("#term-kbd").addEventListener("click", () => term?.focus());

  function attachPaneStreamRecovery(es, id, modeName) {
    es.onopen = () => {
      if (stream === es) streamRetryAttempt = 0;
    };
    es.onerror = async () => {
      if (stream !== es || es.readyState !== esClosedState()) return;
      try { await api("/api/session"); } catch {}
      if (stream !== es || isLoginVisible() || view !== "pane" || current !== id || curMode() !== modeName) return;
      if (streamRetryTimer) return;
      const delay = Math.min(15000, 1500 * Math.pow(2, Math.min(streamRetryAttempt, 3)));
      streamRetryAttempt++;
      streamRetryTimer = setTimeout(() => {
        streamRetryTimer = 0;
        if (stream === es && !isLoginVisible() && !document.hidden && view === "pane" && current === id && curMode() === modeName) {
          try { es.close(); } catch {}
          stream = null;
          openStream();
        }
      }, delay);
    };
  }
  function openStream(restore = null) {
    const id = current;
    applyMode();
    const m = curMode();
    if (m === "chat") return openChat(id, restore);
    cancelChatPatchDraw();
    chatPatchDrawFlush = null;
    if (streamRetryTimer) { clearTimeout(streamRetryTimer); streamRetryTimer = 0; }
    if (stream) { try { stream.close(); } catch {} stream = null; }
    if (m === "screen") {
      ensureTerm();
      if (!term && !window.Terminal) {
        ensureXterm().then(() => {
          if (id === current && view === "pane" && curMode() === "screen") {
            ensureTerm();
            if (preXtermScreenFrame) {
              const pf = preXtermScreenFrame;
              preXtermScreenFrame = null;
              drawScreen(pf.f, pf.restore);
            }
          }
        }).catch(() => {});
      }
    }
    let pendingRestore = restore && !restore.atBottom ? restore : null;
    const es = openES(paneURL(id, "stream") + "?mode=" + m);
    stream = es;
    attachPaneStreamRecovery(es, id, m);
    es.addEventListener("frame", (e) => {
      if (id !== current || stream !== es) return;
      const f = JSON.parse(e.data);
      if (m === "screen") drawScreen(f, pendingRestore);
      else drawLog(f.text, pendingRestore);
      pendingRestore = null;
    });
    es.addEventListener("gone", () => { if (stream !== es) return; clearDetailLive(); $("#gone").hidden = false; closeStream(); });
  }
  function cancelChatPatchDraw() {
    if (chatPatchDrawRAF && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(chatPatchDrawRAF);
    }
    chatPatchDrawRAF = 0;
    chatPatchDrawPending = false;
    chatPatchDrawMsgs = null;
  }
  function flushChatPatchDraw() {
    const had = chatPatchDrawPending;
    const msgs = chatPatchDrawMsgs;
    const fn = chatPatchDrawFlush;
    cancelChatPatchDraw();
    if (!had || typeof fn !== "function") return;
    fn(msgs);
  }
  function closeStream() {
    cancelChatPatchDraw();
    chatPatchDrawFlush = null;
    clearStartupFallback($("#thread"));
    if (streamRetryTimer) { clearTimeout(streamRetryTimer); streamRetryTimer = 0; }
    streamRetryAttempt = 0;
    paneOpenSeq++;
    screenSeq++;
    screenWriting = false;
    screenQueuedFrame = null;
    if (screenScrollRAF && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(screenScrollRAF);
      screenScrollRAF = 0;
    }
    stream?.close();
    stream = null;
    term?.blur();
  }

  function computeScreenDelta(prevLines, lines, visRows, cols = 120, cursor = null, prevCursorOffBottom = false, prevBufLines = screenBufLines) {
    const N = lines.length;
    if (!prevLines || !prevLines.length) {
      const cur = resolveScreenCursor(lines, visRows, cols, cursor, true);
      return {
        kind: "full",
        out: "\x1b[?25l\x1b[?7l\x1b[0m" + lines.join("\r\n\x1b[0m") + cur.seq,
        bufLines: Math.min(visRows + TERM_SCROLLBACK, N),
        cursorOffBottom: cur.offBottom,
      };
    }
    const M = prevLines.length;
    // 1. Exact equality fast path.
    if (M === N) {
      let firstDiff = -1;
      for (let i = 0; i < N; i++) {
        if (prevLines[i] !== lines[i]) { firstDiff = i; break; }
      }
      if (firstDiff === -1) {
        if (cursor && typeof cursor === "object") {
          const cur = resolveScreenCursor(lines, visRows, cols, cursor, false);
          if (cur.seq) {
            return { kind: "patch", out: "\x1b[?25l\x1b[?7l" + cur.seq, bufLines: prevBufLines, cursorOffBottom: cur.offBottom };
          }
        }
        return { kind: "noop", out: "", bufLines: prevBufLines, cursorOffBottom: prevCursorOffBottom };
      }
      const vpStart = Math.max(0, N - visRows);
      if (firstDiff >= vpStart) {
        let patches = "";
        let lastRowPatched = false;
        for (let i = firstDiff; i < N; i++) {
          if (prevLines[i] !== lines[i]) {
            const vpRow = (i - vpStart) + 1;
            patches += `\x1b[${vpRow};1H\x1b[0m\x1b[2K${lines[i]}`;
            if (i === N - 1) lastRowPatched = true;
          }
        }
        const cur = resolveScreenCursor(lines, visRows, cols, cursor, lastRowPatched);
        return {
          kind: "patch",
          out: `\x1b[?25l\x1b[?7l${patches}${cur.seq}`,
          bufLines: prevBufLines,
          cursorOffBottom: cur.offBottom,
        };
      }
    }
    // 2. Pure growth / tail append (same prefix up to M - 1).
    if (N >= M) {
      let prefixOk = true;
      for (let i = 0; i < M - 1; i++) {
        if (prevLines[i] !== lines[i]) { prefixOk = false; break; }
      }
      if (prefixOk) {
        let body = "";
        if (prevCursorOffBottom) {
          body += `\x1b[${Math.min(M, visRows)};1H`;
        }
        if (prevLines[M - 1] !== lines[M - 1]) {
          body += `\r\x1b[0m\x1b[2K${lines[M - 1]}`;
        }
        if (N > M) {
          body += "\r\n\x1b[0m" + lines.slice(M).join("\r\n\x1b[0m");
        }
        if (!body) {
          return { kind: "noop", out: "", bufLines: prevBufLines, cursorOffBottom: prevCursorOffBottom };
        }
        const cur = resolveScreenCursor(lines, visRows, cols, cursor, true);
        return {
          kind: "append",
          out: "\x1b[?25l\x1b[?7l" + body + cur.seq,
          bufLines: Math.min(visRows + TERM_SCROLLBACK, prevBufLines + (N - M)),
          cursorOffBottom: cur.offBottom,
        };
      }
    }
    // 3. Sliding rolling-window overlap (e.g. 500-line tail advanced by `shift` lines).
    const minOverlap = Math.min(4, Math.max(1, Math.floor(M / 2)));
    if (M >= 4 && N >= minOverlap) {
      const h0 = lines[0], h1 = lines[1];
      const maxShift = M - minOverlap;
      for (let shift = 1; shift <= maxShift; shift++) {
        if (prevLines[shift] !== h0 || prevLines[shift + 1] !== h1) continue;
        const overlap = M - shift;
        if (overlap > N) continue;
        let match = true;
        for (let i = 2; i < overlap - 1; i++) {
          if (prevLines[shift + i] !== lines[i]) { match = false; break; }
        }
        if (!match) continue;
        const lastSame = prevLines[M - 1] === lines[overlap - 1];
        let body = "";
        if (prevCursorOffBottom) body += `\x1b[${Math.min(M, visRows)};1H`;
        if (!lastSame) body += `\r\x1b[0m\x1b[2K${lines[overlap - 1]}`;
        if (N > overlap) body += "\r\n\x1b[0m" + lines.slice(overlap).join("\r\n\x1b[0m");
        if (!body) return { kind: "noop", out: "", bufLines: prevBufLines, cursorOffBottom: prevCursorOffBottom };
        const cur = resolveScreenCursor(lines, visRows, cols, cursor, true);
        return {
          kind: "append",
          out: "\x1b[?25l\x1b[?7l" + body + cur.seq,
          bufLines: Math.min(visRows + TERM_SCROLLBACK, prevBufLines + (N - overlap)),
          cursorOffBottom: cur.offBottom,
        };
      }
    }
    // 4. Fallback: full reset + write into scrollback buffer (still renders only `visRows` DOM rows).
    const cur = resolveScreenCursor(lines, visRows, cols, cursor, true);
    return {
      kind: "full",
      out: "\x1b[?25l\x1b[?7l\x1b[0m" + lines.join("\r\n\x1b[0m") + cur.seq,
      bufLines: Math.min(visRows + TERM_SCROLLBACK, N),
      cursorOffBottom: cur.offBottom,
    };
  }

  function drawScreen(f, restore = null) {
    if (!term) {
      if (typeof window !== "undefined" && !window.Terminal) {
        preXtermScreenFrame = { f, restore };
        ensureXterm().then(() => {
          if (view === "pane" && curMode() === "screen") {
            ensureTerm();
            if (term && preXtermScreenFrame) {
              const pf = preXtermScreenFrame;
              preXtermScreenFrame = null;
              drawScreen(pf.f, pf.restore);
            }
          }
        }).catch(() => {});
      }
      return;
    }
    if (!screenFresh && (screenSelecting || term.hasSelection?.())) {
      pendingScreen = f;
      return;
    }
    // Coalesce bursty frames while xterm is still flushing an in-flight write.
    if (screenWriting && !restore) {
      screenQueuedFrame = f;
      return;
    }
    const el = $("#screen");
    const stick = restore ? !!restore.atBottom : (screenFresh || screenNearBottom());
    const raw = (f.text || "").replace(/\r\n/g, "\n").replace(/\r/g, "");
    const lines = raw ? raw.split("\n") : [""];
    if (!stick && prevScreenLines) {
      const check = Math.min(6, prevScreenLines.length);
      const sameHead = lines.length >= prevScreenLines.length &&
        prevScreenLines.slice(0, check).every((l, i) => lines[i] === l);
      if (!sameHead) {
        pendingScreen = f;
        $("#jump").hidden = false;
        return;
      }
    }
    pendingScreen = null;
    const savedLine = restore && !restore.atBottom && typeof restore.termLine === "number"
      ? restore.termLine
      : (term.buffer?.active?.viewportY ?? 0);
    const cols = f.cols || size.cols || 120;
    const paneRows = f.rows || size.rows || 40;
    const dimChanged = cols !== size.cols || paneRows !== size.rows;
    if (dimChanged) size = { cols, rows: paneRows };
    const prevFs = term.options.fontSize;
    if (dimChanged) fitTerm();
    const visRows = desiredTermRows(el, paneRows, term.options.fontSize !== prevFs);
    const needResize = cols !== term.cols || visRows !== term.rows;
    const delta = (!prevScreenLines || needResize)
      ? computeScreenDelta(null, lines, visRows, cols, f.cursor, false, screenBufLines)
      : computeScreenDelta(prevScreenLines, lines, visRows, cols, f.cursor, screenCursorOffBottom, screenBufLines);

    if (delta.kind === "full") {
      if (prevScreenLines || needResize) term.reset();
      if (needResize) term.resize(cols, visRows);
    }

    prevScreenLines = lines;
    screenFresh = false;
    screenBufLines = delta.bufLines;
    screenCursorOffBottom = !!delta.cursorOffBottom;

    const applyScroll = () => {
      updateTermFrameWraps(term, f.soft_wraps, delta.bufLines - lines.length);
      const buf = term?.buffer?.active;
      if (stick) {
        if (buf && buf.viewportY !== buf.baseY) term.scrollToBottom?.();
        hideJump();
      } else {
        if (buf && buf.viewportY !== savedLine) term.scrollToLine?.(savedLine);
        if (screenNearBottom()) hideJump(); else $("#jump").hidden = false;
      }
    };

    if (delta.kind === "noop" || !delta.out) {
      applyScroll();
      return;
    }

    const seq = screenSeq;
    screenWriting = true;
    termFrameWraps.delete(term);
    term.write(delta.out, () => {
      if (seq !== screenSeq) return;
      screenWriting = false;
      applyScroll();
      syncScreenOverflowX(el);
      if (screenQueuedFrame) {
        const nextF = screenQueuedFrame;
        screenQueuedFrame = null;
        if (typeof requestAnimationFrame === "function") {
          if (screenScrollRAF && typeof cancelAnimationFrame === "function") cancelAnimationFrame(screenScrollRAF);
          screenScrollRAF = requestAnimationFrame(() => {
            screenScrollRAF = 0;
            if (seq === screenSeq && curMode() === "screen") drawScreen(nextF);
          });
        } else {
          drawScreen(nextF);
        }
      }
    });
  }
  function cleanLog(text) {
    return text.split("\n").map((l) => l.replace(/\s+$/, ""))
      .map((l) => (/^\s*[─━═\-]{16,}\s*$/.test(l) ? "────────────────" : l))
      .join("\n").replace(/\n{3,}/g, "\n\n").trim() + "\n";
  }
  function drawLog(text, restore = null) {
    const el = $("#log");
    const atBottom = restore ? !!restore.atBottom : (el.scrollHeight - el.scrollTop - el.clientHeight < 40);
    el.textContent = cleanLog(text);
    if (restore && !restore.atBottom) {
      restoreSimpleScroll(el, restore);
      if (el.scrollHeight - el.scrollTop - el.clientHeight < 40) hideJump(); else $("#jump").hidden = false;
      return;
    }
    if (atBottom) { el.scrollTop = el.scrollHeight; hideJump(); } else $("#jump").hidden = false;
  }
  $("#screen").addEventListener("scroll", () => {
    syncScreenOverflowX($("#screen"));
    if (curMode() !== "screen" || term?.buffer?.active) return;
    handleScreenScrollChange();
  }, { passive: true });
  $("#log").addEventListener("scroll", () => {
    if (curMode() !== "log") return;
    const el = $("#log");
    if (el.scrollHeight - el.scrollTop - el.clientHeight < 40) hideJump(); else $("#jump").hidden = false;
  }, { passive: true });
  $("#jump").addEventListener("click", () => {
    if (curMode() === "screen") {
      if (term?.scrollToBottom) term.scrollToBottom();
      else { const el = $("#screen"); el.scrollTop = el.scrollHeight; }
      hideJump();
      if (pendingScreen) { const p = pendingScreen; pendingScreen = null; drawScreen(p); }
    } else {
      const el = $("#log");
      el.scrollTop = el.scrollHeight;
      hideJump();
    }
  });

