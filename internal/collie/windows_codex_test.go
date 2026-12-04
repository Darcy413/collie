package collie

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestWindowsCodexRegistry(t *testing.T) {
	old := findWindowsCodex
	t.Cleanup(func() { findWindowsCodex = old })
	findWindowsCodex = func(string) (windowsCodexInstallation, error) {
		return windowsCodexInstallation{}, errors.New("missing Windows CLI")
	}
	s := &Server{home: t.TempDir()}
	if s.agentMissing("", windowsCodexKind) == nil {
		t.Fatal("missing Windows CLI must not start")
	}
	findWindowsCodex = func(string) (windowsCodexInstallation, error) {
		return windowsCodexInstallation{bin: "/mnt/c/codex.exe", tui: "/bin/codex"}, nil
	}
	if err := s.agentMissing("", windowsCodexKind); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(detectAgents(s.home), windowsCodexKind) || !slices.Contains(parseAgentsHeader("codex,"+windowsCodexKind), windowsCodexKind) {
		t.Fatal("Windows kind must be advertised to hub separately")
	}
	if kinds["codex"] != "codex" || kinds[windowsCodexKind] != windowsCodexKind || !isBridgeKind(windowsCodexKind) || isBridgeKind("codex") {
		t.Fatal("native Linux Codex must remain unchanged")
	}
	if len(bypassArgs(windowsCodexKind)) != 0 || len(withBypass(nil, windowsCodexKind, false)) != 0 {
		t.Fatal("Windows desktop approvals must not be auto-bypassed")
	}
	if !slices.Equal(resumeArgs(windowsCodexKind, "sid"), []string{"--resume", "sid"}) || explicitSessionArg(windowsCodexKind, []string{"--resume", "sid"}) != "sid" {
		t.Fatal("resume routing did not preserve separate kind")
	}
}

func TestWindowsCodexEnvAndArgs(t *testing.T) {
	got := windowsCodexEnv([]string{"PATH=/bin", "CODEX_HOME=/linux/codex", "WSLENV=CODEX_HOME/p:HTTP_PROXY/u:CODEX_HOME/lp", "OTHER=1"})
	want := []string{"PATH=/bin", "WSLENV=HTTP_PROXY/u", "OTHER=1"}
	if !slices.Equal(got, want) {
		t.Fatalf("environment = %q, want %q", got, want)
	}
	backend := windowsCodexBackendEnv([]string{"WSLENV=CODEX_HOME/p:OTHER/u", "CODEX_HOME=/linux", "COLLIE_WSL_HOME=old"}, "Ubuntu", "/tmp/collie data")
	if !slices.Contains(backend, "COLLIE_WSL_DISTRO=Ubuntu") || !slices.Contains(backend, "COLLIE_WSL_HOME=/tmp/collie data") || !slices.Contains(backend, "WSLENV=OTHER/u:COLLIE_WSL_DISTRO/w:COLLIE_WSL_HOME/w") {
		t.Fatalf("backend env=%q", backend)
	}
	brief := workerBrief("/opt/my collie", &Worker{Kind: windowsCodexKind, Name: "test-windows", Task: "task", Thread: "chat:main"})
	if !strings.Contains(brief, `wsl.exe --distribution $env:COLLIE_WSL_DISTRO --exec env "COLLIE_HOME=$env:COLLIE_WSL_HOME" '/opt/my collie' report --worker 'test-windows'`) {
		t.Fatal("native Windows reporting command is not routed back to the originating WSL")
	}
	cfg := acpBridgeConfig{Resume: "session-1", Model: "my-model", Effort: "high"}
	args := windowsCodexTUIArgs(cfg, "/tmp/some socket", `C:\path with spaces\中文`)
	want = []string{"resume", "session-1", "--remote", "unix:///tmp/some socket", "-C", `C:\path with spaces\中文`, "--no-alt-screen", "-c", "check_for_update_on_startup=false", "-m", "my-model", "-c", `model_reasoning_effort="high"`}
	if !slices.Equal(args, want) {
		t.Fatalf("args = %q, want %q", args, want)
	}
	if !slices.Contains(windowsCodexTUIArgs(acpBridgeConfig{}, "/tmp/sock", `C:\test`), "on-request") || slices.Contains(args, "-a") {
		t.Fatal("fresh sessions require approval; remote resume must retain its own permissions")
	}
	if !windowsCodexFeatureEnabled("browser_use stable true\r\ncomputer_use stable true\r\n") || windowsCodexFeatureEnabled("computer_use stable false\n") || windowsCodexFeatureEnabled("other_computer_use stable true\n") {
		t.Fatal("incorrect computer_use feature parsing")
	}
	if err := runWindowsCodex(context.Background(), acpBridgeConfig{Bypass: true}, windowsCodexInstallation{}); err == nil {
		t.Fatal("bypass must be rejected")
	}
}

