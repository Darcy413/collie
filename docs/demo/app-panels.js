/* Collie — lazy automation/peers/memory/settings panels. No build step, no framework. */
window.__collieRegisterPanels = function(__H) {
  "use strict";
  const __S = __H.s;
  const {
    $, $$, AGENT_LABEL, agyRejectsEffort, ago, allKnownWorkers, anchorPopover, api,
    applyAutoBodyMode, applyComposerDispatchBarPref, applyDelegateDecisionPref, applyLook, archiveForWorker, AT_BOTTOM_PX,
    authFetch, autoCache, base, bindDrawerSheetDrag, builtinFileOverrideFor, cacheSettingsData,
    canApplyQueuedAutoUpdate, cancelQueuedUpdate, canTransitionDisplay, checkUpdates,
    chpCancelSettingsRefresh, chpHandleLiveRouter, chpSyncSettingsBase, cleanUpdateError,
    clearPopoverAnchorStyles, closeDirPick, closePick, COAT_GROUPS, COATS, collieAvatarImgHTML,
    composerDispatchBarEnabled, computeInboxSig, computeSettingsPlgSig, computeSettingsSig, computeTimersSig, copy, copyText,
    curLang, currentHubDisplayName, daySepLabel, defaultModelName, DELEGATE_DECISION_MAX_RUNES,
    delegateDecisionCustomLabel, delegateDecisionDefaultLabel, delegateDecisionEnabled,
    delegateDecisionPrefSig, devRename, drawNextShuffledIdx, EFFORT_LABEL, effectiveAgentLastError,
    effortsFor, ENGINE_OVERRIDE_ROWS, enhanceDirInput, esc, extractPeerInviteCode,
    extractPeerNameFromEventText, fetchAutoPlugins, fetchSettingsCached, fetchSuperPeers,
    filteredInboxTriggers, flashCopyButtonOk, flushPhraseCustomHubSync, FONTS, friendlyCatalogModelName,
    friendlyModelDisplay, fullTime, getAgentByName, gmIn, gmKeyed, gmLive, gmSw, grow,
    guardPopoverClosePin, handleHubSwitchClick, hasDistinctThinkingPhrases, hhmm, hubSwitchExtSVG,
    hydrateRichContent, identityDisplayName, identityErrorText, identityPreviewImgHTML, identityProfile,
    INBOX_PAGE_SIZE, inboxExpanded, inboxTextId, inspectCustomThinkingPhrases, INT_ICONS, intModal, isCanonicalPeerInvite,
    isIMEComposing, isLoginVisible, isOld, isPeerThreadId, isPopoverOpen, isPostCompositionSafariEnter,
    isWorkerAborted, jumpToEntry, kb, KIND_LABEL, loadAgentPlugins, loadAuto, loadExternal, loadHistory,
    loadHubs, loadLarkStatus, loadNotebook, loadRecommendedRoutines, loadUIPrefs, localDayKey, locInt,
    machineDisplay, markProgrammaticScroll, md, memDoneState, memFileCache, memImportFile,
    modelInfoResolved, modelsFor, narrow, newCode, normalizeAutoTab, normalizePeerInviteFrag,
    normalizePrefsTab, normalizeProactiveIntervalJS, normalizeThinkingPhrasePack,
    normalizeThinkingPhraseRaw, normModelKind, normSup, notifyEnvState, openAuto, openFile,
    openWorkerFromAnywhere, openWorkerFromLink, pad2, pairing, paneOf, parkOffscreenSuperRows,
    parsePeerThreadId, parseSafeHubUrl, parseSafePluginProxyUrl, patchHubSettings, patchPeerCardAvatar,
    patchSettingsPluginsInPlace, PEER_INVITE_V1_PREFIX, PEER_INVITE_V2_PREFIX, peerAvatarImgHTML,
    peerEventKindBadge, PI_THINKING_SUFFIX_RE, ping, pinPopoverForClose, plgSig, pluginCanOpenWeb,
    pluginCatalogByMachine, pluginCleanSummary, pluginGlyphKey, pluginIconSVG, pluginKindLabel,
    pluginLabelOf, pluginOpenWebHref, pluginSourceTypeLabel, pluginStateLabel, prefersPeerReducedMotion,
    prefersReducedMotion, prefs, processAvatarFile, RECOMMENDED_ROUTINE_DEFAULTS, RECOMMENDED_ROUTINE_TOTAL,
    recommendedBaseSnapshot, recommendedRoutinesFrom, releasePopoverClosePin, remote,
    renderCollieHead, renderRouterPendingBars, renderSide, renderSidePluginPages, renderSuper, renderTarget,
    renderUpdateEntry, repaintPeerAvatarSurfaces, replaceHash, requestHubUpdate, resetSuperWorkingPhraseDeck,
    resetUpdateFlow, resolveThinkingPhrasePool, restoreSimpleScroll, route, ROUTER, runeCount,
    saveIdentityPatch, schedulePhraseCustomHubSync, scheduleUnparkSuperRows, seedPeerAvatarData,
    selectCoatPref, setLocalState, setMode, setText, shouldShowPeerSubject, showLogin,
    SOURCE_LABEL, SOURCE_ZH, standalonePluginsFor, STATUS_LABEL, store, stripThreadMarkdownLine,
    superWorkingPoolSig, supportsNativeAnchorPositioning, supportsTopLayerExit, syncCoatPickerUI,
    syncDevModeUI, syncDispatchBarSwitchUI, syncPendingUpdateFromServer, syncPick, syncPrefsTabsUI,
    syncThreadComposerHint, syncUIPrefsPatch, THINKING_PHRASE_MAX_LINES, THINKING_PHRASE_MAX_RUNES,
    THINKING_PHRASE_PACKS, tilde, tildeForMachine, timeoutSignal, timerForm, timerModal, timerRunsOpen,
    title, toast, trackIME, triggerBlobDownload, tx, UPDATE_REQ_OPTS, updateFlow,
    updateQueuedLabel, updateQueuedNoteText, validateDelegateDecisionLabel, viewScroller,
    waitForNodesReconnect, when, workerDisplayName, workerLabelOf, workerStatus,
  } = __H.fn;
  // ───────────────────────────── integrations store & centered modal
  const PEER_OV_DEFAULT_MAX = 5;
  let peerOvExpanded = false;
  let intPairTimer = null;
  let intOnboardPollTimer = null;
  let intOnboardTickTimer = null;
  let peerScanStream = null;
  let peerScanRAF = 0;
  const PEER_JOIN_BASE = "https://lihuanyu0w0.github.io/collie/join/#";
  const PEER_MODES_ZH = [
    {
      id: "advise",
      label: "只读协查与知会",
      short: "只读协查",
      rec: "推荐",
      desc: "查清并拟回复、建议记笔记，不提议本机改动",
    },
    {
      id: "notify",
      label: "只留便签，不唤醒 Collie",
      short: "只留便签",
      rec: "",
      desc: "把来信原文留在聊天里，不自动查证、不耗额度",
    },
    {
      id: "propose",
      label: "协查并可提议执行",
      short: "查完给方案",
      rec: "",
      desc: "协查、记笔记，协助/接力时先核条件并给方案，批准再干活",
    },
  ];
  const getPeerModes = () => PEER_MODES_ZH.map((m) => ({
    id: m.id,
    label: tx(`peer.mode.${m.id}.label`, m.label),
    short: tx(`peer.mode.${m.id}.short`, m.short),
    rec: m.rec ? tx("common.recommended", m.rec) : "",
    desc: tx(`peer.mode.${m.id}.desc`, m.desc),
  }));
  const peerModeInfo = (id) => {
    const list = getPeerModes();
    return list.find((m) => m.id === id) || list[0];
  };
  const PEER_MODE_TEXT = new Proxy({}, { get(_t, p) { return typeof p === "string" ? peerModeInfo(p).label : undefined; } });
  const INT_STATUS_ZH = {
    connected: "已连通",
    connecting: "连接中",
    error: "连接异常",
    unconfigured: "未配置",
    disabled: "已暂停",
  };
  const INT_STATUS_TEXT = new Proxy(INT_STATUS_ZH, { get(t, p) { return typeof p === "string" && Object.prototype.hasOwnProperty.call(t, p) ? tx("int.st." + p, t[p]) : t[p]; } });
  const getIntCliHintCard = () => ({
    kind: "gitforge-cli-hint",
    name: tx("int.customCliName", "自定义代码托管 CLI"),
    subtitle: tx("int.customCliSub", "可插拔本机 CLI 适配器 · 零公网门槛"),
    description: tx("int.customCliDesc", "在 ~/.collie/providers/ 放入声明式 JSON 插件，即可免公网追踪任意自建或企业 Git 平台的 MR 评审、评论 @我 与流水线失败。"),
  });
  function intEffectiveState(item) {
    const raw = item?.health?.state;
    if (raw && INT_STATUS_TEXT[raw]) return raw;
    if (!item?.configured) return "unconfigured";
    return item.enabled ? "connecting" : "disabled";
  }
  function intTimeHint(item, st) {
    if (st === "unconfigured") {
      if (item.extra?.provider_type === "cli") return tx("int.cliPluginReady", "本机 CLI 插件就绪");
      return tx("int.notConnected", "尚未连接");
    }
    if (st === "disabled") return tx("int.closed", "已关闭接入");
    if (st === "connecting") return item.health?.detail ? locInt(item.health.detail) : tx("int.connectingHint", "正在连接…");
    if (st === "error") return item.health?.last_error ? item.health.last_error.slice(0, 32) : tx("int.checkConfig", "需要检查配置");
    if (item.health?.last_active_at) return tx("int.activeAgo", "{ago}活跃", { ago: ago(item.health.last_active_at) });
    if (item.health?.last_ok_at) return tx("int.okAgo", "{ago}连通", { ago: ago(item.health.last_ok_at) });
    if (item.extra?.engine === "gitforge") return item.health?.detail ? locInt(item.health.detail) : tx("int.pollingReady", "轮询就绪");
    return tx("int.wsOnline", "长连接在线");
  }
  function peerCardSummary(pr) {
    const enabled = pr ? pr.enabled !== false : (__S.sup.peers_summary ? __S.sup.peers_summary.enabled !== false : true);
    const list = Array.isArray(pr?.peers) ? pr.peers : [];
    const total = pr ? list.length : (__S.sup.peers_summary?.total || 0);
    const active = pr ? list.filter((x) => x.status === "active").length : (__S.sup.peers_summary?.active || 0);
    const paused = pr ? list.filter((x) => x.status === "paused").length : (__S.sup.peers_summary?.paused || 0);
    const revoked = pr ? list.filter((x) => x.status === "revoked_by_peer").length : (__S.sup.peers_summary?.revoked || 0);
    const pendingIn = pr ? list.filter((x) => x.status === "pending_incoming").length : (__S.sup.peers_summary?.pending_incoming || 0);
    const pendingOut = pr ? list.filter((x) => x.status === "pending_outgoing").length : (__S.sup.peers_summary?.pending_outgoing || 0);
    if (pendingIn > 0) {
      return {
        enabled, total, active, paused, revoked, pendingIn, pendingOut,
        state: "paused", stateLbl: tx("peer.sum.pendingState", "{n} 条待审批", { n: pendingIn }),
        hint: active > 0 ? tx("peer.sum.pendingHintWithActive", "{n} 位狗友直连 · 有新申请", { n: active }) : tx("peer.sum.pendingHint", "有狗友申请待你通过"),
        act: tx("common.reviewChev", "去审批 ›"),
      };
    }
    if (!enabled) {
      return { enabled, total, active, paused, revoked, pendingIn, pendingOut, state: "disabled", stateLbl: tx("int.st.disabled", "已暂停"), hint: tx("peer.sum.pausedHint", "收件箱暂停接收"), act: tx("common.manage", "管理 ›") };
    }
    if (total === 0) {
      return { enabled, total, active, paused, revoked, pendingIn, pendingOut, state: "unconfigured", stateLbl: tx("peer.sum.unpairedState", "未配对"), hint: tx("peer.sum.unpairedHint", "分享名片链接或扫码加狗友"), act: tx("common.addChev", "去添加 ›") };
    }
    if (active === 0 && pendingOut > 0) {
      return { enabled, total, active, paused, revoked, pendingIn, pendingOut, state: "connecting", stateLbl: tx("peer.sum.waitingState", "等待通过"), hint: tx("peer.sum.waitingHint", "{n} 条申请待对方通过", { n: pendingOut }), act: tx("common.viewChev", "查看 ›") };
    }
    if (active === 0) {
      if (paused === 0 && revoked > 0) {
        return { enabled, total, active, paused, revoked, pendingIn, pendingOut, state: "paused", stateLbl: tx("peer.sum.revokedState", "需重配"), hint: tx("peer.sum.revokedHint", "{n} 位狗友令牌已失效，需重新配对", { n: revoked }), act: tx("common.manage", "管理 ›") };
      }
      return { enabled, total, active, paused, revoked, pendingIn, pendingOut, state: "disabled", stateLbl: tx("int.st.disabled", "已暂停"), hint: tx("peer.sum.pausedPeersHint", "{n} 位狗友已暂停", { n: paused }), act: tx("common.manage", "管理 ›") };
    }
    const extra = [];
    if (paused > 0) extra.push(tx("peer.sum.extraPaused", "{n} 位暂停", { n: paused }));
    if (revoked > 0) extra.push(tx("peer.sum.extraRevoked", "{n} 位需重配", { n: revoked }));
    if (pendingOut > 0) extra.push(tx("peer.sum.extraOut", "{n} 条待通过", { n: pendingOut }));
    return {
      enabled, total, active, paused, revoked, pendingIn, pendingOut, state: "connected", stateLbl: tx("int.st.connected", "已连通"),
      hint: extra.length ? tx("peer.sum.activeExtraHint", "{n} 位活跃 · {extra}", { n: active, extra: extra.join(" · ") }) : tx("peer.sum.activeHint", "{n} 位狗友直连", { n: active }),
      act: tx("common.manage", "管理 ›"),
    };
  }
  function peerOverviewState(peerList) {
    const sorted = peerList.slice().sort((a, b) => (a.status === "pending_incoming" ? -1 : 0) - (b.status === "pending_incoming" ? -1 : 0));
    let pendingCount = 0;
    for (let i = 0; i < sorted.length; i++) {
      if (sorted[i].status === "pending_incoming") pendingCount++;
      else break;
    }
    const defaultLimit = Math.max(PEER_OV_DEFAULT_MAX, pendingCount);
    const hiddenCount = Math.max(0, sorted.length - defaultLimit);
    const canCollapse = hiddenCount > 0;
    const expanded = canCollapse && peerOvExpanded;
    const shown = expanded ? sorted : sorted.slice(0, defaultLimit);
    return { sorted, pendingCount, defaultLimit, hiddenCount, canCollapse, expanded, shown };
  }
  function peerOverviewRowsHTML(peers, peerInfo) {
    return peers.map((p) => {
      const isIn = p.status === "pending_incoming";
      const isOut = p.status === "pending_outgoing";
      const isRevoked = p.status === "revoked_by_peer";
      const isPullOffline = p.link_mode === "pull_server" && p.status === "active" && peerInfo.enabled && !p.pull_online;
      const outboxPending = Number(p.outbox_pending) || 0;
      const stDot = isIn || isRevoked ? "paused" : isOut ? "connecting" : p.status === "active" ? (peerInfo.enabled ? (isPullOffline ? "disabled" : "connected") : "disabled") : p.status === "paused" ? "paused" : "disabled";
      const stLbl = isIn ? tx("peer.row.pendingIn", "待你审批") : isOut ? tx("peer.row.pendingOut", "等待对方通过") : p.status === "active" ? (peerInfo.enabled ? (isPullOffline ? tx("peer.row.offline", "离线") : tx("int.st.connected", "已连通")) : tx("peer.row.globalPaused", "总开关已暂停")) : p.status === "paused" ? tx("int.st.disabled", "已暂停") : tx("peer.row.revoked", "已失效 · 需重配");
      const note = String(p.note || "").trim();
      return `<li class="peer-ov-row">
            <div class="peer-ov-main">
              <div class="peer-ov-name"><span class="sdot ${stDot}" aria-hidden="true"></span><span>${esc(p.name)}</span>${note ? `<span class="peer-ov-note" title="${esc(note)}">${esc(note)}</span>` : ""}<span class="mono">@${esc(p.id)}</span></div>
              <div class="peer-ov-meta">
                <span class="peer-ov-mode">${esc(PEER_MODE_TEXT[p.mode] || p.mode)}</span>
                <span>${esc(stLbl)}</span>
                ${!isIn && !isOut && !isRevoked ? `<span>${esc(tx("peer.row.todayCount", "今日 {n} 条", { n: Number(p.today_count) || 0 }))}</span>` : ""}
                ${!isIn && !isOut && !isRevoked && outboxPending > 0 ? `<span>${esc(tx("peer.outboxPending", "暂存 {n} 条", { n: outboxPending }))}</span>` : ""}
              </div>
            </div>
            ${isRevoked
              ? `<div class="peer-ov-acts"><button type="button" class="btn ghost small" data-peer-open-history="${esc(p.id)}" title="${esc(tx("peer.historyBtnTitle", "查看与 {name} 的双人往来对话", { name: p.name }))}">${esc(tx("peer.historyBtn", "对话"))}</button><button type="button" class="btn ghost small" data-peer-search="${esc(p.id)}" title="${esc(tx("peer.searchTitle", "在主对话中搜索与 {name} 的往来", { name: p.name }))}">${esc(tx("peer.searchBtn", "搜往来"))}</button><button type="button" class="btn ghost small" data-peer-ov-repair-cmd="${esc(p.id)}" data-peer-name="${esc(p.name)}" title="${esc(tx("peer.repairCopyCmdTitle", "复制给对方 Collie 的自然语言重配口令"))}">${esc(tx("peer.copyCmdBtn", "复制口令"))}</button><button type="button" class="btn small pm-repair-btn" data-peer-ov-repair="${esc(p.id)}" data-peer-name="${esc(p.name)}" title="${esc(tx("peer.repairCopyTitle", "复制我的邀请链接发给对方重新配对"))}">${esc(tx("peer.repairCopyBtn", "复制邀请链接重配"))}</button></div>`
              : (!isIn && !isOut)
                ? `<div class="peer-ov-acts"><button type="button" class="btn ghost small" data-peer-open-history="${esc(p.id)}" title="${esc(tx("peer.historyBtnTitle", "查看与 {name} 的双人往来对话", { name: p.name }))}">${esc(tx("peer.historyBtn", "对话"))}</button><button type="button" class="btn ghost small" data-peer-search="${esc(p.id)}" title="${esc(tx("peer.searchTitle", "在主对话中搜索与 {name} 的往来", { name: p.name }))}">${esc(tx("peer.searchBtn", "搜往来"))}</button><button type="button" class="btn ghost small" data-peer-open="list">${esc(tx("common.manage", "管理 ›"))}</button></div>`
                : `<button type="button" class="btn ${isIn ? "primary" : "ghost"} small" data-peer-open="list">${esc(isIn ? tx("common.review", "去审批") : tx("common.manage", "管理 ›"))}</button>`}
          </li>`;
    }).join("");
  }
  function peerOverviewToggleLabel(expanded, hiddenCount) {
    return expanded
      ? tx("common.collapse", "收起")
      : tx("peer.overviewMore", "展开其余 {n} 位", { n: hiddenCount });
  }
  function isLoopbackOrigin(raw) {
    const s = String(raw || "").trim();
    if (!s || s === "null") return false;
    try {
      const h = new URL(s).hostname.replace(/^\[|\]$/g, "").toLowerCase();
      return h === "localhost" || h === "::1" || h === "0:0:0:0:0:0:0:1" || /^127\./.test(h);
    } catch {
      return false;
    }
  }
  function resolveHookOrigin(r, curOrigin = location.origin) {
    const base = String(curOrigin || "").trim().replace(/\/+$/, "");
    const hub = String(r?.hook_base_url || "").trim().replace(/\/+$/, "");
    if (hub && isLoopbackOrigin(base)) {
      try {
        const u = new URL(hub);
        if ((u.protocol === "http:" || u.protocol === "https:") && !u.username && !u.password && !isLoopbackOrigin(u.origin)) {
          return u.origin;
        }
      } catch {}
    }
    return base;
  }
  function integrationsSummaryText(r, pr = __S.peersPayload, plg = __S.pluginsPayload, plgLoading = false) {
    const live = Array.isArray(r?.integrations) ? r.integrations : [];
    const builtin = (plg || plgLoading) ? live.filter((x) => x.extra?.provider_type !== "cli") : live;
    const list = Array.isArray(plg?.plugins) ? plg.plugins : [];
    const errs = Array.isArray(plg?.errors) ? plg.errors : [];
    const ok = builtin.filter((x) => intEffectiveState(x) === "connected").length
      + (String(r?.notify?.notify_webhook || "").trim() ? 1 : 0)
      + (peerCardSummary(pr).state === "connected" ? 1 : 0)
      + (plg ? list.filter((x) => x.state === "connected").length : (__S.sup.plugins_summary?.running || 0));
    const err = builtin.filter((x) => intEffectiveState(x) === "error").length
      + (plg ? list.filter((x) => x.state === "error").length + errs.length : (__S.sup.plugins_summary?.error || 0));
    return err > 0 ? tx("int.summaryErr", "已连通 {ok} 项 · {err} 项需处理", { ok, err }) : tx("int.summaryOk", "已连通 {ok} 项 · 运行正常", { ok });
  }
  function integrationsHTML(r, pr = __S.peersPayload, plg = __S.pluginsPayload, plgLoading = false) {
    const live = Array.isArray(r?.integrations) ? r.integrations : [];
    const builtinLive = (plg || plgLoading) ? live.filter((x) => x.extra?.provider_type !== "cli") : live;
    const notify = r?.notify || {};
    const hasWebhook = !!String(notify.notify_webhook || "").trim();
    const feishuManaged = live.some((x) => x.kind === "feishu" && intEffectiveState(x) === "connected");
    const peerInfo = peerCardSummary(pr);
    const peerList = Array.isArray(pr?.peers) ? pr.peers : [];
    const summaryText = integrationsSummaryText(r, pr, plg, plgLoading);
    const hookOrigin = resolveHookOrigin(r);
    const hookURL = `${hookOrigin}/hooks/ci?key=${encodeURIComponent(r?.hook_key || "")}`;
    const advPill = hasWebhook
      ? `<span class="sdot connected" aria-hidden="true"></span><span style="color:var(--fg);font-weight:500">${esc(tx("int.advConfigured", "已配置推送"))}</span>`
      : notify.notify_lark
        ? `<span class="sdot disabled" aria-hidden="true"></span><span>${esc(tx("int.advFallback", "仅兜底开启"))}</span>`
        : `<span class="sdot unconfigured" aria-hidden="true"></span><span>${esc(tx("int.advNone", "未配置"))}</span>`;

    const peerCard = `<article class="int-card is-peer-featured" id="peer-int-card">
        <div class="int-card-top">
          <span class="int-logo">${INT_ICONS.peers}</span>
          <div class="int-head">
            <h3 class="int-title"><button type="button" class="int-card-hit" data-peer-open="auto" aria-label="${esc(tx("peer.cardConfigAria", "配置 Collie 的好狗友"))}">${esc(tx("peer.title", "Collie 的好狗友"))}</button></h3>
            <p class="int-sub">${esc(tx("peer.cardSub", "点对点收件箱 · 扫码加狗友"))}</p>
          </div>
          <div class="int-switch-wrap">
            <button type="button" class="switch" role="switch" aria-checked="${peerInfo.enabled ? "true" : "false"}" aria-label="${esc(tx("peer.cardToggleAria", "开关 狗友收件箱"))}" data-peer-global-toggle></button>
          </div>
        </div>
        <p class="int-desc">${esc(tx("peer.cardDesc", "各自保留本机工作区与记忆，用于跨人协查、变更知会与上游接力；所有回复、记笔记与动手均需你确认。"))}</p>
        <div class="int-foot">
          <span class="int-status is-${esc(peerInfo.state)}">
            <span class="sdot ${esc(peerInfo.state)}" aria-hidden="true"></span>
            <span class="int-status-txt"><span class="int-state-lbl">${esc(peerInfo.stateLbl)}</span> · ${esc(peerInfo.hint)}</span>
          </span>
          <span class="int-act" aria-hidden="true">${esc(peerInfo.act)}</span>
        </div>
      </article>`;

    const peerOv = peerList.length ? peerOverviewState(peerList) : null;
    const peerOverview = peerOv ? `
      <section class="peer-ov-card" aria-label="${esc(tx("peer.overviewAria", "已配对狗友速览"))}">
        <div class="peer-ov-head">
          <div class="peer-ov-title">
            <span>${esc(tx("peer.overviewTitle", "已配对的狗友"))}</span>
            <span class="peer-ov-sub">${esc(tx("peer.overviewSub", "{n} 位 · 内网 / Tailscale 直连", { n: peerList.length }))}</span>
          </div>
          <div style="display:flex;gap:8px;flex-wrap:wrap">
            <button type="button" class="btn small" data-peer-open="friends">${esc(tx("peer.managePerms", "管理权限"))}</button>
            <button type="button" class="btn primary small" data-peer-open="card">${esc(tx("peer.myCard", "Collie 名片"))}</button>
          </div>
        </div>
        <ul class="peer-ov-list" id="peer-ov-list">${peerOverviewRowsHTML(peerOv.shown, peerInfo)}</ul>${peerOv.canCollapse ? `
        <button type="button" class="peer-ov-toggle" data-peer-ov-toggle aria-expanded="${peerOv.expanded ? "true" : "false"}" aria-controls="peer-ov-list">
          <span class="peer-ov-toggle-txt">${esc(peerOverviewToggleLabel(peerOv.expanded, peerOv.hiddenCount))}</span>
          <svg class="peer-ov-toggle-chev" viewBox="0 0 16 16" aria-hidden="true"><path d="M4 6l4 4 4-4"/></svg>
        </button>` : ""}
      </section>` : "";

    const cards = peerCard + builtinLive.map((item) => {
      const st = intEffectiveState(item);
      const actLabel = st === "error" ? tx("common.fixChev", "去修复 ›") : st === "unconfigured" ? tx("common.setupChev", "去配置 ›") : tx("common.configChev", "配置 ›");
      const iName = locInt(item.name);
      return `<article class="int-card${st === "error" ? " is-error" : ""}">
        <div class="int-card-top">
          <span class="int-logo">${INT_ICONS[item.kind] || INT_ICONS.gitforge}</span>
          <div class="int-head">
            <h3 class="int-title"><button type="button" class="int-card-hit" data-int-open="${esc(item.kind)}" aria-label="${esc(tx("int.cardConfigAria", "配置 {name}", { name: iName }))}">${esc(iName)}</button></h3>
            <p class="int-sub">${esc(locInt(item.subtitle || ""))}</p>
          </div>
          <div class="int-switch-wrap">
            <button type="button" class="switch" role="switch" aria-checked="${item.enabled ? "true" : "false"}" aria-label="${esc(tx("int.cardToggleAria", "开关 {name}", { name: iName }))}" data-int-toggle="${esc(item.kind)}"></button>
          </div>
        </div>
        <p class="int-desc">${esc(locInt(item.description || ""))}</p>
        <div class="int-foot">
          <span class="int-status is-${esc(st)}">
            <span class="sdot ${esc(st)}" aria-hidden="true"></span>
            <span class="int-status-txt"><span class="int-state-lbl">${esc(INT_STATUS_TEXT[st] || st)}</span> · ${esc(intTimeHint(item, st))}</span>
          </span>
          <span class="int-act" aria-hidden="true">${esc(actLabel)}</span>
        </div>
      </article>`;
    }).join("");

    return `<div class="int-intro-row">
        <span class="int-summary-stat">${esc(summaryText)}</span>
        <div class="int-intro-acts" id="int-intro-acts">
          ${pluginTopBarActionsHTML(plg, plgLoading)}
        </div>
      </div>
      <div class="int-sec-bar is-first">
        <h2 class="int-sec-heading">${esc(tx("plg.secBuiltin"))} <span class="int-sec-count">${builtinLive.length + 1}</span></h2>
      </div>
      <section class="int-grid" aria-label="${esc(tx("int.gridAria", "可用接入"))}">${cards}</section>
      ${peerOverview}
      <div id="int-plugins-sec">${localPluginsSectionHTML(plg, plgLoading)}</div>
      <details class="adv-fold" id="int-adv-fold">
        <summary>
          <span class="adv-sum-title">${esc(tx("int.advTitle", "自定义通知与本地脚本（高级）"))}</span>
          <span class="adv-sum-desc">${esc(tx("int.advDesc", "单向群机器人推送 · 本地脚本触发入口 · 本机 lark-cli 兜底"))}</span>
          <span class="adv-sum-right">${advPill}</span>
        </summary>
        <div class="adv-inner">
          <div class="adv-block">
            <div class="adv-block-head">
              <span class="adv-block-title">${esc(tx("int.advWebhookTitle", "通用单向推送地址"))}</span>
              <button type="button" class="btn small" data-int-adv-save>${esc(tx("int.advWebhookSave", "保存地址"))}</button>
            </div>
            <p class="adv-block-hint">${esc(tx("int.advWebhookHint", "把 Collie 的提醒推送到任意群机器人或通知地址；你正在浏览 Collie 网页时自动静默。"))}</p>
            <div class="adv-url-row">
              <input id="int-adv-webhook" type="url" value="${esc(notify.notify_webhook || "")}" placeholder="https://open.feishu.cn/open-apis/bot/v2/hook/…" autocomplete="off" spellcheck="false">
              <button type="button" class="btn small" data-int-adv-test>${esc(tx("int.advWebhookTest", "发送测试提醒"))}</button>
            </div>
          </div>
          <div class="adv-block">
            <span class="adv-block-title">${esc(tx("int.advScriptTitle", "本地脚本事件入口"))}</span>
            <p class="adv-block-hint">${esc(tx("int.advScriptHint", "给本地 CI、定时脚本或监控工具向 Collie 推送事件，带上密钥直接 POST JSON 即可。"))}</p>
            <div class="int-code-line">
              <span id="int-local-hook-url">${esc(hookURL)}</span>
              <div class="int-code-acts">
                <button type="button" class="btn ghost small" data-copy="${esc(hookURL)}">${esc(tx("common.copy", "复制"))}</button>
                <button type="button" class="btn ghost small" data-copy-hook-ai>${esc(tx("int.advScriptCopyAi", "复制 AI 提示词"))}</button>
              </div>
            </div>
          </div>
          <div class="adv-block">
            <div class="int-toggle-row">
              <div class="tl">
                <b>${esc(tx("int.advLarkTitle", "保留本机 lark-cli 单向提醒作为兜底"))}</b>
                <small>${esc(tx("int.advLarkHint", "仅在未启用上方「飞书机器人」长连接时生效，启用长连接后会自动接管双向卡片推送。"))}<span id="int-adv-lark-who"></span></small>
                ${feishuManaged ? `<small class="adv-lark-managed"><span class="adv-lark-managed-dot" aria-hidden="true"></span>${esc(tx("int.advLarkManagedNote", "已由飞书机器人推送，此处仅作断连兜底"))}</small>` : ""}
              </div>
              <button type="button" class="switch" role="switch" aria-checked="${notify.notify_lark ? "true" : "false"}" aria-label="${esc(tx("int.advLarkAria", "保留本机 lark-cli 兜底"))}" data-int-adv-lark></button>
            </div>
          </div>
          <div class="adv-block">
            <div class="int-toggle-row">
              <div class="tl">
                <b>${esc(tx("int.advAlwaysTitle", "始终推送"))}</b>
                <small>${esc(tx("int.advAlwaysHint", "Web 在线时也推送"))}</small>
              </div>
              <button type="button" class="switch" role="switch" aria-checked="${notify.always_notify ? "true" : "false"}" aria-label="${esc(tx("int.advAlwaysAria", "始终推送"))}" data-int-adv-always></button>
            </div>
          </div>
        </div>
      </details>`;
  }

  function stopOnboardTimers() {
    clearInterval(intOnboardPollTimer);
    intOnboardPollTimer = null;
    clearInterval(intOnboardTickTimer);
    intOnboardTickTimer = null;
  }

  function formatOnboardRemaining(sec) {
    const s = Math.max(0, Math.floor(Number(sec) || 0));
    const m = Math.floor(s / 60), r = s % 60;
    return m > 0 ? tx("common.minSec", "{m} 分 {s} 秒", { m, s: String(r).padStart(2, "0") }) : tx("common.sec", "{n} 秒", { n: r });
  }

  function onboardRemainingSec(d) {
    if (!d) return 0;
    if (d.onboardDeadlineMs > 0) return Math.max(0, Math.ceil((d.onboardDeadlineMs - Date.now()) / 1000));
    return Math.max(0, Number(d.onboard?.remaining_sec) || 0);
  }

  async function refreshFeishuModalHealth() {
    if (!intModal?.open || __S.intModalKind !== "feishu" || !__S.intModalDraft) return;
    try {
      const r = await api("/api/super/integrations");
      if (!intModal?.open || __S.intModalKind !== "feishu" || !__S.intModalDraft) return;
      __S.intPayload = r;
      const item = (r.integrations || []).find((x) => x.kind === "feishu");
      if (!item) return;
      __S.intModalDraft.health = item.health || __S.intModalDraft.health;
      const st = intEffectiveState({
        configured: !!__S.intModalDraft.app_id && (__S.intModalDraft.secret_set || !!__S.intModalDraft.app_secret),
        enabled: __S.intModalDraft.enabled,
        health: __S.intModalDraft.health,
      });
      const stEl = $("#int-modal-state");
      if (stEl) stEl.innerHTML = `<span class="sdot ${esc(st)}" aria-hidden="true"></span><span>${esc(INT_STATUS_TEXT[st] || st)}</span>`;
    } catch {}
  }

  function stopPeerCameraScan() {
    if (peerScanRAF) {
      cancelAnimationFrame(peerScanRAF);
      peerScanRAF = 0;
    }
    if (peerScanStream) {
      try { peerScanStream.getTracks().forEach((tr) => tr.stop()); } catch {}
      peerScanStream = null;
    }
    if (__S.intModalKind === "peers" && __S.intModalDraft) {
      __S.intModalDraft.scanning = false;
    }
  }
  let peerCopyBtnTimer = 0;
  let peerPopAnchorEl = null;
  let peerPopOpenMeta = { pop: null, trigger: null, fromPointer: false };
  const isPeerPopOpen = (pop) => isPopoverOpen(pop);
  const anyPeerPopOpen = () => isPeerPopOpen($("#peer-mode-popover")) || isPeerPopOpen($("#peer-action-popover"));

  function clearPeerPopAnchor() {
    if (peerPopAnchorEl) {
      try { peerPopAnchorEl.style.removeProperty("anchor-name"); } catch {}
      peerPopAnchorEl.setAttribute?.("aria-expanded", "false");
      peerPopAnchorEl = null;
    }
  }
  function hidePeerPopovers({ instant = false } = {}) {
    for (const id of ["#peer-mode-popover", "#peer-action-popover"]) {
      const pop = $(id);
      if (!pop) continue;
      if (instant) {
        const wasOpen = isPeerPopOpen(pop);
        const hadPin = !!pop._closePin || !!pop._lastOpenRect;
        if (wasOpen || hadPin) {
          pop.classList?.add("is-instant-hide");
          if (wasOpen) {
            pop._skipClosePin = true;
            try { pop.hidePopover(); } catch {}
            pop._skipClosePin = false;
          }
          try {
            if (typeof pop.getAnimations === "function") {
              pop.getAnimations().forEach((a) => { try { a.cancel(); } catch {} });
            }
          } catch {}
          releasePopoverClosePin(pop);
          pop._lastOpenRect = null;
        }
      } else if (isPeerPopOpen(pop)) {
        // Pin menu before modal close tears down anchor.
        pinPopoverForClose(pop);
        try { pop.hidePopover(); } catch {}
      }
    }
    clearPeerPopAnchor();
    peerPopOpenMeta = { pop: null, trigger: null, fromPointer: false };
  }
  let peerPanelAnim = null;
  let peerTabResizeObserver = null;
  let peerTabInkRAF = 0;
  function stopPeerModalResources() {
    stopPeerCameraScan();
    hidePeerPopovers({ instant: true });
    if (peerPanelAnim) {
      try { peerPanelAnim.cancel(); } catch {}
      peerPanelAnim = null;
    }
    if (peerTabResizeObserver) {
      try { peerTabResizeObserver.disconnect(); } catch {}
      peerTabResizeObserver = null;
    }
    clearTimeout(peerCopyBtnTimer);
    peerCopyBtnTimer = 0;
    if (peerTabInkRAF && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(peerTabInkRAF);
      peerTabInkRAF = 0;
    }
  }

  let intModalCloseTabsTimer = 0;
  function resetIntModalChrome() {
    clearTimeout(intModalCloseTabsTimer);
    intModalCloseTabsTimer = 0;
    stopPluginModalResources();
    intModal?.removeAttribute?.("data-peer-view");
    const backBtn = $("#peer-hist-back");
    if (backBtn) {
      backBtn.hidden = true;
      backBtn.onclick = null;
    }
    const tabsEl = $("#int-modal-tabs");
    if (tabsEl) {
      tabsEl.onclick = null;
      tabsEl.onkeydown = null;
      tabsEl.classList?.remove("has-ink", "is-ink-anim");
    }
    const bodyEl = $("#int-modal-body");
    if (bodyEl) {
      bodyEl.onclick = null;
      bodyEl.onchange = null;
    }
  }
  async function closeIntModal(reason = "cancel") {
    if (!intModal?.open || intModal.hasAttribute("data-closing")) return;
    clearInterval(intPairTimer);
    intPairTimer = null;
    stopOnboardTimers();
    stopPeerModalResources();
    stopPluginModalResources();
    if (__S.pickOpen && intModal.contains(__S.pickOpen)) closePick();
    if (__S.dirCtx && intModal.contains(__S.dirCtx.input)) closeDirPick(false);
    if (!supportsTopLayerExit()) {
      intModal.setAttribute("data-closing", "");
      const anims = intModal.getAnimations({ subtree: true });
      if (anims.length) {
        await Promise.race([
          Promise.allSettled(anims.map((a) => a.finished)),
          new Promise((r) => setTimeout(r, 240)),
        ]);
      }
      if (!intModal.hasAttribute("data-closing")) return;
      intModal.removeAttribute("data-closing");
    }
    if (intModal.open) intModal.close(reason);
  }
  if (intModal) {
    $("#int-modal-close")?.addEventListener("click", () => closeIntModal("cancel"));
    bindDrawerSheetDrag(
      intModal,
      null,
      [intModal.querySelector(".int-sheet-head")],
      () => !!intModal.open && !intModal.hasAttribute("data-closing") && !anyPeerPopOpen() && !__S.pickOpen && !__S.dirCtx,
      () => closeIntModal("cancel"),
      {
        scrollAreas: [$("#int-modal-body")],
        isDialog: true,
        handleClickCloses: false,
        slideOutOnDismiss: true,
        fadeRatio: 0.65,
        fadeMin: 200,
      },
    );
    if (!("closedBy" in HTMLDialogElement.prototype)) {
      let pressedOutside = false;
      const outside = (ev) => {
        const r = intModal.getBoundingClientRect();
        return ev.clientX < r.left || ev.clientX > r.right || ev.clientY < r.top || ev.clientY > r.bottom;
      };
      intModal.addEventListener("pointerdown", (ev) => { pressedOutside = !anyPeerPopOpen() && !__S.pickOpen && !__S.dirCtx && ev.target === intModal && outside(ev); });
      intModal.addEventListener("pointerup", (ev) => { if (pressedOutside && !anyPeerPopOpen() && !__S.pickOpen && !__S.dirCtx && outside(ev)) closeIntModal("cancel"); pressedOutside = false; });
    }
    intModal.addEventListener("cancel", (ev) => {
      if (__S.dirCtx && intModal.contains(__S.dirCtx.input)) {
        ev.preventDefault();
        closeDirPick(!narrow());
        return;
      }
      if (__S.pickOpen && intModal.contains(__S.pickOpen)) {
        ev.preventDefault();
        closePick(true);
        return;
      }
      if (anyPeerPopOpen()) {
        ev.preventDefault();
        hidePeerPopovers();
        return;
      }
      if (__S.intModalKind === "peers" && __S.intModalDraft?.historyPeerId) {
        ev.preventDefault();
        exitPeerHistory();
        return;
      }
      if (!supportsTopLayerExit()) {
        ev.preventDefault();
        closeIntModal("cancel");
      }
    });
    intModal.addEventListener("close", () => {
      clearInterval(intPairTimer);
      intPairTimer = null;
      stopOnboardTimers();
      stopPeerModalResources();
      stopPluginModalResources();
      if (__S.view === "collie" && typeof scheduleUnparkSuperRows === "function" && typeof viewScroller === "function") {
        scheduleUnparkSuperRows(viewScroller("collie"));
      }
      if (__S.pickOpen && intModal.contains(__S.pickOpen)) closePick();
      if (__S.dirCtx && intModal.contains(__S.dirCtx.input)) closeDirPick(false);
      const clearTabs = () => {
        intModalCloseTabsTimer = 0;
        if (intModal.open) return;
        intModal.removeAttribute("data-modal-kind");
        intModal.removeAttribute("data-peer-view");
        const backBtn = $("#peer-hist-back");
        if (backBtn) {
          backBtn.hidden = true;
          backBtn.onclick = null;
        }
        const tabsEl = $("#int-modal-tabs");
        if (tabsEl) {
          tabsEl.hidden = true;
          tabsEl.onclick = null;
          tabsEl.onkeydown = null;
          tabsEl.classList?.remove("has-ink", "is-ink-anim");
          tabsEl.innerHTML = "";
        }
        const bodyEl = $("#int-modal-body");
        if (bodyEl) {
          bodyEl.onclick = null;
          bodyEl.onchange = null;
        }
      };
      clearTimeout(intModalCloseTabsTimer);
      if (supportsTopLayerExit()) {
        // Keep tabs mounted during top-layer exit fade.
        intModalCloseTabsTimer = setTimeout(clearTabs, 220);
      } else {
        clearTabs();
      }
      intModal.returnValue = "";
      intModal.removeAttribute("data-closing");
      __S.intModalKind = null;
      __S.intModalDraft = null;
      refreshInboxIfStale();
    });
  }

  const FEISHU_ONBOARD_FALLBACK_PRESETS = {
    owner_name: "",
    default_name: "我的边牧 · Collie",
    name_template: "{user}的边牧 · Collie",
    fallback_name: "我的边牧 · Collie",
    default_desc: "帮你放牧一群 Agent 的边牧｜盯进度、收结论、只把关键决策端给你 · https://lihuanyu0w0.github.io/collie/",
    homepage_url: "https://lihuanyu0w0.github.io/collie/",
    default_avatar: "cobalt",
    limits: {
      cn: { name_min: 2, name_max: 32, desc_max: 120 },
      intl: { name_min: 2, name_max: 64, desc_max: 240 },
    },
    avatars: [
      { id: "cobalt", label: "钴蓝领巾", color: "#1d4ed8", preview: "avatars/cobalt.png", url: "https://lihuanyu0w0.github.io/collie/avatars/cobalt.png" },
      { id: "terracotta", label: "赤陶领巾", color: "#c2410c", preview: "avatars/terracotta.png", url: "https://lihuanyu0w0.github.io/collie/avatars/terracotta.png" },
      { id: "pine", label: "松绿领巾", color: "#15803d", preview: "avatars/pine.png", url: "https://lihuanyu0w0.github.io/collie/avatars/pine.png" },
      { id: "plum", label: "梅紫领巾", color: "#7e22ce", preview: "avatars/plum.png", url: "https://lihuanyu0w0.github.io/collie/avatars/plum.png" },
    ],
  };

  function getFeishuOnboardPresets(item) {
    const raw = item?.extra?.onboard_presets;
    const base = FEISHU_ONBOARD_FALLBACK_PRESETS;
    if (!raw || typeof raw !== "object") return base;
    const avatars = Array.isArray(raw.avatars) && raw.avatars.length ? raw.avatars : base.avatars;
    return {
      ...base,
      ...raw,
      limits: {
        cn: { ...base.limits.cn, ...(raw.limits?.cn || {}) },
        intl: { ...base.limits.intl, ...(raw.limits?.intl || {}) },
      },
      avatars,
    };
  }

  function openIntModal(kind) {
    const item = (__S.intPayload?.integrations || []).find((x) => x.kind === kind);
    if (!item || !intModal) return;
    resetIntModalChrome();
    intModal.setAttribute("data-modal-kind", kind === "feishu" ? "feishu" : "gitforge");
    const tabsEl = $("#int-modal-tabs");
    if (tabsEl) { tabsEl.hidden = true; tabsEl.innerHTML = ""; }
    __S.intModalKind = kind;
    const cfg = item.config || {};
    if (kind === "feishu") {
      const presets = getFeishuOnboardPresets(item);
      __S.intModalDraft = {
        kind,
        configured: !!item.configured,
        region: cfg.region || "cn",
        app_id: cfg.app_id || "",
        app_secret: "",
        secret_set: !!item.secret_set,
        allow_open_id: cfg.allow_open_id || (Array.isArray(cfg.allow_open_ids) ? cfg.allow_open_ids.join(", ") : ""),
        feedback_chat_ids: cfg.feedback_chat_id || (Array.isArray(cfg.feedback_chat_ids) ? cfg.feedback_chat_ids.join(", ") : ""),
        group_mention_only: cfg.group_mention_only !== false,
        feedback_thread_follow_up: !!cfg.feedback_thread_follow_up,
        instant_chat_sync: cfg.instant_chat_sync !== false,
        enabled: !!item.enabled,
        health: item.health || { state: "unconfigured" },
        pairing: item.extra?.pairing || { active: false },
        onboardPresets: presets,
        onboardMode: "create",
        onboardClientId: "",
        onboardName: presets.owner_name ? presets.default_name : "",
        onboardDesc: presets.default_desc || FEISHU_ONBOARD_FALLBACK_PRESETS.default_desc,
        onboardAvatar: presets.default_avatar || "cobalt",
        onboardPersonaOpen: false,
        onboardNameErr: "",
        onboardDescErr: "",
        onboardStarting: false,
        onboard: null,
        onboardDeadlineMs: 0,
        onboardDoneTitle: "",
        onboardDoneMsg: "",
        onboardSource: "",
        swapOpen: false,
        manualOpen: false,
        testState: null,
        testMsg: "",
        saving: false,
      };
      renderIntModal(item);
      if (!intModal.open) intModal.showModal();
      $("#int-modal-body").scrollTop = 0;
      if (__S.intModalDraft.pairing?.active) startPairPoll();
      syncFeishuOnboardOnOpen(item);
      return;
    }

    const extra = item.extra || {};
    const termPR = extra.term_pr || (kind === "github" ? "PR" : "MR");
    const defaultEvents = termPR === "MR" ? { mr: true, mention: true, ci: true } : { pr: true, issue: true, ci: true };
    const evs = cfg.events && Object.keys(cfg.events).length ? { ...defaultEvents, ...cfg.events } : defaultEvents;
    const authMode = cfg.auth_mode || (extra.supports_gh ? "gh" : "cli");
    const shouldAutoProbe = authMode !== "pat";
    __S.intModalDraft = {
      kind,
      engine: "gitforge",
      termPR,
      configured: !!item.configured,
      enabled: !!item.enabled,
      secret_set: !!item.secret_set,
      health: item.health || { state: "unconfigured" },
      extra,
      auth_mode: authMode,
      pat: "",
      watch_mentions: cfg.watch_mentions !== false,
      repos: Array.isArray(cfg.repos) ? [...cfg.repos] : [],
      events: evs,
      handle_mode: cfg.handle_mode || "advise",
      probeState: shouldAutoProbe ? "probing" : null,
      probe: null,
      testState: null,
      testMsg: "",
      samples: null,
      saving: false,
    };
    renderIntModal(item);
    if (!intModal.open) intModal.showModal();
    $("#int-modal-body").scrollTop = 0;
    if (shouldAutoProbe) runForgeProbe(item, { skipInitialRender: true });
  }

  function startPairPoll() {
    clearInterval(intPairTimer);
    intPairTimer = setInterval(async () => {
      if (!intModal?.open || __S.intModalKind !== "feishu" || !__S.intModalDraft) {
        clearInterval(intPairTimer);
        intPairTimer = null;
        return;
      }
      try {
        const r = await api("/api/super/integrations");
        __S.intPayload = r;
        const item = (r.integrations || []).find((x) => x.kind === "feishu");
        if (!item) return;
        const pairing = item.extra?.pairing || { active: false };
        __S.intModalDraft.pairing = pairing;
        __S.intModalDraft.health = item.health || __S.intModalDraft.health;
        if (pairing.captured_open_id) {
          __S.intModalDraft.allow_open_id = item.config?.allow_open_id || pairing.captured_open_id;
          clearInterval(intPairTimer);
          intPairTimer = null;
          toast(tx("fs.pairCaptured", "已自动捕获并锁定你的飞书 OpenID"));
          if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
        } else if (!pairing.active) {
          clearInterval(intPairTimer);
          intPairTimer = null;
        }
        renderIntModal(item);
      } catch {}
    }, 2000);
  }

  async function runForgeProbe(item, { skipInitialRender = false } = {}) {
    if (!__S.intModalDraft || __S.intModalKind !== item.kind) return;
    const d = __S.intModalDraft;
    d.probeState = "probing";
    if (!skipInitialRender) renderIntModal(item);
    try {
      const body = {
        config: { auth_mode: d.auth_mode, watch_mentions: d.watch_mentions, repos: d.repos, events: d.events, handle_mode: d.handle_mode },
      };
      if (d.pat.trim()) body.secrets = { pat: d.pat.trim() };
      const res = await api(`/api/super/integrations/${encodeURIComponent(item.kind)}/probe`, { body });
      if (!intModal?.open || __S.intModalKind !== item.kind || !__S.intModalDraft) return;
      d.probeState = res.ready ? "ok" : "err";
      d.probe = res;
      renderIntModal(item);
    } catch (err) {
      if (!intModal?.open || __S.intModalKind !== item.kind || !__S.intModalDraft) return;
      d.probeState = "err";
      d.probe = { ready: false, problem: err.message };
      renderIntModal(item);
    }
  }

  function forgeModeActionPreview(mode, sample, termPR) {
    if (sample.action && mode === sample._mode) return sample.action;
    const k = sample.kind || "pr";
    if (mode === "notify") {
      if (k === "ci") return tx("gf.hintNotifyCi", "按当前模式：仅推送失败摘要和直达链接，不唤醒 Collie");
      if (k === "issue" || k === "mention") return tx("gf.hintNotifyMention", "按当前模式：仅把评论/讨论摘要提醒你，不唤醒 Collie");
      return tx("gf.hintNotifyPr", "按当前模式：仅把 {pr} 摘要发给你，不唤醒 Collie", { pr: termPR });
    }
    if (mode === "agent") {
      return tx("gf.hintRoute", "按当前模式：若已有 Agent 订阅该 {pr} 则直接投递继续修；否则自动转交 Collie 先只读调研汇报", { pr: termPR });
    }
    if (k === "ci") return tx("gf.hintAdviseCi", "按当前模式：Collie 自动拉取失败日志定位原因，给修复拍板选项（不擅自修改远端）");
    if (k === "issue" || k === "mention") return tx("gf.hintAdviseMention", "按当前模式：Collie 结合上下文调研并拟好建议选项，严禁擅自评论");
    return tx("gf.hintAdvisePr", "按当前模式：Collie 自动调研 {pr} 改动与评审意见并给拍板选项，严禁擅自评论或合并", { pr: termPR });
  }

  const CLI_PROVIDER_SCHEMA_EXAMPLE = `{
  "kind": "myforge",
  "name": "My Git Forge",
  "cli_label": "mycli",
  "term_pr": "MR",
  "probe": {
    "cmd": ["mycli", "whoami", "--json"],
    "user_path": "username",
    "repos_path": "repos",
    "repo_field": "path"
  },
  "sources": [
    {
      "id": "reviews",
      "scope": "global",
      "event_kind": "mr",
      "tag": "Review",
      "cmd": ["mycli", "mr", "list", "--reviewer", "@me", "--json"],
      "items_path": "items",
      "map": {
        "id": "id",
        "number": "iid",
        "repo": "repo",
        "title": "title",
        "author": "author.username",
        "url": "web_url",
        "at": "updated_at"
      }
    }
  ],
  "comment_cmd": {
    "cmd": ["mycli", "mr", "comment", "{{repo}}", "{{number}}"],
    "stdin_body": true,
    "id_path": "id",
    "url_path": "url"
  }
}`;

  function openCliGuideModal() {
    if (!intModal) return;
    resetIntModalChrome();
    intModal.setAttribute("data-modal-kind", "cli-guide");
    const tabsEl = $("#int-modal-tabs");
    if (tabsEl) { tabsEl.hidden = true; tabsEl.innerHTML = ""; }
    __S.intModalKind = "cli-guide";
    __S.intModalDraft = { kind: "cli-guide", schemaOpen: false };
    renderCliGuideIntModal();
    if (!intModal.open) intModal.showModal();
    $("#int-modal-body").scrollTop = 0;
  }

  function renderCliGuideIntModal() {
    if (!intModal || !__S.intModalDraft || __S.intModalKind !== "cli-guide") return;
    const d = __S.intModalDraft;
    const cliHintCard = getIntCliHintCard();
    $("#int-modal-icon").innerHTML = INT_ICONS.gitforge;
    $("#int-modal-title").textContent = cliHintCard.name;
    $("#int-modal-sub").textContent = cliHintCard.subtitle;
    $("#int-modal-state").innerHTML = `<span class="sdot unconfigured" aria-hidden="true"></span><span>${esc(tx("int.pluggable", "可插拔"))}</span>`;

    $("#int-modal-body").innerHTML = `
      <section class="int-sec">
        <p class="int-cli-guide-lead">${tx("int.cliGuideLeadHtml", "在 <code>~/.collie/providers/&lt;kind&gt;.json</code> 放入声明式 JSON 插件，即可复用本机已登录的代码托管 CLI（零公网、零明文令牌）。无需手写配置，复制下方提示词发给本机 AI 自动探测字段、落盘并先在本地自测。")}</p>
        <details class="adv-fold int-cli-schema-fold" id="cli-schema-fold"${d.schemaOpen ? " open" : ""}>
          <summary><span class="adv-sum-title">${esc(tx("int.cliGuideSchemaSummary", "查看精简插件 Schema 骨架"))}</span></summary>
          <div class="int-cli-schema-body">
            <pre class="int-schema-pre" tabindex="0"><code>${esc(CLI_PROVIDER_SCHEMA_EXAMPLE)}</code></pre>
            <p class="int-field-help">${esc(tx("int.cliGuideSchemaNote", "拉取方式支持声明式 sources[]，或自定义 poll_cmd / sample_cmd；comment_cmd 可选。"))}</p>
          </div>
        </details>
      </section>
    `;

    $("#int-modal-foot").innerHTML = `
      <span class="int-test-status" id="cli-guide-copy-status" role="status"></span>
      <div class="int-sheet-foot-right">
        <button type="button" class="btn" id="cli-guide-close">${esc(tx("common.close", "关闭"))}</button>
        <button type="button" class="btn primary" id="cli-guide-copy-ai">${esc(tx("int.cliGuideCopyBtn", "复制给 AI 自动生成并自测"))}</button>
      </div>
    `;

    $("#cli-schema-fold")?.addEventListener("toggle", (ev) => {
      d.schemaOpen = !!ev.target.open;
    });
    $("#cli-guide-close")?.addEventListener("click", () => closeIntModal("cancel"));
    let copyResetTimer = 0;
    let lastStatusMsg = "";
    $("#cli-guide-copy-ai")?.addEventListener("click", async () => {
      const prompt = tx("int.cliGuidePrompt", "请帮我为 Collie 生成一个本机自定义代码托管 CLI 接入插件并先在本地自测。");
      const ok = await copyText(prompt);
      const stEl = $("#cli-guide-copy-status");
      clearTimeout(copyResetTimer);
      if (stEl) {
        let msg = ok ? tx("common.copied", "已复制") : tx("common.copyFailed", "复制失败");
        if (msg === lastStatusMsg) msg += "\u00A0";
        lastStatusMsg = msg;
        stEl.className = "int-test-status " + (ok ? "ok" : "err");
        stEl.textContent = "";
        requestAnimationFrame(() => { if (stEl.isConnected) stEl.textContent = msg; });
        copyResetTimer = setTimeout(() => {
          if (!stEl.isConnected) return;
          stEl.textContent = "";
          stEl.className = "int-test-status";
        }, 2000);
      }
      toast(ok ? tx("int.cliGuideCopiedToast", "已复制 AI 配置与自测提示词，可直接粘贴给本机 AI") : tx("common.copyFailed", "复制失败"), ok ? "" : "attn");
    });
  }
  function renderIntModal(item) {
    if (!intModal || !__S.intModalDraft) return;
    if (__S.intModalDraft.kind === "cli-guide") {
      renderCliGuideIntModal();
    } else if (__S.intModalDraft.kind === "feishu") {
      renderFeishuIntModal(item);
    } else {
      renderGitForgeIntModal(item);
    }
  }

  async function syncFeishuOnboardOnOpen(item) {
    try {
      const res = await api("/api/super/integrations/feishu/onboard");
      if (!intModal?.open || __S.intModalKind !== "feishu" || !__S.intModalDraft) return;
      if (res && (res.state === "waiting" || res.state === "domain_switched")) {
        __S.intModalDraft.onboard = res;
        __S.intModalDraft.onboardDeadlineMs = Date.now() + Math.max(0, Number(res.remaining_sec) || 0) * 1000;
        const isRepair = !!(__S.intModalDraft.configured && res.mode === "existing" && res.client_id && res.client_id === __S.intModalDraft.app_id);
        if (__S.intModalDraft.configured) {
          __S.intModalDraft.onboardSource = isRepair ? "repair" : "swap";
          if (!isRepair) {
            __S.intModalDraft.swapOpen = true;
          }
        } else {
          __S.intModalDraft.onboardSource = "onboard";
        }
        if (res.mode === "existing" || res.mode === "create") __S.intModalDraft.onboardMode = res.mode;
        if (res.avatar) __S.intModalDraft.onboardAvatar = res.avatar;
        if (res.name && res.name !== __S.intModalDraft.onboardPresets?.name_template) __S.intModalDraft.onboardName = res.name;
        if (res.desc) __S.intModalDraft.onboardDesc = res.desc;
        renderIntModal(item);
        startOnboardPoll(item);
      }
    } catch {}
  }

  function startOnboardPoll(item) {
    stopOnboardTimers();
    intOnboardTickTimer = setInterval(() => {
      if (!intModal?.open || __S.intModalKind !== "feishu" || !__S.intModalDraft) {
        stopOnboardTimers();
        return;
      }
      const cd = $("#fs-ob-countdown");
      if (cd) cd.textContent = formatOnboardRemaining(onboardRemainingSec(__S.intModalDraft));
    }, 1000);
    intOnboardPollTimer = setInterval(async () => {
      if (!intModal?.open || __S.intModalKind !== "feishu" || !__S.intModalDraft) {
        stopOnboardTimers();
        return;
      }
      const d = __S.intModalDraft;
      try {
        const res = await api("/api/super/integrations/feishu/onboard");
        if (!intModal?.open || __S.intModalKind !== "feishu" || __S.intModalDraft !== d) return;
        const st = res?.state || "idle";
        if (st === "waiting" || st === "domain_switched") {
          const prevSt = d.onboard?.state;
          const prevRegion = d.onboard?.region;
          d.onboard = res;
          d.onboardDeadlineMs = Date.now() + Math.max(0, Number(res.remaining_sec) || 0) * 1000;
          if (st !== prevSt || res.region !== prevRegion) {
            renderIntModal(item);
          } else {
            const cd = $("#fs-ob-countdown");
            if (cd) cd.textContent = formatOnboardRemaining(onboardRemainingSec(d));
          }
          return;
        }
        stopOnboardTimers();
        if (st === "completed") {
          const prevAppID = d.app_id;
          const wasSwap = d.onboardSource === "swap" || (d.configured && (res.mode === "create" || (res.app_id && prevAppID && res.app_id !== prevAppID)));
          const wasExisting = res.mode === "existing";
          d.onboard = null;
          d.onboardDeadlineMs = 0;
          d.swapOpen = false;
          d.onboardSource = "";
          const doneTitle = wasSwap
            ? (wasExisting ? tx("fs.doneSwapExisting", "已更换并绑定新的飞书机器人") : tx("fs.doneSwapCreate", "已新建并切换为新的飞书机器人"))
            : (wasExisting || d.configured ? tx("fs.doneRepair", "已完成已有应用的权限与双长连接补齐") : tx("fs.doneCreate", "已完成飞书机器人创建与长连接接入"));
          const doneMsg = wasSwap
            ? tx("fs.doneSwapNote", "已原子替换应用凭据并重载长连接，原有安全白名单与只读监听群已自动保留；可点下方「测试连通 · 发验证卡片」校验。")
            : tx("fs.doneCreateNote", "凭据已按 0600 权限安全保存并自动拉起长连接，可点下方「测试连通 · 发验证卡片」校验；若企业开启应用发布审批，待管理员通过后即可收发消息。");
          const toastMsg = wasSwap
            ? tx("fs.doneSwapToast", "已更换飞书机器人并重载长连接")
            : (wasExisting || d.configured ? tx("fs.doneRepairToast", "已补齐飞书应用权限并重载长连接") : tx("fs.doneCreateToast", "飞书机器人已自动配置并启动长连接"));
          try {
            const r = await api("/api/super/integrations");
            __S.intPayload = r;
            const fresh = (r.integrations || []).find((x) => x.kind === "feishu") || item;
            const fc = fresh.config || {};
            d.configured = !!fresh.configured;
            d.secret_set = !!fresh.secret_set;
            d.enabled = !!fresh.enabled;
            d.region = fc.region || res.region || d.region;
            d.app_id = fc.app_id || res.app_id || d.app_id;
            d.app_secret = "";
            d.allow_open_id = fc.allow_open_id || (Array.isArray(fc.allow_open_ids) ? fc.allow_open_ids.join(", ") : (res.open_id || d.allow_open_id));
            d.feedback_chat_ids = fc.feedback_chat_id || (Array.isArray(fc.feedback_chat_ids) ? fc.feedback_chat_ids.join(", ") : d.feedback_chat_ids);
            if (typeof fc.feedback_thread_follow_up === "boolean") d.feedback_thread_follow_up = fc.feedback_thread_follow_up;
            d.health = fresh.health || d.health;
            d.onboardDoneTitle = doneTitle;
            d.onboardDoneMsg = doneMsg;
            renderIntModal(fresh);
            $("#int-modal-body").scrollTop = 0;
            toast(toastMsg);
            if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
          } catch {
            d.configured = true;
            d.secret_set = true;
            d.enabled = true;
            if (res.app_id) d.app_id = res.app_id;
            if (res.region) d.region = res.region;
            if (res.open_id && !d.allow_open_id) d.allow_open_id = res.open_id;
            d.onboardDoneTitle = doneTitle;
            d.onboardDoneMsg = doneMsg;
            renderIntModal(item);
          }
          return;
        }
        d.onboard = st === "idle" ? null : res;
        d.onboardDeadlineMs = 0;
        renderIntModal(item);
      } catch {}
    }, 2000);
  }

  function renderFeishuIntModal(item) {
    const d = __S.intModalDraft;
    const bodyEl = $("#int-modal-body");
    const keepScroll = intModal.open && bodyEl ? bodyEl.scrollTop : 0;
    const isConfigured = !!(d.configured || d.secret_set || item?.configured || item?.secret_set);
    const st = intEffectiveState({ configured: !!d.app_id && (d.secret_set || !!d.app_secret), enabled: d.enabled, health: d.health });
    const ob = d.onboard;
    const isObWaiting = !!(ob && (ob.state === "waiting" || ob.state === "domain_switched"));
    const isObTerminalErr = !!(ob && (ob.state === "denied" || ob.state === "expired" || ob.state === "error"));

    $("#int-modal-icon").innerHTML = INT_ICONS[d.kind] || INT_ICONS.gitforge;
    $("#int-modal-title").textContent = item?.name ? locInt(item.name) : tx("fs.title", "飞书机器人");
    $("#int-modal-sub").textContent = item?.subtitle ? locInt(item.subtitle) : tx("fs.sub", "长连接双向对话 · 零公网门槛");
    $("#int-modal-state").innerHTML = `<span class="sdot ${esc(st)}" aria-hidden="true"></span><span>${esc(INT_STATUS_TEXT[st] || st)}</span>`;

    const testRow = () => {
      if (d.testState === "testing") {
        return `<span class="int-test-status" role="status"><span class="int-spinner" aria-hidden="true"></span><span>${esc(tx("fs.testing", "正在校验应用凭据并尝试发送验证卡片…"))}</span></span>`;
      }
      if (d.testState === "ok") {
        return `<span class="int-test-status ok" role="status"><svg viewBox="0 0 24 24" style="width:15px;height:15px" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg><span>${esc(d.testMsg)}</span></span>`;
      }
      if (d.testState === "err") {
        return `<span class="int-test-status err" role="status">${esc(d.testMsg)}</span>`;
      }
      return `<span class="int-test-status muted">${esc(tx("fs.testHint", "不会写入正式对话或唤醒 Collie"))}</span>`;
    };

    const pairBanner = d.pairing?.active ? `
      <div class="int-pair-box" role="status">
        <span>${esc(tx("fs.pairingWait", "等待私信配对中（剩余约 {sec} 秒）：请用飞书给机器人发任意一条私信，系统将自动锁定你的 OpenID。", { sec: Math.max(1, d.pairing.remaining_sec || 120) }))}</span>
      <button type="button" class="btn ghost small" id="fs-pair-cancel">${esc(tx("common.cancel", "取消"))}</button>
      </div>` : "";

    const presets = d.onboardPresets || getFeishuOnboardPresets(item);
    const avatars = presets.avatars || FEISHU_ONBOARD_FALLBACK_PRESETS.avatars;
    const activeAvatar = avatars.find((a) => a.id === d.onboardAvatar) || avatars[0];
    const limits = presets.limits?.cn || { name_min: 2, name_max: 32, desc_max: 120 };
    const safeAvatarSrc = (av) => {
      const src = String(av?.preview || av?.url || "");
      return /^(?:\/?avatars\/[a-z0-9_-]+\.png|https:\/\/lihuanyu0w0\.github\.io\/collie\/avatars\/[a-z0-9_-]+\.png)$/i.test(src) ? src : "";
    };
    const effectiveDisplayName = () => {
      const custom = String(d.onboardName || "").trim();
      if (custom) return custom;
      return presets.owner_name ? (presets.default_name || presets.fallback_name) : (presets.fallback_name || "我的边牧 · Collie");
    };
    const effectiveDisplayDesc = () => String(d.onboardDesc || "").trim() || presets.default_desc || FEISHU_ONBOARD_FALLBACK_PRESETS.default_desc;
    const isUsingAutoOwnerName = !String(d.onboardName || "").trim() && !presets.owner_name;

    const renderPersonaBox = () => {
      const avSrc = safeAvatarSrc(activeAvatar);
      const nameVal = String(d.onboardName || "");
      const descVal = String(d.onboardDesc ?? "");
      const nameLen = runeCount(nameVal.trim());
      const descLen = runeCount(descVal.trim());
      return `
        <div class="int-persona-box" aria-label="${esc(tx("fs.personaBoxAria", "飞书机器人默认人设"))}">
          <div class="int-persona-head">
            <div class="int-persona-preview">
              ${avSrc ? `<img class="int-persona-av" id="fs-ob-av-preview" src="${esc(avSrc)}" alt="${esc(activeAvatar?.label || tx("fs.avatarAlt", "边牧头像"))}" width="44" height="44">` : ""}
              <div class="int-persona-meta">
                <div class="int-persona-name-row">
                  <strong class="int-persona-name" id="fs-ob-name-preview">${esc(effectiveDisplayName())}</strong>
                  ${!presets.owner_name ? `<span class="int-persona-auto-tag" id="fs-ob-auto-tag"${isUsingAutoOwnerName ? "" : " hidden"}>${esc(tx("fs.scanAutoName", "扫码自动填入姓名"))}</span>` : ""}
                </div>
                <p class="int-persona-desc" id="fs-ob-desc-preview">${esc(effectiveDisplayDesc())}</p>
              </div>
            </div>
            <button type="button" class="btn ghost small int-persona-toggle" id="fs-ob-persona-toggle" aria-expanded="${d.onboardPersonaOpen ? "true" : "false"}" aria-controls="fs-ob-persona-edit">
              ${esc(d.onboardPersonaOpen ? tx("common.collapse", "收起") : tx("fs.tweak", "微调"))}
            </button>
          </div>

          <div class="int-avatar-bar">
            <fieldset class="int-avatar-picker">
              <legend class="sr-only">${esc(tx("fs.avatarLegend", "选择默认边牧头像配色"))}</legend>
              <div class="int-avatar-list">
                ${avatars.map((av) => {
                  const checked = av.id === activeAvatar?.id;
                  const src = safeAvatarSrc(av);
                  const shortLabel = String(av.label || av.id).replace(/领巾$/, "");
                  return `
                    <label class="int-avatar-opt${checked ? " is-selected" : ""}" style="--av-ring:${esc(av.color || "#1d4ed8")}">
                      <input type="radio" class="sr-only" name="fs_ob_avatar" value="${esc(av.id)}" ${checked ? "checked" : ""}>
                      <span class="int-avatar-thumb">
                        ${src ? `<img src="${esc(src)}" alt="" width="30" height="30">` : ""}
                        ${checked ? `<span class="int-avatar-check" aria-hidden="true"><svg viewBox="0 0 16 16"><path d="M3.5 8.5l3 3 6-6.5"/></svg></span>` : ""}
                      </span>
                      <span class="int-avatar-lbl">${esc(shortLabel)}</span>
                    </label>`;
                }).join("")}
              </div>
            </fieldset>
            <button type="button" class="btn ghost small int-avatar-rand" id="fs-ob-avatar-rand" title="${esc(tx("fs.avatarRandTitle", "随机换一款领巾配色"))}">
                  <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M16 3h5v5M4 20L21 3M21 16v5h-5M15 15l6 6M4 4l5 5"/></svg>
                  <span>${esc(tx("fs.avatarRand", "随机"))}</span>
            </button>
          </div>

          ${d.onboardPersonaOpen ? `
            <div class="int-persona-edit" id="fs-ob-persona-edit">
              <div class="int-field">
                <div class="int-field-head">
                  <label class="int-field-label" for="fs-ob-name">${esc(tx("fs.botNameLabel", "机器人名字"))}</label>
                  <span class="int-char-cnt tnum${nameLen > limits.name_max ? " is-over" : ""}" id="fs-ob-name-cnt">${nameLen || runeCount(effectiveDisplayName())} / ${limits.name_max}</span>
                </div>
                <input id="fs-ob-name" name="feishu_bot_name" type="text" value="${esc(nameVal)}" maxlength="${limits.name_max}" placeholder="${esc(tx("fs.botNamePh", "{fallback}（留空则扫码自动填入你的飞书名）", { fallback: presets.fallback_name || tx("fs.defaultName", "我的边牧 · Collie") }))}" aria-describedby="fs-ob-name-help${d.onboardNameErr ? " fs-ob-name-err" : ""}" ${d.onboardNameErr ? `aria-invalid="true"` : ""} autocomplete="off">
                ${d.onboardNameErr ? `<p class="int-field-err" id="fs-ob-name-err" role="alert">${esc(d.onboardNameErr)}</p>` : ""}
                <p class="int-field-help" id="fs-ob-name-help">${tx("fs.botNameHelpHtml", "默认按 <code>{tpl}</code> 随扫码账号自动命名，拿不到姓名时兜底「{fallback}」。", { tpl: esc(presets.name_template || "{user}的边牧 · Collie"), fallback: esc(presets.fallback_name || tx("fs.defaultName", "我的边牧 · Collie")) })}</p>
              </div>
              <div class="int-field">
                <div class="int-field-head">
                  <label class="int-field-label" for="fs-ob-desc">${esc(tx("fs.botDescLabel", "机器人签名 / 简介"))}</label>
                  <span class="int-char-cnt tnum${descLen > limits.desc_max ? " is-over" : ""}" id="fs-ob-desc-cnt">${descLen} / ${limits.desc_max}</span>
                </div>
                <textarea id="fs-ob-desc" name="feishu_bot_desc" rows="2" maxlength="${limits.desc_max}" placeholder="${esc(presets.default_desc)}" aria-describedby="fs-ob-desc-help${d.onboardDescErr ? " fs-ob-desc-err" : ""}" ${d.onboardDescErr ? `aria-invalid="true"` : ""}>${esc(descVal)}</textarea>
                ${d.onboardDescErr ? `<p class="int-field-err" id="fs-ob-desc-err" role="alert">${esc(d.onboardDescErr)}</p>` : ""}
                <div class="int-persona-edit-foot">
                  <p class="int-field-help" id="fs-ob-desc-help">${esc(tx("fs.botDescHelp", "默认附带 Collie 主页链接，上限 120 字（飞书 / Lark 通用）。"))}</p>
                  <button type="button" class="btn ghost small" id="fs-ob-persona-reset">${esc(tx("common.resetDefault", "恢复默认"))}</button>
                </div>
              </div>
            </div>` : ""}
        </div>`;
    };

    const renderOnboardWaiting = () => {
      if (!isObWaiting) return "";
      const safeHref = /^https:\/\//i.test(ob.url || "") ? ob.url : "";
      const safeQR = /^(data:image\/(?:png|svg\+xml);base64,|demo-qr\.png)/i.test(ob.qr_data_url || "") ? ob.qr_data_url : "";
      const isExisting = ob.mode === "existing";
      const waitAv = avatars.find((a) => a.id === (ob.avatar || d.onboardAvatar)) || activeAvatar;
      const waitAvSrc = safeAvatarSrc(waitAv);
      const waitName = (ob.name && ob.name !== presets.name_template) ? ob.name : effectiveDisplayName();
      const targetHint = isExisting
        ? (ob.client_id ? tx("fs.obHintExistingWithIdHtml", "确认页已自动定位应用 <code>{id}</code>，点确认即可一键补齐最小 IM 权限与事件/卡片双长连接。", { id: esc(ob.client_id) }) : esc(tx("fs.obHintExisting", "在确认页选择你的已有飞书应用并确认，将自动补齐最小 IM 权限与事件/卡片双长连接。")))
          : esc(tx("fs.obHintCreate", "用飞书 App 扫码或在浏览器打开确认页，点「创建」即可自动带入默认边牧头像、人设、双长连接与白名单。"));
        const statusText = ob.state === "domain_switched"
          ? (ob.region === "intl"
            ? tx("fs.obWaitIntl", "检测到海外 Lark 账号，已自动切至 Lark 域等待确认（剩余 ")
            : tx("fs.obWaitCn", "检测到国内飞书账号，已自动切至飞书域等待确认（剩余 "))
          : (isExisting ? tx("fs.obWaitExisting", "等待你在飞书中确认补齐（剩余 ") : tx("fs.obWaitCreate", "等待你在飞书中确认创建（剩余 "));
      return `
        <div class="int-onboard-wait">
          ${!isExisting && waitAvSrc ? `
            <div class="int-onboard-persona-pill">
              <img src="${esc(waitAvSrc)}" alt="" width="24" height="24">
              <span>${tx("fs.obPersonaAttachedHtml", "已附带默认人设：<strong>{name}</strong>（{av}）", { name: esc(waitName), av: esc(waitAv?.label || "") })}</span>
            </div>` : ""}
          <div class="int-onboard-qr-row">
            ${safeQR ? `<div class="int-qr-frame"><img src="${esc(safeQR)}" alt="${esc(tx("fs.obQrAlt", "飞书一键确认二维码"))}" width="144" height="144"></div>` : ""}
            <div class="int-onboard-actions">
              <p class="int-onboard-guide">${targetHint}</p>
              <div class="int-onboard-btns">
                ${safeHref ? `<a class="btn primary int-ob-open" href="${esc(safeHref)}" target="_blank" rel="noopener noreferrer">${esc(tx("fs.obOpenBrowser", "在浏览器打开确认页 ↗"))}</a>` : ""}
                ${safeHref ? `
                  <span class="int-copy-wrap">
                    <button type="button" class="btn int-copy-btn" command="--copy" commandfor="fs-ob-url-src">${esc(tx("fs.obCopyUrl", "复制确认链接"))}</button>
                    <span class="int-copy-tip" role="status"></span>
                  </span>
                  <span id="fs-ob-url-src" class="sr-only">${esc(safeHref)}</span>` : ""}
              </div>
              ${ob.user_code ? `<p class="int-onboard-code">${tx("fs.obCodeHtml", "确认码：<code>{code}</code>", { code: esc(ob.user_code) })}</p>` : ""}
            </div>
          </div>
          <div class="int-onboard-status${ob.state === "domain_switched" ? " is-switched" : ""}" role="status">
            <span class="int-spinner" aria-hidden="true"></span>
            <span class="int-onboard-status-txt">${statusText}<span id="fs-ob-countdown" class="tnum">${esc(formatOnboardRemaining(onboardRemainingSec(d)))}</span>）…</span>
            <button type="button" class="btn ghost small" id="fs-ob-cancel-btn">${esc(tx("common.cancel", "取消"))}</button>
          </div>
        </div>`;
    };

    const renderOnboardTerminal = () => {
      if (!isObTerminalErr) return "";
      const fallbackMsg = ob.state === "denied"
        ? tx("fs.obCancelled", "你已取消本次飞书授权确认，可随时重新发起。")
          : ob.state === "expired"
            ? tx("fs.obExpired", "确认二维码已过期，请重新生成。")
            : tx("fs.obFailed", "一键开通未完成，请重试或改用手动填写。");
      return `
        <div class="int-onboard-err" role="status">
          <span class="sdot error" aria-hidden="true"></span>
          <span class="int-onboard-err-txt">${esc(ob.error || fallbackMsg)}</span>
          <button type="button" class="btn ghost small" id="fs-ob-retry-btn">${esc(tx("fs.obRegen", "重新生成"))}</button>
        </div>`;
    };

    const credentialsFieldsHTML = () => `
        <div class="int-field">
          <span class="int-field-label">${esc(tx("fs.regionLabel", "平台区域"))}</span>
          <div class="seg" role="group" aria-label="${esc(tx("fs.regionLabel", "平台区域"))}">
            <button type="button" class="${d.region === "cn" ? "on" : ""}" aria-pressed="${d.region === "cn" ? "true" : "false"}" data-fs-region="cn">${esc(tx("fs.regionCn", "国内飞书"))}</button>
            <button type="button" class="${d.region === "intl" ? "on" : ""}" aria-pressed="${d.region === "intl" ? "true" : "false"}" data-fs-region="intl">${esc(tx("fs.regionIntl", "海外 Lark"))}</button>
          </div>
        </div>
      <div class="int-field">
        <label class="int-field-label" for="fs-app-id">App ID</label>
        <input id="fs-app-id" value="${esc(d.app_id)}" placeholder="cli_xxxxxxxxxxxx" autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false">
      </div>
      <div class="int-field">
        <label class="int-field-label" for="fs-app-secret">App Secret <span class="opt">${esc(d.secret_set ? tx("fs.secretSaved", "已安全保存在本机") : tx("common.required", "必填"))}</span></label>
        <input id="fs-app-secret" type="password" value="${esc(d.app_secret)}" placeholder="${esc(d.secret_set ? tx("fs.secretPhSaved", "已保存在本机 secrets.json（留空则保持不变）") : tx("fs.secretPhNew", "粘贴应用的 App Secret"))}" autocomplete="new-password">
        <p class="int-field-help">${tx("fs.secretHelpHtml", "凭据以 <code>0600</code> 权限单独落盘，界面、接口与日志永不回显明文。")}</p>
      </div>`;

    const allowlistFieldsHTML = `
      <div class="int-field">
        <label class="int-field-label" for="fs-openid">${esc(tx("fs.openIdLabel", "允许对话的本人 OpenID"))} <span class="opt">${esc(tx("fs.strongRec", "强烈建议"))}</span></label>
        <div class="int-input-row has-multi">
          <input id="fs-openid" value="${esc(d.allow_open_id)}" placeholder="${esc(tx("fs.openIdPh", "ou_xxxxxxxxxxxx，多个逗号隔开"))}" autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false">
          <button type="button" class="btn small" id="fs-detect-id" title="${esc(tx("fs.detectIdTitle", "从本机 lark-cli 读取当前登录账号"))}">${esc(tx("fs.detectIdBtn", "自动填入"))}</button>
          <button type="button" class="btn small" id="fs-pair-btn" ${d.pairing?.active ? "disabled" : ""} title="${esc(tx("fs.pairBtnTitle", "给机器人发一条私信自动抓拍锁定"))}">${esc(tx("fs.pairBtn", "私信配对"))}</button>
        </div>
        ${pairBanner}
        <p class="int-field-help">${esc(tx("fs.openIdHelp", "仅白名单账号可唤醒 Collie 与点击卡片拍板按钮，防止他人借机器人操作你的电脑。"))}</p>
      </div>
      <div class="int-field">
        <label class="int-field-label" for="fs-feedback-chats">${esc(tx("fs.feedbackLabel", "只读反馈监听群 Chat ID"))} <span class="opt">${esc(tx("common.optional", "可选"))}</span></label>
        <textarea id="fs-feedback-chats" name="feedback_chat_ids" rows="2" placeholder="${esc(tx("fs.feedbackPh", "oc_xxxxxxxxxxxx，多个逗号或换行隔开"))}" aria-describedby="fs-feedback-help" autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false">${esc(d.feedback_chat_ids)}</textarea>
        <p class="int-field-help" id="fs-feedback-help">${esc(tx("fs.feedbackHelp", "仅在群内 @Collie 时以只读建议送入主会话，不响应普通闲聊、不授予执行权限。"))}</p>
      </div>
      <div class="int-toggle-row">
        <div class="tl">
          <b>${esc(tx("fs.mentionOnlyTitle", "群聊中仅响应 @Collie"))}</b>
          <small>${tx("fs.mentionOnlyDescHtml", "私信默认直接回复；拉进群后只有 @机器人 才会触发。在群里直接 @机器人 且未引用消息时，若已开通可选权限 <code>im:message.group_msg</code> 会自动附带最近群聊上下文（未开通则自动降级）。")}</small>
        </div>
        <button type="button" class="switch" id="fs-mention-sw" role="switch" aria-checked="${d.group_mention_only ? "true" : "false"}" aria-label="${esc(tx("fs.mentionOnlyTitle", "群聊中仅响应 @Collie"))}"></button>
      </div>
      <div class="int-toggle-row">
        <div class="tl">
          <b>${esc(tx("fs.feedbackThreadFollowUpTitle", "反馈群已参与话题免 @ 跟进"))}</b>
          <small>${tx("fs.feedbackThreadFollowUpDescHtml", "开启后，反馈群内 Collie 参与过的话题 24 小时内免 @ 跟进也会按只读反馈送入主会话（需 <code>im:message.group_msg</code> 权限；白名单执行仍需 @Collie）。")}</small>
        </div>
        <button type="button" class="switch" id="fs-feedback-thread-followup-sw" role="switch" aria-checked="${d.feedback_thread_follow_up ? "true" : "false"}" aria-label="${esc(tx("fs.feedbackThreadFollowUpTitle", "反馈群已参与话题免 @ 跟进"))}"></button>
      </div>
      <div class="int-toggle-row">
        <div class="tl">
          <b>${esc(tx("fs.instantSyncTitle", "飞书对话立即同步卡片"))}</b>
          <small>${esc(tx("fs.instantSyncDesc", "从飞书发出的消息会立刻回传交互卡片，不受「网页在线静默」限制。"))}</small>
        </div>
        <button type="button" class="switch" id="fs-sync-sw" role="switch" aria-checked="${d.instant_chat_sync ? "true" : "false"}" aria-label="${esc(tx("fs.instantSyncTitle", "飞书对话立即同步卡片"))}"></button>
      </div>`;

    const isSwapObActive = isConfigured && d.onboardSource === "swap";
    const isRepairObActive = isConfigured && d.onboardSource === "repair";
    const renderOnboardWizard = (isSwap = false) => {
      const showWait = isObWaiting && (!isSwap || isSwapObActive);
      const showTerm = isObTerminalErr && (!isSwap || isSwapObActive);
      return `
        <section class="int-onboard-card${isSwap ? " int-swap-card" : ""}" ${isSwap ? `id="fs-swap-panel" ` : ""}aria-label="${esc(isSwap ? tx("fs.swapAria", "更换飞书机器人向导") : tx("fs.obAria", "飞书一键开通向导"))}">
          <div class="int-onboard-head">
            <div class="int-onboard-title-row">
              <span class="int-onboard-title">${esc(isSwap ? tx("fs.swapTitle", "更换飞书机器人") : tx("fs.obTitle", "一键接入飞书机器人"))}</span>
              <span class="int-onboard-badge">${esc(isSwap ? tx("fs.swapBadge", "无缝换绑") : tx("common.recommended", "推荐"))}</span>
            </div>
            <p class="int-onboard-desc">${esc(isSwap
              ? tx("fs.swapDesc", "新机器人扫码确认后才原子替换凭据并重载长连接，自动保留原有安全白名单与只读监听群；中途取消不影响当前机器人。")
              : tx("fs.obDesc", "扫码或在浏览器确认，自动完成创建或绑定应用、开启机器人、配置最小消息权限、启用事件与卡片双长连接，并自动锁定你的安全白名单。"))}</p>
          </div>

          ${showWait ? renderOnboardWaiting() : `
            <div class="int-onboard-opts">
              <div class="int-field">
                <span class="int-field-label">
                  <span>${esc(isSwap ? tx("fs.swapModeLabel", "换绑方式") : tx("fs.obModeLabel", "开通方式"))}</span>
                  <span class="opt">${esc(tx("fs.regionAutoNote", "自动识别飞书 / Lark 账号域"))}</span>
                </span>
                <div class="seg" role="group" aria-label="${esc(isSwap ? tx("fs.swapModeAria", "飞书换绑方式") : tx("fs.obModeAria", "飞书开通方式"))}">
                  <button type="button" class="${d.onboardMode === "create" ? "on" : ""}" aria-pressed="${d.onboardMode === "create" ? "true" : "false"}" data-fs-ob-mode="create">${esc(tx("fs.modeCreate", "新建应用"))}</button>
                  <button type="button" class="${d.onboardMode === "existing" ? "on" : ""}" aria-pressed="${d.onboardMode === "existing" ? "true" : "false"}" data-fs-ob-mode="existing">${esc(tx("fs.modeExisting", "绑定已有应用"))}</button>
                </div>
              </div>
              ${d.onboardMode === "existing" ? `
                <div class="int-field">
                  <label class="int-field-label" for="fs-ob-client-id">${esc(tx("fs.existingIdLabel", "已有应用 App ID"))} <span class="opt">${esc(tx("common.optional", "可选"))}</span></label>
                  <input id="fs-ob-client-id" value="${esc(d.onboardClientId)}" placeholder="${esc(tx("fs.existingIdPh", "留空可在飞书确认页直接选择已有应用，或填入 cli_…"))}" autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false">
                </div>` : renderPersonaBox()}
              <div class="int-onboard-cta">
                <button type="button" class="btn primary" id="fs-ob-start-btn" ${d.onboardStarting || (isSwap && isRepairObActive && isObWaiting) ? "disabled" : ""}>
                  ${esc(d.onboardStarting ? tx("fs.obGenCode", "正在生成确认码…") : (isSwap
                    ? (d.onboardMode === "existing" ? tx("fs.swapGoExisting", "扫码绑定并替换") : tx("fs.swapGoCreate", "扫码新建并替换"))
                    : (d.onboardMode === "existing" ? tx("fs.obGoExisting", "一键绑定并补齐权限") : tx("fs.obGoCreate", "一键开通飞书"))))}
                </button>
                <span class="int-onboard-hint">${esc(isSwap ? tx("fs.swapHint", "确认前原机器人持续在线 · 自动保留白名单与监听群") : tx("fs.obHint", "零公网地址 · 自动配好双长连接与白名单"))}</span>
              </div>
              ${showTerm ? renderOnboardTerminal() : ""}
            </div>`}
        </section>`;
    };

    if (!isConfigured) {
      $("#int-modal-body").innerHTML = `
        ${st === "error" && d.health?.last_error ? `
          <div class="int-modal-alert" role="alert">
            <span class="sdot error" aria-hidden="true"></span>
            <div><strong>${esc(tx("fs.connErrPrefix", "连接异常："))}</strong>${esc(d.health.last_error)}</div>
          </div>` : ""}

        ${renderOnboardWizard(false)}

        <details class="int-manual-fold" id="fs-manual-fold" ${d.manualOpen ? "open" : ""}>
          <summary>
            <span class="int-manual-title">${esc(tx("fs.manualTitle", "手动填写 App ID / App Secret"))}</span>
            <span class="int-manual-hint">${esc(tx("fs.manualHint", "已有凭据或受限租户兜底"))}</span>
          </summary>
          <div class="int-manual-body">
            <div class="int-sec">
              ${credentialsFieldsHTML()}
            </div>
            <div class="int-sec">
              <div class="int-sec-title">${esc(tx("fs.secSecurity", "安全白名单与对话方式"))}</div>
              ${allowlistFieldsHTML}
            </div>
            <div class="int-sec">
              <div class="int-sec-title">${esc(tx("fs.secTest", "连通自检"))}</div>
              <div class="int-test-box">
                <div class="int-test-head">
                  <button type="button" class="btn" id="fs-test-btn" ${d.testState === "testing" ? "disabled" : ""}>${esc(tx("fs.testBtn", "测试连通 · 发验证卡片"))}</button>
                  ${testRow()}
                </div>
              </div>
            </div>
          </div>
        </details>
      `;
    } else {
      $("#int-modal-body").innerHTML = `
        ${st === "error" && d.health?.last_error ? `
          <div class="int-modal-alert" role="alert">
            <span class="sdot error" aria-hidden="true"></span>
            <div><strong>${esc(tx("fs.connErrPrefix", "连接异常："))}</strong>${esc(d.health.last_error)}</div>
          </div>` : ""}

        ${d.onboardDoneMsg ? `
          <div class="int-onboard-done" role="status">
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>
            <div>
              <strong>${esc(d.onboardDoneTitle || tx("fs.doneDefault", "已完成飞书接入"))}</strong>
              <p>${esc(d.onboardDoneMsg)}</p>
            </div>
          </div>` : ""}

        <section class="int-sec">
          <div class="int-sec-head">
            <h3 class="int-sec-title">${esc(tx("fs.secCreds", "应用凭据（主动出站长连接，无需公网地址）"))}</h3>
            <button type="button" class="btn ghost small int-swap-btn" id="fs-swap-toggle-btn" aria-expanded="${d.swapOpen ? "true" : "false"}" aria-controls="fs-swap-panel" ${d.saving ? "disabled" : ""}>
              ${esc(d.swapOpen ? tx("common.collapse", "收起") : tx("fs.swapBtn", "更换机器人"))}
            </button>
          </div>
          ${d.swapOpen ? renderOnboardWizard(true) : ""}
          ${credentialsFieldsHTML()}
        </section>

        <section class="int-sec">
          <h3 class="int-sec-title">${esc(tx("fs.secSecurity", "安全白名单与对话方式"))}</h3>
          ${allowlistFieldsHTML}
        </section>

        <section class="int-sec">
          <h3 class="int-sec-title">${esc(tx("fs.secTestRepair", "连通自检与一键补齐"))}</h3>
          <div class="int-test-box">
            <div class="int-test-head">
              <button type="button" class="btn" id="fs-test-btn" ${d.testState === "testing" ? "disabled" : ""}>${esc(tx("fs.testBtn", "测试连通 · 发验证卡片"))}</button>
              <button type="button" class="btn" id="fs-ob-repair-btn" ${d.onboardStarting || isObWaiting ? "disabled" : ""} title="${esc(tx("fs.repairTitle", "带当前 App ID 唤起飞书确认页，一键补齐最小 IM 权限与事件/卡片双长连接"))}">
              ${esc(d.onboardStarting && isRepairObActive ? tx("fs.obGenCodeShort", "生成确认码…") : tx("fs.repairBtn", "一键补齐权限/回调"))}
              </button>
            </div>
            ${testRow()}
            ${isRepairObActive && (isObWaiting || isObTerminalErr) ? `<div class="int-onboard-inline" id="fs-ob-inline">${isObWaiting ? renderOnboardWaiting() : renderOnboardTerminal()}</div>` : ""}
          </div>
        </section>
      `;
    }

    if (bodyEl && keepScroll > 0) bodyEl.scrollTop = keepScroll;

    const renderFeishuFoot = () => {
      const showSave = isConfigured || d.manualOpen || !!d.app_id.trim() || !!d.app_secret.trim();
      $("#int-modal-foot").innerHTML = `
        ${isConfigured ? `<button type="button" class="btn ghost small" id="fs-reset-btn" ${d.saving ? "disabled" : ""}>${esc(tx("fs.resetConfig", "清空配置"))}</button>` : ""}
        <div class="int-sheet-foot-right">
          <button type="button" class="btn" id="fs-cancel-btn">${esc(showSave ? tx("common.cancel", "取消") : tx("common.close", "关闭"))}</button>
          ${showSave ? `<button type="button" class="btn primary" id="fs-save-btn" ${d.saving ? "disabled" : ""}>${esc(d.saving ? tx("common.saving", "保存中…") : tx("fs.saveApply", "保存并应用"))}</button>` : ""}
        </div>
      `;
      $("#fs-reset-btn")?.addEventListener("click", handleReset);
      $("#fs-cancel-btn")?.addEventListener("click", () => closeIntModal("cancel"));
      $("#fs-save-btn")?.addEventListener("click", handleSave);
    };

    const splitIDList = (raw) => String(raw || "").split(/[\s,，;；]+/).map((s) => s.trim()).filter(Boolean);
    const draftConfigPayload = () => ({
      region: d.region,
      app_id: d.app_id.trim(),
      allow_open_id: d.allow_open_id.trim(),
      feedback_chat_ids: splitIDList(d.feedback_chat_ids),
      group_mention_only: d.group_mention_only,
      feedback_thread_follow_up: !!d.feedback_thread_follow_up,
      instant_chat_sync: d.instant_chat_sync,
    });
    const draftSecretsPayload = () => {
      const s = {};
      if (d.app_id.trim()) s.app_id = d.app_id.trim();
      if (d.app_secret.trim()) s.app_secret = d.app_secret.trim();
      return s;
    };

    const validatePersona = (focusInvalid = false) => {
      const nameTrim = String(d.onboardName || "").trim();
      const descTrim = String(d.onboardDesc || "").trim();
      let nameErr = "";
      let descErr = "";
      if (nameTrim) {
        const n = runeCount(nameTrim);
        if (n < limits.name_min) nameErr = tx("fs.nameTooShort", "机器人名字至少需要 {n} 个字符", { n: limits.name_min });
      else if (n > limits.name_max) nameErr = tx("fs.nameTooLong", "机器人名字不能超过 {n} 个字符", { n: limits.name_max });
      }
      if (descTrim && runeCount(descTrim) > limits.desc_max) {
        descErr = tx("fs.descTooLong", "机器人简介不能超过 {n} 个字符", { n: limits.desc_max });
      }
      d.onboardNameErr = nameErr;
      d.onboardDescErr = descErr;
      if (nameErr || descErr) {
        d.onboardPersonaOpen = true;
        renderIntModal(item);
        if (focusInvalid) {
          (nameErr ? $("#fs-ob-name") : $("#fs-ob-desc"))?.focus();
        }
        return false;
      }
      return true;
    };

    const startOnboardFlow = async (mode, clientID, source = isConfigured ? "swap" : "onboard") => {
      if (mode === "create" && !validatePersona(true)) return;
      d.onboardSource = source;
      d.onboardStarting = true;
      d.onboardDoneMsg = "";
      d.onboardDoneTitle = "";
      d.manualOpen = false;
      renderIntModal(item);
      try {
        const targetRegion = source === "repair" ? (d.region || "cn") : "cn";
        const payload = { region: targetRegion, mode, client_id: clientID || "" };
        if (mode === "create") {
          const trimmedName = String(d.onboardName || "").trim();
          const trimmedDesc = String(d.onboardDesc || "").trim();
          if (trimmedName) payload.name = trimmedName;
          if (trimmedDesc) payload.desc = trimmedDesc;
          if (d.onboardAvatar) payload.avatar = d.onboardAvatar;
        }
        const res = await api("/api/super/integrations/feishu/onboard", { body: payload });
        if (!intModal?.open || __S.intModalKind !== "feishu" || __S.intModalDraft !== d) return;
        d.onboardStarting = false;
        d.onboard = res;
        d.onboardDeadlineMs = Date.now() + Math.max(0, Number(res.remaining_sec ?? res.expire_in) || 600) * 1000;
        renderIntModal(item);
        startOnboardPoll(item);
        if (source === "repair") {
          $("#fs-ob-inline")?.scrollIntoView({ block: "nearest", behavior: "smooth" });
        } else if (source === "swap") {
          $("#fs-swap-panel")?.scrollIntoView({ block: "nearest", behavior: "smooth" });
        }
      } catch (err) {
        if (!intModal?.open || __S.intModalKind !== "feishu" || __S.intModalDraft !== d) return;
        d.onboardStarting = false;
        d.onboard = { state: "error", mode, client_id: clientID || "", error: err.message || tx("fs.obStartErr", "发起飞书一键开通失败") };
        d.onboardDeadlineMs = 0;
        renderIntModal(item);
      }
    };

    const cancelActiveOnboard = async () => {
      stopOnboardTimers();
      try {
        await api("/api/super/integrations/feishu/onboard", { method: "DELETE" });
      } catch {}
      if (!intModal?.open || __S.intModalKind !== "feishu" || __S.intModalDraft !== d) return;
      d.onboard = null;
      d.onboardDeadlineMs = 0;
      d.onboardSource = "";
    };

    $("#fs-swap-toggle-btn")?.addEventListener("click", async () => {
      if (d.swapOpen) {
        if (d.onboardSource === "swap" && isObWaiting) {
          await cancelActiveOnboard();
          if (!intModal?.open || __S.intModalKind !== "feishu" || __S.intModalDraft !== d) return;
        } else if (d.onboardSource === "swap" && isObTerminalErr) {
          d.onboard = null;
          d.onboardSource = "";
        }
        d.swapOpen = false;
        renderIntModal(item);
      } else {
        d.swapOpen = true;
        d.onboardDoneMsg = "";
        d.onboardDoneTitle = "";
        d.onboardNameErr = "";
        d.onboardDescErr = "";
        renderIntModal(item);
      }
    });

    intModal.querySelectorAll("[data-fs-region]").forEach((b) => {
      b.addEventListener("click", () => {
        if ($("#fs-manual-fold")) d.manualOpen = !!$("#fs-manual-fold").open;
        d.region = b.dataset.fsRegion;
        renderIntModal(item);
      });
    });
    intModal.querySelectorAll("[data-fs-ob-mode]").forEach((b) => {
      b.addEventListener("click", () => {
        if ($("#fs-manual-fold")) d.manualOpen = !!$("#fs-manual-fold").open;
        d.onboardMode = b.dataset.fsObMode;
        if (isObTerminalErr) d.onboard = null;
        renderIntModal(item);
      });
    });
    $("#fs-ob-persona-toggle")?.addEventListener("click", () => {
      d.onboardPersonaOpen = !d.onboardPersonaOpen;
      renderIntModal(item);
      if (d.onboardPersonaOpen) { try { $("#fs-ob-name")?.focus?.({ preventScroll: true }); } catch {} }
    });
    intModal.querySelectorAll('input[name="fs_ob_avatar"]').forEach((inp) => {
      inp.addEventListener("change", () => {
        if (!inp.checked) return;
        d.onboardAvatar = inp.value;
        renderIntModal(item);
      });
    });
    $("#fs-ob-avatar-rand")?.addEventListener("click", () => {
      const others = avatars.filter((a) => a.id !== d.onboardAvatar);
      const pool = others.length ? others : avatars;
      const pick = pool[Math.floor(Math.random() * pool.length)];
      if (pick) {
        d.onboardAvatar = pick.id;
        renderIntModal(item);
      }
    });
    $("#fs-ob-name")?.addEventListener("input", (ev) => {
      d.onboardName = ev.target.value;
      const preview = $("#fs-ob-name-preview");
      if (preview) preview.textContent = effectiveDisplayName();
      const autoTag = $("#fs-ob-auto-tag");
      if (autoTag) autoTag.hidden = !!d.onboardName.trim();
      const cnt = $("#fs-ob-name-cnt");
      const n = runeCount(d.onboardName.trim());
      if (cnt) {
        cnt.textContent = `${n || runeCount(effectiveDisplayName())} / ${limits.name_max}`;
        cnt.classList.toggle("is-over", n > limits.name_max);
      }
      if (d.onboardNameErr && (!n || (n >= limits.name_min && n <= limits.name_max))) {
        d.onboardNameErr = "";
        ev.target.removeAttribute("aria-invalid");
        $("#fs-ob-name-err")?.remove();
      }
    });
    $("#fs-ob-name")?.addEventListener("blur", () => {
      const n = runeCount(String(d.onboardName || "").trim());
      const prevErr = d.onboardNameErr;
      d.onboardNameErr = n > 0 && n < limits.name_min
        ? tx("fs.nameTooShort", "机器人名字至少需要 {n} 个字符", { n: limits.name_min })
              : n > limits.name_max
                ? tx("fs.nameTooLong", "机器人名字不能超过 {n} 个字符", { n: limits.name_max })
          : "";
      if (d.onboardNameErr !== prevErr) renderIntModal(item);
    });
    $("#fs-ob-desc")?.addEventListener("input", (ev) => {
      d.onboardDesc = ev.target.value;
      const preview = $("#fs-ob-desc-preview");
      if (preview) preview.textContent = effectiveDisplayDesc();
      const cnt = $("#fs-ob-desc-cnt");
      const n = runeCount(d.onboardDesc.trim());
      if (cnt) {
        cnt.textContent = `${n} / ${limits.desc_max}`;
        cnt.classList.toggle("is-over", n > limits.desc_max);
      }
      if (d.onboardDescErr && n <= limits.desc_max) {
        d.onboardDescErr = "";
        ev.target.removeAttribute("aria-invalid");
        $("#fs-ob-desc-err")?.remove();
      }
    });
    $("#fs-ob-desc")?.addEventListener("blur", () => {
      const n = runeCount(String(d.onboardDesc || "").trim());
      const prevErr = d.onboardDescErr;
      d.onboardDescErr = n > limits.desc_max ? tx("fs.descTooLong", "机器人简介不能超过 {n} 个字符", { n: limits.desc_max }) : "";
      if (d.onboardDescErr !== prevErr) renderIntModal(item);
    });
    $("#fs-ob-persona-reset")?.addEventListener("click", () => {
      d.onboardName = presets.owner_name ? presets.default_name : "";
      d.onboardDesc = presets.default_desc || FEISHU_ONBOARD_FALLBACK_PRESETS.default_desc;
      d.onboardAvatar = presets.default_avatar || "cobalt";
      d.onboardNameErr = "";
      d.onboardDescErr = "";
      renderIntModal(item);
    });
    $("#fs-ob-client-id")?.addEventListener("input", (ev) => { d.onboardClientId = ev.target.value; });
    $("#fs-ob-start-btn")?.addEventListener("click", () => {
      const cid = d.onboardMode === "existing" ? d.onboardClientId.trim() : "";
      startOnboardFlow(d.onboardMode, cid, isConfigured ? "swap" : "onboard");
    });
    $("#fs-ob-repair-btn")?.addEventListener("click", () => {
      d.swapOpen = false;
      startOnboardFlow("existing", d.app_id.trim(), "repair");
    });
    $("#fs-ob-retry-btn")?.addEventListener("click", () => {
      const src = isConfigured ? (d.onboardSource || (d.swapOpen ? "swap" : "repair")) : "onboard";
      const mode = src === "repair" ? "existing" : (d.onboard?.mode || d.onboardMode || "create");
      const cid = src === "repair" ? d.app_id.trim() : (mode === "existing" ? (d.onboard?.client_id || d.onboardClientId.trim()) : "");
      startOnboardFlow(mode, cid, src);
    });
    $("#fs-ob-cancel-btn")?.addEventListener("click", async () => {
      await cancelActiveOnboard();
      if (!intModal?.open || __S.intModalKind !== "feishu" || __S.intModalDraft !== d) return;
      renderIntModal(item);
    });
    $("#fs-manual-fold")?.addEventListener("toggle", (ev) => {
      d.manualOpen = !!ev.target.open;
      if (!isConfigured) renderFeishuFoot();
    });

    $("#fs-app-id")?.addEventListener("input", (ev) => { d.app_id = ev.target.value; });
    $("#fs-app-secret")?.addEventListener("input", (ev) => { d.app_secret = ev.target.value; });
    $("#fs-openid")?.addEventListener("input", (ev) => { d.allow_open_id = ev.target.value; });
    $("#fs-feedback-chats")?.addEventListener("input", (ev) => { d.feedback_chat_ids = ev.target.value; });
    $("#fs-mention-sw")?.addEventListener("click", () => { d.group_mention_only = !d.group_mention_only; renderIntModal(item); });
    $("#fs-feedback-thread-followup-sw")?.addEventListener("click", () => { d.feedback_thread_follow_up = !d.feedback_thread_follow_up; renderIntModal(item); });
    $("#fs-sync-sw")?.addEventListener("click", () => { d.instant_chat_sync = !d.instant_chat_sync; renderIntModal(item); });

    $("#fs-detect-id")?.addEventListener("click", async () => {
      try {
        const res = await api("/api/super/integrations/feishu/probe");
        if (res.ready && res.open_id) {
          d.allow_open_id = res.open_id;
          const inp = $("#fs-openid");
          if (inp) inp.value = d.allow_open_id;
          toast(tx("fs.detectedToast", "已识别本机飞书账号{who}并填入", { who: res.who ? ` (${res.who})` : "" }));
        } else {
          toast(res.problem || tx("fs.detectNoneToast", "未检测到本机 lark-cli 登录账号，可使用「私信配对」"), "attn");
        }
      } catch (err) { toast(err.message, "attn"); }
    });

    $("#fs-pair-btn")?.addEventListener("click", async () => {
      try {
        const res = await api("/api/super/integrations/feishu/pair", { body: {} });
        d.pairing = { active: true, remaining_sec: 120 };
        renderIntModal(item);
        startPairPoll();
        toast(res.message || tx("fs.pairStartedToast", "已开启 2 分钟私信配对"));
      } catch (err) { toast(err.message, "attn"); }
    });
    $("#fs-pair-cancel")?.addEventListener("click", async () => {
      try {
        await api("/api/super/integrations/feishu/pair", { body: { cancel: true } });
        d.pairing = { active: false };
        clearInterval(intPairTimer);
        intPairTimer = null;
        renderIntModal(item);
      } catch (err) { toast(err.message, "attn"); }
    });

    $("#fs-test-btn")?.addEventListener("click", async () => {
      if (!d.app_id.trim() || (!d.secret_set && !d.app_secret.trim())) {
        d.testState = "err";
        d.testMsg = tx("fs.testNeedCreds", "请先填写 App ID 和 App Secret 再测试连通");
        renderIntModal(item);
        return;
      }
      d.testState = "testing";
      d.testMsg = "";
      renderIntModal(item);
      try {
        const res = await api("/api/super/integrations/feishu/test", {
          body: { config: draftConfigPayload(), secrets: draftSecretsPayload() },
        });
        if (!intModal.open || __S.intModalKind !== "feishu") return;
        d.testState = res.ok ? "ok" : "err";
        d.testMsg = res.message || (res.ok ? tx("fs.testOk", "测试连通成功") : tx("fs.testFail", "测试失败"));
        renderIntModal(item);
      } catch (err) {
        if (!intModal.open || __S.intModalKind !== "feishu") return;
        d.testState = "err";
        d.testMsg = err.message;
        renderIntModal(item);
      }
    });

    const handleReset = async () => {
      d.saving = true;
      renderIntModal(item);
      try {
        stopOnboardTimers();
        await api("/api/super/integrations/feishu/onboard", { method: "DELETE" }).catch(() => {});
        await api("/api/super/integrations/feishu", {
          body: {
            enabled: false,
            clear_secret: true,
            config: { region: "cn", app_id: "", allow_open_id: "", feedback_chat_ids: [], group_mention_only: true, feedback_thread_follow_up: false, instant_chat_sync: true },
          },
        });
        toast(tx("fs.clearedToast", "已清空飞书本地配置与凭据"));
        await closeIntModal("reset");
        if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
      } catch (err) {
        d.saving = false;
        renderIntModal(item);
        toast(err.message, "attn");
      }
    };

    const handleSave = async () => {
      const hasCreds = !!d.app_id.trim() && (d.secret_set || !!d.app_secret.trim());
      d.saving = true;
      renderIntModal(item);
      try {
        await api("/api/super/integrations/feishu", {
          body: {
            enabled: hasCreds,
            config: draftConfigPayload(),
            secrets: draftSecretsPayload(),
          },
        });
        toast(hasCreds ? tx("fs.savedReloadToast", "飞书长连接配置已保存并热重载") : tx("fs.savedPendingToast", "配置已保存（补充凭据后自动启用）"));
        await closeIntModal("saved");
        if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
      } catch (err) {
        d.saving = false;
        renderIntModal(item);
        toast(err.message, "attn");
      }
    };

    renderFeishuFoot();
  }

  function renderGitForgeIntModal(item) {
    const d = __S.intModalDraft;
    const bodyEl = $("#int-modal-body");
    const keepScroll = intModal.open && bodyEl ? bodyEl.scrollTop : 0;
    const extra = d.extra || {};
    const isGitHub = !!(extra.supports_gh && extra.supports_pat);
    const isConfigured = !!(d.configured || d.secret_set || item?.configured || item?.secret_set);
    const st = intEffectiveState({ configured: isConfigured, enabled: d.enabled, health: d.health });
    const pr = d.termPR || "PR";

    $("#int-modal-icon").innerHTML = INT_ICONS[d.kind] || INT_ICONS.gitforge;
    $("#int-modal-title").textContent = item?.name || d.kind;
    $("#int-modal-sub").textContent = item?.subtitle ? locInt(item.subtitle) : tx("gf.sub", "代码托管主动追踪 · 零公网门槛");
    $("#int-modal-state").innerHTML = `<span class="sdot ${esc(st)}" aria-hidden="true"></span><span>${esc(INT_STATUS_TEXT[st] || st)}</span>`;

    const renderProbeBox = () => {
      if (d.probeState === "probing") {
        return `<div class="int-probe-box" role="status"><span class="int-spinner" aria-hidden="true"></span><span class="int-probe-body">${esc(tx("gf.probing", "正在探测本机登录态…"))}</span></div>`;
      }
      if (d.probeState === "ok" && d.probe?.ready) {
        const who = d.probe.user ? `<strong>@${esc(d.probe.user)}</strong>` : esc(tx("gf.loggedIn", "已登录"));
        const cliTag = extra.cli_label ? `（${esc(extra.cli_label)}）` : "";
        return `<div class="int-probe-box" role="status">
          <span class="sdot connected" aria-hidden="true"></span>
          <span class="int-probe-body">${tx("gf.probeOkHtml", "已检测到本机账号 {who}{cli}，自动复用登录态，Collie 自身不落盘明文令牌。", { who, cli: cliTag })}</span>
          <button type="button" class="btn ghost small" id="gf-reprobe-btn">${esc(tx("gf.reprobe", "重测"))}</button>
        </div>`;
      }
      if (d.probeState === "err") {
        return `<div class="int-probe-box" role="status">
          <span class="sdot error" aria-hidden="true"></span>
          <span class="int-probe-body">${esc(d.probe?.problem || tx("gf.probeNone", "未检测到本机登录态"))}</span>
          <button type="button" class="btn ghost small" id="gf-reprobe-btn">${esc(tx("common.retry", "重试"))}</button>
        </div>`;
      }
      return `<div class="int-probe-box">
        <span class="sdot unconfigured" aria-hidden="true"></span>
        <span class="int-probe-body">${esc(tx("gf.probeIdle", "点击检测本机 CLI 登录态，自动复用现有凭据。"))}</span>
          <button type="button" class="btn ghost small" id="gf-reprobe-btn">${esc(tx("gf.probeBtn", "检测"))}</button>
      </div>`;
    };

    const authSection = isGitHub ? `
      <section class="int-sec">
        <h3 class="int-sec-title">${esc(tx("gf.secAuth", "认证方式（主动条件轮询，无需公网地址）"))}</h3>
        <div class="int-field">
          <span class="int-field-label">${esc(tx("gf.tokenSrc", "令牌来源"))}</span>
          <div class="seg" role="group" aria-label="${esc(tx("gf.authAria", "GitHub 认证方式"))}">
            <button type="button" class="${d.auth_mode === "gh" ? "on" : ""}" data-gf-auth="gh">${esc(tx("gf.authGh", "复用本机 gh 登录"))}</button>
            <button type="button" class="${d.auth_mode === "pat" ? "on" : ""}" data-gf-auth="pat">${esc(tx("gf.authPat", "个人令牌（PAT）"))}</button>
          </div>
        </div>
        ${d.auth_mode === "gh" ? renderProbeBox() : `
          <div class="int-field">
            <label class="int-field-label" for="gf-pat">Fine-grained PAT <span class="opt">${esc(d.secret_set ? tx("fs.secretSaved", "已安全保存在本机") : tx("common.required", "必填"))}</span></label>
            <input id="gf-pat" type="password" value="${esc(d.pat)}" placeholder="${esc(d.secret_set ? tx("fs.secretPhSaved", "已保存在本机 secrets.json（留空则保持不变）") : tx("gf.patPhNew", "粘贴只读 Fine-grained PAT"))}" autocomplete="new-password">
            <p class="int-field-help">${tx("gf.patHelpHtml", "只需勾选 Notifications、Pull requests、Issues、Actions 只读权限，以 <code>0600</code> 权限单独落盘。")}</p>
          </div>`}
      </section>` : `
      <section class="int-sec">
        <h3 class="int-sec-title">${esc(tx("gf.secCli", "本机 CLI 连接（声明式插件加载，无需公网地址）"))}</h3>
        ${renderProbeBox()}
        ${extra.provider_path ? `<p class="int-field-help">${tx("gf.cliPathHtml", "插件声明位置：<code>{path}</code>", { path: esc(extra.provider_path) })}</p>` : ""}
      </section>`;

    const suggested = Array.isArray(d.probe?.repos)
      ? d.probe.repos.filter((r) => r && !d.repos.includes(r)).slice(0, 4)
      : [];

    const eventCheckboxes = pr === "MR" ? `
      <label class="int-check-item"><input type="checkbox" data-gf-ev="mr" ${d.events.mr !== false ? "checked" : ""}> ${esc(tx("gf.evMr", "指派给我的 MR 评审"))}</label>
      <label class="int-check-item"><input type="checkbox" data-gf-ev="mention" ${d.events.mention !== false ? "checked" : ""}> ${esc(tx("gf.evMention", "评论 @我"))}</label>
      <label class="int-check-item"><input type="checkbox" data-gf-ev="ci" ${d.events.ci !== false ? "checked" : ""}> ${esc(tx("gf.evCiMr", "流水线 / CI 失败"))}</label>
    ` : `
      <label class="int-check-item"><input type="checkbox" data-gf-ev="pr" ${d.events.pr !== false ? "checked" : ""}> ${esc(tx("gf.evPr", "PR 变更与评审"))}</label>
      <label class="int-check-item"><input type="checkbox" data-gf-ev="issue" ${d.events.issue !== false ? "checked" : ""}> ${esc(tx("gf.evIssue", "Issue 讨论"))}</label>
      <label class="int-check-item"><input type="checkbox" data-gf-ev="ci" ${d.events.ci !== false ? "checked" : ""}> ${esc(tx("gf.evCiPr", "CI 构建失败"))}</label>
    `;

    const testRow = () => {
      if (d.testState === "testing") {
        return `<span class="int-test-status" role="status"><span class="int-spinner" aria-hidden="true"></span><span>${esc(tx("gf.testing", "正在校验身份并试拉最近 3 条动态…"))}</span></span>`;
      }
      if (d.testState === "ok") {
        return `<span class="int-test-status ok" role="status"><svg viewBox="0 0 24 24" style="width:15px;height:15px" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg><span>${esc(d.testMsg)}</span></span>`;
      }
      if (d.testState === "err") {
        return `<span class="int-test-status err" role="status">${esc(d.testMsg)}</span>`;
      }
      return `<span class="int-test-status muted">${esc(tx("gf.testHint", "仅只读预览，不推进水位线、不写收件箱也不唤醒 Collie"))}</span>`;
    };

    const sampleHTML = d.samples !== null ? `
      <div class="int-preview-shell" id="gf-preview">
        <div class="int-preview-cap"><span>${esc(tx("gf.previewCap", "试拉到的最近 {n} 条命中动态", { n: d.samples.length }))}</span><span>${esc(tx("gf.previewTag", "只读预览"))}</span></div>
        ${d.samples.length ? `<ul class="int-forge-list">${d.samples.map((ev) => {
          const safeHref = /^https?:\/\//i.test(ev.url || "") ? ev.url : "";
          const titleEl = safeHref
            ? `<a class="int-forge-title" href="${esc(safeHref)}" target="_blank" rel="noopener noreferrer">${esc(ev.title || tx("gf.noTitle", "(无标题)"))}</a>`
            : `<div class="int-forge-title">${esc(ev.title || tx("gf.noTitle", "(无标题)"))}</div>`;
          const timeLbl = ev.at && !String(ev.at).startsWith("0001-") ? ago(ev.at) : "";
          const metaLeft = [ev.repo, ev.tag].filter(Boolean).join(" · ");
          return `<li class="int-forge-item">
            <div class="int-forge-top">
              <span class="int-forge-repo">${esc(metaLeft)}</span>
              <span>${esc(timeLbl)}</span>
            </div>
            ${titleEl}
            <div class="int-forge-plan">${esc(forgeModeActionPreview(d.handle_mode, ev, pr))}</div>
          </li>`;
        }).join("")}</ul>` : `<p class="int-preview-empty">${esc(tx("gf.previewEmpty", "连通正常，当前筛选条件和关注仓库下暂无近期命中动态。"))}</p>`}
      </div>` : "";

    $("#int-modal-body").innerHTML = `
      ${st === "error" && d.health?.last_error ? `
        <div class="int-modal-alert" role="alert">
          <span class="sdot error" aria-hidden="true"></span>
          <div><strong>${esc(tx("fs.connErrPrefix", "连接异常："))}</strong>${esc(d.health.last_error)}</div>
        </div>` : ""}

      ${authSection}

      <section class="int-sec">
        <h3 class="int-sec-title">${esc(tx("gf.secScope", "关注范围与过滤"))}</h3>
        <div class="int-toggle-row">
          <div class="tl">
            <b>${esc(tx("gf.watchMentionsTitle", "所有指派给我的 {pr} 评审与评论 @我", { pr }))}</b>
            <small>${esc(tx("gf.watchMentionsSub", "首次开启自动记录水位线不回灌旧积压；自动跳过本人评论与常见机器人。"))}</small>
          </div>
          <button type="button" class="switch" id="gf-mentions-sw" role="switch" aria-checked="${d.watch_mentions ? "true" : "false"}" aria-label="${esc(tx("gf.watchMentionsAria", "关注所有指派给我的评审与评论"))}"></button>
        </div>
        <div class="int-field">
          <label class="int-field-label" for="gf-repo-input">${esc(tx("gf.reposLabel", "重点关注的仓库"))} <span class="opt">${esc(tx("common.optional", "可选"))}</span></label>
          ${d.repos.length ? `<div class="int-repo-tags">${d.repos.map((r) => `<span class="int-repo-tag"><span>${esc(r)}</span><button type="button" data-gf-rm-repo="${esc(r)}" aria-label="${esc(tx("gf.removeRepoAria", "移除 {repo}", { repo: r }))}">×</button></span>`).join("")}</div>` : ""}
          <div class="int-input-row">
            <input id="gf-repo-input" placeholder="${esc(tx("gf.repoPh", "输入 org/repo 回车添加"))}" autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false">
            <button type="button" class="btn small" id="gf-add-repo">${esc(tx("common.add", "添加"))}</button>
          </div>
          ${suggested.length ? `<div class="int-repo-suggest"><span class="int-repo-suggest-lbl">${esc(tx("gf.quickAdd", "快捷添加："))}</span>${suggested.map((r) => `<button type="button" class="int-repo-pick" data-gf-pick-repo="${esc(r)}">+ ${esc(r)}</button>`).join("")}</div>` : ""}
        </div>
        <div class="int-field">
          <span class="int-field-label">${esc(tx("gf.evTypes", "关注的动态类型"))}</span>
          <div class="int-check-row">${eventCheckboxes}</div>
        </div>
      </section>

      <section class="int-sec">
        <h3 class="int-sec-title">${esc(tx("gf.secHandle", "收到新动态后如何处理"))}</h3>
        <div class="int-mode-list" role="radiogroup" aria-label="${esc(tx("gf.handleAria", "{name} 事件处理模式", { name: item?.name || d.kind }))}">
          <label class="int-mode-opt">
            <input type="radio" name="gf_mode" value="notify" ${d.handle_mode === "notify" ? "checked" : ""}>
            <span><b>${esc(tx("gf.modeNotifyTitle", "仅汇总提醒我"))}</b><small>${esc(tx("gf.modeNotifyDesc", "写入收件箱并推送精简摘要与直达链接，不唤醒 Collie，零模型消耗。"))}</small></span>
          </label>
          <label class="int-mode-opt">
            <input type="radio" name="gf_mode" value="advise" ${d.handle_mode === "advise" ? "checked" : ""}>
            <span><b>${esc(tx("gf.modeAdviseTitle", "让 Collie 自动调研并出建议（不擅自合并/评论）"))}<span class="rec">${esc(tx("common.recommended", "推荐"))}</span></b><small>${esc(tx("gf.modeAdviseDesc", "只读阅读 diff、评审意见或失败日志并给出拍板按钮，严禁未经确认擅自操作远端。"))}</small></span>
          </label>
          <label class="int-mode-opt">
            <input type="radio" name="gf_mode" value="agent" ${d.handle_mode === "agent" ? "checked" : ""}>
            <span><b>${esc(tx("gf.modeRouteTitle", "交给已订阅该 {pr} 的 Agent 直接处理", { pr }))}</b><small>${esc(tx("gf.modeRouteDesc", "若已有在线 Agent 订阅该 {pr} 来源则直接投递继续修；否则自动转交 Collie 先调研。", { pr }))}</small></span>
          </label>
        </div>
      </section>

      <section class="int-sec">
        <h3 class="int-sec-title">${esc(tx("gf.secTest", "连通自检与试拉"))}</h3>
        <div class="int-test-box">
          <div class="int-test-head">
            <button type="button" class="btn" id="gf-test-btn" ${d.testState === "testing" ? "disabled" : ""}>${esc(tx("gf.testBtn", "立即试拉最近 3 条"))}</button>
            ${testRow()}
          </div>
          ${sampleHTML}
        </div>
      </section>
    `;
    if (bodyEl && keepScroll > 0) bodyEl.scrollTop = keepScroll;

    $("#int-modal-foot").innerHTML = `
      ${isConfigured ? `<button type="button" class="btn ghost small" id="gf-reset-btn" ${d.saving ? "disabled" : ""}>${esc(tx("fs.resetConfig", "清空配置"))}</button>` : ""}
      <div class="int-sheet-foot-right">
        <button type="button" class="btn" id="gf-cancel-btn">${esc(tx("common.cancel", "取消"))}</button>
        <button type="button" class="btn primary" id="gf-save-btn" ${d.saving ? "disabled" : ""}>${esc(d.saving ? tx("common.saving", "保存中…") : tx("fs.saveApply", "保存并应用"))}</button>
      </div>
    `;

    const draftConfigPayload = (configured = true) => ({
      auth_mode: d.auth_mode,
      watch_mentions: d.watch_mentions,
      repos: d.repos,
      events: d.events,
      handle_mode: d.handle_mode,
      configured,
    });
    const draftSecretsPayload = () => {
      const s = {};
      if (d.pat.trim()) s.pat = d.pat.trim();
      return s;
    };

    intModal.querySelectorAll("[data-gf-auth]").forEach((b) => {
      b.addEventListener("click", () => {
        d.auth_mode = b.dataset.gfAuth;
        d.testState = null;
        renderIntModal(item);
        if (d.auth_mode === "gh" && !d.probeState) runForgeProbe(item);
      });
    });
    $("#gf-pat")?.addEventListener("input", (ev) => { d.pat = ev.target.value; });
    $("#gf-reprobe-btn")?.addEventListener("click", () => runForgeProbe(item));
    $("#gf-mentions-sw")?.addEventListener("click", () => { d.watch_mentions = !d.watch_mentions; renderIntModal(item); });

    const addRepo = () => {
      const inp = $("#gf-repo-input");
      if (!inp) return;
      const v = inp.value.trim().replace(/^https?:\/\/[^/]+\//, "").replace(/\.git$/, "").replace(/^\/+|\/+$/g, "");
      if (!v || !v.includes("/")) { toast(tx("gf.repoBadFmt", "请按 org/repo 格式输入"), "attn"); inp.focus(); return; }
      if (!d.repos.includes(v)) d.repos.push(v);
      renderIntModal(item);
      try { $("#gf-repo-input")?.focus?.({ preventScroll: true }); } catch {}
    };
    $("#gf-add-repo")?.addEventListener("click", addRepo);
    const gfRepoInput = $("#gf-repo-input");
    const gfRepoIme = trackIME(gfRepoInput);
    gfRepoInput?.addEventListener("keydown", (ev) => {
      if (ev.key !== "Enter") return;
      if (isIMEComposing(ev, gfRepoIme)) return;
      if (isPostCompositionSafariEnter(ev, gfRepoIme)) { ev.preventDefault(); return; }
      ev.preventDefault();
      addRepo();
    });
    intModal.querySelectorAll("[data-gf-rm-repo]").forEach((b) => {
      b.addEventListener("click", () => {
        d.repos = d.repos.filter((r) => r !== b.dataset.gfRmRepo);
        renderIntModal(item);
      });
    });
    intModal.querySelectorAll("[data-gf-pick-repo]").forEach((b) => {
      b.addEventListener("click", () => {
        const r = b.dataset.gfPickRepo;
        if (r && !d.repos.includes(r)) d.repos.push(r);
        renderIntModal(item);
      });
    });
    intModal.querySelectorAll("[data-gf-ev]").forEach((cb) => {
      cb.addEventListener("change", () => { d.events[cb.dataset.gfEv] = cb.checked; });
    });
    intModal.querySelectorAll('input[name="gf_mode"]').forEach((r) => {
      r.addEventListener("change", () => {
        d.handle_mode = r.value;
        if (d.samples !== null) renderIntModal(item);
      });
    });

    $("#gf-test-btn")?.addEventListener("click", async () => {
      if (isGitHub && d.auth_mode === "pat" && !d.secret_set && !d.pat.trim()) {
        d.testState = "err";
        d.testMsg = tx("gf.testNeedPat", "请先填写 Fine-grained PAT 再试拉");
        renderIntModal(item);
        return;
      }
      d.testState = "testing";
      d.testMsg = "";
      renderIntModal(item);
      try {
        const res = await api(`/api/super/integrations/${encodeURIComponent(item.kind)}/test`, {
          body: { config: draftConfigPayload(true), secrets: draftSecretsPayload() },
        });
        if (!intModal.open || __S.intModalKind !== item.kind) return;
        d.testState = res.ok ? "ok" : "err";
        d.testMsg = res.message || (res.ok ? tx("gf.testOk", "试拉成功") : tx("gf.testFail", "试拉失败"));
        if (res.ok) {
          const list = Array.isArray(res.detail?.samples) ? res.detail.samples : [];
          d.samples = list.map((s) => ({ ...s, _mode: d.handle_mode }));
          if (res.detail?.user && !d.probe?.ready) {
            d.probeState = "ok";
            d.probe = { ready: true, user: res.detail.user, repos: res.detail.repos || [] };
          }
        }
        renderIntModal(item);
        if (res.ok) $("#gf-preview")?.scrollIntoView({ block: "nearest", behavior: "smooth" });
      } catch (err) {
        if (!intModal.open || __S.intModalKind !== item.kind) return;
        d.testState = "err";
        d.testMsg = err.message;
        renderIntModal(item);
      }
    });

    $("#gf-reset-btn")?.addEventListener("click", async () => {
      d.saving = true;
      renderIntModal(item);
      try {
        await api(`/api/super/integrations/${encodeURIComponent(item.kind)}`, {
          body: {
            enabled: false,
            clear_secret: true,
            reset_cursor: true,
            config: { configured: false, auth_mode: isGitHub ? "gh" : "cli", watch_mentions: true, repos: [], handle_mode: "advise" },
          },
        });
        toast(tx("gf.clearedToast", "已清空 {name} 配置", { name: locInt(item.name) }));
        await closeIntModal("reset");
        if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
      } catch (err) {
        d.saving = false;
        renderIntModal(item);
        toast(err.message, "attn");
      }
    });

    $("#gf-cancel-btn")?.addEventListener("click", () => closeIntModal("cancel"));

    $("#gf-save-btn")?.addEventListener("click", async () => {
      const hasCreds = !isGitHub || d.auth_mode !== "pat" || d.secret_set || !!d.pat.trim();
      if (!hasCreds) {
        toast(tx("gf.needPatOrGh", "请填写个人令牌（PAT）或切换为复用本机 gh 登录"), "attn");
        $("#gf-pat")?.focus();
        return;
      }
      d.saving = true;
      renderIntModal(item);
      try {
        await api(`/api/super/integrations/${encodeURIComponent(item.kind)}`, {
          body: {
            enabled: true,
            config: draftConfigPayload(true),
            secrets: draftSecretsPayload(),
          },
        });
        toast(tx("gf.savedToast", "{name} 主动追踪配置已保存并热重载", { name: locInt(item.name) }));
        await closeIntModal("saved");
        if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
      } catch (err) {
        d.saving = false;
        renderIntModal(item);
        toast(err.message, "attn");
      }
    });
  }
  // ───────────────────────────── local plugins panel & modals (lazy app-panels.js)
  let plgBatchChecking = false;
  let plgAutoUpdateSaving = false;
  let plgBatchPreviewCache = null; // { resp, at }
  let plgPanelAnim = null;
  let plgTabResizeObserver = null;
  let plgTabInkRAF = 0;
  function stopPluginModalResources() {
    if (plgPanelAnim) {
      try { plgPanelAnim.cancel(); } catch {}
      plgPanelAnim = null;
    }
    if (plgTabResizeObserver) {
      try { plgTabResizeObserver.disconnect(); } catch {}
      plgTabResizeObserver = null;
    }
    if (plgTabInkRAF && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(plgTabInkRAF);
      plgTabInkRAF = 0;
    }
  }
  function pluginUpdateBadgeInfo(p) {
    if (!p || p.readonly || !p.update_available) return null;
    const curVer = plgVer(p.version);
    const latVer = p.latest_version ? plgVer(p.latest_version) : "";
    if (latVer && latVer !== curVer) {
      return {
        text: tx("plg.updateBadgeVer", "{ver} 可更新", { ver: latVer }),
        title: tx("plg.updateBadgeTitle", "发现新版本 {latest}（当前 {cur}）", { latest: latVer, cur: curVer || "-" }),
      };
    }
    return {
      text: tx("plg.updateBadgeShort", "可更新"),
      title: tx("plg.updateBadgeCommitTitle", "上游来源有新提交可更新"),
    };
  }
  function pluginUpdateCounts(plg = __S.pluginsPayload) {
    const list = Array.isArray(plg?.plugins) ? plg.plugins : [];
    const total = plg ? list.length : (Number(__S.sup.plugins_summary?.total) || 0);
    const updatable = list.filter((x) => x && !x.readonly && x.capabilities?.update).length;
    const available = plg
      ? list.filter((x) => x && !x.readonly && x.update_available).length
      : (Number(__S.sup.plugins_summary?.update_available) || 0);
    return { total, updatable, available };
  }
  function pluginTopBarActionsHTML(plg = __S.pluginsPayload, loading = false) {
    const counts = pluginUpdateCounts(plg);
    const hasPlugins = counts.total > 0;
    const chkDisabled = plgBatchChecking || !hasPlugins || (loading && !plg);
    const hasUpdates = counts.available > 0;
    const updReady = hasUpdates && !plgBatchChecking;
    const checkBtn = hasPlugins
      ? `<button type="button" class="btn ghost small" id="btn-plugin-check-updates" data-plugin-check-updates ${chkDisabled ? "disabled" : ""}>${INT_ICONS.refresh}<span>${esc(tx(plgBatchChecking ? "plg.checkingUpdate" : "plg.checkUpdatesBtn", plgBatchChecking ? "检查中…" : "检查更新"))}</span></button>`
      : "";
    const updateAllBtn = hasPlugins
      ? `<button type="button" class="btn ${updReady ? "primary" : "ghost"} small plg-batch-upd-btn${updReady ? " is-ready" : ""}" id="btn-plugin-update-all" data-plugin-update-all ${updReady ? "" : `aria-disabled="true" title="${esc(tx("plg.updateAllNoneHint", "暂无可更新插件，可先点击检查更新"))}"`}>${INT_ICONS.arrowUp}<span>${esc(hasUpdates ? tx("plg.updateAllBtnN", "一键更新 ({n})", { n: counts.available }) : tx("plg.updateAllBtn", "一键更新"))}</span></button>`
      : "";
    return `${checkBtn}${updateAllBtn}<button type="button" class="btn small" id="btn-open-plugin-install" data-plugin-install-open>${INT_ICONS.plus}${esc(tx("plg.installBtn"))}</button>`;
  }
  function formatPluginVersionDelta(curVer, latestVer, curCommit, latestCommit) {
    const cv = plgVer(curVer) || "-";
    const lv = plgVer(latestVer) || cv;
    let out = cv === lv ? cv : `${cv} → ${lv}`;
    const cc = String(curCommit || "").trim();
    const lc = String(latestCommit || "").trim();
    if (lc && cc && cc !== lc && lc !== "local directory") {
      out += ` (${cc} → ${lc})`;
    }
    return out;
  }
  function pluginDiffListHTML(diff) {
    const changes = Array.isArray(diff?.changes) ? diff.changes : [];
    if (!diff?.has_changes || !changes.length) return "";
    const rows = changes.map((ch) => {
      const sev = ch.severity === "high" ? "high" : ch.severity === "medium" ? "medium" : "info";
      const sevLbl = tx("plg.diffSev." + sev, sev === "high" ? "高风险" : sev === "medium" ? "中风险" : "变更");
      const beforeArr = Array.isArray(ch.before) ? ch.before.filter(Boolean) : [];
      const afterArr = Array.isArray(ch.after) ? ch.after.filter(Boolean) : [];
      const vals = (beforeArr.length || afterArr.length)
        ? `<div class="plg-diff-vals">${beforeArr.length ? `<div class="plg-diff-val is-del"><span class="plg-diff-val-lbl">${esc(tx("plg.diffBefore", "变更前"))}</span><code>${esc(beforeArr.join(" "))}</code></div>` : ""}${afterArr.length ? `<div class="plg-diff-val is-add"><span class="plg-diff-val-lbl">${esc(tx("plg.diffAfter", "变更后"))}</span><code>${esc(afterArr.join(" "))}</code></div>` : ""}</div>`
        : "";
      return `<div class="plg-diff-row"><div class="plg-diff-head"><span class="plg-diff-sev is-${esc(sev)}">${esc(sevLbl)}</span><code class="plg-diff-field">${esc(ch.field || ch.category || "")}</code></div>${ch.summary ? `<div class="plg-diff-summary">${esc(ch.summary)}</div>` : ""}${vals}</div>`;
    }).join("");
    return `<div class="plg-diff-list" aria-label="${esc(tx("plg.diffAria", "清单安全差异"))}">${rows}</div>`;
  }
  function pluginSafeAutoUpdateEnabled(plg = __S.pluginsPayload) {
    if (typeof plg?.safe_auto_update === "boolean") return plg.safe_auto_update;
    if (typeof autoCache?.settings?.data?.settings?.plugin_safe_auto_update === "boolean") {
      return autoCache.settings.data.settings.plugin_safe_auto_update;
    }
    if (typeof __S.sup?.plugins_summary?.safe_auto_update === "boolean") {
      return __S.sup.plugins_summary.safe_auto_update;
    }
    return false;
  }
  function localPluginsSectionHTML(plg = __S.pluginsPayload, loading = false) {
    const pluginList = Array.isArray(plg?.plugins) ? plg.plugins : [];
    const pluginErrors = Array.isArray(plg?.errors) ? plg.errors : [];
    const countLabel = plg ? pluginList.length : (loading ? (__S.sup.plugins_summary?.total ?? "…") : 0);
    const autoOn = pluginSafeAutoUpdateEnabled(plg);
    const autoTip = tx("plg.safeAutoUpdateTip", "仅在兼容、无命令或权限变更且无在跑任务时后台静默更新；含权限或命令变更仍需手动确认");
    const pluginCards = pluginList.length ? pluginList.map((p) => {
      const st = p.state || "unconfigured", ver = p.readonly ? "" : plgVer(p.version);
      const updBadgeInfo = pluginUpdateBadgeInfo(p);
      const updBadge = updBadgeInfo
        ? `<span class="plg-upd-pill" title="${esc(updBadgeInfo.title)}"><span class="plg-upd-arrow" aria-hidden="true">↑</span><span>${esc(updBadgeInfo.text)}</span></span>`
        : "";
      const stateLbl = pluginStateLabel(p);
      const sum = pluginCleanSummary(stateLbl, p.summary || p.legacy_source || "");
      const webHref = pluginOpenWebHref(p);
      const canOpenWeb = !!webHref && pluginCanOpenWeb(p);
      const rightCtrl = (p.readonly || !p.capabilities?.toggle)
        ? `<span class="int-coming-pill">${esc(tx("plg.readonlyPill"))}</span>`
        : `<div class="int-switch-wrap"><button type="button" class="switch" role="switch" aria-checked="${p.enabled ? "true" : "false"}" ${st === "connecting" ? "disabled" : ""} aria-label="${esc(tx(p.kind === "service" ? "plg.cardToggleServiceAria" : "plg.cardToggleAria", "", { name: p.name }))}" data-plugin-toggle="${esc(p.id)}"></button></div>`;
      const manageAct = `<span class="int-act" aria-hidden="true">${esc(tx(st === "error" ? "common.fixChev" : "common.manage"))}</span>`;
      const footAct = canOpenWeb
        ? `<span class="int-foot-acts"><a class="int-web-link" href="${esc(webHref)}" target="_blank" rel="noopener noreferrer" title="${esc(webHref)}" aria-label="${esc(tx("plg.openWebAria", "打开 {name} 页面", { name: p.name }))}">${esc(tx("plg.openWeb", "打开 ↗"))}</a>${manageAct}</span>`
        : manageAct;
      return `<article class="int-card${st === "error" ? " is-error" : ""}" data-plugin-card="${esc(p.id)}"><div class="int-card-top"><span class="int-logo" aria-hidden="true">${pluginIconSVG(p)}</span><div class="int-head"><h3 class="int-title"><button type="button" class="int-card-hit" data-plugin-open="${esc(p.id)}" aria-label="${esc(tx("plg.cardOpenAria", "", { name: p.name }))}">${esc(p.name)}</button></h3><p class="int-sub is-plugin-sub"><span class="int-kind-tag">${esc(pluginKindLabel(p.kind))}</span>${ver ? `<span class="int-sub-txt mono">${esc(ver)}</span>` : ""}${updBadge}</p></div>${rightCtrl}</div><p class="int-desc is-clamp-2">${esc(p.description || "")}</p><div class="int-foot"><span class="int-status is-${esc(st)}"><span class="sdot ${esc(st)}" aria-hidden="true"></span><span class="int-status-txt"><span class="int-state-lbl">${esc(stateLbl)}</span>${sum ? ` · ${esc(sum)}` : ""}</span></span>${footAct}</div></article>`;
    }).join("") : (loading && !plg
      ? `<article class="int-card is-empty-install" data-plugins-loading aria-busy="true"><span class="int-status is-connecting"><span class="sdot connecting" aria-hidden="true"></span>${esc(tx("common.loading", "加载中…"))}</span></article>`
      : `<article class="int-card is-empty-install"><div><h3 class="int-title" style="margin-bottom:4px">${esc(tx("plg.emptyTitle"))}</h3><p class="int-desc" style="margin:0">${esc(tx("plg.emptyDesc"))}</p></div><button type="button" class="btn small" data-plugin-install-open>${INT_ICONS.plus}${esc(tx("plg.installFirstBtn"))}</button></article>`);
    const loadErrHTML = pluginErrors.length ? `<div class="int-modal-alert plg-load-errs" role="alert"><span class="sdot error" aria-hidden="true"></span><div><strong>${esc(tx("plg.loadErrTitle"))}</strong><ul>${pluginErrors.map((e) => `<li><code class="mono">${esc(e.path || e.id || "")}</code> — ${esc(e.error || "")}</li>`).join("")}</ul></div></div>` : "";
    return `<div class="int-sec-bar">
        <div class="int-sec-head-left">
          <h2 class="int-sec-heading">${esc(tx("plg.secLocal"))} <span class="int-sec-count">${esc(String(countLabel))}</span></h2>
          <span class="int-sec-path">~/.collie/plugins/</span>
        </div>
        <div class="plg-auto-upd" title="${esc(autoTip)}">
          <label class="plg-auto-upd-lbl" id="plg-auto-upd-lbl" for="btn-plugin-safe-auto-update">${esc(tx("plg.safeAutoUpdateLabel", "安全补丁自动更新"))}</label>
          <button type="button" class="switch plg-auto-upd-sw" id="btn-plugin-safe-auto-update" role="switch" aria-checked="${autoOn ? "true" : "false"}" aria-labelledby="plg-auto-upd-lbl" aria-description="${esc(autoTip)}" data-plugin-safe-auto-update${plgAutoUpdateSaving ? " disabled" : ""}></button>
        </div>
      </div>
      ${loadErrHTML}
      <section class="int-grid" aria-label="${esc(tx("plg.secLocalAria"))}">${pluginCards}</section>`;
  }
  function patchLocalPluginsSection(body, plg, loading = false) {
    if (!body || __S.view !== "auto" || __S.autoTab !== "integrations" || body._renderedTab !== "integrations" || !body._tabRendered) return false;
    const pSig = plgSig(plg, loading);
    if (pSig === body._pluginsSig) return false;
    const sec = body.querySelector?.("#int-plugins-sec");
    if (!sec) {
      if (__S.intPayload) repaintIntegrationsGrid(true);
      return true;
    }
    sec.innerHTML = localPluginsSectionHTML(plg, loading);
    const acts = body.querySelector?.("#int-intro-acts");
    if (acts) acts.innerHTML = pluginTopBarActionsHTML(plg, loading);
    const stat = body.querySelector?.(".int-summary-stat");
    if (stat && __S.intPayload) stat.textContent = integrationsSummaryText(__S.intPayload, __S.peersPayload, plg, loading);
    body._pluginsSig = pSig;
    return true;
  }
  // local plugins modals
  function findLocalPlugin(id) { return (__S.pluginsPayload?.plugins || []).find((x) => x.id === id) || null; }
  function plgVer(v) { return v ? `v${String(v).replace(/^v/i, "")}` : ""; }
  function plgPath(p) { return p.readonly ? (p.legacy_source || p.install_dir) : p.install_dir; }
  function isPlgModal(k, d) { return !!(intModal?.open && __S.intModalKind === k && __S.intModalDraft === d); }
  function plgAlert(msg, prefix = "", role = "alert") {
    return msg ? `<div class="int-modal-alert" role="${role}"><span class="sdot error" aria-hidden="true"></span><div>${prefix ? `<strong>${esc(prefix)}</strong>` : ""}${esc(msg)}</div></div>` : "";
  }
  function repaintIntegrationsGrid(sig = false) {
    if (__S.view !== "auto" || __S.autoTab !== "integrations" || !__S.intPayload) return;
    const body = $("#auto-body");
    if (!body) return;
    const advOpen = (!sig || body._renderedTab === "integrations") && !!body.querySelector("#int-adv-fold[open]");
    if (sig) {
      body._intSig = JSON.stringify({ r: __S.intPayload, p: __S.peersPayload });
      body._pluginsSig = plgSig(__S.pluginsPayload, false);
    }
    gmKeyed(body, ".int-card", () => {
      body.innerHTML = integrationsHTML(__S.intPayload, __S.peersPayload, __S.pluginsPayload);
      if (advOpen) { const f = body.querySelector("#int-adv-fold"); if (f) f.open = true; }
    }, body._renderedTab === "integrations" && !!body._tabRendered, ".int-foot");
  }
  async function refreshPluginsData(force = true) {
    const gen = ++__S.pluginsFetchGen;
    const r = await api(force ? "/api/super/plugins?refresh=1" : "/api/super/plugins");
    if (gen !== __S.pluginsFetchGen) return __S.pluginsPayload || r;
    __S.pluginsPayload = r;
    if (autoCache.integrations) autoCache.integrations = { ...autoCache.integrations, pluginsData: r };
    renderSidePluginPages();
    repaintIntegrationsGrid(true);
    return r;
  }
  async function togglePluginCard(id, btn) {
    const p = findLocalPlugin(id);
    if (!p || p.readonly || p.state === "connecting") return;
    const on = !p.enabled, act = on ? "start" : "stop", s = p.kind === "service";
    const card = btn?.closest?.(".int-card");
    gmSw(btn, on, 1);
    const prev = [p.state, p.summary, p.enabled];
    p.state = "connecting"; p.enabled = on;
    p.summary = tx(on ? (s ? "plg.togglingStart" : "plg.togglingEnable") : (s ? "plg.togglingStop" : "plg.togglingDisable"));
    if (card) {
      const sd = card.querySelector?.(".sdot"), st = card.querySelector?.(".int-status-txt");
      if (sd) sd.className = "sdot connecting";
      if (st) st.textContent = p.summary;
    } else repaintIntegrationsGrid(false);
    try {
      const res = await api(`/api/super/plugins/${encodeURIComponent(id)}/action`, { body: { action: act } });
      if (res?.plugin && __S.pluginsPayload?.plugins) {
        const i = __S.pluginsPayload.plugins.findIndex((x) => x.id === id);
        if (i >= 0) __S.pluginsPayload.plugins[i] = res.plugin;
        renderSidePluginPages();
      }
      toast(tx(on ? (s ? "plg.startedToast" : "plg.enabledToast") : (s ? "plg.stoppedToast" : "plg.disabledToast"), "", { name: p.name }));
      await refreshPluginsData(false);
    } catch (err) {
      [p.state, p.summary, p.enabled] = prev;
      toast(err.message || tx("common.loadFailed"), "attn");
      await refreshPluginsData(false).catch(() => {});
    }
  }

  const PLG_TAB_ORDER = ["overview", "config", "logs"];
  function syncPluginTabInk({ animate = false } = {}) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "plugin" || !intModal || !intModal.open) return;
    const tabsEl = $("#int-modal-tabs");
    const inkEl = $("#plg-tab-ink");
    const activeBtn = $(`#plg-tab-${d.tab}`);
    if (!tabsEl || tabsEl.hidden || !inkEl || !activeBtn) return;
    const x = activeBtn.offsetLeft || 0;
    const w = activeBtn.offsetWidth || 0;
    if (!w) return;
    d._tabInkSyncedSeq = d._tabInkReqSeq || 0;
    if (!animate || prefersPeerReducedMotion()) {
      tabsEl.classList?.remove("is-ink-anim");
      inkEl.style.transform = `translate3d(${x}px, 0, 0) scaleX(${w})`;
      tabsEl.classList?.add("has-ink");
      requestAnimationFrame(() => requestAnimationFrame(() => {
        if (tabsEl.classList?.contains("has-ink")) {
          tabsEl.classList.add("is-ink-anim");
        }
      }));
      return;
    }
    tabsEl.classList?.add("has-ink", "is-ink-anim");
    inkEl.style.transform = `translate3d(${x}px, 0, 0) scaleX(${w})`;
  }
  function schedulePluginTabInk({ animate = false, preferObserver = false } = {}) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "plugin" || !intModal || !intModal.open) return;
    const req = (d._tabInkReqSeq = (d._tabInkReqSeq || 0) + 1);
    if (plgTabInkRAF && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(plgTabInkRAF);
      plgTabInkRAF = 0;
    }
    const commit = () => {
      plgTabInkRAF = 0;
      if (!intModal?.open || __S.intModalKind !== "plugin" || __S.intModalDraft !== d) return;
      if (d._tabInkSyncedSeq === req) return;
      syncPluginTabInk({ animate });
    };
    if (typeof requestAnimationFrame !== "function") {
      commit();
      return;
    }
    if (preferObserver) {
      plgTabInkRAF = requestAnimationFrame(() => {
        plgTabInkRAF = 0;
        if (!intModal?.open || __S.intModalKind !== "plugin" || __S.intModalDraft !== d) return;
        if (d._tabInkSyncedSeq === req) return;
        syncPluginTabInk({ animate });
      });
      return;
    }
    plgTabInkRAF = requestAnimationFrame(commit);
  }
  function switchPluginTab(next, { focusTab = false } = {}) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "plugin" || !next || d.tab === next) return;
    const prevIdx = PLG_TAB_ORDER.indexOf(d.tab);
    const nextIdx = PLG_TAB_ORDER.indexOf(next);
    const dir = nextIdx >= prevIdx ? 1 : -1;
    if (plgPanelAnim) {
      try { plgPanelAnim.cancel(); } catch {}
      plgPanelAnim = null;
    }
    d.tab = next;
    const bodyEl = $("#int-modal-body");
    if (bodyEl) bodyEl.scrollTop = 0;
    if (next === "config" && !d.cfgDone && !d.cfgLoad) {
      loadPluginConfig(d, { tabSwitched: true, dir });
    } else if (next === "logs" && !d.logDone && !d.logLoad) {
      loadPluginLogs(d, false, { tabSwitched: true, dir });
    } else {
      renderPluginModal({ tabSwitched: true, dir });
    }
    syncPluginTabInk({ animate: true });
    if (focusTab) {
      try { $(`#plg-tab-${next}`)?.focus?.({ preventScroll: true }); } catch {}
    }
  }
  function openPluginModal(id, tab = "overview") {
    const p = findLocalPlugin(id);
    if (!p || !intModal) return;
    resetIntModalChrome();
    intModal.setAttribute("data-modal-kind", "plugin");
    __S.intModalKind = "plugin";
    __S.intModalDraft = {
      id: p.id, p, tab,
      _tabsSig: "",
      cfgLoad: tab === "config",
      logLoad: tab === "logs",
      schema: Array.isArray(p.config_schema) ? p.config_schema : [],
      val: {}, secSet: {}, sec: {}, clr: new Set(), rev: new Set(), ferr: {},
      cfgPath: p.config_path || "", lines: [], src: p.log_source || "", limit: 120, wrap: true, keep: true,
    };
    renderPluginModal();
    if (!intModal.open) intModal.showModal();
    $("#int-modal-body").scrollTop = 0;
    schedulePluginTabInk({ animate: false, preferObserver: true });
    if (tab === "config") loadPluginConfig(__S.intModalDraft, { skipInitialRender: true });
    if (tab === "logs") loadPluginLogs(__S.intModalDraft, false, { skipInitialRender: true });
  }

  async function loadPluginConfig(d, { skipInitialRender = false, tabSwitched = false, dir = 1 } = {}) {
    if (!d || (d.cfgLoad && !skipInitialRender)) return;
    d.cfgLoad = true; d.cfgErr = "";
    if (!skipInitialRender) renderPluginModal({ tabSwitched, dir });
    try {
      const r = await api(`/api/super/plugins/${encodeURIComponent(d.id)}/config`);
      if (!isPlgModal("plugin", d)) return;
      d.schema = Array.isArray(r.schema) ? r.schema : [];
      d.val = r.values && typeof r.values === "object" ? JSON.parse(JSON.stringify(r.values)) : {};
      d.secSet = r.secret_set && typeof r.secret_set === "object" ? { ...r.secret_set } : {};
      d.cfgPath = r.config_path || d.cfgPath;
      d.cfgDone = true;
    } catch (err) { if (isPlgModal("plugin", d)) d.cfgErr = err.message || tx("common.loadFailed"); }
    finally { d.cfgLoad = false; if (isPlgModal("plugin", d)) renderPluginModal(); }
  }

  async function loadPluginLogs(d, silent = false, { skipInitialRender = false, tabSwitched = false, dir = 1 } = {}) {
    if (!d || (d.logLoad && !skipInitialRender)) return;
    d.logLoad = true; d.logErr = "";
    if (!silent && !skipInitialRender) renderPluginModal({ tabSwitched, dir });
    try {
      const r = await api(`/api/super/plugins/${encodeURIComponent(d.id)}/logs?lines=${encodeURIComponent(d.limit)}`);
      if (!isPlgModal("plugin", d)) return;
      d.lines = Array.isArray(r.lines) ? r.lines : [];
      d.src = r.source || d.src;
      d.trunc = !!r.truncated;
      d.logDone = true;
    } catch (err) { if (isPlgModal("plugin", d)) d.logErr = err.message || tx("common.loadFailed"); }
    finally { d.logLoad = false; if (isPlgModal("plugin", d)) renderPluginModal(); }
  }

  function normalizePluginStringListItem(raw, preserveTrailingSpace) {
    const s = String(raw ?? "");
    if (preserveTrailingSpace) {
      return s.replace(/^\s+/, "").replace(/[^\S ]+$/, "");
    }
    return s.trim();
  }

  function normalizePluginStringListValue(raw, preserveTrailingSpace) {
    const src = Array.isArray(raw)
      ? raw
      : (typeof raw === "string" ? raw.replace(/\r\n/g, "\n").split(/[\n,]/) : []);
    const out = [];
    for (const item of src) {
      const v = normalizePluginStringListItem(item, preserveTrailingSpace);
      if (v && !out.includes(v)) out.push(v);
    }
    return out;
  }

  function validatePluginField(f, d) {
    if (!f || f.type === "secret" || f.type === "boolean") return "";
    const raw = d.val[f.key], v = { label: f.label };
    if (f.type === "number") {
      const s = String(raw ?? "").trim();
      if (!s) return f.required ? tx("plg.cfgRequiredErr", "", v) : "";
      const n = Number(s);
      if (!Number.isFinite(n)) return tx("plg.cfgNumErr", "", v);
      if (f.min != null && n < f.min) return tx("plg.cfgMinErr", "", { ...v, min: f.min });
      if (f.max != null && n > f.max) return tx("plg.cfgMaxErr", "", { ...v, max: f.max });
      return "";
    }
    if (f.type === "string_list") {
      const arr = normalizePluginStringListValue(raw, Boolean(f.preserve_trailing_space));
      return f.required && !arr.length ? tx("plg.cfgRequiredErr", "", v) : "";
    }
    return f.required && !String(raw ?? "").trim() ? tx("plg.cfgRequiredErr", "", v) : "";
  }

  function renderPluginModal({ tabSwitched = false, dir = 1 } = {}) {
    if (!intModal || !__S.intModalDraft || __S.intModalKind !== "plugin") return;
    const d = __S.intModalDraft, p = findLocalPlugin(d.id) || d.p;
    if (!p) return;
    d.p = p;
    const st = d.busy ? "connecting" : (p.state || "unconfigured");
    $("#int-modal-icon").innerHTML = pluginIconSVG(p);
    $("#int-modal-title").textContent = p.name;
    $("#int-modal-state").innerHTML = `<span class="sdot ${esc(st)}" aria-hidden="true"></span><span>${esc(d.busy ? tx("plg.st.connecting") : pluginStateLabel(p))}</span>`;
    $("#int-modal-sub").textContent = `${pluginKindLabel(p.kind)} · ${p.readonly ? tx("plg.readonlyPill") : plgVer(p.version)} · ${plgPath(p)}`;

    const tabs = [["overview", "plg.tabOverview"]];
    if (!p.readonly) tabs.push(["config", "plg.tabConfig"]);
    if (p.capabilities?.logs) tabs.push(["logs", "plg.tabLogs"]);
    if (!tabs.some(([id]) => id === d.tab)) d.tab = "overview";
    const tabsEl = $("#int-modal-tabs");
    if (tabsEl) {
      tabsEl.hidden = tabs.length <= 1;
      tabsEl.setAttribute("role", "tablist");
      tabsEl.setAttribute("aria-label", tx("plg.tabsAria"));
      const tabSig = `${curLang()}|${tabs.map(([id]) => id).join(",")}`;
      if (d._tabsSig !== tabSig) {
        d._tabsSig = tabSig;
        tabsEl.classList?.remove("has-ink", "is-ink-anim");
        tabsEl.innerHTML = tabs.map(([id, k]) => `<button type="button" role="tab" id="plg-tab-${id}" tabindex="${d.tab === id ? "0" : "-1"}" aria-selected="${d.tab === id ? "true" : "false"}" data-plg-tab="${id}">${esc(tx(k))}</button>`).join("")
          + `<span class="pm-tab-ink" id="plg-tab-ink" aria-hidden="true"></span>`;
        if (plgTabResizeObserver) {
          try { plgTabResizeObserver.disconnect(); } catch {}
          plgTabResizeObserver = null;
        }
        if (typeof ResizeObserver === "function" && tabs.length > 1) {
          plgTabResizeObserver = new ResizeObserver(() => syncPluginTabInk({ animate: false }));
          try { plgTabResizeObserver.observe(tabsEl); } catch {}
        }
        tabsEl.onclick = (ev) => {
          const next = ev.target.closest("[data-plg-tab]")?.dataset.plgTab;
          if (!next || d.tab === next) return;
          switchPluginTab(next);
        };
        tabsEl.onkeydown = (ev) => {
          const keys = ["ArrowLeft", "ArrowRight", "Home", "End"];
          if (!keys.includes(ev.key) || tabs.length <= 1) return;
          const ids = tabs.map(([id]) => id);
          const idx = Math.max(0, ids.indexOf(d.tab));
          let nextIdx = idx;
          if (ev.key === "ArrowLeft") nextIdx = (idx - 1 + ids.length) % ids.length;
          else if (ev.key === "ArrowRight") nextIdx = (idx + 1) % ids.length;
          else if (ev.key === "Home") nextIdx = 0;
          else if (ev.key === "End") nextIdx = ids.length - 1;
          ev.preventDefault();
          switchPluginTab(ids[nextIdx], { focusTab: true });
        };
      } else {
        for (const [id] of tabs) {
          const btn = $(`#plg-tab-${id}`);
          if (!btn) continue;
          const on = d.tab === id;
          btn.setAttribute("aria-selected", on ? "true" : "false");
          btn.tabIndex = on ? 0 : -1;
        }
      }
    }
    const body = $("#int-modal-body");
    const keepScroll = !tabSwitched && intModal.open ? body.scrollTop : 0;
    if (d.tab === "overview") renderPluginOverviewTab(d, p);
    else if (d.tab === "config") renderPluginConfigTab(d, p);
    else renderPluginLogsTab(d, p);
    body.scrollTop = keepScroll;
    const panelEl = body?.querySelector?.(".plg-panel");
    if (tabSwitched && panelEl && !prefersPeerReducedMotion() && typeof panelEl.animate === "function") {
      if (plgPanelAnim) {
        try { plgPanelAnim.cancel(); } catch {}
      }
      plgPanelAnim = panelEl.animate(
        [
          { opacity: 0, transform: `translate3d(${dir * 4}px, 0, 0)` },
          { opacity: 1, transform: "translate3d(0, 0, 0)" },
        ],
        { duration: 145, easing: "cubic-bezier(0.22, 1, 0.36, 1)" }
      );
      plgPanelAnim.onfinish = () => { plgPanelAnim = null; };
      plgPanelAnim.oncancel = () => { plgPanelAnim = null; };
    }
  }

  function renderPluginOverviewTab(d, p) {
    const run = p.state === "connected", dis = (d.busy || p.state === "connecting") ? "disabled" : "", caps = p.capabilities || {};
    const btns = [];
    if (!p.readonly) {
      if (caps.start && !run) btns.push(`<button type="button" class="btn primary small" data-plg-act="start" ${dis}>${esc(tx("plg.actStart"))}</button>`);
      else if (!caps.start && p.kind !== "service" && !p.enabled) btns.push(`<button type="button" class="btn primary small" data-plg-act="start" ${dis}>${esc(tx("plg.actEnable"))}</button>`);
      if (caps.stop && run) btns.push(`<button type="button" class="btn small" data-plg-act="stop" ${dis}>${esc(tx("plg.actStop"))}</button>`);
      else if (!caps.stop && p.kind !== "service" && p.enabled) btns.push(`<button type="button" class="btn small" data-plg-act="stop" ${dis}>${esc(tx("plg.actDisable"))}</button>`);
      if (caps.restart) btns.push(`<button type="button" class="btn small" data-plg-act="restart" ${dis}>${esc(tx("plg.actRestart"))}</button>`);
    }
    if (caps.check) btns.push(`<button type="button" class="btn small" data-plg-act="check" ${dis}>${esc(tx("plg.actCheck"))}</button>`);
    const webHref = pluginOpenWebHref(p);
    if (webHref && (!d.busy || d.busy === "check") && pluginCanOpenWeb(p)) btns.push(`<a class="btn small plg-web-btn" href="${esc(webHref)}" target="_blank" rel="noopener noreferrer" title="${esc(webHref)}" aria-label="${esc(tx("plg.openWebAria", "打开 {name} 页面", { name: p.name }))}">${esc(tx("plg.openWeb", "打开 ↗"))}</a>`);
    if (p.registered_forge && (__S.intPayload?.integrations || []).some((x) => x.kind === p.id)) btns.push(`<button type="button" class="btn small" data-plg-open-forge>${esc(tx("plg.openForgeConfig"))}</button>`);

    const updDiff = d.upd?.diff || d.upd?.manifest?.diff || null;
    const updDiffHTML = d.upd?.has_update ? pluginDiffListHTML(updDiff) : "";
    const updRisk = !!(d.upd?.has_update && updDiff?.requires_confirmation);
    const upd = d.upd
      ? `<div class="plg-update-box${updDiffHTML || updRisk ? " has-diff" : ""}" role="status"><div class="plg-update-box-head"><div>${esc(d.upd.has_update ? tx("plg.updateFound", "", { latest: d.upd.latest_version, cur: d.upd.current_version }) : tx("plg.updateUpToDate", "", { cur: d.upd.current_version }))}</div>${d.upd.has_update && d.upd.preview_token ? `<button type="button" class="btn primary plg-xs" id="plg-apply-upd" ${d.updApply ? "disabled" : ""}>${esc(tx(d.updApply ? "plg.updating" : (updRisk ? "plg.applyRiskUpdate" : "plg.applyUpdate")))}</button>` : ""}</div>${updRisk ? `<div class="plg-diff-warn-banner"><span class="plg-diff-warn-icon" aria-hidden="true">!</span><span>${esc(tx("plg.diffReviewWarn", "本次更新修改了命令、权限或外部链接，请核对后再确认。"))}</span></div>` : ""}${updDiffHTML}</div>`
      : (p.update_check_error ? `<p class="plg-upd-quiet-note">${esc(tx("plg.updateErrHint", "上次版本检查失败：{err}", { err: p.update_check_error }))}</p>` : "");
    const delDis = d.delBusy ? "disabled" : "";
    const delBox = d.askDel ? `<div class="plg-inline-confirm"><p>${esc(tx("plg.uninstallPrompt", "", { name: p.name, dir: p.install_dir }))}</p><label><input type="checkbox" id="plg-keep-cfg" ${d.keep ? "checked" : ""}> ${esc(tx("plg.keepConfigLabel"))}</label><div class="plg-ctrl-row"><button type="button" class="btn plg-danger-ghost small" id="plg-confirm-del" ${delDis}>${esc(tx(d.delBusy ? "plg.uninstalling" : "plg.confirmUninstall"))}</button><button type="button" class="btn ghost small" id="plg-cancel-del" ${delDis}>${esc(tx("common.cancel"))}</button></div></div>` : "";
    const maint = p.readonly
      ? `<section class="int-sec"><p class="int-field-help">${esc(tx("plg.readonlyNote"))} <code>${esc(plgPath(p))}</code></p></section>`
      : `<section class="int-sec"><h3 class="int-sec-title">${esc(tx("plg.secMaint"))}</h3><div class="plg-ctrl-row">${caps.update ? `<button type="button" class="btn ${p.update_available && !d.upd ? "primary " : ""}small" id="plg-check-upd" ${d.updChk ? "disabled" : ""}>${esc(tx(d.updChk ? "plg.checkingUpdate" : "plg.checkUpdate"))}</button>` : ""}<button type="button" class="btn plg-danger-ghost small" id="plg-ask-del" ${delDis}>${esc(tx("plg.uninstall"))}</button></div>${upd}${delBox}</section>`;
    const metaUpdInfo = pluginUpdateBadgeInfo(p);
    const metaVerHtml = `${esc(p.readonly ? tx("plg.readonlyPill") : plgVer(p.version))}${metaUpdInfo ? ` <span class="plg-upd-pill" title="${esc(metaUpdInfo.title)}"><span class="plg-upd-arrow" aria-hidden="true">↑</span><span>${esc(metaUpdInfo.text)}</span></span>` : ""}`;
    const meta = [
      ["plg.metaKind", `${esc(pluginKindLabel(p.kind))} (<code class="mono">${esc(p.kind)}</code>)`, 0],
      ["plg.metaVersion", metaVerHtml, 1],
      ["plg.metaDir", esc(plgPath(p)), 1],
      ["plg.metaSource", esc(p.source || p.install_dir), 1],
      ["plg.metaManager", esc(p.manager || "-"), 1],
    ].map(([k, v, m]) => `<div class="plg-meta-row"><dt>${esc(tx(k))}</dt><dd${m ? ' class="mono"' : ""}>${v}</dd></div>`).join("");

    const autoStartCtrl = (!p.readonly && p.kind === "service" && caps.start)
      ? `<label class="plg-autostart-toggle"><input type="checkbox" id="plg-autostart-chk" ${p.auto_start ? "checked" : ""} ${d.busy ? "disabled" : ""}> <span>${esc(tx("plg.autoStartLabel", "随 Hub 启动自动拉起服务"))}</span></label>`
      : "";
    const body = $("#int-modal-body"), idEnc = encodeURIComponent(p.id);
    body.innerHTML = `<div class="plg-panel" role="tabpanel" aria-labelledby="plg-tab-overview">${plgAlert(p.state === "error" ? (p.error || p.summary) : "", tx("plg.errBanner"))}${plgAlert(p.duplicate_warning, tx("plg.dupBanner"), "status")}<section class="int-sec"><h3 class="int-sec-title">${esc(tx("plg.secControl"))}</h3><div class="plg-ctrl-row">${btns.join("")}</div>${autoStartCtrl}${p.summary ? `<p class="int-field-help">${esc(tx("plg.curSummary", "", { summary: p.summary }))}</p>` : ""}</section><section class="int-sec"><h3 class="int-sec-title">${esc(tx("plg.secInfo"))}</h3><dl class="plg-meta-list">${meta}</dl></section>${maint}</div>`;
    $("#int-modal-foot").innerHTML = `<span class="int-field-help mono">${esc(p.id)}</span><div class="int-sheet-foot-right"><button type="button" class="btn small" id="plg-done-btn">${esc(tx("plg.done"))}</button></div>`;
    $("#plg-done-btn").onclick = () => closeIntModal("cancel");
    body.onchange = async (ev) => {
      if (ev.target.id === "plg-keep-cfg") {
        d.keep = !!ev.target.checked;
        return;
      }
      if (ev.target.id === "plg-autostart-chk") {
        const nextVal = !!ev.target.checked;
        d.busy = "autostart";
        renderPluginModal();
        try {
          const res = await api(`/api/super/plugins/${idEnc}/autostart`, { body: { auto_start: nextVal } });
          if (res?.plugin) {
            d.p = res.plugin;
            if (__S.pluginsPayload?.plugins) {
              const i = __S.pluginsPayload.plugins.findIndex((x) => x.id === p.id);
              if (i >= 0) __S.pluginsPayload.plugins[i] = res.plugin;
              renderSidePluginPages();
            }
          }
          toast(tx(nextVal ? "plg.autoStartOnToast" : "plg.autoStartOffToast", "", { name: p.name }));
        } catch (err) {
          toast(err.message || tx("common.loadFailed"), "attn");
        } finally {
          d.busy = "";
          if (isPlgModal("plugin", d)) renderPluginModal();
        }
      }
    };
    body.onclick = async (ev) => {
      const b = ev.target.closest("button");
      if (!b || b.disabled) return;
      if (b.dataset.plgAct) {
        const act = b.dataset.plgAct, s = p.kind === "service";
        d.busy = act; renderPluginModal();
        try {
          const res = await api(`/api/super/plugins/${idEnc}/action`, { body: { action: act } });
          if (res?.plugin) {
            d.p = res.plugin;
            if (__S.pluginsPayload?.plugins) {
              const i = __S.pluginsPayload.plugins.findIndex((x) => x.id === p.id);
              if (i >= 0) __S.pluginsPayload.plugins[i] = res.plugin;
              renderSidePluginPages();
            }
          }
          const tk = { start: s ? "plg.startedToast" : "plg.enabledToast", stop: s ? "plg.stoppedToast" : "plg.disabledToast", restart: "plg.restartedToast", check: "plg.checkedToast" }[act];
          toast(tk ? tx(tk, "", { name: p.name }) : tx("plg.done"));
          await refreshPluginsData(false).catch(() => { if (res?.plugin) repaintIntegrationsGrid(false); });
        } catch (err) { toast(err.message || tx("common.loadFailed"), "attn"); }
        finally { d.busy = ""; if (isPlgModal("plugin", d)) renderPluginModal(); }
      } else if (b.hasAttribute("data-plg-open-forge")) openIntModal(p.id);
      else if (b.id === "plg-ask-del") { d.askDel = true; renderPluginModal(); }
      else if (b.id === "plg-cancel-del") { d.askDel = false; renderPluginModal(); }
      else if (b.id === "plg-check-upd") {
        d.updChk = true; d.upd = null; renderPluginModal();
        try { const res = await api(`/api/super/plugins/${idEnc}/update`, { body: { dry_run: true } }); if (isPlgModal("plugin", d)) d.upd = res; }
        catch (err) { toast(err.message || tx("common.loadFailed"), "attn"); }
        finally { d.updChk = false; if (isPlgModal("plugin", d)) renderPluginModal(); }
      } else if (b.id === "plg-apply-upd" && d.upd?.preview_token) {
        d.updApply = true; renderPluginModal();
        try {
          const res = await api(`/api/super/plugins/${idEnc}/update`, { body: { preview_token: d.upd.preview_token } });
          if (!isPlgModal("plugin", d)) return;
          plgBatchPreviewCache = null;
          d.upd = null; if (res?.plugin) d.p = res.plugin;
          toast(tx("plg.updatedToast", "", { name: p.name, ver: res?.plugin?.version || res?.latest_version || p.version }));
          await refreshPluginsData(true);
        } catch (err) { toast(err.message || tx("common.loadFailed"), "attn"); }
        finally { d.updApply = false; if (isPlgModal("plugin", d)) renderPluginModal(); }
      } else if (b.id === "plg-confirm-del") {
        d.delBusy = true; renderPluginModal();
        try {
          await api(`/api/super/plugins/${idEnc}?keep_config=${d.keep ? "1" : "0"}`, { method: "DELETE" });
          toast(tx(d.keep ? "plg.uninstalledKeepToast" : "plg.uninstalledPurgeToast", "", { name: p.name }));
          await closeIntModal("done");
          await refreshPluginsData(true);
        } catch (err) { d.delBusy = false; toast(err.message || tx("common.loadFailed"), "attn"); if (isPlgModal("plugin", d)) renderPluginModal(); }
      }
    };
  }

  function renderPluginConfigTab(d, p) {
    const body = $("#int-modal-body"), noAuto = 'autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false"';
    body.onclick = null; body.onchange = null;
    if (d.cfgLoad && !d.cfgDone) {
      body.innerHTML = `<div class="plg-panel" role="tabpanel" aria-labelledby="plg-tab-config"><div class="int-modal-loading" role="status"><span class="int-spinner" aria-hidden="true"></span><span>${esc(tx("plg.cfgLoading"))}</span></div></div>`;
      $("#int-modal-foot").innerHTML = `<div class="int-sheet-foot-right"><button type="button" class="btn small" id="plg-cfg-cancel">${esc(tx("common.close"))}</button></div>`;
      $("#plg-cfg-cancel").onclick = () => closeIntModal("cancel");
      return;
    }
    const schema = d.schema || [];
    const fields = schema.map((f) => {
      const fid = "plg-cfg-" + String(f.key).replace(/[^A-Za-z0-9_-]/g, "_"), errId = fid + "-err", helpId = fid + "-help";
      const fe = d.ferr[f.key] || "", descBy = [f.help ? helpId : "", fe ? errId : ""].filter(Boolean).join(" ");
      const req = f.required ? ' <span aria-hidden="true">*</span>' : "";
      const eh = `${fe ? `<p class="plg-field-err" id="${esc(errId)}" role="alert">${esc(fe)}</p>` : ""}${f.help ? `<p class="int-field-help" id="${esc(helpId)}">${esc(f.help)}</p>` : ""}`;
      const a11y = `${f.required ? "required" : ""} ${fe ? 'aria-invalid="true"' : ""} ${descBy ? `aria-describedby="${esc(descBy)}"` : ""}`;
      const wrap = (r, c, h = eh) => `<div class="int-field"><label class="int-field-label" for="${esc(fid)}"><span>${esc(f.label)}${req}</span>${r || ""}</label>${c}${h}</div>`;

      if (f.type === "boolean") return `<div class="int-toggle-row"><div class="tl"><b>${esc(f.label)}</b>${f.help ? `<small id="${esc(helpId)}">${esc(f.help)}</small>` : ""}</div><button type="button" class="switch" role="switch" aria-checked="${d.val[f.key] ? "true" : "false"}" aria-label="${esc(f.label)}" data-plg-bool="${esc(f.key)}"></button></div>`;
      if (f.type === "select") {
        const cur = d.val[f.key] ?? "";
        return wrap("", `<select class="plg-sel-in" id="${esc(fid)}" name="${esc(f.key)}" data-plg-val="${esc(f.key)}" ${a11y}>${(f.options || []).map((o) => `<option value="${esc(o.value)}" ${String(cur) === String(o.value) ? "selected" : ""}>${esc(o.label)}</option>`).join("")}</select>`);
      }
      if (f.type === "number") return wrap(f.min != null && f.max != null ? `<span class="opt tnum">${f.min}–${f.max}</span>` : "", `<input class="tnum" id="${esc(fid)}" name="${esc(f.key)}" type="number" inputmode="decimal" ${f.min != null ? `min="${f.min}"` : ""} ${f.max != null ? `max="${f.max}"` : ""} value="${esc(d.val[f.key] ?? "")}" data-plg-val="${esc(f.key)}" ${a11y}>`);
      if (f.type === "string_list") {
        const preserve = Boolean(f.preserve_trailing_space);
        const arr = Array.isArray(d.val[f.key])
          ? d.val[f.key]
          : (typeof d.val[f.key] === "string" ? normalizePluginStringListValue(d.val[f.key], preserve) : []);
        const chipCls = preserve ? "plg-chip-item has-preserve-space" : "plg-chip-item";
        return wrap(`<span class="opt tnum">${esc(tx("plg.cfgItemsCount", "", { n: arr.length }))}</span>`, `${arr.length ? `<div class="plg-chip-list">${arr.map((item, idx) => `<span class="${chipCls}"${preserve ? ' data-preserve-trailing-space="true"' : ""}><span>${esc(item)}</span><button type="button" aria-label="${esc(tx("plg.cfgChipRmAria", "", { item }))}" data-plg-chip-rm="${esc(f.key)}" data-plg-chip-idx="${idx}">×</button></span>`).join("")}</div>` : ""}<div class="int-input-row"><input class="mono" id="${esc(fid)}" type="text" placeholder="${esc(tx("plg.cfgChipPh"))}" data-plg-chip-in="${esc(f.key)}"${preserve ? ' data-preserve-trailing-space="true"' : ""} ${noAuto} enterkeyhint="done" ${fe ? 'aria-invalid="true"' : ""} ${descBy ? `aria-describedby="${esc(descBy)}"` : ""}><button type="button" class="btn small" data-plg-chip-add="${esc(f.key)}">${esc(tx("plg.cfgChipAdd"))}</button></div>`);
      }
      if (f.type === "secret") {
        const isSet = Boolean(d.secSet[f.key]) && !d.clr.has(f.key), nv = d.sec[f.key] || "", rv = d.rev.has(f.key);
        const hl = [f.help || "", f.env ? tx("plg.cfgSecretEnvHint", "", { env: f.env }) : ""].filter(Boolean).join(" · ");
        return wrap(`<span class="plg-secret-pill${isSet ? "" : " is-empty"}">${esc(tx(isSet ? "plg.cfgSecretSet" : "plg.cfgSecretEmpty"))}</span>`, `<div class="int-input-row"><input id="${esc(fid)}" name="${esc(f.key)}" type="${rv ? "text" : "password"}" value="${esc(nv)}" placeholder="${esc(tx(isSet ? "plg.cfgSecretKeepPh" : "plg.cfgSecretNewPh"))}" data-plg-secret="${esc(f.key)}" autocomplete="new-password" autocorrect="off" autocapitalize="none" spellcheck="false" ${hl ? `aria-describedby="${esc(helpId)}"` : ""}>${nv ? `<button type="button" class="btn ghost small" aria-pressed="${rv ? "true" : "false"}" aria-label="${esc(tx(rv ? "plg.cfgSecretHide" : "plg.cfgSecretShow"))}" data-plg-secret-eye="${esc(f.key)}">${esc(tx(rv ? "plg.hide" : "plg.show"))}</button>` : ""}${isSet ? `<button type="button" class="btn ghost small" data-plg-secret-clear="${esc(f.key)}">${esc(tx("plg.cfgSecretClear"))}</button>` : ""}</div>`, hl ? `<p class="int-field-help" id="${esc(helpId)}">${esc(hl)}</p>` : "");
      }
      return wrap("", `<input class="mono" id="${esc(fid)}" name="${esc(f.key)}" type="text" value="${esc(d.val[f.key] ?? "")}" data-plg-val="${esc(f.key)}" ${noAuto} ${a11y}>`);
    }).join("");

    body.innerHTML = `<div class="plg-panel" role="tabpanel" aria-labelledby="plg-tab-config">${plgAlert(d.cfgErr)}<form class="plg-form" id="plg-config-form" novalidate><section class="int-sec">${fields || `<p class="int-field-help">${esc(tx("plg.cfgEmpty"))}</p>`}</section>${schema.length ? `<section class="int-sec"><p class="int-field-help">${tx("plg.cfgFooterNoteHtml", "", { path: esc(d.cfgPath || p.config_path || "config.json") })}</p></section>` : ""}</form></div>`;
    const willRestart = p.kind === "service" && p.state === "connected" && p.capabilities?.restart;
    $("#int-modal-foot").innerHTML = `<button type="button" class="btn ghost small" id="plg-cfg-cancel">${esc(tx("common.cancel"))}</button><div class="int-sheet-foot-right">${schema.length ? `<button type="submit" form="plg-config-form" class="btn primary small" id="plg-cfg-save" ${d.saving ? "disabled" : ""}>${esc(tx(d.saving ? "common.saving" : (willRestart ? "plg.cfgSaveRestart" : "plg.cfgSave")))}</button>` : ""}</div>`;
    $("#plg-cfg-cancel").onclick = () => closeIntModal("cancel");

    const form = $("#plg-config-form");
    const ensureList = (k) => {
      const fld = schema.find((x) => x.key === k);
      if (!Array.isArray(d.val[k])) {
        d.val[k] = typeof d.val[k] === "string" ? normalizePluginStringListValue(d.val[k], Boolean(fld?.preserve_trailing_space)) : [];
      }
      return d.val[k];
    };
    const addChip = (k) => {
      const fld = schema.find((x) => x.key === k);
      const preserve = Boolean(fld?.preserve_trailing_space);
      const inp = form?.querySelector(`[data-plg-chip-in="${CSS.escape(k)}"]`);
      const v = normalizePluginStringListItem(inp?.value || "", preserve);
      if (!v) return;
      const list = ensureList(k);
      if (!list.includes(v)) list.push(v);
      delete d.ferr[k]; renderPluginModal();
      try { $(`[data-plg-chip-in="${CSS.escape(k)}"]`, intModal)?.focus?.({ preventScroll: true }); } catch {}
    };
    form.onclick = (ev) => {
      const b = ev.target.closest("[data-plg-bool],[data-plg-chip-add],[data-plg-chip-rm],[data-plg-secret-eye],[data-plg-secret-clear]");
      if (!b) return;
      if (b.dataset.plgBool) { d.val[b.dataset.plgBool] = !d.val[b.dataset.plgBool]; renderPluginModal(); }
      else if (b.dataset.plgChipAdd) addChip(b.dataset.plgChipAdd);
      else if (b.dataset.plgChipRm) { ensureList(b.dataset.plgChipRm).splice(Number(b.dataset.plgChipIdx), 1); renderPluginModal(); }
      else if (b.dataset.plgSecretEye) { const k = b.dataset.plgSecretEye; d.rev.has(k) ? d.rev.delete(k) : d.rev.add(k); renderPluginModal(); }
      else if (b.dataset.plgSecretClear) { const k = b.dataset.plgSecretClear; d.clr.add(k); delete d.sec[k]; d.rev.delete(k); renderPluginModal(); toast(tx("plg.cfgSecretWillClear")); }
    };
    form.oninput = (ev) => {
      const inp = ev.target;
      if (inp.dataset.plgVal) {
        const k = inp.dataset.plgVal;
        d.val[k] = inp.value;
        if (d.ferr[k] && !validatePluginField(schema.find((x) => x.key === k), d)) { delete d.ferr[k]; inp.removeAttribute("aria-invalid"); $("#" + inp.id + "-err")?.remove(); }
      } else if (inp.dataset.plgSecret) {
        const k = inp.dataset.plgSecret, had = Boolean(d.sec[k]);
        d.sec[k] = inp.value;
        if (inp.value) d.clr.delete(k);
        if (had !== Boolean(inp.value)) {
          const pos = inp.selectionStart; renderPluginModal();
          const ni = $(`[data-plg-secret="${CSS.escape(k)}"]`, intModal);
          if (ni) { try { ni.focus({ preventScroll: true }); ni.setSelectionRange(pos, pos); } catch {} }
        }
      }
    };
    form.onchange = (ev) => { if (ev.target.dataset.plgVal) d.val[ev.target.dataset.plgVal] = ev.target.value; };
    form.addEventListener("focusout", (ev) => {
      const k = ev.target?.dataset?.plgVal;
      if (!k) return;
      const err = validatePluginField(schema.find((x) => x.key === k), d);
      if ((d.ferr[k] || "") !== err) { err ? (d.ferr[k] = err) : delete d.ferr[k]; renderPluginModal(); }
    });
    form.onkeydown = (ev) => {
      if (ev.target.dataset.plgChipIn && ev.key === "Enter" && !ev.isComposing && ev.keyCode !== 229) { ev.preventDefault(); addChip(ev.target.dataset.plgChipIn); }
    };
    form.onsubmit = async (ev) => {
      ev.preventDefault();
      if (d.saving) return;
      let bad = ""; d.ferr = {};
      for (const f of schema) { const err = validatePluginField(f, d); if (err) { d.ferr[f.key] = err; if (!bad) bad = f.key; } }
      if (bad) { renderPluginModal(); $("#plg-cfg-" + String(bad).replace(/[^A-Za-z0-9_-]/g, "_"))?.focus(); return; }
      const values = {}, secrets = {};
      for (const f of schema) {
        if (f.type === "secret") continue;
        if (f.type === "number") { const s = String(d.val[f.key] ?? "").trim(); if (s !== "") values[f.key] = Number(s); }
        else if (f.type === "string_list") values[f.key] = normalizePluginStringListValue(d.val[f.key], Boolean(f.preserve_trailing_space));
        else values[f.key] = d.val[f.key];
      }
      for (const [k, v] of Object.entries(d.sec)) { if (String(v || "").trim()) secrets[k] = String(v).trim(); }
      d.saving = true; d.cfgErr = ""; renderPluginModal();
      try {
        const r = await api(`/api/super/plugins/${encodeURIComponent(p.id)}/config`, { body: { values, secrets, clear_secrets: Array.from(d.clr), apply_restart: willRestart } });
        if (!isPlgModal("plugin", d)) return;
        if (Array.isArray(r.schema)) d.schema = r.schema;
        d.val = r.values || values; d.secSet = r.secret_set || d.secSet;
        d.sec = {}; d.clr = new Set(); d.rev = new Set();
        if (r.plugin) d.p = r.plugin;
        toast(tx(willRestart ? "plg.cfgSavedRestartToast" : "plg.cfgSavedToast"));
        await refreshPluginsData(false);
      } catch (err) { d.cfgErr = err.message || tx("common.loadFailed"); }
      finally { d.saving = false; if (isPlgModal("plugin", d)) renderPluginModal(); }
    };
  }

  function renderPluginLogsTab(d, p) {
    const body = $("#int-modal-body"), content = d.logLoad && !d.logDone ? tx("plg.logsLoading") : (d.lines.length ? d.lines.join("\n") : tx("plg.logsEmpty"));
    body.innerHTML = `<div class="plg-panel" role="tabpanel" aria-labelledby="plg-tab-logs">${plgAlert(d.logErr)}<div class="plg-log-bar"><div class="plg-log-bar-left"><span>${esc(tx("plg.logsRecent"))}</span><select class="plg-sel-in" id="plg-log-limit" aria-label="${esc(tx("plg.logsLinesAria"))}">${[50, 120, 300].map((n) => `<option value="${n}" ${d.limit === n ? "selected" : ""}>${esc(tx("plg.logsLinesOpt", "", { n }))}</option>`).join("")}</select></div><div class="plg-log-bar-right"><button type="button" class="btn plg-xs${d.wrap ? " is-on" : ""}" id="plg-log-wrap" aria-pressed="${d.wrap ? "true" : "false"}">${esc(tx("plg.logsWrap"))}</button><button type="button" class="btn plg-xs" id="plg-log-copy">${esc(tx("common.copy"))}</button><button type="button" class="btn plg-xs" id="plg-log-refresh" ${d.logLoad ? "disabled" : ""}>${esc(tx("plg.logsRefresh"))}</button></div></div><pre class="plg-log-box${d.wrap ? " is-wrap" : ""}" id="plg-log-pre">${esc(content)}</pre><div class="plg-log-foot"><span class="mono" style="overflow-wrap:anywhere">${esc(d.src || p.log_source || "stdout")}</span><span>${esc(tx(d.trunc ? "plg.logsTruncated" : "plg.logsRedacted"))}</span></div></div>`;
    $("#int-modal-foot").innerHTML = `<span class="int-field-help tnum">${esc(tx("plg.logsCount", "", { n: d.lines.length }))}</span><div class="int-sheet-foot-right"><button type="button" class="btn small" id="plg-log-close">${esc(tx("common.close"))}</button></div>`;
    $("#plg-log-close").onclick = () => closeIntModal("cancel");
    body.onchange = (ev) => { if (ev.target.id === "plg-log-limit") { d.limit = Number(ev.target.value) || 120; loadPluginLogs(d); } };
    body.onclick = async (ev) => {
      const id = ev.target.closest("button")?.id;
      if (id === "plg-log-wrap") { d.wrap = !d.wrap; renderPluginModal(); }
      else if (id === "plg-log-copy") { const ok = await copyText($("#plg-log-pre")?.textContent || ""); toast(tx(ok ? "plg.logsCopied" : "common.copyFailed"), ok ? "" : "attn"); }
      else if (id === "plg-log-refresh") { await loadPluginLogs(d); if (!d.logErr) toast(tx("plg.logsRefreshed")); }
    };
  }

  function openPluginInstallModal() {
    if (!intModal) return;
    resetIntModalChrome();
    intModal.setAttribute("data-modal-kind", "plugin-install");
    const tabsEl = $("#int-modal-tabs");
    if (tabsEl) { tabsEl.hidden = true; tabsEl.innerHTML = ""; }
    __S.intModalKind = "plugin-install";
    __S.intModalDraft = { step: 1, source: "", ref: "", sel: new Set() };
    renderPluginInstallModal();
    if (!intModal.open) intModal.showModal();
    $("#int-modal-body").scrollTop = 0;
    try { $("#plg-inst-source")?.focus?.({ preventScroll: true }); } catch {}
  }

  function renderPluginInstallModal(focusHeading = false) {
    if (!intModal || !__S.intModalDraft || __S.intModalKind !== "plugin-install") return;
    const d = __S.intModalDraft, body = $("#int-modal-body"), noAuto = 'autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false"';
    const keepScroll = !focusHeading && intModal.open ? body.scrollTop : 0;
    body.onclick = null; body.onchange = null;
    $("#int-modal-icon").innerHTML = INT_ICONS.download;
    $("#int-modal-state").innerHTML = "";
    if (d.step === 1) {
      $("#int-modal-title").textContent = tx("plg.instTitle1");
      $("#int-modal-sub").textContent = tx("plg.instSub1");
      body.innerHTML = `${plgAlert(d.perr)}<form class="plg-form" id="plg-inst-form" novalidate><div class="int-field"><label class="int-field-label" for="plg-inst-source"><span>${esc(tx("plg.instSourceLabel"))}</span><span class="opt">${esc(tx("plg.instSourceOpt"))}</span></label><input class="mono" id="plg-inst-source" name="source" type="text" required value="${esc(d.source)}" placeholder="${esc(tx("plg.instSourcePh"))}" ${noAuto} enterkeyhint="next" ${d.serr ? 'aria-invalid="true" aria-describedby="plg-inst-source-err"' : ""}>${d.serr ? `<p class="plg-field-err" id="plg-inst-source-err" role="alert">${esc(d.serr)}</p>` : ""}</div><div class="int-field"><label class="int-field-label" for="plg-inst-ref"><span>${esc(tx("plg.instRefLabel"))}</span><span class="opt">${esc(tx("common.optional"))}</span></label><input class="mono" id="plg-inst-ref" name="ref" type="text" value="${esc(d.ref)}" placeholder="${esc(tx("plg.instRefPh"))}" ${noAuto} enterkeyhint="done"></div><div class="plg-trust-banner">${tx("plg.instBoundaryHtml")}</div></form>`;
      $("#int-modal-foot").innerHTML = `<button type="button" class="btn ghost small" id="plg-inst-cancel">${esc(tx("common.cancel"))}</button><div class="int-sheet-foot-right"><button type="submit" form="plg-inst-form" class="btn primary small" id="plg-inst-preview-btn" ${d.pbusy ? "disabled" : ""}>${esc(tx(d.pbusy ? "plg.instPreviewing" : "plg.instPreviewBtn"))}</button></div>`;
      $("#plg-inst-cancel").onclick = () => closeIntModal("cancel");
      const form = $("#plg-inst-form");
      form.oninput = (ev) => {
        if (ev.target.id === "plg-inst-source") { d.source = ev.target.value; if (d.serr) { d.serr = ""; ev.target.removeAttribute("aria-invalid"); $("#plg-inst-source-err")?.remove(); } }
        else if (ev.target.id === "plg-inst-ref") d.ref = ev.target.value;
      };
      form.onsubmit = async (ev) => {
        ev.preventDefault();
        if (d.pbusy) return;
        const src = String(d.source || "").trim();
        if (!src || /^(?:http:\/\/|file:\/\/|ext::|ftp:\/\/|git:\/\/|-)/i.test(src)) {
          d.serr = tx(!src ? "plg.instSourceErr" : "plg.instSourceProtoErr");
          renderPluginInstallModal(); $("#plg-inst-source")?.focus(); return;
        }
        d.pbusy = true; d.perr = ""; d.serr = ""; renderPluginInstallModal();
        try {
          const res = await api("/api/super/plugins/install/preview", { body: { source: src, ref: String(d.ref || "").trim() } });
          if (!isPlgModal("plugin-install", d)) return;
          d.pv = res; d.sel = new Set((res.plugins || []).map((x) => x.id)); d.step = 2; d.pbusy = false;
          renderPluginInstallModal(true); body.scrollTop = 0;
        } catch (err) {
          if (!isPlgModal("plugin-install", d)) return;
          d.pbusy = false; d.perr = err.message || tx("common.loadFailed"); renderPluginInstallModal();
        }
      };
    } else {
      const pv = d.pv || { source_type: "local", commit: "", plugins: [] }, items = Array.isArray(pv.plugins) ? pv.plugins : [], multi = items.length > 1;
      $("#int-modal-title").textContent = tx("plg.instTitle2");
      $("#int-modal-sub").textContent = tx("plg.instSub2", "", {
        type: pluginSourceTypeLabel(pv.source_type),
        commit: pv.resolved_ref && pv.commit ? `${pv.resolved_ref} @ ${pv.commit}` : (pv.commit || pv.resolved_ref || "-"),
      });
      const cards = items.map((item) => {
        const ce = Object.entries(item.commands || {});
        const rows = ce.length ? ce.map(([k, argv]) => `<div class="plg-cmd-row"><span>${esc(k)}</span><code>${esc((Array.isArray(argv) ? argv : []).join(" "))}</code></div>`).join("") : `<p class="int-field-help">${esc(tx("plg.instNoCmds"))}</p>`;
        return `<div class="plg-audit-card"><div class="plg-audit-head">${multi ? `<input type="checkbox" data-plg-inst-pick="${esc(item.id)}" ${d.sel.has(item.id) ? "checked" : ""} aria-label="${esc(tx("plg.instPickAria", "", { name: item.name }))}">` : ""}<div style="min-width:0;flex:1"><div class="plg-audit-title"><span>${esc(item.name)}</span><span class="int-kind-tag">${esc(pluginKindLabel(item.kind))}</span><span class="int-sub-txt mono" style="font-weight:400">${esc(plgVer(item.version))}</span>${item.already_installed ? `<span class="int-kind-tag is-warn">${esc(tx("plg.instUpgradeBadge"))}</span>` : ""}</div><p class="plg-audit-desc">${esc(item.description || "")}</p><p class="int-field-help mono" style="margin-top:4px">${esc(tx("plg.instTargetDir", "", { dir: item.target_dir }))}</p></div></div><div class="plg-cmd-audit" aria-label="${esc(tx("plg.instCmdAuditAria"))}">${rows}</div></div>`;
      }).join("");
      body.innerHTML = `${plgAlert(d.perr)}${cards}<div class="plg-trust-banner">${tx("plg.instTrustHtml")}</div>`;
      const n = d.sel.size;
      const lbl = d.ibusy ? tx("plg.instInstalling") : (multi ? tx("plg.instConfirmBtnN", "", { n }) : tx("plg.instConfirmBtn"));
      $("#int-modal-foot").innerHTML = `<button type="button" class="btn ghost small" id="plg-inst-back" ${d.ibusy ? "disabled" : ""}>${esc(tx("plg.instBackBtn"))}</button><div class="int-sheet-foot-right"><button type="button" class="btn primary small" id="plg-inst-confirm" ${!n || d.ibusy ? "disabled" : ""}>${esc(lbl)}</button></div>`;
      $("#plg-inst-back").onclick = () => { d.step = 1; d.perr = ""; renderPluginInstallModal(true); body.scrollTop = 0; };
      body.onchange = (ev) => { const id = ev.target.dataset.plgInstPick; if (id) { ev.target.checked ? d.sel.add(id) : d.sel.delete(id); renderPluginInstallModal(); } };
      $("#plg-inst-confirm").onclick = async () => {
        if (d.ibusy || !d.sel.size || !pv.preview_token) return;
        d.ibusy = true; d.perr = ""; renderPluginInstallModal();
        try {
          const res = await api("/api/super/plugins/install", { body: { preview_token: pv.preview_token, selected_ids: Array.from(d.sel) } });
          const names = (res?.plugins || []).map((x) => x.name).join(", ") || Array.from(d.sel).join(", ");
          toast(tx("plg.instDoneToast", "", { names }));
          await closeIntModal("done");
          await refreshPluginsData(true);
        } catch (err) {
          if (!isPlgModal("plugin-install", d)) return;
          d.ibusy = false; d.perr = err.message || tx("common.loadFailed"); renderPluginInstallModal();
        }
      };
    }
    body.scrollTop = keepScroll;
    if (focusHeading) { try { $("#int-modal-title")?.focus?.({ preventScroll: true }); } catch {} }
  }

  function syncPluginTopBarActionsDOM() {
    if (__S.view !== "auto" || __S.autoTab !== "integrations") return;
    const acts = $("#auto-body")?.querySelector?.("#int-intro-acts");
    if (acts) acts.innerHTML = pluginTopBarActionsHTML(__S.pluginsPayload, !__S.pluginsPayload && !!__S.pluginsFetchPromise);
  }

  async function togglePluginSafeAutoUpdate(btn) {
    if (plgAutoUpdateSaving) return;
    const prev = pluginSafeAutoUpdateEnabled();
    const next = !prev;
    plgAutoUpdateSaving = true;
    if (btn) {
      btn.disabled = true;
      gmSw(btn, next, 1);
    }
    try {
      const res = await patchHubSettings({ plugin_safe_auto_update: next });
      const saved = res?.settings && typeof res.settings.plugin_safe_auto_update === "boolean"
        ? res.settings.plugin_safe_auto_update
        : next;
      if (res) cacheSettingsData(res, true);
      if (__S.pluginsPayload && typeof __S.pluginsPayload === "object") {
        __S.pluginsPayload = {
          ...__S.pluginsPayload,
          safe_auto_update: saved,
          summary: __S.pluginsPayload.summary ? { ...__S.pluginsPayload.summary, safe_auto_update: saved } : __S.pluginsPayload.summary,
        };
        if (autoCache.integrations) autoCache.integrations = { ...autoCache.integrations, pluginsData: __S.pluginsPayload };
      }
      if (__S.sup?.plugins_summary && typeof __S.sup.plugins_summary === "object") {
        __S.sup.plugins_summary.safe_auto_update = saved;
      }
      if (btn) btn.setAttribute("aria-checked", saved ? "true" : "false");
      toast(saved
        ? tx("plg.safeAutoUpdateOnToast", "已开启安全补丁自动更新（仅无权限或命令变更且空闲时生效）")
        : tx("plg.safeAutoUpdateOffToast", "已关闭安全补丁自动更新"));
    } catch (err) {
      if (btn) gmSw(btn, prev, 0);
      toast(err.message || tx("common.saveFailed", "保存失败"), "attn");
    } finally {
      plgAutoUpdateSaving = false;
      if (btn) btn.disabled = false;
      const body = $("#auto-body");
      if (body && __S.view === "auto" && __S.autoTab === "integrations") {
        patchLocalPluginsSection(body, __S.pluginsPayload, !__S.pluginsPayload && !!__S.pluginsFetchPromise);
      }
    }
  }

  async function checkAllPluginUpdates() {
    if (plgBatchChecking) return;
    plgBatchChecking = true;
    syncPluginTopBarActionsDOM();
    try {
      const res = await api("/api/super/plugins/update", { body: { dry_run: true } });
      plgBatchPreviewCache = { resp: res, at: Date.now() };
      await refreshPluginsData(false).catch(() => {});
      const avail = Number(res?.summary?.update_available) || 0;
      const failed = (Number(res?.summary?.failed) || 0) + (Array.isArray(res?.errors) ? res.errors.length : 0);
      if (avail > 0) {
        toast(tx("plg.checkAllFoundToast", "发现 {n} 个插件可更新", { n: avail }));
      } else if (failed > 0) {
        toast(tx("plg.checkAllPartialErrToast", "检查完成：暂无更新，{failed} 项检查失败", { failed }), "attn");
      } else {
        toast(tx("plg.checkAllUpToDateToast", "所有已托管插件均为最新版本"));
      }
    } catch (err) {
      toast(err.message || tx("common.loadFailed"), "attn");
    } finally {
      plgBatchChecking = false;
      syncPluginTopBarActionsDOM();
    }
  }

  async function fetchBatchUpdatePreview(d, forceFresh = false) {
    if (!d) return;
    const cached = !forceFresh && plgBatchPreviewCache && (Date.now() - plgBatchPreviewCache.at < 150000) ? plgBatchPreviewCache.resp : null;
    if (cached && cached.preview_token && (Number(cached.summary?.update_available) || 0) > 0) {
      d.pv = cached;
      d.sel = new Set((cached.items || []).filter((x) => x.status === "update_available").map((x) => x.id));
      d.loading = false;
      d.err = "";
      renderPluginBatchUpdateModal(true);
      return;
    }
    d.loading = true;
    d.err = "";
    d.result = null;
    renderPluginBatchUpdateModal();
    try {
      const res = await api("/api/super/plugins/update", { body: { dry_run: true } });
      plgBatchPreviewCache = { resp: res, at: Date.now() };
      if (!isPlgModal("plugin-update-all", d)) return;
      d.pv = res;
      d.sel = new Set((res.items || []).filter((x) => x.status === "update_available").map((x) => x.id));
      d.loading = false;
      renderPluginBatchUpdateModal(true);
      refreshPluginsData(false).catch(() => {});
    } catch (err) {
      if (!isPlgModal("plugin-update-all", d)) return;
      d.loading = false;
      d.err = err.message || tx("common.loadFailed");
      renderPluginBatchUpdateModal();
    }
  }

  function openPluginBatchUpdateModal() {
    if (!intModal) return;
    resetIntModalChrome();
    intModal.setAttribute("data-modal-kind", "plugin-update-all");
    const tabsEl = $("#int-modal-tabs");
    if (tabsEl) { tabsEl.hidden = true; tabsEl.innerHTML = ""; }
    __S.intModalKind = "plugin-update-all";
    __S.intModalDraft = { loading: true, applying: false, pv: null, result: null, err: "", sel: new Set() };
    renderPluginBatchUpdateModal();
    if (!intModal.open) intModal.showModal();
    $("#int-modal-body").scrollTop = 0;
    fetchBatchUpdatePreview(__S.intModalDraft, false);
  }

  function renderPluginBatchUpdateModal(focusHeading = false) {
    if (!intModal || !__S.intModalDraft || __S.intModalKind !== "plugin-update-all") return;
    const d = __S.intModalDraft, body = $("#int-modal-body");
    const keepScroll = !focusHeading && intModal.open ? body.scrollTop : 0;
    body.onclick = null; body.onchange = null;
    $("#int-modal-icon").innerHTML = INT_ICONS.arrowUp;
    $("#int-modal-state").innerHTML = "";
    $("#int-modal-title").textContent = tx("plg.batchTitle", "更新本地插件");

    if (d.loading) {
      $("#int-modal-sub").textContent = tx("plg.batchSubLoading", "只读预检上游清单与差异，不执行任何脚本…");
      body.innerHTML = `<div class="int-modal-loading" aria-busy="true"><span class="int-spinner" aria-hidden="true"></span><span>${esc(tx("plg.batchLoading", "正在只读预检各插件更新与权限差异…"))}</span></div>`;
      $("#int-modal-foot").innerHTML = `<button type="button" class="btn ghost small" id="plg-upd-cancel">${esc(tx("common.cancel"))}</button>`;
      $("#plg-upd-cancel").onclick = () => closeIntModal("cancel");
      return;
    }

    if (d.result) {
      const r = d.result;
      const rItems = Array.isArray(r.items) ? r.items : [];
      const updatedItems = rItems.filter((x) => x.status === "updated");
      const failedItems = rItems.filter((x) => x.status === "failed");
      $("#int-modal-sub").textContent = tx("plg.batchSubDone", "已更新 {updated} 项 · {failed} 项失败", { updated: updatedItems.length, failed: failedItems.length });
      const cards = [...updatedItems, ...failedItems].map((it) => {
        const ok = it.status === "updated";
        return `<div class="plg-audit-card"><div class="plg-audit-head"><div style="min-width:0;flex:1"><div class="plg-audit-title"><span>${esc(it.name || it.id)}</span><span class="plg-upd-result-badge ${ok ? "is-ok" : "is-err"}">${esc(tx(ok ? "plg.batchUpdatedBadge" : "plg.batchFailedBadge", ok ? "已更新" : "失败"))}</span><span class="plg-upd-ver-delta">${esc(formatPluginVersionDelta(it.current_version, it.latest_version, it.current_commit, it.latest_commit))}</span></div>${!ok && it.error ? `<p class="plg-field-err" role="alert">${esc(it.error)}</p>` : ""}</div></div></div>`;
      }).join("");
      const warn = failedItems.length
        ? `<div class="int-modal-alert" role="alert"><span class="sdot error" aria-hidden="true"></span><div><strong>${esc(tx("plg.batchResultFailedTitle", "以下插件更新失败（已保留原有版本回滚保护）："))}</strong></div></div>`
        : "";
      body.innerHTML = `${warn}${cards}`;
      $("#int-modal-foot").innerHTML = `<div class="int-sheet-foot-right" style="margin-left:auto"><button type="button" class="btn primary small" id="plg-upd-close">${esc(tx("plg.done"))}</button></div>`;
      $("#plg-upd-close").onclick = () => closeIntModal("done");
      body.scrollTop = keepScroll;
      if (focusHeading) { try { $("#int-modal-title")?.focus?.({ preventScroll: true }); } catch {} }
      return;
    }

    const pv = d.pv || { items: [], errors: [], summary: {} };
    const items = Array.isArray(pv.items) ? pv.items : [];
    const pending = items.filter((x) => x.status === "update_available");
    const failed = items.filter((x) => x.status === "failed");
    const upToDate = items.filter((x) => x.status === "up_to_date").length;
    const skipped = items.filter((x) => x.status === "skipped").length;
    const otherCount = skipped + failed.length;
    $("#int-modal-sub").textContent = otherCount > 0
      ? tx("plg.batchSubSummaryMore", "发现 {avail} 项可更新 · {up} 项已是最新 · {other} 项跳过/失败", { avail: pending.length, up: upToDate, other: otherCount })
      : tx("plg.batchSubSummary", "发现 {avail} 项可更新 · {up} 项已是最新", { avail: pending.length, up: upToDate });

    const selectedPending = pending.filter((x) => d.sel.has(x.id));
    const hasRiskySelected = selectedPending.some((x) => !!(x.diff?.requires_confirmation || x.manifest?.diff?.requires_confirmation));

    const warnBanner = hasRiskySelected
      ? `<div class="plg-diff-warn-banner"><span class="plg-diff-warn-icon" aria-hidden="true">!</span><span>${esc(tx("plg.batchConfirmWarn", "以下更新包含命令、权限或外部链接变更，请逐项核对差异后再手动确认。"))}</span></div>`
      : "";

    const pendingCards = pending.map((it) => {
      const diff = it.diff || it.manifest?.diff || null;
      const diffHTML = pluginDiffListHTML(diff);
      const pickId = "plg-upd-pick-" + String(it.id).replace(/[^A-Za-z0-9_-]/g, "_");
      const srcHint = [it.source || "", it.ref || ""].filter(Boolean).join(" · ");
      const compatWarn = it.manifest?.compat && it.manifest.compat.compatible === false
        ? `<p class="plg-field-err">${esc(tx("plg.batchCompatWarn", "兼容性提示：目标版本可能不满足当前环境前置条件，请谨慎更新。"))}</p>`
        : "";
      return `<div class="plg-audit-card"><div class="plg-audit-head"><input type="checkbox" id="${esc(pickId)}" data-plg-upd-pick="${esc(it.id)}" ${d.sel.has(it.id) ? "checked" : ""} ${d.applying ? "disabled" : ""} aria-label="${esc(tx("plg.batchPickAria", "选择更新 {name}", { name: it.name || it.id }))}"><div style="min-width:0;flex:1"><div class="plg-audit-title"><label class="plg-upd-pick-label" for="${esc(pickId)}"><span>${esc(it.name || it.id)}</span></label>${it.kind ? `<span class="int-kind-tag">${esc(pluginKindLabel(it.kind))}</span>` : ""}<span class="plg-upd-ver-delta">${esc(formatPluginVersionDelta(it.current_version, it.latest_version, it.current_commit, it.latest_commit))}</span></div>${srcHint ? `<p class="int-field-help mono" style="margin-top:3px;overflow-wrap:anywhere">${esc(srcHint)}</p>` : ""}${compatWarn}</div></div>${diffHTML || `<p class="plg-upd-quiet-note">${esc(tx("plg.batchNoRiskyDiff", "仅版本或代码更新，未变更声明命令、权限或外部链接。"))}</p>`}</div>`;
    }).join("");

    const failAlert = failed.length
      ? `<div class="int-modal-alert" role="alert"><span class="sdot error" aria-hidden="true"></span><div><strong>${esc(tx("plg.batchFailedTitle", "以下插件检查失败（其余插件可正常更新）："))}</strong><ul>${failed.map((x) => `<li><code class="mono">${esc(x.id)}</code> — ${esc(x.error || "")}</li>`).join("")}</ul></div></div>`
      : "";
    const emptyNote = !pending.length && !d.err
      ? `<p class="int-field-help">${esc(tx("plg.batchEmpty", "当前所有已托管插件均为最新版本。"))}</p>`
      : "";
    const skipNote = (upToDate > 0 || skipped > 0) && pending.length > 0
      ? `<p class="plg-upd-quiet-note">${esc(tx("plg.batchSkippedNote", "另有 {up} 项已是最新，{skip} 项未记录来源已跳过。", { up: upToDate, skip: skipped }))}</p>`
      : "";

    body.innerHTML = `${plgAlert(d.err)}${warnBanner}${pendingCards}${emptyNote}${failAlert}${skipNote}`;

    const n = selectedPending.length;
    const confirmLbl = d.applying
      ? tx("plg.updating", "更新中…")
      : (hasRiskySelected
        ? tx("plg.batchConfirmRiskBtnN", "接受变更并更新 ({n})", { n })
        : tx("plg.batchConfirmBtnN", "确认更新 ({n})", { n }));
    const rightBtns = pending.length && pv.preview_token
      ? `<button type="button" class="btn ghost small" id="plg-upd-recheck" ${d.applying ? "disabled" : ""}>${esc(tx("plg.batchRecheck", "重新预检"))}</button><button type="button" class="btn primary small" id="plg-upd-confirm" ${!n || d.applying ? "disabled" : ""}>${esc(confirmLbl)}</button>`
      : `<button type="button" class="btn small" id="plg-upd-recheck">${esc(tx("plg.batchRecheck", "重新预检"))}</button>`;
    $("#int-modal-foot").innerHTML = `<button type="button" class="btn ghost small" id="plg-upd-cancel" ${d.applying ? "disabled" : ""}>${esc(tx("common.cancel"))}</button><div class="int-sheet-foot-right">${rightBtns}</div>`;

    $("#plg-upd-cancel").onclick = () => closeIntModal("cancel");
    $("#plg-upd-recheck").onclick = () => fetchBatchUpdatePreview(d, true);
    body.onchange = (ev) => {
      const id = ev.target?.dataset?.plgUpdPick;
      if (!id) return;
      ev.target.checked ? d.sel.add(id) : d.sel.delete(id);
      renderPluginBatchUpdateModal();
    };
    const confirmBtn = $("#plg-upd-confirm");
    if (confirmBtn) {
      confirmBtn.onclick = async () => {
        if (d.applying || !n || !pv.preview_token) return;
        d.applying = true;
        d.err = "";
        renderPluginBatchUpdateModal();
        try {
          const res = await api("/api/super/plugins/update", {
            body: { preview_token: pv.preview_token, selected_ids: Array.from(d.sel) },
          });
          plgBatchPreviewCache = null;
          if (!isPlgModal("plugin-update-all", d)) return;
          d.applying = false;
          const okCount = Number(res?.summary?.updated) || 0;
          const failCount = Number(res?.summary?.failed) || 0;
          if (failCount > 0) {
            d.result = res;
            toast(tx("plg.batchPartialToast", "已更新 {ok} 个插件，{fail} 个失败", { ok: okCount, fail: failCount }), "attn");
            renderPluginBatchUpdateModal(true);
            refreshPluginsData(true).catch(() => {});
          } else {
            toast(tx("plg.batchDoneToast", "已更新 {n} 个本地插件", { n: okCount || n }));
            await closeIntModal("done");
            await refreshPluginsData(true);
          }
        } catch (err) {
          plgBatchPreviewCache = null;
          if (!isPlgModal("plugin-update-all", d)) return;
          d.applying = false;
          d.err = err.message || tx("common.loadFailed");
          renderPluginBatchUpdateModal();
        }
      };
    }
    body.scrollTop = keepScroll;
    if (focusHeading) { try { $("#int-modal-title")?.focus?.({ preventScroll: true }); } catch {} }
  }
  // ───────────────────────────── Peer Hub controlled inbox modal (permanent QR card, /join/# & approval flow)

  function peerInviteJoinURL(inv) {
    if (!inv) return "";
    if (inv.join_url) return String(inv.join_url).trim();
    const code = String(inv.invite_code || "").trim();
    if (code.startsWith(PEER_INVITE_V2_PREFIX)) {
      const payload = code.slice(PEER_INVITE_V2_PREFIX.length).replace(/=+$/, "");
      return payload ? PEER_JOIN_BASE + "2." + payload : "";
    }
    if (code.startsWith(PEER_INVITE_V1_PREFIX)) {
      const payload = code.slice(PEER_INVITE_V1_PREFIX.length).replace(/=+$/, "");
      return payload ? PEER_JOIN_BASE + payload : "";
    }
    return "";
  }

  let cachedPeerInvite = null;
  function peerCommandText(inv) {
    const code = String(inv?.invite_code || "").trim();
    if (!code) return "";
    return tx("peer.cmdText", "帮我加这个好狗友：{code}", { code });
  }
  function getUsableCachedPeerInvite(draft, data) {
    const cand = draft?.invite || cachedPeerInvite;
    if (!cand?.invite_code) return null;
    // Never reuse a card cached before loopback-only generation was blocked.
    if (peerAddrsLoopbackOnly(cand.addrs)) return null;
    if (data?.hub_id && cand.hub_id && cand.hub_id !== data.hub_id) return null;
    if (data?.hub_name && cand.hub_name && cand.hub_name !== data.hub_name) return null;
    return cand;
  }
  function openPeerCardForRepair(draft) {
    const revealAdv = () => {
      const det = $("#peer-adv-details");
      if (det) det.open = true;
    };
    if (draft && intModal?.open && __S.intModalKind === "peers" && __S.intModalDraft === draft) {
      switchPeerTab("card");
      revealAdv();
      return;
    }
    openPeerModal("card", { refresh: true }).then(() => revealAdv());
  }

  function peerShareText(inv, fallbackName = tx("peer.myCollie", "我的 Collie")) {
    const joinUrl = peerInviteJoinURL(inv);
    const name = inv?.hub_name || fallbackName || tx("peer.myCollie", "我的 Collie");
    if (!joinUrl) return inv?.invite_code || "";
    return tx("peer.shareText", "「{name}」邀请你成为好狗友，点击链接即可发起申请：\n{url}", { name, url: joinUrl });
  }

  function parsePeerInviteClient(raw, selfHubId = "") {
    const trimmed = String(raw || "").trim();
    if (!trimmed) return null;
    const s = extractPeerInviteCode(trimmed);
    const isV2 = s.startsWith(PEER_INVITE_V2_PREFIX);
    const isV1 = !isV2 && s.startsWith(PEER_INVITE_V1_PREFIX);
    if (!isV2 && !isV1) return { error: tx("peer.parseErrFormat", "请粘贴狗友分享链接（/join/#...）或 {prefix}... 邀请码", { prefix: PEER_INVITE_V2_PREFIX }) };
    const prefix = isV2 ? PEER_INVITE_V2_PREFIX : PEER_INVITE_V1_PREFIX;
    const b64 = s.slice(prefix.length).trim().replace(/-/g, "+").replace(/_/g, "/");
    if (!b64) return { error: tx("peer.parseErrEmpty", "邀请码内容为空") };
    try {
      const padded = b64 + "=".repeat((4 - (b64.length % 4)) % 4);
      const bin = atob(padded);
      const bytes = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
      const rawObj = JSON.parse(new TextDecoder().decode(bytes));
      let obj;
      if (isV2) {
        const rawAddrs = Array.isArray(rawObj?.a) ? rawObj.a : [];
        const addrs = rawAddrs
          .map((a) => String(a || "").trim())
          .filter(Boolean)
          .map((a) => (a.includes("://") ? a : "http://" + a));
        obj = {
          v: 2,
          code: String(rawObj?.t || "").trim(),
          hub_id: String(rawObj?.h || "").trim(),
          hub_name: String(rawObj?.n || "").trim(),
          addrs,
          kind: String(rawObj?.k || "").trim() || "card",
          exp: Number(rawObj?.e || 0) || 0,
        };
        if (!obj.code || !obj.hub_id || !obj.addrs.length) {
          return { error: tx("peer.parseErrFields", "名片信息缺少必要字段，请检查是否复制完整") };
        }
      } else {
        obj = rawObj;
        if (!obj || obj.v !== 1 || !obj.code || !obj.hub_id || !Array.isArray(obj.addrs) || !obj.addrs.length) {
          return { error: tx("peer.parseErrFields", "名片信息缺少必要字段，请检查是否复制完整") };
        }
      }
      if (selfHubId && obj.hub_id === selfHubId) {
        return { error: tx("peer.parseErrSelf", "不能添加自己的 Collie（Hub 标识与本机相同）") };
      }
      if (obj.exp && Number(obj.exp) > 0 && Date.now() / 1000 > Number(obj.exp)) {
        return { error: tx("peer.parseErrExpired", "该旧版限时邀请码已过期，请让对方分享新版长期有效名片") };
      }
      return { ok: true, inviteCode: s, payload: obj };
    } catch {
      return { error: tx("peer.parseErrDecode", "名片解码失败，请确认粘贴完整") };
    }
  }

  function peerDataSig(pr) {
    if (!pr) return "";
    return JSON.stringify([pr.hub_id || "", pr.hub_name || "", pr.hub_bio || "", pr.hub_avatar || "", pr.enabled !== false, pr.default_mode || "", pr.name_auto === true ? "1" : "0", pr.addrs || [], pr.peers || [], pr.blocklist || []]);
  }

  function preloadPeerQRImage(url) {
    if (!url || typeof Image !== "function") return Promise.resolve();
    return new Promise((resolve) => {
      let settled = false;
      const done = () => { if (!settled) { settled = true; clearTimeout(tm); resolve(); } };
      const tm = setTimeout(done, 1500);
      try {
        const img = new Image();
        img.onload = done;
        img.onerror = done;
        img.src = url;
        if (img.complete) done();
      } catch {
        done();
      }
    });
  }

  async function refreshPeerModalData(opts = {}) {
    if (!intModal?.open || __S.intModalKind !== "peers" || !__S.intModalDraft) return;
    const d = __S.intModalDraft;
    try {
      const pr = await fetchSuperPeers(opts);
      if (!pr || pr._notModified) return;
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
      const prevSig = d._dataSig || "";
      const nextSig = peerDataSig(pr);
      __S.peersPayload = pr;
      d.data = pr;
      d._dataSig = nextSig;
      if (seedPeerAvatarData(pr)) repaintPeerAvatarSurfaces();
      if (!d.defaultModeSaving) {
        const serverMode = peerModeInfo(pr?.default_mode).id;
        if (serverMode && serverMode !== d.genMode) {
          d.genMode = serverMode;
        }
      }
      if (!d.editingHubName) {
        d.hubNameInput = pr.hub_name || "";
        const nameInput = $("#peer-hub-name");
        if (nameInput && nameInput.value !== d.hubNameInput) nameInput.value = d.hubNameInput;
      }
      if (!d.editingHubBio) {
        d.hubBioInput = pr.hub_bio || "";
        const bioInput = $("#peer-bio-input");
        if (bioInput && bioInput.value !== d.hubBioInput) bioInput.value = d.hubBioInput;
      }
      patchPeerNameGuidance();
      if (nextSig !== prevSig) {
        patchPeerHeaderAndList();
        patchPeerQRCard();
      }
    } catch {}
  }

  async function ensurePeerInvite(reset = false) {
    if (!intModal?.open || __S.intModalKind !== "peers" || !__S.intModalDraft) return false;
    const d = __S.intModalDraft;
    if (!reset && peerAddrsLoopbackOnly(d.data?.addrs)) {
      d.inviteSeq++;
      d.invite = null;
      d.inviteLoading = false;
      d.inviteErr = "";
      d.inviteErrCode = "peer_loopback_only_generate";
      patchPeerQRCard();
      return false;
    }
    const hubNameKey = d.data?.hub_name || d.hubNameInput || "";
    const cacheKey = `${hubNameKey}|${d.genMode}`;
    if (!reset) {
      const cached = d.invitesByMode?.[cacheKey];
      if (cached && cached.mode === d.genMode && !peerAddrsLoopbackOnly(cached.addrs)) {
        d.inviteSeq++;
        d.invite = cached;
        d.inviteLoading = false;
        d.inviteErr = "";
        d.inviteErrCode = "";
        patchPeerQRCard();
        return true;
      }
    }
    const seq = ++d.inviteSeq;
    d.inviteLoading = true;
    d.inviteErr = "";
    d.inviteErrCode = "";
    patchPeerQRCard();
    try {
      const inv = await api("/api/super/peers/invite", { body: { reset: !!reset } });
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d || seq !== d.inviteSeq) return false;
      const qrTarget = peerInviteJoinURL(inv) || inv?.invite_code || "";
      const qrSrc = qrTarget ? `demo-qr.png?text=${encodeURIComponent(qrTarget)}` : "";
      if (qrSrc) await preloadPeerQRImage(qrSrc);
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d || seq !== d.inviteSeq) return false;
      if (reset) {
        d.invitesByMode = {};
        d.resetConfirm = false;
        cachedPeerInvite = null;
      }
      d.invitesByMode[cacheKey] = inv;
      d.invite = inv;
      cachedPeerInvite = inv;
      d.inviteLoading = false;
      d.inviteErr = "";
      d.inviteErrCode = "";
      patchPeerQRCard();
      if (reset) toast(tx("peer.resetToast", "已重置名片密钥，旧链接已失效"));
      return true;
    } catch (err) {
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d || seq !== d.inviteSeq) return false;
      d.inviteLoading = false;
      // Drop any stale card so a rejected loopback-only generation can never
      // leave an old unshareable QR/link on screen.
      d.invite = null;
      d.inviteErrCode = String(err?.code || "");
      d.inviteErr = peerErrorText(err);
      patchPeerQRCard();
      return false;
    }
  }

  async function copyMyPeerInviteForRepair(peerName, btnEl, draft, opts = {}) {
    const mode = opts?.mode === "command" ? "command" : "link";
    const prevLabel = btnEl?.querySelector?.("span")?.textContent || btnEl?.textContent || "";
    const setBtnLabel = (txt) => {
      if (!btnEl?.isConnected) return;
      const sp = btnEl.querySelector?.("span");
      if (sp) setText(sp, txt);
      else setText(btnEl, txt);
    };
    const data = draft?.data || __S.peersPayload;
    if (data?.name_auto === true) {
      if (draft) {
        if (typeof draft.switchTab === "function") draft.switchTab("card");
        else openPeerModal("card", { focusName: true });
      } else {
        openPeerModal("card", { focusName: true });
      }
      toast(tx("peer.nameGuideToast", "先填个好认的名字吧，狗友更容易认出你"));
      return;
    }
    let inv = getUsableCachedPeerInvite(draft, data);
    // Without a usable cached card, a loopback-only Hub cannot produce one.
    // Surface the configuration guidance instead of hitting the API.
    if (!inv?.invite_code && peerAddrsLoopbackOnly(data?.addrs)) {
      toast(tx("peer.loopbackOnlyGenErr", "当前 Hub 只有回环地址，无法生成可跨机使用的名片。请先配置可达的局域网或公网地址后再试。"), "attn");
      return;
    }
    let fetched = false;
    try {
      if (!inv?.invite_code) {
        if (btnEl) btnEl.disabled = true;
        fetched = true;
        inv = await api("/api/super/peers/invite", { method: "POST", body: {} });
        if (inv?.invite_code) {
          cachedPeerInvite = inv;
          if (draft) draft.invite = inv;
        }
      }
      if (!inv?.invite_code) {
        toast(tx("peer.copyInviteFail", "复制失败，请打开名片页手动复制邀请码"), "attn");
        return;
      }
      const payload = mode === "command"
        ? peerCommandText(inv)
        : peerShareText(inv, data?.hub_name || tx("peer.myCollie", "我的 Collie"));
      const ok = await copyText(payload);
      if (!ok) {
        openPeerCardForRepair(draft);
        toast(tx("peer.copyInviteFailOpenCard", "自动复制受限，已打开名片页以便手动复制"), "attn");
        return;
      }
      if (mode === "command") {
        toast(peerName
          ? tx("peer.repairCopyCmdOk", "已复制重配口令，发给「{name}」转发给 TA 的 Collie 即可重配", { name: peerName })
          : tx("peer.copiedCmd", "已复制给 Collie 的口令"));
        setBtnLabel(tx("peer.copiedCmdBtn", "已复制口令"));
      } else {
        toast(peerName
          ? tx("peer.repairCopyOk", "已复制你的邀请链接，发给「{name}」即可重新配对", { name: peerName })
          : tx("peer.copyInviteOk", "已复制邀请链接，发给狗友即可申请"));
        setBtnLabel(tx("peer.copiedInviteBtn", "已复制链接"));
      }
      setTimeout(() => {
        if (prevLabel) setBtnLabel(prevLabel);
      }, 1800);
    } catch (err) {
      toast(peerErrorText(err) || tx("common.copyFailed", "复制失败"), "attn");
    } finally {
      if (fetched && btnEl?.isConnected) btnEl.disabled = false;
    }
  }

  function peerActionDisplayName(peerId, fallbackText = "") {
    const pid = String(peerId || "").trim();
    const list = (__S.intModalDraft?.data?.peers) || (__S.peersPayload?.peers) || (__S.superPeersCache?.peers) || [];
    const hit = pid ? list.find((x) => x.id === pid) : null;
    if (hit?.name) return String(hit.name).trim();
    const extracted = extractPeerNameFromEventText(fallbackText || "");
    return extracted || String(fallbackText || "").trim() || pid;
  }

  async function ensureMainCollieView() {
    if (intModal?.open) {
      try { await closeIntModal("cancel"); } catch {}
    }
    if (__S.view !== "collie") {
      if (location.hash !== "#/collie") location.hash = "#/collie";
      try { route(); } catch {}
    }
  }

  async function composeToPeer(peerId, fallbackName = "") {
    const name = peerActionDisplayName(peerId, fallbackName);
    if (!name) return false;
    await ensureMainCollieView();
    const inp = $("#super-input");
    if (!inp) return false;
    const prefill = tx("peer.composePrefill", "给「{name}」发消息：", { name });
    const cur = String(inp.value || "");
    if (!cur.trim()) {
      inp.value = prefill;
    } else if (!cur.includes(name)) {
      inp.value = `${prefill}${cur}`;
    }
    try { grow(inp); } catch {}
    try {
      inp.focus();
      const len = inp.value.length;
      if (typeof inp.setSelectionRange === "function") inp.setSelectionRange(len, len);
    } catch {}
    return true;
  }

  async function searchPeerInChat(peerId, opts = {}) {
    const query = peerActionDisplayName(peerId, opts.fallbackName || opts.fallbackText || "");
    if (!query) return false;
    await ensureMainCollieView();
    if (typeof __S.openSuperSearchWithQueryFn === "function") {
      return !!__S.openSuperSearchWithQueryFn(query);
    }
    return false;
  }

  // ── 1-on-1 Pals conversation view (reuses GET /api/super/peers/{id}/messages) ──
  const PEER_CHAT_LONG_CHARS = 360;
  const PEER_CHAT_LONG_LINES = 8;

  function peerDeliveryStatusInfo(msg) {
    if (!msg || msg.direction !== "out") return null;
    const st = String(msg.status || "").toLowerCase();
    if (st === "delivered" || st === "sent" || st === "ok") {
      return { cls: "is-ok", label: tx("peer.historyStatusDelivered", "已送达") };
    }
    if (st === "queued" || st === "pending") {
      return { cls: "is-wait", label: tx("peer.historyStatusQueued", "待上线送达") };
    }
    if (st === "expired") {
      return { cls: "is-warn", label: tx("peer.historyStatusExpired", "已过期") };
    }
    if (st === "failed" || st === "rejected" || st === "error") {
      return { cls: "is-err", label: tx("peer.historyStatusFailed", "未送达") };
    }
    return null;
  }

  function isPeerChatBodyLong(text) {
    const s = String(text || "");
    if (s.length > PEER_CHAT_LONG_CHARS) return true;
    let lines = 1;
    for (let i = 0; i < s.length; i++) {
      if (s.charCodeAt(i) === 10 && ++lines > PEER_CHAT_LONG_LINES) return true;
    }
    return false;
  }

  function truncatePeerChatBody(text) {
    const s = String(text || "");
    const lines = s.split("\n");
    let clipped = lines.length > PEER_CHAT_LONG_LINES ? lines.slice(0, PEER_CHAT_LONG_LINES).join("\n") : s;
    if (clipped.length > PEER_CHAT_LONG_CHARS) {
      clipped = clipped.slice(0, PEER_CHAT_LONG_CHARS).trimEnd();
    }
    return clipped + "…";
  }

  function syncPeerHistoryHeader() {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal) return;
    const inHist = !!d.historyPeerId;
    const backBtn = $("#peer-hist-back");
    const iconEl = $("#int-modal-icon");
    const titleEl = $("#int-modal-title");
    const subEl = $("#int-modal-sub");
    const stateEl = $("#int-modal-state");
    const footEl = $("#int-modal-foot");
    if (inHist) {
      intModal.setAttribute("data-peer-view", "history");
      if (backBtn) {
        backBtn.hidden = false;
        backBtn.onclick = () => exitPeerHistory();
      }
      const p = d.historyPeer || (d.data?.peers || []).find((x) => x.id === d.historyPeerId) || null;
      const peerName = p?.name || d.historyFallbackName || d.historyPeerId;
      const isRevoked = p?.status === "revoked_by_peer";
      if (iconEl) iconEl.innerHTML = `<span class="pm-hist-av">${peerAvatarImgHTML(p || d.historyPeerId, peerName)}</span>`;
      if (titleEl) titleEl.textContent = peerName;
      if (stateEl) stateEl.innerHTML = "";
      if (subEl) {
        const countStr = d.historyTotal > 0
          ? tx("peer.historySubCount", "共 {n} 条往来", { n: d.historyTotal })
          : d.historyLoading
            ? tx("peer.historyLoading", "正在加载往来对话…")
            : tx("peer.historySubEmpty", "双人专属往来视图");
        const modePart = p && !isRevoked ? peerModeInfo(p.mode || "advise").short : (isRevoked ? tx("peer.revokedStatus", "已失效 · 需重配") : "");
        subEl.textContent = modePart ? `${countStr} · ${modePart}` : countStr;
      }
      if (footEl) {
        footEl.innerHTML = `<div class="pm-hist-foot">
          <button type="button" class="btn ghost small" id="peer-hist-search">
            <svg viewBox="0 0 24 24" width="13" height="13" aria-hidden="true"><circle cx="11" cy="11" r="6.5"/><path d="m16 16 4.2 4.2"/></svg>
            <span>${esc(tx("peer.historyFooterSearch", "在主对话中搜索"))}</span>
          </button>
          ${!isRevoked ? `<button type="button" class="btn primary small" id="peer-hist-compose">${esc(tx("peer.composeMenu", "发消息"))}</button>` : ""}
        </div>`;
        $("#peer-hist-search", footEl)?.addEventListener("click", () => searchPeerInChat(d.historyPeerId, { fallbackName: peerName }));
        $("#peer-hist-compose", footEl)?.addEventListener("click", () => composeToPeer(d.historyPeerId, peerName));
      }
    } else {
      intModal.removeAttribute("data-peer-view");
      if (backBtn) {
        backBtn.hidden = true;
        backBtn.onclick = null;
      }
      if (iconEl) iconEl.innerHTML = INT_ICONS.peers;
      if (titleEl) titleEl.textContent = tx("peer.title", "Collie 的好狗友");
      if (subEl) subEl.textContent = "";
      if (stateEl) stateEl.innerHTML = "";
      if (footEl) footEl.innerHTML = "";
    }
  }

  function renderPeerHistory(opts = {}) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !d.historyPeerId) return;
    const slot = $("#peer-history-slot");
    if (!slot) return;
    const bodyEl = $("#int-modal-body");
    const prevScrollH = bodyEl ? bodyEl.scrollHeight : 0;
    const prevScrollTop = bodyEl ? bodyEl.scrollTop : 0;

    const p = d.historyPeer || (d.data?.peers || []).find((x) => x.id === d.historyPeerId) || null;
    const peerName = p?.name || d.historyFallbackName || d.historyPeerId;
    const selfName = d.data?.hub_name || identityDisplayName() || tx("peer.historyYou", "我的 Collie");
    const isRevoked = p?.status === "revoked_by_peer";

    if (d.historyLoading && !d.historyMsgs.length) {
      slot.innerHTML = `<div class="pm-hist-state" role="status"><span class="int-spinner" aria-hidden="true"></span><span>${esc(tx("peer.historyLoading", "正在加载往来对话…"))}</span></div>`;
      return;
    }
    if (d.historyErr && !d.historyMsgs.length) {
      slot.innerHTML = `<div class="pm-hist-state is-err" role="alert">
        <p>${esc(d.historyErr)}</p>
        <button type="button" class="btn small" id="peer-hist-retry">${esc(tx("common.retry", "重试"))}</button>
      </div>`;
      $("#peer-hist-retry", slot)?.addEventListener("click", () => loadPeerHistory(d.historyPeerId));
      return;
    }
    if (!d.historyMsgs.length) {
      slot.innerHTML = `<div class="pm-hist-empty">
        <h3>${esc(tx("peer.historyEmptyTitle", "还没有双人往来记录"))}</h3>
        <p>${esc(tx("peer.historyEmptyDesc", "与「{name}」互相发送的消息都会沉淀在这里，方便随时回顾与截屏分享。", { name: peerName }))}</p>
        ${!isRevoked ? `<button type="button" class="btn primary small" id="peer-hist-empty-compose">${esc(tx("peer.composeMenu", "发消息"))}</button>` : ""}
      </div>`;
      $("#peer-hist-empty-compose", slot)?.addEventListener("click", () => composeToPeer(d.historyPeerId, peerName));
      return;
    }

    // API returns newest-first; render chronologically oldest -> newest for natural chat reading.
    const chrono = [...d.historyMsgs].sort((a, b) => (+new Date(a.created_at || 0) || 0) - (+new Date(b.created_at || 0) || 0));
    const peerAvHTML = peerAvatarImgHTML(p || d.historyPeerId, peerName);
    const selfAvHTML = collieAvatarImgHTML();
    let lastDay = "";
    const parts = [];
    if (d.historyHasMore) {
      parts.push(`<div class="pm-chat-more">
        <button type="button" class="pm-chat-more-btn" id="peer-hist-load-more" ${d.historyLoadingMore ? "disabled" : ""}>${esc(d.historyLoadingMore ? tx("peer.historyLoadingOlder", "正在加载更早记录…") : tx("peer.historyLoadOlder", "加载更早往来"))}</button>
      </div>`);
    }
    for (let i = 0; i < chrono.length; i++) {
      const m = chrono[i];
      const msgId = String(m.msg_id || `m_${i}`);
      const ts = +new Date(m.created_at || 0);
      const dk = Number.isFinite(ts) && ts > 0 ? localDayKey(ts) : "";
      if (dk && dk !== lastDay) {
        lastDay = dk;
        parts.push(`<div class="pm-chat-day"><span>${esc(daySepLabel(ts))}</span></div>`);
      }
      const isOut = m.direction === "out";
      const rawTitle = String(m.title || m.subject || "").trim();
      const rawBody = String(m.body || "").trim();
      const fullText = rawBody || rawTitle || "";
      const showSubj = shouldShowPeerSubject(rawTitle, rawBody);
      const isLong = isPeerChatBodyLong(fullText);
      const expanded = d.historyExpandedIds.has(msgId);
      const displayText = isLong && !expanded ? truncatePeerChatBody(fullText) : fullText;
      const kindLbl = m.kind ? peerEventKindBadge(m.kind) : "";
      const stInfo = peerDeliveryStatusInfo(m);
      const timeShort = Number.isFinite(ts) && ts > 0 ? hhmm(ts) : "";
      const timeFull = Number.isFinite(ts) && ts > 0 ? fullTime(ts) : "";
      const isAnchor = !!(d.historyAnchorMsgId && d.historyAnchorMsgId === msgId);
      const copied = d.historyCopiedId === msgId;
      const speaker = isOut ? selfName : peerName;

      parts.push(`<article class="pm-chat-row ${isOut ? "is-out" : "is-in"}${isAnchor ? " is-anchor" : ""}" data-pm-msg-id="${esc(msgId)}">
        <div class="pm-chat-av" aria-hidden="true">${isOut ? selfAvHTML : peerAvHTML}</div>
        <div class="pm-chat-col">
          <div class="pm-chat-who">
            <span class="pm-chat-name">${esc(speaker)}</span>
            ${kindLbl ? `<span class="pm-chat-kind">${esc(kindLbl)}</span>` : ""}
          </div>
          <div class="pm-chat-bubble">
            ${showSubj ? `<div class="pm-chat-subj">${esc(rawTitle)}</div>` : ""}
            <div class="pm-chat-body">${esc(displayText)}</div>
            ${isLong ? `<button type="button" class="pm-chat-expand" data-pm-hist-expand="${esc(msgId)}" aria-expanded="${expanded ? "true" : "false"}">${esc(expanded ? tx("peer.historyCollapse", "收起") : tx("peer.historyExpand", "展开全文"))}</button>` : ""}
          </div>
          <div class="pm-chat-meta tnum">
            ${timeShort ? `<time datetime="${esc(m.created_at || "")}" title="${esc(timeFull)}">${esc(timeShort)}</time>` : ""}
            ${stInfo ? `<span class="pm-chat-status ${stInfo.cls}">${esc(stInfo.label)}</span>` : ""}
            <button type="button" class="pm-chat-copy" data-pm-hist-copy="${esc(msgId)}" title="${esc(tx("peer.historyCopy", "复制消息"))}">${esc(copied ? tx("peer.historyCopied", "已复制") : tx("peer.historyCopy", "复制"))}</button>
          </div>
        </div>
      </article>`);
    }
    slot.innerHTML = `<div class="pm-chat-list">${parts.join("")}</div>`;

    $("#peer-hist-load-more", slot)?.addEventListener("click", () => {
      if (!d.historyLoadingMore && d.historyNextBefore) {
        loadPeerHistory(d.historyPeerId, { before: d.historyNextBefore });
      }
    });
    slot.querySelectorAll("[data-pm-hist-expand]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const mid = btn.dataset.pmHistExpand;
        if (!mid) return;
        if (d.historyExpandedIds.has(mid)) d.historyExpandedIds.delete(mid);
        else d.historyExpandedIds.add(mid);
        renderPeerHistory({ scrollMode: "preserve" });
      });
    });
    slot.querySelectorAll("[data-pm-hist-copy]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const mid = btn.dataset.pmHistCopy;
        const msg = d.historyMsgs.find((x) => String(x.msg_id || "") === mid);
        if (!msg) return;
        const rawTitle = String(msg.title || msg.subject || "").trim();
        const rawBody = String(msg.body || "").trim();
        const copyPayload = rawTitle && rawBody && !rawBody.startsWith(rawTitle) ? `${rawTitle}\n${rawBody}` : (rawBody || rawTitle);
        const ok = await copyText(copyPayload);
        if (!ok) {
          toast(tx("common.copyFailed", "复制失败"), "attn");
          return;
        }
        d.historyCopiedId = mid;
        renderPeerHistory({ scrollMode: "preserve" });
        toast(tx("peer.historyCopied", "已复制"));
        setTimeout(() => {
          if (__S.intModalDraft === d && d.historyCopiedId === mid) {
            d.historyCopiedId = "";
            renderPeerHistory({ scrollMode: "preserve" });
          }
        }, 1600);
      });
    });

    if (bodyEl) {
      const mode = opts.scrollMode || "none";
      if (mode === "bottom") {
        const anchorEl = d.historyAnchorMsgId
          ? slot.querySelector(`[data-pm-msg-id="${CSS.escape(d.historyAnchorMsgId)}"]`)
          : null;
        if (anchorEl && typeof anchorEl.scrollIntoView === "function") {
          anchorEl.scrollIntoView({ block: "center" });
        } else {
          bodyEl.scrollTop = bodyEl.scrollHeight;
        }
      } else if (mode === "prepend") {
        const delta = Math.max(0, bodyEl.scrollHeight - prevScrollH);
        bodyEl.scrollTop = prevScrollTop + delta;
      } else if (mode === "preserve") {
        bodyEl.scrollTop = prevScrollTop;
      }
    }
  }

  async function loadPeerHistory(peerId, opts = {}) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || d.historyPeerId !== peerId) return;
    const isMore = !!opts.before;
    const seq = ++d.historySeq;
    if (isMore) {
      d.historyLoadingMore = true;
    } else {
      d.historyLoading = true;
      d.historyErr = "";
    }
    syncPeerHistoryHeader();
    renderPeerHistory({ scrollMode: "none" });
    try {
      const qs = new URLSearchParams({ limit: "40" });
      if (opts.before) qs.set("before", opts.before);
      if (!isMore && opts.entryId) qs.set("entry_id", opts.entryId);
      const res = await api(`/api/super/peers/${encodeURIComponent(peerId)}/messages?${qs.toString()}`);
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d || d.historySeq !== seq || d.historyPeerId !== peerId) return;
      if (res?.peer) d.historyPeer = res.peer;
      const incoming = Array.isArray(res?.messages) ? res.messages : [];
      if (isMore) {
        const seen = new Set(d.historyMsgs.map((x) => x.msg_id));
        for (const m of incoming) {
          if (!m?.msg_id || !seen.has(m.msg_id)) {
            d.historyMsgs.push(m);
            if (m?.msg_id) seen.add(m.msg_id);
          }
        }
      } else {
        d.historyMsgs = incoming;
      }
      d.historyTotal = Number(res?.total) || d.historyMsgs.length;
      d.historyHasMore = !!res?.has_more;
      d.historyNextBefore = String(res?.next_before || "");
      if (!isMore && res?.anchor_msg_id) d.historyAnchorMsgId = String(res.anchor_msg_id);
      d.historyLoading = false;
      d.historyLoadingMore = false;
      d.historyErr = "";
      syncPeerHistoryHeader();
      renderPeerHistory({ scrollMode: isMore ? "prepend" : "bottom" });
    } catch (err) {
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d || d.historySeq !== seq || d.historyPeerId !== peerId) return;
      d.historyLoading = false;
      d.historyLoadingMore = false;
      if (!isMore) d.historyErr = err?.message || tx("peer.historyLoadErr", "暂时无法加载往来记录");
      else toast(err?.message || tx("peer.historyLoadErr", "暂时无法加载往来记录"), "attn");
      syncPeerHistoryHeader();
      renderPeerHistory({ scrollMode: "none" });
    }
  }

  function enterPeerHistory(peerId, opts = {}) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !peerId) return;
    hidePeerPopovers({ instant: true });
    stopPeerCameraScan();
    if (peerPanelAnim) {
      try { peerPanelAnim.cancel(); } catch {}
      peerPanelAnim = null;
    }
    clearTimeout(d.renameBlurTimer); d.renameBlurTimer = 0; d.renamingPeerId = ""; d.renameDraft = "";
    clearTimeout(d.noteBlurTimer); d.noteBlurTimer = 0; d.noteEditingId = ""; d.noteDraft = ""; d.noteBusyId = "";
    const bodyEl = $("#int-modal-body");
    if (bodyEl && bodyEl.scrollTop) {
      markProgrammaticScroll();
      bodyEl.scrollTop = 0;
    }
    d.historyPeerId = peerId;
    d.historyPeer = (d.data?.peers || []).find((x) => x.id === peerId) || null;
    d.historyFallbackName = opts.fallbackName || extractPeerNameFromEventText(opts.fallbackText || "");
    d.historyMsgs = [];
    d.historyTotal = 0;
    d.historyHasMore = false;
    d.historyNextBefore = "";
    d.historyLoading = false;
    d.historyLoadingMore = false;
    d.historyErr = "";
    d.historyAnchorMsgId = "";
    d.historyCopiedId = "";
    d.historyExpandedIds = new Set();
    syncPeerModalTabs();
    syncPeerHistoryHeader();
    const histPanel = $("#peer-panel-history");
    if (histPanel && !prefersPeerReducedMotion() && typeof histPanel.animate === "function") {
      peerPanelAnim = histPanel.animate(
        [
          { opacity: 0, transform: "translate3d(6px, 0, 0)" },
          { opacity: 1, transform: "translate3d(0, 0, 0)" },
        ],
        { duration: 155, easing: "cubic-bezier(0.22, 1, 0.36, 1)" }
      );
      peerPanelAnim.onfinish = () => { peerPanelAnim = null; };
      peerPanelAnim.oncancel = () => { peerPanelAnim = null; };
    }
    loadPeerHistory(peerId, { entryId: opts.entryId || "" });
  }

  function exitPeerHistory() {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !d.historyPeerId) return;
    if (peerPanelAnim) {
      try { peerPanelAnim.cancel(); } catch {}
      peerPanelAnim = null;
    }
    const bodyEl = $("#int-modal-body");
    if (bodyEl && bodyEl.scrollTop) {
      markProgrammaticScroll();
      bodyEl.scrollTop = 0;
    }
    d.historySeq++;
    d.historyPeerId = "";
    d.historyPeer = null;
    d.historyFallbackName = "";
    d.historyMsgs = [];
    d.historyTotal = 0;
    d.historyHasMore = false;
    d.historyNextBefore = "";
    d.historyLoading = false;
    d.historyLoadingMore = false;
    d.historyErr = "";
    d.historyAnchorMsgId = "";
    d.historyCopiedId = "";
    d.historyExpandedIds = new Set();
    d.tab = "friends";
    syncPeerHistoryHeader();
    syncPeerModalTabs();
    patchPeerHeaderAndList();
    schedulePeerTabInk({ animate: false, preferObserver: true });
    const friendsPanel = $("#peer-panel-friends");
    if (friendsPanel && !prefersPeerReducedMotion() && typeof friendsPanel.animate === "function") {
      peerPanelAnim = friendsPanel.animate(
        [
          { opacity: 0, transform: "translate3d(-6px, 0, 0)" },
          { opacity: 1, transform: "translate3d(0, 0, 0)" },
        ],
        { duration: 155, easing: "cubic-bezier(0.22, 1, 0.36, 1)" }
      );
      peerPanelAnim.onfinish = () => { peerPanelAnim = null; };
      peerPanelAnim.oncancel = () => { peerPanelAnim = null; };
    }
    try { $("#int-modal-title")?.focus?.({ preventScroll: true }); } catch {}
  }

  async function openPeerHistoryModal(peerId, opts = {}) {
    const pid = String(peerId || "").trim();
    if (!pid) return;
    return openPeerModal("friends", { ...opts, historyPeerId: pid });
  }

  async function openPeerModal(initialTab = "auto", opts = {}) {
    if (!intModal) return;
    resetIntModalChrome();
    stopPeerModalResources();
    let data = __S.peersPayload || __S.superPeersCache;
    if (!data || opts.refresh) {
      try {
        const fetched = await fetchSuperPeers({ force: !!opts.refresh, maxAgeMs: opts.refresh ? 0 : 5000 });
        if (fetched && !fetched._notModified) {
          data = fetched;
          __S.peersPayload = fetched;
        }
      } catch (err) { toast(err.message, "attn"); return; }
    } else if (!__S.peersPayload && data) {
      __S.peersPayload = data;
    }
    if (!data) {
      data = { hub_id: "", hub_name: tx("peer.myCollie", "我的 Collie"), enabled: true, addrs: [], peers: [], blocklist: [] };
    }
    const list = Array.isArray(data?.peers) ? data.peers : [];
    const hasPendingIn = list.some((x) => x.status === "pending_incoming");
    let tab;
    if (initialTab === "friends" || initialTab === "list") tab = "friends";
    else if (initialTab === "card") tab = "card";
    else if (initialTab === "add") tab = opts.sub === "gen" ? "card" : "add";
    else tab = (hasPendingIn || list.length > 0) ? "friends" : "card";

    const pasteRaw = String(opts.inviteRaw || "").trim();
    let pairName = "";
    if (pasteRaw) {
      const parsed = parsePeerInviteClient(pasteRaw, data?.hub_id);
      if (parsed?.ok && parsed.payload?.hub_name) pairName = parsed.payload.hub_name;
    }
    const wasOpen = !!intModal.open;
    if (wasOpen) {
      const bodyEl = $("#int-modal-body");
      if (bodyEl && bodyEl.scrollTop) {
        markProgrammaticScroll();
        bodyEl.scrollTop = 0;
      }
    }
    intModal.setAttribute("data-modal-kind", "peers");
    __S.intModalKind = "peers";
    const d = {
      kind: "peers",
      data,
      _dataSig: peerDataSig(data),
      _mounted: false,
      tab, // friends | card | add
      focusNameOnce: !!opts.focusName,
      genMode: peerModeInfo(data?.default_mode).id,
      defaultModeSaving: false,
      hubNameInput: data?.hub_name || "",
      editingHubName: false,
      savingHubName: false,
      // v0.3.25 one-line card bio (POST /api/super/peers/settings {bio}).
      hubBioInput: data?.hub_bio || "",
      editingHubBio: false,
      savingHubBio: false,
      bioBlurTimer: 0,
      invite: null,
      invitesByMode: {},
      inviteSeq: 0,
      inviteLoading: false,
      inviteErr: "",
      inviteErrCode: "",
      resetConfirm: false,
      pasteRaw,
      fromInviteLink: !!pasteRaw,
      pairName,
      pairMode: "advise",
      pairing: false,
      pairErr: "",
      scanning: false,
      scanNote: "",
      approveModes: {}, // peerId -> selected mode before clicking Approve
      pingState: {}, // peerId -> {busy, ok, msg}
      showAddrIds: {}, // peerId -> bool
      confirmRevokeId: "",
      busyPeerId: "",
      autoApproveBusyId: "",
      activeModeTarget: null, // { kind: "default" | "add" | "approve" | "peer", peerId?, triggerEl }
      activeActionPeerId: "",
      renamingPeerId: "",
      renameDraft: "",
      renameBusyId: "",
      renameBlurTimer: 0,
      noteEditingId: "",
      noteDraft: "",
      noteBusyId: "",
      noteBlurTimer: 0,
      pendingDraft: {}, // peerId -> { name, note }
      pendingNameEditingId: "",
      pendingNameDraft: "",
      pendingNameBlurTimer: 0,
      pendingNoteEditingId: "",
      pendingNoteDraft: "",
      pendingNoteBlurTimer: 0,
      historyPeerId: "",
      historyPeer: null,
      historyFallbackName: "",
      historyMsgs: [],
      historyTotal: 0,
      historyHasMore: false,
      historyNextBefore: "",
      historyLoading: false,
      historyLoadingMore: false,
      historyErr: "",
      historySeq: 0,
      historyAnchorMsgId: "",
      historyCopiedId: "",
      historyExpandedIds: new Set(),
    };
    __S.intModalDraft = d;
    if (!wasOpen && __S.view === "collie" && typeof parkOffscreenSuperRows === "function" && typeof viewScroller === "function") {
      parkOffscreenSuperRows(viewScroller("collie"), { keepDuringScroll: true });
    }
    renderPeerModal();
    if (!wasOpen) intModal.showModal();
    if (opts.historyPeerId) {
      enterPeerHistory(opts.historyPeerId, opts);
    } else {
      schedulePeerTabInk({ animate: false, preferObserver: true });
    }
    if (!wasOpen && !d.focusNameOnce) {
      try { $("#int-modal-title")?.focus?.({ preventScroll: true }); } catch {}
    }
    if (tab === "card" && !opts.historyPeerId) {
      ensurePeerInvite(false);
    }
    // Refresh live peers data after first paint so background updates don't compete with dialog open.
    if (!wasOpen && typeof requestAnimationFrame === "function" && !document.hidden) {
      requestAnimationFrame(() => {
        if (intModal?.open && __S.intModalKind === "peers" && __S.intModalDraft === d) {
          refreshPeerModalData({ maxAgeMs: 5000 });
        }
      });
    } else {
      refreshPeerModalData({ maxAgeMs: 5000 });
    }
    if (d.focusNameOnce) {
      requestAnimationFrame(() => requestAnimationFrame(() => {
        if (intModal?.open && __S.intModalKind === "peers" && __S.intModalDraft === d) {
          $("#peer-name-display-btn")?.click();
        }
      }));
    }
  }

  function isPeerSecureContext() {
    if (typeof window !== "undefined" && typeof window.isSecureContext === "boolean") {
      return window.isSecureContext;
    }
    const proto = String(location?.protocol || "");
    const host = String(location?.hostname || "");
    return proto === "https:" || host === "localhost" || host === "127.0.0.1" || host === "[::1]" || host === "::1";
  }

  function isPeerMobileClient() {
    try {
      if (navigator?.userAgentData && navigator.userAgentData.mobile === true) return true;
    } catch {}
    const ua = String(navigator?.userAgent || "");
    if (/iPhone|iPad|iPod|Android|HarmonyOS|OpenHarmony|Mobile/i.test(ua)) return true;
    const touchPoints = Number(navigator?.maxTouchPoints || 0);
    if (/Macintosh/i.test(ua) && touchPoints > 1) return true;
    return false;
  }

  async function startPeerCameraScan() {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers") return;
    stopPeerCameraScan();
    if (!isPeerSecureContext()) {
      if (isPeerMobileClient()) {
        d.scanNote = "";
        patchPeerScanPanel();
        $("#peer-scan-capture")?.click();
      }
      return;
    }
    if (!navigator.mediaDevices?.getUserMedia) {
      d.scanNote = tx("peer.scanNoCamApi", "当前设备或浏览器未提供摄像头访问接口，请改用「识别图片」或直接粘贴邀请码。");
      patchPeerScanPanel();
      return;
    }
    if (typeof window.BarcodeDetector !== "function") {
      d.scanNote = tx("peer.scanNoDetector", "当前浏览器暂不支持原生二维码实时解码（BarcodeDetector）；请用系统相机扫描名片二维码后粘贴邀请码，或更换 Chrome/Edge。");
      patchPeerScanPanel();
      return;
    }
    let detector;
    try {
      const fmts = typeof window.BarcodeDetector.getSupportedFormats === "function"
        ? await window.BarcodeDetector.getSupportedFormats()
        : ["qr_code"];
      if (Array.isArray(fmts) && fmts.length && !fmts.includes("qr_code")) {
        d.scanNote = tx("peer.scanNoQrFormat", "当前系统不支持 qr_code 原生解码，请直接粘贴狗友发来的邀请码。");
        patchPeerScanPanel();
        return;
      }
      detector = new window.BarcodeDetector({ formats: ["qr_code"] });
    } catch {
      d.scanNote = tx("peer.scanInitErr", "原生扫码引擎初始化失败，请上传二维码图片或直接粘贴邀请码。");
      patchPeerScanPanel();
      return;
    }
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: { ideal: "environment" } },
        audio: false,
      });
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) {
        stream.getTracks().forEach((tr) => tr.stop());
        return;
      }
      peerScanStream = stream;
      d.scanning = true;
      d.scanNote = "";
      patchPeerScanPanel();
      const video = $("#peer-scan-video");
      if (!video) { stopPeerCameraScan(); return; }
      video.srcObject = stream;
      await video.play().catch(() => {});
      let lastTick = 0;
      const loop = async (ts) => {
        if (!peerScanStream || !intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
        if (ts - lastTick >= 180 && video.readyState >= 2) {
          lastTick = ts;
          try {
            const codes = await detector.detect(video);
            for (const c of codes || []) {
              const val = String(c?.rawValue || "").trim();
              const extracted = extractPeerInviteCode(val);
              if (isCanonicalPeerInvite(extracted)) {
                stopPeerCameraScan();
                d.pasteRaw = extracted;
                d.fromInviteLink = true;
                d.scanNote = "";
                const parsed = parsePeerInviteClient(extracted, d.data?.hub_id);
                if (parsed?.ok && !d.pairName.trim() && parsed.payload?.hub_name) {
                  d.pairName = parsed.payload.hub_name;
                }
                patchPeerScanPanel();
                toast(tx("peer.scanSuccessToast", "已扫码识别狗友名片"));
                return;
              }
            }
          } catch {}
        }
        peerScanRAF = requestAnimationFrame(loop);
      };
      peerScanRAF = requestAnimationFrame(loop);
    } catch (err) {
      stopPeerCameraScan();
      const name = err?.name || "";
      if (name === "NotAllowedError" || name === "PermissionDeniedError") {
        d.scanNote = tx("peer.scanPermDenied", "未授予摄像头权限，可上传二维码截图或直接粘贴邀请码。");
      } else if (name === "NotFoundError" || name === "DevicesNotFoundError") {
        d.scanNote = tx("peer.scanNoCam", "未检测到可用摄像头，请直接粘贴狗友的邀请链接或识别图片。");
      } else {
        d.scanNote = tx("peer.scanOpenErr", "无法打开摄像头（{reason}），请识别图片或粘贴邀请码。", { reason: err?.message || name || tx("peer.scanDeviceLimited", "设备受限") });
      }
      patchPeerScanPanel();
    }
  }

  async function decodePeerQRImage(file) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !file) return;
    if (typeof window.BarcodeDetector !== "function") {
      d.scanNote = tx("peer.imgNoDetector", "当前浏览器不支持本地二维码图像识别（BarcodeDetector），请直接复制并粘贴邀请链接或邀请码。");
      patchPeerScanPanel();
      $("#peer-paste-input")?.focus();
      return;
    }
    try {
      const detector = new window.BarcodeDetector({ formats: ["qr_code"] });
      const bmp = typeof createImageBitmap === "function" ? await createImageBitmap(file) : null;
      if (!bmp) throw new Error(tx("peer.imgNoBitmap", "浏览器不支持读取图片位图"));
      try {
        const codes = await detector.detect(bmp);
        const hit = (codes || [])
          .map((c) => extractPeerInviteCode(String(c?.rawValue || "").trim()))
          .find((v) => isCanonicalPeerInvite(v));
        if (!hit) {
          d.scanNote = tx("peer.imgNoQr", "未在图片中识别到有效的 Collie 名片二维码，请确认图片清晰或直接粘贴分享链接。");
          patchPeerScanPanel();
          return;
        }
        d.pasteRaw = hit;
        d.fromInviteLink = true;
        d.scanNote = "";
        const parsed = parsePeerInviteClient(hit, d.data?.hub_id);
        if (parsed?.ok && !d.pairName.trim() && parsed.payload?.hub_name) {
          d.pairName = parsed.payload.hub_name;
        }
        patchPeerScanPanel();
        toast(tx("peer.imgSuccessToast", "已从图片识别狗友名片"));
      } finally {
        bmp.close?.();
      }
    } catch (err) {
      d.scanNote = tx("peer.imgErr", "图片识别失败（{reason}），请直接粘贴邀请码。", { reason: err?.message || tx("peer.imgUnsupported", "不支持该格式") });
      patchPeerScanPanel();
    }
  }

  // ─── Custom Collie Minimal Popover Menus (Viewport-Aware + Full-Width Trigger Sync) ───
  const supportsPeerNativeAnchor = () => supportsNativeAnchorPositioning({ anchorSize: true });

  const supportsFocusGroup = () =>
    typeof HTMLElement !== "undefined" && "focusGroup" in HTMLElement.prototype;

  function positionPeerPopoverFallback(pop, triggerEl, matchWidth, alignStart) {
    anchorPopover(pop, triggerEl, {
      align: (matchWidth || alignStart) ? "start" : "end",
      gap: 5,
      margin: 10,
      fallbackVW: 1280,
      fallbackVH: 860,
      matchTriggerWidth: !!matchWidth,
      clearWidthProps: !matchWidth,
      measureRect: true,
      estWidth: pop?.classList?.contains?.("is-narrow") ? 180 : 272,
      estHeight: 180,
      clampTop: true,
    });
  }

  function clearPeerPopoverInlinePos(pop) {
    clearPopoverAnchorStyles(pop, ["left", "top", "width", "min-width", "max-width"]);
  }

  function isPeerTriggerFullWidth(triggerEl) {
    if (!triggerEl) return false;
    const parent = triggerEl.parentElement;
    const tw = triggerEl.offsetWidth || triggerEl.getBoundingClientRect?.().width || 0;
    const pw = parent ? (parent.clientWidth || parent.getBoundingClientRect?.().width || 0) : 0;
    if (tw >= 230 && pw > 0 && tw >= pw - 28) return true;
    if ((window.innerWidth || 1280) <= 600 && !triggerEl.classList?.contains("is-quiet") && tw >= 220) return true;
    return false;
  }

  function openPeerPopover(pop, triggerEl, { fromPointer = false } = {}) {
    if (!pop || !triggerEl) return;
    // Clear any prior instant-hide flag and hand positioning back to the normal path.
    pop.classList?.remove("is-instant-hide");
    releasePopoverClosePin(pop);
    // Close any other open peer popover first.
    for (const id of ["#peer-mode-popover", "#peer-action-popover"]) {
      const other = $(id);
      if (other && other !== pop && isPeerPopOpen(other)) {
        try { other.hidePopover(); } catch {}
      }
    }
    clearPeerPopAnchor();

    const isNarrow = pop.classList.contains("is-narrow");
    const matchWidth = !isNarrow && isPeerTriggerFullWidth(triggerEl);
    let alignStart = false;
    if (!matchWidth && !isNarrow && intModal) {
      const tr = triggerEl.getBoundingClientRect();
      const mr = intModal.getBoundingClientRect();
      if (mr.width > 0 && (tr.left + tr.width / 2) < (mr.left + mr.width / 2)) {
        alignStart = true;
      }
    }
    pop.classList.toggle("is-match-width", matchWidth);
    pop.classList.toggle("is-align-start", alignStart);

    try { triggerEl.style.setProperty("anchor-name", "--pm-anchor"); } catch {}
    triggerEl.setAttribute("aria-expanded", "true");
    peerPopAnchorEl = triggerEl;
    peerPopOpenMeta = { pop, trigger: triggerEl, fromPointer };

    try { pop.showPopover({ source: triggerEl }); }
    catch { try { pop.showPopover(); } catch {} }

    if (supportsPeerNativeAnchor()) {
      clearPeerPopoverInlinePos(pop);
    } else {
      positionPeerPopoverFallback(pop, triggerEl, matchWidth, alignStart);
    }

    const captureOpenRect = () => {
      if (!isPeerPopOpen(pop)) return;
      try {
        const r = pop.getBoundingClientRect();
        if (r && r.width > 0 && r.height > 0 && (r.left > 1 || r.top > 1)) {
          pop._lastOpenRect = { left: r.left, top: r.top, width: r.width, height: r.height };
        }
      } catch {}
    };
    captureOpenRect();
    requestAnimationFrame(captureOpenRect);

    if (!fromPointer) {
      const first = pop.querySelector(".pm-pop-item.is-selected, button:not(:disabled)");
      first?.focus({ preventScroll: true });
    }
  }

  function reanchorOpenPeerPopovers(slot) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal?.open || !slot) return;
    const actionPop = $("#peer-action-popover");
    const modePop = $("#peer-mode-popover");
    const reanchorOne = (pop, findTrigger, onReanchored) => {
      if (!pop || !isPeerPopOpen(pop)) return;
      if (peerPopOpenMeta.pop === pop && peerPopAnchorEl?.isConnected) return;
      const nextTrigger = findTrigger();
      if (!nextTrigger || !nextTrigger.isConnected) {
        hidePeerPopovers({ instant: true });
        return;
      }
      clearPeerPopAnchor();
      try { nextTrigger.style.setProperty("anchor-name", "--pm-anchor"); } catch {}
      nextTrigger.setAttribute("aria-expanded", "true");
      peerPopAnchorEl = nextTrigger;
      peerPopOpenMeta = { pop, trigger: nextTrigger, fromPointer: peerPopOpenMeta.fromPointer };
      if (typeof onReanchored === "function") onReanchored(nextTrigger);
      if (supportsPeerNativeAnchor()) {
        clearPeerPopoverInlinePos(pop);
      } else {
        const isNarrow = pop.classList?.contains?.("is-narrow");
        const matchWidth = !isNarrow && pop.classList?.contains?.("is-match-width");
        const alignStart = !matchWidth && !isNarrow && pop.classList?.contains?.("is-align-start");
        positionPeerPopoverFallback(pop, nextTrigger, matchWidth, alignStart);
      }
      try {
        const r = pop.getBoundingClientRect();
        if (r && r.width > 0 && r.height > 0 && (r.left > 1 || r.top > 1)) {
          pop._lastOpenRect = { left: r.left, top: r.top, width: r.width, height: r.height };
        }
      } catch {}
    };

    if (isPeerPopOpen(actionPop)) {
      const pid = d.activeActionPeerId;
      reanchorOne(actionPop, () => {
        if (!pid) return null;
        return [...slot.querySelectorAll("[data-peer-more]")].find((b) => b.dataset.peerMore === pid) || null;
      });
    } else if (isPeerPopOpen(modePop)) {
      const tgt = d.activeModeTarget;
      if (!tgt || (tgt.kind !== "peer" && tgt.kind !== "approve")) return;
      reanchorOne(
        modePop,
        () => [...slot.querySelectorAll("[data-peer-mode-target]")].find(
          (b) => b.dataset.peerModeTarget === tgt.kind && b.dataset.peerId === tgt.peerId
        ) || null,
        (nextTrigger) => { tgt.triggerEl = nextTrigger; }
      );
    }
  }

  let peerPopGlobalBound = false;
  function bindPeerPopoverGlobals() {
    if (peerPopGlobalBound) return;
    peerPopGlobalBound = true;
    for (const id of ["#peer-mode-popover", "#peer-action-popover"]) {
      const pop = $(id);
      if (!pop) continue;
      pop.addEventListener("beforetoggle", (ev) => {
        if (ev.newState === "closed" && !pop._skipClosePin) {
          pinPopoverForClose(pop);
        }
      });
      pop.addEventListener("toggle", (ev) => {
        if (ev.newState !== "closed") return;
        if (!pop._skipClosePin) pinPopoverForClose(pop);
        const meta = peerPopOpenMeta;
        if (meta.pop !== pop) return;
        const trig = meta.trigger;
        const fromPointer = meta.fromPointer;
        clearPeerPopAnchor();
        peerPopOpenMeta = { pop: null, trigger: null, fromPointer: false };
        if (trig && trig.isConnected && intModal?.open && __S.intModalKind === "peers") {
          const focusInside = pop.contains(document.activeElement);
          if (focusInside || !fromPointer) {
            try { trig.focus(fromPointer ? { preventScroll: true, focusVisible: false } : { preventScroll: true }); }
            catch { try { trig.focus(); } catch {} }
          }
        }
      });
      pop.addEventListener("keydown", (ev) => {
        if (ev.key === "Escape") {
          ev.preventDefault();
          ev.stopPropagation();
          const trig = peerPopOpenMeta.trigger;
          try { pop.hidePopover(); } catch {}
          if (trig?.isConnected) {
            try { trig.focus({ preventScroll: true }); } catch {}
          }
          return;
        }
        if (ev.key === "Tab") {
          try { pop.hidePopover(); } catch {}
          return;
        }
        if (!supportsFocusGroup() && ["ArrowDown", "ArrowUp", "Home", "End"].includes(ev.key)) {
          const items = [...pop.querySelectorAll(".pm-pop-list > button:not(:disabled)")];
          if (!items.length) return;
          const cur = items.indexOf(document.activeElement);
          const next = ev.key === "Home" ? 0
            : ev.key === "End" ? items.length - 1
            : cur < 0 ? 0
            : (cur + (ev.key === "ArrowUp" ? -1 : 1) + items.length) % items.length;
          ev.preventDefault();
          ev.stopImmediatePropagation();
          items[next]?.focus({ preventScroll: true });
        }
      });
    }
  }

  function populatePeerModePopover(tgt) {
    const d = __S.intModalDraft;
    const pop = $("#peer-mode-popover");
    if (!d || !pop || !tgt) return;
    let cur = d.genMode || "advise";
    if (tgt.kind === "add") cur = d.pairMode || "advise";
    else if (tgt.kind === "approve") {
      const p = (d.data?.peers || []).find((x) => x.id === tgt.peerId);
      cur = d.approveModes[tgt.peerId] || p?.mode || "advise";
    } else if (tgt.kind === "peer") {
      const p = (d.data?.peers || []).find((x) => x.id === tgt.peerId);
      cur = p?.mode || "advise";
    }
    const roleMenu = supportsFocusGroup() ? "" : ' role="menu"';
    const roleItem = supportsFocusGroup() ? "" : ' role="menuitemradio"';
    pop.innerHTML = `<div class="pm-pop-list" focusgroup="menu nomemory"${roleMenu}>${getPeerModes().map((m) => `
      <button type="button" class="pm-pop-item${m.id === cur ? " is-selected" : ""}"${roleItem} aria-checked="${m.id === cur}" data-pm-pick-mode="${m.id}">
        <div class="pm-pop-item-body">
          <div class="pm-pop-item-title">
            <span>${esc(m.label)}</span>
            ${m.rec ? `<span class="pm-pop-rec">${esc(m.rec)}</span>` : ""}
          </div>
          <div class="pm-pop-item-desc">${esc(m.desc)}</div>
        </div>
        <svg class="pm-pop-check" viewBox="0 0 24 24" aria-hidden="true"><path d="M5 13l4 4L19 7"/></svg>
      </button>`).join("")}</div>`;

    pop.querySelectorAll("[data-pm-pick-mode]").forEach((item) => {
      item.addEventListener("click", async () => {
        const next = item.dataset.pmPickMode;
        const fromPointer = item._ptr || false;
        peerPopOpenMeta.fromPointer = fromPointer;
        try { pop.hidePopover(); } catch {}
        if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;

        if (tgt.kind === "default") {
          if (d.genMode === next || d.defaultModeSaving) return;
          const prevMode = d.genMode || "advise";
          d.defaultModeSaving = true;
          // Optimistic echo so the label and popover selection move at once.
          d.genMode = next;
          patchPeerQRCard();
          try {
            const res = await api("/api/super/peers/settings", { method: "POST", body: { default_mode: next } });
            cachedPeerInvite = null;
            const savedMode = peerModeInfo(res?.default_mode || next).id;
            d.genMode = savedMode;
            if (d.data) d.data.default_mode = savedMode;
            const pr = await fetchSuperPeers({ force: true }).catch(() => null);
            if (pr && intModal?.open && __S.intModalKind === "peers" && __S.intModalDraft === d) {
              __S.peersPayload = pr;
              d.data = pr;
              d.genMode = peerModeInfo(pr?.default_mode || savedMode).id;
            }
            d._dataSig = peerDataSig(d.data);
            const cardOk = await ensurePeerInvite(false);
            if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
            if (!cardOk) {
              toast(tx("peer.defaultModeCardRefreshFailed", "默认模式已保存，但名片刷新失败，请点名片上的重试"), "attn");
            } else {
              toast(tx("peer.defaultModeSaved", "默认接待方式已设为「{mode}」", { mode: peerModeInfo(d.genMode).short }));
            }
          } catch (err) {
            if (__S.intModalDraft === d) {
              d.genMode = prevMode;
              if (d.data) d.data.default_mode = prevMode;
              d._dataSig = peerDataSig(d.data);
              patchPeerQRCard();
            }
            toast(err?.message || tx("peer.defaultModeSaveFailed", "默认接待方式保存失败，请稍后重试"), "attn");
          } finally {
            d.defaultModeSaving = false;
          }
        } else if (tgt.kind === "add") {
          d.pairMode = next;
          patchPeerScanPanel();
        } else if (tgt.kind === "approve") {
          d.approveModes[tgt.peerId] = next;
          patchPeerHeaderAndList();
        } else if (tgt.kind === "peer") {
          const p = (d.data?.peers || []).find((x) => x.id === tgt.peerId);
          if (!p || p.mode === next) return;
          d.busyPeerId = p.id;
          patchPeerHeaderAndList();
          try {
            await api(`/api/super/peers/${encodeURIComponent(p.id)}`, { method: "PATCH", body: { mode: next } });
            const pr = await fetchSuperPeers({ force: true });
            __S.peersPayload = pr;
            if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
            d.data = pr;
            d._dataSig = peerDataSig(pr);
            d.busyPeerId = "";
            patchPeerHeaderAndList();
            toast(tx("peer.peerModeSaved", "已调整「{name}」为{mode}", { name: p.name, mode: peerModeInfo(next).short }));
            if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
          } catch (err) {
            if (__S.intModalDraft === d) {
              d.busyPeerId = "";
              patchPeerHeaderAndList();
            }
            toast(err.message, "attn");
          }
        }
      });
      item.addEventListener("pointerdown", () => { item._ptr = true; });
    });
  }

  async function togglePeerPause(pid, pause) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
    const nextStatus = pause ? "paused" : "active";
    d.busyPeerId = pid;
    patchPeerHeaderAndList();
    try {
      await api(`/api/super/peers/${encodeURIComponent(pid)}`, { method: "PATCH", body: { status: nextStatus } });
      const pr = await fetchSuperPeers({ force: true });
      __S.peersPayload = pr;
      if (__S.intModalDraft !== d) return;
      d.data = pr;
      d._dataSig = peerDataSig(pr);
      d.busyPeerId = "";
      patchPeerHeaderAndList();
      toast(nextStatus === "paused" ? tx("peer.pausedPeerToast", "已暂停接收该狗友来信") : tx("peer.resumedPeerToast", "已恢复接收该狗友来信"));
      if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
    } catch (err) {
      if (__S.intModalDraft === d) { d.busyPeerId = ""; patchPeerHeaderAndList(); }
      toast(err.message, "attn");
    }
  }

  async function togglePeerAutoApprove(pid, next) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
    if (d.autoApproveBusyId === pid || d.busyPeerId === pid) return;
    const p = (d.data?.peers || []).find((x) => x.id === pid);
    if (!p || p.auto_approve_by_env === true || p.status === "revoked_by_peer" || p.status === "pending_incoming" || p.status === "pending_outgoing") return;
    const prevVal = p.auto_approve_send === true;
    const nextVal = !!next;
    if (prevVal === nextVal) return;
    d.autoApproveBusyId = pid;
    p.auto_approve_send = nextVal;
    patchPeerHeaderAndList();
    if (d.activeActionPeerId === pid && isPeerPopOpen($("#peer-action-popover"))) populatePeerActionPopover(pid);
    try {
      const res = await api(`/api/super/peers/${encodeURIComponent(pid)}`, {
        method: "PATCH",
        headers: { "X-Collie-UI-Action": "peer-auto-approve" },
        body: { auto_approve_send: nextVal },
      });
      const pr = await fetchSuperPeers({ force: true });
      __S.peersPayload = pr;
      if (__S.intModalDraft !== d) return;
      d.data = pr;
      d._dataSig = peerDataSig(pr);
      d.autoApproveBusyId = "";
      patchPeerHeaderAndList();
      if (d.activeActionPeerId === pid && isPeerPopOpen($("#peer-action-popover"))) populatePeerActionPopover(pid);
      const name = res?.peer?.name || p.name || pid;
      toast(nextVal
        ? tx("peer.autoApproveOnToast", "已开启「{name}」发信免确认，发出后仍会留回执", { name })
        : tx("peer.autoApproveOffToast", "已关闭「{name}」发信免确认，发信恢复审批确认", { name }));
      if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
    } catch (err) {
      if (__S.intModalDraft === d) {
        const cur = (d.data?.peers || []).find((x) => x.id === pid);
        if (cur) cur.auto_approve_send = prevVal;
        d.autoApproveBusyId = "";
        patchPeerHeaderAndList();
        if (d.activeActionPeerId === pid && isPeerPopOpen($("#peer-action-popover"))) populatePeerActionPopover(pid);
      }
      toast(err.message, "attn");
    }
  }

  function populatePeerActionPopover(peerId) {
    const d = __S.intModalDraft;
    const pop = $("#peer-action-popover");
    const p = (d?.data?.peers || []).find((x) => x.id === peerId);
    if (!d || !pop || !p) return;
    const showAddr = !!d.showAddrIds[p.id];
    const pingBusy = !!d.pingState[p.id]?.busy;
    const isPaused = p.status === "paused";
    const isRevoked = p.status === "revoked_by_peer";
    const isPending = p.status === "pending_incoming" || p.status === "pending_outgoing";
    const autoByEnv = p.auto_approve_by_env === true;
    const autoOn = !isRevoked && !isPending && (p.auto_approve_send === true || autoByEnv);
    const autoBusy = d.autoApproveBusyId === p.id;
    const autoDisabled = d.busyPeerId === p.id || autoBusy || isRevoked || isPending || autoByEnv;
    const autoTitle = autoByEnv
      ? tx("peer.autoApproveEnvTitle", "由环境变量白名单锁定开启")
      : isRevoked
        ? tx("peer.autoApproveRevokedTitle", "连接已失效，无法开启")
        : isPending
          ? tx("peer.autoApprovePendingTitle", "待对方确认后可开启")
          : tx("peer.autoApproveTip", "开启后发信跳过确认卡，发出后仍留回执");
    const restoreToggleFocus = pop.contains(document.activeElement) && document.activeElement?.dataset?.pmAct === "toggle-auto-approve";
    const roleMenu = supportsFocusGroup() ? "" : ' role="menu"';
    const roleItem = supportsFocusGroup() ? "" : ' role="menuitem"';
    pop.innerHTML = `<div class="pm-pop-list" focusgroup="menu nomemory"${roleMenu}>
      <button type="button" class="pm-pop-act"${roleItem} data-pm-act="history">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>
        <span>${esc(tx("peer.historyMenu", "查看双人对话"))}</span>
      </button>
      ${!isRevoked ? `<button type="button" class="pm-pop-act"${roleItem} data-pm-act="compose">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M22 2 11 13"/><path d="M22 2 15 22l-4-9-9-4Z"/></svg>
        <span>${esc(tx("peer.composeMenu", "发消息"))}</span>
      </button>` : ""}
      <button type="button" class="pm-pop-act"${roleItem} data-pm-act="search">
        <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="6.5"/><path d="m16 16 4.2 4.2"/></svg>
        <span>${esc(tx("peer.searchMenu", "搜索往来记录"))}</span>
      </button>
      <button type="button" class="pm-pop-act"${roleItem} data-pm-act="note">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 6h16M4 12h10M4 18h7"/></svg>
        <span>${esc(tx("peer.noteMenu", "修改备注"))}</span>
      </button>
      <button type="button" class="pm-pop-act"${roleItem} data-pm-act="rename">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z"/></svg>
        <span>${esc(tx("peer.renameMenu", "修改备注名"))}</span>
      </button>
      ${isRevoked ? `<button type="button" class="pm-pop-act"${roleItem} data-pm-act="copy-repair-cmd">
        <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
        <span>${esc(tx("peer.repairCopyCmdBtn", "复制重配口令"))}</span>
      </button>
      <button type="button" class="pm-pop-act"${roleItem} data-pm-act="open-card-reset">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/></svg>
        <span>${esc(tx("peer.openCardResetMenu", "查看名片 / 重置邀请"))}</span>
      </button>` : ""}
      ${!isRevoked ? `<button type="button" class="pm-pop-act"${roleItem} data-pm-act="ping" ${pingBusy ? "disabled" : ""}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12.55a11 11 0 0 1 14 0M8.5 16.05a6 6 0 0 1 7 0"/><circle cx="12" cy="19.5" r=".8" fill="currentColor" stroke="none"/></svg>
        <span>${esc(pingBusy ? tx("peer.pingBusy", "探测中…") : tx("peer.pingBtn", "测试连通"))}</span>
      </button>` : ""}
      <button type="button" class="pm-pop-act"${roleItem} data-pm-act="addr">
        <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M12 16v-4M12 8h.01"/></svg>
        <span>${esc(showAddr ? tx("peer.hideAddr", "隐藏连接详情") : tx("peer.showAddr", "查看连接详情"))}</span>
      </button>
      <hr class="pm-pop-div">
      <button type="button" class="pm-pop-act pm-pop-toggle${autoOn ? " is-on" : ""}" role="menuitemcheckbox" aria-checked="${autoOn ? "true" : "false"}" data-pm-act="toggle-auto-approve" title="${esc(autoTitle)}" ${autoDisabled ? "disabled" : ""}>
        <span class="pm-pop-toggle-lead">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M13 2 4 14h6l-1 8 9-12h-6l1-8Z"/></svg>
          <span>${esc(tx("peer.autoApproveLabel", "发信免确认"))}</span>
          ${autoByEnv ? `<span class="pm-pop-toggle-env">${esc(tx("peer.autoApproveEnvShort", "白名单"))}</span>` : ""}
        </span>
        <span class="pm-pop-switch" aria-hidden="true"></span>
      </button>
      ${!isRevoked ? `<button type="button" class="pm-pop-act"${roleItem} data-pm-act="toggle-pause">
        <svg viewBox="0 0 24 24" aria-hidden="true">${isPaused
          ? '<polygon points="6 4 20 12 6 20 6 4"/>'
          : '<rect x="6" y="5" width="4" height="14" rx="1"/><rect x="14" y="5" width="4" height="14" rx="1"/>'}</svg>
        <span>${esc(isPaused ? tx("peer.resumeRecv", "恢复接收") : tx("peer.pauseMenu", "停用接收"))}</span>
      </button>` : ""}
      <button type="button" class="pm-pop-act is-danger"${roleItem} data-pm-act="revoke">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 6h18M8 6V4a1 1 0 0 1 1-1h6a1 1 0 0 1 1 1v2M6 6l1 14a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-14"/></svg>
        <span>${esc(tx("peer.removeBlock", "移除 / 拉黑"))}</span>
      </button>
    </div>`;

    pop.querySelectorAll("[data-pm-act]").forEach((btn) => {
      btn.addEventListener("pointerdown", () => { btn._ptr = true; });
      btn.addEventListener("click", async (ev) => {
        const act = btn.dataset.pmAct;
        if (act === "toggle-auto-approve") {
          ev.stopPropagation();
          if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
          togglePeerAutoApprove(p.id, !(p.auto_approve_send === true));
          return;
        }
        peerPopOpenMeta.fromPointer = !!btn._ptr;
        try { pop.hidePopover(); } catch {}
        if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
        if (act === "history") {
          enterPeerHistory(p.id, { fallbackName: p.name });
          return;
        }
        if (act === "compose") {
          composeToPeer(p.id, p.name);
          return;
        }
        if (act === "search") {
          searchPeerInChat(p.id, { fallbackName: p.name });
          return;
        }
        if (act === "copy-repair-cmd") {
          copyMyPeerInviteForRepair(p.name || "", null, d, { mode: "command" });
          return;
        }
        if (act === "open-card-reset") {
          openPeerCardForRepair(d);
          return;
        }
        if (act === "ping") {
          d.pingState[p.id] = { busy: true, ok: false, msg: tx("peer.pingBusy", "探测中…") };
          patchPeerHeaderAndList();
          try {
            const res = await api(`/api/super/peers/${encodeURIComponent(p.id)}/ping`, { method: "POST" });
            const latTxt = Number(res.latency_ms) > 0 ? `${res.latency_ms}ms` : "<1ms";
            const okMsg = res.link_mode === "pull_server"
              ? (Number(res.outbox_pending) > 0
                  ? tx("peer.pingOnlinePending", "在线 · 暂存 {n} 条", { n: Number(res.outbox_pending) })
                  : tx("peer.pingOnline", "在线"))
              : tx("peer.pingOk", "已连通 · {lat}{paused}", { lat: latTxt, paused: res.paused ? tx("peer.pingRemotePaused", "（对方暂停）") : "" });
            d.pingState[p.id] = res.ok
              ? { busy: false, ok: true, msg: okMsg }
              : { busy: false, ok: false, msg: res.error || tx("peer.pingFailed", "连接失败") };
            if (res.ok || res.link_mode === "pull_server" || res.degraded || res.status === "revoked_by_peer") {
              const pr = await fetchSuperPeers({ force: true }).catch(() => null);
              if (pr && __S.intModalDraft === d) { __S.peersPayload = pr; d.data = pr; d._dataSig = peerDataSig(pr); }
              if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
            }
            if (__S.intModalDraft === d) patchPeerHeaderAndList();
          } catch (err) {
            if (__S.intModalDraft === d) {
              d.pingState[p.id] = { busy: false, ok: false, msg: err.message };
              patchPeerHeaderAndList();
            }
          }
        } else if (act === "note") {
          startPeerNote(p.id);
        } else if (act === "rename") {
          startPeerRename(p.id);
        } else if (act === "addr") {
          d.showAddrIds[p.id] = !d.showAddrIds[p.id];
          patchPeerHeaderAndList();
        } else if (act === "toggle-pause") {
          togglePeerPause(p.id, !isPaused);
        } else if (act === "revoke") {
          d.confirmRevokeId = d.confirmRevokeId === p.id ? "" : p.id;
          patchPeerHeaderAndList();
        }
      });
    });
    if (restoreToggleFocus) {
      pop.querySelector('[data-pm-act="toggle-auto-approve"]')?.focus({ preventScroll: true });
    }
  }

  function bindPeerPopoverTrigger(triggerEl, popId, onBeforeOpen) {
    if (!triggerEl) return;
    let wasOpenOnDown = false;
    triggerEl.addEventListener("pointerdown", () => {
      const pop = $(popId);
      wasOpenOnDown = isPeerPopOpen(pop) && peerPopAnchorEl === triggerEl;
    });
    triggerEl.addEventListener("click", (ev) => {
      ev.preventDefault();
      const pop = $(popId);
      if (!pop) return;
      if (wasOpenOnDown || (isPeerPopOpen(pop) && peerPopAnchorEl === triggerEl)) {
        wasOpenOnDown = false;
        try { pop.hidePopover(); } catch {}
        return;
      }
      wasOpenOnDown = false;
      const fromPointer = ev.detail !== 0;
      onBeforeOpen();
      openPeerPopover(pop, triggerEl, { fromPointer });
    });
    triggerEl.addEventListener("keydown", (ev) => {
      if (ev.key !== "ArrowDown") return;
      ev.preventDefault();
      const pop = $(popId);
      if (!pop) return;
      onBeforeOpen();
      openPeerPopover(pop, triggerEl, { fromPointer: false });
    });
  }

  const PEER_TAB_ORDER = ["friends", "card", "add"];
  function syncPeerTabInk({ animate = false } = {}) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal || !intModal.open) return;
    const tabsEl = $("#int-modal-tabs");
    const inkEl = $("#peer-tab-ink");
    const activeBtn = $(`#peer-tab-${d.tab}`);
    if (!tabsEl || tabsEl.hidden || !inkEl || !activeBtn) return;
    const x = activeBtn.offsetLeft || 0;
    const w = activeBtn.offsetWidth || 0;
    if (!w) return;
    d._tabInkSyncedSeq = d._tabInkReqSeq || 0;
    if (!animate || prefersPeerReducedMotion()) {
      tabsEl.classList?.remove("is-ink-anim");
      inkEl.style.transform = `translate3d(${x}px, 0, 0) scaleX(${w})`;
      tabsEl.classList?.add("has-ink");
      requestAnimationFrame(() => requestAnimationFrame(() => {
        if (tabsEl.classList?.contains("has-ink")) {
          tabsEl.classList.add("is-ink-anim");
        }
      }));
      return;
    }
    tabsEl.classList?.add("has-ink", "is-ink-anim");
    inkEl.style.transform = `translate3d(${x}px, 0, 0) scaleX(${w})`;
  }
  function schedulePeerTabInk({ animate = false, preferObserver = false } = {}) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal || !intModal.open) return;
    const req = (d._tabInkReqSeq = (d._tabInkReqSeq || 0) + 1);
    if (peerTabInkRAF && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(peerTabInkRAF);
      peerTabInkRAF = 0;
    }
    const commit = () => {
      peerTabInkRAF = 0;
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
      if (d._tabInkSyncedSeq === req) return;
      syncPeerTabInk({ animate });
    };
    if (typeof requestAnimationFrame !== "function") {
      commit();
      return;
    }
    if (preferObserver) {
      peerTabInkRAF = requestAnimationFrame(() => {
        peerTabInkRAF = 0;
        if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
        if (d._tabInkSyncedSeq === req) return;
        peerTabInkRAF = requestAnimationFrame(commit);
      });
    } else {
      peerTabInkRAF = requestAnimationFrame(commit);
    }
  }

  function syncPeerModalTabs() {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal) return;
    const inHist = !!d.historyPeerId;
    const tabsEl = $("#int-modal-tabs");
    if (tabsEl) tabsEl.hidden = inHist;
    for (const [id, key] of [
      ["#peer-tab-friends", "friends"],
      ["#peer-tab-card", "card"],
      ["#peer-tab-add", "add"],
    ]) {
      const el = $(id);
      if (!el) continue;
      const on = !inHist && d.tab === key;
      el.setAttribute("aria-selected", String(on));
      el.tabIndex = on ? 0 : -1;
      el.toggleAttribute?.("focusgroupstart", on);
    }
    const pFriends = $("#peer-panel-friends");
    const pHist = $("#peer-panel-history");
    const pCard = $("#peer-panel-card");
    const pAdd = $("#peer-panel-add");
    if (pFriends) pFriends.hidden = inHist || d.tab !== "friends";
    if (pHist) pHist.hidden = !inHist;
    if (pCard) pCard.hidden = inHist || d.tab !== "card";
    if (pAdd) pAdd.hidden = inHist || d.tab !== "add";
  }

  function isPeerLoopbackAddr(raw) {
    const s = String(raw || "").trim();
    if (!s) return true;
    try {
      const u = new URL(/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(s) ? s : `http://${s}`);
      const h = u.hostname.replace(/^\[|\]$/g, "").toLowerCase();
      return h === "localhost" || h === "::1" || h === "0:0:0:0:0:0:0:1" || /^127\./.test(h);
    } catch {
      return false;
    }
  }

  // A card whose every target is loopback can only reach this same machine,
  // so it is useless across devices (and is now refused by the Hub).
  function peerAddrsLoopbackOnly(addrs) {
    const list = Array.isArray(addrs) ? addrs.filter((a) => String(a || "").trim()) : [];
    return list.length > 0 && list.every((a) => isPeerLoopbackAddr(a));
  }

  function peerCardLoopbackOnly(d) {
    const addrs = (d?.invite?.addrs?.length ? d.invite.addrs : d?.data?.addrs) || [];
    return peerAddrsLoopbackOnly(addrs);
  }

  // Stable backend error codes (peer_loopback_only_generate / peer_loopback_card)
  // let the UI show localized guidance instead of the raw Chinese message.
  function peerErrorText(err) {
    const code = String(err?.code || "");
    if (code === "peer_loopback_only_generate") return tx("peer.loopbackOnlyGenErr", err?.message || "");
    if (code === "peer_loopback_card") return tx("peer.loopbackCardErr", err?.message || "");
    return err?.message || "";
  }

  function patchPeerQRCard() {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal) return;
    const data = d.data || { hub_id: "", hub_name: tx("peer.myCollie", "我的 Collie"), addrs: [] };
    // Treat a cached loopback-only card as no card at all: it can never pair
    // across devices, so never render its QR/link.
    const inv = d.invite && !peerAddrsLoopbackOnly(d.invite.addrs) ? d.invite : null;
    const addrsList = (inv?.addrs?.length ? inv.addrs : data.addrs) || [];
    const hasCardAddrsLoaded = !!(inv || Array.isArray(data.addrs));
    const loopbackOnlyCard = !d.inviteLoading && hasCardAddrsLoaded && peerAddrsLoopbackOnly(addrsList);
    const plate = $("#peer-qr-plate");
    const qrTarget = peerInviteJoinURL(inv) || inv?.invite_code || "";
    const qrSrc = qrTarget ? `demo-qr.png?text=${encodeURIComponent(qrTarget)}` : "";

    if (plate) {
      if (inv && qrSrc) {
        plate.classList.toggle("is-pulse", !!d.inviteLoading);
        let imgEl = $("#peer-qr-img", plate);
        if (!imgEl) {
          plate.innerHTML = `<img id="peer-qr-img" width="108" height="108" alt="${esc(tx("peer.qrImgAlt", "Collie 名片二维码"))}" src="${qrSrc}">`;
        } else if (imgEl.getAttribute("src") !== qrSrc) {
          imgEl.setAttribute("src", qrSrc);
        }
      } else {
        plate.classList.remove("is-pulse");
        if (d.inviteLoading) {
          plate.innerHTML = `<span class="int-spinner" aria-label="${esc(tx("peer.qrLoadingAria", "正在加载二维码"))}"></span>`;
        } else {
          const plateMsg = loopbackOnlyCard || d.inviteErrCode === "peer_loopback_only_generate"
            ? tx("peer.qrLoopbackOnly", "仅检测到回环地址")
            : (d.inviteErr ? tx("common.loadFailed", "加载失败") : tx("peer.qrWaiting", "等待加载"));
          plate.innerHTML = `<div class="pm-qr-fallback"><span>${esc(plateMsg)}</span><button type="button" class="btn xs" id="peer-invite-retry">${esc(tx("common.retry", "重试"))}</button></div>`;
          $("#peer-invite-retry", plate)?.addEventListener("click", () => {
            refreshPeerModalData().then(() => ensurePeerInvite(false));
          });
        }
      }
    }

    const displayName = inv?.hub_name || data.hub_name || d.hubNameInput || tx("peer.myCollie", "我的 Collie");
    setText($("#peer-hub-name-text"), displayName);
    if (!d.editingHubName) {
      const inp = $("#peer-hub-name");
      if (inp && inp.value !== displayName) inp.value = displayName;
    }

    const displayBio = String(
      data.hub_bio != null ? data.hub_bio
        : (inv?.hub_bio != null ? inv.hub_bio : (d.hubBioInput || ""))
    );
    syncPeerBioDisplay(d.editingHubBio ? (d.hubBioInput || displayBio) : displayBio);
    if (!d.editingHubBio) {
      d.hubBioInput = displayBio;
      const bioInp = $("#peer-bio-input");
      if (bioInp && bioInp.value !== displayBio) bioInp.value = displayBio;
    }

    const loopbackOnlyHint = loopbackOnlyCard && !d.inviteErr
      ? tx("peer.cardLoopbackHint", "当前 Hub 只有回环地址，无法生成可跨机使用的名片。请先配置可达的局域网或公网地址后再分享。")
      : "";

    const errEl = $("#peer-card-err");
    if (errEl) {
      const cardNotice = d.inviteErr || loopbackOnlyHint;
      errEl.hidden = !cardNotice;
      errEl.classList.toggle("is-hint", !d.inviteErr && !!loopbackOnlyHint);
      setText(errEl, cardNotice);
    }

    const copyBtn = $("#peer-copy-invite");
    if (copyBtn) copyBtn.disabled = !inv?.invite_code || loopbackOnlyCard;

    setText($("#peer-default-mode-label"), peerModeInfo(d.genMode).label);

    const addrsText = addrsList.length ? addrsList.map((a) => String(a).replace(/^https?:\/\//, "")).join(" · ") : "-";
    const addrsEl = $("#peer-adv-addrs");
    if (addrsEl) {
      setText(addrsEl, addrsText);
      addrsEl.title = addrsList.join(" · ");
    }
    const codeEl = $("#peer-adv-code");
    if (codeEl) {
      setText(codeEl, inv?.invite_code || (d.inviteLoading ? tx("common.loading", "加载中…") : "-"));
      codeEl.title = inv?.invite_code || "";
    }
    const cmdEl = $("#peer-adv-cmd");
    if (cmdEl) {
      const cmdTxt = peerCommandText(inv);
      setText(cmdEl, cmdTxt || (d.inviteLoading ? tx("common.loading", "加载中…") : "-"));
      cmdEl.title = cmdTxt;
    }
    setText($("#peer-adv-hub-id"), inv?.hub_id || data.hub_id || "-");

    const resetAsk = $("#peer-reset-ask");
    const resetDo = $("#peer-reset-do");
    const resetConfirm = $("#peer-reset-confirm");
    if (resetAsk) resetAsk.disabled = !!d.inviteLoading || loopbackOnlyCard;
    if (resetDo) resetDo.disabled = !!d.inviteLoading || loopbackOnlyCard;
    if (resetConfirm) resetConfirm.hidden = !d.resetConfirm;
  }

  function patchPeerScanPanel() {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal) return;
    const data = d.data || { hub_id: "" };
    const secureCtx = isPeerSecureContext();
    const mobileClient = isPeerMobileClient();
    const scanBtn = $("#peer-scan-toggle");
    if (scanBtn) {
      scanBtn.hidden = !secureCtx && !mobileClient;
      scanBtn.title = (!secureCtx && mobileClient) ? tx("peer.scanPhotoTitle", "拍照识别二维码") : "";
    }
    setText($("#peer-scan-toggle-lbl"), d.scanning ? tx("peer.scanStop", "停止扫码") : tx("peer.scanStart", "扫码"));
    const stageSlot = $("#peer-scan-stage-slot");
    if (stageSlot) {
      if (d.scanning) {
        if (!$("#peer-scan-video", stageSlot)) {
          stageSlot.innerHTML = `<div class="pm-scan-stage">
            <video id="peer-scan-video" autoplay playsinline muted></video>
            <div class="pm-scan-reticle" aria-hidden="true"></div>
            <div class="pm-scan-bar">
              <span>${esc(tx("peer.scanAimHint", "将镜头对准狗友的名片二维码"))}</span>
              <button type="button" id="peer-scan-stop-inline">${esc(tx("peer.scanStopBtn", "停止"))}</button>
            </div>
          </div>`;
          $("#peer-scan-stop-inline", stageSlot)?.addEventListener("click", () => {
            stopPeerCameraScan();
            patchPeerScanPanel();
          });
        }
        stageSlot.hidden = false;
      } else {
        stageSlot.hidden = true;
        if (stageSlot.innerHTML) stageSlot.innerHTML = "";
      }
    }
    const noteSlot = $("#peer-scan-note-slot");
    if (noteSlot) {
      noteSlot.hidden = !d.scanNote;
      setText(noteSlot, d.scanNote || "");
    }
    const pasteEl = $("#peer-paste-input");
    if (pasteEl) {
      if (pasteEl.value !== d.pasteRaw) pasteEl.value = d.pasteRaw;
      pasteEl.classList.toggle("has-code", String(d.pasteRaw || "").trim().length > 0);
    }
    const nameEl = $("#peer-pair-name");
    if (nameEl && nameEl.value !== d.pairName) nameEl.value = d.pairName;
    setText($("#peer-add-mode-label"), peerModeInfo(d.pairMode).label);

    const parsed = parsePeerInviteClient(d.pasteRaw, data.hub_id);
    const compactConfirmed = !!(parsed?.ok && !d.scanning);
    const inputWrap = $("#peer-add-input-wrap");
    if (inputWrap) inputWrap.hidden = compactConfirmed;

    const parsedSlot = $("#peer-scan-parsed-slot");
    if (parsedSlot) {
      if (!parsed) {
        parsedSlot.hidden = true;
        parsedSlot.classList.remove("is-err");
        parsedSlot.innerHTML = "";
      } else if (parsed.ok) {
        parsedSlot.hidden = false;
        parsedSlot.classList.remove("is-err");
        parsedSlot.innerHTML = `
          <div class="pm-parsed-left">
            <span class="pm-sdot ok" aria-hidden="true"></span>
            <div>
              <div class="pm-parsed-title">${esc(tx("peer.parsedTitle", "已识别「{name}」的名片", { name: parsed.payload.hub_name || parsed.payload.hub_id }))}</div>
              <div class="pm-parsed-sub">${esc(tx("peer.parsedSub", "点下方按钮即可向对方发送狗友申请"))}</div>
            </div>
          </div>
          <button type="button" class="pm-text-act" id="peer-clear-parsed-btn">${esc(tx("peer.parsedChange", "更换 / 扫码"))}</button>`;
        $("#peer-clear-parsed-btn", parsedSlot)?.addEventListener("click", () => {
          d.pasteRaw = "";
          d.pairName = "";
          d.fromInviteLink = false;
          d.pairErr = "";
          d.scanNote = "";
          patchPeerScanPanel();
          $("#peer-paste-input")?.focus();
        });
      } else {
        parsedSlot.hidden = false;
        parsedSlot.classList.add("is-err");
        parsedSlot.innerHTML = `
          <div class="pm-parsed-left">
            <span class="pm-sdot attn" aria-hidden="true"></span>
            <div class="pm-parsed-sub">${esc(parsed.error)}</div>
          </div>`;
      }
    }
    const errSlot = $("#peer-pair-err-slot");
    if (errSlot) {
      errSlot.hidden = !d.pairErr;
      errSlot.innerHTML = d.pairErr
        ? `<div class="pm-parsed-left"><span class="pm-sdot attn" aria-hidden="true"></span><div class="pm-parsed-sub">${esc(d.pairErr)}</div></div>`
        : "";
    }
    const submitBtn = $("#peer-pair-submit");
    if (submitBtn) {
      submitBtn.disabled = !(!d.pairing && !!parsed?.ok);
      setText(submitBtn, d.pairing ? tx("peer.sendReqBusy", "正在发送申请…") : tx("peer.sendReqBtn", "发送狗友申请"));
    }
  }

  const peerPencilSVG = (cls) => `<svg class="${cls}" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z"/></svg>`;
  const PEER_RENAME_PENCIL_SVG = peerPencilSVG("pm-rename-pencil");
  const PEER_NOTE_PENCIL_SVG = peerPencilSVG("pm-note-pencil");
  const PEER_BIO_PENCIL_SVG = peerPencilSVG("pm-bio-pencil");

  function peerNameCellHTML(p, d) {
    const pid = esc(p.id);
    if (d.renamingPeerId === p.id) {
      const draft = d.renameDraft != null ? d.renameDraft : (p.name || "");
      return `<form class="pm-rename-form" data-peer-rename-form="${pid}">
        <input type="text" class="pm-rename-input" data-peer-rename-input="${pid}" maxlength="40" autocomplete="off" spellcheck="false" aria-label="${esc(tx("peer.renameInputAria", "狗友备注名"))}" value="${esc(draft)}">
      </form>`;
    }
    return `<button type="button" class="pm-peer-name pm-rename-trigger" data-peer-rename="${pid}" title="${esc(tx("peer.renameNameTitle", "点击修改备注名"))}" aria-label="${esc(tx("peer.renameAria", "修改狗友备注名 {name}", { name: p.name }))}">
      <span class="pm-rename-text">${esc(p.name)}</span>${PEER_RENAME_PENCIL_SVG}
    </button>`;
  }

  function peerNoteCellHTML(p, d) {
    const pid = esc(p.id);
    if (d.noteEditingId === p.id) {
      const draft = d.noteDraft != null ? d.noteDraft : (p.note || "");
      return `<form class="pm-note-form" data-peer-note-form="${pid}">
        <input type="text" class="pm-note-input" data-peer-note-input="${pid}" maxlength="120" autocomplete="off" spellcheck="false" aria-label="${esc(tx("peer.noteInputAria", "狗友一句话备注"))}" value="${esc(draft)}">
      </form>`;
    }
    const note = String(p.note || "").trim();
    return `<button type="button" class="pm-peer-note${note ? "" : " is-empty"}" data-peer-note="${pid}" title="${esc(tx("peer.noteEditTitle", "点击修改备注"))}" aria-label="${esc(tx("peer.noteAria", "修改狗友备注 {name}", { name: p.name }))}">
      <span class="pm-note-text">${note ? esc(note) : esc(tx("peer.noteAdd", "添加一句备注…"))}</span>${PEER_NOTE_PENCIL_SVG}
    </button>`;
  }

  function pendingStage(p) {
    const d = __S.intModalDraft;
    if (!d.pendingDraft[p.id]) d.pendingDraft[p.id] = { name: p.name || "", note: p.note || "" };
    return d.pendingDraft[p.id];
  }

  function pendingNameCellHTML(p, d) {
    const pid = esc(p.id);
    if (d.pendingNameEditingId === p.id) {
      const draft = d.pendingNameDraft != null ? d.pendingNameDraft : pendingStage(p).name;
      return `<form class="pm-rename-form" data-peer-pending-name-form="${pid}">
        <input type="text" class="pm-rename-input" data-peer-pending-name-input="${pid}" maxlength="40" autocomplete="off" spellcheck="false" aria-label="${esc(tx("peer.pendingNameInputAria", "申请人昵称"))}" value="${esc(draft)}">
      </form>`;
    }
    const stage = d.pendingDraft[p.id] || { name: p.name || "" };
    return `<button type="button" class="pm-peer-name pm-rename-trigger" data-peer-pending-rename="${pid}" title="${esc(tx("peer.pendingRenameTitle", "点击修改申请昵称"))}" aria-label="${esc(tx("peer.pendingRenameAria", "修改申请人昵称 {name}", { name: p.name }))}">
      <span class="pm-rename-text">${esc(stage.name || p.name)}</span>${PEER_RENAME_PENCIL_SVG}
    </button>`;
  }

  function pendingNoteCellHTML(p, d) {
    const pid = esc(p.id);
    if (d.pendingNoteEditingId === p.id) {
      const draft = d.pendingNoteDraft != null ? d.pendingNoteDraft : pendingStage(p).note;
      return `<form class="pm-note-form" data-peer-pending-note-form="${pid}">
        <input type="text" class="pm-note-input" data-peer-pending-note-input="${pid}" maxlength="120" autocomplete="off" spellcheck="false" aria-label="${esc(tx("peer.noteInputAria", "狗友一句话备注"))}" value="${esc(draft)}">
      </form>`;
    }
    const stage = d.pendingDraft[p.id] || { note: p.note || "" };
    const note = String(stage.note || "").trim();
    return `<button type="button" class="pm-peer-note${note ? "" : " is-empty"}" data-peer-pending-note="${pid}" title="${esc(tx("peer.noteEditTitle", "点击修改备注"))}" aria-label="${esc(tx("peer.noteAria", "修改狗友备注 {name}", { name: p.name }))}">
      <span class="pm-note-text">${note ? esc(note) : esc(tx("peer.noteAdd", "添加一句备注…"))}</span>${PEER_NOTE_PENCIL_SVG}
    </button>`;
  }

  function focusPeerEditorInput(sel) {
    const inp = $("#peer-list-slot")?.querySelector?.(sel);
    if (inp) {
      inp.focus?.();
      if (typeof inp.select === "function") inp.select();
    }
  }

  function syncPeerTabBadges(peers, incoming) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal) return;
    if (!peers) {
      const data = d.data || { peers: [] };
      peers = Array.isArray(data.peers) ? data.peers : [];
      incoming = peers.filter((p) => p.status === "pending_incoming");
    }
    // Tab badge rules: show restrained amber badge when incoming > 0; hide total count at 0 or when pending badge is visible.
    const countEl = $("#peer-tab-friends-cnt");
    const badgeEl = $("#peer-tab-pending-badge");
    let badgeWidthChanged = false;
    if (countEl) {
      const nextTxt = String(peers.length);
      const nextHidden = peers.length === 0 || incoming.length > 0;
      if (countEl.textContent !== nextTxt || countEl.hidden !== nextHidden) badgeWidthChanged = true;
      setText(countEl, nextTxt);
      countEl.hidden = nextHidden;
    }
    if (badgeEl) {
      const nextTxt = String(incoming.length);
      const nextHidden = incoming.length === 0;
      if (badgeEl.textContent !== nextTxt || badgeEl.hidden !== nextHidden) badgeWidthChanged = true;
      setText(badgeEl, nextTxt);
      badgeEl.hidden = nextHidden;
    }
    if (badgeWidthChanged && d.tab === "friends" && intModal.open) {
      schedulePeerTabInk({ animate: false, preferObserver: true });
    }
  }

  function patchPeerHeaderAndList() {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal) return;
    const data = d.data || { hub_id: "", hub_name: tx("peer.myCollie", "我的 Collie"), enabled: true, addrs: [], peers: [], blocklist: [] };
    const peers = Array.isArray(data.peers) ? data.peers : [];
    const incoming = peers.filter((p) => p.status === "pending_incoming");
    const outgoing = peers.filter((p) => p.status === "pending_outgoing");
    const paired = peers.filter((p) => p.status !== "pending_incoming" && p.status !== "pending_outgoing");
    const blocklist = Array.isArray(data.blocklist) ? data.blocklist : [];

    syncPeerTabBadges(peers, incoming);

    const slot = $("#peer-list-slot");
    if (!slot) return;

    const blocklistHTML = blocklist.length ? `
      <details class="pm-fold" style="margin-top:6px">
        <summary>${esc(tx("peer.blocklistSummary", "已拉黑 ({n})", { n: blocklist.length }))}</summary>
        <div class="pm-adv-box">
          ${blocklist.map((b) => `
            <div class="pm-adv-row">
              <span style="font-size:12px;color:var(--pm-fg-2)">${esc(b.name || b.hub_id)} <span class="mono" style="font-size:11px;color:var(--pm-fg-3)">${esc(b.hub_id)}</span></span>
              <button type="button" class="pm-text-act" data-peer-unblock="${esc(b.hub_id)}">${esc(tx("peer.unblockBtn", "解除"))}</button>
            </div>`).join("")}
        </div>
      </details>` : "";

    if (!peers.length) {
      slot.innerHTML = `
        <div class="pm-empty-state">
          <h3>${esc(tx("peer.emptyTitle", "还没有好狗友"))}</h3>
          <p>${esc(tx("peer.emptyDesc", "分享名片给信任的伙伴，或粘贴对方邀请链接，即可跨人协查、同步变更知会与接力协作；对方无法触碰你的终端与文件。"))}</p>
          <div class="pm-empty-acts">
            <button type="button" class="btn primary" data-peer-jump-tab="card">${esc(tx("peer.emptyViewCard", "查看 Collie 名片"))}</button>
            <button type="button" class="pm-text-act" data-peer-jump-tab="add">${esc(tx("peer.emptyAdd", "添加狗友"))}</button>
          </div>
        </div>
        ${blocklistHTML}`;
      bindPeerListEvents(slot);
      reanchorOpenPeerPopovers(slot);
      return;
    }

    const incomingHTML = incoming.length ? `
      <section class="pm-req-group" aria-label="${esc(tx("peer.reqGroupAria", "待审批狗友申请"))}">
        <div class="pm-sec-eyebrow is-attn">
          <span>${esc(tx("peer.reqGroupTitle", "待你审批 · {n}", { n: incoming.length }))}</span>
          <span class="pm-sec-eyebrow-note">${esc(tx("peer.reqGroupNote", "通过前零收发权限"))}</span>
        </div>
        ${incoming.map((p) => {
          const busy = d.busyPeerId === p.id;
          const selMode = d.approveModes[p.id] || p.mode || "advise";
          const metaNote = p.created_at ? tx("peer.reqMetaAgo", "请求成为狗友 · {ago}", { ago: ago(p.created_at) }) : tx("peer.reqMeta", "请求成为狗友");
          return `<article class="pm-req-card">
            <div class="pm-req-top">
              <div class="pm-peer-ident">
                <span class="pm-sdot attn" aria-hidden="true"></span>
                <div class="pm-line1">${pendingNameCellHTML(p, d)}${pendingNoteCellHTML(p, d)}</div>
                <div class="pm-peer-meta"><span>${esc(metaNote)}</span></div>
              </div>
              <button type="button" class="pm-pick" aria-haspopup="menu" aria-expanded="false" data-peer-mode-target="approve" data-peer-id="${esc(p.id)}" ${busy ? "disabled" : ""}>
                <span class="pm-pick-txt">${esc(peerModeInfo(selMode).label)}</span>
                <svg class="pm-pick-chev" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9l6 6 6-6"/></svg>
              </button>
            </div>
            <div class="pm-req-acts">
              <button type="button" class="btn primary sm" data-peer-approve="${esc(p.id)}" ${busy ? "disabled" : ""}>${esc(busy ? tx("peer.processing", "处理中…") : tx("peer.approve", "通过"))}</button>
              <button type="button" class="pm-text-act" data-peer-reject="${esc(p.id)}" ${busy ? "disabled" : ""}>${esc(tx("peer.reject", "拒绝"))}</button>
              <span class="spacer"></span>
              <button type="button" class="pm-text-act is-danger" data-peer-reject-block="${esc(p.id)}" ${busy ? "disabled" : ""}>${esc(tx("peer.rejectBlock", "拒绝并拉黑"))}</button>
            </div>
          </article>`;
        }).join("")}
      </section>` : "";

    const rowsHTML = [...paired, ...outgoing].map((p) => {
      const busy = d.busyPeerId === p.id;
      if (p.status === "pending_outgoing") {
        return `<div class="pm-friend-row is-waiting">
          <div class="pm-friend-main is-single-act">
            <div class="pm-peer-ident">
              <span class="pm-sdot wait" aria-hidden="true"></span>
              <div class="pm-line1">${peerNameCellHTML(p, d)}${peerNoteCellHTML(p, d)}</div>
              <div class="pm-peer-meta"><span>${esc(tx("peer.outWaiting", "已发申请，等待对方通过"))}</span></div>
            </div>
            <div class="pm-friend-controls">
              <button type="button" class="pm-paused-tag" data-peer-cancel="${esc(p.id)}" ${busy ? "disabled" : ""}>${esc(tx("peer.withdraw", "撤回"))}</button>
            </div>
          </div>
        </div>`;
      }

      const isPaused = p.status === "paused";
      const isRevoked = p.status === "revoked_by_peer";
      const autoByEnv = p.auto_approve_by_env === true;
      const autoApprove = !isRevoked && (p.auto_approve_send === true || autoByEnv);
      const autoApproveBadge = autoApprove
        ? `<span class="pm-auto-meta" title="${esc(autoByEnv ? tx("peer.autoApproveEnvTitle", "由环境变量白名单锁定开启") : tx("peer.autoApproveTip", "开启后发信跳过确认卡，发出后仍留回执"))}">· ${esc(tx("peer.autoApproveMeta", "免确认"))}</span>`
        : "";
      const globalOff = data.enabled === false;
      const isPullOffline = p.link_mode === "pull_server" && p.status === "active" && !globalOff && !p.pull_online;
      const outboxPending = Number(p.outbox_pending) || 0;
      const dotCls = isRevoked ? "attn" : isPaused ? "paused" : (p.status === "active" && (globalOff || isPullOffline)) ? "muted" : "ok";
      const pendingSuffix = !isRevoked && outboxPending > 0
        ? ` · ${tx("peer.outboxPending", "暂存 {n} 条", { n: outboxPending })}`
        : "";
      const statusText = (isRevoked
        ? tx("peer.revokedStatus", "已失效 · 需重配")
          : isPaused
            ? tx("peer.pausedStatus", "已暂停接收")
            : globalOff
              ? tx("peer.row.globalPaused", "总开关已暂停")
              : tx("peer.todayActive", "今日 {n} 条{ago}", { n: Number(p.today_count) || 0, ago: p.last_ok_at ? ` · ${ago(p.last_ok_at)}` : "" })) + pendingSuffix;
      const ping = d.pingState[p.id];
      const showAddr = !!d.showAddrIds[p.id];
      const confirming = d.confirmRevokeId === p.id;
      const mInfo = peerModeInfo(p.mode || "advise");
      const cleanAddr = String(p.primary_addr || "").replace(/^https?:\/\//, "");
      const addrSummary = [cleanAddr, p.id ? `@${p.id}` : "", p.hub_id || ""].filter(Boolean).join(" · ");

      return `<div class="pm-friend-row${isPaused || isRevoked ? " is-paused" : ""}" data-peer-row-history="${esc(p.id)}" data-peer-name="${esc(p.name)}">
        <div class="pm-friend-main">
          <div class="pm-peer-ident is-clickable">
            <span class="pm-sdot ${dotCls}" aria-hidden="true"></span>
            <div class="pm-line1">${peerNameCellHTML(p, d)}${peerNoteCellHTML(p, d)}</div>
            <div class="pm-peer-meta tnum">
              <span>${esc(statusText)}</span>
              ${autoApproveBadge}
              ${ping?.msg ? `<span class="${ping.busy ? "pm-ping-busy" : ping.ok ? "pm-ping-ok" : "pm-ping-err"}" role="status">· ${esc(ping.msg)}</span>` : ""}
            </div>
          </div>
          <div class="pm-friend-controls">
            <button type="button" class="pm-row-act pm-hist-trigger" data-peer-history="${esc(p.id)}" data-peer-name="${esc(p.name)}" title="${esc(tx("peer.historyBtnTitle", "查看与 {name} 的双人往来对话", { name: p.name }))}" ${busy ? "disabled" : ""}>${esc(tx("peer.historyBtn", "对话"))}</button>
            ${!isRevoked ? `<button type="button" class="pm-row-act" data-peer-compose="${esc(p.id)}" data-peer-name="${esc(p.name)}" title="${esc(tx("peer.composeTitle", "一键在主对话给 {name} 发消息", { name: p.name }))}" ${busy ? "disabled" : ""}>${esc(tx("peer.composeBtn", "发信"))}</button>` : ""}
            <button type="button" class="pm-row-ico-act" data-peer-search="${esc(p.id)}" data-peer-name="${esc(p.name)}" aria-label="${esc(tx("peer.searchTitle", "在主对话中搜索与 {name} 的往来", { name: p.name }))}" title="${esc(tx("peer.searchTitle", "在主对话中搜索与 {name} 的往来", { name: p.name }))}" ${busy ? "disabled" : ""}>
              <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="6.5"/><path d="m16 16 4.2 4.2"/></svg>
            </button>
            ${isRevoked ? `<button type="button" class="pm-repair-btn" data-peer-copy-repair="${esc(p.id)}" data-peer-name="${esc(p.name)}" ${busy ? "disabled" : ""} title="${esc(tx("peer.repairCopyTitle", "复制我的邀请链接发给对方重新配对"))}">
              <svg viewBox="0 0 24 24" width="13" height="13" aria-hidden="true"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
              <span>${esc(tx("peer.repairCopyBtn", "复制邀请链接重配"))}</span>
            </button>` : isPaused ? `<button type="button" class="pm-paused-tag" data-peer-pause="${esc(p.id)}" aria-checked="false" title="${esc(tx("peer.resumeRecvTitle", "点击恢复接收"))}" ${busy ? "disabled" : ""}>${esc(tx("peer.pausedTag", "已停用"))}</button>` : `<button type="button" class="pm-pick is-quiet" aria-haspopup="menu" aria-expanded="false" data-peer-mode-target="peer" data-peer-id="${esc(p.id)}" title="${esc(tx("peer.adjustModeTitle", "调整接待方式"))}" ${busy ? "disabled" : ""}>
              <span class="pm-pick-txt">${esc(mInfo.short)}</span>
              <svg class="pm-pick-chev" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9l6 6 6-6"/></svg>
            </button>`}
            <button type="button" class="pm-more-btn" aria-haspopup="menu" aria-expanded="false" data-peer-more="${esc(p.id)}" aria-label="${esc(tx("peer.moreActsAria", "更多操作 {name}", { name: p.name }))}" title="${esc(tx("peer.moreActsTitle", "更多操作"))}" ${busy ? "disabled" : ""}>
              <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="5.5" cy="12" r="1.25" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.25" fill="currentColor" stroke="none"/><circle cx="18.5" cy="12" r="1.25" fill="currentColor" stroke="none"/></svg>
            </button>
          </div>
        </div>
        ${showAddr ? `<div class="pm-addr-drawer">
          <span>${esc(addrSummary || "-")}</span>
          <button type="button" class="pm-text-act" data-peer-hide-addr="${esc(p.id)}">${esc(tx("common.collapse", "收起"))}</button>
        </div>` : ""}
        ${confirming ? `<div class="pm-inline-confirm" role="alert">
          <span>${tx("peer.revokeConfirm", "断开与 <strong>{name}</strong> 的连接？", { name: esc(p.name) })}</span>
            <div class="pm-inline-confirm-btns">
              <button type="button" class="pm-text-act" data-peer-cancel-revoke>${esc(tx("common.cancel", "取消"))}</button>
              <button type="button" class="pm-text-act is-danger" data-peer-do-revoke="${esc(p.id)}" ${busy ? "disabled" : ""}>${esc(tx("peer.revokeOnly", "仅移除"))}</button>
              <button type="button" class="pm-text-act is-danger" data-peer-do-block="${esc(p.id)}" ${busy ? "disabled" : ""}>${esc(tx("peer.revokeAndBlock", "移除并拉黑"))}</button>
            </div>
        </div>` : ""}
      </div>`;
    }).join("");

    slot.innerHTML = `
      ${incomingHTML}
      ${rowsHTML ? `<div class="pm-friend-list">${rowsHTML}</div>` : ""}
      ${blocklistHTML}
      <div class="pm-privacy-foot">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3l7 3v6c0 4.5-3 7.8-7 9-4-1.2-7-4.5-7-9V6l7-3Z"/><path d="M9.5 12.2l1.8 1.8 3.6-3.8"/></svg>
        <span>${esc(tx("peer.footerPrivacy", "狗友仅能向收件箱发消息，无法访问本机终端、文件与记忆"))}</span>
      </div>`;

    bindPeerListEvents(slot);
    reanchorOpenPeerPopovers(slot);
  }

  // ── Inline note rename for added pals (name cell trigger + ⋯ menu) ──
  async function startPeerRename(pid) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal?.open) return;
    const p = (d.data?.peers || []).find((x) => x.id === pid);
    if (!p) return;
    if (d.noteEditingId === pid) {
      await commitPeerNote(pid, true);
      if (d.noteEditingId === pid) return;
    }
    const cur = (d.data?.peers || []).find((x) => x.id === pid) || p;
    clearTimeout(d.renameBlurTimer);
    d.renameBlurTimer = 0;
    d.renamingPeerId = pid;
    d.renameDraft = cur.name || "";
    d.renameBusyId = "";
    patchPeerHeaderAndList();
    const inp = $("#peer-list-slot")?.querySelector?.(`[data-peer-rename-input="${pid}"]`);
    if (inp) {
      inp.focus?.();
      if (typeof inp.select === "function") inp.select();
    }
  }

  async function commitPeerRename(pid, save) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
    if (d.renamingPeerId !== pid || d.renameBusyId === pid) return;
    clearTimeout(d.renameBlurTimer);
    d.renameBlurTimer = 0;
    const slot = $("#peer-list-slot");
    const inp = slot?.querySelector?.(`[data-peer-rename-input="${pid}"]`);
    const p = (d.data?.peers || []).find((x) => x.id === pid);
    const curName = String(p?.name || "").trim();
    const next = String(inp?.value != null ? inp.value : (d.renameDraft || "")).trim();

    if (!save || !next || next === curName) {
      const emptySave = save && !next;
      d.renamingPeerId = "";
      d.renameDraft = "";
      patchPeerHeaderAndList();
      if (emptySave) toast(tx("peer.renameEmptyToast", "备注名不能为空"), "attn");
      const trig = $("#peer-list-slot")?.querySelector?.(`[data-peer-rename="${pid}"]`);
      trig?.focus?.();
      return;
    }

    d.renameBusyId = pid;
    d.renameDraft = next;
    if (inp) inp.disabled = true;
    try {
      const res = await api(`/api/super/peers/${encodeURIComponent(pid)}`, {
        method: "PATCH",
        body: { name: next },
      });
      const pr = await fetchSuperPeers({ force: true });
      __S.peersPayload = pr;
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
      d.data = pr;
      d._dataSig = peerDataSig(pr);
      if (d.renamingPeerId === pid) {
        d.renamingPeerId = "";
        d.renameDraft = "";
      }
      d.renameBusyId = "";
      patchPeerHeaderAndList();
      toast(tx("peer.renamedToast", "已更新「{name}」的备注名", { name: res?.peer?.name || next }));
      if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
    } catch (err) {
      if (__S.intModalDraft !== d) return;
      d.renameBusyId = "";
      if (d.renamingPeerId === pid) {
        // Keep the editor mounted with the attempted value for retry / Esc.
        d.renameDraft = next;
        patchPeerHeaderAndList();
        const again = $("#peer-list-slot")?.querySelector?.(`[data-peer-rename-input="${pid}"]`);
        if (again) {
          again.focus?.();
          if (typeof again.select === "function") again.select();
        }
      } else {
        patchPeerHeaderAndList();
      }
      toast(err.message, "attn");
    }
  }

  // ── Inline one-line note for added pals (faint subtext cell) ──
  async function startPeerNote(pid) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal?.open) return;
    const p = (d.data?.peers || []).find((x) => x.id === pid);
    if (!p) return;
    if (d.renamingPeerId === pid) {
      await commitPeerRename(pid, true);
      if (d.renamingPeerId === pid) return;
    }
    const cur = (d.data?.peers || []).find((x) => x.id === pid) || p;
    clearTimeout(d.noteBlurTimer);
    d.noteBlurTimer = 0;
    d.noteEditingId = pid;
    d.noteDraft = cur.note || "";
    d.noteBusyId = "";
    patchPeerHeaderAndList();
    focusPeerEditorInput(`[data-peer-note-input="${pid}"]`);
  }

  async function commitPeerNote(pid, save) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
    if (d.noteEditingId !== pid || d.noteBusyId === pid) return;
    clearTimeout(d.noteBlurTimer);
    d.noteBlurTimer = 0;
    const slot = $("#peer-list-slot");
    const inp = slot?.querySelector?.(`[data-peer-note-input="${pid}"]`);
    const p = (d.data?.peers || []).find((x) => x.id === pid);
    const curNote = String(p?.note || "").trim();
    const next = String(inp?.value != null ? inp.value : (d.noteDraft || "")).trim();

    if (!save || next === curNote) {
      d.noteEditingId = "";
      d.noteDraft = "";
      patchPeerHeaderAndList();
      const trig = slot?.querySelector?.(`[data-peer-note="${pid}"]`);
      trig?.focus?.();
      return;
    }

    d.noteBusyId = pid;
    d.noteDraft = next;
    if (inp) inp.disabled = true;
    try {
      const res = await api(`/api/super/peers/${encodeURIComponent(pid)}`, {
        method: "PATCH",
        body: { note: next },
      });
      const pr = await fetchSuperPeers({ force: true });
      __S.peersPayload = pr;
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
      d.data = pr;
      d._dataSig = peerDataSig(pr);
      if (d.noteEditingId === pid) {
        d.noteEditingId = "";
        d.noteDraft = "";
      }
      d.noteBusyId = "";
      patchPeerHeaderAndList();
      const name = res?.peer?.name || p?.name || "";
      toast(next
        ? tx("peer.noteSavedToast", "已更新「{name}」的备注", { name })
        : tx("peer.noteClearedToast", "已清除「{name}」的备注", { name }));
      if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
    } catch (err) {
      if (__S.intModalDraft !== d) return;
      d.noteBusyId = "";
      if (d.noteEditingId === pid) {
        // Keep the editor mounted with the attempted value for retry / Esc.
        d.noteDraft = next;
        patchPeerHeaderAndList();
        const again = $("#peer-list-slot")?.querySelector?.(`[data-peer-note-input="${pid}"]`);
        if (again) {
          again.focus?.();
          if (typeof again.select === "function") again.select();
        }
      } else {
        patchPeerHeaderAndList();
      }
      toast(err.message, "attn");
    }
  }

  function flushPendingStageInputs(pid) {
    const d = __S.intModalDraft;
    const p = (d.data?.peers || []).find((x) => x.id === pid);
    const stage = d.pendingDraft[pid] || { name: p?.name || "", note: p?.note || "" };
    const slot = $("#peer-list-slot");
    const nameInp = slot?.querySelector?.(`[data-peer-pending-name-input="${pid}"]`);
    const noteInp = slot?.querySelector?.(`[data-peer-pending-note-input="${pid}"]`);
    if (nameInp) {
      const nv = String(nameInp.value ?? "").trim();
      // Names are required: a blank mounted value keeps the seeded/staged name.
      if (nv) stage.name = nv;
    }
    if (noteInp) stage.note = String(noteInp.value ?? "").trim();
    d.pendingDraft[pid] = stage;
    clearTimeout(d.pendingNameBlurTimer);
    d.pendingNameBlurTimer = 0;
    clearTimeout(d.pendingNoteBlurTimer);
    d.pendingNoteBlurTimer = 0;
    return stage;
  }

  function startPendingNameEdit(pid) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal?.open) return;
    const p = (d.data?.peers || []).find((x) => x.id === pid);
    if (!p || p.status !== "pending_incoming") return;
    if (d.pendingNoteEditingId === pid) {
      flushPendingStageInputs(pid);
      d.pendingNoteEditingId = "";
      d.pendingNoteDraft = "";
    }
    const stage = pendingStage(p);
    clearTimeout(d.pendingNameBlurTimer);
    d.pendingNameBlurTimer = 0;
    d.pendingNameEditingId = pid;
    d.pendingNameDraft = stage.name;
    patchPeerHeaderAndList();
    focusPeerEditorInput(`[data-peer-pending-name-input="${pid}"]`);
  }

  function commitPendingNameEdit(pid, save) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
    if (d.pendingNameEditingId !== pid) return;
    clearTimeout(d.pendingNameBlurTimer);
    d.pendingNameBlurTimer = 0;
    const slot = $("#peer-list-slot");
    const inp = slot?.querySelector?.(`[data-peer-pending-name-input="${pid}"]`);
    const p = (d.data?.peers || []).find((x) => x.id === pid);
    const stage = p ? pendingStage(p) : (d.pendingDraft[pid] ||= { name: "", note: "" });
    const next = String(inp?.value != null ? inp.value : (d.pendingNameDraft || "")).trim();
    d.pendingNameEditingId = "";
    d.pendingNameDraft = "";
    if (save && next) {
      stage.name = next;
    } else if (save && !next) {
      // Names are required: keep the seeded/staged name and nudge the user.
      toast(tx("peer.renameEmptyToast", "备注名不能为空"), "attn");
    }
    patchPeerHeaderAndList();
    const trig = slot?.querySelector?.(`[data-peer-pending-rename="${pid}"]`);
    trig?.focus?.();
  }

  function startPendingNoteEdit(pid) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal?.open) return;
    const p = (d.data?.peers || []).find((x) => x.id === pid);
    if (!p || p.status !== "pending_incoming") return;
    if (d.pendingNameEditingId === pid) {
      flushPendingStageInputs(pid);
      d.pendingNameEditingId = "";
      d.pendingNameDraft = "";
    }
    const stage = pendingStage(p);
    clearTimeout(d.pendingNoteBlurTimer);
    d.pendingNoteBlurTimer = 0;
    d.pendingNoteEditingId = pid;
    d.pendingNoteDraft = stage.note;
    patchPeerHeaderAndList();
    focusPeerEditorInput(`[data-peer-pending-note-input="${pid}"]`);
  }

  function commitPendingNoteEdit(pid, save) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
    if (d.pendingNoteEditingId !== pid) return;
    clearTimeout(d.pendingNoteBlurTimer);
    d.pendingNoteBlurTimer = 0;
    const slot = $("#peer-list-slot");
    const inp = slot?.querySelector?.(`[data-peer-pending-note-input="${pid}"]`);
    const p = (d.data?.peers || []).find((x) => x.id === pid);
    const stage = p ? pendingStage(p) : (d.pendingDraft[pid] ||= { name: "", note: "" });
    const next = String(inp?.value != null ? inp.value : (d.pendingNoteDraft || "")).trim();
    d.pendingNoteEditingId = "";
    d.pendingNoteDraft = "";
    if (save) stage.note = next;
    patchPeerHeaderAndList();
    const trig = slot?.querySelector?.(`[data-peer-pending-note="${pid}"]`);
    trig?.focus?.();
  }

  function collectPendingStage(pid) {
    const d = __S.intModalDraft;
    const stage = flushPendingStageInputs(pid);
    d.pendingNameEditingId = "";
    d.pendingNameDraft = "";
    d.pendingNoteEditingId = "";
    d.pendingNoteDraft = "";
    return stage;
  }

  async function runPeerApprove(pid) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
    const p = (d.data?.peers || []).find((x) => x.id === pid);
    if (!p || p.status !== "pending_incoming") return;
    const stage = collectPendingStage(pid);
    const mode = d.approveModes[pid] || "";
    d.busyPeerId = pid;
    patchPeerHeaderAndList();
    try {
      const body = { name: stage.name || p.name || "", note: stage.note || "" };
      if (mode) body.mode = mode;
      const res = await api(`/api/super/peers/${encodeURIComponent(pid)}/approve`, {
        method: "POST",
        body,
      });
      const pr = await fetchSuperPeers({ force: true });
      __S.peersPayload = pr;
      if (__S.intModalDraft !== d) return;
      d.data = pr;
      d._dataSig = peerDataSig(pr);
      delete d.approveModes[pid];
      delete d.pendingDraft[pid];
      d.pendingNameEditingId = "";
      d.pendingNameDraft = "";
      d.pendingNoteEditingId = "";
      d.pendingNoteDraft = "";
      d.busyPeerId = "";
      patchPeerHeaderAndList();
      toast(tx("peer.approvedToast", "已通过「{name}」的狗友申请", { name: res.peer?.name || stage.name || tx("peer.short", "狗友") }));
      if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
    } catch (err) {
      if (__S.intModalDraft === d) { d.busyPeerId = ""; patchPeerHeaderAndList(); }
      toast(err.message, "attn");
    }
  }

  // ── One-line bio on the local Collie card (settings {bio}) ──
  function syncPeerBioDisplay(bio) {
    const textEl = $("#peer-bio-text");
    if (!textEl) return;
    const value = String(bio || "").trim();
    textEl.textContent = value || tx("peer.bioPlaceholder", "一句话简介（可选，告诉狗友你擅长什么）");
    textEl.classList.toggle("is-empty", !value);
  }

  function startPeerBioEdit() {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal?.open) return;
    clearTimeout(d.bioBlurTimer);
    d.bioBlurTimer = 0;
    d.editingHubBio = true;
    const dispBtn = $("#peer-bio-display-btn");
    const form = $("#peer-bio-editor-form");
    const inp = $("#peer-bio-input");
    if (dispBtn) dispBtn.hidden = true;
    if (form) form.hidden = false;
    if (inp) {
      inp.value = d.data?.hub_bio || d.hubBioInput || "";
      inp.focus?.();
      if (typeof inp.select === "function") inp.select();
    }
  }

  async function commitPeerBio(save) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
    if (!d.editingHubBio || d.savingHubBio) return;
    clearTimeout(d.bioBlurTimer);
    d.bioBlurTimer = 0;
    const form = $("#peer-bio-editor-form");
    const dispBtn = $("#peer-bio-display-btn");
    const inp = $("#peer-bio-input");
    if (form) form.hidden = true;
    if (dispBtn) dispBtn.hidden = false;
    d.editingHubBio = false;
    const curBio = String(d.data?.hub_bio || d.hubBioInput || "").trim();
    const next = String(inp?.value != null ? inp.value : (d.hubBioInput || "")).trim();
    if (!save || next === curBio) {
      if (inp) inp.value = curBio;
      syncPeerBioDisplay(curBio);
      return;
    }
    d.savingHubBio = true;
    d.hubBioInput = next;
    syncPeerBioDisplay(next);
    try {
      await api("/api/super/peers/settings", { body: { bio: next } });
      const pr = await fetchSuperPeers({ force: true });
      __S.peersPayload = pr;
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
      d.data = pr;
      d._dataSig = peerDataSig(pr);
      d.hubBioInput = pr.hub_bio || next;
      d.invitesByMode = {};
      cachedPeerInvite = null;
      d.savingHubBio = false;
      syncPeerBioDisplay(d.hubBioInput);
      await ensurePeerInvite(false);
      toast(next
        ? tx("peer.bioUpdatedToast", "名片简介已更新，新的狗友申请会看到它")
        : tx("peer.bioClearedToast", "已清除名片简介"));
    } catch (err) {
      if (__S.intModalDraft !== d) return;
      d.savingHubBio = false;
      d.hubBioInput = curBio;
      syncPeerBioDisplay(curBio);
      toast(err.message, "attn");
    }
  }

  function switchPeerTab(next) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers") return;
    if (next !== "friends" && next !== "card" && next !== "add") return;
    const prev = d.tab;
    const prevIdx = PEER_TAB_ORDER.indexOf(prev);
    const nextIdx = PEER_TAB_ORDER.indexOf(next);
    const dir = nextIdx >= prevIdx ? 1 : -1;
    const didChange = prev !== next;
    hidePeerPopovers({ instant: true });
    stopPeerCameraScan();
    if (peerPanelAnim) {
      try { peerPanelAnim.cancel(); } catch {}
      peerPanelAnim = null;
    }
    d.tab = next;
    // Leaving the friends list abandons any in-flight inline rename editor.
    clearTimeout(d.renameBlurTimer);
    d.renameBlurTimer = 0;
    d.renamingPeerId = "";
    d.renameDraft = "";
    clearTimeout(d.noteBlurTimer);
    d.noteBlurTimer = 0;
    d.noteEditingId = "";
    d.noteDraft = "";
    d.noteBusyId = "";
    clearTimeout(d.pendingNameBlurTimer);
    d.pendingNameBlurTimer = 0;
    d.pendingNameEditingId = "";
    d.pendingNameDraft = "";
    clearTimeout(d.pendingNoteBlurTimer);
    d.pendingNoteBlurTimer = 0;
    d.pendingNoteEditingId = "";
    d.pendingNoteDraft = "";
    d.pairErr = "";
    syncPeerModalTabs();
    $("#int-modal-body").scrollTop = 0;
    if (next === "friends") patchPeerHeaderAndList();
    else if (next === "card") { patchPeerQRCard(); patchPeerCardAvatar(); patchPeerNameGuidance(); ensurePeerInvite(false); }
    else if (next === "add") patchPeerScanPanel();
    syncPeerTabInk({ animate: didChange });

    const activePanel = $(`#peer-panel-${next}`);
    if (didChange && activePanel && !prefersPeerReducedMotion() && typeof activePanel.animate === "function") {
      peerPanelAnim = activePanel.animate(
        [
          { opacity: 0, transform: `translate3d(${dir * 4}px, 0, 0)` },
          { opacity: 1, transform: "translate3d(0, 0, 0)" },
        ],
        {
          duration: 155,
          easing: "cubic-bezier(0.22, 1, 0.36, 1)",
        }
      );
      peerPanelAnim.onfinish = () => { peerPanelAnim = null; };
      peerPanelAnim.oncancel = () => { peerPanelAnim = null; };
    }
  }

  function renderPeerModal() {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !intModal) return;
    const data = d.data || { hub_id: "", hub_name: tx("peer.myCollie", "我的 Collie"), enabled: true, addrs: [], peers: [], blocklist: [] };
    const peers = Array.isArray(data.peers) ? data.peers : [];
    const pendingInCnt = peers.filter((x) => x.status === "pending_incoming").length;

    bindPeerPopoverGlobals();

    $("#int-modal-title").textContent = tx("peer.title", "Collie 的好狗友");
    if (!d._mounted || d._mountedLang !== curLang()) {
      d._mounted = true;
      d._mountedLang = curLang();
      $("#int-modal-icon").innerHTML = INT_ICONS.peers;
      $("#int-modal-title").textContent = tx("peer.title", "Collie 的好狗友");
      $("#int-modal-sub").textContent = "";
      $("#int-modal-state").innerHTML = "";

      const tabsEl = $("#int-modal-tabs");
      if (tabsEl) {
        tabsEl.hidden = false;
        tabsEl.classList?.remove("has-ink", "is-ink-anim");
        tabsEl.setAttribute("role", "tablist");
        tabsEl.setAttribute("focusgroup", "tablist nomemory");
        tabsEl.setAttribute("aria-label", tx("peer.tabsAria", "Collie 的好狗友视图"));
        tabsEl.innerHTML = `
          <button type="button" role="tab" id="peer-tab-friends" data-peer-tab="friends" aria-controls="peer-panel-friends" aria-selected="${d.tab === "friends"}" ${d.tab === "friends" ? "focusgroupstart" : ""}>
            <span>${esc(tx("peer.tabFriends", "狗友"))}</span>
            <span class="pm-tab-count" id="peer-tab-friends-cnt" ${peers.length === 0 || pendingInCnt > 0 ? "hidden" : ""}>${peers.length}</span>
            <span class="pm-tab-pending-pill" id="peer-tab-pending-badge" title="${esc(tx("peer.tabPendingTitle", "待审批申请"))}" ${pendingInCnt ? "" : "hidden"}>${pendingInCnt || ""}</span>
          </button>
          <button type="button" role="tab" id="peer-tab-card" data-peer-tab="card" aria-controls="peer-panel-card" aria-selected="${d.tab === "card"}" ${d.tab === "card" ? "focusgroupstart" : ""}>
            <span>${esc(tx("peer.tabCard", "Collie 名片"))}</span>
          </button>
          <button type="button" role="tab" id="peer-tab-add" data-peer-tab="add" aria-controls="peer-panel-add" aria-selected="${d.tab === "add"}" ${d.tab === "add" ? "focusgroupstart" : ""}>
            <span>${esc(tx("peer.tabAdd", "添加狗友"))}</span>
          </button>
          <span class="pm-tab-ink" id="peer-tab-ink" aria-hidden="true"></span>`;
        if (peerTabResizeObserver) {
          try { peerTabResizeObserver.disconnect(); } catch {}
          peerTabResizeObserver = null;
        }
        if (typeof ResizeObserver === "function") {
          peerTabResizeObserver = new ResizeObserver(() => syncPeerTabInk({ animate: false }));
          try { peerTabResizeObserver.observe(tabsEl); } catch {}
        }
        if (document.fonts?.ready) {
          const bindFontsReady = () => {
            if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
            try {
              document.fonts.ready.then(() => {
                if (intModal?.open && __S.intModalKind === "peers" && __S.intModalDraft === d) {
                  syncPeerTabInk({ animate: false });
                }
              }).catch(() => {});
            } catch {}
          };
          if (typeof requestAnimationFrame === "function") requestAnimationFrame(bindFontsReady);
          else bindFontsReady();
        }
      }

      $("#int-modal-body").innerHTML = `
        <div class="pm-panel" id="peer-panel-friends" role="tabpanel" aria-labelledby="peer-tab-friends" ${!d.historyPeerId && d.tab === "friends" ? "" : "hidden"}>
          <div class="pm-panel-pad" id="peer-list-slot"></div>
        </div>
        <div class="pm-panel is-history" id="peer-panel-history" role="region" aria-labelledby="int-modal-title" ${d.historyPeerId ? "" : "hidden"}>
          <div class="pm-hist-shell" id="peer-history-slot"></div>
        </div>
        <div class="pm-panel" id="peer-panel-card" role="tabpanel" aria-labelledby="peer-tab-card" ${!d.historyPeerId && d.tab === "card" ? "" : "hidden"}>
          <div class="pm-panel-pad is-card">
            <section class="pm-card-hero" aria-label="${esc(tx("peer.cardHeroAria", "Collie 名片"))}">
              <div class="pm-qr-plate" id="peer-qr-plate" aria-label="${esc(tx("peer.qrPlateAria", "Collie 名片二维码"))}"></div>
              <div class="pm-card-info">
                <div class="pm-inline-name-row">
                  <button type="button" class="pm-inline-name-btn" id="peer-name-display-btn" title="${esc(tx("peer.editNameTitle", "点击修改名片昵称"))}">
                    <span class="pm-inline-name-text" id="peer-hub-name-text">${esc(data.hub_name || tx("peer.myCollie", "我的 Collie"))}</span>
                    <svg class="pm-inline-name-pencil" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z"/></svg>
                  </button>
                  <form class="pm-inline-name-editor" id="peer-name-editor-form" hidden>
                    <input type="text" class="pm-inline-name-input" id="peer-hub-name" maxlength="40" aria-label="${esc(tx("peer.nameInputAria", "名片昵称"))}" placeholder="${esc(tx("peer.nameInputPlaceholder", "输入 Collie 昵称"))}" value="${esc(d.hubNameInput)}">
                    <button type="submit" class="icon-btn" id="peer-hub-name-save" aria-label="${esc(tx("peer.saveNameAria", "保存昵称"))}" title="${esc(tx("peer.saveNameTitle", "保存 (Enter)"))}">
                      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 13l4 4L19 7"/></svg>
                    </button>
                  </form>
                </div>
                <button type="button" class="pm-name-hint" id="peer-name-hint" hidden>
                  <svg class="pm-name-hint-ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M9 18h6"/><path d="M10 21h4"/><path d="M12 3a6 6 0 0 0-3.6 10.8c.6.5 1 1.2 1.1 2h5c.1-.8.5-1.5 1.1-2A6 6 0 0 0 12 3Z"/></svg>
                  <span class="pm-name-hint-txt">${esc(tx("peer.nameHint", "建议填一个好认的名字，方便狗友认出你"))}</span>
                  <span class="pm-name-hint-cta">${esc(tx("peer.nameHintCta", "去填写"))}</span>
                </button>
                <div class="pm-bio-row">
                  <button type="button" class="pm-bio-display-btn" id="peer-bio-display-btn" title="${esc(tx("peer.bioEditTitle", "点击修改一句话简介"))}" aria-label="${esc(tx("peer.bioEditTitle", "点击修改一句话简介"))}">
                    <span class="pm-bio-text${data.hub_bio ? "" : " is-empty"}" id="peer-bio-text">${esc(data.hub_bio || tx("peer.bioPlaceholder", "一句话简介（可选，告诉狗友你擅长什么）"))}</span>${PEER_BIO_PENCIL_SVG}
                  </button>
                  <form class="pm-bio-editor" id="peer-bio-editor-form" hidden>
                    <input type="text" class="pm-bio-input" id="peer-bio-input" maxlength="80" autocomplete="off" spellcheck="false" aria-label="${esc(tx("peer.bioInputAria", "一句话简介"))}" placeholder="${esc(tx("peer.bioPlaceholder", "一句话简介（可选，告诉狗友你擅长什么）"))}" value="${esc(d.hubBioInput)}">
                    <button type="submit" class="icon-btn" id="peer-bio-save" aria-label="${esc(tx("peer.saveBioAria", "保存简介"))}" title="${esc(tx("peer.saveBioTitle", "保存 (Enter)"))}">
                      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 13l4 4L19 7"/></svg>
                    </button>
                  </form>
                </div>
                <p class="pm-card-desc">${esc(tx("peer.cardDescShort", "扫码或点链接发起申请，经你同意后接通。"))}</p>
                <p class="pm-card-err" id="peer-card-err" role="alert" hidden></p>
                <div class="pm-card-cta-row">
                  <button type="button" class="btn primary" id="peer-copy-invite" disabled>
                    <svg id="peer-copy-invite-ico" viewBox="0 0 24 24" aria-hidden="true"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
                    <span id="peer-copy-invite-lbl">${esc(tx("peer.copyInviteBtn", "复制邀请链接"))}</span>
                  </button>
                  <button type="button" class="pm-link-quiet" data-peer-goto-prefs>
                    <span>${esc(tx("peer.prefsLink", "个性设置"))}</span>
                    <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 6l6 6-6 6"/></svg>
                  </button>
                </div>
              </div>
            </section>

            <div class="pm-setting-row first">
              <div class="pm-setting-copy">
                <div class="pm-setting-label">${esc(tx("peer.defaultModeLabel", "新狗友默认接待"))}</div>
                <div class="pm-setting-sub">${esc(tx("peer.defaultModeSub", "狗友来信时的默认处理方式"))}</div>
              </div>
              <button type="button" class="pm-pick" id="peer-default-mode-btn" aria-haspopup="menu" aria-expanded="false" data-peer-mode-target="default">
                <span class="pm-pick-txt" id="peer-default-mode-label">${esc(peerModeInfo(d.genMode).label)}</span>
                <svg class="pm-pick-chev" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9l6 6 6-6"/></svg>
              </button>
            </div>

            <details class="pm-fold" id="peer-adv-details">
              <summary>${esc(tx("peer.advSummary", "连接与高级详情"))}</summary>
              <div class="pm-adv-box">
                <div class="pm-adv-row">
                  <span class="pm-adv-k">${esc(tx("peer.advAddrs", "直连地址"))}</span>
                  <div class="pm-adv-v">
                    <span class="pm-adv-code" id="peer-adv-addrs">-</span>
                    <button type="button" class="pm-text-act" id="peer-adv-copy-addrs">${esc(tx("common.copy", "复制"))}</button>
                  </div>
                </div>
                <div class="pm-adv-row">
                  <span class="pm-adv-k">${esc(tx("peer.advCode", "邀请码"))}</span>
                  <div class="pm-adv-v">
                    <span class="pm-adv-code" id="peer-adv-code">-</span>
                    <button type="button" class="pm-text-act" id="peer-adv-copy-code">${esc(tx("common.copy", "复制"))}</button>
                  </div>
                </div>
                <div class="pm-adv-row">
                  <span class="pm-adv-k">${esc(tx("peer.advCmd", "对话口令"))}</span>
                  <div class="pm-adv-v">
                    <span class="pm-adv-code" id="peer-adv-cmd">-</span>
                    <button type="button" class="pm-text-act" id="peer-adv-copy-cmd">${esc(tx("common.copy", "复制"))}</button>
                  </div>
                </div>
                <div class="pm-adv-row">
                  <span class="pm-adv-k">${esc(tx("peer.advHubId", "本机标识"))}</span>
                  <div class="pm-adv-v">
                    <span class="pm-adv-code" id="peer-adv-hub-id">${esc(data.hub_id || "-")}</span>
                  </div>
                </div>
                <div class="pm-adv-row">
                  <span class="pm-adv-k">${esc(tx("peer.advSecret", "名片密钥"))}</span>
                  <div class="pm-adv-v">
                    <button type="button" class="pm-text-act" id="peer-reset-ask">${esc(tx("peer.resetBtn", "重置名片"))}</button>
                  </div>
                </div>
                <div class="pm-reset-confirm" id="peer-reset-confirm" hidden>
                  <span>${esc(tx("peer.resetWarn", "旧二维码与链接将立即失效，不影响已配对狗友。"))}</span>
                  <div class="pm-inline-confirm-btns">
                    <button type="button" class="pm-text-act" id="peer-reset-cancel">${esc(tx("common.cancel", "取消"))}</button>
                    <button type="button" class="pm-text-act is-danger" id="peer-reset-do">${esc(tx("peer.resetConfirmBtn", "确认重置"))}</button>
                  </div>
                </div>
              </div>
            </details>
          </div>
        </div>
        <div class="pm-panel" id="peer-panel-add" role="tabpanel" aria-labelledby="peer-tab-add" ${d.tab === "add" ? "" : "hidden"}>
          <div class="pm-panel-pad is-add">
            <div class="pm-add-block">
              <div id="peer-add-input-wrap">
                <div class="pm-field-head">
                  <label class="pm-field-label" for="peer-paste-input">${esc(tx("peer.addInputLabel", "邀请链接或邀请码"))}</label>
                  <div class="pm-scan-inline">
                    <button type="button" class="pm-scan-link" id="peer-scan-toggle">
                      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 8V6a2 2 0 0 1 2-2h2M16 4h2a2 2 0 0 1 2 2v2M20 16v2a2 2 0 0 1-2 2h-2M8 20H6a2 2 0 0 1-2-2v-2"/><path d="M8 12h8"/></svg>
                      <span id="peer-scan-toggle-lbl">${esc(tx("peer.scanStart", "扫码"))}</span>
                    </button>
                    <button type="button" class="pm-scan-link" id="peer-scan-img-btn">
                      <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="8.5" cy="9.5" r="1.5"/><path d="m21 15-4.5-4.5a1.5 1.5 0 0 0-2.1 0L6 19"/></svg>
                      <span>${esc(tx("peer.addImgBtn", "识别图片"))}</span>
                    </button>
                    <input id="peer-scan-file" type="file" accept="image/*" class="visually-hidden">
                    <input id="peer-scan-capture" type="file" accept="image/*" capture="environment" class="visually-hidden">
                  </div>
                </div>
                <div id="peer-scan-stage-slot" hidden></div>
                <div class="pm-scan-note" id="peer-scan-note-slot" role="status" hidden></div>
                <div class="pm-paste-box">
                  <textarea id="peer-paste-input" class="pm-paste-area" rows="2" autocorrect="off" autocapitalize="none" spellcheck="false" placeholder="${esc(tx("peer.addPlaceholder", "粘贴狗友分享的邀请链接、整段文案或邀请码"))}">${esc(d.pasteRaw)}</textarea>
                  <button type="button" class="pm-paste-btn" id="peer-paste-btn" title="${esc(tx("peer.pasteTitle", "从剪贴板粘贴邀请码"))}">
                    <span>${esc(tx("peer.pasteBtn", "粘贴"))}</span>
                  </button>
                </div>
              </div>

              <div class="pm-parsed-card" id="peer-scan-parsed-slot" hidden></div>
              <div class="pm-parsed-card is-err" id="peer-pair-err-slot" role="alert" hidden></div>

              <div>
                <div class="pm-setting-row" style="padding-top:4px">
                  <div class="pm-setting-copy">
                    <label class="pm-setting-label" for="peer-pair-name">${esc(tx("peer.aliasLabel", "备注名"))}</label>
                    <div class="pm-setting-sub">${esc(tx("peer.aliasSub", "可选，留空自动使用对方昵称"))}</div>
                  </div>
                  <input type="text" id="peer-pair-name" class="pm-compact-input" maxlength="40" value="${esc(d.pairName)}" placeholder="${esc(tx("peer.aliasPlaceholder", "例如：周远的 Collie"))}">
                </div>
                <div class="pm-setting-row last">
                  <div class="pm-setting-copy">
                    <div class="pm-setting-label">${esc(tx("peer.theirModeLabel", "对它的接待方式"))}</div>
                    <div class="pm-setting-sub">${esc(tx("peer.theirModeSub", "配对通过后生效，随时可调整"))}</div>
                  </div>
                  <button type="button" class="pm-pick" id="peer-add-mode-btn" aria-haspopup="menu" aria-expanded="false" data-peer-mode-target="add">
                    <span class="pm-pick-txt" id="peer-add-mode-label">${esc(peerModeInfo(d.pairMode).label)}</span>
                    <svg class="pm-pick-chev" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9l6 6 6-6"/></svg>
                  </button>
                </div>
              </div>

              <div class="pm-add-foot">
                <span class="pm-add-foot-note">${esc(tx("peer.addFootNote", "须对方点「通过」才正式接通"))}</span>
                <button type="button" class="btn primary" id="peer-pair-submit" disabled>${esc(tx("peer.sendReqBtn", "发送狗友申请"))}</button>
              </div>
            </div>
          </div>
        </div>`;

      $("#int-modal-foot").innerHTML = "";
      bindPeerModalStaticEvents();
    }

    syncPeerModalTabs();
    if (d.tab === "friends") patchPeerHeaderAndList();
    else {
      syncPeerTabBadges();
      if (d.tab === "card") { patchPeerQRCard(); patchPeerCardAvatar(); patchPeerNameGuidance(); }
      else if (d.tab === "add") patchPeerScanPanel();
    }
    if (intModal.open) schedulePeerTabInk({ animate: false, preferObserver: true });
  }

  function patchPeerNameGuidance() {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers") return;
    const auto = d.data?.name_auto === true;
    const hint = $("#peer-name-hint");
    if (hint) hint.hidden = !auto;
    document.querySelector(".pm-inline-name-row")?.classList.toggle("is-name-unconfirmed", auto);
  }

  // nudgePeerNameHint replays the amber attention animation on the hint.
  function nudgePeerNameHint() {
    const hint = $("#peer-name-hint");
    if (!hint) return;
    hint.classList.remove("is-nudge");
    void hint.offsetWidth;
    hint.classList.add("is-nudge");
  }

  function bindPeerModalStaticEvents() {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers") return;

    // Single-level 3-tab switching + keyboard arrows
    const tabs = [...intModal.querySelectorAll("[data-peer-tab]")];
    tabs.forEach((btn, idx) => {
      btn.addEventListener("click", () => {
        const next = btn.dataset.peerTab;
        if (next === d.tab) return;
        switchPeerTab(next);
      });
      btn.addEventListener("keydown", (ev) => {
        if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(ev.key)) return;
        ev.preventDefault();
        const nextIdx = ev.key === "Home" ? 0
          : ev.key === "End" ? tabs.length - 1
          : (idx + (ev.key === "ArrowRight" ? 1 : -1) + tabs.length) % tabs.length;
        const target = tabs[nextIdx];
        if (!target) return;
        switchPeerTab(target.dataset.peerTab);
        target.focus();
      });
    });

    // #t17085 quick entry: card avatar/name personalization lives in Settings.
    $("#int-modal-body [data-peer-goto-prefs]")?.addEventListener("click", async () => {
      try { await closeIntModal("cancel"); } catch {}
      if (location.hash !== "#/prefs") location.hash = "#/prefs";
      else route();
    });

    // Inline nickname editing (click -> input -> Enter / blur auto-save, Esc cancel)
    let nameBlurTimer = 0;
    const openNameEditor = () => {
      const dispBtn = $("#peer-name-display-btn");
      const form = $("#peer-name-editor-form");
      const inp = $("#peer-hub-name");
      if (!dispBtn || !form || !inp) return;
      d.editingHubName = true;
      dispBtn.hidden = true;
      form.hidden = false;
      inp.value = d.data?.hub_name || d.hubNameInput || "";
      inp.focus();
      inp.select?.();
    };
    const commitNameEditor = async (save) => {
      clearTimeout(nameBlurTimer);
      nameBlurTimer = 0;
      const form = $("#peer-name-editor-form");
      const dispBtn = $("#peer-name-display-btn");
      const inp = $("#peer-hub-name");
      if (!form || form.hidden || d.savingHubName) return;
      const curName = String(d.data?.hub_name || "").trim();
      const next = String(inp?.value || "").trim();
      form.hidden = true;
      if (dispBtn) dispBtn.hidden = false;
      d.editingHubName = false;
      const nameUnconfirmed = d.data?.name_auto === true;
      if (!save || !next) {
        if (inp) inp.value = curName;
        return;
      }
      if (next === curName && !nameUnconfirmed) {
        if (inp) inp.value = curName;
        return;
      }
      d.savingHubName = true;
      d.hubNameInput = next;
      setText($("#peer-hub-name-text"), next);
      try {
        await api("/api/super/peers/settings", { body: { hub_name: next } });
        const pr = await fetchSuperPeers({ force: true });
        __S.peersPayload = pr;
        if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
        d.data = pr;
        d._dataSig = peerDataSig(pr);
        d.hubNameInput = pr.hub_name || next;
        d.invitesByMode = {};
        cachedPeerInvite = null;
        d.savingHubName = false;
        patchPeerNameGuidance();
        await ensurePeerInvite(false);
        toast(tx("peer.nameUpdatedToast", "已更新名片昵称并刷新二维码"));
      } catch (err) {
        d.savingHubName = false;
        if (__S.intModalDraft === d) patchPeerQRCard();
        toast(err.message, "attn");
      }
    };

    const nameInput = $("#peer-hub-name");
    const nameIme = trackIME(nameInput);
    $("#peer-name-display-btn")?.addEventListener("click", openNameEditor);
    $("#peer-name-hint")?.addEventListener("click", openNameEditor);
    $("#peer-name-editor-form")?.addEventListener("submit", (ev) => {
      ev.preventDefault();
      if (isIMEComposing(ev, nameIme)) return;
      commitNameEditor(true);
    });
    $("#peer-hub-name-save")?.addEventListener("mousedown", (ev) => {
      // Prevent blur from firing before submit button click.
      ev.preventDefault();
    });
    nameInput?.addEventListener("input", (ev) => { d.hubNameInput = ev.target.value; });
    nameInput?.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape") {
        ev.preventDefault();
        ev.stopPropagation();
        commitNameEditor(false);
        $("#peer-name-display-btn")?.focus();
        return;
      }
      if (ev.key === "Enter" && (isIMEComposing(ev, nameIme) || isPostCompositionSafariEnter(ev, nameIme))) {
        ev.preventDefault();
      }
    });
    nameInput?.addEventListener("blur", () => {
      clearTimeout(nameBlurTimer);
      nameBlurTimer = setTimeout(() => { commitNameEditor(true); }, 80);
    });

    const bioInput = $("#peer-bio-input");
    const bioIme = trackIME(bioInput);
    $("#peer-bio-display-btn")?.addEventListener("click", startPeerBioEdit);
    $("#peer-bio-editor-form")?.addEventListener("submit", (ev) => {
      ev.preventDefault();
      if (isIMEComposing(ev, bioIme)) return;
      commitPeerBio(true);
    });
    $("#peer-bio-save")?.addEventListener("mousedown", (ev) => {
      // Prevent blur from firing before the submit button click.
      ev.preventDefault();
    });
    bioInput?.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape") {
        ev.preventDefault();
        ev.stopPropagation();
        commitPeerBio(false);
        $("#peer-bio-display-btn")?.focus();
        return;
      }
      if (ev.key === "Enter" && (isIMEComposing(ev, bioIme) || isPostCompositionSafariEnter(ev, bioIme))) {
        ev.preventDefault();
      }
    });
    bioInput?.addEventListener("blur", () => {
      clearTimeout(d.bioBlurTimer);
      d.bioBlurTimer = setTimeout(() => { commitPeerBio(true); }, 80);
    });

    const guardLoopbackCard = () => {
      if (!peerCardLoopbackOnly(d)) return false;
      toast(tx("peer.loopbackOnlyGenErr", "当前 Hub 只有回环地址，无法生成可跨机使用的名片。请先配置可达的局域网或公网地址后再试。"), "attn");
      return true;
    };

    // Primary CTA: copy invite link
    $("#peer-copy-invite")?.addEventListener("click", async () => {
      if (guardLoopbackCard()) return;
      if (!d.invite?.invite_code) return;
      if (d.data?.name_auto === true) {
        openNameEditor();
        nudgePeerNameHint();
        toast(tx("peer.nameGuideToast", "先填个好认的名字吧，狗友更容易认出你"));
        return;
      }
      const share = peerShareText(d.invite, d.data?.hub_name || tx("peer.myCollie", "我的 Collie"));
      const ok = await copyText(share);
      if (!ok) {
        toast(tx("peer.copyInviteFail", "复制失败，请展开下方高级详情手动复制邀请码"), "attn");
        return;
      }
      toast(tx("peer.copyInviteOk", "已复制邀请链接，发给狗友即可申请"));
      const lbl = $("#peer-copy-invite-lbl");
      const ico = $("#peer-copy-invite-ico");
      if (lbl) setText(lbl, tx("peer.copiedInviteBtn", "已复制链接"));
      if (ico) ico.innerHTML = `<path d="M5 13l4 4L19 7"/>`;
      clearTimeout(peerCopyBtnTimer);
      peerCopyBtnTimer = setTimeout(() => {
        if (!intModal?.open || __S.intModalKind !== "peers") return;
        const l = $("#peer-copy-invite-lbl");
        const i = $("#peer-copy-invite-ico");
        if (l) setText(l, tx("peer.copyInviteBtn", "复制邀请链接"));
        if (i) i.innerHTML = `<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`;
      }, 1800);
    });

    // Advanced details copy & two-step reset card confirmation
    $("#peer-adv-copy-addrs")?.addEventListener("click", async () => {
      if (guardLoopbackCard()) return;
      const addrs = (d.invite?.addrs?.length ? d.invite.addrs : d.data?.addrs) || [];
      if (!addrs.length) return;
      const ok = await copyText(addrs.map((a) => String(a).replace(/^https?:\/\//, "")).join(" · "));
      toast(ok ? tx("peer.copiedAddrs", "已复制直连地址") : tx("common.copyFailed", "复制失败"), ok ? undefined : "attn");
    });
    $("#peer-adv-copy-code")?.addEventListener("click", async () => {
      if (guardLoopbackCard()) return;
      if (!d.invite?.invite_code) return;
      if (d.data?.name_auto === true) {
        openNameEditor();
        nudgePeerNameHint();
        toast(tx("peer.nameGuideToast", "先填个好认的名字吧，狗友更容易认出你"));
        return;
      }
      const ok = await copyText(d.invite.invite_code);
      toast(ok ? tx("peer.copiedCode", "已复制邀请码") : tx("common.copyFailed", "复制失败"), ok ? undefined : "attn");
    });
    $("#peer-adv-copy-cmd")?.addEventListener("click", async () => {
      if (guardLoopbackCard()) return;
      const cmdTxt = peerCommandText(d.invite);
      if (!cmdTxt) return;
      if (d.data?.name_auto === true) {
        openNameEditor();
        nudgePeerNameHint();
        toast(tx("peer.nameGuideToast", "先填个好认的名字吧，狗友更容易认出你"));
        return;
      }
      const ok = await copyText(cmdTxt);
      toast(ok ? tx("peer.copiedCmd", "已复制给 Collie 的口令") : tx("common.copyFailed", "复制失败"), ok ? undefined : "attn");
    });
    $("#peer-reset-ask")?.addEventListener("click", () => {
      d.resetConfirm = true;
      patchPeerQRCard();
    });
    $("#peer-reset-cancel")?.addEventListener("click", () => {
      d.resetConfirm = false;
      patchPeerQRCard();
    });
    $("#peer-reset-do")?.addEventListener("click", () => {
      if (guardLoopbackCard()) return;
      ensurePeerInvite(true);
    });

    // Default reception & Add Friend reception custom popover triggers
    bindPeerPopoverTrigger($("#peer-default-mode-btn"), "#peer-mode-popover", () => {
      d.activeModeTarget = { kind: "default", triggerEl: $("#peer-default-mode-btn") };
      populatePeerModePopover(d.activeModeTarget);
    });
    bindPeerPopoverTrigger($("#peer-add-mode-btn"), "#peer-mode-popover", () => {
      d.activeModeTarget = { kind: "add", triggerEl: $("#peer-add-mode-btn") };
      populatePeerModePopover(d.activeModeTarget);
    });

    // Add Friend scan / image decode / paste / submit
    $("#peer-scan-toggle")?.addEventListener("click", () => {
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
      if (!isPeerSecureContext()) {
        if (isPeerMobileClient()) {
          d.scanNote = "";
          patchPeerScanPanel();
          $("#peer-scan-capture")?.click();
        }
        return;
      }
      if (d.scanning) {
        stopPeerCameraScan();
        patchPeerScanPanel();
      } else {
        startPeerCameraScan();
      }
    });
    $("#peer-scan-img-btn")?.addEventListener("click", () => $("#peer-scan-file")?.click());
    const onPeerScanFileChange = (ev) => {
      const f = ev.target.files?.[0];
      ev.target.value = "";
      if (f) decodePeerQRImage(f);
    };
    $("#peer-scan-file")?.addEventListener("change", onPeerScanFileChange);
    $("#peer-scan-capture")?.addEventListener("change", onPeerScanFileChange);

    const applyPeerPasteRaw = (raw) => {
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return null;
      d.pasteRaw = String(raw ?? "");
      d.pairErr = "";
      d.scanNote = "";
      const parsed = parsePeerInviteClient(d.pasteRaw, d.data?.hub_id);
      if (parsed?.ok && !d.pairName.trim() && parsed.payload?.hub_name) {
        d.pairName = parsed.payload.hub_name;
      }
      patchPeerScanPanel();
      return parsed;
    };

    const pastePeerFromClipboard = async () => {
      if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
      const focusFallback = (note, toastMsg) => {
        d.scanNote = note;
        patchPeerScanPanel();
        const inp = $("#peer-paste-input");
        if (inp) {
          inp.focus();
          try { inp.select?.(); } catch {}
        }
        toast(toastMsg);
      };
      if (typeof navigator === "undefined" || typeof navigator.clipboard?.readText !== "function") {
        focusFallback(tx("peer.pasteUnsupportedNote", "当前浏览器不支持一键读取剪贴板，请长按下方输入框粘贴"), tx("peer.pasteUnsupportedToast", "请长按输入框粘贴邀请码"));
        return;
      }
      try {
        const raw = await navigator.clipboard.readText();
        if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
        const text = String(raw || "").trim();
        if (!text) {
          focusFallback(tx("peer.pasteEmptyNote", "剪贴板为空，请先复制狗友的邀请链接或邀请码"), tx("peer.pasteEmptyToast", "剪贴板为空，请先复制邀请码"));
          return;
        }
        const parsed = applyPeerPasteRaw(text);
        if (parsed?.ok) {
          toast(tx("peer.pasteParsedToast", "已粘贴并识别「{name}」的名片", { name: parsed.payload.hub_name || parsed.payload.hub_id }));
        } else if (parsed?.error) {
          $("#peer-paste-input")?.focus();
        }
      } catch {
        if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
        focusFallback(tx("peer.pasteDeniedNote", "未获取剪贴板权限，请长按下方输入框粘贴"), tx("peer.pasteUnsupportedToast", "请长按输入框粘贴邀请码"));
      }
    };

    $("#peer-paste-btn")?.addEventListener("click", pastePeerFromClipboard);

    $("#peer-paste-input")?.addEventListener("input", (ev) => {
      if (ev.isComposing) {
        d.pasteRaw = ev.target.value;
        d.pairErr = "";
        return;
      }
      applyPeerPasteRaw(ev.target.value);
    });
    $("#peer-pair-name")?.addEventListener("input", (ev) => { d.pairName = ev.target.value; });

    $("#peer-pair-submit")?.addEventListener("click", async () => {
      const parsed = parsePeerInviteClient(d.pasteRaw, d.data?.hub_id);
      if (!parsed?.ok) return;
      d.pairing = true;
      d.pairErr = "";
      patchPeerScanPanel();
      try {
        const res = await api("/api/super/peers/pair", {
          body: { invite_code: parsed.inviteCode || d.pasteRaw.trim(), name: d.pairName.trim(), mode: d.pairMode },
        });
        const pr = await fetchSuperPeers({ force: true });
        __S.peersPayload = pr;
        if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
        d.data = pr;
        d._dataSig = peerDataSig(pr);
        d.pairing = false;
        d.pasteRaw = "";
        d.pairName = "";
        d.fromInviteLink = false;
        switchPeerTab("friends");
        patchPeerScanPanel();
        toast(res.pending
          ? tx("peer.sentReqToast", "已向「{name}」发送狗友申请", { name: res.peer?.name || tx("peer.short", "狗友") })
          : tx("peer.pairedToast", "已与「{name}」完成双向直连配对", { name: res.peer?.name || tx("peer.short", "狗友") }));
        if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
      } catch (err) {
        if (!intModal?.open || __S.intModalKind !== "peers" || __S.intModalDraft !== d) return;
        d.pairing = false;
        d.pairErr = peerErrorText(err) || err.message;
        patchPeerScanPanel();
      }
    });
  }

  function bindPeerInlineFormKeys(form, inp, onSave, onCancel) {
    const ime = trackIME(inp);
    form.addEventListener("submit", (ev) => {
      ev.preventDefault();
      if (isIMEComposing(ev, ime)) return;
      onSave();
    });
    inp?.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape") {
        ev.preventDefault();
        ev.stopPropagation();
        onCancel();
        return;
      }
      if (ev.key === "Enter" && (isIMEComposing(ev, ime) || isPostCompositionSafariEnter(ev, ime))) {
        ev.preventDefault();
      }
    });
  }

  function bindPeerListEvents(slot) {
    const d = __S.intModalDraft;
    if (!d || __S.intModalKind !== "peers" || !slot) return;

    slot.querySelectorAll("[data-peer-jump-tab]").forEach((btn) => {
      btn.addEventListener("click", () => switchPeerTab(btn.dataset.peerJumpTab));
    });

    slot.querySelectorAll("[data-peer-history]").forEach((btn) => {
      btn.addEventListener("click", () => enterPeerHistory(btn.dataset.peerHistory, { fallbackName: btn.dataset.peerName || "" }));
    });
    slot.querySelectorAll("[data-peer-row-history]").forEach((row) => {
      row.addEventListener("click", (ev) => {
        if (ev.target?.closest?.("button, input, form, a, .pm-friend-controls, .pm-addr-drawer, .pm-inline-confirm")) return;
        const pid = row.dataset.peerRowHistory;
        if (pid) enterPeerHistory(pid, { fallbackName: row.dataset.peerName || "" });
      });
    });

    slot.querySelectorAll("[data-peer-compose]").forEach((btn) => {
      btn.addEventListener("click", () => composeToPeer(btn.dataset.peerCompose, btn.dataset.peerName || ""));
    });
    slot.querySelectorAll("[data-peer-search]").forEach((btn) => {
      btn.addEventListener("click", () => searchPeerInChat(btn.dataset.peerSearch, { fallbackName: btn.dataset.peerName || "" }));
    });

    slot.querySelectorAll("[data-peer-mode-target]").forEach((btn) => {
      bindPeerPopoverTrigger(btn, "#peer-mode-popover", () => {
        d.activeModeTarget = {
          kind: btn.dataset.peerModeTarget,
          peerId: btn.dataset.peerId,
          triggerEl: btn,
        };
        populatePeerModePopover(d.activeModeTarget);
      });
    });

    slot.querySelectorAll("[data-peer-more]").forEach((btn) => {
      bindPeerPopoverTrigger(btn, "#peer-action-popover", () => {
        d.activeActionPeerId = btn.dataset.peerMore;
        populatePeerActionPopover(d.activeActionPeerId);
      });
    });

    slot.querySelectorAll("[data-peer-rename]").forEach((btn) => {
      btn.addEventListener("click", () => startPeerRename(btn.dataset.peerRename));
    });
    slot.querySelectorAll("[data-peer-rename-form]").forEach((form) => {
      const pid = form.dataset.peerRenameForm;
      const inp = form.querySelector("[data-peer-rename-input]");
      bindPeerInlineFormKeys(form, inp, () => commitPeerRename(pid, true), () => commitPeerRename(pid, false));
      inp?.addEventListener("blur", () => {
        clearTimeout(d.renameBlurTimer);
        d.renameBlurTimer = setTimeout(() => { commitPeerRename(pid, true); }, 80);
      });
    });

    slot.querySelectorAll("[data-peer-note]").forEach((btn) => {
      btn.addEventListener("click", () => startPeerNote(btn.dataset.peerNote));
    });
    slot.querySelectorAll("[data-peer-note-form]").forEach((form) => {
      const pid = form.dataset.peerNoteForm;
      const inp = form.querySelector("[data-peer-note-input]");
      bindPeerInlineFormKeys(form, inp, () => commitPeerNote(pid, true), () => commitPeerNote(pid, false));
      inp?.addEventListener("blur", () => {
        clearTimeout(d.noteBlurTimer);
        d.noteBlurTimer = setTimeout(() => { commitPeerNote(pid, true); }, 80);
      });
    });

    slot.querySelectorAll("[data-peer-pending-rename]").forEach((btn) => {
      btn.addEventListener("click", () => startPendingNameEdit(btn.dataset.peerPendingRename));
    });
    slot.querySelectorAll("[data-peer-pending-name-form]").forEach((form) => {
      const pid = form.dataset.peerPendingNameForm;
      const inp = form.querySelector("[data-peer-pending-name-input]");
      bindPeerInlineFormKeys(form, inp, () => commitPendingNameEdit(pid, true), () => commitPendingNameEdit(pid, false));
      inp?.addEventListener("blur", () => {
        clearTimeout(d.pendingNameBlurTimer);
        d.pendingNameBlurTimer = setTimeout(() => { commitPendingNameEdit(pid, true); }, 80);
      });
    });

    slot.querySelectorAll("[data-peer-pending-note]").forEach((btn) => {
      btn.addEventListener("click", () => startPendingNoteEdit(btn.dataset.peerPendingNote));
    });
    slot.querySelectorAll("[data-peer-pending-note-form]").forEach((form) => {
      const pid = form.dataset.peerPendingNoteForm;
      const inp = form.querySelector("[data-peer-pending-note-input]");
      bindPeerInlineFormKeys(form, inp, () => commitPendingNoteEdit(pid, true), () => commitPendingNoteEdit(pid, false));
      inp?.addEventListener("blur", () => {
        clearTimeout(d.pendingNoteBlurTimer);
        d.pendingNoteBlurTimer = setTimeout(() => { commitPendingNoteEdit(pid, true); }, 80);
      });
    });

    slot.querySelectorAll("[data-peer-copy-repair]").forEach((btn) => {
      btn.addEventListener("click", () => copyMyPeerInviteForRepair(btn.dataset.peerName || "", btn, d));
    });

    slot.querySelectorAll("[data-peer-hide-addr]").forEach((btn) => {
      btn.addEventListener("click", () => {
        delete d.showAddrIds[btn.dataset.peerHideAddr];
        patchPeerHeaderAndList();
      });
    });

    slot.querySelectorAll("[data-peer-approve]").forEach((btn) => {
      btn.addEventListener("click", () => runPeerApprove(btn.dataset.peerApprove));
    });

    const runReject = async (pid, block) => {
      d.busyPeerId = pid;
      patchPeerHeaderAndList();
      try {
        await api(`/api/super/peers/${encodeURIComponent(pid)}/reject`, {
          method: "POST",
          body: { block: !!block },
        });
        const pr = await fetchSuperPeers({ force: true });
        __S.peersPayload = pr;
        if (__S.intModalDraft !== d) return;
        d.data = pr;
        d._dataSig = peerDataSig(pr);
        delete d.approveModes[pid];
        d.busyPeerId = "";
        patchPeerHeaderAndList();
        toast(block ? tx("peer.rejectedBlockToast", "已拒绝申请并拉黑该狗友") : tx("peer.rejectedToast", "已拒绝该狗友申请"));
        if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
      } catch (err) {
        if (__S.intModalDraft === d) { d.busyPeerId = ""; patchPeerHeaderAndList(); }
        toast(err.message, "attn");
      }
    };
    slot.querySelectorAll("[data-peer-reject]").forEach((btn) => btn.addEventListener("click", () => runReject(btn.dataset.peerReject, false)));
    slot.querySelectorAll("[data-peer-reject-block]").forEach((btn) => btn.addEventListener("click", () => runReject(btn.dataset.peerRejectBlock, true)));

    slot.querySelectorAll("[data-peer-cancel]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const pid = btn.dataset.peerCancel;
        d.busyPeerId = pid;
        patchPeerHeaderAndList();
        try {
          await api(`/api/super/peers/${encodeURIComponent(pid)}`, { method: "DELETE" });
          const pr = await fetchSuperPeers({ force: true });
          __S.peersPayload = pr;
          if (__S.intModalDraft !== d) return;
          d.data = pr;
          d._dataSig = peerDataSig(pr);
          d.busyPeerId = "";
          patchPeerHeaderAndList();
          toast(tx("peer.withdrawnToast", "已撤回狗友申请"));
          if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
        } catch (err) {
          if (__S.intModalDraft === d) { d.busyPeerId = ""; patchPeerHeaderAndList(); }
          toast(err.message, "attn");
        }
      });
    });

    slot.querySelectorAll("[data-peer-pause]").forEach((sw) => {
      sw.addEventListener("click", () => {
        const pid = sw.dataset.peerPause;
        const curActive = sw.getAttribute("aria-checked") === "true";
        togglePeerPause(pid, curActive);
      });
    });

    slot.querySelector("[data-peer-cancel-revoke]")?.addEventListener("click", () => {
      d.confirmRevokeId = "";
      patchPeerHeaderAndList();
    });

    const runRevoke = async (pid, block) => {
      d.busyPeerId = pid;
      patchPeerHeaderAndList();
      try {
        await api(`/api/super/peers/${encodeURIComponent(pid)}${block ? "?block=1" : ""}`, { method: "DELETE" });
        const pr = await fetchSuperPeers({ force: true });
        __S.peersPayload = pr;
        if (__S.intModalDraft !== d) return;
        d.data = pr;
        d._dataSig = peerDataSig(pr);
        d.confirmRevokeId = "";
        d.busyPeerId = "";
        patchPeerHeaderAndList();
        toast(block ? tx("peer.removedBlockToast", "已移除并拉黑该狗友") : tx("peer.removedToast", "已移除该狗友"));
        if (__S.view === "auto" && __S.autoTab === "integrations") loadAuto();
      } catch (err) {
        if (__S.intModalDraft === d) { d.busyPeerId = ""; patchPeerHeaderAndList(); }
        toast(err.message, "attn");
      }
    };
    slot.querySelectorAll("[data-peer-do-revoke]").forEach((btn) => btn.addEventListener("click", () => runRevoke(btn.dataset.peerDoRevoke, false)));
    slot.querySelectorAll("[data-peer-do-block]").forEach((btn) => btn.addEventListener("click", () => runRevoke(btn.dataset.peerDoBlock, true)));

    slot.querySelectorAll("[data-peer-unblock]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const hid = btn.dataset.peerUnblock;
        try {
          await api(`/api/super/peers/blocklist/${encodeURIComponent(hid)}`, { method: "DELETE" });
          const pr = await fetchSuperPeers({ force: true });
          __S.peersPayload = pr;
          if (__S.intModalDraft !== d) return;
          d.data = pr;
          d._dataSig = peerDataSig(pr);
          patchPeerHeaderAndList();
          toast(tx("peer.unblockedToast", "已解除拉黑"));
        } catch (err) { toast(err.message, "attn"); }
      });
    });
  }

  // ───────────────────────────── memory: what Collie keeps between sessions
  let memDreamExpanded = false;
  let memInsUndo = null;
  const memFileInflight = new Map(); // path -> Promise<file>
  let memSearchTimer = 0;
  let memSearchAbort = null;
  let memRenderGen = 0;
  let memRenderRAF = 0;
  const MEM_SEARCH_OPEN_CAP = 12;
  const MEM_DONE_PAGE = 60;
  const MEM_SEARCH_HL = "mem-search";
  function cancelMemoryDeferredRender() {
    memRenderGen++;
    if (memRenderRAF && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(memRenderRAF);
      memRenderRAF = 0;
    }
  }
  function cancelMemorySearch() {
    clearTimeout(memSearchTimer);
    memSearchTimer = 0;
    if (memSearchAbort) {
      try { memSearchAbort.abort(); } catch {}
      memSearchAbort = null;
    }
  }
  const kbNum = (n) => (n / 1024).toFixed(1);
  const kbCap = (n) => (n % 1024 === 0 ? String(n / 1024) : (n / 1024).toFixed(1)) + " KB";
  const dayTime = (t) => {
    const d = new Date(t), today = new Date().toDateString(), tmr = new Date(Date.now() + 864e5).toDateString();
    const hm = d.toTimeString().slice(0, 5);
    return d.toDateString() === today ? tx("common.todayTime", "今天 {hm}", { hm }) : d.toDateString() === tmr ? tx("common.tomorrowTime", "明天 {hm}", { hm }) : tx("common.monthDayTime", "{m}月{d}日 {hm}", { m: d.getMonth() + 1, d: d.getDate(), hm });
  };

  function clearMemoryHighlights() {
    try {
      if (typeof CSS !== "undefined" && CSS.highlights) CSS.highlights.delete(MEM_SEARCH_HL);
    } catch {}
  }
  function clearMemInsUndo() {
    if (memInsUndo?.timer) clearTimeout(memInsUndo.timer);
    memInsUndo = null;
  }
  function memQueryTerms(q) {
    return String(q || "").trim().toLowerCase().split(/\s+/).filter(Boolean);
  }
  function countTermHits(haystackLower, terms) {
    let total = 0;
    for (const term of terms) {
      let pos = haystackLower.indexOf(term);
      while (pos !== -1) {
        total++;
        pos = haystackLower.indexOf(term, pos + term.length);
      }
    }
    return total;
  }
  function matchMemoryItem(title, path, text, terms) {
    if (!terms.length) return { matched: true, hits: 0, titleHit: false, bodyHit: false };
    const titleLower = String(title || "").toLowerCase();
    const pathLower = String(path || "").toLowerCase();
    const bodyLower = String(text || "").toLowerCase();
    const combined = titleLower + "\n" + pathLower + "\n" + bodyLower;
    for (const term of terms) {
      if (!combined.includes(term)) return { matched: false, hits: 0, titleHit: false, bodyHit: false };
    }
    const titleHits = countTermHits(titleLower, terms) + (pathLower !== titleLower ? countTermHits(pathLower, terms) : 0);
    const bodyHits = countTermHits(bodyLower, terms);
    return {
      matched: true,
      hits: Math.max(1, titleHits + bodyHits),
      titleHit: titleHits > 0,
      bodyHit: bodyHits > 0,
    };
  }
  function mergeTextRanges(ranges) {
    if (ranges.length <= 1) return ranges;
    ranges.sort((a, b) => a[0] - b[0] || b[1] - a[1]);
    const out = [ranges[0]];
    for (let i = 1; i < ranges.length; i++) {
      const prev = out[out.length - 1], cur = ranges[i];
      if (cur[0] <= prev[1]) prev[1] = Math.max(prev[1], cur[1]);
      else out.push(cur);
    }
    return out;
  }
  function findTermRanges(str, terms) {
    const low = String(str || "").toLowerCase();
    const ranges = [];
    for (const term of terms) {
      if (!term) continue;
      let pos = low.indexOf(term);
      while (pos !== -1) {
        ranges.push([pos, pos + term.length]);
        pos = low.indexOf(term, pos + term.length);
      }
    }
    return mergeTextRanges(ranges);
  }
  function highlightEscapedText(str, terms) {
    const raw = String(str || "");
    if (!terms.length || !raw) return esc(raw);
    const ranges = findTermRanges(raw, terms);
    if (!ranges.length) return esc(raw);
    let out = "", last = 0;
    for (const [s, e] of ranges) {
      out += esc(raw.slice(last, s)) + `<mark class="mem-hl">${esc(raw.slice(s, e))}</mark>`;
      last = e;
    }
    return out + esc(raw.slice(last));
  }
  function buildMemorySnippet(text, terms) {
    if (!terms.length) return "";
    const lines = String(text || "").replace(/\r\n?/g, "\n").split("\n");
    let bestLine = "", bestScore = 0;
    for (const rawLine of lines) {
      const clean = rawLine.replace(/^\s*(?:[#>*\-+]|\d+[.)])\s+/, "").replace(/`|\*\*|__/g, "").trim();
      if (!clean) continue;
      const low = clean.toLowerCase();
      let distinct = 0, total = 0;
      for (const term of terms) {
        let p = low.indexOf(term);
        if (p !== -1) {
          distinct++;
          while (p !== -1) { total++; p = low.indexOf(term, p + term.length); }
        }
      }
      if (distinct > 0) {
        const score = distinct * 100 + Math.min(total, 20);
        if (score > bestScore) { bestScore = score; bestLine = clean; }
      }
    }
    if (!bestLine) return "";
    const ranges = findTermRanges(bestLine, terms);
    const maxLen = 110;
    let slice = bestLine;
    if (bestLine.length > maxLen && ranges.length) {
      const first = ranges[0][0];
      const start = Math.max(0, first - 28);
      const end = Math.min(bestLine.length, start + maxLen);
      slice = (start > 0 ? "…" : "") + bestLine.slice(start, end) + (end < bestLine.length ? "…" : "");
    } else if (bestLine.length > maxLen) {
      slice = bestLine.slice(0, maxLen) + "…";
    }
    return highlightEscapedText(slice, terms);
  }
  function applyMemoryHighlights(root, terms) {
    clearMemoryHighlights();
    if (!root || !terms.length) return;
    if (typeof document.createTreeWalker !== "function" || typeof NodeFilter === "undefined") return;
    const targets = root.querySelectorAll?.(".mem-body, .mem-ins-list, .mem-dream-sum") || [];
    const useCustom = typeof CSS !== "undefined" && !!CSS.highlights && typeof Highlight === "function" && typeof Range === "function";
    const cssRanges = [];
    const MAX_RANGES = 500;
    for (const el of targets) {
      const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      const nodes = [];
      for (let n = walker.nextNode(); n; n = walker.nextNode()) {
        const p = n.parentElement;
        if (!p || p.closest?.("form.mem-edit, textarea, button, mark.mem-hl, .mem-ins-acts, .mem-ins-tag, .katex-mathml, .rv-card")) continue;
        if (n.nodeValue && n.nodeValue.trim()) nodes.push(n);
      }
      for (const textNode of nodes) {
        const ranges = findTermRanges(textNode.nodeValue, terms);
        if (!ranges.length) continue;
        if (useCustom) {
          for (const [s, e] of ranges) {
            if (cssRanges.length >= MAX_RANGES) break;
            const r = new Range();
            r.setStart(textNode, s);
            r.setEnd(textNode, e);
            cssRanges.push(r);
          }
        } else {
          const frag = document.createDocumentFragment();
          const val = textNode.nodeValue;
          let last = 0;
          for (const [s, e] of ranges) {
            if (s > last) frag.append(val.slice(last, s));
            const mark = document.createElement("mark");
            mark.className = "mem-hl";
            mark.textContent = val.slice(s, e);
            frag.append(mark);
            last = e;
          }
          if (last < val.length) frag.append(val.slice(last));
          textNode.replaceWith(frag);
        }
      }
    }
    if (useCustom && cssRanges.length) {
      try { CSS.highlights.set(MEM_SEARCH_HL, new Highlight(...cssRanges)); } catch {}
    }
  }

  // Parse instructions.md list items without altering file format:
  // ordinary items = explicit rules from the human; items tagged (inferred) = inferred by Collie.
  const INS_INF_PREFIX = /^(?:\*\*|__|`|\s)*[(（\[]\s*inferred\s*[)）\]](?:\*\*|__|`)?\s*[:：\-—–]?\s*/i;
  const INS_INF_SUFFIX = /\s*(?:\*\*|__|`)?[(（\[]\s*inferred\s*[)）\]](?:\*\*|__|`)?\s*([。.;；]?)$/i;
  function stripInferredMarker(text) {
    const s = String(text || "");
    if (INS_INF_PREFIX.test(s)) {
      return { inferred: true, clean: s.replace(INS_INF_PREFIX, "").trim() };
    }
    const m = INS_INF_SUFFIX.exec(s);
    if (m) {
      const punct = m[1] || "";
      const head = s.slice(0, m.index).trimEnd();
      return { inferred: true, clean: (head + (punct && !/[。.;；]$/.test(head) ? punct : "")).trim() };
    }
    return { inferred: false, clean: s.trim() };
  }
  function parseInstructions(src) {
    const raw = String(src || "").replace(/\r\n?/g, "\n");
    const lines = raw.split("\n");
    const explicit = [];
    const inferred = [];
    const extraBlocks = [];
    let inFence = false;
    let curSection = "";
    let sectionIsInferred = false;
    let curProse = [];
    const flushProse = () => {
      const joined = curProse.join("\n").trim();
      if (joined) extraBlocks.push(joined);
      curProse = [];
    };
    for (let i = 0; i < lines.length; i++) {
      const line = lines[i];
      const trimmed = line.trim();
      if (/^```/.test(trimmed)) {
        inFence = !inFence;
        curProse.push(line);
        continue;
      }
      if (inFence) {
        curProse.push(line);
        continue;
      }
      if (!trimmed) {
        flushProse();
        continue;
      }
      if (/^#\s+/.test(trimmed)) {
        flushProse();
        continue;
      }
      const hm = /^#{2,6}\s+(.*)$/.exec(trimmed);
      if (hm) {
        flushProse();
        curSection = hm[1].trim();
        sectionIsInferred = /\binferred\b|推断/i.test(curSection);
        continue;
      }
      const lm = /^(\s{0,1})([-*+]|\d+[.)])\s+(.*)$/.exec(line);
      if (lm) {
        flushProse();
        const baseIndent = lm[1].length;
        const headRaw = lm[3];
        const subLines = [];
        let endLine = i;
        for (let j = i + 1; j < lines.length; j++) {
          const next = lines[j];
          if (!next.trim()) {
            let k = j + 1;
            while (k < lines.length && !lines[k].trim()) k++;
            if (k < lines.length && /^\s{2,}/.test(lines[k]) && !/^#{1,6}\s/.test(lines[k].trim())) {
              subLines.push("");
              continue;
            }
            break;
          }
          const nextIndent = next.match(/^(\s*)/)[1].length;
          if (nextIndent > baseIndent && !/^#{1,6}\s/.test(next.trim())) {
            subLines.push(next);
            endLine = j;
          } else {
            break;
          }
        }
        const parsed = stripInferredMarker(headRaw);
        const isInf = parsed.inferred || sectionIsInferred;
        const cleanHead = parsed.clean || headRaw.trim();
        const bodyMd = subLines.length
          ? cleanHead + "\n" + subLines.map((sl) => sl.replace(/^\s{2}/, "")).join("\n")
          : cleanHead;
        const item = {
          startLine: i,
          endLine,
          inferred: isInf,
          section: curSection,
          text: cleanHead,
          md: bodyMd,
          raw: lines.slice(i, endLine + 1).join("\n"),
        };
        if (isInf) inferred.push(item);
        else explicit.push(item);
        i = endLine;
        continue;
      }
      curProse.push(line);
    }
    flushProse();
    return { explicit, inferred, extraBlocks, total: explicit.length + inferred.length };
  }
  function removeInstructionLines(src, startLine, endLine) {
    const raw = String(src || "").replace(/\r\n?/g, "\n");
    const lines = raw.split("\n");
    const s = Number(startLine);
    const e = Number(endLine);
    if (!Number.isInteger(s) || !Number.isInteger(e) || s < 0 || s >= lines.length || e < s) return raw;
    const clampedEnd = Math.min(lines.length - 1, e);
    const next = [...lines.slice(0, s), ...lines.slice(clampedEnd + 1)];
    const collapsed = [];
    let blankRun = 0;
    for (const l of next) {
      if (!l.trim()) {
        blankRun++;
        if (blankRun <= 1) collapsed.push(l);
      } else {
        blankRun = 0;
        collapsed.push(l);
      }
    }
    const out = collapsed.join("\n").replace(/\n+$/, "");
    return out ? out + "\n" : "";
  }
  function lineRangeOffsets(src, startLine, endLine) {
    const raw = String(src || "").replace(/\r\n?/g, "\n");
    const lines = raw.split("\n");
    let offset = 0, start = 0, end = raw.length;
    for (let i = 0; i < lines.length; i++) {
      if (i === startLine) start = offset;
      const lineEnd = offset + lines[i].length;
      if (i === endLine) { end = lineEnd; break; }
      offset = lineEnd + 1;
    }
    return { start, end };
  }

  function formatDreamStamp(name) {
    const base = String(name || "").replace(/\.md$/i, "");
    const m = /^(\d{4}-\d{2}-\d{2})-(\d{2})(\d{2})$/.exec(base);
    return m ? `${m[1]} ${m[2]}:${m[3]}` : base;
  }
  function extractDreamSummary(dream) {
    if (!dream) return null;
    if (!dream.text) {
      const preview = String(dream.preview || "").trim();
      if (!preview) return null;
      const plainOne = stripThreadMarkdownLine(preview);
      return {
        name: dream.name,
        stamp: formatDreamStamp(dream.name),
        headline: preview,
        oneLine: plainOne,
        points: [],
        hasMore: true,
      };
    }
    const lines = String(dream.text).replace(/\r\n?/g, "\n").split("\n");
    let headline = "";
    const points = [];
    const extraProse = [];
    let meaningfulLines = 0;
    let inFence = false;
    for (const raw of lines) {
      const t = raw.trim();
      if (/^```/.test(t)) { inFence = !inFence; continue; }
      if (inFence || !t || /^#{1,6}\s+/.test(t) || /^[-*_]{3,}$/.test(t)) continue;
      meaningfulLines++;
      const bulletM = /^(?:[-*+]|\d+[.)])\s+(.*)$/.exec(t);
      if (bulletM) {
        const clean = bulletM[1].replace(/^>\s*/, "").trim();
        if (!clean) continue;
        if (!headline && points.length === 0) headline = clean;
        else if (points.length < 3) points.push(clean);
        continue;
      }
      const prose = t.replace(/^>\s*/, "").trim();
      if (!prose) continue;
      if (!headline) headline = prose;
      else if (extraProse.length < 2) extraProse.push(prose);
    }
    const items = points.length ? points : extraProse;
    if (!headline && !items.length) return null;
    const shownCount = (headline ? 1 : 0) + items.length;
    const plainOne = stripThreadMarkdownLine(headline || items[0] || "");
    return {
      name: dream.name,
      stamp: formatDreamStamp(dream.name),
      headline,
      oneLine: plainOne,
      points: items.slice(0, 3),
      hasMore: meaningfulLines > shownCount || /```|^#{1,6}\s/m.test(dream.text) || dream.text.length > 260,
    };
  }

  function renderInstructionItemHTML(item, terms) {
    const itemHit = terms.length > 0 && matchMemoryItem("", "", item.raw, terms).matched;
    const secTag = item.section && !/\binferred\b|推断/i.test(item.section)
      ? `<span class="mem-ins-sec">${esc(item.section)}</span>`
      : "";
    return `<li class="mem-ins-item${item.inferred ? " is-inferred" : ""}${itemHit ? " is-match" : ""}" data-line="${item.startLine}" data-end-line="${item.endLine}">
      ${item.inferred ? `<span class="mem-ins-tag">${esc(tx("mem.insInferredTag", "推断"))}</span>` : `<span class="mem-ins-bullet" aria-hidden="true"></span>`}
      <div class="mem-ins-main">
        <div class="mem-ins-text">${md(item.md)}</div>
        ${secTag}
      </div>
      <div class="mem-ins-acts">
        <button type="button" class="mem-ins-btn" data-act="mem-ins-edit" data-line="${item.startLine}" data-end-line="${item.endLine}" title="${esc(tx("mem.insEditTitle", "在原文中定位编辑"))}">${esc(tx("common.edit", "编辑"))}</button>
        ${item.inferred ? `<button type="button" class="mem-ins-btn is-del" data-act="mem-ins-del" data-line="${item.startLine}" data-end-line="${item.endLine}" title="${esc(tx("mem.insDelTitle", "删除这条推断习惯并保存"))}">${esc(tx("mem.insDelBtn", "删掉"))}</button>` : ""}
      </div>
    </li>`;
  }
  function instructionsPreviewParts(f, terms, firstLimit = 0) {
    const parsed = parseInstructions(f.text);
    const undoBar = memInsUndo ? `<div class="mem-ins-undo" role="status">
        <span class="mem-ins-undo-msg">${esc(tx("mem.insUndoMsg", "已移除「{label}」", { label: memInsUndo.label }))}</span>
        <button type="button" class="mem-ins-btn" data-act="mem-ins-undo">${esc(tx("common.undo", "撤销"))}</button>
      </div>` : "";
    if (!parsed.total) {
      if (parsed.extraBlocks.length) return { html: undoBar + md(f.text), deferred: [] };
      return { html: `${undoBar}<div class="mem-ins-empty muted">${esc(tx("mem.insEmptyDetail", "还没有长期约定。聊天里直接告诉 Collie「以后都……」，它会记在这里；也可以点下方「编辑」直接写。"))}</div>`, deferred: [] };
    }
    const expHeadHtml = parsed.explicit.length
      ? `<div class="mem-ins-gh"><span>${esc(tx("mem.insExplicitHeading", "你亲口说的"))}<span class="mem-ins-gh-cnt">${parsed.explicit.length}</span></span></div>`
      : "";
    const infHeadHtml = parsed.inferred.length
      ? `<div class="mem-ins-gh">
          <span>${esc(tx("mem.insInferredHeading", "Collie 从对话中推断的"))}<span class="mem-ins-gh-cnt">${parsed.inferred.length}</span></span>
        <span class="mem-ins-gh-note">${tx("mem.insInferredNoteHtml", "原文标有 <code>(inferred)</code> · 猜错可一键删掉或编辑")}</span>
        </div>`
      : "";
    if (!firstLimit || parsed.total <= firstLimit) {
      const explicitBlock = parsed.explicit.length ? `<section class="mem-ins-group" data-ins-group="explicit">${expHeadHtml}<ul class="mem-ins-list">${parsed.explicit.map((it) => renderInstructionItemHTML(it, terms)).join("")}</ul></section>` : "";
      const inferredBlock = parsed.inferred.length ? `<section class="mem-ins-group" data-ins-group="inferred">${infHeadHtml}<ul class="mem-ins-list">${parsed.inferred.map((it) => renderInstructionItemHTML(it, terms)).join("")}</ul></section>` : "";
      const extraBlock = parsed.extraBlocks.length ? `<div class="mem-ins-extra">${md(parsed.extraBlocks.join("\n\n"))}</div>` : "";
      return { html: `<div class="mem-ins-wrap">${undoBar}${explicitBlock}${inferredBlock}${extraBlock}</div>`, deferred: [] };
    }
    const CHUNK = 14;
    const expInit = parsed.explicit.slice(0, firstLimit);
    const expRest = parsed.explicit.slice(expInit.length);
    const infRoom = Math.max(0, firstLimit - expInit.length);
    const infInit = parsed.inferred.slice(0, infRoom);
    const infRest = parsed.inferred.slice(infInit.length);
    const explicitBlock = parsed.explicit.length
      ? `<section class="mem-ins-group" data-ins-group="explicit">${expHeadHtml}<ul class="mem-ins-list">${expInit.map((it) => renderInstructionItemHTML(it, terms)).join("")}</ul></section>`
      : "";
    const inferredMounted = infInit.length > 0;
    const inferredBlock = inferredMounted
      ? `<section class="mem-ins-group" data-ins-group="inferred">${infHeadHtml}<ul class="mem-ins-list">${infInit.map((it) => renderInstructionItemHTML(it, terms)).join("")}</ul></section>`
      : "";
    const deferred = [];
    for (let i = 0; i < expRest.length; i += CHUNK) {
      const slice = expRest.slice(i, i + CHUNK);
      deferred.push({ targetSel: '[data-ins-group="explicit"] > .mem-ins-list', build: () => slice.map((it) => renderInstructionItemHTML(it, terms)).join("") });
    }
    if (infRest.length) {
      if (!inferredMounted) {
        const firstInf = infRest.slice(0, CHUNK);
        deferred.push({ targetSel: ".mem-ins-wrap", build: () => `<section class="mem-ins-group" data-ins-group="inferred">${infHeadHtml}<ul class="mem-ins-list">${firstInf.map((it) => renderInstructionItemHTML(it, terms)).join("")}</ul></section>` });
        for (let i = CHUNK; i < infRest.length; i += CHUNK) {
          const slice = infRest.slice(i, i + CHUNK);
          deferred.push({ targetSel: '[data-ins-group="inferred"] > .mem-ins-list', build: () => slice.map((it) => renderInstructionItemHTML(it, terms)).join("") });
        }
      } else {
        for (let i = 0; i < infRest.length; i += CHUNK) {
          const slice = infRest.slice(i, i + CHUNK);
          deferred.push({ targetSel: '[data-ins-group="inferred"] > .mem-ins-list', build: () => slice.map((it) => renderInstructionItemHTML(it, terms)).join("") });
        }
      }
    }
    if (parsed.extraBlocks.length) {
      deferred.push({ targetSel: ".mem-ins-wrap", build: () => `<div class="mem-ins-extra">${md(parsed.extraBlocks.join("\n\n"))}</div>` });
    }
    return { html: `<div class="mem-ins-wrap">${undoBar}${explicitBlock}${inferredBlock}</div>`, deferred };
  }
  function instructionsPreviewHTML(f, terms) {
    return instructionsPreviewParts(f, terms, 0).html;
  }

  const DONE_WEEKDAY_KEYS = ["timer.weekdaySun", "timer.weekdayMon", "timer.weekdayTue", "timer.weekdayWed", "timer.weekdayThu", "timer.weekdayFri", "timer.weekdaySat"];
  const DONE_WEEKDAY_ZH = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
  const doneWeekday = (idx) => tx(DONE_WEEKDAY_KEYS[idx] || "", DONE_WEEKDAY_ZH[idx] || "");
  function resolveDoneDate(f) {
    if (f?.mod) {
      const d = new Date(f.mod);
      if (!Number.isNaN(d.getTime())) return d;
    }
    const m = String(f?.name || "").match(/(20\d{2})[-_]?(\d{2})[-_]?(\d{2})/);
    if (m) {
      const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
      if (!Number.isNaN(d.getTime())) return d;
    }
    return null;
  }
  function bucketDoneMemoryItems(items, nowDate = new Date()) {
    const now = nowDate instanceof Date && !Number.isNaN(nowDate.getTime()) ? nowDate : new Date();
    const todayStart = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const nowY = now.getFullYear();
    const nowM = now.getMonth();
    const map = new Map();
    const list = [];
    for (const item of items || []) {
      const f = item?.f || item;
      const d = resolveDoneDate(f);
      let key = "done:unknown", label = tx("mem.bucketEarlier", "更早"), kind = "month";
      if (d) {
        const y = d.getFullYear(), m = d.getMonth(), day = d.getDate();
        const itemDay = new Date(y, m, day);
        const diffDays = Math.round((todayStart - itemDay) / 86400000);
        if (diffDays < 7) {
          kind = "day";
          key = `done:day:${y}-${pad2(m + 1)}-${pad2(day)}`;
          if (diffDays <= 0) label = tx("mem.bucketToday", "今天");
          else if (diffDays === 1) label = tx("mem.bucketYesterday", "昨天");
          else label = `${pad2(m + 1)}-${pad2(day)} ${doneWeekday(d.getDay())}`;
        } else if (y === nowY && m === nowM) {
          kind = "week";
          const weekIdx = Math.floor((day - 1) / 7) + 1;
          key = `done:week:${y}-${pad2(m + 1)}-w${weekIdx}`;
          label = tx("mem.bucketWeek", "{m} 月第 {w} 周", { y, m: m + 1, w: weekIdx });
        } else {
          kind = "month";
          key = `done:month:${y}-${pad2(m + 1)}`;
          label = tx("mem.bucketMonth", "{y} 年 {m} 月", { y, m: m + 1 });
        }
      }
      let bucket = map.get(key);
      if (!bucket) {
        bucket = { key, label, kind, items: [] };
        map.set(key, bucket);
        list.push(bucket);
      }
      bucket.items.push(item);
    }
    return list;
  }

  let _crewIdxWorkers = null;
  let _crewIdxLen = -1;
  let _crewIdxCache = null;
  function getCrewIndex() {
    const ws = typeof allKnownWorkers === "function" ? allKnownWorkers() : (__S.sup.workers || []);
    if (_crewIdxWorkers === ws && _crewIdxLen === ws.length && _crewIdxCache) return _crewIdxCache;
    const latest = new Map();
    const latestTs = new Map();
    for (const w of ws) {
      if (!w?.name) continue;
      const ts = Date.parse(w.created_at) || 0;
      const prev = latest.get(w.name);
      if (!prev
        || (prev.ended && !w.ended)
        || (!!prev.ended === !!w.ended && !!prev._indexOnly && !w._indexOnly)
        || (!!prev.ended === !!w.ended && !!prev._indexOnly === !!w._indexOnly && ts > (latestTs.get(w.name) || 0))) {
        latest.set(w.name, w);
        latestTs.set(w.name, ts);
      }
    }
    const wordMap = new Map();
    const special = [];
    for (const [name, w] of latest) {
      if (/^[\w-]+$/.test(name)) {
        wordMap.set(name, w);
      } else {
        special.push({ w, re: new RegExp(`(^|[^\\w-])${name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}(?![\\w-])`) });
      }
    }
    _crewIdxWorkers = ws;
    _crewIdxLen = ws.length;
    _crewIdxCache = { wordMap, special };
    return _crewIdxCache;
  }

  function renderMemCrewHTML(text) {
    if (!text) return "";
    const { wordMap, special } = getCrewIndex();
    if (!wordMap.size && !special.length) return "";
    const matched = [];
    const seen = new Set();
    if (wordMap.size) {
      const tokens = String(text).match(/[\w-]+/g);
      if (tokens) {
        for (const tok of tokens) {
          if (seen.has(tok)) continue;
          const w = wordMap.get(tok);
          if (w) {
            seen.add(tok);
            matched.push(w);
          }
        }
      }
    }
    for (const sp of special) {
      if (!seen.has(sp.w.name) && sp.re.test(text)) {
        seen.add(sp.w.name);
        matched.push(sp.w);
      }
    }
    if (!matched.length) return "";
    return `<span class="mem-crew">${matched.map((w) => {
      const pane = !w.ended && paneOf(w.name), past = !pane && archiveForWorker(w);
      const href = pane ? `#/p/${encodeURIComponent(pane)}` : past ? `#/h/${encodeURIComponent(past.id)}` : `#/w/${encodeURIComponent(w.name)}`;
      const st = workerStatus(w);
      const disp = workerDisplayName(w);
      const lastErr = (st === "error" || st === "retrying") ? effectiveAgentLastError(getAgentByName().get(w.name), w) : "";
      const stLabel = (st !== "error" && st !== "failed" && isWorkerAborted(w, past)) ? tx("dispatch.stopped", "已中止") : (STATUS_LABEL[st] || st);
      const tip = [w.name, KIND_LABEL[w.kind] || w.kind, stLabel, lastErr].filter(Boolean).join(" · ");
      return `<a href="${href}" data-open-worker="${esc(w.name)}"${pane ? ` data-pane-id="${esc(pane)}"` : ""}${past ? ` data-hist-id="${esc(past.id)}"` : ""} title="${esc(tip)}"><span class="dot ${esc(st)}"></span>${esc(disp)}</a>`;
    }).join("")}</span>`;
  }

  function memoryTaskTargetState(name) {
    const p = String(name || "");
    if (/^tasks\/[^/]+\.md$/.test(p) && !/^tasks\/index\.md$/i.test(p)) return "done";
    if (/^tasks\/done\/[^/]+\.md$/.test(p) && !/^tasks\/done\/index\.md$/i.test(p)) return "active";
    return "";
  }

  function renderMemTaskStateBtnHTML(path, targetState, displayName, extraCls = "") {
    if (!path || (targetState !== "active" && targetState !== "done")) return "";
    const isRestore = targetState === "active";
    const text = isRestore ? tx("mem.taskRestoreBtn", "恢复到进行中") : tx("mem.taskArchiveBtn", "归档");
    const label = String(displayName || path.replace(/^tasks\/(?:done\/)?/, "")).trim();
    const aria = isRestore
      ? tx("mem.taskRestoreAria", "恢复到进行中：{name}", { name: label })
      : tx("mem.taskArchiveAria", "归档：{name}", { name: label });
    const cls = `mem-task-act${isRestore ? " is-restore" : " is-archive"}${extraCls ? " " + extraCls : ""}`;
    return `<button type="button" class="${cls}" data-act="mem-task-state" data-path="${esc(path)}" data-target-state="${targetState}" aria-label="${esc(aria)}">${esc(text)}</button>`;
  }

  function memToolsHTML(f, wantCrew) {
    const targetState = f && !f.legacy ? memoryTaskTargetState(f.name) : "";
    const displayName = f?.title || memTitleFromText(f?.text || "") || String(f?.name || "").replace(/^tasks\/(?:done\/)?/, "");
    const stateBtn = targetState ? renderMemTaskStateBtnHTML(f.name, targetState, displayName) : "";
    return `<div class="mem-tools">${wantCrew ? renderMemCrewHTML(f.text) : ""}<span class="muted grow">${esc(tx("mem.updatedAt", "{time} 更新", { time: dayTime(f.mod) }))}</span>${stateBtn}<button type="button" class="btn small" data-act="mem-edit">${esc(tx("common.edit", "编辑"))}</button></div>`;
  }

  function resolveCachedMemFile(path, kind = "file") {
    const key = kind === "dream" ? `dreams/${path}` : path;
    const cached = memFileCache.get(key);
    if (kind === "dream") {
      const d = (__S.memData?.dreams || []).find((x) => x.name === path)
        || (__S.memSearchRemote?.dreams || []).find((x) => x.name === path);
      if (cached) return { ...(d || { name: path }), ...cached, name: path, summary_only: false };
      return d || null;
    }
    const f = (__S.memData?.files || []).find((x) => x.name === path)
      || (memDoneState.files || []).find((x) => x.name === path)
      || (__S.memSearchRemote?.files || []).find((x) => x.name === path);
    if (cached) return { ...(f || { name: path }), ...cached, name: path, summary_only: false };
    return f || null;
  }

  function memFileHasBody(f) {
    if (!f || f.summary_only) return false;
    return typeof f.text === "string" ? (f.text.length > 0 || f.size === 0) : f.size === 0;
  }

  async function ensureMemFileText(path, kind = "file") {
    const existing = resolveCachedMemFile(path, kind);
    if (memFileHasBody(existing)) {
      return existing;
    }
    const reqPath = kind === "dream" ? `dreams/${path}` : path;
    const inflight = memFileInflight.get(reqPath);
    if (inflight) return inflight;
    const p = api(`/api/super/memory/file?path=${encodeURIComponent(reqPath)}`).then((res) => {
      const f = res?.file;
      if (!f) throw new Error(tx("mem.notFound", "未找到记忆文件"));
      const entry = {
        text: f.text || "",
        size: f.size ?? existing?.size ?? 0,
        mod: f.mod || existing?.mod,
        title: f.title || existing?.title || memTitleFromText(f.text || ""),
        preview: f.preview || existing?.preview || memFirstLine(f.text || "", ""),
      };
      memFileCache.set(reqPath, entry);
      if (existing) {
        existing.text = entry.text;
        existing.size = entry.size;
        existing.mod = entry.mod;
        existing.title = entry.title;
        existing.preview = entry.preview;
        existing.summary_only = false;
      }
      return { ...(existing || f), ...entry, name: kind === "dream" ? path : (f.name || path), summary_only: false };
    }).finally(() => {
      if (memFileInflight.get(reqPath) === p) memFileInflight.delete(reqPath);
    });
    memFileInflight.set(reqPath, p);
    return p;
  }

  function ensureMemoryEditForm(box, text) {
    if (!box) return null;
    let form = box.querySelector?.("form.mem-edit");
    if (!form) {
      form = document.createElement("form");
      form.className = "mem-edit";
      form.hidden = true;
      form.innerHTML = `<textarea name="text" spellcheck="false"></textarea>
        <div class="form-actions"><span class="muted grow">${esc(tx("mem.editEffectNote", "Collie 下次读这个文件时生效。"))}</span><button type="button" class="btn small" data-act="mem-cancel">${esc(tx("common.cancel", "取消"))}</button><button class="btn primary small">${esc(tx("common.save", "保存"))}</button></div>`;
      box.append(form);
    }
    const ta = form.querySelector?.("textarea");
    if (ta && typeof text === "string") ta.value = text;
    return form;
  }

  const MEM_TASK_FILE_RE = /^tasks\/(?!index\.md$)[^/]+\.md$/i;
  const MEM_CHK_DONE_RE = /^[-*+•]\s+`?\[[xX]\]`?\s+/;
  const MEM_CHK_OPEN_RE = /^[-*+•]\s+`?\[[ ~/]\]`?\s+/;
  function renderMemoryFileBodyHtml(filePath, rawText, stripH1, searching) {
    const body = stripH1 ? stripLeadingMemHeading(rawText || "") : (rawText || "");
    if (searching || !MEM_TASK_FILE_RE.test(String(filePath || ""))) return md(body);
    const lines = String(body).replace(/\r\n?/g, "\n").split("\n");
    let inFence = false;
    let firstChk = -1;
    for (let i = 0; i < lines.length; i++) {
      const tr = lines[i].trim();
      if (/^(?:`{3,}|~{3,})/.test(tr)) { inFence = !inFence; continue; }
      if (inFence) continue;
      if (MEM_CHK_DONE_RE.test(lines[i]) || MEM_CHK_OPEN_RE.test(lines[i])) {
        firstChk = i;
        break;
      }
    }
    if (firstChk < 0 || !MEM_CHK_DONE_RE.test(lines[firstChk])) return md(body);
    let doneCount = 0;
    let idx = firstChk;
    while (idx < lines.length) {
      const ln = lines[idx];
      if (MEM_CHK_DONE_RE.test(ln)) {
        doneCount++;
        idx++;
        while (idx < lines.length && (lines[idx].trim() === "" || /^(?:  |\t)/.test(lines[idx]))) {
          if (lines[idx].trim() === "") {
            let peek = idx + 1;
            while (peek < lines.length && lines[peek].trim() === "") peek++;
            if (peek < lines.length && (MEM_CHK_DONE_RE.test(lines[peek]) || /^(?:  |\t)/.test(lines[peek]))) {
              idx++;
              continue;
            }
            break;
          }
          idx++;
        }
        continue;
      }
      break;
    }
    let nextNonBlank = idx;
    while (nextNonBlank < lines.length && lines[nextNonBlank].trim() === "") nextNonBlank++;
    if (doneCount < 1 || nextNonBlank >= lines.length || !MEM_CHK_OPEN_RE.test(lines[nextNonBlank])) {
      return md(body);
    }
    const before = lines.slice(0, firstChk).join("\n").trimEnd();
    const doneChunk = lines.slice(firstChk, idx).join("\n").trim();
    const after = lines.slice(nextNonBlank).join("\n");
    const label = tx("mem.foldedDoneSteps", "已完成 {n} 项", { n: doneCount });
    return (before ? md(before) : "") +
      `<details class="mem-done-steps"><summary>${esc(label)}</summary>${md(doneChunk)}</details>` +
      (after ? md(after) : "");
  }

  async function hydrateMemoryFold(detailsEl) {
    if (!detailsEl || !detailsEl.open) return;
    const viewEl = detailsEl.querySelector?.('[data-view][data-mem-lazy="1"]');
    if (!viewEl) return;
    const kind = viewEl.dataset?.memKind === "dream" ? "dream" : "file";
    const path = kind === "dream"
      ? String(detailsEl.dataset?.memKey || "").replace(/^dream:/, "")
      : String(detailsEl.dataset?.path || "");
    if (!path) return;
    const wantCrew = viewEl.dataset?.memCrew === "1";
    const wantEdit = viewEl.dataset?.memEdit === "1";
    const stripH1 = viewEl.dataset?.memStripH1 === "1";
    const customKind = viewEl.dataset?.memCustom || "";
    if (viewEl.dataset.memLoading === "1") return;
    const cached = resolveCachedMemFile(path, kind);
    const hasBody = memFileHasBody(cached);
    if (!hasBody) {
      viewEl.dataset.memLoading = "1";
      viewEl.innerHTML = `<div class="mem-lazy-hint muted">${esc(tx("mem.loadingBody", "加载正文…"))}</div>`;
    }
    let file = cached;
    try {
      if (!hasBody) file = await ensureMemFileText(path, kind);
    } catch (err) {
      delete viewEl.dataset.memLoading;
      if (detailsEl.isConnected) viewEl.innerHTML = `<div class="mem-lazy-hint muted">${esc(err.message || tx("common.loadFailed", "加载失败"))}</div>`;
      return;
    }
    delete viewEl.dataset.memLoading;
    if (!detailsEl.isConnected || !file) return;
    viewEl.removeAttribute("data-mem-lazy");
    const terms = memQueryTerms(__S.memQuery);
    if (customKind === "instructions") {
      viewEl.innerHTML = instructionsPreviewHTML(file, terms);
    } else {
      viewEl.innerHTML = renderMemoryFileBodyHtml(path, file.text || "", stripH1, terms.length > 0);
    }
    hydrateRichContent(viewEl);
    gmIn(viewEl, "is-gm-swap");
    if (wantEdit && !detailsEl.querySelector?.(".mem-tools")) {
      viewEl.insertAdjacentHTML?.("afterend", memToolsHTML(file, wantCrew));
    }
    if (terms.length) applyMemoryHighlights($("#mem-content"), terms);
  }

  function renderDoneBucketsInnerHTML(doneItems, doneTotal, hasMore, searching, terms, cardFn) {
    const doneBuckets = bucketDoneMemoryItems(doneItems);
    const bucketsHtml = doneBuckets.map((b, bi) => {
      const openBucket = searching || (bi === 0 && b.kind === "day");
      return `<details class="mem-done-bucket" ${openBucket ? "open" : ""} data-mem-key="${esc(b.key)}" data-done-bucket="${esc(b.kind)}"><summary><span class="mem-done-bname">${esc(b.label)}</span><span class="mem-done-bcnt">${esc(tx("mem.doneCount", "{n} 件", { n: b.items.length }))}</span></summary><div class="mem-done-blist">${b.items.map(({ f, hit }) => cardFn(f, { label: f.name.replace(/^tasks\/done\//, ""), crew: true }, hit)).join("")}</div></details>`;
    }).join("");
    const moreHtml = !searching && hasMore && doneTotal > doneItems.length
      ? `<div class="mem-more-row"><button type="button" class="btn small mem-more-btn" data-act="mem-done-more">${esc(tx("mem.doneLoadMore", "加载更早归档（已显示 {shown} / {total} 件）", { shown: doneItems.length, total: doneTotal }))}</button></div>`
      : "";
    return bucketsHtml + moreHtml;
  }

  async function loadMoreDoneMemory(detailsEl, { reset = false } = {}) {
    if (memDoneState.loading) return;
    memDoneState.loading = true;
    const container = detailsEl?.querySelector?.(".mem-done-buckets");
    const moreBtn = container?.querySelector?.('[data-act="mem-done-more"]');
    if (moreBtn) { moreBtn.disabled = true; moreBtn.textContent = tx("common.loading", "加载中…"); }
    else if (reset && container && !memDoneState.files.length) {
      container.innerHTML = `<div class="mem-lazy-hint muted">${esc(tx("mem.doneLoadingList", "加载归档列表…"))}</div>`;
    }
    const offset = reset ? 0 : memDoneState.files.length;
    try {
      const res = await api(`/api/super/memory/done?offset=${offset}&limit=${MEM_DONE_PAGE}`);
      const batch = Array.isArray(res?.files) ? res.files : [];
      if (reset) {
        memDoneState.files = batch;
      } else {
        const seen = new Set(memDoneState.files.map((x) => x.name));
        for (const f of batch) {
          if (!seen.has(f.name)) {
            seen.add(f.name);
            memDoneState.files.push(f);
          }
        }
      }
      memDoneState.total = Math.max(Number(res?.total) || 0, memDoneState.files.length);
      memDoneState.hasMore = !!res?.has_more;
      memDoneState.loaded = true;
      memDoneState.version = __S.memData?.version || "";
      if (detailsEl?.isConnected && container && __S.view === "auto" && __S.autoTab === "memory" && !__S.memQuery.trim()) {
        detailsEl.removeAttribute("data-done-lazy");
        const prevOpen = snapshotOpenMemoryKeys(container);
        const firstLoad = reset && offset === 0 && !prevOpen.size;
        const doneItems = memDoneState.files.map((f) => ({ f, hit: null }));
        const renderDoneCard = (f, o) => renderMemoryCardHTML(f, o, null, [], { searching: false, forceOpen: false });
        container.innerHTML = renderDoneBucketsInnerHTML(doneItems, memDoneState.total, memDoneState.hasMore, false, [], renderDoneCard);
        gmIn(container, "is-gm-swap");
        if (!firstLoad && prevOpen.size) {
          restoreOpenMemoryKeys(container, prevOpen);
          // Re-hydrate any already-open card inside the preserved buckets.
          for (const openFold of container.querySelectorAll?.("details.mem-fold[open]") || []) {
            hydrateMemoryFold(openFold);
          }
        }
      }
    } catch (err) {
      if (container && reset && !memDoneState.files.length) {
        container.innerHTML = `<div class="mem-lazy-hint muted">${esc(err.message || tx("common.loadFailed", "加载失败"))}</div>`;
      } else {
        toast(err.message || tx("mem.doneLoadFailed", "加载归档失败"), "attn");
      }
    } finally {
      memDoneState.loading = false;
      const btn = detailsEl?.querySelector?.('[data-act="mem-done-more"]');
      if (btn) {
        btn.disabled = false;
        btn.textContent = tx("mem.doneLoadMore", "加载更早归档（已显示 {shown} / {total} 件）", { shown: memDoneState.files.length, total: memDoneState.total });
      }
    }
  }

  function buildRemoteSearchMemoryView(base, remote) {
    return {
      ...base,
      files: remote.files || [],
      dreams: remote.dreams || [],
      done_count: (remote.files || []).filter((f) => f.name.startsWith("tasks/done/")).length,
      _isRemoteSearch: true,
      _searchTotalFiles: remote.totalFiles,
      _searchTotalHits: remote.totalHits,
      _searchTruncated: remote.truncated,
    };
  }

  function cleanMemInline(s) {
    return String(s || "")
      .replace(/\[([^\]\n]+)\]\((?:[^()\n]|\([^()\n]*\))+\)/g, "$1")
      .replace(/`|\*\*|__|~~/g, "")
      .replace(/\s+/g, " ")
      .trim();
  }

  function memTitleFromText(t) {
    const lines = String(t || "").replace(/^\uFEFF/, "").replace(/\r\n?/g, "\n").split("\n");
    for (const raw of lines) {
      const s = raw.trim();
      if (!s) continue;
      const m = /^#{1,2}[ \t]+(.+)$/.exec(s);
      if (!m) return "";
      return cleanMemInline(m[1].replace(/\s+#+\s*$/, ""));
    }
    return "";
  }

  function memFirstLine(t, dflt = "") {
    const lines = String(t || "").replace(/^\uFEFF/, "").replace(/\r\n?/g, "\n").split("\n");
    let inFence = false;
    let stubFallback = "";
    for (const raw of lines) {
      const s = raw.trim();
      if (/^(?:```|~~~)/.test(s)) { inFence = !inFence; continue; }
      if (inFence || !s || /^#/.test(s) || /^[-*_]{3,}$/.test(s)) continue;
      let line = s.replace(/^[>*\-+\s]+/, "").replace(/^\d+[.)]\s+/, "").replace(/^\[[ xX]\]\s*/, "");
      line = cleanMemInline(line);
      if (!line) continue;
      if (/[:：]$/.test(line) && Array.from(line).length <= 24) {
        if (!stubFallback) stubFallback = line;
        continue;
      }
      return line;
    }
    return stubFallback || dflt;
  }

  const memNormKey = (s) => String(s || "").toLowerCase().replace(/\.md$/i, "").replace(/[\s\-_./:：()（）\[\]【】]+/g, "");

  function isRedundantMemTitle(title, label, fileName) {
    const t = String(title || "").trim();
    if (!t) return true;
    const low = t.toLowerCase();
    if (/^(?:instructions from the human|what collie recently told the human\b)/.test(low)) return true;
    const tKey = memNormKey(t);
    if (!tKey) return true;
    const stem = String(label || fileName || "").replace(/^.*\//, "").replace(/\.md$/i, "");
    if (stem && tKey === memNormKey(stem)) return true;
    return false;
  }

  function stripLeadingMemHeading(text) {
    const norm = String(text || "").replace(/^\uFEFF/, "").replace(/\r\n?/g, "\n");
    const lines = norm.split("\n");
    let i = 0;
    while (i < lines.length && !lines[i].trim()) i++;
    if (i >= lines.length) return norm;
    const first = lines[i].trim();
    if (!/^#{1,2}[ \t]+.+$/.test(first)) return norm;
    if (/\]\([^)]+\)/.test(first)) return norm;
    let j = i + 1;
    while (j < lines.length && !lines[j].trim()) j++;
    const rest = lines.slice(j).join("\n");
    return rest.trim() ? rest : norm;
  }

  function resolveMemoryCardTitle(fUse, label, o = {}) {
    if (o.sub !== undefined) {
      return { subText: String(o.sub), usedHeadingTitle: false };
    }
    const bodyPreview = (fUse.preview != null && fUse.preview !== "") ? fUse.preview : memFirstLine(fUse.text || "", "");
    if (o.preferPreview) {
      return { subText: bodyPreview, usedHeadingTitle: false };
    }
    const rawTitle = (fUse.title != null && fUse.title !== "") ? fUse.title : memTitleFromText(fUse.text || "");
    if (rawTitle && !isRedundantMemTitle(rawTitle, label, fUse.name)) {
      return { subText: rawTitle, usedHeadingTitle: true };
    }
    return { subText: bodyPreview, usedHeadingTitle: false };
  }

  function renderMemoryCardHTML(f, o = {}, hit = null, terms = [], ctx = {}) {
    const searching = !!ctx.searching;
    const edit = !f.legacy && o.edit !== false;
    const label = o.label || f.name;
    const resolved = memFileCache.get(f.name);
    const fUse = resolved ? { ...f, ...resolved, name: f.name, summary_only: false } : f;
    const hasBody = memFileHasBody(fUse);
    const { subText, usedHeadingTitle } = resolveMemoryCardTitle(fUse, label, o);
    const titleMatches = !!(searching && subText && findTermRanges(subText, terms).length);
    const snipFallback = fUse.snippet || fUse.preview || "";
    const snipHtml = searching && !titleMatches && hit?.bodyHit
      ? (buildMemorySnippet(fUse.text || snipFallback, terms) || (snipFallback ? highlightEscapedText(snipFallback, terms) : ""))
      : "";
    const subHtml = snipHtml ? snipHtml : (searching ? highlightEscapedText(subText, terms) : esc(subText));
    const labelHtml = searching ? highlightEscapedText(label, terms) : esc(label);
    const hitBadge = searching && hit ? `<span class="mem-hit-cnt">${esc(tx("mem.hitSpots", "{n} 处", { n: hit.hits }))}</span>` : "";
    const modText = o.showMod && fUse.mod && !Number.isNaN(new Date(fUse.mod).getTime()) ? dayTime(fUse.mod) : "";
    const modHtml = modText ? `<span class="muted mem-mod">${esc(modText)}</span>` : "";
    const chevHtml = o.showChevron ? `<svg class="mem-chev" viewBox="0 0 16 16" aria-hidden="true"><path d="M4.25 6.25L8 10l3.75-3.75"/></svg>` : "";
    const stripH1 = !o.customBody && usedHeadingTitle && !snipHtml;
    const isLabelOnly = !subHtml;
    const wantOpen = ctx.forceOpen !== undefined ? !!ctx.forceOpen : (searching ? true : !!o.open);
    const foldCls = `mem-fold${isLabelOnly ? " is-label-only" : ""}${o.plain ? " is-plain" : ""}`;
    const summaryHtml = `<summary><span class="grow mem-sub${snipHtml ? " is-snip" : ""}">${subHtml}</span><span class="mem-name" title="${esc(fUse.name)}">${labelHtml}</span><span class="mem-meta-r">${hitBadge}<span class="muted mem-size">${kb(fUse.size)}</span>${modHtml}${chevHtml}</span></summary>`;
    const taskTargetState = !f.legacy ? memoryTaskTargetState(fUse.name) : "";
    const rowActionHtml = taskTargetState ? renderMemTaskStateBtnHTML(fUse.name, taskTargetState, subText || label, "mem-task-row-act") : "";
    const customAttr = o.customKind ? ` data-mem-custom="${esc(o.customKind)}"` : "";
    const detailsHtml = wantOpen && hasBody
      ? `<details class="${foldCls}" open data-path="${esc(fUse.name)}" data-mem-key="file:${esc(fUse.name)}">${summaryHtml}
        <div class="mem-body msg assistant" data-view>${o.customBody ? o.customBody(fUse) : renderMemoryFileBodyHtml(fUse.name, fUse.text || "", stripH1, searching)}</div>
        ${edit ? memToolsHTML(fUse, !!o.crew) : ""}
      </details>`
      : wantOpen
      ? `<details class="${foldCls}" open data-path="${esc(fUse.name)}" data-mem-key="file:${esc(fUse.name)}">${summaryHtml}
      <div class="mem-body msg assistant" data-view data-mem-lazy="1" data-mem-crew="${o.crew ? "1" : ""}" data-mem-edit="${edit ? "1" : ""}" data-mem-strip-h1="${stripH1 ? "1" : ""}"${customAttr} data-mem-kind="file"><div class="mem-lazy-hint muted">${esc(tx("mem.loadingBody", "加载正文…"))}</div></div>
    </details>`
      : `<details class="${foldCls}" data-path="${esc(fUse.name)}" data-mem-key="file:${esc(fUse.name)}">${summaryHtml}
      <div class="mem-body msg assistant" data-view data-mem-lazy="1" data-mem-crew="${o.crew ? "1" : ""}" data-mem-edit="${edit ? "1" : ""}" data-mem-strip-h1="${stripH1 ? "1" : ""}"${customAttr} data-mem-kind="file"></div>
    </details>`;
    return rowActionHtml ? `<div class="mem-task-row">${detailsHtml}${rowActionHtml}</div>` : detailsHtml;
  }

  function renderDreamOutcome(outcome) {
    let label;
    switch (outcome) {
      case "ok": label = tx("mem.dreamOutcomeOK", "成功"); break;
      case "skipped": label = tx("mem.dreamOutcomeSkipped", "跳过"); break;
      case "failed": label = tx("mem.dreamOutcomeFailed", "失败"); break;
      case "recovered":
        label = tx("mem.dreamOutcomeInterrupted", "已中断");
        outcome = "failed";
        break;
      default: return "";
    }
    return `<span class="mem-dream-outcome is-${outcome}">${esc(label)}</span>`;
  }

  function renderMemoryHTML(r, query = "", opts = null) {
    const staged = !!opts?.staged;
    const files = r.files || [];
    const dreams = r.dreams || [];
    const terms = memQueryTerms(query);
    const searching = terms.length > 0;
    const by = (f) => files.filter(f);
    const dreamOutcome = renderDreamOutcome(r.last_dream_outcome);
    const lastDreamTime = r.last_dream && !["failed", "recovered"].includes(r.last_dream_outcome) ? dayTime(r.last_dream) : "";
    const lastDream = [esc(lastDreamTime), dreamOutcome].filter(Boolean).join(" ") || esc(tx("mem.dreamNever", "还没有"));
    const nextDream = r.next_dream ? tx("mem.dreamNextNote", "{time}（当天有新对话才会做）", { time: dayTime(r.next_dream) }) : tx("mem.dreamOff", "已关闭");
    const dream = r.dreaming ? tx("mem.dreamingBanner", "<b>Collie 正在做梦</b>：回顾最近的对话，整理记忆。整理完会自己醒来，期间的消息会先攒着。")
      : `${esc(tx("mem.dreamLastLabel", "上次做梦："))}${lastDream}${esc(tx("mem.dreamNext", "　·　下次：{next}", { next: nextDream }))}`;
    let matchedFiles = 0;
    let totalHits = 0;
    let searchOpenRemaining = MEM_SEARCH_OPEN_CAP;
    const isRemoteSearch = !!r._isRemoteSearch;
    const card = (f, o = {}, hit = null) => {
      let forceOpen;
      if (searching) {
        const resolved = memFileCache.get(f.name);
        const fEff = resolved ? { ...f, ...resolved, summary_only: false } : f;
        const hasBody = memFileHasBody(fEff);
        if (hasBody && searchOpenRemaining > 0) {
          searchOpenRemaining--;
          forceOpen = true;
        } else {
          forceOpen = false;
        }
      }
      return renderMemoryCardHTML(f, o, hit, terms, { searching, forceOpen });
    };
    const filterFiles = (list, labelOf) => {
      if (!searching) return list.map((f) => ({ f, hit: null }));
      const out = [];
      for (const f of list) {
        const lbl = labelOf ? labelOf(f) : f.name;
        const cached = memFileCache.get(f.name);
        const snippetText = f.snippet || f.preview || "";
        const text = cached ? cached.text : (f.text || [f.title, snippetText].filter(Boolean).join("\n") || "");
        let hit = matchMemoryItem(lbl, f.name, text, terms);
        if (!hit.matched && isRemoteSearch && f.summary_only && !cached) {
          const titleHit = findTermRanges(lbl, terms).length > 0
            || findTermRanges(f.name, terms).length > 0
            || findTermRanges(f.title || "", terms).length > 0;
          hit = {
            matched: true,
            hits: Math.max(1, Number(f.hits) || 1),
            titleHit,
            bodyHit: !!snippetText || !titleHit,
          };
        } else if (hit.matched && f.summary_only && !cached) {
          hit = {
            ...hit,
            hits: Math.max(hit.hits, Number(f.hits) || 1),
            bodyHit: hit.bodyHit || !!snippetText,
          };
        }
        if (hit.matched) {
          matchedFiles++;
          totalHits += hit.hits;
          out.push({ f: cached ? { ...f, ...cached, name: f.name, summary_only: false } : f, hit });
        }
      }
      return out;
    };
    const group = (title, note, list, o = {}) => {
      const labelOf = (f, i) => {
        const cfg = typeof o.card === "function" ? o.card(f, i) : o.card || {};
        return cfg.label || f.name;
      };
      const items = filterFiles(list, labelOf);
      if (searching && !items.length) return "";
      if (!items.length && !o.always) return "";
      const noteText = searching ? tx("mem.hitFiles", "命中 {n} 项", { n: items.length }) : note;
      const cardCls = o.deferFolds && !searching ? "card mem-defer-card" : "card";
      const secAttr = o.secKey ? ` data-mem-sec="${esc(o.secKey)}"` : "";
      return `<h4 class="mem-h">${title}<span class="muted">${noteText}</span></h4>
      <div class="${cardCls}"${secAttr}>${items.length ? items.map(({ f, hit }, i) => card(f, typeof o.card === "function" ? o.card(f, i) : o.card || {}, hit)).join("") : `<div class="empty-row">${esc(o.empty || tx("common.empty", "空"))}</div>`}</div>`;
    };
    const okrs = by((f) => f.name === "okr.md" && !f.legacy);
    const ins = by((f) => f.name === "instructions.md");
    const tasks = by((f) => /^tasks\/[^/]+\.md$/.test(f.name) && f.name !== "tasks/index.md");
    const notes = by((f) => f.name.startsWith("notes/")).sort((a, b) => (a.name === "notes/index.md" ? -1 : b.name === "notes/index.md" ? 1 : a.name.localeCompare(b.name)));
    let done = by((f) => f.name.startsWith("tasks/done/")).sort((a, b) => new Date(b.mod) - new Date(a.mod));
    const usingLazyDone = !searching && !done.length && r === __S.memData && memDoneState.loaded && memDoneState.files.length > 0;
    if (usingLazyDone) {
      done = memDoneState.files;
    }
    const doneTotal = Math.max(done.length, Number(r.done_count) || 0, usingLazyDone ? memDoneState.total : 0);
    const msgs = by((f) => f.name === "messages.md");
    const legacy = by((f) => f.legacy);
    const msgBytes = r.messages ?? msgs.reduce((s, f) => s + (f.size || 0), 0);
    const upFront = r.up_front ?? Math.max(0, (r.loaded || 0) - msgBytes);
    const budget = r.budget || (24 << 10);
    const over = upFront > budget;

    // Top Dream Status Card + Slim 1-Line Latest Dream Summary (click to expand full journal)
    let statusCard = "";
    if (!searching) {
      const latestDreamRaw = dreams[0] || null;
      const latestDream = latestDreamRaw ? (resolveCachedMemFile(latestDreamRaw.name, "dream") || latestDreamRaw) : null;
      const latestSum = latestDream ? extractDreamSummary(latestDream) : null;
      const latestDreamHasBody = memFileHasBody(latestDream);
      const dreamSumHtml = latestSum ? `<div class="mem-dream-sum" data-dream-name="${esc(latestDream.name)}">
          <button type="button" class="mem-dream-row" data-act="dream-sum-toggle" aria-expanded="${memDreamExpanded ? "true" : "false"}" aria-controls="mem-dream-full">
            <span class="mem-dream-sum-title">${esc(tx("mem.dreamSummaryTitle", "最近做梦摘要"))}<span class="mem-dream-sum-stamp">${esc(latestSum.stamp)}</span></span>
            <span class="mem-dream-one" title="${esc(latestSum.oneLine)}">${esc(latestSum.oneLine)}</span>
            <span class="mem-dream-chev"><span>${esc(memDreamExpanded ? tx("common.collapse", "收起") : tx("common.expandDetails", "展开详情"))}</span><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M4.25 6.25L8 10l3.75-3.75"/></svg></span>
          </button>
          ${memDreamExpanded ? (latestDreamHasBody
            ? `<div id="mem-dream-full" class="mem-dream-full msg assistant">${md(latestDream.text)}</div>`
            : `<div id="mem-dream-full" class="mem-dream-full msg assistant" data-dream-lazy="${esc(latestDream.name)}"><div class="mem-lazy-hint muted">${esc(tx("mem.loadingBody", "加载正文…"))}</div></div>`) : ""}
        </div>` : "";
      statusCard = `<div class="card mem-status-card"><div class="mem-dream"><span class="dot ${r.dreaming ? "starting" : "asleep"}"></span><span class="grow">${dream}</span>
          <button type="button" class="btn small" data-act="dream-now" ${r.dreaming ? "disabled" : ""}>${esc(r.dreaming ? tx("mem.dreamingBtn", "做梦中…") : tx("mem.dreamNowBtn", "现在整理"))}</button></div>
          ${dreamSumHtml}
          <div class="mem-load">
            <div class="mem-load-row">
              <span class="mem-load-main" id="mem-front-label">${esc(tx("mem.frontLabel", "前置记忆"))} <b class="${over ? "warn" : ""}">${kbNum(upFront)}</b> / ${kbCap(budget)}${over ? `<span class="mem-warn-note">${esc(tx("mem.overBudget", "超出预算，做梦时会精简"))}</span>` : ""}</span>
        <span class="mem-load-msg">${esc(tx("mem.recentMsg", "近期消息"))} <b>${kb(msgBytes)}</b><span class="muted">${esc(tx("mem.autoRecorded", " · 自动记录"))}</span></span>
      </div>
      <progress class="mem-meter${over ? " warn" : ""}" max="${budget}" value="${Math.min(upFront, budget)}" aria-labelledby="mem-front-label"></progress>
      <div class="mem-load-sub muted">${tx("mem.budgetNoteHtml", "仅你的约定、笔记索引与进行中的事计入 {cap} 预算；<code>messages.md</code> 由 hub 自动维护，不占预算", { cap: esc(kbCap(budget)) })}</div>
          </div></div>`;
    }

    const buildDreamSection = () => {
      const dreamItems = searching
        ? dreams.map((d) => {
            const title = formatDreamStamp(d.name);
            const cached = memFileCache.get("dreams/" + d.name);
            const dUse = cached ? { ...d, ...cached, name: d.name, summary_only: false } : d;
            const snippetText = dUse.snippet || dUse.preview || "";
            let hit = matchMemoryItem(title, "dreams/" + d.name, dUse.text || snippetText, terms);
            if (!hit.matched && isRemoteSearch && dUse.summary_only && !cached) {
              const titleHit = findTermRanges(title, terms).length > 0 || findTermRanges(d.name, terms).length > 0;
              hit = {
                matched: true,
                hits: Math.max(1, Number(dUse.hits) || 1),
                titleHit,
                bodyHit: !!snippetText || !titleHit,
              };
            } else if (hit.matched && dUse.summary_only && !cached) {
              hit = {
                ...hit,
                hits: Math.max(hit.hits, Number(dUse.hits) || 1),
                bodyHit: hit.bodyHit || !!snippetText,
              };
            }
            if (!hit.matched) return null;
            matchedFiles++;
            totalHits += hit.hits;
            return { d: dUse, title, hit };
          }).filter(Boolean)
        : dreams.map((d) => ({ d, title: formatDreamStamp(d.name), hit: null }));
      return dreamItems.length ? `<h4 class="mem-h">${esc(tx("mem.dreamLogs", "做梦日志"))}<span class="muted">${esc(searching ? tx("mem.hitDreams", "命中 {n} 篇", { n: dreamItems.length }) : tx("mem.dreamLogsNote", "{n} 篇 · 夜间回顾与跨会话整理", { n: dreams.length }))}</span></h4>
        <div class="${searching ? "card" : "card mem-defer-card"}">${dreamItems.map(({ d, title, hit }) => {
          const snipFallback = d.snippet || d.preview || "";
          const snipHtml = searching && hit?.bodyHit
            ? (buildMemorySnippet(d.text || snipFallback, terms) || (snipFallback ? highlightEscapedText(snipFallback, terms) : ""))
            : "";
          const subText = snipFallback !== "" ? snipFallback : memFirstLine(d.text || "", d.name);
          const subHtml = snipHtml || (searching ? highlightEscapedText(subText, terms) : esc(subText));
          const nameHtml = searching ? highlightEscapedText(title, terms) : esc(title);
          const hitBadge = searching && hit ? `<span class="mem-hit-cnt">${esc(tx("mem.hitSpots", "{n} 处", { n: hit.hits }))}</span>` : "";
          const hasBody = memFileHasBody(d);
          const openDream = searching && hasBody && searchOpenRemaining > 0;
          const dreamSummary = `<summary><span class="grow mem-sub${snipHtml ? " is-snip" : ""}">${subHtml}</span><span class="muted mem-name">${nameHtml}</span>${hitBadge ? `<span class="mem-meta-r">${hitBadge}</span>` : ""}</summary>`;
          if (openDream) {
            searchOpenRemaining--;
            return `<details class="mem-fold" open data-mem-key="dream:${esc(d.name)}">${dreamSummary}<div class="mem-body msg assistant" data-view>${md(d.text || "")}</div></details>`;
          }
          return `<details class="mem-fold" data-mem-key="dream:${esc(d.name)}">${dreamSummary}<div class="mem-body msg assistant" data-view data-mem-lazy="1" data-mem-kind="dream"></div></details>`;
        }).join("")}</div>` : "";
    };

    const buildDoneSection = () => {
      const doneItems = filterFiles(done, (f) => f.name.replace(/^tasks\/done\//, ""));
      if (!searching && doneTotal > 0 && doneItems.length === 0) {
        return `<details class="mem-done" data-path="tasks/done/" data-mem-key="group:done" data-done-lazy="1"><summary class="mem-h">${esc(tx("mem.doneTitle", "已结束"))}<span class="muted">${esc(tx("mem.doneNote", "{n} 件 · 做完或放弃的事，不再先读", { n: doneTotal }))}</span></summary>
          <div class="mem-done-buckets"><div class="mem-lazy-hint muted">${esc(tx("mem.doneLazyHint", "展开后按时间分组加载归档…"))}</div></div></details>`;
      }
      if (doneItems.length) {
        const hasMoreDone = usingLazyDone ? memDoneState.hasMore : (doneTotal > doneItems.length);
        return `<details class="mem-done" ${searching ? "open" : ""} data-path="tasks/done/" data-mem-key="group:done"><summary class="mem-h">${esc(tx("mem.doneTitle", "已结束"))}<span class="muted">${esc(searching ? tx("mem.hitDone", "命中 {shown} / {total} 件", { shown: doneItems.length, total: doneTotal }) : tx("mem.doneNote", "{n} 件 · 做完或放弃的事，不再先读", { n: doneTotal }))}</span></summary>
          <div class="mem-done-buckets">${renderDoneBucketsInnerHTML(doneItems, doneTotal, hasMoreDone, searching, terms, card)}</div></details>`;
      }
      return "";
    };

    const buildNotesSection = () => group(tx("mem.notesTitle", "笔记"), tx("mem.notesNote", "只先读索引，其余需要时读"), notes, {
      card: (f) => ({ open: f.name === "notes/index.md", label: f.name.replace(/^notes\//, "") }),
      deferFolds: true,
    });
    const buildMsgsSection = () => group(tx("mem.msgsTitle", "最近说过的话"), tx("mem.msgsNote", "hub 自动记录最近 10 条，每次都读，避免重复"), msgs, {
      card: { edit: false, label: "messages.md", preferPreview: true },
    });

    // Progressive cold first-paint plan: mount above-the-fold sections synchronously so Frame-0
    // Layout stays well under 16ms, then stream below-the-fold sections in tiny rAF slices.
    if (staged && !searching) {
      const legacyHtml = legacy.length ? group(tx("mem.legacyTitle", "旧版记忆"), tx("mem.legacyNote", "等下次做梦或换会话时拆进 memory/"), legacy, { card: { open: true } }) : "";
      const okrHtml = group(tx("mem.okrTitle", "目标"), tx("mem.okrNote", "按需读"), okrs, {
        card: { label: "okr.md", sub: "", showMod: true, showChevron: true, plain: true },
      });
      const TASK_INIT = 10;
      const tasksInit = tasks.slice(0, TASK_INIT);
      const tasksRest = tasks.slice(TASK_INIT);
      const tasksHtml = group(tx("mem.tasksTitle", "进行中的事"), tx("mem.tasksNote", "一件事一个文件，每次都读"), tasksInit, {
        card: (f) => ({ label: f.name.replace(/^tasks\//, ""), crew: true }),
        always: true,
        empty: tx("mem.tasksEmpty", "没有进行中的事"),
        secKey: "tasks",
      });
      const deferred = [];
      for (let i = 0; i < tasksRest.length; i += 16) {
        const slice = tasksRest.slice(i, i + 16);
        deferred.push({
          targetSel: '[data-mem-sec="tasks"]',
          build: () => slice.map((f) => card(f, { label: f.name.replace(/^tasks\//, ""), crew: true })).join(""),
        });
      }
      let insHeadHtml = "";
      if (ins.length === 1) {
        const insResolved = memFileCache.get(ins[0].name);
        const insEff = insResolved ? { ...ins[0], ...insResolved, name: ins[0].name, summary_only: false } : ins[0];
        const insHasBody = memFileHasBody(insEff);
        const insInitCap = tasksInit.length <= 6 ? 10 : 14;
        const buildInsSection = () => {
          if (!insHasBody) {
            return {
              html: group(tx("mem.insTitle", "你的约定"), tx("mem.insNote", "每次都读 · 长期要求和偏好"), ins, {
                card: { open: true, label: "instructions.md", sub: "", customKind: "instructions", customBody: (f) => instructionsPreviewHTML(f, terms) },
                always: true,
                empty: tx("mem.insEmpty", "还没有"),
              }),
              tail: [],
            };
          }
          const parts = instructionsPreviewParts(insEff, terms, insInitCap);
          return {
            html: group(tx("mem.insTitle", "你的约定"), tx("mem.insNote", "每次都读 · 长期要求和偏好"), ins, {
              card: { open: true, label: "instructions.md", sub: "", customKind: "instructions", customBody: () => parts.html },
              always: true,
              empty: tx("mem.insEmpty", "还没有"),
            }),
            tail: parts.deferred,
          };
        };
        if (tasksInit.length <= 6) {
          const built = buildInsSection();
          insHeadHtml = built.html;
          for (const d of built.tail) deferred.push(d);
        } else {
          deferred.push({
            targetSel: null,
            expand: () => {
              const built = buildInsSection();
              return { html: built.html, followups: built.tail };
            },
          });
        }
      } else {
        const insEmptyHtml = group(tx("mem.insTitle", "你的约定"), tx("mem.insNote", "每次都读 · 长期要求和偏好"), ins, {
          card: { open: true, label: "instructions.md", sub: "", customKind: "instructions", customBody: (f) => instructionsPreviewHTML(f, terms) },
          always: true,
          empty: tx("mem.insEmpty", "还没有"),
        });
        if (tasksInit.length <= 6) insHeadHtml = insEmptyHtml;
        else if (insEmptyHtml) deferred.push({ targetSel: null, build: () => insEmptyHtml });
      }
      if (notes.length) {
        deferred.push({ targetSel: null, build: buildNotesSection, hydrate: true });
      }
      if (msgs.length || dreams.length || doneTotal > 0 || done.length) {
        deferred.push({
          targetSel: null,
          build: () => [buildMsgsSection(), buildDreamSection(), buildDoneSection()].filter(Boolean).join(""),
          hydrate: true,
        });
      }
      return {
        html: [statusCard, legacyHtml, okrHtml, tasksHtml, insHeadHtml].filter(Boolean).join(""),
        deferred,
        matchedFiles: 0,
        totalHits: 0,
        truncated: false,
        searching: false,
      };
    }

    const dreamSection = buildDreamSection();
    const doneSection = buildDoneSection();
    const bodySections = [
      legacy.length ? group(tx("mem.legacyTitle", "旧版记忆"), tx("mem.legacyNote", "等下次做梦或换会话时拆进 memory/"), legacy, { card: { open: true } }) : "",
      group(tx("mem.okrTitle", "目标"), tx("mem.okrNote", "按需读"), okrs, {
        card: {
          label: "okr.md",
          sub: "",
          showMod: true,
          showChevron: true,
          plain: true,
        },
      }),
      group(tx("mem.tasksTitle", "进行中的事"), tx("mem.tasksNote", "一件事一个文件，每次都读"), tasks, { card: (f) => ({ label: f.name.replace(/^tasks\//, ""), crew: true }), always: !searching, empty: tx("mem.tasksEmpty", "没有进行中的事") }),
      group(tx("mem.insTitle", "你的约定"), tx("mem.insNote", "每次都读 · 长期要求和偏好"), ins, {
        card: {
          open: true,
          label: "instructions.md",
          sub: "",
          customKind: "instructions",
          customBody: (f) => instructionsPreviewHTML(f, terms),
        },
        always: !searching,
        empty: tx("mem.insEmpty", "还没有"),
      }),
      buildNotesSection(),
      buildMsgsSection(),
      dreamSection,
      doneSection,
    ].filter(Boolean).join("");

    const emptySearch = searching && matchedFiles === 0 ? `<div class="card mem-empty">
        <svg class="mem-empty-ico" viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="M20 20l-3.5-3.5"/></svg>
        <div class="mem-empty-title">${esc(tx("mem.searchEmptyTitle", "未找到包含「{q}」的记忆", { q: query.trim() }))}</div>
      <div class="mem-empty-sub">${esc(tx("mem.searchEmptySub", "试试换个关键词，可按标题、文件路径或正文检索约定、任务、笔记、已结束事项和做梦日志。"))}</div>
      <button type="button" class="btn small" data-act="mem-search-clear">${esc(tx("mem.searchClear", "清空搜索"))}</button>
      </div>` : "";

    return {
      html: statusCard + (emptySearch || bodySections),
      deferred: null,
      matchedFiles: typeof r._searchTotalFiles === "number" ? r._searchTotalFiles : matchedFiles,
      totalHits: typeof r._searchTotalHits === "number" ? r._searchTotalHits : totalHits,
      truncated: !!r._searchTruncated,
      searching,
    };
  }

  function snapshotOpenMemoryKeys(root) {
    const out = new Set();
    if (!root) return out;
    for (const d of root.querySelectorAll?.("details[open]") || []) {
      const k = d.dataset?.memKey || d.dataset?.path || d.querySelector?.("summary")?.textContent;
      if (k) out.add(k);
    }
    return out;
  }
  function restoreOpenMemoryKeys(root, openSet) {
    if (!root || !openSet) return;
    for (const d of root.querySelectorAll?.("details") || []) {
      const k = d.dataset?.memKey || d.dataset?.path || d.querySelector?.("summary")?.textContent;
      if (k) d.open = openSet.has(k);
    }
  }
  function ensureMemoryShell(body) {
    let wrap = body.querySelector?.(".mem-search-wrap");
    let content = body.querySelector?.("#mem-content");
    if (!wrap || !content) {
      body.innerHTML = `<div class="mem-search-wrap" role="search">
          <label for="mem-search-input" class="visually-hidden" data-i18n="mem.searchAria">${esc(tx("mem.searchAria", "搜索记忆"))}</label>
        <svg class="mem-search-ico" viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="M20 20l-3.5-3.5"/></svg>
        <input id="mem-search-input" class="mem-search-input" type="search" data-i18n-placeholder="mem.searchPlaceholder" placeholder="${esc(tx("mem.searchPlaceholder", "搜索约定、任务、笔记、做梦日志…"))}" autocomplete="off" spellcheck="false" value="${esc(__S.memQuery)}">
        <span id="mem-search-meta" class="mem-search-meta" aria-live="polite" hidden></span>
        <button type="button" id="mem-search-clear" class="mem-search-clear" data-act="mem-search-clear" data-i18n-aria="mem.searchClear" data-i18n-title="mem.searchClear" aria-label="${esc(tx("mem.searchClear", "清空搜索"))}" title="${esc(tx("mem.searchClear", "清空搜索"))}"${__S.memQuery ? "" : " hidden"}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M18 6L6 18M6 6l12 12"/></svg></button>
        </div>
        <div id="mem-content"></div>`;
      wrap = body.querySelector?.(".mem-search-wrap");
      content = body.querySelector?.("#mem-content");
      const inp = wrap?.querySelector?.("#mem-search-input");
      if (inp) {
        const ime = trackIME(inp);
        inp.addEventListener("input", () => setMemoryQuery(inp.value));
        inp.addEventListener("keydown", (ev) => {
          if (ev.key === "Enter") {
            if (isIMEComposing(ev, ime) || isPostCompositionSafariEnter(ev, ime)) return;
            ev.preventDefault();
          } else if (ev.key === "Escape") {
            if (isIMEComposing(ev, ime)) return;
            if (__S.memQuery) {
              ev.preventDefault();
              setMemoryQuery("", { syncInput: true, focus: true });
            } else {
              inp.blur?.();
            }
          }
        });
      }
    }
    return { wrap, content };
  }
  function renderMemoryView(body, r, opts = {}) {
    if (!body || !r) return;
    cancelMemoryDeferredRender();
    const { wrap, content } = ensureMemoryShell(body);
    if (!content) return;
    const soft = !!content.innerHTML && gmLive();
    const prevOpen = opts.preserveOpen ? snapshotOpenMemoryKeys(content) : null;
    const useStaged = !__S.memQuery.trim() && !pendingMemoryFocus && !soft && !opts.sync && !opts.preserveOpen && !opts.restorePreSearch
      && !(opts.restore?.scrollTop > 0) && typeof requestAnimationFrame === "function"
      && typeof content.insertAdjacentHTML === "function";
    const res = renderMemoryHTML(r, __S.memQuery, { staged: useStaged });
    gmKeyed(content, ".mem-ins-item", () => { content.innerHTML = res.html; }, soft && !__S.memQuery && content.querySelector?.(".mem-ins-item"));
    if (soft) gmIn(content.querySelector?.(".mem-ins-undo") || content, "is-gm-swap", 1);
    hydrateRichContent(content);
    const meta = wrap?.querySelector?.("#mem-search-meta");
    if (meta) {
      if (res.searching) {
        if (opts.remotePending) {
          meta.textContent = res.matchedFiles ? tx("mem.searchingCount", "{n} 项 · 全量检索中…", { n: res.matchedFiles }) : tx("mem.searchingFull", "全量检索中…");
        } else {
          const capNote = res.truncated ? tx("mem.searchCap", "（显示前 60 项）") : "";
      meta.textContent = res.matchedFiles ? tx("mem.searchMeta", "{files} 项 · {hits} 处{cap}", { files: res.matchedFiles, hits: res.totalHits, cap: capNote }) : tx("mem.searchZero", "0 项");
        }
        meta.hidden = false;
      } else {
        meta.textContent = "";
        meta.hidden = true;
      }
    }
    const clearBtn = wrap?.querySelector?.("#mem-search-clear");
    if (clearBtn) clearBtn.hidden = !__S.memQuery;
    if (opts.restorePreSearch && __S.memPreSearchOpen && !res.searching) {
      restoreOpenMemoryKeys(content, __S.memPreSearchOpen);
      __S.memPreSearchOpen = null;
    } else if (prevOpen && !res.searching) {
      restoreOpenMemoryKeys(content, prevOpen);
    }
    if (!res.searching) {
      for (const openFold of content.querySelectorAll?.("details.mem-fold[open]") || []) {
        hydrateMemoryFold(openFold);
      }
      const lazyDreamFull = content.querySelector?.("#mem-dream-full[data-dream-lazy]");
      const lazyDreamName = lazyDreamFull?.dataset?.dreamLazy || "";
      if (lazyDreamFull && lazyDreamName) {
        ensureMemFileText(lazyDreamName, "dream").then((file) => {
          if (!lazyDreamFull.isConnected || !file) return;
          lazyDreamFull.removeAttribute("data-dream-lazy");
          lazyDreamFull.innerHTML = md(file.text || "");
          hydrateRichContent(lazyDreamFull);
          gmIn(lazyDreamFull, "is-gm-swap");
        }).catch((err) => {
          if (lazyDreamFull.isConnected) {
            lazyDreamFull.innerHTML = `<div class="mem-lazy-hint muted">${esc(err?.message || tx("common.loadFailed", "加载失败"))}</div>`;
          }
        });
      }
    }
    applyMemoryHighlights(content, memQueryTerms(__S.memQuery));
    focusPendingMemoryCard(body);
    if (useStaged && Array.isArray(res.deferred) && res.deferred.length) {
      const queue = [...res.deferred];
      const gen = memRenderGen;
      const step = () => {
        memRenderRAF = 0;
        if (gen !== memRenderGen || !content.isConnected || __S.view !== "auto" || __S.autoTab !== "memory" || __S.memEditing || __S.memQuery.trim()) return;
        const job = queue.shift();
        if (!job) return;
        let html = "";
        if (typeof job.expand === "function") {
          const out = job.expand();
          html = out?.html || "";
          if (Array.isArray(out?.followups) && out.followups.length) {
            queue.unshift(...out.followups);
          }
        } else if (typeof job.build === "function") {
          html = job.build() || "";
        }
        if (html) {
          const host = job.targetSel ? content.querySelector?.(job.targetSel) : content;
          if (host && typeof host.insertAdjacentHTML === "function") {
            const beforeLen = host.children ? host.children.length : 0;
            host.insertAdjacentHTML("beforeend", html);
            if (job.hydrate && host.children) {
              for (let i = beforeLen; i < host.children.length; i++) {
                hydrateRichContent(host.children[i]);
              }
            }
            for (const openFold of host.querySelectorAll?.('details.mem-fold[open]:has([data-view][data-mem-lazy="1"])') || host.querySelectorAll?.("details.mem-fold[open]") || []) {
              if (openFold.querySelector?.('[data-view][data-mem-lazy="1"]')) hydrateMemoryFold(openFold);
            }
          }
        }
        if (queue.length) {
          memRenderRAF = requestAnimationFrame(step);
        }
      };
      memRenderRAF = requestAnimationFrame(step);
    }
  }
  function needsRemoteMemorySearch(data) {
    if (!data) return false;
    if (data.summary_mode) return true;
    const files = data.files || [];
    if (files.some((f) => f.summary_only)) return true;
    if ((data.dreams || []).some((d) => d.summary_only)) return true;
    const loadedDone = files.filter((f) => f.name.startsWith("tasks/done/")).length;
    return (Number(data.done_count) || 0) > loadedDone;
  }
  function setMemoryQuery(q, { syncInput = false, focus = false } = {}) {
    const body = $("#auto-body");
    const content = body?.querySelector?.("#mem-content");
    const wasSearching = !!__S.memQuery.trim();
    const next = String(q ?? "");
    const nowSearching = !!next.trim();
    cancelMemorySearch();
    if (!wasSearching && nowSearching && content) {
      __S.memPreSearchOpen = snapshotOpenMemoryKeys(content);
    }
    __S.memQuery = next;
    if (!nowSearching) __S.memSearchRemote = null;
    const inp = body?.querySelector?.("#mem-search-input");
    if (inp && syncInput && inp.value !== __S.memQuery) inp.value = __S.memQuery;
    if (inp && focus) inp.focus?.();
    if (!__S.memData || !body) return;

    if (nowSearching && needsRemoteMemorySearch(__S.memData)) {
      const trimmed = next.trim();
      renderMemoryView(body, __S.memData, { remotePending: true });
      memSearchTimer = setTimeout(async () => {
        memSearchTimer = 0;
        if (__S.memQuery.trim() !== trimmed || __S.view !== "auto" || __S.autoTab !== "memory") return;
        const ac = typeof AbortController !== "undefined" ? new AbortController() : null;
        memSearchAbort = ac;
        try {
          const res = await api(`/api/super/memory/search?q=${encodeURIComponent(trimmed)}&limit=60`, { signal: ac?.signal });
          if (__S.memQuery.trim() !== trimmed || __S.view !== "auto" || __S.autoTab !== "memory") return;
          __S.memSearchRemote = {
            query: trimmed,
            files: res.files || [],
            dreams: res.dreams || [],
            totalFiles: Number(res.total_files) || 0,
            totalHits: Number(res.total_hits) || 0,
            truncated: !!res.truncated,
          };
          for (const f of __S.memSearchRemote.files) {
            if (typeof f.text === "string" && !f.summary_only) {
              memFileCache.set(f.name, { text: f.text, size: f.size, mod: f.mod, title: f.title || memTitleFromText(f.text), preview: f.preview || memFirstLine(f.text, "") });
            }
          }
          for (const d of __S.memSearchRemote.dreams) {
            if (typeof d.text === "string" && !d.summary_only) {
              memFileCache.set("dreams/" + d.name, { text: d.text, size: d.size, mod: d.mod, title: d.title || memTitleFromText(d.text), preview: d.preview || memFirstLine(d.text, "") });
            }
          }
          renderMemoryView(body, buildRemoteSearchMemoryView(__S.memData, __S.memSearchRemote));
        } catch (err) {
          if (err?.aborted) return;
          if (__S.memQuery.trim() === trimmed) renderMemoryView(body, __S.memData);
        } finally {
          if (memSearchAbort === ac) memSearchAbort = null;
        }
      }, 120);
      return;
    }

    renderMemoryView(body, __S.memData, {
      preserveOpen: !wasSearching && !nowSearching,
      restorePreSearch: wasSearching && !nowSearching,
    });
  }

  var pendingMemoryFocus = null;
  function openMemoryFromSearch(hit, query = "") {
    const hitRoute = hit?.route || {};
    const rawPath = String(hitRoute.path || hit?.id || "").trim();
    if (!rawPath) return;
    const isDream = hit?.kind === "dream" || hitRoute.kind === "dream" || rawPath.startsWith("dreams/");
    const path = isDream ? rawPath.replace(/^dreams\//, "") : rawPath.replace(/^memory\//, "");
    pendingMemoryFocus = {
      key: (isDream ? "dream:" : "file:") + path,
      path,
      kind: isDream ? "dream" : "file",
      query: String(query || "").trim(),
    };
    __S.autoTab = "memory";
    store.set("autoTab", __S.autoTab);
    if (__S.view === "auto") {
      openAuto();
      focusPendingMemoryCard($("#auto-body"));
    } else {
      location.hash = "#/auto?tab=memory";
      route();
    }
  }
  function focusPendingMemoryCard(body) {
    const target = pendingMemoryFocus;
    if (!target || !body || __S.view !== "auto" || __S.autoTab !== "memory") return false;
    const escKey = typeof CSS !== "undefined" && CSS.escape ? CSS.escape(target.key) : target.key.replace(/["\\]/g, "\\$&");
    const card = body.querySelector?.(`details[data-mem-key="${escKey}"]`);
    if (card) {
      pendingMemoryFocus = null;
      card.open = true;
      hydrateMemoryFold(card);
      const reduced = typeof prefersReducedMotion === "function" && prefersReducedMotion();
      card.scrollIntoView?.({ behavior: reduced ? "auto" : "smooth", block: "center" });
      return true;
    }
    if (__S.memData && !__S.memQuery.trim() && (target.query || target.path)) {
      setMemoryQuery(target.query || target.path, { syncInput: true });
      return true;
    }
    return false;
  }

  const PROVIDER_DISPLAY_NAMES = {
    github: "GitHub",
    gitlab: "GitLab",
    gitea: "Gitea",
    forgejo: "Forgejo",
    bitbucket: "Bitbucket",
    codeberg: "Codeberg",
    lark: "Lark",
    slack: "Slack",
    discord: "Discord",
    telegram: "Telegram",
    jira: "Jira",
    linear: "Linear",
    ci: "CI",
    webhook: "Webhook",
  };
  const PROVIDER_I18N_ZH = {
    feishu: ["src.feishu", "飞书"],
    dingtalk: ["src.dingtalk", "钉钉"],
    wecom: ["src.wecom", "企业微信"],
  };
  const PROVIDER_UPPER_TOKENS = new Set(["ci", "cd", "pr", "mr", "qa", "ops", "api", "id", "ui", "ux", "db", "ai", "ml", "sdk", "cli"]);
  const FORGE_ITEM_RE = /^([a-z][a-z0-9_-]{0,31}):([A-Za-z0-9._-]+(?:\/[A-Za-z0-9._-]+)+)([#!])(\d+)$/i;
  const FORGE_REPO_RE = /^([a-z][a-z0-9_-]{0,31}):([A-Za-z0-9._-]+(?:\/[A-Za-z0-9._-]+)+)$/i;
  const OPAQUE_THREAD_TOKEN_RE = /^(?:[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|[0-9a-f]{16,}|(?:oc|om|omt|ou)_[a-z0-9]{8,})$/i;
  const GENERIC_TOPIC_TOKENS = new Set(["default", "main", "general"]);

  function clipLabel(s, max = 36) {
    const str = String(s || "").replace(/\s+/g, " ").trim();
    if (!str) return "";
    const chars = Array.from(str);
    return chars.length > max ? chars.slice(0, max - 1).join("").trimEnd() + "…" : str;
  }
  function isOpaqueThreadToken(s) {
    const v = String(s || "").trim();
    return !v || OPAQUE_THREAD_TOKEN_RE.test(v);
  }
  function humanizeProviderName(kind, opts = {}) {
    const raw = String(kind || "").trim();
    if (!raw) return "";
    const k = raw.toLowerCase();
    if (Object.prototype.hasOwnProperty.call(PROVIDER_I18N_ZH, k)) {
      const [key, zh] = PROVIDER_I18N_ZH[k];
      return tx(key, zh);
    }
    if (Object.prototype.hasOwnProperty.call(PROVIDER_DISPLAY_NAMES, k)) {
      return PROVIDER_DISPLAY_NAMES[k];
    }
    const ints = opts.integrations || __S.intPayload?.integrations || autoCache.integrations?.intData?.integrations;
    if (Array.isArray(ints)) {
      const hit = ints.find((item) => String(item?.kind || "").toLowerCase() === k);
      if (hit?.name) return locInt(hit.name);
    }
    const words = raw.split(/[-_]+/).filter(Boolean);
    if (!words.length) return raw;
    return words.map((w) => {
      const lw = w.toLowerCase();
      if (PROVIDER_UPPER_TOKENS.has(lw)) return lw.toUpperCase();
      return /^[a-z]/.test(w) ? w[0].toUpperCase() + w.slice(1) : w;
    }).join(" ");
  }
  function humanizeThreadTopic(topicRaw, threadTitle = "") {
    const cleanTitle = clipLabel(threadTitle, 32);
    if (cleanTitle && !/^(?:peer|chat|webhook):/i.test(cleanTitle) && !isOpaqueThreadToken(cleanTitle)) {
      return cleanTitle;
    }
    const raw = String(topicRaw || "").trim().replace(/^#+/, "");
    if (!raw) return "";
    if (GENERIC_TOPIC_TOKENS.has(raw.toLowerCase()) || isOpaqueThreadToken(raw)) return "";
    const readable = raw.replace(/[:_-]+/g, " ").replace(/\s+/g, " ").trim();
    return clipLabel(readable, 32);
  }
  function lookupPeerNameInList(list, pidLower) {
    if (!Array.isArray(list)) return "";
    for (const p of list) {
      if (!p) continue;
      if (String(p.id || "").trim().toLowerCase() === pidLower) {
        const name = String(p.name || "").trim();
        if (name) return name;
      }
    }
    return "";
  }
  function lookupPeerNameInMap(mapObj, pid, pidLower) {
    if (!mapObj) return "";
    if (mapObj instanceof Map) {
      const direct = mapObj.get(pid) || mapObj.get(pidLower);
      if (direct && String(direct).trim()) return String(direct).trim();
      for (const [k, v] of mapObj.entries()) {
        if (String(k || "").trim().toLowerCase() === pidLower && String(v || "").trim()) {
          return String(v).trim();
        }
      }
      return "";
    }
    if (typeof mapObj === "object") {
      if (typeof mapObj[pid] === "string" && mapObj[pid].trim()) return mapObj[pid].trim();
      for (const [k, v] of Object.entries(mapObj)) {
        if (k.trim().toLowerCase() === pidLower && typeof v === "string" && v.trim()) {
          return v.trim();
        }
      }
    }
    return "";
  }
  function isUsablePeerFromName(fromVal) {
    const f = String(fromVal || "").trim();
    if (!f) return false;
    const fl = f.toLowerCase();
    if (fl === ROUTER || fl === "you" || fl.startsWith("peer:") || isOpaqueThreadToken(f)) return false;
    return true;
  }
  function extractPeerNameFromTrigger(t, pidLower) {
    if (!t || !isUsablePeerFromName(t.from)) return "";
    const src = String(t.source || "").trim().toLowerCase();
    if (src === "peer:" + pidLower) return String(t.from).trim();
    if (src === "peer") {
      const pt = parsePeerThreadId(t.thread);
      if (pt && pt.peerId.toLowerCase() === pidLower) return String(t.from).trim();
    }
    return "";
  }
  function resolvePeerDisplayName(peerId, ctx = {}) {
    const pid = String(peerId || "").trim();
    if (!pid) return "";
    const pidLower = pid.toLowerCase();
    // 1. Explicit overrides passed by caller (e.g. tests or prebuilt context)
    const fromCtxList = lookupPeerNameInList(ctx.peers, pidLower);
    if (fromCtxList) return fromCtxList;
    const fromCtxMap = lookupPeerNameInMap(ctx.peerNames, pid, pidLower);
    if (fromCtxMap) return fromCtxMap;
    // 2. Live loaded peers state (reflects in-session renames immediately)
    const livePeers = __S.peersPayload?.peers || autoCache.integrations?.peersData?.peers;
    const fromLive = lookupPeerNameInList(livePeers, pidLower);
    if (fromLive) return fromLive;
    // 3. Server-returned peer_names map from /api/super/triggers
    const fromInboxMap = lookupPeerNameInMap(__S.inboxPeerNames, pid, pidLower)
      || lookupPeerNameInMap(autoCache.inbox?.peerNames, pid, pidLower);
    if (fromInboxMap) return fromInboxMap;
    // 4. Optional name field directly on thread object
    const thName = String(ctx.thread?.peer_name || ctx.thread?.peerName || ctx.thread?.source_name || "").trim();
    if (thName && !isPeerThreadId(thName)) return thName;
    // 5. Fallback from peer trigger `from` field
    const fromPre = lookupPeerNameInMap(ctx.fallbackPeerNames, pid, pidLower);
    if (fromPre) return fromPre;
    if (ctx.trigger) {
      const hit = extractPeerNameFromTrigger(ctx.trigger, pidLower);
      if (hit) return hit;
    }
    const trigLists = [ctx.triggers, autoCache.inbox?.triggers];
    for (const list of trigLists) {
      if (!Array.isArray(list)) continue;
      for (const tr of list) {
        const hit = extractPeerNameFromTrigger(tr, pidLower);
        if (hit) return hit;
      }
    }
    return "";
  }
  function buildInboxThreadFormatCtx(triggers = [], threads = [], opts = {}) {
    const ts = Array.isArray(triggers) ? triggers : [];
    const ths = Array.isArray(threads) ? threads : [];
    const threadById = new Map();
    for (const th of ths) {
      if (th && th.id) threadById.set(th.id, th);
    }
    const fallbackPeerNames = new Map();
    for (const t of ts) {
      const ps = parsePeerThreadId(t?.source);
      const pid = ps?.peerId || (String(t?.source || "").trim().toLowerCase() === "peer" ? parsePeerThreadId(t?.thread)?.peerId : "");
      if (!pid) continue;
      const pidLower = pid.toLowerCase();
      if (!fallbackPeerNames.has(pidLower) && isUsablePeerFromName(t?.from)) {
        fallbackPeerNames.set(pidLower, String(t.from).trim());
      }
    }
    const baseCtx = {
      peers: opts.peers,
      peerNames: opts.peerNames,
      integrations: opts.integrations,
      triggers: ts,
      threads: ths,
      threadById,
      fallbackPeerNames,
    };
    // Count peer threads sharing the same display base name to disambiguate multi-topic pals.
    const peerBaseCounts = new Map();
    const peerItems = [];
    const fallbackPal = tx("src.peer", "好狗友");
    for (const th of ths) {
      const parsed = parsePeerThreadId(th?.id);
      if (!parsed) continue;
      const peerName = resolvePeerDisplayName(parsed.peerId, { ...baseCtx, thread: th });
      const baseName = peerName || fallbackPal;
      peerBaseCounts.set(baseName, (peerBaseCounts.get(baseName) || 0) + 1);
      const topic = humanizeThreadTopic(parsed.topicRaw, th?.title || "");
      peerItems.push({ id: th.id, baseName, topic });
    }
    // Disambiguate colliding pal threads with #1/#2 suffix.
    const disambigByThreadId = new Map();
    const prelimCounts = new Map();
    const prelimById = new Map();
    for (const it of peerItems) {
      const multi = (peerBaseCounts.get(it.baseName) || 0) > 1;
      const prelim = multi && it.topic ? `${it.baseName} · ${it.topic}` : it.baseName;
      prelimById.set(it.id, prelim);
      prelimCounts.set(prelim, (prelimCounts.get(prelim) || 0) + 1);
    }
    const prelimSeen = new Map();
    for (const it of peerItems) {
      const prelim = prelimById.get(it.id);
      if ((prelimCounts.get(prelim) || 0) > 1) {
        const idx = (prelimSeen.get(prelim) || 0) + 1;
        prelimSeen.set(prelim, idx);
        disambigByThreadId.set(it.id, `${prelim} #${idx}`);
      }
    }
    return {
      ...baseCtx,
      peerBaseCounts,
      disambigByThreadId,
    };
  }
  function formatThreadSourceInfo(threadId, opts = {}) {
    const raw = String(threadId || "").trim();
    if (!raw || raw === "chat:main" || raw === "main") {
      return { label: tx("inbox.srcMain", "主会话"), kind: "main", topic: "", peerId: "", peerName: "", topicInLabel: false };
    }
    const threadObj = opts.thread || opts.threadById?.get?.(raw) || null;
    const threadTitle = opts.threadTitle ?? threadObj?.title ?? "";

    // 1. Peer (Collie's Pals): peer:<peer_id> or peer:<peer_id>:<topic>
    const peerParsed = parsePeerThreadId(raw);
    if (peerParsed) {
      const peerName = resolvePeerDisplayName(peerParsed.peerId, { ...opts, thread: threadObj });
      const baseName = peerName || tx("src.peer", "好狗友");
      const topic = humanizeThreadTopic(peerParsed.topicRaw, threadTitle);
      let multiPeerTopic = !!opts.multiPeerTopic;
      if (!multiPeerTopic && opts.peerBaseCounts instanceof Map) {
        multiPeerTopic = (opts.peerBaseCounts.get(baseName) || 0) > 1;
      } else if (!multiPeerTopic && Array.isArray(opts.threads)) {
        let sameCount = 0;
        const fallbackPal = tx("src.peer", "好狗友");
        for (const th of opts.threads) {
          const p = parsePeerThreadId(th?.id);
          if (!p) continue;
          const nm = resolvePeerDisplayName(p.peerId, { ...opts, thread: th }) || fallbackPal;
          if (nm === baseName) sameCount++;
        }
        multiPeerTopic = sameCount > 1;
      }
      const disambig = opts.disambigByThreadId?.get?.(raw);
      if (disambig) {
        return { label: disambig, kind: "peer", topic, peerId: peerParsed.peerId, peerName, topicInLabel: !!topic };
      }
      const showTopic = opts.includeTopic === true || (opts.includeTopic !== false && multiPeerTopic && !!topic);
      const label = showTopic && topic ? `${baseName} · ${topic}` : baseName;
      return { label, kind: "peer", topic, peerId: peerParsed.peerId, peerName, topicInLabel: showTopic && !!topic };
    }

    // 2. Feishu / Lark threads
    if (/^(?:feishu|lark):/i.test(raw)) {
      const isLark = /^lark:/i.test(raw);
      const provider = isLark ? "Lark" : tx("src.feishu", "飞书");
      const rest = raw.slice(raw.indexOf(":") + 1).trim();
      const lowerRest = rest.toLowerCase();
      if (!rest || lowerRest === "events") {
        return { label: tx("inbox.srcEvents", "{provider} 动态", { provider }), kind: isLark ? "lark" : "feishu", topic: "", peerId: "", peerName: "", topicInLabel: false };
      }
      const parts = rest.split(":").map((x) => x.trim()).filter(Boolean);
      const isFeedback = parts.some((p) => /^(?:feedback|group[-_]?feedback)$/i.test(p));
      if (isFeedback) {
        const extra = parts.filter((p) => !/^(?:feedback|group[-_]?feedback|group)$/i.test(p) && !isOpaqueThreadToken(p));
        const extraTopic = humanizeThreadTopic(extra.join(" "), threadTitle);
        const fbLabel = isLark ? tx("inbox.srcLarkFeedback", "Lark 群反馈") : tx("inbox.srcFeishuFeedback", "飞书群反馈");
        return { label: extraTopic ? `${fbLabel} · ${extraTopic}` : fbLabel, kind: isLark ? "lark" : "feishu", topic: extraTopic, peerId: "", peerName: "", topicInLabel: !!extraTopic };
      }
      const readableTitle = humanizeThreadTopic("", threadTitle);
      if (readableTitle) {
        return { label: `${provider} · ${readableTitle}`, kind: isLark ? "lark" : "feishu", topic: readableTitle, peerId: "", peerName: "", topicInLabel: true };
      }
      const nonOpaque = parts.filter((p) => !isOpaqueThreadToken(p));
      const topic = nonOpaque.length ? humanizeThreadTopic(nonOpaque.join(" "), "") : "";
      if (topic) {
        return { label: `${provider} · ${topic}`, kind: isLark ? "lark" : "feishu", topic, peerId: "", peerName: "", topicInLabel: true };
      }
      const chatLbl = isLark ? tx("inbox.srcLarkChat", "Lark 会话") : tx("inbox.srcFeishuChat", "飞书会话");
      return { label: chatLbl, kind: isLark ? "lark" : "feishu", topic: "", peerId: "", peerName: "", topicInLabel: false };
    }

    // 3. Group / Feedback threads
    if (/^(?:feedback|group[-_]?feedback|group):/i.test(raw)) {
      const colon = raw.indexOf(":");
      const prefix = raw.slice(0, colon).toLowerCase();
      const rest = raw.slice(colon + 1).trim();
      const parts = rest.split(":").map((x) => x.trim()).filter(Boolean);
      const isFeedback = prefix !== "group" || parts.some((p) => /^(?:feedback|group[-_]?feedback)$/i.test(p));
      if (isFeedback) {
        const extra = parts.filter((p) => !/^(?:feedback|group[-_]?feedback)$/i.test(p) && !isOpaqueThreadToken(p));
        const topic = humanizeThreadTopic(extra.join(" "), threadTitle);
        const base = tx("inbox.srcGroupFeedback", "群反馈");
        return { label: topic ? `${base} · ${topic}` : base, kind: "group", topic, peerId: "", peerName: "", topicInLabel: !!topic };
      }
      const nonOpaque = parts.filter((p) => !isOpaqueThreadToken(p));
      const topic = humanizeThreadTopic(nonOpaque.join(" "), threadTitle);
      const label = topic ? tx("inbox.srcGroupNamed", "群聊 · {name}", { name: topic }) : tx("inbox.srcGroup", "群聊");
      return { label, kind: "group", topic, peerId: "", peerName: "", topicInLabel: !!topic };
    }

    // 4. Other chat / timer / worker / webhook threads
    if (/^chat:/i.test(raw)) {
      const rest = raw.slice(5).trim();
      const topic = humanizeThreadTopic(rest, threadTitle);
      const base = tx("src.chat", "对话");
      return { label: topic ? `${base} · ${topic}` : base, kind: "chat", topic, peerId: "", peerName: "", topicInLabel: !!topic };
    }
    if (/^timers?:/i.test(raw)) {
      const rest = raw.slice(raw.indexOf(":") + 1).trim();
      const topic = humanizeThreadTopic(rest, threadTitle);
      const base = tx("src.timer", "定时");
      return { label: topic ? `${base} · ${topic}` : base, kind: "timer", topic, peerId: "", peerName: "", topicInLabel: !!topic };
    }
    if (/^worker:/i.test(raw)) {
      const rest = raw.slice(7).trim();
      const base = tx("src.worker", "派出的 agent");
      return { label: rest ? `${base} · ${rest}` : base, kind: "worker", topic: rest, peerId: "", peerName: "", topicInLabel: !!rest };
    }
    if (/^webhook:/i.test(raw)) {
      const inner = raw.slice(8).trim();
      if (!inner) return { label: tx("src.webhook", "Webhook"), kind: "webhook", topic: "", peerId: "", peerName: "", topicInLabel: false };
      if (inner.includes(":")) return formatThreadSourceInfo(inner, opts);
      if (inner.toLowerCase() === "events") {
        return { label: tx("inbox.srcEvents", "{provider} 动态", { provider: tx("src.webhook", "Webhook") }), kind: "webhook", topic: "", peerId: "", peerName: "", topicInLabel: false };
      }
      const name = humanizeProviderName(inner, opts);
      return { label: name === tx("src.webhook", "Webhook") ? name : `${tx("src.webhook", "Webhook")} · ${name}`, kind: "webhook", topic: name, peerId: "", peerName: "", topicInLabel: true };
    }

    // 5. Code hosting providers: github:owner/repo#12, gitlab:group/repo!18, custom-forge:org/repo#9
    const itemMatch = FORGE_ITEM_RE.exec(raw);
    if (itemMatch) {
      const provider = humanizeProviderName(itemMatch[1], opts);
      const repoSegs = itemMatch[2].split("/").filter(Boolean);
      const repo = repoSegs[repoSegs.length - 1] || itemMatch[2];
      const sep = itemMatch[3];
      const num = itemMatch[4];
      return { label: `${provider} · ${repo} ${sep}${num}`, kind: "forge", topic: `${repo} ${sep}${num}`, peerId: "", peerName: "", topicInLabel: true };
    }
    const repoMatch = FORGE_REPO_RE.exec(raw);
    if (repoMatch) {
      const provider = humanizeProviderName(repoMatch[1], opts);
      const repoSegs = repoMatch[2].split("/").filter(Boolean);
      const repo = repoSegs[repoSegs.length - 1] || repoMatch[2];
      return { label: `${provider} · ${repo}`, kind: "forge", topic: repo, peerId: "", peerName: "", topicInLabel: true };
    }

    // 6. Generic <prefix>:<rest> (strip raw colon prefix cleanly)
    const colonIdx = raw.indexOf(":");
    if (colonIdx > 0 && colonIdx < raw.length - 1) {
      const prefix = raw.slice(0, colonIdx).trim();
      const rest = raw.slice(colonIdx + 1).trim();
      const provider = humanizeProviderName(prefix, opts);
      if (rest.toLowerCase() === "events") {
        return { label: tx("inbox.srcEvents", "{provider} 动态", { provider }), kind: prefix.toLowerCase(), topic: "", peerId: "", peerName: "", topicInLabel: false };
      }
      if (rest.toLowerCase() === prefix.toLowerCase()) {
        return { label: provider, kind: prefix.toLowerCase(), topic: "", peerId: "", peerName: "", topicInLabel: false };
      }
      const topic = humanizeThreadTopic(rest, threadTitle);
      return { label: topic ? `${provider} · ${topic}` : provider, kind: prefix.toLowerCase(), topic, peerId: "", peerName: "", topicInLabel: !!topic };
    }

    const fallback = humanizeThreadTopic(raw, threadTitle) || raw;
    return { label: fallback, kind: "other", topic: "", peerId: "", peerName: "", topicInLabel: false };
  }
  function formatThreadSourceLabel(threadId, opts = {}) {
    return formatThreadSourceInfo(threadId, opts).label;
  }
  function formatEventSourceLabel(source, opts = {}) {
    const raw = String(source || "").trim();
    if (!raw) return "";
    if (Object.prototype.hasOwnProperty.call(SOURCE_ZH, raw)) return SOURCE_LABEL[raw];
    const lower = raw.toLowerCase();
    if (lower === "peer" || lower.startsWith("peer:")) return tx("src.peer", "好狗友");
    if (lower.startsWith("webhook:")) {
      const inner = raw.slice(8).trim();
      if (!inner) return tx("src.webhook", "Webhook");
      const il = inner.toLowerCase();
      if (il === "peer" || il.startsWith("peer:")) return tx("src.peer", "好狗友");
      if (Object.prototype.hasOwnProperty.call(SOURCE_ZH, il)) return SOURCE_LABEL[il];
      return humanizeProviderName(inner, opts);
    }
    if (raw.includes(":")) return formatThreadSourceLabel(raw, opts);
    return humanizeProviderName(raw, opts);
  }
  function formatEventFromLabel(from, opts = {}) {
    const raw = String(from || "").trim();
    if (!raw) return "";
    if (raw === ROUTER) return "Collie";
    if (raw.toLowerCase() === "feishu") return tx("src.feishu", "飞书");
    if (raw.toLowerCase() === "lark") return "Lark";
    const peerParsed = parsePeerThreadId(raw);
    if (peerParsed) return resolvePeerDisplayName(peerParsed.peerId, opts) || tx("src.peer", "好狗友");
    if (isOpaqueThreadToken(raw)) return "";
    return raw;
  }

  function inboxRowHTML(t, fmtCtx = null) {
    const id = String(t.id ?? "");
    const expanded = inboxExpanded.has(id);
    const textId = inboxTextId(id);
    const ctx = fmtCtx || buildInboxThreadFormatCtx(autoCache.inbox?.triggers, autoCache.inbox?.threads);
    const srcLabel = formatEventSourceLabel(t.source, ctx);
    const threadInfo = formatThreadSourceInfo(t.thread, { ...ctx, trigger: t, thread: ctx.threadById?.get?.(t.thread) });
    const threadLabel = threadInfo.label;
    const srcLower = String(t.source || "").trim().toLowerCase();
    const isPeerSrc = srcLower === "peer" || srcLower.startsWith("peer:");
    const sameProviderAsThread = !!srcLabel && (
      threadLabel === srcLabel
      || threadLabel.startsWith(srcLabel + " · ")
      || threadLabel.startsWith(srcLabel + " ")
      || (srcLabel === tx("src.feishu", "飞书") && threadInfo.kind === "feishu")
      || (srcLabel === "Lark" && threadInfo.kind === "lark")
    );
    const showSrc = !!srcLabel && !sameProviderAsThread;
    const fromLabel = formatEventFromLabel(t.from, ctx);
    const suppressRedundantPeerFrom = isPeerSrc && !!threadInfo.peerName;
    const showFrom = !!fromLabel && !suppressRedundantPeerFrom && fromLabel !== srcLabel && fromLabel !== threadLabel;
    return `<li class="row inbox-row${expanded ? " is-expanded is-expandable" : ""}" data-inbox-id="${esc(id)}">
        <span class="badge ${esc(t.status === "queued" ? "queued" : t.status === "ignored" ? "ignored" : t.action === "candidate" ? "candidate" : "")}">${esc({ queued: tx("inbox.stQueued", "排队"), delivered: tx("inbox.stDelivered", "已投递"), ignored: tx("inbox.stIgnored", "已忽略") }[t.status] || t.status)}</span>
        <div class="inbox-main"><div class="meta"><b>#${esc(id)}</b>${showSrc ? `<span>${esc(srcLabel)}</span>` : ""}${threadLabel ? `<span>${esc(threadLabel)}</span>` : ""}${showFrom ? `<span>from ${esc(fromLabel)}</span>` : ""}${t.targets?.length ? `<span>→ ${esc(t.targets.map((x) => x === ROUTER ? "Collie" : x).join(", "))}</span>` : ""}${t.action === "candidate" ? "<span>candidate</span>" : ""}</div>
        <div class="text inbox-text" id="${esc(textId)}">${esc(t.text)}</div>
        <button type="button" class="inbox-toggle" data-inbox-toggle="${esc(id)}" aria-expanded="${expanded ? "true" : "false"}" aria-controls="${esc(textId)}" aria-label="${esc((expanded ? tx("common.collapse", "收起") : tx("common.expand", "展开")) + " #" + id)}"${expanded ? "" : " hidden"}><span class="inbox-toggle-lbl">${esc(expanded ? tx("common.collapse", "收起") : tx("common.expand", "展开"))}</span><svg class="inbox-toggle-ico" viewBox="0 0 16 16" aria-hidden="true"><path d="M4.25 6.25L8 10l3.75-3.75"/></svg></button></div>
        <span class="right">${when(t.at)}</span></li>`;
  }

  function inboxHTML(ts, ths = []) {
    const multiThread = ths.length > 1;
    if (!multiThread || (__S.inboxThread && !ths.some((th) => th.id === __S.inboxThread))) {
      __S.inboxThread = "";
    }
    if (!multiThread) __S.inboxRoutesOpen = false;
    const shown = filteredInboxTriggers(ts);
    const activeWorkers = (__S.sup.workers || []).filter((w) => !w.ended).map((w) => w.name);
    const fmtCtx = buildInboxThreadFormatCtx(ts, ths);
    const threadLabelOf = (th) => formatThreadSourceInfo(th.id, { ...fmtCtx, thread: th }).label;
    const threadRouteOf = (th) => (th.subscribers?.length ? tx("inbox.subsLabel", "订阅：") + th.subscribers.join(", ") : "→ Collie");
    let threadBar = "";
    if (multiThread) {
      const selTh = __S.inboxThread ? ths.find((th) => th.id === __S.inboxThread) : null;
      const subsChips = (th) => {
        if (!th) return "";
        if (th.id === "chat:main") return `<div class="inbox-subs"><span class="muted">→ Collie</span></div>`;
        const subs = th.subscribers || [];
        const pills = subs.length
          ? subs.map((w) => `<span class="sub-pill">${esc(w)}<button type="button" data-unsub-worker="${esc(w)}" data-unsub-thread="${esc(th.id)}" title="${esc(tx("inbox.unsubTitle", "取消订阅"))}" aria-label="${esc(tx("inbox.unsubAria", "取消 {worker} 订阅", { worker: w }))}">×</button></span>`).join("")
          : `<span class="muted">→ Collie</span>`;
        const addOpts = activeWorkers.filter((w) => !subs.includes(w));
        const adder = addOpts.length
          ? `<select id="inbox-sub-add" data-thread="${esc(th.id)}" data-pick="compact" data-title="${esc(tx("inbox.addSubTitle", "添加订阅 agent"))}"><option value="">${esc(tx("inbox.addSubOpt", "+ 订阅 agent"))}</option>${addOpts.map((w) => `<option value="${esc(w)}">${esc(w)}</option>`).join("")}</select>`
          : "";
        return `<div class="inbox-subs"><span>${esc(tx("inbox.subsLabel", "订阅："))}</span>${pills}${adder}</div>`;
      };
      const routesToggle = !selTh
        ? `<button type="button" class="inbox-routes-btn${__S.inboxRoutesOpen ? " is-open" : ""}" data-act="inbox-routes-toggle" aria-expanded="${__S.inboxRoutesOpen ? "true" : "false"}" aria-controls="inbox-routes-panel"><span>${esc(tx("inbox.routesBtn", "订阅路由"))}</span><svg class="inbox-routes-ico" viewBox="0 0 16 16" aria-hidden="true"><path d="M4.25 6.25L8 10l3.75-3.75"/></svg></button>`
        : "";
      const routesPanel = !selTh
        ? `<div class="inbox-routes-panel" id="inbox-routes-panel"${__S.inboxRoutesOpen ? "" : " hidden"}><div class="card inbox-routes-card"><ul class="rows">${ths.map((th) => `<li class="row inbox-route-row">
          <span class="badge">${th.triggers?.length || 0}</span>
          <div class="inbox-route-main"><div class="meta"><button type="button" class="inbox-route-id" data-inbox-pick-thread="${esc(th.id)}" title="${esc(tx("inbox.filterSourceTitle", "筛选该来源"))}">${esc(threadLabelOf(th))}</button>${th.id === "chat:main" ? `<span class="muted">→ Collie</span>` : th.subscribers?.length ? `<span class="inbox-subs">${th.subscribers.map((w) => `<span class="sub-pill">${esc(w)}<button type="button" data-unsub-worker="${esc(w)}" data-unsub-thread="${esc(th.id)}" title="${esc(tx("inbox.unsubTitle", "取消订阅"))}" aria-label="${esc(tx("inbox.unsubAria", "取消 {worker} 订阅", { worker: w }))}">×</button></span>`).join("")}</span>` : `<span class="muted">→ Collie</span>`}</div></div>
          <span class="right">${when(th.last_at)}</span></li>`).join("")}</ul></div></div>`
        : "";
      threadBar = `<div class="inbox-bar">
        <label class="inbox-filter"><span class="inbox-filter-lbl">${esc(tx("inbox.filterLabel", "事件来源"))}</span><select id="inbox-thread-filter" data-pick="compact" data-title="${esc(tx("inbox.filterSelectTitle", "按事件来源筛选"))}">
          <option value="" ${!__S.inboxThread ? "selected" : ""}>${esc(tx("inbox.filterAll", "全部来源（{n}）", { n: ths.length }))}</option>
          ${ths.map((th) => `<option value="${esc(th.id)}" data-sub="${esc(tx("inbox.filterSub", "{route} · {n} 条", { route: threadRouteOf(th), n: th.triggers?.length || 0 }))}" ${__S.inboxThread === th.id ? "selected" : ""}>${esc(threadLabelOf(th))}</option>`).join("")}
        </select></label>
        ${selTh ? subsChips(selTh) : routesToggle}
      </div>${routesPanel}`;
    }
    const visible = shown.slice(0, __S.inboxRenderLimit);
    const hasMore = shown.length > visible.length || !!autoCache.inbox?.nextBefore;
    const feedFoot = hasMore
      ? `<div class="inbox-feed-foot" id="inbox-feed-foot" data-inbox-sentinel="more" role="status" aria-live="polite"><span class="inbox-feed-status">${esc(tx("inbox.loadingMore", "正在加载更多…"))}</span></div>`
      : shown.length > 0
        ? `<div class="inbox-feed-foot is-done" id="inbox-feed-foot"><span class="inbox-feed-status">${esc(tx("inbox.allShown", "已显示全部 {n} 条", { n: shown.length }))}</span></div>`
        : "";
    return `${threadBar}
      <div class="card inbox-list-card"><ul class="rows" id="inbox-list">${visible.length ? visible.map((t) => inboxRowHTML(t, fmtCtx)).join("") : `<li class="empty-row">${esc(__S.inboxThread ? tx("inbox.emptyThread", "该来源里还没有事件") : tx("inbox.emptyAll", "收件箱是空的"))}</li>`}</ul></div>${feedFoot}`;
  }

  let inboxObserver = null;
  let inboxObserverGen = 0;
  let inboxLoadingMore = false;
  let inboxLoadMoreRAF = 0;
  let inboxScrollFallbackCleanup = null;
  let inboxOverflowRAF = 0;
  function hasSelectionInside(root) {
    try {
      const sel = window.getSelection?.();
      if (!sel || !sel.toString()) return false;
      return !!(
        (sel.anchorNode && root.contains(sel.anchorNode))
        || (sel.focusNode && root.contains(sel.focusNode))
      );
    } catch { return false; }
  }
  function captureInboxScrollAnchor(body) {
    if (!body || body.clientHeight <= 0) return null;
    const scrollTop = body.scrollTop;
    if (scrollTop <= 0) return { scrollTop: 0, id: "", offset: 0 };
    const bodyTop = body.getBoundingClientRect().top;
    for (const row of body.querySelectorAll(".inbox-row")) {
      const rect = row.getBoundingClientRect();
      if (rect.bottom > bodyTop + 1) {
        return { scrollTop, id: row.dataset.inboxId || "", offset: rect.top - bodyTop };
      }
    }
    return { scrollTop, id: "", offset: 0 };
  }
  function restoreInboxScrollAnchor(body, anchor) {
    if (!body || !anchor || body.clientHeight <= 0) return;
    if (anchor.id) {
      const row = [...body.querySelectorAll(".inbox-row")].find((el) => el.dataset.inboxId === anchor.id);
      if (row) {
        const bodyTop = body.getBoundingClientRect().top;
        const rowTop = row.getBoundingClientRect().top;
        const target = Math.max(0, body.scrollTop + (rowTop - bodyTop) - anchor.offset);
        markProgrammaticScroll();
        body.scrollTop = target;
        return;
      }
    }
    if (anchor.scrollTop > 0) {
      markProgrammaticScroll();
      body.scrollTop = anchor.scrollTop;
    }
  }
  function syncInboxRow(row) {
    if (!row) return false;
    const id = String(row.dataset?.inboxId || "");
    const textEl = row.querySelector(".inbox-text");
    const btn = row.querySelector(".inbox-toggle");
    if (!id || !textEl || !btn) return false;
    const expanded = inboxExpanded.has(id);
    row.classList.toggle("is-expanded", expanded);
    const truncated = !expanded && textEl.clientHeight > 0 && textEl.scrollHeight > textEl.clientHeight + 1;
    const expandable = expanded || truncated;
    row.classList.toggle("is-expandable", expandable);
    btn.hidden = !expandable;
    btn.setAttribute("aria-expanded", expanded ? "true" : "false");
    const togTxt = expanded ? tx("common.collapse", "收起") : tx("common.expand", "展开");
    btn.setAttribute("aria-label", `${togTxt} #${id}`);
    const lbl = btn.querySelector(".inbox-toggle-lbl");
    if (lbl) lbl.textContent = togTxt;
    return expandable;
  }
  function syncInboxRows(rows) {
    if (!rows || !rows.length) return;
    // Two-phase read-then-write batching prevents O(N) forced synchronous layout thrashing.
    const measured = [];
    for (const row of rows) {
      const id = String(row.dataset?.inboxId || "");
      const textEl = row.querySelector(".inbox-text");
      const btn = row.querySelector(".inbox-toggle");
      if (!id || !textEl || !btn) continue;
      const expanded = inboxExpanded.has(id);
      const truncated = !expanded && textEl.clientHeight > 0 && textEl.scrollHeight > textEl.clientHeight + 1;
      measured.push({ row, id, btn, expanded, expandable: expanded || truncated });
    }
    for (const m of measured) {
      m.row.classList.toggle("is-expanded", m.expanded);
      m.row.classList.toggle("is-expandable", m.expandable);
      m.btn.hidden = !m.expandable;
      m.btn.setAttribute("aria-expanded", m.expanded ? "true" : "false");
      const togTxt = m.expanded ? tx("common.collapse", "收起") : tx("common.expand", "展开");
      m.btn.setAttribute("aria-label", `${togTxt} #${m.id}`);
      const lbl = m.btn.querySelector(".inbox-toggle-lbl");
      if (lbl) lbl.textContent = togTxt;
    }
  }
  function syncInboxOverflow(root = $("#auto-body")) {
    if (!root) return;
    syncInboxRows([...root.querySelectorAll(".inbox-row")]);
  }
  function cancelInboxOverflowSync() {
    if (inboxOverflowRAF && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(inboxOverflowRAF);
      inboxOverflowRAF = 0;
    }
  }
  function scheduleInboxOverflowSync(root = $("#auto-body")) {
    if (!root) return;
    cancelInboxOverflowSync();
    const run = () => {
      inboxOverflowRAF = 0;
      if (__S.view === "auto" && __S.autoTab === "inbox") syncInboxOverflow(root);
    };
    if (typeof requestAnimationFrame === "function") {
      inboxOverflowRAF = requestAnimationFrame(run);
    } else {
      run();
    }
  }
  function disconnectInboxObserver() {
    inboxObserverGen++;
    inboxLoadingMore = false;
    cancelInboxOverflowSync();
    if (inboxLoadMoreRAF && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(inboxLoadMoreRAF);
      inboxLoadMoreRAF = 0;
    }
    if (inboxObserver) {
      try { inboxObserver.disconnect(); } catch {}
      inboxObserver = null;
    }
    if (inboxScrollFallbackCleanup) {
      try { inboxScrollFallbackCleanup(); } catch {}
      inboxScrollFallbackCleanup = null;
    }
  }
  function loadMoreInboxRows(body = $("#auto-body")) {
    if (inboxLoadingMore) return false;
    if (!body || __S.view !== "auto" || __S.autoTab !== "inbox" || !autoCache.inbox) return false;
    const shown = filteredInboxTriggers(autoCache.inbox.triggers);
    const gen = inboxObserverGen;
    if (__S.inboxRenderLimit >= shown.length) {
      if (autoCache.inbox.nextBefore) {
        __S.inboxRenderLimit += INBOX_PAGE_SIZE;
        inboxLoadingMore = true;
        loadAuto().finally(() => {
          if (gen === inboxObserverGen) inboxLoadingMore = false;
        });
        return true;
      }
      disconnectInboxObserver();
      return false;
    }
    inboxLoadingMore = true;
    const foot = body.querySelector?.("#inbox-feed-foot");
    if (inboxObserver && foot && typeof inboxObserver.unobserve === "function") {
      try { inboxObserver.unobserve(foot); } catch {}
    }
    const commit = () => {
      inboxLoadMoreRAF = 0;
      if (gen !== inboxObserverGen || __S.view !== "auto" || __S.autoTab !== "inbox" || !autoCache.inbox) {
        inboxLoadingMore = false;
        return;
      }
      const curShown = filteredInboxTriggers(autoCache.inbox.triggers);
      const prevLimit = Math.min(__S.inboxRenderLimit, curShown.length);
      const nextLimit = Math.min(curShown.length, prevLimit + INBOX_PAGE_SIZE);
      if (nextLimit <= prevLimit) {
        inboxLoadingMore = false;
        disconnectInboxObserver();
        return;
      }
      __S.inboxRenderLimit = nextLimit;
      const batch = curShown.slice(prevLimit, nextLimit);
      const ul = body.querySelector?.("#inbox-list");
      if (ul && typeof ul.insertAdjacentHTML === "function" && batch.length) {
        const beforeCount = ul.children ? ul.children.length : 0;
        const fmtCtx = buildInboxThreadFormatCtx(autoCache.inbox.triggers, autoCache.inbox.threads);
        ul.insertAdjacentHTML("beforeend", batch.map((t) => inboxRowHTML(t, fmtCtx)).join(""));
        const added = ul.children ? [...ul.children].slice(beforeCount) : [];
        if (added.length) syncInboxRows(added);
        else syncInboxOverflow(body);
      } else {
        const prevTop = body.scrollTop;
        body.innerHTML = inboxHTML(autoCache.inbox.triggers, autoCache.inbox.threads);
        syncInboxOverflow(body);
        markProgrammaticScroll();
        body.scrollTop = prevTop;
      }
      body._inboxSig = computeInboxSig(autoCache.inbox.triggers, autoCache.inbox.threads);
      const curFoot = body.querySelector?.("#inbox-feed-foot");
      const hasMore = curShown.length > __S.inboxRenderLimit || !!autoCache.inbox.nextBefore;
      if (curFoot) {
        if (hasMore) {
          curFoot.setAttribute?.("data-inbox-sentinel", "more");
          curFoot.dataset.inboxSentinel = "more";
          curFoot.classList.remove("is-done");
          const st = curFoot.querySelector?.(".inbox-feed-status");
          if (st) st.textContent = tx("inbox.loadingMore", "正在加载更多…");
        } else {
          curFoot.removeAttribute?.("data-inbox-sentinel");
          delete curFoot.dataset.inboxSentinel;
          curFoot.classList.add("is-done");
          const st = curFoot.querySelector?.(".inbox-feed-status");
          if (st) st.textContent = tx("inbox.allShown", "已显示全部 {n} 条", { n: curShown.length });
        }
      }
      inboxLoadingMore = false;
      if (hasMore) {
        if (inboxObserver && curFoot && typeof inboxObserver.observe === "function") {
          try { inboxObserver.observe(curFoot); } catch {}
        } else {
          setupInboxInfiniteScroll(body);
        }
      } else {
        disconnectInboxObserver();
      }
    };
    if (typeof requestAnimationFrame === "function") {
      inboxLoadMoreRAF = requestAnimationFrame(commit);
    } else {
      commit();
    }
    return true;
  }
  function setupInboxInfiniteScroll(body = $("#auto-body")) {
    disconnectInboxObserver();
    if (!body || __S.view !== "auto" || __S.autoTab !== "inbox") return;
    const sentinel = body.querySelector?.('[data-inbox-sentinel="more"]');
    if (!sentinel) return;
    const gen = inboxObserverGen;
    if (typeof IntersectionObserver === "function") {
      inboxObserver = new IntersectionObserver((entries) => {
        if (gen !== inboxObserverGen) return;
        if (entries.some((e) => e.isIntersecting)) {
          loadMoreInboxRows(body);
        }
      }, {
        root: body,
        rootMargin: "0px 0px 240px 0px",
        threshold: 0,
      });
      inboxObserver.observe(sentinel);
    } else if (typeof body.addEventListener === "function") {
      const onScroll = () => {
        if (gen !== inboxObserverGen || inboxLoadingMore) return;
        if (body.scrollHeight - body.scrollTop - body.clientHeight <= 240) {
          loadMoreInboxRows(body);
        }
      };
      body.addEventListener("scroll", onScroll, { passive: true });
      inboxScrollFallbackCleanup = () => body.removeEventListener("scroll", onScroll);
      onScroll();
    }
  }
  function selectInboxThread(nextThread) {
    __S.inboxLoadSeq++;
    __S.inboxThread = String(nextThread || "");
    __S.inboxRenderLimit = INBOX_PAGE_SIZE;
    if (__S.inboxThread) __S.inboxRoutesOpen = false;
    const body = $("#auto-body");
    if (!body) return;
    disconnectInboxObserver();
    body._inboxRendered = false;
    if (autoCache.inbox) {
      if (body.scrollTop) {
        markProgrammaticScroll();
        body.scrollTop = 0;
      }
      body._inboxSig = computeInboxSig(autoCache.inbox.triggers, autoCache.inbox.threads);
      body._inboxRendered = true;
      body._renderedTab = "inbox";
      body._tabRendered = true;
      body.innerHTML = inboxHTML(autoCache.inbox.triggers, autoCache.inbox.threads);
      scheduleInboxOverflowSync(body);
      setupInboxInfiniteScroll(body);
    } else {
      loadAuto();
    }
  }
  function toggleInboxRow(row, id, { animate = true } = {}) {
    const key = String(id ?? row?.dataset?.inboxId ?? "");
    if (!row || !key) return false;
    const textEl = row.querySelector(".inbox-text");
    const wasExpanded = inboxExpanded.has(key);
    if (textEl?._inboxAnim) {
      try { textEl._inboxAnim.cancel(); } catch {}
      textEl._inboxAnim = null;
      textEl.style.overflow = "";
    }
    row.classList.remove("is-collapsing");
    const reduceMotion = typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;
    const canAnim = animate && !reduceMotion && textEl && typeof textEl.animate === "function";
    const startH = canAnim ? textEl.getBoundingClientRect().height : 0;
    if (wasExpanded) {
      inboxExpanded.delete(key);
    } else {
      inboxExpanded.add(key);
      if (inboxExpanded.size > 200) inboxExpanded.delete(inboxExpanded.values().next().value);
    }
    syncInboxRow(row);
    if (canAnim && startH > 0) {
      const endH = textEl.getBoundingClientRect().height;
      if (Math.abs(endH - startH) > 1) {
        if (wasExpanded) row.classList.add("is-collapsing");
        else textEl.style.overflow = "hidden";
        const anim = textEl.animate(
          [{ height: startH + "px" }, { height: endH + "px" }],
          { duration: wasExpanded ? 160 : 190, easing: "cubic-bezier(.22, 1, .36, 1)" },
        );
        textEl._inboxAnim = anim;
        const done = () => {
          if (textEl._inboxAnim !== anim) return;
          textEl._inboxAnim = null;
          textEl.style.overflow = "";
          row.classList.remove("is-collapsing");
        };
        anim.finished.then(done, done);
      }
    }
    return !wasExpanded;
  }
  function refreshInboxIfStale() {
    const body = $("#auto-body");
    if (!body || __S.view !== "auto" || __S.autoTab !== "inbox" || !autoCache.inbox) return;
    if (__S.pickOpen && body.contains(__S.pickOpen)) return;
    const { triggers, threads } = autoCache.inbox;
    const sig = computeInboxSig(triggers, threads);
    if (sig === body._inboxSig && body._inboxRendered && body._renderedTab === "inbox") return;
    if (hasSelectionInside(body)) return;
    const anchor = body._inboxRendered ? captureInboxScrollAnchor(body) : null;
    disconnectInboxObserver();
    applyAutoBodyMode(body, "inbox");
    body._inboxSig = sig;
    body._inboxRendered = true;
    body._renderedTab = "inbox";
    body._tabRendered = true;
    body.innerHTML = inboxHTML(triggers, threads);
    scheduleInboxOverflowSync(body);
    restoreInboxScrollAnchor(body, anchor);
    setupInboxInfiniteScroll(body);
  }
  if (typeof ResizeObserver === "function" && $("#auto-body")) {
    let lastAutoW = 0, autoResizeRAF = 0;
    new ResizeObserver(() => {
      const body = $("#auto-body");
      if (!body || __S.view !== "auto" || __S.autoTab !== "inbox") return;
      const w = Math.round(body.clientWidth);
      if (w <= 0 || w === lastAutoW) return;
      lastAutoW = w;
      if (autoResizeRAF) return;
      autoResizeRAF = requestAnimationFrame(() => {
        autoResizeRAF = 0;
        if (__S.view === "auto" && __S.autoTab === "inbox") syncInboxOverflow(body);
      });
    }).observe($("#auto-body"));
  }

  // ───────────────────────────── timers: picked, not typed
  const WEEK_META = [["mon", "timer.dayMon", "一"], ["tue", "timer.dayTue", "二"], ["wed", "timer.dayWed", "三"], ["thu", "timer.dayThu", "四"], ["fri", "timer.dayFri", "五"], ["sat", "timer.daySat", "六"], ["sun", "timer.daySun", "日"]];
  function describeSpec(spec) {
    const f = (spec || "").trim().split(/\s+/);
    const dur = (s) => {
      const m = /^(\d+(?:\.\d+)?)([mhs])$/.exec(s || "");
      if (!m) return s || "";
      const n = +m[1];
      if (m[2] === "h" && n >= 24 && n % 24 === 0) return tx("timer.durDays", "{n} 天", { n: n / 24 });
      if (m[2] === "m" && n >= 60 && n % 60 === 0) return tx("timer.durHours", "{n} 小时", { n: n / 60 });
      const unit = m[2] === "m" ? tx("timer.unitMin", "分钟") : m[2] === "h" ? tx("timer.unitHour", "小时") : tx("timer.unitSec", "秒");
      return tx("timer.durUnit", "{n} {unit}", { n, unit });
    };
    switch (f[0]) {
      case "daily": return tx("timer.specDaily", "每天 {clock}", { clock: f[1] || "" });
      case "weekdays": return tx("timer.specWeekdays", "工作日 {clock}", { clock: f[1] || "" });
      case "weekly": {
        const days = (f[1] || "").split(",").map((d) => {
          const hit = WEEK_META.find((w) => w[0] === d);
          return hit ? tx(hit[1], hit[2]) : d;
        }).join(tx("timer.specWeeklySep", "、"));
        return tx("timer.specWeekly", "每周{days} {clock}", { days, clock: f[2] || "" });
      }
      case "every": return tx("timer.specEvery", "每隔 {dur}", { dur: dur(f[1]) });
      case "in": return tx("timer.specIn", "{dur}后（一次）", { dur: dur(f[1]) });
      case "at": return tx("timer.specAt", "{date} {time}（一次）", { date: f[1] || "", time: f[2] || "" });
      default: return spec;
    }
  }
  const localStamp = (d) => `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}T${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
  // The spec the timer form describes, or an error to show.
  function timerSpec(f) {
    const mode = f.dataset.mode, clock = f.clock.value;
    if (["daily", "weekdays", "weekly"].includes(mode) && !/^\d\d:\d\d$/.test(clock)) return { err: tx("timer.errClock", "选一个时间") };
    if (mode === "daily") return { spec: `daily ${clock}` };
    if (mode === "weekdays") return { spec: `weekdays ${clock}` };
    if (mode === "weekly") {
      const days = [...f.querySelectorAll(".tm-days button.on")].map((b) => b.dataset.day);
      return days.length ? { spec: `weekly ${days.join(",")} ${clock}` } : { err: tx("timer.errDays", "选至少一天") };
    }
    if (mode === "every") {
      const n = Math.floor(+f.every_n.value);
      if (!(n >= 1)) return { err: tx("timer.errEvery", "间隔至少 1") };
      const u = f.every_u.value;
      return { spec: u === "d" ? `every ${n * 24}h` : `every ${n}${u}` };
    }
    const at = f.at.value;
    if (!at) return { err: tx("timer.errAt", "选一个日期和时间") };
      if (new Date(at) <= new Date()) return { err: tx("timer.errPast", "这个时间已经过去了") };
    return { spec: `at ${at.replace("T", " ")}` };
  }
  function syncTimerForm(f) {
    const mode = f.dataset.mode;
    f.querySelectorAll(".tm-mode button").forEach((b) => b.classList.toggle("on", b.dataset.mode === mode));
    f.querySelectorAll("[data-show]").forEach((el) => { el.hidden = !el.dataset.show.split(" ").includes(mode); });
    const r = timerSpec(f), target = f.target.selectedOptions[0]?.textContent || "Collie";
    const sum = f.querySelector(".tm-sum");
    sum.textContent = r.err ? r.err : tx("timer.sumTo", "{spec} · 交给 {target}", { spec: describeSpec(r.spec), target: target.replace(/（.*）/, "") });
    sum.classList.toggle("err", !!r.err);
  }

  async function closeTimerModal(reason = "cancel") {
    if (!timerModal?.open || timerModal.hasAttribute("data-closing")) return;
    if (__S.pickOpen && timerModal.contains(__S.pickOpen)) closePick();
    if (!supportsTopLayerExit()) {
      timerModal.setAttribute("data-closing", "");
      const anims = timerModal.getAnimations({ subtree: true });
      if (anims.length) {
        await Promise.race([
          Promise.allSettled(anims.map((a) => a.finished)),
          new Promise((r) => setTimeout(r, 240)),
        ]);
      }
      if (!timerModal.hasAttribute("data-closing")) return;
      timerModal.removeAttribute("data-closing");
    }
    if (timerModal.open) timerModal.close(reason);
  }
  function openTimerModal() {
    if (!timerModal || !timerForm) return;
    const soon = new Date(Date.now() + 60 * 60 * 1000); soon.setMinutes(0, 0, 0);
    timerForm.reset();
    timerForm.dataset.mode = "weekdays";
    timerForm.clock.value = "09:00";
    timerForm.every_n.value = "2";
    timerForm.every_u.value = "h";
    timerForm.at.value = localStamp(soon);
    timerForm.text.value = "";
    timerForm.querySelectorAll(".tm-days button").forEach((b, i) => b.classList.toggle("on", i === 0));
    const liveWorkers = (__S.sup.workers || []).filter((w) => !w.ended);
    timerForm.target.innerHTML = `<option value="" data-sub="${esc(tx("timer.targetCollieSub", "由它决定怎么处理"))}">Collie</option>`
      + liveWorkers.map((w) => {
        const lbl = workerLabelOf(w);
        const text = lbl && lbl !== w.name ? `${lbl} (${w.name})` : w.name;
        return `<option value="${esc(w.name)}" data-sub="${esc(KIND_LABEL[w.kind] || w.kind)}">${esc(text)}</option>`;
      }).join("");
    timerForm.target.value = "";
    syncPick(timerForm.every_u);
    syncPick(timerForm.target);
    syncTimerForm(timerForm);
    timerModal.removeAttribute("data-closing");
    if (!timerModal.open) timerModal.showModal();
    const tmBody = timerModal.querySelector(".tm-sheet-body");
    if (tmBody) tmBody.scrollTop = 0;
  }
  if (timerModal && timerForm) {
    $("#tm-modal-close")?.addEventListener("click", () => closeTimerModal("cancel"));
    $("#tm-modal-cancel")?.addEventListener("click", () => closeTimerModal("cancel"));
    bindDrawerSheetDrag(
      timerModal,
      null,
      [timerModal.querySelector(".tm-sheet-head")],
      () => !!timerModal.open && !timerModal.hasAttribute("data-closing") && !__S.pickOpen && !__S.dirCtx,
      () => closeTimerModal("cancel"),
      {
        scrollAreas: [timerModal.querySelector(".tm-sheet-body")],
        isDialog: true,
        handleClickCloses: false,
        slideOutOnDismiss: true,
        fadeRatio: 0.65,
        fadeMin: 200,
      },
    );
    if (!("closedBy" in HTMLDialogElement.prototype)) {
      let pressedOutside = false;
      const outside = (ev) => {
        const r = timerModal.getBoundingClientRect();
        return ev.clientX < r.left || ev.clientX > r.right || ev.clientY < r.top || ev.clientY > r.bottom;
      };
      timerModal.addEventListener("pointerdown", (ev) => { pressedOutside = !__S.pickOpen && !__S.dirCtx && ev.target === timerModal && outside(ev); });
      timerModal.addEventListener("pointerup", (ev) => { if (pressedOutside && !__S.pickOpen && !__S.dirCtx && outside(ev)) closeTimerModal("cancel"); pressedOutside = false; });
    }
    timerModal.addEventListener("cancel", (ev) => {
      if (__S.dirCtx && timerModal.contains(__S.dirCtx.input)) {
        ev.preventDefault();
        closeDirPick(!narrow());
        return;
      }
      if (__S.pickOpen && timerModal.contains(__S.pickOpen)) {
        ev.preventDefault();
        closePick(true);
        return;
      }
      if (!supportsTopLayerExit()) {
        ev.preventDefault();
        closeTimerModal("cancel");
      }
    });
    timerModal.addEventListener("close", () => {
      if (__S.pickOpen && timerModal.contains(__S.pickOpen)) closePick();
      if (__S.dirCtx && timerModal.contains(__S.dirCtx.input)) closeDirPick(false);
      timerModal.returnValue = "";
      timerModal.removeAttribute("data-closing");
    });
    // Timer form: mode, days and quick times are buttons; everything re-describes the spec.
    timerForm.addEventListener("click", (e) => {
      const b = e.target.closest("button[type=button]");
      if (!b || b.id === "tm-modal-close" || b.id === "tm-modal-cancel") return;
      if (b.dataset.mode) timerForm.dataset.mode = b.dataset.mode;
      if (b.dataset.day) b.classList.toggle("on");
      if (b.dataset.at) {
        let d = new Date();
        if (b.dataset.at === "am") { d.setDate(d.getDate() + 1); d.setHours(9, 0, 0, 0); }
        else d = new Date(d.getTime() + +b.dataset.at * 60000);
        timerForm.at.value = localStamp(d);
      }
      syncTimerForm(timerForm);
    });
    timerForm.addEventListener("input", () => syncTimerForm(timerForm));
    timerForm.addEventListener("change", () => syncTimerForm(timerForm));
    timerForm.addEventListener("submit", async (e) => {
      e.preventDefault();
      const r = timerSpec(timerForm);
      if (r.err) { toast(r.err, "attn"); return; }
      const text = timerForm.text.value.trim();
      if (!text) { timerForm.text.focus(); return; }
      const btn = $("#tm-modal-submit");
      if (btn) btn.disabled = true;
      try {
        await api("/api/super/timers", { body: { spec: r.spec, text, target: timerForm.target.value, owner: "you" } });
        toast(tx("timer.addedToast", "已添加：{spec}", { spec: describeSpec(r.spec) }));
        await closeTimerModal("ok");
        loadAuto();
      } catch (err) {
        toast(err.message, "attn");
      } finally {
        if (btn) btn.disabled = false;
      }
    });
  }

  const TIMERS_ENDED_PAGE = 40;
  let timersEndedLoading = false;
  let activeRenderRoutineRuns = null;
  const TIMER_RUN_STATUS_ZH = {
    running: "运行中",
    replied: "已汇报",
    dispatched: "已派单",
    silent: "静默",
    skipped: "跳过",
    failed: "失败",
  };
  function timerRunStatusLabel(st) {
    const k = String(st || "").trim().toLowerCase();
    return Object.prototype.hasOwnProperty.call(TIMER_RUN_STATUS_ZH, k)
      ? tx("timer.runSt." + k, TIMER_RUN_STATUS_ZH[k])
      : (k || tx("timer.runSt.silent", "静默"));
  }
  function formatTimerRunClock(iso) {
    const d = iso ? new Date(iso) : null;
    if (!d || isNaN(d.getTime())) return "";
    const hm = `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
    const now = new Date();
    const sameDay = d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate();
    return sameDay ? hm : `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${hm}`;
  }
  function renderTimerRunsHTML(runs, key) {
    if (!Array.isArray(runs) || runs.length === 0) return "";
    const shown = runs.slice(0, 10);
    const latest = shown[0] || {};
    const latestSt = String(latest.status || "silent").trim().toLowerCase();
    const latestTime = formatTimerRunClock(latest.fired_at || latest.ended_at);
    const latestStLbl = timerRunStatusLabel(latestSt);
    const lastLabel = latestTime
      ? tx("timer.runLast", "上次 {time} · {status}", { time: latestTime, status: latestStLbl })
      : latestStLbl;
    const isOpen = !!key && timerRunsOpen.has(key);
    const itemsHTML = shown.map((run) => {
      const st = String(run?.status || "silent").trim().toLowerCase();
      const stLbl = timerRunStatusLabel(st);
      const tm = formatTimerRunClock(run?.fired_at || run?.ended_at);
      const entryId = String(run?.entry_id || "").trim();
      const worker = String(run?.worker || "").trim();
      const sumRaw = String(run?.summary || "").replace(/\s+/g, " ").trim();
      const sumText = sumRaw || (st === "dispatched" && worker ? worker : "");
      let linkHTML = "";
      if (entryId) {
        linkHTML = `<button type="button" class="tm-run-link" data-tm-jump-entry="${esc(entryId)}">${esc(tx("timer.runViewReply", "查看回复 ›"))}</button>`;
      } else if (worker && st !== "silent" && st !== "skipped" && st !== "failed") {
        linkHTML = `<button type="button" class="tm-run-link" data-tm-open-worker="${esc(worker)}">${esc(tx("timer.runViewWorker", "看任务 ›"))}</button>`;
      }
      return `<li class="tm-run-item">
        <span class="tm-run-dot is-${esc(st)}" aria-hidden="true"></span>
        <time class="tm-run-time"${run?.fired_at ? ` datetime="${esc(run.fired_at)}"` : ""}>${esc(tm)}</time>
        <span class="tm-run-st is-${esc(st)}">${esc(stLbl)}</span>${sumText ? `
        <span class="tm-run-sum" title="${esc(sumText)}">${esc(sumText)}</span>` : ""}${linkHTML ? `
        ${linkHTML}` : ""}
      </li>`;
    }).join("");
    return `<details class="tm-runs" data-tm-runs-key="${esc(key)}"${isOpen ? " open" : ""}>
      <summary class="tm-runs-sum">
        <span class="tm-run-dot is-${esc(latestSt)}" aria-hidden="true"></span>
        <span class="tm-runs-last">${esc(lastLabel)}</span>
        <span class="tm-runs-recent">${esc(tx("timer.runsRecent", "近 {n} 次", { n: shown.length }))}<span class="tm-runs-chev" aria-hidden="true"></span></span>
      </summary>
      <ul class="tm-runs-list">${itemsHTML}</ul>
    </details>`;
  }
  function openEntryFromAnywhere(entryId) {
    const eid = String(entryId || "").trim();
    if (!eid) return;
    if (__S.view === "collie") {
      jumpToEntry(eid);
      return;
    }
    __S.pendingJumpEntry = eid;
    if (location.hash === "#/collie") {
      route();
    } else {
      location.hash = "#/collie";
      if (__S.view !== "collie") route();
    }
  }
  function renderTimerRowHTML(t) {
    const meta = [
      t.enabled ? tx("timer.nextRun", "下次 {time}", { time: when(t.next_run) }) : t.last_run ? tx("timer.lastRun", "上次 {time}", { time: when(t.last_run) }) : tx("st.ended", "已结束"),
      t.owner ? (t.owner === "you" ? tx("timer.ownerYou", "你设的") : tx("timer.ownerOther", "{owner} 设的", { owner: t.owner })) : "",
    ].filter(Boolean);
    const runsHTML = renderTimerRunsHTML(t.runs, "timer:" + t.id);
    return `<li class="tm-row${t.enabled ? "" : " is-ended"}" data-timer-id="${esc(t.id)}">
      <div class="tm-row-head">
        <span class="sdot ${t.enabled ? "connected" : "disabled"}" aria-hidden="true"></span>
        <b class="tm-spec" title="${esc(t.spec)}">${esc(describeSpec(t.spec))}</b>
        <span class="tm-target-tag">→ ${esc(t.target || "Collie")}</span>
        <button type="button" class="icon-btn tm-del" data-del-timer="${esc(t.id)}" title="${esc(tx("timer.deleteTitle", "删除定时"))}" aria-label="${esc(tx("timer.deleteTitle", "删除定时"))}">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 7h16M10 11v6M14 11v6M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12M9 7V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v3"/></svg>
        </button>
      </div>
      <div class="tm-row-meta">${meta.map((m) => `<span>${esc(m)}</span>`).join('<span class="tm-sep" aria-hidden="true">·</span>')}</div>
      <div class="tm-row-text">${esc(t.text)}</div>${runsHTML ? `\n      ${runsHTML}` : ""}
    </li>`;
  }
  function timersHTML(ts = [], opts = {}) {
    const idN = (id) => +(/\d+$/.exec(id || "")?.[0] || 0);
    const ms = (s) => { const n = s ? Date.parse(s) : NaN; return n > 0 ? n : NaN; };
    const endMs = (t) => { const l = ms(t.last_run); return isNaN(l) ? ms(t.next_run) : l; };
    const active = ts.filter((t) => t.enabled).sort((a, b) => {
      const ta = ms(a.next_run), tb = ms(b.next_run);
      if (isNaN(ta) !== isNaN(tb)) return isNaN(ta) ? 1 : -1;
      return (ta - tb) || (idN(a.id) - idN(b.id));
    });
    const inlineEnded = ts.filter((t) => !t.enabled).sort((a, b) => {
      const ta = endMs(a), tb = endMs(b);
      if (isNaN(ta) !== isNaN(tb)) return isNaN(ta) ? 1 : -1;
      return (tb - ta) || (idN(b.id) - idN(a.id));
    });
    const endedList = opts.endedLoaded && Array.isArray(opts.endedList) ? opts.endedList : inlineEnded;
    const endedTotal = typeof opts.endedCount === "number" ? Math.max(opts.endedCount, endedList.length) : endedList.length;
    const endedLazy = endedTotal > 0 && endedList.length === 0;
    const endedHasMore = opts.endedHasMore || endedTotal > endedList.length;
    const hasCustomTimers = active.length > 0;
    const recOpen = typeof opts.recommendedOpen === "boolean" ? opts.recommendedOpen : __S.recommendedFoldOpen;
    const prevRenderRoutineRuns = activeRenderRoutineRuns;
    activeRenderRoutineRuns = (opts.routineRuns && typeof opts.routineRuns === "object")
      ? opts.routineRuns
      : (opts.routine_runs && typeof opts.routine_runs === "object" ? opts.routine_runs : null);
    let recSection = "";
    try {
      recSection = recommendedRoutinesHTML(opts.routines, { collapsible: hasCustomTimers, open: recOpen });
    } finally {
      activeRenderRoutineRuns = prevRenderRoutineRuns;
    }
    const customSection = `<h4 class="tm-custom-title">${esc(tx("auto.timersCustomTitle", "自定义定时"))}</h4>
      <div class="tm-bar">
        <span class="tm-bar-stat">${esc(active.length ? tx("timer.activeStat", "启用中 · {n}", { n: active.length }) : tx("timer.barTitle", "定时任务"))}</span>
        <button type="button" class="btn primary small tm-new-btn" id="tm-open-btn" data-act="timer-open">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg>
          <span>${esc(tx("timer.modalTitle", "新建定时"))}</span>
        </button>
      </div>
      <div class="card"><ul class="rows">${active.length ? active.map(renderTimerRowHTML).join("") : `<li class="empty-row">${esc(endedTotal ? tx("timer.emptyActiveOnly", "没有启用中的定时") : tx("timer.emptyAll", "还没有定时，点右上角新建"))}</li>`}</ul></div>`;
    const endedSection = endedTotal ? `<details class="mem-done" data-ended-timers${endedLazy ? ' data-ended-lazy="1"' : ""}><summary class="mem-h">${esc(tx("mem.doneTitle", "已结束"))}<span class="muted">${esc(tx("timer.endedCount", "{n} 个", { n: endedTotal }))}</span></summary>
      <div class="card"><ul class="rows tm-ended-list">${endedLazy ? `<li class="empty-row mem-lazy-hint">${esc(tx("timer.endedLazyHint", "展开后加载已结束定时…"))}</li>` : endedList.map(renderTimerRowHTML).join("")}</ul></div>${!endedLazy && endedHasMore ? `<div class="mem-more-row"><button type="button" class="btn small mem-more-btn" data-act="timers-ended-more">${esc(tx("timer.endedLoadMore", "加载更多（已显示 {shown} / {total} 个）", { shown: endedList.length, total: endedTotal }))}</button></div>` : ""}</details>` : "";
    return hasCustomTimers
      ? `${customSection}\n      ${recSection}\n      ${endedSection}`
      : `${recSection}\n      ${customSection}\n      ${endedSection}`;
  }
  async function loadMoreEndedTimers(detailsEl, { reset = false } = {}) {
    if (timersEndedLoading || !autoCache.timers) return;
    timersEndedLoading = true;
    const ul = detailsEl?.querySelector?.(".tm-ended-list");
    const moreBtn = detailsEl?.querySelector?.('[data-act="timers-ended-more"]');
    if (moreBtn) { moreBtn.disabled = true; moreBtn.textContent = tx("common.loading", "加载中…"); }
    else if (reset && ul) { ul.innerHTML = `<li class="empty-row mem-lazy-hint">${esc(tx("common.loading", "加载中…"))}</li>`; }
    const c = autoCache.timers;
    const offset = reset ? 0 : (c.endedList || []).length;
    try {
      const res = await api(`/api/super/timers?ended_only=1&ended_offset=${offset}&ended_limit=${TIMERS_ENDED_PAGE}`);
      const batch = Array.isArray(res?.ended) ? res.ended : [];
      if (reset) {
        c.endedList = batch;
      } else {
        const seen = new Set((c.endedList || []).map((x) => x.id));
        c.endedList = [...(c.endedList || [])];
        for (const it of batch) {
          if (!seen.has(it.id)) { seen.add(it.id); c.endedList.push(it); }
        }
      }
      c.endedCount = Math.max(Number(res?.ended_count) || 0, c.endedList.length);
      c.endedHasMore = !!res?.ended_has_more;
      c.endedLoaded = true;
      if (detailsEl?.isConnected && ul && __S.view === "auto" && __S.autoTab === "timers") {
        detailsEl.removeAttribute("data-ended-lazy");
        ul.innerHTML = c.endedList.map(renderTimerRowHTML).join("") || `<li class="empty-row">${esc(tx("common.empty", "空"))}</li>`;
        gmIn(ul, "is-gm-swap");
        const oldMore = detailsEl.querySelector(".mem-more-row");
        if (oldMore) oldMore.remove();
        if (c.endedHasMore && c.endedCount > c.endedList.length) {
          detailsEl.insertAdjacentHTML("beforeend", `<div class="mem-more-row"><button type="button" class="btn small mem-more-btn" data-act="timers-ended-more">${esc(tx("timer.endedLoadMore", "加载更多（已显示 {shown} / {total} 个）", { shown: c.endedList.length, total: c.endedCount }))}</button></div>`);
        }
        $("#auto-body")._timersSig = computeTimersSig(c);
      }
    } catch (err) {
      if (ul && reset && !(c.endedList || []).length) {
        ul.innerHTML = `<li class="empty-row mem-lazy-hint">${esc(err.message || tx("common.loadFailed", "加载失败"))}</li>`;
      } else {
        toast(err.message || tx("timer.loadFailed", "加载定时失败"), "attn");
      }
    } finally {
      timersEndedLoading = false;
      const btn = detailsEl?.querySelector?.('[data-act="timers-ended-more"]');
      if (btn && autoCache.timers) {
        btn.disabled = false;
        btn.textContent = tx("timer.endedLoadMore", "加载更多（已显示 {shown} / {total} 个）", { shown: (autoCache.timers.endedList || []).length, total: autoCache.timers.endedCount || 0 });
      }
    }
  }

  const RECOMMENDED_ROUTINE_NAMES = new Set([
    "morning_brief_enabled", "morning_brief_at",
    "weekly_review_enabled", "weekly_review_day", "weekly_review_at",
    "stale_follow_enabled", "stale_follow_at",
    "proactive_checkin_enabled", "proactive_checkin_interval",
    "proactive_checkin_start", "proactive_checkin_end", "proactive_checkin_prompt",
  ]);
  const PROACTIVE_INTERVAL_HOURS = [1, 2, 3, 4, 6];
  const RECOMMENDED_TIME_FALLBACK = {
    morning_brief_at: "09:00",
    weekly_review_at: "09:00",
    stale_follow_at: "17:30",
    proactive_checkin_start: "09:00",
    proactive_checkin_end: "22:00",
  };
  let proactiveExtraOpen = false;    // remembers user's session expand choice for proactive window/prompt
  let recommendedDraft = {};        // pending writes keyed by routine
  let recommendedSaveTimer = null;
  let recommendedStateTimer = null;
  let recommendedSaving = false;
  let recommendedQueued = false;

  function recommendedEnabledCount(routines) {
    const r = recommendedRoutinesFrom(routines);
    return (r.morning_brief.enabled ? 1 : 0)
      + (r.weekly_review.enabled ? 1 : 0)
      + (r.stale_follow.enabled ? 1 : 0)
      + (r.proactive_checkin.enabled ? 1 : 0);
  }
  function proactiveCustomizeSummaryText(pc) {
    const start = pc?.start_at || RECOMMENDED_ROUTINE_DEFAULTS.proactive_checkin.start_at;
    const end = pc?.end_at || RECOMMENDED_ROUTINE_DEFAULTS.proactive_checkin.end_at;
    const hasPrompt = String(pc?.prompt || "").trim().length > 0;
    return hasPrompt
      ? tx("set.proactiveCustomizeActive", "时段 {start}–{end} · 已自定义文案", { start, end })
      : tx("set.proactiveCustomize", "时段 {start}–{end} · 自定义时段与文案", { start, end });
  }
  function syncProactiveMeta(root, serverCfg = null) {
    if (!root) return;
    const startEl = root.querySelector?.('[name="proactive_checkin_start"]');
    const endEl = root.querySelector?.('[name="proactive_checkin_end"]');
    const promptEl = root.querySelector?.('[name="proactive_checkin_prompt"]');
    if (serverCfg) {
      if (startEl && document.activeElement !== startEl && serverCfg.start_at) startEl.value = serverCfg.start_at;
      if (endEl && document.activeElement !== endEl && serverCfg.end_at) endEl.value = serverCfg.end_at;
    }
    const metaEl = root.querySelector?.("#routine-proactive-meta");
    if (!metaEl) return;
    const pc = {
      start_at: startEl?.value || serverCfg?.start_at || RECOMMENDED_ROUTINE_DEFAULTS.proactive_checkin.start_at,
      end_at: endEl?.value || serverCfg?.end_at || RECOMMENDED_ROUTINE_DEFAULTS.proactive_checkin.end_at,
      prompt: promptEl ? promptEl.value : (serverCfg?.prompt || ""),
    };
    metaEl.textContent = proactiveCustomizeSummaryText(pc);
  }
  function recommendedMetaText(onCount) {
    return onCount > 0
      ? tx("auto.timersRecOnCount", "已开 {on}/{total}", { on: onCount, total: RECOMMENDED_ROUTINE_TOTAL })
      : tx("auto.timersRecPresets", "{n} 个预设", { n: RECOMMENDED_ROUTINE_TOTAL });
  }
  function syncRecommendedSummaryMeta(root) {
    const metaEl = root?.querySelector?.("#tm-rec-meta");
    if (!metaEl) return;
    const onCount = recommendedEnabledCount(recommendedReadDraft(root));
    metaEl.textContent = recommendedMetaText(onCount);
    metaEl.classList.toggle("is-active", onCount > 0);
  }
  function recommendedReadDraft(root) {
    const val = (name) => root?.querySelector?.(`[name="${name}"]`)?.value ?? "";
    const checked = (name) => !!root?.querySelector?.(`[name="${name}"]`)?.checked;
    const promptVal = String(val("proactive_checkin_prompt") || "").trim();
    const pc = {
      enabled: checked("proactive_checkin_enabled"),
      start_at: val("proactive_checkin_start") || RECOMMENDED_ROUTINE_DEFAULTS.proactive_checkin.start_at,
      end_at: val("proactive_checkin_end") || RECOMMENDED_ROUTINE_DEFAULTS.proactive_checkin.end_at,
      interval_hours: normalizeProactiveIntervalJS(val("proactive_checkin_interval")),
    };
    if (promptVal) pc.prompt = promptVal;
    return {
      morning_brief: { enabled: checked("morning_brief_enabled"), at: val("morning_brief_at") || RECOMMENDED_ROUTINE_DEFAULTS.morning_brief.at },
      weekly_review: {
        enabled: checked("weekly_review_enabled"),
        day: val("weekly_review_day") || RECOMMENDED_ROUTINE_DEFAULTS.weekly_review.day,
        at: val("weekly_review_at") || RECOMMENDED_ROUTINE_DEFAULTS.weekly_review.at,
      },
      stale_follow: { enabled: checked("stale_follow_enabled"), at: val("stale_follow_at") || RECOMMENDED_ROUTINE_DEFAULTS.stale_follow.at },
      proactive_checkin: pc,
    };
  }
  function recommendedSetState(mode, text) {
    const el = document.getElementById("tm-rec-state");
    if (!el) return;
    clearTimeout(recommendedStateTimer);
    if (!mode) {
      el.className = "tm-rec-state";
      el.textContent = "";
      el.hidden = true;
      return;
    }
    el.className = "tm-rec-state " + mode;
    el.textContent = text;
    el.hidden = false;
    if (mode === "saved") {
      recommendedStateTimer = setTimeout(() => {
        if (el.classList.contains("saved")) {
          el.className = "tm-rec-state";
          el.textContent = "";
          el.hidden = true;
        }
      }, 1800);
    }
  }
  function scheduleRecommendedSave(root, name, delayMs = 350) {
    const routine = name.slice(0, name.lastIndexOf("_"));
    recommendedDraft[routine] = recommendedReadDraft(root)[routine];
    clearTimeout(recommendedSaveTimer);
    recommendedSaveTimer = setTimeout(flushRecommendedRoutines, delayMs);
  }
  async function flushRecommendedRoutines() {
    clearTimeout(recommendedSaveTimer);
    if (!Object.keys(recommendedDraft).length) return;
    if (recommendedSaving) { recommendedQueued = true; return; }
    const patch = recommendedDraft;
    recommendedDraft = {};
    recommendedSaving = true;
    recommendedSetState("saving", tx("common.saving", "保存中…"));
    try {
      const res = await patchHubSettings(patch);
      if (res?.settings) {
        __S.recommendedBase = { ...res.settings };
        cacheSettingsData(res, true);
        if (autoCache.timers) autoCache.timers.routines = recommendedRoutinesFrom(res.settings);
        const recRoot = document.getElementById("tm-recommended");
        syncRecommendedSummaryMeta(recRoot);
        const savedProactive = patch.proactive_checkin && !recommendedDraft.proactive_checkin ? res.settings.proactive_checkin : null;
        syncProactiveMeta(recRoot, savedProactive);
      }
      recommendedSetState("saved", tx("common.savedCheck", "✓ 已保存"));
    } catch (err) {
      recommendedDraft = { ...patch, ...recommendedDraft };
      recommendedSetState("error", tx("set.saveErr", "保存失败：{msg}", { msg: err.message }));
      toast(err.message, "attn");
    } finally {
      recommendedSaving = false;
      if (recommendedQueued) {
        recommendedQueued = false;
        flushRecommendedRoutines();
      }
    }
  }
  function recommendedRoutinesHTML(routines, opts = {}) {
    const r = recommendedRoutinesFrom(routines);
    const mb = r.morning_brief, wr = r.weekly_review, sf = r.stale_follow, pc = r.proactive_checkin;
    const dayOpts = ROUTINE_DAYS.map(([k, dk, l]) => `<option value="${k}"${wr.day === k ? " selected" : ""}>${esc(tx(dk, l))}</option>`).join("");
    const intervalChoices = PROACTIVE_INTERVAL_HOURS.includes(pc.interval_hours)
      ? PROACTIVE_INTERVAL_HOURS
      : [...PROACTIVE_INTERVAL_HOURS, pc.interval_hours].sort((a, b) => a - b);
    const intervalOpts = intervalChoices.map((h) => `<option value="${h}"${pc.interval_hours === h ? " selected" : ""}>${esc(tx("set.proactiveEveryHours", "每 {n} 小时", { n: h }))}</option>`).join("");
    const routineRunsMap = (opts.routineRuns && typeof opts.routineRuns === "object")
      ? opts.routineRuns
      : (opts.routine_runs && typeof opts.routine_runs === "object" ? opts.routine_runs : activeRenderRoutineRuns);
    const mbRuns = renderTimerRunsHTML(routineRunsMap?.morning_brief, "routine:morning_brief");
    const wrRuns = renderTimerRunsHTML(routineRunsMap?.weekly_review, "routine:weekly_review");
    const sfRuns = renderTimerRunsHTML(routineRunsMap?.stale_follow, "routine:stale_follow");
    const pcRuns = renderTimerRunsHTML(routineRunsMap?.proactive_checkin, "routine:proactive_checkin");
    const rowsHTML = `<div class="set-routines" aria-label="${esc(tx("set.routinesAria", "官方定时"))}">
        <div class="set-routine-row${mb.enabled ? " is-on" : ""}${mbRuns ? " has-runs" : ""}">
          <div class="set-routine-copy">
            <label class="set-routine-title" for="routine-morning-enabled">${esc(tx("set.morningTitle", "每日晨报"))}</label>
            <small id="routine-morning-desc">${esc(tx("set.morningDesc", "大主线进度 + 近 24h 完工、在跑、待拍板与今日节点，无事零打扰"))}</small>
          </div>
          <div class="set-routine-ctls">
            <input type="time" class="set-routine-time" name="morning_brief_at" value="${esc(mb.at)}" aria-label="${esc(tx("set.morningTimeAria", "每日晨报时间"))}" aria-describedby="routine-morning-desc">
            <input type="checkbox" switch class="set-switch" id="routine-morning-enabled" name="morning_brief_enabled" aria-describedby="routine-morning-desc"${mb.enabled ? " checked" : ""}>
          </div>${mbRuns ? `\n          ${mbRuns}` : ""}
        </div>
        <div class="set-routine-row${wr.enabled ? " is-on" : ""}${wrRuns ? " has-runs" : ""}">
          <div class="set-routine-copy">
            <label class="set-routine-title" for="routine-weekly-enabled">${esc(tx("set.weeklyTitle", "每周复盘"))}</label>
            <small id="routine-weekly-desc">${esc(tx("set.weeklyDesc", "汇总本周主线跃迁、超一周搁置债与下周主攻；与晨报同点自动合并为一条"))}</small>
          </div>
          <div class="set-routine-ctls">
            <select class="set-routine-day" name="weekly_review_day" data-pick="compact" data-title="${esc(tx("set.weeklyDayTitle", "每周复盘日期"))}" aria-label="${esc(tx("set.weeklyDayAria", "每周复盘星期"))}">${dayOpts}</select>
            <input type="time" class="set-routine-time" name="weekly_review_at" value="${esc(wr.at)}" aria-label="${esc(tx("set.weeklyTimeAria", "每周复盘时间"))}" aria-describedby="routine-weekly-desc">
            <input type="checkbox" switch class="set-switch" id="routine-weekly-enabled" name="weekly_review_enabled" aria-describedby="routine-weekly-desc"${wr.enabled ? " checked" : ""}>
          </div>${wrRuns ? `\n          ${wrRuns}` : ""}
        </div>
        <div class="set-routine-row${sf.enabled ? " is-on" : ""}${sfRuns ? " has-runs" : ""}">
          <div class="set-routine-copy">
            <label class="set-routine-title" for="routine-stale-enabled">${esc(tx("set.staleTitle", "滞留事项轻提醒"))}</label>
            <small id="routine-stale-desc">${esc(tx("set.staleDesc", "工作日检查超 24h 待拍板或超 48h 未推进任务，无滞留静默跳过"))}</small>
          </div>
          <div class="set-routine-ctls">
            <span class="set-routine-cadence" aria-hidden="true">${esc(tx("timer.modeWeekdays", "工作日"))}</span>
            <input type="time" class="set-routine-time" name="stale_follow_at" value="${esc(sf.at)}" aria-label="${esc(tx("set.staleTimeAria", "滞留事项轻提醒时间"))}" aria-describedby="routine-stale-desc">
            <input type="checkbox" switch class="set-switch" id="routine-stale-enabled" name="stale_follow_enabled" aria-describedby="routine-stale-desc"${sf.enabled ? " checked" : ""}>
          </div>${sfRuns ? `\n          ${sfRuns}` : ""}
        </div>
        <div class="set-routine-row${pc.enabled ? " is-on" : ""} set-routine-proactive">
          <div class="set-routine-main">
            <div class="set-routine-copy">
              <label class="set-routine-title" for="routine-proactive-enabled">${esc(tx("set.proactiveTitle", "主动参谋"))}</label>
              <small id="routine-proactive-desc">${esc(tx("set.proactiveDesc", "白天定时对照目标与任务轻量巡盘，提炼 1–2 条高价值建议；零新增或刚提过严格静默"))}</small>
            </div>
            <div class="set-routine-ctls">
              <select class="set-routine-day" name="proactive_checkin_interval" data-pick="compact" data-title="${esc(tx("set.proactiveIntervalTitle", "主动参谋巡盘频率"))}" aria-label="${esc(tx("set.proactiveIntervalAria", "主动参谋巡盘频率"))}" aria-describedby="routine-proactive-desc">${intervalOpts}</select>
              <input type="checkbox" switch class="set-switch" id="routine-proactive-enabled" name="proactive_checkin_enabled" aria-describedby="routine-proactive-desc"${pc.enabled ? " checked" : ""}>
            </div>
          </div>
          <details class="set-routine-extra" id="routine-proactive-extra"${proactiveExtraOpen ? " open" : ""}>
            <summary class="set-routine-extra-sum">
              <span id="routine-proactive-meta">${esc(proactiveCustomizeSummaryText(pc))}</span>
            </summary>
            <div class="set-routine-extra-body">
              <div class="set-routine-window">
                <span class="set-routine-sub-lbl">${esc(tx("set.proactiveWindowLabel", "白天时段"))}</span>
                <div class="set-routine-window-ctls">
                  <input type="time" class="set-routine-time" name="proactive_checkin_start" value="${esc(pc.start_at)}" aria-label="${esc(tx("set.proactiveStartAria", "主动参谋开始时间"))}">
                  <span class="set-routine-dash" aria-hidden="true">–</span>
                  <input type="time" class="set-routine-time" name="proactive_checkin_end" value="${esc(pc.end_at)}" aria-label="${esc(tx("set.proactiveEndAria", "主动参谋结束时间"))}">
                </div>
              </div>
              <label class="set-routine-prompt-field">
                <span class="set-routine-sub-lbl">${esc(tx("set.proactivePromptLabel", "自定义巡盘文案（留空用官方模板）"))}</span>
                <textarea class="set-routine-prompt" name="proactive_checkin_prompt" rows="3" placeholder="${esc(tx("set.proactivePromptPh", "留空使用官方默认：对照 memory/okr.md 与 memory/tasks/ 检查就绪或闲置项，并结合近期进展提炼 1–2 条高价值建议；零新增严格静默。"))}" aria-label="${esc(tx("set.proactivePromptAria", "主动参谋自定义巡盘文案"))}">${esc(pc.prompt || "")}</textarea>
              </label>
            </div>
          </details>${pcRuns ? `\n          ${pcRuns}` : ""}
        </div>
      </div>`;
    if (opts.collapsible) {
      const onCount = recommendedEnabledCount(r);
      return `<section class="card set-sec tm-rec is-collapsible" id="tm-recommended" aria-labelledby="tm-rec-title">
      <details class="tm-rec-fold" id="tm-rec-fold"${opts.open ? " open" : ""}>
        <summary class="tm-rec-summary">
          <span class="tm-rec-sum-main">
            <span class="tm-rec-sum-title" id="tm-rec-title">${esc(tx("auto.timersRecTitle", "推荐定时"))}</span>
            <span class="tm-rec-sum-dot" aria-hidden="true">·</span>
            <span class="tm-rec-sum-meta${onCount > 0 ? " is-active" : ""}" id="tm-rec-meta">${esc(recommendedMetaText(onCount))}</span>
          </span>
          <span class="tm-rec-sum-right">
            <span class="tm-rec-state" id="tm-rec-state" role="status" aria-live="polite" hidden></span>
            <span class="tm-rec-sum-hint" aria-hidden="true">
              <span class="tm-rec-hint-open">${esc(tx("auto.timersRecExpand", "展开"))}</span>
              <span class="tm-rec-hint-close">${esc(tx("auto.timersRecCollapse", "收起"))}</span>
            </span>
          </span>
        </summary>
        <div class="tm-rec-body">
          <p class="tm-rec-desc">${esc(tx("auto.timersRecDesc", "官方预设的四条节奏：到点自动巡盘或汇总，没有值得说的事就静默跳过。"))}</p>
          ${rowsHTML}
        </div>
      </details>
    </section>`;
    }
    return `<section class="card set-sec tm-rec" id="tm-recommended" aria-labelledby="tm-rec-title">
      <header class="tm-rec-head">
        <div class="tm-rec-head-row">
          <h4 id="tm-rec-title">${esc(tx("auto.timersRecTitle", "推荐定时"))}</h4>
          <span class="tm-rec-state" id="tm-rec-state" role="status" aria-live="polite" hidden></span>
        </div>
        <p>${esc(tx("auto.timersRecDesc", "官方预设的四条节奏：到点自动巡盘或汇总，没有值得说的事就静默跳过。"))}</p>
      </header>
      ${rowsHTML}
    </section>`;
  }

  // ───────────────────────────── settings: grouped by what they are about
  // Fills a model picker and its effort picker from what that agent offers.
  async function fillModels(form, who) {
    const kindSel = form[who + "_kind"], modelSel = form[who + "_model"], effSel = form[who + "_effort"];
    const effField = effSel.closest("label");
    const machine = who === "worker" && form.worker_machine ? form.worker_machine.value : "";
    const seq = (modelSel._seq = (modelSel._seq || 0) + 1);
    const want = modelSel.dataset.value ?? modelSel.value;
    const key = normModelKind(kindSel.value) + "@" + (machine || "");
    const cachedInfo = modelInfoResolved[key];
    let info = cachedInfo;
    if (!info) {
      modelSel.dataset.loading = "1";
      modelSel.dataset.pendingValue = want || "";
      // Keep the current model label visible while fetching to prevent a "读取中…" flash.
      if (!modelSel.options?.length) {
        modelSel.innerHTML = `<option value="${esc(want || "")}" selected>${esc(want || tx("common.default", "默认"))}</option>`;
        syncPick(modelSel);
      }
      info = await modelsFor(kindSel.value, machine);
      if (seq !== modelSel._seq) return;
      delete modelSel.dataset.loading;
      delete modelSel.dataset.pendingValue;
    }
    const list = [...(info.models || [])];
    if (want && !list.some((m) => m.id === want)) list.unshift({ id: want });
    const dispOf = (m) => friendlyCatalogModelName(m) || m.id;
    const sub = (m, disp) => [disp && disp !== m.id ? m.id : "", m.note && m.note !== m.id && !(disp && m.note.startsWith(disp)) ? m.note : ""].filter(Boolean).join(" · ");
    const defName = defaultModelName(info);
    modelSel.innerHTML = `<option value="" data-sub="${esc(defName ? tx("collie.nowModel", "现在是 {name}", { name: defName }) : tx("collie.agentOwnSetting", "用 agent 自己的设置"))}">${esc(tx("common.default", "默认"))}</option>`
      + list.map((m) => {
        const disp = dispOf(m);
        return `<option value="${esc(m.id)}" data-sub="${esc(sub(m, disp))}" ${m.id === want ? "selected" : ""}>${esc(disp)}</option>`;
      }).join("")
      + `<option value="__custom" data-sub="${esc(tx("set.otherModelSub", "输入列表里没有的模型名"))}">${esc(tx("set.otherModel", "其他…"))}</option>`;
    modelSel.value = want || "";
    delete modelSel.dataset.value;
    syncPick(modelSel);
    const fillEffort = () => {
      const effs = effortsFor(info, kindSel.value, modelSel.value);
      const rawCur = effSel.dataset.value ?? effSel.value;
      const cur = effs.includes(rawCur) ? rawCur : "";
      const defE = effs.includes(info.default_effort) ? info.default_effort : "";
      effSel.innerHTML = `<option value="" data-sub="${esc(defE ? tx("collie.nowModel", "现在是 {name}", { name: EFFORT_LABEL[defE] || defE }) : tx("collie.agentOwnSetting", "用 agent 自己的设置"))}">${esc(tx("common.default", "默认"))}</option>`
        + effs.map((e) => `<option value="${esc(e)}" data-sub="${esc(e)}" ${e === cur ? "selected" : ""}>${esc(EFFORT_LABEL[e] || e)}</option>`).join("");
      effSel.value = cur;
      delete effSel.dataset.value;
      const hide = effs.length === 0;
      effSel.hidden = hide;
      effSel.disabled = hide;
      if (effField) effField.hidden = hide;
      if (hide && __S.pickOpen === effSel) closePick();
      syncPick(effSel);
    };
    fillEffort();
    modelSel.onchange = () => {
      if (modelSel.value === "__custom") {
        const v = (prompt(tx("set.customModelPrompt", "模型名（照 agent 的 --model 参数写）")) || "").trim();
        if (v) modelSel.add(new Option(v, v, true, true), 1);
        else modelSel.value = "";
        syncPick(modelSel);
      }
      fillEffort();
      form._autoSave?.flush();
      if (who === "router") fillRouterFallback(form);
    };
  }
  const ROUTER_FALLBACK_SEP = "|";
  function normRouterFallbackKind(k) {
    const s = String(k || "").trim();
    if (s === "agy") return "antigravity";
    if (s === "cursor-agent") return "cursor";
    if (s === "oh-my-pi") return "omp";
    return s;
  }
  function encodeRouterFallback(kind, model) {
    const k = normRouterFallbackKind(kind);
    if (!k) return "";
    return k + ROUTER_FALLBACK_SEP + String(model || "").trim();
  }
  function parseRouterFallback(raw) {
    const s = String(raw || "").trim();
    if (!s) return { kind: "", model: "" };
    const idx = s.indexOf(ROUTER_FALLBACK_SEP);
    if (idx < 0) return { kind: normRouterFallbackKind(s), model: "" };
    const k = normRouterFallbackKind(s.slice(0, idx));
    const m = k ? s.slice(idx + 1).trim() : "";
    return { kind: k, model: m };
  }
  function routerFallbackEngineLabel(kind) {
    const k = normRouterFallbackKind(kind);
    const map = { claude: "Claude", codex: "Codex", antigravity: "Antigravity", cursor: "Cursor", pi: "Pi", omp: "Oh My Pi" };
    if (map[k]) return map[k];
    const eng = (__S.chpEngines || []).find((e) => e && normRouterFallbackKind(e.kind) === k);
    if (eng && eng.label) return eng.label;
    return pluginLabelOf(k) || k;
  }
  function routerFallbackGlyph(kind) {
    const k = normRouterFallbackKind(kind);
    if (k === "antigravity") return "agy";
    if (k === "claude" || k === "codex" || k === "cursor" || k === "pi" || k === "omp") return k;
    const p = standalonePluginsFor("").find((x) => x.id === k);
    return p ? pluginGlyphKey(p) : "plugin";
  }
  function formatRouterFallbackLabel(kind, model) {
    const k = normRouterFallbackKind(kind);
    if (!k) return tx("set.routerFallbackOff", "不自动切换（问我再切）");
    const eng = routerFallbackEngineLabel(k);
    const m = String(model || "").trim();
    const dispM = m ? (typeof friendlyModelDisplay === "function" ? friendlyModelDisplay(m, { kind: k, keepEffortInName: true }).name || m : m) : "";
    return dispM ? `${eng} · ${dispM}` : `${eng} · ${tx("set.routerFallbackDefaultModel", "默认模型")}`;
  }
  function routerFallbackModelBaseKey(raw) {
    let s = String(raw || "").trim();
    if (!s) return "";
    if (s.includes("/") && !/\s\/\s/.test(s)) {
      const parts = s.split("/").filter(Boolean);
      if (parts.length >= 2) s = parts[parts.length - 1];
    }
    s = s.replace(/\[[^\]]*\]/g, " ").trim();
    for (let i = 0; i < 6; i++) {
      const prev = s;
      s = s.replace(/\s*\((off|none|minimal|low|medium|high|xhigh|max|ultra|auto|thinking)\)\s*$/i, "").trim();
      const tm = s.match(/[-:_](off|none|minimal|low|medium|high|xhigh|max|ultra|auto|thinking)$/i);
      if (tm && tm.index > 0) s = s.slice(0, tm.index).trim();
      if (s === prev) break;
    }
    return s
      .toLowerCase()
      .replace(/[\s._:]+/g, "-")
      .replace(/[^a-z0-9-]+/g, "-")
      .replace(/-+/g, "-")
      .replace(/^-|-$/g, "");
  }
  async function fillRouterFallback(form) {
    const fbSel = form && form.router_fallback;
    if (!fbSel) return;
    const seq = (fbSel._seq = (fbSel._seq || 0) + 1);
    const wantRaw = fbSel.dataset.value !== undefined ? fbSel.dataset.value : fbSel.value;
    const want = String(wantRaw || "");
    const curKind = normRouterFallbackKind(form.router_kind ? form.router_kind.value : (__S.latestSettingsBase?.router_kind || "claude"));
    const curModel = form.router_model && form.router_model.dataset.loading !== "1"
      ? (form.router_model.value === "__custom" ? "" : String(form.router_model.value || "").trim())
      : String(form.router_model?.dataset.pendingValue ?? __S.latestSettingsBase?.router_model ?? "").trim();

    const curInfoCached = modelInfoResolved[normModelKind(curKind) + "@"];
    let enginesRes, curModelsInfo;
    if (__S.chpEnginesLoaded && Array.isArray(__S.chpEngines) && curInfoCached) {
      enginesRes = __S.chpEngines;
      curModelsInfo = curInfoCached;
    } else {
      fbSel.dataset.loading = "1";
      fbSel.dataset.pendingValue = want;
      [enginesRes, curModelsInfo] = await Promise.all([
        (__S.chpEnginesLoaded && Array.isArray(__S.chpEngines) ? Promise.resolve(__S.chpEngines) : api("/api/super/engines").then((d) => {
          if (d && Array.isArray(d.engines)) { __S.chpEngines = d.engines; __S.chpEnginesLoaded = true; }
          return __S.chpEngines || [];
        }).catch(() => __S.chpEngines || [])),
        modelsFor(curKind, "").catch(() => ({ models: [] })),
      ]);
      if (seq !== fbSel._seq || !fbSel.isConnected) return;
      delete fbSel.dataset.loading;
      delete fbSel.dataset.pendingValue;
    }

    const seenVals = new Set([""]);
    const offLabel = tx("set.routerFallbackOff", "不自动切换（问我再切）");
    const offSub = tx("set.routerFallbackOffSub", "额度用完时在对话里给出 2–3 个一键切换选项");
    const defModelText = tx("set.routerFallbackDefaultModel", "默认模型");
    let html = `<option value="" data-sub="${esc(offSub)}" ${want === "" ? "selected" : ""}>${esc(offLabel)}</option>`;

    // Group 1: same-engine alternative models (excluding same-baseModel thinking variants).
    const sameOpts = [];
    const curGlyph = routerFallbackGlyph(curKind);
    const curEngLabel = routerFallbackEngineLabel(curKind);
    const curDefaultModel = String(curModelsInfo?.default || "").trim();
    const curDefaultBase = routerFallbackModelBaseKey(curDefaultModel);
    const curBase = routerFallbackModelBaseKey(curModel || curDefaultModel);
    const seenBaseModels = new Set();
    if (curBase) seenBaseModels.add(curBase);
    if (curModel && (!curDefaultBase || curDefaultBase !== curBase)) {
      const defVal = encodeRouterFallback(curKind, "");
      if (!seenVals.has(defVal)) {
        seenVals.add(defVal);
        sameOpts.push(`<option value="${esc(defVal)}" data-glyph="${esc(curGlyph)}" data-sub="${esc(tx("set.routerFallbackEngineSub", "切至 {engine} 的默认模型", { engine: curEngLabel }))}" ${want === defVal ? "selected" : ""}>${esc(curEngLabel)} · ${esc(defModelText)}</option>`);
      }
    }
    const curList = Array.isArray(curModelsInfo?.models) ? curModelsInfo.models : [];
    for (const m of curList) {
      const mid = String(m && m.id || "").trim();
      if (!mid || mid === curModel) continue;
      const mBase = routerFallbackModelBaseKey(mid) || routerFallbackModelBaseKey(m && m.label);
      if (mBase && seenBaseModels.has(mBase)) continue;
      const val = encodeRouterFallback(curKind, mid);
      if (seenVals.has(val)) continue;
      seenVals.add(val);
      if (mBase) seenBaseModels.add(mBase);
      const disp = friendlyCatalogModelName(m) || mid;
      const sub = disp && disp !== mid ? mid : "";
      sameOpts.push(`<option value="${esc(val)}" data-glyph="${esc(curGlyph)}"${sub ? ` data-sub="${esc(sub)}"` : ""} ${want === val ? "selected" : ""}>${esc(curEngLabel)} · ${esc(disp)}</option>`);
      if (sameOpts.length >= 6) break;
    }
    if (sameOpts.length) {
      html += `<optgroup label="${esc(tx("set.routerFallbackSameGroup", "同引擎其他模型（{engine}）", { engine: curEngLabel }))}">${sameOpts.join("")}</optgroup>`;
    }

    // Group 2: other installed router engines.
    const otherOpts = [];
    const engines = Array.isArray(enginesRes) ? enginesRes : [];
    for (const eng of engines) {
      const ek = normRouterFallbackKind(eng && eng.kind);
      if (!ek || ek === curKind) continue;
      const val = encodeRouterFallback(ek, "");
      if (seenVals.has(val)) continue;
      seenVals.add(val);
      const elbl = (eng.label || routerFallbackEngineLabel(ek));
      otherOpts.push(`<option value="${esc(val)}" data-glyph="${esc(routerFallbackGlyph(ek))}" data-sub="${esc(tx("set.routerFallbackEngineSub", "切至 {engine} 的默认模型", { engine: elbl }))}" ${want === val ? "selected" : ""}>${esc(elbl)} · ${esc(defModelText)}</option>`);
    }
    if (otherOpts.length) {
      html += `<optgroup label="${esc(tx("set.routerFallbackOtherGroup", "其他已装引擎"))}">${otherOpts.join("")}</optgroup>`;
    }

    // Preserve any previously saved custom or cross-engine model selection.
    if (want && !seenVals.has(want)) {
      const parsed = parseRouterFallback(want);
      if (parsed.kind) {
        html += `<option value="${esc(want)}" data-glyph="${esc(routerFallbackGlyph(parsed.kind))}" selected>${esc(formatRouterFallbackLabel(parsed.kind, parsed.model))}</option>`;
      }
    }

    fbSel.innerHTML = html;
    fbSel.value = want;
    delete fbSel.dataset.value;
    syncPick(fbSel);
  }
  function routerFallbackFieldHTML(s) {
    const curKind = normRouterFallbackKind(s.router_fallback_kind || "");
    const curModel = curKind ? String(s.router_fallback_model || "").trim() : "";
    const curVal = encodeRouterFallback(curKind, curModel);
    const curLabel = formatRouterFallbackLabel(curKind, curModel);
    return `<div class="set-fallback-row">
      <div class="set-fallback-copy">
        <label class="set-fallback-label" for="set-router-fallback">${esc(tx("set.routerFallbackLabel", "备用模型"))}</label>
        <small id="set-router-fallback-help">${esc(tx("set.routerFallbackHelp", "额度用完时自动无损切换并续跑，不改主模型"))}</small>
      </div>
      <div class="set-fallback-ctl">
        <select id="set-router-fallback" name="router_fallback" data-pick="compact" data-title="${esc(tx("set.routerFallbackTitle", "额度耗尽时的备用模型"))}" data-value="${esc(curVal)}" aria-describedby="set-router-fallback-help"><option value="${esc(curVal)}" selected>${esc(curLabel)}</option></select>
      </div>
    </div>`;
  }
  const ENGINE_CMD_TOKEN_RE = /^[A-Za-z0-9._/~+@:-]{1,240}$/;
  const ENGINE_ENV_KEY_RE = /^[A-Za-z_][A-Za-z0-9_]{0,63}$/;
  function formatOverrideEnvLines(env) {
    if (!env || typeof env !== "object") return "";
    return Object.keys(env).sort().map((k) => `${k}=${env[k] ?? ""}`).join("\n");
  }
  function parseOverrideEnvLines(raw) {
    const out = {};
    const lines = String(raw || "").split(/\r?\n/);
    for (const line of lines) {
      const t = line.trim();
      if (!t || t.startsWith("#")) continue;
      const idx = t.indexOf("=");
      if (idx <= 0) return { env: null, error: tx("set.engineOverrideEnvErr", "环境变量请按每行 KEY=VALUE 填写") };
      const k = t.slice(0, idx).trim();
      const v = t.slice(idx + 1);
      if (!ENGINE_ENV_KEY_RE.test(k)) {
        return { env: null, error: tx("set.engineOverrideEnvKeyErr", "环境变量名不合法：{key}", { key: k }) };
      }
      out[k] = v;
    }
    return { env: Object.keys(out).length ? out : undefined, error: "" };
  }
  function validateOverrideCommandInput(raw) {
    const cmd = String(raw || "").trim();
    if (!cmd) return "";
    if (!ENGINE_CMD_TOKEN_RE.test(cmd)) {
      return tx("set.engineOverrideCmdErr", "命令需为单个可执行名或路径（不含空格或 shell 特殊符号），固定参数请填在下方参数栏");
    }
    return "";
  }
  function syncOverrideFieldError(el, errMsg) {
    if (!el) return;
    const errId = el.dataset?.error || "";
    const errEl = errId ? document.getElementById(errId) : null;
    const ids = (el.getAttribute("aria-describedby") || "").split(/\s+/).filter((id) => id && id !== errId);
    if (errMsg) {
      el.setAttribute("aria-invalid", "true");
      if (errId) ids.push(errId);
      if (errEl) { errEl.textContent = errMsg; errEl.hidden = false; }
    } else {
      el.setAttribute("aria-invalid", "false");
      if (errEl) { errEl.textContent = ""; errEl.hidden = true; }
    }
    if (ids.length) el.setAttribute("aria-describedby", ids.join(" "));
    else el.removeAttribute("aria-describedby");
  }
  function readEngineOverridesFromForm(form, fallback) {
    let hasAnyControl = false;
    for (const [k] of ENGINE_OVERRIDE_ROWS) {
      if (form && form["engine_override_cmd_" + k]) { hasAnyControl = true; break; }
    }
    if (!hasAnyControl) return { value: fallback, valid: true };
    const out = {};
    // Preserve overrides for non-UI built-in kinds (e.g. set via API) cleanly.
    const uiKeys = new Set(ENGINE_OVERRIDE_ROWS.map(([k]) => k));
    if (fallback && typeof fallback === "object") {
      for (const [k, v] of Object.entries(fallback)) {
        if (!uiKeys.has(k) && v && v.command) out[k] = v;
      }
    }
    let valid = true;
    for (const [k] of ENGINE_OVERRIDE_ROWS) {
      const cmdEl = form["engine_override_cmd_" + k];
      const argsEl = form["engine_override_args_" + k];
      const envEl = form["engine_override_env_" + k];
      const detEl = form["engine_override_detect_" + k];
      const cmd = String(cmdEl?.value || "").trim();
      const args = String(argsEl?.value || "").split(/\s+/).filter(Boolean);
      const envParsed = parseOverrideEnvLines(envEl?.value || "");
      const detectAs = String(detEl?.value || "").trim();
      if (!cmd && !args.length && !envParsed.env && !envParsed.error) continue;
      if (!cmd) {
        valid = false;
        continue;
      }
      if (validateOverrideCommandInput(cmd)) {
        valid = false;
        continue;
      }
      if (envParsed.error) {
        valid = false;
        continue;
      }
      const entry = { command: cmd };
      if (args.length) entry.args = args;
      if (envParsed.env) entry.env = envParsed.env;
      if (detectAs) entry.detect_as = detectAs;
      out[k] = entry;
    }
    return { value: Object.keys(out).length ? out : undefined, valid };
  }
  function localPluginsListHTML() {
    const rec = pluginCatalogByMachine.get("") || { dir: "~/.collie/agents", plugins: [], errors: [] };
    const plugins = Array.isArray(rec.plugins) ? rec.plugins : [];
    const errs = Array.isArray(rec.errors) ? rec.errors : [];
    const rowsHtml = plugins.length
      ? `<ul class="eng-plugin-list">${plugins.map((p) => {
        const proto = String(p.protocol || "acp").toUpperCase();
        const roleTag = p.builtin_override ? tx("set.enginePluginOverrideTag", "命令覆盖") : proto;
        const metaParts = [p.command];
        if (p.default_model) metaParts.push(p.default_model);
        if (p.source_file) metaParts.push(p.source_file);
        const statusTitle = p.installed
          ? tx("set.enginePluginReady", "已就绪：{bin}", { bin: p.resolved_bin || p.command })
          : tx("set.enginePluginMissing", "未找到命令：{cmd}", { cmd: p.command });
        return `<li class="eng-plugin-row${p.installed ? "" : " is-missing"}">
          <span class="dot sm ${p.installed ? "online" : "offline"}" title="${esc(statusTitle)}" aria-hidden="true"></span>
          <div class="eng-plugin-copy">
            <div class="eng-plugin-head">
              <span class="eng-plugin-name">${esc(p.label || p.id)}</span>
              <code class="eng-plugin-id">${esc(p.id)}</code>
              <span class="eng-plugin-tag">${esc(roleTag)}</span>
            </div>
            <small class="eng-plugin-meta mono">${esc(metaParts.filter(Boolean).join(" · "))}</small>
          </div>
          <span class="eng-plugin-state">${esc(p.installed ? tx("set.enginePluginStatusOk", "可用") : tx("set.enginePluginStatusMissing", "未找到命令"))}</span>
        </li>`;
      }).join("")}</ul>`
      : `<p class="eng-plugin-empty">${tx("set.enginePluginEmptyHtml", "将 <code>*.json</code> 放入 <code>{dir}</code> 即可接入本地 ACP / TUI 引擎。", { dir: esc(rec.dir || "~/.collie/agents") })}</p>`;
    const errHtml = errs.length
      ? `<div class="eng-plugin-errs" role="alert">${errs.map((e) => `<div><code>${esc(e.file)}</code>：${esc(e.error)}</div>`).join("")}</div>`
      : "";
    return rowsHtml + errHtml;
  }

  function createSettingsAutoSaver(form, initial) {
    const base = initial || {};
    let saving = false, queued = false, debounceTimer = null, statusTimer = null;
    const statusEl = () => form.querySelector?.(".set-save-state") || $("#settings-save-state", form);
    const setStatus = (mode, text) => {
      const el = statusEl();
      if (!el) return;
      clearTimeout(statusTimer);
      if (!mode) {
        el.className = "set-save-state";
        el.textContent = "";
        el.hidden = true;
        return;
      }
      el.className = "set-save-state " + mode;
      el.textContent = text;
      el.hidden = false;
      if (mode === "saved") {
        statusTimer = setTimeout(() => {
          if (el.classList.contains("saved")) {
            el.className = "set-save-state";
            el.textContent = "";
            el.hidden = true;
          }
        }, 1800);
      }
    };
    const readModel = (sel, fallback) => {
      if (!sel) return fallback || "";
      if (sel.dataset.loading === "1") return sel.dataset.pendingValue ?? (fallback || "");
      return sel.value === "__custom" ? "" : sel.value;
    };
    const readEffort = (sel, fallback) => {
      if (!sel) return fallback || "";
      if (sel.disabled) return "";
      return sel.dataset.value ?? sel.value;
    };
    const readNum = (input, fallback, minVal) => {
      const raw = input?.value?.trim();
      if (raw === "" || raw == null) return fallback;
      const n = Number(raw);
      return Number.isFinite(n) && n >= minVal ? n : fallback;
    };
    const readFallback = (sel, baseKind, baseModel) => {
      if (!sel) return { kind: normRouterFallbackKind(baseKind || ""), model: String(baseModel || "").trim() };
      const raw = sel.dataset.loading === "1" ? (sel.dataset.pendingValue ?? "") : sel.value;
      return parseRouterFallback(raw);
    };
    const collect = (engineOverrides) => {
      const fb = readFallback(form.router_fallback, base.router_fallback_kind, base.router_fallback_model);
      return {
        router_kind: form.router_kind.value,
        router_args: form.router_args.value.split(/\s+/).filter(Boolean),
        router_model: readModel(form.router_model, base.router_model),
        router_effort: readEffort(form.router_effort, base.router_effort),
        router_fallback_kind: fb.kind,
        router_fallback_model: fb.model,
        worker_kind: form.worker_kind.value,
        worker_cwd: form.worker_cwd.value.trim() || "~",
        worker_model: readModel(form.worker_model, base.worker_model),
        worker_effort: readEffort(form.worker_effort, base.worker_effort),
        worker_machine: form.worker_machine ? form.worker_machine.value : (base.worker_machine || ""),
        reply_chars: readNum(form.reply_chars, base.reply_chars || 0, 0),
        stall_minutes: readNum(form.stall_minutes, base.stall_minutes || 0, 0),
        rotate_pct: Number(form.rotate_pct.value),
        dream_at: form.dream_at.value,
        ...(form.notify_level ? { notify_level: form.notify_level.value } : {}),
        default_web_plugin: form.default_web_plugin ? form.default_web_plugin.value : (base.default_web_plugin || ""),
        paused: form.paused ? form.paused.checked : !!base.paused,
        ask_permissions: form.bypass ? !form.bypass.checked : !!base.ask_permissions,
        engine_overrides: engineOverrides || {},
      };
    };
    let lastSaved = collect(readEngineOverridesFromForm(form, base.engine_overrides).value);

    async function run() {
      if (!form.isConnected) return;
      if (saving) { queued = true; return; }
      const overrides = readEngineOverridesFromForm(form, base.engine_overrides);
      if (!overrides.valid) return;
      const draft = collect(overrides.value);
      // Compare with what this form last displayed or saved, even when another
      // panel has changed the corresponding server values in the meantime.
      const patch = Object.fromEntries(Object.entries(draft).filter(([key, val]) => JSON.stringify(val) !== JSON.stringify(lastSaved[key])));
      if (!Object.keys(patch).length) return;
      for (const who of ["router", "worker"]) {
        if (Object.hasOwn(patch, who + "_kind")) {
          patch[who + "_model"] = draft[who + "_model"];
          patch[who + "_effort"] = draft[who + "_effort"];
        }
      }
      if (Object.hasOwn(patch, "router_fallback_kind") || Object.hasOwn(patch, "router_fallback_model")) {
        patch.router_fallback_kind = draft.router_fallback_kind;
        patch.router_fallback_model = draft.router_fallback_model;
      }
      if (Object.hasOwn(patch, "worker_machine")) patch.worker_cwd = draft.worker_cwd;
      const routerChanged = ["router_kind", "router_model", "router_effort", "ask_permissions", "router_args"]
        .some((key) => Object.hasOwn(patch, key));
      saving = true;
      setStatus("saving", tx("common.saving", "保存中…"));
      try {
        const res = await patchHubSettings(patch);
        lastSaved = draft;
        if (res?.settings) {
          __S.latestSettingsBase = res.settings;
          const merged = cacheSettingsData(res, true);
          const ab = $("#auto-body");
          if (ab && __S.view === "auto" && __S.autoTab === "settings" && ab._renderedTab === "settings") {
            ab._settingsSig = computeSettingsSig(merged);
          }
          const pb = $("#prefs-body");
          if (pb && __S.view === "prefs") {
            pb._prefsSettingsSig = computeSettingsSig(merged);
          }
          chpCancelSettingsRefresh();
          chpSyncSettingsBase(res.settings, __S.sup.router);
          __S.chpPopSig = "";
        }
        __S.chpEnginesLoaded = false;
        __S.chpPendingModelName = "";
        renderTarget(true);
        setStatus("saved", tx("common.savedCheck", "✓ 已保存"));
        if (routerChanged && __S.sup.router?.alive) {
          toast(tx("set.savedAutoHandover", "配置已保存，本轮空闲后自动无感生效"));
        }
        // Refresh router state immediately so subtle header status reflects pending auto-handover.
        api("/api/super").then((d) => {
          __S.sup = normSup(d);
          chpHandleLiveRouter(__S.sup.router);
          renderSide();
          renderCollieHead();
          renderRouterPendingBars();
          if (__S.view === "collie") renderSuper();
        }).catch(() => {});
      } catch (err) {
        setStatus("error", tx("set.saveErr", "保存失败：{msg}", { msg: err.message }));
        toast(err.message, "attn");
      } finally {
        saving = false;
        if (queued) {
          queued = false;
          run();
        }
      }
    }
    return {
      flush() { clearTimeout(debounceTimer); run(); },
      schedule(ms = 500) {
        clearTimeout(debounceTimer);
        debounceTimer = setTimeout(() => run(), ms);
      },
    };
  }
  function bindSettings(form) {
    if (!form || form._bound || !form.router_kind || !form.worker_kind) return;
    form._bound = true;
    const saver = (form._autoSave = createSettingsAutoSaver(form, __S.latestSettingsBase));
    renderRouterPendingBars();
    for (const who of ["router", "worker"]) {
      fillModels(form, who);
      form[who + "_kind"].addEventListener("change", () => {
        delete form[who + "_model"].dataset.value;
        delete form[who + "_effort"].dataset.value;
        form[who + "_model"].value = "";
        form[who + "_effort"].value = "";
        fillModels(form, who);
        if (who === "router") fillRouterFallback(form);
        saver.flush();
      });
      form[who + "_effort"].addEventListener("change", () => saver.flush());
    }
    fillRouterFallback(form);
    form.router_fallback?.addEventListener("change", () => saver.flush());
    let prevWorkerMachine = form.worker_machine?.value || "";
    const dirCtrl = enhanceDirInput(form.worker_cwd, {
      getMachine: () => form.worker_machine?.value || "",
      onPick: () => saver.flush(),
    });
    form.worker_machine?.addEventListener("change", () => {
      const nextMachine = form.worker_machine.value;
      const oldInfo = (__S.state.machines || []).find((m) => m.id === prevWorkerMachine);
      const curCwd = form.worker_cwd.value.trim();
      if (oldInfo?.home && curCwd.startsWith(oldInfo.home)) {
        form.worker_cwd.value = "~" + curCwd.slice(oldInfo.home.length);
      } else if (prevWorkerMachine !== nextMachine && (/^\/Users\//.test(curCwd) || /^\/home\//.test(curCwd) || /^\/data\d+\/home\//.test(curCwd))) {
        form.worker_cwd.value = "~";
      }
      prevWorkerMachine = nextMachine;
      loadAgentPlugins(nextMachine).then(() => {
        if (!form.isConnected || !form.worker_kind) return;
        const curKind = form.worker_kind.value;
        form.worker_kind.innerHTML = settingsWorkerKindOptsHTML(curKind, nextMachine);
        if (![...form.worker_kind.options].some((o) => o.value === curKind)) form.worker_kind.value = "claude";
        syncPick(form.worker_kind);
      }).catch(() => {});
      fillModels(form, "worker");
      dirCtrl?.refresh();
      saver.flush();
    });

    for (const name of ["rotate_pct", "dream_at", "notify_level", "default_web_plugin", "bypass", "paused"]) {
      form[name]?.addEventListener("change", () => saver.flush());
    }
    if (form.default_web_plugin && !__S.pluginsPayload && typeof fetchAutoPlugins === "function") {
      fetchAutoPlugins().then((plg) => {
        if (!form.isConnected || !form.default_web_plugin || !Array.isArray(plg?.plugins)) return;
        if (__S.pickOpen === form.default_web_plugin) return;
        const cur = form.default_web_plugin.value;
        form.default_web_plugin.innerHTML = settingsDefaultWebPluginOptsHTML(cur);
        form.default_web_plugin.value = cur;
        syncPick(form.default_web_plugin);
      }).catch(() => {});
    }
    // Auto-save text/number inputs (500ms debounce or blur/Enter).
    for (const name of ["router_args", "worker_cwd", "reply_chars", "stall_minutes"]) {
      const el = form[name];
      if (!el) continue;
      el.addEventListener("input", () => saver.schedule(500));
      el.addEventListener("blur", () => {
        if (name === "reply_chars" && (!el.value.trim() || Number(el.value) < 0)) el.value = "0";
        if (name === "stall_minutes" && (!el.value.trim() || Number(el.value) < 0)) el.value = "0";
        saver.flush();
      });
      const elIme = trackIME(el);
      el.addEventListener("keydown", (e) => {
        if (e.key === "Enter") {
          if (isIMEComposing(e, elIme)) return;
          if (isPostCompositionSafariEnter(e, elIme)) { e.preventDefault(); return; }
          e.preventDefault();
          saver.flush();
        }
      });
    }
    form.worker_cwd.addEventListener("change", () => saver.flush());

    // Built-in engine command overrides: validate on blur, auto-save.
    for (const [k] of ENGINE_OVERRIDE_ROWS) {
      const cmdEl = form["engine_override_cmd_" + k];
      const argsEl = form["engine_override_args_" + k];
      const envEl = form["engine_override_env_" + k];
      const detEl = form["engine_override_detect_" + k];
      const validateRow = (announce) => {
        const cmdVal = String(cmdEl?.value || "").trim();
        const hasExtra = !!(String(argsEl?.value || "").trim() || String(envEl?.value || "").trim());
        let cmdErr = validateOverrideCommandInput(cmdVal);
        if (!cmdErr && !cmdVal && hasExtra) {
          cmdErr = tx("set.engineOverrideCmdRequired", "配置参数或环境变量时请先填写启动命令");
        }
        const envErr = parseOverrideEnvLines(envEl?.value || "").error;
        if (announce || !cmdErr) syncOverrideFieldError(cmdEl, cmdErr);
        if (announce || !envErr) syncOverrideFieldError(envEl, envErr);
        return !cmdErr && !envErr;
      };
      for (const el of [cmdEl, argsEl, envEl, detEl]) {
        if (!el) continue;
        el.addEventListener("input", () => {
          if (validateRow(false)) saver.schedule(600);
        });
        el.addEventListener("blur", () => {
          if (validateRow(true)) saver.flush();
        });
        if (el.tagName === "INPUT") {
          const elIme = trackIME(el);
          el.addEventListener("keydown", (e) => {
            if (e.key === "Enter") {
              if (isIMEComposing(e, elIme)) return;
              if (isPostCompositionSafariEnter(e, elIme)) { e.preventDefault(); return; }
              e.preventDefault();
              if (validateRow(true)) saver.flush();
            }
          });
        }
      }
    }
    form.querySelector('[data-act="plugins-reload"]')?.addEventListener("click", async (e) => {
      const btn = e.currentTarget;
      btn.disabled = true;
      try {
        await loadAgentPlugins("", true);
        __S.chpEnginesLoaded = false;
        const box = form.querySelector("#eng-plugins-box");
        if (box) box.innerHTML = localPluginsListHTML();
        if (form.router_kind) {
          const cur = form.router_kind.value;
          form.router_kind.innerHTML = settingsRouterKindOptsHTML(cur);
          syncPick(form.router_kind);
        }
        fillRouterFallback(form);
        if (form.worker_kind) {
          const cur = form.worker_kind.value;
          const wm = form.worker_machine?.value || "";
          if (wm) await loadAgentPlugins(wm, true);
          form.worker_kind.innerHTML = settingsWorkerKindOptsHTML(cur, wm);
          syncPick(form.worker_kind);
        }
        const ab = $("#auto-body");
        if (ab && autoCache.settings?.data && ab._renderedTab === "settings") {
          ab._settingsPlgSig = computeSettingsPlgSig(autoCache.settings.data);
        }
        renderTarget(true);
        toast(tx("set.enginePluginReloaded", "已刷新本地引擎列表"));
      } finally {
        btn.disabled = false;
      }
    });
  }

  const ROUTINE_DAYS = [
    ["mon", "timer.weekdayMon", "周一"], ["tue", "timer.weekdayTue", "周二"], ["wed", "timer.weekdayWed", "周三"],
    ["thu", "timer.weekdayThu", "周四"], ["fri", "timer.weekdayFri", "周五"], ["sat", "timer.weekdaySat", "周六"], ["sun", "timer.weekdaySun", "周日"],
  ];

  function isEligibleDefaultWebPlugin(p) {
    if (!p || p.readonly || !p.id) return false;
    return Boolean(parseSafePluginProxyUrl(p.web_proxy_url));
  }

  function settingsDefaultWebPluginOptsHTML(curVal) {
    const cur = String(curVal || "").trim().toLowerCase();
    const list = Array.isArray(__S.pluginsPayload?.plugins) ? __S.pluginsPayload.plugins.filter(isEligibleDefaultWebPlugin) : [];
    const opts = [`<option value="" ${!cur ? "selected" : ""}>${esc(tx("set.defaultWebPluginNative", "原生 Collie 界面（默认）"))}</option>`];
    let seenCur = !cur;
    for (const p of list) {
      if (p.id === cur) seenCur = true;
      const proxyPath = parseSafePluginProxyUrl(p.web_proxy_url);
      const stLbl = pluginStateLabel(p);
      const sub = proxyPath ? `${stLbl} · ${proxyPath}` : stLbl;
      const label = p.name && p.name !== p.id ? `${p.name} (${p.id})` : p.id;
      opts.push(`<option value="${esc(p.id)}" data-sub="${esc(sub)}" ${p.id === cur ? "selected" : ""}>${esc(label)}</option>`);
    }
    if (!seenCur && cur) {
      opts.push(`<option value="${esc(cur)}" selected>${esc(tx("set.defaultWebPluginUnavailable", "{id}（当前不可用）", { id: cur }))}</option>`);
    }
    return opts.join("");
  }

  function settingsRouterKindOptsHTML(v) {
    const cur = v === "oh-my-pi" ? "omp" : v === "cursor-agent" ? "cursor" : v;
    const builtins = [["claude", "Claude", "claude"], ["codex", "Codex", "codex"], ["antigravity", "Antigravity", "agy"], ["cursor", "Cursor", "cursor"], ["pi", "Pi", "pi"], ["omp", "Oh My Pi", "omp"]];
    const plugins = standalonePluginsFor("").filter((p) => p.installed || p.id === cur);
    const out = builtins.map(([k, l, g]) => `<option value="${k}" data-glyph="${g}" ${cur === k ? "selected" : ""}>${l}</option>`);
    for (const p of plugins) {
      out.push(`<option value="${esc(p.id)}" data-glyph="${esc(pluginGlyphKey(p))}" ${cur === p.id ? "selected" : ""}>${esc(p.label || p.id)}</option>`);
    }
    return out.join("");
  }
  function settingsWorkerKindOptsHTML(v, machine = "") {
    const cur = v === "oh-my-pi" ? "omp" : v === "cursor-agent" ? "cursor" : v;
    const builtins = [["claude", "Claude", "claude"], ["codex", "Codex", "codex"], ["windows-codex", "Windows Codex", "windows-codex"], ["antigravity", "Antigravity", "agy"], ["doubao", "Doubao", "doubao"], ["cursor", "Cursor", "cursor"], ["pi", "Pi", "pi"], ["omp", "Oh My Pi", "omp"]];
    const plugins = standalonePluginsFor(machine || "");
    const out = builtins.map(([k, l, g]) => `<option value="${k}" data-glyph="${g}" ${cur === k ? "selected" : ""}>${l}</option>`);
    for (const p of plugins) {
      out.push(`<option value="${esc(p.id)}" data-glyph="${esc(pluginGlyphKey(p))}" ${cur === p.id ? "selected" : ""}>${esc(p.label || p.id)}</option>`);
    }
    if (cur && !builtins.some(([k]) => k === cur) && !plugins.some((p) => p.id === cur)) {
      out.push(`<option value="${esc(cur)}" data-glyph="plugin" selected>${esc(pluginLabelOf(cur))}</option>`);
    }
    return out.join("");
  }
  function engineOverridesSectionHTML(s) {
    const ovMap = (s && s.engine_overrides && typeof s.engine_overrides === "object") ? s.engine_overrides : {};
    const rows = ENGINE_OVERRIDE_ROWS.map(([k, label, defaultCmd]) => {
      const ov = ovMap[k] || {};
      const fileOv = builtinFileOverrideFor(k, "");
      const cmdVal = ov.command || "";
      const argsVal = Array.isArray(ov.args) ? ov.args.join(" ") : "";
      const envVal = formatOverrideEnvLines(ov.env);
      const detVal = ov.detect_as || "";
      const hasAdv = !!(argsVal || envVal || detVal);
      const badge = cmdVal
        ? `<span class="eng-ov-badge is-custom">${esc(tx("set.engineOverrideCustomTag", "已覆盖"))}</span>`
        : (fileOv ? `<span class="eng-ov-badge">${esc(tx("set.engineOverrideFileTag", "文件：{file}", { file: fileOv.source_file || (k + ".json") }))}</span>` : `<span class="eng-ov-badge">${esc(tx("common.default", "默认"))}</span>`);
      const ph = fileOv
        ? tx("set.engineOverrideFilePh", "当前由文件覆盖：{cmd}（输入可在此接管）", { cmd: fileOv.command })
        : defaultCmd;
      return `<div class="eng-ov-row">
        <div class="eng-ov-main">
          <div class="eng-ov-label-row">
            <label for="eng-ov-cmd-${k}">${esc(label)}</label>
            ${badge}
          </div>
          <input id="eng-ov-cmd-${k}" name="engine_override_cmd_${k}" type="text" class="mono" value="${esc(cmdVal)}" placeholder="${esc(ph)}" aria-invalid="false" data-error="eng-ov-err-${k}" autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false">
          <small id="eng-ov-err-${k}" class="eng-ov-err" hidden></small>
        </div>
        <details class="set-adv eng-ov-adv"${hasAdv ? " open" : ""}>
          <summary>${esc(tx("set.engineOverrideAdv", "参数与环境变量"))}</summary>
          <div class="eng-ov-adv-grid">
            <label for="eng-ov-args-${k}">${esc(tx("set.engineOverrideArgs", "固定参数"))}
              <input id="eng-ov-args-${k}" name="engine_override_args_${k}" type="text" class="mono" value="${esc(argsVal)}" placeholder="${esc(tx("set.engineOverrideArgsPh", "例如 --profile team"))}" autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false">
            </label>
            <label for="eng-ov-detect-${k}">${esc(tx("set.engineOverrideDetect", "识别提示 (HERDR_AGENT)"))}
              <input id="eng-ov-detect-${k}" name="engine_override_detect_${k}" type="text" class="mono" value="${esc(detVal)}" placeholder="${esc(tx("set.engineOverrideDetectPh", "默认 {kind}，填 none 关闭", { kind: k }))}" autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false">
            </label>
            <label class="eng-ov-env-field" for="eng-ov-env-${k}">${esc(tx("set.engineOverrideEnv", "环境变量（每行 KEY=VALUE）"))}
              <textarea id="eng-ov-env-${k}" name="engine_override_env_${k}" rows="2" class="mono" placeholder="API_GATEWAY_URL=https://gateway.example.com" aria-invalid="false" data-error="eng-ov-env-err-${k}" autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false">${esc(envVal)}</textarea>
              <small id="eng-ov-env-err-${k}" class="eng-ov-err" hidden></small>
            </label>
          </div>
        </details>
      </div>`;
    }).join("");
    const rec = pluginCatalogByMachine.get("") || { dir: "~/.collie/agents" };
    return `<section class="card set-sec" data-engine-plugins-sec>
        <header>
          <div class="set-head-row">
            <h4>${esc(tx("set.enginesTitle", "本地引擎与命令覆盖"))}</h4>
            <button type="button" class="btn small set-restart-btn" data-act="plugins-reload">${esc(tx("set.enginePluginReload", "刷新"))}</button>
          </div>
          <p>${esc(tx("set.enginesDesc", "为内置引擎指定自定义启动命令或包装脚本，并查看本机已加载的外部插件引擎。"))}</p>
        </header>
        <div class="eng-subsec">
          <div class="eng-subsec-title">${esc(tx("set.engineOverridesTitle", "内置引擎命令覆盖"))}</div>
          <div class="eng-ov-list">${rows}</div>
        </div>
        <div class="eng-subsec eng-subsec-plugins">
          <div class="eng-subsec-head">
            <span class="eng-subsec-title">${esc(tx("set.enginePluginsTitle", "已加载的本地插件"))}</span>
            <code class="eng-dir-pill">${esc(rec.dir || "~/.collie/agents")}</code>
          </div>
          <div id="eng-plugins-box">${localPluginsListHTML()}</div>
        </div>
      </section>`;
  }

  function settingsCoreSectionsHTML(r) {
    const s = r.settings;
    __S.latestSettingsBase = s;
    const routerKindOpts = (v) => settingsRouterKindOptsHTML(v);
    const workerKindOpts = (v) => settingsWorkerKindOptsHTML(v, s.worker_machine || "");
    const modelPick = (who, kind, model, effort) => {
      const hideEff = kind === "cursor" || kind === "cursor-agent" || ((kind === "antigravity" || kind === "agy") && agyRejectsEffort(model)) || ((kind === "pi" || kind === "omp" || kind === "oh-my-pi") && PI_THINKING_SUFFIX_RE.test((model || "").trim()));
      const eff = hideEff ? "" : (effort || "");
      return `
          <label>${esc(tx("set.model", "模型"))}<select name="${who}_model" data-title="${esc(tx("set.model", "模型"))}" data-value="${esc(model || "")}"><option value="${esc(model || "")}" selected>${esc(model ? (friendlyModelDisplay(model, { kind, keepEffortInName: true }).name || model) : tx("common.default", "默认"))}</option></select></label>
          <label${hideEff ? " hidden" : ""}>${esc(tx("effort.title", "思考强度"))}<select name="${who}_effort" data-pick="compact" data-title="${esc(tx("effort.title", "思考强度"))}" data-value="${esc(eff)}"${hideEff ? " hidden disabled" : ""}><option value="${esc(eff)}" selected>${esc(EFFORT_LABEL[eff] || eff || tx("common.default", "默认"))}</option></select></label>`;
    };
    const localMs = (__S.state.machines || []).filter((m) => !m.hub);
    const many = localMs.length > 1;
    const cwdDisp = tildeForMachine(s.worker_cwd, s.worker_machine || "");
    return {
      routerAndWorker: `
      <section class="card set-sec">
        <header>
          <div class="set-head-row">
            <h4>${esc(tx("set.routerTitle", "Collie 自己"))}</h4>
            <button type="button" class="btn small set-restart-btn" data-act="router-restart" title="${esc(tx("set.routerRestartTitle", "手动重启 Collie（保留记忆与排队消息）"))}">${esc(tx("collie.menuRestart", "重启 Collie"))}</button>
          </div>
          <p>${esc(tx("set.routerDesc", "负责理解、分派与回复，选轻量快速的模型即可。"))}</p>
        </header>
        <div class="set-grid three">
          <label>Agent<select name="router_kind" data-title="${esc(tx("set.routerKindTitle", "Collie 自己用的 agent"))}">${routerKindOpts(s.router_kind)}</select></label>
          ${modelPick("router", s.router_kind, s.router_model, s.router_effort)}
        </div>
        ${routerFallbackFieldHTML(s)}
        <details class="set-adv" ${(s.router_args || []).length ? "open" : ""}><summary>${esc(tx("set.moreArgs", "更多启动参数"))}</summary>
          <label><input name="router_args" class="mono" value="${esc((s.router_args || []).join(" "))}" placeholder="${esc(tx("set.argsPh", "例如 --permission-mode plan"))}" autocorrect="off" autocapitalize="off" spellcheck="false"><small>${tx("set.argsHelpHtml", "原样加在启动命令后面；工作目录 <code>{dir}</code>", { dir: esc(tilde(r.router_dir)) })}</small></label>
        </details>
      </section>

      <section class="card set-sec">
        <header><h4>${esc(tx("set.workerTitle", "派活默认"))}</h4><p>${esc(tx("set.workerDesc", "未特别指定时的默认兜底配置。"))}</p></header>
        <div class="set-grid three">
          <label>Agent<select name="worker_kind" data-title="${esc(tx("set.workerKindTitle", "派活默认用"))}">${workerKindOpts(s.worker_kind)}</select></label>
          ${modelPick("worker", s.worker_kind, s.worker_model, s.worker_effort)}
        </div>
        <div class="set-grid three">
          ${many ? `<label>${esc(tx("set.machine", "电脑"))}<select name="worker_machine" data-title="${esc(tx("set.machineTitle", "派活默认在哪台电脑"))}">${localMs.map((m) => { const alias = String(m.alias || "").trim(); const raw = String(m.name || "").trim(); const sub = alias && raw && raw !== alias ? raw : ""; const suffix = m.local ? tx("common.hubSuffix", "（hub）") : m.online ? "" : tx("common.offlineSuffix", "（离线）"); return `<option value="${esc(m.id)}" data-dot="${m.local || m.online ? "online" : "offline"}"${sub ? ` data-sub="${esc(sub)}"` : ""} ${m.id === (s.worker_machine || "") ? "selected" : ""}>${esc(machineDisplay(m))}${esc(suffix)}</option>`; }).join("")}</select></label>` : ""}
          <label class="${many ? "span2" : "span3"}">${esc(tx("set.cwd", "目录"))}<input name="worker_cwd" class="mono" value="${esc(cwdDisp)}" placeholder="${esc(tx("set.cwdPh", "~ 或输入任意目录路径"))}" autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false"></label>
        </div>
        <p class="int-set-note set-worker-chat-hint">${esc(tx("set.workerChatHint", "不同任务想用不同模型？直接在对话里告诉 Collie，说一遍就能记住。"))}</p>
      </section>

      ${engineOverridesSectionHTML(s)}

      <section class="card set-sec">
        <header><h4>${esc(tx("set.memSecTitle", "记忆与会话"))}</h4><p>${esc(tx("set.memSecDesc", "对话超限时自动交接新会话，夜间自动整理记忆。"))}</p></header>
        <div class="set-grid">
          <label>${esc(tx("set.rotateLabel", "上下文用到多少时换新会话"))}<select name="rotate_pct" data-pick="compact" data-title="${esc(tx("set.rotateLabel", "上下文用到多少时换新会话"))}">${(() => { const cur = s.rotate_pct || 75; const opts = [50, 60, 70, 75, 80]; if (cur > 0 && !opts.includes(cur)) { opts.push(cur); opts.sort((a, b) => a - b); } opts.push(-1); return opts.map((p) => `<option value="${p}" ${cur === p ? "selected" : ""}>${p < 0 ? esc(tx("common.never", "从不")) : p + "%"}</option>`).join(""); })()}</select><small>${esc(tx("set.rotateHelp", "窗口大小按当前模型动态计算"))}</small></label>
          <label>${esc(tx("set.dreamLabel", "每晚做梦"))}<select name="dream_at" data-pick="compact" data-title="${esc(tx("set.dreamLabel", "每晚做梦"))}">${["02:00", "04:00", "06:00", "off"].map((t) => `<option value="${t}" ${(s.dream_at || "04:00") === t ? "selected" : ""}>${t === "off" ? esc(tx("common.off", "不做")) : t}</option>`).join("")}</select><small>${esc(tx("set.dreamHelp", "当天没有新对话就跳过"))}</small></label>
        </div>
        <p class="int-set-note set-routines-moved">${tx("set.routinesMovedNoteHtml", '每日晨报、每周复盘、滞留事项轻提醒、主动参谋已统一到 <button type="button" data-go-tab="timers">自动化 → 定时</button> 的「推荐定时」分区。')}</p>
        <div class="set-mem-io">
          <div class="set-mem-io-copy">
            <span class="set-mem-io-title">${esc(tx("set.memBackupTitle", "记忆备份与迁移"))}</span>
            <small>${tx("set.memBackupDescHtml", "打包下载全部 <code>.md</code> 记忆，或从 <code>.zip</code> 备份恢复；导入前会自动备份当前记忆。")}</small>
          </div>
          <div class="set-mem-io-acts">
            <button type="button" class="btn small" data-act="mem-export">${esc(tx("set.memExport", "导出记忆"))}</button>
            <button type="button" class="btn small" data-act="mem-import">${esc(tx("set.memImport", "导入记忆"))}</button>
          </div>
        </div>
      </section>`,
      notify: `
      <section class="card set-sec">
        <header><h4>${esc(tx("set.notifyTitle", "通知"))}</h4></header>
        <div class="set-grid">
          <label>${esc(tx("set.notifyWhenLabel", "什么时候推送"))}<select name="notify_level" data-pick="compact" data-title="${esc(tx("set.notifyWhenLabel", "什么时候推送"))}"><option value="quiet" ${s.notify_level === "quiet" ? "selected" : ""} data-sub="${esc(tx("set.notifyQuietSub", "卡住、要你确认、出错"))}">${esc(tx("set.notifyQuiet", "只在需要你时"))}</option><option value="normal" ${s.notify_level === "normal" ? "selected" : ""} data-sub="${esc(tx("set.notifyNormalSub", "外加 Collie 的回复，比如做完事的汇报"))}">${esc(tx("set.notifyNormal", "也推送 Collie 的回复"))}</option></select><small>${esc(tx("set.notifyWhenHelp", "你正开着 Collie 的网页时不推"))}</small></label>
        </div>
        <p class="int-set-note set-notify-channels">${tx("set.notifyChannelsNoteHtml", '飞书 / Webhook 推送渠道统一在 <button type="button" data-go-tab="integrations" data-go-adv="1">自动化 → 接入</button> 的「自定义通知与本地脚本（高级）」中管理。')}</p>
      </section>`,
      other: `
      <section class="card set-sec">
        <header><h4>${esc(tx("set.otherTitle", "其他"))}</h4></header>
        <div class="set-grid">
          <label>${esc(tx("set.replyChars", "聊天回复长度"))}<input name="reply_chars" type="number" min="0" step="20" value="${s.reply_chars > 0 ? s.reply_chars : 0}"><small>${esc(tx("set.replyCharsHelp", "0 表示不设上限（默认简洁，要求详述时自动展开）"))}</small></label>
          <label>${esc(tx("set.stallMins", "多久没进展算卡住"))}<input name="stall_minutes" type="number" min="0" value="${s.stall_minutes}"><small>${esc(tx("set.stallMinsHelp", "分钟；0 表示不检查"))}</small></label>
          <label class="span2">${esc(tx("set.defaultWebPluginLabel", "默认 Web 插件首页"))}<select name="default_web_plugin" data-title="${esc(tx("set.defaultWebPluginLabel", "默认 Web 插件首页"))}">${settingsDefaultWebPluginOptsHTML(s.default_web_plugin)}</select><small>${tx("set.defaultWebPluginHelpHtml", "已登录访问 <code>/</code> 时自动跳转至所选插件；选为默认首页会在 Hub 启动时自动拉起该服务；插件停止或不可达时自动回退原生界面，随时可访问 <code>/?native=1</code> 直达原生首页。")}</small></label>
        </div>
        <label class="check"><input type="checkbox" name="bypass" ${s.ask_permissions ? "" : "checked"}> ${esc(tx("set.bypassLabel", "跳过权限确认：自动执行命令与改文件（新会话与新派 agent 生效）"))}</label>
        <label class="check"><input type="checkbox" name="paused" ${s.paused ? "checked" : ""}> ${esc(tx("set.pausedLabel", "暂停投递：事件照收，先不交给 agent"))}</label>
      </section>`,
    };
  }
  function settingsCollieHTML(r) {
    const parts = settingsCoreSectionsHTML(r);
    return `<form class="settings" id="prefs-settings-form">
      <span class="set-save-state" role="status" aria-live="polite" hidden></span>
      ${parts.routerAndWorker}
      ${parts.other}
      <details class="card set-sec prefs-maint-card">
        <summary>${esc(tx("collie.head.maintFold", "排障与维护"))}</summary>
        <div class="prefs-maint-acts">
          <button type="button" class="btn small" data-act="router-open">${esc(tx("collie.menuRouterTerm", "查看 Collie 的终端"))}</button>
          <button type="button" class="btn small" data-act="router-restart">${esc(tx("collie.menuRestart", "重启 Collie"))}</button>
          <button type="button" class="btn small" data-act="quota">${esc(tx("collie.menuQuota", "订阅额度"))}</button>
        </div>
      </details>
    </form>`;
  }
  function settingsHTML(r) {
    const parts = settingsCoreSectionsHTML(r);
    return `<form class="settings" id="settings-form">
      <span class="set-save-state" id="settings-save-state" role="status" aria-live="polite" hidden></span>
      ${parts.routerAndWorker}
      ${parts.notify}
      ${parts.other}
      <p class="panel-intro">${tx("set.localPrefsHintHtml", '界面语言、主题、通知渠道与设备连接已统一收进 <a href="#/prefs">设置</a>。')}</p>
    </form>`;
  }

  $("#auto-body").addEventListener("toggle", (e) => {
    const d = e.target;
    if (!d || d.tagName !== "DETAILS") return;
    if (d.id === "tm-rec-fold") {
      __S.recommendedFoldOpen = !!d.open;
      return;
    }
    if (d.id === "routine-proactive-extra") {
      proactiveExtraOpen = !!d.open;
      return;
    }
    if (d.hasAttribute("data-tm-runs-key")) {
      const rk = d.dataset?.tmRunsKey;
      if (rk) {
        if (d.open) timerRunsOpen.add(rk);
        else timerRunsOpen.delete(rk);
      }
      return;
    }
    if (!d.open) return;
    if (d.classList.contains("mem-done") && d.hasAttribute("data-done-lazy")) {
      loadMoreDoneMemory(d, { reset: true });
      return;
    }
    if (d.classList.contains("mem-fold")) {
      hydrateMemoryFold(d);
      return;
    }
    if (d.hasAttribute("data-ended-timers") && d.hasAttribute("data-ended-lazy")) {
      loadMoreEndedTimers(d, { reset: true });
      return;
    }
    if (d.id === "int-adv-fold") {
      loadLarkStatus("#int-adv-lark-who", "integrations", false);
    }
  }, true);

  $("#auto-body").addEventListener("submit", async (e) => {
    e.preventDefault();
    const f = e.target;
    try {
      if (f.classList.contains("mem-edit")) {
        const path = f.closest("[data-path]").dataset.path;
        const text = f.text.value;
        await api("/api/super/memory", { body: { path, text } });
        const byteSize = typeof Blob === "function" ? new Blob([text]).size : text.length;
        memFileCache.set(path, { text, size: byteSize, mod: new Date().toISOString(), title: memTitleFromText(text), preview: memFirstLine(text, "") });
        __S.memEditing = false;
        $("#auto-body")._memSig = "";
        toast(tx("common.saved", "已保存"));
        loadAuto();
      } else if (f.id === "settings-form") {
        f._autoSave?.flush();
      }
    } catch (err) { toast(err.message, "attn"); }
  });

  $("#auto-body").addEventListener("change", async (e) => {
    const recRoot = e.target.closest?.("#tm-recommended");
    if (recRoot && RECOMMENDED_ROUTINE_NAMES.has(e.target.name)) {
      if (e.target.type === "checkbox" && e.target.classList.contains("set-switch")) {
        e.target.closest(".set-routine-row")?.classList.toggle("is-on", e.target.checked);
      }
      syncRecommendedSummaryMeta(recRoot);
      syncProactiveMeta(recRoot);
      scheduleRecommendedSave(recRoot, e.target.name);
      return;
    }
    if (e.target.id === "inbox-thread-filter") {
      selectInboxThread(e.target.value);
      return;
    }
    if (e.target.id === "inbox-sub-add") {
      const worker = e.target.value, thread = e.target.dataset.thread;
      if (!worker || !thread) return;
      try {
        await api("/api/super/subscribe", { body: { worker, thread, off: false } });
        const threadLabel = formatThreadSourceLabel(thread, buildInboxThreadFormatCtx(autoCache.inbox?.triggers, autoCache.inbox?.threads));
        toast(tx("inbox.subbedToast", "已订阅 {worker} → {thread}", { worker, thread: threadLabel }));
        $("#auto-body")._inboxRendered = false;
        loadAuto();
      } catch (err) { toast(err.message, "attn"); }
    }
  });

  // Debounced auto-save when typing custom proactive check-in prompt copy.
  $("#auto-body").addEventListener("input", (e) => {
    if (e.target?.name !== "proactive_checkin_prompt") return;
    const recRoot = e.target.closest?.("#tm-recommended");
    if (!recRoot) return;
    syncProactiveMeta(recRoot);
    scheduleRecommendedSave(recRoot, e.target.name, 600);
  });

  // Empty time fields fall back to routine default clock.
  $("#auto-body").addEventListener("focusout", (e) => {
    const el = e.target;
    if (!el || el.classList?.contains("set-routine-time") !== true) return;
    const root = el.closest?.("#tm-recommended");
    if (!root) return;
    if (!el.value) {
      el.value = RECOMMENDED_TIME_FALLBACK[el.name] || "09:00";
      syncProactiveMeta(root);
      scheduleRecommendedSave(root, el.name);
    }
  });

  $("#auto-body").addEventListener("click", async (e) => {
    const wkLink = e.target.closest('.mem-crew a, a[data-open-worker], a[href^="#/w/"], a[href^="#/p/"], a[href^="#/h/"]');
    if (wkLink && openWorkerFromLink(wkLink, e, "", { allowAnyView: true })) return;
    const inboxBtn = e.target.closest("button[data-inbox-toggle]");
    if (inboxBtn) {
      const row = inboxBtn.closest(".inbox-row");
      if (row) toggleInboxRow(row, inboxBtn.dataset.inboxToggle, { animate: true });
      return;
    }
    const inboxText = e.target.closest(".inbox-row.is-expandable .inbox-text");
    if (inboxText) {
      if (e.target.closest("a, button, input, select, textarea, summary, label")) return;
      if (String(window.getSelection?.()?.toString() || "").length > 0) return;
      const row = inboxText.closest(".inbox-row");
      if (row?.dataset.inboxId) toggleInboxRow(row, row.dataset.inboxId, { animate: true });
      return;
    }
    const t = e.target.closest("button");
    if (!t) return;
    if (t.dataset.goTab) {
      __S.autoTab = normalizeAutoTab(t.dataset.goTab);
      store.set("autoTab", __S.autoTab);
      if (location.hash.startsWith("#/auto?")) replaceHash("#/auto");
      openAuto();
      // Expand and hydrate advanced notifications on Settings jump.
      if (t.dataset.goAdv) {
        const openAdvFold = (tries) => {
          const d = $("#int-adv-fold");
          if (d) {
            d.open = true;
            loadLarkStatus("#int-adv-lark-who", "integrations", false);
          } else if (tries < 25) {
            setTimeout(() => openAdvFold(tries + 1), 100);
          }
        };
        setTimeout(() => openAdvFold(0), 0);
      }
      return;
    }
    if (t.hasAttribute("data-int-cli-hint")) {
      openCliGuideModal();
      return;
    }
    if (t.hasAttribute("data-plugin-install-open")) {
      openPluginInstallModal();
      return;
    }
    if (t.hasAttribute("data-plugin-safe-auto-update")) {
      togglePluginSafeAutoUpdate(t);
      return;
    }
    if (t.hasAttribute("data-plugin-check-updates")) {
      checkAllPluginUpdates();
      return;
    }
    if (t.hasAttribute("data-plugin-update-all")) {
      if (t.getAttribute("aria-disabled") === "true" || t.disabled) return;
      openPluginBatchUpdateModal();
      return;
    }
    if (t.dataset.pluginOpen) {
      openPluginModal(t.dataset.pluginOpen, "overview");
      return;
    }
    if (t.dataset.pluginToggle) {
      e.stopPropagation();
      togglePluginCard(t.dataset.pluginToggle, t);
      return;
    }
    if (t.hasAttribute("data-copy-hook-ai")) {
      const hookOrigin = resolveHookOrigin(__S.intPayload || autoCache.integrations?.intData);
      const prompt = tx("int.advScriptPrompt", "帮我把本地脚本 / CI 事件接入 Collie Webhook（密钥通过环境变量 COLLIE_HOOK_KEY 注入）：POST {origin}/hooks/<source>?key=$COLLIE_HOOK_KEY", { origin: hookOrigin });
      const ok = await copyText(prompt);
      toast(ok ? tx("int.advScriptPromptCopied", "已复制 AI 接入提示词（密钥已用占位符保护）") : tx("common.copyFailed", "复制失败"), ok ? "" : "attn");
      return;
    }
    if (t.hasAttribute("data-peer-ov-toggle")) {
      const pr = __S.peersPayload || autoCache.integrations?.peersData;
      const list = Array.isArray(pr?.peers) ? pr.peers : [];
      peerOvExpanded = !peerOvExpanded;
      const ov = peerOverviewState(list);
      const card = t.closest(".peer-ov-card");
      const ul = card?.querySelector(".peer-ov-list");
      if (ul) { ul.innerHTML = peerOverviewRowsHTML(ov.shown, peerCardSummary(pr)); gmIn(ul, "is-gm-swap"); }
      if (!ov.canCollapse) {
        t.remove();
      } else {
        t.setAttribute("aria-expanded", ov.expanded ? "true" : "false");
        const lbl = t.querySelector(".peer-ov-toggle-txt");
        if (lbl) lbl.textContent = peerOverviewToggleLabel(ov.expanded, ov.hiddenCount);
      }
      return;
    }
    if (t.dataset.peerOvRepairCmd) {
      copyMyPeerInviteForRepair(t.dataset.peerName || "", t, null, { mode: "command" });
      return;
    }
    if (t.dataset.peerOvRepair) {
      copyMyPeerInviteForRepair(t.dataset.peerName || "", t, null);
      return;
    }
    if (t.dataset.peerOpenHistory) {
      openPeerHistoryModal(t.dataset.peerOpenHistory);
      return;
    }
    if (t.dataset.peerSearch) {
      searchPeerInChat(t.dataset.peerSearch);
      return;
    }
    if (t.dataset.peerOpen) {
      openPeerModal(t.dataset.peerOpen);
      return;
    }
    if (t.hasAttribute("data-peer-global-toggle")) {
      e.stopPropagation();
      const next = t.getAttribute("aria-checked") !== "true";
      gmSw(t, next, 1);
      try {
        const resp = await api("/api/super/peers/settings", { body: { enabled: next } });
        toast(next ? tx("peer.globalEnabledToast", "已开启狗友收件箱") : tx("peer.globalPausedToast", "已暂停接收全部狗友来信"));
        await loadAuto();
        // First enable with auto seed: open Collie card tab and focus name.
        if (next && resp?.name_auto === true) {
          openPeerModal("card", { focusName: true, refresh: true });
        }
      } catch (err) { gmSw(t, !next, 0); toast(err.message, "attn"); }
      return;
    }
    if (t.dataset.intOpen) {
      openIntModal(t.dataset.intOpen);
      return;
    }
    if (t.dataset.intToggle) {
      e.stopPropagation();
      const kind = t.dataset.intToggle;
      const item = (__S.intPayload?.integrations || []).find((x) => x.kind === kind);
      if (!item) return;
      if (!item.enabled && !item.configured) {
        openIntModal(kind);
        toast(tx("int.needConfigFirst", "请先完成必要配置再开启"));
        return;
      }
      const next = !item.enabled;
      gmSw(t, next, 1);
      try {
        await api(`/api/super/integrations/${encodeURIComponent(kind)}`, { body: { enabled: next } });
        toast(next ? tx("int.enabledToast", "已开启 {name}", { name: locInt(item.name) }) : tx("int.pausedToast", "已暂停 {name}", { name: locInt(item.name) }));
        await loadAuto();
      } catch (err) { gmSw(t, !next, 0); toast(err.message, "attn"); }
      return;
    }
    if (t.hasAttribute("data-int-adv-save")) {
      const url = ($("#int-adv-webhook")?.value || "").trim();
      try {
        const res = await patchHubSettings({ notify_webhook: url });
        cacheSettingsData(res, true);
        toast(url ? tx("int.advWebhookSaved", "已保存通用单向推送地址") : tx("int.advWebhookCleared", "已清空通用单向推送地址"));
        loadAuto();
      } catch (err) { toast(err.message, "attn"); }
      return;
    }
    if (t.hasAttribute("data-int-adv-test")) {
      const url = ($("#int-adv-webhook")?.value || "").trim();
      if (!url) { toast(tx("int.advWebhookEmptyErr", "请先填写推送地址再测试"), "attn"); $("#int-adv-webhook")?.focus(); return; }
      t.disabled = true;
      try {
        const res = await api("/api/super/notify/test", { body: { url } });
        toast(res.message || tx("int.advWebhookTestSent", "测试提醒已发送"));
      } catch (err) { toast(err.message, "attn"); }
      finally { t.disabled = false; }
      return;
    }
    if (t.hasAttribute("data-int-adv-lark")) {
      const next = t.getAttribute("aria-checked") !== "true";
      gmSw(t, next, 1);
      try {
        const res = await patchHubSettings({ notify_lark: next });
        cacheSettingsData(res, true);
        toast(next ? tx("int.advLarkOn", "已开启本机 lark-cli 兜底提醒") : tx("int.advLarkOff", "已关闭本机 lark-cli 兜底提醒"));
        await loadAuto();
      } catch (err) { gmSw(t, !next, 0); toast(err.message, "attn"); }
      return;
    }
    if (t.hasAttribute("data-int-adv-always")) {
      const next = t.getAttribute("aria-checked") !== "true";
      gmSw(t, next, 1);
      try {
        const res = await patchHubSettings({ always_notify: next });
        cacheSettingsData(res, true);
        toast(next ? tx("int.advAlwaysOn", "已开启始终推送") : tx("int.advAlwaysOff", "已关闭始终推送"));
        await loadAuto();
      } catch (err) { gmSw(t, !next, 0); toast(err.message, "attn"); }
      return;
    }
    if (t.dataset.unsubWorker && t.dataset.unsubThread) {
      try {
        await api("/api/super/subscribe", { body: { worker: t.dataset.unsubWorker, thread: t.dataset.unsubThread, off: true } });
        toast(tx("inbox.unsubbedToast", "已取消 {worker} 订阅", { worker: t.dataset.unsubWorker }));
        loadAuto();
      } catch (err) { toast(err.message, "attn"); }
      return;
    }
    if (t.dataset.act === "mem-done-more") {
      const box = t.closest("details.mem-done");
      if (box) loadMoreDoneMemory(box, { reset: false });
      return;
    }
    if (t.dataset.act === "mem-task-state") {
      const path = t.dataset.path || t.closest?.("[data-path]")?.dataset?.path || "";
      const state = t.dataset.targetState || "";
      if (!path || (state !== "active" && state !== "done") || t.disabled) return;
      t.disabled = true;
      try {
        const res = await api("/api/super/memory/task-state", { body: { path, state } });
        const nextPath = res?.path || path;
        memFileCache.delete(path);
        if (nextPath !== path) memFileCache.delete(nextPath);
        if (memDoneState.loaded) {
          if (state === "active") {
            const beforeLen = memDoneState.files.length;
            memDoneState.files = memDoneState.files.filter((x) => x.name !== path);
            if (memDoneState.files.length < beforeLen) {
              memDoneState.total = Math.max(memDoneState.files.length, (Number(memDoneState.total) || 1) - 1);
            }
            if (memDoneState.total <= 0) {
              memDoneState.loaded = false;
              memDoneState.hasMore = false;
            }
          }
          memDoneState.version = "";
        }
        if (__S.memSearchRemote && Array.isArray(__S.memSearchRemote.files)) {
          const hitFile = __S.memSearchRemote.files.find((x) => x.name === path);
          if (hitFile) {
            hitFile.name = nextPath;
            hitFile.mod = new Date().toISOString();
          }
        }
        const autoBody = $("#auto-body");
        if (autoBody) autoBody._memSig = "";
        const nextLabel = nextPath.replace(/^tasks\/(?:done\/)?/, "");
        if (state === "active") {
          toast(res?.renamed
            ? tx("mem.taskRestoredRenamedToast", "已恢复到进行中（重命名为 {name}）", { name: nextLabel })
            : tx("mem.taskRestoredToast", "已恢复到进行中"));
        } else {
          toast(res?.renamed
            ? tx("mem.taskArchivedRenamedToast", "已归档（重命名为 {name}）", { name: nextLabel })
            : tx("mem.taskArchivedToast", "已归档到已结束"));
        }
        await loadAuto();
        if (typeof loadNotebook === "function") loadNotebook(true);
      } catch (err) {
        t.disabled = false;
        toast(err?.message || tx("mem.taskMoveFailed", "切换任务状态失败"), "attn");
      }
      return;
    }
    if (t.dataset.act === "timers-ended-more") {
      const box = t.closest("details[data-ended-timers]");
      if (box) loadMoreEndedTimers(box, { reset: false });
      return;
    }
    if (t.dataset.act === "inbox-routes-toggle") {
      __S.inboxRoutesOpen = !__S.inboxRoutesOpen;
      t.classList.toggle("is-open", __S.inboxRoutesOpen);
      t.setAttribute("aria-expanded", __S.inboxRoutesOpen ? "true" : "false");
      const panel = $("#auto-body")?.querySelector?.("#inbox-routes-panel");
      if (panel) { panel.hidden = !__S.inboxRoutesOpen; if (__S.inboxRoutesOpen) gmIn(panel); }
      return;
    }
    if (t.dataset.inboxPickThread) {
      selectInboxThread(t.dataset.inboxPickThread);
      return;
    }
    if (t.dataset.openFile) {
      openFile(t.dataset.openFile);
      return;
    }
    if (t.dataset.act === "mem-search-clear") {
      setMemoryQuery("", { syncInput: true, focus: true });
      return;
    }
    if (t.dataset.act === "dream-sum-toggle") {
      memDreamExpanded = !memDreamExpanded;
      if (__S.memData) renderMemoryView($("#auto-body"), __S.memData, { preserveOpen: true });
      return;
    }
    if (t.dataset.act === "mem-ins-edit") {
      const box = t.closest("[data-path]");
      if (!box) return;
      const path = box.dataset.path || "instructions.md";
      let file = resolveCachedMemFile(path, "file");
      if (!file || file.summary_only) {
        try { file = await ensureMemFileText(path, "file"); } catch (err) { toast(err.message, "attn"); return; }
      }
      clearMemInsUndo();
      box.open = true;
      __S.memEditing = true;
      const form = ensureMemoryEditForm(box, file?.text || "");
      if (form) { form.hidden = false; gmIn(form); }
      const viewEl = box.querySelector("[data-view]");
      if (viewEl) viewEl.hidden = true;
      const toolsEl = box.querySelector(".mem-tools");
      if (toolsEl) toolsEl.hidden = true;
      const ta = form?.querySelector("textarea") || box.querySelector("textarea");
      if (ta) {
        const sLine = Number(t.dataset.line);
        const eLine = Number(t.dataset.endLine ?? t.dataset.line);
        ta.focus();
        if (Number.isInteger(sLine) && sLine >= 0) {
          const { start, end } = lineRangeOffsets(ta.value, sLine, Number.isInteger(eLine) ? eLine : sLine);
          ta.setSelectionRange?.(start, end);
          const lineH = parseFloat(getComputedStyle(ta).lineHeight) || 21;
          ta.scrollTop = Math.max(0, (sLine - 3) * lineH);
        }
      }
      return;
    }
    if (t.dataset.act === "mem-ins-del") {
      const box = t.closest("[data-path]");
      const path = box?.dataset.path || "instructions.md";
      let file = resolveCachedMemFile(path, "file");
      if (!file || file.summary_only) {
        try { file = await ensureMemFileText(path, "file"); } catch (err) { toast(err.message, "attn"); return; }
      }
      if (!file) return;
      const sLine = Number(t.dataset.line);
      const eLine = Number(t.dataset.endLine ?? t.dataset.line);
      const prevText = file.text || "";
      const nextText = removeInstructionLines(prevText, sLine, eLine);
      if (nextText === prevText) return;
      const rowText = (t.closest(".mem-ins-item")?.querySelector(".mem-ins-text")?.textContent || "").trim();
      const label = rowText.length > 26 ? rowText.slice(0, 26) + "…" : (rowText || tx("mem.insInferredFallback", "该条推断"));
      t.disabled = true;
      try {
        await api("/api/super/memory", { body: { path, text: nextText } });
        clearMemInsUndo();
        memInsUndo = {
          prevText,
          label,
          timer: setTimeout(() => {
            memInsUndo = null;
            if (__S.view === "auto" && __S.autoTab === "memory" && !__S.memEditing && __S.memData) {
              renderMemoryView($("#auto-body"), __S.memData, { preserveOpen: true });
            }
          }, 12000),
        };
        const nextBytes = typeof Blob === "function" ? new Blob([nextText]).size : nextText.length;
        memFileCache.set(path, { text: nextText, size: nextBytes, mod: new Date().toISOString(), title: memTitleFromText(nextText), preview: memFirstLine(nextText, "") });
        const rawEntry = (__S.memData?.files || []).find((x) => x.name === path);
        if (rawEntry) { rawEntry.text = nextText; rawEntry.summary_only = false; }
        file.text = nextText;
        $("#auto-body")._memSig = "";
        toast(tx("common.deletedAndSaved", "已删掉并保存"));
        await loadAuto();
      } catch (err) {
        t.disabled = false;
        toast(err.message, "attn");
      }
      return;
    }
    if (t.dataset.act === "mem-ins-undo") {
      if (!memInsUndo) return;
      const prevText = memInsUndo.prevText;
      t.disabled = true;
      try {
        await api("/api/super/memory", { body: { path: "instructions.md", text: prevText } });
        const prevBytes = typeof Blob === "function" ? new Blob([prevText]).size : prevText.length;
        memFileCache.set("instructions.md", { text: prevText, size: prevBytes, mod: new Date().toISOString(), title: memTitleFromText(prevText), preview: memFirstLine(prevText, "") });
        clearMemInsUndo();
        $("#auto-body")._memSig = "";
        toast(tx("common.restored", "已恢复"));
        await loadAuto();
      } catch (err) {
        t.disabled = false;
        toast(err.message, "attn");
      }
      return;
    }
    if (t.dataset.act === "mem-edit" || t.dataset.act === "mem-cancel") {
      const box = t.closest("[data-path]");
      if (!box) return;
      __S.memEditing = t.dataset.act === "mem-edit";
      if (__S.memEditing) {
        clearMemInsUndo();
        const path = box.dataset.path;
        let file = resolveCachedMemFile(path, "file");
        if (!file || file.summary_only) {
          try { file = await ensureMemFileText(path, "file"); } catch (err) { __S.memEditing = false; toast(err.message, "attn"); return; }
        }
        const form = ensureMemoryEditForm(box, file?.text || "");
        if (form) { form.hidden = false; gmIn(form); }
        const viewEl = box.querySelector("[data-view]");
        if (viewEl) viewEl.hidden = true;
        const toolsEl = box.querySelector(".mem-tools");
        if (toolsEl) toolsEl.hidden = true;
        form?.querySelector("textarea")?.focus();
      } else {
        const form = box.querySelector(".mem-edit");
        if (form) form.hidden = true;
        const viewEl = box.querySelector("[data-view]");
        if (viewEl) { viewEl.hidden = false; gmIn(viewEl); }
        const toolsEl = box.querySelector(".mem-tools");
        if (toolsEl) toolsEl.hidden = false;
        $("#auto-body")._memSig = "";
        loadAuto();
      }
      return;
    }
    if (t.dataset.act === "timer-open") {
      openTimerModal();
      return;
    }
    if (t.dataset.act === "dream-now") {
      t.disabled = true; t.textContent = tx("mem.dreamStarting", "开始中…");
      try { await api("/api/super/dream", { body: {} }); toast(tx("mem.dreamStartedToast", "Collie 去做梦了")); }
      catch (err) { toast(err.message, "attn"); }
      loadAuto();
      return;
    }
    if (t.dataset.act === "mem-export") {
      exportMemoryZipUI(t);
      return;
    }
    if (t.dataset.act === "mem-import") {
      if (memImportFile) {
        memImportFile.value = "";
        memImportFile.click();
      }
      return;
    }
    if (t.dataset.tmJumpEntry) {
      openEntryFromAnywhere(t.dataset.tmJumpEntry);
      return;
    }
    if (t.dataset.tmOpenWorker) {
      openWorkerFromAnywhere({ worker: t.dataset.tmOpenWorker });
      return;
    }
    if (t.dataset.delTimer) {
      await api(`/api/super/timers/${t.dataset.delTimer}/delete`, { method: "POST", body: {} }).catch((err) => toast(err.message));
      loadAuto();
    } else if (t.dataset.copy) {
      await copy(t.dataset.copy); flashCopyButtonOk(t, 1500); toast(tx("common.copied", "已复制"));
    }
  });

  // ───────────────────────────── memory export / import (ZIP + auto-backup)
  const MEM_IMPORT_MAX = 20 * (1 << 20);
  const memImportModal = $("#mem-import-modal");
  const memImportForm = $("#mem-import-form");
  let memImportPending = null;
  let memImportBusy = false;

  function fmtMemBytes(n) {
    if (!(n >= 0)) return "";
    if (n < 1024) return `${n} B`;
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
    return `${(n / (1024 * 1024)).toFixed(2)} MB`;
  }
  function memZipStamp() {
    const d = new Date();
    const p = (n) => String(n).padStart(2, "0");
    return `${d.getFullYear()}${p(d.getMonth() + 1)}${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}`;
  }
  async function exportMemoryZipUI(btn) {
    if (!btn || btn.disabled) return;
    const orig = btn.textContent;
    btn.disabled = true;
    btn.textContent = tx("mem.exporting", "导出中…");
    try {
      const res = await authFetch("/api/memory/export", { credentials: "same-origin", cache: "no-store" });
      if (res.status === 401) {
        showLogin();
        return;
      }
      if (!res.ok) {
        let msg = "";
        try { msg = (await res.json())?.error || ""; } catch {}
        throw new Error(msg || tx("mem.exportFailedHttp", "导出失败（HTTP {status}）", { status: res.status }));
      }
      const cd = res.headers?.get?.("Content-Disposition") || "";
      const m = /filename="([^"]+)"/i.exec(cd);
      const fileName = m?.[1] || `collie-memory-${memZipStamp()}.zip`;
      const cntHdr = res.headers?.get?.("X-Memory-Files");
      const cnt = cntHdr !== null && cntHdr !== "" ? Number(cntHdr) : NaN;
      const blob = await res.blob();
      triggerBlobDownload(blob, fileName);
      toast(Number.isFinite(cnt) ? tx("mem.exportedCount", "已导出 {n} 个记忆文件", { n: cnt }) : tx("mem.exported", "已导出记忆"));
    } catch (err) {
      toast(err.message || tx("mem.exportFailed", "导出失败"), "attn");
    } finally {
      btn.disabled = false;
      btn.textContent = orig;
    }
  }
  function syncMemImportModeUI() {
    if (!memImportForm) return;
    const mode = memImportForm.querySelector('input[name="mode"]:checked')?.value || "merge";
    const sub = $("#mem-io-submit");
    if (sub && !memImportBusy) {
      sub.textContent = mode === "replace" ? tx("mem.importReplaceStart", "覆盖并导入") : tx("mem.importStart", "开始导入");
      sub.classList.toggle("is-danger", mode === "replace");
    }
  }
  function setMemImportError(msg) {
    const el = $("#mem-io-error");
    if (!el) return;
    el.textContent = msg || "";
    el.hidden = !msg;
  }
  async function closeMemImportModal(reason = "cancel") {
    if (!memImportModal?.open || memImportModal.hasAttribute("data-closing")) return;
    if (!supportsTopLayerExit()) {
      memImportModal.setAttribute("data-closing", "");
      const anims = memImportModal.getAnimations({ subtree: true });
      if (anims.length) {
        await Promise.race([
          Promise.allSettled(anims.map((a) => a.finished)),
          new Promise((r) => setTimeout(r, 240)),
        ]);
      }
      if (!memImportModal.hasAttribute("data-closing")) return;
      memImportModal.removeAttribute("data-closing");
    }
    if (memImportModal.open) memImportModal.close(reason);
  }
  function openMemImportModal(file) {
    if (!memImportModal || !memImportForm || !file) return;
    memImportPending = file;
    $("#mem-io-file-name").textContent = file.name;
    $("#mem-io-file-meta").textContent = fmtMemBytes(file.size);
    const mergeRadio = memImportForm.querySelector('input[name="mode"][value="merge"]');
    if (mergeRadio) mergeRadio.checked = true;
    setMemImportError("");
    syncMemImportModeUI();
    memImportModal.removeAttribute("data-closing");
    if (!memImportModal.open) memImportModal.showModal();
    const memBody = memImportModal.querySelector(".mem-io-body");
    if (memBody) memBody.scrollTop = 0;
  }
  if (memImportFile) {
    memImportFile.addEventListener("change", () => {
      const file = memImportFile.files?.[0];
      memImportFile.value = "";
      if (!file) return;
      if (file.size > MEM_IMPORT_MAX) {
        toast(tx("mem.importTooLarge", "压缩包太大了（最多 20 MiB）"), "attn");
        return;
      }
      if (!/\.zip$/i.test(file.name)) {
        toast(tx("mem.importBadType", "请选择 .zip 格式的记忆备份文件"), "attn");
        return;
      }
      openMemImportModal(file);
    });
  }
  if (memImportModal && memImportForm) {
    $("#mem-io-close")?.addEventListener("click", () => { if (!memImportBusy) closeMemImportModal("cancel"); });
    $("#mem-io-cancel")?.addEventListener("click", () => { if (!memImportBusy) closeMemImportModal("cancel"); });
    bindDrawerSheetDrag(
      memImportModal,
      null,
      [memImportModal.querySelector(".mem-io-head")],
      () => !!memImportModal.open && !memImportModal.hasAttribute("data-closing") && !memImportBusy,
      () => { if (!memImportBusy) closeMemImportModal("cancel"); },
      {
        scrollAreas: [memImportModal.querySelector(".mem-io-body")],
        isDialog: true,
        handleClickCloses: false,
        slideOutOnDismiss: true,
        fadeRatio: 0.65,
        fadeMin: 200,
      },
    );
    $("#mem-io-repick")?.addEventListener("click", () => {
      if (memImportBusy || !memImportFile) return;
      memImportFile.value = "";
      memImportFile.click();
    });
    memImportForm.addEventListener("change", (e) => {
      if (e.target?.name === "mode") {
        setMemImportError("");
        syncMemImportModeUI();
      }
    });
    if (!("closedBy" in HTMLDialogElement.prototype)) {
      let pressedOutside = false;
      const outside = (ev) => {
        const r = memImportModal.getBoundingClientRect();
        return ev.clientX < r.left || ev.clientX > r.right || ev.clientY < r.top || ev.clientY > r.bottom;
      };
      memImportModal.addEventListener("pointerdown", (ev) => { pressedOutside = !memImportBusy && ev.target === memImportModal && outside(ev); });
      memImportModal.addEventListener("pointerup", (ev) => { if (pressedOutside && !memImportBusy && outside(ev)) closeMemImportModal("cancel"); pressedOutside = false; });
    }
    memImportModal.addEventListener("cancel", (ev) => {
      if (memImportBusy) {
        ev.preventDefault();
        return;
      }
      if (!supportsTopLayerExit()) {
        ev.preventDefault();
        closeMemImportModal("cancel");
      }
    });
    memImportModal.addEventListener("close", () => {
      memImportModal.returnValue = "";
      memImportModal.removeAttribute("data-closing");
      memImportPending = null;
      setMemImportError("");
    });
    memImportForm.addEventListener("submit", async (e) => {
      e.preventDefault();
      if (memImportBusy || !memImportPending) return;
      const mode = memImportForm.querySelector('input[name="mode"]:checked')?.value === "replace" ? "replace" : "merge";
      const sub = $("#mem-io-submit"), cancel = $("#mem-io-cancel"), closeBtn = $("#mem-io-close"), repick = $("#mem-io-repick");
      memImportBusy = true;
      setMemImportError("");
      if (sub) { sub.disabled = true; sub.textContent = tx("mem.importing", "导入中…"); }
      if (cancel) cancel.disabled = true;
      if (closeBtn) closeBtn.disabled = true;
      if (repick) repick.disabled = true;
      try {
        const fd = new FormData();
        fd.append("file", memImportPending);
        fd.append("mode", mode);
        const res = await authFetch(`/api/memory/import?mode=${encodeURIComponent(mode)}`, {
          method: "POST",
          body: fd,
          credentials: "same-origin",
        });
        if (res.status === 401) {
          memImportBusy = false;
          await closeMemImportModal("cancel");
          showLogin();
          return;
        }
        let data = {};
        let raw = "";
        try {
          raw = await res.text();
          if (raw) data = JSON.parse(raw);
        } catch {}
        if (!res.ok) {
          const msg = data.error || (raw && !/^\s*</.test(raw) ? raw.trim().slice(0, 200) : "") || tx("mem.importFailedHttp", "导入失败（HTTP {status}）", { status: res.status });
          setMemImportError(msg);
          return;
        }
        memImportBusy = false;
        await closeMemImportModal("ok");
        $("#auto-body")._memSig = "";
        const modeLbl = (data.mode || mode) === "replace" ? tx("mem.importModeReplace", "覆盖导入") : tx("mem.importModeMerge", "合并导入");
        const n = Number(data.imported || 0);
        const pn = Number(data.peers_imported || 0);
        const peerSuffix = pn > 0 ? tx("mem.importPeersSuffix", "（含 {n} 位好狗友配对配置）", { n: pn }) : "";
        const bak = data.backup ? tx("mem.importBackupSuffix", "（原记忆已备份为 {backup}）", { backup: data.backup }) : "";
        toast(tx("mem.importSuccess", "已{mode} {n} 个记忆文件{backup}", { mode: modeLbl, n, backup: peerSuffix + bak }));
        if (pn > 0) __S.peersPayload = null;
        if (__S.view === "auto" && (__S.autoTab === "memory" || __S.autoTab === "integrations")) loadAuto();
      } catch (err) {
        setMemImportError(err.message || tx("mem.importNetErr", "网络异常，请稍后重试"));
      } finally {
        memImportBusy = false;
        if (sub) sub.disabled = false;
        if (cancel) cancel.disabled = false;
        if (closeBtn) closeBtn.disabled = false;
        if (repick) repick.disabled = false;
        syncMemImportModeUI();
      }
    });
  }

  // ───────────────────────────── settings & appearance __S.view panel (lazy app-panels.js)
  let prefsSettingsSeq = 0;
  const PHRASE_PREVIEW_ROTATE_MS = 2500;
  const PHRASE_PREVIEW_FADE_MS = 160;
  let phrasePreviewTimer = 0;
  let phrasePreviewFadeTimer = 0;
  let phrasePreviewPaused = false;
  let phrasePreviewDeck = [];
  let phrasePreviewDeckKey = "";
  let phrasePreviewIdx = -1;
  let phraseCustomHideSeq = 0;
  function stopPhrasePreview() {
    if (phrasePreviewTimer) { clearTimeout(phrasePreviewTimer); phrasePreviewTimer = 0; }
    if (phrasePreviewFadeTimer) { clearTimeout(phrasePreviewFadeTimer); phrasePreviewFadeTimer = 0; }
  }
  function getPhrasePreviewTimer() { return phrasePreviewTimer; }
  function isPhrasePreviewVisible() {
    return __S.view === "prefs" && __S.prefsTab === "appearance" && !document.hidden;
  }
  function syncPhrasePreviewForVisibility() {
    if (isPhrasePreviewVisible() && !phrasePreviewPaused) schedulePhrasePreview();
    else stopPhrasePreview();
  }
  function phrasePreviewToggleIconHTML(paused) {
    return paused
      ? '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M5 3.5l7.5 4.5-7.5 4.5z" fill="currentColor" stroke="none"/></svg>'
      : '<svg viewBox="0 0 16 16" aria-hidden="true"><rect x="4" y="3.5" width="2.6" height="9" rx="0.8" fill="currentColor" stroke="none"/><rect x="9.4" y="3.5" width="2.6" height="9" rx="0.8" fill="currentColor" stroke="none"/></svg>';
  }
  function syncPhrasePreviewPauseBtn(canRotate) {
    const btn = $("#prefs-phrase-preview-pause");
    if (!btn) return;
    btn.hidden = !canRotate;
    const label = phrasePreviewPaused
      ? tx("prefs.phrasesPreviewPlay", "继续轮播预览")
      : tx("prefs.phrasesPreviewPause", "暂停轮播预览");
    btn.setAttribute?.("aria-label", label);
    btn.title = label;
    btn.innerHTML = phrasePreviewToggleIconHTML(phrasePreviewPaused);
  }
  function formatPhraseCustomMeta(raw) {
    const info = inspectCustomThinkingPhrases(raw);
    if (!info.items.length) {
      return {
        text: tx("prefs.phrasesCustomFallback", "0 / {max} 句 · 留空自动回退边牧默认词库", { max: THINKING_PHRASE_MAX_LINES }),
        fallback: true,
        info,
      };
    }
    const parts = [tx("prefs.phrasesCustomCount", "{n} / {max} 句", { n: info.items.length, max: THINKING_PHRASE_MAX_LINES })];
    if (info.truncatedLines > 0) {
      parts.push(tx("prefs.phrasesCustomTrimNote", "单句上限 {maxChars} 字，超出已自动截断", { maxChars: THINKING_PHRASE_MAX_RUNES }));
    }
    if (info.droppedLines > 0) {
      parts.push(tx("prefs.phrasesCustomCapNote", "超出 {max} 句部分已忽略", { max: THINKING_PHRASE_MAX_LINES }));
    }
    return { text: parts.join(" · "), fallback: false, info };
  }
  function schedulePhrasePreview(delayMs = PHRASE_PREVIEW_ROTATE_MS) {
    if (!isPhrasePreviewVisible() || phrasePreviewPaused) {
      stopPhrasePreview();
      return;
    }
    const pool = resolveThinkingPhrasePool();
    if (!hasDistinctThinkingPhrases(pool.items)) {
      stopPhrasePreview();
      return;
    }
    if (phrasePreviewTimer) return;
    phrasePreviewTimer = setTimeout(() => {
      phrasePreviewTimer = 0;
      if (!isPhrasePreviewVisible() || phrasePreviewPaused) return;
      const curPool = resolveThinkingPhrasePool();
      if (!hasDistinctThinkingPhrases(curPool.items)) return;
      const key = superWorkingPoolSig(curPool);
      if (key !== phrasePreviewDeckKey) {
        phrasePreviewDeckKey = key;
        phrasePreviewDeck.length = 0;
        phrasePreviewIdx = -1;
      }
      const prevText = curPool.items[phrasePreviewIdx];
      let nextIdx = drawNextShuffledIdx(phrasePreviewDeck, phrasePreviewIdx, curPool.items.length);
      if (curPool.items[nextIdx] === prevText) {
        for (let tries = 0; tries < curPool.items.length; tries++) {
          const cand = drawNextShuffledIdx(phrasePreviewDeck, nextIdx, curPool.items.length);
          if (curPool.items[cand] !== prevText) { nextIdx = cand; break; }
        }
      }
      phrasePreviewIdx = nextIdx;
      const nextText = curPool.items[nextIdx] || tx("collie.banner.wk.0", "竖起耳朵琢磨…");
      const wrapEl = $("#prefs-phrase-preview-wrap");
      const textEl = $("#prefs-phrase-preview-t");
      if (!textEl) return;
      if (!wrapEl || prefersReducedMotion()) {
        wrapEl?.classList?.remove("is-swap-out");
        textEl.textContent = nextText;
        schedulePhrasePreview();
        return;
      }
      if (phrasePreviewFadeTimer) { clearTimeout(phrasePreviewFadeTimer); phrasePreviewFadeTimer = 0; }
      wrapEl.classList?.add("is-swap-out");
      phrasePreviewFadeTimer = setTimeout(() => {
        phrasePreviewFadeTimer = 0;
        wrapEl.classList?.remove("is-swap-out");
        if (!isPhrasePreviewVisible()) return;
        textEl.textContent = nextText;
        schedulePhrasePreview();
      }, PHRASE_PREVIEW_FADE_MS);
    }, delayMs);
  }
  function syncPhrasePreviewNow(opts = {}) {
    stopPhrasePreview();
    const pool = resolveThinkingPhrasePool();
    const key = superWorkingPoolSig(pool);
    if (opts.reset || key !== phrasePreviewDeckKey || phrasePreviewIdx < 0 || phrasePreviewIdx >= pool.items.length) {
      phrasePreviewDeckKey = key;
      phrasePreviewDeck.length = 0;
      phrasePreviewIdx = drawNextShuffledIdx(phrasePreviewDeck, -1, pool.items.length);
    }
    const text = pool.items[phrasePreviewIdx] || tx("collie.banner.wk.0", "竖起耳朵琢磨…");
    const wrapEl = $("#prefs-phrase-preview-wrap");
    const textEl = $("#prefs-phrase-preview-t");
    if (wrapEl) wrapEl.classList?.remove("is-swap-out");
    if (textEl) textEl.textContent = text;
    syncPhrasePreviewPauseBtn(hasDistinctThinkingPhrases(pool.items));
    schedulePhrasePreview();
  }
  function setPhraseCustomBoxOpen(box, open, opts = {}) {
    if (!box) return;
    const seq = ++phraseCustomHideSeq;
    if (open) {
      box.removeAttribute?.("data-closing");
      box.hidden = false;
      return;
    }
    if (box.hidden && !box.hasAttribute?.("data-closing")) return;
    if (opts.immediate || prefersReducedMotion() || document.hidden || canTransitionDisplay() || typeof box.getAnimations !== "function") {
      box.removeAttribute?.("data-closing");
      box.hidden = true;
      return;
    }
    box.setAttribute("data-closing", "");
    const anims = box.getAnimations();
    if (!anims.length) {
      box.removeAttribute("data-closing");
      box.hidden = true;
      return;
    }
    Promise.race([
      Promise.allSettled(anims.map((a) => a.finished)),
      new Promise((r) => setTimeout(r, 260)),
    ]).then(() => {
      if (seq !== phraseCustomHideSeq) return;
      if (box.hasAttribute?.("data-closing")) {
        box.removeAttribute("data-closing");
        box.hidden = true;
      }
    });
  }
  function syncPhraseCustomMetaUI(raw = prefs.phraseCustom()) {
    const cntEl = $("#prefs-phrase-count");
    if (!cntEl) return;
    const meta = formatPhraseCustomMeta(raw);
    cntEl.textContent = meta.text;
    cntEl.classList?.toggle("is-fallback", meta.fallback);
  }
  function syncPhrasePickerUI(opts = {}) {
    const body = $("#prefs-body");
    if (!body) return false;
    const pickEl = body.querySelector?.('.phrase-pick[data-pref="phrasePack"]');
    const radios = pickEl && typeof pickEl.querySelectorAll === "function"
      ? [...pickEl.querySelectorAll('button[role="radio"]')]
      : [];
    if (!radios.length) return false;
    const pack = prefs.phrasePack();
    const customRaw = prefs.phraseCustom();
    for (const btn of radios) {
      const on = btn.dataset?.v === pack;
      btn.classList?.toggle("on", on);
      btn.setAttribute?.("aria-checked", on ? "true" : "false");
      btn.tabIndex = on ? 0 : -1;
    }
    const box = $("#prefs-phrase-custom-box");
    setPhraseCustomBoxOpen(box, pack === "custom", { immediate: !!opts.immediate });
    const ta = $("#prefs-phrase-custom");
    if (ta && !opts.preserveTextarea && ta.value !== customRaw) ta.value = customRaw;
    syncPhraseCustomMetaUI(customRaw);
    syncPhrasePreviewNow({ reset: true });
    if (body._prefsSig) body._prefsSig = computePrefsSig();
    return true;
  }
  function selectThinkingPhrasePack(nextPack, opts = {}) {
    const v = normalizeThinkingPhrasePack(nextPack);
    store.set("phrasePack", v);
    resetSuperWorkingPhraseDeck();
    if (__S.superWorkingTurnActive && __S.view === "collie") renderSuper({ immediate: true });
    if (!syncPhrasePickerUI({ immediate: !!opts.immediate })) {
      renderPrefs();
    }
    if (opts.focusRadio) {
      $(`.phrase-pick[data-pref="phrasePack"] button[data-v="${CSS.escape(v)}"]`, $("#prefs-body"))?.focus();
    }
    void syncUIPrefsPatch({ phrase_pack: v }, { silent: true });
  }
  function setPrefsTab(t) {
    const next = normalizePrefsTab(t);
    if (__S.prefsTab === next && $("#prefs-body")?._prefsRendered) {
      syncPrefsTabsUI(next);
      return;
    }
    __S.prefsTab = next;
    store.set("prefsTab", __S.prefsTab);
    if (location.hash.startsWith("#/prefs?")) replaceHash("#/prefs");
    syncPrefsTabsUI(__S.prefsTab);
    const body = $("#prefs-body");
    if (body && body.scrollTop) {
      markProgrammaticScroll();
      body.scrollTop = 0;
    }
    if (!body?._prefsRendered) renderPrefs();
    else syncPhrasePreviewForVisibility();
    if ((__S.prefsTab === "collie" || __S.prefsTab === "notify") && !autoCache.settings?.data) {
      openPrefs();
    }
  }
  function openPrefs(restore = null) {
    __S.prefsTab = normalizePrefsTab(__S.prefsTab);
    syncPrefsTabsUI(__S.prefsTab);
    renderPrefs(restore);
    const seq = ++prefsSettingsSeq;
    const warm = autoCache.settings?.data;
    const body = $("#prefs-body");
    if (!pluginCatalogByMachine.has("")) {
      loadAgentPlugins("", false).then(() => {
        if (__S.view === "prefs" && autoCache.settings?.data) patchSettingsPluginsInPlace($("#prefs-body"), autoCache.settings.data);
      }).catch(() => {});
    }
    if (!__S.uiPrefsSynced) loadUIPrefs();
    fetchSettingsCached().then((r) => {
      if (seq !== prefsSettingsSeq || __S.view !== "prefs" || !r?.settings) return;
      if (!__S.uiPrefsSynced && (Object.prototype.hasOwnProperty.call(r.settings, "delegate_decision_enabled") || Object.prototype.hasOwnProperty.call(r.settings, "delegate_decision_label"))) {
        applyDelegateDecisionPref({
          ...(Object.prototype.hasOwnProperty.call(r.settings, "delegate_decision_enabled") ? { enabled: r.settings.delegate_decision_enabled !== false } : {}),
          ...(Object.prototype.hasOwnProperty.call(r.settings, "delegate_decision_label") ? { label: r.settings.delegate_decision_label || "" } : {}),
        }, { persist: true, rerender: false });
      }
      const wm = r.settings.worker_machine || "";
      if (wm && !pluginCatalogByMachine.has(wm)) {
        loadAgentPlugins(wm, false).then(() => {
          if (__S.view === "prefs" && autoCache.settings?.data) patchSettingsPluginsInPlace($("#prefs-body"), autoCache.settings.data);
        }).catch(() => {});
      }
      const nextSig = computeSettingsSig(r);
      if (!warm || body?._prefsSettingsSig !== nextSig) {
        renderPrefs();
      }
    }).catch(() => {});
  }

  function computePrefsSig() {
    const env = notifyEnvState();
    const mac = /Mac|iPhone|iPad/.test(navigator.platform);
    const devOn = prefs.devMode();
    const langPref = prefs.lang();
    const setData = autoCache?.settings?.data || null;
    const setSig = setData ? computeSettingsSig(setData) : "";
    const machines = (__S.state.machines || [{ id: "", name: tx("common.localMachine", "本机"), local: true, online: __S.state.ok }]);
    const machSig = machines.map((m) => `${m.id}:${m.alias || m.name}:${m.online ? 1 : 0}`).join(",");
    return [
      curLang(), __S.prefsTab, langPref, prefs.theme(), prefs.coat(), prefs.font(), prefs.text(), prefs.phrasePack(), prefs.phraseCustom(), __S.mode, prefs.sendKey(), prefs.fold(), devOn ? 1 : 0,
      `del:${delegateDecisionPrefSig()}`,
      `dbar:${composerDispatchBarEnabled() ? 1 : 0}`,
      env.active ? 1 : 0, env.supported ? 1 : 0, env.warn ? 1 : 0, env.text, mac ? 1 : 0,
      `id:${identityProfile.rev}:${identityProfile.loaded ? 1 : 0}`,
      `set:${setSig}`, `m:${machSig}`, `pn:1`, `pe:0`,
    ].join("|");
  }
  function renderPrefs(restore = null) {
    const body = $("#prefs-body");
    if (!body) return;
    __S.prefsTab = normalizePrefsTab(__S.prefsTab);
    syncPrefsTabsUI(__S.prefsTab);
    const env = notifyEnvState();
    const mac = /Mac|iPhone|iPad/.test(navigator.platform);
    const devOn = prefs.devMode();
    const langPref = prefs.lang();
    const setData = autoCache?.settings?.data || null;
    const setSig = setData ? computeSettingsSig(setData) : "";
    const machines = (__S.state.machines || [{ id: "", name: tx("common.localMachine", "本机"), local: true, online: __S.state.ok }]);
    const sig = computePrefsSig();
    if (body._prefsSig === sig && body._prefsRendered) {
      if (restore) restoreSimpleScroll(body, restore);
      syncPhrasePreviewForVisibility();
      return;
    }
    body._prefsSig = sig;
    body._prefsSettingsSig = setSig;
    body._prefsRendered = true;
    const seg = (key, cur, opts) => `<div class="seg" data-pref="${key}">${opts.map(([v, label]) =>
      `<button type="button" data-v="${v}" class="${v === cur ? "on" : ""}">${label}</button>`).join("")}</div>`;
    const langSeg = (cur) => `<div class="seg" role="radiogroup" aria-label="${esc(tx("prefs.lang", "语言"))}" data-pref="lang">${[
      ["auto", esc(tx("prefs.langAuto", "自动"))],
      ["zh", '<span lang="zh-CN">简体中文</span>'],
      ["en", '<span lang="en">English</span>'],
    ].map(([v, label]) =>
      `<button type="button" role="radio" aria-checked="${v === cur}" tabindex="${v === cur ? "0" : "-1"}" data-v="${v}" class="${v === cur ? "on" : ""}">${label}</button>`).join("")}</div>`;
    const coatPick = (cur) => `<div class="coat-pick" role="radiogroup" aria-label="${esc(tx("prefs.coat", "毛色主题"))}" data-pref="coat">${COAT_GROUPS.map(([grp, grpLabel]) => {
      const items = COATS.filter((c) => c.group === grp);
      return `<div class="coat-group" role="group" aria-labelledby="coat-grp-${grp}"><div class="coat-group-head" id="coat-grp-${grp}">${esc(tx("prefs.coat.group." + grp, grpLabel))}</div><div class="coat-grid">${items.map((c) => {
        const on = c.id === cur;
        return `<button type="button" class="coat-opt${on ? " on" : ""}" role="radio" aria-checked="${on}" tabindex="${on ? "0" : "-1"}" data-v="${c.id}"><span class="coat-dot coat-${c.id}" aria-hidden="true"></span><span class="coat-meta"><span class="coat-name"><span>${esc(tx("prefs.coat." + c.id, c.name))}</span>${c.isDefault ? `<span class="coat-def">${esc(tx("prefs.coat.default", "默认"))}</span>` : ""}</span><span class="coat-tone">${esc(tx("prefs.coat." + c.id + ".tone", c.tone))}</span></span><svg class="coat-chk" viewBox="0 0 20 20" aria-hidden="true"><path d="M4.5 10.5l3.5 3.5 7.5-8"/></svg></button>`;
      }).join("")}</div></div>`;
    }).join("")}</div>`;
    const fontSeg = (cur) => `<div class="seg font-seg" role="radiogroup" aria-labelledby="pref-font-label" aria-describedby="pref-font-sub" data-pref="font">${FONTS.map(([v, label]) => {
      const on = v === cur;
      return `<button type="button" role="radio" aria-checked="${on}" tabindex="${on ? "0" : "-1"}" data-v="${v}" class="font-opt font-opt-${v}${on ? " on" : ""}">${esc(tx("prefs.font." + v, label))}</button>`;
    }).join("")}</div>`;
    const phrasePackVal = prefs.phrasePack();
    const phraseCustomVal = prefs.phraseCustom();
    const phraseMeta = formatPhraseCustomMeta(phraseCustomVal);
    const phraseInitPool = resolveThinkingPhrasePool(phrasePackVal, phraseCustomVal);
    const phraseInitKey = superWorkingPoolSig(phraseInitPool);
    if (phraseInitKey !== phrasePreviewDeckKey || phrasePreviewIdx < 0 || phrasePreviewIdx >= phraseInitPool.items.length) {
      phrasePreviewDeckKey = phraseInitKey;
      phrasePreviewDeck.length = 0;
      phrasePreviewIdx = drawNextShuffledIdx(phrasePreviewDeck, -1, phraseInitPool.items.length);
    }
    const phraseInitText = phraseInitPool.items[phrasePreviewIdx] || tx("collie.banner.wk.0", "竖起耳朵琢磨…");
    const canPhrasePreviewRotate = hasDistinctThinkingPhrases(phraseInitPool.items);
    const phraseToggleLabel = phrasePreviewPaused
      ? tx("prefs.phrasesPreviewPlay", "继续轮播预览")
      : tx("prefs.phrasesPreviewPause", "暂停轮播预览");
    const phrasePick = (cur) => `<div class="phrase-pick" role="radiogroup" aria-labelledby="pref-phrases-label" aria-describedby="pref-phrases-sub" data-pref="phrasePack"><div class="phrase-grid">${THINKING_PHRASE_PACKS.map((p) => {
      const on = p.id === cur;
      return `<button type="button" class="phrase-opt${on ? " on" : ""}" role="radio" aria-checked="${on}" tabindex="${on ? "0" : "-1"}" data-v="${p.id}"><span class="phrase-meta"><span class="phrase-name"><span>${esc(tx("prefs.phrases." + p.id, p.name))}</span>${p.isDefault ? `<span class="phrase-def">${esc(tx("prefs.phrases.default", "默认"))}</span>` : ""}</span><span class="phrase-desc">${esc(tx("prefs.phrases." + p.id + ".desc", p.desc))}</span></span><svg class="phrase-chk" viewBox="0 0 20 20" aria-hidden="true"><path d="M4.5 10.5l3.5 3.5 7.5-8"/></svg></button>`;
    }).join("")}</div></div>`;
    const phraseRowHtml = `<div class="pref pref-phrases"><div class="pl"><b id="pref-phrases-label">${esc(tx("prefs.phrases", "思考文案风格"))}</b><small id="pref-phrases-sub">${esc(tx("prefs.phrasesSub", "切换 Collie 思考时的轮播风格，或按行写下自己的文案"))}</small></div>${phrasePick(phrasePackVal)}<div class="phrase-preview" id="prefs-phrase-preview" aria-label="${esc(tx("prefs.phrasesPreviewAria", "思考文案实时预览"))}"><span class="avatar phrase-preview-av" aria-hidden="true">${collieAvatarImgHTML()}</span><span class="phrase-preview-wrap" id="prefs-phrase-preview-wrap"><span class="phrase-preview-t" id="prefs-phrase-preview-t">${esc(phraseInitText)}</span></span><button type="button" class="phrase-preview-pause" id="prefs-phrase-preview-pause" data-phrase-act="toggle-preview" aria-label="${esc(phraseToggleLabel)}" title="${esc(phraseToggleLabel)}"${canPhrasePreviewRotate ? "" : " hidden"}>${phrasePreviewToggleIconHTML(phrasePreviewPaused)}</button></div><div class="phrase-custom-box" id="prefs-phrase-custom-box"${phrasePackVal === "custom" ? "" : " hidden"}><label class="visually-hidden" for="prefs-phrase-custom">${esc(tx("prefs.phrasesCustomLabel", "自定义思考文案"))}</label><textarea id="prefs-phrase-custom" class="phrase-custom-input" rows="4" spellcheck="false" placeholder="${esc(tx("prefs.phrasesCustomPlaceholder", "每行输入一句，留空则自动回退边牧默认词库\n例如：\n收到，正在全速推演…\n翻翻上下文找找线索…"))}">${esc(phraseCustomVal)}</textarea><div class="phrase-custom-foot"><span class="phrase-custom-cnt${phraseMeta.fallback ? " is-fallback" : ""}" id="prefs-phrase-count">${esc(phraseMeta.text)}</span><button type="button" class="phrase-fill-btn" data-phrase-act="fill-example">${esc(tx("prefs.phrasesCustomFill", "填入示例"))}</button></div></div></div>`;
    const sw = (key, on, disabled = false) => `<button type="button" class="switch" role="switch" aria-checked="${on}" data-pref="${key}"${disabled ? " disabled" : ""}></button>`;
    const row = (title, sub, ctl, warn = false) => `<div class="pref"><div class="pl"><b>${title}</b>${sub ? `<small${warn ? ' class="pref-hint-warn"' : ""}>${sub}</small>` : ""}</div>${ctl}</div>`;
    const notifyCtl = env.active
      ? `<div class="pref-ctls"><button type="button" class="btn small ghost pref-test-btn" data-act="test-notify">${esc(tx("prefs.testBtn", "测试"))}</button>${sw("notify", true)}</div>`
      : sw("notify", false, !env.supported);
    const s = setData?.settings || null;
    const colliePanelHtml = setData
      ? settingsCollieHTML(setData)
      : `<div class="card set-sec"><p class="panel-intro">${esc(tx("common.loading", "读取中…"))}</p></div>`;
    const notifyLevelVal = s?.notify_level === "normal" ? "normal" : "quiet";
    const notifyChanParts = [];
    if (s?.notify_lark) notifyChanParts.push("lark-cli");
    if (s?.notify_webhook) notifyChanParts.push("Webhook");
    const notifyChanSummary = notifyChanParts.length
      ? tx("prefs.notifyChanActive", "已启用：{list}", { list: notifyChanParts.join(" · ") })
      : tx("prefs.notifyChanNone", "暂未配置外部推送渠道，可在「自动化 → 接入」添加飞书或 Webhook");
    const notifyPanelHtml = `<div class="prefs">
      <div class="card"><div class="card-h">${esc(tx("prefs.notify", "通知"))}</div>
        ${row(esc(tx("prefs.browserNotify", "浏览器通知")), esc(env.text), notifyCtl, env.warn)}
        ${row(esc(tx("set.notifyWhenLabel", "什么时候推送")), esc(tx("set.notifyWhenHelp", "你正开着 Collie 的网页时不推")),
          `<select id="prefs-notify-level" class="prefs-sel" aria-label="${esc(tx("set.notifyWhenLabel", "什么时候推送"))}">
            <option value="quiet"${notifyLevelVal === "quiet" ? " selected" : ""}>${esc(tx("set.notifyQuiet", "只在需要你时"))}</option>
            <option value="normal"${notifyLevelVal === "normal" ? " selected" : ""}>${esc(tx("set.notifyNormal", "也推送 Collie 的回复"))}</option>
          </select>`)}
      </div>
      <div class="card"><div class="card-h">${esc(tx("prefs.channelsTitle", "外部推送与移动端"))}</div>
        ${row(esc(tx("prefs.channelsLabel", "飞书 / Webhook 通知渠道")), esc(notifyChanSummary),
          `<button type="button" class="btn small" data-go-tab="integrations" data-go-adv="1">${esc(tx("prefs.manageChannels", "前往配置"))}</button>`)}
        ${row(esc(tx("nudge.sheetTitle", "在手机上接着看")), esc(tx("nudge.sheetSub", "合上电脑后，随时用手机查看进展或拍板确认。")),
          `<button type="button" class="btn small" data-act="open-mobile-connect">${esc(tx("prefs.pairPhone", "手机扫码配对"))}</button>`)}
      </div>
    </div>`;
    // #t17083 restrained personalization card: nickname + cropped avatar.
    const idName = identityProfile.assistant_name || "";
    const idMax = identityProfile.max_name_runes || 32;
    const identityCardHtml = `<div class="card" id="prefs-identity-card">
      <div class="card-h">${esc(tx("prefs.identity", "个性化"))}</div>
      <p class="id-card-sub">${esc(tx("identity.cardSub", "昵称与头像会出现在主聊天、思考状态和好狗友名片里；留空即使用默认边牧"))}</p>
      <div class="id-card">
        <div class="id-avatar-col">
          <div class="id-av-preview" id="id-av-preview">${identityPreviewImgHTML()}</div>
          <input type="file" id="id-avatar-file" accept="image/png,image/jpeg,image/webp" hidden>
          <button type="button" class="btn small" id="id-upload-btn" data-identity-act="upload">${esc(tx("identity.upload", "上传头像"))}</button>
          <button type="button" class="btn small ghost" data-identity-act="restore">${esc(tx("identity.restoreDefault", "恢复默认边牧"))}</button>
          <div class="id-field-err" id="id-avatar-err" role="alert"></div>
        </div>
        <div class="id-name-col">
          <label class="id-name-label" for="id-name-input">${esc(tx("identity.nameLabel", "昵称"))}</label>
          <div class="id-name-row">
            <input type="text" id="id-name-input" class="id-name-input" maxlength="64" autocomplete="off"
              placeholder="${esc(tx("identity.namePlaceholder", "Collie"))}" value="${esc(idName)}">
            <span class="id-char-cnt" id="id-name-cnt">${runeCount(idName)}/${idMax}</span>
          </div>
          <small class="id-name-hint">${esc(tx("identity.nameHint", "留空使用默认名 Collie，最多 {max} 个字符", { max: idMax }))}</small>
          <div class="id-field-err" id="id-name-err" role="alert"></div>
          <button type="button" class="btn small primary" data-identity-act="save-name">${esc(tx("identity.saveName", "保存昵称"))}</button>
          <small class="id-avatar-hint">${esc(tx("identity.avatarHint", "选择图片后自动居中裁剪为 128×128；仅接受 PNG / JPEG / WebP，服务端解码后不超过 64KB"))}</small>
        </div>
      </div>
    </div>`;
    const onlineCnt = machines.filter((m) => (m.local ? __S.state.ok : m.online)).length;
    const devSummary = machines.length > 1
      ? tx("side.machinesOnline", "{online}/{total} 台电脑在线", { online: onlineCnt, total: machines.length })
      : (onlineCnt > 0 ? tx("side.localOnline", "本机在线") : tx("side.herdrUnavailable", "herdr 不可用"));
    const delEnabled = delegateDecisionEnabled();
    const delCustom = delegateDecisionCustomLabel();
    const delDefault = delegateDecisionDefaultLabel();
    const delPlaceholder = tx("prefs.delegateLabelPlaceholder", "{def}（如：从第一性原理出发）", { def: delDefault });
    const delLabelRowHtml = delEnabled ? `<div class="pref pref-delegate-label"><div class="pl"><label for="prefs-delegate-label"><b>${esc(tx("prefs.delegateLabel", "委托键文案"))}</b></label><small>${esc(tx("prefs.delegateLabelSub", "留空自动回退默认「{def}」，跨设备同步，最多 {max} 字", { def: delDefault, max: DELEGATE_DECISION_MAX_RUNES }))}</small></div><div class="prefs-delegate-ctl"><div class="prefs-delegate-row"><input type="text" id="prefs-delegate-label" class="prefs-delegate-input" maxlength="48" autocomplete="off" placeholder="${esc(delPlaceholder)}" value="${esc(delCustom)}"><span class="prefs-delegate-cnt" id="prefs-delegate-cnt">${runeCount(delCustom)}/${DELEGATE_DECISION_MAX_RUNES}</span><button type="button" class="btn small primary prefs-delegate-save" data-delegate-act="save-label">${esc(tx("prefs.delegateLabelSave", "保存"))}</button></div><div class="prefs-delegate-err" id="prefs-delegate-err" role="alert"></div></div></div>` : "";
    const dispatchBarOn = composerDispatchBarEnabled();
    const appearancePanelHtml = `<div class="prefs">
      ${identityCardHtml}
      <div class="card"><div class="card-h">${esc(tx("prefs.appearance", "外观"))}</div>
        ${row(esc(tx("prefs.lang", "语言")), esc(tx("prefs.langSub", "自动时跟随系统语言，切换后立即生效")), langSeg(langPref))}
        ${row(esc(tx("prefs.theme", "主题")), esc(tx("prefs.themeSub", "跟随系统时，设备切到深色模式这里也跟着变")), seg("theme", prefs.theme(), [["system", `<span class="theme-swatch system"></span>${esc(tx("prefs.themeSystem", "跟随系统"))}`], ["light", `<span class="theme-swatch light"></span>${esc(tx("prefs.themeLight", "浅色"))}`], ["dark", `<span class="theme-swatch dark"></span>${esc(tx("prefs.themeDark", "深色"))}`]]))}
        <div class="pref pref-coat"><div class="pl"><b>${esc(tx("prefs.coat", "毛色主题"))}</b><small>${esc(tx("prefs.coatSub", "微调纸底、气泡、边框与点缀色，浅色与深色模式自动配套"))}</small></div>${coatPick(prefs.coat())}</div>
        <div class="pref pref-font"><div class="pl"><b id="pref-font-label">${esc(tx("prefs.font", "阅读字体"))}</b><small id="pref-font-sub">${esc(tx("prefs.fontSub", "切换界面与正文阅读字体，代码块与终端始终保持等宽"))}</small></div>${fontSeg(prefs.font())}</div>
        ${row(esc(tx("prefs.text", "对话文字")), "", seg("text", prefs.text(), [["small", esc(tx("prefs.textSmall", "小"))], ["normal", esc(tx("prefs.textNormal", "标准"))], ["large", esc(tx("prefs.textLarge", "大"))]]))}
        ${phraseRowHtml}
      </div>
      <div class="card"><div class="card-h">${esc(tx("prefs.chat", "对话"))}</div>
        ${row(esc(tx("prefs.sendKey", "发送消息")), esc(tx("prefs.sendKeySub", "另一种按法用来换行；Shift+Enter 总是换行")), seg("sendKey", prefs.sendKey(), [["enter", "Enter"], ["mod", mac ? "⌘ Enter" : "Ctrl Enter"]]))}
        ${row(esc(tx("prefs.fold", "折叠连续的工具步骤")), esc(tx("prefs.foldSub", "超过 3 步时收成一行，只露出最后一步")), sw("fold", prefs.fold()))}
        ${row(esc(tx("prefs.delegateDecision", "决策条委托键")), esc(tx("prefs.delegateDecisionSub", "在多选项决策条末尾显示 1 个快捷委托键，一键把决定权交回 Collie")), `<button type="button" class="switch" role="switch" aria-checked="${delEnabled}" data-delegate-pref="enabled" aria-label="${esc(tx("prefs.delegateDecision", "决策条委托键"))}"></button>`)}
        ${delLabelRowHtml}
        ${row(esc(tx("prefs.composerDispatchBar", "输入框临时派活栏")), esc(tx("prefs.composerDispatchBarSub", "在输入框底部显示可折叠的临时派活覆盖胶囊与当前派活模型额度，跨设备同步（默认关闭）")), `<button type="button" class="switch" role="switch" aria-checked="${dispatchBarOn}" data-dispatch-bar-pref="enabled" aria-label="${esc(tx("prefs.composerDispatchBar", "输入框临时派活栏"))}"></button>`)}
      </div>
      <div class="card"><div class="card-h">${esc(tx("dev.title", "设备"))}</div>
        ${row(esc(tx("side.devicesConn", "设备与连接")), esc(devSummary), `<a class="btn small" href="#/devices">${esc(tx("prefs.manageDevices", "管理设备与配对"))}</a>`)}
      </div>
      <div class="card"><div class="card-h">${esc(tx("prefs.dev", "开发者"))}</div>
        ${row(esc(tx("prefs.devMode", "开发者模式")), esc(tx("prefs.devModeSub", "在工作会话中显示底层终端屏幕与原始日志视图")), sw("devMode", devOn))}
        ${devOn ? row(esc(tx("prefs.defaultView", "打开 agent 时默认视图")), esc(tx("prefs.defaultViewSub", "对话：从会话记录整理的消息；屏幕：终端原样；日志：自动换行的滚动输出")), seg("mode2", __S.mode, [["chat", esc(tx("worker.modeChat", "对话"))], ["screen", esc(tx("worker.modeScreen", "屏幕"))], ["log", esc(tx("worker.modeLog", "日志"))]])) : ""}
      </div>
      <div class="card"><div class="card-h">${esc(tx("prefs.auth", "登录状态"))}</div>
        ${row(esc(tx("prefs.logout", "退出登录")), esc(tx("prefs.logoutSub", "清除当前浏览器的登录凭证，下次需要重新配对或输入访问令牌")), `<button type="button" class="btn small danger-ghost" data-act="logout">${esc(tx("prefs.logout", "退出登录"))}</button>`)}
      </div>
    </div>`;
    stopPhrasePreview();
    body.innerHTML = `
      <div class="prefs-panel" data-prefs-panel="collie"${__S.prefsTab === "collie" ? "" : " hidden"}>${colliePanelHtml}</div>
      <div class="prefs-panel" data-prefs-panel="notify"${__S.prefsTab === "notify" ? "" : " hidden"}>${notifyPanelHtml}</div>
      <div class="prefs-panel" data-prefs-panel="appearance"${__S.prefsTab === "appearance" ? "" : " hidden"}>${appearancePanelHtml}</div>`;
    if (setData) {
      const form = $("#prefs-settings-form");
      if (form) bindSettings(form);
    }
    if (restore) restoreSimpleScroll(body, restore);
    syncPhrasePreviewForVisibility();
  }
  $("#prefs-body")?.addEventListener("submit", (e) => {
    if (e.target?.id === "prefs-settings-form") {
      e.preventDefault();
      e.target._autoSave?.flush();
    }
  });
  $("#prefs-body")?.addEventListener("change", async (e) => {
    if (e.target?.id === "prefs-notify-level") {
      const nextLevel = e.target.value === "normal" ? "normal" : "quiet";
      try {
        const res = await patchHubSettings({ notify_level: nextLevel });
        cacheSettingsData(res, true);
        toast(tx("common.saved", "已保存"));
      } catch (err) {
        toast(err.message, "attn");
      }
    }
  });
  $("#prefs-body")?.addEventListener("click", async (e) => {
    const goTabBtn = e.target.closest("button[data-go-tab]");
    if (goTabBtn) {
      __S.autoTab = normalizeAutoTab(goTabBtn.dataset.goTab);
      store.set("autoTab", __S.autoTab);
      location.hash = "#/auto";
      if (goTabBtn.dataset.goAdv) {
        const openAdvFold = (tries) => {
          const d = $("#int-adv-fold");
          if (d) {
            d.open = true;
            loadLarkStatus("#int-adv-lark-who", "integrations", false);
          } else if (tries < 25) {
            setTimeout(() => openAdvFold(tries + 1), 100);
          }
        };
        setTimeout(() => openAdvFold(0), 60);
      }
      return;
    }
    const memBtn = e.target.closest('button[data-act="mem-export"], button[data-act="mem-import"]');
    if (memBtn) {
      if (memBtn.dataset.act === "mem-export") exportMemoryZipUI(memBtn);
      else if (memBtn.dataset.act === "mem-import" && memImportFile) {
        memImportFile.value = ""; memImportFile.click();
      }
      return;
    }
    const phraseAct = e.target.closest?.("button[data-phrase-act]");
    if (phraseAct && !phraseAct.disabled) {
      const act = phraseAct.dataset.phraseAct;
      if (act === "toggle-preview") {
        phrasePreviewPaused = !phrasePreviewPaused;
        const pool = resolveThinkingPhrasePool();
        syncPhrasePreviewPauseBtn(hasDistinctThinkingPhrases(pool.items));
        if (phrasePreviewPaused) stopPhrasePreview();
        else schedulePhrasePreview();
      } else if (act === "fill-example") {
        const example = tx("prefs.phrasesCustomExample", "收到，正在全速推演…\n翻翻上下文找找线索…\n先验证几个关键假设…\n把细节再核对一遍…\n正在压缩成一句人话…\n马上给出最终结论…");
        store.set("phraseCustom", example);
        resetSuperWorkingPhraseDeck();
        if (__S.superWorkingTurnActive && __S.view === "collie") renderSuper({ immediate: true });
        const ta = $("#prefs-phrase-custom");
        if (ta) {
          ta.value = example;
          ta.focus?.();
        }
        syncPhraseCustomMetaUI(example);
        syncPhrasePreviewNow({ reset: true });
        if (__S.phraseCustomSyncTimer) { clearTimeout(__S.phraseCustomSyncTimer); __S.phraseCustomSyncTimer = 0; }
        __S.phraseCustomPendingVal = null;
        void syncUIPrefsPatch({ phrase_custom: example }, { silent: true });
      }
      return;
    }
    const phraseBtn = e.target.closest?.('.phrase-pick[data-pref="phrasePack"] button');
    if (phraseBtn && !phraseBtn.disabled) {
      selectThinkingPhrasePack(phraseBtn.dataset.v);
      return;
    }
    const link = e.target.closest("a[data-auto-tab]");
    if (link) __S.autoTab = link.dataset.autoTab;
    const b = e.target.closest(".seg[data-pref] button, .coat-pick[data-pref] button, button.switch[data-pref]");
    if (!b || b.disabled) return;
    if (b.classList.contains("switch")) {
      const key = b.dataset.pref, on = b.getAttribute("aria-checked") !== "true";
      if (key === "notify" && on) {
        const env = notifyEnvState();
        if (!env.supported) { toast(env.text, "attn"); renderPrefs(); return; }
        if (env.permission === "denied") {
          toast(tx("notify.denied", "已被浏览器拦截，请在地址栏左侧站点设置中重新开启"), "attn");
          renderPrefs();
          return;
        }
        if (env.permission !== "granted") {
          let p = "denied";
          try { p = await Notification.requestPermission(); } catch { p = "denied"; }
          if (p !== "granted") {
            toast(p === "denied" ? tx("notify.denied", "已被浏览器拦截，请在地址栏左侧站点设置中重新开启") : tx("notify.notAllowed", "浏览器没有允许通知"), "attn");
            renderPrefs();
            return;
          }
        }
      }
      store.set(key, on);
      if (key === "devMode") syncDevModeUI();
    } else {
      const key = b.closest("[data-pref]").dataset.pref, v = b.dataset.v;
      if (key === "coat") {
        selectCoatPref(v);
        return;
      }
      if (key === "lang") {
        if (window.CollieI18n) window.CollieI18n.setLang(v);
        else store.set("lang", v);
      } else if (key === "mode2") {
        setMode(v);
      } else {
        store.set(key, v);
      }
      if (key === "theme") {
        applyLook();
        if (syncCoatPickerUI(true)) return;
      } else if (key === "font" || key === "text") {
        applyLook();
      }
      if (key === "sendKey") syncThreadComposerHint();
    }
    renderPrefs();
  });

  let delegateLabelSaving = false;
  let delegateLabelLastReq = null;
  async function saveDelegateDecisionEnabled(nextEnabled) {
    const on = !!nextEnabled;
    applyDelegateDecisionPref({ enabled: on }, { persist: true, rerender: true });
    renderPrefs();
    try {
      await syncUIPrefsPatch({ delegate_decision_enabled: on }, { throwOnError: true });
      toast(tx("common.saved", "已保存"));
    } catch (err) {
      toast(err?.status ? (err.message || tx("common.saveFailed", "保存失败")) : tx("prefs.delegateSavedLocal", "已在当前设备生效（网络恢复后可再次保存同步全端）"), "attn");
    }
  }
  async function saveDelegateDecisionLabel(rawVal, opts = {}) {
    const v = validateDelegateDecisionLabel(rawVal);
    const errEl = $("#prefs-delegate-err");
    if (!v.ok) {
      if (errEl) errEl.textContent = tx("prefs.delegateLabelTooLong", "文案最多 {max} 个字符", { max: DELEGATE_DECISION_MAX_RUNES });
      return false;
    }
    if (errEl) errEl.textContent = "";
    const cur = delegateDecisionCustomLabel();
    if (!opts.explicit && v.value === cur) return true;
    if (delegateLabelSaving && delegateLabelLastReq === v.value) return true;
    delegateLabelSaving = true;
    delegateLabelLastReq = v.value;
    const input = $("#prefs-delegate-label");
    if (input && input.value !== v.value) input.value = v.value;
    const cnt = $("#prefs-delegate-cnt");
    if (cnt) {
      cnt.textContent = `${v.runes}/${DELEGATE_DECISION_MAX_RUNES}`;
      cnt.classList.remove("is-over");
    }
    applyDelegateDecisionPref({ enabled: delegateDecisionEnabled(), label: v.value }, { persist: true, rerender: true });
    try {
      await syncUIPrefsPatch({ delegate_decision_label: v.value }, { throwOnError: true });
      toast(v.value ? tx("common.saved", "已保存") : tx("prefs.delegateLabelResetToast", "已恢复默认委托文案"));
      return true;
    } catch (err) {
      if (err?.status === 400) {
        if (errEl) errEl.textContent = tx("prefs.delegateLabelTooLong", "文案最多 {max} 个字符", { max: DELEGATE_DECISION_MAX_RUNES });
        return false;
      }
      toast(tx("prefs.delegateSavedLocal", "已在当前设备生效（网络恢复后可再次保存同步全端）"), "attn");
      return false;
    } finally {
      delegateLabelSaving = false;
      delegateLabelLastReq = null;
    }
  }
  async function saveComposerDispatchBarEnabled(nextEnabled) {
    const on = !!nextEnabled;
    applyComposerDispatchBarPref(on, { persist: true, rerender: false });
    if (!syncDispatchBarSwitchUI()) renderPrefs();
    try {
      await syncUIPrefsPatch({ composer_dispatch_bar_enabled: on }, { throwOnError: true });
      toast(tx("common.saved", "已保存"));
    } catch (err) {
      toast(err?.status ? (err.message || tx("common.saveFailed", "保存失败")) : tx("prefs.delegateSavedLocal", "已在当前设备生效（网络恢复后可再次保存同步全端）"), "attn");
    }
  }
  $("#prefs-body")?.addEventListener("click", (e) => {
    const swDispatchBar = e.target.closest?.('button.switch[data-dispatch-bar-pref="enabled"]');
    if (swDispatchBar && !swDispatchBar.disabled) {
      const next = swDispatchBar.getAttribute("aria-checked") !== "true";
      void saveComposerDispatchBarEnabled(next);
      return;
    }
    const swDel = e.target.closest?.('button.switch[data-delegate-pref="enabled"]');
    if (swDel && !swDel.disabled) {
      const next = swDel.getAttribute("aria-checked") !== "true";
      void saveDelegateDecisionEnabled(next);
      return;
    }
    const saveDel = e.target.closest?.('button[data-delegate-act="save-label"]');
    if (saveDel && !saveDel.disabled) {
      const inp = $("#prefs-delegate-label");
      void saveDelegateDecisionLabel(inp?.value || "", { explicit: true });
    }
  });
  $("#prefs-body")?.addEventListener("input", (e) => {
    const input = e.target;
    if (!input) return;
    if (input.id === "prefs-phrase-custom") {
      const val = normalizeThinkingPhraseRaw(input.value);
      if (input.value !== val) input.value = val;
      store.set("phraseCustom", val);
      resetSuperWorkingPhraseDeck();
      if (__S.superWorkingTurnActive && __S.view === "collie") renderSuper({ immediate: true });
      syncPhraseCustomMetaUI(val);
      syncPhrasePreviewNow({ reset: true });
      schedulePhraseCustomHubSync(val);
      return;
    }
    if (input.id !== "prefs-delegate-label") return;
    const v = validateDelegateDecisionLabel(input.value);
    const cnt = $("#prefs-delegate-cnt");
    if (cnt) {
      cnt.textContent = `${v.runes}/${DELEGATE_DECISION_MAX_RUNES}`;
      cnt.classList.toggle("is-over", !v.ok);
    }
    const errEl = $("#prefs-delegate-err");
    if (errEl && v.ok) errEl.textContent = "";
  });
  $("#prefs-body")?.addEventListener("keydown", (e) => {
    if (e.target?.id !== "prefs-delegate-label") return;
    if (e.key === "Enter" && !e.isComposing) {
      e.preventDefault();
      void saveDelegateDecisionLabel(e.target.value, { explicit: true });
    }
  });
  $("#prefs-body")?.addEventListener("change", (e) => {
    if (e.target?.id === "prefs-phrase-custom") {
      flushPhraseCustomHubSync();
      return;
    }
    if (e.target?.id !== "prefs-delegate-label") return;
    const v = validateDelegateDecisionLabel(e.target.value);
    if (v.ok && v.value !== delegateDecisionCustomLabel()) {
      void saveDelegateDecisionLabel(e.target.value, { explicit: false });
    }
  });
  $("#prefs-body")?.addEventListener("focusout", (e) => {
    if (e.target?.id === "prefs-phrase-custom") {
      flushPhraseCustomHubSync();
    }
  });

  // ── #t17083 identity card: nickname save / avatar crop-upload / reset ──
  $("#prefs-body")?.addEventListener("click", async (e) => {
    const actEl = e.target.closest?.("[data-identity-act]");
    if (!actEl || !$("#prefs-identity-card")) return;
    const act = actEl.dataset.identityAct;
    const nameErr = $("#id-name-err");
    const avErr = $("#id-avatar-err");
    if (nameErr) nameErr.textContent = "";
    if (avErr) avErr.textContent = "";
    if (act === "upload") {
      $("#id-avatar-file")?.click();
      return;
    }
    if (act === "restore") {
      actEl.disabled = true;
      try {
        await saveIdentityPatch({ reset: true });
        toast(tx("identity.resetToast", "已恢复默认昵称与头像"));
      } catch (err) {
        if (avErr) avErr.textContent = identityErrorText(err);
      } finally {
        actEl.disabled = false;
      }
      return;
    }
    if (act === "save-name") {
      const input = $("#id-name-input");
      const name = (input?.value || "").trim();
      const max = identityProfile.max_name_runes || 32;
      if (runeCount(name) > max) {
        if (nameErr) nameErr.textContent = tx("identity.errNameTooLong", "昵称最多 {max} 个字符", { max });
        return;
      }
      actEl.disabled = true;
      try {
        await saveIdentityPatch({ assistant_name: name });
        toast(tx("identity.nameSavedToast", "昵称已保存"));
      } catch (err) {
        if (nameErr) nameErr.textContent = identityErrorText(err);
      } finally {
        actEl.disabled = false;
      }
    }
  });
  $("#prefs-body")?.addEventListener("change", async (e) => {
    const fi = e.target;
    if (!fi || fi.id !== "id-avatar-file") return;
    const file = fi.files && fi.files[0];
    fi.value = ""; // allow re-selecting the same file
    if (!file) return;
    const avErr = $("#id-avatar-err");
    if (avErr) avErr.textContent = "";
    const btn = $("#id-upload-btn");
    if (btn) { btn.disabled = true; btn.textContent = tx("identity.uploading", "处理中…"); }
    try {
      const dataUrl = await processAvatarFile(file);
      const prev = $("#id-av-preview");
      if (prev) {
        prev.innerHTML = `<img src="${esc(dataUrl)}" alt="${esc(tx("identity.avatarPreviewAlt", "当前 Collie 头像预览"))}" class="av-bitmap">`;
      }
      await saveIdentityPatch({ assistant_avatar: dataUrl });
      toast(tx("identity.avatarSavedToast", "头像已保存"));
    } catch (err) {
      if (avErr) avErr.textContent = identityErrorText(err);
      const prev = $("#id-av-preview");
      if (prev) prev.innerHTML = identityPreviewImgHTML();
    } finally {
      const b = $("#id-upload-btn");
      if (b) { b.disabled = false; b.textContent = tx("identity.upload", "上传头像"); }
    }
  });
  $("#prefs-body")?.addEventListener("input", (e) => {
    const input = e.target;
    if (!input || input.id !== "id-name-input") return;
    const cnt = $("#id-name-cnt");
    const n = runeCount(input.value);
    const max = identityProfile.max_name_runes || 32;
    if (cnt) {
      cnt.textContent = `${n}/${max}`;
      cnt.classList.toggle("is-over", n > max);
    }
    const nameErr = $("#id-name-err");
    if (nameErr && n <= max) nameErr.textContent = "";
  });

  $("#prefs-body")?.addEventListener("keydown", (e) => {
    const group = e.target.closest('.coat-pick[role="radiogroup"], .phrase-pick[role="radiogroup"], .seg[data-pref="lang"][role="radiogroup"], .seg[data-pref="font"][role="radiogroup"]');
    if (!group) return;
    const opts = [...group.querySelectorAll('button[role="radio"]')];
    const idx = opts.indexOf(e.target.closest('button[role="radio"]'));
    if (idx < 0 || !opts.length) return;
    let next = -1;
    if (e.key === "ArrowRight" || e.key === "ArrowDown") next = (idx + 1) % opts.length;
    else if (e.key === "ArrowLeft" || e.key === "ArrowUp") next = (idx - 1 + opts.length) % opts.length;
    else if (e.key === "Home") next = 0;
    else if (e.key === "End") next = opts.length - 1;
    if (next < 0) return;
    e.preventDefault();
    const prefKey = group.dataset.pref;
    const v = opts[next].dataset.v;
    if (prefKey === "lang") {
      if (window.CollieI18n) window.CollieI18n.setLang(v);
      else store.set("lang", v);
      renderPrefs();
      $(`.seg[data-pref="lang"] button[data-v="${CSS.escape(v)}"]`, $("#prefs-body"))?.focus();
    } else if (prefKey === "coat") {
      selectCoatPref(v, { focusRadio: true });
    } else if (prefKey === "font") {
      store.set("font", v);
      applyLook();
      renderPrefs();
      $(`.seg[data-pref="font"] button[data-v="${CSS.escape(v)}"]`, $("#prefs-body"))?.focus();
    } else if (prefKey === "phrasePack") {
      selectThinkingPhrasePack(v, { focusRadio: true });
    }
  });

  // ───────────────────────────── devices __S.view panel (lazy app-panels.js)
  const DEV_VER_FORCE_COOLDOWN_MS = 6000;
  const devVerCheck = { phase: "idle", inFlight: null, reqSeq: 0, lastForceAt: 0 };
  const devAgentsExpanded = new Set();
  let devAgentsRO = null;
  let devAgentsLastW = -1;
  let devAgentsFontsHooked = false;

  const DEV_RENAME_PENCIL_SVG = `<svg class="dev-rename-pencil" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z"/></svg>`;
  const devRenameKey = (kind, id) => kind + ":" + (id || "");
  function devRenameParseKey(key) {
    const i = String(key).indexOf(":");
    return { kind: key.slice(0, i), id: key.slice(i + 1) };
  }
  // Current {name (raw default), alias} for a rename row from the last payload.
  function devRowInfo(kind, id) {
    const r = __S.devPayload;
    if (!r) return { name: "", alias: "" };
    if (kind === "hub") return { name: r.hub?.name || "", alias: r.hub?.alias || "" };
    const d = (r.devices || []).find((x) => x.id === id);
    return d ? { name: d.name || "", alias: d.alias || "" } : { name: "", alias: "" };
  }
  function devRowDisplay(kind, id) {
    const info = devRowInfo(kind, id);
    return String(info.alias || "").trim() || info.name || "";
  }
  function devNameCellHTML(kind, id, name, alias) {
    const key = devRenameKey(kind, id);
    const raw = String(name || "");
    const al = String(alias || "").trim();
    const display = al || raw;
    if (devRename.key === key) {
      const draft = devRename.draft != null ? devRename.draft : display;
      return `<form class="dev-rename-form" data-dev-rename-form="${esc(key)}">
        <input type="text" class="dev-rename-input" data-dev-rename-input="${esc(key)}" maxlength="40" autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false"
          aria-label="${esc(tx("dev.renameInputAria", "自定义显示名，留空恢复默认名"))}"
          placeholder="${esc(tx("dev.renamePlaceholder", "留空使用默认名：{name}", { name: raw }))}"
          value="${esc(draft)}">
      </form>`;
    }
    const title = al
      ? tx("dev.renameRawTitle", "自定义名 · 原始名称：{name}（点击修改）", { name: raw })
      : tx("dev.renameNameTitle", "点击修改显示名");
    return `<button type="button" class="dev-name${al ? " is-aliased" : ""}" data-dev-rename="${esc(key)}"
      title="${esc(title)}" aria-label="${esc(tx("dev.renameAria", "修改显示名：{name}", { name: display }))}">
      <span class="dev-name-text">${esc(display)}</span>${DEV_RENAME_PENCIL_SVG}
    </button>`;
  }
  function devFocusRenameInput() {
    const inp = $("#devices-body")?.querySelector?.(".dev-rename-input");
    if (inp) { inp.focus?.(); if (typeof inp.select === "function") inp.select(); }
    return inp;
  }
  function devFocusRenameTrigger(key) {
    const btn = $("#devices-body")?.querySelector?.(`[data-dev-rename="${key}"]`);
    btn?.focus?.();
  }
  // Flush previous inline editor before opening another.
  async function startDevRename(key) {
    clearTimeout(devRename.timer);
    devRename.timer = 0;
    if (devRename.key && devRename.key !== key) {
      await commitDevRename(devRename.key, true);
      if (devRename.key) return; // previous save failed and kept its editor
    }
    const { kind, id } = devRenameParseKey(key);
    devRename.key = key;
    devRename.draft = devRowDisplay(kind, id);
    devRename.busy = false;
    await loadDevices();
    if (devRename.key === key) devFocusRenameInput();
  }
  function cancelDevRename(key) {
    if (devRename.key !== key) return;
    clearTimeout(devRename.timer);
    devRename.timer = 0;
    devRename.key = "";
    devRename.draft = "";
    devRename.busy = false;
    loadDevices().then(() => devFocusRenameTrigger(key));
  }
  async function commitDevRename(key, save) {
    if (!devRename.key || devRename.key !== key || devRename.busy) return;
    clearTimeout(devRename.timer);
    devRename.timer = 0;
    const body = $("#devices-body");
    const inp = body?.querySelector?.(".dev-rename-input");
    if (inp && inp.dataset.devRenameInput !== key) return;
    const { kind, id } = devRenameParseKey(key);
    const info = devRowInfo(kind, id);
    const hadAlias = !!String(info.alias || "").trim();
    const next = String(inp?.value != null ? inp.value : (devRename.draft || "")).trim();

    // Esc / explicit cancel: revert without a request.
    if (!save) { cancelDevRename(key); return; }
    // Empty input with no existing alias, or unchanged display: just close.
    if (next === "" && !hadAlias) { cancelDevRename(key); return; }
    if (next && next === (hadAlias ? String(info.alias).trim() : info.name)) {
      cancelDevRename(key);
      return;
    }

    devRename.busy = true;
    devRename.draft = next;
    if (inp) inp.disabled = true;
    const url = kind === "device"
      ? `/api/devices/${encodeURIComponent(id)}/rename`
      : "/api/machine/rename";
    const payload = kind === "device" ? { alias: next } : { id, alias: next };
    try {
      await api(url, { body: payload });
      devRename.key = "";
      devRename.draft = "";
      devRename.busy = false;
      toast(next === "" ? tx("dev.renameClearedToast", "已恢复默认名称") : tx("dev.renamedToast", "显示名已更新"));
      // Sync updated alias into shared machine state.
      try { setLocalState(await api("/api/state")); renderSide(); } catch {}
      await loadDevices();
    } catch (err) {
      devRename.busy = false;
      devRename.draft = next; // remember the attempted value for a later repaint
      // Keep draft in mounted editor for retry/Esc.
      if (inp && inp.isConnected) {
        inp.disabled = false;
        inp.focus?.();
        if (typeof inp.select === "function") inp.select();
      } else {
        await loadDevices();
        if (devRename.key === key) devFocusRenameInput();
      }
      toast(err.message || tx("dev.renameFailed", "改名失败，请重试"), "attn");
    }
  }

  let devOpenRAF = 0;
  function setHubAddOpen(open, { reset = false, focus = false, restoreFocus = false } = {}) {
    __S.devHubAddOpen = !!open;
    const body = $("#devices-body");
    if (!body) return;
    const form = body.querySelector?.("#add-hub");
    const toggle = body.querySelector?.("[data-hub-add-toggle]");
    const empty = body.querySelector?.(".dev-hubs-empty");
    if (!__S.devHubAddOpen && !restoreFocus && document.activeElement?.closest?.("#add-hub")) {
      document.activeElement.blur?.();
    }
    if (form) {
      if (reset) {
        if (typeof form.reset === "function") form.reset();
        const linkEl = form.querySelector?.('[name="link"]');
        const nameEl = form.querySelector?.('[name="name"]');
        const mutualEl = form.querySelector?.('[name="mutual"]');
        if (linkEl) {
          if (typeof form.reset !== "function") linkEl.value = "";
          linkEl.removeAttribute?.("aria-invalid");
        }
        if (nameEl && typeof form.reset !== "function") nameEl.value = "";
        if (mutualEl && typeof form.reset !== "function") mutualEl.checked = true;
      }
      form.hidden = !__S.devHubAddOpen;
    }
    if (toggle) {
      toggle.setAttribute?.("aria-expanded", __S.devHubAddOpen ? "true" : "false");
      toggle.hidden = __S.devHubAddOpen;
    }
    if (empty) {
      empty.hidden = __S.devHubAddOpen;
    }
    if (__S.devHubAddOpen && focus) {
      const linkEl = form?.querySelector?.('[name="link"]');
      linkEl?.focus?.();
    } else if (!__S.devHubAddOpen && restoreFocus) {
      toggle?.focus?.();
    }
  }
  function openDevices(restore = null) {
    clearInterval(__S.devTimer);
    setHubAddOpen(false, { reset: true });
    if (devOpenRAF && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(devOpenRAF);
      devOpenRAF = 0;
    }
    const body = $("#devices-body");
    if (restore) restoreSimpleScroll(body, restore);
    if (body?._devRendered && typeof requestAnimationFrame === "function") {
      devOpenRAF = requestAnimationFrame(() => {
        devOpenRAF = 0;
        if (__S.view === "devices") loadDevices(null);
      });
    } else {
      loadDevices(restore);
    }
    if (!document.hidden) __S.devTimer = setInterval(() => loadDevices(), 5000);
    triggerDeviceVersionCheck({ force: false });
  }
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) {
      if (__S.devTimer) { clearInterval(__S.devTimer); __S.devTimer = 0; }
      return;
    }
    if (__S.view === "devices" && __S.booted && !isLoginVisible()) {
      if (!__S.devTimer) __S.devTimer = setInterval(() => loadDevices(), 5000);
      loadDevices();
    }
  });

  const pairFlash = { browser: "", machine: "" }; // transient inline status line
  const pairFlashTimer = { browser: 0, machine: 0 };
  const pairRecon = { browser: null, machine: null }; // in-flight dedupe

  function pairFlashSet(kind, msg) {
    pairFlash[kind] = msg || "";
    if (pairFlashTimer[kind]) { clearTimeout(pairFlashTimer[kind]); pairFlashTimer[kind] = 0; }
    if (msg) {
      pairFlashTimer[kind] = setTimeout(() => {
        pairFlash[kind] = "";
        const el = document.querySelector(`[data-pair-status="${kind}"]`);
        if (el) el.textContent = "";
      }, 9000);
    }
  }

  async function reconcilePairKind(kind) {
    const cur = pairing[kind];
    if (!cur || !cur.code) return cur;
    if (pairRecon[kind]) return pairRecon[kind];
    pairRecon[kind] = (async () => {
      try {
        const st = await api(`/api/pair/status?code=${encodeURIComponent(cur.code)}`);
        if (pairing[kind]?.code !== cur.code) return pairing[kind]; // a manual rotate won the race
        if (st.state === "active") return cur;
        const reason = st.state === "expired"
          ? tx("dev.pairAutoExpired", "配对码已过期，已自动生成新码")
          : tx("dev.pairAutoUsed", "上一个配对码已被使用，已自动生成新码");
        await newCode(kind);
        pairFlashSet(kind, reason);
        return pairing[kind];
      } catch {
        return cur;
      } finally {
        pairRecon[kind] = null;
      }
    })();
    return pairRecon[kind];
  }

  // Manual 「换一个」: always mint a fresh code and tell the user inline.
  async function rotatePairKind(kind) {
    await newCode(kind);
    pairFlashSet(kind, tx("dev.pairRegenDone", "已生成新的配对码"));
  }

  const left = (p) => { const s = Math.max(0, Math.round((p.expires - Date.now()) / 1000)); return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`; };
  const INSTALL = "curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh -s --";
  let devAutoUpdateSaving = false;

  async function toggleAutoUpdate(btn) {
    if (devAutoUpdateSaving) return;
    const next = !__S.devAutoUpdate;
    devAutoUpdateSaving = true;
    if (btn) btn.disabled = true;
    try {
      const res = await patchHubSettings({ auto_update: next });
      const saved = res?.settings && typeof res.settings.auto_update === "boolean" ? res.settings.auto_update : next;
      __S.devAutoUpdate = saved;
      __S.versionInfo.auto_update = saved;
      if (btn) btn.setAttribute("aria-checked", saved ? "true" : "false");
      cacheSettingsData(res, true);
      if (!saved && updateFlow.phase === "queued" && updateFlow.pending?.source === "auto") {
        resetUpdateFlow(true);
        __S.versionInfo.pending_update = null;
        renderUpdateEntry();
      }
      toast(saved ? tx("dev.autoUpdateOnToast", "已开启自动更新") : tx("dev.autoUpdateOffToast", "已关闭自动更新"));
    } catch (err) {
      toast(err.message || tx("common.saveFailed", "保存失败"), "attn");
    } finally {
      devAutoUpdateSaving = false;
      if (btn) btn.disabled = false;
      if (__S.view === "devices") await loadDevices();
    }
  }
  function updateNoteState(id) {
    if (updateFlow.busy && updateFlow.currentId === id) {
      if (updateFlow.phase === "queued" && id === "") {
        return { cls: "queued", text: updateQueuedNoteText(updateFlow.pending, updateFlow.targetVersion), alert: false };
      }
      if (updateFlow.phase === "restarting") {
        return { cls: "busy", text: tx("upd.restartingNote", "正在切换到新版本…"), alert: false };
      }
      if (updateFlow.phase === "reconnecting") {
        return { cls: "busy", text: tx("upd.reconnectingNote", "节点已更新，正在等待重新上线…"), alert: false };
      }
      const ver = updateFlow.targetVersion || __S.versionInfo.latest || tx("upd.newVersion", "新版本");
      return { cls: "busy", text: tx("upd.downloadingNote", "正在下载并校验 {ver}，完成后自动重启（运行中的 agent 不受影响）…", { ver }), alert: false };
    }
    const err = updateFlow.errors.get(id);
    if (err) return { cls: "error", text: tx("upd.failedWith", "更新失败：{err}", { err }), alert: true };
    return null;
  }
  function updateBtnHtml(id, latest) {
    if (id === "" && canApplyQueuedAutoUpdate()) return esc(tx("upd.applyNow", "立即更新"));
    if (updateFlow.busy && updateFlow.currentId === id) {
      const label = updateFlow.phase === "queued"
        ? updateQueuedLabel()
        : updateFlow.phase === "restarting"
          ? tx("upd.restarting", "重启中…")
          : updateFlow.phase === "reconnecting"
            ? tx("upd.reconnecting", "重连中…")
            : tx("upd.updating", "更新中…");
      const spinner = updateFlow.phase === "queued" ? "" : '<span class="up-spin" aria-hidden="true"></span>';
      return `${spinner}<span>${esc(label)}</span>`;
    }
    if (updateFlow.errors.has(id)) return esc(latest ? tx("upd.retryTo", "重试更新到 {ver}", { ver: latest }) : tx("upd.retry", "重试更新"));
    return esc(latest ? tx("upd.toVer", "更新到 {ver}", { ver: latest }) : tx("upd.btn", "更新"));
  }
  function syncDeviceUpdateButtons() {
    if (__S.view !== "devices") return;
    const latest = __S.versionInfo.latest;
    for (const b of $$("#devices-body button[data-update]")) {
      const id = b.dataset.update;
      b.disabled = updateFlow.busy && (id !== "" || !canApplyQueuedAutoUpdate());
      const isMe = b.disabled && updateFlow.currentId === id;
      b.setAttribute("aria-busy", isMe ? "true" : "false");
      const nextHtml = updateBtnHtml(id, latest);
      if (b.innerHTML !== nextHtml) b.innerHTML = nextHtml;
    }
    for (const cb of $$("#devices-body button[data-update-cancel]")) {
      const showCancel = updateFlow.phase === "queued";
      cb.hidden = !showCancel;
      cb.disabled = !showCancel || updateFlow.canceling;
      const label = updateFlow.canceling ? tx("upd.canceling", "取消中…") : tx("common.cancel", "取消");
      if (cb.textContent !== label) cb.textContent = label;
    }
    for (const n of $$("#devices-body [data-update-note]")) {
      const st = updateNoteState(n.dataset.updateNote);
      if (!st) {
        n.hidden = true;
        n.className = "update-note";
        n.removeAttribute("role");
        n.textContent = "";
      } else {
        n.hidden = false;
        n.className = `update-note ${st.cls}`;
        if (st.alert) n.setAttribute("role", "alert"); else n.removeAttribute("role");
        n.textContent = st.text;
      }
    }
  }

  // Which agents a computer has: nothing when not known (an older node).
  const agentsTag = (list, key = "") => !Array.isArray(list) ? ""
    : list.length
      ? `<div class="dev-comp-agents"${key ? ` data-dev-agents-key="${esc(key)}"` : ""} title="${esc(tx("dev.agentsInstalledTitle", "这台电脑上装了的 agent"))}">${list.map((k) => `<span class="dev-agent-unit"><span class="dev-agent-name">${esc(AGENT_LABEL[k] || k)}</span></span>`).join("")}${list.length > 1 ? `<button type="button" class="dev-agents-more" data-dev-agents-toggle="${esc(key)}" aria-expanded="false" hidden></button>` : ""}</div>`
      : `<div class="dev-comp-agents"><span class="tag attn" title="${esc(tx("dev.noAgentsTitle", "找不到 claude、codex、agy、doubao、cursor-agent、pi、omp 命令：装一个，再重连这台电脑"))}">${esc(tx("dev.noAgentsTag", "没装 agent"))}</span></div>`;
  function devHomeDisplay(home) {
    const raw = String(home || "").trim();
    if (!raw) return "";
    const t = tilde(raw);
    const disp = t.replace(/\/+$/, "") || (t.startsWith("/") ? "/" : "");
    return !disp || disp === "~" ? "" : disp;
  }
  function disconnectDevAgentsObserver() {
    if (devAgentsRO) {
      try { devAgentsRO.disconnect(); } catch {}
      devAgentsRO = null;
    }
    devAgentsLastW = -1;
  }
  function layoutDevMetaRow(row) {
    const units = Array.from(row?.querySelectorAll?.(".dev-meta-unit") || []);
    if (!units.length) return;
    if (units.length === 1) {
      units[0].classList?.remove("is-line-end");
      return;
    }
    const tops = units.map((u) => {
      const r = u.getBoundingClientRect?.();
      return r && Number.isFinite(r.top) ? r.top : (u.offsetTop || 0);
    });
    for (let i = 0; i < units.length; i++) {
      const isLineEnd = i < units.length - 1 && tops[i + 1] > tops[i] + 2;
      units[i].classList?.toggle("is-line-end", isLineEnd);
    }
  }
  function layoutDevAgentsRow(row) {
    if (!row) return;
    const units = Array.from(row.querySelectorAll?.(".dev-agent-unit") || []);
    const btn = row.querySelector?.(".dev-agents-more");
    if (!units.length) return;
    if (units.length <= 1 || !btn) {
      for (const u of units) {
        u.hidden = false;
        u.classList?.remove("is-folded-last", "is-line-end", "is-clamped");
      }
      if (btn) btn.hidden = true;
      row.classList?.remove("is-expanded");
      return;
    }

    const rectW = row.getBoundingClientRect?.().width || 0;
    const clientW = row.clientWidth || 0;
    const avail = rectW > 0 && clientW > 0 ? Math.min(rectW, clientW) : (rectW || clientW);
    if (avail <= 0) return;

    const key = row.dataset?.devAgentsKey || "";
    const expanded = !!(key && devAgentsExpanded.has(key));

    // Measure intrinsic single-line widths with all units un-clamped.
    row.classList?.remove("is-expanded");
    for (const u of units) {
      u.hidden = false;
      u.classList?.remove("is-folded-last", "is-line-end", "is-clamped");
    }
    btn.hidden = true;
    btn.classList?.remove("is-collapse");

    const cs = typeof getComputedStyle === "function" ? getComputedStyle(row) : null;
    const parsedGap = cs ? parseFloat(cs.columnGap) : NaN;
    const gap = Number.isFinite(parsedGap) ? parsedGap : 5;

    const fullW = [];
    const nameW = [];
    let allWidth = 0;
    for (let i = 0; i < units.length; i++) {
      const u = units[i];
      const ur = u.getBoundingClientRect?.();
      const fw = ur && Number.isFinite(ur.width) ? ur.width : 0;
      const nameEl = u.querySelector?.(".dev-agent-name");
      const nr = nameEl?.getBoundingClientRect?.();
      const nw = nr && Number.isFinite(nr.width) && nr.width > 0 ? nr.width : fw;
      fullW.push(fw);
      nameW.push(nw);
      allWidth += fw;
    }
    allWidth += gap * (units.length - 1);

    if (allWidth <= avail) {
      if (key) devAgentsExpanded.delete(key);
      return;
    }

    if (expanded) {
      row.classList?.add("is-expanded");
      const collapseLabel = tx("dev.agentsCollapse", "收起");
      const collapseAria = tx("dev.agentsCollapseAria", "收起引擎列表");
      btn.hidden = false;
      btn.classList?.add("is-collapse");
      btn.textContent = collapseLabel;
      btn.setAttribute("aria-expanded", "true");
      btn.setAttribute("aria-label", collapseAria);
      btn.title = collapseAria;

      const tops = units.map((u) => {
        const r = u.getBoundingClientRect?.();
        return r && Number.isFinite(r.top) ? r.top : (u.offsetTop || 0);
      });
      for (let i = 0; i < units.length - 1; i++) {
        units[i].classList?.toggle("is-line-end", tops[i + 1] > tops[i] + 2);
      }
      return;
    }

    btn.hidden = false;
    btn.textContent = "+" + (units.length - 1);
    const br = btn.getBoundingClientRect?.();
    const btnW = br && Number.isFinite(br.width) && br.width > 0 ? br.width : 28;

    let fit = 1;
    let prefixFull = 0;
    for (let i = 0; i < units.length - 1; i++) {
      const count = i + 1;
      const needed = prefixFull + nameW[i] + gap * count + btnW;
      if (needed <= avail) {
        fit = count;
      } else {
        break;
      }
      prefixFull += fullW[i];
    }

    const hiddenCount = units.length - fit;
    for (let i = 0; i < units.length; i++) {
      units[i].hidden = i >= fit;
      units[i].classList?.toggle("is-folded-last", i === fit - 1);
    }
    if (fit === 1 && nameW[0] + gap + btnW > avail) {
      units[0].classList?.add("is-clamped");
    }

    const hiddenNames = units.slice(fit).map((u) => {
      const nameEl = u.querySelector?.(".dev-agent-name");
      return String(nameEl ? nameEl.textContent : u.textContent || "").trim();
    }).filter(Boolean);
    const moreAria = tx("dev.agentsMoreAria", "展开其余 {n} 个引擎", { n: hiddenCount });
    const listSep = tx("dev.agentsListSep", "、");
    btn.hidden = false;
    btn.classList?.remove("is-collapse");
    btn.textContent = "+" + hiddenCount;
    btn.setAttribute("aria-expanded", "false");
    btn.setAttribute("aria-label", moreAria);
    btn.title = hiddenNames.length
      ? tx("dev.agentsMoreTip", "展开其余 {n} 个：{list}", { n: hiddenCount, list: hiddenNames.join(listSep) })
      : moreAria;
  }
  function layoutAllDevAgents(body = $("#devices-body")) {
    if (!body) return;
    for (const row of body.querySelectorAll?.(".dev-comp-agents") || []) {
      layoutDevAgentsRow(row);
    }
    for (const meta of body.querySelectorAll?.(".dev-comp-meta") || []) {
      layoutDevMetaRow(meta);
    }
  }
  function bindDevAgentsLayout(body = $("#devices-body")) {
    if (!body) return;
    layoutAllDevAgents(body);
    const card = body.querySelector?.(".dev-computers-card");
    if (!card || typeof ResizeObserver !== "function") return;
    disconnectDevAgentsObserver();
    devAgentsLastW = card.clientWidth || card.getBoundingClientRect?.().width || -1;
    devAgentsRO = new ResizeObserver((entries) => {
      if (__S.view !== "devices") return;
      const entry = entries[entries.length - 1];
      const w = entry?.contentRect?.width ?? card.clientWidth ?? 0;
      if (w <= 0 || Math.abs(w - devAgentsLastW) < 1) return;
      devAgentsLastW = w;
      layoutAllDevAgents(body);
    });
    try { devAgentsRO.observe(card); } catch {}
    if (!devAgentsFontsHooked && typeof document !== "undefined" && document.fonts?.ready?.then) {
      devAgentsFontsHooked = true;
      document.fonts.ready.then(() => {
        if (__S.view === "devices") layoutAllDevAgents($("#devices-body"));
      }).catch(() => {});
    }
  }
  function toggleDevAgents(btn) {
    const key = btn?.dataset?.devAgentsToggle;
    const row = btn?.closest?.(".dev-comp-agents");
    if (!key || !row) return;
    if (devAgentsExpanded.has(key)) devAgentsExpanded.delete(key);
    else devAgentsExpanded.add(key);
    layoutDevAgentsRow(row);
  }
  const HERDR_MIN_VER = "0.9.0";
  const HERDR_UPGRADE_CMD = "curl -fsSL https://herdr.dev/install.sh | sh";
  const parseSemverParts = (v) => {
    const m = String(v || "").trim().match(/^v?(\d+)\.(\d+)(?:\.(\d+))?/i);
    return m ? [Number(m[1]), Number(m[2]), Number(m[3] || 0)] : null;
  };
  const isHerdrOld = (have, minVer = HERDR_MIN_VER) => {
    const a = parseSemverParts(have);
    const b = parseSemverParts(minVer || HERDR_MIN_VER);
    if (!a || !b) return false;
    for (let i = 0; i < 3; i++) {
      if (a[i] !== b[i]) return a[i] < b[i];
    }
    return false;
  };
  const herdrVerTag = (have, minVer = HERDR_MIN_VER) => !have || !isHerdrOld(have, minVer) ? ""
    : `<span class="tag attn" title="${esc(tx("dev.herdrOldTitle", "当前 herdr {have} 低于推荐基线 {min}+，请升级以避免 Codex 启动吞指令", { have, min: minVer }))}">herdr ${esc(have)} → ${esc(minVer)}+</span>`;
  const herdrUpgradeRow = (have, minVer = HERDR_MIN_VER) => {
    if (!have || !isHerdrOld(have, minVer)) return "";
    return `<div class="update-cmd"><p class="pair-hint">${esc(tx("dev.herdrOldRow", "herdr {have} 偏旧（需 {min}+），在这台电脑上运行以升级：", { have, min: minVer }))}</p><div class="code"><span>${esc(HERDR_UPGRADE_CMD)}</span><button class="icon-btn" data-copy="${esc(HERDR_UPGRADE_CMD)}" title="${esc(tx("common.copy", "复制"))}"><svg viewBox="0 0 24 24"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg></button></div></div>`;
  };
  const verTag = (have, latest, cmd) => !have ? "" : isOld(have, latest)
    ? `<span class="tag attn" title="${esc(tx("dev.updateCmdTitle", "更新：{cmd}", { cmd }))}">${esc(have)} → ${esc(latest)}</span>` : `<span class="dev-meta-code">${esc(have)}</span>`;
  const devMetaHTML = (parts) => {
    const items = parts.filter(Boolean);
    if (!items.length) return "";
    return `<div class="dev-comp-meta">${items.map((item, i) => `<span class="dev-meta-unit">${item}${i < items.length - 1 ? '<span class="dev-meta-sep" aria-hidden="true">·</span>' : ""}</span>`).join("")}</div>`;
  };
  function effectiveDeviceLatest(r) {
    const rl = r?.latest || "";
    const vl = __S.versionInfo.latest || "";
    if (!vl) return rl;
    if (!rl) return vl;
    return isOld(rl, vl) ? vl : rl;
  }
  function hubVerStatusMeta(have) {
    const ver = String(have || "");
    const phase = devVerCheck.phase;
    if (phase === "checking") {
      const text = tx("upd.checkChecking", "检查中…");
      return {
        cls: "ver-recheck is-checking",
        text,
        showState: true,
        busy: true,
        title: tx("upd.checkCheckingTip", "正在检查最新版本…"),
        aria: tx("upd.checkCheckingAria", "{ver} 检查中…", { ver }),
      };
    }
    if (phase === "latest") {
      const text = tx("upd.checkLatest", "已是最新");
      return {
        cls: "ver-recheck is-latest",
        text,
        showState: true,
        busy: false,
        title: tx("upd.checkLatestTip", "点击再次检查更新"),
        aria: tx("upd.checkLatestAria", "{ver} 已是最新，点击再次检查更新", { ver }),
      };
    }
    return {
      cls: phase === "failed" ? "ver-recheck is-failed" : "ver-recheck",
      text: "",
      showState: false,
      busy: false,
      title: tx("upd.checkRetryTip", "点击检查更新"),
      aria: tx("upd.checkRetryAria", "{ver}，点击检查更新", { ver }),
    };
  }
  function hubVerTag(have, latest, cmd) {
    if (!have) return "";
    if (isOld(have, latest)) {
      const checking = devVerCheck.phase === "checking"
        ? `<span class="ver-state is-checking" aria-busy="true">${esc(tx("upd.checkChecking", "检查中…"))}</span>`
        : "";
      return `<span class="ver-wrap is-outdated" data-hub-ver-wrap="${esc(have)}"><span class="tag attn" title="${esc(tx("dev.updateCmdTitle", "更新：{cmd}", { cmd }))}">${esc(have)} → ${esc(latest)}</span>${checking}</span>`;
    }
    const st = hubVerStatusMeta(have);
    return `<button type="button" class="${st.cls}" data-ver-recheck data-hub-ver="${esc(have)}"${st.busy ? ' aria-disabled="true" aria-busy="true"' : ""} title="${esc(st.title)}" aria-label="${esc(st.aria)}"><span class="ver-num">${esc(have)}</span><span class="ver-state"${st.showState ? "" : " hidden"}>${esc(st.text)}</span></button>`;
  }
  function syncHubVersionStatus() {
    if (__S.view !== "devices") return;
    const body = $("#devices-body");
    if (!body) return;
    const btn = body.querySelector?.("[data-ver-recheck]");
    if (btn) {
      const have = btn.dataset?.hubVer || __S.devPayload?.hub?.version || __S.versionInfo.version || "";
      const st = hubVerStatusMeta(have);
      btn.className = st.cls;
      if (st.busy) {
        btn.setAttribute("aria-disabled", "true");
        btn.setAttribute("aria-busy", "true");
      } else {
        btn.removeAttribute("aria-disabled");
        btn.removeAttribute("aria-busy");
      }
      btn.title = st.title;
      btn.setAttribute("aria-label", st.aria);
      const stateEl = btn.querySelector?.(".ver-state");
      if (stateEl) {
        stateEl.hidden = !st.showState;
        setText(stateEl, st.text);
      }
      return;
    }
    const wrap = body.querySelector?.("[data-hub-ver-wrap]");
    if (wrap) {
      let stateEl = wrap.querySelector?.(".ver-state");
      if (devVerCheck.phase === "checking") {
        if (!stateEl && typeof document.createElement === "function") {
          stateEl = document.createElement("span");
          stateEl.className = "ver-state is-checking";
          stateEl.setAttribute("aria-busy", "true");
          wrap.appendChild(stateEl);
        }
        if (stateEl) {
          stateEl.hidden = false;
          setText(stateEl, tx("upd.checkChecking", "检查中…"));
        }
      } else if (stateEl) {
        stateEl.hidden = true;
        setText(stateEl, "");
      }
    }
  }
  async function triggerDeviceVersionCheck({ force = false } = {}) {
    if (isLoginVisible()) return;
    if (devVerCheck.inFlight) {
      syncHubVersionStatus();
      return devVerCheck.inFlight;
    }
    const now = Date.now();
    if (force && devVerCheck.lastForceAt && now - devVerCheck.lastForceAt < DEV_VER_FORCE_COOLDOWN_MS) {
      return;
    }
    if (force) devVerCheck.lastForceAt = now;
    const seq = ++devVerCheck.reqSeq;
    const prevRenderedLatest = __S.devPayload ? effectiveDeviceLatest(__S.devPayload) : (__S.versionInfo.latest || "");
    devVerCheck.phase = "checking";
    syncHubVersionStatus();

    const qs = force ? "?refresh=1&force=1" : "?refresh=1";
    const run = (async () => {
      try {
        const r = await api("/api/version" + qs, { timeout: 10000 });
        if (seq !== devVerCheck.reqSeq) return;
        __S.lastVersionCheckAt = Date.now();
        const nextLatest = r.latest || __S.versionInfo.latest || "";
        if (typeof r.auto_update === "boolean") __S.devAutoUpdate = r.auto_update;
        __S.versionInfo = {
          version: r.version || __S.versionInfo.version || "",
          latest: nextLatest,
          outdated: Array.isArray(r.outdated) ? r.outdated : [],
          machines: Array.isArray(r.machines) ? r.machines : [],
          pending_update: r.pending_update || null,
          update_error: r.update_error || null,
          auto_update: typeof r.auto_update === "boolean" ? r.auto_update : __S.devAutoUpdate,
        };
        const checkFailed = r.check_status === "error" || r.check_status === "timeout" || !r.latest;
        if (r.latest) __S.versionRetries = 0;
        const hubVer = r.version || __S.devPayload?.hub?.version || __S.versionInfo.version || "";
        if (checkFailed) {
          devVerCheck.phase = "failed";
        } else if (isOld(hubVer, r.latest)) {
          devVerCheck.phase = "outdated";
        } else {
          devVerCheck.phase = "latest";
        }
        syncPendingUpdateFromServer(r.pending_update || null, r.update_error || null, { version: r.version });
        renderUpdateEntry();
        const anyOutdatedChanged = !!(__S.devPayload && nextLatest !== prevRenderedLatest) && (
          isOld(__S.devPayload.hub?.version, nextLatest) !== isOld(__S.devPayload.hub?.version, prevRenderedLatest)
          || (__S.devPayload.devices || []).some((d) => d.kind === "machine" && isOld(d.version, nextLatest) !== isOld(d.version, prevRenderedLatest))
        );
        if (__S.devPayload && nextLatest) __S.devPayload.latest = nextLatest;
        if (__S.view === "devices") {
          if (anyOutdatedChanged) {
            loadDevices();
          } else {
            syncHubVersionStatus();
          }
        }
      } catch {
        if (seq !== devVerCheck.reqSeq) return;
        devVerCheck.phase = "failed";
        syncHubVersionStatus();
      } finally {
        if (devVerCheck.inFlight === run) devVerCheck.inFlight = null;
      }
    })();
    devVerCheck.inFlight = run;
    return run;
  }
  const updateRow = (have, latest, cmd, note, id, name) => {
    const hubQueued = id === "" && updateFlow.phase === "queued" && !!updateFlow.pending;
    const effLatest = latest || (hubQueued ? updateFlow.pending.version : "");
    if (!hubQueued && !isOld(have, effLatest)) return "";
    const busy = updateFlow.busy && (id !== "" || !canApplyQueuedAutoUpdate());
    const isMe = busy && updateFlow.currentId === id;
    const st = updateNoteState(id);
    const noteHtml = st
      ? `<div class="update-note ${st.cls}" data-update-note="${esc(id)}"${st.alert ? ' role="alert"' : ""}>${esc(st.text)}</div>`
      : `<div class="update-note" data-update-note="${esc(id)}" hidden></div>`;
    const cancelBtnHtml = id === ""
      ? `<button type="button" class="btn small ghost" data-update-cancel${hubQueued ? "" : " hidden"}${!hubQueued || updateFlow.canceling ? " disabled" : ""}>${esc(updateFlow.canceling ? tx("upd.canceling", "取消中…") : tx("common.cancel", "取消"))}</button>`
      : "";
    return `<div class="update-cmd"><p class="pair-hint">${esc(tx("upd.newVerRow", "有新版本 {ver}。", { ver: effLatest }))}<button class="btn small primary" data-update="${esc(id)}" data-name="${esc(name)}" aria-busy="${isMe ? "true" : "false"}"${busy ? " disabled" : ""}>${updateBtnHtml(id, effLatest)}</button>${cancelBtnHtml}</p>${noteHtml}<p class="pair-hint muted">${esc(tx("upd.manualFallback", "如果自动更新失败或需要手动安装，在这台电脑上运行{note}：", { note: note ? ` (${note})` : "" }))}</p><div class="code"><span>${esc(cmd)}</span><button class="icon-btn" data-copy="${esc(cmd)}" title="${esc(tx("common.copy", "复制"))}"><svg viewBox="0 0 24 24"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg></button></div></div>`;
  };

  async function loadDevices(restore = null) {
    if (isLoginVisible() || document.hidden) return;
    const body = $("#devices-body");
    const keepTop = !restore && body.clientHeight > 0 ? { scrollTop: body.scrollTop, atBottom: body.scrollHeight - body.scrollTop - body.clientHeight <= AT_BOTTOM_PX } : null;
    let r;
    try { r = await api("/api/devices"); } catch (err) { body.innerHTML = `<p class="panel-intro">${esc(err.message)}</p>`; return; }
    __S.devPayload = r;
    if (typeof r.auto_update === "boolean") {
      __S.devAutoUpdate = r.auto_update;
      __S.versionInfo.auto_update = r.auto_update;
    }
    if (r.pending_update !== undefined || r.update_error !== undefined) {
      syncPendingUpdateFromServer(r.pending_update || null, r.update_error || null, { version: r.hub?.version });
    }
    if (__S.view !== "devices") return;
    const latestVer = effectiveDeviceLatest(r);
    if (r.latest && (!__S.versionInfo.latest || isOld(__S.versionInfo.latest, r.latest))) {
      __S.versionInfo.latest = r.latest;
      if (r.hub?.version) __S.versionInfo.version = r.hub.version;
      if (!devVerCheck.inFlight) checkUpdates();
    }
    const addrs = r.addresses || [];
    if (!addrs.includes(__S.devAddr)) __S.devAddr = addrs[0] || location.origin;
    await Promise.all([reconcilePairKind("browser"), reconcilePairKind("machine")]);
    const fresh = (k) => pairing[k] && pairing[k].expires - Date.now() > 15000;
    if (!fresh("browser")) await newCode("browser").catch(() => {});
    const pb = pairing.browser;
    const phoneURL = pb ? `${__S.devAddr}/?pair=${pb.code}` : "";
    const pm = fresh("machine") ? pairing.machine : null;
    const nodeCmd = pm ? `collie node --hub ${__S.devAddr} --code ${pm.code}` : "";
    const installCmd = pm ? `curl -fsSL https://lihuanyu0w0.github.io/collie/install.sh | sh -s -- node --hub ${__S.devAddr} --code ${pm.code}` : "";
    const machines = r.devices.filter((d) => d.kind === "machine");
    const browsers = r.devices.filter((d) => d.kind !== "machine");
    const dispName = (d) => String(d?.alias || "").trim() || d?.name || "";
    const hubDisplay = String(r.hub?.alias || "").trim() || r.hub?.name || "";
    const addrSel = addrs.length > 1 ? `<label class="addr-pick">${esc(tx("dev.addrLabel", "用这个地址"))}<select id="dev-addr" data-pick="compact">${addrs.map((a) => `<option ${a === __S.devAddr ? "selected" : ""}>${esc(a)}</option>`).join("")}</select></label>` : "";
    const keepOpen = (__S.pickOpen && __S.pickOpen.id === "dev-addr") || document.activeElement?.id === "dev-addr" || (__S.devHubAddOpen && document.activeElement?.closest?.("#add-hub"));
    if (keepOpen) return; // don't redraw under an open select or a half-typed form
    const devSig = JSON.stringify({
      r,
      latestVer,
      devAddr: __S.devAddr,
      pbCode: pb?.code || "",
      pmCode: pm?.code || "",
      pbFlash: pairFlash.browser,
      pmFlash: pairFlash.machine,
      hubs: __S.hubs.map((h) => [h.key, h.name, h.url, !!remote.get(h.key)?.online]),
      hubAddOpen: __S.devHubAddOpen,
      upBusy: updateFlow.busy,
      upPhase: updateFlow.phase,
      upCur: updateFlow.currentId,
      upCanceling: updateFlow.canceling,
      upPend: updateFlow.pending ? [updateFlow.pending.version, updateFlow.pending.state, updateFlow.pending.reason, updateFlow.pending.download_state, updateFlow.pending.source] : null,
      upErrs: [...updateFlow.errors.entries()],
      autoUpd: __S.devAutoUpdate,
      autoUpdSaving: devAutoUpdateSaving,
      // Exclude live draft from paint signature to preserve composition.
      renameKey: devRename.key,
    });
    if (body._devSig === devSig && body._devRendered) {
      const bLeft = body.querySelector('[data-pair-left="browser"]');
      if (bLeft && pb) setText(bLeft, left(pb));
      const mLeft = body.querySelector('[data-pair-left="machine"]');
      if (mLeft && pm) setText(mLeft, left(pm));
      bindDevAgentsLayout(body);
      if (restore) restoreSimpleScroll(body, restore);
      return;
    }
    const typed = __S.devHubAddOpen
      ? [...body.querySelectorAll("#add-hub input")].map((i) => (i.type === "checkbox" ? Boolean(i.checked) : i.value))
      : [];
    body._devSig = devSig;
    body._devRendered = true;

    const hubHome = devHomeDisplay(r.hub.home);
    const hubMeta = devMetaHTML([
      hubHome ? `<span class="dev-meta-code is-path">${esc(hubHome)}</span>` : "",
      hubVerTag(r.hub.version, latestVer, INSTALL + " hub"),
      r.hub.herdr ? herdrVerTag(r.hub.herdr_version, r.hub.min_herdr_version || HERDR_MIN_VER) : "",
    ]);
    const hubNote = r.hub.herdr ? "" : `<div class="dev-comp-note">${esc(tx("dev.hubNoHerdr", "没检测到 herdr，这台只当 hub 用"))}</div>`;
    const hubUpgrades = `${updateRow(r.hub.version, latestVer, INSTALL + " hub", tx("dev.hubUpdateNote", "装 hub 时加过 --url 等参数的话照样带上"), "", hubDisplay)}${r.hub.herdr ? herdrUpgradeRow(r.hub.herdr_version, r.hub.min_herdr_version || HERDR_MIN_VER) : ""}`;
    const machineRow = (d) => {
      const homeDisp = devHomeDisplay(d.home);
      const meta = devMetaHTML([
        homeDisp ? `<span class="dev-meta-code is-path">${esc(homeDisp)}</span>` : "",
        d.os ? `<span class="dev-meta-code">${esc(d.os)}</span>` : "",
        verTag(d.version, latestVer, INSTALL + " node"),
        d.online ? herdrVerTag(d.herdr_version, r.hub.min_herdr_version || HERDR_MIN_VER) : "",
        !d.online && d.last_seen ? `<span class="dev-meta-time">${esc(tx("dev.lastSeen", "上次 {time}", { time: when(d.last_seen) }))}</span>` : "",
      ]);
      const stateText = d.online ? tx("common.online", "在线") : tx("dev.offline", "离线");
      const nameDisp = dispName(d);
      const upgrades = `${updateRow(d.version, latestVer, INSTALL + " node", "", d.id, nameDisp)}${d.online ? herdrUpgradeRow(d.herdr_version, r.hub.min_herdr_version || HERDR_MIN_VER) : ""}`;
      return `<li class="dev-comp${d.online ? "" : " is-offline"}">
          <span class="dev-comp-indicator" aria-hidden="true"><span class="dot ${d.online ? "online" : "offline"}"></span></span>
          <div class="dev-comp-main">
            <div class="dev-comp-head">
              <div class="dev-comp-id">${devNameCellHTML("machine", d.id, d.name, d.alias)}</div>
              <div class="dev-comp-right"><span class="dev-comp-state ${d.online ? "is-online" : "is-offline"}">${esc(stateText)}</span><span class="dev-comp-sep" aria-hidden="true"></span><button type="button" class="dev-comp-remove" data-del-dev="${esc(d.id)}" data-name="${esc(nameDisp)}" aria-label="${esc(tx("dev.removeAria", "移除 {name}", { name: nameDisp }))}">${esc(tx("common.remove", "移除"))}</button></div>
            </div>
            ${d.online ? agentsTag(d.agents, "machine:" + d.id) : ""}
            ${meta}
            ${upgrades}
          </div>
        </li>`;
    };

    const otherHubRow = (h) => {
      const on = !!remote.get(h.key)?.online;
      const stateText = on ? tx("common.online", "在线") : tx("dev.unreachable", "连不上");
      const safeUrl = parseSafeHubUrl(h.url);
      const openTip = tx("hub.openAria", "切换到 {name}", { name: h.name });
      const newTabTip = tx("hub.openNewTabAria", "新标签打开 {name}", { name: h.name });
      const openActs = safeUrl
        ? `<a class="dev-hub-open" href="${esc(safeUrl)}" data-hub-switch="${esc(h.key)}" title="${esc(openTip)}" aria-label="${esc(openTip)}">${esc(tx("hub.open", "打开"))}</a><a class="dev-hub-ext" href="${esc(safeUrl)}" target="_blank" rel="noopener noreferrer" data-hub-switch="${esc(h.key)}" data-hub-newtab="1" title="${esc(newTabTip)}" aria-label="${esc(newTabTip)}">${hubSwitchExtSVG()}</a>`
        : "";
      return `<li class="dev-comp${on ? "" : " is-offline"} dev-hub-row">
          <span class="dev-comp-indicator" aria-hidden="true"><span class="dot ${on ? "online" : "offline"}"></span></span>
          <div class="dev-comp-main">
            <div class="dev-comp-head">
              <div class="dev-comp-id"><span class="dev-hub-name">${esc(h.name)}</span></div>
              <div class="dev-comp-right"><span class="dev-comp-state ${on ? "is-online" : "is-offline"}">${esc(stateText)}</span>${openActs}<span class="dev-comp-sep" aria-hidden="true"></span><button type="button" class="dev-comp-remove" data-del-hub="${esc(h.key)}" data-name="${esc(h.name)}" aria-label="${esc(tx("dev.removeAria", "移除 {name}", { name: h.name }))}">${esc(tx("common.remove", "移除"))}</button></div>
            </div>
            <div class="dev-comp-meta"><span class="dev-meta-code is-path">${esc(h.url)}</span></div>
          </div>
        </li>`;
    };

    $("#devices-body").innerHTML = `
      <p class="panel-intro">${tx("dev.introHtml", "Collie 适合放在一台常开的开发机上当 hub：手机、平板和浏览器只连 hub；你的 Mac 等电脑运行 <code>collie node</code> 主动连上来，hub 就能在上面开 agent、看对话、处理确认。不用开端口，也不需要 SSH。")}</p>

      <div class="pair-grid">
        <div class="card pair-card">
          <div class="card-h">${esc(tx("dev.pairPhoneTitle", "连接手机或平板"))}</div>
          <div class="qr-wrap">${pb ? `<img class="qr" alt="${esc(tx("dev.pairQrAlt", "配对二维码"))}" src="demo-qr.png?text=${encodeURIComponent(phoneURL)}">` : ""}</div>
          <p class="pair-hint">${tx("dev.pairPhoneHintHtml", '用相机扫一下，在浏览器里打开即可，之后可「添加到主屏幕」。<b data-pair-left="browser">{left}</b> 内有效，只能用一次。', { left: pb ? left(pb) : "" })}</p>
          <div class="code"><span>${esc(phoneURL)}</span><button class="icon-btn" data-copy="${esc(phoneURL)}" title="${esc(tx("common.copy", "复制"))}"><svg viewBox="0 0 24 24"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg></button></div>
          <p class="pair-status${pairFlash.browser ? " is-flash" : ""}" data-pair-status="browser" role="status" aria-live="polite">${esc(pairFlash.browser)}</p>
          <button type="button" class="btn ghost small pair-regen" data-pair-regen="browser"><svg viewBox="0 0 24 24" width="13" height="13" aria-hidden="true"><path d="M20 12a8 8 0 1 1-2.34-5.66M20 4v4h-4" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>${esc(tx("dev.pairRegen", "换一个"))}</button>
          ${addrSel}
        </div>

        <div class="card pair-card">
          <div class="card-h">${esc(tx("dev.pairMachineTitle", "连接一台电脑"))}</div>
          <p class="pair-hint">${esc(tx("dev.pairMachineIntro", "在那台电脑（macOS / Linux / WSL2）上运行下面命令，自动下载预编译程序、补装 herdr 并注册后台服务常驻："))}</p>
          ${pm ? `<div class="code big"><span>${esc(installCmd)}</span><button class="icon-btn" data-copy="${esc(installCmd)}" title="${esc(tx("common.copy", "复制"))}"><svg viewBox="0 0 24 24"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg></button></div>
               <p class="pair-hint">${esc(tx("dev.pairMachineInstalled", "已经装了 collie 的话："))}</p>
               <div class="code"><span>${esc(nodeCmd)}</span><button class="icon-btn" data-copy="${esc(nodeCmd)}" title="${esc(tx("common.copy", "复制"))}"><svg viewBox="0 0 24 24"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg></button></div>
               <p class="pair-hint">${tx("dev.pairMachineValidHtml", '<b data-pair-left="machine">{left}</b> 内有效，只能用一次。之后它会自动重连。', { left: left(pm) })}</p>
               <p class="pair-status${pairFlash.machine ? " is-flash" : ""}" data-pair-status="machine" role="status" aria-live="polite">${esc(pairFlash.machine)}</p>
               <button type="button" class="btn ghost small pair-regen" data-pair-regen="machine"><svg viewBox="0 0 24 24" width="13" height="13" aria-hidden="true"><path d="M20 12a8 8 0 1 1-2.34-5.66M20 4v4h-4" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/></svg>${esc(tx("dev.pairRegen", "换一个"))}</button>`
             : `<button class="btn primary small" id="new-node-code">${esc(tx("dev.pairMachineGenBtn", "生成连接命令"))}</button>`}
          <p class="pair-hint muted">${esc(tx("dev.pairMachineNetHint", "需要这台电脑能访问该地址（同一内网或 VPN）。"))}</p>
        </div>
      </div>

      <div class="card dev-computers-card"><div class="card-h dev-comp-card-h"><span>${esc(tx("dev.computersTitle", "电脑"))}</span><div class="dev-auto-upd" title="${esc(tx("dev.autoUpdateTip", "新正式版下载完成后自动安装（跳过开发版与跨大版本）"))}"><span class="dev-auto-upd-lbl" id="dev-auto-upd-lbl">${esc(tx("dev.autoUpdate", "自动更新"))}</span><button type="button" class="switch dev-auto-upd-sw" role="switch" aria-checked="${__S.devAutoUpdate ? "true" : "false"}" aria-labelledby="dev-auto-upd-lbl" data-act="toggle-auto-update"${devAutoUpdateSaving ? " disabled" : ""}></button></div></div><ul class="rows dev-comp-list" role="list">
        <li class="dev-comp${r.hub.herdr ? "" : " is-offline"}">
          <span class="dev-comp-indicator" aria-hidden="true"><span class="dot ${r.hub.herdr ? "online" : "offline"}"></span></span>
          <div class="dev-comp-main">
            <div class="dev-comp-head">
              <div class="dev-comp-id">${devNameCellHTML("hub", "", r.hub.name, r.hub.alias)}<span class="dev-hub-badge">hub</span></div>
              ${r.hub.herdr ? `<div class="dev-comp-right"><span class="dev-comp-state is-online">${esc(tx("common.online", "在线"))}</span></div>` : ""}
            </div>
            ${agentsTag(r.hub.agents, "hub")}
            ${hubNote}
            ${hubMeta}
            ${hubUpgrades}
          </div>
        </li>
        ${machines.map(machineRow).join("")}
      </ul></div>

      <div class="card dev-hubs-card">
        <div class="card-h">
          <span>${esc(tx("dev.otherHubsTitle", "其他 hub"))}</span>
          <button type="button" class="dev-hub-add-btn" data-hub-add-toggle aria-expanded="${__S.devHubAddOpen ? "true" : "false"}" aria-controls="add-hub" aria-label="${esc(tx("dev.addHubOpenAria", "添加其他 hub"))}"${__S.devHubAddOpen ? " hidden" : ""}><svg class="dev-hub-add-ico" viewBox="0 0 16 16" aria-hidden="true"><path d="M8 3.25v9.5M3.25 8h9.5"/></svg><span>${esc(tx("common.add", "添加"))}</span></button>
        </div>
        ${__S.hubs.length
          ? `<ul class="rows dev-comp-list dev-hub-list" role="list">${__S.hubs.map(otherHubRow).join("")}</ul>`
          : `<p class="dev-hubs-empty"${__S.devHubAddOpen ? " hidden" : ""}>${esc(tx("dev.otherHubsDesc", "连接别的网络里的 Collie hub，在同一侧栏查看"))}</p>`}
        <form id="add-hub" class="hub-add" aria-label="${esc(tx("dev.addHubOpenAria", "添加其他 hub"))}"${__S.devHubAddOpen ? "" : " hidden"}>
          <div class="hub-add-row">
            <label for="add-hub-link" class="visually-hidden">${esc(tx("dev.addHubLinkLabel", "配对链接"))}</label>
            <input id="add-hub-link" class="hub-add-link" name="link" type="text" inputmode="url" enterkeyhint="next" required autocomplete="off" autocorrect="off" autocapitalize="none" spellcheck="false" placeholder="${esc(tx("dev.addHubLinkPh", "粘贴配对链接"))}">
            <label for="add-hub-name" class="visually-hidden">${esc(tx("dev.addHubNameLabel", "备注名（可选）"))}</label>
            <input id="add-hub-name" class="hub-add-name" name="name" type="text" maxlength="30" autocomplete="off" enterkeyhint="done" placeholder="${esc(tx("dev.addHubNamePh", "备注名（可选）"))}">
            <div class="hub-add-acts">
              <button type="button" class="dev-hub-cancel" data-hub-add-cancel>${esc(tx("common.cancel", "取消"))}</button>
              <button type="submit" class="dev-hub-submit">${esc(tx("common.add", "添加"))}</button>
            </div>
          </div>
          <label class="hub-add-mutual" for="add-hub-mutual">
            <input id="add-hub-mutual" class="hub-add-mutual-chk" name="mutual" type="checkbox" checked>
            <span>${esc(tx("dev.addHubMutual", "同时将本机加入对方切换列表"))}</span>
          </label>
        </form>
      </div>

      <div class="card"><div class="card-h">${esc(tx("dev.browsersTitle", "手机和浏览器"))}</div><ul class="rows">
        ${browsers.length ? browsers.map((d) => `<li class="row dev-row">
          <span class="dot unknown"></span>
          <div><div class="meta">${devNameCellHTML("device", d.id, d.name, d.alias)}${d.current ? `<span class="tag">${esc(tx("dev.currentTag", "当前"))}</span>` : ""}<span>${esc(tx("dev.recentSeen", "最近 {time}", { time: when(d.last_seen) }))}</span></div></div>
          <button class="btn ghost small" data-del-dev="${esc(d.id)}" data-name="${esc(dispName(d))}">${esc(tx("common.remove", "移除"))}</button></li>`).join("")
        : `<li class="empty-row">${esc(tx("dev.browsersEmpty", "还没有配对过的手机。用访问令牌登录的浏览器不在这里列出。"))}</li>`}
      </ul></div>`;
    if (__S.devHubAddOpen && typed.length) {
      body.querySelectorAll("#add-hub input").forEach((i, n) => {
        if (i.type === "checkbox") {
          if (typeof typed[n] === "boolean") i.checked = typed[n];
        } else {
          i.value = typed[n] || "";
        }
      });
    }
    bindDevAgentsLayout(body);
    if (restore) restoreSimpleScroll(body, restore);
    else if (keepTop && !keepTop.atBottom) { markProgrammaticScroll(); body.scrollTop = keepTop.scrollTop; }
  }

  $("#devices-body").addEventListener("change", (e) => {
    if (e.target.id === "dev-addr") { __S.devAddr = e.target.value; store.set("pairAddr", __S.devAddr); e.target.blur(); loadDevices(); }
  });
  $("#devices-body").addEventListener("input", (e) => {
    if (e.target?.id === "add-hub-link" && e.target.getAttribute?.("aria-invalid") === "true") {
      e.target.removeAttribute("aria-invalid");
    }
  });
  function isLoopbackHostname(host) {
    const h = String(host || "").trim().toLowerCase().replace(/^\[|\]$/g, "");
    return !h || h === "localhost" || h === "::1" || h === "0.0.0.0" || h.endsWith(".localhost") || /^127(?:\.\d{1,3}){3}$/.test(h);
  }
  function resolveLocalHubUrlForPeer(peerUrl, candidates = []) {
    const peerSafe = parseSafeHubUrl(peerUrl);
    if (!peerSafe) return { ok: false, reason: "no-url", url: "" };
    const peerU = new URL(peerSafe);
    const peerLb = isLoopbackHostname(peerU.hostname), peerHttps = peerU.protocol === "https:";
    const seen = new Set();
    let sawMixed = false, fbLb = "";
    for (const raw of candidates) {
      const safe = parseSafeHubUrl(raw);
      if (!safe || safe === peerSafe || seen.has(safe)) continue;
      seen.add(safe);
      const u = new URL(safe), isLb = isLoopbackHostname(u.hostname);
      if (!peerLb && isLb) continue;
      if (peerHttps && u.protocol !== "https:") { sawMixed = true; continue; }
      if (!isLb) return { ok: true, reason: "", url: safe };
      if (!fbLb) fbLb = safe;
    }
    if (peerLb && fbLb) return { ok: true, reason: "", url: fbLb };
    return { ok: false, reason: sawMixed ? "mixed-proto" : "no-url", url: "" };
  }
  async function registerLocalHubOnPeer(peerUrl, peerToken, peerHost, { candidates = [], localName = "", peerName = "" } = {}) {
    const peerSafe = parseSafeHubUrl(peerUrl), tokB = String(peerToken || "").trim();
    if (!peerSafe || !tokB) return { ok: false, reason: "failed" };
    const resolved = resolveLocalHubUrlForPeer(peerSafe, candidates);
    if (!resolved.ok) return { ok: false, reason: resolved.reason };

    let localDevId = "", localTok = "";
    try {
      const code = String((await api("/api/pair/new", { body: { kind: "browser" } }))?.code || "").trim();
      if (!code) return { ok: false, reason: "failed" };
      const peerLabel = String(peerName || "").trim() || String(peerHost || new URL(peerSafe).host).trim();
      const pairRes = await fetch("/api/pair", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        credentials: "omit",
        body: JSON.stringify({ code, kind: "browser", name: "Hub · " + peerLabel, want_token: true }),
      });
      const pairData = await pairRes.json().catch(() => ({}));
      if (!pairRes.ok || !pairData?.token) return { ok: false, reason: "failed" };
      localDevId = String(pairData.id || "").trim();
      localTok = String(pairData.token || "").trim();
    } catch { return { ok: false, reason: "failed" }; }

    const cleanup = () => { if (localDevId) api(`/api/devices/${encodeURIComponent(localDevId)}/delete`, { body: {} }).catch(() => {}); };
    const t = timeoutSignal(5000);
    try {
      const regRes = await fetch(peerSafe + "/api/hubs/register", {
        method: "POST",
        headers: { "Content-Type": "application/json", "Authorization": "Bearer " + tokB },
        credentials: "omit",
        body: JSON.stringify({
          name: String(localName || currentHubDisplayName() || "").trim().slice(0, 30),
          url: resolved.url,
          token: localTok,
        }),
        signal: t.signal,
      });
      if (regRes?.ok) return { ok: true, reason: "", url: resolved.url };
      cleanup();
      return { ok: false, reason: (regRes && (regRes.status === 404 || regRes.status === 405)) ? "old-peer" : "failed" };
    } catch {
      cleanup();
      return { ok: false, reason: "failed" };
    } finally { t.clear(); }
  }

  $("#devices-body").addEventListener("submit", async (e) => {
    if (e.target.id !== "add-hub") return;
    e.preventDefault();
    const f = e.target;
    const linkEl = f.link || f.querySelector?.('[name="link"]');
    const nameEl = f.name || f.querySelector?.('[name="name"]');
    const mutualEl = f.mutual || f.querySelector?.('[name="mutual"]');
    const btn = f.querySelector?.('button[type="submit"]') || f.querySelector?.("button");
    const cancelBtn = f.querySelector?.("[data-hub-add-cancel]");
    const wantMutual = Boolean(mutualEl?.checked);
    const failInvalid = (msg) => {
      linkEl?.setAttribute?.("aria-invalid", "true");
      linkEl?.focus?.();
      toast(msg, "attn");
    };
    let u;
    try { u = new URL(String(linkEl?.value || "").trim()); } catch { failInvalid(tx("dev.errBadUrl", "链接不对：要以 http:// 或 https:// 开头")); return; }
    if (u.protocol !== "http:" && u.protocol !== "https:") { failInvalid(tx("dev.errBadUrl", "链接不对：要以 http:// 或 https:// 开头")); return; }
    const code = u.searchParams.get("pair");
    if (!code) { failInvalid(tx("dev.errNoPair", "链接里没有配对码（?pair=…），在那个 hub 的「设备」页复制「连接手机或平板」下面的链接")); return; }
    const url = (u.origin + u.pathname).replace(/\/+$/, "");
    if (url === location.origin) { failInvalid(tx("dev.errSameHub", "这就是当前这个 hub")); return; }
    if (location.protocol === "https:" && u.protocol === "http:") { failInvalid(tx("dev.errMixedProto", "这个页面是 https，浏览器不让它连 http 的 hub")); return; }
    linkEl?.removeAttribute?.("aria-invalid");
    if (btn) btn.disabled = true;
    if (cancelBtn) cancelBtn.disabled = true;
    if (mutualEl) mutualEl.disabled = true;
    try {
      let res;
      try {
        res = await fetch(url + "/api/pair", { method: "POST", headers: { "Content-Type": "application/json" }, credentials: "omit",
          body: JSON.stringify({ code, kind: "browser", name: "hub " + location.host, want_token: true }) });
      } catch { throw new Error(tx("dev.errCantReach", "这个浏览器连不上 {url}（或者它还是旧版本，不允许跨站访问）", { url })); }
      const d = await res.json().catch(() => ({}));
      if (!res.ok || !d.token) throw new Error(d.error || (res.ok ? tx("dev.errOldHub", "那个 hub 是旧版本，先升级到 v0.2.4") : res.statusText));
      const key = "h" + Math.random().toString(36).slice(2, 8);
      const name = String(nameEl?.value || "").trim().slice(0, 30) || u.hostname.split(".")[0];
      const next = [...__S.hubs, { key, name, url, token: d.token }];
      __S.hubs = (await api("/api/hubs", { body: { hubs: next } })).hubs;
      setHubAddOpen(false, { reset: true, restoreFocus: false });
      if (wantMutual) {
        const mutRes = await registerLocalHubOnPeer(url, d.token, u.host, {
          candidates: [__S.devAddr, ...(__S.devPayload?.addresses || []), location.origin],
          localName: currentHubDisplayName(),
          peerName: name,
        });
        const mutMsgs = {
          "mixed-proto": ["dev.addedHubMutualMixed", "已添加 {name}（本机为 HTTP 地址，无法自动加入 HTTPS 对方列表）"],
          "no-url": ["dev.addedHubMutualNoUrl", "已添加 {name}（未能推导出对方可访问的本机地址，可在对方设备页手动添加）"],
          "old-peer": ["dev.addedHubMutualOldPeer", "已添加 {name}（对方版本较旧，暂不支持自动反向加入）"],
        };
        if (mutRes.ok) {
          toast(tx("dev.addedHubMutualOk", "已添加 {name}，并同步将本机加入对方切换列表", { name }));
        } else {
          const [k, fb] = mutMsgs[mutRes.reason] || ["dev.addedHubMutualFailed", "已添加 {name}（未能自动加入对方切换列表，可在对方设备页手动添加）"];
          toast(tx(k, fb, { name }), "attn");
        }
      } else {
        toast(tx("dev.addedHub", "已添加 {name}", { name }));
      }
      await loadHubs();
      setTimeout(loadExternal, 1500);
      loadDevices();
    } catch (err) { toast(err.message, "attn"); }
    finally {
      if (btn) btn.disabled = false;
      if (cancelBtn) cancelBtn.disabled = false;
      if (mutualEl) mutualEl.disabled = false;
    }
  });
  $("#devices-body").addEventListener("click", async (e) => {
    const hubLink = e.target.closest?.("a[data-hub-switch]");
    if (hubLink) {
      handleHubSwitchClick(e, hubLink);
      return;
    }
    const b = e.target.closest("button");
    if (!b) return;
    try {
      if (b.dataset.copy) { await copy(b.dataset.copy); flashCopyButtonOk(b, 1500); toast(tx("common.copied", "已复制")); }
      else if (b.dataset.devRename) { await startDevRename(b.dataset.devRename); }
      else if (b.dataset.devAgentsToggle !== undefined) { toggleDevAgents(b); }
      else if (b.dataset.hubAddToggle !== undefined) { setHubAddOpen(!__S.devHubAddOpen, { focus: true }); }
      else if (b.dataset.hubAddCancel !== undefined) { setHubAddOpen(false, { reset: true, restoreFocus: true }); }
      else if (b.dataset.verRecheck !== undefined) {
        if (b.getAttribute("aria-disabled") === "true") return;
        triggerDeviceVersionCheck({ force: true });
      }
      else if (b.dataset.act === "toggle-auto-update") {
        await toggleAutoUpdate(b);
      }
      else if (b.dataset.updateCancel !== undefined) {
        await cancelQueuedUpdate();
      }
      else if (b.id === "new-node-code") { await newCode("machine"); loadDevices(); }
      else if (b.dataset.pairRegen) {
        const kind = b.dataset.pairRegen === "machine" ? "machine" : "browser";
        b.disabled = true;
        try {
          await rotatePairKind(kind);
          loadDevices();
        } finally { b.disabled = false; }
      }
      else if (b.dataset.update !== undefined) {
        if (updateFlow.busy && (b.dataset.update !== "" || !canApplyQueuedAutoUpdate())) return;
        const id = b.dataset.update, name = b.dataset.name || (id || "hub");
        updateFlow.busy = true;
        updateFlow.phase = "updating";
        updateFlow.scope = "single";
        updateFlow.targetVersion = __S.versionInfo.latest || updateFlow.pending?.version;
        updateFlow.total = 1;
        updateFlow.index = 1;
        updateFlow.currentId = id;
        updateFlow.currentName = name;
        updateFlow.failedId = "";
        updateFlow.failedMachine = "";
        updateFlow.error = "";
        updateFlow.errors.delete(id);
        renderUpdateEntry();
        try {
          if (!id) {
            if (await requestHubUpdate(updateFlow.targetVersion)) return;
          } else {
            const qs = "?" + new URLSearchParams({ machine: id });
            const r = await api("/api/update" + qs, UPDATE_REQ_OPTS);
            if (!r.latest) {
              toast(tx("upd.updatedRestarting", "已更新到 {ver}，正在重启", { ver: r.version }));
              await waitForNodesReconnect(r.version || __S.versionInfo.latest);
              return;
            }
          }
          toast(tx("upd.alreadyLatestOne", "已经是最新版"));
          resetUpdateFlow();
          await checkUpdates();
          loadDevices();
        } catch (err) {
          if (!id && __S.hubRestartWaitInFlight) return;
          const msg = cleanUpdateError(err);
          updateFlow.busy = false;
          updateFlow.phase = "failed";
          updateFlow.failedId = id;
          updateFlow.failedMachine = name;
          updateFlow.error = msg;
          updateFlow.errors.set(id, msg);
          renderUpdateEntry();
          toast(tx("upd.machineFailed", "更新 {name} 失败：{msg}", { name, msg }), "attn");
          checkUpdates();
        }
      }
      else if (b.dataset.delHub) {
        if (!confirm(tx("dev.rmHubConfirm", "不再显示「{name}」的会话？那个 hub 本身不受影响。", { name: b.dataset.name }))) return;
        __S.hubs = (await api("/api/hubs", { body: { hubs: __S.hubs.filter((h) => h.key !== b.dataset.delHub) } })).hubs;
        await loadHubs(); loadExternal(); loadHistory(); loadDevices();
      }
      else if (b.dataset.delDev) {
        const rk = devRename.key ? devRenameParseKey(devRename.key) : null;
        if (rk && rk.id === b.dataset.delDev) {
          clearTimeout(devRename.timer);
          devRename.timer = 0;
          devRename.key = "";
          devRename.draft = "";
          devRename.busy = false;
        }
        if (!confirm(tx("dev.rmDevConfirm", "移除「{name}」？它需要重新配对才能再连进来。", { name: b.dataset.name }))) return;
        devAgentsExpanded.delete("machine:" + b.dataset.delDev);
        await api(`/api/devices/${encodeURIComponent(b.dataset.delDev)}/delete`, { body: {} });
        loadDevices();
      }
    } catch (err) { toast(err.message, "attn"); }
  });

  $("#devices-body").addEventListener("submit", async (e) => {
    const form = e.target.closest?.("[data-dev-rename-form]");
    if (!form) return;
    e.preventDefault();
    const key = form.dataset.devRenameForm;
    const inp = form.querySelector(".dev-rename-input");
    const ime = trackIME(inp);
    if (isIMEComposing(e, ime)) return; // let the IME confirm the composition
    await commitDevRename(key, true);
  });
  $("#devices-body").addEventListener("keydown", (e) => {
    const addHubForm = e.target?.closest?.("#add-hub");
    if (addHubForm) {
      if (e.key === "Escape") {
        const ime = e.target?.tagName === "INPUT" ? trackIME(e.target) : null;
        if (ime && isIMEComposing(e, ime)) return;
        e.preventDefault();
        e.stopPropagation();
        setHubAddOpen(false, { reset: true, restoreFocus: true });
        return;
      }
      if (e.key === "Enter" && e.target?.tagName === "INPUT") {
        const ime = trackIME(e.target);
        if (isIMEComposing(e, ime) || isPostCompositionSafariEnter(e, ime)) {
          e.preventDefault();
        }
      }
      return;
    }
    const inp = e.target?.closest?.(".dev-rename-input");
    if (!inp) return;
    const key = inp.dataset.devRenameInput;
    const ime = trackIME(inp);
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      cancelDevRename(key);
      return;
    }
    if (e.key === "Enter" && (isIMEComposing(e, ime) || isPostCompositionSafariEnter(e, ime))) {
      e.preventDefault();
    }
  });
  $("#devices-body").addEventListener("focusout", (e) => {
    const inp = e.target?.closest?.(".dev-rename-input");
    if (!inp) return;
    const key = inp.dataset.devRenameInput;
    clearTimeout(devRename.timer);
    devRename.timer = setTimeout(() => { commitDevRename(key, true); }, 80);
  });
  const __panelsExport = {
    openPeerModal,
    openIntModal,
    openCliGuideModal,
    openMemoryFromSearch,
    searchPeerInChat,
    exportMemoryZipUI,
    closeIntModal,
    resetIntModalChrome,
    integrationsHTML,
    integrationsSummaryText,
    renderMemoryView,
    buildRemoteSearchMemoryView,
    loadMoreDoneMemory,
    focusPendingMemoryCard,
    inboxHTML,
    inboxRowHTML,
    buildInboxThreadFormatCtx,
    resolvePeerDisplayName,
    hasSelectionInside,
    captureInboxScrollAnchor,
    restoreInboxScrollAnchor,
    syncInboxRow,
    syncInboxOverflow,
    scheduleInboxOverflowSync,
    disconnectInboxObserver,
    loadMoreInboxRows,
    setupInboxInfiniteScroll,
    selectInboxThread,
    toggleInboxRow,
    refreshInboxIfStale,
    timersHTML,
    settingsHTML,
    settingsCollieHTML,
    settingsRouterKindOptsHTML,
    settingsWorkerKindOptsHTML,
    localPluginsListHTML,
    localPluginsSectionHTML,
    patchLocalPluginsSection,
    pluginTopBarActionsHTML,
    pluginUpdateBadgeInfo,
    pluginSafeAutoUpdateEnabled,
    pluginDiffListHTML,
    openPluginModal,
    renderPluginModal,
    openPluginInstallModal,
    openPluginBatchUpdateModal,
    togglePluginCard,
    checkAllPluginUpdates,
    togglePluginSafeAutoUpdate,
    stopPluginModalResources,
    switchPluginTab,
    normalizePluginStringListItem,
    normalizePluginStringListValue,
    validatePluginField,
    openPrefs,
    renderPrefs,
    setPrefsTab,
    computePrefsSig,
    saveDelegateDecisionLabel,
    saveDelegateDecisionEnabled,
    saveComposerDispatchBarEnabled,
    selectThinkingPhrasePack,
    stopPhrasePreview,
    getPhrasePreviewTimer,
    syncPhrasePreviewForVisibility,
    syncPhrasePickerUI,
    openDevices,
    loadDevices,
    disconnectDevAgentsObserver,
    syncDeviceUpdateButtons,
    reconcilePairKind,
    bindSettings,
    patchPeerHeaderAndList,
    refreshPeerModalData,
    refreshFeishuModalHealth,
    renderPeerModal,
    renderIntModal,
    syncTimerForm,
    clearMemoryHighlights,
    cancelMemoryDeferredRender,
    cancelMemorySearch,
    clearMemInsUndo,
  };
  return __panelsExport;
};
