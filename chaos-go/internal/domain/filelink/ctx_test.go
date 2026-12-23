package filelink

import (
	"context"
	"testing"

	"chaos-go/internal/framework/testutil"
)

func TestFileLinkHonorsContext(t *testing.T) {
	db := testutil.NewTestDB(t, &FileLink{})
	link := &FileLink{SourcePath: "src", TargetPath: "dst", Status: false}
	if err := db.Create(link).Error; err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := findByID(ctx, link.ID); err == nil {
		t.Fatalf("已取消 ctx 的 findByID 应返回错误")
	}
	if _, err := GetLinkStatus(ctx, link.ID); err == nil {
		t.Fatalf("已取消 ctx 的 GetLinkStatus 应返回错误")
	}
	if _, err := ToggleStatus(ctx, link.ID, true); err == nil {
		t.Fatalf("已取消 ctx 的 ToggleStatus 应返回错误")
	}

	status, err := GetLinkStatus(context.Background(), link.ID)
	if err != nil || status != "none" {
		t.Fatalf("正常 ctx GetLinkStatus 不正确: %q err=%v", status, err)
	}
}
