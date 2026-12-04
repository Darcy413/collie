  // ───────────────────────────── Notebook Pins Tab (筛选 / 分组 / 整理 / 跳回微闪)
  var NOTES_COMPACT_PINS = 5;
  var notesPinQuery = "";
  var notesPinManage = false;
  var notesCurPinId = "";
  var _npPinsSig = "";
  var _npPinJumpTimer = 0;

  function pinTimeInfo(iso, grouped) {
    const d = iso ? new Date(iso) : null;
    if (!d || Number.isNaN(d.getTime())) return { grp: "earlier", when: "" };
    const now = new Date(), y = now.getFullYear(), m = now.getMonth(), day = now.getDate();
    const hm = `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
    const isZh = curLang() === "zh";
    if (d >= new Date(y, m, day)) return { grp: "today", when: hm };
    if (d >= new Date(y, m, day - 1)) return { grp: "yday", when: grouped ? hm : `${tx("notes.pinYesterday", "昨天")} ${hm}` };
    if (d >= new Date(y, m, day - ((now.getDay() + 6) % 7))) {
      const wds = isZh ? ["周日", "周一", "周二", "周三", "周四", "周五", "周六"] : ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
      return { grp: "week", when: `${wds[d.getDay()]} ${hm}` };
    }
    const md = isZh ? `${d.getMonth() + 1}月${d.getDate()}日` : `${d.getMonth() + 1}/${d.getDate()}`;
    return { grp: "earlier", when: d.getFullYear() === y ? md : `${d.getFullYear()}/${d.getMonth() + 1}/${d.getDate()}` };
  }
  function highlightPinText(raw, query) {
    const s = String(raw || ""), q = String(query || "").trim();
    if (!q) return esc(s);
    const i = s.toLowerCase().indexOf(q.toLowerCase());
    return i < 0 ? esc(s) : `${esc(s.slice(0, i))}<mark>${esc(s.slice(i, i + q.length))}</mark>${esc(s.slice(i + q.length))}`;
  }
  function filterNotebookPins(all, query) {
    const q = String(query || "").trim().toLowerCase();
    return q ? all.filter((p) => `${p.summary || ""} ${p.topic || ""} ${p.role === "user" ? "我 你 you" : "collie"}`.toLowerCase().includes(q)) : all;
  }
  function notebookPinRowHTML(p, grouped, query) {
    const sum = p.summary || tx("collie.pinnedMsg", "已钉住消息");
    const who = p?.role === "user" ? tx("common.you", "你") : "Collie";
    const ti = pinTimeInfo(p.at, grouped);
    const topic = cleanTopicText(p.topic);
    const unpinLbl = tx("collie.unpin", "取消钉住");
    return `<div class="np-pin-row${notesCurPinId === p.id ? " is-cur" : ""}" role="listitem" tabindex="0" data-goto-pin="${esc(p.id)}" title="${esc(sum)}" aria-label="${esc(sum.slice(0, 48))}"><div class="np-pin-txt">${highlightPinText(sum, query)}</div><div class="np-pin-meta"><span>${esc(who)}</span>${ti.when ? `<span>${esc(ti.when)}</span>` : ""}${topic ? `<span class="np-pin-topic">↳ ${highlightPinText(topic, query)}</span>` : ""}</div><button type="button" class="np-pin-unpin" data-unpin="${esc(p.id)}" title="${esc(unpinLbl)}" aria-label="${esc(unpinLbl)}">${ICON_X}</button></div>`;
  }
  function syncNotebookPinCurrentMark() {
    for (const row of $("#np-pins-list")?.querySelectorAll?.(".np-pin-row") || []) {
      row.classList.toggle("is-cur", !!notesCurPinId && row.dataset.gotoPin === notesCurPinId);
    }
  }
  function renderNotebookPins(opts = {}) {
    const all = activePinned(), total = all.length;
    const cntEl = $("#np-pins-cnt");
    if (cntEl) cntEl.textContent = total > 0 ? String(total) : "";
    const isPins = typeof sidePaneActiveMode !== "undefined" && sidePaneActiveMode === "pins";
    const expanded = typeof notesExpanded !== "undefined" && !!notesExpanded;
    if (notesCurPinId && !all.some((p) => p.id === notesCurPinId)) notesCurPinId = "";
    if (!total && notesPinManage) notesPinManage = false;
    const extra = Math.max(0, total - NOTES_COMPACT_PINS);
    if (typeof _npHasExtraPins !== "undefined") _npHasExtraPins = extra > 0;
    const moreEl = $("#np-pins-more");
    if (moreEl) {
      if (extra > 0) {
        moreEl.textContent = `+${extra}`;
        moreEl.title = tx("notes.morePinsTitle", "展开查看全部 {n} 条钉住", { n: total });
      }
      moreEl.hidden = !isPins || expanded || extra <= 0;
    }
    const manageEl = $("#np-pins-manage");
    if (manageEl) {
      const show = isPins && expanded && total > 0;
      manageEl.hidden = !show;
      const lbl = notesPinManage ? tx("notes.pinDone", "完成") : tx("notes.pinManage", "整理");
      if (manageEl.textContent !== lbl) manageEl.textContent = lbl;
      manageEl.setAttribute("aria-pressed", String(!!notesPinManage));
    }
    $("#notes-pane")?.classList?.toggle("is-pin-manage", !!(isPins && expanded && notesPinManage && total > 0));
    const filterEl = $("#np-pin-filter"), qInput = $("#np-pin-q");
    if (filterEl) filterEl.hidden = !(expanded && total > 0);
    if (qInput) {
      const ph = tx("notes.pinFilter", "筛选 {n} 条钉住", { n: total });
      if (qInput.placeholder !== ph) qInput.placeholder = ph;
      if (qInput.value !== notesPinQuery && document.activeElement !== qInput) qInput.value = notesPinQuery;
    }
    const listEl = $("#np-pins-list");
    if (!listEl) return;
    const q = expanded ? notesPinQuery.trim() : "";
    const sig = `${curLang()}|${expanded ? 1 : 0}|${notesPinManage ? 1 : 0}|${notesCurPinId}|${q}|${dayBounds()}|${all.map((p) => `${p.id}|${p.role || ""}|${p.at || ""}|${p.summary || ""}|${p.topic || ""}`).join("\x1e")}`;
    if (!opts.force && sig === _npPinsSig) return;
    _npPinsSig = sig;
    if (!total) {
      listEl.innerHTML = `<div class="np-empty" role="status">${esc(tx("notes.pinEmpty", "还没有钉住的消息。悬停消息点图钉即可钉住。"))}</div>`;
      return;
    }
    if (!expanded) {
      listEl.innerHTML = all.slice(0, NOTES_COMPACT_PINS).map((p) => notebookPinRowHTML(p, false, "")).join("");
      return;
    }
    const matched = filterNotebookPins(all, q);
    if (!matched.length) {
      listEl.innerHTML = `<div class="np-empty" role="status">${esc(tx("notes.pinNoMatch", "没有包含「{q}」的钉住", { q }))}</div>`;
      return;
    }
    const buckets = { today: [], yday: [], week: [], earlier: [] };
    for (const p of matched) (buckets[pinTimeInfo(p.at, true).grp] || buckets.earlier).push(p);
    let html = "";
    for (const [key, label] of [["today", tx("notes.pinToday", "今天")], ["yday", tx("notes.pinYesterday", "昨天")], ["week", tx("notes.pinWeek", "本周")], ["earlier", tx("notes.pinEarlier", "更早")]]) {
      const rows = buckets[key];
      if (!rows.length) continue;
      html += `<div class="np-pin-grp"><span>${esc(label)}</span><span>${rows.length}</span></div>` +
        rows.map((p) => notebookPinRowHTML(p, key === "today" || key === "yday", q)).join("");
    }
    listEl.innerHTML = html;
  }
  function jumpToPinnedMessage(id) {
    if (!id) return;
    notesCurPinId = id;
    syncNotebookPinCurrentMark();
    clearTimeout(_npPinJumpTimer);
    _npPinJumpTimer = 0;
    if (!isWideNotesViewport()) {
      sidePaneOverlay = "";
      syncNotebookVisibility();
      const delay = typeof prefersReducedMotion === "function" && prefersReducedMotion() ? 0 : 180;
      if (delay > 0) { _npPinJumpTimer = setTimeout(() => { _npPinJumpTimer = 0; jumpToEntry(id); }, delay); return; }
    }
    jumpToEntry(id);
  }
  (() => {
    const qInput = $("#np-pin-q"), listEl = $("#np-pins-list");
    qInput?.addEventListener("input", () => { notesPinQuery = qInput.value || ""; renderNotebookPins(); });
    qInput?.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape" && notesPinQuery) { ev.preventDefault(); ev.stopPropagation(); notesPinQuery = qInput.value = ""; renderNotebookPins(); }
    });
    $("#np-pins-manage")?.addEventListener("click", (ev) => { ev.preventDefault(); ev.stopPropagation(); notesPinManage = !notesPinManage; renderNotebookPins(); });
    listEl?.addEventListener("click", (ev) => {
      const unpin = ev.target.closest("[data-unpin]");
      if (unpin) { ev.preventDefault(); ev.stopPropagation(); if (notesCurPinId === unpin.dataset.unpin) notesCurPinId = ""; togglePin(unpin.dataset.unpin, false); return; }
      const row = ev.target.closest("[data-goto-pin]");
      if (!row) return;
      ev.preventDefault(); ev.stopPropagation();
      if (notesPinManage && !isWideNotesViewport()) return;
      jumpToPinnedMessage(row.dataset.gotoPin);
    });
    listEl?.addEventListener("keydown", (ev) => {
      if ((ev.key !== "Enter" && ev.key !== " ") || ev.target.closest("[data-unpin]")) return;
      const row = ev.target.closest("[data-goto-pin]");
      if (row) { ev.preventDefault(); jumpToPinnedMessage(row.dataset.gotoPin); }
    });
  })();
