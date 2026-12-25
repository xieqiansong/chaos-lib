<script setup lang="ts">
// 文件连接界面（GitHub 条目列表）：一行一条联接配置，主行展示「源路径 → 目标路径」与状态点，
// 次要信息展示状态说明与备注；启用开关走 fileLinkApi.setStatus（带副作用），由 DataList 统一处理提示与刷新。
//
// 本资源相对标准基线有两个「自定义」点：
//   1. 状态（LinkStatus）由后端在返回时按文件系统实时计算，不落库 —— 前端只负责渲染。
//   2. 启用开关有副作用（建/删联接点）且带校验，走自定义 /:id/status 接口，
//      由 switch-handler 回调注入（与标准数据的 status 同一套范式）。
import {ref} from 'vue'
import DataList from '@/components/DataList.vue'
import type {DataTableColumn, FormField} from '@/components/dataTable/types'
import RelocateRow from './RelocateRow.vue'
import {fileLinkApi, type FileLink} from './api'

// 兼容 App.vue 向动态视图透传的 search-text（本页用 DataList 自带搜索，故未使用）
defineProps<{ searchText?: string }>()

interface DataListRef {
  onSwitchChange: (row: unknown, field: string, next: boolean) => Promise<void>
  refresh: () => Promise<void>
}

const listRef = ref<DataListRef | null>(null)
const showRelocate = ref(false)

// 列表不渲染表头/列，这里只保留搜索需要的字段配置
const columns: DataTableColumn[] = [
  {field: 'SourcePath', title: '源路径', searchable: true, search: {placeholder: '搜索源路径'}},
  {field: 'TargetPath', title: '目标路径', searchable: true, search: {placeholder: '搜索目标路径'}},
  {field: 'Remark', title: '备注', searchable: true, search: {placeholder: '搜索备注'}},
]

// 表单字段配置（与列表字段对应，驱动 DataList 内置的 DataFormDialog）
const fields: FormField[] = [
  {field: 'SourcePath', title: '源路径', type: 'text', required: true, placeholder: '请输入源文件/目录路径'},
  {field: 'TargetPath', title: '目标路径', type: 'text', required: true, placeholder: '请输入目标符号链接路径'},
  {field: 'Remark', title: '备注', type: 'textarea', rows: 2, placeholder: '可选备注信息'},
  {field: 'Sort', title: '排序', type: 'number', span: 12, min: 0},
]

// 后端默认按 id 排序；本页按业务语义默认使用 Sort 字段升序
const defaultSort = {field: 'Sort', order: 'ascending'} as const

const linkStatusMap: Record<string, {text: string; dot: string}> = {
  normal: {text: '正常', dot: 'is-success'},
  missing: {text: '目标缺失', dot: 'is-danger'},
  none: {text: '未启用', dot: 'is-muted'},
  invalid: {text: '无效', dot: 'is-warning'},
  conflict: {text: '冲突', dot: 'is-danger'},
}

// 状态切换：交给 fileLinkApi 的自定义 setStatus（DataList 负责刷新与提示）
function onStatusChange(row: FileLink, next: boolean) {
  return fileLinkApi.setStatus(row.ID, next)
}

// 启用开关：复用 DataList 内置的开关动作控制器（确认/请求/提示/刷新统一收口）
function onStatusSwitch(row: FileLink, next: boolean) {
  return listRef.value?.onSwitchChange(row, 'Status', next)
}

// 列表（含翻页 / 搜索 / 排序 / 刷新）加载完成后，逐行并发刷新真实联接状态：
// 每行独立请求、各自回填，单条失败不影响其他行；不阻塞列表渲染。
async function onLoaded(rows: unknown[]) {
  const list = rows as FileLink[]
  if (!list.length) return
  await Promise.allSettled(
    list.map(async (r) => {
      try {
        const res = await fileLinkApi.getStatus(r.ID)
        r.LinkStatus = res.LinkStatus
      } catch {
        r.LinkStatus = 'none'
      }
    }),
  )
}

// 状态展示：LinkStatus 尚未回填时显示「检测中」，避免空白一格。
function statusText(s: string) {
  return s ? (linkStatusMap[s]?.text || s) : '检测中'
}
function statusDotClass(s: string): string {
  return (s && linkStatusMap[s]?.dot) || 'is-muted'
}
</script>

<template>
  <div class="filelink-view">
    <DataList
        ref="listRef"
        :columns="columns"
        :api="fileLinkApi"
        :fields="fields"
        title="文件链接"
        row-key="ID"
        :default-sort="defaultSort"
        :switch-handler="onStatusChange"
        @loaded="onLoaded"
    >
      <template #toolbar>
        <el-button size="small" type="primary" plain @click="showRelocate = true">搬迁释放空间</el-button>
      </template>

      <template #list-header>
        <RelocateRow v-if="showRelocate" v-model="showRelocate" @done="listRef?.refresh()"/>
      </template>

      <template #row="{ row }">
        <div class="gh-item-title-line">
          <span class="status-dot" :class="statusDotClass(row.LinkStatus)"></span>
          <span class="gh-item-name is-mono" :title="row.SourcePath">{{ row.SourcePath }}</span>
          <span class="gh-item-arrow">→</span>
          <span class="gh-item-desc font-mono" :title="row.TargetPath">{{ row.TargetPath }}</span>
        </div>
        <div class="gh-item-meta">
          <span>{{ statusText(row.LinkStatus) }}</span>
          <span v-if="row.Remark" class="gh-item-desc">{{ row.Remark }}</span>
        </div>
      </template>

      <template #actions="{ row }">
        <el-switch
            :model-value="row.Status"
            size="small"
            @update:model-value="(v: boolean) => onStatusSwitch(row, v)"
        />
      </template>
    </DataList>
  </div>
</template>