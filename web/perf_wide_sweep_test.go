package web

import (
	"strings"
	"testing"
)

// TestWidePerfFrontendKeyAndMdCache verifies the wide perf sweep frontend fixes:
//   - topicRenderKey / hashTopicValue emits compact (<80B) deterministic dual-hash
//     keys instead of 100KB+ JSON.stringify blobs, while detecting any nested mutation.
//   - syncMdWorkerCache and getBareInlineWorkerRe memoize by immutable snapshot
//     references and immediately invalidate when workers or agents arrays change.
func TestWidePerfFrontendKeyAndMdCache(t *testing.T) {
	t.Parallel()

	threadsJS, err := rawFS.ReadFile("js/04c-collie-chat-threads.js")
	if err != nil {
		t.Fatalf("read 04c-collie-chat-threads.js: %v", err)
	}
	mdJS, err := rawFS.ReadFile("js/19-markdown-visuals.js")
	if err != nil {
		t.Fatalf("read 19-markdown-visuals.js: %v", err)
	}

	if !strings.Contains(string(threadsJS), "function hashTopicValue(") {
		t.Fatalf("expected hashTopicValue in js/04c-collie-chat-threads.js")
	}
	if !strings.Contains(string(mdJS), "_mdWorkerSyncCache") || !strings.Contains(string(mdJS), "_bareWorkerByNameRef") {
		t.Fatalf("expected worker cache memoization markers in js/19-markdown-visuals.js")
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");

const threadsSrc = fs.readFileSync("js/04c-collie-chat-threads.js", "utf8");
const mHash = threadsSrc.match(/function hashTopicValue\(st, v\)[\s\S]*?function topicRenderKey\(\)[\s\S]*?\n  \}/);
assert.ok(mHash, "could not extract hashTopicValue + topicRenderKey");

let sup = { topics: [], threads: [] };
let detail = null;
const envTopic = new Function(
  "getSup", "activeThreadTopic",
  "var _topicInfoCache, _topicRenderKeyCache;\n" +
  mHash[0].replace(/sup\?\./g, "getSup()?.") +
  "\nreturn { hashTopicValue, topicRenderKey };"
)(() => sup, () => detail);

const topics = [];
for (let i = 0; i < 30; i++) {
  const wlinks = {};
  for (let j = 0; j < 20; j++) {
    wlinks["w-" + i + "-" + j] = { name: "w-" + i + "-" + j, label: "L" + j, status: j === 0 ? "working" : "gone", ended: j !== 0, score: j * 0.5 };
  }
  topics.push({ root_id: "e" + (1000 + i), latest_id: "e" + (2000 + i), topic: "T" + i, total_count: 10, worker_links: wlinks });
}
sup = { topics, threads: topics.slice(0, 5) };
detail = topics[0];

const k1 = envTopic.topicRenderKey();
assert.ok(k1.length > 10 && k1.length < 80, "expected compact key, got len=" + k1.length);

// Identical deep clone produces identical key despite new array/object references.
const cloneTopics = JSON.parse(JSON.stringify(topics));
sup = { topics: cloneTopics, threads: JSON.parse(JSON.stringify(topics.slice(0, 5))) };
detail = JSON.parse(JSON.stringify(topics[0]));
const kClone = envTopic.topicRenderKey();
assert.equal(kClone, k1, "deep clone must yield identical topicRenderKey");

// Undefined property ignored just like JSON.stringify.
const cloneWithUndef = JSON.parse(JSON.stringify(topics));
cloneWithUndef[0].extraUndef = undefined;
sup = { topics: cloneWithUndef, threads: sup.threads };
assert.equal(envTopic.topicRenderKey(), k1, "undefined property must not alter topicRenderKey");

// Nested mutations must change key.
const mutations = [
  (arr) => { arr[29].worker_links["w-29-19"].status = "error"; },
  (arr) => { arr[29].worker_links["w-29-19"].ended = false; },
  (arr) => { arr[29].worker_links["w-29-19"].score = 9.75; },
  (arr) => { arr[15].total_count = 11; },
  (arr) => { arr[0].extra = null; },
  (arr) => { arr.push({ root_id: "e9999" }); },
];
for (let i = 0; i < mutations.length; i++) {
  const mutated = JSON.parse(JSON.stringify(topics));
  mutations[i](mutated);
  sup = { topics: mutated, threads: JSON.parse(JSON.stringify(topics.slice(0, 5))) };
  detail = JSON.parse(JSON.stringify(topics[0]));
  const km = envTopic.topicRenderKey();
  assert.notEqual(km, k1, "mutation #" + i + " must invalidate topicRenderKey");
}

// Verify syncMdWorkerCache + getBareInlineWorkerRe memoization and invalidation.
const mdSrc = fs.readFileSync("js/19-markdown-visuals.js", "utf8");
const mSync = mdSrc.match(/const mdCache = new Map\(\);[\s\S]*?function getBareInlineWorkerRe\(\)[\s\S]*?\n  \}/);
assert.ok(mSync, "could not extract syncMdWorkerCache + getBareInlineWorkerRe");

