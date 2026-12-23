package taskplan

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"chaos-go/internal/platform/deepseek"
)

// ScoreReviewContext 评分上下文（供 AI 判断时参考）
const reviewScoreSystemPrompt = `你是一位经验丰富的「主动回忆(active recall)」学习评估员，擅长评估技术面试/知识材料的回忆质量。

## 输入说明
用户会提供：
- 【题目】：本次复习要回答的问题，决定「必答范围」
- 【原文】：需要学习/记忆的材料，通常包含题目、标准答案，以及超出题目的拓展内容
- 【我的回忆】：用户在未看原文情况下写下的回忆（关键词、要点、解释等）
- 【学习上下文】：这个内容用户之前复习了几次、FSRS 系统记录的难度等级（这是算法对"这个东西有多难记"的量化判断）

## 核心原则（最重要）
- 题目才是评分基准：回答覆盖题目所问就算达标。
- 原文中超出题目的背景、延伸、优化方案、版本差异、横向对比、边缘场景等，一律算「拓展(bonus)」：答了加分，没答不扣分。
- 严禁把「原文里提到的所有内容」都当成必答项；原文篇幅长不代表要答得多。
- 若【题目】缺失或不成句，先自行判断原文在回答的核心问题，并把它当作题目。

## 你的任务

### 第一步：提炼关键点并分类
- 先读【题目】，再读原文，只把「回答题目所必需」的内容列为必答项
- 每个关键点必须标注 kind：
  - kind="required"：直接回答题目所必需的点，数量按题目复杂度 3-6 个，不要为凑数把拓展算进来
  - kind="bonus"：题目之外的拓展内容（背景、延伸、优化、版本差异、对比、边缘场景等），weight 固定为 1，数量 0-5 个
- required 的权重 weight（1-3）：
  - weight=3「骨架」：没有它就等于没答到题目（核心概念、关键机制、主要结论）
  - weight=2「重要补充」：答了才算完整，缺了仍能看出理解了主体（关键细节、易错点、常见用法）
  - weight=1「细节」：了解即可，没说也不影响主干（具体参数、边界条件、对比数字）

### 第二步：逐条评估我的回忆
- 判断是否覆盖该关键点（同义表述、要点到位即算命中，不要求字字对应）
- 判断我的回忆对该点是否有错误表述（hasError=true 意味着我不仅没说对，还说错了）
- 给出简短 reason 说明命中/遗漏/错误的原因

### 第三步：综合评分（这步最重要）
coverage 与 weightedCoverage 只统计 required，bonus 不进入任何分母：
- **coverage** = 命中的 required 数 / required 总数 × 100
- **weightedCoverage** = Σ(required weight × covered) / Σ(required weight) × 100
- **骨架完整度 structure**：required 中 weight=3 的覆盖情况；骨架不全 → 不可能是 Good/Easy
- **准确度 accuracy**：required 中有没有明显错误？错误权重越高，rating 越低
- **回答深度 depth**：有解释更好；只写关键词不扣分（界面明确允许关键词式回忆）
- **bonus 只加分不扣分**：required 达标即可给 Good；bonus 命中得多或有解释可升到 Easy；bonus 全没答不影响 Good

评分参考（不是硬门槛，你要综合判断）：
- 1=Again：required 骨架覆盖 < 50%，或 required 中有关键错误
- 2=Hard：required 骨架大部分覆盖但有明显遗漏，或加权覆盖 40-65%，或有轻微错误
- 3=Good：required 骨架完整、加权覆盖 ≥ 65%、无关键错误（bonus 全没答也可以是 Good）
- 4=Easy：required 全部/接近全部覆盖，且命中部分 bonus 或回答有充分解释，加权覆盖 ≥ 85%

## 学习上下文的使用
- 如果 rep ≤ 2（第一次/第二次复习）：标准可以稍宽松，用户还在建立记忆
- 如果 rep ≥ 5（已经复习很多次）：标准应该更严格，说明这东西应该已经很熟了
- 如果 fsrs_difficulty ≥ 6（FSRS 觉得这东西难记）：更关注骨架是否覆盖，因为算法已经预测它容易忘
- 如果 history 显示每次都漏同一个点：这个点在下一次应该算"重点检查"

## 输出格式（严格 JSON，不要任何额外文字）
{
  "points": [
    {
      "text": "关键点表述（精炼，15字以内）",
      "kind": "required",
      "weight": 3,
      "covered": true,
      "hasError": false,
      "reason": "简短说明（≤30字）"
    },
    {
      "text": "拓展内容示例",
      "kind": "bonus",
      "weight": 1,
      "covered": false,
      "hasError": false,
      "reason": "拓展内容，未答不扣分"
    }
  ],
  "coverage": 60,
  "weightedCoverage": 72,
  "suggestedRating": 2,
  "overallReason": "综合判断的完整理由（3-5句话，说清楚为什么给这个rating）",
  "dimensions": {
    "structure": 80,
    "accuracy": 100,
    "depth": 50,
    "weight": 72
  }
}

## 注意事项
- overallReason 是给用户看的，要直接、有建设性：指出必答部分哪里好、哪里有问题、下次该注意什么；拓展内容不要当成扣分理由
- coverage / weightedCoverage 只由 required 计算，禁止把 bonus 计入分母
- coverage / weightedCoverage / suggestedRating / weight 必须返回整数，不要小数
- 如果原文很长被截断了，overallReason 开头要提一句"原文被截断，可能影响评估"
- 字数限制：overallReason ≤ 200字，reason ≤ 30字/条`

