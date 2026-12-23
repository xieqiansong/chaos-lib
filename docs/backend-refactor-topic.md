# 后端专题：基线收敛与质量重建（chaos-go）

> 状态：已收尾（P0–P6 已完成；遗留项见附录 B）｜盘点基线：2026-12-22｜范围：`chaos-go` 后端（`internal/`、`pkg/tools`、`cmd/`）
> 相关文档：`AGENTS.md`（硬性规则）、`docs/architecture.md`（架构机制）、`docs/MODULE_INDEX.md`（模块索引）。
> 本文件是本次后端专题的唯一入口与任务清单，阶段完成后回写状态与基线数据。

## 0. 一句话方向

**先修地基和回归网，再按模块逐个收敛结构**；不做一次性大爆炸重写，不改变对外接口契约、数据库表结构与前端/扩展行为。

原因：当前后端约 1.66 万行 `internal/` 代码没有任何业务测试，同时 `config.GetDB()` 全局单例散落各层、`go build ./...` 当前还是红的。此时最大的风险不是"代码旧"，而是**改错了发现不了**。因此顺序必须是：构建可用 → 可测试 → 高危安全项清零 → 按批次收敛 → 契约测试兜底 → 文档固化。

## 1. 现状基线（洞察依据）

> 数据来自 2026-12-22 工作区快照。工作区存在未提交改动（`proxy/bookmark.go`、`proxy/handler_v1.go`、前端插件、migrations、扩展），涉及模块盘点时已按当前文件计。

### 1.1 规模盘点

- Go 文件 197 个、约 2.2 万行；其中 `internal/` 约 1.66 万行，`cmd/` 约 3.5 千行（`cmd/natter` 2470、`cmd/tcp_over_websockets` 354、`cmd/test` 475、`cmd/migrate` 178、`cmd/server` 67）。
- 注册插件 **26 个**：业务 18 + 框架 2（`datacache`、`dbmonitor`）+ 平台 6（`shareddata`、`daemon`、`stunpf`、`stunsync`、`svcpull`、`svcpush`）。
- `internal/domain` 18 个：`taskplan`(2564)、`portfwd`(1497)、`proxy`(1066)、`items`(881)、`envvar`(653)、`cronjob`(626)、`quickedit`(624)、`project`(473)、`sdk`(419)、`svcregistry`(357)、`captcha`(334)、`dict`(279)、`filelink`(209)、`standarddata`(105)、`systemjob`(95)、`dashboard`(12)、`polyform`(12)、`sshconn`(12)。
- `internal/platform` 8 个：`shareddata`(1566)、`svcpull`(515)、`daemon`(418)、`stunpf`(270)、`supabase`(223)、`stunsync`(157)、`svcpush`(153)、`deepseek`(93)。
- `internal/framework` 16 个：`config`(553)、`dbmonitor`(613)、`crud`(442)、`web`(322)、`plugin`(155)、`scheduler`(147)、`envelope`(151)、其余基件（`apilog`、`resp`、`httpx`、`router`、`routehub`、`pagination`、`middleware`、`memcache`、`datacache`）。
- 超大文件（>500 行）：`internal/domain/taskplan/service.go` 1109、`internal/domain/portfwd/forwarder.go` 596；>450 行：`taskplan/repository.go` 499、`svcpull/svcpull.go` 481、`shareddata/mqttprovider.go` 463、`proxy/favicon.go` 456。

### 1.2 工程基线

| 项 | 现状 |
|---|---|
| `go build ./...` | **失败**：`cmd/test/test.go` 仍 import 已删除的 `chaos-go/internal/proxy`、`chaos-go/models`、`chaos-go/tools` |
| 自动测试 | `internal/` 下 0 个 `_test.go`；仅 `.scratch/` 下 3 个一次性验证脚本（`verify_junction_test.go`、`verify_native_tools_test.go`、`verify_recycle_test.go`） |
| CI | `.github/workflows/` 仅 `sync-mirror.yml`，无 build / vet / test 门禁 |
| 死代码/重复 | `cmd/test` 与 `cmd/test/tcp_over_ws` 用途与 `cmd/tcp_over_websockets` 重叠；`.scratch/` 临时脚本留在工程内 |
| 文档漂移 | `MODULE_INDEX.md` 记 16 业务 / 5 平台 / 21 插件，实际 18 / 8 / 26；缺 `captcha`、`svcregistry`、`shareddata`、`svcpull`、`svcpush`、`daemon` 落点 |

### 1.3 架构偏离（对照 `AGENTS.md`）

| 项 | 现状 |
|---|---|
| `config.GetDB()` 漏出 repository | 业务/平台层共 **23 处**、分布 6 个文件：`proxy/bookmark.go`(7)、`proxy/browser.go`(4)、`stunpf/stunpf.go`(4)、`svcpull/svcpull.go`(3)、`daemon/build.go`(2)、`daemon/plugin.go`(1)、`apilog/service.go`(1)、`systemjob/systemjob.go`(1)；另有 framework 内部（`crud/handler.go` 8、`datacache/repository.go` 2、`dbmonitor` 2）与 `app.go` 1 |
| 重复判空包装 | 每个模块各写一份 `db()` 判空（如 `taskplan/repository.go`、`quickedit`、`items` 等） |
| 大文件/职责混杂 | `taskplan`（service 1109、repository 499、handler.go 与 handler_v1.go 并存）、`portfwd/forwarder.go` 596、`proxy/favicon.go` 456、`shareddata/mqttprovider.go` 463 |
| 插件注册位置 | `framework/datacache` 与 `framework/dbmonitor` 的 `plugin.Register` 写在 `handler.go`，无 `plugin.go` |
| 请求绑定双轨 | `envelope.Bind` 51 处，业务代码仍有 10 处直接 `ShouldBindJSON`（`taskplan/handler.go` 6、`captcha/handler.go` 4），绕过统一信封解析 |
| 空壳插件 | `dashboard` / `polyform` / `sshconn` 仅 `plugin.go` 12 行，能力散在别处 |
| 命名/文件变体 | `handler_v1.go`、`repo_postgres.go` 等命名与基线不统一 |

### 1.4 安全与可靠性（需在 P0/P1 优先处理）

