package collie

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSuperSearchRoleUserTimelinePaginationAndQuery(t *testing.T) {
	t.Parallel()
	sp, db, call := newPendingTestEnv(t)

	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	addEntry := func(e *Entry) *Entry {
		sp.mu.Lock()
		defer sp.mu.Unlock()
		e.ID = sp.st.nextID("e")
		sp.st.Entries = append(sp.st.Entries, e)
		sp.changedLocked()
		return e
	}

	// 1. Seed very old user & collie entries that will be trimmed from memory (>600 entries back).
	eOldUserTopic := addEntry(&Entry{
		Role:   "user",
		Thread: mainThread,
		Topic:  "搜索目录设计",
		Text:   "先把个人时间线目录做到搜索空态里，方便回头翻历史提问\n\n[The human picked where this runs: spawn with --kind codex]",
		At:     base.Add(1 * time.Minute),
	})
	eOldCollieParent := addEntry(&Entry{
		Role:   "collie",
		Thread: mainThread,
		Topic:  "发布流水线",
		Text:   "这是一段很长的 Collie 回复，包含 collie_only_sentinel 和 时间线关键词 以及排查细节。",
		At:     base.Add(2 * time.Minute),
	})
	eOldInPlace := addEntry(&Entry{
		Role:    "user",
		Thread:  mainThread,
		InPlace: true,
		Re:      &Quote{Entry: eOldCollieParent.ID, Who: "Collie", Text: "collie_only_sentinel"},
		Text:    "就地确认：时间线关键词 按方案 A 落地",
		At:      base.Add(3 * time.Minute),
	})
	// Orphan in-place user reply whose parent does not exist -> must be skipped cleanly.
	addEntry(&Entry{
		Role:    "user",
		Thread:  mainThread,
		InPlace: true,
		Re:      &Quote{Entry: "e999999", Who: "Collie", Text: "missing parent"},
		Text:    "孤儿就地回复不应出现 时间线关键词",
		At:      base.Add(4 * time.Minute),
	})
	// User reply quoting Collie's unique word without writing it themselves.
	eQuoteOnlyUser := addEntry(&Entry{
		Role:   "user",
		Thread: mainThread,
		Re:     &Quote{Entry: eOldCollieParent.ID, Who: "Collie", Text: "collie_only_sentinel"},
		Text:   "好的收到，先这样推进",
		At:     base.Add(5 * time.Minute),
	})
	// Non-main thread user message -> excluded from chat:main, included for explicit thread.
	eOtherThreadUser := addEntry(&Entry{
		Role:   "user",
		Thread: "github:org/repo#99",
		Topic:  "外部线程",
		Text:   "跨线程提问 时间线关键词",
		At:     base.Add(6 * time.Minute),
	})
	// System event noise -> always excluded.
	addEntry(&Entry{
		Role:   "event",
		Thread: mainThread,
		Text:   "worker 时间线关键词 完成了一轮",
		At:     base.Add(7 * time.Minute),
	})

	// 2. Push 700 filler entries (35 user + 665 collie/event) so old entries fall far outside the 600-entry window.
	var expectedMainUserIDs []string
	expectedMainUserIDs = append(expectedMainUserIDs, eOldUserTopic.ID, eOldInPlace.ID, eQuoteOnlyUser.ID)
	for i := 0; i < 700; i++ {
		if i%20 == 0 {
			u := addEntry(&Entry{
				Role:   "user",
				Thread: mainThread,
				Topic:  fmt.Sprintf("批次主题-%02d", i/20),
				Text:   fmt.Sprintf("用户历史消息 #%02d 核对时间线关键词与分页", i/20),
				At:     base.Add(time.Duration(20+i) * time.Minute),
			})
			expectedMainUserIDs = append(expectedMainUserIDs, u.ID)
		} else if i%5 == 0 {
			addEntry(&Entry{
				Role:   "collie",
				Thread: mainThread,
				Text:   fmt.Sprintf("Collie 长回复 #%03d 提及时间线关键词与归档状态", i),
				At:     base.Add(time.Duration(20+i) * time.Minute),
			})
		} else {
			addEntry(&Entry{
				Role:   "event",
				Thread: mainThread,
				Text:   fmt.Sprintf("worker-%d finished", i),
				At:     base.Add(time.Duration(20+i) * time.Minute),
			})
		}
	}
	sp.flush()

	// Confirm very old user entries were trimmed from in-memory window.
	sp.mu.Lock()
	for _, e := range sp.st.Entries {
		if e.ID == eOldUserTopic.ID || e.ID == eOldInPlace.ID {
			sp.mu.Unlock()
			t.Fatalf("expected %s to be trimmed out of memory window", e.ID)
		}
	}
	sp.mu.Unlock()

	// 3. Append a brand-new UNFLUSHED user message right before querying.
	eNewestUser := addEntry(&Entry{
		Role:   "user",
		Thread: mainThread,
		Topic:  "最新提问",
		Text:   "刚发出的最新消息，验证未刷盘也能立刻出现在时间线顶部（含 bigram 示例机组）",
		At:     base.Add(2000 * time.Minute),
	})
	expectedMainUserIDs = append(expectedMainUserIDs, eNewestUser.ID)
	slices.Reverse(expectedMainUserIDs) // expected newest-first (n DESC)

	// 4. Verify SQLite query planner uses the entries_user_thread_n partial index (zero full-table scan).
	qSQL, qArgs := entryUserTimelineQuery(mainThread, 20, 0)
	planRows, err := db.Query("EXPLAIN QUERY PLAN "+qSQL, qArgs...)
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN: %v", err)
	}
	var planLines []string
	for planRows.Next() {
		var id, parent, notused int
		var detail string
		if err := planRows.Scan(&id, &parent, &notused, &detail); err != nil {
			planRows.Close()
			t.Fatalf("scan plan: %v", err)
		}
		planLines = append(planLines, detail)
	}
	planRows.Close()
	planText := strings.Join(planLines, "\n")
	if !strings.Contains(planText, "entries_user_thread_n") {
		t.Fatalf("expected EXPLAIN QUERY PLAN to use entries_user_thread_n, got:\n%s", planText)
	}

	getSearch := func(raw string) SearchResult {
		t.Helper()
		rec := call("GET", "/api/super/search?"+raw, nil)
		if rec.Code != 200 {
			t.Fatalf("GET /api/super/search?%s = %d: %s", raw, rec.Code, rec.Body.String())
		}
		var out SearchResult
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode search result: %v", err)
		}
		return out
	}

	// 5. Empty query WITHOUT role=user must preserve existing empty response contract.
	if emptyRes := getSearch("q="); len(emptyRes.Results) != 0 || emptyRes.Total != 0 || emptyRes.HasMore {
		t.Fatalf("empty query without role must stay empty, got %+v", emptyRes)
	}

	// 6. Empty query WITH role=user paginates ALL user messages in strict n DESC order via cursor.
	var pagedIDs []string
	seen := map[string]bool{}
	cursor := ""
	pages := 0
	var oldInPlaceHit, oldTopicHit *SearchHit
	for {
		raw := "role=user&limit=10"
		if cursor != "" {
			raw += "&cursor=" + url.QueryEscape(cursor)
		}
		res := getSearch(raw)
		pages++
		if pages > 10 {
			t.Fatalf("timeline pagination did not terminate after 10 pages")
		}
		for i := range res.Results {
			h := res.Results[i]
			if h.Role != "user" {
				t.Fatalf("role=user timeline leaked non-user role %q: %+v", h.Role, h)
			}
			if seen[h.ID] {
				t.Fatalf("duplicate hit %s across pages", h.ID)
			}
			seen[h.ID] = true
			pagedIDs = append(pagedIDs, h.ID)
			if h.ID == eOldInPlace.ID {
				cp := h
				oldInPlaceHit = &cp
			}
			if h.ID == eOldUserTopic.ID {
				cp := h
				oldTopicHit = &cp
			}
		}
		if !res.HasMore {
			if res.NextCursor != "" {
				t.Fatalf("expected empty next_cursor when has_more=false, got %q", res.NextCursor)
			}
			break
		}
		if res.NextCursor == "" {
			t.Fatalf("expected non-empty next_cursor when has_more=true")
		}
		cursor = res.NextCursor
	}
	if !slices.Equal(pagedIDs, expectedMainUserIDs) {
		t.Fatalf("paginated user timeline IDs mismatch:\ngot (%d):  %v\nwant (%d): %v", len(pagedIDs), pagedIDs, len(expectedMainUserIDs), expectedMainUserIDs)
	}
	if oldInPlaceHit == nil || !oldInPlaceHit.InPlace || oldInPlaceHit.TargetID != eOldCollieParent.ID || oldInPlaceHit.Topic != "发布流水线" {
		t.Fatalf("in-place user reply hit mismatch: %+v", oldInPlaceHit)
	}
	if oldTopicHit == nil || oldTopicHit.Topic != "搜索目录设计" || strings.Contains(oldTopicHit.Snippet, "The human picked") {
		t.Fatalf("old user topic hit mismatch or hub hint leaked: %+v", oldTopicHit)
	}

	// Legacy offset= query param was removed; pagination is cursor-only so offset=10 starts from page 1.
	offPage := getSearch("role=user&limit=5&offset=10")
	if len(offPage.Results) != 5 || !slices.Equal(
		[]string{offPage.Results[0].ID, offPage.Results[1].ID, offPage.Results[2].ID, offPage.Results[3].ID, offPage.Results[4].ID},
		expectedMainUserIDs[:5],
	) {
		t.Fatalf("removed offset= param should be ignored (start at page 1): got %+v, want %v", offPage.Results, expectedMainUserIDs[:5])
	}

	// Clean-state timeline query must not unconditionally trigger flush().
	flushCalls := 0
	sp.mu.Lock()
	sp.flushSaveFn = func(db *sql.DB, st *State, del []string, cache *flushCache) (map[string]string, error) {
		flushCalls++
		return saveStateCachedWithSearchDelta(db, st, del, cache)
	}
	sp.mu.Unlock()
	_ = getSearch("role=user&limit=5")
	if flushCalls != 0 {
		t.Fatalf("clean-state searchUserTimeline flushed %d times, want 0", flushCalls)
	}
	sp.mu.Lock()
	sp.flushSaveFn = nil
	sp.mu.Unlock()

	// Explicit thread timeline returns only that thread's user messages.
	otherThreadRes := getSearch("role=user&thread=" + url.QueryEscape("github:org/repo#99"))
	if len(otherThreadRes.Results) != 1 || otherThreadRes.Results[0].ID != eOtherThreadUser.ID {
		t.Fatalf("non-main thread user timeline mismatch: %+v", otherThreadRes)
	}

	// 7. Keyword search WITH role=user filters out Collie replies, events, and quote-only Collie noise.
	kwUser := getSearch("q=" + url.QueryEscape("时间线关键词") + "&role=user&limit=50")
	if kwUser.Total != 36 || len(kwUser.Results) != 36 {
		t.Fatalf("role=user keyword search count = %d/%d, want 36 (35 batch + 1 in-place, excluding collie/event/orphan/other-thread)", len(kwUser.Results), kwUser.Total)
	}
	for i, h := range kwUser.Results {
		if h.Role != "user" {
			t.Fatalf("role=user keyword search leaked non-user role at %d: %+v", i, h)
		}
		if h.ID == eOldCollieParent.ID || h.ID == eOtherThreadUser.ID {
			t.Fatalf("role=user keyword search leaked excluded entry %s", h.ID)
		}
	}
	// Last hit should be the old in-place reply with jump target + inherited topic.
	lastKw := kwUser.Results[len(kwUser.Results)-1]
	if lastKw.ID != eOldInPlace.ID || !lastKw.InPlace || lastKw.TargetID != eOldCollieParent.ID || lastKw.Topic != "发布流水线" {
		t.Fatalf("role=user keyword search in-place hit mismatch: %+v", lastKw)
	}

	// Keyword appearing ONLY in Collie's message & user's quoted e.Re.Text must NOT match role=user.
	if quoteLeak := getSearch("q=collie_only_sentinel&role=user"); quoteLeak.Total != 0 || len(quoteLeak.Results) != 0 {
		t.Fatalf("role=user must not match keyword that only exists in Collie reply / quoted re.text, got %+v", quoteLeak)
	}
	// Default (no role filter) STILL finds Collie's message cleanly!
	if defaultHit := getSearch("q=collie_only_sentinel"); defaultHit.Total == 0 || defaultHit.Results[0].ID != eOldCollieParent.ID {
		t.Fatalf("default search regression for collie_only_sentinel: %+v", defaultHit)
	}

	// CJK bigram fallback under role=user still recalls user's message ("示例机组" via query "示例文本").
	if fbHit := getSearch("q=" + url.QueryEscape("示例文本") + "&role=user"); fbHit.Total < 1 || fbHit.Results[0].ID != eNewestUser.ID {
		t.Fatalf("role=user CJK bigram fallback failed: %+v", fbHit)
	}

	// scope=all&role=user must still restrict to user entries only.
	if allRole := getSearch("scope=all&role=user&q=" + url.QueryEscape("时间线关键词") + "&limit=5"); len(allRole.Results) != 5 {
		t.Fatalf("scope=all&role=user returned %d hits, want 5", len(allRole.Results))
	} else {
		for _, h := range allRole.Results {
			if h.Kind != searchKindEntry || h.Role != "user" {
				t.Fatalf("scope=all&role=user leaked non-user hit: %+v", h)
			}
		}
	}

	// Topic scope search remains completely unaffected.
	if tpRes := getSearch("scope=topic&q=" + url.QueryEscape("搜索目录设计")); tpRes.Total < 1 || tpRes.Results[0].Kind != searchKindTopic {
		t.Fatalf("topic scope regression: %+v", tpRes)
	}
}

