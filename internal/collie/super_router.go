package collie

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ---------------------------------------------------------------- router

func (sp *Super) routerDir() string { return filepath.Join(sp.dir, "router") }

func (sp *Super) ensureRouter(ctx context.Context) {
	if sp.s == nil || sp.s.herdr == nil {
		return
	}
	sp.mu.Lock()
	if sp.routerLaunching || time.Since(sp.routerLaunchAt) < 45*time.Second {
		sp.mu.Unlock()
		return
	}
	sp.routerLaunching, sp.routerLaunchAt = true, time.Now()
	eff := sp.effectiveRouterSettingsLocked()
	kind := eff.RouterKind
	args := sp.routerArgsLocked()
	sp.setRouterRun([2]string{eff.RouterModel, effectiveEffort(kind, eff.RouterModel, eff.RouterEffort)})
	sp.setRouterLaunch(routerLaunchOf(eff))
	sp.changed()
	sp.mu.Unlock()

	go func() {
		defer func() { sp.mu.Lock(); sp.routerLaunching = false; sp.mu.Unlock() }()
		sp.closeStaleRouterWorkspaces(context.Background())
		sp.s.herdr.ForgetName(routerName)
		if err := sp.writeRouterFiles(); err != nil {
			log.Printf("router files: %v", err)
		}
		sp.routerReadsFresh()
		lctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		rkind := kinds[kind]
		if rkind == "" {
			rkind = kind
		}
		_, _, err := sp.s.startAgent(lctx, "", rkind, routerName, sp.routerDir(), routerLabel, args)
		sp.mu.Lock()
		defer sp.mu.Unlock()
		var he *HerdrError
		if err != nil && !(errors.As(err, &he) && he.Code == "agent_not_ready") {
			if isHerdrUnavailableErr(err) {
				// Transient herdr restart: retry soon instead of burning the full 45s cooldown.
				sp.routerLaunchAt = time.Now().Add(-40 * time.Second)
				sp.herdrWasDown = true
				log.Printf("router launch deferred while herdr unavailable: %v", err)
				return
			}
			msg := "Collie 启动失败：" + err.Error()
			if strings.Contains(err.Error(), "没装") {
				msg += "。装上它，或在 自动化 → 设置 → Collie 自己 里换一个 agent"
			}
			sp.routerErr = classifyRouterError(kind, msg, 0)
			sp.addEntryLocked("event", mainThread, msg, routerName, "error")
			return
		}
		sp.resetRouterTurnStateLocked()
		sp.routerErr = nil
		sp.routerFresh = true
		sp.routerWasAlive = true
		sp.addEntryLocked("event", mainThread, "Collie 已唤醒（"+kind+"）", routerName, "info")
	}()
}

// resetRouterTurnStateLocked clears ephemeral per-session turn and stale-working
// tracking whenever the router session is closed, rotated, or freshly launched.
func (sp *Super) resetRouterTurnStateLocked() {
	sp.routerAskedAt = time.Time{}
	sp.routerAskedChat = false
	sp.routerTurnTriggers = nil
	sp.routerNudged = false
	sp.routerRetries = 0
	sp.routerWorkingSince = time.Time{}
	sp.routerWorkingPane = ""
	sp.routerIdleScreen = screenMark{}
	sp.routerIdleCheckedAt = time.Time{}
	sp.routerStaleWorking = false
	sp.clearRouterActivityLocked()
	delete(sp.lastScreen, routerName)
}

func (sp *Super) closeRouterWorkspaces(ctx context.Context, paneID string) {
	if sp.s == nil || sp.s.herdr == nil {
		return
	}
	if paneID != "" {
		var p Pane
		if err := sp.s.herdr.Call(ctx, "pane.get", map[string]any{"pane_id": paneID}, &struct {
			Pane *Pane `json:"pane"`
		}{&p}); err == nil && p.WorkspaceID != "" {
			sp.s.herdr.Call(ctx, "workspace.close", map[string]any{"workspace_id": p.WorkspaceID}, nil)
		}
	}
	sp.closeWorkspaces(ctx, routerLabel)
	sp.s.herdr.ForgetName(routerName)
}

