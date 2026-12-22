# 后端重构前基线快照（chaos-go）

> 生成日期：2026-12-22｜用途：阶段 0（P0-3）基线冻结，后续每批重构对照。
> 生成方式：静态扫描 `chaos-go` 源码（排除 `.scratch/`、`.temp/`、`cmd/test/` 与测试文件）。路由清单按源码注册调用展开，`crud.RegisterActions` 的标准 action 已展开。

## 1. 工程基线

| 项 | 基线值 |
|---|---|
| `go build ./...` | 通过（已归档本地失效 `cmd/test`，见专题 P0-1） |
| `go vet ./...` | 通过（修复 `cmd/tcp_over_websockets/main.go` 的 IPv6 地址拼接告警） |
| `go test ./...` | 通过（全部包 `no test files`） |
| 后端 CI 工作流 | 已新增 `.github/workflows/backend-ci.yml`（build + vet + test） |
| Go 文件数（不含 cmd/test、.scratch） | 184 |
| 代码总行数（含空行） | 23507 |
| 代码非空行数 | 20960 |
| `internal/` 下测试文件 | 0 |
| 路由注册文件 | 35 |
| 路由条目（含 crud 展开） | 207 |

> CI 运行环境使用 `windows-latest`（与部署宿主一致；已验证 `GOOS=linux go build ./...` 也可通过）。

## 2. 路由清单（`/api/v1` 前缀）

### domain/captcha（4）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/captcha-server/captchaHostQuery` | QueryRuleHandler |
| POST | `/api/v1/captcha-server/captchaHostAdd` | AddRuleHandler |
| POST | `/api/v1/captcha-server/captchaHostDel` | DelRuleHandler |
| POST | `/api/v1/captcha-server/hello` | RecognizeHandler |

### domain/cronjob（11）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/cron-jobs/list` | (crud 通用) |
| POST | `/api/v1/cron-jobs/get` | (crud 通用) |
| POST | `/api/v1/cron-jobs/create` | (crud 通用) |
| POST | `/api/v1/cron-jobs/update` | (crud 通用) |
| POST | `/api/v1/cron-jobs/delete` | (crud 通用) |
| POST | `/api/v1/cron-jobs/batchCreate` | (crud 通用) |
| POST | `/api/v1/cron-jobs/batchDelete` | (crud 通用) |
| POST | `/api/v1/cron-jobs/run` | runV1 |
| POST | `/api/v1/cron-jobs/runs` | runsV1 |
| POST | `/api/v1/cron-jobs/preview` | previewV1 |
| POST | `/api/v1/cron-jobs/builtinList` | builtinListV1 |

### domain/dict（18）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/dict-types/list` | (crud 通用) |
| POST | `/api/v1/dict-types/get` | (crud 通用) |
| POST | `/api/v1/dict-types/create` | (crud 通用) |
| POST | `/api/v1/dict-types/update` | (crud 通用) |
| POST | `/api/v1/dict-types/delete` | (crud 通用) |
| POST | `/api/v1/dict-types/batchCreate` | (crud 通用) |
| POST | `/api/v1/dict-types/batchDelete` | (crud 通用) |
| POST | `/api/v1/dict-types/status` | (crud 通用) |
| POST | `/api/v1/dict-data/list` | (crud 通用) |
| POST | `/api/v1/dict-data/get` | (crud 通用) |
| POST | `/api/v1/dict-data/create` | (crud 通用) |
| POST | `/api/v1/dict-data/update` | (crud 通用) |
| POST | `/api/v1/dict-data/delete` | (crud 通用) |
| POST | `/api/v1/dict-data/batchCreate` | (crud 通用) |
| POST | `/api/v1/dict-data/batchDelete` | (crud 通用) |
| POST | `/api/v1/dict-data/status` | (crud 通用) |
| POST | `/api/v1/dict-data/tree` | treeAction |
| POST | `/api/v1/dict-data/options` | optionsAction |

