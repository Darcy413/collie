package collie

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/lihuanyu0w0/collie/web"
)

func readGzipBody(t *testing.T, raw []byte) string {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer zr.Close()
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("gzip read: %v", err)
	}
	return string(out)
}

func TestPerf1222P1FirstScreenBudgetConditionalCustomCSSAndVendorImmutable(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	srv := &Server{
		token:   "test-token",
		home:    t.TempDir(),
		dataDir: dataDir,
		web:     web.FS,
	}
	h := srv.Routes()

	// 1) GET / without custom.css: omits custom.css, quota.css, quota.js, and lazy chunks.
	reqIdxGz := httptest.NewRequest(http.MethodGet, "/", nil)
	reqIdxGz.Header.Set("Accept-Encoding", "gzip")
	recIdxGz := httptest.NewRecorder()
	h.ServeHTTP(recIdxGz, reqIdxGz)
	if recIdxGz.Code != http.StatusOK {
		t.Fatalf("GET / status=%d", recIdxGz.Code)
	}
	if recIdxGz.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("GET / expected gzip Content-Encoding, got %q", recIdxGz.Header().Get("Content-Encoding"))
	}
	etagAbsent := recIdxGz.Header().Get("ETag")
	if etagAbsent == "" {
		t.Fatalf("GET / missing ETag")
	}
	recIdxPlain := httptest.NewRecorder()
	h.ServeHTTP(recIdxPlain, httptest.NewRequest(http.MethodGet, "/", nil))
	etagAbsentPlain := recIdxPlain.Header().Get("ETag")
	if etagAbsentPlain == "" {
		t.Fatalf("plain GET / missing ETag")
	}
	html := readGzipBody(t, recIdxGz.Body.Bytes())
	for _, forbidden := range []string{"/custom.css", "/quota.css", "/quota.js", "/app-panels.js", "/app-thread.js", "/app-worker.js", "/app-viewer.js"} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("cold GET / must omit %q", forbidden)
		}
	}

	// Extract versioned first-screen URLs rendered by Server.
	reAsset := regexp.MustCompile(`(?:href|src)="(\/(?:app\.css|app\.js|icon\.svg)\?v=[a-z0-9]+)"`)
	matches := reAsset.FindAllStringSubmatch(html, -1)
	assetURLs := map[string]string{}
	for _, m := range matches {
		u := m[1]
		switch {
		case strings.HasPrefix(u, "/app.css?v="):
			assetURLs["app.css"] = u
		case strings.HasPrefix(u, "/app.js?v="):
			assetURLs["app.js"] = u
		case strings.HasPrefix(u, "/icon.svg?v="):
			assetURLs["icon.svg"] = u
		}
	}
	for _, k := range []string{"app.css", "app.js", "icon.svg"} {
		if assetURLs[k] == "" {
			t.Fatalf("GET / missing versioned URL for %s", k)
		}
	}
	ver := strings.SplitN(assetURLs["app.js"], "?v=", 2)[1]

	// Measure live HTTP gzipped wire size across all 5 first-screen files.
	wireBytes := map[string]int{
		"index.html": recIdxGz.Body.Len(),
	}
	for name, target := range map[string]string{
		"app.css":              assetURLs["app.css"],
		"app.js":               assetURLs["app.js"],
		"icon.svg":             assetURLs["icon.svg"],
		"manifest.webmanifest": "/manifest.webmanifest",
	} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status=%d", target, rec.Code)
		}
		wireBytes[name] = rec.Body.Len()
		if name != "manifest.webmanifest" {
			cc := rec.Header().Get("Cache-Control")
			if !strings.Contains(cc, "immutable") {
				t.Fatalf("GET %s Cache-Control=%q, want immutable", target, cc)
			}
		}
	}
	totalWire := 0
	for _, n := range wireBytes {
		totalWire += n
	}
	const maxWireBytes = 840 * 1024
	t.Logf("P1 live HTTP first-5 wire: total=%.2f KiB (index=%.2f app.css=%.2f app.js=%.2f icon=%.2f manifest=%.2f)",
		float64(totalWire)/1024,
		float64(wireBytes["index.html"])/1024,
		float64(wireBytes["app.css"])/1024,
		float64(wireBytes["app.js"])/1024,
		float64(wireBytes["icon.svg"])/1024,
		float64(wireBytes["manifest.webmanifest"])/1024,
	)
	if totalWire > maxWireBytes {
		t.Fatalf("live HTTP first-5 wire %.2f KiB exceeds 840.00 KiB budget", float64(totalWire)/1024)
	}

	// 2) Conditional SSR /custom.css injection & ETag invalidation.
	customPath := filepath.Join(dataDir, "custom.css")
	// Empty custom.css stays omitted.
	if err := os.WriteFile(customPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	recEmpty := httptest.NewRecorder()
	h.ServeHTTP(recEmpty, httptest.NewRequest(http.MethodGet, "/", nil))
	if strings.Contains(recEmpty.Body.String(), "/custom.css") {
		t.Fatalf("empty custom.css must still be omitted from GET /")
	}

	// Non-empty custom.css injects <link rel="stylesheet" href="/custom.css"> right before </head>.
	if err := os.WriteFile(customPath, []byte(":root{--accent:#0f766e}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	recPlain := httptest.NewRecorder()
	h.ServeHTTP(recPlain, httptest.NewRequest(http.MethodGet, "/", nil))
	if recPlain.Code != http.StatusOK {
		t.Fatalf("GET / with custom.css status=%d", recPlain.Code)
	}
	etagPresent := recPlain.Header().Get("ETag")
	if etagPresent == "" || etagPresent == etagAbsent {
		t.Fatalf("GET / ETag with custom.css=%q must differ from absent ETag=%q", etagPresent, etagAbsent)
	}
	if !strings.Contains(recPlain.Body.String(), `<link rel="stylesheet" href="/custom.css">`+"\n</head>") {
		t.Fatalf("GET / must inject /custom.css link right before </head>")
	}
	// Gzipped variant also carries the injected link and honors If-None-Match -> 304.
	reqCustomGz := httptest.NewRequest(http.MethodGet, "/", nil)
	reqCustomGz.Header.Set("Accept-Encoding", "gzip")
	recCustomGz := httptest.NewRecorder()
	h.ServeHTTP(recCustomGz, reqCustomGz)
	if !strings.Contains(readGzipBody(t, recCustomGz.Body.Bytes()), `href="/custom.css"`) {
		t.Fatalf("gzipped GET / missing injected /custom.css link")
	}
	req304 := httptest.NewRequest(http.MethodGet, "/", nil)
	req304.Header.Set("If-None-Match", etagPresent)
	rec304 := httptest.NewRecorder()
	h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("GET / with matching custom ETag status=%d, want 304", rec304.Code)
	}
	reqStale := httptest.NewRequest(http.MethodGet, "/", nil)
	reqStale.Header.Set("If-None-Match", etagAbsent)
	recStale := httptest.NewRecorder()
	h.ServeHTTP(recStale, reqStale)
	if recStale.Code != http.StatusOK {
		t.Fatalf("GET / with stale absent ETag status=%d, want 200", recStale.Code)
	}
	// Removing custom.css immediately drops the link again.
	if err := os.Remove(customPath); err != nil {
		t.Fatal(err)
	}
	recRemoved := httptest.NewRecorder()
	h.ServeHTTP(recRemoved, httptest.NewRequest(http.MethodGet, "/", nil))
	if strings.Contains(recRemoved.Body.String(), "/custom.css") {
		t.Fatalf("GET / after removing custom.css must omit /custom.css")
	}
	if recRemoved.Header().Get("ETag") != etagAbsentPlain {
		t.Fatalf("GET / after removing custom.css ETag=%q, want %q", recRemoved.Header().Get("ETag"), etagAbsentPlain)
	}
	reqRemovedGz := httptest.NewRequest(http.MethodGet, "/", nil)
	reqRemovedGz.Header.Set("Accept-Encoding", "gzip")
	recRemovedGz := httptest.NewRecorder()
	h.ServeHTTP(recRemovedGz, reqRemovedGz)
	if recRemovedGz.Header().Get("ETag") != etagAbsent {
		t.Fatalf("gzip GET / after removing custom.css ETag=%q, want %q", recRemovedGz.Header().Get("ETag"), etagAbsent)
	}

	// 3) P2-2: Versioned vendor xterm & katex assets hit immutable strong caching + 304.
	for _, vp := range []string{
		"/vendor/xterm.css?v=" + ver,
		"/vendor/xterm.js?v=" + ver,
		"/vendor/katex/katex.min.css?v=" + ver,
		"/vendor/katex/katex.min.js?v=" + ver,
		"/icon.svg?v=" + ver,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, vp, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status=%d, want 200", vp, rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
			t.Fatalf("GET %s Cache-Control=%q, want immutable", vp, cc)
		}
		etag := rec.Header().Get("ETag")
		if etag == "" {
			t.Fatalf("GET %s missing ETag", vp)
		}
		reqHit := httptest.NewRequest(http.MethodGet, vp, nil)
		reqHit.Header.Set("If-None-Match", etag)
		recHit := httptest.NewRecorder()
		h.ServeHTTP(recHit, reqHit)
		if recHit.Code != http.StatusNotModified {
			t.Fatalf("GET %s with If-None-Match status=%d, want 304", vp, recHit.Code)
		}
	}
}

