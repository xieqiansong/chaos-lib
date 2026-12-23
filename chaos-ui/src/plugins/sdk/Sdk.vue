<template>
  <div class="sdk-page">
    <div class="section-toolbar">
      <div class="section-actions">
        <el-button type="primary" :icon="Plus" size="small" @click="addDef">新增 SDK 类型</el-button>
      </div>
    </div>

    <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" class="mb-md"/>

    <div v-if="sdkEntries.length === 0" class="sdk-empty">
      <CompactEmpty description="暂无 SDK 版本信息，请先点击「管理来源」新增 SDK 类型"/>
    </div>

    <div v-else class="sdk-grid">
      <section
          v-for="[type, info] in sdkEntries"
          :key="type"
          class="sdk-card"
          :class="{ 'is-disabled': !defEnabled(type) }"
      >
        <header class="sdk-card-head">
          <div class="sdk-identity">
            <span
                class="sdk-avatar"
                :style="{ color: accentFor(type), background: accentFor(type) + '14' }"
                aria-hidden="true"
            >{{ type.slice(0, 2).toUpperCase() }}</span>
            <div class="sdk-title-block">
              <h3 class="sdk-type">{{ sdkTitle(type) }}</h3>
              <div class="sdk-current-line">
                <el-icon class="sdk-current-icon"><CircleCheckFilled/></el-icon>
                <span class="sdk-current-label">当前版本</span>
                <code class="sdk-current-version">{{ info.CurrentVersion || '未设置' }}</code>
              </div>
            </div>
          </div>
          <div class="sdk-head-tags">
            <el-tag v-if="!defEnabled(type)" size="small" type="info" effect="plain">已禁用</el-tag>
            <span v-else-if="canSwitch(type)" class="sdk-tag is-switchable">可切换</span>
            <span v-else class="sdk-tag is-single">单版本</span>
            <el-button
                class="sdk-edit-btn"
                size="small"
                text
                :icon="EditPen"
                title="编辑该类型的来源配置"
                @click="editSdkType(type)"
            >编辑来源</el-button>
          </div>
        </header>

        <!-- 来源 -->
        <div class="sdk-source-list">
          <div v-for="(src, idx) in defSources(type)" :key="idx" class="sdk-source-item">
            <span class="sdk-source-kind" :class="src.kind === 'repo' ? 'is-repo' : 'is-single'">{{ src.kind }}</span>
            <code class="source-root" :title="src.root">{{ src.root }}</code>
          </div>
          <span v-if="defSources(type).length === 0" class="empty-hint">未配置来源</span>
        </div>

        <!-- 版本列表 -->
        <div class="sdk-versions">
          <div class="sdk-versions-head">
            <span class="sdk-versions-label">可用版本</span>
            <span class="sdk-versions-count">{{ info.VersionList.length }} 个</span>
            <span v-if="!canSwitch(type)" class="sdk-versions-hint">单版本来源，仅展示</span>
          </div>
          <div class="version-list">
            <button
                v-for="v in info.VersionList"
                :key="v"
                type="button"
                class="version-pill"
                :class="{
                  'is-current': v === info.CurrentVersion,
                  'is-static': !canSwitch(type),
                  'is-switching': switchingKey === `${type}@${v}`,
                }"
                :title="v === info.CurrentVersion ? '当前版本' : (canSwitch(type) ? `切换到 ${v}` : '单版本来源，不支持切换')"
                :aria-current="v === info.CurrentVersion ? 'true' : undefined"
                @click="onVersionClick(type, v, info.CurrentVersion)"
            >
              <el-icon v-if="switchingKey === `${type}@${v}`" class="is-loading version-leading"><Loading/></el-icon>
              <el-icon v-else-if="v === info.CurrentVersion" class="version-leading"><CircleCheckFilled/></el-icon>
              <span class="version-text">{{ v }}</span>
            </button>
            <span v-if="info.VersionList.length === 0" class="empty-hint">暂无版本</span>
          </div>
        </div>
      </section>
    </div>

    <!-- 新增/编辑 SDK 类型与来源（单层弹窗，来源直接在卡片上编辑） -->
    <el-dialog
        v-model="formVisible"
        :title="editingDef ? '编辑 ' + sdkTitle(form.Name) : '新增 SDK 类型'"
        width="640px"
    >
      <el-form :model="form" label-width="90px">
        <el-form-item label="类型名" required>
          <el-input v-model="form.Name" :disabled="!!editingDef" placeholder="如 jdk / maven"/>
        </el-form-item>

        <el-form-item label="启用">
          <el-switch v-model="form.Enabled"/>
        </el-form-item>

        <el-form-item label="来源">
          <div class="source-form-list">
            <div v-for="(s, i) in form.Sources" :key="i" class="source-form-item">
              <el-select v-model="s.kind" style="width: 110px">
                <el-option label="仓库 repo" value="repo"/>
                <el-option label="单版本 single" value="single"/>
              </el-select>
              <el-input v-model="s.root" placeholder="绝对路径，如 D:\opt\jdk" style="flex: 1"/>
              <el-button type="danger" :icon="Delete" circle @click="removeSource(i)"/>
            </div>
            <el-button :icon="Plus" plain @click="addSource">添加来源</el-button>
          </div>
        </el-form-item>

        <el-form-item label="备注">
          <el-input v-model="form.Note" type="textarea" :rows="2"/>
        </el-form-item>
      </el-form>

      <template #footer>
        <div class="sdk-dialog-footer">
          <el-button
              v-if="editingDef"
              type="danger"
              text
              :loading="running"
              @click="removeDef(editingDef)"
          >删除此类型</el-button>
          <span v-else/>
          <div class="sdk-dialog-actions">
            <el-button @click="formVisible = false">取消</el-button>
            <el-button type="primary" :loading="running" @click="submitDef">保存</el-button>
          </div>
        </div>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import {computed, onMounted, reactive, ref} from 'vue'
