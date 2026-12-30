package finance

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/httpx"
	"chaos-go/internal/framework/pagination"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

var resErrRules = []httpx.ErrRule{
	{Err: ErrAccountNotFound, Status: http.StatusNotFound, Msg: "账户不存在"},
	{Err: ErrInstallmentNotFound, Status: http.StatusNotFound, Msg: "分期不存在"},
	{Err: ErrCategoryNotFound, Status: http.StatusNotFound, Msg: "分类不存在"},
	{Err: ErrDepositNotFound, Status: http.StatusNotFound, Msg: "记录不存在"},
	{Err: ErrDebtNotFound, Status: http.StatusNotFound, Msg: "债务不存在"},
	{Err: ErrIncomeNotFound, Status: http.StatusNotFound, Msg: "收入不存在"},
	{Err: ErrAssetNotFound, Status: http.StatusNotFound, Msg: "物品不存在"},
	{Err: ErrObserveNotFound, Status: http.StatusNotFound, Msg: "观察点不存在"},
	{Err: ErrObserveDuplicate, Status: http.StatusBadRequest, Msg: "该日期已存在观察点"},
	{Err: ErrInvalidParam, Status: http.StatusBadRequest, Msg: "参数无效"},
}

// registerResourceRoutes 注册基础资源路由（分类 / 账户 / 分期 / 收入 / 存款 / 债务 / 物品资产）。
func registerResourceRoutes(rg *web.RouterGroup) {
	crud.RegisterActions[Category](rg, "finance-categories", crud.Opts[Category]{
		Searchable:   []string{"name"},
		Sortable:     []string{"id", "kind", "name"},
		DefaultOrder: "kind ASC, id ASC",
		BeforeCreate: func(row *Category) error {
			return resCheckCategoryDuplicate(context.Background(), row, 0)
		},
	}, nil)

	accountsGroup := crud.RegisterActions[Account](rg, "finance-accounts", crud.Opts[Account]{
		Searchable:    []string{"name", "bank", "note"},
		Sortable:      []string{"id", "type", "balance"},
		V1ListHandler: accountListAction,
		// Balance 是推算余额的系统缓存（最新观察点 + 点后净流），不接受客户端写入：
		// 创建时归零，更新时 Protected；真实余额只能通过观察点录入。
		BeforeCreate: func(row *Account) error {
			row.Balance = 0
			row.LqtYield = 0
			return nil
		},
		// Kind 从 imported 改成 real 时，当前账户不再是「别人的子通道」——同步清空 ParentID。
		// 走 AfterUpdate（commit 之后）：row 已重读为最新行，Kind=real 且 ParentID 非空即触发；
		// 幂等，不影响原本 ParentID 就是 NULL 的 real 账户。原本挂在它名下的子账户不动。
		AfterUpdate: func(row *Account) error {
			if row.Kind == AccountKindReal && row.ParentID != nil {
				return resUnbindAccountRepo(context.Background(), row.ID)
			}
			return nil
		},
		Protected: []string{"Balance", "LqtYield"},
		AfterDelete: func(row *Account) error {
			if err := resCascadeDeleteAccountInstallments(context.Background(), row.ID); err != nil {
				return err
			}
			return resSoftDeleteObservesByAccount(context.Background(), row.ID)
		},
	}, nil)
	accountsGroup.POST("/reconcile", accountReconcileAction)
	accountsGroup.POST("/unbind", accountUnbindAction)

	// 余额观察点：真实余额快照，create 走自定义校验（日期解析 / 同日去重 / 事后重算缓存），
	// list / update / delete 走通用 CRUD；update / delete 后同样重算缓存。
	observesGroup := crud.RegisterActions[BalanceObserve](rg, "finance-observes", crud.Opts[BalanceObserve]{
		Searchable:      []string{"note"},
		Sortable:        []string{"id", "observed_at", "balance"},
		DefaultOrder:    "observed_at DESC, id DESC",
		Filterable:      []string{"account_id", "source"},
		V1CreateHandler: observeCreateAction,
		// BeforeUpdate 占位：避免 AfterUpdate 走“旧版兼容”路径在事务前当作校验执行
		BeforeUpdate: func(*BalanceObserve) error { return nil },
		AfterUpdate: func(row *BalanceObserve) error {
			return resRecomputeAccountBalance(context.Background(), row.AccountID)
		},
		AfterDelete: func(row *BalanceObserve) error {
			return resRecomputeAccountBalance(context.Background(), row.AccountID)
		},
	}, nil)
	observesGroup.POST("/analysis", observeAnalysisAction)

	installmentsGroup := crud.RegisterActions[Installment](rg, "finance-installments", crud.Opts[Installment]{
		Searchable:   []string{"title", "note"},
		Sortable:     []string{"id", "start_date", "total_amount"},
		DefaultOrder: "start_date DESC, id DESC",
		Filterable:   []string{"account_id", "status"},
		ToResponse: func(rows []*Installment) any {
			return resInstallmentOuts(rows, time.Now())
		},
		BeforeCreate: func(row *Installment) error {
			resApplyInstallmentDefaults(row)
			return nil
		},
	}, nil)
	installmentsGroup.POST("/pay", installmentPayAction)

	crud.RegisterActions[Income](rg, "finance-incomes", crud.Opts[Income]{
		Searchable:   []string{"source", "note"},
		Sortable:     []string{"id", "income_date", "amount"},
		DefaultOrder: "income_date DESC, id DESC",
		Filterable:   []string{"account_id"},
	}, nil)

	crud.RegisterActions[Deposit](rg, "finance-deposits", crud.Opts[Deposit]{
		Searchable:   []string{"name", "note"},
		Sortable:     []string{"id", "start_date", "principal"},
		DefaultOrder: "start_date DESC, id DESC",
		Filterable:   []string{"type", "account_id"},
		ToResponse: func(rows []*Deposit) any {
			return resDepositOuts(rows, time.Now())
		},
	}, nil)

	crud.RegisterActions[Debt](rg, "finance-debts", crud.Opts[Debt]{
		Searchable:   []string{"creditor", "description", "note"},
		Sortable:     []string{"id", "due_date", "total_amount"},
		DefaultOrder: "id ASC",
		Filterable:   []string{"settled"},
		ToResponse: func(rows []*Debt) any {
			return resDebtOuts(rows)
		},
	}, nil)

	assetsGroup := crud.RegisterActions[Asset](rg, "finance-assets", crud.Opts[Asset]{
		Searchable:    []string{"name", "category", "location", "serial_no", "note"},
		Sortable:      []string{"id", "purchase_date", "purchase_price"},
		Filterable:    []string{"archived", "condition", "category", "account_id"},
		DefaultOrder:  "purchase_price DESC, id DESC",
		V1ListHandler: assetListAction,
		// 新建时补齐默认值：状况默认使用中，购入日期留空取今天，避免空时间影响持有天数计算。
		BeforeCreate: func(row *Asset) error {
			if strings.TrimSpace(row.Condition) == "" {
				row.Condition = AssetConditionInUse
			}
			if row.PurchaseDate.IsZero() {
				row.PurchaseDate = resDateUTC(time.Now())
			}
			return nil
		},
		ToResponse: func(rows []*Asset) any {
			return resAssetOuts(rows, time.Now())
		},
	}, nil)
	assetsGroup.POST("/summary", assetSummaryAction)
}

