package finance

import (
	"context"
	"math"
	"sort"
	"time"
)

// GetDashboardOverview 构建看板月度综合视图；year / month 为 0 时默认今天所在年月。
func GetDashboardOverview(ctx context.Context, year, month int) (*DashboardData, error) {
	today := dateOnly(time.Now())
	if year == 0 {
		year = today.Year()
	}
	if month == 0 {
		month = int(today.Month())
	}
	if year < 1 || month < 1 || month > 12 {
		return nil, ErrInvalidParam
	}
	loc := today.Location()

	// 上月
	prevYear, prevMonth := dashPrevMonth(year, month)
	prevStart := time.Date(prevYear, time.Month(prevMonth), 1, 0, 0, 0, 0, loc)
	prevEndExclusive := prevStart.AddDate(0, 1, 0)

	// 下月
	nextYear, nextMonth := dashNextMonth(year, month)
	nextStart := time.Date(nextYear, time.Month(nextMonth), 1, 0, 0, 0, 0, loc)
	nextEnd := nextStart.AddDate(0, 1, -1)
	daysInNextMonth := nextEnd.Day()

	accounts, err := listDashAccounts(ctx)
	if err != nil {
		return nil, err
	}
	deposits, err := listDashDeposits(ctx)
	if err != nil {
		return nil, err
	}
	debts, err := listDashDebts(ctx)
	if err != nil {
		return nil, err
	}
	installments, err := listDashActiveInstallments(ctx)
	if err != nil {
		return nil, err
	}
	assets, err := listDashAssets(ctx)
	if err != nil {
		return nil, err
	}
	expenseAggs, err := dashListExpenseByCategory(ctx, prevStart, prevEndExclusive)
	if err != nil {
		return nil, err
	}
	dailyAggs, err := dashListDailyExpense(ctx, prevStart, prevEndExclusive)
	if err != nil {
		return nil, err
	}
	incomeAggs, err := dashListIncomeBySource(ctx, prevStart, prevEndExclusive)
	if err != nil {
		return nil, err
	}

	// 1. 账户 & 信用卡账单
	// 资产侧合计借记卡 + 储蓄(savings) + 理财(investment) 三类账户余额；
	// 信用卡(credit) 欠款取绝对值计入负债侧。
	cards := make([]DashboardCard, 0, len(accounts))
	bills := make([]DashboardBill, 0)
	var totalAccountAssets, totalCreditDebt float64
	for _, a := range accounts {
		cards = append(cards, DashboardCard{
			ID:          a.ID,
			Name:        a.Name,
			Bank:        a.Bank,
			Type:        a.Type,
			Last4:       a.Last4,
			Balance:     a.Balance,
			CreditLimit: a.CreditLimit,
			BillingDay:  a.BillingDay,
			DueDay:      a.DueDay,
		})
		switch a.Type {
		case AccountTypeDebit, AccountTypeSavings, AccountTypeInvestment:
			totalAccountAssets += a.Balance
		case AccountTypeCredit:
			totalCreditDebt += math.Abs(a.Balance)
		}
		if a.Type == AccountTypeCredit && a.Balance != 0 {
			dueDay := a.DueDay
			if dueDay > daysInNextMonth {
				dueDay = daysInNextMonth
			}
			if dueDay < 1 {
				dueDay = 1
			}
			dueDate := time.Date(nextYear, time.Month(nextMonth), dueDay, 0, 0, 0, 0, loc)
			bills = append(bills, DashboardBill{
				Type:    "信用卡还款",
				Account: a.Name,
				Bank:    a.Bank,
				Amount:  round2(math.Abs(a.Balance)),
				DueDate: dueDate.Format("2006-01-02"),
			})
		}
	}

	// 2. 存款 / 理财
	depositsOut := make([]DashboardDeposit, 0, len(deposits))
	var totalDepositPrincipal, totalDepositInterest float64
	for _, d := range deposits {
		endDate := today
		if d.EndDate != nil {
			endDate = dateOnly(*d.EndDate)
		}
		daysHeld := dashDaysBetween(dateOnly(d.StartDate), endDate)
		if daysHeld < 0 {
			daysHeld = 0
		}
		var interest, total float64
		if d.IsFloating {
			interest = round2(d.CurrentValue - d.Principal)
			total = d.CurrentValue
		} else {
			interest = round2(d.Principal * d.AnnualRate / 100 * float64(daysHeld) / 365)
			total = round2(d.Principal + interest)
		}
		depositsOut = append(depositsOut, DashboardDeposit{
			ID:                d.ID,
			Name:              d.Name,
			Type:              d.Type,
			Principal:         d.Principal,
			AnnualRate:        d.AnnualRate,
			StartDate:         d.StartDate.Format("2006-01-02"),
			EndDate:           formatDateStr(d.EndDate),
			EstimatedInterest: interest,
			EstimatedTotal:    total,
			IsFloating:        d.IsFloating,
			CurrentValue:      d.CurrentValue,
		})
		totalDepositPrincipal += d.Principal
		totalDepositInterest += interest
	}

	// 3. 债务
	debtsOut := make([]DashboardDebt, 0, len(debts))
	var totalDebtRemaining float64
	for _, d := range debts {
		remaining := round2(d.TotalAmount - d.PaidAmount)
		debtsOut = append(debtsOut, DashboardDebt{
			ID:          d.ID,
			Creditor:    d.Creditor,
			Description: d.Description,
			TotalAmount: d.TotalAmount,
			PaidAmount:  d.PaidAmount,
			Remaining:   remaining,
			DueDate:     formatDateStr(d.DueDate),
		})
		totalDebtRemaining += remaining
	}

	// 4. 上月支出（按分类，毛支出口径）：SQL 已过滤为支出方向且排除已关联内部划转，金额为正
	expenseByCategory := make([]DashboardCategoryAmount, 0, len(expenseAggs))
	var lastMonthExpenseTotal float64
	for _, row := range expenseAggs {
		if row.TotalAmount == 0 {
			continue
		}
		category := "未分类"
		if row.CategoryName != nil && *row.CategoryName != "" {
			category = *row.CategoryName
		}
		expenseByCategory = append(expenseByCategory, DashboardCategoryAmount{
			Category: category,
			Amount:   round2(row.TotalAmount),
			Count:    int(row.TxCount),
		})
		lastMonthExpenseTotal += row.TotalAmount
	}
	sort.SliceStable(expenseByCategory, func(i, j int) bool {
		if expenseByCategory[i].Amount != expenseByCategory[j].Amount {
			return expenseByCategory[i].Amount > expenseByCategory[j].Amount
		}
		return expenseByCategory[i].Category < expenseByCategory[j].Category
	})

	// 5. 上月每日支出（毛支出口径，正数）
	dailyExpense := make([]DashboardDailyAmount, 0, len(dailyAggs))
	for _, row := range dailyAggs {
		dailyExpense = append(dailyExpense, DashboardDailyAmount{
			Date:   row.TxDate.Format("2006-01-02"),
			Amount: round2(row.TotalAmount),
		})
	}

	// 6. 上月收入（按来源）
	incomeBySource := make([]DashboardIncomeSourceAmount, 0, len(incomeAggs))
	var lastMonthIncomeTotal float64
	for _, row := range incomeAggs {
		amount := round2(row.TotalAmount)
		incomeBySource = append(incomeBySource, DashboardIncomeSourceAmount{
			Source: row.Source,
			Amount: amount,
		})
		lastMonthIncomeTotal += amount
	}

	// 7. 分期 & 下月到期账单
	activeInstallments := make([]DashboardInstallment, 0, len(installments))
	for _, inst := range installments {
		remainingPeriods := inst.TotalPeriods - inst.PaidPeriods
		if remainingPeriods < 0 {
			remainingPeriods = 0
		}
		nextDue := dashInstallmentNextDue(inst, today)
		activeInstallments = append(activeInstallments, DashboardInstallment{
			ID:               inst.ID,
			Title:            inst.Title,
			AccountID:        inst.AccountID,
			PaidPeriods:      inst.PaidPeriods,
			TotalPeriods:     inst.TotalPeriods,
			PeriodAmount:     inst.PeriodAmount,
			RemainingPeriods: remainingPeriods,
			RemainingAmount:  round2(inst.PeriodAmount * float64(remainingPeriods)),
			NextDueDate:      formatDateStr(nextDue),
		})
		if nextDue != nil && !nextDue.Before(nextStart) && !nextDue.After(nextEnd) {
			bills = append(bills, DashboardBill{
				Type:    "信用卡分期",
				Title:   inst.Title,
				Amount:  inst.PeriodAmount,
				DueDate: nextDue.Format("2006-01-02"),
			})
		}
	}

	// 8. 物品资产
	assetsOut := make([]DashboardAsset, 0, len(assets))
	var totalAssetPurchase, totalAssetCurrent float64
	for _, a := range assets {
		depreciation := round2(a.PurchasePrice - a.CurrentValue)
		depreciationPct := 0.0
		if a.PurchasePrice > 0 {
			depreciationPct = dashRound1(depreciation / a.PurchasePrice * 100)
		}
		daysHeld := dashDaysBetween(dateOnly(a.PurchaseDate), today)
		if daysHeld < 0 {
			daysHeld = 0
		}
		assetsOut = append(assetsOut, DashboardAsset{
			ID:              a.ID,
			Name:            a.Name,
			Category:        a.Category,
			PurchaseDate:    a.PurchaseDate.Format("2006-01-02"),
			PurchasePrice:   a.PurchasePrice,
			CurrentValue:    a.CurrentValue,
			Depreciation:    depreciation,
			DepreciationPct: depreciationPct,
			YearsHeld:       round2(float64(daysHeld) / 365.25),
			Condition:       a.Condition,
			Location:        a.Location,
		})
		totalAssetPurchase += a.PurchasePrice
		totalAssetCurrent += a.CurrentValue
	}

	// 9. 汇总
	totalAssets := round2(totalAccountAssets + totalDepositPrincipal + totalDepositInterest)
	totalLiabilities := round2(totalCreditDebt + totalDebtRemaining)
	netWorth := round2(totalAssets - totalLiabilities)

	return &DashboardData{
		Period: DashboardPeriod{Year: prevYear, Month: prevMonth},
		Summary: DashboardSummary{
			TotalAssets:           totalAssets,
			TotalLiabilities:      totalLiabilities,
			NetWorth:              netWorth,
			LastMonthIncome:       round2(lastMonthIncomeTotal),
			LastMonthExpense:      round2(math.Abs(lastMonthExpenseTotal)),
			TotalDepositPrincipal: round2(totalDepositPrincipal),
			TotalDepositInterest:  round2(totalDepositInterest),
			TotalCreditDebt:       round2(totalCreditDebt),
			TotalDebtRemaining:    round2(totalDebtRemaining),
		},
		Cards:                      cards,
		Deposits:                   depositsOut,
		Debts:                      debtsOut,
		ActiveInstallments:         activeInstallments,
		NextMonthBills:             bills,
		LastMonthExpenseByCategory: expenseByCategory,
		LastMonthDailyExpense:      dailyExpense,
		LastMonthIncomeBySource:    incomeBySource,
		Assets:                     assetsOut,
		AssetsSummary: DashboardAssetsSummary{
			TotalCount:        len(assetsOut),
			TotalPurchase:     round2(totalAssetPurchase),
			TotalCurrent:      round2(totalAssetCurrent),
			TotalDepreciation: round2(totalAssetPurchase - totalAssetCurrent),
		},
	}, nil
}

