<script setup lang="ts">
// 服务注册中心：权威数据源的 CRUD 管理界面。
// 每个条目定义 unified_port（统一端口）→ provider_node（跳板机视角的服务主机地址）→ internal_port（服务真实端口）。
// 暴露方式 local = 各节点本机 ssh -L；remote = 仅 exposure_node 在 SSH 服务器侧 ssh -R（监听 0.0.0.0）。
// 变更经后端 svcpush 自动广播，客户端 svcpull 按暴露方式自动建 SSH 端口转发。
import {computed} from 'vue'
import DataTable from '@/components/DataTable.vue'
import type {DataTableColumn, FormField} from '@/components/dataTable/types'
import {svcRegistryApi, type ServiceRegistry} from './api'

const categoryOptions = [
  {label: 'core - 核心业务/AI', value: 'core'},
  {label: 'tools - 工具/学习', value: 'tools'},
  {label: 'infra - 基础设施', value: 'infra'},
  {label: 'ops - 运维/远程管理', value: 'ops'},
  {label: 'reserved - 预留', value: 'reserved'},
]

const statusMeta: Record<number, {label: string; tag: string}> = {
  1: {label: '启用', tag: 'success'},
  0: {label: '停用', tag: 'info'},
}

const exposeModeMeta: Record<string, {label: string; tag: string}> = {
  local: {label: '本地 -L', tag: 'info'},
  remote: {label: 'SSH 侧 -R', tag: 'warning'},
}

const columns: DataTableColumn[] = [
  {field: 'ServiceKey', title: '服务标识', width: 140, searchable: true},
  {field: 'ServiceName', title: '服务名', width: 170, searchable: true},
  {field: 'UnifiedPort', title: '统一端口', width: 100, sortable: true, align: 'center'},
  {field: 'ProviderNode', title: '服务节点（地址）', width: 150, searchable: true},
  {field: 'ExposureNode', title: '暴露节点', width: 140,
    formatter: (row: ServiceRegistry) => row.ExposeMode === 'remote' ? (row.ExposureNode || '未填') : '-'},
  {field: 'InternalPort', title: '内部端口', width: 100, align: 'center'},
  {field: 'ExposeMode', title: '暴露方式', width: 100,
    formatter: (row: ServiceRegistry) => exposeModeMeta[row.ExposeMode]?.label || '本地 -L'},
  {field: 'Category', title: '分类', width: 90, searchable: true,
    search: {type: 'select', options: categoryOptions},
    formatter: (row: ServiceRegistry) => categoryOptions.find(o => o.value === row.Category)?.label.split(' - ')[0] || row.Category},
  {field: 'SecureLevel', title: '安全等级', width: 130},
  {field: 'Status', title: '状态', width: 80, align: 'center',
    formatter: (row: ServiceRegistry) => statusMeta[row.Status]?.label ?? '未知'},
  {field: 'GatewayHint', title: '网关提示', width: 90,
    formatter: (row: ServiceRegistry) => row.GatewayHint || '默认'},
  {field: 'Remarks', title: '备注', minWidth: 180, searchable: true},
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
</script>

<template>
  <div>
    <DataTable
        :columns="columns"
        :api="svcRegistryApi"
        :fields="fields"
        title="服务注册中心"
        row-key="ID"
        table-variant="boxed"
        :default-sort="{ field: 'ProviderNode', order: 'ascending' }"
    />
  </div>
</template>
