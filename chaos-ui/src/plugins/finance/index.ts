// finance 前端插件：路由与菜单 meta；后端 internal/domain/finance 已对应登记。
// 已实现：看板（月度收支 / 家底 / 下月账单）、明细（含账单导入）、余额核对、账户管理与物品资产；
// 收入 / 存款 / 债务等独立视图后续按插件内路由扩展。
import {registerPlugin} from '../registry'
import type {Plugin} from '../types'

export const financePlugin: Plugin = {
    meta: {id: 'finance', name: '家庭财务', version: '1.0.0', dependencies: []},
    routes: [
        {
            path: '/finance/dashboard',
            name: 'financeDashboard',
            component: () => import('./FinanceDashboard.vue'),
            meta: {title: '财务看板', icon: 'TrendCharts', group: '财务'},
        },
        {
            path: '/finance/transactions',
            name: 'financeTransactions',
            component: () => import('./FinanceTransactions.vue'),
            meta: {title: '交易明细', icon: 'Coin', group: '财务'},
        },
        {
            // 兼容旧链接：/finance 重定向到明细页。
            // 注意明细页不能直接挂在 /finance：导航的选中判断是「精确或子路径前缀匹配」，
            // 父路径挂在菜单上会与 /finance/dashboard、/finance/reconcile 等子路由同时高亮。
            path: '/finance',
            redirect: '/finance/transactions',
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
        {
            path: '/finance/assets',
            name: 'financeAssets',
            component: () => import('./FinanceAssets.vue'),
            meta: {title: '物品资产', icon: 'Box', group: '财务'},
        },
    ],
}

registerPlugin(financePlugin)