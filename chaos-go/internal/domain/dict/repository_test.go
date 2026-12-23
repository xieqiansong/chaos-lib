package dict

import (
	"context"
	"errors"
	"testing"

	"chaos-go/internal/framework/testutil"
)

func TestDictTypeRepositoryWithSQLiteMemoryDB(t *testing.T) {
	db := testutil.NewTestDB(t, &DictType{})

	row := &DictType{Name: "来源", Code: "source"}
	if err := db.Create(row).Error; err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := FindDictTypeByID(context.Background(), row.ID)
	if err != nil {
		t.Fatalf("FindDictTypeByID: %v", err)
	}
	if got.Code != "source" || got.Name != "来源" {
		t.Fatalf("unexpected row: %+v", got)
	}

	if _, err := FindDictTypeByID(context.Background(), row.ID+9999); !errors.Is(err, ErrDictTypeNotFound) {
		t.Fatalf("不存在的记录应返回 ErrDictTypeNotFound，得到 %v", err)
	}
}
