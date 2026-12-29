<script setup lang="ts">
// 今日待办：执行实例收件箱。待做 / 未来两个视图 + 类型元数据驱动的完成弹窗。
import {onMounted, ref} from 'vue'
import {format} from 'date-fns'
import {useCrudAction} from '@/composables/useCrudAction'
import {showError, showSuccess} from '@/utils/message'
import MarkdownPreview from '@/components/MarkdownPreview.vue'
import CompleteDialog from './CompleteDialog.vue'
import {taskflowApi, type OccurrenceView} from './api'
import {OCC_STATUS_MAP, useTaskTypes} from './useTypes'

const {kindName, workflowLabel, types} = useTaskTypes()
const {run} = useCrudAction()

const mode = ref<'pending' | 'upcoming'>('pending')
const rows = ref<OccurrenceView[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(15)
const loading = ref(false)

const filterKind = ref('')
const filterTitle = ref('')
const filterOverdue = ref(false)
const earlyMode = ref(false)
const selected = ref<OccurrenceView[]>([])

async function fetchRows() {
  loading.value = true
  try {
    const query = {
      page: page.value,
      page_size: pageSize.value,
      kind: filterKind.value || undefined,
      title: filterTitle.value || undefined,
      overdue: filterOverdue.value ? 1 : undefined,
      early: mode.value === 'pending' && earlyMode.value ? 1 : undefined,
    }
    const res = mode.value === 'pending'
      ? await taskflowApi.occurrences.pending(query)
      : await taskflowApi.occurrences.upcoming(query)
    rows.value = res?.list ?? []
    total.value = res?.pagination?.total ?? 0
  } catch (e) {
    showError(e instanceof Error ? e.message : '加载失败')
  } finally {
    loading.value = false
  }
}

function search() {
  page.value = 1
  fetchRows()
}

function resetFilters() {
  filterKind.value = ''
  filterTitle.value = ''
  filterOverdue.value = false
  earlyMode.value = false
  search()
}

onMounted(fetchRows)

function formatTime(v?: string | null): string {
  if (!v) return '-'
  return format(new Date(v), 'MM-dd HH:mm')
}

function onSelectionChange(rows: OccurrenceView[]) {
  selected.value = rows
}

function rowClassName({row}: {row: OccurrenceView}): string {
  return row.isOverdue ? 'tf-overdue-row' : ''
}

// ---------- 动作 ----------

function startTask(row: OccurrenceView) {
  run(() => taskflowApi.occurrences.start(row.id), {success: '已开始', onDone: fetchRows})
}

const showComplete = ref(false)
const completeTarget = ref<OccurrenceView | null>(null)

function openComplete(row: OccurrenceView) {
  completeTarget.value = row
  showComplete.value = true
}

function onCompleted() {
  showComplete.value = false
  completeTarget.value = null
  fetchRows()
}

const showPostpone = ref(false)
const postponeDays = ref(1)
const postponeIds = ref<number[]>([])
const postponePresets = [1, 3, 7]

function openPostpone(row: OccurrenceView) {
  postponeIds.value = [row.id]
  postponeDays.value = 1
  showPostpone.value = true
}

function openBatchPostpone() {
  if (selected.value.length === 0) return
  postponeIds.value = selected.value.map((r) => r.id)
  postponeDays.value = 1
  showPostpone.value = true
}

function submitPostpone() {
  const ids = postponeIds.value
  const days = postponeDays.value
  run(async () => {
    if (ids.length === 1) {
      await taskflowApi.occurrences.postpone(ids[0], days)
    } else {
      const res = await taskflowApi.occurrences.batchPostpone(ids, days)
      if (res.skipped > 0) showSuccess(`延期 ${res.postponed} 项，跳过 ${res.skipped} 项`)
    }
  }, {success: ids.length === 1 ? '已延期' : undefined, onDone: () => {
    showPostpone.value = false
    fetchRows()
  }})
}

function cancelOcc(row: OccurrenceView) {
  run(() => taskflowApi.occurrences.cancel(row.id), {
    confirm: `取消「${row.taskTitle}」的本次排期？周期任务会自动排下一次。`,
    success: '已取消',
    onDone: fetchRows,
  })
}

function skipOcc(row: OccurrenceView) {
  run(() => taskflowApi.occurrences.skip(row.id), {
    confirm: `跳过「${row.taskTitle}」的本次排期？`,
    success: '已跳过',
    onDone: fetchRows,
  })
}

// ---------- 原文预览 ----------

const showRaw = ref(false)
const rawContent = ref('')
const rawLink = ref('')

async function openPreview(row: OccurrenceView) {
  if (!row.rawLink) return
  try {
    const raw = await taskflowApi.tasks.getRaw(row.taskId)
    rawContent.value = raw.content
    rawLink.value = raw.rawLink
    showRaw.value = true
  } catch (e) {
    showError(e instanceof Error ? e.message : '获取原文失败')
  }
}

function openLink(url?: string) {
  if (url) window.open(url, '_blank')
}
</script>

<template>
  <div class="tf-today">
    <div class="section-toolbar">
      <div class="section-actions">
        <el-radio-group v-model="mode" size="small" @change="search">
          <el-radio-button value="pending">待做</el-radio-button>
          <el-radio-button value="upcoming">未来排期</el-radio-button>
        </el-radio-group>
        <el-select v-model="filterKind" size="small" clearable placeholder="类型" style="width: 130px" @change="search">
          <el-option v-for="t in types" :key="t.kind" :label="t.name" :value="t.kind"/>
        </el-select>
        <el-input v-model="filterTitle" size="small" clearable placeholder="搜索任务" style="width: 180px" @keyup.enter="search" @clear="search"/>
        <el-checkbox v-if="mode === 'pending'" v-model="filterOverdue" size="small" @change="search">仅逾期</el-checkbox>
        <el-checkbox v-if="mode === 'pending'" v-model="earlyMode" size="small" @change="search">含未来</el-checkbox>
        <el-button size="small" type="primary" @click="search">查询</el-button>
        <el-button size="small" @click="resetFilters">重置</el-button>
      </div>
      <div class="section-actions">
        <el-button size="small" :disabled="selected.length === 0" @click="openBatchPostpone">批量延期</el-button>
        <span v-if="selected.length" class="text-secondary text-sm">已选 {{ selected.length }} 项</span>
      </div>
    </div>

    <el-table
        :data="rows"
        v-loading="loading"
        size="small"
        row-key="id"
        :row-class-name="rowClassName"
        @selection-change="onSelectionChange"
    >
      <el-table-column type="selection" width="40"/>
      <el-table-column label="任务" min-width="260">
        <template #default="{row}">
          <div class="tf-title-line">
            <span class="tf-dot" :class="row.isOverdue ? 'is-danger' : 'is-primary'"/>
            <span class="tf-name">{{ row.taskTitle }}</span>
            <el-tag size="small" effect="plain">{{ kindName(row.kind) }}</el-tag>
            <el-tag v-if="row.workflowState" size="small" type="info" effect="plain">
              {{ workflowLabel(row.kind, row.workflowState) }}
            </el-tag>
            <el-tag v-if="row.projectName" size="small" type="info" effect="plain">{{ row.projectName }}</el-tag>
          </div>
          <div class="tf-meta-line">
            <span v-if="row.priority">{{ row.priority }}</span>
            <span v-if="row.kind === 'card'">复习 {{ row.fsrsReps ?? 0 }} 次</span>
            <span v-if="row.mastery !== null && row.mastery !== undefined">掌握度 {{ row.mastery }}/5</span>
            <span v-if="row.meta?.nextAction">下一步 {{ row.meta.nextAction }}</span>
            <span v-if="row.isOverdue" class="tf-overdue-text">已逾期</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="排期时间" width="120">
        <template #default="{row}">{{ formatTime(row.scheduledAt) }}</template>
      </el-table-column>
      <el-table-column label="截止" width="120">
        <template #default="{row}">{{ formatTime(row.deadline) }}</template>
      </el-table-column>
      <el-table-column label="状态" width="90">
        <template #default="{row}">
          <el-tag size="small" :type="OCC_STATUS_MAP[row.status]?.type || 'info'">
            {{ OCC_STATUS_MAP[row.status]?.text || row.status }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="230" fixed="right">
        <template #default="{row}">
          <div class="op-actions">
            <el-button v-if="row.rawLink" size="small" type="info" text @click="openPreview(row)">预览</el-button>
            <el-button v-if="row.link" size="small" type="primary" text @click="openLink(row.link)">跳转</el-button>
            <el-button v-if="row.status === 'scheduled'" size="small" text @click="startTask(row)">开始</el-button>
            <el-button size="small" type="success" text @click="openComplete(row)">完成</el-button>
            <el-button size="small" text @click="openPostpone(row)">延期</el-button>
            <el-dropdown trigger="click">
              <el-button size="small" text>更多</el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item @click="skipOcc(row)">跳过本次</el-dropdown-item>
                  <el-dropdown-item @click="cancelOcc(row)">取消本次</el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <div class="tf-pager">
      <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[15, 30, 50, 100]"
          layout="total, sizes, prev, pager, next"
          small
          @current-change="fetchRows"
          @size-change="search"
      />
    </div>

    <CompleteDialog v-model="showComplete" :occurrence="completeTarget" @submitted="onCompleted"/>

    <el-dialog v-model="showPostpone" title="延期" width="420px">
      <p class="text-secondary mb-sm">排期时间向后顺延{{ postponeIds.length > 1 ? `（${postponeIds.length} 项）` : '' }}。</p>
      <div class="tf-postpone-presets">
        <el-button
            v-for="d in postponePresets"
            :key="d"
            size="small"
            :type="postponeDays === d ? 'primary' : 'default'"
            @click="postponeDays = d"
        >{{ d }} 天</el-button>
        <el-input-number v-model="postponeDays" :min="1" :max="365" size="small" style="width: 120px"/>
      </div>
      <template #footer>
        <el-button @click="showPostpone = false">取消</el-button>
        <el-button type="primary" @click="submitPostpone">确认延期</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="showRaw" title="原文预览" width="720px" top="6vh">
      <div class="tf-raw-body">
        <MarkdownPreview :content="rawContent" :raw-link="rawLink"/>
      </div>
    </el-dialog>
  </div>
</template>

<style scoped>
.tf-today {
  display: flex;
  flex-direction: column;
  gap: var(--space-sm);
}

.section-toolbar {
  display: flex;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-sm);
}

.section-actions {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  flex-wrap: wrap;
}

.tf-title-line {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.tf-name {
  font-weight: 600;
}

.tf-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.tf-dot.is-primary {
  background: var(--el-color-primary);
}

.tf-dot.is-danger {
  background: var(--el-color-danger);
}

.tf-meta-line {
  display: flex;
  gap: 10px;
  font-size: var(--font-sm);
  color: var(--fgColor-muted);
  margin-top: 2px;
  padding-left: 14px;
  flex-wrap: wrap;
}

.tf-overdue-text {
  color: var(--el-color-danger);
}

.tf-pager {
  display: flex;
  justify-content: flex-end;
}

.tf-postpone-presets {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  flex-wrap: wrap;
}

.tf-raw-body {
  max-height: 65vh;
  overflow: auto;
}
</style>

<style>
.el-table .tf-overdue-row {
  --el-table-tr-bg-color: color-mix(in srgb, var(--el-color-danger) 7%, var(--bgColor-default));
}
</style>