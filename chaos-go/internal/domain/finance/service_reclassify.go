package finance

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
)

// Reclassify 未分类交易的批量重分类（供 cmd/reclassify 使用）：
// 用当前词表（importMatchCategory 同义词层 + importMatchByName 对方/描述层）
// 对 category_id IS NULL 的存量交易重新匹配，按方向选分类池（与导入时一致）。
// 已有分类的行不动（尊重人工修正）；不生效 / 已删行跳过。
// apply=false 时 dry-run，只统计不写库。

// ReclassifyChange 一条将要发生的改动。
type ReclassifyChange struct {
	TxID         int
	TxDate       string
	Source       string
	Counterpart  string
	Description  string
	Amount       float64
	CategoryID   int
	CategoryName string
	MatchedVia   string // synonym(原始分类) / counterpart(对方) / description(描述)
}

// ReclassifyResult 重分类执行结果。
type ReclassifyResult struct {
	Scanned int // 未分类总数
	Changed int // 本次匹配成功数
	Skipped int // 仍无法识别数
	Changes []ReclassifyChange
	Applied bool // 是否已写库
}

// ReclassifyUnassigned 重扫全部未分类交易；apply=false 只读不写。
func ReclassifyUnassigned(ctx context.Context, apply bool) (*ReclassifyResult, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}

	var categories []Category
	if err := g.Find(&categories).Error; err != nil {
		return nil, err
	}
	var expenseCats, incomeCats []Category
	for _, c := range categories {
		if c.Kind == CategoryKindExpense {
			expenseCats = append(expenseCats, c)
		} else {
			incomeCats = append(incomeCats, c)
		}
	}

	var txs []Transaction
	if err := g.Model(&Transaction{}).
		Where("is_deleted = 0 AND category_id IS NULL").
		Order("tx_date ASC, id ASC").Find(&txs).Error; err != nil {
		return nil, err
	}

	catNameByID := make(map[int]string, len(categories))
	for _, c := range categories {
		catNameByID[c.ID] = c.Name
	}

	res := &ReclassifyResult{Scanned: len(txs), Applied: apply}
	for _, t := range txs {
		// 与导入时同口径：金额符号决定支出 / 收入分类池
		cats := incomeCats
		if t.Amount < 0 {
			cats = expenseCats
		}

		var catID *int
		via := ""
		if id := importMatchCategory(t.RawCategory, cats); id != nil {
			catID, via = id, "原始分类"
		} else if id := importMatchByName(t.Counterpart, cats); id != nil {
			catID, via = id, "对方"
		} else if id := importMatchByName(t.Description, cats); id != nil {
			catID, via = id, "描述"
		}
		if catID == nil {
			res.Skipped++
			continue
		}

		res.Changes = append(res.Changes, ReclassifyChange{
			TxID:         t.ID,
			TxDate:       t.TxDate.Format("2006-01-02"),
			Source:       t.Source,
			Counterpart:  t.Counterpart,
			Description:  t.Description,
			Amount:       t.Amount,
			CategoryID:   *catID,
			CategoryName: catNameByID[*catID],
			MatchedVia:   via,
		})
	}
	res.Changed = len(res.Changes)

	if apply && res.Changed > 0 {
		for _, ch := range res.Changes {
			if err := g.Model(&Transaction{}).
				Where("id = ? AND category_id IS NULL", ch.TxID).
				Update("category_id", ch.CategoryID).Error; err != nil {
				return nil, fmt.Errorf("更新交易 %d: %w", ch.TxID, err)
			}
		}
		slog.Info("finance: 批量重分类完成", "changed", res.Changed, "skipped", res.Skipped)
	}
	return res, nil
}

// Print 打印重分类计划 / 结果摘要。
func (r *ReclassifyResult) Print(applied bool) {
	fmt.Printf("未分类交易扫描：%d 条，可归类 %d 条，仍无法识别 %d 条\n", r.Scanned, r.Changed, r.Skipped)

	// 按目标分类聚合展示
	byCat := make(map[string]int)
	for _, ch := range r.Changes {
		byCat[ch.CategoryName]++
	}
	names := make([]string, 0, len(byCat))
	for n := range byCat {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) > 0 {
		fmt.Println("\n按目标分类汇总：")
		for _, n := range names {
			fmt.Printf("  %-8s %d 条\n", n, byCat[n])
		}
	}

	if len(r.Changes) > 0 {
		fmt.Println("\n明细（最多展示 30 条）：")
		limit := len(r.Changes)
		if limit > 30 {
			limit = 30
		}
		for _, ch := range r.Changes[:limit] {
			text := ch.Counterpart
			if text == "" {
				text = ch.Description
			}
			fmt.Printf("  #%d %s %s %s → %s（按%s）\n",
				ch.TxID, ch.TxDate, money2(ch.Amount), truncStr(text, 24), ch.CategoryName, ch.MatchedVia)
		}
		if len(r.Changes) > limit {
			fmt.Printf("  … 其余 %d 条略\n", len(r.Changes)-limit)
		}
	}

	if applied {
		fmt.Printf("\n已写库：%d 条分类已更新\n", r.Changed)
	} else {
		fmt.Println("\n[dry-run] 未写库；确认无误后加 -run 执行")
	}
}

func money2(v float64) string {
	return fmt.Sprintf("%+.2f", v)
}

func truncStr(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-1]) + "…"
}
