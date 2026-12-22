# chaos-ui 前端优化与重构专题（实施方案 + 任务清单）

> 范围：仅 `chaos-ui`。后端 `chaos-go`、浏览器扩展 `chaos-browser-extension` 不在本专题内。
> 节奏：稳。护栏先行、小步分批、每批可独立合入与回滚、重构不改行为。
> 制定日期：2026-12-22。与 `AGENTS.md` 冲突时以 `AGENTS.md` 为权威。

## 1. 一句话方向

**契约先行、底座收敛、插件分批迁移的渐进式重构，不推倒重来，不换技术栈。**

`chaos-ui` 的插件化骨架（`registerPlugin` + 路由聚合 + `DataTable` / `useCrudAction`）已经成型，是资产；主要债集中在三处：

1. **类型与契约约束弱**：`tsconfig` 未开 `strict`、`target: es5`，无 `vue-tsc` / lint / test，`any` 约 195 处，5 个插件没有 `api.ts`，旧 `utils/api.ts` 仍在被引用。
2. **底座能力散落**：无请求取消、无全局错误捕获、错误提示可能重复、轮询不感知页面可见性、页面切换全量重拉。
3. **巨型单文件页面**：最大页面 708 行，表格 / 表单 / 弹窗 / 业务逻辑 / 样式混在一起，改动风险高。

先立护栏，再收敛底座与契约，然后用 3 个样板页立标杆，最后按插件分批迁移，性能优化放到最后收口。

### 明确不做

- 不换框架和组件库（保持 Vue 3 + TypeScript + Vite + Element Plus + ECharts + Monaco）。
- 不改后端接口与响应结构（除非联调发现契约缺陷，另开单处理）。
- 不顺手加功能、不改视觉风格；本专题是**行为等价重构**。
- 不同时引入 Pinia / TanStack Query 等大件（现有响应式模块够用；确有需要再单独决策）。
- 不同时动 `chaos-browser-extension`。

---

## 2. 现状基线（2026-12-22 代码实测）

### 2.1 规模

| 项 | 数值 |
|---|---|
| `src` 文件数 | 111 |
| `src` 代码行数（vue + ts） | 13,808 |
| 前端插件 | 20 个页面插件 + 1 个能力插件（`echarts`） |
| 应用级页面（`views`） | Home 446 行、MobileBoard 415 行、Search 114 行、Example 24 行 |
| 通用组件（`components`） | 18 个文件；最大 ReviewDialog 510 行、DataTable 425 行 |
| 构建产物 | `dist` 17.3 MB（其中 `public` 下 Monaco 静态资源约 15 MB） |

### 2.2 质量与底座基线

| 指标 | 现状 | 备注 |
|---|---|---|
| TypeScript `strict` | 未开启（`target: es5`） | `tsconfig.json` 无 strict 相关项 |
| `vue-tsc` / typecheck 脚本 | 无 | `package.json` 只有 dev / build / preview |
| ESLint / Stylelint / Prettier | 无 | 无任何配置文件 |
| 单元测试 | 无 | 无 vitest 依赖与配置 |
| CI | 仅 `sync-mirror.yml` | 无构建 / 类型 / lint / 测试门禁 |
| `any` 数量（按行计） | 195 处 | 含 `api.ts` 与 `.vue` 模板逻辑 |
| 无 `api.ts` 的页面插件 | 5 个：`taskplan`、`sdk`、`quickedit`、`polyform`、`proxy` | `echarts` 为能力插件不要求；`polyform` 若确认纯本地转换可在清单登记豁免 |
| 旧 `utils/api.ts` | 12 个导出函数；被 4 处引用 | `main.ts`、`views/Home.vue`、`sdk/Sdk.vue`、`taskplan/PendingTask.vue` |
| 未使用 `DataTable` 的插件 | 6 个：`dashboard`、`envvar`、`polyform`、`quickedit`、`sdk`、`proxy` | 需逐个确认是否合理（编辑器 / 看板 / 只读占位） |
| 未使用 `useCrudAction` 的插件 | 11 个：`cronjob`、`datacache`、`datadict`、`dbmonitor`、`filelink`、`portfwd`、`proxy`、`quickedit`、`sshconn`、`standarddata`、`svcregistry` | 部分为只读页（N/A），需逐个核实 |
| 直接 `ElMessage` / `ElMessageBox` | 0 处 | 现状已合规，保持 |
| `console.log` / TODO / FIXME | `console.log` 3 处（均在 `TaskPlan.vue`），TODO/FIXME 0 | 收尾清零 |
| 全局错误处理 | 无 `app.config.errorHandler` / `onErrorCaptured` | 需补 |
| 请求取消 | 无 `AbortController` / `signal` | `useDataTable` 有 last-write-wins 保护，但不取消旧请求 |
| 路由缓存 | 无 `keep-alive` | 页面切换即重新取数，迁移时再评估是否需要 |
| 轮询 | `MobileBoard`（3 个 interval）、`PendingTaskBadge`、`ShareddataSync`（5s） | 未判断 `document.hidden` |
| 错误提示 | 拦截器 `showError` 后 reject；`useCrudAction` 传 `error` 时可能再次 `showError` | 存在二次提示风险，P1 修复 |
| 性能基线（gzip / 首屏 / LCP / 构建耗时） | 待 P0 实测 | 先量再改，不凭感觉优化 |

### 2.3 插件级基线

`any` 按行计（含该插件全部 `.vue` / `.ts`）；`DT` = 使用 `DataTable`，`Crud` = 使用 `useCrudAction`。

| 插件 | 文件数 | 行数 | 主页面行数 | `api.ts` | `any` | DT | Crud | 备注 |
|---|---|---|---|---|---|---|---|---|
| bookmark-cleanup | 3 | 636 | 410 | 有 | 8 | 是 | 是 | 新插件，基线较好 |
| cronjob | 3 | 375 | 300 | 有 | 8 | 是 | 否 | 含定时预览防抖 |
| dashboard | 3 | 182 | 121 | 有 | 3 | 否 | 否 | 图表页 |
| datacache | 3 | 103 | 46 | 有 | 0 | 是 | 否 | 最轻 |
| datadict | 3 | 303 | 175 | 有 | 9 | 是 | 否 | 标准 CRUD，样板 1 |
| dbmonitor | 3 | 303 | 233 | 有 | 6 | 是 | 否 | 只读为主 |
| echarts | 1 | 30 | - | - | 0 | - | - | 能力插件，不参与迁移 |
| envvar | 3 | 543 | 490 | 有 | 0 | 否 | 是 | 双栏树编辑，较重 |
| filelink | 3 | 130 | 89 | 有 | 1 | 是 | 否 | 轻 |
| items | 3 | 654 | 483 | 有 | 24 | 是 | 是 | `any` 最多，页面大 |
| polyform | 2 | 501 | 486 | 无 | 3 | 否 | 否 | 依赖 polyform-tools |
| portfwd | 3 | 208 | 152 | 有 | 6 | 是 | 否 | 状态展示 |
| project | 4 | 432 | 365 | 有 | 8 | 是 | 是 | 左右双表 |
| proxy | 2 | 54 | 32 | 无 | 0 | 否 | 否 | 隐藏页、只读占位，与 Home 共用旧 api |
| quickedit | 2 | 524 | 508 | 无 | 1 | 否 | 否 | Monaco 编辑器，样板 3 |
| sdk | 2 | 360 | 345 | 无 | 5 | 否 | 是 | 旧 api 混用 |
| shareddata | 3 | 375 | 296 | 有 | 3 | 是 | 是 | 5s 轮询 |
| sshconn | 3 | 131 | 69 | 有 | 3 | 是 | 否 | 轻 |
| standarddata | 3 | 121 | 50 | 有 | 3 | 是 | 否 | 轻 |
| svcregistry | 3 | 139 | 91 | 有 | 5 | 是 | 否 | |
| taskplan | 3 | 1,232 | 708 | 无 | 8 | 是 | 是 | 最大插件，样板 2 |

---

