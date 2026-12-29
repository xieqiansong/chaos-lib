# taskflow 新一代任务管理

taskflow 是 taskplan 的重写模块，**平行运行、单向迁移、验证后旧模块下线**。
后端 `internal/domain/taskflow`，前端 `src/plugins/taskflow`，表前缀 `tf_`。

## 概念分层

```
tf_projects(容器树) ──< tf_tasks(工作项) ──1:1── tf_schedules(排期策略)
                              │  │                      │ 生成
                              │  └──1:1── tf_cards(FSRS记忆卡，仅 fsrs)
                              └──< tf_occurrences(执行实例) ──> outcome(JSON)
所有变更 ──> tf_events(append-only 活动日志)
```

| 概念 | 定义 | 旧模块对应 |
|---|---|---|
| Project | 纯容器（分组/项目），不承载执行语义 | task_plans 的非叶子节点 |
| Task | 工作项：标题/类型/优先级/期望完成/业务状态 | task_plans 的叶子节点 |
| Schedule | 排期策略（manual/cron/interval/fsrs）+ 参数 | plan_type + cron_expr + interval_* |
| Occurrence | 一次执行实例：scheduled_at 语义唯一 | tasks 表 |
| Card | FSRS 记忆卡，全量持久化（含 Due/ElapsedDays/ScheduledDays） | task_plans.fsrs_*（旧实现丢步数） |
| Event | 活动日志，统计/审计/streak 均由此派生 | 无（旧靠时间戳隐式跟踪） |

## 类型系统（三根正交轴）

类型 = 排期默认值 × 业务工作流 × 完成载荷，注册表在 `types.go`，核心服务只认注册表。
新增类型只需 `RegisterType` 一行；前端通过 `POST /taskflow/types/list` 拿元数据渲染，零改动。

| kind | 排期 | 工作流 | 完成载荷 | 一次性 |
|---|---|---|---|---|
| todo | manual | 无 | 无 | 是 |
| work | manual | 工作八态 | note（可选） | 是 |
| card | fsrs | 学习四态 | rating(必填)+answer+ai | 否 |
| reading | interval | 无 | 无 | 否 |
| habit | cron | 无 | note（可选） | 否 |
| report | cron | 无 | note(必填) | 否 |

## 状态机（三层，单向投影）

- **Occurrence**：`scheduled → in_progress → done / cancelled / skipped`。
  「待办/今日/逾期」是查询视图（scheduled_at ≤ now、deadline < now），不落状态。
- **Task 生命周期**：`created(未开启) / active / paused / completed / cancelled` + archived 标志。
  创建默认 created：不排期、不进待办；`startNow=true` 创建即开启，或 `tasks/start` 显式开启。
  一次性类型实例完成 ⇒ 任务完成；重复类型显式结束才 completed。挂起只有 paused 一种。
- **Workflow（业务看板）**：按类型 transition 表显式流转（`tasks/transition`），
  终态 ⇒ 任务完成（单向）；任务完成 ⇒ 工作流终态（单向）。两条投影集中在
  `completeTaskInternal` / `TransitionTask`，不做双向 sync。

## 调度引擎

- 策略接口 `ScheduleStrategy.Next(ctx, task, sched, now, last)`：
  last=nil 为巡检/首次；last≠nil 为完成链路（fsrs 据此评分更新卡）。
- 唯一巡检任务（每分钟，`plugin.go`）：给缺未来实例的活跃任务按 lookahead 补实例，
  基准时间 = max(now, 最近实例排期)，(task_id, scheduled_at) 代码级幂等。
- `miss_policy`：skip=自动跳过今天之前的未做实例；catch_up=保留为逾期（默认）。
- 完成链路唯一入口 `CompleteOccurrence`：校验载荷 → 落实例 → 策略排下一次 →
  一次性投影 → 事件。复习/打卡/汇报只是不同载荷。

## API（POST /api/v1/taskflow/*）

DTO 统一 camelCase（请求响应一致，无 map[string]any）。

- `types/list`：类型元数据（工作流/载荷/排期默认值）
- `projects/{list,tree,get,create,update,delete}`
- `tasks/{list,get,create,update,delete,transition,pause,resume,complete,cancel,archive,getRaw,updateMastery,events}`
- `occurrences/{pending,upcoming,list,start,complete,postpone,batchPostpone,cancel,skip}`
- `stats/{daily,active,contribution}`
- `review/score`：AI 回忆评分（提示词沿用旧模块打磨版本）
- `migrate/{preview,run}`：旧数据迁移

## 迁移（migrate/preview → migrate/run）

- 幂等键 `legacy_ref`（project:<id> / plan:<id>），可重跑；支持 domain / rootPlanId 分批、dryRun。
- 映射：有子节点 → 项目（自身有执行语义时其下合成任务）；叶子 → 任务；
  interval→card、revisit→reading、cron→habit(work→report)、todo→work/todo。
- 旧 tasks → occurrences：started_at→scheduled_at，remark JSON→outcome。
- **迁移后旧计划置 is_suspended**，旧巡检停止生成，避免双调度。
- 迁移工具不 import 旧模块（独立读模型直查旧表），旧模块下线后仍可运行。

## 保留的旧规则

- 掌握度 0–5 仅 card 类型，`updateMastery` 必须 confirm=true + 依据（analysisRef/reason）。
- FSRS rating（1–4）与掌握度相互独立，评分不自动改写掌握度。
- 公开仓库只放脱敏摘要与相对引用，私有内容用 link/rawLink 关联。

## 前端视图

- **今日待办**（/taskflow/today）：待做/未来两视图，完成弹窗由元数据驱动，card 带原文+AI 评分。
- **任务**（/taskflow/tasks）：项目树 + 任务列表，流转下拉来自 transitions，详情含统计与活动日志。
- **任务统计**（/taskflow/stats）：完成趋势/排期负载/贡献榜（复用 DailyStatsChart/ActiveStatsChart）。

## 旧模块下线状态

- **前端已下线**：taskplan 插件目录、TaskPlanForm、taskPlansStore 已删除；
  旧地址 /taskPlan、/pendingTask、/task 重定向到 taskflow 对应页；
  dashboard / MobileBoard / 页头角标 / 中心面板（预览+复习）全部改接 taskflow 端点。
- **后端已删除**：taskplan 包整体移除（用户确认不使用外部 MCP chaos-taskplan，兼容约束解除）；
  `/system-jobs/sweep` 改触发 taskflow.Sweep；cmd/migrate 不再复制旧表；旧表 task_plans/tasks 只读归档保留。
- 统计口径：stats/active 为每日待办负载（scheduled/in_progress），与旧 activeStats 一致。

> AI生成