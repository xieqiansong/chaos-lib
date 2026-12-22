package apilog

import (
	"testing"

	"chaos-go/internal/framework/testutil"
)

func TestInsertLogsBatch(t *testing.T) {
	testutil.NewTestDB(t, &ApiLog{})

	rows := []*ApiLog{
		{Path: "/api/v1/a", Method: "POST", StatusCode: 200, LatencyMs: 12},
		{Path: "/api/v1/b", Method: "GET", StatusCode: 404, LatencyMs: 3},
	}
	if err := insertLogs(rows); err != nil {
		t.Fatalf("insertLogs: %v", err)
	}
	if rows[0].ID == 0 || rows[1].ID == 0 {
		t.Fatalf("写入后应回填主键: %+v %+v", rows[0], rows[1])
	}
}
