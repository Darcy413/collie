package collie

import (
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	maxTopicProgressPhases       = 6
	maxTopicArtifacts            = 12
	maxTopicArtifactScanEntries  = 200
	notebookArtifactRecentWindow = 7 * 24 * time.Hour
)

var (
	nbBareURLRe = regexp.MustCompile(`https?://[^\s<>'"` + "`" + `\)\]}]+`)
)

func selectTopicProgressPhases(all []notebookTaskPhase, capN int) []notebookTaskPhase {
	if len(all) == 0 || capN <= 0 {
		return nil
	}
	if len(all) <= capN {
		out := make([]notebookTaskPhase, len(all))
		copy(out, all)
		return out
	}
	focusIdx := -1
	for i, p := range all {
		if p.Status == "doing" {
			focusIdx = i
			break
		}
	}
	if focusIdx < 0 {
		for i, p := range all {
			if p.Status == "todo" {
				focusIdx = i
				break
			}
		}
	}
	start := 0
	if focusIdx < 0 {
		start = len(all) - capN
	} else {
		start = focusIdx - 2
		if start < 0 {
			start = 0
		}
		if start+capN > len(all) {
			start = len(all) - capN
		}
	}
	out := make([]notebookTaskPhase, capN)
	copy(out, all[start:start+capN])
	return out
}

func topicProgressCurrent(all []notebookTaskPhase, done, total int, note string) string {
	for _, p := range all {
		if p.Status == "doing" && strings.TrimSpace(p.Text) != "" {
			return clipRunes(strings.TrimSpace(p.Text), 36)
		}
	}
	for _, p := range all {
		if p.Status == "todo" && strings.TrimSpace(p.Text) != "" {
			return clipRunes(strings.TrimSpace(p.Text), 36)
		}
	}
	if total == 0 || done < total {
		if n := strings.TrimSpace(note); n != "" {
			return clipRunes(n, 36)
		}
	}
	return ""
}

func stripMarkdownFencesForArtifacts(raw string) string {
	if !strings.Contains(raw, "```") && !strings.Contains(raw, "~~~") {
		return raw
	}
	var b strings.Builder
	b.Grow(len(raw))
	inFence := false
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			b.WriteByte('\n')
			continue
		}
		if !inFence {
			b.WriteString(line)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

type mdNamedLink struct {
	title string
	url   string
}

func extractMarkdownNamedLinks(text string) []mdNamedLink {
	if !strings.Contains(text, "](") {
		return nil
	}
	var out []mdNamedLink
	n := len(text)
	for i := 0; i < n; i++ {
		if text[i] != '[' {
			continue
		}
		// Skip Markdown image syntax ![alt](url) and escaped \[.
		if i > 0 && (text[i-1] == '!' || text[i-1] == '\\') {
			continue
		}
		closeBracket := -1
		for j := i + 1; j < n && j-i <= 200; j++ {
			c := text[j]
			if c == '\n' || c == '\r' {
				break
			}
			if c == ']' && (j == i+1 || text[j-1] != '\\') {
				closeBracket = j
				break
			}
		}
		if closeBracket <= i+1 || closeBracket+1 >= n || text[closeBracket+1] != '(' {
			continue
		}
		urlStart := closeBracket + 2
		for urlStart < n && (text[urlStart] == ' ' || text[urlStart] == '\t') {
			urlStart++
		}
		depth := 1
		urlEnd := -1
		for k := urlStart; k < n && k-urlStart <= 2048; k++ {
			c := text[k]
			if c == '\n' || c == '\r' || c == ' ' || c == '\t' {
				// Optional Markdown link title after whitespace: [text](url "title")
				if depth == 1 && k > urlStart {
					urlEnd = k
				}
				break
			}
			if c == '(' {
				depth++
			} else if c == ')' {
				depth--
				if depth == 0 {
					urlEnd = k
					break
				}
			}
		}
		if urlEnd <= urlStart {
			continue
		}
		rawURL := strings.Trim(strings.TrimSpace(text[urlStart:urlEnd]), "<>")
		lowURL := strings.ToLower(rawURL)
		if !strings.HasPrefix(lowURL, "http://") && !strings.HasPrefix(lowURL, "https://") {
			continue
		}
		label := stripMarkdownInline(text[i+1 : closeBracket])
		out = append(out, mdNamedLink{title: label, url: rawURL})
		i = urlEnd
	}
	return out
}

func trimTrailingURLPunct(raw string) string {
	s := strings.TrimSpace(raw)
	for s != "" {
		last := s[len(s)-1]
		if last == '.' || last == ',' || last == ';' || last == ':' || last == '!' || last == '?' ||
			last == ')' || last == ']' || last == '}' || last == '>' || last == '"' || last == '\'' {
			if last == ')' && strings.Count(s, "(") >= strings.Count(s, ")") {
				break
			}
			s = s[:len(s)-1]
			continue
		}
		trimmed := strings.TrimRight(s, "。，、；：！？）】》」』”’")
		if len(trimmed) == len(s) {
			break
		}
		s = trimmed
	}
	return s
}

var artifactStaticExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".svg": true, ".ico": true, ".bmp": true, ".avif": true, ".tiff": true,
	".mp4": true, ".mov": true, ".webm": true, ".mkv": true, ".avi": true,
	".mp3": true, ".wav": true, ".ogg": true, ".m4a": true,
	".woff": true, ".woff2": true, ".ttf": true, ".eot": true,
	".css": true, ".js": true, ".mjs": true, ".cjs": true, ".map": true,
}

