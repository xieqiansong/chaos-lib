import {describe, expect, it} from 'vitest'
import '@/plugins'
import {collectIcons} from '@/plugins/registry'
import {ROUTE_ICONS} from './icons'

describe('ROUTE_ICONS 路由图标显式注册表', () => {
    it('所有插件路由声明的 meta.icon 都已在 ROUTE_ICONS 中显式注册', () => {
        const missing = collectIcons().filter((name) => !(name in ROUTE_ICONS))
        expect(missing).toEqual([])
    })

    it('应用级路由用到的图标（首页/测试/看板）也已注册', () => {
        for (const name of ['HomeFilled', 'MagicStick', 'Monitor']) {
            expect(ROUTE_ICONS[name]).toBeDefined()
        }
    })
})