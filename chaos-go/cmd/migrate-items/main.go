// migrate-items：把旧「个人物品」表 items 一次性迁移到财务物品资产表 finance_assets。
// 设计为可重复执行：每条迁移记录在 note 写入标记 [legacy-item:<原ID>]，再次运行会跳过已迁移项。
// 默认只预演统计（不写库），确认后加 -apply 执行：
//
//	go run ./cmd/migrate-items            # 预演：打印将迁移的数量与样例
//	go run ./cmd/migrate-items -apply     # 写入 finance_assets（幂等）
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"chaos-go/internal/domain/finance"
	"chaos-go/internal/framework/config"
)

type legacyItemRow struct {
	ID              int
	CreatedAt       *time.Time
	UpdatedAt       *time.Time
	Name            string
	Category        string
	Location        string
	Brand           *string
	Model           *string
	Spec            *string
	Color           *string
	Quantity        float64
	Unit            string
	ItemType        int
	Status          string
	SerialNo        *string
	PurchaseDate    *time.Time
	PurchasePrice   float64
	PurchaseChannel *string
	WarrantyEnd     *time.Time
	ExpireDate      *time.Time
	Tags            *string
	CoverImage      *string
	Remark          *string
}

type migrationReport struct {
	Source          int
	AlreadyMigrated int
	SkippedEmpty    int
	Planned         int
	Migrated        int
	samples         []string
}

var legacyMarkerRe = regexp.MustCompile(`\[legacy-item:(\d+)\]`)

func legacyMarker(id int) string {
	return fmt.Sprintf("[legacy-item:%d]", id)
}

var legacyStatusLabels = map[string]string{
	"in_use":    "使用中",
	"idle":      "闲置",
	"lent":      "借出中",
	"repairing": "维修中",
	"broken":    "损坏",
	"disposed":  "已处置",
}

