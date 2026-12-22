import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {cronJobApi} from './api'
import type {DataTableApiParams} from '@/components/dataTable/types'

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 10, search: {}, ...overrides}
}

describe('cronjob api 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('fetch 走 cron-jobs/list 并归一化 ID / total', async () => {
        hoisted.action.mockResolvedValue({
            list: [{Id: 4, Name: '清理', CronExpr: '0 * * * *'}],
            pagination: {total: 1},
        })
        const res = await cronJobApi.fetch(params({search: {Name: '清理'}}))
        expect(hoisted.action).toHaveBeenCalledWith('cron-jobs', 'list', {}, {
            page: 1,
            pageSize: 10,
            like: {name: '清理'},
        })
        expect(res.rows[0].ID).toBe(4)
        expect(res.total).toBe(1)
    })

    it('setStatus / run / preview / builtinList 动作与负载', async () => {
        hoisted.action.mockResolvedValue({ID: 4, Enabled: true})
        await cronJobApi.setStatus(4, true)
        expect(hoisted.action).toHaveBeenLastCalledWith('cron-jobs', 'status', {id: 4, status: true})

        hoisted.action.mockResolvedValue({ID: 9, JobID: 4, Success: true})
        const runRes = await cronJobApi.run(4)
        expect(hoisted.action).toHaveBeenLastCalledWith('cron-jobs', 'run', {id: 4})
        expect(runRes.Success).toBe(true)

        hoisted.action.mockResolvedValue({valid: true, nextRuns: ['2026-12-22 10:00:00']})
        const preview = await cronJobApi.preview('0 * * * *', 3)
        expect(hoisted.action).toHaveBeenLastCalledWith('cron-jobs', 'preview', {cronExpr: '0 * * * *', count: 3})
        expect(preview.nextRuns).toHaveLength(1)

        hoisted.action.mockResolvedValue([{Name: 'builtin', Cron: '* * * * *', Running: false}])
        expect(await cronJobApi.builtinList()).toHaveLength(1)
        expect(hoisted.action).toHaveBeenLastCalledWith('cron-jobs', 'builtinList')
    })

    it('runs 使用分页信封（page/page_size 放 meta）', async () => {
        hoisted.action.mockResolvedValue({
            list: [{ID: 1, JobID: 4, Success: true}],
            pagination: {page: 1, page_size: 50, total: 1, total_pages: 1},
        })
        const res = await cronJobApi.runs(4, {page: 1, page_size: 50})
        expect(hoisted.action).toHaveBeenCalledWith('cron-jobs', 'runs', {id: 4}, {page: 1, page_size: 50})
        expect(res.list[0].JobID).toBe(4)
    })

    it('create / update / remove 走标准 CRUD 动作', async () => {
        hoisted.action.mockResolvedValue({ID: 1})
        await cronJobApi.create({Name: '清理', CronExpr: '0 * * * *'})
        expect(hoisted.action).toHaveBeenCalledWith('cron-jobs', 'create', {Name: '清理', CronExpr: '0 * * * *'})
        await cronJobApi.update(4, {Enabled: false})
        expect(hoisted.action).toHaveBeenLastCalledWith('cron-jobs', 'update', {id: 4, Enabled: false})
        await cronJobApi.remove(4)
        expect(hoisted.action).toHaveBeenLastCalledWith('cron-jobs', 'delete', {id: 4})
    })
})