import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {projectApi} from './api'
import {buildProjectQuery} from './projectQuery'
import type {DataTableApiParams} from '@/components/dataTable/types'

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 10, search: {}, ...overrides}
}

describe('project api + query 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('buildProjectQuery 拼分页 / 组过滤 / snake_case 搜索条件', () => {
        expect(buildProjectQuery(params({
            page: 2,
            pageSize: 20,
            search: {Name: 'demo', AbsolutePath: ''},
        }), 5)).toEqual({
            page: 2,
            pageSize: 20,
            groupId: 5,
            name: 'demo',
        })
    })

    it('listProjects 走 projects/list，兼容 list/items/rows 三种历史响应形状', async () => {
        hoisted.action.mockResolvedValueOnce({list: [{ID: 1, Name: 'a'}], pagination: {total: 1}})
        expect(await projectApi.listProjects(buildProjectQuery(params(), 5))).toEqual({
            list: [{ID: 1, Name: 'a'}],
            pagination: {total: 1},
        })
        expect(hoisted.action).toHaveBeenCalledWith('projects', 'list', {}, {page: 1, pageSize: 10, groupId: 5})

        hoisted.action.mockResolvedValueOnce({items: [{ID: 2}], total: 9})
        expect((await projectApi.listProjects(buildProjectQuery(params(), 5))).total).toBe(9)
    })

    it('move / access / claim 动作与负载', async () => {
        hoisted.action.mockResolvedValue(undefined)
        await projectApi.move(3, 7, 'sub/proj')
        expect(hoisted.action).toHaveBeenLastCalledWith('projects', 'move', {
            id: 3, TargetGroupID: 7, TargetRelativePath: 'sub/proj',
        })
        await projectApi.access(3)
        expect(hoisted.action).toHaveBeenLastCalledWith('projects', 'access', {id: 3})

        hoisted.action.mockResolvedValue({ID: 9})
        await projectApi.claim({GroupID: 7, Name: 'demo', AbsolutePath: '/code/demo', RelativePath: 'demo'})
        expect(hoisted.action).toHaveBeenLastCalledWith('projects', 'create', {
            GroupID: 7, Name: 'demo', AbsolutePath: '/code/demo', RelativePath: 'demo',
        })
    })

    it('标准 CRUD update/remove 走 projects 资源', async () => {
        hoisted.action.mockResolvedValue({ID: 3})
        await projectApi.update(3, {Name: 'new', GitURL: null})
        expect(hoisted.action).toHaveBeenLastCalledWith('projects', 'update', {
            id: 3, Name: 'new', GitURL: null,
        })
        await projectApi.remove(3)
        expect(hoisted.action).toHaveBeenLastCalledWith('projects', 'delete', {id: 3})
    })
})