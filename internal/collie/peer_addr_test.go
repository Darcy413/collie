package collie

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestValidatePeerAddrs(t *testing.T) {
	t.Parallel()

	// Canonicalization, order preservation, and deduplication (including
	// trailing slashes, case-insensitive scheme/host, and IPv6 compression).
	got, err := validatePeerAddrs([]string{
		"  HTTPS://Dev.Example.com:8443///  ",
		"https://dev.example.com:8443",
		"http://[2001:db8:0:0::42]:7788/",
		"http://[2001:db8::42]:7788",
		"http://10.0.0.5:7788",
		"http://127.0.0.1:17788/",
	})
	if err != nil {
		t.Fatalf("validatePeerAddrs valid: %v", err)
	}
	want := []string{
		"https://dev.example.com:8443",
		"http://[2001:db8::42]:7788",
		"http://10.0.0.5:7788",
		"http://127.0.0.1:17788",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("validatePeerAddrs = %v, want %v", got, want)
	}

	// Exactly peerMaxAddrs distinct URLs (plus duplicates) are allowed.
	sixWithDups := []string{
		"http://10.0.0.1:7788",
		"http://10.0.0.2:7788",
		"http://10.0.0.3:7788",
		"http://10.0.0.1:7788/",
		"http://10.0.0.4:7788",
		"http://10.0.0.5:7788",
		"http://10.0.0.6:7788",
	}
	if out, err := validatePeerAddrs(sixWithDups); err != nil || len(out) != peerMaxAddrs {
		t.Fatalf("6 distinct addrs with dup = (%v, %v), want len=%d", out, err, peerMaxAddrs)
	}

	// More than peerMaxAddrs distinct URLs must fail.
	sevenDistinct := []string{
		"http://10.0.0.1:7788",
		"http://10.0.0.2:7788",
		"http://10.0.0.3:7788",
		"http://10.0.0.4:7788",
		"http://10.0.0.5:7788",
		"http://10.0.0.6:7788",
		"http://10.0.0.7:7788",
	}
	if _, err := validatePeerAddrs(sevenDistinct); err == nil || !strings.Contains(err.Error(), "最多 6 个") {
		t.Fatalf("7 distinct addrs should fail with max-6 error, got %v", err)
	}

	// Empty list must fail.
	if _, err := validatePeerAddrs(nil); err == nil {
		t.Fatal("nil addrs should fail")
	}
	if _, err := validatePeerAddrs([]string{}); err == nil {
		t.Fatal("empty addrs should fail")
	}

	// Invalid individual URLs must fail strictly (never silently dropped).
	badCases := []struct {
		name string
		raw  string
	}{
		{"blank", "   "},
		{"missing_scheme", "10.0.0.5:7788"},
		{"ftp_scheme", "ftp://10.0.0.5:7788"},
		{"ws_scheme", "ws://10.0.0.5:7788"},
		{"with_path", "http://10.0.0.5:7788/api"},
		{"with_query", "http://10.0.0.5:7788?foo=1"},
		{"with_fragment", "http://10.0.0.5:7788#frag"},
		{"with_userinfo", "http://user:pass@10.0.0.5:7788"},
		{"empty_host", "http://:7788"},
		{"empty_port", "http://10.0.0.5:"},
		{"port_zero", "http://10.0.0.5:0"},
		{"port_overflow", "http://10.0.0.5:65536"},
		{"port_non_numeric", "http://10.0.0.5:abc"},
		{"ipv4_link_local", "http://169.254.169.254:80"},
		{"ipv6_link_local", "http://[fe80::1]:7788"},
		{"ipv6_zone", "http://[fe80::1%eth0]:7788"},
		{"ipv4_multicast", "http://224.0.0.1:7788"},
		{"ipv6_multicast", "http://[ff02::1]:7788"},
		{"ipv4_unspecified", "http://0.0.0.0:7788"},
		{"ipv6_unspecified", "http://[::]:7788"},
		{"too_long", "http://" + strings.Repeat("a", 255) + ".example.com"},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := validatePeerAddrs([]string{"http://10.0.0.5:7788", tc.raw}); err == nil {
				t.Fatalf("validatePeerAddrs(%q) expected error, got nil", tc.raw)
			}
		})
	}
}

