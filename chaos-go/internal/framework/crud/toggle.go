package crud

import (
	"chaos-go/internal/framework/httpx"
	"context"
)

type ToggleOpts struct {
	Setter func(id int, status bool) (any, error)

	// SetterCtx 可选：提供时 statusAction 优先调用它，并把请求 ctx 传入。
	SetterCtx func(ctx context.Context, id int, status bool) (any, error)

	ErrRules []httpx.ErrRule
}