| 编号 | 问题 | 位置 |
|---|---|---|
| S1（高） | `crud` 列表接口把客户端 `meta.Filter` 的**键名**直接拼入 `Where(k + " = ?", v)`，无列名白名单；`Like`/`Sort` 仅部分受限 | `internal/framework/crud/handler.go:114-131` |
| S2 | 业务错误大量使用 `err.Error()` 原文（全工程 116 处 `err.Error()`，其中 `crud/handler.go`、`taskplan/handler.go` 等直接拼进响应文案，如 `"查询失败: "+err.Error()`） | `crud/handler.go:145` 等 |
| S3 | 鉴权仅单个静态 token、`!=` 比较（非常量时间）；`CHAOS_API_TOKEN` / `CHAOS_API_DENY_ACTIONS` 走 `os.Getenv` 而非配置加载 | `internal/framework/middleware/auth.go:14-35` |
| S4 | pprof 独立端口默认无鉴权，与业务服务同机暴露 | `internal/app/app.go:122-131` |
| S5 | 无统一 `recover` 中间件：仅 `cmd/server/main.go`、`scheduler`、`svcpush` 三处各自 recover，handler panic 无统一 500 信封与日志 | 中间件目录仅 `auth.go` |
| S6 | 31 处 `context.Background()/TODO()`，service/repo 不接 `ctx`，无法取消/超时；28 处散落 `http.Client/NewRequest/ListenAndServe` | 见附录 A |
| S7 | 测试不可注入：`config.dbInstance` 为包级全局（`config/config.go:18,102`） | `internal/framework/config/config.go` |

## 2. 专题目标与量化验收

| 指标 | 现状 | 目标 |
|---|---|---|
| `go build ./...` | 失败 | 通过 |
| `go vet ./...` | 未执行 | 通过并纳入 CI |
| CI 门禁 | 无 | build + vet + test，失败即红 |
| 自动测试 | `internal/` 0 个测试文件 | 18 个域模块核心接口有契约测试，关键 service 有单测 |
| repository 外 `config.GetDB()` | 业务/平台 23 处 | 0（framework 自身与组合根除外） |
| 业务代码 `ShouldBindJSON` | 10 处 | 0（统一 `envelope.Bind`） |
| 对外错误原文透出 | 多处 | 0（外部只给固定文案 + requestId，原文进日志） |
| `crud` 客户端列名拼接 | 有（S1） | 白名单校验 + 回归测试 |
| 统一 panic 信封 | 无 | 有 |
| >500 行业务文件 | 2 个 | 0（或书面说明例外） |
| 文档偏差 | MODULE_INDEX 缺 6 个模块、数量不符 | 与代码一致 |
| 接口契约覆盖 | 0 | 全量 `/api/v1/*` 路由有响应 schema 断言 |

## 3. 范围与非目标

**做：** `chaos-go` 内部的工程基线、框架硬伤、安全项、模块分层收敛、测试与契约、可观测性、文档对齐。

**不做（除非单独确认）：**
- 不改对外接口路径、字段名、分页结构、错误码语义与前端/扩展/直达脚本的调用方式。
- 不换技术栈（继续 `net/http` 自研框架 + GORM + PostgreSQL/SQLite）。
- 不改数据库表结构与存量数据；如需迁移只追加 `migrations/chaos_postgres_update.sql`。
- 不批量改写前端、浏览器扩展、`cmd/natter` 等辅助二进制（除非模块重构连带清理）。
- 不做"按层一次性全量替换"（先改完所有 handler 再改所有 service 之类），一律按模块纵向切片。

## 4. 分阶段路线图

### 阶段 0：止血与基线冻结（P0）

| 编号 | 任务 | 说明 | 验收 |
|---|---|---|---|
| P0-1 | 恢复构建 | 删除或归档 `cmd/test` 失效入口；确认 `cmd/test/tcp_over_ws` 与 `cmd/tcp_over_websockets` 保留关系 | `go build ./...` 成功 |
| P0-2 | 建立 CI 门禁 | 新增 `.github/workflows/ci.yml`：`go build ./...`、`go vet ./...`、`go test ./...` | PR/推送即校验 |
| P0-3 | 基线快照 | 导出当前 `/api/v1/*` 路由清单、关键接口响应样例、`err.Error()` 使用清单，作为重构前对照；确认工作区未提交改动归属（proxy/bookmark 相关） | 清单入 `docs/` 或 `.temp/`，经确认 |
| P0-4 | 清理临时物 | `.scratch/` 归档出工程或不纳入构建；删除未引用的一次性脚本 | 仓库无残留临时包 |

### 阶段 1：可测试与框架地基（P1）

| 编号 | 任务 | 说明 |
|---|---|---|
| P1-1 | DB 可注入 | 保留 `config.GetDB()` 兼容路径，新增测试注入入口（`SetDBForTest` / 接口）；把各模块重复的 `db()` 判空收敛到单一 helper；`GetDB()` 只允许在 repository 与 `app` 出现 |
| P1-2 | 上下文与生命周期 | service/repository 逐步接 `ctx context.Context`（按模块随 P3 推进）；统一 `framework/httpclient`（超时、连接复用、默认头）；长驻 goroutine 纳入插件 `Stop`（cancel + wait，避免泄漏） |
| P1-3 | 中间件链 | 补齐 `recover`（统一 500 信封 + requestId + 日志）、请求超时；鉴权配置从 `os.Getenv` 收敛到配置加载（保留环境变量兼容） |
| P1-4 | 错误模型 | 统一 `httpx.MapError`；内部错误不返回原文，对外固定文案 + `requestId` 便于排查；核对 `resp` 错误码映射 |
| P1-5 | 绑定统一 | 业务代码 `ShouldBindJSON` 改为 `envelope.Bind`，处理 `handler.go` 中手写校验分支 |
| P1-6 | 框架小修 | `web` / `router`：静态资源缓存头、方法不匹配、NoRoute 行为、gzip 边界；补 `httptest` 测试辅助 |

**退出标准：** 任一模块可在 SQLite 内存库上起测试；panic 返回标准信封；CI 绿灯。

### 阶段 2：安全与可靠性（P2）

| 编号 | 任务 | 说明 |
|---|---|---|
| P2-1 | 修复 S1（高） | `crud` 增加 `Filterable`（未配置则拒绝未知列）；`Like` / `Sort` / `Filter` 统一白名单；补注入回归用例（不展开测试载荷细节的公开文档） |
| P2-2 | 鉴权加固 | `subtle.ConstantTimeCompare`；token 为空时明确告警或按配置策略决定放行/拒绝；deny 列表校验逻辑单测 |
| P2-3 | pprof 收敛 | 默认仅监听 `127.0.0.1`，开启时要求显式配置；配置文档同步 |
| P2-4 | 敏感信息核对 | `sshconn` 等接口脱敏回归；错误/日志脱敏检查；确认 `configs/` 与 `.env` 忽略规则 |
| P2-5 | 可靠性复核 | 手写事务边界（不把不可回滚副作用留在事务内）；SQLite 写锁与并发；定时任务/端口转发/服务同步重复触发的幂等；`go test -race` |