func TestWindowsCodexObserver(t *testing.T) {
	o := &windowsCodexObserver{dir: t.TempDir(), pane: "w1:p1"}
	ctx := context.Background()
	observe := func(raw string, server bool) { o.observe(ctx, []byte(raw), server) }
	observe(`{"method":"thread/started","params":{"thread":{"id":"unrelated"}}}`, true)
	if o.session != "" {
		t.Fatal("unrelated thread notification claimed")
	}
	observe(`{"id":"start","method":"thread/start","params":{}}`, false)
	observe(`{"id":"start","result":{"thread":{"id":"sid","name":"test"}}}`, true)
	if o.session != "sid" || o.state != "idle" {
		t.Fatalf("session=%s state=%s", o.session, o.state)
	}
	if m, ok := readACPPaneMeta(o.dir, o.pane); !ok || m.SessionID != "sid" {
		t.Fatal("pane metadata not persisted")
	}
	observe(`{"method":"turn/started","params":{"threadId":"sid"}}`, true)
	if o.state != "working" {
		t.Fatal(o.state)
	}
	observe(`{"id":17,"method":"item/commandExecution/requestApproval","params":{"threadId":"sid"}}`, true)
	if o.state != "blocked" {
		t.Fatal(o.state)
	}
	observe(`{"id":17,"result":{"decision":"decline"}}`, false)
	if o.state != "working" {
		t.Fatal(o.state)
	}
	observe(`{"method":"turn/completed","params":{"threadId":"different"}}`, true)
	if o.state != "working" {
		t.Fatal("foreign thread changed state")
	}
	observe(`{"method":"turn/completed","params":{"threadId":"sid"}}`, true)
	if o.state != "idle" {
		t.Fatal(o.state)
	}
	observe(`{"id":3,"method":"thread/resume","params":{}}`, false)
	observe(`{"id":3,"result":{"thread":{"id":"new-sid"}}}`, true)
	if o.session != "new-sid" || o.state != "idle" {
		t.Fatal("resume failed")
	}
}

func TestWindowsCodexRolloutLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink permission varies on Windows")
	}
	dir := t.TempDir()
	id := "12345678-1234-1234-1234-123456789abc"
	p := filepath.Join(dir, "rollout-2026-12-04T12-00-00-"+id+".jsonl")
	if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &Server{dataDir: t.TempDir()}
	td := s.bridgeTranscriptDir(windowsCodexKind)
	if err := linkWindowsCodexRollout(td, id, p); err != nil {
		t.Fatal(err)
	}
	if err := linkWindowsCodexRollout(td, id, p); err != nil {
		t.Fatal(err)
	}
	if err := linkWindowsCodexRollout(td, "../other", p); err == nil {
		t.Fatal("invalid session accepted")
	}
	if err := linkWindowsCodexRollout(td, id, filepath.Join(dir, "secret.jsonl")); err == nil {
		t.Fatal("wrong session accepted")
	}
	got, format := s.findTranscript(windowsCodexKind, "id", id, "", "")
	if got != filepath.Join(td, id+".jsonl") || format != "codex" {
		t.Fatalf("lookup %q %q", got, format)
	}
	got, format = s.findTranscriptByExplicitID(windowsCodexKind, id)
	if got == "" || format != "codex" {
		t.Fatal("history lookup failed")
	}
}

