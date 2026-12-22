package crud

import (
	"time"

	"chaos-go/internal/framework/web"
	"gorm.io/plugin/soft_delete"
)

type BaseModel struct {
	ID        int                   `gorm:"primaryKey" json:"ID"`
	CreatedAt time.Time             `json:"CreatedAt"`
	UpdatedAt time.Time             `json:"UpdatedAt"`
	IsDeleted soft_delete.DeletedAt `gorm:"softDelete:flag" json:"-"`
}

func (m BaseModel) Deleted() bool {
	return m.IsDeleted != 0
}

type Opts[T any] struct {
	Searchable []string

	Sortable []string

	// Filterable 允许 list 的 filter 使用的列名（snake_case）；
	// 未配置时按模型列推导，未在白名单中的列一律拒绝。
	Filterable []string

	Protected []string

	// DefaultOrder 前端未传 sort 参数时的兜底排序，格式同 SQL ORDER BY（如 "sort_order ASC, id ASC"）。
	// 未配置时默认 "id DESC"。
	DefaultOrder string

	ToResponse func(rows []*T) any

	// BeforeCreate 在事务外执行，可自由做 DB 查询 / 校验
	BeforeCreate func(row *T) error

	// BeforeUpdate 在事务外执行，可自由做 DB 查询 / 校验（GORM 事务内不能用主连接开隐式事务）
	BeforeUpdate func(row *T) error

	// AfterCreate / AfterUpdate / AfterDelete 均在事务 Commit 之后执行，只能做副作用操作
	// （写库、发消息等），不能用于回滚；hook 出错只记录日志。
	AfterCreate func(row *T) error
	AfterUpdate func(row *T) error
	AfterDelete func(row *T) error

	V1ListHandler func(c *web.Context)

	V1CreateHandler func(c *web.Context)
}
