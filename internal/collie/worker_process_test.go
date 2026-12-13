package collie

import (
	"bufio"
	"context"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPaneWorkDescendants(t *testing.T) {
	t.Parallel()
	srv := &Server{}
	info := PaneProcessInfo{
		ShellPID: 10, ForegroundGroupID: 20,
		ForegroundProcesses: []PaneProcess{{PID: 21, Argv: []string{"node", "claude"}}},
	}
	tree := []procTreeEntry{
		{PID: 20, PPID: 10, PGID: 20}, // agent launcher
		{PID: 21, PPID: 20, PGID: 20}, // CLI
		{PID: 30, PPID: 21, PGID: 20}, // idle shell
		{PID: 40, PPID: 21, PGID: 40}, // MCP launcher shell
		{PID: 41, PPID: 40, PGID: 40}, // MCP server
		{PID: 42, PPID: 41, PGID: 40}, // daemon child
	}
	args := map[int][]string{
		20: {"launcher"}, 21: {"node", "claude"}, 30: {"bash", "--rcfile", "test.sh", "-i"},
		40: {"sh", "-c", "npx -y @modelcontextprotocol/server-filesystem"},
		41: {"npm exec @modelcontextprotocol/server-filesystem"}, 42: {"daemon-helper"},
	}
	if srv.paneHasWorkDescendant(info, "claude", tree, args) {
		t.Fatal("pane with idle shell and MCP subtree has no outstanding work")
	}
	args[41] = []string{"python3", "-m", "mcp_server_example"}
	if srv.paneHasWorkDescendant(info, "claude", tree, args) {
		t.Fatal("pane with a Python MCP daemon has no outstanding work")
	}
	tree = append(tree, procTreeEntry{PID: 50, PPID: 30, PGID: 20})
	args[50] = []string{"tail", "-f", "job.log"}
	if !srv.paneHasWorkDescendant(info, "claude", tree, args) {
		t.Fatal("command below a shell must count even in the foreground process group")
	}
	args[50] = []string{"sh", "-c", "while :; do :; done"}
	if !srv.paneHasWorkDescendant(info, "claude", tree, args) {
		t.Fatal("shell executing builtins must count without an external child")
	}
}

func TestPaneWorkDescendantsMCPEntrypoints(t *testing.T) {
	t.Parallel()
	srv := &Server{}
	info := PaneProcessInfo{ShellPID: 10, ForegroundGroupID: 20}
	tree := []procTreeEntry{
		{PID: 20, PPID: 10, PGID: 20},
		{PID: 30, PPID: 20, PGID: 30}, // MCP entry point
		{PID: 31, PPID: 30, PGID: 30}, // child server
		{PID: 32, PPID: 31, PGID: 32}, // daemon
	}
	for _, tc := range []struct {
		name string
		argv []string
		mcp  bool
	}{
		{"server", []string{"/usr/bin/node", "./mcp/server.mjs"}, true},
		{"launcher", []string{"nodejs", "./mcp/launch.mjs", "--stdio"}, true},
		{"absolute", []string{"node", "/opt/plugin/mcp/server.mjs", "--stdio"}, true},
		{"parent traversal", []string{"node", "scripts/../mcp/server.mjs"}, true},
		{"clean path", []string{"bun", "mcp/tmp/../launch.ts"}, true},
		{"another runtime", []string{"python3", "mcp/server.py"}, true},
		{"executable", []string{"/opt/plugin/mcp/launch.sh", "--stdio"}, true},
		{"plain server", []string{"node", "./server.mjs"}, false},
		{"plain launcher", []string{"node", "./launch.mjs"}, false},
		{"other script", []string{"node", "./mcp/build.mjs"}, false},
		{"other directory", []string{"node", "./notmcp/server.mjs"}, false},
		{"outside mcp", []string{"node", "./mcp/../server.mjs"}, false},
		{"non-runtime", []string{"cat", "./mcp/server.mjs"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := paneMCPServer(tc.argv); got != tc.mcp {
				t.Fatalf("paneMCPServer(%q) = %v, want %v", tc.argv, got, tc.mcp)
			}
			args := map[int][]string{
				20: {"claude"}, 30: slices.Clone(tc.argv), 31: {"node", "dist/server.mjs"}, 32: {"daemon"},
			}
			wantWork := !tc.mcp
			if got := srv.paneHasWorkDescendant(info, "claude", tree, args); got != wantWork {
				t.Fatalf("work below %q = %v, want %v", tc.argv, got, wantWork)
			}
		})
	}
}

func TestPaneWorkDescendantsCodexHelpers(t *testing.T) {
	t.Parallel()
	srv := &Server{}
	info := PaneProcessInfo{ShellPID: 10, ForegroundGroupID: 20}
	tree := []procTreeEntry{
		{PID: 20, PPID: 10, PGID: 20},
		{PID: 30, PPID: 20, PGID: 30},
	}
	for _, tc := range []struct {
		name string
		opts []string
		work bool
	}{
		{"default", nil, false},
		{"grpc stdio URL", []string{"--listen", "grpc+stdio://"}, false},
		{"grpc stdio URL joined", []string{"--listen=grpc+stdio://"}, false},
		{"stdio URL", []string{"--listen", "stdio://"}, false},
		{"stdio URL joined", []string{"--listen=stdio://"}, false},
		{"stdio", []string{"--listen", "stdio"}, false},
		{"stdio joined", []string{"--listen=stdio"}, false},
		{"bare grpc stdio", []string{"--listen", "grpc+stdio"}, true},
		{"bare grpc stdio joined", []string{"--listen=grpc+stdio"}, true},
		{"other transport", []string{"--listen", "tcp"}, true},
		{"other endpoint", []string{"--listen=grpc+stdio://job"}, true},
		{"missing flag", []string{"stdio"}, true},
		{"missing value", []string{"--listen"}, true},
		{"extra argument", []string{"--listen", "grpc+stdio://", "--other"}, true},
		{"extra argument joined", []string{"--listen=stdio", "job"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := map[int][]string{
				20: {"/opt/bin/codex", "resume"},
				30: append([]string{"/opt/bin/codex-code-mode-host"}, tc.opts...),
			}
			if got := srv.paneHasWorkDescendant(info, "codex", tree, args); got != tc.work {
				t.Fatalf("work for %q = %v, want %v", args[30], got, tc.work)
			}
		})
	}
	args := map[int][]string{20: {"codex"}, 30: {"codex-code-mode-host", "--listen", "grpc+stdio://"}}
	if !srv.paneHasWorkDescendant(info, "claude", tree, args) {
		t.Fatal("the Code Mode Host exception is specific to Codex")
	}
	args[20] = []string{"bash"}
	if !srv.paneHasWorkDescendant(info, "codex", tree, args) {
		t.Fatal("helpers started by a launcher shell must still count as work")
	}
}

func TestPaneWorkDescendantsCodexLauncher(t *testing.T) {
	t.Parallel()
	srv := &Server{}
	info := PaneProcessInfo{
		ShellPID: 10, ForegroundGroupID: 20,
		ForegroundProcesses: []PaneProcess{{PID: 21, Name: "codex"}},
	}
	tree := []procTreeEntry{
		{PID: 20, PPID: 10, PGID: 20},
		{PID: 21, PPID: 20, PGID: 20},
		{PID: 30, PPID: 21, PGID: 30},
		{PID: 31, PPID: 21, PGID: 31},
		{PID: 32, PPID: 21, PGID: 32},
	}
	args := map[int][]string{
		20: {"node", "/opt/bin/codex.js"}, 21: {"/opt/bin/codex", "resume"},
		30: {"codex-code-mode-host", "--listen", "grpc+stdio://"},
		31: {"node", "./mcp/server.mjs"}, 32: {"node", "./mcp/launch.mjs"},
	}
	if srv.paneHasWorkDescendant(info, "codex", tree, args) {
		t.Fatal("the npm wrapper, foreground CLI and persistent helpers should be idle")
	}
	for _, tc := range []struct {
		name string
		ppid int
	}{
		{"sibling job", 21},
		{"code mode job", 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withJob := append(slices.Clone(tree), procTreeEntry{PID: 40, PPID: tc.ppid, PGID: 40})
			withArgs := make(map[int][]string, len(args)+1)
			for pid, argv := range args {
				withArgs[pid] = slices.Clone(argv)
			}
			withArgs[40] = []string{"go", "test", "./..."}
			if !srv.paneHasWorkDescendant(info, "codex", withJob, withArgs) {
				t.Fatalf("missed background job under PID %d", tc.ppid)
			}
		})
	}
}

