package finance

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"gorm.io/gorm"
)

// ImportResult 单文件导入结果。
type ImportResult struct {
	Source         string `json:"Source"`
	Total          int    `json:"Total"`
	Imported       int    `json:"Imported"`
	Ineffective    int    `json:"Ineffective"`
	Skipped        int    `json:"Skipped"`
	NeutralSkipped int    `json:"NeutralSkipped"`
	Errors         int    `json:"Errors"`
}

// ImportFileResult 批量导入中单个文件的结果。
type ImportFileResult struct {
	Filename       string `json:"Filename"`
	Ok             bool   `json:"Ok"`
	Source         string `json:"Source,omitempty"`
	Total          int    `json:"Total"`
	Imported       int    `json:"Imported"`
	Ineffective    int    `json:"Ineffective"`
	Skipped        int    `json:"Skipped"`
	NeutralSkipped int    `json:"NeutralSkipped"`
	Errors         int    `json:"Errors"`
	Error          string `json:"Error,omitempty"`
}

// ImportBatchResult 批量导入汇总结果。
type ImportBatchResult struct {
	Total          int                `json:"Total"`
	Imported       int                `json:"Imported"`
	Ineffective    int                `json:"Ineffective"`
	Skipped        int                `json:"Skipped"`
	NeutralSkipped int                `json:"NeutralSkipped"`
	Errors         int                `json:"Errors"`
	Failed         int                `json:"Failed"`
	Files          []ImportFileResult `json:"Files"`
}

// importBadRequestError 解析 / 参数类错误，对外映射为 400（中文提示）。
type importBadRequestError struct {
	msg string
}

func (e *importBadRequestError) Error() string { return e.msg }

func importNewBadRequest(msg string) error { return &importBadRequestError{msg: msg} }

func importValidSource(s string) bool {
	switch s {
	case SourceWechat, SourceAlipay, SourceJD, SourceQQ, SourceICBC, SourceCCB, SourceRCU, SourceCMB, SourceCDRCB:
		return true
	}
	return false
}

// importIsChaobaoSummary 判断招行交易摘要是否为朝朝宝转入/转出（与储蓄卡互转）。
func importIsChaobaoSummary(summary string) bool {
	return strings.Contains(summary, "朝朝宝") && (strings.Contains(summary, "转入") || strings.Contains(summary, "转出"))
}

// importBankAccountID 银行流水必选绑定的账户 ID（由前端在导入弹窗下拉选择）。
// 非银行来源时忽略。
var importBankAccountID *int

// importUpload 上传文件的读取结果。
type importUpload struct {
	Filename string
	Content  []byte
	ReadErr  error
}

// importOne 解析并导入单个账单文件，返回统计结果。
func importOne(ctx context.Context, content []byte, filename, source string) (ImportResult, error) {
	if len(content) == 0 {
		return ImportResult{}, importNewBadRequest("文件为空")
	}
	if !importValidSource(source) {
		return ImportResult{}, importNewBadRequest("source 必须是 微信 / 支付宝 / 京东 / QQ钱包 / 工商银行 / 建设银行 / 贵州农商 / 招商银行 / 成都农商银行")
	}
	detected := detectSource(content, filename, source)

	// 银行流水必须绑定账户
	if SourceIsBank(detected) {
		if importBankAccountID == nil || *importBankAccountID <= 0 {
			return ImportResult{}, importNewBadRequest("银行流水必须选择绑定账户")
		}
	}

	var rows []ParsedRow
	var err error
	if strings.HasSuffix(strings.ToLower(filename), ".xlsx") ||
		(len(content) >= 2 && content[0] == 'P' && content[1] == 'K') {
		rows, err = parseXLSX(content, detected)
	} else {
		rows, err = parseCSV(content, detected)
	}
	if err != nil {
		return ImportResult{}, importNewBadRequest("解析失败: " + err.Error())
	}
	if len(rows) == 0 {
		return ImportResult{}, importNewBadRequest("未解析出有效交易记录，请检查文件格式是否为支持的账单导出")
	}

	result, err := importParsedRows(ctx, rows)
	if err != nil {
		return ImportResult{}, err
	}
	result.Source = detected
	return result, nil
}

