<script setup lang="ts">
// 任务表单：类型元数据驱动（排期默认值 / 业务状态初值），创建与编辑共用。
import {computed, reactive, ref, watch} from 'vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {taskflowApi, type CreateTaskPayload, type ProjectView, type TaskView, type UpdateTaskPayload} from './api'
import {PRIORITY_OPTIONS, STRATEGY_LABEL, useTaskTypes} from './useTypes'

const props = defineProps<{
  modelValue: boolean
  mode: 'create' | 'edit'
  task?: TaskView | null
  projects: ProjectView[]
  parentOptions: TaskView[]
  presetProjectId?: number | null
  presetParentId?: number | null
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'submitted'): void
}>()

const {types, byKind} = useTaskTypes()
const {run, running} = useCrudAction()

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

const form = reactive({
  kind: 'todo',
  title: '',
  notes: '',
  priority: 'P2',
  dueAt: '' as string | null,
  projectId: null as number | null,
  parentId: null as number | null,
  workflowState: '',
  link: '',
  rawLink: '',
  strategy: 'manual',
  cronExpr: '',
  intervalDays: null as number | null,
  intervalHours: null as number | null,
  intervalMinutes: null as number | null,
  missPolicy: 'catch_up',
  lookahead: 1,
  startNow: false,
})

const kindMeta = computed(() => byKind.value[form.kind])
const strategyOptions = Object.entries(STRATEGY_LABEL).map(([value, label]) => ({value, label}))

// 父任务选择：搜索式限量渲染，避免数千选项一次性进 DOM
const parentQuery = ref('')
function filterParents(q: string) {
  parentQuery.value = q
}
const parentChoices = computed(() => {
  const all = props.parentOptions.filter((x) => x.id !== props.task?.id)
  const q = parentQuery.value.trim().toLowerCase()
  const matched = q
      ? all.filter((x) => x.title.toLowerCase().includes(q) || String(x.id) === q)
      : all
  const limited = matched.slice(0, 50)
  // 编辑时当前父任务若不在前 50 条，补充进来保证回显
  if (form.parentId != null && !limited.some((x) => x.id === form.parentId)) {
    const current = all.find((x) => x.id === form.parentId)
    if (current) limited.unshift(current)
  }
  return limited
})

watch(() => props.modelValue, (open) => {
  if (!open) return
  parentQuery.value = ''
  if (props.mode === 'edit' && props.task) {
    const t = props.task
    form.kind = t.kind
    form.title = t.title
    form.notes = t.notes
    form.priority = t.priority
    form.dueAt = t.dueAt ?? ''
    form.projectId = t.projectId
    form.parentId = t.parentId
    form.workflowState = t.workflowState
    form.link = t.link
    form.rawLink = t.rawLink
    const s = t.schedule
    form.strategy = s?.strategy ?? 'manual'
    form.cronExpr = String(s?.params?.cronExpr ?? '')
    form.intervalDays = (s?.params?.days as number) ?? null
    form.intervalHours = (s?.params?.hours as number) ?? null
    form.intervalMinutes = (s?.params?.minutes as number) ?? null
    form.missPolicy = s?.missPolicy ?? 'catch_up'
    form.lookahead = s?.lookahead ?? 1
  } else {
    form.kind = 'todo'
    form.title = ''
    form.notes = ''
    form.priority = 'P2'
    form.dueAt = ''
    form.projectId = props.presetProjectId ?? null
    form.parentId = props.presetParentId ?? null
    form.link = ''
    form.rawLink = ''
    form.cronExpr = ''
    form.intervalDays = null
    form.intervalHours = null
    form.intervalMinutes = null
    form.missPolicy = 'catch_up'
    form.lookahead = 1
    form.startNow = false
    applyKindDefaults()
  }
})

function applyKindDefaults() {
  const meta = byKind.value[form.kind]
  form.strategy = meta?.defaultStrategy ?? 'manual'
  form.workflowState = meta?.workflow?.initial ?? ''
}

function onKindChange() {
  applyKindDefaults()
}

function buildSchedule() {
  const params: Record<string, unknown> = {}
  if (form.strategy === 'cron') {
    params.cronExpr = form.cronExpr.trim()
  } else if (form.strategy === 'interval') {
    if (form.intervalDays != null) params.days = form.intervalDays
    if (form.intervalHours != null) params.hours = form.intervalHours
    if (form.intervalMinutes != null) params.minutes = form.intervalMinutes
  }
  return {strategy: form.strategy, params, lookahead: form.lookahead, missPolicy: form.missPolicy}
}

function submit() {
  if (!form.title.trim()) {
    return
  }
  if (props.mode === 'edit' && props.task) {
    const payload: UpdateTaskPayload = {
      title: form.title.trim(),
      notes: form.notes,
      priority: form.priority,
      dueAt: form.dueAt || null,
      projectId: form.projectId,
      parentId: form.parentId,
      link: form.link,
      rawLink: form.rawLink,
      schedule: buildSchedule(),
    }
    run(() => taskflowApi.tasks.update(props.task!.id, payload), {
      success: '已保存',
      onDone: () => {
        visible.value = false
        emit('submitted')
      },
    })
  } else {
    const payload: CreateTaskPayload = {
      kind: form.kind,
      title: form.title.trim(),
      notes: form.notes,
      priority: form.priority,
      dueAt: form.dueAt || null,
      projectId: form.projectId,
      parentId: form.parentId,
      workflowState: form.workflowState || undefined,
      link: form.link,
      rawLink: form.rawLink,
      schedule: buildSchedule(),
      startNow: form.startNow,
    }
    run(() => taskflowApi.tasks.create(payload), {
      success: '已创建',
      onDone: () => {
        visible.value = false
        emit('submitted')
      },
    })
  }
}
</script>

