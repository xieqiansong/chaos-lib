package finance

import (
	"chaos-go/internal/framework/crud"
)

// 跨账单源的内部划转配对：同一笔「自己名下账户间的转账」会以两条交易行出现——
// 银行流水腿（expense/income）与钱包账单腿（neutral，带 transfer_to 双腿）。
// finance_transaction_links 把这两行一一关联，看板毛支出聚合两侧同时排除；
// 同源双腿（微信内部 / 支付宝内部 / 招行朝朝宝）导入时已拆成 neutral+transfer_to，不需要关联。
// 解除关联为物理删除（纯元数据无审计价值），避免软删行占用 (low, high) 唯一索引。

const (
	// LinkKindInternalTransfer 内部划转（自己在各账户间的流动，不计入收支统计）。
	LinkKindInternalTransfer = "internal_transfer"
	// LinkStatusAuto 自动识别（同额 + 日期窗口 + 摘要关键词）。
	LinkStatusAuto = "auto"
	// LinkStatusManual 手动标记。
	LinkStatusManual = "manual"
)

// TransactionLink 交易关联（finance_transactions 自关联）。
// 约定 tx_id_low < tx_id_high，(low, high) 唯一保证一笔交易最多参与一条关联。
type TransactionLink struct {
	crud.BaseModel
	TxIDLow   int    `json:"TxIDLow" gorm:"not null;uniqueIndex:idx_finance_tx_links_pair"`
	TxIDHigh  int    `json:"TxIDHigh" gorm:"not null;uniqueIndex:idx_finance_tx_links_pair"`
	Kind      string `json:"Kind" gorm:"size:30;not null;default:'internal_transfer'"`
	Status    string `json:"Status" gorm:"size:10;not null;default:'auto'"`
	MatchedBy string `json:"MatchedBy" gorm:"size:100"`
	Note      string `json:"Note" gorm:"size:200"`
}

func (TransactionLink) TableName() string { return "finance_transaction_links" }