func TestPaneWorkDescendantsCodexProfile(t *testing.T) {
	t.Parallel()
	const profile = "custom-cli"
	srv := &Server{dataDir: t.TempDir()}
	writeTestBridgeTUIPlugin(t, srv.dataDir, profile, profile, "codex")
	for _, tc := range []struct {
		name string
		cli  PaneProcess
	}{
		{"native CLI", PaneProcess{PID: 21, Argv: []string{"node", "/opt/bin/codex"}}},
		{"profile binary", PaneProcess{PID: 21, Argv: []string{"/opt/bin/" + profile}}},
		{"profile title", PaneProcess{PID: 21, Name: profile, Argv: []string{"node", "wrapper.js"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := PaneProcessInfo{
				ShellPID: 10, ForegroundGroupID: 20,
				ForegroundProcesses: []PaneProcess{tc.cli},
			}
			tree := []procTreeEntry{
				{PID: 20, PPID: 10, PGID: 20},
				{PID: 21, PPID: 20, PGID: 20},
				{PID: 30, PPID: 21, PGID: 30},
			}
			args := map[int][]string{20: {"sh"}, 21: slices.Clone(tc.cli.Argv), 30: {"codex-code-mode-host"}}
			if srv.paneHasWorkDescendant(info, profile, tree, args) {
				t.Fatal("a detect_as codex profile should settle with only its Code Mode Host")
			}
			tree = append(tree, procTreeEntry{PID: 40, PPID: 30, PGID: 40})
			args[40] = []string{"sleep", "30"}
			if !srv.paneHasWorkDescendant(info, profile, tree, args) {
				t.Fatal("missed a job launched by the profile's Code Mode Host")
			}
		})
	}
}

func TestWorkerGCLocalProcessAndExplicitStop(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("requires local Unix process inspection")
	}
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, "sh", "-c", "sleep 30 & child=$!; echo \"$child\"; read _; kill \"$child\"; wait \"$child\"")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || pid <= 1 {
		t.Fatalf("test command did not report a child PID: %q", line)
	}

	now := time.Now().UTC()
	old := now.Add(-3 * time.Hour)
	const pane = "w1:p1"
	node := &gcMockNode{
		panes: []gcMockPane{{
			name: "worker", paneID: pane, wsID: "w1", kind: "claude", status: "idle", sess: "session", screen: "❯ ",
		}},
		processInfo: map[string]PaneProcessInfo{pane: {ShellPID: cmd.Process.Pid}},
	}
	srv, sp := newWorkerGCTestEnv(t, node, nil)
	w := &Worker{
		Name: "worker", PaneID: pane, WorkspaceID: "w1", Kind: "claude", Status: workerStatusIdle,
		CreatedBy: routerName, CreatedAt: old, IdleSince: &old, Session: "session", Thread: mainThread,
	}
	sp.st.Workers[w.Name] = w
	live := map[string]liveAgent{w.Name: {Pane: pane, Status: "idle"}}
	answered := map[string]bool{"": true}

	if got := sp.runWorkerGCSweep(ctx, live, answered, now); got != 0 || w.Ended || len(node.closedWS) != 0 {
		t.Fatalf("GC closed a live child: closed=%v worker=%+v", node.closedWS, w)
	}
	if got := sp.runEmergencyWorkerGCSweep(ctx, live, answered, "", time.Minute, "memory", now); got != 0 || w.Ended {
		t.Fatalf("emergency hibernation closed a live child: closed=%v worker=%+v", node.closedWS, w)
	}

	sp.mu.Lock()
	w.Status = workerStatusWorking
	sp.initWorkerRetryMapsLocked()
	sp.workerBaseline[w.Name] = workerTurnBaseline{deliveredAt: now, resumed: true}
	sp.workerTurnAt[w.Name] = now
	sp.mu.Unlock()
	sp.testSettleWorker(ctx, w, false, workerStatusIdle, false)
	if w.Status != workerStatusWaiting || len(sp.st.Triggers) != 0 {
		t.Fatalf("settled with a live child: status=%s triggers=%+v", w.Status, sp.st.Triggers)
	}
	probes := node.processCalls
	if status, result := srv.stopWorker(ctx, w.Name, false); status != 200 || !w.Stopped || len(node.closedWS) != 1 {
		t.Fatalf("explicit stop failed: status=%d result=%+v closed=%v", status, result, node.closedWS)
	}
	if node.processCalls != probes {
		t.Fatalf("explicit stop consulted background process check: calls=%d, want %d", node.processCalls, probes)
	}
}
