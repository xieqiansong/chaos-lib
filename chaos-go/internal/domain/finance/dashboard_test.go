package finance

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"

	"gorm.io/gorm"
)

type dashResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func dashPost(t *testing.T, h http.Handler, data any) dashResp {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data, "meta": map[string]any{}})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/finance-dashboard/overview", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out dashResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v body=%s", err, rec.Body.String())
	}
	return out
}

func dashHandlerRouter() http.Handler {
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	registerDashboardRoutes(g)
	return r
}

func dashNewDB(t *testing.T) *gorm.DB {
	t.Helper()
	return testutil.NewTestDB(t, &Account{}, &Installment{}, &Category{}, &Transaction{}, &Debt{}, &Income{}, &Deposit{}, &Asset{}, &BalanceObserve{}, &TransactionLink{})
}

func dashDate(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

func dashPtrDate(y int, m time.Month, d int) *time.Time {
	v := dashDate(y, m, d)
	return &v
}

func dashMustCreate(t *testing.T, gdb *gorm.DB, v any) {
	t.Helper()
	if err := gdb.Create(v).Error; err != nil {
		t.Fatalf("create %T: %v", v, err)
	}
}

func dashMustDelete(t *testing.T, gdb *gorm.DB, v any) {
	t.Helper()
	if err := gdb.Delete(v).Error; err != nil {
		t.Fatalf("delete %T: %v", v, err)
	}
}

func dashCheckFloat(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func dashCheckInt(t *testing.T, name string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %d, want %d", name, got, want)
	}
}

func dashCheckStr(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want %q", name, got, want)
	}
}