<template>
  <el-dialog
      v-model="visible"
      :title="mode === 'edit' ? '编辑任务' : (presetParentId ? '添加子任务' : '新建任务')"
      width="620px"
      top="5vh"
  >
    <el-form label-width="90px" size="small">
      <el-form-item label="类型" required>
        <el-select v-model="form.kind" :disabled="mode === 'edit'" style="width: 200px" @change="onKindChange">
          <el-option v-for="t in types" :key="t.kind" :label="t.name" :value="t.kind">
            <span>{{ t.name }}</span>
            <span class="text-secondary text-xs" style="margin-left: 8px">{{ t.description }}</span>
          </el-option>
        </el-select>
        <span v-if="kindMeta" class="text-secondary text-xs" style="margin-left: 8px">{{ kindMeta.description }}</span>
      </el-form-item>
      <el-form-item label="标题" required>
        <el-input v-model="form.title" placeholder="任务标题" maxlength="300"/>
      </el-form-item>
      <el-form-item label="备注">
        <el-input v-model="form.notes" type="textarea" :rows="2"/>
      </el-form-item>
      <el-form-item label="项目">
        <el-select v-model="form.projectId" clearable placeholder="不挂项目" style="width: 220px">
          <el-option v-for="p in projects" :key="p.id" :label="p.name" :value="p.id"/>
        </el-select>
      </el-form-item>
      <el-form-item label="父任务">
        <el-select
            v-model="form.parentId"
            clearable
            filterable
            :filter-method="filterParents"
            placeholder="无（输入标题搜索）"
            style="width: 280px"
        >
          <el-option
              v-for="t in parentChoices"
              :key="t.id"
              :label="`#${t.id} ${t.title}`"
              :value="t.id"
          />
        </el-select>
      </el-form-item>
      <el-form-item label="优先级">
        <el-select v-model="form.priority" style="width: 140px">
          <el-option v-for="p in PRIORITY_OPTIONS" :key="p.value" :label="p.label" :value="p.value"/>
        </el-select>
      </el-form-item>
      <el-form-item label="期望完成">
        <el-date-picker
            v-model="form.dueAt"
            type="datetime"
            placeholder="选择时间"
            value-format="YYYY-MM-DDTHH:mm:ssZ"
            style="width: 220px"
        />
      </el-form-item>
      <el-form-item v-if="mode === 'create'" label="立即开启">
        <el-checkbox v-model="form.startNow">创建后即排期并进入待办</el-checkbox>
        <span v-if="!form.startNow" class="text-secondary text-xs">未开启的任务不排期，可在列表点「开启」</span>
      </el-form-item>
      <el-form-item v-if="mode === 'create' && kindMeta?.workflow" label="初始状态">
        <el-select v-model="form.workflowState" style="width: 180px">
          <el-option
              v-for="s in kindMeta.workflow.states"
              :key="s.key"
              :label="s.label"
              :value="s.key"
          />
        </el-select>
      </el-form-item>

      <el-divider content-position="left">排期</el-divider>
      <el-form-item label="策略">
        <el-select v-model="form.strategy" style="width: 160px">
          <el-option v-for="s in strategyOptions" :key="s.value" :label="s.label" :value="s.value"/>
        </el-select>
      </el-form-item>
      <el-form-item v-if="form.strategy === 'cron'" label="cron">
        <el-input v-model="form.cronExpr" placeholder="分 时 日 月 周，如 0 9 * * *" style="width: 240px"/>
      </el-form-item>
      <template v-if="form.strategy === 'interval'">
        <el-form-item label="间隔">
          <el-input-number v-model="form.intervalDays" :min="0" placeholder="天" controls-position="right" style="width: 100px"/>
          <span class="tf-unit">天</span>
          <el-input-number v-model="form.intervalHours" :min="0" placeholder="时" controls-position="right" style="width: 100px"/>
          <span class="tf-unit">时</span>
          <el-input-number v-model="form.intervalMinutes" :min="0" placeholder="分" controls-position="right" style="width: 100px"/>
          <span class="tf-unit">分</span>
        </el-form-item>
      </template>
      <el-form-item v-if="form.strategy !== 'manual'" label="过期处理">
        <el-select v-model="form.missPolicy" style="width: 200px">
          <el-option label="保留为逾期（catch_up）" value="catch_up"/>
          <el-option label="自动跳过（skip）" value="skip"/>
        </el-select>
        <el-input-number v-model="form.lookahead" :min="1" :max="10" size="small" style="width: 100px; margin-left: 12px"/>
        <span class="text-secondary text-xs" style="margin-left: 6px">预生成实例数</span>
      </el-form-item>

      <el-divider content-position="left">关联</el-divider>
      <el-form-item label="链接">
        <el-input v-model="form.link" placeholder="外部链接（跳转）"/>
      </el-form-item>
      <el-form-item label="原文链接">
        <el-input v-model="form.rawLink" placeholder="原文 URL（预览 / AI 评分）"/>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="running" :disabled="!form.title.trim()" @click="submit">
        {{ mode === 'edit' ? '保存修改' : '创建' }}
      </el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.tf-unit {
  margin: 0 10px 0 4px;
  color: var(--fgColor-muted);
  font-size: var(--font-sm);
}
</style>