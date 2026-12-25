package finance

import (
	"math"
	"strings"
)

// parseJDRows 解析京东 CSV 行。
func parseJDRows(headers []string, dataRows []importDictRow, source string) []ParsedRow {
	colDate := importFindCol(headers, "交易时间", "交易创建时间", "创建时间", "日期", "付款时间")
	colCounterpart := importFindCol(headers, "交易对方", "对方")
	colDesc := importFindCol(headers, "商品", "商品名称", "描述", "商品说明")
	colAmount := importFindCol(headers, "金额")
	colCategory := importFindCol(headers, "交易类型", "交易分类", "交易来源", "类型")
	colTradeNo := importFindCol(headers, "交易单号", "交易号", "订单号", "商户单号", "商家订单号", "交易订单号")
	colMerchantNo := importFindCol(headers, "商户单号", "商家订单号", "商户订单号")
	colNote := importFindCol(headers, "备注")
	colDirection := importFindCol(headers, "收/支", "收支")
	colPayment := importFindCol(headers, "支付方式", "收/付款方式")
	colStatus := importFindCol(headers, "交易状态", "当前状态", "状态")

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
		status := getCell(colStatus)
		isEffective := importIsStatusEffective(status)
		amount := importParseAmount(getCell(colAmount))
		direction := getCell(colDirection)
		desc := getCell(colDesc)
		if direction != "收入" && direction != "支出" {
			// 余额宝收益发放、退款实际为收入，账单「收/支」记为不计收支
			if strings.Contains(desc, "收益发放") || strings.HasPrefix(desc, "退款") {
				direction = "收入"
			} else {
				direction = "中性交易"
			}
		}
		if direction == "支出" {
			amount = -math.Abs(amount)
		} else {
			amount = math.Abs(amount)
		}
		counterpart := getCell(colCounterpart)
		if amount == 0 && counterpart == "" {
			continue
		}
		rows = append(rows, ParsedRow{
			TxDate:        dateOnly(*dt),
			TxDatetime:    dt,
			Source:        source,
			RawCategory:   getCell(colCategory),
			Counterpart:   counterpart,
			Description:   importFirstNonEmpty(desc, counterpart),
			Amount:        round2(amount),
			Note:          getCell(colNote),
			TradeNo:       getCell(colTradeNo),
			MerchantNo:    getCell(colMerchantNo),
			Direction:     importDirectionCode(direction),
			PaymentMethod: getCell(colPayment),
			Status:        status,
			IsEffective:   isEffective,
		})
	}
	return rows
}
