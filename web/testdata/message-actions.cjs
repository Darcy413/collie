"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const path = require("node:path");

class Element extends EventTarget {
  children = [];
  style = {};
  dataset = {};
  isConnected = true;
  get childElementCount() { return this.children.length; }
  get lastElementChild() { return this.children.at(-1); }
  set innerHTML(_) { assert.fail("plugin data must never be parsed as HTML"); }
  setAttribute(key, value) { this[key] = value; }
  appendChild(child) { this.insertBefore(child, null); }
  insertBefore(child, ref) {
    child.parent = this;
    this.children.splice(ref ? this.children.indexOf(ref) : this.children.length, 0, child);
  }
  replaceChildren(fragment) { this.children = fragment.children; }
  remove() {
    this.isConnected = false;
    this.parent.children.splice(this.parent.children.indexOf(this), 1);
  }
  getBoundingClientRect() { return { left: 60, top: 250, bottom: 275 }; }
  focus() {}
}

const box = new Element();
function makeRow(id) {
  const row = new Element(), bar = new Element(), time = new Element(), copy = new Element();
  box.appendChild(row);
  row.dataset.threadRoot = "e1";
  row.matches = sel => sel.includes(".say");
  row.querySelector = () => bar;
  copy.dataset.copy = id;
  bar.appendChild(copy);
  bar.appendChild(time);
  bar.querySelector = sel => sel === ".t" ? time : sel === ".ma-slot"
    ? bar.children.find(c => c.className === "ma-slot") : copy;
  bar.querySelectorAll = () => bar.querySelector(".ma-slot")?.children || [];
  return bar;
}
const first = makeRow("e1"), second = makeRow("e2");
box.querySelectorAll = selector => selector ? [first, second].map(bar => bar.querySelector(".ma-slot")).filter(Boolean)
  : first.querySelectorAll().concat(second.querySelectorAll());
const body = new Element(), window = new EventTarget(), document = new EventTarget();
Object.assign(document, { body, createElement: () => new Element(), createDocumentFragment: () => new Element() });
Object.assign(window, { innerWidth: 390, innerHeight: 700 });
const requests = [], observed = [];
let intersect, lang = "en", reply, resume, now = 0;
const context = {
  window, document, AbortController, URLSearchParams, TextEncoder, TextDecoder, btoa,
  Date: { now: () => now },
  setTimeout, clearTimeout, setInterval, clearInterval, view: "collie", $: () => box, curLang: () => lang,
  tx: key => key, activeThreadTopic: () => null, pluginIconSVG: (_, icon) => icon,
  parseSuperNode: icon => { assert.match(icon, /^(chat|plug)$/); return new Element(); },
  parseSafePluginProxyUrl: s => /^\/plugins\/[a-z]+\/$/.test(s) ? s : "",
  sup: { topics: [{ root_id: "e1", entry_ids: ["e1", "e2"], title: "private", worker_links: {
    "Éditeur 📝": { entry_id: "e2", owns: true, topic_match: true, session: "private" },
  } }] },
  IntersectionObserver: class {
    constructor(cb) { intersect = cb; }
    observe(b) { observed.push({ target: b, isIntersecting: true }); }
    unobserve() {}
    disconnect() { observed.length = 0; }
  },
  fetch: async (url, init) => {
    requests.push({ url, init });
    if (reply === "pending") await new Promise(resolve => { resume = resolve; });
    if (reply === "error") throw Error("offline");
    return Response.json(reply);
  },
};
const src = fs.readFileSync(path.join(__dirname, "../js/05d-message-actions.js"), "utf8");
const actions = vm.runInNewContext(src + "\nmessageActions", context);
const inspect = { id: "inspect", title: "Inspect", title_zh: "Localized", icon: "chat", scope: "topic",
  summary: true, topic_context: true, path: "/checks" };
const plugin = { id: "demo", web_proxy_url: "/plugins/demo/", enabled: true, state: "connected", message_actions: [inspect] };
const other = { ...plugin, id: "other", web_proxy_url: "/plugins/other/", message_actions: [
  { id: "inspect", title: "Message", scope: "message", path: "/read" },
] };
const click = b => b.onclick({ stopPropagation() {} });
const tick = ms => new Promise(r => setTimeout(r, ms));
const esc = () => window.dispatchEvent(Object.assign(new Event("keydown"), { key: "Escape" }));

function decodeTopics(init) {
  return JSON.parse(Buffer.from(init.headers["X-Collie-Topics"], "base64").toString("utf8"));
}

