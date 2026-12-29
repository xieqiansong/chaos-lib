// 任务计划页面（TaskPlan.vue）的状态与动作：树加载/展开保持、弹窗、写操作全部收敛在此。
// 页面只保留模板绑定；纯树算法在 taskPlanTree.ts，接口在 api.ts。
import {computed, nextTick, onMounted, ref, watch} from 'vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {showError} from '@/utils/message'
import {LEARNING_STATE_OPTIONS, WORK_STATE_OPTIONS} from '@/constants'
import {refreshPendingTasks} from '@/utils/pendingTasksStore'
import {taskPlansVersion} from '@/utils/taskPlansStore'
import {
    archiveTaskPlan,
    batchUpdateTaskPlan,
    completeTaskPlan,
    createTaskPlan,
    deleteTaskPlan,
    getTaskPlan,
    getTaskPlanTree,
    resumeTaskPlan,
    startTaskPlan,
    suspendTaskPlan,
    updateTaskPlan,
    type CreateTaskPlanPayload,
    type TaskPlan,
    type TaskPlanMeta,
    type TaskPlanTree,
} from './api'
import {
    buildLazyTree,
    cloneTreeWithChildren,
    collectDescendantIds,
    collectExpandedIds,
    computeProgress,
    countAllNodes,
    filterTree,
} from './taskPlanTree'

interface UseTaskPlanOptions {
    /** 顶部全局搜索词（响应式取值函数） */
    searchText: () => string
}

interface TreeTableInstance {
    store?: {
        states?: {
            treeData?: unknown
        }
    }
    toggleRowExpansion?: (row: TaskPlanTree, expanded: boolean) => void
}