## 3. 目标指标（北极星与验收线）

| 指标 | 现状 | 目标 | 检查方式 |
|---|---|---|---|
| `vue-tsc` 错误数 | 待 P0 实测 | 0 | `pnpm typecheck` |
| TS `strict` | 未开启 | 开启（分步：`noImplicitAny` → `strictNullChecks` → `strict`） | `tsconfig.json` + CI |
| `any` | 195 处 | 0（`src` 内不再新增；存量清零） | `rg '\bany\b' chaos-ui/src`，CI 棘轮门禁 |
| 无 `api.ts` 的页面插件 | 5 | 0（`polyform` 若为纯本地转换则登记豁免） | 目录检查 |
| 旧 `utils/api.ts` | 存在，4 处引用 | 删除，引用清零 | 全局搜索 |
| ESLint / 单元测试 / CI 门禁 | 无 | 有，且 `build + typecheck + lint + test` 全绿 | `.github/workflows/ui-ci.yml` |
| 单文件最大行数（`.vue`） | 708 | ≤ 400（超出必须拆子组件或 composable） | P0 后立规则，CI 可选脚本检查 |
| `console.log` / TODO / FIXME | 3 / 0 / 0 | 0 | 全局搜索 |
| 全局错误处理 / 请求取消 / 轮询可见性 | 无 | 有 | 代码检查 + 单测 |
| 重复错误提示 | 存在风险 | 一次操作只提示一次 | 单测 + 手测 |
| 性能基线 | 待实测 | 首屏 JS gzip 与路由 chunk 设定预算，不高于基线 | 见 P4 |
| 每批插件回归 | - | 达标清单全项通过 + 本地冒烟 | 见 §5 |

---

## 4. 阶段计划（含任务清单）

预估人日为参考值，按实际评审与联调调整；硬性要求是**每阶段的退出条件（Exit）未满足不进入下一阶段**。

### P0 护栏与基线（预估 3–5 人日）

目标：先能证明"没改坏"，且不改任何业务行为。

- [x] 引入 ESLint（`eslint` + `eslint-plugin-vue` + `@typescript-eslint`，最小规则集：推荐规则 + 未使用变量 + 禁止显式 `any` 视为 warn，存量先全局 off 或 ignore 清单）
- [x] 引入 `vue-tsc`，新增脚本：`typecheck`、`lint`、`test`、`check`（串联）
- [x] 引入 Vitest（`vitest` + `happy-dom` 或 `jsdom`），补首批单测：
  - [x] `plugins/registry`：重复登记 / 缺失依赖 / 循环依赖 / 拓扑排序 / 路由与图标聚合
  - [x] `utils/request`：信封构造、成功解包、业务错误 reject
  - [x] `composables/useDataTable`：分页 / 搜索 / 排序 / last-write-wins
  - [x] `composables/useCrudAction`：确认取消、成功回调、失败提示
- [x] 新增 CI：`.github/workflows/ui-ci.yml`（在 `chaos-ui` 下执行 install → lint → typecheck → test → build；PR 与 push 触发）
- [x] 记录基线到本文档 §8.1：`vue-tsc` 错误数、ESLint 告警数、`pnpm build` 耗时、产物总大小、首屏 JS gzip、各路由 chunk 大小
- [x] 清理明显噪声：`TaskPlan.vue` 3 处 `console.log`（行为无变化，先删或降为 dev 开关）
- [x] 约定提交规范：`<type>(ui): 中文说明`（如 `refactor(ui): taskplan 拆分任务树组件`）
- [x] 类型检查基线修复（为让 CI 先绿，仅类型与等价写法）：`skipLibCheck` + `target/lib` ES5/ES2019 → ES2020；`env.d.ts` 去掉 `DefineComponent<{}, {}, any>`；修复全部存量类型错误（含 `DataTable.persistPageSize` 类型声明、`FormField` 缺可选属性、sshconn 已知契约缺陷标注）

**Exit**：CI 全绿；基线数据进文档；`pnpm build` 与改造前产物一致（只增测试与配置，不改业务代码）。

> P0 完成情况（2026-12-22）：`pnpm check`（lint + typecheck + test + build）全绿；22 条单测通过；基线数据见 §8.1。附带发现 1 个真实契约缺陷（`sshconn` 测试连接读取 `res?.data?.serverVersion`，后端实际直接返回 `{ sshAddr, serverVersion, remoteAddr }`），已保留现状并标注，随 P3-1 修复。

### P1 契约层与底座收敛（预估 5–8 人日）

目标：把"字段与错误"的约束从运行期前移到编译期与单点。

#### P1.1 类型与契约

- [x] 新增共享类型：`src/api/types.ts`（`ApiResponse<T>`、`PageResult<T>`、`Pagination`、`ActionMeta`、`EntityID`）+ `src/api/error.ts`（`ApiError` / `isApiError` / `isCanceledError` / `resolveErrorMessage`）
- [x] `tsconfig` 开启 strict：
  - [x] 第 1 步：`noImplicitAny`
  - [x] 第 2 步：`strictNullChecks`
  - [x] 第 3 步：`strict: true`；target/lib 已在 P0 提前升至 ES2020
  - 说明：实测 `--strict` 全量仅 3 处错误（MobileBoard 2、ProjectManage 1），已合并为一次开启并修复，不拆空提交
- [x] `env.d.ts` 去掉 `DefineComponent<{}, {}, any>` 这类兜底；确认 `vue-tsc` 能正确推导 `.vue`（P0 已完成）
- [x] 约定写入 §6.1（前端底座约定，P1 冻结）：
  - [x] 后端 snake_case、前端 camelCase，**只在各插件 `api.ts` 层转换**
  - [x] 类型从后端 Controller / VO 核实后手写（`openapi.yaml` 为冻结占位，本阶段不引入代码生成；后续如启用另开决策）
  - [x] 每个接口函数的入参、出参必须有明确 interface，不允许 `Promise<any>`（存量 `action` 默认泛型随 P3 各插件迁移收紧）
- [x] CI 棘轮：新增 `chaos-ui/scripts/check-any-budget.mjs`（当前预算 176 行，随 `pnpm lint` 执行，只减不增）

#### P1.2 请求层与错误处理

- [x] `utils/request.ts`：
  - [x] 支持 `AbortSignal`（`action(module, act, data, meta, {signal})` 透传）
  - [x] 错误分层：拦截器只对 **401** 提示一次（清 token、跳登录、`notified=true`）；业务错误 `code !== 0`、HTTP 非 2xx、超时、网络、取消统一归一化为 `ApiError`，**不再自动弹 toast**，由调用方 / `useCrudAction` / 全局兜底单点提示
  - [x] 统一错误对象类型：`ApiError` 含 `code / status / requestId / notified / cause`，页面统一用 `resolveErrorMessage()` 取文案
- [x] `useCrudAction`：失败优先用 `ApiError / Error` 的 message，其次 `opts.error` 兜底；`notified` 错误（401/取消）跳过；单测覆盖"不重复提示"
- [x] `useRestApi`：去 `any`；用 `ActionMeta` / `RawListResult<T>` 类型化分页参数与响应；`ID` 归一保持兼容（单测覆盖 meta 翻译、`Id` 归一、total 兜底）
- [x] `app.config.errorHandler` + `window unhandledrejection` 全局兜底（`utils/errorHandler.ts`）+ `App.vue` 路由级 `onErrorCaptured` 错误占位（`components/ErrorState.vue`，可重试/切换路由恢复）

#### P1.3 数据获取与通用能力

