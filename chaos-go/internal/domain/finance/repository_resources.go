package finance

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
)

// resCategoryExists 判断同一 kind+name 的未删除分类是否已存在（excludeID>0 时排除自身）。
func resCategoryExists(ctx context.Context, kind, name string, excludeID int) (bool, error) {
	g, err := db(ctx)
	if err != nil {
		return false, err
	}
	q := g.Model(&Category{}).Where("kind = ? AND name = ?", kind, name)
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// resQueryAccounts 查询全部未删除账户；keyword 可选按 name/bank 模糊匹配。
func resQueryAccounts(ctx context.Context, keyword string) ([]*Account, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	q := g.Model(&Account{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR bank LIKE ?", like, like)
	}
	var rows []*Account
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func resFindAccountByID(ctx context.Context, id int) (*Account, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var row Account
	if err := g.First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAccountNotFound
		}
		return nil, err
	}
	return &row, nil
}

func resUpdateAccountBalanceCache(ctx context.Context, id int, balance float64) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&Account{}).Where("id = ?", id).Update("balance", balance).Error
}

// resUnbindAccountRepo 解绑 imported 账户的真实账户挂载：显式把 parent_id 置 NULL。
// 不能走通用 update 的 map patch（键名驼峰未转列名 + null 值被 GORM 零值忽略）。
func resUnbindAccountRepo(ctx context.Context, id int) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&Account{}).Where("id = ?", id).Update("parent_id", nil).Error
}

// ── 余额观察点 ─────────────────────────────────────

// resQueryObserves 查询指定账户的全部观察点，按观察日期 ASC、ID ASC（同日多点的旧点在前）。
func resQueryObserves(ctx context.Context, accountID int) ([]*BalanceObserve, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []*BalanceObserve
	if err := g.Where("account_id = ?", accountID).
		Order("observed_at ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// resAllObservesAsMap 查询全部观察点，按账户分组（重新算缓存用，避免逐账户查询）。
func resAllObservesAsMap(ctx context.Context) (map[int][]*BalanceObserve, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []*BalanceObserve
	if err := g.Order("observed_at ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[int][]*BalanceObserve)
	for _, r := range rows {
		out[r.AccountID] = append(out[r.AccountID], r)
	}
	return out, nil
}

func resObserveExistsOnDate(ctx context.Context, accountID int, day time.Time) (bool, error) {
	g, err := db(ctx)
	if err != nil {
		return false, err
	}
	var count int64
	if err := g.Model(&BalanceObserve{}).
		Where("account_id = ? AND observed_at = ?", accountID, day).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func resSaveObserve(ctx context.Context, row *BalanceObserve) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Create(row).Error
}

func resFindObserveByID(ctx context.Context, id int) (*BalanceObserve, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var row BalanceObserve
	if err := g.First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrObserveNotFound
		}
		return nil, err
	}
	return &row, nil
}

// resSoftDeleteInstallmentsByAccount 软删指定账户下的全部分期。
func resSoftDeleteInstallmentsByAccount(ctx context.Context, accountID int) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Where("account_id = ?", accountID).Delete(&Installment{}).Error
}

// resSoftDeleteObservesByAccount 账户删除后级联软删其观察点。
func resSoftDeleteObservesByAccount(ctx context.Context, accountID int) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Where("account_id = ?", accountID).Delete(&BalanceObserve{}).Error
}

// resQueryTransactions 查询全部未删除交易，供余额核对聚合使用。
func resQueryTransactions(ctx context.Context) ([]*Transaction, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []*Transaction
	if err := g.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func resFindInstallmentByID(ctx context.Context, id int) (*Installment, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var row Installment
	if err := g.First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInstallmentNotFound
		}
		return nil, err
	}
	return &row, nil
}

func resSaveInstallmentProgress(ctx context.Context, id, paidPeriods int, status string) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&Installment{}).Where("id = ?", id).Updates(map[string]any{
		"paid_periods": paidPeriods,
		"status":       status,
	}).Error
}

// resQueryAssets 查询物品资产：按关键词 / 类目 / 状况 / 账户过滤；默认仅未归档，
// 排序默认 purchase_price DESC, id DESC，支持白名单列排序。
func resQueryAssets(ctx context.Context, opts resAssetQuery) ([]*Asset, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	q := g.Model(&Asset{})
	if !opts.IncludeArchived {
		q = q.Where("archived = ?", false)
	}
	if kw := strings.TrimSpace(opts.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("(name LIKE ? OR category LIKE ? OR location LIKE ? OR serial_no LIKE ? OR note LIKE ?)",
			like, like, like, like, like)
	}
	if opts.Condition != "" {
		q = q.Where("condition = ?", opts.Condition)
	}
	if opts.Category != "" {
		q = q.Where("category = ?", opts.Category)
	}
	if opts.AccountID != nil {
		q = q.Where("account_id = ?", *opts.AccountID)
	}
	order := "purchase_price DESC, id DESC"
	if opts.SortBy != "" {
		dir := "ASC"
		if opts.Desc {
			dir = "DESC"
		}
		order = opts.SortBy + " " + dir + ", id DESC"
	}
	var rows []*Asset
	if err := q.Order(order).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
