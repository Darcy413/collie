package collie

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestAssistantIdentityFrontendContract pins the restrained custom-nickname /
// avatar feature (#t17083) and the Pals avatar sync (#t17085) across every
// shipped surface: the embedded web app, the generated GitHub Pages demo
// (docs/demo, produced by scripts/demo.sh), the browser-only demo mock
// (scripts/demo/demo.js + its copied docs/demo/demo.js), and the Go route
// wiring. Runtime/security behavior is covered by identity_test.go,
// identity_api_test.go and assistant_avatar_peer_sync_test.go; this test
// guards the static wiring that the isolated-Hub agent-browser verification
// exercises end to end.
func TestAssistantIdentityFrontendContract(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..")
	read := func(rel string) string {
		t.Helper()
		raw, err := readWebBundleFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(raw)
	}

	app := read("web/app.js")
	demoApp := read("docs/demo/app.js")
	css := read("web/app.css")
	demoCSS := read("docs/demo/app.css")
	i18n := read("web/i18n.js")
	demoMock := read("scripts/demo/demo.js")
	builtDemoMock := read("docs/demo/demo.js")
	serverGo := read("internal/collie/server.go")
	peerAPI := read("internal/collie/peer_api.go")
	identityGo := read("internal/collie/identity.go")

	// 1) Default mark contract. The exact legacy literal must survive in the
	//    embedded source (msg_group_sep_ui_test pins the raw literal too);
	//    the Pages build rewrites the absolute /icon.svg to a relative path
	//    so the default mark resolves under /collie/demo/.
	if want := `const COLLIE_DEFAULT_ICON_HTML = '<img src="/icon.svg" alt="">';`; !strings.Contains(app, want) {
		t.Fatalf("web/app.js must keep the default border-collie literal %q", want)
	}
	if want := `const COLLIE_DEFAULT_ICON_HTML = '<img src="icon.svg" alt="">';`; !strings.Contains(demoApp, want) {
		t.Fatalf("docs/demo/app.js must rewrite the default icon to relative %q", want)
	}
	if !strings.Contains(read("scripts/demo.sh"), `s#"/icon.svg"#"icon.svg"#g`) {
		t.Fatal("scripts/demo.sh must rewrite quoted \"/icon.svg\" strings for the Pages subpath")
	}

	// 2) Identity API wiring, client-side crop/compress pipeline and the
	//    settings card + Pals surfaces. Every marker must exist in both the
	//    embedded app and the generated demo app (demo.sh only rewrites path
	//    prefixes, never feature code).
	appMarkers := []string{
		`api("/api/identity")`,
		`api("/api/identity", { method: "POST", body: patch })`,
		// Strict bitmap data-URL allowlist (SVG / external URLs never match).
		`/^data:image\/(?:png|jpeg|webp);base64,[A-Za-z0-9+/]+={0,2}$/`,
		`function processAvatarFile(file)`,
		`const side = Math.min(sw, sh);`, // center-crop square
		`canvas.width = IDENTITY_AVATAR_PX`,
		`for (const q of [0.92, 0.85, 0.78, 0.7, 0.6, 0.5, 0.4])`, // WebP quality ladder <= 48KiB
		`accept="image/png,image/jpeg,image/webp"`,
		`id="prefs-identity-card"`,
		`data-identity-act="upload"`,
		`data-identity-act="restore"`,
		`data-identity-act="save-name"`,
		`id="id-name-input"`,
		`id="id-avatar-file"`,
		`id="id-name-cnt"`,
		`collie.banner.act.retrying`,
		`{ name: identityDisplayName() }`,
		`identityDisplayName()`,
		// Bitmap opt-out of the legacy dark-mode icon invert.
		`class="av-bitmap"`,
		// The sidebar chat-entry icon (#nav-collie) is an assistant surface and
		// must repaint with the custom identity; the top brand marks stay fixed.
		`$("#nav-collie .nav-ico")`,
		`navIco.innerHTML = collieAvatarImgHTML()`,
		`function sideChatCollieLabel()`,
		`function syncNavCollieLabel()`,
		`$("#nav-collie .name")`,
		`$("#rail-collie")`,
		`side.chatCollieName`,
		`syncNavCollieLabel();`,
		// Pals modal keeps quiet personalization jump entry while omitting
		// bulky per-row avatar chrome; chat rows still show synced pal avatars.
		`pm-link-quiet`,
		`data-peer-goto-prefs`,
		`peer.prefsLink`,
		// The Collie 名片 avatar helper remains live-identity backed.
		`function patchPeerCardAvatar()`,
		`box.innerHTML = collieAvatarImgHTML()`,
		// Boot loaders (fire-and-forget with repaint on arrival).
		"loadIdentity();",
		"loadPeerAvatarMap();",
		// Avatar src is always HTML-escaped before injection.
		`<img src="${esc(src)}" alt=""${avatarIsRasterSrc(src) ? ' class="av-bitmap"' : ""}>`,
		// Peer-note rows resolve the sender pal's synced avatar.
		`function collieRowAvatarHTML(e)`,
		`tone === "peer-note"`,
	}
	for _, want := range appMarkers {
		if !strings.Contains(app, want) {
			t.Errorf("web/app.js missing identity contract marker %q", want)
		}
		if !strings.Contains(demoApp, want) {
			t.Errorf("docs/demo/app.js (generated) missing synced marker %q", want)
		}
	}
	// Regression: patchPeerCardAvatar must not resolve the card mark through
	// the async peers caches with a `||` fallback. After a reset clears
	// peerHubAvatarSrc, a previously opened modal's stale
	// intModalDraft.data.hub_avatar (old custom data URL) would otherwise be
	// resurrected on card reopen while every other surface shows default.
	staleChain := `peerHubAvatarSrc || intModalDraft?.data?.hub_avatar`
	if strings.Contains(app, staleChain) || strings.Contains(demoApp, staleChain) {
		t.Errorf("patchPeerCardAvatar must render collieAvatarImgHTML() directly; stale draft chain %q must be removed", staleChain)
	}

	// 3) i18n keys for the new copy exist in BOTH dictionaries (the parity
	//    test enforces key-set equality for every tx() literal; these pin the
	//    feature's own keys so a rename cannot silently drop one side).
	for _, key := range []string{
		`"identity.cardSub"`,
		`"identity.upload"`,
		`"identity.restoreDefault"`,
		`"identity.saveName"`,
		`"identity.nameLabel"`,
		`"identity.namePlaceholder"`,
		`"identity.nameHint"`,
		`"identity.avatarHint"`,
		`"identity.errBadImage"`,
		`"identity.errImageTooBig"`,
		`"identity.resetToast"`,
		`"identity.nameSavedToast"`,
		`"identity.avatarSavedToast"`,
		`"collie.banner.workingName"`,
		`"side.chatCollieName"`,
		`"peer.cardCustomize"`,
		`"peer.cardCustomizeSub"`,
		`"peer.cardAvatarAria"`,
		`"peer.rowAvatarAlt"`,
	} {
		if n := strings.Count(i18n, key+":"); n != 2 {
			t.Errorf("web/i18n.js key %s must appear once in zh and once in en (got %d)", key, n)
		}
	}

	// 4) CSS contract: new layout classes plus the dark-mode invert opt-out
	//    for bitmap avatars, in both the embedded and demo stylesheets.
	cssMarkers := []string{
		`img.av-bitmap { object-fit: cover; }`,
		`:root:not([data-theme="light"]) .avatar img.av-bitmap,`,
		`:root[data-theme="dark"] .avatar img.av-bitmap,`,
		`:root:not([data-theme="light"]) .nav-ico img.av-bitmap,`,
		`:root[data-theme="dark"] .nav-ico img.av-bitmap { filter: none; }`,
		`.id-card-sub {`,
		`.id-card { display: flex; align-items: flex-start; gap: 22px; padding: 16px; flex-wrap: wrap; }`,
		`.id-av-preview {`,
		`.id-name-input {`,
		`.id-char-cnt.is-over`,
		`@media (max-width: 560px)`,
		`.pm-link-quiet {`,
	}
	for _, want := range cssMarkers {
		if !strings.Contains(css, want) {
			t.Errorf("web/app.css missing identity CSS marker %q", want)
		}
		if !strings.Contains(demoCSS, want) {
			t.Errorf("docs/demo/app.css (generated) missing identity CSS marker %q", want)
		}
	}

	// 5) Demo mock parity: the browser-only demo must answer the identity
	//    endpoints with the real view shape/error codes and seed synced
	//    avatars on the hub card and every demo pal. The route must be
	//    registered before the generic POST {ok:true} fallback (it is an
	//    explicit equality branch earlier in the interceptor).
	demoMarkers := []string{
		`const demoIdentity = {`,
		`name: "阿牧",`,
		`assistant_name: "阿牧",`,
		`assistant_avatar: "avatars/cobalt.png",`,
		`max_name_runes: 32,`,
		`max_avatar_bytes: 65536,`,
		`p === "/api/identity" && method === "GET"`,
		`p === "/api/identity" && method === "POST"`,
		`body.reset === true`,
		`error: "assistant_name_invalid"`,
		`error: "assistant_avatar_invalid"`,
		`hub_avatar: demoIdentity.assistant_avatar`,
		`avatar: "avatars/cobalt.png"`,
		`avatar: "avatars/pine.png"`,
		`avatar: "avatars/plum.png"`,
		`avatar: "avatars/terracotta.png"`,
		`demoAvatarDataRe`,
		`demoAvatarFixtureRe`,
	}
	for _, want := range demoMarkers {
		if !strings.Contains(demoMock, want) {
			t.Errorf("scripts/demo/demo.js missing demo identity marker %q", want)
		}
		if !strings.Contains(builtDemoMock, want) {
			t.Errorf("docs/demo/demo.js (copied by demo.sh) missing demo identity marker %q", want)
		}
	}
	// The identity POST branch must precede the generic POST fallback.
	idPostIdx := strings.Index(demoMock, `p === "/api/identity" && method === "POST"`)
	genericPostIdx := strings.LastIndex(demoMock, `if (method === "POST") return json({ ok: true });`)
	if idPostIdx < 0 || genericPostIdx < 0 || idPostIdx > genericPostIdx {
		t.Fatalf("demo.js /api/identity POST branch (%d) must precede generic POST fallback (%d)", idPostIdx, genericPostIdx)
	}

	// 6) Go route + security constants wiring.
	for _, want := range []string{
		`api("GET /api/identity", s.getIdentity)`,
		`api("POST /api/identity", s.saveIdentity)`,
		`mux.Handle("POST /api/peer/card", s.peerAuth(s.peerCard, peerAuthInbox))`,
		`MaxAssistantNameRunes = 32`,
		`MaxAssistantAvatarBytes = 64 << 10`,
		`image/svg+xml`, // SVG must remain documented/rejected by the sniff gate
	} {
		switch {
		case strings.Contains(want, "api/identity") || strings.Contains(want, "api/peer/card"):
			if !strings.Contains(serverGo, want) && !strings.Contains(peerAPI, want) {
				t.Errorf("Go route wiring missing %q (server.go / peer_api.go)", want)
			}
		case strings.Contains(want, "MaxAssistant"):
			if !strings.Contains(identityGo, want) {
				t.Errorf("identity.go missing constant %q", want)
			}
		default:
			if !strings.Contains(identityGo, want) {
				t.Errorf("identity.go must keep the SVG rejection contract marker %q", want)
			}
		}
	}
}

