package finance

import (
	"chaos-go/internal/framework/web"
)

func RegisterV1(rg *web.RouterGroup) {
	registerResourceRoutes(rg)
	registerTransactionRoutes(rg)
	registerImportRoutes(rg)
	registerDashboardRoutes(rg)
	registerLinkRoutes(rg)
}
