// 家庭财务 · 明细页的状态与动作：筛选 / 表格取数 / 新增编辑 / 删除 / 详情 / 账单导入。
// 模板只绑定这里返回的响应式状态与动作，页面本身保持轻量。
import {computed, reactive, ref} from 'vue'
import type {UploadUserFile} from 'element-plus'
import {useCrudAction} from '@/composables/useCrudAction'
import {resolveErrorMessage} from '@/api/error'
import {showError, showWarning} from '@/utils/message'
import type {DataTableApiParams} from '@/components/dataTable/types'
import {
    createTransaction,
    importBills,
    listAccounts,
    listCategories,
    listTransactions,
    removeTransaction,
    updateTransaction,
    type FinanceAccount,
    type FinanceCategory,
    type FinanceTransaction,
    type ImportBatchResult,
    type TransactionDirection,
    type TransactionFilters,
    type TransactionInput,
} from './api'
import {todayPickerValue, toDatePickerValue} from './format'

export const SOURCE_OPTIONS = ['微信', '支付宝', '京东', 'QQ钱包', '工商银行', '建设银行', '贵州农商', '招商银行', '成都农商银行', '手动'] as const
export const IMPORT_SOURCE_OPTIONS = ['微信', '支付宝', '京东', 'QQ钱包', '工商银行', '建设银行', '贵州农商', '招商银行', '成都农商银行'] as const

/** 银行流水来源（用于导入弹窗判断是否显示必选账户下拉） */
export const BANK_SOURCES = ['工商银行', '建设银行', '贵州农商', '招商银行', '成都农商银行'] as const

export const EFFECTIVE_OPTIONS: {label: string; value: 'true' | 'false'}[] = [
    {label: '仅生效', value: 'true'},
    {label: '仅不生效', value: 'false'},
]

export const DIRECTION_OPTIONS: {label: string; value: TransactionDirection}[] = [
    {label: '支出', value: 'expense'},
    {label: '收入', value: 'income'},
    {label: '中性（不计收支）', value: 'neutral'},
]

export interface FinanceTableRef {
    refresh: () => void
    handleSearch: () => void
}

export interface FilterState {
    keyword: string
    dateRange: [string, string] | null
    source: string
    categoryId: number | undefined
    accountId: number | undefined
    isEffective: '' | 'true' | 'false'
}

type CategoryValue = {label: string; value: number}
interface CategoryGroup {
    label: string
    options: CategoryValue[]
}

