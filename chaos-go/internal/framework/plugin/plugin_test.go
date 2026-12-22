package plugin

import (
	"errors"
	"testing"

	"chaos-go/internal/framework/scheduler"
	"chaos-go/internal/framework/web"
)

func resetRegs(t *testing.T) {
	old := regs
	regs = nil
	t.Cleanup(func() { regs = old })
}

func TestRegisterPanics(t *testing.T) {
	resetRegs(t)
	assertPanics(t, func() { Register(Registration{Meta: Meta{ID: ""}}) })
	Register(Registration{Meta: Meta{ID: "a"}})
	assertPanics(t, func() { Register(Registration{Meta: Meta{ID: "a"}}) })
	if len(All()) != 1 {
		t.Fatalf("All 数量不正确")
	}
}

func TestBuildOrderAndErrors(t *testing.T) {
	resetRegs(t)
	Register(Registration{Meta: Meta{ID: "app", Dependencies: []string{"base"}}})
	Register(Registration{Meta: Meta{ID: "base"}})
	Register(Registration{Meta: Meta{ID: "off", Disabled: true, Dependencies: []string{"missing"}}})

	ordered, err := Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(ordered) != 2 || ordered[0].Meta.ID != "base" || ordered[1].Meta.ID != "app" {
		t.Fatalf("拓扑顺序不正确: %+v", ordered)
	}

	resetRegs(t)
	Register(Registration{Meta: Meta{ID: "x", Dependencies: []string{"nope"}}})
	if _, err := Build(); err == nil {
		t.Fatalf("缺失依赖应报错")
	}

	resetRegs(t)
	Register(Registration{Meta: Meta{ID: "a", Dependencies: []string{"b"}}})
	Register(Registration{Meta: Meta{ID: "b", Dependencies: []string{"a"}}})
	if _, err := Build(); err == nil {
		t.Fatalf("循环依赖应报错")
	}
}

func TestModelsTasksMountAndLifecycle(t *testing.T) {
	resetRegs(t)
	var order []string
	Register(Registration{
		Meta:   Meta{ID: "a"},
		Models: []any{1, 2},
		Tasks:  []scheduler.TaskSpec{{Name: "t1"}},
		Start:  func() error { order = append(order, "start-a"); return nil },
		Stop:   func() error { order = append(order, "stop-a"); return nil },
	})
	Register(Registration{
		Meta:           Meta{ID: "b"},
		Models:         []any{3},
		RegisterRoutes: func(rg *web.RouterGroup) { rg.GET("/from-b", func(c *web.Context) { c.Status(200) }) },
		Start:          func() error { order = append(order, "start-b"); return errors.New("boom") },
		Stop:           func() error { order = append(order, "stop-b"); return nil },
	})
	Register(Registration{Meta: Meta{ID: "disabled", Disabled: true}, RegisterRoutes: func(rg *web.RouterGroup) { rg.GET("/disabled", nil) }})

	rs := All()
	if models := ModelsOf(rs); len(models) != 3 {
		t.Fatalf("ModelsOf len = %d, want 3", len(models))
	}
	if tasks := TasksOf(rs); len(tasks) != 1 || tasks[0].Name != "t1" {
		t.Fatalf("TasksOf 不正确: %+v", tasks)
	}

	r := web.NewRouter()
	MountAll(r.Group("/api"))
	if err := StartAll(rs); err == nil {
		t.Fatalf("StartAll 应传播启动错误")
	}
	if len(order) != 2 || order[1] != "start-b" {
		t.Fatalf("StartAll 顺序不正确: %v", order)
	}
	order = nil
	if err := StopAll(rs); err != nil {
		t.Fatalf("StopAll: %v", err)
	}
	if len(order) != 2 || order[0] != "stop-b" || order[1] != "stop-a" {
		t.Fatalf("StopAll 应逆序停止: %v", order)
	}
}

func assertPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("应 panic")
		}
	}()
	fn()
}
