<script setup lang="ts">
// 数据缓存界面（GitHub 风格重构）：
// 列表只保留「一眼可决策」的列——类别 / Key / 类型 / 内容摘要 / 大小 / 过期时间；
// MD5、创建时间、压缩算法等次要信息移入「查看」弹窗，避免表格横向爆炸。
// Value 为二进制存储（base64 传输）：可读文本直接显示，二进制显示类型标签 + 字节数。
import {format, parseISO} from 'date-fns'
import DataTable from '@/components/DataTable.vue'
import type {DataTableColumn, FormField} from '@/components/dataTable/types'
import {dataCacheApi, COMPRESSION_OPTIONS, DATATYPE_OPTIONS} from './api'
import {binarySummary, decodeUtf8} from '@/utils/binary'

const columns: DataTableColumn[] = [
  {field: 'Category', title: '类别', width: 110, searchable: true},
  {field: 'Key', title: 'Key', minWidth: 180, searchable: true},
  {field: 'DataType', title: '类型', width: 84},
  {field: 'Value', title: '内容', minWidth: 320},
  {field: 'ValueLen', title: '大小', width: 84, align: 'right', sortable: true},
  {field: 'ExpireAt', title: '过期时间', width: 170, type: 'datetime'},
  {field: '__actions', title: '', width: 110, type: 'actions', fixed: 'right'},
]

// 表单字段配置（与 columns 对应，驱动 DataTable 内置的 DataFormDialog）
const fields: FormField[] = [
  {field: 'Category', title: '类别', type: 'text', span: 12, required: true, placeholder: '如 user / config / api'},
  {field: 'Key', title: 'Key', type: 'text', span: 12, required: true, placeholder: '缓存键'},
  {field: 'DataType', title: '类型', type: 'select', span: 12, options: [...DATATYPE_OPTIONS], defaultValue: 'text'},
  {field: 'Compression', title: '压缩算法', type: 'select', span: 12, options: [...COMPRESSION_OPTIONS], defaultValue: 'none'},
  {field: 'Value', title: 'Value', type: 'binary', rows: 6, placeholder: '文本内容，或 base64 编码的二进制内容（以字节原样存储）'},
  {field: 'ValueLen', title: '长度', type: 'number', span: 12, min: 0, placeholder: '值字节长度，可留空'},
  {field: 'ValueMd5', title: 'MD5', type: 'text', span: 12, placeholder: '值 MD5，可留空'},
  {field: 'ExpireAt', title: '过期时间', type: 'datetime', span: 12, placeholder: '留空表示永不过期'},
]

// 保留完整 CRUD：表头提供「新建」，行内为「编辑 + ⋯（查看/删除）」，次要动作不铺开。

function fmtTime(s: string | null): string {
  if (!s) return ''
  const d = parseISO(s)
  if (isNaN(d.getTime())) return s
  return format(d, 'yyyy-MM-dd HH:mm:ss')
}

function isText(row: { Value?: string }): boolean {
  return decodeUtf8(String(row.Value ?? '')) !== null
}

function displayText(row: { Value?: string }): string {
  return binarySummary(String(row.Value ?? ''))
}

function dataTypeLabel(v: string): string {
  const hit = DATATYPE_OPTIONS.find((o) => o.value === v)
  return hit ? String(hit.label) : v || '—'
}
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1 class="page-title">数据缓存</h1>
        <p class="page-subtitle">键值缓存，支持文本与二进制（base64）存储</p>
      </div>
    </div>

    <DataTable
        :columns="columns"
        :api="dataCacheApi"
        :fields="fields"
        title="数据缓存"
        row-key="ID"
        table-variant="boxed"
    >
      <template #DataType="{ row }">
        <el-tag size="small" type="info" effect="plain">{{ dataTypeLabel(String(row.DataType ?? '')) }}</el-tag>
      </template>

      <template #Value="{ row }">
        <div v-if="isText(row)" class="dc-value-text">{{ displayText(row) }}</div>
        <div v-else class="dc-value-binary">
          <el-tag size="small" type="info" effect="plain">{{ dataTypeLabel(String(row.DataType ?? '')) }}</el-tag>
          <span class="dc-bytes">{{ row.ValueLen }} 字节</span>
        </div>
      </template>

      <template #ExpireAt="{ row }">
        <span v-if="!row.ExpireAt" class="text-placeholder">永不过期</span>
        <span v-else>{{ fmtTime(row.ExpireAt) }}</span>
      </template>
    </DataTable>
  </div>
</template>

<style scoped>
.dc-value-text {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  font-family: var(--font-mono);
  font-size: var(--font-xs);
  line-height: 1.5;
  color: var(--el-text-color-regular);
  white-space: pre-wrap;
  word-break: break-all;
  overflow: hidden;
}

.dc-value-binary {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
}

.dc-bytes {
  font-size: var(--font-xs);
  color: var(--el-text-color-secondary);
  font-variant-numeric: tabular-nums;
}
</style>
