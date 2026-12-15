  // ───────────────────────────── Collie conversation search
  let searchTimer = 0, searchAbort = null, searchSeq = 0;
  let superSearchOpen = false, collieMenuOpen = false, closeSuperSearchFn = null, openSuperSearchWithQueryFn = null, openSuperSearchForTopicsFn = null;
  const hasTopRightOverlay = () => !!(superSearchOpen || collieMenuOpen);
  function closeCollieMenus() {
    collieMenuOpen = false;
    $$(".menu").forEach((m) => { if (!m.hidden) m.hidden = true; });
  }
  function closeAllColliePopovers() {
    closeCollieMenus();
    if (superSearchOpen) closeSuperSearchFn?.(false);
    closeCollieHeadPop();
  }
  const SEARCH_TASK_COLLAPSED_N = 3;
  const SEARCH_TOPIC_COLLAPSED_N = 3;
  let searchQuery = "", searchHits = [], searchTotal = 0, searchHasMore = false, searchIdx = -1;
  let searchTasks = [], searchTasksExpanded = false, searchFlat = [];
  let searchTopics = [], searchTopicsExpanded = false, searchScopeMode = "all";
  {
    const MY_TIMELINE_PAGE_SIZE = 30;
    let searchWorkers = null, searchMemories = null, searchRemoteTopics = null, searchPending = false, searchLastScope = "all";
    let searchNextCursor = "", searchHitsLoadingMore = false, searchHitsMoreAbort = null;
    let myTimelineItems = [], myTimelineTotal = 0, myTimelineHasMore = false, myTimelineCursor = "";
    let myTimelineLoaded = false, myTimelineLoading = false, myTimelineSeq = 0, myTimelineAbort = null;
    const btn = $("#super-search-btn"), wrap = $("#super-search"), card = $("#super-search-card"), input = $("#super-search-input");
    const scopeBtn = $("#super-search-scope");
    const scopeTabsWrap = $("#super-search-scopes");
    const getScopeTabs = () => Array.from(scopeTabsWrap?.querySelectorAll?.("[data-ss-scope]") || []);
    const clearBtn = $("#super-search-clear"), closeBtn = $("#super-search-close");
    const metaEl = $("#super-search-meta"), panel = $("#super-search-panel");
    const headEl = $("#super-search-head"), listEl = $("#super-search-list");
    const hintEl = $("#super-search-hint");
    const isMac = /Mac|iPhone|iPad/.test(navigator.platform || "");
    const syncSearchBtnTitle = () => {
      if (btn && matchMedia("(pointer: fine)").matches) {
        btn.title = tx("collie.searchShortcut", "搜索对话 ({key})", { key: isMac ? "⌘K" : "Ctrl+K" });
      }
    };
    const syncSearchScopeUI = () => {
      const isTopic = searchScopeMode === "topic";
      const isMine = searchScopeMode === "mine";
      wrap?.classList?.toggle("is-scope-topic", isTopic);
      wrap?.classList?.toggle("is-scope-mine", isMine);
      if (scopeBtn) {
        scopeBtn.hidden = !isTopic;
        const lbl = scopeBtn.querySelector?.(".ss-scope-label");
        if (lbl) lbl.textContent = tx("search.scopeTopic", "话题");
        scopeBtn.title = tx("search.scopeTopicClearTitle", "退出话题过滤，搜索全部");
        scopeBtn.setAttribute?.("aria-label", tx("search.scopeTopicClearAria", "退出话题过滤，搜索全部"));
      }
      if (scopeTabsWrap) {
        scopeTabsWrap.setAttribute?.("aria-label", tx("search.scopesAria", "搜索范围"));
        for (const tab of getScopeTabs()) {
          const sc = tab.dataset?.ssScope || tab.getAttribute?.("data-ss-scope") || "";
          const on = sc === searchScopeMode;
          tab.setAttribute?.("aria-selected", String(on));
          tab.tabIndex = on ? 0 : -1;
          if (sc === "all") tab.textContent = tx("search.scopeAll", "全部");
          else if (sc === "mine") tab.textContent = tx("search.scopeMine", "我发的");
          else if (sc === "topic") tab.textContent = tx("search.scopeTopic", "话题");
        }
      }
      if (input) {
        input.placeholder = isTopic
          ? tx("search.placeholderTopic", "搜索全部历史话题…")
          : isMine
            ? tx("search.placeholderMine", "搜索我发过的消息…")
            : tx("search.placeholder", "搜索对话或任务（多词用空格分隔）…");
      }
    };
    syncSearchBtnTitle();
    syncSearchScopeUI();
    const formatUserTimelineSnippet = (eOrText) => {
      const compactLine = (s) => String(s || "").replace(/\s+/g, " ").trim();
      if (typeof eOrText === "string") {
        const s = eOrText.trim();
        if (!s || /^\[image:[^\]]+\]$/i.test(s)) return tx("collie.imageMsg", "图片消息");
        return s;
      }
      const e = eOrText || {};
      let raw = String(e.text || "");
      const pickedIdx = raw.indexOf("\n\n[The human picked");
      if (pickedIdx >= 0) raw = raw.slice(0, pickedIdx);
      let text = "";
      if (typeof splitUserAttachmentBlock === "function") {
        const split = splitUserAttachmentBlock(raw);
        if (split.body.trim()) {
          text = typeof inPlaceReplySummaryText === "function"
            ? inPlaceReplySummaryText({ ...e, text: split.body })
            : compactLine(split.body);
        } else if (split.paths.length) {
          const base = String(split.paths[0] || "").split(/[\\/]/).pop();
          text = base ? `📎 ${base}` : tx("collie.attachMsg", "附件消息");
        }
      }
      if (!text) {
        if (typeof inPlaceReplySummaryText === "function") text = inPlaceReplySummaryText({ ...e, text: raw });
        else text = compactLine(raw);
      }
      if (!text || /^\[image:[^\]]+\]$/i.test(text)) {
        if (/\[image:[^\]]+\]/i.test(raw)) text = tx("collie.imageMsg", "图片消息");
        else if (Array.isArray(e.files) && e.files.length) text = `📎 ${String(e.files[0]).split(/[\\/]/).pop() || tx("collie.attachMsg", "附件消息")}`;
        else text = compactLine(raw);
      }
      return text.length > 140 ? text.slice(0, 140).trimEnd() + "…" : text;
    };
    const collectLocalMyMessages = () => {
      const src = Array.isArray(sup?.entries) ? sup.entries : [];
      if (!src.length) return [];
      const known = typeof allKnownEntries === "function" ? allKnownEntries() : src;
      const byId = new Map();
      for (const k of known) {
        if (k?.id) byId.set(k.id, k);
      }
      const out = [];
      const seen = new Set();
      for (let i = src.length - 1; i >= 0; i--) {
        const e = src[i];
        if (!e || !e.id || e.role !== "user" || seen.has(e.id)) continue;
        if (typeof isPendingChatDelete === "function" && isPendingChatDelete(e.id)) continue;
        seen.add(e.id);
        let targetId = "";
        if (e.in_place && e.re?.entry) {
          let tid = typeof resolveVisibleEntryId === "function" ? resolveVisibleEntryId(e.id, known) : e.re.entry;
          if (!tid || tid === e.id) tid = e.re.entry;
          if (tid && tid !== e.id) targetId = tid;
        }
        let topic = cleanTopicText(e.topic || "");
        if (!topic && targetId && byId.get(targetId)?.topic) {
          topic = cleanTopicText(byId.get(targetId).topic);
        }
        out.push({
          id: e.id,
          role: "user",
          at: e.at,
          snippet: formatUserTimelineSnippet(e),
          topic,
          in_place: !!e.in_place,
          target_id: targetId,
          source_label: e.source_label || "",
          _local: true,
        });
      }
      out.sort((a, b) => entryIdNum(b.id) - entryIdNum(a.id) || toValidTs(b.at) - toValidTs(a.at));
      return out;
    };
    const getMergedMyTimeline = () => {
      const byId = new Map();
      for (const h of myTimelineItems) {
        if (!h || !h.id || h.role !== "user") continue;
        if (typeof isPendingChatDelete === "function" && isPendingChatDelete(h.id)) continue;
        byId.set(h.id, h);
      }
      for (const h of collectLocalMyMessages()) {
        if (!byId.has(h.id)) byId.set(h.id, h);
      }
      const out = Array.from(byId.values());
      out.sort((a, b) => entryIdNum(b.id) - entryIdNum(a.id) || toValidTs(b.at) - toValidTs(a.at));
      return out;
    };
    const searchLocalMyMessages = (q) => {
      const raw = String(q || "").trim().toLowerCase();
      if (!raw) return [];
      const terms = [...new Set(raw.split(/\s+/).filter(Boolean))];
      if (!terms.length) return [];
      return collectLocalMyMessages().filter((h) => {
        const hay = `${h.snippet || ""} ${h.topic || ""} ${h.source_label || ""}`.toLowerCase();
        return terms.every((tm) => hay.includes(tm));
      });
    };
    const cleanSearchTopicTitle = (raw) => {
      const s = typeof cleanNotebookTitle === "function" ? cleanNotebookTitle(raw) : cleanTopicText(raw);
      return s || cleanTopicText(raw);
    };
    const collectLocalTopics = () => {
      const src = [...(Array.isArray(sup?.topics) ? sup.topics : []), ...(Array.isArray(sup?.threads) ? sup.threads : [])];
      const out = [];
      const seenRoot = new Set();
      for (const t of src) {
        const rootId = String(t?.root_id || "").trim();
        if (!rootId || seenRoot.has(rootId)) continue;
        const latestId = String(t.latest_id || rootId).trim();
        if (typeof isPendingChatDelete === "function" && isPendingChatDelete(latestId || rootId)) continue;
        const rawTopic = cleanTopicText(t.topic || "");
        const totalCount = Number(t.total_count) || 0;
        if (!rawTopic && totalCount < 2) continue;
        const title = cleanSearchTopicTitle(t.title || rawTopic);
        if (!title) continue;
        seenRoot.add(rootId);
        const fullTitle = cleanSearchTopicTitle(t.full_title || "") || title;
        const topic = rawTopic || title;
        const topicKey = normalizeTopicKey(topic);
        const entryIds = Array.isArray(t.entry_ids) ? t.entry_ids.map((x) => String(x || "").trim()).filter(Boolean) : [];
        out.push({
          key: rawTopic && topicKey ? "tp:" + topicKey : "tp:r:" + rootId,
          topic,
          topicKey,
          title,
          fullTitle,
          preview: String(t.preview || "").trim(),
          atMs: toValidTs(t.latest_at),
          rootId,
          latestId,
          focusId: String(t.focus_id || latestId || rootId).trim(),
          entryId: latestId || rootId,
          entryIds,
          totalCount,
          pinned: !!t.pinned,
          local: true,
        });
      }
      out.sort((a, b) => (b.atMs || 0) - (a.atMs || 0) || entryIdNum(b.latestId) - entryIdNum(a.latestId));
      return out;
    };
    const searchTopicsLocal = (q) => {
      const raw = String(q || "").trim().toLowerCase();
      if (!raw) return collectLocalTopics();
      const terms = [...new Set(raw.split(/\s+/).filter(Boolean))];
      if (!terms.length) return collectLocalTopics();
      const scored = [];
      for (const item of collectLocalTopics()) {
        const titleLow = `${item.title} ${item.fullTitle} ${item.topic}`.toLowerCase();
        const hayLow = item.preview ? `${titleLow} ${item.preview.toLowerCase()}` : titleLow;
        if (!terms.every((tm) => hayLow.includes(tm))) continue;
        const normTitle = item.title.toLowerCase();
        const normTopic = item.topic.toLowerCase();
        let rank = 3;
        if (normTitle === raw || normTopic === raw) rank = 0;
        else if (terms.every((tm) => titleLow.includes(tm))) {
          rank = normTitle.startsWith(terms[0]) || normTopic.startsWith(terms[0]) ? 1 : 2;
        }
        scored.push({ item, rank });
      }
      scored.sort((a, b) => a.rank - b.rank
        || Number(b.item.pinned) - Number(a.item.pinned)
        || (b.item.atMs || 0) - (a.item.atMs || 0)
        || entryIdNum(b.item.latestId) - entryIdNum(a.item.latestId));
      return scored.map((x) => x.item);
    };
    const mergeTopicSearchResults = (q, localList, remoteData) => {
      const out = Array.isArray(localList) ? localList.slice() : [];
      const seenKeys = new Set();
      const seenEntries = new Set();
      for (const item of out) {
        if (item.topicKey) seenKeys.add(item.topicKey);
        const tkTitle = normalizeTopicKey(item.title);
        if (tkTitle) seenKeys.add(tkTitle);
        if (item.rootId) seenEntries.add(item.rootId);
        if (item.latestId) seenEntries.add(item.latestId);
        for (const eid of item.entryIds || []) seenEntries.add(eid);
      }
      const remoteHits = Array.isArray(remoteData?.results) ? remoteData.results : [];
      for (const h of remoteHits) {
        const rt = h?.route || {};
        const rawTopic = cleanTopicText(rt.topic || "");
        if (!rawTopic) continue;
        const thread = String(rt.thread || h.thread || "").trim();
        if (thread && thread !== "chat:main") continue;
        const topicKey = normalizeTopicKey(rawTopic);
        if (!topicKey || seenKeys.has(topicKey)) continue;
        const rawEntry = String(rt.entry || "").trim();
        const safeEntry = /^e\d+$/.test(rawEntry) ? rawEntry : "";
        if (safeEntry && seenEntries.has(safeEntry)) continue;
        seenKeys.add(topicKey);
        if (safeEntry) seenEntries.add(safeEntry);
        const title = cleanSearchTopicTitle(h.title || rawTopic) || rawTopic;
        out.push({
          key: "tp:" + topicKey,
          topic: rawTopic,
          topicKey,
          title,
          fullTitle: title,
          preview: "",
          atMs: toValidTs(h.at),
          rootId: "",
          latestId: "",
          focusId: "",
          entryId: safeEntry,
          entryIds: safeEntry ? [safeEntry] : [],
          totalCount: 0,
          pinned: false,
          local: false,
        });
      }
      return out;
    };
    const highlightSnippet = (snippet, q) => highlightTermsHTML(snippet, q);
    const syncSearchActive = (scrollInto = true) => {
      if (!listEl || !input) return;
      const items = $$(".ss-item", listEl);
      items.forEach((el, idx) => {
        const on = idx === searchIdx;
        el.classList.toggle("active", on);
        el.setAttribute("aria-selected", String(on));
        if (on && scrollInto) el.scrollIntoView({ block: "nearest" });
      });
      const activeId = searchIdx >= 0 && items[searchIdx] ? items[searchIdx].id : "";
      if (activeId) input.setAttribute("aria-activedescendant", activeId);
      else input.removeAttribute("aria-activedescendant");
    };
    function showSearchPanel() {
      if (!panel || !input) return;
      panel.hidden = false;
      input.setAttribute("aria-expanded", "true");
    }
    window.__collieHideSearchPanel = () => {
      if (!panel || !input) return;
      panel.hidden = true;
      input.setAttribute("aria-expanded", "false");
      input.removeAttribute("aria-activedescendant");
    };
    const renderSearchResults = (q, hits, total, hasMore, opts = {}) => {
      const prevQuery = searchQuery;
      const scopeChanged = searchScopeMode !== searchLastScope;
      searchLastScope = searchScopeMode;
      const queryChanged = q !== prevQuery;
      const prevKey = !queryChanged && !scopeChanged && searchIdx >= 0 && searchFlat[searchIdx] ? searchFlat[searchIdx].key : "";
      searchQuery = q;
      searchHits = Array.isArray(hits) ? hits : [];
      searchTotal = Number(total) || 0;
      searchHasMore = !!hasMore;
      if (opts.nextCursor !== undefined) searchNextCursor = String(opts.nextCursor || "");
      else if (queryChanged || scopeChanged) searchNextCursor = "";
      if (queryChanged || scopeChanged) {
        searchTasksExpanded = false;
        searchTopicsExpanded = false;
        searchWorkers = null;
        searchMemories = null;
        searchRemoteTopics = null;
        searchHitsLoadingMore = false;
      }
      if (opts.workers !== undefined) searchWorkers = opts.workers;
      if (opts.memories !== undefined) searchMemories = opts.memories;
      if (opts.topics !== undefined) searchRemoteTopics = opts.topics;
      searchPending = !!opts.pendingRemote;
      const isTopicMode = searchScopeMode === "topic";
      const isMineMode = searchScopeMode === "mine";
      const isEmptyQuery = !q;
      const showMyTimeline = isEmptyQuery && !isTopicMode;
      const myRecentHits = showMyTimeline ? getMergedMyTimeline() : [];
      const parsedGlobal = (!isTopicMode && !isMineMode && !isEmptyQuery) ? parseTaskStatusPrefix(q) : { statusFilter: "", textQuery: "" };
      const skipGlobalTopics = !isTopicMode && (isMineMode || isEmptyQuery || !!parsedGlobal.statusFilter);
      const workerHasMore = !isTopicMode && !isMineMode && !!searchWorkers?.has_more;
      const memResults = !isTopicMode && !isMineMode && !isEmptyQuery && Array.isArray(searchMemories?.results) ? searchMemories.results : [];
      const memTotal = !isTopicMode && !isMineMode && !isEmptyQuery ? (Number(searchMemories?.total) || memResults.length) : 0;
      const memHasMore = !isTopicMode && !isMineMode && !isEmptyQuery && !!searchMemories?.has_more;
      const activeHits = (isTopicMode || showMyTimeline) ? [] : searchHits;
      searchTasks = (isTopicMode || isMineMode) ? [] : (isEmptyQuery ? collectArchivedWorkerTasks() : searchTasksLocal(q, searchWorkers?.results));
      searchTopics = isTopicMode
        ? (isEmptyQuery ? collectLocalTopics() : mergeTopicSearchResults(q, searchTopicsLocal(q), searchRemoteTopics))
        : (skipGlobalTopics ? [] : mergeTopicSearchResults(q, searchTopicsLocal(q), searchRemoteTopics));
      const topicHasMore = !isEmptyQuery && !skipGlobalTopics && !!searchRemoteTopics?.has_more;
      if (headEl) headEl.hidden = true;
      if (showMyTimeline && isMineMode && !myRecentHits.length && myTimelineLoaded && !myTimelineLoading) {
        searchFlat = [];
        if (metaEl) {
          metaEl.hidden = true;
          metaEl.textContent = "";
        }
        if (hintEl) hintEl.textContent = tx("search.hintDefault", "多词用空格分隔");
        if (listEl) listEl.innerHTML = `<div class="ss-empty">${esc(tx("search.emptyMineTimeline", "还没有发过消息"))}</div>`;
        searchIdx = -1;
        showSearchPanel();
        input?.removeAttribute("aria-activedescendant");
        return;
      }
      if ((isEmptyQuery || searchPending) && !myRecentHits.length && !searchTopics.length && !searchTasks.length && !activeHits.length && !memResults.length) {
        searchFlat = [];
        if (metaEl) {
          metaEl.hidden = true;
          metaEl.textContent = "";
        }
        if (hintEl) {
          hintEl.textContent = isTopicMode
            ? tx("search.hintTopicInput", "输入关键词搜索全部历史话题")
            : tx("search.hintDefault", "多词用空格分隔");
        }
        if (listEl) listEl.innerHTML = "";
        searchIdx = -1;
        window.__collieHideSearchPanel();
        return;
      }
      const shownTopics = (isTopicMode || searchTopicsExpanded) ? searchTopics : searchTopics.slice(0, SEARCH_TOPIC_COLLAPSED_N);
      const shownTasks = searchTasksExpanded ? searchTasks : searchTasks.slice(0, SEARCH_TASK_COLLAPSED_N);
      const chatTotal = (isTopicMode || showMyTimeline) ? 0 : (searchTotal || activeHits.length);
      const topicTotal = isTopicMode && !isEmptyQuery && !searchPending
        ? Math.max(searchTopics.length, Number(searchRemoteTopics?.total) || 0)
        : searchTopics.length;
      const totalCombined = topicTotal + searchTasks.length + chatTotal + memTotal;
      const shownCombined = shownTopics.length + shownTasks.length + activeHits.length + memResults.length;
      if (!isEmptyQuery && !shownTopics.length && !shownTasks.length && !activeHits.length && !memResults.length) {
        searchFlat = [];
        if (metaEl) {
          metaEl.hidden = false;
          metaEl.textContent = tx("search.countTotal", "{total} 条", { total: 0 });
        }
        if (hintEl) {
          hintEl.textContent = isTopicMode
            ? tx("search.hintTopicEmpty", "未找到匹配标题，可切换搜索全部对话正文")
            : isMineMode
              ? tx("search.hintMineEmpty", "未找到我发过的匹配消息，可切换搜索全部")
              : workerHasMore
                ? tx("search.hintWorkerMore", "还有任务命中，缩小关键词范围可查看")
                : tx("search.hintEmpty", "换个关键词或减少筛选词试试");
        }
        if (listEl) {
          listEl.innerHTML = isTopicMode
            ? `<div class="ss-empty"><div class="ss-empty-msg">${esc(tx("search.emptyTopic", "没有找到包含「{q}」的历史话题", { q }))}</div><button type="button" class="ss-empty-act" data-act="ss-widen-all">${esc(tx("search.widenAll", "搜索全部对话与任务"))}</button></div>`
            : isMineMode
              ? `<div class="ss-empty"><div class="ss-empty-msg">${esc(tx("search.emptyMine", "没有找到我发过的包含「{q}」的消息", { q }))}</div><button type="button" class="ss-empty-act" data-act="ss-widen-all">${esc(tx("search.widenAll", "搜索全部对话与任务"))}</button></div>`
              : `<div class="ss-empty">${esc(tx("search.empty", "没有找到包含「{q}」的对话或任务", { q }))}</div>`;
        }
        searchIdx = -1;
        showSearchPanel();
        input?.removeAttribute("aria-activedescendant");
        return;
      }
      const partial = !searchPending && (
        (!isTopicMode && !showMyTimeline && (searchHasMore || memHasMore || shownTasks.length < searchTasks.length || shownTopics.length < searchTopics.length))
        || (topicHasMore && totalCombined > shownCombined)
      );
      const shownCount = searchPending ? (shownTopics.length + shownTasks.length + (isMineMode ? activeHits.length : 0)) : shownCombined;
      const totalCount = searchPending ? (searchTopics.length + searchTasks.length + (isMineMode ? activeHits.length : 0)) : totalCombined;
      const myTimelineEffectiveTotal = myTimelineLoaded ? Math.max(myTimelineTotal, myRecentHits.length) : myRecentHits.length;
      if (metaEl) {
        if (showMyTimeline) {
          metaEl.hidden = true;
          metaEl.textContent = "";
        } else {
          metaEl.hidden = false;
          metaEl.textContent = partial
            ? tx("search.countMore", "{shown}/{total} 条", { shown: shownCount, total: totalCount })
            : tx("search.countTotal", "{total} 条", { total: totalCount });
        }
      }
      if (hintEl) {
        if (isTopicMode) {
          hintEl.textContent = isEmptyQuery
            ? tx("search.hintTopicBrowse", "输入关键词搜索全部历史话题 · 回车打开话题抽屉")
            : partial
              ? tx("search.hintMore", "共 {total} 条命中，当前展示 {shown} 条", { total: totalCount, shown: shownCount })
              : tx("search.hintTopicJump", "回车或点击打开话题抽屉");
        } else if (showMyTimeline) {
          hintEl.textContent = myRecentHits.length
            ? tx("search.hintMyRecent", "回车或点击定位到主对话 · 向下滚动加载更早")
            : tx("search.hintArchived", "输入关键词搜索对话或任务 · 回车打开只读归档");
        } else if (isMineMode) {
          hintEl.textContent = partial
            ? tx("search.hintMore", "共 {total} 条命中，当前展示 {shown} 条", { total: totalCount, shown: shownCount })
            : tx("search.hintMineJump", "回车或点击定位到我发过的消息");
        } else {
          hintEl.textContent = workerHasMore
            ? tx("search.hintWorkerMore", "还有任务命中，缩小关键词范围可查看")
            : partial
              ? tx("search.hintMore", "共 {total} 条命中，当前展示 {shown} 条", { total: totalCount, shown: shownCount })
              : tx("search.hintJump", "回车或点击打开任务或定位消息");
        }
      }
      searchFlat = [];
      const parts = [];
      let optIdx = 0;
      if (myRecentHits.length) {
        const cntLabel = myTimelineLoaded
          ? (myTimelineHasMore && myTimelineEffectiveTotal > myRecentHits.length
            ? tx("search.countMore", "{shown}/{total} 条", { shown: myRecentHits.length, total: myTimelineEffectiveTotal })
            : tx("search.countTotal", "{total} 条", { total: myTimelineEffectiveTotal }))
          : "";
        const cntHtml = cntLabel ? `<span class="ss-group-cnt">${esc(cntLabel)}</span>` : "";
        parts.push(`<div class="ss-group-head" role="presentation"><span>${esc(tx("search.groupMyRecent", "我最近发过的"))}</span>${cntHtml}</div>`);
        myRecentHits.forEach((h) => {
          const idx = optIdx++;
          searchFlat.push({ kind: "hit", key: "h:" + (h.id || idx), hit: h });
          const at = +new Date(h.at) || 0;
          const whenStr = at ? formatCalendarTimeCompact(at) : "";
          const whenTip = at ? fullTime(at) : "";
          const topicLbl = h.topic ? cleanSearchTopicTitle(h.topic) : "";
          const topicHtml = topicLbl ? `<span class="ss-topic-tag" title="${esc(topicLbl)}">${esc(topicLbl)}</span>` : "";
          const summary = formatUserTimelineSnippet(String(h.snippet || ""));
          const targetAttr = h.target_id ? ` data-target-id="${esc(h.target_id)}"` : "";
          parts.push(`<button type="button" class="ss-item is-timeline" id="ss-opt-${idx}" role="option" aria-selected="false" data-ss-idx="${idx}" data-hit-id="${esc(h.id)}"${targetAttr}>
          <div class="ss-tl-row"><span class="ss-tl-text">${esc(summary)}</span>${topicHtml}<span class="ss-when"${whenTip ? ` title="${esc(whenTip)}"` : ""}>${esc(whenStr)}</span></div>
        </button>`);
        });
        if (myTimelineHasMore || (myTimelineLoading && myTimelineItems.length > 0)) {
          const moreLbl = myTimelineLoading
            ? tx("search.loadingOlder", "正在加载…")
            : tx("search.loadOlder", "加载更早");
          parts.push(`<button type="button" class="ss-load-more" data-act="ss-my-more"${myTimelineLoading ? ` disabled aria-busy="true"` : ""}>${esc(moreLbl)}</button>`);
        }
      }
      if (shownTopics.length) {
        const topicExpandLabel = topicHasMore
          ? tx("search.topicsExpandShown", "展开 {n} 个", { n: searchTopics.length })
          : tx("search.tasksExpandAll", "展开全部 {n} 个", { n: searchTopics.length });
        const topicMoreBtn = !isTopicMode && searchTopics.length > SEARCH_TOPIC_COLLAPSED_N
          ? `<button type="button" class="ss-group-more" data-act="ss-topics-toggle" aria-expanded="${searchTopicsExpanded}">${esc(searchTopicsExpanded ? tx("search.tasksCollapse", "收起") : topicExpandLabel)}</button>`
          : "";
        parts.push(`<div class="ss-group-head${myRecentHits.length ? " has-sep" : ""}" role="presentation"><span>${esc(tx("search.groupTopics", "话题"))}</span>${topicMoreBtn}</div>`);
        shownTopics.forEach((tp, ti) => {
          const idx = optIdx++;
          searchFlat.push({ kind: "topic", key: tp.key, topic: tp });
          const titleHtml = q ? highlightTermsHTML(tp.title, q) : esc(tp.title);
          const whenStr = tp.atMs ? (isTopicMode ? formatCalendarTimeCompact(tp.atMs) : sepTime(tp.atMs)) : "";
          const whenTip = tp.atMs ? fullTime(tp.atMs) : "";
          const cntHtml = tp.totalCount > 0 ? `<span class="ss-state-txt">${esc(tx("search.topicMsgCount", "{n} 条", { n: tp.totalCount }))}</span>` : "";
          const pinHtml = tp.pinned ? `<span class="ss-topic-pin" aria-hidden="true">${ICON_TOPIC_PIN_FILLED}</span>` : "";
          const snipHtml = tp.preview ? `<div class="ss-snip">${q ? highlightSnippet(tp.preview, q) : esc(tp.preview)}</div>` : "";
          parts.push(`<button type="button" class="ss-item" id="ss-opt-${idx}" role="option" aria-selected="false" data-ss-idx="${idx}" data-topic-idx="${ti}">
          <div class="ss-top"><span class="ss-topic-ico" aria-hidden="true"><svg viewBox="0 0 16 16"><path d="M2.5 3.5h11a1 1 0 0 1 1 1v6.2a1 1 0 0 1-1 1H6.3l-2.8 2.1v-2.1h-1a1 1 0 0 1-1-1V4.5a1 1 0 0 1 1-1Z"/></svg></span><span class="ss-who task">${titleHtml}</span>${pinHtml}${cntHtml}<span class="ss-when"${whenTip ? ` title="${esc(whenTip)}"` : ""}>${esc(whenStr)}</span></div>
          ${snipHtml}
        </button>`);
        });
      }
      if (activeHits.length) {
        if (shownTopics.length || shownTasks.length || memResults.length) {
          parts.push(`<div class="ss-group-head${shownTopics.length ? " has-sep" : ""}" role="presentation"><span>${esc(tx("search.groupChats", "对话"))}</span></div>`);
        }
        activeHits.forEach((h) => {
          const idx = optIdx++;
          searchFlat.push({ kind: "hit", key: "h:" + (h.id || idx), hit: h });
          const who = h.role === "user" ? tx("common.you", "你") : h.role === "event" ? tx("peer.searchHitWho", "狗友") : "Collie";
          const at = +new Date(h.at) || 0;
          const srcLbl = cleanSourceBadgeLabel(h.source_label);
          const srcHtml = srcLbl ? `<span class="ss-src" title="${esc(srcLbl)}">${esc(srcLbl)}</span>` : "";
          const topicLbl = h.topic ? cleanSearchTopicTitle(h.topic) : "";
          const topicHtml = topicLbl ? `<span class="ss-topic-tag" title="${esc(topicLbl)}">${esc(topicLbl)}</span>` : "";
          const targetAttr = h.target_id ? ` data-target-id="${esc(h.target_id)}"` : "";
          parts.push(`<button type="button" class="ss-item" id="ss-opt-${idx}" role="option" aria-selected="false" data-ss-idx="${idx}" data-hit-id="${esc(h.id)}"${targetAttr}>
          <div class="ss-top"><span class="ss-who ${h.role === "user" ? "user" : h.role === "event" ? "task" : "collie"}">${who}</span>${topicHtml}${srcHtml}<span class="ss-when"${at ? ` title="${esc(fullTime(at))}"` : ""}>${esc(at ? sepTime(at) : "")}</span></div>
          <div class="ss-snip">${highlightSnippet(h.snippet, q)}</div>
        </button>`);
        });
        if (isMineMode && !searchPending && searchHasMore && searchNextCursor) {
          const moreLbl = searchHitsLoadingMore
            ? tx("search.loadingOlder", "正在加载…")
            : tx("search.loadOlder", "加载更早");
          parts.push(`<button type="button" class="ss-load-more" data-act="ss-hits-more"${searchHitsLoadingMore ? ` disabled aria-busy="true"` : ""}>${esc(moreLbl)}</button>`);
        }
      }
      if (shownTasks.length) {
        const expandLabel = workerHasMore
          ? tx("search.tasksExpandShown", "展开 {n} 个", { n: searchTasks.length })
          : tx("search.tasksExpandAll", "展开全部 {n} 个", { n: searchTasks.length });
        const moreBtn = searchTasks.length > SEARCH_TASK_COLLAPSED_N
          ? `<button type="button" class="ss-group-more" data-act="ss-tasks-toggle" aria-expanded="${searchTasksExpanded}">${esc(searchTasksExpanded ? tx("search.tasksCollapse", "收起") : expandLabel)}</button>`
          : "";
        const groupTitle = isEmptyQuery
          ? tx("search.groupArchived", "已归档任务")
          : tx("search.groupTasks", "任务");
        parts.push(`<div class="ss-group-head${myRecentHits.length || shownTopics.length || activeHits.length ? " has-sep" : ""}" role="presentation"><span>${esc(groupTitle)}</span>${moreBtn}</div>`);
        const parsedTaskQ = isEmptyQuery ? { statusFilter: "archived", textQuery: "" } : parseTaskStatusPrefix(q);
        const groupTasksByDay = isEmptyQuery || (!parsedTaskQ.textQuery && (parsedTaskQ.statusFilter === "archived" || parsedTaskQ.statusFilter === "ended"));
        let lastTaskDayKey = "";
        shownTasks.forEach((t, ti) => {
          const idx = optIdx++;
          searchFlat.push({ kind: "task", key: "t:" + t.key, task: t });
          if (groupTasksByDay) {
            const dk = localCalendarDayKey(t.timeMs) || "unknown";
            if (dk !== lastTaskDayKey) {
              lastTaskDayKey = dk;
              const dLabel = formatSubtleDayLabel(t.timeMs) || tx("mem.bucketEarlier", "更早");
              parts.push(`<div class="ss-day-head" role="presentation" data-day="${esc(dk)}">${esc(dLabel)}</div>`);
            }
          }
          const isLiveTask = t.stateBucket === "active" || t.stateBucket === "blocked";
          let whenStr = "", whenTip = "";
          if (isLiveTask) {
            const stMs = toValidTs(t.startedMs) || toValidTs(t.timeMs);
            whenStr = stMs ? formatCompactElapsed(stMs) : "";
            whenTip = stMs ? tx("side.startedAtTip", "启动于 {time}", { time: fullTime(stMs) }) : "";
          } else {
            const ts = toValidTs(t.timeMs);
            whenStr = ts ? (groupTasksByDay ? formatHHMM24(ts) : formatCalendarTimeCompact(ts)) : "";
            whenTip = ts ? fullTime(ts) : "";
          }
          const snipHtml = t.briefSnippet ? `<div class="ss-snip">${highlightTermsHTML(t.briefSnippet, t.highlightQuery)}</div>` : "";
          const stateCls = t.isAttn ? " is-attn" : t.isArchivedWorker ? " is-archived" : "";
          parts.push(`<button type="button" class="ss-item" id="ss-opt-${idx}" role="option" aria-selected="false" data-ss-idx="${idx}" data-task-idx="${ti}">
          <div class="ss-top"><span class="ss-dot ${esc(t.dotCls)}" aria-hidden="true"></span><span class="ss-who task">${highlightTermsHTML(t.displayTitle, t.highlightQuery)}</span><span class="ss-state-txt${stateCls}">${esc(t.stateLabel)}</span><span class="ss-when"${whenTip ? ` title="${esc(whenTip)}"` : ""}>${esc(whenStr)}</span></div>
          ${snipHtml}
        </button>`);
        });
      }
      if (memResults.length) {
        parts.push(`<div class="ss-group-head${shownTopics.length || activeHits.length || shownTasks.length ? " has-sep" : ""}" role="presentation"><span>${esc(tx("search.groupMemory", "记忆"))}</span></div>`);
        memResults.forEach((m, mi) => {
          const idx = optIdx++;
          const route = m.route || {};
          const memPath = String(route.path || m.id || "").trim();
          searchFlat.push({ kind: "memory", key: "m:" + (memPath || idx), memory: m });
          const titleStr = String(m.title || memPath || "").trim();
          const pathBadge = memPath && memPath !== titleStr ? `<span class="ss-src" title="${esc(memPath)}">${esc(memPath)}</span>` : "";
          const at = +new Date(m.at) || 0;
          const snipHtml = m.snippet ? `<div class="ss-snip">${highlightSnippet(m.snippet, q)}</div>` : "";
          parts.push(`<button type="button" class="ss-item" id="ss-opt-${idx}" role="option" aria-selected="false" data-ss-idx="${idx}" data-mem-idx="${mi}">
          <div class="ss-top"><span class="ss-who task">${highlightTermsHTML(titleStr, q)}</span>${pathBadge}<span class="ss-when"${at ? ` title="${esc(fullTime(at))}"` : ""}>${esc(at ? sepTime(at) : "")}</span></div>
          ${snipHtml}
        </button>`);
        });
      }
      if (prevKey) {
        const preserved = searchFlat.findIndex((x) => x.key === prevKey);
        searchIdx = preserved >= 0 ? preserved : 0;
      } else {
        searchIdx = 0;
      }
      const prevScrollTop = (!queryChanged && !scopeChanged && listEl) ? (listEl.scrollTop || 0) : 0;
      if (listEl) {
        listEl.innerHTML = parts.join("");
        listEl.scrollTop = prevScrollTop;
      }
      showSearchPanel();
      syncSearchActive(false);
    };
    const refreshSearchResults = () => {
      if (superSearchOpen) {
        renderSearchResults(searchQuery, searchHits, searchTotal, searchHasMore, { pendingRemote: searchPending });
      }
    };
    window.__collieRefreshSearchResults = refreshSearchResults;
    window.__collieRefreshSearchLang = () => {
      syncSearchBtnTitle();
      syncSearchScopeUI();
      refreshSearchResults();
    };
    const loadMyTimelinePage = async ({ reset = false } = {}) => {
      if (!reset && (myTimelineLoading || !myTimelineHasMore)) return;
      if (reset) {
        myTimelineAbort?.abort();
        myTimelineSeq++;
        myTimelineCursor = "";
      }
      const seq = myTimelineSeq;
      const ctrl = typeof AbortController === "function" ? new AbortController() : null;
      myTimelineAbort = ctrl;
      myTimelineLoading = true;
      if (!reset && superSearchOpen && !searchQuery && searchScopeMode !== "topic") {
        renderSearchResults("", [], 0, false);
      }
      const cursorParam = !reset
        ? (myTimelineCursor ? `&cursor=${encodeURIComponent(myTimelineCursor)}` : `&offset=${myTimelineItems.length}`)
        : "";
      const path = `/api/super/search?role=user&limit=${MY_TIMELINE_PAGE_SIZE}${cursorParam}`;
      try {
        const res = await authFetch(path, {
          credentials: "same-origin",
          ...(ctrl ? { signal: ctrl.signal } : {}),
        });
        if (seq !== myTimelineSeq) return;
        noteBuild(res.headers.get("X-Collie-Web"));
        if (res.status === 401) { showLogin(); myTimelineLoading = false; return; }
        if (!res.ok) throw new Error(res.statusText);
        const data = await res.json();
        if (seq !== myTimelineSeq) return;
        const incoming = Array.isArray(data?.results)
          ? data.results.filter((h) => h && h.id && h.role === "user")
          : [];
        if (reset) {
          myTimelineItems = incoming;
        } else if (incoming.length) {
          const seen = new Set(myTimelineItems.map((x) => x.id));
          for (const h of incoming) {
            if (!seen.has(h.id)) {
              seen.add(h.id);
              myTimelineItems.push(h);
            }
          }
        }
        myTimelineTotal = Math.max(Number(data?.total) || 0, myTimelineItems.length);
        myTimelineHasMore = !!data?.has_more && incoming.length > 0;
        myTimelineCursor = String(data?.next_cursor || "");
        myTimelineLoaded = true;
        myTimelineLoading = false;
        if (superSearchOpen && searchScopeMode !== "topic" && !input.value.trim()) {
          renderSearchResults("", [], 0, false);
        }
      } catch (_err) {
        if (seq === myTimelineSeq) {
          myTimelineLoading = false;
          if (!reset && superSearchOpen && !searchQuery && searchScopeMode !== "topic") {
            renderSearchResults("", [], 0, false);
          }
        }
      }
    };
    const loadMoreMineSearchHits = async () => {
      if (searchScopeMode !== "mine" || !searchQuery || !searchHasMore || !searchNextCursor || searchHitsLoadingMore) return;
      const q = searchQuery;
      const seq = searchSeq;
      searchHitsMoreAbort?.abort();
      const ctrl = typeof AbortController === "function" ? new AbortController() : null;
      searchHitsMoreAbort = ctrl;
      searchHitsLoadingMore = true;
      renderSearchResults(q, searchHits, searchTotal, searchHasMore, { nextCursor: searchNextCursor });
      try {
        const path = `/api/super/search?q=${encodeURIComponent(q)}&limit=30&role=user&cursor=${encodeURIComponent(searchNextCursor)}`;
        const res = await authFetch(path, {
          credentials: "same-origin",
          ...(ctrl ? { signal: ctrl.signal } : {}),
        });
        if (seq !== searchSeq || searchScopeMode !== "mine" || input.value.trim() !== q) return;
        noteBuild(res.headers.get("X-Collie-Web"));
        if (res.status === 401) { showLogin(); searchHitsLoadingMore = false; return; }
        if (!res.ok) throw new Error(res.statusText);
        const data = await res.json();
        if (seq !== searchSeq || searchScopeMode !== "mine" || input.value.trim() !== q) return;
        const incoming = Array.isArray(data?.results)
          ? data.results.filter((h) => h && h.id && h.role === "user")
          : [];
        const merged = searchHits.slice();
        const seen = new Set(merged.map((x) => x.id));
        for (const h of incoming) {
          if (!seen.has(h.id)) {
            seen.add(h.id);
            merged.push(h);
          }
        }
        searchHitsLoadingMore = false;
        const nextCur = String(data?.next_cursor || "");
        const more = !!data?.has_more && incoming.length > 0 && !!nextCur;
        renderSearchResults(q, merged, Math.max(Number(data?.total) || 0, merged.length), more, { nextCursor: nextCur });
      } catch (_err) {
        if (seq === searchSeq) {
          searchHitsLoadingMore = false;
          if (superSearchOpen && searchScopeMode === "mine" && searchQuery === q) {
            renderSearchResults(q, searchHits, searchTotal, searchHasMore, { nextCursor: searchNextCursor });
          }
        }
      }
    };
    const runSuperSearch = async (raw) => {
      const q = String(raw || "").trim();
      const mode = searchScopeMode;
      const seq = ++searchSeq;
      searchAbort?.abort();
      searchHitsMoreAbort?.abort();
      searchHitsLoadingMore = false;
      if (!q) {
        renderSearchResults("", [], 0, false);
        if (mode !== "topic" && !myTimelineLoaded && !myTimelineLoading) loadMyTimelinePage({ reset: true });
        return;
      }
      const ctrl = typeof AbortController === "function" ? new AbortController() : null;
      searchAbort = ctrl;
      const fetchScope = async (term, limit, scope = "", role = "") => {
        const path = `/api/super/search?q=${encodeURIComponent(term)}&limit=${limit}`
          + (scope ? `&scope=${scope}` : "")
          + (role ? `&role=${role}` : "");
        const res = await authFetch(path, {
          credentials: "same-origin",
          ...(ctrl ? { signal: ctrl.signal } : {}),
        });
        if (seq !== searchSeq) return null;
        noteBuild(res.headers.get("X-Collie-Web"));
        if (res.status === 401) { showLogin(); return null; }
        if (!res.ok) throw new Error(res.statusText);
        return res.json();
      };
      if (mode === "topic") {
        const [topics] = await Promise.allSettled([
          fetchScope(q, 30, "topic"),
        ]);
        if (seq !== searchSeq || searchScopeMode !== "topic" || input.value.trim() !== q) return;
        renderSearchResults(q, [], 0, false, {
          topics: topics.status === "fulfilled" ? topics.value : null,
        });
        return;
      }
      if (mode === "mine") {
        const [mine] = await Promise.allSettled([
          fetchScope(q, 30, "", "user"),
        ]);
        if (seq !== searchSeq || searchScopeMode !== "mine" || input.value.trim() !== q) return;
        const data = mine.status === "fulfilled" ? mine.value : null;
        const hits = Array.isArray(data?.results) ? data.results.filter((h) => h && h.role === "user") : [];
        renderSearchResults(q, hits, data?.total, data?.has_more, {
          nextCursor: data?.next_cursor || "",
        });
        return;
      }
      const { statusFilter, textQuery } = parseTaskStatusPrefix(q);
      const [chat, topics, workers, memories] = await Promise.allSettled([
        fetchScope(q, 30),
        !statusFilter ? fetchScope(q, 12, "topic") : null,
        textQuery ? fetchScope(textQuery, 50, "worker") : null,
        textQuery ? fetchScope(textQuery, 8, "memory") : null,
      ]);
      if (seq !== searchSeq || searchScopeMode !== "all" || input.value.trim() !== q) return;
      const data = chat.status === "fulfilled" ? chat.value : null;
      renderSearchResults(q, data?.results, data?.total, data?.has_more, {
        topics: topics.status === "fulfilled" ? topics.value : null,
        workers: workers.status === "fulfilled" ? workers.value : null,
        memories: memories.status === "fulfilled" ? memories.value : null,
      });
    };
    let searchCloseTimer = 0;
    let searchInputLastFocusedAt = 0;
    let searchKeyNavAt = 0, lastSearchHoverX = NaN, lastSearchHoverY = NaN;
    const cancelPendingSearchClose = () => {
      if (searchCloseTimer) { clearTimeout(searchCloseTimer); searchCloseTimer = 0; }
      wrap?.removeAttribute?.("data-closing");
    };
    const openSuperSearch = (arg = false) => {
      if (!wrap || !input || !btn) return;
      const opts = (arg && typeof arg === "object") ? arg : { selectExisting: !!arg };
      const selectExisting = !!opts.selectExisting;
      const wasHidden = !superSearchOpen || wrap.hidden || wrap.hasAttribute?.("data-closing");
      const nextScope = opts.scope === "topic"
        ? "topic"
        : opts.scope === "mine"
          ? "mine"
          : (wasHidden ? "all" : searchScopeMode);
      const scopeChanged = nextScope !== searchScopeMode;
      cancelPendingSearchClose();
      closeCollieThreadsPop({ sync: false });
      closeCollieMenus();
      clearDrawerReturnStack({ syncHistory: false });
      if (wasHidden) {
        myTimelineAbort?.abort();
        myTimelineSeq++;
        myTimelineItems = [];
        myTimelineTotal = 0;
        myTimelineHasMore = false;
        myTimelineCursor = "";
        myTimelineLoaded = false;
        myTimelineLoading = false;
        searchHitsMoreAbort?.abort();
        searchHitsLoadingMore = false;
        searchNextCursor = "";
      }
      if (scopeChanged) {
        clearTimeout(searchTimer);
        searchAbort?.abort();
        searchHitsMoreAbort?.abort();
        searchSeq++;
        searchScopeMode = nextScope;
        searchTasksExpanded = false;
        searchTopicsExpanded = false;
        searchRemoteTopics = null;
        searchNextCursor = "";
        searchHitsLoadingMore = false;
      }
      if (wasHidden && nextScope === "topic") {
        input.value = "";
      }
      syncSearchScopeUI();
      superSearchOpen = true;
      if (typeof syncRootVHNow === "function") syncRootVHNow();
      if (typeof flushParkedSuperRows === "function") flushParkedSuperRows();
      wrap.hidden = false;
      btn.classList.add("on");
      btn.setAttribute("aria-expanded", "true");
      syncNotebookVisibility();
      input.focus({ preventScroll: true });
      if (selectExisting && !wasHidden && input.value) input.select();
      const q = input.value.trim();
      if (clearBtn) clearBtn.hidden = !input.value.length;
      if (wasHidden) {
        searchTasksExpanded = false;
        searchTopicsExpanded = false;
      }
      if (q) {
        if (!scopeChanged && searchScopeMode === searchLastScope && q === searchQuery && !searchPending && (searchFlat.length || !panel.hidden)) showSearchPanel();
        else {
          const seedHits = searchScopeMode === "mine" ? searchLocalMyMessages(q) : [];
          renderSearchResults(q, seedHits, seedHits.length, false, { pendingRemote: true, topics: null, workers: null, memories: null, nextCursor: "" });
          runSuperSearch(q);
        }
      } else {
        renderSearchResults("", [], 0, false, { topics: null, workers: null, memories: null, nextCursor: "" });
        if (searchScopeMode !== "topic" && !myTimelineLoaded && !myTimelineLoading) {
          loadMyTimelinePage({ reset: true });
        }
      }
      ensureHistoryLoaded();
    };
    const closeSuperSearch = (refocus = false) => {
      if (!wrap || !input || !btn) return;
      clearTimeout(searchTimer);
      searchAbort?.abort();
      searchHitsMoreAbort?.abort();
      myTimelineAbort?.abort();
      searchSeq++;
      myTimelineSeq++;
      myTimelineLoading = false;
      searchHitsLoadingMore = false;
      if (searchCloseTimer) { clearTimeout(searchCloseTimer); searchCloseTimer = 0; }
      searchKeyNavAt = 0;
      lastSearchHoverX = NaN;
      lastSearchHoverY = NaN;
      const alreadyHidden = wrap.hidden && !wrap.hasAttribute?.("data-closing");
      superSearchOpen = false;
      if (typeof syncRootVHNow === "function") syncRootVHNow();
      if (searchScopeMode !== "all") {
        searchScopeMode = "all";
        searchRemoteTopics = null;
        searchTopicsExpanded = false;
        syncSearchScopeUI();
      }
      btn.classList.remove("on");
      btn.setAttribute("aria-expanded", "false");
      input.setAttribute("aria-expanded", "false");
      input.removeAttribute("aria-activedescendant");
      syncNotebookVisibility();
      if (refocus && view === "collie") {
        if (shouldAutoFocusInput()) $("#super-input")?.focus({ preventScroll: true });
        else btn.focus({ preventScroll: true });
      } else if (document.activeElement === input) {
        input.blur();
      }
      if (alreadyHidden) {
        window.__collieHideSearchPanel();
        return;
      }
      const noMotion = prefersReducedMotion() || document.hidden || typeof wrap.getAnimations !== "function";
      if (noMotion) {
        wrap.removeAttribute?.("data-closing");
        wrap.hidden = true;
        window.__collieHideSearchPanel();
        return;
      }
      const collectAnims = () => [
        ...(wrap.getAnimations?.() || []),
        ...(card?.getAnimations?.() || []),
      ];
      if (canTransitionDisplay()) {
        wrap.removeAttribute?.("data-closing");
        wrap.hidden = true;
        if (panel && !panel.hidden) {
          const anims = collectAnims();
          if (!anims.length) {
            window.__collieHideSearchPanel();
          } else {
            let done = false;
            const finishPanel = () => {
              if (done) return;
              done = true;
              if (searchCloseTimer) { clearTimeout(searchCloseTimer); searchCloseTimer = 0; }
              if (!superSearchOpen && wrap.hidden) window.__collieHideSearchPanel();
            };
            searchCloseTimer = setTimeout(finishPanel, 240);
            Promise.allSettled(anims.map((a) => a.finished)).then(finishPanel);
          }
        }
        return;
      }
      wrap.setAttribute("data-closing", "");
      const anims = collectAnims();
      if (!anims.length) {
        wrap.removeAttribute("data-closing");
        wrap.hidden = true;
        window.__collieHideSearchPanel();
        return;
      }
      let done = false;
      const finishClose = () => {
        if (done) return;
        done = true;
        if (searchCloseTimer) { clearTimeout(searchCloseTimer); searchCloseTimer = 0; }
        if (wrap.hasAttribute?.("data-closing")) {
          wrap.removeAttribute?.("data-closing");
          wrap.hidden = true;
          window.__collieHideSearchPanel();
        }
      };
      searchCloseTimer = setTimeout(finishClose, 240);
      Promise.allSettled(anims.map((a) => a.finished)).then(finishClose);
    };
    closeSuperSearchFn = closeSuperSearch;
    openSuperSearchForTopicsFn = () => {
      openSuperSearch({ scope: "topic" });
    };
    openSuperSearchWithQueryFn = (rawQ, preloaded = null) => {
      const q = String(rawQ || "").trim();
      if (!wrap || !input || !btn) return false;
      if (searchScopeMode !== "all") {
        searchScopeMode = "all";
        searchRemoteTopics = null;
        searchTopicsExpanded = false;
        syncSearchScopeUI();
      }
      input.value = q;
      if (clearBtn) clearBtn.hidden = !q.length;
      if (q && preloaded && Array.isArray(preloaded.results)) {
        const wasHidden = !superSearchOpen || wrap.hidden || wrap.hasAttribute?.("data-closing");
        cancelPendingSearchClose();
        closeCollieThreadsPop({ sync: false });
        closeCollieMenus();
        clearDrawerReturnStack({ syncHistory: false });
        superSearchOpen = true;
        if (typeof syncRootVHNow === "function") syncRootVHNow();
        if (typeof flushParkedSuperRows === "function") flushParkedSuperRows();
        wrap.hidden = false;
        btn.classList.add("on");
        btn.setAttribute("aria-expanded", "true");
        syncNotebookVisibility();
        input.focus({ preventScroll: true });
        if (wasHidden) {
          searchTasksExpanded = false;
          searchTopicsExpanded = false;
        }
        clearTimeout(searchTimer);
        searchAbort?.abort();
        searchHitsMoreAbort?.abort();
        myTimelineAbort?.abort();
        searchSeq++;
        myTimelineSeq++;
        myTimelineLoading = false;
        searchHitsLoadingMore = false;
        renderSearchResults(q, preloaded.results, preloaded.total || preloaded.results.length, !!preloaded.has_more, { topics: null, workers: null, memories: null, nextCursor: "" });
        ensureHistoryLoaded();
        return true;
      }
      openSuperSearch(false);
      return true;
    };
    const setSearchScope = (nextScope, { focusInput = true } = {}) => {
      const next = (nextScope === "topic" || nextScope === "mine") ? nextScope : "all";
      if (next === searchScopeMode) {
        if (focusInput) input?.focus({ preventScroll: true });
        return;
      }
      clearTimeout(searchTimer);
      searchAbort?.abort();
      searchHitsMoreAbort?.abort();
      searchSeq++;
      searchScopeMode = next;
      searchTasksExpanded = false;
      searchTopicsExpanded = false;
      searchRemoteTopics = null;
      searchNextCursor = "";
      searchHitsLoadingMore = false;
      syncSearchScopeUI();
      const q = input.value.trim();
      if (q) {
        const seedHits = next === "mine" ? searchLocalMyMessages(q) : [];
        renderSearchResults(q, seedHits, seedHits.length, false, { pendingRemote: true, topics: null, workers: null, memories: null, nextCursor: "" });
        runSuperSearch(q);
      } else {
        renderSearchResults("", [], 0, false, { topics: null, workers: null, memories: null, nextCursor: "" });
        if (next !== "topic" && !myTimelineLoaded && !myTimelineLoading) {
          loadMyTimelinePage({ reset: true });
        }
      }
      if (focusInput) input?.focus({ preventScroll: true });
    };
    const exitTopicScope = () => {
      if (searchScopeMode === "all") return;
      setSearchScope("all", { focusInput: true });
    };
    const selectSearchTopic = (tp) => {
      if (!tp) return;
      closeSuperSearch(false);
      if (document.activeElement === input) input?.blur();
      if (typeof openTopicFromSearch === "function") openTopicFromSearch(tp);
    };
    const selectSearchTask = (task) => {
      if (!task?.action) return;
      closeSuperSearch(false);
      if (document.activeElement === input) input?.blur();
      const act = task.action;
      if (act.kind === "worker") {
        if (act.paneId) {
          markPaneSeen(act.paneId);
          renderSessions();
        }
        openWorkerFromAnywhere({
          worker: act.worker || "",
          paneId: act.paneId || "",
          histId: act.histId || "",
          archiveOnly: !!act.archiveOnly,
        });
      } else if (act.kind === "pane" && act.paneId) {
        markPaneSeen(act.paneId);
        renderSessions();
        openWorkerFromAnywhere({ paneId: act.paneId });
      } else if (act.kind === "ext" && act.extId) {
        location.hash = "#/x/" + encodeURIComponent(act.extId);
        route();
      } else if (act.kind === "hist" && act.histId) {
        location.hash = "#/h/" + encodeURIComponent(act.histId);
        route();
      }
    };
    const selectSearchHit = (hitOrId) => {
      const hit = typeof hitOrId === "string" ? { id: hitOrId, targetId: "" } : (hitOrId || {});
      const id = hit.id || "";
      if (!id) return;
      const vv = window.visualViewport;
      const recentlyFocused = document.activeElement === input || (searchInputLastFocusedAt > 0 && performance.now() - searchInputLastFocusedAt < 1200);
      const vvShrunk = !!(vv && typeof innerHeight === "number" && innerHeight - vv.height > 80);
      const kbActive = !!(vvShrunk || lastKI > 0 || lastKT > 0 || (lastBaseH > 0 && lastVHNum > 0 && lastBaseH - lastVHNum > 80));
      const expectKbDismiss = !!(kbActive || (recentlyFocused && (narrow() || isTabletTouchLockEligible())));
      closeSuperSearch(false);
      if (document.activeElement === input) input?.blur();
      jumpToEntry(id, {
        sourceId: id,
        targetId: hit.targetId || "",
        expectKbDismiss,
        recordReturn: true,
      });
    };
    const selectSearchMemory = (m) => {
      if (!m) return;
      const q = searchQuery;
      closeSuperSearch(false);
      if (document.activeElement === input) input?.blur();
      openMemoryFromSearch(m, q);
    };
    const searchIme = trackIME(input);
    const scheduleSearchInput = () => {
      const raw = input.value;
      if (clearBtn) clearBtn.hidden = !raw.length;
      clearTimeout(searchTimer);
      searchAbort?.abort();
      searchHitsMoreAbort?.abort();
      searchHitsLoadingMore = false;
      searchSeq++;
      const q = raw.trim();
      if (!q) {
        renderSearchResults("", [], 0, false, { topics: null, workers: null, memories: null, nextCursor: "" });
        if (searchScopeMode !== "topic" && !myTimelineLoaded && !myTimelineLoading) {
          loadMyTimelinePage({ reset: true });
        }
        return;
      }
      myTimelineAbort?.abort();
      myTimelineSeq++;
      myTimelineLoading = false;
      const seedHits = searchScopeMode === "mine" ? searchLocalMyMessages(q) : [];
      renderSearchResults(q, seedHits, seedHits.length, false, { pendingRemote: true, topics: null, workers: null, memories: null, nextCursor: "" });
      searchTimer = setTimeout(() => runSuperSearch(raw), 180);
    };
    scopeBtn?.addEventListener("click", (e) => {
      e.preventDefault();
      exitTopicScope();
    });
    scopeTabsWrap?.addEventListener("click", (e) => {
      const tab = e.target?.closest?.("[data-ss-scope]");
      if (!tab) return;
      e.preventDefault();
      const sc = tab.dataset?.ssScope || tab.getAttribute?.("data-ss-scope") || "all";
      setSearchScope(sc, { focusInput: true });
    });
    scopeTabsWrap?.addEventListener("keydown", (e) => {
      const tabs = getScopeTabs();
      if (!tabs.length) return;
      const curIdx = Math.max(0, tabs.findIndex((t) => (t.dataset?.ssScope || t.getAttribute?.("data-ss-scope")) === searchScopeMode));
      let nextIdx = -1;
      if (e.key === "ArrowRight") nextIdx = (curIdx + 1) % tabs.length;
      else if (e.key === "ArrowLeft") nextIdx = (curIdx - 1 + tabs.length) % tabs.length;
      else if (e.key === "Home") nextIdx = 0;
      else if (e.key === "End") nextIdx = tabs.length - 1;
      else if (e.key === "ArrowDown" || e.key === "Enter") {
        e.preventDefault();
        input?.focus({ preventScroll: true });
        return;
      }
      if (nextIdx >= 0) {
        e.preventDefault();
        const targetTab = tabs[nextIdx];
        const sc = targetTab.dataset?.ssScope || targetTab.getAttribute?.("data-ss-scope") || "all";
        setSearchScope(sc, { focusInput: false });
        targetTab.focus?.({ preventScroll: true });
      }
    });
    btn?.addEventListener("click", (e) => {
      e.preventDefault();
      if (!superSearchOpen || wrap.hidden || wrap.hasAttribute?.("data-closing")) openSuperSearch(false);
      else closeSuperSearch(true);
    });
    clearBtn?.addEventListener("click", () => {
      clearTimeout(searchTimer);
      searchAbort?.abort();
      searchHitsMoreAbort?.abort();
      searchHitsLoadingMore = false;
      searchSeq++;
      input.value = "";
      clearBtn.hidden = true;
      renderSearchResults("", [], 0, false, { topics: null, workers: null, memories: null, nextCursor: "" });
      if (searchScopeMode !== "topic" && !myTimelineLoaded && !myTimelineLoading) {
        loadMyTimelinePage({ reset: true });
      }
      input.focus({ preventScroll: true });
    });
    closeBtn?.addEventListener("click", () => closeSuperSearch(true));
    wrap?.addEventListener("mousedown", (e) => {
      if (e.target === wrap) closeSuperSearch(false);
    });
    input?.addEventListener("input", () => {
      if (searchIme.composing) return;
      scheduleSearchInput();
    });
    input?.addEventListener("compositionend", () => {
      scheduleSearchInput();
    });
    input?.addEventListener("focus", () => {
      searchInputLastFocusedAt = performance.now();
      const q = input.value.trim();
      if (q === searchQuery && searchFlat.length && panel.hidden) showSearchPanel();
    });
    input?.addEventListener("blur", () => {
      searchInputLastFocusedAt = performance.now();
    });
    input?.addEventListener("keydown", (e) => {
      if (isIMEComposing(e, searchIme)) return;
      if (isPostCompositionSafariEnter(e, searchIme)) { e.preventDefault(); return; }
      if (e.key === "Backspace" && searchScopeMode === "topic" && !input.value) {
        e.preventDefault();
        exitTopicScope();
        return;
      }
      if (e.key === "ArrowDown" && searchFlat.length) {
        e.preventDefault();
        if (panel.hidden) showSearchPanel();
        searchKeyNavAt = performance.now();
        searchIdx = (searchIdx + 1) % searchFlat.length;
        syncSearchActive(true);
        if (!searchQuery && searchScopeMode !== "topic" && myTimelineHasMore && !myTimelineLoading) {
          let lastTimelineIdx = -1;
          for (let i = searchFlat.length - 1; i >= 0; i--) {
            if (searchFlat[i]?.kind === "hit") { lastTimelineIdx = i; break; }
          }
          if (lastTimelineIdx >= 0 && searchIdx >= Math.max(0, lastTimelineIdx - 2) && searchIdx <= lastTimelineIdx) {
            loadMyTimelinePage({ reset: false });
          }
        } else if (searchQuery && searchScopeMode === "mine" && searchHasMore && searchNextCursor && !searchHitsLoadingMore && searchIdx >= searchFlat.length - 3) {
          loadMoreMineSearchHits();
        }
      } else if (e.key === "ArrowUp" && searchFlat.length) {
        e.preventDefault();
        if (panel.hidden) showSearchPanel();
        searchKeyNavAt = performance.now();
        searchIdx = (searchIdx - 1 + searchFlat.length) % searchFlat.length;
        syncSearchActive(true);
      } else if (e.key === "Enter") {
        e.preventDefault();
        const q = input.value.trim();
        if (q === searchQuery && searchFlat.length) {
          const active = searchFlat[Math.max(0, searchIdx)];
          if (active?.kind === "topic") selectSearchTopic(active.topic);
          else if (active?.kind === "task") selectSearchTask(active.task);
          else if (active?.kind === "memory") selectSearchMemory(active.memory);
          else if (active?.kind === "hit" && active.hit?.id) selectSearchHit({ id: active.hit.id, targetId: active.hit.target_id || "" });
        } else if (q) {
          clearTimeout(searchTimer);
          runSuperSearch(q);
        }
      }
    });
    listEl?.addEventListener("pointerover", (e) => {
      if (e.pointerType === "touch") return;
      if (Number.isFinite(e.clientX) && Number.isFinite(e.clientY)) {
        if (e.clientX === lastSearchHoverX && e.clientY === lastSearchHoverY && (performance.now() - searchKeyNavAt) < 160) return;
        lastSearchHoverX = e.clientX;
        lastSearchHoverY = e.clientY;
      }
      const item = e.target?.closest?.(".ss-item");
      if (!item) return;
      const raw = item.dataset?.ssIdx ?? item.getAttribute?.("data-ss-idx");
      const idx = (raw != null && raw !== "") ? Number(raw) : -1;
      if (Number.isInteger(idx) && idx >= 0 && idx < searchFlat.length && idx !== searchIdx) {
        searchIdx = idx;
        syncSearchActive(false);
      }
    });
    const maybeAutoLoadOlderSearch = () => {
      if (!superSearchOpen || !listEl || panel?.hidden) return;
      if (!searchQuery && searchScopeMode !== "topic") {
        if (!myTimelineHasMore || myTimelineLoading) return;
        const moreEl = listEl.querySelector?.("[data-act=ss-my-more]");
        const nearBottom = moreEl && moreEl.offsetTop > 0
          ? (moreEl.offsetTop <= (listEl.scrollTop || 0) + (listEl.clientHeight || 0) + 120)
          : ((listEl.scrollHeight || 0) - (listEl.scrollTop || 0) - (listEl.clientHeight || 0) <= 140);
        if (nearBottom) loadMyTimelinePage({ reset: false });
        return;
      }
      if (searchQuery && searchScopeMode === "mine" && searchHasMore && searchNextCursor && !searchHitsLoadingMore) {
        const nearBottom = (listEl.scrollHeight || 0) - (listEl.scrollTop || 0) - (listEl.clientHeight || 0) <= 140;
        if (nearBottom) loadMoreMineSearchHits();
      }
    };
    listEl?.addEventListener("scroll", maybeAutoLoadOlderSearch, { passive: true });
    listEl?.addEventListener("click", (e) => {
      const myMoreBtn = e.target.closest("[data-act=ss-my-more]");
      if (myMoreBtn) {
        e.preventDefault();
        loadMyTimelinePage({ reset: false });
        input?.focus({ preventScroll: true });
        return;
      }
      const hitsMoreBtn = e.target.closest("[data-act=ss-hits-more]");
      if (hitsMoreBtn) {
        e.preventDefault();
        loadMoreMineSearchHits();
        input?.focus({ preventScroll: true });
        return;
      }
      const widenBtn = e.target.closest("[data-act=ss-widen-all]");
      if (widenBtn) {
        e.preventDefault();
        exitTopicScope();
        return;
      }
      const topicsToggle = e.target.closest("[data-act=ss-topics-toggle]");
      if (topicsToggle) {
        e.preventDefault();
        searchTopicsExpanded = !searchTopicsExpanded;
        refreshSearchResults();
        input?.focus({ preventScroll: true });
        return;
      }
      const toggle = e.target.closest("[data-act=ss-tasks-toggle]");
      if (toggle) {
        e.preventDefault();
        searchTasksExpanded = !searchTasksExpanded;
        refreshSearchResults();
        input?.focus({ preventScroll: true });
        return;
      }
      const topicItem = e.target.closest(".ss-item[data-topic-idx]");
      if (topicItem) {
        const ti = Number(topicItem.dataset.topicIdx);
        const shown = (searchScopeMode === "topic" || searchTopicsExpanded)
          ? searchTopics
          : searchTopics.slice(0, SEARCH_TOPIC_COLLAPSED_N);
        if (Number.isInteger(ti) && shown[ti]) {
          e.preventDefault();
          selectSearchTopic(shown[ti]);
          return;
        }
      }
      const taskItem = e.target.closest(".ss-item[data-task-idx]");
      if (taskItem) {
        const ti = Number(taskItem.dataset.taskIdx);
        const shown = searchTasksExpanded ? searchTasks : searchTasks.slice(0, SEARCH_TASK_COLLAPSED_N);
        if (Number.isInteger(ti) && shown[ti]) {
          e.preventDefault();
          selectSearchTask(shown[ti]);
          return;
        }
      }
      const memItem = e.target.closest(".ss-item[data-mem-idx]");
      if (memItem) {
        const mi = Number(memItem.dataset.memIdx);
        const mems = Array.isArray(searchMemories?.results) ? searchMemories.results : [];
        if (Number.isInteger(mi) && mems[mi]) {
          e.preventDefault();
          selectSearchMemory(mems[mi]);
          return;
        }
      }
      const item = e.target.closest(".ss-item[data-hit-id]");
      if (item) {
        e.preventDefault();
        selectSearchHit({ id: item.dataset.hitId, targetId: item.dataset.targetId || "" });
      }
    });
    document.addEventListener("mousedown", (e) => {
      if (!superSearchOpen || !wrap || wrap.hidden || wrap.hasAttribute?.("data-closing")) return;
      if ((card && card.contains(e.target)) || btn?.contains(e.target)) return;
      closeSuperSearch(false);
    });
    document.addEventListener("keydown", (e) => {
      if (view !== "collie" || document.querySelector("dialog[open]")) return;
      if ((e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "k") {
        e.preventDefault();
        openSuperSearch(true);
        return;
      }
      if (e.key === "Escape" && superSearchOpen && wrap && !wrap.hidden && !wrap.hasAttribute?.("data-closing") && !e.isComposing && e.keyCode !== 229) {
        if (pickOpen || pendingOpen) return;
        e.preventDefault();
        closeSuperSearch(true);
      }
    });
  }
  function hideSearchPanel() {
    window.__collieHideSearchPanel?.();
  }
  function openSuperSearchForTopics() {
    openSuperSearchForTopicsFn?.();
  }
