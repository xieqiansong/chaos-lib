package taskflow

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTypeRegistry(t *testing.T) {
	for _, kind := range []string{"todo", "work", "card", "reading", "habit", "report"} {
		if _, err := GetType(kind); err != nil {
			t.Fatalf("内置类型 %s 未注册: %v", kind, err)
		}
	}
	if _, err := GetType("bogus"); err == nil {
		t.Fatal("未知类型应报错")
	}
	types := ListTypes()
	if len(types) < 6 {
		t.Fatalf("类型数量不足: %d", len(types))
	}
	for i := 1; i < len(types); i++ {
		if types[i-1].Kind > types[i].Kind {
			t.Fatal("ListTypes 应按 kind 排序")
		}
	}
}

func TestWorkWorkflowTransitions(t *testing.T) {
	w := workWorkflow()
	if w.Initial != "inbox" {
		t.Fatalf("初始态错误: %s", w.Initial)
	}
	if !w.CanTransition("inbox", "this_week") {
		t.Fatal("inbox → this_week 应允许")
	}
	if !w.CanTransition("developing", "pending_deploy") {
		t.Fatal("developing → pending_deploy 应允许")
	}
	if w.CanTransition("inbox", "done") {
		t.Fatal("inbox → done 应拒绝（不可跳级）")
	}
	if w.CanTransition("done", "developing") {
		t.Fatal("终态不可回退")
	}
	if !w.IsTerminal("done") || w.IsTerminal("developing") {
		t.Fatal("终态判定错误")
	}
	if w.TerminalState() != "done" {
		t.Fatal("终态 key 错误")
	}
}

func TestLearningWorkflowTransitions(t *testing.T) {
	w := learningWorkflow()
	if !w.CanTransition("queued", "practicing") || !w.CanTransition("reviewing", "mastered") {
		t.Fatal("学习正常流转应允许")
	}
	if w.CanTransition("queued", "mastered") {
		t.Fatal("queued → mastered 应拒绝")
	}
}

func TestOutcomeValidate(t *testing.T) {
	card, _ := GetType("card")
	if err := card.Outcome.Validate(map[string]any{}); err == nil {
		t.Fatal("card 缺少 rating 应拒绝")
	}
	if err := card.Outcome.Validate(map[string]any{"rating": 5}); err == nil {
		t.Fatal("rating=5 应拒绝")
	}
	if err := card.Outcome.Validate(map[string]any{"rating": 3}); err != nil {
		t.Fatalf("rating=3 应通过: %v", err)
	}
	report, _ := GetType("report")
	if err := report.Outcome.Validate(map[string]any{}); err == nil {
		t.Fatal("report 缺少 note 应拒绝")
	}
	if err := report.Outcome.Validate(map[string]any{"note": "本周进展"}); err != nil {
		t.Fatalf("report 有 note 应通过: %v", err)
	}
	todo, _ := GetType("todo")
	if err := todo.Outcome.Validate(nil); err != nil {
		t.Fatalf("todo 无载荷应通过: %v", err)
	}
}

func TestPriority(t *testing.T) {
	if PriorityWeight(PriorityP0) <= PriorityWeight(PriorityP1) ||
		PriorityWeight(PriorityP1) <= PriorityWeight(PriorityP2) ||
		PriorityWeight(PriorityP2) <= PriorityWeight(PriorityP3) {
		t.Fatal("优先级权重应递减")
	}
	if ValidPriority("P9") {
		t.Fatal("P9 应无效")
	}
}

func TestComputeStreak(t *testing.T) {
	now := time.Date(2026, 12, 29, 15, 0, 0, 0, time.Local)
	day := func(d int) time.Time { return now.AddDate(0, 0, -d) }
	if got := computeStreak([]time.Time{day(0), day(1), day(2)}, now); got != 3 {
		t.Fatalf("连续 3 天应为 3，得到 %d", got)
	}
	// 今天还没做，从昨天往前数
	if got := computeStreak([]time.Time{day(1), day(2)}, now); got != 2 {
		t.Fatalf("昨天起连续 2 天应为 2，得到 %d", got)
	}
	// 中断
	if got := computeStreak([]time.Time{day(0), day(2)}, now); got != 1 {
		t.Fatalf("中断后应为 1，得到 %d", got)
	}
	// 前天以前无记录
	if got := computeStreak([]time.Time{day(3)}, now); got != 0 {
		t.Fatalf("过期记录应为 0，得到 %d", got)
	}
	if got := computeStreak(nil, now); got != 0 {
		t.Fatal("空记录应为 0")
	}
}

func TestNormalizePointsBonusExcluded(t *testing.T) {
	s := ReviewScore{Points: []ReviewPoint{
		{Kind: "required", Weight: 3, Covered: true},
		{Kind: "required", Weight: 1, Covered: false},
		{Kind: "bonus", Weight: 1, Covered: true},
	}}
	s.normalizePoints()
	if s.Coverage != 50 {
		t.Fatalf("coverage 应只算 required: 50，得到 %d", s.Coverage)
	}
	if s.WeightedCoverage != 75 {
		t.Fatalf("weightedCoverage 应为 75，得到 %d", s.WeightedCoverage)
	}
}

func TestCoerceIntFields(t *testing.T) {
	raw := `{"coverage":37.5,"weightedCoverage":72.2,"suggestedRating":3.0,"points":[{"weight":2.6}]}`
	out := coerceIntFields(raw)
	var s ReviewScore
	if err := json.Unmarshal([]byte(out), &s); err != nil {
		t.Fatalf("取整后应可解析: %v", err)
	}
	if s.Coverage != 38 || s.SuggestedRating != 3 || s.Points[0].Weight != 3 {
		t.Fatalf("取整结果错误: %+v", s)
	}
}

func TestSmartTruncate(t *testing.T) {
	s := "aaaa\n\nbbbb"
	if got := smartTruncate(s, 100); got != s {
		t.Fatal("短文本不应截断")
	}
	long := make([]byte, 7000)
	for i := range long {
		long[i] = 'x'
	}
	got := smartTruncate(string(long), 6000)
	if len(got) >= 7000 {
		t.Fatal("长文本应截断")
	}
}