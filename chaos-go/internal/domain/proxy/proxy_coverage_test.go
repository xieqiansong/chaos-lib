package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"chaos-go/internal/framework/datacache"
	"chaos-go/internal/framework/pagination"
	"chaos-go/internal/framework/testutil"
)

type pxRoundTripFunc func(*http.Request) (*http.Response, error)

func (f pxRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func pxClient(fn pxRoundTripFunc) *http.Client {
	return &http.Client{Transport: fn}
}

func pxResponse(status int, body []byte) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(bytes.NewReader(body)),
		Header:     make(http.Header),
	}
}

func swapFaviconClients(t *testing.T, direct, proxyCl *http.Client) {
	t.Helper()
	oldDirect, oldProxy := faviconDirectClient, faviconProxyClient
	faviconDirectClient, faviconProxyClient = direct, proxyCl
	t.Cleanup(func() {
		faviconDirectClient, faviconProxyClient = oldDirect, oldProxy
	})
}

func TestFaviconFetchPureHelpers(t *testing.T) {
	if usesProxy("://bad") {
		t.Fatalf("非法 URL 的 usesProxy 应为 false")
	}
	hostCases := []struct{ in, want string }{
		{"example.com:8080", "example.com"},
		{"example.com", "example.com"},
		{"127.0.0.1:80", "127.0.0.1"},
		{"[::1]:443", "::1"},
		{"::1", "::1"},
	}
	for _, tc := range hostCases {
		if got := hostnameOnly(tc.in); got != tc.want {
			t.Fatalf("hostnameOnly(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	tasks := buildStaticTasks("example.com", "example.com:8443")
	useProxy := usesProxy("https://example.com/favicon.ico")
	wantLen := 10
	if useProxy {
		wantLen = 20
	}
	if len(tasks) != wantLen {
		t.Fatalf("buildStaticTasks len = %d, want %d (useProxy=%v)", len(tasks), wantLen, useProxy)
	}
	if tasks[0].url != "https://icons.duckduckgo.com/ip3/example.com.ico" || tasks[0].client != faviconDirectClient {
		t.Fatalf("首个静态候选不正确: %+v", tasks[0])
	}
	foundDirect := false
	foundProxy := false
	for _, task := range tasks {
		if task.url == "https://example.com:8443/favicon.ico" {
			if task.client == faviconDirectClient {
				foundDirect = true
			}
			if task.client == faviconProxyClient {
				foundProxy = true
			}
		}
	}
	if !foundDirect || foundProxy != useProxy {
		t.Fatalf("favicon.ico 候选客户端分配不正确: direct=%v proxy=%v useProxy=%v", foundDirect, foundProxy, useProxy)
	}

	page := `<html><head>
		<link REL="Icon" HREF="a.png">
		<link rel="shortcut icon" href="//cdn.example.com/b.ico">
		<link rel="mask-icon" href="https://cdn.example.com/mask.svg">
		<link rel="apple-touch-icon-precomposed" href="../up.png">
		<link rel="fluid-icon" href="/fluid.png">
		<link rel="stylesheet" href="/style.css">
		<link rel="icon">
		<link rel="icon" href="http://[::1">
		<link rel="manifest" href="https://cdn.example.com/app.webmanifest">
	</head></html>`
	base, _ := url.Parse("https://example.com/dir/page")
	icons, manifest := parseIconCandidates(page, base)
	wantIcons := []string{
		"https://example.com/dir/a.png",
		"https://cdn.example.com/b.ico",
		"https://cdn.example.com/mask.svg",
		"https://example.com/up.png",
		"https://example.com/fluid.png",
	}
	if len(icons) != len(wantIcons) {
		t.Fatalf("图标候选数量不正确: %+v", icons)
	}
	for i := range wantIcons {
		if icons[i] != wantIcons[i] {
			t.Fatalf("图标候选[%d] = %q, want %q", i, icons[i], wantIcons[i])
		}
	}
	if manifest != "https://cdn.example.com/app.webmanifest" {
		t.Fatalf("manifest 解析不正确: %q", manifest)
	}

	relTrue := []string{"icon", "shortcut icon", "apple-touch-icon", "apple-touch-icon-precomposed", "mask-icon", "fluid-icon"}
	for _, rel := range relTrue {
		if !iconRel(rel) {
			t.Fatalf("iconRel(%q) 应为 true", rel)
		}
	}
	if iconRel("stylesheet") || iconRel("") {
		t.Fatalf("非图标 rel 应为 false")
	}
}

func TestFaviconRaceFetchAndFetchBytes(t *testing.T) {
	ctx := context.Background()
	png := []byte("\x89PNG\r\n\x1a\nrest")

	if _, _, err := raceFetch(ctx, nil); err == nil || !strings.Contains(err.Error(), "无候选源") {
		t.Fatalf("空候选应返回无候选源错误，得到 %v", err)
	}

	goodClient := pxClient(func(r *http.Request) (*http.Response, error) {
		return pxResponse(http.StatusOK, png), nil
	})
	body, ct, err := raceFetch(ctx, []fetchTask{{url: "https://example.com/a.ico", client: goodClient}})
	if err != nil || !bytes.Equal(body, png) || ct != "image/png" {
		t.Fatalf("raceFetch 成功路径不正确: ct=%q len=%d err=%v", ct, len(body), err)
	}

	textClient := pxClient(func(r *http.Request) (*http.Response, error) {
		return pxResponse(http.StatusOK, []byte("plain text body")), nil
	})
	if _, _, err := raceFetch(ctx, []fetchTask{{url: "https://example.com/a.ico", client: textClient}}); err == nil ||
		!strings.Contains(err.Error(), "所有回源均失败") {
		t.Fatalf("非图片响应应视为失败，得到 %v", err)
	}

	errClient := pxClient(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("net down")
	})
	if _, _, err := raceFetch(ctx, []fetchTask{{url: "https://example.com/a.ico", client: errClient}}); err == nil ||
		!strings.Contains(err.Error(), "net down") {
		t.Fatalf("传输错误应返回最后错误，得到 %v", err)
	}
	body, _, err = raceFetch(ctx, []fetchTask{
		{url: "https://example.com/a.ico", client: errClient},
		{url: "https://example.com/b.ico", client: goodClient},
	})
	if err != nil || !bytes.Equal(body, png) {
		t.Fatalf("多源竞速应取成功结果: err=%v bodyLen=%d", err, len(body))
	}

	// fetchBytes 分支
	okResp := pxResponse(http.StatusOK, []byte("hello"))
	okResp.Request = &http.Request{URL: &url.URL{Scheme: "https", Host: "example.com"}}
	if b, err := fetchBytes(ctx, pxClient(func(r *http.Request) (*http.Response, error) {
		return okResp, nil
	}), "https://example.com/a.ico"); err != nil || string(b) != "hello" {
		t.Fatalf("fetchBytes 成功路径不正确: body=%q err=%v", b, err)
	}
	if _, err := fetchBytes(ctx, pxClient(func(r *http.Request) (*http.Response, error) {
		return pxResponse(http.StatusNotFound, nil), nil
	}), "https://example.com/a.ico"); err == nil || !strings.Contains(err.Error(), "状态码 404") {
		t.Fatalf("非 200 应返回状态码错误，得到 %v", err)
	}
	if _, err := fetchBytes(ctx, pxClient(func(r *http.Request) (*http.Response, error) {
		return pxResponse(http.StatusOK, bytes.Repeat([]byte{1}, maxFaviconSize+1)), nil
	}), "https://example.com/a.ico"); err == nil || !strings.Contains(err.Error(), "超过大小上限") {
		t.Fatalf("超大内容应返回大小错误，得到 %v", err)
	}
	if _, err := fetchBytes(ctx, errClient, "https://example.com/a.ico"); err == nil || !strings.Contains(err.Error(), "net down") {
		t.Fatalf("fetchBytes 传输错误应返回，得到 %v", err)
	}
	if _, err := fetchBytes(ctx, goodClient, "://bad"); err == nil {
		t.Fatalf("非法 URL 应返回错误")
	}
}

func TestFaviconDiscoveryManifestAndFetch(t *testing.T) {
	const hostPort = "127.0.0.1:4321"
	png := []byte("\x89PNG\r\n\x1a\nrest")
	manifestJSON := `{"icons":[{"src":"/m-icon.png"},{"src":""},{"src":"https://127.0.0.1:4321/abs.png"}]}`
	htmlPage := `<html><head>
		<link rel="icon" href="/site-icon.png">
		<link rel="manifest" href="/manifest.webmanifest">
	</head></html>`

	discoverClient := pxClient(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/":
			if r.URL.Host == hostPort {
				return pxResponse(http.StatusOK, []byte(htmlPage)), nil
			}
		case "/manifest.webmanifest":
			return pxResponse(http.StatusOK, []byte(manifestJSON)), nil
		}
		return pxResponse(http.StatusNotFound, nil), nil
	})
	swapFaviconClients(t, discoverClient, discoverClient)

	tasks := discoverFaviconTasks(context.Background(), hostPort)
	useProxy := usesProxy("https://" + hostPort + "/site-icon.png")
	wantLen := 3
	if useProxy {
		wantLen = 6
	}
	if len(tasks) != wantLen {
		t.Fatalf("discoverFaviconTasks len = %d, want %d: %+v", len(tasks), wantLen, tasks)
	}
	wantURLs := map[string]bool{
		"https://" + hostPort + "/site-icon.png": false,
		"https://" + hostPort + "/m-icon.png":    false,
		"https://" + hostPort + "/abs.png":       false,
	}
	for _, task := range tasks {
		if _, ok := wantURLs[task.url]; ok {
			wantURLs[task.url] = true
		}
	}
	for u, seen := range wantURLs {
		if !seen {
			t.Fatalf("发现候选缺少 %q: %+v", u, tasks)
		}
	}

	// 候选超过 12 条时截断
	manyLinks := "<html><head>"
	for i := 0; i < 15; i++ {
		manyLinks += `<link rel="icon" href="/i` + string(rune('a'+i)) + `.png">`
	}
	manyLinks += "</head></html>"
	manyClient := pxClient(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/" {
			return pxResponse(http.StatusOK, []byte(manyLinks)), nil
		}
		return pxResponse(http.StatusNotFound, nil), nil
	})
	swapFaviconClients(t, manyClient, manyClient)
	// 先清掉 127.0.0.1 的 safeHost 缓存以外的缓存键不影响结果；候选均同一 host。
	if got := discoverFaviconTasks(context.Background(), hostPort); len(got) != 12 {
		t.Fatalf("候选过多应截断为 12，得到 %d", len(got))
	}

	// 站点根与 manifest 均失败
	failClient := pxClient(func(r *http.Request) (*http.Response, error) {
		return pxResponse(http.StatusNotFound, nil), nil
	})
	swapFaviconClients(t, failClient, failClient)
	if got := discoverFaviconTasks(context.Background(), hostPort); len(got) != 0 {
		t.Fatalf("站点不可达应返回空候选: %+v", got)
	}
	if got := fetchManifestIcons(context.Background(), "://bad"); len(got) != 0 {
		t.Fatalf("非法 manifest URL 应返回 nil")
	}
	if got := fetchManifestIcons(context.Background(), "https://"+hostPort+"/m.json"); len(got) != 0 {
		t.Fatalf("404 manifest 应返回 nil")
	}
	badJSONClient := pxClient(func(r *http.Request) (*http.Response, error) {
		return pxResponse(http.StatusOK, []byte("not-json")), nil
	})
	swapFaviconClients(t, badJSONClient, badJSONClient)
	if got := fetchManifestIcons(context.Background(), "https://"+hostPort+"/m.json"); len(got) != 0 {
		t.Fatalf("非法 JSON manifest 应返回 nil")
	}
	badSrcClient := pxClient(func(r *http.Request) (*http.Response, error) {
		return pxResponse(http.StatusOK, []byte(`{"icons":[{"src":"http://[::1"}]}`)), nil
	})
	swapFaviconClients(t, badSrcClient, badSrcClient)
	if got := fetchManifestIcons(context.Background(), "https://"+hostPort+"/m.json"); len(got) != 0 {
		t.Fatalf("非法图标 src 应被跳过: %+v", got)
	}

	// fetchFavicon：静态候选成功
	staticClient := pxClient(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/favicon.ico") || strings.HasSuffix(r.URL.Path, ".png") || strings.Contains(r.URL.Host, "duckduckgo") {
			return pxResponse(http.StatusOK, png), nil
		}
		return pxResponse(http.StatusOK, png), nil
	})
	swapFaviconClients(t, staticClient, staticClient)
	body, ct, err := fetchFavicon(context.Background(), hostPort)
	if err != nil || !bytes.Equal(body, png) || ct != "image/png" {
		t.Fatalf("fetchFavicon 静态成功路径不正确: ct=%q err=%v", ct, err)
	}

	// fetchFavicon：静态失败，通过站点发现成功
	discoverOnlyClient := pxClient(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/":
			return pxResponse(http.StatusOK, []byte(`<html><head><link rel="icon" href="/site-icon.png"></head></html>`)), nil
		case "/site-icon.png":
			return pxResponse(http.StatusOK, png), nil
		}
		return pxResponse(http.StatusNotFound, nil), nil
	})
	swapFaviconClients(t, discoverOnlyClient, discoverOnlyClient)
	body, ct, err = fetchFavicon(context.Background(), hostPort)
	if err != nil || !bytes.Equal(body, png) || ct != "image/png" {
		t.Fatalf("fetchFavicon 站点发现路径不正确: ct=%q err=%v", ct, err)
	}

	// fetchFavicon：全部失败
	swapFaviconClients(t, failClient, failClient)
	if _, _, err := fetchFavicon(context.Background(), hostPort); err == nil || !strings.Contains(err.Error(), "所有回源均失败") {
		t.Fatalf("fetchFavicon 全失败应返回错误，得到 %v", err)
	}
}