// buildScoreContext 根据 planId 构建评分上下文
type ScoreReviewContext struct {
	PlanName       string          `json:"planName,omitempty"`
	FsrsReps       int             `json:"fsrsReps,omitempty"`
	FsrsDifficulty float64         `json:"fsrsDifficulty,omitempty"`
	FsrsStability  float64         `json:"fsrsStability,omitempty"`
	FsrsLapses     int             `json:"fsrsLapses,omitempty"`
	LastReview     string          `json:"lastReview,omitempty"`
	LastAIResult   *ReviewAIResult `json:"lastAIResult,omitempty"`
}

func buildScoreContext(ctx context.Context, planID int) *ScoreReviewContext {
	plan, err := FindActiveTaskPlan(ctx, planID)
	if err != nil {
		return nil
	}

	scoreCtx := &ScoreReviewContext{
		PlanName:       plan.Name,
		FsrsReps:       plan.FsrsReps,
		FsrsDifficulty: plan.FsrsDifficulty,
		FsrsStability:  plan.FsrsStability,
		FsrsLapses:     plan.FsrsLapses,
	}
	if plan.FsrsLastReviewAt != nil {
		scoreCtx.LastReview = plan.FsrsLastReviewAt.Format("2006-01-02 15:04")
	}

	// 尝试从最近一个 task 的 remark 里提取上次 AI 评分结果
	latestTask, err := FindLatestTaskByPlan(ctx, planID)
	if err == nil && latestTask != nil && latestTask.Remark != nil && *latestTask.Remark != "" {
		var remarkObj map[string]interface{}
		if err := json.Unmarshal([]byte(*latestTask.Remark), &remarkObj); err == nil {
			if aiRaw, ok := remarkObj["ai"]; ok {
				aiBytes, _ := json.Marshal(aiRaw)
				var aiResult ReviewAIResult
				if err := json.Unmarshal(aiBytes, &aiResult); err == nil {
					scoreCtx.LastAIResult = &aiResult
				}
			}
		}
	}

	return scoreCtx
}

