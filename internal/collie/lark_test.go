package collie

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLarkJumpURL(t *testing.T) {
	cases := map[string]string{
		"":                                    "",
		"http://hub:7788/#/collie":            "http://hub:7788/?lk_mobile_jump_to_browser=true&lk_jump_to_browser=true#/collie",
		"http://hub:7788":                     "http://hub:7788/?lk_mobile_jump_to_browser=true&lk_jump_to_browser=true",
		"https://collie.example/app?x=1#/p/2": "https://collie.example/app?x=1&lk_mobile_jump_to_browser=true&lk_jump_to_browser=true#/p/2",
	}
	for in, want := range cases {
		got := larkJumpURL(in)
		if got != want {
			t.Fatalf("larkJumpURL(%q) = %q, want %q", in, got, want)
		}
		// Idempotent when called a second time.
		if got2 := larkJumpURL(got); got2 != want {
			t.Fatalf("second larkJumpURL(%q) = %q, want %q", got, got2, want)
		}
	}
}

func TestCardSummary(t *testing.T) {
	got := cardSummary([]notice{{text: "写完了"}, {tone: "blocked", text: "测试：**fix-flaky-test** 在等你批准 `go test`"}, {text: "### 后面的"}})
	if want := "测试：fix-flaky-test 在等你批准 go test"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := cardSummary([]notice{{text: "\n- **完成**：好了"}}); got != "完成：好了" {
		t.Errorf("got %q", got)
	}
}

func TestQuote(t *testing.T) {
	sp := &Super{st: &State{Workers: map[string]*Worker{"rn": {Name: "rn", Task: "写发布说明"}}}}
	sp.st.Entries = []*Entry{{ID: "e1", Role: "user", Text: "查一下分页\n\n附件：\n/x/a.png\n\n[The human picked where this runs: spawn with --kind codex]"}}
	sp.st.Triggers = []*Trigger{
		{ID: "t1", Source: "chat", Ref: "e1"},
		{ID: "t2", Source: "worker", From: "rn", Ref: "rn"},
		{ID: "t3", Source: "timer", Text: "每天看一眼 CI"},
	}
	cases := map[string]string{"#t1": "你：查一下分页 📎", "e1": "你：查一下分页 📎", "t2": "rn：写发布说明", "t3": "定时：每天看一眼 CI"}
	for id, want := range cases {
		q := sp.quoteLocked(id)
		if q == nil || q.line() != want {
			t.Errorf("%s: got %+v, want %q", id, q, want)
		}
	}
	if sp.quoteLocked("t99") != nil || sp.quoteLocked("") != nil {
		t.Error("unknown ids should give no quote")
	}
}

func TestCollieQuote(t *testing.T) {
	sp := &Super{st: &State{Entries: []*Entry{{ID: "e1", Role: "collie", Text: "要我开 PR 吗？"}, {ID: "e2", Role: "user", Text: "x"}}}}
	if q := sp.collieQuoteLocked("e1"); q == nil || q.line() != "Collie：要我开 PR 吗？" {
		t.Errorf("got %+v", q)
	}
	if sp.collieQuoteLocked("e2") != nil || sp.collieQuoteLocked("") != nil {
		t.Error("only Collie's messages are quoted")
	}
}

