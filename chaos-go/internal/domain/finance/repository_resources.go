package finance

import (
	"context"
	"errors"
	"strings"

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

func resSaveAccountBalance(ctx context.Context, id int, balance, lqtYield float64) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&Account{}).Where("id = ?", id).Updates(map[string]any{
		"balance":   balance,
		"lqt_yield": lqtYield,
	}).Error
}

// resSoftDeleteInstallmentsByAccount 软删指定账户下的全部分期。
func resSoftDeleteInstallmentsByAccount(ctx context.Context, accountID int) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Where("account_id = ?", accountID).Delete(&Installment{}).Error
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

// resQueryAssets 查询物品资产；includeArchived=false 时仅返回未归档，按 purchase_price DESC, id DESC。
func resQueryAssets(ctx context.Context, includeArchived bool) ([]*Asset, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	q := g.Model(&Asset{})
	if !includeArchived {
		q = q.Where("archived = ?", false)
	}
	var rows []*Asset
	if err := q.Order("purchase_price DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
