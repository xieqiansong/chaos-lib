package httpx

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"chaos-go/internal/framework/envelope"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

func ParseID(c *web.Context) (int, bool) {
	return ParseParam(c, "id")
}

func ParseParam(c *web.Context, name string) (int, bool) {
	id, err := strconv.Atoi(c.Param(name))
	if err != nil {
		renv.Error(c, http.StatusBadRequest, "无效的ID")
		return 0, false
	}
	return id, true
}

type ErrRule struct {
	Err    error
	Status int
	Msg    string
}

// InternalError 将内部错误写入日志，并向客户端返回统一的 500 信封（不暴露 err 原文）。
func InternalError(c *web.Context, err error) {
	slog.Error("请求处理失败", "requestId", envelope.RequestID(c), "err", err)
	renv.Error(c, http.StatusInternalServerError, "服务器内部错误")
}

// UpstreamError 记录上游调用错误并返回统一 502 信封（不暴露上游返回细节）。
func UpstreamError(c *web.Context, err error) {
	slog.Error("上游请求失败", "requestId", envelope.RequestID(c), "err", err)
	renv.Error(c, http.StatusBadGateway, "上游服务请求失败")
}

func MapError(c *web.Context, err error, rules []ErrRule, fallback ...int) {
	for _, r := range rules {
		if r.Err != nil && errors.Is(err, r.Err) {
			msg := r.Msg
			if msg == "" {
				msg = err.Error()
			}
			renv.Error(c, r.Status, msg)
			return
		}
	}
	status := http.StatusInternalServerError
	if len(fallback) > 0 {
		status = fallback[0]
	}
	if status >= 500 {
		InternalError(c, err)
		return
	}
	renv.Error(c, status, err.Error())
}