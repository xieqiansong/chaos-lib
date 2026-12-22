package proxy

import (
	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/datacache"
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/pagination"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ilikeOp 返回当前方言支持的大小写不敏感 LIKE 操作符：PostgreSQL 用 ILIKE，SQLite 的 LIKE 默认不区分大小写。
func ilikeOp(db *gorm.DB) string {
	if db.Dialector.Name() == "postgres" {
		return "ILIKE"
	}
	return "LIKE"
}

// Bookmark 与业务返回的 id 语义区分：
//  - ID：设备维度的复合主键 "<device>:<节点id>"，避免多浏览器原生 id 冲突互相覆盖；
//  - NodeID：浏览器原生书签节点 id，返回给前端做 move/remove 等扩展操作。
type Bookmark struct {
	ID        string `gorm:"primaryKey;size:128"` // "<device>:<节点id>"
	Device    string `gorm:"index;size:64"`
	NodeID    string
	ParentID  string
	Title     string
	URL       string
	IsFolder  bool
	SortIndex int
	DateAdded int64
}

type FrequentBookmark struct {
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	URL           string  `json:"url"`
	VisitCount    int     `json:"count"`
	LastVisitTime float64 `json:"last"`
}

type BookmarkNode struct {
	ID        string          `json:"id"`
	ParentID  string          `json:"parentId,omitempty"`
	Title     string          `json:"title"`
	URL       string          `json:"url,omitempty"`
	IsFolder  bool            `json:"isFolder"`
	SortIndex int             `json:"sortIndex"`
	DateAdded int64           `json:"dateAdded"`
	Children  []*BookmarkNode `json:"children,omitempty"`
}

type saveBookmarksMeta struct {
	Device string `json:"device"`
}

// SaveBookmarks 按设备全量替换：同一设备的书签树在事务内先删后插，
// 浏览器里已删除/重建的节点不再残留为僵尸数据；同时清理历史无设备维度的旧数据。
func SaveBookmarks(c *web.Context) {
	var meta saveBookmarksMeta
	envelope.GetMeta(c, &meta)
	device := strings.TrimSpace(meta.Device)
	if device == "" {
		renv.Error(c, 400, "缺少 device 元数据，请升级浏览器扩展后再同步书签")
		return
	}

	var items []Bookmark
	if err := envelope.Bind(c, &items); err != nil {
		renv.Error(c, 400, err.Error())
		return
	}
	if len(items) == 0 {
		renv.Error(c, 400, "数组不能为空")
		return
	}

	// 入库前归一化：合成设备维度主键，NodeID 保留浏览器原生 id。
	for i := range items {
		it := &items[i]
		it.Device = device
		it.NodeID = it.ID
		it.ID = device + ":" + it.NodeID
	}

	err := config.GetDB().Transaction(func(tx *gorm.DB) error {
		// 清理本设备旧数据，顺带一次性清理历史无设备维度的旧数据（device=''）。
		if err := tx.Where("device = ? OR device = ?", device, "").Delete(&Bookmark{}).Error; err != nil {
			return err
		}
		// 保留旧实现分批写入习惯，避免 SQLite 参数上限。
		const batch = 256
		for i := 0; i < len(items); i += batch {
			end := i + batch
			if end > len(items) {
				end = len(items)
			}
			if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(items[i:end]).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		renv.Error(c, 500, "数据库写入失败: "+err.Error())
		return
	}

	saveLastDevice(device)
	renv.Success(c, nil)
}

const bookmarksDeviceCategory = "proxy.bookmarks"
const bookmarksLastDeviceKey = "lastDevice"

// saveLastDevice 记录最近一次同步书签的设备，供无 device 入参的查询兜底。
func saveLastDevice(device string) {
	if prev, err := datacache.Get(bookmarksDeviceCategory, bookmarksLastDeviceKey); err == nil && prev != nil && string(prev.Value) == device {
		return
	}
	if err := datacache.Set(bookmarksDeviceCategory, bookmarksLastDeviceKey, []byte(device), "text", "none", nil); err != nil {
		slog.Warn("记录 lastDevice 失败", "err", err)
	}
}

// resolveDevice 优先取显式传入的 device（meta 已转 query），否则用最近同步的设备。
func resolveDevice(c *web.Context) string {
	if d := strings.TrimSpace(c.Query("device")); d != "" {
		return d
	}
	if row, err := datacache.Get(bookmarksDeviceCategory, bookmarksLastDeviceKey); err == nil && row != nil {
		if d := strings.TrimSpace(string(row.Value)); d != "" {
			return d
		}
	}
	return ""
}

func GetFrequentBookmarks(c *web.Context) {
	q := pagination.Parse(c)
	search := c.Query("search")
	device := resolveDevice(c)

	base := config.GetDB().
		Table("bookmarks b").
		Select("MAX(b.node_id) AS id, MAX(b.title) AS title, b.url AS url, h.visit_count AS visit_count, h.last_visit_time AS last_visit_time").
		Joins("JOIN browser_histories h ON b.url = h.url").
		Where("b.url <> '' AND b.node_id <> '' AND h.visit_count > 0").
		Group("b.url, h.visit_count, h.last_visit_time")
	if device != "" {
		base = base.Where("b.device = ?", device)
	}

	if search != "" {
		like := "%" + search + "%"
		op := ilikeOp(config.GetDB())
		base = base.Where("b.title "+op+" ? OR b.url "+op+" ?", like, like)
	}
	base = base.Order("h.visit_count DESC, h.last_visit_time DESC")

	var items []FrequentBookmark
	total, err := pagination.Paginate(base, &items, q)
	if err != nil {
		renv.Error(c, 500, "查询失败: "+err.Error())
		return
	}

	renv.Success(c, pagination.New(items, total, q))
}

// 注意：Chrome bookmarks.dateAdded 与 history.lastVisitTime 都是「自 1970 纪元起的毫秒」，
// 与 new Date(ts) 兼容；不要按 1601 微秒时间戳处理。

// 待归档书签：按「最后一次使用时间」= max(书签添加时间, 浏览器历史最后访问时间) 计算。
// 归档目标目录按该时间的月份生成，形如 归档/2026-12。
type StaleBookmark struct {
	ID            string  `json:"id"`
	ParentID      string  `json:"parentId"`
	Title         string  `json:"title"`
	URL           string  `json:"url"`
	DateAdded     int64   `json:"dateAdded"`
	LastVisitTime float64 `json:"lastVisitTime"`
	VisitCount    int     `json:"visitCount"`
	LastUsedAt    int64   `json:"lastUsedAt"`
	LastUsedTime  string  `json:"lastUsedTime"`
	ArchiveFolder string  `json:"archiveFolder"`
}

type staleBookmarkRow struct {
	ID            string  `gorm:"column:id"`
	ParentID      string  `gorm:"column:parent_id"`
	Title         string  `gorm:"column:title"`
	URL           string  `gorm:"column:url"`
	DateAdded     int64   `gorm:"column:date_added"`
	LastVisitTime float64 `gorm:"column:last_visit_time"`
	VisitCount    int     `gorm:"column:visit_count"`
}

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

// archiveRootTitle 是归档根目录名，与前端展示/扩展建目录保持一致。
const archiveRootTitle = "归档"

func GetStaleBookmarks(c *web.Context) {
	q := pagination.Parse(c)
	search := c.Query("search")
	device := resolveDevice(c)

	days := 90
	if raw := c.Query("days"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			days = n
		}
	}
	cutoff := time.Now().AddDate(0, 0, -days).UnixMilli()

	// 两个时间都早于阈值，等价于 max(两者) 早于阈值；LEFT JOIN 兼容无历史记录的书签。
	base := config.GetDB().
		Table("bookmarks b").
		Select("b.node_id AS id, b.parent_id AS parent_id, b.title AS title, b.url AS url, b.date_added AS date_added, COALESCE(h.last_visit_time, 0) AS last_visit_time, COALESCE(h.visit_count, 0) AS visit_count").
		Joins("LEFT JOIN browser_histories h ON b.url = h.url").
		Where("b.url <> '' AND b.node_id <> ''").
		Where("b.date_added < ? AND COALESCE(h.last_visit_time, 0) < ?", cutoff, cutoff)
	if device != "" {
		base = base.Where("b.device = ?", device)
	}
	if search != "" {
		like := "%" + search + "%"
		op := ilikeOp(config.GetDB())
		base = base.Where("b.title "+op+" ? OR b.url "+op+" ?", like, like)
	}
	var rows []staleBookmarkRow
	if err := base.Scan(&rows).Error; err != nil {
		renv.Error(c, 500, "查询失败: "+err.Error())
		return
	}

	// 书签目录映射（限定同设备）：用于排除已经在「归档」目录树里的节点，按原生节点 id 索引。
	allDB := config.GetDB()
	if device != "" {
		allDB = allDB.Where("device = ?", device)
	}
	var all []Bookmark
	if err := allDB.Find(&all).Error; err != nil {
		renv.Error(c, 500, "查询书签失败: "+err.Error())
		return
	}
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

	total := int64(len(items))
	start := q.Offset()
	end := start + q.PageSize
	if start > len(items) {
		start = len(items)
	}
	if end > len(items) {
		end = len(items)
	}
	renv.Success(c, pagination.New(items[start:end], total, q))
}

func GetBookmarkTree(c *web.Context) {
	device := resolveDevice(c)
	db := config.GetDB()
	if device != "" {
		db = db.Where("device = ?", device)
	}
	var flat []Bookmark
	if err := db.Order("sort_index ASC").Find(&flat).Error; err != nil {
		renv.Error(c, 500, "查询书签失败: "+err.Error())
		return
	}

	// 按 NodeID（浏览器原生 id）建树，保证前端拿到的 id 可直接用于扩展操作。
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
	renv.Success(c, roots)
}
