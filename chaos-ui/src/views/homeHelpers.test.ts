import {describe, expect, it} from 'vitest'
import type {BookmarkTreeNode} from '@/plugins/proxy/api'
import {escapeHtml, findBookmarksBar, highlightText} from './homeHelpers'

function node(id: string, extra: Partial<BookmarkTreeNode> = {}): BookmarkTreeNode {
    return {id, title: id, isFolder: true, sortIndex: 0, dateAdded: 0, ...extra}
}

describe('homeHelpers', () => {
    it('findBookmarksBar：命中 id=1 的书签栏；单顶层容器时深入其 children', () => {
        const tree = [node('0', {children: [node('2'), node('1', {children: [node('b1')]})]})]
        expect(findBookmarksBar(tree)?.id).toBe('1')
        // 顶层只有虚拟根时，取虚拟根的 children，再兜底第一个
        const onlyRootChild = [node('0', {children: [node('x')]})]
        expect(findBookmarksBar(onlyRootChild)?.id).toBe('x')
        // 无 tree 返回 undefined
        expect(findBookmarksBar([])).toBeUndefined()
    })

    it('highlightText 转义 HTML 并只高亮首个命中（代码/搜索词不注入标签）', () => {
        expect(highlightText('a<b>c', '')).toBe('a&lt;b&gt;c')
        const html = highlightText('Vue Guide', 'vue')
        expect(html).toBe('<mark>Vue</mark> Guide')
        expect(highlightText('<img src=x>', '<img')).toBe('<mark>&lt;img</mark> src=x&gt;')
        expect(highlightText('abc', 'zzz')).toBe('abc')
    })

    it('escapeHtml 转义 & < > "', () => {
        expect(escapeHtml('a & "b" <c>')).toBe('a &amp; &quot;b&quot; &lt;c&gt;')
    })
})