// dashSeedCrossYear 构造跨年场景数据：请求 2026-01 时上月为 2025-12、下月为 2026-02。
func dashSeedCrossYear(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	today := dateOnly(time.Now())

	accounts := []Account{
		{Name: "招商储蓄卡", Bank: "招商银行", Type: AccountTypeDebit, Last4: "1234", Balance: 5000, BillingDay: 1, DueDay: 10},
		{Name: "工行储蓄卡", Bank: "工商银行", Type: AccountTypeDebit, Last4: "5678", Balance: 2000.5, BillingDay: 1, DueDay: 10},
		{Name: "招行信用卡", Bank: "招商银行", Type: AccountTypeCredit, Last4: "8888", Balance: -3000.25, CreditLimit: 50000, BillingDay: 5, DueDay: 15},
		{Name: "零账单卡", Bank: "建设银行", Type: AccountTypeCredit, Last4: "1111", Balance: 0, CreditLimit: 10000, BillingDay: 1, DueDay: 20},
		{Name: "大额信用卡", Bank: "交通银行", Type: AccountTypeCredit, Last4: "2222", Balance: -100, CreditLimit: 20000, BillingDay: 25, DueDay: 31},
		{Name: "已归档卡", Bank: "中国银行", Type: AccountTypeCredit, Last4: "9999", Balance: -999, Archived: true},
		{Name: "定期账户", Bank: "招商银行", Type: AccountTypeSavings, Balance: 8888},
		{Name: "基金账户", Bank: "华夏基金", Type: AccountTypeInvestment, Balance: 666.66},
		// imported 通道：导入自动识别的原账号，余额为零基线小计——不进看板 Cards，也不进资产/负债合计
		{Name: "微信导入储蓄卡", Bank: "招商银行", Kind: AccountKindImported, Source: SourceWechat, Type: AccountTypeDebit, Balance: 1234.56},
	}
	for i := range accounts {
		dashMustCreate(t, gdb, &accounts[i])
	}

	deposits := []Deposit{
		{Name: "一年定期", Type: DepositTypeFixed, Principal: 10000, AnnualRate: 3.65, StartDate: dashDate(2025, 12, 1), EndDate: dashPtrDate(2026, 12, 1)},
		{Name: "浮动理财", Type: DepositTypeWealth, Principal: 30000, AnnualRate: 2.5, StartDate: dashDate(2025, 11, 1), IsFloating: true, CurrentValue: 32000.5},
		{Name: "短期定期", Type: DepositTypeFixed, Principal: 10000, AnnualRate: 3.65, StartDate: dashDate(2025, 12, 1), EndDate: dashPtrDate(2025, 12, 11)},
		{Name: "已删存款", Type: DepositTypeFixed, Principal: 7777, AnnualRate: 3, StartDate: dashDate(2025, 1, 1)},
	}
	for i := range deposits {
		dashMustCreate(t, gdb, &deposits[i])
	}
	dashMustDelete(t, gdb, &deposits[3])

	debts := []Debt{
		{Creditor: "张三", Description: "借款", TotalAmount: 5000, PaidAmount: 1200.55, DueDate: dashPtrDate(2026, 3, 1)},
		{Creditor: "李四", Description: "周转", TotalAmount: 1000},
		{Creditor: "已结清", TotalAmount: 9999, PaidAmount: 9999, Settled: true},
	}
	for i := range debts {
		dashMustCreate(t, gdb, &debts[i])
	}

	catFood := Category{Name: "餐饮美食", Kind: CategoryKindExpense}
	catTraffic := Category{Name: "交通出行", Kind: CategoryKindExpense}
	catZero := Category{Name: "零金额分类", Kind: CategoryKindExpense}
	catDeleted := Category{Name: "已删分类", Kind: CategoryKindExpense}
	for _, cat := range []*Category{&catFood, &catTraffic, &catZero, &catDeleted} {
		dashMustCreate(t, gdb, cat)
	}
	dashMustDelete(t, gdb, &catDeleted)

	txs := []Transaction{
		{TxDate: dashDate(2025, 12, 1), CategoryID: &catTraffic.ID, Amount: -10, IsEffective: true},
		{TxDate: dashDate(2025, 12, 5), CategoryID: &catFood.ID, Amount: -100, IsEffective: true},
		{TxDate: dashDate(2025, 12, 5), CategoryID: &catFood.ID, Amount: -50, IsEffective: true},
		{TxDate: dashDate(2025, 12, 10), CategoryID: &catTraffic.ID, Amount: -30, IsEffective: true},
		{TxDate: dashDate(2025, 12, 15), Amount: -20.5, IsEffective: true},
		{TxDate: dashDate(2025, 12, 18), CategoryID: &catDeleted.ID, Amount: -12.5, IsEffective: true},
		{TxDate: dashDate(2025, 12, 22), CategoryID: &catZero.ID, Amount: 0, IsEffective: true},
		{TxDate: dashDate(2025, 12, 31), CategoryID: &catTraffic.ID, Amount: -5, IsEffective: true},
		{TxDate: dashDate(2025, 12, 11), CategoryID: &catFood.ID, Amount: -200, IsEffective: false},
		{TxDate: dashDate(2025, 12, 9), CategoryID: &catFood.ID, Amount: -77, IsEffective: true},
		{TxDate: dashDate(2025, 11, 30), CategoryID: &catFood.ID, Amount: -888, IsEffective: true},
		{TxDate: dashDate(2026, 1, 1), CategoryID: &catFood.ID, Amount: -999, IsEffective: true},
	}
	for i := range txs {
		dashMustCreate(t, gdb, &txs[i])
	}
	dashMustDelete(t, gdb, &txs[9])

	// 毛支出口径对照行：中性划转 / 收入方向 / 已关联内部划转（银行 −60 × 钱包 +60）都不应计入月支出
	linkedBank := Transaction{TxDate: dashDate(2025, 12, 20), Source: "工商银行", Counterpart: "微信零钱", Description: "零钱充值", Amount: -60, Direction: DirectionExpense, IsEffective: true}
	linkedWallet := Transaction{TxDate: dashDate(2025, 12, 20), Source: SourceWechat, RawCategory: "零钱充值", Counterpart: "本人", Amount: 60, Direction: DirectionNeutral, IsEffective: true}
	dashMustCreate(t, gdb, &linkedBank)
	dashMustCreate(t, gdb, &linkedWallet)
	dashMustCreate(t, gdb, &TransactionLink{TxIDLow: linkedBank.ID, TxIDHigh: linkedWallet.ID, Kind: LinkKindInternalTransfer, Status: LinkStatusManual})
	dashMustCreate(t, gdb, &Transaction{TxDate: dashDate(2025, 12, 24), Source: SourceWechat, RawCategory: "转入零钱通-来自零钱", Amount: 77, Direction: DirectionNeutral, IsEffective: true})
	dashMustCreate(t, gdb, &Transaction{TxDate: dashDate(2025, 12, 25), Source: SourceWechat, RawCategory: "微信红包", Amount: 88, Direction: DirectionIncome, IsEffective: true})

	incomes := []Income{
		{IncomeDate: dashDate(2025, 12, 1), Source: "工资薪酬", Amount: 8000},
		{IncomeDate: dashDate(2025, 12, 15), Source: "工资薪酬", Amount: 1000},
		{IncomeDate: dashDate(2025, 12, 20), Source: "奖金", Amount: 2000},
		{IncomeDate: dashDate(2025, 12, 21), Source: "理财收益", Amount: 50.555},
		{IncomeDate: dashDate(2025, 12, 22), Source: "理财收益", Amount: 50.555},
		{IncomeDate: dashDate(2025, 12, 10), Source: "工资薪酬", Amount: 999},
		{IncomeDate: dashDate(2025, 11, 30), Source: "奖金", Amount: 500},
		{IncomeDate: dashDate(2026, 1, 1), Source: "奖金", Amount: 500},
	}
	for i := range incomes {
		dashMustCreate(t, gdb, &incomes[i])
	}
	dashMustDelete(t, gdb, &incomes[5])

	buyDate := today.AddDate(-1, 0, 0)
	assets := []Asset{
		{Name: "MacBook", Category: "电子产品", PurchaseDate: buyDate, PurchasePrice: 10000, CurrentValue: 7000, Condition: AssetConditionInUse, Location: "书房"},
		{Name: "赠品", Category: "其他", PurchaseDate: today, PurchasePrice: 0, CurrentValue: 100, Condition: AssetConditionIdle, Location: "储物间"},
		{Name: "已归档物品", Category: "奢侈品", PurchaseDate: today.AddDate(-2, 0, 0), PurchasePrice: 50000, CurrentValue: 30000, Condition: AssetConditionStored, Archived: true},
	}
	for i := range assets {
		dashMustCreate(t, gdb, &assets[i])
	}

	instPaid := Installment{
		AccountID: accounts[2].ID, Title: "已满期分期", TotalAmount: 1200,
		TotalPeriods: 3, PaidPeriods: 3, PeriodAmount: 400,
		StartDate: dashDate(2025, 9, 10), Status: InstallmentStatusActive,
	}
	dashMustCreate(t, gdb, &instPaid)
	instDone := Installment{
		AccountID: accounts[2].ID, Title: "已结清分期", TotalAmount: 900,
		TotalPeriods: 3, PaidPeriods: 1, PeriodAmount: 300,
		StartDate: dashDate(2025, 9, 10), Status: InstallmentStatusDone,
	}
	dashMustCreate(t, gdb, &instDone)
}

