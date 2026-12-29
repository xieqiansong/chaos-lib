package finance

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// ParsedRow 账单解析后的单条交易（尚未入库）。
type ParsedRow struct {
	TxDate        time.Time
	TxDatetime    *time.Time
	Source        string
	RawCategory   string
	Counterpart   string
	Description   string
	Amount        float64
	Note          string
	TradeNo       string
	Direction     string // expense / income / neutral
	PaymentMethod string
	Status        string
	MerchantNo    string
	IsEffective   bool
}

// importHeaderKeywords 用于定位 CSV 表头的特征列（按命中数量打分，避免把说明行当成表头）。
var importHeaderKeywords = []string{
	"交易时间", "交易创建时间", "付款时间", "收/支", "金额",
	"交易对方", "商品说明", "商品名称", "交易号", "交易订单号",
	"交易单号", "当前状态", "交易状态", "交易分类", "支付方式",
}

var importAmountRe = regexp.MustCompile(`[-+]?\d+\.?\d*`)
var importQQRefundRe = regexp.MustCompile(`有退款([\d.]+)元`)
var importDCEPRe = regexp.MustCompile(`^数字人民币-(.+?)钱包\((\d+)\)`)
var importBankCardRe = regexp.MustCompile(`^(.+?)(信用卡|储蓄卡)\((\d+)\)`)
var importCreditInstallmentRe = regexp.MustCompile(`信用卡分期\((\d+)\)\s*\d+期`)
var importDebitInstallmentRe = regexp.MustCompile(`储蓄卡分期\((\d+)\)\s*\d+期`)

var importDatetimeLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006/01/02 15:04:05",
	"2006/01/02 15:04",
	"2006-01-02",
	"2006/01/02",
	"2006.01.02",
}

// importDirectionCode 将账单中的中文方向转为模型代码。
func importDirectionCode(zh string) string {
	switch zh {
	case "收入":
		return DirectionIncome
	case "支出":
		return DirectionExpense
	default:
		return DirectionNeutral
	}
}

// importIsStatusEffective 这些状态说明交易未真正完成，保留入库但不参与统计。
func importIsStatusEffective(status string) bool {
	if status == "" {
		return true
	}
	for _, kw := range []string{"关闭", "失败", "撤销", "冻结"} {
		if strings.Contains(status, kw) {
			return false
		}
	}
	return true
}

// importDecodeUTF8 解码 UTF-8（容忍 BOM）；非合法 UTF-8 返回 false。
func importDecodeUTF8(b []byte) (string, bool) {
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	if utf8.Valid(b) {
		return string(b), true
	}
	return "", false
}

// importDecodeContent 编码探测顺序：utf-8-sig → utf-8 → gbk → gb18030 → gb2312(GBK 兼容) → 替换非法字节。
func importDecodeContent(b []byte) string {
	if s, ok := importDecodeUTF8(b); ok {
		return s
	}
	if out, err := simplifiedchinese.GBK.NewDecoder().Bytes(b); err == nil {
		return string(out)
	}
	if out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(b); err == nil {
		return string(out)
	}
	return string(bytes.ToValidUTF8(b, []byte("\uFFFD")))
}

// importDecodeHead 解码文件头文本用于平台识别；失败返回 false。
func importDecodeHead(head []byte) (string, bool) {
	if s, ok := importDecodeUTF8(head); ok {
		return s, true
	}
	if out, err := simplifiedchinese.GBK.NewDecoder().Bytes(head); err == nil {
		return string(out), true
	}
	if out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(head); err == nil {
		return string(out), true
	}
	return "", false
}

// detectSource 按文件名或文件头自动判断平台，兼容用户手工选错平台的情况。
func detectSource(content []byte, filename, fallback string) string {
	name := strings.ToLower(filename)
	if strings.Contains(name, "qq") {
		return SourceQQ
	}
	if strings.Contains(name, "微信") || strings.Contains(name, "wechat") {
		return SourceWechat
	}
	if strings.Contains(name, "支付宝") || strings.Contains(name, "alipay") {
		return SourceAlipay
	}
	if strings.Contains(name, "京东") || strings.Contains(name, "jd") {
		return SourceJD
	}
	// 银行流水：按文件名关键词识别（优先级高于内容探测，避免与钱包类混淆）
	if strings.Contains(name, "工商银行") || strings.Contains(name, "icbc") {
		return SourceICBC
	}
	if strings.Contains(name, "建设银行") || strings.Contains(name, "ccb") {
		return SourceCCB
	}
	if strings.Contains(name, "贵州农商") || strings.Contains(name, "联合银行") || strings.Contains(name, "rcu") {
		return SourceRCU
	}
	if strings.Contains(name, "招商银行") || strings.Contains(name, "cmb") {
		return SourceCMB
	}
	if strings.Contains(name, "成都农村商业银行") || strings.Contains(name, "成都农商") || strings.Contains(name, "cdrcb") {
		return SourceCDRCB
	}

	head := content
	if len(head) > 8192 {
		head = head[:8192]
	}
	text, ok := importDecodeHead(head)
	if !ok {
		return fallback
	}
	switch {
	case strings.Contains(text, "QQ钱包账单"):
		return SourceQQ
	case strings.Contains(text, "微信支付账单") || strings.Contains(text, "微信昵称"):
		return SourceWechat
	case strings.Contains(text, "支付宝"):
		return SourceAlipay
	case strings.Contains(text, "京东"):
		return SourceJD
	}
	return fallback
}

