# 模块索引（Module Index）

> 本文件是 chaos-lib 的「地图」，也是 **功能 → 后端模块 → 前端插件 → 路由 → API 前缀的唯一落点索引**；其他文档只引用本表，不重复维护清单。
> 分工：`README.md` 看全景与快速上手，`AGENTS.md` 是硬性规则权威，`docs/architecture.md` 只讲架构机制，配置字段以 `chaos-go/configs/config.example.yaml` 为准。
> 所有路径均按真实代码核对（2026-12-22）。约定之外的结构性偏离集中记录在 §5。
>
> **相关文档（同一 `docs/` 下）**：
> - `docs/architecture.md` — 系统拓扑、请求生命周期、插件机制、硬约束速记（一页纸心智模型）。
> - `docs/接口规范.md` — 早期 POST+Action 设计草稿，**不是当前契约**；实际信封与错误码以 `internal/framework/envelope`、`resp`、`httpx` 及 `chaos-ui/src/utils/request.ts` 为准。`chaos-ui/src/utils/request.ts` 等处注释仍沿用「仓库《接口规范.md》」的历史称呼，文件实际位于 `docs/`。

## 0. 怎么用这份索引

- 已知**功能名** → 查 §1 主表，得到后端/前端路径。
- 已知**后端包名**（如 `internal/domain/taskplan`）→ 直接开对应目录，按 `handler.go / service.go / repository.go / model.go / plugin.go / dto.go` 取文件（见 `AGENTS.md` 分层契约）。
- 已知**前端路由**（如 `/bookmarks`）→ 反查 §1 的「前端路由」列，或 `chaos-ui/src/router/index.ts`（`collectRoutes()` 汇总所有插件路由）。
- 已知**API 前缀** → 默认规则：模块名 kebab-case 即 `POST /api/v1/<prefix>/<action>`，实现见 `chaos-ui/src/utils/request.ts` 与各插件 `api.ts`。多资源模块会拆分前缀。

## 1. 功能 → 模块 → 路由 主表

