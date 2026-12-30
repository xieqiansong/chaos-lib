// 家庭财务（finance）的接口门户：本文件集中承载明细、分类、账户、账单导入与看板的接口契约。
// 写入类动作统一走 action()（POST + Action），后端落在 /api/v1/finance-*。
import request, {action} from '@/utils/request'
import type {ActionMeta, ApiResponse, EntityID} from '@/api/types'
import type {DataTableApiParams} from '@/components/dataTable/types'

export type TransactionDirection = 'expense' | 'income' | 'neutral'

/** 交易明细（后端 finance-transactions/list 返回行，已附带分类 / 账户名称 / 划转关联标记） */
export interface FinanceTransaction {
    ID: EntityID
    TxDate: string
    TxDatetime: string | null
    Source: string
    RawCategory: string
    CategoryID: number | null
    CategoryName: string
    Counterpart: string
    Description: string
    Amount: number
    Direction: TransactionDirection | ''
    TransferToAccountID: number | null
    Note: string
    AccountID: number | null
    AccountName: string
    TradeNo: string
    MerchantNo: string
    Status: string
    IsEffective: boolean
    PaymentMethod: string
    DedupKey: string
    IsLinked: boolean
    CreatedAt: string
    UpdatedAt: string
}

export interface FinanceCategory {
    ID: EntityID
    Name: string
    Kind: 'expense' | 'income'
}

/** 账户（finance_accounts）：Kind=real 为真实账户（手动建，余额观察点挂这里），Kind=imported 为导入自动识别，通过 ParentID 挂载到 real */
export interface FinanceAccount {
    ID: EntityID
    Name: string
    Bank: string
    Kind: string
    Source: string
    ParentID: number | null
    Type: string
    Last4: string
    Balance: number
    LqtYield: number
    CreditLimit: number
    BillingDay: number
    DueDay: number
    Note: string
    Archived: boolean
    CreatedAt: string
    UpdatedAt: string
    IsDeleted: boolean
}

/** 信用卡分期（finance-installments/list 返回行，含后端派生的剩余期数 / 剩余金额 / 下期到期日） */
export interface FinanceInstallment {
    ID: EntityID
    AccountID: number
    Title: string
    TotalAmount: number
    TotalPeriods: number
    PaidPeriods: number
    FeeRate: number
    PeriodAmount: number
    StartDate: string
    Status: string
    Note: string
    RemainingPeriods: number
    RemainingAmount: number
    NextDueDate: string
    CreatedAt: string
    UpdatedAt: string
    IsDeleted: boolean
}

/** 账户余额核对行（finance-accounts/reconcile 返回，观察点模型）：
 *  最新观察点 + 点后净流 → 推算余额；LastDiff 为最近一个观察点与其前点（或零基线）的对账差异 */
export interface ReconcileRow {
    ID: EntityID
    Name: string
    Bank: string
    Type: string
    Last4: string
    ObserveCount: number
    HasObserve: boolean
    LatestObserveDate: string
    LatestObserveBalance: number
    DaysSinceObserve: number
    SinceTxCount: number
    SinceIneffective: number
    SinceExpense: number
    SinceIncome: number
    SinceTransferIn: number
    SinceTransferOut: number
    SinceNetChange: number
    SinceFirstTxDate: string
    SinceLastTxDate: string
    ComputedBalance: number
    LastDiff: number | null
}

/** 余额观察点（finance_balance_observes）：某日日末的账户真实余额快照 */
export interface FinanceBalanceObserve {
    ID: EntityID
    AccountID: number
    ObservedAt: string
    Balance: number
    LqtYield: number | null
    Source: string
    Note: string
}

/** 观察点序列分析行（finance-observes/analysis）：含与前点之间的区间净流 / 期望 / 差异；
 *  ID 为 0 时表示隐式零基线（从 0 开始记账，不可删改） */
