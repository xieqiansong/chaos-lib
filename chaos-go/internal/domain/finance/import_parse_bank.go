package finance

import (
	"fmt"
	"strings"
	"time"
)

// 银行流水通用字段约定（ParsedRow 复用）：
//   - Source: 工商银行 / 建设银行 / 贵州农商 / 招商银行 / 成都农商银行
//   - Direction: expense / income（银行流水无中性）
//   - Amount: 始终带符号（支出为负、收入为正），与现有明细页约定一致
//   - TradeNo: 复用现有 tradeSet 去重（银行无单号 → 塞 FNV 哈希）
//   - AccountID 由 service 层在导入时按用户必选绑定写入，解析阶段留空
//
// 五家银行的列差异：
//   工行(ICBC)   : 交易日期(yyyy-MM-dd HH:mm:ss)、摘要、收入/支出金额(带符号)、对方户名、对方账号、渠道
//   建行(CCB)    : 交易日期(yyyyMMdd)、摘要、交易金额(带符号文本)、对方账号与户名("账号/户名" 合并列)
//   农商(RCU)    : 交易日期(yyyyMMdd)、收支类型(收入/支出文本)、交易金额(正数)、对手方户名、对手方账号
//   招行(CMB)    : 记账日期(yyyy-MM-dd)、货币、交易金额(带符号)、联机余额、交易摘要、对手信息("户名 账号" 空格分隔)
//   成都农商(CDRCB): 序号、子序号、交易日期(yyyy-MM-dd)、摘要、币种、借方金额(支出)、贷方金额(收入)、余额、附言、对方账号、对方户名

// parseBankRows 按 source 分发到对应银行解析器。
func parseBankRows(source string, headers []string, grid [][]string) []ParsedRow {
	switch source {
	case SourceICBC:
		return parseICBCRows(headers, grid)
	case SourceCCB:
		return parseCCBRows(headers, grid)
	case SourceRCU:
		return parseRCURows(headers, grid)
	case SourceCMB:
		return parseCMBRows(headers, grid)
	case SourceCDRCB:
		return parseCDRCBRows(headers, grid)
	}
	return nil
}

// bankFindCol 在 headers 中模糊匹配列名（与 CSV 版 importFindCol 复用同一实现）。
func bankFindCol(headers []string, keywords ...string) string {
	return importFindCol(headers, keywords...)
}

// bankCell 安全取单元格。
func bankCell(headers []string, row []string, name string) string {
	return importGridCell(row, importColIndex(headers, name))
}

// bankParseSignedAmount 解析带符号金额：支持 "+2.63" / "-18.00" / "1,000.00" 等。
// 直接复用 importParseAmount（已处理 ¥ / 逗号 / 首个带符号数字）。
func bankParseSignedAmount(s string) float64 {
	return importParseAmount(s)
}

// bankParseDateSmart 智能解析银行日期：兼容 "20060102" / "2006-01-02 15:04:05" / "2006/01/02"。
func bankParseDateSmart(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	// 纯数字 yyyyMMdd
	if len(s) == 8 {
		if t, err := time.ParseInLocation("20060102", s, time.Local); err == nil {
			return &t
		}
	}
	return importParseDateTime(s)
}

// bankDedupKey 生成去重键：银行流水无交易单号，用 日期时间|金额|余额|extra...|对方|摘要 哈希（FNV-1a 32bit）。
// 日期粒度精确到秒（"20060102150405"），同日同金额同摘要但余额不同的多笔交易也能区分。
// extra 为银行可选列（如农商「序号」），用于进一步区分同日同余额的两笔真实交易。
// balance 为交易后余额（银行文件「余额」列），无余额列时传 0。
func bankDedupKey(date string, amount float64, balance float64, extra string, fields ...string) string {
	date = strings.TrimSpace(date)
	counterpart := ""
	summary := ""
	if len(fields) >= 1 {
		counterpart = strings.TrimSpace(fields[0])
	}
	if len(fields) >= 2 {
		summary = strings.TrimSpace(fields[1])
	}
	raw := fmt.Sprintf("%s|%.2f|%.2f|%s|%s|%s", date, amount, balance, strings.TrimSpace(extra), counterpart, summary)
	var h uint32 = 2166136261
	for _, b := range []byte(raw) {
		h ^= uint32(b)
		h *= 16777619
	}
	return fmt.Sprintf("bank:%08x", h)
}

