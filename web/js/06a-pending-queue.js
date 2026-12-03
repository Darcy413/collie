  // ───────────────────────────── Unified Pending Queue & In-Place Decisions (A1–A3)
  // Hoisted functions + var state: zero TDZ even when invoked from earlier modules.
  var pendingOpen = false;
  var pendingBarSig = "";
  var pendingListSig = "";
  var superAsks = new Map();
  var _pqNoteId = "";
  var _pqNoteDrafts = null;
  var _pqDismissAllBusy = false;
  var _pqApplyRecBusy = false;
  var _pqBound = false;

  function pqDrafts() { return _pqNoteDrafts || (_pqNoteDrafts = new Map()); }
  function pqAsksMap() { return superAsks || (superAsks = new Map()); }
  function getPqNoteDraft(id) { return id ? (pqDrafts().get(id) || "") : ""; }
  function setPqNoteDraft(id, text) {
    if (!id) return;
    const s = String(text || "");
    if (s) pqDrafts().set(id, s);
    else pqDrafts().delete(id);
  }
  function pqKeepSnap(anchorEntryId = "") {
    const sc = view === "collie" ? viewScroller("collie") : null;
    if (!sc || activeThreadRoot || isCollieNearBottom(sc)) return null;
    cancelCollieLayoutLock();
    cancelInitialAnchor();
    activeCollieRestore = null;
    unreadAnchorApplied = true;
    const snap = (anchorEntryId ? captureEntryAnchor(sc, anchorEntryId) : null) || captureColliePos(sc);
    if (snap) snap.atBottom = false;
    return snap;
  }
  function pqRollbackPick(id) {
    pickedReplyOpts.delete(id);
    justSettledDecisions.delete(id);
    receiptAnimSeen.delete(id);
  }
  function pqResetDecisionUi(id) {
    if (_pqNoteId === id) _pqNoteId = "";
    pqDrafts().delete(id);
    inlineDecisionDrafts.delete(id);
    if (openInlineDecisionId === id) openInlineDecisionId = null;
    if (lastInlineFocusMeta?.id === id) lastInlineFocusMeta = null;
    if (replyTo && (replyTo.entry === id || isSuperComposerEmpty())) setReply(null);
  }

  function superAskVisibleSig(a) {
    return a ? JSON.stringify({ q: a.question || "", c: a.choices || [] }) : "";
  }
  async function loadSuperAsk(pane, force) {
    if (!pane) return;
    const asks = pqAsksMap(), prev = asks.get(pane);
    if ((prev?.loading || prev?.sending) && !force) return;
    asks.set(pane, { ...prev, at: Date.now(), loading: true, sending: false });
    let a = null;
    try { const r = await api(paneURL(pane, "ask")); a = r.asking ? r.approval : null; } catch { a = prev?.a || null; }
    if (asks.get(pane)?.sending && !force) return;
    const changed = superAskVisibleSig(a) !== superAskVisibleSig(prev?.a ?? null);
    asks.set(pane, { at: Date.now(), a });
    if (changed) superAsksGen++;
    if (force || changed) {
      if (view === "collie") renderPendingBar({ skipJump: true });
      syncNavPendingBadge();
    }
  }
  function ensureSuperAsksFresh(needs = null) {
    if (cachePreAuth) return;
    const list = needs || (state.agents || []).filter(isAgentAskVisible);
    const asks = pqAsksMap(), now = Date.now();
    for (let i = 0; i < list.length; i++) {
      const a = list[i];
      if (!a?.pane_id) continue;
      const got = asks.get(a.pane_id);
      if (!got || now - got.at > 4000) loadSuperAsk(a.pane_id);
    }
  }
  setInterval(() => {
    if (view !== "collie") return;
    const needs = (state.agents || []).filter(isAgentAskVisible);
    if (!needs.length) return;
    ensureSuperAsksFresh(needs);
    renderPendingBar({ skipJump: true });
  }, 4000);

  function pendingKindOf(p, e = null) {
    if (p?.kind === "ask" || p?.kind === "opt" || p?.kind === "check" || p?.kind === "later") return p.kind;
    const hasOpts = (Array.isArray(p?.options) && p.options.some((o) => typeof o === "string" && o.trim()))
      || (e ? entryConfirmOptions(e).length > 0 : false);
    return hasOpts ? "opt" : "check";
  }
  function pendingKindRank(p) {
    const k = typeof p === "string" ? p : pendingKindOf(p);
    if (k === "ask") return 0;
    if (k === "opt") return (typeof p === "object" && p && p.reversible) ? 2 : 1;
    return k === "check" ? 3 : 4;
  }
  function userReplyResolvesLater(userEntry, targetItem, list) {
    if (userReplyResolvesEntry(userEntry, targetItem, list)) return true;
    if (!userEntry || userEntry.role !== "user" || !userEntry.re?.entry) return false;
    const tid = typeof targetItem === "string" ? targetItem : (targetItem?.id || "");
    const tObj = (tid && (list || []).find((x) => x?.id === tid)) || (typeof targetItem === "object" ? targetItem : null);
    const tTopic = normalizeTopicKey(cleanTopicText(targetItem?.topic) || effectiveEntryTopic(tObj, list));
    if (!tTopic) return false;
    const uTopic = normalizeTopicKey(effectiveEntryTopic(userEntry, list));
    return !!uTopic && uTopic === tTopic;
  }
  function optimisticallyResolved(p, list = chatEntries()) {
    const id = typeof p === "string" ? p : p?.id;
    if (!id) return false;
    if (dismissedLocal.has(id) || pickedReplyOpts.has(id)) return true;
    if (!pendingSays.length) return false;
    const isLater = typeof p === "object" && p && pendingKindOf(p) === "later";
    if (!isLater && optimisticallyReceded(id, list)) return true;
    if (isLater) return pendingSays.some((m) => userReplyResolvesLater(m, p, list));
    return pendingSays.some((m) => userReplyResolvesEntry(m, typeof p === "object" && p ? p : id, list));
  }
  function activePending() {
    const list = sup.pending || [];
    if (!list.length && !laterLocal.size) return [];
    const entries = pendingSays.length ? chatEntries() : sup.entries;
    const base = list.filter((p) => {
      if (!p?.id) return false;
      if (pendingKindOf(p) === "later" && laterLocal.get(p.id)?.on === false) return false;
      return !optimisticallyResolved(p, entries);
    });
    const have = new Set(base.map((p) => p.id));
    const out = base.slice();
    for (const [id, loc] of laterLocal) {
      if (loc.on && !have.has(id) && loc.item && !optimisticallyResolved(loc.item, entries)) {
        out.push(loc.item);
        have.add(id);
      }
    }
    if (out.length > 1) {
      out.sort((a, b) => {
        const ra = pendingKindRank(a), rb = pendingKindRank(b);
        if (ra !== rb) return ra - rb;
        const ta = +new Date(a.at || 0) || 0, tb = +new Date(b.at || 0) || 0;
        if (tb !== ta) return tb - ta;
        const na = entryIdNum(a.id), nb = entryIdNum(b.id);
        if (nb !== na) return nb - na;
        return String(b.id || "").localeCompare(String(a.id || ""));
      });
    }
    return out;
  }
  function blockedAskPendingItems() {
    const needs = (state.agents || []).filter(isAgentAskVisible);
    if (!needs.length) return [];
    const asks = pqAsksMap(), wl = getWorkerLookup(), out = [];
    for (let i = 0; i < needs.length; i++) {
      const a = needs[i];
      const paneId = String(a.pane_id || a.id || a.name || "").trim();
      if (!paneId) continue;
      const w = (a.name ? wl.byName.get(a.name) : null) || (a.pane_id ? wl.byPane.get(a.pane_id) : null) || null;
      const got = a.pane_id ? asks.get(a.pane_id) : null;
      const askObj = got?.a || null;
      const choices = Array.isArray(askObj?.choices) ? askObj.choices : [];
      const dlg = askObj ? readDialog(askObj.question) : null;
      const cardText = askObj ? [askObj.question || "", askObj.screen || "", ...choices.map((c) => [c.text, c.label, c.desc].filter(Boolean).join(" "))].join("\n") : "";
      const isRouterLogin = a.name === ROUTER && !!cardText && !!loginAuthHintHTML(cardText);
      const who = isRouterLogin ? `${cliAuthMeta(a.kind).engine} CLI` : title(a);
      const topic = cleanTopicText(w?.topic || a.topic);
      const fallbackSub = a.name === ROUTER
        ? tx("collie.blockedRouterSub", "它停在一个对话框上，处理后才能继续")
        : [(KIND_LABEL[a.kind] || a.kind || ""), a.cwd ? tilde(a.cwd) : ""].filter(Boolean).join(" · ");
      out.push({
        id: "ask:" + paneId,
        kind: "ask",
        paneId,
        agent: a,
        worker: w,
        who,
        topic,
        summary: plainLine(dlg?.q || "") || fallbackSub || who,
        at: a.created_at || w?.created_at || "",
        asking: askObj,
        choices,
        reversible: false,
        sending: !!got?.sending,
        loading: !askObj && !!got?.loading,
      });
    }
    if (out.length > 1) {
      out.sort((a, b) => ((+new Date(b.at || 0) || 0) - (+new Date(a.at || 0) || 0)) || a.paneId.localeCompare(b.paneId));
    }
    return out;
  }
  function unifiedPendingQueue() {
    const asks = blockedAskPendingItems(), collie = activePending();
    if (!asks.length) return collie;
    return collie.length ? [...asks, ...collie] : asks;
  }
  function unifiedPendingCount() {
    return (state.agents || []).filter(isAgentAskVisible).length + activePending().length;
  }
  function unifiedActionPendingCount() {
    let n = (state.agents || []).filter(isAgentAskVisible).length;
    const pend = activePending();
    for (let i = 0; i < pend.length; i++) if (pendingKindOf(pend[i]) !== "later") n++;
    return n;
  }
  function resolvePendingOptions(p, e = null) {
    const raw = (Array.isArray(p?.options) && p.options.length) ? p.options : (Array.isArray(e?.options) ? e.options : []);
    return raw.filter((o) => typeof o === "string" && o.trim());
  }
  function isPendingReversibleEligible(p, byId = null) {
    if (!p || pendingKindOf(p) !== "opt" || !p.reversible || !p.id) return false;
    if (busyReplyOpts.has(p.id) || pickedReplyOpts.has(p.id) || dismissedLocal.has(p.id)) return false;
    const e = byId ? byId.get(p.id) : findChatEntryById(p.id);
    if (Array.isArray(e?.switch_options) && e.switch_options.length) return false;
    return resolvePendingOptions(p, e).length > 0;
  }
  function reversiblePendingItems(queue = null, byId = null) {
    return (queue || unifiedPendingQueue()).filter((p) => isPendingReversibleEligible(p, byId));
  }
  function clientLaterSummary(e) {
    if (!e) return "";
    const t = String(e.text || "");
    const sum = plainLine(t.replace(/```[\s\S]*?```/g, " ").replace(/\[image:[^\]]+\]/g, " ")).slice(0, 120) || plainLine(t).slice(0, 120);
    return sum || (Array.isArray(e.files) && e.files.length ? (String(e.files[0]).split(/[\\/]/).pop() || "") : "");
  }
  async function toggleLater(id, forceVal) {
    if (!id) return;
    const cur = activePending().some((p) => p.id === id && pendingKindOf(p) === "later");
    const next = typeof forceVal === "boolean" ? forceVal : !cur;
    if (next === cur) return;
    const e = chatEntries().find((x) => x.id === id);
    if (next) dismissedLocal.delete(id);
    laterLocal.set(id, {
      on: next,
      item: next ? { id, at: e?.at || new Date().toISOString(), summary: clientLaterSummary(e), topic: cleanTopicText(e?.topic), kind: "later" } : null,
    });
    if (view === "collie") renderSuper();
    else if (activeThreadRoot) syncThreadDrawer();
    syncNavPendingBadge();
    try {
      await api("/api/super/later", { body: { id, on: next } });
    } catch (err) {
      laterLocal.delete(id);
      if (view === "collie") renderSuper();
      else if (activeThreadRoot) syncThreadDrawer();
      syncNavPendingBadge();
      toast(err.message, "attn");
    }
  }
  function pendingItemMeta(p, entries = chatEntries(), threadInfo = null, byId = null) {
    if (!p) return { topic: "", kind: "check", actionLabel: tx("collie.todoCue", "待处理") };
    if (pendingKindOf(p) === "ask") {
      return { topic: p.who || p.topic || "", kind: "ask", actionLabel: tx("collie.pendingAskTag", "终端审批") };
    }
    const e = (p.id && byId?.get(p.id)) || (p.id && (entries || []).find((x) => x?.id === p.id)) || null;
    let topic = cleanTopicText(e?.topic || p.topic);
    if (!topic && p.id && threadInfo) {
      const rootId = threadInfo.allMsgToRoot?.get(p.id) || threadInfo.msgToRoot?.get(p.id) || "";
      const th = rootId ? (threadInfo.allThreads?.get(rootId) || threadInfo.threads?.get(rootId) || null) : null;
      topic = cleanTopicText(th?.topic);
    }
    if (!topic && e) {
      const wName = typeof e.re?.worker === "string" ? e.re.worker.trim() : "";
      if (wName) {
        const w = (sup.workers || []).find((x) => x?.name === wName && cleanTopicText(x.topic));
        if (w) topic = cleanTopicText(w.topic);
      }
      if (!topic && e.re?.entry && byId) {
        let cur = byId.get(e.re.entry);
        for (let step = 0; step < 64 && cur && !topic; step++) {
          topic = cleanTopicText(cur.topic);
          cur = cur.re?.entry ? byId.get(cur.re.entry) : null;
        }
      }
    }
    const kind = pendingKindOf(p, e);
    const actionLabel = kind === "opt"
      ? tx("collie.needsDecision", "待拍板")
      : kind === "later"
        ? tx("collie.later", "稍后看")
        : tx("collie.todoCue", "待处理");
    return { topic, kind, actionLabel };
  }

  function closePendingMoreMenu() {
    const menu = $("#pending-more-menu"), btn = $("#pending-more-btn");
    if (menu) {
      if (typeof menu.hidePopover === "function") {
        try { if (menu.matches?.(":popover-open")) menu.hidePopover(); } catch {}
      }
      menu.classList?.remove("is-fallback-open");
    }
    if (btn) btn.setAttribute("aria-expanded", "false");
  }
  function positionPendingMoreMenuFallback(btn, menu) {
    if (!btn || !menu || typeof btn.getBoundingClientRect !== "function") return;
    if (typeof CSS !== "undefined" && typeof CSS.supports === "function" && CSS.supports("position-area", "block-end")) return;
    const br = btn.getBoundingClientRect();
    const vw = typeof innerWidth === "number" ? innerWidth : 1280;
    const vh = typeof innerHeight === "number" ? innerHeight : 800;
    const mw = menu.offsetWidth || 136, mh = menu.offsetHeight || 40;
    const left = Math.max(8, Math.min(vw - mw - 8, br.right - mw));
    const top = br.top - mh - 6 < 8 ? Math.min(vh - mh - 8, br.bottom + 6) : br.top - mh - 6;
    menu.style.left = `${Math.round(left)}px`;
    menu.style.top = `${Math.round(top)}px`;
  }
  function syncPendingMorePopoverEvents() {
    const menu = $("#pending-more-menu");
    if (!menu || menu._pqToggleBound) return;
    menu._pqToggleBound = true;
    menu.addEventListener("toggle", (ev) => {
      const open = ev.newState === "open";
      const curBtn = $("#pending-more-btn");
      if (curBtn) curBtn.setAttribute("aria-expanded", open ? "true" : "false");
      if (open && curBtn) positionPendingMoreMenuFallback(curBtn, menu);
    });
  }

  function renderPendingRowActions(p, e, kind) {
    if (kind === "ask") {
      const pane = esc(p.paneId), dis = p.sending ? " disabled" : "";
      const qHtml = p.summary && p.summary !== p.who ? `<div class="pq-ask-q">${esc(p.summary)}</div>` : "";
      if (p.choices.length) {
        const btns = p.choices.map((c, idx) => `<button type="button" class="pq-opt${(c.current || idx === 0) ? " is-primary" : ""}" data-pq-ask-pane="${pane}" data-pq-ask-choice="${idx}"${dis}>${esc(c.label || c.text || String(idx + 1))}</button>`).join("");
        return `<div class="pq-row-body">${qHtml}<div class="pq-opts">${btns}<button type="button" class="pq-opt is-ghost" data-pq-ask-pane="${pane}" data-pq-ask-key="esc"${dis}>${esc(tx("collie.askEscCancel", "Esc 取消"))}</button></div></div>`;
      }
      if (p.asking) {
        return `<div class="pq-row-body">${qHtml}<div class="pq-opts"><button type="button" class="pq-opt is-primary" data-pq-ask-pane="${pane}" data-pq-ask-key="enter"${dis}>${esc(tx("collie.askConfirm", "确认 ↵"))}</button><button type="button" class="pq-opt is-ghost" data-pq-ask-pane="${pane}" data-pq-ask-key="esc"${dis}>Esc</button><button type="button" class="pq-opt is-ghost" data-pq-open-worker="${pane}">${esc(tx("collie.askOpen", "打开 →"))}</button></div></div>`;
      }
      return `<div class="pq-row-body">${qHtml}<div class="pq-opts"><span class="pq-loading">${esc(tx("collie.askLoading", "读取确认项…"))}</span><button type="button" class="pq-opt is-ghost" data-pq-open-worker="${pane}">${esc(tx("collie.askOpen", "打开 →"))}</button></div></div>`;
    }
    if (kind !== "opt") return "";
    const optList = resolvePendingOptions(p, e);
    if (!optList.length) return "";
    const switchOpts = Array.isArray(e?.switch_options) && e.switch_options.length ? e.switch_options : null;
    const dis = (busyReplyOpts.has(p.id) || pickedReplyOpts.has(p.id)) ? " disabled" : "";
    const optBtns = optList.map((o, idx) => `<button type="button" class="pq-opt${idx === 0 ? " is-primary" : ""}" data-pq-opt-entry="${esc(p.id)}" data-pq-opt="${esc(o)}"${switchOpts ? ` data-pq-switch-idx="${idx}"` : ""}${dis}>${esc((switchOpts && curLang() === "en") ? locEv(o) : o)}</button>`).join("");
    const noteOpen = !switchOpts && _pqNoteId === p.id;
    const savedDraft = noteOpen ? getPqNoteDraft(p.id) : "";
    const noteBtn = switchOpts ? "" : `<button type="button" class="pq-opt is-note-btn${noteOpen ? " is-open" : ""}" data-pq-note-toggle="${esc(p.id)}" aria-expanded="${noteOpen ? "true" : "false"}"${dis}>${ICON_EDIT_MINI}<span>${esc(tx("collie.pqAddNote", "补一句"))}</span></button>`;
    const noteForm = noteOpen
      ? `<div class="pq-note-form" role="group" data-pq-note-form="${esc(p.id)}"><label for="pq-ni-${esc(p.id)}" class="visually-hidden">${esc(tx("collie.pqAddNote", "补一句"))}</label><input id="pq-ni-${esc(p.id)}" type="text" class="pq-note-input" data-pq-note-input="${esc(p.id)}" value="${esc(savedDraft)}" placeholder="${esc(tx("collie.pqNotePlaceholder", "补一句，直接发送…"))}" enterkeyhint="send" autocomplete="off"><button type="button" class="pq-note-send" data-pq-note-send="${esc(p.id)}" title="${esc(tx("common.sendEnter", "发送 (Enter)"))}" aria-label="${esc(tx("common.send", "发送"))}"${savedDraft.trim() ? "" : " disabled"}>${ICON_SEND_UP}</button></div>`
      : "";
    return `<div class="pq-row-body"><div class="pq-opts">${optBtns}${noteBtn}</div>${noteForm}</div>`;
  }

  function renderPendingBar(opts = {}) {
    const wrap = $("#pending-wrap"), bar = $("#pending-bar"), listEl = $("#pending-list");
    if (!wrap || !bar || !listEl) return;
    ensureSuperAsksFresh();
    const pend = unifiedPendingQueue(), total = pend.length;
    if (!total) {
      pendingOpen = false;
      _pqNoteId = "";
      closePendingMoreMenu();
      wrap.hidden = true;
      wrap.classList.remove("open");
      listEl.hidden = true;
      if (pendingListSig !== "") listEl.innerHTML = "";
      pendingBarSig = pendingListSig = "";
      if (!opts.skipJump) updateSuperJump();
      return;
    }
    if (_pqNoteId && !pend.some((p) => p.id === _pqNoteId && pendingKindOf(p) === "opt")) _pqNoteId = "";
    const activeItem = pend[0];
    const canExpand = total >= 2 || activeItem.kind === "opt" || activeItem.kind === "ask";
    if (!canExpand) pendingOpen = false;
    wrap.hidden = false;
    wrap.classList.toggle("open", pendingOpen);

    const sum = activeItem.summary || "";
    const entries = chatEntries();
    const byId = new Map(entries.filter((x) => x?.id).map((x) => [x.id, x]));
    const threadInfo = computeReplyThreads(entries);
    const activeMeta = pendingItemMeta(activeItem, entries, threadInfo, byId);
    const barSig = `${curLang()}:${total}:${canExpand ? 1 : 0}:${activeItem.id}:${activeMeta.topic}:${activeMeta.kind}:${activeItem.reversible ? 1 : 0}:${sum}`;
    if (barSig !== pendingBarSig) {
      pendingBarSig = barSig;
      let mainInner = "", mainTitle = sum;
      const dotCls = `pending-dot is-${activeMeta.kind}${activeItem.reversible ? " is-rev" : ""}`;
      if (activeMeta.kind === "ask") {
        mainTitle = activeItem.topic ? `${activeItem.who} · ${activeItem.topic} — ${sum}` : `${activeItem.who} · ${activeMeta.actionLabel} — ${sum}`;
        mainInner = `<span class="${dotCls}" aria-hidden="true"></span><span class="pending-topic">${esc(activeItem.who)}</span><span class="pending-sep" aria-hidden="true">·</span><span class="pending-kind is-ask">${esc(activeMeta.actionLabel)}</span>${sum && sum !== activeItem.who ? `<span class="pending-sep" aria-hidden="true">·</span><span class="pending-sum">${esc(sum)}</span>` : ""}`;
      } else if (activeMeta.topic) {
        mainTitle = sum ? `${activeMeta.topic} · ${activeMeta.actionLabel} — ${sum}` : `${activeMeta.topic} · ${activeMeta.actionLabel}`;
        mainInner = `<span class="${dotCls}" aria-hidden="true"></span><span class="pending-topic">${esc(activeMeta.topic)}</span><span class="pending-sep" aria-hidden="true">·</span><span class="pending-kind is-${activeMeta.kind}">${esc(activeMeta.actionLabel)}</span>`;
      } else if (activeMeta.kind === "later") {
        mainInner = `<span class="pending-dot is-later" aria-hidden="true"></span><span class="pending-kind is-later">${esc(activeMeta.actionLabel)}</span><span class="pending-sep" aria-hidden="true">·</span><span class="pending-sum">${esc(sum)}</span>`;
      } else {
        mainInner = `<span class="${dotCls}" aria-hidden="true"></span><span class="pending-label">${esc(tx("collie.pending", "待处理"))}</span><span class="pending-sep" aria-hidden="true">·</span><span class="pending-sum">${esc(sum)}</span>`;
      }
      const mainBtn = activeMeta.kind === "ask"
        ? `<button type="button" class="pending-main" data-toggle-pending data-pq-ask-pane="${esc(activeItem.paneId)}" title="${esc(mainTitle)}">${mainInner}</button>`
        : `<button type="button" class="pending-main" data-goto-pending="${esc(activeItem.id)}" title="${esc(mainTitle)}">${mainInner}</button>`;
      if (!canExpand) {
        const doneBtn = `<button type="button" class="pending-done" data-dismiss="${esc(activeItem.id)}" title="${esc(tx("collie.markHandled", "标为已处理"))}" aria-label="${esc(tx("collie.markHandled", "标为已处理"))}">${ICON_CHECK_BOX}</button>`;
        bar.innerHTML = `${mainBtn}${doneBtn}`;
      } else {
        const moreTitle = tx("collie.viewAllPending", "查看全部 {p} 条待处理消息", { p: total });
        const moreAria = tx("collie.expandAllPending", "展开全部 {p} 条待处理消息", { p: total });
        bar.innerHTML = `${mainBtn}<button type="button" class="pending-more" data-toggle-pending aria-expanded="${pendingOpen}" aria-controls="pending-list" title="${esc(moreTitle)}" aria-label="${esc(moreAria)}"><span class="pending-count">${total}</span><svg class="pending-chev" viewBox="0 0 24 24" aria-hidden="true"><path d="M7 14l5-5 5 5"/></svg></button>`;
      }
    } else {
      bar.querySelector("[data-toggle-pending]")?.setAttribute("aria-expanded", String(pendingOpen));
    }

    if (canExpand && pendingOpen) {
      const pendMetaList = pend.map((p) => pendingItemMeta(p, entries, threadInfo, byId));
      const revItems = reversiblePendingItems(pend, byId);
      const dismissableCount = pend.filter((p) => pendingKindOf(p) !== "ask").length;
      const listSig = JSON.stringify([
        curLang(), _pqNoteId, _pqApplyRecBusy ? 1 : 0, revItems.length, dismissableCount,
        pend.map((p, i) => [
          p.id, p.summary, p.at, pendMetaList[i].topic, pendMetaList[i].kind,
          p.reversible ? 1 : 0, p.sending ? 1 : 0, p.loading ? 1 : 0,
          p.kind === "ask" ? (p.choices || []).map((c) => `${c.label || ""}:${c.current ? 1 : 0}`) : resolvePendingOptions(p, byId.get(p.id)),
          busyReplyOpts.has(p.id) ? 1 : 0,
        ]),
      ]);
      if (listSig !== pendingListSig) {
        const actEl = document.activeElement;
        const savedFocus = actEl?.matches?.("[data-pq-note-input]") && listEl.contains?.(actEl)
          ? { id: actEl.dataset.pqNoteInput, start: actEl.selectionStart, end: actEl.selectionEnd } : null;
        pendingListSig = listSig;
        const recBtnHtml = revItems.length >= 1
          ? `<button type="button" class="pending-rec-btn" data-apply-recommended title="${esc(tx("collie.applyRecommendedTitle", "仅批量采纳已标明可撤回的推荐首选项"))}"${_pqApplyRecBusy ? " disabled" : ""}>${esc(tx("collie.applyRecommended", "按推荐处理 {n} 项", { n: revItems.length }))}</button>`
          : "";
        const moreMenuHtml = dismissableCount >= 1
          ? `<button type="button" class="pending-overflow-btn" id="pending-more-btn" popovertarget="pending-more-menu" aria-controls="pending-more-menu" aria-expanded="false" aria-label="${esc(tx("collie.pendingMoreActions", "更多操作"))}" title="${esc(tx("collie.pendingMoreActions", "更多操作"))}"><svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="5" cy="12" r="1.5"/><circle cx="12" cy="12" r="1.5"/><circle cx="19" cy="12" r="1.5"/></svg></button><div class="pending-more-menu" id="pending-more-menu" popover="auto"><button type="button" class="pending-menu-item" data-dismiss-all title="${esc(tx("collie.dismissAllTitle", "全部标为不处理（{n} 条）", { n: dismissableCount }))}" aria-label="${esc(tx("collie.dismissAllAria", "全部不处理（{n} 条）", { n: dismissableCount }))}">${esc(tx("collie.dismissAll", "全部不处理"))}</button></div>`
          : "";
        const headHtml = `<div class="pending-list-head"><span class="pending-list-title">${esc(tx("collie.pendingQueueTitle", "待拍板"))}<span class="pending-sep" aria-hidden="true">·</span><span class="pending-list-n">${total}</span></span><div class="pending-list-acts">${recBtnHtml}${moreMenuHtml}</div></div>`;
        const rows = pend.map((p, i) => {
          const meta = pendMetaList[i], ent = meta.kind !== "ask" ? (byId.get(p.id) || null) : null;
          const dotCls = `pending-dot is-${meta.kind}${p.reversible ? " is-rev" : ""}`;
          const rowTitle = meta.kind === "ask"
            ? tx("collie.openContext", "查看上下文")
            : (meta.topic ? (p.summary ? `${meta.topic} · ${meta.actionLabel} — ${p.summary}` : `${meta.topic} · ${meta.actionLabel}`) : p.summary);
          let bodyHtml = "";
          if (meta.kind === "ask") {
            const subTopic = p.topic ? `<span class="pending-sep" aria-hidden="true">·</span><span class="pending-sum">${esc(p.topic)}</span>` : "";
            bodyHtml = `<span class="pending-topic-group"><span class="pending-topic">${esc(p.who)}</span><span class="pending-sep" aria-hidden="true">·</span><span class="pending-kind is-ask">${esc(meta.actionLabel)}</span>${subTopic}</span>`;
          } else if (meta.kind === "opt") {
            const revTag = p.reversible ? `<span class="pending-kind is-rev">${esc(tx("collie.reversibleTag", "可撤回"))}</span>` : "";
            bodyHtml = meta.topic
              ? `<span class="pending-topic-group"><span class="pending-topic">${esc(meta.topic)}</span>${p.summary && p.summary !== meta.topic ? `<span class="pending-sep" aria-hidden="true">·</span><span class="pending-sum">${esc(p.summary)}</span>` : ""}${revTag}</span>`
              : `<span class="pending-sum">${esc(p.summary)}</span>${revTag}`;
          } else if (meta.topic) {
            bodyHtml = `<span class="pending-topic-group"><span class="pending-topic">${esc(meta.topic)}</span><span class="pending-sep" aria-hidden="true">·</span><span class="pending-kind is-${meta.kind}">${esc(meta.actionLabel)}</span></span>`;
          } else if (meta.kind === "later") {
            bodyHtml = `<span class="pending-kind is-later">${esc(meta.actionLabel)}</span><span class="pending-sep" aria-hidden="true">·</span><span class="pending-sum">${esc(p.summary)}</span>`;
          } else {
            bodyHtml = `<span class="pending-sum">${esc(p.summary)}</span>`;
          }
          const jumpAttr = meta.kind === "ask" ? `data-pq-open-worker="${esc(p.paneId)}"` : `data-goto-pending="${esc(p.id)}"`;
          const doneBtnHtml = meta.kind === "ask" ? "" : `<button type="button" class="pending-done" data-dismiss="${esc(p.id)}" title="${esc(tx("collie.markHandled", "标为已处理"))}" aria-label="${esc(tx("collie.markHandled", "标为已处理"))}">${ICON_CHECK_BOX}</button>`;
          const actionsHtml = renderPendingRowActions(p, ent, meta.kind);
          return `<div class="pending-item is-${meta.kind}${p.reversible ? " is-reversible" : ""}${actionsHtml ? " has-actions" : ""}" data-pq-id="${esc(p.id)}"><div class="pq-row-head"><button type="button" class="pending-jump" ${jumpAttr} title="${esc(rowTitle)}"><span class="${dotCls}" aria-hidden="true"></span>${bodyHtml}<span class="pending-time">${esc(sepTime(p.at))}</span><span class="pq-chev-go" aria-hidden="true">›</span></button>${doneBtnHtml}</div>${actionsHtml}</div>`;
        });
        listEl.innerHTML = `${headHtml}<div class="pending-list-rows">${rows.join("")}</div>`;
        syncPendingMorePopoverEvents();
        if (savedFocus?.id) {
          const nextInp = listEl.querySelector?.(`[data-pq-note-input="${CSS.escape(savedFocus.id)}"]`);
          if (nextInp) {
            try { nextInp.focus({ preventScroll: true }); } catch {}
            if (typeof savedFocus.start === "number" && typeof nextInp.setSelectionRange === "function") {
              try { nextInp.setSelectionRange(savedFocus.start, savedFocus.end ?? savedFocus.start); } catch {}
            }
          }
        }
      }
      listEl.hidden = false;
    } else {
      closePendingMoreMenu();
      listEl.hidden = true;
      if (pendingListSig !== "") { listEl.innerHTML = ""; pendingListSig = ""; }
    }
    if (!opts.skipJump) updateSuperJump();
  }

  async function dismissPending(id, opts = null) {
    if (!id || dismissedLocal.has(id)) return;
    const keepSnap = pqKeepSnap(id);
    const prevLater = laterLocal.get(id);
    laterLocal.delete(id);
    dismissedLocal.add(id);
    if (_pqNoteId === id) _pqNoteId = "";
    markTopicReadByEntryId(id, chatEntries(), { wholeTopic: true, skipRender: true });
    if (replyTo?.entry === id) setReply(null);
    renderSide();
    if (view === "collie") renderSuper(keepSnap ? { restore: keepSnap } : undefined);
    else if (activeThreadRoot) syncThreadDrawer();
    try {
      if (opts?.keepalive) await api("/api/super/dismiss", { body: { id }, keepalive: true });
      else await api("/api/super/dismiss", { body: { id } });
    } catch (err) {
      dismissedLocal.delete(id);
      if (prevLater) laterLocal.set(id, prevLater);
      renderSide();
      if (view === "collie") renderSuper();
      else if (activeThreadRoot) syncThreadDrawer();
      if (!opts?.silent) toast(err.message, "attn");
    }
  }

  async function dismissAllPending() {
    if (_pqDismissAllBusy) return;
    const targets = activePending().map((p) => p.id).filter((id) => id && !dismissedLocal.has(id));
    if (!targets.length) return;
    _pqDismissAllBusy = true;
    closePendingMoreMenu();
    const keepSnap = pqKeepSnap();
    const added = [], prevLaters = [];
    for (const id of targets) {
      if (laterLocal.has(id)) { prevLaters.push([id, laterLocal.get(id)]); laterLocal.delete(id); }
      dismissedLocal.add(id);
      markTopicReadByEntryId(id, chatEntries(), { wholeTopic: true, skipRender: true });
      added.push(id);
      if (replyTo?.entry === id) setReply(null);
      if (openInlineDecisionId === id) { openInlineDecisionId = null; lastInlineFocusMeta = null; }
      if (_pqNoteId === id) _pqNoteId = "";
    }
    if (!blockedAskPendingItems().length) pendingOpen = false;
    renderSide();
    if (view === "collie") renderSuper(keepSnap ? { restore: keepSnap } : undefined);
    try {
      await api("/api/super/dismiss-all", { body: { thread: "chat:main" } });
    } catch (err) {
      for (const id of added) dismissedLocal.delete(id);
      for (const [id, loc] of prevLaters) laterLocal.set(id, loc);
      renderSide();
      if (view === "collie") renderSuper();
      toast(err.message, "attn");
    } finally {
      _pqDismissAllBusy = false;
    }
  }

  async function applyRecommendedPending() {
    if (_pqApplyRecBusy) return;
    const entries = chatEntries();
    const byId = new Map(entries.filter((x) => x?.id).map((x) => [x.id, x]));
    const targets = reversiblePendingItems(unifiedPendingQueue(), byId);
    if (!targets.length) return;
    _pqApplyRecBusy = true;
    closePendingMoreMenu();
    const keepSnap = pqKeepSnap(), nowIso = new Date().toISOString(), pickedIds = [];
    for (const p of targets) {
      const opts = resolvePendingOptions(p, byId.get(p.id));
      if (!opts.length) continue;
      pickedIds.push(p.id);
      busyReplyOpts.add(p.id);
      pickedReplyOpts.set(p.id, { state: "picked", text: opts[0], at: nowIso, sending: true });
      markDecisionJustSettled(p.id);
      markTopicReadByEntryId(p.id, entries, { wholeTopic: true, skipRender: true });
      if (_pqNoteId === p.id) _pqNoteId = "";
      if (replyTo?.entry === p.id) setReply(null);
    }
    renderSide();
    if (view === "collie") renderSuper(keepSnap ? { restore: keepSnap } : undefined);
    else if (activeThreadRoot) syncThreadDrawer();
    try {
      const res = await api("/api/super/apply-recommended", { body: { thread: "chat:main", ids: pickedIds } });
      for (const id of pickedIds) { const pk = pickedReplyOpts.get(id); if (pk) pk.sending = false; }
      const n = Number(res?.count) || pickedIds.length;
      if (n > 0) toast(tx("collie.applyRecommendedDone", "已按推荐处理 {n} 项", { n }));
      renderSide();
      if (view === "collie") renderPendingBar();
    } catch (err) {
      for (const id of pickedIds) pqRollbackPick(id);
      renderSide();
      if (view === "collie") renderSuper();
      else if (activeThreadRoot) syncThreadDrawer();
      toast(err.message, "attn");
    } finally {
      for (const id of pickedIds) busyReplyOpts.delete(id);
      _pqApplyRecBusy = false;
      if (view === "collie") renderPendingBar({ skipJump: true });
    }
  }

  async function pickPendingQueueOpt(id, optText, switchIdxRaw = "") {
    if (!id || !optText || busyReplyOpts.has(id)) return;
    busyReplyOpts.add(id);
    pqResetDecisionUi(id);
    const e = findChatEntryById(id), keepSnap = pqKeepSnap();
    pickedReplyOpts.set(id, { state: "picked", text: optText, at: new Date().toISOString(), sending: true });
    markDecisionJustSettled(id);
    markTopicReadByEntryId(id, chatEntries(), { wholeTopic: true, skipRender: true });
    renderSide();
    if (view === "collie") renderPendingBar({ skipJump: true });
    if (switchIdxRaw !== undefined && switchIdxRaw !== "") {
      if (view === "collie") renderSuper(keepSnap ? { restore: keepSnap } : { force: true });
      try {
        const res = await api("/api/super/router/recover", { method: "POST", body: { entry_id: id, option_index: Number(switchIdxRaw) } });
        const pk = pickedReplyOpts.get(id); if (pk) pk.sending = false;
        chpEnginesLoaded = false; chpModelsInfo = null; chpModelsKind = ""; chpPopSig = "";
        if (res?.settings && typeof res.settings === "object") chpSyncSettingsBase(res.settings, sup.router);
        if (sup.router && res?.kind) { sup.router.kind = chpKindKey(res.kind); sup.router.model = res.model || ""; sup.router.fallback_active = false; sup.router.error = null; }
        renderCollieHead(); renderCollieHeadPop(); renderRouterPendingBars();
        toast(tx("collie.quotaSwitchOk", "已切至 {target}，正在继续处理刚才的消息", { target: res?.target || (curLang() === "en" ? locEv(optText) : optText) }));
        api("/api/super").then((d) => applyLiveSuper(d)).catch(() => {});
      } catch (err) {
        pqRollbackPick(id); renderSide(); if (view === "collie") renderSuper();
        toast(err?.message || tx("collie.quotaSwitchFailed", "切换失败，请稍后重试"), "attn");
      } finally {
        busyReplyOpts.delete(id); if (view === "collie") renderPendingBar({ skipJump: true });
      }
      return;
    }
    await pqSendInPlace(id, optText, e, keepSnap, true, "");
  }

  async function submitPendingQueueNote(id, rawText) {
    const text = String(rawText || "").trim();
    if (!id || !text || busyReplyOpts.has(id)) return;
    busyReplyOpts.add(id);
    const prevDraft = getPqNoteDraft(id);
    pqResetDecisionUi(id);
    const e = findChatEntryById(id), keepSnap = pqKeepSnap();
    pickedReplyOpts.set(id, { state: "custom", text, at: new Date().toISOString(), sending: true, inPlace: true });
    markDecisionJustSettled(id);
    markTopicReadByEntryId(id, chatEntries(), { wholeTopic: true, skipRender: true });
    renderSide();
    if (view === "collie") renderPendingBar({ skipJump: true });
    await pqSendInPlace(id, text, e, keepSnap, false, prevDraft || text);
  }

  async function pqSendInPlace(id, text, e, keepSnap, isPick, rollbackDraft) {
    const restore = () => { pqRollbackPick(id); if (rollbackDraft) setPqNoteDraft(id, rollbackDraft); };
    try {
      await sendSuper(text, e ? { entry: e.id, who: "Collie", text: e.text } : { entry: id, who: "Collie", text: "" }, false, undefined, {
        ...(isPick ? { pick: true } : { inPlace: true }), scrollBottom: false, commitRead: false, restore: keepSnap, onRollback: restore,
      });
      const pk = pickedReplyOpts.get(id); if (pk) pk.sending = false;
    } catch (err) {
      restore(); renderSide(); if (view === "collie") renderPendingBar({ skipJump: true });
      toast(err.message, "attn");
    } finally {
      busyReplyOpts.delete(id); if (view === "collie") renderPendingBar({ skipJump: true });
    }
  }

  async function answerPendingAsk(pane, choiceIdx = null, keyName = "") {
    if (!pane) return;
    const asks = pqAsksMap(), cur = asks.get(pane);
    if (cur?.sending) return;
    let kind = "keys", body = null;
    if (choiceIdx !== null && choiceIdx !== undefined && choiceIdx !== "") {
      const c = cur?.a?.choices?.[Number(choiceIdx)];
      if (!c) return;
      if (c.keys?.length) body = { keys: c.keys };
      else if (c.text) { kind = "text"; body = { text: c.text }; }
      else body = { keys: ["enter"] };
    } else if (keyName) {
      body = { keys: [keyName] };
    } else return;
    asks.set(pane, { ...(cur || { at: Date.now() }), sending: true });
    if (view === "collie") renderPendingBar({ skipJump: true });
    try {
      await api(paneURL(pane, kind), { body });
      await new Promise((r) => setTimeout(r, 350));
      await loadSuperAsk(pane, true);
    } catch (err) {
      const after = asks.get(pane); if (after) after.sending = false;
      if (view === "collie") renderPendingBar({ skipJump: true });
      toast(err.message, "attn");
    }
  }

  function openPendingAskContext(paneId) {
    if (!paneId) return;
    pendingOpen = false;
    _pqNoteId = "";
    renderPendingBar();
    const ag = (state.agents || []).find((a) => a && (a.pane_id === paneId || a.id === paneId));
    if (ag && ag.name && ag.name !== ROUTER && typeof openWorkerDrawer === "function") {
      openWorkerDrawer({ worker: ag.name, paneId: ag.pane_id || paneId });
      return;
    }
    location.hash = "#/p/" + encodeURIComponent(paneId);
  }

  function pqWrapClick(ev) {
    const recBtn = ev.target.closest("[data-apply-recommended]");
    if (recBtn) { ev.preventDefault(); ev.stopPropagation(); applyRecommendedPending(); return; }
    const disAll = ev.target.closest("[data-dismiss-all]");
    if (disAll) { ev.preventDefault(); ev.stopPropagation(); dismissAllPending(); return; }
    const moreBtn = ev.target.closest("#pending-more-btn");
    if (moreBtn) {
      const menu = $("#pending-more-menu");
      if (menu && typeof menu.showPopover !== "function") {
        ev.preventDefault(); ev.stopPropagation();
        const nextOpen = !menu.classList.contains("is-fallback-open");
        menu.classList.toggle("is-fallback-open", nextOpen);
        moreBtn.setAttribute("aria-expanded", nextOpen ? "true" : "false");
        if (nextOpen) positionPendingMoreMenuFallback(moreBtn, menu);
      }
      return;
    }
    const dis = ev.target.closest("[data-dismiss]");
    if (dis) { ev.preventDefault(); ev.stopPropagation(); dismissPending(dis.dataset.dismiss); return; }
    const askOpt = ev.target.closest("[data-pq-ask-pane][data-pq-ask-choice], [data-pq-ask-pane][data-pq-ask-key]");
    if (askOpt) { ev.preventDefault(); ev.stopPropagation(); answerPendingAsk(askOpt.dataset.pqAskPane, askOpt.dataset.pqAskChoice ?? null, askOpt.dataset.pqAskKey || ""); return; }
    const pqOpt = ev.target.closest("[data-pq-opt-entry]");
    if (pqOpt) { ev.preventDefault(); ev.stopPropagation(); pickPendingQueueOpt(pqOpt.dataset.pqOptEntry, pqOpt.dataset.pqOpt || "", pqOpt.dataset.pqSwitchIdx ?? ""); return; }
    const noteSend = ev.target.closest("[data-pq-note-send]");
    if (noteSend) {
      ev.preventDefault(); ev.stopPropagation();
      const inp = noteSend.closest?.("[data-pq-note-form]")?.querySelector?.("[data-pq-note-input]");
      if (inp?.value?.trim()) submitPendingQueueNote(noteSend.dataset.pqNoteSend, inp.value);
      return;
    }
    const noteTog = ev.target.closest("[data-pq-note-toggle]");
    if (noteTog) {
      ev.preventDefault(); ev.stopPropagation();
      const tid = noteTog.dataset.pqNoteToggle;
      _pqNoteId = _pqNoteId === tid ? "" : tid;
      renderPendingBar({ skipJump: true });
      if (_pqNoteId) {
        const inp = $("#pending-list")?.querySelector?.(`[data-pq-note-input="${CSS.escape(_pqNoteId)}"]`);
        if (inp) {
          try { inp.focus({ preventScroll: true }); } catch {}
          if (typeof inp.setSelectionRange === "function") { try { inp.setSelectionRange(inp.value.length, inp.value.length); } catch {} }
        }
      }
      return;
    }
    if (ev.target.closest("[data-toggle-pending]")) { ev.preventDefault(); pendingOpen = !pendingOpen; if (!pendingOpen) _pqNoteId = ""; renderPendingBar(); return; }
    const openW = ev.target.closest("[data-pq-open-worker]");
    if (openW) { ev.preventDefault(); openPendingAskContext(openW.dataset.pqOpenWorker); return; }
    const go = ev.target.closest("[data-goto-pending]");
    if (go) { ev.preventDefault(); jumpToEntry(go.dataset.gotoPending); }
  }
  function bindPendingQueueEvents() {
    if (_pqBound) return;
    _pqBound = true;
    const wrap = $("#pending-wrap");
    if (!wrap) return;
    wrap.addEventListener("click", pqWrapClick);
    wrap.addEventListener("input", (ev) => {
      const inp = ev.target?.closest?.("[data-pq-note-input]");
      if (!inp) return;
      setPqNoteDraft(inp.dataset.pqNoteInput, inp.value);
      const sendBtn = inp.closest?.("[data-pq-note-form]")?.querySelector?.("[data-pq-note-send]");
      if (sendBtn) sendBtn.disabled = !String(inp.value || "").trim();
    });
    wrap.addEventListener("focusin", (ev) => {
      const inp = ev.target?.closest?.("[data-pq-note-input]");
      if (inp) { trackIME(inp); bindCompositionGuard(inp); }
    });
    wrap.addEventListener("keydown", (ev) => {
      const inp = ev.target?.closest?.("[data-pq-note-input]");
      if (!inp) return;
      const id = inp.dataset.pqNoteInput, ime = trackIME(inp);
      if (ev.key === "Enter") {
        ev.preventDefault(); ev.stopPropagation();
        if (ev.isComposing || ev.keyCode === 229 || isIMEComposing(ev, ime) || isPostCompositionSafariEnter(ev, ime) || ev.repeat) return;
        if (String(inp.value || "").trim()) submitPendingQueueNote(id, inp.value);
      } else if (ev.key === "Escape" && !(ev.isComposing || ev.keyCode === 229 || isIMEComposing(ev, ime))) {
        ev.preventDefault(); ev.stopPropagation();
        _pqNoteId = "";
        renderPendingBar({ skipJump: true });
        $("#pending-list")?.querySelector?.(`[data-pq-note-toggle="${CSS.escape(id)}"]`)?.focus?.({ preventScroll: true });
      }
    });
    document.addEventListener("click", (ev) => {
      const w = $("#pending-wrap");
      const inside = (typeof ev.composedPath === "function" && ev.composedPath().includes(w)) || !!ev.target?.closest?.("#pending-wrap");
      if (!inside) { closePendingMoreMenu(); if (pendingOpen) { pendingOpen = false; _pqNoteId = ""; renderPendingBar(); } }
    });
    document.addEventListener("keydown", (ev) => {
      if (ev.key !== "Escape" || !pendingOpen || document.querySelector("dialog[open]")) return;
      const menu = $("#pending-more-menu");
      if (menu && (menu.matches?.(":popover-open") || menu.classList?.contains("is-fallback-open"))) {
        closePendingMoreMenu(); $("#pending-more-btn")?.focus?.({ preventScroll: true }); return;
      }
      const returnFocus = $("#pending-list")?.contains?.(document.activeElement);
      pendingOpen = false; _pqNoteId = ""; renderPendingBar();
      if (returnFocus) $("#pending-bar")?.querySelector?.("[data-toggle-pending]")?.focus?.();
    });
  }
  bindPendingQueueEvents();