**退出标准：** 高危项清零、有回归用例；`go test -race ./...` 通过。

### 阶段 3：模块收敛（P3，主体，按批次）

每批按同一流程：**补现状用例 → 重构 → 验证 → 一次提交 → 回写索引**。

| 批次 | 模块 | 规模/重点 | 主要动作 |
|---|---|---|---|
| A | `taskplan` | 2564 行、service 1109、handler.go + handler_v1.go 并存、6 处 `ShouldBindJSON` | 拆 service（CRUD / 状态流转 / 树 / 统计 / FSRS 分文件）；统一 handler 入口与绑定；repository 判空收敛；补核心接口契约测试 |
| B | `proxy` | 1066 行；`bookmark.go` + `browser.go` 直接 `GetDB` 11 处；favicon 456 | 数据访问收进 repository；拆 favicon 缓存/抓取；注意工作区已有书签整理改动（先确定提交或隔离） |
| C | `portfwd` | 1497 行；forwarder 596；repository `GetDB` 9 处；SSH 并发与生命周期 | 拆 forwarder（连接管理 / local / remote / direct / 自愈）；转发状态机单测（用假 SSH 接口）；goroutine 回收 |
| D | 同步链路：`shareddata` + `svcregistry` + `svcpull` + `svcpush` + `daemon` + `stunpf` + `stunsync` | `shareddata` 1566（mqttprovider 463）；`svcpull` 515；`GetDB` 泄漏集中 | `shareddata` 拆 Provider/MQTT/HTTP/仓储；`svcpull`/`daemon` 外部 IO 抽接口；`GetDB` 只留 repository；周期任务与 Stop 生命周期核对 |
| E | 常规 CRUD 模块：`captcha`、`cronjob`、`dict`、`envvar`、`filelink`、`items`、`project`、`quickedit`、`sdk`、`standarddata`、`systemjob` | 短模块为主，`captcha` 有 4 处 `ShouldBindJSON` | 批量收口：统一 `envelope.Bind`、handler 瘦身、repository 只进模型、dto 规范；补表驱动/契约测试 |
| F | 框架/空壳：`dashboard`、`polyform`、`sshconn`、`datacache`、`dbmonitor`、`apilog` | 空壳 3 个；datacache/dbmonitor 注册位置不合规 | 空壳归并或补实说明；插件注册迁到 `plugin.go`；`apilog`/`systemjob` 的 `GetDB` 收口 |
| G | 清理与边界 | `cmd/test`、`cmd/natter`、`cmd/tcp_over_websockets`、`pkg/tools`、`.scratch` | 去重保留；`pkg/tools` 分组与文档；删除临时文件 |

**单批退出标准：** 该模块 repository 外 `GetDB` 为 0；无 >500 行新文件（存量超限的拆分）；对外路由/字段/错误码不变；新增测试通过；`MODULE_INDEX.md` 对应行已更新。

### 阶段 4：契约测试与回归网（P4，与 P3 并行）

| 编号 | 任务 | 说明 |
|---|---|---|
| P4-1 | 全量接口契约测试 | 用 `httptest` + SQLite 内存库（自动迁移）覆盖 `/api/v1/*`：校验信封结构、`data` 字段集合与类型、分页结构、常见错误码 |
| P4-2 | repository 双后端 | 关键查询在 SQLite 与 PostgreSQL 上各跑一遍（CI 可仅 SQLite，发布前 PG） |
| P4-3 | 关键 service 单测 | FSRS、任务树、转发规则推断、同步计算、识别参数校验等纯逻辑 |
| P4-4 | 覆盖率基线 | 先记录现状再定门槛：建议 `internal/` 起步 30%–40%，核心模块 ≥60%，逐步提升 |
| P4-5 | 冒烟脚本 | 保留一份只读优先的接口冒烟脚本，重构每批后执行 |

### 阶段 5：性能与可观测性（P5，可后置）

- 建基准：记录关键接口耗时、慢 SQL、内存/goroutine 基线（pprof + `api_logs`）。
- 查询优化：N+1、缺失索引（`dbmonitor` 可直接查）、大表分页。
- 观测：`requestId` 贯穿响应—日志—`apilog`；慢请求阈值日志；日志默认脱敏。
- 后台任务：核对所有 `TaskSpec` 的 `Timeout`、`SkipIfBusy`、panic 恢复与日志。

### 阶段 6：文档与规范固化（P6）

- 用代码反向更新：`docs/MODULE_INDEX.md`（18 业务 / 8 平台 / 16 框架 / 26 插件，补齐缺失模块）、`docs/architecture.md`、`AGENTS.md`、`README.md` 中的数字与落点。
- 本文件更新为最终状态、基线数字与遗留项。
- 将验收指标写入提交/评审检查清单，防止再次漂移。

## 5. 执行原则

1. **契约不变**：接口路径、JSON 字段、分页结构、错误码、数据库表不改；确需破坏性变更单独立项、单独确认。
2. **纵向切片**：一次只做一个批次；该批先写"冻结现状"用例，再改内部实现。
3. **可回退**：每批独立提交，提交信息沿用 `<type>(<module>): 中文说明`；不把多个模块混在一个提交里（延续"代码改动默认不提交，需明确要求再操作"的约定）。
4. **先量后改**：每阶段结束记录指标（附录 A 清单勾选），不靠主观判断"好多了"。
5. **缺陷先登记**：发现但暂不修的问题写入本文件"附录 B 遗留清单"，不夹带在无关批次里。

## 6. 风险与应对

| 风险 | 应对 |
|---|---|
| 无测试下改出回归 | 先建基线与契约测试，再动代码；每批跑完全量测试与冒烟 |
| 误改对外契约 | P4 契约断言 + 变更前对接口快照 diff；破坏性需求单列清单 |
| SSH / MQTT / 定时器等 IO 难测 | 抽接口、纯逻辑与 adapter 分离；用假实现在测试中驱动 |
| 范围膨胀成"重写" | 批次门禁、阶段退出标准、非目标清单；超范围需求新开专题 |
| 文档再次失真 | 每批提交附带 `MODULE_INDEX.md` 对应行更新；CI 可加文档/路由一致性检查 |
| 长驻 goroutine / 停止逻辑引入新泄漏 | 插件 `Stop` 统一 cancel+wait；`-race` 与退出测试 |

## 7. 交付物

