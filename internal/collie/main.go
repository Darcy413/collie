// Package collie is the hub, node and CLI behind the collie command.
package collie

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/lihuanyu0w0/collie/web"
)

// version is what `collie version` prints; the main package passes it in.
var version = "dev"

type mainAction int

const (
	mainActionServe mainAction = iota
	mainActionVersion
	mainActionNode
	mainActionBridge
	mainActionHerdrGuard
	mainActionCLI
	mainActionUnknown
)

func classifyMainArg(arg string) mainAction {
	switch arg {
	case "version", "--version", "-v":
		return mainActionVersion
	case "node":
		return mainActionNode
	case "_bridge":
		return mainActionBridge
	case "_herdr-guard":
		return mainActionHerdrGuard
	case "serve":
		return mainActionServe
	}
	if _, ok := cliCommands[arg]; ok {
		return mainActionCLI
	}
	if !strings.HasPrefix(arg, "-") {
		return mainActionUnknown
	}
	return mainActionServe
}

// Main runs the collie command with os.Args.
func Main(v string) {
	version = v
	if len(os.Args) > 1 {
		switch classifyMainArg(os.Args[1]) {
		case mainActionVersion:
			fmt.Println("collie", version)
			return
		case mainActionNode:
			runNode(os.Args[2:])
			return
		case mainActionBridge:
			runBridge(os.Args[2:])
			return
		case mainActionHerdrGuard:
			runHerdrGuard(os.Args[2:])
			return
		case mainActionCLI:
			runCLI(os.Args[1], os.Args[2:])
			return
		case mainActionUnknown:
			fmt.Fprintf(os.Stderr, "collie: unknown command %q\nrun `collie --help` for usage\n", os.Args[1])
			os.Exit(1)
		case mainActionServe:
			if os.Args[1] == "serve" {
				os.Args = append(os.Args[:1], os.Args[2:]...)
			}
		}
	}
	serve()
}

const serveUsageHeader = "usage: collie [serve] [flags]                 run the hub\n" +
	"       collie node --hub <addr> --code <c>    join this computer to a hub\n" +
	"       collie update [--check|--all|--force]  check or update collie (alias: upgrade)\n" +
	"       collie service sync-env [--service auto|hub|node|all] [--dry-run] [--no-restart]  sync terminal proxy env into the background service\n" +
	"       collie pair [--computer]               new pairing code\n" +
	"       collie peer ls|config|enable|disable|invite|pair|approve|reject|rename|note|addr|ping|send|revoke …  peer hub inbox\n" +
	"       collie plugin ls|info|add|start|stop|restart|enable|disable|logs|update|remove|doctor|validate …  local plugins\n" +
	"       collie approval consume --token <tok> --action <act> [--target <t>] [--payload-sha256 <64-hex>]  verify and consume an approval token\n" +
	"       collie memory export|import …          export or import router memory (.zip)\n" +
	"       collie prefs get|set …                read or update synced UI appearance & copy preferences\n" +
	"       collie pin [ls|--off|--topic|dismiss] …  pin/unpin messages or topics, or dismiss pending reminders\n" +
	"       collie dismiss [--all] [--thread ID] [<entry-id> ...]  dismiss pending reminders\n" +
	"       collie topic ls|close|reopen|mv|set …   list, close/reopen, merge, or reclassify topics\n" +
	"       collie quota [--machine M|--all] [--agent K] [--sync] [--json]  show subscription quota (read-only)\n" +
	"       collie engines [ls|models <kind>] [--json]  inspect installed engines and models (read-only)\n" +
	"       collie rename show|assistant|hub|machine|device …  view or update safe display names/aliases\n" +
	"       collie search [--scope all|chat|worker|topic|memory|file] [--limit 10] [--thread ID] [--json] <query>  search history\n" +
	"       collie reply|say|spawn|send|queue|report|subscribe|stop|show|list|search|pin|dismiss|quota|engines|rename|timer|hook|feishu|forge|peer|plugin|prefs|approval …\n\n"

