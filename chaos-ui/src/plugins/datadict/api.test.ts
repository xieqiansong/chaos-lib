import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))

vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {
    dictTypeApi,
    createDictDataApi,
    listDictDataAll,
    listDictOptions,
    listDictTree,
} from './api'
import type {DataTableApiParams} from '@/components/dataTable/types'

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 10, search: {}, ...overrides}
}

describe('datadict api 契约', () => {
    beforeEach(() => {
        hoisted.action.mockReset()
    })

    it('dictTypeApi.fetch 翻译分页/排序/搜索 meta 并归一化 ID 与 total', async () => {
        hoisted.action.mockResolvedValue({
            list: [{ID: 1, Name: '存放位置', Code: 'item_location'}, {Id: 2, Name: '物品分类', Code: 'item_category'}],
            pagination: {total: 7},
        })
        const res = await dictTypeApi.fetch(params({
            page: 2,
            pageSize: 20,
            search: {Name: '位置', Code: ''},
            sort: {field: 'CreatedAt', order: 'descending'},
        }))
        expect(hoisted.action).toHaveBeenCalledWith('dict-types', 'list', {}, {
            page: 2,
            pageSize: 20,
            sort: 'created_at',
            order: 'desc',
            like: {name: '位置'},
        })
        expect(res.total).toBe(7)
        expect(res.rows.map((r) => r.ID)).toEqual([1, 2])
    })

    it('dictTypeApi：create/update/remove/setStatus 动作与负载符合后端契约', async () => {
        hoisted.action.mockResolvedValue({ID: 1})
        await dictTypeApi.create({Name: 'A', Code: 'a'})
        expect(hoisted.action).toHaveBeenCalledWith('dict-types', 'create', {Name: 'A', Code: 'a'})
        await dictTypeApi.update(3, {Name: 'B'})
        expect(hoisted.action).toHaveBeenCalledWith('dict-types', 'update', {id: 3, Name: 'B'})
        await dictTypeApi.remove(3)
        expect(hoisted.action).toHaveBeenCalledWith('dict-types', 'delete', {id: 3})
        await dictTypeApi.setStatus(3, false)
        expect(hoisted.action).toHaveBeenCalledWith('dict-types', 'status', {id: 3, status: false})
    })

    it('listDictDataAll 按 type_code 过滤并取全量（pageSize 9999）', async () => {
        hoisted.action.mockResolvedValue({list: [{Id: 9, Label: '家', Value: 'home', TypeCode: 'item_location'}]})
        const rows = await listDictDataAll('item_location')
        expect(hoisted.action).toHaveBeenCalledWith('dict-data', 'list', {}, {
            page: 1,
            pageSize: 9999,
            filter: {type_code: 'item_location'},
        })
        expect(rows).toHaveLength(1)
        expect(rows[0].ID).toBe(9)
    })

    it('listDictOptions / listDictTree 透传 typeCode 且对空响应兜底为空数组', async () => {
        hoisted.action.mockResolvedValueOnce([{ID: 1, Label: '家', Value: 'home', ParentID: 0}])
        expect(await listDictOptions('item_location')).toEqual([
            {ID: 1, Label: '家', Value: 'home', ParentID: 0},
        ])
        expect(hoisted.action).toHaveBeenLastCalledWith('dict-data', 'options', {typeCode: 'item_location'})

        hoisted.action.mockResolvedValueOnce(null)
        expect(await listDictTree('item_category')).toEqual([])
        expect(hoisted.action).toHaveBeenLastCalledWith('dict-data', 'tree', {typeCode: 'item_category'})
    })

    it('createDictDataApi 自动注入 TypeCode 并应用类型过滤', async () => {
        hoisted.action.mockResolvedValue({list: [{ID: 1, Label: '家'}], pagination: {total: 1}})
        const api = createDictDataApi('item_location')
        const res = await api.fetch(params({search: {Label: '家'}}))
        expect(hoisted.action).toHaveBeenCalledWith('dict-data', 'list', {}, {
            page: 1,
            pageSize: 10,
            like: {label: '家'},
            filter: {type_code: 'item_location'},
        })
        expect(res.total).toBe(1)

        hoisted.action.mockResolvedValue({ID: 5})
        await api.create({Label: '公司', Value: 'company'})
        expect(hoisted.action).toHaveBeenCalledWith('dict-data', 'create', {
            typeCode: 'item_location',
            Label: '公司',
            Value: 'company',
        })
        await api.setStatus(5, true)
        expect(hoisted.action).toHaveBeenLastCalledWith('dict-data', 'status', {id: 5, status: true})
    })
})