async function testTopicEncoding() {
  const chunks = [];
  vm.runInContext("String", context).fromCharCode = (...bytes) => {
    chunks.push(bytes.length);
    return String.fromCharCode(...bytes);
  };

  // Multi-byte characters span chunk boundaries. Pad to exact UTF-8 byte counts.
  const topics = name => [{ root_id: "e1", entry_ids: ["e1", "e2"],
    worker_links: { [name]: { owns: true, topic_match: true, entry_id: "e2" } } }];
  const worker = "📝".repeat(11000);
  const baseSize = Buffer.byteLength(JSON.stringify(topics(worker)));
  for (const size of [44900, 45000, 45001]) {
    actions.configure(null); // Reset the detail cache before each click.
    requests.length = chunks.length = 0;
    context.sup.topics = topics(worker + "x".repeat(size - baseSize));
    actions.configure({ plugins: [plugin] });
    click(second.querySelectorAll()[0]);
    await tick(0);
    if (size > 45000) {
      assert.equal(requests.length, 0);
      assert.deepEqual(chunks, []);
      continue;
    }
    assert.equal(requests.length, 1);
    assert.deepEqual(chunks, [8192, 8192, 8192, 8192, 8192, size - 5 * 8192]);
    assert.deepEqual(decodeTopics(requests[0].init), context.sup.topics);
  }
}

async function test() {
  for (const bad of [{ enabled: false }, { state: "error" }, { web_proxy_url: "/plugins/other/" },
    { web_proxy_url: "https://outside.example/" }, { message_actions: [{ ...inspect, path: "/../bad" }] }]) {
    actions.configure({ plugins: [{ ...plugin, ...bad }] });
    assert.equal(box.querySelectorAll().length, 0);
  }
  const payload = { plugins: [plugin, other] };
  actions.configure(payload);
  const [topic, message] = first.querySelectorAll();
  assert.deepEqual(first.querySelectorAll().map(b => b.title), ["Inspect", "Message"]);
  actions.hydrate(box.children);
  actions.configure(payload);
  assert.equal(first.querySelectorAll()[0], topic);
  assert.equal(requests.length, 0);

  reply = { badges: { e1: { value: "12K", exact: "12,000" } } };
  intersect(observed);
  intersect(observed);
  await tick(200);
  assert.equal(requests.length, 1);
  const { url, init } = requests[0];
  assert.equal(url, "/plugins/demo/checks?view=summary&lang=en&topic_id=e1");
  assert.equal(init.method, "GET");
  assert.equal(init.redirect, "error");
  assert.equal(init.mode, "same-origin");
  assert.equal(init.headers["X-Collie-Message-Action"], "inspect");
  const projection = decodeTopics(init);
  assert.deepEqual(projection, [{ root_id: "e1", entry_ids: ["e1", "e2"],
    worker_links: { "Éditeur 📝": { owns: true, topic_match: true, entry_id: "e2" } } }]);
  assert.equal(topic.title, "Inspect · 12,000");
  assert.equal(second.querySelectorAll()[0].lastElementChild.textContent, "12K");

  reply = "pending";
  click(topic);
  click(second.querySelectorAll()[0]);
  assert.equal(requests.length, 2);
  reply = { title: "<img>", metrics: [{ label: "Size", value: "12K", exact: "12,000" }],
    groups: [{ title: "<script>", collapsed: true, rows: [{ label: "Checks", value: "12" }] }] };
  resume();
  await tick(0);
  const panel = body.lastElementChild;
  assert.equal(panel.children[0].children[0].textContent, "<img>");
  assert.equal(panel.lastElementChild.children[0].children[0].lastElementChild.title, "12,000");
  assert.equal(panel.lastElementChild.children[1].children[0].children[0].textContent, "<script>");
  esc();
  assert.equal(body.childElementCount, 0);
  click(topic);
  await tick(0);
  assert.equal(requests.length, 2);

  reply = "error";
  click(message);
  await tick(0);
  assert.equal(requests.at(-1).url, "/plugins/other/read?view=detail&lang=en&message_id=e1");
  assert.equal(requests.at(-1).init.headers["X-Collie-Topics"], undefined);
  assert.equal(body.lastElementChild.lastElementChild.children[0].textContent, "common.loadFailed");
  lang = "zh";
  actions.configure(payload);
  assert.equal(first.querySelectorAll()[0].title, "Localized");
  box.children[0].dataset.threadRoot = "e3";
  actions.hydrate(box.children);
  assert.deepEqual(first.querySelectorAll().map(b => b.title), ["Localized", "Message"]);
  reply = "pending";
  click(first.querySelectorAll()[1]);
  actions.configure({ plugins: [] });
  assert.equal(requests.at(-1).init.signal.aborted, true);
  resume();
  await tick(0);
  assert.equal(body.childElementCount, 0);
  assert.equal(first.children.length, 2);
  assert.equal(box.querySelectorAll().length, 0);

  // Unchanged badges back off, but a newly visible topic gets a prompt refresh.
  requests.length = 0;
  reply = { badges: { e1: { value: "12" } } };
  actions.configure({ plugins: [{ ...plugin, message_actions: [{ ...inspect, topic_context: false }] }] });
  for (const ms of [0, 10000, 20000, 30000]) {
    now = ms;
    intersect([observed[1]]);
    await tick(200);
  }
  assert.equal(requests.length, 2);
  intersect(observed);
  await tick(200);
  assert.equal(requests.length, 3);
  assert.deepEqual(new URLSearchParams(requests.at(-1).url.split("?")[1]).getAll("topic_id"), ["e1", "e3"]);

  await testTopicEncoding();
}
test().catch(error => { console.error(error); process.exitCode = 1; }).finally(() => actions.configure(null));
