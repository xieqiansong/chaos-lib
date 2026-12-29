# taskplan 分域适配（工作 / 学习）

> **已归档（2026-12-29）**：taskplan 前后端均已下线删除，能力由 `taskflow` 承接（见 `docs/taskflow.md`）。
> 本文保留为历史设计记录；旧表 `task_plans` / `tasks` 只读归档。

taskplan 是执行态任务的唯一入口。通过 `domain` 字段在同一张计划树里适配不同业务语义，不拆表、不另建调度源。

## 分域字段

| 字段 | 适用分域 | 说明 |
|---|---|---|
| `domain` | 全部 | `general`（默认）/ `work` / `learning`；子计划未显式传时继承父计划 |
| `workflowState` | work / learning | 业务状态，与 `Status` 执行生命周期正交 |
| `priorityLevel` | work | `P0`–`P3`，同步映射数值 `priority`（9 / 7 / 5 / 3） |
| `dueAt` | 全部（主要 work） | 期望完成时间；todo 首任务 deadline 跟随，更新时同步活跃任务 deadline |
| `mastery` | learning | 掌握度 0–5，只能通过 `updateMastery` 人工确认写入 |
| `meta` | work / learning | 域特有结构化属性，JSON 对象按字段合并（空值不修改） |

### 工作八态（workflowState）

`inbox`（收件箱）/ `this_week`（本周待办）/ `developing`（开发中）/ `pending_deploy`（待上线）/
`waiting_frontend`（等待前端）/ `waiting_test`（等待测试）/ `waiting_other`（等待他人）/ `done`（已完成）

- 默认 `inbox`；`inbox` 同步 `created`，其余非终态同步 `started`，`done` 同步 `completed` 并完成活跃任务。
- `meta` 可放：`sourceType`、`nextAction`、`blocker`、`workload`、`archiveRef`、`proposedAt`、`boardNote`、`dueText`。

### 学习四态（workflowState）

`queued`（待学）/ `practicing`（练习中）/ `reviewing`（复习中）/ `mastered`（已掌握）

- 默认 `queued`；`practicing`/`reviewing` 同步 `started`，`mastered` 同步 `completed`。
- `meta` 可放：`topic`、`questionRef`、`answerRef`、`analysisRef`、`masteryNote`、`reviewIntervalsDays`、`confirmedAt`。
- 掌握度 0–5 不随创建/普通修改开放；`POST /api/v1/task-plans/updateMastery` 要求 `confirm=true` 且提供
  `analysisRef` 或 `reason`，写入 `mastered` 前仍需用户确认。FSRS rating（1–4）与掌握度相互独立，评分不会自动改写掌握度。

## 接口变化

- `POST /task-plans/create` / `update`：新增 `domain`、`workflowState`、`priorityLevel`、`dueAt`、`meta` 字段。
- `POST /task-plans/list?domain=work`：新增按分域过滤。
- `POST /task-plans/tasks/pending`：新增 query 过滤 `domain`、`workflowState`、`priorityLevel`、`masteryMin`、`masteryMax`；
  返回项带 `Domain`、`WorkflowState`、`PriorityLevel`、`DueAt`、`Mastery`、`Meta`（已解析对象）。
- `POST /task-plans/updateMastery`：学习掌握度人工确认写入。
- MCP `chaos-taskplan` 的 `plan_create` / `plan_update` / `plan_list` / `pending_tasks` 同步支持上述参数，
  新增 `learning_mastery_update` 工具（`confirm` 默认 `false`）。

## 隐私约束

chaos-lib 是公开仓库：任务 DB / 前端只放脱敏摘要与相对引用；人名、公司、未脱敏细节留在私有知识库，用
`link` / `meta` 引用关联。不要把私有内容提交进本仓库。

## 数据库迁移

`chaos_postgres_update.sql` 末尾已追加 `task_plans` 的 `domain`、`workflow_state`、`priority_level`、`due_at`、
`mastery`、`meta` 列与索引（`IF NOT EXISTS`，幂等）。

> AI生成
