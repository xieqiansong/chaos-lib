<script setup lang="ts">
// 端口转发规则管理界面（GitHub 条目列表）：一行一条转发规则，主标题显示名称 / 方向 / 运行态，
// 次要信息显示监听地址 → 目标、SSH 连接、来源与最近错误；开关控制期望状态并同步实际运行态。
// 状态分两段：Status=用户期望（DB，开关控制），Running=实际运行（daemon/runtime 观察）。
import {computed, onMounted, ref} from 'vue'
import DataList from '@/components/DataList.vue'
import {useCrudAction} from '@/composables/useCrudAction'
import type {DataTableColumn, FormField} from '@/components/dataTable/types'
import {portForwardApi, type PortForward, type PortForwardDirection} from './api'
import {sshConnApi, type SshConnection} from '@/plugins/sshconn/api'

interface DataListRef {
  refresh: () => void
}

const tableRef = ref<DataListRef | null>(null)
const {run} = useCrudAction()

// 关联 SSH 连接列表：用于表单下拉与列表展示
const sshConns = ref<SshConnection[]>([])
const connNameById = computed(() => {
  const m: Record<number, string> = {}
  for (const c of sshConns.value) m[c.ID] = c.Name
  return m
})
const connOptions = computed(() =>
  sshConns.value.map(c => ({
    label: `${c.Name}（${c.Username}@${c.Host}:${c.Port}）`,
    value: c.ID,
  })),
)

onMounted(async () => {
  try {
    const res = await sshConnApi.fetch({page: 1, pageSize: 1000, search: {}, sort: undefined})
    sshConns.value = res.rows
  } catch {
    /* 连接列表加载失败不影响转发规则页本身 */
  }
})

const directionMeta: Record<PortForwardDirection, {label: string; tag: 'info' | 'warning' | 'success'}> = {
  local: {label: '本地 -L', tag: 'info'},
  remote: {label: '远程 -R', tag: 'warning'},
  direct: {label: '直接转发', tag: 'success'},
}

// 列表只渲染搜索需要的字段配置（Name / Direction / TargetHost 与原搜索项一致）
const columns: DataTableColumn[] = [
  {field: 'Name', title: '名称', searchable: true, search: {placeholder: '搜索规则名称'}},
  {field: 'Direction', title: '方向', searchable: true, search: {
    type: 'select',
    options: [
      {label: '本地 -L', value: 'local'},
      {label: '远程 -R', value: 'remote'},
      {label: '直接转发', value: 'direct'},
    ],
  }},
  {field: 'TargetHost', title: '目标', searchable: true, search: {placeholder: '搜索目标主机'}},
]

// 表单字段：SshConnectionId 仅非 direct 时显示，选项来自关联连接列表（随加载结果更新）
const fields = computed<FormField[]>(() => [
  {field: 'Name', title: '名称', type: 'text', span: 12, placeholder: '留空自动生成'},
  {field: 'Direction', title: '转发方向', type: 'select', span: 12, required: true, defaultValue: 'local',
    options: [
      {label: '本地转发 -L', value: 'local'},
      {label: '远程转发 -R', value: 'remote'},
      {label: '直接转发', value: 'direct'},
    ]},
  {field: 'Port', title: '监听端口', type: 'number', span: 12, min: 1, required: true},
  {field: 'BindAddress', title: '监听地址', type: 'text', span: 12, placeholder: '留空按方向取默认'},
  {field: 'SshConnectionId', title: 'SSH 连接', type: 'select', span: 12, defaultValue: 0,
    options: connOptions.value, placeholder: '请选择',
    showIf: {field: 'Direction', notEquals: 'direct'}},
  {field: 'TargetHost', title: '目标主机', type: 'text', span: 12, required: true, placeholder: '由本机/服务器侧解析，如 127.0.0.1'},
  {field: 'TargetPort', title: '目标端口', type: 'number', span: 12, min: 1, required: true},
  {field: 'SortOrder', title: '排序值', type: 'number', span: 12, min: 0, defaultValue: 0,
    placeholder: '自愈恢复时按升序，值越小越优先'},
  {field: 'Remark', title: '备注', type: 'textarea', rows: 2, placeholder: '可选'},
])

function directionLabel(row: PortForward): string {
  return directionMeta[row.Direction]?.label || row.Direction
}

function sourceLabel(row: PortForward): string {
  const source = String(row.Source || '')
  if (source.startsWith('svcreg:')) return '自动·注册表'
  if (source === 'stun') return '自动·STUN'
  return '手动'
}

function bindAddr(row: PortForward): string {
  if (row.BindAddress) return row.BindAddress
  return row.Direction === 'remote' ? '0.0.0.0' : '127.0.0.1'
}

// 运行态：Running=实际运行（绿），Status 开但未运行=待启动（黄），否则未启动（灰）
function runningLabel(row: PortForward): string {
  if (row.Running) return '运行中'
  if (row.Status) return '待启动'
  return '未启动'
}

function runningDotClass(row: PortForward): string {
  if (row.Running) return 'is-success'
  if (row.Status) return 'is-warning'
  return 'is-muted'
}

// 状态启停（#actions 里的开关不经过内置开关逻辑，这里显式走 useCrudAction）：
// 确认 → 请求 → 提示 → 刷新，后端会同步 daemon 的实际运行结果，刷新后拿到新的 Running 状态。
function onStatusChange(row: PortForward, next: boolean) {
  return run(() => portForwardApi.setStatus(row.ID, next), {
    success: '状态已更新',
    error: '更新状态失败',
    onDone: () => tableRef.value?.refresh(),
  })
}
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1 class="page-title">端口转发</h1>
        <p class="page-subtitle">本地（-L）/ 远程（-R）/ 直连（纯 TCP）转发规则，开关控制期望状态并同步运行态</p>
      </div>
    </div>

    <DataList
        ref="tableRef"
        :columns="columns"
        :api="portForwardApi"
        :fields="fields"
        title="端口转发"
        row-key="ID"
    >
      <template #row="{ row }">
        <div class="gh-item-title-line">
          <span class="gh-item-name">{{ row.Name }}</span>
          <el-tag size="small" :type="directionMeta[row.Direction]?.tag || 'info'" effect="plain">
            {{ directionLabel(row) }}
          </el-tag>
          <span class="gh-status">
            <span class="status-dot" :class="runningDotClass(row)"></span>{{ runningLabel(row) }}
          </span>
        </div>
        <div class="gh-item-meta">
          <span class="font-mono">{{ bindAddr(row) }}:{{ row.Port }} → {{ row.TargetHost }}:{{ row.TargetPort }}</span>
          <span v-if="row.Direction !== 'direct'">
            SSH：{{ connNameById[row.SshConnectionId] || `#${row.SshConnectionId}` }}
          </span>
          <span>来源：{{ sourceLabel(row) }}</span>
          <span v-if="row.LastError" class="gh-item-error">错误：{{ row.LastError }}</span>
        </div>
      </template>

      <template #actions="{ row }">
        <el-switch
            :model-value="row.Status"
            size="small"
            inline-prompt
            active-text="开"
            inactive-text="关"
            @update:model-value="(v: boolean) => onStatusChange(row, v)"
        />
      </template>
    </DataList>
  </div>
</template>