func TestDashOverviewCrossYear(t *testing.T) {
	gdb := dashNewDB(t)
	dashSeedCrossYear(t, gdb)

	data, err := GetDashboardOverview(context.Background(), 2026, 1)
	if err != nil {
		t.Fatalf("GetDashboardOverview: %v", err)
	}

	// 周期：上月 = 2025-12
	dashCheckInt(t, "Period.Year", data.Period.Year, 2025)
	dashCheckInt(t, "Period.Month", data.Period.Month, 12)

	// 汇总（资产侧含借记卡 7000.5 + 定期 8888 + 基金 666.66；imported 1234.56 不计入）
	dashCheckFloat(t, "Summary.TotalDepositPrincipal", data.Summary.TotalDepositPrincipal, 50000)
	dashCheckFloat(t, "Summary.TotalDepositInterest", data.Summary.TotalDepositInterest, 2375.5)
	dashCheckFloat(t, "Summary.TotalCreditDebt", data.Summary.TotalCreditDebt, 3100.25)
	dashCheckFloat(t, "Summary.TotalDebtRemaining", data.Summary.TotalDebtRemaining, 4799.45)
	dashCheckFloat(t, "Summary.TotalAssets", data.Summary.TotalAssets, 68930.66)
	dashCheckFloat(t, "Summary.TotalLiabilities", data.Summary.TotalLiabilities, 7899.7)
	dashCheckFloat(t, "Summary.NetWorth", data.Summary.NetWorth, 61030.96)
	// 上月支出（毛支出 228：中性 +77 / 收入 +88 / 已关联银行腿 −60 均不计入）
	dashCheckFloat(t, "Summary.LastMonthIncome", data.Summary.LastMonthIncome, 11101.11)
	dashCheckFloat(t, "Summary.LastMonthExpense", data.Summary.LastMonthExpense, 228)

	// 账户：归档账户与 imported 通道被排除（仅 real）
	dashCheckInt(t, "len(Cards)", len(data.Cards), 7)
	for _, card := range data.Cards {
		if card.Name == "已归档卡" {
			t.Errorf("归档账户不应出现在 Cards 中")
		}
		if card.Name == "微信导入储蓄卡" {
			t.Errorf("imported 账户不应出现在 Cards 中")
		}
	}

	// 存款：已删记录被排除，派生公式正确
	dashCheckInt(t, "len(Deposits)", len(data.Deposits), 3)
	depByName := map[string]DashboardDeposit{}
	for _, d := range data.Deposits {
		depByName[d.Name] = d
	}
	yearFixed := depByName["一年定期"]
	dashCheckStr(t, "一年定期.StartDate", yearFixed.StartDate, "2025-12-01")
	dashCheckStr(t, "一年定期.EndDate", yearFixed.EndDate, "2026-12-01")
	dashCheckFloat(t, "一年定期.EstimatedInterest", yearFixed.EstimatedInterest, 365)
	dashCheckFloat(t, "一年定期.EstimatedTotal", yearFixed.EstimatedTotal, 10365)

	floating := depByName["浮动理财"]
	dashCheckStr(t, "浮动理财.EndDate", floating.EndDate, "")
	dashCheckFloat(t, "浮动理财.EstimatedInterest", floating.EstimatedInterest, 2000.5)
	dashCheckFloat(t, "浮动理财.EstimatedTotal", floating.EstimatedTotal, 32000.5)
	if !floating.IsFloating {
		t.Errorf("浮动理财 IsFloating 应为 true")
	}

	shortFixed := depByName["短期定期"]
	dashCheckFloat(t, "短期定期.EstimatedInterest", shortFixed.EstimatedInterest, 10)
	dashCheckFloat(t, "短期定期.EstimatedTotal", shortFixed.EstimatedTotal, 10010)

	// 债务：已结清被排除
	dashCheckInt(t, "len(Debts)", len(data.Debts), 2)
	for _, d := range data.Debts {
		if d.Creditor == "已结清" {
			t.Errorf("已结清债务不应出现在 Debts 中")
		}
		if d.Creditor == "张三" {
			dashCheckFloat(t, "张三.Remaining", d.Remaining, 3799.45)
			dashCheckStr(t, "张三.DueDate", d.DueDate, "2026-03-01")
		}
		if d.Creditor == "李四" {
			dashCheckFloat(t, "李四.Remaining", d.Remaining, 1000)
			dashCheckStr(t, "李四.DueDate", d.DueDate, "")
		}
	}

	// 上月支出按分类（毛支出口径：金额为正、降序；中性 / 收入 / 已关联内部划转行均不计入）
	exp := data.LastMonthExpenseByCategory
	dashCheckInt(t, "len(LastMonthExpenseByCategory)", len(exp), 3)
	if len(exp) == 3 {
		dashCheckStr(t, "exp[0].Category", exp[0].Category, "餐饮美食")
		dashCheckFloat(t, "exp[0].Amount", exp[0].Amount, 150)
		dashCheckInt(t, "exp[0].Count", exp[0].Count, 2)
		dashCheckStr(t, "exp[1].Category", exp[1].Category, "交通出行")
		dashCheckFloat(t, "exp[1].Amount", exp[1].Amount, 45)
		dashCheckInt(t, "exp[1].Count", exp[1].Count, 3)
		dashCheckStr(t, "exp[2].Category", exp[2].Category, "未分类")
		dashCheckFloat(t, "exp[2].Amount", exp[2].Amount, 33)
		dashCheckInt(t, "exp[2].Count", exp[2].Count, 2)
	}

	// 上月每日支出（毛支出口径、正数；按日期升序；零金额 / 中性 / 收入 / 已关联行均不出现）
	daily := data.LastMonthDailyExpense
	wantDaily := []DashboardDailyAmount{
		{Date: "2025-12-01", Amount: 10},
		{Date: "2025-12-05", Amount: 150},
		{Date: "2025-12-10", Amount: 30},
		{Date: "2025-12-15", Amount: 20.5},
		{Date: "2025-12-18", Amount: 12.5},
		{Date: "2025-12-31", Amount: 5},
	}
	dashCheckInt(t, "len(LastMonthDailyExpense)", len(daily), len(wantDaily))
	if len(daily) == len(wantDaily) {
		for i := range wantDaily {
			dashCheckStr(t, "daily.Date", daily[i].Date, wantDaily[i].Date)
			dashCheckFloat(t, "daily.Amount", daily[i].Amount, wantDaily[i].Amount)
		}
	}

	// 上月收入来源（已删、范围外排除）
	dashCheckInt(t, "len(LastMonthIncomeBySource)", len(data.LastMonthIncomeBySource), 3)
	incomeBySource := map[string]float64{}
	for _, s := range data.LastMonthIncomeBySource {
		incomeBySource[s.Source] = s.Amount
	}
	dashCheckFloat(t, "income[工资薪酬]", incomeBySource["工资薪酬"], 9000)
	dashCheckFloat(t, "income[奖金]", incomeBySource["奖金"], 2000)
	dashCheckFloat(t, "income[理财收益]", incomeBySource["理财收益"], 101.11)

	// 下月账单（2026-02）：信用卡还款，余额为 0 的卡不出账单，还款日超过当月天数取月底
	dashCheckInt(t, "len(NextMonthBills)", len(data.NextMonthBills), 2)
	billsByAccount := map[string]DashboardBill{}
	for _, b := range data.NextMonthBills {
		billsByAccount[b.Account] = b
	}
	cmb := billsByAccount["招行信用卡"]
	dashCheckStr(t, "招行信用卡.Type", cmb.Type, "信用卡还款")
	dashCheckStr(t, "招行信用卡.Bank", cmb.Bank, "招商银行")
	dashCheckFloat(t, "招行信用卡.Amount", cmb.Amount, 3000.25)
	dashCheckStr(t, "招行信用卡.DueDate", cmb.DueDate, "2026-02-15")
	big := billsByAccount["大额信用卡"]
	dashCheckFloat(t, "大额信用卡.Amount", big.Amount, 100)
	dashCheckStr(t, "大额信用卡.DueDate", big.DueDate, "2026-02-28")
	if _, ok := billsByAccount["零账单卡"]; ok {
		t.Errorf("余额为 0 的信用卡不应生成账单")
	}

	// 分期：仅 active，满期无下期日期
	dashCheckInt(t, "len(ActiveInstallments)", len(data.ActiveInstallments), 1)
	if len(data.ActiveInstallments) == 1 {
		inst := data.ActiveInstallments[0]
		dashCheckStr(t, "Installment.Title", inst.Title, "已满期分期")
		dashCheckStr(t, "Installment.NextDueDate", inst.NextDueDate, "")
		dashCheckInt(t, "Installment.RemainingPeriods", inst.RemainingPeriods, 0)
		dashCheckFloat(t, "Installment.RemainingAmount", inst.RemainingAmount, 0)
	}

	// 物品资产：归档排除，派生字段正确
	dashCheckInt(t, "len(Assets)", len(data.Assets), 2)
	assetByName := map[string]DashboardAsset{}
	for _, a := range data.Assets {
		assetByName[a.Name] = a
	}
	mb := assetByName["MacBook"]
	dashCheckStr(t, "MacBook.Category", mb.Category, "电子产品")
	dashCheckStr(t, "MacBook.Condition", mb.Condition, AssetConditionInUse)
	dashCheckFloat(t, "MacBook.Depreciation", mb.Depreciation, 3000)
	dashCheckFloat(t, "MacBook.DepreciationPct", mb.DepreciationPct, 30)
	dashCheckFloat(t, "MacBook.YearsHeld", mb.YearsHeld, 1)
	gift := assetByName["赠品"]
	dashCheckFloat(t, "赠品.Depreciation", gift.Depreciation, -100)
	dashCheckFloat(t, "赠品.DepreciationPct", gift.DepreciationPct, 0)
	dashCheckFloat(t, "赠品.YearsHeld", gift.YearsHeld, 0)

	dashCheckInt(t, "AssetsSummary.TotalCount", data.AssetsSummary.TotalCount, 2)
	dashCheckFloat(t, "AssetsSummary.TotalPurchase", data.AssetsSummary.TotalPurchase, 10000)
	dashCheckFloat(t, "AssetsSummary.TotalCurrent", data.AssetsSummary.TotalCurrent, 7100)
	dashCheckFloat(t, "AssetsSummary.TotalDepreciation", data.AssetsSummary.TotalDepreciation, 2900)
}