func TestPerf1222P2FileImageETagCacheAndAuthBoundary(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	srv := &Server{
		token:   "secret-file-tok",
		home:    home,
		dataDir: t.TempDir(),
		web:     web.FS,
	}
	h := srv.Routes()

	imgPath := filepath.Join(home, "capture.png")
	imgV1 := makeLargeTestPNG(t, 960, 540, false)
	if err := os.WriteFile(imgPath, imgV1, 0o600); err != nil {
		t.Fatal(err)
	}
	txtPath := filepath.Join(home, "notes.txt")
	if err := os.WriteFile(txtPath, []byte("plain text note\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	authedGet := func(target, inm string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Authorization", "Bearer secret-file-tok")
		if inm != "" {
			req.Header.Set("If-None-Match", inm)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 1) Thumbnail ?as=image&w=720 emits ETag + private max-age=300 must-revalidate + 304.
	thumbURL720 := "/api/file?as=image&w=720&path=" + url.QueryEscape(imgPath)
	rThumb1 := authedGet(thumbURL720, "")
	if rThumb1.Code != http.StatusOK {
		t.Fatalf("thumb 720 status=%d body=%s", rThumb1.Code, rThumb1.Body.String())
	}
	thumbETag720 := rThumb1.Header().Get("ETag")
	if thumbETag720 == "" || !strings.HasPrefix(thumbETag720, `"`) {
		t.Fatalf("thumb 720 expected strong ETag, got %q", thumbETag720)
	}
	if cc := rThumb1.Header().Get("Cache-Control"); cc != fileImageCacheControl {
		t.Fatalf("thumb 720 Cache-Control=%q, want %q", cc, fileImageCacheControl)
	}

	rThumb304 := authedGet(thumbURL720, thumbETag720)
	if rThumb304.Code != http.StatusNotModified {
		t.Fatalf("thumb 720 If-None-Match status=%d, want 304", rThumb304.Code)
	}
	if rThumb304.Body.Len() != 0 {
		t.Fatalf("thumb 720 304 body len=%d, want 0", rThumb304.Body.Len())
	}
	if rThumb304.Header().Get("ETag") != thumbETag720 || rThumb304.Header().Get("Cache-Control") != fileImageCacheControl {
		t.Fatalf("thumb 720 304 headers ETag=%q CC=%q", rThumb304.Header().Get("ETag"), rThumb304.Header().Get("Cache-Control"))
	}

	// Distinct width variant gets distinct ETag (no cache collision).
	rThumb320 := authedGet("/api/file?as=image&w=320&path="+url.QueryEscape(imgPath), "")
	if rThumb320.Code != http.StatusOK {
		t.Fatalf("thumb 320 status=%d", rThumb320.Code)
	}
	if rThumb320.Header().Get("ETag") == thumbETag720 {
		t.Fatalf("thumb w=320 and w=720 must not share identical ETag %q", thumbETag720)
	}

	// 2) Original ?as=image emits distinct ETag + private max-age=300 must-revalidate + 304.
	origURL := "/api/file?as=image&path=" + url.QueryEscape(imgPath)
	rOrig1 := authedGet(origURL, "")
	if rOrig1.Code != http.StatusOK {
		t.Fatalf("orig image status=%d", rOrig1.Code)
	}
	origETag := rOrig1.Header().Get("ETag")
	if origETag == "" || origETag == thumbETag720 {
		t.Fatalf("orig image ETag=%q must be non-empty and distinct from thumb ETag=%q", origETag, thumbETag720)
	}
	if cc := rOrig1.Header().Get("Cache-Control"); cc != fileImageCacheControl {
		t.Fatalf("orig image Cache-Control=%q, want %q", cc, fileImageCacheControl)
	}
	if !bytes.Equal(rOrig1.Body.Bytes(), imgV1) {
		t.Fatalf("orig image body mismatch")
	}
	rOrig304 := authedGet(origURL, origETag)
	if rOrig304.Code != http.StatusNotModified || rOrig304.Body.Len() != 0 {
		t.Fatalf("orig image If-None-Match status=%d bodyLen=%d, want 304/0", rOrig304.Code, rOrig304.Body.Len())
	}

	// 3) Strict auth boundary: unauthenticated requests MUST get 401 even with valid If-None-Match.
	for _, tc := range []struct {
		name, target, inm string
	}{
		{"thumb-no-auth", thumbURL720, thumbETag720},
		{"orig-no-auth", origURL, origETag},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		req.Header.Set("If-None-Match", tc.inm)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s with valid If-None-Match status=%d, want 401", tc.name, rec.Code)
		}
	}

	// 4) Modifying file invalidates both original and thumbnail ETags.
	imgV2 := makeLargeTestPNG(t, 800, 500, true)
	if err := os.WriteFile(imgPath, imgV2, 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(5 * time.Second)
	if err := os.Chtimes(imgPath, future, future); err != nil {
		t.Fatal(err)
	}
	rOrigV2 := authedGet(origURL, origETag)
	if rOrigV2.Code != http.StatusOK || rOrigV2.Header().Get("ETag") == origETag || !bytes.Equal(rOrigV2.Body.Bytes(), imgV2) {
		t.Fatalf("modified orig image should return 200 with fresh ETag & bytes (code=%d etag=%q)", rOrigV2.Code, rOrigV2.Header().Get("ETag"))
	}
	rThumbV2 := authedGet(thumbURL720, thumbETag720)
	if rThumbV2.Code != http.StatusOK || rThumbV2.Header().Get("ETag") == thumbETag720 {
		t.Fatalf("modified thumb 720 should return 200 with fresh ETag (code=%d etag=%q)", rThumbV2.Code, rThumbV2.Header().Get("ETag"))
	}

	// 5) Non-image /api/file endpoints preserve strict Cache-Control: no-store.
	rTxt := authedGet("/api/file?path="+url.QueryEscape(txtPath), "")
	if rTxt.Code != http.StatusOK || rTxt.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("text /api/file code=%d CC=%q, want 200 / no-store", rTxt.Code, rTxt.Header().Get("Cache-Control"))
	}
	rDl := authedGet("/api/file?download=1&path="+url.QueryEscape(imgPath), "")
	if rDl.Code != http.StatusOK || rDl.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("download /api/file code=%d CC=%q, want 200 / no-store", rDl.Code, rDl.Header().Get("Cache-Control"))
	}
}

