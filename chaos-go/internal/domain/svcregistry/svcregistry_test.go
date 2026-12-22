package svcregistry

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

func TestServiceRegistryValidation(t *testing.T) {
	base := func() *ServiceRegistry {
		return &ServiceRegistry{
			ServiceKey:   "my-service",
			UnifiedPort:  18080,
			ProviderNode: "node-a",
			InternalPort: 8080,
		}
	}

	row := base()
	if err := row.ValidateFields(); err != nil {
		t.Fatalf("合法字段不应报错: %v", err)
	}
	if row.ExposeMode != ExposeModeLocal || row.ServiceName != "my-service" || row.Status != 1 {
		t.Fatalf("默认值填充不正确: %+v", row)
	}

	for _, key := range []string{"", "bad key", "bad/key", "中文"} {
		r := base()
		r.ServiceKey = key
		if err := r.ValidateFields(); err == nil {
			t.Fatalf("service_key=%q 应校验失败", key)
		}
	}

	badPort := base()
	badPort.UnifiedPort = 70000
	if err := badPort.ValidateFields(); err == nil {
		t.Fatalf("非法 unified_port 应失败")
	}
	badInternal := base()
	badInternal.InternalPort = 0
	if err := badInternal.ValidateFields(); err == nil {
		t.Fatalf("非法 internal_port 应失败")
	}
	noProvider := base()
	noProvider.ProviderNode = "  "
	if err := noProvider.ValidateFields(); err == nil {
		t.Fatalf("空 provider_node 应失败")
	}
	remote := base()
	remote.ExposeMode = "remote"
	if err := remote.ValidateExposeMode(); err == nil {
		t.Fatalf("remote 缺 exposure_node 应失败")
	}
	remote.ExposureNode = "node-b"
	if err := remote.ValidateExposeMode(); err != nil {
		t.Fatalf("remote 带 exposure_node 应通过: %v", err)
	}
}

func TestServiceRegistryRepositoryAndHooks(t *testing.T) {
	testutil.NewTestDB(t, &ServiceRegistry{})

	var events []string
	oldHook := OnServiceChanged
	OnServiceChanged = func(row *ServiceRegistry, action string) {
		events = append(events, action+":"+row.ServiceKey)
	}
	defer func() { OnServiceChanged = oldHook }()

	row := &ServiceRegistry{
		ServiceKey: "svc-a", ServiceName: "服务A", UnifiedPort: 19001,
		ProviderNode: "node-a", InternalPort: 8001,
	}
	if err := ValidateForCreate(row); err != nil {
		t.Fatalf("ValidateForCreate: %v", err)
	}
	if err := Save(row); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := FindByKey("svc-a")
	if err != nil || got.ID != row.ID || got.ServiceName != "服务A" {
		t.Fatalf("FindByKey: %+v, %v", got, err)
	}
	if active, err := FindActive(); err != nil || len(active) != 1 {
		t.Fatalf("FindActive: %+v, %v", active, err)
	}
	if exists, err := KeyExists("svc-a", 0); err != nil || !exists {
		t.Fatalf("KeyExists 应为 true: %v, %v", exists, err)
	}
	if exists, _ := KeyExists("svc-a", row.ID); exists {
		t.Fatalf("excludeID 应排除自身")
	}
	if _, err := FindByKey("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("缺失应按 ErrNotFound 返回: %v", err)
	}

	if err := AfterCreate(row); err != nil {
		t.Fatalf("AfterCreate: %v", err)
	}
	if err := AfterUpdate(row); err != nil {
		t.Fatalf("AfterUpdate: %v", err)
	}
	if err := AfterDelete(row); err != nil {
		t.Fatalf("AfterDelete: %v", err)
	}
	if len(events) != 3 || events[0] != "create:svc-a" || events[1] != "update:svc-a" || events[2] != "delete:svc-a" {
		t.Fatalf("回调事件不正确: %+v", events)
	}

	// 软删后同名重建：清理回收站旧行
	if err := DeleteSoftForTest(row); err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	if err := PurgeDeletedByKey("svc-a", 0); err != nil {
		t.Fatalf("PurgeDeletedByKey: %v", err)
	}
	if err := ValidateForCreate(&ServiceRegistry{
		ServiceKey: "svc-a", UnifiedPort: 19001, ProviderNode: "node-a", InternalPort: 8001,
	}); err != nil {
		t.Fatalf("清理回收站后同名应可创建: %v", err)
	}
}

func DeleteSoftForTest(row *ServiceRegistry) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Delete(row).Error
}

type srEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func srCall(t *testing.T, h http.Handler, path string, data any) srEnvelope {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data, "meta": map[string]any{"page": 1, "pageSize": 10}})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out srEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	return out
}

func TestServiceRegistryHTTPContract(t *testing.T) {
	testutil.NewTestDB(t, &ServiceRegistry{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	out := srCall(t, r, "/api/v1/service-registries/create", map[string]any{
		"ServiceKey": "api-web", "ServiceName": "Web API", "UnifiedPort": 19010,
		"ProviderNode": "node-a", "InternalPort": 8000,
	})
	if out.Code != 0 {
		t.Fatalf("create 失败: %+v", out)
	}
	var row ServiceRegistryResponse
	if err := json.Unmarshal(out.Data, &row); err != nil {
		t.Fatalf("解析 create data: %v", err)
	}
	if row.ServiceKey != "api-web" || row.ExposeMode != ExposeModeLocal {
		t.Fatalf("create 返回不正确: %+v", row)
	}

	// 重复 key
	dup := srCall(t, r, "/api/v1/service-registries/create", map[string]any{
		"ServiceKey": "api-web", "UnifiedPort": 19011, "ProviderNode": "node-a", "InternalPort": 8000,
	})
	if dup.Code != 40001 || !strings.Contains(dup.Message, "service_key 已存在") {
		t.Fatalf("重复 key 应返回 40001: %+v", dup)
	}

	// 非法 service_key
	bad := srCall(t, r, "/api/v1/service-registries/create", map[string]any{
		"ServiceKey": "bad key", "UnifiedPort": 19011, "ProviderNode": "node-a", "InternalPort": 8000,
	})
	if bad.Code != 40001 {
		t.Fatalf("非法 key 应返回 40001: %+v", bad)
	}

	// remote 缺 exposure_node
	badRemote := srCall(t, r, "/api/v1/service-registries/create", map[string]any{
		"ServiceKey": "remote-svc", "UnifiedPort": 19012, "ProviderNode": "node-a", "InternalPort": 8000,
		"ExposeMode": "remote",
	})
	if badRemote.Code != 40001 || !strings.Contains(badRemote.Message, "exposure_node") {
		t.Fatalf("remote 缺 exposure_node 应被拒绝: %+v", badRemote)
	}

	// list
	listOut := srCall(t, r, "/api/v1/service-registries/list", map[string]any{})
	if listOut.Code != 0 {
		t.Fatalf("list 失败: %+v", listOut)
	}
	var page struct {
		List []ServiceRegistryResponse `json:"list"`
	}
	if err := json.Unmarshal(listOut.Data, &page); err != nil {
		t.Fatalf("解析 list: %v", err)
	}
	if len(page.List) != 1 || page.List[0].ServiceKey != "api-web" {
		t.Fatalf("list 不正确: %+v", page.List)
	}
}
