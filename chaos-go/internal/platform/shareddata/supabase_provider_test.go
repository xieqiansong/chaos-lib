package shareddata

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"chaos-go/internal/framework/config"
)

type fakeSupabaseClient struct {
	mu          sync.Mutex
	selectCalls int
	insertCalls int
	lastTable   string
	lastQuery   url.Values
	selectFn    func(table string, query url.Values, out any) error
	insertFn    func(table string, rows any, out any) error
}

func (f *fakeSupabaseClient) Select(table string, query url.Values, out any) error {
	f.mu.Lock()
	f.selectCalls++
	f.lastTable = table
	f.lastQuery = query
	fn := f.selectFn
	f.mu.Unlock()
	if fn != nil {
		return fn(table, query, out)
	}
	return nil
}

func (f *fakeSupabaseClient) Insert(table string, rows any, out any) error {
	f.mu.Lock()
	f.insertCalls++
	f.lastTable = table
	fn := f.insertFn
	f.mu.Unlock()
	if fn != nil {
		return fn(table, rows, out)
	}
	return nil
}

func (f *fakeSupabaseClient) query() url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastQuery
}

func withSupabaseClient(t *testing.T, cli supabaseClient) {
	t.Helper()
	old := supabaseClientProvider
	supabaseClientProvider = func() supabaseClient { return cli }
	t.Cleanup(func() { supabaseClientProvider = old })
}

func TestSupabaseProviderConstructor(t *testing.T) {
	t.Run("defaults plaintext", func(t *testing.T) {
		setShareddataCfg(t, func(s *config.ShareddataConfig) {
			s.Encrypt = false
			s.EncryptKey = ""
		})
		p := NewSupabaseProvider("", 0)
		if p.Name() != "supabase" {
			t.Fatalf("Name 不正确: %q", p.Name())
		}
		if p.table != "shareddata_messages" || p.pollInterval != 10*time.Second {
			t.Fatalf("默认参数不正确: table=%q interval=%v", p.table, p.pollInterval)
		}
		if p.encryptOn || p.encryptKey != nil {
			t.Fatalf("默认不应开启加密")
		}
	})

	t.Run("custom and valid key", func(t *testing.T) {
		keyHex := strings.Repeat("ab", 32)
		setShareddataCfg(t, func(s *config.ShareddataConfig) {
			s.Encrypt = true
			s.EncryptKey = keyHex
		})
		p := NewSupabaseProvider("my_table", 3*time.Second)
		if p.table != "my_table" || p.pollInterval != 3*time.Second {
			t.Fatalf("自定义参数未生效: %q %v", p.table, p.pollInterval)
		}
		if !p.encryptOn || len(p.encryptKey) != 32 {
			t.Fatalf("有效 key 应开启加密: on=%v len=%d", p.encryptOn, len(p.encryptKey))
		}
	})

	t.Run("invalid key falls back plaintext", func(t *testing.T) {
		setShareddataCfg(t, func(s *config.ShareddataConfig) {
			s.Encrypt = true
			s.EncryptKey = "bad-key"
		})
		p := NewSupabaseProvider("t", time.Second)
		if p.encryptOn || p.encryptKey != nil {
			t.Fatalf("无效 key 应降级明文")
		}
	})
}

func TestSupabaseProviderNoClient(t *testing.T) {
	withSupabaseClient(t, nil)
	p := NewSupabaseProvider("tbl", time.Second)

	if err := p.Start(context.Background()); !errors.Is(err, ErrDisabled) {
		t.Fatalf("无客户端 Start 应返回 ErrDisabled: %v", err)
	}
	if st := p.Status(); st.Enabled || st.Connected || st.Detail != "supabase REST: tbl" {
		t.Fatalf("无客户端 Status 不正确: %+v", st)
	}
	if err := p.Send(context.Background(), &SharedMessage{MsgID: "m"}); !errors.Is(err, ErrNotReady) {
		t.Fatalf("无客户端 Send 应返回 ErrNotReady: %v", err)
	}
	p.tick(context.Background())
	if err := p.Stop(); err != nil {
		t.Fatalf("Stop 失败: %v", err)
	}
	if err := p.Stop(); err != nil {
		t.Fatalf("重复 Stop 失败: %v", err)
	}
}

