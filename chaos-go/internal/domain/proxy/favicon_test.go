package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/web"
)

func TestNormalizeHost(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"example.com", "example.com"},
		{"  example.com  ", "example.com"},
		{"https://Example.COM:8443/path?q=1", "example.com:8443"},
		{"http://sub.example.com/icon.ico", "sub.example.com"},
		{"", ""},
		{"   ", ""},
		{"://bad", ""},
	}
	for _, tc := range cases {
		if got := normalizeHost(tc.in); got != tc.want {
			t.Fatalf("normalizeHost(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSniffAndDetectType(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nrest")
	gif := []byte("GIF89a-rest")
	jpg := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	ico := []byte{0x00, 0x00, 0x01, 0x00, 0x01}
	svg := []byte("  <svg xmlns=\"http://www.w3.org/2000/svg\"></svg>")

	cases := []struct {
		in   []byte
		want string
	}{
		{png, "image/png"},
		{gif, "image/gif"},
		{jpg, "image/jpeg"},
		{ico, "image/x-icon"},
		{svg, "image/svg+xml"},
		{[]byte("plain text body"), ""},
	}
	for _, tc := range cases {
		if got := sniffImageType(tc.in); got != tc.want {
			t.Fatalf("sniffImageType(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	if got := detectType(nil); got != "" {
		t.Fatalf("空内容 detectType 应为空，得到 %q", got)
	}
	if got := sniffImageType([]byte("<?xml version=\"1.0\"?>\n<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>")); got != "image/svg+xml" {
		t.Fatalf("带 XML 声明的 SVG 应识别为 image/svg+xml，得到 %q", got)
	}
	if got := detectType(png); got != "image/png" {
		t.Fatalf("detectType png 不正确: %q", got)
	}
	if got := detectType([]byte{0x01, 0x02, 0x03, 0x04, 0x05}); got != "image/x-icon" {
		t.Fatalf("未知二进制应兜底为 image/x-icon，得到 %q", got)
	}
}

func TestParseIconCandidates(t *testing.T) {
	page := `<html><head>
		<link rel="shortcut icon" href="/favicon.ico">
		<link rel="apple-touch-icon" href="https://cdn.example.com/apple.png">
		<link rel="manifest" href="/site.webmanifest">
		<link rel="stylesheet" href="/style.css">
	</head></html>`
	base, _ := url.Parse("https://example.com/some/page")
	icons, manifest := parseIconCandidates(page, base)
	if len(icons) != 2 || icons[0] != "https://example.com/favicon.ico" || icons[1] != "https://cdn.example.com/apple.png" {
		t.Fatalf("图标候选解析不正确: %+v", icons)
	}
	if manifest != "https://example.com/site.webmanifest" {
		t.Fatalf("manifest 解析不正确: %q", manifest)
	}
}

func TestFaviconEmptyHostContract(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	body := strings.NewReader(`{"action":"favicon","data":{},"meta":{}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/proxy/favicon", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	var out struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v, body=%s", err, rec.Body.String())
	}
	if out.Code != 40001 || out.Message != "host 不能为空" {
		t.Fatalf("空 host 应返回 40001，得到 %+v", out)
	}
}
