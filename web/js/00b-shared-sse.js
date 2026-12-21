  // ───────────────────────────── shared multi-tab SSE transport
  // Shares a single same-origin EventSource across all browser tabs pointing at
  // the same Hub so HTTP/1.1's 6-connection-per-origin cap is never exhausted.
  //
  // Election strategy (WebKit/Safari first-class, LAN HTTP compatible):
  //   1. Primary: navigator.locks + BroadcastChannel (Chrome/Edge/Firefox/Safari 15.4+
  //      on secure origins including https://, localhost, and 127.0.0.1).
  //   2. Fallback: BroadcastChannel lease + deterministic claim election (non-secure
  //      LAN HTTP origins like http://192.168.x.x:7788 where Web Locks is absent).
  //   3. Graceful direct fallback: native EventSource when BroadcastChannel is
  //      unavailable, throws, or demo mode is active.
  let _sharedSseInstSeq = 0;

  function createSharedEventSource(opts) {
    const o = opts && typeof opts === "object" ? opts : {};
    const buildUrl = typeof o.buildUrl === "function" ? o.buildUrl : () => String(o.url || "/api/events");
    const eventTypes = Array.isArray(o.eventTypes) && o.eventTypes.length ? o.eventTypes.slice() : ["ping", "super", "state", "quota"];
    const getEtags = typeof o.getEtags === "function" ? o.getEtags : () => ({});
    const expandSnapshot = typeof o.expandSnapshot === "function" ? o.expandSnapshot : null;
    const onNeedResync = typeof o.onNeedResync === "function" ? o.onNeedResync : null;
    const channelKey = String(o.channelKey || "main");
    const channelName = "collie:sse:v1:" + channelKey;
    const lockName = channelName;
    const leaseKey = "collie.sse.lease.v1." + channelKey;

    const CONNECTING = (typeof EventSource !== "undefined" && typeof EventSource.CONNECTING === "number") ? EventSource.CONNECTING : 0;
    const OPEN = (typeof EventSource !== "undefined" && typeof EventSource.OPEN === "number") ? EventSource.OPEN : 1;
    const CLOSED = (typeof EventSource !== "undefined" && typeof EventSource.CLOSED === "number") ? EventSource.CLOSED : 2;

    const demoActive = typeof window !== "undefined" && !!window.__collieDemo;
    if (demoActive || typeof BroadcastChannel !== "function" || o.disableShare) {
      return new EventSource(buildUrl());
    }

    let bc = null;
    try {
      bc = new BroadcastChannel(channelName);
    } catch {
      return new EventSource(buildUrl());
    }

    const tabId = `${Date.now().toString(36)}-${(++_sharedSseInstSeq).toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
    const bornAt = Date.now();
    // Deterministic tiny per-tab stagger (0..250ms) prevents all Followers from
    // firing steal:true simultaneously if a Leader freezes.
    let probeJitterMs = 0;
    for (let i = 0; i < tabId.length; i++) probeJitterMs = (probeJitterMs * 31 + tabId.charCodeAt(i)) & 0x7fffffff;
    probeJitterMs = (probeJitterMs % 6) * 50;
    const hasWebLocks = () => (
      !o.disableWebLocks &&
      typeof navigator !== "undefined" &&
      !!navigator.locks &&
      typeof navigator.locks.request === "function" &&
      (typeof window === "undefined" || window.isSecureContext !== false)
    );
    const isHidden = () => (typeof document !== "undefined" && !!document.hidden);

    // Tunable intervals (overridable in tests via opts.timings).
    const T = o.timings && typeof o.timings === "object" ? o.timings : {};
    const LOCK_HB_MS = Number(T.lockHbMs) > 0 ? Number(T.lockHbMs) : 8000;
    const FALLBACK_HB_MS = Number(T.fallbackHbMs) > 0 ? Number(T.fallbackHbMs) : 1500;
    const LEASE_TTL_MS = Number(T.leaseTtlMs) > 0 ? Number(T.leaseTtlMs) : 4500;
    const CLAIM_WAIT_MS = Number(T.claimWaitMs) > 0 ? Number(T.claimWaitMs) : 140;
    const PROBE_WAIT_MS = Number(T.probeWaitMs) > 0 ? Number(T.probeWaitMs) : 1000;
    const LOCK_SILENT_MS = Number(T.lockSilentMs) > 0 ? Number(T.lockSilentMs) : 22000;
    const FALLBACK_SILENT_MS = Number(T.fallbackSilentMs) > 0 ? Number(T.fallbackSilentMs) : 4000;
    const WATCH_MS = Number(T.watchMs) > 0 ? Number(T.watchMs) : 1000;
    const HANDOVER_GRACE_MS = Number(T.handoverGraceMs) > 0 ? Number(T.handoverGraceMs) : 2500;
    const FORCE_DEBOUNCE_MS = Number(T.forceDebounceMs) > 0 ? Number(T.forceDebounceMs) : 1000;

    let closed = false;
    let role = "electing"; // "electing" | "leader" | "follower" | "closed"
    let electionMode = hasWebLocks() ? "locks" : "heartbeat";
    let readyState = CONNECTING;
    let epoch = 0;
    let knownEpoch = 0;
    let eventSeq = 0;
    let leaderId = "";
    let leaderEpoch = 0;
    let lastLeaderContactAt = Date.now();
    let lastActivityAt = Date.now();
    let lastForceReconnectAt = 0;
    let lockWaitActive = false;
    let releaseLockFn = null;
    let es = null;
    let hbTimer = 0;
    let watchTimer = 0;
    let claimTimer = 0;
    let probeTimer = 0;
    let initProbeTimer = 0;
    let handoverTimer = 0;
    let pendingProbeId = "";
    let claiming = false;
    let bestClaim = null;
    let lockRetryActive = false;
    let lastPeerSeenAt = 0;
    let prevEtags = Object.create(null);
    let lastRaw = Object.create(null);
    let syncInFlightAt = 0;

    const listeners = new Map();

    const safePost = (msg) => {
      if (closed || !bc) return;
      try { bc.postMessage(msg); } catch {}
    };

    const readLease = () => {
      try {
        if (typeof localStorage === "undefined") return null;
        const raw = localStorage.getItem(leaseKey);
        if (!raw) return null;
        const parsed = JSON.parse(raw);
        if (!parsed || typeof parsed !== "object" || !parsed.id) return null;
        return parsed;
      } catch {
        return null;
      }
    };

    const writeLease = () => {
      if (electionMode !== "heartbeat" || role !== "leader" || closed) return;
      try {
        if (typeof localStorage === "undefined") return;
        localStorage.setItem(leaseKey, JSON.stringify({
          id: tabId,
          ep: epoch,
          exp: Date.now() + LEASE_TTL_MS,
        }));
      } catch {}
    };

    const clearLease = () => {
      try {
        if (typeof localStorage === "undefined") return;
        const cur = readLease();
        if (cur && cur.id === tabId) localStorage.removeItem(leaseKey);
      } catch {}
    };

    const currentEtags = () => {
      let raw = null;
      try { raw = getEtags(); } catch {}
      const out = Object.create(null);
      if (raw && typeof raw === "object") {
        for (const k of Object.keys(raw)) {
          if (typeof raw[k] === "string" && raw[k]) out[k] = raw[k];
        }
      }
      return out;
    };

    const isSlimPayload = (evType, data) => {
      if (evType !== "super" || typeof data !== "string") return false;
      return data.includes("_unchanged") || data.includes('"topics_patch"');
    };

    const emitLocal = (type, evObj) => {
      if (closed) return;
      const set = listeners.get(type);
      if (!set || !set.size) return;
      for (const fn of [...set]) {
        if (closed) return;
        try { fn(evObj); } catch {}
      }
    };

    const fireOpen = () => {
      if (closed) return;
      readyState = OPEN;
      lastActivityAt = Date.now();
      clearHandoverTimer();
      try { handle.onopen?.({ type: "open" }); } catch {}
    };

    const fireError = (nextReadyState) => {
      if (closed) return;
      readyState = typeof nextReadyState === "number" ? nextReadyState : CONNECTING;
      try { handle.onerror?.({ type: "error" }); } catch {}
    };

    const clearProbeTimer = () => {
      if (probeTimer) { clearTimeout(probeTimer); probeTimer = 0; }
      if (initProbeTimer) { clearTimeout(initProbeTimer); initProbeTimer = 0; }
      pendingProbeId = "";
    };

    const clearClaimTimer = () => {
      if (claimTimer) { clearTimeout(claimTimer); claimTimer = 0; }
      claiming = false;
      bestClaim = null;
    };

    const clearHandoverTimer = () => {
      if (handoverTimer) { clearTimeout(handoverTimer); handoverTimer = 0; }
    };

    const stopHbTimer = () => {
      if (hbTimer) { clearInterval(hbTimer); hbTimer = 0; }
    };

    const closeNativeES = () => {
      if (!es) return;
      const cur = es;
      es = null;
      try { cur.onopen = null; cur.onerror = null; cur.close(); } catch {}
    };

    const releaseLock = () => {
      if (!releaseLockFn) return;
      const fn = releaseLockFn;
      releaseLockFn = null;
      try { fn(); } catch {}
    };

    const postHeartbeat = () => {
      if (closed || role !== "leader") return;
      writeLease();
      safePost({
        t: "hb",
        id: tabId,
        ep: epoch,
        rs: readyState,
        act: lastActivityAt,
        etags: currentEtags(),
      });
    };

    const compareLeaderRank = (epA, idA, epB, idB) => {
      if (epA !== epB) return epA > epB ? 1 : -1;
      if (idA === idB) return 0;
      return idA < idB ? 1 : -1;
    };

    const compareClaimRank = (a, b) => {
      if (a.vis !== b.vis) return a.vis > b.vis ? 1 : -1;
      if (a.ts !== b.ts) return a.ts < b.ts ? 1 : -1;
      if (a.id === b.id) return 0;
      return a.id < b.id ? 1 : -1;
    };

    const seedPrevEtagsFromUrl = (url) => {
      prevEtags = Object.create(null);
      try {
        const qIdx = String(url || "").indexOf("?");
        if (qIdx >= 0) {
          const params = new URLSearchParams(String(url).slice(qIdx + 1));
          const se = params.get("super_etag");
          const st = params.get("state_etag");
          if (se) prevEtags.super = se;
          if (st) prevEtags.state = st;
        }
      } catch {}
    };

    const openLeaderES = () => {
      if (closed || role !== "leader") return;
      closeNativeES();
      const url = buildUrl();
      seedPrevEtagsFromUrl(url);
      lastRaw = Object.create(null);
      readyState = CONNECTING;
      const cur = new EventSource(url);
      es = cur;
      readyState = typeof cur.readyState === "number" ? cur.readyState : CONNECTING;

      for (const evType of eventTypes) {
        cur.addEventListener(evType, (e) => {
          if (closed || role !== "leader" || es !== cur) return;
          lastActivityAt = Date.now();
          const data = typeof e?.data === "string" ? e.data : "";
          const lid = e?.lastEventId ? String(e.lastEventId) : "";
          const prev = prevEtags[evType] || "";
          const slim = isSlimPayload(evType, data);
          if (evType !== "ping") {
            lastRaw[evType] = { data, lid, slim };
            if (lid) prevEtags[evType] = lid;
          }
          const seq = ++eventSeq;
          // Apply locally first so Leader's state is authoritative before any sync-req arrives.
          emitLocal(evType, { type: evType, data, lastEventId: lid });
          safePost({
            t: "ev",
            id: tabId,
            ep: epoch,
            seq,
            ev: evType,
            data,
            lid,
            prev,
            slim,
          });
        });
      }

      cur.onopen = () => {
        if (closed || role !== "leader" || es !== cur) return;
        fireOpen();
        safePost({ t: "status", id: tabId, ep: epoch, rs: OPEN, kind: "open", act: lastActivityAt, etags: currentEtags() });
        postHeartbeat();
      };

      cur.onerror = () => {
        if (closed || role !== "leader" || es !== cur) return;
        const rs = typeof cur.readyState === "number" ? cur.readyState : CONNECTING;
        fireError(rs);
        safePost({
          t: "status",
          id: tabId,
          ep: epoch,
          rs,
          kind: rs === CLOSED ? "closed" : "error",
        });
      };

      if (cur.readyState === OPEN) {
        // Fake/sync EventSources may already be OPEN right after construction.
        lastActivityAt = Date.now();
      }
    };

    const stepDownToFollower = (newLeaderId, newLeaderEpoch, leaderRs) => {
      if (closed) return;
      const wasLeader = role === "leader";
      clearClaimTimer();
      clearProbeTimer();
      stopHbTimer();
      closeNativeES();
      if (wasLeader) {
        clearLease();
        releaseLock();
      }
      role = "follower";
      leaderId = newLeaderId || "";
      leaderEpoch = newLeaderEpoch || 0;
      if (newLeaderEpoch > knownEpoch) knownEpoch = newLeaderEpoch;
      lastLeaderContactAt = Date.now();
      clearHandoverTimer();
      if (leaderRs === OPEN && readyState !== OPEN) {
        fireOpen();
      } else if (typeof leaderRs === "number") {
        readyState = leaderRs;
      }
      if (electionMode === "locks" && !lockWaitActive) {
        enqueueWebLock(false);
      }
    };

    const becomeLeader = () => {
      if (closed) {
        releaseLock();
        return;
      }
      clearClaimTimer();
      clearProbeTimer();
      clearHandoverTimer();
      role = "leader";
      knownEpoch = Math.max(knownEpoch, Date.now()) + 1;
      epoch = knownEpoch;
      eventSeq = 0;
      leaderId = tabId;
      leaderEpoch = epoch;
      lastLeaderContactAt = Date.now();
      openLeaderES();
      postHeartbeat();
      stopHbTimer();
      hbTimer = setInterval(postHeartbeat, electionMode === "locks" ? LOCK_HB_MS : FALLBACK_HB_MS);
    };

    const requestSyncFromLeader = (force = false) => {
      if (closed || role !== "follower") return;
      const now = Date.now();
      if (!force && syncInFlightAt > 0 && (now - syncInFlightAt) < 400) return;
      syncInFlightAt = now;
      safePost({
        t: "sync-req",
        from: tabId,
        etags: currentEtags(),
        force: !!force,
      });
    };

    const handleSyncRequest = (msg) => {
      if (closed || role !== "leader" || !msg || !msg.from || msg.from === tabId) return;
      lastPeerSeenAt = Date.now();
      const reqEtags = msg.etags && typeof msg.etags === "object" ? msg.etags : {};
      const myEtags = currentEtags();
      const snapshots = [];
      let needRest = false;

      for (const evType of eventTypes) {
        if (evType === "ping") continue;
        const rec = lastRaw[evType];
        const curEtag = (rec && rec.lid) || myEtags[evType] || "";
        const peerEtag = typeof reqEtags[evType] === "string" ? reqEtags[evType] : "";
        const needsUpdate = !!msg.force || (curEtag ? peerEtag !== curEtag : !!rec);
        if (!needsUpdate) continue;
        if (rec && typeof rec.data === "string" && rec.data) {
          let payload = rec.data;
          let full = !rec.slim;
          if (rec.slim && expandSnapshot) {
            try {
              const expanded = expandSnapshot(evType, rec.data);
              if (typeof expanded === "string" && expanded) {
                payload = expanded;
                full = true;
              }
            } catch {}
          }
          if (full) {
            snapshots.push({ ev: evType, data: payload, lid: rec.lid || curEtag, full: true });
          } else {
            needRest = true;
          }
        } else if (curEtag && peerEtag !== curEtag) {
          needRest = true;
        }
      }

      safePost({
        t: "sync-res",
        id: tabId,
        ep: epoch,
        to: msg.from,
        rs: readyState,
        act: lastActivityAt,
        snapshots,
        needRest,
      });
    };

    const triggerTakeover = () => {
      if (closed || role === "leader") return;
      if (electionMode === "locks" && hasWebLocks()) {
        if (lockRetryActive) return;
        lockRetryActive = true;
        enqueueWebLock(true);
      } else {
        startHeartbeatElection();
      }
    };

    const probeLeader = (optsProbe = {}) => {
      if (closed || role !== "follower") return;
      if (probeTimer) return;
      const reqId = `${tabId}:${Date.now().toString(36)}:${Math.random().toString(36).slice(2, 6)}`;
      pendingProbeId = reqId;
      safePost({ t: "ping", from: tabId, reqId, vis: isHidden() ? 0 : 1 });
      probeTimer = setTimeout(() => {
        probeTimer = 0;
        if (closed || role !== "follower" || pendingProbeId !== reqId) return;
        pendingProbeId = "";
        if (optsProbe.onTimeout) {
          try { optsProbe.onTimeout(); } catch {}
        }
        triggerTakeover();
      }, PROBE_WAIT_MS + probeJitterMs);
    };

    const startHeartbeatElection = () => {
      if (closed || role === "leader" || claiming) return;
      claiming = true;
      const mine = { id: tabId, vis: isHidden() ? 0 : 1, ts: bornAt };
      bestClaim = mine;
      safePost({ t: "claim", id: mine.id, vis: mine.vis, ts: mine.ts });
      claimTimer = setTimeout(() => {
        claimTimer = 0;
        const winner = bestClaim;
        claiming = false;
        bestClaim = null;
        if (closed || role === "leader") return;
        if (winner && winner.id === tabId) {
          becomeLeader();
        } else {
          role = "follower";
          lastLeaderContactAt = Date.now();
        }
      }, CLAIM_WAIT_MS);
    };

    const switchToHeartbeatMode = () => {
      if (closed) return;
      electionMode = "heartbeat";
      lockWaitActive = false;
      lockRetryActive = false;
      const lease = readLease();
      if (lease && lease.id !== tabId && typeof lease.exp === "number" && lease.exp > Date.now()) {
        role = "follower";
        leaderId = lease.id;
        leaderEpoch = Number(lease.ep) || 0;
        lastLeaderContactAt = Date.now();
        probeLeader();
        return;
      }
      startHeartbeatElection();
    };

    const enqueueWebLock = (steal) => {
      if (closed) return;
      if (!hasWebLocks()) {
        switchToHeartbeatMode();
        return;
      }
      if (!steal) lockWaitActive = true;
      const lockOpts = steal ? { mode: "exclusive", steal: true } : { mode: "exclusive" };
      let req;
      try {
        req = navigator.locks.request(lockName, lockOpts, () => {
          if (!steal) lockWaitActive = false;
          lockRetryActive = false;
          if (closed) return;
          return new Promise((resolve) => {
            releaseLockFn = resolve;
            becomeLeader();
          });
        });
      } catch {
        if (!steal) lockWaitActive = false;
        lockRetryActive = false;
        switchToHeartbeatMode();
        return;
      }
      if (req && typeof req.catch === "function") {
        req.catch(() => {
          if (!steal) lockWaitActive = false;
          lockRetryActive = false;
          if (!closed && role !== "leader") {
            switchToHeartbeatMode();
          }
        });
      }
    };

    const ensureWatchdog = () => {
      if (watchTimer) return;
      watchTimer = setInterval(() => {
        if (closed || role !== "follower") return;
        if (isHidden()) return;
        const silentMs = electionMode === "locks" ? LOCK_SILENT_MS : FALLBACK_SILENT_MS;
        if (Date.now() - lastLeaderContactAt > silentMs) {
          probeLeader();
        }
      }, WATCH_MS);
    };

    const maybeSyncIfBehind = (leaderEtags) => {
      if (!leaderEtags || typeof leaderEtags !== "object") return;
      const mine = currentEtags();
      for (const k of Object.keys(leaderEtags)) {
        if (leaderEtags[k] && mine[k] !== leaderEtags[k]) {
          requestSyncFromLeader(false);
          return;
        }
      }
    };

    bc.onmessage = (event) => {
      if (closed) return;
      const msg = event && event.data;
      if (!msg || typeof msg !== "object" || msg.id === tabId) return;
      const now = Date.now();

      switch (msg.t) {
        case "hb": {
          const ep = Number(msg.ep) || 0;
          if (ep > knownEpoch) knownEpoch = ep;
          if (role === "leader") {
            if (compareLeaderRank(ep, String(msg.id || ""), epoch, tabId) > 0) {
              stepDownToFollower(String(msg.id || ""), ep, msg.rs);
              maybeSyncIfBehind(msg.etags);
            } else {
              postHeartbeat();
            }
            return;
          }
          clearClaimTimer();
          clearProbeTimer();
          clearHandoverTimer();
          const changedLeader = leaderId !== msg.id || leaderEpoch !== ep;
          role = "follower";
          leaderId = String(msg.id || "");
          leaderEpoch = ep;
          lastLeaderContactAt = now;
          if (typeof msg.act === "number" && msg.act > lastActivityAt) lastActivityAt = msg.act;
          if (msg.rs === OPEN && readyState !== OPEN) {
            fireOpen();
          } else if (typeof msg.rs === "number") {
            readyState = msg.rs;
          }
          if (changedLeader) maybeSyncIfBehind(msg.etags);
          return;
        }

        case "ev": {
          const ep = Number(msg.ep) || 0;
          if (ep > knownEpoch) knownEpoch = ep;
          if (role === "leader") {
            if (compareLeaderRank(ep, String(msg.id || ""), epoch, tabId) > 0) {
              stepDownToFollower(String(msg.id || ""), ep, OPEN);
            } else {
              return;
            }
          }
          if (role !== "follower") role = "follower";
          clearClaimTimer();
          clearProbeTimer();
          clearHandoverTimer();
          leaderId = String(msg.id || "");
          leaderEpoch = ep;
          lastLeaderContactAt = now;
          lastActivityAt = now;
          if (readyState !== OPEN) fireOpen();

          const evType = String(msg.ev || "");
          const data = typeof msg.data === "string" ? msg.data : "";
          const lid = typeof msg.lid === "string" ? msg.lid : "";
          if (evType === "super" && msg.slim) {
            const mine = currentEtags().super || "";
            const prev = typeof msg.prev === "string" ? msg.prev : "";
            if (!mine || !prev || mine !== prev) {
              requestSyncFromLeader(true);
              return;
            }
          }
          emitLocal(evType, { type: evType, data, lastEventId: lid });
          return;
        }

        case "status": {
          const ep = Number(msg.ep) || 0;
          if (ep > knownEpoch) knownEpoch = ep;
          if (role === "leader") return;
          if (leaderId && msg.id !== leaderId && ep < leaderEpoch) return;
          role = "follower";
          leaderId = String(msg.id || "");
          leaderEpoch = ep;
          lastLeaderContactAt = now;
          clearHandoverTimer();
          if (msg.kind === "open") {
            if (typeof msg.act === "number" && msg.act > lastActivityAt) lastActivityAt = msg.act;
            if (readyState !== OPEN) fireOpen();
            maybeSyncIfBehind(msg.etags);
          } else if (msg.kind === "error" || msg.kind === "closed") {
            fireError(typeof msg.rs === "number" ? msg.rs : (msg.kind === "closed" ? CLOSED : CONNECTING));
            if (msg.kind === "closed" && !isHidden()) {
              safePost({ t: "reconnect-req", from: tabId, force: false });
            }
          }
          return;
        }

        case "bye": {
          if (role === "leader") return;
          if (leaderId && msg.id !== leaderId) return;
          leaderId = "";
          clearProbeTimer();
          // Keep current readyState during fast handover so Followers never flash offline.
          clearHandoverTimer();
          handoverTimer = setTimeout(() => {
            handoverTimer = 0;
            if (closed || role === "leader" || leaderId) return;
            fireError(CONNECTING);
          }, HANDOVER_GRACE_MS);
          if (electionMode === "heartbeat") {
            startHeartbeatElection();
          }
          return;
        }

        case "ping": {
          if (role !== "leader") return;
          lastPeerSeenAt = now;
          safePost({
            t: "pong",
            id: tabId,
            ep: epoch,
            to: msg.from,
            reqId: msg.reqId,
            rs: readyState,
            act: lastActivityAt,
            etags: currentEtags(),
          });
          return;
        }

        case "pong": {
          if (msg.to && msg.to !== tabId) return;
          const ep = Number(msg.ep) || 0;
          if (ep > knownEpoch) knownEpoch = ep;
          if (role === "leader") return;
          clearProbeTimer();
          clearClaimTimer();
          clearHandoverTimer();
          role = "follower";
          leaderId = String(msg.id || "");
          leaderEpoch = ep;
          lastLeaderContactAt = now;
          if (typeof msg.act === "number" && msg.act > lastActivityAt) lastActivityAt = msg.act;
          if (msg.rs === OPEN && readyState !== OPEN) {
            fireOpen();
          } else if (typeof msg.rs === "number") {
            readyState = msg.rs;
            if (msg.rs === OPEN && typeof msg.act === "number" && (now - msg.act) < 25000) {
              emitLocal("ping", { type: "ping", data: "{}", lastEventId: "" });
            }
          }
          maybeSyncIfBehind(msg.etags);
          return;
        }

        case "sync-req": {
          handleSyncRequest(msg);
          return;
        }

        case "sync-res": {
          if (msg.to !== tabId || role !== "follower") return;
          syncInFlightAt = 0;
          lastLeaderContactAt = now;
          if (typeof msg.act === "number" && msg.act > lastActivityAt) lastActivityAt = msg.act;
          if (msg.rs === OPEN && readyState !== OPEN) fireOpen();
          const mine = currentEtags();
          if (Array.isArray(msg.snapshots)) {
            for (const snap of msg.snapshots) {
              if (!snap || typeof snap.data !== "string" || !snap.ev) continue;
              const lid = typeof snap.lid === "string" ? snap.lid : "";
              if (lid && mine[snap.ev] === lid && snap.ev !== "quota") continue;
              emitLocal(snap.ev, { type: snap.ev, data: snap.data, lastEventId: lid });
            }
          }
          if (msg.needRest && onNeedResync) {
            try { onNeedResync("sse-sync"); } catch {}
          }
          return;
        }

        case "reconnect-req": {
          if (role !== "leader") return;
          lastPeerSeenAt = now;
          if (msg.force || !es || es.readyState === CLOSED) {
            if ((now - lastForceReconnectAt) >= FORCE_DEBOUNCE_MS || !es || es.readyState === CLOSED) {
              lastForceReconnectAt = now;
              openLeaderES();
            }
          } else {
            postHeartbeat();
          }
          return;
        }

        case "claim": {
          if (electionMode !== "heartbeat") return;
          if (role === "leader") {
            postHeartbeat();
            return;
          }
          if (!claiming) return;
          const cand = {
            id: String(msg.id || ""),
            vis: Number(msg.vis) ? 1 : 0,
            ts: Number(msg.ts) || now,
          };
          if (bestClaim && compareClaimRank(cand, bestClaim) > 0) {
            bestClaim = cand;
          }
          return;
        }
      }
    };

    const onFreeze = () => {
      if (closed) return;
      if (role === "leader") {
        // Release leadership immediately so surviving tabs take over in milliseconds
        // instead of waiting on a frozen/discarding document.
        const ep = epoch;
        stopHbTimer();
        closeNativeES();
        clearLease();
        safePost({ t: "bye", id: tabId, ep });
        role = "follower";
        leaderId = "";
        releaseLock();
      }
    };

    const onResume = () => {
      if (closed || role === "leader") return;
      if (electionMode === "locks" && !lockWaitActive) {
        enqueueWebLock(false);
      }
      if (role === "follower") probeLeader();
    };

    const bindLifecycle = typeof document !== "undefined" && typeof document.addEventListener === "function";
    if (bindLifecycle) {
      try { document.addEventListener("freeze", onFreeze); } catch {}
      try { document.addEventListener("resume", onResume); } catch {}
    }

    const handle = {
      _isShared: true,
      get isClosed() { return closed; },
      get tabId() { return tabId; },
      get role() { return role; },
      get isLeader() { return role === "leader"; },
      get isSharedFollower() { return role === "follower"; },
      get electionMode() { return electionMode; },
      get hasPeers() { return lastPeerSeenAt > 0 && (Date.now() - lastPeerSeenAt) < 60000; },
      get readyState() { return closed ? CLOSED : readyState; },
      get lastActivityAt() { return lastActivityAt; },
      onopen: null,
      onerror: null,
      addEventListener(type, fn) {
        if (!type || typeof fn !== "function") return;
        let set = listeners.get(type);
        if (!set) { set = new Set(); listeners.set(type, set); }
        set.add(fn);
      },
      removeEventListener(type, fn) {
        listeners.get(type)?.delete(fn);
      },
      probeLeader() {
        if (closed) return;
        if (role === "leader") {
          if (!es || es.readyState === CLOSED) openLeaderES();
          else postHeartbeat();
          return;
        }
        if (role === "follower") probeLeader();
      },
      requestSync(force = false) {
        if (closed || role !== "follower") return;
        requestSyncFromLeader(!!force);
      },
      forceReconnect() {
        if (closed) return;
        const now = Date.now();
        if (role === "leader") {
          if ((now - lastForceReconnectAt) < FORCE_DEBOUNCE_MS && es && es.readyState === OPEN) return;
          lastForceReconnectAt = now;
          openLeaderES();
          return;
        }
        if (role === "follower") {
          safePost({ t: "reconnect-req", from: tabId, force: true });
          probeLeader();
        }
      },
      close() {
        if (closed) return;
        const wasLeader = role === "leader";
        const ep = epoch;
        closed = true;
        role = "closed";
        readyState = CLOSED;
        clearClaimTimer();
        clearProbeTimer();
        clearHandoverTimer();
        stopHbTimer();
        if (watchTimer) { clearInterval(watchTimer); watchTimer = 0; }
        if (bindLifecycle) {
          try { document.removeEventListener("freeze", onFreeze); } catch {}
          try { document.removeEventListener("resume", onResume); } catch {}
        }
        closeNativeES();
        if (wasLeader) {
          clearLease();
          try { bc?.postMessage({ t: "bye", id: tabId, ep }); } catch {}
          releaseLock();
        }
        if (bc) {
          try { bc.onmessage = null; bc.close(); } catch {}
          bc = null;
        }
        listeners.clear();
        handle.onopen = null;
        handle.onerror = null;
      },
    };

    ensureWatchdog();
    const start = () => {
      if (closed) return;
      if (electionMode === "locks") {
        role = "follower";
        enqueueWebLock(false);
        // Fast-path sync when joining a browser that already has an OPEN Leader:
        // avoid waiting up to LOCK_HB_MS (8s) for the next periodic heartbeat.
        initProbeTimer = setTimeout(() => {
          initProbeTimer = 0;
          if (!closed && role === "follower" && !leaderId) {
            probeLeader();
          }
        }, 25);
      } else {
        switchToHeartbeatMode();
      }
    };
    if (typeof queueMicrotask === "function") queueMicrotask(start);
    else Promise.resolve().then(start);

    return handle;
  }
