package taskflow

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// createOccurrenceForTask 幂等生成实例：同一任务同一排期时间只保留一条。
// 截止时间派生：任务 DueAt 优先；cron 实例缺省当日日末。
func createOccurrenceForTask(ctx context.Context, task *Task, sched *Schedule, at time.Time) (*Occurrence, error) {
	at = at.Truncate(time.Second)
	if existing, ok := FindOccurrenceAt(ctx, task.ID, at); ok {
		return existing, nil
	}
	occ := Occurrence{
		TaskID:      task.ID,
		ScheduledAt: at,
		Status:      OccScheduled,
	}
	if task.DueAt != nil {
		occ.Deadline = task.DueAt
	} else if sched != nil && sched.Strategy == StrategyCron {
		endOfDay := time.Date(at.Year(), at.Month(), at.Day(), 23, 59, 59, 0, at.Location())
		occ.Deadline = &endOfDay
	}
	if err := CreateOccurrence(ctx, &occ); err != nil {
		return nil, err
	}
	return &occ, nil
}

func StartOccurrence(ctx context.Context, id int) (*OccurrenceView, error) {
	occ, err := FindOccurrence(ctx, id)
	if err != nil {
		return nil, err
	}
	if occ.Status != OccScheduled {
		return nil, &InvalidStateError{Msg: "仅待做实例可开始"}
	}
	now := time.Now()
	occ.Status = OccInProgress
	occ.StartedAt = &now
	if err := SaveOccurrence(ctx, occ); err != nil {
		return nil, err
	}
	_ = AddEvent(ctx, occ.TaskID, &occ.ID, EventOccStarted, nil, "user")
	v := occToView(occ, now)
	return &v, nil
}

