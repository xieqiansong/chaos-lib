// ECharts 按需注册模块：仅由图表组件按需导入（路由懒加载时一并加载），
// 避免能力注册被 main.ts 静态引用而拖进首屏。
// 目前看板只用折线图（line）与直方图（bar）；新增图表类型时在此补充注册。
import {use} from 'echarts/core'
import {CanvasRenderer} from 'echarts/renderers'
import {BarChart, LineChart} from 'echarts/charts'
import {GridComponent, TooltipComponent} from 'echarts/components'

export function registerEchartsModules(): void {
    use([
        CanvasRenderer,
        LineChart,
        BarChart,
        TooltipComponent,
        GridComponent,
    ])
}

registerEchartsModules()