- [x] 新增轻量 `useQuery`（`src/composables/useQuery.ts`，不引大库）：`data/loading/error`、按 key 模块级缓存、`invalidateQuery` 手动失效、重新取数/卸载自动 abort、轮询在 `document.hidden` 暂停且恢复可见立即补一次、`stop()` 收尾
- [x] 迁移 `MobileBoard`（时间校准 1h、天气 5min）、`PendingTaskBadge`（30s）、`ShareddataSync`（5s）的轮询到 `useQuery`（时钟走字 interval 属于 UI 计时，保留）
- [x] `useDataTable` 去 `any`，类型化 `rows` / 搜索状态 / `onLoaded`，新增 `error` 状态（取数失败不再抛出，由视图展示错误态）；**评估结论：暂不加 abort**，保留 last-write-wins，等 P3 各 api 透传 signal 后再统一接入
- [x] `DataTable` 补错误态（`ErrorState` + 重试）、加载态（`v-loading`）、空态（`#empty` 插槽 + `emptyText`，默认「暂无数据」）；`DataFormDialog` 维持 `saving` 加载态与 `required` 校验作为表单三态约定
- [x] `pendingTasksStore` / `taskPlansStore` 保持轻量刷新信号，语义写入 §6.1（只发版本号，不缓存数据）

**Exit**：`pnpm check` 全绿；strict 开启后无新增错误；重复提示有单测证伪；3 处轮询已按可见性暂停；样板插件开始迁移前底座 API 冻结（如有调整需评审）。

> P1 完成情况（2026-12-22）：`pnpm check` 9.3s 全绿；`vue-tsc` 0 错误（`strict: true`）；ESLint 0 错误 / 206 告警；单测 7 文件 36 条全过。底座 API（`api/types`、`api/error`、`request.action`、`useQuery`、`useRestApi`、`useCrudAction`、`DataTable` 三态）冻结，P2/P3 按 §6.1 执行。

### P2 样板页（预估 4–6 人日）

用 3 个页面覆盖三种典型形态，跑通"达标清单"，形成可复制的模板与 PR 范本。

- [x] 样板 1（标准 CRUD）：`datadict`
  - [x] `api.ts` 完整类型化（9 处 `any` 清零，插件内 `any`=0）
  - [x] 写操作收敛到 `useCrudAction`：列表增删改与状态切换均经 `DataTable` 内置 `useCrudAction`；页面仅提供类型化状态切换请求
  - [x] 列表继续用 `DataTable`，三态自动继承（ErrorState / 加载 / 空态）
  - [x] 页面 ≤ 400 行（177 行，无需拆分）
  - [x] 补 API 层单测 `api.test.ts`（5 条：meta 翻译、ID 归一、CRUD/state 负载、options/tree）
- [x] 样板 2（高频交互）：`taskplan`（`TaskPlan.vue` 原 702 行）
  - [x] 新建 `api.ts`（树/单条/CURD/状态流转/待办/批量延期/原文），迁出 `PendingTask.vue` 对 `utils/api.ts` 的引用（`batchPostponeTasks`）
  - [x] 拆分：`TaskPlan.vue` 178 行、`PendingTask.vue` 224 行；逻辑分别收敛到 `useTaskPlan.ts` / `usePendingTask.ts`，纯算法到 `taskPlanTree.ts` / `pendingTaskQuery.ts`
  - [x] 删除 3 处 `console.log`（P0 已完成）
  - [x] 保留现有交互与快捷操作（树懒加载/展开恢复/搜索自动展开、进度、弹窗、批量延期、评分）
  - [x] 补 composable/纯函数单测：`taskPlanTree.test.ts`（7 条：懒加载树/子树/count/进度/展开解析）、`pendingTaskQuery.test.ts`（4 条：筛选/排序白名单/两层计划树）、`api.test.ts`（6 条）
- [x] 样板 3（重编辑器）：`quickedit`
  - [x] 新建 `api.ts`，把 `QuickEdit.vue` 里直接调用 `action('quick-edits', ...)` 的 8 处请求全部收敛并类型化（`create` 按后端 tag 发 `name/filePath/remark`）
  - [x] 确认 Monaco 仍仅在本路由 `defineAsyncComponent` 加载（`loader.js` 全局引入留 P4 处理）
  - [x] 与 `utils/api.ts` 无引用
  - [x] 补 API 层单测 `api.test.ts`（5 条）
  - [x] 拆出 `useQuickEdit.ts`（`QuickEdit.vue` 239 行，≤400）
- [x] 每个样板：
  - [x] 达标清单（§5）第 1–11 项全部通过，第 12 项冒烟待本地栈确认
  - [ ] 本地栈人工冒烟通过（待确认起栈后执行）
  - [x] 作为后续批次范本，模式写回本文件 §5「样板页范式（P2 固化）」

**Exit**：3 个样板合入；`pnpm check` 全绿；本地冒烟无回归；`utils/api.ts` 引用数从 4 降到 3（剩 `main.ts`、`Home.vue`、`sdk/Sdk.vue`）。

> P2 完成情况（2026-12-22）：3 个样板静态验收完成，`pnpm check` 9.3s 全绿；单测 12 文件 63 条全过；插件内 `any`=0（全仓 158 行，预算同步下调）；`utils/api.ts` 引用 4→3。**本地人工冒烟尚未执行**（需后台本地栈，起栈前先征得同意），登记表「冒烟」列留待补勾。

### P3 插件分批迁移（预估 10–15 人日，按批独立合入）

每批流程固定：

1. 先补特征测试 / 类型基线，再改代码；
2. 插件内小步提交，每步 `typecheck` + 单测通过；
3. 整页 `pnpm build` + 本地人工冒烟（列表、搜索、分页、增删改、权限/危险操作确认）；
4. 达标清单（§5）勾完再进入下一批；
5. 同步更新 `docs/MODULE_INDEX.md` §5 存量偏离清单（减少一项是一项）。

- [x] **批 1｜低复杂度（4 个）**：`datacache`、`standarddata`、`filelink`、`sshconn`（静态验收完成，冒烟待执行）
  - [x] 补齐类型化 `api.ts`（4 个插件内 `any`=0；`standarddata` 清 3 处、`sshconn` 1 处、`filelink` 1 处）
  - [x] 写操作核实并收敛到 `useCrudAction`（均经 `DataTable` 内置 CRUD / `switchHandler`；`sshconn` 测试连接为只读动作）
  - [x] `sshconn` 修复测试连接契约：`test` 返回 `SshTestResult`，页面改读 `res.serverVersion`（不再读 `res.data.serverVersion`）
  - [x] 达标清单第 1–11 项 + API 层单测（4 个 `api.test.ts`，共 10 条）；冒烟第 12 项待本地栈
- [x] **批 2｜工具与读多写少（4 个）**：`dashboard`、`dbmonitor`、`svcregistry`、`portfwd`（静态验收完成，冒烟待执行）
  - [x] `dashboard`：图表组件改 `defineAsyncComponent` 懒加载；不用 `DataTable`（仪表盘图表页，无列表，登记豁免）；清除 catch `any`、补贡献统计错误态；api 单测 3 条
  - [x] `dbmonitor`：只读接口类型化（`TableQueryParams` + `PageResult<TableStat>`），确认无写操作（DoD 第 3 项 N/A 登记）；formatter/query 去 `any`，复用 `toSnake`；api 单测 3 条
  - [x] `svcregistry`：formatter 类型化为 `ServiceRegistry`；**补齐底座 `FormField.validate` / `max` 支持**（`validateFormFields` 接入 DataTable 提交校验、`DataFormDialog` 透传 max），ServiceKey 正则校验与端口上限真正生效；api 单测 2 条 + `useFormDefaults.test.ts` 3 条
  - [x] `portfwd`：formatter 去 `any`，`PortForward` 补 `Running` 字段；自定义 `#Status` 开关改走 `useCrudAction`（确认→提示→刷新）；`setStatus` 返回 `PortForward`；**本批 4 个页面均无轮询**（`useQuery` 迁移 N/A 登记）；api 单测 3 条
  - [x] 达标清单第 1–11 项 + api 单测（本批 11 条 + 表单校验 3 条）；冒烟第 12 项待本地栈