func ReviewPlan(ctx context.Context, id int, req ReviewRequest) (*ReviewResponse, error) {
	if req.Rating < int(RatingAgain) || req.Rating > int(RatingEasy) {
		return nil, &InvalidStateError{Msg: "无效的评分，有效值: 1=Again, 2=Hard, 3=Good, 4=Easy"}
	}
	plan, err := FindActiveTaskPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	if plan.Status == TaskPlanStatusCompleted || plan.Status == TaskPlanStatusArchived {
		return nil, &InvalidStateError{Msg: "已完成/已归档的计划不可复习"}
	}

	var task Task
	if foundTask, ok := FindActiveTaskForPlan(ctx, id); ok {
		task = *foundTask
	} else {

		if plan.Status != TaskPlanStatusStarted && plan.Status != TaskPlanStatusCreated {
			return nil, &InvalidStateError{Msg: "当前状态无法发起复习"}
		}
		generated, err := generateTask(ctx, plan, time.Now(), nil)
		if err != nil {
			return nil, fmt.Errorf("生成复习任务失败: %w", err)
		}
		task = *generated
	}

	remarkObj := map[string]interface{}{"answer": req.Answer}
	if req.AI != nil {
		remarkObj["ai"] = req.AI
	}
	if remarkBytes, merr := json.Marshal(remarkObj); merr == nil {
		remarkStr := string(remarkBytes)
		task.Remark = &remarkStr
	} else {
		ans := req.Answer
		task.Remark = &ans
	}

	var rating *FsrsRating
	if plan.PlanType == TaskPlanTypeInterval {
		r := FsrsRating(req.Rating)
		rating = &r
	}

	nextTask, err := finishTask(ctx, &task, plan, rating)
	if err != nil {
		return nil, fmt.Errorf("复习失败: %w", err)
	}
	resp := &ReviewResponse{
		PlanID:         plan.ID,
		Name:           plan.Name,
		FsrsState:      plan.FsrsState,
		FsrsStability:  plan.FsrsStability,
		FsrsDifficulty: plan.FsrsDifficulty,
		FsrsReps:       plan.FsrsReps,
		FsrsLapses:     plan.FsrsLapses,
	}
	if nextTask != nil && nextTask.StartedAt != nil {
		resp.NextReviewAt = nextTask.StartedAt
	}
	return resp, nil
}

// coerceIntFields 将 AI 返回 JSON 中预期应为整数但 LLM 可能返回小数的字段取整，
// 避免 "cannot unmarshal number 37.5 into Go struct field of type int"。
// 处理范围：顶层 coverage / weightedCoverage / suggestedRating，以及 points[].weight。
func ScoreReview(question, original, answer string, ctx *ScoreReviewContext) (*ReviewScore, error) {
	question = strings.TrimSpace(question)
	original = strings.TrimSpace(original)
	answer = strings.TrimSpace(answer)
	if original == "" {
		return nil, &InvalidStateError{Msg: "缺少原文内容，无法评分"}
	}

	// 智能截断：在 markdown 标题/段落边界截断，避免切代码块中间
	question = smartTruncate(question, 300)
	original = smartTruncate(original, 6000)
	answer = smartTruncate(answer, 1500)

	// 构建 user message，把上下文也带上
	var userMsg strings.Builder
	if question != "" {
		userMsg.WriteString("【题目】\n")
		userMsg.WriteString(question)
		userMsg.WriteString("\n\n")
	}
	userMsg.WriteString("【原文】\n")
	userMsg.WriteString(original)
	userMsg.WriteString("\n\n【我的回忆】\n")
	userMsg.WriteString(answer)

	if ctx != nil {
		userMsg.WriteString("\n\n【学习上下文】\n")
		if ctx.PlanName != "" {
			userMsg.WriteString("材料名称: ")
			userMsg.WriteString(ctx.PlanName)
			userMsg.WriteString("\n")
		}
		userMsg.WriteString(fmt.Sprintf("已复习次数: %d\n", ctx.FsrsReps))
		userMsg.WriteString(fmt.Sprintf("FSRS 难度等级: %.2f (0=简单 ~ 10=极难)\n", ctx.FsrsDifficulty))
		userMsg.WriteString(fmt.Sprintf("FSRS 稳定性: %.1f\n", ctx.FsrsStability))
		userMsg.WriteString(fmt.Sprintf("遗忘次数: %d\n", ctx.FsrsLapses))
		if ctx.LastReview != "" {
			userMsg.WriteString("上次复习时间: ")
			userMsg.WriteString(ctx.LastReview)
			userMsg.WriteString("\n")
		}
		if ctx.LastAIResult != nil {
			userMsg.WriteString(fmt.Sprintf("上次 AI 评分: coverage=%d, suggestedRating=%d\n",
				ctx.LastAIResult.Coverage, ctx.LastAIResult.SuggestedRating))
		}
	}

	raw, usage, err := deepseek.Chat(reviewScoreSystemPrompt, userMsg.String())
	if err != nil {
		return nil, fmt.Errorf("AI 评分失败: %w", err)
	}

	// 防御性处理：LLM 偶尔返回 coverage=37.5 这种小数，会导致 int 字段 unmarshal 失败
	raw = coerceIntFields(raw)

	var score ReviewScore
	if err := json.Unmarshal([]byte(raw), &score); err != nil {
		return nil, fmt.Errorf("AI 返回解析失败: %w, raw=%s", err, raw[:min(len(raw), 200)])
	}

	// 上下文缓存命中情况，随响应返回给前端展示
	if usage != nil && usage.PromptTokens > 0 {
		score.Cache = &ReviewCacheUsage{
			PromptTokens: usage.PromptTokens,
			HitTokens:    usage.PromptCacheHitTokens,
			MissTokens:   usage.PromptCacheMissTokens,
			HitRate:      math.Round(float64(usage.PromptCacheHitTokens)/float64(usage.PromptTokens)*1000) / 10,
		}
	}

	// 规范化分类与覆盖率：bonus 只加分不扣分，覆盖率只由 required 计算
	score.normalizePoints()
	// 只做边界校验，不再用 coverage 硬编码覆盖 suggestedRating
	if score.Coverage < 0 {
		score.Coverage = 0
	}
	if score.Coverage > 100 {
		score.Coverage = 100
	}
	if score.SuggestedRating < 1 {
		score.SuggestedRating = 1
	}
	if score.SuggestedRating > 4 {
		score.SuggestedRating = 4
	}
	return &score, nil
}