// mapLegacyStatus 旧物品状态 → 财务资产状况 + 是否归档：
// 借出/维修中归为闲置（不改变资产归属），损坏/已处置归为已报废，已处置的自动归档。
func mapLegacyStatus(status string) (condition string, archived bool) {
	switch status {
	case "in_use":
		return finance.AssetConditionInUse, false
	case "idle", "lent", "repairing":
		return finance.AssetConditionIdle, false
	case "broken":
		return finance.AssetConditionScrapped, false
	case "disposed":
		return finance.AssetConditionScrapped, true
	default:
		return finance.AssetConditionInUse, false
	}
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func strVal(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

func formatLegacyDate(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02")
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

const legacyConsumableType = 2

// buildLegacyAssetNote 把旧物品中财务资产模型没有的字段收进备注（含幂等标记），避免迁移丢信息。
func buildLegacyAssetNote(r legacyItemRow) string {
	parts := []string{legacyMarker(r.ID)}
	itemType := "耐用品"
	if r.ItemType == legacyConsumableType {
		itemType = "消耗品"
	}
	parts = append(parts, "类型:"+itemType)
	if v := strVal(r.Brand); v != "" {
		parts = append(parts, "品牌:"+v)
	}
	if v := strVal(r.Model); v != "" {
		parts = append(parts, "型号:"+v)
	}
	if v := strVal(r.Spec); v != "" {
		parts = append(parts, "规格:"+v)
	}
	if v := strVal(r.Color); v != "" {
		parts = append(parts, "颜色:"+v)
	}
	unit := strings.TrimSpace(r.Unit)
	if unit == "" {
		unit = "个"
	}
	if r.Quantity != 1 || unit != "个" {
		parts = append(parts, fmt.Sprintf("数量:%g %s", r.Quantity, unit))
	}
	if v := strVal(r.PurchaseChannel); v != "" {
		parts = append(parts, "购入渠道:"+v)
	}
	if d := formatLegacyDate(r.WarrantyEnd); d != "" {
		parts = append(parts, "保修到期:"+d)
	}
	if d := formatLegacyDate(r.ExpireDate); d != "" {
		parts = append(parts, "保质期至:"+d)
	}
	if v := strVal(r.Tags); v != "" {
		parts = append(parts, "标签:"+v)
	}
	status := r.Status
	if status == "" {
		status = "in_use"
	}
	statusLabel := legacyStatusLabels[status]
	if statusLabel == "" {
		statusLabel = status
	}
	parts = append(parts, "原状态:"+statusLabel)
	if v := strVal(r.Remark); v != "" {
		parts = append(parts, "原备注:"+v)
	}
	if v := strVal(r.CoverImage); v != "" {
		parts = append(parts, "原封面图:未迁移")
	}
	return strings.Join(parts, "；")
}

// legacyItemToAsset 旧物品行 → 财务物品资产：现值默认取购入价（等待用户后续手工估值）。
func legacyItemToAsset(r legacyItemRow, now time.Time) *finance.Asset {
	condition, archived := mapLegacyStatus(r.Status)

	purchaseDate := now
	if r.PurchaseDate != nil && !r.PurchaseDate.IsZero() {
		purchaseDate = *r.PurchaseDate
	} else if r.CreatedAt != nil && !r.CreatedAt.IsZero() {
		purchaseDate = *r.CreatedAt
	}

	price := r.PurchasePrice
	if price < 0 {
		price = 0
	}
	price = round2(price)

	a := &finance.Asset{
		Name:          truncateRunes(strings.TrimSpace(r.Name), 200),
		Category:      truncateRunes(strings.TrimSpace(r.Category), 50),
		PurchaseDate:  purchaseDate,
		PurchasePrice: price,
		CurrentValue:  price,
		Condition:     condition,
		Location:      truncateRunes(strings.TrimSpace(r.Location), 100),
		SerialNo:      truncateRunes(strVal(r.SerialNo), 100),
		Note:          buildLegacyAssetNote(r),
		Archived:      archived,
	}
	if r.CreatedAt != nil && !r.CreatedAt.IsZero() {
		a.CreatedAt = *r.CreatedAt
	}
	if r.UpdatedAt != nil && !r.UpdatedAt.IsZero() {
		a.UpdatedAt = *r.UpdatedAt
	}
	return a
}

// loadLegacyItems 读取旧 items 表未删除记录，分类 / 位置取数据字典 label（原表存的是字典 ID）。
func loadLegacyItems(db *gorm.DB) ([]legacyItemRow, error) {
	var rows []legacyItemRow
	err := db.Table("items AS i").
		Select(`i.id, i.created_at, i.updated_at, COALESCE(i.name, '') AS name,
			COALESCE(dc.label, '') AS category, COALESCE(dl.label, '') AS location,
			i.brand, i.model, i.spec, i.color,
			COALESCE(i.quantity, 1) AS quantity, COALESCE(i.unit, '个') AS unit,
			COALESCE(i.item_type, 1) AS item_type, COALESCE(i.status, 'in_use') AS status,
			i.serial_no, i.purchase_date, COALESCE(i.purchase_price, 0) AS purchase_price,
			i.purchase_channel, i.warranty_end, i.expire_date, i.tags, i.cover_image, i.remark`).
		Joins("LEFT JOIN dict_data dc ON dc.id = i.category_id AND dc.type_code = ? AND COALESCE(dc.is_deleted, 0) = 0", "item_category").
		Joins("LEFT JOIN dict_data dl ON dl.id = i.location_id AND dl.type_code = ? AND COALESCE(dl.is_deleted, 0) = 0", "item_location").
		Where("COALESCE(i.is_deleted, 0) = 0").
		Order("i.id ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// loadMigratedItemIDs 扫描 finance_assets 备注中的幂等标记（含已软删行，避免删除后重复迁回）。
func loadMigratedItemIDs(db *gorm.DB) (map[int]bool, error) {
	var notes []string
	if err := db.Table("finance_assets").Where("note LIKE ?", "%[legacy-item:%").Pluck("note", &notes).Error; err != nil {
		return nil, err
	}
	out := make(map[int]bool)
	for _, note := range notes {
		for _, m := range legacyMarkerRe.FindAllStringSubmatch(note, -1) {
			if id, err := strconv.Atoi(m[1]); err == nil {
				out[id] = true
			}
		}
	}
	return out, nil
}

// migrateLegacyItems 执行迁移；apply=false 时只统计不写入。可重复执行（幂等）。
func migrateLegacyItems(db *gorm.DB, apply bool) (migrationReport, error) {
	var rep migrationReport
	if !db.Migrator().HasTable("items") {
		return rep, nil
	}
	if err := db.AutoMigrate(&finance.Asset{}); err != nil {
		return rep, fmt.Errorf("确保 finance_assets 表失败: %w", err)
	}
	rows, err := loadLegacyItems(db)
	if err != nil {
		return rep, fmt.Errorf("读取旧物品表 items 失败: %w", err)
	}
	migrated, err := loadMigratedItemIDs(db)
	if err != nil {
		return rep, fmt.Errorf("读取已迁移标记失败: %w", err)
	}

	now := time.Now()
	pending := make([]*finance.Asset, 0, len(rows))
	for _, row := range rows {
		rep.Source++
		if strings.TrimSpace(row.Name) == "" {
			rep.SkippedEmpty++
			continue
		}
		if migrated[row.ID] {
			rep.AlreadyMigrated++
			continue
		}
		pending = append(pending, legacyItemToAsset(row, now))
	}
	rep.Planned = len(pending)
	if !apply || len(pending) == 0 {
		for _, a := range pending {
			if len(rep.samples) >= 5 {
				break
			}
			rep.samples = append(rep.samples, a.Name)
		}
		return rep, nil
	}

	tx := db.Begin()
	if tx.Error != nil {
		return rep, tx.Error
	}
	for _, a := range pending {
		if err := tx.Create(a).Error; err != nil {
			tx.Rollback()
			return rep, fmt.Errorf("写入 finance_assets 失败（%s）: %w", a.Name, err)
		}
		rep.Migrated++
	}
	if err := tx.Commit().Error; err != nil {
		return rep, err
	}
	return rep, nil
}

func openDB() (*gorm.DB, error) {
	cfg := config.LoadConfig()
	dsn := cfg.Database.GetDSN()
	var dialector gorm.Dialector
	if cfg.Database.Type == "sqlite" {
		dialector = sqlite.Open(dsn)
	} else {
		dialector = postgres.Open(dsn)
	}
	return gorm.Open(dialector, &gorm.Config{Logger: logger.Default.LogMode(logger.Warn)})
}

func main() {
	apply := flag.Bool("apply", false, "真正写入 finance_assets（不加则仅预演统计）")
	flag.Parse()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	db, err := openDB()
	if err != nil {
		slog.Error("连接数据库失败", "err", err)
		os.Exit(1)
	}
	rep, err := migrateLegacyItems(db, *apply)
	if err != nil {
		slog.Error("迁移失败", "err", err)
		os.Exit(1)
	}
	if rep.Source == 0 {
		slog.Info("未发现旧 items 表或无数据，无需迁移")
		return
	}
	if !*apply {
		slog.Info("预演完成（未写入；加 -apply 执行）",
			"source", rep.Source, "alreadyMigrated", rep.AlreadyMigrated,
			"skippedEmpty", rep.SkippedEmpty, "planned", rep.Planned, "samples", rep.samples)
		return
	}
	slog.Info("迁移完成",
		"source", rep.Source, "alreadyMigrated", rep.AlreadyMigrated,
		"skippedEmpty", rep.SkippedEmpty, "migrated", rep.Migrated)
}