export interface ObservePoint {
    ID: EntityID
    ObservedAt: string
    Balance: number
    LqtYield: number | null
    /** 区间收益增量（后点快照 − 前点，非收益型账户恒 0）；期望余额已含该项 */
    YieldDelta: number
    Source: string
    Note: string
    TxCount: number
    NetFlow: number | null
    Expected: number | null
    Diff: number | null
}

export interface ObserveAnalysis {
    AccountID: number
    AccountName: string
    Points: ObservePoint[]
    SinceNetChange: number
    SinceTxCount: number
    ComputedBalance: number
}

/** 明细列表筛选条件（仅传已选中的项） */
export interface TransactionFilters {
    keyword?: string
    start?: string
    end?: string
    source?: string
    categoryId?: number
    accountId?: number
    isEffective?: boolean
}

export interface TransactionPage {
    rows: FinanceTransaction[]
    total: number
}

/** 新增 / 编辑明细的提交负载（方向与金额符号由页面按方向归一） */
export interface TransactionInput {
    TxDate: string
    Direction: TransactionDirection
    Amount: number
    CategoryID: number | null
    AccountID: number | null
    Counterpart: string
    Description: string
    Source: string
    IsEffective: boolean
    Note: string
}

export interface ImportFileResult {
    Filename: string
    Ok: boolean
    Source?: string
    Total: number
    Imported: number
    Ineffective: number
    Skipped: number
    NeutralSkipped: number
    Errors: number
    Error?: string
}

export interface ImportBatchResult {
    Total: number
    Imported: number
    Ineffective: number
    Skipped: number
    NeutralSkipped: number
    Errors: number
    Failed: number
    Files: ImportFileResult[]
}

export interface AccountPage {
    rows: FinanceAccount[]
    total: number
}

/** 新增 / 编辑账户的提交负载；Balance/LqtYield 是后端管理的推算缓存，不接受写入；Kind 默认 real */
export interface AccountInput {
    Name: string
    Bank: string
    Kind?: string
    Source?: string
    ParentID?: number | null
    Type: string
    Last4: string
    CreditLimit: number
    BillingDay: number
    DueDay: number
    Note: string
    Archived: boolean
}

/** 新增分期的提交负载：Status 留空由后端默认 active；PeriodAmount 为 0 时后端按 总额÷期数 计算 */
export interface InstallmentInput {
    AccountID: number
    Title: string
    TotalAmount: number
    TotalPeriods: number
    PaidPeriods: number
    FeeRate: number
    PeriodAmount: number
    StartDate: string
    Status: string
    Note: string
}

interface RawPage<T> {
    list?: T[]
    pagination?: {total?: number}
}

/** 分页拉取交易明细（筛选条件通过 meta 传给后端 txListHandler） */
export async function listTransactions(
    params: DataTableApiParams,
    filters: TransactionFilters = {},
): Promise<TransactionPage> {
    const meta: ActionMeta = {page: params.page, pageSize: params.pageSize}
    const keyword = filters.keyword?.trim()
    if (keyword) meta.keyword = keyword
    if (filters.start) meta.start = filters.start
    if (filters.end) meta.end = filters.end
    if (filters.source) meta.source = filters.source
    if (filters.categoryId) meta.categoryId = filters.categoryId
    if (filters.accountId) meta.accountId = filters.accountId
    if (filters.isEffective !== undefined) meta.isEffective = filters.isEffective

    const res = await action<RawPage<FinanceTransaction>>('finance-transactions', 'list', {}, meta)
    const rows = (res?.list ?? []).map((it) => ({
        ...it,
        CategoryName: it.CategoryName ?? '',
        AccountName: it.AccountName ?? '',
    }))
    return {rows, total: res?.pagination?.total ?? rows.length}
}

export function createTransaction(data: TransactionInput): Promise<FinanceTransaction> {
    return action<FinanceTransaction>('finance-transactions', 'create', data)
}

export function updateTransaction(id: EntityID, data: Partial<TransactionInput>): Promise<FinanceTransaction> {
    return action<FinanceTransaction>('finance-transactions', 'update', {id, ...data})
}

export function removeTransaction(id: EntityID): Promise<void> {
    return action<void>('finance-transactions', 'delete', {id})
}

