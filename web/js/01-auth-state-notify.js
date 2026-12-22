  // ───────────────────────────── auth
  let liveEv = null;
  let liveEvRetryTimer = 0;
  let liveEvRetryAttempt = 0;
  let liveEvOfflineTimer = 0;
  let sessionRecoverTimer = 0;
  let sessionRecoverAttempt = 0;
  let bootRetryTimer = 0;
  let bootRetryAttempt = 0;
  let bootOfflineEl = null;
  let streamRetryTimer = 0;
  let streamRetryAttempt = 0;
  let wdStreamRetryTimer = 0;
  let wdStreamRetryAttempt = 0;
  let bgAuxReleaseTimer = 0;
  let pendingSseResync = false;
  let lastQuotaEtag = "";
  function sseDataTag(raw) {
    if (typeof raw !== "string" || !raw) return "";
    let h = 0x811c9dc5;
    for (let i = 0; i < raw.length; i++) h = Math.imul(h ^ raw.charCodeAt(i), 0x01000193) >>> 0;
    return "h:" + h.toString(36) + ":" + raw.length.toString(36);
  }
  const AUX_STREAM_BG_RELEASE_MS = 5000;
  let loginPairFailed = false;
  const esClosedState = () => (typeof EventSource !== "undefined" && typeof EventSource.CLOSED === "number" ? EventSource.CLOSED : 2);
  const esOpenState = () => (typeof EventSource !== "undefined" && typeof EventSource.OPEN === "number" ? EventSource.OPEN : 1);
  // Mounted login screen only (#login visible & #app hidden).
  function isLoginVisible() {
    return Boolean($("#login") && !$("#login").hidden && (!$("#app") || $("#app").hidden));
  }
  function cancelSessionAutoRecover() {
    if (sessionRecoverTimer) { clearTimeout(sessionRecoverTimer); sessionRecoverTimer = 0; }
    sessionRecoverAttempt = 0;
  }
  function scheduleSessionAutoRecover() {
    if (window.__collieDemo || isLoginVisible() || sessionRecoverTimer) return;
    const delay = Math.min(15000, 2000 * Math.pow(2, Math.min(sessionRecoverAttempt, 3)));
    sessionRecoverAttempt++;
    sessionRecoverTimer = setTimeout(async () => {
      sessionRecoverTimer = 0;
      if (isLoginVisible()) { sessionRecoverAttempt = 0; return; }
      if (document.hidden) return; // visibilitychange will retry immediately on return
      const st = await restoreSessionState();
      if (isLoginVisible()) return;
      if (st === "ok") {
        cancelSessionAutoRecover();
        setConnDotState(true);
        if (offlineBootPending) {
          offlineBootPending = false;
          boot();
          return;
        }
        if (booted && !cachePreAuth) {
          connect();
          silentRevalidateOnResume("auth-recover");
          reconnectActiveAuxStreams(true);
        }
      } else if (st === "revoked") {
        cancelSessionAutoRecover();
        clearSnapCache();
        showLogin();
      } else {
        scheduleSessionAutoRecover();
      }
    }, delay);
  }
  function cancelBootRetry() {
    if (bootRetryTimer) { clearTimeout(bootRetryTimer); bootRetryTimer = 0; }
    bootRetryAttempt = 0;
  }
  function hideBootOfflineOverlay() {
    if (bootOfflineEl) {
      bootOfflineEl.hidden = true;
      try { bootOfflineEl.remove?.(); } catch {}
      bootOfflineEl = null;
    }
  }
  function showBootOfflineOverlay(detail = "") {
    if (window.__collieDemo || isLoginVisible() || !$("#app")?.hidden) return;
    if (typeof document.createElement !== "function" || !document.body) return;
    let box = bootOfflineEl || document.getElementById?.("boot-offline");
    if (!box) {
      box = document.createElement("section");
      box.id = "boot-offline";
      box.className = "boot-offline";
      box.setAttribute("role", "status");
      box.setAttribute("aria-live", "polite");
      box.innerHTML =
        `<div class="boot-offline-card">`
        + `<div class="boot-offline-mark" aria-hidden="true"><span class="tl-spin"></span></div>`
        + `<h1 id="boot-offline-title"></h1>`
        + `<p id="boot-offline-desc"></p>`
        + `<div class="boot-offline-acts">`
        + `<button type="button" class="btn primary" id="boot-offline-retry"></button>`
        + `<button type="button" class="btn ghost" id="boot-offline-login"></button>`
        + `</div></div>`;
      if (typeof document.body.append === "function") document.body.append(box);
      else if (typeof document.body.appendChild === "function") document.body.appendChild(box);
      const retryBtn = box.querySelector?.("#boot-offline-retry");
      retryBtn?.addEventListener?.("click", () => {
        cancelBootRetry();
        boot();
      });
      const loginBtn = box.querySelector?.("#boot-offline-login");
      loginBtn?.addEventListener?.("click", () => {
        cancelBootRetry();
        hideBootOfflineOverlay();
        showLogin();
      });
      bootOfflineEl = box;
    }
    const titleEl = box.querySelector?.("#boot-offline-title");
    const descEl = box.querySelector?.("#boot-offline-desc");
    const retryBtn = box.querySelector?.("#boot-offline-retry");
    const loginBtn = box.querySelector?.("#boot-offline-login");
    if (titleEl) titleEl.textContent = tx("boot.offlineTitle", "正在重新连接 Collie…");
    if (descEl) descEl.textContent = detail || tx("boot.offlineDesc", "服务可能正在重启或网络瞬断，稍后将自动恢复，无需重新登录。");
    if (retryBtn) retryBtn.textContent = tx("boot.retryNow", "立即重试");
    if (loginBtn) loginBtn.textContent = tx("boot.toLogin", "切换到登录页");
    box.hidden = false;
  }
  function scheduleBootRetry() {
    if (window.__collieDemo || isLoginVisible() || bootRetryTimer) return;
    const delay = Math.min(15000, 2000 * Math.pow(2, Math.min(bootRetryAttempt, 3)));
    bootRetryAttempt++;
    bootRetryTimer = setTimeout(() => {
      bootRetryTimer = 0;
      if (isLoginVisible() || !offlineBootPending) return;
      if (document.hidden) return;
      boot();
    }, delay);
  }
  function cancelBgAuxStreamRelease() {
    if (bgAuxReleaseTimer) { clearTimeout(bgAuxReleaseTimer); bgAuxReleaseTimer = 0; }
  }
  function scheduleBgAuxStreamRelease() {
    cancelBgAuxStreamRelease();
    if (isLoginVisible() || cachePreAuth) return;
    bgAuxReleaseTimer = setTimeout(() => {
      bgAuxReleaseTimer = 0;
      if (!document.hidden || isLoginVisible() || !booted || cachePreAuth) return;
      // Release view-scoped aux SSE streams in long-hidden tabs so multiple
      // background tabs never hold extra HTTP/1.1 connections. Their rendered
      // DOM stays intact and reconnectActiveAuxStreams() restores them on return.
      try { closeStream(); } catch {}
      try { closeWorkerDrawerStream(); } catch {}
      try { if (typeof closeExt === "function") closeExt(); } catch {}
    }, AUX_STREAM_BG_RELEASE_MS);
  }
  function teardownLiveStreams() {
    cancelBgAuxStreamRelease();
    pendingSseResync = false;
    if (sseWatchdogTimer) { clearInterval(sseWatchdogTimer); sseWatchdogTimer = 0; }
    if (liveEvRetryTimer) { clearTimeout(liveEvRetryTimer); liveEvRetryTimer = 0; }
    if (liveEvOfflineTimer) { clearTimeout(liveEvOfflineTimer); liveEvOfflineTimer = 0; }
    liveEvRetryAttempt = 0;
    if (liveEv) { try { liveEv.close(); } catch {} liveEv = null; }
    try { closeAllRemoteHubs(); } catch {}
    try { closeStream(); } catch {}
    try { closeWorkerDrawerStream(); } catch {}
    try { if (typeof closeExt === "function") closeExt(); } catch {}
  }
  function reconnectActiveAuxStreams(forceRecycle = false) {
    if (isLoginVisible() || !booted || cachePreAuth) return;
    try {
      if (view === "pane" && current && $("#gone")?.hidden) {
        const sClosed = !stream || stream.readyState === esClosedState();
        if (sClosed || forceRecycle) {
          closeStream();
          openStream();
        }
      }
    } catch {}
    try {
      if (drawerShell().hasLiveWorkerPane() && !$("#worker-drawer")?.hidden) {
        const wClosed = !wdStream || wdStream.readyState === esClosedState();
        if (wClosed || forceRecycle) {
          openWorkerDrawerStream({ preserve: true, _isReconnect: true });
        }
      }
    } catch {}
    try {
      if (typeof reconnectExtStream === "function") reconnectExtStream(forceRecycle);
    } catch {}
  }
  const LOGIN_SELF_HEAL_DELAYS = [800, 1600, 3200];
  let loginSelfHealTimer = 0;
  let loginSelfHealAttempt = 0;
  let loginSelfHealInFlight = false;
  let loginSelfHealGen = 0;
  let lastLoginFocusHealAt = 0;
  const canSelfHealFromLogin = () => !window.__collieDemo && isLoginVisible() && !document.hidden && !$("#login-token")?.value && !$("#login-form button[type='submit']")?.disabled;
  function cancelLoginSelfHeal() {
    loginSelfHealGen++;
    if (loginSelfHealTimer) { clearTimeout(loginSelfHealTimer); loginSelfHealTimer = 0; }
    loginSelfHealAttempt = 0;
    loginSelfHealInFlight = false;
  }
  async function probeLoginSessionState() {
    const t = timeoutSignal(5000);
    try {
      const res = await fetch("/api/session", { credentials: "same-origin", cache: "no-store", signal: t.signal });
      const body = await readJSONResp(res);
      if (res.ok) {
        if (body.ok && body.data?.ok === true) {
          clearGatewayAuthReloadCooldown();
          return "ok";
        }
        return "transient";
      }
      if (isLocalAuth401(res)) {
        if (authBackup.get() || isPageLoopback()) return await restoreSessionState();
        return "revoked";
      }
      if (isLocalAuth403(res)) return "revoked";
      return "transient";
    } catch {
      return "transient";
    } finally {
      t.clear();
    }
  }
  async function trySelfHealFromLogin(_fromRetry = false) {
    if (!canSelfHealFromLogin() || loginSelfHealInFlight) return;
    if (!_fromRetry) {
      if (loginSelfHealTimer) return;
      loginSelfHealAttempt = 0;
    }
    const gen = ++loginSelfHealGen;
    loginSelfHealInFlight = true;
    let st = "revoked";
    try {
      st = await probeLoginSessionState();
    } finally {
      if (gen === loginSelfHealGen) loginSelfHealInFlight = false;
    }
    if (gen !== loginSelfHealGen || !canSelfHealFromLogin()) return;
    if (st === "ok") {
      cancelLoginSelfHeal();
      boot();
      return;
    }
    if (st === "transient" && loginSelfHealAttempt < LOGIN_SELF_HEAL_DELAYS.length) {
      const delay = LOGIN_SELF_HEAL_DELAYS[loginSelfHealAttempt++];
      loginSelfHealTimer = setTimeout(() => {
        loginSelfHealTimer = 0;
        if (gen !== loginSelfHealGen || !canSelfHealFromLogin()) return;
        trySelfHealFromLogin(true);
      }, delay);
    }
  }
  function isStandaloneMode() {
    try {
      if (window.navigator.standalone === true) return true;
      if (typeof matchMedia !== "function") return false;
      return !!(
        matchMedia("(display-mode: standalone)")?.matches ||
        matchMedia("(display-mode: window-controls-overlay)")?.matches ||
        matchMedia("(display-mode: minimal-ui)")?.matches
      );
    } catch { return false; }
  }
  function syncLoginTip() {
    const tip = $("#login-tip");
    if (tip) tip.hidden = !(isStandaloneMode() || loginPairFailed);
  }
  function showLogin(opts = {}) {
    if (opts.pairFailed) loginPairFailed = true;
    loginSeq++;
    offlineBootPending = false;
    cancelSessionAutoRecover();
    cancelBootRetry();
    cancelLoginSelfHeal();
    hideBootOfflineOverlay();
    clearSnapCache();
    resetCachedHydration();
    resetSnapshotReceiver();
    lastQuotaEtag = "";
    quotaPendingEvent = null;
    if (!quotaInited) renderQuotaTriggersLite();
    allWk = { ok: false, p: null, list: null, err: false };
    _allKnownWorkersCache = null;
    superPeersCache = null;
    superPeersFetchedAt = 0;
    apiEtags.delete("peers");
    if (typeof resetUIPrefsSyncState === "function") resetUIPrefsSyncState();
    if (typeof clearSideHydrating === "function") clearSideHydrating();
    if (typeof clearNotebookColdHydrating === "function") clearNotebookColdHydrating(false);
    if (typeof resetNotebookCacheState === "function") resetNotebookCacheState();
    else apiEtags.delete("notebook");
    liveSuperSynced = false;
    if (msgStateRevealTimer) { clearTimeout(msgStateRevealTimer); msgStateRevealTimer = 0; }
    msgStateFirstQueued.clear();
    msgActionInFlight.clear();
    msgResumeInFlight = false;
    teardownLiveStreams();
    try { clearInterval(extTimer); extTimer = 0; } catch {}
    try { clearInterval(devTimer); devTimer = 0; } catch {}
    try { clearInterval(autoTimer); autoTimer = 0; } catch {}
    $("#app").hidden = true;
    $("#login").hidden = false;
    syncLoginTip();
    setTimeout(() => $("#login-token")?.focus(), 50);
  }
  function isNativeEscapeRequested() {
    const q = new URLSearchParams(location.search || "");
    if (!q.has("native")) return false;
    const v = String(q.get("native") || "").trim().toLowerCase();
    return v !== "0" && v !== "false" && v !== "no";
  }
  let pendingPeerInvite = "";
  function maybeRedirectToDefaultPlugin(redirectPath) {
    if (location.pathname !== "/" || isNativeEscapeRequested() || pendingPeerInvite) return false;
    const safe = parseSafePluginProxyUrl(redirectPath);
    if (!safe) return false;
    location.replace(safe + (location.search || "") + (location.hash || ""));
    return true;
  }
  async function postAuthJSON(url, payload) {
    const t = timeoutSignal(10000);
    let res;
    try {
      res = await fetch(url, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        credentials: "same-origin",
        body: JSON.stringify(payload),
        signal: t.signal,
      });
    } catch (err) {
      const e = new Error(err?.name === "TimeoutError" || err?.name === "AbortError"
        ? tx("login.networkTimeout", "连接超时，请检查网络或 VPN 后重试")
        : tx("login.networkError", "无法连接到 Collie 服务，请检查网络或 VPN 后重试"), { cause: err });
      e.transient = true;
      throw e;
    } finally {
      t.clear();
    }
    const body = await readJSONResp(res);
    return { res, body };
  }
  async function login(token) {
    const tok = String(token || "").trim();
    const prevTok = authBackup.get();
    const { res, body } = await postAuthJSON("/api/login", { token: tok });
    if (res.ok && body.ok) {
      if (prevTok !== tok) clearSnapCache();
      authBackup.set(tok);
      resetSessionRestoreInFlight();
      cancelSessionAutoRecover();
      cancelBootRetry();
      cancelLoginSelfHeal();
      return body.data?.redirect || "";
    }
    if (isCollieLoginRevoked401(res)) {
      const e = new Error(tx("login.badToken", "令牌不对"));
      e.authRevoked = true;
      throw e;
    }
    const e = new Error(tx("login.networkError", "无法连接到 Collie 服务，请检查网络或 VPN 后重试"));
    e.transient = true;
    throw e;
  }
  // A name the hub shows in its device list, e.g. "iPhone · Safari".
  function deviceName() {
    const ua = navigator.userAgent;
    const dev = /iPhone/.test(ua) ? "iPhone" : /iPad/.test(ua) ? "iPad" : /Android/.test(ua) ? "Android"
      : /Macintosh/.test(ua) ? "Mac" : /Windows/.test(ua) ? "Windows" : /Linux/.test(ua) ? "Linux" : tx("common.device", "设备");
    const br = /EdgA?\//.test(ua) ? "Edge" : /Chrome\//.test(ua) ? "Chrome" : /Firefox\//.test(ua) ? "Firefox" : /Safari\//.test(ua) ? "Safari" : tx("common.browser", "浏览器");
    return `${dev} · ${br}`;
  }
  async function pair(code) {
    const prevTok = authBackup.get();
    const { res, body } = await postAuthJSON("/api/pair", { code, kind: "browser", name: deviceName() });
    const data = body.data;
    if (!res.ok || !body.ok) {
      if (isCollieLoginRevoked401(res)) throw new Error(data.error || tx("login.pairFailed", "配对失败"));
      const e = new Error(tx("login.networkError", "无法连接到 Collie 服务，请检查网络或 VPN 后重试"));
      e.transient = true;
      throw e;
    }
    if (data.token) {
      if (prevTok !== String(data.token).trim()) clearSnapCache();
      authBackup.set(data.token);
      resetSessionRestoreInFlight();
      cancelSessionAutoRecover();
      cancelBootRetry();
      cancelLoginSelfHeal();
      store.set("nudge.phonePaired", true);
    }
    return data?.redirect || "";
  }
  $("#login-token")?.addEventListener("input", () => {
    cancelLoginSelfHeal();
    $("#login-token").removeAttribute("aria-invalid");
    if ($("#login-error").textContent) $("#login-error").textContent = "";
  });
  $("#login-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    cancelLoginSelfHeal();
    const input = $("#login-token");
    const btn = $("#login-form button[type='submit']");
    $("#login-error").textContent = "";
    input.removeAttribute("aria-invalid");
    const v = input.value.trim();
    const isPair = /^[A-Z2-7]{8}$/i.test(v);
    if (btn) btn.disabled = true;
    try {
      const redir = isPair ? await pair(v) : await login(v);
      loginPairFailed = false;
      input.value = "";
      if (maybeRedirectToDefaultPlugin(redir)) return;
      await boot();
    } catch (err) {
      if (isPair && !err?.transient) {
        loginPairFailed = true;
        syncLoginTip();
      }
      input.setAttribute("aria-invalid", "true");
      $("#login-error").textContent = err?.transient
        ? err.message
        : (isPair ? err.message : tx("login.badToken", "令牌不对"));
      input.focus();
    } finally {
      if (btn) btn.disabled = false;
    }
  });
  async function doLogout() {
    if (!confirm(tx("login.logoutConfirm", "确定退出当前浏览器的登录状态吗？"))) return;
    clearSnapCache();
    authBackup.clear();
    resetSessionRestoreInFlight();
    try { await fetch("/api/logout", { method: "POST", credentials: "same-origin" }); } catch {}
    location.reload();
  }

  // ───────────────────────────── live state
  let state = { ok: false, agents: [], shells: [] };
  let localState = state;     // this hub's own; state adds the other hubs'
  function tagState(s, h, online) {
    const k = h.key;
    const fix = (a) => ({ ...a, hub: k, pane_id: tagged(a.pane_id, k), machine: tagged(a.machine, k),
      workspace_id: a.workspace_id ? tagged(a.workspace_id, k) : a.workspace_id,
      // Each hub has its own Collie; only this hub's is "Collie" here.
      ...(a.name === ROUTER ? { name: "Collie · " + h.name, topic: "Collie · " + h.name } : {}) });
    const ms = s.machines && s.machines.length ? s.machines : [{ id: "", name: h.name, local: true, online: s.ok !== false }];
    // Prefer custom machine alias over raw hostname.
    const dispOf = (m) => String(m?.alias || "").trim() || m?.name || "";
    return {
      agents: (s.agents || []).map(fix), shells: (s.shells || []).map(fix),
      machines: ms.map((m) => ({ ...m, hub: k, id: tagged(m.id, k), local: false,
        name: m.local ? h.name : h.name + " · " + dispOf(m),
        online: online && (m.local ? s.ok !== false : m.online) })),
    };
  }
  function mergedState() {
    const parts = [...remote.values()].map((r) => r.state).filter(Boolean);
    if (!parts.length) return localState;
    return { ...localState,
      agents: [...(localState.agents || []), ...parts.flatMap((p) => p.agents)],
      shells: [...(localState.shells || []), ...parts.flatMap((p) => p.shells)],
      machines: [...(localState.machines && localState.machines.length ? localState.machines : [{ id: "", name: tx("common.localMachine", "本机"), local: true, online: localState.ok }]),
        ...parts.flatMap((p) => p.machines)] };
  }
  function receiveStateSnapshot(rawState, opts = {}) {
    if (!rawState || typeof rawState !== "object" || rawState._notModified) return false;
    const isSSE = opts.source === "sse";
    const ticket = !isSSE ? (opts.ticket || getSnapshotRestTicket("state", rawState)) : null;
    if (isSSE) {
      if (opts.sseConnId && opts.sseConnId !== snapshotActiveSseConnId) return false;
      if (typeof opts.loginSeq === "number" && opts.loginSeq !== loginSeq) return false;
    } else if (ticket) {
      if (!isSnapshotRestTicketFresh("state", ticket)) return false;
    }
    const hydrating = !!opts.hydrating || (!isSSE && !ticket && hydratedFromCache && !liveSuperSynced);
    localState = rawState;
    syncReadCursorFromServer(localState?.last_read_entry_id, sup.entries);
    const next = mergedState();
    state = next;
    commitSnapshotChannel("state", {
      source: isSSE ? "sse" : (ticket ? "rest" : "direct"),
      ticket,
      etag: isSSE ? opts.etag : (ticket ? ticket.etag : opts.etag),
      hydrating,
    });
    if (opts.notify) notifyTransitions(next);
    if (opts.cacheWrite) scheduleSnapCacheWrite();
    if (opts.render) {
      scheduleLiveUpdates(LIVE_SIDE | LIVE_UPDATE_ENTRY | (view === "pane" ? LIVE_HEAD : 0) | (view === "collie" ? LIVE_SUPER : 0));
    }
    return true;
  }
  function setLocalState(next, opts = {}) {
    return receiveStateSnapshot(next, opts);
  }
  function remoteChanged() {
    const m = mergedState();
    notifyTransitions(m);
    state = m;
    renderSide();
    if (view === "pane") renderHead();
    if (drawerShell().isWorkerOpen()) syncWorkerDrawerMeta();
  }
  function closeRemoteHub(r) {
    if (!r) return;
    if (r.goneTimer) { clearTimeout(r.goneTimer); r.goneTimer = 0; }
    if (r.retryTimer) { clearTimeout(r.retryTimer); r.retryTimer = 0; }
    if (r.es) { try { r.es.close(); } catch {} r.es = null; }
  }
  function closeAllRemoteHubs() {
    for (const [, r] of remote) closeRemoteHub(r);
  }
  function connectHub(h) {
    let r = remote.get(h.key);
    if (!r) { r = { state: tagState({}, h, false), etag: "" }; remote.set(h.key, r); }
    else if (r.url && r.url !== h.url) { r.online = false; r.etag = ""; r.raw = null; }
    closeRemoteHub(r);
    const es = r.es = createSharedEventSource({
      channelKey: "remote:" + h.key,
      eventTypes: ["ping", "state"],
      buildUrl: () => esURL("/api/events", h),
      getEtags: () => ({ state: r.online ? (r.etag || "") : "" }),
    });
    es.addEventListener("state", (e) => {
      if (r.es !== es) return;
      if (r.goneTimer) { clearTimeout(r.goneTimer); r.goneTimer = 0; }
      let parsed;
      try { parsed = JSON.parse(e.data); } catch { return; }
      r.raw = parsed;
      r.online = true;
      r.etag = e.lastEventId ? String(e.lastEventId) : sseDataTag(e.data);
      r.state = tagState(r.raw, h, true);
      remoteChanged();
    });
    es.onerror = () => {
      if (r.es !== es) return;
      // A blip reconnects by itself; only a hub that stays away goes grey.
      if (r.goneTimer) clearTimeout(r.goneTimer);
      r.goneTimer = setTimeout(() => {
        r.goneTimer = 0;
        if (r.es !== es) return;
        r.online = false;
        r.etag = "";
        r.state = tagState({ ...(r.raw || {}), agents: [], shells: [] }, h, false);
        remoteChanged();
      }, 8000);
      if (es.readyState === esClosedState() && r.es === es && !r.retryTimer) {
        r.retryTimer = setTimeout(() => {
          r.retryTimer = 0;
          if (r.es !== es || isLoginVisible() || document.hidden) return;
          if (es._isShared) es.forceReconnect(es.isLeader);
          else connectHub(h);
        }, es.isSharedFollower ? 5300 : 5000);
      }
    };
  }
  async function loadHubs() {
    try { hubs = (await api("/api/hubs")).hubs || []; } catch { return; }
    if (isLoginVisible()) return;
    for (const [k, r] of remote) if (!hubs.some((h) => h.key === k)) { closeRemoteHub(r); remote.delete(k); }
    for (const h of hubs) if (!remote.get(h.key)?.es || remote.get(h.key).url !== h.url) { connectHub(h); remote.get(h.key).url = h.url; }
    state = mergedState();
    renderSide();
  }
  let sup = { router: { status: "asleep" }, entries: [], workers: [], queued: 0, msg_states: {} };
  const MSG_QUEUED_REVEAL_MS = 2000;
  const msgStateFirstQueued = new Map();
  const msgActionInFlight = new Set();
  let msgStateRevealTimer = 0;
  let msgResumeInFlight = false;
  let lastMsgNearBottom = true;
  function msgStatesFingerprint(ms = sup.msg_states) {
    if (!ms || typeof ms !== "object") return "0";
    const keys = Object.keys(ms);
    if (!keys.length) return "0";
    keys.sort();
    const parts = [];
    for (let i = 0; i < keys.length; i++) {
      const k = keys[i];
      const v = ms[k];
      if (!v) continue;
      parts.push(`${k}:${v.state || ""}:${v.reason || ""}:${v.since || ""}`);
    }
    return parts.join(",");
  }
  function isEntryCollieProcessing(entryId) {
    if (!entryId) return false;
    return sup.msg_states?.[entryId]?.state === "processing";
  }
  function hasAnyProcessingMsgState() {
    const ms = sup.msg_states;
    if (!ms || typeof ms !== "object") return false;
    for (const st of Object.values(ms)) {
      if (st && st.state === "processing") return true;
    }
    return false;
  }
  function queuedEntryElapsedMs(entryId, rawState, now = Date.now()) {
    const tracked = msgStateFirstQueued.get(entryId);
    if (typeof tracked === "number") return Math.max(0, now - tracked);
    if (rawState?.since) {
      const parsed = Date.parse(rawState.since);
      if (Number.isFinite(parsed) && parsed > 0) return Math.max(0, now - parsed);
    }
    return 0;
  }
  function syncMsgStateTracking(nextSup, hadSyncedBefore = false) {
    if (msgStateRevealTimer) { clearTimeout(msgStateRevealTimer); msgStateRevealTimer = 0; }
    const ms = nextSup?.msg_states && typeof nextSup.msg_states === "object" ? nextSup.msg_states : {};
    const now = Date.now();
    const activeQueued = new Set();
    let soonestDelay = Infinity;
    for (const [id, st] of Object.entries(ms)) {
      if (!id || !st || st.state !== "queued") continue;
      activeQueued.add(id);
      if (!msgStateFirstQueued.has(id)) {
        let firstAt = now;
        if (!hadSyncedBefore && st.since) {
          const parsed = Date.parse(st.since);
          if (Number.isFinite(parsed) && parsed > 0 && (now - parsed) >= MSG_QUEUED_REVEAL_MS) {
            firstAt = parsed;
          }
        }
        msgStateFirstQueued.set(id, firstAt);
      }
      if (!st.reason) {
        const elapsed = now - msgStateFirstQueued.get(id);
        if (elapsed < MSG_QUEUED_REVEAL_MS) {
          const rem = Math.max(40, MSG_QUEUED_REVEAL_MS - elapsed + 20);
          if (rem < soonestDelay) soonestDelay = rem;
        }
      }
    }
    for (const id of [...msgStateFirstQueued.keys()]) {
      if (!activeQueued.has(id)) msgStateFirstQueued.delete(id);
    }
    if (soonestDelay < Infinity) {
      msgStateRevealTimer = setTimeout(() => {
        msgStateRevealTimer = 0;
        syncMsgStateTracking(sup, true);
        if (view === "collie") renderSuper({ busyTimer: true });
        if (activeThreadRoot && typeof syncThreadDrawer === "function") syncThreadDrawer();
      }, soonestDelay);
    }
  }
  let prevStatus = new Map();
  let prevAskVisible = new Map();
  let prevNotifyKind = new Map();
  let prevWorkerPanes = new Set();
  function isAgentAskVisible(a) {
    return !!(a && a.status === "blocked" && !a.ask_silenced);
  }
  let view = null;     // "collie" | "auto" | "pane" | null
  let current = null;  // pane id when view === "pane"

  let superComposing = false;
  let collieScrolling = false;
  let collieTouchActive = false;
  let collieTouchMomentum = false;
  let pendingOlderCommit = null;
  let pendingOlderRetryTimer = 0;
  let olderCommitChainLatch = false;
  let olderCommitTop = 0;
  let olderRecheckRAF = 0;
  let onCollieUserScrollSettled = () => {};
  let collieScrollEndTimer = 0;
  let collieScrollCapTimer = 0;
  let deferredScrollMask = 0;
  let vvTransitioning = false;
  let deferredViewportMask = 0;
  let kbFlipRAF = 0, kbFlipTimer = 0, kbFlipEls = [], kbFlipPrimary = null, kbFlipOnEnd = null;
  let kbFlipDir = 0, kbFlipFocusedEl = null;
  let kbFlipScroller = null, kbFlipScrollerStartY = 0, kbFlipScrollerTargetY = 0, kbFlipScrollerCurY = 0, kbFlipScrollerPinTop = -1, kbFlipScrollerMargin = false;
  let kbFlipBars = [], kbFlipBarStartY = 0, kbFlipBarCurY = 0;
  let rootVHSyncPending = false;
  function isKbFlipActive() {
    return !!(kbFlipEls.length || kbFlipScroller);
  }
  let deferredSheetMask = 0;
  let sheetAnimCapTimer = 0;
  let liveUpdateMask = 0;
  let liveUpdateRAF = 0;
  const LIVE_COMPOSE_FALLBACK_MS = 1200;
  let liveComposeTimer = 0;
  const LIVE_SIDE = 1, LIVE_PENDING_BARS = 2, LIVE_SUPER = 4, LIVE_UPDATE_ENTRY = 8, LIVE_HEAD = 16;
  function isAnyMobileSheetAnimating() {
    for (const id of ["#worker-drawer", "#thread-drawer", "#file-view"]) {
      const el = $(id);
      if (el && (el.classList?.contains("is-sheet-opening") || el.classList?.contains("is-sheet-prep") || el.classList?.contains("is-sheet-closing") || el.classList?.contains("is-drag-dismissing") || (el._slideSettleAt && el._slideSettleAt > performance.now() + 16))) {
        return true;
      }
    }
    return false;
  }
  function flushDeferredSheetUpdates() {
    if (sheetAnimCapTimer) { clearTimeout(sheetAnimCapTimer); sheetAnimCapTimer = 0; }
    if (deferredSheetMask) {
      const pending = deferredSheetMask;
      deferredSheetMask = 0;
      scheduleLiveUpdates(pending);
    }
  }
  let _lastAnimBg = null, _lastAnimIdle = null, _lastComposerFocus = null;
  function syncComposerFocusClass(focused) {
    const root = document.documentElement;
    if (!root?.classList) return;
    const vc = $("#v-collie");
    const next = !!focused && view === "collie" && !document.hidden && !vc?.hidden && !vc?.classList?.contains?.("is-parked");
    if (next === _lastComposerFocus) return;
    _lastComposerFocus = next;
    root.classList.toggle("is-composer-focus", next);
  }
  function hasActiveWork() {
    const rs = sup.router?.status;
    if (rs === "working" || rs === "starting" || rs === "waiting" || rs === "dreaming") return true;
    if (sup.router?.queued_chat && !sup.paused) return true;
    if (hasAnyProcessingMsgState()) return true;
    if ((pendingSays?.length || 0) > 0 || (typeof hasLocalPendingSend === "function" && hasLocalPendingSend())) return true;
    for (const w of sup.workers || []) {
      if (w && !w.ended && workerBusy(w)) return true;
    }
    for (const a of state.agents || []) {
      const st = effectiveAgentStatus(a);
      if (st === "working" || st === "starting" || st === "waiting") return true;
    }
    return false;
  }
  function syncAnimPowerState() {
    const root = document.documentElement;
    if (!root?.classList) return;
    const bg = !!document.hidden;
    const idle = !hasActiveWork();
    if (bg !== _lastAnimBg) {
      _lastAnimBg = bg;
      root.classList.toggle("is-bg", bg);
    }
    if (idle !== _lastAnimIdle) {
      _lastAnimIdle = idle;
      root.classList.toggle("is-idle", idle);
    }
    syncComposerFocusClass(!bg && document.activeElement === $("#super-input"));
  }
  function clearPendingOlderRetry() {
    if (pendingOlderRetryTimer) { clearTimeout(pendingOlderRetryTimer); pendingOlderRetryTimer = 0; }
  }
  function cancelOlderRecheckRAF() {
    if (olderRecheckRAF && typeof cancelAnimationFrame === "function") cancelAnimationFrame(olderRecheckRAF);
    olderRecheckRAF = 0;
  }
  function schedulePendingOlderRetry(delayMs = 80) {
    clearPendingOlderRetry();
    pendingOlderRetryTimer = setTimeout(() => {
      pendingOlderRetryTimer = 0;
      if (view !== "collie" || !pendingOlderCommit) return;
      if (collieTouchActive || collieScrolling) return;
      const sc = typeof viewScroller === "function" ? viewScroller("collie") : ($("#super-thread")?.parentElement || null);
      if (sc && sc.scrollTop < 0) {
        schedulePendingOlderRetry(80);
        return;
      }
      if (typeof flushPendingOlderBatch === "function") flushPendingOlderBatch();
    }, delayMs);
  }
  function endCollieUserScroll(dropDeferred = false) {
    if (collieScrollEndTimer) { clearTimeout(collieScrollEndTimer); collieScrollEndTimer = 0; }
    if (collieScrollCapTimer) { clearTimeout(collieScrollCapTimer); collieScrollCapTimer = 0; }
    collieScrolling = false;
    const sc = typeof viewScroller === "function" ? viewScroller("collie") : ($("#super-thread")?.parentElement || null);
    if (dropDeferred) {
      collieTouchMomentum = false;
      clearPendingOlderRetry();
      cancelOlderRecheckRAF();
      cancelTopicReadSync();
      deferredScrollMask = 0;
      pendingOlderCommit = null;
      olderCommitChainLatch = false;
      return;
    }
    if (!sc || sc.scrollTop >= 0) collieTouchMomentum = false;
    if (sc && view === "collie") {
      const curNear = isCollieNearBottom(sc);
      if (curNear !== lastMsgNearBottom) {
        lastMsgNearBottom = curNear;
        if (hasAnyProcessingMsgState()) deferredScrollMask |= LIVE_SUPER;
      }
    }
    if (typeof onCollieUserScrollSettled === "function") onCollieUserScrollSettled();
    flushDeferredTopicReadSync();
    if (!collieTouchActive && pendingOlderCommit && typeof flushPendingOlderBatch === "function") {
      if (sc && sc.scrollTop < 0) {
        schedulePendingOlderRetry(80);
      } else {
        flushPendingOlderBatch();
      }
    }
    if (deferredScrollMask) {
      const pending = deferredScrollMask;
      deferredScrollMask = 0;
      scheduleLiveUpdates(pending);
    }
  }
  function noteCollieUserScroll(sc, opts = null) {
    if (view !== "collie" || !sc) return false;
    if (!opts?.checkedProg && collieScroll().consumeProgrammatic(sc)) return false;
    const nearB = isCollieNearBottom(sc);
    if (hydratedFromCache && !liveSuperSynced) {
      if (!nearB || collieUserGestureSinceHydrate) {
        userScrolledSinceCacheHydrate = true;
      } else {
        return false;
      }
    }
    collieScroll().clearRestore();
    cancelInitialAnchor();
    if (nearB) {
      olderCommitChainLatch = false;
      if (!lastMsgNearBottom) {
        lastMsgNearBottom = true;
        if (hasAnyProcessingMsgState()) scheduleLiveUpdates(LIVE_SUPER);
      }
      if (collieScrolling) endCollieUserScroll(false);
      return true;
    }
    if (lastMsgNearBottom) {
      lastMsgNearBottom = false;
      if (hasAnyProcessingMsgState()) deferredScrollMask |= LIVE_SUPER;
    }
    collieScrolling = true;
    if (collieScrollEndTimer) clearTimeout(collieScrollEndTimer);
    collieScrollEndTimer = setTimeout(() => {
      collieScrollEndTimer = 0;
      endCollieUserScroll(false);
    }, 150);
    return true;
  }
  function flushLiveUpdates() {
    liveUpdateRAF = 0;
    if (liveComposeTimer) { clearTimeout(liveComposeTimer); liveComposeTimer = 0; }
    const mask = liveUpdateMask;
    liveUpdateMask = 0;
    if (!mask) return;
    // Read-heavy Collie timeline update runs before sidebar DOM writes so
    // renderSuper() measures a clean layout tree instead of triggering a forced
    // full-document style recalc after renderSide().
    if ((mask & LIVE_SUPER) && view === "collie") renderSuper();
    if (mask & LIVE_SIDE) renderSide();
    if (mask & LIVE_PENDING_BARS) renderRouterPendingBars();
    if (mask & LIVE_UPDATE_ENTRY) renderUpdateEntry();
    if ((mask & LIVE_HEAD) && view === "pane") renderHead();
    if ((mask & LIVE_HEAD || mask & LIVE_SIDE || mask & LIVE_SUPER) && drawerShell().isWorkerOpen()) syncWorkerDrawerMeta();
  }
  function scheduleLiveUpdates(mask) {
    if (!mask && liveUpdateMask) {
      mask = liveUpdateMask;
      liveUpdateMask = 0;
    }
    if (collieScrolling && view === "collie" && !superComposing && !document.hidden && typeof requestAnimationFrame === "function") {
      const deferBits = LIVE_SUPER | (narrow() ? LIVE_SIDE : 0);
      const toDefer = mask & deferBits;
      if (toDefer) {
        deferredScrollMask |= toDefer;
        mask &= ~deferBits;
        if (!collieScrollCapTimer) {
          collieScrollCapTimer = setTimeout(() => {
            collieScrollCapTimer = 0;
            if (!deferredScrollMask || view !== "collie") return;
            if (collieTouchActive) {
              // Never force-flush LIVE_SUPER mid-finger-drag; touchend/endCollieUserScroll flushes cleanly.
              const nonSuper = deferredScrollMask & ~LIVE_SUPER;
              if (nonSuper) {
                deferredScrollMask &= LIVE_SUPER;
                const wasScrolling = collieScrolling;
                collieScrolling = false;
                scheduleLiveUpdates(nonSuper);
                collieScrolling = wasScrolling;
              }
              return;
            }
            const pending = deferredScrollMask;
            deferredScrollMask = 0;
            const wasScrolling = collieScrolling;
            collieScrolling = false;
            scheduleLiveUpdates(pending);
            collieScrolling = wasScrolling;
          }, 600);
        }
      }
      if (!mask) return;
    }
    if ((vvTransitioning || isKbFlipActive()) && view === "collie" && !superComposing && !document.hidden && typeof requestAnimationFrame === "function") {
      const deferBits = LIVE_SUPER | (narrow() ? LIVE_SIDE : 0);
      const toDefer = mask & deferBits;
      if (toDefer) {
        deferredViewportMask |= toDefer;
        mask &= ~deferBits;
      }
      if (!mask) return;
    }
    if (!superComposing && !document.hidden && typeof requestAnimationFrame === "function" && isAnyMobileSheetAnimating()) {
      const deferBits = LIVE_SUPER | LIVE_SIDE | LIVE_PENDING_BARS | LIVE_HEAD;
      const toDefer = mask & deferBits;
      if (toDefer) {
        deferredSheetMask |= toDefer;
        mask &= ~deferBits;
        if (!sheetAnimCapTimer) {
          sheetAnimCapTimer = setTimeout(() => {
            sheetAnimCapTimer = 0;
            if (!isAnyMobileSheetAnimating()) flushDeferredSheetUpdates();
            else if (deferredSheetMask) {
              const pending = deferredSheetMask;
              deferredSheetMask = 0;
              liveUpdateMask |= pending;
              flushLiveUpdates();
            }
          }, 380);
        }
      }
      if (!mask) return;
    }
    liveUpdateMask |= mask;
    if (superComposing) {
      if (!liveComposeTimer) {
        liveComposeTimer = setTimeout(() => {
          liveComposeTimer = 0;
          if (liveUpdateMask) flushLiveUpdates();
        }, LIVE_COMPOSE_FALLBACK_MS);
      }
      return;
    }
    if (document.hidden || typeof requestAnimationFrame !== "function") {
      flushLiveUpdates();
      return;
    }
    if (!liveUpdateRAF) {
      let ranSync = false;
      const id = requestAnimationFrame(() => {
        ranSync = true;
        flushLiveUpdates();
      });
      if (!ranSync) liveUpdateRAF = id;
    }
  }
  function bindCompositionGuard(el) {
    if (!el || el._compGuardBound) return;
    el._compGuardBound = true;
    const onStart = () => { superComposing = true; };
    const onUpdate = () => {
      if (!superComposing || !liveComposeTimer) return;
      clearTimeout(liveComposeTimer);
      liveComposeTimer = setTimeout(() => {
        liveComposeTimer = 0;
        if (liveUpdateMask) flushLiveUpdates();
      }, LIVE_COMPOSE_FALLBACK_MS);
    };
    const onEnd = () => {
      if (!superComposing) return;
      superComposing = false;
      if (liveComposeTimer) { clearTimeout(liveComposeTimer); liveComposeTimer = 0; }
      if (liveUpdateMask) scheduleLiveUpdates(0);
    };
    el.addEventListener("compositionstart", onStart);
    el.addEventListener("compositionupdate", onUpdate);
    el.addEventListener("compositionend", onEnd);
    el.addEventListener("blur", onEnd);
  }
  function bindComposerFocusGuard(el) {
    if (!el || el._composerFocusBound) return;
    el._composerFocusBound = true;
    el.addEventListener("focus", () => syncComposerFocusClass(true));
    el.addEventListener("blur", () => syncComposerFocusClass(false));
    if (document.activeElement === el) syncComposerFocusClass(true);
  }
  function resetCompositionGuard() {
    if (!superComposing) return;
    superComposing = false;
    if (liveComposeTimer) { clearTimeout(liveComposeTimer); liveComposeTimer = 0; }
    if (liveUpdateMask) scheduleLiveUpdates(0);
  }
  bindCompositionGuard($("#super-input"));
  bindComposerFocusGuard($("#super-input"));
  bindCompositionGuard($("#td-input"));

  var sseStreamOffline = false;
  function setSseStreamOffline(offline) {
    const next = !!offline;
    if (sseStreamOffline === next) return;
    sseStreamOffline = next;
    if (!next) {
      dismissHubOfflineToast();
      if (typeof retryBrokenThumbs === "function") retryBrokenThumbs("sse-online");
    }
    if (booted && !cachePreAuth) {
      try { if (view === "collie") renderSuper({ busyTimer: true }); } catch {}
      try { if (activeThreadRoot) syncThreadDrawer(); } catch {}
      try { renderCollieThreadsMenu?.(); } catch {}
    }
  }
  function setConnDotState(online) {
    const isOn = !!online;
    if (isOn) dismissHubOfflineToast();
    for (const el of [$("#conn"), $("#rail-conn")]) {
      if (!el?.classList) continue;
      if (el.classList.contains("on") !== isOn) el.classList.toggle("on", isOn);
      if (el.classList.contains("off") !== !isOn) el.classList.toggle("off", !isOn);
    }
  }
  const RELOADED_FOR_UPDATE_KEY = "collie.reloadedForUpdate";
  const RELOADED_UNREAD_MARKER_KEY = "collie.reloadedUnreadMarker";
  let updateReloadPassiveReadPaused = false;
  let preservedUpdateUnreadMarkerId = "";
  let _unbindUpdateReloadInteract = null;
  let pendingResumeAnchor = false, unreadSepDirty = false;
  function armResumeAnchor() {
    if (view !== "collie" || !booted || cachePreAuth || isLoginVisible()) return;
    const sc = viewScroller("collie");
    if (!sc || isCollieNearBottom(sc)) pendingResumeAnchor = true;
  }
  function clearUnreadMarker() {
    if (sessionUnreadMarkerId) unreadSepDirty = true;
    sessionUnreadMarkerId = "";
    if (!updateReloadPassiveReadPaused && liveSuperSynced) preservedUpdateUnreadMarkerId = "";
    skippedUnreadReturn = null;
    collieScroll().cancelUnreadAnchor();
  }
  function reanchorCollieUnread(noAnim, clearMarker) {
    collieScroll().cancelUnreadAnchor({ clearAllRestore: true });
    unreadAnchorApplied = false;
    skippedUnreadReturn = null;
    if (clearMarker) sessionUnreadMarkerId = "";
    renderSuper(noAnim ? { unreadAnchor: true, noEnterAnim: true } : { unreadAnchor: true });
  }
  function isMainSSEHealthy(now = Date.now()) {
    if (!liveEv || liveEv.readyState !== esOpenState()) return false;
    const act = Math.max(lastSSEActivityAt, liveEv._isShared ? (liveEv.lastActivityAt || 0) : 0);
    if (act > 0 && (now - act) > SSE_ZOMBIE_MS) return false;
    return true;
  }
  function resumeStream(reason, opts = {}) {
    const force = !!opts?.force || reason === "watchdog" || reason === "pageshow" || reason === "online";
    if (!force && isMainSSEHealthy()) {
      reconnectActiveAuxStreams(false);
      return;
    }
    armResumeAnchor();
    connect({ force });
    reconnectActiveAuxStreams(true);
    if (reason === "online" && typeof retryBrokenThumbs === "function") retryBrokenThumbs("online");
    if (reason === "pageshow" && hubs.length) loadHubs();
    silentRevalidateOnResume(reason);
  }
  function receiveSuperSnapshot(rawSup, opts = {}) {
    if (!rawSup || typeof rawSup !== "object" || rawSup._notModified) return false;
    const isSSE = opts.source === "sse";
    const ticket = !isSSE ? (opts.ticket || getSnapshotRestTicket("super", rawSup)) : null;
    if (isSSE) {
      if (opts.sseConnId && opts.sseConnId !== snapshotActiveSseConnId) return false;
      if (typeof opts.loginSeq === "number" && opts.loginSeq !== loginSeq) return false;
    } else if (ticket) {
      if (!isSnapshotRestTicketFresh("super", ticket)) return false;
    }
    if (liveSuperSynced && (rawSup.chat_revision || 0) < (sup.chat_revision || 0)) {
      return false;
    }
    const fromCacheReconcile = !!opts.fromCacheReconcile;
    const fromResume = pendingResumeAnchor && !fromCacheReconcile;
    if (pendingResumeAnchor) pendingResumeAnchor = false;
    const prevHydrated = hydratedFromCache && !liveSuperSynced;
    const hadSyncedBefore = liveSuperSynced;
    const prevNotifyConn = hasAnyNotifyChannelConnected();
    const pinnedUnchanged = !Array.isArray(rawSup?.pinned) && !!rawSup?.pinned_unchanged && Array.isArray(sup?.pinned);
    const workersUnchanged = !Array.isArray(rawSup?.workers) && !!rawSup?.workers_unchanged && !Array.isArray(rawSup?.workers_patch) && Array.isArray(sup?.workers);
    const entriesUnchanged = !Array.isArray(rawSup?.entries) && !!rawSup?.entries_unchanged && Array.isArray(sup?.entries);
    const topicsUnchanged = !Array.isArray(rawSup?.topics) && !!rawSup?.topics_unchanged && !Array.isArray(rawSup?.topics_patch) && Array.isArray(sup?.topics);
    const threadsUnchanged = !Array.isArray(rawSup?.threads) && !!rawSup?.threads_unchanged && Array.isArray(sup?.threads);
    const endedIdxUnchanged = !Array.isArray(rawSup?.ended_worker_index) && !!rawSup?.ended_worker_index_unchanged && Array.isArray(sup?.ended_worker_index);
    const prevSideMeta = hadSyncedBefore ? [
      sup.router?.status || "",
      sup.router?.turn_kind || "",
      sup.queued || 0,
      sup.timers_count ?? "",
      sup.follow?.next || "",
      sup.last_read_entry_id || "",
      (sup.pending || []).length,
      sup.pending?.[0]?.id || "",
      sup.pending?.[sup.pending.length - 1]?.id || "",
      sup.integrations_summary?.error || 0,
      sup.plugins_summary?.error || 0,
      sup.peers_summary?.pending_incoming || 0,
      sup.peers_summary?.active || 0,
    ].join("|") : "";
    const prevPendBarMeta = hadSyncedBefore ? [
      sup.paused ? 1 : 0,
      sup.router?.alive ? 1 : 0,
      sup.router?.status || "",
      sup.router?.fallback_active ? 1 : 0,
      sup.router?.pending_switch?.kind || "",
      sup.router?.pending_switch?.model || "",
      sup.router?.error?.code || "",
      sup.peers_summary?.pending_incoming || 0,
    ].join("|") : "";
    const rawEntries = Array.isArray(rawSup?.entries) ? rawSup.entries : (entriesUnchanged ? sup.entries : []);
    if (!entriesUnchanged) ingestEntryFileMeta(rawEntries);
    const firstPrevId = sup.entries?.[0]?.id || "";
    let effectiveSup = rawSup;
    let nextRawEntries = rawEntries;
    const isRealDom = typeof Document === "function" && document instanceof Document;
    if (entriesUnchanged) {
      if (cacheTailFloorId && (anchorWin || older.length)) clearCacheTailDefer();
      else if (cacheDeferredOlder.length) effectiveSup = { ...rawSup, earlier: true };
    } else if (isRealDom && !anchorWin && !older.length && rawEntries.length) {
      const floorTarget = (prevHydrated && fromCacheReconcile) ? firstPrevId : cacheTailFloorId;
      if (floorTarget) {
        let cut = -1;
        for (let i = 0; i < rawEntries.length; i++) {
          if (rawEntries[i]?.id === floorTarget) { cut = i; break; }
        }
        if (cut > 0) {
          const effReadN = Math.max(entryIdNum(rawSup.last_read_entry_id), entryIdNum(readCursorId));
          if (effReadN > 0) {
            for (let i = 0; i < cut; i++) {
              const ent = rawEntries[i];
              if (ent && isSubstantiveUnread(ent) && entryIdNum(ent.id) > effReadN) {
                cut = 0;
                break;
              }
            }
          }
          if (cut > 0) {
            cacheTailFloorId = rawEntries[cut].id;
            cacheDeferredOlder = rawEntries.slice(0, cut);
            cacheDeferredHasMore = !!rawSup.earlier;
            nextRawEntries = rawEntries.slice(cut);
            effectiveSup = { ...rawSup, entries: nextRawEntries, earlier: true };
          } else {
            clearCacheTailDefer();
          }
        } else if (!prevHydrated) {
          clearCacheTailDefer();
        }
      }
    } else if (cacheTailFloorId && (anchorWin || older.length)) {
      clearCacheTailDefer();
    }
    const maybeSpilled = !anchorWin && !!sup.entries?.length && (!firstPrevId || nextRawEntries[0]?.id !== firstPrevId);
    const needScrollProbe = view === "collie" && (fromCacheReconcile || fromResume || maybeSpilled);
    const layoutFrozen = vvTransitioning || isKbFlipActive() || drawerShell().isGliding();
    const beforeScroll = needScrollProbe ? viewScroller("collie") : null;
    const wasAtBottom = beforeScroll
      ? (layoutFrozen ? collieScroll().stickBottom : (beforeScroll.clientHeight > 0 ? isCollieNearBottom(beforeScroll) : true))
      : true;
    const prevCached = fromCacheReconcile ? chatEntries() : null;
    const prevBlockedWorkers = new Set();
    if (!workersUnchanged) {
      for (const pw of sup.workers || []) {
        if (pw && !pw.ended && pw.status === "blocked" && !pw.ask_silenced) {
          if (pw.name) prevBlockedWorkers.add("n:" + pw.name);
          if (pw.pane_id) prevBlockedWorkers.add("p:" + pw.pane_id);
        }
      }
    }
    const prevHadOlder = !anchorWin ? canLoadOlder() : false;
    let beforeAnchor = null;
    if (!anchorWin && !wasAtBottom && beforeScroll) {
      if (layoutFrozen) {
        const saved = scrollByRoute.get("collie");
        if (saved && !saved.atBottom && saved.anchorId) beforeAnchor = saved;
      } else if (beforeScroll.clientHeight > 0) {
        beforeAnchor = captureCollieAnchor(beforeScroll);
      }
    }
    let skipSpill = prevHydrated;
    if (prevHydrated && !anchorWin && beforeAnchor) {
      const keepIds = collectAnchorKeepIds(beforeAnchor);
      const anchorMissingInNext = keepIds.length > 0 && !nextRawEntries.some((e) => e?.id === keepIds[0]);
      if (anchorMissingInNext) {
        const srvReadN = entryIdNum(rawSup?.last_read_entry_id);
        const maxNextN = latestEntryNum(nextRawEntries);
        const willAutoJumpBottom = fromCacheReconcile && !userScrolledSinceCacheHydrate && !!cachedUnreadFirstId
          && maxNextN > 0 && srvReadN >= maxNextN;
        if (!willAutoJumpBottom) skipSpill = false;
      }
    }
    sup = normSup(effectiveSup, { skipSpill, preserveAnchor: beforeAnchor, prevHadOlder, _fromSnapshotReceiver: true });
    commitSnapshotChannel("super", {
      source: isSSE ? "sse" : (ticket ? "rest" : "direct"),
      ticket,
      etag: isSSE ? opts.etag : (ticket ? ticket.etag : opts.etag),
    });
    syncMsgStateTracking(sup, hadSyncedBefore);
    if (typeof reconcileSuperLocalSend === "function") reconcileSuperLocalSend(sup);
    if (prevBlockedWorkers.size) {
      for (const nw of sup.workers || []) {
        if (!nw) continue;
        const wasBlocked = (nw.name && prevBlockedWorkers.has("n:" + nw.name)) || (nw.pane_id && prevBlockedWorkers.has("p:" + nw.pane_id));
        if (wasBlocked && (nw.ended || nw.status !== "blocked" || nw.ask_silenced)) {
          dismissBlockedToast(nw.pane_id, nw.name);
        }
      }
    }
    chpHandleLiveRouter(sup.router);
    if (typeof syncPendingUpdateFromServer === "function") {
      syncPendingUpdateFromServer(rawSup?.pending_update || null, rawSup?.update_error || null, { fromSSE: true });
    }
    liveSuperGen++;
    liveSuperSynced = true;
    clearGatewayAuthReloadCooldown();
    pendingSseResync = false;
    hydratedFromCache = false;
    const nextNotifyConn = hasAnyNotifyChannelConnected();
    if (hadSyncedBefore && !prevNotifyConn && nextNotifyConn) {
      maybePromptMorningBriefAfterNotify();
    }
    syncCollieNotifyWatermark(sup.entries, !!opts.allowNotify);
    const appliedLiveState = opts.liveState ? receiveStateSnapshot(opts.liveState) : false;
    syncQuotaContext();
    scheduleSnapCacheWrite();
    if (opts.skipRender) return true;
    if (fromCacheReconcile) {
      renderSide();
      renderRouterPendingBars();
      if (view === "collie") {
        if (anchorWin) {
          const unreadNow = computeUnreadInfo(liveChatEntries(), readCursorId);
          if (unreadNow.count === 0 && sessionUnreadMarkerId && sessionUnreadMarkerId !== preservedUpdateUnreadMarkerId && entryIdNum(readCursorId) >= entryIdNum(sessionUnreadMarkerId)) clearUnreadMarker();
          renderSuper({ noEnterAnim: true });
        } else {
          const unreadNow = computeUnreadInfo(chatEntries(), readCursorId);
          const uncachedFirst = unreadNow.count > 0 && !!unreadNow.firstUnreadId
            && !prevCached?.some((e) => e?.id === unreadNow.firstUnreadId);
          const shouldReanchorUnread = (!userScrolledSinceCacheHydrate && (
            (unreadNow.count > 0 && (wasAtBottom || unreadNow.firstUnreadId !== cachedUnreadFirstId))
            || (unreadNow.count === 0 && !!cachedUnreadFirstId && !wasAtBottom)
          )) || (wasAtBottom && uncachedFirst);
          if (shouldReanchorUnread) {
            reanchorCollieUnread(true, true);
          } else {
            if (unreadNow.count === 0 && sessionUnreadMarkerId && sessionUnreadMarkerId !== preservedUpdateUnreadMarkerId && entryIdNum(readCursorId) >= entryIdNum(sessionUnreadMarkerId)) clearUnreadMarker();
            renderSuper({ noEnterAnim: true });
          }
          const sc = viewScroller("collie");
          if (!shouldReanchorUnread && !uncachedFirst && sc && isCollieNearBottom(sc)) maybeScheduleReadAtBottom();
        }
      }
      cachedUnreadFirstId = "";
      userScrolledSinceCacheHydrate = false;
      collieUserGestureSinceHydrate = false;
    } else if (fromResume && view === "collie") {
      const unreadNow = computeUnreadInfo(chatEntries(), readCursorId);
      if (shouldDockUnread(unreadNow) && wasAtBottom) {
        renderSide();
        renderRouterPendingBars();
        reanchorCollieUnread(false, true);
      } else {
        if (unreadNow.count === 0 && sessionUnreadMarkerId && sessionUnreadMarkerId !== preservedUpdateUnreadMarkerId && entryIdNum(readCursorId) >= entryIdNum(sessionUnreadMarkerId)) clearUnreadMarker();
        scheduleLiveUpdates(LIVE_SIDE | LIVE_PENDING_BARS | LIVE_SUPER | (appliedLiveState ? LIVE_UPDATE_ENTRY : 0));
      }
    } else {
      const nextSideMeta = hadSyncedBefore ? [
        sup.router?.status || "",
        sup.router?.turn_kind || "",
        sup.queued || 0,
        sup.timers_count ?? "",
        sup.follow?.next || "",
        sup.last_read_entry_id || "",
        (sup.pending || []).length,
        sup.pending?.[0]?.id || "",
        sup.pending?.[sup.pending.length - 1]?.id || "",
        sup.integrations_summary?.error || 0,
        sup.plugins_summary?.error || 0,
        sup.peers_summary?.pending_incoming || 0,
        sup.peers_summary?.active || 0,
      ].join("|") : "";
      const nextPendBarMeta = hadSyncedBefore ? [
        sup.paused ? 1 : 0,
        sup.router?.alive ? 1 : 0,
        sup.router?.status || "",
        sup.router?.fallback_active ? 1 : 0,
        sup.router?.pending_switch?.kind || "",
        sup.router?.pending_switch?.model || "",
        sup.router?.error?.code || "",
        sup.peers_summary?.pending_incoming || 0,
      ].join("|") : "";
      const sideUnchanged = hadSyncedBefore && !appliedLiveState && workersUnchanged && endedIdxUnchanged
        && topicsUnchanged && threadsUnchanged && entriesUnchanged && nextSideMeta === prevSideMeta;
      const pendBarUnchanged = hadSyncedBefore && !appliedLiveState && nextPendBarMeta === prevPendBarMeta;
      const mask = (sideUnchanged ? 0 : LIVE_SIDE)
        | (pendBarUnchanged ? 0 : LIVE_PENDING_BARS)
        | (appliedLiveState ? LIVE_UPDATE_ENTRY : 0)
        | (view === "collie" ? LIVE_SUPER : 0)
        | (view === "pane" ? LIVE_HEAD : 0);
      if (mask) scheduleLiveUpdates(mask);
    }
    return true;
  }
  function applyLiveSuper(rawSup, opts = {}) {
    return receiveSuperSnapshot(rawSup, opts);
  }
  async function silentRevalidateOnResume(reason = "visible") {
    if (document.hidden || isLoginVisible()) return;
    pendingSseResync = false;
    if (offlineBootPending) {
      offlineBootPending = false;
      boot();
      return;
    }
    if (!booted || cachePreAuth) return;
    const now = Date.now();
    if (resumeRevalidateInFlight) return resumeRevalidateInFlight;
    if (reason === "visible" && now - lastResumeRevalidateAt < 1000) return;
    lastResumeRevalidateAt = now;
    resumeRevalidateInFlight = (async () => {
      try {
        if (hydratedFromCache && !liveSuperSynced) {
          apiEtags.delete("super");
          apiEtags.delete("state");
        }
        const [supRes, stRes] = await Promise.allSettled([
          api("/api/super", { etagKey: "super" }),
          api("/api/state", { etagKey: "state" }),
        ]);
        if (isLoginVisible()) return;
        if ((supRes.status === "rejected" && supRes.reason?.gatewayAuth === true)
          || (stRes.status === "rejected" && stRes.reason?.gatewayAuth === true)) {
          if (tryAutoReloadOnGatewayAuth()) return;
        }
        const rawState = stRes.status === "fulfilled" ? stRes.value : null;
        const nextState = rawState && !rawState._notModified ? rawState : null;
        const rawSup = supRes.status === "fulfilled" ? supRes.value : null;
        let supUpToDate = !!(rawSup && rawSup._notModified);
        if (rawSup && !rawSup._notModified) {
          const wasCached = hydratedFromCache && !liveSuperSynced;
          if (receiveSuperSnapshot(rawSup, { fromCacheReconcile: wasCached, allowNotify: false, liveState: nextState })) {
            return;
          }
          supUpToDate = true;
        }
        if (supUpToDate && pendingResumeAnchor) {
          pendingResumeAnchor = false;
          if (view === "collie" && !document.hidden && !isMainChatObscuredForRead(true) && isUserRecentlyActive()) {
            maybeScheduleReadAtBottom({ deferCursor: true, allowVisibleTail: true });
          }
        }
        if (nextState) {
          receiveStateSnapshot(nextState, { render: true, cacheWrite: true });
        }
      } catch {
        // Keep existing DOM visible on catch-up error.
      } finally {
        resumeRevalidateInFlight = null;
      }
    })();
    return resumeRevalidateInFlight;
  }
  var lastSSEActivityAt = 0, lastFocusProbeAt = 0, sseWatchdogTimer = 0, sseEverOpened = false;
  const SSE_ZOMBIE_MS = 35000;
  const SSE_FOCUS_THROTTLE_MS = 3000;
  function ensureSSEWatchdog() {
    if (sseWatchdogTimer) return;
    sseWatchdogTimer = setInterval(() => {
      if (document.hidden || !booted || cachePreAuth || isLoginVisible()) return;
      if (!liveEv || liveEv.readyState === esClosedState() || (lastSSEActivityAt > 0 && Date.now() - lastSSEActivityAt > SSE_ZOMBIE_MS)) {
        resumeStream("watchdog");
      }
    }, 15000);
  }
  function buildMainEventsUrl() {
    const sseParams = new URLSearchParams();
    if (liveSuperSynced) {
      const supEtag = apiEtags.get("super");
      if (supEtag) sseParams.set("super_etag", supEtag);
    }
    const stEtag = apiEtags.get("state");
    if (stEtag && localState?.ok) sseParams.set("state_etag", stEtag);
    const sseQS = sseParams.toString();
    return sseQS ? `/api/events?${sseQS}` : "/api/events";
  }
  function expandMainSSESnapshot(evType, raw, lid) {
    if (evType !== "super" || typeof raw !== "string") return raw;
    try {
      const obj = JSON.parse(raw);
      if (!obj || typeof obj !== "object") return "";
      if ((obj.chat_revision || 0) !== (sup.chat_revision || 0)) return "";
      if (lid && apiEtags.get("super") && apiEtags.get("super") !== lid) return "";
      if (obj.pinned_unchanged) {
        if (!Array.isArray(sup.pinned)) return "";
        obj.pinned = sup.pinned;
      }
      if (obj.workers_unchanged || obj.workers_patch) {
        if (!Array.isArray(sup.workers)) return "";
        obj.workers = sup.workers;
      }
      if (obj.entries_unchanged) {
        if (!Array.isArray(sup.entries)) return "";
        if (cacheDeferredOlder.length) {
          obj.entries = [...cacheDeferredOlder, ...sup.entries];
          obj.earlier = !!cacheDeferredHasMore;
        } else {
          obj.entries = sup.entries;
        }
      }
      if (obj.topics_unchanged || obj.topics_patch) {
        if (!Array.isArray(sup.topics)) return "";
        obj.topics = sup.topics;
      }
      if (obj.threads_unchanged) {
        if (!Array.isArray(sup.threads)) return "";
        obj.threads = sup.threads;
      }
      if (obj.ended_worker_index_unchanged) {
        if (!Array.isArray(sup.ended_worker_index)) return "";
        obj.ended_worker_index = sup.ended_worker_index;
      }
      delete obj.pinned_unchanged;
      delete obj.workers_unchanged;
      delete obj.workers_patch;
      delete obj.entries_unchanged;
      delete obj.topics_unchanged;
      delete obj.topics_patch;
      delete obj.threads_unchanged;
      delete obj.ended_worker_index_unchanged;
      return JSON.stringify(obj);
    } catch {
      return "";
    }
  }
  function connect(opts = null) {
    if (liveEvRetryTimer) { clearTimeout(liveEvRetryTimer); liveEvRetryTimer = 0; }
    // When already attached to a live shared channel, avoid tearing down the
    // channel or bouncing Web Locks leadership on routine resume/reconnect.
    if (liveEv && liveEv._isShared && !liveEv.isClosed && !opts?.recreate) {
      if (opts?.force || liveEv.isLeader) liveEv.forceReconnect(true);
      else liveEv.probeLeader();
      ensureSSEWatchdog();
      return;
    }
    if (liveEv) {
      try { liveEv.close(); } catch {}
      liveEv = null;
    }
    const sseConnId = openSnapshotSseConnection();
    const ev = createSharedEventSource({
      channelKey: "main",
      eventTypes: ["ping", "super", "state", "quota"],
      buildUrl: buildMainEventsUrl,
      getEtags: () => ({
        super: liveSuperSynced ? (apiEtags.get("super") || "") : "",
        state: localState?.ok ? (apiEtags.get("state") || "") : "",
        quota: lastQuotaEtag,
      }),
      expandSnapshot: expandMainSSESnapshot,
      onNeedResync: (reason) => {
        if (isLoginVisible() || !booted || cachePreAuth) return;
        if (document.hidden) {
          pendingSseResync = true;
          return;
        }
        silentRevalidateOnResume(reason || "sse-sync");
      },
    });
    let lastSuperRaw = "", lastStateRaw = "", evHadError = false;
    const touchSSE = () => {
      if (liveEv === ev) {
        lastSSEActivityAt = Date.now();
        setSseStreamOffline(false);
      }
    };
    ev.addEventListener("ping", touchSSE);
    ev.addEventListener("super", (e) => {
      if (liveEv !== ev || sseConnId !== snapshotActiveSseConnId) return;
      touchSSE();
      const etag = e.lastEventId ? String(e.lastEventId) : "";
      if (e.data === lastSuperRaw && snapshotChannels.super.lastAppliedSource === "sse") {
        acknowledgeSameSseSnapshot("super", { sseConnId, etag });
        if (pendingResumeAnchor) pendingResumeAnchor = false;
        return;
      }
      let parsed;
      try { parsed = JSON.parse(e.data); } catch { return; }
      const prevSum = JSON.stringify(sup.integrations_summary || null);
      const prevPeerSum = JSON.stringify(sup.peers_summary || null);
      const prevPlugSum = JSON.stringify(sup.plugins_summary || null);
      const prevInboxKey = `${sup.queued}:${(sup.entries || []).length}:${sup.entries?.[sup.entries.length - 1]?.id || ""}`;
      const prevTimersKey = `${sup.timers_count ?? ""}:${sup.follow?.next || ""}`;
      const wasCached = hydratedFromCache && !liveSuperSynced;
      if (!receiveSuperSnapshot(parsed, { source: "sse", sseConnId, etag, fromCacheReconcile: wasCached, allowNotify: !wasCached })) {
        return;
      }
      lastSuperRaw = e.data;
      const nextPeerSum = JSON.stringify(sup.peers_summary || null);
      const nextPlugSum = JSON.stringify(sup.plugins_summary || null);
      if (intModal?.open && intModalKind === "peers" && intModalDraft && nextPeerSum !== prevPeerSum) {
        refreshPeerModalData();
      }
      if (view === "auto" && autoTab === "integrations") {
        const nextSum = JSON.stringify(sup.integrations_summary || null);
        if (nextSum !== prevSum || nextPeerSum !== prevPeerSum) {
          if (!$("#int-modal")?.open) loadAuto();
          else if (intModalKind === "feishu" && intModalDraft && nextSum !== prevSum) refreshFeishuModalHealth();
        } else if (nextPlugSum !== prevPlugSum && !$("#int-modal")?.open) {
          if (intPayload) fetchAutoPlugins();
          else loadAuto();
        }
      } else if (nextPlugSum !== prevPlugSum) {
        syncPluginsOnSummaryChange();
      }
      if (view === "auto" && autoTab === "inbox") {
        const nextInboxKey = `${sup.queued}:${(sup.entries || []).length}:${sup.entries?.[sup.entries.length - 1]?.id || ""}`;
        if (nextInboxKey !== prevInboxKey) loadAuto();
      }
      if (view === "auto" && autoTab === "timers") {
        const nextTimersKey = `${sup.timers_count ?? ""}:${sup.follow?.next || ""}`;
        const autoBody = $("#auto-body");
        if (nextTimersKey !== prevTimersKey && !$("#timer-modal")?.open && !(pickOpen && autoBody?.contains?.(pickOpen))) {
          loadAuto();
        }
      }
    });
    ev.addEventListener("state", (e) => {
      if (liveEv !== ev || sseConnId !== snapshotActiveSseConnId) return;
      touchSSE();
      const etag = e.lastEventId ? String(e.lastEventId) : "";
      if (e.data === lastStateRaw && snapshotChannels.state.lastAppliedSource === "sse") {
        acknowledgeSameSseSnapshot("state", { sseConnId, etag });
        return;
      }
      let parsed;
      try { parsed = JSON.parse(e.data); } catch { return; }
      if (!receiveStateSnapshot(parsed, { source: "sse", sseConnId, etag, notify: true, render: true, cacheWrite: true })) {
        return;
      }
      lastStateRaw = e.data;
    });
    ev.addEventListener("quota", (e) => {
      if (liveEv !== ev || sseConnId !== snapshotActiveSseConnId) return;
      touchSSE();
      let parsed;
      try { parsed = JSON.parse(e.data); } catch { return; }
      lastQuotaEtag = sseDataTag(e.data);
      try {
        if (typeof handleQuotaSSEEvent === "function") handleQuotaSSEEvent(parsed);
        else window.__collieQuota?.onEvent?.(parsed);
      } catch {}
    });
    ev.onopen = () => {
      if (liveEv !== ev) return;
      const wasReconnect = evHadError || sseEverOpened;
      evHadError = false;
      sseEverOpened = true;
      liveEvRetryAttempt = 0;
      lastSSEActivityAt = Date.now();
      clearTimeout(liveEvOfflineTimer);
      liveEvOfflineTimer = 0;
      setConnDotState(true);
      setSseStreamOffline(false);
      if (typeof retryBrokenThumbs === "function") retryBrokenThumbs("sse-open");
      if (!window.__collieDemo) {
        const activeUpd = typeof hubUpdatePhase === "function" && (hubUpdatePhase() === "queued" || hubUpdatePhase() === "restarting");
        void checkUpdates(wasReconnect || activeUpd ? undefined : { minAgeMs: 5000 });
      }
    };
    ev.onerror = async () => {
      if (liveEv !== ev) return;
      evHadError = true;
      if (!liveEvOfflineTimer) {
        liveEvOfflineTimer = setTimeout(() => {
          liveEvOfflineTimer = 0;
          if (!isLoginVisible() && liveEv?.readyState !== esOpenState()) {
            setConnDotState(false);
            setSseStreamOffline(true);
          }
        }, 2000);
      }
      // Arm resume anchor even during CONNECTING auto-reconnect so unread arriving
      // across a brief hub restart/hot-swap re-anchors instead of sticking to bottom.
      if (!document.hidden) armResumeAnchor();
      // Only Leader (or direct mode) probes /api/session on transient CONNECTING blips;
      // Followers still check session if the stream transitions permanently to CLOSED.
      if (!ev.isSharedFollower || ev.readyState === esClosedState()) {
        try {
          await api("/api/session", { timeout: 1500 });
        } catch (err) {
          if (err?.gatewayAuth === true && tryAutoReloadOnGatewayAuth()) return;
        }
      }
      if (isLoginVisible() || liveEv !== ev) return;
      // Reconnect permanently closed EventSource with backoff. Visible Followers
      // schedule a slightly staggered non-force nudge so a hidden Leader recovers
      // cleanly without bypassing backoff or causing a reconnect storm.
      if (ev.readyState === esClosedState() && liveEv === ev && !liveEvRetryTimer) {
        const phase = hubUpdatePhase();
        const base = phase === "restarting" || phase === "queued" ? 500 : 2000;
        const delay = Math.min(15000, base * Math.pow(2, Math.min(liveEvRetryAttempt, 3))) + (ev.isSharedFollower ? 300 : 0);
        liveEvRetryAttempt++;
        liveEvRetryTimer = setTimeout(() => {
          liveEvRetryTimer = 0;
          if (liveEv === ev && !isLoginVisible() && !document.hidden) {
            armResumeAnchor();
            if (ev._isShared) ev.forceReconnect(ev.isLeader);
            else connect();
          }
        }, delay);
      }
    };
    liveEv = ev;
    lastSSEActivityAt = Date.now();
    ensureSSEWatchdog();
    if (document.hidden) scheduleBgAuxStreamRelease();
  }
  addEventListener("pagehide", teardownLiveStreams);
  document.addEventListener("visibilitychange", () => {
    syncAnimPowerState();
    const wdTh = $("#wd-thread");
    const mainTh = $("#thread");
    if (document.hidden) {
      cancelLoginSelfHeal();
      stopTlLiveTicker(wdTh);
      stopTlLiveTicker(mainTh);
      stopSuperWorkingRotate();
      stopRouterHealthTick();
      stopPhrasePreview();
      lastHiddenAt = Date.now();
      scheduleBgAuxStreamRelease();
      flushSnapCacheWrite();
      return;
    }
    cancelBgAuxStreamRelease();
    if (wdTh?._hasRunningStep && !$("#worker-drawer")?.hidden) syncTlLiveTicker(wdTh);
    if (mainTh?._hasRunningStep && view === "pane") syncTlLiveTicker(mainTh);
    if (superWorkingTurnActive && view === "collie") scheduleSuperWorkingRotate();
    resumeRouterHealthTickIfActive();
    syncPhrasePreviewForVisibility();
    if (isLoginVisible()) {
      trySelfHealFromLogin();
      return;
    }
    if (!$("#login")?.hidden) return;
    const hiddenMs = lastHiddenAt ? (Date.now() - lastHiddenAt) : 0;
    lastHiddenAt = 0;
    if (offlineBootPending) {
      cancelBootRetry();
      silentRevalidateOnResume("offline-retry");
      return;
    }
    if (!booted || cachePreAuth) return;
    if (sessionRecoverTimer) {
      cancelSessionAutoRecover();
      scheduleSessionAutoRecover();
    }
    const now = Date.now();
    const evHealthy = isMainSSEHealthy(now);
    const sharedFollowerHealthy = !!(liveEv?.isSharedFollower && evHealthy);
    const needReconnect = !evHealthy || (hiddenMs >= RESUME_SSE_RECYCLE_MS && !sharedFollowerHealthy);
    const needRevalidate = needReconnect || pendingSseResync || (hydratedFromCache && !liveSuperSynced);
    if (needRevalidate) armResumeAnchor();
    if (needReconnect) {
      connect();
    } else if (sharedFollowerHealthy && hiddenMs >= 3000) {
      liveEv.probeLeader();
    }
    reconnectActiveAuxStreams(needReconnect);
    if (needRevalidate) {
      silentRevalidateOnResume("visible");
    }
    if (!isHubDisconnected() && typeof retryBrokenThumbs === "function") {
      retryBrokenThumbs("visible");
    }
    if (hiddenMs >= 12000) {
      loadExternal({ minIntervalMs: 12000 });
      loadHistory({ minIntervalMs: 12000 });
    }
  });
  const bindResumeEv = (name, guard) => addEventListener(name, (ev) => {
    if (guard && !guard(ev)) return;
    if (isLoginVisible()) { trySelfHealFromLogin(); return; }
    if (!$("#login")?.hidden) return;
    if (offlineBootPending) { cancelBootRetry(); boot(); return; }
    if (booted && !cachePreAuth) resumeStream(name, { force: true });
  });
  bindResumeEv("pageshow", (ev) => !!ev?.persisted);
  bindResumeEv("online");
  addEventListener("focus", () => {
    if (document.hidden) return;
    const now = Date.now();
    if (isLoginVisible()) {
      if (now - lastLoginFocusHealAt < SSE_FOCUS_THROTTLE_MS) return;
      lastLoginFocusHealAt = now;
      trySelfHealFromLogin();
      return;
    }
    if (!$("#login")?.hidden) return;
    if (offlineBootPending) {
      if (now - lastFocusProbeAt < SSE_FOCUS_THROTTLE_MS) return;
      lastFocusProbeAt = now;
      cancelBootRetry();
      boot();
      return;
    }
    if (!booted || cachePreAuth) return;
    if (now - lastFocusProbeAt < SSE_FOCUS_THROTTLE_MS) return;
    lastFocusProbeAt = now;
    if (!isMainSSEHealthy(now)) resumeStream("focus");
  });
  const inPlaceAnimSeen = new Set();
  const justSentInPlace = new Set();
  const justSentInPlaceTimers = new Map();
  const justSentInPlaceAliases = new Map();
  const pendingSayTimers = new Map();
  function clearPendingSayTimer(localId) {
    if (!localId) return;
    const tid = pendingSayTimers.get(localId);
    if (tid) {
      clearTimeout(tid);
      pendingSayTimers.delete(localId);
    }
  }
  syncAnimPowerState();

  // Mark finished or errored pane seen across devices via server /api/seen.
  const seenAt = new Map();
  function markPaneSeen(paneId) {
    if (!paneId || document.hidden) return;
    const av = (state.agents || []).find((a) => a.pane_id === paneId);
    if (!av) return;
    const st = effectiveAgentStatus(av);
    if (st !== "done" && st !== "error") return;
    if (st === "error" && av.seen) return;
    if (st === "done") {
      if (av.status === "done") av.status = "idle";
      const supW = findWorkerForAgent(av);
      if (supW && supW.status === "done") supW.status = "idle";
    } else if (st === "error") {
      av.seen = true;
    }
    const now = Date.now();
    if (now - (seenAt.get(paneId) || 0) < 3000) return;
    seenAt.set(paneId, now);
    api("/api/seen", { body: { pane: paneId } }).catch(() => {});
  }
  function markSeen(v) {
    if (!v || !v.pane_id) return;
    markPaneSeen(v.pane_id);
  }
  document.addEventListener("visibilitychange", () => { if (view === "pane" && current) markPaneSeen(current); });

  // ───────────────────────────── browser notifications (Collie replies + agents)
  const entryIdNum = (id) => {
    if (!id) return 0;
    const s = String(id);
    if (s.charCodeAt(0) === 101 && s.length > 1) { // fast path for "e1234"
      const n = Number(s.slice(1));
      if (Number.isInteger(n) && n > 0) return n;
    }
    return parseInt(s.replace(/^[a-z]+/i, ""), 10) || 0;
  };
  function notifyEnvState() {
    if (window.isSecureContext === false) {
      return {
        supported: false, insecure: true, permission: "unsupported", active: false, warn: true,
        text: tx("notify.insecure", "当前为非 HTTPS 内网地址，浏览器禁止桌面通知；通过本机 127.0.0.1 或 HTTPS 打开即可生效"),
      };
    }
    if (!("Notification" in window)) {
      return {
        supported: false, insecure: false, permission: "unsupported", active: false, warn: true,
        text: tx("notify.unsupported", "当前浏览器不支持桌面通知（手机上通常需要先添加到主屏幕）"),
      };
    }
    const perm = Notification.permission || "default";
    if (perm === "denied") {
      return {
        supported: true, insecure: false, permission: "denied", active: false, warn: true,
        text: tx("notify.denied", "已被浏览器拦截，请在地址栏左侧站点设置中重新开启"),
      };
    }
    if (perm === "granted") {
      const active = !!prefs.notify();
      return {
        supported: true, insecure: false, permission: "granted", active, warn: false,
        text: active
          ? tx("notify.enabled", "已开启：页面在后台时，仅在需要你拍板、确认或出错时弹桌面通知")
          : tx("notify.disabled", "已关闭：开启后，页面在后台时仅在需要你拍板、确认或出错时弹桌面通知"),
      };
    }
    return {
      supported: true, insecure: false, permission: "default", active: false, warn: false,
      text: tx("notify.default", "开启后会请求浏览器授权；页面在后台时，仅在需要你拍板、确认或出错时弹桌面通知"),
    };
  }
  const canBrowserNotify = () => notifyEnvState().active;
  const pageInBackground = () => !!document.hidden || (typeof document.hasFocus === "function" && !document.hasFocus());
  function collieNotifySummary(text) {
    const cleaned = stripFencedBlocks(String(text || ""), " ")
      .replace(/\[image:[^\]]+\]/g, " ")
      .replace(/\[([^\]\n]+)\]\([^)\n]+\)/g, "$1");
    for (const raw of cleaned.split("\n")) {
      const line = raw.replace(/^\s*(?:[#>*•\-]+|\d+[.)])\s+/, "").replace(/\*\*|__|`/g, "").replace(/\s+/g, " ").trim();
      if (line) return line.length > 120 ? line.slice(0, 120) + "…" : line;
    }
    const fallback = plainLine(text);
    return fallback ? (fallback.length > 120 ? fallback.slice(0, 120) + "…" : fallback) : tx("notify.newReply", "Collie 有新回复");
  }
  const collieEntryNotifyTracker = createEntryNotifyTracker();
  function syncCollieNotifyWatermark(entries, allowNotify) {
    const canDeliver = pageInBackground() && canBrowserNotify();
    const hit = collieEntryNotifyTracker.collect(entries, {
      allowNotify: !!allowNotify,
      isHidden: isHiddenSuperEntry,
      idNum: entryIdNum,
      canDeliver,
    });
    if (!hit) return;
    const rawBody = hit.entry.role === "event" ? locEv(hit.entry.text) : hit.entry.text;
    try {
      const n = new Notification("Collie", {
        body: collieNotifySummary(rawBody),
        icon: COLLIE_ICON_SRC,
        tag: hit.meta.tag,
      });
      n.onclick = () => { try { focus(); } catch {} location.hash = "#/collie"; };
    } catch {}
  }
  function sendTestNotification() {
    const env = notifyEnvState();
    if (!env.active) {
      toast(env.text, "attn");
      return false;
    }
    try {
      const n = new Notification("Collie", {
        body: tx("notify.testBody", "浏览器通知工作正常，需要你拍板、确认或出错时会这样提醒你。"),
        icon: COLLIE_ICON_SRC,
        tag: "collie-test",
      });
      n.onclick = () => { try { focus(); } catch {} location.hash = "#/collie"; };
      toast(tx("notify.testSent", "已发送测试通知"));
      return true;
    } catch (err) {
      toast(tx("notify.testFail", "发送通知失败：{msg}", { msg: err?.message || tx("notify.testRejected", "浏览器拒绝了通知") }), "attn");
      return false;
    }
  }

  function notifyTransitions(next) {
    const wl = getWorkerLookup();
    const isManagedWorker = (a) => {
      if (!a) return false;
      if (a.name === ROUTER || isWorker(a.name)) return true;
      if (a.pane_id && (prevWorkerPanes.has(a.pane_id) || wl.byPane.has(a.pane_id))) return true;
      const byN = a.name ? wl.byName.get(a.name) : null;
      return !!(byN && (!byN.ended || !byN.pane_id || byN.pane_id === a.pane_id));
    };
    const nextWorkerPanes = new Set();
    const nextNotifyKind = new Map();
    const visibleAskPanes = new Set();
    const agents = Array.isArray(next?.agents) ? next.agents : [];
    for (const a of agents) {
      const managed = isManagedWorker(a);
      if (managed && a.pane_id) nextWorkerPanes.add(a.pane_id);
      const askVisible = isAgentAskVisible(a);
      if (askVisible && a.pane_id) {
        visibleAskPanes.add(a.pane_id);
      } else {
        dismissBlockedToast(a?.pane_id, a?.name);
        if (a?.pane_id && typeof clearSuperAskForPane === "function") clearSuperAskForPane(a.pane_id);
      }
      const res = classifyAgentTransition(a, {
        status: prevStatus.get(a.pane_id),
        askVisible: !!prevAskVisible.get(a.pane_id),
        notifiedKind: prevNotifyKind.get(a.pane_id) || "",
      }, { managed, isAskVisible: isAgentAskVisible });
      if (res.nextNotifiedKind) nextNotifyKind.set(a.pane_id, res.nextNotifiedKind);
      if (res.toastKind === "blocked") {
        const toastOpts = {
          key: "blocked:" + (a.pane_id || a.name || ""),
          tag: "blocked",
          paneId: a.pane_id || "",
          worker: a.name || "",
        };
        ping(tx("notify.agentBlocked", "{name} 需要你确认", { name: title(a) }), a, res.toastSeverity, res.browserNotify, toastOpts);
      } else if (res.toastKind === "error") {
        ping(tx("notify.agentError", "{name} 出错了", { name: title(a) }), a, res.toastSeverity, res.browserNotify);
      } else if (res.toastKind === "done") {
        ping(tx("notify.agentDone", "{name} 完成了", { name: title(a) }), a, res.toastSeverity, res.browserNotify);
      }
    }
    dismissToastsWhere((el) => el.dataset?.toastTag === "blocked" && !!el.dataset?.paneId && !visibleAskPanes.has(el.dataset.paneId));
    if (typeof pruneSuperAsks === "function") pruneSuperAsks(visibleAskPanes);
    prevStatus = new Map(agents.map((a) => [a.pane_id, a.status]));
    prevAskVisible = new Map(agents.map((a) => [a.pane_id, isAgentAskVisible(a)]));
    prevNotifyKind = nextNotifyKind;
    prevWorkerPanes = nextWorkerPanes;
  }

  function ping(msg, a, kind, browserNotify = null, toastOpts = null) {
    if (a.pane_id !== current || document.hidden) {
      toast(msg, kind, toastOpts);
      if (browserNotify && pageInBackground() && canBrowserNotify()) {
        try {
          const n = new Notification("Collie", { body: msg, icon: COLLIE_ICON_SRC, tag: browserNotify.tag || a.pane_id });
          n.onclick = () => {
            try { focus(); } catch {}
            location.hash = (isCollieOwned(a) && a.name !== ROUTER)
              ? "#/w/" + encodeURIComponent(a.name)
              : "#/p/" + encodeURIComponent(a.pane_id);
          };
        } catch {}
      }
    }
  }

  // Tell the hub a page of Collie is in front of you: it holds back
  // notifications while you can see them here. Throttled across rapid focus/
  // visibilitychange bursts (server holds seenAt for 75s; 30s interval still refreshes).
  const SEEN_THROTTLE_MS = 20000;
  let lastSeenSentAt = 0;
  const seen = () => {
    if (document.hidden || !document.hasFocus() || isLoginVisible() || !booted || cachePreAuth) return;
    const now = Date.now();
    if (lastSeenSentAt > 0 && (now - lastSeenSentAt) < SEEN_THROTTLE_MS) return;
    lastSeenSentAt = now;
    api("/api/super/seen", { body: { url: location.origin } }).catch(() => {});
  };
  setInterval(seen, 30e3);
  document.addEventListener("visibilitychange", seen);
  addEventListener("focus", seen);

  // Optimistic pin toggles before the hub's next stream frame lands: id -> { pinned, item }.
  const pinnedLocal = new Map();
  // Optimistic topic pin toggles + localStorage fallback for transition before/after server pinned_topics support.
  const PINNED_TOPICS_MIGRATED_KEY = "collie_pinned_topics_migrated_v1";
  const pinnedTopicsLocal = new Map(); // canonicalKey -> { canonKey, pinned, seq, inflight, keys, rootId, topic }
  const _topicPinSettledSeq = new Map(); // canonicalKey -> last settled opSeq
  var _topicPinSeq = 0;
  var _topicPinAppliedSeq = 0;
  var _pinnedTopicsMigrating = false;
  var _pinnedTopicsMigrationPromise = null;
  var serverHasPinnedTopics = false;
  var _pinnedTopicsFallback = null;
  var _pinnedTopicsCommittedFallback = null;
  function hasExplicitPinnedTopics(raw) {
    return !!(raw && typeof raw === "object" && Object.prototype.hasOwnProperty.call(raw, "pinned_topics") && Array.isArray(raw.pinned_topics));
  }
  function isPinnedTopicsMigrated() {
    try { return localStorage.getItem(PINNED_TOPICS_MIGRATED_KEY) === "1"; } catch { return false; }
  }
  function markPinnedTopicsMigrated() {
    try { localStorage.setItem(PINNED_TOPICS_MIGRATED_KEY, "1"); } catch {}
  }
  function normalizePinnedTopicKey(raw) {
    if (typeof raw !== "string") return "";
    return raw.trim().toLowerCase();
  }
  function normalizePinnedTopicToken(raw) {
    if (typeof raw !== "string") return "";
    return raw.replace(/[\r\n\t]+/g, " ").replace(/[\u0000-\u001F\u007F-\u009F]/g, "").replace(/\s+/g, " ").trim().toLowerCase();
  }
  function stripPinnedTopicDisplayString(raw) {
    let s = typeof raw === "string" ? raw.trim() : "";
    while (s) {
      const low = s.toLowerCase();
      if (low.startsWith("topic:")) { s = s.slice(6).trim(); continue; }
      if (low.startsWith("t:")) { s = s.slice(2).trim(); continue; }
      if (low.startsWith("r:") || low.startsWith("root:") || low.startsWith("task:") || low.startsWith("worker:")) return "";
      return s;
    }
    return "";
  }
  function extractPinnedTopicDisplay(entry) {
    if (typeof entry === "string") return stripPinnedTopicDisplayString(entry);
    if (entry && typeof entry === "object") {
      const t = stripPinnedTopicDisplayString(String(entry.topic || ""));
      if (t) return t;
      const k = String(entry.key || entry.id || "").trim();
      const rid = String(entry.root_id || entry.rootId || "").trim();
      if (k) {
        const disp = stripPinnedTopicDisplayString(k);
        if (disp && (!rid || disp.toLowerCase() !== rid.toLowerCase())) return disp;
      }
    }
    return "";
  }
  function extractPinnedTopicKeys(entry) {
    const keys = [];
    const pushKey = (k) => { if (k && !keys.includes(k)) keys.push(k); };
    const add = (val) => {
      if (typeof val !== "string") return;
      const s = val.trim();
      if (!s) return;
      const low = s.toLowerCase();
      if (low.startsWith("topic:") || low.startsWith("t:")) {
        const sub = stripPinnedTopicDisplayString(s);
        if (!sub) return;
        pushKey(sub.toLowerCase());
        pushKey(normalizePinnedTopicToken(sub));
        pushKey(low);
        pushKey(normalizePinnedTopicToken(s));
        return;
      }
      if (low.startsWith("root:") || low.startsWith("r:")) {
        const sub = (low.startsWith("root:") ? low.slice(5) : low.slice(2)).trim();
        if (!sub) return;
        pushKey(low);
        pushKey(sub);
        return;
      }
      pushKey(low);
      pushKey(normalizePinnedTopicToken(s));
    };
    if (typeof entry === "string") {
      add(entry);
    } else if (entry && typeof entry === "object") {
      for (const f of [entry.topic, entry.topic_key, entry.topicKey, entry.key, entry.id, entry.root_id, entry.rootId]) add(f);
    }
    return keys;
  }
  function normalizePinnedFallbackRecord(item) {
    const ks = extractPinnedTopicKeys(item);
    if (!ks.length) return null;
    const dispTopic = extractPinnedTopicDisplay(item);
    const primary = normalizePinnedTopicKey(dispTopic) || ks[0];
    const rootId = (item && typeof item === "object") ? String(item.root_id || item.rootId || "").trim() : "";
    return { key: primary, root_id: rootId, topic: dispTopic };
  }
  function dedupPinnedFallbackList(rawList) {
    const out = [];
    const seen = new Set();
    if (!Array.isArray(rawList)) return out;
    for (const item of rawList) {
      const rec = normalizePinnedFallbackRecord(item);
      if (!rec) continue;
      const ks = extractPinnedTopicKeys(rec);
      if (!ks.length || ks.some((k) => seen.has(k))) continue;
      for (const k of ks) seen.add(k);
      out.push(rec);
    }
    return out;
  }
  function loadPinnedTopicsFallback() {
    if (_pinnedTopicsFallback) return _pinnedTopicsFallback;
    const out = dedupPinnedFallbackList(store.get("pinnedTopics", []));
    _pinnedTopicsFallback = out;
    if (!_pinnedTopicsCommittedFallback) _pinnedTopicsCommittedFallback = out.map((x) => ({ ...x }));
    return out;
  }
  function loadCommittedPinnedTopicsFallback() {
    if (!_pinnedTopicsCommittedFallback) loadPinnedTopicsFallback();
    return _pinnedTopicsCommittedFallback || [];
  }
  function savePinnedTopicsFallback(list) {
    _pinnedTopicsFallback = dedupPinnedFallbackList(list).slice(0, 120);
    store.set("pinnedTopics", _pinnedTopicsFallback);
  }
  function computeEffectivePinnedTopicsRecords(serverListOverride = undefined) {
    const srvList = serverListOverride !== undefined ? serverListOverride : sup?.pinned_topics;
    const base = (serverHasPinnedTopics && Array.isArray(srvList))
      ? dedupPinnedFallbackList(srvList)
      : loadCommittedPinnedTopicsFallback().map((x) => ({ ...x }));
    const filtered = base.filter((item) => {
      const ks = extractPinnedTopicKeys(item);
      for (const loc of pinnedTopicsLocal.values()) {
        if (ks.some((k) => loc.keys.includes(k))) return false;
      }
      return true;
    });
    const pendingPins = [...pinnedTopicsLocal.values()]
      .filter((loc) => loc && loc.pinned)
      .sort((a, b) => (b.seq || 0) - (a.seq || 0));
    const out = [];
    const seen = new Set();
    for (const loc of pendingPins) {
      const rec = { key: loc.canonKey || loc.keys?.[0] || "", root_id: loc.rootId || "", topic: loc.topic || "" };
      const ks = extractPinnedTopicKeys(rec);
      if (!ks.length || ks.some((k) => seen.has(k))) continue;
      for (const k of ks) seen.add(k);
      out.push(rec);
    }
    for (const item of filtered) {
      const ks = extractPinnedTopicKeys(item);
      if (!ks.length || ks.some((k) => seen.has(k))) continue;
      for (const k of ks) seen.add(k);
      out.push(item);
    }
    return out;
  }
  function syncPinnedTopicsFallbackFromState(serverListOverride = undefined) {
    savePinnedTopicsFallback(computeEffectivePinnedTopicsRecords(serverListOverride));
  }
  function applySingleTopicPinToServerList(cands, displayTopic, pinned) {
    const cur = Array.isArray(sup.pinned_topics) ? sup.pinned_topics : [];
    const candSet = new Set(cands);
    const next = [];
    const seen = new Set();
    for (const item of cur) {
      const ks = extractPinnedTopicKeys(item);
      if (ks.some((k) => candSet.has(k))) continue;
      if (!ks.length || ks.some((k) => seen.has(k))) continue;
      for (const k of ks) seen.add(k);
      next.push(item);
    }
    if (pinned && displayTopic) next.unshift(displayTopic);
    sup.pinned_topics = next;
  }
  function applySingleTopicPinToCommittedFallback(cands, rec, pinned) {
    const cur = loadCommittedPinnedTopicsFallback();
    const candSet = new Set(cands);
    const next = cur.filter((item) => !extractPinnedTopicKeys(item).some((k) => candSet.has(k)));
    if (pinned && rec) next.unshift(rec);
    _pinnedTopicsCommittedFallback = dedupPinnedFallbackList(next).slice(0, 120);
  }
  function resolveLegacyMigratableTopics(legacyList, supPayload = null) {
    const out = [];
    const seen = new Set();
    const topicByRoot = new Map();
    if (supPayload && typeof supPayload === "object") {
      for (const st of Array.isArray(supPayload.topics) ? supPayload.topics : []) {
        const rid = String(st?.root_id || "").trim().toLowerCase();
        const tp = cleanTopicText(st?.topic);
        if (rid && tp && !topicByRoot.has(rid)) topicByRoot.set(rid, tp);
      }
      for (const e of Array.isArray(supPayload.entries) ? supPayload.entries : []) {
        const eid = String(e?.id || "").trim().toLowerCase();
        const tp = cleanTopicText(e?.topic);
        if (eid && tp && !topicByRoot.has(eid)) topicByRoot.set(eid, tp);
      }
    }
    for (const item of Array.isArray(legacyList) ? legacyList : []) {
      let tp = cleanTopicText(extractPinnedTopicDisplay(item));
      const rid = (item && typeof item === "object") ? String(item.root_id || item.rootId || "").trim() : "";
      if (!tp && rid) tp = topicByRoot.get(rid.toLowerCase()) || "";
      if (!tp && item && typeof item === "object" && item.key) tp = topicByRoot.get(String(item.key).trim().toLowerCase()) || "";
      if (!tp) continue;
      const norm = normalizePinnedTopicKey(tp);
      if (!norm || seen.has(norm)) continue;
      seen.add(norm);
      out.push({ key: norm, root_id: rid, topic: tp });
    }
    return out;
  }
  function migrateLegacyPinnedTopics(items) {
    if (_pinnedTopicsMigrating || !Array.isArray(items) || !items.length) return _pinnedTopicsMigrationPromise;
    _pinnedTopicsMigrating = true;
    const seqAtStart = _topicPinSeq;
    const p = (async () => {
      let anySucceeded = false;
      let anyUnsupported = false;
      let latestServerList = null;
      try {
        for (const item of items) {
          const tp = cleanTopicText(item?.topic);
          if (!tp) continue;
          const canonKey = normalizePinnedTopicKey(tp);
          try {
            const res = await api("/api/super/topics/pin", {
              body: { key: canonKey, root_id: item.root_id || "", topic: tp, pinned: true },
            });
            anySucceeded = true;
            if (res && Array.isArray(res.pinned_topics)) {
              latestServerList = res.pinned_topics.slice();
            }
          } catch (err) {
            if (err && (err.status === 404 || err.status === 405 || err.status === 501)) {
              anyUnsupported = true;
              break;
            }
          }
        }
        if (!anyUnsupported && anySucceeded) {
          serverHasPinnedTopics = true;
          markPinnedTopicsMigrated();
          if (latestServerList && _topicPinSeq === seqAtStart) {
            sup.pinned_topics = latestServerList;
          } else if (latestServerList) {
            const merged = Array.isArray(sup.pinned_topics) ? sup.pinned_topics.slice() : [];
            const seen = serverPinnedTopicKeySet(merged);
            for (const entry of latestServerList) {
              const ks = extractPinnedTopicKeys(entry);
              if (!ks.length || ks.some((k) => seen.has(k))) continue;
              if (ks.some((k) => _topicPinSettledSeq.has(k) || pinnedTopicsLocal.has(k))) continue;
              for (const k of ks) seen.add(k);
              merged.push(entry);
            }
            sup.pinned_topics = merged;
          } else {
            for (const item of items) {
              const tp = cleanTopicText(item?.topic);
              if (!tp) continue;
              const canonKey = normalizePinnedTopicKey(tp);
              if (_topicPinSettledSeq.has(canonKey) || pinnedTopicsLocal.has(canonKey)) continue;
              applySingleTopicPinToServerList(extractPinnedTopicKeys(item), tp, true);
            }
          }
          syncPinnedTopicsFallbackFromState();
          if (typeof invalidateCollieThreadsMenu === "function") invalidateCollieThreadsMenu();
          if (typeof renderCollieThreadsMenu === "function") renderCollieThreadsMenu();
        }
      } finally {
        _pinnedTopicsMigrating = false;
        _pinnedTopicsMigrationPromise = null;
      }
    })();
    _pinnedTopicsMigrationPromise = p;
    return p;
  }
  function reconcileNotebookPinnedTopics(rawList, opts = {}) {
    if (!Array.isArray(rawList) || _pinnedTopicsMigrating) return false;
    const prevFp = pinnedTopicsFingerprint();
    const finishReconcile = () => {
      const changed = pinnedTopicsFingerprint() !== prevFp;
      if (!changed) return false;
      if (typeof invalidateCollieThreadsMenu === "function") invalidateCollieThreadsMenu({ keepDomSig: true });
      if (!opts.skipRender && typeof renderCollieThreadsMenu === "function") renderCollieThreadsMenu();
      return true;
    };
    if (rawList.length > 0) {
      serverHasPinnedTopics = true;
      markPinnedTopicsMigrated();
      sup.pinned_topics = rawList.slice();
      syncPinnedTopicsFallbackFromState();
      return finishReconcile();
    }
    if (isPinnedTopicsMigrated()) {
      serverHasPinnedTopics = true;
      sup.pinned_topics = [];
      syncPinnedTopicsFallbackFromState();
      return finishReconcile();
    }
    const legacy = loadCommittedPinnedTopicsFallback();
    const toMigrate = resolveLegacyMigratableTopics(legacy, sup);
    if (toMigrate.length > 0) {
      migrateLegacyPinnedTopics(toMigrate);
      return true;
    }
    serverHasPinnedTopics = true;
    markPinnedTopicsMigrated();
    sup.pinned_topics = [];
    syncPinnedTopicsFallbackFromState();
    return finishReconcile();
  }
  function topicCandidatePinKeys(th) {
    const keys = [];
    const push = (v) => {
      if (typeof v !== "string") return;
      const low = v.trim().toLowerCase();
      if (low && !keys.includes(low)) keys.push(low);
    };
    const rawTopic = typeof th?.topic === "string" ? th.topic : "";
    const lowTopic = normalizePinnedTopicKey(rawTopic);
    const tokTopic = th?.topicKey || normalizePinnedTopicToken(rawTopic);
    if (lowTopic) { push(lowTopic); push("topic:" + lowTopic); push("t:" + lowTopic); }
    if (tokTopic) { push(tokTopic); push("topic:" + tokTopic); push("t:" + tokTopic); }
    const rid = typeof th?.rootId === "string" ? th.rootId.trim() : "";
    if (rid) { push(rid); push("root:" + rid); push("r:" + rid); }
    const pk = typeof th?._pinKey === "string" ? th._pinKey.trim() : "";
    if (pk) push(pk);
    return keys;
  }
  function topicPrimaryPinKey(th) {
    const rawTopic = typeof th?.topic === "string" ? th.topic : "";
    const lowTopic = normalizePinnedTopicKey(rawTopic);
    if (lowTopic) return lowTopic;
    const tk = th?.topicKey || normalizePinnedTopicToken(rawTopic);
    if (tk) return tk;
    const rid = typeof th?.rootId === "string" ? th.rootId.trim() : "";
    if (rid) return rid.toLowerCase();
    return typeof th?._pinKey === "string" ? th._pinKey.trim().toLowerCase() : "";
  }
  function serverPinnedTopicKeySet(list = sup?.pinned_topics) {
    const set = new Set();
    if (!Array.isArray(list)) return set;
    for (let i = 0; i < list.length; i++) {
      for (const k of extractPinnedTopicKeys(list[i])) set.add(k);
    }
    return set;
  }
  function isTopicRowPinned(th, srvTopic = null, srvPinSet = null) {
    const cands = topicCandidatePinKeys(th);
    if (!cands.length) return false;
    for (const loc of pinnedTopicsLocal.values()) {
      if (cands.some((k) => loc.keys.includes(k))) return !!loc.pinned;
    }
    if (serverHasPinnedTopics) {
      const set = srvPinSet || serverPinnedTopicKeySet();
      return cands.some((k) => set.has(k));
    }
    if (srvTopic && srvTopic.pinned === true) return true;
    const fb = loadPinnedTopicsFallback();
    for (let i = 0; i < fb.length; i++) {
      const ks = extractPinnedTopicKeys(fb[i]);
      if (cands.some((k) => ks.includes(k))) return true;
    }
    return false;
  }
  function pinnedTopicsFingerprint() {
    const srv = serverHasPinnedTopics && Array.isArray(sup?.pinned_topics)
      ? sup.pinned_topics.map((x) => extractPinnedTopicKeys(x).join(",")).join("|")
      : "";
    const loc = pinnedTopicsLocal.size
      ? [...pinnedTopicsLocal.entries()].map(([k, v]) => `${k}:${v.pinned ? 1 : 0}`).sort().join("|")
      : "";
    const fb = !serverHasPinnedTopics
      ? loadPinnedTopicsFallback().map((x) => extractPinnedTopicKeys(x).join(",")).join("|")
      : "";
    return `${serverHasPinnedTopics ? 1 : 0};${srv};${loc};${fb}`;
  }
  // Lightweight monochrome SVG claps (Medium-style rapid applause, zero-token, debounced sync).
  const MAX_CLAPS = 50;
  const CLAP_DEBOUNCE_MS = 350;
  const CLAP_LONG_PRESS_MS = 520;
  const CLAP_BURST_RESET_MS = 1200;
  const clapPending = new Map(); // id -> { display, pendingDelta, reset, timer, inflight, ackClaps, ackUntil }
  const clapBurst = new Map();   // id -> { count, timer, popAlt, rayAlt, floatAlt }
  const clampClaps = (n) => Math.max(0, Math.min(MAX_CLAPS, Math.floor(Number(n) || 0)));
  const clapTitle = (n) => {
    const c = clampClaps(n);
    if (c <= 0) return tx("clap.emptyTitle", "点赞（可连点）");
    if (c >= MAX_CLAPS) return tx("clap.fullTitle", "已赞满 {n} 次（右键或长按清零）", { n: c });
    return tx("clap.countTitle", "已赞 {n} 次（可继续连点，右键或长按清零）", { n: c });
  };
  const clapAriaLabel = (n) => {
    const c = clampClaps(n);
    if (c <= 0) return tx("clap.emptyAria", "给这条回复点赞");
    if (c >= MAX_CLAPS) return tx("clap.fullAria", "已赞满 {n} 次，右键或长按清零", { n: c });
    return tx("clap.countAria", "已点赞 {n} 次，再次点击可累加，右键或长按清零", { n: c });
  };
  function entryFeedbackReaction(entry) {
    const rs = entry?.reactions;
    if (!Array.isArray(rs)) return null;
    for (let i = 0; i < rs.length; i++) {
      const r = rs[i];
      if (!r || typeof r !== "object") continue;
      if ((r.by === "you" || !r.by) && (r.kind === "clap" || r.kind === "downvote")) return r;
    }
    return null;
  }
  function entryClaps(entry) {
    if (!entry || typeof entry !== "object") return 0;
    const fb = entryFeedbackReaction(entry);
    if (fb) return fb.kind === "clap" ? clampClaps(fb.count) : 0;
    return clampClaps(entry.claps);
  }
  function entryDownvoted(entry) {
    if (!entry || typeof entry !== "object") return false;
    const fb = entryFeedbackReaction(entry);
    if (fb) return fb.kind === "downvote";
    return !!entry.downvoted;
  }
  function serverClapsOf(id, entry = null) {
    if (entry && typeof entry === "object") return entryClaps(entry);
    if (!id) return 0;
    const hit = findChatEntryById(id);
    return entryClaps(hit);
  }
  function effectiveClaps(id, entry = null) {
    if (!id) return 0;
    const st = clapPending.get(id);
    if (st) return clampClaps(st.display);
    return serverClapsOf(id, entry);
  }
  function clapLocalFingerprint() {
    if (!clapPending.size) return "";
    const parts = [];
    for (const [id, st] of clapPending) parts.push(`${id}:${st.display}`);
    parts.sort();
    return parts.join(",");
  }
  function reconcileClapLocal(entries) {
    if (!clapPending.size) return;
    const byId = new Map();
    for (const e of entries || []) {
      if (e?.id) byId.set(e.id, entryClaps(e));
    }
    const now = Date.now();
    for (const [id, st] of clapPending) {
      if (st.inflight || st.pendingDelta !== 0 || st.reset || st.timer) continue;
      if (byId.has(id) && byId.get(id) === st.display) {
        clapPending.delete(id);
      } else if (st.ackUntil && now > st.ackUntil) {
        clapPending.delete(id);
      }
    }
  }
  function updateOlderEntryReactions(id, reactions) {
    if (!id || !Array.isArray(reactions)) return;
    patchHistoryEntryField(id, { reactions, claps: 0, downvoted: false });
  }
  function updateOlderEntryClaps(id, count) {
    const hit = findChatEntryById(id);
    const keep = Array.isArray(hit?.reactions)
      ? hit.reactions.filter((r) => !(r && (r.by === "you" || !r.by) && (r.kind === "clap" || r.kind === "downvote")))
      : [];
    const c = clampClaps(count);
    if (c > 0) keep.push({ kind: "clap", by: "you", count: c });
    updateOlderEntryReactions(id, keep);
  }
  // ─── Main chat micro-motion helpers (compositor-only, reduced-motion aware) ───
  const SUPER_ANIM_MAX_KEYS = 800;
  const superAnimatedKeys = new Set();
  const receiptAnimSeen = new Set();
  const justSettledDecisions = new Set();
  const justSettledTimers = new Map();
  let _supportsDisplayTransition;
  let _supportsSiblingIndex;
  function prefersReducedMotion() {
    return vpReducedMotion();
  }
  function supportsSiblingIndex() {
    if (_supportsSiblingIndex === undefined) {
      _supportsSiblingIndex = typeof CSS !== "undefined"
        && typeof CSS.supports === "function"
        && CSS.supports("animation-delay: calc(sibling-index() * 0.1s)");
    }
    return _supportsSiblingIndex;
  }
  function canTransitionDisplay() {
    if (_supportsDisplayTransition !== undefined) return _supportsDisplayTransition;
    if (typeof CSS === "undefined" || !CSS.supports?.("transition-behavior", "allow-discrete") || !document?.body) {
      return false;
    }
    if (typeof getComputedStyle !== "function") return false;
    const probe = document.createElement("div");
    if (!probe?.style || typeof document.body.appendChild !== "function") return false;
    probe.style.cssText = "transition: display 1s allow-discrete !important; display: block;";
    document.body.appendChild(probe);
    getComputedStyle(probe).display;
    probe.style.display = "none";
    _supportsDisplayTransition = getComputedStyle(probe).display === "block";
    probe.remove?.();
    return _supportsDisplayTransition;
  }
  function markSuperAnimatedKey(k) {
    if (!k) return;
    if (superAnimatedKeys.size >= SUPER_ANIM_MAX_KEYS) {
      let drop = 200;
      for (const old of superAnimatedKeys) {
        superAnimatedKeys.delete(old);
        if (--drop <= 0) break;
      }
    }
    superAnimatedKeys.add(k);
  }
  function markDecisionJustSettled(id) {
    if (!id) return;
    justSettledDecisions.add(id);
    const prevTimer = justSettledTimers.get(id);
    if (prevTimer) clearTimeout(prevTimer);
    const tid = setTimeout(() => {
      justSettledTimers.delete(id);
      justSettledDecisions.delete(id);
      if (typeof document?.querySelectorAll === "function") {
        const sel = `.reply-receipt[data-entry="${CSS.escape(id)}"]`;
        for (const el of document.querySelectorAll(sel)) {
          el.removeAttribute?.("data-just-settled");
          el.removeAttribute?.("data-paw-breathed");
        }
      }
    }, 440);
    justSettledTimers.set(id, tid);
  }
  // Bounded insertion-order eviction matching markSuperAnimatedKey.
  function markReceiptAnimSeen(k) {
    if (!k) return;
    if (receiptAnimSeen.size >= SUPER_ANIM_MAX_KEYS) {
      let drop = 200;
      for (const old of receiptAnimSeen) {
        receiptAnimSeen.delete(old);
        if (--drop <= 0) break;
      }
    }
    receiptAnimSeen.add(k);
  }
  function markInPlaceAnimSeen(k) {
    if (!k) return;
    if (inPlaceAnimSeen.size >= SUPER_ANIM_MAX_KEYS) {
      let drop = 200;
      for (const old of inPlaceAnimSeen) {
        inPlaceAnimSeen.delete(old);
        if (--drop <= 0) break;
      }
    }
    inPlaceAnimSeen.add(k);
  }
  function clearInPlaceJustSent(k) {
    if (!k) return;
    justSentInPlace.delete(k);
    inPlaceAnimSeen.delete(k);
    justSentInPlaceAliases.delete(k);
    const tid = justSentInPlaceTimers.get(k);
    if (tid) {
      clearTimeout(tid);
      justSentInPlaceTimers.delete(k);
    }
  }
  function promoteInPlaceJustSent(realId, localId) {
    if (!realId || !localId) return;
    if (inPlaceAnimSeen.has(localId)) markInPlaceAnimSeen(realId);
    if (justSentInPlace.has(localId)) {
      justSentInPlace.delete(localId);
      justSentInPlaceAliases.set(localId, realId);
    }
  }
  function markInPlaceJustSent(k) {
    if (!k) return;
    justSentInPlace.add(k);
    const prevTimer = justSentInPlaceTimers.get(k);
    if (prevTimer) clearTimeout(prevTimer);
    const tid = setTimeout(() => {
      justSentInPlaceTimers.delete(k);
      justSentInPlace.delete(k);
      const promoted = justSentInPlaceAliases.get(k) || "";
      justSentInPlaceAliases.delete(k);
      if (typeof document?.querySelectorAll === "function") {
        const targets = promoted ? [k, promoted] : [k];
        for (let i = 0; i < targets.length; i++) {
          const sel = `.inplace-receipt[data-focus-msg="${CSS.escape(targets[i])}"]`;
          for (const el of document.querySelectorAll(sel)) {
            el.removeAttribute?.("data-just-sent");
          }
        }
      }
    }, 260);
    justSentInPlaceTimers.set(k, tid);
  }
  function rollCounterSlot(el, nextText, animate = false) {
    if (!el) return;
    const prevText = el.textContent || "";
    if (!nextText) {
      if (el._rollTimer) { clearTimeout(el._rollTimer); el._rollTimer = 0; }
      el.removeAttribute?.("data-prev");
      el.classList?.remove("roll-a", "roll-b");
      if (el.textContent !== "") el.textContent = "";
      return;
    }
    const changed = !!(prevText && prevText !== nextText);
    if (!animate || !changed || prefersReducedMotion() || document.hidden
      || typeof el.replaceChildren !== "function" || typeof document?.createElement !== "function") {
      if (el._rollTimer) { clearTimeout(el._rollTimer); el._rollTimer = 0; }
      el.removeAttribute?.("data-prev");
      el.classList?.remove("roll-a", "roll-b");
      if (el.textContent !== nextText) el.textContent = nextText;
      return;
    }
    el.setAttribute?.("data-prev", prevText);
    const cur = document.createElement("span");
    cur.className = "num-cur";
    cur.textContent = nextText;
    el.replaceChildren(cur);
    el._rollAlt = !el._rollAlt;
    el.classList?.remove("roll-a", "roll-b");
    el.classList?.add(el._rollAlt ? "roll-a" : "roll-b");
    if (el._rollTimer) clearTimeout(el._rollTimer);
    el._rollTimer = setTimeout(() => {
      el._rollTimer = 0;
      el.removeAttribute?.("data-prev");
      el.classList?.remove("roll-a", "roll-b");
      if (el.textContent === nextText) el.textContent = nextText;
    }, 185);
  }
  function applyClapBtnState(btn, count, opts = null) {
    if (!btn) return;
    const c = clampClaps(count);
    btn.classList?.toggle?.("on", c > 0);
    if (btn.dataset) btn.dataset.claps = String(c);
    btn.setAttribute?.("title", clapTitle(c));
    btn.setAttribute?.("aria-label", clapAriaLabel(c));
    const numEl = btn.querySelector?.(".clap-n");
    if (numEl) rollCounterSlot(numEl, c > 0 ? String(c) : "", !!opts?.animate);
    const sayEl = btn.closest?.(".say");
    if (sayEl) sayEl.classList?.toggle?.("has-claps", c > 0);
    const tdEl = btn.closest?.(".td-node");
    if (tdEl) tdEl.classList?.toggle?.("has-claps", c > 0);
  }
  function applyClapDomInPlace(id, count, opts = null) {
    if (!id || typeof document?.querySelectorAll !== "function") return;
    const sel = `.clap-btn[data-clap="${CSS.escape(id)}"]`;
    for (const btn of document.querySelectorAll(sel)) {
      applyClapBtnState(btn, count, opts);
    }
  }
  function playClapFx(btn, burstCount, capped = false) {
    if (!btn || !btn.classList) return;
    const id = btn.dataset?.clap || "";
    const reduced = typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;
    let bSt = id ? clapBurst.get(id) : null;
    if (!bSt) {
      bSt = { count: burstCount, timer: 0, popAlt: false, rayAlt: false, floatAlt: false };
      if (id) clapBurst.set(id, bSt);
    }
    if (!reduced) {
      bSt.popAlt = !bSt.popAlt;
      btn.classList.remove("clap-pop-a", "clap-pop-b");
      btn.classList.add(bSt.popAlt ? "clap-pop-a" : "clap-pop-b");
      clearTimeout(btn._clapPopTimer);
      btn._clapPopTimer = setTimeout(() => {
        btn.classList.remove("clap-pop-a", "clap-pop-b");
      }, 300);
      const wrap = btn.querySelector?.(".clap-ico-wrap");
      if (wrap && typeof document?.createElement === "function") {
        const existing = wrap.querySelectorAll?.(".clap-burst");
        if (existing && existing.length >= 2) existing[0].remove?.();
        const burst = document.createElement("span");
        burst.className = "clap-burst";
        burst.setAttribute("aria-hidden", "true");
        bSt.rayAlt = !bSt.rayAlt;
        const baseDeg = bSt.rayAlt ? 15 : 0;
        let raysHtml = "";
        for (let i = 0; i < 6; i++) raysHtml += `<i style="--a:${baseDeg + i * 60}deg"></i>`;
        burst.innerHTML = raysHtml;
        wrap.appendChild(burst);
        setTimeout(() => { burst.remove?.(); }, 340);
      }
    }
    if (typeof document?.createElement === "function") {
      let fl = btn.querySelector?.(":scope > .clap-float") || btn.querySelector?.(".clap-float");
      if (!fl) {
        fl = document.createElement("span");
        fl.className = "clap-float";
        fl.setAttribute("aria-hidden", "true");
        btn.appendChild(fl);
      }
      fl.textContent = capped ? tx("clap.cap", "上限 {n}", { n: MAX_CLAPS }) : `+${burstCount}`;
      bSt.floatAlt = !bSt.floatAlt;
      fl.classList.remove("pop-a", "pop-b");
      fl.classList.add(bSt.floatAlt ? "pop-a" : "pop-b");
      clearTimeout(btn._clapFloatTimer);
      btn._clapFloatTimer = setTimeout(() => {
        fl.remove?.();
      }, reduced ? 700 : 800);
    }
  }
  async function flushClap(id, keepalive = false) {
    const st = clapPending.get(id);
    if (!st) return;
    if (st.timer) { clearTimeout(st.timer); st.timer = 0; }
    if (st.inflight && !keepalive) return;
    let payload = null;
    if (st.reset) {
      payload = { entry_id: id, kind: "clap", by: "you", remove: true };
      st.reset = false;
      st.pendingDelta = 0;
    } else if (st.pendingDelta !== 0) {
      payload = { entry_id: id, kind: "clap", by: "you", delta: st.pendingDelta };
      st.pendingDelta = 0;
    }
    if (!payload) return;
    if (keepalive && typeof fetch === "function") {
      try {
        fetch("/api/super/react", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          credentials: "same-origin",
          body: JSON.stringify(payload),
          keepalive: true,
        }).catch(() => {});
      } catch {}
      return;
    }
    st.inflight = true;
    try {
      const res = await api("/api/super/react", { body: payload });
      const srvClaps = entryClaps(res);
      if (Array.isArray(res?.reactions)) {
        updateOlderEntryReactions(id, res.reactions);
      } else {
        updateOlderEntryClaps(id, srvClaps);
        if (srvClaps > 0) updateOlderEntryDownvoted(id, false);
      }
      if (clapPending.get(id) === st) {
        if (!st.reset && st.pendingDelta === 0) {
          st.display = srvClaps;
          st.ackClaps = srvClaps;
          st.ackUntil = Date.now() + 2500;
          applyClapDomInPlace(id, srvClaps);
        } else if (!st.reset) {
          st.display = clampClaps(srvClaps + st.pendingDelta);
          applyClapDomInPlace(id, st.display);
        }
      }
    } catch (err) {
      if (clapPending.get(id) === st) {
        clapPending.delete(id);
        applyClapDomInPlace(id, serverClapsOf(id));
      }
      toast(err?.message || tx("clap.saveFailed", "点赞保存失败"), "attn");
    } finally {
      if (clapPending.get(id) === st) {
        st.inflight = false;
        if (st.reset || st.pendingDelta !== 0) {
          flushClap(id, false);
        }
      }
    }
  }
  function flushAllPendingClaps(keepalive = false) {
    for (const [id, st] of [...clapPending.entries()]) {
      if (st.reset || st.pendingDelta !== 0 || st.timer) {
        flushClap(id, keepalive);
      }
    }
  }
  function handleClapClick(id, btn) {
    if (!id) return;
    const cur = effectiveClaps(id);
    let bSt = clapBurst.get(id);
    if (!bSt) {
      bSt = { count: 0, timer: 0, popAlt: false, rayAlt: false, floatAlt: false };
      clapBurst.set(id, bSt);
    }
    clearTimeout(bSt.timer);
    bSt.timer = setTimeout(() => {
      const latest = clapBurst.get(id);
      if (latest === bSt) clapBurst.delete(id);
    }, CLAP_BURST_RESET_MS);
    if (cur >= MAX_CLAPS) {
      playClapFx(btn, bSt.count || 1, true);
      return;
    }
    if (effectiveDownvoted(id)) {
      hideDownvoteNotePrompt(id, { immediate: true });
      const dSt = downvotePending.get(id);
      if (dSt) {
        dSt.display = false;
        dSt.desired = false;
        dSt.dirty = false;
        dSt.ackVal = false;
        dSt.ackUntil = Date.now() + 2500;
      } else {
        downvotePending.set(id, { display: false, desired: false, dirty: false, inflight: false, ackVal: false, ackUntil: Date.now() + 2500, prevClaps: null });
      }
      applyDownvoteDomInPlace(id, false, { immediate: true });
    }
    bSt.count++;
    const next = clampClaps(cur + 1);
    let st = clapPending.get(id);
    if (!st) {
      st = { display: next, pendingDelta: 0, reset: false, timer: 0, inflight: false, ackClaps: -1, ackUntil: 0 };
      clapPending.set(id, st);
    }
    st.display = next;
    st.pendingDelta += 1;
    st.reset = false;
    st.ackUntil = 0;
    applyClapDomInPlace(id, next, { animate: true });
    playClapFx(btn, bSt.count, false);
    clearTimeout(st.timer);
    st.timer = setTimeout(() => flushClap(id, false), CLAP_DEBOUNCE_MS);
  }
  function handleClapReset(id) {
    if (!id) return false;
    if (effectiveClaps(id) <= 0) return false;
    const bSt = clapBurst.get(id);
    if (bSt) { clearTimeout(bSt.timer); clapBurst.delete(id); }
    if (typeof document?.querySelectorAll === "function") {
      for (const fl of document.querySelectorAll(`.clap-btn[data-clap="${CSS.escape(id)}"] .clap-float`)) {
        fl.remove?.();
      }
    }
    let st = clapPending.get(id);
    if (!st) {
      st = { display: 0, pendingDelta: 0, reset: true, timer: 0, inflight: false, ackClaps: -1, ackUntil: 0 };
      clapPending.set(id, st);
    }
    if (st.timer) { clearTimeout(st.timer); st.timer = 0; }
    st.display = 0;
    st.pendingDelta = 0;
    st.reset = true;
    st.ackUntil = 0;
    applyClapDomInPlace(id, 0);
    toast(tx("clap.cleared", "已取消点赞"), "");
    flushClap(id, false);
    return true;
  }
  // Lightweight monochrome SVG downvote toggle + ephemeral "Add note" link (zero-token, silent sync).
  const DOWNVOTE_NOTE_TTL_MS = 5500;
  const DOWNVOTE_NOTE_RESUME_MS = 1800;
  const DOWNVOTE_NOTE_CLOSE_MS = 220;
  const downvotePending = new Map(); // id -> { display, desired, dirty, inflight, ackVal, ackUntil, prevClaps }
  const downvoteNotePrompt = new Map(); // id -> { timer, hovered, focused }
  function downvoteTitle(on) {
    return on ? tx("downvote.activeTitle", "取消点踩") : tx("downvote.title", "点踩");
  }
  function downvoteAriaLabel() {
    return tx("downvote.aria", "给这条回复点踩");
  }
  function serverDownvotedOf(id, entry = null) {
    if (entry && typeof entry === "object") return entryDownvoted(entry);
    if (!id) return false;
    const hit = findChatEntryById(id);
    return entryDownvoted(hit);
  }
  function effectiveDownvoted(id, entry = null) {
    if (!id) return false;
    const st = downvotePending.get(id);
    if (st) return !!st.display;
    return serverDownvotedOf(id, entry);
  }
  function isDownvoteNoteActive(id) {
    return !!(id && downvoteNotePrompt.has(id));
  }
  function downvoteLocalFingerprint() {
    if (!downvotePending.size && !downvoteNotePrompt.size) return "";
    const parts = [];
    for (const [id, st] of downvotePending) parts.push(`${id}:${st.display ? 1 : 0}`);
    for (const id of downvoteNotePrompt.keys()) parts.push(`n:${id}`);
    parts.sort();
    return parts.join(",");
  }
  function reconcileDownvoteLocal(entries) {
    if (!downvotePending.size) return;
    const byId = new Map();
    for (const e of entries || []) {
      if (e?.id) byId.set(e.id, entryDownvoted(e));
    }
    const now = Date.now();
    for (const [id, st] of downvotePending) {
      if (st.inflight || st.dirty) continue;
      if (byId.has(id) && byId.get(id) === !!st.display) {
        downvotePending.delete(id);
      } else if (st.ackUntil && now > st.ackUntil) {
        downvotePending.delete(id);
      }
    }
  }
  function updateOlderEntryDownvoted(id, downvoted) {
    const hit = findChatEntryById(id);
    const keep = Array.isArray(hit?.reactions)
      ? hit.reactions.filter((r) => !(r && (r.by === "you" || !r.by) && (r.kind === "clap" || r.kind === "downvote")))
      : [];
    if (downvoted) keep.push({ kind: "downvote", by: "you" });
    updateOlderEntryReactions(id, keep);
  }
  function setDownvoteNoteVisibility(noteBtn, show, opts = null) {
    if (!noteBtn) return;
    const lbl = tx("downvote.addNote", "补一句");
    const tip = tx("downvote.addNoteTitle", "引用这条回复补充说明");
    if (noteBtn.textContent !== lbl) noteBtn.textContent = lbl;
    if (noteBtn.getAttribute?.("title") !== tip) noteBtn.setAttribute?.("title", tip);
    if (show) {
      if (noteBtn._dvCloseTimer) { clearTimeout(noteBtn._dvCloseTimer); noteBtn._dvCloseTimer = 0; }
      noteBtn.removeAttribute?.("data-closing");
      noteBtn.hidden = false;
      return;
    }
    if (opts?.immediate) {
      if (noteBtn._dvCloseTimer) { clearTimeout(noteBtn._dvCloseTimer); noteBtn._dvCloseTimer = 0; }
      noteBtn.removeAttribute?.("data-closing");
      noteBtn.hidden = true;
      return;
    }
    if (opts?.animate) {
      if (noteBtn.hidden) return;
      if (canTransitionDisplay()) {
        noteBtn.removeAttribute?.("data-closing");
        noteBtn.hidden = true;
      } else {
        noteBtn.setAttribute?.("data-closing", "");
        if (noteBtn._dvCloseTimer) clearTimeout(noteBtn._dvCloseTimer);
        noteBtn._dvCloseTimer = setTimeout(() => {
          noteBtn._dvCloseTimer = 0;
          if (noteBtn.hasAttribute?.("data-closing")) {
            noteBtn.removeAttribute?.("data-closing");
            noteBtn.hidden = true;
          }
        }, prefersReducedMotion() ? 100 : DOWNVOTE_NOTE_CLOSE_MS);
      }
      return;
    }
    if (!noteBtn.hasAttribute?.("data-closing")) {
      noteBtn.hidden = true;
    }
  }
  function applyDownvoteBtnState(btn, on, noteActive = false, noteEl = null, opts = null) {
    if (!btn) return;
    const active = !!on;
    btn.classList?.toggle?.("on", active);
    if (btn.dataset) btn.dataset.downvoted = active ? "1" : "0";
    const pressed = String(active);
    if (btn.getAttribute?.("aria-pressed") !== pressed) btn.setAttribute?.("aria-pressed", pressed);
    const t = downvoteTitle(active);
    if (btn.getAttribute?.("title") !== t) btn.setAttribute?.("title", t);
    const a = downvoteAriaLabel();
    if (btn.getAttribute?.("aria-label") !== a) btn.setAttribute?.("aria-label", a);
    const sayEl = btn.closest?.(".say");
    if (sayEl) sayEl.classList?.toggle?.("has-downvote", active);
    const noteBtn = noteEl || btn.parentNode?.querySelector?.(".dv-note-btn[data-dv-note]") || null;
    if (noteBtn) setDownvoteNoteVisibility(noteBtn, active && !!noteActive, opts);
  }
  function applyDownvoteDomInPlace(id, on, opts = null) {
    if (!id || typeof document?.querySelectorAll !== "function") return;
    const noteActive = opts && typeof opts.noteActive === "boolean" ? opts.noteActive : isDownvoteNoteActive(id);
    const escId = CSS.escape(id);
    const seenNotes = new Set();
    for (const btn of document.querySelectorAll(`.downvote-btn[data-downvote="${escId}"]`)) {
      const nb = btn.parentNode?.querySelector?.(".dv-note-btn[data-dv-note]") || null;
      if (nb) seenNotes.add(nb);
      applyDownvoteBtnState(btn, on, noteActive, nb, opts);
    }
    for (const nb of document.querySelectorAll(`.dv-note-btn[data-dv-note="${escId}"]`)) {
      if (!seenNotes.has(nb)) setDownvoteNoteVisibility(nb, !!on && !!noteActive, opts);
    }
  }
  function playDownvoteFx(btn) {
    if (!btn || !btn.classList || prefersReducedMotion()) return;
    btn._dvPopAlt = !btn._dvPopAlt;
    btn.classList.remove("dv-pop-a", "dv-pop-b");
    btn.classList.add(btn._dvPopAlt ? "dv-pop-a" : "dv-pop-b");
    clearTimeout(btn._dvPopTimer);
    btn._dvPopTimer = setTimeout(() => {
      btn.classList.remove("dv-pop-a", "dv-pop-b");
    }, 260);
  }
  function scheduleDownvoteNoteHide(id, st, delayMs = DOWNVOTE_NOTE_TTL_MS) {
    if (!st) return;
    if (st.timer) { clearTimeout(st.timer); st.timer = 0; }
    st.timer = setTimeout(() => {
      st.timer = 0;
      if (downvoteNotePrompt.get(id) !== st) return;
      if (st.hovered || st.focused) return;
      downvoteNotePrompt.delete(id);
      applyDownvoteDomInPlace(id, effectiveDownvoted(id), { noteActive: false, animate: true });
    }, delayMs);
  }
  function showDownvoteNotePrompt(id) {
    if (!id) return;
    for (const [otherId] of [...downvoteNotePrompt.entries()]) {
      if (otherId !== id) hideDownvoteNotePrompt(otherId, { immediate: true });
    }
    const prev = downvoteNotePrompt.get(id);
    if (prev?.timer) clearTimeout(prev.timer);
    const st = { timer: 0, hovered: false, focused: false };
    downvoteNotePrompt.set(id, st);
    scheduleDownvoteNoteHide(id, st, DOWNVOTE_NOTE_TTL_MS);
  }
  function hideDownvoteNotePrompt(id, opts = null) {
    if (!id) return;
    const st = downvoteNotePrompt.get(id);
    if (st) {
      if (st.timer) clearTimeout(st.timer);
      downvoteNotePrompt.delete(id);
    }
    applyDownvoteDomInPlace(id, effectiveDownvoted(id), {
      noteActive: false,
      immediate: opts?.immediate !== false,
      animate: opts?.immediate === false,
    });
  }
  function setDownvoteNoteHold(id, kind, on) {
    const st = id ? downvoteNotePrompt.get(id) : null;
    if (!st) return;
    if (kind === "hover") st.hovered = !!on;
    else if (kind === "focus") st.focused = !!on;
    if (st.hovered || st.focused) {
      if (st.timer) { clearTimeout(st.timer); st.timer = 0; }
    } else if (!st.timer) {
      scheduleDownvoteNoteHide(id, st, DOWNVOTE_NOTE_RESUME_MS);
    }
  }
  async function flushDownvote(id, keepalive = false) {
    const st = downvotePending.get(id);
    if (!st || !st.dirty) return;
    if (st.inflight && !keepalive) return;
    const desired = !!st.desired;
    st.dirty = false;
    const payload = desired
      ? { entry_id: id, kind: "downvote", by: "you" }
      : { entry_id: id, kind: "downvote", by: "you", remove: true };
    if (keepalive && typeof fetch === "function") {
      try {
        fetch("/api/super/react", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          credentials: "same-origin",
          body: JSON.stringify(payload),
          keepalive: true,
        }).catch(() => {});
      } catch {}
      return;
    }
    st.inflight = true;
    try {
      const res = await api("/api/super/react", { body: payload });
      const srvDownvoted = Array.isArray(res?.reactions)
        ? entryDownvoted(res)
        : (typeof res?.downvoted === "boolean" ? res.downvoted : desired);
      const srvClaps = Array.isArray(res?.reactions)
        ? entryClaps(res)
        : (typeof res?.claps === "number" ? clampClaps(res.claps) : null);
      if (Array.isArray(res?.reactions)) {
        updateOlderEntryReactions(id, res.reactions);
      } else {
        updateOlderEntryDownvoted(id, srvDownvoted);
        if (srvClaps !== null) updateOlderEntryClaps(id, srvClaps);
      }
      if (downvotePending.get(id) === st) {
        if (!st.dirty) {
          st.display = srvDownvoted;
          st.ackVal = srvDownvoted;
          st.ackUntil = Date.now() + 2500;
          st.prevClaps = null;
          applyDownvoteDomInPlace(id, srvDownvoted);
          if (srvClaps !== null) applyClapDomInPlace(id, srvClaps);
        }
      }
    } catch (err) {
      if (downvotePending.get(id) === st) {
        const restoreClaps = st.prevClaps;
        downvotePending.delete(id);
        hideDownvoteNotePrompt(id, { immediate: true });
        applyDownvoteDomInPlace(id, serverDownvotedOf(id), { noteActive: false, immediate: true });
        if (typeof restoreClaps === "number" && restoreClaps > 0) {
          clapPending.delete(id);
          applyClapDomInPlace(id, serverClapsOf(id));
        }
      }
      toast(err?.message || tx("downvote.saveFailed", "点踩保存失败"), "attn");
    } finally {
      if (downvotePending.get(id) === st) {
        st.inflight = false;
        if (st.dirty) flushDownvote(id, false);
      }
    }
  }
  function flushAllPendingDownvotes(keepalive = false) {
    for (const [id, st] of [...downvotePending.entries()]) {
      if (st.dirty) flushDownvote(id, keepalive);
    }
  }
  function handleDownvoteClick(id, btn) {
    if (!id) return;
    const next = !effectiveDownvoted(id);
    let prevClaps = null;
    if (next) {
      const curClaps = effectiveClaps(id);
      if (curClaps > 0) {
        prevClaps = curClaps;
        const bSt = clapBurst.get(id);
        if (bSt) { clearTimeout(bSt.timer); clapBurst.delete(id); }
        if (typeof document?.querySelectorAll === "function") {
          for (const fl of document.querySelectorAll(`.clap-btn[data-clap="${CSS.escape(id)}"] .clap-float`)) {
            fl.remove?.();
          }
        }
        const cSt = clapPending.get(id);
        if (cSt?.timer) { clearTimeout(cSt.timer); cSt.timer = 0; }
        clapPending.set(id, { display: 0, pendingDelta: 0, reset: false, timer: 0, inflight: false, ackClaps: 0, ackUntil: Date.now() + 2500 });
        applyClapDomInPlace(id, 0);
      }
      showDownvoteNotePrompt(id);
    } else {
      const existing = downvoteNotePrompt.get(id);
      if (existing) {
        if (existing.timer) clearTimeout(existing.timer);
        downvoteNotePrompt.delete(id);
      }
    }
    let st = downvotePending.get(id);
    if (!st) {
      st = { display: next, desired: next, dirty: true, inflight: false, ackVal: false, ackUntil: 0, prevClaps };
      downvotePending.set(id, st);
    } else {
      st.display = next;
      st.desired = next;
      st.dirty = true;
      st.ackUntil = 0;
      if (prevClaps !== null) st.prevClaps = prevClaps;
    }
    applyDownvoteDomInPlace(id, next, { noteActive: next && isDownvoteNoteActive(id), immediate: !next });
    playDownvoteFx(btn);
    flushDownvote(id, false);
  }
  function handleDownvoteNoteClick(id) {
    if (!id) return;
    hideDownvoteNotePrompt(id, { immediate: true });
    const e = findChatEntryById(id);
    if (!e) return;
    if (replyTo?.mode === "supplement" && replyTo.entry !== e.id) {
      const inp = $("#super-input");
      if (inp) {
        setInlineDraft(replyTo.entry, inp.value);
        inp.value = "";
        grow(inp);
      }
    }
    setReply(e, { mode: "quote" });
  }
  const AT_BOTTOM_PX = 36;
  const UNREAD_BOTTOM_VIS_PAD = 8;
  const UNREAD_SCROLL_BOTTOM_PAD = 2;
  const CHAT_READ_KEY = "chatReadEntryId";
  const UNREAD_TOP_PAD = 14;
  const UNREAD_DOCK_MIN = 2;
  const CHAT_READ_DEBOUNCE_MS = 450;
  const USER_ACTIVE_WINDOW_MS = 45000;
  let readCursorId = "";
  let serverReadCursorId = "";
  let sessionUnreadMarkerId = "";
  let skippedUnreadReturn = null; // { anchorId, anchorOffset, unreadFirstId, fromAnchorWin, returning: false }
  let jumpReturnOrigin = null; // { entryId, scrollTop, fromBottom, fromAnchorWin, dir: "down"|"up", returning: false }
  let unreadAnchorApplied = false;
  let pendingUnreadAnchorOnVisible = false;
  let readSyncTimer = 0;
  let pendingReadSyncId = "";
  let pendingReadDeferCursor = false;
  let pendingReadAllowVisibleTail = false;
  let scrollReadTimer = 0;
  let lastUserActiveAt = 0;
  function isWindowUnfocused() {
    return typeof document.hasFocus === "function" && !document.hasFocus();
  }
  function noteUserActive(now = Date.now()) {
    if (document.hidden || isWindowUnfocused()) return;
    lastUserActiveAt = now;
  }
  function clearUserActive() {
    lastUserActiveAt = 0;
  }
  function isUserRecentlyActive(now = Date.now()) {
    if (document.hidden || isWindowUnfocused()) return false;
    return lastUserActiveAt > 0 && (now - lastUserActiveAt) <= USER_ACTIVE_WINDOW_MS;
  }
  function clearUpdateReloadPassiveReadPause() {
    updateReloadPassiveReadPaused = false;
    if (typeof _unbindUpdateReloadInteract === "function") {
      const fn = _unbindUpdateReloadInteract;
      _unbindUpdateReloadInteract = null;
      fn();
    }
  }
  function consumeUpdateReloadState() {
    let reloaded = false;
    let savedMarker = "";
    try {
      if (typeof sessionStorage !== "undefined") {
        reloaded = sessionStorage.getItem(RELOADED_FOR_UPDATE_KEY) === "1";
        savedMarker = String(sessionStorage.getItem(RELOADED_UNREAD_MARKER_KEY) || "").trim();
        if (reloaded || savedMarker) {
          sessionStorage.removeItem(RELOADED_FOR_UPDATE_KEY);
          sessionStorage.removeItem(RELOADED_UNREAD_MARKER_KEY);
        }
      }
    } catch {}
    if (reloaded) {
      updateReloadPassiveReadPaused = true;
      if (savedMarker) {
        preservedUpdateUnreadMarkerId = savedMarker;
        sessionUnreadMarkerId = savedMarker;
      }
    }
  }
  function prepareReloadForUpdate() {
    clearAllTopicDwellTimers();
    if (pendingReadDeferCursor) cancelPendingChatRead();
    try {
      if (typeof sessionStorage !== "undefined") {
        sessionStorage.setItem(RELOADED_FOR_UPDATE_KEY, "1");
        const marker = String(sessionUnreadMarkerId || "").trim();
        if (marker) sessionStorage.setItem(RELOADED_UNREAD_MARKER_KEY, marker);
        else sessionStorage.removeItem(RELOADED_UNREAD_MARKER_KEY);
      }
    } catch {}
  }
  function reloadForUpdate() {
    prepareReloadForUpdate();
    location.reload();
  }
  function resolveInitialUnreadMarker(firstUnreadId, entries = liveChatEntries()) {
    const preserved = preservedUpdateUnreadMarkerId;
    if (!preserved) return firstUnreadId || "";
    const hasPreserved = Array.isArray(entries) && entries.some((e) => e?.id === preserved);
    if (!hasPreserved) return firstUnreadId || "";
    if (!firstUnreadId) return preserved;
    const pN = entryIdNum(preserved), fN = entryIdNum(firstUnreadId);
    if (pN > 0 && fN > 0 && fN < pN) return firstUnreadId;
    return preserved;
  }
  consumeUpdateReloadState();
  if (!document.hidden && !isWindowUnfocused() && !updateReloadPassiveReadPaused) {
    lastUserActiveAt = Date.now();
  }
  const latestEntryNum = (list) => {
    let max = 0;
    for (const e of list || []) {
      const n = entryIdNum(e?.id);
      if (n > max) max = n;
    }
    return max;
  };
  const latestPersistedEntryId = (list = liveChatEntries()) => {
    let bestId = "", bestN = 0;
    for (const e of list || []) {
      const n = entryIdNum(e?.id);
      if (n > bestN) { bestN = n; bestId = e.id; }
    }
    return bestId;
  };
  function syncReadCursorFromServer(rawId, entries = sup.entries) {
    const srvId = typeof rawId === "string" ? rawId.trim() : "";
    const srvN = entryIdNum(srvId);
    const maxN = latestEntryNum(entries);
    if (srvN > entryIdNum(serverReadCursorId)) {
      serverReadCursorId = srvId;
    }
    let locId = store.get(CHAT_READ_KEY, "");
    let locN = entryIdNum(locId);
    if (locN > 0 && maxN > 0 && locN > maxN) {
      locId = "";
      locN = 0;
      store.set(CHAT_READ_KEY, "");
    }
    const prevReadN = entryIdNum(readCursorId);
    const curN = prevReadN;
    if (curN > 0 && maxN > 0 && curN > maxN && srvN < curN) {
      readCursorId = "";
    }
    const bestN = Math.max(entryIdNum(readCursorId), entryIdNum(serverReadCursorId), locN);
    if (bestN > 0) {
      const bestId = bestN === entryIdNum(serverReadCursorId) ? serverReadCursorId
        : bestN === entryIdNum(readCursorId) ? readCursorId
        : locId;
      if (bestId !== readCursorId) readCursorId = bestId;
      if (entryIdNum(bestId) > locN) store.set(CHAT_READ_KEY, bestId);
    }
    const keepPreservedMarker = !!preservedUpdateUnreadMarkerId
      && sessionUnreadMarkerId === preservedUpdateUnreadMarkerId
      && (updateReloadPassiveReadPaused || prevReadN === 0 || !liveSuperSynced);
    if (srvN > prevReadN && sessionUnreadMarkerId && !keepPreservedMarker && entryIdNum(sessionUnreadMarkerId) <= entryIdNum(readCursorId) && computeUnreadInfo(entries, readCursorId).count === 0) {
      clearUnreadMarker();
    } else if (srvN > prevReadN && skippedUnreadReturn && computeUnreadInfo(entries, readCursorId).count === 0) {
      skippedUnreadReturn = null;
    }
    pruneSessionReadEntryIds(effectiveReadCursorNum(), maxN);
  }
  function sendChatReadNow(entryId, keepalive = false) {
    const id = String(entryId || "").trim();
    if (!id || entryIdNum(id) <= entryIdNum(serverReadCursorId)) return;
    if (keepalive && typeof fetch === "function") {
      try {
        fetch("/api/chat/read", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          credentials: "same-origin",
          body: JSON.stringify({ entry_id: id }),
          keepalive: true,
        }).catch(() => {});
      } catch {}
      return;
    }
    api("/api/chat/read", { body: { entry_id: id } })
      .then((r) => {
        const ack = r?.last_read_entry_id || id;
        if (entryIdNum(ack) > entryIdNum(serverReadCursorId)) serverReadCursorId = ack;
      })
      .catch(() => {});
  }
  function applyPendingReadCursor(entryId, skipThreadsRender = false) {
    const id = String(entryId || "").trim();
    const n = entryIdNum(id);
    if (n > entryIdNum(readCursorId)) {
      readCursorId = id;
      store.set(CHAT_READ_KEY, id);
      pruneSessionReadEntryIds(n);
      if (typeof syncUnreadSepReadState === "function") syncUnreadSepReadState();
      if (!skipThreadsRender && thPopList) renderCollieThreadsMenu();
    }
  }
  function cancelPendingChatRead() {
    if (readSyncTimer) { clearTimeout(readSyncTimer); readSyncTimer = 0; }
    pendingReadSyncId = "";
    pendingReadDeferCursor = false;
    pendingReadAllowVisibleTail = false;
  }
  function clearScrollReadTimer() {
    if (scrollReadTimer) { clearTimeout(scrollReadTimer); scrollReadTimer = 0; }
  }
  function flushPendingChatRead(keepalive = false) {
    if (!pendingReadSyncId) return;
    clearTimeout(readSyncTimer);
    readSyncTimer = 0;
    const sendId = pendingReadSyncId;
    const deferCursor = pendingReadDeferCursor;
    pendingReadSyncId = "";
    pendingReadDeferCursor = false;
    pendingReadAllowVisibleTail = false;
    if (deferCursor) applyPendingReadCursor(sendId);
    sendChatReadNow(sendId, keepalive);
  }
  function commitChatRead(entryId, opts = {}) {
    if (hydratedFromCache && !liveSuperSynced) return;
    const id = String(entryId || "").trim();
    const n = entryIdNum(id);
    if (n <= 0) return;
    const deferCursor = !!opts.deferCursor && !opts.immediate;
    const allowVisibleTail = !!opts.allowVisibleTail;
    if (!deferCursor) applyPendingReadCursor(id, !!opts.skipThreadsRender);
    const targetId = deferCursor
      ? (n > entryIdNum(readCursorId) ? id : readCursorId)
      : readCursorId;
    if (!targetId) return;
    if (!deferCursor && entryIdNum(targetId) <= entryIdNum(serverReadCursorId)) return;
    if (deferCursor && entryIdNum(targetId) <= entryIdNum(readCursorId) && entryIdNum(targetId) <= entryIdNum(serverReadCursorId)) return;
    if (entryIdNum(targetId) > entryIdNum(pendingReadSyncId)) {
      pendingReadSyncId = targetId;
      pendingReadDeferCursor = deferCursor;
      pendingReadAllowVisibleTail = deferCursor && allowVisibleTail;
    } else if (!deferCursor) {
      pendingReadDeferCursor = false;
      pendingReadAllowVisibleTail = false;
    } else if (allowVisibleTail) {
      pendingReadAllowVisibleTail = true;
    }
    if (opts.immediate) {
      flushPendingChatRead(!!opts.keepalive);
      return;
    }
    clearTimeout(readSyncTimer);
    readSyncTimer = setTimeout(() => {
      readSyncTimer = 0;
      const sendId = pendingReadSyncId;
      const shouldApply = pendingReadDeferCursor;
      const allowTail = pendingReadAllowVisibleTail;
      pendingReadSyncId = "";
      pendingReadDeferCursor = false;
      pendingReadAllowVisibleTail = false;
      if (!sendId) return;
      if (shouldApply) {
        const sc = $("#super-thread")?.parentElement;
        const inReadZone = !sc || sc.clientHeight <= 0
          || (sc.scrollHeight - sc.scrollTop - sc.clientHeight) <= AT_BOTTOM_PX
          || (allowTail && isCollieInVisibleTailReadZone(sc));
        if (isMainChatObscuredForRead(true) || updateReloadPassiveReadPaused || !isUserRecentlyActive() || skippedUnreadReturn || !inReadZone) {
          return;
        }
        applyPendingReadCursor(sendId, true);
        updateSuperJump();
        renderSide();
        if (thPopList) renderCollieThreadsMenu();
      }
      sendChatReadNow(sendId, false);
    }, opts.delay ?? CHAT_READ_DEBOUNCE_MS);
  }

  function topicLatestUnreadCandidate(th) {
    const list = th?.list;
    if (Array.isArray(list) && list.length) {
      for (let i = list.length - 1; i >= 0; i--) {
        const m = list[i];
        if (!m) continue;
        if (m.role === "user") return null;
        if (m.role === "collie" && m.id && !isHiddenSuperEntry(m)) return m;
      }
      return null;
    }
    const latest = th?.latest;
    if (latest && latest.role === "collie" && latest.id && !isHiddenSuperEntry(latest)) return latest;
    return null;
  }
  const TOPIC_READ_STORE_KEY = "topicRead";
  const TOPIC_READ_MAX_KEYS = 200;
  const TOPIC_READ_DWELL_MS = 1400;
  // Tracks out-of-order topic reads ahead of the monotonic server watermark
  // so clicking or scrolling past Topic B never skips unread Topic A, and
  // survives page refreshes until the server watermark catches up.
  const _sessionReadEntryIds = new Set();
  let _sessionReadLoaded = false;
  let _sessionReadPersisted = false;
  let _sessionReadGen = 0;
  let _hasAnyTopicUnread = false;
  let _lastTopicScanKey = "";
  const _topicDwellTimers = new Map(); // entryId -> timerId

  function loadSessionReadEntryIds() {
    if (_sessionReadLoaded) return;
    _sessionReadLoaded = true;
    const raw = store.get(TOPIC_READ_STORE_KEY, null);
    if (!raw || typeof raw !== "object" || raw.v !== 2 || !Array.isArray(raw.ids)) return;
    for (const rawId of raw.ids) {
      const id = typeof rawId === "string" ? rawId.trim() : "";
      if (id && entryIdNum(id) > 0) _sessionReadEntryIds.add(id);
    }
    if (_sessionReadEntryIds.size > 0) _sessionReadPersisted = true;
  }
  function persistSessionReadEntryIds() {
    if (!_sessionReadEntryIds.size) {
      if (_sessionReadPersisted) {
        store.del(TOPIC_READ_STORE_KEY);
        _sessionReadPersisted = false;
      }
      return;
    }
    let ids = [..._sessionReadEntryIds];
    if (ids.length > TOPIC_READ_MAX_KEYS) {
      ids.sort((a, b) => entryIdNum(a) - entryIdNum(b));
      ids = ids.slice(ids.length - TOPIC_READ_MAX_KEYS);
      _sessionReadEntryIds.clear();
      for (const id of ids) _sessionReadEntryIds.add(id);
    }
    store.set(TOPIC_READ_STORE_KEY, { v: 2, ids });
    _sessionReadPersisted = true;
  }
  function clearTopicDwellTimer(entryId) {
    if (!entryId) return;
    const tid = _topicDwellTimers.get(entryId);
    if (tid) {
      clearTimeout(tid);
      _topicDwellTimers.delete(entryId);
    }
  }
  function clearAllTopicDwellTimers() {
    if (!_topicDwellTimers.size) return false;
    for (const tid of _topicDwellTimers.values()) clearTimeout(tid);
    _topicDwellTimers.clear();
    return true;
  }
  function pruneSessionReadEntryIds(cursorN = effectiveReadCursorNum(), maxKnownN = 0) {
    loadSessionReadEntryIds();
    if (cursorN > 0 && _topicDwellTimers.size) {
      for (const id of [..._topicDwellTimers.keys()]) {
        if (entryIdNum(id) <= cursorN) clearTopicDwellTimer(id);
      }
    }
    if (!_sessionReadEntryIds.size) return;
    let changed = false;
    if (maxKnownN > 0) {
      for (const id of _sessionReadEntryIds) {
        if (String(id).startsWith("e") && entryIdNum(id) > maxKnownN) {
          _sessionReadEntryIds.clear();
          changed = true;
          break;
        }
      }
    }
    if (cursorN > 0 && _sessionReadEntryIds.size) {
      for (const id of [..._sessionReadEntryIds]) {
        if (entryIdNum(id) <= cursorN) {
          _sessionReadEntryIds.delete(id);
          changed = true;
        }
      }
    }
    if (changed) {
      _sessionReadGen++;
      persistSessionReadEntryIds();
    }
  }
  function effectiveReadCursorNum() {
    return Math.max(entryIdNum(readCursorId), entryIdNum(serverReadCursorId));
  }
  function isTopicUnread(th, topic = null) {
    loadSessionReadEntryIds();
    const cand = topicLatestUnreadCandidate(th);
    if (!cand?.id) return false;
    if (_sessionReadEntryIds.has(cand.id)) return false;
    const readN = effectiveReadCursorNum();
    const candN = entryIdNum(cand.id);
    if (topic) {
      if (!topic.unread) return false;
      if (readN > 0 && candN > 0 && candN <= readN) return false;
      return true;
    }
    return readN > 0 && candN > 0 && candN > readN;
  }
  function isTopicVisuallyUnread(th, topic = null) {
    if (!isTopicUnread(th, topic)) return false;
    if (activeThreadRoot && th?.rootId === activeThreadRoot && !tdDrawer?.hidden && !document.hidden && !isWindowUnfocused() && !updateReloadPassiveReadPaused && isUserRecentlyActive()) return false;
    return true;
  }
  function markTopicRead(th, entry = null, opts = {}) {
    if (!th) return false;
    loadSessionReadEntryIds();
    let targetId = entry?.id || "";
    let targetN = entryIdNum(targetId);
    const list = Array.isArray(th.list) ? th.list : [];
    if (targetN <= 0) {
      for (let i = list.length - 1; i >= 0; i--) {
        const id = list[i]?.id || "";
        const n = entryIdNum(id);
        if (n > targetN) { targetN = n; targetId = id; }
      }
      if (targetN <= 0 && th.latest?.id) {
        targetId = th.latest.id;
        targetN = entryIdNum(targetId);
      }
    }
    const prevN = effectiveReadCursorNum();
    if (targetN <= 0 || targetN <= prevN) return false;
    const prevHad = _sessionReadEntryIds.has(targetId);
    let added = false;
    for (let i = 0; i < list.length; i++) {
      const id = list[i]?.id || "";
      const n = entryIdNum(id);
      if (id) clearTopicDwellTimer(id);
      if (id && n > prevN && n <= targetN && !_sessionReadEntryIds.has(id)) {
        _sessionReadEntryIds.add(id);
        added = true;
      }
    }
    clearTopicDwellTimer(targetId);
    if (!_sessionReadEntryIds.has(targetId)) {
      _sessionReadEntryIds.add(targetId);
      added = true;
    }
    // Advance the authoritative server watermark only across a contiguous read
    // prefix for real topics (multi-message or named) so reading a newer topic
    // out-of-order never swallows an earlier unread topic and opening a lone
    // ungrouped message clears its Notebook dot without advancing main cursor.
    const isRealTopic = (th.totalCount || 0) >= 2 || !!th.topic;
    const allEntries = opts.entries || allKnownEntries();
    let advId = "";
    if (!opts.skipWatermarkAdvance && isRealTopic) {
      if (prevN > 0 && allEntries.length) {
        let blocked = false;
        for (let i = 0; i < allEntries.length; i++) {
          const e = allEntries[i];
          const en = entryIdNum(e?.id);
          if (en <= prevN || !isSubstantiveUnread(e)) continue;
          if (!_sessionReadEntryIds.has(e.id)) {
            blocked = true;
            break;
          }
          advId = e.id;
        }
        if (!blocked && !advId && entryIdNum(allEntries[0]?.id) > targetN) {
          advId = targetId;
        }
      } else if (prevN === 0) {
        advId = targetId;
      }
    }
    if (advId) {
      commitChatRead(advId, { immediate: true, skipThreadsRender: true });
      pruneSessionReadEntryIds(entryIdNum(advId));
      if (computeUnreadInfo(allEntries, readCursorId).count === 0 && sessionUnreadMarkerId && entryIdNum(readCursorId) >= entryIdNum(sessionUnreadMarkerId)) {
        clearUnreadMarker();
      }
      updateSuperJump();
      renderSide();
    } else if (prevHad && !added) {
      return false;
    } else {
      _sessionReadGen++;
      persistSessionReadEntryIds();
    }
    if (!opts.skipRender && thPopList) {
      renderCollieThreadsMenu(opts.threadInfo || null, allEntries);
    }
    return true;
  }
  function markTopicReadByEntryId(entryId, allEntries = allKnownEntries(), opts = {}) {
    if (!entryId) return false;
    loadSessionReadEntryIds();
    clearTopicDwellTimer(entryId);
    const info = opts.threadInfo || computeReplyThreads(allEntries);
    const rootId = info?.allMsgToRoot?.get(entryId) || "";
    const th = rootId ? info.allThreads?.get(rootId) : null;
    if (!th) {
      const targetN = entryIdNum(entryId);
      if (targetN <= 0 || targetN <= effectiveReadCursorNum()) return false;
      const prevHad = _sessionReadEntryIds.has(entryId);
      _sessionReadEntryIds.add(entryId);
      if (!opts.skipWatermarkAdvance) {
        commitChatRead(entryId, { immediate: true, skipThreadsRender: true });
        pruneSessionReadEntryIds(targetN);
        if (computeUnreadInfo(allEntries, readCursorId).count === 0 && sessionUnreadMarkerId && entryIdNum(readCursorId) >= entryIdNum(sessionUnreadMarkerId)) {
          clearUnreadMarker();
        }
        updateSuperJump();
        renderSide();
      } else if (prevHad) {
        return false;
      } else {
        _sessionReadGen++;
        persistSessionReadEntryIds();
      }
      if (!opts.skipRender && thPopList) renderCollieThreadsMenu(info, allEntries);
      return true;
    }
    const ent = opts.wholeTopic ? null : (info.byId?.get(entryId) || { id: entryId });
    return markTopicRead(th, ent, { ...opts, entries: allEntries, threadInfo: info });
  }
  function markAllTopicsRead(allEntries = allKnownEntries(), opts = {}) {
    const entries = Array.isArray(allEntries) ? allEntries : [];
    const latestId = latestPersistedEntryId(entries);
    if (!latestId || entryIdNum(latestId) <= effectiveReadCursorNum()) return false;
    clearAllTopicDwellTimers();
    if (_sessionReadEntryIds.size) {
      _sessionReadEntryIds.clear();
      _sessionReadGen++;
      persistSessionReadEntryIds();
    }
    _hasAnyTopicUnread = false;
    commitChatRead(latestId, { immediate: true, skipThreadsRender: true });
    if (computeUnreadInfo(entries, readCursorId).count === 0 && sessionUnreadMarkerId && entryIdNum(readCursorId) >= entryIdNum(sessionUnreadMarkerId)) {
      clearUnreadMarker();
    }
    updateSuperJump();
    renderSide();
    if (!opts.skipRender && thPopList) {
      renderCollieThreadsMenu(opts.threadInfo || null, entries);
    }
    return true;
  }
  function isMainOverlayBlocked() {
    return drawerShell().isMainOverlayBlocked();
  }
  function isMainChatObscuredForRead(allowSide = false) {
    return drawerShell().isMainObscuredForRead(allowSide);
  }
  function flushPendingUnreadAnchor() {
    if (!pendingUnreadAnchorOnVisible || view !== "collie" || isMainOverlayBlocked()) return false;
    if (_collieLayoutRAF && _collieLayoutPending?.unreadAnchor?.seq === collieScroll().progSeq) return true;
    reanchorCollieUnread(false, false);
    return true;
  }
  function resolveSuperEntryNode(box, entryId) {
    if (!box || !entryId) return null;
    const row = box._collieNodes?.get?.(entryId);
    if (row && row.parentNode === box) {
      if (row.dataset?.id === entryId) return row;
      const ch = row.children;
      if (ch) {
        for (let i = 0; i < ch.length; i++) {
          if (ch[i]?.dataset?.id === entryId) return ch[i];
        }
      }
      const inner = row.querySelector?.(".msg[data-id], .event[data-id]");
      if (inner && inner.dataset?.id === entryId) return inner;
    }
    const eid = CSS.escape(entryId);
    return box.querySelector(`.msg[data-id="${eid}"], .event[data-id="${eid}"]`);
  }
  function rectVisibleInViewport(mr, sr) {
    if (!mr || !sr) return false;
    const sh = typeof sr.height === "number" ? sr.height : (sr.bottom - sr.top);
    if (sh <= 0) return false;
    const mh = typeof mr.height === "number" ? mr.height : (mr.bottom - mr.top);
    if (mh <= 0) return false;
    const visTop = Math.max(mr.top, sr.top);
    const visBot = Math.min(mr.bottom, sr.bottom);
    const visH = visBot - visTop;
    const minVis = Math.max(8, Math.min(mh * 0.55, sh * 0.45));
    return visH >= minVis;
  }
  function isEntryVisibleInMainViewport(entryId, box, sr) {
    if (!entryId || !box || !sr) return false;
    const sh = typeof sr.height === "number" ? sr.height : (sr.bottom - sr.top);
    if (sh <= 0) return false;
    const el = resolveSuperEntryNode(box, entryId);
    if (!el || typeof el.getBoundingClientRect !== "function") return false;
    return rectVisibleInViewport(el.getBoundingClientRect(), sr);
  }
  const TOPIC_READ_SYNC_THROTTLE_MS = 160;
  let _topicReadSyncLastAt = 0;
  let _topicReadSyncTimer = 0;
  let _topicReadSyncRAF = 0;
  let _topicReadSyncPending = null;
  let _lastTopicViewportKey = "";

  function cancelTopicReadSync() {
    if (_topicReadSyncTimer) { clearTimeout(_topicReadSyncTimer); _topicReadSyncTimer = 0; }
    if (_topicReadSyncRAF && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(_topicReadSyncRAF);
    }
    _topicReadSyncRAF = 0;
    _topicReadSyncPending = null;
  }
  function isCollieScrollBusyForTopicRead() {
    return !!(collieScrolling || collieTouchActive || (typeof collieScroll === "function" && collieScroll().smoothScrolling));
  }
  function runPendingTopicReadSync() {
    const req = _topicReadSyncPending;
    _topicReadSyncPending = null;
    if (!req) return;
    if (!req.settle && isCollieScrollBusyForTopicRead()) {
      _topicReadSyncPending = req;
      return;
    }
    syncTopicReadFromMainViewport(req);
  }
  function scheduleTopicReadSync(opts = {}) {
    if (!_hasAnyTopicUnread && !_topicDwellTimers.size && !opts.force) return false;
    const prev = _topicReadSyncPending;
    _topicReadSyncPending = {
      fromUserScroll: !!(prev?.fromUserScroll || opts.fromUserScroll),
      allowDwellArm: !!(prev?.allowDwellArm || opts.allowDwellArm),
      skipRender: prev ? (prev.skipRender && !!opts.skipRender) : !!opts.skipRender,
      settle: !!(prev?.settle || opts.settle),
    };
    // Defer layout-measuring viewport scan while actively scrolling; settle on scroll stop.
    if (!opts.settle && isCollieScrollBusyForTopicRead()) {
      if (_topicReadSyncTimer) { clearTimeout(_topicReadSyncTimer); _topicReadSyncTimer = 0; }
      return false;
    }
    const now = performance.now();
    const waitMs = opts.settle ? 0 : Math.max(0, TOPIC_READ_SYNC_THROTTLE_MS - (now - _topicReadSyncLastAt));
    if (waitMs > 0) {
      if (!_topicReadSyncTimer) {
        _topicReadSyncTimer = setTimeout(() => {
          _topicReadSyncTimer = 0;
          if (!_topicReadSyncPending) return;
          if (!_topicReadSyncPending.settle && isCollieScrollBusyForTopicRead()) return;
          if (typeof requestAnimationFrame === "function") {
            if (_topicReadSyncRAF) return;
            let ranSync = false;
            const id = requestAnimationFrame(() => {
              ranSync = true;
              _topicReadSyncRAF = 0;
              runPendingTopicReadSync();
            });
            if (!ranSync) _topicReadSyncRAF = id;
          } else {
            runPendingTopicReadSync();
          }
        }, waitMs);
      }
      return false;
    }
    if (_topicReadSyncTimer) { clearTimeout(_topicReadSyncTimer); _topicReadSyncTimer = 0; }
    if (typeof requestAnimationFrame === "function") {
      if (_topicReadSyncRAF) return false;
      let ranSync = false;
      const id = requestAnimationFrame(() => {
        ranSync = true;
        _topicReadSyncRAF = 0;
        runPendingTopicReadSync();
      });
      if (!ranSync) _topicReadSyncRAF = id;
      return false;
    }
    runPendingTopicReadSync();
    return true;
  }
  function flushDeferredTopicReadSync() {
    if (!_topicReadSyncPending) return false;
    if (isCollieScrollBusyForTopicRead()) return false;
    _topicReadSyncPending.settle = true;
    return scheduleTopicReadSync({ settle: true });
  }
  function syncTopicReadFromMainViewport(opts = {}) {
    _topicReadSyncLastAt = performance.now();
    loadSessionReadEntryIds();
    const entries = opts.entries || allKnownEntries();
    const scanKey = `${entriesFingerprint(entries)}|${_sessionReadGen}|rc:${readCursorId || ""}|sr:${serverReadCursorId || ""}`;
    if (!_hasAnyTopicUnread && !_topicDwellTimers.size && scanKey === _lastTopicScanKey) {
      return false;
    }
    const fromUserScroll = !!opts.fromUserScroll;
    const allowPassiveArm = !!opts.allowDwellArm && !updateReloadPassiveReadPaused && !isMainChatObscuredForRead(false) && isUserRecentlyActive();
    const boxPre = $("#super-thread");
    const scPre = boxPre?.parentElement;
    const vpKey = `${scanKey}|st:${Math.round(scPre?.scrollTop || 0)}|ch:${scPre?.clientHeight || 0}|pa:${allowPassiveArm ? 1 : 0}|ar:${activeThreadRoot || ""}|td:${tdDrawer?.hidden ? 1 : 0}`;
    if (!fromUserScroll && !opts.settle && _hasAnyTopicUnread && vpKey === _lastTopicViewportKey) {
      return false;
    }
    const info = opts.threadInfo || computeReplyThreads(entries);
    const topicByRoot = new Map();
    for (const t of sup.topics || []) {
      if (t?.root_id) topicByRoot.set(t.root_id, t);
    }
    const unreadItems = [];
    const unreadEntryIds = new Set();
    for (const th of (info?.allThreads || info?.threads)?.values() || []) {
      const topic = topicByRoot.get(th.rootId) || null;
      if (!isTopicUnread(th, topic)) continue;
      const cand = topicLatestUnreadCandidate(th);
      if (!cand?.id) continue;
      unreadItems.push({ th, cand });
      unreadEntryIds.add(cand.id);
    }
    _hasAnyTopicUnread = unreadItems.length > 0;
    for (const id of [..._topicDwellTimers.keys()]) {
      if (!unreadEntryIds.has(id)) clearTopicDwellTimer(id);
    }
    if (!unreadItems.length) {
      _lastTopicScanKey = scanKey;
      _lastTopicViewportKey = "";
      return false;
    }
    if (isMainChatObscuredForRead(true)) {
      clearAllTopicDwellTimers();
      _lastTopicViewportKey = "";
      return false;
    }
    const box = boxPre;
    const sc = scPre;
    if (!box || !sc || sc.clientHeight <= 0 || typeof sc.getBoundingClientRect !== "function") {
      return false;
    }
    const sr = sc.getBoundingClientRect();
    const sh = typeof sr.height === "number" ? sr.height : (sr.bottom - sr.top);
    const entryPos = new Map();
    for (let i = 0; i < entries.length; i++) {
      const id = entries[i]?.id;
      if (id) entryPos.set(id, i);
    }
    let changed = false;
    const checkItems = [];
    for (let i = 0; i < unreadItems.length; i++) {
      const item = unreadItems[i];
      if (activeThreadRoot && item.th.rootId === activeThreadRoot && !tdDrawer?.hidden && !document.hidden && !isWindowUnfocused() && !updateReloadPassiveReadPaused && isUserRecentlyActive()) {
        if (markTopicRead(item.th, item.cand, { entries, threadInfo: info, skipRender: true })) changed = true;
        continue;
      }
      checkItems.push({ ...item, pos: entryPos.has(item.cand.id) ? entryPos.get(item.cand.id) : -1 });
    }
    const visibleIds = new Set();
    if (sh > 0 && checkItems.length) {
      const ordered = [];
      const unordered = [];
      for (let i = 0; i < checkItems.length; i++) {
        const it = checkItems[i];
        const el = resolveSuperEntryNode(box, it.cand.id);
        if (!el || typeof el.getBoundingClientRect !== "function") continue;
        if (it.pos >= 0) ordered.push({ id: it.cand.id, pos: it.pos, el });
        else unordered.push({ id: it.cand.id, el });
      }
      if (ordered.length > 1) ordered.sort((a, b) => a.pos - b.pos);
      if (ordered.length) {
        // Binary-search viewport window to avoid off-screen layout reads.
        const rects = new Array(ordered.length);
        const rectAt = (idx) => rects[idx] || (rects[idx] = ordered[idx].el.getBoundingClientRect());
        let lo = 0, hi = ordered.length - 1, firstIdx = ordered.length;
        while (lo <= hi) {
          const mid = (lo + hi) >> 1;
          const mr = rectAt(mid);
          if (mr && mr.bottom > sr.top) {
            firstIdx = mid;
            hi = mid - 1;
          } else {
            lo = mid + 1;
          }
        }
        for (let i = firstIdx; i < ordered.length; i++) {
          const mr = rectAt(i);
          if (!mr) continue;
          if (mr.top >= sr.bottom) break;
          if (rectVisibleInViewport(mr, sr)) visibleIds.add(ordered[i].id);
        }
      }
      for (let i = 0; i < unordered.length; i++) {
        if (rectVisibleInViewport(unordered[i].el.getBoundingClientRect(), sr)) {
          visibleIds.add(unordered[i].id);
        }
      }
    }
    let remainingUnread = 0;
    for (let i = 0; i < checkItems.length; i++) {
      const { th, cand } = checkItems[i];
      const vis = visibleIds.has(cand.id);
      if (vis) {
        if (fromUserScroll) {
          if (markTopicRead(th, cand, { entries, threadInfo: info, skipRender: true, skipWatermarkAdvance: true })) changed = true;
          continue;
        }
        remainingUnread++;
        if (allowPassiveArm && !_topicDwellTimers.has(cand.id)) {
          const targetId = cand.id;
          const tid = setTimeout(() => {
            _topicDwellTimers.delete(targetId);
            const curEntries = allKnownEntries();
            const curInfo = computeReplyThreads(curEntries);
            const curBox = $("#super-thread");
            const curSc = curBox?.parentElement;
            const stillVis = !updateReloadPassiveReadPaused && !isMainChatObscuredForRead(false) && isUserRecentlyActive()
              && !!curBox && !!curSc && curSc.clientHeight > 0
              && typeof curSc.getBoundingClientRect === "function"
              && isEntryVisibleInMainViewport(targetId, curBox, curSc.getBoundingClientRect());
            if (stillVis) {
              markTopicReadByEntryId(targetId, curEntries, { threadInfo: curInfo, skipWatermarkAdvance: true });
            }
          }, TOPIC_READ_DWELL_MS);
          _topicDwellTimers.set(targetId, tid);
        }
      } else {
        remainingUnread++;
        clearTopicDwellTimer(cand.id);
      }
    }
    _hasAnyTopicUnread = remainingUnread > 0;
    if (changed && !opts.skipRender && thPopList) {
      renderCollieThreadsMenu(info, entries);
    }
    _lastTopicScanKey = `${entriesFingerprint(entries)}|${_sessionReadGen}|rc:${readCursorId || ""}|sr:${serverReadCursorId || ""}`;
    _lastTopicViewportKey = (!changed && _hasAnyTopicUnread)
      ? `${_lastTopicScanKey}|st:${Math.round(sc?.scrollTop || 0)}|ch:${sc?.clientHeight || 0}|pa:${allowPassiveArm ? 1 : 0}|ar:${activeThreadRoot || ""}|td:${tdDrawer?.hidden ? 1 : 0}`
      : "";
    return changed;
  }
  function normSup(s, opts = null) {
    if (!s || typeof s !== "object") return sup;
    let directRestTicket = null;
    if (!opts?._fromSnapshotReceiver && !opts?.hydrating && typeof getSnapshotRestTicket === "function") {
      directRestTicket = getSnapshotRestTicket("super", s);
      if (directRestTicket && !isSnapshotRestTicketFresh("super", directRestTicket)) {
        return sup;
      }
    }
    // A cache can outlive a restored Hub database. Only discard out-of-order
    // revisions after the first live snapshot has established the baseline.
    const revision = s.chat_revision || 0, previous = sup.chat_revision || 0;
    if (liveSuperSynced && revision < previous) return sup;
    if (!Array.isArray(s.pinned)) {
      s.pinned = (s.pinned_unchanged && Array.isArray(sup?.pinned)) ? sup.pinned : [];
    }
    delete s.pinned_unchanged;
    if (!Array.isArray(s.workers)) {
      s.workers = (s.workers_unchanged && Array.isArray(sup?.workers)) ? sup.workers : [];
    }
    if (Array.isArray(s.workers_patch) && s.workers_patch.length && Array.isArray(s.workers)) {
      const byName = new Map();
      for (const pw of s.workers_patch) {
        if (pw?.name) byName.set(pw.name, pw);
      }
      if (byName.size) {
        s.workers = s.workers.map((w) => (w && byName.has(w.name) ? byName.get(w.name) : w));
      }
    }
    delete s.workers_patch;
    delete s.workers_unchanged;
    if (!Array.isArray(s.entries)) {
      s.entries = (s.entries_unchanged && Array.isArray(sup?.entries)) ? sup.entries : [];
    }
    delete s.entries_unchanged;
    if (!Array.isArray(s.topics)) {
      s.topics = (s.topics_unchanged && Array.isArray(sup?.topics)) ? sup.topics : [];
    }
    if (Array.isArray(s.topics_patch) && s.topics_patch.length && Array.isArray(s.topics)) {
      const byRoot = new Map();
      for (const pt of s.topics_patch) {
        if (pt?.root_id) byRoot.set(pt.root_id, pt);
      }
      if (byRoot.size) {
        s.topics = s.topics.map((t) => (t && byRoot.has(t.root_id) ? byRoot.get(t.root_id) : t));
      }
    }
    delete s.topics_patch;
    delete s.topics_unchanged;
    if (!Array.isArray(s.threads)) {
      s.threads = (s.threads_unchanged && Array.isArray(sup?.threads)) ? sup.threads : [];
    }
    delete s.threads_unchanged;
    if (!Array.isArray(s.ended_worker_index)) {
      s.ended_worker_index = (s.ended_worker_index_unchanged && Array.isArray(sup?.ended_worker_index)) ? sup.ended_worker_index : [];
    }
    delete s.ended_worker_index_unchanged;
    if (!opts?.hydrating && (liveSuperSynced || hydratedFromCache) && revision !== previous) {
      reconcileChatDeletion(s);
      if (typeof pendingChatDelete !== "undefined" && pendingChatDelete && !pendingChatDelete.committed && Array.isArray(s.deleted_entries) && s.deleted_entries.length) {
        const srvGone = new Set(s.deleted_entries);
        if (pendingChatDelete.ids.every((eid) => srvGone.has(eid))) {
          clearTimeout(pendingChatDelete.timer);
          clearInterval(pendingChatDelete.tickTimer);
          pendingChatDelete = null;
          if (typeof hideChatUndoBar === "function") hideChatUndoBar();
        }
      }
      opts = { ...opts, skipSpill: true };
    }
    if (!opts?.hydrating && s.ui_prefs && typeof s.ui_prefs === "object" && typeof applyUIPrefsFromHub === "function") {
      applyUIPrefsFromHub(s.ui_prefs, { fromSSE: true, deferSuperRender: true });
    } else if (s.delegate_decision && typeof s.delegate_decision === "object" && typeof applyDelegateDecisionPref === "function") {
      const delChanged = applyDelegateDecisionPref(s.delegate_decision, { persist: !opts?.hydrating, rerender: false });
      if (delChanged && !opts?.hydrating && typeof view !== "undefined" && view === "prefs" && typeof renderPrefs === "function" && document.activeElement?.id !== "prefs-delegate-label") {
        renderPrefs();
      }
    }
    s.hasPending = Array.isArray(s.pending);
    const hasOwnPinned = (raw) => !!(raw && typeof raw === "object" && Object.prototype.hasOwnProperty.call(raw, "pinned_topics") && Array.isArray(raw.pinned_topics));
    const hasSrvPinnedTopics = hasOwnPinned(s);
    const isHydrating = !!opts?.hydrating;
    let shouldMigrateLegacyPins = false;
    let legacyPinsToMigrate = [];
    if (hasSrvPinnedTopics) {
      if (s.pinned_topics.length > 0) {
        serverHasPinnedTopics = true;
        if (!isHydrating && typeof markPinnedTopicsMigrated === "function") markPinnedTopicsMigrated();
      } else if (typeof _pinnedTopicsMigrating !== "undefined" && _pinnedTopicsMigrating) {
        if (hasOwnPinned(sup)) s.pinned_topics = sup.pinned_topics;
        else delete s.pinned_topics;
      } else if (typeof isPinnedTopicsMigrated === "function" && !isPinnedTopicsMigrated()) {
        const legacy = typeof loadCommittedPinnedTopicsFallback === "function" ? loadCommittedPinnedTopicsFallback() : [];
        if (legacy.length > 0) {
          if (isHydrating) {
            delete s.pinned_topics;
          } else {
            legacyPinsToMigrate = typeof resolveLegacyMigratableTopics === "function" ? resolveLegacyMigratableTopics(legacy, s) : [];
            if (legacyPinsToMigrate.length > 0) {
              shouldMigrateLegacyPins = true;
              delete s.pinned_topics;
            } else {
              serverHasPinnedTopics = true;
              markPinnedTopicsMigrated();
            }
          }
        } else {
          serverHasPinnedTopics = true;
          if (!isHydrating) markPinnedTopicsMigrated();
        }
      } else {
        serverHasPinnedTopics = true;
      }
    } else if (hasOwnPinned(sup)) {
      s.pinned_topics = sup.pinned_topics;
    } else {
      delete s.pinned_topics;
    }
    s.entries ||= []; s.workers ||= [];
    s.pending ||= []; s.pinned = Array.isArray(s.pinned) ? s.pinned : []; s.router ||= { status: "asleep" };
    s.msg_states = (s.msg_states && typeof s.msg_states === "object" && !Array.isArray(s.msg_states)) ? s.msg_states : {};
    // Migrate legacy kind="later" pending items into pinned.
    if (s.pending.some((p) => p?.kind === "later")) {
      if (s.pinned === sup?.pinned) s.pinned = s.pinned.slice();
      const pinIds = new Set(s.pinned.map((p) => p?.id).filter(Boolean));
      const cleanPending = [];
      for (let i = 0; i < s.pending.length; i++) {
        const p = s.pending[i];
        if (!p || !p.id) continue;
        if (p.kind === "later") {
          if (!pinIds.has(p.id)) {
            pinIds.add(p.id);
            s.pinned.push({ id: p.id, at: p.at || "", summary: p.summary || "", role: "collie", topic: p.topic || "" });
          }
          continue;
        }
        cleanPending.push(p);
      }
      s.pending = cleanPending;
    }
    syncReadCursorFromServer(s.last_read_entry_id, s.entries);
    if (!anchorWin && !opts?.skipSpill && sup.entries?.length && s.entries.length) {
      const firstPrevId = sup.entries[0]?.id || "";
      const maybeSpilled = !firstPrevId || s.entries[0]?.id !== firstPrevId;
      if (maybeSpilled) {
        const sc = $("#super-thread")?.parentElement;
        const keepSpilled = !!opts?.preserveAnchor || older.length > 0 || olderBusy || !!collieScroll().activeJump || !!activeThreadRoot || (view === "collie"
          ? (vvTransitioning
              ? !collieScroll().stickBottom
              : !!(sc && sc.clientHeight > 0 && sc.scrollHeight - sc.scrollTop - sc.clientHeight > AT_BOTTOM_PX))
          : scrollByRoute.get("collie")?.atBottom === false);
        if (keepSpilled) {
          const nextIds = new Set(s.entries.map((e) => e?.id));
          const firstNextN = entryIdNum(s.entries[0]?.id);
          const lastPrevN = latestEntryNum(sup.entries);
          const hasGap = firstNextN > 0 && lastPrevN > 0 && firstNextN > lastPrevN + 1;
          const layoutFrozen = vvTransitioning || isKbFlipActive() || drawerShell().isGliding();
          let fallbackAnchor = opts?.preserveAnchor || null;
          if (!fallbackAnchor && view === "collie") {
            if (layoutFrozen) {
              const saved = scrollByRoute.get("collie");
              if (saved && !saved.atBottom && saved.anchorId) fallbackAnchor = saved;
            } else if (sc && sc.clientHeight > 0 && !isCollieNearBottom(sc)) {
              fallbackAnchor = captureCollieAnchor(sc);
            }
          }
          const keepIds = collectAnchorKeepIds(fallbackAnchor);
          const anchorMissingInNext = keepIds.length > 0 && !nextIds.has(keepIds[0]);
          if (hasGap && anchorMissingInNext) {
            const prevCombined = [];
            const seenPrev = new Set();
            for (const arr of [older, sup.entries]) {
              for (let i = 0; i < arr.length; i++) {
                const ent = arr[i];
                if (!ent?.id || seenPrev.has(ent.id)) continue;
                seenPrev.add(ent.id);
                prevCombined.push(ent);
              }
            }
            if (prevCombined.some((e) => e.id === keepIds[0])) {
              const sliced = prevCombined.length > ANCHOR_WIN_MAX
                ? sliceWindowKeepingAnchor(prevCombined, ANCHOR_WIN_TRIM_TARGET, keepIds, "tail")
                : { entries: prevCombined, trimmedHead: false, trimmedTail: false };
              anchorWin = {
                entries: sliced.entries,
                hasOlder: !!(opts?.prevHadOlder ?? (olderMore ?? sup.earlier)) || sliced.trimmedHead,
                hasNewer: true,
                anchorId: keepIds[0] || "",
              };
              older = [];
              olderMore = anchorWin.hasOlder;
              invalidateEntryCaches();
            }
          } else {
            const oldIds = new Set(older.map((e) => e?.id));
            const spilled = sup.entries.filter((e) => e?.id && !nextIds.has(e.id) && !oldIds.has(e.id));
            if (spilled.length) {
              older = [...older, ...spilled];
              if (opts?.prevHadOlder) olderMore = true;
            }
          }
        }
      }
    }
    for (const [id, loc] of pinnedLocal) {
      const inSrv = s.pinned.some((p) => p?.id === id);
      if (inSrv === loc.pinned) pinnedLocal.delete(id);
    }
    if (hasSrvPinnedTopics && serverHasPinnedTopics && hasOwnPinned(s) && !shouldMigrateLegacyPins && !(typeof _pinnedTopicsMigrating !== "undefined" && _pinnedTopicsMigrating)) {
      const srvTopicPinSet = serverPinnedTopicKeySet(s.pinned_topics);
      for (const [k, loc] of pinnedTopicsLocal) {
        if (loc.inflight) continue;
        const inSrv = loc.keys.some((ck) => srvTopicPinSet.has(ck));
        if (inSrv === loc.pinned) pinnedTopicsLocal.delete(k);
      }
      syncPinnedTopicsFallbackFromState(s.pinned_topics);
    }
    if (shouldMigrateLegacyPins && legacyPinsToMigrate.length) {
      migrateLegacyPinnedTopics(legacyPinsToMigrate);
    }
    reconcileClapLocal(s.entries);
    reconcileDownvoteLocal(s.entries);
    if (directRestTicket && typeof commitSnapshotRestTicket === "function") {
      commitSnapshotRestTicket("super", directRestTicket);
    }
    return s;
  }
  let _agentByNameCache = { ref: null, len: -1, map: new Map() };
  function getAgentByName() {
    const arr = state.agents || [];
    if (_agentByNameCache.ref === arr && _agentByNameCache.len === arr.length) return _agentByNameCache.map;
    const map = new Map();
    for (let i = 0; i < arr.length; i++) {
      const a = arr[i];
      if (a?.name && !map.has(a.name)) map.set(a.name, a);
    }
    _agentByNameCache = { ref: arr, len: arr.length, map };
    return map;
  }
  const isWorker = (name) => {
    const w = name ? getWorkerLookup().byName.get(name) : null;
    return !!(w && !w.ended);
  };
  const paneOf = (name) => (name ? getAgentByName().get(name)?.pane_id : undefined);
  const isErrorLikeStatus = (st) => st === "error" || st === "retrying";
  const isSoftSettledStatus = (st) => !st || st === "idle" || st === "done" || st === "unknown";
  const isActiveWorker = (w) => !!(w && !w.ended && String(w.kind || "").trim().toLowerCase() !== "shell");
  function normalizeAskSilencedStatus(status, silenced, fallbackStatus = "working") {
    if (status === "blocked" && silenced) return fallbackStatus === "starting" ? "starting" : "working";
    return status;
  }
  function resolveEffectiveWorkerStatus(w, liveAgent) {
    if (w?.ended) return (w.status === "failed" || w.status === "error") ? w.status : "gone";
    const wSt = w?.status || "";
    const aSt = liveAgent?.status || "";
    if (isErrorLikeStatus(wSt) && isSoftSettledStatus(aSt)) return wSt;
    if (aSt === "shell" && !liveAgent?.is_agent && isActiveWorker(w)) {
      return normalizeAskSilencedStatus(wSt, w?.ask_silenced, "starting") || "starting";
    }
    if (aSt) {
      return normalizeAskSilencedStatus(aSt, liveAgent?.ask_silenced, wSt === "starting" ? "starting" : "working");
    }
    return normalizeAskSilencedStatus(wSt, w?.ask_silenced, "working") || "unknown";
  }
  function effectiveAgentStatus(v) {
    if (!v) return "";
    if (!v.is_agent || v.name === ROUTER) return v.status || "";
    const w = findWorkerForAgent(v);
    if (w && !w.ended) return resolveEffectiveWorkerStatus(w, v);
    return normalizeAskSilencedStatus(v.status || "", v.ask_silenced, "working");
  }
  function effectiveAgentLastError(v, supW = null) {
    const w = supW || (v && v.is_agent && v.name !== ROUTER ? findWorkerForAgent(v) : null);
    return String(v?.last_error || w?.last_error || "").trim();
  }
  function effectiveAgentRetryCount(v, supW = null) {
    const w = supW || (v && v.is_agent && v.name !== ROUTER ? findWorkerForAgent(v) : null);
    const raw = (w && typeof w.retry_count === "number") ? w.retry_count : v?.retry_count;
    const n = Number(raw);
    return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
  }
  const workerStatus = (w) => resolveEffectiveWorkerStatus(w, (!w?.ended && w?.name) ? getAgentByName().get(w.name) : null);
  const workerBusy = (w) => !w.ended && ["working", "starting", "waiting", "retrying"].includes(workerStatus(w));
  const isBlockedReportText = (raw) => /^BLOCKED:/i.test(String(raw || "").trim());
  function isWorkerAborted(w, past = null) {
    if (w) {
      if (w.aborted) return true;
      if (w._indexOnly) return false;
      if (w.stopped && !w.report_at && !String(w.last_report || "").trim()) return true;
      if (w.stopped && isBlockedReportText(w.last_report)) return true;
      return false;
    }
    return !!(past && past.reason === "aborted");
  }
  const find = (id) => state.agents.find((a) => a.pane_id === id) || state.shells.find((a) => a.pane_id === id);
  // Auto-generated agent handles (fall back to cwd until titled).
  const autoName = (n) => {
    const s = n || "";
    if (/^(claude|codex|windows-codex|agy|antigravity|doubao|cursor|pi|omp|oh-my-pi)-\d+$/.test(s)) return true;
    const m = /^([a-z0-9][a-z0-9_-]*)-\d+$/.exec(s);
    return !!(m && pluginById.has(m[1]));
  };
  const base = (p) => (p || "").replace(/\/+$/, "").split("/").pop() || "~";
  const cleanLabel = (s) => (typeof s === "string" ? s.replace(/\s+/g, " ").trim() : "");
  const workerLabelOf = (w) => cleanLabel(w?.label);
  const workerDisplayName = (w) => workerLabelOf(w) || (w?.name || "");
  function agentLabelOf(v) {
    if (!v || !v.is_agent || v.name === ROUTER) return "";
    const direct = cleanLabel(v.label);
    if (direct) return direct;
    const w = findWorkerForAgent(v);
    if (w && !w.ended) return workerLabelOf(w);
    return "";
  }
  function title(v) {
    if (!v) return "";
    if (v.name === ROUTER) return "Collie";
    if (isWorker(v.name)) return agentLabelOf(v) || v.name;
    const lbl = cleanLabel(v.label);
    if (lbl) return lbl;
    return v.topic || (v.name && !autoName(v.name) ? v.name : base(tilde(v.cwd))) || v.pane_id;
  }

  const gmLive = () => booted && !cachePreAuth && !prefersReducedMotion() && !document.hidden;
  const gmSw = (e, v, d) => { if (e) { e.setAttribute?.("aria-checked", v ? "true" : "false"); if (d != null) e.disabled = !!d; } };
  function gmIn(e, c = "is-gm-in", rt, ms = 0) {
    if (!e?.classList) return;
    if (e._gmI) { clearTimeout(e._gmI[1]); e.classList.remove(e._gmI[0]); e._gmI = 0; }
    if (!c || !gmLive()) return;
    if (rt) void e.offsetWidth;
    e.classList.add(c);
    const dur = ms > 0 ? ms : (c === "is-np-reveal" ? 340 : 240);
    e._gmI = [c, setTimeout(() => gmIn(e, ""), dur)];
  }
  function gmStop(e) {
    if (!e?._gmF) return;
    clearTimeout(e._gmF); e._gmF = 0;
    if (e.style) e.style.transition = e.style.transform = "";
  }
  function gmSnap(els) {
    const m = new Map();
    if (gmLive()) for (const e of els || []) { const r = e && !e.hidden && e.getBoundingClientRect?.(); if (r?.top != null) m.set(e, r.top); }
    return m;
  }
  function gmFlip(list, sc, dur = 200) {
    if (!list || !gmLive()) return 0;
    const now = performance.now(), sr = sc?.getBoundingClientRect?.(), act = [], pd = new Map();
    for (const [e] of list) gmStop(e);
    for (const [e, top, par] of list) {
      const r = e?.isConnected && !e.hidden && e.getBoundingClientRect?.();
      if (!r || r.top == null || (sr?.height > 0 && (r.bottom < sr.top - 56 || r.top > sr.bottom + 56))) continue;
      const raw = top - r.top - (par ? pd.get(par) || 0 : 0);
      const b = now - (e._gmAt ?? -999) < 200 ? (e._gmB || 0) + 1 : 0;
      if (Math.abs(raw) < 1.5) { e._gmB = 0; continue; }
      if (b >= 3) { e._gmAt = now; e._gmB = b; continue; }
      const dy = Math.max(-260, Math.min(260, raw));
      pd.set(e, dy);
      act.push([e, dy, b ? 165 : dur, b]);
    }
    if (!act.length) return 0;
    for (const [e, dy] of act) { e.style.transition = "none"; e.style.transform = `translate3d(0,${dy | 0}px,0)`; }
    void (sc || act[0][0]).offsetHeight;
    for (const [e, , d, b] of act) {
      e._gmAt = now; e._gmB = b; e._gmF = setTimeout(() => gmStop(e), d + 50);
      e.style.transition = `transform ${d}ms var(--ease-out-expo)`; e.style.transform = "translate3d(0,0,0)";
    }
    return act.length;
  }
  for (const root of [$(".side-scroll"), $("#auto-body")]) {
    root?.addEventListener("click", (ev) => {
      const d = ev.target?.closest?.("summary")?.parentElement;
      if (!d || d.tagName !== "DETAILS" || ev.target.closest("button,a,input,select") || !gmLive()) return;
      const ts = [];
      for (const base of [d, d.parentElement?.matches?.(".card") ? d.parentElement : 0]) {
        for (let c = base?.nextElementSibling; c && ts.length < 8; c = c.nextElementSibling) if (!c.hidden) ts.push(c);
      }
      const snap = gmSnap(ts), was = d.open;
      const run = () => { if (!d._gmD || d.open === was) return; d._gmD = null; if (d.open) gmIn(d.firstElementChild?.nextElementSibling, "is-gm-item-in", 1); gmFlip(snap, root); };
      d._gmD = run; queueMicrotask(run);
    });
    root?.addEventListener("toggle", (ev) => ev.target?._gmD?.(), true);
  }
  function gmKeyed(root, sel, fn, same, sig) {
    if (!root || !same || !gmLive()) return fn();
    const key = (e) => e.id || e.dataset?.inboxId || e.querySelector?.("[data-del-timer]")?.dataset?.delTimer || e.querySelector?.(".int-title")?.textContent || e.textContent;
    const gs = (e) => sig && ((e.querySelector?.(".sdot")?.className || "") + (e.querySelector?.(sig)?.textContent || ""));
    const prev = new Map(), fl = [];
    for (const e of root.querySelectorAll?.(sel) || []) { const k = key(e); if (k) prev.set(k, [e.getBoundingClientRect?.().top, gs(e)]); }
    fn();
    let n = 0;
    for (const e of root.querySelectorAll?.(sel) || []) {
      const k = key(e), p = k && prev.get(k);
      if (!k) continue;
      if (!p) { if (n++ < 8) gmIn(e, "is-gm-item-in"); }
      else {
        if (p[0] != null) fl.push([e, p[0]]);
        if (sig && p[1] !== gs(e)) gmIn(e.querySelector?.(sig) || e, "is-gm-swap");
      }
    }
    gmFlip(fl, root, 195);
  }

  // Keyed in-place list patcher for sidebar lists.
  function patchSidebarItemInPlace(li, item) {
    if (!item?.patch || !li || typeof li.querySelector !== "function") return false;
    const p = item.patch;
    const hasTh = !!p.linked;
    const hasClose = !!p.canClose;
    const hasWrap = hasTh || hasClose;
    if (li.classList.contains("item-wrap") !== hasWrap) return false;
    const thBtn = li.querySelector(".item-th-btn");
    if (!!thBtn !== hasTh) return false;
    const closeBtn = li.querySelector(".item-close-btn");
    if (!!closeBtn !== hasClose) return false;
    const a = li.querySelector("a.item");
    if (!a) return false;
    const hadAge = a.classList.contains("has-age");
    const wantAge = !!p.ageText;
    if (hadAge !== wantAge) return false;
    const hadTime = a.classList.contains("has-time");
    const wantTime = !!p.timeText;
    if (hadTime !== wantTime) return false;
    const keepActive = a.classList.contains("active");
    const nextCls = p.itemCls + (keepActive ? " active" : "");
    if (a.className !== nextCls) a.className = nextCls;
    if (a.getAttribute("href") !== p.href) a.setAttribute("href", p.href);
    if (a.title !== p.cardTitle) a.title = p.cardTitle;
    if (p.sideWorker) {
      if (a.dataset.sideWorker !== p.sideWorker) a.dataset.sideWorker = p.sideWorker;
    } else if (a.dataset.sideWorker !== undefined) {
      delete a.dataset.sideWorker;
    }
    if (p.paneId) {
      if (a.dataset.paneId !== p.paneId) a.dataset.paneId = p.paneId;
    } else if (a.dataset.paneId !== undefined) {
      delete a.dataset.paneId;
    }
    const glyphEl = a.querySelector(".glyph");
    if (glyphEl) {
      if (p.glyphHtml != null && glyphEl.innerHTML !== p.glyphHtml) glyphEl.innerHTML = p.glyphHtml;
      if (p.glyphTitle !== undefined && glyphEl.title !== p.glyphTitle) glyphEl.title = p.glyphTitle;
    }
    const nameEl = a.querySelector(".name");
    if (nameEl) {
      const stBadge = nameEl.querySelector(".item-st-badge");
      if (!!stBadge !== !!p.hasStBadge) return false;
      const nm = nameEl.querySelector(".nm");
      if (!nm) return false;
      if (nm.textContent !== p.label) nm.textContent = p.label;
      if (nm.title !== p.nmTitle) nm.title = p.nmTitle;
      if (p.hasStBadge) {
        const wantBadgeCls = "item-st-badge is-" + p.status;
        if (stBadge.className !== wantBadgeCls) stBadge.className = wantBadgeCls;
        if (stBadge.textContent !== p.stBadgeText) stBadge.textContent = p.stBadgeText;
      }
      if (wantAge) {
        const ageEl = nameEl.querySelector(".item-age");
        if (!ageEl) return false;
        if (ageEl.textContent !== p.ageText) ageEl.textContent = p.ageText;
        if (ageEl.title !== p.ageTip) ageEl.title = p.ageTip;
      }
      if (wantTime) {
        const timeEl = nameEl.querySelector(".item-time");
        if (!timeEl) return false;
        if (timeEl.textContent !== p.timeText) timeEl.textContent = p.timeText;
        if (timeEl.title !== p.timeTip) timeEl.title = p.timeTip;
        if (p.timeIso && timeEl.getAttribute?.("datetime") !== p.timeIso) timeEl.setAttribute?.("datetime", p.timeIso);
      }
    }
    const subEl = a.querySelector(".sub");
    if (subEl) {
      const prevSub = gmLive() ? subEl.className + subEl.innerHTML : "";
      const wantSubCls = p.subCls || (p.subHtml != null || p.sumText ? "sub item-sum" : "sub");
      if (subEl.className !== wantSubCls) subEl.className = wantSubCls;
      if (p.subHtml != null) {
        if (subEl.innerHTML !== p.subHtml) subEl.innerHTML = p.subHtml;
      } else {
        const wantSubText = p.subText || p.sumText || p.sub;
        if (subEl.textContent !== wantSubText || subEl.childElementCount) subEl.textContent = wantSubText;
      }
      const wantSubTitle = p.subTitle || p.sumFull || "";
      if (wantSubTitle) {
        if (subEl.title !== wantSubTitle) subEl.title = wantSubTitle;
      } else if (subEl.hasAttribute?.("title")) {
        subEl.removeAttribute("title");
      }
      if (prevSub && prevSub !== subEl.className + subEl.innerHTML && performance.now() - (subEl._gmS || 0) > 220) {
        subEl._gmS = performance.now(); gmIn(subEl, "is-gm-swap");
      }
    }
    const dotEl = a.querySelector(".dot");
    if (dotEl) {
      const wantDotCls = p.dotCls || ("dot " + p.status);
      if (dotEl.className !== wantDotCls) dotEl.className = wantDotCls;
      if (dotEl.title !== p.statusTitle) dotEl.title = p.statusTitle;
    }
    if (hasTh) {
      if (thBtn.dataset.agentThread !== p.linked.rootId) thBtn.dataset.agentThread = p.linked.rootId;
      if (thBtn.dataset.agentFocus !== p.linked.focusId) thBtn.dataset.agentFocus = p.linked.focusId;
      if (thBtn.title !== p.thTip) thBtn.title = p.thTip;
      if (thBtn.getAttribute("aria-label") !== p.thAria) thBtn.setAttribute("aria-label", p.thAria);
    }
    if (hasClose) {
      if (closeBtn.dataset.sideClosePane !== p.paneId) closeBtn.dataset.sideClosePane = p.paneId;
      if (p.closeWorkerName) {
        if (closeBtn.dataset.sideCloseWorker !== p.closeWorkerName) closeBtn.dataset.sideCloseWorker = p.closeWorkerName;
      } else if (closeBtn.dataset.sideCloseWorker !== undefined) {
        delete closeBtn.dataset.sideCloseWorker;
      }
      if (p.closeWsId) {
        if (closeBtn.dataset.sideCloseWs !== p.closeWsId) closeBtn.dataset.sideCloseWs = p.closeWsId;
      } else if (closeBtn.dataset.sideCloseWs !== undefined) {
        delete closeBtn.dataset.sideCloseWs;
      }
      if (closeBtn.title !== p.closeTip) closeBtn.title = p.closeTip;
      if (closeBtn.getAttribute("aria-label") !== p.closeAria) closeBtn.setAttribute("aria-label", p.closeAria);
    }
    return true;
  }
  function patchKeyedList(box, items, mode, sc) {
    if (!box) return false;
    box._kF = 0;
    const ready = !!box._kR;
    if (mode === 3 ? items.some((it) => it.key?.[0] !== "_") : state.ok) box._kR = 1;
    const fullHtml = items.map((it) => it.html).join("");
    if (box._html === fullHtml) return false;
    if (!canPatchSuperDom(box)) {
      box._html = fullHtml;
      box.innerHTML = fullHtml;
      return true;
    }
    let nodeMap = box._keyedMap;
    if (!(nodeMap instanceof Map)) {
      nodeMap = new Map();
      box._keyedMap = nodeMap;
      if (box.children.length) box.innerHTML = "";
    }
    const sideCollapsedHidden = box.id !== "rail-live"
      && !!$(".app")?.classList?.contains?.("side-collapsed")
      && !$(".app")?.classList?.contains?.("side-open");
    const isBulkList = items.length > 250 || nodeMap.size > 250;
    if (isBulkList && (!nodeMap.size || Math.abs(items.length - nodeMap.size) > 200)) {
      box._keyedMap = null; box._html = fullHtml; box.innerHTML = fullHtml; return true;
    }
    const anim = !!(mode && ready && !box.hidden && !sideCollapsedHidden && !isBulkList && gmLive());
    const prevTops = anim ? gmSnap(nodeMap.values()) : 0;
    const nextKeys = new Set();
    for (let i = 0; i < items.length; i++) nextKeys.add(items[i].key);
    let struct = false;
    for (const [k, node] of nodeMap) {
      if (!nextKeys.has(k)) {
        gmStop(node);
        if (node.parentNode === box) box.removeChild(node);
        nodeMap.delete(k);
        struct = true;
      }
    }
    let cursor = box.firstElementChild, mutated = false;
    const added = [];
    for (let i = 0; i < items.length; i++) {
      const it = items[i];
      let el = nodeMap.get(it.key);
      if (!el || el.parentNode !== box) {
        el = parseSuperNode(it.html);
        if (!el) continue;
        el._sideKey = it.key;
        el._sideSig = it.sig;
        nodeMap.set(it.key, el);
        if (cursor) box.insertBefore(el, cursor);
        else box.appendChild(el);
        if (!it.key.endsWith("more__")) added.push(el);
        struct = mutated = true;
        continue;
      }
      if (el._sideSig !== it.sig) {
        if (patchSidebarItemInPlace(el, it)) {
          el._sideSig = it.sig;
          mutated = true;
        } else {
          const prevActive = el.classList?.contains("active") || !!el.querySelector?.("a.item.active");
          const fresh = parseSuperNode(it.html);
          if (fresh) {
            if (prevActive) {
              if (fresh.matches?.("a.sr-agent, a.item")) fresh.classList.add("active");
              else fresh.querySelector?.("a.item")?.classList?.add("active");
            }
            gmStop(el);
            fresh._sideKey = it.key;
            fresh._sideSig = it.sig;
            const wasCursor = el === cursor;
            box.replaceChild(fresh, el);
            el = fresh;
            nodeMap.set(it.key, el);
            if (wasCursor) cursor = el;
            struct = mutated = true;
          }
        }
      }
      if (el === cursor) {
        cursor = el.nextElementSibling;
      } else {
        if (cursor) box.insertBefore(el, cursor);
        else box.appendChild(el);
        struct = mutated = true;
      }
    }
    while (cursor) {
      const next = cursor.nextElementSibling;
      gmStop(cursor);
      box.removeChild(cursor);
      cursor = next;
      struct = mutated = true;
    }
    box._html = fullHtml;
    if (anim) {
      for (let i = 0; i < added.length && i < 8; i++) gmIn(added[i], "is-gm-item-in");
      if (struct && prevTops.size) {
        if (mode === 1) gmFlip(prevTops, sc || box.closest?.(".side-scroll"));
        else box._kF = prevTops;
      }
    }
    return mutated;
  }

