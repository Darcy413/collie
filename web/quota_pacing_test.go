package web

import "testing"

func TestQuotaPacingCalculationAndRendering(t *testing.T) {
	t.Parallel()

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const now = Date.parse("2027-01-15T12:00:00Z");
const minute = 60_000;
const day = 1440;
const dateAt = minutes => new Date(now + minutes * minute).toISOString();
const win = (minutes, left, percent, extra = {}) => ({
  duration_mins: minutes, resets_at: dateAt(left), remaining_pct: percent, ...extra
});
class FixedDate extends Date {
  static now() { return now; }
}
const body = {};
const pop = { showPopover() {}, hidePopover() {}, matches: selector => selector === ":popover-open" };
const doc = { querySelector: selector => selector === "#qp-body" ? body : selector === "#quota-popover" ? pop : null };
const context = vm.createContext({ window: {}, document: doc, Date: FixedDate });
vm.runInContext(fs.readFileSync("i18n.js", "utf8"), context);
context.window.CollieI18n.setLang("en", { persist: false, notify: false });
vm.runInContext(fs.readFileSync("quota.js", "utf8"), context);
const quota = context.window.__collieQuota;
const pace = window => quota.quotaPacing(window, now);

for (const invalid of [
  win(0, 30, 50), win(-1, 30, 50), win("300", 30, 50),
  win(300, 0, 50), win(300, -1, 50), win(300, 301, 50),
  win(300, 30, 50, { resets_at: undefined }),
  win(300, 30, 50, { resets_at: "not a date" }),
  win(300, 30, NaN), win(300, 30, null),
]) assert.equal(pace(invalid), null);

assert.equal(pace(win(300, 300, 100)).expected, 100);
assert.equal(pace(win(300, 300, 100)).delta, 0);
assert.equal(pace(win(300, 150, 10)).delta, -40);
assert.equal(pace(win(300, 150, 85)).delta, 35);
assert.equal(pace(win(300, 150, 85)).span, 35);
assert.equal(pace(win(300, 150, 85)).start, 50);
assert.equal(pace(win(300, 150, 95, { over: true })).delta, -50);
assert.equal(pace(win(300, 0.01, 1)).daily, null);
assert.equal(pace(win(15, 3, 25)).expected, 20);
assert.equal(pace(win(275, 137.5, 50)).delta, 0);
assert.equal(pace(win(200, 99, 49)).delta, -1);
assert.equal(pace(win(200, 101, 51)).delta, 1);
assert.equal(pace(win(7 * day, day, 12)).daily, 12);
assert.equal(pace(win(7 * day, day - 1, 12)).daily, null);
assert.equal(pace(win(30 * day, 4 * day, 60)).daily, 15);

const agent = {
  kind: "codex", name: "Codex", status: "ok", updated_at: dateAt(0),
  pools: [{ windows: [
    win(300, 150, 25, { label: "Five-hour window" }),
    win(7 * day, 4 * day, 80, { label: "Seven-day window" }),
    win(200, 100, 50, { label: "On pace window" }),
    win(300, 150, 90, { label: "Unknown duration", duration_mins: undefined }),
  ] }],
};
const output = snapshot => {
  quota.onEvent({ updated_at: dateAt(0), agents: [agent], ...snapshot });
  return body.innerHTML;
};
const html = output({});
assert.equal((html.match(/class="qm-pace-marks"/g) || []).length, 3);
assert.equal((html.match(/aria-describedby="qm-codex-\d-pace"/g) || []).length, 3);
assert.match(html, /qm-pace-band is-faster[^>]*start:25%;width:25%/);
assert.match(html, /qm-pace-band is-slower/);
assert.match(html, /On pace/);
assert.match(html, /20% available\/day/);
assert.match(html, /Expected 50% left/);
assert.equal((html.match(/<progress /g) || []).length, 4);

assert.doesNotMatch(output({ stale: true }), /qm-pace-marks/);
assert.doesNotMatch(output({ agents: [{ ...agent, updated_at: dateAt(-11) }] }), /qm-pace-marks/);
assert.doesNotMatch(output({ machines: [{ machine: "offline", online: false, agents: [agent] }] }), /qm-pace-marks/);
`
	if out, err := runNodeScript(t, ".", script); err != nil {
		t.Fatalf("quota pacing contract: %v\n%s", err, out)
	}
}