/** 下拉选项：全部分类（支出 / 收入） */
export async function listCategories(): Promise<FinanceCategory[]> {
    const res = await action<RawPage<FinanceCategory>>('finance-categories', 'list', {}, {page: 1, pageSize: 1000})
    return res?.list ?? []
}

/** 下拉选项：全部账户（后端已按常用钱包置顶排序） */
export async function listAccounts(): Promise<FinanceAccount[]> {
    const res = await action<RawPage<FinanceAccount>>('finance-accounts', 'list', {}, {page: 1, pageSize: 200})
    return res?.list ?? []
}

/** 账户余额核对列表（最新观察点 + 点后净流 + 推算余额 + 最近区间差异） */
export function listReconcile(): Promise<ReconcileRow[]> {
    return action<ReconcileRow[]>('finance-accounts', 'reconcile')
}

// ── 余额观察点（真实余额快照，对账锚点）──────────────────

/** 记录观察点：某日日末的真实余额；后端创建后自动重算账户推算余额 */
export function createObserve(data: {
    accountId: number
    observedAt: string
    balance: number
    lqtYield?: number | null
    note?: string
}): Promise<FinanceBalanceObserve> {
    return action<FinanceBalanceObserve>('finance-observes', 'create', data)
}

/** 删除观察点（后端软删并重算余额缓存） */
export function removeObserve(id: EntityID): Promise<void> {
    return action<void>('finance-observes', 'delete', {id})
}

/** 观察点序列分析：相邻区间净流 / 期望 / 差异 + 点后尾段 */
export function observeAnalysis(accountId: number): Promise<ObserveAnalysis> {
    return action<ObserveAnalysis>('finance-observes', 'analysis', {accountId})
}

/** 批量导入账单（multipart：字段 files 可多个，source 为默认平台；accountId 为银行流水必选绑定的账户 ID） */
export async function importBills(files: File[], source: string, accountId?: number | null): Promise<ImportBatchResult> {
    const fd = new FormData()
    for (const file of files) fd.append('files', file)
    fd.append('source', source)
    if (accountId != null && accountId > 0) fd.append('accountId', String(accountId))
    const resp = await request.post<ApiResponse<ImportBatchResult>>('/v1/finance-import/importBills', fd, {
        headers: {'Content-Type': 'multipart/form-data'},
        timeout: 180000,
    })
    return resp.data.data
}

// ── 账户管理（含信用卡分期）─────────────────────────

/** 账户管理页的 RestApi（DataTable 内置 CRUD 驱动）：搜索框值经 search.Name 传入，转 meta.keyword；
 *  归档开关列未传 switch-handler 时由 DataTable 直接调 update({Archived: next})。 */
export const accountsApi = {
    fetch: async (params: DataTableApiParams): Promise<AccountPage> => {
        const meta: ActionMeta = {page: params.page, pageSize: params.pageSize}
        const keyword = String(params.search?.Name ?? '').trim()
        if (keyword) meta.keyword = keyword
        const res = await action<RawPage<FinanceAccount>>('finance-accounts', 'list', {}, meta)
        const rows = res?.list ?? []
        return {rows, total: res?.pagination?.total ?? rows.length}
    },
    create: (data: AccountInput): Promise<FinanceAccount> => action<FinanceAccount>('finance-accounts', 'create', data),
    update: (id: EntityID, data: Partial<AccountInput>): Promise<FinanceAccount> =>
        action<FinanceAccount>('finance-accounts', 'update', {id, ...data}),
    remove: (id: EntityID): Promise<void> => action<void>('finance-accounts', 'delete', {id}),
}

/** 某账户的分期列表（后端按 start_date 倒序，含派生字段） */
export async function listInstallments(accountId: number): Promise<FinanceInstallment[]> {
    const res = await action<RawPage<FinanceInstallment>>('finance-installments', 'list', {}, {
        page: 1,
        pageSize: 200,
        filter: {account_id: accountId},
    })
    return res?.list ?? []
}