func TestSupabaseProviderStart(t *testing.T) {
	t.Run("node id missing", func(t *testing.T) {
		fc := &fakeSupabaseClient{}
		withSupabaseClient(t, fc)
		setShareddataCfg(t, func(s *config.ShareddataConfig) {
			s.NodeID = ""
			s.Encrypt = false
		})
		p := NewSupabaseProvider("tbl", time.Second)
		if err := p.Start(context.Background()); !errors.Is(err, ErrNodeIDEmpty) {
			t.Fatalf("缺 node_id 应返回 ErrNodeIDEmpty: %v", err)
		}
	})

	t.Run("initial rows sets lastID", func(t *testing.T) {
		fc := &fakeSupabaseClient{
			selectFn: func(_ string, _ url.Values, out any) error {
				rows := out.(*[]supabaseRow)
				*rows = []supabaseRow{{ID: 42}}
				return nil
			},
		}
		withSupabaseClient(t, fc)
		setShareddataCfg(t, func(s *config.ShareddataConfig) {
			s.NodeID = "node-sb"
			s.Encrypt = false
		})
		p := NewSupabaseProvider("tbl", time.Second)
		p.Stop() // 关闭 done，避免 pollLoop goroutine 持续运行
		if err := p.Start(context.Background()); err != nil {
			t.Fatalf("Start 失败: %v", err)
		}
		if p.lastID != 42 {
			t.Fatalf("lastID 应为 42: %d", p.lastID)
		}
		if fc.lastTable != "tbl" || fc.query().Get("limit") != "1" || fc.query().Get("order") != "id.desc" {
			t.Fatalf("初始探测参数不正确: table=%q query=%v", fc.lastTable, fc.query())
		}
		st := p.Status()
		if !st.Enabled || !st.Connected || st.NodeID != "node-sb" || st.Detail != "supabase REST: tbl" {
			t.Fatalf("Status 不正确: %+v", st)
		}
	})

	t.Run("initial probe failure records error", func(t *testing.T) {
		fc := &fakeSupabaseClient{
			selectFn: func(_ string, _ url.Values, _ any) error { return errors.New("probe failed") },
		}
		withSupabaseClient(t, fc)
		setShareddataCfg(t, func(s *config.ShareddataConfig) {
			s.NodeID = "node-sb"
			s.Encrypt = false
		})
		p := NewSupabaseProvider("tbl", time.Second)
		p.Stop()
		if err := p.Start(context.Background()); err != nil {
			t.Fatalf("探测失败不应阻止 Start: %v", err)
		}
		if p.lastID != 0 {
			t.Fatalf("探测失败 lastID 应保持 0: %d", p.lastID)
		}
		if st := p.Status(); !strings.Contains(st.LastError, "初始探测失败") {
			t.Fatalf("应记录探测错误: %+v", st)
		}
	})
}

