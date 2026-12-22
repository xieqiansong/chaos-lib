package datacache

import (
	"testing"

	"chaos-go/internal/framework/testutil"
)

func TestDataCacheSetGetRoundTrip(t *testing.T) {
	testutil.NewTestDB(t, &DataCache{})

	if err := Set("cat", "key", []byte("v1"), "text", "none", nil); err != nil {
		t.Fatalf("Set: %v", err)
	}
	row, err := Get("cat", "key")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(row.Value) != "v1" || row.DataType != "text" || row.Compression != "none" || row.ValueLen != 2 || row.ValueMd5 == "" {
		t.Fatalf("缓存行字段不正确: %+v", row)
	}

	if err := Set("cat", "key", []byte("v2"), "", "", nil); err != nil {
		t.Fatalf("Set 2: %v", err)
	}
	latest, err := Get("cat", "key")
	if err != nil || string(latest.Value) != "v2" || latest.DataType != "text" {
		t.Fatalf("应返回最新版本: %+v err=%v", latest, err)
	}
}