func resPageSlice[T any](rows []T, q pagination.Query) []T {
	total := len(rows)
	start := q.Offset()
	if start >= total {
		return []T{}
	}
	end := start + q.PageSize
	if end > total {
		end = total
	}
	out := make([]T, 0, end-start)
	return append(out, rows[start:end]...)
}

func accountListAction(c *web.Context) {
	q := pagination.Parse(c)
	keyword := strings.TrimSpace(c.Query("keyword"))
	rows, err := resListAccounts(c.Request.Context(), keyword)
	if err != nil {
		httpx.MapError(c, err, resErrRules)
		return
	}
	items := resPageSlice(rows, q)
	renv.Success(c, pagination.New(items, int64(len(rows)), q))
}

func accountReconcileAction(c *web.Context) {
	rows, err := resReconcileAccounts(c.Request.Context())
	if err != nil {
		httpx.MapError(c, err, resErrRules)
		return
	}
	renv.Success(c, rows)
}

type accountUnbindReq struct {
	ID int `json:"id"`
}

// accountUnbindAction 解绑 imported 账户的真实账户挂载（parent_id 置 NULL）。
// 专用接口：通用 update 的 map patch 无法正确写 NULL（驼峰键名 + GORM 零值忽略）。
func accountUnbindAction(c *web.Context) {
	var req accountUnbindReq
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	if req.ID <= 0 {
		renv.Error(c, http.StatusBadRequest, "id 必填")
		return
	}
	out, err := resUnbindAccount(c.Request.Context(), req.ID)
	if err != nil {
		httpx.MapError(c, err, resErrRules)
		return
	}
	renv.Success(c, out)
}