func TestSupabaseProviderSend(t *testing.T) {
	setShareddataCfg(t, func(s *config.ShareddataConfig) {
		s.NodeID = "node-sb"
		s.Encrypt = false
	})
	t.Run("plaintext insert", func(t *testing.T) {
		var inserted map[string]any
		fc := &fakeSupabaseClient{
			insertFn: func(_ string, rows any, out any) error {
				inserted = rows.(map[string]any)
				*(out.(*[]supabaseRow)) = []supabaseRow{{ID: 9}}
				return nil
			},
		}
		withSupabaseClient(t, fc)
		p := NewSupabaseProvider("tbl", time.Second)
		p.seen[100] = struct{}{}
		p.lastID = 20
		if err := p.Send(context.Background(), &SharedMessage{MsgID: "m1", NodeID: "node-sb", Topic: "t", Payload: "p"}); err != nil {
			t.Fatalf("Send 失败: %v", err)
		}
		if inserted["msg_id"] != "m1" || inserted["node_id"] != "node-sb" || inserted["topic"] != "t" || inserted["payload"] != "p" || inserted["encrypted"] != false {
			t.Fatalf("Insert 行内容不正确: %+v", inserted)
		}
		if _, ok := p.seen[9]; !ok {
			t.Fatalf("Send 后应记录已见 ID")
		}
		if p.lastID != 20 {
			t.Fatalf("较小的返回 ID 不应降低 lastID: %d", p.lastID)
		}
	})

	t.Run("insert error records error", func(t *testing.T) {
		fc := &fakeSupabaseClient{
			insertFn: func(_ string, _ any, _ any) error { return errors.New("insert boom") },
		}
		withSupabaseClient(t, fc)
		p := NewSupabaseProvider("tbl", time.Second)
		if err := p.Send(context.Background(), &SharedMessage{MsgID: "m1"}); err == nil {
			t.Fatalf("Insert 失败应返回错误")
		}
		if st := p.Status(); !strings.Contains(st.LastError, "Insert 失败") {
			t.Fatalf("应记录 Insert 错误: %+v", st)
		}
	})

	t.Run("encrypt payload", func(t *testing.T) {
		key := []byte(strings.Repeat("k", 32))
		var inserted map[string]any
		fc := &fakeSupabaseClient{
			insertFn: func(_ string, rows any, _ any) error {
				inserted = rows.(map[string]any)
				return nil
			},
		}
		withSupabaseClient(t, fc)
		p := NewSupabaseProvider("tbl", time.Second)
		p.encryptOn = true
		p.encryptKey = key
		if err := p.Send(context.Background(), &SharedMessage{MsgID: "m2", Payload: "secret"}); err != nil {
			t.Fatalf("加密 Send 失败: %v", err)
		}
		if inserted["encrypted"] != true {
			t.Fatalf("encrypted 标记应为 true: %+v", inserted)
		}
		plain, err := Open(key, []byte(inserted["payload"].(string)))
		if err != nil || string(plain) != "secret" {
			t.Fatalf("加密载荷无法解开: %q %v", plain, err)
		}
	})

	t.Run("seal failure", func(t *testing.T) {
		fc := &fakeSupabaseClient{}
		withSupabaseClient(t, fc)
		p := NewSupabaseProvider("tbl", time.Second)
		p.encryptOn = true
		p.encryptKey = []byte{1}
		if err := p.Send(context.Background(), &SharedMessage{MsgID: "m3", Payload: "x"}); err == nil {
			t.Fatalf("Seal 失败应返回错误")
		}
		if fc.insertCalls != 0 {
			t.Fatalf("Seal 失败不应执行 Insert")
		}
		if st := p.Status(); !strings.Contains(st.LastError, "Seal 失败") {
			t.Fatalf("应记录 Seal 错误: %+v", st)
		}
	})
}

