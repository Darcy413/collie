  // ───────────────────────────── Unified Minimalist Right Floating Side Card（「小本本」）
  const NOTES_COMPACT_TASKS = 3, NOTES_COMPACT_PLANS = 2, NOTES_COMPACT_FILES = 2, NOTES_COMPACT_TIMERS = 1, THREADS_COMPACT_ACTIVE = 3;
  const NOTES_TABS = ["threads", "notes", "pins"], NOTES_REF_KEYS = ["plans", "files", "timers"];
  const NP_ICON_EXPAND = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M14 4h6v6M10 20H4v-6M20 4l-6.5 6.5M4 20l6.5-6.5"/></svg>';
  const NP_ICON_SHRINK = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 14h6v6M20 10h-6V4M14 10l6.5-6.5M10 14l-6.5 6.5"/></svg>';
  const notesPane = $("#notes-pane"), notesScrim = $("#notes-scrim"), notesBtn = $("#open-notes-btn"), notesBtnDot = $("#open-notes-dot");
  const npTabsEl = $("#np-tabs"), npTabThreadsBtn = $("#np-tab-threads"), npTabNotesBtn = $("#np-tab-notes"), npTabPinsBtn = $("#np-tab-pins");
  const npSecTasksEl = $("#np-sec-tasks"), npPanelThreadsEl = $("#np-panel-threads"), npPanelTasksEl = $("#np-panel-tasks"), npPanelPinsEl = $("#np-panel-pins");
  const npTasksMoreEl = $("#np-tasks-more"), npThreadsMoreEl = $("#np-threads-more"), npPinsMoreEl = $("#np-pins-more");
  const npExpBtn = $("#np-exp-btn"), npRefEl = $("#np-ref"), npFootEl = $("#np-summary-strip");
  const npSecPlansEl = $("#np-sec-plans"), npPlansCountEl = $("#np-plans-count"), npPlansMoreEl = $("#np-plans-more");
  const npPlansListEl = $("#np-plans-list"), npPlansTreeEl = $("#np-plans-tree"), npPlansGroupsEl = $("#np-plans-groups"), npPlansFootEl = $("#np-plans-foot");
  const npDateEl = $("#np-date"), npHeadEl = $("#np-head"), npBodyEl = $("#np-body");
  const thHeadDot = $("#collie-threads-dot"), npThreadsBarEl = $("#np-threads-bar"), npThreadsReadAllEl = $("#np-threads-read-all"), thPopList = $("#collie-threads-list");

  function normalizeNotesTab(v) { return (v === "notes" || v === "threads" || v === "pins") ? v : "threads"; }
  const normalizeSidePanePref = (v) => (v === "notes" || v === "threads" || v === "pins" || v === "none") ? v : "";
  let sidePanePref = normalizeSidePanePref(store.get("sidePane", "")) || (store.get("notesClosed", false) ? "none" : "threads");
  let sidePaneOverlay = "";
  var sidePaneActiveMode = sidePanePref === "notes" ? "notes" : sidePanePref === "pins" ? "pins" : "threads";
  let notebookData = null, notebookFetching = false, notebookRefreshTimer = 0, notebookLastRefreshSig = "";
  let notesOpen = false, threadsExpanded = false, _npHasExtraTasks = false, _npHasExtraThreads = false, _npHasUnreadThreads = false, _npHasExtraPlans = false;
  var notesExpanded = false, _npHasExtraPins = false;
  let _npRefExtras = { plans: 0, files: 0, timers: 0 }, _lastCollieTopH = 0, _lastNotebookRenderKey = "";
  const notesFolded = new Set((Array.isArray(store.get("notesFold", [])) ? store.get("notesFold", []) : []).filter((k) => NOTES_REF_KEYS.includes(k)));
  const notesRefExpanded = new Set();
  let _collieShiftMode = null, _collieShiftCur = 0, _collieShiftTarget = 0, _collieShiftRAF = 0, _npModeAnimTimer = 0;

  function isWideNotesViewport() {
    if (innerWidth < NOTES_WIDE_MIN) return false;
    if (typeof matchMedia === "function" && matchMedia("(min-width: 1px)").matches && (matchMedia("(hover: none)").matches || matchMedia("(pointer: coarse)").matches)) return false;
    return true;
  }
  function currentColW() { return Math.max(780, Math.min(880, 480 + innerWidth * (100 / 480))); }
  function computeCollieShiftPx(reservePx = 280, overrideSideW) {
    if (reservePx <= 0) return 0;
    const sideW = (typeof overrideSideW === "number" && overrideSideW >= 0) ? overrideSideW : currentSideW();
    const free = (Math.max(0, innerWidth - sideW) - currentColW()) / 2;
    return -Math.min(reservePx / 2, Math.max(0, free - 20));
  }
  function syncCollieTopThreadClearance(px) {
    const topEl = $("#v-collie .collie-top");
    if (!topEl?.style) return;
    if (px > 0) topEl.style.setProperty("--thread-top-pr", Math.round(px) + "px");
    else topEl.style.removeProperty("--thread-top-pr");
  }
  function stopCollieShiftRAF() {
    if (_collieShiftRAF && typeof cancelAnimationFrame === "function") { cancelAnimationFrame(_collieShiftRAF); _collieShiftRAF = 0; }
  }
  function clearCollieShiftInline() {
    stopCollieShiftRAF();
    $("#v-collie")?.classList?.remove("is-collie-gliding");
    for (const el of [$("#super-thread"), $("#super-working"), $("#super-composer")]) if (el?.style) el.style.transform = "";
  }
  function syncCollieLeftShift(mode, opts = {}) {
    const nextMode = mode === "notes" && isWideNotesViewport() ? "notes" : "none";
    const reserve = nextMode === "notes" ? 280 : 0;
    const targetX = reserve > 0 ? computeCollieShiftPx(reserve, opts.sideW) : 0;
    syncCollieTopThreadClearance(0);
    const prevMode = _collieShiftMode, prevTarget = _collieShiftTarget;
    _collieShiftMode = nextMode; _collieShiftTarget = targetX;
    const colEl = $("#v-collie"), els = [$("#super-thread"), $("#super-working"), $("#super-composer")].filter((e) => e?.style);
    const settle = () => { _collieShiftCur = targetX; colEl?.classList?.remove("is-collie-gliding"); for (const el of els) el.style.transform = ""; };
    const reduced = typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (!opts.immediate && !reduced && prevMode === nextMode && Math.abs(prevTarget - targetX) < 0.5 && _collieShiftRAF) return;
    const fromX = _collieShiftCur, delta = targetX - fromX;
    if (opts.immediate || prevMode === null || (prevMode === nextMode && Math.abs(prevTarget - targetX) < 0.5) || reduced || typeof requestAnimationFrame !== "function" || !els.length || Math.abs(delta) < 0.5) {
      stopCollieShiftRAF(); settle(); return;
    }
    stopCollieShiftRAF();
    const dur = 240, t0 = performance.now();
    colEl?.classList?.add("is-collie-gliding");
    const startTr = `translate3d(${fromX.toFixed(2)}px, 0, 0)`;
    for (const el of els) el.style.transform = startTr;
    let sync = true;
    const step = (now) => {
      if (sync) { _collieShiftRAF = 0; settle(); return; }
      const p = Math.min(1, Math.max(0, (now - t0) / dur));
      _collieShiftCur = fromX + delta * easeOutSilk(p);
      if (p >= 1) { _collieShiftRAF = 0; settle(); return; }
      const tr = `translate3d(${_collieShiftCur.toFixed(2)}px, 0, 0)`;
      for (const el of els) el.style.transform = tr;
      _collieShiftRAF = requestAnimationFrame(step);
    };
    _collieShiftRAF = requestAnimationFrame(step);
    sync = false;
  }
  function persistSidePanePref(next) {
    sidePanePref = normalizeSidePanePref(next) || "none";
    store.set("sidePane", sidePanePref);
    store.set("notesClosed", sidePanePref === "none");
  }
  function syncCollieTopHeight(measuredH) {
    if (!notesPane) return;
    let h = typeof measuredH === "number" && measuredH > 0 ? Math.round(measuredH) : Math.round($("#v-collie .collie-top")?.offsetHeight || 0);
    if (!h) return;
    if (isWideNotesViewport()) {
      const crewH = Math.round($("#crew")?.offsetHeight || 0);
      if (crewH > 0 && h > crewH) h -= crewH;
    }
    if (h !== _lastCollieTopH) { _lastCollieTopH = h; notesPane.style.setProperty("--collie-top-h", h + "px"); }
    if (toastHost?.children?.length > 0) syncToastTopOffset(toastHost);
  }
  function syncSection1MorePills() {
    const m = sidePaneActiveMode;
    if (npThreadsMoreEl) npThreadsMoreEl.hidden = m !== "threads" || notesExpanded || !_npHasExtraThreads;
    if (npTasksMoreEl) npTasksMoreEl.hidden = m !== "notes" || notesExpanded || !_npHasExtraTasks;
    if (npPinsMoreEl) npPinsMoreEl.hidden = m !== "pins" || notesExpanded || !_npHasExtraPins;
    if (npThreadsBarEl) npThreadsBarEl.hidden = m !== "threads" || !_npHasUnreadThreads;
  }
  function formatNotebookDate(isoDate) {
    const d = isoDate ? new Date(isoDate + "T00:00:00") : new Date();
    return Number.isNaN(d.getTime()) ? "" : tx("common.monthDay", "{m} 月 {d} 日", { m: d.getMonth() + 1, d: d.getDate() });
  }
  function formatNotebookTimerClock(nextRunIso) {
    const d = new Date(nextRunIso);
    if (Number.isNaN(d.getTime())) return "";
    const now = new Date(), hm = `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
    if (d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate()) return hm;
    const tmr = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
    if (d.getFullYear() === tmr.getFullYear() && d.getMonth() === tmr.getMonth() && d.getDate() === tmr.getDate()) return tx("common.tomorrowShort", "明 {hm}", { hm });
    return `${d.getMonth() + 1}/${d.getDate()} ${hm}`;
  }
  function formatNotebookTimerFreq(spec) {
    const k = String(spec || "").trim().split(/\s+/)[0];
    return k === "daily" ? tx("timer.modeDaily", "每天") : k === "weekdays" ? tx("timer.modeWeekdays", "工作日") : k === "weekly" ? tx("timer.modeWeekly", "每周") : k === "every" ? tx("timer.badgeEvery", "循环") : (k === "in" || k === "at") ? tx("timer.badgeOnce", "单次") : "";
  }
  const gmNotes = (sel) => {
    const b = notesOpen && gmSnap([npSecPlansEl, $("#np-sec-files"), $("#np-sec-timers")]);
    const w = b && sel && [...(npBodyEl?.querySelectorAll?.(sel) || [])].map((e) => [e, e.innerHTML]);
    return () => { if (!b) return; for (const [e, h] of w || []) if (!e.hidden && e.innerHTML !== h) gmIn(e, "is-gm-swap"); gmFlip(b, npBodyEl, 190); };
  };
  function syncNotebookRefSections() {
    for (const [key, sec, moreBtn, total, titleKey, titleDef] of [
      ["plans", npSecPlansEl, npPlansMoreEl, (notebookData?.plans || []).length, "notes.morePlansTitle", "展开查看全部 {n} 项目标"],
      ["files", $("#np-sec-files"), $("#np-files-more"), (notebookData?.artifacts || []).length, "notes.moreFilesTitle", "展开查看全部 {n} 个产物"],
      ["timers", $("#np-sec-timers"), $("#np-timers-more"), (notebookData?.timers || []).length, "notes.moreTimersTitle", "展开查看全部 {n} 条定时"],
    ]) {
      if (!sec) continue;
      const folded = notesFolded.has(key), refOpen = notesRefExpanded.has(key);
      sec.classList.toggle("is-folded", folded);
      sec.classList.toggle("is-ref-open", refOpen && !folded);
      sec.querySelector?.(`[data-np-fold="${key}"]`)?.setAttribute("aria-expanded", folded ? "false" : "true");
      if (key === "plans") {
        const showTree = !sec.hidden && refOpen && !folded;
        if (npPlansListEl) npPlansListEl.hidden = showTree;
        if (npPlansTreeEl) npPlansTreeEl.hidden = !showTree;
      }
      const rem = _npRefExtras[key] || 0;
      if (moreBtn) {
        const hideMore = folded || rem <= 0;
        moreBtn.hidden = hideMore;
        moreBtn.tabIndex = hideMore ? -1 : 0;
        moreBtn.setAttribute("aria-hidden", hideMore ? "true" : "false");
        moreBtn.setAttribute("aria-expanded", refOpen ? "true" : "false");
        if (!hideMore) {
          moreBtn.textContent = refOpen ? tx("notes.shrink", "收起") : `+${rem}`;
          moreBtn.title = refOpen ? tx("notes.shrink", "收起") : tx(titleKey, titleDef, { n: total });
        }
      }
      const inertVal = folded || !refOpen;
      for (const el of sec.querySelectorAll?.(".np-fold-more") || []) {
        if ("inert" in el && el.inert !== inertVal) el.inert = inertVal;
        el.setAttribute?.("aria-hidden", inertVal ? "true" : "false");
      }
    }
  }
  function renderNotebookSummaryStrip() {
    if (!npFootEl) return;
    const data = notebookData || {};
    const plans = Array.isArray(data.plans) ? data.plans : [];
    const files = Array.isArray(data.artifacts) ? data.artifacts : [];
    const timers = Array.isArray(data.timers) ? data.timers : [];
    const chips = [];
    if (plans.length > 0) {
      const done = data.okr?.counts ? (data.okr.counts.done || 0) : plans.filter((p) => p && (p.status === "done" || p.state === "done")).length;
      chips.push(`<button type="button" class="np-chip" data-np-chip="plans">${esc(tx("notes.footGoals", "目标"))} <b>${done}/${data.okr?.counts?.total || plans.length}</b> ${esc(tx("notes.footDone", "完成"))}</button>`);
    }
    chips.push(`<button type="button" class="np-chip" data-np-chip="files">${esc(tx("notes.footFiles", "产物"))} <b>${files.length}</b></button>`);
    if (timers.length > 0) {
      chips.push(`<button type="button" class="np-chip" data-np-chip="timers" title="${esc(timers[0].text || "")}">${esc(tx("notes.footTimer", "定时"))} <b>${esc(formatNotebookTimerClock(timers[0].next_run) || String(timers.length))}</b></button>`);
    }
    npFootEl.innerHTML = chips.join("");
  }
  function syncNotebookExpanded(opts = {}) {
    if (!notesPane) return;
    const exp = !!notesExpanded, wasExp = notesPane.classList.contains("is-expanded");
    notesPane.classList.toggle("is-expanded", exp);
    notesPane.setAttribute("data-expanded", exp ? "true" : "false");
    if (npExpBtn) {
      const lbl = exp ? tx("notes.shrink", "收起") : tx("notes.expand", "展开");
      npExpBtn.innerHTML = exp ? NP_ICON_SHRINK : NP_ICON_EXPAND;
      npExpBtn.title = lbl;
      npExpBtn.setAttribute("aria-label", lbl);
      npExpBtn.setAttribute("aria-pressed", exp ? "true" : "false");
    }
    if (npRefEl) npRefEl.hidden = exp;
    if (npFootEl) npFootEl.hidden = !exp;
    if (opts.animate && wasExp !== exp) gmIn(exp ? npFootEl : npRefEl, exp ? "is-strip-in" : "is-gm-item-in");
    for (const el of npSecTasksEl?.querySelectorAll?.(".np-fold-more") || []) {
      if ("inert" in el && el.inert !== !exp) el.inert = !exp;
      if (el.getAttribute?.("aria-hidden") !== (exp ? "false" : "true")) el.setAttribute?.("aria-hidden", exp ? "false" : "true");
    }
    syncSection1MorePills();
    for (const [id, active] of [["#np-threads-more", sidePaneActiveMode === "threads"], ["#np-tasks-more", sidePaneActiveMode === "notes"], ["#np-pins-more", sidePaneActiveMode === "pins"]]) {
      const pill = $(id);
      if (!pill) continue;
      const hiddenState = !active || exp || pill.hidden;
      pill.tabIndex = hiddenState ? -1 : 0;
      pill.setAttribute("aria-hidden", hiddenState ? "true" : "false");
    }
    syncNotebookRefSections();
  }
  function setNotesExpanded(next) {
    const want = !!next;
    threadsExpanded = want;
    if (!want) {
      if (typeof notesPinManage !== "undefined") notesPinManage = false;
      if (typeof notesPinQuery !== "undefined" && notesPinQuery) {
        notesPinQuery = "";
        const qEl = $("#np-pin-q");
        if (qEl) qEl.value = "";
      }
    }
    const changed = want !== notesExpanded;
    notesExpanded = want;
    syncNotebookExpanded({ animate: changed });
    if (typeof renderNotebookPins === "function") renderNotebookPins();
    if (changed && npBodyEl) npBodyEl.scrollTop = 0;
  }
  function toggleNotebookRefFold(key) {
    if (!NOTES_REF_KEYS.includes(key)) return;
    const snap = gmSnap([npSecPlansEl, $("#np-sec-files"), $("#np-sec-timers")]);
    const willFold = !notesFolded.has(key);
    willFold ? notesFolded.add(key) : notesFolded.delete(key);
    store.set("notesFold", [...notesFolded]);
    syncNotebookRefSections();
    if (!willFold) gmIn($(`#np-body-${key}`), "is-gm-item-in");
    gmFlip(snap, npBodyEl, 190);
  }
  function toggleNotebookRefExpand(key) {
    if (!NOTES_REF_KEYS.includes(key)) return;
    const snap = gmSnap([npSecPlansEl, $("#np-sec-files"), $("#np-sec-timers")]);
    notesFolded.delete(key);
    notesRefExpanded.has(key) ? notesRefExpanded.delete(key) : notesRefExpanded.add(key);
    syncNotebookRefSections();
    if (notesRefExpanded.has(key)) gmIn($(`#np-body-${key}`), "is-gm-swap");
    gmFlip(snap, npBodyEl, 190);
  }
  function pickCompactGoals(allPlans, limit = NOTES_COMPACT_PLANS) {
    const doing = [], ready = [], confirm = [], waiting = [];
    for (const p of allPlans) {
      if (!p) continue;
      if (p.status === "doing" || p.state === "doing") doing.push(p);
      else if (p.status !== "done") (p.state === "ready" ? ready : p.state === "confirm" ? confirm : waiting).push(p);
    }
    const active = [...doing, ...ready, ...confirm, ...waiting];
    return (active.length ? active : allPlans).slice(0, limit);
  }
  function planProgress(p) {
    if (!p) return 0;
    if (p.status === "done" || p.state === "done") return 1;
    if (typeof p.progress === "number" && Number.isFinite(p.progress)) return Math.max(0, Math.min(1, p.progress));
    const txt = `${p.title || ""} ${p.detail || ""} ${p.trigger_detail || ""}`;
    const pm = /(\d{1,3})\s*%/.exec(txt);
    if (pm) return Math.max(0.08, Math.min(0.95, Number(pm[1]) / 100));
    const rm = /(?:已完成|完成|已读|达成|进度|done|completed)\D{0,4}(\d{1,3})\s*\/\s*(\d{1,3})/i.exec(txt) || /(\d{1,3})\s*\/\s*(\d{1,3})\s*(?:项|条|个|本|次|步)/.exec(txt);
    if (rm && Number(rm[2]) > 0 && Number(rm[1]) <= Number(rm[2])) return Math.max(0.08, Math.min(0.95, Number(rm[1]) / Number(rm[2])));
    return (p.status === "doing" || p.state === "doing") ? 0.55 : p.state === "ready" ? 0.3 : 0;
  }
  function planRingSVG(p) {
    if (p && (p.status === "done" || p.state === "done")) {
      return '<svg class="np-ring" viewBox="0 0 12 12" aria-hidden="true"><circle cx="6" cy="6" r="5.25" fill="var(--fg-3)" stroke="none"/><path d="M3.8 6.1l1.5 1.5 2.9-3" stroke="var(--bg)" stroke-width="1.4" fill="none" stroke-linecap="round" stroke-linejoin="round"/></svg>';
    }
    const r = 4.75, c = 2 * Math.PI * r;
    return `<svg class="np-ring" viewBox="0 0 12 12" aria-hidden="true"><circle class="np-ring-tr" cx="6" cy="6" r="${r}"/><circle class="np-ring-fl" cx="6" cy="6" r="${r}" stroke-dasharray="${(c * planProgress(p)).toFixed(2)} ${c.toFixed(2)}"/></svg>`;
  }
  function planCueText(p) {
    if (!p) return "";
    if (p.trigger) return String(p.trigger);
    return p.status === "doing" ? tx("notes.planDoing", "推进中") : p.status === "done" ? tx("notes.planDone", "已完成") : p.state === "ready" ? tx("notes.planReady", "条件已就绪") : p.state === "confirm" ? tx("notes.planConfirm", "待确认") : "";
  }
  function setThreadsExpanded(next) { setNotesExpanded(next); }
  function renderNotebook() {
    clearTimeout(_notesIdlePreRenderTimer);
    _notesIdlePreRenderTimer = 0;
    if (!notesPane) return;
    const data = notebookData || { date: "", tasks: [], plans: [], okr: null, artifacts: [], timers: [] };
    const allTasks = Array.isArray(data.tasks) ? data.tasks : [];
    const allPlans = Array.isArray(data.plans) ? data.plans : [];
    const okr = data.okr && typeof data.okr === "object" ? data.okr : null;
    const allFiles = Array.isArray(data.artifacts) ? data.artifacts : [];
    const allTimers = Array.isArray(data.timers) ? data.timers : [];
    const renderKey = `${curLang()}|${data.date || ""}|${JSON.stringify(allTasks)}|${JSON.stringify(allPlans)}|${JSON.stringify(okr)}|${JSON.stringify(allFiles)}|${JSON.stringify(allTimers)}`;
    if (renderKey === _lastNotebookRenderKey) { syncNotebookExpanded(); return; }
    const done = _lastNotebookRenderKey && gmNotes(".np-list,.np-plans-groups,#np-plans-count");
    _lastNotebookRenderKey = renderKey;
    if (npDateEl) npDateEl.textContent = formatNotebookDate(data.date);
    const tasksCntEl = $("#np-tasks-cnt");
    if (tasksCntEl) tasksCntEl.textContent = allTasks.length > 0 ? String(allTasks.length) : "";

    const extraTasks = allTasks.slice(NOTES_COMPACT_TASKS);
    _npHasExtraTasks = extraTasks.length > 0;
    if (npTasksMoreEl && extraTasks.length > 0) {
      npTasksMoreEl.textContent = `+${extraTasks.length}`;
      npTasksMoreEl.title = tx("notes.moreTasksTitle", "展开查看全部 {n} 项", { n: allTasks.length });
    }
    const taskRowHTML = (tk) => {
      const dotCls = tk.tone === "attn" ? "is-attn" : tk.tone === "idle" ? "is-idle" : "";
      const noteHtml = tk.note ? `<div class="np-fold" style="--stagger: 35ms"><div class="np-fold-inner"><div class="np-item-note">${esc(tk.note)}</div></div></div>` : "";
      return `<li><button type="button" class="np-item" data-np-task="${esc(tk.id)}" data-np-entry="${esc(tk.entry_id || "")}" data-np-worker="${esc(tk.worker || "")}" data-np-title="${esc(tk.title || "")}" data-np-note="${esc(tk.note || "")}" data-np-path="${esc(tk.path || "")}" data-np-file-path="${esc(tk.file_path || "")}" title="${esc(tk.note ? tk.title + " · " + tk.note : tk.title)}"><div class="np-item-main"><span class="np-dot ${dotCls}" aria-hidden="true"></span><span class="np-item-title">${esc(tk.title)}</span></div>${noteHtml}</button></li>`;
    };
    const tasksListEl = $("#np-tasks-list");
    if (tasksListEl) {
      tasksListEl.innerHTML = allTasks.length
        ? allTasks.slice(0, NOTES_COMPACT_TASKS).map(taskRowHTML).join("") + (extraTasks.length ? `<li class="np-fold np-fold-more" style="--stagger: 65ms"><div class="np-fold-inner"><ul class="np-list">${extraTasks.map(taskRowHTML).join("")}</ul></div></li>` : "")
        : `<li class="np-empty">${esc(tx("notes.emptyTasks", "暂无进行中事项"))}</li>`;
    }

    const rawObjs = Array.isArray(okr?.objectives) ? okr.objectives.filter((o) => o && Array.isArray(o.items) && o.items.length > 0) : [];
    const planGroups = rawObjs.length ? rawObjs : (allPlans.length ? [{ id: "obj-all", title: "", line: 0, items: allPlans }] : []);
    const hasGoals = allPlans.length > 0;
    if (npSecPlansEl) npSecPlansEl.hidden = !hasGoals;
    const topPlans = hasGoals ? pickCompactGoals(allPlans, NOTES_COMPACT_PLANS) : [];
    _npRefExtras.plans = hasGoals ? Math.max(0, allPlans.length - topPlans.length) : 0;
    _npHasExtraPlans = _npRefExtras.plans > 0;
    const okrFilePath = okr?.file_path || "", okrDoneFilePath = okr?.done_file_path || "";
    if (npPlansCountEl) {
      const activeCnt = okr?.counts ? ((okr.counts.doing || 0) + (okr.counts.todo || 0)) : allPlans.filter((p) => p && p.status !== "done").length;
      const cnt = activeCnt > 0 ? activeCnt : (okr?.counts?.total || allPlans.length);
      npPlansCountEl.textContent = hasGoals && cnt > 0 ? String(cnt) : "";
    }
    const planRowHTML = (p) => {
      const st = p.state || (p.status === "done" ? "done" : p.status === "doing" ? "doing" : "waiting");
      const rowCls = st === "ready" ? " is-ready" : st === "confirm" ? " is-confirm" : st === "done" ? " is-done" : st === "doing" ? " is-doing" : "";
      const cue = planCueText(p);
      const fp = p.file_path || okrFilePath, lineNum = Number(p.line) > 0 ? String(Number(p.line)) : "";
      const aria = [p.title, cue].filter(Boolean).join(" · "), tip = [p.objective, p.title, p.trigger_detail || p.detail || cue].filter(Boolean).join(" · ");
      return `<li><button type="button" class="np-plan-row${rowCls}" data-np-plan="${esc(p.id || "")}" data-np-file-path="${esc(fp)}" data-np-anchor-kind="item" data-np-anchor-title="${esc(p.title || "")}" data-np-anchor-obj="${esc(p.objective || "")}" data-np-anchor-line="${esc(lineNum)}" aria-label="${esc(aria)}" title="${esc(tip)}"><div class="np-plan-main">${planRingSVG(p)}<span class="np-plan-title">${esc(p.title)}</span>${cue ? `<span class="np-plan-cue">${esc(cue)}</span>` : "<span></span>"}</div></button></li>`;
    };
    if (npPlansListEl) npPlansListEl.innerHTML = topPlans.length ? topPlans.map(planRowHTML).join("") : `<li class="np-empty">${esc(tx("notes.emptyPlans", "暂无目标"))}</li>`;
    if (npPlansGroupsEl) {
      npPlansGroupsEl.innerHTML = planGroups.map((g) => {
        const objLine = Number(g.line) > 0 ? String(Number(g.line)) : "", objFp = okrFilePath || g.items?.[0]?.file_path || "";
        const cntSpan = `<span class="np-okr-obj-cnt">${g.items.filter((it) => it && (it.status === "done" || it.state === "done")).length}/${g.items.length}</span>`;
        const headHtml = g.title
          ? (objFp
            ? `<h4 class="np-okr-obj"><button type="button" class="np-okr-obj-btn" data-np-okr-obj="${esc(g.id || "")}" data-np-file-path="${esc(objFp)}" data-np-anchor-kind="heading" data-np-anchor-title="${esc(g.title)}" data-np-anchor-line="${esc(objLine)}" title="${esc(g.title)}"><span class="np-okr-obj-txt">${esc(g.title)}</span>${cntSpan}</button></h4>`
            : `<h4 class="np-okr-obj" title="${esc(g.title)}"><span class="np-okr-obj-txt">${esc(g.title)}</span>${cntSpan}</h4>`)
          : "";
        return `<div class="np-okr-group">${headHtml}<ul class="np-list" role="list">${g.items.map(planRowHTML).join("")}</ul></div>`;
      }).join("");
    }
    if (npPlansFootEl) {
      if (okr?.exists && okrFilePath) {
        const parts = [`<button type="button" class="np-plan-src-link" data-np-okr-open data-np-file-path="${esc(okrFilePath)}" title="${esc(okrFilePath)}">${esc(tx("notes.plansFile", "okr.md"))}</button>`];
        if (okr.done_exists && okrDoneFilePath) parts.push(`<span class="np-plan-foot-sep" aria-hidden="true">·</span><button type="button" class="np-plan-src-link" data-np-okr-open data-np-file-path="${esc(okrDoneFilePath)}" title="${esc(okrDoneFilePath)}">${esc(tx("notes.plansArchive", "已归档"))} okr-done.md</button>`);
        npPlansFootEl.innerHTML = parts.join(""); npPlansFootEl.hidden = false;
      } else { npPlansFootEl.innerHTML = ""; npPlansFootEl.hidden = true; }
    }

    const extraFiles = allFiles.slice(NOTES_COMPACT_FILES);
    _npRefExtras.files = extraFiles.length;
    const filesCntEl = $("#np-files-count");
    if (filesCntEl) filesCntEl.textContent = allFiles.length > 0 ? String(allFiles.length) : "";
    const fileRowHTML = (f) => {
      const ext = String(f.ext || "").toLowerCase(), sub = [f.name, f.at ? hhmm(f.at) : ""].filter(Boolean).join(" · ");
      const subHtml = sub ? `<div class="np-fold" style="--stagger: 50ms"><div class="np-fold-inner"><div class="np-file-sub">${esc(sub)}</div></div></div>` : "";
      return `<li><button type="button" class="np-file" data-np-file="${esc(f.path)}" title="${esc(f.path)}"><div class="np-file-main"><svg class="np-file-ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/></svg><span class="np-file-title">${esc(f.title || f.name)}</span><span class="np-file-ext${ext === "html" || ext === "htm" ? " is-html" : ""}">${esc(ext.toUpperCase())}</span></div>${subHtml}</button></li>`;
    };
    const filesListEl = $("#np-files-list");
    if (filesListEl) {
      filesListEl.innerHTML = allFiles.length
        ? allFiles.slice(0, NOTES_COMPACT_FILES).map(fileRowHTML).join("") + (extraFiles.length ? `<li class="np-fold np-fold-more" style="--stagger: 85ms"><div class="np-fold-inner"><ul class="np-list">${extraFiles.map(fileRowHTML).join("")}</ul></div></li>` : "")
        : `<li class="np-empty">${esc(tx("notes.emptyFiles", "今日暂无新产物"))}</li>`;
    }

    const extraTimers = allTimers.slice(NOTES_COMPACT_TIMERS);
    _npRefExtras.timers = extraTimers.length;
    const timersCntEl = $("#np-timers-count");
    if (timersCntEl) timersCntEl.textContent = allTimers.length > 0 ? String(allTimers.length) : "";
    const timerRowHTML = (tm) => {
      const clk = formatNotebookTimerClock(tm.next_run), freq = formatNotebookTimerFreq(tm.spec);
      return `<li class="np-timer" title="${esc((clk ? clk + " " : "") + tm.text)}"><span class="np-timer-at">${esc(clk)}</span><span class="np-timer-txt">${esc(tm.text)}</span>${freq ? `<span class="np-timer-freq">${esc(freq)}</span>` : "<span></span>"}</li>`;
    };
    const timersListEl = $("#np-timers-list");
    if (timersListEl) {
      timersListEl.innerHTML = allTimers.length
        ? allTimers.slice(0, NOTES_COMPACT_TIMERS).map(timerRowHTML).join("") + (extraTimers.length ? `<li class="np-fold np-fold-more" style="--stagger: 105ms"><div class="np-fold-inner"><ul class="np-list">${extraTimers.map(timerRowHTML).join("")}</ul></div></li>` : "")
        : `<li class="np-empty">${esc(tx("notes.emptyTimers", "暂无待跑定时"))}</li>`;
    }

    renderNotebookSummaryStrip();
    syncNotebookExpanded();
    if (done) done();
  }

  let _noNotesAnimRAF = 0, _notesClosingTimer = 0;
  function clearNotesPendingTimers() {
    clearTimeout(_notesReturnAnimTimer); _notesReturnAnimTimer = 0;
    clearTimeout(_notesDeferredRenderTimer); _notesDeferredRenderTimer = 0;
  }
  function syncNotebookVisibility(opts = {}) {
    const col = $("#v-collie");
    if (!col || !notesPane) return;
    const immediate = !!opts.immediate, appEl = $("#app");
    const blockedByDrawer = !!(activeThreadRoot || activeWorkerKey || appEl?.classList?.contains("has-drawer") || appEl?.classList?.contains("has-file") || appEl?.classList?.contains("has-thread") || appEl?.classList?.contains("has-worker"));
    const blockedByPopover = hasTopRightOverlay();
    if (view !== "collie" && isWideNotesViewport()) {
      sidePaneOverlay = ""; notesOpen = false;
      document.body?.classList?.toggle("collie-has-notes", false);
      return;
    }
    const prevMode = notesPane.getAttribute("data-side-mode") || sidePaneActiveMode;
    let wantOpen = false, keepSlot = false;
    if (view === "collie" && !blockedByDrawer) {
      if (isWideNotesViewport()) {
        sidePaneOverlay = ""; keepSlot = sidePanePref !== "none"; wantOpen = keepSlot && !blockedByPopover;
        if (sidePanePref !== "none") sidePaneActiveMode = normalizeNotesTab(sidePanePref);
      } else {
        if (blockedByPopover) sidePaneOverlay = "";
        wantOpen = keepSlot = !!sidePaneOverlay;
        if (sidePaneOverlay) sidePaneActiveMode = normalizeNotesTab(sidePaneOverlay);
      }
    } else sidePaneOverlay = "";
    const wasHidden = notesPane.classList.contains("is-hidden"), hadNotes = col.classList.contains("has-notes");
    const stateUnchanged = (wasHidden === !wantOpen) && (hadNotes === keepSlot), modeChanged = prevMode !== sidePaneActiveMode;
    if (stateUnchanged && !modeChanged && !wantOpen && !opts.force) { notesOpen = false; return; }
    if (immediate && !stateUnchanged) {
      col.classList.add("no-notes-anim");
      if (_noNotesAnimRAF && typeof cancelAnimationFrame === "function") { cancelAnimationFrame(_noNotesAnimRAF); _noNotesAnimRAF = 0; }
    }
    const mode = normalizeNotesTab(sidePaneActiveMode);
    sidePaneActiveMode = mode;
    const wideNotes = isWideNotesViewport();
    const preSideW = (typeof opts.sideW === "number" && opts.sideW >= 0) ? opts.sideW : (view === "collie" && !blockedByDrawer && keepSlot && wideNotes ? currentSideW() : -1);
    notesOpen = wantOpen;
    if (hadNotes !== keepSlot) col.classList.toggle("has-notes", keepSlot);
    if (keepSlot || wideNotes || immediate) {
      if (_notesClosingTimer) { clearTimeout(_notesClosingTimer); _notesClosingTimer = 0; }
      col.classList.remove("is-notes-closing");
    } else if (hadNotes && !keepSlot && !wideNotes) {
      if (_notesClosingTimer) clearTimeout(_notesClosingTimer);
      col.classList.add("is-notes-closing");
      _notesClosingTimer = setTimeout(() => { _notesClosingTimer = 0; col.classList.remove("is-notes-closing"); }, 280);
    }
    const wantBodyNotes = keepSlot && wideNotes;
    if (document.body?.classList?.contains("collie-has-notes") !== wantBodyNotes) {
      document.body?.classList?.toggle("collie-has-notes", wantBodyNotes);
      if (toastHost?.children?.length > 0) syncToastTopOffset(toastHost);
    }
    const shiftMode = view === "collie" && !blockedByDrawer && keepSlot ? "notes" : "none";
    if (opts.deferShift) {
      _collieShiftMode = shiftMode;
      _collieShiftTarget = shiftMode === "notes" && wideNotes ? computeCollieShiftPx(280, preSideW) : 0;
    } else syncCollieLeftShift(shiftMode, { immediate: immediate || view !== "collie" || blockedByDrawer, sideW: preSideW });
    if (wasHidden !== !wantOpen) {
      notesPane._slideSettleAt = (!immediate && wantOpen) ? performance.now() + 280 : 0;
      if (innerWidth <= 760) {
        if (immediate) { clearSheetWillChange(notesPane); if (notesScrim) clearSheetWillChange(notesScrim); }
        else { promoteSheetWillChange(notesPane, "transform", 320); if (notesScrim) promoteSheetWillChange(notesScrim, "opacity", 320); }
      }
      notesPane.classList.toggle("is-handoff-in", !!(wantOpen && opts.fromDrawerClose && !immediate));
      notesPane.classList.toggle("is-hidden", !wantOpen);
      if (!wantOpen) { clearNotesPendingTimers(); notesPane.classList.remove("is-return-in"); }
    } else if (!wantOpen) {
      notesPane._slideSettleAt = 0; clearNotesPendingTimers(); notesPane.classList.remove("is-handoff-in", "is-return-in");
    }
    notesPane.setAttribute("data-side-mode", mode);
    notesPane.setAttribute("aria-label", mode === "threads" ? tx("notes.titleThreads", "小本本 · 话题") : mode === "pins" ? tx("notes.titlePins", "小本本 · 钉住") : tx("notes.title", "小本本"));
    if (!wantOpen) {
      if (typeof notesPinManage !== "undefined") notesPinManage = false;
      const ae = document.activeElement;
      if (ae && notesPane.contains?.(ae) && typeof ae.blur === "function") ae.blur();
    }
    notesPane.setAttribute("aria-hidden", wantOpen ? "false" : "true");
    if ("inert" in notesPane) notesPane.inert = !wantOpen;
    const tabMap = { threads: ["np-tab-threads", npTabThreadsBtn, npPanelThreadsEl], notes: ["np-tab-notes", npTabNotesBtn, npPanelTasksEl], pins: ["np-tab-pins", npTabPinsBtn, npPanelPinsEl] };
    npSecTasksEl?.setAttribute("aria-labelledby", tabMap[mode][0]);
    for (const k of NOTES_TABS) {
      const [, btn, panel] = tabMap[k];
      const on = k === mode;
      if (btn) { btn.classList.toggle("on", on); btn.setAttribute("aria-selected", on ? "true" : "false"); btn.tabIndex = on ? 0 : -1; }
      if (panel) panel.hidden = !on;
    }
    const swapDone = opts.animateModeSwap && modeChanged && !wasHidden && !immediate && wantOpen && gmNotes();
    if (npHeadEl) npHeadEl.title = tx("notes.headTitle", "点击空白处切换紧凑或展开");
    if (notesBtn) {
      notesBtn.classList.toggle("on", wantOpen);
      notesBtn.classList.toggle("is-card-open", wantOpen);
      notesBtn.setAttribute("aria-pressed", wantOpen ? "true" : "false");
      notesBtn.setAttribute("aria-hidden", wantOpen ? "true" : "false");
      notesBtn.tabIndex = wantOpen ? -1 : 0;
      if (wantOpen && document.activeElement === notesBtn && typeof notesBtn.blur === "function") notesBtn.blur();
    }
    if (wantOpen) {
      if (wideNotes && !col.hidden && !col.classList.contains("is-parked") && _lastCollieTopH <= 0) syncCollieTopHeight();
      renderNotebook();
      if (mode === "threads") renderCollieThreadsMenu();
      if (typeof renderNotebookPins === "function") renderNotebookPins();
      if (opts.animateModeSwap && modeChanged && !wasHidden && !immediate) {
        const incoming = tabMap[mode][2];
        for (const k of NOTES_TABS) if (k !== mode) tabMap[k][2]?.classList?.remove("is-mode-entering");
        if (incoming) {
          clearTimeout(_npModeAnimTimer);
          incoming.classList.remove("is-mode-entering"); void incoming.offsetWidth; incoming.classList.add("is-mode-entering");
          _npModeAnimTimer = setTimeout(() => { _npModeAnimTimer = 0; incoming.classList.remove("is-mode-entering"); }, 170);
        }
        if (swapDone) swapDone();
      }
    }
    syncNotebookExpanded();
    if (!wantOpen && !wasHidden) flushPendingUnreadAnchor();
    if (immediate && !stateUnchanged) {
      if (typeof requestAnimationFrame === "function") {
        _noNotesAnimRAF = requestAnimationFrame(() => { _noNotesAnimRAF = requestAnimationFrame(() => { _noNotesAnimRAF = 0; col.classList.remove("no-notes-anim"); }); });
      } else col.classList.remove("no-notes-anim");
    }
  }
  function switchNotebookTab(nextTab) {
    const mode = normalizeNotesTab(nextTab);
    if (sidePaneActiveMode === mode && notesOpen) return;
    sidePaneActiveMode = mode;
    if (typeof notesPinManage !== "undefined") notesPinManage = false;
    if (isWideNotesViewport()) persistSidePanePref(mode);
    else sidePaneOverlay = mode;
    if (mode === "notes") loadNotebook(false);
    else if (mode === "threads") { const entries = chatEntries(); renderCollieThreadsMenu(computeReplyThreads(entries), entries); }
    syncNotebookVisibility({ animateModeSwap: true });
    if (npBodyEl) npBodyEl.scrollTop = 0;
  }
  let _notesDeferredRenderTimer = 0, _notesIdlePreRenderTimer = 0;
  async function loadNotebook(force = false) {
    if (notebookFetching && !force) return;
    notebookFetching = true;
    try {
      const r = await api("/api/super/notebook");
      if (r && typeof r === "object") {
        notebookData = r;
        if (notesOpen) {
          const remain = notesPane?._slideSettleAt ? (notesPane._slideSettleAt - performance.now()) : 0;
          if (remain > 16 && _lastNotebookRenderKey) {
            clearTimeout(_notesDeferredRenderTimer);
            _notesDeferredRenderTimer = setTimeout(() => { _notesDeferredRenderTimer = 0; if (notesOpen) renderNotebook(); }, Math.min(300, Math.ceil(remain)));
          } else renderNotebook();
        } else if (notesPane && !isWideNotesViewport()) {
          clearTimeout(_notesIdlePreRenderTimer);
          _notesIdlePreRenderTimer = setTimeout(() => { _notesIdlePreRenderTimer = 0; if (!notesOpen && notebookData && view === "collie") renderNotebook(); }, 120);
        }
      }
    } catch {} finally { notebookFetching = false; }
  }
  function scheduleNotebookRefresh(sig = "") {
    if (!notesOpen) return;
    if (sig && sig === notebookLastRefreshSig && notebookData) return;
    if (sig) notebookLastRefreshSig = sig;
    if (notebookRefreshTimer) return;
    notebookRefreshTimer = setTimeout(() => { notebookRefreshTimer = 0; if (view === "collie" && notesOpen) loadNotebook(false); }, 2500);
  }
  function openFromNotebook(fn) {
    const ret = captureNotesReturnTo();
    if (!isWideNotesViewport()) sidePaneOverlay = "";
    fn(ret);
  }
  notesBtn?.addEventListener("click", () => {
    if (view !== "collie") return;
    clearDrawerReturnStack({ syncHistory: true });
    if (notesOpen) {
      if (isWideNotesViewport()) persistSidePanePref("none");
      else sidePaneOverlay = "";
      syncNotebookVisibility();
      return;
    }
    closeAllColliePopovers();
    const targetMode = normalizeNotesTab(sidePaneActiveMode);
    if (isWideNotesViewport()) persistSidePanePref(targetMode);
    else sidePaneOverlay = targetMode;
    loadNotebook(true);
    const hadThread = !!activeThreadRoot, hadWorker = !!activeWorkerKey, hadFile = !!$("#app")?.classList?.contains("has-file");
    if (hadThread || hadWorker || hadFile) {
      if (targetMode === "threads") { const entries = chatEntries(); renderCollieThreadsMenu(computeReplyThreads(entries), entries); }
      if (hadThread) closeThreadDrawer({ rerender: true, dismissAll: true });
      if (hadWorker) closeWorkerDrawer({ dismissAll: true });
      if (hadFile) closeFilePane({ dismissAll: true });
    } else syncNotebookVisibility();
  });
  const hideNotebookFromCard = (ev) => {
    ev?.stopPropagation?.();
    if (isWideNotesViewport()) persistSidePanePref("none");
    else sidePaneOverlay = "";
    syncNotebookVisibility();
  };
  $("#np-close")?.addEventListener("click", hideNotebookFromCard);
  npExpBtn?.addEventListener("click", (ev) => { ev.preventDefault(); ev.stopPropagation(); setNotesExpanded(!notesExpanded); });
  notesScrim?.addEventListener("click", hideNotebookFromCard);
  bindDrawerSheetDrag(
    notesPane,
    notesScrim,
    [$("#np-handle"), npHeadEl],
    () => notesOpen && !isWideNotesViewport(),
    () => { fileNavStack = []; clearDrawerReturnStack({ syncHistory: true }); hideNotebookFromCard(); },
    { scrollAreas: [$("#np-body")] },
  );
  for (const [k, btn] of [["threads", npTabThreadsBtn], ["notes", npTabNotesBtn], ["pins", npTabPinsBtn]]) {
    btn?.addEventListener("click", (ev) => { ev.preventDefault(); ev.stopPropagation(); switchNotebookTab(k); });
  }
  npTabsEl?.addEventListener("keydown", (ev) => {
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(ev.key)) return;
    ev.preventDefault();
    const cur = NOTES_TABS.indexOf(normalizeNotesTab(sidePaneActiveMode));
    const nextTab = NOTES_TABS[ev.key === "Home" ? 0 : ev.key === "End" ? NOTES_TABS.length - 1 : (cur + (ev.key === "ArrowRight" ? 1 : -1) + NOTES_TABS.length) % NOTES_TABS.length];
    switchNotebookTab(nextTab);
    ({ threads: npTabThreadsBtn, notes: npTabNotesBtn, pins: npTabPinsBtn })[nextTab]?.focus?.();
  });
  notesPane?.addEventListener("keydown", (ev) => {
    if ((ev.key !== "ArrowDown" && ev.key !== "ArrowUp") || ev.target?.matches?.("[role=tab], input, textarea")) return;
    const rows = [...(notesPane.querySelectorAll?.(".th-pop-item, .np-item, .np-pin-row, .np-plan-row, .np-file") || [])].filter((el) => el.offsetParent !== null);
    if (!rows.length) return;
    const i = rows.indexOf(ev.target?.closest?.(".th-pop-item, .np-item, .np-pin-row, .np-plan-row, .np-file"));
    const next = rows[ev.key === "ArrowDown" ? Math.min(rows.length - 1, i + 1) : Math.max(0, i < 0 ? 0 : i - 1)];
    if (next) { ev.preventDefault(); next.focus?.(); }
  });
  notesPane?.addEventListener("click", (ev) => {
    if (ev.target.closest("#np-close, #np-handle, #np-exp-btn, #np-pin-filter, #np-pin-q, [data-np-pin-manage], [data-unpin], [data-goto-pin]")) return;
    const tabBtn = ev.target.closest("[data-np-tab]");
    if (tabBtn) { ev.preventDefault(); ev.stopPropagation(); switchNotebookTab(tabBtn.dataset.npTab); return; }
    if (ev.target.closest("#np-tabs, [data-th-pick], [data-th-read-all], [data-th-inactive-toggle]")) return;
    const chip = ev.target.closest("[data-np-chip]");
    if (chip) {
      ev.preventDefault(); ev.stopPropagation();
      const k = chip.dataset.npChip;
      if (k) { notesFolded.delete(k); store.set("notesFold", [...notesFolded]); }
      setNotesExpanded(false);
      if (k && typeof requestAnimationFrame === "function") {
        requestAnimationFrame(() => {
          const sec = $(`#np-sec-${k}`);
          if (sec && npBodyEl) {
            const top = Math.max(0, (sec.offsetTop || 0) - 8);
            if (typeof npBodyEl.scrollTo === "function") npBodyEl.scrollTo({ top, behavior: prefersReducedMotion() ? "auto" : "smooth" });
            else npBodyEl.scrollTop = top;
          }
        });
      }
      return;
    }
    const foldBtn = ev.target.closest("[data-np-fold]");
    if (foldBtn) { ev.preventDefault(); ev.stopPropagation(); toggleNotebookRefFold(foldBtn.dataset.npFold); return; }
    const refMoreBtn = ev.target.closest("[data-np-ref-more]");
    if (refMoreBtn) { ev.preventDefault(); ev.stopPropagation(); toggleNotebookRefExpand(refMoreBtn.dataset.npRefMore); return; }
    const planBtn = ev.target.closest("[data-np-plan], [data-np-okr-obj], [data-np-okr-open]");
    if (planBtn) {
      ev.preventDefault(); ev.stopPropagation();
      const fp = planBtn.dataset.npFilePath || notebookData?.okr?.file_path || "";
      if (fp) {
        openFromNotebook((ret) => {
          const anchorTitle = String(planBtn.dataset.npAnchorTitle || "").trim(), anchorLine = Number(planBtn.dataset.npAnchorLine) || 0;
          const anchor = (anchorTitle || anchorLine > 0) ? { kind: String(planBtn.dataset.npAnchorKind || "").trim() || "item", title: anchorTitle, objective: String(planBtn.dataset.npAnchorObj || "").trim(), line: anchorLine } : null;
          const openOpts = {};
          if (ret) openOpts.returnTo = ret;
          if (anchor) openOpts.anchor = anchor;
          openFile(fp, Object.keys(openOpts).length ? openOpts : undefined);
        });
      }
      return;
    }
    const fBtn = ev.target.closest("[data-np-file]");
    if (fBtn) {
      ev.preventDefault();
      const fp = fBtn.dataset.npFile;
      if (fp) {
        if (IMG_EXT.test(fp)) {
          const { items, index } = collectNotebookImageGallery(fp, fBtn.closest?.("#np-files-list") || $("#np-files-list"));
          if (items.length) openLightbox(items, index);
          return;
        }
        openFromNotebook((ret) => openFile(fp, ret ? { returnTo: ret } : undefined));
      }
      return;
    }
    const tBtn = ev.target.closest("[data-np-task]");
    if (tBtn) {
      ev.preventDefault();
      const { npEntry: entryId = "", npWorker: worker = "", npTitle: taskTitle = "", npNote: taskNote = "", npPath: taskPath = "" } = tBtn.dataset;
      const taskFilePath = tBtn.dataset.npFilePath || (/^(?:~\/|\/)/.test(taskPath) ? taskPath : "");
      if (worker) { openFromNotebook((ret) => openWorkerDrawer({ worker, title: taskTitle, note: taskNote, entryId, taskPath, ...(ret ? { returnTo: ret } : {}) })); return; }
      if (taskFilePath) { openFromNotebook((ret) => openFile(taskFilePath, ret ? { returnTo: ret } : undefined)); return; }
      if (!isWideNotesViewport()) sidePaneOverlay = "";
      clearDrawerReturnStack({ syncHistory: false });
      if (!isWideNotesViewport()) syncNotebookVisibility();
      if (entryId) jumpToEntry(entryId);
      else { autoTab = "memory"; store.set("autoTab", "memory"); location.hash = "#/auto"; }
      return;
    }
    if (ev.target.closest("[data-np-expand]")) { ev.preventDefault(); setNotesExpanded(true); return; }
    if (!isWideNotesViewport()) return;
    const sel = window.getSelection?.();
    if (sel && !sel.isCollapsed && typeof notesPane.contains === "function" && notesPane.contains(sel.anchorNode)) return;
    ev.preventDefault();
    setNotesExpanded(!notesExpanded);
  });
  document.addEventListener("keydown", (ev) => {
    if (ev.key !== "Escape" || !notesOpen || superSearchOpen || document.querySelector("dialog[open]")) return;
    if (typeof notesPinQuery !== "undefined" && notesPinQuery) {
      notesPinQuery = "";
      const qEl = $("#np-pin-q"); if (qEl) qEl.value = "";
      if (typeof renderNotebookPins === "function") renderNotebookPins();
      return;
    }
    if (typeof notesPinManage !== "undefined" && notesPinManage) {
      notesPinManage = false;
      if (typeof renderNotebookPins === "function") renderNotebookPins();
      return;
    }
    if (!isWideNotesViewport()) { sidePaneOverlay = ""; syncNotebookVisibility(); }
    else if (notesExpanded) setNotesExpanded(false);
  });
  if (typeof ResizeObserver === "function") {
    const collieTopEl = $("#v-collie .collie-top");
    if (collieTopEl) new ResizeObserver((entries) => {
      if (isLayoutGliding()) return;
      syncCollieTopHeight(entries?.[0]?.borderBoxSize?.[0]?.blockSize || entries?.[0]?.contentRect?.height || 0);
    }).observe(collieTopEl);
  }
  let lastLayoutResizeW = innerWidth;
  window.addEventListener("resize", () => {
    const wChanged = innerWidth !== lastLayoutResizeW;
    lastLayoutResizeW = innerWidth;
    if (!wChanged && !activeWorkerKey && (!pane || pane.hidden)) return;
    finishDrawerGlide(true); finishSideGlide(true);
    if (view === "collie" && wChanged) { clearCollieShiftInline(); syncCollieTopHeight(); syncNotebookVisibility({ immediate: true }); }
    if (wChanged) {
      const histSyncNow = isDrawerHistorySyncEnabled();
      if (histSyncNow !== drawerHistorySyncActive) { drawerHistorySyncActive = histSyncNow; if (!histSyncNow) drawerHistoryGen++; }
      syncDrawerBackButtons();
    }
    const desktopMode = isDesktopDrawerViewport();
    if (!desktopMode) for (const el of [pane, tdDrawer, wdDrawer]) if (el?.style) el.style.width = "";
    if (pane && !pane.hidden) { if (desktopMode) setFileW(unifiedDrawerW()); syncFileWidenUI(); }
    if (activeWorkerKey) { if (wChanged) applyWorkerWidth(); if (curWdMode() === "screen") fitWdTerm(); }
  }, { passive: true });