- [x] **批 3｜标准 CRUD（4 个）**：`sdk`、`cronjob`、`project`、`shareddata`（静态验收完成，冒烟待执行）
  - [x] `sdk`：新建 `api.ts`（版本列表/切换、来源列表/创建/更新/删除），从 `utils/api.ts` 迁出并删除 sdk 旧函数；catch 去 `any`，切换失败判定改用 `ApiError.code===400 || 不支持`；不用 `DataTable`（卡片式版本网格 + 来源弹窗表格，登记豁免）；api 单测 2 条
  - [x] `cronjob`：api 去 `any`（`CronRunsParams` / `PageResult<CronJobRun>` / `CronPreviewResult`）；`runJob` 走 `useCrudAction`；`preview` 防抖定时器卸载清理；tag 映射联合类型去模板 `as any`；api 单测 4 条
  - [x] `project`：去 `any`（`ProjectQuery` + `listProjects` + `buildProjectQuery` 纯函数）；`onLoaded`/选中联动/移动组加载抽到 `useProjectSelection.ts`；`ProjectManage.vue` 保持左右双表行为不变；api 单测 4 条 + `useProjectSelection.test.ts` 3 条
  - [x] `shareddata`：去 `any`（formatter / `openDetail` 用 `SharedMessageDTO`）；5s 轮询已在 P1 迁 `useQuery`（隐藏暂停、卸载 abort、可传 signal）；api 单测 3 条
  - [x] 达标清单第 1–11 项 + 本批 api/composable 单测 16 条；冒烟第 12 项待本地栈；`utils/api.ts` 引用 3→2（剩 `main.ts`、`Home.vue`）
- [x] **批 4｜重页面（4 个）**：`items`、`bookmark-cleanup`、`envvar`、`polyform`（静态验收完成，冒烟待执行）
  - [x] `items`：`any` 清零（api 13 → 0，页面 11 → 0；业务动作负载/派生查询全类型化）；逻辑抽 `useItems.ts`，`Items.vue` 483→213 行；修改弹窗走 `useCrudAction` + `validateFormFields`；api 单测 4 条
  - [x] `bookmark-cleanup`：`any` 清零（api 3 + 页面 5）；逻辑抽 `useBookmarkCleanup.ts`，`BookmarkCleanup.vue` 410→213 行；归档/空文件夹逻辑不变；api 单测 6 条（含扩展命令编排、空文件夹遍历、失败汇总）
  - [x] `envvar`：逻辑抽 `useEnvVars.ts`（`Environment.vue` 490→278 行）+ 纯函数 `envHelpers.ts`；**修复自动保存生命周期**：`saveTimers` 记录 scope/key，`onUnmounted` 冲刷未触发防抖保存；子项 blur 改 `flushAutoSave` 避免与定时器重复提交；api 单测 3 条 + helpers 单测 3 条；无 DataTable 理由：双栏树编辑器
  - [x] `polyform`：逻辑抽 `usePolyform.ts` + `polyformFormat.ts`（`Polyform.vue` 486→339 行）；3 处 catch `any` 清零；确认纯本地转换无后端接口，不建空 `api.ts`（DoD 1 N/A 登记）；`guessFormat` 单测 2 条；无 DataTable 理由：编辑器页
  - [x] 达标清单第 1–11 项 + 本批单测 18 条；冒烟第 12 项待本地栈
- [x] **批 5｜应用级与壳层收口**（静态验收完成，冒烟待执行）
  - [x] `proxy`：新建 `api.ts`（hostname / 浏览器历史 / 常用书签 / 书签树），`BrowserHistory.vue` 维持只读占位；api 单测 4 条
  - [x] `views/Home.vue`：改用 `plugins/proxy/api` + `useHome.ts` + `homeHelpers.ts`，446→322 行；修复搜索防抖里 `loadFrequent` 重复调用与定时器卸载清理；单测 `homeHelpers.test.ts` 3 条
  - [x] `main.ts`：`getHostname` 迁到 `plugins/proxy/api`；`Window.Buffer` 增加类型声明；图标组件 `comp as Component`；`main.ts` 内 `any` 清零
  - [x] **删除 `utils/api.ts`**（旧聚合接口退役），全局引用 0
  - [x] 公共组件：`DataTable` 去 17 处 `any` + CRUD 逻辑抽 `useDataTableCrud.ts`（448→377 行，单测 4 条）；`ReviewDialog` 拆 `useReviewDialog.ts` + `ReviewAiPanel.vue`（510→239 行，ai/review 接口迁入 `taskplan/api.ts`）；`CenterPreview` 改用 `getTaskPlanRaw`；`DataFormDialog` 用 `FormValue`；`TaskPlanForm` 用 `TaskPlanTree`；`BookmarkMenu` 用 `BookmarkTreeNode`；图表 / Monaco / extension 宽泛类型改最小接口声明
  - [x] `MobileBoard.vue` 全屏逻辑抽 `useMobileBoardScreen.ts`（448→386 行）；`App.vue` 清理未使用的命令面板死代码（402→389 行）；`Search.vue` 复核类型已满足 strict（无改动）；`src` 全量 `any`=0（含 `request.action` 默认泛型改为 `unknown`）

**Exit**：20 个页面插件全部勾完达标清单；`utils/api.ts` 删除；无 `api.ts` 页面插件仅剩登记豁免的 `polyform`（或已补）；`any` 清零；`pnpm check` 全绿；本地主要页面人工回归通过。

> P3 完成情况（2026-12-22，静态验收）：20 个页面插件「达标」列全部勾选；`utils/api.ts` 已删除；`api.ts` 仅剩 `echarts`（能力插件）与 `polyform`（纯本地豁免）；`src` 内 `any`=0（预算 0）；`pnpm check` 全绿（34 文件 133 条单测）。**本地人工冒烟（P2 样板 + P3 全部插件/应用页）待后端并行改造稳定后统一执行**；ESLint 仍有 27 条告警（`vue/no-mutating-props` 17、未使用变量 10），留待 P4 清理。

### P4 性能与体验收口（预估 2–4 人日）

目标：在功能与结构稳定后，用数据做优化，不靠体感。

- [x] 采集改造前后对比（构建侧）：产物总大小 17.34→17.22 MB、首屏 JS gzip 352.8→**149.5 KB**（-57.6%；CSS 13.9 KB 不变）、首屏合计 gzip 366.7→163.3 KB、最大 chunk gzip（echarts）169.1 KB、`pnpm build` 1.85→1.86s；**LCP 实测 272 ms**（本地 `vite preview`，Home 静态壳层，无后端 API 场景；FCP 204 ms、DCL 158 ms、Load 188 ms）；带真实数据的业务态 LCP 待本地后端栈可用后复测
- [x] Element Plus 图标：新增 `src/utils/icons.ts` 显式图标映射（19 个实际用到的图标），`main.ts` 移除 `import * as ElementPlusIcons` 全量导入与旧白名单；启动时缺注册告警 + `icons.test.ts` 校验插件 `meta.icon` 全覆盖
- [x] Monaco：`index.html` 移除无条件 `loader.js` 与 `require.config`；新增 `utils/monacoLoader.ts`，仅编辑器组件挂载时注入 loader 并加载 `editor.main`；构建后 `index.html` 无 monaco 引用。静态资源 121 文件 / 14.97 MB（最大 `ts.worker` 6.85 MB、`editor.api` 3.58 MB），仅在编辑器路由按需请求；缓存策略：静态资源路径带内容指纹，建议静态服务器对 `/assets/monaco/*` 配置长缓存（`Cache-Control: max-age=31536000, immutable`）
- [x] ECharts：维持 `manualChunks` 拆 `echarts` 分块；注册模块拆到 `plugins/echarts/register.ts`，由图表组件在自身懒加载 chunk 内导入；`plugins/echarts/index.ts` 不再引用 echarts，构建后 `index.html` 无 echarts preload，仅看板路由加载
- [x] 路由级预取：评估后**不开启**（个人工具箱菜单项少、点击即懒加载；避免与页面数据请求争抢带宽，后续有度量收益再开）
- [x] 建立性能预算：新增 `scripts/check-build-budget.mjs`（首屏 JS gzip 170KB / 首屏合计 190KB / 最大 chunk 190KB / dist 18.5MB，观察期超标只 WARN 不阻塞），接入 `pnpm check` 与 CI 的 `pnpm budget` 步骤
- [x] 清理：`console.log` 0；无用导出/死代码（`App.vue` 未使用命令面板代码、`BrowserHistory` 未使用 `treeData`、多余 import）清理；ESLint 告警 27→**0**（`DataFormDialog` / `TaskPlanForm` 改用 `defineModel` 解决 mutating-props，未使用变量清零）；同步核对并更新 `AGENTS.md`、`docs/architecture.md`、`docs/MODULE_INDEX.md` 中前端描述
- [x] 评估是否保留 `keep-alive`：**不启用**（表格/任务列表要求切回即刷新最新数据；轮询页已有 `useQuery` 可见性暂停与缓存，避免缓存陈旧数据）

