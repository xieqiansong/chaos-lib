package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/testutil"
	"gorm.io/gorm"
)

const daemonPortForwardDDL = `CREATE TABLE port_forwarding (
	id INTEGER PRIMARY KEY,
	name TEXT,
	direction TEXT,
	port INTEGER,
	bind_address TEXT,
	target_host TEXT,
	target_port INTEGER,
	ssh_connection_id INTEGER,
	status INTEGER,
	is_deleted INTEGER DEFAULT 0,
	sort_order INTEGER DEFAULT 0,
	last_error TEXT
)`

const daemonSSHConnectionsDDL = `CREATE TABLE ssh_connections (
	id INTEGER PRIMARY KEY,
	host TEXT,
	port INTEGER,
	username TEXT,
	auth_type TEXT,
	password TEXT,
	private_key TEXT,
	passphrase TEXT,
	is_deleted INTEGER DEFAULT 0
)`

type stubDaemonClient struct {
	healthzFn func(context.Context) error
	syncFn    func(context.Context, SyncRequest) (SyncResponse, error)
	statusFn  func(context.Context) (StatusResponse, error)
}

func (s *stubDaemonClient) Healthz(ctx context.Context) error {
	if s.healthzFn != nil {
		return s.healthzFn(ctx)
	}
	return nil
}

func (s *stubDaemonClient) Sync(ctx context.Context, req SyncRequest) (SyncResponse, error) {
	if s.syncFn != nil {
		return s.syncFn(ctx, req)
	}
	return SyncResponse{}, nil
}

func (s *stubDaemonClient) Status(ctx context.Context) (StatusResponse, error) {
	if s.statusFn != nil {
		return s.statusFn(ctx)
	}
	return StatusResponse{}, nil
}

func setupDaemonConfig(t *testing.T, dbPath string) *config.AppConfig {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("db:\n  type: sqlite\n  path: \"unused.db\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONFIG_FILE", cfgPath)
	cfg := config.GetConfig()
	oldDB, oldPF := cfg.Database, cfg.Portfwd
	cfg.Database.Type = "sqlite"
	cfg.Database.Path = dbPath
	t.Cleanup(func() {
		cfg.Database = oldDB
		cfg.Portfwd = oldPF
	})
	return cfg
}

func createDaemonTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.Exec(daemonPortForwardDDL).Error; err != nil {
		t.Fatalf("create port_forwarding: %v", err)
	}
	if err := db.Exec(daemonSSHConnectionsDDL).Error; err != nil {
		t.Fatalf("create ssh_connections: %v", err)
	}
}

func withGlobalTestClient(t *testing.T, c Client) {
	t.Helper()
	old := GlobalClient
	GlobalClient = c
	t.Cleanup(func() { GlobalClient = old })
}

func runWithDBUnavailable(t *testing.T, fn func()) {
	t.Helper()
	cfg := config.GetConfig()
	oldPath := cfg.Database.Path
	cfg.Database.Path = t.TempDir()
	prev := config.SetDB(nil)
	defer func() {
		config.SetDB(prev)
		cfg.Database.Path = oldPath
	}()
	fn()
}

func TestDaemonClientErrorResponses(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	mux.HandleFunc("/sync", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	})
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{bad-json"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cli := NewDaemonClient(srv.URL)
	ctx := context.Background()

	if err := cli.Healthz(ctx); err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("Healthz 非 200 应报错: %v", err)
	}
	if _, err := cli.Sync(ctx, SyncRequest{Version: 1}); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("Sync 非 200 应报错: %v", err)
	}
	if _, err := cli.Status(ctx); err == nil {
		t.Fatalf("Status 非法 JSON 应报错")
	}

	badMux := http.NewServeMux()
	badMux.HandleFunc("/sync", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not-json"))
	})
	badSrv := httptest.NewServer(badMux)
	defer badSrv.Close()
	badCli := NewDaemonClient(badSrv.URL)
	if _, err := badCli.Sync(ctx, SyncRequest{}); err == nil || !strings.Contains(err.Error(), "unmarshal") {
		t.Fatalf("Sync 非法 JSON 应报错: %v", err)
	}
}

func TestDaemonClientTimeoutAndCanceledContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()

	cli := NewDaemonClient(srv.URL)
	cli.hc.Timeout = 20 * time.Millisecond
	if err := cli.Healthz(context.Background()); err == nil {
		t.Fatalf("超时应返回错误")
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := cli.Healthz(canceled); err == nil {
		t.Fatalf("已取消 context 的 Healthz 应报错")
	}
	if _, err := cli.Sync(canceled, SyncRequest{}); err == nil {
		t.Fatalf("已取消 context 的 Sync 应报错")
	}
	if _, err := cli.Status(canceled); err == nil {
		t.Fatalf("已取消 context 的 Status 应报错")
	}
}