func TestDashOverviewInstallmentsNextMonth(t *testing.T) {
	gdb := dashNewDB(t)
	today := dateOnly(time.Now())
	y, m := today.Year(), int(today.Month())
	nextYear, nextMonth := dashNextMonth(y, m)
	nextStart := time.Date(nextYear, time.Month(nextMonth), 1, 0, 0, 0, 0, today.Location())
	nextEnd := nextStart.AddDate(0, 1, -1)

	acct := Account{Name: "主力信用卡", Bank: "招商银行", Type: AccountTypeCredit, Balance: -1000, CreditLimit: 20000, DueDay: 10}
	dashMustCreate(t, gdb, &acct)

	// 上月 10 日起分 6 期，已还 2 期 → 下期落在下月 10 日
	prevYear, prevMonth := dashPrevMonth(y, m)
	instActive := Installment{
		AccountID: acct.ID, Title: "手机分期", TotalAmount: 6000,
		TotalPeriods: 6, PaidPeriods: 2, PeriodAmount: 1000,
		StartDate: time.Date(prevYear, time.Month(prevMonth), 10, 0, 0, 0, 0, today.Location()),
		Status:    InstallmentStatusActive,
	}
	dashMustCreate(t, gdb, &instActive)

	// 过期未还 → 下期日取今天，不落在下月
	instOverdue := Installment{
		AccountID: acct.ID, Title: "过期分期", TotalAmount: 900,
		TotalPeriods: 3, PaidPeriods: 0, PeriodAmount: 300,
		StartDate: dashDate(2020, 1, 5), Status: InstallmentStatusActive,
	}
	dashMustCreate(t, gdb, &instOverdue)

	// 已满期 → 无下期日
	instFinished := Installment{
		AccountID: acct.ID, Title: "已满期分期", TotalAmount: 600,
		TotalPeriods: 3, PaidPeriods: 3, PeriodAmount: 200,
		StartDate: dashDate(2020, 1, 5), Status: InstallmentStatusActive,
	}
	dashMustCreate(t, gdb, &instFinished)

	// 非 active → 不出现
	instDone := Installment{
		AccountID: acct.ID, Title: "已结束分期", TotalAmount: 600,
		TotalPeriods: 3, PaidPeriods: 1, PeriodAmount: 200,
		StartDate: dashDate(2020, 1, 5), Status: InstallmentStatusDone,
	}
	dashMustCreate(t, gdb, &instDone)

	data, err := GetDashboardOverview(context.Background(), y, m)
	if err != nil {
		t.Fatalf("GetDashboardOverview: %v", err)
	}

	dashCheckInt(t, "len(ActiveInstallments)", len(data.ActiveInstallments), 3)
	instByTitle := map[string]DashboardInstallment{}
	for _, inst := range data.ActiveInstallments {
		instByTitle[inst.Title] = inst
	}
	active := instByTitle["手机分期"]
	wantDue := dashDate(nextYear, time.Month(nextMonth), 10)
	dashCheckStr(t, "手机分期.NextDueDate", active.NextDueDate, wantDue.Format("2006-01-02"))
	dashCheckInt(t, "手机分期.RemainingPeriods", active.RemainingPeriods, 4)
	dashCheckFloat(t, "手机分期.RemainingAmount", active.RemainingAmount, 4000)

	overdue := instByTitle["过期分期"]
	dashCheckStr(t, "过期分期.NextDueDate", overdue.NextDueDate, today.Format("2006-01-02"))
	finished := instByTitle["已满期分期"]
	dashCheckStr(t, "已满期分期.NextDueDate", finished.NextDueDate, "")
	if _, ok := instByTitle["已结束分期"]; ok {
		t.Errorf("非 active 分期不应出现在 ActiveInstallments 中")
	}
	if len(instByTitle) != 3 {
		t.Errorf("ActiveInstallments 数量不正确: %+v", data.ActiveInstallments)
	}

	// 下月账单：信用卡还款 + 分期（落在下月区间内）
	dashCheckInt(t, "len(NextMonthBills)", len(data.NextMonthBills), 2)
	var creditBill, instBill *DashboardBill
	for i := range data.NextMonthBills {
		b := &data.NextMonthBills[i]
		switch b.Type {
		case "信用卡还款":
			creditBill = b
		case "信用卡分期":
			instBill = b
		}
	}
	if creditBill == nil {
		t.Fatalf("缺少信用卡还款账单: %+v", data.NextMonthBills)
	}
	dashCheckStr(t, "creditBill.Account", creditBill.Account, "主力信用卡")
	dashCheckStr(t, "creditBill.Bank", creditBill.Bank, "招商银行")
	dashCheckFloat(t, "creditBill.Amount", creditBill.Amount, 1000)
	dashCheckStr(t, "creditBill.DueDate", creditBill.DueDate, dashDate(nextYear, time.Month(nextMonth), 10).Format("2006-01-02"))
	if instBill == nil {
		t.Fatalf("缺少信用卡分期账单: %+v", data.NextMonthBills)
	}
	dashCheckStr(t, "instBill.Account", instBill.Account, "")
	dashCheckStr(t, "instBill.Title", instBill.Title, "手机分期")
	dashCheckFloat(t, "instBill.Amount", instBill.Amount, 1000)
	dashCheckStr(t, "instBill.DueDate", instBill.DueDate, wantDue.Format("2006-01-02"))
	if wantDue.Before(nextStart) || wantDue.After(nextEnd) {
		t.Fatalf("测试构造的下期日 %v 不在下月区间", wantDue)
	}
}