func TestFaviconRedirectSafeHostAndGetFaviconCache(t *testing.T) {
	// redirectPolicy
	req := &http.Request{URL: &url.URL{Scheme: "https", Host: "127.0.0.1:8080"}}
	via := make([]*http.Request, 5)
	if err := redirectPolicy(req, via); err == nil || !strings.Contains(err.Error(), "重定向次数超过上限") {
		t.Fatalf("超过重定向次数应报错，得到 %v", err)
	}
	if err := redirectPolicy(&http.Request{URL: &url.URL{}}, nil); err == nil || !strings.Contains(err.Error(), "SSRF") {
		t.Fatalf("空 host 重定向应被 SSRF 校验拒绝，得到 %v", err)
	}
	if err := redirectPolicy(req, nil); err != nil {
		t.Fatalf("安全 host 重定向应通过: %v", err)
	}

	t.Cleanup(func() {
		safeHostCache.Del(faviconCategory, "127.0.0.1")
	})
	if safeHost("") {
		t.Fatalf("空 host 应判定为不安全")
	}
	if !safeHost("127.0.0.1:8443") || !safeHost("127.0.0.1") {
		t.Fatalf("回环地址应判定为安全")
	}

	// GetFavicon 缓存路径
	testutil.NewTestDB(t, &datacache.DataCache{})
	h := newProxyRouter()
	png := []byte("\x89PNG\r\n\x1a\nrest")
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	t.Cleanup(func() {
		faviconMemCache.Del(faviconCategory, "memhit.example")
		faviconMemCache.Del(faviconCategory, "memnil.example")
		faviconMemCache.Del(faviconCategory, "dbhit.example")
		faviconMemCache.Del(faviconCategory, "127.0.0.1:1")
	})

	// 内存缓存命中
	faviconMemCache.Set(faviconCategory, "memhit.example", png)
	rec := get("/api/v1/proxy/favicon/memhit.example")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), png) {
		t.Fatalf("内存缓存命中响应不正确: code=%d ct=%q bodyLen=%d", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
	faviconMemCache.Set(faviconCategory, "memnil.example", nil)
	if rec := get("/api/v1/proxy/favicon/memnil.example"); rec.Code != http.StatusNotFound {
		t.Fatalf("内存缓存空值应返回 404，得到 %d", rec.Code)
	}

	// 空/非法 host
	if rec := get("/api/v1/proxy/favicon/%20%20"); rec.Code != http.StatusBadRequest {
		t.Fatalf("空 host 应返回 400，得到 %d", rec.Code)
	}

	// DB 缓存有效
	host := "dbhit.example"
	future := time.Now().Add(time.Hour)
	if err := datacache.Set(faviconCategory, host, png, "image/png", "none", &future); err != nil {
		t.Fatalf("写入 datacache: %v", err)
	}
	rec = get("/api/v1/proxy/favicon/" + host)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), png) {
		t.Fatalf("DB 缓存命中响应不正确: code=%d ct=%q bodyLen=%d", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
	if cached, ok := faviconMemCache.Get(faviconCategory, host); !ok || !bytes.Equal(cached, png) {
		t.Fatalf("DB 缓存命中后应回填内存缓存")
	}

	// DB 缓存过期：走回源，回源客户端为内存假实现快速失败
	expired := time.Now().Add(-time.Hour)
	if err := datacache.Set(faviconCategory, "127.0.0.1:1", png, "image/png", "none", &expired); err != nil {
		t.Fatalf("写入过期 datacache: %v", err)
	}
	failClient := pxClient(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("offline")
	})
	swapFaviconClients(t, failClient, failClient)
	if rec := get("/api/v1/proxy/favicon/127.0.0.1:1"); rec.Code != http.StatusNotFound {
		t.Fatalf("DB 缓存过期且回源失败应返回 404，得到 %d", rec.Code)
	}
	if cached, ok := faviconMemCache.Get(faviconCategory, "127.0.0.1:1"); !ok || len(cached) != 0 {
		t.Fatalf("回源失败应缓存空值: ok=%v len=%d", ok, len(cached))
	}
}

