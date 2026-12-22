package sdk

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"chaos-go/internal/framework/testutil"
)

func rawSources(t *testing.T, items []SdkSourceItem) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestValidateSources(t *testing.T) {
	if err := ValidateSources(rawSources(t, []SdkSourceItem{{Kind: "repo", Root: "/opt/sdk"}})); err != nil {
		t.Fatalf("repo 应合法: %v", err)
	}
	if err := ValidateSources(rawSources(t, []SdkSourceItem{{Kind: "single", Root: "/opt/sdk/v1"}})); err != nil {
		t.Fatalf("single 应合法: %v", err)
	}
	if err := ValidateSources(rawSources(t, []SdkSourceItem{{Kind: "bad", Root: "/x"}})); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("非法 kind 应返回 ErrInvalidInput: %v", err)
	}
	if err := ValidateSources(rawSources(t, []SdkSourceItem{{Kind: "repo", Root: ""}})); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("空 root 应返回 ErrInvalidInput: %v", err)
	}
}

func TestGetSdkInfoRepoAndSingle(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"v1", "v2", linkName, versionFile} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	src := SdkSource{
		Sources: rawSources(t, []SdkSourceItem{
			{Kind: "repo", Root: root},
			{Kind: "single", Root: `/opt/other/v9`},
		}),
		Current: filepath.Join(root, "v2"),
	}
	info := getSdkInfo(src)
	if info.CurrentVersion != "v2" {
		t.Fatalf("CurrentVersion 不正确: %+v", info)
	}
	foundV1, foundV2, foundV9 := false, false, false
	for _, v := range info.VersionList {
		switch v {
		case "v1":
			foundV1 = true
		case "v2":
			foundV2 = true
		case "v9":
			foundV9 = true
		case linkName, versionFile:
			t.Fatalf("内部保留目录不应进入版本列表: %v", info.VersionList)
		}
	}
	if !foundV1 || !foundV2 || !foundV9 {
		t.Fatalf("版本列表缺少条目: %v", info.VersionList)
	}
}

func TestSdkSourceCRUD(t *testing.T) {
	testutil.NewTestDB(t, &SdkSource{})

	// 缺 Name
	if err := CreateSource(&SdkSource{}); !errors.Is(err, ErrNameRequired) {
		t.Fatalf("缺 Name 应返回 ErrNameRequired: %v", err)
	}
	src := &SdkSource{
		Name:    "demo",
		Sources: rawSources(t, []SdkSourceItem{{Kind: "single", Root: "/opt/sdk/v1"}}),
		Current: "/opt/sdk/v1",
		Enabled: true,
	}
	if err := CreateSource(src); err != nil {
		t.Fatalf("CreateSource: %v", err)
	}
	if err := CreateSource(&SdkSource{Name: "demo", Sources: src.Sources}); !errors.Is(err, ErrSourceExists) {
		t.Fatalf("重复创建应返回 ErrSourceExists: %v", err)
	}

	versions, err := SdkVersions()
	if err != nil || versions["demo"].CurrentVersion != "v1" {
		t.Fatalf("SdkVersions 不正确: %+v err=%v", versions, err)
	}

	note := "updated"
	enabled := false
	updated, err := UpdateSource("demo", SourcePatch{Note: &note, Enabled: &enabled})
	if err != nil || updated.Note != "updated" || updated.Enabled {
		t.Fatalf("UpdateSource: %+v err=%v", updated, err)
	}
	versions, _ = SdkVersions()
	if _, ok := versions["demo"]; ok {
		t.Fatalf("禁用后的 Source 不应出现在 SdkVersions")
	}

	if err := DeleteSource("demo"); err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}
	if _, err := FindSdkSource("demo"); !errors.Is(err, ErrSdkNotFound) {
		t.Fatalf("删除后应返回 ErrSdkNotFound: %v", err)
	}
	if err := DeleteSource("demo"); !errors.Is(err, ErrSdkNotFound) {
		t.Fatalf("重复删除应返回 ErrSdkNotFound: %v", err)
	}
}
