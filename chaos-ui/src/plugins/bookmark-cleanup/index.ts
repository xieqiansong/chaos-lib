// 书签整理插件：路由与菜单 meta；后端对应 internal/domain/proxy 的 /bookmarks/stale。
import {registerPlugin} from '../registry'
import type {Plugin} from '../types'

export const bookmarkCleanupPlugin: Plugin = {
    meta: {id: 'bookmark-cleanup', name: '书签整理', version: '0.1.0', dependencies: ['proxy']},
    routes: [
        {
            path: '/bookmarkCleanup',
            name: 'bookmarkCleanup',
            component: () => import('./BookmarkCleanup.vue'),
            meta: {title: '书签整理', icon: 'Collection'},
        },
    ],
}

registerPlugin(bookmarkCleanupPlugin)
