package collie

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTopicProgressExposesCurrentPhasesAndFilePath(t *testing.T) {
	t.Parallel()
	sp, _, call := newPendingTestEnv(t)

	tasksDir := filepath.Join(sp.memDir(), "tasks")
	if err := os.MkdirAll(tasksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// 8 checkboxes (> 6 cap): 5 done + 1 doing + 2 todo; windowing must keep the doing item!
	taskMD := strings.Join([]string{
		"# 数据管道重建",
		"- **Topic**: DataPipeline",
		"- [x] 梳理源表依赖",
		"- [x] 搭建离线样本库",
		"- [x] 编写增量对账脚本",
		"- [x] 完成分桶压测",
		"- [x] 修复空值边界",
		"- [~] 跑临时库全量演练并验证一致性",
		"- [ ] 切换主链路灰度",
		"- [ ] 清理旧临时目录",
	}, "\n") + "\n"
	taskPath := filepath.Join(tasksDir, "data-pipeline.md")
	if err := os.WriteFile(taskPath, []byte(taskMD), 0o600); err != nil {
		t.Fatal(err)
	}

	now := time.Now().Truncate(time.Second)
	sp.mu.Lock()
	sp.st.Entries = append(sp.st.Entries,
		&Entry{ID: "e1", Role: "user", Thread: mainThread, Topic: "DataPipeline", Text: "启动重建", At: now.Add(-20 * time.Minute)},
		&Entry{ID: "e2", Role: "collie", Thread: mainThread, Topic: "DataPipeline", Re: &Quote{Entry: "e1"}, Text: "已开始执行", At: now.Add(-10 * time.Minute)},
	)
	sp.mu.Unlock()

	// 1) /api/super projection exposes current, file_path, and <=6 windowed phases including doing.
	rec := call(http.MethodGet, "/api/super", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/super = %d: %s", rec.Code, rec.Body.String())
	}
	var snap struct {
		Topics []SuperTopicView `json:"topics"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("unmarshal /api/super: %v", err)
	}
	var got *SuperTopicView
	for i := range snap.Topics {
		if snap.Topics[i].Topic == "DataPipeline" {
			got = &snap.Topics[i]
			break
		}
	}
	if got == nil || got.Progress == nil {
		t.Fatalf("expected DataPipeline topic with progress, topics=%+v", snap.Topics)
	}
	p := got.Progress
	if p.TaskID != "data-pipeline" || p.Done != 5 || p.Doing != 1 || p.Total != 8 {
		t.Fatalf("unexpected progress counts: %+v", p)
	}
	if p.Current != "跑临时库全量演练并验证一致性" {
		t.Fatalf("progress.current = %q, want doing item text", p.Current)
	}
	if !strings.HasSuffix(p.FilePath, "/tasks/data-pipeline.md") {
		t.Fatalf("progress.file_path = %q, want .../tasks/data-pipeline.md", p.FilePath)
	}
	if len(p.Phases) != maxTopicProgressPhases {
		t.Fatalf("len(phases) = %d, want %d (%+v)", len(p.Phases), maxTopicProgressPhases, p.Phases)
	}
	hasDoing := false
	for _, ph := range p.Phases {
		if ph.Status == "doing" && strings.Contains(ph.Text, "跑临时库全量演练") {
			hasDoing = true
			break
		}
	}
	if !hasDoing {
		t.Fatalf("windowed phases dropped active doing item: %+v", p.Phases)
	}

	// 2) /api/super/topics/view also carries full Progress.
	vRec := call(http.MethodGet, "/api/super/topics/view?topic="+url.QueryEscape("DataPipeline"), nil)
	if vRec.Code != http.StatusOK {
		t.Fatalf("GET /api/super/topics/view = %d: %s", vRec.Code, vRec.Body.String())
	}
	var page topicPage
	if err := json.Unmarshal(vRec.Body.Bytes(), &page); err != nil {
		t.Fatalf("unmarshal topicPage: %v", err)
	}
	if page.Topic.Progress == nil || page.Topic.Progress.Current != p.Current || len(page.Topic.Progress.Phases) != maxTopicProgressPhases || page.Topic.Progress.FilePath != p.FilePath {
		t.Fatalf("topic view progress mismatch: %+v", page.Topic.Progress)
	}
}

func TestUnifiedArtifactExtractionDedupNoiseExclusionAndTopicScope(t *testing.T) {
	t.Parallel()
	sp, _, call := newPendingTestEnv(t)

	outDir := filepath.Join(sp.dir, "docs")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	designPath := filepath.Join(outDir, "DESIGN.md")
	if err := os.WriteFile(designPath, []byte("# 统一产物架构设计\nbody\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tasksDir := filepath.Join(sp.memDir(), "tasks")
	if err := os.MkdirAll(tasksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	taskDoc := "# 架构方案评审\n- **Topic**: ArchSpec\n- [~] 评审 [任务内云文档](https://example.com/wiki/arch-roadmap)\n"
	if err := os.WriteFile(filepath.Join(tasksDir, "arch-spec.md"), []byte(taskDoc), 0o600); err != nil {
		t.Fatal(err)
	}

	now := time.Now().Truncate(time.Second)
	tOld := now.Add(-20 * 24 * time.Hour)
	tPrev := now.Add(-36 * time.Hour)
	tNew := now.Add(-15 * time.Minute)
	tStale := now.Add(-12 * 24 * time.Hour)

	entries := []*Entry{
		// Old message (20 days ago) in active ArchSpec topic with initial spec link + noise links
		{
			ID:        "e1",
			Role:      "user",
			Thread:    mainThread,
			Topic:     "ArchSpec",
			Text:      "开始写技术方案",
			At:        tOld.Add(-time.Minute),
			SourceURL: "https://example.com/chat/source-msg-1",
		},
		{
			ID:        "e2",
			Role:      "collie",
			Thread:    mainThread,
			Topic:     "ArchSpec",
			Re:        &Quote{Entry: "e1"},
			SourceURL: "https://example.com/chat/source-reply-2",
			Text: strings.Join([]string{
				"初版已整理：[技术方案 v1](https://example.com/docx/spec-100?utm_source=chat#sec-1)",
				"顺带贴一个来源链接：https://example.com/chat/source-reply-2",
				"截图：![预览图](https://cdn.example.com/shots/preview.png)",
				"徽章：[Build](https://img.shields.io/badge/build-passing-green.svg)",
				"普通裸链噪声：https://example.com/random-blog",
				"泛化标题噪声：[点击查看](https://example.com/misc-page)",
				"文档裸链：https://github.com/acme/repo/pull/42",
				"```markdown",
				"[代码块里的假链接](https://example.com/docx/ignored-in-fence)",
				"```",
			}, "\n"),
			Files: []string{designPath},
			At:    tOld,
		},
		// Yesterday: same doc revised with updated title + different fragment & tracking params -> must merge & keep latest!
		{
			ID:     "e3",
			Role:   "collie",
			Thread: mainThread,
			Topic:  "ArchSpec",
			Re:     &Quote{Entry: "e2"},
			Text:   "已按意见修订：[技术方案 v2（定稿）](https://example.com/docx/spec-100/?from=sidebar&utm_medium=share#summary)",
			At:     tPrev,
		},
		// Recent (within 7d) inactive topic deliverable -> kept in global notebook
		{
			ID:     "e4",
			Role:   "collie",
			Thread: mainThread,
			Topic:  "RecentWork",
			Text:   "同步表格：https://docs.google.com/spreadsheets/d/sheet-abc/edit",
			At:     tNew,
		},
		// Stale (>7d) inactive topic deliverable -> excluded from global notebook
		{
			ID:     "e5",
			Role:   "collie",
			Thread: mainThread,
			Topic:  "StaleOldTopic",
			Text:   "旧方案：[远古方案](https://example.com/docx/ancient-doc)",
			At:     tStale,
		},
	}

	if err := saveState(sp.db, &State{Entries: entries}, nil); err != nil {
		t.Fatal(err)
	}
	sp.mu.Lock()
	sp.st.Entries = append(sp.st.Entries, entries...)
	sp.mu.Unlock()

	// 1) Topic-level view (/api/super/topics/view): returns all ArchSpec artifacts across 20 days + task file, deduped, zero noise.
	vRec := call(http.MethodGet, "/api/super/topics/view?topic="+url.QueryEscape("ArchSpec"), nil)
	if vRec.Code != http.StatusOK {
		t.Fatalf("GET /api/super/topics/view = %d: %s", vRec.Code, vRec.Body.String())
	}
	var page topicPage
	if err := json.Unmarshal(vRec.Body.Bytes(), &page); err != nil {
		t.Fatalf("unmarshal topicPage: %v", err)
	}
	byURL := map[string]notebookArtifact{}
	byPath := map[string]notebookArtifact{}
	for _, a := range page.Artifacts {
		if a.Kind == "link" {
			byURL[a.URL] = a
		} else {
			byPath[a.Path] = a
		}
	}
	// Expect 4 clean artifacts: spec-100 (merged v2 title + latest At), github PR #42, task wiki link, local DESIGN.md.
	if len(page.Artifacts) != 4 {
		t.Fatalf("len(topic artifacts) = %d, want 4; got: %+v", len(page.Artifacts), page.Artifacts)
	}
	specArt, ok := byURL["https://example.com/docx/spec-100/"]
	if !ok {
		// Normalized URL preserves clean path; check canonical match.
		for u, a := range byURL {
			if strings.Contains(u, "/docx/spec-100") {
				specArt, ok = a, true
				break
			}
		}
	}
	if !ok {
		t.Fatalf("missing deduped spec-100 artifact: %+v", page.Artifacts)
	}
	if specArt.Title != "技术方案 v2（定稿）" || specArt.Ext != "doc" || !specArt.At.Equal(tPrev) || specArt.Topic != "ArchSpec" || specArt.RootID != "e1" {
		t.Fatalf("deduped spec-100 unexpected: %+v (want latest v2 title, At=%v, Topic=ArchSpec, RootID=e1)", specArt, tPrev)
	}
	if _, ok := byURL["https://github.com/acme/repo/pull/42"]; !ok {
		t.Fatalf("missing bare PR artifact: %+v", page.Artifacts)
	}
	if _, ok := byURL["https://example.com/wiki/arch-roadmap"]; !ok {
		t.Fatalf("missing linked task file wiki artifact: %+v", page.Artifacts)
	}
	foundLocal := false
	for p, a := range byPath {
		if strings.HasSuffix(p, "/docs/DESIGN.md") && a.Title == "统一产物架构设计" && a.Topic == "ArchSpec" && a.RootID == "e1" {
			foundLocal = true
		}
	}
	if !foundLocal {
		t.Fatalf("missing local DESIGN.md artifact: %+v", page.Artifacts)
	}
	// Verify zero noise leaked.
	for _, a := range page.Artifacts {
		for _, bad := range []string{"source-reply-2", "preview.png", "shields.io", "random-blog", "misc-page", "ignored-in-fence"} {
			if strings.Contains(a.URL, bad) || strings.Contains(a.Path, bad) || strings.Contains(a.Title, bad) {
				t.Fatalf("noise artifact leaked (%s): %+v", bad, a)
			}
		}
	}

	// 2) Notebook global artifacts (/api/super/notebook): cross-day active ArchSpec + recent 7d RecentWork kept; 12d stale StaleOldTopic excluded.
	nbRec := call(http.MethodGet, "/api/super/notebook", nil)
	if nbRec.Code != http.StatusOK {
		t.Fatalf("GET /api/super/notebook = %d: %s", nbRec.Code, nbRec.Body.String())
	}
	var nb notebookView
	if err := json.Unmarshal(nbRec.Body.Bytes(), &nb); err != nil {
		t.Fatalf("unmarshal notebook: %v", err)
	}
	hasRecentSheet, hasActiveSpec, hasActiveDesign, hasStale := false, false, false, false
	for _, a := range nb.Artifacts {
		if strings.Contains(a.URL, "spreadsheets/d/sheet-abc") && a.Topic == "RecentWork" && a.Ext == "sheet" {
			hasRecentSheet = true
		}
		if strings.Contains(a.URL, "/docx/spec-100") && a.Title == "技术方案 v2（定稿）" && a.Topic == "ArchSpec" && a.RootID == "e1" {
			hasActiveSpec = true
		}
		if strings.HasSuffix(a.Path, "/docs/DESIGN.md") && a.Topic == "ArchSpec" && a.RootID == "e1" {
			hasActiveDesign = true
		}
		if strings.Contains(a.URL, "ancient-doc") {
			hasStale = true
		}
	}
	if !hasRecentSheet || !hasActiveSpec || !hasActiveDesign || hasStale {
		t.Fatalf("notebook artifacts mismatch: recentSheet=%v activeSpec=%v activeDesign=%v stale=%v; got=%+v",
			hasRecentSheet, hasActiveSpec, hasActiveDesign, hasStale, nb.Artifacts)
	}
}

