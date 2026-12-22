package items

import (
	"errors"
	"time"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

var (
	ErrItemNotFound     = errors.New("items: 物品不存在")
	ErrCategoryNotFound = errors.New("items: 分类不存在")
	ErrLocationNotFound = errors.New("items: 位置不存在")
	ErrAssemblyNotFound = errors.New("items: 装配关系不存在")
	ErrSelfAssembly     = errors.New("items: 配件不能与主机相同")
	ErrInsufficient     = errors.New("items: 库存不足")
	ErrDBUnavailable    = errors.New("items: 数据库不可用")
)

func db() (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g, nil
}

func WithinTx(fn func(tx *gorm.DB) error) error {
	d, err := db()
	if err != nil {
		return err
	}
	return d.Transaction(fn)
}

func GetItem(tx *gorm.DB, id int) (*Item, error) {
	var it Item
	if err := tx.First(&it, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrItemNotFound
		}
		return nil, err
	}
	return &it, nil
}

func UpdateItemFields(tx *gorm.DB, id int, fields map[string]any) error {
	return tx.Model(&Item{}).Where("id = ?", id).Updates(fields).Error
}

func CreateItem(tx *gorm.DB, it *Item) error            { return tx.Create(it).Error }
func CreateRecord(tx *gorm.DB, r *ItemRecord) error     { return tx.Create(r).Error }
func CreateAssembly(tx *gorm.DB, a *ItemAssembly) error { return tx.Create(a).Error }

func CurrentAssembly(tx *gorm.DB, componentID int, hostID *int) (*ItemAssembly, error) {
	var a ItemAssembly
	q := tx.Where("component_id = ? AND removed_at IS NULL", componentID)
	if hostID != nil {
		q = q.Where("host_id = ?", *hostID)
	}
	if err := q.First(&a).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAssemblyNotFound
		}
		return nil, err
	}
	return &a, nil
}

func CurrentAssembliesByHost(tx *gorm.DB, hostID int) ([]ItemAssembly, error) {
	var list []ItemAssembly
	if err := tx.Where("host_id = ? AND removed_at IS NULL", hostID).Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

type ComponentView struct {
	ComponentID int
	Name        string
	Brand       *string
	Model       *string
	Spec        *string
	SerialNo    *string
	Slot        *string
	Quantity    float64
	InstalledAt time.Time
}

func HostConfig(hostID int) ([]ComponentView, error) {
	d, err := db()
	if err != nil {
		return nil, err
	}
	var rows []ComponentView
	if err := d.Model(&ItemAssembly{}).
		Select("item_assembly.component_id, i.name, i.brand, i.model, i.spec, i.serial_no, item_assembly.slot, item_assembly.quantity, item_assembly.installed_at").
		Joins("JOIN item i ON i.id = item_assembly.component_id").
		Where("item_assembly.host_id = ? AND item_assembly.removed_at IS NULL AND i.is_deleted = 0", hostID).
		Order("item_assembly.slot").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

type AssemblyHistory struct {
	HostID      int
	HostName    string
	Slot        *string
	InstalledAt time.Time
	RemovedAt   *time.Time
	State       string
}

func ComponentHistory(componentID int) ([]AssemblyHistory, error) {
	d, err := db()
	if err != nil {
		return nil, err
	}
	var rows []AssemblyHistory
	sql := `SELECT a.host_id, h.name AS host_name, a.slot, a.installed_at, a.removed_at,
		CASE WHEN a.removed_at IS NULL THEN '在位' ELSE '已拆' END AS state
		FROM item_assembly a JOIN item h ON h.id = a.host_id
		WHERE a.component_id = ? AND h.is_deleted = 0
		ORDER BY a.installed_at DESC`
	if err := d.Raw(sql, componentID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

type CategoryStat struct {
	CategoryID   int
	CategoryName *string
	Count        int
	TotalValue   float64
}

func CategoryStats() ([]CategoryStat, error) {
	d, err := db()
	if err != nil {
		return nil, err
	}
	var rows []CategoryStat
	if err := d.Model(&Item{}).
		Select("i.category_id, d.label AS category_name, COUNT(*) AS count, COALESCE(SUM(i.purchase_price * i.quantity), 0) AS total_value").
		Joins("LEFT JOIN dict_data d ON d.id = i.category_id AND d.type_code = ? AND d.is_deleted = 0", "item_category").
		Where("i.is_deleted = 0 AND i.status <> ?", StatusDisposed).
		Group("i.category_id, d.label").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func LowStock() ([]Item, error) {
	d, err := db()
	if err != nil {
		return nil, err
	}
	var list []Item
	if err := d.Where("item_type = ? AND is_deleted = 0 AND min_quantity IS NOT NULL AND quantity <= min_quantity", ItemTypeConsumable).
		Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func WarrantySoon(days int) ([]Item, error) {
	d, err := db()
	if err != nil {
		return nil, err
	}
	today := time.Now()
	until := today.AddDate(0, 0, days)
	var list []Item
	if err := d.Where("is_deleted = 0 AND warranty_end IS NOT NULL AND warranty_end >= ? AND warranty_end <= ?", today, until).
		Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

type ReplenishCycle struct {
	ItemID          int
	ItemName        string
	Cycles          int
	AvgCycleDays    float64
	LastBuy         time.Time
	NextBuyEstimate *time.Time
}

func ReplenishForecast() ([]ReplenishCycle, error) {
	d, err := db()
	if err != nil {
		return nil, err
	}
	var recs []ItemRecord
	if err := d.Where("record_type = ? AND is_deleted = 0", RecordReplenish).
		Order("item_id, record_date").Find(&recs).Error; err != nil {
		return nil, err
	}
	type acc struct{ dates []time.Time }
	m := map[int]*acc{}
	order := []int{}
	for _, r := range recs {
		a, ok := m[r.ItemID]
		if !ok {
			a = &acc{}
			m[r.ItemID] = a
			order = append(order, r.ItemID)
		}
		a.dates = append(a.dates, r.RecordDate)
	}
	out := make([]ReplenishCycle, 0, len(order))
	for _, id := range order {
		a := m[id]
		if len(a.dates) < 2 {
			continue
		}
		var sum float64
		n := 0
		for i := 1; i < len(a.dates); i++ {
			sum += a.dates[i].Sub(a.dates[i-1]).Hours() / 24
			n++
		}
		avg := sum / float64(n)
		last := a.dates[len(a.dates)-1]
		next := last.AddDate(0, 0, int(avg))
		out = append(out, ReplenishCycle{
			ItemID:          id,
			Cycles:          n,
			AvgCycleDays:    avg,
			LastBuy:         last,
			NextBuyEstimate: &next,
		})
	}
	if len(out) > 0 {
		ids := make([]int, 0, len(out))
		for _, o := range out {
			ids = append(ids, o.ItemID)
		}
		var rows []Item
		if err := d.Where("id IN ?", ids).Find(&rows).Error; err != nil {
			return nil, err
		}
		nameMap := make(map[int]string, len(rows))
		for _, it := range rows {
			nameMap[it.ID] = it.Name
		}
		for i := range out {
			out[i].ItemName = nameMap[out[i].ItemID]
		}
	}
	return out, nil
}
