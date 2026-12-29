package taskflow

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"chaos-go/internal/platform/deepseek"
)

// AI 回忆评分：提示词与归一化规则沿用旧 taskplan 打磨过的版本，上下文改从新模型构建。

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

// ScoreReviewContext 评分上下文（供 AI 判断时参考）。
type ScoreReviewContext struct {
	TaskTitle      string       `json:"taskTitle,omitempty"`
	FsrsReps       int          `json:"fsrsReps,omitempty"`
	FsrsDifficulty float64      `json:"fsrsDifficulty,omitempty"`
	FsrsStability  float64      `json:"fsrsStability,omitempty"`
	FsrsLapses     int          `json:"fsrsLapses,omitempty"`
	LastReview     string       `json:"lastReview,omitempty"`
	LastAIResult   *ReviewScore `json:"lastAIResult,omitempty"`
}

func buildScoreContext(ctx context.Context, taskID int) *ScoreReviewContext {
	task, err := FindTask(ctx, taskID)
	if err != nil {
		return nil
	}
	scoreCtx := &ScoreReviewContext{TaskTitle: task.Title}
	if card, err := FindCardByTask(ctx, taskID); err == nil && card != nil {
		scoreCtx.FsrsReps = card.Reps
		scoreCtx.FsrsDifficulty = card.Difficulty
		scoreCtx.FsrsStability = card.Stability
		scoreCtx.FsrsLapses = card.Lapses
		if card.LastReviewAt != nil {
			scoreCtx.LastReview = card.LastReviewAt.Format("2006-01-02 15:04")
		}
	}
	// 最近一次完成实例的 outcome.ai 作为上次评分参考
	occs, err := ListOccurrencesByTask(ctx, taskID, 20)
	if err == nil {
		for _, occ := range occs {
			if occ.Status != OccDone || occ.Outcome == "" {
				continue
			}
			outcome := decodeMeta(occ.Outcome)
			aiRaw, ok := outcome["ai"]
			if !ok {
				continue
			}
			bytes, _ := json.Marshal(aiRaw)
			var ai ReviewScore
			if json.Unmarshal(bytes, &ai) == nil {
				scoreCtx.LastAIResult = &ai
			}
			break
		}
	}
	return scoreCtx
}

// ScoreReview 调用 AI 对回忆质量评分。
func ScoreReview(question, original, answer string, ctx *ScoreReviewContext) (*ReviewScore, error) {
	question = strings.TrimSpace(question)
	original = strings.TrimSpace(original)
	answer = strings.TrimSpace(answer)
	if original == "" {
		return nil, &InvalidStateError{Msg: "缺少原文内容，无法评分"}
	}

	question = smartTruncate(question, 300)
	original = smartTruncate(original, 6000)
	answer = smartTruncate(answer, 1500)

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
		if ctx.TaskTitle != "" {
			userMsg.WriteString("材料名称: ")
			userMsg.WriteString(ctx.TaskTitle)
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

	raw = coerceIntFields(raw)

	var score ReviewScore
	if err := json.Unmarshal([]byte(raw), &score); err != nil {
		return nil, fmt.Errorf("AI 返回解析失败: %w, raw=%s", err, raw[:min(len(raw), 200)])
	}

	if usage != nil && usage.PromptTokens > 0 {
		score.Cache = &ReviewCacheUsage{
			PromptTokens: usage.PromptTokens,
			HitTokens:    usage.PromptCacheHitTokens,
			MissTokens:   usage.PromptCacheMissTokens,
			HitRate:      math.Round(float64(usage.PromptCacheHitTokens)/float64(usage.PromptTokens)*1000) / 10,
		}
	}

	score.normalizePoints()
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

// coerceIntFields 将 AI 返回中应为整数的字段取整，避免 unmarshal 失败。
func coerceIntFields(raw string) string {
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return raw
	}
	coerceKeyFloat(obj, "coverage")
	coerceKeyFloat(obj, "weightedCoverage")
	coerceKeyFloat(obj, "suggestedRating")
	if pts, ok := obj["points"].([]any); ok {
		for _, p := range pts {
			if pm, ok := p.(map[string]any); ok {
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

func coerceKeyFloat(m map[string]any, key string) {
	v, ok := m[key]
	if !ok {
		return
	}
	if f, ok := v.(float64); ok {
		m[key] = int(math.Round(f))
	}
}

// normalizePoints 统一关键点分类，覆盖率只由 required 计算（bonus 只加分不扣分）。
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

// smartTruncate 在 markdown 自然边界截断，避免切在代码块 / 表格中间。
func smartTruncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	cut := maxLen
	for cut > maxLen-500 && cut > 0 {
		if cut >= 2 && s[cut-1] == '\n' && s[cut-2] == '\n' {
			break
		}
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