// importBatch 批量导入；单个文件失败不影响其余文件（逐文件独立事务）。
// bankAccountID：银行流水必选绑定的账户 ID，非银行来源传 nil。
func importBatch(ctx context.Context, files []importUpload, source string, bankAccountID *int) ImportBatchResult {
	// 银行账户绑定是进程级状态，importOne 内部读取；在批量入口统一设置。
	prevBankID := importBankAccountID
	importBankAccountID = bankAccountID
	defer func() { importBankAccountID = prevBankID }()

	out := ImportBatchResult{Files: make([]ImportFileResult, 0, len(files))}
	for _, up := range files {
		if up.ReadErr != nil {
			out.Failed++
			out.Files = append(out.Files, ImportFileResult{
				Filename: up.Filename, Ok: false, Error: "读取文件失败",
			})
			continue
		}
		r, err := importOne(ctx, up.Content, up.Filename, source)
		if err != nil {
			msg := err.Error()
			var bad *importBadRequestError
			if !errors.As(err, &bad) {
				slog.Error("finance import: 导入文件失败", "filename", up.Filename, "err", err)
				msg = "导入失败"
			}
			out.Failed++
			out.Files = append(out.Files, ImportFileResult{
				Filename: up.Filename, Ok: false, Error: msg,
			})
			continue
		}
		out.Total += r.Total
		out.Imported += r.Imported
		out.Ineffective += r.Ineffective
		out.Skipped += r.Skipped
		out.NeutralSkipped += r.NeutralSkipped
		out.Errors += r.Errors
		out.Files = append(out.Files, ImportFileResult{
			Filename:       up.Filename,
			Ok:             true,
			Source:         r.Source,
			Total:          r.Total,
			Imported:       r.Imported,
			Ineffective:    r.Ineffective,
			Skipped:        r.Skipped,
			NeutralSkipped: r.NeutralSkipped,
			Errors:         r.Errors,
		})
	}
	return out
}

// importRunner 单文件导入的事务内上下文（缓存分类、账户，避免 N+1）。
type importRunner struct {
	tx          *gorm.DB
	expenseCats []Category
	incomeCats  []Category
	accounts    []Account
}

