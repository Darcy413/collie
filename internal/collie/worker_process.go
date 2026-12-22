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
	bridgeProviders := map[int]string{}
	for _, proc := range info.ForegroundProcesses {
		if provider, ok := collieBridgeProvider(processArgv(proc)); ok {
			bridgeProviders[proc.PID] = provider
			addLauncher(proc.PID)
		}
		if isAgent(proc) {
			agents[proc.PID] = true
			addLauncher(proc.PID)
		}
	}
	for _, proc := range descendants {
		if provider, ok := collieBridgeProvider(args[proc.PID]); ok {
			bridgeProviders[proc.PID] = provider
			addLauncher(proc.PID)
		}
	}

	// listDescendantProcs visits parents before their children. The launcher
	// chain and idle shells can contain jobs, so keep examining their children.
	acpServers := map[int]string{}
	codexHelpers := map[int]bool{}
	ignored := map[int]bool{}
	for _, proc := range descendants {
		argv := args[proc.PID]
		if launchers[proc.PID] {
			if provider, ok := bridgeProviders[proc.PPID]; ok {
				acpServers[proc.PID] = provider
			} else if provider, ok := acpServers[proc.PPID]; ok && paneACPServerChild(argv, provider, args[proc.PPID]) {
				acpServers[proc.PID] = provider
			}
			continue
		}
		if len(argv) == 0 {
			continue
		}
		if provider, ok := bridgeProviders[proc.PPID]; ok {
			// Direct child hosted by `collie _bridge <provider>` is the
			// persistent ACP/RPC server; treat it as a launcher so only real
			// background tool processes spawned beneath it count as work.
			launchers[proc.PID] = true
			acpServers[proc.PID] = provider
			continue
		}
		if provider, ok := acpServers[proc.PPID]; ok && paneACPServerChild(argv, provider, args[proc.PPID]) {
			launchers[proc.PID] = true
			acpServers[proc.PID] = provider
			continue
		}
		if launchers[proc.PPID] && paneAgentServiceHost(argv) {
			// Persistent auxiliary host (e.g. file_utils_host / --type=service)
			// stays alive across idle turns, while any tool child beneath it is
			// still inspected as real work.
			launchers[proc.PID] = true
			continue
		}
		if ignored[proc.PPID] || panePersistentHelper(argv) {
			ignored[proc.PID] = true
			continue
		}
		// The foreground group leader can be a shell or an npm wrapper.
		if detectKind == "codex" &&
			((launchers[proc.PPID] && (agents[proc.PPID] || isAgent(PaneProcess{Argv: args[proc.PPID]}))) || codexHelpers[proc.PPID]) &&
			paneCodexHelper(argv) {
			codexHelpers[proc.PID] = true
			continue
		}
		if shellNamesSet[paneCommandName(argv[0])] && (hasChild[proc.PID] || !paneShellRunsCommand(argv[1:])) {
			continue
		}
		return true
	}
	return false
}

// collieBridgeProvider reports whether argv invokes `collie _bridge <provider>`
// and returns the normalized provider name.
func collieBridgeProvider(argv []string) (string, bool) {
	norm := normalizePaneArgv(argv)
	if len(norm) < 3 {
		return "", false
	}
	cmd := strings.TrimSuffix(paneCommandName(norm[0]), ".exe")
	if cmd != "collie" || norm[1] != "_bridge" {
		return "", false
	}
	provider := strings.ToLower(strings.TrimSpace(norm[2]))
	if provider == "" || strings.HasPrefix(provider, "-") {
		return "", false
	}
	return provider, true
}

// paneACPServerChild reports whether argv launched beneath a bridge's direct
// wrapper process is itself the wrapped ACP/RPC server binary (e.g. a shell or
// node wrapper exec/spawning `cursor-agent ... acp`, `doubao acp serve`,
// `omp ... acp`, `pi --mode rpc`, or a custom `--acp` plugin server).
func paneACPServerChild(argv []string, provider string, parentArgv []string) bool {
	norm := normalizePaneArgv(argv)
	if len(norm) == 0 {
		return false
	}
	cmd := paneCommandName(norm[0])
	if isNonServerUtility(cmd) {
		return false
	}
	for i := 1; i < len(norm); i++ {
		arg := strings.ToLower(norm[i])
		if arg == "acp" || arg == "--acp" || arg == "--mode=rpc" ||
			(arg == "--mode" && i+1 < len(norm) && strings.EqualFold(norm[i+1], "rpc")) {
			return true
		}
	}
	if provider != "" {
		parentNorm := normalizePaneArgv(parentArgv)
		parentCmd := ""
		if len(parentNorm) > 0 {
			parentCmd = paneCommandName(parentNorm[0])
		}
		if shellNamesSet[parentCmd] || isScriptRuntime(parentCmd) {
			want := normalizedToolToken(provider)
			got := normalizedToolToken(norm[0])
			if got == want || got == want+"-agent" || got == want+"-cli" {
				return true
			}
		}
	}
	return false
}