// closeStaleRouterWorkspaces removes router workspaces whose agent has exited,
// so a crashed router does not leave an orphan shell behind.
func (sp *Super) closeStaleRouterWorkspaces(ctx context.Context) {
	wss, err := sp.s.herdr.Workspaces(ctx)
	if err != nil {
		return
	}
	for _, ws := range wss {
		if _, m := split(ws.ID); ws.Label == routerLabel && m == "" {
			sp.s.herdr.Call(ctx, "workspace.close", map[string]any{"workspace_id": ws.ID}, nil)
		}
	}
}

func (sp *Super) RestartRouter(ctx context.Context) error {
	var routerPane string
	if live, ok := sp.liveAgents(ctx); ok {
		if a, ok := live[routerName]; ok {
			routerPane = a.Pane
		}
	}
	sp.closeRouterWorkspaces(ctx, routerPane)
	sp.mu.Lock()
	sp.resetRouterTurnStateLocked()
	sp.routerLaunchAt = time.Time{}
	sp.routerErr = nil
	sp.mu.Unlock()
	sp.ensureRouter(ctx)
	return nil
}

// followLocked is the soonest one-off timer Collie set itself ("in 30m",
// "at …"): a follow-up. Routines like a weekday check are not one.
func (sp *Super) followLocked() *followView {
	var f *followView
	for _, t := range sp.st.Timers {
		if t.Enabled && t.Owner != "you" && (strings.HasPrefix(t.Spec, "in ") || strings.HasPrefix(t.Spec, "at ")) && t.NextRun.After(time.Now()) {
			if f == nil || t.NextRun.Before(f.Next) {
				f = &followView{Next: t.NextRun, NextText: clip(firstLine(t.Text), 80)}
			}
		}
	}
	return f
}

// routerReadFile keeps a copy of the ROUTER.md the running Collie read.
const routerReadFile = ".router-read.md"

// routerDocChanged: ROUTER.md was just written (a new build, new settings).
// The running Collie read it when its session began; if it now says
// something else, have it read it again.
func (sp *Super) routerDocChanged(dir string, doc []byte) {
	read, err := os.ReadFile(filepath.Join(dir, routerReadFile))
	if err != nil || bytes.Equal(read, doc) {
		return // no session has read it yet, or nothing changed
	}
	os.WriteFile(filepath.Join(dir, routerReadFile), doc, 0o600)
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if t := sp.rereadTrig; t != nil && t.Status == "queued" {
		return // already asked
	}
	sp.rereadTrig = sp.ingestLocked("system", mainThread, "collie", "ROUTER.md changed (a new Collie build or new settings). Re-read it now and work by it from here on. Nothing to tell the human.", "", "", "")
}

// routerReadsFresh: a new session is starting and reads ROUTER.md as it is.
func (sp *Super) routerReadsFresh() {
	dir := sp.routerDir()
	if b, err := os.ReadFile(filepath.Join(dir, "ROUTER.md")); err == nil {
		os.WriteFile(filepath.Join(dir, routerReadFile), b, 0o600)
	}
	sp.mu.Lock()
	if t := sp.rereadTrig; t != nil && t.Status == "queued" {
		t.Status = "ignored" // it reads them anyway
	}
	sp.rereadTrig = nil
	sp.mu.Unlock()
}

