# chaos-lib

自托管的个人工具箱：Go 后端（自研 Web 框架 + GORM）+ Vue 3 前端，覆盖任务与间隔复习、项目管理、服务注册与自动端口转发、数据共享、环境变量、快捷编辑、SDK 版本切换、浏览器书签 / 历史等日常开发场景。前端构建产物外置为 exe 同目录的 `ui/`，后端启动时从 `CHAOS_UI_DIR` 或 `./ui` 读取，默认使用 PostgreSQL（也可切 SQLite）。

> **文档分工（单一事实源）**：`AGENTS.md` 是硬性规则权威；`docs/MODULE_INDEX.md` 是「功能 → 后端模块 → 前端插件 → 路由」的唯一落点索引；`docs/architecture.md` 只讲架构机制；`chaos-go/configs/config.example.yaml` 与 `chaos-go/CONFIG.md` 是配置字段权威。本 README 只做全景介绍与快速上手，不重复维护模块清单。文档之间冲突时，以代码和上述权威文件为准。

## 功能一览

- **📋 任务管理**：taskflow 新一代任务流（`internal/domain/taskflow`）：项目树 + 类型注册表（待办/工作项/记忆卡/重读/习惯打卡/周期汇报）× 排期策略（一次性/cron/固定间隔/FSRS）× 业务工作流；执行实例承载待办/延期/逾期/统计，活动日志全程跟踪；旧 taskplan 已下线（数据已迁移）
- **🕒 定时任务**：用户可编辑的 cron / HTTP / 命令任务（`internal/domain/cronjob`），按表达式在后台触发并记录运行日志；插件自带的周期任务（任务扫描、端口转发自愈、STUN 同步、服务推拉、日志清理）由 `framework/scheduler` 直接调度，不落库、前端只读展示
- **📖 FSRS 间隔复习**：基于官方 `go-fsrs` 实现，按遗忘曲线计算下次最佳复习时间，支持 AI 评分辅助（`internal/domain/taskflow/fsrs.go` 全量持久化卡片状态）
- **📊 看板**：任务概览、每日 / 活跃 / 贡献统计（ECharts）
- **📁 项目管理**：按 ProjectGroup / Project 组织本地项目，记录 Git URL 与访问时间；移动（同卷 rename / 跨卷 copy）、访问、删除
- **🔗 文件连接**：管理 Windows 目录联接（Junction），创建 / 删除 / 切换 / 状态检测；支持一键搬迁目录释放空间（异步任务 + 进度 + 占用探测）（功能开关 `feature.file_link`）
- **⚙️ 环境变量管理**：读取系统 + 用户环境变量，增量修改（Set / Unset / Path 增删改），每次操作写入 TOML 快照并可查阅历史
- **✏️ 快捷编辑**：登记文件 → 编辑保存（自动快照）→ 回滚到任意历史版本；内嵌 Monaco 编辑器（含 diff），环境变量以「虚拟文件」形式接入
- **📦 SDK 版本切换**：管理 JDK / Maven / Python / Llama 多版本来源，通过符号链接一键切换
- **🔌 SSH 端口转发**：SSH 连接管理（凭据仅后端使用、响应脱敏）+ local(`ssh -L`) / remote(`ssh -R`) / direct 三种转发规则；跳板连接自动推断（本机唯一连接或按 Host / Name 匹配），规则记录来源（manual / svcreg / stun）并支持定时自愈
- **🌐 服务注册中心**：登记「统一端口 → 服务节点（跳板机视角地址）→ 内部端口」、暴露方式（本地 `-L` / SSH 服务器侧 `-R`）与暴露节点（remote 专用 `node_id`），变更经数据共享通道广播；客户端自动拉取并建立对应 SSH 转发（`-L` 由各节点建、用 `localhost:<统一端口>` 访问；`-R` 仅暴露节点在 SSH 服务器侧监听统一端口）（`svcregistry` + `svcpush` / `svcpull`）
- **🗄️ 数据监控**：只读自省当前库内表名、行数、表/索引/合计大小、索引数，以及 PostgreSQL 下的扫描与维护统计（兼容 SQLite / PostgreSQL 双后端）
- **🗂️ 数据字典**：企业级枚举中心，统一管理「存放位置 / 物品分类 / 购入来源」等字典类型与数据项（支持父子级），其他模块按「类型编码 + 值」引用，便于把零散字典收敛到一处
- **💰 家庭财务**：财务看板（月度收支、下月账单、家底）、余额观察点核对、多平台账单导入与内部划转配对、账户管理（含分期）、物品资产台账（类目 / 位置字典下拉、状况、折旧与汇总）
- **🔖 书签与历史**：浏览器扩展上报书签树与历史，首页展示书签栏、常用书签与最近历史，支持按标题 / URL 即时筛选（服务端只读，不提供增删改）
- **🔄 格式转换**：JSON / YAML / CSV / XML / INI / CBOR（HEX）/ Java Class / Go Struct 等格式互转，支持自动转换、格式化、格式交换、文件上传与结果复制 / 下载
- **📡 数据共享中心**：多 Provider 统一消息通道（MQTT 即时 + Supabase 持久化），支持 AES-256-GCM 加密、Per-Provider 发送节流、webhook 入站、按 topic 软删除与连接状态监控
- **🧩 验证码识别**：面向油猴脚本的规则服务（正常规则 / 黑名单），`captcha-server/hello` 转发到外部 ddddocr 服务；浏览器扩展弹窗可从 `alerts/verification-code` 主题一键提取并复制验证码
- **🔔 通知推送**：Windows 系统 Toast + WxPusher 消息推送
- **📡 数据采集与代理**：浏览器历史记录采集、站点 favicon 代理与缓存、DeepSeek 余额查询、百度天气代理
- **🖥️ 界面能力**：终端风格布局、命令面板（Ctrl+K）、主题切换（dark 默认 / paper 暖纸护眼）、分组可折叠侧栏、统一设计令牌（见 [`docs/ui-tokens.md`](docs/ui-tokens.md)）、全屏手机看板（`/board`）
- **☁️ Supabase 数据通道**：基于 PostgREST 的云端读写客户端（表名白名单、凭据仅走 `apikey` 头、更新删除强制带过滤），不对外暴露 HTTP 路由，同时作为数据共享的一个 Provider
- **🧾 运行日志**：运行日志按天轮转（`log.file_path` + `log.retention_days`）；接口访问日志落库（`api_logs`），由内置任务定期清理过期记录

