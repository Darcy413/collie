package collie

import (
	"strings"
	"testing"
)

func TestPickDefaultHubBaseNameTable(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name               string
		gecos, login, host string
		want               string
	}{
		{
			name:  "GECOS real name before comma wins",
			gecos: "张三,工程部,北京",
			login: "root",
			host:  "host-1",
			want:  "张三",
		},
		{
			name:  "GECOS comma split trims surrounding spaces",
			gecos: "  Grace Hopper, US Navy  ",
			login: "ghopper",
			host:  "gh",
			want:  "Grace Hopper",
		},
		{
			name:  "placeholder GECOS falls back to login",
			gecos: "Administrator",
			login: "ada",
			host:  "build-node-42",
			want:  "ada",
		},
		{
			name:  "Windows DOMAIN\\user login extracts username",
			gecos: "",
			login: `CORP\alice`,
			host:  "host-1",
			want:  "alice",
		},
		{
			name:  "placeholder GECOS and login fall back to short hostname",
			gecos: "root",
			login: "admin",
			host:  "xiaoman-mac.local",
			want:  "xiaoman-mac",
		},
		{
			name:  "FQDN hostname keeps first label only",
			gecos: "",
			login: "nobody",
			host:  "dev-box.internal.example.",
			want:  "dev-box",
		},
		{
			name:  "raw IPv4 and IPv6 hostnames are skipped",
			gecos: "",
			login: "",
			host:  "192.168.1.5",
			want:  "",
		},
		{
			name:  "raw IPv6 hostname is skipped",
			gecos: "",
			login: "",
			host:  "::1",
			want:  "",
		},
		{
			name:  "leading-dot hostname yields empty",
			gecos: "",
			login: "",
			host:  ".local",
			want:  "",
		},
		{
			name:  "all sources empty or placeholder yields empty",
			gecos: "Admin",
			login: "nobody",
			host:  "localhost.localdomain",
			want:  "",
		},
		{
			name:  "overlong GECOS is rune-capped",
			gecos: strings.Repeat("长", 30),
			want:  strings.Repeat("长", peerDefaultBaseMaxRunes),
		},
		{
			name: "overlong hostname is rune-capped",
			host: strings.Repeat("h", 40),
			want: strings.Repeat("h", peerDefaultBaseMaxRunes),
		},
		{
			name:  "whitespace-only candidates skipped",
			gecos: "  \t ",
			login: "\n",
			host:  "  ",
			want:  "",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := pickDefaultHubBaseName(tc.gecos, tc.login, tc.host)
			if got != tc.want {
				t.Fatalf("pickDefaultHubBaseName(%q, %q, %q) = %q, want %q", tc.gecos, tc.login, tc.host, got, tc.want)
			}
			if r := []rune(got); len(r) > peerDefaultBaseMaxRunes {
				t.Fatalf("base %q exceeds cap %d runes", got, peerDefaultBaseMaxRunes)
			}
		})
	}
}

func TestFormatDefaultHubDisplayName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		base string
		want string
	}{
		{name: "CJK name stays compact", base: "林晓", want: "林晓的 Collie"},
		{name: "CJK name with surrounding whitespace", base: "  周远  ", want: "周远的 Collie"},
		{name: "ASCII English name adds space", base: "Lin", want: "Lin 的 Collie"},
		{name: "ASCII lowercase handle adds space", base: "alex", want: "alex 的 Collie"},
		{name: "ASCII multi-word English name adds space", base: "Lin Xiao", want: "Lin Xiao 的 Collie"},
		{name: "ASCII name with whitespace trimmed", base: "  Sam  ", want: "Sam 的 Collie"},
		{name: "numeric ID adds space", base: "dev01", want: "dev01 的 Collie"},
		{name: "pure digits ID adds space", base: "42", want: "42 的 Collie"},
		{name: "hyphenated numeric host adds space", base: "build-node-42", want: "build-node-42 的 Collie"},
		{name: "mixed ASCII then CJK stays compact", base: "Alex林", want: "Alex林的 Collie"},
		{name: "mixed Latin then CJK stays compact", base: "Lin晓", want: "Lin晓的 Collie"},
		{name: "mixed CJK then ASCII letter adds space", base: "小Lin", want: "小Lin 的 Collie"},
		{name: "mixed CJK then ASCII digit adds space", base: "林晓2", want: "林晓2 的 Collie"},
		{name: "mixed CJK then numeric tag adds space", base: "小王01", want: "小王01 的 Collie"},
		{name: "trailing underscore (non-ASCII-alnum) stays compact", base: "foo_bar_", want: "foo_bar_的 Collie"},
		{name: "trailing hyphen (non-ASCII-alnum) stays compact", base: "小王-", want: "小王-的 Collie"},
		{name: "trailing emoji stays compact", base: "小猫🐱", want: "小猫🐱的 Collie"},
		{name: "full-width Latin letter (non-ASCII) stays compact", base: "全角Ａ", want: "全角Ａ的 Collie"},
		{name: "whitespace-only falls back to neutral", base: "   ", want: "我的 Collie"},
		{name: "empty falls back to neutral", base: "", want: "我的 Collie"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := formatDefaultHubDisplayName(tc.base); got != tc.want {
				t.Fatalf("formatDefaultHubDisplayName(%q) = %q, want %q", tc.base, got, tc.want)
			}
		})
	}

	for _, sample := range []string{
		strings.Repeat("长", peerDefaultBaseMaxRunes),
		strings.Repeat("a", peerDefaultBaseMaxRunes),
	} {
		full := formatDefaultHubDisplayName(sample)
		if len([]rune(full)) > peerHubNameMaxRunes {
			t.Fatalf("full default name %q is %d runes, cap %d", full, len([]rune(full)), peerHubNameMaxRunes)
		}
	}
}

func TestDefaultHubDisplayNameNeverReturnsGenericHostname(t *testing.T) {
	t.Parallel()

	got := defaultHubDisplayName()
	if got == "" {
		t.Fatal("defaultHubDisplayName() returned empty")
	}
	if got != "我的 Collie" && !strings.HasSuffix(got, "的 Collie") {
		t.Fatalf("defaultHubDisplayName() = %q, expected a composed card name", got)
	}
	base := strings.TrimSpace(strings.TrimSuffix(got, "的 Collie"))
	if isPlaceholderHubName(base) {
		t.Fatalf("default name base %q is a generic placeholder", base)
	}
	if len([]rune(got)) > peerHubNameMaxRunes {
		t.Fatalf("default name %q exceeds peerHubNameMaxRunes=%d", got, peerHubNameMaxRunes)
	}
}
