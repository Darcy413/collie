package collie

import (
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestDreamSkillFullExtractionUntruncatedAndAttentionSeparation(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("CST", 8*3600)
	sp, _, _ := newPendingTestEnv(t)

	longCreate := "release-preflight（沉淀发版前四步校验：1. 核对 git working tree 干净与目标分支对齐；2. 跑通 go test -race 与前端静态检查；3. 校验 CHANGELOG Client / API Changes 段落完整；4. 生成可复现校验摘要并在异常时阻断发布流程，绝不跳过任何前置检查项）"
	longFix := "calendar-sync（修改 parseTimezoneOffset 步骤：当远端接口返回空时区、非标准缩写时区或请求报错/超时时，先按 IANA 映射表归一化，再安全回退到配置默认时区并补充指数退避重试上限、日志告警和跨夏令时边界单测，彻底避免静默偏移一小时导致日程错位与重复提醒）"
	enFix := "issue-triage (update fetchComments pagination step to pass cursor token, retry on 429 error, and preserve thread order without dropping nested replies)"

	if len([]rune(longCreate)) <= 140 {
		t.Fatalf("test fixture longCreate rune len = %d, want >140", len([]rune(longCreate)))
	}
	if len([]rune(longFix)) <= 140 {
		t.Fatalf("test fixture longFix rune len = %d, want >140", len([]rune(longFix)))
	}

	journal := strings.Join([]string{
		"整理了记忆并归档 2 个完成任务。",
		"可做成 skill：" + longCreate + "、db-readonly-audit（沉淀只读查询模板与行上限校验）。",
		"**可改进 skill：** " + longFix,
		"Skills to fix:",
		"- " + enFix,
		"Skill candidates: 无",
		"",
		"```markdown",
		"可做成 skill：code-fence-ignored（示例代码块中不应解析）",
		"```",
		"",
		"- 待关注：工作盘可用空间低于 9%，存在 4 个未合并临时 worktree 待确认。",
		"- 常规清理：已清理 1 个孤儿 socket。",
	}, "\n")

	at := time.Date(2026, 11, 24, 4, 5, 0, 0, loc)
	dreamsDir := filepath.Join(sp.routerDir(), "dreams")
	journalPath := filepath.Join(dreamsDir, journalName(at)+".md")
	mustWriteFileWithMod(t, journalPath, journal, at)

	// dreamSummary must still extract the concise first prose line cleanly.
	if got := dreamSummary(journalPath); got != "整理了记忆并归档 2 个完成任务。" {
		t.Fatalf("dreamSummary = %q", got)
	}

	// dreamAttentionLines & latestDreamAttention must focus strictly on real
	// environment anomalies/attention items and NEVER mix or truncate skill lines
	// (even though the skill lines contain words like "报错", "超时", "error").
	hits := dreamAttentionLines(journal)
	if len(hits) != 1 || !strings.Contains(hits[0], "工作盘可用空间低于 9%") {
		t.Fatalf("dreamAttentionLines = %v, want only the 1 real attention line", hits)
	}
	for _, h := range hits {
		for _, leaked := range []string{"release-preflight", "calendar-sync", "issue-triage", "db-readonly-audit"} {
			if strings.Contains(h, leaked) {
				t.Fatalf("dreamAttentionLines leaked skill %q into %q", leaked, h)
			}
		}
	}
	if dName, dHits := sp.latestDreamAttention(at.Add(-time.Hour), loc); dName != journalName(at)+".md" || len(dHits) != 1 {
		t.Fatalf("latestDreamAttention = (%q, %v), want (%q, 1 attention line)", dName, dHits, journalName(at)+".md")
	}

	// Skill-only journal with error/todo words inside skill descriptions must
	// yield ZERO dreamAttentionLines so morning_brief stays clean.
	skillOnlyJournal := strings.Join([]string{
		"精简了指令并归档 1 个任务。",
		"可改进 skill：",
		"- sync-worker（修复超时报错与 todo 漏扫问题）",
		"",
		"- 常规巡检一切正常。",
	}, "\n")
	if onlyHits := dreamAttentionLines(skillOnlyJournal); len(onlyHits) != 0 {
		t.Fatalf("skill-only journal falsely triggered dreamAttentionLines: %v", onlyHits)
	}

	// Finish dream and verify complete untruncated extraction into kv.
	sp.finishDream(context.Background(), &dreamRun{at: at, reason: "nightly"}, true)
	items := sp.dreamSkillSuggestions()
	if len(items) != 4 {
		t.Fatalf("extracted items = %d, want 4: %+v", len(items), items)
	}
	byKey := map[string]DreamSkillSuggestion{}
	for _, it := range items {
		byKey[it.Key] = it
	}
	if got, ok := byKey["create:release-preflight"]; !ok || got.Raw != longCreate || got.Kind != dreamSkillKindCreate || got.Status != dreamSkillStatusPending || got.Source != "dreams/"+journalName(at)+".md" {
		t.Fatalf("create:release-preflight mismatch: ok=%v item=%+v", ok, got)
	}
	if got, ok := byKey["create:db-readonly-audit"]; !ok || !strings.Contains(got.Raw, "只读查询模板") || got.Status != dreamSkillStatusPending {
		t.Fatalf("create:db-readonly-audit mismatch: ok=%v item=%+v", ok, got)
	}
	if got, ok := byKey["fix:calendar-sync"]; !ok || got.Raw != longFix || got.Kind != dreamSkillKindFix || got.Status != dreamSkillStatusPending {
		t.Fatalf("fix:calendar-sync mismatch: ok=%v item=%+v", ok, got)
	}
	if got, ok := byKey["fix:issue-triage"]; !ok || got.Raw != enFix || got.Kind != dreamSkillKindFix || got.Status != dreamSkillStatusPending {
		t.Fatalf("fix:issue-triage mismatch: ok=%v item=%+v", ok, got)
	}
	if _, leaked := byKey["create:code-fence-ignored"]; leaked {
		t.Fatalf("code fence example was erroneously parsed as a skill suggestion")
	}

	// Trigger daytime card and verify the prompt carries full untruncated text.
	sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 24, 9, 5, 0, 0, loc), nil, false)
	trigs := routineTriggers(sp, "routine:"+routineDreamSkills)
	if len(trigs) != 1 {
		t.Fatalf("routine:dream_skills triggers = %d, want 1", len(trigs))
	}
	for _, full := range []string{longCreate, longFix, enFix, "Skill 演进", "--opt", "--re"} {
		if !strings.Contains(trigs[0].Text, full) {
			t.Fatalf("routine:dream_skills prompt missing %q:\n%s", full, trigs[0].Text)
		}
	}
}