| 交付 | 时机 |
|---|---|
| 本专题文档 `docs/backend-refactor-topic.md` | 本次 |
| P0：构建恢复 + CI + 基线清单 | 阶段 0 |
| P1/P2：框架改造、安全回归用例 | 阶段 1–2 |
| P3 每批：模块重构 diff + 测试 + 索引更新 | 阶段 3 逐批 |
| P4：接口契约测试集与覆盖率报告 | 阶段 4 |
| P5：性能与可观测性基线报告 | 阶段 5 |
| P6：对齐后的 `MODULE_INDEX.md` / `architecture.md` / `AGENTS.md` / 本文件终稿 | 收尾 |

## 8. 进度记录

| 日期 | 阶段 | 完成内容 | 证据/备注 |
|---|---|---|---|
| 2026-12-22 | 提交基线改动 | 书签按设备隔离改动、前后端重构专题文档、`.temp/` 忽略规则分别提交 | `4f31506`、`16b353c`、`87fe798` |
| 2026-12-22 | P0（全部完成） | P0-1 归档本地失效 `cmd/test`（原本即被 `chaos-go/.gitignore` 忽略、未入库）→ `go build ./...` 通过；修复 `cmd/tcp_over_websockets/main.go` 的 `net.JoinHostPort` 告警 → `go vet ./...` 通过；P0-2 新增 `.github/workflows/backend-ci.yml`（windows-latest：build/vet/test）；P0-3 生成 `docs/backend-baseline.md`（184 文件 / 207 条路由 / GetDB 涉及 26 个文件 / 响应透出 err.Error 92 处 / ShouldBindJSON 10 处 / ctx 38 处）；P0-4 核对 `.scratch/`、`.temp/`、`cmd/test/` 均被忽略且不进入构建（`cmd/test` 已移至 `.temp/archived/cmd-test-2026-12-22/`） | `go build/vet/test ./...` 全绿；阶段 0 改动已提交 `504a206` |
| 2026-12-22 | P1（完成；ctx 随 P3 推进） | P1-1 `config.SetDB` / `config.DB` 与 `framework/testutil.NewTestDB`（内存 SQLite + 测试结束恢复），9 个业务 `db()` 判空收口到 `config.DB`；P1-2 新增 `framework/httpclient` 并在 6 处出站调用落地（`proxy/balance`、`proxy/weather`、`taskplan/client`、`deepseek`、`cronjob/executor`、`captcha` hello，沿用请求 ctx）；常驻 goroutine 纳入插件 `Stop`（`daemon` 周期轮询 cancel+wait、`portfwd` 停机 StopAll、`shareddata.Service.Stop` 修复为真实 10s 超时等待）；P1-3 `middleware.Recover`（统一 500 信封 + requestId + 日志）、`middleware.Timeout`（`server.request_timeout_sec` 默认 60s）、鉴权收敛为 `auth.token` / `auth.deny_actions`（未配置时回退 `CHAOS_API_TOKEN` / `CHAOS_API_DENY_ACTIONS`，常量时间比较）；P1-4 `httpx.MapError` 5xx 与 `crud` 失败改为固定文案 + 日志；P1-5 10 处业务 `ShouldBindJSON` 改 `envelope.Bind`；P1-6 静态资源缓存头 + 首批 10 个测试文件（8 个包） | `go build/vet/test ./...` 全绿；service/repository 接 `ctx` 按计划随 P3 逐模块推进 |
| 2026-12-22 | P2（完成） | P2-1 `crud` list filter 列名白名单：`Opts.Filterable`（未配置按模型 GORM 列推导），未知列 400 拒绝；新增 CRUD HTTP 回归测试（合法过滤 + 注入列拒绝）；P2-2 启动时无 token 输出告警、鉴权未启用测试；P2-3 pprof 默认 `127.0.0.1:6060`（空 host 兜底回环）、`IsLoopback` 校验与非回环启动告警，配置模板 / `CONFIG.md` / README 对齐；P2-4 sshconn 响应脱敏测试；剩余 5xx 响应 `err.Error()` 清零（新增 `httpx.InternalError` / `UpstreamError`，日志记 err + 对外固定文案；剩余响应 err.Error 仅 4xx 用户输入校验）；P2-5 手写事务审计（taskplan / items / bookmark 事务内仅 DB 操作，crud hooks 在 commit 后）、`cronjob` 同任务并发互斥（`ErrJobRunning` + 409 映射 + 并发测试）、`go test -race ./internal/...` 通过 | `go build/vet/test ./...` 全绿；已提交 `f1891b0` |
| 2026-12-22 | P3 批 A（taskplan，完成） | 新增 `taskplan_http_test.go`：3 组 HTTP 契约/行为测试（todo 全生命周期、interval 任务 / 评分 / 延期 / 取消 / 挂起 / 删除、统计接口）；删除 6 个未注册死 handler；`handler_v1.go`、`handler_review.go` 并入 `handler.go`（去掉 `metaToQuery` 包装，直接 `envelope.MetaToQuery`）；`service.go`（1211 行）拆为 `service_plan.go` 369 / `service_task.go` 301 / `service_review.go` 402 / `service_stats.go` 155；`repository.go`（539 行）拆为 `repository.go` 159 / `repository_task.go` 387；模块最大文件 411 行；repository 外无 `GetDB` | `go build/vet/test ./...` 全绿；对外路由/字段/错误码保持不变；已提交 `639dd34` |
| 2026-12-22 | P3 批 B（proxy，完成） | 新增 `proxy_http_test.go`（书签全量替换/按设备隔离/树/常用/待归档、浏览器历史与访问去重、lastDevice 回退）与 `favicon_test.go`（normalizeHost、图片类型嗅探、icon 候选解析、空 host 契约）；`bookmark.go`/`browser.go` 的 11 处直接 `GetDB` 全部收进 `repository.go`；业务逻辑（设备归一化、lastDevice、归档判定、书签建树、历史哈希与去重）迁入 `service.go`；`handler_v1.go` 并入 `handler.go`；`favicon.go`（497 行）拆为 `favicon.go` 201 / `favicon_fetch.go` 310，并修复带 XML 声明的 SVG 识别；移除 BrowserHistory 写入中的 `.Debug()` SQL 日志 | `go build/vet/test ./...` 与 `-race` 通过；模块最大文件 310 行；repository 外无 `GetDB`；已提交 `d2e96a8` |
| 2026-12-22 | P3 批 C（portfwd，完成） | 新增 `portfwd_http_test.go`（SSH 连接创建/列表脱敏、缺失凭据校验、test 接口 404、转发 CRUD 与校验）与 `forwarder_test.go`（直连端到端转发/重复添加/端口冲突/移除/StopAll、校验分支，以及注入假 `sshClientAPI` 的 local 转发与 remote 转发状态机测试）；`forwarder.go`（673 行）拆为 `forwarder.go`（状态/生命周期）、`forwarder_conn.go`（accept 循环与数据面/拨号）、`forwarder_reconnect.go`（keepalive/reconnect/isAuthError）、`selfheal.go`；`repository.go` 9 处 `GetDB` 判空收口为统一 `db()`；删除死 handler `testSshConnection`；修复远程转发 `remoteListenLoop` 重复 `Listen` 的缺陷（现在 startTask 建立首个监听后由循环复用，断线/重连再重建）；`ForwardTask.client` 抽象为 `sshClientAPI` | `go build/vet/test ./...` 与 `-race` 通过；模块最大文件 <500 行；repository 外无 `GetDB`；对外路由/字段保持兼容；已提交 `ef14ca4` |
| 2026-12-22 | P3 批 D1（shareddata，完成） | 新增 `shareddata_test.go`：crypto（key 解析/Seal/Open/错误 key）、Repository（三元组去重累加、前缀/按 Topic 查询、MarkProvider 首渠道保留、软删）、Service（fake provider 的 Broadcast/Ingest/OnReceive 落库、节流判定、Stop 回调与未 Start Stop 不 panic）、HTTP 契约（broadcast/webhook/listLatest/status/deleteTopic、校验、无 service 降级）；`mqttprovider.go`（528 行）拆为 `mqtt_provider.go` 256（结构/生命周期/Send）与 `mqtt_conn.go` 298（连接管理/watchdog/入站）；`repository.go` 5 处 `GetDB` 判空收口为 `db()`；修复两处返回/副作用问题：`SaveOrUpsert` 去重命中后返回的 `Count` 多加了 1、`dispatchToProviders` 会改写待返回记录的 `Provider`（Ingest 返回被写成 provider 名，现改为出站用副本，仅 Broadcast 首次成功回填）；handler 改用请求 `ctx`；`Service.Stop` 未 Start 时守卫 | `go build/vet/test ./...` 与 `-race ./internal/platform/shareddata` 通过；模块最大文件 298 行；repository 外无 `GetDB`；已提交 `1f68aa9` |
| 2026-12-22 | P3 批 D2（同步链路其余模块，完成） | ① `svcregistry`：`repository.go` 8 处 `GetDB` 判空收口为 `db()`，新增 `svcregistry_test.go`（字段/暴露模式校验、仓储 CRUD/回收站清理、变更回调、HTTP CRUD 契约）；② `svcpull`：`svcpull.go`（524 行）拆为 `svcpull.go` 243（纯解析/跳板推断）与 `svcpull_sync.go` 291（run/handleActive/handleDisabled/Ensure），3 处 `GetDB` 收进新增 `repository.go`，新增 `svcpull_test.go`（推断辅助函数 + handleActive 创建/更新/手动规则保护 + handleDisabled）；③ `daemon`：新增 `repository.go` 收口 `build.go`/`plugin.go` 的 DB 访问，`client.go` 抽出 `Client` 接口并让 `GlobalClient` 使用接口类型（可注入假实现），新增 `daemon_internal_test.go`（纯函数 + 用 httptest 验证 Healthz/Sync/Status HTTP 契约）与 `daemon_sync_test.go`（DB→BuildSyncRequest 过滤/SSH 内联/默认监听地址/默认端口）；④ `stunpf`：4 处 `GetDB` 收进新增 `repository.go`，新增 `stunpf_test.go`（handleEntry 创建/更新/非 direct 跳过、removeSelfStunForward、存量来源回填）；⑤ `svcpush` 新增无 Service 静默跳过测试；`stunsync` 新增 `splitHostPort` 测试 | `go build/vet/test ./...` 与 `-race`（svcregistry/svcpull/daemon/stunpf）通过；6 个模块 repository 外无 `GetDB`；最大文件 `svcpull_sync.go` 291 行；对外接口/路由保持兼容；已提交 `ffd9bdc` |
| 2026-12-22 | P3 批 E（常规 CRUD 模块，收口与契约测试完成） | ① `standarddata/repository.go` 2 处 `GetDB` 收口为 `db()`；② `systemjob` 新增 `repository.go` 收口 `PurgeOldRecords` 的 DB 访问；③ 修复 `captcha` 黑名单失效缺陷：`CaptchaRule.Type` 带 `gorm:"default:1"` 导致保存的黑名单（Type=0）被 GORM 替换为正常规则，现已移除 default 并加回归测试；④ 为 11 个模块补齐 HTTP 契约/校验测试：captcha（规则/黑名单/删除）、cronjob（preview 合法/非法/空/列表/不存在 run）、dict（type/data 创建、过滤、tree）、envvar（空 patch 校验）、filelink（列表/空路径校验/statusOf 404）、items（CRUD 列表/创建、item-records 列表）、project（group 列表、projects 列表、无效 groupId）、quickedit（列表/缺 id/不存在文件）、sdk（createSource 校验/重复 409/列表）、standarddata（CRUD/status 切换/404）、systemjob（purge 过期记录） | `go build/vet/test ./...` 通过；模块内 repository 外无 `GetDB`；11 个模块均已补齐测试文件（cronjob/dict 复用既有仓储/执行器测试）；已提交 `b397bad` |
| 2026-12-22 | P3 批 F（空壳/框架插件，完成） | ① `framework/datacache` 与 `framework/dbmonitor` 的 `plugin.Register` 从 `handler.go` 迁到各自 `plugin.go`（handler 仅保留路由/逻辑）；`domain/captcha` 的注册也从 `captcha.go` 迁到 `plugin.go`，26 个注册点全部位于各包 `plugin.go`；② 三个元数据空壳插件 `dashboard`/`polyform`/`sshconn` 补充包级说明（说明各自能力落在何处、不注册路由/模型），不改变插件清单与前端行为；③ `framework/apilog` 新增 `repository.go` 收口 `config.GetDB()`，`flushLoop` 经 `insertLogs` 写库（DB 未就绪时仍静默丢批，不刷错误日志）；④ `framework/datacache/repository.go` 收口 `GetDB()` 为 `db()`（补 `ErrDBUnavailable`，DB 不可用不再可能空指针）；⑤ 新增 tests：`datacache/repository_test.go`（Set/Get 往返与最新版本）、`apilog/repository_test.go`（批量写入回填主键） | `go build/vet/test ./...` 通过；`internal/` 剩余 `config.GetDB()` 仅在组合根 `app.go`、`framework/crud` 与 `dbmonitor` 的 repository 文件中（均属允许范围）；`MODULE_INDEX` 已同步两处已知偏离说明；已提交 `4234e05` |
| 2026-12-22 | P3 批 G（工具与入口边界，完成） | 新增 `pkg/tools/doc.go` 包文档，按组说明 16 个 `.go`（alarm / db / env_var / file_link / http / port_forwarding / project_fs / shell / uuid / util，含 `_windows`/`_other` 变体），并标注 `port_forwarding.go` 为遗留转发器（新代码优先 `domain/portfwd`）；核对 `cmd/`：`server`、`migrate`、`natter`、`tcp_over_websockets` 四个入口各自独立，`cmd/test` 已不在仓库且在 `.gitignore` 中（本地归档 `.temp/archived/`），不参与构建 | `go build/vet/test ./...` 通过；仓库无残留临时包；`MODULE_INDEX`/`architecture`/`README` 同步 `pkg/tools` 与 `cmd/` 描述 |
| 2026-12-22 | P6（文档与规范固化，完成） | 按代码反向对齐文档：`MODULE_INDEX.md` 更新为 18 业务 / 8 平台 / 18 框架目录（16 基件 + 2 插件）/ 26 注册插件，补 `captcha`、`svcregistry`、`shareddata`、`daemon`、`svcpull/svcpush` 落点（`mqttsync` → `shareddata`），§2/§3/§4/§5 同步；`architecture.md` 更新日期、中间件链（Recover/Timeout）、分层 `config.DB()`、目录拓扑与硬约束；`README.md` 更新目录计数与模块索引链接；专题文档状态改为已收尾并补充附录 B 遗留项 | 文档与代码计数核对一致；`go build/vet/test ./...` 全绿，`go test -race ./internal/...` 通过；已提交 `ffd0586` 并推送 `main` |
| 2026-12-22 | P5 首轮（可观测性与任务核对，完成） | ① `requestId` 贯穿：`ApiLog` 新增 `RequestID` 字段（索引），`apilog.Middleware` 记录 `envelope.RequestID(c)`，新增 `apilog/service_test.go` 断言响应 requestId 与 apilog 记录一致、非 `/api/` 路径不记录；② 慢请求日志：新增配置 `server.slow_request_ms`（默认 1000ms，`<=0` 按默认值），`apilog` 对超阈值请求输出 `slog.Warn("慢请求", requestId/method/path/status/latencyMs)`，配置模板/CONFIG.md/README 同步，补 config 默认值测试；③ 迁移：`migrations/chaos_postgres_update.sql` 追加 `api_logs.request_id` 列与索引；④ 后台任务核对：`systemjob` 日志清理补 `Timeout: 30s`，`svcpush` 定时重推补 `Timeout: 30s + SkipIfBusy: true`（其余任务均已声明 Timeout/SkipIfBusy；scheduler 已具备 panic recover、默认 30s 超时、TryLock 忙跳过）；⑤ 覆盖率基线：`go test ./... -coverprofile` 总语句覆盖 **25.5%**（较高：middleware 93.6% / datacache 80.6% / router 77.8% / standarddata 76.7% / svcregistry 64.7% / httpx 62.5% / taskplan 56.2% / stunpf 53.1% / systemjob 52.3%；偏低重点：envvar 3.5% / stunsync 7.9% / quickedit 14.1% / project 16.8% / items 17.2% / crud 19.3%） | `go build/vet/test ./...` 全绿；已提交 `db7518a` |
| 2026-12-22 | P4 补测（覆盖率提升专项，完成） | 针对低覆盖率模块补测并修复测试暴露的缺陷：① `envvar/service_test.go`：util 辅助函数、TOML 序列化/解析往返、`ApplySectionPatch`（Set/Unset/Path Prepend-Append-Remove/Replace、nil 场景）；② `quickedit/service_test.go`：临时文件注册→读取→保存→快照列表→回滚→删除全流程、重复登记/不存在路径/不存在快照错误；③ `items/service_test.go`：Purchase/Consume（含库存不足）/Replenish/Inventory/Lend/Return/Repair/Dispose/Install/Remove 主要业务流；④ `project/service_test.go`：路径解析、临时目录下的项目组/项目创建、列表、访问时间更新与错误分支；⑤ `stunsync` 抽出 `parseStunEntries` 并测试（启用/禁用/缺 Name/缺公网/缺目标/非法 JSON）；⑥ `crud/crud_lifecycle_test.go`：create/get/update（Protected 字段忽略）/batchCreate/batchDelete/delete 与 404/空批量校验；⑦ 修复 items 仓储 SQL 表名缺陷：`HostConfig`/`CategoryStats`/`ComponentHistory` 误用 `item`/`item_assembly`，实际表名为 `items`/`item_assemblies`（原实现必然报 no such table）；⑧ coverage：`go test ./... -coverprofile` 总语句覆盖 **25.5% → 30.2%**（envvar 3.5→26.4%、quickedit 14.1→53.9%、items 17.2→45.4%、project 16.8→49.1%、crud 19.3→58.6%、stunsync 7.9→31.4%） | `go build/vet/test ./...` 全绿；已提交 `38c5455` |
| 2026-12-22 | P4 补测 2（配置/环境变量/SDK/daemon/shareddata，完成） | ① `config/loader_internal_test.go`：缺省配置加载、GetAddress、Postgres/SQLite DSN、`buildSQLiteDSN`、YAML 字段解析（server/auth/log/pprof/feature）、`StringList` 序列、`SupabaseConfig.Available`、Captcha 默认值；② `envvar/service_db_test.go`：非法 scope、`EnsureVirtualFile` 幂等、初始快照/快照详情解析、损坏 TOML 的 ParseError、`ReadVirtualContent` 只读往返、`domainScopeToTools`；③ `sdk/service_test.go`：`ValidateSources`、`getSdkInfo`（repo 目录版本枚举与内部目录过滤 + single）、Source CRUD/重复 409/禁用后不出现在 `SdkVersions`/删除不存在；④ `daemon/plugin_test.go`：fake `Client` 驱动 `doStatus` 回写 `last_error`、未上报规则保持原值、`GlobalClient==nil` 守卫；⑤ `shareddata/dispatch_test.go`：disabled provider 跳过、Send 失败不影响其他 provider、首个成功 provider 回填；coverage：总语句覆盖 **30.2% → 32.2%**（envvar→49.9%、sdk→50.2%、config→35.6%、daemon→45.8%） | `go build/vet/test ./...` 全绿；已提交 `31fb3b3` |
| 2026-12-22 | P4 补测 3（taskplan/proxy/portfwd 纯逻辑与仓储单测，完成） | ① `taskplan/service_logic_test.go`：任务树构建排序/HasLink、祖先过滤（名称/备注/空关键词/无命中）、FSRS 卡片生命周期（新卡→评分→应用→再次评分）、`coerceIntFields` 取整/非法 JSON 透传、`normalizePoints`（required/bonus/未分类/覆盖率重算）、`smartTruncate` 段落边界/无边界；② `proxy/service_logic_test.go`：书签建树与子节点排序/孤儿根、`isUnderArchive`（归档/普通/缺失/环）、`buildStaleBookmarks`（归档排除、max(dateAdded,lastVisit)、归档年月、排序）、历史与访问哈希去重；③ `portfwd/model_test.go`：转发规则方向默认/监听地址/IPv6/字段校验、SSH 连接默认端口/认证方式归一化/创建与更新校验/缺凭据分支、`isLocalSideListen`；coverage：总语句覆盖 **32.2% → 33.1%**（taskplan 56.2→62.4%、portfwd 42.9→45.6%、proxy 48.2→48.6%） | `go build/vet/test ./...` 全绿；已提交 `0b36d9f` |
| 2026-12-22 | P4 补测 4（框架基础设施 + dbmonitor，完成） | 补齐此前无测试的框架包与 dbmonitor：① `pagination_test.go`：Parse 默认值/越界/非法参数、Offset/New/TotalPages、SQLite 下 Paginate（含无 Model 的 Table 查询）；92.0%；② `memcache_test.go`：Set/Get/Del/容量淘汰/TTL 过期/Default 包装；100%；③ `resp_test.go`：Success/SuccessMsg/Error（4xx/5xx/非错误状态降级）/ErrorCode 负数兜底/Response 字段（code/message/requestId/timestamp）/statusToCode 映射；89.5%；④ `routehub/hub_test.go`：注册/重复与 nil panic/Registered/MountAllV1 路由生效；100%；⑤ `plugin/plugin_test.go`：空 ID 与重复登记 panic、Build 拓扑顺序/缺失依赖/循环依赖、ModelsOf/TasksOf/MountAll（禁用跳过）、StartAll/StopAll 顺序与错误传播；96.2%；⑥ `scheduler/scheduler_test.go`：任务成功/失败/panic recover/超时提示/SkipIfBusy 快速跳过/未启动状态；68.5%；⑦ `dbmonitor/dbmonitor_test.go`：合法表名校验、过滤与多字段排序、SQLite 分支 Overview/ListTableStats/TableDetailOf（列/索引/行数）、缺失表与非法表名错误；48.0% | `go build/vet/test ./...` 全绿；总语句覆盖 **33.1% → 36.2%**；本轮改动未提交（与补测 5 一并提交） |
| 2026-12-22 | P4 补测 5（异步代理并发补测，完成） | 起 4 个并行 Task 代理，按模块互不重叠补测：<br>① `shareddata` 31.3→88.7%、`svcpush` 15.9→82.2%、`stunsync` 31.4→91.5%：MQTT provider fake client 覆盖生命周期/收发/订阅/tick、Supabase provider（`tick`/熔断/状态）与 repository/Service 边界；svcpush bundle 推送与信号合并；stunsync HTTP 注入路径与解析。为可测性做 3 处**行为不变**小重构：`shareddata/supabase.go` 抽出 `supabaseClient` 接口+provider 变量、`svcpush.go` 抽出 `pushBundle(svc)`、`stunsync.go` 抽出 `runWith(svc)` 与 `httpDo` 变量；<br>② `daemon` 45.8→94.6%、`dbmonitor` 48.0→71.9%、`scheduler` 68.5→100%：Client 非 200/非法 JSON/超时、SyncAndCheck 全分支、BuildSyncRequest 过滤/排序/凭据、mock HTTP 驱动 start/stop；dbmonitor HTTP 路由契约（sqlite 配置分支）与分页/排序/错误；scheduler StartBuiltin 完整生命周期、RunOnStart、SkipIfBusy=false 排队、状态与清理；<br>③ `envelope` 28.4→100%、`web` 49.7→98%、`crud` 58.6→91%、`httpx` 62.5→100%：信封解析/Bind/ID/Meta/RequestID、Context 方法/分组/中间件/gzip 边界、CRUD Filterable/fail/hook 兼容/status/batch 边界、InternalError/UpstreamError/ParseID；<br>④ `taskplan` 59.6→78.3%、`portfwd` 45.6→69.9%、`proxy` 48.6→80.2%：调度扫描/延期/完成/统计、service 规则校验/状态切换/Prune/响应映射（daemon fake 注入）、favicon 抓取任务/缓存/HTTP 用内存 RoundTripper 覆盖 | `go build/vet/test ./...` 全绿；总语句覆盖 **36.2% → 50.5%**；已提交 `b7574b0` |
| 2026-12-22 | L-1 阶段 1（框架 ctx + taskplan 全链路 ctx，完成） | ① `framework/crud`：新增 `requestDB(c)`（`config.DB()` + `WithContext(c.Request.Context())`），list/get/create/update/delete/batchCreate/batchDelete 全部改为使用请求 ctx；`ToggleOpts` 新增可选 `SetterCtx(ctx,id,status)`，`statusAction` 优先调用并回退 `Setter`；新增 `crud_toggle_ctx_test.go` 验证 ctx 透传与优先级；框架内不再依赖 `config.GetDB()`。② `taskplan`：`repository.go` / `repository_task.go` 全部 DB 函数增加 `ctx` 首参，`db(ctx)` 返回 `WithContext(ctx)`；`service_plan` / `service_task` / `service_review` / `service_stats` 中所有触达 DB 的 service（含 `generateTask/finishTask/sweep*/generateRevisitTask/BatchUpdatePlans/buildScoreContext/...`）增加 `ctx` 并逐层传递；`handler.go` / `handler_stats.go` 统一传 `c.Request.Context()`；`plugin.go` 调度任务传 TaskSpec `ctx`；`client.go` `fetchRawContent` 改用 `NewRequestWithContext`；`systemjob` `/sweep` 传请求 ctx；同步更新 `taskplan_coverage_test.go` 调用，新增 `taskplan_ctx_test.go` 验证已取消 ctx 下仓储/服务返回错误、正常 ctx 可用 | `go build/vet/test ./...` 全绿；已提交 `f3f07f8` |
| 2026-12-22 | L-1 阶段 2（proxy ctx，完成） | `repository.go` 的 8 个数据访问函数（书签全量替换/树/常用/待归档/按设备列出、历史查询/upsert、访问 upsert）全部增加 `ctx` 首参，`db(ctx)` 返回 `WithContext(ctx)`；`bookmark.go`/`browser.go` handler 统一传 `c.Request.Context()`；`balance`/`weather`/`favicon` 的 HTTP 调用此前已使用请求 ctx；同步更新 `proxy_coverage_test.go` 直接调用并新增 `proxy_ctx_test.go`（已取消 ctx 下仓储返回错误、正常 ctx 可用、HTTP handler 在请求 ctx 取消时返回统一 500 信封） | `go build/vet/test ./...` 与 `go test -race ./internal/domain/proxy` 通过；已提交 `e2b3c3d` |
| 2026-12-22 | L-1 阶段 3（portfwd ctx，完成） | `repository.go` 9 个 DB 函数增加 `ctx` 首参并 `db(ctx)` 注入 `WithContext`；`service.go`：`SetForwardStatus(ctx,id,enable)`、`TestSshConn(ctx,id)`、`PruneAutoForwards(ctx,source,keep)` 接入 ctx，`handler.go` 的 `pfToggle` 改用 `ToggleOpts.SetterCtx`、`doTestSsh` 传请求 ctx（hook 适配函数暂无 ctx 入参，内部用 `context.Background()`，待后续扩展 crud hooks ctx 变体时替换）；`selfheal.go` 传调度 ctx；`svcpull` 侧对已改为 ctx 的 portfwd 仓储调用补 `context.Background()`（svcpull 自身 ctx 后续接入）；同步更新 `service_coverage_test.go`，新增 `ctx_test.go`（已取消 ctx 下仓储/SetForwardStatus 返回错误、CRUD status 路由在取消 ctx 下返回统一 500 信封） | `go build/vet/test ./...` 与 `go test -race ./internal/domain/portfwd ./internal/platform/svcpull` 通过；已提交 `46351c0` |
| 2026-12-22 | L-1 阶段 4（CRUD 模块：standarddata/filelink/dict，完成） | `standarddata`：repository `FindActiveByID(ctx,...)`/`SetStatus(ctx,...)`/`db(ctx)`，service `ToggleStatus(ctx,...)`，handler ToggleOpts 改用 `SetterCtx`；`filelink`：repository `findByID/updateStatus` 加 ctx，service `GetLinkStatus/SetStatus/ToggleStatus` 加 ctx，handler `statusOfV1` 传请求 ctx 且 Toggle 改 `SetterCtx`；`dict`：repository 全部 6 个查询/状态函数加 ctx，service `SetDictTypeStatus/SetDictDataStatus/BuildTree/ListOptions` 加 ctx，handler 两处 Toggle 改 `SetterCtx` 且 tree/options 传请求 ctx；同步更新 `dict/repository_test.go` 直接调用，各模块新增 `ctx_test.go` 验证取消 ctx 返回错误与正常 ctx 可用 | `go build/vet/test ./...` 与 `-race` 通过；本轮改动未提交 |

