// Home 页纯函数：书签栏定位、搜索命中高亮（转义 HTML）、历史时间格式化。
import {format as formatDate, formatDistanceToNow} from 'date-fns'
import {zhCN} from 'date-fns/locale'
import type {BookmarkTreeNode} from '@/plugins/proxy/api'

/** 在书签树中定位「书签栏」节点（id "1"），兜底取第一个顶层容器 */
export function findBookmarksBar(tree: BookmarkTreeNode[]): BookmarkTreeNode | undefined {
    let nodes = tree || []
    if (nodes.length === 1 && nodes[0]?.children) nodes = nodes[0].children
    return nodes.find(n => n.id === '1') || nodes[0]
}

export function escapeHtml(s: string): string {
    return s
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
}

/** 顶部搜索命中高亮：仅做纯文本前缀匹配，并转义避免破坏 HTML */
export function highlightText(text: string, query: string): string {
    const safe = escapeHtml(text || '')
    if (!query) return safe
    const idx = (text || '').toLowerCase().indexOf(query)
    if (idx === -1) return safe
    return (
        escapeHtml(text.slice(0, idx)) +
        '<mark>' +
        escapeHtml(text.slice(idx, idx + query.length)) +
        '</mark>' +
        escapeHtml(text.slice(idx + query.length))
    )
}

/** 列表可见：相对时间（如「5 分钟前」） */
export function formatHistoryTime(t: number): string {
    return formatDistanceToNow(new Date(t), {addSuffix: true, locale: zhCN})
}

/** 完整时间（悬浮提示） */
export function fullHistoryTime(t: number): string {
    return formatDate(new Date(t), 'yyyy-MM-dd HH:mm:ss')
}