func TestDreamSkillKVPersistenceDedupAndNo24hEvaporation(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("CST", 8*3600)
	sp, db, _ := newPendingTestEnv(t)
	sp.mu.Lock()
	sp.st.Settings.MorningBrief = &RoutineConfig{Enabled: true, At: "09:00"}
	sp.st.Settings.WeeklyReview = &RoutineConfig{Enabled: false, Day: "mon", At: "09:00"}
	sp.st.Settings.StaleFollow = &RoutineConfig{Enabled: false, At: "17:30"}
	sp.st.Settings.ProactiveCheckin = &RoutineConfig{Enabled: false, StartAt: "09:00", EndAt: "22:00", IntervalHours: 4}
	sp.mu.Unlock()

	night1 := time.Date(2026, 11, 24, 4, 0, 0, 0, loc)
	dreamsDir := filepath.Join(sp.routerDir(), "dreams")
	mustWriteFileWithMod(t, filepath.Join(dreamsDir, journalName(night1)+".md"),
		"精简了笔记。\n可改进 skill：calendar-sync（修复 parseTZ 空值回退步骤）\n", night1)
	sp.finishDream(context.Background(), &dreamRun{at: night1, reason: "nightly"}, true)

	// Night 2 dream repeats the same skill key with refined detail before surfacing:
	// must deduplicate in-place (still 1 pending item, updated Raw & Source).
	night2 := time.Date(2026, 11, 25, 4, 0, 0, 0, loc)
	mustWriteFileWithMod(t, filepath.Join(dreamsDir, journalName(night2)+".md"),
		"再次巡检。\n可改进 skill：calendar-sync（修复 parseTZ 空值回退步骤并补充单测）\n", night2)
	sp.finishDream(context.Background(), &dreamRun{at: night2, reason: "nightly"}, true)

	// Verify raw kv record directly in SQLite.
	var kvRaw string
	if err := db.QueryRow(`SELECT v FROM kv WHERE k=?`, dreamSkillSuggestionsKVKey).Scan(&kvRaw); err != nil {
		t.Fatalf("kv %q missing: %v", dreamSkillSuggestionsKVKey, err)
	}
	var stored dreamSkillStore
	if err := json.Unmarshal([]byte(kvRaw), &stored); err != nil {
		t.Fatalf("unmarshal kv: %v", err)
	}
	if len(stored.Items) != 1 || stored.Items[0].Key != "fix:calendar-sync" ||
		stored.Items[0].Status != dreamSkillStatusPending ||
		!strings.Contains(stored.Items[0].Raw, "补充单测") ||
		stored.Items[0].Source != "dreams/"+journalName(night2)+".md" {
		t.Fatalf("unexpected persisted kv items: %+v", stored.Items)
	}

	// Simulate Hub restart AND >72h elapsed (well beyond 24h!): suggestion MUST NOT evaporate.
	sp.flush()
	st2, err := loadState(db, sp.dir)
	if err != nil {
		t.Fatal(err)
	}
	restarted := &Super{s: sp.s, db: db, dir: sp.dir, bin: "collie", st: st2, subs: map[chan struct{}]bool{}}

	day5 := time.Date(2026, 11, 28, 9, 5, 0, 0, loc) // 77h after night2
	if name, hits := restarted.latestDreamAttention(day5.Add(-24*time.Hour), loc); name != "" || len(hits) != 0 {
		t.Fatalf("77h-old journal must not show in 24h latestDreamAttention, got (%q, %v)", name, hits)
	}
	restarted.checkRoutinesAt(context.Background(), day5, nil, false)
	if got := routineTriggers(restarted, "routine:"+routineMorningBrief); len(got) != 0 {
		t.Fatalf("morning_brief should skip when no 24h signal exists, got %d", len(got))
	}
	trigs := routineTriggers(restarted, "routine:"+routineDreamSkills)
	if len(trigs) != 1 || !strings.Contains(trigs[0].Text, "补充单测") {
		t.Fatalf("77h-old pending skill suggestion should still surface cleanly, got %+v", trigs)
	}

	// Item is now surfaced; another dream repeating it while unresolved must NOT
	// re-open it to pending or re-trigger the next morning!
	night6 := time.Date(2026, 11, 29, 4, 0, 0, 0, loc)
	mustWriteFileWithMod(t, filepath.Join(dreamsDir, journalName(night6)+".md"),
		"继续巡检。\n可改进 skill：calendar-sync（修复 parseTZ 空值回退步骤并补充单测）\n", night6)
	restarted.finishDream(context.Background(), &dreamRun{at: night6, reason: "nightly"}, true)

	day6 := time.Date(2026, 11, 29, 9, 5, 0, 0, loc)
	restarted.checkRoutinesAt(context.Background(), day6, nil, false)
	if got := routineTriggers(restarted, "routine:"+routineDreamSkills); len(got) != 1 {
		t.Fatalf("unresolved surfaced suggestion must not re-fire next day: triggers = %d, want 1", len(got))
	}
}