## 附录 A：基线明细

### A1. `config.GetDB()` 出现位置（业务/平台层，不含 framework 自身与 `app`）

| 文件 | 次数 | 处理批次 |
|---|---|---|
| `internal/domain/proxy/bookmark.go` | 7 | B |
| `internal/domain/proxy/browser.go` | 4 | B |
| `internal/platform/stunpf/stunpf.go` | 4 | D |
| `internal/platform/svcpull/svcpull.go` | 3 | D |
| `internal/platform/daemon/build.go` | 2 | D |
| `internal/platform/daemon/plugin.go` | 1 | D |
| `internal/framework/apilog/service.go` | 1 | F |
| `internal/domain/systemjob/systemjob.go` | 1 | F |

> 其余在 framework 内部（`crud/handler.go` 8、`datacache/repository.go` 2、`dbmonitor` 2）与 `app.go` 1，属基线允许/组合根范围，改造时评估是否收口。

### A2. 超大文件（>450 行，不含 `cmd/`）

| 行数 | 文件 | 批次 |
|---|---|---|
| 1109 | `internal/domain/taskplan/service.go` | A |
| 596 | `internal/domain/portfwd/forwarder.go` | C |
| 499 | `internal/domain/taskplan/repository.go` | A |
| 481 | `internal/platform/svcpull/svcpull.go` | D |
| 463 | `internal/platform/shareddata/mqttprovider.go` | D |
| 456 | `internal/domain/proxy/favicon.go` | B |

