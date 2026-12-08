package collie

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestQuotaWindowPacingMetadata(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		raw   codexRateWindowRaw
		want  int
		reset bool
	}{
		{name: "five hours", raw: codexRateWindowRaw{WindowDurationMins: 300, ResetsAt: 1800000000}, want: 300, reset: true},
		{name: "exact duration not rounded label", raw: codexRateWindowRaw{WindowDurationMins: 275, ResetsAt: 1800000000}, want: 275, reset: true},
		{name: "weekly snake case", raw: codexRateWindowRaw{WindowDurationSnk: 10080, ResetsAtSnake: 1800000000}, want: 10080, reset: true},
		{name: "short window", raw: codexRateWindowRaw{WindowDurationMins: 15, ResetsAt: 1800000000}, want: 15, reset: true},
		{name: "no reset", raw: codexRateWindowRaw{WindowDurationMins: 1440}, want: 1440},
		{name: "reset without duration", raw: codexRateWindowRaw{ResetsAt: 1800000000}, reset: true},
		{name: "invalid duration", raw: codexRateWindowRaw{WindowDurationSnk: -30}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			used := 95.0
			tc.raw.UsedPercent = &used
			wins := codexWindowsFromRaw(&codexRateLimitsRaw{Primary: &tc.raw})
			win := wins[0]
			if win.DurationMins != tc.want || (win.ResetsAt != nil) != tc.reset || win.RemainingPct != 5 {
				t.Fatalf("unexpected normalized window: %+v", win)
			}
			payload, err := json.Marshal(win)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(payload), `"duration_mins"`) != (tc.want > 0) {
				t.Fatalf("unexpected duration field: %s", payload)
			}
			var decoded QuotaWindow
			if err := json.Unmarshal(payload, &decoded); err != nil || decoded.DurationMins != tc.want {
				t.Fatalf("duration failed to round-trip: %+v, %v", decoded, err)
			}
		})
	}
}

func TestQuotaPacingFixedWindows(t *testing.T) {
	t.Parallel()

	agent, ok := parseClaudeStatuslineJSON([]byte(`{"rate_limits":{"five_hour":{"used_percentage":0,"resets_at":1800000000},"seven_day":{"used_percentage":97}}}`), time.Unix(1799999700, 0))
	if !ok {
		t.Fatal("expected a status line snapshot")
	}
	windows := cloneAgentQuota(agent).Pools[0].Windows
	if len(windows) != 2 || windows[0].DurationMins != 300 || windows[1].DurationMins != 10080 {
		t.Fatalf("unexpected window durations: %+v", windows)
	}
	if fixedQuotaWindowMinutes("unknown") != 0 {
		t.Fatal("unknown windows must not infer a duration")
	}
}
