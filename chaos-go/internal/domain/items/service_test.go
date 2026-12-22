package items

import (
	"errors"
	"testing"

	"chaos-go/internal/framework/testutil"
)

func floatPtr(v float64) *float64 { return &v }

func TestItemsServiceCoreOperations(t *testing.T) {
	db := testutil.NewTestDB(t, &Category{}, &Location{}, &Item{}, &ItemRecord{}, &ItemAssembly{})

	// 购入
	item, err := Purchase(PurchaseRequest{
		Item: Item{Name: "线材", Quantity: 10, Unit: "米", ItemType: ItemTypeConsumable, PurchasePrice: floatPtr(5)},
	})
	if err != nil || item.ID == 0 || item.Quantity != 10 {
		t.Fatalf("Purchase: %+v err=%v", item, err)
	}
	var recCount int64
	db.Model(&ItemRecord{}).Where("item_id = ?", item.ID).Count(&recCount)
	if recCount != 1 {
		t.Fatalf("购入应写入 1 条记录，实际 %d", recCount)
	}

	// 消耗与库存不足
	after, err := Consume(ConsumeRequest{ItemID: item.ID, Qty: 3})
	if err != nil || after.Quantity != 7 {
		t.Fatalf("Consume: %+v err=%v", after, err)
	}
	if _, err := Consume(ConsumeRequest{ItemID: item.ID, Qty: 100}); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("库存不足应返回 ErrInsufficient: %v", err)
	}

	// 补货（默认先消耗旧库存）
	consumeOld := true
	after, err = Replenish(ReplenishRequest{ItemID: item.ID, Qty: 20, ConsumeOld: &consumeOld})
	if err != nil || after.Quantity != 20 || after.LastReplenishQty == nil || *after.LastReplenishQty != 20 {
		t.Fatalf("Replenish: %+v err=%v", after, err)
	}

	// 盘点
	after, err = Inventory(InventoryRequest{ItemID: item.ID, ActualQty: 15})
	if err != nil || after.Quantity != 15 {
		t.Fatalf("Inventory: %+v err=%v", after, err)
	}

	// 借出 / 归还
	if err := Lend(IDRequest{ItemID: item.ID}); err != nil {
		t.Fatalf("Lend: %v", err)
	}
	if got, _ := GetItem(db, item.ID); got.Status != StatusLent {
		t.Fatalf("借出后状态应为 lent，得到 %q", got.Status)
	}
	if err := ReturnItem(IDRequest{ItemID: item.ID}); err != nil {
		t.Fatalf("ReturnItem: %v", err)
	}
	if got, _ := GetItem(db, item.ID); got.Status != StatusInUse {
		t.Fatalf("归还后状态应为 in_use，得到 %q", got.Status)
	}

	// 维修 / 报废
	if err := Repair(RepairRequest{ItemID: item.ID, Amount: floatPtr(12)}); err != nil {
		t.Fatalf("Repair: %v", err)
	}
	if err := Dispose(IDRequest{ItemID: item.ID}); err != nil {
		t.Fatalf("Dispose: %v", err)
	}
	if got, _ := GetItem(db, item.ID); got.Status != StatusDisposed {
		t.Fatalf("报废后状态应为 disposed，得到 %q", got.Status)
	}

	// 装配 / 拆卸
	host, err := Purchase(PurchaseRequest{Item: Item{Name: "主机", Quantity: 1, ItemType: ItemTypeDurable}})
	if err != nil {
		t.Fatalf("Purchase host: %v", err)
	}
	comp, err := Purchase(PurchaseRequest{Item: Item{Name: "内存条", Quantity: 2, ItemType: ItemTypeDurable}})
	if err != nil {
		t.Fatalf("Purchase comp: %v", err)
	}
	if err := Install(InstallRequest{HostID: host.ID, ComponentID: comp.ID, Qty: 1}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	views, err := HostConfig(host.ID)
	if err != nil || len(views) != 1 {
		t.Fatalf("HostConfig: %+v err=%v", views, err)
	}
	if err := Remove(RemoveRequest{ComponentID: comp.ID, HostID: &host.ID}); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	views, _ = HostConfig(host.ID)
	if len(views) != 0 {
		t.Fatalf("拆卸后 HostConfig 应为空: %+v", views)
	}
	if err := Install(InstallRequest{HostID: host.ID, ComponentID: host.ID}); !errors.Is(err, ErrSelfAssembly) {
		t.Fatalf("自装配应返回 ErrSelfAssembly: %v", err)
	}
}
