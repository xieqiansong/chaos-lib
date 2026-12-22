import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {shareddataApi} from './api'
import type {DataTableApiParams} from '@/components/dataTable/types'

const params: DataTableApiParams = {page: 1, pageSize: 10, search: {}}

describe('shareddata api 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('fetch 包装 listLatest 为 DataTable 的 {rows,total}', async () => {
        hoisted.action.mockResolvedValue([
            {ID: 1, Topic: 'broadcast', Provider: 'redis', IsSelf: true},
            {ID: 2, Topic: 'broadcast', Provider: 'mqtt', IsSelf: false},
        ])
        const res = await shareddataApi.fetch(params)
        expect(hoisted.action).toHaveBeenCalledWith('shareddata', 'listLatest', {Prefix: ''})
        expect(res).toEqual({
            rows: [
                {ID: 1, Topic: 'broadcast', Provider: 'redis', IsSelf: true},
                {ID: 2, Topic: 'broadcast', Provider: 'mqtt', IsSelf: false},
            ],
            total: 2,
        })
    })

    it('broadcast / listLatest(prefix) / deleteTopic 负载契约', async () => {
        hoisted.action.mockResolvedValue({ID: 1})
        await shareddataApi.broadcast('alerts', 'hello')
        expect(hoisted.action).toHaveBeenLastCalledWith('shareddata', 'broadcast', {Topic: 'alerts', Payload: 'hello'})

        hoisted.action.mockResolvedValue([])
        await shareddataApi.listLatest('alert')
        expect(hoisted.action).toHaveBeenLastCalledWith('shareddata', 'listLatest', {Prefix: 'alert'})

        hoisted.action.mockResolvedValue({Topic: 'alerts', Deleted: 3})
        const del = await shareddataApi.deleteTopic('alerts')
        expect(hoisted.action).toHaveBeenLastCalledWith('shareddata', 'deleteTopic', {Topic: 'alerts'})
        expect(del.Deleted).toBe(3)
    })

    it('status 透传 AbortSignal 以便轮询/卸载取消', async () => {
        hoisted.action.mockResolvedValue({enabled: true, node_id: 'n1', providers: {}})
        const controller = new AbortController()
        const res = await shareddataApi.status(controller.signal)
        expect(hoisted.action).toHaveBeenCalledWith('shareddata', 'status', {}, undefined, {signal: controller.signal})
        expect(res.enabled).toBe(true)
    })
})