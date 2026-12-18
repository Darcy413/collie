  $("#super-thread")._loadMore = () => canLoadOlder() && loadOlder();
  {
    const box = $("#super-thread");
    const sc = box?.parentElement;
    let collieResizeW = sc?.clientWidth || 0;
    let collieResizeH = sc?.clientHeight || 0;
    let collieResizeTop = typeof sc?.getBoundingClientRect === "function" ? sc.getBoundingClientRect().top : 0;
    let collieResizeGraceUntil = 0;
    let collieResizeAnchorTimer = 0;
    let collieResizeRestoreRAF = 0;

    const rememberUserPosition = () => {
      collieResizeAnchorTimer = 0;
      if (view !== "collie" || !sc || sc.clientHeight <= 0 || sc.scrollTop < 0) return;
      if (ScrollController.readingPosition && !collieScrolling) return;
      ScrollController.rememberReadingPosition(sc);
    };
    onCollieUserScrollSettled = () => {
      const now = performance.now();
      if (now < ScrollController.progUntil || now < collieResizeGraceUntil) return;
      if (collieResizeAnchorTimer) clearTimeout(collieResizeAnchorTimer);
      rememberUserPosition();
    };

    const restoreObservedGeometry = (viewportChanged, pinScreen = false) => {
      if (view !== "collie" || !sc || sc.clientHeight <= 0 || sc.scrollTop < 0) return false;
      if (isLayoutGliding() || isKbFlipActive() || _inRenderSuper || _collieStreamAnchorDepth > 0) return false;
      if (collieInitialAnchor || activeJump || collieLayoutLock || ScrollController.smoothScrolling || sc._foldRevealDriving) return false;
      if (collieScrolling || collieTouchActive || (!viewportChanged && (vvTransitioning || olderBusy || newerBusy))) return false;

      const restore = ScrollController.activeRestore();
      const focus = viewportChanged && !restore && getActiveInlineFocus();
      if (focus && !focus.inDrawer && focus.scroller === sc) {
        ensureInlineCardVisible(sc, focus.entryId, { instant: true });
        ScrollController.rememberReadingPosition(sc);
        updateSuperJump();
        return true;
      }

      const atBottom = viewportChanged
        ? !anchorWin && ScrollController.isStickyBottom() && !isCollieAutoScrollLocked(box)
        : ScrollController.canFollowContentBottom();
      const reading = ScrollController.readingPosition;
      const snap = restore || (atBottom ? { atBottom: true } : reading?.anchorId ? reading : null);
      const prevTop = sc.scrollTop;
      if (snap) {
        if (!viewportChanged && !restore && snap.atBottom) {
          const overflow = findOverflowProtectedScrollTop(sc, box, null, null, { checkLastCollie: true });
          if (overflow) {
            ScrollController.releaseBottomStick({ cancelRAF: true });
            if (!overflow.stayPut) ScrollController.writeTop(sc, overflow.wantTop, { markMs: 120 });
            ScrollController.rememberReadingPosition(sc);
            updateSuperJump();
            return Math.abs(sc.scrollTop - prevTop) > 0.5;
          }
        }
        ScrollController.restoreGeometry(sc, pinScreen && !restore && !snap.atBottom ? { ...snap, pinScreen: true } : snap);
      } else {
        ScrollController.rememberReadingPosition(sc);
      }
      const moved = Math.abs(sc.scrollTop - prevTop) > 0.5;
      if (viewportChanged || moved) updateSuperJump();
      if (!viewportChanged && moved && snap?.atBottom) {
        captureViewScroll("collie", null, navCur);
        maybeScheduleReadAtBottom();
      }
      return moved;
    };

    const reconcileCollieGeometry = (forceWidth = false) => {
      if (!sc || view !== "collie" || isLayoutGliding() || isKbFlipActive()) return false;
      const w = sc.clientWidth, h = sc.clientHeight;
      if (w <= 0 || h <= 0) return false;
      const top = sc.getBoundingClientRect?.().top ?? collieResizeTop;
      const initializing = !collieResizeW && !collieResizeH;
      const widthChanged = w !== collieResizeW;
      const topShifted = Math.abs(top - collieResizeTop) > 0.5;
      const viewportChanged = forceWidth || widthChanged || h !== collieResizeH || topShifted;
      collieResizeW = w;
      collieResizeH = h;
      collieResizeTop = top;

      if ((initializing || (pendingUnreadAnchorOnVisible && !isMainOverlayBlocked()))
        && !unreadAnchorApplied && chatEntries().length && !activeThreadRoot && !activeJump) {
        renderSuper({ unreadAnchor: true });
        return true;
      }
      if (viewportChanged) collieResizeGraceUntil = performance.now() + 120;
      const restored = restoreObservedGeometry(viewportChanged, topShifted);
      if (!initializing && (forceWidth || widthChanged) && typeof requestAnimationFrame === "function") {
        if (collieResizeRestoreRAF) cancelAnimationFrame(collieResizeRestoreRAF);
        collieResizeRestoreRAF = ScrollController.scheduleFrame(() => {
          collieResizeRestoreRAF = 0;
          // Use the latest anchor if a render or another observer ran in the meantime.
          restoreObservedGeometry(true);
        });
      }
      return restored;
    };
    reanchorCollieOnViewportChange = reconcileCollieGeometry;
    syncCollieResizeBaseline = () => {
      if (!sc || sc.clientHeight <= 0 || view !== "collie") return;
      if (collieResizeRestoreRAF) {
        cancelAnimationFrame(collieResizeRestoreRAF);
        collieResizeRestoreRAF = 0;
      }
      collieResizeW = sc.clientWidth;
      collieResizeH = sc.clientHeight;
      collieResizeTop = sc.getBoundingClientRect?.().top ?? collieResizeTop;
      ScrollController.rememberReadingPosition(sc);
    };
    compensateCollieAsyncAnchor = (targetEl = null) => {
      if (targetEl && targetEl !== box && targetEl !== sc && !box?.contains?.(targetEl) && !targetEl.closest?.("#super-thread")) return false;
      return reconcileCollieGeometry();
    };

    box?.addEventListener("load", (e) => {
      if (e.target?.tagName !== "IMG") return;
      const p = e.target.parentElement?.dataset?.img;
      const inFixedGrid = !!e.target.closest?.(".file-gallery:not(.is-1), .md-gallery:not(.is-1)");
      if (p && e.target.naturalWidth > 0 && e.target.naturalHeight > 0) {
        const w = e.target.naturalWidth, h = e.target.naturalHeight;
        const isNew = !thumbDims.has(p);
        if (isNew) {
          thumbDims.set(p, { w, h });
          invalidateMdCacheForImage(p);
        }
        const stampDims = () => {
          for (const el of document.querySelectorAll(".thumb[data-img] img")) {
            if (el.parentElement?.dataset?.img === p
              && !el.closest?.(".file-gallery:not(.is-1), .md-gallery:not(.is-1)")) {
              syncThumbAspect(el, w, h);
            }
          }
        };
        if (isNew || !e.target.getAttribute?.("width")) {
          if (inFixedGrid || collieInitialAnchor || activeJump) stampDims();
          else withCollieStreamScrollAnchor(box, stampDims);
        }
      }
      if (collieInitialAnchor) applyInitialAnchor();
      else if (!inFixedGrid) reconcileCollieGeometry();
    }, true);
    box?.addEventListener("error", (e) => {
      if (e.target?.tagName !== "IMG") return;
      if (collieInitialAnchor) applyInitialAnchor();
      else reconcileCollieGeometry();
    }, true);

    if (sc && typeof ResizeObserver === "function") {
      const observer = new ResizeObserver(() => reconcileCollieGeometry());
      observer.observe(sc);
      observer.observe(box);
      const working = $("#super-working");
      if (working) observer.observe(working);
    } else {
      addEventListener("resize", () => reconcileCollieGeometry(), { passive: true });
    }
    const clearCollieAuto = (markHydrate, clearKb) => {
      if (view !== "collie") return;
      cancelOlderTrimTimer();
      olderCommitChainLatch = false;
      if (markHydrate && hydratedFromCache && !liveSuperSynced) collieUserGestureSinceHydrate = true;
      abortJumpOnUserScroll();
      collieResizeGraceUntil = 0;
      if (collieResizeRestoreRAF) { cancelAnimationFrame(collieResizeRestoreRAF); collieResizeRestoreRAF = 0; }
      if (clearKb && isKbFlipActive()) clearKbFlip({ flushVH: true });
    };
    sc?.addEventListener("wheel", (e) => {
      if (view !== "collie") return;
      collieTouchMomentum = false;
      if (e.deltaY < 0) ScrollController.releaseBottomStick();
      clearCollieAuto(true, true);
    }, { passive: true });
    let touchStartY = 0;
    let kbDismissTouch = null;
    sc?.addEventListener("touchstart", (e) => {
      collieTouchActive = true;
      collieTouchMomentum = true;
      const t0 = e.touches?.[0];
      touchStartY = t0?.clientY || 0;
      const superInp = $("#super-input");
      kbDismissTouch = (narrow() && e.touches?.length === 1 && superInp && document.activeElement === superInp)
        ? { x: t0?.clientX || 0, y: t0?.clientY || 0, moved: false }
        : null;
      clearCollieAuto(false, true);
    }, { passive: true });
    sc?.addEventListener("touchmove", (e) => {
      const t0 = e.touches?.[0];
      const y = t0?.clientY || 0;
      if (touchStartY && y > touchStartY + 6) ScrollController.releaseBottomStick();
      if (kbDismissTouch && !kbDismissTouch.moved && t0) {
        const dy = Math.abs(y - kbDismissTouch.y);
        const dx = Math.abs((t0.clientX || 0) - kbDismissTouch.x);
        if (dy >= 14 && dy > dx) {
          kbDismissTouch.moved = true;
          const superInp = $("#super-input");
          const sel = window.getSelection?.();
          if (narrow() && superInp && document.activeElement === superInp && (!sel || sel.isCollapsed)) {
            superInp.blur?.();
          }
        }
      }
      clearCollieAuto(true, false);
    }, { passive: true });
    const hasActiveAutoScroll = () => !!(
      activeJump || ScrollController.smoothScrolling || ScrollController.revealActive
      || skippedUnreadReturn?.returning || jumpReturnOrigin?.returning
    );
    sc?.addEventListener("pointerdown", () => {
      if (hasActiveAutoScroll()) clearCollieAuto(false, false);
    }, { passive: true });
    sc?.addEventListener("touchend", () => {
      kbDismissTouch = null;
      collieTouchActive = false;
      if (!collieScrolling && (!sc || sc.scrollTop >= 0)) collieTouchMomentum = false;
      onCollieUserScrollSettled();
      if (pendingOlderCommit && !collieScrolling) {
        flushPendingOlderBatch();
      }
      if (!collieScrolling && deferredScrollMask && view === "collie") {
        const pending = deferredScrollMask;
        deferredScrollMask = 0;
        scheduleLiveUpdates(pending);
      }
    }, { passive: true });
    sc?.addEventListener("touchcancel", () => {
      kbDismissTouch = null;
      collieTouchActive = false;
      if (!sc || sc.scrollTop >= 0) collieTouchMomentum = false;
      if (pendingOlderCommit && !collieScrolling) flushPendingOlderBatch();
      if (!collieScrolling && deferredScrollMask && view === "collie") {
        const pending = deferredScrollMask;
        deferredScrollMask = 0;
        scheduleLiveUpdates(pending);
      }
    }, { passive: true });
    sc?.addEventListener("click", (ev) => {
      if (!narrow() || view !== "collie" || ev.defaultPrevented) return;
      const superInp = $("#super-input");
      if (!superInp || document.activeElement !== superInp) return;
      const sel = window.getSelection?.();
      if (sel && !sel.isCollapsed) return;
      if (ev.target?.closest?.('a, button, input, textarea, select, label, summary, details, [role="button"], [contenteditable], [data-re], [data-cite], [data-toggle-inline], [data-open-file], [data-open-thread], [data-goto], .thumb, .att-video-card, video, audio')) return;
      superInp.blur?.();
    });
    let superJumpScrollRAF = 0;
    let superJumpScrollSawUser = false;
    const prefetchEdgePx = (maxRange) => Math.min(
      Math.max(480, Math.round(sc.clientHeight * 1.1)),
      Math.max(40, Math.floor(maxRange * 0.45)),
    );
    const maybePrefetchOlder = (opts = null) => {
      if (view !== "collie" || activeJump || !sc || sc.scrollTop < 0 || performance.now() < programmaticScrollUntil) return;
      if (pendingOlderCommit) return;
      if (olderBusy) {
        if (!olderShowRow && !olderBgFetch && !collieTouchActive && !(collieTouchMomentum && collieScrolling) && sc.scrollTop <= 60) {
          showOlderRowIfAtTop(true);
        }
        return;
      }
      if (!canLoadOlder()) return;
      const maxRange = sc.scrollHeight - sc.clientHeight;
      const edgePx = prefetchEdgePx(maxRange);
      if (olderCommitChainLatch) {
        if (opts?.fromUserScroll && maxRange > 100 && sc.scrollTop >= edgePx && Math.abs(sc.scrollTop - olderCommitTop) > 16) {
          olderCommitChainLatch = false;
        }
        return;
      }
      if (maxRange > 100 && sc.scrollTop < edgePx) loadOlder();
    };
    const maybePrefetchNewer = () => {
      if (view !== "collie" || activeJump || !sc || !anchorWin || performance.now() < programmaticScrollUntil) return;
      const maxRange = sc.scrollHeight - sc.clientHeight;
      const dist = Math.max(0, maxRange - sc.scrollTop);
      if (newerBusy) {
        if (!newerShowRow && dist <= 60) showNewerRowIfAtBottom(true);
        return;
      }
      if (!canLoadNewer()) return;
      if (maxRange > 100 && dist < prefetchEdgePx(maxRange)) loadNewer();
    };
    sc?.addEventListener("scroll", () => {
      if (view !== "collie") return;
      const isProg = ScrollController.consumeProgrammatic(sc);
      const lockActive = isCollieAutoScrollLocked(box);
      const nearBottom = !isProg && !anchorWin && isCollieNearBottom(sc);
      if (!isProg) {
        collieResizeGraceUntil = 0;
        _threadMainPin = null;
        ScrollController.readingPosition = null;
        abortJumpOnUserScroll();
        ScrollController.setBottomStick(nearBottom && !lockActive);
        if (collieDeferredNewCount > 0 && !anchorWin) {
          const distNow = sc.scrollHeight - sc.scrollTop - sc.clientHeight;
          if (distNow <= 4 || (nearBottom && !lockActive)) clearCollieDeferredNew();
        }
        if (noteCollieUserScroll(sc, { checkedProg: true })) superJumpScrollSawUser = true;
      }
      const now = performance.now();
      if (isProg || now < programmaticScrollUntil) {
        collieLastST = sc.scrollTop;
      } else {
        const curST = sc.scrollTop;
        if (curST < collieLastST - 2) collieScrollDir = -1;
        else if (curST > collieLastST + 2) collieScrollDir = 1;
        collieLastST = curST;
      }
      if (!isProg && sc.clientWidth === collieResizeW && sc.clientHeight === collieResizeH) {
        if (collieResizeAnchorTimer) clearTimeout(collieResizeAnchorTimer);
        if (nearBottom) rememberUserPosition();
        else collieResizeAnchorTimer = setTimeout(rememberUserPosition, 60);
      }
      if (superJumpScrollRAF) return;
      if (now < collieResizeGraceUntil && collieStickBottom && $("#super-jump")?.hidden) return;
      const run = () => {
        const sawUser = superJumpScrollSawUser;
        superJumpScrollSawUser = false;
        superJumpScrollRAF = 0;
        if (sawUser && skippedUnreadReturn && !skippedUnreadReturn.returning && !anchorWin
          && performance.now() >= programmaticScrollUntil
          && hasReachedSkippedUnreadAnchor(sc, $("#super-thread"))) {
          skippedUnreadReturn = null;
        }
        if (sawUser && jumpReturnOrigin && !jumpReturnOrigin.returning
          && performance.now() >= programmaticScrollUntil) {
          const distNow = sc.scrollHeight - sc.scrollTop - sc.clientHeight;
          const sameWin = !anchorWin === !jumpReturnOrigin.fromAnchorWin;
          if ((!anchorWin && distNow <= 42) || (sameWin && Math.abs(sc.scrollTop - jumpReturnOrigin.scrollTop) <= 84)) {
            jumpReturnOrigin = null;
          }
        }
        updateSuperJump();
        if (typeof markVisibleCollieEntriesInViewport === "function") markVisibleCollieEntriesInViewport(sc, box);
        if (sawUser && performance.now() >= programmaticScrollUntil) {
          noteUserActive();
          if (_hasAnyTopicUnread) syncTopicReadFromMainViewport({ fromUserScroll: true });
          maybeScheduleReadAtBottom({ fromUserAction: true, allowVisibleTail: collieScrollDir >= 0 });
          scheduleScrollReadCheck(260);
          maybePrefetchOlder({ fromUserScroll: true });
          maybePrefetchNewer();
          if (!anchorWin && older.length) {
            if (!isCollieNearBottom(sc)) cancelOlderTrimTimer();
            else if ("onscrollend" in window) cancelOlderTrimTimer();
            else scheduleOlderTrimAtBottom(sc, 450);
          }
        }
      };
      if (typeof requestAnimationFrame === "function") {
        let ranSync = false;
        const id = requestAnimationFrame(() => { ranSync = true; run(); });
        if (!ranSync) superJumpScrollRAF = id;
      } else run();
    }, { passive: true });
    if ("onscrollend" in window) {
      sc?.addEventListener("scrollend", () => {
        if (collieScrolling) {
          if (collieScrollEndTimer) clearTimeout(collieScrollEndTimer);
          collieScrollEndTimer = setTimeout(() => {
            collieScrollEndTimer = 0;
            endCollieUserScroll(false);
          }, 80);
        }
        if (performance.now() >= programmaticScrollUntil && performance.now() >= collieResizeGraceUntil) {
          scheduleScrollReadCheck(120);
          onCollieUserScrollSettled();
        }
        if (!anchorWin && older.length && !activeJump && !collieLayoutLock && isCollieNearBottom(sc)) {
          scheduleOlderTrimAtBottom(sc, 320);
        }
        maybePrefetchOlder();
        maybePrefetchNewer();
      }, { passive: true });
    }
    const onScrollKey = (e) => {
      if (view !== "collie" || e.defaultPrevented) return;
      if (!["ArrowUp", "ArrowDown", "PageUp", "PageDown", "Home", "End", " "].includes(e.key)) return;
      const tag = e.target?.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || e.target?.isContentEditable || isMainOverlayBlocked()) return;
      clearCollieAuto(true, false);
    };
    document.addEventListener("keydown", onScrollKey);
    if (typeof ResizeObserver !== "function") {
      addEventListener("resize", () => updateSuperJump(), { passive: true });
    }

    const supportsScrollFade = typeof CSS !== "undefined"
      && CSS.supports?.("animation-timeline", "scroll(self inline)")
      && CSS.supports?.("mask-composite", "subtract")
      && CSS.supports?.("mask-clip", "no-clip");
    const bindHorizontalStrip = (el) => {
      if (!el || el._hStripBound) return;
      el._hStripBound = true;
      el.addEventListener("wheel", (e) => {
        if (e.ctrlKey) return;
        const maxScroll = el.scrollWidth - el.clientWidth;
        if (maxScroll <= 1) return;
        if (!e.deltaY || Math.abs(e.deltaX) >= Math.abs(e.deltaY)) return;
        let delta = e.deltaY;
        if (e.deltaMode === 1) delta *= 24;
        else if (e.deltaMode === 2) delta *= Math.max(120, el.clientWidth * 0.8);
        e.preventDefault();
        el.scrollLeft += delta;
      }, { passive: false });
      const syncFade = () => {
        const maxScroll = (el.scrollWidth || 0) - (el.clientWidth || 0);
        const overflow = maxScroll > 1;
        el.classList.toggle("is-overflow", overflow);
        if (supportsScrollFade) return;
        el.classList.toggle("more-start", overflow && el.scrollLeft > 1);
        el.classList.toggle("more-end", overflow && el.scrollLeft < maxScroll - 1);
      };
      el._syncScrollFade = syncFade;
      {
        let raf = 0;
        const schedule = () => {
          if (raf) return;
          raf = requestAnimationFrame(() => { raf = 0; syncFade(); });
        };
        if (!supportsScrollFade) el.addEventListener("scroll", schedule, { passive: true });
        if (typeof ResizeObserver === "function") new ResizeObserver(schedule).observe(el);
        else addEventListener("resize", schedule, { passive: true });
        syncFade();
      }
    };
    bindHorizontalStrip($("#td-workers"));
    const resumePassiveReadOnUserInteract = () => {
      if (document.hidden || cachePreAuth || isLoginVisible() || isMainChatObscuredForRead(true)) return;
      if (flushPendingUnreadAnchor()) return;
      if (!pendingResumeAnchor) maybeScheduleReadAtBottom({ deferCursor: true, allowVisibleTail: true });
      if (view === "collie" && _hasAnyTopicUnread) {
        syncTopicReadFromMainViewport({ allowDwellArm: true });
      }
    };
    const USER_ACTIVE_INTERACT_EVENTS = ["pointerdown", "keydown", "wheel", "touchstart"];
    const onUserActivity = (e) => {
      const wasActive = isUserRecentlyActive();
      const wasPaused = updateReloadPassiveReadPaused;
      noteUserActive();
      if (wasPaused) clearUpdateReloadPassiveReadPause();
      if (wasPaused || !wasActive) {
        // Let the scroller handle cancellation before resuming passive read work.
        if (e?.type !== "keydown" && e?.target && (e.target === sc || sc?.contains?.(e.target))) {
          if (e.type !== "pointerdown" || hasActiveAutoScroll()) return;
        }
        if (e?.type === "wheel" && Number(e.deltaY) < 0) return;
        resumePassiveReadOnUserInteract();
      }
    };
    for (const evName of USER_ACTIVE_INTERACT_EVENTS) {
      document.addEventListener?.(evName, onUserActivity, { capture: true, passive: true });
    }
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) {
        clearUserActive();
        clearAllTopicDwellTimers();
        if (pendingReadDeferCursor) cancelPendingChatRead();
        else flushPendingChatRead(true);
        flushAllPendingClaps(true);
        flushAllPendingDownvotes(true);
      } else {
        flushPendingUnreadAnchor();
      }
    });
    addEventListener("focus", () => {
      if (document.hidden || cachePreAuth || isLoginVisible() || isMainChatObscuredForRead(true)) return;
      flushPendingUnreadAnchor();
    });
    addEventListener("blur", () => {
      clearUserActive();
      clearAllTopicDwellTimers();
      if (pendingReadDeferCursor) cancelPendingChatRead();
    });
    addEventListener("pagehide", () => {
      clearUserActive();
      flushSnapCacheWrite();
      clearAllTopicDwellTimers();
      if (pendingReadDeferCursor) cancelPendingChatRead();
      else flushPendingChatRead(true);
      flushAllPendingClaps(true);
      flushAllPendingDownvotes(true);
    });
    const finishBottomJump = () => {
      clearCollieDeferredNew();
      ScrollController.snapToBottom(sc);
      captureViewScroll("collie", null, navCur);
      syncCollieResizeBaseline();
      const afterId = latestPersistedEntryId();
      if (afterId) commitChatRead(afterId, { immediate: true });
    };
    $("#super-jump")?.addEventListener("mousedown", (ev) => {
      if (isMainInlineFocused()) ev.preventDefault();
    });
    $("#super-jump")?.addEventListener("click", async () => {
      if (!sc) return;
      clearCollieDeferredNew();
      clearCollieInlineFocusHold();
      if (isMainInlineFocused()) {
        try { document.activeElement?.blur?.(); } catch {}
        syncCollieInlineFocus({ forceClear: true });
      }
      const seq = ScrollController.prepareForJump();
      const isCanceled = () => seq !== ScrollController.progSeq || view !== "collie";
      clearScrollReadTimer();
      pendingUnreadAnchorOnVisible = false;

      const isUnreadReturnNow = !anchorWin && !!skippedUnreadReturn && !skippedUnreadReturn.returning && computeUnreadInfo().count > 0;
      if (!isUnreadReturnNow && jumpReturnOrigin && !jumpReturnOrigin.returning) {
        const origin = jumpReturnOrigin;
        origin.returning = true;
        superJumpHiding = true;
        updateSuperJump();
        try {
          let switchedWin = false;
          if (anchorWin && !origin.fromAnchorWin) {
            exitAnchorWindowToTail();
            renderSuper({ noEnterAnim: true });
            switchedWin = true;
            if (isCanceled()) return;
          }
          const originEl = origin.entryId ? document.querySelector(entrySelector(origin.entryId)) : null;
          if (origin.fromBottom && !origin.fromAnchorWin) {
            ScrollController.armBottomStick();
            if (switchedWin) {
              finishBottomJump();
            } else {
              const bottomTarget = Math.max(0, sc.scrollHeight - sc.clientHeight);
              await smartScrollCollie(sc, bottomTarget, {
                seq,
                isCanceled: () => jumpReturnOrigin !== origin,
                remeasureTarget: () => Math.max(0, sc.scrollHeight - sc.clientHeight),
              });
              if (isCanceled()) return;
              finishBottomJump();
            }
            maybeTrimOlderAtBottom(sc);
          } else if (originEl) {
            ScrollController.releaseBottomStick();
            const wantTop = measureJumpTargetTop(sc, originEl, "", origin.entryId);
            if (switchedWin) {
              ScrollController.writeTop(sc, wantTop, { seq, markMs: 240, behavior: "auto" });
            } else {
              await smartScrollCollie(sc, wantTop, {
                seq,
                isCanceled: () => jumpReturnOrigin !== origin,
                remeasureTarget: () => {
                  const cur = origin.entryId ? document.querySelector(entrySelector(origin.entryId)) : null;
                  return cur ? measureJumpTargetTop(sc, cur, "", origin.entryId) : origin.scrollTop;
                },
              });
              if (isCanceled()) return;
            }
            captureViewScroll("collie", null, navCur);
            syncCollieResizeBaseline();
          } else if (origin.entryId && origin.fromAnchorWin) {
            if (jumpReturnOrigin === origin) jumpReturnOrigin = null;
            superJumpHiding = false;
            await jumpToEntry(origin.entryId, { soft: true });
            return;
          } else {
            ScrollController.releaseBottomStick();
            await smartScrollCollie(sc, origin.scrollTop, {
              seq,
              isCanceled: () => jumpReturnOrigin !== origin,
            });
            if (isCanceled()) return;
            captureViewScroll("collie", null, navCur);
            syncCollieResizeBaseline();
          }
          if (jumpReturnOrigin === origin) jumpReturnOrigin = null;
          superJumpHiding = false;
          updateSuperJump(origin.fromBottom && !origin.fromAnchorWin ? { dist: 0 } : undefined);
          if (origin.entryId) triggerJumpFlash(origin.entryId, "", { soft: true, focus: false });
        } finally {
          if (jumpReturnOrigin === origin && !isCanceled()) {
            jumpReturnOrigin = null;
            superJumpHiding = false;
            updateSuperJump();
          }
        }
        return;
      }

      if (anchorWin) {
        ScrollController.armBottomStick();
        superJumpHiding = true;
        updateSuperJump();
        try {
          exitAnchorWindowToTail();
          renderSuper({ noEnterAnim: true, scrollBottom: true, scrollSeq: seq });
          if (isCanceled()) return;
          finishBottomJump();
        } finally {
          if (!isCanceled()) {
            superJumpHiding = false;
            updateSuperJump({ dist: 0 });
          }
        }
        return;
      }

      if (skippedUnreadReturn && !anchorWin) {
        const ret = skippedUnreadReturn;
        const unreadNow = computeUnreadInfo();
        if (unreadNow.count <= 0) {
          skippedUnreadReturn = null;
          updateSuperJump();
          return;
        }
        let targetId = ret.anchorId || unreadNow.firstUnreadId;
        const firstNowId = unreadNow.firstUnreadId;
        const curReadN = entryIdNum(readCursorId);
        const targetN = entryIdNum(targetId);
        const firstNowN = entryIdNum(firstNowId);
        const firstLiveN = entryIdNum(liveChatEntries()[0]?.id);
        let clampedToFirst = false;
        if (firstNowId && firstNowN > 0) {
          if (targetN <= 0 || (curReadN > 0 && targetN <= curReadN)) {
            targetId = firstNowId;
            clampedToFirst = true;
          } else if (targetN < firstNowN && !ret.fromAnchorWin && (firstLiveN <= 0 || targetN >= firstLiveN)) {
            targetId = firstNowId;
            clampedToFirst = true;
          }
        }
        const box = $("#super-thread");
        const wantOffset = clampedToFirst ? UNREAD_TOP_PAD
          : (typeof ret.anchorOffset === "number" && Number.isFinite(ret.anchorOffset) ? ret.anchorOffset : UNREAD_TOP_PAD);
        const resolveReturnTarget = () => {
          if (!box || !targetId) return null;
          let el = null;
          if (sessionUnreadMarkerId && targetId === sessionUnreadMarkerId && (clampedToFirst || wantOffset === UNREAD_TOP_PAD)) {
            el = $("#unread-sep", box);
          }
          if (!el) el = findUnreadRowEl(box, targetId);
          if (!el && sessionUnreadMarkerId && targetId === sessionUnreadMarkerId) el = $("#unread-sep", box);
          if (!el || typeof sc.getBoundingClientRect !== "function" || typeof el.getBoundingClientRect !== "function") return null;
          const sr = sc.getBoundingClientRect();
          const er = el.getBoundingClientRect();
          const rawTop = sc.scrollTop + (er.top - sr.top);
          const maxTop = Math.max(0, sc.scrollHeight - sc.clientHeight);
          const wantTop = Math.max(0, Math.min(maxTop, rawTop - wantOffset));
          return { el, wantTop };
        };
        const resolved = resolveReturnTarget();
        if (!resolved) {
          skippedUnreadReturn = null;
          updateSuperJump();
          if (targetId) await jumpToEntry(targetId);
          return;
        }
        ret.returning = true;
        ScrollController.releaseBottomStick();
        superJumpHiding = false;
        updateSuperJump();
        let res = "canceled";
        try {
          res = await smartScrollCollie(sc, resolved.wantTop, {
            seq,
            isCanceled: () => skippedUnreadReturn !== ret,
            markMs: 420,
            remeasureTarget: () => resolveReturnTarget()?.wantTop,
          });
        } catch {
          res = "canceled";
        }
        const interrupted = res === "canceled" || isCanceled();
        if (interrupted) {
          if (!isCanceled() && skippedUnreadReturn === ret) {
            if (!anchorWin && hasReachedSkippedUnreadAnchor(sc, box)) {
              skippedUnreadReturn = null;
            } else {
              ret.returning = false;
            }
            updateSuperJump();
          }
          return;
        }
        if (skippedUnreadReturn === ret) skippedUnreadReturn = null;
        captureViewScroll("collie", null, navCur);
        syncCollieResizeBaseline();
        updateSuperJump();
        const landed = resolveReturnTarget()?.el || resolved.el;
        if (landed?.classList) {
          const isSep = landed.id === "unread-sep";
          const pulseEl = isSep ? landed : (landed.matches?.(".say, .mine") ? (landed.querySelector?.(":scope > .msg") || landed) : landed);
          const resolvedPulseEl = !isSep && pulseEl === landed && landed.matches?.(".mine") ? (landed.querySelector?.(".msg") || pulseEl) : pulseEl;
          const pulseCls = isSep ? "is-pulse" : "flash";
          if (resolvedPulseEl?.classList) {
            resolvedPulseEl.classList.remove(pulseCls);
            void resolvedPulseEl.offsetWidth;
            resolvedPulseEl.classList.add(pulseCls);
            setTimeout(() => { resolvedPulseEl.classList?.remove(pulseCls); }, 1250);
          }
        }
        return;
      }

      const box = $("#super-thread");
      const target = computeUnreadJumpTarget(sc, box);
      if (target?.isStage1) {
        ScrollController.releaseBottomStick();
        superJumpHiding = false;
        await smartScrollCollie(sc, target.wantTop, {
          seq,
          markMs: 420,
          remeasureTarget: () => computeUnreadJumpTarget(sc, box)?.wantTop,
        });
        if (isCanceled()) return;
        captureViewScroll("collie", null, navCur);
        syncCollieResizeBaseline();
        updateSuperJump();
        const landed = computeUnreadJumpTarget(sc, box)?.anchorEl || target.anchorEl;
        if (landed?.classList) {
          const isSep = landed.id === "unread-sep";
          const pulseEl = isSep ? landed : (landed.matches?.(".say, .mine") ? (landed.querySelector?.(":scope > .msg") || landed) : landed);
          const resolvedPulseEl = !isSep && pulseEl === landed && landed.matches?.(".mine") ? (landed.querySelector?.(".msg") || pulseEl) : pulseEl;
          const pulseCls = isSep ? "is-pulse" : "flash";
          if (resolvedPulseEl?.classList) {
            resolvedPulseEl.classList.remove(pulseCls);
            void resolvedPulseEl.offsetWidth;
            resolvedPulseEl.classList.add(pulseCls);
            setTimeout(() => { resolvedPulseEl.classList?.remove(pulseCls); }, 1250);
          }
        }
        return;
      }

      cancelOlderRecheckRAF();
      olderCommitChainLatch = false;
      ScrollController.armBottomStick();
      superJumpHiding = true;
      updateSuperJump();
      try {
        const bottomTarget = Math.max(0, sc.scrollHeight - sc.clientHeight);
        await smartScrollCollie(sc, bottomTarget, {
          seq,
          remeasureTarget: () => Math.max(0, sc.scrollHeight - sc.clientHeight),
        });
        if (isCanceled()) return;
        finishBottomJump();
        superJumpHiding = false;
        maybeTrimOlderAtBottom(sc);
      } finally {
        if (!isCanceled()) {
          superJumpHiding = false;
          updateSuperJump();
        }
      }
    });
  }

