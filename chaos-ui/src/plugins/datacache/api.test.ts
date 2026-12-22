import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {dataCacheApi} from './api'
import type {DataTableApiParams} from '@/components/dataTable/types'

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 10, search: {}, ...overrides}
}

describe('datacache api 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('fetch 走 data-caches/list，翻译 meta 并归一化 ID / total', async () => {
        hoisted.action.mockResolvedValue({
            list: [{Id: 9, Category: 'user', Key: 'k'}],
            pagination: {total: 3},
        })
        const res = await dataCacheApi.fetch(params({
            page: 2,
            pageSize: 15,
            search: {Key: 'k', Category: ''},
            sort: {field: 'ValueLen', order: 'descending'},
        }))
        expect(hoisted.action).toHaveBeenCalledWith('data-caches', 'list', {}, {
            page: 2,
            pageSize: 15,
            sort: 'value_len',
            order: 'desc',
            like: {key: 'k'},
        })
        expect(res.rows[0].ID).toBe(9)
        expect(res.total).toBe(3)
    })

    it('create / update / remove 走标准 CRUD 动作', async () => {
        hoisted.action.mockResolvedValue({ID: 1})
        await dataCacheApi.create({Category: 'cfg', Key: 'k', Value: 'v'})
        expect(hoisted.action).toHaveBeenCalledWith('data-caches', 'create', {Category: 'cfg', Key: 'k', Value: 'v'})
        await dataCacheApi.update(5, {Value: 'v2'})
        expect(hoisted.action).toHaveBeenLastCalledWith('data-caches', 'update', {id: 5, Value: 'v2'})
        await dataCacheApi.remove(5)
        expect(hoisted.action).toHaveBeenLastCalledWith('data-caches', 'delete', {id: 5})
    })
})