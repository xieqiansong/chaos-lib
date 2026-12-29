package finance

import (
	"context"
	"log/slog"
	"sort"
	"time"
)

// TransactionOut 交易明细行（附带分类 / 账户名称 / 是否已关联内部划转）。
type TransactionOut struct {
	Transaction
	CategoryName string `json:"CategoryName"`
	AccountName  string `json:"AccountName"`
	IsLinked     bool   `json:"IsLinked"`
}

// TransactionSummary 按分类汇总行。
type TransactionSummary struct {
	Category string  `json:"Category"`
	Amount   float64 `json:"Amount"`
	Count    int64   `json:"Count"`
}

// txListParams 交易列表筛选与分页参数。
type txListParams struct {
	Start        *time.Time
	EndExclusive *time.Time
	Source       string
	CategoryID   *int
	AccountID    *int
	IsEffective  *bool
	Keyword      string
	Page         int
	PageSize     int
}

// txLinkFlags 批量查询交易是否已参与内部划转关联（列表 IsLinked 标记）。
func txLinkFlags(ctx context.Context, ids []int) (map[int]bool, error) {
	return linkFindTxIDs(ctx, ids)
}

// txList 查询交易列表并映射分类 / 账户名称 / 划转关联标记。
func txList(ctx context.Context, p txListParams) ([]TransactionOut, int64, error) {
	rows, total, err := txListRepo(ctx, p)
	if err != nil {
		return nil, 0, err
	}
	catNames, accNames, err := txNameMaps(ctx, rows)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	linkedFlags, err := txLinkFlags(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	outs := make([]TransactionOut, 0, len(rows))
	for _, row := range rows {
		out := TransactionOut{Transaction: row, IsLinked: linkedFlags[row.ID]}
		if row.CategoryID != nil {
			out.CategoryName = catNames[*row.CategoryID]
		}
		if row.AccountID != nil {
			out.AccountName = accNames[*row.AccountID]
		}
		outs = append(outs, out)
	}
	return outs, total, nil
}

// txCreate 创建交易并返回带分类 / 账户名称的结果；创建后重算账户余额缓存（观察点模型）。
func txCreate(ctx context.Context, row *Transaction) (*TransactionOut, error) {
	if err := txCreateRepo(ctx, row); err != nil {
		return nil, err
	}
	if err := resRecomputeAllAccountBalances(ctx); err != nil {
		// 余额缓存失败不影响交易本身，后续导入 / 观察点操作会再次重算
		slog.Warn("finance: 交易创建后重算余额缓存失败", "err", err)
	}
	catNames, accNames, err := txNameMaps(ctx, []Transaction{*row})
	if err != nil {
		return nil, err
	}
	out := &TransactionOut{Transaction: *row}
	if row.CategoryID != nil {
		out.CategoryName = catNames[*row.CategoryID]
	}
	if row.AccountID != nil {
		out.AccountName = accNames[*row.AccountID]
	}
	return out, nil
}

// txSummary 统计 [start, endExclusive) 内生效交易，按分类名分组（分类为空归"未分类"）。
func txSummary(ctx context.Context, start, endExclusive time.Time) ([]TransactionSummary, error) {
	aggs, err := txSummaryRepo(ctx, start, endExclusive)
	if err != nil {
		return nil, err
	}
	catNames, err := txCategoryNames(ctx)
	if err != nil {
		return nil, err
	}

	merged := make(map[string]*TransactionSummary)
	order := make([]string, 0, len(aggs))
	for _, a := range aggs {
		name := "未分类"
		if a.CategoryID != nil {
			if n, ok := catNames[*a.CategoryID]; ok && n != "" {
				name = n
			}
		}
		s, ok := merged[name]
		if !ok {
			s = &TransactionSummary{Category: name}
			merged[name] = s
			order = append(order, name)
		}
		s.Amount += a.TotalAmount
		s.Count += a.TxCount
	}

	out := make([]TransactionSummary, 0, len(merged))
	for _, name := range order {
		s := merged[name]
		out = append(out, TransactionSummary{
			Category: name,
			Amount:   round2(s.Amount),
			Count:    s.Count,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Amount > out[j].Amount
	})
	return out, nil
}