// ── 工商银行 ──────────────────────────────────────────

func parseICBCRows(headers []string, grid [][]string) []ParsedRow {
	colDate := bankFindCol(headers, "交易日期", "交易时间")
	colSummary := bankFindCol(headers, "摘要")
	colAmount := bankFindCol(headers, "收入/支出金额", "金额")
	colBalance := bankFindCol(headers, "余额", "账户余额")
	colCounterpart := bankFindCol(headers, "对方户名", "对方名称")
	colCounterAccount := bankFindCol(headers, "对方账号")
	colChannel := bankFindCol(headers, "渠道")

	out := make([]ParsedRow, 0, len(grid))
	for _, row := range grid {
		dateStr := bankCell(headers, row, colDate)
		amountStr := bankCell(headers, row, colAmount)
		if dateStr == "" && amountStr == "" {
			continue
		}
		t := bankParseDateSmart(dateStr)
		if t == nil {
			continue
		}
		amount := bankParseSignedAmount(amountStr)
		direction := DirectionExpense
		if amount > 0 {
			direction = DirectionIncome
		}
		balance := bankParseSignedAmount(bankCell(headers, row, colBalance))
		counterpart := bankCell(headers, row, colCounterpart)
		if counterpart == "（空）" || counterpart == "(空)" {
			counterpart = ""
		}
		summary := bankCell(headers, row, colSummary)
		channel := bankCell(headers, row, colChannel)
		counterAccount := bankCell(headers, row, colCounterAccount)

		desc := summary
		if channel != "" {
			desc = summary + "(" + channel + ")"
		}
		dateKey := t.Format("20060102150405")
		out = append(out, ParsedRow{
			TxDate:      *t,
			TxDatetime:  t,
			Source:      SourceICBC,
			RawCategory: summary,
			Counterpart: counterpart,
			Description: desc,
			Amount:      amount,
			Direction:   direction,
			Note:        counterAccount,
			TradeNo:     bankDedupKey(dateKey, amount, balance, "", counterpart, summary),
			IsEffective: true,
		})
	}
	return out
}

// ── 建设银行 ──────────────────────────────────────────

func parseCCBRows(headers []string, grid [][]string) []ParsedRow {
	colDate := bankFindCol(headers, "交易日期")
	colSummary := bankFindCol(headers, "摘要")
	colAmount := bankFindCol(headers, "交易金额", "金额")
	colBalance := bankFindCol(headers, "账户余额", "余额")
	colMemo := bankFindCol(headers, "交易地点/附言", "附言")
	colCounterpart := bankFindCol(headers, "对方账号与户名", "对方户名")

	out := make([]ParsedRow, 0, len(grid))
	for _, row := range grid {
		dateStr := bankCell(headers, row, colDate)
		amountStr := bankCell(headers, row, colAmount)
		if dateStr == "" && amountStr == "" {
			continue
		}
		t := bankParseDateSmart(dateStr)
		if t == nil {
			continue
		}
		amount := bankParseSignedAmount(amountStr)
		direction := DirectionExpense
		if amount > 0 {
			direction = DirectionIncome
		}
		balance := bankParseSignedAmount(bankCell(headers, row, colBalance))
		summary := bankCell(headers, row, colSummary)
		memo := bankCell(headers, row, colMemo)
		counterRaw := bankCell(headers, row, colCounterpart)

		// 建行「对方账号与户名」是合并列：格式 "账号/户名" 或 "账号/户名备注"
		counterpart := ""
		counterAccount := ""
		if counterRaw != "" {
			if idx := strings.Index(counterRaw, "/"); idx >= 0 {
				counterAccount = strings.TrimSpace(counterRaw[:idx])
				counterpart = strings.TrimSpace(counterRaw[idx+1:])
			} else {
				counterpart = counterRaw
			}
		}

		desc := summary
		if memo != "" && memo != summary {
			desc = summary + "(" + memo + ")"
		}
		dateKey := t.Format("20060102150405")
		out = append(out, ParsedRow{
			TxDate:      *t,
			TxDatetime:  t,
			Source:      SourceCCB,
			RawCategory: summary,
			Counterpart: counterpart,
			Description: desc,
			Amount:      amount,
			Direction:   direction,
			Note:        counterAccount,
			TradeNo:     bankDedupKey(dateKey, amount, balance, "", counterpart, summary),
			IsEffective: true,
		})
	}
	return out
}

