<script setup lang="ts">
// 文件链接列表内的「搬迁释放空间」条目：填写原路径与目标路径 → 预检 → 危险确认 → 异步任务进度轮询。
// 以列表行形式内嵌在 DataList 的 #list-header 插槽中，搬迁进度直接显示在文件链接列表里，不使用浮动弹窗。
// 后端负责 robocopy 复制/校验/删源、占用探测、Junction 创建与落库；本组件只做交互与状态展示。
import {computed, onBeforeUnmount, ref, watch} from 'vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {confirmDanger, showError, showSuccess, showWarning} from '@/utils/message'
import {fileLinkApi, type RelocateJob, type RelocatePrecheck, type RelocateRequest} from './api'

const visible = defineModel<boolean>('modelValue', {default: false})
const emit = defineEmits<{done: []}>()

const form = ref<Required<RelocateRequest>>({OriginPath: '', DestinationPath: '', Remark: ''})
const precheck = ref<RelocatePrecheck | null>(null)
const job = ref<RelocateJob | null>(null)
const canceling = ref(false)
const {running: busy, run} = useCrudAction()

let timer: ReturnType<typeof setInterval> | null = null
let polling = false

function stopPolling() {
  if (timer) {
    clearInterval(timer)
    timer = null
  }
}

onBeforeUnmount(stopPolling)

watch(visible, (v) => {
  if (!v) {
    stopPolling()
    job.value = null
    precheck.value = null
    form.value = {OriginPath: '', DestinationPath: '', Remark: ''}
  }
})

const isRunning = computed(() => job.value?.Status === 'running')
const occupied = computed(() => job.value?.Occupied ?? [])
const reparsePoints = computed(() => precheck.value?.ReparsePoints ?? [])
const progressStatus = computed(() => {
  if (job.value?.Status === 'succeeded') return 'success'
  if (job.value?.Status === 'failed') return 'exception'
  return undefined
})

function formatBytes(n: number): string {
  if (!Number.isFinite(n) || n <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = n
  let i = 0
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024
    i++
  }
  return `${value.toFixed(i === 0 ? 0 : 1)} ${units[i]}`
}

function onPathChange() {
  precheck.value = null
}

async function submit() {
  const payload: RelocateRequest = {
    OriginPath: form.value.OriginPath.trim(),
    DestinationPath: form.value.DestinationPath.trim(),
    Remark: form.value.Remark.trim(),
  }
  if (!payload.OriginPath || !payload.DestinationPath) {
    showError('请填写原路径和目标路径')
    return
  }

  precheck.value = null
  const checked = ref<RelocatePrecheck | null>(null)
  await run(async () => {
    checked.value = await fileLinkApi.precheckRelocate(payload)
  }, {error: '预检失败', log: false})
  if (!checked.value) return
  precheck.value = checked.value

  try {
    await confirmDanger(
        `将 ${payload.OriginPath} 搬至 ${payload.DestinationPath}，并在原位置创建目录联接。\n此操作会移动磁盘文件，请关闭占用该目录的程序。`,
        '确认搬迁目录',
        '开始搬迁',
    )
  } catch {
    return
  }

  let jobId = ''
  await run(async () => {
    const res = await fileLinkApi.startRelocate(payload)
    jobId = res.JobID
  }, {error: '启动搬迁任务失败'})
  if (jobId) {
    job.value = {
      JobID: jobId,
      Status: 'running',
      Stage: 'precheck',
      StageText: '正在启动',
      Percent: 1,
      CopiedBytes: 0,
      TotalBytes: checked.value.SourceBytes,
      CurrentFile: '',
      Message: '',
      Error: '',
      Occupied: [],
      StartedAt: '',
      FinishedAt: '',
    }
    startPolling(jobId)
  }
}

