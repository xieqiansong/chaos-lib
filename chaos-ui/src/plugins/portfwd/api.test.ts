import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {portForwardApi} from './api'
import type {DataTableApiParams} from '@/components/dataTable/types'

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 10, search: {}, ...overrides}
}

describe('portfwd api 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('fetch 走 port-forwards/list 并归一化 ID / total', async () => {
        hoisted.action.mockResolvedValue({
            list: [{Id: 3, Name: 'web', Direction: 'local', Port: 8080, Running: true}],
            pagination: {total: 4},
        })
        const res = await portForwardApi.fetch(params({
            search: {Direction: 'local'},
            sort: {field: 'Port', order: 'descending'},
        }))
        expect(hoisted.action).toHaveBeenCalledWith('port-forwards', 'list', {}, {
            page: 1,
            pageSize: 10,
            sort: 'port',
            order: 'desc',
            like: {direction: 'local'},
        })
        expect(res.rows[0].ID).toBe(3)
        expect(res.rows[0].Running).toBe(true)
        expect(res.total).toBe(4)
    })

    it('setStatus 传 {id,status} 并返回更新后的 PortForward', async () => {
        hoisted.action.mockResolvedValue({ID: 3, Status: true, Running: true})
        const res = await portForwardApi.setStatus(3, true)
        expect(hoisted.action).toHaveBeenCalledWith('port-forwards', 'status', {id: 3, status: true})
        expect(res.Running).toBe(true)
    })

    it('create / update / remove 走标准 CRUD 动作', async () => {
        hoisted.action.mockResolvedValue({ID: 1})
        await portForwardApi.create({Name: 'web', Direction: 'local', Port: 8080})
        expect(hoisted.action).toHaveBeenCalledWith('port-forwards', 'create', {
            Name: 'web',
            Direction: 'local',
            Port: 8080,
        })
        await portForwardApi.update(3, {Remark: 'x'})
        expect(hoisted.action).toHaveBeenLastCalledWith('port-forwards', 'update', {id: 3, Remark: 'x'})
        await portForwardApi.remove(3)
        expect(hoisted.action).toHaveBeenLastCalledWith('port-forwards', 'delete', {id: 3})
    })
})