package standarddata

import (
	"context"
	"strconv"
	"testing"

	"chaos-go/internal/framework/testutil"
)

func TestStandardDataHonorsContext(t *testing.T) {
	db := testutil.NewTestDB(t, &StandardData{})
	row := &StandardData{Name: "n", Code: "c"}
	if err := db.Create(row).Error; err != nil {
		t.Fatal(err)
	}
	id := strconv.Itoa(row.ID)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := FindActiveByID(ctx, id); err == nil {
		t.Fatalf("已取消 ctx 的 FindActiveByID 应返回错误")
	}
	if _, err := SetStatus(ctx, id, true); err == nil {
		t.Fatalf("已取消 ctx 的 SetStatus 应返回错误")
	}
	if _, err := ToggleStatus(ctx, row.ID, true); err == nil {
		t.Fatalf("已取消 ctx 的 ToggleStatus 应返回错误")
	}

	got, err := SetStatus(context.Background(), id, true)
	if err != nil || !got.Enabled {
		t.Fatalf("正常 ctx SetStatus 失败: %+v err=%v", got, err)
	}
	if _, err := FindActiveByID(context.Background(), id); err != nil {
		t.Fatalf("正常 ctx FindActiveByID: %v", err)
	}
}