func TestParsePeerAddr(t *testing.T) {
	t.Parallel()

	pid, addrs, asJSON, err := parsePeerAddr([]string{"  peer-demo  ", "http://10.0.0.2:7788/", "http://10.0.0.2:7788", "https://hub.example.com"})
	if err != nil || pid != "peer-demo" || asJSON || !slices.Equal(addrs, []string{"http://10.0.0.2:7788", "https://hub.example.com"}) {
		t.Fatalf("parsePeerAddr happy = (%q, %v, %v, %v)", pid, addrs, asJSON, err)
	}

	// --json accepted before or after positional arguments.
	pid, addrs, asJSON, err = parsePeerAddr([]string{"--json", "peer-demo", "http://10.0.0.9:7788"})
	if err != nil || pid != "peer-demo" || !asJSON || !slices.Equal(addrs, []string{"http://10.0.0.9:7788"}) {
		t.Fatalf("parsePeerAddr --json prefix = (%q, %v, %v, %v)", pid, addrs, asJSON, err)
	}
	pid, addrs, asJSON, err = parsePeerAddr([]string{"peer-demo", "http://10.0.0.9:7788", "--json"})
	if err != nil || pid != "peer-demo" || !asJSON || !slices.Equal(addrs, []string{"http://10.0.0.9:7788"}) {
		t.Fatalf("parsePeerAddr --json suffix = (%q, %v, %v, %v)", pid, addrs, asJSON, err)
	}

	// Help flag returns flag.ErrHelp.
	if _, _, _, err := parsePeerAddr([]string{"-h"}); err != flag.ErrHelp {
		t.Fatalf("parsePeerAddr -h = %v, want flag.ErrHelp", err)
	}

	// Missing arguments / blank peer_id / bad URL fail fast.
	if _, _, _, err := parsePeerAddr(nil); err == nil || !strings.Contains(err.Error(), "usage: collie peer addr") {
		t.Fatalf("zero args should return usage error, got %v", err)
	}
	if _, _, _, err := parsePeerAddr([]string{"peer-demo"}); err == nil || !strings.Contains(err.Error(), "usage: collie peer addr") {
		t.Fatalf("one arg should return usage error, got %v", err)
	}
	if _, _, _, err := parsePeerAddr([]string{"   ", "http://10.0.0.9:7788"}); err == nil || !strings.Contains(err.Error(), "peer_id must not be empty") {
		t.Fatalf("blank peer_id should fail, got %v", err)
	}
	if _, _, _, err := parsePeerAddr([]string{"peer-demo", "not-a-url"}); err == nil {
		t.Fatal("invalid URL should fail fast in parsePeerAddr")
	}
}

func capturePeerCLIAddr(t *testing.T, args ...string) (string, error) {
	t.Helper()
	oldOut := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	runErr := cliPeer(args)
	_ = w.Close()
	os.Stdout = oldOut
	out, _ := io.ReadAll(r)
	_ = r.Close()
	return string(out), runErr
}

