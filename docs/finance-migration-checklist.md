# 家庭财务迁移清单（home-finance → chaos-lib）

> 目标：把 `D:\project\active\home-finance` 的全部功能迁入 chaos-lib，作为独立业务插件；
> **个人物品（`items`）模块弃用**；财务模块单独占一个菜单；数据库表统一 `finance_` 前缀。
> 状态：**后端已完成（2026-12-25）**——`chaos-go/internal/domain/finance` 全部接口、8 张表迁移 SQL、默认分类种子、单测均已落地；
> **前端已完成（2026-12-25）**——`src/plugins/finance`：明细视图（列表筛选 + 详情抽屉 + 新增/编辑/删除 + 账单导入）、余额核对视图（**观察点模型**：记观察点 / 点后净流 / 推算余额 / 区间对账差异）与账户管理视图（DataTable 内置 CRUD + 信用卡专属字段条件显隐 + 归档开关 + 分期抽屉：添加/还一期/删除），菜单分组「财务」。
> 后端同日重构余额核对为观察点模型（`finance_balance_observes`，废弃单值 `balance` action；推算余额随导入 / 交易变动自动重算）。
> **看板视图已完成（2026-12-29）**——`/finance/dashboard`：月度汇总主卡（净资产 / 总资产 / 总负债 / 上月结余 / 储蓄率）+ 三图（支出分类环形饼 / 每日支出面积线 / 收入来源饼，明暗主题适配）+ 下月到期账单表（合并信用卡还款与分期）+ 家底明细（账户卡片栅格 / 分期含还一期 / 存款 / 债务 / 物品汇总与折叠明细）；后端同步定两条口径：**看板账户侧仅统计 real 真实账户**（imported 通道不进 Cards 与资产/负债合计，避免零基线小计污染），**总资产 = 借记 + 储蓄(savings) + 理财(investment) 账户余额 + 存款本金 + 预计收益**。
> **内部划转配对 + 毛支出口径已完成（2026-12-29）**——新增 `finance_transaction_links` 表（finance_transactions 自关联）：银行流水腿 × 钱包到账腿一一配对（`finance-links`：pair / unpair / autoPair / detail / candidates），自动识别（同额 + 日期差 ≤3 天 + 摘要关键词，钱包内部互转与已拆双腿行不参与，信用卡还款不自动处理）+ 明细页详情抽屉手动标记 / 解除 / 候选选择；看板月支出改为**毛支出口径**（`SUM(-amount) WHERE direction=expense` 且排除已关联行，中性 / 收入行不再冲减），对账 / 导入去重 / 明细语义零改动；导入完成后自动跑一次全量配对（幂等，失败仅告警）。
> **物品资产前端 + 个人物品清理 + 数据迁移已完成（2026-12-29）**——`/finance/assets` 物品资产页（汇总卡 / 类目与状况筛选 / 归档开关 / 字典下拉增删改）；`finance-assets/list` 补齐关键词 / 类目 / 状况 / 账户过滤与白名单排序；旧 `items` 前后端已删除，`chaos-go/cmd/migrate-items` 将存量物品幂等迁入 `finance_assets`（已执行）。
> 待办：其余前端视图（收入 / 存款 / 债务）；§6 历史数据迁移按需执行（新库无需）。
> 待确认项见 §9，其余按 §8 顺序执行。

## 0. 落点与命名约定（默认方案）

| 项 | 取值 |
|---|---|
| 后端模块 | `chaos-go/internal/domain/finance`（插件 ID `finance`，名称「家庭财务」） |
| 前端插件 | `chaos-ui/src/plugins/finance/`，路由 `/finance`，侧栏新分组「财务」下的唯一菜单项 |
| 页面形态 | 单入口 `/finance`，页内 Tab 切换 9 个视图（看板/账户/核对/明细/导入/收入/存款理财/物品/债务） |
| 数据库表前缀 | `finance_`（8 张，见 §2） |
| API 前缀 | `finance-*`（见 §3） |
| 路由/菜单 | `router/index.ts`：`MENU_GROUP_ORDER` 增加 `'财务'`；`MENU_GROUP_BY_PATH['/finance'] = '财务'`；`registry.ts` `MENU_PLUGIN_ORDER` 加 `'finance'` |

