// finance 前端插件：路由与菜单 meta；后端 internal/domain/finance 已对应登记。
// 当前仅实现「明细」页（账单导入合并在该页）；看板 / 账户 / 核对等视图后续按插件内路由扩展。
import {registerPlugin} from '../registry'
import type {Plugin} from '../types'

export const financePlugin: Plugin = {
    meta: {id: 'finance', name: '家庭财务', version: '1.0.0', dependencies: []},
    routes: [
        {
            path: '/finance',
            name: 'finance',
            component: () => import('./FinanceTransactions.vue'),
            meta: {title: '家庭财务', icon: 'Coin', group: '财务'},
        },
    ],
}

registerPlugin(financePlugin)