func TestSupabaseProviderTick(t *testing.T) {
	setShareddataCfg(t, func(s *config.ShareddataConfig) {
		s.NodeID = "local-node"
		s.Encrypt = false
	})

	// 让 ServiceNodeID 返回 local-node
	svc := NewService(NewRepository())
	fake := newFakeProvider("fake", "local-node")
	svc.Register(fake)
	oldDefault := defaultSvc
	defaultSvc = svc
	t.Cleanup(func() { defaultSvc = oldDefault })

	key := []byte(strings.Repeat("z", 32))
	encryptedPayload, err := Seal(key, []byte("from-remote"))
	if err != nil {
		t.Fatal(err)
	}

	fc := &fakeSupabaseClient{
		selectFn: func(_ string, _ url.Values, out any) error {
			rows := out.(*[]supabaseRow)
			*rows = []supabaseRow{
				{ID: 11, MsgID: "m11", NodeID: "local-node", Topic: "t/self", Payload: "self"},
				{ID: 12, MsgID: "m12", NodeID: "remote", Topic: "t/a", Payload: string(encryptedPayload), Encrypted: true},
				{ID: 12, MsgID: "m12", NodeID: "remote", Topic: "t/a", Payload: string(encryptedPayload), Encrypted: true},
				{ID: 13, MsgID: "m13", NodeID: "remote", Topic: "t/b", Payload: `{"v":1,"enc":"aes-256-gcm","data":"AAAA"}`, Encrypted: true},
				{ID: 14, MsgID: "m14", NodeID: "remote", Topic: "t/c", Payload: "plain"},
			}
			return nil
		},
	}
	withSupabaseClient(t, fc)

	p := NewSupabaseProvider("tbl", time.Second)
	p.encryptOn = true
	p.encryptKey = key
	p.lastID = 10
	for id := -1; id >= -2001; id-- {
		p.seen[id] = struct{}{}
	}

	var got []*SharedMessage
	p.OnReceive(func(ctx context.Context, msg *SharedMessage) error {
		got = append(got, msg)
		if msg.MsgID == "m14" {
			return errors.New("dispatch failed")
		}
		return nil
	})

	p.tick(context.Background())

	if fc.lastTable != "tbl" {
		t.Fatalf("Select 表名不正确: %q", fc.lastTable)
	}
	q := fc.query()
	if q.Get("id") != "gt.10" || q.Get("order") != "id.asc" || q.Get("limit") != "50" {
		t.Fatalf("tick 查询参数不正确: %v", q)
	}
	if p.lastID != 14 {
		t.Fatalf("lastID 应推进到 14: %d", p.lastID)
	}
	if len(got) != 3 {
		t.Fatalf("应分发 3 条（跳过自己/重复），实际 %d", len(got))
	}
	if got[0].MsgID != "m12" || got[0].Payload != "from-remote" || got[0].Provider != "supabase" {
		t.Fatalf("加密消息解密结果不正确: %+v", got[0])
	}
	if got[1].MsgID != "m13" || !strings.Contains(got[1].Payload, "aes-256-gcm") {
		t.Fatalf("Open 失败应保留原文: %+v", got[1])
	}
	if got[2].MsgID != "m14" || got[2].Payload != "plain" {
		t.Fatalf("明文消息不正确: %+v", got[2])
	}
	if len(p.seen) > 600 {
		t.Fatalf("seen 超过 2000 应裁剪到约 500: len=%d", len(p.seen))
	}

	// Select 错误记录 lastError
	failClient := &fakeSupabaseClient{
		selectFn: func(_ string, _ url.Values, _ any) error { return errors.New("poll boom") },
	}
	withSupabaseClient(t, failClient)
	p2 := NewSupabaseProvider("tbl", time.Second)
	p2.tick(context.Background())
	if st := p2.Status(); !strings.Contains(st.LastError, "poll 失败") {
		t.Fatalf("poll 失败应记录错误: %+v", st)
	}

	// lastID=0 时查询不带 id 条件
	var seenQuery url.Values
	emptyClient := &fakeSupabaseClient{
		selectFn: func(_ string, q url.Values, _ any) error {
			seenQuery = q
			return nil
		},
	}
	withSupabaseClient(t, emptyClient)
	p3 := NewSupabaseProvider("tbl", time.Second)
	p3.tick(context.Background())
	if seenQuery.Get("id") != "" || seenQuery.Get("order") != "id.asc" {
		t.Fatalf("lastID=0 查询不正确: %v", seenQuery)
	}
}

func TestSupabaseProviderPollLoopExits(t *testing.T) {
	withSupabaseClient(t, nil)
	p := NewSupabaseProvider("tbl", time.Hour)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.pollLoop(ctx)

	p2 := NewSupabaseProvider("tbl", time.Hour)
	p2.Stop()
	p2.pollLoop(context.Background())
}

func TestSupabaseRowJSON(t *testing.T) {
	row := supabaseRow{ID: 1, MsgID: "m", NodeID: "n", Topic: "t", Payload: "p", Encrypted: true, CreatedAt: "c"}
	b, err := json.Marshal(row)
	if err != nil || !strings.Contains(string(b), `"msg_id":"m"`) {
		t.Fatalf("row JSON 映射不正确: %s %v", b, err)
	}
}
