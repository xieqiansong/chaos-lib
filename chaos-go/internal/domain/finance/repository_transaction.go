package finance

import (
	"context"
	"strings"
	"time"

	"chaos-go/internal/framework/pagination"
)

// txSummaryRow 按 category_id 聚合后的原始汇总行。
type txSummaryRow struct {
	CategoryID  *int
	TotalAmount float64
	TxCount     int64
}

func txListRepo(ctx context.Context, p txListParams) ([]Transaction, int64, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, 0, err
	}
	q := g.Model(&Transaction{})
	if p.Start != nil {
		q = q.Where("tx_date >= ?", *p.Start)
	}
	if p.EndExclusive != nil {
		q = q.Where("tx_date < ?", *p.EndExclusive)
	}
	if p.Source != "" {
		q = q.Where("source = ?", p.Source)
	}
	if p.CategoryID != nil {
		q = q.Where("category_id = ?", *p.CategoryID)
	}
	if p.AccountID != nil {
		q = q.Where("account_id = ?", *p.AccountID)
	}
	if p.IsEffective != nil {
		q = q.Where("is_effective = ?", *p.IsEffective)
	}
	if kw := strings.TrimSpace(p.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("(counterpart LIKE ? OR description LIKE ? OR note LIKE ?)", like, like, like)
	}
	q = q.Order("tx_date DESC, id DESC")

	qq := pagination.Query{Page: p.Page, PageSize: p.PageSize}
	if qq.Page < 1 {
		qq.Page = pagination.DefaultPage
	}
	if qq.PageSize < 1 {
		qq.PageSize = pagination.DefaultPageSize
	}
	if qq.PageSize > pagination.MaxPageSize {
		qq.PageSize = pagination.MaxPageSize
	}

	var list []Transaction
	total, err := pagination.Paginate(q, &list, qq)
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func txCreateRepo(ctx context.Context, row *Transaction) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Create(row).Error
}

func txSummaryRepo(ctx context.Context, start, endExclusive time.Time) ([]txSummaryRow, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []txSummaryRow
	err = g.Model(&Transaction{}).
		Select("category_id, SUM(amount) AS total_amount, COUNT(*) AS tx_count").
		Where("is_effective = ? AND tx_date >= ? AND tx_date < ?", true, start, endExclusive).
		Group("category_id").
		Order("category_id ASC").
		Find(&rows).Error
	return rows, err
}

func txNameMaps(ctx context.Context, rows []Transaction) (map[int]string, map[int]string, error) {
	catIDs := make([]int, 0)
	accIDs := make([]int, 0)
	seenCat := map[int]bool{}
	seenAcc := map[int]bool{}
	for _, r := range rows {
		if r.CategoryID != nil && !seenCat[*r.CategoryID] {
			seenCat[*r.CategoryID] = true
			catIDs = append(catIDs, *r.CategoryID)
		}
		if r.AccountID != nil && !seenAcc[*r.AccountID] {
			seenAcc[*r.AccountID] = true
			accIDs = append(accIDs, *r.AccountID)
		}
	}

	catNames := map[int]string{}
	if len(catIDs) > 0 {
		g, err := db(ctx)
		if err != nil {
			return nil, nil, err
		}
		var cats []Category
		if err := g.Model(&Category{}).Where("id IN ?", catIDs).Find(&cats).Error; err != nil {
			return nil, nil, err
		}
		for _, c := range cats {
			catNames[c.ID] = c.Name
		}
	}

	accNames := map[int]string{}
	if len(accIDs) > 0 {
		g, err := db(ctx)
		if err != nil {
			return nil, nil, err
		}
		var accs []Account
		if err := g.Model(&Account{}).Where("id IN ?", accIDs).Find(&accs).Error; err != nil {
			return nil, nil, err
		}
		for _, a := range accs {
			accNames[a.ID] = a.Name
		}
	}
	return catNames, accNames, nil
}

func txCategoryNames(ctx context.Context) (map[int]string, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var cats []Category
	if err := g.Model(&Category{}).Find(&cats).Error; err != nil {
		return nil, err
	}
	out := make(map[int]string, len(cats))
	for _, c := range cats {
		out[c.ID] = c.Name
	}
	return out, nil
}
