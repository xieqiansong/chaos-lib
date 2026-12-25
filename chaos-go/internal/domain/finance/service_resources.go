package finance

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"
)

// resPrimaryAccounts 常用钱包账户置顶顺序（名称完全匹配）。
var resPrimaryAccounts = []string{"微信零钱", "微信零钱通", "支付宝余额", "余额宝", "QQ钱包余额"}

var errResCategoryDuplicate = errors.New("同类型下分类名称已存在")

func resRound1(v float64) float64 {
	return math.Round(v*10) / 10
}

// resDateUTC 取出时间的年月日并构造为 UTC 零点，便于跨时区按日历日计算差值。
func resDateUTC(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// resCalendarDays 按日历日计算 from → to 的天数差（可为负）。
func resCalendarDays(from, to time.Time) int {
	return int(resDateUTC(to).Sub(resDateUTC(from)).Hours() / 24)
}

func resAccountPriority(name string) int {
	for i, n := range resPrimaryAccounts {
		if n == name {
			return i
		}
	}
	return len(resPrimaryAccounts)
}

// resSortAccounts 按 常用钱包置顶优先级 → Type 升序 → ID 升序 排序。
func resSortAccounts(rows []*Account) {
	sort.SliceStable(rows, func(i, j int) bool {
		pi, pj := resAccountPriority(rows[i].Name), resAccountPriority(rows[j].Name)
		if pi != pj {
			return pi < pj
		}
		if rows[i].Type != rows[j].Type {
			return rows[i].Type < rows[j].Type
		}
		return rows[i].ID < rows[j].ID
	})
}

// resListAccounts 查询并排序账户；keyword 可选按 name/bank 模糊过滤。
func resListAccounts(ctx context.Context, keyword string) ([]*Account, error) {
	rows, err := resQueryAccounts(ctx, keyword)
	if err != nil {
		return nil, err
	}
	resSortAccounts(rows)
	return rows, nil
}

func resCheckCategoryDuplicate(ctx context.Context, row *Category, excludeID int) error {
	exists, err := resCategoryExists(ctx, row.Kind, row.Name, excludeID)
	if err != nil {
		return err
	}
	if exists {
		return errResCategoryDuplicate
	}
	return nil
}

// resCascadeDeleteAccountInstallments 账户删除后的级联软删。
func resCascadeDeleteAccountInstallments(ctx context.Context, accountID int) error {
	return resSoftDeleteInstallmentsByAccount(ctx, accountID)
}

// resReconcileAccounts 账户余额核对聚合。
func resReconcileAccounts(ctx context.Context) ([]*ReconcileRow, error) {
	accounts, err := resListAccounts(ctx, "")
	if err != nil {
		return nil, err
	}
	txs, err := resQueryTransactions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*ReconcileRow, 0, len(accounts))
	for _, acc := range accounts {
		out = append(out, resReconcileOne(acc, txs))
	}
	return out, nil
}