// Codex keeps its stdio Code Mode Host and app-server daemon alive between
// turns. Their children can still run jobs, so skip only the helper processes.
func paneCodexHelper(argv []string) bool {
	norm := normalizePaneArgv(argv)
	if len(norm) == 0 {
		return false
	}
	if paneCommandName(norm[0]) == "codex-code-mode-host" {
		var endpoint string
		switch {
		case len(norm) == 1:
			return true
		case len(norm) == 2 && strings.HasPrefix(norm[1], "--listen="):
			endpoint = strings.TrimPrefix(norm[1], "--listen=")
		case len(norm) == 3 && norm[1] == "--listen":
			endpoint = norm[2]
		default:
			return false
		}
		return endpoint == "grpc+stdio://" || endpoint == "stdio://" || endpoint == "stdio"
	}
	if len(norm) >= 2 && matchesNativeAgentProcess("codex", PaneProcess{Argv: norm}) {
		subIdx := 1
		if first := paneCommandName(norm[0]); first == "node" || first == "nodejs" || first == "bun" || isVersionedCommand(first, "node") {
			script := nodeScriptArg(norm[1:])
			for i := 1; i < len(norm); i++ {
				if norm[i] == script {
					subIdx = i + 1
					break
				}
			}
		}
		if subIdx < len(norm) && strings.EqualFold(norm[subIdx], "app-server") {
			return true
		}
	}
	return false
}

func paneCommandName(arg string) string {
	return strings.ToLower(strings.TrimLeft(filepath.Base(arg), "-"))
}

func isVersionedCommand(cmd, prefix string) bool {
	if !strings.HasPrefix(cmd, prefix) || len(cmd) <= len(prefix) {
		return false
	}
	for _, r := range cmd[len(prefix):] {
		if (r < '0' || r > '9') && r != '.' {
			return false
		}
	}
	return true
}

func unwrapEnvArgv(argv []string) []string {
	for len(argv) > 0 && paneCommandName(argv[0]) == "env" {
		args := argv[1:]
		var next []string
		didSplit := false
		for i := 0; i < len(args); i++ {
			arg := args[i]
			switch {
			case arg == "--":
				next = args[i+1:]
			case arg == "-u" || arg == "--unset" || arg == "-C" || arg == "--chdir":
				i++
				continue
			case (arg == "-S" || arg == "--split-string") && !didSplit:
				if i+1 >= len(args) {
					return nil
				}
				didSplit = true
				args = append(strings.Fields(args[i+1]), args[i+2:]...)
				i = -1
				continue
			case strings.HasPrefix(arg, "-") || strings.Contains(arg, "="):
				continue
			default:
				next = args[i:]
			}
			break
		}
		argv = next
	}
	return argv
}

