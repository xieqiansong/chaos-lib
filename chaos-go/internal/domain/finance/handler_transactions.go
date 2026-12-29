package finance

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/httpx"
	"chaos-go/internal/framework/pagination"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

var txErrRules = []httpx.ErrRule{
	{Err: ErrTransactionNotFound, Status: http.StatusNotFound, Msg: "交易不存在"},
	{Err: ErrInvalidParam, Status: http.StatusBadRequest, Msg: "参数无效"},
	{Err: ErrLinkConflict, Status: http.StatusBadRequest, Msg: "交易已存在划转关联"},
	{Err: ErrDBUnavailable, Status: http.StatusInternalServerError, Msg: "数据库不可用"},
}

// registerTransactionRoutes 注册交易明细路由。
func registerTransactionRoutes(rg *web.RouterGroup) {
	g := crud.RegisterActions[Transaction](rg, "finance-transactions", crud.Opts[Transaction]{
		Searchable:      []string{"counterpart", "description", "note"},
		Sortable:        []string{"id", "tx_date", "amount"},
		DefaultOrder:    "tx_date DESC, id DESC",
		V1ListHandler:   transactionListAction,
		V1CreateHandler: transactionCreateAction,
		// 交易改动影响推算余额（观察点模型）：更新 / 删除后全量重算缓存
		// （create 走 txCreate，已在服务层重算）。家庭数据量级下开销可忽略。
		// BeforeUpdate 占位：避免 AfterUpdate 走“旧版兼容”路径在事务前当作校验执行。
		BeforeUpdate: func(*Transaction) error { return nil },
		AfterUpdate: func(*Transaction) error {
			return resRecomputeAllAccountBalances(context.Background())
		},
		AfterDelete: func(*Transaction) error {
			return resRecomputeAllAccountBalances(context.Background())
		},
	}, nil)
	g.POST("/summary", transactionSummaryAction)
}

type txCreateRequest struct {
	Transaction
	IsEffective *bool `json:"IsEffective"`
}

func txAnyToString(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	}
	return ""
}

// txParamLookup 兼容 query、meta 顶层键及 meta.filter 子对象；多个候选键依次尝试。
func txParamLookup(c *web.Context, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(c.Query(k)); v != "" {
			return v
		}
	}
	meta := envelope.GetMetaMap(c)
	if len(meta) == 0 {
		return ""
	}
	for _, k := range keys {
		if v, ok := meta[k]; ok {
			if s := txAnyToString(v); s != "" {
				return s
			}
		}
	}
	if f, ok := meta["filter"].(map[string]any); ok {
		for _, k := range keys {
			if v, ok := f[k]; ok {
				if s := txAnyToString(v); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func txParseBoolParam(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "1", "yes", "on":
		return true, true
	case "false", "0", "no", "off":
		return false, true
	}
	return false, false
}

func txParseListParams(c *web.Context) (txListParams, error) {
	var p txListParams
	if v := txParamLookup(c, "start", "startDate", "start_date"); v != "" {
		t, err := parseDateParam(v)
		if err != nil || t == nil {
			return p, errors.New("start 日期格式不正确，应为 YYYY-MM-DD")
		}
		d := dateOnly(*t)
		p.Start = &d
	}
	if v := txParamLookup(c, "end", "endDate", "end_date"); v != "" {
		t, err := parseDateParam(v)
		if err != nil || t == nil {
			return p, errors.New("end 日期格式不正确，应为 YYYY-MM-DD")
		}
		d := dateOnly(*t).AddDate(0, 0, 1)
		p.EndExclusive = &d
	}
	p.Source = txParamLookup(c, "source")
	if v := txParamLookup(c, "categoryId", "category_id"); v != "" {
		id, err := strconv.Atoi(v)
		if err != nil || id <= 0 {
			return p, errors.New("categoryId 必须为正整数")
		}
		p.CategoryID = &id
	}
	if v := txParamLookup(c, "accountId", "account_id"); v != "" {
		id, err := strconv.Atoi(v)
		if err != nil || id <= 0 {
			return p, errors.New("accountId 必须为正整数")
		}
		p.AccountID = &id
	}
	if v := txParamLookup(c, "isEffective", "is_effective"); v != "" {
		b, ok := txParseBoolParam(v)
		if !ok {
			return p, errors.New("isEffective 必须为 true 或 false")
		}
		p.IsEffective = &b
	}
	p.Keyword = txParamLookup(c, "keyword")

	page, _ := strconv.Atoi(txParamLookup(c, "page"))
	if page < 1 {
		page = pagination.DefaultPage
	}
	pageSize, _ := strconv.Atoi(txParamLookup(c, "pageSize", "page_size"))
	if pageSize < 1 {
		pageSize = pagination.DefaultPageSize
	}
	if pageSize > pagination.MaxPageSize {
		pageSize = pagination.MaxPageSize
	}
	p.Page = page
	p.PageSize = pageSize
	return p, nil
}

func transactionListAction(c *web.Context) {
	p, err := txParseListParams(c)
	if err != nil {
		renv.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	outs, total, err := txList(c.Request.Context(), p)
	if err != nil {
		httpx.MapError(c, err, txErrRules)
		return
	}
	q := pagination.Query{Page: p.Page, PageSize: p.PageSize}
	renv.Success(c, pagination.New(outs, total, q))
}

func transactionCreateAction(c *web.Context) {
	var req txCreateRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "参数格式错误")
		return
	}
	row := req.Transaction
	row.BaseModel = crud.BaseModel{}
	if req.IsEffective != nil {
		row.IsEffective = *req.IsEffective
	} else {
		row.IsEffective = true
	}
	out, err := txCreate(c.Request.Context(), &row)
	if err != nil {
		httpx.MapError(c, err, txErrRules)
		return
	}
	renv.Success(c, out)
}

type txSummaryRequest struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

func transactionSummaryAction(c *web.Context) {
	var req txSummaryRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	startStr := strings.TrimSpace(req.Start)
	endStr := strings.TrimSpace(req.End)
	if startStr == "" || endStr == "" {
		renv.Error(c, http.StatusBadRequest, "start 和 end 必填")
		return
	}
	start, err := parseDateParam(startStr)
	if err != nil || start == nil {
		renv.Error(c, http.StatusBadRequest, "start 日期格式不正确，应为 YYYY-MM-DD")
		return
	}
	end, err := parseDateParam(endStr)
	if err != nil || end == nil {
		renv.Error(c, http.StatusBadRequest, "end 日期格式不正确，应为 YYYY-MM-DD")
		return
	}
	startD := dateOnly(*start)
	endExclusive := dateOnly(*end).AddDate(0, 0, 1)
	rows, err := txSummary(c.Request.Context(), startD, endExclusive)
	if err != nil {
		httpx.MapError(c, err, txErrRules)
		return
	}
	renv.Success(c, rows)
}
