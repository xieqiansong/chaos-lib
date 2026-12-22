package shareddata

import (
	"context"
	"log/slog"
	"net/url"
	"strconv"
	"sync"
	"time"

	"chaos-go/internal/framework/config"
	supabasepkg "chaos-go/internal/platform/supabase"
)

// supabaseRow 对应 Supabase 云端表 shareddata_messages 的行结构。
// 必须与用户在 Supabase Dashboard 建的表一致。
type supabaseRow struct {
	ID        int    `json:"id"`
	MsgID     string `json:"msg_id"`
	NodeID    string `json:"node_id"`
	Topic     string `json:"topic"`
	Payload   string `json:"payload"`
	Encrypted bool   `json:"encrypted"`
	CreatedAt string `json:"created_at"`
}

// SupabaseProvider 用 Supabase PostgREST API 作为数据共享渠道。
// 复用 chaos 框架已有的 supabase.Client；不自己创建连接。
// 入站靠轮询表的最新 id，跳过自己发的（node_id 匹配）。
// 加密封装与 MqttProvider 完全一致：config.mqtt.encrypt + encrypt_key，AES-256-GCM。
// 这样 MQTT 和 Supabase 可以共用同一密钥，甚至跨渠道互通密文。
type SupabaseProvider struct {
	*BaseProvider

	pollInterval time.Duration
	table        string

	// 加密（与 MQTT 共用同一配置）
	encryptOn  bool
	encryptKey []byte

	// 轮询记忆
	seenMu sync.Mutex
	seen   map[int]struct{}
	lastID int

	// 生命周期
	runOnce sync.Once
	done    chan struct{}

	// 状态
	statusMu  sync.RWMutex
	lastError string
}

// NewSupabaseProvider 构造。table 必须在 supabase.tables allowlist 里。
// 加密配置统一从 config.shareddata 读（所有 Provider 共用同一密钥）。
func NewSupabaseProvider(table string, pollInterval time.Duration) *SupabaseProvider {
	if pollInterval <= 0 {
		pollInterval = 10 * time.Second
	}
	if table == "" {
		table = "shareddata_messages"
	}

	p := &SupabaseProvider{
		BaseProvider: &BaseProvider{},
		pollInterval: pollInterval,
		table:        table,
		seen:         make(map[int]struct{}),
		done:         make(chan struct{}),
	}

	// 从 shareddata 模块级配置读加密（迁移后的唯一入口）
	scfg := config.GetConfig().Shareddata
	if scfg.Encrypt {
		keyStr := scfg.EncryptKey
		if keyStr != "" {
			key := ParseKey(keyStr)
			if len(key) > 0 {
				p.encryptOn = true
				p.encryptKey = key
				slog.Info("shareddata: Supabase provider 载荷加密已启用")
			} else {
				slog.Warn("shareddata: encrypt_key 无效，Supabase 降级为明文")
			}
		}
	}

	return p
}

func (p *SupabaseProvider) Name() string { return "supabase" }

// supabaseClient 抽象 Select/Insert，便于测试注入；生产实现始终委托给 supabase.Client。
type supabaseClient interface {
	Select(table string, query url.Values, out any) error
	Insert(table string, rows any, out any) error
}

var supabaseClientProvider = func() supabaseClient {
	if cli := supabasepkg.Get(); cli != nil {
		return cli
	}
	return nil
}

func (p *SupabaseProvider) client() supabaseClient {
	return supabaseClientProvider()
}

// ---------- SyncProvider 生命周期 ----------

func (p *SupabaseProvider) Start(ctx context.Context) error {
	cli := p.client()
	if cli == nil {
		slog.Warn("Supabase provider: supabase 未配置，已禁用")
		return ErrDisabled
	}
	nodeID := config.GetConfig().Shareddata.NodeID
	if nodeID == "" {
		slog.Error("Supabase provider: 无法启动，shareddata.node_id 未配置")
		return ErrNodeIDEmpty
	}
	var rows []supabaseRow
	if err := cli.Select(p.table, url.Values{"order": {"id.desc"}, "limit": {"1"}}, &rows); err != nil {
		slog.Warn("Supabase provider: 初始探测失败（表不存在或不在 allowlist）", "err", err)
		p.recordError("初始探测失败: " + err.Error())
	} else if len(rows) > 0 {
		p.lastID = rows[0].ID
		slog.Info("Supabase provider: 初始位置", "last_id", p.lastID)
	}

	p.runOnce.Do(func() {
		go p.pollLoop(ctx)
	})
	return nil
}