> 注：前端插件目录由 `import.meta.glob('./*/index.ts')` 自动登记，无需改 `plugins/index.ts`。

---

## 1. 弃用「个人物品」清单

### 后端
- [x] 删除目录 `chaos-go/internal/domain/items/`（handler/service/repository/model/dto/plugin + 测试）
- [x] `chaos-go/internal/app/app.go` 移除 `_ "chaos-go/internal/domain/items"`（空白导入）
- [x] 核对 `chaos-go/migrations/chaos_postgres_seed.sql` 中物品相关字典种子（物品分类 / 存放位置 / 购入来源）：**保留**——现由财务「物品资产」页类目 / 位置下拉复用
- [x] 历史表 `items`、`item_records`、`item_assemblies` **不删、数据保留**（`items` 数据已由 `cmd/migrate-items` 迁入 `finance_assets`；records / assemblies 留档，不再有读写入口）；`item_category` / `item_location` 旧表此前已 DROP，分类数据在 `dict_data`

### 前端
- [x] 删除目录 `chaos-ui/src/plugins/items/`（含 api.ts / Items.vue / useItems.ts / 测试）
- [x] `chaos-ui/src/plugins/registry.ts`：`MENU_PLUGIN_ORDER` 移除 `'items'`
- [x] `chaos-ui/src/router/index.ts`：`MENU_GROUP_BY_PATH` 移除 `'/items'`
- [x] `chaos-ui/src/components/AppHeader.vue`：快捷入口「新建个人物品」→ 替换为「物品资产」(`/finance/assets`)
- [x] 全仓搜索确认无其它 `plugins/items` 引用（命令面板由 `flattenMenu` 自动生成，无需改）

### 文档
- [x] `docs/MODULE_INDEX.md`：§1 主表删除「个人物品」行；§2 业务模块数调整；§3 插件目录列表移除 `items`；§4 交叉引用检查
- [x] `README.md`：功能一览/页面表中涉及个人物品的描述清理，并补充家庭财务入口
- [x] `docs/backend-baseline.md`：`domain/items` 路由条目清理

---

## 2. 数据库表（统一前缀 `finance_`）

所有模型嵌 `crud.BaseModel`（`id / created_at / updated_at / is_deleted smallint`，软删），`TableName()` 返回下表名；列名按 GORM 默认 snake_case，不写 `gorm:"column:..."`；`plugin.go` 的 `Models` 全量登记。

### 2.1 `finance_accounts`（账户）
| 字段 | 类型 | 说明 |
|---|---|---|
| name | varchar(100) not null | 名称（微信零钱/微信零钱通/支付宝余额/余额宝/QQ钱包余额 置顶排序） |
| bank | varchar(100) | 银行 |
| type | varchar(20) not null | `debit` / `credit` / `savings` / `investment`（原中文枚举改代码，前端映射标签） |
| last4 | varchar(4) | 卡尾号 |
| balance | float64 | 当前余额/欠款（信用卡为负） |
| lqt_yield | float64 | 零钱通累计收益（账单不含，单独录入） |
| credit_limit | float64 | 信用卡额度 |
| billing_day | int (1-28) | 账单日 |
| due_day | int (1-28) | 还款日 |
| note | text | 备注 |
| archived | bool | 归档 |

> 旧表已废弃的 `off_bill_adjustment` 不带。

### 2.2 `finance_installments`（信用卡分期）
`account_id`(index, FK)、`title`、`total_amount`、`total_periods`、`paid_periods`、`fee_rate`、`period_amount`、`start_date`(date)、`status`(`active`/`done`)、`note`

