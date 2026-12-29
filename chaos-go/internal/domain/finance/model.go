package finance

import (
	"time"

	"chaos-go/internal/framework/crud"
)

// 账户类型
const (
	AccountTypeDebit      = "debit"
	AccountTypeCredit     = "credit"
	AccountTypeSavings    = "savings"
	AccountTypeInvestment = "investment"
)

// 账户种类：real=真实账户（手动建，余额观察点挂这里），imported=导入自动识别的原账号（挂载到 real）
const (
	AccountKindReal     = "real"
	AccountKindImported = "imported"
)

// 分期状态
const (
	InstallmentStatusActive = "active"
	InstallmentStatusDone   = "done"
)

// 分类种类
const (
	CategoryKindExpense = "expense"
	CategoryKindIncome  = "income"
)

// 交易方向
const (
	DirectionExpense = "expense"
	DirectionIncome  = "income"
	DirectionNeutral = "neutral"
)

// 存款/理财类型
const (
	DepositTypeFixed  = "fixed"
	DepositTypeWealth = "wealth"
)

// 物品状况
const (
	AssetConditionInUse    = "in_use"
	AssetConditionIdle     = "idle"
	AssetConditionStored   = "stored"
	AssetConditionSold     = "sold"
	AssetConditionScrapped = "scrapped"
	AssetConditionLost     = "lost"
)

// 账单来源平台
const (
	SourceWechat = "微信"
	SourceAlipay = "支付宝"
	SourceJD     = "京东"
	SourceQQ     = "QQ钱包"
	SourceICBC   = "工商银行"
	SourceCCB    = "建设银行"
	SourceRCU    = "贵州农商"
	SourceCMB    = "招商银行"
	SourceCDRCB  = "成都农商银行"
	SourceManual = "手动"
)

// SourceIsBank 判断来源是否为银行流水（区别于钱包类）。
func SourceIsBank(s string) bool {
	return s == SourceICBC || s == SourceCCB || s == SourceRCU || s == SourceCMB || s == SourceCDRCB
}

// 余额观察点来源
const (
	ObserveSourceManual = "manual" // 核对页手动录入
	ObserveSourceImport = "import" // 预留：导入工具生成
)

// Account 账户。Kind=real 为手动真实账户（余额观察点挂这里）；Kind=imported 为导入自动识别的原账号，
// 通过 ParentID 挂载到某个 real 账户（一对多）；ParentID 为空表示「待整理」，等待用户手动挂载。
type Account struct {
	crud.BaseModel
	Name        string  `json:"Name" gorm:"size:100;not null"`
	Bank        string  `json:"Bank" gorm:"size:100"`
	Kind        string  `json:"Kind" gorm:"size:20;not null;default:'real';index"`
	Source      string  `json:"Source" gorm:"size:20;index"` // 仅 imported：识别来源平台（微信/支付宝/...）
	ParentID    *int    `json:"ParentID" gorm:"index"`       // imported 挂载到的 real 账户 ID
	Type        string  `json:"Type" gorm:"size:20;not null;index"`
	Last4       string  `json:"Last4" gorm:"size:4"`
	Balance     float64 `json:"Balance"`
	LqtYield    float64 `json:"LqtYield"`
	CreditLimit float64 `json:"CreditLimit"`
	BillingDay  int     `json:"BillingDay" gorm:"default:1"`
	DueDay      int     `json:"DueDay" gorm:"default:10"`
	Note        string  `json:"Note" gorm:"type:text"`
	Archived    bool    `json:"Archived" gorm:"default:false"`
}

func (Account) TableName() string { return "finance_accounts" }

// BalanceObserve 余额观察点：某一日（日末）记录的账户真实余额快照，
// 推算余额 = 最新观察点余额 + 该点之后的生效净流；相邻观察点之间可算出差异（对账）。
// Balance/LqtYield 只足快照记录（LqtYield 仅零钱通累计收益展示用），账户表上的同名列仅为缓存。
type BalanceObserve struct {
	crud.BaseModel
	AccountID  int       `json:"AccountID" gorm:"index;not null"`
	ObservedAt time.Time `json:"ObservedAt" gorm:"index;not null"` // 日期粒度，存 UTC 零点（当日日末余额）
	Balance    float64   `json:"Balance"`
	LqtYield   *float64  `json:"LqtYield" gorm:"default:null"`
	Source     string    `json:"Source" gorm:"size:20;default:'manual'"`
	Note       string    `json:"Note" gorm:"size:200"`
}

func (BalanceObserve) TableName() string { return "finance_balance_observes" }

