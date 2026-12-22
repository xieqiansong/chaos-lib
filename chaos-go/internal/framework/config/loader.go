package config

import (
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type AppConfig struct {
	Server     ServerConfig     `yaml:"server"`
	Auth       AuthConfig       `yaml:"auth"`
	Database   DatabaseConfig   `yaml:"db"`
	Pprof      PprofConfig      `yaml:"pprof"`
	Mqtt       MqttConfig       `yaml:"mqtt"`
	Supabase   SupabaseConfig   `yaml:"supabase"`
	Shareddata ShareddataConfig `yaml:"shareddata"`
	Portfwd    PortfwdConfig    `yaml:"portfwd"`
	Log        LogConfig        `yaml:"log"`
	Feature    FeatureConfig    `yaml:"feature"`
	DeepSeek   DeepSeekConfig   `yaml:"deepseek"`
	Baidu      BaiduConfig      `yaml:"baidu"`
	Lucky      LuckyConfig      `yaml:"lucky"`
	Stun       StunConfig       `yaml:"stun"`
	Captcha    CaptchaConfig    `yaml:"captcha"`
}

// PortfwdConfig 端口转发模块的全局配置。
// daemon_addr 留空 = 禁用 daemon 集成，fallback 到 GlobalPortForwarder 单体内置。
type PortfwdConfig struct {
	SvcPullIntervalSec int    `yaml:"svc_pull_interval_sec"`
	DaemonAddr         string `yaml:"daemon_addr"`
}

func (c PortfwdConfig) EffectiveSvcPullInterval() int {
	if c.SvcPullIntervalSec <= 0 {
		return 30
	}
	return c.SvcPullIntervalSec
}

type ServerConfig struct {
	Host              string `yaml:"host"`
	Port              int    `yaml:"port"`
	RequestTimeoutSec int    `yaml:"request_timeout_sec"`
	SlowRequestMs     int    `yaml:"slow_request_ms"`
}

// EffectiveRequestTimeout 返回单请求超时；未配置或非正数时默认 60 秒。
func (c ServerConfig) EffectiveRequestTimeout() time.Duration {
	sec := c.RequestTimeoutSec
	if sec <= 0 {
		sec = 60
	}
	return time.Duration(sec) * time.Second
}

// EffectiveSlowRequestMs 返回慢请求告警阈值（毫秒）；未配置或非正数时默认 1000ms。
func (c ServerConfig) EffectiveSlowRequestMs() int {
	if c.SlowRequestMs <= 0 {
		return 1000
	}
	return c.SlowRequestMs
}

// AuthConfig 接口访问鉴权配置；字段留空时回退同名环境变量，保持旧部署兼容。
type AuthConfig struct {
	Token       string     `yaml:"token"`
	DenyActions StringList `yaml:"deny_actions"`
}

// EffectiveToken 返回全局访问令牌；配置未填时回退 CHAOS_API_TOKEN。
func (c AuthConfig) EffectiveToken() string {
	if c.Token != "" {
		return c.Token
	}
	return os.Getenv("CHAOS_API_TOKEN")
}

// DenyAction 判断 action 是否在禁止列表；配置未填时回退 CHAOS_API_DENY_ACTIONS（逗号分隔）。
func (c AuthConfig) DenyAction(action string) bool {
	if action == "" {
		return false
	}
	if len(c.DenyActions) > 0 {
		for _, item := range c.DenyActions {
			if strings.TrimSpace(item) == action {
				return true
			}
		}
		return false
	}
	raw := os.Getenv("CHAOS_API_DENY_ACTIONS")
	if raw == "" {
		return false
	}
	for _, part := range strings.Split(raw, ",") {
		if item := strings.TrimSpace(part); item != "" && item == action {
			return true
		}
	}
	return false
}

type DatabaseConfig struct {
	Type     string `yaml:"type"`
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	DBName   string `yaml:"name"`
	SSLMode  string `yaml:"sslmode"`
	Path     string `yaml:"path"`
}

type PprofConfig struct {
	Enabled bool   `yaml:"enabled"`
	Host    string `yaml:"host"`
	Port    int    `yaml:"port"`
}

// IsLoopback 判断 pprof 监听地址是否仅本机回环（未配置时按 127.0.0.1 处理）。
func (c *PprofConfig) IsLoopback() bool {
	host := strings.TrimSpace(c.Host)
	if host == "" || strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

type SupabaseConfig struct {
	URL            string     `yaml:"url"` // 项目地址，形如 https://<project-ref>.supabase.co
	SecretKey      string     `yaml:"secret_key"`
	PublishableKey string     `yaml:"publishable_key"`
	Schema         string     `yaml:"schema"`
	TimeoutSec     int        `yaml:"timeout_sec"`
	Tables         StringList `yaml:"tables"`
}

type StringList []string

func (s *StringList) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		parts := strings.Split(value.Value, ",")
		items := make(StringList, 0, len(parts))
		for _, part := range parts {
			if item := strings.TrimSpace(part); item != "" {
				items = append(items, item)
			}
		}
		*s = items
		return nil
	case yaml.SequenceNode:
		var raw []string
		if err := value.Decode(&raw); err != nil {
			return err
		}
		items := make(StringList, 0, len(raw))
		for _, part := range raw {
			if item := strings.TrimSpace(part); item != "" {
				items = append(items, item)
			}
		}
		*s = items
		return nil
	default:
		*s = StringList{}
		return nil
	}
}