func (sp *Super) writeRouterFiles() error {
	dir := sp.routerDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	sp.mu.Lock()
	st := sp.st.Settings
	sp.mu.Unlock()
	words := st.ReplyChars
	wkind := st.WorkerKind
	wcwd := sp.s.tilde(st.WorkerCwd)
	bin := sp.cliBin()
	permsMode := "bypass"
	if st.AskPermissions {
		permsMode = "ask-before-tool"
	}
	defaultsParts := []string{"kind " + wkind, "cwd " + wcwd}
	if m := strings.TrimSpace(st.WorkerMachine); m != "" {
		defaultsParts = append(defaultsParts, "machine "+m)
	}
	if m := strings.TrimSpace(st.WorkerModel); m != "" {
		defaultsParts = append(defaultsParts, "model "+m)
	}
	if e := strings.TrimSpace(st.WorkerEffort); e != "" {
		defaultsParts = append(defaultsParts, "effort "+e)
	}
	defaultsParts = append(defaultsParts, "permissions "+permsMode)
	wdefaults := strings.Join(defaultsParts, ", ")
	layout := "   " + strings.ReplaceAll(memoryLayout, "\n", "\n   ")
	doc := strings.NewReplacer(
		"{{LAYOUT}}", layout,
		"{{BIN}}", bin,
		"{{WORDS}}", fmt.Sprint(words),
		"{{WKIND}}", wkind,
		"{{WCWD}}", wcwd,
		"{{WDEFAULTS}}", wdefaults,
		"{{PERMS}}", permsMode,
		"{{BUDGET}}", fmt.Sprint(upFrontBudget>>10),
	).Replace(routerDoc)
	for _, name := range []string{"ROUTER.md", "CLAUDE.md", "AGENTS.md", "GEMINI.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(doc), 0o600); err != nil {
			return err
		}
	}
	sp.routerDocChanged(dir, []byte(doc))
	// Claude Code asks before every shell command; the router's whole job is
	// running the collie CLI and keeping memory/, so allow exactly that.
	perms, _ := json.MarshalIndent(map[string]any{"permissions": map[string]any{
		"allow": collieAllow(sp.bin, append(memoryRules(dir),
			// Read-only peeks at a worker's terminal.
			"Bash(herdr agent read:*)", "Bash(herdr agent list:*)", "Bash(herdr agent get:*)", "Bash(herdr pane read:*)")...),
	}}, "", "  ")
	os.MkdirAll(filepath.Join(dir, ".claude"), 0o700)
	if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), perms, 0o600); err != nil {
		return err
	}
	sp.ensureMemory()
	return nil
}

const agentFatalErrPattern = `\bapi error:\s*\d{3}\b|^[\W]*(?:⚠|■|⎿)?\s*api error\s*[:：]|please run /login|invalid api key|quota\s+(?:reached|exceeded|exhausted|limit)|exceeded\s+your(?:\s+\w+){0,2}\s+quota|\binsufficient[_\s-]+quota\b|usage\s+limit|spending\s+limit|billing\s+limit|(?:daily|weekly|monthly|5[\s-]*hour)\s+limit|limit\s+reached|hit\s+your(?:\s+\w+){0,2}\s+limit|reached\s+your(?:\s+\w+){0,2}\s+limit|rate.?limit(ed)?\b|overloaded|unauthori[sz]ed|credit\s+balance|insufficient\s+(?:balance|credits?)|out\s+of\s+credits?|unexpected status \d{3}|额度已?(?:用完|耗尽|满|不足|达到上限)|配额(?:不足|已?用完|已?耗尽|已?满)|余额不足`

// agentFatalErrRe matches explicit API, auth, quota, and HTTP status failures
// from an agent CLI regardless of line prefix.
var agentFatalErrRe = regexp.MustCompile(`(?i)(` + agentFatalErrPattern + `)`)

// agentErrRe matches what an agent CLI prints when it can't run (the API
// refused, the login expired, the quota ran out), not Collie's own words about
// a task: "the backup failed twice" and "its error output" are work, not errors.
var agentErrRe = regexp.MustCompile(`(?i)(` + agentFatalErrPattern + `|^[\W]*(⚠|■|error\b|error:))`)

// agentWarnRe matches non-fatal CLI warnings (such as "⚠ Warning" and
// model-fallback notices) so a silent router turn does not mistake a soft
// warning for a fatal API error.
var agentWarnRe = regexp.MustCompile(`(?i)^[\W]*⚠(?:[\s:：\-—–·•|│\[\(【（]*(?:warn(?:ing)?\b|警告)|.*(?:is no longer available\.?\s+using\b|falling back to\b))`)

// isAgentErrLine reports whether a single terminal line looks like a fatal
// agent/API error rather than normal output, tool JSON stdout, or a non-fatal
// CLI warning.
func isAgentErrLine(line string) bool {
	l := strings.TrimSpace(line)
	if l == "" {
		return false
	}
	if looksLikeToolJSONLine(stripToolOutputPrefix(l)) {
		return false
	}
	if agentFatalErrRe.MatchString(l) {
		return true
	}
	if agentWarnRe.MatchString(l) {
		return false
	}
	return agentErrRe.MatchString(l)
}

