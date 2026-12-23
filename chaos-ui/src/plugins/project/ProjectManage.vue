<script setup lang="ts">
// 项目管理（GitHub master-detail）：左栏项目组条目列表（点击切换），右栏所选组的项目条目列表。
// 左侧标准 CRUD 由 DataList + projectGroupApi 驱动；右侧自定义取数（已认领 + 磁盘未认领），
// 认领 / 移动 / 访问 / 复制路径 / 删除等动作经 #actions 插槽注入，保持基线纯净。
import {computed, onMounted, ref} from 'vue'
import {format} from 'date-fns'
import DataList from '@/components/DataList.vue'
import DataFormDialog from '@/components/DataFormDialog.vue'
import type {CrudAction, DataTableApiParams, DataTableColumn, FormField, FormValue} from '@/components/dataTable/types'
import {useCrudAction} from '@/composables/useCrudAction'
import {defaultForm} from '@/composables/useFormDefaults'
import {showError, showSuccess, showWarning} from '@/utils/message'
import {projectGroupApi} from './projectGroup'
import {type Project, projectApi} from './api'
import {buildProjectQuery} from './projectQuery'
import {useProjectSelection} from './useProjectSelection'

interface DataListRef {
  refresh: () => void
}

const projectsTable = ref<DataListRef | null>(null)
const {
  selectedGroupId,
  groupsForMove,
  onGroupClick,
  onGroupsLoaded,
  loadGroupsForMove,
} = useProjectSelection(projectsTable)

// ── 左：项目组（标准 CRUD）──
// 列表不渲染表头/列，只保留搜索与排序字段；左栏较窄不提供「查看」
const groupColumns: DataTableColumn[] = [
  {field: 'Name', title: '名称', searchable: true, search: {placeholder: '搜索项目组名称'}},
  {field: 'OrderNum', title: '排序', sortable: true},
]
const groupEnabledActions: CrudAction[] = ['create', 'edit', 'delete']
const groupFields: FormField[] = [
  {field: 'Name', title: '组名称', type: 'text', required: true, span: 24, placeholder: '项目组名称'},
  {field: 'OrderNum', title: '排序', type: 'number', span: 24, min: 0},
  {field: 'AbsolutePath', title: '根目录', type: 'text', required: true, span: 24, placeholder: '绝对路径，如 D:/code/mygroup'},
  {field: 'Remark', title: '备注', type: 'textarea', rows: 2, span: 24, placeholder: '可选备注'},
]

// ── 右：项目（自定义取数 + 动作插槽）──
const projectColumns: DataTableColumn[] = [
  {field: 'Name', title: '名称', searchable: true, search: {placeholder: '搜索项目名称'}},
]
// 编辑弹窗字段（仅允许改名称 / Git / 备注，路径经移动流程改写）
const projectEditFields: FormField[] = [
  {field: 'Name', title: '名称', type: 'text', required: true, span: 24, placeholder: '项目名称'},
  {field: 'GitURL', title: 'Git 地址', type: 'text', span: 24, placeholder: '可选 Git 仓库地址'},
  {field: 'Remark', title: '备注', type: 'textarea', rows: 2, span: 24, placeholder: '可选备注'},
]
// 新建弹窗字段（需指定所属组下的路径）
const projectCreateFields: FormField[] = [
  {field: 'Name', title: '名称', type: 'text', span: 12, placeholder: '留空取目录名'},
  {field: 'AbsolutePath', title: '绝对路径', type: 'text', span: 12, placeholder: '与相对路径二选一'},
  {field: 'RelativePath', title: '相对路径', type: 'text', span: 12, placeholder: '相对组根目录，如 proj'},
  {field: 'GitURL', title: 'Git 地址', type: 'text', span: 12, placeholder: '可选'},
  {field: 'Remark', title: '备注', type: 'textarea', rows: 2, span: 24, placeholder: '可选备注'},
]