### 2.3 `finance_categories`（分类）
`name`(varchar 50)、`kind`(`expense`/`income`)；唯一索引 `(name, kind)`（软删下需注意唯一冲突）
种子（首次空表写入）：支出 15 个、收入 6 个，清单见 home-finance `models/catalog.py`。

### 2.4 `finance_transactions`（交易明细，核心表）
| 字段 | 说明 |
|---|---|
| tx_date (date, index) | 交易日期 |
| tx_datetime (*time) | 账单原始完整时间 |
| source (varchar 20, index) | 微信 / 支付宝 / 京东 / QQ钱包 / 手动 |
| raw_category (varchar 100) | 平台原始分类 |
| category_id (*int) | 映射后分类 |
| counterpart (varchar 200) | 交易对方 |
| description (varchar 300) | 描述 |
| amount (float64) | 支出负 / 收入正 / 中性交易原始正数 |
| direction (varchar 20, index) | `expense` / `income` / `neutral` |
| transfer_to_account_id (*int) | 中性交易内部划转转入账户（account_id 为转出方） |
| note (text) | 备注 |
| account_id (*int) | 关联账户 |
| trade_no (varchar 100, index) | 平台订单号（去重键） |
| merchant_no (varchar 100, index) | 商户单号 |
| status (varchar 50) | 平台状态（支付成功/退款等） |
| is_effective (bool, index) | 是否生效（统计只算 true） |
| payment_method (varchar 100, index) | 支付方式原文 |

### 2.5 `finance_debts`（家庭债务）
`creditor`、`description`、`total_amount`、`paid_amount`、`due_date`(*date)、`note`、`settled`(bool)

### 2.6 `finance_incomes`（手动收入）
`income_date`(date, index)、`source`、`amount`、`note`、`account_id`(*int)

### 2.7 `finance_deposits`（存款/理财）
`name`、`type`(`fixed`/`wealth`)、`principal`、`annual_rate`、`start_date`、`end_date`(*date)、`is_floating`(bool)、`current_value`、`note`、`account_id`(*int)

### 2.8 `finance_assets`（物品资产）
`name`、`category`、`purchase_date`、`purchase_price`、`used_since`(*date)、`current_value`、`condition`(`in_use`/`idle`/`stored`/`sold`/`scrapped`/`lost`)、`location`、`account_id`(*int)、`serial_no`、`note`、`archived`(bool)

### 2.9 迁移脚本
- [ ] 在 `chaos-go/migrations/chaos_postgres_update.sql` 末尾追加建表/索引 DDL（注明日期与用途）；**不修改** `chaos_postgres_schema.sql`
- [ ] `chaos_postgres_seed.sql` 追加默认分类种子（幂等）
- [ ] 存量 PostgreSQL 需先应用 `is_deleted boolean → smallint` 变更（见 AGENTS）

---

## 3. 后端结构（`internal/domain/finance`）

### 3.1 文件拆分（按 AGENTS 分层 `handler → service → repository → config.DB()`）
- `model.go`：8 个模型 + 枚举常量（`AccountType`、`InstallmentStatus`、`DepositType`、`AssetCondition`、方向/分类 kind 常量）
- `plugin.go`：`plugin.Register`（`Meta.ID = "finance"`，`Models` 8 个，`RegisterRoutes`）
- `handler.go`：路由挂载 + 参数解析 + `renv.Success/Error` + `httpx.MapError`
- `dto.go`：入参/出参结构（派生字段：剩余期数、剩余金额、下一期到期日、预计收益、预计本息、持有天数、贬值额、贬值率、使用年限）
- `repository.go`：GORM 查询（`config.DB()` 唯一出现处；手写 `db.Table(...)` 联表/子查询需补 `is_deleted = 0`）
- `service.go`：CRUD + 业务规则（分期、收益、折旧、看板、余额核对）
- `service_import.go` + `import_parse_*.go`：账单导入解析（纯函数，按平台拆文件，便于单测）
- `service_import_match.go`：支付方式解析、分类同义词映射、约 190 条关键词词表、内部划转规则
- `seed.go` 或 `Configure`：默认分类幂等播种
- 测试：`*_test.go`（解析纯函数、收益/折旧/分期/核对公式、导入去重）

