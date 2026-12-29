import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))

vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {taskflowApi} from './api'

describe('taskflow api 契约', () => {
    beforeEach(() => {
        hoisted.action.mockReset()
    })

    it('types/list 拉取类型元数据', async () => {
        hoisted.action.mockResolvedValueOnce([{kind: 'todo', name: '待办'}])
        const rows = await taskflowApi.types()
        expect(hoisted.action).toHaveBeenCalledWith('taskflow', 'types/list')
        expect(rows[0].kind).toBe('todo')
    })

    it('tasks/create 透传 camelCase 载荷', async () => {
        hoisted.action.mockResolvedValueOnce({task: {id: 1}})
        await taskflowApi.tasks.create({kind: 'card', title: 'TCP', schedule: {strategy: 'fsrs'}})
        expect(hoisted.action).toHaveBeenCalledWith('taskflow', 'tasks/create', {
            kind: 'card', title: 'TCP', schedule: {strategy: 'fsrs'},
        })
    })

    it('tasks/list 查询走 meta', async () => {
        hoisted.action.mockResolvedValueOnce([])
        await taskflowApi.tasks.list({projectId: 3, kind: 'work'})
        expect(hoisted.action).toHaveBeenCalledWith('taskflow', 'tasks/list', {}, {projectId: 3, kind: 'work'})
    })

    it('tasks/transition 携带目标状态', async () => {
        hoisted.action.mockResolvedValueOnce({id: 1})
        await taskflowApi.tasks.transition(1, 'developing')
        expect(hoisted.action).toHaveBeenCalledWith('taskflow', 'tasks/transition', {id: 1, to: 'developing'})
    })

    it('tasks/delete 级联标志走 meta', async () => {
        hoisted.action.mockResolvedValueOnce(undefined)
        await taskflowApi.tasks.remove(5, true)
        expect(hoisted.action).toHaveBeenCalledWith('taskflow', 'tasks/delete', {id: 5}, {cascade: true})
    })

    it('occurrences/pending 分页查询走 meta', async () => {
        hoisted.action.mockResolvedValueOnce({list: [], pagination: {total: 0}})
        const query = {page: 1, page_size: 15, early: 1}
        await taskflowApi.occurrences.pending(query)
        expect(hoisted.action).toHaveBeenCalledWith('taskflow', 'occurrences/pending', {}, query)
    })

    it('occurrences/complete 提交结构化载荷', async () => {
        hoisted.action.mockResolvedValueOnce({occurrence: {id: 9}})
        await taskflowApi.occurrences.complete(9, {rating: 3, answer: 'SYN'})
        expect(hoisted.action).toHaveBeenCalledWith('taskflow', 'occurrences/complete', {
            id: 9, outcome: {rating: 3, answer: 'SYN'},
        })
    })

    it('occurrences/batchPostpone 批量延期', async () => {
        hoisted.action.mockResolvedValueOnce({postponed: 2, skipped: 0, results: []})
        await taskflowApi.occurrences.batchPostpone([1, 2], 3)
        expect(hoisted.action).toHaveBeenCalledWith('taskflow', 'occurrences/batchPostpone', {ids: [1, 2], days: 3})
    })

    it('stats/daily 天数走 meta', async () => {
        hoisted.action.mockResolvedValueOnce([])
        await taskflowApi.stats.daily(7)
        expect(hoisted.action).toHaveBeenCalledWith('taskflow', 'stats/daily', {}, {days: 7})
    })

    it('review/score 携带任务上下文', async () => {
        hoisted.action.mockResolvedValueOnce({coverage: 80, suggestedRating: 3, points: []})
        await taskflowApi.review.score({question: 'q', original: 'o', answer: 'a', taskId: 2})
        expect(hoisted.action).toHaveBeenCalledWith('taskflow', 'review/score', {
            question: 'q', original: 'o', answer: 'a', taskId: 2,
        })
    })

    it('migrate/preview 与 run 区分端点', async () => {
        hoisted.action.mockResolvedValue({dryRun: true, tasksCreated: 0})
        await taskflowApi.migrate.preview({domain: 'work'})
        expect(hoisted.action).toHaveBeenLastCalledWith('taskflow', 'migrate/preview', {domain: 'work'})
        await taskflowApi.migrate.run({rootPlanId: 5})
        expect(hoisted.action).toHaveBeenLastCalledWith('taskflow', 'migrate/run', {rootPlanId: 5})
    })

    it('tasks/updateMastery 必须显式 confirm', async () => {
        hoisted.action.mockResolvedValueOnce({taskId: 1, mastery: 4})
        await taskflowApi.tasks.updateMastery({id: 1, mastery: 4, reason: '能复述', confirm: true})
        expect(hoisted.action).toHaveBeenCalledWith('taskflow', 'tasks/updateMastery', {
            id: 1, mastery: 4, reason: '能复述', confirm: true,
        })
    })
})