// CompleteOccurrence 唯一的完成入口：复习 / 打卡 / 汇报都是不同载荷的完成。
// 链路：校验载荷 → 落实例 → 策略生成下一实例 → 一次性类型投影任务完成 → 事件。
func CompleteOccurrence(ctx context.Context, id int, req CompleteOccurrenceRequest) (*CompleteResult, error) {
	occ, err := FindOccurrence(ctx, id)
	if err != nil {
		return nil, err
	}
	if occ.Status != OccScheduled && occ.Status != OccInProgress {
		return nil, &InvalidStateError{Msg: "实例已结束"}
	}
	task, err := FindTask(ctx, occ.TaskID)
	if err != nil {
		return nil, err
	}
	if task.Status != TaskActive && task.Status != TaskPaused {
		return nil, &InvalidStateError{Msg: "任务已结束，不可完成实例"}
	}
	typ, err := GetType(task.Kind)
	if err != nil {
		return nil, err
	}
	outcome := req.Outcome
	if outcome == nil {
		outcome = map[string]any{}
	}
	if err := typ.Outcome.Validate(outcome); err != nil {
		return nil, err
	}

	now := time.Now()
	occ.Status = OccDone
	occ.CompletedAt = &now
	if occ.StartedAt == nil {
		occ.StartedAt = &now
	}
	if r, ok := outcome["rating"]; ok {
		if n, err := toInt(r); err == nil {
			occ.Rating = &n
		}
	}
	if raw, err := encodeMeta(outcome); err == nil {
		occ.Outcome = raw
	}
	if err := SaveOccurrence(ctx, occ); err != nil {
		return nil, fmt.Errorf("完成实例失败: %w", err)
	}
	_ = AddEvent(ctx, task.ID, &occ.ID, EventOccCompleted, map[string]any{"rating": occ.Rating}, "user")

	var next *Occurrence
	sched, err := FindScheduleByTask(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	if sched != nil && task.Status == TaskActive {
		strat, err := GetStrategy(sched.Strategy)
		if err != nil {
			return nil, err
		}
		at, ok, err := strat.Next(ctx, task, sched, now, occ)
		if err != nil {
			return nil, fmt.Errorf("生成下一实例失败: %w", err)
		}
		if ok {
			next, err = createOccurrenceForTask(ctx, task, sched, at)
			if err != nil {
				return nil, fmt.Errorf("生成下一实例失败: %w", err)
			}
		}
	}

	if typ.OnComplete != nil {
		if err := typ.OnComplete(ctx, task, occ); err != nil {
			return nil, err
		}
	}
	if typ.CompletesTask {
		if err := completeTaskInternal(ctx, task, now); err != nil {
			return nil, err
		}
		next = nil // 一次性任务没有下一实例
	}

	resp := &CompleteResult{
		Occurrence: occToView(occ, now),
		Task:       taskToView(task),
	}
	if next != nil {
		nv := occToView(next, now)
		resp.NextOccurrence = &nv
	}
	return resp, nil
}

func postponeUpdates(ctx context.Context, occ *Occurrence, days int) (map[string]any, error) {
	if occ.Status != OccScheduled && occ.Status != OccInProgress {
		return nil, &InvalidStateError{Msg: "实例已结束，不可延期"}
	}
	offset := time.Duration(days) * 24 * time.Hour
	updates := map[string]any{
		"scheduled_at": occ.ScheduledAt.Add(offset),
		"updated_at":   time.Now(),
	}
	if occ.Deadline != nil {
		updates["deadline"] = occ.Deadline.Add(offset)
	}
	return updates, nil
}

func PostponeOccurrence(ctx context.Context, id, days int) error {
	occ, err := FindOccurrence(ctx, id)
	if err != nil {
		return err
	}
	updates, err := postponeUpdates(ctx, occ, days)
	if err != nil {
		return err
	}
	if err := UpdateOccurrenceColumns(ctx, id, updates); err != nil {
		return fmt.Errorf("延期失败: %w", err)
	}
	_ = AddEvent(ctx, occ.TaskID, &occ.ID, EventOccPostponed, map[string]any{"days": days}, "user")
	return nil
}

func PostponeOccurrences(ctx context.Context, ids []int, days int) (*BatchPostponeResult, error) {
	res := &BatchPostponeResult{Results: make([]PostponeItemResult, 0, len(ids))}
	for _, id := range ids {
		occ, err := FindOccurrence(ctx, id)
		if err != nil {
			res.Results = append(res.Results, PostponeItemResult{ID: id, Status: "skipped", Reason: "实例不存在"})
			res.Skipped++
			continue
		}
		updates, err := postponeUpdates(ctx, occ, days)
		if err != nil {
			res.Results = append(res.Results, PostponeItemResult{ID: id, Status: "skipped", Reason: err.Error()})
			res.Skipped++
			continue
		}
		if err := UpdateOccurrenceColumns(ctx, id, updates); err != nil {
			return nil, fmt.Errorf("延期失败: %w", err)
		}
		_ = AddEvent(ctx, occ.TaskID, &occ.ID, EventOccPostponed, map[string]any{"days": days}, "user")
		res.Results = append(res.Results, PostponeItemResult{ID: id, Status: "postponed"})
		res.Postponed++
	}
	return res, nil
}

func CancelOccurrence(ctx context.Context, id int) (*OccurrenceView, error) {
	occ, err := FindOccurrence(ctx, id)
	if err != nil {
		return nil, err
	}
	if occ.Status != OccScheduled && occ.Status != OccInProgress {
		return nil, &InvalidStateError{Msg: "实例已结束"}
	}
	now := time.Now()
	occ.Status = OccCancelled
	occ.CompletedAt = &now
	if err := SaveOccurrence(ctx, occ); err != nil {
		return nil, err
	}
	_ = AddEvent(ctx, occ.TaskID, &occ.ID, EventOccCancelled, nil, "user")
	v := occToView(occ, now)
	return &v, nil
}

func SkipOccurrence(ctx context.Context, id int) (*OccurrenceView, error) {
	occ, err := FindOccurrence(ctx, id)
	if err != nil {
		return nil, err
	}
	if occ.Status != OccScheduled && occ.Status != OccInProgress {
		return nil, &InvalidStateError{Msg: "实例已结束"}
	}
	now := time.Now()
	occ.Status = OccSkipped
	occ.CompletedAt = &now
	if err := SaveOccurrence(ctx, occ); err != nil {
		return nil, err
	}
	_ = AddEvent(ctx, occ.TaskID, &occ.ID, EventOccSkipped, nil, "user")
	v := occToView(occ, now)
	return &v, nil
}

// Sweep 巡检引擎：唯一职责是给「缺未来实例」的活跃任务按策略补实例，
// 并按 miss_policy 跳过过期未做实例。完成链路在 CompleteOccurrence 内，不在此重复。
func Sweep(ctx context.Context) {
	now := time.Now()
	if n, err := SkipExpiredOccurrences(ctx, now); err != nil {
		slog.Error("taskflow: 跳过过期实例失败", "err", err)
	} else if n > 0 {
		slog.Info("taskflow: 自动跳过过期实例", "count", n)
	}

	tasks, err := ListActiveScheduledTasks(ctx)
	if err != nil {
		slog.Error("taskflow: 巡检读取任务失败", "err", err)
		return
	}
	for i := range tasks {
		task := &tasks[i]
		sched, err := FindScheduleByTask(ctx, task.ID)
		if err != nil || sched == nil {
			continue
		}
		lookahead := sched.Lookahead
		if lookahead <= 0 {
			lookahead = 1
		}
		if sched.Strategy == StrategyCron {
			// 周期任务按未来实例数 lookahead 补排；逾期实例按 miss_policy 处理
			upcoming, err := CountFutureOccurrences(ctx, task.ID, now)
			if err != nil || int(upcoming) >= lookahead {
				continue
			}
		} else {
			// 一次性 / 固定间隔 / fsrs：至多一条待做（含逾期），有则不补
			pending, err := CountPendingOccurrences(ctx, task.ID)
			if err != nil || pending > 0 {
				continue
			}
		}
		strat, err := GetStrategy(sched.Strategy)
		if err != nil {
			continue
		}
		// 基准时间 = max(now, 最近实例排期)：避免在已完成的触发点重复生成，
		// 取消未来实例后从该触发点之后继续排期。
		base := now
		if latest, err := FindLatestOccurrenceByTask(ctx, task.ID); err == nil && latest != nil && latest.ScheduledAt.After(base) {
			base = latest.ScheduledAt
		}
		at, ok, err := strat.Next(ctx, task, sched, base, nil)
		if err != nil {
			slog.Warn("taskflow: 计算下次排期失败", "taskId", task.ID, "err", err)
			continue
		}
		if !ok {
			continue
		}
		if _, err := createOccurrenceForTask(ctx, task, sched, at); err != nil {
			slog.Warn("taskflow: 补充实例失败", "taskId", task.ID, "err", err)
		}
	}
}