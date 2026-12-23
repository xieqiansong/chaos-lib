<script setup lang="ts">
// 定时任务界面（GitHub 风格重构）：
// 页面头承载「Cron 表达式校验器」；任务表精简列（名称 / Cron / 动作 / 启用 / 上次结果 / 下次执行）；
// 内置任务由表格改为响应式卡片网格；运行历史由居中弹窗改为右侧抽屉，避免遮挡任务表。
import {onMounted, onUnmounted, ref, watch} from 'vue'
import {showSuccess, showError, showWarning} from '@/utils/message'
import {resolveErrorMessage} from '@/api/error'
import {format as formatDate, formatDistanceToNowStrict, parseISO} from 'date-fns'
import {zhCN} from 'date-fns/locale'
import DataList from '@/components/DataList.vue'
import type {CrudAction, DataTableColumn, FormField} from '@/components/dataTable/types'
import {useCrudAction} from '@/composables/useCrudAction'
import {cronJobApi, type BuiltinTask, type CronJob, type CronJobRun} from './api'

// 兼容 App.vue 向动态视图透传的 search-text（本页用 DataTable 自带搜索，故未使用）
defineProps<{ searchText?: string }>()

type TagType = 'success' | 'danger' | 'info' | 'warning' | 'primary'

const actionTypeMap: Record<string, { text: string; type: TagType }> = {
  http: {text: 'HTTP', type: 'primary'},
  shell: {text: '命令', type: 'warning'},
}

const statusMap: Record<string, { text: string; type: TagType }> = {
  ok: {text: '成功', type: 'success'},
  failed: {text: '失败', type: 'danger'},
  '': {text: '—', type: 'info'},
}

const {run} = useCrudAction()

// 列表不渲染表头/列，这里只保留搜索需要的字段配置
const columns: DataTableColumn[] = [
  {field: 'Name', title: '名称', searchable: true, search: {placeholder: '搜索任务名称'}},
  {field: 'CronExpr', title: 'Cron', searchable: true, search: {placeholder: '如 */5 * * * *'}},
]

// 表单字段配置（与 columns 对应，驱动 DataTable 内置的 DataFormDialog）
const fields: FormField[] = [
  {field: 'Name', title: '任务名称', type: 'text', span: 12, required: true, placeholder: '请输入任务名称'},
  {
    field: 'ActionType', title: '动作类型', type: 'select', span: 12, defaultValue: 'http',
    options: [
      {label: 'HTTP 请求 / Webhook', value: 'http'},
      {label: '执行命令 / 脚本（预留）', value: 'shell'},
    ],
  },
  {
    field: 'CronExpr', title: 'Cron', type: 'text', required: true,
    placeholder: '5 字段(分 时 日 月 周)如 */5 * * * *；6 字段含秒如 */30 * * * * *',
  },
  {
    field: 'ActionConfig', title: '动作配置(JSON)', type: 'json', rows: 4,
    placeholder: 'http: {"method":"POST","url":"/api/system-jobs/sweep"}；shell: {"command":"echo hi"}',
  },
  {field: 'TimeoutSec', title: '超时(秒)', type: 'number', span: 8, min: 1, defaultValue: 30},
  {field: 'Enabled', title: '启用', type: 'switch', span: 8, defaultValue: true},
]

// 保留「新建 / 编辑 / 删除 + 运行 / 历史」；不单设「查看」，编辑弹窗已覆盖全部字段。
const enabledActions: CrudAction[] = ['create', 'edit', 'delete']

interface DataListRef {
  refresh: () => void
  onSwitchChange: (row: unknown, field: string, next: boolean) => Promise<void>
}

const tableRef = ref<DataListRef | null>(null)

// 启停：交给 cronJobApi 的自定义 setStatus（DataList 负责刷新与提示）
function onEnabledChange(row: CronJob, next: boolean) {
  return cronJobApi.setStatus(row.ID, next)
}

// 行内开关：复用 DataList 内置的开关动作控制器（switchHandler / 提示 / 刷新统一收口）
function onEnabledSwitch(row: CronJob, next: boolean) {
  return tableRef.value?.onSwitchChange(row, 'Enabled', next)
}

