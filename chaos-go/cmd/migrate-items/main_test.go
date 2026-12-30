package main

import (
	"strings"
	"testing"
	"time"

	"chaos-go/internal/domain/finance"
	"chaos-go/internal/framework/testutil"
	"gorm.io/gorm"
)

func legacyTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testutil.NewTestDB(t, &finance.Asset{})
	stmts := []string{
		`CREATE TABLE items (
			id integer PRIMARY KEY, created_at datetime, updated_at datetime, is_deleted integer DEFAULT 0,
			name text, category_id integer, location_id integer, item_type integer DEFAULT 1,
			brand text, model text, spec text, color text, quantity real DEFAULT 1, unit text DEFAULT '个',
			min_quantity real, status text, serial_no text, purchase_date datetime, purchase_price real,
			purchase_channel text, warranty_end datetime, expire_date datetime, last_replenish_date datetime,
			last_replenish_qty real, tags text, cover_image text, remark text)`,
		`CREATE TABLE dict_data (id integer PRIMARY KEY, type_code text, label text, value text, is_deleted integer DEFAULT 0)`,
	}
	for _, s := range stmts {
		if err := db.Exec(s).Error; err != nil {
			t.Fatalf("create legacy table: %v", err)
		}
	}
	return db
}

func TestMigrateLegacyItemsMappingAndIdempotency(t *testing.T) {
	db := legacyTestDB(t)
	if err := db.Exec(`INSERT INTO dict_data (id, type_code, label, value, is_deleted) VALUES
		(1, 'item_category', '电脑配件', 'computer', 0),
		(2, 'item_location', '书房', 'study', 0)`).Error; err != nil {
		t.Fatalf("seed dict: %v", err)
	}
	if err := db.Exec(`INSERT INTO items
		(id, created_at, updated_at, is_deleted, name, category_id, location_id, item_type, brand, model, quantity, unit,
		 status, serial_no, purchase_date, purchase_price, purchase_channel, warranty_end, tags, remark, cover_image)
		VALUES
		(11, '2025-02-01 10:00:00', '2025-03-01 10:00:00', 0, '机械键盘', 1, 2, 1, 'Keychron', 'K8', 1, '个',
		 'in_use', 'SN-KEY-001', '2025-01-15 00:00:00', 599.556, '京东', '2027-01-15 00:00:00', '键盘,办公', '手感好', 'data:image/png;base64,xxx'),
		(12, '2025-02-02 10:00:00', '2025-02-02 10:00:00', 0, '抽纸', NULL, NULL, 2, NULL, NULL, 3, '包',
		 'disposed', NULL, '2025-01-01 00:00:00', 30, NULL, NULL, NULL, NULL, NULL)`).Error; err != nil {
		t.Fatalf("insert legacy items: %v", err)
	}
	// 软删记录不应迁移
	if err := db.Exec(`INSERT INTO items (id, name, item_type, quantity, unit, status, is_deleted) VALUES
		(13, '已删除物品', 1, 1, '个', 'in_use', 1)`).Error; err != nil {
		t.Fatalf("insert deleted item: %v", err)
	}

	rep, err := migrateLegacyItems(db, false)
	if err != nil {
		t.Fatalf("dry-run 失败: %v", err)
	}
	if rep.Source != 2 || rep.Planned != 2 || rep.Migrated != 0 {
		t.Fatalf("dry-run 统计错误: %+v", rep)
	}
	var count int64
	db.Table("finance_assets").Count(&count)
	if count != 0 {
		t.Fatalf("dry-run 不应写入，got %d", count)
	}

	rep, err = migrateLegacyItems(db, true)
	if err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	if rep.Migrated != 2 {
		t.Fatalf("迁移数量错误: %+v", rep)
	}

	var assets []finance.Asset
	if err := db.Find(&assets).Error; err != nil {
		t.Fatalf("查询资产失败: %v", err)
	}
	if len(assets) != 2 {
		t.Fatalf("资产数量应为 2，got %d", len(assets))
	}
	byName := map[string]finance.Asset{}
	for _, a := range assets {
		byName[a.Name] = a
	}
	kb := byName["机械键盘"]
	if kb.Category != "电脑配件" || kb.Location != "书房" || kb.SerialNo != "SN-KEY-001" {
		t.Fatalf("字典/序列号映射错误: %+v", kb)
	}
	if kb.PurchasePrice != 599.56 || kb.CurrentValue != 599.56 {
		t.Fatalf("金额映射/四舍五入错误: %+v", kb)
	}
	if kb.Condition != finance.AssetConditionInUse || kb.Archived {
		t.Fatalf("状况映射错误: %+v", kb)
	}
	if !strings.Contains(kb.Note, "[legacy-item:11]") || !strings.Contains(kb.Note, "品牌:Keychron") ||
		!strings.Contains(kb.Note, "保修到期:2027-01-15") || !strings.Contains(kb.Note, "原备注:手感好") {
		t.Fatalf("备注未保留旧字段: %s", kb.Note)
	}
	if kb.PurchaseDate.Format("2006-01-02") != "2025-01-15" {
		t.Fatalf("购入日期错误: %v", kb.PurchaseDate)
	}
	if !kb.CreatedAt.Equal(time.Date(2025, 2, 1, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("CreatedAt 未保留: %v", kb.CreatedAt)
	}

	tissue := byName["抽纸"]
	if tissue.Condition != finance.AssetConditionScrapped || !tissue.Archived {
		t.Fatalf("已处置物品应映射为 scrapped 并归档: %+v", tissue)
	}
	if !strings.Contains(tissue.Note, "类型:消耗品") || !strings.Contains(tissue.Note, "数量:3 包") ||
		!strings.Contains(tissue.Note, "原状态:已处置") {
		t.Fatalf("消耗品备注缺失: %s", tissue.Note)
	}

	// 再次运行应全部跳过（幂等）
	rep, err = migrateLegacyItems(db, true)
	if err != nil {
		t.Fatalf("二次迁移失败: %v", err)
	}
	if rep.AlreadyMigrated != 2 || rep.Planned != 0 || rep.Migrated != 0 {
		t.Fatalf("幂等性错误: %+v", rep)
	}
	db.Table("finance_assets").Count(&count)
	if count != 2 {
		t.Fatalf("二次迁移不应新增，got %d", count)
	}
}

func TestMigrateLegacyItemsNoLegacyTable(t *testing.T) {
	db := testutil.NewTestDB(t, &finance.Asset{})
	rep, err := migrateLegacyItems(db, true)
	if err != nil {
		t.Fatalf("无 items 表应直接返回: %v", err)
	}
	if rep.Source != 0 || rep.Migrated != 0 {
		t.Fatalf("无 items 表统计应为空: %+v", rep)
	}
}
