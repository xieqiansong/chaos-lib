package finance

import (
	"errors"
	"io"
	"net/http"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/httpx"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

// registerDashboardRoutes 注册看板聚合路由。
func registerDashboardRoutes(rg *web.RouterGroup) {
	rg.POST("/finance-dashboard/overview", handleDashboardOverview)
}

func handleDashboardOverview(c *web.Context) {
	var req DashboardOverviewRequest
	if err := envelope.Bind(c, &req); err != nil && !errors.Is(err, io.EOF) {
		renv.Error(c, http.StatusBadRequest, "参数格式不正确")
		return
	}
	data, err := GetDashboardOverview(c.Request.Context(), req.Year, req.Month)
	if err != nil {
		httpx.MapError(c, err, []httpx.ErrRule{
			{Err: ErrInvalidParam, Status: http.StatusBadRequest, Msg: "参数无效"},
		})
		return
	}
	renv.Success(c, data)
}
