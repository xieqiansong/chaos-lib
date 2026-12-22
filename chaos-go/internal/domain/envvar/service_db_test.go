package envvar

import (
	"testing"

	"chaos-go/internal/domain/quickedit"
	"chaos-go/internal/framework/testutil"
)

func TestEnsureVirtualFileAndSnapshotDetail(t *testing.T) {
	db := testutil.NewTestDB(t, &quickedit.QuickEditFile{}, &quickedit.QuickEditSnapshot{})

	// 非法 scope 不应触碰数据库
	if _, err := Load(EnvScope("bogus")); err == nil {
		t.Fatalf("非法 scope 应报错")
	}

	fileID, err := EnsureVirtualFile()
	if err != nil {
		t.Fatalf("EnsureVirtualFile: %v", err)
	}
	fileID2, err := EnsureVirtualFile()
	if err != nil || fileID2 != fileID {
		t.Fatalf("重复 EnsureVirtualFile 应返回同一文件: %d vs %d err=%v", fileID, fileID2, err)
	}

	var file quickedit.QuickEditFile
	if err := db.First(&file, "id = ?", fileID).Error; err != nil {
		t.Fatalf("虚拟文件未落库: %v", err)
	}
	if file.FilePath != quickedit.EnvVirtualFilePath {
		t.Fatalf("虚拟文件路径不正确: %q", file.FilePath)
	}

	latest, err := latestSnapshot(fileID)
	if err != nil || latest == nil || latest.Content == "" {
		t.Fatalf("初始快照应存在: %+v err=%v", latest, err)
	}
	detail, err := GetSnapshotDetail(latest.ID)
	if err != nil {
		t.Fatalf("GetSnapshotDetail: %v", err)
	}
	if detail.ID != latest.ID || detail.Meta == nil || detail.System == nil || detail.User == nil || detail.RawContent == "" {
		t.Fatalf("快照详情不正确: %+v", detail)
	}

	// 不存在的快照
	if _, err := GetSnapshotDetail(999999); err == nil {
		t.Fatalf("不存在的快照应报错")
	}

	// 损坏的 TOML 快照：应返回 ParseError 而不是报错
	bad, err := takeSnapshot(fileID, "not = [toml")
	if err != nil {
		t.Fatalf("takeSnapshot: %v", err)
	}
	badDetail, err := GetSnapshotDetail(bad.ID)
	if err != nil || badDetail.ParseError == "" {
		t.Fatalf("损坏快照应带 ParseError: %+v err=%v", badDetail, err)
	}

	// 只读内容应与快照一致（解析后应能还原）
	content, size, err := ReadVirtualContent()
	if err != nil || size <= 0 || content == "" {
		t.Fatalf("ReadVirtualContent: size=%d err=%v", size, err)
	}
	if _, err := ParseEnvFromTOML(content); err != nil {
		t.Fatalf("ReadVirtualContent 输出应为合法 TOML: %v", err)
	}

	if _, ok := domainScopeToTools("bogus"); ok {
		t.Fatalf("未知 scope 映射应为 false")
	}
	if ts, ok := domainScopeToTools(EnvScopeSystem); !ok || ts == "" {
		t.Fatalf("system scope 映射不正确")
	}
}
