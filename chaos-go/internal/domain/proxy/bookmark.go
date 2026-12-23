package proxy

import (
	"strconv"
	"strings"
	"time"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/httpx"
	"chaos-go/internal/framework/pagination"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

// Bookmark 与业务返回的 id 语义区分：
//   - ID：设备维度的复合主键 "<device>:<节点id>"，避免多浏览器原生 id 冲突互相覆盖；
//   - NodeID：浏览器原生书签节点 id，返回给前端做 move/remove 等扩展操作。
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

	normalizeBookmarks(device, items)
	if err := replaceDeviceBookmarks(c.Request.Context(), device, items); err != nil {
		httpx.InternalError(c, err)
		return
	}

	saveLastDevice(device)
	renv.Success(c, nil)
}

func GetFrequentBookmarks(c *web.Context) {
	q := pagination.Parse(c)
	search := c.Query("search")
	device := resolveDevice(c.Query("device"))

	items, total, err := queryFrequentBookmarks(c.Request.Context(), device, search, q)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}

	renv.Success(c, pagination.New(items, total, q))
}

// StaleBookmark 待归档书签：按「最后一次使用时间」= max(书签添加时间, 浏览器历史最后访问时间) 计算。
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

func GetStaleBookmarks(c *web.Context) {
	q := pagination.Parse(c)
	search := c.Query("search")
	device := resolveDevice(c.Query("device"))

	days := 90
	if raw := c.Query("days"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			days = n
		}
	}
	cutoff := time.Now().AddDate(0, 0, -days).UnixMilli()

	// 两个时间都早于阈值，等价于 max(两者) 早于阈值；LEFT JOIN 兼容无历史记录的书签。
	rows, err := queryStaleBookmarkRows(c.Request.Context(), device, cutoff, search)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}

	// 书签目录映射（限定同设备）：用于排除已经在「归档」目录树里的节点，按原生节点 id 索引。
	all, err := listBookmarksByDevice(c.Request.Context(), device)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}

	items := buildStaleBookmarks(rows, all)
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
	device := resolveDevice(c.Query("device"))
	flat, err := queryBookmarkTree(c.Request.Context(), device)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	roots := buildBookmarkTree(flat)
	renv.Success(c, roots)
}