// parseCSV 解析 CSV / TSV 账单内容（支付宝 / 京东 / 旧版微信 / QQ钱包）。
func parseCSV(content []byte, source string) ([]ParsedRow, error) {
	text := importDecodeContent(content)
	lines := importSplitLines(text)

	headerIdx, bestScore := -1, 0
	limit := len(lines)
	if limit > 200 {
		limit = 200
	}
	for i := 0; i < limit; i++ {
		line := lines[i]
		if !strings.Contains(line, ",") && !strings.Contains(line, "\t") {
			continue
		}
		score := 0
		for _, kw := range importHeaderKeywords {
			if strings.Contains(line, kw) {
				score++
			}
		}
		if score > bestScore {
			headerIdx, bestScore = i, score
		}
	}
	if headerIdx < 0 || bestScore < 3 {
		return nil, errors.New("无法识别 CSV 表头，请确认文件格式")
	}

	headerLine := lines[headerIdx]
	delimiter := ','
	if strings.Count(headerLine, "\t") > strings.Count(headerLine, ",") {
		delimiter = '\t'
	}
	dataText := strings.Join(lines[headerIdx:], "\n")

	reader := csv.NewReader(strings.NewReader(dataText))
	reader.Comma = delimiter
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1
	headerRec, err := reader.Read()
	if err != nil {
		return nil, err
	}
	headers := make([]string, len(headerRec))
	for i, h := range headerRec {
		headers[i] = strings.TrimSpace(h)
	}

	dicts := make([]importDictRow, 0)
	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		m := make(importDictRow, len(headers))
		for i, h := range headers {
			val := ""
			if i < len(rec) {
				val = rec[i]
			}
			m[h] = val
		}
		dicts = append(dicts, m)
	}

	switch source {
	case SourceWechat:
		return parseWechatRows(headers, importMapsToGrid(headers, dicts), source), nil
	case SourceAlipay:
		return parseAlipayRows(headers, dicts, source), nil
	case SourceQQ:
		return parseQQRows(headers, dicts, source), nil
	default:
		return parseJDRows(headers, dicts, source), nil
	}
}

func importSplitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Split(text, "\n")
}

// importDictRow 以清洗后的表头为键的数据行。
type importDictRow map[string]string

func importDictCell(row importDictRow, key string) string {
	if row == nil || key == "" {
		return ""
	}
	return strings.TrimSpace(row[key])
}

// importMapsToGrid 将字典行按表头顺序对齐为字符串网格，供微信解析器复用。
func importMapsToGrid(headers []string, rows []importDictRow) [][]string {
	out := make([][]string, 0, len(rows))
	for _, m := range rows {
		r := make([]string, len(headers))
		for i, h := range headers {
			r[i] = m[h]
		}
		out = append(out, r)
	}
	return out
}

// importFindCol 列名模糊匹配：遍历 headers，再遍历 keywords（与 Python _find_col 顺序一致）。
func importFindCol(headers []string, keywords ...string) string {
	for _, h := range headers {
		hl := strings.ToLower(strings.TrimSpace(h))
		for _, kw := range keywords {
			if strings.Contains(hl, kw) {
				return h
			}
		}
	}
	return ""
}

func importColIndex(headers []string, name string) int {
	if name == "" {
		return -1
	}
	for i, h := range headers {
		if h == name {
			return i
		}
	}
	return -1
}

func importGridCell(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

// importParseAmount 清洗金额：去 ¥ / 逗号，取第一个带符号数字。
func importParseAmount(s string) float64 {
	s = strings.ReplaceAll(s, "¥", "")
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, "，", "")
	s = strings.TrimSpace(s)
	m := importAmountRe.FindString(s)
	if m == "" {
		return 0
	}
	v, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return 0
	}
	return v
}

// importExcelSerialTime 将 Excel 1900 日期序列号转为时间（基准 1899-12-30）。
func importExcelSerialTime(serial float64) time.Time {
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.Local)
	secs := math.Round(serial * 86400)
	return base.Add(time.Duration(secs) * time.Second)
}

// importParseDateTime 解析账单时间，保留时分秒（兼容 Excel 序列号 20000~80000）。
func importParseDateTime(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		if f >= 20000 && f <= 80000 {
			t := importExcelSerialTime(f)
			return &t
		}
	}
	for _, layout := range importDatetimeLayouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return &t
		}
	}
	return nil
}