func resReconcileOne(acc *Account, all []*Transaction) *ReconcileRow {
	related := make([]*Transaction, 0)
	txs := make([]*Transaction, 0)
	for _, t := range all {
		relatedHere := (t.AccountID != nil && *t.AccountID == acc.ID) ||
			(t.TransferToAccountID != nil && *t.TransferToAccountID == acc.ID)
		if !relatedHere {
			continue
		}
		related = append(related, t)
		if t.IsEffective {
			txs = append(txs, t)
		}
	}

	var totalExpense, totalIncome, transferIn, transferOut float64
	var firstTx, lastTx time.Time
	hasDate := false
	for _, t := range txs {
		amt := math.Abs(t.Amount)
		switch {
		case t.Direction == DirectionExpense || (t.Direction == "" && t.Amount < 0):
			totalExpense += amt
		case t.Direction == DirectionIncome || (t.Direction == "" && t.Amount > 0):
			totalIncome += amt
		}
		if t.Direction == DirectionNeutral {
			if t.AccountID != nil && *t.AccountID == acc.ID {
				transferOut += amt
			}
			if t.TransferToAccountID != nil && *t.TransferToAccountID == acc.ID &&
				(t.AccountID == nil || *t.AccountID != acc.ID) {
				transferIn += amt
			}
		}
		if !t.TxDate.IsZero() {
			if !hasDate || t.TxDate.Before(firstTx) {
				firstTx = t.TxDate
			}
			if !hasDate || t.TxDate.After(lastTx) {
				lastTx = t.TxDate
			}
			hasDate = true
		}
	}

	baseNetChange := totalIncome - totalExpense + transferIn - transferOut
	var lqtYield float64
	if strings.Contains(acc.Name, "零钱通") {
		lqtYield = acc.LqtYield
	}
	totalIncomeWithYield := totalIncome + lqtYield
	netChange := baseNetChange + lqtYield

	firstStr, lastStr := "", ""
	if hasDate {
		firstStr = firstTx.Format("2006-01-02")
		lastStr = lastTx.Format("2006-01-02")
	}

	return &ReconcileRow{
		ID:               acc.ID,
		Name:             acc.Name,
		Bank:             acc.Bank,
		Type:             acc.Type,
		Last4:            acc.Last4,
		TxCount:          len(txs),
		IneffectiveCount: len(related) - len(txs),
		TotalExpense:     round2(totalExpense),
		TotalIncome:      round2(totalIncomeWithYield),
		TransferIn:       round2(transferIn),
		TransferOut:      round2(transferOut),
		BaseNetChange:    round2(baseNetChange),
		LqtYield:         round2(lqtYield),
		NetChange:        round2(netChange),
		FirstTxDate:      firstStr,
		LastTxDate:       lastStr,
		CurrentBalance:   acc.Balance,
		StoredBalance:    acc.Balance,
		EstimatedInitial: round2(acc.Balance - netChange),
	}
}

// resUpdateAccountBalance 保存账户当前余额；仅名称含「零钱通」时同时保存累计收益。
func resUpdateAccountBalance(ctx context.Context, id int, balance, lqtYield float64) (*Account, error) {
	acc, err := resFindAccountByID(ctx, id)
	if err != nil {
		return nil, err
	}
	acc.Balance = balance
	if strings.Contains(acc.Name, "零钱通") {
		acc.LqtYield = lqtYield
	}
	if err := resSaveAccountBalance(ctx, id, acc.Balance, acc.LqtYield); err != nil {
		return nil, err
	}
	return resFindAccountByID(ctx, id)
}

// resApplyInstallmentDefaults 创建分期时的默认值：每期金额、默认进行中状态。
func resApplyInstallmentDefaults(row *Installment) {
	if row.PeriodAmount == 0 && row.TotalPeriods > 0 {
		row.PeriodAmount = round2(row.TotalAmount / float64(row.TotalPeriods))
	}
	if row.Status == "" {
		row.Status = InstallmentStatusActive
	}
}

func resInstallmentRemainingPeriods(inst *Installment) int {
	rem := inst.TotalPeriods - inst.PaidPeriods
	if rem < 0 {
		rem = 0
	}
	return rem
}

func resInstallmentNextDueDate(inst *Installment, now time.Time) string {
	if inst.PaidPeriods >= inst.TotalPeriods {
		return ""
	}
	sd := inst.StartDate
	year := sd.Year() + (int(sd.Month())-1+inst.PaidPeriods)/12
	month := time.Month((int(sd.Month())-1+inst.PaidPeriods)%12 + 1)
	day := sd.Day()
	if day > 28 {
		day = 28
	}
	due := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	today := resDateUTC(now)
	if due.Before(today) {
		due = today
	}
	return due.Format("2006-01-02")
}

func resInstallmentOut(inst *Installment, now time.Time) *InstallmentOut {
	rem := resInstallmentRemainingPeriods(inst)
	return &InstallmentOut{
		Installment:      *inst,
		RemainingPeriods: rem,
		RemainingAmount:  round2(inst.PeriodAmount * float64(rem)),
		NextDueDate:      resInstallmentNextDueDate(inst, now),
	}
}

func resInstallmentOuts(rows []*Installment, now time.Time) []*InstallmentOut {
	out := make([]*InstallmentOut, 0, len(rows))
	for _, r := range rows {
		out = append(out, resInstallmentOut(r, now))
	}
	return out
}

