package collie

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPeerSearchIndexesPeerEventsReWhoAndUpgradesV1DB(t *testing.T) {
	t.Parallel()
	sp, db, call := newPendingTestEnv(t)

	// 1) Simulate an existing v1 database (search_index_v1="done") containing:
	//    - an unindexed historical peer event gray bar,
	//    - a Collie reply indexed without e.Re.Who,
	//    - a non-peer worker event that MUST stay excluded from chat search.
	at := time.Now().Add(-2 * time.Hour)
	peerEv := &Entry{
		ID: "e501", Role: "event", Thread: mainThread, Ref: "peer:linxia:release-sync", Tone: "info",
		Text: "林夏的边牧发来协查：接口字段切换", At: at,
	}
	collieReWho := &Entry{
		ID: "e502", Role: "collie", Thread: mainThread, Ref: "peer:zhoumo:schema",
		Re:   &Quote{Entry: "e500", Who: "周末搭档狗友", Text: "[知会] 字段同步"},
		Text: "已核验本地配置，完全兼容无需改动。", At: at.Add(time.Minute),
	}
	workerChatterEv := &Entry{
		ID: "e503", Role: "event", Thread: mainThread, Ref: "worker-alpha", Tone: "info",
		Text: "worker-alpha 触发普通事件 林夏的边牧", At: at.Add(2 * time.Minute),
	}
	for _, e := range []*Entry{peerEv, collieReWho, workerChatterEv} {
		raw, _ := json.Marshal(e)
		if _, err := db.Exec(`INSERT INTO entries(id,n,at,thread,data) VALUES(?,?,?,?,?)`,
			e.ID, idNum(e.ID), e.At.Unix(), e.Thread, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	// Mark legacy v1 backfill done and seed stale v1 doc for e502 without Re.Who.
	if _, err := db.Exec(`INSERT INTO kv(k,v) VALUES('search_index_v1','done')`); err != nil {
		t.Fatal(err)
	}
	staleDoc := searchDoc{
		DocID:     "entry:e502",
		Kind:      searchKindEntry,
		Body:      collieReWho.Text,
		Meta:      collieReWho.Ref,
		RouteJSON: `{"n":502,"role":"collie","scope":"chat","thread":"chat:main"}`,
		TS:        collieReWho.At.UnixMilli(),
		Boost:     0.05,
	}.withHash()
	if err := upsertSearchDoc(db, staleDoc); err != nil {
		t.Fatal(err)
	}

	// 2) Startup backfill detects search_index_v2 is missing and upgrades existing rows.
	sp.startSearchBackfill()
	sp.waitForSearchBackfill()

	var marker string
	if err := db.QueryRow(`SELECT v FROM kv WHERE k=?`, searchBackfillMarker).Scan(&marker); err != nil || marker != "done" {
		t.Fatalf("expected %s=done after upgrade backfill, got %q err=%v", searchBackfillMarker, marker, err)
	}

	// 3) Searching pal name hits the peer event gray bar in scope=chat & scope=all,
	//    while excluding ordinary worker role=event chatter.
	for _, scope := range []string{"chat", "all"} {
		r := searchGET(t, call, "scope="+scope+"&q="+url.QueryEscape("林夏的边牧"))
		var hitIDs []string
		for _, h := range r.Results {
			hitIDs = append(hitIDs, h.ID)
		}
		if len(hitIDs) != 1 || hitIDs[0] != "e501" {
			t.Fatalf("scope=%s search for pal gray bar = %v, want [e501] only", scope, hitIDs)
		}
	}

	// 4) Searching quoted author (e.Re.Who) hits e502 even though e502.Text doesn't contain it.
	rWho := searchGET(t, call, "scope=chat&q="+url.QueryEscape("周末搭档狗友"))
	if rWho.Total != 1 || len(rWho.Results) != 1 || rWho.Results[0].ID != "e502" {
		t.Fatalf("search for e.Re.Who = %+v, want [e502]", rWho)
	}

	// 5) Live incremental peer event (unflushed) is immediately searchable too.
	sp.mu.Lock()
	livePeer := sp.addEntryLocked("event", mainThread, "小橘的边牧发来知会：线上回归全绿", "peer:xiaoju:release", "info")
	sp.mu.Unlock()
	rLive := searchGET(t, call, "scope=chat&q="+url.QueryEscape("小橘的边牧"))
	if rLive.Total != 1 || len(rLive.Results) != 1 || rLive.Results[0].ID != livePeer.ID {
		t.Fatalf("live peer event search = %+v, want [%s]", rLive, livePeer.ID)
	}
}

func TestPeerCrossTopicReuseAndMainThreadFallback(t *testing.T) {
	t.Parallel()
	sp, _, _ := newPendingTestEnv(t)

	sp.mu.Lock()
	sp.routerWasAlive = true
	// Round 1 from peer:alice on topic-a, replied under --topic "版本核对".
	ev1 := sp.addEntryLocked("event", mainThread, "Alice 发来协查：核对 A", "peer:alice:topic-a", "info")
	t1 := sp.ingestLocked("peer:alice", "peer:alice:topic-a", "Alice", "round 1", "", "", "pm_a1")
	t1.Entry = ev1.ID
	t1.Status = "delivered"

	// Round 2 from SAME peer:alice on DIFFERENT topic_id (topic-b).
	ev2 := sp.addEntryLocked("event", mainThread, "Alice 发来回信：补充 B", "peer:alice:topic-b", "info")
	t2 := sp.ingestLocked("peer:alice", "peer:alice:topic-b", "Alice", "round 2", "", "", "pm_a2")
	t2.Entry = ev2.ID
	t2.Status = "delivered"

	// Trigger from a DIFFERENT peer:bob.
	evBob := sp.addEntryLocked("event", mainThread, "Bob 发来协查：另一件事", "peer:bob:topic-c", "info")
	tBob := sp.ingestLocked("peer:bob", "peer:bob:topic-c", "Bob", "bob ask", "", "", "pm_b1")
	tBob.Entry = evBob.ID
	tBob.Status = "delivered"
	sp.mu.Unlock()

	r1, w1 := sp.ReplyWithTopic(mainThread, "收到 Alice 的 A，正在核对。", t1.ID, nil, false, nil, SourceMeta{}, false, "版本核对")
	if r1 == nil || r1.Re == nil || r1.Ref != "peer:alice:topic-a" || w1 != "" {
		t.Fatalf("round 1 reply failed: r1=%+v warn=%q", r1, w1)
	}

	// Same peer (peer:alice:) across topic-b reusing "版本核对" MUST NOT strip --re or Ref!
	r2, w2 := sp.ReplyWithTopic(mainThread, "Alice 补充了 B，已一并核对。", t2.ID, nil, false, nil, SourceMeta{}, false, "版本核对")
	if r2 == nil || r2.Re == nil || r2.Ref != "peer:alice:topic-b" || w2 != "" {
		t.Fatalf("same-peer cross-topic_id reply must keep Re & Ref: r2=%+v warn=%q", r2, w2)
	}

	// Different peer (peer:bob:) MUST still conflict with Alice's existing --topic "版本核对".
	rBob, wBob := sp.ReplyWithTopic(mainThread, "Bob 来信。", tBob.ID, nil, false, nil, SourceMeta{}, false, "版本核对")
	if rBob == nil || rBob.Re != nil || rBob.Ref != "" || !strings.Contains(wBob, "conflicts with existing --topic") {
		t.Fatalf("different peer must still conflict with existing topic: rBob=%+v warn=%q", rBob, wBob)
	}

	// postReplyWithGrounding given a peer:* thread must fall back to chat:main while keeping Ref.
	rFallback, wFb := sp.ReplyWithTopic("peer:alice:topic-b", "兜底发回主会话。", t2.ID, []string{"确认", "暂不"}, false, nil, SourceMeta{}, false, "版本核对")
	if rFallback == nil || rFallback.Thread != mainThread || rFallback.Ref != "peer:alice:topic-b" || rFallback.Re == nil || wFb != "" {
		t.Fatalf("peer:* thread reply must fall back to chat:main: entry=%+v warn=%q", rFallback, wFb)
	}
}

func TestPeerGuardAndRouterDocWordingUpdates(t *testing.T) {
	t.Parallel()
	sp, _, _ := newPendingTestEnv(t)
	sp.bin = "collie"
	if err := sp.writeRouterFiles(); err != nil {
		t.Fatalf("writeRouterFiles: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(sp.routerDir(), "ROUTER.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	if len(b) > 4608 {
		t.Fatalf("ROUTER.md size = %d > 4608 byte budget", len(b))
	}
	for _, want := range []string{"full timeline", "no unclassified view", "`peer:...`!=`--topic`", "summary only", "`reply --re <tid>`->main"} {
		if !strings.Contains(doc, want) {
			t.Fatalf("ROUTER.md missing updated peer visibility wording %q:\n%s", want, doc)
		}
	}

	guard := buildPeerGuardTextWithBin("collie", &Peer{ID: "alice", Name: "Alice", Mode: "advise"}, PeerInboxPayload{
		MsgID: "pm_9", TopicID: "sync", Kind: "ask", Subject: "对表", Body: "确认字段",
	}, "peer:alice:sync")
	if !strings.Contains(guard, "会话 peer:alice:sync") || strings.Contains(guard, "话题 peer:alice:sync") {
		t.Fatalf("peer guard must label internal thread as '会话 peer:...' rather than '话题':\n%s", guard)
	}
	for _, want := range []string{"仅显摘要", "主会话", "简述"} {
		if !strings.Contains(guard, want) {
			t.Fatalf("peer guard missing %q:\n%s", want, guard)
		}
	}
}

func TestPeerVisibilityUnreadStubInlineExpandAndP2FrontendContracts(t *testing.T) {
	t.Parallel()
	requireNode(t)
	script := `
const fs = require("fs");
const vm = require("vm");
const assert = require("assert");
process.on("unhandledRejection", () => {});

const bundle = require("./scripts/web-bundle.cjs");
const appSrc = bundle.readWebAppJS();
const panelsSrc = bundle.readWebAppPanelsJS();
const allAppSrc = bundle.readWebAllAppJS();
const cssSrc = bundle.readWebAppCSS();
const i18nSrc = fs.readFileSync("web/i18n.js", "utf8");
const demoAppSrc = bundle.readDemoAllAppJS();
const demoCssSrc = fs.readFileSync("docs/demo/app.css", "utf8");

// 1. P2-2: zero dangling #tm-modal / #tm-form selectors in web/ or docs/demo/
for (const [label, src] of [["web/app*.js", allAppSrc], ["docs/demo/app*.js", demoAppSrc]]) {
  assert.ok(!/#tm-modal(?![-\w])/.test(src), label + " must not contain dangling #tm-modal");
  assert.ok(!/#tm-form(?![-\w])/.test(src), label + " must not contain dangling #tm-form");
  assert.ok(src.includes('$("#timer-modal")'), label + " must reference #timer-modal");
}

// 2. Cut 1.3: unread 1-2 msg stub topics stay in active rows (isActive includes r.unread directly)
assert.ok(appSrc.includes("const isActive = (r) => r.isPinned || r.inProgress || r.progress || r.unread || r.isRecentlyActive;"), "isActive must directly include r.unread");
assert.ok(!appSrc.includes("(r.unread && !r.isStub)"), "isActive must not exclude unread stubs");
assert.ok(!appSrc.includes("(unread && !isStub)"), "row class must not demote unread stubs to is-inactive");

// 3. Cut 2 + #t52134 + #t52139 CSS parity (frameless 1px hairline quote peer event, softened notebook transitions, tightened working-row clearance)
for (const [label, css] of [["web/app.css", cssSrc], ["docs/demo/app.css", demoCssSrc]]) {
  for (const sel of [".ev-peer-toggle", ".ev-peer-head-act", ".ev-peer-detail", ".ev-peer-detail-body", ".ev-peer-search-btn", ".event.is-peer-chat.is-expanded"]) {
    assert.ok(css.includes(sel), label + " missing Cut 2 selector " + sel);
  }
  assert.ok(css.includes("border-left: 1px solid var(--line-2);"), label + " .ev-peer-detail must use quiet 1px left hairline");
  assert.ok(css.includes("margin: 3px 8px 4px calc(var(--say-av, 26px) + var(--say-gap, 12px) + 8px);"), label + " .ev-peer-detail hairline must align strictly with text left edge");
  assert.ok(!css.includes(".event.is-peer-chat.is-expanded .ev-peer-head"), label + " expanded peer event must not style boxed header strip");
  assert.ok(!css.includes(".ev-peer-detail-meta"), label + " must not keep redundant .ev-peer-detail-meta noise bar");
  assert.ok(css.includes("--np-ease: cubic-bezier(.22, 1, .36, 1);"), label + " missing softened --np-ease curve (#t52134)");
  assert.ok(css.includes("transform 360ms var(--np-ease)"), label + " missing softened 360ms desktop .notepane expand (#t52134)");
  assert.ok(css.includes("transform 350ms var(--np-ease)"), label + " missing softened 350ms drawer/mobile .notepane expand (#t52134)");
  assert.ok(css.includes("#v-collie > .viewer.chatbg:has(> #super-thread > :is(.say, .mine, .event)) {\n  --super-tail-clearance: 10px;"), label + " missing unified tightened 10px tail clearance (#t52138/#t52808)");
  assert.ok(css.includes("#v-collie .working-row.say { margin-top: 0; padding-bottom: 6px; }"), label + " missing tightened #v-collie .working-row.say bottom padding (#t52138)");
}
assert.ok(appSrc.includes("peerEventBodyRev,"), "computeSuperBodyKey must include peerEventBodyRev so async pm_* body load never short-circuits renderSuper");

// 4. Behavioral Node VM:
//    - P2-1 ensurePeerInvite short-circuits on loopback-only Hub (zero POST /api/super/peers/invite)
//    - Cut 2 togglePeerEventBody expands original pm_* body via GET /api/super/peers/{id}/messages & collapses on toggle
const fetchCalls = [];
function makeClassList() {
  const set = new Set();
  return {
    add: (...cs) => cs.forEach((c) => c && set.add(c)),
    remove: (...cs) => cs.forEach((c) => set.delete(c)),
    toggle: (c, f) => { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); return on; },
    contains: (c) => set.has(c),
  };
}
function makeEl(id = "") {
  const attrs = new Map();
  return {
    id, tagName: "DIV", value: "", textContent: "", innerHTML: "", hidden: false, disabled: false, open: false,
    className: "", title: "", dataset: {}, classList: makeClassList(), children: [],
    style: { setProperty() {}, removeProperty() {} },
    addEventListener() {}, removeEventListener() {},
    getAttribute(k) { return attrs.get(k) || ""; },
    setAttribute(k, v) { attrs.set(k, String(v)); },
    removeAttribute(k) { attrs.delete(k); },
    hasAttribute(k) { return attrs.has(k); },
    toggleAttribute(k, f) { const on = f === undefined ? !attrs.has(k) : !!f; if (on) attrs.set(k, ""); else attrs.delete(k); return on; },
    querySelector(sel) { return String(sel || "").startsWith("#") ? getEl(sel) : makeEl(id + " " + sel); },
    querySelectorAll() { return []; },
    closest() { return null; }, contains() { return false; },
    append() {}, appendChild() {}, remove() {}, focus() {}, showModal() { this.open = true; }, close() { this.open = false; },
    getBoundingClientRect() { return { left: 0, top: 0, width: 400, height: 400, right: 400, bottom: 400 }; },
  };
}
const bySel = new Map();
const getEl = (s) => {
  if (!bySel.has(s)) {
    const el = makeEl(s.replace(/^#/, ""));
    el.scrollHeight = 600; el.clientHeight = 600; el.scrollTop = 0;
    el.parentElement = makeEl(s + ":parent");
    el.parentElement.scrollHeight = 600; el.parentElement.clientHeight = 600; el.parentElement.scrollTop = 0;
    bySel.set(s, el);
  }
  return bySel.get(s);
};
getEl("#int-modal").tagName = "DIALOG";

const ctx = {
  console, Math, Date, JSON, Set, Map, RegExp, Error, Promise, Object, Array, Number, String, Boolean,
  setTimeout, clearTimeout, setInterval: () => 1, clearInterval() {}, queueMicrotask, URL, URLSearchParams,
  TextDecoder, TextEncoder, Blob, Uint8Array, AbortController,
  atob: (s) => Buffer.from(s, "base64").toString("binary"),
  btoa: (s) => Buffer.from(s, "binary").toString("base64"),
  navigator: { language: "zh-CN", languages: ["zh-CN"], platform: "Linux", userAgent: "Mozilla/5.0", maxTouchPoints: 0, clipboard: { writeText: async () => {} } },
  location: { origin: "http://127.0.0.1:7788", hostname: "127.0.0.1", protocol: "http:", pathname: "/", search: "", hash: "#/collie", href: "http://127.0.0.1:7788/#/collie" },
  history: { state: null, pushState() {}, replaceState() {}, back() {} },
  localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  matchMedia: () => ({ matches: false, addEventListener() {} }),
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  getSelection: () => ({ isCollapsed: true, toString: () => "" }),
  innerWidth: 1280, innerHeight: 860,
  visualViewport: { height: 860, offsetTop: 0, addEventListener() {} },
  requestAnimationFrame: (fn) => { fn(Date.now()); return 1; }, cancelAnimationFrame() {},
  performance: { now: () => 1000 },
  crypto: { randomUUID: () => "pv-uuid" },
  CSS: { escape: (s) => String(s), supports: () => false },
  HTMLDialogElement: { prototype: {} }, HTMLElement: { prototype: {} },
  Event: class Event { constructor(t) { this.type = t; } },
  CustomEvent: class CustomEvent { constructor(t, d) { this.type = t; this.detail = d?.detail; } },
  ResizeObserver: class { observe() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  IntersectionObserver: class { observe() {} disconnect() {} },
  EventSource: class { addEventListener() {} close() {} },
  Notification: class { static permission = "default"; static async requestPermission() { return "default"; } },
  addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  document: {
    documentElement: { lang: "zh-CN", dataset: {}, style: { setProperty() {} }, setAttribute() {}, getAttribute: () => "" },
    body: { classList: makeClassList(), dataset: {}, appendChild() {}, append() {}, removeChild() {} },
    head: { appendChild() {}, append() {} },
    hidden: false, hasFocus: () => true,
    querySelector: (s) => getEl(s), querySelectorAll: () => [], getElementById: (id) => getEl("#" + id),
    createElement: (tag) => makeEl(tag), addEventListener() {},
  },
  fetch: async (url, init = {}) => {
    const u = String(url);
    fetchCalls.push({ url: u, method: init.method || "GET" });
    if (u === "/api/super/peers") {
      return {
        ok: true, status: 200, headers: { get: () => "" },
        text: async () => JSON.stringify({ hub_id: "h1", hub_name: "LocalHub", enabled: true, default_mode: "advise", addrs: ["http://127.0.0.1:7788"], peers: [], blocklist: [] }),
        json: async () => ({ hub_id: "h1", hub_name: "LocalHub", enabled: true, default_mode: "advise", addrs: ["http://127.0.0.1:7788"], peers: [], blocklist: [] }),
      };
    }
    if (u.startsWith("/api/super/peers/alice/messages")) {
      const payload = {
        anchor_msg_id: "pm_full_1",
        messages: [{
          msg_id: "pm_full_1", peer_id: "alice", topic_id: "release-sync", direction: "in",
          kind: "ask", subject: "核对字段", title: "核对字段",
          body: "请确认 <script>alert(1)</script> 完整原文第二行\n字段已切到 work_id。",
          entry_id: "e77", created_at: "2026-12-12T10:00:00Z",
        }],
      };
      return { ok: true, status: 200, headers: { get: () => "" }, text: async () => JSON.stringify(payload), json: async () => payload };
    }
    if (u === "/api/super/peers/invite") {
      throw new Error("ensurePeerInvite must NOT call /api/super/peers/invite on loopback-only Hub");
    }
    return { ok: true, status: 200, headers: { get: () => "" }, text: async () => "{}", json: async () => ({}) };
  },
};
ctx.window = ctx;
ctx.globalThis = ctx;
vm.runInNewContext(i18nSrc, ctx, { filename: "web/i18n.js" });
const marker = "  boot();\n})();";
const instrumented = appSrc.replace(
  marker,
  "  globalThis.__T = { openPeerModal, togglePeerEventBody, shouldShowPeerSubject, peerEventExpandedLabel, buildSuperEventItem, buildSuperThreadItems, latestSpawnKeyByRef, computeSuperAttachedSpawns, setSup: (s) => { sup = normSup(s); }, setState: (s) => { state = s; }, peerEventExpandedIds, peerEventBodyCache, getDraft: () => intModalDraft, mountAppPanelsIfRegistered };\n})();"
);
vm.runInNewContext(instrumented, ctx, { filename: "web/app.js" });
vm.runInNewContext(panelsSrc.replace("  return __panelsExport;\n};", "  Object.assign(globalThis.__T, { ensurePeerInvite });\n  return __panelsExport;\n};"), ctx, { filename: "web/app-panels.js" });
ctx.__T.mountAppPanelsIfRegistered();
const T = ctx.__T;

(async () => {
  ctx.CollieI18n.setLang("zh");

  // A) P2-1: opening Pals modal on loopback-only Hub must NOT POST /api/super/peers/invite.
  await T.openPeerModal("card", { refresh: true });
  const okInv = await T.ensurePeerInvite(false);
  assert.equal(okInv, false, "P2-1: loopback-only ensurePeerInvite returns false");
  assert.equal(fetchCalls.some((c) => c.url.includes("/api/super/peers/invite")), false, "P2-1: zero /api/super/peers/invite calls on loopback-only Hub");
  assert.equal(T.getDraft().inviteErrCode, "peer_loopback_only_generate");

  // B) Cut 2: clicking peer gray bar fetches pm_* body, renders frameless 1px hairline quote + clean header meta + single quiet search entry, and collapses on second click.
  const evEntry = { id: "e77", role: "event", ref: "peer:alice:release-sync", tone: "info", text: "Alice 发来协查：核对字段", at: "2026-12-12T10:00:00Z" };
  const collapsedItem = T.buildSuperEventItem(evEntry, "e77", evEntry.at, new Map());
  const collapsedHtml = collapsedItem.render();
  assert.ok(collapsedHtml.includes('class="event is-peer-chat has-chev"'), "collapsed gray bar keeps .event.is-peer-chat");
  assert.ok(collapsedHtml.includes('aria-expanded="false"'), "collapsed toggle exposes aria-expanded=false");
  assert.ok(collapsedHtml.includes('<span class="ev-text">Alice 发来协查：核对字段</span>'), "collapsed row keeps full summary preview");
  assert.ok(collapsedHtml.includes('data-peer-ev-search="alice"'), "collapsed row exposes quiet search-in-chat button");
  assert.ok(!collapsedHtml.includes("ev-peer-head-act"), "collapsed row uses icon-only search button, not text act");
  assert.equal((collapsedHtml.match(/data-peer-ev-search=/g) || []).length, 1, "collapsed row renders exactly 1 search entry");
  assert.ok(!collapsedHtml.includes("ev-peer-detail"), "collapsed row omits detail panel");

  const fakeEvEl = { dataset: { id: "e77", ref: "peer:alice:release-sync" }, querySelector: () => ({ textContent: evEntry.text }) };
  const expandedOk = await T.togglePeerEventBody(fakeEvEl);
  assert.equal(expandedOk, true, "Cut 2: togglePeerEventBody expands and loads pm_* body");
  assert.ok(fetchCalls.some((c) => c.url.includes("/api/super/peers/alice/messages") && c.url.includes("entry_id=e77")), "Cut 2: fetches /api/super/peers/alice/messages?entry_id=e77");
  const expandedHtml = T.buildSuperEventItem(evEntry, "e77", evEntry.at, new Map()).render();
  assert.ok(expandedHtml.includes('aria-expanded="true"'), "expanded toggle exposes aria-expanded=true");
  assert.ok(expandedHtml.includes('<span class="ev-text">Alice 发来协查</span>'), "expanded top row trims redundant summary to clean meta only");
  assert.ok(expandedHtml.includes("ev-peer-head-act"), "expanded top row renders quiet right-aligned search action");
  assert.ok(!expandedHtml.includes("ev-peer-detail-meta"), "expanded detail omits redundant meta/topic-hash noise bar");
  assert.ok(!expandedHtml.includes("#release-sync"), "expanded detail must not leak #topic-slug noise");
  assert.ok(expandedHtml.includes("ev-peer-detail-subj"), "expanded row renders .ev-peer-detail-subj when subject differs from body start");
  assert.ok(expandedHtml.includes("ev-peer-detail-body"), "expanded row renders .ev-peer-detail-body");
  assert.ok(expandedHtml.includes("&lt;script&gt;alert(1)&lt;/script&gt;"), "expanded body strictly HTML-escapes untrusted peer text");
  assert.ok(expandedHtml.includes("字段已切到 work_id"), "expanded body displays full pm_* message body");
  assert.ok(expandedHtml.includes("搜往来"), "expanded top row keeps quiet search-correspondence entry");
  assert.ok(!expandedHtml.includes("ev-peer-search-btn"), "expanded row omits duplicate header .ev-peer-search-btn");
  assert.equal((expandedHtml.match(/data-peer-ev-search=/g) || []).length, 1, "expanded row renders exactly 1 search entry");

  // B2) shouldShowPeerSubject & peerEventExpandedLabel contracts (ZH + EN + nested colons + fallbacks).
  assert.equal(T.shouldShowPeerSubject("这边在普通云开发机（Debian 10）装 ...", "这边在普通云开发机（Debian 10）装好了 CLI 工具和插件"), false, "trailing ' ...' truncated prefix must not render duplicate subject");
  assert.equal(T.shouldShowPeerSubject("这边在普通云开发机…", "这边在普通云开发机装好了 CLI 工具和插件"), false, "trailing Unicode ellipsis truncated prefix must not render duplicate subject");
  assert.equal(T.shouldShowPeerSubject("第一行 第二行 ……", "第一行\n  第二行\n第三行"), false, "whitespace-normalized truncated prefix must not render duplicate subject");
  assert.equal(T.shouldShowPeerSubject("   ...  ", "任意正文"), false, "ellipsis-only subject must not render");
  assert.equal(T.shouldShowPeerSubject("核对字段", ""), false, "empty body falls back to title so subject must not duplicate");
  assert.equal(T.shouldShowPeerSubject("核对字段", "请确认完整原文第二行"), true, "distinct subject must render");
  assert.equal(T.shouldShowPeerSubject("关于下周排期...", "我们先对齐一下发版窗口和回归清单"), true, "distinct subject ending with ellipsis must still render");

  assert.equal(T.peerEventExpandedLabel("Bob 的 Collie 发来协查：这边在普通云开发机（Debian 10）装 ..."), "Bob 的 Collie 发来协查");
  assert.equal(T.peerEventExpandedLabel("林晓的 Collie 发来知会（仅留便签）：今日同步已完成"), "林晓的 Collie 发来知会（仅留便签）");
  assert.equal(T.peerEventExpandedLabel("Alice 发来协查：对方发来知会：请核对"), "Alice 发来协查");
  assert.equal(T.peerEventExpandedLabel("Alice 回执：已收到"), "Alice 回执");
  assert.equal(T.peerEventExpandedLabel("已发协查给 Alice：Bob 发来知会：请核对"), "已发协查给 Alice");
  assert.equal(T.peerEventExpandedLabel("已发知会给林晓的 Collie（已暂存，待上线送达）：字段切换"), "已发知会给林晓的 Collie（已暂存，待上线送达）");
  assert.equal(T.peerEventExpandedLabel("Bob's Collie sent an ask: Could you share the gateway config?"), "Bob's Collie sent an ask");
  assert.equal(T.peerEventExpandedLabel("Alice's Collie sent an FYI (note only): Release window at 23:00"), "Alice's Collie sent an FYI (note only)");
  assert.equal(T.peerEventExpandedLabel("Sent ask to Alice: Bob sent an FYI: check schema"), "Sent ask to Alice");
  assert.equal(T.peerEventExpandedLabel("已通过 Alice 的狗友申请，双方已直连"), "已通过 Alice 的狗友申请，双方已直连");

  const truncEntry = { id: "e78", role: "event", ref: "peer:bob:topic-3e6e6e57", tone: "info", text: "Bob 的 Collie 发来协查：这边在普通云开发机（Debian 10）装 ...", at: "2026-12-16T07:44:00Z" };
  T.peerEventExpandedIds.add("e78");
  T.peerEventBodyCache.set("e78", {
    state: "ready", seq: 99, err: "",
    msg: {
      msg_id: "pm_trunc_1", peer_id: "bob", topic_id: "topic-3e6e6e57", direction: "in", kind: "ask",
      title: "这边在普通云开发机（Debian 10）装 ...",
      body: "这边在普通云开发机（Debian 10）装好了 CLI 工具和插件。",
      created_at: "2026-12-16T07:44:00Z",
    },
  });
  const truncExpandedHtml = T.buildSuperEventItem(truncEntry, "e78", truncEntry.at, new Map()).render();
  assert.ok(truncExpandedHtml.includes('<span class="ev-text">Bob 的 Collie 发来协查</span>'), "truncated-title expanded row trims first sentence from top row");
  assert.ok(!truncExpandedHtml.includes("ev-peer-detail-subj"), "expanded row omits .ev-peer-detail-subj when title is auto-truncated body prefix");
  assert.ok(!truncExpandedHtml.includes("#topic-3e6e6e57"), "expanded row must not render internal #topic-xxxx hash");
  assert.ok(!truncExpandedHtml.includes("ev-peer-detail-meta"), "expanded row omits redundant meta strip");
  assert.ok(truncExpandedHtml.includes("装好了 CLI 工具和插件"), "expanded row still renders full body");
  assert.equal((truncExpandedHtml.match(/data-peer-ev-search=/g) || []).length, 1, "truncated-title expanded row has exactly 1 search entry");

  // English expanded check.
  ctx.CollieI18n.setLang("en");
  const enExpandedHtml = T.buildSuperEventItem(truncEntry, "e78", truncEntry.at, new Map()).render();
  assert.ok(enExpandedHtml.includes('<span class="ev-text">Bob 的 Collie sent an ask</span>'), "English expanded top row strips body summary cleanly");
  assert.ok(enExpandedHtml.includes("<span>Search</span>"), "English expanded row uses concise Search action");
  assert.equal((enExpandedHtml.match(/data-peer-ev-search=/g) || []).length, 1, "English expanded row renders exactly 1 search entry");
  ctx.CollieI18n.setLang("zh");
  T.peerEventExpandedIds.delete("e78");

  // Second click collapses cleanly without re-fetching.
  const callsBeforeCollapse = fetchCalls.length;
  const collapsedAgain = await T.togglePeerEventBody(fakeEvEl);
  assert.equal(collapsedAgain, false, "second click collapses inline detail");
  assert.equal(T.peerEventExpandedIds.has("e77"), false);
  assert.equal(fetchCalls.length, callsBeforeCollapse, "collapse triggers zero network requests");

  // 5. #t52107: Duplicate same-ref worker spawn events keep ONLY the latest spawn capsule (both standalone and attached).
  const dupEntries = [
    { id: "e52080", role: "user", text: "补跑 Rust/Ray 端到端实现", at: "2026-12-12T11:10:00Z" },
    { id: "e52084", role: "event", ref: "impl-complete-rust-ray", tone: "spawn", text: "派出 impl-complete-rust-ray（codex）：第一版", at: "2026-12-12T11:10:44Z" },
    { id: "e52088", role: "event", ref: "impl-complete-rust-ray", tone: "info", text: "impl-complete-rust-ray 已停止", at: "2026-12-12T11:11:10.393Z" },
    { id: "e52090", role: "event", ref: "impl-complete-rust-ray", tone: "spawn", text: "派出 impl-complete-rust-ray（codex）：重派", at: "2026-12-12T11:11:10.428Z" },
    { id: "e52091", role: "event", ref: "other-worker", tone: "spawn", text: "派出 other-worker（claude）：旁路检查", at: "2026-12-12T11:11:11Z" },
  ];
  T.setSup({
    router: { status: "idle", alive: true },
    entries: dupEntries,
    workers: [
      { name: "impl-complete-rust-ray", label: "补齐 Rust/Ray 实现", kind: "codex", status: "working", pane_id: "w1:p1" },
      { name: "other-worker", label: "旁路检查", kind: "claude", status: "working", pane_id: "w1:p2" },
    ],
  });
  T.setState({ agents: [
    { pane_id: "w1:p1", name: "impl-complete-rust-ray", kind: "codex", is_agent: true, status: "working" },
    { pane_id: "w1:p2", name: "other-worker", kind: "claude", is_agent: true, status: "working" },
  ] });
  const latestMap = T.latestSpawnKeyByRef(dupEntries);
  assert.equal(latestMap.get("impl-complete-rust-ray"), "e52090", "latestSpawnKeyByRef picks latest spawn for same ref");
  assert.equal(latestMap.get("other-worker"), "e52091", "latestSpawnKeyByRef preserves distinct worker refs");
  const fakeThreadInfo = { byId: new Map(dupEntries.map((x) => [x.id, x])), msgToRoot: new Map(), allMsgToRoot: new Map(), allThreads: new Map(), workerReportOf: new Map() };
  const renderedItems = T.buildSuperThreadItems({
    r: { status: "idle" },
    allEntries: dupEntries,
    knownEntries: dupEntries,
    onbActiveNow: false,
    isEmptyChat: false,
    curThreadInfo: fakeThreadInfo,
    knownThreadInfo: fakeThreadInfo,
    pendList: [],
    pinList: [],
    curDayStamp: "2026-12-12",
    msgCtx: { sig: "" },
    routerAuthErr: null,
    routerRegionErr: null,
  });
  const dupDispatchHtml = renderedItems.filter((it) => it.isDispatch).map((it) => it.render()).join("\n");
  assert.equal((dupDispatchHtml.match(/data-ref="impl-complete-rust-ray"/g) || []).length, 1, "same-ref worker renders strictly 1 dispatch capsule (no duplicate running bar)");
  assert.ok(dupDispatchHtml.includes('data-id="e52090"') && !dupDispatchHtml.includes('data-id="e52084"'), "only latest spawn e52090 is rendered; superseded e52084 is skipped");
  assert.ok(dupDispatchHtml.includes('data-ref="other-worker"'), "distinct worker ref capsule remains intact");

  // Attached-to-Collie-reply variant: earlier superseded spawn must not attach alongside the newer same-ref spawn.
  const attachedEntries = [
    { id: "a1", role: "user", text: "跑一下验证", at: "2026-12-12T11:20:00Z" },
    { id: "a2", role: "event", ref: "impl-complete-rust-ray", tone: "spawn", text: "派出 impl-complete-rust-ray（codex）：初版", at: "2026-12-12T11:20:02Z" },
    { id: "a3", role: "collie", text: "已派发任务。", at: "2026-12-12T11:20:03Z" },
    { id: "a4", role: "event", ref: "impl-complete-rust-ray", tone: "info", text: "impl-complete-rust-ray 已停止", at: "2026-12-12T11:20:10Z" },
    { id: "a5", role: "event", ref: "impl-complete-rust-ray", tone: "spawn", text: "派出 impl-complete-rust-ray（codex）：重派", at: "2026-12-12T11:20:11Z" },
  ];
  const attRes = T.computeSuperAttachedSpawns(attachedEntries, { byId: new Map(attachedEntries.map((x) => [x.id, x])), allMsgToRoot: new Map(), allThreads: new Map(), workerReportOf: new Map() }, new Map([["impl-complete-rust-ray", { name: "impl-complete-rust-ray", label: "补齐 Rust/Ray 实现", status: "working" }]]));
  const attList = attRes.byCollieKey.get("a3") || [];
  assert.equal(attList.length, 1, "Collie bubble attaches at most 1 spawn for same worker ref");
  assert.equal(attList[0].id, "a5", "Collie bubble attaches only the latest spawn a5");

  console.log("PEER_VISIBILITY_AND_P2_CONTRACTS_OK");
})().catch((e) => { console.error(e); process.exit(1); });
`
	out, err := runNodeTest(t, filepath.Join("..", ".."), script)
	if err != nil {
		t.Fatalf("peer visibility & P2 frontend contracts failed: %v\n%s", err, string(out))
	}
}