**Exit**：性能数据不劣于基线且有明确收益；文档与代码一致；所有清理项为 0。

> P4 完成情况（2026-12-22）：首屏 JS gzip 352.8→149.5 KB、首屏合计 366.7→163.3 KB（移除 echarts 首屏 preload + Element Plus 图标按需，Monaco loader 改懒加载）；本地 `vite preview` 实测 Home 壳层 LCP 272 ms / FCP 204 ms，且首屏资源无 echarts / Monaco 请求，`/dashboard` 仅按需加载 echarts 分块；ESLint 0 错误 / 0 告警；`console.log` 0；`pnpm check`（含 `pnpm budget`）全绿；单测 35 文件 135 条。**本地人工冒烟（P2/P3）仍待后端栈稳定后统一执行**；带后端数据的 LCP 待同场景复测。

---

## 5. 单插件达标清单（DoD，逐个插件复制勾选）

> 只读页可在 3、6 项登记 N/A 并写明理由；有例外必须在 PR 说明。

- [ ] 1. 存在 `api.ts`，独占该插件类型与请求函数；无 `@/utils/api` 引用（确认无后端接口的纯本地页可登记 N/A，不建空文件）
- [ ] 2. 无显式 `any`；入参/出参、行数据类型完整（`Promise<any>` 视为失败）
- [ ] 3. 写操作走 `useCrudAction().run()`；危险操作带二次确认；无手写 try/catch + toast + refresh 骨架
- [ ] 4. 无直接 `ElMessage` / `ElMessageBox` 引用（走 `utils/message.ts`）
- [ ] 5. 列表使用 `DataTable`（不用需登记理由）；分页/搜索/排序走 `useDataTable`
- [ ] 6. 主 `.vue` ≤ 400 行；超出部分拆为子组件或 composable
- [ ] 7. 请求/轮询在卸载与路由切换时可取消或暂停；轮询在页面隐藏时暂停
- [ ] 8. 加载态、空态、错误态齐全；表单校验完整
- [ ] 9. 无 `console.log`、无注释掉的死代码
- [ ] 10. 有测试兜底：`api.ts` 参数构造/类型契约单测，或关键逻辑抽成 composable 后单测（简单只读页可登记豁免）
- [ ] 11. `pnpm check`（lint + typecheck + test + build）全绿
- [ ] 12. 本地栈人工冒烟通过：列表、筛选、分页、详情、增删改、危险操作（起栈前先沟通同意）

### 样板页范式（P2 固化）

> 参考实现：简单标准 CRUD → `plugins/datadict/`；高频树/弹窗 → `plugins/taskplan/`；重编辑器 → `plugins/quickedit/`。

1. **`api.ts`**：每个接口函数显式入参 / 返回类型；列表响应优先用 `PageResult<T>` 或显式 `RawListResult<T>`；写操作返回后端回显类型（`create/update` 返回实体，`remove` 返回 `void`）；后端字段名与前端不一致只在 api 层转换（如 quickedit `Name` → `name`）。
2. **页面只留模板与绑定**：脚本逻辑进 `useXxx.ts`（`useTaskPlan` / `usePendingTask` / `useQuickEdit`），纯算法再拆到 `xxxTree.ts` / `xxxQuery.ts`，页面 `.vue` 保持 ≤400 行。
3. **取数与写操作**：列表用 `DataTable`（三态继承）；写操作经 `useCrudAction`（内置 CRUD 由 `DataTable` 自动接入，自定义写操作在 composable 里 `run(...)`）；失败提示由动作控制器单点负责，页面只保留内联错误提示（`error` + `el-alert`）。
4. **测试**：每个 `api.ts` 必配 `api.test.ts`（mock `@/utils/request` 的 `action`，断言 URL / 负载 / meta / 返回解包）；抽出的纯函数必配单测（树转换、查询拼接等）；composable 涉及弹窗/请求时由 api + 纯函数测试覆盖关键分支。
5. **不做范例**：编辑器/树页不用 `DataTable` 时在 PR/文档登记理由（如 quickedit 为 Monaco 编辑器页、taskplan 为懒加载树）；纯本地转换页（如后续 polyform）可不建空 `api.ts`。

### 逐插件迁移登记表（执行时勾选并填日期）

| 插件 | 批次 | 主要债（基线） | 达标 | 冒烟 | 完成日期 | 备注 |
|---|---|---|---|---|---|---|
| datadict | P2 样板 | 9 any；未用 useCrudAction | [x] | [ ] | | 静态验收完成；`any`=0；写操作经 DataTable 内置 useCrudAction |
| taskplan | P2 样板 | 无 api.ts；708 行；3 console.log | [x] | [ ] | | 静态验收完成；主页面 178/224 行；纯函数+api 单测 17 条 |
| quickedit | P2 样板 | 无 api.ts；508 行；未用 DataTable | [x] | [ ] | | 静态验收完成；`useQuickEdit` 拆分；无 DataTable 理由：Monaco 编辑器页 |
| datacache | P3-1 | 未用 useCrudAction（核实） | [x] | [ ] | | 静态验收完成；读/写经 DataTable 内置 useCrudAction；api 单测 2 条 |
| standarddata | P3-1 | 3 any；未用 useCrudAction | [x] | [ ] | | 静态验收完成；`any`=0；经 DataTable 内置 useCrudAction；api 单测 3 条 |
| filelink | P3-1 | 1 any；未用 useCrudAction | [x] | [ ] | | 静态验收完成；`any`=0；经 DataTable；api 单测 2 条；无轮询 |
| sshconn | P3-1 | 3 any；未用 useCrudAction；测试连接读取错位 | [x] | [ ] | | 静态验收完成；`any`=0；修复 `test` 返回契约（`res.serverVersion`）；api 单测 3 条 |
| dashboard | P3-2 | 无 DataTable（图表页） | [x] | [ ] | | 静态验收完成；`any`=0；图表组件异步懒加载；无 DataTable 理由：仪表盘图表页；api 单测 3 条 |
| dbmonitor | P3-2 | 6 any；只读为主 | [x] | [ ] | | 静态验收完成；`any`=0；只读无写操作（DoD 3 N/A）；api 单测 3 条 |
| svcregistry | P3-2 | 5 any；未用 useCrudAction | [x] | [ ] | | 静态验收完成；`any`=0；写操作经 DataTable 内置 useCrudAction；补齐 FormField.validate/max 生效；api 单测 2 条 |
| portfwd | P3-2 | 6 any；未用 useCrudAction | [x] | [ ] | | 静态验收完成；`any`=0；状态开关走 useCrudAction；无轮询（N/A）；api 单测 3 条 |
| sdk | P3-3 | 无 api.ts；无 DataTable；5 any | [x] | [ ] | | 静态验收完成；`any`=0；新建 `api.ts` 并清理 `utils/api.ts` 旧 sdk 函数；无 DataTable 理由：卡片式版本网格；api 单测 2 条 |
| cronjob | P3-3 | 8 any；未用 useCrudAction | [x] | [ ] | | 静态验收完成；`any`=0；`runJob` 走 useCrudAction；预览定时器卸载清理；api 单测 4 条 |
| project | P3-3 | 8 any；左右双表耦合 | [x] | [ ] | | 静态验收完成；`any`=0；`useProjectSelection` + `buildProjectQuery` 拆分；api 单测 4 条 + 选中联动 3 条 |
| shareddata | P3-3 | 3 any；5s 轮询 | [x] | [ ] | | 静态验收完成；`any`=0；轮询 P1 已迁 useQuery；api 单测 3 条 |
| items | P3-4 | 24 any；483 行 | [x] | [ ] | | 静态验收完成；`any`=0；`Items.vue` 213 行（`useItems.ts`）；api 单测 4 条 |
| bookmark-cleanup | P3-4 | 8 any；410 行 | [x] | [ ] | | 静态验收完成；`any`=0；`BookmarkCleanup.vue` 213 行（`useBookmarkCleanup.ts`）；api 单测 6 条 |
| envvar | P3-4 | 490 行；未用 DataTable（编辑器页） | [x] | [ ] | | 静态验收完成；`Environment.vue` 278 行（`useEnvVars.ts`）；卸载冲刷防抖保存；api+helpers 单测 6 条；无 DataTable 理由：双栏树编辑器 |
| polyform | P3-4 | 纯本地转换、无后端接口；486 行；未用 DataTable | [x] | [ ] | | 静态验收完成；`any`=0；`Polyform.vue` 339 行（`usePolyform.ts`）；无 `api.ts`（纯本地 N/A）；`guessFormat` 单测 2 条 |
| proxy | P3-5 | 无 api.ts；隐藏只读页 | [x] | [ ] | | 静态验收完成；新建 `api.ts`（hostname/历史/书签）+ 单测 4 条；页面保持只读占位 |