func TestPerf1222P3SuperAndSSESlimEndedWorkerIndex(t *testing.T) {
	t.Parallel()

	sp, _, call := newPendingTestEnv(t)
	now := time.Date(2026, 12, 22, 14, 15, 0, 0, time.UTC)
	sp.nowFn = func() time.Time { return now }

	type legacyEndedIndexEntry struct {
		Name       string    `json:"name"`
		Label      string    `json:"label,omitempty"`
		Kind       string    `json:"kind,omitempty"`
		Status     string    `json:"status,omitempty"`
		Ended      bool      `json:"ended"`
		Machine    string    `json:"machine,omitempty"`
		Session    string    `json:"session,omitempty"`
		SessionKey string    `json:"session_key,omitempty"`
		Cwd        string    `json:"cwd,omitempty"`
		CreatedAt  time.Time `json:"created_at,omitempty"`
		EndedAt    time.Time `json:"ended_at,omitempty"`
	}

	const recentEnded = superDefaultEndedWorkersCap
	const omittedEnded = 236 // matches the 12-22 baseline ended_worker_index count
	const totalEnded = recentEnded + omittedEnded
	legacyOmitted := make([]legacyEndedIndexEntry, 0, omittedEnded)

	sp.mu.Lock()
	for i := 1; i <= 4; i++ {
		name := fmt.Sprintf("wk-live-%02d", i)
		sp.st.Workers[name] = &Worker{
			Name:      name,
			Label:     fmt.Sprintf("Live task %02d", i),
			Kind:      "claude",
			Cwd:       "/workspace/repo",
			Status:    "working",
			CreatedAt: now.Add(-time.Duration(i*3) * time.Minute),
			Thread:    mainThread,
		}
	}
	for i := 1; i <= totalEnded; i++ {
		name := fmt.Sprintf("wk-done-%03d", i)
		age := time.Duration(i) * time.Minute
		created := now.Add(-age - 8*time.Minute)
		ended := now.Add(-age)
		sess := fmt.Sprintf("sess-uuid-%03d-abcdef123456", i)
		w := &Worker{
			Name:      name,
			Label:     fmt.Sprintf("Completed task %03d summary label", i),
			Kind:      "codex",
			Status:    "done",
			Ended:     true,
			Stopped:   true,
			Machine:   "devbox-a",
			Session:   sess,
			Cwd:       "/workspace/project/service/module",
			CreatedAt: created,
			EndedAt:   ended,
			ReportAt:  ended,
			Thread:    mainThread,
		}
		sp.st.Workers[name] = w
		if i > recentEnded {
			sk, _ := json.Marshal([3]string{"", w.Machine, w.Session})
			legacyOmitted = append(legacyOmitted, legacyEndedIndexEntry{
				Name:       w.Name,
				Label:      w.Label,
				Kind:       w.Kind,
				Status:     w.Status,
				Ended:      true,
				Machine:    w.Machine,
				Session:    w.Session,
				SessionKey: string(sk),
				Cwd:        w.Cwd,
				CreatedAt:  w.CreatedAt,
				EndedAt:    w.EndedAt,
			})
		}
	}
	sp.mu.Unlock()

	// 1) Default GET /api/super: slim entries, Unix seconds, capped at 120.
	defRec := call(http.MethodGet, "/api/super", nil)
	if defRec.Code != http.StatusOK {
		t.Fatalf("GET /api/super status=%d", defRec.Code)
	}
	var rawObj map[string]json.RawMessage
	if err := json.Unmarshal(defRec.Body.Bytes(), &rawObj); err != nil {
		t.Fatalf("unmarshal raw /api/super: %v", err)
	}
	var rawIdx []map[string]any
	if err := json.Unmarshal(rawObj["ended_worker_index"], &rawIdx); err != nil {
		t.Fatalf("unmarshal ended_worker_index: %v", err)
	}
	if len(rawIdx) != superDefaultEndedWorkerIndexCap {
		t.Fatalf("default ended_worker_index len=%d, want %d", len(rawIdx), superDefaultEndedWorkerIndexCap)
	}
	for i, entry := range rawIdx {
		if _, hasEnded := entry["ended"]; hasEnded {
			t.Fatalf("ended_worker_index[%d] must omit redundant 'ended' key", i)
		}
		if _, hasSK := entry["session_key"]; hasSK {
			t.Fatalf("ended_worker_index[%d] must omit redundant 'session_key' key", i)
		}
		for _, tsKey := range []string{"created_at", "ended_at"} {
			v, ok := entry[tsKey].(float64)
			if !ok || v <= 0 || v != math.Trunc(v) {
				t.Fatalf("ended_worker_index[%d].%s=%#v, want positive integer Unix seconds", i, tsKey, entry[tsKey])
			}
		}
	}

	var defView superView
	if err := json.Unmarshal(defRec.Body.Bytes(), &defView); err != nil {
		t.Fatalf("unmarshal superView: %v", err)
	}
	if defView.EndedWorkersTotal != totalEnded {
		t.Fatalf("ended_workers_total=%d, want %d", defView.EndedWorkersTotal, totalEnded)
	}
	if defView.EndedWorkersOmitted != omittedEnded {
		t.Fatalf("ended_workers_omitted=%d, want %d", defView.EndedWorkersOmitted, omittedEnded)
	}
	// Newest-first ordering preserved: wk-done-016 (first omitted) .. wk-done-135 (120th omitted).
	wantFirst := fmt.Sprintf("wk-done-%03d", recentEnded+1)
	wantLast := fmt.Sprintf("wk-done-%03d", recentEnded+superDefaultEndedWorkerIndexCap)
	if defView.EndedWorkerIndex[0].Name != wantFirst || defView.EndedWorkerIndex[superDefaultEndedWorkerIndexCap-1].Name != wantLast {
		t.Fatalf("unexpected ordering: first=%q (want %q) last=%q (want %q)", defView.EndedWorkerIndex[0].Name, wantFirst, defView.EndedWorkerIndex[len(defView.EndedWorkerIndex)-1].Name, wantLast)
	}
	if defView.EndedWorkerIndex[0].EndedAt != now.Add(-time.Duration(recentEnded+1)*time.Minute).Unix() {
		t.Fatalf("EndedAt=%d, want %d", defView.EndedWorkerIndex[0].EndedAt, now.Add(-time.Duration(recentEnded+1)*time.Minute).Unix())
	}

	// 2) SSE frame 1 snapshot uses identical slim representation and 120-entry cap.
	sseSnap := sp.s.superStateWithLive(nil)
	if len(sseSnap.EndedWorkerIndex) != superDefaultEndedWorkerIndexCap {
		t.Fatalf("SSE ended_worker_index len=%d, want %d", len(sseSnap.EndedWorkerIndex), superDefaultEndedWorkerIndexCap)
	}

	// 3) ?workers=all returns all 4 live + 251 ended workers un-truncated.
	allRec := call(http.MethodGet, "/api/super?workers=all", nil)
	if allRec.Code != http.StatusOK {
		t.Fatalf("GET /api/super?workers=all status=%d", allRec.Code)
	}
	var allView superView
	if err := json.Unmarshal(allRec.Body.Bytes(), &allView); err != nil {
		t.Fatalf("unmarshal ?workers=all: %v", err)
	}
	if len(allView.Workers) != 4+totalEnded {
		t.Fatalf("?workers=all workers len=%d, want %d", len(allView.Workers), 4+totalEnded)
	}
	if len(allView.EndedWorkerIndex) != 0 {
		t.Fatalf("?workers=all must omit ended_worker_index, got len=%d", len(allView.EndedWorkerIndex))
	}

	// Measure concrete P3 byte reduction vs 236-entry legacy schema.
	legacyBytes, _ := json.Marshal(legacyOmitted)
	slimBytes := rawObj["ended_worker_index"]
	rawPct := float64(len(legacyBytes)-len(slimBytes)) * 100 / float64(len(legacyBytes))
	gzLegacy := gzipByteLen(legacyBytes)
	gzSlim := gzipByteLen(slimBytes)
	gzPct := float64(gzLegacy-gzSlim) * 100 / float64(gzLegacy)
	t.Logf("P3 ended_worker_index (236 legacy -> 120 slim): raw %dB -> %dB (-%.1f%%), gzip %dB -> %dB (-%.1f%%)",
		len(legacyBytes), len(slimBytes), rawPct, gzLegacy, gzSlim, gzPct)
	if rawPct < 60.0 {
		t.Fatalf("expected >=60%% raw reduction on ended_worker_index, got %.1f%%", rawPct)
	}
}