func TestDashOverviewHTTP(t *testing.T) {
	gdb := dashNewDB(t)
	dashSeedCrossYear(t, gdb)
	h := dashHandlerRouter()

	resp := dashPost(t, h, map[string]any{"year": 2026, "month": 1})
	if resp.Code != 0 {
		t.Fatalf("overview 失败: %+v", resp)
	}
	var data DashboardData
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		t.Fatalf("decode data: %v", err)
	}
	dashCheckInt(t, "Period.Year", data.Period.Year, 2025)
	dashCheckInt(t, "Period.Month", data.Period.Month, 12)
	dashCheckFloat(t, "Summary.NetWorth", data.Summary.NetWorth, 61030.96)
	dashCheckInt(t, "len(Cards)", len(data.Cards), 7)
	dashCheckInt(t, "len(NextMonthBills)", len(data.NextMonthBills), 2)

	// 省略 year/month：默认今天所在年月，Period 为今天所在月的上月
	now := time.Now()
	wantPrevYear, wantPrevMonth := dashPrevMonth(now.Year(), int(now.Month()))
	resp = dashPost(t, h, map[string]any{})
	if resp.Code != 0 {
		t.Fatalf("默认参数请求失败: %+v", resp)
	}
	var def DashboardData
	if err := json.Unmarshal(resp.Data, &def); err != nil {
		t.Fatalf("decode default data: %v", err)
	}
	dashCheckInt(t, "default Period.Year", def.Period.Year, wantPrevYear)
	dashCheckInt(t, "default Period.Month", def.Period.Month, wantPrevMonth)
}