---

## 6. 执行约定（稳的做法）

- **每批一个独立 PR / 提交序列**，按插件拆分 commit；任意单个插件可单独回退。
- **行为等价**：重构不顺手改交互、文案、接口字段；发现缺陷先记录，另开修复。
- **先测后改**：P0 后新代码必须带对应单测或登记豁免；改 composable 必须先补测试。
- **CI 门禁**：`lint`、`typecheck`、`test`、`build` 全绿才合入；`any` 棘轮只降不升。
- **棘轮思路**：存量指标写入基线，CI 用差值门禁（不许新增），批次内逐步清零，避免"一次开 strict 导致大爆炸 PR"。
- **本地回归**：需要后端本地栈；起栈、重启、部署前先沟通并取得同意，不在未确认时操作系统服务。
- **文档同步**：完成一批后更新 `docs/MODULE_INDEX.md` §5 存量偏离清单与本文件登记表；架构变化回写 `docs/architecture.md` §5。
- **代码提交**：默认不自动提交 / 推送；提交信息 `<type>(ui): 中文说明`（`refactor` / `test` / `chore` / `fix`）。

### 6.1 前端底座约定（P1 冻结，P2/P3 按此执行）

1. **契约与命名**
   - `src/api/types.ts` 是传输契约单一事实源（`ApiResponse` / `PageResult` / `Pagination` / `ActionMeta` / `EntityID`）；错误统一用 `src/api/error.ts` 的 `ApiError`。
   - 后端 `snake_case`、前端 `camelCase`，转换只发生在各插件 `api.ts`；类型对照后端 Controller / VO 手写，`openapi.yaml` 冻结不引入生成。
   - 新接口函数必须显式写出入参 / 返回类型（`Promise<明确类型>`）；`useRestApi<T>` 的 `create/update/remove` 返回后端回显对象类型，`remove` 为 `Promise<void>`。
2. **错误与提示（一次操作只提示一次）**
   - 请求层：拦截器只做契约校验与归一化；**仅 401** 清 token / 跳登录 / `showError` 并标 `notified`；其余错误一律 `reject ApiError`，不弹 toast。
   - 调用方：写操作走 `useCrudAction().run(task, {error})`；手动 catch 用 `showError(resolveErrorMessage(e, '兜底'))`；已 `notified` 的错误跳过。
   - 兜底：未捕获的 Promise rejection / 组件异常由 `utils/errorHandler.ts` 提示一次（取消类错误静默）；`showError` 对同文案 800ms 去重（应对存量页面重复 catch）。
   - 请求取消由 `action(..., {signal})` 透传；取消不提示、不计错误。
3. **数据获取（useQuery）**
   - 轮询 / 共享查询走 `useQuery`：传 `key` 写缓存、`fetcher(signal)` 必须透传 signal、默认隐藏暂停且恢复可见立即补一次、卸载自动 abort/stop。
   - 一次性且不轮询的页面取数仍可保留原生写法（不强制迁移）；P3 迁移页面时优先收敛到 `useQuery` 或 `useDataTable`。
   - 错误只写入 `error`/错误态，不在 composable 内弹 toast。
4. **列表与表单三态**
   - `DataTable`：加载态 `v-loading`、错误态 `ErrorState` + 重试、空态 `#empty` 插槽（`emptyText` 默认「暂无数据」）；页面不再手写空/错/加载占位。
   - `DataFormDialog`：`saving` 控制保存中按钮态；必填校验与自定义校验由 `FormField.required` / `validate` + `useFormDefaults.validateFormFields()` 承担（`DataTable.save()` 提交前调用），数值字段 `min` / `max` 透传 `el-input-number`。
   - 列表取数失败进 `useDataTable.error`，不向全局抛出；本地数据模式无错误态。
5. **刷新信号 store**
   - `pendingTasksStore` / `taskPlansStore` 只保存版本号（`pendingTasksVersion` / `taskPlansVersion`），不缓存业务数据。
   - 触发方：完成 / 取消 / 评分 / 延期 / 复习等写操作成功后调用 `refreshPendingTasks()` / `refreshTaskPlans()`；消费方：`watch(version, () => refresh())` 重新取数（`PendingTaskBadge`、`PendingTask`、`TaskPlan`）。
6. **`any` 棘轮**
   - `scripts/check-any-budget.mjs` 预算随 `pnpm lint` 执行，当前 176 行；只减不增，清理后同步下调预算，P3 清零后改为 0。

---

## 7. 风险与边界

| 风险 | 应对 |
|---|---|
| 开 `strict` 一次性报错过多 | 实测 strict 全量仅 3 处错误，已一次开启并修复；此后以 `strict: true` 为基线，禁止回退关闭 |
| 拆分巨型页面引入行为回归 | 每拆一步一个 commit；关键逻辑先抽 composable 并补单测；人工冒烟覆盖主路径 |
| 修复"双 toast"改变用户感知 | 只去重、不改变成功/失败提示的文案与时机；单测覆盖 |
| 重构与性能优化交叉导致难定位 | 性能优化全部放 P4，之前只记录数据不动加载策略 |
| 范围蔓延（顺手改后端 / 扩展 / 加功能） | 明确不做清单；发现跨端问题另开单，不在本专题内处理 |
| 本地栈不可用导致回归阻塞 | 先完成不依赖运行时的静态任务（类型、单测、拆分），动态冒烟排到栈可用时统一补；不擅自起服务 |

---

## 8. 附录

### 8.1 基线记录（P0 实测后填写）

