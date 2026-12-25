// 家庭财务 · 账户管理页的状态与动作：账户 CRUD 由 DataTable 内置（accountsApi + fields）零样板驱动，
// 本组合函数只承载「分期」抽屉（信用卡分期跟踪：列表 / 添加 / 还一期 / 删除）。
import {computed, reactive, ref} from 'vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {resolveErrorMessage} from '@/api/error'
import {showError, showWarning} from '@/utils/message'
import {
    createInstallment,
    listAccounts,
    listInstallments,
    mountAccount,
    payInstallment,
    removeInstallment,
    unbindAccount,
    type FinanceAccount,
    type FinanceInstallment,
    type InstallmentInput,
} from './api'
import {todayPickerValue} from './format'

/** 账户类型下拉选项（与后端 Account 模型的类型枚举一致） */
export const ACCOUNT_TYPE_OPTIONS: {label: string; value: string}[] = [
    {label: '借记卡', value: 'debit'},
    {label: '信用卡', value: 'credit'},
    {label: '定期存款', value: 'savings'},
    {label: '理财', value: 'investment'},
]

/** 新增分期表单（金额类字段允许 null 以显示占位提示，提交时归一为数值） */
export interface InstallmentFormState {
    Title: string
    TotalAmount: number | null
    TotalPeriods: number
    PaidPeriods: number
    FeeRate: number | null
    PeriodAmount: number | null
    StartDate: string
    Note: string
}

function emptyInstallmentForm(): InstallmentFormState {
    return {
        Title: '',
        TotalAmount: null,
        TotalPeriods: 12,
        PaidPeriods: 0,
        FeeRate: null,
        PeriodAmount: null,
        StartDate: todayPickerValue(),
        Note: '',
    }
}

