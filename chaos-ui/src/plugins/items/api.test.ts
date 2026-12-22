import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {
    itemActions,
    itemAssembliesFetch,
    itemQueries,
    itemRecordsFetch,
    itemsApi,
    listItemRecords,
} from './api'
import type {DataTableApiParams} from '@/components/dataTable/types'

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 10, search: {}, ...overrides}
}

describe('items api 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('itemsApi.fetch 走 items/list 并归一化 ID / total', async () => {
        hoisted.action.mockResolvedValue({
            list: [{Id: 3, Name: '键盘', ItemType: 1}],
            pagination: {total: 2},
        })
        const res = await itemsApi.fetch(params({search: {Name: '键'}}))
        expect(hoisted.action).toHaveBeenCalledWith('items', 'list', {}, {
            page: 1,
            pageSize: 10,
            like: {name: '键'},
        })
        expect(res.rows[0].ID).toBe(3)
        expect(res.total).toBe(2)
    })

    it('itemRecordsFetch / itemAssembliesFetch 走各自资源并翻译排序搜索', async () => {
        hoisted.action.mockResolvedValue({list: [{Id: 1, ItemID: 3}], pagination: {total: 1}})
        await itemRecordsFetch(params({search: {ItemID: 3}}))
        expect(hoisted.action).toHaveBeenLastCalledWith('item-records', 'list', {}, {
            page: 1,
            pageSize: 10,
            like: {item_id: 3},
        })
        hoisted.action.mockResolvedValue({list: [{Id: 2, HostID: 4}]})
        await itemAssembliesFetch(params({sort: {field: 'CreatedAt', order: 'descending'}}))
        expect(hoisted.action).toHaveBeenLastCalledWith('item-assemblies', 'list', {}, {
            page: 1,
            pageSize: 10,
            sort: 'created_at',
            order: 'desc',
        })
    })

    it('listItemRecords 按 item_id 过滤并归一化 ID', async () => {
        hoisted.action.mockResolvedValue({list: [{Id: 8, ItemID: 3, RecordType: 'consume'}]})
        const rows = await listItemRecords(3)
        expect(hoisted.action).toHaveBeenCalledWith('item-records', 'list', {}, {
            page: 1,
            pageSize: 200,
            filter: {item_id: 3},
        })
        expect(rows).toEqual([{Id: 8, ItemID: 3, RecordType: 'consume', ID: 8}])
    })

    it('itemActions / itemQueries 动作名与负载契约', async () => {
        hoisted.action.mockResolvedValue({})
        await itemActions.purchase({item: {Name: '键盘', ItemType: 1, Quantity: 1, Unit: '个', Status: 'in_use'}, recordDate: 't', note: null})
        expect(hoisted.action).toHaveBeenLastCalledWith('items', 'purchase', {
            item: {Name: '键盘', ItemType: 1, Quantity: 1, Unit: '个', Status: 'in_use'},
            recordDate: 't',
            note: null,
        })
        await itemActions.replenish({itemId: 3, qty: 2, amount: 10, recordDate: 't', note: null, consumeOld: true})
        expect(hoisted.action).toHaveBeenLastCalledWith('items', 'replenish', {
            itemId: 3, qty: 2, amount: 10, recordDate: 't', note: null, consumeOld: true,
        })
        await itemActions.consume({itemId: 3, qty: 1, recordDate: 't', note: null})
        expect(hoisted.action).toHaveBeenLastCalledWith('items', 'consume', {itemId: 3, qty: 1, recordDate: 't', note: null})
        await itemActions.install({hostId: 4, componentId: 3, slot: 'A1', qty: 1, installedAt: 't', note: null})
        expect(hoisted.action).toHaveBeenLastCalledWith('items', 'install', {
            hostId: 4, componentId: 3, slot: 'A1', qty: 1, installedAt: 't', note: null,
        })
        await itemActions.remove({componentId: 3, hostId: null, removedAt: 't', note: null})
        expect(hoisted.action).toHaveBeenLastCalledWith('items', 'remove', {componentId: 3, hostId: null, removedAt: 't', note: null})
        await itemActions.lend({itemId: 3, recordDate: 't', note: null})
        expect(hoisted.action).toHaveBeenLastCalledWith('items', 'lend', {itemId: 3, recordDate: 't', note: null})
        await itemActions.repair({itemId: 3, amount: 20, recordDate: 't', note: null})
        expect(hoisted.action).toHaveBeenLastCalledWith('items', 'repair', {itemId: 3, amount: 20, recordDate: 't', note: null})
        await itemActions.inventory({itemId: 3, actualQty: 5, recordDate: 't', note: null})
        expect(hoisted.action).toHaveBeenLastCalledWith('items', 'inventory', {itemId: 3, actualQty: 5, recordDate: 't', note: null})

        await itemQueries.warrantySoon(30)
        expect(hoisted.action).toHaveBeenLastCalledWith('items', 'warrantySoon', {days: 30})
        await itemQueries.hostConfig(4)
        expect(hoisted.action).toHaveBeenLastCalledWith('items', 'hostConfig', {hostId: 4})
        await itemQueries.componentHistory(3)
        expect(hoisted.action).toHaveBeenLastCalledWith('items', 'componentHistory', {componentId: 3})
        await itemQueries.lowStock()
        expect(hoisted.action).toHaveBeenLastCalledWith('items', 'lowStock', {})
    })
})