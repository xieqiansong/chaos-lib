<script setup lang="ts">
// 任务视图：左侧项目树（容器）+ 右侧任务列表（工作项）。
// 业务流转下拉由类型元数据的 transitions 驱动；生命周期动作走独立端点。
import {computed, onMounted, ref, watch} from 'vue'
import {format} from 'date-fns'
import {useCrudAction} from '@/composables/useCrudAction'
import {confirm, prompt, showError, showSuccess} from '@/utils/message'
import {pendingTasksVersion, refreshPendingTasks} from '@/utils/pendingTasksStore'
import CompactEmpty from '@/components/CompactEmpty.vue'
import TaskFormDialog from './TaskFormDialog.vue'
import {taskflowApi, type EventView, type ProjectView, type TaskView} from './api'
import {PRIORITY_OPTIONS, STRATEGY_LABEL, TASK_STATUS_MAP, useTaskTypes} from './useTypes'

const {types, kindName, workflowLabel, nextStates} = useTaskTypes()
const {run} = useCrudAction()

// ---------- 项目树 ----------

const projectTree = ref<ProjectView[]>([])
const flatProjects = ref<ProjectView[]>([])
const filterProjectId = ref<number | null>(null)
const treeProps = {label: 'name', children: 'children'}

async function loadProjects() {
  try {
    projectTree.value = await taskflowApi.projects.tree()
    flatProjects.value = await taskflowApi.projects.list()
  } catch (e) {
    showError(e instanceof Error ? e.message : '加载项目失败')
  }
}

function onProjectClick(node: ProjectView) {
  filterProjectId.value = node.id
  loadTasks()
}

function showAllTasks() {
  filterProjectId.value = null
  loadTasks()
}

async function createProject() {
  try {
    const {value} = await prompt('项目名称', {title: '新建项目', inputPlaceholder: '如：学习计划'})
    if (!value?.trim()) return
    await taskflowApi.projects.create({name: value.trim()})
    showSuccess('项目已创建')
    loadProjects()
  } catch {
    /* 用户取消 */
  }
}

async function renameProject(node: ProjectView) {
  try {
    const {value} = await prompt('项目名称', {title: '重命名项目', inputValue: node.name})
    if (!value?.trim() || value.trim() === node.name) return
    await taskflowApi.projects.update(node.id, {name: value.trim()})
    showSuccess('已重命名')
    loadProjects()
  } catch {
    /* 用户取消 */
  }
}

function removeProject(node: ProjectView) {
  run(() => taskflowApi.projects.remove(node.id), {
    confirm: `删除项目「${node.name}」？需先清空其子项目与任务。`,
    success: '已删除',
    onDone: () => {
      if (filterProjectId.value === node.id) filterProjectId.value = null
      loadProjects()
      loadTasks()
    },
  })
}

// ---------- 任务列表 ----------

const tasks = ref<TaskView[]>([])
const loading = ref(false)
const page = ref(1)
const pageSize = ref(50)
// 客户端分页：接口一次返回过滤后的全集，但只渲染当前页，
// 避免数千行 × 每行多个下拉组件压垮主线程。
const pagedTasks = computed(() =>
    tasks.value.slice((page.value - 1) * pageSize.value, page.value * pageSize.value))
const filterKind = ref('')
const filterStatus = ref('')
const filterTitle = ref('')
const showArchived = ref(false)

async function loadTasks() {
  loading.value = true
  page.value = 1
  try {
    tasks.value = await taskflowApi.tasks.list({
      projectId: filterProjectId.value ?? undefined,
      kind: filterKind.value || undefined,
      status: filterStatus.value || undefined,
      title: filterTitle.value || undefined,
      archived: showArchived.value,
    })
  } catch (e) {
    showError(e instanceof Error ? e.message : '加载任务失败')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  loadProjects()
  loadTasks()
})

// 待办侧写操作（完成/复习等）后同步任务列表（复习次数等字段）
watch(pendingTasksVersion, () => loadTasks())

function afterWrite() {
  refreshPendingTasks()
  loadTasks()
}

function formatTime(v?: string | null): string {
  if (!v) return '-'
  return format(new Date(v), 'yyyy-MM-dd HH:mm')
}

// ---------- 表单 ----------

const showForm = ref(false)
const formMode = ref<'create' | 'edit'>('create')
const editingTask = ref<TaskView | null>(null)
const presetParentId = ref<number | null>(null)

function openCreate() {
  formMode.value = 'create'
  editingTask.value = null
  presetParentId.value = null
  showForm.value = true
}

function openAddChild(row: TaskView) {
  formMode.value = 'create'
  editingTask.value = null
  presetParentId.value = row.id
  showForm.value = true
}

