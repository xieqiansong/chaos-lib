// 家庭财务 · 余额核对页的状态与动作（观察点模型）：
// 核对列表加载、录入观察点（某日日末真实余额）、观察点历史与区间差异分析、顶部汇总。
// 推算余额 = 最新观察点余额 + 点后净流（后端计算，导入/交易变动后自动重算）。
import {computed, reactive, ref} from 'vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {resolveErrorMessage} from '@/api/error'
import {showError} from '@/utils/message'
import {createObserve, listReconcile, observeAnalysis, removeObserve, type ObserveAnalysis, type ReconcileRow} from './api'
import type {EntityID} from '@/api/types'
import {isYieldAccountName, moneyRound, todayPickerValue} from './format'

export interface ReconcileSummary {
    totalDebit: number
    totalCredit: number
    netWorth: number
    unobservedCount: number
}

/** 记观察点表单（金额允许 null 展示占位提示，提交时归一数值） */
export interface ObserveFormState {
    ObservedAt: string
    Balance: number | null
    LqtYield: number | null
    Note: string
}

function emptyObserveForm(): ObserveFormState {
    return {
        ObservedAt: todayPickerValue().slice(0, 10),
        Balance: null,
        LqtYield: null,
        Note: '',
    }
}

export function useFinanceReconcile() {
    // ── 核对列表 ───────────────────────────────────────
    const rows = ref<ReconcileRow[]>([])
    const loading = ref(false)
    const error = ref<Error | null>(null)

    async function load(): Promise<void> {
        loading.value = true
        error.value = null
        try {
            rows.value = await listReconcile()
        } catch (e: unknown) {
            error.value = e instanceof Error ? e : new Error(resolveErrorMessage(e, '加载失败'))
        } finally {
            loading.value = false
        }
    }

    const summary = computed<ReconcileSummary>(() => {
        let totalDebit = 0
        let totalCredit = 0
        let unobservedCount = 0
        for (const row of rows.value) {
            if (!row.HasObserve) {
                unobservedCount++
                continue // 无观察点账户不计入合计（推算余额无基线，仅从 0 累计净流，会污染汇总）
            }
            if (row.Type === 'debit') totalDebit += row.ComputedBalance
            else if (row.Type === 'credit') totalCredit += row.ComputedBalance
        }
        totalDebit = moneyRound(totalDebit)
        totalCredit = moneyRound(Math.abs(totalCredit))
        return {totalDebit, totalCredit, netWorth: moneyRound(totalDebit - totalCredit), unobservedCount}
    })

    // ── 记观察点弹窗 ──────────────────────────────────
    const observeVisible = ref(false)
    const observeTarget = ref<ReconcileRow | null>(null)
    const observeForm = reactive<ObserveFormState>(emptyObserveForm())
    const {running: observeSaving, run: runObserveSave} = useCrudAction()

    function openObserve(row: ReconcileRow): void {
        observeTarget.value = row
        const form = emptyObserveForm()
        // 预填推算余额与当前累计收益：通常与真实余额接近，只需微调
        form.Balance = row.ComputedBalance
        observeForm.ObservedAt = form.ObservedAt
        observeForm.Balance = form.Balance
        observeForm.LqtYield = form.LqtYield
        observeForm.Note = form.Note
        observeVisible.value = true
    }

    async function submitObserve(): Promise<void> {
        const target = observeTarget.value
        if (!target) return
        const date = observeForm.ObservedAt?.slice(0, 10) ?? ''
        if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) {
            showError('请选择观察日期')
            return
        }
        if (observeForm.Balance === null || Number.isNaN(observeForm.Balance)) {
            showError('请输入当日真实余额')
            return
        }
        const balance = moneyRound(observeForm.Balance)
        const isLqt = isYieldAccountName(target.Name)
        const yieldVal = isLqt && observeForm.LqtYield !== null ? moneyRound(observeForm.LqtYield) : null
        await runObserveSave(() => createObserve({
            accountId: target.ID,
            observedAt: date,
            balance,
            lqtYield: yieldVal,
            note: observeForm.Note,
        }), {
            success: `已记录「${target.Name}」观察点`,
            error: '保存失败',
            onDone: () => {
                observeVisible.value = false
                void load()
            },
        })
    }

    // ── 观察点历史抽屉 ────────────────────────────────
    const historyVisible = ref(false)
    const historyTarget = ref<ReconcileRow | null>(null)
    const analysis = ref<ObserveAnalysis | null>(null)
    const historyLoading = ref(false)
    const {run: runRemoveObserve} = useCrudAction()

    async function loadAnalysis(accountId: number): Promise<void> {
        historyLoading.value = true
        try {
            analysis.value = await observeAnalysis(accountId)
        } catch (e: unknown) {
            showError(resolveErrorMessage(e, '加载观察点序列失败'))
        } finally {
            historyLoading.value = false
        }
    }

    function openHistory(row: ReconcileRow): void {
        historyTarget.value = row
        analysis.value = null
        historyVisible.value = true
        void loadAnalysis(row.ID)
    }

    /** 历史抽屉内的分析行删除观察点后刷新（推算余额随之变化，主表稍后由 load 刷新） */
    async function deletePoint(pointId: EntityID): Promise<void> {
        if (!historyTarget.value) return
        await runRemoveObserve(() => removeObserve(pointId), {
            confirm: '确认删除该观察点？删除后推算余额将基于剩余观察点重算。',
            confirmTitle: '删除观察点',
            confirmButtonText: '确认删除',
            type: 'warning',
            confirmButtonClass: 'el-button--danger',
            success: '已删除',
            error: '删除失败',
            onDone: () => {
                const target = historyTarget.value
                if (target) void loadAnalysis(target.ID)
                void load()
            },
        })
    }

    const errorMessage = computed(() =>
        error.value ? resolveErrorMessage(error.value, '加载失败') : '',
    )

    return {
        rows,
        loading,
        error,
        errorMessage,
        load,
        summary,
        observeVisible,
        observeTarget,
        observeForm,
        observeSaving,
        openObserve,
        submitObserve,
        historyVisible,
        historyTarget,
        analysis,
        historyLoading,
        openHistory,
        deletePoint,
    }
}