function startPolling(jobId: string) {
  stopPolling()
  timer = setInterval(async () => {
    if (polling) return
    polling = true
    try {
      const st = await fileLinkApi.relocateStatus(jobId)
      job.value = st
      if (st.Status !== 'running') {
        stopPolling()
        if (st.Status === 'succeeded') {
          showSuccess(st.Message || '搬迁完成')
          emit('done')
          visible.value = false
        } else if (st.Status === 'canceled') {
          showWarning('搬迁任务已取消')
        } else {
          showError(st.Error || '搬迁失败')
        }
      }
    } catch (e) {
      stopPolling()
      showError((e as Error)?.message || '查询搬迁进度失败')
    } finally {
      polling = false
    }
  }, 800)
}

async function cancel() {
  if (!job.value) return
  canceling.value = true
  try {
    await run(() => fileLinkApi.cancelRelocate(job.value!.JobID), {error: '取消任务失败'})
  } finally {
    canceling.value = false
  }
}

function backToForm() {
  stopPolling()
  job.value = null
  precheck.value = null
}

function close() {
  stopPolling()
  visible.value = false
}
</script>

<template>
  <li class="datalist-row relocate-row">
    <div class="relocate-body">
      <div class="gh-item-title-line">
        <span class="status-dot is-warning"></span>
        <span class="gh-item-name">{{ job ? '搬迁进度' : '搬迁释放空间' }}</span>
        <template v-if="job">
          <span class="gh-item-arrow">→</span>
          <span class="gh-item-desc font-mono" :title="form.DestinationPath">{{ form.DestinationPath }}</span>
        </template>
      </div>

      <div v-if="!job" class="relocate-form">
        <el-form label-position="top" @submit.prevent="submit">
          <div class="relocate-fields">
            <el-form-item label="原路径（搬迁后变为目录联接）" required>
              <el-input
                  v-model="form.OriginPath"
                  placeholder="例如：C:\\Users\\<user>\\AppData\\Local\\BigFolder"
                  :disabled="busy"
                  @input="onPathChange"
              />
            </el-form-item>
            <el-form-item label="目标路径（实际数据存放位置，填写完整路径）" required>
              <el-input
                  v-model="form.DestinationPath"
                  placeholder="例如：D:\\BigFolder"
                  :disabled="busy"
                  @input="onPathChange"
              />
            </el-form-item>
          </div>
          <el-form-item label="备注（可选）">
            <el-input v-model="form.Remark" placeholder="可选备注信息" :disabled="busy"/>
          </el-form-item>
        </el-form>

        <div v-if="precheck" class="precheck-box">
          <div class="precheck-title">预检结果</div>
          <div class="precheck-row">
            <span>源目录：{{ formatBytes(precheck.SourceBytes) }} · {{ precheck.FileCount }} 个文件</span>
            <span v-if="precheck.FreeBytes > 0">目标盘可用：{{ formatBytes(precheck.FreeBytes) }}</span>
            <span>{{ precheck.SameVolume ? '同卷移动（瞬时完成）' : '跨卷搬移（robocopy 复制 + 校验 + 删源）' }}</span>
          </div>
          <div v-if="reparsePoints.length" class="precheck-warn">
            检测到 {{ reparsePoints.length }} 个嵌套目录联接/符号链接，将按链接本身复制，不跟随目标。
          </div>
        </div>
        <div v-else class="precheck-hint">
          点击「开始搬迁」后先做预检与二次确认，确认后再启动异步搬迁任务。
        </div>
      </div>

      <div v-else class="relocate-progress">
        <div class="path-line font-mono" :title="form.OriginPath">{{ form.OriginPath }}</div>
        <div class="stage-line">{{ job.StageText }}</div>
        <el-progress :percentage="job.Percent" :stroke-width="10" :status="progressStatus"/>
        <div class="progress-meta">
          <span v-if="job.TotalBytes > 0">
            已处理 {{ formatBytes(job.CopiedBytes) }} / {{ formatBytes(job.TotalBytes) }}
          </span>
          <span v-if="job.CurrentFile" class="current-file" :title="job.CurrentFile">{{ job.CurrentFile }}</span>
        </div>
        <div v-if="job.Message" class="progress-msg">{{ job.Message }}</div>
        <div v-if="job.Status === 'failed'" class="failure-box">
          <div class="failure-title">{{ job.Error }}</div>
          <div v-if="occupied.length" class="occupied-title">以下路径被占用，请关闭相关程序后手动清理：</div>
          <ul v-if="occupied.length" class="occupied-list">
            <li v-for="p in occupied" :key="p" :title="p">{{ p }}</li>
          </ul>
          <div class="failure-hint">已保留目标副本，不会创建目录联接或写入记录；清理占用与目标副本后可重试。</div>
        </div>
      </div>

      <div class="relocate-actions">
        <template v-if="!job">
          <el-button size="small" :disabled="busy" @click="close">取消</el-button>
          <el-button size="small" type="primary" :loading="busy" @click="submit">开始搬迁</el-button>
        </template>
        <template v-else-if="isRunning">
          <el-button size="small" :loading="canceling" @click="cancel">取消任务</el-button>
        </template>
        <template v-else>
          <el-button size="small" @click="backToForm">返回修改</el-button>
          <el-button size="small" type="primary" @click="close">关闭</el-button>
        </template>
      </div>
    </div>
  </li>