func serve() {
	home, _ := os.UserHomeDir()
	dir := collieDir()
	addr := flag.String("addr", envOr("COLLIE_ADDR", ":7788"), "listen address")
	sock := flag.String("socket", envOr("HERDR_SOCKET_PATH", filepath.Join(home, ".config/herdr/herdr.sock")), "herdr API socket")
	token := flag.String("token", os.Getenv("COLLIE_TOKEN"), "access token (default: generated and stored in ~/.collie/token)")
	publicURL := flag.String("url", os.Getenv("COLLIE_URL"), "address phones and computers should use, e.g. http://10.0.0.5:7788 (default: detected LAN addresses)")
	name := flag.String("name", os.Getenv("COLLIE_NAME"), "how this hub computer is shown (default: hostname)")
	isolated := flag.Bool("isolated", envTruthy(os.Getenv(collieIsolatedEnv)), "run in isolated/ephemeral mode (bind auto-started herdr lifecycle to this hub and default socket inside COLLIE_HOME)")
	adopt := flag.Bool("adopt", envTruthy(os.Getenv(collieAdoptDBEnv)), "adopt an existing herd.db from a different COLLIE_HOME or HERDR_SOCKET_PATH")
	exitWithParent := flag.Bool("exit-with-parent", envTruthy(os.Getenv(collieExitWithParentEnv)), "shut down automatically when the parent process exits")
	parentPID := flag.Int("parent-pid", envInt(collieParentPIDEnv, 0), "shut down automatically when this parent PID exits")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, serveUsageHeader)
		flag.PrintDefaults()
	}
	flag.Parse()

	sockExplicit := strings.TrimSpace(os.Getenv("HERDR_SOCKET_PATH")) != ""
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "socket" {
			sockExplicit = true
		}
	})
	if *isolated && !sockExplicit {
		*sock = filepath.Join(dir, "herdr.sock")
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Fatal(err)
	}
	hubLock, err := acquireHubDirLock(dir, *addr)
	if err != nil {
		log.Fatal(err)
	}
	defer hubLock.Close()
	ensureDarwinDaemonWorkdir(home, dir, "com.collie.hub", *isolated)
	if *token == "" {
		*token = loadOrCreateToken(filepath.Join(dir, "token"), filepath.Join(home, ".config/collie/token"))
	} else {
		_ = writeFileAtomic(filepath.Join(dir, "token"), []byte(*token+"\n"), 0o600)
	}

	host, _ := os.Hostname()
	localName := resolveHubLocalName(*name, host)
	herdr := newHerdrWithOptions(*sock, localName, home, herdrOptions{CollieHome: dir, Isolated: *isolated})
	defer herdr.Close()
	srv := &Server{
		herdr:    herdr,
		token:    *token,
		home:     home,
		web:      web.FS,
		isolated: *isolated,
		adoptDB:  *adopt,
	}
	if *publicURL != "" {
		srv.publicURLs = strings.Split(*publicURL, ",")
	}
	sup, err := newSuper(srv, dir)
	if err != nil {
		log.Fatalf("open %s: %v", dir, err)
	}
	srv.sup = sup
	srv.auths = newAuth(sup.db, *token)
	if srv.auths.loadErr != nil {
		log.Fatalf("load auth devices: %v", srv.auths.loadErr)
	}
	srv.herdr.onChange = sup.markChanged
	if !sup.WorkerRecoveryBlocked() {
		loadAgentNames(sup.db, srv.herdr)
		loadAgentRuns(sup.db, srv.herdr)
		srv.seen.attachDB(sup.db)
	}
	loadMachineAliases(sup.db, srv.herdr)

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	tcp := ln.Addr().(*net.TCPAddr)
	srv.port = tcp.Port
	srv.listenIP = tcp.IP
	srv.localAddr = localDialAddr(tcp, hasIPv4Loopback)
	hubLock.updateAddr(srv.localAddr)
	// The CLI (used by router and worker sessions) finds the server here.
	_ = writeFileAtomic(filepath.Join(dir, "addr"), []byte(srv.localAddr+"\n"), 0o600)
	printBanner(srv, tcp, *token)

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(sigCtx)
	defer cancel()
	watchPID := *parentPID
	if watchPID <= 0 && *exitWithParent {
		if ppid := os.Getppid(); ppid > 1 {
			watchPID = ppid
		}
	}
	if watchPID > 1 {
		go watchParentPID(ctx, watchPID, cancel)
	}
	go sup.Run(ctx)
	go srv.watchEndings(ctx)

	hs := &http.Server{Handler: srv.Routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.auths.save()
		sc, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		hs.Shutdown(sc)
	}()
	if err := hs.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	sup.flush()
	os.Remove(filepath.Join(dir, "addr"))
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// resolveHubLocalName picks the hub's default display name: an explicit -name
// flag or COLLIE_NAME environment value takes precedence over os.Hostname().
func resolveHubLocalName(customName, hostname string) string {
	if n := strings.TrimSpace(customName); n != "" {
		return n
	}
	return strings.TrimSuffix(strings.TrimSpace(hostname), ".local")
}

func loadOrCreateToken(path, legacy string) string {
	for _, p := range []string{path, legacy} {
		if b, err := os.ReadFile(p); err == nil {
			if t := strings.TrimSpace(string(b)); t != "" {
				if p != path {
					os.WriteFile(path, []byte(t+"\n"), 0o600)
				}
				return t
			}
		}
	}
	buf := make([]byte, 16)
	rand.Read(buf)
	t := hex.EncodeToString(buf)
	if err := os.WriteFile(path, []byte(t+"\n"), 0o600); err != nil {
		log.Printf("warning: could not persist token: %v", err)
	}
	return t
}

func bannerAddresses(s *Server, a *net.TCPAddr) []string {
	if a == nil {
		return nil
	}
	if a.IP == nil || a.IP.IsUnspecified() {
		return s.addresses(nil)
	}
	return []string{"http://" + formatTCPHostPort(a)}
}

func printBanner(s *Server, a *net.TCPAddr, token string) {
	fmt.Println()
	fmt.Println("  collie · herding your agents")
	fmt.Println()
	addrs := bannerAddresses(s, a)
	for _, h := range addrs {
		fmt.Printf("  %s/?t=%s\n", h, token)
	}
	if a != nil && a.IP != nil && a.IP.IsLoopback() {
		fmt.Println("\n  只监听本机。要让手机和其他电脑连进来，用 -addr :7788")
		fmt.Println()
		return
	}
	if len(addrs) == 0 {
		fmt.Println()
		return
	}
	code, _ := s.auths.newCode("browser")
	u := pairURL(addrs[0], code)
	fmt.Println("\n  手机扫码连接（10 分钟内有效；之后用 `collie pair` 再生成）：")
	fmt.Println()
	printQR(os.Stdout, u)
	fmt.Printf("\n  %s\n\n", u)
}