> 完整功能清单与模块落点（含家庭财务、标准数据、数据缓存等）见 [`docs/MODULE_INDEX.md`](docs/MODULE_INDEX.md) §1（已按代码核对）。

## 截图展示

> 下列截图为旧版界面留档，最新版本（dark 默认 / paper 暖纸、分组可折叠侧栏）的截图待连后端环境后重新生成。

<p align="center"><b>📊 看板</b></p>
<p align="center"><img src="docs/screenshots/dashboard.png" alt="看板" width="1920" /></p>

<p align="center"><b>📋 任务管理（含 FSRS 复习）</b></p>
<p align="center"><img src="docs/screenshots/tasks.png" alt="任务管理" width="1920" /></p>

<p align="center"><b>⚙️ 环境变量管理</b></p>
<p align="center"><img src="docs/screenshots/env-variables.png" alt="环境变量" width="1920" /></p>

<p align="center"><b>✏️ 快捷编辑</b></p>
<p align="center"><img src="docs/screenshots/quick-edit.png" alt="快速编辑" width="1920" /></p>

<p align="center"><b>🔗 文件连接</b></p>
<p align="center"><img src="docs/screenshots/file-links.png" alt="文件连接" width="1920" /></p>

<p align="center"><b>📁 项目管理</b></p>
<p align="center"><img src="docs/screenshots/project-manage.png" alt="项目管理" width="1920" /></p>

<p align="center"><b>📦 SDK 版本切换</b></p>
<p align="center"><img src="docs/screenshots/sdk.png" alt="SDK版本" width="1920" /></p>

<p align="center"><b>🗄️ 数据监控</b></p>
<p align="center"><img src="docs/screenshots/database-monitor.png" alt="数据监控" width="1920" /></p>

<p align="center"><b>📡 端口转发</b></p>
<p align="center"><img src="docs/screenshots/port-forward.png" alt="端口转发" width="1920" /></p>

<p align="center"><b>🔄 格式转换</b></p>
<p align="center"><img src="docs/screenshots/polyform.png" alt="格式转换" width="1920" /></p>

## 技术栈

