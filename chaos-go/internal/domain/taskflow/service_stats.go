package taskflow

import (
	"context"
	"time"
)

const statsDateLayout = "2006-01-02"

// DailyStats 近 N 天每日完成实例数（含今天，零填充）。
func DailyStats(ctx context.Context, days int) ([]DailyPoint, error) {
	if days <= 0 || days > 366 {
		days = 7
	}
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -(days - 1))
	rows, err := DailyCompletionRows(ctx, start)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, t := range rows {
		counts[t.Format(statsDateLayout)]++
	}
	out := make([]DailyPoint, 0, days)
	for i := 0; i < days; i++ {
		d := start.AddDate(0, 0, i)
		key := d.Format(statsDateLayout)
		out = append(out, DailyPoint{Date: key, Count: counts[key]})
	}
	return out, nil
}

// ActiveStats 区间内每日排期量（不含取消 / 跳过），反映计划负载。
func ActiveStats(ctx context.Context, start, end time.Time) ([]DailyPoint, error) {
	rows, err := ScheduledRows(ctx, start, end)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, t := range rows {
		counts[t.Format(statsDateLayout)]++
	}
	var out []DailyPoint
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		key := d.Format(statsDateLayout)
		out = append(out, DailyPoint{Date: key, Count: counts[key]})
	}
	return out, nil
}

// BuildContributionStats 贡献热力图：按项目子树或任务子树统计每个任务的每日完成数。
func BuildContributionStats(ctx context.Context, projectID, taskID, days int) (*ContributionStats, error) {
	if days <= 0 || days > 366 {
		days = 90
	}
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -(days - 1))

	var tasks []Task
	var err error
	switch {
	case taskID > 0:
		var ids []int
		ids, err = CollectDescendantTaskIDs(ctx, taskID)
		if err != nil {
			return nil, err
		}
		tasks, err = ListTasks(ctx, TaskFilter{})
		if err != nil {
			return nil, err
		}
		idSet := map[int]bool{}
		for _, id := range ids {
			idSet[id] = true
		}
		filtered := tasks[:0]
		for _, t := range tasks {
			if idSet[t.ID] {
				filtered = append(filtered, t)
			}
		}
		tasks = filtered
	case projectID > 0:
		tasks, err = ListTasks(ctx, TaskFilter{ProjectID: projectID})
		if err != nil {
			return nil, err
		}
	default:
		tasks, err = ListTasks(ctx, TaskFilter{})
		if err != nil {
			return nil, err
		}
	}

	ids := make([]int, 0, len(tasks))
	for _, t := range tasks {
		ids = append(ids, t.ID)
	}
	stats := &ContributionStats{
		Start: start.Format(statsDateLayout),
		End:   now.Format(statsDateLayout),
		Items: make([]ContributionItem, 0, len(tasks)),
	}
	if len(ids) == 0 {
		return stats, nil
	}
	rows, err := ContributionRows(ctx, ids, start)
	if err != nil {
		return nil, err
	}
	byTask := map[int]map[string]int{}
	for _, r := range rows {
		if byTask[r.TaskID] == nil {
			byTask[r.TaskID] = map[string]int{}
		}
		byTask[r.TaskID][r.CompletedAt.Format(statsDateLayout)]++
	}
	for _, t := range tasks {
		counts := byTask[t.ID]
		total := 0
		for _, c := range counts {
			total += c
		}
		if total == 0 {
			continue
		}
		itemDays := make([]DailyPoint, 0, days)
		for i := 0; i < days; i++ {
			key := start.AddDate(0, 0, i).Format(statsDateLayout)
			if counts[key] > 0 {
				itemDays = append(itemDays, DailyPoint{Date: key, Count: counts[key]})
			}
		}
		stats.Items = append(stats.Items, ContributionItem{ID: t.ID, Name: t.Title, Total: total, Days: itemDays})
	}
	return stats, nil
}