export function createInstallment(data: InstallmentInput): Promise<FinanceInstallment> {
    return action<FinanceInstallment>('finance-installments', 'create', data)
}

/** 删除分期（软删，删除账户时后端也会级联软删其分期） */
export function removeInstallment(id: EntityID): Promise<void> {
    return action<void>('finance-installments', 'delete', {id})
}

/** 标记还一期；还满后后端自动把状态置为已结清 */
export function payInstallment(id: EntityID): Promise<FinanceInstallment> {
    return action<FinanceInstallment>('finance-installments', 'pay', {id})
}

/** 挂载：把 imported 账户挂到某个 real 账户 */
export function mountAccount(id: EntityID, parentId: number): Promise<FinanceAccount> {
    return action<FinanceAccount>('finance-accounts', 'update', {id, ParentID: parentId})
}

/** 解绑：把 imported 账户的真实账户挂载清掉（parent_id 置 NULL，回到待整理） */
export function unbindAccount(id: EntityID): Promise<FinanceAccount> {
    return action<FinanceAccount>('finance-accounts', 'unbind', {id})
}

// ── 交易关联（跨账单源的内部划转配对，finance-links）──────────
// 同一笔「自己名下账户间的转账」在银行流水（expense/income 腿）与钱包账单
// （neutral 腿）各出现一行；关联后看板毛支出两侧同时排除，对账语义不变。

export interface FinanceTransactionLink {
    ID: EntityID
    TxIDLow: number
    TxIDHigh: number
    Kind: string
    Status: 'auto' | 'manual'
    MatchedBy: string
    Note: string
    CreatedAt: string
    UpdatedAt: string
}

/** 某交易的关联详情：Link + 对手交易（未关联时后端返回 null） */
export interface TransactionLinkDetail {
    Link: FinanceTransactionLink
    Counterpart: FinanceTransaction
}

/** 自动识别结果 */
export interface LinkAutoPairResult {
    Paired: number
}

/** 查某交易的关联详情；未关联返回 null */
export function getTransactionLink(txId: EntityID): Promise<TransactionLinkDetail | null> {
    return action<TransactionLinkDetail | null>('finance-links', 'detail', {txId})
}

/** 手动配对的候选对手：同额、±5 天、未关联，按日期升序 */
export function listTransactionLinkCandidates(txId: EntityID): Promise<FinanceTransaction[]> {
    return action<FinanceTransaction[]>('finance-links', 'candidates', {txId})
}

/** 手动把两笔交易标记为内部划转 */
export function pairTransactions(txA: EntityID, txB: EntityID, note = ''): Promise<TransactionLinkDetail> {
    return action<TransactionLinkDetail>('finance-links', 'pair', {txA, txB, note})
}

/** 解除关联（按交易或关联 ID） */
export function unpairTransaction(txId: EntityID): Promise<void> {
    return action<void>('finance-links', 'unpair', {txId})
}

/** 全量自动识别（幂等，导入后后端也会自动跑）；返回本次新增配对数 */
export function autoPairLinks(): Promise<LinkAutoPairResult> {
    return action<LinkAutoPairResult>('finance-links', 'autoPair', {})
}

// ── 物品资产（finance-assets）──────────────────────────

export type AssetCondition = 'in_use' | 'idle' | 'stored' | 'sold' | 'scrapped' | 'lost'

/** 物品资产（finance-assets/list 返回行，含后端派生的折旧 / 持有天数 / 年数） */
export interface FinanceAsset {
    ID: EntityID
    Name: string
    Category: string
    PurchaseDate: string
    PurchasePrice: number
    UsedSince: string | null
    CurrentValue: number
    Condition: AssetCondition | string
    Location: string
    AccountID: number | null
    SerialNo: string
    Note: string
    Archived: boolean
    Depreciation: number
    DepreciationPct: number
    DaysHeld: number
    YearsHeld: number
    CreatedAt: string
    UpdatedAt: string
}

/** 物品资产汇总（finance-assets/summary，仅未归档） */
export interface AssetCategoryStat {
    Count: number
    Purchase: number
    Current: number
    Depreciation: number
}