func TestDreamSkillDaytimeGateNightSilenceMorningBriefOffAndZeroNoise(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("CST", 8*3600)

	t.Run("zero_suggestions_zero_triggers", func(t *testing.T) {
		t.Parallel()
		sp, _, _ := newPendingTestEnv(t)
		sp.mu.Lock()
		sp.st.Settings.MorningBrief = &RoutineConfig{Enabled: true, At: "09:00"}
		sp.st.Settings.WeeklyReview = &RoutineConfig{Enabled: false, Day: "mon", At: "09:00"}
		sp.st.Settings.StaleFollow = &RoutineConfig{Enabled: false, At: "17:30"}
		sp.st.Settings.ProactiveCheckin = &RoutineConfig{Enabled: false, StartAt: "09:00", EndAt: "22:00", IntervalHours: 4}
		sp.mu.Unlock()

		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 24, 9, 5, 0, 0, loc), nil, false)
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 24, 9, 35, 0, 0, loc), nil, false)
		if got := routineTriggers(sp, ""); len(got) != 0 {
			t.Fatalf("zero pending suggestions should emit 0 triggers, got %+v", got)
		}
	})

	t.Run("morning_brief_disabled_uses_0930_window_and_night_silent", func(t *testing.T) {
		t.Parallel()
		sp, _, _ := newPendingTestEnv(t)
		sp.mu.Lock()
		sp.st.Settings.MorningBrief = &RoutineConfig{Enabled: false, At: "09:00"}
		sp.st.Settings.WeeklyReview = &RoutineConfig{Enabled: false, Day: "mon", At: "09:00"}
		sp.st.Settings.StaleFollow = &RoutineConfig{Enabled: false, At: "17:30"}
		sp.st.Settings.ProactiveCheckin = &RoutineConfig{Enabled: false, StartAt: "09:00", EndAt: "22:00", IntervalHours: 4}
		sp.mu.Unlock()

		night := time.Date(2026, 11, 24, 4, 2, 0, 0, loc)
		sp.ingestDreamSkillJournal("dreams/2026-11-24-0402.md",
			"整理记忆。\n可做成 skill：release-check（沉淀发版前 git/test 双重校验步骤）\n", night)

		// Nighttime & early morning before 09:30 -> strictly silent.
		for _, ts := range []time.Time{
			time.Date(2026, 11, 24, 4, 5, 0, 0, loc),
			time.Date(2026, 11, 24, 8, 59, 0, 0, loc),
			time.Date(2026, 11, 24, 9, 0, 0, 0, loc),
			time.Date(2026, 11, 24, 9, 29, 0, 0, loc),
			time.Date(2026, 11, 24, 12, 31, 0, 0, loc), // past 3h catchup window
		} {
			sp.checkRoutinesAt(context.Background(), ts, nil, false)
			if got := routineTriggers(sp, "routine:"+routineDreamSkills); len(got) != 0 {
				t.Fatalf("unexpected trigger at %s when morning_brief disabled: %+v", ts.Format("15:04"), got)
			}
		}

		// Pause gate defers without losing pending items.
		sp.mu.Lock()
		sp.st.Settings.Paused = true
		sp.mu.Unlock()
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 24, 9, 30, 0, 0, loc), nil, false)
		if got := routineTriggers(sp, "routine:"+routineDreamSkills); len(got) != 0 {
			t.Fatalf("paused Hub must defer dream_skills trigger")
		}
		sp.mu.Lock()
		sp.st.Settings.Paused = false
		sp.mu.Unlock()

		// Inside 09:30..12:30 fallback window -> fires ONE standalone trigger!
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 24, 9, 30, 0, 0, loc), nil, false)
		trigs := routineTriggers(sp, "routine:"+routineDreamSkills)
		if len(trigs) != 1 {
			t.Fatalf("triggers at 09:30 = %d, want 1", len(trigs))
		}
		if len(routineTriggers(sp, "routine:"+routineMorningBrief)) != 0 {
			t.Fatalf("disabled morning_brief must stay off")
		}
		if !strings.Contains(trigs[0].Text, "release-check") {
			t.Fatalf("trigger missing suggestion detail:\n%s", trigs[0].Text)
		}

		// Subsequent tick same morning -> 0 duplicate triggers.
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 24, 9, 35, 0, 0, loc), nil, false)
		if got := routineTriggers(sp, "routine:"+routineDreamSkills); len(got) != 1 {
			t.Fatalf("duplicate trigger fired at 09:35: %d", len(got))
		}
	})

	t.Run("separate_from_morning_brief_at_custom_clock", func(t *testing.T) {
		t.Parallel()
		sp, _, _ := newPendingTestEnv(t)
		sp.mu.Lock()
		sp.st.Settings.MorningBrief = &RoutineConfig{Enabled: true, At: "08:30"}
		sp.st.Settings.WeeklyReview = &RoutineConfig{Enabled: false, Day: "mon", At: "09:00"}
		sp.st.Settings.StaleFollow = &RoutineConfig{Enabled: false, At: "17:30"}
		sp.st.Settings.ProactiveCheckin = &RoutineConfig{Enabled: false, StartAt: "09:00", EndAt: "22:00", IntervalHours: 4}
		sp.mu.Unlock()

		night := time.Date(2026, 11, 24, 4, 0, 0, 0, loc)
		dreamsDir := filepath.Join(sp.routerDir(), "dreams")
		mustWriteFileWithMod(t, filepath.Join(dreamsDir, journalName(night)+".md"),
			"整理记忆。\n可做成 skill：bench-pack（沉淀基准采集与对比表步骤）\n\n- 待关注：测试盘剩余空间 7%。\n", night)
		sp.finishDream(context.Background(), &dreamRun{at: night, reason: "nightly"}, true)

		// Before 08:30 -> neither fires.
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 24, 8, 29, 0, 0, loc), nil, false)
		if len(routineTriggers(sp, "")) != 0 {
			t.Fatalf("nothing should fire at 08:29")
		}

		// At 08:30 -> Morning Brief (env anomaly only) AND standalone Dream Skills fire separately.
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 24, 8, 30, 0, 0, loc), nil, false)
		mb := routineTriggers(sp, "routine:"+routineMorningBrief)
		ds := routineTriggers(sp, "routine:"+routineDreamSkills)
		if len(mb) != 1 || len(ds) != 1 {
			t.Fatalf("expected 1 morning_brief + 1 dream_skills trigger, got mb=%d ds=%d", len(mb), len(ds))
		}
		if !strings.Contains(mb[0].Text, "测试盘剩余空间 7%") || strings.Contains(mb[0].Text, "bench-pack") {
			t.Fatalf("morning_brief must contain env anomaly only, got:\n%s", mb[0].Text)
		}
		if !strings.Contains(ds[0].Text, "bench-pack") || strings.Contains(ds[0].Text, "测试盘剩余空间 7%") {
			t.Fatalf("dream_skills must contain skill suggestion only, got:\n%s", ds[0].Text)
		}
	})
}

