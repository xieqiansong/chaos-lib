package finance

import (
	"context"
	"testing"
	"time"

	"chaos-go/internal/framework/testutil"

	"gorm.io/gorm"
)

func recDB(t *testing.T) *gorm.DB {
	t.Helper()
	return testutil.NewTestDB(t, &Account{}, &Category{}, &Transaction{}, &TransactionLink{})
}

func recCat(t *testing.T, g *gorm.DB, name, kind string) Category {
	t.Helper()
	c := Category{Name: name, Kind: kind}
	if err := g.Create(&c).Error; err != nil {
		t.Fatalf("create cat: %v", err)
	}
	return c
}

func recTx(t *testing.T, g *gorm.DB, tx Transaction) Transaction {
	t.Helper()
	if err := g.Create(&tx).Error; err != nil {
		t.Fatalf("create tx: %v", err)
	}
	return tx
}

func TestReclassifyUnassigned(t *testing.T) {
	g := recDB(t)
	ctx := context.Background()
	income := recCat(t, g, "理财收益", CategoryKindIncome)
	expense := recCat(t, g, "餐饮美食", CategoryKindExpense)

	// 余额宝收益（银行流水，摘要含收益发放）→ 理财收益
	cmb := recTx(t, g, Transaction{TxDate: mustDate(t, "2026-12-24"), Source: SourceCCB,
		Counterpart: "建信基金管理有限公司", Description: "余额宝-2026.12.23-收益发放",
		Amount: 2.72, Direction: DirectionIncome, IsEffective: true})
	// 天弘基金描述命中 → 理财收益
	th := recTx(t, g, Transaction{TxDate: mustDate(t, "2016-12-01"), Source: SourceCCB,
		Counterpart: "天弘基金管理有限公司", Description: "余额宝-2016.11.30-收益发放",
		Amount: 0.07, Direction: DirectionIncome, IsEffective: true})
	// 支出方向：外卖描述 → 餐饮美食
	food := recTx(t, g, Transaction{TxDate: mustDate(t, "2026-12-25"), Source: SourceWechat,
		Counterpart: "美团外卖", Amount: -30, Direction: DirectionExpense, IsEffective: true})
	// 无法识别 → 跳过
	unknown := recTx(t, g, Transaction{TxDate: mustDate(t, "2026-12-26"), Source: SourceCCB,
		Counterpart: "某某商户", Amount: -10, Direction: DirectionExpense, IsEffective: true})
	// 已有分类 → 不动
	assigned := recTx(t, g, Transaction{TxDate: mustDate(t, "2026-12-27"), Source: SourceWechat,
		Counterpart: "星巴克咖啡", Amount: -40, Direction: DirectionExpense, IsEffective: true, CategoryID: &expense.ID})

	// dry-run：统计但不写库
	res, err := ReclassifyUnassigned(ctx, false)
	if err != nil {
		t.Fatalf("ReclassifyUnassigned dry-run: %v", err)
	}
	if res.Scanned != 4 || res.Changed != 3 || res.Skipped != 1 {
		t.Fatalf("dry-run 统计不符: %+v", res)
	}
	var got Transaction
	if err := g.First(&got, cmb.ID).Error; err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got.CategoryID != nil {
		t.Fatalf("dry-run 不应写库")
	}

	// 实际执行
	res, err = ReclassifyUnassigned(ctx, true)
	if err != nil {
		t.Fatalf("ReclassifyUnassigned apply: %v", err)
	}
	if res.Changed != 3 || res.Skipped != 1 {
		t.Fatalf("apply 统计不符: %+v", res)
	}
	check := map[int]int{cmb.ID: income.ID, th.ID: income.ID, food.ID: expense.ID, unknown.ID: 0, assigned.ID: expense.ID}
	for id, wantCat := range check {
		var row Transaction
		if err := g.First(&row, id).Error; err != nil {
			t.Fatalf("reload %d: %v", id, err)
		}
		got := 0
		if row.CategoryID != nil {
			got = *row.CategoryID
		}
		if got != wantCat {
			t.Errorf("交易 %d 分类 = %d, want %d", id, got, wantCat)
		}
	}

	// 再跑一次：全部已分类，Changed=0（幂等不重复写）
	res, err = ReclassifyUnassigned(ctx, true)
	if err != nil {
		t.Fatalf("ReclassifyUnassigned 重跑: %v", err)
	}
	if res.Scanned != 1 || res.Changed != 0 {
		t.Fatalf("重跑统计不符: %+v", res)
	}
}

func mustDate(t *testing.T, s string) time.Time {
	t.Helper()
	dt := importParseDate(s)
	if dt == nil {
		t.Fatalf("bad date %s", s)
	}
	return *dt
}