// 已认领项目用数据库 ID；磁盘未认领目录后端 ID 均为 0，用绝对路径保证行 key 唯一
function projectRowKey(row: Project): string | number {
  return row.Claimed && row.ID ? row.ID : `unclaimed:${row.AbsolutePath}`
}

// 自定义取数：仅返回所选组的项目（合并已认领 + 未认领）；未选组则返回空。
async function projectsFetch(params: DataTableApiParams) {
  if (selectedGroupId.value == null) return {rows: [], total: 0}
  const query = buildProjectQuery(params, selectedGroupId.value)
  // v1 动作：query 走信封 meta，后端 listProjects 经 MetaToQuery 桥接为查询参数读取
  const res = await projectApi.listProjects(query)
  const rows = res?.list ?? res?.items ?? res?.rows ?? []
  const total = res?.pagination?.total ?? res?.total ?? rows.length
  return {rows, total}
}

// ── 弹窗状态 ──
const showCreate = ref(false)
const showEdit = ref(false)
const showDetail = ref(false)
const showMove = ref(false)
// 写操作统一走动作控制器：确认 → 请求 → 提示 → 刷新；saving 直接驱动弹窗按钮的 loading
const {running: saving, run} = useCrudAction()
const form = ref<Record<string, FormValue>>({})
const editId = ref(0)
const detailItem = ref<Project | null>(null)
const moveForm = ref({TargetGroupID: 0, TargetRelativePath: ''})
const moveId = ref(0)

function openCreateProject() {
  if (selectedGroupId.value == null) {
    showWarning('请先选择左侧项目组')
    return
  }
  form.value = defaultForm(projectCreateFields) as Record<string, FormValue>
  showCreate.value = true
}

function openEditProject(row: Project) {
  editId.value = row.ID
  form.value = {Name: row.Name, GitURL: row.GitURL ?? '', Remark: row.Remark ?? ''}
  showEdit.value = true
}

function openDetail(row: Project) {
  detailItem.value = row
  showDetail.value = true
}

function openMove(row: Project) {
  moveId.value = row.ID
  moveForm.value = {TargetGroupID: row.GroupID, TargetRelativePath: row.RelativePath}
  showMove.value = true
}

// 右表为自定义取数，统一经 ref 触发刷新
function refreshProjects() {
  projectsTable.value?.refresh()
}

async function saveCreate() {
  await run(() => projectApi.create({
    GroupID: selectedGroupId.value!,
    ...(form.value as unknown as Partial<Project>),
  }), {
    success: '创建成功',
    error: '创建失败',
    onDone: () => {
      showCreate.value = false
      refreshProjects()
    },
  })
}

async function saveEdit() {
  const data = form.value as unknown as Partial<Project>
  await run(() => projectApi.update(editId.value, {
    Name: data.Name ?? '',
    GitURL: data.GitURL || null,
    Remark: data.Remark || null,
  }), {
    success: '更新成功',
    error: '更新失败',
    onDone: () => {
      showEdit.value = false
      refreshProjects()
    },
  })
}

async function doMove() {
  await run(() => projectApi.move(moveId.value, moveForm.value.TargetGroupID, moveForm.value.TargetRelativePath || undefined), {
    success: '移动成功',
    error: '移动失败',
    onDone: () => {
      showMove.value = false
      refreshProjects()
    },
  })
}

async function claimProject(row: Project) {
  await run(() => projectApi.claim({
    GroupID: row.GroupID,
    Name: row.Name,
    AbsolutePath: row.AbsolutePath,
    RelativePath: row.RelativePath,
  }), {
    success: '认领成功',
    error: '认领失败',
    onDone: refreshProjects,
  })
}

async function accessProject(row: Project) {
  await run(() => projectApi.access(row.ID), {
    error: '访问失败',
    onDone: refreshProjects,
  })
}

async function deleteProject(row: Project) {
  await run(() => projectApi.remove(row.ID), {
    confirm: `将永久删除项目「${row.Name}」及其磁盘目录，此操作不可恢复，确定继续？`,
    confirmTitle: '删除项目',
    confirmButtonText: '删除',
    confirmButtonClass: 'el-button--danger',
    type: 'warning',
    success: '删除成功',
    error: '删除失败',
    onDone: refreshProjects,
  })
}

