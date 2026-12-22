import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {getDbOverview, getTableDetail, getTables} from './api'

describe('dbmonitor api 契约（只读）', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('getDbOverview 走 db-monitors/overview', async () => {
        hoisted.action.mockResolvedValue({dbType: 'postgres', version: '16', tableCount: 2})
        const res = await getDbOverview()
        expect(hoisted.action).toHaveBeenCalledWith('db-monitors', 'overview')
        expect(res.dbType).toBe('postgres')
    })

    it('getTables 透传分页/搜索/排序 query 到 meta', async () => {
        hoisted.action.mockResolvedValue({
            list: [{name: 'users', rows: 10}],
            pagination: {page: 2, page_size: 20, total: 21, total_pages: 2},
        })
        const query = {page: 2, page_size: 20, sort: 'rows', order: 'desc' as const, name: 'user'}
        const res = await getTables(query)
        expect(hoisted.action).toHaveBeenCalledWith('db-monitors', 'listTables', {}, query)
        expect(res.list[0].name).toBe('users')
        expect(res.pagination.total).toBe(21)
    })

    it('getTableDetail 走 db-monitors/getTable 并传 {name}', async () => {
        hoisted.action.mockResolvedValue({name: 'users', columns: [], indexes: []})
        const res = await getTableDetail('users')
        expect(hoisted.action).toHaveBeenCalledWith('db-monitors', 'getTable', {name: 'users'})
        expect(res.name).toBe('users')
    })
})