### 3.2 API（`POST /api/v1/<prefix>/<action>`，走 `crud.RegisterActions` 或自定义 `g.POST`）
| 前缀 | 动作 |
|---|---|
| `finance-accounts` | CRUD（list/get/create/update/delete；Balance/LqtYield 为推算缓存，Protected 不可写）+ `reconcile`（观察点模型核对聚合） |
| `finance-observes` | 余额观察点：list/update/delete（通用 CRUD，filter `account_id`）+ 自定义 create（同日去重 / 创建后重算缓存）+ `analysis`（相邻区间净流 / 期望 / 差异 + 尾段） |
| `finance-installments` | list/get/create/update/delete + `pay`（还一期） |
| `finance-categories` | CRUD |
| `finance-transactions` | CRUD + `summary`（按分类汇总，带日期区间） |
| `finance-deposits` | CRUD |
| `finance-debts` | CRUD |
| `finance-incomes` | CRUD |
| `finance-assets` | CRUD + `summary`（按类目/状况汇总） |
| `finance-import` | `importBills`（单/多文件，multipart 上传）、`preview`（可选） |
| `finance-dashboard` | `overview`（按 year/month 返回看板聚合） |

### 3.3 技术注意点
- [ ] 现有 `web.Context` 暴露 `Request *http.Request`，但框架未封装 multipart：上传接口直接用 `c.Request.ParseMultipartForm` / `FormFile` 读取，并配置大小上限（原项目 50 MB）
- [ ] 解析 xlsx 需引入 xlsx 读取库（如 `github.com/xuri/excelize/v2`）或自写 zip+xml 解析（go.mod 目前没有）
- [ ] 交易列表筛选：日期区间 / source / category_id / account_id / is_effective / 分页（原 limit 200 上限 2000）；大数据量走 `pagination`
- [ ] 统计口径统一只算 `is_effective = true`；软删数据不参与
- [ ] 时间字段 JSON 用统一格式（`value-format="YYYY-MM-DDTHH:mm:ssZ"`）

---

## 4. 业务规则迁移清单（易漏项）

