// 任务计划树的纯函数工具（与组件解耦，便于单测）：懒加载树转换、子树排除、节点统计、进度计算、展开状态解析。
import type {TaskPlanTree} from './api'

export interface LazyTreeResult {
    /** 顶层行（去掉 Children，改为 hasChildren 标记，供 el-table lazy 使用） */
    rows: TaskPlanTree[]
    /** 父节点 ID → 直接子节点列表（完整树） */
    childrenMap: Map<number, TaskPlanTree[]>
}

export function cloneTreeWithChildren(nodes: TaskPlanTree[]): TaskPlanTree[] {
    return nodes.map(node => ({
        ...node,
        Children: node.Children && node.Children.length > 0
            ? cloneTreeWithChildren(node.Children)
            : [],
    }))
}

/** 把后端完整树转为 el-table lazy 树：顶层行不含 Children，子节点按父 ID 存入 childrenMap。 */
export function buildLazyTree(nodes: TaskPlanTree[]): LazyTreeResult {
    const childrenMap = new Map<number, TaskPlanTree[]>()

    function walk(list: TaskPlanTree[]): TaskPlanTree[] {
        return list.map(node => {
            if (node.Children && node.Children.length > 0) {
                childrenMap.set(node.ID, walk(node.Children))
                const {Children: _, ...rest} = node
                return {...rest, hasChildren: true} as TaskPlanTree
            }
            return node
        })
    }

    const rows = walk(nodes)
    return {rows, childrenMap}
}

/** 收集某节点全部后代 ID（不含自身）。 */
export function collectDescendantIds(rootId: number, childrenMap: Map<number, TaskPlanTree[]>): Set<number> {
    const result = new Set<number>()

    function walk(list: TaskPlanTree[]) {
        for (const node of list) {
            result.add(node.ID)
            const subChildren = childrenMap.get(node.ID) || []
            if (subChildren.length > 0) {
                walk(subChildren)
            }
        }
    }

    walk(childrenMap.get(rootId) || [])
    return result
}

/** 从树中排除指定 ID 节点及其整棵子树。 */
export function filterTree(nodes: TaskPlanTree[], excluded: Set<number>): TaskPlanTree[] {
    const result: TaskPlanTree[] = []
    for (const node of nodes) {
        if (excluded.has(node.ID)) continue
        const filteredChildren = node.Children && node.Children.length > 0
            ? filterTree(node.Children, excluded)
            : []
        result.push({...node, Children: filteredChildren})
    }
    return result
}

/** 统计整棵树（含子节点）的节点总数。 */
export function countAllNodes(nodes: TaskPlanTree[], childrenMap: Map<number, TaskPlanTree[]>): number {
    let count = 0
    for (const node of nodes) {
        count++
        const children = childrenMap.get(node.ID)
        if (children && children.length > 0) {
            count += countAllNodes(children, childrenMap)
        }
    }
    return count
}

export interface TreeProgress {
    completed: number
    total: number
    pct: string
}

/**
 * 计算节点进度：只统计叶子节点（非叶子继续向下递归），已挂起的叶子不计入；
 * 状态为 started / completed / archived 视为已完成。无子节点或无有效叶子时返回 null。
 */
export function computeProgress(
    rowId: number,
    childrenMap: Map<number, TaskPlanTree[]>,
): TreeProgress | null {
    let completed = 0
    let total = 0

    function walk(list: TaskPlanTree[]) {
        for (const child of list) {
            const grandchildren = childrenMap.get(child.ID) || []
            if (grandchildren.length > 0) {
                walk(grandchildren)
            } else {
                if (child.IsSuspended) continue
                total++
                if (child.Status === 'started' || child.Status === 'completed' || child.Status === 'archived') {
                    completed++
                }
            }
        }
    }

    const children = childrenMap.get(rowId) || []
    if (children.length === 0) return null
    walk(children)
    if (total === 0) return null
    return {completed, total, pct: Math.round((completed / total) * 100) + '%'}
}

/** 从 el-table 的 treeData 状态对象中解析当前展开的行 ID（key 为行 ID）。 */
export function collectExpandedIds(treeData: unknown): Set<number> {
    const ids = new Set<number>()
    if (!treeData || typeof treeData !== 'object') return ids
    const data = (treeData as {value?: unknown}).value ?? treeData
    if (!data || typeof data !== 'object') return ids
    for (const [key, value] of Object.entries(data as Record<string, unknown>)) {
        if (value && typeof value === 'object' && (value as {expanded?: unknown}).expanded === true) {
            const id = Number(key)
            if (!Number.isNaN(id)) ids.add(id)
        }
    }
    return ids
}