// Installment 信用卡分期。
type Installment struct {
	crud.BaseModel
	AccountID    int       `json:"AccountID" gorm:"index;not null"`
	Title        string    `json:"Title" gorm:"size:200;not null"`
	TotalAmount  float64   `json:"TotalAmount"`
	TotalPeriods int       `json:"TotalPeriods" gorm:"not null"`
	PaidPeriods  int       `json:"PaidPeriods"`
	FeeRate      float64   `json:"FeeRate"`
	PeriodAmount float64   `json:"PeriodAmount"`
	StartDate    time.Time `json:"StartDate"`
	Status       string    `json:"Status" gorm:"size:20;default:'active';index"`
	Note         string    `json:"Note" gorm:"type:text"`
}

func (Installment) TableName() string { return "finance_installments" }

// Category 收支分类。
type Category struct {
	crud.BaseModel
	Name string `json:"Name" gorm:"size:50;not null"`
	Kind string `json:"Kind" gorm:"size:20;not null;index"`
}

func (Category) TableName() string { return "finance_categories" }

// Transaction 交易明细。
type Transaction struct {
	crud.BaseModel
	TxDate              time.Time  `json:"TxDate" gorm:"index;not null"`
	TxDatetime          *time.Time `json:"TxDatetime"`
	Source              string     `json:"Source" gorm:"size:20;index"`
	RawCategory         string     `json:"RawCategory" gorm:"size:100"`
	CategoryID          *int       `json:"CategoryID" gorm:"index"`
	Counterpart         string     `json:"Counterpart" gorm:"size:200"`
	Description         string     `json:"Description" gorm:"size:300"`
	Amount              float64    `json:"Amount"`
	Direction           string     `json:"Direction" gorm:"size:20;index"`
	TransferToAccountID *int       `json:"TransferToAccountID"`
	Note                string     `json:"Note" gorm:"type:text"`
	AccountID           *int       `json:"AccountID" gorm:"index"`
	TradeNo             string     `json:"TradeNo" gorm:"size:100;index"`
	MerchantNo          string     `json:"MerchantNo" gorm:"size:100;index"`
	Status              string     `json:"Status" gorm:"size:50"`
	IsEffective         bool       `json:"IsEffective" gorm:"index"`
	PaymentMethod       string     `json:"PaymentMethod" gorm:"size:100;index"`
	DedupKey            string     `json:"DedupKey" gorm:"size:100;index"`
}

func (Transaction) TableName() string { return "finance_transactions" }

// Debt 家庭债务。
type Debt struct {
	crud.BaseModel
	Creditor    string     `json:"Creditor" gorm:"size:100;not null"`
	Description string     `json:"Description" gorm:"size:300"`
	TotalAmount float64    `json:"TotalAmount"`
	PaidAmount  float64    `json:"PaidAmount"`
	DueDate     *time.Time `json:"DueDate"`
	Note        string     `json:"Note" gorm:"type:text"`
	Settled     bool       `json:"Settled" gorm:"default:false"`
}

func (Debt) TableName() string { return "finance_debts" }

// Income 手动收入。
type Income struct {
	crud.BaseModel
	IncomeDate time.Time `json:"IncomeDate" gorm:"index;not null"`
	Source     string    `json:"Source" gorm:"size:100;not null"`
	Amount     float64   `json:"Amount"`
	Note       string    `json:"Note" gorm:"type:text"`
	AccountID  *int      `json:"AccountID" gorm:"index"`
}

func (Income) TableName() string { return "finance_incomes" }

// Deposit 存款 / 理财。
type Deposit struct {
	crud.BaseModel
	Name         string     `json:"Name" gorm:"size:200;not null"`
	Type         string     `json:"Type" gorm:"size:20;not null;index"`
	Principal    float64    `json:"Principal"`
	AnnualRate   float64    `json:"AnnualRate"`
	StartDate    time.Time  `json:"StartDate"`
	EndDate      *time.Time `json:"EndDate"`
	IsFloating   bool       `json:"IsFloating"`
	CurrentValue float64    `json:"CurrentValue"`
	Note         string     `json:"Note" gorm:"type:text"`
	AccountID    *int       `json:"AccountID" gorm:"index"`
}

func (Deposit) TableName() string { return "finance_deposits" }

// Asset 物品资产。
type Asset struct {
	crud.BaseModel
	Name          string     `json:"Name" gorm:"size:200;not null"`
	Category      string     `json:"Category" gorm:"size:50"`
	PurchaseDate  time.Time  `json:"PurchaseDate"`
	PurchasePrice float64    `json:"PurchasePrice"`
	UsedSince     *time.Time `json:"UsedSince"`
	CurrentValue  float64    `json:"CurrentValue"`
	Condition     string     `json:"Condition" gorm:"size:20;default:'in_use'"`
	Location      string     `json:"Location" gorm:"size:100"`
	AccountID     *int       `json:"AccountID" gorm:"index"`
	SerialNo      string     `json:"SerialNo" gorm:"size:100"`
	Note          string     `json:"Note" gorm:"type:text"`
	Archived      bool       `json:"Archived" gorm:"default:false"`
}

func (Asset) TableName() string { return "finance_assets" }