function openEdit(row: TaskView) {
  formMode.value = 'edit'
  editingTask.value = row
  presetParentId.value = null
  showForm.value = true
}

function onFormSubmitted() {
  afterWrite()
}

// ---------- 生命周期 / 流转 ----------

function transition(row: TaskView, to: string) {
  run(() => taskflowApi.tasks.transition(row.id, to), {success: '已流转', onDone: afterWrite})
}

function startTask(row: TaskView) {
  run(() => taskflowApi.tasks.start(row.id), {success: '已开启', onDone: afterWrite})
}

function pauseTask(row: TaskView) {
  run(() => taskflowApi.tasks.pause(row.id), {success: '已暂停', onDone: afterWrite})
}

function resumeTask(row: TaskView) {
  run(() => taskflowApi.tasks.resume(row.id), {success: '已恢复', onDone: afterWrite})
}

function completeTask(row: TaskView) {
  run(() => taskflowApi.tasks.complete(row.id), {
    confirm: `直接完成「${row.title}」？待做实例将被取消。`,
    success: '已完成',
    onDone: afterWrite,
  })
}

function cancelTask(row: TaskView) {
  run(() => taskflowApi.tasks.cancel(row.id), {
    confirm: `取消任务「${row.title}」？`,
    success: '已取消',
    onDone: afterWrite,
  })
}

function archiveTask(row: TaskView, archived: boolean) {
  run(() => taskflowApi.tasks.archive(row.id, archived), {success: archived ? '已归档' : '已取消归档', onDone: afterWrite})
}

function removeTask(row: TaskView) {
  run(async () => {
    try {
      await taskflowApi.tasks.remove(row.id, false)
    } catch (e) {
      const msg = e instanceof Error ? e.message : ''
      if (msg.includes('子任务')) {
        await confirm(`「${row.title}」存在子任务，级联删除整棵子树？`, {type: 'warning', confirmButtonClass: 'el-button--danger'})
        await taskflowApi.tasks.remove(row.id, true)
      } else {
        throw e
      }
    }
  }, {success: '已删除', onDone: afterWrite})
}

// ---------- 详情（统计 + 事件） ----------

const showDetail = ref(false)
const detail = ref<TaskView | null>(null)
const detailEvents = ref<EventView[]>([])

async function openDetail(row: TaskView) {
  try {
    detail.value = await taskflowApi.tasks.get(row.id)
    detailEvents.value = await taskflowApi.tasks.events(row.id, 30)
    showDetail.value = true
  } catch (e) {
    showError(e instanceof Error ? e.message : '加载详情失败')
  }
}

const EVENT_LABEL: Record<string, string> = {
  created: '创建',
  updated: '更新',
  workflow_changed: '业务流转',
  paused: '暂停',
  resumed: '恢复',
  task_completed: '任务完成',
  task_cancelled: '任务取消',
  archived: '归档',
  occurrence_started: '实例开始',
  occurrence_completed: '实例完成',
  occurrence_postponed: '实例延期',
  occurrence_cancelled: '实例取消',
  occurrence_skipped: '实例跳过',
  mastery_changed: '掌握度变更',
  migrated: '迁移导入',
}

const currentProjectName = computed(() =>
    filterProjectId.value ? flatProjects.value.find((p) => p.id === filterProjectId.value)?.name ?? '' : '')
</script>