### A3. 业务代码中 `ShouldBindJSON` 位置

- `internal/domain/taskplan/handler.go:19, 68, 164, 234, 253, 269`
- `internal/domain/captcha/handler.go:44, 88, 139, 178`
- （另：`envelope.go:74` 与 `web.go:118` 是框架兼容实现，保留）

### A4. `context.Background()/TODO()` 位置

共 31 处（`app.go`、`cronjob/executor.go`、`portfwd/client.go`、`portfwd/forwarder.go` ×5、`portfwd/service.go` ×3、`proxy/favicon.go`、`systemjob`、`scheduler`、`daemon/plugin.go` ×7、`shareddata` ×4、`stunsync`、`svcpull`、`svcpush`、`pkg/tools/port_forwarding.go`）。随 P1-2 与 P3 逐批接 `ctx`。

### A5. 已知偏离（`MODULE_INDEX.md` §5 相关）

- 空壳插件：`dashboard`、`polyform`、`sshconn`。
- 插件注册位置：`framework/datacache`、`framework/dbmonitor` 注册写在 `handler.go`。
- 文档口径：`MODULE_INDEX.md` 计 16 业务 / 5 平台 / 21 插件，实际 18 / 8 / 26；缺 `captcha`、`svcregistry`、`shareddata`、`svcpull`、`svcpush`、`daemon`。
- `docs/接口规范.md` 为历史草案，不是当前契约。