func TestSyncAndCheckStubBranches(t *testing.T) {
	setupDaemonConfig(t, filepath.Join(t.TempDir(), "daemon.db"))
	db := testutil.NewTestDB(t)
	createDaemonTables(t, db)
	if err := db.Exec(`INSERT INTO port_forwarding
		(id, name, direction, port, bind_address, target_host, target_port, ssh_connection_id, status, is_deleted, sort_order)
		VALUES (42, 'direct-rule', 'direct', 20042, '', '10.0.0.9', 8080, 0, 1, 0, 0)`).Error; err != nil {
		t.Fatal(err)
	}

	t.Run("skipped", func(t *testing.T) {
		var statusCalled atomic.Bool
		withGlobalTestClient(t, &stubDaemonClient{
			syncFn: func(ctx context.Context, req SyncRequest) (SyncResponse, error) {
				return SyncResponse{Skipped: []SkippedRule{{RuleID: 42, Reason: "port in use"}}}, nil
			},
			statusFn: func(ctx context.Context) (StatusResponse, error) {
				statusCalled.Store(true)
				return StatusResponse{}, nil
			},
		})
		running, lastErr, reconnects, startedAt := SyncAndCheck(context.Background(), 42)
		if running || lastErr != "port in use" || reconnects != 0 || startedAt != 0 {
			t.Fatalf("skipped 分支返回值不正确: %v %q %d %d", running, lastErr, reconnects, startedAt)
		}
		if statusCalled.Load() {
			t.Fatalf("命中 skipped 时不应再调用 Status")
		}
	})

	t.Run("sync error", func(t *testing.T) {
		withGlobalTestClient(t, &stubDaemonClient{
			syncFn: func(ctx context.Context, req SyncRequest) (SyncResponse, error) {
				return SyncResponse{}, errors.New("sync down")
			},
		})
		if running, lastErr, _, _ := SyncAndCheck(context.Background(), 42); running || lastErr != "" {
			t.Fatalf("sync 失败应返回零值")
		}
	})

	t.Run("status error", func(t *testing.T) {
		withGlobalTestClient(t, &stubDaemonClient{
			statusFn: func(ctx context.Context) (StatusResponse, error) {
				return StatusResponse{}, errors.New("status down")
			},
		})
		if running, lastErr, _, _ := SyncAndCheck(context.Background(), 42); running || lastErr != "" {
			t.Fatalf("status 失败应返回零值")
		}
	})

	t.Run("status matched", func(t *testing.T) {
		withGlobalTestClient(t, &stubDaemonClient{
			statusFn: func(ctx context.Context) (StatusResponse, error) {
				return StatusResponse{Rules: []RuleStatus{
					{RuleID: 1, Running: false},
					{RuleID: 42, Running: true, LastError: "dial", SSHReconnectCount: 3, StartedAt: 99},
				}}, nil
			},
		})
		running, lastErr, reconnects, startedAt := SyncAndCheck(context.Background(), 42)
		if !running || lastErr != "dial" || reconnects != 3 || startedAt != 99 {
			t.Fatalf("status 匹配结果不正确: %v %q %d %d", running, lastErr, reconnects, startedAt)
		}
	})

	t.Run("status missing rule", func(t *testing.T) {
		withGlobalTestClient(t, &stubDaemonClient{
			statusFn: func(ctx context.Context) (StatusResponse, error) {
				return StatusResponse{Rules: []RuleStatus{{RuleID: 1, Running: true}}}, nil
			},
		})
		if running, lastErr, _, _ := SyncAndCheck(context.Background(), 42); running || lastErr != "" {
			t.Fatalf("未上报规则应返回零值")
		}
	})

	t.Run("build sync request error", func(t *testing.T) {
		var syncCalled atomic.Bool
		withGlobalTestClient(t, &stubDaemonClient{
			syncFn: func(ctx context.Context, req SyncRequest) (SyncResponse, error) {
				syncCalled.Store(true)
				return SyncResponse{}, nil
			},
		})
		runWithDBUnavailable(t, func() {
			if running, lastErr, _, _ := SyncAndCheck(context.Background(), 42); running || lastErr != "" {
				t.Fatalf("BuildSyncRequest 失败应返回零值")
			}
		})
		if syncCalled.Load() {
			t.Fatalf("BuildSyncRequest 失败时不应调用 Sync")
		}
	})
}

