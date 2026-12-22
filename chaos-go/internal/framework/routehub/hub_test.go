package routehub

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/web"
)

func TestRegisterMountAndRegistered(t *testing.T) {
	old := modulesV1
	modulesV1 = nil
	defer func() { modulesV1 = old }()

	a := func(rg *web.RouterGroup) { rg.GET("/a", func(c *web.Context) { c.String(http.StatusOK, "a") }) }
	b := func(rg *web.RouterGroup) { rg.GET("/b", func(c *web.Context) { c.String(http.StatusOK, "b") }) }
	RegisterV1("mod-a", a)
	RegisterV1("mod-b", b)

	if names := Registered(); len(names) != 2 || names[0] != "mod-a" || names[1] != "mod-b" {
		t.Fatalf("Registered = %v", names)
	}
	r := web.NewRouter()
	names := MountAllV1(r.Group("/api"))
	if len(names) != 2 {
		t.Fatalf("MountAllV1 names = %v", names)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/a", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "a" {
		t.Fatalf("已挂载路由未生效: %d %q", rec.Code, rec.Body.String())
	}

	assertPanics(t, "重复登记", func() { RegisterV1("mod-a", a) })
	assertPanics(t, "nil 挂载函数", func() { RegisterV1("mod-c", nil) })
}

func assertPanics(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("%s 应 panic", name)
		}
	}()
	fn()
}
