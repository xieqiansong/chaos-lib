package finance

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// parseQQRows 解析 QQ 钱包账单 CSV 行。
func parseQQRows(headers []string, dataRows []importDictRow, source string) []ParsedRow {
	colDate := importFindCol(headers, "交易时间")
	colType := importFindCol(headers, "交易类型")
	colCounterpart := importFindCol(headers, "交易对方")
	colDesc := importFindCol(headers, "商品")
	colDirection := importFindCol(headers, "收/支")
	colAmount := importFindCol(headers, "金额")
	colPayment := importFindCol(headers, "支付方式")
	colStatus := importFindCol(headers, "当前状态", "状态")
	colTradeNo := importFindCol(headers, "交易单号", "交易订单号", "交易号")
	colMerchantNo := importFindCol(headers, "商户单号", "商家订单号")
	colNote := importFindCol(headers, "备注")

	rows := make([]ParsedRow, 0, len(dataRows))
	for _, raw := range dataRows {
		if raw == nil {
			continue
		}
		getCell := func(key string) string {
			if key == "" {
				return ""
			}
			return strings.TrimRight(importDictCell(raw, key), "\t")
		}

		dt := importParseDateTime(getCell(colDate))
		if dt == nil {
			continue
		}
		txType := getCell(colType)
		counterpart := getCell(colCounterpart)
		desc := getCell(colDesc)
		amount := importParseAmount(getCell(colAmount))
		direction := getCell(colDirection)
		paymentMethod := getCell(colPayment)
		status := getCell(colStatus)
		tradeNo := getCell(colTradeNo)
		merchantNo := getCell(colMerchantNo)
		note := getCell(colNote)

		if amount == 0 && counterpart == "" && desc == "" {
			continue
		}

		// 提现 / 充值 / 转出是钱包与银行卡 / 外部之间的资金划转，不计收支
		if txType == "提现" || txType == "充值" || txType == "转出" {
			direction = "中性交易"
		} else if direction != "收入" && direction != "支出" {
			direction = "中性交易"
		}
		if direction == "支出" {
			amount = -math.Abs(amount)
		} else {
			amount = math.Abs(amount)
		}

		isEffective := importIsStatusEffective(status)
		// QQ 钱包没有独立退款行：全额退款不生效；部分退款按净支出入账
		if strings.Contains(status, "已全额退款") {
			isEffective = false
		}
		if m := importQQRefundRe.FindStringSubmatch(status); m != nil && direction == "支出" {
			if refund, err := strconv.ParseFloat(m[1], 64); err == nil {
				amount = -math.Max(math.Abs(amount)-refund, 0)
				extra := fmt.Sprintf("已退款%.2f元", refund)
				if note != "" && note != "/" {
					note = note + " " + extra
				} else {
					note = extra
				}
			}
		}

		// 支付方式归一化
		if direction == "收入" {
			if paymentMethod == "" || paymentMethod == "/" {
				paymentMethod = "QQ钱包余额"
			}
		} else if direction == "支出" {
			if paymentMethod == "" || paymentMethod == "/" || paymentMethod == "余额支付" {
				paymentMethod = "QQ钱包余额"
			}
			// "其他" 无法确定实际支付账户，保留原值但不绑定 QQ 钱包余额
		} else {
			if txType == "提现" {
				// 提现的支付方式是到账银行卡，保留
			} else if txType == "充值" {
				if paymentMethod == "其他" || paymentMethod == "/" {
					paymentMethod = ""
				}
			} else {
				paymentMethod = "QQ钱包余额"
			}
		}

		var description string
		if txType == "收红包" {
			description = importFirstNonEmpty(status, desc, "收红包-"+counterpart)
		} else {
			description = importFirstNonEmpty(desc, counterpart, txType)
		}

		noteOut := note
		if noteOut == "/" || noteOut == "--" {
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
