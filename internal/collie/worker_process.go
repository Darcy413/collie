package collie

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// paneHasLocalWork checks the process tree rooted at the pane's own PTY
// shell. It is a best-effort probe for settlement and automatic hibernation.
// Remote process IDs belong to the node and cannot be inspected here.
func (s *Server) paneHasLocalWork(ctx context.Context, paneID, kind string) bool {
	if s == nil || s.herdr == nil || !isHubLocalPane(paneID) {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	info, err := s.herdr.ProcessInfo(ctx, paneID)
	if err != nil || info.ShellPID <= 1 {
		return false
	}
	descendants := listDescendantProcs(info.ShellPID)
	if len(descendants) == 0 || ctx.Err() != nil {
		return false
	}
	return s.paneHasWorkDescendant(info, kind, descendants, paneProcessArgs(ctx, descendants))
}

func paneProcessArgs(ctx context.Context, descendants []procTreeEntry) map[int][]string {
	args := make(map[int][]string, len(descendants))
	if runtime.GOOS == "linux" {
		for _, proc := range descendants {
			if ctx.Err() != nil {
				break
			}
			raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(proc.PID), "cmdline"))
			if err == nil && len(raw) > 0 {
				args[proc.PID] = strings.Split(strings.TrimRight(string(raw), "\x00"), "\x00")
			}
		}
		return args
	}
	pids := make([]string, 0, len(descendants))
	for _, proc := range descendants {
		pids = append(pids, strconv.Itoa(proc.PID))
	}
	out, _ := exec.CommandContext(ctx, "ps", "-ww", "-p", strings.Join(pids, ","), "-o", "pid=,command=").Output()
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			if pid, err := strconv.Atoi(fields[0]); err == nil {
				args[pid] = fields[1:]
			}
		}
	}
	return args
}

func (s *Server) paneHasWorkDescendant(info PaneProcessInfo, kind string, descendants []procTreeEntry, args map[int][]string) bool {
	parents := make(map[int]int, len(descendants))
	hasChild := make(map[int]bool, len(descendants))
	for _, proc := range descendants {
		parents[proc.PID] = proc.PPID
		hasChild[proc.PPID] = true
	}
	launchers := map[int]bool{}
	addLauncher := func(pid int) {
		for parents[pid] != 0 && !launchers[pid] {
			launchers[pid] = true
			pid = parents[pid]
		}
	}
	addLauncher(info.ForegroundGroupID)

	// A TUI profile can use its own name or the native CLI named by detect_as.
	detectKind := s.resolveTranscriptKind(kind)
	agentNames := agentTitleTokens(kind)
	if detectKind != kind {
		agentNames = append(agentNames, agentTitleTokens(detectKind)...)
	}
	isAgent := func(proc PaneProcess) bool {
		proc.Argv = processArgv(proc)
		return matchesNativeAgentProcess(detectKind, proc) ||
			slices.Contains(agentNames, paneCommandName(proc.Name)) ||
			(len(proc.Argv) > 0 && slices.Contains(agentNames, paneCommandName(proc.Argv[0])))
	}
	agents := map[int]bool{}
	for _, proc := range info.ForegroundProcesses {
		if isAgent(proc) {
			agents[proc.PID] = true
			addLauncher(proc.PID)
		}
	}

	// listDescendantProcs visits parents before their children. The launcher
	// chain and idle shells can contain jobs, so keep examining their children.
	mcp := map[int]bool{}
	for _, proc := range descendants {
		argv := args[proc.PID]
		if mcp[proc.PPID] || paneMCPServer(argv) {
			mcp[proc.PID] = true
			continue
		}
		if launchers[proc.PID] || len(argv) == 0 {
			continue
		}
		// The foreground group leader can be a shell or an npm wrapper.
		if detectKind == "codex" && launchers[proc.PPID] && paneCodexHelper(argv) &&
			(agents[proc.PPID] || isAgent(PaneProcess{Argv: args[proc.PPID]})) {
			continue
		}
		if shellNamesSet[paneCommandName(argv[0])] && (hasChild[proc.PID] || !paneShellRunsCommand(argv[1:])) {
			continue
		}
		return true
	}
	return false
}

// Codex keeps the stdio Code Mode Host alive between turns. Its children
// can run jobs, so skip only the host itself.
func paneCodexHelper(argv []string) bool {
	if len(argv) == 0 || paneCommandName(argv[0]) != "codex-code-mode-host" {
		return false
	}
	var endpoint string
	switch {
	case len(argv) == 1:
		return true
	case len(argv) == 2 && strings.HasPrefix(argv[1], "--listen="):
		endpoint = strings.TrimPrefix(argv[1], "--listen=")
	case len(argv) == 3 && argv[1] == "--listen":
		endpoint = argv[2]
	default:
		return false
	}
	return endpoint == "grpc+stdio://" || endpoint == "stdio://" || endpoint == "stdio"
}

func paneCommandName(arg string) string {
	return strings.ToLower(strings.TrimLeft(filepath.Base(arg), "-"))
}

func paneShellRunsCommand(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--rcfile", "--init-file", "-o", "+o", "-O", "+O":
			i++
			continue
		case "--":
			return i+1 < len(args)
		case "--command":
			return true
		}
		if !strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "+") ||
			(strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "c")) {
			return true
		}
	}
	return false
}

func paneMCPServer(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	// Package runners can replace argv[0] with a process title such as
	// "npm exec @modelcontextprotocol/server-filesystem".
	if len(argv) == 1 {
		argv = strings.Fields(argv[0])
		if len(argv) == 0 {
			return false
		}
	}
	server := func(arg string) bool {
		// Plugin entry points can launch a persistent server of their own.
		dir, file := filepath.Split(filepath.Clean(arg))
		if filepath.Base(dir) == "mcp" {
			stem, ext, _ := strings.Cut(file, ".")
			if (stem == "server" || stem == "launch") && ext != "" {
				return true
			}
		}
		name := strings.ReplaceAll(paneCommandName(arg), "_", "-")
		name, _, _ = strings.Cut(name, "@")
		switch ext := filepath.Ext(name); ext {
		case ".js", ".mjs", ".cjs", ".py", ".ts", ".exe":
			name = strings.TrimSuffix(name, ext)
		}
		return name == "mcp" || strings.HasPrefix(name, "mcp-") ||
			strings.HasSuffix(name, "-mcp-server") || strings.HasSuffix(name, "-mcp") ||
			strings.HasPrefix(arg, "@modelcontextprotocol/") || strings.Contains(arg, "/@modelcontextprotocol/")
	}
	if server(argv[0]) {
		return true
	}
	switch paneCommandName(argv[0]) {
	case "node", "nodejs", "bun", "deno", "python", "python3", "uv", "uvx", "npm", "npx", "pnpm", "yarn", "docker", "podman", "env":
		return slices.ContainsFunc(argv[1:], server)
	case "codex", "claude":
		return len(argv) > 1 && (argv[1] == "mcp-server" || (len(argv) > 2 && argv[1] == "mcp" && argv[2] == "serve"))
	}
	return false
}