func TestSuperSearchSnippetHygieneNoEmojiNoLocalPathsNoTriggerNoise(t *testing.T) {
	t.Parallel()
	sp, _, call := newPendingTestEnv(t)

	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local)
	addUser := func(text string, mins int) *Entry {
		sp.mu.Lock()
		defer sp.mu.Unlock()
		e := &Entry{
			ID:     sp.st.nextID("e"),
			Role:   "user",
			Thread: mainThread,
			Text:   text,
			At:     base.Add(time.Duration(mins) * time.Minute),
		}
		sp.st.Entries = append(sp.st.Entries, e)
		sp.changedLocked()
		return e
	}

	eAttOnly := addUser("附件：\n/home/alex/.collie/uploads/20261207/ec2cd5-ScreenRecording_demo.mp4", 1)
	eTextAtt := addUser("帮我看下图表\n\n附件：\n/data00/home/alex/.collie/uploads/20261207/a1b2c3-perf_chart.png\n\n[The human picked where this runs: spawn]", 2)
	eImgTok := addUser("[image:/home/alex/.collie/uploads/20261207/b2c3d4-shot.png]", 3)
	eInlinePath := addUser("帮我分析 /home/alex/.collie/uploads/20261207/c3d4e5-trace.log 里的报错", 4)
	eAutoFlag := addUser("【经飞书 Flag 静默标记触发（研发群 · 小明）】请帮我跟进 v0.4.14 发版", 5)
	eStackedMeta := addUser("【群只读反馈 · 用户群】【自动转发】按钮错位请核查", 6)
	eEnMeta := addUser("[Auto-triggered via Flag (Ops)] Check latency spike", 7)
	eHumanTag := addUser("【调研】对照长运行会话设计", 8)
	eMetaPlusAtt := addUser("【经飞书 Flag 静默标记触发（研发群）】\n\n附件：\n/home/alex/.collie/uploads/20261207/d4e5f6-spec.pdf", 9)
	eMetaOnly := addUser("【经飞书 Flag 静默标记触发（研发群）】", 10)

	getSearch := func(raw string) SearchResult {
		t.Helper()
		rec := call("GET", "/api/super/search?"+raw, nil)
		if rec.Code != 200 {
			t.Fatalf("GET /api/super/search?%s = %d: %s", raw, rec.Code, rec.Body.String())
		}
		var out SearchResult
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return out
	}

	tl := getSearch("role=user&limit=30")
	byID := map[string]string{}
	for _, h := range tl.Results {
		byID[h.ID] = h.Snippet
		if strings.Contains(h.Snippet, "📎") {
			t.Fatalf("hit %s leaked paperclip emoji: %q", h.ID, h.Snippet)
		}
		if strings.Contains(h.Snippet, ".collie/uploads") || strings.Contains(h.Snippet, "/home/alex/") {
			t.Fatalf("hit %s leaked local upload path: %q", h.ID, h.Snippet)
		}
		if strings.Contains(h.Snippet, "[The human picked") {
			t.Fatalf("hit %s leaked hub pick hint: %q", h.ID, h.Snippet)
		}
	}

	if got := byID[eAttOnly.ID]; got != "附件：ScreenRecording_demo.mp4" {
		t.Fatalf("attachment-only snippet = %q, want %q", got, "附件：ScreenRecording_demo.mp4")
	}
	if got := byID[eTextAtt.ID]; got != "帮我看下图表 附件：perf_chart.png" {
		t.Fatalf("text+attachment snippet = %q, want %q", got, "帮我看下图表 附件：perf_chart.png")
	}
	if got := byID[eImgTok.ID]; got != "附件：shot.png" {
		t.Fatalf("image token snippet = %q, want %q", got, "附件：shot.png")
	}
	if got := byID[eInlinePath.ID]; got != "帮我分析 trace.log 里的报错" {
		t.Fatalf("inline upload path snippet = %q, want %q", got, "帮我分析 trace.log 里的报错")
	}
	if got := byID[eAutoFlag.ID]; got != "请帮我跟进 v0.4.14 发版" {
		t.Fatalf("auto flag trigger snippet = %q, want %q", got, "请帮我跟进 v0.4.14 发版")
	}
	if got := byID[eStackedMeta.ID]; got != "按钮错位请核查" {
		t.Fatalf("stacked meta prefix snippet = %q, want %q", got, "按钮错位请核查")
	}
	if got := byID[eEnMeta.ID]; got != "Check latency spike" {
		t.Fatalf("english auto-trigger snippet = %q, want %q", got, "Check latency spike")
	}
	if got := byID[eHumanTag.ID]; got != "【调研】对照长运行会话设计" {
		t.Fatalf("human bracket tag must be preserved, got %q", got)
	}
	if got := byID[eMetaPlusAtt.ID]; got != "附件：spec.pdf" {
		t.Fatalf("meta prefix + attachment snippet = %q, want %q", got, "附件：spec.pdf")
	}
	if got := byID[eMetaOnly.ID]; got == "" {
		t.Fatalf("standalone meta prefix must not collapse to empty string")
	}

	// Keyword search by attachment filename still matches and stays free of emoji & local paths.
	kw := getSearch("q=perf_chart.png&role=user")
	if len(kw.Results) != 1 || kw.Results[0].ID != eTextAtt.ID {
		t.Fatalf("filename keyword search failed: %+v", kw)
	}
	if strings.Contains(kw.Results[0].Snippet, "📎") || strings.Contains(kw.Results[0].Snippet, ".collie/uploads") {
		t.Fatalf("keyword search snippet leaked emoji or local path: %q", kw.Results[0].Snippet)
	}
}