func (c *SupabaseConfig) Available() bool {
	return c.URL != "" && c.SecretKey != "" && len(c.Tables) > 0
}

type MqttConfig struct {
	Enabled  bool   `yaml:"enabled"`
	Broker   string `yaml:"broker"`
	Prefix   string `yaml:"prefix"`
	ClientID string `yaml:"client_id"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`

	// Additional 额外 broker 列表，与主 broker 并行收发（每个条目注册为独立 provider）。
	Additional []MqttBrokerConfig `yaml:"additional"`
}

// MqttBrokerConfig 描述一个额外 broker。
// 条目存在即启用；Prefix 留空时复用主 broker 的 prefix。
type MqttBrokerConfig struct {
	Name     string `yaml:"name"` // provider 名称，留空自动取 mqtt-2、mqtt-3...
	Broker   string `yaml:"broker"`
	Prefix   string `yaml:"prefix"`
	ClientID string `yaml:"client_id"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

// ProviderThrottle 控制某个 Provider 的出站节流频率。
// MinIntervalSec=0 表示不节流，每次 Broadcast 都发送。
// 超过 MinIntervalSec 没有发过才会发下一条；中间的消息丢弃（不等同于聚合）。
type ProviderThrottle struct {
	MinIntervalSec int `yaml:"min_interval_sec"` // 两次发送之间的最小间隔秒数，0=不节流
}

// ShareddataConfig 是 shareddata 模块的配置根。
// NodeID / Encrypt / EncryptKey 为模块级共享配置，所有 Provider 复用。
// （原 MqttConfig 里的同名字段已迁移至此）
type ShareddataConfig struct {
	NodeID     string                      `yaml:"node_id"`     // 本机唯一标识；空则随机生成（重启会变）
	Encrypt    bool                        `yaml:"encrypt"`     // 载荷加密开关（AES-256-GCM）
	EncryptKey string                      `yaml:"encrypt_key"` // 32 字节 hex 或 base64
	Providers  map[string]ProviderThrottle `yaml:"providers"`   // key 是 provider.Name()，如 "supabase"
}

// Throttle 返回某个 provider 的节流配置，未配置则返回零值（不节流）。
func (c ShareddataConfig) Throttle(providerName string) ProviderThrottle {
	if p, ok := c.Providers[providerName]; ok {
		return p
	}
	return ProviderThrottle{}
}

// EffectiveMinInterval 返回节流秒数，考虑全局 Enable + provider 节流。
func (t ProviderThrottle) EffectiveMinInterval() int {
	return t.MinIntervalSec
}

type LogConfig struct {
	Level         string `yaml:"level"`
	FilePath      string `yaml:"file_path"`
	ToFile        bool   `yaml:"to_file"`
	ToConsole     bool   `yaml:"to_console"`
	RetentionDays int    `yaml:"retention_days"` // 按天轮转时保留的天数，0 或负数表示不清理，默认 15
}

type FeatureConfig struct {
	FileLink  bool `yaml:"file_link"`
	CronShell bool `yaml:"cron_shell"`
}

type DeepSeekConfig struct {
	APIKey string `yaml:"api_key"`
}

type BaiduConfig struct {
	AK string `yaml:"ak"`
}

type LuckyConfig struct {
	OpenToken       string `yaml:"open_token"`
	SyncIntervalSec int    `yaml:"sync_interval_sec"`
}

type StunConfig struct {
	PortForwardSyncIntervalSec int `yaml:"port_forward_sync_interval_sec"`
}

// CaptchaConfig 验证码识别引擎配置。
// chaos-go 的 RecognizeHandler 会将 /hello 请求转发到这里配置的 Python ddddocr 服务。
type CaptchaConfig struct {
	OcrServiceURL string `yaml:"ocr_service_url"` // Python OCR 服务根地址，如 http://127.0.0.1:31000
	TimeoutSec    int    `yaml:"timeout_sec"`     // 单次识别超时秒数
}

// EffectiveOcrServiceURL 返回带默认值的 OCR 服务地址。
func (c *CaptchaConfig) EffectiveOcrServiceURL() string {
	if c.OcrServiceURL == "" {
		return "http://127.0.0.1:31000"
	}
	return c.OcrServiceURL
}

func (c *CaptchaConfig) EffectiveTimeout() int {
	if c.TimeoutSec <= 0 {
		return 10
	}
	return c.TimeoutSec
}

var globalConfig *AppConfig

func defaultConfig() *AppConfig {
	return &AppConfig{
		Server:   ServerConfig{Host: "0.0.0.0", Port: 8080},
		Database: DatabaseConfig{Type: "postgres", Host: "localhost", Port: 5432, User: "postgres", DBName: "chaos", SSLMode: "disable", Path: "chaos.db"},
		Pprof:    PprofConfig{Host: "127.0.0.1", Port: 6060},
		Supabase: SupabaseConfig{Schema: "public", TimeoutSec: 15},
		Log:      LogConfig{Level: "info", FilePath: "logs/app.log", RetentionDays: 15},
		Feature:  FeatureConfig{FileLink: true},
		Lucky:    LuckyConfig{SyncIntervalSec: 60},
		Stun:     StunConfig{PortForwardSyncIntervalSec: 30},
	}
}

func LoadConfig() *AppConfig {
	if globalConfig != nil {
		return globalConfig
	}

	configPath := os.Getenv("CONFIG_FILE")
	if configPath == "" {
		configPath = filepath.Join(getConfigDir(), "configs", "config.yaml")
	}

	config := defaultConfig()

	if data, err := os.ReadFile(configPath); err == nil {
		if err := yaml.Unmarshal(data, config); err != nil {
			slog.Warn("解析配置文件失败，使用默认配置", "path", configPath, "err", err)
		}
	} else {
		slog.Warn("配置文件不存在，使用默认配置", "path", configPath)
	}

	if !config.Log.ToFile && !config.Log.ToConsole {
		config.Log.ToFile = true
		config.Log.ToConsole = true
	}

	// RetentionDays 零值表示用户未配置，默认保留 15 天；显式配置 <=0 则不清理
	if config.Log.RetentionDays == 0 {
		config.Log.RetentionDays = 15
	}

	globalConfig = config
	slog.Info("配置加载成功", "configPath", configPath)
	return config
}

func GetConfig() *AppConfig {
	if globalConfig == nil {
		return LoadConfig()
	}
	return globalConfig
}

func getConfigDir() string {
	cwd, err := os.Getwd()
	if err == nil {
		return cwd
	}

	execPath, err := os.Executable()
	if err == nil {
		return filepath.Dir(execPath)
	}

	return "."
}

func (c *DatabaseConfig) GetDSN() string {
	if c.Type == "sqlite" {
		return c.Path
	}
	return fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%d sslmode=%s",
		c.Host, c.User, c.Password, c.DBName, c.Port, c.SSLMode,
	)
}

func (c *ServerConfig) GetAddress() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

func (c *PprofConfig) GetAddress() string {
	host := strings.TrimSpace(c.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := c.Port
	if port <= 0 {
		port = 6060
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func InitLog() {
	cfg := GetConfig()
	if cfg == nil {
		return
	}

	var level slog.Level
	switch cfg.Log.Level {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	var writers []io.Writer
	if cfg.Log.ToConsole {
		writers = append(writers, os.Stderr)
	}

	if cfg.Log.ToFile && cfg.Log.FilePath != "" {
		dw, err := NewDailyWriter(cfg.Log.FilePath, cfg.Log.RetentionDays)
		if err != nil {
			slog.Warn("failed to init daily log file, falling back to console only", "path", cfg.Log.FilePath, "error", err)
		} else {
			retentionInfo := "不清理"
			if cfg.Log.RetentionDays > 0 {
				retentionInfo = fmt.Sprintf("保留 %d 天", cfg.Log.RetentionDays)
			}
			slog.Info("日志文件配置完成", "path", cfg.Log.FilePath, "mode", "按天轮转", "retention", retentionInfo)
			writers = append(writers, dw)
		}
	}

	if len(writers) == 0 {
		writers = append(writers, os.Stderr)
	}

	handler := slog.NewTextHandler(io.MultiWriter(writers...), &slog.HandlerOptions{Level: level})
	slog.SetDefault(slog.New(handler))
}