### 4.1 账单导入
- [ ] 平台识别：按文件名（qq/微信/wechat/支付宝/alipay/京东/jd）再按文件头文本，兜底用默认平台
- [ ] CSV 编码探测 `utf-8-sig → utf-8 → gbk → gb18030 → gb2312`；分隔符 `,` / `\t`；按特征列命中数打分定位表头（≥3）；清洗表头首尾空白
- [ ] xlsx：定位含「交易时间」的表头行（跳过前 17 行说明）；Excel 日期序列号兜底
- [ ] 列名模糊匹配（交易时间/交易创建时间/付款时间、交易对方、商品说明/商品名称、收/支、金额、交易分类、交易类型、交易状态/当前状态、交易订单号/交易号、商家订单号/商户单号、支付方式/收付款方式、备注）
- [ ] 通用：所有原始行入库（关闭/失败/撤销/冻结 → `is_effective=false`）；金额格式清洗（¥、逗号）；支付方式为 `/` 视为空；备注 `/`、`--` 视为空
- [ ] 微信：`亲属卡` 交易描述加 `[亲属卡]`；收入无支付方式 → 状态含「已转入零钱通」→ 零钱通，否则零钱；中性交易保留
- [ ] 支付宝：`&` 组合取主卡；`信用卡分期(6607) 3期` → `信用卡(6607)`（储蓄卡同）；收支为空默认「账户余额」；收/支非收入支出 → 中性
- [ ] 京东：收/支非收入支出时，描述含「收益发放」或以「退款」开头 → 收入，否则中性
- [ ] QQ钱包：提现/充值/转出 → 中性；「已全额退款」→ 不生效；「有退款X元」部分退款 → 净支出并写备注；金额为空时支付方式归一（收入→QQ钱包余额，支出空/`/`/余额支付→QQ钱包余额）；「其他」不绑账户；收红包描述取状态
- [ ] 去重：`trade_no` 相同跳过
- [ ] 自动建卡：支付方式解析（微信零钱/零钱通、数字人民币XX钱包(N)、银行信用卡(N)/储蓄卡(N)、支付宝余额/余额宝/花呗、QQ钱包余额、仅银行名；不建卡白名单：微信支付/余额/京东白条/京豆/E卡/花呗分期/骑行卡）；同名复用 → 无尾号按银行+类型匹配 → 新建（备注「导入账单自动创建」）；同尾号同类型兼容不同命名
- [ ] 中性交易内部划转账户解析：支付宝约 20 条描述规则；QQ钱包提现/充值/转出；微信转入零钱通-来自X、零钱通转出-到X、零钱提现、零钱充值
- [ ] 自动分类顺序：原始分类精确 → 同义词（含支付宝分类归并）→ 交易对方关键词 → 商品描述关键词；支出行只在支出分类找，收入行只在收入分类找
- [ ] 退款不生效联动：`trade_no` 含 `_`、状态含退款或描述以退款开头 → 关联前缀原交易，原交易不生效则退款也不生效
- [ ] 批量导入：逐文件独立结果（总条数/成功/不生效/跳过重复/失败原因），单文件失败不影响其余

### 4.2 看板（默认取上月）
- [x] 汇总：`总资产 = 借记 + 储蓄 + 理财三类 real 账户余额 + 存款本金 + 存款预计收益`；看板账户侧仅取 Kind=real（imported 通道不进合计，2026-12-29 定稿）；`总负债 = 信用卡欠款(abs) + 未结清债务剩余`；`净资产 = 总资产 - 总负债`；另返回上月收支、存款本息、信用卡欠款、债务剩余
- [x] 月支出 = **毛支出口径（2026-12-29 修订）**：`SUM(-amount) WHERE direction='expense'` 且排除 `finance_transaction_links` 已关联行；中性行（含钱包划转腿）与收入行不再冲减支出数字。此前为「全量生效交易净额取绝对值」，银行卡 ↔ 钱包互转在单腿导入 / 跨月时会造成虚增虚减
- [x] 内部划转配对（2026-12-29）：`finance_transaction_links` 自关联表 + `finance-links` 接口（pair / unpair / autoPair / detail / candidates）；自动规则 = 银行流水 expense/income 腿（摘要含 微信/支付宝/零钱/余额宝/QQ/提现/充值）× 钱包 neutral 腿（对手账户为银行卡类），同额 + 日期差 ≤3 天，多候选按时间顺序一对一贪心；导入后自动跑全量（幂等），明细页详情抽屉可手动标记 / 解除 / 自动识别
- [ ] 上月支出按分类（过滤生效交易，汇总非零）、上月每日支出、上月收入按来源
- [ ] 下月到期账单：信用卡（余额≠0，按 due_day 落到下月，日号超月长取月末）+ 进行中分期且下期到期落在下月
- [ ] 进行中分期列表（含派生字段）、未结清债务、存款理财、物品资产汇总（4 项）+ 明细
- [ ] 归档账户/归档物品/已结清债务不进看板

