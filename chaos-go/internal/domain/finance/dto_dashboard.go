package finance

// DashboardOverviewRequest 看板月度综合视图入参；year / month 均可省略，默认今天所在年月。
type DashboardOverviewRequest struct {
	Year  int `json:"year"`
	Month int `json:"month"`
}

// DashboardPeriod 统计周期（上月）。
type DashboardPeriod struct {
	Year  int `json:"Year"`
	Month int `json:"Month"`
}

// DashboardSummary 看板汇总指标。
type DashboardSummary struct {
	TotalAssets           float64 `json:"TotalAssets"`
	TotalLiabilities      float64 `json:"TotalLiabilities"`
	NetWorth              float64 `json:"NetWorth"`
	LastMonthIncome       float64 `json:"LastMonthIncome"`
	LastMonthExpense      float64 `json:"LastMonthExpense"`
	TotalDepositPrincipal float64 `json:"TotalDepositPrincipal"`
	TotalDepositInterest  float64 `json:"TotalDepositInterest"`
	TotalCreditDebt       float64 `json:"TotalCreditDebt"`
	TotalDebtRemaining    float64 `json:"TotalDebtRemaining"`
}

// DashboardCard 未归档账户卡片。
type DashboardCard struct {
	ID          int     `json:"ID"`
	Name        string  `json:"Name"`
	Bank        string  `json:"Bank"`
	Type        string  `json:"Type"`
	Last4       string  `json:"Last4"`
	Balance     float64 `json:"Balance"`
	CreditLimit float64 `json:"CreditLimit"`
	BillingDay  int     `json:"BillingDay"`
	DueDay      int     `json:"DueDay"`
}

// DashboardDeposit 存款 / 理财。
type DashboardDeposit struct {
	ID                int     `json:"ID"`
	Name              string  `json:"Name"`
	Type              string  `json:"Type"`
	Principal         float64 `json:"Principal"`
	AnnualRate        float64 `json:"AnnualRate"`
	StartDate         string  `json:"StartDate"`
	EndDate           string  `json:"EndDate"`
	EstimatedInterest float64 `json:"EstimatedInterest"`
	EstimatedTotal    float64 `json:"EstimatedTotal"`
	IsFloating        bool    `json:"IsFloating"`
	CurrentValue      float64 `json:"CurrentValue"`
}

// DashboardDebt 未结清债务。
type DashboardDebt struct {
	ID          int     `json:"ID"`
	Creditor    string  `json:"Creditor"`
	Description string  `json:"Description"`
	TotalAmount float64 `json:"TotalAmount"`
	PaidAmount  float64 `json:"PaidAmount"`
	Remaining   float64 `json:"Remaining"`
	DueDate     string  `json:"DueDate"`
}

// DashboardInstallment 进行中的信用卡分期。
type DashboardInstallment struct {
	ID               int     `json:"ID"`
	Title            string  `json:"Title"`
	AccountID        int     `json:"AccountID"`
	PaidPeriods      int     `json:"PaidPeriods"`
	TotalPeriods     int     `json:"TotalPeriods"`
	PeriodAmount     float64 `json:"PeriodAmount"`
	RemainingPeriods int     `json:"RemainingPeriods"`
	RemainingAmount  float64 `json:"RemainingAmount"`
	NextDueDate      string  `json:"NextDueDate"`
}

// DashboardBill 下月到期账单（信用卡还款 / 信用卡分期）。
type DashboardBill struct {
	Type    string  `json:"Type"`
	Account string  `json:"Account"`
	Bank    string  `json:"Bank"`
	Title   string  `json:"Title"`
	Amount  float64 `json:"Amount"`
	DueDate string  `json:"DueDate"`
}

// DashboardCategoryAmount 上月按分类汇总的支出。
type DashboardCategoryAmount struct {
	Category string  `json:"Category"`
	Amount   float64 `json:"Amount"`
	Count    int     `json:"Count"`
}

// DashboardDailyAmount 上月每日支出。
type DashboardDailyAmount struct {
	Date   string  `json:"Date"`
	Amount float64 `json:"Amount"`
}

// DashboardIncomeSourceAmount 上月按来源汇总的收入。
type DashboardIncomeSourceAmount struct {
	Source string  `json:"Source"`
	Amount float64 `json:"Amount"`
}

// DashboardAsset 未归档物品资产。
type DashboardAsset struct {
	ID              int     `json:"ID"`
	Name            string  `json:"Name"`
	Category        string  `json:"Category"`
	PurchaseDate    string  `json:"PurchaseDate"`
	PurchasePrice   float64 `json:"PurchasePrice"`
	CurrentValue    float64 `json:"CurrentValue"`
	Depreciation    float64 `json:"Depreciation"`
	DepreciationPct float64 `json:"DepreciationPct"`
	YearsHeld       float64 `json:"YearsHeld"`
	Condition       string  `json:"Condition"`
	Location        string  `json:"Location"`
}

// DashboardAssetsSummary 物品资产汇总。
type DashboardAssetsSummary struct {
	TotalCount        int     `json:"TotalCount"`
	TotalPurchase     float64 `json:"TotalPurchase"`
	TotalCurrent      float64 `json:"TotalCurrent"`
	TotalDepreciation float64 `json:"TotalDepreciation"`
}

// DashboardData 看板月度综合视图响应。
type DashboardData struct {
	Period                     DashboardPeriod               `json:"Period"`
	Summary                    DashboardSummary              `json:"Summary"`
	Cards                      []DashboardCard               `json:"Cards"`
	Deposits                   []DashboardDeposit            `json:"Deposits"`
	Debts                      []DashboardDebt               `json:"Debts"`
	ActiveInstallments         []DashboardInstallment        `json:"ActiveInstallments"`
	NextMonthBills             []DashboardBill               `json:"NextMonthBills"`
	LastMonthExpenseByCategory []DashboardCategoryAmount     `json:"LastMonthExpenseByCategory"`
	LastMonthDailyExpense      []DashboardDailyAmount        `json:"LastMonthDailyExpense"`
	LastMonthIncomeBySource    []DashboardIncomeSourceAmount `json:"LastMonthIncomeBySource"`
	Assets                     []DashboardAsset              `json:"Assets"`
	AssetsSummary              DashboardAssetsSummary        `json:"AssetsSummary"`
}