// resPayInstallment 标记还一期；还满后状态置 done。
func resPayInstallment(ctx context.Context, id int) (*InstallmentOut, error) {
	inst, err := resFindInstallmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	inst.PaidPeriods++
	if inst.PaidPeriods >= inst.TotalPeriods {
		inst.Status = InstallmentStatusDone
	}
	if err := resSaveInstallmentProgress(ctx, inst.ID, inst.PaidPeriods, inst.Status); err != nil {
		return nil, err
	}
	updated, err := resFindInstallmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return resInstallmentOut(updated, time.Now()), nil
}

func resDepositOut(d *Deposit, now time.Time) *DepositOut {
	end := now
	if d.EndDate != nil {
		end = *d.EndDate
	}
	days := resCalendarDays(d.StartDate, end)
	if days < 0 {
		days = 0
	}
	var interest, total float64
	if d.IsFloating {
		interest = round2(d.CurrentValue - d.Principal)
		total = d.CurrentValue
	} else {
		interest = round2(d.Principal * d.AnnualRate / 100 * float64(days) / 365)
		total = round2(d.Principal + interest)
	}
	return &DepositOut{
		Deposit:           *d,
		EstimatedInterest: interest,
		EstimatedTotal:    total,
		DaysHeld:          days,
	}
}

func resDepositOuts(rows []*Deposit, now time.Time) []*DepositOut {
	out := make([]*DepositOut, 0, len(rows))
	for _, r := range rows {
		out = append(out, resDepositOut(r, now))
	}
	return out
}

func resDebtOut(d *Debt) *DebtOut {
	return &DebtOut{
		Debt:      *d,
		Remaining: round2(d.TotalAmount - d.PaidAmount),
	}
}

func resDebtOuts(rows []*Debt) []*DebtOut {
	out := make([]*DebtOut, 0, len(rows))
	for _, r := range rows {
		out = append(out, resDebtOut(r))
	}
	return out
}

func resAssetOut(a *Asset, now time.Time) *AssetOut {
	dep := round2(a.PurchasePrice - a.CurrentValue)
	pct := 0.0
	if a.PurchasePrice > 0 {
		pct = resRound1(dep / a.PurchasePrice * 100)
	}
	days := resCalendarDays(a.PurchaseDate, now)
	if days < 0 {
		days = 0
	}
	return &AssetOut{
		Asset:           *a,
		Depreciation:    dep,
		DepreciationPct: pct,
		DaysHeld:        days,
		YearsHeld:       round2(float64(days) / 365.25),
	}
}

func resAssetOuts(rows []*Asset, now time.Time) []*AssetOut {
	out := make([]*AssetOut, 0, len(rows))
	for _, r := range rows {
		out = append(out, resAssetOut(r, now))
	}
	return out
}

// resAssetSummary 汇总未归档物品资产（按类目 / 状况）。
func resAssetSummary(rows []*Asset) *AssetSummary {
	byCategory := make(map[string]AssetCategoryStat)
	byCondition := make(map[string]AssetConditionStat)
	summary := &AssetSummary{
		ByCategory:  byCategory,
		ByCondition: byCondition,
	}
	var totalPurchase, totalCurrent float64
	for _, a := range rows {
		cat := a.Category
		if cat == "" {
			cat = "其他"
		}
		cs := byCategory[cat]
		cs.Count++
		cs.Purchase += a.PurchasePrice
		cs.Current += a.CurrentValue
		byCategory[cat] = cs

		cond := a.Condition
		ks := byCondition[cond]
		ks.Count++
		ks.Purchase += a.PurchasePrice
		ks.Current += a.CurrentValue
		byCondition[cond] = ks

		totalPurchase += a.PurchasePrice
		totalCurrent += a.CurrentValue
		summary.TotalCount++
	}
	summary.TotalPurchase = round2(totalPurchase)
	summary.TotalCurrent = round2(totalCurrent)
	summary.TotalDepreciation = round2(totalPurchase - totalCurrent)
	for k, v := range byCategory {
		byCategory[k] = AssetCategoryStat{
			Count:        v.Count,
			Purchase:     round2(v.Purchase),
			Current:      round2(v.Current),
			Depreciation: round2(v.Purchase - v.Current),
		}
	}
	for k, v := range byCondition {
		byCondition[k] = AssetConditionStat{
			Count:    v.Count,
			Purchase: round2(v.Purchase),
			Current:  round2(v.Current),
		}
	}
	return summary
}
