  // ───────────────────────────── worker report deduplication (pure module)
  const REPORT_FOLD_EXPLICIT_MAX_GAP_MS = 10 * 60 * 1000;
  const REPORT_FOLD_ADJACENT_MAX_GAP_MS = 3 * 60 * 1000;
  const REPORT_FOLD_MAX_LOOKAHEAD = 8;
  const REPORT_EVENT_TEXT_RE = /(?:\s回报[：:]|\sreported:)/;

  function isWorkerReportEvent(e, opts = {}) {
    if (!e || e.role !== "event" || e.tone === "spawn" || e.tone === "error" || opts.isHidden?.(e)) return false;
    const ref = typeof e.ref === "string" ? e.ref.trim() : "";
    if (!ref || ref === (opts.routerName || "collie") || ref.includes(":") || ref.includes("/")) return false;
    return REPORT_EVENT_TEXT_RE.test(String(e.text || ""));
  }

  function stripWorkerReportPrefix(rawText, ref) {
    const s = String(rawText || "").trim(), name = String(ref || "").trim();
    if (!s) return "";
    if (name) {
      for (const p of [name + " 回报：", name + " 回报:", name + " reported:", name + " reported :"]) {
        if (s.startsWith(p)) return s.slice(p.length).trim() || s;
      }
    }
    const m = s.match(REPORT_EVENT_TEXT_RE);
    return m ? (s.slice(m.index + m[0].length).trim() || s) : s;
  }

  function reportTextMentionsWorker(text, name, label) {
    const raw = String(text || "");
    if (!raw) return false;
    if (name && raw.includes(name)) {
      const re = new RegExp(`(?:^|[^A-Za-z0-9_\\-/.\\\\])${name.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}(?![A-Za-z0-9_\\-/\\\\]|\\.[A-Za-z0-9_])`);
      if (re.test(raw)) return true;
    }
    const lbl = String(label || "").trim();
    return !!(lbl && lbl.length >= 2 && lbl !== name && raw.includes(lbl));
  }

  function computeFoldedWorkerReports(allEntries, opts = {}) {
    const foldedReportIds = new Set(), hostByReportId = new Map(), reportsByHostKey = new Map();
    const list = Array.isArray(allEntries) ? allEntries : [];
    if (!list.length) return { foldedReportIds, hostByReportId, reportsByHostKey };
    const keyOf = opts.entryKeyOf || ((e) => (e && (e.id || e._localId)) || "");
    const dayOf = opts.localDayKey || null;
    const labelOf = opts.workerLabelOf || null;
    const skipIds = opts.laterIds || opts.pinIds || null;
    const visible = list.filter((e) => e && !opts.isHidden?.(e));

    for (let i = 0; i < visible.length; i++) {
      const rep = visible[i];
      if (!isWorkerReportEvent(rep, opts)) continue;
      const repKey = keyOf(rep);
      if (!repKey || (skipIds && rep.id && skipIds.has(rep.id))) continue;
      const repAt = +new Date(rep.at) || 0, repDay = repAt && dayOf ? dayOf(repAt) : "";
      const wName = String(rep.ref || "").trim(), wLabel = labelOf ? String(labelOf(wName) || "").trim() : "";

      let sawNewerSame = false, skippedCollie = 0, hostKey = "";
      const siblings = [];
      for (let b = i - 1; b >= 0 && i - b <= 4; b--) {
        const prev = visible[b];
        if (prev.role !== "event") break;
        if (!isWorkerReportEvent(prev, opts)) continue;
        const pw = String(prev.ref || "").trim();
        const pAt = +new Date(prev.at) || 0;
        if (pw && pw !== wName && (!repAt || !pAt || Math.abs(repAt - pAt) <= REPORT_FOLD_ADJACENT_MAX_GAP_MS)) {
          siblings.push({ id: prev.id || "", name: pw, label: labelOf ? String(labelOf(pw) || "").trim() : "" });
        }
      }

      const end = Math.min(visible.length, i + 1 + REPORT_FOLD_MAX_LOOKAHEAD);
      for (let j = i + 1; j < end; j++) {
        const cand = visible[j];
        const candAt = +new Date(cand.at) || 0;
        if (repAt && candAt) {
          const gap = candAt - repAt;
          if (gap < -5000 || gap > REPORT_FOLD_EXPLICIT_MAX_GAP_MS) break;
          if (repDay && dayOf && dayOf(candAt) !== repDay) break;
        }
        if (cand.role === "user") { if (!cand.in_place) break; continue; }
        if (cand.role === "event") {
          if (isWorkerReportEvent(cand, opts)) {
            const cw = String(cand.ref || "").trim();
            if (cw === wName) sawNewerSame = true;
            else if (cw) siblings.push({ id: cand.id || "", name: cw, label: labelOf ? String(labelOf(cw) || "").trim() : "" });
          }
          continue;
        }
        if (cand.role !== "collie") continue;
        const ck = keyOf(cand);
        if (!ck) continue;
        const q = cand.re || null;
        const exactEntry = !!(q?.entry && rep.id && q.entry === rep.id);
        const exactWorker = !sawNewerSame && (!q?.entry || exactEntry) && (q?.worker === wName || (q?.kind === "trigger" && q?.from === wName));
        if (exactEntry || exactWorker) { hostKey = ck; break; }

        const mentionsSelf = reportTextMentionsWorker(cand.text, wName, wLabel);
        const elsewhere = !!(q?.entry && !exactEntry);
        const forSibling = siblings.some((sw) =>
          (sw.id && q?.entry === sw.id) || q?.worker === sw.name || reportTextMentionsWorker(cand.text, sw.name, sw.label)
        );
        if (!sawNewerSame) {
          if (mentionsSelf && (!elsewhere || skippedCollie === 0)) { hostKey = ck; break; }
          if (skippedCollie === 0 && !q?.entry && !q?.worker && (!repAt || !candAt || candAt - repAt <= REPORT_FOLD_ADJACENT_MAX_GAP_MS) && !forSibling) {
            hostKey = ck;
            break;
          }
        }
        if (!forSibling) break;
        skippedCollie++;
      }

      if (hostKey) {
        foldedReportIds.add(repKey);
        hostByReportId.set(repKey, hostKey);
        if (rep.id) { foldedReportIds.add(rep.id); hostByReportId.set(rep.id, hostKey); }
        const arr = reportsByHostKey.get(hostKey) || [];
        arr.push(rep);
        reportsByHostKey.set(hostKey, arr);
      }
    }
    return { foldedReportIds, hostByReportId, reportsByHostKey };
  }

  function foldedReportsSig(reports, opts = {}) {
    if (!Array.isArray(reports) || !reports.length) return "";
    const res = opts.resolveWorkerMeta || (() => ({}));
    const fmt = opts.hhmm || (() => "");
    return `${opts.lang || ""}|${reports.map((r) => {
      const m = res(r);
      return `${r.id || ""}\x1f${r.ref || ""}\x1f${m.label || ""}\x1f${m.href || ""}\x1f${fmt(r.at)}\x1f${r.text || ""}`;
    }).join("\x1e")}`;
  }

  function renderFoldedReportsHtml(reports, opts = {}) {
    if (!Array.isArray(reports) || !reports.length) return "";
    const { esc: e, tx: t, locEv: loc = (s) => s, hhmm: fmt = () => "", resolveWorkerMeta: res = () => ({}) } = opts;
    let sum = "";
    if (reports.length === 1) {
      const r0 = reports[0], m0 = res(r0), who0 = m0.label || r0.ref || "", w0 = fmt(r0.at);
      sum = `<span class="rf-lbl">${e(t("collie.rawReport", "原汇报"))}</span>`
        + (who0 ? `<span class="rf-sep" aria-hidden="true">·</span><span class="rf-who">${e(who0)}</span>` : "")
        + (w0 ? `<span class="rf-sep" aria-hidden="true">·</span><span class="rf-when">${e(w0)}</span>` : "");
    } else {
      sum = `<span class="rf-lbl">${e(t("collie.rawReports", "原汇报 · {n} 条", { n: reports.length }))}</span>`;
    }
    const rows = reports.map((r) => {
      const m = res(r), who = m.label || r.ref || "", w = fmt(r.at);
      const disp = loc(r.text), body = stripWorkerReportPrefix(disp, r.ref) || disp;
      const attrs = `${r.id ? ` data-report-id="${e(r.id)}"` : ""}${r.ref ? ` data-ref="${e(r.ref)}"` : ""}`;
      const inner = `<span class="rf-row-meta"><span class="rf-row-who">${e(who)}</span>${w ? `<span class="rf-row-when">${e(w)}</span>` : ""}${m.href ? `<span class="rf-chev" aria-hidden="true">›</span>` : ""}</span><span class="rf-row-body">${e(body)}</span>`;
      return m.href
        ? `<a class="rf-row has-chev" href="${m.href}"${m.title ? ` title="${e(m.title)}"` : ""}${attrs}>${inner}</a>`
        : `<div class="rf-row"${attrs}>${inner}</div>`;
    }).join("");
    return `<details class="report-fold" data-count="${reports.length}"><summary>${sum}</summary><div class="rf-list">${rows}</div></details>`;
  }

  function patchReportFoldInPlace(msgEl, item, beforeEl, parseNode) {
    if (!msgEl || !item) return { layoutChanged: false };
    const oldFold = msgEl.querySelector?.(":scope > .report-fold") || null;
    const html = item.renderReportFold ? item.renderReportFold() : "";
    if (!html) {
      if (oldFold && oldFold.parentNode === msgEl) { msgEl.removeChild(oldFold); return { layoutChanged: true }; }
      return { layoutChanged: false };
    }
    const nextFold = parseNode?.(html);
    if (!nextFold) return { layoutChanged: false };
    if (oldFold && oldFold.parentNode === msgEl) {
      const os = oldFold.querySelector?.(":scope > summary"), ns = nextFold.querySelector?.(":scope > summary");
      const ol = oldFold.querySelector?.(":scope > .rf-list"), nl = nextFold.querySelector?.(":scope > .rf-list");
      if (os && ns && ol && nl) {
        if (oldFold.dataset) oldFold.dataset.count = nextFold.dataset?.count || "";
        if (os.innerHTML !== ns.innerHTML) os.innerHTML = ns.innerHTML;
        if (ol.innerHTML !== nl.innerHTML) ol.innerHTML = nl.innerHTML;
        return { layoutChanged: false };
      }
      if (oldFold.open) nextFold.open = true;
      msgEl.replaceChild(nextFold, oldFold);
      return { layoutChanged: false };
    }
    if (beforeEl && beforeEl.parentNode === msgEl) msgEl.insertBefore(nextFold, beforeEl);
    else msgEl.appendChild(nextFold);
    return { layoutChanged: true };
  }