| 层 | 技术 |
|---|------|
| 后端 | Go 1.27 + 自研 Web 框架（`net/http` 封装，替代 Gin）+ GORM 1.31（gzip 压缩、内置 pprof） |
| 前端 | Vue 3 + TypeScript + Vite 8 + Element Plus + ECharts 6 + Monaco Editor |
| 数据库 | PostgreSQL（`gorm.io/driver/postgres`，默认）/ SQLite3（`glebarez/sqlite`） |
| 任务调度 | robfig/cron v3（用户任务）+ 内置 `framework/scheduler`（插件声明周期任务） |
| 其他 | 后端：`go-fsrs`（间隔复习算法）、`x/crypto/ssh`（端口转发）、`eclipse/paho.mqtt.golang`（数据共享 MQTT Provider）、`gorilla/websocket`、`go-toml`（快照）、`x/sys`（Windows API）；前端：markdown-it + DOMPurify、date-fns、polyform-tools（格式转换） |

## 快速开始

准备工作：Go 1.27+（见 `chaos-go/go.mod`）、pnpm。

### 后端

```bash
cd chaos-go

# 复制配置模板
cp configs/config.example.yaml configs/config.yaml

# 运行（自动建表）
go run cmd/server/main.go

# 或构建
go build -o chaos-go.exe ./cmd/server
```

### 前端

```bash
cd chaos-ui
pnpm install
pnpm dev        # 开发模式，/api 代理到 http://localhost:8080
pnpm build      # 构建到 dist/
```

后端**不内嵌前端**：启动时从 `CHAOS_UI_DIR` 环境变量或 exe 同目录的 `ui/` 读取静态资源（见 `chaos-go/cmd/server/main.go` 的 `resolveUIFS`）。前端改动只需重新 `pnpm build` 并重拷 `dist/`，无需重编后端二进制。

### 一键部署（Windows）

`scripts/chaos.deploy.ps1`：并行构建前端（`chaos-ui`）与浏览器扩展（`chaos-browser-extension`）→ 前端产物拷到 exe 同目录 `ui/`、扩展产物拷到部署目录下的 `chrome-mv3/` → `go build` 输出二进制 → `nssm restart chaos` 重启服务。具体输出目录以脚本内的配置为准。

## 配置

| 配置项（YAML 路径） | 说明 | 默认值 |
|--------------------|------|--------|
| `server.host` | HTTP 监听地址 | `0.0.0.0` |
| `server.port` | HTTP 服务端口 | `8080` |
| `server.request_timeout_sec` | 单请求上下文超时（秒） | `60` |
| `server.slow_request_ms` | 慢请求日志告警阈值（毫秒） | `1000` |
| `db.type` | 数据库类型：`postgres` / `sqlite` | `postgres` |
| `db.host` / `db.port` / `db.user` / `db.password` / `db.name` / `db.sslmode` | PostgreSQL 连接（type=postgres 时生效） | `localhost` / `5432` / `postgres` / - / `chaos` / `disable` |
| `db.path` | SQLite 文件路径（type=sqlite 时生效） | `data/chaos.db` |
| `pprof.enabled` / `pprof.host` / `pprof.port` | 性能分析开关与地址 | `false` / `127.0.0.1` / `6060` |
| `log.level` | 日志级别 | `info` |
| `log.file_path` / `log.to_file` / `log.to_console` | 日志文件基础路径与输出开关（文件名自动追加 `-YYYY-MM-DD`） | `logs/app.log` / `true` / `true` |
| `log.retention_days` | 日志保留天数（`0` 或负数不清理） | `15` |
| `feature.file_link` | 文件连接功能开关 | `true` |
| `feature.cron_shell` | 定时任务「执行命令/脚本」动作总开关（危险能力，默认关闭） | `false` |
| `deepseek.api_key` | DeepSeek 密钥（余额查询 / AI 评分，可选） | - |
| `baidu.ak` | 百度地图 AK（手机看板天气，可选） | - |
| `lucky.open_token` | Lucky STUN 规则同步令牌（数据共享可用时生效） | - |
| `lucky.sync_interval_sec` | Lucky STUN 规则同步间隔（秒） | `60` |
| `stun.port_forward_sync_interval_sec` | STUN → 端口转发同步间隔（秒） | `30` |
| `portfwd.svc_pull_interval_sec` | 服务注册拉取 / 自动建转发间隔（秒） | `30` |
| `mqtt.enabled` | MQTT broker 连接开关（数据共享的 MQTT Provider） | `false` |
| `mqtt.broker` | MQTT broker 地址 | `tcp://broker.emqx.io:1883` |
| `mqtt.prefix` | 集群公共主题前缀 | `test/` |
| `mqtt.client_id` / `mqtt.username` / `mqtt.password` | MQTT 客户端 ID 与凭据（ID 留空则按 node_id 生成） | - |
| `shareddata.node_id` | 本机唯一标识（留空则不注册任何 Provider、数据共享不启动） | - |
| `shareddata.encrypt` / `shareddata.encrypt_key` | 数据共享载荷 AES-256-GCM 加密与 32 字节共享密钥（仅进 `configs/config.yaml`，禁止提交） | `false` / - |
| `shareddata.providers.<name>.min_interval_sec` | 指定 Provider 的出站节流（0 = 不限频，如 Supabase 可设 300） | `0` |
| `captcha.ocr_service_url` | 外部 ddddocr 服务根地址 | `http://127.0.0.1:31000` |
| `captcha.timeout_sec` | 验证码识别超时（秒） | `10` |
| `supabase.url` | Supabase 项目地址 | - |
| `supabase.secret_key` | 后端专用 key（绕过 RLS，仅放 `configs/config.yaml`，禁止提交） | - |
| `supabase.publishable_key` | 前端只读预留 key（后端不使用） | - |
| `supabase.schema` | 目标 schema | `public` |
| `supabase.timeout_sec` | 单次请求超时（秒） | `15` |
| `supabase.tables` | 允许访问的表名清单（留空则该通道不可用） | - |
| `CONFIG_FILE`（环境变量） | 覆盖配置文件路径（缺省 `configs/config.yaml`） | - |
| `CHAOS_UI_DIR`（环境变量） | 前端静态资源目录覆盖（缺省读 exe 同目录 `ui/`） | - |