| 功能 | 后端模块（路径） | 插件分类 | 前端插件（路径） | 前端路由 | API 前缀 | 备注 |
|------|------------------|----------|------------------|----------|----------|------|
| 任务管理（项目树/类型/工作流） | `internal/domain/taskflow` | 业务 | `src/plugins/taskflow` | `/taskflow/tasks` | `taskflow` | 类型注册表 + 排期策略 + 执行实例 |
| 今日待办 | `internal/domain/taskflow` | 业务 | `src/plugins/taskflow` | `/taskflow/today` | `taskflow` | 待做/未来视图 + 中心面板复习 |
| FSRS 间隔复习 | `internal/domain/taskflow`（`fsrs.go`） | 业务 | `src/plugins/taskflow` | `/taskflow/today` | `taskflow` | AI 评分走 `platform/deepseek` |
| 定时任务（robfig/cron） | `internal/domain/cronjob` | 业务 | `src/plugins/cronjob` | `/cronJob` | `cron-job` | 独立模块，与 taskflow 无耦合 |
| 看板统计 | `internal/domain/dashboard`（元数据空壳，无路由/模型；统计接口在 `taskflow`） | 业务 | `src/plugins/dashboard` | `/dashboard` | — | ECharts，前端辅助 `plugins/echarts` |
| 项目管理（含回收站） | `internal/domain/project` | 业务 | `src/plugins/project` | `/projectManage` | `project` | |
| 文件连接（Junction） | `internal/domain/filelink` | 业务 | `src/plugins/filelink` | `/fileLink` | `file-link` | 开关 `FEATURE_FILE_LINK` |
| 环境变量管理 | `internal/domain/envvar` | 业务 | `src/plugins/envvar` | `/environment` | `env-var` | TOML 快照 |
| 快捷编辑 | `internal/domain/quickedit` | 业务 | `src/plugins/quickedit` | `/quickEdit` | `quick-edit` | Monaco + 快照回滚 |
| SDK 版本切换 | `internal/domain/sdk` | 业务 | `src/plugins/sdk` | `/sdk` | `sdk` | 符号链接切换 |
| SSH 连接管理 | `internal/domain/sshconn`（仅登记元数据，接口随 `portfwd` 挂载） | 业务 | `src/plugins/sshconn` | `/sshConn` | `ssh-conn` | 凭据仅后端使用、响应脱敏 |
| SSH 端口转发 | `internal/domain/portfwd` | 业务 | `src/plugins/portfwd` | `/portForward` | `port-fwd` | 转发规则 |
| 数据监控（只读自省） | `internal/framework/dbmonitor` | 框架 | `src/plugins/dbmonitor` | `/databaseMonitor` | `db-monitor` | 双后端兼容 |
| 数据缓存 | `internal/framework/datacache` | 框架 | `src/plugins/datacache` | `/dataCache` | `data-cache` | 缓存条目 CRUD 与统计 |
| 数据字典（枚举中心） | `internal/domain/dict` | 业务 | `src/plugins/datadict` | `/dataDict` | `dict-types` / `dict-data` | **命名别名：dict ↔ datadict**（两个资源前缀） |
| 验证码识别（油猴脚本） | `internal/domain/captcha` | 业务 | （无前端插件，油猴脚本直连） | — | `captcha-server` | 正常规则/黑名单 + `/hello` 转发外部 ddddocr |
| 家庭财务 * | `internal/domain/finance` | 业务 | `src/plugins/finance` | `/finance/dashboard`、`/finance/transactions`（`/finance` 重定向）、`/finance/reconcile`、`/finance/accounts`、`/finance/assets` | `finance-accounts` / `finance-observes` / `finance-installments` / `finance-categories` / `finance-transactions` / `finance-deposits` / `finance-debts` / `finance-incomes` / `finance-assets` / `finance-import` / `finance-dashboard` / `finance-links` | 10 张 `finance_` 前缀表（含余额观察点与交易划转关联表，推算余额随导入自动重算）；前端已有看板 / 明细（含导入 + 划转关联标记）/ 余额核对（观察点）/ 账户管理（含分期）/ 物品资产（类目与位置字典下拉、状况筛选、折旧汇总）视图，收入 / 存款 / 债务待扩展；原「个人物品」已下线，数据迁入 `finance_assets` |
| 标准数据 * | `internal/domain/standarddata` | 业务 | `src/plugins/standarddata` | `/standardData` | `standard-data` | README 功能一览未逐条列出 |
| 书签管理 | `internal/domain/proxy`（`bookmark.go`） | 业务 | `src/plugins/proxy` | `/bookmarks` | `bookmark` | 经浏览器扩展直连本机 |
| 浏览器历史 / 数据采集 | `internal/domain/proxy` | 业务 | `src/plugins/proxy` | `/browserHistory`（hidden） | `history` | 同一 proxy 模块 |
| 天气 / DeepSeek 余额代理 | `internal/domain/proxy` | 业务 | `src/plugins/proxy` | （藏在 proxy 页） | `proxy` | 百度天气 / 余额查询 |
| 格式转换 | `internal/domain/polyform` | 业务 | `src/plugins/polyform` | `/polyform` | `polyform` | polyform-tools |
| 数据共享中心（多 Provider 消息通道） | `internal/platform/shareddata`（原 `mqttsync`） | 平台（插件） | `src/plugins/shareddata` | `/shareddata` | `shareddata` | MQTT / Supabase / Webhook 等 Provider；AES 加密、按 Provider 节流 |
| 服务注册中心 | `internal/domain/svcregistry` + `platform/svcpush` / `svcpull` | 业务 + 平台（插件） | `src/plugins/svcregistry` | `/svcRegistry` | `service-registries` | 变更经 shareddata 广播，客户端自动建/清理 SSH 转发 |
| STUN 规则 / 端口转发同步 | `internal/platform/stunsync` / `internal/platform/stunpf` | 平台（插件） | （无） | （无） | （无） | 只声明内置 `Tasks`，不挂路由、不落 cronjob 表 |
| 端口转发 daemon 客户端 | `internal/platform/daemon` | 平台（插件） | （无） | （无） | （无） | 与 chaos-daemon HTTP 协议交互；未配置 `portfwd.daemon_addr` 时不启动 |
| 通知推送（Toast/WxPusher） | `pkg/tools/alarm` | 工具 | （无） | （无） | （无） | 工具层，无独立模块/页面 |
| Supabase 数据通道 | `internal/platform/supabase` | 平台（适配器） | （无） | （无） | （无） | 仅后端客户端，非插件、无路由 |
| 系统周期任务 | `internal/domain/systemjob` | 业务 | （无） | （无） | （无） | 后台调度，无 UI |
| 旧地址兼容 | （无） | — | `src/plugins/taskflow` | `/taskPlan`、`/pendingTask`、`/task` → taskflow | （无） | hidden，仅重定向（taskplan 已删除） |

