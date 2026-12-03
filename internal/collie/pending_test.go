package collie

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func newPendingTestEnv(t *testing.T) (*Super, *sql.DB, func(method, path string, body any) *httptest.ResponseRecorder) {
	t.Helper()
	dir := t.TempDir()
	db, err := openDB(filepath.Join(dir, "herd.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	st, err := loadState(db, dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{token: "test-tok", home: dir, web: fstest.MapFS{}}
	sp := &Super{s: srv, db: db, dir: dir, st: st, subs: map[chan struct{}]bool{}}
	srv.sup = sp
	mux := http.NewServeMux()
	srv.superRoutes(mux)

	call := func(method, path string, body any) *httptest.ResponseRecorder {
		var rd *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		} else {
			rd = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rd)
		req.Header.Set("Authorization", "Bearer test-tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	return sp, db, call
}

func pendingIDs(t *testing.T, call func(string, string, any) *httptest.ResponseRecorder) []string {
	t.Helper()
	rec := call("GET", "/api/super", nil)
	if rec.Code != 200 {
		t.Fatalf("GET /api/super = %d: %s", rec.Code, rec.Body.String())
	}
	var snap superView
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range snap.Pending {
		ids = append(ids, p.ID)
	}
	return ids
}

func TestPendingScopeAndFourResolutionRules(t *testing.T) {
	t.Parallel()
	sp, _, call := newPendingTestEnv(t)

	// 0 items initially; plain Collie replies and other threads never count.
	if got := pendingIDs(t, call); len(got) != 0 {
		t.Fatalf("initial pending = %v, want empty", got)
	}
	sp.Reply(mainThread, "普通进展汇报，没有选项按钮", "", nil)
	sp.Reply("github:org/repo#9", "别的线程里的按钮不计入主会话提醒", "", []string{"合并", "关闭"})
	if got := pendingIDs(t, call); len(got) != 0 {
		t.Fatalf("non-option or non-main pending = %v, want empty", got)
	}

	// Rule ① / ②: tapping an option button or quoting (re == e.ID) resolves it,
	// even if another Collie message arrived in between.
	e1, _ := sp.Reply(mainThread, "发布说明写好了，要直接开 PR 吗？", "", []string{"直接开 PR", "先不用"})
	sp.Reply(mainThread, "顺便报个进度：分页测试跑完一半了。", "", nil)
	if got := pendingIDs(t, call); !slices.Equal(got, []string{e1.ID}) {
		t.Fatalf("pending before option click = %v, want [%s]", got, e1.ID)
	}
	if rec := call("POST", "/api/super/say", map[string]any{"text": "直接开 PR", "re": e1.ID}); rec.Code != 200 {
		t.Fatalf("say status = %d", rec.Code)
	}
	if got := pendingIDs(t, call); len(got) != 0 {
		t.Fatalf("pending after option/quote reply = %v, want empty", got)
	}

	// Rule ③ (#t17337 Rule 2 boundary): plain unquoted user messages MUST NOT
	// silently dismiss unanswered --opt cards older than 5 minutes, even when no
	// intervening Collie reply sits between them.
	e2, _ := sp.Reply(mainThread, "要重跑全量算子还是复用打分表？", "", []string{"复用打分表", "重跑算子"})
	sp.mu.Lock()
	e2.At = time.Now().Add(-6 * time.Minute)
	sp.addEntryLocked("event", mainThread, "df-check 完成了一轮", "df-check", "done")
	sp.addEntryLocked("event", mainThread, "Collie 换了一个新会话，记忆已交接，点此翻看之前的对话", "h:1", "info")
	sp.mu.Unlock()
	if got := pendingIDs(t, call); !slices.Equal(got, []string{e2.ID}) {
		t.Fatalf("pending after events = %v, want [%s]", got, e2.ID)
	}
	if rec := call("POST", "/api/super/say", map[string]any{"text": "顺便帮我查下今天线上延迟"}); rec.Code != 200 {
		t.Fatalf("say status = %d", rec.Code)
	}
	if got := pendingIDs(t, call); !slices.Equal(got, []string{e2.ID}) {
		t.Fatalf("unquoted new topic must NOT resolve >5m --opt e2, got %v", got)
	}

	// Explicit reply along the SAME reply chain (quoting a follow-up Collie note
	// that chained onto e2) resolves e2 cleanly.
	e2Follow, _ := sp.Reply(mainThread, "补充：复用打分表可省 20 分钟。", e2.ID, nil)
	if rec := call("POST", "/api/super/say", map[string]any{"text": "那就复用打分表", "re": e2Follow.ID}); rec.Code != 200 {
		t.Fatalf("say quoting chain follow-up = %d", rec.Code)
	}
	if got := pendingIDs(t, call); len(got) != 0 {
		t.Fatalf("pending after quoting follow-up on same reply chain = %v, want empty", got)
	}

	// Unrelated quote or intervening Collie reply + unquoted message keeps e3 pending.
	otherCollie, _ := sp.Reply(mainThread, "另一件事：日志清理做完了", "", nil)
	e3, _ := sp.Reply(mainThread, "旧归档目录要一并删掉吗？", "", []string{"保留归档", "直接删掉"})
	// Quoting a DIFFERENT Collie message right after e3 also must not resolve e3.
	if rec := call("POST", "/api/super/say", map[string]any{"text": "日志那块收到", "re": otherCollie.ID}); rec.Code != 200 {
		t.Fatalf("say quoting other = %d", rec.Code)
	}
	if got := pendingIDs(t, call); !slices.Equal(got, []string{e3.ID}) {
		t.Fatalf("pending after quoting another entry = %v, want [%s]", got, e3.ID)
	}
	// Now Collie speaks again before the human answers e3.
	sp.Reply(mainThread, "收到，另外回归测试也全绿了。", "", nil)
	if rec := call("POST", "/api/super/say", map[string]any{"text": "太好了，辛苦"}); rec.Code != 200 {
		t.Fatalf("plain say after intervening collie = %d", rec.Code)
	}
	if got := pendingIDs(t, call); !slices.Equal(got, []string{e3.ID}) {
		t.Fatalf("e3 should stay pending when Collie spoke in between, got %v", got)
	}

	// Two consecutive option messages in the same turn (#t17337 Rule 2): an
	// unquoted message recedes ONLY the immediately preceding <5m card (e5, still
	// clickable/quotable) while keeping earlier async cards e3 and e4 pending!
	e4, _ := sp.Reply(mainThread, "问题 A：要不要升级依赖？", "", []string{"升", "不升"})
	e5, _ := sp.Reply(mainThread, "问题 B：要不要顺手发版？", "", []string{"发版", "先不发"})
	if got := pendingIDs(t, call); !slices.Equal(got, []string{e5.ID, e4.ID, e3.ID}) {
		t.Fatalf("pending before plain reply to consecutive = %v, want [%s %s %s]", got, e5.ID, e4.ID, e3.ID)
	}
	call("POST", "/api/super/say", map[string]any{"text": "先看下另一个仓库的报错"})
	if got := pendingIDs(t, call); !slices.Equal(got, []string{e4.ID, e3.ID}) {
		t.Fatalf("unquoted message must recede only immediate e5 and keep e4, e3 pending, got %v", got)
	}
	sp.mu.Lock()
	if p := sp.findEntryLocked(e5.ID).Pick; p == nil || p.State != PickStateReceded {
		sp.mu.Unlock()
		t.Fatalf("e5.Pick = %+v, want receded", p)
	}
	sp.mu.Unlock()
	// Explicitly clicking/quoting the receded e5 still settles e5 cleanly without touching e3/e4.
	call("POST", "/api/super/say", map[string]any{"text": "先不发", "re": e5.ID})
	if got := pendingIDs(t, call); !slices.Equal(got, []string{e4.ID, e3.ID}) {
		t.Fatalf("quoting receded e5 should keep e4, e3 pending, got %v", got)
	}

	// Quoting e3 many turns later resolves e3 (Rule ②).
	call("POST", "/api/super/say", map[string]any{"text": "保留归档", "re": e3.ID})
	if got := pendingIDs(t, call); !slices.Equal(got, []string{e4.ID}) {
		t.Fatalf("quoting e3 later should leave only e4, got %v", got)
	}

	// Rule ④: dismissing e4 via POST /api/super/dismiss resolves it and is idempotent.
	if rec := call("POST", "/api/super/dismiss", map[string]any{"id": ""}); rec.Code != 400 {
		t.Fatalf("empty dismiss status = %d, want 400", rec.Code)
	}
	for range 2 {
		if rec := call("POST", "/api/super/dismiss", map[string]any{"id": e4.ID}); rec.Code != 200 {
			t.Fatalf("dismiss status = %d: %s", rec.Code, rec.Body.String())
		}
	}
	if got := pendingIDs(t, call); len(got) != 0 {
		t.Fatalf("pending after dismiss = %v, want empty", got)
	}

	// Sibling --opt cards under the same user root: quoting one card only resolves that card.
	rootRec := call("POST", "/api/super/say", map[string]any{"text": "帮我看下两件事"})
	var rootOut struct {
		Entry string `json:"entry"`
	}
	json.Unmarshal(rootRec.Body.Bytes(), &rootOut)
	sibA, _ := sp.Reply(mainThread, "第一件：要合入 PR 吗？", rootOut.Entry, []string{"合入", "暂缓"})
	sibB, _ := sp.Reply(mainThread, "第二件：要清理缓存吗？", rootOut.Entry, []string{"清理", "保留"})
	call("POST", "/api/super/say", map[string]any{"text": "合入", "re": sibA.ID})
	if got := pendingIDs(t, call); !slices.Equal(got, []string{sibB.ID}) {
		t.Fatalf("picking sibA must leave sibling sibB pending, got %v", got)
	}
	// Quoting the shared thread root resolves sibB cleanly.
	call("POST", "/api/super/say", map[string]any{"text": "缓存先保留吧", "re": rootOut.Entry})
	if got := pendingIDs(t, call); len(got) != 0 {
		t.Fatalf("replying on thread root should resolve sibB, got %v", got)
	}
}

func TestPendingDismissPersistenceAgeAndTrimmedQuote(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	db, err := openDB(filepath.Join(dir, "herd.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	st, err := loadState(db, dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{token: "tok", home: dir, web: fstest.MapFS{}}
	sp := &Super{s: srv, db: db, dir: dir, st: st, subs: map[chan struct{}]bool{}}
	srv.sup = sp

	// Stale unanswered option older than pendingMaxAge does not surface.
	sp.mu.Lock()
	stale := &Entry{
		ID: sp.st.nextID("e"), Role: "collie", Thread: mainThread,
		Text: "两周前的陈年问题", At: time.Now().Add(-8 * 24 * time.Hour),
		Options: []string{"继续", "算了"},
	}
	sp.st.Entries = append(sp.st.Entries, stale)
	sp.changed()
	sp.mu.Unlock()

	eKeep, _ := sp.Reply(mainThread, "**标题**：看 [升级指南](https://example.com/doc) 里的 `config.yaml`，要继续吗？\n```sh\nrm -rf tmp\n```", "", []string{"继续", "取消"})
	eDismiss, _ := sp.Reply(mainThread, "要清理旧镜像吗？", "", []string{"清理", "保留"})

	// Subscribe to SSE wakeup channel to verify Dismiss broadcasts immediately.
	ch, unsub := sp.subscribe()
	defer unsub()
	sp.Dismiss(eDismiss.ID)
	select {
	case <-ch:
	default:
		t.Fatal("Dismiss did not notify subscribers")
	}

	// Reload from SQLite (simulating hub restart) without an extra periodic tick:
	// Dismiss flushes immediately, so eDismiss stays dismissed after restart.
	reloaded, err := loadState(db, dir)
	if err != nil {
		t.Fatal(err)
	}
	sp2 := &Super{s: srv, db: db, dir: dir, st: reloaded, subs: map[chan struct{}]bool{}}
	srv.sup = sp2

	snap := srv.superState(t.Context())
	if len(snap.Pending) != 1 || snap.Pending[0].ID != eKeep.ID {
		t.Fatalf("pending after restart = %+v, want only %s", snap.Pending, eKeep.ID)
	}
	wantSum := "标题：看 升级指南 里的 config.yaml，要继续吗？"
	if snap.Pending[0].Summary != wantSum {
		t.Fatalf("summary = %q, want %q", snap.Pending[0].Summary, wantSum)
	}

	// Verify collieQuoteLocked still resolves quotes for an older entry trimmed
	// from in-memory st.Entries (e.g. after scrolling back via /api/super/earlier).
	oldTarget, _ := sp2.Reply(mainThread, "很早以前的一条待确认消息", "", []string{"确认"})
	for i := 0; i < 610; i++ {
		sp2.mu.Lock()
		sp2.addEntryLocked("event", mainThread, fmt.Sprintf("worker-%d 完成了一轮", i), "w", "done")
		sp2.mu.Unlock()
	}
	sp2.flush() // saves to SQLite and trims st.Entries to 600
	sp2.mu.Lock()
	inMem := false
	for _, x := range sp2.st.Entries {
		if x.ID == oldTarget.ID {
			inMem = true
		}
	}
	q := sp2.collieQuoteLocked(oldTarget.ID)
	sp2.mu.Unlock()
	if inMem {
		t.Fatal("expected oldTarget to be trimmed from in-memory st.Entries")
	}
	if q == nil || q.Entry != oldTarget.ID || !strings.Contains(q.Text, "很早以前") {
		t.Fatalf("collieQuoteLocked fallback from SQLite failed: %+v", q)
	}
}

func TestReplyCheckPersistencePendingAndFourResolutions(t *testing.T) {
	t.Parallel()
	sp, db, call := newPendingTestEnv(t)

	// Non-main thread --check does not enter chat:main pending.
	if rec := call("POST", "/api/super/reply", map[string]any{
		"thread": "github:org/repo#12",
		"text":   "这条 PR 线程里的待办不进主会话提醒",
		"check":  true,
	}); rec.Code != 200 {
		t.Fatalf("reply status = %d", rec.Code)
	}
	if got := pendingIDs(t, call); len(got) != 0 {
		t.Fatalf("non-main --check pending = %v, want empty", got)
	}

	// Rule ①: --check without options enters pending; clicking「已处理」calls /api/super/dismiss.
	rec1 := call("POST", "/api/super/reply", map[string]any{
		"text":  "有 2 条需要你本人线下处理的审批待办，详见清单。",
		"check": true,
	})
	if rec1.Code != 200 {
		t.Fatalf("reply --check status = %d: %s", rec1.Code, rec1.Body.String())
	}
	var r1 struct {
		Entry string `json:"entry"`
	}
	json.Unmarshal(rec1.Body.Bytes(), &r1)
	if got := pendingIDs(t, call); !slices.Equal(got, []string{r1.Entry}) {
		t.Fatalf("pending after --check = %v, want [%s]", got, r1.Entry)
	}
	if rec := call("POST", "/api/super/dismiss", map[string]any{"id": r1.Entry}); rec.Code != 200 {
		t.Fatalf("dismiss --check status = %d", rec.Code)
	}
	if got := pendingIDs(t, call); len(got) != 0 {
		t.Fatalf("pending after dismiss = %v, want empty", got)
	}

	// Rule ②: explicit quote reply (re == e.ID) resolves --check, even across intervening Collie replies.
	cQuote, _ := sp.Reply(mainThread, "测试环境证书明天到期，请手动在控制台续签。", "", nil, true)
	sp.Reply(mainThread, "顺便说下：定时巡检照常跑完了。", "", nil)
	call("POST", "/api/super/say", map[string]any{"text": "巡检收到"})
	if got := pendingIDs(t, call); !slices.Equal(got, []string{cQuote.ID}) {
		t.Fatalf("cQuote should stay pending across intervening Collie reply, got %v", got)
	}
	call("POST", "/api/super/say", map[string]any{"text": "刚在控制台续好了", "re": cQuote.ID})
	if got := pendingIDs(t, call); len(got) != 0 {
		t.Fatalf("quoting cQuote should resolve it, got %v", got)
	}

	// Guard against false dismiss: a direct unquoted user message right after a pure --check
	// external todo (with or without worker events in between) must NOT silently clear it.
	cDirect, _ := sp.Reply(mainThread, "请手动批一下权限续期工单，批完点已处理即可。", "", nil, true)
	sp.mu.Lock()
	sp.addEntryLocked("event", mainThread, "worker-a 完成了一轮", "worker-a", "done")
	sp.mu.Unlock()
	if got := pendingIDs(t, call); !slices.Equal(got, []string{cDirect.ID}) {
		t.Fatalf("cDirect pending = %v, want [%s]", got, cDirect.ID)
	}
	call("POST", "/api/super/say", map[string]any{"text": "顺手帮我查下昨晚回归测试"})
	if got := pendingIDs(t, call); !slices.Equal(got, []string{cDirect.ID}) {
		t.Fatalf("unquoted follow-up must NOT clear pure --check todo, got %v", got)
	}
	// Explicit quote or dismiss resolves it cleanly.
	call("POST", "/api/super/say", map[string]any{"text": "工单批好了", "re": cDirect.ID})
	if got := pendingIDs(t, call); len(got) != 0 {
		t.Fatalf("explicit quote should resolve cDirect, got %v", got)
	}

	// Verify routerDoc steers plain updates away from both flags, reserves --check for
	// pure offline wrap-ups with no Collie follow-up, and routes follow-up-needed
	// offline actions (login re-test, approval continuation) to a one-tap --opt button
	// that clears the todo and wakes the router.
	for _, want := range []string{
		"Plain updates, finished deliverables, reports, or FYIs: pass neither `--opt` nor `--check`",
		"`--check` (never with `--opt`) only for a pure offline finish needing no",
		"follow-up from you (replying to someone else, closing an external matter alone)",
		"still needs you to verify or push the next step",
		`button labeled "Done — check/continue"`,
		"(「已办好，继续」)",
		"one tap clears the todo and wakes you to take over",
	} {
		if !strings.Contains(routerDoc, want) {
			t.Fatalf("routerDoc missing --check/--opt follow-up guidance %q", want)
		}
	}
	// The old wording wrongly grouped manual login under silent --check.
	if strings.Contains(routerDoc, "approving a ticket, manual login") {
		t.Fatalf("routerDoc must not present manual login as a --check-only example")
	}

	// Persistence across SQLite saveState/loadState and /api/super/earlier, plus 7-day cutoff.
	sp.mu.Lock()
	sp.st.Entries = append(sp.st.Entries, &Entry{
		ID: sp.st.nextID("e"), Role: "collie", Thread: mainThread,
		Text: "八天前的陈年 --check", At: time.Now().Add(-8 * 24 * time.Hour), Check: true,
	})
	sp.changed()
	sp.mu.Unlock()

	cKeep, _ := sp.Reply(mainThread, "测试环境密钥需要手动轮换。", "", nil, true)
	cIgnore, _ := sp.Reply(mainThread, "这条点 × 标为已处理。", "", nil, true)
	// Rule ④: × in pending bar calls Dismiss.
	sp.Dismiss(cIgnore.ID)
	sp.flush()

	reloaded, err := loadState(db, sp.dir)
	if err != nil {
		t.Fatal(err)
	}
	srv2 := &Server{token: "test-tok", home: sp.dir, web: fstest.MapFS{}}
	sp2 := &Super{s: srv2, db: db, dir: sp.dir, st: reloaded, subs: map[chan struct{}]bool{}}
	srv2.sup = sp2

	snap := srv2.superState(t.Context())
	if len(snap.Pending) != 1 || snap.Pending[0].ID != cKeep.ID || !snap.Pending[0].Check {
		t.Fatalf("reloaded pending = %+v, want only %s (check=true)", snap.Pending, cKeep.ID)
	}
	var foundCheck bool
	for _, e := range snap.Entries {
		if e.ID == cKeep.ID && e.Check {
			foundCheck = true
		}
	}
	if !foundCheck {
		t.Fatalf("reloaded entries missing Check=true for %s", cKeep.ID)
	}

	earlierRec := call("GET", "/api/super/earlier?before="+cIgnore.ID, nil)
	var earlierOut struct {
		Entries []*Entry `json:"entries"`
	}
	if err := json.Unmarshal(earlierRec.Body.Bytes(), &earlierOut); err != nil {
		t.Fatal(err)
	}
	var earlierHasCheck bool
	for _, e := range earlierOut.Entries {
		if e.ID == cKeep.ID && e.Check {
			earlierHasCheck = true
		}
	}
	if !earlierHasCheck {
		t.Fatalf("/api/super/earlier did not preserve Check=true for %s", cKeep.ID)
	}
}

func TestLaterPersistenceUnifiedSortCapAndCompatAlias(t *testing.T) {
	t.Parallel()
	sp, db, call := newPendingTestEnv(t)

	// Validation: empty id -> 400; unknown / event / user / other-thread entry -> 404.
	if rec := call("POST", "/api/super/later", map[string]any{"id": "", "on": true}); rec.Code != 400 {
		t.Fatalf("empty later status = %d, want 400", rec.Code)
	}
	if rec := call("POST", "/api/super/later", map[string]any{"id": "e999", "on": true}); rec.Code != 404 {
		t.Fatalf("unknown later status = %d, want 404", rec.Code)
	}
	sp.mu.Lock()
	evEntry := sp.addEntryLocked("event", mainThread, "worker-a 完成了一轮", "worker-a", "done")
	otherThread := &Entry{ID: sp.st.nextID("e"), Role: "collie", Thread: "github:org/repo#1", Text: "other", At: time.Now()}
	sp.st.Entries = append(sp.st.Entries, otherThread)
	// Older than 7 days: "later" naturally expires after 7 days just like opt/check.
	expiredCollie := &Entry{
		ID: sp.st.nextID("e"), Role: "collie", Thread: mainThread,
		Text: "两周前的旧进展报告",
		At:   time.Now().Add(-8 * 24 * time.Hour),
	}
	sp.st.Entries = append(sp.st.Entries, expiredCollie)
	sp.changed()
	sp.mu.Unlock()

	if rec := call("POST", "/api/super/later", map[string]any{"id": evEntry.ID, "on": true}); rec.Code != 404 {
		t.Fatalf("event later status = %d, want 404", rec.Code)
	}
	if rec := call("POST", "/api/super/later", map[string]any{"id": otherThread.ID, "on": true}); rec.Code != 404 {
		t.Fatalf("other-thread later status = %d, want 404", rec.Code)
	}

	// Human message cannot be marked "later" (Collie messages only).
	sayRec := call("POST", "/api/super/say", map[string]any{"text": "我自己的备忘消息"})
	if sayRec.Code != 200 {
		t.Fatalf("say status = %d", sayRec.Code)
	}
	var sayOut struct {
		Entry string `json:"entry"`
	}
	json.Unmarshal(sayRec.Body.Bytes(), &sayOut)
	if rec := call("POST", "/api/super/later", map[string]any{"id": sayOut.Entry, "on": true}); rec.Code != 404 {
		t.Fatalf("user-message later status = %d, want 404", rec.Code)
	}

	// Create items in reverse priority order (later newest, then check, then opt oldest)
	// to verify unified Pending sort: opt > check > later!
	base := time.Now().Add(-30 * time.Minute)
	optEntry, _ := sp.ReplyWithTopic(mainThread, "要现在开启夜间归档吗？", "", []string{"开启", "暂缓"}, false, nil, SourceMeta{}, false, "归档开关")
	chkEntry, _ := sp.ReplyWithTopic(mainThread, "请确认测试证书已续签。", "", nil, true, nil, SourceMeta{}, false, "证书续签")
	laterCollie, _ := sp.ReplyWithTopic(mainThread, "**架构结论**：见 [设计文档](https://example.com/arch) 第 3 节", "", nil, false, nil, SourceMeta{}, false, "架构设计")
	fileOnlyCollie, _ := sp.ReplyFiles(mainThread, "", "", nil, false, []string{"/tmp/demo/perf-report.pdf"})
	sp.mu.Lock()
	optEntry.At = base
	chkEntry.At = base.Add(5 * time.Minute)
	laterCollie.At = base.Add(10 * time.Minute)
	fileOnlyCollie.At = base.Add(15 * time.Minute)
	sp.mu.Unlock()

	ch, unsub := sp.subscribe()
	defer unsub()

	// Mark laterCollie via POST /api/super/later, fileOnlyCollie via compat alias POST /api/super/pin,
	// and expiredCollie too (verifying 7-day natural expiration).
	if rec := call("POST", "/api/super/later", map[string]any{"id": laterCollie.ID, "on": true}); rec.Code != 200 {
		t.Fatalf("later status = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := call("POST", "/api/super/pin", map[string]any{"id": fileOnlyCollie.ID, "pinned": true}); rec.Code != 200 {
		t.Fatalf("compat pin alias status = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := call("POST", "/api/super/later", map[string]any{"id": expiredCollie.ID, "on": true}); rec.Code != 200 {
		t.Fatalf("later expired status = %d", rec.Code)
	}
	// Idempotent repeat call keeps no duplicates.
	if rec := call("POST", "/api/super/later", map[string]any{"id": laterCollie.ID, "on": true}); rec.Code != 200 {
		t.Fatalf("repeat later status = %d", rec.Code)
	}
	select {
	case <-ch:
	default:
		t.Fatal("Later did not notify SSE subscribers")
	}

	getSnap := func(c func(string, string, any) *httptest.ResponseRecorder) superView {
		rec := c("GET", "/api/super", nil)
		if rec.Code != 200 {
			t.Fatalf("GET /api/super = %d", rec.Code)
		}
		var s superView
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	snap := getSnap(call)
	gotIDs := make([]string, 0, len(snap.Pending))
	gotKinds := make([]string, 0, len(snap.Pending))
	for _, p := range snap.Pending {
		gotIDs = append(gotIDs, p.ID)
		gotKinds = append(gotKinds, p.Kind)
	}
	wantIDs := []string{optEntry.ID, chkEntry.ID, fileOnlyCollie.ID, laterCollie.ID}
	wantKinds := []string{"opt", "check", "later", "later"}
	if !slices.Equal(gotIDs, wantIDs) || !slices.Equal(gotKinds, wantKinds) {
		t.Fatalf("unified pending = ids:%v kinds:%v, want ids:%v kinds:%v", gotIDs, gotKinds, wantIDs, wantKinds)
	}
	if snap.Pending[2].Summary != "perf-report.pdf" {
		t.Fatalf("file-card later summary = %q, want perf-report.pdf", snap.Pending[2].Summary)
	}
	if snap.Pending[3].Summary != "架构结论：见 设计文档 第 3 节" || snap.Pending[3].Topic != "架构设计" {
		t.Fatalf("laterCollie pending = %+v", snap.Pending[3])
	}

	// Dismissing a "later" item removes it from st.Later; re-marking it works again!
	call("POST", "/api/super/dismiss", map[string]any{"id": fileOnlyCollie.ID})
	if got := pendingIDs(t, call); slices.Contains(got, fileOnlyCollie.ID) {
		t.Fatalf("dismiss must clear later item %s, got %v", fileOnlyCollie.ID, got)
	}
	if rec := call("POST", "/api/super/later", map[string]any{"id": fileOnlyCollie.ID, "on": true}); rec.Code != 200 {
		t.Fatalf("re-later after dismiss failed: %d", rec.Code)
	}
	if got := pendingIDs(t, call); !slices.Contains(got, fileOnlyCollie.ID) {
		t.Fatalf("re-later after dismiss must restore item, got %v", got)
	}

	// Quoted follow-up reply auto-clears the corresponding "later" item!
	if rec := call("POST", "/api/super/say", map[string]any{"text": "关于架构文档第 3 节补充一下", "re": laterCollie.ID}); rec.Code != 200 {
		t.Fatalf("quoted follow-up status = %d", rec.Code)
	}
	if got := pendingIDs(t, call); slices.Contains(got, laterCollie.ID) {
		t.Fatalf("quoted follow-up must auto-clear later item %s, got %v", laterCollie.ID, got)
	}

	// Push 620 newer events and flush so optEntry, chkEntry, and fileOnlyCollie fall out of
	// in-memory st.Entries (trimmed to 600), then reload from SQLite herd.db.
	for i := 0; i < 620; i++ {
		sp.mu.Lock()
		sp.addEntryLocked("event", mainThread, fmt.Sprintf("worker-%d 完成了一轮", i), "w", "done")
		sp.mu.Unlock()
	}
	sp.flush()

	reloaded, err := loadState(db, sp.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range reloaded.Entries {
		if e.ID == fileOnlyCollie.ID {
			t.Fatal("expected fileOnlyCollie to be trimmed out of in-memory working window")
		}
	}
	srv2 := &Server{token: "test-tok", home: sp.dir, web: fstest.MapFS{}}
	sp2 := &Super{s: srv2, db: db, dir: sp.dir, st: reloaded, subs: map[chan struct{}]bool{}}
	srv2.sup = sp2

	snap2 := srv2.superState(t.Context())
	gotIDs2 := []string{}
	for _, p := range snap2.Pending {
		gotIDs2 = append(gotIDs2, p.ID)
	}
	if !slices.Equal(gotIDs2, []string{optEntry.ID, chkEntry.ID, fileOnlyCollie.ID}) {
		t.Fatalf("reloaded + SQLite fallback pending = %v, want [%s %s %s]", gotIDs2, optEntry.ID, chkEntry.ID, fileOnlyCollie.ID)
	}

	// Unmarking via compat alias is idempotent.
	for range 2 {
		if err := sp2.Later(fileOnlyCollie.ID, false); err != nil {
			t.Fatalf("unlater err = %v", err)
		}
	}
	// Verify maxLater (50) cap keeps the newest 50 items.
	sp2.DismissAll(mainThread, nil)
	var tailWant []string
	for i := 0; i < maxLater+5; i++ {
		e, _ := sp2.Reply(mainThread, fmt.Sprintf("later-cap-%d", i), "", nil)
		if err := sp2.Later(e.ID, true); err != nil {
			t.Fatalf("later cap %d: %v", i, err)
		}
		tailWant = append(tailWant, e.ID)
	}
	tailWant = tailWant[len(tailWant)-maxLater:]
	snapCap := srv2.superState(t.Context())
	if len(snapCap.Pending) != maxLater {
		t.Fatalf("later cap len = %d, want %d", len(snapCap.Pending), maxLater)
	}
	// Newest-first ordering: snapCap.Pending[0] is newest (tailWant[maxLater-1]), last is tailWant[0].
	if snapCap.Pending[0].ID != tailWant[maxLater-1] || snapCap.Pending[maxLater-1].ID != tailWant[0] {
		t.Fatalf("later cap bounds = [%s .. %s], want [%s .. %s]",
			snapCap.Pending[0].ID, snapCap.Pending[maxLater-1].ID, tailWant[maxLater-1], tailWant[0])
	}
}

func TestLegacyPinnedOneTimeMigrationToLater(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	db, err := openDB(filepath.Join(dir, "herd.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Now()
	st := defaultState(dir)
	add := func(e *Entry) *Entry {
		e.ID = st.nextID("e")
		e.Thread = mainThread
		st.Entries = append(st.Entries, e)
		return e
	}
	decidedOpt := add(&Entry{
		Role: "collie", Text: "已拍板的选项", Options: []string{"好", "不用"},
		Pick: &DecisionPick{State: "picked", Text: "好", At: now.Add(-1 * time.Hour)},
		At:   now.Add(-2 * time.Hour),
	})
	dismissedChk := add(&Entry{
		Role: "collie", Text: "已处理的待办", Check: true, At: now.Add(-2 * time.Hour),
	})
	st.Dismissed[dismissedChk.ID] = true
	openOpt := add(&Entry{
		Role: "collie", Text: "尚未拍板的选项", Options: []string{"推进", "暂缓"}, At: now.Add(-3 * time.Hour),
	})
	userMsg := add(&Entry{
		Role: "user", Text: "人类发的消息", At: now.Add(-2 * time.Hour),
	})
	oldCollie := add(&Entry{
		Role: "collie", Text: "十天前钉住的旧报告", At: now.Add(-10 * 24 * time.Hour),
	})
	freshCollie := add(&Entry{
		Role: "collie", Text: "两天前钉住的重点结论", At: now.Add(-48 * time.Hour),
	})

	if err := saveState(db, st, nil); err != nil {
		t.Fatal(err)
	}
	// Simulate legacy DB: delete kv.later & kv.pending_ids, seed kv.pinned with all 6 IDs.
	_, err = db.Exec(`DELETE FROM kv WHERE k IN ('later', 'pending_ids')`)
	if err != nil {
		t.Fatal(err)
	}
	legacyPinned, _ := json.Marshal([]string{
		decidedOpt.ID, dismissedChk.ID, openOpt.ID, userMsg.ID, oldCollie.ID, freshCollie.ID,
	})
	if _, err := db.Exec(`INSERT INTO kv(k,v) VALUES('pinned',?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, string(legacyPinned)); err != nil {
		t.Fatal(err)
	}

	// First load triggers one-time migration from kv.pinned -> kv.later.
	migrated, err := loadState(db, dir)
	if err != nil {
		t.Fatal(err)
	}
	// Decided/dismissed/open-opt/user must be dropped; oldCollie and freshCollie keep original timestamps.
	if !slices.Equal(migrated.Later, []string{oldCollie.ID, freshCollie.ID}) {
		t.Fatalf("migrated.Later = %v, want [%s %s]", migrated.Later, oldCollie.ID, freshCollie.ID)
	}

	srv := &Server{token: "tok", home: dir, web: fstest.MapFS{}}
	sp := &Super{s: srv, db: db, dir: dir, st: migrated, subs: map[chan struct{}]bool{}}
	srv.sup = sp
	snap := srv.superState(t.Context())
	// Pending has openOpt (opt) + freshCollie (later); oldCollie naturally expired past 7 days!
	if len(snap.Pending) != 2 || snap.Pending[0].ID != openOpt.ID || snap.Pending[0].Kind != "opt" ||
		snap.Pending[1].ID != freshCollie.ID || snap.Pending[1].Kind != "later" {
		t.Fatalf("post-migration pending = %+v, want [opt:%s, later:%s]", snap.Pending, openOpt.ID, freshCollie.ID)
	}
	if !snap.Pending[1].At.Equal(freshCollie.At.Truncate(0)) && snap.Pending[1].At.Unix() != freshCollie.At.Unix() {
		t.Fatalf("migrated later timestamp mutated: got %v, want %v", snap.Pending[1].At, freshCollie.At)
	}

	// Dismissing freshCollie and reloading must NOT re-migrate legacy kv.pinned (strictly one-time).
	sp.Dismiss(freshCollie.ID)
	reloaded2, err := loadState(db, dir)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(reloaded2.Later, freshCollie.ID) {
		t.Fatalf("legacy kv.pinned must not re-migrate after dismissal: reloaded2.Later=%v", reloaded2.Later)
	}
}

func TestPendingBeyond600WindowP1PersistenceAndExpiry(t *testing.T) {
	t.Parallel()
	sp, db, call := newPendingTestEnv(t)

	now := time.Now()
	optOld, _ := sp.ReplyWithTopic(mainThread, "跨 600 条窗口的拍板卡", "", []string{"执行", "延后"}, false, nil, SourceMeta{}, false, "窗口外拍板")
	chkOld, _ := sp.ReplyWithTopic(mainThread, "跨 600 条窗口的线下待办", "", nil, true, nil, SourceMeta{}, false, "窗口外待办")
	optChain, _ := sp.Reply(mainThread, "会被回复链关闭的拍板卡", "", []string{"继续", "停止"})
	optChainFollow, _ := sp.Reply(mainThread, "补充说明：按方案一即可。", optChain.ID, nil)
	expiredOpt, _ := sp.Reply(mainThread, "超过七天的拍板卡", "", []string{"是", "否"})

	// Resolve optChain via reply chain before pushing 650 entries.
	if rec := call("POST", "/api/super/say", map[string]any{"text": "按方案一推进", "re": optChainFollow.ID}); rec.Code != 200 {
		t.Fatalf("reply-chain resolve status = %d", rec.Code)
	}

	sp.mu.Lock()
	optOld.At = now.Add(-2 * 24 * time.Hour)
	chkOld.At = now.Add(-12 * time.Hour)
	expiredOpt.At = now.Add(-8 * 24 * time.Hour)
	sp.changed()
	sp.mu.Unlock()

	// Push 650 newer entries so ALL five cards above fall past the 600-entry memory window.
	for i := 0; i < 650; i++ {
		sp.mu.Lock()
		sp.addEntryLocked("event", mainThread, fmt.Sprintf("bg-event-%d", i), "w", "done")
		sp.mu.Unlock()
	}
	sp.flush()

	// Simulate Hub restart from SQLite.
	reloaded, err := loadState(db, sp.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range reloaded.Entries {
		if e.ID == optOld.ID || e.ID == chkOld.ID || e.ID == optChain.ID {
			t.Fatalf("expected %s to be trimmed beyond 600-entry memory window", e.ID)
		}
	}
	srv2 := &Server{token: "test-tok", home: sp.dir, web: fstest.MapFS{}}
	sp2 := &Super{s: srv2, db: db, dir: sp.dir, st: reloaded, subs: map[chan struct{}]bool{}}
	srv2.sup = sp2
	mux2 := http.NewServeMux()
	srv2.superRoutes(mux2)
	call2 := func(method, path string, body any) *httptest.ResponseRecorder {
		var rd *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		} else {
			rd = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rd)
		req.Header.Set("Authorization", "Bearer test-tok")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux2.ServeHTTP(rec, req)
		return rec
	}

	// Only optOld (opt) and chkOld (check) remain; expiredOpt expired by real timestamp,
	// and optChain did NOT resurrect after its user reply rolled off the 600-entry window!
	snap := srv2.superState(t.Context())
	if len(snap.Pending) != 2 ||
		snap.Pending[0].ID != optOld.ID || snap.Pending[0].Kind != "opt" || snap.Pending[0].Topic != "窗口外拍板" ||
		snap.Pending[1].ID != chkOld.ID || snap.Pending[1].Kind != "check" || snap.Pending[1].Topic != "窗口外待办" {
		t.Fatalf("off-window pending after reload = %+v, want [opt:%s, check:%s]", snap.Pending, optOld.ID, chkOld.ID)
	}

	// Tapping an option on off-window optOld settles it durably in SQLite (survives restart).
	if rec := call2("POST", "/api/super/say", map[string]any{"text": "执行", "re": optOld.ID, "pick": true}); rec.Code != 200 {
		t.Fatalf("pick off-window opt status = %d: %s", rec.Code, rec.Body.String())
	}
	// Dismissing off-window chkOld settles it durably too.
	if rec := call2("POST", "/api/super/dismiss", map[string]any{"id": chkOld.ID}); rec.Code != 200 {
		t.Fatalf("dismiss off-window check status = %d", rec.Code)
	}
	sp2.flush()

	reloaded3, err := loadState(db, sp.dir)
	if err != nil {
		t.Fatal(err)
	}
	srv3 := &Server{token: "test-tok", home: sp.dir, web: fstest.MapFS{}}
	sp3 := &Super{s: srv3, db: db, dir: sp.dir, st: reloaded3, subs: map[chan struct{}]bool{}}
	srv3.sup = sp3
	if snap3 := srv3.superState(t.Context()); len(snap3.Pending) != 0 {
		t.Fatalf("pending after resolving off-window items = %+v, want empty", snap3.Pending)
	}
	persistedOpt := loadEntryByID(db, optOld.ID)
	if persistedOpt == nil || persistedOpt.Pick == nil || persistedOpt.Pick.State != "picked" || persistedOpt.Pick.Text != "执行" {
		t.Fatalf("off-window picked entry not durably updated in SQLite: %+v", persistedOpt)
	}

	// Verify one-time bootstrap recovers an off-window unresolved --opt when kv.pending_ids is absent.
	optBoot, _ := sp3.Reply(mainThread, "升级前已掉出 600 窗口的待办", "", []string{"保留", "关闭"})
	for i := 0; i < 620; i++ {
		sp3.mu.Lock()
		sp3.addEntryLocked("event", mainThread, fmt.Sprintf("boot-ev-%d", i), "w", "done")
		sp3.mu.Unlock()
	}
	sp3.flush()
	if _, err := db.Exec(`DELETE FROM kv WHERE k = 'pending_ids'`); err != nil {
		t.Fatal(err)
	}
	reloadedBoot, err := loadState(db, sp.dir)
	if err != nil {
		t.Fatal(err)
	}
	srvBoot := &Server{token: "test-tok", home: sp.dir, web: fstest.MapFS{}}
	spBoot := &Super{s: srvBoot, db: db, dir: sp.dir, st: reloadedBoot, subs: map[chan struct{}]bool{}}
	srvBoot.sup = spBoot
	snapBoot := srvBoot.superState(t.Context())
	if len(snapBoot.Pending) != 1 || snapBoot.Pending[0].ID != optBoot.ID {
		t.Fatalf("bootstrap off-window pending = %+v, want [%s]", snapBoot.Pending, optBoot.ID)
	}
}

func TestBriefingFormatAndStaleFollowSkipLater(t *testing.T) {
	t.Parallel()
	// 1) formatPendingSignalLine reports later items separately from opt/check.
	if got := formatPendingSignalLine([]PendingItem{{ID: "e1", Kind: "opt"}}); !strings.Contains(got, "待拍板/待确认卡片（1 项：e1）") || strings.Contains(got, "稍后看") {
		t.Fatalf("opt-only signal line = %q", got)
	}
	if got := formatPendingSignalLine([]PendingItem{{ID: "e2", Kind: "later"}}); !strings.Contains(got, "稍后看消息（1 项：e2）") || strings.Contains(got, "待拍板") {
		t.Fatalf("later-only signal line = %q", got)
	}
	both := formatPendingSignalLine([]PendingItem{{ID: "e1", Kind: "opt"}, {ID: "e2", Kind: "check"}, {ID: "e3", Kind: "later"}})
	if !strings.Contains(both, "待拍板/待确认卡片（2 项：e1、e2）") || !strings.Contains(both, "另标记稍后看（1 项：e3）") {
		t.Fatalf("mixed signal line = %q", both)
	}

	// 2) evalStaleFollowGate strictly skips >24h later items (never nags).
	sp, _, _ := newPendingTestEnv(t)
	now := time.Now()
	laterOld, _ := sp.Reply(mainThread, "两天前标了稍后看的长报告", "", nil)
	sp.mu.Lock()
	laterOld.At = now.Add(-36 * time.Hour)
	sp.mu.Unlock()
	if err := sp.Later(laterOld.ID, true); err != nil {
		t.Fatal(err)
	}
	sig := sp.evalStaleFollowGate(now)
	if sig.Fired {
		t.Fatalf("stale-follow must skip >24h later items, got fired=%v summary=%v", sig.Fired, sig.Summary)
	}
}

func TestReversibleApplyRecommendedAndCheck24hFadeout(t *testing.T) {
	t.Parallel()
	// 1) CLI parseReply --reversible flag (default omitted/false; true when passed).
	bodyDef, err := parseReply([]string{"--opt", "继续", "--opt", "暂停", "默认不可批处理"}, nil, true)
	if err != nil {
		t.Fatalf("parseReply default: %v", err)
	}
	if _, has := bodyDef["reversible"]; has {
		t.Fatalf("default parseReply must omit reversible, got %+v", bodyDef)
	}
	bodyRev, err := parseReply([]string{"去重阈值定 0.85？", "--opt", "0.85", "--opt", "0.9", "--reversible"}, nil, true)
	if err != nil {
		t.Fatalf("parseReply --reversible: %v", err)
	}
	if rev, ok := bodyRev["reversible"].(bool); !ok || !rev {
		t.Fatalf("parseReply --reversible = %+v, want reversible=true", bodyRev)
	}

	// 2) End-to-end HTTP API + SQLite persistence + cost priority + batch hard-rejection + 24h check fadeout.
	sp, db, call := newPendingTestEnv(t)
	now := time.Now()

	// Create: irreversible opt, 2 reversible opts, 1 fresh check (6h), 1 stale check (25h), 1 later (48h).
	rIrrev := call("POST", "/api/super/reply", map[string]any{
		"text": "正式发版合并上线？", "topic": "正式发版", "options": []string{"上线", "再等等"},
	})
	if rIrrev.Code != 200 {
		t.Fatalf("reply irrev = %d: %s", rIrrev.Code, rIrrev.Body.String())
	}
	var irrevResp struct{ Entry string }
	_ = json.Unmarshal(rIrrev.Body.Bytes(), &irrevResp)

	rRev1 := call("POST", "/api/super/reply", map[string]any{
		"text": "去重阈值定 0.85 还是 0.9？", "topic": "语料去重", "options": []string{"0.85", "0.9"}, "reversible": true,
	})
	if rRev1.Code != 200 {
		t.Fatalf("reply rev1 = %d: %s", rRev1.Code, rRev1.Body.String())
	}
	var rev1Resp struct{ Entry string }
	_ = json.Unmarshal(rRev1.Body.Bytes(), &rev1Resp)

	rRev2 := call("POST", "/api/super/reply", map[string]any{
		"text": "清理已合并的旧分支？", "topic": "分支维护", "options": []string{"清理", "保留"}, "reversible": true,
	})
	if rRev2.Code != 200 {
		t.Fatalf("reply rev2 = %d: %s", rRev2.Code, rRev2.Body.String())
	}
	var rev2Resp struct{ Entry string }
	_ = json.Unmarshal(rRev2.Body.Bytes(), &rev2Resp)

	chkFresh, _ := sp.Reply(mainThread, "6 小时前的待办确认", "", nil, true)
	chkStale, _ := sp.Reply(mainThread, "25 小时前的过期 check 待办", "", nil, true)
	laterEnt, _ := sp.Reply(mainThread, "48 小时前标记稍后看的报告", "", nil)
	if err := sp.Later(laterEnt.ID, true); err != nil {
		t.Fatal(err)
	}
	// Quota switch card must NEVER be eligible for batch apply-recommended.
	sp.mu.Lock()
	swEnt := &Entry{
		ID: sp.st.nextID("e"), Role: "collie", Thread: mainThread, Text: "配额切引擎", At: now,
		Options: []string{"切到 Claude"}, Reversible: true,
		SwitchOptions: []RouterSwitchOption{{Label: "切到 Claude", Kind: "claude"}},
	}
	sp.st.Entries = append(sp.st.Entries, swEnt)
	sp.trackPendingLocked(swEnt.ID)
	for _, e := range sp.st.Entries {
		switch e.ID {
		case chkFresh.ID:
			e.At = now.Add(-6 * time.Hour)
		case chkStale.ID:
			e.At = now.Add(-25 * time.Hour)
		case laterEnt.ID:
			e.At = now.Add(-48 * time.Hour)
		}
	}
	sp.changed()
	sp.mu.Unlock()
	sp.flush()

	// Verify /api/super pending:
	// - chkStale (>24h) faded out of pending, but remains in entries!
	// - Priority: non-reversible opt (swEnt, irrevResp) > reversible opt (rev2, rev1) > check (chkFresh) > later (laterEnt).
	// - Reversible flag propagated accurately (true only on rev1 & rev2; false on irrev and swEnt).
	snapRec := call("GET", "/api/super", nil)
	var snap superView
	if err := json.Unmarshal(snapRec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	var sawStaleInEntries bool
	for _, e := range snap.Entries {
		if e.ID == chkStale.ID {
			sawStaleInEntries = true
		}
	}
	if !sawStaleInEntries {
		t.Fatalf("25h check entry %s must remain in chat entries after fading out of pending", chkStale.ID)
	}
	pendByID := map[string]PendingItem{}
	pendOrder := make([]string, 0, len(snap.Pending))
	for _, p := range snap.Pending {
		pendByID[p.ID] = p
		pendOrder = append(pendOrder, p.ID)
	}
	if _, ok := pendByID[chkStale.ID]; ok {
		t.Fatalf("25h --check %s must auto-fade from pending queue", chkStale.ID)
	}
	if _, ok := pendByID[chkFresh.ID]; !ok {
		t.Fatalf("6h --check %s must stay in pending queue", chkFresh.ID)
	}
	if _, ok := pendByID[laterEnt.ID]; !ok {
		t.Fatalf("48h later %s must stay in pending queue (7d window)", laterEnt.ID)
	}
	if pendByID[irrevResp.Entry].Reversible {
		t.Fatalf("irrev entry must have reversible=false")
	}
	if pendByID[swEnt.ID].Reversible {
		t.Fatalf("quota-switch entry must have PendingItem.Reversible=false")
	}
	if !pendByID[rev1Resp.Entry].Reversible || !pendByID[rev2Resp.Entry].Reversible {
		t.Fatalf("rev entries must have reversible=true: %+v", pendByID)
	}
	idxIrrev := slices.Index(pendOrder, irrevResp.Entry)
	idxRev1 := slices.Index(pendOrder, rev1Resp.Entry)
	idxRev2 := slices.Index(pendOrder, rev2Resp.Entry)
	idxChk := slices.Index(pendOrder, chkFresh.ID)
	idxLater := slices.Index(pendOrder, laterEnt.ID)
	if !(idxIrrev >= 0 && idxIrrev < idxRev2 && idxRev2 < idxRev1 && idxRev1 < idxChk && idxChk < idxLater) {
		t.Fatalf("unexpected cost priority order = %v (irrev=%d rev2=%d rev1=%d chk=%d later=%d)",
			pendOrder, idxIrrev, idxRev2, idxRev1, idxChk, idxLater)
	}

	// 3) Hard-reject batch apply-recommended when explicit ids include ANY unsafe target.
	for name, badIDs := range map[string][]string{
		"non-reversible opt mixed with reversible": {rev1Resp.Entry, irrevResp.Entry},
		"terminal approval id":                     {"ask:w8:p1"},
		"raw pane id":                              {"w8:p1"},
		"check card":                               {chkFresh.ID},
		"later item":                               {laterEnt.ID},
		"quota-switch card":                        {swEnt.ID},
	} {
		rec := call("POST", "/api/super/apply-recommended", map[string]any{"ids": badIDs})
		if rec.Code != 400 {
			t.Fatalf("%s: status = %d, want 400 (%s)", name, rec.Code, rec.Body.String())
		}
	}
	// Atomicity check: rev1 was NEVER mutated by the rejected mixed batch above.
	if got := pendingIDs(t, call); !slices.Contains(got, rev1Resp.Entry) {
		t.Fatalf("rejected batch must not mutate rev1, pending=%v", got)
	}

	// 4) Batch apply-recommended with empty ids applies ONLY rev1 + rev2 (first option each).
	recApply := call("POST", "/api/super/apply-recommended", map[string]any{"thread": mainThread})
	if recApply.Code != 200 {
		t.Fatalf("apply-recommended status = %d: %s", recApply.Code, recApply.Body.String())
	}
	var applyResp struct {
		OK      bool                         `json:"ok"`
		Count   int                          `json:"count"`
		Applied []AppliedRecommendedDecision `json:"applied"`
	}
	if err := json.Unmarshal(recApply.Body.Bytes(), &applyResp); err != nil {
		t.Fatal(err)
	}
	if !applyResp.OK || applyResp.Count != 2 || len(applyResp.Applied) != 2 {
		t.Fatalf("apply-recommended resp = %+v, want 2 applied", applyResp)
	}
	gotOpt := map[string]string{}
	for _, a := range applyResp.Applied {
		gotOpt[a.ID] = a.Option
		if a.Trigger == "" {
			t.Fatalf("applied %s missing router trigger", a.ID)
		}
	}
	if gotOpt[rev1Resp.Entry] != "0.85" || gotOpt[rev2Resp.Entry] != "清理" {
		t.Fatalf("applied options = %+v, want rev1=0.85, rev2=清理", gotOpt)
	}

	// Non-reversible opt, switch card, check, and later MUST remain untouched!
	rem := pendingIDs(t, call)
	for _, keep := range []string{irrevResp.Entry, swEnt.ID, chkFresh.ID, laterEnt.ID} {
		if !slices.Contains(rem, keep) {
			t.Fatalf("apply-recommended wrongly cleared %s; remaining=%v", keep, rem)
		}
	}
	if slices.Contains(rem, rev1Resp.Entry) || slices.Contains(rem, rev2Resp.Entry) {
		t.Fatalf("reversible items should be cleared after apply-recommended; remaining=%v", rem)
	}

	// Idempotent repeat call returns 0 applied with 200 OK.
	recAgain := call("POST", "/api/super/apply-recommended", map[string]any{"thread": mainThread})
	if recAgain.Code != 200 {
		t.Fatalf("repeat apply-recommended status = %d", recAgain.Code)
	}
	var againResp struct{ Count int }
	_ = json.Unmarshal(recAgain.Body.Bytes(), &againResp)
	if againResp.Count != 0 {
		t.Fatalf("repeat apply-recommended count = %d, want 0", againResp.Count)
	}

	// Verify SQLite persistence of Reversible & Pick across reload.
	reloaded, err := loadState(db, sp.dir)
	if err != nil {
		t.Fatal(err)
	}
	var sawRev1Persisted bool
	for _, e := range reloaded.Entries {
		if e.ID == rev1Resp.Entry && e.Reversible && e.Pick != nil && e.Pick.State == "picked" && e.Pick.Text == "0.85" {
			sawRev1Persisted = true
		}
	}
	if !sawRev1Persisted {
		t.Fatalf("reloaded entries missing persisted reversible pick for %s", rev1Resp.Entry)
	}
}