// 复制项目绝对路径到剪贴板（后端以服务运行，无桌面会话，无法直接打开资源管理器）
async function copyPath(p: Project) {
  if (!p.AbsolutePath) return
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(p.AbsolutePath)
    } else {
      const ta = document.createElement('textarea')
      ta.value = p.AbsolutePath
      ta.style.position = 'fixed'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.select()
      document.execCommand('copy')
      document.body.removeChild(ta)
    }
    showSuccess('已复制路径：' + p.AbsolutePath)
  } catch {
    showError('复制失败，请手动复制：' + p.AbsolutePath)
  }
}

// 详情弹窗：复用通用表单弹窗的查看模式（字段只读），底部操作经 #footer 插槽注入。
const projectDetailFields: FormField[] = [
  {field: 'ClaimedText', title: '状态', type: 'text', span: 24},
  {field: 'Name', title: '名称', type: 'text', span: 24},
  {field: 'AbsolutePath', title: '绝对路径', type: 'text', span: 24},
  {field: 'RelativePath', title: '相对路径', type: 'text', span: 24},
  {field: 'GitURL', title: 'Git 地址', type: 'text', span: 24},
  {field: 'Remark', title: '备注', type: 'textarea', rows: 2, span: 24},
  {field: 'CreatedAtText', title: '添加时间', type: 'text', span: 24},
  {field: 'LastAccessedAtText', title: '上次访问', type: 'text', span: 24},
]

// 派生展示值：状态与时间列在详情里以可读文本呈现（原实体字段保持原样给其它动作使用）
const detailForm = computed<Record<string, FormValue>>(() => {
  const p = detailItem.value
  if (!p) return {}
  return {
    ...p,
    ClaimedText: p.Claimed ? '已认领' : '未认领',
    CreatedAtText: formatTime(p.CreatedAt),
    LastAccessedAtText: formatTime(p.LastAccessedAt),
  }
})

function formatTime(value: string | null | undefined): string {
  if (!value) return '—'
  const d = new Date(value)
  if (isNaN(d.getTime())) return '—'
  return format(d, 'yyyy-MM-dd HH:mm:ss')
}

