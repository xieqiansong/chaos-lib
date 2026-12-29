// ECharts 按需注册模块：仅由图表组件按需导入（路由懒加载时一并加载），
// 避免能力注册被 main.ts 静态引用而拖进首屏。
// 目前看板（任务）用折线图（line）与直方图（bar），财务看板新增饼图（pie）与图例；
// 新增图表类型时在此补充注册。
import {use} from 'echarts/core'
import {CanvasRenderer} from 'echarts/renderers'
import {BarChart, LineChart, PieChart} from 'echarts/charts'
import {GridComponent, LegendComponent, TooltipComponent} from 'echarts/components'

export function registerEchartsModules(): void {
    use([
        CanvasRenderer,
        LineChart,
        BarChart,
        PieChart,
        TooltipComponent,
        GridComponent,
        LegendComponent,
    ])
}

registerEchartsModules()