package finance

import (
	"math"
	"strings"
)

// parseWechatRows 解析微信账单行（xlsx 与旧版 CSV 共用）。
func parseWechatRows(headers []string, dataRows [][]string, source string) []ParsedRow {
	colDate := importColIndex(headers, importFindCol(headers, "交易时间"))
	colType := importColIndex(headers, importFindCol(headers, "交易类型"))
	colCounterpart := importColIndex(headers, importFindCol(headers, "交易对方"))
	colDesc := importColIndex(headers, importFindCol(headers, "商品"))
	colDirection := importColIndex(headers, importFindCol(headers, "收/支"))
	colAmount := importColIndex(headers, importFindCol(headers, "金额"))
	colPayment := importColIndex(headers, importFindCol(headers, "支付方式"))
	colStatus := importColIndex(headers, importFindCol(headers, "当前状态", "状态"))
	colTradeNo := importColIndex(headers, importFindCol(headers, "交易单号"))
	colMerchantNo := importColIndex(headers, importFindCol(headers, "商户单号", "商家订单号"))
	colNote := importColIndex(headers, importFindCol(headers, "备注"))

	rows := make([]ParsedRow, 0, len(dataRows))
	for _, raw := range dataRows {
		dt := importParseDateTime(importGridCell(raw, colDate))
		if dt == nil {
			continue
		}
		txType := importGridCell(raw, colType)
		counterpart := importGridCell(raw, colCounterpart)
		desc := importGridCell(raw, colDesc)
		amount := importParseAmount(importGridCell(raw, colAmount))
		direction := importGridCell(raw, colDirection)
		tradeNo := importGridCell(raw, colTradeNo)
		merchantNo := importGridCell(raw, colMerchantNo)
		note := importGridCell(raw, colNote)
		paymentMethod := importGridCell(raw, colPayment)
		status := importGridCell(raw, colStatus)
		isEffective := importIsStatusEffective(status)

		if amount == 0 && counterpart == "" && desc == "" {
			continue
		}
		if direction != "收入" && direction != "支出" {
			direction = "中性交易"
		}
		if direction == "支出" {
			amount = -math.Abs(amount)
		} else {
			amount = math.Abs(amount)
		}
		if strings.Contains(txType, "亲属卡") {
			if desc != "" && desc != "/" {
				desc = "[亲属卡] " + desc
			} else {
				desc = "[亲属卡] " + counterpart
			}
		}
		if direction == "收入" {
			if strings.Contains(status, "已转入零钱通") {
				paymentMethod = "零钱通"
			} else if paymentMethod == "" || paymentMethod == "/" {
				paymentMethod = "零钱"
			}
		}
		description := importFirstNonEmpty(desc, counterpart, txType)
		noteOut := note
		if noteOut == "/" {
			noteOut = ""
		}
		rows = append(rows, ParsedRow{
			TxDate:        dateOnly(*dt),
			TxDatetime:    dt,
			Source:        source,
			RawCategory:   txType,
			Counterpart:   counterpart,
			Description:   description,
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
