package memcache

import (
	"bytes"
	"testing"
	"time"
)

func TestCacheSetGetDelAndEviction(t *testing.T) {
	c := New(2, time.Minute)
	c.Set("cat", "a", []byte("1"))
	c.Set("cat", "b", []byte("2"))
	if got, ok := c.Get("cat", "a"); !ok || !bytes.Equal(got, []byte("1")) {
		t.Fatalf("Get a 不正确: %q %v", got, ok)
	}
	if _, ok := c.Get("other", "a"); ok {
		t.Fatalf("不同 category 不应命中")
	}
	// 容量 2：Get(a) 刷新了 a 的最近使用时间，因此写入第三个键时淘汰最旧的 b
	c.Set("cat", "c", []byte("3"))
	if c.Len() != 2 {
		t.Fatalf("Len = %d, want 2", c.Len())
	}
	if _, ok := c.Get("cat", "b"); ok {
		t.Fatalf("最旧键 b 应被淘汰")
	}
	if !c.Del("cat", "a") {
		t.Fatalf("Del 已存在键应返回 true")
	}
	if c.Del("cat", "missing") {
		t.Fatalf("Del 不存在键应返回 false")
	}
}

func TestCacheTTLExpiry(t *testing.T) {
	c := New(4, 20*time.Millisecond)
	c.Set("cat", "k", []byte("v"))
	if _, ok := c.Get("cat", "k"); !ok {
		t.Fatalf("TTL 内应命中")
	}
	time.Sleep(50 * time.Millisecond)
	if _, ok := c.Get("cat", "k"); ok {
		t.Fatalf("TTL 过期后不应命中")
	}
}

func TestDefaultCacheWrappers(t *testing.T) {
	Set("wrap", "k1", []byte("v1"))
	if got, ok := Get("wrap", "k1"); !ok || string(got) != "v1" {
		t.Fatalf("Default Get 不正确: %q %v", got, ok)
	}
	if Len() < 1 {
		t.Fatalf("Default Len 应 >=1")
	}
	if !Del("wrap", "k1") {
		t.Fatalf("Default Del 应成功")
	}
	if _, ok := Get("wrap", "k1"); ok {
		t.Fatalf("删除后不应命中")
	}
}