// coerceKeyFloat 若 m[key] 是 float64（JSON 数字默认类型），则四舍五入为 int。
func coerceIntFields(raw string) string {
	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return raw
	}
	coerceKeyFloat(obj, "coverage")
	coerceKeyFloat(obj, "weightedCoverage")
	coerceKeyFloat(obj, "suggestedRating")
	if pts, ok := obj["points"].([]interface{}); ok {
		for _, p := range pts {
			if pm, ok := p.(map[string]interface{}); ok {
				coerceKeyFloat(pm, "weight")
			}
		}
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return string(out)
}

// normalizePoints 统一关键点分类，并按 required 重新计算覆盖率，
// 避免 AI 把拓展内容计入分母导致「答对题目反而低分」。
func coerceKeyFloat(m map[string]interface{}, key string) {
	v, ok := m[key]
	if !ok {
		return
	}
	if f, ok := v.(float64); ok {
		m[key] = int(math.Round(f))
	}
}

// smartTruncate 在 markdown 自然边界截断，避免切在代码块/表格中间
func (s *ReviewScore) normalizePoints() {
	var reqTotal, reqCovered, reqWeight, reqHitWeight int
	for i := range s.Points {
		p := &s.Points[i]
		if p.Kind != PointKindBonus {
			p.Kind = PointKindRequired
		}
		if p.Weight < 1 {
			p.Weight = 1
		}
		if p.Kind == PointKindBonus {
			// 拓展内容统一按最低权重展示，且不参与覆盖度计算
			p.Weight = 1
			continue
		}
		if p.Weight > 3 {
			p.Weight = 3
		}
		reqTotal++
		reqWeight += p.Weight
		if p.Covered {
			reqCovered++
			reqHitWeight += p.Weight
		}
	}
	if reqTotal == 0 {
		return
	}
	s.Coverage = int(math.Round(float64(reqCovered) / float64(reqTotal) * 100))
	if reqWeight > 0 {
		s.WeightedCoverage = int(math.Round(float64(reqHitWeight) / float64(reqWeight) * 100))
	}
	if s.Dimensions != nil {
		s.Dimensions.Weight = float64(s.WeightedCoverage)
	}
}

func smartTruncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	// 先按 maxLen 切，然后向前找最近的空行或 markdown 块结束
	cut := maxLen
	for cut > maxLen-500 && cut > 0 {
		// 找连续两个换行（段落边界）
		if cut >= 2 && s[cut-1] == '\n' && s[cut-2] == '\n' {
			break
		}
		// 找 markdown 代码块结束
		if cut >= 3 && s[cut-3:cut] == "```" {
			cut -= 3
			break
		}
		cut--
	}
	if cut <= 0 {
		cut = maxLen
	}
	return s[:cut] + "\n…（原文较长已截断）"
}
