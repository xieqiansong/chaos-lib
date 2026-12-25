package finance

import (
	"math"
	"strings"
)

// parseAlipayRows 解析支付宝 CSV 行（兼容旧版回单 / 新版回单 / 交易记录明细查询三种表头）。
func parseAlipayRows(headers []string, dataRows []importDictRow, source string) []ParsedRow {
	colDate := importFindCol(headers, "交易时间", "交易创建时间", "付款时间", "日期")
	colCategory := importFindCol(headers, "交易分类", "分类", "类型")
	colCounterpart := importFindCol(headers, "交易对方", "对方")
	colDesc := importFindCol(headers, "商品说明", "商品名称", "商品")
	colDirection := importFindCol(headers, "收/支", "收支")
	colAmount := importFindCol(headers, "金额")
	colPayment := importFindCol(headers, "收/付款方式", "支付方式")
	colStatus := importFindCol(headers, "交易状态", "状态")
	colTradeNo := importFindCol(headers, "交易订单号", "交易号", "订单号")
	colMerchantNo := importFindCol(headers, "商家订单号", "商户单号", "商户订单号")
	colNote := importFindCol(headers, "备注")

	rows := make([]ParsedRow, 0, len(dataRows))
	for _, raw := range dataRows {
		if raw == nil {
			continue
		}
		getCell := func(key string) string { return importDictCell(raw, key) }

		dt := importParseDateTime(getCell(colDate))
		if dt == nil {
			continue
		}

		amount := importParseAmount(getCell(colAmount))
		direction := getCell(colDirection)
		counterpart := getCell(colCounterpart)
		desc := getCell(colDesc)
		category := getCell(colCategory)
		paymentMethod := getCell(colPayment)
		tradeNo := getCell(colTradeNo)
		merchantNo := getCell(colMerchantNo)
		note := getCell(colNote)
		status := getCell(colStatus)

		if amount == 0 && counterpart == "" && desc == "" {
			continue
		}
		isEffective := importIsStatusEffective(status)

		if direction != "收入" && direction != "支出" {
			direction = "中性交易"
		}
		if direction == "支出" {
			amount = -math.Abs(amount)
		} else {
			amount = math.Abs(amount)
		}

		if (direction == "收入" || direction == "支出") && (paymentMethod == "" || paymentMethod == "/") {
			paymentMethod = "账户余额"
		}
		if strings.Contains(paymentMethod, "&") {
			paymentMethod = strings.TrimSpace(strings.SplitN(paymentMethod, "&", 2)[0])
		}
		paymentMethod = importCreditInstallmentRe.ReplaceAllString(paymentMethod, "信用卡($1)")
		paymentMethod = importDebitInstallmentRe.ReplaceAllString(paymentMethod, "储蓄卡($1)")

		noteOut := note
		if noteOut == "/" || noteOut == "--" {
			noteOut = ""
		}
		rows = append(rows, ParsedRow{
			TxDate:        dateOnly(*dt),
			TxDatetime:    dt,
			Source:        source,
			RawCategory:   category,
			Counterpart:   counterpart,
			Description:   importFirstNonEmpty(desc, counterpart, category),
			Amount:        round2(amount),
			Note:          noteOut,
			TradeNo:       tradeNo,
			Direction:     importDirectionCode(direction),
			PaymentMethod: paymentMethod,
			Status:        status,
			MerchantNo:    merchantNo,
			IsEffective:   isEffective,
		})
	}
	return rows
}
