package collie

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Other hubs this hub's page also shows. Hubs on networks that can't reach
// each other (a devbox, a cloud computer, a Mac mini at home) can all be
// reached from the browser: the page talks to each one directly with the
// token kept here, so every browser signed in to this hub sees the same set.
type remoteHub struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Token string `json:"token"`
}

const maxRegisteredHubs = 64

var hubsMu sync.Mutex

func (s *Server) hubsDir() string {
	if s != nil {
		return s.collieDataDir()
	}
	return collieDir()
}

func (s *Server) hubsFilePath() string { return filepath.Join(s.hubsDir(), "hubs.json") }

func loadHubsAt(path string) []remoteHub {
	var hs []remoteHub
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &hs)
	}
	if hs == nil {
		hs = []remoteHub{}
	}
	return hs
}

func saveHubsAt(dir, path string, list []remoteHub) error {
	b, _ := json.MarshalIndent(list, "", "  ")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func (s *Server) getHubs(w http.ResponseWriter, r *http.Request) {
	hubsMu.Lock()
	defer hubsMu.Unlock()
	writeJSON(w, 200, map[string]any{"hubs": loadHubsAt(s.hubsFilePath())})
}

func validHTTPBaseURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Hostname() == "" || u.User != nil {
		return nil, false
	}
	if strings.Contains(u.Hostname(), ":") && !strings.HasPrefix(u.Host, "[") {
		return nil, false
	}
	if strings.HasPrefix(u.Host, "[") {
		if _, _, err := net.SplitHostPort(u.Host); err != nil {
			if !strings.HasSuffix(u.Host, "]") || net.ParseIP(u.Hostname()) == nil {
				return nil, false
			}
		} else if net.ParseIP(u.Hostname()) == nil {
			return nil, false
		}
	}
	return u, true
}

func cleanRemoteHubName(raw, fallback string) string {
	var b strings.Builder
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	name := strings.TrimSpace(b.String())
	if rs := []rune(name); len(rs) > 30 {
		name = strings.TrimSpace(string(rs[:30]))
	}
	if name == "" {
		return fallback
	}
	return name
}

func validHubKey(k string) bool {
	return k != "" && len(k) <= 32 && !strings.ContainsAny(k, "!/?#&@ \t\r\n")
}

func generateHubKey(seen map[string]bool) string {
	var buf [4]byte
	for i := 0; i < 16; i++ {
		if _, err := rand.Read(buf[:]); err == nil {
			k := "h" + hex.EncodeToString(buf[:])[:6]
			if !seen[k] {
				return k
			}
		}
	}
	return "h" + strings.ReplaceAll(randomToken()[:8], "-", "")
}

func normalizedHubURL(u *url.URL) string {
	base := strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
	p := strings.TrimRight(u.Path, "/")
	if p != "" && p != "/" {
		return base + p
	}
	return base
}

func (s *Server) setHubs(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Hubs []remoteHub `json:"hubs"`
	}
	if !decode(w, r, &body) {
		return
	}
	seen := map[string]bool{}
	out := []remoteHub{}
	for _, h := range body.Hubs {
		h.Key, h.Name = strings.TrimSpace(h.Key), strings.TrimSpace(h.Name)
		h.URL = strings.TrimRight(strings.TrimSpace(h.URL), "/")
		u, ok := validHTTPBaseURL(h.URL)
		if !validHubKey(h.Key) || seen[h.Key] || !ok || h.Token == "" {
			writeJSON(w, 400, map[string]any{"error": "hub 信息不完整：" + h.Name})
			return
		}
		h.Name = cleanRemoteHubName(h.Name, u.Hostname())
		seen[h.Key] = true
		out = append(out, h)
	}
	hubsMu.Lock()
	defer hubsMu.Unlock()
	if err := saveHubsAt(s.hubsDir(), s.hubsFilePath(), out); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"hubs": out})
}

// registerHub atomically upserts a single peer hub entry in hubs.json without
// reading or returning any other hub's token. Used for optional bidirectional
// registration when adding another hub from #/devices.
func (s *Server) registerHub(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key   string `json:"key"`
		Name  string `json:"name"`
		URL   string `json:"url"`
		Token string `json:"token"`
	}
	if !decode(w, r, &body) {
		return
	}
	urlStr := strings.TrimRight(strings.TrimSpace(body.URL), "/")
	u, ok := validHTTPBaseURL(urlStr)
	if !ok || u.RawQuery != "" || u.Fragment != "" {
		writeJSON(w, 400, map[string]any{"error": "invalid hub url"})
		return
	}
	if r.Host != "" && strings.EqualFold(u.Host, r.Host) {
		writeJSON(w, 400, map[string]any{"error": "cannot register hub to itself"})
		return
	}
	tok := strings.TrimSpace(body.Token)
	if tok == "" || len(tok) > 512 {
		writeJSON(w, 400, map[string]any{"error": "invalid hub token"})
		return
	}
	name := cleanRemoteHubName(body.Name, u.Hostname())
	normTarget := normalizedHubURL(u)

	hubsMu.Lock()
	defer hubsMu.Unlock()
	dir := s.hubsDir()
	path := s.hubsFilePath()
	cur := loadHubsAt(path)
	seen := make(map[string]bool, len(cur))
	matchIdx := -1
	for i, existing := range cur {
		seen[existing.Key] = true
		if matchIdx < 0 {
			if eu, eok := validHTTPBaseURL(strings.TrimRight(strings.TrimSpace(existing.URL), "/")); eok && normalizedHubURL(eu) == normTarget {
				matchIdx = i
			}
		}
	}

	var entry remoteHub
	existed := false
	if matchIdx >= 0 {
		existed = true
		entry = remoteHub{
			Key:   cur[matchIdx].Key,
			Name:  name,
			URL:   urlStr,
			Token: tok,
		}
		cur[matchIdx] = entry
	} else {
		if len(cur) >= maxRegisteredHubs {
			writeJSON(w, 400, map[string]any{"error": "too many hubs"})
			return
		}
		key := strings.TrimSpace(body.Key)
		if !validHubKey(key) || seen[key] {
			key = generateHubKey(seen)
		}
		entry = remoteHub{
			Key:   key,
			Name:  name,
			URL:   urlStr,
			Token: tok,
		}
		cur = append(cur, entry)
	}
	if err := saveHubsAt(dir, path, cur); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":      true,
		"existed": existed,
		"hub": map[string]any{
			"key":  entry.Key,
			"name": entry.Name,
			"url":  entry.URL,
		},
	})
}
