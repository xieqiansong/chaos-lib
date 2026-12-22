import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {standardDataApi} from './api'
import type {DataTableApiParams} from '@/components/dataTable/types'

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 10, search: {}, ...overrides}
}

describe('standarddata api 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('fetch 翻译分页/排序/过滤 meta（filter 用 snake_case）并归一化 ID 与 total', async () => {
        hoisted.action.mockResolvedValue({
            list: [{ID: 1, Name: 'A', Code: 'a'}, {Id: 2, Name: 'B', Code: 'b'}],
            pagination: {total: 8},
        })
        const res = await standardDataApi.fetch(params({
            page: 3,
            pageSize: 20,
            search: {Name: 'A', Code: ''},
            sort: {field: 'UpdatedAt', order: 'ascending'},
        }))
        expect(hoisted.action).toHaveBeenCalledWith('standard-data', 'list', {}, {
            page: 3,
            pageSize: 20,
            sort: 'updated_at',
            order: 'asc',
            filter: {name: 'A'},
        })
        expect(res.rows.map(r => r.ID)).toEqual([1, 2])
        expect(res.total).toBe(8)
    })

    it('fetch 缺少 pagination 时以行数兜底，缺少 list 时返回空数组', async () => {
        hoisted.action.mockResolvedValueOnce({list: [{ID: 1}]})
        expect(await standardDataApi.fetch(params())).toEqual({rows: [{ID: 1}], total: 1})
        hoisted.action.mockResolvedValueOnce({})
        expect(await standardDataApi.fetch(params())).toEqual({rows: [], total: 0})
    })

    it('create / update / remove / setStatus 负载符合契约', async () => {
        hoisted.action.mockResolvedValue({ID: 1})
        await standardDataApi.create({Name: 'A', Code: 'a'})
        expect(hoisted.action).toHaveBeenCalledWith('standard-data', 'create', {Name: 'A', Code: 'a'})
        await standardDataApi.update(4, {Name: 'B'})
        expect(hoisted.action).toHaveBeenLastCalledWith('standard-data', 'update', {id: 4, Name: 'B'})
        await standardDataApi.remove(4)
        expect(hoisted.action).toHaveBeenLastCalledWith('standard-data', 'delete', {id: 4})
        await standardDataApi.setStatus(4, true)
        expect(hoisted.action).toHaveBeenLastCalledWith('standard-data', 'status', {id: 4, status: true})
    })
})