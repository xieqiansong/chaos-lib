package finance

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"gorm.io/gorm"
)

// 跨账单源内部划转的配对规则（详见 docs/finance-migration-checklist.md §4.2）：
// - 银行流水腿：expense/income 方向且摘要 / 对方 / 描述命中钱包关键词（微信 / 支付宝 / 零钱 / 余额宝 / QQ / 提现 / 充值）；
//   已拆双腿的行（transfer_to 非空，如朝朝宝）不参与。信用卡还款按口径决策不自动处理。
// - 钱包账单腿：neutral 且转出或转入账户为「银行卡类」（非微信 / 支付宝 / QQ 钱包）——
//   钱包内部互转（零钱↔零钱通、余额↔余额宝）不参与。
// - 匹配：金额相等（round2）+ 日期差 ≤ 3 天；多候选按日期 / ID 顺序一对一贪心配对，
//   个别配错不影响统计合计，可手动解除后重配。
const (
	linkPairWindowDays  = 3
	linkCandidateDays   = 5
	linkCandidatesLimit = 50
)

// linkBankLegKeywords 银行流水腿的内部划转关键词。
var linkBankLegKeywords = []string{"微信", "支付宝", "零钱", "余额宝", "QQ", "提现", "充值"}

// LinkAutoPairResult 自动配对结果。
type LinkAutoPairResult struct {
	Paired int `json:"Paired"`
}

// linkBankKeywordHit 银行腿摘要 / 对方 / 描述是否命中内部划转关键词。
func linkBankKeywordHit(t Transaction) bool {
	text := t.RawCategory + " " + t.Counterpart + " " + t.Description
	for _, kw := range linkBankLegKeywords {
		if strings.Contains(text, kw) {
			return true
		}
	}
	return false
}

// linkAccountBankLike 账户是否银行卡类（非平台钱包）。钱包账户的 Bank 固定为 微信 / 支付宝 / QQ。
func linkAccountBankLike(id *int, accByID map[int]Account) bool {
	if id == nil {
		return false
	}
	a, ok := accByID[*id]
	if !ok {
		return false
	}
	switch a.Bank {
	case "", "微信", "支付宝", "QQ":
		return false
	}
	return true
}

// linkWalletLegPairable 钱包腿是否为「钱包 ↔ 银行卡」的划转（对手账户是银行卡类）。
func linkWalletLegPairable(t Transaction, accByID map[int]Account) bool {
	if t.Direction != DirectionNeutral {
		return false
	}
	return linkAccountBankLike(t.AccountID, accByID) || linkAccountBankLike(t.TransferToAccountID, accByID)
}

// linkBankLegPairable 银行腿是否可参与自动配对。
func linkBankLegPairable(t Transaction) bool {
	if !SourceIsBank(t.Source) || t.TransferToAccountID != nil {
		return false
	}
	if t.Direction == DirectionExpense && t.Amount < 0 {
		return true
	}
	if t.Direction == DirectionIncome && t.Amount > 0 {
		return true
	}
	return false
}

// linkLoadAccounts 全量账户，供钱包腿对手判断。
func linkLoadAccounts(ctx context.Context) (map[int]Account, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var accs []Account
	if err := g.Find(&accs).Error; err != nil {
		return nil, err
	}
	out := make(map[int]Account, len(accs))
	for _, a := range accs {
		out[a.ID] = a
	}
	return out, nil
}

// linkLoadEffectiveTxs 全量生效交易（按日期 / ID 升序，家庭量级一次性加载）。
func linkLoadEffectiveTxs(ctx context.Context) ([]Transaction, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var txs []Transaction
	if err := g.Model(&Transaction{}).
		Where("is_deleted = 0 AND is_effective = ?", true).
		Order("tx_date ASC, id ASC").Find(&txs).Error; err != nil {
		return nil, err
	}
	return txs, nil
}