// importParseDate 解析账单日期（截断到当天零点）。
func importParseDate(s string) *time.Time {
	dt := importParseDateTime(s)
	if dt == nil {
		return nil
	}
	d := dateOnly(*dt)
	return &d
}

// importPaymentMethodInfo 支付方式解析结果。
type importPaymentMethodInfo struct {
	Bank  string
	Type  string // debit / credit
	Last4 string
	Name  string
	// BankNameOnly 支付方式仅为银行名（如 QQ 钱包导出的“工商银行”），无卡号尾号。
	// 仅此类允许按「银行 + 类型」模糊匹配已有账户；
	// 钱包类（零钱 / 零钱通 / 余额宝等）名称唯一，各自独立建户，不做银行级合并。
	BankNameOnly bool
}

// importNormalizeBank 归一化银行名：去「中国」前缀（中国银行保留）、去空白。
// 支付宝常输出「中国工商银行」，微信输出「工商银行」，归一成同一 key。
func importNormalizeBank(bank string) string {
	b := strings.TrimSpace(bank)
	if strings.HasPrefix(b, "中国") && b != "中国银行" {
		b = strings.TrimPrefix(b, "中国")
	}
	return b
}

var importBankOnlyNames = map[string]bool{
	"工商银行": true, "中国工商银行": true, "建设银行": true, "中国建设银行": true,
	"农业银行": true, "中国农业银行": true, "中国银行": true, "招商银行": true,
	"交通银行": true, "邮储银行": true, "中国邮政储蓄银行": true,
	"贵州农信": true, "贵州农商银行": true,
}

var importNoAccountPaymentMethods = map[string]bool{
	"微信支付": true, "余额": true, "京东余额": true, "白条": true,
	"京东白条": true, "京豆": true, "E卡": true, "京东E卡": true,
}

// importParsePaymentMethod 从支付方式解析出银行卡 / 钱包信息，返回 nil 表示不建卡。
func importParsePaymentMethod(pm string) *importPaymentMethodInfo {
	if pm == "" || pm == "/" {
		return nil
	}
	pm = strings.TrimSpace(pm)

	if pm == "零钱" || pm == "零钱通" {
		return &importPaymentMethodInfo{Bank: "微信", Type: AccountTypeDebit, Last4: "", Name: "微信" + pm}
	}
	if pm == "QQ钱包余额" || pm == "QQ钱包" || pm == "QQ余额" {
		return &importPaymentMethodInfo{Bank: "QQ", Type: AccountTypeDebit, Last4: "", Name: "QQ钱包余额"}
	}
	if importBankOnlyNames[pm] {
		bank := pm
		if strings.HasPrefix(pm, "中国") && pm != "中国银行" {
			bank = strings.TrimPrefix(pm, "中国")
		}
		return &importPaymentMethodInfo{Bank: bank, Type: AccountTypeDebit, Last4: "", Name: pm, BankNameOnly: true}
	}
	if pm == "账户余额" || pm == "账户余额(个人余额)" || pm == "余额" {
		return &importPaymentMethodInfo{Bank: "支付宝", Type: AccountTypeDebit, Last4: "", Name: "支付宝余额"}
	}
	if pm == "余额宝" {
		return &importPaymentMethodInfo{Bank: "支付宝", Type: AccountTypeDebit, Last4: "", Name: "余额宝"}
	}
	if pm == "朝朝宝" || pm == "招商银行朝朝宝" {
		return &importPaymentMethodInfo{Bank: "招商银行", Type: AccountTypeDebit, Last4: "", Name: "朝朝宝"}
	}
	if strings.Contains(pm, "花呗") {
		return &importPaymentMethodInfo{Bank: "支付宝", Type: AccountTypeCredit, Last4: "", Name: "支付宝花呗"}
	}
	if strings.Contains(pm, "骑行卡") {
		return nil
	}
	if importNoAccountPaymentMethods[pm] {
		return nil
	}
	if strings.Contains(pm, "花呗分期") {
		return nil
	}

	if m := importDCEPRe.FindStringSubmatch(pm); m != nil {
		bank, last4 := m[1], m[2]
		return &importPaymentMethodInfo{
			Bank: bank, Type: AccountTypeDebit, Last4: last4,
			Name: fmt.Sprintf("%s数字人民币钱包(%s)", bank, last4),
		}
	}
	if m := importBankCardRe.FindStringSubmatch(pm); m != nil {
		bank, cardTypeName, last4 := m[1], m[2], m[3]
		accountType := AccountTypeDebit
		if cardTypeName == "信用卡" {
			accountType = AccountTypeCredit
		}
		return &importPaymentMethodInfo{Bank: bank, Type: accountType, Last4: last4, Name: pm}
	}

	return &importPaymentMethodInfo{Bank: "未知", Type: AccountTypeDebit, Last4: "", Name: pm}
}

func importFirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