// observeCreateAction 新建观察点：日期支持 YYYY-MM-DD 或 ISO8601，同账户同日不重复。
func observeCreateAction(c *web.Context) {
	var req resObserveCreateReq
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	if req.AccountID <= 0 {
		renv.Error(c, http.StatusBadRequest, "accountId 必填")
		return
	}
	day, err := resParseObserveDate(req.ObservedAt)
	if err != nil {
		renv.Error(c, http.StatusBadRequest, "观察日期格式不正确，应为 YYYY-MM-DD")
		return
	}
	row, err := resObserveCreate(c.Request.Context(), req.AccountID, day, req.Balance, req.LqtYield, req.Note)
	if err != nil {
		httpx.MapError(c, err, resErrRules)
		return
	}
	renv.Success(c, row)
}

func observeAnalysisAction(c *web.Context) {
	var req resObserveAnalysisReq
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	if req.AccountID <= 0 {
		renv.Error(c, http.StatusBadRequest, "accountId 必填")
		return
	}
	out, err := resObserveAnalysis(c.Request.Context(), req.AccountID)
	if err != nil {
		httpx.MapError(c, err, resErrRules)
		return
	}
	renv.Success(c, out)
}

// resParseObserveDate 观察日期解析：优先 YYYY-MM-DD，兼容 RFC3339（取日期部分）。
func resParseObserveDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, ErrInvalidParam
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return time.Time{}, ErrInvalidParam
}

func installmentPayAction(c *web.Context) {
	var req resInstallmentPayReq
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	out, err := resPayInstallment(c.Request.Context(), req.ID)
	if err != nil {
		httpx.MapError(c, err, resErrRules)
		return
	}
	renv.Success(c, out)
}

func resTruthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		s := strings.ToLower(strings.TrimSpace(x))
		return s == "true" || s == "1" || s == "yes"
	case float64:
		return x != 0
	case int:
		return x != 0
	}
	return false
}

func resMetaArchived(meta map[string]any) bool {
	if v, ok := meta["archived"]; ok && resTruthy(v) {
		return true
	}
	if f, ok := meta["filter"].(map[string]any); ok {
		if v, ok := f["archived"]; ok {
			return resTruthy(v)
		}
	}
	return false
}

// resMetaAnyText 把 meta / filter 中的任意标量值转为去空白字符串。
func resMetaAnyText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", x))
	}
}

// resMetaAnyIntPtr 解析正整数过滤值（数字 / 字符串均可）；非法或 <=0 返回 nil。
func resMetaAnyIntPtr(v any) *int {
	var n int
	switch x := v.(type) {
	case float64:
		n = int(x)
	case int:
		n = x
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(x))
		if err != nil {
			return nil
		}
		n = parsed
	default:
		return nil
	}
	if n <= 0 {
		return nil
	}
	return &n
}

// resAssetSortColumn 把 DataTable 传来的排序字段（camelCase / snake_case）映射为白名单列名。
func resAssetSortColumn(field string) string {
	key := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(field), "_", ""))
	switch key {
	case "id":
		return "id"
	case "name":
		return "name"
	case "purchasedate":
		return "purchase_date"
	case "purchaseprice":
		return "purchase_price"
	case "currentvalue":
		return "current_value"
	case "createdat":
		return "created_at"
	}
	return ""
}

// resAssetQueryFromMeta 解析物品资产列表的自定义 meta（关键词 / filter / sort）。
// filter 走嵌套 map（MetaToQuery 会把嵌套 map 压扁成字符串，不能读 query）。
func resAssetQueryFromMeta(meta map[string]any) resAssetQuery {
	q := resAssetQuery{
		Keyword:         resMetaAnyText(meta["keyword"]),
		IncludeArchived: resMetaArchived(meta),
	}
	if f, ok := meta["filter"].(map[string]any); ok {
		q.Condition = resMetaAnyText(f["condition"])
		q.Category = resMetaAnyText(f["category"])
		q.AccountID = resMetaAnyIntPtr(f["account_id"])
	}
	if col := resAssetSortColumn(resMetaAnyText(meta["sort"])); col != "" {
		q.SortBy = col
		order := strings.ToLower(resMetaAnyText(meta["order"]))
		q.Desc = order == "desc" || order == "descending"
	}
	return q
}

func assetListAction(c *web.Context) {
	q := pagination.Parse(c)
	query := resAssetQueryFromMeta(envelope.GetMetaMap(c))
	rows, err := resQueryAssets(c.Request.Context(), query)
	if err != nil {
		httpx.MapError(c, err, resErrRules)
		return
	}
	outs := resAssetOuts(rows, time.Now())
	items := resPageSlice(outs, q)
	renv.Success(c, pagination.New(items, int64(len(outs)), q))
}

func assetSummaryAction(c *web.Context) {
	rows, err := resQueryAssets(c.Request.Context(), resAssetQuery{})
	if err != nil {
		httpx.MapError(c, err, resErrRules)
		return
	}
	renv.Success(c, resAssetSummary(rows))
}