func TestDoSyncAndDoStatusWrappers(t *testing.T) {
	setupDaemonConfig(t, filepath.Join(t.TempDir(), "daemon.db"))
	db := testutil.NewTestDB(t)
	createDaemonTables(t, db)
	if err := db.Exec(`INSERT INTO port_forwarding
		(id, name, direction, port, bind_address, target_host, target_port, ssh_connection_id, status, is_deleted, sort_order, last_error)
		VALUES (7, 'direct-rule', 'direct', 20007, '', '10.0.0.7', 8080, 0, 1, 0, 0, 'old')`).Error; err != nil {
		t.Fatal(err)
	}

	var syncCalls atomic.Int32
	var syncResp SyncResponse
	var syncErr error
	var statusResp StatusResponse
	var statusErr error
	withGlobalTestClient(t, &stubDaemonClient{
		syncFn: func(ctx context.Context, req SyncRequest) (SyncResponse, error) {
			syncCalls.Add(1)
			return syncResp, syncErr
		},
		statusFn: func(ctx context.Context) (StatusResponse, error) {
			return statusResp, statusErr
		},
	})

	// 成功：Added 分支
	syncResp = SyncResponse{Accepted: 1, Added: 1}
	DoSync()
	if syncCalls.Load() != 1 {
		t.Fatalf("DoSync 应调用一次 Sync")
	}

	// Skipped 分支、无变化分支、Sync 失败分支
	syncResp = SyncResponse{Skipped: []SkippedRule{{RuleID: 7, Reason: "skip"}}}
	DoSync()
	syncResp = SyncResponse{}
	DoSync()
	syncResp = SyncResponse{}
	syncErr = errors.New("sync failed")
	DoSync()
	syncErr = nil
	if syncCalls.Load() != 4 {
		t.Fatalf("DoSync 调用次数不正确: %d", syncCalls.Load())
	}

	// DoStatus 成功写回 last_error
	statusResp = StatusResponse{Rules: []RuleStatus{{RuleID: 7, LastError: "boom"}}}
	DoStatus()
	var lastErr string
	if err := db.Raw("SELECT last_error FROM port_forwarding WHERE id = 7").Scan(&lastErr).Error; err != nil {
		t.Fatal(err)
	}
	if lastErr != "boom" {
		t.Fatalf("DoStatus 应写回 last_error=boom，得到 %q", lastErr)
	}

	// doStatus 拉取失败不写库
	statusErr = errors.New("status failed")
	doStatus(context.Background())
	statusErr = nil

	// 写回时数据库不可用：静默返回
	runWithDBUnavailable(t, func() {
		doStatus(context.Background())
	})
	// doSync 时 BuildSyncRequest 失败：静默返回
	runWithDBUnavailable(t, func() {
		doSync(context.Background())
	})
	if syncCalls.Load() != 4 {
		t.Fatalf("BuildSyncRequest 失败时不应再调用 Sync，得到 %d", syncCalls.Load())
	}
}

func TestBuildSyncRequestFilterOrderAndSSH(t *testing.T) {
	setupDaemonConfig(t, filepath.Join(t.TempDir(), "daemon.db"))
	db := testutil.NewTestDB(t)
	createDaemonTables(t, db)

	if err := db.Exec(`INSERT INTO ssh_connections
		(id, host, port, username, auth_type, password, private_key, passphrase, is_deleted)
		VALUES (1, 'jump.example', 2200, 'alice', 'key', '', 'PRIVATE-KEY', 'phrase', 0),
		       (2, 'deleted.example', 22, 'bob', 'password', 'pw', '', '', 1)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO port_forwarding
		(id, name, direction, port, bind_address, target_host, target_port, ssh_connection_id, status, is_deleted, sort_order)
		VALUES
		(10, 'direct-rule', 'direct', 20010, '', '10.0.0.10', 8080, 0, 1, 0, 2),
		(11, 'ssh-rule', 'local', 20011, '10.1.1.1', '10.0.0.11', 9090, 1, 1, 0, 1),
		(12, 'ssh-deleted', 'local', 20012, '', '10.0.0.12', 8080, 2, 1, 0, 0),
		(13, 'disabled', 'local', 20013, '', '10.0.0.13', 8080, 1, 0, 0, 0),
		(14, 'rule-soft-deleted', 'local', 20014, '', '10.0.0.14', 8080, 1, 1, 1, 0)`).Error; err != nil {
		t.Fatal(err)
	}

	req, err := BuildSyncRequest()
	if err != nil {
		t.Fatalf("BuildSyncRequest: %v", err)
	}
	if req.Version != 1 || req.SentAt <= 0 {
		t.Fatalf("请求头不正确: %+v", req)
	}
	if len(req.Rules) != 2 {
		t.Fatalf("应输出 2 条规则，得到 %d: %+v", len(req.Rules), req.Rules)
	}
	if req.Rules[0].ID != 11 || req.Rules[1].ID != 10 {
		t.Fatalf("规则应按 sort_order, id 升序: %+v", req.Rules)
	}

	sshRule := req.Rules[0]
	if sshRule.Name != "ssh-rule" || sshRule.Direction != DirectionLocal || sshRule.Port != 20011 ||
		sshRule.BindAddress != "10.1.1.1" || sshRule.TargetHost != "10.0.0.11" || sshRule.TargetPort != 9090 {
		t.Fatalf("SSH 规则基础字段不正确: %+v", sshRule)
	}
	if sshRule.SSH == nil {
		t.Fatalf("SSH 规则应内联凭据")
	}
	cred := sshRule.SSH
	if cred.Host != "jump.example" || cred.Port != 2200 || cred.Username != "alice" ||
		cred.AuthType != "key" || cred.PrivateKey != "PRIVATE-KEY" || cred.Passphrase != "phrase" || cred.Password != "" {
		t.Fatalf("SSH 凭据字段透传不正确: %+v", cred)
	}

	direct := req.Rules[1]
	if direct.SSH != nil || direct.BindAddress != "0.0.0.0" || direct.TargetPort != 8080 {
		t.Fatalf("direct 规则不正确: %+v", direct)
	}
}

