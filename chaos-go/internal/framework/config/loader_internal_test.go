package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestConfigDefaultsAndDSN(t *testing.T) {
	old := globalConfig
	globalConfig = nil
	defer func() { globalConfig = old }()

	missing := filepath.Join(t.TempDir(), "missing.yaml")
	t.Setenv("CONFIG_FILE", missing)
	cfg := LoadConfig()
	if cfg.Server.Host != "0.0.0.0" || cfg.Server.Port != 8080 {
		t.Fatalf("server 默认值不正确: %+v", cfg.Server)
	}
	if cfg.Database.Type != "postgres" || cfg.Log.RetentionDays != 15 || cfg.Feature.FileLink != true {
		t.Fatalf("默认配置不正确: %+v", cfg)
	}
	if cfg.Pprof.Host != "127.0.0.1" || cfg.Pprof.Enabled {
		t.Fatalf("pprof 默认值不正确: %+v", cfg.Pprof)
	}
	if got := GetConfig(); got != cfg {
		t.Fatalf("GetConfig 应返回已加载实例")
	}

	dsn := cfg.Database.GetDSN()
	if !strings.Contains(dsn, "dbname=chaos") || !strings.Contains(dsn, "sslmode=disable") {
		t.Fatalf("PostgreSQL DSN 不正确: %q", dsn)
	}
	sqliteDSN := (&DatabaseConfig{Type: "sqlite", Path: "data/chaos.db"}).GetDSN()
	if sqliteDSN != "data/chaos.db" {
		t.Fatalf("SQLite DSN 不正确: %q", sqliteDSN)
	}
	if got := buildSQLiteDSN("file.db", []string{"busy_timeout=10000"}); got != "file.db?_pragma=busy_timeout%3D10000" {
		t.Fatalf("buildSQLiteDSN 不正确: %q", got)
	}
	if got := buildSQLiteDSN("file.db?x=1", []string{"a=b"}); got != "file.db?x=1&_pragma=a%3Db" {
		t.Fatalf("带已有查询参数的 DSN 不正确: %q", got)
	}
	if got := buildSQLiteDSN("file.db", nil); got != "file.db" {
		t.Fatalf("无 pragma 时应返回原 DSN: %q", got)
	}
	if (&ServerConfig{Host: "127.0.0.1", Port: 8080}).GetAddress() != "127.0.0.1:8080" {
		t.Fatalf("GetAddress 不正确")
	}
}

func TestLoadYAMLAndStringList(t *testing.T) {
	old := globalConfig
	globalConfig = nil
	defer func() { globalConfig = old }()

	yamlText := `
server:
  host: "127.0.0.1"
  port: 18080
  request_timeout_sec: 12
  slow_request_ms: 250
db:
  type: "sqlite"
  path: "test.db"
auth:
  token: "cfg-token"
  deny_actions: "delete, list"
log:
  retention_days: 3
pprof:
  enabled: true
  port: 16060
feature:
  file_link: false
`
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(yamlText), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONFIG_FILE", path)
	cfg := LoadConfig()
	if cfg.Server.Port != 18080 || cfg.Server.RequestTimeoutSec != 12 || cfg.Server.SlowRequestMs != 250 {
		t.Fatalf("server yaml 解析不正确: %+v", cfg.Server)
	}
	if cfg.Database.Type != "sqlite" || cfg.Database.Path != "test.db" {
		t.Fatalf("db yaml 解析不正确: %+v", cfg.Database)
	}
	if cfg.Auth.Token != "cfg-token" || len(cfg.Auth.DenyActions) != 2 || cfg.Auth.DenyActions[0] != "delete" {
		t.Fatalf("auth yaml 解析不正确: %+v", cfg.Auth)
	}
	if cfg.Log.RetentionDays != 3 || !cfg.Pprof.Enabled || cfg.Pprof.Port != 16060 || cfg.Feature.FileLink {
		t.Fatalf("其他配置解析不正确: %+v", cfg)
	}

	var list StringList
	if err := yaml.Unmarshal([]byte("[a, b]\n"), &list); err != nil || len(list) != 2 || list[1] != "b" {
		t.Fatalf("StringList 序列解析不正确: %v err=%v", list, err)
	}
}

func TestSupabaseAvailableAndCaptchaDefaults(t *testing.T) {
	var sb SupabaseConfig
	if sb.Available() {
		t.Fatalf("空配置不应 Available")
	}
	sb = SupabaseConfig{URL: "https://x.supabase.co", SecretKey: "k", Tables: StringList{"t1"}}
	if !sb.Available() {
		t.Fatalf("完整配置应 Available")
	}
	capCfg := &CaptchaConfig{}
	if capCfg.EffectiveOcrServiceURL() != "http://127.0.0.1:31000" || capCfg.EffectiveTimeout() != 10 {
		t.Fatalf("captcha 默认值不正确")
	}
	if (&CaptchaConfig{TimeoutSec: 5}).EffectiveTimeout() != 5 {
		t.Fatalf("captcha timeout 覆盖不正确")
	}
}