| 项 | 改造前 | P0 后 | P1 后 | P2 后 | P3 后 | P4 后 |
|---|---|---|---|---|---|---|
| `vue-tsc` 错误数 | 100（src 37 + node_modules 63） | 0 | 0（`strict: true`） | 0 | 0 | 0 |
| ESLint 告警/错误数 | 23 错误 / 208 告警（any 198、unused 10） | 0 错误 / 223 告警（any 196、mutating-props 17、unused 10） | 0 错误 / 206 告警（any 179、mutating-props 17、unused 10） | 0 错误 / 187 告警（any 160、mutating-props 17、unused 10） | 0 错误 / 27 告警（mutating-props 17、unused 10） | 0 错误 / 0 告警 |
| `rg '\bany\b' chaos-ui/src` 行数 | 195 | 193 | 176（预算上限 176） | 158（预算上限 158；3 个样板插件内 0） | 0（预算上限 0） | 0 |
| 无 `api.ts` 页面插件数 | 5 | 5 | 5 | 3（剩 `sdk`、`polyform`*、`proxy`；*polyform 待确认豁免） | 0（`echarts` 能力插件；`polyform` 纯本地豁免登记） | 0 |
| `utils/api.ts` 引用数 | 4 | 4 | 4 | 3（剩 `main.ts`、`Home.vue`、`sdk/Sdk.vue`） | 0（文件已删除） | 0 |
| `pnpm build` 耗时（s） | 约 1.9（P0 实测） | 1.87（`pnpm check` 串联合计 8.5s） | 1.76（`pnpm check` 串联合计 9.3s） | 1.75（`pnpm check` 串联合计 9.3s） | 1.85 | 1.86 |
| 产物总大小（MB） | 17.3 | 17.32（`public` Monaco 约 14.99） | 17.32 | 17.33 | 17.34 | 17.22（Monaco 静态资源 14.97） |
| 首屏 JS gzip（KB） | 待测 | 350.9（另 CSS 13.6；raw JS 1048.8） | 352.3（另 CSS 13.9；raw JS 1052.8） | 352.3（另 CSS 13.9；raw JS 1052.7） | 352.8（另 CSS 13.9；raw JS 1052.8） | **149.5**（另 CSS 13.9；raw JS 412.8；首屏合计 163.3） |
| 最大单文件行数 | 708 | 702（TaskPlan.vue，已清 3 处 console.log） | 702 | 510（ReviewDialog.vue；样板页 ≤239） | 389（App.vue；全部 `.vue` ≤400） | 389 |
| 单测数量 | 0 | 22（4 个文件） | 36（7 个文件） | 63（12 个文件） | 133（34 个文件） | 135（35 个文件） |
| CI 门禁 | 无 | `.github/workflows/ui-ci.yml`（lint/typecheck/test/build） | 同 P0 + any 预算门禁（lint 内） | 同 P0 + any 预算下调至 158 | 同 P0 + any 预算锁定 0 | 同 P3 + `pnpm budget`（构建性能预算观察期） |

> 首屏统计口径：`dist/index.html` 中非 Monaco 的 `<script src>`、`modulepreload`、样式链接的 gzip 之和。
> P4 优化验证：构建后 `index.html` 不再包含 echarts preload 或 Monaco loader 引用；本地 `vite preview` 实测 Home 首屏资源不含 echarts / Monaco，`/dashboard` 仅新增 `echarts-*.js` 与看板图表 chunk（仍未加载 Monaco）；Monaco 静态资源 `public/assets/monaco`（121 文件 14.97 MB）只在编辑器路由按需请求，建议静态服务器对 `/assets/monaco/*` 配置长缓存；Home 壳层 LCP 272 ms / FCP 204 ms（无后端 API 场景）。
> P4 性能预算（观察期）：首屏 JS gzip ≤170 KB、首屏合计 ≤190 KB、最大 chunk gzip ≤190 KB、dist ≤18.5 MB；由 `scripts/check-build-budget.mjs` 在 `pnpm check` / CI `pnpm budget` 中输出 OK/WARN（暂不阻塞）。
> `any` 两个口径：`rg '\bany\b'` 按行数计（195→193→176→158→66→0）；ESLint `@typescript-eslint/no-explicit-any` 按出现次数计（198→196→179→160→107→0）。

### 8.2 关键文件索引

- 配置：`chaos-ui/package.json`、`chaos-ui/tsconfig.json`、`chaos-ui/vite.config.js`、`chaos-ui/eslint.config.js`、`chaos-ui/vitest.config.js`、`chaos-ui/scripts/check-any-budget.mjs`、`chaos-ui/scripts/check-build-budget.mjs`、`.github/workflows/ui-ci.yml`
- 单测：`src/plugins/registry.test.ts`、`src/utils/request.test.ts`、`src/utils/message.test.ts`、`src/composables/useDataTable.test.ts`、`src/composables/useCrudAction.test.ts`、`src/composables/useRestApi.test.ts`、`src/composables/useQuery.test.ts`、`src/composables/useFormDefaults.test.ts`、`src/plugins/datadict/api.test.ts`、`src/plugins/quickedit/api.test.ts`、`src/plugins/taskplan/api.test.ts`、`src/plugins/taskplan/taskPlanTree.test.ts`、`src/plugins/taskplan/pendingTaskQuery.test.ts`、`src/plugins/datacache/api.test.ts`、`src/plugins/standarddata/api.test.ts`、`src/plugins/filelink/api.test.ts`、`src/plugins/sshconn/api.test.ts`、`src/plugins/dashboard/api.test.ts`、`src/plugins/dbmonitor/api.test.ts`、`src/plugins/svcregistry/api.test.ts`、`src/plugins/portfwd/api.test.ts`、`src/plugins/sdk/api.test.ts`、`src/plugins/cronjob/api.test.ts`、`src/plugins/project/api.test.ts`、`src/plugins/project/useProjectSelection.test.ts`、`src/plugins/shareddata/api.test.ts`、`src/plugins/items/api.test.ts`、`src/plugins/bookmark-cleanup/api.test.ts`、`src/plugins/envvar/api.test.ts`、`src/plugins/envvar/envHelpers.test.ts`、`src/plugins/polyform/polyformFormat.test.ts`、`src/plugins/proxy/api.test.ts`、`src/views/homeHelpers.test.ts`、`src/composables/useDataTableCrud.test.ts`、`src/utils/icons.test.ts`
- P4 新增文件：`src/utils/icons.ts`（路由图标显式映射）、`src/utils/monacoLoader.ts`（Monaco loader 懒加载）、`src/plugins/echarts/register.ts`（ECharts 按需注册，由图表组件懒加载导入）
- 批 5 拆分/新增文件：`src/plugins/proxy/api.ts`、`src/views/useHome.ts`、`src/views/homeHelpers.ts`、`src/views/useMobileBoardScreen.ts`、`src/components/useReviewDialog.ts`、`src/components/ReviewAiPanel.vue`、`src/composables/useDataTableCrud.ts`、`src/types/monaco.d.ts`
- 批 3 拆分文件：`src/plugins/sdk/api.ts`、`src/plugins/project/useProjectSelection.ts`、`src/plugins/project/projectQuery.ts`
- 批 4 拆分文件：`src/plugins/items/useItems.ts`、`src/plugins/bookmark-cleanup/useBookmarkCleanup.ts`、`src/plugins/envvar/useEnvVars.ts`、`src/plugins/envvar/envHelpers.ts`、`src/plugins/polyform/usePolyform.ts`、`src/plugins/polyform/polyformFormat.ts`
- 样板页拆分文件：`src/plugins/taskplan/api.ts`、`useTaskPlan.ts`、`usePendingTask.ts`、`taskPlanTree.ts`、`pendingTaskQuery.ts`；`src/plugins/quickedit/api.ts`、`useQuickEdit.ts`
- 契约与错误：`src/api/types.ts`、`src/api/error.ts`、`src/utils/errorHandler.ts`
- 入口与壳层：`chaos-ui/src/main.ts`、`App.vue`、`router/index.ts`、`theme.ts`、`tokens.css`、`style.css`
- 插件骨架：`src/plugins/registry.ts`、`src/plugins/index.ts`、`src/plugins/types.ts`、`src/plugins/echarts/`
- 请求与状态：`src/utils/request.ts`、`src/utils/message.ts`、`src/composables/useRestApi.ts`、`useDataTable.ts`、`useCrudAction.ts`、`useQuery.ts`、`useDataTableCrud.ts`、`useFormDefaults.ts`、`src/utils/pendingTasksStore.ts`、`taskPlansStore.ts`（`src/utils/api.ts` 已删除）
- 公共组件：`src/components/DataTable.vue`、`DataFormDialog.vue`、`ErrorState.vue`、`ReviewDialog.vue`、`MonacoEditor.vue`、`MonacoDiffEditor.vue`、`CenterPreview.vue`、`TerminalFrame.vue`、`PendingTaskBadge.vue`
- 应用级页面：`src/views/Home.vue`、`MobileBoard.vue`、`Search.vue`、`Example.vue`
- 规范文档：`AGENTS.md`（前端节）、`docs/architecture.md` §5、`docs/MODULE_INDEX.md` §5
- 部署回归：`scripts/chaos.deploy.ps1`（本专题不主动执行）

