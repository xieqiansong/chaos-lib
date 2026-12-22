package proxy

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"chaos-go/internal/framework/datacache"
)

const bookmarksDeviceCategory = "proxy.bookmarks"
const bookmarksLastDeviceKey = "lastDevice"

// archiveRootTitle 是归档根目录名，与前端展示/扩展建目录保持一致。
const archiveRootTitle = "归档"

// normalizeBookmarks 入库前归一化：合成设备维度主键，NodeID 保留浏览器原生 id。
func normalizeBookmarks(device string, items []Bookmark) {
	for i := range items {
		it := &items[i]
		it.Device = device
		it.NodeID = it.ID
		it.ID = device + ":" + it.NodeID
	}
}

// saveLastDevice 记录最近一次同步书签的设备，供无 device 入参的查询兜底。
func saveLastDevice(device string) {
	if prev, err := datacache.Get(bookmarksDeviceCategory, bookmarksLastDeviceKey); err == nil && prev != nil && string(prev.Value) == device {
		return
	}
	if err := datacache.Set(bookmarksDeviceCategory, bookmarksLastDeviceKey, []byte(device), "text", "none", nil); err != nil {
		slog.Warn("记录 lastDevice 失败", "err", err)
	}
}

// resolveDevice 优先取显式传入的 device，否则用最近同步的设备。
func resolveDevice(explicit string) string {
	if d := strings.TrimSpace(explicit); d != "" {
		return d
	}
	if row, err := datacache.Get(bookmarksDeviceCategory, bookmarksLastDeviceKey); err == nil && row != nil {
		if d := strings.TrimSpace(string(row.Value)); d != "" {
			return d
		}
	}
	return ""
}

// 注意：Chrome bookmarks.dateAdded 与 history.lastVisitTime 都是「自 1970 纪元起的毫秒」，
// 与 new Date(ts) 兼容；不要按 1601 微秒时间戳处理。

func chromeMillisToTime(ms int64) time.Time {
	return time.UnixMilli(ms)
}

// isUnderArchive 判断节点是否已在「归档」目录树内（同设备目录链上行追溯）。
func isUnderArchive(nodeID string, byNodeID map[string]Bookmark) bool {
	seen := make(map[string]bool)
	cur := nodeID
	for cur != "" && !seen[cur] {
		seen[cur] = true
		n, ok := byNodeID[cur]
		if !ok {
			return false
		}
		if n.Title == archiveRootTitle {
			return true
		}
		cur = n.ParentID
	}
	return false
}

// buildStaleBookmarks 将待归档行转换为响应项：排除归档目录树内节点，按最后使用时间升序。
func buildStaleBookmarks(rows []staleBookmarkRow, all []Bookmark) []StaleBookmark {
	byNodeID := make(map[string]Bookmark, len(all))
	for _, b := range all {
		byNodeID[b.NodeID] = b
	}

	items := make([]StaleBookmark, 0, len(rows))
	for _, r := range rows {
		if isUnderArchive(r.ID, byNodeID) {
			continue
		}
		last := int64(r.LastVisitTime)
		used := r.DateAdded
		if last > used {
			used = last
		}
		t := chromeMillisToTime(used)
		items = append(items, StaleBookmark{
			ID: r.ID, ParentID: r.ParentID, Title: r.Title, URL: r.URL,
			DateAdded: r.DateAdded, LastVisitTime: r.LastVisitTime, VisitCount: r.VisitCount,
			LastUsedAt: used, LastUsedTime: t.Format(time.RFC3339),
			ArchiveFolder: archiveRootTitle + "/" + t.Format("2006-01"),
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].LastUsedAt < items[j].LastUsedAt
	})
	return items
}

// buildBookmarkTree 按浏览器原生 NodeID 建树并保证同级按 SortIndex 升序。
func buildBookmarkTree(flat []Bookmark) []*BookmarkNode {
	nodeMap := make(map[string]*BookmarkNode, len(flat))
	for i := range flat {
		b := &flat[i]
		nodeMap[b.NodeID] = &BookmarkNode{
			ID:        b.NodeID,
			ParentID:  b.ParentID,
			Title:     b.Title,
			URL:       b.URL,
			IsFolder:  b.IsFolder,
			SortIndex: b.SortIndex,
			DateAdded: b.DateAdded,
		}
	}

	var roots []*BookmarkNode
	for _, node := range nodeMap {
		if parent, ok := nodeMap[node.ParentID]; ok {
			parent.Children = append(parent.Children, node)
		} else {
			roots = append(roots, node)
		}
	}

	bySort := func(s []*BookmarkNode) {
		sort.SliceStable(s, func(i, j int) bool {
			return s[i].SortIndex < s[j].SortIndex
		})
	}
	bySort(roots)
	for _, node := range nodeMap {
		if len(node.Children) > 1 {
			bySort(node.Children)
		}
	}
	return roots
}

// normalizeBrowserHistories 用 URL 的 sha256 稳定生成主键。
func normalizeBrowserHistories(histories []BrowserHistory) {
	for i := range histories {
		if histories[i].Url != "" {
			hash := sha256.Sum256([]byte(histories[i].Url))
			histories[i].ID = hex.EncodeToString(hash[:])
		}
	}
}

// normalizeBrowserVisits 生成访问明细主键并去重：ID 由 URL+VisitTime 哈希，
// HistoryID 指向 BrowserHistory.ID（URL 哈希）。
func normalizeBrowserVisits(visits []BrowserHistoryVisit) []BrowserHistoryVisit {
	for i := range visits {
		url := visits[i].ID
		idHash := sha256.Sum256([]byte(fmt.Sprintf("%s_%f", url, visits[i].VisitTime)))
		visits[i].ID = hex.EncodeToString(idHash[:])
		urlHash := sha256.Sum256([]byte(url))
		visits[i].HistoryID = hex.EncodeToString(urlHash[:])
	}
	seen := make(map[string]bool)
	uniqueList := make([]BrowserHistoryVisit, 0, len(visits))
	for _, v := range visits {
		if !seen[v.ID] {
			seen[v.ID] = true
			uniqueList = append(uniqueList, v)
		}
	}
	return uniqueList
}
