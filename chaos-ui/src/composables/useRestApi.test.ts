import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({
    action: vi.fn(),
}))

vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {useRestApi} from './useRestApi'
import type {DataTableApiParams} from '@/components/dataTable/types'

interface Row {
    ID: number
    Name: string
}

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 10, search: {}, ...overrides}
}

describe('useRestApi', () => {
    beforeEach(() => {
        hoisted.action.mockReset()
    })

    it('list：分页/排序/搜索翻译为后端 meta，并归一化 ID 与 total', async () => {
        hoisted.action.mockResolvedValue({
            list: [{ID: 1, Name: 'a'}, {Id: 2, Name: 'b'}],
            pagination: {total: 5},
        })
        const api = useRestApi<Row>('items')
        const res = await api.fetch(params({
            page: 2,
            pageSize: 20,
            search: {Name: 'x', Empty: ''},
            sort: {field: 'LastAccessedAt', order: 'ascending'},
        }))
        expect(hoisted.action).toHaveBeenCalledWith('items', 'list', {}, {
            page: 2,
            pageSize: 20,
            sort: 'last_accessed_at',
            order: 'asc',
            like: {name: 'x'},
        })
        expect(res).toEqual({
            rows: [{ID: 1, Name: 'a'}, {ID: 2, Id: 2, Name: 'b'}],
            total: 5,
        })
    })

    it('list：缺失 pagination 时以行数兜底，缺失 list 时返回空数组', async () => {
        hoisted.action.mockResolvedValueOnce({list: [{ID: 1, Name: 'a'}]})
        const api = useRestApi<Row>('items')
        expect(await api.fetch(params())).toEqual({rows: [{ID: 1, Name: 'a'}], total: 1})

        hoisted.action.mockResolvedValueOnce({})
        expect(await api.fetch(params())).toEqual({rows: [], total: 0})
    })

    it('create / update / remove 走标准 action 契约', async () => {
        hoisted.action.mockResolvedValue({ID: 1, Name: 'n'})
        const api = useRestApi<Row>('items')
        await api.create({Name: 'n'})
        expect(hoisted.action).toHaveBeenCalledWith('items', 'create', {Name: 'n'})
        await api.update(3, {Name: 'm'})
        expect(hoisted.action).toHaveBeenCalledWith('items', 'update', {id: 3, Name: 'm'})
        await api.remove(3)
        expect(hoisted.action).toHaveBeenCalledWith('items', 'delete', {id: 3})
    })
})