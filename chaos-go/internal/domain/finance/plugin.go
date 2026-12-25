package finance

import (
	"context"
	"log/slog"
	"time"

	"chaos-go/internal/framework/plugin"
	"chaos-go/internal/framework/web"
)

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:      "finance",
			Name:    "家庭财务",
			Version: "1.0.0",
		},
		Models: []any{
			&Account{}, &Installment{}, &Category{}, &Transaction{},
			&Debt{}, &Income{}, &Deposit{}, &Asset{}, &BalanceObserve{},
		},
		RegisterRoutes: func(rg *web.RouterGroup) {
			RegisterV1(rg)
		},
		Start: func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := EnsureDefaultCategories(ctx); err != nil {
				slog.Warn("finance: 初始化默认分类失败", "err", err)
			}
			if err := EnsureDefaultWalletAccounts(ctx); err != nil {
				slog.Warn("finance: 初始化预置钱包失败", "err", err)
			}
			return nil
		},
	})
}
