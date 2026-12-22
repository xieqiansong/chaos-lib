package httpclient_test

import (
	"testing"
	"time"

	"chaos-go/internal/framework/httpclient"
)

func TestNewTimeout(t *testing.T) {
	if got := httpclient.New(0).Timeout; got != httpclient.DefaultTimeout {
		t.Fatalf("默认超时应为 %v，得到 %v", httpclient.DefaultTimeout, got)
	}
	if got := httpclient.New(3 * time.Second).Timeout; got != 3*time.Second {
		t.Fatalf("自定义超时错误: %v", got)
	}
}
