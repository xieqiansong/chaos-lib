import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {svcRegistryApi} from './api'
import type {DataTableApiParams} from '@/components/dataTable/types'

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 10, search: {}, ...overrides}
}

describe('svcregistry api 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('fetch 走 service-registries/list 并归一化 ID / total', async () => {
        hoisted.action.mockResolvedValue({
            list: [{Id: 7, ServiceKey: 'gitea_http', UnifiedPort: 3000}],
            pagination: {total: 1},
        })
        const res = await svcRegistryApi.fetch(params({
            search: {ServiceKey: 'gitea'},
            sort: {field: 'ProviderNode', order: 'ascending'},
        }))
        expect(hoisted.action).toHaveBeenCalledWith('service-registries', 'list', {}, {
            page: 1,
            pageSize: 10,
            sort: 'provider_node',
            order: 'asc',
            like: {service_key: 'gitea'},
        })
        expect(res.rows[0].ID).toBe(7)
        expect(res.total).toBe(1)
    })

    it('create / update / remove 走标准 CRUD 动作', async () => {
        hoisted.action.mockResolvedValue({ID: 1})
        await svcRegistryApi.create({ServiceKey: 'mysql', UnifiedPort: 3306})
        expect(hoisted.action).toHaveBeenCalledWith('service-registries', 'create', {
            ServiceKey: 'mysql',
            UnifiedPort: 3306,
        })
        await svcRegistryApi.update(7, {Status: 0})
        expect(hoisted.action).toHaveBeenLastCalledWith('service-registries', 'update', {id: 7, Status: 0})
        await svcRegistryApi.remove(7)
        expect(hoisted.action).toHaveBeenLastCalledWith('service-registries', 'delete', {id: 7})
    })
})