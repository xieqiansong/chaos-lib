import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({
    action: vi.fn(),
    sendCommand: vi.fn(),
}))

vi.mock('@/utils/request', () => ({action: hoisted.action}))
vi.mock('@/utils/extension', () => ({sendExtensionCommand: hoisted.sendCommand}))

import {
    archiveBookmark,
    deleteEmptyFolders,
    listEmptyFolders,
    staleBookmarkApi,
    testExtensionConnection,
    type StaleBookmark,
} from './api'

interface Node {
    id: string
    title?: string
    url?: string
    children?: Node[]
}

describe('bookmark-cleanup api 契约', () => {
    beforeEach(() => {
        hoisted.action.mockReset()
        hoisted.sendCommand.mockReset()
    })

    it('staleBookmarkApi.fetch 带设备 id / 天数 / 搜索 meta，并包装分页结构', async () => {
        hoisted.sendCommand.mockResolvedValue({deviceId: 'dev-1'})
        hoisted.action.mockResolvedValue({
            list: [{id: 'b1', title: '旧书签'}],
            pagination: {total: 5},
        })
        const fetchFn = staleBookmarkApi.fetch(90)
        const res = await fetchFn({page: 2, pageSize: 20, search: {title: '旧'}})
        expect(hoisted.sendCommand).toHaveBeenCalledWith({type: 'bookmarks:deviceId'})
        expect(hoisted.action).toHaveBeenCalledWith('proxy', 'bookmarks/stale', {}, {
            page: 2,
            page_size: 20,
            days: 90,
            device: 'dev-1',
            search: '旧',
        })
        expect(res).toEqual({rows: [{id: 'b1', title: '旧书签'}], total: 5})
    })

    it('archiveBookmark：已有归档/月份目录时直接移动并同步', async () => {
        const tree: Node[] = [{
            id: '0', children: [{
                id: '1', title: '书签栏', children: [{
                    id: '10', title: '归档', children: [{id: '11', title: '2026-12'}],
                }],
            }],
        }]
        hoisted.sendCommand.mockImplementation(async (cmd: {type: string}) => {
            if (cmd.type === 'bookmarks:getTree') return tree
            return undefined
        })
        const target = await archiveBookmark({id: 'b1', archiveFolder: '归档/2026-12'} as StaleBookmark, true)
        expect(target).toBe('归档/2026-12')
        expect(hoisted.sendCommand).toHaveBeenCalledWith({
            type: 'bookmarks:move', nodeId: 'b1', parentId: '11',
        })
        expect(hoisted.sendCommand).toHaveBeenCalledWith({type: 'bookmarks:sync'})
    })

    it('archiveBookmark：目录不存在时依次创建归档根与月份目录（建在书签栏下）', async () => {
        const base: Node[] = [{id: '0', children: [{id: '1', title: '书签栏', children: []}]}]
        const withRoot: Node[] = [{id: '0', children: [{id: '1', title: '书签栏', children: [{id: '10', title: '归档', children: []}]}]}]
        hoisted.sendCommand
            .mockResolvedValueOnce(base)
            .mockResolvedValueOnce({id: '10', title: '归档', children: []})
            .mockResolvedValueOnce(withRoot)
            .mockResolvedValueOnce({id: '20', title: '2026-12', children: []})
            .mockResolvedValueOnce(undefined) // move
            .mockResolvedValueOnce(undefined) // sync

        const target = await archiveBookmark({id: 'b1', archiveFolder: '归档/2026-12'} as StaleBookmark, false)
        expect(target).toBe('归档/2026-12')
        const calls = hoisted.sendCommand.mock.calls.map((c) => c[0])
        expect(calls[1]).toEqual({type: 'bookmarks:create', parentId: '1', title: '归档'})
        expect(calls[3]).toEqual({type: 'bookmarks:create', parentId: '10', title: '2026-12'})
        expect(calls[4]).toEqual({type: 'bookmarks:move', nodeId: 'b1', parentId: '20'})
        expect(calls.find((c) => c.type === 'bookmarks:sync')).toBeUndefined()
    })

    it('listEmptyFolders：列出最上层空文件夹，跳过内置目录并统计子树节点数', async () => {
        const tree: Node[] = [{
            id: '0', title: '根', children: [
                {
                    id: '1', title: '书签栏', children: [
                        {id: 'e1', title: '空目录', children: [{id: 'e2', title: '空子目录'}]},
                        {id: 'f1', title: '有书签', children: [{id: 'b1', title: 'x', url: 'https://x'}]},
                    ],
                },
            ],
        }]
        hoisted.sendCommand.mockResolvedValue(tree)
        const options = await listEmptyFolders()
        expect(options).toEqual([{id: 'e1', label: '　　空目录', childCount: 1}])
    })

    it('deleteEmptyFolders：内置目录不可删，失败项汇总抛出并照常 sync', async () => {
        hoisted.sendCommand.mockImplementation(async (cmd: {type: string; nodeId?: string}) => {
            if (cmd.type === 'bookmarks:remove' && cmd.nodeId === 'b') throw new Error('boom')
            return undefined
        })
        await expect(deleteEmptyFolders(['1', 'a', 'b'])).rejects.toThrow('1 个已删除，2 个失败：1: 内置文件夹不可删除')
        expect(hoisted.sendCommand).toHaveBeenCalledWith({type: 'bookmarks:remove', nodeId: 'a', isFolder: true})
        expect(hoisted.sendCommand).toHaveBeenCalledWith({type: 'bookmarks:sync'})
    })

    it('testExtensionConnection 递归统计节点数', async () => {
        hoisted.sendCommand.mockResolvedValue([{id: '0', children: [{id: '1'}, {id: '2', children: [{id: '3'}]}]}])
        expect(await testExtensionConnection()).toBe(4)
    })
})