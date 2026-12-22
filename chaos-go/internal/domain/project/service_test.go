package project

import (
	"os"
	"path/filepath"
	"testing"

	"chaos-go/internal/framework/testutil"
)

func TestResolveProjectPaths(t *testing.T) {
	group := ProjectGroup{AbsolutePath: filepath.Join("C:", "work")}

	abs, rel, err := resolveProjectPaths(group, filepath.Join("C:", "work", "app"), "")
	if err != nil || abs != filepath.Join("C:", "work", "app") || rel != "app" {
		t.Fatalf("absolute 路径解析不正确: abs=%q rel=%q err=%v", abs, rel, err)
	}
	abs, rel, err = resolveProjectPaths(group, "", "sub/app")
	if err != nil || rel != filepath.Join("sub", "app") || abs != filepath.Join(group.AbsolutePath, "sub", "app") {
		t.Fatalf("relative 路径解析不正确: abs=%q rel=%q err=%v", abs, rel, err)
	}
	if _, _, err := resolveProjectPaths(group, "", ""); err == nil {
		t.Fatalf("缺少路径时应报错")
	}
}

func TestProjectServiceWithTempDirs(t *testing.T) {
	db := testutil.NewTestDB(t, &ProjectGroup{}, &Project{})
	root := filepath.Join(t.TempDir(), "group-root")
	projectDir := filepath.Join(root, "app")

	group := &ProjectGroup{Name: "测试组", AbsolutePath: root}
	if err := ValidateGroupForCreate(group); err != nil {
		t.Fatalf("ValidateGroupForCreate: %v", err)
	}
	if err := db.Create(group).Error; err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}

	proj := &Project{GroupID: group.ID, RelativePath: "app"}
	if err := PrepareProjectForCreate(proj); err != nil {
		t.Fatalf("PrepareProjectForCreate: %v", err)
	}
	if proj.AbsolutePath != projectDir || proj.RelativePath != "app" || proj.Name != "app" || proj.CreatedAt.IsZero() || proj.LastAccessedAt == nil {
		t.Fatalf("项目字段不正确: %+v", proj)
	}
	if err := db.Create(proj).Error; err != nil {
		t.Fatal(err)
	}

	items, err := ListProjectItems(&group.ID, "")
	if err != nil || len(items) != 1 || items[0].ID != proj.ID || !items[0].Claimed {
		t.Fatalf("ListProjectItems: %+v err=%v", items, err)
	}

	// 无效项目组 / 目录不存在
	bad := &Project{GroupID: 999999, RelativePath: "app"}
	if err := PrepareProjectForCreate(bad); err == nil {
		t.Fatalf("不存在的项目组应报错")
	}
	missingDir := &Project{GroupID: group.ID, RelativePath: "not-exist"}
	if err := PrepareProjectForCreate(missingDir); err == nil {
		t.Fatalf("不存在的项目目录应报错")
	}

	if err := RecordAccess(proj.ID); err != nil {
		t.Fatalf("RecordAccess: %v", err)
	}
	got, err := FindProjectByID(proj.ID)
	if err != nil || got.LastAccessedAt == nil {
		t.Fatalf("RecordAccess 未更新访问时间: %+v err=%v", got, err)
	}
}
