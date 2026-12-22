import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))

vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {
    archiveTaskPlan,
    batchPostponeTasks,
    cancelPendingTask,
    completePendingTask,
    completeTaskPlan,
    createTaskPlan,
    deleteTaskPlan,
    getTaskPlan,
    getTaskPlanRaw,
    getTaskPlanTree,
    listPendingTasks,
    postponePendingTask,
    resumeTaskPlan,
    reviewScore,
    setTaskPlanPriority,
    startTaskPlan,
    submitReview,
    suspendTaskPlan,
    updateTaskPlan,
} from './api'

describe('taskplan api 契约', () => {
    beforeEach(() => {
        hoisted.action.mockReset()
    })

    it('getTaskPlanTree：带上 search meta；非数组响应兜底为空数组', async () => {
        hoisted.action.mockResolvedValueOnce([{ID: 1, Name: '根'}])
        expect(await getTaskPlanTree()).toEqual([{ID: 1, Name: '根'}])
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'tree', {}, undefined)

        hoisted.action.mockResolvedValueOnce([{ID: 1, Name: '根'}])
        await getTaskPlanTree('关键字')
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'tree', {}, {search: '关键字'})

        hoisted.action.mockResolvedValueOnce(null)
        expect(await getTaskPlanTree()).toEqual([])
    })

    it('create / update / setPriority 负载符合后端字段（含 id）', async () => {
        hoisted.action.mockResolvedValue({id: 1})
        await createTaskPlan({Name: '计划', PlanType: 'todo', StartedAt: '2026-01-01T00:00:00Z', Priority: 5})
        expect(hoisted.action).toHaveBeenCalledWith('task-plans', 'create', {
            Name: '计划',
            PlanType: 'todo',
            StartedAt: '2026-01-01T00:00:00Z',
            Priority: 5,
        })
        await updateTaskPlan({id: 3, Name: '改名', PlanType: 'todo', CronExpr: undefined})
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'update', {
            id: 3,
            Name: '改名',
            PlanType: 'todo',
            CronExpr: undefined,
        })
        await setTaskPlanPriority(3, 9)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'setPriority', {id: 3, priority: 9})
    })

    it('状态流转与删除 / 查询单个 / 原文：统一传 {id}', async () => {
        hoisted.action.mockResolvedValue(undefined)
        await startTaskPlan(2)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'start', {id: 2})
        await completeTaskPlan(2)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'complete', {id: 2})
        await archiveTaskPlan(2)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'archive', {id: 2})
        await suspendTaskPlan(2)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'suspend', {id: 2})
        await resumeTaskPlan(2)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'resume', {id: 2})
        await deleteTaskPlan(2)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'delete', {id: 2})
        await getTaskPlan(2)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'get', {id: 2})
        await getTaskPlanRaw(2)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'getRaw', {id: 2})
    })

    it('listPendingTasks 把 query 作为 meta 透传，返回分页结构', async () => {
        hoisted.action.mockResolvedValue({
            list: [{ID: 1, PlanID: 2, PlanName: '计划', PlanType: 'todo'}],
            pagination: {page: 1, page_size: 10, total: 1, total_pages: 1},
        })
        const query = {early: 1, page: 1, page_size: 10, planId: 2, lastReviewDaysAgo: -1}
        const res = await listPendingTasks(query)
        expect(hoisted.action).toHaveBeenCalledWith('task-plans', 'tasks/pending', {}, query)
        expect(res.pagination.total).toBe(1)
        expect(res.list[0].PlanID).toBe(2)
    })

    it('待办完成（可选评分）/ 取消 / 单条延期', async () => {
        hoisted.action.mockResolvedValue({})
        await completePendingTask(5)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'tasks/complete', {id: 5})
        await completePendingTask(5, 3)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'tasks/complete', {id: 5, rating: 3})
        await cancelPendingTask(5)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'tasks/cancel', {id: 5})
        await postponePendingTask(5, 7)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'tasks/postpone', {id: 5, days: 7})
    })

    it('batchPostponeTasks 传 ids + days，返回 postponed / skipped / results', async () => {
        hoisted.action.mockResolvedValue({
            postponed: 1,
            skipped: 1,
            results: [
                {id: 1, status: 'postponed'},
                {id: 2, status: 'skipped', reason: '任务不存在'},
            ],
        })
        const res = await batchPostponeTasks([1, 2], 3)
        expect(hoisted.action).toHaveBeenCalledWith('task-plans', 'tasks/batchPostpone', {ids: [1, 2], days: 3})
        expect(res.postponed).toBe(1)
        expect(res.skipped).toBe(1)
        expect(res.results[1]).toEqual({id: 2, status: 'skipped', reason: '任务不存在'})
    })

    it('ai/reviewScore 与 review 提交的负载契约', async () => {
        hoisted.action.mockResolvedValue({points: [], coverage: 80, suggestedRating: 3})
        const score = await reviewScore({question: 'Q', original: 'O', answer: 'A', planId: 5})
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'ai/reviewScore', {
            question: 'Q', original: 'O', answer: 'A', planId: 5,
        })
        expect(score.suggestedRating).toBe(3)

        hoisted.action.mockResolvedValue({planId: 5, name: 'Q', fsrsReps: 2})
        const payload = {
            id: 5,
            rating: 3,
            answer: 'A',
            ai: {points: [], coverage: 80, suggestedRating: 3},
        }
        await submitReview(payload)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'review', payload)
    })
})