var artifactNoiseHosts = map[string]bool{
	"localhost": true, "127.0.0.1": true, "0.0.0.0": true, "::1": true,
	"img.shields.io": true, "shields.io": true, "gravatar.com": true,
	"avatars.githubusercontent.com": true, "user-images.githubusercontent.com": true,
	"camo.githubusercontent.com": true, "imgur.com": true, "i.imgur.com": true,
	"i.redd.it": true, "pbs.twimg.com": true, "images.unsplash.com": true,
	"cdn.jsdelivr.net": true, "unpkg.com": true,
	"fonts.googleapis.com": true, "fonts.gstatic.com": true,
	"giphy.com": true, "media.giphy.com": true, "tenor.com": true,
}

var artifactNoisePathParts = []string{
	"/images/", "/image/", "/img/", "/imgs/",
	"/static/img/", "/assets/img/", "/avatars/", "/avatar/",
	"/favicon", "/emoji/", "/emojis/", "/stickers/", "/thumbnails/",
}

var artifactTrackingParams = map[string]bool{
	"utm_source": true, "utm_medium": true, "utm_campaign": true,
	"utm_term": true, "utm_content": true, "utm_id": true,
	"from": true, "from_source": true, "source": true,
	"ref": true, "ref_src": true, "fbclid": true, "gclid": true,
	"yclid": true, "mc_cid": true, "mc_eid": true, "spm": true, "scm": true,
	"share_token": true, "share_id": true, "doc_from": true,
	"open_in_browser": true, "from_web": true, "fromscene": true,
	"pre_pathname": true, "si": true,
}