func isWarnContinuation(s string) bool {
	for _, p := range []string{"└", "├", "│", "⎿", "╰", "┃"} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// routerScreenError scans the router's recent screen output after our last
// prompt and returns the first fatal agent/API error block, skipping non-fatal
// CLI warnings and their tree-indented continuation lines.
func routerScreenError(screen string) string {
	lines := strings.Split(screen, "\n")
	// Only look at what the agent printed after our prompt, never at the event text itself.
	start := 0
	for i, l := range lines {
		if strings.Contains(l, "collie reply") || strings.Contains(l, " reply`") || strings.Contains(l, "only when the human needs a response") || strings.Contains(l, "yourself.") || strings.Contains(l, routerRetryMark) || strings.HasPrefix(strings.TrimSpace(l), "> [collie]") {
			start = i + 1
		}
	}
	for i := start; i < len(lines); i++ {
		l := strings.TrimSpace(lines[i])
		if l == "" {
			continue
		}
		if agentWarnRe.MatchString(l) && !agentFatalErrRe.MatchString(l) {
			for i+1 < len(lines) {
				next := strings.TrimSpace(lines[i+1])
				if !isWarnContinuation(next) || agentFatalErrRe.MatchString(next) {
					break
				}
				i++
			}
			continue
		}
		if !isAgentErrLine(l) {
			continue
		}
		// Messages wrap in the terminal: keep following lines of the same block.
		msg := l
		for j := i + 1; j < len(lines) && j <= i+3; j++ {
			next := strings.TrimSpace(lines[j])
			if next == "" || strings.HasPrefix(next, "─") || strings.HasPrefix(next, "✻") || strings.HasPrefix(next, "Error ID") {
				break
			}
			msg += " " + next
		}
		if r := []rune(msg); len(r) > 240 {
			msg = string(r[:240]) + "…"
		}
		return msg
	}
	return ""
}

// routerSettled runs once after the router finishes a turn that we prompted.
// If it went quiet without a `collie reply` and its screen shows an error
// (bad credentials, region block, quota…), surface that in the chat instead of
// leaving the human staring at silence.
func (sp *Super) routerSettled(ctx context.Context, pane string) {
	sp.mu.Lock()
	asked := sp.routerAskedAt
	if asked.IsZero() || time.Since(asked) < 4*time.Second {
		sp.mu.Unlock()
		return
	}
	sp.routerAskedAt = time.Time{}
	sp.routerAskedChat = false
	sp.clearRouterActivityLocked()
	for i := len(sp.st.Entries) - 1; i >= 0; i-- {
		e := sp.st.Entries[i]
		if e.At.Before(asked) {
			break
		}
		if e.Role == "collie" && len(e.SwitchOptions) == 0 {
			sp.routerRetries = 0
			sp.routerErr = nil // a real reply means the router recovered
			sp.clearBlockedTriggersLocked()
			sp.mu.Unlock()
			return
		}
	}
	sp.mu.Unlock()

	rr, err := sp.s.herdr.Read(ctx, pane, "recent", "text", 60)
	if err != nil {
		return
	}
	if msg := routerScreenError(rr.Text); msg != "" {
		// Deterministic quota / usage-limit / credit exhaustion never recovers
		// from short backoff retries: skip all 3 retries immediately and either
		// auto-switch to the configured fallback or present one-click switch
		// options synced across Web UI and Feishu.
		if exhausted, reset := classifyRouterQuotaError(msg); exhausted {
			sp.handleRouterQuotaExhausted(ctx, pane, msg, reset)
			return
		}
		sp.mu.Lock()
		// Transient network / 5xx / overload / short rate-limit jitter: try
		// again before calling it an error.
		if n := sp.routerRetries; n < len(routerRetryWait) {
			sp.routerRetries++
			wait := routerRetryWait[n]
			sp.addEntryLocked("event", mainThread, fmt.Sprintf("Collie 遇到 API 错误（%s），%s后自动重试", clip(msg, 80), waitText(wait)), "", "info")
			sp.mu.Unlock()
			go sp.retryRouter(wait, msg)
			return
		}
		sp.routerRetries = 0
		text := "Collie 出错了：" + msg + "（自动重试了 " + fmt.Sprint(len(routerRetryWait)) + " 次都没好；可以在终端里让它继续，或在 自动化 → 设置 里给 Collie 换一个 agent）"
		for i := len(sp.st.Entries) - 1; i >= 0 && i >= len(sp.st.Entries)-6; i-- {
			if e := sp.st.Entries[i]; e.Text == text && time.Since(e.At) < 10*time.Minute {
				sp.mu.Unlock()
				return // same failure again; one notice is enough
			}
		}
		sp.addEntryLocked("event", mainThread, text, routerName, "error")
		sp.routerErr = classifyRouterError(sp.effectiveRouterSettingsLocked().RouterKind, text, len(routerRetryWait))
		sp.mu.Unlock()
		return
	}
	sp.mu.Lock()
	sp.routerRetries = 0 // a quiet turn, no error: it is working again
	sp.routerErr = nil
	sp.clearBlockedTriggersLocked()
	sp.mu.Unlock()
}

// routerRetryWait: how long to wait before each retry of a turn that ended
// on an API error.
var routerRetryWait = []time.Duration{20 * time.Second, time.Minute, 3 * time.Minute}

// routerRetryMark starts the retry prompt; the error scan reads from there.
const routerRetryMark = "[collie] Your last turn stopped"

func waitText(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	}
	return fmt.Sprintf("%d 分钟", int(d.Minutes()))
}

