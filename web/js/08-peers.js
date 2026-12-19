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
      const qrSrc = qrTarget ? `/api/qr?text=${encodeURIComponent(qrTarget)}` : "";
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
    const qrSrc = qrTarget ? `/api/qr?text=${encodeURIComponent(qrTarget)}` : "";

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

