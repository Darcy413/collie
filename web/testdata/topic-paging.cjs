"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const requests = [];
let reply;
const ctx = vm.createContext({
  $: () => null, thPopList: null, esc: String, curLang: () => "en",
  entryKey: e => e.id, entryIdNum: id => Number(id?.slice(1) || 0),
  sup: {}, activeThreadRoot: "e1", activeThreadAnchor: "e10", tdRootFetchTried: new Set(),
  identityProfile: { rev: 0 }, tdOpenFocus: null, clearTimeout, performance,
  pendingSays: [], pendingChatDeleteSig: () => "", isPendingChatDelete: () => false,
  api: url => { requests.push(url); return reply(); },
});
for (const file of ["i18n.js", "js/04c-collie-chat-threads.js", "js/04d-collie-chat-paging.js", "js/17-thread-drawer.js"]) {
  vm.runInContext(fs.readFileSync(path.join(__dirname, "..", file), "utf8"), ctx, { filename: file });
}
ctx.CollieI18n.setLang("en");
ctx.tx = (key, fallback, vars) => ctx.CollieI18n.t(key, vars, fallback);
const messages = ids => ids.map(id => ({ id, role: "collie", topic: "Sketches", text: id }));
function page(ids, older, newer, latest = "e30", total = 5) {
  return {
    topic: { root_id: "e1", latest_id: latest, entry_ids: ids, topic: "Sketches", total_count: total },
    entries: messages(ids), has_older: older, has_newer: newer,
  };
}
const thread = () => ctx.computeReplyThreads(vm.runInContext("tdEntries", ctx)).allThreads.get("e1");
const loaded = () => Array.from(thread().list, e => e.id);
const count = () => ctx.threadCountText(thread());
const button = direction => ctx.threadPageButton(direction).render();

