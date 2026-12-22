package shareddata

import (
	"errors"
	"time"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

// 预定义错误
var ErrDBUnavailable = errors.New("shareddata: database unavailable")

func db() (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g, nil
}

// Repository 负责 SharedMessage 的持久化。
// 只允许本文件访问数据库；service / provider / handler 都必须经由此接口访问数据库。
type Repository struct{}

// NewRepository 构造。直接使用默认 DB；未来如需多租户 / 独立连接池可扩展。
func NewRepository() *Repository { return &Repository{} }

// SaveOrUpsert 按三元组去重：
//
//	已存在同 node_id + topic + payload → Count++，更新 MsgID 和 UpdatedAt，返回 (记录, false, nil)
//	不存在 → 新建 Count=1 的记录，返回 (记录, true, nil)
//
// 这是「同一事件从多个渠道到达」时的关键去重逻辑。
func (r *Repository) SaveOrUpsert(nodeID, topic, payload, msgID, provider string) (SharedMessage, bool, error) {
	g, err := db()
	if err != nil {
		return SharedMessage{}, false, err
	}

	var rec SharedMessage
	now := time.Now()

	err = g.Where("node_id = ? AND topic = ? AND payload = ? AND is_deleted = 0",
		nodeID, topic, payload).First(&rec).Error

	if err == nil {
		nextCount := rec.Count + 1
		err = g.Model(&rec).Updates(map[string]any{
			"msg_id":     msgID,
			"provider":   provider,
			"count":      nextCount,
			"updated_at": now,
		}).Error
		if err != nil {
			return SharedMessage{}, false, err
		}
		rec.MsgID = msgID
		rec.Provider = provider
		rec.Count = nextCount
		rec.UpdatedAt = now
		return rec, false, nil
	}

	rec = SharedMessage{
		MsgID:    msgID,
		NodeID:   nodeID,
		Topic:    topic,
		Payload:  payload,
		Provider: provider,
		Count:    1,
	}
	if err := g.Create(&rec).Error; err != nil {
		return SharedMessage{}, false, err
	}
	return rec, true, nil
}

// MarkProvider 更新一条记录的 provider 字段（只有当前 provider 为空时才更新）。
// 用于 Broadcast 后 provider Send 成功，反向标记"这条本机消息是通过哪个渠道发出的"。
// 已有 provider 非空时不覆盖（保留第一个成功发出的渠道）。
func (r *Repository) MarkProvider(msgID, provider string) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(&SharedMessage{}).
		Where("msg_id = ? AND (provider = '' OR provider IS NULL)", msgID).
		Update("provider", provider).Error
}

// ListLatestPerChannel 返回每个 Topic 最新的一条消息。
func (r *Repository) ListLatestPerChannel() ([]SharedMessage, error) {
	return r.ListLatestPerChannelLike("")
}

// ListLatestPerChannelLike 同 ListLatestPerChannel，但按 Topic 前缀过滤。
func (r *Repository) ListLatestPerChannelLike(prefix string) ([]SharedMessage, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}

	sub := g.Table("shared_messages").
		Select("MAX(id)").
		Where("is_deleted = ?", 0).
		Group("topic")
	if prefix != "" {
		sub = sub.Where("topic LIKE ?", prefix+"%")
	}

	var msgs []SharedMessage
	if err := g.
		Where("id IN (?)", sub).
		Order("updated_at DESC").
		Find(&msgs).Error; err != nil {
		return nil, err
	}
	return msgs, nil
}

// ListByTopic 返回某个 Topic 下的所有消息（按时间倒序）。
func (r *Repository) ListByTopic(topic string) ([]SharedMessage, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var msgs []SharedMessage
	if err := g.Where("topic = ? AND is_deleted = 0", topic).
		Order("updated_at DESC").Find(&msgs).Error; err != nil {
		return nil, err
	}
	return msgs, nil
}

// SoftDeleteTopic 软删指定 Topic 下的所有记录，返回影响行数。
func (r *Repository) SoftDeleteTopic(topic string) (int64, error) {
	g, err := db()
	if err != nil {
		return 0, err
	}
	res := g.Where("topic = ?", topic).Delete(&SharedMessage{})
	return res.RowsAffected, res.Error
}
