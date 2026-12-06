package web

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
)

func TestBundleFSCompliance(t *testing.T) {
	t.Parallel()
	if err := fstest.TestFS(FS, "index.html", "app.js", "app.css", "i18n.js", "cache.js", "quota.js", "quota.css", AppJSFiles[0], AppCSSFiles[0]); err != nil {
		t.Fatalf("fstest.TestFS(web.FS): %v", err)
	}
}

func TestBundleManifestMatchesEmbeddedDirs(t *testing.T) {
	t.Parallel()
	checkDir := func(dir, ext string, manifest []string) {
		t.Helper()
		entries, err := fs.ReadDir(rawFS, dir)
		if err != nil {
			t.Fatalf("ReadDir(%q): %v", dir, err)
		}
		var disk []string
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ext) {
				continue
			}
			disk = append(disk, dir+"/"+e.Name())
		}
		sort.Strings(disk)
		if !reflect.DeepEqual(disk, manifest) {
			t.Fatalf("%s manifest mismatch:\n  manifest=%v\n  embedded=%v", dir, manifest, disk)
		}
	}
	checkDir("js", ".js", AppJSFiles)
	checkDir("css", ".css", AppCSSFiles)

	// Guard against accidentally reintroducing monolith source files in web/.
	for _, legacy := range []string{"app.js", "app.css"} {
		if _, err := os.Stat(legacy); err == nil {
			t.Fatalf("monolith web/%s must not exist on disk; edit web/js/*.js or web/css/*.css instead", legacy)
		}
	}
}

func TestBundleModulesValidJSAndSyncWithNodeHelper(t *testing.T) {
	t.Parallel()
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	// 1. Every individual web/js/*.js module must pass `node --check` and strict parse.
	for _, rel := range AppJSFiles {
		cmd := exec.Command(nodeBin, "--check", rel)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("node --check web/%s failed: %v\n%s", rel, err, string(out))
		}
	}
	// 2. Assembled bundle must match scripts/web-bundle.cjs byte-for-byte.
	repoRoot := filepath.Join("..")
	checkSync := func(fnName string, want []byte) {
		t.Helper()
		script := `const b = require(process.argv[1]); process.stdout.write(b[process.argv[2]](process.argv[3]));`
		cmd := exec.Command(nodeBin, "-e", script, filepath.Join(repoRoot, "scripts", "web-bundle.cjs"), fnName, repoRoot)
		got, err := cmd.Output()
		if err != nil {
			t.Fatalf("scripts/web-bundle.cjs %s failed: %v", fnName, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("scripts/web-bundle.cjs %s mismatch vs web.FS (%d vs %d bytes)", fnName, len(got), len(want))
		}
	}
	checkSync("readWebAppJS", AppJS())
	checkSync("readWebAppCSS", AppCSS())

	// 3. Served virtual app.js (comment-stripped) must be smaller than source AppJS() and pass `node --check`.
	servedJS, err := FS.ReadFile("app.js")
	if err != nil {
		t.Fatalf("FS.ReadFile(app.js): %v", err)
	}
	if len(servedJS) >= len(AppJS()) {
		t.Fatalf("served app.js (%d B) should be smaller than source AppJS() (%d B)", len(servedJS), len(AppJS()))
	}
	tmpJS := filepath.Join(t.TempDir(), "served-app.js")
	if err := os.WriteFile(tmpJS, servedJS, 0o600); err != nil {
		t.Fatalf("write served-app.js: %v", err)
	}
	if out, err := exec.Command(nodeBin, "--check", tmpJS).CombinedOutput(); err != nil {
		t.Fatalf("node --check served app.js failed: %v\n%s", err, string(out))
	}
}