func TestWindowsCodexRelay(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses Unix cat")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	finished := make(chan error, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			finished <- err
			return
		}
		defer ws.CloseNow()
		finished <- relayWindowsCodex(ctx, ws, exec.Command("cat"), nil)
	}))
	defer server.Close()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	// Arbitrary JSON-RPC incl. approval replies, escaped Windows paths, and
	// a pretty-printed frame must survive the stdio line transport.
	message := []byte("{\n\"id\":7,\"result\":{\"decision\":\"decline\",\"path\":\"C:\\\\路径\\\\file.txt\"}}")
	if err := ws.Write(ctx, websocket.MessageText, message); err != nil {
		t.Fatal(err)
	}
	_, res, err := ws.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	_ = json.Unmarshal(message, &a)
	_ = json.Unmarshal(res, &b)
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	if string(x) != string(y) {
		t.Fatalf("relay changed payload: %s", res)
	}
	_ = ws.CloseNow()
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal("child did not close on disconnect")
	}
}

// Opt-in integration test: never runs on a normal test invocation and never
// opens/controls the desktop. It uses Windows' existing login and settings in
// a separate app-server process, with an ephemeral, read-only thread.
func TestWindowsCodexLive(t *testing.T) {
	if os.Getenv("COLLIE_TEST_WINDOWS_CODEX") != "1" {
		t.Skip("requires WSL + configured Windows Codex Computer Use")
	}
	home, _ := os.UserHomeDir()
	inst, err := discoverWindowsCodex(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Windows backend %s (%s)", inst.bin, inst.version)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cwd := t.TempDir()
	winCwd, err := wslCodexPath(ctx, "-w", cwd)
	if err != nil {
		t.Fatal(err)
	}
	// Short private socket directory avoids the Unix sockaddr length limit.
	dir, err := os.MkdirTemp("", "cwcu-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(dir, "rpc.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	finished := make(chan error, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			finished <- err
			return
		}
		defer ws.CloseNow()
		cmd := exec.Command(inst.bin, "app-server", "--listen", "stdio://")
		cmd.Dir = cwd
		cmd.Env = windowsCodexEnv(os.Environ())
		finished <- relayWindowsCodex(ctx, ws, cmd, nil)
	})}
	go server.Serve(ln)
	defer server.Close()
	client, err := dialCodex(ctx, sock)
	if err != nil {
		t.Fatal(err)
	}
	defer client.close()
	var config struct {
		Config struct {
			Plugins map[string]struct {
				Enabled bool `json:"enabled"`
			} `json:"plugins"`
		} `json:"config"`
	}
	if err := client.call("config/read", map[string]any{"cwd": winCwd, "includeLayers": false}, &config); err != nil {
		t.Fatal(err)
	}
	var thread struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
		Cwd string `json:"cwd"`
	}
	if err := client.call("thread/start", map[string]any{"cwd": winCwd, "ephemeral": true, "approvalPolicy": "on-request", "sandbox": "read-only"}, &thread); err != nil {
		t.Fatal(err)
	}
	if thread.Thread.ID == "" || !strings.EqualFold(thread.Cwd, winCwd) {
		t.Fatalf("wrong Windows thread cwd: %q", thread.Cwd)
	}
	var status struct {
		Data []struct {
			Name  string                     `json:"name"`
			Tools map[string]json.RawMessage `json:"tools"`
		} `json:"data"`
	}
	if err := client.call("mcpServerStatus/list", map[string]any{}, &status); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range status.Data {
		if m.Name == "cua_repl" && len(m.Tools) > 0 {
			found = true
			t.Logf("computer-use MCP tools advertised: %d", len(m.Tools))
		}
	}
	if !found {
		t.Fatal("Windows backend is running but Computer Use provider did not advertise tools")
	}
	client.close()
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal("Windows app-server did not shut down")
	}
}