启动时从运行目录加载 `configs/config.yaml`（`CONFIG_FILE` 可覆盖路径；缺失或解析失败回退内置默认值）。**本表只列常用项，完整字段与默认值以 `chaos-go/configs/config.example.yaml` 为准**，逐项说明见 [`chaos-go/CONFIG.md`](chaos-go/CONFIG.md)。敏感值只写 `configs/config.yaml` 或 `.env`（均已被 `.gitignore` 忽略）。

## 项目结构

```
chaos-lib/
├── chaos-go/                    # Go 后端（module chaos-go，Go 1.27）
│   ├── cmd/                    # server / migrate / natter / tcp_over_websockets 等入口与辅助工具
│   ├── internal/
│   │   ├── app/                 # 组合根：config → DB → 插件 Build → 迁移 → 启动钩子 → 路由
│   │   ├── domain/              # 业务插件（18 个；3 个元数据空壳仅 plugin.go，见 MODULE_INDEX §5）
│   │   ├── framework/           # 自研 web 框架 + 跨切面基件（18 个 = 16 基件 + 2 插件）
│   │   └── platform/            # 外部集成（8 个，其中 6 个注册为插件：shareddata / svcpull / svcpush / daemon / stunpf / stunsync）
│   ├── pkg/tools/               # 跨平台宿主交互工具（非业务，与 internal/ 平级）
│   ├── configs/                 # config.yaml（运行时，勿提交）+ config.example.yaml（模板 / 字段权威）
│   ├── migrations/              # PostgreSQL 基准快照（禁止修改）/ 种子 / 增量变更 / supabase 建表
│   ├── deployments/             # Dockerfile + docker-compose.yml
│   └── api/                     # openapi.yaml（占位，冻结）
├── chaos-ui/                    # Vue 3 + TypeScript 前端（独立 pnpm 工程）
│   └── src/
│       ├── plugins/             # 前端插件（21 个目录 = 20 个页面插件 + 能力型 echarts）：api.ts + .vue + index.ts（见 MODULE_INDEX §3/§5）
│       ├── views/               # 应用级页面（3 个路由页 + 全局搜索浮层）
│       ├── components/          # 通用组件（DataTable 等，含存量业务组件）
│       ├── composables/         # useRestApi / useCrudAction 等
│       ├── utils/               # request / message 等（新接口不放这里）
│       ├── router/              # appRoutes + collectRoutes 汇总插件路由
│       └── theme.ts             # 主题（dark / paper）
├── chaos-browser-extension/    # WXT 浏览器扩展（书签 / 历史直连本机 + 验证码快捷取码）
├── docs/                        # architecture.md / MODULE_INDEX.md / 接口规范.md / screenshots
├── scripts/                    # chaos.deploy.ps1（一键构建部署）+ termux.build.chaos.sh
└── AGENTS.md                    # 硬性代码规则（权威）
```