func dashPrevMonth(year, month int) (int, int) {
	if month == 1 {
		return year - 1, 12
	}
	return year, month - 1
}

func dashNextMonth(year, month int) (int, int) {
	if month == 12 {
		return year + 1, 1
	}
	return year, month + 1
}

// dashInstallmentNextDue 计算分期下一期还款日；已满期数返回 nil，过期未还则取今天。
func dashInstallmentNextDue(inst Installment, today time.Time) *time.Time {
	if inst.PaidPeriods >= inst.TotalPeriods {
		return nil
	}
	paid := inst.PaidPeriods
	if paid < 0 {
		paid = 0
	}
	sy := inst.StartDate.Year()
	sm := int(inst.StartDate.Month())
	year := sy + (sm-1+paid)/12
	month := (sm-1+paid)%12 + 1
	day := inst.StartDate.Day()
	if day > 28 {
		day = 28
	}
	if day < 1 {
		day = 1
	}
	due := time.Date(year, time.Month(month), day, 0, 0, 0, 0, today.Location())
	if due.Before(today) {
		due = today
	}
	return &due
}

// dashDaysBetween 计算两个日期（按自然日）之间相差的天数，忽略时分秒与夏令时。
func dashDaysBetween(from, to time.Time) int {
	f := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	t := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	return int(t.Sub(f) / (24 * time.Hour))
}

// dashRound1 四舍五入保留一位小数。
func dashRound1(v float64) float64 {
	return math.Round(v*10) / 10
}
