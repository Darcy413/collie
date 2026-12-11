package collie

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func cloneEntryGrounding(g *EntryGrounding) *EntryGrounding {
	if g == nil {
		return nil
	}
	cp := *g
	cp.Evidence = slices.Clone(g.Evidence)
	return &cp
}

type routerReplyGrounding struct {
	askedAt       time.Time
	pane, session string
	mode          string
}

// scanRouterTurnGrounding shares the delivery probe's in-flight limit. A
// missing or late transcript leaves the reply unlabelled.
func (sp *Super) scanRouterTurnGrounding(ctx context.Context) *routerReplyGrounding {
	sp.mu.Lock()
	scan := routerReplyGrounding{askedAt: sp.routerAskedAt, pane: sp.routerTurnPane, session: sp.routerTurnSession}
	srv := sp.s
	if srv == nil || scan.askedAt.IsZero() || (scan.pane == "" && scan.session == "") {
		sp.mu.Unlock()
		return nil
	}
	kind, dir := sp.effectiveRouterSettingsLocked().RouterKind, sp.routerDir()
	before, triggers := sp.routerTurnPreUserCnt, slices.Clone(sp.routerTurnTriggers)
	sp.mu.Unlock()

	key := "router:" + firstNonEmpty(scan.pane, scan.session)
	if ctx.Err() != nil || !sp.tryStartBaselineRead(key) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	result := make(chan string, 1)
	go func() {
		defer sp.finishBaselineRead(key)
		msgs, count, ok := sp.loadRouterTranscript(srv, kind, scan.session, scan.pane, dir)
		if !ok {
			result <- ""
			return
		}
		result <- transcriptGrounding(msgs, count, before, triggers, dir)
	}()
	select {
	case scan.mode = <-result:
		if scan.mode != "" {
			return &scan
		}
	case <-ctx.Done():
	}
	return nil
}

func (sp *Super) replyGroundingLocked(scan *routerReplyGrounding) *EntryGrounding {
	if scan == nil || scan.askedAt != sp.routerAskedAt || scan.pane != sp.routerTurnPane || scan.session != sp.routerTurnSession {
		return nil
	}
	return &EntryGrounding{Mode: scan.mode}
}

// The delivery's trigger IDs anchor the turn even when the transcript's
// pre-delivery user count is unavailable or a prompt arrived mid-turn.
func transcriptGrounding(msgs []*Message, count, before int, triggers []string, routerDir string) string {
	start := -1
	for i := len(msgs) - 1; i >= 0 && count > before; i-- {
		if m := msgs[i]; m != nil && m.Kind == "user" {
			if !userMsgMatchesAnyTrigger(m.Text, triggers) {
				break
			}
			start = i
			count--
		}
	}
	if start == -1 {
		return ""
	}

	mode := ""
	for _, m := range msgs[start+1:] {
		if m == nil || m.Kind == "user" || m.background {
			continue
		}
		if mode == "" {
			mode = GroundingModeNoCheck
		}
		if m.Kind == "tool" && m.Status == "done" && !m.Error && !isPlanToolName(m.Name) {
			if !isRouterMemoryTool(m, routerDir) {
				return GroundingModeChecked
			}
			mode = GroundingModeMemory
		}
	}
	return mode
}

// File tools expose a target in Input. Shell commands are opaque tool calls.
func isRouterMemoryTool(m *Message, routerDir string) bool {
	name := strings.ToLower(strings.TrimSpace(m.Name))
	switch name {
	case "memory_read", "read_memory", "memory_write", "write_memory",
		"save_memory", "memory_search", "search_memory", "list_memory":
		return true
	}
	if strings.HasPrefix(name, "memory/") {
		return true
	}
	switch m.Category {
	case "read", "edit", "search":
		for _, p := range strings.Split(m.Input, ", ") {
			p = filepath.Clean(filepath.FromSlash(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")))
			if filepath.IsAbs(p) {
				rel, err := filepath.Rel(routerDir, p)
				if err != nil {
					return false
				}
				p = rel
			}
			if p != "memory" && !strings.HasPrefix(p, "memory"+string(filepath.Separator)) {
				return false
			}
		}
		return true
	}
	return false
}