async function run() {
  reply = () => page(["e9", "e10", "e20"], true, true);
  await ctx.fetchThreadTopic("entry", "e10", () => true);
  assert.equal(count(), "3 of 5 messages loaded");
  assert.match(button("before"), />Load earlier</);
  assert.match(button("after"), />Load later</);

  // An overlapping snapshot can use a newer root than the stored topic.
  ctx.sup = {
    topics: [{ ...page(["e20", "e30", "e40"], false, false, "e40").topic, root_id: "e20" }],
    entries: messages(["e20", "e30", "e40"]),
  };
  ctx.syncThreadDrawer();
  ctx.syncThreadDrawer();
  assert.deepEqual(loaded(), ["e9", "e10", "e20"]);
  assert.equal(count(), "3 of 6 messages loaded");
  assert.ok(thread().hasNewer);

  let resume;
  reply = () => new Promise(resolve => { resume = resolve; });
  const pending = ctx.loadThreadPage("before");
  await ctx.loadThreadPage("before");
  assert.equal(requests.length, 2);
  assert.match(requests.at(-1), /entry=e10&before=e9$/);
  assert.match(button("before"), /disabled>Loading/);
  resume(page(["e9", "e1"], false, true));
  await pending;
  assert.deepEqual(loaded(), ["e1", "e9", "e10", "e20"]);
  assert.equal(count(), "4 of 6 messages loaded");
  assert.equal(thread().hasOlder, false);
  assert.equal(thread().hasNewer, true);

  reply = () => { throw new Error("offline"); };
  await ctx.loadThreadPage("after");
  assert.match(button("after"), /Retry/);
  assert.equal(count(), "4 of 6 messages loaded");
  reply = () => page(["e30"], true, false);
  await ctx.loadThreadPage("after");
  assert.match(requests.at(-1), /entry=e10&after=e20$/);
  assert.ok(thread().hasNewer, "a stale page cannot erase the pending tail");
  reply = () => page(["e40"], true, false, "e40", 6);
  await ctx.loadThreadPage("after");
  assert.equal(count(), "6 messages");
  assert.equal(thread().hasOlder, false);
  assert.equal(thread().hasNewer, false);

  ctx.sup.earlier = true;
  ctx.sup.topics = [page(["e40", "e41"], false, false, "e41").topic];
  ctx.sup.entries = messages(["e40", "e41"]);
  ctx.syncThreadDrawer();
  ctx.syncThreadDrawer();
  assert.deepEqual(loaded(), ["e1", "e9", "e10", "e20", "e30", "e40", "e41"]);
  assert.equal(count(), "7 messages");

  // After a long disconnect the live snapshot may have lost entire pages.
  ctx.sup = {};
  reply = () => page(["e1", "e50"], false, false, "e50", 2);
  await ctx.fetchThreadTopic("entry", "e50", () => true);
  ctx.sup = {
    earlier: true, entries: messages(["e720"]),
    topics: [{ ...page(["e720"], false, false, "e720", 1).topic, root_id: "e720" }],
  };
  ctx.syncThreadDrawer();
  ctx.syncThreadDrawer();
  assert.deepEqual(loaded(), ["e1", "e50"]);
  assert.equal(thread().hasNewer, true);
  assert.equal(count(), "2 loaded", "do not guess the total from a disjoint snapshot");
  // An overlapping follow-up snapshot still cannot fill the original gap.
  ctx.sup.entries = messages(["e720", "e721"]);
  ctx.sup.topics = [page(["e720", "e721"], false, false, "e721", 2).topic];
  ctx.syncThreadDrawer();
  assert.deepEqual(loaded(), ["e1", "e50"]);
  assert.equal(count(), "2 loaded");
  reply = () => page(["e70", "e80"], true, true, "e721", 6);
  await ctx.loadThreadPage("after");
  assert.match(requests.at(-1), /after=e50$/);
  assert.equal(count(), "4 of 6 messages loaded");
  reply = () => page(["e720", "e721"], true, false, "e721", 6);
  await ctx.loadThreadPage("after");
  assert.match(requests.at(-1), /after=e80$/);
  assert.deepEqual(loaded(), ["e1", "e50", "e70", "e80", "e720", "e721"]);
  assert.equal(thread().hasNewer, false);
  assert.equal(count(), "6 messages");

  // An old quote can survive in the topic index beyond the contiguous tail.
  ctx.sup = {};
  reply = () => page(["e1", "e50"], false, false, "e50", 2);
  await ctx.fetchThreadTopic("entry", "e50", () => true);
  ctx.sup = {
    earlier: true, entries: messages(["e720", "e721"]),
    topics: [page(["e50", "e720", "e721"], false, false, "e721", 3).topic],
  };
  ctx.syncThreadDrawer();
  assert.deepEqual(loaded(), ["e1", "e50"]);
  assert.ok(thread().hasNewer);
  assert.equal(count(), "2 loaded");

  // Exercise cleanup independently of the scheduler's open-drawer guard.
  const cached = vm.runInContext("tdEntries", ctx);
  ctx.tdRootFetchTried.add("e1|e50|0");
  Object.assign(ctx, {
    canTrimOlderAtBottom: () => true, clearTimeout, collieStickBottom: true,
    cancelOlderRecheckRAF() {}, renderSuper() {}, navCur: 0, captureViewScroll() {}, syncCollieResizeBaseline() {},
  });
  vm.runInContext('older = Array.from({ length: 260 }, (_, i) => ({ id: "e" + (i + 1) }))', ctx);
  assert.ok(ctx.maybeTrimOlderAtBottom({ scrollTop: 200, scrollHeight: 500, clientHeight: 300 }));
  assert.equal(vm.runInContext("older.length", ctx), 58);
  assert.equal(vm.runInContext("tdEntries", ctx), cached);
  assert.ok(ctx.tdRootFetchTried.has("e1|e50|0"));
  vm.runInContext("anchorWin = { entries: [] }", ctx);
  ctx.exitAnchorWindowToTail();
  assert.equal(vm.runInContext("tdEntries", ctx), cached);
  assert.ok(ctx.tdRootFetchTried.has("e1|e50|0"));

  // A standalone demo message has no topic. Genuine failures remain retryable.
  ctx.sup = {};
  vm.runInContext("resetThreadPaging()", ctx);
  reply = () => { throw Object.assign(new Error("no topic"), { status: 404 }); };
  await ctx.ensureThreadRootLoaded("e1");
  assert.equal(vm.runInContext("tdPageError", ctx), "");
  assert.equal(vm.runInContext("tdLoadingRoot", ctx), false);
  reply = () => { throw new Error("offline"); };
  await ctx.ensureThreadRootLoaded("e1", true);
  assert.match(button("initial"), /Retry/);

  // Keep every explicitly loaded page, including the first one beyond the cache cap.
  ctx.sup = {};
  const ids = Array.from({ length: 500 }, (_, i) => "e" + (i + 1));
  reply = () => page(ids.slice(0, 40), false, true, "e500", 500);
  await ctx.fetchThreadTopic("entry", "e1", () => true);
  for (let i = 40; i < ids.length; i += 40) {
    reply = () => page(ids.slice(i, i + 40), true, i + 40 < ids.length, "e500", 500);
    await ctx.loadThreadPage("after");
  }
  assert.deepEqual(loaded(), ids);
  assert.equal(count(), "500 messages");

  // Switching to a worker trims the cache to 480 rows, including the anchor.
  const saved = ctx.captureThreadPage();
  vm.runInContext("resetThreadPaging()", ctx);
  assert.equal(vm.runInContext("tdEntries.length", ctx), 480);
  ctx.restoreThreadPage(saved);
  assert.deepEqual(loaded(), ids, "restore the whole page, including evicted rows");
  vm.runInContext("resetThreadPaging()", ctx);
  ctx.isPendingChatDelete = id => id === "e1";
  ctx.restoreThreadPage(saved);
  assert.equal(ctx.activeThreadTopic(), null, "pending deletions invalidate the saved page");
  ctx.isPendingChatDelete = () => false;
  ctx.sup = { chat_revision: 1 };
  ctx.restoreThreadPage(saved);
  assert.equal(ctx.activeThreadTopic(), null, "never restore a page from an older revision");

  reply = () => page(["e10"], true, true);
  await ctx.fetchThreadTopic("entry", "e10", () => true);
  reply = () => new Promise(resolve => { resume = resolve; });
  const stale = ctx.loadThreadPage("after");
  vm.runInContext("tdOpenSeq++; resetThreadPaging()", ctx);
  reply = () => page(["e30"], true, false);
  await ctx.fetchThreadTopic("entry", "e30", () => true);
  resume(page(["e20"], true, true));
  await stale;
  assert.deepEqual(loaded(), ["e30"]);

  // A paged detail preserves live typing health and worker metadata from the snapshot.
  ctx.sup = {
    chat_revision: 1,
    entries: messages(["e30"]),
    topics: [{
      ...page(["e30"], false, false, "e30", 1).topic,
      root_id: "e30",
      router_busy: true,
      router_busy_since: "2026-12-17T00:00:00Z",
      worker_links: { liveWk: { entry_id: "e30", owns: true } },
      workers: ["liveWk"],
      worker_links_trimmed: true,
    }],
  };
  const liveMerged = thread();
  assert.equal(liveMerged.routerBusy, true);
  assert.equal(liveMerged.routerBusySince, "2026-12-17T00:00:00Z");
  assert.ok(liveMerged.workerLinks.liveWk);
  assert.equal(liveMerged.workerLinksTrimmed, false);
}
run().catch(err => { console.error(err); process.exitCode = 1; });
