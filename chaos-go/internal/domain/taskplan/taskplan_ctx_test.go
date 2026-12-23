package taskplan

import (
	"context"
	"testing"

	"chaos-go/internal/framework/testutil"
)

func TestTaskplanRepositoryHonorsCanceledContext(t *testing.T) {
	testutil.NewTestDB(t, &TaskPlan{}, &Task{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := FindActiveTaskPlan(ctx, 1); err == nil {
		t.Fatalf("已取消的 ctx 应使查询返回错误")
	}
	if err := CreateTaskPlanRow(ctx, &TaskPlan{Name: "x", Status: TaskPlanStatusCreated, PlanType: TaskPlanTypeTodo}); err == nil {
		t.Fatalf("已取消的 ctx 应使写入返回错误")
	}

	// 正常 ctx 可读写，证明转换未破坏既有行为
	ok := context.Background()
	plan := &TaskPlan{Name: "ok-plan", Status: TaskPlanStatusCreated, PlanType: TaskPlanTypeTodo}
	if err := CreateTaskPlanRow(ok, plan); err != nil {
		t.Fatalf("CreateTaskPlanRow: %v", err)
	}
	got, err := FindActiveTaskPlan(ok, plan.ID)
	if err != nil || got.Name != "ok-plan" {
		t.Fatalf("FindActiveTaskPlan: %+v err=%v", got, err)
	}

	// 取消后依赖查询的 service 也返回错误而不是静默成功
	if _, err := StartPlan(ctx, plan.ID); err == nil {
		t.Fatalf("StartPlan 使用已取消 ctx 应返回错误")
	}
}
