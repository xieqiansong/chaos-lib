package crud

import (
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"

	"chaos-go/internal/framework/envelope"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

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