### domain/envvar（5）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/env-variables/get` | func(...) |
| POST | `/api/v1/env-variables/patch` | func(...) |
| POST | `/api/v1/env-variables/put` | func(...) |
| POST | `/api/v1/env-variables/sync` | func(...) |
| POST | `/api/v1/env-variables/getSnapshot` | func(...) |

### domain/filelink（8）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/file-links/list` | (crud 通用) |
| POST | `/api/v1/file-links/get` | (crud 通用) |
| POST | `/api/v1/file-links/create` | (crud 通用) |
| POST | `/api/v1/file-links/update` | (crud 通用) |
| POST | `/api/v1/file-links/delete` | (crud 通用) |
| POST | `/api/v1/file-links/batchCreate` | (crud 通用) |
| POST | `/api/v1/file-links/batchDelete` | (crud 通用) |
| POST | `/api/v1/file-links/statusOf` | statusOfV1 |

### domain/items（37）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/item-records/list` | (crud 通用) |
| POST | `/api/v1/item-records/get` | (crud 通用) |
| POST | `/api/v1/item-records/create` | (crud 通用) |
| POST | `/api/v1/item-records/update` | (crud 通用) |
| POST | `/api/v1/item-records/delete` | (crud 通用) |
| POST | `/api/v1/item-records/batchCreate` | (crud 通用) |
| POST | `/api/v1/item-records/batchDelete` | (crud 通用) |
| POST | `/api/v1/item-assemblies/list` | (crud 通用) |
| POST | `/api/v1/item-assemblies/get` | (crud 通用) |
| POST | `/api/v1/item-assemblies/create` | (crud 通用) |
| POST | `/api/v1/item-assemblies/update` | (crud 通用) |
| POST | `/api/v1/item-assemblies/delete` | (crud 通用) |
| POST | `/api/v1/item-assemblies/batchCreate` | (crud 通用) |
| POST | `/api/v1/item-assemblies/batchDelete` | (crud 通用) |
| POST | `/api/v1/items/list` | (crud 通用) |
| POST | `/api/v1/items/get` | (crud 通用) |
| POST | `/api/v1/items/create` | (crud 通用) |
| POST | `/api/v1/items/update` | (crud 通用) |
| POST | `/api/v1/items/delete` | (crud 通用) |
| POST | `/api/v1/items/batchCreate` | (crud 通用) |
| POST | `/api/v1/items/batchDelete` | (crud 通用) |
| POST | `/api/v1/items/purchase` | purchaseAction |
| POST | `/api/v1/items/replenish` | replenishAction |
| POST | `/api/v1/items/consume` | consumeAction |
| POST | `/api/v1/items/install` | installAction |
| POST | `/api/v1/items/remove` | removeAction |
| POST | `/api/v1/items/lend` | lendAction |
| POST | `/api/v1/items/return` | returnAction |
| POST | `/api/v1/items/repair` | repairAction |
| POST | `/api/v1/items/dispose` | disposeAction |
| POST | `/api/v1/items/inventory` | inventoryAction |
| POST | `/api/v1/items/lowStock` | lowStockAction |
| POST | `/api/v1/items/warrantySoon` | warrantySoonAction |
| POST | `/api/v1/items/categoryStats` | categoryStatsAction |
| POST | `/api/v1/items/hostConfig` | hostConfigAction |
| POST | `/api/v1/items/componentHistory` | componentHistoryAction |
| POST | `/api/v1/items/replenishForecast` | replenishForecastAction |

### domain/portfwd（15）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/ssh-conns/list` | (crud 通用) |
| POST | `/api/v1/ssh-conns/get` | (crud 通用) |
| POST | `/api/v1/ssh-conns/create` | (crud 通用) |
| POST | `/api/v1/ssh-conns/update` | (crud 通用) |
| POST | `/api/v1/ssh-conns/delete` | (crud 通用) |
| POST | `/api/v1/ssh-conns/batchCreate` | (crud 通用) |
| POST | `/api/v1/ssh-conns/batchDelete` | (crud 通用) |
| POST | `/api/v1/ssh-conns/test` | testSshV1 |
| POST | `/api/v1/port-forwards/list` | (crud 通用) |
| POST | `/api/v1/port-forwards/get` | (crud 通用) |
| POST | `/api/v1/port-forwards/create` | (crud 通用) |
| POST | `/api/v1/port-forwards/update` | (crud 通用) |
| POST | `/api/v1/port-forwards/delete` | (crud 通用) |
| POST | `/api/v1/port-forwards/batchCreate` | (crud 通用) |
| POST | `/api/v1/port-forwards/batchDelete` | (crud 通用) |

