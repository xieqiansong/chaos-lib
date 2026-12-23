package crud

import (
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"sync"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/envelope"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// requestDB 返回绑定当前请求 ctx 的 DB，使 CRUD 操作遵守请求超时/取消。
func requestDB(c *web.Context) (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, err
	}
	return g.WithContext(c.Request.Context()), nil
}

func firstElem(v any) any {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Slice && rv.Len() > 0 {
		return rv.Index(0).Interface()
	}
	return v
}

func fail(c *web.Context, status int, msg any) {
	if e, ok := msg.(error); ok {
		if status >= 500 {
			failInternal(c, "操作", e)
			return
		}
		renv.Error(c, status, e.Error())
		return
	}
	renv.Error(c, status, fmt.Sprintf("%v", msg))
}

// failInternal 记录内部错误详情，对外只返回固定文案，避免泄露数据库/SQL 细节。
func failInternal(c *web.Context, op string, err error) {
	slog.Error("crud "+op+"失败", "requestId", envelope.RequestID(c), "err", err)
	renv.Error(c, http.StatusInternalServerError, "服务器内部错误")
}

func camelToSnake(s string) string {
	out := make([]rune, 0, len(s)+4)
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			out = append(out, '_')
		}
		out = append(out, r)
	}
	return strings.ToLower(string(out))
}

// buildFilterable 生成 filter 列名白名单：显式配置优先，否则从 T 的 GORM 模型列推导。
// 白名单只来自代码定义，不受客户端输入影响，从而防止列名拼接注入。
func buildFilterable[T any](explicit []string) map[string]struct{} {
	out := make(map[string]struct{})
	if len(explicit) > 0 {
		for _, col := range explicit {
			if col = strings.ToLower(camelToSnake(strings.TrimSpace(col))); col != "" {
				out[col] = struct{}{}
			}
		}
		return out
	}
	s, err := schema.Parse(new(T), &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		return out
	}
	for _, f := range s.Fields {
		if f.DBName != "" {
			out[strings.ToLower(f.DBName)] = struct{}{}
		}
	}
	return out
}
