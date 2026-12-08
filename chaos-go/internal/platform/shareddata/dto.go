package shareddata

import "time"

// toDTO 将 SharedMessage 转成给前端的 DTO。
// isSelf 由调用方传入（handler 层拿 NodeID 对比）。
func toDTO(m SharedMessage, nodeID string) SharedMessageDTO {
	isSelf := nodeID != "" && m.NodeID == nodeID
	return SharedMessageDTO{
		ID:        int(m.ID),
		MsgID:     m.MsgID,
		NodeID:    m.NodeID,
		Topic:     m.Topic,
		Payload:   m.Payload,
		Provider:  m.Provider,
		Count:     m.Count,
		IsSelf:    isSelf,
		CreatedAt: m.CreatedAt.Format(time.RFC3339),
		UpdatedAt: m.UpdatedAt.Format(time.RFC3339),
	}
}

// toDTOs 批量转换，返回纯 data slice。
func toDTOs(rows []SharedMessage, nodeID string) []SharedMessageDTO {
	out := make([]SharedMessageDTO, 0, len(rows))
	for _, m := range rows {
		out = append(out, toDTO(m, nodeID))
	}
	return out
}

// BroadcastDTO 是出站广播的请求体。
type BroadcastDTO struct {
	Topic   string `json:"Topic"`
	Payload string `json:"Payload"`
}

// WebhookInDTO 是 webhook 入站端点的请求体。
// Topic / Payload 必填；NodeID / MsgID 可选，空则由服务端兜底。
type WebhookInDTO struct {
	Topic   string `json:"Topic"`
	Payload string `json:"Payload"`
	NodeID  string `json:"NodeID,omitempty"`
	MsgID   string `json:"MsgID,omitempty"`
}

// SoftDeleteTopicDTO 是软删 topic 的请求体。
type SoftDeleteTopicDTO struct {
	Topic string `json:"Topic"`
}