> 模块名、路由与 API 前缀的完整清单见 [`docs/MODULE_INDEX.md`](docs/MODULE_INDEX.md)，本树不重复枚举。前端静态资源不放在 `chaos-go/` 内：构建产物 `chaos-ui/dist/` 由部署脚本拷到 exe 同目录 `ui/`。

## 前端页面

| 路由 | 页面 | 说明 |
|------|------|------|
| `/` | 首页 | 终端风格欢迎页、书签栏 / 常用书签 / 最近历史（默认入口） |
| `/dashboard` | 看板 | 任务概览与统计 |
| `/taskPlan` | 任务计划 | 待办 / cron / 间隔复习，任务树与 FSRS 复习 |
| `/cronJob` | 定时任务 | 独立 cron job：触发 HTTP/命令动作、启停与运行历史（与任务计划无耦合） |
| `/pendingTask` | 待办任务 | 待处理任务列表，完成 / 取消 / 延期 / 预览 / 复习 |
| `/projectManage` | 项目管理 | 项目组与项目 |
| `/svcRegistry` | 服务注册中心 | 统一端口 → 服务节点 → 内部端口；变更广播、客户端自动建 SSH 转发 |
| `/sdk` | SDK版本 | 版本切换与来源管理 |
| `/fileLink` | 文件连接 | Junction 管理 |
| `/portForward` | 端口转发 | SSH 连接与 local / remote / direct 转发规则（来源标识、自愈） |
| `/quickEdit` | 快速编辑 | 文件编辑与快照回滚 |
| `/environment` | 环境变量 | 系统 / 用户环境变量管理 |
| `/databaseMonitor` | 数据监控 | 表清单 / 大小 / 行数 / 索引与列详情（只读） |
| `/dataDict` | 数据字典 | 字典类型与数据项管理（枚举中心，支持父子级） |
| `/polyform` | 格式转换 | JSON / YAML / CSV / XML / INI / CBOR / Java / Go 互转（polyform-tools） |
| `/shareddata` | 数据共享 | 多 Provider 消息通道：状态 / 广播 / 接收 / 按 topic 删除 |
| `/finance/dashboard` | 家庭财务 | 看板（月度收支、下月账单、家底）；其余视图：`/finance/transactions` 明细与导入、`/finance/reconcile` 余额核对、`/finance/accounts` 账户管理、`/finance/assets` 物品资产 |
| `/standardData` | 标准数据 | 标准数据维护 |
| `/dataCache` | 数据缓存 | 缓存条目（Category / Key / Value）管理与统计 |
| `/sshConn` | SSH连接 | SSH 连接凭据管理（响应脱敏），转发规则见 `/portForward` |
| `/browserHistory` | 历史记录 | 浏览器历史（隐藏，Web 端仅占位） |
| `/task` | — | 兼容旧地址，重定向到 `/taskPlan`（隐藏） |
| `/example` | 测试例子 | 组件示例（隐藏） |
| `/board` | 全屏看板 | 手机端时钟 + 天气（隐藏、全屏） |

书签管理不再单独占路由：书签栏、常用书签与最近历史集中在首页展示，数据由浏览器扩展上报、服务端只读。业务路由由各插件 `index.ts` 声明，经 `chaos-ui/src/plugins/registry.ts` 的 `collectRoutes()` 汇总进 `chaos-ui/src/router/index.ts`；`meta.title` / `meta.icon` 是侧边菜单与面包屑的唯一数据源，新增页面只需在插件内追加路由。`src/views/Search.vue` 是命令面板用的全局搜索浮层，由 `App.vue` 直接引用，不进路由表。完整路由、模块落点与已知偏离见 [`docs/MODULE_INDEX.md`](docs/MODULE_INDEX.md)。

## 参考

- [TypeWords](https://github.com/zyronon/TypeWords) — FSRS 间隔复习功能参考
- [FSRS](https://github.com/open-spaced-repetition/free-spaced-repetition-scheduler) — 间隔复习算法
- [go-fsrs](https://github.com/open-spaced-repetition/go-fsrs) — FSRS 的官方 Go 实现，本项目直接依赖它以跟进算法版本

## License

[MIT](LICENSE)

> AI生成