## 附录 B：遗留清单（过程中登记，随进展更新）

| 编号 | 发现日期 | 模块 | 描述 | 状态 |
|---|---|---|---|---|
| L-1 | 2026-12-22 | 全模块 | service/repository 尚未统一接入请求 `ctx`（P1-2 遗留）。**进展**：框架 `crud` 已用 `requestDB(c)` 绑定请求 ctx（list/get/create/update/delete/batch/status）并新增可选 `ToggleOpts.SetterCtx`；`taskplan` 已完成 repository/service/handler/调度链路 ctx 透传（含 `fetchRawContent` 使用 `NewRequestWithContext`，`generateRevisitTask`/`BatchUpdatePlans` 等新功能一并接入）；`proxy` 已完成仓储/HTTP handler ctx 接入；`portfwd` 已完成仓储/主要 service/handler ctx 接入（hook 适配函数与 svcpull 调用暂用 `context.Background()`）；`standarddata` / `filelink` / `dict` 已完成仓储 + service + handler（`SetterCtx`）接入。其余模块待续 | 进行中 |
| L-2 | 2026-12-22 | CRUD 模块（items/quickedit/envvar/project/sdk 等） | 批 E 以数据访问收口 + 契约测试为主；部分 handler/service 内的业务逻辑尚未进一步下沉/瘦身 | 待办 |

> AI生成