func TestLarkCardsIncludeHomepageFooter(t *testing.T) {
	checkCard := func(t *testing.T, name, raw string) {
		t.Helper()
		var doc struct {
			Schema string `json:"schema"`
			Body   struct {
				Elements []map[string]any `json:"elements"`
			} `json:"body"`
		}
		if err := json.Unmarshal([]byte(raw), &doc); err != nil {
			t.Fatalf("%s: unmarshal card: %v\n%s", name, err, raw)
		}
		if doc.Schema != "2.0" {
			t.Fatalf("%s: schema = %q, want 2.0", name, doc.Schema)
		}
		n := len(doc.Body.Elements)
		if n < 3 {
			t.Fatalf("%s: expected >=3 elements including footer, got %d", name, n)
		}
		if doc.Body.Elements[n-2]["tag"] != "hr" {
			t.Fatalf("%s: element[%d] tag = %v, want hr", name, n-2, doc.Body.Elements[n-2]["tag"])
		}
		foot := doc.Body.Elements[n-1]
		if foot["tag"] != "markdown" || foot["text_size"] != "notation" {
			t.Fatalf("%s: unexpected footer element: %#v", name, foot)
		}
		content, _ := foot["content"].(string)
		for _, want := range []string{"Collie · 你的个人 Super Agent", "[官网主页](https://lihuanyu0w0.github.io/collie/)"} {
			if !strings.Contains(content, want) {
				t.Fatalf("%s: footer missing %q: %q", name, want, content)
			}
		}
		if strings.Contains(content, "放牧一群 Agent") {
			t.Fatalf("%s: footer still contains retired slogan: %q", name, content)
		}
		if !isLarkFooterLine(content) {
			t.Fatalf("%s: isLarkFooterLine must match current footer: %q", name, content)
		}
	}

	if !isLarkFooterLine("Collie · 你的个人 Super Agent · [官网主页](" + collieHomepageURL + ")") {
		t.Fatal("isLarkFooterLine must match plain-text new footer")
	}
	if !isLarkFooterLine("<font color='grey'>Collie · 在手机上养边牧，放牧一群 Agent · </font>[官网主页](" + collieHomepageURL + ")") {
		t.Fatal("isLarkFooterLine must stay backward-compatible with legacy cards")
	}

	checkCard(t, "larkCard", larkCard([]notice{{text: "你好"}}, "http://hub:7788/#/collie"))

	entryRaw, err := marshalCardJSON(buildFeishuEntryCard(&Entry{ID: "e1", Text: "完成了"}, "http://hub:7788/#/collie", ""))
	if err != nil {
		t.Fatal(err)
	}
	checkCard(t, "buildFeishuEntryCard", entryRaw)

	testRaw, err := marshalCardJSON(buildFeishuTestCard("http://hub:7788/#/collie"))
	if err != nil {
		t.Fatal(err)
	}
	checkCard(t, "buildFeishuTestCard", testRaw)

	noticeRaw, err := marshalCardJSON(buildFeishuNoticeCard("Collie · 配对成功", "green", "已配对", "http://hub:7788/#/collie"))
	if err != nil {
		t.Fatal(err)
	}
	checkCard(t, "buildFeishuNoticeCard", noticeRaw)
}

