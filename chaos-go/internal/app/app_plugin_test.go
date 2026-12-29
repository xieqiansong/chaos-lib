package app

import (
	"testing"

	"chaos-go/internal/framework/plugin"
)

// TestPluginBuildSucceeds 启动期依赖校验回归：所有插件（经本包 blank import 拉起 init）
// 的 Dependencies 必须指向已注册插件，且无循环依赖。
// 曾在删除 taskplan 时漏改 systemjob 的 Dependencies 导致启动失败，单测此前未覆盖 plugin.Build。
func TestPluginBuildSucceeds(t *testing.T) {
	regs, err := plugin.Build()
	if err != nil {
		t.Fatalf("插件依赖校验失败: %v", err)
	}
	if len(regs) == 0 {
		t.Fatal("插件注册表为空")
	}
	ids := map[string]bool{}
	for _, r := range regs {
		ids[r.Meta.ID] = true
	}
	for _, want := range []string{"taskflow", "systemjob", "cronjob", "portfwd"} {
		if !ids[want] {
			t.Fatalf("关键插件未注册: %s", want)
		}
	}
	if ids["taskplan"] {
		t.Fatal("taskplan 已下线，不应再注册")
	}
}