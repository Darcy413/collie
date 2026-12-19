package collie

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"time"
)

// An agent that has stopped may still have work going: Antigravity sets a
// timer or subagent and ends its turn, Claude leaves a shell or agent running
// in the background, Codex keeps a background terminal running. herdr calls
// that done or idle; the agent's footer says "1 task(s)", "1 background task",
// "1 timer running", etc. Such an agent shows as waiting.

var bgFooter = regexp.MustCompile(
	`(?i)(\b[1-9]\d*\s+(?:background\s+(?:task|shell|job|agent|subagent|timer|terminal|command|monitor)s?\b|task\(s\)|timer\(s\)|subagent\(s\)|agent\(s\)|(?:tasks?|jobs?|shells?|agents?|subagents?|timers?|terminals?|commands?|monitors?)\s+(?:still\s+)?running\b|active\s+timers?\b|local\s+agents?\b|running\s+(?:tasks?|jobs?|shells?|agents?|subagents?|timers?|terminals?|commands?|monitors?)\b)` +
		`|\bbackground\s+(?:task|shell|job|agent|subagent|timer|terminal|command|monitor)s?\s+(?:still\s+)?running\b|\btimer\s+(?:running|active|pending)\b)`,
)

const claudeBgUnit = `\d+\s+(?:shells?|monitors?)`
const claudeBgCounts = `(?:` + claudeBgUnit + `\s*,\s*)*[1-9]\d*\s+(?:shells?|monitors?)(?:\s*,\s*` + claudeBgUnit + `)*(?:\s+(?:still\s+)?running)?`

// Claude Code prints these counts in one footer segment, sometimes without a
// running label or a manage hint. At least one count must be positive.
var claudeBgShellFooterRe = regexp.MustCompile(
	`(?i)(?:^|[·•|])\s*(?:status\s*:\s*)?` + claudeBgCounts + `\s*(?:$|[·•|]|↓\s*to\s+manage\b)`,
)

var bgPromptLineRe = regexp.MustCompile(`^[❯›>](?:\s|$)`)

// bgAbovePromptStatusRe matches an explicit status-bar line immediately above
// a footerless bare prompt (e.g. "status: 1 timer running\n> " or
// "1 background task running · ↓ to view\n❯ "), while rejecting ordinary
// assistant/summary prose above an idle prompt (e.g. "Summary: 1 background
// task running on another host").
var bgAbovePromptStatusRe = regexp.MustCompile(
	`(?i)^(?:(?:status\s*:\s*)|(?:[⏵·•✻✽]\s*)*)(?:[1-9]\d*\s+(?:background\s+(?:task|shell|job|agent|subagent|timer|terminal|command|monitor)s?(?:\s+(?:still\s+)?running)?|task\(s\)|timer\(s\)|subagent\(s\)|agent\(s\)|(?:tasks?|jobs?|shells?|agents?|subagents?|timers?|terminals?|commands?|monitors?)\s+(?:still\s+)?running|active\s+timers?|local\s+agents?|running\s+(?:tasks?|jobs?|shells?|agents?|subagents?|timers?|terminals?|commands?|monitors?))|background\s+(?:task|shell|job|agent|subagent|timer|terminal|command|monitor)s?\s+(?:still\s+)?running|timer\s+(?:running|active|pending)|` + claudeBgCounts + `)(?:\s*(?:[·•|]|↓\s*to\s+manage\b).*)?$`,
)

func looksLikePromptlessBgStatus(line string) bool {
	if bgAbovePromptStatusRe.MatchString(line) {
		return true
	}
	for _, seg := range strings.FieldsFunc(line, func(r rune) bool { return r == '·' || r == '•' }) {
		if bgAbovePromptStatusRe.MatchString(strings.TrimSpace(seg)) {
			return true
		}
	}
	return false
}

func matchBottomFooter(screen string, match func(string, bool) bool) bool {
	lines := bottomNonEmptyLines(screen, 5)
	hasPrompt := false
	for _, l := range lines {
		if bgPromptLineRe.MatchString(l) {
			hasPrompt = true
			break
		}
	}
	sawFooter := false
	abovePrompt := false
	for _, l := range lines {
		if bgPromptLineRe.MatchString(l) {
			if sawFooter || abovePrompt {
				break
			}
			abovePrompt = true
			continue
		}
		if strings.HasPrefix(l, "●") || strings.HasPrefix(l, "⏺") {
			if abovePrompt {
				break
			}
			continue
		}
		if abovePrompt {
			if bgAbovePromptStatusRe.MatchString(l) && match(l, true) {
				return true
			}
			break
		}
		sawFooter = true
		if !hasPrompt && !looksLikePromptlessBgStatus(l) {
			continue
		}
		if match(l, !hasPrompt) {
			return true
		}
	}
	return false
}

// hasBackground looks at the bottom status area of a screen (skipping box
// borders and assistant prose above the prompt when a footer is present) to
// detect running background tasks, shells, subagents, or timers.
func hasBackground(screen string) bool {
	return matchBottomFooter(screen, func(l string, abovePrompt bool) bool {
		return bgFooter.MatchString(l) || matchesClaudeBackgroundCounts(l, abovePrompt)
	})
}

// hasClaudeBackgroundShell recognizes Claude Code's shell and monitor counts.
func hasClaudeBackgroundShell(screen string) bool {
	return matchBottomFooter(screen, matchesClaudeBackgroundCounts)
}

func matchesClaudeBackgroundCounts(line string, abovePrompt bool) bool {
	if !claudeBgShellFooterRe.MatchString(line) {
		return false
	}
	// A bare count above the input can be stale command output. Claude
	// puts count-only segments below the input or next to a manage hint.
	return !abovePrompt || bgFooter.MatchString(line) ||
		strings.HasPrefix(strings.ToLower(line), "status:") || strings.Contains(line, "↓ to manage")
}

var bgSeen = struct {
	sync.Mutex
	m map[string]bgEntry
}{m: map[string]bgEntry{}}

type bgEntry struct {
	on   bool
	at   time.Time
	busy bool
}

// waiting says whether a stopped agent has background work, from a look at
// its screen at most every few seconds; the look itself happens off the
// caller's path, so the state stream never waits on a screen read.
func (s *Server) waiting(pane, status string) bool {
	if status != "done" && status != "idle" {
		return false
	}
	bgSeen.Lock()
	defer bgSeen.Unlock()
	e := bgSeen.m[pane]
	if !e.busy && time.Since(e.at) > 4*time.Second {
		e.busy = true
		bgSeen.m[pane] = e
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			on := false
			if r, err := s.herdr.Read(ctx, pane, "detection", "text", 0); err == nil {
				on = hasBackground(r.Text)
			}
			bgSeen.Lock()
			bgSeen.m[pane] = bgEntry{on: on, at: time.Now()}
			if len(bgSeen.m) > 500 {
				for k, v := range bgSeen.m {
					if time.Since(v.at) > 10*time.Minute {
						delete(bgSeen.m, k)
					}
				}
			}
			bgSeen.Unlock()
		}()
	}
	return e.on
}