// ── 贵州农商 ──────────────────────────────────────────

func parseRCURows(headers []string, grid [][]string) []ParsedRow {
	colNo := bankFindCol(headers, "序号")
	colDate := bankFindCol(headers, "交易日期")
	colDirection := bankFindCol(headers, "收支类型", "收/支")
	colAmount := bankFindCol(headers, "交易金额", "金额")
	colBalance := bankFindCol(headers, "账户余额", "余额")
	colCounterpart := bankFindCol(headers, "对手方户名", "对方户名")
	colCounterAccount := bankFindCol(headers, "对手方账号", "对方账号")

	out := make([]ParsedRow, 0, len(grid))
	for _, row := range grid {
		dateStr := bankCell(headers, row, colDate)
		amountStr := bankCell(headers, row, colAmount)
		dirText := bankCell(headers, row, colDirection)
		if dateStr == "" && amountStr == "" {
			continue
		}
		// 跳过「生成时间/温馨提示」等尾部说明行：必须有合法日期
		t := bankParseDateSmart(dateStr)
		if t == nil {
			continue
		}
		amount := bankParseSignedAmount(amountStr)
		// 农商「收支类型」是文本「收入」/「支出」，金额本身是正数 → 按方向定符号
		direction := importDirectionCode(dirText)
		if direction == DirectionExpense {
			amount = -amount
		} else if direction == DirectionNeutral {
			// 兜底：文本缺失时按金额符号判断
			if amount > 0 {
				direction = DirectionIncome
			} else if amount < 0 {
				direction = DirectionExpense
			}
		}
		balance := bankParseSignedAmount(bankCell(headers, row, colBalance))
		counterpart := bankCell(headers, row, colCounterpart)
		counterAccount := bankCell(headers, row, colCounterAccount)
		seq := strings.TrimSpace(bankCell(headers, row, colNo))
		dateKey := t.Format("20060102150405")
		out = append(out, ParsedRow{
			TxDate:      *t,
			TxDatetime:  t,
			Source:      SourceRCU,
			RawCategory: dirText,
			Counterpart: counterpart,
			Description: counterpart,
			Amount:      amount,
			Direction:   direction,
			Note:        counterAccount,
			TradeNo:     bankDedupKey(dateKey, amount, balance, seq, counterpart, dirText),
			IsEffective: true,
		})
	}
	return out
}

// ── 招商银行 ──────────────────────────────────────────

// bankSplitCounterpart 拆分招行「对手信息」列："户名 账号"（空格分隔），无账号时整段作为户名。
func bankSplitCounterpart(raw string) (name, account string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	idx := strings.LastIndexAny(raw, " \t\u3000")
	if idx <= 0 {
		return raw, ""
	}
	tail := strings.TrimSpace(raw[idx+1:])
	if tail == "" {
		return raw, ""
	}
	for _, r := range tail {
		if r < '0' || r > '9' {
			return raw, ""
		}
	}
	return strings.TrimSpace(raw[:idx]), tail
}

