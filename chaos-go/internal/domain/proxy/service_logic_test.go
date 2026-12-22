package proxy

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"testing"
	"time"
)

func TestBuildBookmarkTree(t *testing.T) {
	flat := []Bookmark{
		{NodeID: "root", Title: "书签栏", SortIndex: 1},
		{NodeID: "root2", Title: "其他", SortIndex: 0},
		{NodeID: "b", ParentID: "root", Title: "B", SortIndex: 2},
		{NodeID: "a", ParentID: "root", Title: "A", SortIndex: 1},
		{NodeID: "orphan", ParentID: "missing", Title: "Orphan", SortIndex: 0},
	}
	roots := buildBookmarkTree(flat)
	if len(roots) != 3 {
		t.Fatalf("应有 2 个真实根 + 1 个孤儿根，得到 %d", len(roots))
	}
	byID := map[string]*BookmarkNode{}
	for _, r := range roots {
		byID[r.ID] = r
	}
	root := byID["root"]
	if root == nil || len(root.Children) != 2 || root.Children[0].ID != "a" || root.Children[1].ID != "b" {
		t.Fatalf("子节点排序不正确: %+v", root)
	}
	if byID["orphan"] == nil || byID["root2"] == nil {
		t.Fatalf("孤儿根/其他根缺失: %+v", byID)
	}
	// 根节点按 SortIndex 升序
	sort.SliceStable(roots, func(i, j int) bool { return roots[i].SortIndex < roots[j].SortIndex })
	if roots[0].SortIndex != 0 || roots[2].ID != "root" {
		t.Fatalf("根节点 SortIndex 未排序: %+v", roots)
	}
}

func TestIsUnderArchiveAndBuildStaleBookmarks(t *testing.T) {
	archiveTitle := archiveRootTitle
	all := []Bookmark{
		{NodeID: "folder", Title: archiveTitle, ParentID: "root"},
		{NodeID: "archived", Title: "Old", ParentID: "folder"},
		{NodeID: "loopA", Title: "A", ParentID: "loopB"},
		{NodeID: "loopB", Title: "B", ParentID: "loopA"},
		{NodeID: "normal", Title: "Normal", ParentID: "root"},
	}
	byID := map[string]Bookmark{}
	for _, b := range all {
		byID[b.NodeID] = b
	}
	if !isUnderArchive("archived", byID) || !isUnderArchive("folder", byID) {
		t.Fatalf("归档目录及其子节点应命中")
	}
	if isUnderArchive("normal", byID) || isUnderArchive("missing", byID) {
		t.Fatalf("普通节点/不存在节点不应命中")
	}
	if isUnderArchive("loopA", byID) {
		t.Fatalf("环不应误判为归档")
	}

	oldT := time.Date(2024, 3, 15, 12, 0, 0, 0, time.Local)
	oldMs := oldT.UnixMilli()
	laterT := time.Date(2024, 5, 20, 12, 0, 0, 0, time.Local)
	laterMs := laterT.UnixMilli()

	rows := []staleBookmarkRow{
		{ID: "archived", ParentID: "folder", Title: "Archived", URL: "https://a", DateAdded: oldMs},
		{ID: "b", Title: "ByDate", URL: "https://b", DateAdded: laterMs, LastVisitTime: float64(oldMs)},
		{ID: "a", Title: "ByVisit", URL: "https://a2", DateAdded: oldMs, LastVisitTime: float64(laterMs)},
	}
	items := buildStaleBookmarks(rows, all)
	if len(items) != 2 {
		t.Fatalf("归档节点应被排除，得到 %+v", items)
	}
	// 按 LastUsedAt 升序：a 的 used=max(old,later)=later；b 的 used=max(later,old)=later 相同；
	// 两者 used 都等于 laterMs，稳定排序保持原行顺序（b 在 a 前）。
	if items[0].ID != "b" || items[1].ID != "a" {
		t.Fatalf("排序/数据不正确: %+v", items)
	}
	if items[0].LastUsedAt != laterMs || items[0].LastUsedTime != time.UnixMilli(laterMs).Format(time.RFC3339) {
		t.Fatalf("LastUsed 字段不正确: %+v", items[0])
	}
	if items[0].ArchiveFolder != archiveTitle+"/"+laterT.Format("2006-01") {
		t.Fatalf("归档目录月份不正确: %q", items[0].ArchiveFolder)
	}

	// 取 max(dateAdded, lastVisit) 场景：lastVisit 更大
	rows2 := []staleBookmarkRow{{ID: "x", Title: "X", URL: "https://x", DateAdded: oldMs, LastVisitTime: float64(laterMs)}}
	items2 := buildStaleBookmarks(rows2, all)
	if len(items2) != 1 || items2[0].LastUsedAt != laterMs || items2[0].ArchiveFolder != archiveTitle+"/"+laterT.Format("2006-01") {
		t.Fatalf("max(dateAdded,lastVisit) 计算不正确: %+v", items2)
	}
}

func TestNormalizeBrowserHistoriesAndVisits(t *testing.T) {
	histories := []BrowserHistory{{Url: "https://a.example"}, {Url: ""}}
	normalizeBrowserHistories(histories)
	sum := sha256.Sum256([]byte("https://a.example"))
	want := hex.EncodeToString(sum[:])
	if histories[0].ID != want {
		t.Fatalf("历史 ID 应为 URL 的 sha256，得到 %q", histories[0].ID)
	}
	if histories[1].ID != "" {
		t.Fatalf("空 URL 不应生成 ID")
	}

	url := "https://b.example"
	visits := []BrowserHistoryVisit{
		{ID: url, VisitTime: 100.5},
		{ID: url, VisitTime: 100.5},
		{ID: url, VisitTime: 200.25},
	}
	unique := normalizeBrowserVisits(visits)
	if len(unique) != 2 {
		t.Fatalf("重复访问应去重为 2 条，得到 %d", len(unique))
	}
	urlSum := sha256.Sum256([]byte(url))
	wantHistoryID := hex.EncodeToString(urlSum[:])
	for _, v := range unique {
		if v.HistoryID != wantHistoryID || len(v.ID) != 64 {
			t.Fatalf("访问明细哈希字段不正确: %+v", v)
		}
	}
}