func TestSuperTopicViewTailParamOpensLatestPage(t *testing.T) {
	t.Parallel()
	sp, _, call := newPendingTestEnv(t)

	now := time.Now().Truncate(time.Second)
	var entries []*Entry
	for i := 1; i <= 80; i++ {
		e := &Entry{
			ID:     fmt.Sprintf("e%d", i),
			Role:   "collie",
			Thread: mainThread,
			Text:   fmt.Sprintf("turn %d", i),
			At:     now.Add(-time.Duration(81-i) * time.Minute),
		}
		if i == 1 {
			e.Role = "user"
		} else {
			e.Re = &Quote{Entry: fmt.Sprintf("e%d", i-1)}
		}
		entries = append(entries, e)
	}
	if err := saveState(sp.db, &State{Entries: entries}, nil); err != nil {
		t.Fatal(err)
	}
	sp.mu.Lock()
	sp.st.Entries = append(sp.st.Entries, entries[len(entries)-20:]...)
	sp.mu.Unlock()

	// Without tail=1, entry=e1 centers near head (has_newer=true).
	headRec := call(http.MethodGet, "/api/super/topics/view?entry=e1", nil)
	if headRec.Code != http.StatusOK {
		t.Fatalf("head view = %d: %s", headRec.Code, headRec.Body.String())
	}
	var headPage topicPage
	if err := json.Unmarshal(headRec.Body.Bytes(), &headPage); err != nil {
		t.Fatal(err)
	}
	if !headPage.HasNewer || headPage.Entries[0].ID != "e1" {
		t.Fatalf("expected head page with has_newer=true starting at e1, got has_newer=%v first=%s", headPage.HasNewer, headPage.Entries[0].ID)
	}

	// With tail=1, entry=e1 MUST open the tail page ending at e80 with has_newer=false!
	tailRec := call(http.MethodGet, "/api/super/topics/view?entry=e1&tail=1", nil)
	if tailRec.Code != http.StatusOK {
		t.Fatalf("tail view = %d: %s", tailRec.Code, tailRec.Body.String())
	}
	var tailPage topicPage
	if err := json.Unmarshal(tailRec.Body.Bytes(), &tailPage); err != nil {
		t.Fatal(err)
	}
	if tailPage.HasNewer || !tailPage.HasOlder || tailPage.Entries[len(tailPage.Entries)-1].ID != "e80" {
		t.Fatalf("expected tail page ending at e80 (has_older=true, has_newer=false), got has_older=%v has_newer=%v last=%s",
			tailPage.HasOlder, tailPage.HasNewer, tailPage.Entries[len(tailPage.Entries)-1].ID)
	}
}
