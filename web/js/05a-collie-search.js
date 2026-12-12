  // ───────────────────────────── Collie conversation search
  let searchTimer = 0, searchAbort = null, searchSeq = 0;
  let superSearchOpen = false, collieMenuOpen = false, closeSuperSearchFn = null, openSuperSearchWithQueryFn = null;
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
  let searchQuery = "", searchHits = [], searchTotal = 0, searchHasMore = false, searchIdx = -1;
  let searchTasks = [], searchTasksExpanded = false, searchFlat = [];
  {
    let searchWorkers = null, searchMemories = null, searchPending = false;
    const btn = $("#super-search-btn"), wrap = $("#super-search"), card = $("#super-search-card"), input = $("#super-search-input");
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
    syncSearchBtnTitle();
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
      const queryChanged = q !== prevQuery;
      const prevKey = !queryChanged && searchIdx >= 0 && searchFlat[searchIdx] ? searchFlat[searchIdx].key : "";
      searchQuery = q;
      searchHits = Array.isArray(hits) ? hits : [];
      searchTotal = Number(total) || 0;
      searchHasMore = !!hasMore;
      if (queryChanged) {
        searchTasksExpanded = false;
        searchWorkers = null;
        searchMemories = null;
      }
      if (opts.workers !== undefined) searchWorkers = opts.workers;
      if (opts.memories !== undefined) searchMemories = opts.memories;
      searchPending = !!opts.pendingRemote;
      const isEmptyQuery = !q;
      const workerHasMore = !!searchWorkers?.has_more;
      const memResults = !isEmptyQuery && Array.isArray(searchMemories?.results) ? searchMemories.results : [];
      const memTotal = !isEmptyQuery ? (Number(searchMemories?.total) || memResults.length) : 0;
      const memHasMore = !isEmptyQuery && !!searchMemories?.has_more;
      searchTasks = isEmptyQuery ? collectArchivedWorkerTasks() : searchTasksLocal(q, searchWorkers?.results);
      if (headEl) headEl.hidden = true;
      if ((isEmptyQuery || searchPending) && !searchTasks.length && !searchHits.length && !memResults.length) {
        searchFlat = [];
        if (metaEl) {
          metaEl.hidden = true;
          metaEl.textContent = "";
        }
        if (hintEl) hintEl.textContent = tx("search.hintDefault", "多词用空格分隔");
        if (listEl) listEl.innerHTML = "";
        searchIdx = -1;
        window.__collieHideSearchPanel();
        return;
      }
      const shownTasks = searchTasksExpanded ? searchTasks : searchTasks.slice(0, SEARCH_TASK_COLLAPSED_N);
      const chatTotal = searchTotal || searchHits.length;
      const totalCombined = searchTasks.length + chatTotal + memTotal;
      const shownCombined = shownTasks.length + searchHits.length + memResults.length;
      if (!isEmptyQuery && !shownTasks.length && !searchHits.length && !memResults.length) {
        searchFlat = [];
        if (metaEl) {
          metaEl.hidden = false;
          metaEl.textContent = tx("search.countTotal", "{total} 条", { total: 0 });
        }
        if (hintEl) hintEl.textContent = workerHasMore
          ? tx("search.hintWorkerMore", "还有任务命中，缩小关键词范围可查看")
          : tx("search.hintEmpty", "换个关键词或减少筛选词试试");
        if (listEl) listEl.innerHTML = `<div class="ss-empty">${esc(tx("search.empty", "没有找到包含「{q}」的对话或任务", { q }))}</div>`;
        searchIdx = -1;
        showSearchPanel();
        input?.removeAttribute("aria-activedescendant");
        return;
      }
      const partial = !searchPending && (searchHasMore || memHasMore || shownTasks.length < searchTasks.length);
      const shownCount = searchPending ? shownTasks.length : shownCombined;
      const totalCount = searchPending ? searchTasks.length : totalCombined;
      if (metaEl) {
        if (isEmptyQuery) {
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
        hintEl.textContent = isEmptyQuery
          ? tx("search.hintArchived", "输入关键词搜索对话或任务 · 回车打开只读归档")
          : workerHasMore
            ? tx("search.hintWorkerMore", "还有任务命中，缩小关键词范围可查看")
            : partial
            ? tx("search.hintMore", "共 {total} 条命中，当前展示 {shown} 条", { total: totalCount, shown: shownCount })
            : tx("search.hintJump", "回车或点击打开任务或定位消息");
      }
      searchFlat = [];
      const parts = [];
      let optIdx = 0;
      if (searchHits.length) {
        if (shownTasks.length || memResults.length) {
          parts.push(`<div class="ss-group-head" role="presentation"><span>${esc(tx("search.groupChats", "对话"))}</span></div>`);
        }
        searchHits.forEach((h) => {
          const idx = optIdx++;
          searchFlat.push({ kind: "hit", key: "h:" + (h.id || idx), hit: h });
          const who = h.role === "user" ? tx("common.you", "你") : h.role === "event" ? tx("peer.searchHitWho", "狗友") : "Collie";
          const at = +new Date(h.at) || 0;
          const srcLbl = cleanSourceBadgeLabel(h.source_label);
          const srcHtml = srcLbl ? `<span class="ss-src" title="${esc(srcLbl)}">${esc(srcLbl)}</span>` : "";
          const targetAttr = h.target_id ? ` data-target-id="${esc(h.target_id)}"` : "";
          parts.push(`<button type="button" class="ss-item" id="ss-opt-${idx}" role="option" aria-selected="false" data-hit-id="${esc(h.id)}"${targetAttr}>
          <div class="ss-top"><span class="ss-who ${h.role === "user" ? "user" : h.role === "event" ? "task" : "collie"}">${who}</span>${srcHtml}<span class="ss-when"${at ? ` title="${esc(fullTime(at))}"` : ""}>${esc(at ? sepTime(at) : "")}</span></div>
          <div class="ss-snip">${highlightSnippet(h.snippet, q)}</div>
        </button>`);
        });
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
        parts.push(`<div class="ss-group-head${searchHits.length ? " has-sep" : ""}" role="presentation"><span>${esc(groupTitle)}</span>${moreBtn}</div>`);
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
          parts.push(`<button type="button" class="ss-item" id="ss-opt-${idx}" role="option" aria-selected="false" data-task-idx="${ti}">
          <div class="ss-top"><span class="ss-dot ${esc(t.dotCls)}" aria-hidden="true"></span><span class="ss-who task">${highlightTermsHTML(t.displayTitle, t.highlightQuery)}</span><span class="ss-state-txt${stateCls}">${esc(t.stateLabel)}</span><span class="ss-when"${whenTip ? ` title="${esc(whenTip)}"` : ""}>${esc(whenStr)}</span></div>
          ${snipHtml}
        </button>`);
        });
      }
      if (memResults.length) {
        parts.push(`<div class="ss-group-head${searchHits.length || shownTasks.length ? " has-sep" : ""}" role="presentation"><span>${esc(tx("search.groupMemory", "记忆"))}</span></div>`);
        memResults.forEach((m, mi) => {
          const idx = optIdx++;
          const route = m.route || {};
          const memPath = String(route.path || m.id || "").trim();
          searchFlat.push({ kind: "memory", key: "m:" + (memPath || idx), memory: m });
          const titleStr = String(m.title || memPath || "").trim();
          const pathBadge = memPath && memPath !== titleStr ? `<span class="ss-src" title="${esc(memPath)}">${esc(memPath)}</span>` : "";
          const at = +new Date(m.at) || 0;
          const snipHtml = m.snippet ? `<div class="ss-snip">${highlightSnippet(m.snippet, q)}</div>` : "";
          parts.push(`<button type="button" class="ss-item" id="ss-opt-${idx}" role="option" aria-selected="false" data-mem-idx="${mi}">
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
      if (listEl) listEl.innerHTML = parts.join("");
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
      refreshSearchResults();
    };
    const runSuperSearch = async (raw) => {
      const q = String(raw || "").trim();
      const seq = ++searchSeq;
      searchAbort?.abort();
      if (!q) {
        renderSearchResults("", [], 0, false);
        return;
      }
      const ctrl = new AbortController();
      searchAbort = ctrl;
      const fetchScope = async (term, limit, scope = "") => {
        const path = `/api/super/search?q=${encodeURIComponent(term)}&limit=${limit}` + (scope ? `&scope=${scope}` : "");
        const res = await authFetch(path, {
          credentials: "same-origin",
          signal: ctrl.signal,
        });
        if (seq !== searchSeq) return null;
        noteBuild(res.headers.get("X-Collie-Web"));
        if (res.status === 401) { showLogin(); return null; }
        if (!res.ok) throw new Error(res.statusText);
        return res.json();
      };
      const { textQuery } = parseTaskStatusPrefix(q);
      const [chat, workers, memories] = await Promise.allSettled([
        fetchScope(q, 30),
        textQuery ? fetchScope(textQuery, 50, "worker") : null,
        textQuery ? fetchScope(textQuery, 8, "memory") : null,
      ]);
      if (seq !== searchSeq || input.value.trim() !== q) return;
      const data = chat.status === "fulfilled" ? chat.value : null;
      renderSearchResults(q, data?.results, data?.total, data?.has_more, {
        workers: workers.status === "fulfilled" ? workers.value : null,
        memories: memories.status === "fulfilled" ? memories.value : null,
      });
    };
    let searchCloseTimer = 0;
    let searchInputLastFocusedAt = 0;
    const cancelPendingSearchClose = () => {
      if (searchCloseTimer) { clearTimeout(searchCloseTimer); searchCloseTimer = 0; }
      wrap?.removeAttribute?.("data-closing");
    };
    const openSuperSearch = (selectExisting = false) => {
      if (!wrap || !input || !btn) return;
      const wasHidden = !superSearchOpen || wrap.hidden || wrap.hasAttribute?.("data-closing");
      cancelPendingSearchClose();
      closeCollieThreadsPop({ sync: false });
      closeCollieMenus();
      clearDrawerReturnStack({ syncHistory: false });
      superSearchOpen = true;
      if (typeof flushParkedSuperRows === "function") flushParkedSuperRows();
      wrap.hidden = false;
      btn.classList.add("on");
      btn.setAttribute("aria-expanded", "true");
      syncNotebookVisibility();
      input.focus({ preventScroll: true });
      if (selectExisting && !wasHidden && input.value) input.select();
      const q = input.value.trim();
      if (clearBtn) clearBtn.hidden = !input.value.length;
      if (wasHidden) searchTasksExpanded = false;
      if (q) {
        if (q === searchQuery && !searchPending && (searchFlat.length || !panel.hidden)) showSearchPanel();
        else {
          renderSearchResults(q, [], 0, false, { pendingRemote: true, workers: null, memories: null });
          runSuperSearch(q);
        }
      } else {
        renderSearchResults("", [], 0, false);
      }
      ensureHistoryLoaded();
    };
    const closeSuperSearch = (refocus = false) => {
      if (!wrap || !input || !btn) return;
      clearTimeout(searchTimer);
      searchAbort?.abort();
      searchSeq++;
      if (searchCloseTimer) { clearTimeout(searchCloseTimer); searchCloseTimer = 0; }
      const alreadyHidden = wrap.hidden && !wrap.hasAttribute?.("data-closing");
      superSearchOpen = false;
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
    openSuperSearchWithQueryFn = (rawQ, preloaded = null) => {
      const q = String(rawQ || "").trim();
      if (!wrap || !input || !btn) return false;
      input.value = q;
      if (clearBtn) clearBtn.hidden = !q.length;
      if (q && preloaded && Array.isArray(preloaded.results)) {
        const wasHidden = !superSearchOpen || wrap.hidden || wrap.hasAttribute?.("data-closing");
        cancelPendingSearchClose();
        closeCollieThreadsPop({ sync: false });
        closeCollieMenus();
        clearDrawerReturnStack({ syncHistory: false });
        superSearchOpen = true;
        if (typeof flushParkedSuperRows === "function") flushParkedSuperRows();
        wrap.hidden = false;
        btn.classList.add("on");
        btn.setAttribute("aria-expanded", "true");
        syncNotebookVisibility();
        input.focus({ preventScroll: true });
        if (wasHidden) searchTasksExpanded = false;
        clearTimeout(searchTimer);
        searchAbort?.abort();
        searchSeq++;
        renderSearchResults(q, preloaded.results, preloaded.total || preloaded.results.length, !!preloaded.has_more, { workers: null, memories: null });
        ensureHistoryLoaded();
        return true;
      }
      openSuperSearch(false);
      return true;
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
      searchSeq++;
      const q = raw.trim();
      if (!q) {
        renderSearchResults("", [], 0, false);
        return;
      }
      renderSearchResults(q, [], 0, false, { pendingRemote: true, workers: null });
      searchTimer = setTimeout(() => runSuperSearch(raw), 180);
    };
    btn?.addEventListener("click", (e) => {
      e.preventDefault();
      if (!superSearchOpen || wrap.hidden || wrap.hasAttribute?.("data-closing")) openSuperSearch(false);
      else closeSuperSearch(true);
    });
    clearBtn?.addEventListener("click", () => {
      clearTimeout(searchTimer);
      searchAbort?.abort();
      searchSeq++;
      input.value = "";
      clearBtn.hidden = true;
      renderSearchResults("", [], 0, false);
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
      if (e.key === "ArrowDown" && searchFlat.length) {
        e.preventDefault();
        if (panel.hidden) showSearchPanel();
        searchIdx = (searchIdx + 1) % searchFlat.length;
        syncSearchActive(true);
      } else if (e.key === "ArrowUp" && searchFlat.length) {
        e.preventDefault();
        if (panel.hidden) showSearchPanel();
        searchIdx = (searchIdx - 1 + searchFlat.length) % searchFlat.length;
        syncSearchActive(true);
      } else if (e.key === "Enter") {
        e.preventDefault();
        const q = input.value.trim();
        if (q === searchQuery && searchFlat.length) {
          const active = searchFlat[Math.max(0, searchIdx)];
          if (active?.kind === "task") selectSearchTask(active.task);
          else if (active?.kind === "memory") selectSearchMemory(active.memory);
          else if (active?.kind === "hit" && active.hit?.id) selectSearchHit({ id: active.hit.id, targetId: active.hit.target_id || "" });
        } else if (q) {
          clearTimeout(searchTimer);
          runSuperSearch(q);
        }
      }
    });
    listEl?.addEventListener("mousemove", (e) => {
      const item = e.target.closest(".ss-item");
      if (!item) return;
      const idx = $$(".ss-item", listEl).indexOf(item);
      if (idx >= 0 && idx !== searchIdx) {
        searchIdx = idx;
        syncSearchActive(false);
      }
    });
    listEl?.addEventListener("click", (e) => {
      const toggle = e.target.closest("[data-act=ss-tasks-toggle]");
      if (toggle) {
        e.preventDefault();
        searchTasksExpanded = !searchTasksExpanded;
        refreshSearchResults();
        input?.focus({ preventScroll: true });
        return;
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
