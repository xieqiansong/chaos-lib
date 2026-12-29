package finance

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
	"gorm.io/gorm"
)

func impTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	d := testutil.NewTestDB(t,
		&Account{}, &Installment{}, &Category{}, &Transaction{},
		&Debt{}, &Income{}, &Deposit{}, &Asset{}, &BalanceObserve{},
		&TransactionLink{},
	)
	if err := EnsureDefaultCategories(context.Background()); err != nil {
		t.Fatalf("EnsureDefaultCategories: %v", err)
	}
	return d
}

func impCatID(t *testing.T, d *gorm.DB, kind, name string) int {
	t.Helper()
	var c Category
	if err := d.Where("kind = ? AND name = ?", kind, name).First(&c).Error; err != nil {
		t.Fatalf("查询分类 %s/%s 失败: %v", kind, name, err)
	}
	return c.ID
}

func impTxByTradeNo(t *testing.T, d *gorm.DB, tradeNo string) Transaction {
	t.Helper()
	var tx Transaction
	if err := d.Where("trade_no = ?", tradeNo).First(&tx).Error; err != nil {
		t.Fatalf("查询交易 %s 失败: %v", tradeNo, err)
	}
	return tx
}

func impAccountByName(t *testing.T, d *gorm.DB, name string) Account {
	t.Helper()
	var acc Account
	if err := d.Where("name = ?", name).First(&acc).Error; err != nil {
		t.Fatalf("查询账户 %s 失败: %v", name, err)
	}
	return acc
}

