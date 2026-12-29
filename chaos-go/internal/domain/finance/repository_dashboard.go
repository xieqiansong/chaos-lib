package finance

import (
	"context"
	"time"
)

// dashCategoryAgg 上月按分类聚合的支出行。
type dashCategoryAgg struct {
	CategoryName *string
	TotalAmount  float64
	TxCount      int64
}

// dashDailyAgg 上月按交易日聚合的支出行。
type dashDailyAgg struct {
	TxDate      time.Time
	TotalAmount float64
}

// dashIncomeAgg 上月按来源聚合的收入行。
type dashIncomeAgg struct {
	Source      string
	TotalAmount float64
}

// listDashAccounts 看板账户：仅真实账户（Kind=real，未归档）。
// imported 是导入识别的「原账号」通道，余额为零基线小计，非真实世界余额，
// 进资产合计会造成重复计数——卡片列表与资产/负债汇总都不应包含。
func listDashAccounts(ctx context.Context) ([]Account, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Account
	err = g.Model(&Account{}).
		Where("archived = ? AND kind = ?", false, AccountKindReal).
		Order("id ASC").Find(&rows).Error
	return rows, err
}

func listDashDeposits(ctx context.Context) ([]Deposit, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Deposit
	err = g.Model(&Deposit{}).Order("id ASC").Find(&rows).Error
	return rows, err
}

func listDashDebts(ctx context.Context) ([]Debt, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Debt
	err = g.Model(&Debt{}).Where("settled = ?", false).Order("id ASC").Find(&rows).Error
	return rows, err
}

func listDashActiveInstallments(ctx context.Context) ([]Installment, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Installment
	err = g.Model(&Installment{}).Where("status = ?", InstallmentStatusActive).Order("id ASC").Find(&rows).Error
	return rows, err
}

func listDashAssets(ctx context.Context) ([]Asset, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Asset
	err = g.Model(&Asset{}).Where("archived = ?", false).Order("id ASC").Find(&rows).Error
	return rows, err
}

// dashListExpenseByCategory 统计 [start, endExclusive) 内的毛支出（按分类）：
// 仅支出方向（direction=expense，兼容无方向且金额为负的旧数据），排除已关联内部划转的行
// （银行流水腿被关联后与钱包到账腿互为同一笔内部流动，两侧都不计支出）；
// SUM(-amount) 直接得到正数支出额。
func dashListExpenseByCategory(ctx context.Context, start, endExclusive time.Time) ([]dashCategoryAgg, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []dashCategoryAgg
	err = g.Table("finance_transactions").
		Select("finance_categories.name AS category_name, SUM(-finance_transactions.amount) AS total_amount, COUNT(*) AS tx_count").
		Joins("LEFT JOIN finance_categories ON finance_categories.id = finance_transactions.category_id AND finance_categories.is_deleted = 0").
		Where("finance_transactions.is_deleted = 0 AND finance_transactions.is_effective = ? AND finance_transactions.tx_date >= ? AND finance_transactions.tx_date < ?", true, start, endExclusive).
		Where("(finance_transactions.direction = ? OR (finance_transactions.direction = '' AND finance_transactions.amount < 0))", DirectionExpense).
		Where("NOT EXISTS (SELECT 1 FROM finance_transaction_links l WHERE l.is_deleted = 0 AND (l.tx_id_low = finance_transactions.id OR l.tx_id_high = finance_transactions.id))").
		Group("finance_categories.name").
		Find(&rows).Error
	return rows, err
}

// dashListDailyExpense 统计 [start, endExclusive) 内的毛支出（按日期升序）：
// 口径与分类汇总一致（仅支出方向、排除已关联内部划转），金额为正数。
func dashListDailyExpense(ctx context.Context, start, endExclusive time.Time) ([]dashDailyAgg, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []dashDailyAgg
	err = g.Table("finance_transactions").
		Select("tx_date, SUM(-amount) AS total_amount").
		Where("is_deleted = 0 AND is_effective = ? AND tx_date >= ? AND tx_date < ?", true, start, endExclusive).
		Where("(direction = ? OR (direction = '' AND amount < 0))", DirectionExpense).
		Where("NOT EXISTS (SELECT 1 FROM finance_transaction_links l WHERE l.is_deleted = 0 AND (l.tx_id_low = finance_transactions.id OR l.tx_id_high = finance_transactions.id))").
		Group("tx_date").
		Order("tx_date ASC").
		Find(&rows).Error
	return rows, err
}

// dashListIncomeBySource 统计 [start, endExclusive) 内未删收入按来源的汇总。
func dashListIncomeBySource(ctx context.Context, start, endExclusive time.Time) ([]dashIncomeAgg, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []dashIncomeAgg
	err = g.Table("finance_incomes").
		Select("source, SUM(amount) AS total_amount").
		Where("is_deleted = 0 AND income_date >= ? AND income_date < ?", start, endExclusive).
		Group("source").
		Order("source ASC").
		Find(&rows).Error
	return rows, err
}
