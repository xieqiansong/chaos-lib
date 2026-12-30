package finance

import (
	"context"
	"errors"
	"math"
	"sort"
	"time"
)

// resPrimaryAccounts 常用钱包账户置顶顺序（名称完全匹配）。
var resPrimaryAccounts = []string{"微信零钱", "微信零钱通", "支付宝余额", "余额宝", "朝朝宝", "QQ钱包余额"}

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

// resAccountKindPriority 真实账户（real）置顶，导入识别账户（imported）置后。
func resAccountKindPriority(kind string) int {
	if kind == AccountKindReal {
		return 0
	}
	return 1
}

// resSortAccounts 按 Kind（real 在前 imported 在后）→ 常用钱包置顶优先级 → Type 升序 → ID 升序 排序。
func resSortAccounts(rows []*Account) {
	sort.SliceStable(rows, func(i, j int) bool {
		ki, kj := resAccountKindPriority(rows[i].Kind), resAccountKindPriority(rows[j].Kind)
		if ki != kj {
			return ki < kj
		}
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

// resUnbindAccount 解绑 imported 账户的真实账户挂载（parent_id 置 NULL，回到待整理）。
// 只有 imported 且当前已挂载的账户允许解绑；解绑后交易关联仍按账户本身保留，不影响推算余额。
func resUnbindAccount(ctx context.Context, accountID int) (*Account, error) {
	acc, err := resFindAccountByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if acc.Kind != AccountKindImported {
		return nil, ErrInvalidParam
	}
	if acc.ParentID == nil {
		return acc, nil // 本就未挂载，幂等返回
	}
	if err := resUnbindAccountRepo(ctx, accountID); err != nil {
		return nil, err
	}
	acc.ParentID = nil
	return acc, nil
}

// ── 余额观算点模型：净流统计与推算 ───────────────────────

// resFlowStats 一段区间内与账户相关交易的聚合（仅统计 IsEffective 生效交易）。
// 区间语义为 (after, upto]（日期粒度，含 upto 当日）；after 为 nil 表示不限起点（含全部历史），
// upto 为 nil 表示不限终点。无观察点的账户即“零基线”：全部历史净流从 0 开始累计。
type resFlowStats struct {
	Expense     float64
	Income      float64
	TransferIn  float64
	TransferOut float64
	Count       int
	first, last time.Time
	hasDate     bool
}

func (s resFlowStats) Net() float64 { return s.Income - s.Expense + s.TransferIn - s.TransferOut }

// resAccountSourceSet 收集账户主体交易（account_id=本账户）的所有非空 source 集合。
// 用于判断 transfer_to 腿是否与本账户"同体系"——跨体系的转入腿不参与本账户对账。
func resAccountSourceSet(accountID int, all []*Transaction) map[string]bool {
	set := make(map[string]bool)
	for _, t := range all {
		if !t.IsEffective || t.AccountID == nil || *t.AccountID != accountID {
			continue
		}
		if t.Source != "" {
			set[t.Source] = true
		}
	}
	return set
}

func resFlowStatsForAccount(accountID int, all []*Transaction, after, upto *time.Time) resFlowStats {
	var s resFlowStats
	// 归集口径（2026-12-25）：transfer_to 腿只认与账户主体同体系（source 匹配）的行，
	// 避免微信账单的提现腿跑到工行账户净流里。from 行（本账户自己账单）无论 source 都归集。
	srcSet := resAccountSourceSet(accountID, all)
	for _, t := range all {
		if !t.IsEffective {
			continue
		}
		from := t.AccountID != nil && *t.AccountID == accountID
		to := t.TransferToAccountID != nil && *t.TransferToAccountID == accountID
		// to 行：账户主体有 source 时要求同体系（隔离跨账单腿）；主体无 source（手工补记）时不限制
		if to && !from && len(srcSet) > 0 && !srcSet[t.Source] {
			to = false
		}
		if !from && !to {
			continue
		}
		day := resDateUTC(t.TxDate)
		if after != nil && !day.After(*after) {
			continue
		}
		if upto != nil && day.After(*upto) {
			continue
		}
		amt := math.Abs(t.Amount)
		switch {
		case t.Direction == DirectionExpense || (t.Direction == "" && t.Amount < 0):
			s.Expense += amt
		case t.Direction == DirectionIncome || (t.Direction == "" && t.Amount > 0):
			s.Income += amt
		case t.Direction == DirectionNeutral:
			// 自转（双腿同一账户）不改变余额，转入转出都不计
			if from && !to {
				s.TransferOut += amt
			}
			if to && !from {
				s.TransferIn += amt
			}
		}
		if !t.TxDate.IsZero() {
			if !s.hasDate || day.Before(s.first) {
				s.first = day
			}
			if !s.hasDate || day.After(s.last) {
				s.last = day
			}
			s.hasDate = true
		}
		s.Count++
	}
	return s
}

// resCountRelatedIneffective 统计区间内与账户相关但不生效的交易数（只展示用）。
// 口径与 resFlowStatsForAccount 对齐：to 行只认同体系。
func resCountRelatedIneffective(accountID int, all []*Transaction, after, upto *time.Time) int {
	n := 0
	srcSet := resAccountSourceSet(accountID, all)
	for _, t := range all {
		if t.IsEffective {
			continue
		}
		from := t.AccountID != nil && *t.AccountID == accountID
		to := t.TransferToAccountID != nil && *t.TransferToAccountID == accountID
		if to && !from && len(srcSet) > 0 && !srcSet[t.Source] {
			to = false
		}
		if !from && !to {
			continue
		}
		day := resDateUTC(t.TxDate)
		if after != nil && !day.After(*after) {
			continue
		}
		if upto != nil && day.After(*upto) {
			continue
		}
		n++
	}
	return n
}

// resComputedBalance 推算余额 = 最新观察点余额 + 点后净流；无观察点时 = 全部净流（零基线）。
// observes 需已按 observed_at ASC 排序。
func resComputedBalance(accountID int, all []*Transaction, observes []*BalanceObserve) float64 {
	var afterDay *time.Time
	base := 0.0
	if n := len(observes); n > 0 {
		d := resDateUTC(observes[n-1].ObservedAt)
		afterDay = &d
		base = observes[n-1].Balance
	}
	return round2(base + resFlowStatsForAccount(accountID, all, afterDay, nil).Net())
}

// resReconcileAccounts 账户余额核对聚合：每账户 → 最新观察点 + 点后净流 + 推算余额 + 最近区间差异。
// 仅展示 Kind=real（真实账户）；imported（导入识别的原账号）不参与余额核对——
// 余额观察点挂在 real 上，imported 是 real 的通道叫法，不需要单独核对。
func resReconcileAccounts(ctx context.Context) ([]*ReconcileRow, error) {
	accounts, err := resListAccounts(ctx, "")
	if err != nil {
		return nil, err
	}
	txs, err := resQueryTransactions(ctx)
	if err != nil {
		return nil, err
	}
	observes, err := resAllObservesAsMap(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]*ReconcileRow, 0, len(accounts))
	for _, acc := range accounts {
		if acc.Kind != AccountKindReal {
			continue
		}
		out = append(out, resReconcileOne(acc, txs, observes[acc.ID], now))
	}
	return out, nil
}

// resYieldOf 观察点累计收益快照（未填为 0）。
// 备注：未填收益的点按 0 参与区间计算，其收益增量会被计入对账差异——零钱通 / 朝朝宝等收益型账户建议每次都照 App 填写。
func resYieldOf(o *BalanceObserve) float64 {
	if o != nil && o.LqtYield != nil {
		return *o.LqtYield
	}
	return 0
}

// resReconcileOne 账户核对聚合行（观察点模型；零钱通收益增量计入区间期望值）。
func resReconcileOne(acc *Account, all []*Transaction, observes []*BalanceObserve, now time.Time) *ReconcileRow {
	// observes 已按 observed_at ASC 排序
	var latest *BalanceObserve
	if n := len(observes); n > 0 {
		latest = observes[n-1]
	}
	var afterDay *time.Time
	base := 0.0
	latestDay := time.Time{}
	if latest != nil {
		latestDay = resDateUTC(latest.ObservedAt)
		afterDay = &latestDay
		base = latest.Balance
	}

	since := resFlowStatsForAccount(acc.ID, all, afterDay, nil)

	row := &ReconcileRow{
		ID:               acc.ID,
		Name:             acc.Name,
		Bank:             acc.Bank,
		Type:             acc.Type,
		Last4:            acc.Last4,
		ObserveCount:     len(observes),
		HasObserve:       latest != nil,
		SinceTxCount:     since.Count,
		SinceIneffective: resCountRelatedIneffective(acc.ID, all, afterDay, nil),
		SinceExpense:     round2(since.Expense),
		SinceIncome:      round2(since.Income),
		SinceTransferIn:  round2(since.TransferIn),
		SinceTransferOut: round2(since.TransferOut),
		SinceNetChange:   round2(since.Net()),
		ComputedBalance:  round2(base + since.Net()),
	}
	if latest != nil {
		row.LatestObserveDate = latestDay.Format("2006-01-02")
		row.LatestObserveBalance = latest.Balance
		row.DaysSinceObserve = resCalendarDays(latestDay, now)
	}
	if since.hasDate {
		row.SinceFirstTxDate = since.first.Format("2006-01-02")
		row.SinceLastTxDate = since.last.Format("2006-01-02")
	}

	// 最近区间差异：最新观察点 vs 前一真实点；只有一个点时 vs 隐式零基线（全部历史净流）。
	// 零钱通 / 朝朝宝收益不入账单，其余额含收益：期望值需加回区间收益增量（后点收益快照 − 前点），
	// 否则收益会被当成正差异，掩盖真正漏账。
	if latest != nil {
		var prevDay *time.Time
		prevBalance := 0.0
		prevYield := 0.0
		if n := len(observes); n >= 2 {
			d := resDateUTC(observes[n-2].ObservedAt)
			prevDay = &d
			prevBalance = observes[n-2].Balance
			prevYield = resYieldOf(observes[n-2])
		}
		interval := resFlowStatsForAccount(acc.ID, all, prevDay, &latestDay)
		yieldDelta := resYieldOf(latest) - prevYield
		expected := round2(prevBalance + interval.Net() + yieldDelta)
		diff := round2(latest.Balance - expected)
		row.LastDiff = &diff
	}
	return row
}

// resObserveCreate 新建观察点：账户存在、日期合法、同账户同日不重复；创建后重算余额缓存。
func resObserveCreate(ctx context.Context, accountID int, day time.Time, balance float64, lqtYield *float64, note string) (*BalanceObserve, error) {
	if _, err := resFindAccountByID(ctx, accountID); err != nil {
		return nil, err
	}
	d := resDateUTC(day)
	exists, err := resObserveExistsOnDate(ctx, accountID, d)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrObserveDuplicate
	}
	row := &BalanceObserve{
		AccountID:  accountID,
		ObservedAt: d,
		Balance:    round2(balance),
		LqtYield:   lqtYield,
		Source:     ObserveSourceManual,
		Note:       note,
	}
	if err := resSaveObserve(ctx, row); err != nil {
		return nil, err
	}
	if err := resRecomputeAccountBalance(ctx, accountID); err != nil {
		return nil, err
	}
	return row, nil
}

// resObserveAnalysis 单账户观察点序列：相邻区间净流 / 期望 / 差异 + 点后尾段。
func resObserveAnalysis(ctx context.Context, accountID int) (*ObserveAnalysis, error) {
	acc, err := resFindAccountByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	observes, err := resQueryObserves(ctx, accountID)
	if err != nil {
		return nil, err
	}
	txs, err := resQueryTransactions(ctx)
	if err != nil {
		return nil, err
	}
	out := &ObserveAnalysis{AccountID: acc.ID, AccountName: acc.Name, Points: []ObservePointOut{}}
	if len(observes) == 0 {
		since := resFlowStatsForAccount(acc.ID, txs, nil, nil)
		out.SinceNetChange = round2(since.Net())
		out.SinceTxCount = since.Count
		out.ComputedBalance = round2(since.Net())
		return out, nil
	}

	// 锚点序列：首点之前若有历史交易，则前置一条隐式零基线（余额 0，日期为最早交易前一日）
	type anchor struct {
		id      int
		day     time.Time
		balance float64
		yield   float64
		observe *BalanceObserve
	}
	firstDay := resDateUTC(observes[0].ObservedAt)
	anchors := make([]anchor, 0, len(observes)+1)
	if earliest, ok := resEarliestRelatedDay(acc.ID, txs, firstDay); ok {
		anchors = append(anchors, anchor{day: earliest.AddDate(0, 0, -1), yield: 0})
	}
	for _, o := range observes {
		anchors = append(anchors, anchor{id: o.ID, day: resDateUTC(o.ObservedAt), balance: o.Balance, yield: resYieldOf(o), observe: o})
	}

	for i, a := range anchors {
		p := ObservePointOut{
			ID:         a.id,
			ObservedAt: a.day.Format("2006-01-02"),
			Balance:    a.balance,
		}
		if a.observe != nil {
			p.LqtYield = a.observe.LqtYield
			p.Source = a.observe.Source
			p.Note = a.observe.Note
		} else {
			p.Source = "baseline"
			p.Note = "隐式基线（从 0 开始记账）"
		}
		if i > 0 {
			prev := anchors[i-1]
			stats := resFlowStatsForAccount(acc.ID, txs, &prev.day, &a.day)
			net := round2(stats.Net())
			// 零钱通 / 朝朝宝收益不入账单：期望值加回区间收益增量，差异才只剩真正漏账
			yieldDelta := round2(a.yield - prev.yield)
			expected := round2(prev.balance + net + yieldDelta)
			diff := round2(a.balance - expected)
			p.TxCount = stats.Count
			p.YieldDelta = yieldDelta
			p.NetFlow = &net
			p.Expected = &expected
			p.Diff = &diff
		}
		out.Points = append(out.Points, p)
	}

	lastDay := anchors[len(anchors)-1].day
	since := resFlowStatsForAccount(acc.ID, txs, &lastDay, nil)
	out.SinceNetChange = round2(since.Net())
	out.SinceTxCount = since.Count
	out.ComputedBalance = round2(anchors[len(anchors)-1].balance + since.Net())
	return out, nil
}

// resEarliestRelatedDay 找出不晚于 upto（日历日，含当日）的最早相关生效交易日。
// 口径与 resFlowStatsForAccount 对齐：to 行只认同体系。
func resEarliestRelatedDay(accountID int, all []*Transaction, upto time.Time) (time.Time, bool) {
	var earliest time.Time
	found := false
	srcSet := resAccountSourceSet(accountID, all)
	for _, t := range all {
		if !t.IsEffective {
			continue
		}
		from := t.AccountID != nil && *t.AccountID == accountID
		to := t.TransferToAccountID != nil && *t.TransferToAccountID == accountID
		if to && !from && len(srcSet) > 0 && !srcSet[t.Source] {
			to = false
		}
		if !from && !to {
			continue
		}
		day := resDateUTC(t.TxDate)
		if day.After(upto) {
			continue
		}
		if !found || day.Before(earliest) {
			earliest = day
			found = true
		}
	}
	return earliest, found
}

// resRecomputeAccountBalance 重算单账户余额缓存（观察点变更后调用）。
func resRecomputeAccountBalance(ctx context.Context, accountID int) error {
	acc, err := resFindAccountByID(ctx, accountID)
	if err != nil {
		return err
	}
	observes, err := resQueryObserves(ctx, accountID)
	if err != nil {
		return err
	}
	txs, err := resQueryTransactions(ctx)
	if err != nil {
		return err
	}
	computed := resComputedBalance(acc.ID, txs, observes)
	if math.Abs(computed-acc.Balance) > 1e-9 {
		return resUpdateAccountBalanceCache(ctx, accountID, computed)
	}
	return nil
}

// resRecomputeAllAccountBalances 交易增删改 / 导入后全量重算（家庭数据量级下开销可忽略）。
func resRecomputeAllAccountBalances(ctx context.Context) error {
	accounts, err := resQueryAccounts(ctx, "")
	if err != nil {
		return err
	}
	observes, err := resAllObservesAsMap(ctx)
	if err != nil {
		return err
	}
	txs, err := resQueryTransactions(ctx)
	if err != nil {
		return err
	}
	for _, acc := range accounts {
		computed := resComputedBalance(acc.ID, txs, observes[acc.ID])
		if math.Abs(computed-acc.Balance) > 1e-9 {
			if err := resUpdateAccountBalanceCache(ctx, acc.ID, computed); err != nil {
				return err
			}
		}
	}
	return nil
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

// resAssetQuery 物品资产列表查询条件（关键词 / 类目 / 状况 / 账户 / 是否含归档 / 排序）。
type resAssetQuery struct {
	Keyword         string
	Condition       string
	Category        string
	AccountID       *int
	IncludeArchived bool
	SortBy          string // 已由 handler 校验为白名单列名
	Desc            bool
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
