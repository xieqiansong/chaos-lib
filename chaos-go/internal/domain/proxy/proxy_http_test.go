package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"chaos-go/internal/framework/datacache"
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

type proxyEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func newProxyRouter() http.Handler {
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)
	return r
}

func proxyCall(t *testing.T, h http.Handler, path string, data any, meta map[string]any) proxyEnvelope {
	t.Helper()
	if data == nil {
		data = map[string]any{}
	}
	payload := map[string]any{"action": "call", "data": data}
	if meta != nil {
		payload["meta"] = meta
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	var out proxyEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode envelope (%s): %v", body, err)
	}
	return out
}

func proxyCallOK(t *testing.T, h http.Handler, path string, data any, meta map[string]any, dst any) {
	t.Helper()
	out := proxyCall(t, h, path, data, meta)
	if out.Code != 0 {
		t.Fatalf("%s 期望 code=0，得到 %+v", path, out)
	}
	if dst != nil {
		if err := json.Unmarshal(out.Data, dst); err != nil {
			t.Fatalf("%s 解析 data 失败: %v, data=%s", path, err, out.Data)
		}
	}
}

func TestBookmarksAndBrowserHTTP(t *testing.T) {
	db := testutil.NewTestDB(t, &Bookmark{}, &BrowserHistory{}, &BrowserHistoryVisit{}, &datacache.DataCache{})
	h := newProxyRouter()

	const dev = "devA"
	oldT := time.Date(2020, 1, 15, 12, 0, 0, 0, time.Local)
	oldMs := oldT.UnixMilli()
	freshMs := time.Now().Add(-time.Hour).UnixMilli()
	historyOldMs := float64(time.Date(2019, 12, 1, 0, 0, 0, 0, time.Local).UnixMilli())
	historyFreshMs := float64(time.Now().Add(-time.Minute).UnixMilli())

	bookmarks := []map[string]any{
		{"ID": "1", "ParentID": "0", "Title": "书签栏", "URL": "", "IsFolder": true, "SortIndex": 0, "DateAdded": oldMs},
		{"ID": "2", "ParentID": "1", "Title": "Old Example", "URL": "https://old.example.com", "IsFolder": false, "SortIndex": 0, "DateAdded": oldMs},
		{"ID": "3", "ParentID": "1", "Title": "Fresh", "URL": "https://fresh.example.com", "IsFolder": false, "SortIndex": 1, "DateAdded": freshMs},
		{"ID": "4", "ParentID": "1", "Title": "归档", "URL": "", "IsFolder": true, "SortIndex": 2, "DateAdded": oldMs},
		{"ID": "5", "ParentID": "4", "Title": "Archived", "URL": "https://archived.example.com", "IsFolder": false, "SortIndex": 0, "DateAdded": oldMs},
	}

	// 缺少 device 元数据 → 400
	bad := proxyCall(t, h, "/api/v1/proxy/bookmarks/save", bookmarks, nil)
	if bad.Code != 40001 || bad.Message != "缺少 device 元数据，请升级浏览器扩展后再同步书签" {
		t.Fatalf("缺少 device 应被拒绝，得到 %+v", bad)
	}

	proxyCallOK(t, h, "/api/v1/proxy/bookmarks/save", bookmarks, map[string]any{"device": dev}, nil)
	var stored Bookmark
	if err := db.Where("node_id = ?", "2").First(&stored).Error; err != nil {
		t.Fatalf("查询书签: %v", err)
	}
	if stored.ID != dev+":2" || stored.Device != dev || stored.NodeID != "2" {
		t.Fatalf("复合主键/设备字段不正确: %+v", stored)
	}

	// tree：通过 meta.device（路由 metaToQuery 转 query）查询
	var roots []BookmarkNode
	proxyCallOK(t, h, "/api/v1/proxy/bookmarks/getTree", map[string]any{}, map[string]any{"device": dev}, &roots)
	if len(roots) != 1 || roots[0].ID != "1" || roots[0].Title != "书签栏" {
		t.Fatalf("tree 根节点不正确: %+v", roots)
	}
	if len(roots[0].Children) != 3 {
		t.Fatalf("根节点应有 3 个子节点，得到 %d", len(roots[0].Children))
	}
	if roots[0].Children[0].ID != "2" || roots[0].Children[1].ID != "3" || roots[0].Children[2].ID != "4" {
		t.Fatalf("子树顺序/ID 不正确: %+v", roots[0].Children)
	}
	if len(roots[0].Children[2].Children) != 1 || roots[0].Children[2].Children[0].ID != "5" {
		t.Fatalf("归档子树不正确: %+v", roots[0].Children[2])
	}

	// 未传 device 时回退 lastDevice
	var fallbackRoots []BookmarkNode
	proxyCallOK(t, h, "/api/v1/proxy/bookmarks/getTree", map[string]any{}, nil, &fallbackRoots)
	if len(fallbackRoots) != 1 || fallbackRoots[0].ID != "1" {
		t.Fatalf("lastDevice 回退异常: %+v", fallbackRoots)
	}

	// 浏览器历史写入
	histories := []map[string]any{
		{"Url": "https://old.example.com", "Title": "Old Example", "VisitCount": 5, "LastVisitTime": historyOldMs, "TypeCount": 1},
		{"Url": "https://fresh.example.com", "Title": "Fresh", "VisitCount": 2, "LastVisitTime": historyFreshMs, "TypeCount": 1},
	}
	proxyCallOK(t, h, "/api/v1/proxy/browserHistories/save", histories, nil, nil)
	var histCount int64
	db.Model(&BrowserHistory{}).Count(&histCount)
	if histCount != 2 {
		t.Fatalf("历史记录数应为 2，得到 %d", histCount)
	}
	var hist BrowserHistory
	if err := db.Where("url = ?", "https://old.example.com").First(&hist).Error; err != nil {
		t.Fatalf("历史 ID 应稳定哈希: %v", err)
	}
	if len(hist.ID) != 64 {
		t.Fatalf("历史 ID 应为 sha256 hex，得到 %q", hist.ID)
	}

	// 历史列表（搜索）
	var historyPage struct {
		List []BrowserHistory `json:"list"`
	}
	proxyCallOK(t, h, "/api/v1/proxy/browserHistories/list?search=old", map[string]any{}, nil, &historyPage)
	if len(historyPage.List) != 1 || historyPage.List[0].Title != "Old Example" {
		t.Fatalf("历史搜索不正确: %+v", historyPage.List)
	}

	// 访问明细去重写入
	visits := []map[string]any{
		{"ID": "https://old.example.com", "VisitTime": 1700000000.5, "IsLocal": false, "Transition": "link", "VisitID": "v1"},
		{"ID": "https://old.example.com", "VisitTime": 1700000000.5, "IsLocal": false, "Transition": "link", "VisitID": "v1"},
	}
	proxyCallOK(t, h, "/api/v1/proxy/browserHistories/saveVisits", visits, nil, nil)
	var visitCount int64
	db.Model(&BrowserHistoryVisit{}).Count(&visitCount)
	if visitCount != 1 {
		t.Fatalf("重复访问应去重为 1 条，得到 %d", visitCount)
	}

	// 常用书签（关联历史访问次数）
	var frequentPage struct {
		List []FrequentBookmark `json:"list"`
	}
	proxyCallOK(t, h, "/api/v1/proxy/bookmarks/frequent?device="+dev+"&search=example", map[string]any{}, nil, &frequentPage)
	if len(frequentPage.List) != 2 {
		t.Fatalf("常用书签应有 2 条，得到 %+v", frequentPage.List)
	}
	if frequentPage.List[0].Title != "Old Example" || frequentPage.List[0].VisitCount != 5 || frequentPage.List[0].LastVisitTime != historyOldMs {
		t.Fatalf("常用书签排序/字段不正确: %+v", frequentPage.List[0])
	}

	// 待归档书签：归档目录下排除、新鲜书签排除，只剩 node 2
	var stalePage struct {
		List []StaleBookmark `json:"list"`
	}
	proxyCallOK(t, h, "/api/v1/proxy/bookmarks/stale?device="+dev+"&days=90", map[string]any{}, nil, &stalePage)
	if len(stalePage.List) != 1 {
		t.Fatalf("待归档书签应只有 1 条，得到 %+v", stalePage.List)
	}
	st := stalePage.List[0]
	if st.ID != "2" || st.Title != "Old Example" || st.LastUsedAt != oldMs || st.ArchiveFolder != "归档/"+oldT.Format("2006-01") {
		t.Fatalf("待归档书签字段不正确: %+v", st)
	}
	if st.LastUsedTime != time.UnixMilli(oldMs).Format(time.RFC3339) {
		t.Fatalf("LastUsedTime 格式不正确: %q", st.LastUsedTime)
	}

	// 多设备隔离 + 全量替换
	proxyCallOK(t, h, "/api/v1/proxy/bookmarks/save", []map[string]any{
		{"ID": "1", "ParentID": "0", "Title": "另一设备根", "URL": "", "IsFolder": true, "SortIndex": 0, "DateAdded": oldMs},
	}, map[string]any{"device": "devB"}, nil)
	proxyCallOK(t, h, "/api/v1/proxy/bookmarks/save", []map[string]any{
		{"ID": "1", "ParentID": "0", "Title": "书签栏", "URL": "", "IsFolder": true, "SortIndex": 0, "DateAdded": oldMs},
	}, map[string]any{"device": dev}, nil)
	var devACount int64
	db.Model(&Bookmark{}).Where("device = ?", dev).Count(&devACount)
	if devACount != 1 {
		t.Fatalf("全量替换后 devA 应只剩 1 条，得到 %d", devACount)
	}
	proxyCallOK(t, h, "/api/v1/proxy/bookmarks/getTree", map[string]any{}, map[string]any{"device": "devB"}, &roots)
	if len(roots) != 1 || roots[0].Title != "另一设备根" {
		t.Fatalf("devB 数据被影响: %+v", roots)
	}
}
