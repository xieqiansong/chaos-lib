package cronjob

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/testutil"
)

func TestExecuteJobPreventsConcurrentRun(t *testing.T) {
	testutil.NewTestDB(t, &CronJob{}, &CronJobRun{})

	started := make(chan struct{})
	release := make(chan struct{})
	var startedOnce sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedOnce.Do(func() { close(started) })
		<-release
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg, err := json.Marshal(HTTPAction{Method: http.MethodGet, URL: srv.URL})
	if err != nil {
		t.Fatalf("marshal action: %v", err)
	}
	job := &CronJob{
		BaseModel:    crud.BaseModel{ID: 1},
		Name:         "same-job",
		ActionType:   ActionTypeHTTP,
		ActionConfig: string(cfg),
		Enabled:      true,
		TimeoutSec:   5,
	}

	errCh := make(chan error, 1)
	go func() {
		_, err := ExecuteJob(job)
		errCh <- err
	}()
	<-started

	if _, err := ExecuteJob(job); !errors.Is(err, ErrJobRunning) {
		t.Fatalf("同一任务并发执行应返回 ErrJobRunning，得到 %v", err)
	}

	close(release)
	if err := <-errCh; err != nil {
		t.Fatalf("首次执行失败: %v", err)
	}

	// 执行结束后允许再次运行
	if _, err := ExecuteJob(job); err != nil {
		t.Fatalf("任务结束后应可再次执行，得到 %v", err)
	}
}
