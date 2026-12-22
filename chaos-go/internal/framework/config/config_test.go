package config_test

import (
	"testing"

	"chaos-go/internal/framework/config"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSetDBInjection(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql.DB: %v", err)
	}
	defer sqlDB.Close()

	prev := config.SetDB(db)
	defer config.SetDB(prev)

	got, err := config.DB()
	if err != nil {
		t.Fatalf("DB() 返回错误: %v", err)
	}
	if got != db {
		t.Fatalf("DB() 未返回注入的实例")
	}
}

func TestAuthConfigEnvFallback(t *testing.T) {
	t.Setenv("CHAOS_API_TOKEN", "env-token")
	t.Setenv("CHAOS_API_DENY_ACTIONS", "delete, list")

	empty := config.AuthConfig{}
	if got := empty.EffectiveToken(); got != "env-token" {
		t.Fatalf("EffectiveToken() = %q, want env-token", got)
	}
	if !empty.DenyAction("delete") || !empty.DenyAction("list") || empty.DenyAction("get") {
		t.Fatalf("DenyAction 环境变量回退行为不正确")
	}

	cfg := config.AuthConfig{Token: "cfg-token", DenyActions: config.StringList{"run"}}
	if got := cfg.EffectiveToken(); got != "cfg-token" {
		t.Fatalf("配置 Token 应优先于环境变量，得到 %q", got)
	}
	if !cfg.DenyAction("run") || cfg.DenyAction("delete") {
		t.Fatalf("配置 DenyActions 应优先于环境变量")
	}
}

func TestServerRequestTimeoutDefault(t *testing.T) {
	if d := (config.ServerConfig{}).EffectiveRequestTimeout(); d.Seconds() != 60 {
		t.Fatalf("默认超时应为 60s，得到 %v", d)
	}
	if d := (config.ServerConfig{RequestTimeoutSec: 5}).EffectiveRequestTimeout(); d.Seconds() != 5 {
		t.Fatalf("配置超时应为 5s，得到 %v", d)
	}
}

func TestServerSlowRequestDefault(t *testing.T) {
	if ms := (config.ServerConfig{}).EffectiveSlowRequestMs(); ms != 1000 {
		t.Fatalf("默认慢请求阈值应为 1000ms，得到 %d", ms)
	}
	if ms := (config.ServerConfig{SlowRequestMs: 50}).EffectiveSlowRequestMs(); ms != 50 {
		t.Fatalf("配置慢请求阈值应为 50ms，得到 %d", ms)
	}
}

func TestPprofDefaultsLoopback(t *testing.T) {
	if got := (&config.PprofConfig{}).GetAddress(); got != "127.0.0.1:6060" {
		t.Fatalf("pprof 默认地址应为 127.0.0.1:6060，得到 %q", got)
	}
	if !(&config.PprofConfig{}).IsLoopback() || !(&config.PprofConfig{Host: "localhost"}).IsLoopback() || !(&config.PprofConfig{Host: "::1"}).IsLoopback() {
		t.Fatalf("回环地址判断不正确")
	}
	if (&config.PprofConfig{Host: "0.0.0.0"}).IsLoopback() || (&config.PprofConfig{Host: "192.168.1.10"}).IsLoopback() {
		t.Fatalf("非回环地址不应判为 loopback")
	}
}