func impDay(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

func TestImportParsedRowsAccountCategoryDedup(t *testing.T) {
	d := impTestDB(t)
	ctx := context.Background()

	// 预先存在的同名账户应被复用
	pre := Account{Name: "微信零钱", Bank: "微信", Type: AccountTypeDebit}
	if err := d.Create(&pre).Error; err != nil {
		t.Fatalf("创建预置账户失败: %v", err)
	}

	dt := time.Date(2024, 1, 2, 10, 30, 0, 0, time.Local)
	rows := []ParsedRow{
		{
			TxDate: impDay(2024, 1, 2), TxDatetime: &dt, Source: SourceWechat,
			RawCategory: "商户消费", Counterpart: "美团", Description: "午餐",
			Amount: -35.5, TradeNo: "IMP001", Direction: DirectionExpense,
			PaymentMethod: "建设银行信用卡(7402)", Status: "支付成功", IsEffective: true,
		},
		{
			// 同一交易单号 → 去重跳过
			TxDate: impDay(2024, 1, 2), Source: SourceWechat,
			RawCategory: "商户消费", Counterpart: "美团", Description: "午餐",
			Amount: -35.5, TradeNo: "IMP001", Direction: DirectionExpense,
			PaymentMethod: "建设银行信用卡(7402)", Status: "支付成功", IsEffective: true,
		},
		{
			TxDate: impDay(2024, 1, 3), Source: SourceAlipay,
			RawCategory: "数码电器", Counterpart: "某店", Description: "手机",
			Amount: -100, TradeNo: "IMP002", Direction: DirectionExpense,
			PaymentMethod: "零钱", Status: "交易成功", IsEffective: true,
		},
		{
			TxDate: impDay(2024, 1, 4), Source: SourceWechat,
			RawCategory: "工资", Counterpart: "公司", Description: "一月工资",
			Amount: 1000, TradeNo: "IMP003", Direction: DirectionIncome,
			PaymentMethod: "零钱", Status: "已存入零钱", IsEffective: true,
		},
		{
			TxDate: impDay(2024, 1, 5), Source: SourceJD,
			RawCategory: "其他", Counterpart: "星巴克", Description: "咖啡",
			Amount: -5, TradeNo: "IMP004", Direction: DirectionExpense,
			PaymentMethod: "微信支付", Status: "交易成功", IsEffective: true,
		},
	}

	res, err := importParsedRows(ctx, rows)
	if err != nil {
		t.Fatalf("importParsedRows: %v", err)
	}
	if res.Total != 5 || res.Imported != 4 || res.Skipped != 1 || res.Ineffective != 0 ||
		res.NeutralSkipped != 0 || res.Errors != 0 {
		t.Fatalf("导入统计不正确: %+v", res)
	}

	// 信用卡账户自动创建
	tx1 := impTxByTradeNo(t, d, "IMP001")
	if tx1.AccountID == nil {
		t.Fatalf("IMP001 应绑定自动创建的信用卡账户")
	}
	var card Account
	if err := d.First(&card, *tx1.AccountID).Error; err != nil {
		t.Fatalf("查询信用卡账户失败: %v", err)
	}
	if card.Name != "建设银行信用卡(7402)" || card.Bank != "建设银行" || card.Type != AccountTypeCredit ||
		card.Last4 != "7402" || card.BillingDay != 1 || card.DueDay != 10 || card.Note != "导入账单自动识别，待挂载到真实账户" {
		t.Errorf("自动创建账户字段不正确: %+v", card)
	}
	if tx1.CategoryID == nil || *tx1.CategoryID != impCatID(t, d, CategoryKindExpense, "餐饮美食") {
		t.Errorf("IMP001 分类应映射为 餐饮美食, got %v", tx1.CategoryID)
	}
	if tx1.Amount != -35.5 || tx1.Direction != DirectionExpense || !tx1.IsEffective ||
		tx1.TxDatetime == nil || tx1.TxDatetime.Hour() != 10 || tx1.TxDatetime.Minute() != 30 {
		t.Errorf("IMP001 交易字段不正确: %+v", tx1)
	}

	// 同义词映射（数码电器 → 日用百货）+ 复用预置的微信零钱账户
	tx2 := impTxByTradeNo(t, d, "IMP002")
	if tx2.CategoryID == nil || *tx2.CategoryID != impCatID(t, d, CategoryKindExpense, "日用百货") {
		t.Errorf("IMP002 分类应映射为 日用百货, got %v", tx2.CategoryID)
	}
	if tx2.AccountID == nil || *tx2.AccountID != pre.ID {
		t.Errorf("IMP002 应复用预置微信零钱账户 %d, got %v", pre.ID, tx2.AccountID)
	}

	// 收入行映射到收入分类（工资 → 工资薪酬），并复用微信零钱账户
	tx3 := impTxByTradeNo(t, d, "IMP003")
	if tx3.CategoryID == nil || *tx3.CategoryID != impCatID(t, d, CategoryKindIncome, "工资薪酬") {
		t.Errorf("IMP003 分类应映射为 工资薪酬, got %v", tx3.CategoryID)
	}
	if tx3.AccountID == nil || *tx3.AccountID != pre.ID {
		t.Errorf("IMP003 应复用微信零钱账户, got %v", tx3.AccountID)
	}
	if tx3.Direction != DirectionIncome || tx3.Amount != 1000 {
		t.Errorf("IMP003 字段不正确: %+v", tx3)
	}

	// 不建卡白名单支付方式：不绑定账户；分类按交易对方关键词（星巴克 → 餐饮美食）
	tx4 := impTxByTradeNo(t, d, "IMP004")
	if tx4.AccountID != nil {
		t.Errorf("IMP004 微信支付不应绑定账户, got %v", *tx4.AccountID)
	}
	if tx4.CategoryID == nil || *tx4.CategoryID != impCatID(t, d, CategoryKindExpense, "餐饮美食") {
		t.Errorf("IMP004 分类应映射为 餐饮美食, got %v", tx4.CategoryID)
	}

	var accCount int64
	if err := d.Model(&Account{}).Count(&accCount).Error; err != nil {
		t.Fatalf("统计账户失败: %v", err)
	}
	if accCount != 2 {
		t.Errorf("账户数量 = %d, want 2（预置微信零钱 + 自动创建信用卡）", accCount)
	}
}

func TestImportParsedRowsAlipayNeutralTransfer(t *testing.T) {
	d := impTestDB(t)
	ctx := context.Background()

	// 预置余额宝 / 支付宝余额账户，验证同名复用与不同名钱包分别维护
	yebPre := Account{Name: "余额宝", Bank: "支付宝", Type: AccountTypeDebit}
	if err := d.Create(&yebPre).Error; err != nil {
		t.Fatalf("创建余额宝账户失败: %v", err)
	}
	alipayBalPre := Account{Name: "支付宝余额", Bank: "支付宝", Type: AccountTypeDebit}
	if err := d.Create(&alipayBalPre).Error; err != nil {
		t.Fatalf("创建支付宝余额账户失败: %v", err)
	}

	rows := []ParsedRow{
		{
			TxDate: impDay(2024, 2, 1), Source: SourceAlipay,
			RawCategory: "投资理财", Counterpart: "余额宝", Description: "余额宝-单次转入",
			Amount: 200, TradeNo: "ALI-T1", Direction: DirectionNeutral,
			PaymentMethod: "工商银行", Status: "交易成功", IsEffective: true,
		},
		{
			TxDate: impDay(2024, 2, 2), Source: SourceAlipay,
			RawCategory: "投资理财", Counterpart: "余额宝", Description: "余额宝-转出到余额",
			Amount: 50, TradeNo: "ALI-T2", Direction: DirectionNeutral,
			PaymentMethod: "", Status: "交易成功", IsEffective: true,
		},
		{
			TxDate: impDay(2024, 2, 3), Source: SourceWechat,
			RawCategory: "零钱提现", Counterpart: "本人", Description: "零钱提现",
			Amount: 100, TradeNo: "WX-T1", Direction: DirectionNeutral,
			PaymentMethod: "工商银行", Status: "已到账", IsEffective: true,
		},
	}

	res, err := importParsedRows(ctx, rows)
	if err != nil {
		t.Fatalf("importParsedRows: %v", err)
	}
	if res.Total != 3 || res.Imported != 3 || res.Skipped != 0 || res.Ineffective != 0 {
		t.Fatalf("导入统计不正确: %+v", res)
	}

	icbc := impAccountByName(t, d, "工商银行")
	yeb := impAccountByName(t, d, "余额宝")
	alipayBal := impAccountByName(t, d, "支付宝余额")
	wxLingqian := impAccountByName(t, d, "微信零钱")

	// 余额宝-单次转入：工商银行 → 余额宝
	t1 := impTxByTradeNo(t, d, "ALI-T1")
	if t1.CategoryID != nil {
		t.Errorf("中性交易不应有分类, got %v", *t1.CategoryID)
	}
	if t1.Direction != DirectionNeutral || t1.Amount != 200 {
		t.Errorf("ALI-T1 字段不正确: %+v", t1)
	}
	if t1.AccountID == nil || *t1.AccountID != icbc.ID {
		t.Errorf("ALI-T1 转出账户应为工商银行 %d, got %v", icbc.ID, t1.AccountID)
	}
	if t1.TransferToAccountID == nil || *t1.TransferToAccountID != yeb.ID {
		t.Errorf("ALI-T1 转入账户应为余额宝 %d, got %v", yeb.ID, t1.TransferToAccountID)
	}

	// 余额宝-转出到余额：余额宝 → 支付宝余额
	t2 := impTxByTradeNo(t, d, "ALI-T2")
	if t2.AccountID == nil || *t2.AccountID != yeb.ID {
		t.Errorf("ALI-T2 转出账户应为余额宝 %d, got %v", yeb.ID, t2.AccountID)
	}
	if t2.TransferToAccountID == nil || *t2.TransferToAccountID != alipayBal.ID {
		t.Errorf("ALI-T2 转入账户应为支付宝余额 %d, got %v", alipayBal.ID, t2.TransferToAccountID)
	}

	// 微信零钱提现：微信零钱 → 工商银行（已有同名账户）
	t3 := impTxByTradeNo(t, d, "WX-T1")
	if t3.AccountID == nil || *t3.AccountID != wxLingqian.ID {
		t.Errorf("WX-T1 转出账户应为微信零钱 %d, got %v", wxLingqian.ID, t3.AccountID)
	}
	if t3.TransferToAccountID == nil || *t3.TransferToAccountID != icbc.ID {
		t.Errorf("WX-T1 转入账户应为工商银行 %d, got %v", icbc.ID, t3.TransferToAccountID)
	}
	if wxLingqian.Bank != "微信" || wxLingqian.Type != AccountTypeDebit {
		t.Errorf("微信零钱账户字段不正确: %+v", wxLingqian)
	}

	// 工商银行应复用已有账户，不重复创建
	var icbcCount int64
	if err := d.Model(&Account{}).Where("name = ?", "工商银行").Count(&icbcCount).Error; err != nil {
		t.Fatalf("统计工商银行账户失败: %v", err)
	}
	if icbcCount != 1 {
		t.Errorf("工商银行账户数量 = %d, want 1", icbcCount)
	}
}

func TestImportParsedRowsWechatTransfers(t *testing.T) {
	d := impTestDB(t)
	ctx := context.Background()

	// 预置微信零钱 / 零钱通账户（两者同为银行"微信"+借记卡，未预置时按 bank+type 会合并复用）
	lingqianPre := Account{Name: "微信零钱", Bank: "微信", Type: AccountTypeDebit}
	if err := d.Create(&lingqianPre).Error; err != nil {
		t.Fatalf("创建微信零钱账户失败: %v", err)
	}
	lingqiantongPre := Account{Name: "微信零钱通", Bank: "微信", Type: AccountTypeDebit}
	if err := d.Create(&lingqiantongPre).Error; err != nil {
		t.Fatalf("创建微信零钱通账户失败: %v", err)
	}

	rows := []ParsedRow{
		{
			TxDate: impDay(2024, 5, 1), Source: SourceWechat,
			RawCategory: "转入零钱通-来自零钱", Counterpart: "本人", Description: "转入零钱通-来自零钱",
			Amount: 100, TradeNo: "WXT1", Direction: DirectionNeutral,
			PaymentMethod: "零钱", Status: "已转入零钱通", IsEffective: true,
		},
		{
			TxDate: impDay(2024, 5, 2), Source: SourceWechat,
			RawCategory: "零钱通转出-到工商银行", Counterpart: "本人", Description: "零钱通转出-到工商银行",
			Amount: 50, TradeNo: "WXT2", Direction: DirectionNeutral,
			PaymentMethod: "", Status: "已到账", IsEffective: true,
		},
		{
			TxDate: impDay(2024, 5, 3), Source: SourceWechat,
			RawCategory: "零钱充值", Counterpart: "本人", Description: "零钱充值",
			Amount: 200, TradeNo: "WXT3", Direction: DirectionNeutral,
			PaymentMethod: "建设银行储蓄卡(1234)", Status: "已充值", IsEffective: true,
		},
	}
	res, err := importParsedRows(ctx, rows)
	if err != nil {
		t.Fatalf("importParsedRows: %v", err)
	}
	if res.Imported != 3 {
		t.Fatalf("导入数量不正确: %+v", res)
	}

	lingqian := impAccountByName(t, d, "微信零钱")
	lingqiantong := impAccountByName(t, d, "微信零钱通")
	icbc := impAccountByName(t, d, "工商银行")
	card := impAccountByName(t, d, "建设银行储蓄卡(1234)")
	if card.Bank != "建设银行" || card.Type != AccountTypeDebit || card.Last4 != "1234" {
		t.Errorf("储蓄卡账户字段不正确: %+v", card)
	}

	t1 := impTxByTradeNo(t, d, "WXT1")
	if t1.AccountID == nil || *t1.AccountID != lingqian.ID ||
		t1.TransferToAccountID == nil || *t1.TransferToAccountID != lingqiantong.ID {
		t.Errorf("WXT1 划转账户不正确: from=%v to=%v", t1.AccountID, t1.TransferToAccountID)
	}
	t2 := impTxByTradeNo(t, d, "WXT2")
	if t2.AccountID == nil || *t2.AccountID != lingqiantong.ID ||
		t2.TransferToAccountID == nil || *t2.TransferToAccountID != icbc.ID {
		t.Errorf("WXT2 划转账户不正确: from=%v to=%v", t2.AccountID, t2.TransferToAccountID)
	}
	t3 := impTxByTradeNo(t, d, "WXT3")
	if t3.AccountID == nil || *t3.AccountID != card.ID ||
		t3.TransferToAccountID == nil || *t3.TransferToAccountID != lingqian.ID {
		t.Errorf("WXT3 划转账户不正确: from=%v to=%v", t3.AccountID, t3.TransferToAccountID)
	}
}

func TestImportParsedRowsRefundEffectiveness(t *testing.T) {
	d := impTestDB(t)
	ctx := context.Background()

	rows := []ParsedRow{
		{
			TxDate: impDay(2024, 3, 1), Source: SourceAlipay,
			RawCategory: "日用百货", Counterpart: "某店", Description: "购物",
			Amount: -50, TradeNo: "ALIORIG", Direction: DirectionExpense,
			Status: "交易关闭", PaymentMethod: "账户余额", IsEffective: false,
		},
		{
			TxDate: impDay(2024, 3, 2), Source: SourceAlipay,
			RawCategory: "退款", Counterpart: "某店", Description: "退款-购物",
			Amount: 50, TradeNo: "ALIORIG_REFUND", Direction: DirectionIncome,
			Status: "退款成功", PaymentMethod: "账户余额", IsEffective: true,
		},
		{
			TxDate: impDay(2024, 3, 3), Source: SourceAlipay,
			RawCategory: "退款", Counterpart: "某店", Description: "退款-其他",
			Amount: 20, TradeNo: "OTHER_REFUND", Direction: DirectionIncome,
			Status: "退款成功", PaymentMethod: "账户余额", IsEffective: true,
		},
		{
			TxDate: impDay(2024, 3, 4), Source: SourceWechat,
			RawCategory: "商户消费", Counterpart: "美团", Description: "午餐",
			Amount: -30, TradeNo: "WXORIG", Direction: DirectionExpense,
			Status: "支付成功", PaymentMethod: "零钱", IsEffective: true,
		},
		{
			TxDate: impDay(2024, 3, 5), Source: SourceWechat,
			RawCategory: "商户消费", Counterpart: "美团", Description: "退款",
			Amount: 30, TradeNo: "WXORIG_1", Direction: DirectionIncome,
			Status: "已退款", PaymentMethod: "零钱", IsEffective: true,
		},
	}

	res, err := importParsedRows(ctx, rows)
	if err != nil {
		t.Fatalf("importParsedRows: %v", err)
	}
	if res.Imported != 5 {
		t.Fatalf("导入数量不正确: %+v", res)
	}
	// 原交易本身不生效 1 条 + 退款联动不生效 1 条
	if res.Ineffective != 2 {
		t.Errorf("Ineffective = %d, want 2", res.Ineffective)
	}

	if got := impTxByTradeNo(t, d, "ALIORIG_REFUND"); got.IsEffective {
		t.Errorf("原交易不生效时，退款行应标记为不生效")
	}
	if got := impTxByTradeNo(t, d, "OTHER_REFUND"); !got.IsEffective {
		t.Errorf("找不到原交易的退款行应保持生效")
	}
	if got := impTxByTradeNo(t, d, "WXORIG_1"); !got.IsEffective {
		t.Errorf("原交易生效时，退款行应保持生效")
	}
}

func TestImportParsedRowsQQRefundAndOtherPayment(t *testing.T) {
	d := impTestDB(t)
	ctx := context.Background()

	content := impCSV(
		"交易时间,交易类型,交易对方,商品,收/支,金额(元),支付方式,当前状态,交易单号,商户单号,备注",
		"2024-04-01 09:00:00,提现,工商银行,提现,支出,100.00,工商银行,交易成功,QQIMP000,MQ000,",
		"2024-04-02 10:00:00,商户消费,美团,午餐,支出,100.00,,交易成功有退款20.5元,QQIMP001,MQ001,/",
		"2024-04-06 10:00:00,商户消费,某店,购物,支出,12.00,其他,交易成功,QQIMP002,MQ002,",
		"2024-04-07 10:00:00,商户消费,美团,午餐,支出,30.00,QQ钱包余额,交易成功,QQIMP003,MQ003,",
	)
	rows, err := parseCSV(content, SourceQQ)
	if err != nil {
		t.Fatalf("parseCSV qq: %v", err)
	}

	res, err := importParsedRows(ctx, rows)
	if err != nil {
		t.Fatalf("importParsedRows: %v", err)
	}
	if res.Total != 4 || res.Imported != 4 || res.Ineffective != 0 {
		t.Fatalf("导入统计不正确: %+v", res)
	}

	qqBalance := impAccountByName(t, d, "QQ钱包余额")
	icbc := impAccountByName(t, d, "工商银行")

	// 提现：中性划转 QQ钱包余额 → 工商银行
	t0 := impTxByTradeNo(t, d, "QQIMP000")
	if t0.Direction != DirectionNeutral || t0.CategoryID != nil || t0.Amount != 100 {
		t.Errorf("QQIMP000 字段不正确: %+v", t0)
	}
	if t0.AccountID == nil || *t0.AccountID != qqBalance.ID ||
		t0.TransferToAccountID == nil || *t0.TransferToAccountID != icbc.ID {
		t.Errorf("QQIMP000 划转账户不正确: from=%v to=%v", t0.AccountID, t0.TransferToAccountID)
	}

	// 部分退款：金额扣减 + 备注追加
	t1 := impTxByTradeNo(t, d, "QQIMP001")
	if t1.Amount != -79.5 || t1.Note != "已退款20.50元" {
		t.Errorf("QQ 部分退款金额 / 备注不正确: amount=%v note=%q", t1.Amount, t1.Note)
	}
	if t1.AccountID == nil || *t1.AccountID != qqBalance.ID {
		t.Errorf("QQIMP001 应绑定 QQ钱包余额账户, got %v", t1.AccountID)
	}
	if t1.CategoryID == nil || *t1.CategoryID != impCatID(t, d, CategoryKindExpense, "餐饮美食") {
		t.Errorf("QQIMP001 分类应映射为 餐饮美食, got %v", t1.CategoryID)
	}

	// 支付方式"其他"不绑定账户
	t2 := impTxByTradeNo(t, d, "QQIMP002")
	if t2.AccountID != nil {
		t.Errorf("QQ 支付方式其他不应绑定账户, got %v", *t2.AccountID)
	}
	if t2.Direction != DirectionExpense || t2.Amount != -12 {
		t.Errorf("QQIMP002 字段不正确: %+v", t2)
	}

	// 显式 QQ钱包余额复用已有账户
	t3 := impTxByTradeNo(t, d, "QQIMP003")
	if t3.AccountID == nil || *t3.AccountID != qqBalance.ID {
		t.Errorf("QQIMP003 应复用 QQ钱包余额账户, got %v", t3.AccountID)
	}

	var accCount int64
	if err := d.Model(&Account{}).Count(&accCount).Error; err != nil {
		t.Fatalf("统计账户失败: %v", err)
	}
	if accCount != 2 {
		t.Errorf("账户数量 = %d, want 2（QQ钱包余额 + 工商银行）", accCount)
	}
}

type impFile struct {
	name    string
	content []byte
}

func impMultipartBody(t *testing.T, fields map[string]string, files map[string][]impFile) (string, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatalf("write field %s: %v", k, err)
		}
	}
	for field, list := range files {
		for _, f := range list {
			part, err := w.CreateFormFile(field, f.name)
			if err != nil {
				t.Fatalf("create form file: %v", err)
			}
			if _, err := part.Write(f.content); err != nil {
				t.Fatalf("write form file: %v", err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return w.FormDataContentType(), &buf
}

func impPost(t *testing.T, h http.Handler, path, contentType string, body *bytes.Buffer) impHTTPResp {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out impHTTPResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return out
}

type impHTTPResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func impTestRouter() http.Handler {
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)
	return r
}

func TestImportHTTPImportBill(t *testing.T) {
	impTestDB(t)
	r := impTestRouter()

	csvContent := impCSV(
		"交易时间,交易类型,交易对方,商品,收/支,金额(元),支付方式,当前状态,交易单号,商户单号,备注",
		"2024-01-02 10:30:00,商户消费,美团,午餐,支出,¥35.50,零钱,支付成功,HTTP001,M001,/",
	)
	ct, body := impMultipartBody(t, map[string]string{"source": "微信"}, map[string][]impFile{
		"file": {{name: "wechat.csv", content: csvContent}},
	})
	resp := impPost(t, r, "/api/v1/finance-import/importBill", ct, body)
	if resp.Code != 0 {
		t.Fatalf("importBill 失败: %+v", resp)
	}
	var result ImportResult
	if err := json.Unmarshal(resp.Data, &result); err != nil {
		t.Fatalf("decode ImportResult: %v", err)
	}
	if result.Source != SourceWechat || result.Total != 1 || result.Imported != 1 {
		t.Errorf("importBill 结果不正确: %+v", result)
	}
	if result.Skipped != 0 || result.Ineffective != 0 {
		t.Errorf("importBill 统计不正确: %+v", result)
	}

	// 非法 source → 40001
	ct2, body2 := impMultipartBody(t, map[string]string{"source": "银行"}, map[string][]impFile{
		"file": {{name: "wechat.csv", content: csvContent}},
	})
	bad := impPost(t, r, "/api/v1/finance-import/importBill", ct2, body2)
	if bad.Code != 40001 || !strings.Contains(bad.Message, "source 必须是") {
		t.Errorf("非法 source 响应不正确: %+v", bad)
	}

	// 空文件 → 40001 文件为空
	ct3, body3 := impMultipartBody(t, nil, map[string][]impFile{
		"file": {{name: "empty.csv", content: nil}},
	})
	empty := impPost(t, r, "/api/v1/finance-import/importBill", ct3, body3)
	if empty.Code != 40001 || !strings.Contains(empty.Message, "文件为空") {
		t.Errorf("空文件响应不正确: %+v", empty)
	}
}

func TestImportHTTPImportBillsBatch(t *testing.T) {
	impTestDB(t)
	r := impTestRouter()

	validA := impCSV(
		"交易时间,交易类型,交易对方,商品,收/支,金额(元),支付方式,当前状态,交易单号,商户单号,备注",
		"2024-01-02 10:30:00,商户消费,美团,午餐,支出,¥35.50,零钱,支付成功,BATCH001,M001,/",
	)
	validB := impCSV(
		"交易时间,交易类型,交易对方,商品,收/支,金额(元),支付方式,当前状态,交易单号,商户单号,备注",
		"2024-01-03 10:30:00,商户消费,饿了么,晚餐,支出,20.00,零钱,支付成功,BATCH002,M002,",
	)
	ct, body := impMultipartBody(t, map[string]string{"source": "微信"}, map[string][]impFile{
		"files": {
			{name: "a.csv", content: validA},
			{name: "b.csv", content: validB},
			{name: "bad.csv", content: []byte("not a bill")},
		},
	})
	resp := impPost(t, r, "/api/v1/finance-import/importBills", ct, body)
	if resp.Code != 0 {
		t.Fatalf("importBills 失败: %+v", resp)
	}
	var result ImportBatchResult
	if err := json.Unmarshal(resp.Data, &result); err != nil {
		t.Fatalf("decode ImportBatchResult: %v", err)
	}
	if result.Total != 2 || result.Imported != 2 || result.Failed != 1 || len(result.Files) != 3 {
		t.Errorf("批量导入汇总不正确: %+v", result)
	}
	if result.Files[2].Ok || result.Files[2].Error == "" {
		t.Errorf("失败文件结果不正确: %+v", result.Files[2])
	}
	if !result.Files[0].Ok || result.Files[0].Imported != 1 || result.Files[0].Source != SourceWechat {
		t.Errorf("成功文件结果不正确: %+v", result.Files[0])
	}
}

// TestImportWalletAccountsFromBills 回归：从空库导入微信 + 支付宝账单，
// 应自动创建并区分四类钱包账户（微信零钱 / 微信零钱通 / 支付宝余额 / 余额宝）。
func TestImportWalletAccountsFromBills(t *testing.T) {
	d := impTestDB(t)
	ctx := context.Background()

	wechatBill := impCSV(
		"微信支付账单明细列表,,,,,,,,,",
		"交易时间,交易类型,交易对方,商品,收/支,金额(元),支付方式,当前状态,交易单号,商户单号,备注",
		// 支出走零钱 → 微信零钱
		"2026-11-01 10:00:00,商户消费,美团外卖,午餐,支出,25.00,零钱,支付成功,WALLET001,M001,/",
		// 中性：零钱转入零钱通 → 微信零钱 → 微信零钱通
		"2026-11-02 11:00:00,转入零钱通-来自零钱,本人,转入零钱通-来自零钱,/,100.00,零钱,已转入零钱通,WALLET002,M002,/",
		// 收入支付方式为 / 且状态已存入零钱 → 微信零钱；已转入零钱通 → 零钱通
		"2026-11-03 12:00:00,微信红包,张三,红包,收入,50.00,/,已存入零钱,WALLET003,M003,/",
		"2026-11-04 12:00:00,微信红包,李四,红包,收入,8.00,/,已转入零钱通,WALLET004,M004,/",
	)
	if _, err := importOne(ctx, wechatBill, "微信账单.csv", SourceWechat); err != nil {
		t.Fatalf("导入微信账单失败: %v", err)
	}

	alipayBill := impCSV(
		"支付宝交易记录明细查询",
		"交易时间,交易分类,交易对方,对方账号,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号,商家订单号,备注",
		// 支出，收/付款方式为 / → 账户余额 → 支付宝余额
		"2026-11-01 10:00:00,餐饮美食,肯德基,KFC,午餐,支出,30.00,/,交易成功,WALLET101,A101,/",
		// 不计收支：收益发放 → 余额宝
		"2026-11-02 11:00:00,投资理财,余额宝,余额宝,收益发放,不计收支,5.00,余额宝,交易成功,WALLET102,A102,/",
		// 收入显式 账户余额 → 支付宝余额
		"2026-11-03 12:00:00,转账,张三,zhangsan,转账,收入,50.00,账户余额,交易成功,WALLET103,A103,/",
	)
	if _, err := importOne(ctx, alipayBill, "支付宝账单.csv", SourceAlipay); err != nil {
		t.Fatalf("导入支付宝账单失败: %v", err)
	}

	// 四类钱包账户应全部自动创建，且银行 / 类型正确
	var accounts []Account
	if err := d.Find(&accounts).Error; err != nil {
		t.Fatalf("查询账户失败: %v", err)
	}
	byName := map[string]Account{}
	for _, a := range accounts {
		byName[a.Name] = a
	}
	for name, bank := range map[string]string{
		"微信零钱":  "微信",
		"微信零钱通": "微信",
		"支付宝余额": "支付宝",
		"余额宝":   "支付宝",
	} {
		acc, ok := byName[name]
		if !ok {
			names := make([]string, 0, len(accounts))
			for _, a := range accounts {
				names = append(names, a.Name)
			}
			t.Errorf("账户 %s 未自动创建（现有: %v）", name, strings.Join(names, ", "))
			continue
		}
		if acc.Bank != bank || acc.Type != AccountTypeDebit {
			t.Errorf("账户 %s 字段不正确: bank=%q type=%q", name, acc.Bank, acc.Type)
		}
	}

	// 绑定关系抽查：零钱支出 → 微信零钱；转入零钱通的收入 → 零钱通；收益发放 → 转入余额宝
	tx1 := impTxByTradeNo(t, d, "WALLET001")
	if tx1.AccountID == nil || *tx1.AccountID != byName["微信零钱"].ID {
		t.Errorf("WALLET001 应绑定微信零钱, got %v", tx1.AccountID)
	}
	tx4 := impTxByTradeNo(t, d, "WALLET004")
	if tx4.AccountID == nil || *tx4.AccountID != byName["微信零钱通"].ID {
		t.Errorf("WALLET004（已转入零钱通）应绑定微信零钱通, got %v", tx4.AccountID)
	}
	tx102 := impTxByTradeNo(t, d, "WALLET102")
	if tx102.TransferToAccountID == nil || *tx102.TransferToAccountID != byName["余额宝"].ID {
		t.Errorf("WALLET102 收益发放应转入余额宝, got %v", tx102.TransferToAccountID)
	}
}

// TestImportCMBChaobaoTransfer 招行朝朝宝（类似余额宝）与储蓄卡互转记为内部划转，
// 自动创建「朝朝宝」账户，不污染收支分类。
func TestImportCMBChaobaoTransfer(t *testing.T) {
	d := impTestDB(t)
	ctx := context.Background()

	card := Account{Name: "招商银行储蓄卡", Bank: "招商银行", Kind: AccountKindReal, Type: AccountTypeDebit, Last4: "1359"}
	if err := d.Create(&card).Error; err != nil {
		t.Fatalf("创建招行真实账户失败: %v", err)
	}
	prev := importBankAccountID
	importBankAccountID = &card.ID
	defer func() { importBankAccountID = prev }()

	rows := []ParsedRow{
		{
			TxDate: impDay(2026, 11, 6), Source: SourceCMB, RawCategory: "朝朝宝转入",
			Counterpart: "招银理财有限责任公司", Description: "朝朝宝转入",
			Amount: 3000, Direction: DirectionNeutral, TradeNo: "CMB_CB_IN", IsEffective: true,
		},
		{
			TxDate: impDay(2026, 11, 6), Source: SourceCMB, RawCategory: "朝朝宝转出",
			Counterpart: "待清算电子汇差-代销理财快赎投资", Description: "朝朝宝转出",
			Amount: 5, Direction: DirectionNeutral, TradeNo: "CMB_CB_OUT", IsEffective: true,
		},
	}
	res, err := importParsedRows(ctx, rows)
	if err != nil {
		t.Fatalf("importParsedRows: %v", err)
	}
	if res.Imported != 2 {
		t.Fatalf("导入统计不正确: %+v", res)
	}

	cb := impAccountByName(t, d, "朝朝宝")
	if cb.Kind != AccountKindImported || cb.Bank != "招商银行" || cb.Type != AccountTypeDebit || cb.Source != SourceCMB {
		t.Errorf("朝朝宝账户字段不正确: %+v", cb)
	}

	inTx := impTxByTradeNo(t, d, "CMB_CB_IN")
	if inTx.Direction != DirectionNeutral || inTx.CategoryID != nil ||
		inTx.AccountID == nil || *inTx.AccountID != card.ID ||
		inTx.TransferToAccountID == nil || *inTx.TransferToAccountID != cb.ID {
		t.Errorf("朝朝宝转入应记为 储蓄卡 → 朝朝宝 中性划转: %+v", inTx)
	}
	outTx := impTxByTradeNo(t, d, "CMB_CB_OUT")
	if outTx.Direction != DirectionNeutral || outTx.CategoryID != nil ||
		outTx.AccountID == nil || *outTx.AccountID != cb.ID ||
		outTx.TransferToAccountID == nil || *outTx.TransferToAccountID != card.ID {
		t.Errorf("朝朝宝转出应记为 朝朝宝 → 储蓄卡 中性划转: %+v", outTx)
	}

	var txs []*Transaction
	if err := d.Find(&txs).Error; err != nil {
		t.Fatalf("查询交易失败: %v", err)
	}
	cardStats := resFlowStatsForAccount(card.ID, txs, nil, nil)
	if cardStats.TransferOut != 3000 || cardStats.TransferIn != 5 || cardStats.Net() != -2995 || cardStats.Expense != 0 || cardStats.Income != 0 {
		t.Errorf("储蓄卡净流不正确: %+v", cardStats)
	}
	cbStats := resFlowStatsForAccount(cb.ID, txs, nil, nil)
	if cbStats.TransferIn != 3000 || cbStats.TransferOut != 5 || cbStats.Net() != 2995 {
		t.Errorf("朝朝宝净流不正确: %+v", cbStats)
	}
}