### domain/project（16）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/project-groups/list` | (crud 通用) |
| POST | `/api/v1/project-groups/get` | (crud 通用) |
| POST | `/api/v1/project-groups/create` | (crud 通用) |
| POST | `/api/v1/project-groups/update` | (crud 通用) |
| POST | `/api/v1/project-groups/delete` | (crud 通用) |
| POST | `/api/v1/project-groups/batchCreate` | (crud 通用) |
| POST | `/api/v1/project-groups/batchDelete` | (crud 通用) |
| POST | `/api/v1/projects/list` | (crud 通用) |
| POST | `/api/v1/projects/get` | (crud 通用) |
| POST | `/api/v1/projects/create` | (crud 通用) |
| POST | `/api/v1/projects/update` | (crud 通用) |
| POST | `/api/v1/projects/delete` | (crud 通用) |
| POST | `/api/v1/projects/batchCreate` | (crud 通用) |
| POST | `/api/v1/projects/batchDelete` | (crud 通用) |
| POST | `/api/v1/projects/move` | projectMoveV1 |
| POST | `/api/v1/projects/access` | projectAccessV1 |

### domain/proxy（12）

| 方法 | 路径 | Handler |
|---|---|---|
| GET | `/api/v1/proxy/favicon/:host` | func(...) |
| POST | `/api/v1/proxy/browserHistories/list` | func(...) |
| POST | `/api/v1/proxy/browserHistories/save` | SaveBrowserHistory |
| POST | `/api/v1/proxy/browserHistories/saveVisits` | SaveBrowserHistoryVisits |
| POST | `/api/v1/proxy/bookmarks/getTree` | func(...) |
| POST | `/api/v1/proxy/bookmarks/frequent` | func(...) |
| POST | `/api/v1/proxy/bookmarks/stale` | func(...) |
| POST | `/api/v1/proxy/bookmarks/save` | SaveBookmarks |
| POST | `/api/v1/proxy/balance/deepseek` | GetDeepSeekBalance |
| POST | `/api/v1/proxy/weather` | func(...) |
| POST | `/api/v1/proxy/hostname` | GetHostname |
| POST | `/api/v1/proxy/favicon` | faviconV1 |

### domain/quickedit（8）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/quick-edits/list` | func(...) |
| POST | `/api/v1/quick-edits/create` | func(...) |
| POST | `/api/v1/quick-edits/delete` | func(...) |
| POST | `/api/v1/quick-edits/getContent` | func(...) |
| POST | `/api/v1/quick-edits/updateContent` | func(...) |
| POST | `/api/v1/quick-edits/listSnapshots` | func(...) |
| POST | `/api/v1/quick-edits/getSnapshot` | func(...) |
| POST | `/api/v1/quick-edits/restore` | func(...) |

### domain/sdk（7）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/sdks/list` | func(...) |
| POST | `/api/v1/sdks/get` | func(...) |
| POST | `/api/v1/sdks/switch` | func(...) |
| POST | `/api/v1/sdks/listSources` | func(...) |
| POST | `/api/v1/sdks/createSource` | func(...) |
| POST | `/api/v1/sdks/updateSource` | func(...) |
| POST | `/api/v1/sdks/deleteSource` | func(...) |

### domain/standarddata（8）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/standard-data/list` | (crud 通用) |
| POST | `/api/v1/standard-data/get` | (crud 通用) |
| POST | `/api/v1/standard-data/create` | (crud 通用) |
| POST | `/api/v1/standard-data/update` | (crud 通用) |
| POST | `/api/v1/standard-data/delete` | (crud 通用) |
| POST | `/api/v1/standard-data/batchCreate` | (crud 通用) |
| POST | `/api/v1/standard-data/batchDelete` | (crud 通用) |
| POST | `/api/v1/standard-data/status` | (crud 通用) |

