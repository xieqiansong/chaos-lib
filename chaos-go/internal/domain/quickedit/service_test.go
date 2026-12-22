package quickedit

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"chaos-go/internal/framework/pagination"
	"chaos-go/internal/framework/testutil"
)

func TestQuickEditFileLifecycle(t *testing.T) {
	testutil.NewTestDB(t, &QuickEditFile{}, &QuickEditSnapshot{})

	dir := t.TempDir()
	path := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(path, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	file, snap, err := RegisterFile("", path, "测试文件")
	if err != nil {
		t.Fatalf("RegisterFile: %v", err)
	}
	if file.Name != "note.txt" || file.Remark != "测试文件" || snap.Content != "v1" {
		t.Fatalf("登记结果不正确: file=%+v snap=%+v", file, snap)
	}

	// 重复登记 / 不存在路径
	if _, _, err := RegisterFile("dup", path, ""); !errors.Is(err, ErrFileExists) {
		t.Fatalf("重复登记应返回 ErrFileExists: %v", err)
	}
	if _, _, err := RegisterFile("missing", filepath.Join(dir, "missing.txt"), ""); !errors.Is(err, ErrPathNotFound) {
		t.Fatalf("不存在路径应返回 ErrPathNotFound: %v", err)
	}

	list, err := ListFilesWithSnapshot()
	if err != nil || len(list) != 1 || list[0].ID != file.ID {
		t.Fatalf("ListFilesWithSnapshot: %+v err=%v", list, err)
	}

	view, err := ReadContent(file.ID)
	if err != nil || view.Content != "v1" || view.FilePath != file.FilePath {
		t.Fatalf("ReadContent: %+v err=%v", view, err)
	}

	res, err := SaveContent(file.ID, "v2")
	if err != nil {
		t.Fatalf("SaveContent: %v", err)
	}
	if res.SnapshotID == 0 || res.Warnings != nil {
		t.Fatalf("SaveContent 结果不正确: %+v", res)
	}
	disk, _ := os.ReadFile(path)
	if string(disk) != "v2" {
		t.Fatalf("磁盘内容应为 v2，得到 %q", disk)
	}

	snaps, total, err := ListSnapshotsOf(file.ID, pagination.Query{Page: 1, PageSize: 10})
	if err != nil || total != 2 || len(snaps) != 2 {
		t.Fatalf("ListSnapshotsOf total=%d len=%d err=%v", total, len(snaps), err)
	}

	// 回滚到首个快照
	restored, err := RestoreSnapshot(file.ID, snap.ID)
	if err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	if restored.FromSnapshotID != snap.ID {
		t.Fatalf("回滚结果来源不正确: %+v", restored)
	}
	disk, _ = os.ReadFile(path)
	if string(disk) != "v1" {
		t.Fatalf("回滚后磁盘内容应为 v1，得到 %q", disk)
	}

	// 不存在的快照
	if _, err := GetSnapshot(file.ID, 999999); err == nil {
		t.Fatalf("不存在快照应报错")
	}

	if err := DeleteFileByID(file.ID); err != nil {
		t.Fatalf("DeleteFileByID: %v", err)
	}
	if _, err := ReadContent(file.ID); err == nil {
		t.Fatalf("删除后读取应报错")
	}
}
