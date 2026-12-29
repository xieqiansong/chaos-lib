// taskflow 前端插件：新任务管理（今日待办 / 任务 / 统计），与旧 taskplan 平行。
// 视图由后端类型元数据驱动渲染（工作流 / 完成载荷 / 排期参数），新增任务类型前端零改动。
import {registerPlugin} from '../registry'
import type {Plugin} from '../types'

export const taskflowPlugin: Plugin = {
  meta: {
    id: 'taskflow',
    name: '任务流',
    version: '1.0.0',
    dependencies: [],
  },
  routes: [
    {
      path: '/taskflow/today',
      name: 'taskflowToday',
      component: () => import('./TodayView.vue'),
      meta: {title: '今日待办', icon: 'Sunny'},
    },
    {
      path: '/taskflow/tasks',
      name: 'taskflowTasks',
      component: () => import('./TasksView.vue'),
      meta: {title: '任务', icon: 'Tickets'},
    },
    {
      path: '/taskflow/stats',
      name: 'taskflowStats',
      component: () => import('./StatsView.vue'),
      meta: {title: '任务统计', icon: 'TrendCharts'},
    },
    {
      path: '/taskflow',
      redirect: '/taskflow/today',
      meta: {hidden: true},
    },
    // 兼容旧 taskplan 地址（旧前端已下线）
    {path: '/taskPlan', redirect: '/taskflow/tasks', meta: {hidden: true}},
    {path: '/pendingTask', redirect: '/taskflow/today', meta: {hidden: true}},
    {path: '/task', redirect: '/taskflow/tasks', meta: {hidden: true}},
  ],
}

registerPlugin(taskflowPlugin)