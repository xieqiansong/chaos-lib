package scheduler

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestTaskRunSuccessAndPanic(t *testing.T) {
	okTask := &task{spec: TaskSpec{Name: "ok", Timeout: time.Second, Run: func(ctx context.Context) error { return nil }}}
	okTask.run()
	st := okTask.snapshot()
	if st.LastStatus != "ok" || st.LastError != "" || st.Running || st.LastRunAt == nil || st.LastDurationMs < 0 {
		t.Fatalf("成功任务状态不正确: %+v", st)
	}

	badTask := &task{spec: TaskSpec{Name: "fail", Timeout: time.Second, Run: func(ctx context.Context) error { return errors.New("boom") }}}
	badTask.run()
	if st := badTask.snapshot(); st.LastStatus != "failed" || st.LastError != "boom" {
		t.Fatalf("失败任务状态不正确: %+v", st)
	}

	panicTask := &task{spec: TaskSpec{Name: "panic", Timeout: time.Second, Run: func(ctx context.Context) error { panic("kaboom") }}}
	panicTask.run()
	if st := panicTask.snapshot(); st.LastStatus != "failed" || !strings.Contains(st.LastError, "panic: kaboom") {
		t.Fatalf("panic 任务应被 recover 并记录失败: %+v", st)
	}
}

func TestTaskRunTimeout(t *testing.T) {
	task := &task{spec: TaskSpec{Name: "slow", Timeout: 10 * time.Millisecond, Run: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}}
	task.run()
	st := task.snapshot()
	if st.LastStatus != "failed" || !strings.Contains(st.LastError, "执行超时") {
		t.Fatalf("超时任务状态不正确: %+v", st)
	}
}

func TestTaskSkipIfBusy(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	slow := &task{spec: TaskSpec{
		Name: "busy", Timeout: time.Second, SkipIfBusy: true,
		Run: func(ctx context.Context) error {
			close(started)
			<-release
			return nil
		},
	}}
	done := make(chan struct{})
	go func() { slow.run(); close(done) }()
	<-started

	// 第二次调用因 SkipIfBusy 直接返回，不会阻塞
	finished := make(chan struct{})
	go func() { slow.run(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(200 * time.Millisecond):
		t.Fatalf("SkipIfBusy 任务应快速跳过")
	}
	close(release)
	<-done
}

func TestBuiltinStatusesEmptyBeforeStart(t *testing.T) {
	mu.RLock()
	list := tasks
	mu.RUnlock()
	if list == nil {
		if got := BuiltinStatuses(); len(got) != 0 {
			t.Fatalf("未启动时应返回空状态: %+v", got)
		}
	}
}

func (t *task) snapshot() TaskStatus {
	t.statusMu.Lock()
	defer t.statusMu.Unlock()
	return t.status
}
