// 类型元数据缓存：后端注册表是唯一可信源，前端不硬编码任何 kind / 工作流 / 载荷字段。
import {computed, ref} from 'vue'
import {taskflowApi, type TaskTypeMeta} from './api'

let cache: TaskTypeMeta[] | null = null
let loading: Promise<TaskTypeMeta[]> | null = null

function loadTypes(): Promise<TaskTypeMeta[]> {
  if (cache) return Promise.resolve(cache)
  if (!loading) {
    loading = taskflowApi.types().then((rows) => {
      cache = Array.isArray(rows) ? rows : []
      return cache
    }).finally(() => {
      loading = null
    })
  }
  return loading
}

export function useTaskTypes() {
  const types = ref<TaskTypeMeta[]>(cache ?? [])
  loadTypes().then((rows) => {
    types.value = rows
  })

  const byKind = computed(() => {
    const map: Record<string, TaskTypeMeta> = {}
    for (const t of types.value) map[t.kind] = t
    return map
  })

  function kindName(kind: string): string {
    return byKind.value[kind]?.name || kind
  }

  function workflowLabel(kind: string, state: string): string {
    const wf = byKind.value[kind]?.workflow
    if (!wf || !state) return ''
    return wf.states.find((s) => s.key === state)?.label || state
  }

  function nextStates(kind: string, current: string): {key: string; label: string}[] {
    const wf = byKind.value[kind]?.workflow
    if (!wf) return []
    const from = current || wf.initial
    return (wf.transitions[from] || [])
      .map((key) => ({key, label: wf.states.find((s) => s.key === key)?.label || key}))
  }

  return {types, byKind, kindName, workflowLabel, nextStates}
}

// 排期策略 / 优先级 / 实例状态的展示映射（与后端枚举一致）
export const STRATEGY_LABEL: Record<string, string> = {
  manual: '一次性',
  cron: '周期',
  interval: '固定间隔',
  fsrs: '记忆算法',
}

export const PRIORITY_OPTIONS = [
  {value: 'P0', label: 'P0 紧急'},
  {value: 'P1', label: 'P1 高'},
  {value: 'P2', label: 'P2 中'},
  {value: 'P3', label: 'P3 低'},
]

export const TASK_STATUS_MAP: Record<string, {text: string; type: 'success' | 'warning' | 'info' | 'danger' | 'primary'}> = {
  created: {text: '未开启', type: 'info'},
  active: {text: '活跃', type: 'primary'},
  paused: {text: '已暂停', type: 'warning'},
  completed: {text: '已完成', type: 'success'},
  cancelled: {text: '已取消', type: 'info'},
}

export const OCC_STATUS_MAP: Record<string, {text: string; type: 'success' | 'warning' | 'info' | 'danger' | 'primary'}> = {
  scheduled: {text: '待做', type: 'primary'},
  in_progress: {text: '进行中', type: 'warning'},
  done: {text: '已完成', type: 'success'},
  cancelled: {text: '已取消', type: 'info'},
  skipped: {text: '已跳过', type: 'info'},
}