// LinkAutoPair 全量自动配对（幂等：已关联的行跳过）；返回本次新增配对数。
func LinkAutoPair(ctx context.Context) (*LinkAutoPairResult, error) {
	linked, err := linkLinkedSet(ctx)
	if err != nil {
		return nil, err
	}
	txs, err := linkLoadEffectiveTxs(ctx)
	if err != nil {
		return nil, err
	}
	accByID, err := linkLoadAccounts(ctx)
	if err != nil {
		return nil, err
	}

	bankLegs := make([]Transaction, 0)
	walletLegs := make([]Transaction, 0)
	for _, t := range txs {
		if linked[t.ID] {
			continue
		}
		if SourceIsBank(t.Source) {
			if linkBankLegPairable(t) && linkBankKeywordHit(t) {
				bankLegs = append(bankLegs, t)
			}
		} else if linkWalletLegPairable(t, accByID) {
			walletLegs = append(walletLegs, t)
		}
	}

	paired := 0
	matchedBy := fmt.Sprintf("自动识别：同额±%d日+关键词", linkPairWindowDays)
	for _, b := range bankLegs {
		amt := round2(math.Abs(b.Amount))
		bDay := dateOnly(b.TxDate)
		for i := range walletLegs {
			w := &walletLegs[i]
			if w.ID == 0 || linked[w.ID] {
				continue
			}
			if round2(math.Abs(w.Amount)) != amt {
				continue
			}
			diff := dashDaysBetween(bDay, dateOnly(w.TxDate))
			if diff < 0 {
				diff = -diff
			}
			if diff > linkPairWindowDays {
				continue
			}
			low, high := b.ID, w.ID
			if low > high {
				low, high = high, low
			}
			link := TransactionLink{
				TxIDLow:   low,
				TxIDHigh:  high,
				Kind:      LinkKindInternalTransfer,
				Status:    LinkStatusAuto,
				MatchedBy: matchedBy,
			}
			if err := linkCreateRepo(ctx, &link); err != nil {
				return nil, err
			}
			linked[b.ID] = true
			linked[w.ID] = true
			paired++
			break
		}
	}
	return &LinkAutoPairResult{Paired: paired}, nil
}

// LinkPairRequest 手动配对入参。
type LinkPairRequest struct {
	TxA  int    `json:"txA"`
	TxB  int    `json:"txB"`
	Note string `json:"note"`
}

// LinkUnpairRequest 解除关联入参（linkId 与 txId 二选一）。
type LinkUnpairRequest struct {
	LinkID int `json:"linkId"`
	TxID   int `json:"txId"`
}

// LinkDetailRequest / LinkCandidatesRequest 按交易查关联 / 候选。
type LinkDetailRequest struct {
	TxID int `json:"txId"`
}

type LinkCandidatesRequest struct {
	TxID int `json:"txId"`
}

// TransactionLinkOut 关联详情：关联行 + 对手交易（带分类 / 账户名）。
type TransactionLinkOut struct {
	Link       TransactionLink `json:"Link"`
	Counterpart *TransactionOut `json:"Counterpart"`
}

func linkFindActiveByTx(ctx context.Context, txID int) (*TransactionLink, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var link TransactionLink
	err = g.Where("tx_id_low = ? OR tx_id_high = ?", txID, txID).First(&link).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // 未关联
		}
		return nil, err
	}
	return &link, nil
}

func linkTxByID(ctx context.Context, id int) (*Transaction, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var t Transaction
	if err := g.Where("is_deleted = 0").First(&t, id).Error; err != nil {
		return nil, ErrTransactionNotFound
	}
	return &t, nil
}

// LinkManualPair 手动把两笔交易标记为内部划转。
func LinkManualPair(ctx context.Context, req LinkPairRequest) (*TransactionLinkOut, error) {
	if req.TxA <= 0 || req.TxB <= 0 || req.TxA == req.TxB {
		return nil, ErrInvalidParam
	}
	a, err := linkTxByID(ctx, req.TxA)
	if err != nil {
		return nil, err
	}
	b, err := linkTxByID(ctx, req.TxB)
	if err != nil {
		return nil, err
	}
	linked, err := linkLinkedSet(ctx)
	if err != nil {
		return nil, err
	}
	if linked[a.ID] || linked[b.ID] {
		return nil, ErrLinkConflict
	}
	low, high := a.ID, b.ID
	if low > high {
		low, high = high, low
	}
	link := TransactionLink{
		TxIDLow:   low,
		TxIDHigh:  high,
		Kind:      LinkKindInternalTransfer,
		Status:    LinkStatusManual,
		MatchedBy: "手动标记",
		Note:      strings.TrimSpace(req.Note),
	}
	if err := linkCreateRepo(ctx, &link); err != nil {
		return nil, err
	}
	return linkDetailByTx(ctx, a.ID)
}