import {CircleCheckFilled, Delete, EditPen, Loading, Plus} from '@element-plus/icons-vue'
import CompactEmpty from '@/components/CompactEmpty.vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {showSuccess, showError, showWarning, showInfo} from '@/utils/message'
import {isApiError, resolveErrorMessage} from '@/api/error'
import {
  createSdkDef,
  deleteSdkDef,
  getSdkDefs,
  getSdkVersions,
  updateSdkDef,
  updateSdkVersion,
  type SdkInfo,
  type SdkSource,
  type SdkSourceItem,
} from './api'

// 保存 / 删除来源统一走动作控制器：确认 → 请求 → 提示 → 刷新
const {run, running} = useCrudAction()

const sdkList = ref<Record<string, SdkInfo>>({})
const defs = ref<SdkSource[]>([])
const error = ref('')
const switchingKey = ref('')

const sdkEntries = computed(() => Object.entries(sdkList.value))

// 展示名与头像配色：常见语言 / 工具使用约定大小写，其余按首字母大写
const SDK_DISPLAY_NAMES: Record<string, string> = {
  jdk: 'JDK', jre: 'JRE', jvm: 'JVM', maven: 'Maven', gradle: 'Gradle',
  python: 'Python', go: 'Go', golang: 'Go', node: 'Node.js', nodejs: 'Node.js',
  llama: 'Llama', rust: 'Rust', dotnet: '.NET', flutter: 'Flutter',
}
const SDK_ACCENTS = ['#0969da', '#1a7f37', '#8250df', '#bf3989', '#9a6700', '#cf222e']

function sdkTitle(type: string): string {
  const key = type.toLowerCase()
  return SDK_DISPLAY_NAMES[key] || (type ? type.charAt(0).toUpperCase() + type.slice(1) : type)
}

function accentFor(type: string): string {
  let h = 0
  for (const ch of type) h = (h * 31 + ch.charCodeAt(0)) >>> 0
  return SDK_ACCENTS[h % SDK_ACCENTS.length]
}

const formVisible = ref(false)
const editingDef = ref<SdkSource | null>(null)
const form = reactive<{
  Name: string
  Sources: SdkSourceItem[]
  Enabled: boolean
  Note: string
}>({
  Name: '',
  Sources: [],
  Enabled: true,
  Note: '',
})

function defMap(): Record<string, SdkSource> {
  const m: Record<string, SdkSource> = {}
  for (const d of defs.value) m[d.Name] = d
  return m
}

function defSources(type: string): SdkSourceItem[] {
  return defMap()[type]?.Sources ?? []
}

function defEnabled(type: string): boolean {
  const d = defMap()[type]
  return d ? d.Enabled : true
}

// 仅含 single 来源的类型不可切换；含至少一个 repo 则可切换
function canSwitch(type: string): boolean {
  const sources = defSources(type)
  if (sources.length === 0) return true // 无来源信息（defs 未加载）时保守允许
  return sources.some((s) => s.kind === 'repo')
}

async function switchVersion(type: string, version: string) {
  const key = `${type}@${version}`
  if (switchingKey.value) return
  switchingKey.value = key
  try {
    await updateSdkVersion(type, version)
    await loadVersions()
    showSuccess(`已切换到 ${type} ${version}`)
  } catch (e: unknown) {
    const msg = resolveErrorMessage(e, '')
    const code = isApiError(e) ? e.code : undefined
    if (code === 400 || msg.includes('400') || msg.includes('不支持')) {
      showWarning('该来源不支持切换')
    } else {
      showError('切换失败: ' + msg)
    }
  } finally {
    switchingKey.value = ''
  }
}

