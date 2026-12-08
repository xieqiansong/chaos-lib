package shareddata

import (
	"context"
	"net/http"

	"chaos-go/internal/framework/envelope"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

// svc 返回可用的 Service 实例，未就绪时返回 nil。
// handler 层统一通过这个函数拿 Service，避免 Default() 直接 panic。
func svc() *Service {
	if defaultSvc == nil {
		return nil
	}
	return defaultSvc
}

// RegisterV1 注册所有 shareddata 业务路由。
// 约定路由前缀 "shareddata"，POST 为主（入参走 envelope.Bind）。
func RegisterV1(rg *web.RouterGroup) {
	g := rg.Group("/shareddata")
	g.POST("/broadcast", handlerBroadcast)
	g.POST("/webhook", handlerWebhookIn)
	g.POST("/listLatest", handlerListLatest)
	g.POST("/status", handlerStatus)
	g.POST("/deleteTopic", handlerDeleteTopic)
}

// handlerBroadcast 出站广播入口。
// 请求体: { "Topic": "...", "Payload": "..." }
func handlerBroadcast(c *web.Context) {
	var req BroadcastDTO
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if req.Topic == "" {
		renv.Error(c, http.StatusBadRequest, "Topic 不能为空")
		return
	}
	if req.Payload == "" {
		renv.Error(c, http.StatusBadRequest, "Payload 不能为空")
		return
	}

	s := svc()
	if s == nil {
		renv.Error(c, http.StatusServiceUnavailable, "shareddata service 尚未启动")
		return
	}

	rec, err := s.Broadcast(context.Background(), req.Topic, req.Payload)
	if err != nil {
		renv.Error(c, http.StatusInternalServerError, "广播失败: "+err.Error())
		return
	}
	renv.Success(c, toDTO(*rec, s.NodeID()))
}

// handlerWebhookIn 入站 webhook 端点，外部系统直接投递消息。
// 请求体: { "Topic": "...", "Payload": "...", "NodeID": "...(可选)", "MsgID": "...(可选)" }
func handlerWebhookIn(c *web.Context) {
	var req WebhookInDTO
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if req.Topic == "" {
		renv.Error(c, http.StatusBadRequest, "Topic 不能为空")
		return
	}
	if req.Payload == "" {
		renv.Error(c, http.StatusBadRequest, "Payload 不能为空")
		return
	}

	s := svc()
	if s == nil {
		renv.Error(c, http.StatusServiceUnavailable, "shareddata service 尚未启动")
		return
	}

	rec, err := s.Ingest(context.Background(), req.Topic, req.Payload, req.NodeID, req.MsgID)
	if err != nil {
		renv.Error(c, http.StatusInternalServerError, "入站失败: "+err.Error())
		return
	}
	renv.Success(c, toDTO(*rec, s.NodeID()))
}

// handlerListLatest 返回每个 Topic 最新一条消息。
// 可选请求体: { "Prefix": "..." } 按 Topic 前缀过滤
func handlerListLatest(c *web.Context) {
	var req struct {
		Prefix string `json:"Prefix"`
	}
	// Bind 失败说明没传请求体，prefix 按空处理
	_ = envelope.Bind(c, &req)

	s := svc()
	if s == nil {
		renv.Error(c, http.StatusServiceUnavailable, "shareddata service 尚未启动")
		return
	}

	msgs, err := s.ListLatestPerChannel(req.Prefix)
	if err != nil {
		renv.Error(c, http.StatusInternalServerError, "查询失败: "+err.Error())
		return
	}
	renv.Success(c, toDTOs(msgs, s.NodeID()))
}

// handlerStatus 返回所有 provider 的健康状态 + 本地 NodeID。
func handlerStatus(c *web.Context) {
	s := svc()
	if s == nil {
		renv.Success(c, map[string]any{
			"enabled":   false,
			"node_id":   "",
			"providers": map[string]ProviderStatus{},
		})
		return
	}
	renv.Success(c, map[string]any{
		"enabled":   true,
		"node_id":   s.NodeID(),
		"providers": s.StatusMap(),
	})
}

// handlerDeleteTopic 软删指定 Topic 下所有消息。
// 请求体: { "Topic": "..." }
func handlerDeleteTopic(c *web.Context) {
	var req SoftDeleteTopicDTO
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	if req.Topic == "" {
		renv.Error(c, http.StatusBadRequest, "Topic 不能为空")
		return
	}

	s := svc()
	if s == nil {
		renv.Error(c, http.StatusServiceUnavailable, "shareddata service 尚未启动")
		return
	}

	deleted, err := s.SoftDeleteTopic(req.Topic)
	if err != nil {
		renv.Error(c, http.StatusInternalServerError, "删除失败: "+err.Error())
		return
	}
	renv.Success(c, map[string]any{"Topic": req.Topic, "Deleted": deleted})
}
