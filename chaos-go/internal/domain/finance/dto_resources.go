package finance

// ReconcileRow 账户余额核对输出行。
type ReconcileRow struct {
	ID               int     `json:"ID"`
	Name             string  `json:"Name"`
	Bank             string  `json:"Bank"`
	Type             string  `json:"Type"`
	Last4            string  `json:"Last4"`
	TxCount          int     `json:"TxCount"`
	IneffectiveCount int     `json:"IneffectiveCount"`
	TotalExpense     float64 `json:"TotalExpense"`
	TotalIncome      float64 `json:"TotalIncome"`
	TransferIn       float64 `json:"TransferIn"`
	TransferOut      float64 `json:"TransferOut"`
	BaseNetChange    float64 `json:"BaseNetChange"`
	LqtYield         float64 `json:"LqtYield"`
	NetChange        float64 `json:"NetChange"`
	FirstTxDate      string  `json:"FirstTxDate"`
	LastTxDate       string  `json:"LastTxDate"`
	CurrentBalance   float64 `json:"CurrentBalance"`
	StoredBalance    float64 `json:"StoredBalance"`
	EstimatedInitial float64 `json:"EstimatedInitial"`
}

// InstallmentOut 分期输出（含派生字段）。
type InstallmentOut struct {
	Installment
	RemainingPeriods int     `json:"RemainingPeriods"`
	RemainingAmount  float64 `json:"RemainingAmount"`
	NextDueDate      string  `json:"NextDueDate"`
}

// DepositOut 存款/理财输出（含派生字段）。
type DepositOut struct {
	Deposit
	EstimatedInterest float64 `json:"EstimatedInterest"`
	EstimatedTotal    float64 `json:"EstimatedTotal"`
	DaysHeld          int     `json:"DaysHeld"`
}

// DebtOut 债务输出（含剩余金额）。
type DebtOut struct {
	Debt
	Remaining float64 `json:"Remaining"`
}

// AssetOut 物品资产输出（含派生字段）。
type AssetOut struct {
	Asset
	Depreciation    float64 `json:"Depreciation"`
	DepreciationPct float64 `json:"DepreciationPct"`
	DaysHeld        int     `json:"DaysHeld"`
	YearsHeld       float64 `json:"YearsHeld"`
}

// AssetCategoryStat 物品资产按类目汇总。
type AssetCategoryStat struct {
	Count        int     `json:"Count"`
	Purchase     float64 `json:"Purchase"`
	Current      float64 `json:"Current"`
	Depreciation float64 `json:"Depreciation"`
}

// AssetConditionStat 物品资产按状况汇总。
type AssetConditionStat struct {
	Count    int     `json:"Count"`
	Purchase float64 `json:"Purchase"`
	Current  float64 `json:"Current"`
}

// AssetSummary 物品资产汇总。
type AssetSummary struct {
	TotalCount        int                           `json:"TotalCount"`
	TotalPurchase     float64                       `json:"TotalPurchase"`
	TotalCurrent      float64                       `json:"TotalCurrent"`
	TotalDepreciation float64                       `json:"TotalDepreciation"`
	ByCategory        map[string]AssetCategoryStat  `json:"ByCategory"`
	ByCondition       map[string]AssetConditionStat `json:"ByCondition"`
}

type resAccountBalanceReq struct {
	ID       int     `json:"id"`
	Balance  float64 `json:"balance"`
	LqtYield float64 `json:"lqtYield"`
}

type resInstallmentPayReq struct {
	ID int `json:"id"`
}