func TestDreamSkillResolutionPathsPreventNextDayRepopup(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("CST", 8*3600)

	t.Run("opt_pick_approve_and_skip_and_no_next_day_repopup", func(t *testing.T) {
		t.Parallel()
		sp, db, call := newPendingTestEnv(t)
		sp.mu.Lock()
		sp.st.Settings.MorningBrief = &RoutineConfig{Enabled: true, At: "09:00"}
		sp.st.Settings.WeeklyReview = &RoutineConfig{Enabled: false, Day: "mon", At: "09:00"}
		sp.st.Settings.StaleFollow = &RoutineConfig{Enabled: false, At: "17:30"}
		sp.st.Settings.ProactiveCheckin = &RoutineConfig{Enabled: false, StartAt: "09:00", EndAt: "22:00", IntervalHours: 4}
		sp.mu.Unlock()

		nowLoc := time.Now().In(loc)
		day1 := time.Date(nowLoc.Year(), nowLoc.Month(), nowLoc.Day(), 4, 0, 0, 0, loc)
		sp.ingestDreamSkillJournal("dreams/"+journalName(day1)+".md",
			"整理记忆。\n可改进 skill：calendar-sync（修 parseTZ 步骤）\n", day1)
		sp.checkRoutinesAt(context.Background(), time.Date(day1.Year(), day1.Month(), day1.Day(), 9, 0, 0, 0, loc), nil, false)
		trigs := routineTriggers(sp, "routine:"+routineDreamSkills)
		if len(trigs) != 1 {
			t.Fatalf("expected 1 dream_skills trigger, got %d", len(trigs))
		}

		// Router posts standalone --opt decision card referencing the trigger.
		card, _ := sp.ReplyWithTopic(mainThread, "昨晚做梦发现 1 条 Skill 改进建议：calendar-sync（修 parseTZ 步骤）",
			"#"+trigs[0].ID, []string{"一键落盘更新", "先跳过"}, false, nil, SourceMeta{}, false, "Skill 演进")
		if card == nil {
			t.Fatal("failed to post skill card")
		}
		items := sp.dreamSkillSuggestions()
		if len(items) != 1 || items[0].Status != dreamSkillStatusSurfaced || items[0].SurfacedEntry != card.ID {
			t.Fatalf("expected surfaced item bound to card %s, got %+v", card.ID, items)
		}

		// Human taps "一键落盘更新" via /api/super/say {pick: true}.
		rec := call("POST", "/api/super/say", map[string]any{
			"text": "一键落盘更新",
			"re":   card.ID,
			"pick": true,
		})
		if rec.Code != 200 {
			t.Fatalf("POST /api/super/say pick = %d: %s", rec.Code, rec.Body.String())
		}
		items = sp.dreamSkillSuggestions()
		if len(items) != 1 || items[0].Status != dreamSkillStatusResolved || items[0].ResolvedReason != "picked" {
			t.Fatalf("after pick expected resolved(picked), got %+v", items)
		}

		// Next night dream repeats the same suggestion -> stays resolved, 0 re-popups!
		day2Night := day1.AddDate(0, 0, 1)
		sp.ingestDreamSkillJournal("dreams/"+journalName(day2Night)+".md",
			"整理记忆。\n可改进 skill：calendar-sync（修 parseTZ 步骤）\n", day2Night)
		sp.checkRoutinesAt(context.Background(), time.Date(day2Night.Year(), day2Night.Month(), day2Night.Day(), 9, 0, 0, 0, loc), nil, false)
		if got := routineTriggers(sp, "routine:"+routineDreamSkills); len(got) != 1 {
			t.Fatalf("resolved suggestion re-fired next day: len=%d, want 1", len(got))
		}

		// 4 days later (>48h after ResolvedAt), a materially DIFFERENT fix for the same already-adopted skill CAN re-open.
		day5Night := day1.AddDate(0, 0, 4)
		sp.ingestDreamSkillJournal("dreams/"+journalName(day5Night)+".md",
			"整理记忆。\n可改进 skill：calendar-sync（新增批量拉取限流退避步骤）\n", day5Night)
		sp.checkRoutinesAt(context.Background(), time.Date(day5Night.Year(), day5Night.Month(), day5Night.Day(), 9, 0, 0, 0, loc), nil, false)
		trigs = routineTriggers(sp, "routine:"+routineDreamSkills)
		if len(trigs) != 2 || !strings.Contains(trigs[1].Text, "限流退避") {
			t.Fatalf("materially new fix after 48h should re-open cleanly, got %+v", trigs)
		}

		// Human taps "先跳过" on the new card -> resolved(skipped); even rephrased next week stays resolved!
		card2, _ := sp.ReplyWithTopic(mainThread, "calendar-sync 建议补充限流退避", "#"+trigs[1].ID,
			[]string{"一键落盘更新", "先跳过"}, false, nil, SourceMeta{}, false, "Skill 演进")
		if rec := call("POST", "/api/super/say", map[string]any{"text": "先跳过", "re": card2.ID, "pick": true}); rec.Code != 200 {
			t.Fatalf("skip pick = %d: %s", rec.Code, rec.Body.String())
		}
		items = sp.dreamSkillSuggestions()
		if len(items) != 1 || items[0].Status != dreamSkillStatusResolved || items[0].ResolvedReason != "skipped" {
			t.Fatalf("after skip pick expected resolved(skipped), got %+v", items)
		}
		// Survives reload from SQLite and suppresses re-popup even if rephrased later.
		st2, err := loadState(db, sp.dir)
		if err != nil {
			t.Fatal(err)
		}
		restarted := &Super{s: sp.s, db: db, dir: sp.dir, bin: "collie", st: st2, subs: map[chan struct{}]bool{}}
		day9Night := day1.AddDate(0, 0, 8)
		restarted.ingestDreamSkillJournal("dreams/"+journalName(day9Night)+".md",
			"整理记忆。\n可改进 skill：calendar-sync（补齐限流退避重试逻辑）\n", day9Night)
		if len(restarted.pendingDreamSkillSuggestions()) != 0 {
			t.Fatalf("skipped item should stay suppressed, got %+v", restarted.dreamSkillSuggestions())
		}
	})

	t.Run("dismiss_custom_reply_router_silent_and_failed_rollback", func(t *testing.T) {
		t.Parallel()
		sp, _, call := newPendingTestEnv(t)
		sp.mu.Lock()
		sp.st.Settings.MorningBrief = &RoutineConfig{Enabled: true, At: "09:00"}
		sp.st.Settings.WeeklyReview = &RoutineConfig{Enabled: false, Day: "mon", At: "09:00"}
		sp.st.Settings.StaleFollow = &RoutineConfig{Enabled: false, At: "17:30"}
		sp.st.Settings.ProactiveCheckin = &RoutineConfig{Enabled: false, StartAt: "09:00", EndAt: "22:00", IntervalHours: 4}
		sp.mu.Unlock()

		// 1) Dismiss resolves bound card.
		sp.ingestDreamSkillJournal("dreams/2026-11-24-0400.md",
			"整理记忆。\n可做成 skill：dismiss-me（沉淀步骤 A）\n", time.Date(2026, 11, 24, 4, 0, 0, 0, loc))
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 24, 9, 0, 0, 0, loc), nil, false)
		t1 := routineTriggers(sp, "routine:"+routineDreamSkills)[0]
		c1, _ := sp.Reply(mainThread, "建议新增 dismiss-me skill", "#"+t1.ID, []string{"一键落盘更新", "先跳过"})
		sp.Dismiss(c1.ID)
		if got := sp.dreamSkillSuggestions(); len(got) != 1 || got[0].Status != dreamSkillStatusResolved || got[0].ResolvedReason != "dismissed" {
			t.Fatalf("Dismiss did not resolve skill item: %+v", got)
		}

		// 2) Quoted custom reply resolves bound card.
		sp.ingestDreamSkillJournal("dreams/2026-11-25-0400.md",
			"整理记忆。\n可做成 skill：custom-reply-skill（沉淀步骤 B）\n", time.Date(2026, 11, 25, 4, 0, 0, 0, loc))
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 25, 9, 0, 0, 0, loc), nil, false)
		trigs := routineTriggers(sp, "routine:"+routineDreamSkills)
		t2 := trigs[len(trigs)-1]
		c2, _ := sp.Reply(mainThread, "建议新增 custom-reply-skill", "#"+t2.ID, []string{"一键落盘更新", "先跳过"})
		if rec := call("POST", "/api/super/say", map[string]any{"text": "帮我顺便加上 dry-run 参数一起落盘", "re": c2.ID}); rec.Code != 200 {
			t.Fatalf("custom quoted say = %d: %s", rec.Code, rec.Body.String())
		}
		var foundCustom *DreamSkillSuggestion
		for _, it := range sp.dreamSkillSuggestions() {
			if it.Key == "create:custom-reply-skill" {
				cp := it
				foundCustom = &cp
			}
		}
		if foundCustom == nil || foundCustom.Status != dreamSkillStatusResolved || foundCustom.ResolvedReason != "custom" {
			t.Fatalf("quoted custom reply did not resolve skill item: %+v", foundCustom)
		}

		// 3) Router settles silently -> resolved(router_silent).
		sp.ingestDreamSkillJournal("dreams/2026-11-26-0400.md",
			"整理记忆。\n可做成 skill：already-obsolete（沉淀步骤 C）\n", time.Date(2026, 11, 26, 4, 0, 0, 0, loc))
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 26, 9, 0, 0, 0, loc), nil, false)
		trigs = routineTriggers(sp, "routine:"+routineDreamSkills)
		t3 := trigs[len(trigs)-1]
		sp.mu.Lock()
		sp.settleRunningTimerTriggersLocked([]string{t3.ID}, timerRunStatusSilent, "", time.Date(2026, 11, 26, 9, 1, 0, 0, loc))
		sp.mu.Unlock()
		var foundSilent *DreamSkillSuggestion
		for _, it := range sp.dreamSkillSuggestions() {
			if it.Key == "create:already-obsolete" {
				cp := it
				foundSilent = &cp
			}
		}
		if foundSilent == nil || foundSilent.Status != dreamSkillStatusResolved || foundSilent.ResolvedReason != "router_silent" {
			t.Fatalf("silent router settle should resolve item: %+v", foundSilent)
		}

		// 4) Router turn fails before posting card -> reverts to pending (no evaporation),
		// does not spin-loop same day, and retries cleanly next morning!
		sp.ingestDreamSkillJournal("dreams/2026-11-27-0400.md",
			"整理记忆。\n可做成 skill：retry-after-crash（沉淀步骤 D）\n", time.Date(2026, 11, 27, 4, 0, 0, 0, loc))
		day27 := time.Date(2026, 11, 27, 9, 0, 0, 0, loc)
		sp.checkRoutinesAt(context.Background(), day27, nil, false)
		trigs = routineTriggers(sp, "routine:"+routineDreamSkills)
		t4 := trigs[len(trigs)-1]
		beforeCount := len(trigs)
		sp.mu.Lock()
		sp.settleRunningTimerTriggersLocked([]string{t4.ID}, timerRunStatusFailed, "timeout", day27.Add(time.Minute))
		sp.mu.Unlock()
		if len(sp.pendingDreamSkillSuggestions()) != 1 || sp.pendingDreamSkillSuggestions()[0].Key != "create:retry-after-crash" {
			t.Fatalf("failed router turn must revert surfaced item back to pending: %+v", sp.dreamSkillSuggestions())
		}
		// Same day tick does NOT spin-loop.
		sp.checkRoutinesAt(context.Background(), day27.Add(2*time.Minute), nil, false)
		if got := len(routineTriggers(sp, "routine:"+routineDreamSkills)); got != beforeCount {
			t.Fatalf("failed dream_skills should not spin-loop same day: got %d, want %d", got, beforeCount)
		}
		// Next morning retries cleanly!
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 28, 9, 0, 0, 0, loc), nil, false)
		if got := len(routineTriggers(sp, "routine:"+routineDreamSkills)); got != beforeCount+1 {
			t.Fatalf("reverted item should retry next morning: got %d, want %d", got, beforeCount+1)
		}

		// 5) Router direct plain-text reply without --opt/--check resolves as router_handled.
		trigs = routineTriggers(sp, "routine:"+routineDreamSkills)
		t5 := trigs[len(trigs)-1]
		sp.Reply(mainThread, "已核实 retry-after-crash 流程已直接落盘，无需再确认。", "#"+t5.ID, nil)
		var foundHandled *DreamSkillSuggestion
		for _, it := range sp.dreamSkillSuggestions() {
			if it.Key == "create:retry-after-crash" {
				cp := it
				foundHandled = &cp
			}
		}
		if foundHandled == nil || foundHandled.Status != dreamSkillStatusResolved || foundHandled.ResolvedReason != "router_handled" {
			t.Fatalf("plain router reply should resolve as router_handled: %+v", foundHandled)
		}

		// 6) Superseded card rebinding + ResolveDreamSkillSuggestions direct API.
		sp.ingestDreamSkillJournal("dreams/2026-11-29-0400.md",
			"整理记忆。\n可做成 skill：rebind-skill（沉淀步骤 E）、manual-close-skill（沉淀步骤 F）\n", time.Date(2026, 11, 29, 4, 0, 0, 0, loc))
		if closed := sp.ResolveDreamSkillSuggestions([]string{"create:manual-close-skill"}, "router_resolved", time.Date(2026, 11, 29, 8, 0, 0, 0, loc)); closed != 1 {
			t.Fatalf("ResolveDreamSkillSuggestions = %d, want 1", closed)
		}
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 29, 9, 0, 0, 0, loc), nil, false)
		trigs = routineTriggers(sp, "routine:"+routineDreamSkills)
		t6 := trigs[len(trigs)-1]
		if strings.Contains(t6.Text, "manual-close-skill") {
			t.Fatalf("manually resolved skill leaked into trigger:\n%s", t6.Text)
		}
		cOld, _ := sp.ReplyWithTopic(mainThread, "建议新增 rebind-skill", "#"+t6.ID, []string{"一键落盘更新", "先跳过"}, false, nil, SourceMeta{}, false, "Skill 演进")
		cNew, _ := sp.ReplyWithTopic(mainThread, "建议新增 rebind-skill", "", []string{"一键落盘更新", "先跳过"}, false, nil, SourceMeta{}, false, "Skill 演进")
		var foundRebound *DreamSkillSuggestion
		for _, it := range sp.dreamSkillSuggestions() {
			if it.Key == "create:rebind-skill" {
				cp := it
				foundRebound = &cp
			}
		}
		if foundRebound == nil || foundRebound.SurfacedEntry != cNew.ID {
			t.Fatalf("superseded card %s should rebind skill to %s, got %+v", cOld.ID, cNew.ID, foundRebound)
		}
		// Picking an option on the rebound card resolves the skill!
		if rec := call("POST", "/api/super/say", map[string]any{"re": cNew.ID, "pick": true, "text": "一键落盘更新"}); rec.Code != 200 {
			t.Fatalf("pick rebound card = %d: %s", rec.Code, rec.Body.String())
		}
		for _, it := range sp.dreamSkillSuggestions() {
			if it.Key == "create:rebind-skill" && (it.Status != dreamSkillStatusResolved || it.ResolvedReason != "picked") {
				t.Fatalf("pick did not resolve rebound skill: %+v", it)
			}
		}

		// 7) DismissAll resolves bound card too.
		sp.ingestDreamSkillJournal("dreams/2026-11-30-0400.md",
			"整理记忆。\n可做成 skill：dismiss-all-skill（沉淀步骤 G）\n", time.Date(2026, 11, 30, 4, 0, 0, 0, loc))
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 30, 9, 0, 0, 0, loc), nil, false)
		trigs = routineTriggers(sp, "routine:"+routineDreamSkills)
		t7 := trigs[len(trigs)-1]
		c7, _ := sp.Reply(mainThread, "建议新增 dismiss-all-skill", "#"+t7.ID, []string{"一键落盘更新", "先跳过"})
		sp.DismissAll(mainThread, []string{c7.ID})
		for _, it := range sp.dreamSkillSuggestions() {
			if it.Key == "create:dismiss-all-skill" && (it.Status != dreamSkillStatusResolved || it.ResolvedReason != "dismissed") {
				t.Fatalf("DismissAll did not resolve skill: %+v", it)
			}
		}
	})

	t.Run("mixed_batch_with_morning_brief_binds_only_skill_card", func(t *testing.T) {
		t.Parallel()
		sp, _, call := newPendingTestEnv(t)
		sp.mu.Lock()
		sp.st.Settings.MorningBrief = &RoutineConfig{Enabled: true, At: "09:00"}
		sp.st.Settings.WeeklyReview = &RoutineConfig{Enabled: false, Day: "mon", At: "09:00"}
		sp.st.Settings.StaleFollow = &RoutineConfig{Enabled: false, At: "17:30"}
		sp.st.Settings.ProactiveCheckin = &RoutineConfig{Enabled: false, StartAt: "09:00", EndAt: "22:00", IntervalHours: 4}
		sp.mu.Unlock()

		day := time.Date(2026, 11, 24, 9, 0, 0, 0, loc)
		mustWriteFileWithMod(t, filepath.Join(sp.memDir(), "tasks", "alpha.md"), "# Alpha\nopen\n", day.Add(-time.Hour))
		sp.ingestDreamSkillJournal("dreams/2026-11-24-0400.md",
			"整理记忆。\n可做成 skill：deploy-guard（沉淀灰度校验步骤）\n", day.Add(-5*time.Hour))
		sp.checkRoutinesAt(context.Background(), day, nil, false)

		mbTrig := routineTriggers(sp, "routine:"+routineMorningBrief)[0]
		dsTrig := routineTriggers(sp, "routine:"+routineDreamSkills)[0]

		// Simulate both triggers delivered in one Router turn batch.
		sp.mu.Lock()
		sp.routerTurnTriggers = []string{mbTrig.ID, dsTrig.ID}
		sp.mu.Unlock()

		// Router sends Morning Brief first (plain text, no --re) -> must NOT falsely close dream_skills!
		sp.ReplyWithTopic(mainThread, "早安，今日任务 alpha 进行中。", "", nil, false, nil, SourceMeta{}, false, "每日晨报")
		if got := sp.dreamSkillSuggestions(); len(got) != 1 || got[0].Status != dreamSkillStatusSurfaced || got[0].SurfacedEntry != "" {
			t.Fatalf("morning brief reply must not resolve/bind dream_skills: %+v", got)
		}

		// Router then sends standalone Skill decision card (no --re, with --opt) -> binds cleanly!
		card, _ := sp.ReplyWithTopic(mainThread, "昨晚发现 1 条候选：deploy-guard（沉淀灰度校验步骤）", "",
			[]string{"一键落盘更新", "先跳过"}, false, nil, SourceMeta{}, false, "Skill 演进")
		if got := sp.dreamSkillSuggestions(); len(got) != 1 || got[0].SurfacedEntry != card.ID {
			t.Fatalf("skill decision card failed to bind SurfacedEntry=%s: %+v", card.ID, got)
		}
		if rec := call("POST", "/api/super/say", map[string]any{"text": "一键落盘更新", "re": card.ID, "pick": true}); rec.Code != 200 {
			t.Fatalf("pick failed: %d", rec.Code)
		}
		if got := sp.dreamSkillSuggestions(); got[0].Status != dreamSkillStatusResolved {
			t.Fatalf("expected resolved after pick: %+v", got)
		}
	})

	t.Run("new_dream_auto_resolves_landed_suggestions_without_false_positives", func(t *testing.T) {
		t.Parallel()
		sp, _, _ := newPendingTestEnv(t)
		sp.mu.Lock()
		sp.st.Settings.MorningBrief = &RoutineConfig{Enabled: true, At: "09:00"}
		sp.st.Settings.WeeklyReview = &RoutineConfig{Enabled: false, Day: "mon", At: "09:00"}
		sp.st.Settings.StaleFollow = &RoutineConfig{Enabled: false, At: "17:30"}
		sp.st.Settings.ProactiveCheckin = &RoutineConfig{Enabled: false, StartAt: "09:00", EndAt: "22:00", IntervalHours: 4}
		sp.mu.Unlock()

		n1 := time.Date(2026, 11, 24, 4, 0, 0, 0, loc)
		sp.ingestDreamSkillJournal("dreams/2026-11-24-0400.md", strings.Join([]string{
			"整理记忆。",
			"可做成 skill：release-check（沉淀发版前检查）、graduated-tool（沉淀打包命令）、still-pending-tool（沉淀校验脚本）。",
			"可改进 skill：calendar-sync（修复 parseTZ 空值回退）、negated-skill（补齐重试）。",
		}, "\n"), n1)

		// Night 2 dream confirms 3 items landed (explicit prefix, prose confirmation,
		// create->fix graduation), mentions 1 negated ("尚未落地"), and mentions 1 inside
		// Code Guardrail TODOs (must NOT auto-resolve!).
		n2 := time.Date(2026, 11, 25, 4, 0, 0, 0, loc)
		sp.ingestDreamSkillJournal("dreams/2026-11-25-0400.md", strings.Join([]string{
			"精简了笔记与技能索引。",
			"已落地 skill：release-check",
			"可改进 skill：graduated-tool（新增失败重试参数）",
			"",
			"- calendar-sync 时区容错已修复并落地。",
			"- negated-skill 的重试改造尚未落地，仍需处理。",
			"",
			"## Code Guardrail TODOs",
			"- still-pending-tool 已完成一轮排查但仍需在 CLI 补校验。",
		}, "\n"), n2)

		byKey := map[string]DreamSkillSuggestion{}
		for _, it := range sp.dreamSkillSuggestions() {
			byKey[it.Key] = it
		}
		for _, wantLanded := range []string{"create:release-check", "create:graduated-tool", "fix:calendar-sync"} {
			if got := byKey[wantLanded]; got.Status != dreamSkillStatusResolved || got.ResolvedReason != "dream_landed" {
				t.Fatalf("%s expected resolved(dream_landed), got %+v", wantLanded, got)
			}
		}
		for _, wantStillPending := range []string{"create:still-pending-tool", "fix:negated-skill", "fix:graduated-tool"} {
			if got := byKey[wantStillPending]; got.Status != dreamSkillStatusPending {
				t.Fatalf("%s expected pending, got %+v", wantStillPending, got)
			}
		}

		// Daytime trigger only includes the 3 genuinely still-pending items.
		sp.checkRoutinesAt(context.Background(), time.Date(2026, 11, 25, 9, 0, 0, 0, loc), nil, false)
		trigs := routineTriggers(sp, "routine:"+routineDreamSkills)
		if len(trigs) != 1 {
			t.Fatalf("expected 1 trigger, got %d", len(trigs))
		}
		for _, absent := range []string{"release-check", "calendar-sync"} {
			if strings.Contains(trigs[0].Text, absent) {
				t.Fatalf("auto-resolved item %q must not appear in daytime trigger:\n%s", absent, trigs[0].Text)
			}
		}
		for _, present := range []string{"still-pending-tool", "negated-skill", "graduated-tool"} {
			if !strings.Contains(trigs[0].Text, present) {
				t.Fatalf("still-pending item %q missing from daytime trigger:\n%s", present, trigs[0].Text)
			}
		}
	})
}

