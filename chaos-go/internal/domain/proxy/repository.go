package proxy

import (
	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/pagination"
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func db(ctx context.Context) (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, err
	}
	return g.WithContext(ctx), nil
}

// ilikeOp 返回当前方言支持的大小写不敏感 LIKE 操作符：PostgreSQL 用 ILIKE，SQLite 的 LIKE 默认不区分大小写。
func ilikeOp(db *gorm.DB) string {
	if db.Dialector.Name() == "postgres" {
		return "ILIKE"
	}
	return "LIKE"
}

// replaceDeviceBookmarks 在事务内按设备全量替换书签：先删本设备与历史无设备数据，再分批 upsert。
func replaceDeviceBookmarks(ctx context.Context, device string, items []Bookmark) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("device = ? OR device = ?", device, "").Delete(&Bookmark{}).Error; err != nil {
			return err
		}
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
}

func queryBookmarkTree(ctx context.Context, device string) ([]Bookmark, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	q := g.Model(&Bookmark{})
	if device != "" {
		q = q.Where("device = ?", device)
	}
	var flat []Bookmark
	if err := q.Order("sort_index ASC").Find(&flat).Error; err != nil {
		return nil, err
	}
	return flat, nil
}

func queryFrequentBookmarks(ctx context.Context, device, search string, q pagination.Query) ([]FrequentBookmark, int64, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := g.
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
		op := ilikeOp(g)
		base = base.Where("b.title "+op+" ? OR b.url "+op+" ?", like, like)
	}
	base = base.Order("h.visit_count DESC, h.last_visit_time DESC")

	var items []FrequentBookmark
	total, err := pagination.Paginate(base, &items, q)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func queryStaleBookmarkRows(ctx context.Context, device string, cutoff int64, search string) ([]staleBookmarkRow, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	base := g.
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
		op := ilikeOp(g)
		base = base.Where("b.title "+op+" ? OR b.url "+op+" ?", like, like)
	}
	var rows []staleBookmarkRow
	if err := base.Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func listBookmarksByDevice(ctx context.Context, device string) ([]Bookmark, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	q := g.Model(&Bookmark{})
	if device != "" {
		q = q.Where("device = ?", device)
	}
	var all []Bookmark
	if err := q.Find(&all).Error; err != nil {
		return nil, err
	}
	return all, nil
}

func queryBrowserHistories(ctx context.Context, search string, q pagination.Query) ([]BrowserHistory, int64, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := g.Model(&BrowserHistory{})
	if search != "" {
		like := "%" + search + "%"
		op := ilikeOp(g)
		base = base.Where("title "+op+" ? OR url "+op+" ?", like, like)
	}
	base = base.Order("last_visit_time DESC")

	var histories []BrowserHistory
	total, err := pagination.Paginate(base, &histories, q)
	if err != nil {
		return nil, 0, err
	}
	return histories, total, nil
}

func upsertBrowserHistories(ctx context.Context, histories []BrowserHistory) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Clauses(clause.OnConflict{UpdateAll: true}).Create(&histories).Error
}

func upsertBrowserVisits(ctx context.Context, visits []BrowserHistoryVisit) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Clauses(clause.OnConflict{UpdateAll: true}).Create(&visits).Error
}
