package finance

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
	"time"

	"chaos-go/internal/framework/crud"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func impCSV(lines ...string) []byte {
	return []byte(strings.Join(lines, "\n"))
}

func impCat(id int, name, kind string) Category {
	return Category{BaseModel: crud.BaseModel{ID: id}, Name: name, Kind: kind}
}

func TestImportParsePaymentMethod(t *testing.T) {
	cases := []struct {
		in     string
		nilOut bool
		bank   string
		typ    string
		last4  string
		name   string
	}{
		{"", true, "", "", "", ""},
		{"/", true, "", "", "", ""},
		{"零钱", false, "微信", AccountTypeDebit, "", "微信零钱"},
		{"零钱通", false, "微信", AccountTypeDebit, "", "微信零钱通"},
		{"QQ钱包余额", false, "QQ", AccountTypeDebit, "", "QQ钱包余额"},
		{"QQ钱包", false, "QQ", AccountTypeDebit, "", "QQ钱包余额"},
		{"QQ余额", false, "QQ", AccountTypeDebit, "", "QQ钱包余额"},
		{"工商银行", false, "工商银行", AccountTypeDebit, "", "工商银行"},
		{"中国工商银行", false, "工商银行", AccountTypeDebit, "", "中国工商银行"},
		{"中国银行", false, "中国银行", AccountTypeDebit, "", "中国银行"},
		{"中国邮政储蓄银行", false, "邮政储蓄银行", AccountTypeDebit, "", "中国邮政储蓄银行"},
		{"账户余额", false, "支付宝", AccountTypeDebit, "", "支付宝余额"},
		{"账户余额(个人余额)", false, "支付宝", AccountTypeDebit, "", "支付宝余额"},
		{"余额", false, "支付宝", AccountTypeDebit, "", "支付宝余额"},
		{"余额宝", false, "支付宝", AccountTypeDebit, "", "余额宝"},
		{"支付宝花呗", false, "支付宝", AccountTypeCredit, "", "支付宝花呗"},
		{"哈啰骑行卡", true, "", "", "", ""},
		{"微信支付", true, "", "", "", ""},
		{"余额支付", false, "未知", AccountTypeDebit, "", "余额支付"},
		{"京东白条", true, "", "", "", ""},
		{"E卡", true, "", "", "", ""},
		{"数字人民币-农业银行钱包(1234)", false, "农业银行", AccountTypeDebit, "1234", "农业银行数字人民币钱包(1234)"},
		{"浦发银行信用卡(6607)", false, "浦发银行", AccountTypeCredit, "6607", "浦发银行信用卡(6607)"},
		{"建设银行储蓄卡(1234)", false, "建设银行", AccountTypeDebit, "1234", "建设银行储蓄卡(1234)"},
		{"某奇怪支付", false, "未知", AccountTypeDebit, "", "某奇怪支付"},
	}
	for _, c := range cases {
		got := importParsePaymentMethod(c.in)
		if c.nilOut {
			if got != nil {
				t.Errorf("importParsePaymentMethod(%q) = %+v, want nil", c.in, got)
			}
			continue
		}
		if got == nil {
			t.Errorf("importParsePaymentMethod(%q) = nil, want %+v", c.in, c)
			continue
		}
		if got.Bank != c.bank || got.Type != c.typ || got.Last4 != c.last4 || got.Name != c.name {
			t.Errorf("importParsePaymentMethod(%q) = %+v, want bank=%s type=%s last4=%s name=%s",
				c.in, got, c.bank, c.typ, c.last4, c.name)
		}
	}
}