function onSingleClick(type: string) {
  showInfo(`${type} 为单版本来源，不支持切换`)
}

function onVersionClick(type: string, version: string, currentVersion: string) {
  if (version === currentVersion) return
  if (canSwitch(type)) {
    void switchVersion(type, version)
  } else {
    onSingleClick(type)
  }
}

async function loadVersions() {
  try {
    sdkList.value = await getSdkVersions()
  } catch (e: unknown) {
    error.value = '加载 SDK 版本失败: ' + resolveErrorMessage(e, '')
  }
}

async function loadDefs() {
  try {
    defs.value = await getSdkDefs()
  } catch (e: unknown) {
    // defs 失败不阻塞只读视图
    console.warn('加载 SDK 来源失败:', e)
  }
}

function addDef() {
  editingDef.value = null
  form.Name = ''
  form.Sources = [{kind: 'repo', root: ''}]
  form.Enabled = true
  form.Note = ''
  formVisible.value = true
}

function editDef(row: SdkSource) {
  editingDef.value = row
  form.Name = row.Name
  form.Sources = row.Sources.map((s) => ({...s}))
  form.Enabled = row.Enabled
  form.Note = row.Note
  formVisible.value = true
}

// 卡片上的「编辑来源」：直接进入该类型的编辑弹窗，无需先经过来源列表二级弹窗
function editSdkType(type: string) {
  const def = defMap()[type]
  if (def) {
    editDef(def)
    return
  }
  editingDef.value = null
  form.Name = type
  form.Sources = [{kind: 'repo', root: ''}]
  form.Enabled = true
  form.Note = ''
  formVisible.value = true
}

function addSource() {
  form.Sources.push({kind: 'repo', root: ''})
}

function removeSource(i: number) {
  form.Sources.splice(i, 1)
}

async function submitDef() {
  if (!form.Name) {
    showWarning('请填写类型名')
    return
  }
  if (form.Sources.some((s) => !s.root)) {
    showWarning('每个来源都需要填写 root 路径')
    return
  }
  await run(async () => {
    if (editingDef.value) {
      await updateSdkDef(editingDef.value.Name, {
        Sources: form.Sources,
        Enabled: form.Enabled,
        Note: form.Note,
      })
    } else {
      await createSdkDef({
        Name: form.Name,
        Sources: form.Sources,
        Enabled: form.Enabled,
        Note: form.Note,
      })
    }
    formVisible.value = false
  }, {
    success: '保存成功',
    error: (e: unknown) => '保存失败: ' + resolveErrorMessage(e, ''),
    onDone: async () => {
      await loadDefs()
      await loadVersions()
    },
  })
}

async function removeDef(row: SdkSource) {
  await run(() => deleteSdkDef(row.Name), {
    confirm: `确认删除 SDK 类型 "${row.Name}"？`,
    confirmTitle: '删除确认',
    type: 'warning',
    success: '已删除',
    error: (e: unknown) => '删除失败: ' + resolveErrorMessage(e, ''),
    onDone: async () => {
      formVisible.value = false
      editingDef.value = null
      await loadDefs()
      await loadVersions()
    },
  })
}

onMounted(() => {
  loadVersions()
  loadDefs()
})
</script>

<style scoped>
.sdk-page {
  width: 100%;
  min-width: 0;
}

/* ===== SDK 卡片网格 ===== */
.sdk-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--space-md);
  align-items: stretch;
}

.sdk-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: var(--space-lg);
  border: 1px solid var(--borderColor-default);
  border-radius: var(--radius-md);
  background: var(--bgColor-default);
  transition: border-color var(--ease-fast), box-shadow var(--ease-fast);
}

.sdk-card:hover {
  border-color: var(--fgColor-muted);
  box-shadow: 0 1px 3px rgba(31, 35, 40, 0.06);
}

.sdk-card.is-disabled {
  opacity: 0.65;
}

.sdk-card-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--space-sm);
}

.sdk-identity {
  display: flex;
  align-items: center;
  gap: var(--space-md);
  min-width: 0;
}

.sdk-avatar {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  border-radius: var(--radius-md);
  font-family: var(--font-mono);
  font-size: var(--font-sm);
  font-weight: 700;
  letter-spacing: 0.02em;
}

.sdk-title-block {
  min-width: 0;
}

.sdk-type {
  margin: 0;
  color: var(--fgColor-default);
  font-size: var(--font-md);
  font-weight: 600;
  line-height: 1.3;
}

.sdk-current-line {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 3px;
  min-width: 0;
  color: var(--fgColor-muted);
  font-size: var(--font-xs);
}

.sdk-current-icon {
  flex-shrink: 0;
  color: var(--fgColor-success);
  font-size: 13px;
}

.sdk-current-label {
  flex-shrink: 0;
}