> `*` = README 功能一览未逐条列出（已指向本表）。`hidden` = 不进侧边菜单但仍可访问。

## 2. 后端包分类（快速清点）

`chaos-go/` 下按「是否是插件」分三类，AI 找文件时先定类：

| 分类 | 目录 | 是否插件（`init()` 调 `plugin.Register`） | 数量 | 成员 |
|------|------|------------------------------------------|------|------|
| 业务模块 | `internal/domain/<x>` | 是 | 18 | taskflow, project, envvar, filelink, quickedit, proxy, portfwd, cronjob, **finance**, dict, sdk, polyform, standarddata, systemjob, dashboard, sshconn, captcha, svcregistry |
| 框架基础设施 | `internal/framework/<x>` | 部分（dbmonitor, datacache 是插件，其余为基类/中间件/测试辅助） | 2 插件 + 16 基件 | web, router, routehub, plugin, config, crud, envelope, resp, httpx, httpclient, middleware, pagination, scheduler, apilog, memcache, testutil, **dbmonitor**, **datacache** |
| 平台集成 | `internal/platform/<x>` | 6 个插件（shareddata/stunpf/stunsync/svcpull/svcpush/daemon；其中 stunpf/stunsync 只声明内置任务、不挂路由） | 6 插件 + 2 适配器 | **shareddata**、**stunpf**、**stunsync**、**svcpull**、**svcpush**、**daemon**, deepseek, supabase |
| 宿主工具 | `pkg/tools` | 否 | 10 组（16 个 `.go`） | alarm, db, env_var, file_link, http, port_forwarding, project_fs, shell, uuid, util（部分含 `_windows`/`_other` 平台变体） |

> 注册插件合计 = 18（业务）+ 2（框架）+ 6（平台）= **26**（上表加粗者）。`internal/app/app.go` 用 blank import 拉起插件 `init()`；少数需要直接调用的包（`envvar`、`quickedit`、`apilog`）用普通 import。

## 3. 前端结构（chaos-ui/src）

| 目录 | 作用 | 对应后端 |
|------|------|----------|
| `plugins/<name>/` | 业务插件：`api.ts`（接口门户）+ `<Name>.vue`（页面）+ `index.ts`（`registerPlugin` 登记 `routes`）；5 个存量插件未拆 `api.ts`（见 §5） | 与后端模块大体对应，非严格 1:1（见 §1，别名 dict↔datadict） |
| `plugins/echarts/` | 能力型插件（`routes: []`），仅 `install` 注册全局 ECharts，**无页面** | 前端辅助，无后端模块 |
| `plugins/index.ts` `registry.ts` `types.ts` | 插件登记中枢；`collectRoutes()` 汇总所有 `routes` 进 `router/index.ts` | — |
| `views/` | 应用级路由页：`Home.vue`( `/` )、`Example.vue`( `/example` hidden )、`MobileBoard.vue`( `/board` fullscreen )；另有 `Search.vue` + `search-engine-dropdown.ts` 为命令面板的全局搜索浮层，由 `App.vue` 直接引用，**不进路由表** | — |
| `components/` `composables/` `utils/` `router/` `theme.ts` | 通用组件（DataTable 等，含存量业务组件）、`useRestApi`/`useCrudAction`、`request`/`message`、路由汇总、主题 | — |

前端插件目录（21 个 = 20 个页面插件 + 能力型 `echarts`）：bookmark-cleanup, cronjob, dashboard, datacache, datadict, dbmonitor, echarts, envvar, **finance**, filelink, polyform, portfwd, project, proxy, quickedit, sdk, shareddata, sshconn, standarddata, svcregistry, taskflow。

## 4. 跨模块 / 外部边界（AI 易错点）