func TestBuildSyncRequestMissingTables(t *testing.T) {
	setupDaemonConfig(t, filepath.Join(t.TempDir(), "daemon.db"))

	t.Run("port_forwarding 表缺失", func(t *testing.T) {
		testutil.NewTestDB(t)
		if _, err := BuildSyncRequest(); err == nil {
			t.Fatalf("port_forwarding 表缺失时应返回错误")
		}
	})

	t.Run("ssh_connections 表缺失时跳过 SSH 规则", func(t *testing.T) {
		db := testutil.NewTestDB(t)
		if err := db.Exec(daemonPortForwardDDL).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec(`INSERT INTO port_forwarding
			(id, name, direction, port, bind_address, target_host, target_port, ssh_connection_id, status, is_deleted, sort_order)
			VALUES (1, 'ssh-rule', 'local', 20001, '', '10.0.0.1', 8080, 1, 1, 0, 0)`).Error; err != nil {
			t.Fatal(err)
		}
		req, err := BuildSyncRequest()
		if err != nil {
			t.Fatalf("BuildSyncRequest: %v", err)
		}
		if len(req.Rules) != 0 {
			t.Fatalf("SSH 表缺失时应跳过规则: %+v", req.Rules)
		}
	})
}

func TestPluginStartAndStopWithMockDaemon(t *testing.T) {
	cfg := setupDaemonConfig(t, filepath.Join(t.TempDir(), "daemon.db"))
	db := testutil.NewTestDB(t)
	createDaemonTables(t, db)
	if err := db.Exec(`INSERT INTO port_forwarding
		(id, name, direction, port, bind_address, target_host, target_port, ssh_connection_id, status, is_deleted, sort_order)
		VALUES (1, 'direct-rule', 'direct', 20001, '', '10.0.0.1', 8080, 0, 1, 0, 0)`).Error; err != nil {
		t.Fatal(err)
	}

	var syncCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/sync", func(w http.ResponseWriter, r *http.Request) {
		syncCalls.Add(1)
		var req SyncRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		_ = json.NewEncoder(w).Encode(SyncResponse{Accepted: len(req.Rules), Added: len(req.Rules)})
	})
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(StatusResponse{})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	old := GlobalClient
	t.Cleanup(func() { GlobalClient = old })
	cfg.Portfwd.DaemonAddr = srv.URL

	if err := start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if err := stop(); err != nil {
		t.Fatalf("重复 stop 应幂等: %v", err)
	}
	if syncCalls.Load() < 1 {
		t.Fatalf("健康检查通过后应触发一次同步")
	}
}

func TestPluginStartDisabledAndUnhealthy(t *testing.T) {
	cfg := setupDaemonConfig(t, filepath.Join(t.TempDir(), "daemon.db"))
	testutil.NewTestDB(t)

	t.Run("daemon_addr 为空时禁用", func(t *testing.T) {
		old := GlobalClient
		sentinel := &stubDaemonClient{}
		GlobalClient = sentinel
		t.Cleanup(func() { GlobalClient = old })
		cfg.Portfwd.DaemonAddr = ""
		if err := start(); err != nil {
			t.Fatalf("start: %v", err)
		}
		if GlobalClient != sentinel {
			t.Fatalf("禁用时不应替换 GlobalClient")
		}
		if err := stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
	})

	t.Run("健康检查失败仍启动轮询", func(t *testing.T) {
		var syncCalls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/sync" {
				syncCalls.Add(1)
			}
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer srv.Close()
		old := GlobalClient
		t.Cleanup(func() { GlobalClient = old })
		cfg.Portfwd.DaemonAddr = srv.URL

		if err := start(); err != nil {
			t.Fatalf("start: %v", err)
		}
		if err := stop(); err != nil {
			t.Fatalf("stop: %v", err)
		}
		if syncCalls.Load() != 0 {
			t.Fatalf("健康检查失败时不应立即同步")
		}
	})
}
