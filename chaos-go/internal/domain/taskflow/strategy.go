package taskflow

import (
	"context"
	"fmt"
	"time"

	"github.com/robfig/cron/v3"
)

// ScheduleStrategy 排期策略：决定「下一次什么时候做」。
// Next 的 last 参数语义：nil = 巡检 / 首次排期（不应用评分）；
// 非 nil = 刚完成的实例（fsrs 据此更新记忆卡）。
type ScheduleStrategy interface {
	ValidateParams(params map[string]any) error
	Next(ctx context.Context, task *Task, sched *Schedule, now time.Time, last *Occurrence) (time.Time, bool, error)
}

var strategyRegistry = map[StrategyKind]ScheduleStrategy{
	StrategyManual:   manualStrategy{},
	StrategyCron:     cronStrategy{},
	StrategyInterval: intervalStrategy{},
	StrategyFSRS:     fsrsStrategy{},
}

func GetStrategy(kind StrategyKind) (ScheduleStrategy, error) {
	s, ok := strategyRegistry[kind]
	if !ok {
		return nil, &InvalidStateError{Msg: fmt.Sprintf("未知排期策略: %s（有效值 manual/cron/interval/fsrs）", kind)}
	}
	return s, nil
}

func toInt(v any) (int, error) {
	switch n := v.(type) {
	case int:
		return n, nil
	case int64:
		return int(n), nil
	case float64:
		return int(n), nil
	case float32:
		return int(n), nil
	default:
		return 0, fmt.Errorf("不是数值: %v", v)
	}
}

// ---------- manual：一次性 ----------

type manualStrategy struct{}

func (manualStrategy) ValidateParams(map[string]any) error { return nil }

func (manualStrategy) Next(ctx context.Context, task *Task, _ *Schedule, now time.Time, _ *Occurrence) (time.Time, bool, error) {
	count, err := CountOccurrencesByTask(ctx, task.ID)
	if err != nil {
		return time.Time{}, false, err
	}
	if count > 0 {
		return time.Time{}, false, nil
	}
	return now.Truncate(time.Second), true, nil
}

// ---------- cron：周期 ----------

type cronStrategy struct{}

var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

func (cronStrategy) ValidateParams(params map[string]any) error {
	expr, _ := params["cronExpr"].(string)
	if expr == "" {
		return &InvalidStateError{Msg: "cron 策略必须提供 cronExpr"}
	}
	if _, err := cronParser.Parse(expr); err != nil {
		return &InvalidStateError{Msg: "无效的 cron 表达式: " + err.Error()}
	}
	return nil
}

func (cronStrategy) Next(_ context.Context, _ *Task, sched *Schedule, now time.Time, last *Occurrence) (time.Time, bool, error) {
	params := decodeParams(sched.Params)
	expr, _ := params["cronExpr"].(string)
	schedule, err := cronParser.Parse(expr)
	if err != nil {
		return time.Time{}, false, &InvalidStateError{Msg: "无效的 cron 表达式: " + err.Error()}
	}
	// 提前完成未来实例时，下一次应排在该实例排期之后，而不是回到 now 重复同一触发点
	base := now
	if last != nil && last.ScheduledAt.After(base) {
		base = last.ScheduledAt
	}
	return schedule.Next(base).Truncate(time.Second), true, nil
}

// ---------- interval：固定间隔 ----------

type intervalStrategy struct{}

func (intervalStrategy) ValidateParams(params map[string]any) error {
	for _, key := range []string{"days", "hours", "minutes"} {
		if v, ok := params[key]; ok && v != nil {
			n, err := toInt(v)
			if err != nil || n < 0 {
				return &InvalidStateError{Msg: "间隔 " + key + " 必须为非负整数"}
			}
		}
	}
	return nil
}

// intervalDuration 任一分量 > 0 即累加；全缺省回退 30 天。
func intervalDuration(params map[string]any) time.Duration {
	var days, hours, minutes int
	if v, ok := params["days"]; ok {
		days, _ = toInt(v)
	}
	if v, ok := params["hours"]; ok {
		hours, _ = toInt(v)
	}
	if v, ok := params["minutes"]; ok {
		minutes, _ = toInt(v)
	}
	d := time.Duration(days)*24*time.Hour + time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute
	if d <= 0 {
		d = 30 * 24 * time.Hour
	}
	return d
}

func (intervalStrategy) Next(_ context.Context, _ *Task, sched *Schedule, now time.Time, last *Occurrence) (time.Time, bool, error) {
	if last == nil {
		// 首次立即可做
		return now.Truncate(time.Second), true, nil
	}
	base := now
	if last.CompletedAt != nil {
		base = *last.CompletedAt
	}
	return base.Add(intervalDuration(decodeParams(sched.Params))).Truncate(time.Second), true, nil
}

// ---------- fsrs：间隔重复 ----------

type fsrsStrategy struct{}

func (fsrsStrategy) ValidateParams(map[string]any) error { return nil }

func (fsrsStrategy) Next(ctx context.Context, task *Task, _ *Schedule, now time.Time, last *Occurrence) (time.Time, bool, error) {
	card, err := FindCardByTask(ctx, task.ID)
	if err != nil {
		return time.Time{}, false, err
	}
	if card == nil {
		card = &Card{TaskID: task.ID, State: int(fsrsNew)}
	}

	// 完成链路：应用评分，更新记忆卡，下次时间 = 算法 Due
	if last != nil && last.Rating != nil {
		rating := fsrsRating(*last.Rating)
		if rating < fsrsAgain || rating > fsrsEasy {
			return time.Time{}, false, &InvalidStateError{Msg: "无效的评分，有效值 1–4"}
		}
		info := fsrsParams.Repeat(cardToFSRS(card), now)[rating]
		applyFSRSToCard(info.Card, card, now)
		if err := SaveCard(ctx, card); err != nil {
			return time.Time{}, false, err
		}
		return card.Due.Truncate(time.Second), true, nil
	}

	// 巡检 / 首次：未到 Due 不提前生成；到期或新卡立即生成
	if !card.Due.IsZero() && card.Due.After(now) {
		return card.Due.Truncate(time.Second), true, nil
	}
	return now.Truncate(time.Second), true, nil
}