### domain/svcregistry（7）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/service-registries/list` | (crud 通用) |
| POST | `/api/v1/service-registries/get` | (crud 通用) |
| POST | `/api/v1/service-registries/create` | (crud 通用) |
| POST | `/api/v1/service-registries/update` | (crud 通用) |
| POST | `/api/v1/service-registries/delete` | (crud 通用) |
| POST | `/api/v1/service-registries/batchCreate` | (crud 通用) |
| POST | `/api/v1/service-registries/batchDelete` | (crud 通用) |

### domain/systemjob（5）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/system-jobs/sweep` | func(...) |
| POST | `/api/v1/system-jobs/portForwardSelfHeal` | func(...) |
| POST | `/api/v1/system-jobs/stunRuleSync` | func(...) |
| POST | `/api/v1/system-jobs/stunPortForwardSync` | func(...) |
| POST | `/api/v1/system-jobs/purgeLogs` | func(...) |

### domain/taskplan（24）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/task-plans/get` | GetTaskPlan |
| POST | `/api/v1/task-plans/start` | StartTaskPlan |
| POST | `/api/v1/task-plans/complete` | CompleteTaskPlan |
| POST | `/api/v1/task-plans/archive` | ArchiveTaskPlan |
| POST | `/api/v1/task-plans/suspend` | SuspendTaskPlan |
| POST | `/api/v1/task-plans/resume` | ResumeTaskPlan |
| POST | `/api/v1/task-plans/delete` | func(...) |
| POST | `/api/v1/task-plans/listTasks` | ListPlanTasks |
| POST | `/api/v1/task-plans/getRaw` | GetTaskPlanRaw |
| POST | `/api/v1/task-plans/list` | func(...) |
| POST | `/api/v1/task-plans/tree` | func(...) |
| POST | `/api/v1/task-plans/tasks/pending` | func(...) |
| POST | `/api/v1/task-plans/tasks/dailyStats` | func(...) |
| POST | `/api/v1/task-plans/tasks/activeStats` | func(...) |
| POST | `/api/v1/task-plans/tasks/contributionStats` | func(...) |
| POST | `/api/v1/task-plans/tasks/cancel` | CancelTask |
| POST | `/api/v1/task-plans/tasks/complete` | taskCompleteV1 |
| POST | `/api/v1/task-plans/tasks/postpone` | taskPostponeV1 |
| POST | `/api/v1/task-plans/tasks/batchPostpone` | taskBatchPostponeV1 |
| POST | `/api/v1/task-plans/ai/reviewScore` | aiReviewScoreV1 |
| POST | `/api/v1/task-plans/create` | planCreateV1 |
| POST | `/api/v1/task-plans/update` | planUpdateV1 |
| POST | `/api/v1/task-plans/setPriority` | planSetPriorityV1 |
| POST | `/api/v1/task-plans/review` | planReviewV1 |

### framework/apilog（7）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/api-logs/list` | (crud 通用) |
| POST | `/api/v1/api-logs/get` | (crud 通用) |
| POST | `/api/v1/api-logs/create` | (crud 通用) |
| POST | `/api/v1/api-logs/update` | (crud 通用) |
| POST | `/api/v1/api-logs/delete` | (crud 通用) |
| POST | `/api/v1/api-logs/batchCreate` | (crud 通用) |
| POST | `/api/v1/api-logs/batchDelete` | (crud 通用) |

### framework/datacache（7）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/data-caches/list` | (crud 通用) |
| POST | `/api/v1/data-caches/get` | (crud 通用) |
| POST | `/api/v1/data-caches/create` | (crud 通用) |
| POST | `/api/v1/data-caches/update` | (crud 通用) |
| POST | `/api/v1/data-caches/delete` | (crud 通用) |
| POST | `/api/v1/data-caches/batchCreate` | (crud 通用) |
| POST | `/api/v1/data-caches/batchDelete` | (crud 通用) |

