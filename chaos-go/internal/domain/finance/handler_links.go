package finance

import (
	"net/http"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/httpx"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

// registerLinkRoutes 注册交易关联（内部划转配对）路由。
// 关联是纯元数据：不动交易行、不参与对账归集，仅看板毛支出聚合读取。
func registerLinkRoutes(rg *web.RouterGroup) {
	rg.POST("/finance-links/pair", linkPairAction)
	rg.POST("/finance-links/unpair", linkUnpairAction)
	rg.POST("/finance-links/autoPair", linkAutoPairAction)
	rg.POST("/finance-links/detail", linkDetailAction)
	rg.POST("/finance-links/candidates", linkCandidatesAction)
}

func linkPairAction(c *web.Context) {
	var req LinkPairRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "参数格式不正确")
		return
	}
	out, err := LinkManualPair(c.Request.Context(), req)
	if err != nil {
		httpx.MapError(c, err, txErrRules)
		return
	}
	renv.Success(c, out)
}

func linkUnpairAction(c *web.Context) {
	var req LinkUnpairRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "参数格式不正确")
		return
	}
	if err := LinkUnpair(c.Request.Context(), req); err != nil {
		httpx.MapError(c, err, txErrRules)
		return
	}
	renv.Success(c, nil)
}

func linkAutoPairAction(c *web.Context) {
	res, err := LinkAutoPair(c.Request.Context())
	if err != nil {
		httpx.MapError(c, err, txErrRules)
		return
	}
	renv.Success(c, res)
}

func linkDetailAction(c *web.Context) {
	var req LinkDetailRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "参数格式不正确")
		return
	}
	out, err := LinkDetailByTx(c.Request.Context(), req)
	if err != nil {
		httpx.MapError(c, err, txErrRules)
		return
	}
	renv.Success(c, out)
}

func linkCandidatesAction(c *web.Context) {
	var req LinkCandidatesRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "参数格式不正确")
		return
	}
	rows, err := LinkCandidatesForTx(c.Request.Context(), req)
	if err != nil {
		httpx.MapError(c, err, txErrRules)
		return
	}
	renv.Success(c, rows)
}
