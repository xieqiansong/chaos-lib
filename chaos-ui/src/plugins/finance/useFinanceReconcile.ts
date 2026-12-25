// 家庭财务 · 余额核对页的状态与动作：核对列表加载、当前余额 / 零钱通收益就地编辑、
// 期初余额实时倒推、逐行保存与顶部汇总。
import {computed, ref} from 'vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {resolveErrorMessage} from '@/api/error'
import {listReconcile, saveAccountBalance, type ReconcileRow} from './api'
import {moneyRound} from './format'

/** 页面行模型：在服务端 ReconcileRow 上补充「不含收益的收入基数」与未保存标记 */
export interface ReconcileRowModel extends ReconcileRow {
    /** 期间收入中不含零钱通收益的部分（服务端值固定，供编辑收益时重算） */
    BaseIncome: number
    /** 是否有未保存的修改 */
    Dirty: boolean
}

export interface ReconcileSummary {
    totalDebit: number
    totalCredit: number
    netWorth: number
}

function toRowModel(row: ReconcileRow): ReconcileRowModel {
    return {
        ...row,
        BaseIncome: moneyRound(row.TotalIncome - row.LqtYield),
        Dirty: false,
    }
}

export function useFinanceReconcile() {
    const rows = ref<ReconcileRowModel[]>([])
    const loading = ref(false)
    const error = ref<Error | null>(null)
    const {running: saving, run} = useCrudAction()

    async function load(): Promise<void> {
        loading.value = true
        error.value = null
        try {
            const list = await listReconcile()
            rows.value = list.map(toRowModel)
        } catch (e: unknown) {
            error.value = e instanceof Error ? e : new Error(resolveErrorMessage(e, '加载失败'))
        } finally {
            loading.value = false
        }
    }

    /** 编辑当前余额：期初余额 = 当前余额 - 净变动（实时倒推） */
    function onBalanceChange(row: ReconcileRowModel): void {
        row.CurrentBalance = moneyRound(row.CurrentBalance)
        row.EstimatedInitial = moneyRound(row.CurrentBalance - row.NetChange)
        row.Dirty = true
    }

    /** 当前余额失焦：归一两位小数（输入框不设 `precision`，避免逐键重格式化打断输入） */
    function onBalanceBlur(row: ReconcileRowModel): void {
        onBalanceChange(row)
    }

    /** 编辑零钱通累计收益：收益计入期间收入与净变动，再倒推期初 */
    function onYieldChange(row: ReconcileRowModel): void {
        row.LqtYield = moneyRound(row.LqtYield)
        row.TotalIncome = moneyRound(row.BaseIncome + row.LqtYield)
        row.NetChange = moneyRound(row.BaseNetChange + row.LqtYield)
        row.EstimatedInitial = moneyRound(row.CurrentBalance - row.NetChange)
        row.Dirty = true
    }

    /** 收益失焦：归一两位小数 */
    function onYieldBlur(row: ReconcileRowModel): void {
        onYieldChange(row)
    }

    /** 逐行保存当前余额（零钱通收益仅在该账户为零钱通时会被后端采纳） */
    async function saveRow(row: ReconcileRowModel): Promise<void> {
        await run(() => saveAccountBalance(row.ID, row.CurrentBalance, row.LqtYield), {
            success: `已保存「${row.Name}」`,
            error: '保存失败',
            onDone: () => {
                void load()
            },
        })
    }

    const summary = computed<ReconcileSummary>(() => {
        let totalDebit = 0
        let totalCredit = 0
        for (const row of rows.value) {
            if (row.Type === 'debit') totalDebit += row.CurrentBalance
            else if (row.Type === 'credit') totalCredit += row.CurrentBalance
        }
        totalDebit = moneyRound(totalDebit)
        totalCredit = moneyRound(Math.abs(totalCredit))
        return {totalDebit, totalCredit, netWorth: moneyRound(totalDebit - totalCredit)}
    })

    const dirtyCount = computed(() => rows.value.filter((r) => r.Dirty).length)

    const errorMessage = computed(() =>
        error.value ? resolveErrorMessage(error.value, '加载失败') : '',
    )

    return {
        rows,
        loading,
        error,
        errorMessage,
        load,
        onBalanceChange,
        onBalanceBlur,
        onYieldChange,
        onYieldBlur,
        saveRow,
        saving,
        summary,
        dirtyCount,
    }
}