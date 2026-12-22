package scheduler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func resetSchedulerState(t *testing.T) {
	t.Helper()
	clear := func() {
		mu.Lock()
		c := cronInstance
		cronInstance = nil
		tasks = nil
		mu.Unlock()
		if c != nil {
			ctx := c.Stop()
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		}
	}
	clear()
	t.Cleanup(clear)
}

func waitSchedulerFor(t *testing.T, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待超时: %s", desc)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestStartBuiltinSkipsIncompleteAndInvalid(t *testing.T) {
	resetSchedulerState(t)

	var calls atomic.Int32
	okRun := func(ctx context.Context) error {
		calls.Add(1)
		return nil
	}
	StartBuiltin([]TaskSpec{
		{Name: "", Cron: "0 0 3 29 2 *", Run: okRun},
		{Name: "no-cron", Cron: "", Run: okRun},
		{Name: "nil-run", Cron: "0 0 3 29 2 *"},
		{Name: "bad-cron", Cron: "not a cron", Run: okRun},
		{Name: "ok-task", Cron: "0 0 3 29 2 *", Run: okRun},
	})

	statuses := BuiltinStatuses()
	if len(statuses) != 1 {
		t.Fatalf("应只保留 1 个有效任务，得到 %d: %+v", len(statuses), statuses)
	}
	if statuses[0].Name != "ok-task" || statuses[0].Cron != "0 0 3 29 2 *" || statuses[0].Running || statuses[0].LastStatus != "" {
		t.Fatalf("初始状态不正确: %+v", statuses[0])
	}

	mu.RLock()
	n := len(tasks)
	var timeout time.Duration
	if n > 0 {
		timeout = tasks[0].spec.Timeout
	}
	mu.RUnlock()
	if n != 1 {
		t.Fatalf("tasks 数量不正确: %d", n)
	}
	if timeout != 30*time.Second {
		t.Fatalf("未配置 Timeout 应默认 30s，得到 %v", timeout)
	}

	// 重复启动应直接忽略
	StartBuiltin([]TaskSpec{{Name: "second", Cron: "0 0 3 29 2 *", Run: okRun}})
	if got := BuiltinStatuses(); len(got) != 1 || got[0].Name != "ok-task" {
		t.Fatalf("重复 StartBuiltin 不应追加任务: %+v", got)
	}

	waitSchedulerFor(t, "BuiltinStatuses 返回 NextRun", func() bool {
		got := BuiltinStatuses()
		return len(got) == 1 && got[0].NextRun != nil
	})
	if calls.Load() != 0 {
		t.Fatalf("未设置 RunOnStart 的任务不应立即执行")
	}
}

func TestStartBuiltinRunOnStart(t *testing.T) {
	resetSchedulerState(t)

	done := make(chan struct{}, 1)
	var runs atomic.Int32
	StartBuiltin([]TaskSpec{{
		Name:       "boot",
		Cron:       "0 0 3 29 2 *",
		RunOnStart: true,
		Timeout:    2 * time.Second,
		Run: func(ctx context.Context) error {
			runs.Add(1)
			select {
			case done <- struct{}{}:
			default:
			}
			return nil
		},
	}})

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("RunOnStart 任务未在启动后执行")
	}

	waitSchedulerFor(t, "RunOnStart 任务状态更新为成功", func() bool {
		got := BuiltinStatuses()
		return len(got) == 1 && got[0].LastStatus == "ok" && !got[0].Running && got[0].LastRunAt != nil
	})
	st := BuiltinStatuses()[0]
	if st.Name != "boot" || st.LastError != "" || st.LastDurationMs < 0 {
		t.Fatalf("RunOnStart 任务状态不正确: %+v", st)
	}
	if runs.Load() != 1 {
		t.Fatalf("RunOnStart 任务应执行 1 次，得到 %d", runs.Load())
	}
}

func TestBuiltinStatusesWithoutCronInstance(t *testing.T) {
	resetSchedulerState(t)

	manual := &task{spec: TaskSpec{Name: "manual"}, status: TaskStatus{Name: "manual", Cron: "* * * * *"}}
	manual.setRunning(true)
	mu.Lock()
	tasks = []*task{manual}
	mu.Unlock()

	got := BuiltinStatuses()
	if len(got) != 1 || got[0].Name != "manual" || !got[0].Running || got[0].NextRun != nil {
		t.Fatalf("无 cron 实例时状态不正确: %+v", got)
	}
}

func TestTaskRunQueuesWhenSkipIfBusyFalse(t *testing.T) {
	var runs atomic.Int32
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	secondStarted := make(chan struct{})

	tsk := &task{spec: TaskSpec{
		Name: "queue", Timeout: time.Second, SkipIfBusy: false,
		Run: func(ctx context.Context) error {
			switch runs.Add(1) {
			case 1:
				close(firstStarted)
				<-releaseFirst
			case 2:
				close(secondStarted)
			}
			return nil
		},
	}}

	done1 := make(chan struct{})
	go func() { tsk.run(); close(done1) }()
	<-firstStarted

	done2 := make(chan struct{})
	go func() { tsk.run(); close(done2) }()

	select {
	case <-secondStarted:
		t.Fatalf("SkipIfBusy=false 的第二次执行不应在第一次结束前开始")
	case <-time.After(50 * time.Millisecond):
	}

	close(releaseFirst)
	<-done1
	select {
	case <-done2:
	case <-time.After(time.Second):
		t.Fatalf("排队任务未执行")
	}
	if runs.Load() != 2 {
		t.Fatalf("两次执行都应运行，得到 %d", runs.Load())
	}
	if st := tsk.snapshot(); st.LastStatus != "ok" || st.Running {
		t.Fatalf("排队任务结束状态不正确: %+v", st)
	}
}
