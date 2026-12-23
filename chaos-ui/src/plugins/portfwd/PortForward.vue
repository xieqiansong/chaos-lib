<script setup lang="ts">
// 端口转发规则管理界面：配置驱动表格 + 内置 CRUD（参考 StandardData 基线）。
// 两张表拆为两个界面，本页只管「转发规则」；SSH 连接另见 SshConn.vue。
// 状态分两段：Status=用户期望（DB，开关控制），Running=实际运行（daemon/runtime 观察）。
import {computed, onMounted, ref} from 'vue'
import DataTable from '@/components/DataTable.vue'
import {useCrudAction} from '@/composables/useCrudAction'
import type {DataTableColumn, FormField} from '@/components/dataTable/types'
import {portForwardApi, type PortForward, type PortForwardDirection} from './api'
import {sshConnApi, type SshConnection} from '@/plugins/sshconn/api'

const tableRef = ref<InstanceType<typeof DataTable> | null>(null)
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

const directionMeta: Record<PortForwardDirection, {label: string; tag: string}> = {
  local: {label: '本地 -L', tag: 'info'},
  remote: {label: '远程 -R', tag: 'warning'},
  direct: {label: '直接转发', tag: 'success'},
}

const columns: DataTableColumn[] = [
  {field: 'Name', title: '名称', minWidth: 150, searchable: true},
  {field: 'Source', title: '来源', width: 100,
    formatter: (row: PortForward) => {
      const source = String(row.Source || '')
      if (source.startsWith('svcreg:')) return '自动·注册表'
      if (source === 'stun') return '自动·STUN'
      return '手动'
    }},
  {field: 'Direction', title: '方向', width: 110, searchable: true,
    search: {type: 'select', options: [
      {label: '本地 -L', value: 'local'},
      {label: '远程 -R', value: 'remote'},
      {label: '直接转发', value: 'direct'},
    ]},
    formatter: (row: PortForward) => directionMeta[row.Direction]?.label || row.Direction},
  {field: 'Port', title: '监听端口', width: 130,
    formatter: (row: PortForward) => `${row.Port}（${row.Direction === 'remote' ? '服务器侧' : '本机'}）`},
  {field: 'BindAddress', title: '监听地址', width: 130},
  {field: 'TargetHost', title: '目标', minWidth: 160, searchable: true,
    formatter: (row: PortForward) => `${row.TargetHost}:${row.TargetPort}`},
  {field: 'SshConnectionId', title: 'SSH 连接', width: 150,
    formatter: (row: PortForward) =>
      row.Direction === 'direct' ? '—' : (connNameById.value[row.SshConnectionId] || `#${row.SshConnectionId}`)},
  // 状态列：用 #Status 插槽同时渲染「期望开关」+「实际运行徽标」
  {field: 'Status', title: '状态', width: 110},
  {field: 'LastError', title: '最近错误', minWidth: 160,
    formatter: (row: PortForward) => row.LastError || '-'},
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

// 状态启停（#Status 自定义插槽不经过 DataTable 内置开关逻辑，这里显式走 useCrudAction）：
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
    <DataTable
        ref="tableRef"
        :columns="columns"
        :api="portForwardApi"
        :fields="fields"
        title="端口转发"
        row-key="ID"
        table-variant="boxed"
    >
      <!-- 状态列：期望开关 + 实际运行徽标 -->
      <template #Status="{ row }">
        <div class="pf-status-cell">
          <el-switch
            :model-value="row.Status"
            size="small"
            inline-prompt
            active-text="开"
            inactive-text="关"
            @update:model-value="(v: boolean) => onStatusChange(row, v)"
          />
          <el-tag
            v-if="row.Running"
            size="small"
            type="success"
            effect="light"
            class="pf-running-tag"
          >运行中</el-tag>
          <el-tag
            v-else-if="row.Status"
            size="small"
            type="warning"
            effect="plain"
            class="pf-running-tag"
          >待启动</el-tag>
          <el-tag
            v-else
            size="small"
            type="info"
            effect="plain"
            class="pf-running-tag"
          >未启动</el-tag>
        </div>
      </template>
    </DataTable>
  </div>
</template>

<style scoped>
.pf-status-cell {
  display: flex;
  flex-direction: row;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}
.pf-running-tag {
  font-size: var(--font-xs);
  height: 20px;
  padding: 0 6px;
}
</style>
