import { registerPlugin } from '../registry'
import type { Plugin } from '../types'

export const sysconfigPlugin: Plugin = {
  meta: { id: 'sysconfig', name: '系统配置', version: '0.1.0', dependencies: [] },
  routes: [
    {
      path: '/sysConfig',
      name: 'sysConfig',
      component: () => import('./SysConfig.vue'),
      meta: { title: '系统配置', icon: 'Setting' },
    },
  ],
}

registerPlugin(sysconfigPlugin)