</template>

<style scoped>
.relocate-row {
  background: var(--bgColor-muted);
  border-bottom: 1px solid var(--borderColor-default);
}

.relocate-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: var(--space-sm);
}

.relocate-fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-sm) var(--space-md);
}

.relocate-form :deep(.el-form-item) {
  margin-bottom: var(--space-sm);
}

.relocate-form :deep(.el-form-item__label) {
  padding-bottom: 2px;
}

.precheck-box {
  background: var(--bgColor-default);
  border: 1px solid var(--borderColor-default);
  border-radius: var(--el-border-radius-base);
  padding: var(--space-sm) var(--space-md);
  font-size: var(--el-font-size-small);
}

.precheck-title {
  font-weight: 600;
  margin-bottom: 4px;
}

.precheck-row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-sm) var(--space-md);
  color: var(--el-text-color-regular);
}

.precheck-warn {
  margin-top: 6px;
  color: var(--el-color-warning);
}

.precheck-hint {
  color: var(--el-text-color-secondary);
  font-size: var(--el-font-size-small);
}

.relocate-progress {
  padding: var(--space-xs) 0;
}

.path-line {
  color: var(--el-text-color-secondary);
  font-size: var(--el-font-size-small);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.stage-line {
  font-weight: 600;
  margin-bottom: var(--space-xs);
}

.progress-meta {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-md);
  margin-top: var(--space-sm);
  color: var(--el-text-color-secondary);
  font-size: var(--el-font-size-small);
}

.current-file {
  max-width: 420px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: 'Consolas', 'Courier New', monospace;
}

.progress-msg {
  margin-top: var(--space-sm);
  color: var(--el-color-success);
  font-size: var(--el-font-size-small);
}

.failure-box {
  margin-top: var(--space-sm);
  padding: var(--space-sm) var(--space-md);
  background: var(--el-color-danger-light-9);
  border-radius: var(--el-border-radius-base);
  font-size: var(--el-font-size-small);
}

.failure-title {
  color: var(--el-color-danger);
  font-weight: 600;
}

.occupied-title {
  margin-top: 6px;
}

.occupied-list {
  margin: 4px 0 0;
  padding-left: 18px;
  max-height: 160px;
  overflow: auto;
  font-family: 'Consolas', 'Courier New', monospace;
}

.failure-hint {
  margin-top: 6px;
  color: var(--el-text-color-secondary);
}

.relocate-actions {
  display: flex;
  justify-content: flex-end;
  gap: var(--space-xs);
}

@media (max-width: 720px) {
  .relocate-fields {
    grid-template-columns: 1fr;
  }
}
</style>