// 上次结果：GitHub 风格小圆点 + 文字
function lastStatusText(status: string): string {
  return statusMap[status ?? '']?.text || status || '未运行'
}
function lastStatusDot(status: string): string {
  const type = statusMap[status ?? '']?.type
  if (type === 'success') return 'is-success'
  if (type === 'danger') return 'is-danger'
  return 'is-muted'
}

// 立即执行一次（标准 CRUD 之外的动作）：走 useCrudAction，失败提示与刷新统一收敛
function runJob(row: CronJob) {
  return run(async () => {
    const runRes = await cronJobApi.run(row.ID)
    if (runRes?.Success) showSuccess('执行成功')
    else showWarning('执行失败，可查看运行历史')
  }, {
    error: '触发失败',
    onDone: () => tableRef.value?.refresh(),
  })
}

// 运行历史（标准 CRUD 之外的只读抽屉）
const showHistory = ref(false)
const historyJobName = ref('')
const runs = ref<CronJobRun[]>([])
const runsLoading = ref(false)

async function openHistory(row: CronJob) {
  historyJobName.value = row.Name
  showHistory.value = true
  runsLoading.value = true
  try {
    const res = await cronJobApi.runs(row.ID, {page: 1, page_size: 50})
    runs.value = res?.list ?? []
  } catch (e: unknown) {
    showError(resolveErrorMessage(e, '加载历史失败'))
    runs.value = []
  } finally {
    runsLoading.value = false
  }
}

// cron 表达式校验（页面头）：输入后防抖调用 /preview
const previewExpr = ref('')
const previewValid = ref<boolean | null>(null)
const previewError = ref('')
const previewRuns = ref<string[]>([])
const previewLoading = ref(false)
let previewTimer: ReturnType<typeof setTimeout> | null = null

async function runPreview() {
  const expr = previewExpr.value.trim()
  if (!expr) {
    previewValid.value = null
    previewError.value = ''
    previewRuns.value = []
    return
  }
  previewLoading.value = true
  try {
    const res = await cronJobApi.preview(expr, 5)
    previewValid.value = !!res?.valid
    previewError.value = res?.valid ? '' : (res?.error || '表达式无效')
    previewRuns.value = (res?.nextRuns ?? []).map((s: string) => fmtTime(s))
  } catch (e: unknown) {
    previewValid.value = false
    previewError.value = resolveErrorMessage(e, '校验失败')
    previewRuns.value = []
  } finally {
    previewLoading.value = false
  }
}

watch(previewExpr, () => {
  if (previewTimer) clearTimeout(previewTimer)
  previewTimer = setTimeout(runPreview, 300)
})

onUnmounted(() => {
  if (previewTimer) clearTimeout(previewTimer)
})

function fmtTime(s: string | null): string {
  if (!s) return '—'
  const d = parseISO(s)
  if (isNaN(d.getTime())) return s
  return formatDate(d, 'yyyy-MM-dd HH:mm:ss')
}

// 相对时间（GitHub 风格）：卡片上显示「3 分钟前 / 15 秒后」，完整时间放 title
function relativeTime(s: string | null): string {
  if (!s) return '—'
  const d = parseISO(s)
  if (isNaN(d.getTime())) return s
  return formatDistanceToNowStrict(d, {addSuffix: true, locale: zhCN})
}

function fmtClock(s: string | null): string {
  if (!s) return '—'
  const d = parseISO(s)
  if (isNaN(d.getTime())) return s
  return formatDate(d, 'HH:mm:ss')
}

function duration(start: string, end: string | null): string {
  const s = parseISO(start).getTime()
  const e = end ? parseISO(end).getTime() : Date.now()
  const ms = Math.max(0, e - s)
  if (ms < 1000) return ms + 'ms'
  return (ms / 1000).toFixed(1) + 's'
}

function fmtDurationMs(ms: number): string {
  if (!ms) return '—'
  if (ms < 1000) return ms + 'ms'
  return (ms / 1000).toFixed(1) + 's'
}

// 内置任务（只读）：由插件在代码中声明，后端 scheduler 统一运行，不落库。
const builtinTasks = ref<BuiltinTask[]>([])
const builtinLoading = ref(false)

async function loadBuiltin() {
  builtinLoading.value = true
  try {
    builtinTasks.value = await cronJobApi.builtinList()
  } catch (e: unknown) {
    showError(resolveErrorMessage(e, '加载内置任务失败'))
    builtinTasks.value = []
  } finally {
    builtinLoading.value = false
  }
}