func TestDreamPromptRule5SkillDiscoveryAndNoInternalTerms(t *testing.T) {
	t.Parallel()
	rendered := renderDreamPrompt("2026-11-28-0400", "collie", 10, "", false)

	for _, want := range []string{
		"Write saved skills/notes/tasks/rules positive, self-contained so fresh sessions can execute standalone.",
		"check notes/skills.md if present",
		"3+ job how-tos",
		"recurring workarounds",
		"## Code Guardrail TODOs",
		"可做成 skill：",
		"Skill candidates: ",
		"沉淀哪步",
		"可改进 skill：",
		"Skills to fix: ",
		"改哪步",
		"已落地 skill：",
		"Skills resolved: ",
		"dreams/2026-11-28-0400.md",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("dreamPrompt missing %q", want)
		}
	}
	// Combined dreamPrompt + buildDreamSkillsPrompt static budget stays <= 4.5 KB.
	staticSkillsPrompt := buildDreamSkillsPrompt("collie", time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC), nil)
	if total := len(rendered) + len(staticSkillsPrompt); total > 4608 {
		t.Errorf("dreamPrompt (%d B) + buildDreamSkillsPrompt (%d B) = %d B, want <= 4608 B (4.5 KB)", len(rendered), len(staticSkillsPrompt), total)
	}
	renderedAsk := renderDreamPrompt("2026-11-28-0400", "collie", 10, "", true)
	if totalAsk := len(renderedAsk) + len(staticSkillsPrompt); totalAsk > 4608 {
		t.Errorf("dreamPrompt(ask-before-tool) (%d B) + buildDreamSkillsPrompt (%d B) = %d B, want <= 4608 B (4.5 KB)", len(renderedAsk), len(staticSkillsPrompt), totalAsk)
	}

	// Ensure buildDreamSkillsPrompt also remains completely open-source clean.
	skillPrompt := buildDreamSkillsPrompt("collie", time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC), []DreamSkillSuggestion{
		{Key: "fix:demo-skill", Kind: dreamSkillKindFix, Name: "demo-skill", Raw: "demo-skill（修正校验步骤）", Source: "dreams/2026-11-28-0400.md"},
	})
	low := strings.ToLower(rendered + "\n" + skillPrompt)
	for _, bad := range []string{
		strings.Join([]string{"by", "ted", "cli"}, ""),
		strings.Join([]string{"code.", "by", "ted", ".org"}, ""),
		strings.Join([]string{"by", "ted", "ance"}, ""),
		strings.Join([]string{"dor", "ado"}, ""),
		strings.Join([]string{"arn", "old"}, ""),
		strings.Join([]string{"by", "te", "faas"}, ""),
		strings.Join([]string{"mee", "go"}, ""),
		strings.Join([]string{"/da", "ta", "00/"}, ""),
		strings.Join([]string{"li", "hua", "nyu"}, ""),
	} {
		if strings.Contains(low, bad) {
			t.Errorf("prompt leaked internal term %q", bad)
		}
	}
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`\b10\.\d{1,3}\.\d{1,3}\.\d{1,3}\b`),
		regexp.MustCompile(`\bn\d+-\d+-\d+\b`),
	} {
		if m := re.FindString(low); m != "" {
			t.Errorf("prompt leaked private IP/host %q", m)
		}
	}
}