let curWorkers = [{ name: "wk-alpha", pane_id: "p1", label: "Alpha", status: "working", ended: false }];
let curAgents = [{ name: "wk-alpha", pane_id: "p1", is_agent: true, status: "working" }];
let byNameMap = new Map([["wk-alpha", curWorkers[0]]]);
let agentMap = new Map([["wk-alpha", curAgents[0]]]);
let currentStateCalls = 0;

const instrumented = mSync[0].replace(
  "function currentMdWorkerState() {",
  "function currentMdWorkerState() { __incCurrentState();"
);
const envMd = new Function(
  "allKnownWorkers", "getSup", "getState", "getWorkerLookup", "getAgentByName", "paneOf",
  "workerDisplayName", "workerStatus", "effectiveAgentStatus", "title", "escRegex", "ROUTER", "__incCurrentState",
  "const sup = new Proxy({}, { get: (_, p) => getSup()[p] });\n" +
  "const state = new Proxy({}, { get: (_, p) => getState()[p] });\n" +
  instrumented +
  "\nreturn { syncMdWorkerCache, getBareInlineWorkerRe };"
)(
  () => curWorkers,
  () => ({ workers: curWorkers }),
  () => ({ agents: curAgents }),
  () => ({ byName: byNameMap }),
  () => agentMap,
  (name) => agentMap.get(name)?.pane_id,
  (w) => w.label || w.name,
  (w) => w.status || "",
  (a) => a.status || "",
  (a) => a.name || "",
  (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"),
  "collie",
  () => { currentStateCalls++; }
);

for (let i = 0; i < 50; i++) envMd.syncMdWorkerCache();
assert.equal(currentStateCalls, 1, "syncMdWorkerCache must run once per immutable snapshot");

const re1 = envMd.getBareInlineWorkerRe();
const re2 = envMd.getBareInlineWorkerRe();
assert.equal(re1, re2, "getBareInlineWorkerRe must return memoized RegExp on same lookup maps");
assert.ok(re1 && re1.test("see wk-alpha now"));

// Replace workers snapshot -> both caches must invalidate.
curWorkers = [
  { name: "wk-alpha", pane_id: "p1", label: "Alpha", status: "gone", ended: true },
  { name: "wk-beta", pane_id: "p2", label: "Beta", status: "working", ended: false },
];
byNameMap = new Map(curWorkers.map((w) => [w.name, w]));
for (let i = 0; i < 20; i++) envMd.syncMdWorkerCache();
assert.equal(currentStateCalls, 2, "syncMdWorkerCache must recompute on new workers snapshot");

const re3 = envMd.getBareInlineWorkerRe();
assert.notEqual(re3, re1, "getBareInlineWorkerRe must rebuild when lookup map changes");
assert.ok(re3 && re3.test("see wk-beta now"));
console.log("WIDE_PERF_FRONTEND_OK");
`

	out, err := runNodeScript(t, ".", script)
	if err != nil {
		t.Fatalf("node verification failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "WIDE_PERF_FRONTEND_OK") {
		t.Fatalf("unexpected node output: %s", string(out))
	}
}