func TestDashOverviewOnlyYearOrMonth(t *testing.T) {
	dashNewDB(t)

	now := time.Now()
	// 只传 month：year 取今天所在年
	data, err := GetDashboardOverview(context.Background(), 0, 1)
	if err != nil {
		t.Fatalf("GetDashboardOverview: %v", err)
	}
	dashCheckInt(t, "only-month Period.Year", data.Period.Year, now.Year()-1)
	dashCheckInt(t, "only-month Period.Month", data.Period.Month, 12)

	// 只传 year：month 取今天所在月
	data, err = GetDashboardOverview(context.Background(), 2026, 0)
	if err != nil {
		t.Fatalf("GetDashboardOverview: %v", err)
	}
	wantYear, wantMonth := dashPrevMonth(2026, int(now.Month()))
	dashCheckInt(t, "only-year Period.Year", data.Period.Year, wantYear)
	dashCheckInt(t, "only-year Period.Month", data.Period.Month, wantMonth)
}

func TestDashOverviewInvalidMonth(t *testing.T) {
	dashNewDB(t)
	if _, err := GetDashboardOverview(context.Background(), 2026, 13); err != ErrInvalidParam {
		t.Fatalf("month=13 应返回 ErrInvalidParam，got %v", err)
	}
}

func TestDashInstallmentNextDue(t *testing.T) {
	today := dashDate(2025, 1, 1)
	inst := Installment{StartDate: dashDate(2025, 1, 31), TotalPeriods: 3, PaidPeriods: 1}
	due := dashInstallmentNextDue(inst, today)
	want := dashDate(2025, 2, 28)
	if due == nil || due.Format("2006-01-02") != want.Format("2006-01-02") {
		t.Fatalf("NextDueDate = %v, want %s", due, want.Format("2006-01-02"))
	}

	instOverdue := Installment{StartDate: dashDate(2024, 11, 10), TotalPeriods: 3, PaidPeriods: 0}
	due = dashInstallmentNextDue(instOverdue, today)
	if due == nil || due.Format("2006-01-02") != "2025-01-01" {
		t.Fatalf("过期分期 NextDueDate = %v, want 2025-01-01", due)
	}

	instFinished := Installment{StartDate: dashDate(2024, 11, 10), TotalPeriods: 3, PaidPeriods: 3}
	if due = dashInstallmentNextDue(instFinished, today); due != nil {
		t.Fatalf("满期分期应无下期日，got %v", due)
	}
}