export interface TransactionFormState {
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

function emptyFilters(): FilterState {
    return {keyword: '', dateRange: null, source: '', categoryId: undefined, accountId: undefined, isEffective: ''}
}

function emptyForm(): TransactionFormState {
    return {
        TxDate: todayPickerValue(),
        Direction: 'expense',
        Amount: 0,
        CategoryID: null,
        AccountID: null,
        Counterpart: '',
        Description: '',
        Source: '手动',
        IsEffective: true,
        Note: '',
    }
}

export function useFinanceTransactions() {
    const tableRef = ref<FinanceTableRef | null>(null)
    const filters = reactive<FilterState>(emptyFilters())

    const categories = ref<FinanceCategory[]>([])
    const accounts = ref<FinanceAccount[]>([])

    const categoryGroups = computed<CategoryGroup[]>(() => {
        const expense: CategoryValue[] = []
        const income: CategoryValue[] = []
        for (const c of categories.value) {
            const opt = {label: c.Name, value: c.ID}
            if (c.Kind === 'income') income.push(opt)
            else expense.push(opt)
        }
        const groups: CategoryGroup[] = []
        if (expense.length) groups.push({label: '支出', options: expense})
        if (income.length) groups.push({label: '收入', options: income})
        return groups
    })

    const accountOptions = computed<CategoryValue[]>(() =>
        accounts.value.map((a) => ({
            label: a.Last4 ? `${a.Name}（${a.Last4}）` : a.Name,
            value: a.ID,
        })),
    )

    /** 导入弹窗必选账户下拉：只列出 Kind=real 的真实账户；
     * 银行流水是「某张真实卡的流水」，不该绑定到 imported（导入识别的原账号）上。 */
    const importAccountOptions = computed<CategoryValue[]>(() =>
        accounts.value
            .filter((a) => a.Kind === 'real')
            .map((a) => ({
                label: a.Last4 ? `${a.Name}（${a.Last4}）` : a.Name,
                value: a.ID,
            })),
    )

    async function loadOptions(): Promise<void> {
        try {
            const [cats, accs] = await Promise.all([listCategories(), listAccounts()])
            categories.value = cats
            accounts.value = accs
        } catch (e: unknown) {
            showError(resolveErrorMessage(e, '加载分类 / 账户失败'))
        }
    }

    function currentFilters(): TransactionFilters {
        const f: TransactionFilters = {}
        const kw = filters.keyword.trim()
        if (kw) f.keyword = kw
        if (filters.dateRange && filters.dateRange.length === 2) {
            f.start = filters.dateRange[0]
            f.end = filters.dateRange[1]
        }
        if (filters.source) f.source = filters.source
        const cid = Number(filters.categoryId)
        if (Number.isFinite(cid) && cid > 0) f.categoryId = cid
        const aid = Number(filters.accountId)
        if (Number.isFinite(aid) && aid > 0) f.accountId = aid
        if (filters.isEffective) f.isEffective = filters.isEffective === 'true'
        return f
    }

    /** DataTable 的 fetch 回调（每次取数实时读取当前筛选条件） */
    function fetchPage(params: DataTableApiParams) {
        return listTransactions(params, currentFilters())
    }

    function triggerSearch(): void {
        tableRef.value?.handleSearch()
    }

    /** DataTable 点击「重置」时先清空自定义筛选条件，再交给其内置重置流程重新取数 */
    function resetFilters(): void {
        Object.assign(filters, emptyFilters())
    }

    // ── 新增 / 编辑 ─────────────────────────────────────
    const editVisible = ref(false)
    const editMode = ref<'create' | 'edit'>('create')
    const editingId = ref<number | null>(null)
    const editForm = reactive<TransactionFormState>(emptyForm())
    const {running: saving, run: runEdit} = useCrudAction()

    function openCreate(): void {
        editMode.value = 'create'
        editingId.value = null
        Object.assign(editForm, emptyForm())
        editVisible.value = true
    }

    function openEdit(row: FinanceTransaction): void {
        editMode.value = 'edit'
        editingId.value = row.ID
        const direction: TransactionDirection = row.Direction
            || (row.Amount < 0 ? 'expense' : row.Amount > 0 ? 'income' : 'neutral')
        Object.assign(editForm, {
            TxDate: toDatePickerValue(row.TxDate),
            Direction: direction,
            Amount: row.Amount,
            CategoryID: row.CategoryID ?? null,
            AccountID: row.AccountID ?? null,
            Counterpart: row.Counterpart ?? '',
            Description: row.Description ?? '',
            Source: row.Source || '手动',
            IsEffective: row.IsEffective,
            Note: row.Note ?? '',
        })
        editVisible.value = true
    }

    async function submitEdit(): Promise<void> {
        if (!editForm.TxDate) {
            showWarning('请选择交易日期')
            return
        }
        const abs = Math.abs(Number(editForm.Amount) || 0)
        const payload: TransactionInput = {
            TxDate: editForm.TxDate,
            Direction: editForm.Direction,
            Amount: editForm.Direction === 'expense' ? -abs : abs,
            CategoryID: editForm.CategoryID ?? null,
            AccountID: editForm.AccountID ?? null,
            Counterpart: editForm.Counterpart.trim(),
            Description: editForm.Description.trim(),
            Source: editForm.Source || '手动',
            IsEffective: editForm.IsEffective,
            Note: editForm.Note,
        }
        const creating = editMode.value === 'create'
        await runEdit(async () => {
            if (creating) {
                await createTransaction(payload)
            } else if (editingId.value != null) {
                await updateTransaction(editingId.value, payload)
            }
        }, {
            success: creating ? '已新增明细' : '已保存修改',
            error: '保存失败',
            onDone: () => {
                editVisible.value = false
                tableRef.value?.refresh()
            },
        })
    }

    // ── 详情 ────────────────────────────────────────────
    const detailVisible = ref(false)
    const current = ref<FinanceTransaction | null>(null)

    function openDetail(row: FinanceTransaction): void {
        current.value = row
        detailVisible.value = true
    }

    function editCurrent(): void {
        if (!current.value) return
        const row = current.value
        detailVisible.value = false
        openEdit(row)
    }

    // ── 删除 ────────────────────────────────────────────
    const {run: runRemove} = useCrudAction()

    async function removeRow(row: FinanceTransaction): Promise<void> {
        const name = row.Counterpart || row.Description || '该明细'
        await runRemove(() => removeTransaction(row.ID), {
            confirm: `确认删除「${name}」？`,
            confirmTitle: '删除明细',
            confirmButtonText: '确认删除',
            type: 'warning',
            confirmButtonClass: 'el-button--danger',
            success: '已删除',
            error: '删除失败',
            onDone: () => {
                if (current.value?.ID === row.ID) detailVisible.value = false
                tableRef.value?.refresh()
            },
        })
    }

    // ── 账单导入 ────────────────────────────────────────
    const importVisible = ref(false)
    const importSource = ref('微信')
    const importBankAccountId = ref<number | undefined>(undefined)
    const uploadFiles = ref<UploadUserFile[]>([])
    const importResult = ref<ImportBatchResult | null>(null)
    const {running: importing, run: runImport} = useCrudAction()

    /** 当前导入来源是否为银行流水（控制「必选账户」下拉显隐） */
    const importIsBank = computed(() => (BANK_SOURCES as readonly string[]).includes(importSource.value))

    function openImport(): void {
        importSource.value = '微信'
        importBankAccountId.value = undefined
        uploadFiles.value = []
        importResult.value = null
        importVisible.value = true
    }

    async function submitImport(): Promise<void> {
        const files: File[] = []
        for (const item of uploadFiles.value) {
            if (item.raw) files.push(item.raw)
        }
        if (!files.length) {
            showWarning('请选择账单文件')
            return
        }
        if (importIsBank.value && (!importBankAccountId.value || importBankAccountId.value <= 0)) {
            showWarning('银行流水必须选择绑定账户')
            return
        }
        await runImport(async () => {
            importResult.value = await importBills(files, importSource.value, importBankAccountId.value)
            uploadFiles.value = []
        }, {
            success: '导入完成',
            error: '导入失败',
            onDone: () => {
                if ((importResult.value?.Imported ?? 0) > 0) {
                    tableRef.value?.refresh()
                    void loadOptions()
                }
            },
        })
    }

    return {
        tableRef,
        filters,
        categoryGroups,
        accountOptions,
        loadOptions,
        fetchPage,
        triggerSearch,
        resetFilters,
        importAccountOptions,
        editVisible,
        editMode,
        editForm,
        saving,
        openCreate,
        openEdit,
        submitEdit,
        detailVisible,
        current,
        openDetail,
        editCurrent,
        removeRow,
        importVisible,
        importSource,
        importBankAccountId,
        importIsBank,
        uploadFiles,
        importResult,
        importing,
        openImport,
        submitImport,
    }
}