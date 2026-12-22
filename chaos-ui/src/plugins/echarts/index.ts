// echarts 能力型插件声明：不贡献路由，仅保留插件登记形态。
// 按需模块注册已移到 ./register.ts，由图表组件在自身懒加载 chunk 内导入；
// 这里不再静态/异步导入 echarts，避免主包预加载 echarts 分块。
import {registerPlugin} from '../registry'
import type {Plugin} from '../types'

export const echartsPlugin: Plugin = {
    meta: {
        id: 'echarts',
        name: 'ECharts 按需注册',
        version: '1.0.0',
        dependencies: [],
    },
    routes: [],
}

// 自注册
registerPlugin(echartsPlugin)