func TestPerf1222FrontendLazyBundlesCacheAndP3CompatJS(t *testing.T) {
	t.Parallel()
	requireNode(t)
	root := filepath.Join("..", "..")

	script := `
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const assert = require("node:assert/strict");

const rootDir = process.argv[1];
const bundle = require(path.resolve(rootDir, "scripts/web-bundle.cjs"));
const appSrc = bundle.readWebAppJS(rootDir);
const workerSrc = bundle.readWebAppWorkerJS(rootDir);
const viewerSrc = bundle.readWebAppViewerJS(rootDir);
const i18nSrc = fs.readFileSync(path.join(rootDir, "web/i18n.js"), "utf8");

function makeClassList(el) {
  const set = new Set();
  return {
    add(...cs) { cs.forEach((c) => c && set.add(c)); el._cls = [...set].join(" "); },
    remove(...cs) { cs.forEach((c) => set.delete(c)); el._cls = [...set].join(" "); },
    toggle(c, f) { const on = f === undefined ? !set.has(c) : !!f; if (on) set.add(c); else set.delete(c); el._cls = [...set].join(" "); return on; },
    contains(c) { return set.has(c); },
  };
}
function makeEl(id = "", tagName = "DIV") {
  const attrs = new Map(), listeners = new Map(), styles = new Map();
  const el = {
    id, tagName, localName: tagName.toLowerCase(), nodeType: 1,
    hidden: false, inert: false, disabled: false, open: false, value: "",
    textContent: "", innerHTML: "", className: "", title: "", href: "", src: "",
    scrollTop: 0, scrollHeight: 500, clientHeight: 500, scrollWidth: 400, clientWidth: 400,
    isConnected: true, children: [], dataset: {},
    style: {
      setProperty(k, v) { styles.set(k, String(v)); },
      getPropertyValue(k) { return styles.get(k) || ""; },
      removeProperty(k) { styles.delete(k); },
    },
    setAttribute(k, v) { attrs.set(k, String(v)); if (k === "href") el.href = String(v); if (k === "src") el.src = String(v); },
    getAttribute(k) { return attrs.has(k) ? attrs.get(k) : (k === "href" ? el.href || null : k === "src" ? el.src || null : null); },
    removeAttribute(k) { attrs.delete(k); },
    hasAttribute(k) { return attrs.has(k); },
    addEventListener(t, fn) { if (!listeners.has(t)) listeners.set(t, []); listeners.get(t).push(fn); },
    removeEventListener() {},
    dispatch(t, ev = {}) { for (const fn of [...(listeners.get(t) || [])]) fn({ type: t, target: el, preventDefault() {}, stopPropagation() {}, ...ev }); },
    querySelector: (sel) => (sel === ".in-active-thread" || sel === ".thread-skel" ? null : getEl(id + ":" + sel)),
    querySelectorAll: () => [],
    closest: () => null,
    contains: (n) => n === el,
    matches: () => false,
    focus() {}, blur() {}, remove() {
      if (el.parentNode && Array.isArray(el.parentNode.children)) {
        const idx = el.parentNode.children.indexOf(el);
        if (idx >= 0) el.parentNode.children.splice(idx, 1);
      }
      el.parentNode = null;
    },
    appendChild(c) { c.parentNode = el; el.children.push(c); return c; },
    insertBefore(n, ref) {
      n.parentNode = el;
      const idx = ref ? el.children.indexOf(ref) : -1;
      if (idx >= 0) el.children.splice(idx, 0, n); else el.children.push(n);
      return n;
    },
    append(...ns) { for (const n of ns) if (n && typeof n === "object") el.appendChild(n); },
    getBoundingClientRect: () => ({ top: 0, left: 0, right: 400, bottom: 400, width: 400, height: 400 }),
  };
  el.classList = makeClassList(el);
  return el;
}

const bySel = new Map();
const getEl = (sel) => {
  if (!bySel.has(sel)) bySel.set(sel, makeEl(sel.replace(/^#/, "")));
  return bySel.get(sel);
};

// Head starts with versioned <link rel="icon">, versioned app.css/app.js, and optional /custom.css link.
const head = makeEl("head", "HEAD");
const iconLink = makeEl("", "LINK");
iconLink.setAttribute("rel", "icon");
iconLink.setAttribute("href", "/icon.svg?v=testhash123");
const appCssLink = makeEl("", "LINK");
appCssLink.setAttribute("rel", "stylesheet");
appCssLink.setAttribute("href", "/app.css?v=testhash123");
const appScriptEl = makeEl("", "SCRIPT");
appScriptEl.setAttribute("src", "/app.js?v=testhash123");
const customCssLink = makeEl("", "LINK");
customCssLink.setAttribute("rel", "stylesheet");
customCssLink.setAttribute("href", "/custom.css");
head.appendChild(iconLink);
head.appendChild(appCssLink);
head.appendChild(appScriptEl);
head.appendChild(customCssLink);

const headAdded = [];
const origAppend = head.appendChild.bind(head);
const origInsertBefore = head.insertBefore.bind(head);
head.appendChild = (node) => { headAdded.push(node); return origAppend(node); };
head.insertBefore = (node, ref) => { headAdded.push(node); return origInsertBefore(node, ref); };

let nowMs = 10000;
let transcriptFetches = 0;
let toasts = [];
const quotaEvents = [];
const quotaOpens = [];

const doc = {
  head,
  documentElement: makeEl("html", "HTML"),
  body: makeEl("body", "BODY"),
  hidden: false,
  visibilityState: "visible",
  hasFocus: () => true,
  createElement: (tag) => makeEl("", tag.toUpperCase()),
  getElementById: (id) => getEl("#" + id),
  querySelector: (sel) => {
    if (sel === 'link[rel="icon"]' || sel === 'link[rel~="icon"]' || sel.includes('link[rel="icon"]')) return iconLink;
    if (sel.includes('href*="custom.css"') || sel.includes('href="/custom.css"')) return customCssLink;
    if (sel.includes('href*="app.css"')) return appCssLink;
    if (sel.includes('href*="quota.css"') || sel.includes("data-quota-css")) {
      return head.children.find((n) => n.tagName === "LINK" && (n.dataset?.quotaCss === "1" || String(n.href || "").includes("quota.css"))) || null;
    }
    if (sel.includes('script[src*="app.js"]') || sel.includes('src*="app.js"')) return appScriptEl;
    if (sel.startsWith('link[data-lazy-css="')) {
      const key = sel.slice('link[data-lazy-css="'.length, -2);
      return headAdded.find((n) => n.tagName === "LINK" && n.dataset.lazyCss === key) || null;
    }
    if (sel.startsWith('script[data-lazy-js="')) {
      const key = sel.slice('script[data-lazy-js="'.length, -2);
      return headAdded.find((n) => n.tagName === "SCRIPT" && n.dataset.lazyJs === key) || null;
    }
    if (sel === "dialog[open]") return null;
    return getEl(sel);
  },
  querySelectorAll: (sel) => {
    if (sel.includes("script[src]")) return [appScriptEl];
    if (sel.includes("link[href]")) return [iconLink, appCssLink, customCssLink];
    return [];
  },
  addEventListener() {}, removeEventListener() {},
};

const ctx = {
  console, Math, JSON, Set, Map, WeakMap, WeakSet, Array, Object, String, Number, Boolean, RegExp, Error, Promise, URL, URLSearchParams,
  Date: Object.assign(function(...a) { return a.length ? new Date(...a) : new Date(nowMs); }, { now: () => nowMs, parse: Date.parse, UTC: Date.UTC }),
  document: doc,
  location: { hash: "#/collie", origin: "http://127.0.0.1:7788", pathname: "/", search: "", href: "http://127.0.0.1:7788/#/collie" },
  history: { state: {}, replaceState() {}, pushState() {}, back() {} },
  navigator: { userAgent: "NodeTest", language: "zh-CN", languages: ["zh-CN"] },
  localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  sessionStorage: { getItem: () => null, setItem() {}, removeItem() {} },
  matchMedia: () => ({ matches: false, addEventListener() {} }),
  getComputedStyle: () => ({ getPropertyValue: () => "" }),
  performance: { now: () => nowMs },
  requestAnimationFrame: (fn) => { fn(nowMs); return 1; },
  cancelAnimationFrame() {},
  setTimeout: (fn) => { fn(); return 1; },
  clearTimeout() {},
  setInterval: () => 1,
  clearInterval() {},
  queueMicrotask,
  addEventListener() {}, removeEventListener() {}, dispatchEvent() {},
  Event: class { constructor(t) { this.type = t; } },
  CustomEvent: class { constructor(t, d) { this.type = t; this.detail = d?.detail; } },
  EventSource: class { addEventListener() {} close() {} },
  ResizeObserver: class { observe() {} disconnect() {} },
  IntersectionObserver: class { observe() {} unobserve() {} disconnect() {} },
  MutationObserver: class { observe() {} disconnect() {} },
  Notification: class { static permission = "granted"; constructor(t, o) { this.title = t; this.opts = o; } },
  CSS: { escape: (s) => String(s), supports: () => true },
  HTMLElement: { prototype: {} },
  HTMLDialogElement: { prototype: {} },
  innerWidth: 1440, innerHeight: 900,
  fetch: async (u) => {
    const s = String(u);
    if (s.includes("/api/transcript")) {
      transcriptFetches++;
      return {
        ok: true, status: 200,
        headers: { get: () => "application/json" },
        json: async () => ({ messages: [{ kind: "user", text: "hi" }, { kind: "assistant", text: "ok" }], earlier: 0 }),
        text: async () => JSON.stringify({ messages: [{ kind: "user", text: "hi" }, { kind: "assistant", text: "ok" }], earlier: 0 }),
      };
    }
    return { ok: true, status: 200, headers: { get: () => "application/json" }, json: async () => ({ ok: true }), text: async () => "{}" };
  },
};
ctx.window = ctx; ctx.self = ctx; ctx.globalThis = ctx;
vm.createContext(ctx);
vm.runInContext(i18nSrc, ctx, { filename: "web/i18n.js" });

const marker = "  boot();\n})();";
assert.ok(appSrc.includes(marker), "boot marker present");
const expose = [
  "  const __origToast = toast;",
  "  toast = (m, t) => { globalThis.__toasts.push({ m, t }); return __origToast(m, t); };",
  "  globalThis.__T = {",
  "    COLLIE_ICON_SRC, COLLIE_DEFAULT_ICON_HTML, GLYPHS,",
  "    collieAvatarSrc, collieAvatarImgHTML, identityPreviewImgHTML,",
  "    ensureXterm, ensureKaTeX,",
  "    openWorkerDrawer, closeWorkerDrawer, openLightbox, openFile, openWideFile, closeFilePane, closeLightbox,",
  "    handleQuotaSSEEvent, openQuotaPopover, ensureQuotaLoaded,",
  "    mountAppWorkerIfRegistered, mountAppViewerIfRegistered,",
  "    setSup: (s) => { sup = normSup(s); },",
  "    setState: (s) => { state = s; },",
  "    allKnownWorkers,",
  "  };",
  "})();",
].join("\n");
ctx.__toasts = toasts;
vm.runInContext(appSrc.replace(marker, expose), ctx, { filename: "web/app.js" });
const T = ctx.__T;

const flush = async () => { for (let i = 0; i < 6; i++) await new Promise((r) => setImmediate(r)); };

(async () => {
  // ── 1) P1 cold boot: zero lazy scripts or stylesheets injected ──
  const coldAssets = headAdded.filter((n) => n.tagName === "SCRIPT" || n.tagName === "LINK");
  assert.deepEqual(coldAssets, [], "cold boot must inject ZERO lazy scripts or stylesheets");

  // ── 2) P2-1: Unified versioned /icon.svg across all avatar/icon helpers ──
  assert.equal(T.COLLIE_ICON_SRC, "/icon.svg?v=testhash123", "COLLIE_ICON_SRC must carry ?v= build hash");
  assert.ok(T.COLLIE_DEFAULT_ICON_HTML.includes('src="/icon.svg?v=testhash123"'), "COLLIE_DEFAULT_ICON_HTML uses versioned icon");
  assert.ok(T.GLYPHS.collie.includes('src="/icon.svg?v=testhash123"'), "GLYPHS.collie uses versioned icon");
  assert.equal(T.collieAvatarSrc(), "/icon.svg?v=testhash123", "collieAvatarSrc() defaults to versioned icon");
  assert.ok(T.collieAvatarImgHTML().includes('src="/icon.svg?v=testhash123"'), "collieAvatarImgHTML() uses versioned icon");
  assert.ok(T.identityPreviewImgHTML().includes('src="/icon.svg?v=testhash123"'), "identityPreviewImgHTML() uses versioned icon");

  // ── 3) P2-2: Lazy vendor xterm & katex assets carry ?v=<hash> ──
  const xtermP = T.ensureXterm();
  const katexP = T.ensureKaTeX();
  const addedHrefs = headAdded.filter((n) => n.tagName === "LINK").map((n) => n.href);
  const addedSrcs = headAdded.filter((n) => n.tagName === "SCRIPT").map((n) => n.src);
  assert.ok(addedHrefs.includes("/vendor/xterm.css?v=testhash123"), "xterm.css must include ?v= hash");
  assert.ok(addedSrcs.includes("/vendor/xterm.js?v=testhash123"), "xterm.js must include ?v= hash");
  assert.ok(addedHrefs.includes("/vendor/katex/katex.min.css?v=testhash123"), "katex.min.css must include ?v= hash");
  assert.ok(addedSrcs.includes("/vendor/katex/katex.min.js?v=testhash123"), "katex.min.js must include ?v= hash");
  // Settle promises cleanly so nothing leaks.
  for (const n of headAdded) {
    if (n.tagName === "SCRIPT") {
      if (n.src.includes("xterm")) ctx.Terminal = class {};
      if (n.src.includes("katex")) ctx.katex = { renderToString: () => "<span/>" };
      n.onload?.();
    }
  }
  await Promise.all([xtermP, katexP]);

  // ── 4) P1-C: Quota SSE buffers silently; quota.css error + SSE race + retry + concurrent open dedupe ──
  const beforeQuotaLen = headAdded.length;
  let quotaInitCalls = 0;
  T.handleQuotaSSEEvent({ updated_at: "2026-12-22T14:00:00Z", agents: [{ kind: "claude", pct: 42 }] });
  assert.equal(headAdded.length, beforeQuotaLen, "SSE quota event alone must NOT trigger lazy quota download");

  const qFailP = T.openQuotaPopover(getEl("#nav-quota"));
  const qCssFail = head.children.find((n) => n.tagName === "LINK" && n.href.includes("/quota.css"));
  const qJsFirst = head.children.find((n) => n.tagName === "SCRIPT" && n.src.includes("/quota.js"));
  assert.ok(qCssFail && qCssFail.href === "/quota.css?v=testhash123", "quota.css must lazy-load with ?v= hash, got " + (qCssFail && qCssFail.href));
  assert.ok(qJsFirst && qJsFirst.src === "/quota.js?v=testhash123", "quota.js must lazy-load with ?v= hash, got " + (qJsFirst && qJsFirst.src));
  assert.ok(head.children.indexOf(qCssFail) < head.children.indexOf(customCssLink), "quota.css must be inserted BEFORE custom.css so user overrides win");
  // Simulate quota.js loading BEFORE quota.css and an SSE event arriving mid-flight before quota.css fails:
  ctx.__collieQuota = {
    init() { quotaInitCalls++; },
    onEvent(ev) { quotaEvents.push(ev); },
    open(anchor) { quotaOpens.push(anchor); },
  };
  qJsFirst.dispatch("load");
  T.handleQuotaSSEEvent({ updated_at: "2026-12-22T14:01:00Z", agents: [{ kind: "claude", pct: 39 }] });
  assert.equal(quotaInitCalls, 0, "SSE event before quota.css ready must NOT prematurely init quota");
  qCssFail.dispatch("error");
  assert.equal(await qFailP, false, "quota.css load failure must resolve openQuotaPopover to false");
  assert.equal(quotaInitCalls, 0, "failed quota.css must NOT leave quota initialized");

  // Retry with concurrent clicks coalesces to single init() + single open() and replays latest SSE event.
  const qRetry1 = T.openQuotaPopover(getEl("#nav-quota"));
  const qRetry2 = T.openQuotaPopover(getEl("#rail-quota"));
  const qCssOk = head.children.find((n) => n.tagName === "LINK" && n.href.includes("/quota.css"));
  assert.ok(qCssOk && qCssOk !== qCssFail, "retry must append a fresh quota.css <link>");
  assert.ok(head.children.indexOf(qCssOk) < head.children.indexOf(customCssLink), "retried quota.css must still precede custom.css");
  qCssOk.dispatch("load");
  const [qRes1, qRes2] = await Promise.all([qRetry1, qRetry2]);
  assert.equal(qRes1, false, "superseded concurrent openQuotaPopover must not double-open");
  assert.equal(qRes2, true, "latest concurrent openQuotaPopover opens once");
  assert.equal(quotaInitCalls, 1, "quota init() must execute exactly once");
  assert.equal(quotaEvents.length, 1, "latest buffered SSE quota event must replay upon lazy quota init");
  assert.equal(quotaEvents[0].agents[0].pct, 39, "replayed SSE payload must match latest buffered event");
  assert.equal(quotaOpens.length, 1, "openQuotaPopover must open popover once");

  // ── 5) P1-A: Lazy app-worker.js & app-viewer.js (dedupe, error retry, cross-drawer cancel, lightbox/file isolation) ──
  const wFailP = T.openWorkerDrawer({ worker: "wk-fail" });
  const wScriptFail = headAdded.find((n) => n.tagName === "SCRIPT" && n.src.includes("app-worker.js"));
  assert.ok(wScriptFail && wScriptFail.src === "/app-worker.js?v=testhash123", "app-worker.js must lazy-load with ?v= hash");
  wScriptFail.onerror?.();
  wScriptFail.dispatch("error");
  assert.equal(await wFailP, false, "failed app-worker.js load resolves false cleanly");
  assert.ok(toasts.some((x) => x.t === "attn"), "failed app-worker.js load notifies user via toast");

  // Cross-drawer race: openWorkerDrawer followed by openFile before app-worker.js resolves cancels stale worker open.
  const wStaleP = T.openWorkerDrawer({ worker: "wk-stale" });
  const vCancelP = T.openFile("/tmp/cancel.md");
  // Also trigger a concurrent lightbox open while app-viewer.js is in flight, then closeFilePane():
  // closeFilePane() must cancel pending openFile WITHOUT cancelling pending openLightbox!
  const lbCalls = [];
  const lbP = T.openLightbox([{ path: "/tmp/pic.png" }], 0);
  const vScript = headAdded.find((n) => n.tagName === "SCRIPT" && n.src.includes("app-viewer.js"));
  assert.ok(vScript && vScript.src === "/app-viewer.js?v=testhash123", "app-viewer.js must lazy-load with ?v= hash");
  T.closeFilePane();
  const wideArgsSeen = [];
  vm.runInContext(
    viewerSrc
      .replace("function openLightbox(items, index = 0) {", "function openLightbox(items, index = 0) { globalThis.__lbCalls.push({ items, index }); return true;")
      .replace("async function openWideFile(rawQuery, restore = null) {", "async function openWideFile(rawQuery, restore = null) { globalThis.__wideArgs.push([rawQuery, restore]); return;"),
    Object.assign(ctx, { __lbCalls: lbCalls, __wideArgs: wideArgsSeen }),
    { filename: "web/app-viewer.js" }
  );
  vScript.onload?.();
  vScript.dispatch("load");
  assert.equal(await vCancelP, false, "closing file pane before app-viewer.js resolves cancels stale openFile");
  assert.equal(await lbP, true, "closeFilePane must NOT cancel concurrent pending openLightbox");
  assert.equal(lbCalls.length, 1, "pending openLightbox still executes cleanly");

  // Verify openWideFile preserves exact 1-arg / 2-arg signature (restore defaults to null, never empty string).
  await T.openWideFile("path=%2Ftmp%2Fdoc.md");
  assert.equal(wideArgsSeen.length, 1, "openWideFile must invoke viewer handler");
  assert.equal(wideArgsSeen[0][0], "path=%2Ftmp%2Fdoc.md", "1-arg openWideFile passes rawQuery verbatim");
  assert.equal(wideArgsSeen[0][1], null, "1-arg openWideFile must keep restore=null");

  // Retry worker load succeeds and dedupes concurrent calls; earlier wStaleP was cancelled by openFile.
  const wP1 = T.openWorkerDrawer({ worker: "wk-ok" });
  const wP2 = T.openWorkerDrawer({ worker: "wk-ok" });
  const wScripts = headAdded.filter((n) => n.tagName === "SCRIPT" && n.src.includes("app-worker.js"));
  assert.equal(wScripts.length, 2, "concurrent openWorkerDrawer calls must dedupe to a single retry script tag");
  vm.runInContext(
    workerSrc.replace(
      "  return __workerExport;\n};",
      "  Object.assign(globalThis.__T, { fetchWdTranscript, prefetchWdHistory, WD_HISTORY_FRESH_MS });\n  return __workerExport;\n};"
    ),
    ctx,
    { filename: "web/app-worker.js" }
  );
  wScripts[1].onload?.();
  wScripts[1].dispatch("load");
  assert.equal(await wStaleP, false, "openFile must cancel earlier pending openWorkerDrawer");
  await Promise.all([wP1, wP2]);
  assert.equal(typeof T.fetchWdTranscript, "function", "app-worker.js mounted seamlessly on retry");

  // ── 6) P2-4: fetchWdTranscript 3-second wdHistoryFetchedAt short-circuit + worker switch isolation ──
  assert.equal(T.WD_HISTORY_FRESH_MS, 3000, "WD_HISTORY_FRESH_MS must be 3000ms");
  const target = { kind: "codex", session: "sess-p2-4", machine: "", cwd: "/tmp/repo" };
  const targetOther = { kind: "codex", session: "sess-other", machine: "", cwd: "/tmp/repo" };
  transcriptFetches = 0;
  T.prefetchWdHistory(target);
  await flush();
  assert.equal(transcriptFetches, 1, "prefetchWdHistory triggers initial transcript fetch");

  // Immediate click (+500ms < 3000ms) short-circuits with 0 extra network requests.
  nowMs += 500;
  const cachedRes = await T.fetchWdTranscript(target);
  assert.equal(transcriptFetches, 1, "click within 3s after prefetch MUST NOT double-fetch /api/transcript");
  assert.equal(cachedRes.cached, true, "short-circuited result marks cached=true");
  assert.equal(cachedRes.messages.length, 2, "short-circuited result returns cached messages");

  // Switching to a different worker within 3s must NOT return the previous worker's cache.
  const otherRes = await T.fetchWdTranscript(targetOther);
  assert.equal(transcriptFetches, 2, "switching to a different worker must fetch its own transcript");
  assert.notEqual(otherRes.cached, true, "fresh worker fetch is not marked cached");

  // Explicit { force: true } bypasses 3s window.
  await T.fetchWdTranscript(target, { force: true });
  assert.equal(transcriptFetches, 3, "force:true must bypass 3s short-circuit");

  // After >= 3000ms, normal fetch refreshes from server.
  nowMs += 3100;
  await T.fetchWdTranscript(target);
  assert.equal(transcriptFetches, 4, "fetch after >= 3000ms refreshes from server");

  // ── 7) P3: Frontend allKnownWorkers() compatibility with slim ended_worker_index & edge timestamps ──
  T.setSup({
    router: { alive: true, status: "idle" },
    entries: [],
    workers: [{ name: "wk-active", kind: "claude", status: "working", ended: false }],
    ended_worker_index: [
      { name: "wk-slim", label: "Slim worker", kind: "codex", status: "done", machine: "box-1", session: "sess-99", cwd: "/repo", created_at: 1766400000, ended_at: 1766400600 },
      { name: "wk-legacy", label: "Legacy ISO", kind: "claude", status: "done", session: "sess-old", created_at: "2026-12-22T09:00:00Z", ended_at: "2026-12-22T09:10:00Z" },
      { name: "wk-zero-ts", label: "Zero & edge ts", kind: "codex", status: "done", session: "sess-zero", created_at: 0, ended_at: -5 },
      { name: "wk-huge-ts", label: "Out-of-range ts", kind: "codex", status: "done", session: "sess-huge", created_at: 1e20, ended_at: Infinity },
      { name: "wk-omit-ts", label: "Omitted ts", kind: "codex", status: "done" },
    ],
  });
  const all = T.allKnownWorkers();
  const slim = all.find((w) => w.name === "wk-slim");
  assert.ok(slim, "wk-slim present in allKnownWorkers()");
  assert.equal(slim.ended, true, "slim ended_worker_index entry reconstructs ended=true");
  assert.equal(slim.session_key, JSON.stringify(["", "box-1", "sess-99"]), "slim entry reconstructs session_key from (machine, session)");
  assert.equal(slim.created_at, new Date(1766400000 * 1000).toISOString(), "slim created_at Unix sec converts to ISO string");
  assert.equal(slim.ended_at, new Date(1766400600 * 1000).toISOString(), "slim ended_at Unix sec converts to ISO string");
  const leg = all.find((w) => w.name === "wk-legacy");
  assert.equal(leg.ended, true, "legacy entry reconstructs ended=true");
  assert.equal(leg.ended_at, "2026-12-22T09:10:00Z", "legacy ISO timestamp preserved verbatim");
  const zeroTs = all.find((w) => w.name === "wk-zero-ts");
  assert.equal(zeroTs.created_at, "", "0 created_at normalizes to empty string");
  assert.equal(zeroTs.ended_at, "", "negative ended_at normalizes to empty string");
  const hugeTs = all.find((w) => w.name === "wk-huge-ts");
  assert.equal(hugeTs.created_at, "", "out-of-range created_at does not throw and normalizes to empty string");
  assert.equal(hugeTs.ended_at, "", "Infinity ended_at normalizes to empty string");
  const omitTs = all.find((w) => w.name === "wk-omit-ts");
  assert.equal(omitTs.ended, true, "omitted-ts entry reconstructs ended=true");
  assert.equal(omitTs.session_key, undefined, "entry without session leaves session_key unset");

  console.log("OK_PERF_1222_P1_P3_FRONTEND");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
`
	out, err := runNodeScript(t, script, root)
	if err != nil {
		t.Fatalf("P1/P2/P3 frontend regression suite failed: %v\n%s", err, strings.TrimSpace(string(out)))
	}
	if !strings.Contains(string(out), "OK_PERF_1222_P1_P3_FRONTEND") {
		t.Fatalf("missing completion marker:\n%s", string(out))
	}
}
