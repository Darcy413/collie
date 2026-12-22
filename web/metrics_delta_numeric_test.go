package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestClassifyMetricDeltaNumeric ensures classifyMetricDelta only treats
// sign prefixes (+/- and U+2212) as positive/negative deltas when followed
// by a numeric digit or currency symbol, while preserving arrow prefixes.
// Flags and prose such as "-race 全绿", "--dry-run", and "- 备注" stay neutral.
func TestClassifyMetricDeltaNumeric(t *testing.T) {
	t.Parallel()

	srcBytes, err := os.ReadFile("js/19-markdown-visuals.js")
	if err != nil {
		t.Fatalf("read web/js/19-markdown-visuals.js: %v", err)
	}
	demoBytes, err := os.ReadFile(filepath.Join("..", "docs", "demo", "app.js"))
	if err != nil {
		t.Fatalf("read docs/demo/app.js: %v", err)
	}

	const posRe = `/^(?:[↑▲↗]|[+]\s*[\d$¥€£])/`
	const negRe = `/^(?:[↓▼↘]|[-−]\s*[\d$¥€£])/`

	for _, tc := range []struct {
		name string
		src  string
	}{
		{"web/js/19-markdown-visuals.js", string(srcBytes)},
		{"docs/demo/app.js", string(demoBytes)},
	} {
		if !strings.Contains(tc.src, posRe) {
			t.Fatalf("%s missing tightened positive delta regex %s", tc.name, posRe)
		}
		if !strings.Contains(tc.src, negRe) {
			t.Fatalf("%s missing tightened negative delta regex %s", tc.name, negRe)
		}
	}

	script := `
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");

function loadClassify(filePath) {
  const src = fs.readFileSync(filePath, "utf8");
  const m = src.match(/function classifyMetricDelta\(delta\) \{[\s\S]*?\n  \}/);
  assert.ok(m, "classifyMetricDelta not found in " + filePath);
  const ctx = {};
  vm.runInNewContext(m[0] + "\nthis.classifyMetricDelta = classifyMetricDelta;", ctx, { filename: filePath });
  return ctx.classifyMetricDelta;
}

const cases = [
  // Non-numeric prefixes / prose / flags must remain neutral.
  ["", ""],
  ["   ", ""],
  ["-race 全绿", ""],
  ["--dry-run", ""],
  ["- 备注", ""],
  ["− 备注", ""],
  ["-flag", ""],
  ["+flag", ""],
  ["+ 备注", ""],
  ["normal text", ""],
  // Numeric and currency deltas.
  ["-12%", "is-neg"],
  ["−3.5s", "is-neg"],
  ["-$5", "is-neg"],
  ["- 4", "is-neg"],
  ["−¥50", "is-neg"],
  ["−€3", "is-neg"],
  ["−£4", "is-neg"],
  ["+9.85 KiB", "is-pos"],
  ["+ 12%", "is-pos"],
  ["+$5", "is-pos"],
  ["+¥100", "is-pos"],
  ["+€2", "is-pos"],
  ["+£1", "is-pos"],
  // Arrow prefixes keep original coloring.
  ["↑ 12%", "is-pos"],
  ["▲ 3", "is-pos"],
  ["↗ 0.5%", "is-pos"],
  ["↑ good", "is-pos"],
  ["↓ 3", "is-neg"],
  ["▼ 2", "is-neg"],
  ["↘ 1.5%", "is-neg"],
  ["↓ drop", "is-neg"],
];

for (const filePath of process.argv.slice(1)) {
  const fn = loadClassify(filePath);
  for (const [input, want] of cases) {
    assert.equal(fn(input), want, filePath + " classifyMetricDelta(" + JSON.stringify(input) + ")");
  }
}
console.log("METRICS_DELTA_NUMERIC_OK");
`

	out, err := runNodeScript(t, "..", script, "web/js/19-markdown-visuals.js", "docs/demo/app.js")
	if err != nil {
		t.Fatalf("node classifyMetricDelta test failed: %v\n%s", err, string(out))
	}
}