// retryRouter nudges Collie to carry on after an API error, unless something
// else has got it going meanwhile (your next message, a worker's event).
func (sp *Super) retryRouter(wait time.Duration, msg string) {
	time.Sleep(wait)
	sp.mu.Lock()
	busy := !sp.routerAskedAt.IsZero() || sp.routerLaunching
	sp.mu.Unlock()
	if busy {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := sp.s.herdr.Prompt(ctx, routerName, routerRetryMark+" on an error from your model's API ("+msg+"). It may have passed: carry on with what you were doing; the events you had are still yours to handle."); err != nil {
		log.Printf("router retry: %v", err)
		return
	}
	sp.mu.Lock()
	if sp.routerAskedAt.IsZero() {
		sp.routerAskedAt = time.Now() // so this turn is checked like any other
	}
	sp.mu.Unlock()
}

// collieAllow is the Claude Code permission rule set for calling the collie
// CLI, by its absolute path and by name.
func collieAllow(bin string, extra ...string) []string {
	rules := []string{"Bash(collie:*)", "Bash(collie *)", "Read(~/.collie/uploads/**)"}
	// Claude matches the resolved path too; home is often a symlink.
	if up, err := filepath.EvalSymlinks(filepath.Join(collieDir(), "uploads")); err == nil {
		rules = append(rules, "Read(/"+up+"/**)")
	}
	if bin != "" && bin != "collie" {
		rules = append(rules, "Bash("+bin+":*)", "Bash("+bin+" *)")
	}
	return append(rules, extra...)
}

// routerArgsLocked: the extra launch flags plus the chosen model and effort.
func (sp *Super) routerArgsLocked() []string {
	st := sp.effectiveRouterSettingsLocked()
	if sp.s != nil {
		if p := sp.s.localStandalonePlugin(st.RouterKind); p != nil {
			args := append(append([]string{}, st.RouterArgs...), modelArgsForPlugin(p, st.RouterModel, st.RouterEffort)...)
			return withBypassPlugin(args, p, st.AskPermissions)
		}
	}
	args := append(append([]string{}, st.RouterArgs...), modelArgs(st.RouterKind, st.RouterModel, st.RouterEffort)...)
	return withBypass(args, st.RouterKind, st.AskPermissions)
}

// The model and effort the router was launched with, kept across hub restarts.
func (sp *Super) setRouterRun(run [2]string) {
	sp.routerRun = &run
	if sp.db != nil {
		b, _ := json.Marshal(run)
		sp.db.Exec(`INSERT INTO kv(k,v) VALUES('router_run',?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, string(b))
	}
}

func (sp *Super) routerRunLocked() *[2]string {
	if sp.routerRun == nil && sp.db != nil {
		var raw string
		var run [2]string
		if sp.db.QueryRow(`SELECT v FROM kv WHERE k='router_run'`).Scan(&raw) == nil && json.Unmarshal([]byte(raw), &run) == nil {
			sp.routerRun = &run
		}
	}
	return sp.routerRun
}

// routerLaunchConfig captures every setting that requires a fresh Collie router
// session to take effect.
type routerLaunchConfig struct {
	Kind           string   `json:"kind"`
	Model          string   `json:"model,omitempty"`
	Effort         string   `json:"effort,omitempty"`
	Args           []string `json:"args,omitempty"`
	AskPermissions bool     `json:"ask_permissions,omitempty"`
	OverrideCmd    string   `json:"override_cmd,omitempty"`
}

func routerLaunchOf(st Settings) routerLaunchConfig {
	k := kinds[st.RouterKind]
	if k == "" {
		k = st.RouterKind
	}
	args := make([]string, 0, len(st.RouterArgs))
	for _, a := range st.RouterArgs {
		if t := strings.TrimSpace(a); t != "" {
			args = append(args, t)
		}
	}
	ovCmd := ""
	if !isBridgeKind(k) {
		if ov, ok := st.EngineOverrides[k]; ok {
			ovCmd = strings.TrimSpace(ov.Command)
		}
	}
	return routerLaunchConfig{
		Kind:           k,
		Model:          strings.TrimSpace(st.RouterModel),
		Effort:         effectiveEffort(st.RouterKind, st.RouterModel, st.RouterEffort),
		Args:           args,
		AskPermissions: st.AskPermissions,
		OverrideCmd:    ovCmd,
	}
}

func routerLaunchEqual(a, b routerLaunchConfig) bool {
	if a.Kind != b.Kind || a.Model != b.Model || a.Effort != b.Effort || a.AskPermissions != b.AskPermissions || a.OverrideCmd != b.OverrideCmd {
		return false
	}
	return slices.Equal(a.Args, b.Args)
}

func (sp *Super) setRouterLaunch(cfg routerLaunchConfig) {
	cp := cfg
	sp.routerLaunch = &cp
	if sp.db != nil {
		b, _ := json.Marshal(cp)
		sp.db.Exec(`INSERT INTO kv(k,v) VALUES('router_launch',?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, string(b))
	}
}

func (sp *Super) routerLaunchLocked() *routerLaunchConfig {
	if sp.routerLaunch == nil && sp.db != nil {
		var raw string
		var cfg routerLaunchConfig
		if sp.db.QueryRow(`SELECT v FROM kv WHERE k='router_launch'`).Scan(&raw) == nil && json.Unmarshal([]byte(raw), &cfg) == nil && cfg.Kind != "" {
			sp.routerLaunch = &cfg
		}
	}
	return sp.routerLaunch
}

func (sp *Super) routerPendingLocked(liveKind string, st Settings) bool {
	want := routerLaunchOf(st)
	if launch := sp.routerLaunchLocked(); launch != nil {
		if !routerLaunchEqual(*launch, want) {
			return true
		}
	} else if run := sp.routerRunLocked(); run != nil {
		if *run != [2]string{want.Model, want.Effort} {
			return true
		}
	}
	liveNorm := kinds[liveKind]
	if liveNorm == "" {
		liveNorm = liveKind
	}
	return liveNorm != "" && want.Kind != "" && liveNorm != want.Kind
}

// ---------------------------------------------------------------- router micro-status (P1)

const (
	routerActivityDebounce = 2 * time.Second

	routerActivityMemory   = "memory"
	routerActivityProgress = "progress"
	routerActivityReading  = "reading"
	routerActivityDispatch = "dispatch"
	routerActivityReplying = "replying"
)

var (
	routerCollieCmdRe = regexp.MustCompile(`(?i)(?:^|[\s;&|("'` + "`" + `])(?:[^\s"'` + "`" + `;&|()]*/)?collie\s+([a-z0-9_-]+)(?:\s+([a-z0-9_-]+))?`)
	routerHerdrCmdRe  = regexp.MustCompile(`(?i)(?:^|[\s;&|("'` + "`" + `])(?:[^\s"'` + "`" + `;&|()]*/)?herdr\s+(agent|pane)\b`)
	routerMemoryRefRe = regexp.MustCompile(`(?i)(?:^|[\s"'=/~\\(])memory[/\\]|[/\\]memory(?:$|[\s"'/)])|(?:^|[\s"'=/~\\])memory\.md\b|(?:^|[\s"'=/~\\])instructions\.md\b`)
)

// normalizeRouterActivity enforces the strict semantic allowlist so raw paths,
// worker names, command flags, or jargon can never leave the hub.
func normalizeRouterActivity(act string) string {
	switch act {
	case routerActivityMemory,
		routerActivityProgress,
		routerActivityReading,
		routerActivityDispatch,
		routerActivityReplying:
		return act
	default:
		return ""
	}
}

func (sp *Super) routerActivityHoldDuration() time.Duration {
	if sp != nil && sp.routerActivityHold > 0 {
		return sp.routerActivityHold
	}
	return routerActivityDebounce
}

// clearRouterActivityLocked resets the ephemeral router micro-status immediately
// (no debounce) whenever the router settles, replies, or leaves an active chat turn.
func (sp *Super) clearRouterActivityLocked() bool {
	changed := sp.routerActivity != ""
	sp.routerActivity = ""
	sp.routerActivityChangedAt = time.Time{}
	if changed {
		sp.broadcastSSELocked()
	}
	return changed
}

// applyRouterActivityLocked updates sp.routerActivity with a 2s minimum-hold
// debounce so rapid tool bursts never flicker in the waiting indicator.
func (sp *Super) applyRouterActivityLocked(raw string, now time.Time) bool {
	next := normalizeRouterActivity(raw)
	if next == sp.routerActivity {
		return false
	}
	hold := sp.routerActivityHoldDuration()
	if sp.routerActivity == "" {
		if sp.routerActivityChangedAt.IsZero() || now.Sub(sp.routerActivityChangedAt) >= hold {
			sp.routerActivity = next
			sp.routerActivityChangedAt = now
			sp.broadcastSSELocked()
			return true
		}
		return false
	}
	if !sp.routerActivityChangedAt.IsZero() && now.Sub(sp.routerActivityChangedAt) < hold {
		return false
	}
	sp.routerActivity = next
	sp.routerActivityChangedAt = now
	sp.broadcastSSELocked()
	return true
}

func (sp *Super) routerHasRepliedLocked(asked time.Time) bool {
	if asked.IsZero() {
		return false
	}
	for i := len(sp.st.Entries) - 1; i >= 0 && !sp.st.Entries[i].At.Before(asked); i-- {
		ent := sp.st.Entries[i]
		if ent.Role == "collie" && len(ent.SwitchOptions) > 0 {
			continue
		}
		if r := ent.Role; r == "collie" || r == "user" {
			return r == "collie"
		}
	}
	return false
}

func (sp *Super) hasQueuedRouterChatLocked() bool {
	for _, t := range sp.st.Triggers {
		if t.Status == "queued" && t.Source == "chat" && (len(t.Targets) == 0 || slices.Contains(t.Targets, routerName)) {
			return true
		}
	}
	return false
}

// refreshRouterActivity samples the router's live transcript only during an
// active human chat turn and updates the ephemeral semantic micro-status.
func (sp *Super) refreshRouterActivity(ctx context.Context, live map[string]liveAgent, routerStale bool, now time.Time) {
	a, alive := live[routerName]
	sp.mu.Lock()
	activeChat := alive && a.Status == "working" && !routerStale &&
		sp.dream == nil && sp.handover == nil &&
		!sp.routerHasRepliedLocked(sp.routerAskedAt) &&
		(sp.routerAskedChat || sp.hasQueuedRouterChatLocked())
	if !activeChat {
		sp.clearRouterActivityLocked()
		sp.mu.Unlock()
		return
	}
	askedAt := sp.routerAskedAt
	dir := sp.routerDir()
	srv := sp.s
	sp.mu.Unlock()

	raw := ""
	if srv != nil {
		raw = sp.probeRouterTranscriptActivity(srv, a, dir, askedAt)
	}

	sp.mu.Lock()
	defer sp.mu.Unlock()
	stillActive := sp.dream == nil && sp.handover == nil &&
		!sp.routerHasRepliedLocked(sp.routerAskedAt) &&
		(sp.routerAskedChat || sp.hasQueuedRouterChatLocked())
	if !stillActive {
		sp.clearRouterActivityLocked()
		return
	}
	sp.applyRouterActivityLocked(raw, now)
}

func (sp *Super) probeRouterTranscriptActivity(srv *Server, a liveAgent, routerDir string, askedAt time.Time) string {
	kind := normalizeRouterLiveKind(a.Kind)
	sess := a.Session
	path, format := srv.findTranscript(kind, "id", sess, a.Pane, routerDir)
	if path == "" && sess != "" {
		path, format = srv.findTranscript(kind, "", "", a.Pane, routerDir)
	}
	if path == "" {
		return ""
	}
	sp.transcriptsMu.Lock()
	defer sp.transcriptsMu.Unlock()
	if sp.transcripts == nil {
		sp.transcripts = map[string]*transcript{}
	}
	ck := "router-act|" + path + "|" + format
	tr := sp.transcripts[ck]
	if tr == nil {
		tr = newTranscript(path, format)
		tr.openTail()
		for k := range sp.transcripts {
			if strings.HasPrefix(k, "router-act|") && k != ck {
				delete(sp.transcripts, k)
			}
		}
		sp.transcripts[ck] = tr
	} else {
		tr.update()
	}
	return classifyRouterActivity(tr.view(), askedAt)
}

// classifyRouterActivity inspects the current turn's transcript messages and
// maps the router's latest tool/output into one of the five semantic codes
// (or "" for the default thinking state).
func classifyRouterActivity(msgs []*Message, since time.Time) string {
	if len(msgs) == 0 {
		return ""
	}
	var minStartMs int64
	if !since.IsZero() {
		minStartMs = since.Add(-5 * time.Second).UnixMilli()
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		if m == nil {
			continue
		}
		if m.Kind == "user" || m.Kind == "compaction" {
			break
		}
		if minStartMs > 0 && m.StartedAt > 0 && m.StartedAt < minStartMs {
			break
		}
		switch m.Kind {
		case "tool":
			if isPlanToolName(m.Name) {
				continue
			}
			return classifyRouterToolActivity(m)
		case "assistant":
			if m.Phase == "interim" {
				continue
			}
			if strings.TrimSpace(m.Text) != "" {
				return routerActivityReplying
			}
		case "thought":
			return ""
		}
	}
	return ""
}

func classifyRouterToolActivity(m *Message) string {
	if m == nil {
		return ""
	}
	name := strings.ToLower(strings.TrimSpace(m.Name))
	cat := strings.ToLower(strings.TrimSpace(m.Category))
	if cat == "" {
		cat = toolCategory(m.Name, m.Subagent)
	}
	blob := strings.TrimSpace(m.Input + "\n" + m.Summary + "\n" + m.Detail)

	if matches := routerCollieCmdRe.FindAllStringSubmatch(blob, -1); len(matches) > 0 {
		best := ""
		for _, sub := range matches {
			cmd := strings.ToLower(sub[1])
			arg := ""
			if len(sub) > 2 {
				arg = strings.ToLower(sub[2])
			}
			switch cmd {
			case "reply":
				return routerActivityReplying
			case "feishu":
				if arg == "reply" {
					return routerActivityReplying
				}
				if best == "" {
					best = routerActivityProgress
				}
			case "forge":
				if arg == "comment" {
					return routerActivityReplying
				}
				if best == "" {
					best = routerActivityProgress
				}
			case "spawn", "send", "stop", "answer", "subscribe":
				best = routerActivityDispatch
			case "memory":
				if best == "" {
					best = routerActivityMemory
				}
			case "list", "show", "timer", "peer", "plugin", "hook", "status":
				if best == "" {
					best = routerActivityProgress
				}
			}
		}
		if best != "" {
			return best
		}
	}
	if routerHerdrCmdRe.MatchString(blob) {
		return routerActivityProgress
	}
	if cat == "subagent" || name == "manage_task" || name == "manage_subagents" {
		if name == "manage_task" || name == "manage_subagents" {
			return routerActivityProgress
		}
		return routerActivityDispatch
	}
	if routerMemoryRefRe.MatchString(blob) {
		return routerActivityMemory
	}
	switch cat {
	case "read", "search", "web", "command":
		return routerActivityReading
	}
	return ""
}
