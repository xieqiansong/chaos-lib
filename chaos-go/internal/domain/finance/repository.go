package finance

import (
	"context"
	"errors"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

var (
	ErrDBUnavailable       = errors.New("finance: 数据库不可用")
	ErrAccountNotFound     = errors.New("finance: 账户不存在")
	ErrCategoryNotFound    = errors.New("finance: 分类不存在")
	ErrInstallmentNotFound = errors.New("finance: 分期不存在")
	ErrTransactionNotFound = errors.New("finance: 交易不存在")
	ErrDepositNotFound     = errors.New("finance: 记录不存在")
	ErrDebtNotFound        = errors.New("finance: 债务不存在")
	ErrIncomeNotFound      = errors.New("finance: 收入不存在")
	ErrAssetNotFound       = errors.New("finance: 物品不存在")
	ErrObserveNotFound     = errors.New("finance: 观察点不存在")
	ErrObserveDuplicate    = errors.New("finance: 该日期已存在观察点")
	ErrLinkConflict        = errors.New("finance: 交易已存在划转关联")
	ErrInvalidParam        = errors.New("finance: 参数无效")
)

// db 返回绑定请求 ctx 的数据库连接；config.DB() 只允许出现在 repository 层文件中。
func db(ctx context.Context) (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g.WithContext(ctx), nil
}