func TestImportParseAmount(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"¥1,234.56", 1234.56},
		{"-12.3", -12.3},
		{"+5.5元", 5.5},
		{"1，234.5", 1234.5},
		{"-¥99.90", -99.9},
		{"abc", 0},
		{"", 0},
		{"100", 100},
	}
	for _, c := range cases {
		if got := importParseAmount(c.in); got != c.want {
			t.Errorf("importParseAmount(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestImportParseDateTime(t *testing.T) {
	layout := "2006-01-02 15:04:05"
	cases := []struct {
		in   string
		want string // "" 表示 nil
	}{
		{"2024-01-02 10:30:00", "2024-01-02 10:30:00"},
		{"2024/01/02 10:30", "2024-01-02 10:30:00"},
		{"2024-01-02", "2024-01-02 00:00:00"},
		{"2024.01.02", "2024-01-02 00:00:00"},
		{"45292", "2024-01-01 00:00:00"},
		{"45292.5", "2024-01-01 12:00:00"},
		{"10000", ""},
		{"", ""},
		{"garbage", ""},
	}
	for _, c := range cases {
		got := importParseDateTime(c.in)
		if c.want == "" {
			if got != nil {
				t.Errorf("importParseDateTime(%q) = %v, want nil", c.in, got)
			}
			continue
		}
		if got == nil {
			t.Errorf("importParseDateTime(%q) = nil, want %s", c.in, c.want)
			continue
		}
		if s := got.Format(layout); s != c.want {
			t.Errorf("importParseDateTime(%q) = %s, want %s", c.in, s, c.want)
		}
	}
	// importParseDate 截断到零点
	d := importParseDate("2024-01-02 10:30:00")
	if d == nil || formatDateStr(d) != "2024-01-02" || d.Hour() != 0 {
		t.Errorf("importParseDate = %v", d)
	}
}

func TestImportIsStatusEffective(t *testing.T) {
	for _, s := range []string{"", "交易成功", "支付成功", "已存入零钱"} {
		if !importIsStatusEffective(s) {
			t.Errorf("status %q 应为生效", s)
		}
	}
	for _, s := range []string{"交易关闭", "支付失败", "已撤销", "资金冻结", "退款关闭"} {
		if importIsStatusEffective(s) {
			t.Errorf("status %q 应为不生效", s)
		}
	}
}

func TestImportDetectSource(t *testing.T) {
	cases := []struct {
		content  string
		filename string
		fallback string
		want     string
	}{
		{"", "QQ钱包账单.csv", "微信", SourceQQ},
		{"", "微信支付账单.xlsx", "京东", SourceWechat},
		{"", "alipay_record.csv", "微信", SourceAlipay},
		{"", "jd_bill.csv", "微信", SourceJD},
		{"QQ钱包账单明细", "bill.csv", "微信", SourceQQ},
		{"微信支付账单明细", "bill.csv", "京东", SourceWechat},
		{"支付宝交易记录明细", "bill.csv", "微信", SourceAlipay},
		{"京东交易记录", "bill.csv", "微信", SourceJD},
		{"未知内容", "bill.csv", "京东", SourceJD},
		{"", "招商银行交易流水(申请时间2026年12月25日17时19分59秒).xlsx", "微信", SourceCMB},
		{"", "成都农村商业银行(20260101-20261224).xlsx", "微信", SourceCDRCB},
	}
	for _, c := range cases {
		if got := detectSource([]byte(c.content), c.filename, c.fallback); got != c.want {
			t.Errorf("detectSource(%q, %q, %q) = %q, want %q", c.content, c.filename, c.fallback, got, c.want)
		}
	}
}

func TestImportParseCSVWechat(t *testing.T) {
	content := impCSV(
		"交易时间,交易类型,交易对方,商品,收/支,金额(元),支付方式,当前状态,交易单号,商户单号,备注",
		"2024-01-02 10:30:00,商户消费,美团,午餐,支出,¥35.50,零钱,支付成功,WX001,M001,/",
		"2024-01-03 09:00:00,转账,张三,转账,收入,100.00,/,已存入零钱,WX002,M002,备注X",
		"2024-01-04 09:00:00,亲属卡交易,宝宝妹,/,支出,20.00,零钱,支付成功,WX003,M003,",
		"2024-01-05 09:00:00,转入零钱通-来自零钱,本人,转入,/,500.00,零钱,已转入零钱通,WX004,M004,",
		"2024-01-06 09:00:00,转账,李四,转入,收入,10.00,/,已转入零钱通,WX005,M005,",
	)
	rows, err := parseCSV(content, SourceWechat)
	if err != nil {
		t.Fatalf("parseCSV wechat error: %v", err)
	}
	if len(rows) != 5 {
		t.Fatalf("微信行数 = %d, want 5: %+v", len(rows), rows)
	}

	r := rows[0]
	if r.Source != SourceWechat || r.RawCategory != "商户消费" || r.Counterpart != "美团" ||
		r.Description != "午餐" || r.Direction != DirectionExpense || r.Amount != -35.5 ||
		r.PaymentMethod != "零钱" || r.TradeNo != "WX001" || r.MerchantNo != "M001" ||
		r.Note != "" || !r.IsEffective || formatDateStr(&r.TxDate) != "2024-01-02" {
		t.Errorf("微信第 1 行不符合预期: %+v", r)
	}
	if r.TxDatetime == nil || r.TxDatetime.Format("2006-01-02 15:04:05") != "2024-01-02 10:30:00" {
		t.Errorf("微信第 1 行 TxDatetime 不正确: %v", r.TxDatetime)
	}

	r = rows[1]
	if r.Direction != DirectionIncome || r.Amount != 100 || r.PaymentMethod != "零钱" || r.Note != "备注X" || r.Description != "转账" {
		t.Errorf("微信收入行不符合预期: %+v", r)
	}

	r = rows[2]
	if r.Description != "[亲属卡] 宝宝妹" || r.Amount != -20 || r.Direction != DirectionExpense {
		t.Errorf("微信亲属卡行不符合预期: %+v", r)
	}

	r = rows[3]
	if r.Direction != DirectionNeutral || r.Amount != 500 {
		t.Errorf("微信中性行不符合预期: %+v", r)
	}

	r = rows[4]
	if r.Direction != DirectionIncome || r.PaymentMethod != "零钱通" {
		t.Errorf("微信已转入零钱通行不符合预期: %+v", r)
	}
}

func TestImportParseCSVAlipay(t *testing.T) {
	content := impCSV(
		"交易时间,交易分类,交易对方,对方账号,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号,商家订单号,备注",
		"2024-02-01 12:00:00,餐饮美食,肯德基,kfc@x,汉堡,支出,¥30.00,浦发银行信用卡(6607)&支付宝立减,交易成功,ALI001,MA001,",
		"2024-02-02 08:00:00,投资理财,余额宝,me@x,余额宝-单次转入,不计收支,50.00,,交易成功,ALI002,MA002,--",
		"2024-02-03 09:00:00,数码电器,某店,shop@x,手机,支出,100.00,浦发银行信用卡分期(6607) 3期,交易成功,ALI003,MA003,",
		"2024-02-04 09:00:00,交通出行,滴滴,dd@x,打车,收入,10.00,/,交易关闭,ALI004,MA004,备注",
		"2024-02-05 09:00:00,餐饮美食,店,shop@x,饭,支出,5.00,工商银行储蓄卡分期(1234) 6期,交易成功,ALI005,MA005,",
	)
	rows, err := parseCSV(content, SourceAlipay)
	if err != nil {
		t.Fatalf("parseCSV alipay error: %v", err)
	}
	if len(rows) != 5 {
		t.Fatalf("支付宝行数 = %d, want 5: %+v", len(rows), rows)
	}

	r := rows[0]
	if r.Direction != DirectionExpense || r.Amount != -30 || r.PaymentMethod != "浦发银行信用卡(6607)" ||
		r.RawCategory != "餐饮美食" || r.Description != "汉堡" || r.TradeNo != "ALI001" ||
		r.MerchantNo != "MA001" || !r.IsEffective {
		t.Errorf("支付宝第 1 行不符合预期: %+v", r)
	}

	r = rows[1]
	if r.Direction != DirectionNeutral || r.Amount != 50 || r.PaymentMethod != "" ||
		r.Description != "余额宝-单次转入" || r.Note != "" || !r.IsEffective {
		t.Errorf("支付宝不计收支行不符合预期: %+v", r)
	}

	r = rows[2]
	if r.Direction != DirectionExpense || r.Amount != -100 || r.PaymentMethod != "浦发银行信用卡(6607)" {
		t.Errorf("支付宝信用卡分期行不符合预期: %+v", r)
	}

	r = rows[3]
	if r.Direction != DirectionIncome || r.Amount != 10 || r.PaymentMethod != "账户余额" ||
		r.IsEffective || r.Note != "备注" {
		t.Errorf("支付宝关闭收入行不符合预期: %+v", r)
	}

	r = rows[4]
	if r.Direction != DirectionExpense || r.Amount != -5 || r.PaymentMethod != "工商银行储蓄卡(1234)" {
		t.Errorf("支付宝储蓄卡分期行不符合预期: %+v", r)
	}
}

func TestImportParseCSVJD(t *testing.T) {
	content := impCSV(
		"交易时间,交易对方,商品,金额,交易类型,交易单号,商户单号,备注,收/支,支付方式,交易状态",
		"2024-03-01 10:00:00,京东商城,手机,¥99.00,购物,JD001,MJ001,,支出,京东白条,交易成功",
		"2024-03-02 10:00:00,余额宝,收益发放,1.23,理财,JD002,MJ002,,不计收支,余额宝,交易成功",
		"2024-03-03 10:00:00,某商户,其他,0.00,其他,JD003,MJ003,,不计收支,微信支付,交易成功",
		"2024-03-04 10:00:00,京东,退款-手机,20.00,退款,JD004,MJ004,,,微信支付,交易成功",
	)
	rows, err := parseCSV(content, SourceJD)
	if err != nil {
		t.Fatalf("parseCSV jd error: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("京东行数 = %d, want 4: %+v", len(rows), rows)
	}

	r := rows[0]
	if r.Direction != DirectionExpense || r.Amount != -99 || r.Description != "手机" ||
		r.RawCategory != "购物" || r.PaymentMethod != "京东白条" || r.TradeNo != "JD001" {
		t.Errorf("京东第 1 行不符合预期: %+v", r)
	}

	r = rows[1]
	if r.Direction != DirectionIncome || r.Amount != 1.23 || r.RawCategory != "理财" || r.Description != "收益发放" {
		t.Errorf("京东收益发行不符合预期: %+v", r)
	}

	r = rows[2]
	if r.Direction != DirectionNeutral || r.Amount != 0 || r.Description != "其他" || r.PaymentMethod != "微信支付" {
		t.Errorf("京东中性行不符合预期: %+v", r)
	}

	r = rows[3]
	if r.Direction != DirectionIncome || r.Amount != 20 || r.Description != "退款-手机" {
		t.Errorf("京东退款行不符合预期: %+v", r)
	}
}

func TestImportParseCSVQQ(t *testing.T) {
	content := impCSV(
		"交易时间,交易类型,交易对方,商品,收/支,金额(元),支付方式,当前状态,交易单号,商户单号,备注",
		"2024-04-01 09:00:00,提现,工商银行,提现,支出,100.00,工商银行,交易成功,QQ001,MQ001,",
		"2024-04-02 10:00:00,商户消费,某店,购物,支出,100.00,,交易成功有退款20.5元,QQ002,MQ002,/",
		"2024-04-03 10:00:00,商户消费,某店,购物,支出,10.00,QQ钱包余额,已全额退款,QQ003,MQ003,",
		"2024-04-04 10:00:00,收红包,张三,,收入,8.88,,,QQ004,MQ004,",
		"2024-04-05 10:00:00,充值,某卡,充值,支出,50.00,/,交易成功,QQ005,MQ005,",
		"2024-04-06 10:00:00,商户消费,某店,购物,支出,12.00,其他,交易成功,QQ006,MQ006,",
	)
	rows, err := parseCSV(content, SourceQQ)
	if err != nil {
		t.Fatalf("parseCSV qq error: %v", err)
	}
	if len(rows) != 6 {
		t.Fatalf("QQ 行数 = %d, want 6: %+v", len(rows), rows)
	}

	r := rows[0]
	if r.Direction != DirectionNeutral || r.Amount != 100 || r.PaymentMethod != "工商银行" || r.RawCategory != "提现" {
		t.Errorf("QQ 提现行不符合预期: %+v", r)
	}

	r = rows[1]
	if r.Direction != DirectionExpense || r.Amount != -79.5 || r.Note != "已退款20.50元" ||
		r.PaymentMethod != "QQ钱包余额" || !r.IsEffective {
		t.Errorf("QQ 部分退款行不符合预期: %+v", r)
	}

	r = rows[2]
	if r.Direction != DirectionExpense || r.Amount != -10 || r.IsEffective {
		t.Errorf("QQ 全额退款行不符合预期: %+v", r)
	}

	r = rows[3]
	if r.Direction != DirectionIncome || r.Amount != 8.88 || r.PaymentMethod != "QQ钱包余额" ||
		r.Description != "收红包-张三" {
		t.Errorf("QQ 收红包行不符合预期: %+v", r)
	}

	r = rows[4]
	if r.Direction != DirectionNeutral || r.Amount != 50 || r.PaymentMethod != "" {
		t.Errorf("QQ 充值行不符合预期: %+v", r)
	}

	r = rows[5]
	if r.Direction != DirectionExpense || r.Amount != -12 || r.PaymentMethod != "其他" {
		t.Errorf("QQ 其他支付方式行不符合预期: %+v", r)
	}
}

func TestImportParseCSVGBK(t *testing.T) {
	content := impCSV(
		"交易时间,交易分类,交易对方,对方账号,商品说明,收/支,金额,收/付款方式,交易状态,交易订单号,商家订单号,备注",
		"2024-02-01 12:00:00,餐饮美食,肯德基,kfc@x,汉堡,支出,30.00,账户余额,交易成功,GBK001,M1,",
	)
	encoded, err := simplifiedchinese.GBK.NewEncoder().Bytes(content)
	if err != nil {
		t.Fatalf("GBK encode error: %v", err)
	}
	rows, err := parseCSV(encoded, SourceAlipay)
	if err != nil {
		t.Fatalf("parseCSV GBK error: %v", err)
	}
	if len(rows) != 1 || rows[0].Counterpart != "肯德基" || rows[0].Amount != -30 || rows[0].Description != "汉堡" {
		t.Fatalf("GBK 解析结果不正确: %+v", rows)
	}
}

func TestImportParseCSVTabDelimited(t *testing.T) {
	content := impCSV(
		"交易时间\t交易对方\t商品\t金额\t交易类型\t交易单号\t商户单号\t备注\t收/支\t支付方式\t交易状态",
		"2024-03-01 10:00:00\t京东商城\t手机\t¥99.00\t购物\tJD010\tM10\t\t支出\t京东白条\t交易成功",
	)
	rows, err := parseCSV(content, SourceJD)
	if err != nil {
		t.Fatalf("parseCSV tab error: %v", err)
	}
	if len(rows) != 1 || rows[0].TradeNo != "JD010" || rows[0].Amount != -99 || rows[0].Counterpart != "京东商城" {
		t.Fatalf("Tab 分隔解析结果不正确: %+v", rows)
	}
}

func TestImportParseCSVHeaderError(t *testing.T) {
	_, err := parseCSV([]byte("a,b\n1,2"), SourceWechat)
	if err == nil || !strings.Contains(err.Error(), "无法识别 CSV 表头") {
		t.Fatalf("应返回表头识别错误，实际: %v", err)
	}
}

func impBuildZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func impWechatXLSX(t *testing.T) []byte {
	t.Helper()
	shared := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<si><t>微信支付账单明细</t></si>
<si><t>交易时间</t></si>
<si><t>交易类型</t></si>
<si><t>交易对方</t></si>
<si><t>商品</t></si>
<si><t>收/支</t></si>
<si><t>金额(元)</t></si>
<si><t>支付方式</t></si>
<si><t>当前状态</t></si>
<si><t>交易单号</t></si>
<si><t>商户单号</t></si>
<si><t>备注</t></si>
<si><r><t>商户</t></r><r><t>消费</t></r></si>
<si><t>美团</t></si>
<si><t>午餐</t></si>
<si><t>支出</t></si>
<si><t>零钱</t></si>
<si><t>支付成功</t></si>
<si><t>WX001</t></si>
<si><t>M001</t></si>
<si><t>/</t></si>
</sst>`
	sheet := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c></row>
<row r="2"><c r="A2" t="s"><v>1</v></c><c r="B2" t="s"><v>2</v></c><c r="C2" t="s"><v>3</v></c><c r="D2" t="s"><v>4</v></c><c r="E2" t="s"><v>5</v></c><c r="F2" t="s"><v>6</v></c><c r="G2" t="s"><v>7</v></c><c r="H2" t="s"><v>8</v></c><c r="I2" t="s"><v>9</v></c><c r="J2" t="s"><v>10</v></c><c r="K2" t="s"><v>11</v></c></row>
<row r="3"><c r="A3"><v>45292.5</v></c><c r="B3" t="s"><v>12</v></c><c r="C3" t="s"><v>13</v></c><c r="D3" t="s"><v>14</v></c><c r="E3" t="s"><v>15</v></c><c r="F3"><v>-35.5</v></c><c r="G3" t="s"><v>16</v></c><c r="H3" t="s"><v>17</v></c><c r="I3" t="s"><v>18</v></c><c r="J3" t="s"><v>19</v></c><c r="K3" t="s"><v>20</v></c></row>
<row r="4"><c r="A4" t="inlineStr"><is><t>2024-01-02 10:00:00</t></is></c><c r="B4" t="inlineStr"><is><t>商户消费</t></is></c><c r="C4" t="inlineStr"><is><t>饿了么</t></is></c><c r="D4" t="inlineStr"><is><t>晚餐</t></is></c><c r="E4" t="inlineStr"><is><t>支出</t></is></c><c r="F4" t="inlineStr"><is><t>¥20.00</t></is></c><c r="G4" t="inlineStr"><is><t>零钱</t></is></c><c r="H4" t="inlineStr"><is><t>支付成功</t></is></c><c r="I4" t="inlineStr"><is><t>WX002</t></is></c><c r="J4" t="inlineStr"><is><t>M002</t></is></c><c r="K4" t="inlineStr"><is><t>/</t></is></c></row>
</sheetData>
</worksheet>`
	return impBuildZip(t, map[string]string{
		"xl/sharedStrings.xml":     shared,
		"xl/worksheets/sheet1.xml": sheet,
	})
}

func TestImportParseXLSX(t *testing.T) {
	content := impWechatXLSX(t)
	rows, err := parseXLSX(content, SourceWechat)
	if err != nil {
		t.Fatalf("parseXLSX error: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("xlsx 行数 = %d, want 2: %+v", len(rows), rows)
	}
	r := rows[0]
	if r.RawCategory != "商户消费" || r.Counterpart != "美团" || r.Description != "午餐" ||
		r.Direction != DirectionExpense || r.Amount != -35.5 || r.PaymentMethod != "零钱" ||
		r.TradeNo != "WX001" || r.MerchantNo != "M001" || r.Note != "" || !r.IsEffective {
		t.Errorf("xlsx 第 1 行不符合预期: %+v", r)
	}
	if r.TxDatetime == nil || r.TxDatetime.Format("2006-01-02 15:04:05") != "2024-01-01 12:00:00" {
		t.Errorf("xlsx 第 1 行日期不正确: %v", r.TxDatetime)
	}
	r = rows[1]
	if r.Counterpart != "饿了么" || r.Description != "晚餐" || r.Amount != -20 ||
		r.TradeNo != "WX002" || r.MerchantNo != "M002" || r.Note != "" {
		t.Errorf("xlsx 第 2 行不符合预期: %+v", r)
	}
	if r.TxDatetime == nil || r.TxDate.Format("2006-01-02") != "2024-01-02" || r.TxDate.Hour() != 0 {
		t.Errorf("xlsx 第 2 行日期不正确: date=%v", r.TxDate)
	}
}

func TestImportParseXLSXHeaderError(t *testing.T) {
	content := impBuildZip(t, map[string]string{
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>没有表头</t></is></c></row></sheetData></worksheet>`,
	})
	if _, err := parseXLSX(content, SourceWechat); err == nil || !strings.Contains(err.Error(), "无法识别 xlsx 表头") {
		t.Fatalf("应返回 xlsx 表头识别错误，实际: %v", err)
	}
}

func TestImportMatchCategory(t *testing.T) {
	cats := []Category{
		impCat(1, "餐饮美食", CategoryKindExpense),
		impCat(2, "日用百货", CategoryKindExpense),
		impCat(3, "交通出行", CategoryKindExpense),
		impCat(4, "亲属卡支出", CategoryKindExpense),
		impCat(5, "退款收入", CategoryKindIncome),
		impCat(6, "工资薪酬", CategoryKindIncome),
		impCat(7, "转账退款", CategoryKindExpense),
		impCat(8, "理财收益", CategoryKindIncome),
	}
	eq := func(got *int, want int, label string) {
		t.Helper()
		if want == 0 {
			if got != nil {
				t.Errorf("%s = %d, want nil", label, *got)
			}
			return
		}
		if got == nil || *got != want {
			t.Errorf("%s = %v, want %d", label, got, want)
		}
	}

	eq(importMatchCategory("餐饮美食", cats), 1, "精确匹配")
	eq(importMatchCategory("数码电器", cats), 2, "同义词映射")
	eq(importMatchCategory("工资", cats), 6, "同义词工资")
	eq(importMatchCategory(" 交通出行 ", cats), 3, "带空格精确匹配")
	// 原 Python 顺序：先命中 "亲属卡交易" → 亲属卡支出（即使名称是 亲属卡交易-退款）
	eq(importMatchCategory("亲属卡交易-退款", cats), 4, "同义词顺序")
	eq(importMatchCategory("不存在的分类", cats), 0, "未命中")
	eq(importMatchCategory("", cats), 0, "空分类")
	// 银行流水摘要「余额宝-日期-收益发放」→ 理财收益（同义词子串）
	eq(importMatchCategory("余额宝-2026.12.23-收益发放", cats), 8, "收益发放同义词")

	eq2 := func(got *int, want int, label string) {
		t.Helper()
		if want == 0 {
			if got != nil {
				t.Errorf("%s = %d, want nil", label, *got)
			}
			return
		}
		if got == nil || *got != want {
			t.Errorf("%s = %v, want %d", label, got, want)
		}
	}
	eq2(importMatchByName("美团外卖", cats), 1, "对方关键词 美团")
	eq2(importMatchByName("星巴克咖啡", cats), 1, "对方关键词 星巴克")
	eq2(importMatchByName("京东商城", cats), 2, "对方关键词 京东")
	eq2(importMatchByName("滴滴出行", cats), 3, "对方关键词 滴滴")
	// 收益入账：对方为基金公司 / 描述含收益发放 → 理财收益
	eq2(importMatchByName("建信基金管理有限公司", cats), 8, "对方关键词 建信基金")
	eq2(importMatchByName("余额宝-2026.12.23-收益发放", cats), 8, "描述关键词 收益发放")
	eq2(importMatchByName("未知商户", cats), 0, "对方关键词未命中")
	eq2(importMatchByName("", cats), 0, "空文本")

	// 只传收入分类时，"美团" 对应的支出分类不存在 → nil
	incomeOnly := []Category{impCat(5, "退款收入", CategoryKindIncome), impCat(6, "工资薪酬", CategoryKindIncome)}
	eq2(importMatchByName("美团外卖", incomeOnly), 0, "分类不存在不匹配")
}

func TestImportParseCMBXLSX(t *testing.T) {
	shared := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<si><t>记账日期</t></si>
<si><t>货币</t></si>
<si><t>交易金额</t></si>
<si><t>联机余额</t></si>
<si><t>交易摘要</t></si>
<si><t>对手信息</t></si>
<si><t>2026-11-06</t></si>
<si><t>CNY</t></si>
<si><t>10,000.00</t></si>
<si><t>银联代付</t></si>
<si><t>某科技有限公司 20881223532344700156</t></si>
<si><t>-0.10</t></si>
<si><t>快捷支付</t></si>
<si><t>（特约）美团 817310054118205</t></si>
<si><t>朝朝宝转入</t></si>
<si><t>招银理财有限责任公司 755947338410699</t></si>
<si><t>-3,000.00</t></si>
</sst>`
	sheet := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c><c r="D1" t="s"><v>3</v></c><c r="E1" t="s"><v>4</v></c><c r="F1" t="s"><v>5</v></c></row>
<row r="2"><c r="A2" t="s"><v>6</v></c><c r="B2" t="s"><v>7</v></c><c r="C2" t="s"><v>8</v></c><c r="D2" t="s"><v>8</v></c><c r="E2" t="s"><v>9</v></c><c r="F2" t="s"><v>10</v></c></row>
<row r="3"><c r="A3" t="s"><v>6</v></c><c r="B3" t="s"><v>7</v></c><c r="C3" t="s"><v>11</v></c><c r="D3" t="s"><v>11</v></c><c r="E3" t="s"><v>12</v></c><c r="F3" t="s"><v>13</v></c></row>
<row r="4"><c r="A4" t="s"><v>6</v></c><c r="B4" t="s"><v>7</v></c><c r="C4" t="s"><v>16</v></c><c r="D4" t="s"><v>11</v></c><c r="E4" t="s"><v>14</v></c><c r="F4" t="s"><v>15</v></c></row>
</sheetData>
</worksheet>`
	content := impBuildZip(t, map[string]string{
		"xl/sharedStrings.xml":     shared,
		"xl/worksheets/sheet1.xml": sheet,
	})
	rows, err := parseXLSX(content, SourceCMB)
	if err != nil {
		t.Fatalf("parseXLSX cmb error: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("招行行数 = %d, want 3: %+v", len(rows), rows)
	}
	r := rows[0]
	if r.Source != SourceCMB || r.Direction != DirectionIncome || r.Amount != 10000 ||
		r.RawCategory != "银联代付" || r.Counterpart != "某科技有限公司" ||
		r.Note != "20881223532344700156" || r.Description != "银联代付" || !r.IsEffective {
		t.Errorf("招行收入行不符合预期: %+v", r)
	}
	if r.TxDatetime == nil || r.TxDatetime.Format("2006-01-02 15:04:05") != "2026-11-06 00:00:00" {
		t.Errorf("招行收入行时间不正确: %v", r.TxDatetime)
	}
	r = rows[1]
	if r.Direction != DirectionExpense || r.Amount != -0.1 ||
		r.RawCategory != "快捷支付" || r.Counterpart != "（特约）美团" || r.Note != "817310054118205" {
		t.Errorf("招行支出行不符合预期: %+v", r)
	}
	if rows[0].TradeNo == rows[1].TradeNo || rows[0].TradeNo == "" {
		t.Errorf("招行去重键不正确: %q / %q", rows[0].TradeNo, rows[1].TradeNo)
	}
	// 朝朝宝转入 → 中性（内部划转），金额归一为正
	r = rows[2]
	if r.Direction != DirectionNeutral || r.Amount != 3000 || r.RawCategory != "朝朝宝转入" ||
		r.Counterpart != "招银理财有限责任公司" || r.Note != "755947338410699" {
		t.Errorf("招行朝朝宝转入行不符合预期: %+v", r)
	}
}

func TestImportParseCDRCBXLSX(t *testing.T) {
	shared := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<si><t>序号</t></si>
<si><t>子序号</t></si>
<si><t>交易日期</t></si>
<si><t>摘要</t></si>
<si><t>币种</t></si>
<si><t>借方金额</t></si>
<si><t>贷方金额</t></si>
<si><t>余额</t></si>
<si><t>附言</t></si>
<si><t>对方账号</t></si>
<si><t>对方户名</t></si>
<si><t>1</t></si>
<si><t>000156</t></si>
<si><t>2026-12-21</t></si>
<si><t>入息</t></si>
<si><t>CNY</t></si>
<si><t>0.00</t></si>
<si><t>0.01</t></si>
<si><t>2</t></si>
<si><t>2026-10-23</t></si>
<si><t>跨行转账</t></si>
<si><t>2,097.00</t></si>
<si><t>失业保险金</t></si>
<si><t>22827401012000353</t></si>
<si><t>中国农业银行代理待发社保款项-成都天府新区</t></si>
<si><t>3</t></si>
<si><t>2026-10-26</t></si>
<si><t>支付宝</t></si>
<si><t>基金申购</t></si>
<si><t>蚂蚁（杭州）基金销售有限公司</t></si>
</sst>`
	sheet := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c><c r="D1" t="s"><v>3</v></c><c r="E1" t="s"><v>4</v></c><c r="F1" t="s"><v>5</v></c><c r="G1" t="s"><v>6</v></c><c r="H1" t="s"><v>7</v></c><c r="I1" t="s"><v>8</v></c><c r="J1" t="s"><v>9</v></c><c r="K1" t="s"><v>10</v></c></row>
<row r="2"><c r="A2" t="s"><v>11</v></c><c r="B2" t="s"><v>12</v></c><c r="C2" t="s"><v>13</v></c><c r="D2" t="s"><v>14</v></c><c r="E2" t="s"><v>15</v></c><c r="F2" t="s"><v>16</v></c><c r="G2" t="s"><v>17</v></c><c r="H2" t="s"><v>17</v></c></row>
<row r="3"><c r="A3" t="s"><v>18</v></c><c r="B3" t="s"><v>12</v></c><c r="C3" t="s"><v>19</v></c><c r="D3" t="s"><v>20</v></c><c r="E3" t="s"><v>15</v></c><c r="F3" t="s"><v>16</v></c><c r="G3" t="s"><v>21</v></c><c r="H3" t="s"><v>21</v></c><c r="I3" t="s"><v>22</v></c><c r="J3" t="s"><v>23</v></c><c r="K3" t="s"><v>24</v></c></row>
<row r="4"><c r="A4" t="s"><v>25</v></c><c r="B4" t="s"><v>12</v></c><c r="C4" t="s"><v>26</v></c><c r="D4" t="s"><v>27</v></c><c r="E4" t="s"><v>15</v></c><c r="F4" t="s"><v>21</v></c><c r="G4" t="s"><v>16</v></c><c r="H4" t="s"><v>16</v></c><c r="I4" t="s"><v>28</v></c><c r="J4" t="s"><v>23</v></c><c r="K4" t="s"><v>29</v></c></row>
</sheetData>
</worksheet>`
	content := impBuildZip(t, map[string]string{
		"xl/sharedStrings.xml":     shared,
		"xl/worksheets/sheet1.xml": sheet,
	})
	rows, err := parseXLSX(content, SourceCDRCB)
	if err != nil {
		t.Fatalf("parseXLSX cdrcb error: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("成都农商行数 = %d, want 3: %+v", len(rows), rows)
	}
	r := rows[0]
	if r.Source != SourceCDRCB || r.Direction != DirectionIncome || r.Amount != 0.01 ||
		r.RawCategory != "入息" || r.Counterpart != "" || r.Note != "" || !r.IsEffective {
		t.Errorf("成都农商收入行不符合预期: %+v", r)
	}
	r = rows[1]
	if r.Direction != DirectionIncome || r.Amount != 2097 ||
		r.RawCategory != "跨行转账" || r.Description != "跨行转账(失业保险金)" ||
		r.Counterpart != "中国农业银行代理待发社保款项-成都天府新区" || r.Note != "22827401012000353" {
		t.Errorf("成都农商收入行不符合预期: %+v", r)
	}
	if r.TxDatetime == nil || r.TxDatetime.Format("2006-01-02 15:04:05") != "2026-10-23 00:00:00" {
		t.Errorf("成都农商时间不正确: %v", r.TxDatetime)
	}
	r = rows[2]
	if r.Direction != DirectionExpense || r.Amount != -2097 ||
		r.RawCategory != "支付宝" || r.Description != "支付宝(基金申购)" ||
		r.Counterpart != "蚂蚁（杭州）基金销售有限公司" || r.Note != "22827401012000353" {
		t.Errorf("成都农商支出行不符合预期: %+v", r)
	}
	if rows[0].TradeNo == rows[1].TradeNo || rows[0].TradeNo == "" {
		t.Errorf("成都农商去重键不正确: %q / %q", rows[0].TradeNo, rows[1].TradeNo)
	}
}

func TestImportExcelSerialRoundTrip(t *testing.T) {
	// 45292.5 → 2024-01-01 12:00:00（本地时区）
	ts := importExcelSerialTime(45292.5)
	if ts.Year() != 2024 || ts.Month() != time.January || ts.Day() != 1 || ts.Hour() != 12 {
		t.Fatalf("importExcelSerialTime(45292.5) = %v", ts)
	}
}
