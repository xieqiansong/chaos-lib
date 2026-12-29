package finance

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"

	"gorm.io/gorm"
)

func linkIntPtr(v int) *int { return &v }

func linkNewDB(t *testing.T) *gorm.DB {
	t.Helper()
	return testutil.NewTestDB(t, &Account{}, &Category{}, &Transaction{}, &TransactionLink{})
}

func linkDay(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

func linkMustCreate(t *testing.T, gdb *gorm.DB, v any) {
	t.Helper()
	if err := gdb.Create(v).Error; err != nil {
		t.Fatalf("create %T: %v", v, err)
	}
}

func linkCount(t *testing.T, gdb *gorm.DB) int64 {
	t.Helper()
	var n int64
	if err := gdb.Model(&TransactionLink{}).Count(&n).Error; err != nil {
		t.Fatalf("count links: %v", err)
	}
	return n
}

// linkSeedAccounts 预置：真实银行账户 + 微信钱包两个账户 + 一张导入识别的银行卡通道。
func linkSeedAccounts(t *testing.T, gdb *gorm.DB) map[string]int {
	t.Helper()
	accs := []Account{
		{Name: "工行储蓄卡", Bank: "工商银行", Kind: AccountKindReal, Type: AccountTypeDebit, Last4: "1234"},
		{Name: "微信零钱", Bank: "微信", Kind: AccountKindReal, Type: AccountTypeDebit},
		{Name: "微信零钱通", Bank: "微信", Kind: AccountKindReal, Type: AccountTypeDebit},
		{Name: "工商银行储蓄卡(1234)", Bank: "工商银行", Kind: AccountKindImported, Source: SourceWechat, Type: AccountTypeDebit, Last4: "1234"},
	}
	out := map[string]int{}
	for i := range accs {
		linkMustCreate(t, gdb, &accs[i])
		out[accs[i].Name] = accs[i].ID
	}
	return out
}

func TestLinkAutoPairBasic(t *testing.T) {
	gdb := linkNewDB(t)
	acc := linkSeedAccounts(t, gdb)
	ctx := context.Background()

	// 银行流水腿：转账给微信零钱（expense，含关键词）
	bank := Transaction{TxDate: linkDay(2026, 12, 5), Source: SourceICBC, RawCategory: "消费",
		Counterpart: "微信零钱", Description: "财付通转账", Amount: -500, Direction: DirectionExpense, IsEffective: true}
	linkMustCreate(t, gdb, &bank)
	// 钱包账单腿：零钱充值（neutral，转出腿为银行卡）
	wallet := Transaction{TxDate: linkDay(2026, 12, 5), Source: SourceWechat, RawCategory: "零钱充值",
		Counterpart: "本人", Description: "零钱充值", Amount: 500, Direction: DirectionNeutral,
		AccountID: linkIntPtr(acc["工商银行储蓄卡(1234)"]), TransferToAccountID: linkIntPtr(acc["微信零钱"]), IsEffective: true}
	linkMustCreate(t, gdb, &wallet)

	res, err := LinkAutoPair(ctx)
	if err != nil {
		t.Fatalf("LinkAutoPair: %v", err)
	}
	if res.Paired != 1 {
		t.Fatalf("Paired = %d, want 1", res.Paired)
	}

	// 幂等：重跑不再新增
	res, err = LinkAutoPair(ctx)
	if err != nil {
		t.Fatalf("LinkAutoPair 重跑: %v", err)
	}
	if res.Paired != 0 {
		t.Fatalf("重跑 Paired = %d, want 0", res.Paired)
	}

	// 详情：任一侧可查到对手
	detail, err := LinkDetailByTx(ctx, LinkDetailRequest{TxID: bank.ID})
	if err != nil {
		t.Fatalf("LinkDetailByTx: %v", err)
	}
	if detail == nil || detail.Counterpart == nil || detail.Counterpart.ID != wallet.ID {
		t.Fatalf("银行腿详情应指向钱包腿: %+v", detail)
	}
	if detail.Link.Status != LinkStatusAuto {
		t.Fatalf("Status = %s, want auto", detail.Link.Status)
	}
}

func TestLinkAutoPairRules(t *testing.T) {
	gdb := linkNewDB(t)
	acc := linkSeedAccounts(t, gdb)
	ctx := context.Background()

	// 银行腿缺关键词 → 不配
	noKeyword := Transaction{TxDate: linkDay(2026, 12, 1), Source: SourceICBC, Counterpart: "美团", Amount: -100, Direction: DirectionExpense, IsEffective: true}
	linkMustCreate(t, gdb, &noKeyword)
	// 同额但日期差 6 天（窗口 3 天）→ 不配
	farWallet := Transaction{TxDate: linkDay(2026, 12, 12), Source: SourceWechat, RawCategory: "零钱充值", Amount: 200, Direction: DirectionNeutral,
		AccountID: linkIntPtr(acc["工商银行储蓄卡(1234)"]), TransferToAccountID: linkIntPtr(acc["微信零钱"]), IsEffective: true}
	linkMustCreate(t, gdb, &farWallet)
	farBank := Transaction{TxDate: linkDay(2026, 12, 5), Source: SourceICBC, Counterpart: "微信零钱", Amount: -200, Direction: DirectionExpense, IsEffective: true}
	linkMustCreate(t, gdb, &farBank)
	// 钱包内部互转（零钱 → 零钱通，无银行卡对手）→ 不参与
	internal := Transaction{TxDate: linkDay(2026, 12, 5), Source: SourceWechat, RawCategory: "转入零钱通-来自零钱", Amount: 300, Direction: DirectionNeutral,
		AccountID: linkIntPtr(acc["微信零钱"]), TransferToAccountID: linkIntPtr(acc["微信零钱通"]), IsEffective: true}
	linkMustCreate(t, gdb, &internal)
	internalBank := Transaction{TxDate: linkDay(2026, 12, 5), Source: SourceICBC, Counterpart: "微信零钱", Amount: -300, Direction: DirectionExpense, IsEffective: true}
	linkMustCreate(t, gdb, &internalBank)
	// splitBank：银行来源且已拆双腿（朝朝宝形态，transfer_to 非空）→ 不参与
	splitBank := Transaction{TxDate: linkDay(2026, 12, 5), Source: SourceICBC, RawCategory: "朝朝宝转入", Amount: 400, Direction: DirectionNeutral,
		AccountID: linkIntPtr(acc["工行储蓄卡"]), TransferToAccountID: linkIntPtr(acc["微信零钱"]), IsEffective: true}
	linkMustCreate(t, gdb, &splitBank)

	// 同日两笔同额：贪心按顺序一对一配对
	b1 := Transaction{TxDate: linkDay(2026, 12, 8), Source: SourceICBC, Counterpart: "微信零钱", Amount: -150, Direction: DirectionExpense, IsEffective: true}
	w1 := Transaction{TxDate: linkDay(2026, 12, 8), Source: SourceWechat, RawCategory: "零钱充值", Amount: 150, Direction: DirectionNeutral,
		AccountID: linkIntPtr(acc["工商银行储蓄卡(1234)"]), TransferToAccountID: linkIntPtr(acc["微信零钱"]), IsEffective: true}
	b2 := Transaction{TxDate: linkDay(2026, 12, 9), Source: SourceICBC, Counterpart: "微信支付", Amount: -150, Direction: DirectionExpense, IsEffective: true}
	w2 := Transaction{TxDate: linkDay(2026, 12, 9), Source: SourceWechat, RawCategory: "零钱充值", Amount: 150, Direction: DirectionNeutral,
		AccountID: linkIntPtr(acc["工商银行储蓄卡(1234)"]), TransferToAccountID: linkIntPtr(acc["微信零钱"]), IsEffective: true}
	for _, v := range []*Transaction{&b1, &w1, &b2, &w2} {
		linkMustCreate(t, gdb, v)
	}
	// 银行收入腿（零钱提现到账）× 钱包提现腿
	bin := Transaction{TxDate: linkDay(2026, 12, 10), Source: SourceICBC, RawCategory: "提现入账", Counterpart: "微信提现", Amount: 600, Direction: DirectionIncome, IsEffective: true}
	wout := Transaction{TxDate: linkDay(2026, 12, 10), Source: SourceWechat, RawCategory: "零钱提现", Amount: 600, Direction: DirectionNeutral,
		AccountID: linkIntPtr(acc["微信零钱"]), TransferToAccountID: linkIntPtr(acc["工商银行储蓄卡(1234)"]), IsEffective: true}
	linkMustCreate(t, gdb, &bin)
	linkMustCreate(t, gdb, &wout)

	res, err := LinkAutoPair(ctx)
	if err != nil {
		t.Fatalf("LinkAutoPair: %v", err)
	}
	if res.Paired != 3 {
		t.Fatalf("Paired = %d, want 3（两笔同额贪心 + 一笔提现）", res.Paired)
	}
	if n := linkCount(t, gdb); n != 3 {
		t.Fatalf("links = %d, want 3", n)
	}

	// 规则不满足的四组均未被关联
	for _, tx := range []Transaction{noKeyword, farBank, farWallet, internalBank, internal, splitBank} {
		detail, err := LinkDetailByTx(ctx, LinkDetailRequest{TxID: tx.ID})
		if err != nil {
			t.Fatalf("detail %d: %v", tx.ID, err)
		}
		if detail != nil {
			t.Errorf("交易 %d（%s）不应被关联", tx.ID, tx.Counterpart)
		}
	}
}

func TestLinkManualPairAndUnpair(t *testing.T) {
	gdb := linkNewDB(t)
	ctx := context.Background()

	a := Transaction{TxDate: linkDay(2026, 12, 5), Source: SourceICBC, Counterpart: "微信零钱", Amount: -500, Direction: DirectionExpense, IsEffective: true}
	b := Transaction{TxDate: linkDay(2026, 12, 6), Source: SourceWechat, RawCategory: "零钱充值", Amount: 500, Direction: DirectionNeutral, IsEffective: true}
	linkMustCreate(t, gdb, &a)
	linkMustCreate(t, gdb, &b)

	detail, err := LinkManualPair(ctx, LinkPairRequest{TxA: a.ID, TxB: b.ID, Note: "手动"})
	if err != nil {
		t.Fatalf("LinkManualPair: %v", err)
	}
	if detail.Link.Status != LinkStatusManual || detail.Link.Note != "手动" {
		t.Fatalf("手动关联字段不符: %+v", detail.Link)
	}
	low, high := a.ID, b.ID
	if low > high {
		low, high = high, low
	}
	if detail.Link.TxIDLow != low || detail.Link.TxIDHigh != high {
		t.Fatalf("关联未按 low<high 归一: %+v", detail.Link)
	}

	// 任一侧再配 → 冲突
	if _, err := LinkManualPair(ctx, LinkPairRequest{TxA: a.ID, TxB: 99999}); err == nil {
		t.Fatalf("已关联交易再配对应返回错误")
	}
	third := Transaction{TxDate: linkDay(2026, 12, 7), Source: SourceAlipay, Amount: 500, Direction: DirectionNeutral, IsEffective: true}
	linkMustCreate(t, gdb, &third)
	if _, err := LinkManualPair(ctx, LinkPairRequest{TxA: b.ID, TxB: third.ID}); err == nil {
		t.Fatalf("已关联交易再配对应返回错误")
	}

	// 解除后可重新关联；重复解除报参数无效
	if err := LinkUnpair(ctx, LinkUnpairRequest{TxID: b.ID}); err != nil {
		t.Fatalf("LinkUnpair: %v", err)
	}
	if err := LinkUnpair(ctx, LinkUnpairRequest{TxID: b.ID}); err == nil {
		t.Fatalf("重复解除应返回错误")
	}
	if _, err := LinkManualPair(ctx, LinkPairRequest{TxA: b.ID, TxB: third.ID}); err != nil {
		t.Fatalf("解除后重新关联失败: %v", err)
	}
}

func TestLinkCandidates(t *testing.T) {
	gdb := linkNewDB(t)
	ctx := context.Background()

	a := Transaction{TxDate: linkDay(2026, 12, 5), Source: SourceICBC, Counterpart: "微信零钱", Amount: -500, Direction: DirectionExpense, IsEffective: true}
	linkMustCreate(t, gdb, &a)
	match := Transaction{TxDate: linkDay(2026, 12, 6), Source: SourceWechat, RawCategory: "零钱充值", Amount: 500, Direction: DirectionNeutral, IsEffective: true}
	linkMustCreate(t, gdb, &match)
	// 同额但日期超出 ±5 天 → 不进候选
	far := Transaction{TxDate: linkDay(2026, 12, 20), Source: SourceWechat, RawCategory: "零钱充值", Amount: 500, Direction: DirectionNeutral, IsEffective: true}
	linkMustCreate(t, gdb, &far)
	// 日期近但金额不同 → 不进候选
	diff := Transaction{TxDate: linkDay(2026, 12, 6), Source: SourceWechat, Amount: 499.99, Direction: DirectionNeutral, IsEffective: true}
	linkMustCreate(t, gdb, &diff)

	rows, err := LinkCandidatesForTx(ctx, LinkCandidatesRequest{TxID: a.ID})
	if err != nil {
		t.Fatalf("LinkCandidatesForTx: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != match.ID {
		t.Fatalf("候选应为同额 ±5 天内未关联的 1 笔: %+v", rows)
	}

	// 关联后候选清空
	if _, err := LinkManualPair(ctx, LinkPairRequest{TxA: a.ID, TxB: match.ID}); err != nil {
		t.Fatalf("LinkManualPair: %v", err)
	}
	rows, err = LinkCandidatesForTx(ctx, LinkCandidatesRequest{TxID: a.ID})
	if err != nil {
		t.Fatalf("LinkCandidatesForTx: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("已关联后不应再有候选: %+v", rows)
	}
}

func TestLinkHTTPFlow(t *testing.T) {
	gdb := linkNewDB(t)
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	registerLinkRoutes(g)

	a := Transaction{TxDate: linkDay(2026, 12, 5), Source: SourceICBC, Counterpart: "微信零钱", Amount: -500, Direction: DirectionExpense, IsEffective: true}
	b := Transaction{TxDate: linkDay(2026, 12, 5), Source: SourceWechat, RawCategory: "零钱充值", Amount: 500, Direction: DirectionNeutral, IsEffective: true}
	linkMustCreate(t, gdb, &a)
	linkMustCreate(t, gdb, &b)

	// pair → detail（验对手）→ autoPair（无新增）→ unpair
	linkPost(t, r, "/finance-links/pair", map[string]any{"txA": a.ID, "txB": b.ID, "note": "手动"})
	detailResp := linkPost(t, r, "/finance-links/detail", map[string]any{"txId": a.ID})
	var detail TransactionLinkOut
	if err := json.Unmarshal(detailResp.Data, &detail); err != nil {
		t.Fatalf("decode detail: %v body=%s", err, string(detailResp.Data))
	}
	if detail.Counterpart == nil || detail.Counterpart.ID != b.ID || detail.Link.Status != LinkStatusManual {
		t.Fatalf("detail 不符: %+v", detail)
	}
	linkPost(t, r, "/finance-links/autoPair", map[string]any{})
	if n := linkCount(t, gdb); n != 1 {
		t.Fatalf("autoPair 不应新增关联，当前 %d", n)
	}
	linkPost(t, r, "/finance-links/unpair", map[string]any{"txId": a.ID})
	got, err := LinkDetailByTx(context.Background(), LinkDetailRequest{TxID: a.ID})
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if got != nil {
		t.Fatalf("解除后不应存在关联")
	}
}

type linkResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func linkPost(t *testing.T, h http.Handler, path string, data any) linkResp {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data, "meta": map[string]any{}})
	req := httptest.NewRequest(http.MethodPost, "/api/v1"+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out linkResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v body=%s", err, rec.Body.String())
	}
	if out.Code != 0 {
		t.Fatalf("%s 失败: %+v", path, out)
	}
	return out
}
