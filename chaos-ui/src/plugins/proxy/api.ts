// proxy 插件接口门户：主机信息、浏览器历史、书签树/常用书签（后端 internal/domain/proxy，POST /api/v1/proxy/*）。
// Home 页、main.ts 与书签菜单共用的书签/历史契约集中在此；proxy 页面本身为只读占位。
import {action} from '@/utils/request'
import type {PageResult} from '@/api/types'

export interface HostnameInfo {
    hostname: string
    username: string
}

export interface BrowserHistoryItem {
    ID: string
    LastVisitTime: number
    Title: string
    TypeCount: number
    Url: string
    VisitCount: number
}

export interface FrequentBookmarkItem {
    id: string
    title: string
    url: string
    /** 关联的历史访问次数 */
    count: number
    /** 关联的历史最近访问时间（Chrome 微秒时间戳） */
    last: number
}

export interface BookmarkTreeNode {
    id: string
    parentId?: string
    title: string
    url?: string
    isFolder: boolean
    sortIndex: number
    dateAdded: number
    children?: BookmarkTreeNode[]
}

/** 主机信息（main.ts 标签标题用） */
export function getHostname(): Promise<HostnameInfo> {
    return action<HostnameInfo>('proxy', 'hostname')
}

/** 拉取浏览器历史；pageSize 控制返回条数（后端按 last_visit_time DESC 排序）。
 *  后端遵循统一分页规范返回 { list, pagination }，此处仅取出 list。 */
export async function getBrowserHistories(pageSize?: number): Promise<BrowserHistoryItem[]> {
    const meta: {page: number; page_size: number} = {
        page: 1,
        page_size: pageSize && pageSize > 0 ? pageSize : 200,
    }
    const res = await action<PageResult<BrowserHistoryItem>>('proxy', 'browserHistories/list', {}, meta)
    return res?.list ?? []
}

/** 按关键词全文搜索浏览器历史（标题 / URL），取较大分页近似全部命中。 */
export async function searchBrowserHistories(q: string): Promise<BrowserHistoryItem[]> {
    const res = await action<PageResult<BrowserHistoryItem>>(
        'proxy', 'browserHistories/list', {}, {page: 1, page_size: 200, search: q},
    )
    return res?.list ?? []
}

/** 拉取「常用书签」：按访问频率降序分页（默认前 20 条）；search 可选，按标题/URL 模糊匹配。 */
export function getFrequentBookmarks(
    page = 1,
    pageSize = 20,
    search?: string,
): Promise<PageResult<FrequentBookmarkItem>> {
    const meta: {page: number; page_size: number; search?: string} = {page, page_size: pageSize}
    if (search && typeof search === 'string') {
        meta.search = search
    }
    return action<PageResult<FrequentBookmarkItem>>('proxy', 'bookmarks/frequent', {}, meta)
}

/** 从后端数据库拉取完整书签树（嵌套结构）。 */
export function getBookmarkTree(): Promise<BookmarkTreeNode[]> {
    return action<BookmarkTreeNode[]>('proxy', 'bookmarks/getTree')
}