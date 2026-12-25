package finance

// ReconcileRow 账户余额核对输出行（观察点模型）：
// 最新观察点 + 观察点后净流 → 推算余额；LastDiff 为最近一个观察点与其前点（或零基线）的对账差异。
type ReconcileRow struct {
	ID    int    `json:"ID"`
	Name  string `json:"Name"`
	Bank  string `json:"Bank"`
	Type  string `json:"Type"`
	Last4 string `json:"Last4"`

	// 观察点概况
	ObserveCount          int     `json:"ObserveCount"`
	HasObserve            bool    `json:"HasObserve"`
	LatestObserveDate     string  `json:"LatestObserveDate"` // "" 表示尚无观察点
	LatestObserveBalance  float64 `json:"LatestObserveBalance"`
	DaysSinceObserve      int     `json:"DaysSinceObserve"`

	// 观察点之后的期间（无观察点时为全部历史，即零基线）
	SinceTxCount      int     `json:"SinceTxCount"`
	SinceIneffective  int     `json:"SinceIneffective"`
	SinceExpense      float64 `json:"SinceExpense"`
	SinceIncome       float64 `json:"SinceIncome"`
	SinceTransferIn   float64 `json:"SinceTransferIn"`
	SinceTransferOut  float64 `json:"SinceTransferOut"`
	SinceNetChange    float64 `json:"SinceNetChange"`
	SinceFirstTxDate  string  `json:"SinceFirstTxDate"`
	SinceLastTxDate   string  `json:"SinceLastTxDate"`

	// 推算余额（写入账户 Balance 缓存）
	ComputedBalance float64 `json:"ComputedBalance"`

	// 最近一个观察点的对账差异（余额 －（前点余额 + 区间净流））；无观察点时为 nil
	LastDiff *float64 `json:"LastDiff"`
}

// ObservePointOut 观察点分析行：含与前点之间的区间净流 / 收益增量 / 期望值 / 差异。
// ID 为 0 时表示隐式零基线（非真实记录，不可删改）。
type ObservePointOut struct {
	ID         int      `json:"ID"`
	ObservedAt string   `json:"ObservedAt"` // YYYY-MM-DD
	Balance    float64  `json:"Balance"`
	LqtYield   *float64 `json:"LqtYield"`
	YieldDelta float64  `json:"YieldDelta"` // 区间收益增量（后点快照 − 前点，非零钱通恒 0）
	Source     string   `json:"Source"`
	Note       string   `json:"Note"`
	TxCount    int      `json:"TxCount"` // 与前点之间（含本点当日）的生效交易数
	NetFlow    *float64 `json:"NetFlow"`
	Expected   *float64 `json:"Expected"`
	Diff       *float64 `json:"Diff"`
}

// ObserveAnalysis 单账户观察点序列分析。
type ObserveAnalysis struct {
	AccountID       int               `json:"AccountID"`
	AccountName     string            `json:"AccountName"`
	Points          []ObservePointOut `json:"Points"` // 按日期 ASC，可能含隐式零基线
	SinceNetChange  float64           `json:"SinceNetChange"`  // 最新观察点后净流
	SinceTxCount    int               `json:"SinceTxCount"`
	ComputedBalance float64           `json:"ComputedBalance"` // 最新点余额 + SinceNetChange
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

type resObserveCreateReq struct {
	AccountID  int      `json:"accountId"`
	ObservedAt string   `json:"observedAt"` // YYYY-MM-DD 或 ISO8601
	Balance    float64  `json:"balance"`
	LqtYield   *float64 `json:"lqtYield"`
	Note       string   `json:"note"`
}

type resObserveAnalysisReq struct {
	AccountID int `json:"accountId"`
}

type resInstallmentPayReq struct {
	ID int `json:"id"`
}