### framework/dbmonitor（3）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/db-monitors/overview` | GetOverview |
| POST | `/api/v1/db-monitors/listTables` | listTablesV1 |
| POST | `/api/v1/db-monitors/getTable` | getTableV1 |

### platform/shareddata（5）

| 方法 | 路径 | Handler |
|---|---|---|
| POST | `/api/v1/shareddata/broadcast` | handlerBroadcast |
| POST | `/api/v1/shareddata/webhook` | handlerWebhookIn |
| POST | `/api/v1/shareddata/listLatest` | handlerListLatest |
| POST | `/api/v1/shareddata/status` | handlerStatus |
| POST | `/api/v1/shareddata/deleteTopic` | handlerDeleteTopic |

## 3. `config.GetDB()` 出现位置

| 文件 | 次数 |
|---|---|
| `internal/domain/portfwd/repository.go` | 9 |
| `internal/domain/svcregistry/repository.go` | 8 |
| `internal/framework/crud/handler.go` | 8 |
| `internal/domain/proxy/bookmark.go` | 7 |
| `internal/platform/shareddata/repository.go` | 6 |
| `internal/domain/proxy/browser.go` | 4 |
| `internal/platform/stunpf/stunpf.go` | 4 |
| `internal/platform/svcpull/svcpull.go` | 3 |
| `internal/domain/standarddata/repository.go` | 2 |
| `internal/framework/datacache/repository.go` | 2 |
| `internal/platform/daemon/build.go` | 2 |
| `internal/app/app.go` | 1 |
| `internal/domain/captcha/repository.go` | 1 |
| `internal/domain/cronjob/repository.go` | 1 |
| `internal/domain/dict/repository.go` | 1 |
| `internal/domain/filelink/repository.go` | 1 |
| `internal/domain/items/repository.go` | 1 |
| `internal/domain/project/repository.go` | 1 |
| `internal/domain/quickedit/repository.go` | 1 |
| `internal/domain/sdk/repository.go` | 1 |
| `internal/domain/systemjob/systemjob.go` | 1 |
| `internal/domain/taskplan/repository.go` | 1 |
| `internal/framework/apilog/service.go` | 1 |
| `internal/framework/dbmonitor/repo_postgres.go` | 1 |
| `internal/framework/dbmonitor/repo_sqlite.go` | 1 |
| `internal/platform/daemon/plugin.go` | 1 |

> 允许范围：`*repository.go`、framework 基础设施自身、`internal/app/app.go`（组合根）。其余为待收敛项。

## 4. 超 450 行文件（`internal/`、`pkg/`）

| 行数 | 文件 |
|---|---|
| 1211 | `internal/domain/taskplan/service.go` |
| 673 | `internal/domain/portfwd/forwarder.go` |
| 539 | `internal/domain/taskplan/repository.go` |
| 528 | `internal/platform/shareddata/mqttprovider.go` |
| 524 | `internal/platform/svcpull/svcpull.go` |
| 497 | `internal/domain/proxy/favicon.go` |

## 5. `err.Error()` 与对外响应透出

- 全工程 `err.Error()` 出现：**114 处**（不含 `cmd/`）。
- 其中 `renv.Error` / `fail(c, ...)` 直接把 `err.Error()` 写入响应的位置：**92 处**，涉及 **21 个文件**：

| 文件 | 透出次数 |
|---|---|
| `internal/framework/crud/handler.go` | 12 |
| `internal/domain/envvar/handler.go` | 9 |
| `internal/platform/shareddata/handler.go` | 7 |
| `internal/domain/proxy/bookmark.go` | 6 |
| `internal/domain/quickedit/handler.go` | 6 |
| `internal/domain/taskplan/handler_v1.go` | 6 |
| `internal/domain/cronjob/handler.go` | 5 |
| `internal/domain/project/handler.go` | 5 |
| `internal/domain/proxy/browser.go` | 5 |
| `internal/domain/sdk/handler.go` | 5 |
| `internal/domain/taskplan/handler.go` | 5 |
| `internal/framework/dbmonitor/handler.go` | 5 |
| `internal/domain/taskplan/handler_stats.go` | 4 |
| `internal/domain/proxy/balance.go` | 3 |
| `internal/domain/proxy/weather.go` | 2 |
| `internal/domain/taskplan/handler_review.go` | 2 |
| `internal/domain/filelink/handler.go` | 1 |
| `internal/domain/items/handler.go` | 1 |
| `internal/domain/portfwd/handler.go` | 1 |
| `internal/domain/proxy/hostname.go` | 1 |
| `internal/framework/httpx/httpx.go` | 1 |

