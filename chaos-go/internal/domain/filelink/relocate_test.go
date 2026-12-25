package filelink

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

func TestNormalizeRelocate(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("目录搬迁仅支持 Windows")
	}
	root := `C:\`
	origin := filepath.Join(root, "work", "BigFolder")
	dest := filepath.Join(`D:\`, "BigFolder")

	gotOrigin, gotDest, err := normalizeRelocate(RelocateRequest{OriginPath: origin, DestinationPath: dest})
	if err != nil || gotOrigin != origin || gotDest != dest {
		t.Fatalf("合法路径校验失败: %q %q err=%v", gotOrigin, gotDest, err)
	}

	cases := []struct {
		name string
		req  RelocateRequest
	}{
		{"空路径", RelocateRequest{}},
		{"相对路径", RelocateRequest{OriginPath: "work/a", DestinationPath: dest}},
		{"相同路径", RelocateRequest{OriginPath: origin, DestinationPath: origin}},
		{"父子路径", RelocateRequest{OriginPath: origin, DestinationPath: filepath.Join(origin, "sub")}},
		{"盘符根目录", RelocateRequest{OriginPath: root, DestinationPath: dest}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := normalizeRelocate(tc.req); err == nil {
				t.Fatalf("%s 应校验失败", tc.name)
			}
		})
	}
}

func TestRelocateHTTPContract(t *testing.T) {
	testutil.NewTestDB(t, &FileLink{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	// 未知搬迁任务：状态与取消都应返回 40400
	if out := flCall(t, r, "/api/v1/file-links/relocate/status", map[string]any{"jobId": "missing"}); out.Code != 40400 || out.Message != "搬迁任务不存在" {
		t.Fatalf("未知任务状态应返回 40400: %+v", out)
	}
	if out := flCall(t, r, "/api/v1/file-links/relocate/cancel", map[string]any{"jobId": "missing"}); out.Code != 40400 || out.Message != "搬迁任务不存在" {
		t.Fatalf("未知任务取消应返回 40400: %+v", out)
	}

	// 非法路径：预检与启动都应返回 400
	bad := map[string]any{"OriginPath": "", "DestinationPath": ""}
	if out := flCall(t, r, "/api/v1/file-links/relocate/precheck", bad); out.Code != 40001 || out.Message != "原路径和目标路径不能为空" {
		t.Fatalf("空路径预检应校验失败: %+v", out)
	}
	if out := flCall(t, r, "/api/v1/file-links/relocate", bad); out.Code != 40001 || out.Message != "原路径和目标路径不能为空" {
		t.Fatalf("空路径启动应校验失败: %+v", out)
	}

	// 真实临时目录：预检应返回文件数与字节数
	origin := t.TempDir()
	if err := os.WriteFile(filepath.Join(origin, "sample.bin"), make([]byte, 128), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "target")
	out := flCall(t, r, "/api/v1/file-links/relocate/precheck", map[string]any{
		"OriginPath": origin, "DestinationPath": dest,
	})
	if out.Code != 0 {
		t.Fatalf("预检失败: %+v", out)
	}
	var pc RelocatePrecheck
	if err := json.Unmarshal(out.Data, &pc); err != nil {
		t.Fatal(err)
	}
	if pc.FileCount != 1 || pc.SourceBytes != 128 {
		t.Fatalf("预检统计不正确: %+v", pc)
	}
	if !strings.Contains(string(out.Data), `"ReparsePoints":[]`) {
		t.Fatalf("预检 ReparsePoints 不应为 null: %s", out.Data)
	}
}

func TestRelocateJobArraysNotNull(t *testing.T) {
	j := cloneJob(&RelocateJob{JobID: "j1", Status: jobRunning})
	data, err := json.Marshal(j)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"Occupied":[]`) {
		t.Fatalf("任务 Occupied 不应为 null: %s", data)
	}
}
