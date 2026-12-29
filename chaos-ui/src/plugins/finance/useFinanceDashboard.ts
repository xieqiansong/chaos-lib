// 家庭财务 · 看板页的状态与动作：
// 基准月切换取数（finance-dashboard/overview 一个接口拿全量）、上月结余 / 储蓄率派生、
// 下月账单排序合计、分期「还一期」。视图细节全部在 FinanceDashboard.vue。
import {computed, ref} from 'vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {resolveErrorMessage} from '@/api/error'
import {getDashboardOverview, payInstallment, type DashboardBill, type DashboardData} from './api'
import type {EntityID} from '@/api/types'
import {moneyRound} from './format'

function monthYearMonth(value: string): {year: number; month: number} | null {
    const m = /^(\d{4})-(\d{2})$/.exec(value)
    if (!m) return null
    const month = Number(m[2])
    if (month < 1 || month > 12) return null
    return {year: Number(m[1]), month}
}

export function useFinanceDashboard() {
    const data = ref<DashboardData | null>(null)
    const loading = ref(false)
    const error = ref<Error | null>(null)

    // 基准月（锚点）：看板语义 = 基准月的上月收支 + 当前家底 + 基准月的下月账单；默认今天所在月
    const now = new Date()
    const anchor = ref<{year: number; month: number}>({year: now.getFullYear(), month: now.getMonth() + 1})

    async function load(): Promise<void> {
        loading.value = true
        error.value = null
        try {
            data.value = await getDashboardOverview(anchor.value.year, anchor.value.month)
        } catch (e: unknown) {
            error.value = e instanceof Error ? e : new Error(resolveErrorMessage(e, '加载失败'))
        } finally {
            loading.value = false
        }
    }

    /** 月份选择器双向值（YYYY-MM 字符串） */
    const monthValue = computed<string>({
        get: () => `${String(anchor.value.year).padStart(4, '0')}-${String(anchor.value.month).padStart(2, '0')}`,
        set: (value: string) => {
            const parsed = monthYearMonth(value)
            if (!parsed) return
            anchor.value = parsed
            void load()
        },
    })

    function shiftMonth(delta: number): void {
        const d = new Date(anchor.value.year, anchor.value.month - 1 + delta, 1)
        anchor.value = {year: d.getFullYear(), month: d.getMonth() + 1}
        void load()
    }

    // ── 派生指标（后端未直接返回的，前端一行计算）────────
    /** 上月结余 = 上月收入 − 上月支出 */
    const lastMonthBalance = computed<number>(() => {
        const s = data.value?.Summary
        if (!s) return 0
        return moneyRound(s.LastMonthIncome - s.LastMonthExpense)
    })

    /** 储蓄率（%）= 结余 / 收入；收入 ≤ 0 时无意义返回 null */
    const savingRate = computed<number | null>(() => {
        const income = data.value?.Summary.LastMonthIncome ?? 0
        if (income <= 0) return null
        return moneyRound((lastMonthBalance.value / income) * 100)
    })

    /** 下月账单（按到期日升序）与合计 */
    const bills = computed<DashboardBill[]>(() => {
        const rows = data.value?.NextMonthBills ?? []
        return [...rows].sort((a, b) => a.DueDate.localeCompare(b.DueDate) || b.Amount - a.Amount)
    })

    const billsTotal = computed<number>(() =>
        moneyRound(bills.value.reduce((sum, b) => sum + (Number(b.Amount) || 0), 0)),
    )

    // ── 分期：还一期 ────────────────────────────────────
    const {running: paying, run: runPayInstallment} = useCrudAction()

    async function payOne(id: EntityID, title: string): Promise<void> {
        await runPayInstallment(() => payInstallment(id), {
            confirm: `确认把「${title}」标记为已还一期？`,
            confirmTitle: '还一期',
            success: '已还一期',
            error: '操作失败',
            onDone: () => {
                void load()
            },
        })
    }

    const errorMessage = computed(() =>
        error.value ? resolveErrorMessage(error.value, '加载失败') : '',
    )

    return {
        data,
        loading,
        error,
        errorMessage,
        load,
        monthValue,
        anchor,
        shiftMonth,
        lastMonthBalance,
        savingRate,
        bills,
        billsTotal,
        paying,
        payOne,
    }
}