func (p *SupabaseProvider) Stop() error {
	select {
	case <-p.done:
	default:
		close(p.done)
	}
	return nil
}

func (p *SupabaseProvider) Status() ProviderStatus {
	cli := p.client()
	enabled := cli != nil
	p.statusMu.RLock()
	errMsg := p.lastError
	p.statusMu.RUnlock()
	return ProviderStatus{
		Enabled:   enabled,
		Connected: enabled,
		Encrypt:   p.encryptOn,
		LastError: errMsg,
		NodeID:    config.GetConfig().Shareddata.NodeID,
		Detail:    "supabase REST: " + p.table,
	}
}

// ---------- 出站 Send ----------

func (p *SupabaseProvider) Send(ctx context.Context, msg *SharedMessage) error {
	cli := p.client()
	if cli == nil {
		return ErrNotReady
	}

	payload := msg.Payload
	encrypted := false
	if p.encryptOn && len(p.encryptKey) > 0 {
		ct, err := Seal(p.encryptKey, []byte(msg.Payload))
		if err != nil {
			p.recordError("Seal 失败: " + err.Error())
			return err
		}
		payload = string(ct)
		encrypted = true
	}

	row := map[string]any{
		"msg_id":    msg.MsgID,
		"node_id":   msg.NodeID,
		"topic":     msg.Topic,
		"payload":   payload,
		"encrypted": encrypted,
	}
	var out []supabaseRow
	if err := cli.Insert(p.table, row, &out); err != nil {
		p.recordError("Insert 失败: " + err.Error())
		return err
	}
	if len(out) > 0 {
		p.seenMu.Lock()
		p.seen[out[0].ID] = struct{}{}
		if out[0].ID > p.lastID {
			p.lastID = out[0].ID
		}
		p.seenMu.Unlock()
	}
	return nil
}

// ---------- 入站 pollLoop ----------

func (p *SupabaseProvider) pollLoop(ctx context.Context) {
	slog.Info("Supabase provider: pollLoop 已启动", "interval", p.pollInterval)
	defer slog.Info("Supabase provider: pollLoop 已退出")

	ticker := time.NewTicker(p.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-p.done:
			return
		case <-ticker.C:
			p.tick(ctx)
		}
	}
}

func (p *SupabaseProvider) tick(ctx context.Context) {
	cli := p.client()
	if cli == nil {
		return
	}

	p.seenMu.Lock()
	lastID := p.lastID
	p.seenMu.Unlock()

	q := url.Values{}
	if lastID > 0 {
		q.Set("id", "gt."+strconv.Itoa(lastID))
	}
	q.Set("order", "id.asc")
	q.Set("limit", "50")

	var rows []supabaseRow
	if err := cli.Select(p.table, q, &rows); err != nil {
		slog.Debug("Supabase provider: poll 失败（稍后重试）", "err", err)
		p.recordError("poll 失败: " + err.Error())
		return
	}

	// 跳过本机自己发的消息（避免接收到自己 Broadcast 写入 Supabase 的同一条）
	localNodeID := ServiceNodeID()

	p.seenMu.Lock()
	defer p.seenMu.Unlock()

	for _, row := range rows {
		if _, exists := p.seen[row.ID]; exists {
			continue
		}
		p.seen[row.ID] = struct{}{}
		if row.ID > p.lastID {
			p.lastID = row.ID
		}

		if row.NodeID == localNodeID && localNodeID != "" {
			continue
		}

		payload := row.Payload
		if row.Encrypted && p.encryptOn && len(p.encryptKey) > 0 {
			pt, err := Open(p.encryptKey, []byte(row.Payload))
			if err != nil {
				slog.Warn("Supabase provider: Open 失败，当作明文", "err", err)
			} else {
				payload = string(pt)
			}
		}

		sm := &SharedMessage{
			MsgID:    row.MsgID,
			NodeID:   row.NodeID,
			Topic:    row.Topic,
			Payload:  payload,
			Provider: "supabase",
		}
		if err := p.Dispatch(ctx, sm); err != nil {
			slog.Error("Supabase provider: 入站分发失败", "err", err)
		} else {
			slog.Info("Supabase provider: 收到远端消息", "topic", row.Topic, "node", row.NodeID, "encrypted", row.Encrypted)
		}
	}

	if len(p.seen) > 2000 {
		count := 0
		for id := range p.seen {
			delete(p.seen, id)
			count++
			if count >= 1500 {
				break
			}
		}
	}
}

func (p *SupabaseProvider) recordError(msg string) {
	p.statusMu.Lock()
	p.lastError = msg
	p.statusMu.Unlock()
}
