<script setup lang="ts">
// 系统配置（sysconfig）界面：DataTable 驱动的纯 KV 表格。
// section 作为搜索/下拉过滤维度；敏感字段（is_secret=true）后端返回掩码，前端无额外处理。
// 当前阶段只做"配置记录"，不驱动运行时行为。
import DataTable from '@/components/DataTable.vue'
import type {DataTableColumn, FormField} from '@/components/dataTable/types'
import {sysConfigApi, DATA_TYPE_OPTIONS} from './api'

function truncate(s: string, n: number): string {
  if (!s) return ''
  return s.length > n ? s.slice(0, n) + '…' : s
}

const columns: DataTableColumn[] = [
  {field: 'Section', title: 'Section', width: 140, searchable: true},
  {field: 'ConfigKey', title: 'Config Key', minWidth: 180, searchable: true},
  {field: 'DataType', title: '类型', width: 90},
  {field: 'IsSecret', title: '敏感', width: 70, type: 'switch'},
  {
    field: 'Value',
    title: 'Value',
    minWidth: 260,
    formatter: (_r, v: any, row: any) => {
      if (row.IsSecret && v === '******') return '******'
      return truncate(String(v ?? ''), 80)
    },
  },
  {field: 'Description', title: '说明', minWidth: 200, searchable: true},
  {field: 'Remark', title: '备注', minWidth: 160},
  {field: 'UpdatedAt', title: '更新时间', width: 170, type: 'datetime', sortable: true},
]

// 表单字段（驱动 DataTable 内置的 DataFormDialog）
const fields: FormField[] = [
  {field: 'Section', title: 'Section', type: 'text', span: 12, required: true, placeholder: 'mqtt / supabase / deepseek …'},
  {field: 'ConfigKey', title: 'Config Key', type: 'text', span: 12, required: true, placeholder: 'broker / api_key …'},
  {field: 'DataType', title: '数据类型', type: 'select', span: 8, options: [...DATA_TYPE_OPTIONS], defaultValue: 'string'},
  {field: 'IsSecret', title: '敏感字段', type: 'switch', span: 8, defaultValue: false},
  {field: 'Value', title: 'Value', type: 'textarea', rows: 4, placeholder: '原始值，JSON 结构直接序列化存'},
  {field: 'Description', title: '说明', type: 'textarea', rows: 2, placeholder: '配置项说明 / 示例'},
  {field: 'Remark', title: '备注', type: 'textarea', rows: 2, placeholder: '用户备注'},
]
</script>

<template>
  <div>
    <DataTable
        :columns="columns"
        :api="sysConfigApi"
        :fields="fields"
        title="系统配置"
        row-key="ID"
    />
  </div>
</template>