<template>
  <div class="tf-tasks">
    <aside class="tf-sidebar">
      <div class="tf-sidebar-head">
        <span class="tf-sidebar-title">项目</span>
        <el-button size="small" text type="primary" @click="createProject">+ 新建</el-button>
      </div>
      <div
          class="tf-tree-all"
          :class="{active: filterProjectId === null}"
          @click="showAllTasks"
      >全部任务</div>
      <el-tree
          :data="projectTree"
          :props="treeProps"
          node-key="id"
          highlight-current
          :expand-on-click-node="false"
          default-expand-all
          @node-click="onProjectClick"
      >
        <template #default="{data}">
          <div class="tf-tree-node">
            <span>{{ data.name }}</span>
            <span class="tf-tree-ops">
              <el-button size="small" text @click.stop="renameProject(data)">改名</el-button>
              <el-button size="small" text type="danger" @click.stop="removeProject(data)">删除</el-button>
            </span>
          </div>
        </template>
      </el-tree>
    </aside>

    <section class="tf-main">
      <div class="section-toolbar">
        <div class="section-actions">
          <el-button size="small" type="primary" @click="openCreate">+ 新建任务</el-button>
          <el-select v-model="filterKind" size="small" clearable placeholder="类型" style="width: 130px" @change="loadTasks">
            <el-option v-for="t in types" :key="t.kind" :label="t.name" :value="t.kind"/>
          </el-select>
          <el-select v-model="filterStatus" size="small" clearable placeholder="状态" style="width: 120px" @change="loadTasks">
            <el-option label="未开启" value="created"/>
            <el-option label="活跃" value="active"/>
            <el-option label="已暂停" value="paused"/>
            <el-option label="已完成" value="completed"/>
            <el-option label="已取消" value="cancelled"/>
          </el-select>
          <el-input v-model="filterTitle" size="small" clearable placeholder="搜索标题" style="width: 170px" @keyup.enter="loadTasks" @clear="loadTasks"/>
          <el-checkbox v-model="showArchived" size="small" @change="loadTasks">含归档</el-checkbox>
        </div>
        <span v-if="currentProjectName" class="text-secondary text-sm">项目：{{ currentProjectName }}</span>
      </div>

      <div v-if="tasks.length === 0 && !loading" class="empty-wrap">
        <CompactEmpty description="暂无任务"/>
      </div>
      <el-table v-else :data="pagedTasks" v-loading="loading" size="small" row-key="id">
        <el-table-column label="标题" min-width="240">
          <template #default="{row}">
            <div class="tf-title-line">
              <span v-if="row.parentId" class="text-secondary text-xs">↳</span>
              <span class="tf-name">{{ row.title }}</span>
              <el-tag size="small" effect="plain">{{ kindName(row.kind) }}</el-tag>
              <el-tag v-if="row.archived" size="small" type="info">已归档</el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="业务状态" width="100">
          <template #default="{row}">
            <span v-if="row.workflowState">{{ workflowLabel(row.kind, row.workflowState) }}</span>
            <span v-else class="text-secondary">-</span>
          </template>
        </el-table-column>
        <el-table-column label="优先级" width="70">
          <template #default="{row}">{{ row.priority }}</template>
        </el-table-column>
        <el-table-column label="排期" width="90">
          <template #default="{row}">
            {{ STRATEGY_LABEL[row.schedule?.strategy] || '-' }}
          </template>
        </el-table-column>
        <el-table-column label="期望完成" width="140">
          <template #default="{row}">{{ formatTime(row.dueAt) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{row}">
            <el-tag size="small" :type="TASK_STATUS_MAP[row.status]?.type || 'info'">
              {{ TASK_STATUS_MAP[row.status]?.text || row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="250" fixed="right">
          <template #default="{row}">
            <div class="op-actions">
              <el-button v-if="row.status === 'created'" size="small" type="success" text @click="startTask(row)">开启</el-button>
              <el-dropdown v-if="nextStates(row.kind, row.workflowState).length" trigger="click">
                <el-button size="small" type="primary" text>流转</el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item
                        v-for="s in nextStates(row.kind, row.workflowState)"
                        :key="s.key"
                        @click="transition(row, s.key)"
                    >{{ s.label }}</el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
              <el-button size="small" text @click="openEdit(row)">编辑</el-button>
              <el-button size="small" text @click="openDetail(row)">详情</el-button>
              <el-dropdown trigger="click">
                <el-button size="small" text>更多</el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item @click="openAddChild(row)">添加子任务</el-dropdown-item>
                    <el-dropdown-item v-if="row.status === 'active'" @click="pauseTask(row)">暂停</el-dropdown-item>
                    <el-dropdown-item v-if="row.status === 'paused'" @click="resumeTask(row)">恢复</el-dropdown-item>
                    <el-dropdown-item v-if="row.status === 'active' || row.status === 'paused'" @click="completeTask(row)">完成</el-dropdown-item>
                    <el-dropdown-item v-if="row.status === 'active' || row.status === 'paused'" @click="cancelTask(row)">取消任务</el-dropdown-item>
                    <el-dropdown-item v-if="(row.status === 'completed' || row.status === 'cancelled') && !row.archived" @click="archiveTask(row, true)">归档</el-dropdown-item>
                    <el-dropdown-item v-if="row.archived" @click="archiveTask(row, false)">取消归档</el-dropdown-item>
                    <el-dropdown-item divided @click="removeTask(row)">删除</el-dropdown-item>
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
            :total="tasks.length"
            :page-sizes="[50, 100, 200]"
            layout="total, sizes, prev, pager, next"
            small
        />
      </div>
    </section>

    <TaskFormDialog
        v-model="showForm"
        :mode="formMode"
        :task="editingTask"
        :projects="flatProjects"
        :parent-options="tasks"
        :preset-project-id="filterProjectId"
        :preset-parent-id="presetParentId"
        @submitted="onFormSubmitted"
    />

    <el-dialog v-model="showDetail" :title="`详情 — ${detail?.title || ''}`" width="640px" top="6vh">
      <template v-if="detail">
        <el-descriptions :column="2" size="small" border>
          <el-descriptions-item label="类型">{{ detail.kindName }}</el-descriptions-item>
          <el-descriptions-item label="状态">{{ TASK_STATUS_MAP[detail.status]?.text || detail.status }}</el-descriptions-item>
          <el-descriptions-item label="业务状态">{{ workflowLabel(detail.kind, detail.workflowState) || '-' }}</el-descriptions-item>
          <el-descriptions-item label="优先级">{{ detail.priority }}</el-descriptions-item>
          <el-descriptions-item label="排期">{{ STRATEGY_LABEL[detail.schedule?.strategy || ''] || '-' }}</el-descriptions-item>
          <el-descriptions-item label="期望完成">{{ formatTime(detail.dueAt) }}</el-descriptions-item>
          <el-descriptions-item v-if="detail.mastery !== null && detail.mastery !== undefined" label="掌握度">{{ detail.mastery }}/5</el-descriptions-item>
          <el-descriptions-item v-if="detail.card" label="复习次数">{{ detail.card.reps }}（遗忘 {{ detail.card.lapses }}）</el-descriptions-item>
        </el-descriptions>

        <template v-if="detail.stats">
          <div class="tf-stats-row">
            <span>实例 {{ detail.stats.total }}</span>
            <span>完成 {{ detail.stats.completed }}</span>
            <span>待做 {{ detail.stats.pending }}</span>
            <span>取消 {{ detail.stats.cancelled }}</span>
            <span>跳过 {{ detail.stats.skipped }}</span>
            <span v-if="detail.stats.streak > 0" class="tf-streak">连续 {{ detail.stats.streak }} 天</span>
          </div>
        </template>

        <div v-if="detail.notes" class="tf-detail-notes">{{ detail.notes }}</div>

        <el-divider content-position="left">活动日志</el-divider>
        <div class="tf-events">
          <div v-for="e in detailEvents" :key="e.id" class="tf-event">
            <span class="text-secondary text-xs">{{ formatTime(e.createdAt) }}</span>
            <el-tag size="small" effect="plain">{{ EVENT_LABEL[e.type] || e.type }}</el-tag>
            <span v-if="e.payload?.from" class="text-xs">{{ e.payload.from }} → {{ e.payload.to }}</span>
            <span v-if="e.payload?.days" class="text-xs">+{{ e.payload.days }} 天</span>
            <span v-if="e.payload?.mastery !== undefined" class="text-xs">掌握度 {{ e.payload.mastery }}</span>
          </div>
          <CompactEmpty v-if="detailEvents.length === 0" description="暂无活动"/>
        </div>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.tf-tasks {
  display: flex;
  gap: var(--space-md);
  align-items: flex-start;
}

.tf-sidebar {
  width: 230px;
  flex-shrink: 0;
  border: 1px solid var(--borderColor-muted);
  border-radius: 8px;
  padding: var(--space-sm);
}

.tf-sidebar-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 4px;
}

.tf-sidebar-title {
  font-weight: 600;
  font-size: var(--font-sm);
}

.tf-tree-all {
  padding: 5px 8px;
  border-radius: 6px;
  cursor: pointer;
  font-size: var(--font-sm);
  margin-bottom: 4px;
}

.tf-tree-all:hover {
  background: var(--bgColor-neutral-muted);
}

.tf-tree-all.active {
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
  font-weight: 600;
}

.tf-tree-node {
  display: flex;
  justify-content: space-between;
  align-items: center;
  width: 100%;
  padding-right: 4px;
}

.tf-tree-ops {
  display: none;
}

.tf-tree-node:hover .tf-tree-ops {
  display: inline-flex;
}

.tf-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: var(--space-sm);
}

.tf-pager {
  display: flex;
  justify-content: flex-end;
}

.section-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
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
}

.tf-name {
  font-weight: 600;
}

.tf-stats-row {
  display: flex;
  gap: var(--space-md);
  margin-top: var(--space-sm);
  font-size: var(--font-sm);
  color: var(--fgColor-muted);
  flex-wrap: wrap;
}

.tf-streak {
  color: var(--el-color-success);
  font-weight: 600;
}

.tf-detail-notes {
  margin-top: var(--space-sm);
  font-size: var(--font-sm);
  white-space: pre-wrap;
  color: var(--fgColor-muted);
}

.tf-events {
  max-height: 32vh;
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.tf-event {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>