export interface AssetConditionStat {
    Count: number
    Purchase: number
    Current: number
}

export interface AssetSummary {
    TotalCount: number
    TotalPurchase: number
    TotalCurrent: number
    TotalDepreciation: number
    ByCategory: Record<string, AssetCategoryStat>
    ByCondition: Record<string, AssetConditionStat>
}

export interface AssetPage {
    rows: FinanceAsset[]
    total: number
}

/** 新增 / 编辑物品资产的提交负载 */
export interface AssetInput {
    Name: string
    Category: string
    PurchaseDate: string
    PurchasePrice: number
    UsedSince: string | null
    CurrentValue: number
    Condition: string
    Location: string
    AccountID: number | string | null
    SerialNo: string
    Note: string
    Archived: boolean
}

function assetTodayFallback(): string {
    const d = new Date()
    const y = d.getFullYear()
    const m = String(d.getMonth() + 1).padStart(2, '0')
    const day = String(d.getDate()).padStart(2, '0')
    return `${y}-${m}-${day}T00:00:00Z`
}

/** 新增负载归一：可选数值 id 清空时传 null；日期留空时购入日期兜底今天、开始使用清空为 null */
function normalizeAssetCreatePayload(data: Partial<AssetInput> & Record<string, unknown>): Record<string, unknown> {
    const out: Record<string, unknown> = {...data}
    if (out.AccountID === '' || out.AccountID === undefined) out.AccountID = null
    if (!out.PurchaseDate) out.PurchaseDate = assetTodayFallback()
    if (out.UsedSince === '' || out.UsedSince === undefined) out.UsedSince = null
    return out
}

/** 更新负载归一：仅处理本次显式提交的字段（开关只传 Archived 时不能顺带改写日期 / 账户） */
function normalizeAssetUpdatePayload(data: Partial<AssetInput> & Record<string, unknown>): Record<string, unknown> {
    const out: Record<string, unknown> = {...data}
    if ('AccountID' in out && (out.AccountID === '' || out.AccountID === undefined)) out.AccountID = null
    if ('PurchaseDate' in out && !out.PurchaseDate) out.PurchaseDate = assetTodayFallback()
    if ('UsedSince' in out && (out.UsedSince === '' || out.UsedSince === undefined)) out.UsedSince = null
    return out
}

/** 物品资产列表 / CRUD（DataTable 内置 CRUD 驱动）：
 *  - 管理页始终把已归档一并取回（filter.archived=true，表格用归档开关 + 标签区分）；汇总仅统计未归档；
 *  - 搜索：Name→meta.keyword，Category→filter.category，Condition→filter.condition；排序透传 meta.sort/order。 */
export const assetsApi = {
    fetch: async (params: DataTableApiParams): Promise<AssetPage> => {
        const meta: ActionMeta = {page: params.page, pageSize: params.pageSize}
        const keyword = String(params.search?.Name ?? '').trim()
        if (keyword) meta.keyword = keyword
        const filter: Record<string, unknown> = {archived: true}
        const category = String(params.search?.Category ?? '').trim()
        if (category) filter.category = category
        const condition = String(params.search?.Condition ?? '').trim()
        if (condition) filter.condition = condition
        meta.filter = filter
        if (params.sort?.field && params.sort.order) {
            meta.sort = params.sort.field
            meta.order = params.sort.order === 'descending' ? 'desc' : 'asc'
        }
        const res = await action<RawPage<FinanceAsset>>('finance-assets', 'list', {}, meta)
        const rows = res?.list ?? []
        return {rows, total: res?.pagination?.total ?? rows.length}
    },
    create: (data: Partial<AssetInput> & Record<string, unknown>): Promise<FinanceAsset> =>
        action<FinanceAsset>('finance-assets', 'create', normalizeAssetCreatePayload(data)),
    update: (id: EntityID, data: Partial<AssetInput> & Record<string, unknown>): Promise<FinanceAsset> =>
        action<FinanceAsset>('finance-assets', 'update', {id, ...normalizeAssetUpdatePayload(data)}),
    remove: (id: EntityID): Promise<void> => action<void>('finance-assets', 'delete', {id}),
}