func TestProxyDeviceBookmarkRepoAndHTTPBounds(t *testing.T) {
	db := testutil.NewTestDB(t, &Bookmark{}, &BrowserHistory{}, &BrowserHistoryVisit{}, &datacache.DataCache{})

	// resolveDevice / saveLastDevice
	if d := resolveDevice("  devX "); d != "devX" {
		t.Fatalf("显式 device 应 trim 后返回，得到 %q", d)
	}
	if d := resolveDevice(""); d != "" {
		t.Fatalf("无 lastDevice 时应返回空，得到 %q", d)
	}
	saveLastDevice("devA")
	saveLastDevice("devA") // 相同值提前返回分支
	if d := resolveDevice(""); d != "devA" {
		t.Fatalf("resolveDevice 应回退 lastDevice，得到 %q", d)
	}
	saveLastDevice("devB")
	if d := resolveDevice(""); d != "devB" {
		t.Fatalf("lastDevice 应更新为 devB，得到 %q", d)
	}

	oldMs := time.Date(2020, 1, 15, 12, 0, 0, 0, time.Local).UnixMilli()
	freshMs := time.Now().Add(-time.Hour).UnixMilli()
	cutoff := time.Now().AddDate(0, 0, -90).UnixMilli()

	// 书签数据
	bookmarks := []Bookmark{
		{ID: "devA:1", Device: "devA", NodeID: "1", ParentID: "0", Title: "Folder", IsFolder: true, SortIndex: 2, DateAdded: oldMs},
		{ID: "devA:2", Device: "devA", NodeID: "2", ParentID: "1", Title: "Old", URL: "https://old.example", SortIndex: 0, DateAdded: oldMs},
		{ID: "devA:3", Device: "devA", NodeID: "3", ParentID: "1", Title: "Fresh", URL: "https://fresh.example", SortIndex: 1, DateAdded: freshMs},
		{ID: "devA:4", Device: "devA", NodeID: "4", ParentID: "1", Title: "Searchable", URL: "https://search.example", SortIndex: 3, DateAdded: oldMs},
		{ID: "devB:2", Device: "devB", NodeID: "2", ParentID: "0", Title: "OtherOld", URL: "https://old.example", SortIndex: 0, DateAdded: oldMs},
	}
	for i := range bookmarks {
		if err := db.Create(&bookmarks[i]).Error; err != nil {
			t.Fatalf("create bookmark: %v", err)
		}
	}
	histories := []BrowserHistory{
		{ID: "h1", Url: "https://old.example", Title: "Old", VisitCount: 5, LastVisitTime: float64(oldMs)},
		{ID: "h2", Url: "https://fresh.example", Title: "Fresh", VisitCount: 1, LastVisitTime: float64(time.Now().Add(-time.Minute).UnixMilli())},
	}
	if err := upsertBrowserHistories(context.Background(), histories); err != nil {
		t.Fatalf("upsertBrowserHistories: %v", err)
	}
	// 冲突更新
	histories[0].Title = "Old Updated"
	if err := upsertBrowserHistories(context.Background(), histories[:1]); err != nil {
		t.Fatalf("upsertBrowserHistories conflict: %v", err)
	}
	var h1 BrowserHistory
	if err := db.First(&h1, "id = ?", "h1").Error; err != nil || h1.Title != "Old Updated" {
		t.Fatalf("历史冲突更新未生效: %+v err=%v", h1, err)
	}
	visits := []BrowserHistoryVisit{{ID: "v1", HistoryID: "h1", VisitTime: 100.5}}
	if err := upsertBrowserVisits(context.Background(), visits); err != nil {
		t.Fatalf("upsertBrowserVisits: %v", err)
	}
	visits[0].VisitTime = 200.5
	if err := upsertBrowserVisits(context.Background(), visits); err != nil {
		t.Fatalf("upsertBrowserVisits conflict: %v", err)
	}
	var v1 BrowserHistoryVisit
	if err := db.First(&v1, "id = ?", "v1").Error; err != nil || v1.VisitTime != 200.5 {
		t.Fatalf("访问明细冲突更新未生效: %+v err=%v", v1, err)
	}

	// 查询函数
	flatA, err := queryBookmarkTree(context.Background(), "devA")
	if err != nil || len(flatA) != 4 || flatA[0].NodeID != "2" {
		t.Fatalf("queryBookmarkTree(context.Background(), devA) 不正确: %+v err=%v", flatA, err)
	}
	flatAll, err := queryBookmarkTree(context.Background(), "")
	if err != nil || len(flatAll) != 5 {
		t.Fatalf("queryBookmarkTree(context.Background(), '') 应返回全部 5 条: len=%d err=%v", len(flatAll), err)
	}
	allA, err := listBookmarksByDevice(context.Background(), "devA")
	if err != nil || len(allA) != 4 {
		t.Fatalf("listBookmarksByDevice(context.Background(), devA) 不正确: len=%d err=%v", len(allA), err)
	}
	rows, err := queryStaleBookmarkRows(context.Background(), "devA", cutoff, "")
	if err != nil || len(rows) != 2 {
		// 2 和 4 都是旧日期；3 新鲜排除；1 无 url 排除
		t.Fatalf("queryStaleBookmarkRows(context.Background(), devA) 应为 2 条: %+v err=%v", rows, err)
	}
	searchRows, err := queryStaleBookmarkRows(context.Background(), "devA", cutoff, "search")
	if err != nil || len(searchRows) != 1 || searchRows[0].ID != "4" {
		t.Fatalf("queryStaleBookmarkRows 搜索不正确: %+v err=%v", searchRows, err)
	}
	if none, err := queryStaleBookmarkRows(context.Background(), "devB", cutoff, "search"); err != nil || len(none) != 0 {
		t.Fatalf("跨设备搜索应隔离: %+v err=%v", none, err)
	}
	q := pagination.Query{Page: 1, PageSize: 10}
	freq, total, err := queryFrequentBookmarks(context.Background(), "", "", q)
	if err != nil || total < 1 || len(freq) == 0 {
		t.Fatalf("queryFrequentBookmarks 无设备/无搜索不正确: total=%d items=%+v err=%v", total, freq, err)
	}
	freqSearch, totalSearch, err := queryFrequentBookmarks(context.Background(), "devA", "OLD", q)
	if err != nil || totalSearch != 1 || len(freqSearch) != 1 || freqSearch[0].URL != "https://old.example" {
		t.Fatalf("queryFrequentBookmarks 大小写不敏感搜索不正确: total=%d items=%+v err=%v", totalSearch, freqSearch, err)
	}
	histList, histTotal, err := queryBrowserHistories(context.Background(), "", q)
	if err != nil || histTotal != 2 || len(histList) != 2 || histList[0].ID != "h2" {
		t.Fatalf("queryBrowserHistories 默认排序不正确: total=%d list=%+v err=%v", histTotal, histList, err)
	}
	histSearch, histTotalSearch, err := queryBrowserHistories(context.Background(), "fresh", q)
	if err != nil || histTotalSearch != 1 || len(histSearch) != 1 || histSearch[0].ID != "h2" {
		t.Fatalf("queryBrowserHistories 搜索不正确: total=%d list=%+v err=%v", histTotalSearch, histSearch, err)
	}
	// 空表时的查询返回
	emptyFreq, emptyTotal, err := queryFrequentBookmarks(context.Background(), "no-device", "", q)
	if err != nil || emptyTotal != 0 || len(emptyFreq) != 0 {
		t.Fatalf("无数据 queryFrequentBookmarks 不正确: total=%d err=%v", emptyTotal, err)
	}

	// HTTP 边界
	h := newProxyRouter()
	if out := proxyCall(t, h, "/api/v1/proxy/bookmarks/save", []map[string]any{}, map[string]any{"device": "devA"}); out.Code != 40001 {
		t.Fatalf("空书签数组应返回 40001，得到 %+v", out)
	}
	if out := proxyCall(t, h, "/api/v1/proxy/browserHistories/save", []map[string]any{}, nil); out.Code != 40001 {
		t.Fatalf("空历史数组应返回 40001，得到 %+v", out)
	}
	if out := proxyCall(t, h, "/api/v1/proxy/browserHistories/saveVisits", []map[string]any{}, nil); out.Code != 40001 {
		t.Fatalf("空访问数组应返回 40001，得到 %+v", out)
	}

	var stalePage struct {
		List []StaleBookmark `json:"list"`
	}
	proxyCallOK(t, h, "/api/v1/proxy/bookmarks/stale?device=devA&days=abc", map[string]any{}, nil, &stalePage)
	if len(stalePage.List) != 2 {
		t.Fatalf("非法 days 应回退默认 90 天，得到 %+v", stalePage.List)
	}

	var hostInfo struct {
		Hostname string `json:"hostname"`
		Username string `json:"username"`
	}
	proxyCallOK(t, h, "/api/v1/proxy/hostname", map[string]any{}, nil, &hostInfo)
	if hostInfo.Hostname == "" {
		t.Fatalf("hostname 接口应返回主机名: %+v", hostInfo)
	}
}
