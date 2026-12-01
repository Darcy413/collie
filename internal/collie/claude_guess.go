package collie

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// When an external tool overwrites ~/.claude/settings.json and removes Collie's
// SessionStart hook, herdr leaves agent_session empty for Claude panes. Like
// guessCodex and guessAgy, guessClaude pairs a pane with its session JSONL
// under $CLAUDE_CONFIG_DIR/projects using the encoded cwd, creation/write
// window, subagent/sidechain exclusion, optional Collie worker identity, and
// exclusive per-pane claims so concurrent sessions in the same directory never
// cross-talk.

func (s *Server) claudeConfigDir() string {
	home := ""
	if s != nil {
		home = s.home
	}
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return envOr("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
}

// claudeProjectSlug encodes a working directory the same way Claude Code maps
// cwd paths to subdirectories under <config>/projects/.
func claudeProjectSlug(cwd string) string {
	cwd = filepath.Clean(cwd)
	if len(cwd) > 1 {
		cwd = strings.TrimRight(cwd, `/\`)
	}
	var b strings.Builder
	b.Grow(len(cwd))
	for _, r := range cwd {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func claudeProjectDirs(root, cwd string) []string {
	if root == "" || cwd == "" {
		return nil
	}
	projectsRoot := filepath.Join(root, "projects")
	seen := map[string]bool{}
	var dirs []string
	add := func(p string) {
		if p == "" {
			return
		}
		d := filepath.Join(projectsRoot, claudeProjectSlug(p))
		if seen[d] || !isDir(d) {
			return
		}
		seen[d] = true
		dirs = append(dirs, d)
	}
	add(cwd)
	if real, err := filepath.EvalSymlinks(cwd); err == nil && real != "" {
		add(real)
	}
	return dirs
}

func claudeSessionID(path string) string {
	base := filepath.Base(path)
	if !strings.HasSuffix(base, ".jsonl") {
		return ""
	}
	return strings.TrimSuffix(base, ".jsonl")
}

func isClaudeCandidateFile(name string) bool {
	if !strings.HasSuffix(name, ".jsonl") || len(name) <= len(".jsonl") {
		return false
	}
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "agent-") || strings.HasPrefix(name, "subagent-") {
		return false
	}
	return true
}

func isClaudeTranscriptPath(p string) bool {
	base := filepath.Base(p)
	if !isClaudeCandidateFile(base) {
		return false
	}
	if strings.HasPrefix(base, "rollout-") || base == "transcript.jsonl" || base == "transcript_full.jsonl" {
		return false
	}
	return filepath.Base(filepath.Dir(filepath.Dir(p))) == "projects"
}

type claudeMeta struct {
	cwd        string
	born       time.Time
	sidechain  bool
	workerName string
	isRouter   bool
}

func parseRFC3339Any(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func extractClaudePromptIdentity(raw json.RawMessage, m *claudeMeta) {
	if len(raw) == 0 || (m.workerName != "" && m.isRouter) {
		return
	}
	text := unwrapPastedContent(promptText(raw))
	if text == "" {
		return
	}
	if m.workerName == "" {
		if match := agyWorkerLineRe.FindStringSubmatch(text); match != nil {
			m.workerName = match[1]
		} else if match := agyWorkerBriefRe.FindStringSubmatch(text); match != nil {
			m.workerName = match[1]
		}
	}
	if !m.isRouter && strings.Contains(text, "[collie] Session start.") {
		m.isRouter = true
	}
}

// claudeTranscriptMeta inspects the leading lines of a Claude session JSONL to
// recover its creation timestamp, cwd, sidechain/subagent status, and optional
// Collie worker/router identity.
func claudeTranscriptMeta(path string, fi os.FileInfo) claudeMeta {
	var m claudeMeta
	if f, err := os.Open(path); err == nil {
		defer f.Close()
		r := bufio.NewReaderSize(f, 64<<10)
		const (
			maxLines    = 24
			maxLineSize = 512 << 10
			maxTotal    = 1 << 20
		)
		var total int
		seenSidechain := false
		seenMain := false
		seenUser := false
		for i := 0; i < maxLines && total < maxTotal; i++ {
			line, err := r.ReadBytes('\n')
			if len(line) == 0 && err != nil {
				break
			}
			total += len(line)
			if len(line) <= maxLineSize {
				var e struct {
					Type        string          `json:"type"`
					Timestamp   string          `json:"timestamp"`
					Cwd         string          `json:"cwd"`
					IsSidechain *bool           `json:"isSidechain"`
					AgentID     string          `json:"agentId"`
					Content     json.RawMessage `json:"content"`
					Message     struct {
						Content json.RawMessage `json:"content"`
					} `json:"message"`
					Attachment *struct {
						Type   string          `json:"type"`
						Prompt json.RawMessage `json:"prompt"`
					} `json:"attachment"`
				}
				if json.Unmarshal(line, &e) == nil {
					if m.born.IsZero() {
						if t, ok := parseRFC3339Any(e.Timestamp); ok {
							m.born = t
						}
					}
					if m.cwd == "" && e.Cwd != "" {
						m.cwd = e.Cwd
					}
					if !seenSidechain && e.IsSidechain != nil {
						seenSidechain = true
						if *e.IsSidechain {
							m.sidechain = true
						} else {
							seenMain = true
						}
					}
					if e.AgentID != "" && !seenMain {
						m.sidechain = true
					}
					switch e.Type {
					case "queue-operation":
						extractClaudePromptIdentity(e.Content, &m)
					case "user":
						seenUser = true
						extractClaudePromptIdentity(e.Message.Content, &m)
					case "attachment":
						if e.Attachment != nil {
							extractClaudePromptIdentity(e.Attachment.Prompt, &m)
						}
					}
					if m.sidechain {
						break
					}
					if !m.born.IsZero() && m.cwd != "" && (m.workerName != "" || m.isRouter || seenUser) {
						break
					}
				}
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				break
			}
		}
	}
	if m.born.IsZero() && fi != nil {
		if bt := birthTime(fi); !bt.IsZero() {
			m.born = bt
		} else {
			m.born = fi.ModTime()
		}
	}
	return m
}

func (s *Server) guessClaude(root, pane, cwd string) string {
	pane, _ = split(pane)
	if pane == "" {
		return ""
	}
	claimed.Lock()
	defer claimed.Unlock()
	for p, owner := range claimed.m {
		if owner == pane && isClaudeTranscriptPath(p) && isFile(p) {
			return p
		}
	}
	if cwd == "" || root == "" {
		return ""
	}
	since, known := s.startedAt(pane)
	if !known {
		since = time.Now().Add(-6 * time.Hour)
	}
	cutoff := since.Add(-10 * time.Second)
	wantName := s.paneName(pane)

	type cand struct {
		path  string
		born  time.Time
		mod   time.Time
		exact bool
	}
	var cs []cand
	considered := map[string]bool{}

	consider := func(path string, requireMetaCwd bool) {
		if considered[path] {
			return
		}
		considered[path] = true
		if _, taken := claimed.m[path]; taken {
			return
		}
		if !isClaudeCandidateFile(filepath.Base(path)) {
			return
		}
		fi, err := os.Stat(path)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 || fi.ModTime().Before(cutoff) {
			return
		}
		meta := claudeTranscriptMeta(path, fi)
		if meta.sidechain {
			return
		}
		if meta.cwd != "" {
			if !sameDir(meta.cwd, cwd) {
				return
			}
		} else if requireMetaCwd {
			return
		}
		if meta.born.Before(cutoff) {
			return
		}
		if wantName != "" {
			if meta.workerName != "" && meta.workerName != wantName {
				return
			}
			if meta.isRouter && wantName != routerName {
				return
			}
			if wantName == routerName && meta.workerName != "" {
				return
			}
		}
		exact := wantName != "" && (meta.workerName == wantName || (wantName == routerName && meta.isRouter))
		cs = append(cs, cand{path: path, born: meta.born, mod: fi.ModTime(), exact: exact})
	}

	// Fast path: check project directories derived directly from cwd (and its
	// resolved symlink target).
	for _, dir := range claudeProjectDirs(root, cwd) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() || !isClaudeCandidateFile(ent.Name()) {
				continue
			}
			consider(filepath.Join(dir, ent.Name()), false)
		}
	}

	// Fallback scan: if slug encoding differs (e.g. non-standard path chars),
	// scan recent top-level project JSONL files and require an exact cwd match
	// from inside the transcript.
	if len(cs) == 0 {
		matches, _ := filepath.Glob(filepath.Join(root, "projects", "*", "*.jsonl"))
		for _, p := range matches {
			consider(p, true)
		}
	}

	if len(cs) == 0 {
		return ""
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].exact != cs[j].exact {
			return cs[i].exact
		}
		if known {
			// Prefer sessions born at/after pane start (earliest first), then
			// those inside the 10s pre-start clock-skew slack (closest first).
			ai, aj := !cs[i].born.Before(since), !cs[j].born.Before(since)
			if ai != aj {
				return ai
			}
			if ai {
				if !cs[i].born.Equal(cs[j].born) {
					return cs[i].born.Before(cs[j].born)
				}
				return cs[i].mod.After(cs[j].mod)
			}
			if !cs[i].born.Equal(cs[j].born) {
				return cs[i].born.After(cs[j].born)
			}
			return cs[i].mod.After(cs[j].mod)
		}
		// Unknown start time: prefer the most recently written session.
		if !cs[i].mod.Equal(cs[j].mod) {
			return cs[i].mod.After(cs[j].mod)
		}
		return cs[i].born.After(cs[j].born)
	})
	claimed.m[cs[0].path] = pane
	return cs[0].path
}