### 4.3 余额核对（观察点模型，重构于 2026-12-25）
- **观察点**（`finance_balance_observes`）：某日日末的账户真实余额快照（账户+日期唯一，日期粒度）
- **推算余额 = 最新观察点余额 + 该点之后的生效净流**；无观察点时从 0 基线累计全部净流；写入 `finance_accounts.balance` 缓存（看板直接读，导入 / 交易增删改 / 观察点增删后自动重算）
- **对账差异（核心能力）**：`diff = s2.balance − (s1.balance + netFlow(s1→s2])`，相邻两个观察点之间算一笔；首点 vs 隐式零基线 → 揭示导入账单与真实世界的缺口（漏导 / 退款未覆盖）
- 净流口径：`收入 − 支出 + 内部转入 − 内部转出`（按 direction 或 amount 符号兼容旧数据，仅 is_effective）；自转（双腿同账户）不计
- 观察点可附带 `lqt_yield`（零钱通累计收益快照，仅记录展示）；已废弃旧 `balance` action（单值覆盖保存，无对账能力）

### 4.4 派生计算
- 分期：剩余期数、剩余金额、下一期到期日（开始日逐月 + paid 期，日取 min(day,28)，早于今天则取今天）、还一期满期置 done
- 存款：持有天数（end_date 或今天）、固定收益 `本金×年化%×天数/365`、浮动收益 `当前估值-本金`、本息
- 资产：贬值额、贬值率%、持有天数、使用年限（/365.25）
- 债务：剩余 = 总额 - 已还
- 账户排序：常用钱包置顶优先级（微信零钱、微信零钱通、支付宝余额、余额宝、QQ钱包余额）→ 类型 → id

---

## 5. 前端清单（`chaos-ui/src/plugins/finance/`）

- [ ] `index.ts`：`registerPlugin`，`meta.id = 'finance'`，路由 `/finance`，`meta: {title: '家庭财务', icon: 'Money', group: '财务'}`
- [ ] `api.ts`：集中声明所有类型与请求函数，走 `action()` / `useRestApi`（资源名 snake_case，前端字段 camelCase）
- [ ] 页面组件（按视图拆分，单页 Tab 组合，使用 Element Plus）：
   - [x] 看板（2026-12-29）：5 张主卡（净资产 / 总资产 / 总负债 / 上月结余 / 储蓄率）+ 3 个 ECharts 图（支出分类环形饼 Top6+其他、每日支出平滑面积线整月零填充、收入来源饼），明暗主题实时换色 + 下月到期账单表（按到期日排序，带合计）+ 家底明细（账户卡片栅格、分期表含还一期、存款表、债务表、物品汇总与折叠明细）
  - [x] 账户：列表（含分期展开/分区）+ 账户表单弹窗 + 分期表单弹窗 + 还一期/删除（Balance 为推算缓存只读，真实余额在核对页录观察点）
  - [x] 核对（观察点模型）：逐账户行（最新观察点 / 点后净流 / 推算余额 / 最近对账差异）+ 记观察点弹窗 + 观察点历史抽屉（区间净流/期望/差异）+ 汇总卡
  - [ ] 明细：筛选（日期区间、来源、分类、账户、是否生效）+ 表格 + 新增/编辑/删除弹窗 + 分页
  - [ ] 导入：平台选择（默认兜底）+ 多文件选择 + 批量上传 FormData + 结果汇总与按文件明细
  - [ ] 收入：列表 + 添加弹窗 + 删除
  - [ ] 存款理财：列表（含持有天数、预计收益、本息）+ 增删改弹窗（固定/浮动切换当前估值）
   - [x] 物品：列表 + 汇总（类目/状况）+ 增删改弹窗（状况、类目下拉）；已落为 `/finance/assets`（`FinanceAssets.vue` + `useFinanceAssets.ts`，类目 / 位置复用 `item_category` / `item_location` 字典，含归档开关与折旧汇总）
  - [ ] 债务：列表（含剩余）+ 增删改弹窗
