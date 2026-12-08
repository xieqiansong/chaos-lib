package shareddata

import (
	"chaos-go/internal/framework/crud"
)

// SharedMessage 是跨 Provider 的统一数据模型。
// 所有渠道（MQTT / WebDAV / GitHub / 邮箱）的消息在进入本地存储前都转换为这个结构。
//
// 设计要点：
//   - 消息内容（Payload）与传输渠道解耦：同一条数据理论上可以从多个渠道到达，
//     Provider 字段标记来源，供去重和审计使用
//   - Topic 语义最通用（MQTT 叫 topic，WebDAV 叫 filename，Supabase 直接用 topic 列）
//   - 嵌入 crud.BaseModel 复用框架软删（Deleted() 判空 + is_deleted=0 默认过滤）
type SharedMessage struct {
	crud.BaseModel
	MsgID    string `gorm:"uniqueIndex;size:64" json:"MsgID"`    // 全局唯一消息标识
	NodeID   string `gorm:"size:64;index" json:"NodeID"`         // 发送节点标识
	Topic    string `gorm:"size:128;index" json:"Topic"`         // 主题 / 频道
	Payload  string `gorm:"type:text" json:"Payload"`            // 消息正文
	Provider string `gorm:"size:32;index" json:"Provider"`       // 来源渠道：mqtt / webdav / github / email
	Count    int    `gorm:"default:1" json:"Count"`               // 去重计数（同三元组重复命中时累加）
}

func (SharedMessage) TableName() string { return "shared_messages" }

// SharedMessageDTO 是返回给前端的扁平结构。
// IsSelf 在查询时由 service 填充（对比 NodeID 和本地节点标识）。
type SharedMessageDTO struct {
	ID        int    `json:"ID"`
	MsgID     string `json:"MsgID"`
	NodeID    string `json:"NodeID"`
	Topic     string `json:"Topic"`
	Payload   string `json:"Payload"`
	Provider  string `json:"Provider"`
	Count     int    `json:"Count"`
	IsSelf    bool   `json:"IsSelf"`
	CreatedAt string `json:"CreatedAt"`
	UpdatedAt string `json:"UpdatedAt"`
}
