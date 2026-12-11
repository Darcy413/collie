package collie

import (
	"net"
	"os"
	"os/user"
	"strings"
	"unicode/utf8"
)

const peerDefaultBaseMaxRunes = 24

func capRunes(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return string(r[:max])
	}
	return s
}

func isASCIIAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

func isPlaceholderHubName(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "root", "user", "admin", "administrator", "guest", "nobody", "localhost":
		return true
	}
	return false
}

func pickDefaultHubBaseName(gecos, login, host string) string {
	gecos, _, _ = strings.Cut(gecos, ",")
	if i := strings.LastIndexByte(login, '\\'); i >= 0 {
		login = login[i+1:]
	}
	h := strings.TrimSuffix(strings.TrimSpace(host), ".")
	if net.ParseIP(h) != nil {
		h = ""
	} else {
		h, _, _ = strings.Cut(h, ".")
	}
	for _, cand := range []string{gecos, login, h} {
		if cand = strings.Join(strings.Fields(cand), " "); !isPlaceholderHubName(cand) {
			return capRunes(cand, peerDefaultBaseMaxRunes)
		}
	}
	return ""
}

func formatDefaultHubDisplayName(base string) string {
	if base = strings.TrimSpace(base); base == "" {
		return "我的 Collie"
	}
	if last, _ := utf8.DecodeLastRuneInString(base); isASCIIAlnum(last) {
		return base + " 的 Collie"
	}
	return base + "的 Collie"
}

func migrateLegacyDefaultHubName(name string) (string, bool) {
	prefix, ok := strings.CutSuffix(strings.TrimSpace(name), "的边牧")
	if !ok {
		return "", false
	}
	if prefix = strings.TrimSpace(prefix); prefix == "" || prefix == "我" {
		return "我的 Collie", true
	}
	return formatDefaultHubDisplayName(capRunes(prefix, peerHubNameMaxRunes-utf8.RuneCountInString(" 的 Collie"))), true
}

func defaultHubDisplayName() string {
	var gecos, login string
	if u, err := user.Current(); err == nil && u != nil {
		gecos, login = u.Name, u.Username
	}
	host, _ := os.Hostname()
	return formatDefaultHubDisplayName(pickDefaultHubBaseName(gecos, login, host))
}
