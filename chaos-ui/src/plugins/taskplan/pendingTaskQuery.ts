// 待办任务页的纯查询/选项转换函数（与组件解耦，便于单测）。
import type {DataTableApiParams} from '@/components/dataTable/types'
import type {PendingTaskQuery, TaskPlanTree} from './api'

export interface PendingTaskFilterState {
    /** 是否包含未到点的提前查询任务 */
    earlyMode: boolean
    /** 按任务计划（含子孙）筛选 */
    filterPlanId: number | null
    /** 上次复习时间筛选：0=全部，-1=未复习，N>0=早于 N 天前 */
    filterLastReview: number
    /** 分域筛选：空=全部，work=工作，learning=学习 */
    filterDomain?: string
}

export interface PlanTreeNode {
    value: number
    label: string
    children?: PlanTreeNode[]
}

// 仅允许已知排序列；其余忽略（后端白名单二次校验）
const SORT_FIELD_MAP: Record<string, string> = {StartedAt: 'started_at'}

/** 把 DataTable 分页参数 + 本页自定义筛选拼成后端 GetPendingTasks 的 query。 */
export function buildPendingQuery(
    params: DataTableApiParams,
    filters: PendingTaskFilterState,
): PendingTaskQuery {
    const query: PendingTaskQuery = {
        early: filters.earlyMode ? 1 : 0,
        page: params.page,
        page_size: params.pageSize,
    }
    const planName = params.search?.PlanName
    if (typeof planName === 'string' && planName) query.name = planName
    if (filters.filterPlanId) query.planId = filters.filterPlanId
    if (filters.filterLastReview !== 0) query.lastReviewDaysAgo = filters.filterLastReview
    if (filters.filterDomain) query.domain = filters.filterDomain
    if (params.sort?.field) {
        const col = SORT_FIELD_MAP[params.sort.field]
        if (col) {
            query.sort = col
            query.order = params.sort.order === 'ascending' ? 'asc' : 'desc'
        }
    }
    return query
}

/** 裁剪为两层：根计划 + 其直接子计划（更深层级由后端在筛选时一并包含）。 */
export function toPlanTreeOptions(nodes: TaskPlanTree[]): PlanTreeNode[] {
    return (nodes || []).map(node => {
        const children: PlanTreeNode[] = (node.Children || []).map(child => ({
            value: child.ID,
            label: child.Name,
        }))
        return children.length > 0
            ? {value: node.ID, label: node.Name, children}
            : {value: node.ID, label: node.Name}
    })
}