.sdk-current-version {
  min-width: 0;
  padding: 1px 6px;
  border-radius: var(--radius-sm);
  background: var(--bgColor-neutral-muted);
  color: var(--fgColor-default);
  font-family: var(--font-mono);
  font-size: var(--font-xs);
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sdk-head-tags {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-xs);
}

.sdk-edit-btn {
  height: 22px;
  padding: 0 4px;
  color: var(--fgColor-muted);
  font-size: var(--font-xs);
}

.sdk-edit-btn:hover {
  color: var(--fgColor-accent);
}

.sdk-tag {
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 8px;
  border: 1px solid transparent;
  border-radius: var(--radius-pill);
  font-size: var(--font-xs);
  font-weight: 500;
  white-space: nowrap;
}

.sdk-tag.is-switchable {
  color: var(--fgColor-accent);
  background: var(--bgColor-accent-muted);
  border-color: var(--borderColor-accent-muted);
}

.sdk-tag.is-single {
  color: var(--fgColor-attention);
  background: var(--bgColor-attention-muted);
  border-color: var(--borderColor-attention-muted);
}

/* ===== 来源 ===== */
.sdk-source-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: var(--space-md);
  padding: var(--space-sm) var(--space-md);
  border: 1px solid var(--borderColor-muted);
  border-radius: var(--radius-md);
  background: var(--bgColor-muted);
}

.sdk-source-item {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  min-width: 0;
}

.sdk-source-kind {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  height: 18px;
  padding: 0 6px;
  border: 1px solid transparent;
  border-radius: var(--radius-pill);
  font-family: var(--font-mono);
  font-size: 11px;
  font-weight: 600;
}

.sdk-source-kind.is-repo {
  color: var(--fgColor-accent);
  background: var(--bgColor-accent-muted);
  border-color: var(--borderColor-accent-muted);
}

.sdk-source-kind.is-single {
  color: var(--fgColor-attention);
  background: var(--bgColor-attention-muted);
  border-color: var(--borderColor-attention-muted);
}

.source-root {
  color: var(--fgColor-muted);
  font-family: var(--font-mono);
  font-size: var(--font-xs);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* ===== 版本列表 ===== */
.sdk-versions {
  margin-top: var(--space-md);
}

.sdk-versions-head {
  display: flex;
  align-items: baseline;
  gap: var(--space-xs);
  margin-bottom: var(--space-sm);
}

.sdk-versions-label {
  color: var(--fgColor-default);
  font-size: var(--font-xs);
  font-weight: 600;
}

.sdk-versions-count {
  color: var(--fgColor-muted);
  font-size: var(--font-xs);
}

.sdk-versions-hint {
  margin-left: auto;
  color: var(--fgColor-muted);
  font-size: var(--font-xs);
}

.version-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.version-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: 100%;
  padding: 4px 10px;
  border: 1px solid var(--borderColor-default);
  border-radius: var(--radius-pill);
  background: var(--bgColor-default);
  color: var(--fgColor-default);
  font-family: var(--font-mono);
  font-size: var(--font-xs);
  font-weight: 500;
  line-height: 18px;
  cursor: pointer;
  transition: color var(--ease-fast), background var(--ease-fast), border-color var(--ease-fast);
}

.version-pill:hover:not(.is-current):not(.is-static) {
  color: var(--fgColor-accent);
  border-color: var(--fgColor-accent);
  background: var(--bgColor-accent-muted);
}

.version-pill:focus-visible {
  outline: 2px solid var(--fgColor-accent);
  outline-offset: 1px;
}

.version-pill.is-current {
  border-color: var(--borderColor-success-emphasis);
  background: var(--bgColor-success-muted);
  color: var(--fgColor-success);
  font-weight: 600;
  cursor: default;
}

.version-pill.is-static {
  border-color: var(--borderColor-muted);
  background: var(--bgColor-muted);
  color: var(--fgColor-muted);
  cursor: not-allowed;
}

.version-pill.is-switching {
  cursor: progress;
  opacity: 0.8;
}

.version-leading {
  flex-shrink: 0;
  font-size: 13px;
}

.version-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.empty-hint {
  color: var(--fgColor-muted);
  font-size: var(--font-sm);
}

.sdk-empty {
  border: 1px dashed var(--borderColor-default);
  border-radius: var(--radius-md);
  background: var(--bgColor-muted);
}

.sdk-empty :deep(.compact-empty) {
  min-height: 200px;
}

.sdk-dialog-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-sm);
}

.sdk-dialog-actions {
  display: flex;
  gap: var(--space-sm);
  margin-left: auto;
}

.source-form-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  width: 100%;
}

.source-form-item {
  display: flex;
  align-items: center;
  gap: 4px;
}

@media (max-width: 1000px) {
  .sdk-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

</style>