// importParsedRows 将解析后的行全部写入数据库（单文件事务）：去重、分类、建卡、绑定账户与内部划转。
func importParsedRows(ctx context.Context, rows []ParsedRow) (ImportResult, error) {
	g, err := db(ctx)
	if err != nil {
		return ImportResult{}, err
	}
	res := ImportResult{Total: len(rows)}

	err = g.Transaction(func(tx *gorm.DB) error {
		var categories []Category
		if err := tx.Find(&categories).Error; err != nil {
			return err
		}
		run := &importRunner{tx: tx}
		for _, c := range categories {
			switch c.Kind {
			case CategoryKindExpense:
				run.expenseCats = append(run.expenseCats, c)
			case CategoryKindIncome:
				run.incomeCats = append(run.incomeCats, c)
			}
		}
		if err := tx.Find(&run.accounts).Error; err != nil {
			return err
		}

		tradeSet := map[string]bool{}
		var existingNos []string
		if err := tx.Model(&Transaction{}).Where("trade_no <> ''").Pluck("trade_no", &existingNos).Error; err != nil {
			return err
		}
		for _, tn := range existingNos {
			if tn != "" {
				tradeSet[tn] = true
			}
		}

		for _, row := range rows {
			if row.TradeNo != "" && tradeSet[row.TradeNo] {
				res.Skipped++
				continue
			}

			direction := row.Direction
			if direction != DirectionExpense && direction != DirectionIncome {
				direction = DirectionNeutral
			}
			var accountID, transferToID, catID *int
			if SourceIsBank(row.Source) {
				// 银行流水：账户由用户在导入弹窗必选绑定，不做 PaymentMethod 推断；
				// 银行流水全部记为 expense/income，不做中性划转处理。
				// 例外：招行朝朝宝（类似余额宝）与储蓄卡互转，拆成两腿内部划转。
				if row.Source == SourceCMB && direction == DirectionNeutral && importIsChaobaoSummary(row.RawCategory) {
					cbID, err := run.importEnsureAccount(row.Source, "朝朝宝")
					if err != nil {
						return err
					}
					if strings.Contains(row.RawCategory, "转入") {
						accountID = importBankAccountID
						transferToID = cbID
					} else {
						accountID = cbID
						transferToID = importBankAccountID
					}
				} else {
					accountID = importBankAccountID
					cats := run.incomeCats
					if row.Amount < 0 {
						cats = run.expenseCats
					}
					catID = importMatchCategory(row.RawCategory, cats)
					if catID == nil {
						catID = importMatchByName(row.Counterpart, cats)
					}
					if catID == nil {
						catID = importMatchByName(row.Description, cats)
					}
				}
			} else if direction == DirectionNeutral {
				var err error
				accountID, transferToID, err = run.importResolveTransferAccounts(row)
				if err != nil {
					return err
				}
			} else {
				if row.Source == SourceQQ && row.PaymentMethod == "其他" {
					accountID = nil
				} else {
					var err error
					accountID, err = run.importEnsureAccount(row.Source, row.PaymentMethod)
					if err != nil {
						return err
					}
				}
				cats := run.incomeCats
				if row.Amount < 0 {
					cats = run.expenseCats
				}
				catID = importMatchCategory(row.RawCategory, cats)
				if catID == nil {
					catID = importMatchByName(row.Counterpart, cats)
				}
				if catID == nil {
					catID = importMatchByName(row.Description, cats)
				}
			}

			txRow := Transaction{
				TxDate:              row.TxDate,
				TxDatetime:          row.TxDatetime,
				Source:              row.Source,
				RawCategory:         row.RawCategory,
				CategoryID:          catID,
				Counterpart:         row.Counterpart,
				Description:         row.Description,
				Amount:              round2(row.Amount),
				Direction:           direction,
				TransferToAccountID: transferToID,
				Note:                row.Note,
				AccountID:           accountID,
				TradeNo:             row.TradeNo,
				MerchantNo:          row.MerchantNo,
				Status:              row.Status,
				IsEffective:         row.IsEffective,
				PaymentMethod:       row.PaymentMethod,
				DedupKey:            row.TradeNo, // 银行流水的 TradeNo 即去重哈希；钱包类为空串不影响
			}
			if err := tx.Create(&txRow).Error; err != nil {
				return err
			}
			if txRow.TradeNo != "" {
				tradeSet[txRow.TradeNo] = true
			}
			res.Imported++
			if !row.IsEffective {
				res.Ineffective++
			}
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, err
	}

	updated, err := importSyncRefundEffectiveness(ctx)
	if err != nil {
		return ImportResult{}, err
	}
	res.Ineffective += updated

	// 观察点模型：导入改变了账户净流，导入完成后重算全部账户的推算余额缓存；
	// 失败不影响导入结果（下次观察点操作 / 交易变动会再次重算）。
	if err := resRecomputeAllAccountBalances(ctx); err != nil {
		slog.Warn("finance: 导入后重算账户余额缓存失败", "err", err)
	}
	// 跨账单源内部划转自动配对（银行流水腿 × 钱包到账腿）：全量幂等，
	// 已关联的行跳过；失败不影响导入结果，可从明细页手动触发。
	if _, err := LinkAutoPair(ctx); err != nil {
		slog.Warn("finance: 导入后自动配对内部划转失败", "err", err)
	}
	return res, nil
}

func (r *importRunner) importFindAccountByName(name string) *int {
	for i := range r.accounts {
		if r.accounts[i].Name == name {
			id := r.accounts[i].ID
			return &id
		}
	}
	return nil
}

func (r *importRunner) importFindAccountByBankType(bank, accType string) *int {
	for i := range r.accounts {
		if r.accounts[i].Bank == bank && r.accounts[i].Type == accType {
			id := r.accounts[i].ID
			return &id
		}
	}
	return nil
}

// importEnsureAccount 根据支付方式自动挂接 imported 账户。
// 流程：按 Source+Name 精确匹配 → 按尾号+类型猜绑（跨平台同卡归并到同一 imported 账户）→
// 都未命中则新建 imported 账户（Kind=imported, Source=当前平台, ParentID=nil=待整理）。
// source 为账单来源平台（微信 / 支付宝 / QQ钱包 / ...）。
func (r *importRunner) importEnsureAccount(source, paymentMethod string) (*int, error) {
	if paymentMethod == "" || paymentMethod == "/" {
		return nil, nil
	}
	parsed := importParsePaymentMethod(paymentMethod)
	if parsed == nil {
		return nil, nil
	}

	// 1) 同平台同叫法精确匹配（Name 唯一，含原文差异）
	if id := r.importFindAccountByName(parsed.Name); id != nil {
		return id, nil
	}
	// 2) 按尾号 + 类型猜绑（首次导入该卡时，微信/支付宝/QQ 各自叫法不同，靠尾号归并到同一 imported 账户）
	if parsed.Last4 != "" {
		for i := range r.accounts {
			if r.accounts[i].Last4 == parsed.Last4 && r.accounts[i].Type == parsed.Type {
				id := r.accounts[i].ID
				return &id, nil
			}
		}
	}
	// 3) 仅「纯银行名」支付方式（QQ 钱包导出常只有"工商银行"无尾号）按银行 + 类型匹配已有账户
	if parsed.BankNameOnly && parsed.Bank != "" && parsed.Bank != "未知" {
		if id := r.importFindAccountByBankType(parsed.Bank, parsed.Type); id != nil {
			return id, nil
		}
	}

	// 4) 都未命中：新建 imported 账户（待整理，等待用户挂载到真实账户）
	acc := Account{
		Name:        parsed.Name,
		Bank:        parsed.Bank,
		Kind:        AccountKindImported,
		Source:      source,
		ParentID:    nil,
		Type:        parsed.Type,
		Last4:       parsed.Last4,
		Balance:     0,
		CreditLimit: 0,
		BillingDay:  1,
		DueDay:      10,
		Note:        "导入账单自动识别，待挂载到真实账户",
		Archived:    false,
	}
	if err := r.tx.Create(&acc).Error; err != nil {
		return nil, err
	}
	r.accounts = append(r.accounts, acc)
	id := acc.ID
	return &id, nil
}

// importFindAccountByPaymentMethod 按支付方式查找已有 imported 账户，找不到则创建。
func (r *importRunner) importFindAccountByPaymentMethod(source, paymentMethod string) (*int, error) {
	return r.importEnsureAccount(source, paymentMethod)
}

// resolveTransferAccounts 解析中性交易的转出 / 转入账户。
func (r *importRunner) importResolveTransferAccounts(row ParsedRow) (*int, *int, error) {
	raw := row.RawCategory
	pm := row.PaymentMethod

	if row.Source == SourceAlipay {
		fromPM, toPM := importAlipayTransferPair(row.Description, pm)
		var fromID, toID *int
		var err error
		if fromPM != "" {
			fromID, err = r.importFindAccountByPaymentMethod(row.Source, fromPM)
			if err != nil {
				return nil, nil, err
			}
		}
		if toPM != "" {
			toID, err = r.importFindAccountByPaymentMethod(row.Source, toPM)
			if err != nil {
				return nil, nil, err
			}
		}
		return fromID, toID, nil
	}

	if row.Source == SourceQQ {
		qqID, err := r.importEnsureAccount(row.Source, "QQ钱包余额")
		if err != nil {
			return nil, nil, err
		}
		switch raw {
		case "提现":
			if pm != "" && pm != "/" {
				dst, err := r.importFindAccountByPaymentMethod(row.Source, pm)
				if err != nil {
					return nil, nil, err
				}
				return qqID, dst, nil
			}
			return qqID, nil, nil
		case "充值":
			if pm != "" && pm != "/" && pm != "其他" && pm != "余额支付" {
				src, err := r.importFindAccountByPaymentMethod(row.Source, pm)
				if err != nil {
					return nil, nil, err
				}
				return src, qqID, nil
			}
			return nil, qqID, nil
		default:
			return qqID, nil, nil
		}
	}

	if strings.HasPrefix(raw, "转入零钱通-来自") {
		src := strings.TrimSpace(strings.TrimPrefix(raw, "转入零钱通-来自"))
		if src == "" {
			src = pm
		}
		fromID, err := r.importEnsureAccount(row.Source, src)
		if err != nil {
			return nil, nil, err
		}
		toID, err := r.importEnsureAccount(row.Source, "零钱通")
		if err != nil {
			return nil, nil, err
		}
		return fromID, toID, nil
	}
	if strings.HasPrefix(raw, "零钱通转出-到") {
		dst := strings.TrimSpace(strings.TrimPrefix(raw, "零钱通转出-到"))
		fromID, err := r.importEnsureAccount(row.Source, "零钱通")
		if err != nil {
			return nil, nil, err
		}
		toID, err := r.importEnsureAccount(row.Source, dst)
		if err != nil {
			return nil, nil, err
		}
		return fromID, toID, nil
	}
	if raw == "零钱提现" {
		fromID, err := r.importEnsureAccount(row.Source, "零钱")
		if err != nil {
			return nil, nil, err
		}
		toID, err := r.importEnsureAccount(row.Source, pm)
		if err != nil {
			return nil, nil, err
		}
		return fromID, toID, nil
	}
	if raw == "零钱充值" {
		fromID, err := r.importEnsureAccount(row.Source, pm)
		if err != nil {
			return nil, nil, err
		}
		toID, err := r.importEnsureAccount(row.Source, "零钱")
		if err != nil {
			return nil, nil, err
		}
		return fromID, toID, nil
	}
	// 其他中性交易（支付宝"不计收支"、信用卡还款等）：按支付方式绑定转出账户
	if pm != "" && pm != "/" {
		fromID, err := r.importEnsureAccount(row.Source, pm)
		if err != nil {
			return nil, nil, err
		}
		return fromID, nil, nil
	}
	return nil, nil, nil
}

// importAlipayTransferPair 支付宝「不计收支」内部划转的 (转出支付方式, 转入支付方式)，空串表示账外 / 外部。
func importAlipayTransferPair(description, paymentMethod string) (string, string) {
	d := description
	pm := paymentMethod
	switch {
	case strings.Contains(d, "更换货基"):
		return "", ""
	case strings.Contains(d, "账户结息"):
		return "", "账户余额"
	case strings.Contains(d, "余额升级服务收益发放"):
		return "", "账户余额"
	case strings.Contains(d, "收益发放"):
		return "", "余额宝"
	case strings.HasPrefix(d, "退款"):
		if pm == "" {
			return "", "账户余额"
		}
		return "", pm
	case strings.Contains(d, "买入退款"):
		return "", "余额宝"
	case strings.Contains(d, "备用金取出至余额"):
		return "", "账户余额"
	case strings.Contains(d, "余额宝-单次转入") || strings.Contains(d, "余额宝-自动转入"):
		return pm, "余额宝"
	case strings.Contains(d, "余额宝-转出到银行卡"):
		return "余额宝", pm
	case strings.Contains(d, "余额宝-转出到余额"):
		return "余额宝", "账户余额"
	case strings.Contains(d, "充值-普通充值") || strings.Contains(d, "充值到余额"):
		from := pm
		if pm == "余额" || pm == "账户余额" {
			from = ""
		}
		return from, "账户余额"
	case strings.Contains(d, "充值"):
		return pm, ""
	case strings.Contains(d, "提现"):
		to := pm
		if pm == "余额" || pm == "账户余额" || pm == "" {
			to = ""
		}
		return "账户余额", to
	case strings.Contains(d, "转账到银行卡"):
		return pm, ""
	case strings.Contains(d, "还款-花呗") || strings.Contains(d, "花呗主动还款") ||
		strings.Contains(d, "花呗自动还款") || strings.Contains(d, "自动还款-花呗"):
		return pm, "支付宝花呗"
	case strings.Contains(d, "卖出") || strings.Contains(d, "理财赎回"):
		return "", "余额宝"
	case strings.Contains(d, "买入") || strings.Contains(d, "申购"):
		return "余额宝", ""
	case d == "收款":
		return "", "账户余额"
	default:
		return pm, ""
	}
}

// importSyncRefundEffectiveness 退款行若对应的原交易不生效（关闭 / 失败等），退款行也标记为不生效。
//
// 支付宝退款单号通常为「原交易订单号_退款后缀」，通过下划线前缀关联原交易；微信退款是独立单号，不会误伤。
func importSyncRefundEffectiveness(ctx context.Context) (int, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	var rows []Transaction
	if err := g.Find(&rows).Error; err != nil {
		return 0, err
	}
	effectiveMap := make(map[string]bool, len(rows))
	for _, t := range rows {
		if t.TradeNo != "" {
			effectiveMap[t.TradeNo] = t.IsEffective
		}
	}
	updated := 0
	for i := range rows {
		t := &rows[i]
		if !t.IsEffective {
			continue
		}
		tn := t.TradeNo
		if !strings.Contains(tn, "_") {
			continue
		}
		isRefund := (t.Status != "" && strings.Contains(t.Status, "退款")) ||
			strings.HasPrefix(t.Description, "退款")
		if !isRefund {
			continue
		}
		origTN := tn[:strings.Index(tn, "_")]
		if v, ok := effectiveMap[origTN]; ok && !v {
			if err := g.Model(&Transaction{}).Where("id = ?", t.ID).Update("is_effective", false).Error; err != nil {
				return 0, err
			}
			updated++
		}
	}
	return updated, nil
}