export function useFinanceAccounts() {
    // ── 抽屉模式：installments=分期跟踪，aliases=平台叫法 ────────────────
    const drawerMode = ref<'installments' | 'aliases'>('installments')

    // ── 分期抽屉 ────────────────────────────────────────
    const drawerVisible = ref(false)
    const drawerAccount = ref<FinanceAccount | null>(null)
    const installments = ref<FinanceInstallment[]>([])
    const installmentsLoading = ref(false)

    const drawerTitle = computed(() => {
        if (!drawerAccount.value) return ''
        return drawerMode.value === 'aliases'
            ? `平台叫法 · ${drawerAccount.value.Name}`
            : `分期 · ${drawerAccount.value.Name}`
    })

    async function loadInstallments(accountId: number): Promise<void> {
        installmentsLoading.value = true
        try {
            installments.value = await listInstallments(accountId)
        } catch (e: unknown) {
            showError(resolveErrorMessage(e, '加载分期失败'))
        } finally {
            installmentsLoading.value = false
        }
    }

    function openInstallments(row: FinanceAccount): void {
        drawerMode.value = 'installments'
        drawerAccount.value = row
        installments.value = []
        drawerVisible.value = true
        void loadInstallments(row.ID)
    }

    /** 抽屉内动作完成后刷新分期列表（分期变动不影响账户余额，无需刷新主表） */
    function refreshDrawer(): void {
        if (drawerAccount.value) void loadInstallments(drawerAccount.value.ID)
    }

    // ── 新增分期弹窗 ────────────────────────────────────
    const instDialogVisible = ref(false)
    const instForm = reactive<InstallmentFormState>(emptyInstallmentForm())
    const {running: instSaving, run: runInstSave} = useCrudAction()

    function openCreateInstallment(): void {
        Object.assign(instForm, emptyInstallmentForm())
        instDialogVisible.value = true
    }

    async function submitInstallment(): Promise<void> {
        const account = drawerAccount.value
        if (!account) return
        if (!instForm.Title.trim()) {
            showWarning('请输入分期标题')
            return
        }
        const total = Number(instForm.TotalAmount)
        if (!(total > 0)) {
            showWarning('总金额需大于 0')
            return
        }
        if (!(instForm.TotalPeriods >= 1)) {
            showWarning('总期数至少为 1')
            return
        }
        const paid = Number(instForm.PaidPeriods) || 0
        if (paid < 0 || paid > instForm.TotalPeriods) {
            showWarning('已还期数需在 0 与总期数之间')
            return
        }
        const payload: InstallmentInput = {
            AccountID: account.ID,
            Title: instForm.Title.trim(),
            TotalAmount: total,
            TotalPeriods: instForm.TotalPeriods,
            PaidPeriods: paid,
            FeeRate: Number(instForm.FeeRate) || 0,
            PeriodAmount: Number(instForm.PeriodAmount) || 0,
            StartDate: instForm.StartDate || todayPickerValue(),
            Status: '',
            Note: instForm.Note,
        }
        await runInstSave(() => createInstallment(payload), {
            success: '已添加分期',
            error: '保存失败',
            onDone: () => {
                instDialogVisible.value = false
                refreshDrawer()
            },
        })
    }

    // ── 还一期 / 删除分期 ───────────────────────────────
    const {run: runPay} = useCrudAction()

    async function payOne(row: FinanceInstallment): Promise<void> {
        await runPay(() => payInstallment(row.ID), {
            confirm: `确认将「${row.Title}」标记为已还一期？`,
            confirmTitle: '还一期',
            confirmButtonText: '确认',
            success: '已还一期',
            error: '操作失败',
            onDone: refreshDrawer,
        })
    }

    const {run: runRemove} = useCrudAction()

    async function removeOne(row: FinanceInstallment): Promise<void> {
        await runRemove(() => removeInstallment(row.ID), {
            confirm: `确认删除分期「${row.Title}」？删除后可在库中恢复（逻辑删除）。`,
            confirmTitle: '删除分期',
            confirmButtonText: '确认删除',
            type: 'warning',
            confirmButtonClass: 'el-button--danger',
            success: '已删除',
            error: '删除失败',
            onDone: refreshDrawer,
        })
    }

    // ── 挂载 / 解绑：imported 账户挂到 real 账户 ────────────────────────
    const mountDialogVisible = ref(false)
    const mountForm = reactive({parentId: null as number | null})
    const realAccounts = ref<FinanceAccount[]>([])

    async function openMount(row: FinanceAccount): Promise<void> {
        drawerAccount.value = row
        mountForm.parentId = row.ParentID ?? null
        mountDialogVisible.value = true
        try {
            // 候选真实账户：Kind=real（手动建的真实账户），排除自己
            const all = await listAccounts()
            realAccounts.value = all.filter((a) => a.Kind === 'real' && a.ID !== row.ID)
        } catch (e: unknown) {
            showError(resolveErrorMessage(e, '加载真实账户列表失败'))
        }
    }

    const {run: runMountSave} = useCrudAction()

    async function submitMount(): Promise<void> {
        const account = drawerAccount.value
        if (!account) return
        if (!mountForm.parentId) {
            showWarning('请选择要挂载到的真实账户（解绑请用「解绑」按钮）')
            return
        }
        await runMountSave(() => mountAccount(account.ID, mountForm.parentId!), {
            success: '已挂载到真实账户',
            error: '保存失败',
            onDone: () => {
                mountDialogVisible.value = false
            },
        })
    }

    // 解绑专用按钮：parent_id 置 NULL，回到待整理（不走通用 update 的留空路径）
    const {run: runUnbind} = useCrudAction()

    async function unbindMount(row: FinanceAccount): Promise<void> {
        await runUnbind(() => unbindAccount(row.ID), {
            confirm: `确认将「${row.Name}」解绑并回到待整理？解绑后该导入账户不再归属任何真实账户。`,
            confirmTitle: '解绑账户',
            confirmButtonText: '确认解绑',
            type: 'warning',
            success: '已解绑（回到待整理）',
            error: '解绑失败',
        })
    }

    return {
        drawerVisible,
        drawerAccount,
        drawerTitle,
        drawerMode,
        installments,
        installmentsLoading,
        openInstallments,
        instDialogVisible,
        instForm,
        instSaving,
        openCreateInstallment,
        submitInstallment,
        payOne,
        removeOne,
        mountDialogVisible,
        mountForm,
        realAccounts,
        openMount,
        submitMount,
        unbindMount,
    }
}