func TestDemoScriptSingleSourceOfTruthAndSync(t *testing.T) {
	t.Parallel()
	shBin, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not installed")
	}

	repoRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("filepath.Abs(..): %v", err)
	}
	demoScriptPath := filepath.Join(repoRoot, "scripts", "demo.sh")
	demoScriptBytes, err := os.ReadFile(demoScriptPath)
	if err != nil {
		t.Fatalf("read scripts/demo.sh: %v", err)
	}
	demoScriptSrc := string(demoScriptBytes)

	// 1. scripts/demo.sh must not rely on shell glob sorting for module concatenation.
	for _, forbiddenGlob := range []string{"web/js/*.js", "web/css/*.css"} {
		if strings.Contains(demoScriptSrc, forbiddenGlob) {
			t.Fatalf("scripts/demo.sh must read module order from web/bundle.go instead of shell glob %q", forbiddenGlob)
		}
	}

	parseLines := func(b []byte) []string {
		var out []string
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			if s := strings.TrimSpace(line); s != "" {
				out = append(out, s)
			}
		}
		return out
	}

	// 2. scripts/demo.sh manifest resolution must match AppJSFiles / AppCSSFiles exactly.
	for _, tc := range []struct {
		flag string
		want []string
	}{
		{"--list-js", AppJSFiles},
		{"--list-css", AppCSSFiles},
	} {
		cmd := exec.Command(shBin, demoScriptPath, tc.flag)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("sh scripts/demo.sh %s failed: %v\n%s", tc.flag, err, string(out))
		}
		got := parseLines(out)
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("scripts/demo.sh %s mismatch vs web/bundle.go:\n  got =%v\n  want=%v", tc.flag, got, tc.want)
		}
	}

	// 3. Verify scripts/demo.sh preserves non-ASCII order from bundle.go (proving it never re-sorts).
	syntheticManifest := filepath.Join(t.TempDir(), "bundle.go")
	syntheticContent := `package web

var AppJSFiles = []string{
	"js/z-first.js", // trailing comment should be ignored
	"js/06a-before-dash.js",
	"js/06-after-letter.js",
	"js/a-last.js",
}

var AppCSSFiles = []string{
	"css/08-first.css",
	"css/00-second.css",
}
`
	if err := os.WriteFile(syntheticManifest, []byte(syntheticContent), 0o600); err != nil {
		t.Fatalf("write synthetic manifest: %v", err)
	}
	for _, tc := range []struct {
		flag string
		want []string
	}{
		{"--list-js", []string{"js/z-first.js", "js/06a-before-dash.js", "js/06-after-letter.js", "js/a-last.js"}},
		{"--list-css", []string{"css/08-first.css", "css/00-second.css"}},
	} {
		cmd := exec.Command(shBin, demoScriptPath, tc.flag)
		cmd.Env = append(os.Environ(), "COLLIE_BUNDLE_MANIFEST="+syntheticManifest)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("synthetic manifest %s failed: %v\n%s", tc.flag, err, string(out))
		}
		got := parseLines(out)
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("scripts/demo.sh %s re-ordered synthetic manifest:\n  got =%v\n  want=%v", tc.flag, got, tc.want)
		}
	}

	// 4. Execute scripts/demo.sh into an isolated temp dir and verify docs/demo/{app.js,app.css}
	//    have zero drift and follow web/bundle.go order byte-for-byte.
	tmpOut := filepath.Join(t.TempDir(), "demo")
	buildCmd := exec.Command(shBin, demoScriptPath)
	buildCmd.Env = append(os.Environ(), "DEMO_OUT_DIR="+tmpOut)
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("DEMO_OUT_DIR=%s sh scripts/demo.sh failed: %v\n%s", tmpOut, err, string(out))
	}

	for _, rel := range []string{"app.js", "app.css"} {
		built, err := os.ReadFile(filepath.Join(tmpOut, rel))
		if err != nil {
			t.Fatalf("read built %s: %v", rel, err)
		}
		committed, err := os.ReadFile(filepath.Join(repoRoot, "docs", "demo", rel))
		if err != nil {
			t.Fatalf("read docs/demo/%s: %v", rel, err)
		}
		if !bytes.Equal(built, committed) {
			t.Fatalf("docs/demo/%s is out of sync with scripts/demo.sh (%d vs %d bytes); run `sh scripts/demo.sh`", rel, len(committed), len(built))
		}
	}

	builtCSS, err := os.ReadFile(filepath.Join(tmpOut, "app.css"))
	if err != nil {
		t.Fatalf("read built app.css: %v", err)
	}
	if !bytes.HasPrefix(builtCSS, AppCSS()) {
		t.Fatalf("demo app.css does not start with web.AppCSS() byte-for-byte")
	}

	// Verify demo app.js matches web.AppJS() after the documented relative-path rewrites.
	wantDemoJS := AppJS()
	for _, repl := range [][2]string{
		{`src="/icon.svg"`, `src="icon.svg"`},
		{`"/icon.svg"`, `"icon.svg"`},
		{`"/avatars/`, `"avatars/`},
		{`"/vendor/`, `"vendor/`},
		{`"/api/qr?text=`, `"demo-qr.png?text=`},
		{"`/api/qr?text=", "`demo-qr.png?text="},
	} {
		wantDemoJS = bytes.ReplaceAll(wantDemoJS, []byte(repl[0]), []byte(repl[1]))
	}
	builtJS, err := os.ReadFile(filepath.Join(tmpOut, "app.js"))
	if err != nil {
		t.Fatalf("read built app.js: %v", err)
	}
	if !bytes.Equal(builtJS, wantDemoJS) {
		t.Fatalf("demo app.js does not match web.AppJS() + demo path rewrites (%d vs %d bytes)", len(builtJS), len(wantDemoJS))
	}
}