## 6. 业务代码中的 `ShouldBindJSON`

| 位置 | 代码 |
|---|---|
| `internal/domain/captcha/handler.go:44` | `if err := c.ShouldBindJSON(&req); err != nil \|\| req.Host == "" \|\| req.Idcard == "" {` |
| `internal/domain/captcha/handler.go:88` | `if err := c.ShouldBindJSON(&req); err != nil \|\| req.Host == "" \|\| req.Idcard == "" {` |
| `internal/domain/captcha/handler.go:139` | `if err := c.ShouldBindJSON(&req); err != nil \|\| req.Host == "" \|\| req.Idcard == "" {` |
| `internal/domain/captcha/handler.go:178` | `if err := c.ShouldBindJSON(&req); err != nil {` |
| `internal/domain/taskplan/handler.go:19` | `if err := c.ShouldBindJSON(&req); err != nil {` |
| `internal/domain/taskplan/handler.go:68` | `if err := c.ShouldBindJSON(&req); err != nil {` |
| `internal/domain/taskplan/handler.go:164` | `if err := c.ShouldBindJSON(&req); err != nil {` |
| `internal/domain/taskplan/handler.go:234` | `if err := c.ShouldBindJSON(&req); err != nil {` |
| `internal/domain/taskplan/handler.go:253` | `if err := c.ShouldBindJSON(&req); err != nil \|\| req.Days <= 0 {` |
| `internal/domain/taskplan/handler.go:269` | `if err := c.ShouldBindJSON(&req); err != nil \|\| req.Days <= 0 {` |

## 7. `context.Background()/TODO()` 出现（38 处）

| 文件 | 次数 |
|---|---|
| `internal/platform/daemon/plugin.go` | 8 |
| `cmd/tcp_over_websockets/main.go` | 4 |
| `internal/domain/portfwd/forwarder.go` | 4 |
| `internal/domain/portfwd/service.go` | 3 |
| `cmd/natter/forward.go` | 2 |
| `internal/app/app.go` | 2 |
| `internal/platform/shareddata/handler.go` | 2 |
| `internal/platform/shareddata/service.go` | 2 |
| `cmd/natter/main.go` | 1 |
| `internal/domain/cronjob/executor.go` | 1 |
| `internal/domain/portfwd/client.go` | 1 |
| `internal/domain/proxy/favicon.go` | 1 |
| `internal/domain/systemjob/systemjob.go` | 1 |
| `internal/framework/scheduler/scheduler.go` | 1 |
| `internal/platform/shareddata/mqttprovider.go` | 1 |
| `internal/platform/stunsync/stunsync.go` | 1 |
| `internal/platform/svcpull/svcpull.go` | 1 |
| `internal/platform/svcpush/svcpush.go` | 1 |
| `pkg/tools/port_forwarding.go` | 1 |

## 8. 文档漂移（对照 `docs/MODULE_INDEX.md`）

- 文档口径 16 业务 / 5 平台 / 21 插件；实际 18 业务 / 8 平台 / 26 注册插件。
- 缺失模块说明：`captcha`、`svcregistry`、`shareddata`、`svcpull`、`svcpush`、`daemon`。
- `docs/接口规范.md` 为历史草案，非当前契约；实际信封以 `internal/framework/envelope`、`resp`、`httpx` 与前端 `request.ts` 为准。

## 9. 说明

- 本快照只做静态事实记录，不含修复方案；对应任务见 `docs/backend-refactor-topic.md` 阶段 0–6。
- 后续每完成一批模块重构，回填该批的对照结果（接口字段未变、GetDB 收敛、文件拆分、测试新增）。

> AI生成