onMounted(() => {
  void loadGroupsForMove()
})
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1 class="page-title">项目管理</h1>
        <p class="page-subtitle">左侧选择项目组，右侧查看、认领与管理该组下的项目</p>
      </div>
    </div>

    <div class="project-layout">
      <!-- 左：项目组 -->
      <section class="project-groups">
        <DataList
            :api="projectGroupApi"
            :columns="groupColumns"
            :fields="groupFields"
            title="项目组"
            row-key="ID"
            persist-page-size="project-groups"
            :enabled-actions="groupEnabledActions"
            :default-sort="{field: 'OrderNum', order: 'ascending'}"
            clickable
            :active-key="selectedGroupId"
            @row-click="onGroupClick"
            @loaded="onGroupsLoaded"
        >
          <template #row="{ row }">
            <div class="gh-item-title-line">
              <span class="gh-item-name">{{ row.Name }}</span>
            </div>
            <div class="gh-item-meta">
              <span class="gh-item-desc font-mono" :title="row.AbsolutePath">{{ row.AbsolutePath }}</span>
              <span v-if="row.Remark" class="gh-item-desc">{{ row.Remark }}</span>
            </div>
          </template>
        </DataList>
      </section>

      <!-- 右：项目 -->
      <section class="project-projects">
        <DataList
            ref="projectsTable"
            :api="projectsFetch"
            :enabled="selectedGroupId != null"
            :columns="projectColumns"
            title="项目"
            :row-key="projectRowKey"
            persist-page-size="projects"
        >
          <template #toolbar>
            <el-button size="small" type="primary" :disabled="selectedGroupId == null" @click="openCreateProject">
              + 新建项目
            </el-button>
          </template>
          <template #row="{ row }">
            <div class="gh-item-title-line">
              <span class="status-dot" :class="row.Claimed ? 'is-success' : 'is-warning'"></span>
              <span class="gh-item-name">{{ row.Name }}</span>
              <span class="gh-status">{{ row.Claimed ? '已认领' : '未认领' }}</span>
            </div>
            <div class="gh-item-meta">
              <span class="gh-item-desc font-mono" :title="row.AbsolutePath">{{ row.AbsolutePath }}</span>
              <span v-if="row.Remark" class="gh-item-desc">{{ row.Remark }}</span>
            </div>
          </template>
          <template #actions="{ row }">
            <template v-if="row.Claimed">
              <el-button size="small" text @click="openDetail(row)">详情</el-button>
              <el-button size="small" text type="primary" @click="openEditProject(row)">编辑</el-button>
              <el-button size="small" text @click="copyPath(row)">复制路径</el-button>
            </template>
            <el-button v-else size="small" type="success" text @click="claimProject(row)">认领</el-button>
          </template>
        </DataList>
      </section>
    </div>

    <!-- 新建项目 -->
    <DataFormDialog
        v-model="showCreate"
        title="新建项目"
        mode="create"
        :fields="projectCreateFields"
        :form="form"
        :saving="saving"
        @save="saveCreate"
    />

    <!-- 编辑项目 -->
    <DataFormDialog
        v-model="showEdit"
        title="编辑项目"
        mode="edit"
        :fields="projectEditFields"
        :form="form"
        :saving="saving"
        @save="saveEdit"
    />

    <!-- 详情：复用通用表单弹窗的查看模式，底部操作经 #footer 插槽注入 -->
    <DataFormDialog
        v-model="showDetail"
        title="项目详情"
        mode="view"
        :fields="projectDetailFields"
        :form="detailForm"
    >
      <template #footer>
        <template v-if="detailItem">
          <template v-if="detailItem.Claimed">
            <el-button size="small" @click="accessProject(detailItem); showDetail = false">访问</el-button>
            <el-button size="small" @click="copyPath(detailItem); showDetail = false">复制路径</el-button>
            <el-button size="small" @click="openMove(detailItem); showDetail = false">移动</el-button>
            <el-button size="small" @click="openEditProject(detailItem); showDetail = false">编辑</el-button>
            <el-button size="small" type="danger" @click="deleteProject(detailItem); showDetail = false">删除</el-button>
          </template>
          <el-button v-else type="success" size="small" @click="claimProject(detailItem); showDetail = false">认领</el-button>
        </template>
        <el-button size="small" @click="showDetail = false">关闭</el-button>
      </template>
    </DataFormDialog>

    <!-- 移动 -->
    <el-dialog v-model="showMove" title="移动项目" width="600px">
      <el-form :model="moveForm" label-width="100px">
        <el-form-item label="目标项目组">
          <el-select v-model="moveForm.TargetGroupID" placeholder="选择目标项目组" style="width: 100%">
            <el-option v-for="g in groupsForMove" :key="g.ID" :label="g.Name" :value="g.ID"/>
          </el-select>
        </el-form-item>
        <el-form-item label="目标相对路径">
          <el-input v-model="moveForm.TargetRelativePath" placeholder="相对目标组根目录的路径，如 proj 或 sub/proj"/>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showMove = false">取消</el-button>
        <el-button type="primary" @click="doMove">移动</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.project-layout {
  display: grid;
  grid-template-columns: minmax(300px, 380px) minmax(0, 1fr);
  gap: var(--space-lg);
  align-items: start;
}

.project-groups,
.project-projects {
  min-width: 0;
}

/* 左栏较窄：过滤表单字段收紧，避免输入框把按钮挤到第二行 */
.project-groups :deep(.datalist-filters .el-form-item) {
  margin-right: var(--space-sm);
}

.project-groups :deep(.datalist-filters .el-input) {
  width: 140px !important;
}

@media (max-width: 960px) {
  .project-layout {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
