// 服务注册中心前端插件：与后端 domain/svcregistry/plugin.go 对应。
// 服务的权威数据源，供管理员录入/维护所有服务的 unified port → provider node 映射。
// 客户端（非权威节点）同样会展示，方便只读查看。
import { registerPlugin } from '../registry'
import type { Plugin } from '../types'

export const svcregistryPlugin: Plugin = {
  meta: {
    id: 'svcregistry',
    name: '服务注册中心',
    version: '1.0.0',
    dependencies: [],
  },
  routes: [
    {
      path: '/svcRegistry',
      name: 'svcRegistry',
      component: () => import('./ServiceRegistry.vue'),
      meta: { title: '服务注册中心', icon: 'Share' },
    },
  ],
}

registerPlugin(svcregistryPlugin)
