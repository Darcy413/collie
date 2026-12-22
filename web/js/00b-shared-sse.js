  // ───────────────────────────── shared multi-tab SSE transport
  // Shares one same-origin EventSource across tabs so HTTP/1.1's 6-connection
  // per-origin cap is never exhausted.
  //   1. Secure origins: navigator.locks (+ AbortSignal) + BroadcastChannel.
  //   2. Non-secure LAN HTTP: BroadcastChannel lease + deterministic claim.
  //   3. Fallback (no BroadcastChannel / demo mode): native EventSource.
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
    const leaseKey = "collie.sse.lease.v1." + channelKey;

    const ES = typeof EventSource === "function" ? EventSource : null;
    const CONNECTING = typeof ES?.CONNECTING === "number" ? ES.CONNECTING : 0;
    const OPEN = typeof ES?.OPEN === "number" ? ES.OPEN : 1;
    const CLOSED = typeof ES?.CLOSED === "number" ? ES.CLOSED : 2;

    if ((typeof window !== "undefined" && window.__collieDemo) || typeof BroadcastChannel !== "function") {
      return new EventSource(buildUrl());
    }

    let bc = null;
    try { bc = new BroadcastChannel(channelName); } catch { return new EventSource(buildUrl()); }

    const tabId = `${Date.now().toString(36)}-${(++_sharedSseInstSeq).toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
    const bornAt = Date.now();
    // Deterministic 0..250ms stagger avoids simultaneous steal storms on freeze.
    let hash = 0;
    for (let i = 0; i < tabId.length; i++) hash = (hash * 31 + tabId.charCodeAt(i)) & 0x7fffffff;
    const probeJitterMs = (hash % 6) * 50;

    const hasWebLocks = () => (
      typeof navigator !== "undefined" && !!navigator.locks &&
      typeof navigator.locks.request === "function" &&
      (typeof window === "undefined" || window.isSecureContext !== false)
    );
    const isHidden = () => (typeof document !== "undefined" && !!document.hidden);

    const LOCK_HB_MS = 8000, FALLBACK_HB_MS = 1500, LEASE_TTL_MS = 4500;
    const CLAIM_WAIT_MS = 140, PROBE_WAIT_MS = 1000, WATCH_MS = 1000;
    const LOCK_SILENT_MS = 22000, FALLBACK_SILENT_MS = 4000;
    const HANDOVER_GRACE_MS = 2500, FORCE_DEBOUNCE_MS = 1000;
    const SLIM_SUPER_RE = /"(?:pinned|workers|entries|topics|threads|ended_worker_index)_unchanged"\s*:\s*true|"(?:topics|workers)_patch"\s*:/;

    let closed = false, leader = false, stealing = false;
    let mode = hasWebLocks() ? "locks" : "heartbeat";
    let readyState = CONNECTING, epoch = 0, leaderId = "";
    let lastContactAt = bornAt, lastActivityAt = bornAt, lastReconnectAt = 0, syncAt = 0;
    let lockAbort = null, releaseLock = null, bestClaim = null, es = null;
    let hbTimer = 0, watchTimer = 0, claimTimer = 0, probeTimer = 0, handoverTimer = 0;
    let prevEtags = Object.create(null), lastRaw = Object.create(null);
    const listeners = new Map();

    const safePost = (msg) => {
      if (closed || !bc) return;
      try { bc.postMessage(msg); } catch {}
    };
    const readLease = () => {
      try {
        const p = typeof localStorage !== "undefined" ? JSON.parse(localStorage.getItem(leaseKey) || "null") : null;
        return p && typeof p === "object" && p.id ? p : null;
      } catch { return null; }
    };
    const writeLease = () => {
      if (mode !== "heartbeat" || !leader || closed || typeof localStorage === "undefined") return;
      try { localStorage.setItem(leaseKey, JSON.stringify({ id: tabId, ep: epoch, exp: Date.now() + LEASE_TTL_MS })); } catch {}
    };
    const clearLease = () => {
      try {
        if (typeof localStorage !== "undefined" && readLease()?.id === tabId) localStorage.removeItem(leaseKey);
      } catch {}
    };
    const currentEtags = () => {
      let raw = null;
      try { raw = getEtags(); } catch {}
      const out = Object.create(null);
      if (raw && typeof raw === "object") {
        for (const k of Object.keys(raw)) if (typeof raw[k] === "string" && raw[k]) out[k] = raw[k];
      }
      return out;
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
    const clearWaitTimers = () => {
      if (probeTimer) { clearTimeout(probeTimer); probeTimer = 0; }
      if (claimTimer) { clearTimeout(claimTimer); claimTimer = 0; }
      if (handoverTimer) { clearTimeout(handoverTimer); handoverTimer = 0; }
      bestClaim = null;
    };
    const closeNativeES = () => {
      if (!es) return;
      const cur = es;
      es = null;
      try { cur.onopen = null; cur.onerror = null; cur.close(); } catch {}
    };
    const abortLockWait = () => {
      if (!lockAbort) return;
      const ac = lockAbort;
      lockAbort = null;
      try { ac.abort(); } catch {}
    };
    const dropHeldLock = () => {
      if (!releaseLock) return;
      const fn = releaseLock;
      releaseLock = null;
      try { fn(); } catch {}
    };
    const releaseLeadership = (sendBye) => {
      if (hbTimer) { clearInterval(hbTimer); hbTimer = 0; }
      closeNativeES();
      if (!leader) return;
      const ep = epoch;
      leader = false;
      clearLease();
      if (sendBye) try { bc?.postMessage({ t: "bye", id: tabId, ep }); } catch {}
      dropHeldLock();
    };
    const fireOpen = () => {
      if (closed) return;
      readyState = OPEN;
      lastActivityAt = Date.now();
      if (handoverTimer) { clearTimeout(handoverTimer); handoverTimer = 0; }
      try { handle.onopen?.({ type: "open" }); } catch {}
    };
    const fireError = (nextRs) => {
      if (closed) return;
      readyState = typeof nextRs === "number" ? nextRs : CONNECTING;
      try { handle.onerror?.({ type: "error" }); } catch {}
    };
    const postHeartbeat = () => {
      if (closed || !leader) return;
      writeLease();
      safePost({ t: "hb", id: tabId, ep: epoch, rs: readyState, act: lastActivityAt, etags: currentEtags() });
    };
    const compareRank = (epA, idA, epB, idB) => (
      epA !== epB ? (epA > epB ? 1 : -1) : (idA === idB ? 0 : (idA < idB ? 1 : -1))
    );
    const compareClaim = (a, b) => (
      a.vis !== b.vis ? (a.vis > b.vis ? 1 : -1)
        : a.ts !== b.ts ? (a.ts < b.ts ? 1 : -1)
        : (a.id === b.id ? 0 : (a.id < b.id ? 1 : -1))
    );

    const openLeaderES = () => {
      if (closed || !leader) return;
      closeNativeES();
      const url = buildUrl();
      prevEtags = Object.create(null);
      try {
        const q = String(url || "").indexOf("?");
        if (q >= 0) {
          const p = new URLSearchParams(String(url).slice(q + 1));
          if (p.get("super_etag")) prevEtags.super = p.get("super_etag");
          if (p.get("state_etag")) prevEtags.state = p.get("state_etag");
        }
      } catch {}
      const curTags = currentEtags();
      const keptRaw = Object.create(null);
      for (const k of Object.keys(lastRaw)) {
        if (curTags[k] && lastRaw[k]?.lid === curTags[k]) keptRaw[k] = lastRaw[k];
      }
      lastRaw = keptRaw;
      const cur = new EventSource(url);
      es = cur;
      readyState = typeof cur.readyState === "number" ? cur.readyState : CONNECTING;

      for (const evType of eventTypes) {
        cur.addEventListener(evType, (e) => {
          if (closed || !leader || es !== cur) return;
          lastActivityAt = Date.now();
          const data = typeof e?.data === "string" ? e.data : "";
          const rawLid = (evType !== "quota" && e?.lastEventId) ? String(e.lastEventId) : "";
          const prev = prevEtags[evType] || "";
          const slim = evType === "super" && SLIM_SUPER_RE.test(data);
          // Apply locally first so Leader's state is authoritative before any sync-req.
          emitLocal(evType, { type: evType, data, lastEventId: rawLid });
          const lid = rawLid || currentEtags()[evType] || "";
          if (evType !== "ping") {
            lastRaw[evType] = { data, lid, slim };
            if (lid) prevEtags[evType] = lid;
          }
          safePost({ t: "ev", id: tabId, ep: epoch, ev: evType, data, lid, prev, slim });
        });
      }
      cur.onopen = () => {
        if (closed || !leader || es !== cur) return;
        fireOpen();
        postHeartbeat();
      };
      cur.onerror = () => {
        if (closed || !leader || es !== cur) return;
        const rs = typeof cur.readyState === "number" ? cur.readyState : CONNECTING;
        fireError(rs);
        safePost({ t: "err", id: tabId, ep: epoch, rs });
      };
    };

    const stepDown = (newLeaderId, newEpoch, leaderRs) => {
      if (closed) return;
      clearWaitTimers();
      releaseLeadership(false);
      leaderId = newLeaderId || "";
      if (newEpoch > epoch) epoch = newEpoch;
      lastContactAt = Date.now();
      if (leaderRs === OPEN && readyState !== OPEN) fireOpen();
      else if (typeof leaderRs === "number") readyState = leaderRs;
      if (mode === "locks") requestWebLock(false);
    };

    const becomeLeader = () => {
      if (closed) { dropHeldLock(); return; }
      clearWaitTimers();
      leader = true;
      epoch = Math.max(epoch, Date.now()) + 1;
      leaderId = tabId;
      lastContactAt = Date.now();
      openLeaderES();
      postHeartbeat();
      if (hbTimer) clearInterval(hbTimer);
      hbTimer = setInterval(postHeartbeat, mode === "locks" ? LOCK_HB_MS : FALLBACK_HB_MS);
    };

    const requestSync = (force = false) => {
      if (closed || leader) return;
      const now = Date.now();
      if (!force && syncAt > 0 && (now - syncAt) < 400) return;
      syncAt = now;
      safePost({ t: "sync-req", from: tabId, etags: currentEtags(), force: !!force });
    };

    const maybeSyncIfBehind = (leaderEtags) => {
      if (!leaderEtags || typeof leaderEtags !== "object") return;
      const mine = currentEtags();
      for (const k of Object.keys(leaderEtags)) {
        if (leaderEtags[k] && mine[k] !== leaderEtags[k]) { requestSync(false); return; }
      }
    };

    const handleSyncRequest = (msg) => {
      if (closed || !leader || !msg?.from || msg.from === tabId) return;
      const reqEtags = msg.etags && typeof msg.etags === "object" ? msg.etags : {};
      const myEtags = currentEtags();
      const snapshots = [];
      let needRest = false;
      for (const evType of eventTypes) {
        if (evType === "ping") continue;
        const rec = lastRaw[evType];
        const myEtag = myEtags[evType] || "";
        const recEtag = rec?.lid || "";
        const curEtag = myEtag || recEtag;
        const peerEtag = typeof reqEtags[evType] === "string" ? reqEtags[evType] : "";
        if (!msg.force && (curEtag ? peerEtag === curEtag : !rec)) continue;
        const recFresh = !!(rec?.data && (!myEtag || (recEtag && recEtag === myEtag)));
        if (recFresh) {
          let payload = rec.data, full = !rec.slim;
          if (rec.slim && expandSnapshot) {
            try {
              const expanded = expandSnapshot(evType, rec.data, curEtag);
              if (typeof expanded === "string" && expanded) { payload = expanded; full = true; }
            } catch {}
          }
          if (full) snapshots.push({ ev: evType, data: payload, lid: curEtag });
          else needRest = true;
        } else if (curEtag && peerEtag !== curEtag) {
          needRest = true;
        }
      }
      safePost({ t: "sync-res", id: tabId, ep: epoch, to: msg.from, rs: readyState, act: lastActivityAt, snapshots, needRest });
    };

    const startClaim = () => {
      if (closed || leader || bestClaim) return;
      const mine = { id: tabId, vis: isHidden() ? 0 : 1, ts: bornAt };
      bestClaim = mine;
      safePost({ t: "claim", ...mine });
      claimTimer = setTimeout(() => {
        claimTimer = 0;
        const winner = bestClaim;
        bestClaim = null;
        if (closed || leader) return;
        if (winner?.id === tabId) becomeLeader();
        else lastContactAt = Date.now();
      }, CLAIM_WAIT_MS);
    };

    const probeLeader = () => {
      if (closed || leader || probeTimer || bestClaim) return;
      safePost({ t: "ping", from: tabId });
      probeTimer = setTimeout(() => {
        probeTimer = 0;
        if (closed || leader) return;
        // Only a visible tab may steal a frozen Web Lock; normal close/crash
        // releases the lock automatically to the next queued tab.
        if (mode === "locks" && hasWebLocks()) {
          if (!isHidden()) requestWebLock(true);
        } else {
          startClaim();
        }
      }, PROBE_WAIT_MS + probeJitterMs);
    };

    const enterHeartbeatMode = () => {
      if (closed) return;
      mode = "heartbeat";
      abortLockWait();
      stealing = false;
      const lease = readLease();
      if (lease && lease.id !== tabId && typeof lease.exp === "number" && lease.exp > Date.now()) {
        leaderId = lease.id;
        if (Number(lease.ep) > epoch) epoch = Number(lease.ep);
        lastContactAt = Date.now();
        probeLeader();
        return;
      }
      startClaim();
    };

    const requestWebLock = (steal) => {
      if (closed) return;
      if (!hasWebLocks()) { enterHeartbeatMode(); return; }
      if (steal) {
        if (stealing || isHidden()) return;
        stealing = true;
        abortLockWait();
      } else if (lockAbort || leader || stealing) {
        return;
      }
      // Web Locks spec forbids combining `signal` with `steal: true`.
      const ac = (!steal && typeof AbortController === "function") ? new AbortController() : null;
      if (ac) lockAbort = ac;
      const settle = () => {
        if (ac && lockAbort === ac) lockAbort = null;
        if (steal) stealing = false;
      };
      const lockOpts = steal
        ? { mode: "exclusive", steal: true }
        : (ac ? { mode: "exclusive", signal: ac.signal } : { mode: "exclusive" });
      let req;
      try {
        req = navigator.locks.request(channelName, lockOpts, () => {
          settle();
          if (closed) return;
          return new Promise((resolve) => {
            releaseLock = resolve;
            becomeLeader();
          });
        });
      } catch (err) {
        settle();
        if (err?.name !== "AbortError") enterHeartbeatMode();
        return;
      }
      req?.catch?.((err) => {
        settle();
        if (closed) return;
        if (err?.name === "AbortError") {
          // Aborted by close/freeze/steal: stay in locks mode; if our held
          // lock was stolen by another tab, step down immediately.
          if (leader) stepDown("", epoch, readyState);
          return;
        }
        if (!leader) enterHeartbeatMode();
      });
    };

    // Returns 0 if ignored/outranked, 1 if accepted for same leader, 2 if leader changed.
    const adoptLeader = (msg, now, fromEv) => {
      const ep = Number(msg.ep) || 0, id = String(msg.id || ""), wasLeader = leader;
      if (leader) {
        if (compareRank(ep, id, epoch, tabId) > 0) stepDown(id, ep, fromEv ? OPEN : msg.rs);
        else { if (!fromEv) postHeartbeat(); return 0; }
      } else if (leaderId && id !== leaderId && ep < epoch) {
        return 0;
      }
      const changed = wasLeader || leaderId !== id || epoch !== ep;
      clearWaitTimers();
      leaderId = id;
      if (ep > epoch) epoch = ep;
      lastContactAt = now;
      if (fromEv) lastActivityAt = now;
      else if (typeof msg.act === "number" && msg.act > lastActivityAt) lastActivityAt = msg.act;
      const rs = fromEv ? OPEN : msg.rs;
      if (rs === OPEN && readyState !== OPEN) {
        fireOpen();
      } else if (typeof rs === "number") {
        readyState = rs;
        if (!fromEv && rs === OPEN && typeof msg.act === "number" && (now - msg.act) < 30000) {
          emitLocal("ping", { type: "ping", data: "{}", lastEventId: "" });
        }
      }
      return changed ? 2 : 1;
    };

    bc.onmessage = (event) => {
      if (closed) return;
      const msg = event?.data;
      if (!msg || typeof msg !== "object" || msg.id === tabId) return;
      const now = Date.now();

      switch (msg.t) {
        case "hb": {
          const res = adoptLeader(msg, now, false);
          if (res && !leader && (res === 2 || !isHidden())) maybeSyncIfBehind(msg.etags);
          return;
        }
        case "ev": {
          if (!adoptLeader(msg, now, true) || leader) return;
          const evType = String(msg.ev || ""), data = typeof msg.data === "string" ? msg.data : "";
          const lid = typeof msg.lid === "string" ? msg.lid : "";
          if (evType === "super" && msg.slim) {
            const mine = currentEtags().super || "", prev = typeof msg.prev === "string" ? msg.prev : "";
            if (!mine || !prev || mine !== prev) { requestSync(true); return; }
          }
          emitLocal(evType, { type: evType, data, lastEventId: lid });
          if (evType && evType !== "ping") {
            lastRaw[evType] = { data, lid: lid || currentEtags()[evType] || "", slim: !!msg.slim };
          }
          return;
        }
        case "err": {
          const ep = Number(msg.ep) || 0, id = String(msg.id || "");
          if (leader || (leaderId && id !== leaderId && ep < epoch)) return;
          clearWaitTimers();
          leaderId = id;
          if (ep > epoch) epoch = ep;
          lastContactAt = now;
          fireError(typeof msg.rs === "number" ? msg.rs : CONNECTING);
          return;
        }
        case "bye": {
          if (leader || (leaderId && msg.id !== leaderId)) return;
          leaderId = "";
          if (probeTimer) { clearTimeout(probeTimer); probeTimer = 0; }
          // Hold current readyState during fast handover so Followers never flash offline.
          if (handoverTimer) clearTimeout(handoverTimer);
          handoverTimer = setTimeout(() => {
            handoverTimer = 0;
            if (!closed && !leader && !leaderId) fireError(CONNECTING);
          }, HANDOVER_GRACE_MS);
          if (mode === "locks") requestWebLock(false);
          else startClaim();
          return;
        }
        case "ping":
          if (leader) postHeartbeat();
          return;
        case "sync-req":
          handleSyncRequest(msg);
          return;
        case "sync-res": {
          if (msg.to !== tabId || leader) return;
          syncAt = 0;
          if (!adoptLeader(msg, now, false)) return;
          const mine = currentEtags();
          if (Array.isArray(msg.snapshots)) {
            for (const snap of msg.snapshots) {
              if (!snap || typeof snap.data !== "string" || !snap.ev) continue;
              const lid = typeof snap.lid === "string" ? snap.lid : "";
              if (lid && mine[snap.ev] === lid) continue;
              emitLocal(snap.ev, { type: snap.ev, data: snap.data, lastEventId: lid });
              if (snap.ev !== "ping") {
                lastRaw[snap.ev] = { data: snap.data, lid: lid || currentEtags()[snap.ev] || "", slim: false };
              }
            }
          }
          if (msg.needRest && onNeedResync) try { onNeedResync("sse-sync"); } catch {}
          return;
        }
        case "reconnect": {
          if (!leader) return;
          if (!msg.force && es && es.readyState !== CLOSED) { postHeartbeat(); return; }
          if ((now - lastReconnectAt) >= FORCE_DEBOUNCE_MS) {
            lastReconnectAt = now;
            openLeaderES();
          }
          return;
        }
        case "claim": {
          if (mode !== "heartbeat") return;
          if (leader) { postHeartbeat(); return; }
          if (!bestClaim) return;
          const cand = { id: String(msg.id || ""), vis: msg.vis ? 1 : 0, ts: Number(msg.ts) || now };
          const cmp = compareClaim(cand, bestClaim);
          if (cmp > 0) bestClaim = cand;
          else if (cmp < 0 && !msg.re) safePost({ t: "claim", ...bestClaim, re: 1 });
          return;
        }
      }
    };

    const onFreeze = () => {
      if (closed) return;
      clearWaitTimers();
      abortLockWait();
      releaseLeadership(true);
      leaderId = "";
    };
    const onResume = () => {
      if (closed || leader) return;
      if (mode === "locks") requestWebLock(false);
      probeLeader();
    };
    const bindLifecycle = typeof document !== "undefined" && typeof document.addEventListener === "function";
    if (bindLifecycle) {
      try { document.addEventListener("freeze", onFreeze); } catch {}
      try { document.addEventListener("resume", onResume); } catch {}
    }

    const handle = {
      _isShared: true,
      get isClosed() { return closed; },
      get isLeader() { return leader && !closed; },
      get isSharedFollower() { return !leader && !closed; },
      get electionMode() { return mode; },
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
      removeEventListener(type, fn) { listeners.get(type)?.delete(fn); },
      probeLeader() {
        if (closed) return;
        if (leader) { if (!es || es.readyState === CLOSED) openLeaderES(); else postHeartbeat(); return; }
        probeLeader();
      },
      forceReconnect(force = true) {
        if (closed) return;
        const now = Date.now();
        if (leader) {
          if ((now - lastReconnectAt) < FORCE_DEBOUNCE_MS && (!force || (es && es.readyState !== CLOSED))) return;
          if (!force && es && es.readyState !== CLOSED) return;
          lastReconnectAt = now;
          openLeaderES();
          return;
        }
        safePost({ t: "reconnect", from: tabId, force: !!force });
        if (force) probeLeader();
      },
      close() {
        if (closed) return;
        closed = true;
        readyState = CLOSED;
        clearWaitTimers();
        abortLockWait();
        if (watchTimer) { clearInterval(watchTimer); watchTimer = 0; }
        if (bindLifecycle) {
          try { document.removeEventListener("freeze", onFreeze); } catch {}
          try { document.removeEventListener("resume", onResume); } catch {}
        }
        releaseLeadership(true);
        if (bc) { try { bc.onmessage = null; bc.close(); } catch {} bc = null; }
        listeners.clear();
        handle.onopen = null;
        handle.onerror = null;
      },
    };

    watchTimer = setInterval(() => {
      if (closed || leader || isHidden()) return;
      if (Date.now() - lastContactAt > (mode === "locks" ? LOCK_SILENT_MS : FALLBACK_SILENT_MS)) probeLeader();
    }, WATCH_MS);

    const start = () => {
      if (closed) return;
      if (mode === "locks") {
        requestWebLock(false);
        // Fast-path sync when joining an existing OPEN Leader (avoid waiting 8s for hb).
        probeTimer = setTimeout(() => {
          probeTimer = 0;
          if (!closed && !leader && !leaderId) probeLeader();
        }, 25);
      } else {
        enterHeartbeatMode();
      }
    };
    if (typeof queueMicrotask === "function") queueMicrotask(start);
    else Promise.resolve().then(start);

    return handle;
  }