func normalizePaneArgv(argv []string) []string {
	if len(argv) == 1 {
		// Package runners and CLIs can replace argv[0] with a single title string
		// such as "npm exec @modelcontextprotocol/server-filesystem".
		argv = strings.Fields(argv[0])
	}
	return unwrapEnvArgv(argv)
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

func isNonServerUtility(cmd string) bool {
	switch cmd {
	case "cat", "grep", "egrep", "fgrep", "rg", "find", "ls", "rm", "cp", "mv", "echo", "git":
		return true
	}
	return shellNamesSet[cmd]
}

func isScriptRuntime(cmd string) bool {
	switch cmd {
	case "node", "nodejs", "bun", "bunx", "deno", "python", "python3",
		"uv", "uvx", "pipx", "npm", "npx", "pnpm", "pnpx", "yarn",
		"tsx", "ts-node", "docker", "podman":
		return true
	}
	return isVersionedCommand(cmd, "python") || isVersionedCommand(cmd, "node")
}

func normalizedToolToken(arg string) string {
	name := strings.ReplaceAll(paneCommandName(arg), "_", "-")
	name, _, _ = strings.Cut(name, "@")
	switch ext := filepath.Ext(name); ext {
	case ".js", ".mjs", ".cjs", ".py", ".ts", ".exe":
		name = strings.TrimSuffix(name, ext)
	}
	return name
}

func packageNameFromPath(cleanSlashPath string) string {
	for _, root := range []string{"/node_modules/", "/site-packages/"} {
		if idx := strings.LastIndex(cleanSlashPath, root); idx >= 0 {
			parts := strings.Split(cleanSlashPath[idx+len(root):], "/")
			if len(parts) >= 2 && strings.HasPrefix(parts[0], "@") {
				return parts[1]
			}
			if len(parts) >= 1 {
				return parts[0]
			}
		}
	}
	return ""
}

func isMCPName(name string) bool {
	return name == "mcp" || strings.HasPrefix(name, "mcp-") ||
		strings.HasSuffix(name, "-mcp-server") || strings.HasSuffix(name, "-mcp") ||
		strings.HasSuffix(name, "-mcp-helper")
}

func matchesServerSubcommand(args []string, verb string, follow ...string) bool {
	if len(args) == 0 || strings.ToLower(args[0]) != verb {
		return false
	}
	return len(args) == 1 || strings.HasPrefix(args[1], "-") || slices.Contains(follow, strings.ToLower(args[1]))
}

func paneMCPServer(argv []string) bool {
	return paneMCPServerArgv(normalizePaneArgv(argv))
}

func paneMCPServerArgv(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	cmd := paneCommandName(argv[0])
	if cmd == "codex-code-mode-host" {
		return false
	}
	server := func(arg string) bool {
		// Plugin entry points can launch a persistent server of their own.
		clean := filepath.Clean(arg)
		dir, file := filepath.Split(clean)
		if filepath.Base(dir) == "mcp" {
			stem, ext, _ := strings.Cut(file, ".")
			if (stem == "server" || stem == "launch") && ext != "" {
				return true
			}
		}
		slash := filepath.ToSlash(clean)
		if strings.HasPrefix(arg, "@modelcontextprotocol/") || strings.Contains(slash, "/@modelcontextprotocol/") {
			return true
		}
		if pkg := packageNameFromPath(slash); pkg != "" && isMCPName(normalizedToolToken(pkg)) {
			return true
		}
		return isMCPName(normalizedToolToken(arg))
	}
	if server(argv[0]) || (isScriptRuntime(cmd) && slices.ContainsFunc(argv[1:], server)) {
		return true
	}
	if isNonServerUtility(cmd) || len(argv) < 2 {
		return false
	}
	switch strings.ToLower(argv[1]) {
	case "mcp-server", "mcp_server", "serve-mcp", "start-mcp-server", "run-mcp-server":
		return true
	}
	if matchesServerSubcommand(argv[1:], "mcp", "serve", "start", "run", "stdio", "server", "gateway") {
		return true
	}
	return slices.Contains(argv[1:], "--mcp") || slices.Contains(argv[1:], "--mcp-server")
}

func isLSPName(arg string) bool {
	name := normalizedToolToken(arg)
	switch name {
	case "gopls", "rust-analyzer", "clangd", "jdtls", "zls", "vtsls", "solargraph",
		"intelephense", "pylsp", "omnisharp", "marksman", "tinymist", "csharp-ls",
		"terraform-ls", "haskell-language-server-wrapper":
		return true
	}
	return strings.HasSuffix(name, "-language-server") || strings.HasSuffix(name, "-languageserver") ||
		strings.HasSuffix(name, "-langserver") || strings.HasSuffix(name, "-lsp") || strings.HasPrefix(name, "lsp-")
}

func isFileUtilsHostArg(arg string) bool {
	return normalizedToolToken(arg) == "file-utils-host"
}

// paneAgentServiceHost reports whether argv starts a persistent agent auxiliary
// host process (such as file_utils_host or an internal --type=service helper)
// that stays alive across idle turns. Callers add matched processes to the
// launcher chain rather than ignoring their subtree so real user commands
// spawned underneath are still detected as active work.
func paneAgentServiceHost(argv []string) bool {
	norm := normalizePaneArgv(argv)
	if len(norm) == 0 {
		return false
	}
	cmd := paneCommandName(norm[0])
	if isNonServerUtility(cmd) {
		return false
	}
	if isFileUtilsHostArg(norm[0]) || (isScriptRuntime(cmd) && slices.ContainsFunc(norm[1:], isFileUtilsHostArg)) {
		return true
	}
	for i := 1; i < len(norm); i++ {
		if norm[i] == "--type=service" ||
			(norm[i] == "--type" && i+1 < len(norm) && norm[i+1] == "service") {
			return true
		}
	}
	return false
}

// panePersistentHelper reports whether argv starts a persistent agent or shell
// infrastructure subtree (MCP server, LSP server, stdio protocol server, or
// shell prompt daemon) that stays alive across idle turns.
func panePersistentHelper(argv []string) bool {
	norm := normalizePaneArgv(argv)
	if len(norm) == 0 {
		return false
	}
	cmd := paneCommandName(norm[0])
	if cmd == "codex-code-mode-host" {
		return false
	}
	if cmd == "gitstatusd" || strings.HasPrefix(cmd, "gitstatusd-") || paneMCPServerArgv(norm) {
		return true
	}
	if isLSPName(norm[0]) || ((isScriptRuntime(cmd) || cmd == "java") && slices.ContainsFunc(norm[1:], isLSPName)) {
		return true
	}
	if isNonServerUtility(cmd) || len(norm) < 2 {
		return false
	}
	sub := strings.ToLower(norm[1])
	if sub == "lsp-proxy" || ((cmd == "ruff" || cmd == "ty") && sub == "server") ||
		matchesServerSubcommand(norm[1:], "lsp", "stdio", "serve", "start", "run") {
		return true
	}
	for i := 1; i < len(norm); i++ {
		if norm[i] == "--stdio" || norm[i] == "--transport=stdio" ||
			(norm[i] == "--transport" && i+1 < len(norm) && norm[i+1] == "stdio") {
			return true
		}
	}
	return false
}