onMounted(loadBuiltin)

// 动作配置（JSON 文本）在表格里的摘要：http 显示「方法 URL」，命令显示命令本身
function actionSummary(row: CronJob): string {
  try {
    const cfg = JSON.parse(row.ActionConfig || '{}') as {method?: string; url?: string; command?: string}
    if (row.ActionType === 'http') return `${cfg.method || 'GET'} ${cfg.url || ''}`.trim()
    return cfg.command || row.ActionConfig
  } catch {
    return row.ActionConfig
  }
}
</script>

<template>
  <div class="cronjob-view">
    <div class="page-head">
      <div>
        <h1 class="page-title">定时任务</h1>
        <p class="page-subtitle">周期性 HTTP 请求或命令，可手动运行并查看历史</p>
      </div>
      <div class="cron-check">
        <el-input
            v-model="previewExpr"
            placeholder="校验 Cron 表达式，如 */5 * * * * *"
            style="width: 240px"
            size="small"
            clearable
        />
        <el-button size="small" :loading="previewLoading" @click="runPreview">校验</el-button>
        <div v-if="previewExpr" class="cron-preview" :class="{ invalid: previewValid === false }">
          <template v-if="previewValid === false">
            <span class="cron-preview-error">{{ previewError || '表达式无效' }}</span>
          </template>
          <template v-else-if="previewValid">
            <span class="cron-preview-label">未来触发</span>
            <span v-for="t in previewRuns" :key="t" class="cron-preview-time">{{ t }}</span>
          </template>
        </div>
      </div>
    </div>

    <DataList
        ref="tableRef"
        :columns="columns"
        :api="cronJobApi"
        :fields="fields"
        title="定时任务"
        row-key="ID"
        :switch-handler="onEnabledChange"
        :enabled-actions="enabledActions"
    >
      <template #row="{ row }">
        <div class="gh-item-title-line">
          <span class="gh-item-name">{{ row.Name }}</span>
          <el-tag size="small" :type="actionTypeMap[row.ActionType]?.type || 'info'" effect="plain">
            {{ actionTypeMap[row.ActionType]?.text || row.ActionType }}
          </el-tag>
          <span class="gh-status">
            <span class="status-dot" :class="lastStatusDot(row.LastStatus)"></span>
            {{ lastStatusText(row.LastStatus) }}
          </span>
        </div>
        <div class="gh-item-meta">
          <span class="cj-cron font-mono">{{ row.CronExpr }}</span>
          <span class="cj-config" :title="actionSummary(row)">{{ actionSummary(row) }}</span>
          <span v-if="row.LastRunAt" :title="fmtTime(row.LastRunAt)">上次 {{ relativeTime(row.LastRunAt) }}</span>
          <span v-if="!row.Enabled">已停用</span>
          <span v-else :title="fmtTime(row.NextRun)">下次 {{ fmtTime(row.NextRun) }}</span>
        </div>
      </template>

      <template #actions="{ row }">
        <el-switch
            :model-value="row.Enabled"
            size="small"
            @update:model-value="(v: boolean) => onEnabledSwitch(row, v)"
        />
        <el-button size="small" type="primary" text @click="runJob(row)">运行</el-button>
        <el-button size="small" text @click="openHistory(row)">历史</el-button>
      </template>
    </DataList>

    <section class="builtin-tasks">
      <div class="section-head">
        <div>
          <h2 class="section-title">内置任务</h2>
          <p class="section-subtitle">随代码发布，只读</p>
        </div>
        <el-button size="small" text :loading="builtinLoading" @click="loadBuiltin">刷新</el-button>
      </div>

      <div v-loading="builtinLoading" class="builtin-list">
        <article v-for="t in builtinTasks" :key="t.Name" class="builtin-card">
          <div class="builtin-card-head">
            <span class="builtin-name">{{ t.Name }}</span>
            <el-tag v-if="t.Running" size="small" type="warning">运行中</el-tag>
            <el-tag v-else-if="t.LastStatus === 'failed'" size="small" type="danger">失败</el-tag>
            <el-tag v-else size="small" type="success">正常</el-tag>
          </div>
          <div class="builtin-card-meta">
            <span class="builtin-cron font-mono">{{ t.Cron }}</span>
            <span :title="fmtTime(t.LastRunAt)">上次 {{ relativeTime(t.LastRunAt) }}</span>
            <span>耗时 {{ fmtDurationMs(t.LastDurationMs) }}</span>
            <span class="text-secondary" :title="fmtTime(t.NextRun)">下次 {{ fmtClock(t.NextRun) }}</span>
          </div>
          <div v-if="t.LastStatus === 'failed' && t.LastError" class="builtin-error">{{ t.LastError }}</div>
        </article>
        <div v-if="!builtinLoading && !builtinTasks.length" class="tree-empty">暂无内置任务</div>
      </div>

      <p class="builtin-hint text-secondary text-xs">
        内置任务随代码发布；未启用时仍按计划触发但内部直接跳过，执行失败只记录状态，不影响其它任务。
      </p>
    </section>

    <el-drawer v-model="showHistory" :title="`运行历史 — ${historyJobName}`" size="640px" direction="rtl">
      <el-table :data="runs" v-loading="runsLoading" size="small">
        <el-table-column label="时间" width="170">
          <template #default="{ row }">{{ fmtTime(row.StartedAt) }}</template>
        </el-table-column>
        <el-table-column label="耗时" width="90">
          <template #default="{ row }">{{ duration(row.StartedAt, row.FinishedAt) }}</template>
        </el-table-column>
        <el-table-column label="结果" width="80">
          <template #default="{ row }">
            <el-tag size="small" :type="row.Success ? 'success' : 'danger'">{{ row.Success ? '成功' : '失败' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="输出 / 错误">
          <template #default="{ row }">
            <pre class="run-output">{{ row.Success ? row.Output : (row.Error || row.Output) }}</pre>
          </template>
        </el-table-column>
      </el-table>
    </el-drawer>
  </div>
</template>

<style scoped>
.cronjob-view :deep(.compact-empty) {
  min-height: 88px;
  padding: var(--space-md);
}

.cron-check {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  flex-wrap: wrap;
  max-width: 480px;
}

.cron-preview {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  flex-wrap: wrap;
  width: 100%;
  margin-top: var(--space-xs);
}

.cron-preview-label {
  font-size: var(--font-xs);
  color: var(--el-text-color-secondary);
}

.cron-preview-time {
  font-family: var(--font-mono);
  font-size: var(--font-xs);
  color: var(--el-text-color-regular);
}

.cron-preview-error {
  font-size: var(--font-xs);
  color: var(--el-color-danger);
}

.cj-cron {
  padding: 0 6px;
  border: 1px solid var(--borderColor-default);
  border-radius: var(--radius-sm);
  background: var(--bgColor-muted);
  color: var(--fgColor-default);
  font-size: var(--font-xs);
  line-height: 18px;
}

.cj-config {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 460px;
  font-family: var(--font-mono);
  font-size: var(--font-xs);
}

.run-output {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-all;
  font-size: var(--font-xs);
  max-height: 160px;
  overflow: auto;
  background: var(--el-fill-color-light, #f5f7fa);
  padding: 6px 8px;
  border-radius: 4px;
}

.builtin-tasks {
  margin-top: var(--space-xl);
}

.builtin-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
  gap: var(--space-md);
}

.builtin-card {
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--radius-lg);
  background: var(--el-bg-color);
  padding: var(--space-md);
}

.builtin-card-head {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  margin-bottom: var(--space-sm);
}

.builtin-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-weight: 600;
  font-size: var(--font-base);
  color: var(--el-text-color-primary);
}

.builtin-cron {
  padding: 0 6px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--radius-sm);
  background: var(--el-fill-color-light);
  color: var(--el-text-color-regular);
}

.builtin-card-meta {
  display: flex;
  align-items: center;
  gap: var(--space-md);
  flex-wrap: wrap;
  font-size: var(--font-xs);
  color: var(--el-text-color-secondary);
}

.builtin-error {
  margin-top: var(--space-sm);
  font-size: var(--font-xs);
  color: var(--el-color-danger);
  background: var(--el-color-danger-light-9);
  border-radius: var(--radius-sm);
  padding: 6px 8px;
  word-break: break-all;
}

.builtin-hint {
  margin-top: var(--space-md);
}
</style>
