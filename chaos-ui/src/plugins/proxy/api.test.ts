import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {
    getBookmarkTree,
    getBrowserHistories,
    getFrequentBookmarks,
    getHostname,
    searchBrowserHistories,
} from './api'

describe('proxy api 契约（书签 / 历史 / 主机信息）', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('getHostname / getBookmarkTree 动作', async () => {
        hoisted.action.mockResolvedValueOnce({hostname: 'h', username: 'u'})
        expect(await getHostname()).toEqual({hostname: 'h', username: 'u'})
        expect(hoisted.action).toHaveBeenLastCalledWith('proxy', 'hostname')

        hoisted.action.mockResolvedValueOnce([{id: '0', title: '根', isFolder: true}])
        expect(await getBookmarkTree()).toHaveLength(1)
        expect(hoisted.action).toHaveBeenLastCalledWith('proxy', 'bookmarks/getTree')
    })

    it('getBrowserHistories：默认取 200 条 / 指定条数，只取 list', async () => {
        hoisted.action.mockResolvedValue({list: [{ID: '1', Url: 'https://a'}], pagination: {total: 1}})
        expect(await getBrowserHistories()).toEqual([{ID: '1', Url: 'https://a'}])
        expect(hoisted.action).toHaveBeenLastCalledWith('proxy', 'browserHistories/list', {}, {page: 1, page_size: 200})

        await getBrowserHistories(20)
        expect(hoisted.action).toHaveBeenLastCalledWith('proxy', 'browserHistories/list', {}, {page: 1, page_size: 20})
    })

    it('searchBrowserHistories 带 search meta，空响应兜底空数组', async () => {
        hoisted.action.mockResolvedValueOnce({list: []})
        expect(await searchBrowserHistories('vue')).toEqual([])
        expect(hoisted.action).toHaveBeenLastCalledWith('proxy', 'browserHistories/list', {}, {
            page: 1, page_size: 200, search: 'vue',
        })
        hoisted.action.mockResolvedValueOnce(null)
        expect(await searchBrowserHistories('x')).toEqual([])
    })

    it('getFrequentBookmarks 分页参数 + 仅字符串 search 入 meta', async () => {
        const page = {list: [{id: 'b1', count: 3}], pagination: {page: 1, page_size: 20, total: 1, total_pages: 1}}
        hoisted.action.mockResolvedValue(page)
        const res = await getFrequentBookmarks(2, 15, 'git')
        expect(hoisted.action).toHaveBeenCalledWith('proxy', 'bookmarks/frequent', {}, {
            page: 2, page_size: 15, search: 'git',
        })
        expect(res.list[0].id).toBe('b1')
        await getFrequentBookmarks()
        expect(hoisted.action).toHaveBeenLastCalledWith('proxy', 'bookmarks/frequent', {}, {page: 1, page_size: 20})
    })
})