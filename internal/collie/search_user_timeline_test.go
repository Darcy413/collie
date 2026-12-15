package collie

import (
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

	// Verify explicit offset= pagination parity as well.
	offPage := getSearch("role=user&limit=5&offset=10")
	if len(offPage.Results) != 5 || !slices.Equal(
		[]string{offPage.Results[0].ID, offPage.Results[1].ID, offPage.Results[2].ID, offPage.Results[3].ID, offPage.Results[4].ID},
		expectedMainUserIDs[10:15],
	) {
		t.Fatalf("offset=10 pagination mismatch: got %+v, want %v", offPage.Results, expectedMainUserIDs[10:15])
	}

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