func TestLarkStatusCardHeaderNoRedundantColliePrefix(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		raw         string
		wantTitle   string
		wantTpl     string
		wantSub     string
		wantHas     bool
		wantSummary string
	}{
		{
			name: "orange single card with topic merges into title and keeps readable worker label in subtitle",
			raw: larkCard([]notice{{
				topic:       "发版打磨",
				workerLabel: "橙红卡主标题去重",
				options:     []string{"立即发版", "再看看"},
				text:        "是否立即执行正式发版？",
			}}, ""),
			wantTitle:   "发版打磨 · 需要你",
			wantTpl:     "orange",
			wantSub:     "橙红卡主标题去重",
			wantHas:     true,
			wantSummary: "是否立即执行正式发版？",
		},
		{
			name: "orange untagged card falls back to 需要你 and omits body-duplicate subtitle",
			raw: larkCard([]notice{{
				check: true,
				text:  "请确认回滚预案是否完整。",
			}}, ""),
			wantTitle:   "需要你",
			wantTpl:     "orange",
			wantSub:     "",
			wantHas:     false,
			wantSummary: "请确认回滚预案是否完整。",
		},
		{
			name: "red single card with topic merges into title and omits body-duplicate subtitle",
			raw: larkCard([]notice{{
				topic: "发布巡检",
				tone:  "error",
				text:  "校验 checksums.txt 失败。",
			}}, ""),
			wantTitle:   "发布巡检 · 出错了",
			wantTpl:     "red",
			wantSub:     "",
			wantHas:     false,
			wantSummary: "校验 checksums.txt 失败。",
		},
		{
			name: "red untagged card falls back to 出错了 and omits body-duplicate subtitle",
			raw: larkCard([]notice{{
				tone: "error",
				text: "构建任务意外退出。",
			}}, ""),
			wantTitle:   "出错了",
			wantTpl:     "red",
			wantSub:     "",
			wantHas:     false,
			wantSummary: "构建任务意外退出。",
		},
		{
			name: "orange multi-topic batch compacts topics in title and shows count only in subtitle",
			raw: larkCard([]notice{
				{topic: "发版上线", options: []string{"继续", "回滚"}, text: "是否继续？"},
				{topic: "数据库迁移", check: true, text: "请核对索引"},
				{topic: "监控告警", text: "已收敛"},
			}, ""),
			wantTitle:   "发版上线等 3 个话题 · 需要你",
			wantTpl:     "orange",
			wantSub:     "待你拍板（2 项）",
			wantHas:     true,
			wantSummary: "请核对索引",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			doc := parseCardDoc(t, tc.raw)
			gotTit, gotTpl := cardHeaderTitle(t, doc)
			if gotTit != tc.wantTitle || gotTpl != tc.wantTpl {
				t.Fatalf("header = (%q, %q), want (%q, %q)", gotTit, gotTpl, tc.wantTitle, tc.wantTpl)
			}
			if strings.HasPrefix(gotTit, "Collie · ") {
				t.Fatalf("status card title must not repeat Collie prefix: %q", gotTit)
			}
			gotSub, has := cardHeaderSubtitle(doc)
			if has != tc.wantHas || gotSub != tc.wantSub {
				t.Fatalf("subtitle = (%q, %v), want (%q, %v)", gotSub, has, tc.wantSub, tc.wantHas)
			}
			if doc.Config.Summary.Content != tc.wantSummary {
				t.Fatalf("config.summary.content = %q, want %q", doc.Config.Summary.Content, tc.wantSummary)
			}
		})
	}

	// Resolved grey card (with and without topic) via buildFeishuEntryCard keeps clean header without duplicating body in subtitle.
	resolvedTagged, err := marshalCardJSON(buildFeishuEntryCard(&Entry{
		ID:      "e_res_1",
		Topic:   "发版打磨",
		Text:    "是否立即执行正式发版？",
		Options: []string{"立即发版", "再看看"},
	}, "", "已选择：立即发版"))
	if err != nil {
		t.Fatal(err)
	}
	resDoc := parseCardDoc(t, resolvedTagged)
	if tit, tpl := cardHeaderTitle(t, resDoc); tit != "发版打磨 · 已处理" || tpl != "grey" {
		t.Fatalf("resolved tagged header = (%q, %q), want (发版打磨 · 已处理, grey)", tit, tpl)
	}
	if sub, has := cardHeaderSubtitle(resDoc); has {
		t.Fatalf("resolved tagged subtitle = (%q, %v), want omitted", sub, has)
	}
	if resDoc.Config.Summary.Content != "是否立即执行正式发版？" {
		t.Fatalf("resolved tagged summary = %q, want 是否立即执行正式发版？", resDoc.Config.Summary.Content)
	}

	resolvedUntagged, err := marshalCardJSON(buildFeishuEntryCard(&Entry{
		ID:    "e_res_2",
		Text:  "请确认回滚预案。",
		Check: true,
	}, "", "已标记处理"))
	if err != nil {
		t.Fatal(err)
	}
	resUntaggedDoc := parseCardDoc(t, resolvedUntagged)
	if tit, tpl := cardHeaderTitle(t, resUntaggedDoc); tit != "已处理" || tpl != "grey" {
		t.Fatalf("resolved untagged header = (%q, %q), want (已处理, grey)", tit, tpl)
	}
	if sub, has := cardHeaderSubtitle(resUntaggedDoc); has {
		t.Fatalf("resolved untagged subtitle = (%q, %v), want omitted", sub, has)
	}
	if resUntaggedDoc.Config.Summary.Content != "请确认回滚预案。" {
		t.Fatalf("resolved untagged summary = %q, want 请确认回滚预案。", resUntaggedDoc.Config.Summary.Content)
	}
}
