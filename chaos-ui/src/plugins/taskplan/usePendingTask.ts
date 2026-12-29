// 待办任务页（PendingTask.vue）的状态与动作：取数、筛选、完成/取消/延期、评分弹窗。
// 页面只保留模板与 DataTable 插槽；纯查询/选项转换在 pendingTaskQuery.ts，接口在 api.ts。
import {computed, onMounted, onUnmounted, ref, watch} from 'vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {showSuccess, showError, showWarning} from '@/utils/message'
import {format as formatDate, parseISO} from 'date-fns'
import type {DataTableApiParams, DataTableApiResult, DataTableColumn} from '@/components/dataTable/types'
import {pendingTasksVersion, refreshPendingTasks} from '@/utils/pendingTasksStore'
import {openCenterPanel} from '@/utils/centerPanel'
import {
    batchPostponeTasks,
    cancelPendingTask,
    completePendingTask,
    getTaskPlanTree,
    listPendingTasks,
    postponePendingTask,
    type PendingTask,
} from './api'
import {buildPendingQuery, toPlanTreeOptions, type PlanTreeNode} from './pendingTaskQuery'

interface PendingTableRef {
    refresh: () => void
    handleSearch: () => void
}

// 上次复习时间筛选选项：value 0=不筛选, -1=仅未复习, N>0=早于 N 天前复习过的
const lastReviewFilters: {value: number; label: string}[] = [
    {value: 0, label: '全部'},
    {value: -1, label: '未复习'},
    {value: 1, label: '1天前'},
    {value: 7, label: '7天前'},
    {value: 30, label: '1个月前'},
    {value: 90, label: '3个月前'},
]

const domainFilters: {value: string; label: string}[] = [
    {value: '', label: '全部'},
    {value: 'work', label: '工作'},
    {value: 'learning', label: '学习'},
]

// 列表不渲染表头/列，这里只保留搜索与排序需要的字段配置；其余展示在 PendingTask.vue 的 #row 插槽
const columns: DataTableColumn[] = [
    {field: 'PlanName', title: '任务名称', searchable: true, search: {placeholder: '请输入任务名称'}},
    {field: 'StartedAt', title: '开始时间', sortable: true},
]

const postponePresets = [1, 3, 7]

