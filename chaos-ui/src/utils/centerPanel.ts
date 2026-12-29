import { ref } from 'vue'

// 中心面板：在应用主界面中间区域（而非独立弹窗）展示预览 / 复习内容。
// 由今日待办触发，App.vue 监听后在主区域叠加渲染。
export type CenterPanelType = 'preview' | 'review'

export interface CenterPanelState {
  type: CenterPanelType
  taskId: number
  taskName: string
}

export const centerPanel = ref<CenterPanelState | null>(null)

export function openCenterPanel(type: CenterPanelType, taskId: number, taskName: string) {
  centerPanel.value = { type, taskId, taskName }
}

export function closeCenterPanel() {
  centerPanel.value = null
}