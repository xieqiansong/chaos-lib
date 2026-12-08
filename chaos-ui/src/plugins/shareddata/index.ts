// shareddata 前端插件：路由与菜单 meta；后端 internal/platform/shareddata/plugin.go 已对应登记。
import {registerPlugin} from '../registry'
import type {Plugin} from '../types'

export const shareddataPlugin: Plugin = {
    meta: {id: 'shareddata', name: '数据共享', version: '0.1.0', dependencies: []},
    routes: [
        {
            path: '/shareddata',
            name: 'shareddata',
            component: () => import('./ShareddataSync.vue'),
            meta: {title: '数据共享', icon: 'Share'},
        },
    ],
}

registerPlugin(shareddataPlugin)