- [ ] 图表按 `plugins/echarts/register.ts` 按需注册方式引入
- [ ] 提示/确认走 `utils/message.ts`（不直接 import `ElMessage`/`ElMessageBox`）；写操作走 `useCrudAction`
- [ ] 组件选型：密集表用 `DataTable`；小数据列表可用 `DataList`
- [ ] 菜单配置：`router/index.ts` 的 `MENU_GROUP_ORDER` 加 `'财务'`、`MENU_GROUP_BY_PATH` 加 `'/finance'`；`registry.ts` 的 `MENU_PLUGIN_ORDER` 加 `'finance'`
- [ ] 上传：axios 请求头 `Content-Type` 为 JSON，上传需单独实例/移除该头并设 `multipart/form-data`

---

## 6. 数据迁移（可选，待确认）

- [x] 新增专用迁移命令 `chaos-go/cmd/migrate-items`（默认预演，加 `-apply` 幂等写入），把旧 `items` 迁入 `finance_assets`：
  - 映射：`category/location` 取 `dict_data` 的 label（`item_category` / `item_location`）；购入价保留两位并默认作为当前估值；`status` → `Condition`（`in_use`→`in_use`，`idle/lent/repairing`→`idle`，`broken`→`scrapped`，`disposed`→`scrapped + archived`）；`serial_no` → `serial_no`；
  - 旧模型的品牌 / 型号 / 规格 / 颜色 / 数量单位 / 购入渠道 / 保修到期 / 保质期 / 标签 / 原状态 / 备注收进 `note`（前缀 `[legacy-item:<原ID>]` 作为幂等标记）；封面图未迁移（只记录标记）；
  - 软删旧物品不迁移；`item_records` / `item_assemblies` 不迁入（旧表留档）。
- [ ] 如迁移 home-finance 现有 PostgreSQL 数据：写一次性脚本按表映射到 `finance_*`
  - 枚举中文 → 代码；`is_deleted = 0`；保留 `created_at`、id（注意不与目标库冲突）
  - 表顺序：categories → accounts → transactions → installments → deposits → debts → incomes → assets
- [ ] 如不迁移，新库启动自动创建空表 + 默认分类

---

## 7. 验证

- [ ] `go build ./...` 无错
- [ ] `go test ./...` 通过（新增 finance 解析/计算测试）
- [ ] `cd chaos-ui && pnpm build` 通过
- [ ] 接口冒烟：分类种子、账户 CRUD、导入样例（微信 xlsx / 支付宝 GBK CSV / 京东 CSV / QQ钱包 CSV）、去重、核对、看板、汇总
- [ ] 前端冒烟：菜单出现「财务」分组下「家庭财务」一项，页内 9 个视图可切换

---

## 8. 执行顺序

1. 确认 §9 待确认项
2. 后端骨架：model / plugin / 迁移 SQL / 种子；`app.go` 注册插件；`go build`
3. 基础 CRUD：分类、账户、分期、收入、存款、债务、资产（含派生字段与汇总）
4. 交易明细（筛选/CRUD/summary）
5. 账单导入（解析纯函数 + 单测 → 支付方式/建卡 → 分类匹配 → 划转 → 导入落库）
6. 余额核对 + 看板聚合
7. 前端插件（api.ts → 视图 → 菜单/路由）
8. 弃用 items（前端 → 后端 → 文档）
9. 验证与文档同步（MODULE_INDEX / README / 迁移快照说明）

---

## 9. 待确认

1. 表前缀是否就定 `finance_`？插件 ID / 路由（`finance` / `/finance`）是否沿用？
2. 菜单形态：确认「独立分组『财务』+ 单入口页内 9 Tab」；还是拆成多个子路由（如 `/finance/accounts`）？
3. 旧 items 5 张表：保留不删（默认）还是 DROP？
4. 是否需要把 home-finance 线上数据库的历史数据迁入新库？
5. 账户类型 / 资产状况 / 资产类目 等枚举：先用代码常量（默认），还是接入数据字典（`dict`）？
6. 原项目中存在但前端未用的字段（收入/存款/资产的 `account_id`、债务的 `settled`）：迁移后补齐 UI 还是保留不暴露？

> AI生成