func isNoiseArtifactURL(u *url.URL) bool {
	if u == nil {
		return true
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return true
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || artifactNoiseHosts[host] || strings.HasSuffix(host, ".local") {
		return true
	}
	lowPath := strings.ToLower(u.Path)
	if ext := strings.ToLower(path.Ext(lowPath)); ext != "" && artifactStaticExts[ext] {
		return true
	}
	for _, frag := range artifactNoisePathParts {
		if strings.Contains(lowPath, frag) {
			return true
		}
	}
	return false
}

func isDocArtifactURL(u *url.URL) bool {
	if isNoiseArtifactURL(u) {
		return false
	}
	host := strings.ToLower(u.Hostname())
	lowPath := strings.ToLower(u.Path)
	docPathPatterns := []string{
		"/docx/", "/docs/", "/doc/", "/document/", "/documents/",
		"/wiki/", "/spaces/", "/pages/",
		"/sheets/", "/spreadsheets/", "/sheet/",
		"/slides/", "/presentation/",
		"/base/", "/bitable/", "/tables/",
		"/pull/", "/pulls/", "/merge_requests/", "/mr/",
		"/issues/", "/issue/",
		"/design/", "/board/", "/whiteboard/", "/canvas/",
		"/mindnotes/", "/notes/", "/note/", "/notebook/",
		"/file/", "/blob/", "/discussions/",
	}
	for _, pat := range docPathPatterns {
		if strings.Contains(lowPath, pat) {
			return true
		}
	}
	if lowPath != "" && lowPath != "/" {
		if strings.HasPrefix(host, "docs.") || strings.HasPrefix(host, "wiki.") || strings.HasPrefix(host, "confluence.") {
			return true
		}
	}
	exactOrSuffixDocHosts := []string{
		"docs.google.com", "drive.google.com", "sheets.google.com", "slides.google.com",
		"notion.so", "notion.site", "figma.com", "miro.com", "excalidraw.com",
		"coda.io", "airtable.com", "linear.app", "hackmd.io", "quip.com",
		"overleaf.com", "arxiv.org", "atlassian.net",
	}
	for _, dh := range exactOrSuffixDocHosts {
		if host == dh || strings.HasSuffix(host, "."+dh) {
			return lowPath != "" && lowPath != "/"
		}
	}
	return false
}

func inferArtifactURLExt(u *url.URL) string {
	if u == nil {
		return "link"
	}
	host := strings.ToLower(u.Hostname())
	lowPath := strings.ToLower(u.Path)
	switch {
	case strings.Contains(lowPath, "/sheets/") || strings.Contains(lowPath, "/spreadsheets/") || strings.Contains(lowPath, "/sheet/") || host == "sheets.google.com":
		return "sheet"
	case strings.Contains(lowPath, "/slides/") || strings.Contains(lowPath, "/presentation/") || host == "slides.google.com":
		return "slide"
	case strings.Contains(lowPath, "/base/") || strings.Contains(lowPath, "/bitable/") || host == "airtable.com":
		return "base"
	case strings.Contains(lowPath, "/wiki/") || strings.Contains(lowPath, "/spaces/") || strings.HasPrefix(host, "wiki.") || strings.HasPrefix(host, "confluence."):
		return "wiki"
	case strings.Contains(lowPath, "/pull/") || strings.Contains(lowPath, "/pulls/") || strings.Contains(lowPath, "/merge_requests/") || strings.Contains(lowPath, "/mr/"):
		return "pr"
	case strings.Contains(lowPath, "/issues/") || strings.Contains(lowPath, "/issue/") || host == "linear.app":
		return "issue"
	case host == "figma.com" || strings.HasSuffix(host, ".figma.com") || host == "miro.com" || host == "excalidraw.com" ||
		strings.Contains(lowPath, "/design/") || strings.Contains(lowPath, "/board/") || strings.Contains(lowPath, "/whiteboard/"):
		return "design"
	case strings.Contains(lowPath, "/docx/") || strings.Contains(lowPath, "/docs/") || strings.Contains(lowPath, "/doc/") ||
		strings.Contains(lowPath, "/document/") || strings.Contains(lowPath, "/notes/") || strings.Contains(lowPath, "/mindnotes/") ||
		host == "docs.google.com" || host == "notion.so" || strings.HasSuffix(host, ".notion.site") || host == "hackmd.io":
		return "doc"
	default:
		return "link"
	}
}

func normalizeArtifactURL(raw string) (canonKey, cleanURL, name, defaultTitle, ext string, ok bool) {
	trimmed := trimTrailingURLPunct(raw)
	if trimmed == "" {
		return "", "", "", "", "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil || isNoiseArtifactURL(u) {
		return "", "", "", "", "", false
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	u.RawFragment = ""
	if u.RawQuery != "" {
		q := u.Query()
		changed := false
		for k := range q {
			lk := strings.ToLower(k)
			if artifactTrackingParams[lk] || strings.HasPrefix(lk, "utm_") {
				q.Del(k)
				changed = true
			}
		}
		if changed {
			u.RawQuery = q.Encode()
		}
	}
	cleanURL = u.String()
	normPath := strings.TrimRight(u.Path, "/")
	canonKey = u.Scheme + "://" + u.Host + normPath
	if u.RawQuery != "" {
		canonKey += "?" + u.Query().Encode()
	}
	host := strings.TrimPrefix(u.Hostname(), "www.")
	ext = inferArtifactURLExt(u)
	name = host
	defaultTitle = deriveArtifactURLTitle(host, u.Path, ext)
	return canonKey, cleanURL, name, defaultTitle, ext, true
}

func deriveArtifactURLTitle(host, rawPath, ext string) string {
	segs := strings.Split(strings.Trim(rawPath, "/"), "/")
	for i := len(segs) - 1; i >= 0; i-- {
		seg := strings.TrimSpace(segs[i])
		if seg == "" {
			continue
		}
		if dec, err := url.PathUnescape(seg); err == nil {
			seg = strings.TrimSpace(dec)
		}
		low := strings.ToLower(seg)
		if low == "edit" || low == "view" || low == "preview" || low == "blob" || low == "tree" {
			continue
		}
		// For PR / issue URLs like /org/repo/pull/42, show repo #42.
		if (ext == "pr" || ext == "issue") && i >= 2 && isAllDigits(seg) {
			repo := segs[i-2]
			if repo != "" {
				return clipRunes(repo+" #"+seg, 64)
			}
		}
		// Skip opaque short-token segments if a better label exists.
		if len(seg) >= 3 && !isOpaqueTokenSegment(seg) {
			return clipRunes(seg, 64)
		}
		break
	}
	if host != "" && ext != "" && ext != "link" {
		return clipRunes(host+" · "+strings.ToUpper(ext), 64)
	}
	return clipRunes(host, 64)
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isOpaqueTokenSegment(seg string) bool {
	if len(seg) < 16 {
		return false
	}
	hasAlpha, hasDigit := false, false
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			hasAlpha = true
		} else if c >= '0' && c <= '9' {
			hasDigit = true
		} else if c == '-' || c == '_' {
			continue
		} else {
			return false
		}
	}
	return hasAlpha && hasDigit && !strings.Contains(seg, "-")
}

func isGenericLinkTitle(title string) bool {
	t := strings.ToLower(strings.TrimSpace(title))
	if t == "" || strings.HasPrefix(t, "http://") || strings.HasPrefix(t, "https://") {
		return true
	}
	switch t {
	case "link", "url", "here", "click here", "open", "view", "source", "doc", "docs",
		"链接", "这里", "点击查看", "查看", "打开", "原文", "来源", "文档链接":
		return true
	}
	return false
}

type artifactCollector struct {
	items       []notebookArtifact
	byKey       map[string]int
	namedTitle  map[string]bool
	priorityKey map[string]bool
	keys        []string
}

func newArtifactCollector() *artifactCollector {
	return &artifactCollector{
		byKey:       map[string]int{},
		namedTitle:  map[string]bool{},
		priorityKey: map[string]bool{},
	}
}

func (c *artifactCollector) addFile(s *Server, rawPath, topic, rootID, entryID string, at time.Time, priority bool) {
	p := strings.TrimSpace(rawPath)
	if p == "" || isIgnoredNotebookArtifact(p) {
		return
	}
	expanded := ""
	if s != nil {
		expanded = s.expand(p)
	}
	disp := p
	if expanded != "" && !strings.HasPrefix(p, "~/") && s != nil {
		disp = s.tilde(expanded)
	}
	key := "file:" + strings.ToLower(disp)
	name := path.Base(strings.ReplaceAll(disp, "\\", "/"))
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	if ext == "" {
		return
	}
	if idx, exists := c.byKey[key]; exists {
		cur := &c.items[idx]
		if at.After(cur.At) || (cur.At.IsZero() && !at.IsZero()) {
			cur.At = at
			if entryID != "" {
				cur.EntryID = entryID
			}
			if topic != "" {
				cur.Topic = topic
			}
			if rootID != "" {
				cur.RootID = rootID
			}
		} else {
			if cur.Topic == "" && topic != "" {
				cur.Topic = topic
			}
			if cur.RootID == "" && rootID != "" {
				cur.RootID = rootID
			}
		}
		if priority {
			c.priorityKey[key] = true
		}
		return
	}
	title := peekArtifactTitle(expanded, ext, name)
	c.byKey[key] = len(c.items)
	c.keys = append(c.keys, key)
	if priority {
		c.priorityKey[key] = true
	}
	c.items = append(c.items, notebookArtifact{
		Kind:    "file",
		Path:    disp,
		Name:    name,
		Title:   title,
		Ext:     ext,
		EntryID: entryID,
		Topic:   topic,
		RootID:  rootID,
		At:      at,
	})
}

func (c *artifactCollector) addLink(rawURL, rawTitle string, fromMarkdown bool, excludeSourceKey, topic, rootID, entryID string, at time.Time, priority bool) {
	canonKey, cleanURL, name, defaultTitle, ext, ok := normalizeArtifactURL(rawURL)
	if !ok {
		return
	}
	if excludeSourceKey != "" && canonKey == excludeSourceKey {
		return
	}
	named := fromMarkdown && !isGenericLinkTitle(rawTitle)
	if !named {
		u, err := url.Parse(cleanURL)
		if err != nil || !isDocArtifactURL(u) {
			return
		}
	}
	title := defaultTitle
	if named {
		title = clipRunes(strings.TrimSpace(rawTitle), 64)
	}
	key := "link:" + canonKey
	if idx, exists := c.byKey[key]; exists {
		cur := &c.items[idx]
		isNewer := at.After(cur.At) || (cur.At.IsZero() && !at.IsZero()) || (at.Equal(cur.At) && idNum(entryID) > idNum(cur.EntryID))
		if isNewer {
			cur.At = at
			if entryID != "" {
				cur.EntryID = entryID
			}
			if cleanURL != "" {
				cur.URL = cleanURL
			}
			if named {
				cur.Title = title
				c.namedTitle[key] = true
			}
			if topic != "" {
				cur.Topic = topic
			}
			if rootID != "" {
				cur.RootID = rootID
			}
		} else {
			if !c.namedTitle[key] && named {
				cur.Title = title
				c.namedTitle[key] = true
			}
			if cur.Topic == "" && topic != "" {
				cur.Topic = topic
			}
			if cur.RootID == "" && rootID != "" {
				cur.RootID = rootID
			}
		}
		if priority {
			c.priorityKey[key] = true
		}
		return
	}
	c.byKey[key] = len(c.items)
	c.keys = append(c.keys, key)
	if named {
		c.namedTitle[key] = true
	}
	if priority {
		c.priorityKey[key] = true
	}
	c.items = append(c.items, notebookArtifact{
		Kind:    "link",
		URL:     cleanURL,
		Name:    name,
		Title:   title,
		Ext:     ext,
		EntryID: entryID,
		Topic:   topic,
		RootID:  rootID,
		At:      at,
	})
}

func (c *artifactCollector) collectEntry(s *Server, e *Entry, topic, rootID string, priority bool) {
	if e == nil {
		return
	}
	excludeSourceKey := ""
	if strings.TrimSpace(e.SourceURL) != "" {
		if k, _, _, _, _, ok := normalizeArtifactURL(e.SourceURL); ok {
			excludeSourceKey = k
		}
	}
	// 1. Explicit Entry.Files (highest weight).
	for _, fp := range e.Files {
		c.addFile(s, fp, topic, rootID, e.ID, e.At, priority)
	}
	if e.Text == "" {
		return
	}
	c.collectMarkdownText(s, e.Text, excludeSourceKey, topic, rootID, e.ID, e.At, priority)
}

func (c *artifactCollector) collectMarkdownText(s *Server, rawText, excludeSourceKey, topic, rootID, entryID string, at time.Time, priority bool) {
	if rawText == "" {
		return
	}
	prose := stripMarkdownFencesForArtifacts(rawText)
	// 2. Markdown named links [Title](https://...).
	if strings.Contains(prose, "](") {
		for _, lk := range extractMarkdownNamedLinks(prose) {
			c.addLink(lk.url, lk.title, true, excludeSourceKey, topic, rootID, entryID, at, priority)
		}
	}
	// 3. Local file paths (strip fenced blocks & URLs first to avoid matching code examples or URL path segments).
	pathText := prose
	if strings.Contains(pathText, "http://") || strings.Contains(pathText, "https://") {
		pathText = nbURLStripRe.ReplaceAllString(pathText, " ")
	}
	if strings.Contains(pathText, "/") && strings.Contains(pathText, ".") {
		for _, m := range nbFilePathRe.FindAllStringSubmatch(pathText, -1) {
			if len(m) < 2 {
				continue
			}
			c.addFile(s, m[1], topic, rootID, entryID, at, priority)
		}
	}
	// 4. Bare document/collab/PR/Wiki URLs.
	if strings.Contains(prose, "http://") || strings.Contains(prose, "https://") {
		for _, rawURL := range nbBareURLRe.FindAllString(prose, -1) {
			c.addLink(rawURL, "", false, excludeSourceKey, topic, rootID, entryID, at, priority)
		}
	}
}

func (c *artifactCollector) finish(limit int, prioritizeActive bool) []notebookArtifact {
	if len(c.items) == 0 {
		return []notebookArtifact{}
	}
	type indexed struct {
		art      notebookArtifact
		key      string
		priority bool
	}
	all := make([]indexed, len(c.items))
	for i, it := range c.items {
		k := c.keys[i]
		all[i] = indexed{art: it, key: k, priority: c.priorityKey[k]}
	}
	cmpTime := func(a, b indexed) bool {
		if !a.art.At.Equal(b.art.At) {
			return a.art.At.After(b.art.At)
		}
		if ia, ib := idNum(a.art.EntryID), idNum(b.art.EntryID); ia != ib {
			return ia > ib
		}
		return a.key < b.key
	}
	var chosen []indexed
	if prioritizeActive && limit > 0 && len(all) > limit {
		var pri, rest []indexed
		for _, x := range all {
			if x.priority {
				pri = append(pri, x)
			} else {
				rest = append(rest, x)
			}
		}
		sort.SliceStable(pri, func(i, j int) bool { return cmpTime(pri[i], pri[j]) })
		sort.SliceStable(rest, func(i, j int) bool { return cmpTime(rest[i], rest[j]) })
		if len(pri) >= limit {
			chosen = pri[:limit]
		} else {
			chosen = append(pri, rest[:min(len(rest), limit-len(pri))]...)
		}
	} else {
		sort.SliceStable(all, func(i, j int) bool { return cmpTime(all[i], all[j]) })
		if limit > 0 && len(all) > limit {
			chosen = all[:limit]
		} else {
			chosen = all
		}
	}
	sort.SliceStable(chosen, func(i, j int) bool { return cmpTime(chosen[i], chosen[j]) })
	out := make([]notebookArtifact, len(chosen))
	for i, x := range chosen {
		out[i] = x.art
	}
	return out
}

func taskDisplayFilePath(s *Server, fullPath string) string {
	if fullPath == "" {
		return ""
	}
	p := fullPath
	if abs, err := filepath.Abs(fullPath); err == nil {
		p = abs
	}
	slashed := filepath.ToSlash(p)
	if s != nil {
		return s.tilde(slashed)
	}
	return slashed
}