- **命名别名**：后端 `dict` ↔ 前端 `datadict`；API 前缀进一步拆为 `dict-types` / `dict-data`（两类资源）。
- **一对多**：`taskflow` 一个后端模块支撑 `/taskflow/today` + `/taskflow/tasks` 两个前端页（统计并入 `/dashboard`）；`proxy` 一个后端模块支撑 `/bookmarks` + `/browserHistory` + 天气/余额；`sshconn` / `portfwd` 各有独立前端页（`/sshConn` / `/portForward`），但后端 SSH 连接接口随 `portfwd` 挂载。
- **平台集成不全是「纯适配器」**：`shareddata` / `daemon` / `svcpull` / `svcpush` / `stunpf` / `stunsync` 都有 `plugin.go`，其中 `stunpf` / `stunsync` 只声明内置周期任务、**不注册路由**；只有 `deepseek` / `supabase` 是无 `plugin.go` 的按需调用客户端。别在平台目录里找 `RegisterV1`。
- **通知没有独立模块**：`WxPusher` / Windows Toast 实现在 `pkg/tools/alarm.go`，由其他模块调用，无前端页面。
- **浏览器扩展**：`chaos-browser-extension/` 是独立可部署件，作为客户端直连后端 `proxy` 模块的 `/bookmarks`、`/history` 等接口；它本身不含业务后端逻辑。
- **软依赖示例**：`taskflow` 的 AI 评分依赖 `platform/deepseek`（直接 import 客户端；旧 taskplan 曾以 `Meta.SoftDeps` 注入）。

## 5. 已知偏离约定（待收敛）

以下为代码仍偏离 `AGENTS.md` 的结构性事实，改动相关模块前先确认；文档之间已对齐，不再列为差异。

- **前端插件契约（已收敛）**：页面插件均已拆出 `api.ts`（`polyform` 纯本地转换豁免、`echarts` 为能力插件），`src/utils/api.ts` 已删除；剩余：`src/utils/polyform*.ts` 是业务逻辑却放在通用目录；`src/components/` 含复习类业务组件（CenterPreview / ReviewDialog / ReviewAiPanel，已接 taskflow）。前端底座与质量约束见 `docs/chaos-ui-refactor.md` §6.1。
- **元数据空壳后端插件（有意保留）**：`dashboard` / `polyform` / `sshconn` 仅登记插件元数据（包级注释已说明），能力分别落在 `domain/taskflow`（统计）、前端格式转换工具、`domain/portfwd`（SSH 接口）；不注册路由与模型。
- **插件注册位置（已收敛）**：全部注册点均在各自包的 `plugin.go`（含框架 `dbmonitor`/`datacache` 与 `captcha`）。
- **重复文件**：`chaos-ui/src/views/Search.vue` 与 `chaos-browser-extension/entrypoints/newtab/Search.vue`（及 `search-engine-dropdown.ts`）同源重复；`chaos-go/cmd/test/` 为被 `.gitignore` 忽略的本地一次性脚本（不再入库、不参与构建，归档于本地 `.temp/archived/`）。
- **家庭财务前端已就绪 5 个视图**：`src/plugins/finance` 有 `/finance/dashboard` 看板（月度三图 / 下月账单 / 家底，账户侧仅 real，总资产含借记 + 储蓄 + 理财，月支出为毛支出口径并排除已关联内部划转）、`/finance/transactions` 明细（`/finance` 重定向至此；含 4 平台 + 3 家银行流水导入、内部划转关联标记与手动 / 自动配对）、`/finance/reconcile` 余额核对（观察点模型）、`/finance/accounts` 账户管理（含分期 / 挂载）、`/finance/assets` 物品资产（类目 / 位置沿用数据字典、状况筛选与归档、折旧汇总）；收入 / 存款 / 债务的前端视图待扩展，后端接口已全部可用。原 `items` 个人物品模块已下线（旧表保留归档），物品数据由 `chaos-go/cmd/migrate-items` 迁入 `finance_assets`。
- **命名不一致**：后端 `dict` ↔ 前端 `datadict`；`repo_postgres.go` 等文件命名变体；前端路由 camelCase（`/dataDict`、`/standardData`、`/taskPlan`）与后端全小写模块名不同。
- **历史草案**：`docs/接口规范.md` 是落地前的设计草稿，非当前契约；部分代码注释仍称其位于仓库根。

> AI生成
