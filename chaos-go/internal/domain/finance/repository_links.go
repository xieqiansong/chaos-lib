package finance

import (
	"context"
)

// linkListRepo 全量未删关联（家庭量级，供自动配对读已关联集合）。
func linkListRepo(ctx context.Context) ([]TransactionLink, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []TransactionLink
	if err := g.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// linkLinkedSet 未删关联覆盖的交易 ID 集合。
func linkLinkedSet(ctx context.Context) (map[int]bool, error) {
	links, err := linkListRepo(ctx)
	if err != nil {
		return nil, err
	}
	set := make(map[int]bool, len(links)*2)
	for _, l := range links {
		set[l.TxIDLow] = true
		set[l.TxIDHigh] = true
	}
	return set, nil
}

// linkCreateRepo 写入一条关联。
func linkCreateRepo(ctx context.Context, link *TransactionLink) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Create(link).Error
}

// linkDeleteRepo 按 ID 物理删除（解除关联；软删行会占用 (low, high) 唯一索引）。
func linkDeleteRepo(ctx context.Context, id int) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Unscoped().Delete(&TransactionLink{}, id).Error
}

// linkFindTxIDs 查询 ID 集合中已参与关联的行（供列表 IsLinked 标记）。
func linkFindTxIDs(ctx context.Context, ids []int) (map[int]bool, error) {
	out := make(map[int]bool)
	if len(ids) == 0 {
		return out, nil
	}
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var links []TransactionLink
	if err := g.Where("tx_id_low IN ? OR tx_id_high IN ?", ids, ids).Find(&links).Error; err != nil {
		return nil, err
	}
	for _, l := range links {
		out[l.TxIDLow] = true
		out[l.TxIDHigh] = true
	}
	return out, nil
}