export function usePendingTask() {
    const filterLastReview = ref(0)
    const filterDomain = ref('')
    const dataTableRef = ref<PendingTableRef | null>(null)

    // 提前查询开关 + 计划树筛选（本页自定义，不走 DataTable 标准 search）
    const earlyMode = ref(true)
    const selectedTasks = ref<PendingTask[]>([])

    const planTree = ref<PlanTreeNode[]>([])
    const filterPlanId = ref<number | null>(null)
    const filterPlanLabel = ref('')
    const planPopoverVisible = ref(false)

    async function loadPlanTree() {
        try {
            const result = await getTaskPlanTree()
            planTree.value = toPlanTreeOptions(result)
        } catch (e) {
            // 计划树加载失败不阻塞待办列表，仅退化为「无法按计划筛选」
            console.error(e)
        }
    }

    function onPlanNodeClick(node: PlanTreeNode) {
        filterPlanId.value = node.value
        filterPlanLabel.value = node.label
        planPopoverVisible.value = false
    }

    function clearPlanFilter() {
        filterPlanId.value = null
        filterPlanLabel.value = ''
    }

    // 搜索栏「重置」：清空自定义筛选（提前查询/计划树/上次复习时间），恢复初始无过滤状态
    function onSearchReset() {
        earlyMode.value = true
        filterPlanId.value = null
        filterPlanLabel.value = ''
        filterLastReview.value = 0
        filterDomain.value = ''
    }

    function isPostponable(row: PendingTask): boolean {
        return row.PlanType === 'todo' || row.PlanType === 'interval' || row.PlanType === 'revisit'
    }

    // DataTable 取数：把分页 + 本页自定义 early/planId + 排序拼成 query，对齐后端 GetPendingTasks。
    async function fetchPending(params: DataTableApiParams): Promise<DataTableApiResult<PendingTask>> {
        const query = buildPendingQuery(params, {
            earlyMode: earlyMode.value,
            filterPlanId: filterPlanId.value,
            filterLastReview: filterLastReview.value,
            filterDomain: filterDomain.value,
        })
        const result = await listPendingTasks(query)
        return {rows: result.list ?? [], total: result.pagination?.total ?? 0}
    }

    function onSelectionChange(rows: unknown[]) {
        selectedTasks.value = rows as PendingTask[]
    }

    // 逾期行高亮：StartedAt 已到即标记（与原 cellStyle 行为一致，整行背景提示）
    function rowClassName(row: PendingTask): string {
        if (row.StartedAt && Date.now() > parseISO(row.StartedAt).getTime()) {
            return 'pending-overdue-row'
        }
        return ''
    }

    // ── 业务操作（保持原行为） ──────────────────────────────────────────────
    function openReview(task: PendingTask) {
        openCenterPanel('review', task.PlanID, task.PlanName)
    }

    function openPreview(task: PendingTask) {
        if (!task.RawLink) return
        openCenterPanel('preview', task.PlanID, task.PlanName)
    }

    function formatTime(timeStr: string | null) {
        if (!timeStr) return ''
        try {
            return formatDate(new Date(timeStr), 'yyyy-MM-dd HH:mm')
        } catch {
            return ''
        }
    }

    function openLink(link: string) {
        window.open(link, '_blank')
    }

    // 完成 / 取消 / 延期统一走动作控制器：确认 → 请求 → 提示 → 刷新。
    // 评分弹窗单独一个控制器，其 running 只反映本弹窗的提交状态。
    const {running: submittingRating, run: runRating} = useCrudAction()
    const {run} = useCrudAction()

    const showRatingDialog = ref(false)
    const ratingTargetTask = ref<PendingTask | null>(null)
    const ratingValue = ref<number | null>(3)

    const showPostponeDialog = ref(false)
    const postponeTargetTask = ref<PendingTask | null>(null)
    const postponeDays = ref<number>(1)

    const postponeDialogTitle = computed(() => {
        if (postponeTargetTask.value) {
            return `延期任务 — ${postponeTargetTask.value.PlanName}`
        }
        return `批量延期（已选 ${selectedTasks.value.length} 个）`
    })

    async function completeTask(task: PendingTask) {
        if (task.PlanType === 'interval') {
            // 有 RawLink → 强制走 ReviewDialog（回忆流程），避免跳过主动回忆
            if (task.RawLink) {
                openReview(task)
                return
            }
            // 无 RawLink 兜底：走 RatingDialog，但不预选评分
            ratingTargetTask.value = task
            ratingValue.value = null
            showRatingDialog.value = true
            return
        }
        await run(() => completePendingTask(task.ID), {
            confirm: '确认完成此任务？',
            confirmButtonText: '确定',
            type: 'info',
            success: '任务已完成',
            error: '操作失败',
            onDone: refreshPendingTasks,
        })
    }

    async function cancelTask(task: PendingTask) {
        await run(() => cancelPendingTask(task.ID), {
            confirm: '确认取消此周期任务？取消后本次任务将不再提醒。',
            confirmButtonText: '确定',
            type: 'warning',
            success: '任务已取消',
            error: '操作失败',
            onDone: refreshPendingTasks,
        })
    }

    async function submitRatingDialog(rating: number) {
        const target = ratingTargetTask.value
        await runRating(async () => {
            if (target) {
                await completePendingTask(target.ID, rating)
            }
            showRatingDialog.value = false
            ratingTargetTask.value = null
        }, {
            success: '任务已完成',
            error: '操作失败',
            onDone: refreshPendingTasks,
        })
    }

    function postponeTask(task: PendingTask) {
        postponeTargetTask.value = task
        postponeDays.value = 1
        showPostponeDialog.value = true
    }

    function batchPostpone() {
        if (selectedTasks.value.length === 0) return
        postponeTargetTask.value = null
        postponeDays.value = 1
        showPostponeDialog.value = true
    }

    async function submitPostponeDialog() {
        if (postponeDays.value <= 0) {
            showError('延期天数必须大于0')
            return
        }
        await run(async () => {
            if (postponeTargetTask.value) {
                await postponePendingTask(postponeTargetTask.value.ID, postponeDays.value)
                showSuccess(`已延期 ${postponeDays.value} 天`)
            } else if (selectedTasks.value.length > 0) {
                const ids = selectedTasks.value.map(t => t.ID)
                const res = await batchPostponeTasks(ids, postponeDays.value)
                const msg = `已延期 ${postponeDays.value} 天`
                if (res.skipped > 0) showWarning(msg)
                else showSuccess(msg)
            }
            showPostponeDialog.value = false
            postponeTargetTask.value = null
            selectedTasks.value = []
        }, {
            error: '操作失败',
            onDone: refreshPendingTasks,
        })
    }

    function reload() {
        dataTableRef.value?.refresh()
    }

    let stopVersionWatch: () => void

    onMounted(() => {
        void loadPlanTree()
        // 订阅全局刷新信号：其它实例（如任务表格）操作后本实例实时同步
        stopVersionWatch = watch(pendingTasksVersion, () => reload())
    })

    // 自定义筛选条件变动时自动搜索（翻回第一页 + 刷新），无需手动点「查询」
    watch(earlyMode, () => dataTableRef.value?.handleSearch())
    watch(filterPlanId, () => dataTableRef.value?.handleSearch())
    watch(filterLastReview, () => dataTableRef.value?.handleSearch())
    watch(filterDomain, () => dataTableRef.value?.handleSearch())

    onUnmounted(() => {
        stopVersionWatch?.()
    })

    return {
        lastReviewFilters,
        domainFilters,
        filterDomain,
        columns,
        filterLastReview,
        dataTableRef,
        earlyMode,
        selectedTasks,
        planTree,
        filterPlanId,
        filterPlanLabel,
        planPopoverVisible,
        onPlanNodeClick,
        clearPlanFilter,
        onSearchReset,
        isPostponable,
        fetchPending,
        onSelectionChange,
        rowClassName,
        openReview,
        openPreview,
        formatTime,
        openLink,
        completeTask,
        cancelTask,
        submitRatingDialog,
        postponeTask,
        batchPostpone,
        submittingRating,
        showRatingDialog,
        ratingTargetTask,
        ratingValue,
        showPostponeDialog,
        postponeTargetTask,
        postponeDays,
        postponePresets,
        postponeDialogTitle,
        submitPostponeDialog,
        reload,
    }
}
