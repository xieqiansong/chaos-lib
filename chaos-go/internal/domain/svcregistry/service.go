package svcregistry

import (
	"errors"
	"fmt"
)

var (
	ErrDBUnavailable = errors.New("svcregistry: database unavailable")
	ErrNotFound      = errors.New("svcregistry: service not found")
)

// OnServiceChanged 是 service 发生变更后触发的回调。
// 参数 action 为 "create" / "update" / "delete"，row 为变更后的最新状态（delete 时为删除前记录的快照）。
// 该回调默认空实现，由 platform 层注入（如 svcpush）。
var OnServiceChanged func(row *ServiceRegistry, action string)

func ValidateForCreate(row *ServiceRegistry) error {
	if err := row.ValidateFields(); err != nil {
		return err
	}
	if err := row.ValidateExposeMode(); err != nil {
		return err
	}
	exists, err := KeyExists(row.ServiceKey, 0)
	if err != nil {
		return fmt.Errorf("校验 service_key 失败: %v", err)
	}
	if exists {
		return ErrServiceKeyExists
	}
	// 软删除行仍占用 service_key 唯一索引，同名重建前先清除回收站旧记录
	if err := PurgeDeletedByKey(row.ServiceKey, 0); err != nil {
		return fmt.Errorf("清理同名软删除记录失败: %v", err)
	}
	return nil
}

func ValidateForUpdate(row *ServiceRegistry) error {
	// crud 的 BeforeUpdate 在应用 patch 之前执行，拿到的是旧行。
	// 因此这里只做字段格式校验，不做 remote/exposure_node 这类“更新后状态”的约束，
	// 否则存量数据在补全新字段前会永远无法保存。
	if err := row.ValidateFields(); err != nil {
		return err
	}
	exists, err := KeyExists(row.ServiceKey, row.ID)
	if err != nil {
		return fmt.Errorf("校验 service_key 失败: %v", err)
	}
	if exists {
		return ErrServiceKeyExists
	}
	// 改名命中软删除记录的 service_key 时同样先清理，避免唯一约束冲突
	if err := PurgeDeletedByKey(row.ServiceKey, row.ID); err != nil {
		return fmt.Errorf("清理同名软删除记录失败: %v", err)
	}
	return nil
}

func AfterCreate(row *ServiceRegistry) error {
	if OnServiceChanged != nil {
		OnServiceChanged(row, "create")
	}
	return nil
}

func AfterUpdate(row *ServiceRegistry) error {
	if OnServiceChanged != nil {
		OnServiceChanged(row, "update")
	}
	return nil
}

func AfterDelete(row *ServiceRegistry) error {
	if OnServiceChanged != nil {
		// 用一个 status=0 的快照表示已删除
		snapshot := *row
		snapshot.Status = 0
		OnServiceChanged(&snapshot, "delete")
	}
	return nil
}