func TestPeerAddrCLIAndAPI(t *testing.T) {
	hub := newTestPeerHub(t, "AddrHub")
	baseNow := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	curNow := baseNow
	hub.sup.peers.nowFn = func() time.Time { return curNow }

	const pid = "peer-addr-demo"
	if err := hub.sup.peers.savePeer(&Peer{
		ID: pid, HubID: "hub_remote_addr", Name: "远端边牧",
		Addrs: []string{"http://10.0.0.1:7788", "http://10.0.0.2:7788"},
		Mode:  "advise", Status: "active", LinkMode: peerLinkDirect,
		ProtocolVer: 2, LastOKAt: baseNow.Unix(), LastActiveAt: baseNow.Unix(),
		CreatedAt: baseNow.Unix(), UpdatedAt: baseNow.Unix(),
	}); err != nil {
		t.Fatalf("seed peer: %v", err)
	}
	if err := hub.sup.peers.savePeer(&Peer{
		ID: "peer-pull-srv", HubID: "hub_remote_pull", Name: "轮询边牧",
		Addrs: []string{}, Mode: "advise", Status: "active", LinkMode: peerLinkPullServer,
		ProtocolVer: 2, CreatedAt: baseNow.Unix(), UpdatedAt: baseNow.Unix(),
	}); err != nil {
		t.Fatalf("seed pull_server peer: %v", err)
	}
	if err := hub.sup.peers.savePeer(&Peer{
		ID: "peer-revoked", HubID: "hub_remote_revoked", Name: "已解绑边牧",
		Addrs: []string{"http://10.0.0.9:7788"}, Mode: "advise", Status: "revoked_by_peer", LinkMode: peerLinkDirect,
		ProtocolVer: 2, CreatedAt: baseNow.Unix(), UpdatedAt: baseNow.Unix(),
	}); err != nil {
		t.Fatalf("seed revoked peer: %v", err)
	}

	cliHome := t.TempDir()
	if err := os.WriteFile(filepath.Join(cliHome, "token"), []byte(hub.token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cliHome, "addr"), []byte(hub.http.URL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COLLIE_HOME", cliHome)

	// Help text, serveUsageHeader, and error messages advertise `addr`.
	helpOut, err := capturePeerCLIAddr(t, "--help")
	if err != nil {
		t.Fatalf("peer --help: %v", err)
	}
	if !strings.Contains(helpOut, "addr [--json] <peer_id> <url> [url...]") {
		t.Fatalf("peer usage text missing addr:\n%s", helpOut)
	}
	if !strings.Contains(serveUsageHeader, "|addr|") {
		t.Fatalf("serveUsageHeader missing addr:\n%s", serveUsageHeader)
	}
	if err := cliPeer(nil); err == nil || !strings.Contains(err.Error(), "addr") {
		t.Fatalf("cliPeer(nil) usage should list addr: %v", err)
	}
	if err := cliPeer([]string{"unknown-subcmd"}); err == nil || !strings.Contains(err.Error(), "addr") {
		t.Fatalf("unknown command error should list addr: %v", err)
	}
	if _, err := capturePeerCLIAddr(t, "addr", "-h"); err != nil {
		t.Fatalf("peer addr -h should succeed as help: %v", err)
	}

	// CLI human-readable update: validates, deduplicates, persists addrs + updated_at.
	curNow = baseNow.Add(5 * time.Minute)
	out, err := capturePeerCLIAddr(t, "addr", pid, "http://10.0.1.9:7788/", "http://10.0.1.9:7788", "http://[2001:db8:0::9]:7788")
	if err != nil {
		t.Fatalf("cli peer addr: %v\noutput=%s", err, out)
	}
	if !strings.Contains(out, "已更新狗友地址：远端边牧（"+pid+" · active）· http://10.0.1.9:7788, http://[2001:db8::9]:7788") {
		t.Fatalf("unexpected readable output:\n%s", out)
	}
	got, err := hub.sup.peers.GetPeer(pid)
	if err != nil || got == nil {
		t.Fatalf("reload peer: %v", err)
	}
	wantAddrs := []string{"http://10.0.1.9:7788", "http://[2001:db8::9]:7788"}
	if !slices.Equal(got.Addrs, wantAddrs) {
		t.Fatalf("persisted addrs = %v, want %v", got.Addrs, wantAddrs)
	}
	if got.UpdatedAt != curNow.Unix() {
		t.Fatalf("updated_at = %d, want %d", got.UpdatedAt, curNow.Unix())
	}

	// `collie peer ls` reflects the new primary address.
	lsOut, err := capturePeerCLIAddr(t, "ls")
	if err != nil {
		t.Fatalf("cli peer ls: %v", err)
	}
	if !strings.Contains(lsOut, "http://10.0.1.9:7788") {
		t.Fatalf("peer ls missing updated primary addr:\n%s", lsOut)
	}

	// CLI --json mode prints valid JSON with updated peer view.
	curNow = baseNow.Add(10 * time.Minute)
	jsonOut, err := capturePeerCLIAddr(t, "addr", "--json", pid, "https://pal.example.com:8443/")
	if err != nil {
		t.Fatalf("cli peer addr --json: %v\noutput=%s", err, jsonOut)
	}
	var cliResp struct {
		OK      bool     `json:"ok"`
		Peer    PeerView `json:"peer"`
		Blocked bool     `json:"blocked"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(jsonOut)), &cliResp); err != nil {
		t.Fatalf("decode --json output: %v\nraw=%s", err, jsonOut)
	}
	if !cliResp.OK || cliResp.Peer.ID != pid || cliResp.Peer.PrimaryAddr != "https://pal.example.com:8443" ||
		!slices.Equal(cliResp.Peer.Addrs, []string{"https://pal.example.com:8443"}) ||
		cliResp.Peer.UpdatedAt.Unix() != curNow.Unix() {
		t.Fatalf("unexpected --json response: %+v", cliResp)
	}

	// PATCH omitting `addrs` (or passing `addrs: null`) must leave stored addrs untouched.
	resp, raw := hub.doOwner("PATCH", "/api/super/peers/"+pid, map[string]any{"note": "保留原地址"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH note status=%d body=%s", resp.StatusCode, raw)
	}
	got, _ = hub.sup.peers.GetPeer(pid)
	if !slices.Equal(got.Addrs, []string{"https://pal.example.com:8443"}) || got.Note != "保留原地址" {
		t.Fatalf("PATCH without addrs clobbered addrs: %+v", got)
	}

	resp, raw = hub.doOwner("PATCH", "/api/super/peers/"+pid, map[string]any{"addrs": nil, "name": "远端新名"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH addrs=null status=%d body=%s", resp.StatusCode, raw)
	}
	got, _ = hub.sup.peers.GetPeer(pid)
	if !slices.Equal(got.Addrs, []string{"https://pal.example.com:8443"}) || got.Name != "远端新名" {
		t.Fatalf("PATCH with addrs=null clobbered addrs: %+v", got)
	}

	// Combined atomic PATCH updating both name and addrs.
	resp, raw = hub.doOwner("PATCH", "/api/super/peers/"+pid, map[string]any{
		"name":  "迁移后边牧",
		"addrs": []string{"http://10.0.2.5:7788/", "http://10.0.2.5:7788", "http://10.0.2.6:7788"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("combined PATCH status=%d body=%s", resp.StatusCode, raw)
	}
	got, _ = hub.sup.peers.GetPeer(pid)
	if got.Name != "迁移后边牧" || !slices.Equal(got.Addrs, []string{"http://10.0.2.5:7788", "http://10.0.2.6:7788"}) {
		t.Fatalf("combined PATCH persisted unexpected state: %+v", got)
	}

	// Error paths on Owner API.
	for _, tc := range []struct {
		name     string
		target   string
		payload  map[string]any
		wantCode int
	}{
		{"empty_addrs", pid, map[string]any{"addrs": []string{}}, http.StatusBadRequest},
		{"invalid_url", pid, map[string]any{"addrs": []string{"10.0.0.1:7788"}}, http.StatusBadRequest},
		{"invalid_port", pid, map[string]any{"addrs": []string{"http://10.0.0.1:99999"}}, http.StatusBadRequest},
		{"over_limit", pid, map[string]any{"addrs": []string{
			"http://10.0.0.1:7788", "http://10.0.0.2:7788", "http://10.0.0.3:7788",
			"http://10.0.0.4:7788", "http://10.0.0.5:7788", "http://10.0.0.6:7788", "http://10.0.0.7:7788",
		}}, http.StatusBadRequest},
		{"unknown_peer", "peer-does-not-exist", map[string]any{"addrs": []string{"http://10.0.0.1:7788"}}, http.StatusNotFound},
		{"pull_server_peer", "peer-pull-srv", map[string]any{"addrs": []string{"http://10.0.0.1:7788"}}, http.StatusConflict},
		{"revoked_peer", "peer-revoked", map[string]any{"addrs": []string{"http://10.0.0.1:7788"}}, http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, b := hub.doOwner("PATCH", "/api/super/peers/"+tc.target, tc.payload)
			if r.StatusCode != tc.wantCode {
				t.Fatalf("%s: status=%d, want %d (body=%s)", tc.name, r.StatusCode, tc.wantCode, b)
			}
		})
	}
}

// TestPeerMigrationEndToEndDirectHub simulates a paired pal migrating their
// Hub to a new machine/endpoint while keeping the same hub_id and tokens:
//   - Before updating addrs on Hub A: B can still send to A, while A's ping and
//     send to B fail against B's old dead address.
//   - After `collie peer addr <peer_id> <new_url>` on Hub A: A's ping and send
//     immediately recover against B's new endpoint.
func TestPeerMigrationEndToEndDirectHub(t *testing.T) {
	disableAuthDelaysForTest(t)

	hubA := newTestPeerHub(t, "AlphaHub")
	hubB := newTestPeerHub(t, "BetaHub")

	// Pair A <-> B via invite -> pair -> approve.
	resp, raw := hubA.doOwner("POST", "/api/super/peers/invite", map[string]any{"mode": "advise"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("A invite: %d %s", resp.StatusCode, raw)
	}
	var invA PeerInviteResult
	if err := json.Unmarshal(raw, &invA); err != nil {
		t.Fatalf("decode invite: %v", err)
	}

	resp, raw = hubB.doOwner("POST", "/api/super/peers/pair", map[string]any{
		"invite_code": invA.InviteCode,
		"name":        "Alpha",
		"mode":        "advise",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("B pair: %d %s", resp.StatusCode, raw)
	}
	var pairB struct {
		Peer PeerView `json:"peer"`
	}
	if err := json.Unmarshal(raw, &pairB); err != nil {
		t.Fatalf("decode pairB: %v", err)
	}
	peerAOnB := pairB.Peer.ID

	peersA, err := hubA.sup.peers.ListPeers()
	if err != nil || len(peersA) != 1 {
		t.Fatalf("list A peers = (%v, %v)", peersA, err)
	}
	peerBOnA := peersA[0].ID

	resp, raw = hubA.doOwner("POST", "/api/super/peers/"+peerBOnA+"/approve", map[string]any{"mode": "advise"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("A approve B: %d %s", resp.StatusCode, raw)
	}

	// Sanity check: ping A -> B works before migration.
	pingRes, pingCode := hubA.sup.peers.PingPeer(context.Background(), peerBOnA)
	if pingCode != http.StatusOK || !pingRes.OK {
		t.Fatalf("pre-migration ping A->B failed: code=%d res=%+v", pingCode, pingRes)
	}

	// Simulate Hub B migrating to a new machine/port with the same DB & tokens:
	// shut down old listener and serve hubB.srv.Routes() on a fresh listener.
	oldBURL := hubB.http.URL
	hubB.http.Close()
	migratedB := httptest.NewServer(hubB.srv.Routes())
	t.Cleanup(migratedB.Close)
	hubB.http = migratedB
	hubB.client = migratedB.Client()
	hubB.srv.publicURLs = []string{migratedB.URL}

	// Migrated B can still send inbound messages to A (A's address is unchanged).
	resp, raw = hubB.doOwner("POST", "/api/super/peers/"+peerAOnB+"/send", map[string]any{
		"topic_id":       "migration-check",
		"kind":           "fyi",
		"body":           "I moved to a new machine!",
		"approval_token": hubB.approveSend(),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("migrated B->A send should still work: %d %s", resp.StatusCode, raw)
	}

	// Hub A still holds B's old dead address, so A->B ping and send fail.
	pingRes, _ = hubA.sup.peers.PingPeer(context.Background(), peerBOnA)
	if pingRes.OK {
		t.Fatalf("expected A->B ping to fail before addr update, got %+v", pingRes)
	}
	resp, raw = hubA.doOwner("POST", "/api/super/peers/"+peerBOnA+"/send", map[string]any{
		"topic_id":       "migration-check",
		"kind":           "reply",
		"body":           "Can you hear me on old addr?",
		"approval_token": hubA.approveSend(),
	})
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("expected A->B send to fail before addr update, got 200 %s", raw)
	}

	// Owner on Hub A runs `collie peer addr <peer_id> <new_url>` (with dup + trailing slash).
	cliHomeA := t.TempDir()
	if err := os.WriteFile(filepath.Join(cliHomeA, "token"), []byte(hubA.token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cliHomeA, "addr"), []byte(hubA.http.URL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COLLIE_HOME", cliHomeA)

	out, err := capturePeerCLIAddr(t, "addr", peerBOnA, migratedB.URL+"/", migratedB.URL)
	if err != nil {
		t.Fatalf("collie peer addr on Hub A: %v\noutput=%s", err, out)
	}
	if !strings.Contains(out, migratedB.URL) || strings.Contains(out, oldBURL) {
		t.Fatalf("unexpected addr CLI output: %s", out)
	}

	// Immediately after updating addr, A->B ping AND send succeed!
	pingRes, pingCode = hubA.sup.peers.PingPeer(context.Background(), peerBOnA)
	if pingCode != http.StatusOK || !pingRes.OK || pingRes.Addr != migratedB.URL {
		t.Fatalf("post-migration ping A->B failed: code=%d res=%+v", pingCode, pingRes)
	}
	resp, raw = hubA.doOwner("POST", "/api/super/peers/"+peerBOnA+"/send", map[string]any{
		"topic_id":       "migration-check",
		"kind":           "reply",
		"body":           "Updated your address, welcome to the new box!",
		"approval_token": hubA.approveSend(),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("post-migration A->B send failed: %d %s", resp.StatusCode, raw)
	}
	var sendRes PeerSendResult
	if err := json.Unmarshal(raw, &sendRes); err != nil {
		t.Fatalf("decode sendRes: %v", err)
	}
	if !sendRes.OK || sendRes.Addr != migratedB.URL {
		t.Fatalf("expected delivery via %s, got %+v", migratedB.URL, sendRes)
	}
}

// TestPeerMigrationPullClientRestartsPoller verifies that updating a
// pull_client peer's addrs cancels a backing-off poller immediately and
// reconnects to the migrated pull_server hub without waiting for backoff.
func TestPeerMigrationPullClientRestartsPoller(t *testing.T) {
	t.Parallel()
	disableAuthDelaysForTest(t)

	hubA := newTestPeerHub(t, "PullServerMigrate")
	hubB := newTestPeerHub(t, "PullClientMigrate")
	hubA.sup.peers.pollWaitSec = 1
	hubB.sup.peers.pollWaitSec = 1

	// Pair B (no inbound addrs -> pull_client) against A (pull_server).
	hubB.srv.publicURLs = nil
	resp, raw := hubA.doOwner("POST", "/api/super/peers/invite", map[string]any{"mode": "advise"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("A invite: %d %s", resp.StatusCode, raw)
	}
	var invA PeerInviteResult
	if err := json.Unmarshal(raw, &invA); err != nil {
		t.Fatalf("decode invite: %v", err)
	}

	viewB, code, err := hubB.sup.peers.PairWithInvite(context.Background(), invA.InviteCode, "PullA", "advise", nil)
	if err != nil || code != http.StatusOK || viewB.LinkMode != peerLinkPullClient {
		t.Fatalf("B pull pair = (%+v, %d, %v)", viewB, code, err)
	}
	peersA, _ := hubA.sup.peers.ListPeers()
	if len(peersA) != 1 || peersA[0].LinkMode != peerLinkPullServer {
		t.Fatalf("expected pull_server peer on A, got %+v", peersA)
	}
	peerBOnA := peersA[0].ID

	if _, code, err := hubA.sup.peers.ApprovePeer(context.Background(), peerBOnA, "", "advise", nil, []string{hubA.http.URL}); err != nil || code != http.StatusOK {
		t.Fatalf("A approve B: code=%d err=%v", code, err)
	}

	pollCtx, cancelPoll := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancelPoll()
		hubB.sup.peers.Stop(2 * time.Second)
	})
	hubB.sup.peers.Start(pollCtx)

	waitCond := func(desc string, timeout time.Duration, fn func() bool) {
		t.Helper()
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			if fn() {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", desc)
	}

	waitCond("initial pull activation on B", 4*time.Second, func() bool {
		p, _ := hubB.sup.peers.GetPeer(viewB.ID)
		return p != nil && p.Status == "active" && hubB.sup.peers.isPullOnline(viewB.ID)
	})

	// Make backoff very long (30s) so the test proves restartPoller wakes it
	// immediately instead of letting backoff expire naturally.
	hubB.sup.peers.mu.Lock()
	hubB.sup.peers.pollBackoffBase = 30 * time.Second
	hubB.sup.peers.mu.Unlock()

	// Migrate Hub A to a new listener and shut down the old one.
	hubA.http.Close()
	waitCond("poller detects old Hub A gone and enters backoff", 4*time.Second, func() bool {
		return !hubB.sup.peers.isPullOnline(viewB.ID)
	})

	migratedA := httptest.NewServer(hubA.srv.Routes())
	t.Cleanup(migratedA.Close)
	hubA.http = migratedA
	hubA.client = migratedA.Client()
	hubA.srv.publicURLs = []string{migratedA.URL}

	// Update Hub A's address on Hub B via PATCH /api/super/peers/{id}.
	resp, raw = hubB.doOwner("PATCH", "/api/super/peers/"+viewB.ID, map[string]any{
		"addrs": []string{migratedA.URL},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH pull_client addrs: %d %s", resp.StatusCode, raw)
	}

	// Poller must immediately reconnect to migratedA (far faster than 30s backoff)
	// and pull a message queued by migrated Hub A.
	waitCond("pull_client reconnects to migrated Hub A", 4*time.Second, func() bool {
		return hubB.sup.peers.isPullOnline(viewB.ID) && hubA.sup.peers.isPullOnline(peerBOnA)
	})

	resp, raw = hubA.doOwner("POST", "/api/super/peers/"+peerBOnA+"/send", map[string]any{
		"topic_id":       "pull-migrate",
		"kind":           "fyi",
		"body":           "Delivered over migrated pull_server!",
		"approval_token": hubA.approveSend(),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("migrated A->B pull send: %d %s", resp.StatusCode, raw)
	}

	waitCond("B receives queued message from migrated Hub A", 4*time.Second, func() bool {
		msgs, _ := hubB.sup.peers.ListPeerMessages(viewB.ID, 10)
		for _, m := range msgs {
			if m.TopicID == "pull-migrate" && strings.Contains(m.Body, "migrated pull_server") {
				return true
			}
		}
		return false
	})
}
