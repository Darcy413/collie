  // ───────────────────────────── worker drawer lightweight cold-start core + lazy stubs
  var wdDrawer = $("#worker-drawer");
  var wdModelEl = $("#wd-model");
  var wdThreadEl = $("#wd-thread");
  var wdStream = null;
  var wdLastLive = null;
  var wdTerm = null;
  var wdMoreState = { cwdText: "", rawCwd: "" };
  function normTranscriptKind(kind) {
    const k = String(kind || "").trim().toLowerCase();
    return k === "antigravity" ? "agy" : k === "cursor-agent" ? "cursor" : k === "oh-my-pi" ? "omp" : k;
  }
  function curWdMode() {
    if (!wdPaneId || !find(wdPaneId)) return "chat";
    if (isWdShell()) return prefs.devMode() ? (wdMode === "chat" ? "screen" : wdMode) : "screen";
    if (wdPeekMode === "screen") return "screen";
    if (prefs.devMode()) return wdMode;
    return "chat";
  }
  function syncDevModeUI() {
    if (!prefs.devMode()) resetDetailSessionMode();
    const viewerEl = $("#viewer");
    const prevPaneMode = viewerEl?.dataset?.mode || "";
    applyMode();
    if (view === "pane" && current && viewerEl?.dataset?.mode !== prevPaneMode) {
      closeStream(); resetChat(); resetScreen(); openStream();
    }
    if (!prefs.devMode()) { wdMode = "chat"; wdPeekMode = ""; }
    const wdViewerEl = $("#wd-viewer");
    const prevWdMode = wdViewerEl?.dataset?.mode || "";
    applyWdModeUI();
    if (activeWorkerKey && wdPaneId && wdViewerEl?.dataset?.mode !== prevWdMode) {
      openWorkerDrawerStream();
    }
  }
  function isSameBriefText(a, b) {
    const norm = (s) => String(s || "")
      .replace(/\s+/g, "")
      .replace(/[`*_~>#"“”'‘’()（）[\]【】.,，。:：;；!?！？—\-·…]/g, "")
      .toLowerCase();
    const na = norm(a);
    const nb = norm(b);
    if (!na || !nb) return false;
    if (na === nb) return true;
    const minLen = Math.min(na.length, nb.length);
    if (minLen >= 10 && (na.startsWith(nb.slice(0, Math.min(18, minLen))) || nb.startsWith(na.slice(0, Math.min(18, minLen))))) return true;
    if (minLen >= 12 && (na.includes(nb.slice(0, 24)) || nb.includes(na.slice(0, 24)))) return true;
    return false;
  }
  function formatWorkerRetryStatusLabel(status, retryCount, isLive, archived = false, aborted = false) {
    const n = Number(retryCount) || 0;
    if (status === "retrying") {
      return n > 0
        ? tx("worker.statusRetryingCount", "重试中（第 {n} 次）", { n })
        : (STATUS_LABEL.retrying || status);
    }
    if (status === "error") {
      if (n > 0) {
        return n === 1
          ? tx("worker.statusErrorRetryOne", "出错（已重试 1 次）")
          : tx("worker.statusErrorRetryMany", "出错（已重试 {n} 次）", { n });
      }
      return isLive ? (STATUS_LABEL.error || status) : tx("st.error", "出错");
    }
    return isLive
      ? (STATUS_LABEL[status] || status)
      : (status === "failed" ? tx("st.execFailed", "执行失败")
        : aborted ? tx("dispatch.stopped", "已中止")
        : archived ? tx("st.archived", "已归档")
        : tx("st.ended", "已结束"));
  }
  const INTERRUPT_ARM_MS = 3000;
  const interruptArms = new Map(); // scope ("worker" | "detail") -> { btn, targetId, timer, defaultTitle, defaultAria, defaultText }
  function disarmInterrupt(scope) {
    if (!scope) {
      for (const k of [...interruptArms.keys()]) disarmInterrupt(k);
      return;
    }
    const st = interruptArms.get(scope);
    if (!st) return;
    clearTimeout(st.timer);
    interruptArms.delete(scope);
    if (st.btn) {
      st.btn.classList.remove("is-armed");
      st.btn.removeAttribute("data-armed");
      if (st.defaultTitle !== undefined) st.btn.title = st.defaultTitle;
      if (st.defaultAria !== undefined) st.btn.setAttribute("aria-label", st.defaultAria);
      const targetTextEl = st.labelEl || st.btn;
      if (st.defaultText !== undefined) targetTextEl.textContent = st.defaultText;
    }
  }
  function isInterruptArmed(scope, targetId) {
    const st = interruptArms.get(scope);
    return !!(st && st.targetId && st.targetId === targetId);
  }
  function triggerArmedInterrupt(scope, btn, targetId, sendFn, opts = {}) {
    if (!targetId || !btn) return false;
    const cur = interruptArms.get(scope);
    if (cur && cur.targetId === targetId) {
      disarmInterrupt(scope);
      sendFn();
      toast(tx("worker.interruptSent", "已发送中断 (Ctrl-C)"));
      return true;
    }
    disarmInterrupt(scope);
    const defaultTitle = btn.title || tx("worker.interruptTitle", "发送 Ctrl-C 中断当前执行");
    const defaultAria = btn.getAttribute("aria-label") || "";
    const labelEl = opts.labelEl || null;
    const targetTextEl = labelEl || btn;
    const defaultText = opts.replaceText ? targetTextEl.textContent : undefined;
    btn.classList.add("is-armed");
    btn.setAttribute("data-armed", "true");
    const armAgain = tx("worker.interruptArmAgain", "再点一次确认中断");
    btn.title = armAgain;
    if (defaultAria) btn.setAttribute("aria-label", armAgain);
    if (opts.replaceText) targetTextEl.textContent = armAgain;
    const timer = setTimeout(() => disarmInterrupt(scope), INTERRUPT_ARM_MS);
    interruptArms.set(scope, {
      btn,
      labelEl,
      targetId,
      timer,
      defaultTitle,
      defaultAria: defaultAria || undefined,
      defaultText,
    });
    toast(tx("worker.interruptArmToast", "再点一次确认中断（3 秒内有效）"), "attn");
    return false;
  }
  function openWorkerDrawer(opts = {}) {
    if (typeof cancelPendingLazyThreadOpen === "function") cancelPendingLazyThreadOpen();
    if (typeof cancelPendingLazyFileOpen === "function") cancelPendingLazyFileOpen();
    return runLazyWorkerAction("openWorkerDrawer", [opts], { guarded: true });
  }
  function openWorkerFromAnywhere(opts = {}) {
    const worker = String(opts.worker || "").trim();
    const paneId = String(opts.paneId || "").trim();
    const histId = String(opts.histId || "").trim();
    if (!worker && !paneId && !histId) return;
    if (view === "collie") {
      openWorkerDrawer({ ...opts, worker, paneId, histId });
      return;
    }
    pendingOpenWorker = { ...opts, worker, paneId, histId };
    if (location.hash === "#/collie") {
      route();
    } else {
      location.hash = "#/collie";
      if (view !== "collie") route();
    }
  }
  function closeWorkerDrawer(opts = {}) {
    cancelPendingLazyWorkerOpen();
    const apiObj = mountAppWorkerIfRegistered();
    if (apiObj) return apiObj.closeWorkerDrawer(opts);
  }
  function closeWorkerDrawerStream(opts = {}) { return mountAppWorkerIfRegistered()?.closeWorkerDrawerStream?.(opts); }
  function closeWdMoreMenu(opts) { return mountAppWorkerIfRegistered()?.closeWdMoreMenu?.(opts); }
  function closeWdTopicMenu(opts) { return mountAppWorkerIfRegistered()?.closeWdTopicMenu?.(opts); }
  function setWorkerW(w) { return _workerApi ? _workerApi.setWorkerW(w) : undefined; }
  function applyWorkerWidth(overrideSideW) { return _workerApi ? _workerApi.applyWorkerWidth(overrideSideW) : undefined; }
  function applyWdModeUI() { return _workerApi ? _workerApi.applyWdModeUI() : undefined; }
  function fitWdTerm() { return _workerApi ? _workerApi.fitWdTerm() : undefined; }
  function flushWdPendingLive() { return _workerApi ? _workerApi.flushWdPendingLive() : undefined; }
  function pinWdThreadBottomOnce(el) { return _workerApi ? _workerApi.pinWdThreadBottomOnce(el) : undefined; }
  function syncWorkerDrawerMeta(opts) { return mountAppWorkerIfRegistered()?.syncWorkerDrawerMeta?.(opts); }
  function openWorkerDrawerStream(opts) { return mountAppWorkerIfRegistered()?.openWorkerDrawerStream?.(opts); }
  function resolveWorkerContext() {
    const apiObj = mountAppWorkerIfRegistered();
    return apiObj ? apiObj.resolveWorkerContext() : { supW: null, livePaneId: "", livePane: null, liveAgent: null, name: "", workerName: "", past: null, transcriptTarget: null, archiveOnly: false };
  }
  function resolveWorkerContextFor(workerName, paneHint = "", histHint = "", archiveOnly = false) {
    const apiObj = mountAppWorkerIfRegistered();
    return apiObj ? apiObj.resolveWorkerContextFor(workerName, paneHint, histHint, archiveOnly) : { supW: null, livePaneId: "", livePane: null, liveAgent: null, name: workerName || "", workerName: workerName || "", past: null, transcriptTarget: null, archiveOnly: !!archiveOnly };
  }
  function isBootingAgentWorker(ctx) { return !!mountAppWorkerIfRegistered()?.isBootingAgentWorker?.(ctx); }
  function isKnownAgentWorker(ctx) { return !!mountAppWorkerIfRegistered()?.isKnownAgentWorker?.(ctx); }
  function isWdShell() { return !!mountAppWorkerIfRegistered()?.isWdShell?.(); }
  function extractWorkerTodos(msgs, fallbackPlan = null) { return mountAppWorkerIfRegistered()?.extractWorkerTodos?.(msgs, fallbackPlan) || null; }
  function syncWorkerTodoUI(todos) { return mountAppWorkerIfRegistered()?.syncWorkerTodoUI?.(todos); }
  function syncWdSummaryBar() { return mountAppWorkerIfRegistered()?.syncWdSummaryBar?.(); }
  function keepWdEarlier(cacheKey, earlier) { return mountAppWorkerIfRegistered()?.keepWdEarlier?.(cacheKey, earlier); }
  function isWdSlidePending() { return !!mountAppWorkerIfRegistered()?.isWdSlidePending?.(); }
  function wdScreenNearBottom() { const apiObj = mountAppWorkerIfRegistered(); return apiObj ? apiObj.wdScreenNearBottom() : true; }
  function scheduleAfterWdSlide(fn) { const apiObj = mountAppWorkerIfRegistered(); if (apiObj) apiObj.scheduleAfterWdSlide(fn); else fn?.(); }
  function fetchWdTranscript(target, opts = null) { const apiObj = mountAppWorkerIfRegistered(); return apiObj ? apiObj.fetchWdTranscript(target, opts) : Promise.resolve(null); }
  function prefetchWdHistory(target) { return mountAppWorkerIfRegistered()?.prefetchWdHistory?.(target); }
