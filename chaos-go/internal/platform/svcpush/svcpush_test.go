package svcpush

import "testing"

func TestPushBundleNoShareddataService(t *testing.T) {
	// 未启动 shareddata Service 时应静默跳过，不报错也不 panic
	if err := PushBundleForLocalNode(); err != nil {
		t.Fatalf("无 shareddata Service 时 PushBundleForLocalNode 应返回 nil: %v", err)
	}
	PushAll()
}
