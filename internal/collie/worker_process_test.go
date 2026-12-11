package collie

import (
	"bufio"
	"context"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPaneWorkDescendants(t *testing.T) {
	t.Parallel()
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
	if paneHasWorkDescendant(info, "claude", tree, args) {
		t.Fatal("pane with idle shell and MCP subtree has no outstanding work")
	}
	args[41] = []string{"python3", "-m", "mcp_server_example"}
	if paneHasWorkDescendant(info, "claude", tree, args) {
		t.Fatal("pane with a Python MCP daemon has no outstanding work")
	}
	tree = append(tree, procTreeEntry{PID: 50, PPID: 30, PGID: 20})
	args[50] = []string{"tail", "-f", "job.log"}
	if !paneHasWorkDescendant(info, "claude", tree, args) {
		t.Fatal("command below a shell must count even in the foreground process group")
	}
	args[50] = []string{"sh", "-c", "while :; do :; done"}
	if !paneHasWorkDescendant(info, "claude", tree, args) {
		t.Fatal("shell executing builtins must count without an external child")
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