export function useTaskPlan(options: UseTaskPlanOptions) {
    const allPlans = ref<TaskPlanTree[]>([])
    const fullTree = ref<TaskPlanTree[]>([])
    const treeLoading = ref(false)
    const error = ref('')

    // 新建 / 添加子任务 / 修改三份表单结构相同（同一 TaskPlanForm），
    // 故合并为单个弹窗，用 mode 区分标题、父选择器显隐与提交动作。
    const showPlanDialog = ref(false)
    const planDialogMode = ref<'create' | 'addChild' | 'edit'>('create')
    const editingPlan = ref<TaskPlan | null>(null)
    const parentPlan = ref<TaskPlan | null>(null)

    const planDialogTitle = computed(() => {
        if (planDialogMode.value === 'edit') return '修改任务计划'
        if (planDialogMode.value === 'addChild') return `添加子任务 — ${parentPlan.value?.Name}`
        return '新建任务计划'
    })

    function closePlanDialog() {
        showPlanDialog.value = false
        editingPlan.value = null
        parentPlan.value = null
    }

    const showRatingDialog = ref(false)
    const ratingAction = ref<'start-plan' | 'complete-plan'>('complete-plan')
    const ratingTargetPlan = ref<TaskPlan | null>(null)
    const ratingValue = ref<number | null>(null)

    const showBatchDialog = ref(false)
    const batchTargetPlan = ref<TaskPlan | null>(null)
    const batchTypeEnabled = ref(false)
    const batchTypeValue = ref<string>('todo')
    const batchPriorityEnabled = ref(true)
    const batchPriorityValue = ref<number>(5)

    const ratingDialogTitle = computed(() =>
        ratingAction.value === 'start-plan' ? '开启间隔任务' : '完成间隔任务',
    )

    const formData = ref({
        Name: '',
        PlanType: 'todo' as string,
        Domain: 'general' as string,
        WorkflowState: '',
        PriorityLevel: '',
        DueAt: '',
        Meta: emptyMeta(),
        CronExpr: '',
        StartedAt: '',
        IntervalDays: null as number | null,
        IntervalHour: null as number | null,
        IntervalMinute: null as number | null,
        Remark: '',
        Link: '',
        ParentId: null as number | null,
        OrderNum: null as number | null,
        Priority: null as number | null,
    })

    const childrenMap = ref<Map<number, TaskPlanTree[]>>(new Map())
    const tableRef = ref<TreeTableInstance | null>(null)

    function processTreeData(nodes: TaskPlanTree[]): TaskPlanTree[] {
        fullTree.value = cloneTreeWithChildren(nodes)
        const result = buildLazyTree(nodes)
        childrenMap.value = result.childrenMap
        return result.rows
    }

    function loadChildren(row: TaskPlanTree, _treeNode: unknown, resolve: (data: TaskPlanTree[]) => void) {
        resolve(childrenMap.value.get(row.ID) || [])
    }

    // 是否为叶子节点：直接依据 childrenMap（后端完整树构建）判断，比 hasChildren 派生字段更可靠。
    // 任何在 childrenMap 中有记录的节点都拥有子节点。
    function isLeaf(row: TaskPlanTree): boolean {
        const kids = childrenMap.value.get(row.ID)
        return !kids || kids.length === 0
    }

    function captureExpandedIds(): Set<number> {
        if (!tableRef.value) return new Set()
        try {
            return collectExpandedIds(tableRef.value.store?.states?.treeData)
        } catch (e) {
            console.error('[tree] captureExpandedIds error:', e)
            return new Set()
        }
    }

    async function restoreExpansion(idsToExpand: Set<number>) {
        if (idsToExpand.size === 0) return
        await nextTick()
        if (!tableRef.value) return
        await restoreExpansionRecursive(allPlans.value, idsToExpand)
    }

    async function restoreExpansionRecursive(rows: TaskPlanTree[], idsToExpand: Set<number>) {
        for (const row of rows) {
            if (idsToExpand.has(row.ID)) {
                tableRef.value?.toggleRowExpansion?.(row, true)
                await nextTick()
                const children = childrenMap.value.get(row.ID) || []
                if (children.length > 0) {
                    await restoreExpansionRecursive(children, idsToExpand)
                }
            }
        }
    }

    function resetLazyLoadedState(expandedIds: Set<number>) {
        if (!tableRef.value) return
        try {
            const treeData = tableRef.value.store?.states?.treeData as
                { value?: Record<string, { loaded?: boolean }> } | Record<string, { loaded?: boolean }> | undefined
            if (!treeData) return
            const data = ('value' in treeData && treeData.value ? treeData.value : treeData) as
                Record<string, { loaded?: boolean }>
            for (const id of expandedIds) {
                if (data[id]) {
                    data[id].loaded = false
                }
            }
        } catch (e) {
            console.error('[tree] resetLazyLoadedState error:', e)
        }
    }

    const selectableParents = computed(() => {
        if (!editingPlan.value) return fullTree.value
        const selfId = editingPlan.value.ID
        const excluded = collectDescendantIds(selfId, childrenMap.value)
        excluded.add(selfId)
        return filterTree(fullTree.value, excluded)
    })

    const statusMap: Record<string, { text: string, type: string }> = {
        created: {text: '已创建', type: 'info'},
        started: {text: '已开始', type: 'primary'},
        completed: {text: '已完成', type: 'success'},
        archived: {text: '已归档', type: 'info'},
    }

    function getProgress(row: TaskPlanTree): { completed: number; total: number; pct: string } | null {
        return computeProgress(row.ID, childrenMap.value)
    }

    // 任务计划的增删改与状态流转会影响待办任务列表（生成 / 完成 / 挂起等），
    // 通过全局刷新信号通知侧边栏与待办任务页重新拉取。
    function refreshAll() {
        refreshPendingTasks()
    }

    // 写操作统一走动作控制器：确认 → 请求 → 提示 → 刷新，页面不再重复 try/catch 骨架。
    // 评分弹窗单独用一个控制器，其 running 只反映本弹窗的提交状态。
    const {running: submittingRating, run: runRating} = useCrudAction()
    const {run} = useCrudAction()

    // 任务计划的写操作会连带影响待办列表，故刷新信号与树一起刷新。
    async function refreshAfterWrite() {
        refreshAll()
        await refreshAllPlans()
    }

    async function fetchAllPlans() {
        treeLoading.value = true
        error.value = ''

        const expandedIds = captureExpandedIds()
        const searchParam = options.searchText().trim()
        const isSearch = !!searchParam

        try {
            const result = await getTaskPlanTree(searchParam || undefined)
            allPlans.value = processTreeData(result)
        } catch (e) {
            error.value = '获取任务计划失败'
            console.error(e)
        } finally {
            treeLoading.value = false
        }
        if (!error.value) {
            // 搜索结果较少时，直接展开所有树节点，方便查看
            if (isSearch && countAllNodes(allPlans.value, childrenMap.value) < 5) {
                await nextTick()
                await expandAllNodes()
            } else if (expandedIds.size > 0) {
                await nextTick()
                resetLazyLoadedState(expandedIds)
                await restoreExpansion(expandedIds)
            }
        }
    }

    async function refreshAllPlans() {
        await fetchAllPlans()
    }

    // 展开所有树节点：收集顶层节点与 childrenMap 中记录的所有节点 ID，统一恢复展开。
    async function expandAllNodes() {
        const ids = new Set<number>()
        for (const node of allPlans.value) ids.add(node.ID)
        for (const id of childrenMap.value.keys()) ids.add(id)
        if (ids.size === 0) return
        // 先重置懒加载状态：el-table 的 treeData 按 ID 缓存且不会随 data 替换而清空，
        // 若不将 loaded 置回 false，展开时不会重新触发 loadChildren，会残留上一次搜索的旧子树。
        await nextTick()
        resetLazyLoadedState(ids)
        await restoreExpansion(ids)
    }

    function resetForm() {
        formData.value = {
            Name: '',
            PlanType: 'todo',
            Domain: 'general',
            WorkflowState: '',
            PriorityLevel: '',
            DueAt: '',
            Meta: emptyMeta(),
            CronExpr: '',
            StartedAt: '',
            IntervalDays: null,
            IntervalHour: null,
            IntervalMinute: null,
            Remark: '',
            Link: '',
            ParentId: null,
            OrderNum: null,
            Priority: null,
        }
    }

    function emptyMeta() {
        return {
            sourceType: '', nextAction: '', blocker: '', workload: '',
            archiveRef: '', dueText: '', topic: '', questionRef: '',
            answerRef: '', analysisRef: '',
        }
    }

    function parsePlanMeta(raw: TaskPlan['Meta']): Record<string, unknown> {
        if (!raw) return {}
        if (typeof raw === 'string') {
            try {
                const parsed = JSON.parse(raw)
                return parsed && typeof parsed === 'object' ? parsed : {}
            } catch {
                return {}
            }
        }
        return raw as Record<string, unknown>
    }

    /** 按分域组装 meta；空字符串在后端表示不修改，不会覆盖已有内容 */
    function buildDomainMeta(domain: string): TaskPlanMeta | undefined {
        const meta = formData.value.Meta
        if (domain === 'work') {
            return {
                sourceType: meta.sourceType.trim(),
                nextAction: meta.nextAction.trim(),
                blocker: meta.blocker.trim(),
                workload: meta.workload.trim(),
            }
        }
        if (domain === 'learning') {
            return {
                topic: meta.topic.trim(),
                questionRef: meta.questionRef.trim(),
                answerRef: meta.answerRef.trim(),
                analysisRef: meta.analysisRef.trim(),
            }
        }
        return undefined
    }

    watch(() => formData.value.Domain, (domain) => {
        if (domain === 'work') {
            if (!WORK_STATE_OPTIONS.some(o => o.value === formData.value.WorkflowState)) {
                formData.value.WorkflowState = 'inbox'
            }
        } else if (domain === 'learning') {
            if (!LEARNING_STATE_OPTIONS.some(o => o.value === formData.value.WorkflowState)) {
                formData.value.WorkflowState = 'queued'
            }
        } else {
            formData.value.WorkflowState = ''
            formData.value.PriorityLevel = ''
        }
    })

    function openLink(ID: string) {
        getTaskPlan(Number(ID)).then(res => {
            if (res.Link) {
                window.open(res.Link, '_blank')
            }
        })
    }

    async function createPlan() {
        if (!formData.value.Name.trim()) {
            showError('请输入任务名称')
            return
        }
        if (formData.value.PlanType === 'cron' && !formData.value.CronExpr.trim()) {
            showError('周期任务必须填写 cron 表达式')
            return
        }
        if (formData.value.PlanType === 'todo' && !formData.value.StartedAt.trim()) {
            showError('待办任务必须填写开始时间')
            return
        }

        await run(async () => {
            const payload: CreateTaskPlanPayload = {
                Name: formData.value.Name.trim(),
                PlanType: formData.value.PlanType,
                Domain: formData.value.Domain,
            }
            if (formData.value.WorkflowState) payload.WorkflowState = formData.value.WorkflowState
            if (formData.value.Domain === 'work' && formData.value.PriorityLevel) {
                payload.PriorityLevel = formData.value.PriorityLevel
            }
            if (formData.value.DueAt) payload.DueAt = formData.value.DueAt
            const meta = buildDomainMeta(formData.value.Domain)
            if (meta) payload.Meta = meta
            if (parentPlan.value) {
                payload.ParentId = parentPlan.value.ID
            }
            if (formData.value.CronExpr.trim()) {
                payload.CronExpr = formData.value.CronExpr.trim()
            }
            if (formData.value.StartedAt.trim()) {
                payload.StartedAt = formData.value.StartedAt.trim()
            }
            if (formData.value.PlanType === 'revisit') {
                payload.IntervalDays = formData.value.IntervalDays ?? 0
                payload.IntervalHour = formData.value.IntervalHour ?? 0
                payload.IntervalMinute = formData.value.IntervalMinute ?? 0
            }
            if (formData.value.Remark.trim()) {
                payload.Remark = formData.value.Remark.trim()
            }
            if (formData.value.Link.trim()) {
                payload.Link = formData.value.Link.trim()
            }
            if (formData.value.OrderNum !== null && formData.value.OrderNum !== undefined) {
                payload.OrderNum = formData.value.OrderNum
            }
            if (formData.value.Priority !== null && formData.value.Priority !== undefined) {
                payload.Priority = formData.value.Priority
            }
            await createTaskPlan(payload)
            closePlanDialog()
            resetForm()
        }, {
            success: '创建成功',
            error: '创建失败',
            onDone: refreshAfterWrite,
        })
    }

    async function updatePlan() {
        if (!editingPlan.value) return
        if (!formData.value.Name.trim()) {
            showError('请输入任务名称')
            return
        }

        await run(async () => {
            await updateTaskPlan({
                id: editingPlan.value!.ID,
                Name: formData.value.Name.trim(),
                PlanType: formData.value.PlanType,
                Domain: formData.value.Domain,
                WorkflowState: formData.value.WorkflowState || undefined,
                PriorityLevel: formData.value.Domain === 'work' ? formData.value.PriorityLevel : undefined,
                DueAt: formData.value.DueAt || undefined,
                Meta: buildDomainMeta(formData.value.Domain),
                CronExpr: formData.value.CronExpr.trim() || undefined,
                StartedAt: formData.value.StartedAt.trim() || undefined,
                IntervalDays: formData.value.IntervalDays ?? 0,
                IntervalHour: formData.value.IntervalHour ?? 0,
                IntervalMinute: formData.value.IntervalMinute ?? 0,
                Remark: formData.value.Remark.trim() || undefined,
                Link: formData.value.Link.trim() || undefined,
                ParentId: formData.value.ParentId || undefined,
                OrderNum: formData.value.OrderNum ?? undefined,
                Priority: formData.value.Priority ?? undefined,
            })
            closePlanDialog()
            resetForm()
        }, {
            success: '修改成功',
            error: '修改失败',
            onDone: refreshAllPlans,
        })
    }

    async function startPlan(plan: TaskPlan) {
        await run(() => startTaskPlan(plan.ID), {
            confirm: '确认开启此任务计划？',
            type: 'info',
            success: '已开启',
            error: '操作失败',
            onDone: refreshAfterWrite,
        })
    }

    async function completePlan(plan: TaskPlan) {
        if (plan.PlanType === 'interval') {
            openRatingDialog('complete-plan', plan)
            return
        }
        await run(() => completeTaskPlan(plan.ID), {
            confirm: '确认完成此任务计划？',
            type: 'info',
            success: '已完成',
            error: '操作失败',
            onDone: refreshAfterWrite,
        })
    }

    async function archivePlan(plan: TaskPlan) {
        await run(() => archiveTaskPlan(plan.ID), {
            confirm: '确认归档此任务计划？',
            type: 'warning',
            success: '已归档',
            error: '归档失败',
            onDone: refreshAfterWrite,
        })
    }

    async function deletePlan(plan: TaskPlan) {
        await run(() => deleteTaskPlan(plan.ID), {
            confirm: '确认删除此任务计划？删除后无法恢复。',
            confirmTitle: '警告',
            confirmButtonText: '删除',
            type: 'error',
            success: '已删除',
            error: '删除失败',
            onDone: refreshAfterWrite,
        })
    }

    async function suspendPlan(plan: TaskPlan) {
        await run(() => suspendTaskPlan(plan.ID), {
            confirm: `确认挂起「${plan.Name}」？其下所有子任务都会一并挂起，待办列表中不再显示，恢复后可继续。`,
            confirmButtonText: '挂起',
            type: 'warning',
            success: '已挂起',
            error: '操作失败',
            onDone: refreshAfterWrite,
        })
    }

    async function resumePlan(plan: TaskPlan) {
        await run(() => resumeTaskPlan(plan.ID), {
            confirm: `确认恢复「${plan.Name}」？其下所有被挂起的子任务都会一并恢复，重新出现在待办列表。`,
            confirmButtonText: '恢复',
            type: 'info',
            success: '已恢复',
            error: '操作失败',
            onDone: refreshAfterWrite,
        })
    }

    function openRatingDialog(action: 'start-plan' | 'complete-plan', target: TaskPlan) {
        ratingAction.value = action
        ratingTargetPlan.value = target
        ratingValue.value = null
        showRatingDialog.value = true
    }

    async function submitRatingDialog(_rating: number) {
        const target = ratingTargetPlan.value
        await runRating(async () => {
            if (ratingAction.value === 'start-plan' && target) {
                await startTaskPlan(target.ID)
            } else if (ratingAction.value === 'complete-plan' && target) {
                await completeTaskPlan(target.ID)
            }
            showRatingDialog.value = false
            ratingTargetPlan.value = null
        }, {
            success: ratingAction.value === 'start-plan' ? '已开启' : '已完成',
            error: '操作失败',
            onDone: refreshAfterWrite,
        })
    }

    function openBatchDialog(plan: TaskPlan) {
        batchTargetPlan.value = plan
        batchTypeEnabled.value = false
        batchTypeValue.value = plan.PlanType || 'todo'
        batchPriorityEnabled.value = true
        batchPriorityValue.value = plan.Priority ?? 5
        showBatchDialog.value = true
    }

    async function submitBatchDialog() {
        if (!batchTargetPlan.value) return
        if (!batchTypeEnabled.value && !batchPriorityEnabled.value) {
            showError('请至少选择要设置的类型或优先级')
            return
        }
        if (batchPriorityEnabled.value && batchPriorityValue.value < 0) {
            showError('优先级不能为负数')
            return
        }
        const target = batchTargetPlan.value
        const payload: {id: number; PlanType?: string; Priority?: number} = {id: target.ID}
        if (batchTypeEnabled.value) payload.PlanType = batchTypeValue.value
        if (batchPriorityEnabled.value) payload.Priority = batchPriorityValue.value
        await run(async () => {
            await batchUpdateTaskPlan(payload)
            showBatchDialog.value = false
            batchTargetPlan.value = null
        }, {
            success: '批量设置成功',
            error: '操作失败',
            onDone: refreshAllPlans,
        })
    }

    async function openEditDialog(ID: string) {
        const res = await getTaskPlan(Number(ID))
        const meta = parsePlanMeta(res.Meta)

        editingPlan.value = res
        formData.value = {
            Name: res.Name,
            PlanType: res.PlanType,
            Domain: res.Domain || 'general',
            WorkflowState: res.WorkflowState || '',
            PriorityLevel: res.PriorityLevel || '',
            DueAt: res.DueAt || '',
            Meta: {
                ...emptyMeta(),
                sourceType: String(meta.sourceType || ''),
                nextAction: String(meta.nextAction || ''),
                blocker: String(meta.blocker || ''),
                workload: String(meta.workload || ''),
                archiveRef: String(meta.archiveRef || ''),
                dueText: String(meta.dueText || ''),
                topic: String(meta.topic || ''),
                questionRef: String(meta.questionRef || ''),
                answerRef: String(meta.answerRef || ''),
                analysisRef: String(meta.analysisRef || ''),
            },
            CronExpr: res.CronExpr || '',
            StartedAt: res.StartedAt || '',
            IntervalDays: res.IntervalDays ?? null,
            IntervalHour: res.IntervalHour ?? null,
            IntervalMinute: res.IntervalMinute ?? null,
            Remark: res.Remark || '',
            Link: res.Link || '',
            ParentId: res.ParentID || null,
            OrderNum: res.OrderNum ?? null,
            Priority: res.Priority ?? null,
        }
        planDialogMode.value = 'edit'
        showPlanDialog.value = true
    }

    function openAddChild(plan: TaskPlan) {
        parentPlan.value = plan
        resetForm()
        formData.value.PlanType = plan.PlanType
        formData.value.Domain = plan.Domain || 'general'
        if (formData.value.Domain === 'work') {
            formData.value.PriorityLevel = plan.PriorityLevel || ''
        }
        planDialogMode.value = 'addChild'
        showPlanDialog.value = true
    }

    function openCreateRoot() {
        parentPlan.value = null
        resetForm()
        planDialogMode.value = 'create'
        showPlanDialog.value = true
    }

    watch(() => options.searchText(), () => {
        void fetchAllPlans()
    })

    onMounted(() => {
        void fetchAllPlans()
    })

    // 监听全局复习完成信号：居中面板完成复习后刷新任务计划，使复习次数等字段及时更新
    watch(taskPlansVersion, () => {
        void fetchAllPlans()
    })

    return {
        allPlans,
        fullTree,
        treeLoading,
        error,
        showPlanDialog,
        planDialogMode,
        planDialogTitle,
        formData,
        selectableParents,
        statusMap,
        childrenMap,
        tableRef,
        showRatingDialog,
        ratingValue,
        ratingTargetPlan,
        ratingDialogTitle,
        submittingRating,
        showBatchDialog,
        batchTargetPlan,
        batchTypeEnabled,
        batchTypeValue,
        batchPriorityEnabled,
        batchPriorityValue,
        loadChildren,
        isLeaf,
        getProgress,
        fetchAllPlans,
        refreshAllPlans,
        openLink,
        createPlan,
        updatePlan,
        startPlan,
        completePlan,
        archivePlan,
        deletePlan,
        suspendPlan,
        resumePlan,
        submitRatingDialog,
        openBatchDialog,
        submitBatchDialog,
        openEditDialog,
        openAddChild,
        openCreateRoot,
        closePlanDialog,
    }
}
