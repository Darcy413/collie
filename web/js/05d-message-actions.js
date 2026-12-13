  // Local plugins supply data only. Collie owns every control and all markup.
  const messageActions = (() => {
    let actions = [], signature = "", panel = null, refreshTimer, badgeTimer;
    const visible = new Set();
    let observer, lifecycle;
    const entryID = id => typeof id === "string" && /^e[0-9]{1,20}$/.test(id);
    const text = (s, max = 160) => typeof s === "string" ? s.trim().slice(0, max) : "";
    const list = (v, max) => Array.isArray(v) ? v.slice(0, max) : [];

    function declarations(payload) {
      const result = [];
      for (const p of payload?.plugins || []) {
        if (!p?.enabled || p.state !== "connected" || !p.message_actions?.length) continue;
        const base = parseSafePluginProxyUrl(p.web_proxy_url);
        if (!base || base !== "/plugins/" + p.id + "/") continue;
        for (const a of list(p.message_actions, 4)) {
          if (typeof a?.id !== "string" || !/^[a-z][a-z0-9_-]{0,31}$/.test(a.id) || !text(a.title)
            || !["message", "topic"].includes(a.scope) || typeof a.path !== "string"
            || !/^(\/[A-Za-z0-9_-]+)+$/.test(a.path)) continue;
          result.push({
            id: a.id, url: base + a.path.slice(1), scope: a.scope,
            title: (curLang() === "zh" && text(a.title_zh)) || text(a.title),
            icon: ["cpu", "git", "chat", "terminal"].includes(a.icon) ? a.icon : "plug",
            summary: a.scope === "topic" && a.summary === true,
            context: a.scope === "topic" && a.topic_context === true,
          });
        }
      }
      return result;
    }

    // Opt-in projection for plugins that need to disambiguate topic membership.
    // Never forward the raw snapshot, message text, paths or session metadata.
    function topicMap(extra) {
      const rows = new Map();
      for (const t of [...(sup.threads || []), ...(sup.topics || []), activeThreadTopic(), extra]) {
        if (!entryID(t?.root_id)) continue;
        const links = Object.create(null);
        for (const [name, link] of Object.entries(t.worker_links || {})) {
          if (typeof link?.owns !== "boolean" && typeof link?.topic_match !== "boolean") continue;
          links[name] = { owns: link.owns === true, topic_match: link.topic_match === true,
            entry_id: entryID(link.entry_id) ? link.entry_id : "" };
        }
        rows.set(t.root_id, { root_id: t.root_id, entry_ids: (t.entry_ids || []).filter(entryID), worker_links: links });
      }
      return rows;
    }

    async function request(action, ids, detail) {
      const controller = new AbortController();
      const abort = () => controller.abort();
      const owner = lifecycle.signal;
      owner.addEventListener("abort", abort);
      const timer = setTimeout(abort, 10000);
      const signal = controller.signal;
      try {
        const params = new URLSearchParams({ view: detail ? "detail" : "summary", lang: curLang() });
        const headers = { "X-Collie-Message-Action": action.id };
        if (action.context) {
          let rows = topicMap();
          // Older pages can outlive the recent topic snapshot. Resolve only on click.
          if (detail && !rows.has(ids[0])) {
            const r = await api("/api/super/topics/view?entry=" + ids[0], { signal });
            const t = r?.topic;
            if (t?.root_id !== ids[0] && !t?.entry_ids?.includes(ids[0])) return null;
            rows = topicMap(t);
            ids = [t.root_id];
          }
          ids = ids.filter(id => rows.has(id));
          if (!ids.length) return null;
          const bytes = new TextEncoder().encode(JSON.stringify([...rows.values()]));
          if (bytes.length > 45000) return null;
          // Limit the argument count on WebKit. Encode once to avoid padding between chunks.
          const chunkSize = 8192;
          let binary = "";
          for (let i = 0; i < bytes.length; i += chunkSize) {
            binary += String.fromCharCode(...bytes.subarray(i, i + chunkSize));
          }
          headers["X-Collie-Topics"] = btoa(binary);
        }
        for (const id of ids) params.append(action.scope + "_id", id);
        const response = await fetch(action.url + "?" + params, {
          method: "GET", headers, credentials: "same-origin", mode: "same-origin",
          redirect: "error", referrerPolicy: "origin", cache: "no-store", signal,
        });
        if (!response.ok || !/^application\/json\s*(;|$)/i.test(response.headers.get("Content-Type") || "")) {
          controller.abort();
          return null;
        }
        const reader = response.body.getReader(), decoder = new TextDecoder();
        let raw = "", size = 0;
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          if ((size += value.length) > 256 * 1024) { controller.abort(); return null; }
          raw += decoder.decode(value, { stream: true });
        }
        return JSON.parse(raw + decoder.decode());
      } catch { return null; }
      finally {
        clearTimeout(timer);
        owner.removeEventListener("abort", abort);
      }
    }

    function add(parent, tag, cls, value = "") {
      const el = document.createElement(tag);
      el.className = cls;
      el.textContent = value;
      parent.appendChild(el);
      return el;
    }
    function renderDetails(body, data) {
      const content = document.createDocumentFragment();
      function row(parent, item, cls) {
        const label = text(item?.label), value = text(item?.value);
        if (!label && !value) return;
        const el = add(parent, "div", cls);
        add(el, "span", "", label);
        const v = add(el, "strong", "", value);
        if (text(item.exact)) v.title = text(item.exact, 320);
      }
      const metrics = list(data?.metrics, 8);
      if (metrics.length) {
        const grid = add(content, "div", "ma-metrics");
        for (const metric of metrics) row(grid, metric, "ma-metric");
        if (!grid.childElementCount) grid.remove();
      }
      for (const group of list(data?.groups, 64)) {
        if (!text(group?.title)) continue;
        const fold = group.collapsed === true;
        const section = add(content, fold ? "details" : "section", "ma-group");
        const heading = fold ? add(section, "summary", "") : section;
        add(heading, "h4", "", text(group.title));
        if (text(group.subtitle)) add(heading, "p", "", text(group.subtitle, 320));
        for (const item of list(group.rows, 64)) row(section, item, "ma-row");
      }
      if (text(data?.note)) add(content, "p", "ma-note", text(data.note, 512));
      if (!content.childElementCount) add(content, "p", "ma-note", tx("common.loadFailed"));
      body.replaceChildren(content);
    }

    function position() {
      if (!panel) return;
      const { button, el } = panel;
      const r = button.getBoundingClientRect();
      const above = r.top - 20, below = window.innerHeight - r.bottom - 20;
      el.style.maxHeight = Math.min(592, Math.max(above, below)) + "px";
      const x = Math.min(r.left, window.innerWidth - el.offsetWidth - 12);
      el.style.left = Math.max(12, x) + "px";
      el.style.top = (above > below ? r.top - el.offsetHeight - 8 : r.bottom + 8) + "px";
    }
    function close(restore = false) {
      if (!panel) return;
      const { button, el, events } = panel;
      panel = null;
      events.abort();
      button.setAttribute("aria-expanded", "false");
      el.remove();
      if (restore) button.focus({ preventScroll: true });
    }
    async function open(button) {
      if (panel?.button === button) return close(true);
      close();
      const { action, target } = button._messageAction;
      const el = add(document.body, "section", "ma-panel");
      el.setAttribute("role", "dialog");
      el.setAttribute("aria-labelledby", "ma-title");
      const head = add(el, "header", "");
      const title = add(head, "h3", "", action.title);
      title.id = "ma-title";
      const dismiss = add(head, "button", "", "×");
      dismiss.type = "button";
      dismiss.title = tx("common.closeEsc");
      dismiss.setAttribute("aria-label", dismiss.title);
      dismiss.onclick = () => close(true);
      const body = add(el, "div", "ma-body", tx("common.loading"));
      body.setAttribute("aria-live", "polite");
      body.tabIndex = 0;
      const events = new AbortController(), opts = { capture: true, signal: events.signal };
      panel = { button, el, events };
      button.setAttribute("aria-expanded", "true");
      document.addEventListener("pointerdown", e => {
        if (!el.contains(e.target) && !button.contains(e.target)) close();
      }, opts);
      window.addEventListener("keydown", e => {
        if (e.key !== "Escape" || e.isComposing) return;
        e.preventDefault();
        e.stopPropagation();
        close(true);
      }, opts);
      window.addEventListener("resize", position, opts);
      window.addEventListener("hashchange", () => close(), opts);
      window.addEventListener("scroll", e => {
        if (!el.contains(e.target)) close();
      }, opts);
      el.addEventListener("toggle", position, opts);
      position();
      dismiss.focus({ preventScroll: true });
      // Retain just the latest detail per action. Shared topic buttons reuse the flight.
      if (action.detail?.target !== target || Date.now() >= action.detail.expires) {
        const detail = { target, expires: Infinity, result: request(action, [target], true) };
        action.detail = detail;
        detail.result.then(() => { detail.expires = Date.now() + 3000; });
      }
      const data = await action.detail.result;
      if (panel?.el !== el) return;
      title.textContent = text(data?.title) || action.title;
      renderDetails(body, data);
      position();
    }

    function paint(button) {
      const { action, target } = button._messageAction;
      const badge = action.badges?.[target];
      const value = text(badge?.value, 40);
      const label = action.title + (value ? " · " + (text(badge.exact) || value) : "");
      if (button.title !== label) {
        button.title = label;
        button.setAttribute("aria-label", label);
      }
      if (button.lastElementChild.textContent !== value) button.lastElementChild.textContent = value;
    }

    function scheduleBadges(delay) {
      clearTimeout(badgeTimer);
      if (visible.size && !document.hidden) badgeTimer = setTimeout(refreshBadges, delay);
    }
    function refreshBadges() {
      if (document.hidden || view !== "collie") return;
      for (const action of actions) {
        if (!action.summary || action.pending) continue;
        const ids = new Set();
        for (const b of visible) if (b._messageAction.action === action) ids.add(b._messageAction.target);
        if (!ids.size) continue;
        const batch = [...ids].slice(0, 64);
        if (Date.now() < action.next && batch.every(id => action.batch.includes(id))) continue;
        action.pending = true;
        request(action, batch, false).then(data => {
          action.pending = false;
          if (!actions.includes(action)) return;
          // Slow down on idle topics. A newly visible topic bypasses this delay.
          const unchanged = action.batch && JSON.stringify(action.badges) === JSON.stringify(data?.badges);
          action.batch = batch;
          action.next = Date.now() + (data && !unchanged ? 9000 : 29000);
          action.badges = data?.badges;
          for (const b of visible) {
            if (b._messageAction.action !== action) continue;
            paint(b);
            if (batch.length < 64 && !batch.includes(b._messageAction.target)) scheduleBadges(150);
          }
        });
      }
      scheduleBadges(10000);
    }

    function hydrate(rows) {
      if (!actions.length) return;
      for (const row of rows) {
        if (!row.matches(".say, .mine")) continue;
        const bar = row.querySelector(":scope > .msg-acts, :scope > .msg.assistant > .msg-acts");
        if (!bar) continue;
        const id = bar.querySelector("[data-copy]")?.dataset.copy;
        const root = row.dataset.threadRoot;
        let slot = bar.querySelector(".ma-slot");
        const old = new Map([...(slot?.children || [])].map(b => [b._messageAction.action, b]));
        let before = null;
        for (let i = actions.length - 1; i >= 0; i--) {
          const action = actions[i], target = action.scope === "topic" ? root : id;
          if (!entryID(target) || !entryID(id)) continue;
          const current = old.get(action);
          if (current?._messageAction.target === target) {
            old.delete(action);
            before = current;
            continue;
          }
          const b = document.createElement("button");
          b.className = "ma-button";
          b.type = "button";
          b._messageAction = { action, target };
          b.setAttribute("aria-haspopup", "dialog");
          b.setAttribute("aria-expanded", "false");
          b.appendChild(parseSuperNode(pluginIconSVG(null, action.icon)));
          add(b, "span", "");
          paint(b);
          b.onclick = e => { e.stopPropagation(); open(b); };
          if (!slot) {
            slot = document.createElement("span");
            slot.className = "ma-slot";
            bar.insertBefore(slot, row.matches(".mine") ? null : bar.querySelector(".t"));
          }
          slot.insertBefore(b, before);
          before = b;
          if (action.summary) observer?.observe(b);
        }
        for (const b of old.values()) b.remove();
        if (slot && !slot.childElementCount) slot.remove();
      }
      for (const b of visible) if (!b.isConnected) { observer.unobserve(b); visible.delete(b); }
      if (panel && !panel.button.isConnected) close();
    }

    function configure(payload) {
      const next = declarations(payload);
      const key = next.length ? curLang() + JSON.stringify(next) : "";
      if (signature === key) return;
      signature = key;
      close();
      clearInterval(refreshTimer);
      clearTimeout(badgeTimer);
      lifecycle?.abort();
      observer?.disconnect();
      visible.clear();
      const box = $("#super-thread");
      if (actions.length) box.querySelectorAll(".msg-acts .ma-slot").forEach(slot => slot.remove());
      actions = next;
      if (!actions.length) return;
      lifecycle = new AbortController();
      document.addEventListener("visibilitychange", () => {
        if (document.hidden) close();
        scheduleBadges(150);
      }, { signal: lifecycle.signal });
      if (actions.some(a => a.summary) && typeof IntersectionObserver === "function") {
        observer = new IntersectionObserver(entries => {
          for (const { target, isIntersecting } of entries) {
            if (isIntersecting && target.isConnected) {
              visible.add(target);
              paint(target);
            } else visible.delete(target);
          }
          scheduleBadges(150);
        });
      }
      hydrate(box.children);
      // Also catch out-of-band stops and probe changes with unchanged plugin counts.
      refreshTimer = setInterval(() => {
        if (!document.hidden && view === "collie") fetchAutoPlugins();
      }, 48000);
    }
    return { configure, hydrate };
  })();
