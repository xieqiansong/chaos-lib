package taskplan

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func intPtr(i int) *int       { return &i }
func strPtr(s string) *string { return &s }

func TestBuildTaskPlanTreeOrderingAndLinks(t *testing.T) {
	rootA := TaskPlan{ID: 1, Name: "A", OrderNum: 2, Link: strPtr("https://a")}
	rootB := TaskPlan{ID: 2, Name: "B", OrderNum: 1}
	child1 := TaskPlan{ID: 3, Name: "A-child1", ParentID: intPtr(1), OrderNum: 1}
	child2 := TaskPlan{ID: 4, Name: "A-child2", ParentID: intPtr(1), OrderNum: 0}

	tree := buildTaskPlanTree([]TaskPlan{rootA, child2, rootB, child1})
	if len(tree) != 2 || tree[0].ID != 2 || tree[1].ID != 1 {
		t.Fatalf("根节点顺序不正确: %+v", tree)
	}
	if len(tree[1].Children) != 2 || tree[1].Children[0].ID != 4 || tree[1].Children[1].ID != 3 {
		t.Fatalf("子节点顺序不正确: %+v", tree[1].Children)
	}
	if !tree[1].HasLink || tree[1].Link != nil {
		t.Fatalf("HasLink 应为 true 且 Link 字段应被清空: %+v", tree[1].TaskPlan)
	}
	if tree[0].HasLink || tree[0].Link != nil {
		t.Fatalf("无链接节点 HasLink 应为 false")
	}
}

func TestFilterPlansWithAncestors(t *testing.T) {
	plans := []TaskPlan{
		{ID: 1, Name: "Root"},
		{ID: 2, Name: "Child", ParentID: intPtr(1)},
		{ID: 3, Name: "Other"},
		{ID: 4, Name: "Grand", ParentID: intPtr(2), Remark: strPtr("Deep WORK")},
	}
	if got := filterPlansWithAncestors(plans, "  "); len(got) != 4 {
		t.Fatalf("空关键词应返回全部，得到 %d", len(got))
	}
	got := filterPlansWithAncestors(plans, "work")
	if len(got) != 3 {
		t.Fatalf("应保留命中节点及其祖先（Root/Child/Grand），得到 %+v", got)
	}
	ids := map[int]bool{}
	for _, p := range got {
		ids[p.ID] = true
	}
	if !ids[1] || !ids[2] || !ids[4] || ids[3] {
		t.Fatalf("祖先过滤结果不正确: %+v", ids)
	}
	if got := filterPlansWithAncestors(plans, "nomatch"); len(got) != 0 {
		t.Fatalf("无命中应返回空，得到 %d", len(got))
	}
}

func TestFsrsCardLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	plan := TaskPlan{Name: "fsrs"}
	card := CardFromPlan(&plan)
	res := NextReview(card, now, RatingGood)
	if !res.Due.After(now) {
		t.Fatalf("Good 评分后到期时间应在未来: %v", res.Due)
	}
	res.ApplyToPlan(&plan, now)
	if plan.FsrsReps == 0 || plan.FsrsStability <= 0 || plan.FsrsLastReviewAt == nil || !plan.FsrsLastReviewAt.Equal(now) {
		t.Fatalf("FSRS 结果应用不正确: %+v", plan)
	}

	// 再次评分应基于上次状态累加复习次数
	card2 := CardFromPlan(&plan)
	res2 := NextReview(card2, now.Add(24*time.Hour), RatingEasy)
	res2.ApplyToPlan(&plan, now.Add(24*time.Hour))
	if plan.FsrsReps < 2 {
		t.Fatalf("第二次复习后 reps 应 >=2，得到 %d", plan.FsrsReps)
	}
}

func TestCoerceIntFieldsAndNormalizePoints(t *testing.T) {
	raw := `{"coverage":37.5,"weightedCoverage":72.4,"suggestedRating":3.6,"points":[{"weight":2.4},{"weight":1.2}]}`
	coerced := coerceIntFields(raw)
	var out struct {
		Coverage         int `json:"coverage"`
		WeightedCoverage int `json:"weightedCoverage"`
		SuggestedRating  int `json:"suggestedRating"`
		Points           []struct {
			Weight int `json:"weight"`
		} `json:"points"`
	}
	if err := json.Unmarshal([]byte(coerced), &out); err != nil {
		t.Fatalf("coerced JSON 解析失败: %v (%s)", err, coerced)
	}
	if out.Coverage != 38 || out.WeightedCoverage != 72 || out.SuggestedRating != 4 || len(out.Points) != 2 || out.Points[0].Weight != 2 || out.Points[1].Weight != 1 {
		t.Fatalf("取整结果不正确: %+v", out)
	}
	// 非法 JSON 原样返回
	if got := coerceIntFields("not-json"); got != "not-json" {
		t.Fatalf("非法 JSON 应原样返回")
	}

	score := ReviewScore{
		Points: []ReviewPoint{
			{Kind: PointKindRequired, Weight: 3, Covered: true},
			{Kind: PointKindRequired, Weight: 1, Covered: false},
			{Kind: PointKindBonus, Weight: 3, Covered: true},
			{Kind: "", Weight: 0, Covered: false},
		},
		Dimensions: &ScoreDims{Weight: 0},
	}
	score.normalizePoints()
	if score.Points[2].Weight != 1 || score.Points[3].Kind != PointKindRequired || score.Points[3].Weight != 1 {
		t.Fatalf("关键点规范化不正确: %+v", score.Points)
	}
	// required = 3 条（1 条命中，权重总和 3+1+1=5，命中权重 3）
	if score.Coverage != 33 || score.WeightedCoverage != 60 || score.Dimensions == nil || score.Dimensions.Weight != 60 {
		t.Fatalf("覆盖率重算不正确: %+v", score)
	}
	// 全 bonus 时不重算
	onlyBonus := ReviewScore{Points: []ReviewPoint{{Kind: PointKindBonus, Covered: true}}}
	onlyBonus.normalizePoints()
	if onlyBonus.Coverage != 0 || onlyBonus.WeightedCoverage != 0 {
		t.Fatalf("无 required 时不应重算覆盖率")
	}
}

func TestSmartTruncate(t *testing.T) {
	if got := smartTruncate("short", 10); got != "short" {
		t.Fatalf("短文本不应截断: %q", got)
	}
	long := strings.Repeat("a", 50) + "\n\n" + strings.Repeat("b", 300)
	got := smartTruncate(long, 200)
	if !strings.HasPrefix(got, strings.Repeat("a", 50)+"\n\n") || !strings.HasSuffix(got, "…（原文较长已截断）") {
		t.Fatalf("段落边界截断结果不正确: %q", got)
	}
	noBreak := strings.Repeat("c", 500)
	got = smartTruncate(noBreak, 100)
	if got != strings.Repeat("c", 100)+"\n…（原文较长已截断）" {
		t.Fatalf("无边界时截断结果不正确: len=%d", len(got))
	}
}
