import {describe, expect, it} from 'vitest'
import type {TaskPlanTree} from './api'
import {
    buildLazyTree,
    cloneTreeWithChildren,
    collectDescendantIds,
    collectExpandedIds,
    computeProgress,
    countAllNodes,
    filterTree,
} from './taskPlanTree'

function plan(partial: Partial<TaskPlanTree> & {ID: number}): TaskPlanTree {
    return {
        ParentID: null,
        Name: `plan-${partial.ID}`,
        Status: 'created',
        PlanType: 'todo',
        CronExpr: null,
        Remark: null,
        Link: null,
        OrderNum: null,
        Priority: null,
        CreatedAt: '',
        UpdatedAt: '',
        IsSuspended: false,
        ...partial,
    }
}

const sample: TaskPlanTree[] = [
    plan({
        ID: 1,
        Status: 'started',
        Children: [
            plan({ID: 2, ParentID: 1, Status: 'completed'}),
            plan({
                ID: 3,
                ParentID: 1,
                Status: 'started',
                Children: [
                    plan({ID: 4, ParentID: 3, Status: 'created'}),
                    plan({ID: 5, ParentID: 3, Status: 'started', IsSuspended: true}),
                ],
            }),
        ],
    }),
    plan({ID: 6, Status: 'created'}),
]

describe('taskPlanTree 纯函数', () => {
    it('buildLazyTree 把 Children 收进 childrenMap，顶层行改为 hasChildren 标记', () => {
        const {rows, childrenMap} = buildLazyTree(sample)
        expect(rows).toHaveLength(2)
        expect(rows[0].Children).toBeUndefined()
        expect(rows[0].hasChildren).toBe(true)
        expect(rows[1].hasChildren).toBeUndefined()
        expect(childrenMap.get(1)?.map(n => n.ID)).toEqual([2, 3])
        expect(childrenMap.get(3)?.map(n => n.ID)).toEqual([4, 5])
        expect(childrenMap.has(6)).toBe(false)
    })

    it('cloneTreeWithChildren 深拷贝，不共享 Children 数组（叶子补空数组）', () => {
        const cloned = cloneTreeWithChildren(sample)
        expect(cloned[0].Children?.map(n => n.ID)).toEqual([2, 3])
        expect(cloned[1].Children).toEqual([])
        expect(cloned[0]).not.toBe(sample[0])
        expect(cloned[0].Children).not.toBe(sample[0].Children)
    })

    it('collectDescendantIds 收集全部后代（不含自身）', () => {
        const {childrenMap} = buildLazyTree(sample)
        expect([...collectDescendantIds(1, childrenMap)].sort()).toEqual([2, 3, 4, 5])
        expect(collectDescendantIds(3, childrenMap)).toEqual(new Set([4, 5]))
        expect(collectDescendantIds(6, childrenMap).size).toBe(0)
    })

    it('filterTree 排除自身及整棵子树，保留其它节点', () => {
        const {childrenMap} = buildLazyTree(sample)
        const excluded = collectDescendantIds(1, childrenMap)
        excluded.add(1)
        const parents = filterTree(cloneTreeWithChildren(sample), excluded)
        expect(parents.map(n => n.ID)).toEqual([6])
    })

    it('countAllNodes 统计整棵树节点总数', () => {
        const {childrenMap} = buildLazyTree(sample)
        expect(countAllNodes(sample, childrenMap)).toBe(6)
    })

    it('computeProgress 仅统计叶子：挂起叶子不计入，已完成/已开始/已归档计入完成', () => {
        const {childrenMap} = buildLazyTree(sample)
        // 叶子：2(completed)、4(created)、5(started 但挂起不计) → total=2, completed=1
        expect(computeProgress(1, childrenMap)).toEqual({completed: 1, total: 2, pct: '50%'})
        // 节点 3 的叶子：4(created) + 5(挂起) → total=1, completed=0
        expect(computeProgress(3, childrenMap)).toEqual({completed: 0, total: 1, pct: '0%'})
        // 无子节点返回 null
        expect(computeProgress(6, childrenMap)).toBeNull()
    })

    it('collectExpandedIds 解析 el-table treeData 的 expanded 标记', () => {
        expect([...collectExpandedIds({1: {expanded: true}, 2: {expanded: false}, x: {expanded: true}})]).toEqual([1])
        expect([...collectExpandedIds({value: {3: {expanded: true}}})]).toEqual([3])
        expect(collectExpandedIds(undefined).size).toBe(0)
    })
})