// TestAssistantIdentitySidebarChatTitle verifies at runtime (Node + vm) that
// the top-left main chat entry (#nav-collie .name) and collapsed rail entry
// (#rail-collie title / aria-label) follow the customized assistant nickname,
// fall back to default "Collie" when cleared/reset, stay consistent across
// zh/en language switches, and never write nicknames through innerHTML.
func TestAssistantIdentitySidebarChatTitle(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("abs root: %v", err)
	}
	script := `
const assert = require("assert");
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const { readWebAppJS } = require(path.join(process.cwd(), "scripts/web-bundle.cjs"));

const i18nSrc = fs.readFileSync(path.join(process.cwd(), "web/i18n.js"), "utf8");
const appSrc = readWebAppJS(process.cwd());

function makeEl(attrs = {}) {
  const map = new Map(Object.entries(attrs));
  let _innerHTML = "";
  let _innerHTMLWrites = 0;
  return {
    textContent: "",
    title: "",
    dataset: {},
    get innerHTML() { return _innerHTML; },
    set innerHTML(v) { _innerHTML = String(v); _innerHTMLWrites++; },
    get innerHTMLWrites() { return _innerHTMLWrites; },
    getAttribute(k) { return map.has(k) ? map.get(k) : null; },
    setAttribute(k, v) { map.set(k, String(v)); },
  };
}

const navName = makeEl({ "data-i18n": "side.chatCollie" });
const navIco = makeEl();
const planTitle = makeEl();
const railCollie = makeEl({ "data-i18n-title": "side.chatCollie", "data-i18n-aria": "side.chatCollie" });

const bySelector = {
  "#nav-collie .name": navName,
  "#nav-collie .nav-ico": navIco,
  ".plan-title": planTitle,
  "#rail-collie": railCollie,
};

const doc = {
  documentElement: { lang: "zh-CN", dataset: {} },
  body: {},
  title: "Collie",
  querySelector(sel) { return bySelector[sel] || null; },
  querySelectorAll(sel) {
    if (sel === "[data-i18n]") return [navName];
    if (sel === "[data-i18n-title]") return [railCollie];
    if (sel === "[data-i18n-aria]") return [railCollie];
    return [];
  },
};

const win = {
  document: doc,
  navigator: { language: "zh-CN" },
  localStorage: { getItem: () => null, setItem: () => {} },
  addEventListener: () => {},
};
win.window = win;
win.globalThis = win;

vm.runInNewContext(i18nSrc, win, { filename: "web/i18n.js" });
const I = win.CollieI18n;
assert.ok(I, "CollieI18n should be loaded");

// Extract the real identity helpers from bundled web/app.js so this test
// exercises the exact production implementation.
function extractRange(src, startMarker, endMarker) {
  const s = src.indexOf(startMarker);
  const e = src.indexOf(endMarker, s);
  assert.ok(s >= 0 && e > s, "failed to locate " + startMarker + " .. " + endMarker);
  return src.slice(s, e);
}

const identityCore = extractRange(
  appSrc,
  "const COLLIE_DEFAULT_ICON_HTML =",
  "async function processAvatarFile("
);
const identityChrome = extractRange(
  appSrc,
  "function sideChatCollieLabel()",
  "let _dayBoundsAt = 0"
);

let postRes = { name: "Collie", assistant_name: "", assistant_avatar: "", default_name: "Collie", max_name_runes: 32, max_avatar_bytes: 65536 };
const appCtx = {
  window: win,
  document: doc,
  $: (sel) => bySelector[sel] || null,
  esc: (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", "\"": "&quot;", "'": "&#39;" }[c])),
  tx: (k, zh, vars) => I.t(k, vars, zh),
  api: async (url, opts) => {
    if (url === "/api/identity" && opts && opts.method === "POST") {
      const body = opts.body || {};
      if (body.reset) {
        postRes = { ...postRes, name: "Collie", assistant_name: "", assistant_avatar: "" };
      } else if (typeof body.assistant_name === "string") {
        const trimmed = body.assistant_name.trim();
        postRes = { ...postRes, assistant_name: trimmed, name: trimmed || "Collie" };
      }
      return { ...postRes };
    }
    return { ...postRes };
  },
  loadPeerAvatarMap: async () => {},
  renderSide: () => { appCtx.syncNavCollieLabel(); },
  renderSuper: () => {},
  renderThreadDrawer: () => {},
  renderPrefs: () => {},
  intModal: null,
  intModalKind: "",
};
const probeCode = identityCore + "\n" + identityChrome + "\n" +
  "globalThis.applyIdentityView = applyIdentityView;\n" +
  "globalThis.applyIdentityToChrome = applyIdentityToChrome;\n" +
  "globalThis.saveIdentityPatch = saveIdentityPatch;\n" +
  "globalThis.syncNavCollieLabel = syncNavCollieLabel;\n" +
  "globalThis.sideChatCollieLabel = sideChatCollieLabel;\n";
appCtx.globalThis = appCtx;
vm.runInNewContext(probeCode, appCtx, { filename: "identity-sidebar-probe.js" });

I.onChange(() => { appCtx.renderSide(); });

(async () => {
  // 1) Default zh & en fallback when nickname is empty.
  I.setLang("zh", { persist: false, notify: true });
  assert.equal(navName.textContent, "和 Collie 对话");
  assert.equal(railCollie.title, "和 Collie 对话");
  assert.equal(railCollie.getAttribute("aria-label"), "和 Collie 对话");

  I.setLang("en", { persist: false, notify: true });
  assert.equal(navName.textContent, "Chat with Collie");
  assert.equal(railCollie.title, "Chat with Collie");
  assert.equal(railCollie.getAttribute("aria-label"), "Chat with Collie");

  // 2) Saving custom nickname "Nexus" immediately updates sidebar + rail in both locales.
  I.setLang("zh", { persist: false, notify: true });
  await appCtx.saveIdentityPatch({ assistant_name: "Nexus" });
  assert.equal(navName.textContent, "和 Nexus 对话");
  assert.equal(railCollie.title, "和 Nexus 对话");
  assert.equal(railCollie.getAttribute("aria-label"), "和 Nexus 对话");
  assert.equal(planTitle.textContent, "Nexus");

  // 3) Switching language while custom nickname is active preserves nickname (applyDOM must not leave hardcoded Collie).
  I.setLang("en", { persist: false, notify: true });
  assert.equal(navName.textContent, "Chat with Nexus");
  assert.equal(railCollie.title, "Chat with Nexus");
  assert.equal(railCollie.getAttribute("aria-label"), "Chat with Nexus");

  I.setLang("zh", { persist: false, notify: true });
  assert.equal(navName.textContent, "和 Nexus 对话");

  // 4) Clearing nickname (empty string) immediately reverts to default "Collie".
  await appCtx.saveIdentityPatch({ assistant_name: "" });
  assert.equal(navName.textContent, "和 Collie 对话");
  assert.equal(railCollie.title, "和 Collie 对话");
  assert.equal(railCollie.getAttribute("aria-label"), "和 Collie 对话");

  // 5) Restoring default ({ reset: true }) immediately reverts to default "Collie".
  await appCtx.saveIdentityPatch({ assistant_name: "阿牧" });
  assert.equal(navName.textContent, "和 阿牧 对话");
  await appCtx.saveIdentityPatch({ reset: true });
  assert.equal(navName.textContent, "和 Collie 对话");

  // 6) XSS safety: HTML-like nickname is written via textContent/title/aria-label only, never innerHTML.
  const payload = '<img src=x onerror="alert(1)">';
  await appCtx.saveIdentityPatch({ assistant_name: payload });
  assert.equal(navName.textContent, "和 " + payload + " 对话");
  assert.equal(navName.innerHTMLWrites, 0, "#nav-collie .name must never use innerHTML");
  assert.equal(railCollie.innerHTMLWrites, 0, "#rail-collie must never use innerHTML");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	out, err := runNodeTest(t, root, script)
	if err != nil {
		t.Fatalf("sidebar chat title runtime test failed: %v\n%s", err, out)
	}
}
