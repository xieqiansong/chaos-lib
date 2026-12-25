// finance 前端插件：路由与菜单 meta；后端 internal/domain/finance 已对应登记。
// 已实现：明细（含账单导入）、余额核对与账户管理；看板 / 收入等视图后续按插件内路由扩展。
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
        {
            path: '/finance/reconcile',
            name: 'financeReconcile',
            component: () => import('./FinanceReconcile.vue'),
            meta: {title: '余额核对', icon: 'Wallet', group: '财务'},
        },
        {
            path: '/finance/accounts',
            name: 'financeAccounts',
            component: () => import('./FinanceAccounts.vue'),
            meta: {title: '账户管理', icon: 'CreditCard', group: '财务'},
        },
    ],
}

registerPlugin(financePlugin)