import {beforeEach, describe, expect, it, vi} from 'vitest'
import type {Plugin} from './types'

function makePlugin(id: string, dependencies: string[] = [], extra: Partial<Plugin> = {}): Plugin {
    return {
        meta: {id, name: id, version: '1.0.0', dependencies},
        ...extra,
    }
}

// registry 模块持有模块级 plugins 数组，每个用例重置模块拿到干净注册表。
async function loadRegistry() {
    vi.resetModules()
    return await import('./registry')
}

describe('插件注册表 registry', () => {
    beforeEach(() => {
        vi.resetModules()
    })

    it('空 id 或重复登记时抛错', async () => {
        const {registerPlugin} = await loadRegistry()
        expect(() => registerPlugin(makePlugin(''))).toThrow(/空 id/)
        registerPlugin(makePlugin('alpha'))
        expect(() => registerPlugin(makePlugin('alpha'))).toThrow(/重复登记/)
    })

    it('依赖缺失时抛错', async () => {
        const {registerPlugin, buildPlugins} = await loadRegistry()
        registerPlugin(makePlugin('alpha', ['missing']))
        expect(() => buildPlugins()).toThrow(/依赖未注册的插件 missing/)
    })

    it('循环依赖时抛错并列出涉及插件', async () => {
        const {registerPlugin, buildPlugins} = await loadRegistry()
        registerPlugin(makePlugin('alpha', ['beta']))
        registerPlugin(makePlugin('beta', ['alpha']))
        expect(() => buildPlugins()).toThrow(/循环依赖.*alpha/)
    })

    it('依赖优先于菜单顺序，同层按 MENU_PLUGIN_ORDER 排列', async () => {
        const {registerPlugin, buildPlugins} = await loadRegistry()
        // finance 在菜单序中靠后，但依赖 taskflow（菜单序最前）时仍排在 taskflow 之后
        registerPlugin(makePlugin('finance', ['taskflow']))
        registerPlugin(makePlugin('project'))
        registerPlugin(makePlugin('taskflow'))
        registerPlugin(makePlugin('not-in-menu'))
        expect(buildPlugins().map((p) => p.meta.id)).toEqual([
            'taskflow',
            'project',
            'finance',
            'not-in-menu',
        ])
    })

    it('disabled 插件被跳过', async () => {
        const {registerPlugin, buildPlugins} = await loadRegistry()
        registerPlugin(makePlugin('alpha', [], {meta: {id: 'alpha', name: 'alpha', version: '1', dependencies: [], disabled: true}}))
        registerPlugin(makePlugin('beta'))
        expect(buildPlugins().map((p) => p.meta.id)).toEqual(['beta'])
    })

    it('collectRoutes / collectIcons / installPlugins 聚合插件贡献', async () => {
        const {registerPlugin, collectRoutes, collectIcons, installPlugins} = await loadRegistry()
        const install = vi.fn()
        registerPlugin(makePlugin('alpha', [], {
            routes: [
                {path: '/alpha', name: 'alpha', component: () => import('./types'), meta: {title: 'Alpha', icon: 'Star'}},
                {path: '/alpha2', name: 'alpha2', component: () => import('./types'), meta: {title: 'Alpha2', icon: 'Star'}},
            ],
            install,
        }))
        registerPlugin(makePlugin('beta', [], {
            routes: [{path: '/beta', name: 'beta', component: () => import('./types'), meta: {title: 'Beta', icon: 'Moon'}}],
        }))
        expect(collectRoutes().map((r) => r.path)).toEqual(['/alpha', '/alpha2', '/beta'])
        expect(collectIcons()).toEqual(['Star', 'Moon'])
        const app = {} as Parameters<typeof installPlugins>[0]
        installPlugins(app)
        expect(install).toHaveBeenCalledWith(app)
    })
})