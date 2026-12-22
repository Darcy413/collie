  // ───────────────────────────── agents in other terminals (outside herdr)
  let ext = [], _localExt = [], extTimer, extStream = null, extCur = null, _lastExtSig = "", _lastExtRenderAt = 0;
  function sessionListSig(list) {
    if (!list || !list.length) return "0";
    let out = String(list.length);
    for (let i = 0; i < list.length; i++) {
      const e = list[i];
      if (!e) continue;
      out += `|${e.id || ""}:${e.live ? 1 : 0}:${e.status || ""}:${e.label || ""}:${e.title || ""}:${e.updated || e.ended || e.started || ""}`;
    }
    return out;
  }
  let externalLoad = null, _lastExtOkAt = 0;
  function loadExternal(opts = {}) {
    if (opts?.minIntervalMs > 0 && _lastExtOkAt > 0 && (Date.now() - _lastExtOkAt) < opts.minIntervalMs) {
      return externalLoad || Promise.resolve();
    }
    if (!externalLoad) {
      externalLoad = refreshExternal().finally(() => { externalLoad = null; });
    }
    return externalLoad;
  }
  async function refreshExternal() {
    if (document.hidden && ext.length) return;
    let localChanged = false;
    try {
      const r = await api("/api/external", { etagKey: "external" });
      _lastExtOkAt = Date.now();
      if (r && !r._notModified) {
        _localExt = Array.isArray(r.sessions) ? r.sessions : [];
        localChanged = true;
      }
    } catch { return; }
    if (!localChanged && !hubs.length && _lastExtSig) {
      const now = Date.now();
      if (now - _lastExtRenderAt >= 30000) {
        _lastExtRenderAt = now;
        renderExt();
      }
      return;
    }
    const nextExt = _localExt.concat(...await fromHubs("/api/external", "ext"));
    const sig = sessionListSig(nextExt);
    const now = Date.now();
    ext = nextExt;
    if (sig !== _lastExtSig || now - _lastExtRenderAt >= 30000) {
      _lastExtSig = sig;
      _lastExtRenderAt = now;
      renderExt();
    }
    if (view === "ext") renderExtHead();
  }

  // Merged peer hub lists; offline hubs retain last snapshot.
  async function fromHubs(path, field) {
    return Promise.all(hubs.map(async (h) => {
      const r = remote.get(h.key);
      if (!r) return [];
      if (!r.online) return (r[field] = []);
      try {
        const d = await api(path, { hub: h });
        r[field] = (d.sessions || []).map((e) => ({ ...tagIds(e, h.key), id: tagged(e.id, h.key), hub: h.key }));
      } catch {}
      return r[field] || [];
    }));
  }

  // ───────────────────────────── ended sessions: read them, continue them
  let hist = [], _localHist = [], _lastHistSig = "", _lastHistRenderAt = 0;
  function ensureHistoryLoaded() {
    if (!hist.length && !_lastHistSig && typeof loadHistory === "function") loadHistory();
  }
  let _histIndexCache = { ref: null, len: -1, byName: new Map(), bySession: new Map(), bySessionLoose: new Map(), byId: new Map(), routers: [] };
  const transcriptKey = (s) => JSON.stringify([s.hub || "", s.machine || "", normTranscriptKind(s.kind), s.session]);
  const transcriptLooseKey = (s) => JSON.stringify([s.hub || "", s.machine || "", s.session]);
  function getHistIndex() {
    const arr = hist || [];
    if (_histIndexCache.ref === arr && _histIndexCache.len === arr.length) return _histIndexCache;
    const byName = new Map();
    const bySession = new Map();
    const bySessionLoose = new Map();
    const byId = new Map();
    const routers = [];
    for (let i = 0; i < arr.length; i++) {
      const h = arr[i];
      if (!h) continue;
      const endedMs = +new Date(h.ended) || 0;
      const item = { h, endedMs };
      if (h.id) byId.set(h.id, h);
      if (h.session) {
        for (const [m, k] of [[bySession, transcriptKey(h)], [bySessionLoose, transcriptLooseKey(h)]]) {
          const prev = m.get(k);
          if (!prev || endedMs >= (+new Date(prev.ended) || 0)) m.set(k, h);
        }
      }
      if (h.name === ROUTER) routers.push(item);
      if (h.name) {
        let list = byName.get(h.name);
        if (!list) { list = []; byName.set(h.name, list); }
        list.push(item);
      }
    }
    _histIndexCache = { ref: arr, len: arr.length, byName, bySession, bySessionLoose, byId, routers };
    return _histIndexCache;
  }
  // First ended session named `name` that ended at/after `at` (or closest to `scope.ended_at` on minor skew).
  const workerHist = (name, at, scope = null, requireEmptySession = false) => {
    if (!name) return null;
    const list = getHistIndex().byName.get(name);
    if (!list || !list.length) return null;
    const t = +new Date(at) || 0;
    const endedHint = scope ? (+new Date(scope.ended_at || scope.updated_at || 0) || 0) : 0;
    let best = null, bestMs = Infinity;
    let nearBest = null, nearDiff = 2 * 60e3;
    for (let i = 0; i < list.length; i++) {
      const item = list[i];
      if (requireEmptySession && item.h.session) continue;
      if (scope && ((item.h.hub || "") !== (scope.hub || "") || (item.h.machine || "") !== (scope.machine || ""))) continue;
      if (item.endedMs >= t && item.endedMs < bestMs) { best = item.h; bestMs = item.endedMs; }
      if (endedHint > 0 && item.endedMs > 0) {
        const d = Math.abs(item.endedMs - endedHint);
        if (d <= nearDiff) { nearBest = item.h; nearDiff = d; }
      }
    }
    return best || nearBest;
  };
  function archiveForWorker(w) {
    if (!w) return null;
    const idx = getHistIndex();
    if (w.hist_id) {
      const byId = idx.byId.get(w.hist_id);
      if (byId && (!w.session || !byId.session || byId.session === w.session)) return byId;
    }
    if (w.session) {
      return idx.bySession.get(transcriptKey(w))
        || idx.bySessionLoose.get(transcriptLooseKey(w))
        || workerHist(w.name, w.created_at, w, true);
    }
    return workerHist(w.name, w.created_at, w, false);
  }
  // Ended Collie session closest to a legacy handover/dream line.
  const routerHist = (at) => {
    const t = +new Date(at);
    if (!t) return null;
    const routers = getHistIndex().routers;
    let best = null, bestDiff = 10 * 60e3;
    for (let i = 0; i < routers.length; i++) {
      const d = Math.abs(routers[i].endedMs - t);
      if (d < bestDiff) { best = routers[i].h; bestDiff = d; }
    }
    return best;
  };
  let _histFetchSeq = 0, historyLoad = null, _lastHistOkAt = 0;
  function loadHistory(opts = {}) {
    if (opts?.minIntervalMs > 0 && _lastHistOkAt > 0 && (Date.now() - _lastHistOkAt) < opts.minIntervalMs) {
      return historyLoad || Promise.resolve();
    }
    if (opts?.force || !historyLoad) {
      const req = refreshHistory().finally(() => {
        if (historyLoad === req) historyLoad = null;
      });
      historyLoad = req;
    }
    return historyLoad;
  }
  async function refreshHistory() {
    if (document.hidden && hist.length) return;
    const mySeq = ++_histFetchSeq;
    let localChanged = false;
    try {
      const r = await api("/api/history", { etagKey: "history" });
      if (r && !r._notModified) {
        if (!Array.isArray(r?.sessions)) return;
        _localHist = r.sessions;
        localChanged = true;
      }
      _lastHistOkAt = Date.now();
    } catch { return; }
    if (!localChanged && !hubs.length && _lastHistSig) {
      if (mySeq !== _histFetchSeq) return;
      const now = Date.now();
      if (now - _lastHistRenderAt >= 30000) {
        _lastHistRenderAt = now;
        renderHist();
      }
      return;
    }
    const nextHist = _localHist.concat(...await fromHubs("/api/history", "hist"));
    if (mySeq !== _histFetchSeq) return;
    const sig = sessionListSig(nextHist);
    const now = Date.now();
    const changed = sig !== _lastHistSig;
    hist = nextHist;
    if (changed || now - _lastHistRenderAt >= 30000) {
      _lastHistSig = sig;
      _lastHistRenderAt = now;
      renderHist();
    }
    if (changed && view === "collie") renderSuper();
    if (changed && superSearchOpen) window.__collieRefreshSearchResults?.();
    if (changed && drawerShell().isWorkerOpen() && !drawerShell().workerPaneId) {
      syncWorkerDrawerMeta();
      const curCtx = resolveWorkerContext();
      const target = curCtx.transcriptTarget || curCtx.past;
      const sameInflight = !!(wdThreadEl?._awaitingLoad && wdThreadEl?._loadingTranscriptSession && target?.session && wdThreadEl._loadingTranscriptSession === target.session);
      if (!wdThreadEl?._msgs && target && !sameInflight) openWorkerDrawerStream({ preserve: true });
    }
    if (view === "ext" && extCur?.startsWith("h:")) renderHistHead(extCur.slice(2));
  }
  const ago = (t) => {
    const s = (Date.now() - new Date(t)) / 1000;
    return s < 90 ? tx("common.justNow", "刚刚") : s < 3600 ? tx("common.minsAgo", "{n} 分钟前", { n: Math.round(s / 60) }) : s < 86400 ? tx("common.hoursAgo", "{n} 小时前", { n: Math.round(s / 3600) }) : tx("common.daysAgo", "{n} 天前", { n: Math.round(s / 86400) });
  };
  function isDirtyHistTitle(t) {
    const s = cleanLabel(t);
    if (!s) return false;
    if (s.includes(" _bridge ") || s.endsWith(" _bridge")) return true;
    const first = (s.split(/\s+/)[0] || "").replace(/…+$/, "");
    if (!first) return false;
    if (/^(?:\/|~\/)/.test(first) && !/\s/.test(s)) return true;
    const low = first.replace(/^\/+/, "").toLowerCase();
    if (first.includes("/") && /(?:^|\/)collie(?:\.exe)?$/.test(low)) return true;
    if (/\/(?:\.local\/bin|usr\/local\/bin|usr\/bin)\//.test("/" + low)) return true;
    if (/^(?:home|users|usr|opt|var|tmp|mnt|volumes|root|data\d+)\/[^/\s]+\//.test(low)) return true;
    return false;
  }
  const histName = (h) => {
    if (!h) return "";
    const lbl = cleanLabel(h.label);
    if (lbl) return lbl;
    const t = cleanLabel(h.title);
    if (t && !isDirtyHistTitle(t)) return t;
    return (h.name && !autoName(h.name) ? h.name : base(tilde(h.cwd)));
  };
  const histOnline = (h) => !h.machine || (state.machines || []).some((m) => m.id === h.machine && m.online);
  const renderHist = () => renderSessions();
  function renderHistHead(hid) {
    const h = hist.find((x) => x.id === hid);
    const on = h && histOnline(h);
    $("#x-name").textContent = h ? histName(h) : tx("ext.endedTitle", "已结束的会话");
    const xKindEl = $("#x-kind");
    if (xKindEl) {
      if (h && h.kind) {
        const hb = renderEngineModelBadge({ kind: h.kind, model: h.model, effort: h.effort, machine: h.machine || "", allowCatalogDefault: false, className: "eng-meta-sm" });
        xKindEl.classList.add("is-eng-badge");
        xKindEl.innerHTML = hb.html;
        xKindEl.title = hb.tip || engineDisplayName(h.kind);
      } else {
        xKindEl.classList.remove("is-eng-badge");
        xKindEl.textContent = "";
        xKindEl.title = "";
      }
    }
    $("#x-tag").textContent = tx("st.ended", "已结束");
    $("#x-status").className = "status ended";
    $("#x-status").textContent = h ? tx("ext.endedAt", "结束于 {ago}", { ago: ago(h.ended) }) : "";
    $("#x-cwd").textContent = h ? (h.machine ? machineName(h.machine) + " · " : "") + tilde(h.cwd) : "";
    $("#x-note").textContent = !h ? tx("ext.goneRecord", "这条记录已经不在了。")
      : on ? tx("ext.continueOnline", "继续会{onMachine}用同一个会话重新打开 {kind}，之前的上下文都还在。", { onMachine: h.machine ? tx("ext.continueOnMachine", "在 {machine} 上", { machine: machineName(h.machine) }) : "", kind: KIND_LABEL[h.kind] || h.kind })
      : tx("ext.continueOffline", "{machine} 现在不在线，连上后才能继续。", { machine: machineName(h.machine) });
    const b = $("#x-takeover");
    b.textContent = tx("ext.continueSession", "继续这个会话");
    b.className = "btn ghost small";
    b.hidden = false;
    b.disabled = !on;
    const xh = $("#x-handoff");
    if (xh) xh.hidden = true;
    $("#x-forget").hidden = !h;
  }
  async function openHist(hid, restore = null) {
    const el = $("#x-thread");
    resetEarlier(el, null); el._msgs = null;
    el._restore = restore && !restore.atBottom ? restore : null;
    primeThread(el, "h:" + hid);
    if (!hist.some((h) => h.id === hid)) await loadHistory();
    renderHistHead(hid);
    const h = hist.find((x) => x.id === hid);
    if (!h) { el.innerHTML = ""; el._restore = null; return; }
    try {
      const q = new URLSearchParams({ kind: h.kind, session: h.session, cwd: h.cwd });
      if (h.machine) q.set("machine", h.machine);
      const r = await api("/api/transcript?" + q);
      if (view === "ext" && extCur === "h:" + hid) {
        resetEarlier(el, (c) => `/api/transcript?${q}&before=${c}`);
        el._msgs = r.messages || []; el._liveEarlier = r.earlier || 0;
        keepThread("h:" + hid, el._msgs);
        el._redraw = () => { if (view === "ext" && extCur === "h:" + hid) drawThread(threadMsgs(el), el, tx("ext.noMsgs", "这个会话没有消息。")); };
        el._redraw();
      }
    } catch (err) {
      el._restore = null;
      if (view === "ext" && extCur === "h:" + hid) el.innerHTML = `<div class="thread-empty">${esc(err.message)}</div>`;
    }
  }
  const RESUME = { claude: (s) => ["--resume", s], codex: (s) => ["resume", s], "windows-codex": (s) => ["--resume", s], agy: (s) => ["--conversation", s], doubao: (s) => ["--resume", s], cursor: (s) => ["--resume", s], pi: (s) => ["--resume", s], omp: (s) => ["--resume", s] };
  const resumeArgsFor = (kind, session) => (RESUME[kind] ? RESUME[kind](session) : ["--resume", session]);
  async function continueHist(hid) {
    const h = hist.find((x) => x.id === hid);
    if (!h || !h.kind || !h.session) return;
    const b = $("#x-takeover");
    b.disabled = true; b.textContent = tx("ext.opening", "正在打开…");
    try {
      const r = await api("/api/agents", { body: {
        kind: h.kind, cwd: h.cwd, machine: h.machine || "", name: "", label: histName(h).slice(0, 40), args: resumeArgsFor(h.kind, h.session),
      } });
      if (r.warning) toast(r.warning);
      apiEtags.delete("history");
      await api(`/api/history/${encodeURIComponent(h.id)}/delete`, { body: {} }).catch(() => {});
      hist = hist.filter((x) => x.id !== h.id);
      renderHist();
      replaceHash("#/p/" + encodeURIComponent(r.pane_id));
      route();
    } catch (err) {
      toast(err.message, "attn");
      renderHistHead(hid);
    }
  }
  $("#x-forget").addEventListener("click", async () => {
    const hid = extCur?.startsWith("h:") && extCur.slice(2);
    if (!hid) return;
    try { apiEtags.delete("history"); await api(`/api/history/${encodeURIComponent(hid)}/delete`, { body: {} }); } catch (err) { toast(err.message, "attn"); return; }
    hist = hist.filter((x) => x.id !== hid);
    renderHist();
    if (store.get("last") === location.hash) store.set("last", "#/collie");
    goBack(true);
  });
  const extName = (e) => e.title || (e.cwd ? e.cwd.split("/").filter(Boolean).pop() : "") || KIND_LABEL[e.kind] || e.kind;
  function splitSearchTerms(q) {
    return [...new Set(String(q || "").trim().split(/\s+/).filter(Boolean))];
  }
  function highlightTermsHTML(text, q) {
    const raw = String(text || "");
    const terms = splitSearchTerms(q).sort((a, b) => b.length - a.length);
    if (!terms.length || !raw) return esc(raw);
    const re = new RegExp("(" + terms.map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|") + ")", "gi");
    let out = "", pos = 0;
    for (const m of raw.matchAll(re)) {
      if (m.index > pos) out += esc(raw.slice(pos, m.index));
      if (!m[0]) continue;
      out += `<mark>${esc(m[0])}</mark>`;
      pos = m.index + m[0].length;
    }
    if (pos < raw.length) out += esc(raw.slice(pos));
    return out;
  }
  function snippetAroundTerms(text, q, maxLen = 78) {
    const raw = String(text || "").replace(/\s+/g, " ").trim();
    if (!raw) return "";
    if (raw.length <= maxLen) return raw;
    const terms = splitSearchTerms(q).map((t) => t.toLowerCase());
    const low = raw.toLowerCase();
    let hitPos = -1;
    for (const t of terms) {
      const idx = low.indexOf(t);
      if (idx >= 0 && (hitPos < 0 || idx < hitPos)) hitPos = idx;
    }
    if (hitPos <= 16) return raw.slice(0, maxLen - 1).trimEnd() + "…";
    const start = Math.max(0, hitPos - 18);
    const end = Math.min(raw.length, start + maxLen - 2);
    return (start > 0 ? "…" : "") + raw.slice(start, end).trim() + (end < raw.length ? "…" : "");
  }
  const TASK_STATUS_PREFIX_MAP = new Map([
    ["等我", "blocked"], ["等我处理", "blocked"], ["待确认", "blocked"], ["blocked", "blocked"], ["status:blocked", "blocked"],
    ["进行中", "active"], ["在跑", "active"], ["active", "active"], ["running", "active"], ["status:active", "active"],
    ["已结束", "ended"], ["已完成", "ended"], ["已中止", "ended"], ["ended", "ended"], ["done", "ended"], ["stopped", "ended"], ["status:ended", "ended"],
    ["已归档", "archived"], ["归档", "archived"], ["archived", "archived"], ["status:archived", "archived"],
  ]);
  function parseTaskStatusPrefix(raw) {
    const trimmed = String(raw || "").trim();
    if (!trimmed) return { statusFilter: "", textQuery: "" };
    const parts = trimmed.split(/\s+/);
    const mapped = TASK_STATUS_PREFIX_MAP.get(parts[0].toLowerCase()) || "";
    if (!mapped) return { statusFilter: "", textQuery: trimmed };
    return { statusFilter: mapped, textQuery: parts.slice(1).join(" ").trim() };
  }
  function buildCollieSessionFilter() {
    const collieWorkerNames = getWorkerLookup().byName;
    const collieRan = (name) => name === ROUTER || collieWorkerNames.has(name);
    const sessionKey = (s) => (s && s.session ? JSON.stringify([s.hub || "", s.machine || "", s.session]) : "");
    const ownedSessions = new Set();
    const addSess = (s) => {
      const k = sessionKey(s) || (s && typeof s.session_key === "string" ? s.session_key : "");
      if (k) ownedSessions.add(k);
    };
    const knownWorkers = typeof allKnownWorkers === "function" ? allKnownWorkers() : (sup?.workers || []);
    for (const w of knownWorkers) addSess(w);
    for (const a of (state?.agents || [])) {
      if (a && isCollieOwned(a)) addSess(a);
    }
    for (const h of (hist || [])) {
      if (h && (collieRan(h.name) || h.created_by)) addSess(h);
    }
    const isCollieExternal = (e) => {
      if (!e) return false;
      const k = sessionKey(e);
      if (k && ownedSessions.has(k)) return true;
      const t = String(e.title || "").trim();
      if (t.startsWith("[collie]") || t.startsWith("You are worker ")) return true;
      return false;
    };
    const isCollieHist = (h) => !!(h && (collieRan(h.name) || h.created_by));
    return { collieWorkerNames, collieRan, sessionKey, ownedSessions, isCollieExternal, isCollieHist };
  }
  function collectSearchableTasks(wtMap = null, allEntries = null) {
    const entries = allEntries || chatEntries();
    const agents = Array.isArray(state?.agents) ? state.agents : [];
    const workers = typeof allKnownWorkers === "function" ? allKnownWorkers() : (Array.isArray(sup?.workers) ? sup.workers : []);
    const extList = Array.isArray(ext) ? ext : [];
    const histList = Array.isArray(hist) ? hist : [];
    const many = (state?.machines || []).length > 1;
    const goingFn = (e) => !!(e?.live && e.status !== "idle" && e.status !== "unknown");
    const { sessionKey, isCollieExternal, isCollieHist } = buildCollieSessionFilter();
    const visibleExt = extList.filter((e) => e && e.id && !isCollieExternal(e));
    const agyHistory = new Set(visibleExt.filter((e) => e.app === "Antigravity CLI").map(sessionKey).filter(Boolean));
    const cursorHistory = new Set(visibleExt.filter((e) => e.app === "Cursor CLI").map(sessionKey).filter(Boolean));

    const out = [];
    const livePaneIds = new Set();
    const liveWorkerNames = new Set();
    const matchedHistIds = new Set();

    for (const a of agents) {
      if (!a || a.name === ROUTER) continue;
      if (a.pane_id) livePaneIds.add(a.pane_id);
      if (a.name) liveWorkerNames.add(a.name);
      const w = findWorkerForAgent(a);
      const liveArch = w?.session ? archiveForWorker(w) : (a.session ? getHistIndex().bySession.get(transcriptKey(a)) : null);
      if (liveArch?.id) matchedHistIds.add(liveArch.id);
      const isCollie = isCollieOwned(a) || !!(w && !w.ended);
      const effStatus = effectiveAgentStatus(a);
      const displayTitle = a.is_agent ? title(a) : (a.workspace_label || base(tilde(a.cwd)));
      const linked = a.is_agent && wtMap ? (wtMap.get(a.name) || null) : null;
      const sum = a.is_agent ? agentTaskSummary(a, w, linked, entries) : { short: "", full: "" };
      const goal = w?.task ? extractGoalFromTask(w.task) : { goal: "", full: "" };
      const rawBrief = sum.full || sum.short || goal.full || goal.goal || (w?.note ? firstCleanThreadLine(w.note) : "") || (a.topic && a.topic !== a.name ? a.topic : "") || "";
      const aBadge = renderEngineModelBadge({ kind: w?.kind || a.kind || "", run: resolveWorkerRunTuple(a, w, null), machine: a.machine ?? w?.machine ?? "", omitIcon: true });
      const subFallback = [aBadge.text || aBadge.engineName || "", many && a.machine ? machineName(a.machine) : "", a.cwd ? base(tilde(a.cwd)) : ""].filter(Boolean).join(" · ");
      const briefText = rawBrief && rawBrief !== displayTitle ? rawBrief : "";
      const rawSearchBrief = [rawBrief, w?.task || "", w?.note || "", w?.last_report || "", a.topic || "", subFallback].filter(Boolean).join(" ");
      let stateBucket = "active";
      let dotCls = "active";
      let stateLabel = tx("search.taskStatusActive", "进行中");
      let isAttn = false;
      if (effStatus === "blocked") {
        stateBucket = "blocked";
        dotCls = "blocked";
        stateLabel = blockedWorkerLabel(a, tx("search.taskStatusBlocked", "等我处理"));
        isAttn = true;
      } else if (effStatus === "error") {
        stateBucket = "active";
        dotCls = "blocked";
        stateLabel = STATUS_LABEL[effStatus] || tx("search.taskStatusActive", "进行中");
        isAttn = true;
      } else if (effStatus === "done" || effStatus === "gone" || w?.ended) {
        stateBucket = "ended";
        dotCls = "ended";
        stateLabel = effStatus === "done" ? tx("st.done", "已完成") : tx("search.taskStatusEnded", "已结束");
      }
      const timeMs = parseCreatedMs(a.updated || w?.updated_at || w?.created_at || a.started || a.created_at);
      const startedMs = liveCreatedMs(a) || parseCreatedMs(w?.created_at || a.started || a.created_at);
      out.push({
        key: "p:" + (a.pane_id || a.name || ""),
        source: "live-agent",
        isRecentEligible: false,
        displayTitle,
        matchSlug: a.name || w?.name || "",
        briefText: briefText || subFallback,
        subText: briefText || subFallback,
        rawSearchBrief,
        stateBucket,
        dotCls,
        effStatus,
        stateLabel,
        isAttn,
        timeMs,
        startedMs,
        kind: a.kind || "agent",
        glyphHtml: glyph(a),
        action: isCollie
          ? { kind: "worker", worker: a.name || w?.name || "", paneId: a.pane_id || "", histId: "" }
          : { kind: "pane", paneId: a.pane_id || "" },
      });
    }

    const seenEndedWorker = new Set();
    const endedWorkerItems = [];
    for (const w of workers) {
      if (!w || (!w.ended && w.status !== "gone") || w.name === ROUTER) continue;
      if (w.pane_id && livePaneIds.has(w.pane_id)) continue;
      if (w.name && liveWorkerNames.has(w.name)) continue;
      const wKey = `${w.name || ""}|${w.created_at || w.ended_at || ""}`;
      if (seenEndedWorker.has(wKey)) continue;
      seenEndedWorker.add(wKey);
      const h = archiveForWorker(w);
      const histId = h?.id || w.hist_id || "";
      if (histId) matchedHistIds.add(histId);
      const displayTitle = workerLabelOf(w) || (h ? histName(h) : "") || w.name || "";
      const goal = w.task ? extractGoalFromTask(w.task) : { goal: "", full: "" };
      const briefText = goal.full || goal.goal || (w.note ? firstCleanThreadLine(w.note) : "") || (w.last_report ? firstCleanThreadLine(w.last_report) : "") || "";
      const timeMs = parseCreatedMs(w.ended_at) || parseCreatedMs(h?.ended) || Math.max(parseCreatedMs(w.updated_at), parseCreatedMs(w.report_at), parseCreatedMs(w.created_at));
      const kind = w.kind || h?.kind || "agent";
      const machine = w.machine || h?.machine || "";
      const wBadge = renderEngineModelBadge({ kind, run: resolveWorkerRunTuple(null, w, h), machine, omitIcon: true });
      const subFallback = [wBadge.text || wBadge.engineName || "", many && machine ? machineName(machine) : ""].filter(Boolean).join(" · ");
      const rawSearchBrief = [briefText, w.task || "", w.note || "", w.last_report || "", h?.title || "", subFallback].filter(Boolean).join(" ");
      const isAborted = w.status !== "failed" && w.status !== "error" && isWorkerAborted(w, h);
      const stateLabel = w.status === "failed"
        ? tx("st.execFailed", "执行失败")
        : w.status === "error"
          ? tx("st.error", "出错")
          : isAborted
            ? tx("dispatch.stopped", "已中止")
            : tx("search.taskStatusEnded", "已结束");
      const entry = {
        key: "w:" + wKey,
        source: "ended-worker",
        isArchivedWorker: false,
        isCollieEnded: true,
        isRecentEligible: true,
        displayTitle,
        matchSlug: w.name || "",
        briefText: briefText || subFallback,
        subText: briefText || subFallback,
        rawSearchBrief,
        stateBucket: "ended",
        dotCls: "ended",
        effStatus: "gone",
        stateLabel,
        isAttn: false,
        timeMs,
        kind,
        glyphHtml: engineGlyph(kind),
        action: { kind: "worker", worker: w.name || "", paneId: "", histId },
      };
      out.push(entry);
      endedWorkerItems.push({
        entry,
        hub: w.hub || "",
        session: w.session || "",
        name: w.name || "",
        title: String(displayTitle || "").trim().toLowerCase(),
        timeMs,
      });
    }

    for (const e of visibleExt) {
      if (!e || !e.id) continue;
      const isGoing = goingFn(e);
      const displayTitle = extName(e);
      const timeMs = parseCreatedMs(e.updated || e.started);
      const startedMs = parseCreatedMs(e.started || e.created_at || e.updated);
      const subText = [e.app || KIND_LABEL[e.kind] || e.kind, many && e.machine ? machineName(e.machine) : ""].filter(Boolean).join(" · ");
      const rawSearchBrief = [e.app || "", e.cwd || "", e.kind || "", subText].filter(Boolean).join(" ");
      const stateBucket = e.status === "blocked" ? "blocked" : isGoing ? "active" : "ended";
      out.push({
        key: "x:" + e.id,
        source: "ext",
        isRecentEligible: !isGoing,
        displayTitle,
        matchSlug: e.id || "",
        briefText: subText,
        subText,
        rawSearchBrief,
        stateBucket,
        dotCls: stateBucket,
        effStatus: e.live ? (e.status || "unknown") : "gone",
        stateLabel: stateBucket === "blocked"
          ? tx("search.taskStatusBlocked", "等我处理")
          : stateBucket === "active"
            ? tx("search.taskStatusActive", "进行中")
            : tx("search.taskStatusEnded", "已结束"),
        isAttn: stateBucket === "blocked",
        timeMs,
        startedMs,
        kind: e.kind || "agent",
        glyphHtml: engineGlyph(e.kind),
        liveExt: !!e.live,
        extStatus: e.status || "unknown",
        action: { kind: "ext", extId: e.id },
      });
    }

    for (const h of histList) {
      if (!h || !h.id || h.name === ROUTER) continue;
      if (matchedHistIds.has(h.id)) continue;
      if (isCollieHist(h)) {
        const displayTitle = histName(h);
        const timeMs = parseCreatedMs(h.ended);
        const hHub = h.hub || "";
        const hTitleLow = String(displayTitle || "").trim().toLowerCase();
        const dupEnded = endedWorkerItems.find((ew) => {
          if (ew.hub !== hHub) return false;
          if (h.session && ew.session) return h.session === ew.session;
          if (h.name && ew.name && h.name === ew.name && (!ew.timeMs || !timeMs || Math.abs(ew.timeMs - timeMs) <= 5 * 60e3)) return true;
          return !!(hTitleLow && ew.title === hTitleLow && ew.timeMs > 0 && timeMs > 0 && Math.abs(ew.timeMs - timeMs) <= 2 * 60e3);
        });
        if (dupEnded) {
          if (!dupEnded.entry.action.histId) dupEnded.entry.action.histId = h.id;
          continue;
        }
        const kind = h.kind || "agent";
        const subText = [KIND_LABEL[kind] || kind, many && h.machine ? machineName(h.machine) : "", h.cwd ? base(tilde(h.cwd)) : ""].filter(Boolean).join(" · ");
        const topic = cleanLabel(h.topic || "");
        const briefText = topic || subText;
        const rawSearchBrief = [topic, h.label || "", h.title || "", h.name || "", h.cwd || "", kind, KIND_LABEL[kind] || "", h.model || "", subText].filter(Boolean).join(" ");
        out.push({
          key: "aw:" + h.id,
          source: "archived-worker",
          isArchivedWorker: true,
          isCollieEnded: true,
          isRecentEligible: true,
          displayTitle,
          matchSlug: h.name || "",
          briefText,
          subText: topic ? `${topic} · ${subText}` : subText,
          rawSearchBrief,
          stateBucket: "ended",
          dotCls: "archived",
          effStatus: "gone",
          stateLabel: h.reason === "aborted" ? tx("dispatch.stopped", "已中止") : tx("search.taskStatusArchived", "已归档"),
          isAttn: false,
          timeMs,
          kind,
          glyphHtml: engineGlyph(kind),
          action: { kind: "worker", worker: h.name || "", paneId: "", histId: h.id, archiveOnly: true },
        });
        continue;
      }
      if (h.kind === "agy" && agyHistory.has(sessionKey(h))) continue;
      if (h.kind === "cursor" && cursorHistory.has(sessionKey(h))) continue;
      const displayTitle = histName(h);
      const timeMs = parseCreatedMs(h.ended);
      const hBadge = renderEngineModelBadge({ kind: h.kind, model: h.model, effort: h.effort, machine: h.machine || "", omitIcon: true });
      const subText = [hBadge.text || hBadge.engineName || "", many && h.machine ? machineName(h.machine) : ""].filter(Boolean).join(" · ");
      const topic = cleanLabel(h.topic || "");
      const briefText = topic || subText;
      const rawSearchBrief = [topic, h.name || "", h.cwd || "", h.kind || "", subText].filter(Boolean).join(" ");
      out.push({
        key: "h:" + h.id,
        source: "hist",
        isRecentEligible: true,
        displayTitle,
        matchSlug: h.name || "",
        briefText,
        subText: topic ? `${topic} · ${subText}` : subText,
        rawSearchBrief,
        stateBucket: "ended",
        dotCls: "ended",
        effStatus: "gone",
        stateLabel: tx("search.taskStatusEnded", "已结束"),
        isAttn: false,
        timeMs,
        kind: h.kind || "agent",
        glyphHtml: engineGlyph(h.kind),
        action: { kind: "hist", histId: h.id },
      });
    }

    return out;
  }
  function taskMatchesStatus(task, filter) {
    if (filter === "archived") return !!task.isCollieEnded;
    return !filter || task.stateBucket === filter;
  }
  function scoreAndFilterTasks(pool, rawQuery, opts = {}) {
    const { statusFilter, textQuery } = parseTaskStatusPrefix(rawQuery);
    const terms = splitSearchTerms(textQuery).map((t) => t.toLowerCase());
    if (!statusFilter && !terms.length) return [];
    const recentOnly = !!opts.recentOnly && !statusFilter;
    const matched = [];
    for (const t of pool) {
      if (recentOnly && !t.isRecentEligible) continue;
      if (!taskMatchesStatus(t, statusFilter)) continue;
      const titleL = String(t.displayTitle || "").toLowerCase();
      const slugL = String(t.matchSlug || "").toLowerCase();
      const briefL = String(t.rawSearchBrief || "").toLowerCase();
      let score = 0;
      let ok = true;
      for (const term of terms) {
        const inTitle = titleL.includes(term);
        const inSlug = !inTitle && slugL.includes(term);
        const inBrief = briefL.includes(term);
        if (!inTitle && !inSlug && !inBrief) {
          ok = false;
          break;
        }
        if (inTitle) score += titleL.startsWith(term) ? 130 : 120;
        else if (inSlug) score += 90;
        else if (inBrief) score += 30;
      }
      if (!ok) continue;
      if (t.stateBucket === "blocked") score += 50;
      else if (t.stateBucket === "active") score += 25;
      matched.push({
        ...t,
        score,
        highlightQuery: textQuery,
        briefSnippet: snippetAroundTerms(t.briefText, textQuery, 78),
      });
    }
    matched.sort((a, b) => (b.score - a.score) || ((b.timeMs || 0) - (a.timeMs || 0)));
    return matched;
  }
  function searchTasksLocal(q, workerHits = []) {
    const pool = collectSearchableTasks();
    const local = scoreAndFilterTasks(pool, q);
    if (!workerHits?.length) return local;
    const { statusFilter, textQuery } = parseTaskStatusPrefix(q);
    const byWorker = new Map(), byArchive = new Map();
    for (const task of pool) {
      const action = task.action;
      if (action.kind !== "worker") continue;
      if (!action.archiveOnly) byWorker.set(action.worker, task);
      if (action.histId) byArchive.set(action.histId, task);
    }
    const matches = new Map(local.map((task) => [task.key, task]));
    for (const hit of workerHits) {
      if (hit?.kind !== "worker") continue;
      const route = hit.route || {};
      const worker = route.worker || hit.id;
      if (!worker) continue;
      const archive = route.session ? getHistIndex().bySessionLoose.get(transcriptLooseKey(route)) : null;
      const known = byWorker.get(worker) || byArchive.get(archive?.id);
      const status = route.status;
      const ended = route.ended ?? ["gone", "stopped", "failed"].includes(status);
      const stateBucket = ended || status === "done" ? "ended" : status === "blocked" ? "blocked" : "active";
      const isAborted = status !== "failed" && status !== "error" && (!!route.aborted || isWorkerAborted(null, archive));
      const stateLabel = status === "failed" ? tx("st.execFailed", "执行失败")
        : status === "error" ? tx("st.error", "出错")
        : isAborted ? tx("dispatch.stopped", "已中止")
        : ended ? tx("search.taskStatusArchived", "已归档")
        : status === "done" ? tx("st.done", "已完成")
        : status === "blocked" ? blockedWorkerLabel(getAgentByName().get(worker), tx("search.taskStatusBlocked", "等我处理"))
        : tx("search.taskStatusActive", "进行中");
      const task = known || {
        key: "indexed-worker:" + worker,
        displayTitle: hit.title || worker,
        matchSlug: worker,
        stateBucket,
        stateLabel,
        dotCls: ended ? "archived" : status === "error" ? "blocked" : stateBucket,
        isArchivedWorker: ended,
        isCollieEnded: ended,
        isAttn: stateBucket === "blocked" || status === "error",
        timeMs: toValidTs(route.ended_at) || toValidTs(hit.at),
        startedMs: toValidTs(route.created_at),
        action: { kind: "worker", worker },
      };
      if (!taskMatchesStatus(task, statusFilter)) continue;
      matches.set(task.key, {
        ...task,
        highlightQuery: textQuery,
        briefSnippet: hit.snippet || matches.get(task.key)?.briefSnippet || "",
      });
    }
    return [...matches.values()];
  }
  function collectArchivedWorkerTasks() {
    return collectSearchableTasks()
      .filter((t) => t.isCollieEnded)
      .sort((a, b) => (b.timeMs || 0) - (a.timeMs || 0))
      .map((t) => ({
        ...t,
        highlightQuery: "",
        briefSnippet: snippetAroundTerms(t.briefText, "", 78),
      }));
  }
  let recentFindOpen = false;
  let recentFindQuery = "";
  let recentGroupOpen = store.get("recentGroupOpen", true) !== false;
  function syncRecentGroupOpen() {
    const toggleBtn = $("#recent-toggle");
    const listEl = $("#recent-list");
    if (toggleBtn) {
      const wantExp = String(recentGroupOpen);
      if (toggleBtn.getAttribute("aria-expanded") !== wantExp) toggleBtn.setAttribute("aria-expanded", wantExp);
    }
    if (listEl) {
      const wantHid = !(recentGroupOpen || recentFindOpen);
      if (listEl.hidden !== wantHid) listEl.hidden = wantHid;
    }
  }
  function setRecentGroupOpen(next, opts = {}) {
    const open = !!next;
    const changed = open !== recentGroupOpen;
    const snap = opts.animate && changed ? gmSnap([$("#shell-group")]) : null;
    recentGroupOpen = open;
    if (opts.persist) store.set("recentGroupOpen", recentGroupOpen);
    syncRecentGroupOpen();
    if (opts.animate && changed) {
      if (recentGroupOpen || recentFindOpen) gmIn($("#recent-list"), "is-gm-item-in", 1);
      gmFlip(snap, $(".side-scroll"));
    }
  }
  function syncRecentFindUI() {
    syncRecentGroupOpen();
    const titleEl = $("#recent-title");
    const findBtn = $("#recent-find-btn");
    const addBtn = $("#recent-add-btn");
    const inlineEl = $("#recent-inline");
    if (!inlineEl) return;
    if (titleEl && titleEl.hidden !== recentFindOpen) titleEl.hidden = recentFindOpen;
    if (findBtn) {
      const wantFindHid = recentFindOpen || (!recentFindOpen && !!findBtn._emptyHidden);
      if (findBtn.hidden !== wantFindHid) findBtn.hidden = wantFindHid;
      const wantExp = String(recentFindOpen);
      if (findBtn.getAttribute("aria-expanded") !== wantExp) findBtn.setAttribute("aria-expanded", wantExp);
    }
    if (addBtn && addBtn.hidden !== recentFindOpen) addBtn.hidden = recentFindOpen;
    const wantInlineHid = !recentFindOpen;
    if (inlineEl.hidden !== wantInlineHid) inlineEl.hidden = wantInlineHid;
  }
  function openRecentFind() {
    $("#recent-head")?.setAttribute?.("data-find-toggled", "1");
    recentFindOpen = true;
    syncRecentFindUI();
    const inp = $("#recent-find-input");
    if (inp) {
      inp.value = recentFindQuery;
      inp.focus({ preventScroll: true });
      if (recentFindQuery) inp.select?.();
    }
    renderSessions();
  }
  function closeRecentFind(opts = {}) {
    $("#recent-head")?.setAttribute?.("data-find-toggled", "1");
    recentFindOpen = false;
    recentFindQuery = "";
    const inp = $("#recent-find-input");
    if (inp) {
      inp.value = "";
      if (document.activeElement === inp) inp.blur();
    }
    const cntEl = $("#recent-inline-cnt");
    if (cntEl) {
      cntEl.hidden = true;
      cntEl.textContent = "";
    }
    syncRecentFindUI();
    renderSessions();
    if (opts.refocusBtn) $("#recent-find-btn")?.focus({ preventScroll: true });
  }
  {
    const toggleBtn = $("#recent-toggle");
    const findBtn = $("#recent-find-btn");
    const findInput = $("#recent-find-input");
    const findClear = $("#recent-find-clear");
    toggleBtn?.addEventListener("click", (e) => {
      e.preventDefault();
      setRecentGroupOpen(!recentGroupOpen, { persist: true, animate: true });
    });
    syncRecentGroupOpen();
    findBtn?.addEventListener("click", (e) => {
      e.preventDefault();
      openRecentFind();
    });
    findClear?.addEventListener("click", (e) => {
      e.preventDefault();
      closeRecentFind({ refocusBtn: false });
    });
    if (findInput) {
      const recentFindIme = trackIME(findInput);
      findInput.addEventListener("input", () => {
        if (recentFindIme.composing) return;
        recentFindQuery = findInput.value;
        renderSessions();
      });
      findInput.addEventListener("compositionend", () => {
        recentFindQuery = findInput.value;
        renderSessions();
      });
      findInput.addEventListener("keydown", (e) => {
        if (isIMEComposing(e, recentFindIme)) return;
        if (isPostCompositionSafariEnter(e, recentFindIme)) { e.preventDefault(); return; }
        if (e.key === "Escape") {
          e.preventDefault();
          e.stopPropagation();
          closeRecentFind({ refocusBtn: true });
          return;
        }
        if (e.key === "Enter") {
          e.preventDefault();
          const first = $("#recent-list a.item");
          if (first) first.click();
        }
      });
    }
  }
  const LIVE_N = 8;
  let liveAll = store.get("liveAll", false), liveRevealTarget = null;
  const liveGroup = $("#live-group");
  liveGroup.open = store.get("liveGroupOpen", true);
  liveGroup.addEventListener("toggle", () => store.set("liveGroupOpen", liveGroup.open));
  let extAll = store.get("extAll", false);
  const EXT_STATE_ZH = { working: "在干活", waiting: "在等后台任务", idle: "开着，在等你", blocked: "等电脑那边确认" };
  const EXT_STATE = new Proxy(EXT_STATE_ZH, { get(t, p) { return typeof p === "string" && Object.prototype.hasOwnProperty.call(t, p) ? tx("ext.st." + p, t[p]) : t[p]; } });
  const LIVE_BUSY_STATUS = new Set(["working", "waiting", "starting", "retrying"]);
  const RAIL_WORKERS_SVG = '<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="9" cy="7.5" r="3.5"/><path d="M3 19.5v-1.2a4.8 4.8 0 0 1 4.8-4.8h2.4a4.8 4.8 0 0 1 4.8 4.8v1.2M15.8 4.3a3.3 3.3 0 0 1 0 6.4M21 19.5v-1.2a4.6 4.6 0 0 0-3.3-4.4"/></svg>';
  const ERR_TAKEOVER_STATUS = new Set(["working", "starting", "waiting", "retrying", "blocked", "done"]);
  // Maintain the minimal dominating set (<= 5 entries sorted by created desc) per
  // normalized topic so hasNewerSameTopicTakeover answers any (name, pane_id, created)
  // exclusion query in O(1) while staying equivalent to a full scan of sup.workers.
  function addTopicTakeoverCandidate(bucket, cand) {
    let pos = bucket.length;
    while (pos > 0 && bucket[pos - 1].created < cand.created) pos--;
    bucket.splice(pos, 0, cand);
    const k0 = bucket[0];
    let aAlive = !!k0.name, aName = k0.name, aPane = null;
    let bAlive = !!k0.paneId, bPane = k0.paneId, bName = null;
    let write = 1;
    for (let i = 1; i < bucket.length && (aAlive || bAlive); i++) {
      const c = bucket[i];
      const aReaches = aAlive && c.name !== aName && (aPane === null || c.paneId !== aPane);
      const bReaches = bAlive && c.paneId !== bPane && (bName === null || c.name !== bName);
      if (!aReaches && !bReaches) continue;
      bucket[write++] = c;
      if (aAlive && c.name !== aName) {
        if (!c.paneId) aAlive = false;
        else if (aPane === null) aPane = c.paneId;
        else if (aPane !== c.paneId) aAlive = false;
      }
      if (bAlive && c.paneId !== bPane) {
        if (!c.name) bAlive = false;
        else if (bName === null) bName = c.name;
        else if (bName !== c.name) bAlive = false;
      }
    }
    bucket.length = write;
  }
  const LIVE_KEY_COLLATOR = typeof Intl !== "undefined" && Intl.Collator
    ? new Intl.Collator("en", { numeric: true })
    : null;
  function parseCreatedMs(v) {
    if (typeof v === "number") return Number.isFinite(v) ? v : 0;
    if (!v) return 0;
    const ms = Date.parse(v);
    return Number.isFinite(ms) ? ms : 0;
  }
  function liveCreatedMs(s) {
    if (!s) return 0;
    if (s.pane_id) {
      const direct = parseCreatedMs(s.created_at);
      if (direct) return direct;
      const w = findWorkerForAgent(s);
      return parseCreatedMs(w && !w.ended ? w.created_at : 0) || parseCreatedMs(s.started);
    }
    return parseCreatedMs(s.created_at) || parseCreatedMs(s.started);
  }
  function liveStableKey(s) {
    if (!s) return "";
    return s.pane_id ? "p:" + s.pane_id : "x:" + (s.id || s.name || "");
  }
  function compareLiveSession(a, b) {
    const ta = liveCreatedMs(a), tb = liveCreatedMs(b);
    if (tb !== ta) return tb - ta;
    const ka = liveStableKey(a), kb = liveStableKey(b);
    if (ka === kb) return 0;
    if (LIVE_KEY_COLLATOR) {
      const c = LIVE_KEY_COLLATOR.compare(ka, kb);
      if (c !== 0) return c;
    }
    return ka < kb ? -1 : 1;
  }
  function renderExt() { renderSessions(); }
  function renderSessions(workerThreadMap = null, allEntries = null) {
    const entries = allEntries || chatEntries();
    const wtMap = workerThreadMap || computeWorkerThreadMap(null, entries);
    const many = (state.machines || []).length > 1;
    const extRow = (e, rowOpts = null) => {
      const open = e.live && e.status === "idle";
      const name = extName(e);
      const engName = engineDisplayName(e.kind);
      const isLiveGoing = !!(e.live && !open && !(rowOpts && rowOpts.grouped));
      const where = [e.app || engName, many && e.machine ? machineName(e.machine) : ""].filter(Boolean).join(" · ");
      let metaHtml = "";
      let metaCls = "";
      let metaTip = "";
      if (isLiveGoing) {
        const startedMs = toValidTs(e.started || e.created_at || e.updated);
        const ageText = startedMs ? formatCompactElapsed(startedMs) : "";
        if (ageText) {
          metaTip = tx("side.startedAtTip", "启动于 {time}", { time: fullTime(startedMs) });
          metaHtml = `<span class="item-age" title="${esc(metaTip)}">${esc(ageText)}</span>`;
          metaCls = " has-age";
        }
      } else {
        const ts = toValidTs(e.updated || e.started);
        const hm = ts ? formatHHMM24(ts) : "";
        if (hm) {
          metaTip = fullTime(ts);
          metaHtml = `<time class="item-time" datetime="${esc(new Date(ts).toISOString())}" title="${esc(metaTip)}">${esc(hm)}</time>`;
          metaCls = " has-time";
        }
      }
      const tip = [name, where, metaTip].filter(Boolean).join(" · ");
      const dot = e.live ? `<span class="dot ${esc(e.status || "unknown")}" title="${esc(EXT_STATE[e.status] || tx("ext.st.running", "正在运行"))}"></span>` : "";
      return `<li><a class="item ${e.live ? "" : "ended"}${metaCls}" href="#/x/${encodeURIComponent(e.id)}" title="${esc(tip)}">
        <span class="glyph"${engName ? ` title="${esc(engName)}"` : ""}>${engineGlyph(e.kind)}</span>
        <span class="body"><div class="name"><span class="nm">${esc(name)}</span>${metaHtml}</div><div class="sub">${esc(where)}</div></span>${dot}</a></li>`;
    };
    const histRow = (h) => {
      const name = histName(h);
      const hBadge = renderEngineModelBadge({ kind: h.kind, model: h.model, effort: h.effort, machine: h.machine || "", omitIcon: true, className: "eng-meta-sm" });
      const ts = toValidTs(h.ended);
      const hm = ts ? formatHHMM24(ts) : "";
      const full = ts ? fullTime(ts) : "";
      const timeHtml = hm ? `<time class="item-time" datetime="${esc(new Date(ts).toISOString())}" title="${esc(full)}">${esc(hm)}</time>` : "";
      const tailParts = [many ? machineName(h.machine) : ""].filter(Boolean);
      const subParts = [hBadge.text, ...tailParts].filter(Boolean);
      const subText = subParts.join(" · ") || hBadge.engineName || "";
      const subHtml = hBadge.html
        ? `${hBadge.html}${tailParts.length ? `<span class="eng-sep" aria-hidden="true"> · </span>${esc(tailParts.join(" · "))}` : ""}`
        : esc(subText);
      const tip = [name, hBadge.tip, ...tailParts, full].filter(Boolean).join(" · ");
      return `<li><a class="item ended${hm ? " has-time" : ""}" href="#/h/${encodeURIComponent(h.id)}" title="${esc(tip)}">
        <span class="glyph"${hBadge.engineName ? ` title="${esc(hBadge.engineName)}"` : ""}>${engineGlyph(h.kind)}</span>
        <span class="body"><div class="name"><span class="nm">${esc(name)}</span>${timeHtml}</div><div class="sub"${hBadge.tip ? ` title="${esc(hBadge.tip)}"` : ""}>${subHtml}</div></span></a></li>`;
    };

    const { sessionKey, isCollieExternal, isCollieHist } = buildCollieSessionFilter();
    const visibleExt = ext.filter((e) => !isCollieExternal(e));
    const going = (e) => e.live && e.status !== "idle" && e.status !== "unknown";
    const shouldRetireReadDoneWorker = (a) => {
      if (!a || a.name === ROUTER) return false;
      if (!(isCollieOwned(a) && a.name !== ROUTER)) return false;
      if (view === "pane" && current && a.pane_id === current) return false;
      if (drawerShell().matchesWorker({ worker: a.name, paneId: a.pane_id })) return false;
      return herdStateOf(a) === "read-done";
    };
    // A worker whose retries exhausted or hit a terminal error needs human
    // attention in 工作中 until a human has opened/read it in the drawer (and
    // closed it) or a newer same-topic worker has taken over — after which it
    // retires quietly into 散养的 so it stays reviewable without nagging.
    // "retrying" is handled automatically and keeps a calm running row in 工作中.
    const errTopicKeyOf = (a) => normalizeTopicKey(findWorkerForAgent(a)?.topic || a?.topic || "");
    let takeoverByTopic = null;
    const getTakeoverByTopic = () => {
      if (takeoverByTopic) return takeoverByTopic;
      takeoverByTopic = new Map();
      for (const w of (sup.workers || [])) {
        if (!w || w.ended || w.name === ROUTER) continue;
        const key = normalizeTopicKey(w.topic);
        if (!key) continue;
        if (!ERR_TAKEOVER_STATUS.has(workerStatus(w) || "")) continue;
        const cand = {
          created: parseCreatedMs(w.created_at) || 0,
          name: w.name || "",
          paneId: w.pane_id || "",
        };
        const bucket = takeoverByTopic.get(key);
        if (!bucket) takeoverByTopic.set(key, [cand]);
        else addTopicTakeoverCandidate(bucket, cand);
      }
      return takeoverByTopic;
    };
    const hasNewerSameTopicTakeover = (a) => {
      const key = errTopicKeyOf(a);
      if (!key) return false;
      const bucket = getTakeoverByTopic().get(key);
      if (!bucket) return false;
      const mine = liveCreatedMs(a);
      for (let i = 0; i < bucket.length; i++) {
        const w = bucket[i];
        if (w.created <= mine) return false;
        if ((w.name && w.name === a.name) || (w.paneId && w.paneId === a.pane_id)) continue;
        return true;
      }
      return false;
    };
    const shouldRetireErrorWorker = (a) => {
      if (!a || a.name === ROUTER) return false;
      if (!(isCollieOwned(a) && a.name !== ROUTER)) return false;
      if (effectiveAgentStatus(a) !== "error") return false;
      if (view === "pane" && current && a.pane_id === current) return false;
      if (drawerShell().matchesWorker({ worker: a.name, paneId: a.pane_id })) return false;
      if (a.seen) return true;
      return hasNewerSameTopicTakeover(a);
    };
    const blockedPanes = [];
    const activeErrPanes = [];
    const retiredErrPanes = [];
    const panes = [];
    for (const a of (state.agents || [])) {
      if (!a || a.name === ROUTER) continue;
      const st = effectiveAgentStatus(a);
      if (st === "blocked") {
        blockedPanes.push(a);
      } else if (st === "error") {
        if (shouldRetireErrorWorker(a)) retiredErrPanes.push(a);
        else activeErrPanes.push(a);
      } else if (!shouldRetireReadDoneWorker(a)) {
        panes.push(a);
      }
    }
    blockedPanes.sort(compareLiveSession);
    activeErrPanes.sort(compareLiveSession);
    const live = [...panes, ...visibleExt.filter(going)].sort(compareLiveSession);
    const totalLive = live.length + blockedPanes.length + activeErrPanes.length;
    const busy = live.filter((s) => LIVE_BUSY_STATUS.has(s.pane_id ? effectiveAgentStatus(s) : s.status)).length;
    const liveCountText = !totalLive
      ? ""
      : busy === totalLive
        ? tx("side.liveAllRunning", "{n} 个在跑", { n: totalLive })
      : busy > 0
        ? tx("side.liveBusyRatio", "{busy}/{total} 在跑", { busy, total: totalLive })
          : `${totalLive}`;

    const liveId = (s) => (s.pane_id ? s.pane_id : s.id);
    let shouldOpenLiveGroup = false;
    if (liveRevealTarget) {
      const idx = live.findIndex((s) => liveId(s) === liveRevealTarget);
      if (idx >= 0) {
        if (!liveGroup.open) {
          shouldOpenLiveGroup = true;
          store.set("liveGroupOpen", true);
        }
        if (idx >= LIVE_N && !liveAll) {
          liveAll = true;
          store.set("liveAll", true);
        }
        liveRevealTarget = null;
      }
    }
    let liveShown = liveAll ? live : live.slice(0, LIVE_N);
    const activeLiveID = view === "pane" ? current : (view === "ext" && extCur && !extCur.startsWith("h:") ? extCur : "");
    if (activeLiveID && !liveShown.some((s) => liveId(s) === activeLiveID)) {
      const activeItem = live.find((s) => liveId(s) === activeLiveID);
      if (activeItem) liveShown = [...liveShown, activeItem];
    }
    const streamItems = liveShown.map((s) => s.pane_id
      ? itemSpec(s, wtMap, entries)
      : (() => { const h = extRow(s); return { key: "x:" + s.id, sig: h, html: h }; })());
    // Blocked & unread terminal-error rows stay pinned in full above the 8-row cap.
    const blockedItems = blockedPanes.map((a) => itemSpec(a, wtMap, entries));
    const activeErrItems = activeErrPanes.map((a) => itemSpec(a, wtMap, entries));
    const liveItems = [...blockedItems, ...activeErrItems, ...streamItems];
    const liveRest = Math.max(0, live.length - liveShown.length);
    if (live.length > LIVE_N) {
      const moreHtml = `<li><button type="button" class="more-row" data-act="live-more" aria-expanded="${liveAll}">${esc(liveAll ? tx("common.collapse", "收起") : tx("side.liveMore", "展开其余 {n} 个", { n: liveRest }))}</button></li>`;
      liveItems.push({ key: "__live_more__", sig: moreHtml, html: moreHtml });
    }
    if (!liveItems.length) {
      const emptyHtml = `<li class="empty-hint">${esc(tx("side.liveEmpty", "目前没有运行中的任务，直接和 Collie 说就好。"))}</li>`;
      liveItems.push({ key: "__live_empty__", sig: emptyHtml, html: emptyHtml });
    }

    // Recent sessions newest first (excluding Collie's own): sort lightweight
    // items first and only build HTML for the rows actually shown.
    const activeRecentQuery = recentFindOpen ? recentFindQuery.trim() : "";
    let recentSpecs;
    let recentMatchCount = 0;
    let recentTotalCount = 0;
    const pushDayHeaderSpec = (specs, seenKeys, prefix, tsMs) => {
      const dayKey = localCalendarDayKey(tsMs) || "unknown";
      const dayLabel = formatSubtleDayLabel(tsMs) || tx("mem.bucketEarlier", "更早");
      const n = (seenKeys.get(dayKey) || 0) + 1;
      seenKeys.set(dayKey, n);
      const key = n === 1 ? `${prefix}${dayKey}` : `${prefix}${dayKey}:${n}`;
      const html = `<li class="side-day-head" role="presentation" data-day="${esc(dayKey)}">${esc(dayLabel)}</li>`;
      specs.push({ key, sig: html, html });
    };
    if (activeRecentQuery) {
      const pool = collectSearchableTasks(wtMap, entries);
      const matches = scoreAndFilterTasks(pool, activeRecentQuery, { recentOnly: true });
      recentMatchCount = matches.length;
      if (!matches.length) {
        const emptyHtml = `<li class="empty-hint">${esc(tx("side.recentFindEmpty", "没有匹配的任务"))}<button type="button" class="recent-empty-clear" data-act="recent-find-clear">${esc(tx("side.recentFindClear", "清空"))}</button></li>`;
        recentSpecs = [{ key: "__recent_find_empty__", sig: emptyHtml, html: emptyHtml }];
      } else {
        const parsedFind = parseTaskStatusPrefix(activeRecentQuery);
        const groupFindByDay = !parsedFind.textQuery && (parsedFind.statusFilter === "ended" || parsedFind.statusFilter === "archived");
        recentSpecs = [];
        const seenFindDays = new Map();
        let lastFindDay = "";
        for (const t of matches) {
          const isEnded = t.stateBucket === "ended" && !t.liveExt;
          const isLiveRow = t.stateBucket === "active" || t.stateBucket === "blocked";
          if (groupFindByDay) {
            const dk = localCalendarDayKey(t.timeMs) || "unknown";
            if (dk !== lastFindDay) {
              lastFindDay = dk;
              pushDayHeaderSpec(recentSpecs, seenFindDays, "__rfday:", t.timeMs);
            }
          }
          let metaHtml = "", metaCls = "", metaTip = "";
          if (isLiveRow) {
            const stMs = toValidTs(t.startedMs) || toValidTs(t.timeMs);
            const ageText = stMs ? formatCompactElapsed(stMs) : "";
            if (ageText) {
              metaTip = tx("side.startedAtTip", "启动于 {time}", { time: fullTime(stMs) });
              metaHtml = `<span class="item-age" title="${esc(metaTip)}">${esc(ageText)}</span>`;
              metaCls = " has-age";
            }
          } else {
            const ts = toValidTs(t.timeMs);
            const tStr = ts ? (groupFindByDay ? formatHHMM24(ts) : formatCalendarTimeCompact(ts)) : "";
            if (tStr) {
              metaTip = fullTime(ts);
              metaHtml = `<time class="item-time" datetime="${esc(new Date(ts).toISOString())}" title="${esc(metaTip)}">${esc(tStr)}</time>`;
              metaCls = " has-time";
            }
          }
          const itemCls = `item${isEnded ? " ended" : ""}${t.stateBucket === "blocked" ? " is-blocked" : ""}${metaCls}`;
          let href = "#/collie";
          let attrs = "";
          if (t.action.kind === "worker") {
            href = t.action.paneId
              ? `#/p/${encodeURIComponent(t.action.paneId)}`
              : (!t.action.archiveOnly && t.action.histId ? `#/h/${encodeURIComponent(t.action.histId)}` : "#/collie");
            attrs = `${t.action.worker ? ` data-side-worker="${esc(t.action.worker)}"` : ""}${t.action.paneId ? ` data-pane-id="${esc(t.action.paneId)}"` : ""}${t.action.histId ? ` data-hist-id="${esc(t.action.histId)}"` : ""}${t.action.archiveOnly ? ' data-archive-only="1"' : ""}`;
          } else if (t.action.kind === "pane") {
            href = `#/p/${encodeURIComponent(t.action.paneId)}`;
          } else if (t.action.kind === "ext") {
            href = `#/x/${encodeURIComponent(t.action.extId)}`;
          } else if (t.action.kind === "hist") {
            href = `#/h/${encodeURIComponent(t.action.histId)}`;
          }
          const dotHtml = t.stateBucket === "blocked"
            ? `<span class="dot blocked" title="${esc(t.stateLabel)}" aria-hidden="true"></span>`
            : t.stateBucket === "active"
              ? `<span class="dot ${esc(t.effStatus === "retrying" ? "working" : (t.effStatus || "working"))}" title="${esc(t.stateLabel)}" aria-hidden="true"></span>`
              : (t.liveExt ? `<span class="dot ${esc(t.extStatus || "idle")}" title="${esc(EXT_STATE[t.extStatus] || tx("ext.st.running", "正在运行"))}" aria-hidden="true"></span>` : "");
          const subRaw = t.briefSnippet || t.subText || "";
          const rowTip = metaTip ? `${t.displayTitle} · ${metaTip}` : t.displayTitle;
          const html = `<li><a class="${itemCls}" href="${href}"${attrs} title="${esc(rowTip)}">
        <span class="glyph">${t.glyphHtml}</span>
        <span class="body"><div class="name"><span class="nm">${highlightTermsHTML(t.displayTitle, t.highlightQuery)}</span>${metaHtml}</div><div class="sub">${highlightTermsHTML(subRaw, t.highlightQuery)}</div></span>${dotHtml}</a></li>`;
          recentSpecs.push({ key: "rf:" + t.key, sig: html, html });
        }
      }
    } else {
      const agyHistory = new Set(visibleExt.filter((e) => e.app === "Antigravity CLI").map(sessionKey).filter(Boolean));
      const cursorHistory = new Set(visibleExt.filter((e) => e.app === "Cursor CLI").map(sessionKey).filter(Boolean));
      const recent = [
        // Retired error workers stay quietly reviewable here (neutral row + small red dot + full error in tooltip/drawer).
        ...retiredErrPanes.map((a) => ({ kind: "pane", id: "p:" + a.pane_id, t: toValidTs(findWorkerForAgent(a)?.ended_at) || toValidTs(a.updated) || liveCreatedMs(a) || 0, raw: a })),
        ...visibleExt.filter((e) => !going(e)).map((e) => ({ kind: "ext", id: e.id, t: toValidTs(e.updated || e.started) || 0, raw: e })),
        ...hist.filter((h) => !isCollieHist(h) && !(h.kind === "agy" && agyHistory.has(sessionKey(h))) && !(h.kind === "cursor" && cursorHistory.has(sessionKey(h)))).map((h) => ({ kind: "hist", id: "h:" + h.id, t: toValidTs(h.ended) || 0, raw: h })),
      ].sort((x, y) => y.t - x.t);
      recentTotalCount = recent.length;
      let shown = extAll ? recent : recent.slice(0, RECENT_PLAN_A_N);
      const cur = view === "ext" && extCur && !shown.some((x) => x.id === extCur) && recent.find((x) => x.id === extCur);
      if (cur) shown = [...shown, cur];
      recentSpecs = [];
      const seenRecentDays = new Map();
      let lastRecentDay = "";
      for (const x of shown) {
        const dk = localCalendarDayKey(x.t) || "unknown";
        if (dk !== lastRecentDay) {
          lastRecentDay = dk;
          pushDayHeaderSpec(recentSpecs, seenRecentDays, "__rday:", x.t);
        }
        const html = x.kind === "pane"
          ? itemSpec(x.raw, wtMap, entries, { inRecent: true }).html
          : x.kind === "ext"
            ? extRow(x.raw, { grouped: true })
            : histRow(x.raw);
        recentSpecs.push({ key: "rc:" + x.id, sig: html, html });
      }
      const recentRest = Math.max(0, recent.length - RECENT_PLAN_A_N);
      if (recent.length > RECENT_PLAN_A_N) {
        const moreLabel = extAll
          ? tx("side.recentCollapseExtra", "收起多余历史")
          : tx("side.recentExpandMore", "展开更多（{n}）", { n: recentRest });
        const moreHtml = `<li><button type="button" class="more-row" data-act="recent-expand" aria-expanded="${extAll}" title="${esc(moreLabel)}">${esc(moreLabel)}</button></li>`;
        recentSpecs.push({ key: "__recent_more__", sig: moreHtml, html: moreHtml });
      }
    }

    // Compute list signatures before writing DOM; only snapshot group layout
    // when a real list change can produce a FLIP transition (eliminates forced
    // synchronous reflow on unchanged 1s SSE ticks).
    const liveBox = $("#live-list");
    const recentBox = $("#recent-list");
    const liveFullHtml = liveItems.map((it) => it.html).join("");
    const recentFullHtml = recentSpecs.map((it) => it.html).join("");
    const liveChanged = !!liveBox && liveBox._html !== liveFullHtml;
    const recentChanged = !!recentBox && recentBox._html !== recentFullHtml;
    const recGrp = $("#recent-group");
    const wasHid = !!recGrp?.hidden;
    const listKeysChanged = (box, specs) => {
      const m = box?._keyedMap;
      if (!(m instanceof Map)) return false;
      if (m.size !== specs.length) return true;
      for (let i = 0; i < specs.length; i++) if (!m.has(specs[i].key)) return true;
      return false;
    };
    const sideScrollHydrating = !!$(".side-scroll")?.classList?.contains("is-side-hydrating");
    const liveWillFlip = !sideScrollHydrating && liveChanged && !!liveBox._kR && !liveBox.hidden;
    const recentStructWillFlip = !sideScrollHydrating && recentChanged && !!recentBox._kR && (recentGroupOpen || recentFindOpen) && listKeysChanged(recentBox, recentSpecs);
    if (shouldOpenLiveGroup) liveGroup.open = true;
    const sidePanelHidden = !!$(".app")?.classList?.contains?.("side-collapsed")
      && !$(".app")?.classList?.contains?.("side-open");
    const grpB = (!sideScrollHydrating && !sidePanelHidden && (liveWillFlip || wasHid))
      ? gmSnap([recGrp, $("#shell-group")])
      : (!sidePanelHidden && recentStructWillFlip)
        ? gmSnap([$("#shell-group")])
        : new Map();

    // Patch #live-list before writing #live-count so patchKeyedList's internal
    // gmSnap(nodeMap.values()) also runs before any DOM mutation in renderSessions.
    if (liveChanged) {
      patchKeyedList(liveBox, liveItems, 2);
    } else if (liveBox) {
      liveBox._kF = 0;
      if (state.ok) liveBox._kR = 1;
    }
    setText($("#live-count"), liveCountText);
    // Active pane settles straight into read-done on completion.
    if (view === "pane" && current) markPaneSeen(current);

    // Collapsed 54px Icon Rail: single compact Workers summary trigger (Scheme A, #t81896)
    const railLiveEl = $("#rail-live");
    const railSepEl = $("#rail-live-sep");
    if (railLiveEl) {
      if (railSepEl && railSepEl.hidden) railSepEl.hidden = false;
      let extBlocked = 0, runningNow = 0, waitingNow = 0, doneUnread = 0;
      for (let i = 0; i < live.length; i++) {
        const s = live[i];
        const st = s.pane_id ? effectiveAgentStatus(s) : s.status;
        if (!s.pane_id && st === "blocked") extBlocked++;
        else if (st === "working" || st === "starting" || st === "retrying") runningNow++;
        else if (st === "waiting") waitingNow++;
        else if (s.pane_id && st === "done") doneUnread++;
      }
      const blockedTotal = blockedPanes.length + extBlocked;
      const errTotal = activeErrPanes.length;
      const busyTotal = runningNow + waitingNow;
      const railDotSt = blockedTotal > 0 ? "blocked"
        : errTotal > 0 ? "error"
        : runningNow > 0 ? "working"
        : waitingNow > 0 ? "waiting"
        : doneUnread > 0 ? "done"
        : "";
      const tipParts = [];
      if (busyTotal > 0) tipParts.push(tx("side.liveAllRunning", "{n} 个在跑", { n: busyTotal }));
      if (blockedTotal > 0) tipParts.push(tx("side.liveBlockedCount", "{n} 等你", { n: blockedTotal }));
      if (errTotal > 0) tipParts.push(tx("side.liveErrCount", "{n} 异常", { n: errTotal }));
      if (!tipParts.length && doneUnread > 0) tipParts.push(tx("side.liveDoneCount", "{n} 刚完工", { n: doneUnread }));
      const railTip = tipParts.length
        ? tx("side.railWorkersTip", "工作中 · {text}", { text: tipParts.join(" · ") })
        : tx("side.railWorkers", "工作中");
      const sideExpanded = drawerShell().isOverlaySidebar()
        ? !!drawerShell().sidebarOverlayOpen
        : !drawerShell().sidebarCollapsed;
      const expStr = sideExpanded ? "true" : "false";
      if (railLiveEl.firstElementChild?.id === "rail-workers-btn") {
        const railBtn = railLiveEl.firstElementChild;
        const railDot = $("#rail-workers-dot");
        if (railBtn.title !== railTip) railBtn.title = railTip;
        if (railBtn.getAttribute?.("aria-label") !== railTip) railBtn.setAttribute?.("aria-label", railTip);
        if (railBtn.getAttribute?.("aria-expanded") !== expStr) railBtn.setAttribute?.("aria-expanded", expStr);
        if (railDot) {
          const wantDotHid = !railDotSt;
          if (railDot.hidden !== wantDotHid) railDot.hidden = wantDotHid;
          const dotCls = railDotSt ? `sr-dot ${railDotSt}` : "sr-dot";
          if (railDot.className !== dotCls) railDot.className = dotCls;
        }
      } else {
        const dotAttr = railDotSt ? `class="sr-dot ${esc(railDotSt)}"` : 'class="sr-dot" hidden';
        const html = `<button type="button" class="sr-btn sr-workers-btn" id="rail-workers-btn" aria-controls="side-full" aria-expanded="${expStr}" title="${esc(railTip)}" aria-label="${esc(railTip)}">${RAIL_WORKERS_SVG}<span ${dotAttr} id="rail-workers-dot" aria-hidden="true"></span></button>`;
        if (railLiveEl._railHtml !== html) {
          railLiveEl._railHtml = html;
          railLiveEl.innerHTML = html;
        }
      }
    }

    const recentCntEl = $("#recent-inline-cnt");
    if (activeRecentQuery) {
      syncRecentFindUI();
      if (recentCntEl) {
        if (recentCntEl.hidden) recentCntEl.hidden = false;
        setText(recentCntEl, String(recentMatchCount));
      }
      if (recGrp && recGrp.hidden !== false) recGrp.hidden = false;
    } else {
      const findBtn = $("#recent-find-btn");
      if (findBtn) findBtn._emptyHidden = recentTotalCount === 0;
      syncRecentFindUI();
      if (recentCntEl) {
        if (!recentCntEl.hidden) recentCntEl.hidden = true;
        setText(recentCntEl, "");
      }
      if (findBtn) {
        const wantFindHid = recentFindOpen || recentTotalCount === 0;
        if (findBtn.hidden !== wantFindHid) findBtn.hidden = wantFindHid;
      }
      if (recGrp && recGrp.hidden !== false) recGrp.hidden = false;
    }

    if (recentChanged) {
      patchKeyedList(recentBox, recentSpecs, 3);
    } else if (recentBox) {
      recentBox._kF = 0;
      if (recentSpecs.some((it) => it.key?.[0] !== "_")) recentBox._kR = 1;
    }
    const lf = liveBox?._kF, rf = recentBox?._kF;
    if (!sideScrollHydrating && (lf || rf || (grpB.size && wasHid !== !!recGrp?.hidden))) {
      const fl = [...grpB, ...(lf || [])];
      if (rf) for (const [e, t] of rf) fl.push([e, t, recGrp]);
      gmFlip(fl, $(".side-scroll"));
    }
    syncSideActive({ skipBadge: true });
  }
  // Look up the open session again in a moment (a few times at most).
  let extSoonT = null, extSoonN = 0;
  function extSoon() {
    if (extSoonT || extSoonN >= 15) return;
    extSoonN++;
    extSoonT = setTimeout(() => { extSoonT = null; if (view === "ext") loadExternal(); }, 1500);
  }
  function extWorking(gone) {
    const box = $("#x-working");
    const e = !gone && !extCur?.startsWith("h:") && ext.find((x) => x.id === extCur);
    const st = e && e.live ? e.status : "";
    const text = { working: tx("ext.stillRunningThere", "{app}里还在跑…", { app: (e && e.app) || tx("ext.otherTerm", "另一个终端") }), blocked: tx("ext.st.blocked", "等电脑那边确认") }[st] || "";
    const prev = box.hidden ? "" : box.textContent;
    if (!text) { box.hidden = true; return; }
    if (text === prev) return;
    const was = nearBottom($("#x-thread"));
    box.className = "working-row " + st;
    box.innerHTML = `<span class="dot ${st}"></span>${esc(text)}`;
    box.hidden = false;
    stick($("#x-thread"), was);
  }
  function buildHandoffPrompt(spec) {
    const cleanName = String(spec?.name || "").trim();
    const norm = cleanName.toLowerCase();
    const livePeers = [];
    const manyMachines = (state.machines || []).length > 1;
    for (const a of (state.agents || [])) {
      if (!a || !a.is_agent || a.name === ROUTER || effectiveAgentStatus(a) === "gone") continue;
      const n = String(title(a) || "").trim();
      if (n.toLowerCase() === norm) {
        livePeers.push({
          key: "p:" + a.pane_id,
          engine: KIND_LABEL[a.kind] || a.kind || "",
          cwdBase: a.cwd ? base(tilde(a.cwd)) : "",
          machine: manyMachines && a.machine ? machineName(a.machine) : "",
        });
      }
    }
    for (const e of (ext || [])) {
      if (!e || !e.live) continue;
      const n = String(extName(e) || "").trim();
      if (n.toLowerCase() === norm) {
        livePeers.push({
          key: "x:" + e.id,
          engine: e.app || KIND_LABEL[e.kind] || e.kind || "",
          cwdBase: e.cwd ? base(tilde(e.cwd)) : "",
          machine: manyMachines && e.machine ? machineName(e.machine) : "",
        });
      }
    }
    let extra = "";
    if (livePeers.length > 1) {
      const others = livePeers.filter((p) => p.key !== spec.key);
      const eng = String(spec.engine || "").trim();
      const cwd = String(spec.cwdBase || "").trim();
      const mach = manyMachines ? String(spec.machine || "").trim() : "";
      if (eng && others.every((o) => o.engine !== eng)) {
        extra = eng;
      } else if (cwd && others.every((o) => o.cwdBase !== cwd)) {
        extra = cwd;
      } else if (mach && others.every((o) => o.machine !== mach)) {
        extra = mach;
      } else {
        extra = [eng, cwd, mach].filter(Boolean).join(" · ");
      }
    }
    return extra
      ? tx("handoff.promptDisambig", "帮我盯着「{name}」（{extra}），有进展或需要我确认的时候告诉我。", { name: cleanName, extra })
      : tx("handoff.promptSimple", "帮我盯着「{name}」，有进展或需要我确认的时候告诉我。", { name: cleanName });
  }
  function handoffSessionToCollie(spec) {
    if (!spec?.name) return;
    const promptText = buildHandoffPrompt(spec);
    if (location.hash !== "#/collie") {
      location.hash = "#/collie";
      route();
    } else if (view !== "collie") {
      route();
    }
    sendSuper(promptText);
  }
  function renderExtHead(gone) {
    extWorking(gone);
    syncQuotaContext();
    if (extCur?.startsWith("h:")) return renderHistHead(extCur.slice(2));
    $("#x-tag").textContent = tx("ext.readonly", "只读");
    $("#x-forget").hidden = true;
    $("#x-takeover").textContent = tx("ext.takeover", "一键接管");
    $("#x-takeover").className = "btn ghost small";
    $("#x-composer").hidden = true;
    const xh = $("#x-handoff");
    if (xh) xh.hidden = true;
    const e = ext.find((x) => x.id === extCur);
    if (!e) {
      $("#x-status").textContent = gone ? tx("st.gone", "已退出") : tx("ext.connectingMachine", "正在连接那台电脑…");
      $("#x-status").className = "status " + (gone ? "ended" : "unknown");
      $("#x-takeover").disabled = true;
      if (!gone) extSoon();
      return;
    }
    $("#x-name").textContent = extName(e);
    const xKindEl = $("#x-kind");
    if (xKindEl) {
      const eb = renderEngineModelBadge({ kind: e.kind, model: e.model, effort: e.effort, machine: e.machine || "", allowCatalogDefault: false, className: "eng-meta-sm" });
      xKindEl.classList.add("is-eng-badge");
      xKindEl.innerHTML = eb.html;
      xKindEl.title = eb.tip || engineDisplayName(e.kind);
    }
    $("#x-status").textContent = gone ? tx("st.gone", "已退出") : tx("ext.runningApp", "正在运行 · {app}", { app: e.app || tx("ext.otherTerm", "另一个终端") });
    $("#x-status").className = "status " + (gone ? "ended" : "unknown");
    $("#x-cwd").textContent = (e.machine ? machineName(e.machine) + " · " : "") + tilde(e.cwd);
    const app = e.app || tx("ext.otherTerm", "另一个终端");
    if (!e.live && !gone) {
      // A desktop app's conversation that is not running right now.
      $("#x-tag").textContent = e.can_send ? tx("ext.chatable", "可对话") : tx("ext.readonly", "只读");
      $("#x-status").textContent = tx("ext.lastActive", "上次活动 {ago} · {app}", { ago: ago(e.updated || e.started), app });
      $("#x-status").className = "status ended";
      $("#x-takeover").hidden = !e.can_take_over;
      $("#x-takeover").disabled = false;
      $("#x-takeover").textContent = tx("ext.continueInHerdr", "在 herdr 里继续");
      $("#x-takeover").className = "btn ghost small";
      $("#x-composer").hidden = !e.can_send;
      if (e.can_send) $("#x-hint").textContent = e.kind === "agy" ? tx("ext.viaAgy", "经 Antigravity 送达") : tx("ext.viaCodexApp", "经 Codex App 送达");
      $("#x-note").textContent = e.can_send ? ""
        : (e.read_only || "") + (e.can_take_over ? tx("ext.canContinueHint", "。也可以在 herdr 里用同一个会话继续，之后就能在这里对话。") : "");
      return;
    }
    if (xh) xh.hidden = !!gone || !e.live;
    $("#x-takeover").hidden = !e.can_take_over;
    $("#x-note").textContent = gone ? tx("ext.processExited", "这个进程已经退出了。")
        : !e.session ? tx("ext.noSessionYet", "它跑在 {app} 里，还没有会话记录，所以没法接管。", { app })
        : e.can_take_over
          ? tx("ext.readonlyTakeoverNote", "它跑在 {app} 里，Collie 只能看，不能往里面打字。接管会先结束那边的进程（相当于按 Ctrl-C），再在 herdr 里接着同一个会话继续，之后就能在这里和它对话。", { app })
          : tx("ext.readonlyOnlyNote", "它跑在 {app} 里，Collie 目前只能查看。", { app });
    $("#x-takeover").disabled = !!gone || !e.session;
    if (e.status && !gone) {
      $("#x-status").textContent = `${{ working: tx("ext.st.runningShort", "正在跑"), waiting: tx("ext.st.waiting", "在等后台任务"), idle: tx("ext.st.idlePrompt", "空闲，等你发话"), blocked: tx("ext.st.blocked", "等电脑那边确认") }[e.status] || tx("ext.st.running", "正在运行")} · ${app}`;
      $("#x-status").className = "status " + e.status;
    }
    if (e.can_send && !gone) {
      // It takes messages where it runs: no need to take it over.
      $("#x-tag").textContent = tx("ext.chatable", "可对话");
      $("#x-composer").hidden = false;
      $("#x-takeover").className = "btn ghost small";
      $("#x-hint").textContent = e.kind === "agy" ? tx("ext.viaAgy", "经 Antigravity 送达") : e.app === "Codex 桌面版" ? tx("ext.viaCodexApp", "经 Codex App 送达") : e.kind === "codex" ? tx("ext.viaCodexBg", "经 Codex 后台送达") : tx("ext.viaInbox", "经会话收件箱送达");
      $("#x-note").textContent = "";
    } else if (!gone && e.read_only) {
      $("#x-note").textContent = e.read_only + (e.session && e.can_take_over
        ? tx("ext.takeoverSuffix", "。接管会先结束那边的进程（相当于按 Ctrl-C），再在 herdr 里接着同一个会话继续。")
        : "");
    }
  }
  $("#x-handoff")?.addEventListener("click", () => {
    if (!extCur || extCur.startsWith("h:")) return;
    const e = ext.find((x) => x.id === extCur);
    if (!e || !e.live) return;
    handoffSessionToCollie({
      key: "x:" + e.id,
      name: extName(e),
      engine: e.app || KIND_LABEL[e.kind] || e.kind || "",
      cwdBase: e.cwd ? base(tilde(e.cwd)) : "",
      machine: e.machine ? machineName(e.machine) : "",
    });
  });
  bindComposer($("#x-composer"), $("#x-input"), async (text) => {
    const e = ext.find((x) => x.id === extCur);
    if (!e) throw new Error(tx("ext.sessionEndedErr", "这个会话已经结束了"));
    const r = await api(`/api/external/${encodeURIComponent(e.id)}/send`, { body: { text } });
    if (r.note) toast(r.note, "attn");
  }, () => { // files go to the computer it runs on (through its hub, if another)
    const e = ext.find((x) => x.id === extCur);
    return e?.hub ? tagged(e.machine || "", e.hub) : e?.machine || "";
  });
  let extStreamSeq = 0;
  let extRetryTimer = 0;
  let extFallbackTimer = 0;
  function closeExt() {
    extStreamSeq++;
    if (extRetryTimer) { clearTimeout(extRetryTimer); extRetryTimer = 0; }
    if (extFallbackTimer) { clearTimeout(extFallbackTimer); extFallbackTimer = 0; }
    extStream?.close();
    extStream = null;
  }
  function reconnectExtStream(forceRecycle = false) {
    if (view !== "ext" || !extCur || extCur.startsWith("h:")) return;
    const closed = !extStream || extStream.readyState === esClosedState();
    if (closed || forceRecycle) {
      openExt(extCur, null, { preserve: true });
    }
  }
  const handleSideWorkerClick = (ev) => {
    if (ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey || ev.button !== 0) return;
    if (ev.target.closest(".item-th-btn, .item-close-btn")) return;
    const item = ev.target.closest("a.item[data-side-worker]") || ev.target.closest("a.item[data-archive-only]");
    if (!item) return;
    ev.preventDefault();
    openWorkerFromAnywhere({
      worker: item.dataset.sideWorker || "",
      paneId: item.dataset.paneId || "",
      histId: item.dataset.histId || "",
      archiveOnly: item.dataset.archiveOnly === "1",
    });
    // Opening the worker drawer counts as viewing the pane: settle its herd cue while keeping it highlighted until closed.
    if (item.dataset.paneId) {
      markPaneSeen(item.dataset.paneId);
      renderSessions();
    }
  };
  $("#live-list").addEventListener("click", (ev) => {
    const closeBtn = ev.target.closest(".item-close-btn");
    if (closeBtn) {
      ev.preventDefault();
      ev.stopPropagation();
      void closeLiveSession({
        paneId: closeBtn.dataset.sideClosePane || "",
        worker: closeBtn.dataset.sideCloseWorker || "",
        workspaceId: closeBtn.dataset.sideCloseWs || "",
      });
      return;
    }
    if (ev.target.closest("[data-act=live-more]")) {
      ev.preventDefault();
      liveRevealTarget = null;
      liveAll = !liveAll;
      store.set("liveAll", liveAll);
      renderSessions();
      return;
    }
    handleSideWorkerClick(ev);
  });
  $("#rail-live")?.addEventListener("click", (ev) => {
    if (ev.button && ev.button !== 0) return;
    const btn = ev.target?.closest?.("#rail-workers-btn, .sr-workers-btn");
    if (!btn) return;
    ev.preventDefault();
    if (liveGroup && !liveGroup.open) {
      liveGroup.open = true;
      store.set("liveGroupOpen", true);
    }
    drawerShell().setSidebarCollapsed(false);
    const sideScrollEl = $(".side-scroll");
    if (sideScrollEl) sideScrollEl.scrollTop = 0;
    else liveGroup?.scrollIntoView?.({ block: "nearest" });
    const liveListEl = $("#live-list");
    const focusTarget = ev.detail === 0
      ? (liveListEl?.querySelector?.("a.item, button") || liveGroup?.querySelector?.("summary") || liveListEl)
      : (liveListEl || liveGroup);
    focusTarget?.focus?.({ preventScroll: true });
  });
  $("#recent-add-btn")?.addEventListener("click", (e) => {
    e.preventDefault();
    e.stopPropagation();
    drawerShell().closeSidebarOverlay();
    openLauncher({ mode: "agent" });
  });
  $("#shell-add-btn")?.addEventListener("click", (e) => {
    e.preventDefault();
    e.stopPropagation();
    drawerShell().closeSidebarOverlay();
    openLauncher({ mode: "shell" });
  });
  $("#rail-peers")?.addEventListener("click", () => openPeerModal("auto"));
  $("#nav-peers")?.addEventListener("click", () => openPeerModal("auto"));
  $("#recent-list").addEventListener("click", (ev) => {
    if (ev.target.closest("[data-act=recent-expand]")) {
      ev.preventDefault();
      extAll = !extAll; store.set("extAll", extAll);
      renderExt();
      return;
    }
    if (ev.target.closest("[data-act=recent-find-clear]")) {
      ev.preventDefault();
      closeRecentFind({ refocusBtn: false });
      return;
    }
    handleSideWorkerClick(ev);
  });
  async function openExt(id, restore = null, opts = null) {
    closeExt();
    extCur = id;
    if (id.startsWith("h:")) return openHist(id.slice(2), restore);
    const preserve = !!(opts && opts.preserve);
    const el = $("#x-thread");
    if (!preserve || !el._msgs) {
      el._msgs = null;
      el._restore = restore && !restore.atBottom ? restore : null;
      primeThread(el, "x:" + id);
      resetEarlier(el, (c) => `/api/external/${encodeURIComponent(id)}/earlier?before=${c}`);
    }
    extSoonN = 0;
    if (!ext.some((e) => e.id === id)) void loadExternal();
    renderExtHead();
    const mySeq = extStreamSeq;
    const mine = () => view === "ext" && extCur === id && extStreamSeq === mySeq;
    // Reconnect SSE automatically while preserving on-screen content.
    let tries = 0, received = false;
    const connect = () => {
      if (!mine()) return;
      const es = extStream = openES(`/api/external/${encodeURIComponent(id)}/chat`);
      const here = () => mine() && extStream === es;
      const show = (msgs) => {
        keepThread("x:" + id, msgs);
        drawThread(msgs, el, tx("ext.noMsgsYet", "这个会话还没有消息。"));
        extWorking();
      };
      // Finite snapshot read while remote stream warms up.
      if (extFallbackTimer) { clearTimeout(extFallbackTimer); extFallbackTimer = 0; }
      const fallback = extFallbackTimer = setTimeout(async () => {
        if (extFallbackTimer === fallback) extFallbackTimer = 0;
        if (received || !here()) return;
        if (el.querySelector(".thread-skel")) el.innerHTML = `<div class="thread-empty">${esc(tx("ext.readingRemote", "正在读取远端会话记录…"))}</div>`;
        try {
          const p = await api(`/api/external/${encodeURIComponent(id)}/snapshot`, { timeout: 12000 });
          if (!received && here() && Array.isArray(p.msgs)) show(applyPatch(el, p));
        } catch {
          if (!received && here() && !el._msgs) el.innerHTML = `<div class="thread-empty">${esc(tx("ext.waitingStream", "暂时读不到会话记录，正在等待实时连接…"))}</div>`;
        }
      }, 4000);
      es.addEventListener("meta", (ev) => {
        if (!here()) return;
        tries = 0; extSoonN = 0;
        if (!ext.some((e) => e.id === id)) loadExternal();
        if (!JSON.parse(ev.data).structured) {
          received = true;
          clearTimeout(fallback);
          el.innerHTML = `<div class="thread-empty">${esc(tx("ext.notFoundRec", "还没有找到这个会话的记录。"))}</div>`;
        }
      });
      el._redraw = () => { if (here()) show(threadMsgs(el)); };
      es.addEventListener("patch", (ev) => {
        if (!here()) return;
        received = true;
        clearTimeout(fallback);
        show(applyPatch(el, JSON.parse(ev.data)));
      });
      es.addEventListener("messages", (ev) => { // an older computer
        if (!here()) return;
        received = true;
        clearTimeout(fallback);
        el._msgs = null; el._older = null;
        show(JSON.parse(ev.data));
      });
      es.addEventListener("gone", () => {
        if (!here()) return;
        clearTimeout(fallback);
        if (el.querySelector(".thread-skel")) el.innerHTML = `<div class="thread-empty">${esc(tx("ext.endedEmpty", "这个会话已经结束了。"))}</div>`;
        closeExt();
        renderExtHead(true);
      });
      es.onerror = () => {
        if (!here() || es.readyState !== esClosedState()) return;
        if (++tries > 20) { renderExtHead(true); return; }
        if (!el._msgs && !el.querySelector(".msg")) el.innerHTML = `<div class="thread-empty">${esc(tx("ext.retryingConn", "连不上那台电脑，正在重试…"))}</div>`;
        if (extRetryTimer) clearTimeout(extRetryTimer);
        extRetryTimer = setTimeout(() => { extRetryTimer = 0; if (here() && !document.hidden) connect(); }, Math.min(1000 * tries, 5000));
      };
    };
    connect();
  }
  $("#x-takeover").addEventListener("click", async () => {
    if (extCur?.startsWith("h:")) return continueHist(extCur.slice(2));
    const e = ext.find((x) => x.id === extCur);
    if (!e) return;
    const app = e.app || tx("ext.otherTerm", "另一个终端");
    if (e.live && !confirm(tx("ext.takeoverConfirm", "接管「{name}」？\n\n会先结束 {app} 里的这个 {kind} 进程（相当于按 Ctrl-C），然后在 herdr 里用同一个会话继续。{app} 那边会回到命令行。", { name: extName(e), app, kind: KIND_LABEL[e.kind] || e.kind }))) return;
    const b = $("#x-takeover");
    const prevLabel = b.textContent;
    b.disabled = true; b.textContent = e.live ? tx("ext.takingOver", "接管中…") : tx("common.starting", "启动中…");
    try {
      const r = await api(`/api/external/${encodeURIComponent(e.id)}/takeover`, { body: {} });
      toast(e.live ? tx("ext.takenOverToast", "已在 herdr 里接管") : tx("ext.continuedToast", "已在 herdr 里继续"));
      ext = ext.filter((x) => x.id !== e.id);
      renderExt();
      replaceHash("#/p/" + encodeURIComponent(r.pane_id));
      route();
    } catch (err) {
      toast(err.message, "attn");
      b.disabled = false;
    } finally { b.textContent = prevLabel; }
  });

