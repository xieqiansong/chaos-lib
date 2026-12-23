package taskplan

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const defaultRootPlanName = "每日任务"

func DailyStats(ctx context.Context, days int) ([]DailyPoint, error) {
	today := todayStart()
	cutoff := today.AddDate(0, 0, -days)
	rows, err := DailyCompletionRows(ctx, cutoff)
	if err != nil {
		return nil, err
	}
	rowMap := countByLocalDate(rows)
	result := make([]DailyPoint, 0, days+1)
	for i := days; i >= 0; i-- {
		key := today.AddDate(0, 0, -i).Format("2006-01-02")
		result = append(result, DailyPoint{Date: key, Count: rowMap[key]})
	}
	return result, nil
}

func ActiveStats(ctx context.Context, start, end time.Time) ([]DailyPoint, error) {
	rows, err := ActiveStartRows(ctx, start, end)
	if err != nil {
		return nil, err
	}
	rowMap := countByLocalDate(rows)
	result := make([]DailyPoint, 0, 30)
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		result = append(result, DailyPoint{Date: key, Count: rowMap[key]})
	}
	return result, nil
}

func BuildContributionStats(ctx context.Context, planID int, rootName string) (*ContributionStats, error) {
	today := todayStart()

	start := today.AddDate(-1, 0, 1)

	var roots []TaskPlan
	if planID > 0 {
		plan, err := FindActiveUnsuspendedPlanByID(ctx, planID)
		if err != nil {
			return nil, err
		}
		roots = append(roots, *plan)
	} else {
		if strings.TrimSpace(rootName) == "" {
			rootName = defaultRootPlanName
		}
		plans, err := FindActiveUnsuspendedPlansByName(ctx, rootName)
		if err != nil {
			return nil, fmt.Errorf("查询计划失败: %w", err)
		}
		roots = plans
	}

	options := make([]TaskPlan, 0, 8)
	resolvedRootName := ""
	for _, root := range roots {
		if resolvedRootName == "" {
			resolvedRootName = root.Name
		}
		children, err := ListChildren(ctx, root.ID)
		if err != nil {
			return nil, fmt.Errorf("查询子计划失败: %w", err)
		}
		if len(children) == 0 {
			options = append(options, root)
		} else {
			options = append(options, children...)
		}
	}

	owner := make(map[int]int)
	for idx := range options {
		ids, err := CollectDescendantPlanIDs(ctx, options[idx].ID)
		if err != nil {
			return nil, fmt.Errorf("收集子计划失败: %w", err)
		}
		for _, id := range ids {
			owner[id] = idx
		}
	}

	counts := make([]map[string]int, len(options))
	for i := range counts {
		counts[i] = make(map[string]int)
	}
	if len(owner) > 0 {
		planIDs := make([]int, 0, len(owner))
		for id := range owner {
			planIDs = append(planIDs, id)
		}
		rows, err := ContributionRows(ctx, planIDs, start)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			idx, ok := owner[r.PlanID]
			if !ok {
				continue
			}
			key := localDateKey(r.StartedAt)
			counts[idx][key]++
		}
	}

	items := make([]ContributionItem, 0, len(options))
	for i, opt := range options {
		items = append(items, buildContributionItem(opt.ID, opt.Name, start, today, counts[i]))
	}
	return &ContributionStats{
		RootName: resolvedRootName,
		Start:    start.Format("2006-01-02"),
		End:      today.Format("2006-01-02"),
		Items:    items,
	}, nil
}

func buildContributionItem(id int, name string, start, today time.Time, counts map[string]int) ContributionItem {
	days := make([]DailyPoint, 0, 366)
	total := 0
	for d := start; !d.After(today); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		count := counts[key]
		total += count
		days = append(days, DailyPoint{Date: key, Count: count})
	}
	return ContributionItem{ID: id, Name: name, Total: total, Days: days}
}

func todayStart() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
}

func localDateKey(t time.Time) string {
	local := t.In(time.Local)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.Local).Format("2006-01-02")
}

func countByLocalDate(rows []time.Time) map[string]int {
	rowMap := make(map[string]int, len(rows))
	for _, r := range rows {
		rowMap[localDateKey(r)]++
	}
	return rowMap
}
