package shareddata

import (
	"context"
	"testing"

	"chaos-go/internal/framework/testutil"
)

type failingProvider struct {
	*fakeProvider
	attempts int
}

func (f *failingProvider) Send(ctx context.Context, msg *SharedMessage) error {
	f.attempts++
	return ErrNotReady
}

func TestDispatchSkipsDisabledAndSendErrors(t *testing.T) {
	testutil.NewTestDB(t, &SharedMessage{})
	svc := NewService(NewRepository())

	good := newFakeProvider("good", "node-x")
	disabled := newFakeProvider("off", "node-x")
	disabled.enabled = false
	bad := &failingProvider{fakeProvider: newFakeProvider("bad", "node-x")}

	svc.Register(good)
	svc.Register(disabled)
	svc.Register(bad)

	rec, err := svc.Broadcast(context.Background(), "topic/edge", "payload")
	if err != nil {
		t.Fatalf("Broadcast: %v", err)
	}
	if rec.Provider != "good" {
		t.Fatalf("首个成功 provider 应回填到 rec.Provider，得到 %q", rec.Provider)
	}
	_, _, sent := good.snapshot()
	if len(sent) != 1 || sent[0].Topic != "topic/edge" {
		t.Fatalf("good provider 应收到消息: %+v", sent)
	}
	if bad.attempts != 1 {
		t.Fatalf("Send 失败的 provider 也应尝试一次，实际 %d", bad.attempts)
	}
	_, _, offSent := disabled.snapshot()
	if len(offSent) != 0 {
		t.Fatalf("disabled provider 不应发送")
	}
}