// LinkUnpair 解除关联（linkId 优先，缺省按 txId 找）。
func LinkUnpair(ctx context.Context, req LinkUnpairRequest) error {
	id := req.LinkID
	if id <= 0 && req.TxID > 0 {
		link, err := linkFindActiveByTx(ctx, req.TxID)
		if err != nil || link == nil {
			return ErrInvalidParam
		}
		id = link.ID
	}
	if id <= 0 {
		return ErrInvalidParam
	}
	return linkDeleteRepo(ctx, id)
}

// LinkDetailByTx 某交易的关联详情（未关联返回 nil）。
func LinkDetailByTx(ctx context.Context, req LinkDetailRequest) (*TransactionLinkOut, error) {
	if req.TxID <= 0 {
		return nil, ErrInvalidParam
	}
	return linkDetailByTx(ctx, req.TxID)
}

func linkDetailByTx(ctx context.Context, txID int) (*TransactionLinkOut, error) {
	link, err := linkFindActiveByTx(ctx, txID)
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, nil
	}
	other := link.TxIDLow
	if other == txID {
		other = link.TxIDHigh
	}
	t, err := linkTxByID(ctx, other)
	if err != nil {
		return nil, err
	}
	catNames, accNames, err := txNameMaps(ctx, []Transaction{*t})
	if err != nil {
		return nil, err
	}
	out := &TransactionOut{Transaction: *t}
	if t.CategoryID != nil {
		out.CategoryName = catNames[*t.CategoryID]
	}
	if t.AccountID != nil {
		out.AccountName = accNames[*t.AccountID]
	}
	return &TransactionLinkOut{Link: *link, Counterpart: out}, nil
}

// LinkCandidatesForTx 手动配对的候选对手：同额、±5 天、未关联、非自身，按日期升序。
func LinkCandidatesForTx(ctx context.Context, req LinkCandidatesRequest) ([]TransactionOut, error) {
	if req.TxID <= 0 {
		return nil, ErrInvalidParam
	}
	t, err := linkTxByID(ctx, req.TxID)
	if err != nil {
		return nil, err
	}
	amt := round2(math.Abs(t.Amount))
	start := dateOnly(t.TxDate).AddDate(0, 0, -linkCandidateDays)
	end := dateOnly(t.TxDate).AddDate(0, 0, linkCandidateDays+1)
	linked, err := linkLinkedSet(ctx)
	if err != nil {
		return nil, err
	}

	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Transaction
	err = g.Model(&Transaction{}).
		Where("is_deleted = 0 AND id <> ? AND tx_date >= ? AND tx_date < ? AND ABS(amount) BETWEEN ? AND ?",
			req.TxID, start, end, amt-0.005, amt+0.005).
		Order("tx_date ASC, id ASC").Limit(linkCandidatesLimit * 2).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	picked := make([]Transaction, 0, linkCandidatesLimit)
	for _, r := range rows {
		if linked[r.ID] || round2(math.Abs(r.Amount)) != amt {
			continue
		}
		picked = append(picked, r)
		if len(picked) >= linkCandidatesLimit {
			break
		}
	}
	catNames, accNames, err := txNameMaps(ctx, picked)
	if err != nil {
		return nil, err
	}
	outs := make([]TransactionOut, 0, len(picked))
	for _, r := range picked {
		out := TransactionOut{Transaction: r}
		if r.CategoryID != nil {
			out.CategoryName = catNames[*r.CategoryID]
		}
		if r.AccountID != nil {
			out.AccountName = accNames[*r.AccountID]
		}
		outs = append(outs, out)
	}
	return outs, nil
}
