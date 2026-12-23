package dict

import (
	"context"
	"testing"

	"chaos-go/internal/framework/testutil"
)

func TestDictHonorsContext(t *testing.T) {
	db := testutil.NewTestDB(t, &DictType{}, &DictData{})
	tp := &DictType{Name: "颜色", Code: "color"}
	if err := db.Create(tp).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&DictData{TypeCode: "color", Label: "红", Value: "red", Sort: 1, Status: true}).Error; err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := FindDictTypeByID(ctx, tp.ID); err == nil {
		t.Fatalf("已取消 ctx 的 FindDictTypeByID 应返回错误")
	}
	if _, err := BuildTree(ctx, "color"); err == nil {
		t.Fatalf("已取消 ctx 的 BuildTree 应返回错误")
	}
	if _, err := ListOptions(ctx, "color"); err == nil {
		t.Fatalf("已取消 ctx 的 ListOptions 应返回错误")
	}
	if _, err := SetDictTypeStatus(ctx, tp.ID, false); err == nil {
		t.Fatalf("已取消 ctx 的 SetDictTypeStatus 应返回错误")
	}

	ok := context.Background()
	nodes, err := BuildTree(ok, "color")
	if err != nil || len(nodes) != 1 || nodes[0].Value != "red" {
		t.Fatalf("正常 ctx BuildTree 不正确: %+v err=%v", nodes, err)
	}
	opts, err := ListOptions(ok, "color")
	if err != nil || len(opts) != 1 || opts[0].Label != "红" {
		t.Fatalf("正常 ctx ListOptions 不正确: %+v err=%v", opts, err)
	}
	if _, err := FindDictTypeByID(ok, tp.ID); err != nil {
		t.Fatalf("正常 ctx FindDictTypeByID: %v", err)
	}
}
