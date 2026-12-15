  // ───────────────────────────── integrations store & centered modal
  const PEER_OV_DEFAULT_MAX = 5;
  let peerOvExpanded = false;
  let intModalKind = null;
  let intModalDraft = null;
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
  const INT_ICONS = {
    feishu: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 17.5V6.8l7.2 4.2L19 5.5v10.2c0 1.4-.9 2.6-2.3 2.9L9.8 20c-2.6.5-4.8-1-4.8-2.5Z"/><path d="M12.2 11 19 15.2"/></svg>`,
    github: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 19c-4.5 1.4-4.5-2.3-6.2-2.8m12.4 5.6v-3.5a3 3 0 0 0-.8-2.3c2.8-.3 5.8-1.4 5.8-6.3a4.9 4.9 0 0 0-1.3-3.4 4.6 4.6 0 0 0-.1-3.4s-1.1-.3-3.5 1.3a12.1 12.1 0 0 0-6.4 0C6.5 2.6 5.4 2.9 5.4 2.9a4.6 4.6 0 0 0-.1 3.4A4.9 4.9 0 0 0 4 9.7c0 4.9 3 6 5.8 6.3a3 3 0 0 0-.8 2.3v3.5"/></svg>`,
    gitforge: `<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="6.5" cy="6.5" r="2.2"/><circle cx="6.5" cy="17.5" r="2.2"/><circle cx="17.5" cy="9.5" r="2.2"/><path d="M6.5 8.7v6.6M17.5 11.7c0 3.2-2.2 5.8-8.8 5.8"/></svg>`,
    peers: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 19.5V10.5L6.8 5.2L10.2 8.8H12.2L16.2 10.6C17 11 17 12.2 16.2 12.8L13.8 14.3C12.4 15.1 11.4 16.5 11.4 18.2V19.5"/><circle cx="10.4" cy="11.2" r="0.85" fill="currentColor" stroke="none"/><path d="M10.5 7.2L12.5 3.8L15.4 7H17.2L20.8 8.7C21.5 9.1 21.5 10.2 20.8 10.7L18.5 12.1"/></svg>`,
    plug: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 22v-5M9 8V2M15 8V2M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8Z"/></svg>`,
    chat: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2zM8 9h8M8 13h5"/></svg>`,
    cpu: `<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="4" y="4" width="16" height="16" rx="2"/><rect x="9" y="9" width="6" height="6"/><path d="M9 1v3M15 1v3M9 20v3M15 20v3M20 9h3M20 14h3M1 9h3M1 14h3"/></svg>`,
    terminal: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m4 17 6-6-6-6M12 19h8"/></svg>`,
    gauge: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m12 14 4-4"/><path d="M3.34 19a10 10 0 1 1 17.32 0"/></svg>`,
    chart: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 3v18h18"/><path d="M18 17V9"/><path d="M13 17V5"/><path d="M8 17v-3"/></svg>`,
    activity: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M22 12h-4l-3 9L9 3l-3 9H2"/></svg>`,
    plus: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg>`,
    download: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3v12m0 0-4-4m4 4 4-4M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/></svg>`,
    refresh: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/></svg>`,
    arrowUp: `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 19V5m0 0-5 5m5-5 5 5"/></svg>`,
  };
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
    const enabled = pr ? pr.enabled !== false : (sup.peers_summary ? sup.peers_summary.enabled !== false : true);
    const list = Array.isArray(pr?.peers) ? pr.peers : [];
    const total = pr ? list.length : (sup.peers_summary?.total || 0);
    const active = pr ? list.filter((x) => x.status === "active").length : (sup.peers_summary?.active || 0);
    const paused = pr ? list.filter((x) => x.status === "paused").length : (sup.peers_summary?.paused || 0);
    const revoked = pr ? list.filter((x) => x.status === "revoked_by_peer").length : (sup.peers_summary?.revoked || 0);
    const pendingIn = pr ? list.filter((x) => x.status === "pending_incoming").length : (sup.peers_summary?.pending_incoming || 0);
    const pendingOut = pr ? list.filter((x) => x.status === "pending_outgoing").length : (sup.peers_summary?.pending_outgoing || 0);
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
  function integrationsSummaryText(r, pr = peersPayload, plg = pluginsPayload, plgLoading = false) {
    const live = Array.isArray(r?.integrations) ? r.integrations : [];
    const builtin = (plg || plgLoading) ? live.filter((x) => x.extra?.provider_type !== "cli") : live;
    const list = Array.isArray(plg?.plugins) ? plg.plugins : [];
    const errs = Array.isArray(plg?.errors) ? plg.errors : [];
    const ok = builtin.filter((x) => intEffectiveState(x) === "connected").length
      + (String(r?.notify?.notify_webhook || "").trim() ? 1 : 0)
      + (peerCardSummary(pr).state === "connected" ? 1 : 0)
      + (plg ? list.filter((x) => x.state === "connected").length : (sup.plugins_summary?.running || 0));
    const err = builtin.filter((x) => intEffectiveState(x) === "error").length
      + (plg ? list.filter((x) => x.state === "error").length + errs.length : (sup.plugins_summary?.error || 0));
    return err > 0 ? tx("int.summaryErr", "已连通 {ok} 项 · {err} 项需处理", { ok, err }) : tx("int.summaryOk", "已连通 {ok} 项 · 运行正常", { ok });
  }
  function integrationsHTML(r, pr = peersPayload, plg = pluginsPayload, plgLoading = false) {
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
    if (!intModal?.open || intModalKind !== "feishu" || !intModalDraft) return;
    try {
      const r = await api("/api/super/integrations");
      if (!intModal?.open || intModalKind !== "feishu" || !intModalDraft) return;
      intPayload = r;
      const item = (r.integrations || []).find((x) => x.kind === "feishu");
      if (!item) return;
      intModalDraft.health = item.health || intModalDraft.health;
      const st = intEffectiveState({
        configured: !!intModalDraft.app_id && (intModalDraft.secret_set || !!intModalDraft.app_secret),
        enabled: intModalDraft.enabled,
        health: intModalDraft.health,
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
    if (intModalKind === "peers" && intModalDraft) {
      intModalDraft.scanning = false;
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
  guardPopoverClosePin($("#peer-mode-popover"));
  guardPopoverClosePin($("#peer-action-popover"));
  guardPopoverClosePin($("#wd-more-menu"));
  guardPopoverClosePin($("#wd-topic-menu"));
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

  const intModal = $("#int-modal");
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
    if (pickOpen && intModal.contains(pickOpen)) closePick();
    if (dirCtx && intModal.contains(dirCtx.input)) closeDirPick(false);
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
      () => !!intModal.open && !intModal.hasAttribute("data-closing") && !anyPeerPopOpen() && !pickOpen && !dirCtx,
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
      intModal.addEventListener("pointerdown", (ev) => { pressedOutside = !anyPeerPopOpen() && !pickOpen && !dirCtx && ev.target === intModal && outside(ev); });
      intModal.addEventListener("pointerup", (ev) => { if (pressedOutside && !anyPeerPopOpen() && !pickOpen && !dirCtx && outside(ev)) closeIntModal("cancel"); pressedOutside = false; });
    }
    intModal.addEventListener("cancel", (ev) => {
      if (dirCtx && intModal.contains(dirCtx.input)) {
        ev.preventDefault();
        closeDirPick(!narrow());
        return;
      }
      if (pickOpen && intModal.contains(pickOpen)) {
        ev.preventDefault();
        closePick(true);
        return;
      }
      if (anyPeerPopOpen()) {
        ev.preventDefault();
        hidePeerPopovers();
        return;
      }
      if (intModalKind === "peers" && intModalDraft?.historyPeerId) {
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
      if (pickOpen && intModal.contains(pickOpen)) closePick();
      if (dirCtx && intModal.contains(dirCtx.input)) closeDirPick(false);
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
      intModalKind = null;
      intModalDraft = null;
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
      { id: "cobalt", label: "钴蓝领巾", color: "#1d4ed8", preview: "/avatars/cobalt.png", url: "https://lihuanyu0w0.github.io/collie/avatars/cobalt.png" },
      { id: "terracotta", label: "赤陶领巾", color: "#c2410c", preview: "/avatars/terracotta.png", url: "https://lihuanyu0w0.github.io/collie/avatars/terracotta.png" },
      { id: "pine", label: "松绿领巾", color: "#15803d", preview: "/avatars/pine.png", url: "https://lihuanyu0w0.github.io/collie/avatars/pine.png" },
      { id: "plum", label: "梅紫领巾", color: "#7e22ce", preview: "/avatars/plum.png", url: "https://lihuanyu0w0.github.io/collie/avatars/plum.png" },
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

  function runeCount(s) {
    return Array.from(String(s || "")).length;
  }

  function openIntModal(kind) {
    const item = (intPayload?.integrations || []).find((x) => x.kind === kind);
    if (!item || !intModal) return;
    resetIntModalChrome();
    intModal.setAttribute("data-modal-kind", kind === "feishu" ? "feishu" : "gitforge");
    const tabsEl = $("#int-modal-tabs");
    if (tabsEl) { tabsEl.hidden = true; tabsEl.innerHTML = ""; }
    intModalKind = kind;
    const cfg = item.config || {};
    if (kind === "feishu") {
      const presets = getFeishuOnboardPresets(item);
      intModalDraft = {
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
        swapRegion: cfg.region || "cn",
        manualOpen: false,
        testState: null,
        testMsg: "",
        saving: false,
      };
      renderIntModal(item);
      if (!intModal.open) intModal.showModal();
      $("#int-modal-body").scrollTop = 0;
      if (intModalDraft.pairing?.active) startPairPoll();
      syncFeishuOnboardOnOpen(item);
      return;
    }

    const extra = item.extra || {};
    const termPR = extra.term_pr || (kind === "github" ? "PR" : "MR");
    const defaultEvents = termPR === "MR" ? { mr: true, mention: true, ci: true } : { pr: true, issue: true, ci: true };
    const evs = cfg.events && Object.keys(cfg.events).length ? { ...defaultEvents, ...cfg.events } : defaultEvents;
    const authMode = cfg.auth_mode || (extra.supports_gh ? "gh" : "cli");
    const shouldAutoProbe = authMode !== "pat";
    intModalDraft = {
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
      if (!intModal?.open || intModalKind !== "feishu" || !intModalDraft) {
        clearInterval(intPairTimer);
        intPairTimer = null;
        return;
      }
      try {
        const r = await api("/api/super/integrations");
        intPayload = r;
        const item = (r.integrations || []).find((x) => x.kind === "feishu");
        if (!item) return;
        const pairing = item.extra?.pairing || { active: false };
        intModalDraft.pairing = pairing;
        intModalDraft.health = item.health || intModalDraft.health;
        if (pairing.captured_open_id) {
          intModalDraft.allow_open_id = item.config?.allow_open_id || pairing.captured_open_id;
          clearInterval(intPairTimer);
          intPairTimer = null;
          toast(tx("fs.pairCaptured", "已自动捕获并锁定你的飞书 OpenID"));
          if (view === "auto" && autoTab === "integrations") loadAuto();
        } else if (!pairing.active) {
          clearInterval(intPairTimer);
          intPairTimer = null;
        }
        renderIntModal(item);
      } catch {}
    }, 2000);
  }

  async function runForgeProbe(item, { skipInitialRender = false } = {}) {
    if (!intModalDraft || intModalKind !== item.kind) return;
    const d = intModalDraft;
    d.probeState = "probing";
    if (!skipInitialRender) renderIntModal(item);
    try {
      const body = {
        config: { auth_mode: d.auth_mode, watch_mentions: d.watch_mentions, repos: d.repos, events: d.events, handle_mode: d.handle_mode },
      };
      if (d.pat.trim()) body.secrets = { pat: d.pat.trim() };
      const res = await api(`/api/super/integrations/${encodeURIComponent(item.kind)}/probe`, { body });
      if (!intModal?.open || intModalKind !== item.kind || !intModalDraft) return;
      d.probeState = res.ready ? "ok" : "err";
      d.probe = res;
      renderIntModal(item);
    } catch (err) {
      if (!intModal?.open || intModalKind !== item.kind || !intModalDraft) return;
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
    intModalKind = "cli-guide";
    intModalDraft = { kind: "cli-guide", schemaOpen: false };
    renderCliGuideIntModal();
    if (!intModal.open) intModal.showModal();
    $("#int-modal-body").scrollTop = 0;
  }

  function renderCliGuideIntModal() {
    if (!intModal || !intModalDraft || intModalKind !== "cli-guide") return;
    const d = intModalDraft;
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
    if (!intModal || !intModalDraft) return;
    if (intModalDraft.kind === "cli-guide") {
      renderCliGuideIntModal();
    } else if (intModalDraft.kind === "feishu") {
      renderFeishuIntModal(item);
    } else {
      renderGitForgeIntModal(item);
    }
  }

  async function syncFeishuOnboardOnOpen(item) {
    try {
      const res = await api("/api/super/integrations/feishu/onboard");
      if (!intModal?.open || intModalKind !== "feishu" || !intModalDraft) return;
      if (res && (res.state === "waiting" || res.state === "domain_switched")) {
        intModalDraft.onboard = res;
        intModalDraft.onboardDeadlineMs = Date.now() + Math.max(0, Number(res.remaining_sec) || 0) * 1000;
        const isRepair = !!(intModalDraft.configured && res.mode === "existing" && res.client_id && res.client_id === intModalDraft.app_id);
        if (intModalDraft.configured) {
          intModalDraft.onboardSource = isRepair ? "repair" : "swap";
          if (!isRepair) {
            intModalDraft.swapOpen = true;
            if (res.region) intModalDraft.swapRegion = res.region;
          }
        } else {
          intModalDraft.onboardSource = "onboard";
          if (res.region) intModalDraft.region = res.region;
        }
        if (res.mode === "existing" || res.mode === "create") intModalDraft.onboardMode = res.mode;
        if (res.avatar) intModalDraft.onboardAvatar = res.avatar;
        if (res.name && res.name !== intModalDraft.onboardPresets?.name_template) intModalDraft.onboardName = res.name;
        if (res.desc) intModalDraft.onboardDesc = res.desc;
        renderIntModal(item);
        startOnboardPoll(item);
      }
    } catch {}
  }

  function startOnboardPoll(item) {
    stopOnboardTimers();
    intOnboardTickTimer = setInterval(() => {
      if (!intModal?.open || intModalKind !== "feishu" || !intModalDraft) {
        stopOnboardTimers();
        return;
      }
      const cd = $("#fs-ob-countdown");
      if (cd) cd.textContent = formatOnboardRemaining(onboardRemainingSec(intModalDraft));
    }, 1000);
    intOnboardPollTimer = setInterval(async () => {
      if (!intModal?.open || intModalKind !== "feishu" || !intModalDraft) {
        stopOnboardTimers();
        return;
      }
      const d = intModalDraft;
      try {
        const res = await api("/api/super/integrations/feishu/onboard");
        if (!intModal?.open || intModalKind !== "feishu" || intModalDraft !== d) return;
        const st = res?.state || "idle";
        if (st === "waiting" || st === "domain_switched") {
          const prevSt = d.onboard?.state;
          const prevRegion = d.onboard?.region;
          d.onboard = res;
          d.onboardDeadlineMs = Date.now() + Math.max(0, Number(res.remaining_sec) || 0) * 1000;
          if (res.region) {
            if (d.onboardSource === "swap") d.swapRegion = res.region;
            else if (!d.configured) d.region = res.region;
          }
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
            intPayload = r;
            const fresh = (r.integrations || []).find((x) => x.kind === "feishu") || item;
            const fc = fresh.config || {};
            d.configured = !!fresh.configured;
            d.secret_set = !!fresh.secret_set;
            d.enabled = !!fresh.enabled;
            d.region = fc.region || res.region || d.region;
            d.swapRegion = d.region;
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
            if (view === "auto" && autoTab === "integrations") loadAuto();
          } catch {
            d.configured = true;
            d.secret_set = true;
            d.enabled = true;
            if (res.app_id) d.app_id = res.app_id;
            if (res.region) { d.region = res.region; d.swapRegion = res.region; }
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
    const d = intModalDraft;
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
    const wizardRegion = isConfigured ? (d.swapRegion || d.region || "cn") : (d.region || "cn");
    const limits = (wizardRegion === "intl" ? presets.limits?.intl : presets.limits?.cn) || { name_min: 2, name_max: 32, desc_max: 120 };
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
                  <p class="int-field-help" id="fs-ob-desc-help">${esc(wizardRegion === "intl" ? tx("fs.botDescHelpIntl", "默认附带 Collie 主页链接，海外 Lark 上限 240 字。") : tx("fs.botDescHelpCn", "默认附带 Collie 主页链接，国内飞书上限 120 字。"))}</p>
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

    const credentialsFieldsHTML = (includeRegion = true) => `
      ${includeRegion ? `
        <div class="int-field">
          <span class="int-field-label">${esc(tx("fs.regionLabel", "平台区域"))}</span>
        <div class="seg" role="group" aria-label="${esc(tx("fs.regionLabel", "平台区域"))}">
          <button type="button" class="${d.region === "cn" ? "on" : ""}" data-fs-region="cn">${esc(tx("fs.regionCn", "国内飞书"))}</button>
          <button type="button" class="${d.region === "intl" ? "on" : ""}" data-fs-region="intl">${esc(tx("fs.regionIntl", "海外 Lark"))}</button>
          </div>
        </div>` : ""}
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
          <small>${tx("fs.feedbackThreadFollowUpDescHtml", "默认关闭，仅作用于上方显式配置的只读反馈监听群。开启后，在反馈群内被 @Collie 触发或受控回群回复过的话题中，24 小时内同一话题下非白名单成员后续未 @Collie 的跟进消息也会以只读反馈送入主会话（需应用已开通 <code>im:message.group_msg</code> 权限；白名单本人仍需显式 @Collie 才会触发执行，自动忽略机器人自身消息）。")}</small>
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
      const regAttr = isSwap ? "data-fs-swap-region" : "data-fs-region";
      const curReg = isSwap ? wizardRegion : d.region;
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
              <div class="int-onboard-row">
                <div class="int-field">
                  <span class="int-field-label">${esc(tx("fs.regionLabel", "平台区域"))}</span>
                  <div class="seg" role="group" aria-label="${esc(tx("fs.regionLabel", "平台区域"))}">
                    <button type="button" class="${curReg === "cn" ? "on" : ""}" ${regAttr}="cn">${esc(tx("fs.regionCn", "国内飞书"))}</button>
                    <button type="button" class="${curReg === "intl" ? "on" : ""}" ${regAttr}="intl">${esc(tx("fs.regionIntl", "海外 Lark"))}</button>
                  </div>
                </div>
                <div class="int-field">
                  <span class="int-field-label">${esc(isSwap ? tx("fs.swapModeLabel", "换绑方式") : tx("fs.obModeLabel", "开通方式"))}</span>
                  <div class="seg" role="group" aria-label="${esc(isSwap ? tx("fs.swapModeAria", "飞书换绑方式") : tx("fs.obModeAria", "飞书开通方式"))}">
                    <button type="button" class="${d.onboardMode === "create" ? "on" : ""}" data-fs-ob-mode="create">${esc(tx("fs.modeCreate", "新建应用"))}</button>
                    <button type="button" class="${d.onboardMode === "existing" ? "on" : ""}" data-fs-ob-mode="existing">${esc(tx("fs.modeExisting", "绑定已有应用"))}</button>
                  </div>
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
              ${credentialsFieldsHTML(false)}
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
          ${credentialsFieldsHTML(true)}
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
        const targetRegion = source === "swap" ? (d.swapRegion || d.region || "cn") : (d.region || "cn");
        const payload = { region: targetRegion, mode, client_id: clientID || "" };
        if (mode === "create") {
          const trimmedName = String(d.onboardName || "").trim();
          const trimmedDesc = String(d.onboardDesc || "").trim();
          if (trimmedName) payload.name = trimmedName;
          if (trimmedDesc) payload.desc = trimmedDesc;
          if (d.onboardAvatar) payload.avatar = d.onboardAvatar;
        }
        const res = await api("/api/super/integrations/feishu/onboard", { body: payload });
        if (!intModal?.open || intModalKind !== "feishu" || intModalDraft !== d) return;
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
        if (!intModal?.open || intModalKind !== "feishu" || intModalDraft !== d) return;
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
      if (!intModal?.open || intModalKind !== "feishu" || intModalDraft !== d) return;
      d.onboard = null;
      d.onboardDeadlineMs = 0;
      d.onboardSource = "";
    };

    $("#fs-swap-toggle-btn")?.addEventListener("click", async () => {
      if (d.swapOpen) {
        if (d.onboardSource === "swap" && isObWaiting) {
          await cancelActiveOnboard();
          if (!intModal?.open || intModalKind !== "feishu" || intModalDraft !== d) return;
        } else if (d.onboardSource === "swap" && isObTerminalErr) {
          d.onboard = null;
          d.onboardSource = "";
        }
        d.swapOpen = false;
        renderIntModal(item);
      } else {
        d.swapOpen = true;
        d.swapRegion = d.region || "cn";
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
        d.onboardNameErr = "";
        d.onboardDescErr = "";
        renderIntModal(item);
      });
    });
    intModal.querySelectorAll("[data-fs-swap-region]").forEach((b) => {
      b.addEventListener("click", () => {
        d.swapRegion = b.dataset.fsSwapRegion;
        d.onboardNameErr = "";
        d.onboardDescErr = "";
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
      if (!intModal?.open || intModalKind !== "feishu" || intModalDraft !== d) return;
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
        if (!intModal.open || intModalKind !== "feishu") return;
        d.testState = res.ok ? "ok" : "err";
        d.testMsg = res.message || (res.ok ? tx("fs.testOk", "测试连通成功") : tx("fs.testFail", "测试失败"));
        renderIntModal(item);
      } catch (err) {
        if (!intModal.open || intModalKind !== "feishu") return;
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
        if (view === "auto" && autoTab === "integrations") loadAuto();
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
        if (view === "auto" && autoTab === "integrations") loadAuto();
      } catch (err) {
        d.saving = false;
        renderIntModal(item);
        toast(err.message, "attn");
      }
    };

    renderFeishuFoot();
  }

  function renderGitForgeIntModal(item) {
    const d = intModalDraft;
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
        if (!intModal.open || intModalKind !== item.kind) return;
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
        if (!intModal.open || intModalKind !== item.kind) return;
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
        if (view === "auto" && autoTab === "integrations") loadAuto();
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
        if (view === "auto" && autoTab === "integrations") loadAuto();
      } catch (err) {
        d.saving = false;
        renderIntModal(item);
        toast(err.message, "attn");
      }
    });
  }
