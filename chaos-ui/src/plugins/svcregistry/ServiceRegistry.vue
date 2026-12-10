<script setup lang="ts">
// 服务注册中心：权威数据源的 CRUD 管理界面。
// 每个条目定义 unified_port（本机统一端口）→ provider_node（服务所在节点）→ internal_port（服务真实端口）。
// 变更经后端 svcpush 自动广播，所有客户端 svcpull 自动建 SSH 端口转发。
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

const columns: DataTableColumn[] = [
  {field: 'ServiceKey', title: '服务标识', width: 140, searchable: true},
  {field: 'ServiceName', title: '服务名', width: 170, searchable: true},
  {field: 'UnifiedPort', title: '统一端口', width: 160, sortable: true,
    formatter: (row: any) => `127.0.0.1:${row.UnifiedPort}`},
  {field: 'ProviderNode', title: '服务节点', width: 150, searchable: true},
  {field: 'InternalPort', title: '内部端口', width: 100, align: 'center'},
  {field: 'Category', title: '分类', width: 90, searchable: true,
    search: {type: 'select', options: categoryOptions},
    formatter: (row: any) => categoryOptions.find(o => o.value === row.Category)?.label.split(' - ')[0] || row.Category},
  {field: 'SecureLevel', title: '安全等级', width: 130},
  {field: 'Status', title: '状态', width: 80, align: 'center',
    formatter: (row: any) => statusMeta[row.Status as number]?.label ?? '未知'},
  {field: 'GatewayHint', title: '跳板提示', width: 90,
    formatter: (row: any) => row.GatewayHint || '默认'},
  {field: 'Remarks', title: '备注', minWidth: 180, searchable: true},
]

const fields = computed<FormField[]>(() => [
  {field: 'ServiceKey', title: '服务标识（唯一）', type: 'text', span: 12, required: true,
    placeholder: 'gitea_http, mysql, ubuntu_vm_ssh',
    validate: (v: string) => /^[a-zA-Z0-9_-]+$/.test(v) ? null : '只允许字母、数字、下划线、连字符'},
  {field: 'ServiceName', title: '服务名', type: 'text', span: 12,
    placeholder: 'Gitea HTTP，留空自动取 ServiceKey'},
  {field: 'UnifiedPort', title: '统一端口', type: 'number', span: 8, min: 1, max: 65535, required: true,
    placeholder: '客户端访问 localhost 用这个端口'},
  {field: 'ProviderNode', title: '服务所在节点', type: 'text', span: 10, required: true,
    placeholder: 'ubuntu.lan / win11_hp.lan / localhost'},
  {field: 'InternalPort', title: '服务内部端口', type: 'number', span: 6, min: 1, max: 65535, required: true,
    placeholder: '服务实际监听端口'},
  {field: 'Category', title: '分类', type: 'select', span: 8, defaultValue: 'core', required: true,
    options: categoryOptions},
  {field: 'SecureLevel', title: '安全等级', type: 'text', span: 10,
    placeholder: '安全·强密码 / 风险·无认证 / 风险·弱密码'},
  {field: 'Status', title: '状态', type: 'number', span: 6, defaultValue: 1, required: true,
    options: [
      {label: '启用 (1)', value: 1},
      {label: '停用 (0)', value: 0},
    ]},
  {field: 'GatewayHint', title: '跳板提示（可选）', type: 'text', span: 12,
    placeholder: '留空走客户端 default_gateway_ssh_id'},
  {field: 'Remarks', title: '备注', type: 'textarea', rows: 2, span: 24,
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
        :default-sort="{ field: 'ProviderNode', order: 'ascending' }"
    />
    <el-alert
        class="mt-4"
        type="info"
        :closable="false"
        show-icon
        title="工作机制"
        description="
        本表是所有服务的权威数据源。新增/修改/删除后，后端 svcpush 自动广播到 MQTT/Supabase 通道，
        所有客户端 chaos-lib 每 30 秒拉取 svcreg/ 主题消息，自动创建或更新本地 SSH 端口转发规则。
        客户端只需在 config.yaml 配置 default_gateway_ssh_id 指向唯一的跳板 SSH 连接即可。
        "
    />
  </div>
</template>