/** 物品资产汇总（按类目 / 状况，仅未归档） */
export function getAssetSummary(): Promise<AssetSummary> {
    return action<AssetSummary>('finance-assets', 'summary', {})
}

// ── 看板（finance-dashboard/overview）─────────────────
// 语义：以「基准月」为锚点组装——基准月的上月收支 + 当前家底 + 基准月的下月账单；
// year/month 省略时后端默认今天所在月。账户侧仅统计 real 真实账户（imported 通道不进入）。

export interface DashboardPeriod {
    Year: number
    Month: number
}

export interface DashboardSummary {
    TotalAssets: number
    TotalLiabilities: number
    NetWorth: number
    LastMonthIncome: number
    LastMonthExpense: number
    TotalDepositPrincipal: number
    TotalDepositInterest: number
    TotalCreditDebt: number
    TotalDebtRemaining: number
}

/** 看板账户卡片（后端已过滤：仅 real + 未归档） */
export interface DashboardAccount {
    ID: EntityID
    Name: string
    Bank: string
    Type: string
    Last4: string
    Balance: number
    CreditLimit: number
    BillingDay: number
    DueDay: number
}

export interface DashboardDeposit {
    ID: EntityID
    Name: string
    Type: string
    Principal: number
    AnnualRate: number
    StartDate: string
    EndDate: string
    EstimatedInterest: number
    EstimatedTotal: number
    IsFloating: boolean
    CurrentValue: number
}

export interface DashboardDebt {
    ID: EntityID
    Creditor: string
    Description: string
    TotalAmount: number
    PaidAmount: number
    Remaining: number
    DueDate: string
}

export interface DashboardInstallment {
    ID: EntityID
    Title: string
    AccountID: number
    PaidPeriods: number
    TotalPeriods: number
    PeriodAmount: number
    RemainingPeriods: number
    RemainingAmount: number
    NextDueDate: string
}

/** 下月到期账单（信用卡还款 / 信用卡分期，后端合并返回） */
export interface DashboardBill {
    Type: string
    Account: string
    Bank: string
    Title: string
    Amount: number
    DueDate: string
}

export interface DashboardCategoryAmount {
    Category: string
    Amount: number
    Count: number
}

export interface DashboardDailyAmount {
    Date: string
    Amount: number
}

export interface DashboardIncomeSourceAmount {
    Source: string
    Amount: number
}

export interface DashboardAsset {
    ID: EntityID
    Name: string
    Category: string
    PurchaseDate: string
    PurchasePrice: number
    CurrentValue: number
    Depreciation: number
    DepreciationPct: number
    YearsHeld: number
    Condition: string
    Location: string
}

export interface DashboardAssetsSummary {
    TotalCount: number
    TotalPurchase: number
    TotalCurrent: number
    TotalDepreciation: number
}

export interface DashboardData {
    Period: DashboardPeriod
    Summary: DashboardSummary
    Cards: DashboardAccount[]
    Deposits: DashboardDeposit[]
    Debts: DashboardDebt[]
    ActiveInstallments: DashboardInstallment[]
    NextMonthBills: DashboardBill[]
    LastMonthExpenseByCategory: DashboardCategoryAmount[]
    LastMonthDailyExpense: DashboardDailyAmount[]
    LastMonthIncomeBySource: DashboardIncomeSourceAmount[]
    Assets: DashboardAsset[]
    AssetsSummary: DashboardAssetsSummary
}

/** 看板月度综合视图（year/month 为基准月，可省略走后端默认今天所在月；非法值不透传） */
export function getDashboardOverview(year?: number, month?: number): Promise<DashboardData> {
    const data: {year?: number; month?: number} = {}
    if (year && year > 0) data.year = year
    if (month && month >= 1 && month <= 12) data.month = month
    return action<DashboardData>('finance-dashboard', 'overview', data)
}