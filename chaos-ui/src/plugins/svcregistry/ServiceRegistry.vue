<script setup lang="ts">
// 服务注册中心（GitHub 条目列表）：每个条目定义 unified_port（统一端口）→ provider_node（跳板机视角的服务主机地址）
// → internal_port（服务真实端口）；主行展示服务名 / 标识 / 分类 / 状态，次行展示端口映射、暴露方式、安全等级与备注。
// 暴露方式 local = 各节点本机 ssh -L；remote = 仅 exposure_node 在 SSH 服务器侧 ssh -R（监听 0.0.0.0）。
// 变更经后端 svcpush 自动广播，客户端 svcpull 按暴露方式自动建 SSH 端口转发。
import {computed, ref} from 'vue'
import DataList from '@/components/DataList.vue'
import type {DataTableColumn, FormField} from '@/components/dataTable/types'
import {svcRegistryApi, type ServiceRegistry} from './api'

interface DataListRef {
  onSwitchChange: (row: unknown, field: string, next: boolean) => Promise<void>
}

const listRef = ref<DataListRef | null>(null)

const categoryOptions = [
  {label: 'core - 核心业务/AI', value: 'core'},
  {label: 'tools - 工具/学习', value: 'tools'},
  {label: 'infra - 基础设施', value: 'infra'},
  {label: 'ops - 运维/远程管理', value: 'ops'},
  {label: 'reserved - 预留', value: 'reserved'},
]

const exposeModeMeta: Record<string, {label: string; tag: string}> = {
  local: {label: '本地 -L', tag: 'info'},
  remote: {label: 'SSH 侧 -R', tag: 'warning'},
}

// 列表不渲染表头/列，这里只保留搜索与排序需要的字段配置（搜索项与原列一致）
const columns: DataTableColumn[] = [
  {field: 'ServiceKey', title: '服务标识', searchable: true, search: {placeholder: '搜索服务标识'}},
  {field: 'ServiceName', title: '服务名', searchable: true, search: {placeholder: '搜索服务名'}},
  {field: 'UnifiedPort', title: '统一端口', sortable: true},
  {field: 'ProviderNode', title: '服务节点', searchable: true, sortable: true, search: {placeholder: '搜索服务节点'}},
  {field: 'Category', title: '分类', searchable: true, search: {type: 'select', options: categoryOptions}},
  {field: 'Remarks', title: '备注', searchable: true, search: {placeholder: '搜索备注'}},
]

const fields = computed<FormField[]>(() => [
  {field: 'ServiceKey', title: '服务标识（唯一）', type: 'text', span: 12, required: true,
    placeholder: 'gitea_http, mysql, ubuntu_vm_ssh',
    validate: (v: unknown) => /^[a-zA-Z0-9_-]+$/.test(String(v ?? '')) ? null : '只允许字母、数字、下划线、连字符'},
  {field: 'ServiceName', title: '服务名', type: 'text', span: 12,
    placeholder: 'Gitea HTTP，留空自动取 ServiceKey'},
  {field: 'ProviderNode', title: '服务节点（跳板机视角地址）', type: 'text', span: 12, required: true,
    placeholder: '127.0.0.1 / win11_hp.lan / localhost'},
  {field: 'ExposeMode', title: '暴露方式', type: 'select', span: 12, defaultValue: 'local', required: true,
    options: [
      {label: '本地转发 -L（客户端本机）', value: 'local'},
      {label: '远程转发 -R（暴露节点在 SSH 服务器侧）', value: 'remote'},
    ]},
  {field: 'ExposureNode', title: '暴露节点（node_id）', type: 'text', span: 12,
    showIf: {field: 'ExposeMode', equals: 'remote'},
    placeholder: 'remote 必填，如 android-rongyao-x70 / win11_hp'},
  {field: 'UnifiedPort', title: '统一端口', type: 'number', span: 12, min: 1, max: 65535, required: true,
    placeholder: '客户端本机端口 / SSH 服务器侧端口'},
  {field: 'InternalPort', title: '服务内部端口', type: 'number', span: 12, min: 1, max: 65535, required: true,
    placeholder: '服务实际监听端口'},
  {field: 'Category', title: '分类', type: 'select', span: 12, defaultValue: 'core', required: true,
    options: categoryOptions},
  {field: 'SecureLevel', title: '安全等级', type: 'text', span: 12,
    placeholder: '安全·强密码 / 风险·无认证 / 风险·弱密码'},
  {field: 'Status', title: '状态', type: 'select', span: 12, defaultValue: 1, required: true,
    options: [
      {label: '启用', value: 1},
      {label: '停用', value: 0},
    ]},
  {field: 'GatewayHint', title: '网关提示（可选）', type: 'text', span: 12,
    placeholder: 'remote 模式按名称/主机匹配 SSH 连接，留空自动推断'},
  {field: 'Remarks', title: '备注', type: 'textarea', rows: 3, span: 24,
    placeholder: '用途、注意事项、默认密码提示等'},
])

function categoryLabel(row: ServiceRegistry): string {
  return categoryOptions.find(o => o.value === row.Category)?.label.split(' - ')[0] || row.Category
}

// 启停：Status 是数值 1/0，开关统一走自定义 handler 转成后端字段类型（DataList 负责提示与刷新）
function onStatusChange(row: ServiceRegistry, next: boolean) {
  return svcRegistryApi.update(row.ID, {Status: next ? 1 : 0})
}

function onStatusSwitch(row: ServiceRegistry, next: boolean) {
  return listRef.value?.onSwitchChange(row, 'Status', next)
}
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1 class="page-title">服务注册中心</h1>
        <p class="page-subtitle">统一端口 → 服务节点 → 内部端口的权威映射，变更自动广播并同步各节点转发规则</p>
      </div>
    </div>

    <DataList
        ref="listRef"
        :columns="columns"
        :api="svcRegistryApi"
        :fields="fields"
        title="服务"
        row-key="ID"
        persist-page-size="service-registry"
        :default-sort="{ field: 'ProviderNode', order: 'ascending' }"
        :default-filters-open="false"
        :switch-handler="onStatusChange"
    >
      <template #row="{ row }">
        <div class="gh-item-title-line">
          <span class="status-dot" :class="row.Status === 1 ? 'is-success' : 'is-muted'"></span>
          <span class="gh-item-name">{{ row.ServiceName || row.ServiceKey }}</span>
          <span class="gh-item-code font-mono">{{ row.ServiceKey }}</span>
          <el-tag size="small" effect="plain" type="info">{{ categoryLabel(row) }}</el-tag>
        </div>
        <div class="gh-item-meta">
          <span class="font-mono">{{ row.UnifiedPort }} → {{ row.ProviderNode }}:{{ row.InternalPort }}</span>
          <span>
            {{ exposeModeMeta[row.ExposeMode]?.label || '本地 -L' }}
            <template v-if="row.ExposeMode === 'remote'"> · {{ row.ExposureNode || '未填暴露节点' }}</template>
          </span>
          <span v-if="row.SecureLevel">{{ row.SecureLevel }}</span>
          <span v-if="row.GatewayHint">网关：{{ row.GatewayHint }}</span>
          <span v-if="row.Remarks" class="gh-item-desc">{{ row.Remarks }}</span>
        </div>
      </template>

      <template #actions="{ row }">
        <el-switch
            :model-value="row.Status === 1"
            size="small"
            @update:model-value="(v: boolean) => onStatusSwitch(row, v)"
        />
      </template>
    </DataList>
  </div>
</template>