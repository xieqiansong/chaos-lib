package systemjob

import (
	"context"
	"testing"
	"time"

	"chaos-go/internal/framework/testutil"
)

func TestPurgeOldRecords(t *testing.T) {
	db := testutil.NewTestDB(t)
	if err := db.Exec("CREATE TABLE api_logs (id INTEGER PRIMARY KEY, created_at DATETIME)").Error; err != nil {
		t.Fatalf("create api_logs: %v", err)
	}
	if err := db.Exec("CREATE TABLE cron_job_runs (id INTEGER PRIMARY KEY, started_at DATETIME)").Error; err != nil {
		t.Fatalf("create cron_job_runs: %v", err)
	}
	old := time.Now().AddDate(0, 0, -30)
	fresh := time.Now().AddDate(0, 0, -1)
	if err := db.Exec("INSERT INTO api_logs (created_at) VALUES (?),(?)", old, fresh).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO cron_job_runs (started_at) VALUES (?),(?)", old, fresh).Error; err != nil {
		t.Fatal(err)
	}

	if err := PurgeOldRecords(context.Background()); err != nil {
		t.Fatalf("PurgeOldRecords: %v", err)
	}

	var apiCount, runCount int64
	db.Table("api_logs").Count(&apiCount)
	db.Table("cron_job_runs").Count(&runCount)
	if apiCount != 1 || runCount != 1 {
		t.Fatalf("应各保留 1 条新记录，得到 api=%d runs=%d", apiCount, runCount)
	}
}
