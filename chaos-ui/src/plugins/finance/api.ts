// 家庭财务（finance）的接口门户：本文件集中承载明细、分类、账户与账单导入的接口契约。
// 写入类动作统一走 action()（POST + Action），后端落在 /api/v1/finance-*。
import request, {action} from '@/utils/request'
import type {ActionMeta, ApiResponse, EntityID} from '@/api/types'
import type {DataTableApiParams} from '@/components/dataTable/types'

export type TransactionDirection = 'expense' | 'income' | 'neutral'

/** 交易明细（后端 finance-transactions/list 返回行，已附带分类 / 账户名称） */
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
    CreatedAt: string
    UpdatedAt: string
}

export interface FinanceCategory {
    ID: EntityID
    Name: string
    Kind: 'expense' | 'income'
}

export interface FinanceAccount {
    ID: EntityID
    Name: string
    Bank: string
    Type: string
    Last4: string
}

/** 账户余额核对行（finance-accounts/reconcile 返回） */
export interface ReconcileRow {
    ID: EntityID
    Name: string
    Bank: string
    Type: string
    Last4: string
    TxCount: number
    IneffectiveCount: number
    TotalExpense: number
    TotalIncome: number
    TransferIn: number
    TransferOut: number
    BaseNetChange: number
    LqtYield: number
    NetChange: number
    FirstTxDate: string
    LastTxDate: string
    CurrentBalance: number
    StoredBalance: number
    EstimatedInitial: number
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

/** 账户余额核对列表（每账户的期间变动 + 倒推期初） */
export function listReconcile(): Promise<ReconcileRow[]> {
    return action<ReconcileRow[]>('finance-accounts', 'reconcile')
}

/** 保存账户当前真实余额（零钱通账户同时保存累计收益） */
export function saveAccountBalance(id: EntityID, balance: number, lqtYield: number): Promise<FinanceAccount> {
    return action<FinanceAccount>('finance-accounts', 'balance', {id, balance, lqtYield})
}

/** 批量导入账单（multipart：字段 files 可多个，source 为默认平台） */
export async function importBills(files: File[], source: string): Promise<ImportBatchResult> {
    const fd = new FormData()
    for (const file of files) fd.append('files', file)
    fd.append('source', source)
    const resp = await request.post<ApiResponse<ImportBatchResult>>('/v1/finance-import/importBills', fd, {
        headers: {'Content-Type': 'multipart/form-data'},
        timeout: 180000,
    })
    return resp.data.data
}