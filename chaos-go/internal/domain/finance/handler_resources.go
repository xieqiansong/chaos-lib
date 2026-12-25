package finance

import (
	"context"
	"net/http"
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
		AfterDelete: func(row *Account) error {
			return resCascadeDeleteAccountInstallments(context.Background(), row.ID)
		},
	}, nil)
	accountsGroup.POST("/reconcile", accountReconcileAction)
	accountsGroup.POST("/balance", accountBalanceAction)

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

func accountBalanceAction(c *web.Context) {
	var req resAccountBalanceReq
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "参数无效")
		return
	}
	acc, err := resUpdateAccountBalance(c.Request.Context(), req.ID, req.Balance, req.LqtYield)
	if err != nil {
		httpx.MapError(c, err, resErrRules)
		return
	}
	renv.Success(c, acc)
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

func assetListAction(c *web.Context) {
	q := pagination.Parse(c)
	includeArchived := resMetaArchived(envelope.GetMetaMap(c))
	rows, err := resQueryAssets(c.Request.Context(), includeArchived)
	if err != nil {
		httpx.MapError(c, err, resErrRules)
		return
	}
	outs := resAssetOuts(rows, time.Now())
	items := resPageSlice(outs, q)
	renv.Success(c, pagination.New(items, int64(len(outs)), q))
}

func assetSummaryAction(c *web.Context) {
	rows, err := resQueryAssets(c.Request.Context(), false)
	if err != nil {
		httpx.MapError(c, err, resErrRules)
		return
	}
	renv.Success(c, resAssetSummary(rows))
}