### 8.3 变更记录

| 日期 | 变更 |
|---|---|
| 2026-12-22 | 初版：现状基线、五阶段计划、单插件达标清单与批次划分 |
| 2026-12-22 | P0 完成：ESLint 10 + vue-tsc + Vitest + ui-ci；类型错误 100→0、lint 错误 23→0；22 条单测；首屏 JS gzip 350.9 KB；`pnpm check` 8.5s 全绿。附带修复类型基线（target/lib→ES2020、skipLibCheck、DataTable/FormField 类型声明、env.d.ts），清理 3 处 console.log；发现 sshconn 测试连接响应读取错位（标注待 P3-1） |
| 2026-12-22 | P1 完成：新增 `api/types.ts` + `api/error.ts`；`strict: true`（0 错误）；请求层 ApiError 归一化 + 401 单点提示 + AbortSignal，业务错误不再自动弹 toast；`useCrudAction`/`useRestApi` 类型化与单点提示；`useQuery`（缓存/失效/取消/可见性轮询）+ 3 处轮询试点迁移；`DataTable` 三态（ErrorState/加载/空态）+ `useDataTable.error`；全局错误兜底 + 路由级错误占位；any 棘轮（176 行预算）；单测 36 条；`pnpm check` 9.3s 全绿。注意：请求层不再自动弹业务错误，静默 catch 的页面在 P3 迁移时统一补错误态 |
| 2026-12-22 | P2 完成（静态验收，冒烟待执行）：`datadict` api 类型化（0 any）+ API 单测；`taskplan` 新增 api.ts 并拆 `useTaskPlan` / `usePendingTask` / `taskPlanTree` / `pendingTaskQuery`（TaskPlan 702→178 行、PendingTask→224 行、树/查询纯函数单测）；`quickedit` 新增 api.ts 收敛 8 处 action 并拆 `useQuickEdit`（QuickEdit→239 行）；移除 `quickedit` 读取不存在 `result.error` 的旧死分支（与后端 ApiError 契约对齐）、`batchPostponeTasks` 改用类型化字段 `skipped`（提示文案不变）；any 158 行（预算 158）；单测 63 条；`utils/api.ts` 引用 4→3；`pnpm check` 9.3s 全绿 |
| 2026-12-22 | P3 批 1 完成（静态验收，冒烟待执行）：`datacache`/`standarddata`/`filelink`/`sshconn` 清 `any` 并补 api 单测（10 条）；`standarddata` api 改用 `ActionMeta`/`RawListResult<T>`；`filelink` 模板去 `as any`（`statusType` 返回标签联合类型）；`sshconn` 修复测试连接契约读取（`res.serverVersion`）并移除旧 JSON 错误解析；4 插件内 `any`=0，全仓 158→151（预算 151）；单测 16 文件 73 条全过；`pnpm check` 10.5s 全绿（warnings 187→181：any 160→154） |
| 2026-12-22 | P3 批 2 完成（静态验收，冒烟待执行）：`dashboard`/`dbmonitor`/`svcregistry`/`portfwd` 清 `any`（4 插件内 0）并补 api 单测 11 条；`dashboard` 图表组件异步懒加载 + 贡献统计错误态；`dbmonitor` 只读（DoD 3 N/A）；`svcregistry` 补齐底座 `FormField.validate` / `max`（`validateFormFields` 接入 DataTable 提交校验、`DataFormDialog` 透传 max，单测 3 条），ServiceKey 正则校验与端口上限真正生效；`portfwd` `#Status` 开关走 `useCrudAction`、`Running` 类型补齐、`setStatus` 返回 `PortForward`；本批 4 页均无轮询（useQuery N/A 登记）；全仓 any 151→128（预算 128），单测 21 文件 87 条；`pnpm check` 10.4s 全绿（warnings 181→157） |
| 2026-12-22 | P3 批 3 完成（静态验收，冒烟待执行）：`sdk` 新建 `api.ts` 并清理 `utils/api.ts` 旧 sdk 函数（`utils/api` 引用 3→2）；`cronjob` `runJob` 走 `useCrudAction`、预览定时器卸载清理；`project` 拆分 `useProjectSelection.ts` + `projectQuery.ts` 并补选中联动单测；`shareddata` 清 `any` 并补 api 单测；4 插件内 `any`=0，全仓 128→101（预算 101）；单测 26 文件 103 条；`pnpm check` 10.6s 全绿（warnings 157→133） |
| 2026-12-22 | P3 批 4 完成（静态验收，冒烟待执行）：`items`/`bookmark-cleanup`/`envvar`/`polyform` 去 `any`（items api 13+页面 11、bookmark 3+5、polyform 3 → 0）并拆 composable（Items 213 行、BookmarkCleanup 213 行、Environment 278 行、Polyform 339 行）；`envvar` 修复自动保存生命周期（卸载冲刷防抖保存、blur 用 flushAutoSave 去重复提交）；`polyform` 确认纯本地转换登记 `api.ts` N/A；全仓 any 101→66（预算 66），单测 31 文件 121 条；`pnpm check` 11.6s 全绿（warnings 133→96） |
| 2026-12-22 | P3 批 5 完成 / P3 静态验收完成（冒烟待执行）：`proxy` 补 `api.ts`；`Home` 迁出旧 api 并拆 `useHome`/`homeHelpers`（446→322 行，修复重复 `loadFrequent` 与防抖定时器清理）；`main.ts` 迁移 `getHostname`、去 2 处 `any`；**删除 `utils/api.ts`**（引用 0）；`DataTable` 去 17 处 `any` + 抽 `useDataTableCrud`（448→377 行）；`ReviewDialog` 拆 `useReviewDialog` + `ReviewAiPanel`（510→239 行）；`CenterPreview`/`DataFormDialog`/`TaskPlanForm`/`BookmarkMenu`/图表/Monaco/extension 宽泛类型清零；`MobileBoard` 抽 `useMobileBoardScreen`（448→386）；`App` 清理未使用命令面板死代码（402→389）；`request.action` 默认泛型 `unknown`；全仓 `any`=0（预算 0），全部 `.vue` ≤400 行，单测 34 文件 133 条，`pnpm check` 全绿（ESLint 0 错误 / 27 告警：mutating-props 17、unused 10 留待 P4 清理）。本地人工冒烟等后端稳定后统一执行 |
| 2026-12-22 | P4 完成（本地冒烟待执行）：首屏 JS gzip 352.8→149.5 KB（-57.6%）、首屏合计 366.7→163.3 KB、产物 17.34→17.22 MB；本地 `vite preview` 实测 Home 壳层 LCP 272 ms / FCP 204 ms，Home 首屏无 echarts/Monaco 请求、`/dashboard` 按需加载 echarts 分块；Element Plus 图标改 `utils/icons.ts` 显式映射（19 个）+ `icons.test.ts` 覆盖校验；Monaco loader 从 `index.html` 移除、改 `utils/monacoLoader.ts` 编辑器挂载时懒加载（静态资源 121 文件 14.97 MB，附长缓存建议）；ECharts 注册拆 `plugins/echarts/register.ts` 仅图表组件导入（`index.html` 无 echarts preload）；新增构建性能预算 `scripts/check-build-budget.mjs` 接入 `pnpm check` 与 CI `pnpm budget`；`DataFormDialog`/`TaskPlanForm` 改用 `defineModel` 消除 mutating-props，清理未使用变量与死代码 → ESLint 0 错误 / 0 告警；`console.log`=0；同步更新 `AGENTS.md` / `docs/architecture.md` / `docs/MODULE_INDEX.md`；不开启路由预取与 `keep-alive`（决策记录在 P4 节）；单测 35 文件 135 条；`pnpm check` 全绿 |

> AI生成