func parseCMBRows(headers []string, grid [][]string) []ParsedRow {
	colDate := bankFindCol(headers, "记账日期", "交易日期")
	colAmount := bankFindCol(headers, "交易金额", "金额")
	colBalance := bankFindCol(headers, "联机余额", "账户余额", "余额")
	colSummary := bankFindCol(headers, "交易摘要", "摘要")
	colCounterpart := bankFindCol(headers, "对手信息", "对方户名")

	out := make([]ParsedRow, 0, len(grid))
	for _, row := range grid {
		dateStr := bankCell(headers, row, colDate)
		amountStr := bankCell(headers, row, colAmount)
		if dateStr == "" && amountStr == "" {
			continue
		}
		t := bankParseDateSmart(dateStr)
		if t == nil {
			continue
		}
		amount := bankParseSignedAmount(amountStr)
		summary := bankCell(headers, row, colSummary)
		direction := DirectionExpense
		if amount > 0 {
			direction = DirectionIncome
		}
		// 朝朝宝（招行版余额宝）与储蓄卡互转：记为中性，由 service 层拆成两条内部划转腿。
		if importIsChaobaoSummary(summary) {
			direction = DirectionNeutral
			if amount < 0 {
				amount = -amount
			}
		}
		balance := bankParseSignedAmount(bankCell(headers, row, colBalance))
		counterpart, counterAccount := bankSplitCounterpart(bankCell(headers, row, colCounterpart))

		dateKey := t.Format("20060102150405")
		out = append(out, ParsedRow{
			TxDate:      *t,
			TxDatetime:  t,
			Source:      SourceCMB,
			RawCategory: summary,
			Counterpart: counterpart,
			Description: summary,
			Amount:      amount,
			Direction:   direction,
			Note:        counterAccount,
			TradeNo:     bankDedupKey(dateKey, amount, balance, "", counterpart, summary),
			IsEffective: true,
		})
	}
	return out
}

// ── 成都农商银行 ──────────────────────────────────────

func parseCDRCBRows(headers []string, grid [][]string) []ParsedRow {
	colSeq := bankFindCol(headers, "序号")
	colSubSeq := bankFindCol(headers, "子序号")
	colDate := bankFindCol(headers, "交易日期")
	colSummary := bankFindCol(headers, "摘要")
	colDebit := bankFindCol(headers, "借方金额")
	colCredit := bankFindCol(headers, "贷方金额")
	colBalance := bankFindCol(headers, "余额")
	colMemo := bankFindCol(headers, "附言")
	colCounterAccount := bankFindCol(headers, "对方账号")
	colCounterpart := bankFindCol(headers, "对方户名")

	out := make([]ParsedRow, 0, len(grid))
	for _, row := range grid {
		dateStr := bankCell(headers, row, colDate)
		if dateStr == "" {
			continue
		}
		t := bankParseDateSmart(dateStr)
		if t == nil {
			continue
		}
		debit := bankParseSignedAmount(bankCell(headers, row, colDebit))
		credit := bankParseSignedAmount(bankCell(headers, row, colCredit))
		amount := -debit
		direction := DirectionExpense
		if credit > 0 {
			amount = credit
			direction = DirectionIncome
		}
		balance := bankParseSignedAmount(bankCell(headers, row, colBalance))
		summary := bankCell(headers, row, colSummary)
		memo := bankCell(headers, row, colMemo)
		counterpart := bankCell(headers, row, colCounterpart)
		counterAccount := bankCell(headers, row, colCounterAccount)
		seq := bankCell(headers, row, colSeq)
		subSeq := bankCell(headers, row, colSubSeq)

		desc := summary
		if memo != "" && memo != summary {
			desc = summary + "(" + memo + ")"
		}
		dateKey := t.Format("20060102150405")
		extra := strings.TrimSpace(seq + "-" + subSeq)
		out = append(out, ParsedRow{
			TxDate:      *t,
			TxDatetime:  t,
			Source:      SourceCDRCB,
			RawCategory: summary,
			Counterpart: counterpart,
			Description: desc,
			Amount:      amount,
			Direction:   direction,
			Note:        counterAccount,
			TradeNo:     bankDedupKey(dateKey, amount, balance, extra, counterpart, summary),
			IsEffective: true,
		})
	}
	return out
}
