<script setup lang="ts">
import {computed, onMounted, ref} from 'vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {showSuccess, showWarning} from '@/utils/message'
import {Rank, Close} from '@element-plus/icons-vue'
import {getEnvVariables, syncEnvVariables, patchEnvVariables, buildPatch, type EnvResponse} from './api'

const props = defineProps<{
  searchText: string
}>()

type Scope = 'system' | 'user'

const scopes: Scope[] = ['system', 'user']
const scopeTitles: Record<Scope, string> = {system: '系统变量', user: '用户变量'}

// 读与写统一走动作控制器：请求 → 提示 → 刷新。
const {running: loading, run} = useCrudAction()
const {run: runEdit} = useCrudAction()
const {running: addSaving, run: runAdd} = useCrudAction()

const data = ref<EnvResponse | null>(null)

const expandedKeys = ref<Record<Scope, Set<string>>>({
  system: new Set(),
  user: new Set(),
})
const selectedKey = ref<Record<Scope, string>>({system: '', user: ''})

/** 行内编辑副本：scope + 变量名 → 子项数组；展开即可编辑，左右栏互不干扰 */
const editArrays = ref<Record<string, string[]>>({})

/** 直接编辑：双击值即可改整串，无需展开子项列表 */
const inlineEdit = ref<Record<Scope, string>>({system: '', user: ''})
const inlineValue = ref('')

/** 输入框出现即聚焦并全选，方便直接输入新值 */
const vFocusSelect = {
  mounted(el: HTMLElement) {
    const input = el.querySelector('input') as HTMLInputElement | null
    input?.focus()
    input?.select()
  },
}

function editId(scope: Scope, key: string): string {
  return `${scope}:${key}`
}

function toItems(value: string): string[] {
  return value ? value.split(';') : []
}

function syncEditArrays() {
  if (!data.value) return
  for (const scope of scopes) {
    const section = scope === 'system' ? data.value.System : data.value.User
    for (const key of expandedKeys.value[scope]) {
      const id = editId(scope, key)
      if (section[key] !== undefined && !editArrays.value[id]) {
        editArrays.value[id] = toItems(section[key])
      }
    }
  }
}

function isExpanded(scope: Scope, key: string): boolean {
  return expandedKeys.value[scope].has(key)
}

async function toggleExpand(scope: Scope, key: string, value: string) {
  const next = new Set(expandedKeys.value[scope])
  if (next.has(key)) {
    next.delete(key)
    // 收起前把待保存的改动写回，避免防抖未触发就丢弃编辑副本
    await flushAutoSave(scope, key)
    delete editArrays.value[editId(scope, key)]
  } else {
    next.add(key)
    editArrays.value[editId(scope, key)] = toItems(value)
  }
  expandedKeys.value = {...expandedKeys.value, [scope]: next}
}

function selectVar(scope: Scope, key: string) {
  selectedKey.value = {...selectedKey.value, [scope]: key}
}

function sectionOf(scope: Scope): Record<string, string> | undefined {
  return scope === 'system' ? data.value?.System : data.value?.User
}

function filteredVariables(scope: Scope): [string, string][] {
  const section = sectionOf(scope)
  if (!section) return []
  const q = props.searchText.trim().toLowerCase()
  return Object.entries(section)
      .filter(([k, v]) => !q || k.toLowerCase().includes(q) || v.toLowerCase().includes(q))
      .sort(([a, av], [b, bv]) => {
        const aPath = a === 'Path'
        const bPath = b === 'Path'
        if (aPath !== bPath) return aPath ? -1 : 1
        const vCmp = av.localeCompare(bv)
        if (vCmp !== 0) return vCmp
        return a.localeCompare(b)
      })
}

async function fetchEnv() {
  await run(async () => {
    data.value = await getEnvVariables()
  }, {error: '获取环境变量失败'})
  syncEditArrays()
}

async function syncEnv() {
  await run(async () => {
    await syncEnvVariables()
    showSuccess('同步成功')
    await fetchEnv()
  }, {error: '同步失败'})
}

function blurSubInput(e: Event) {
  const target = e.target as HTMLInputElement | null
  target?.blur()
}

/** 双击变量值进入直接编辑态（整串编辑，不必展开） */
function startInlineEdit(scope: Scope, key: string, value: string) {
  inlineEdit.value = {...inlineEdit.value, [scope]: key}
  inlineValue.value = value
}

function cancelInlineEdit(scope: Scope) {
  inlineEdit.value = {...inlineEdit.value, [scope]: ''}
}

async function commitInlineEdit(scope: Scope, key: string) {
  if (inlineEdit.value[scope] !== key) return
  const value = inlineValue.value
  inlineEdit.value = {...inlineEdit.value, [scope]: ''}
  const section = sectionOf(scope)
  if (!section || section[key] === value) return
  await run(async () => {
    await patchEnvVariables(buildPatch(scope, {[key]: value}))
    await fetchEnv()
    // 若该项同时处于展开态，刷新逐项副本，避免两种编辑方式结果不一致
    if (isExpanded(scope, key)) {
      const current = sectionOf(scope)
      if (current && current[key] !== undefined) editArrays.value[editId(scope, key)] = toItems(current[key])
    }
  }, {error: '保存失败'})
}

/** 子项改动后写回整值：按变量分别防抖，合并连续输入与拖拽 */
const saveTimers = new Map<string, ReturnType<typeof setTimeout>>()

async function autoSave(scope: Scope, key: string) {
  const items = editArrays.value[editId(scope, key)]
  if (!items || !data.value) return
  await runEdit(async () => {
    const result = await patchEnvVariables(buildPatch(scope, {[key]: items.join(';')}))
    if (result?.Warnings?.length) showWarning(result.Warnings.join('; '))
    await fetchEnv()
  }, {error: '保存失败'})
}

function scheduleAutoSave(scope: Scope, key: string) {
  const id = editId(scope, key)
  const existing = saveTimers.get(id)
  if (existing) clearTimeout(existing)
  saveTimers.set(id, setTimeout(() => {
    saveTimers.delete(id)
    void autoSave(scope, key)
  }, 150))
}

async function flushAutoSave(scope: Scope, key: string) {
  const id = editId(scope, key)
  const timer = saveTimers.get(id)
  if (timer) {
    clearTimeout(timer)
    saveTimers.delete(id)
  }
  await autoSave(scope, key)
}

function addArrayItem(scope: Scope, key: string) {
  const id = editId(scope, key)
  if (!editArrays.value[id]) editArrays.value[id] = []
  editArrays.value[id].push('')
}

function removeSubItem(scope: Scope, key: string, idx: number) {
  editArrays.value[editId(scope, key)]?.splice(idx, 1)
  scheduleAutoSave(scope, key)
}

const dragging = ref<{ scope: Scope; key: string; idx: number } | null>(null)

function onDragStart(scope: Scope, key: string, idx: number, e: DragEvent) {
  dragging.value = {scope, key, idx}
  if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
}

function onDragOver(e: DragEvent) {
  e.preventDefault()
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
}

function onDrop(scope: Scope, key: string, idx: number) {
  const from = dragging.value
  if (!from || from.scope !== scope || from.key !== key || from.idx === idx) return
  const id = editId(scope, key)
  const items = [...(editArrays.value[id] ?? [])]
  const [moved] = items.splice(from.idx, 1)
  items.splice(idx, 0, moved)
  editArrays.value[id] = items
  scheduleAutoSave(scope, key)
}

function onDragEnd() {
  dragging.value = null
}

async function deleteVar(scope: Scope, key: string) {
  if (!data.value) return
  await run(async () => {
    await patchEnvVariables(buildPatch(scope, undefined, [key]))
    showSuccess(`已删除 ${key}`)
    const next = new Set(expandedKeys.value[scope])
    next.delete(key)
    expandedKeys.value = {...expandedKeys.value, [scope]: next}
    delete editArrays.value[editId(scope, key)]
    await fetchEnv()
  }, {error: '删除失败'})
}

const showAddDialog = ref(false)
const addTargetScope = ref<Scope>('user')
const newKey = ref('')
const newValue = ref('')

function openAddDialog(scope: Scope) {
  addTargetScope.value = scope
  newKey.value = ''
  newValue.value = ''
  showAddDialog.value = true
}

async function addVariable() {
  if (!newKey.value.trim()) return
  const scope = addTargetScope.value
  await runAdd(async () => {
    await patchEnvVariables(buildPatch(scope, {[newKey.value.trim()]: newValue.value}))
    showSuccess(`已添加 ${newKey.value}`)
    showAddDialog.value = false
    await fetchEnv()
  }, {error: '添加失败'})
}

onMounted(() => {
  fetchEnv()
})
</script>

<template>
  <div class="env-view">
    <div class="section-toolbar">
      <span class="text-primary text-base section-title">环境变量管理</span>
      <span v-if="data" class="text-secondary text-xs">
        {{ data.Meta?.Hostname || '本机' }}
      </span>
      <div class="section-actions">
        <el-button size="small" @click="fetchEnv" :loading="loading" plain>刷新</el-button>
        <el-button size="small" @click="syncEnv" :loading="loading">同步到快照</el-button>
      </div>
    </div>

    <el-alert
        v-for="(w, i) in data?.Warnings ?? []"
        :key="i"
        type="warning"
        :message="w"
        show-icon
        class="mb-sm"
        @close="data!.Warnings = data!.Warnings.filter((_, j) => j !== i)"
    />

    <el-skeleton v-if="loading && !data" :rows="8" animated/>

    <div v-if="data" class="env-columns">
      <div v-for="scope in scopes" :key="scope" class="env-column">
        <div class="column-header">
          <span class="column-title">{{ scopeTitles[scope] }}</span>
          <span class="column-count">{{ filteredVariables(scope).length }} 个变量</span>
          <el-button size="small" text class="column-add" @click="openAddDialog(scope)">+ 添加</el-button>
        </div>
        <div class="column-body">
          <div class="env-tree">
            <div
                v-for="[key, value] in filteredVariables(scope)"
                :key="key"
                class="tree-var"
            >
              <!-- 变量行：NAME=VALUE 单行显示 -->
              <div class="tree-var-row" :class="{ selected: selectedKey[scope] === key }" @click="selectVar(scope, key)">
                <span class="tree-expander" @click.stop="toggleExpand(scope, key, value)">
                  {{ isExpanded(scope, key) ? '-' : '+' }}
                </span>
                <span class="tree-var-name">{{ key }}</span>
                <span class="tree-var-eq">=</span>
                <el-input
                    v-if="inlineEdit[scope] === key"
                    v-model="inlineValue"
                    v-focus-select
                    size="small"
                    class="inline-value-input"
                    @blur="commitInlineEdit(scope, key)"
                    @keyup.enter="blurSubInput"
                    @keyup.esc="cancelInlineEdit(scope)"
                />
                <span
                    v-else
                    class="tree-var-value"
                    :title="`双击编辑：${value}`"
                    @dblclick="startInlineEdit(scope, key, value)"
                >{{ value }}</span>
                <span class="tree-var-ops">
                  <el-button size="small" text type="danger" @click.stop="deleteVar(scope, key)">删除</el-button>
                </span>
              </div>

              <!-- 展开即显示输入框列表：可直接编辑、拖拽排序、删除、新增 -->
              <div v-if="isExpanded(scope, key)" class="tree-sub-list">
                <div
                    v-for="(item, idx) in (editArrays[editId(scope, key)] ?? [])"
                    :key="idx"
                    class="tree-sub-row"
                    :class="{ 'sub-dragging': dragging?.scope === scope && dragging.key === key && dragging.idx === idx }"
                    draggable="true"
                    @dragstart="onDragStart(scope, key, idx, $event)"
                    @dragover="onDragOver"
                    @drop="onDrop(scope, key, idx)"
                    @dragend="onDragEnd"
                >
                  <span class="sub-drag-handle"><el-icon><Rank/></el-icon></span>
                  <el-input
                      v-model="editArrays[editId(scope, key)][idx]"
                      size="small"
                      class="sub-input"
                      @blur="autoSave(scope, key)"
                      @keyup.enter="blurSubInput"
                  />
                  <el-button size="small" text type="danger" @click.stop="removeSubItem(scope, key, idx)">
                    <el-icon><Close/></el-icon>
                  </el-button>
                </div>
                <div class="sub-add">
                  <el-button size="small" @click="addArrayItem(scope, key)">+ 添加条目</el-button>
                </div>
              </div>
            </div>

            <div v-if="!filteredVariables(scope).length" class="tree-empty">无匹配的环境变量</div>
          </div>
        </div>
      </div>
    </div>

    <el-dialog v-model="showAddDialog" :title="`添加${scopeTitles[addTargetScope]}`" width="480px">
      <el-form label-position="top">
        <el-form-item label="变量名">
          <el-input v-model="newKey" placeholder="例如: JAVA_HOME"/>
        </el-form-item>
        <el-form-item label="变量值">
          <el-input v-model="newValue" placeholder="例如: C:\Program Files\Java\jdk-17"/>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showAddDialog = false">取消</el-button>
        <el-button type="primary" @click="addVariable" :loading="addSaving">添加</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.env-view {
  height: 100%;
  display: flex;
  flex-direction: column;
}

/* ===== 左右双栏 ===== */
.env-columns {
  flex: 1;
  min-height: 0;
  display: flex;
  gap: var(--space-sm);
}

.env-column {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  border: 1px solid var(--el-border-color-lighter);
  background: var(--el-bg-color);
  overflow: hidden;
}

.column-header {
  display: flex;
  align-items: center;
  gap: var(--space-xs);
  padding: var(--space-xs) var(--space-sm);
  border-bottom: 1px solid var(--el-border-color-lighter);
  flex-shrink: 0;
}

.column-title {
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.column-count {
  color: var(--el-text-color-secondary);
  font-size: var(--font-xs);
}

.column-add {
  margin-left: auto;
}

.column-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.env-tree {
  width: max-content;
  min-width: 100%;
  padding: var(--space-xs) var(--space-sm);
  font-size: var(--font-sm);
  line-height: 1.6;
}

/* ===== 展开器（方框 +/-，仿 RapidEE） ===== */
.tree-expander {
  width: 15px;
  height: 15px;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--el-border-color);
  background: var(--el-fill-color-blank);
  color: var(--el-text-color-regular);
  font-family: monospace;
  font-size: 12px;
  line-height: 1;
  cursor: pointer;
}

/* ===== 变量行：NAME=VALUE 单行 ===== */
.tree-var-row {
  display: flex;
  align-items: center;
  gap: var(--space-xs);
  padding: 2px 4px;
  white-space: nowrap;
  border-radius: 2px;
  cursor: default;
}

.tree-var-row.selected {
  background: var(--el-table-current-row-bg-color);
}

.tree-var-name {
  color: var(--term-cyan);
}

.tree-var-eq {
  color: var(--el-text-color-secondary);
}

.tree-var-value {
  color: var(--el-text-color-regular);
  cursor: text;
}

.inline-value-input {
  width: min(560px, 40vw);
}

/* 删除按钮仅在整行 hover（或键盘聚焦到按钮）时显示；保留占位，避免布局跳动 */
.tree-var-ops {
  display: flex;
  gap: 2px;
  margin-left: var(--space-md);
  opacity: 0;
  pointer-events: none;
  transition: opacity 0.12s ease;
}

.tree-var-row:hover .tree-var-ops,
.tree-var-ops:focus-within {
  opacity: 1;
  pointer-events: auto;
}

.tree-var-ops .el-button {
  margin-left: 0;
  padding: 2px 4px;
}

/* ===== 展开后的值子项：展开即可编辑 ===== */
.tree-sub-list {
  padding-left: 23px;
}

.tree-sub-row {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 2px 4px;
  white-space: nowrap;
  cursor: grab;
}

.tree-sub-row:active {
  cursor: grabbing;
}

.tree-sub-row.sub-dragging {
  opacity: 0.4;
}

.sub-drag-handle {
  display: flex;
  align-items: center;
  color: var(--el-text-color-placeholder);
  flex-shrink: 0;
}

.sub-input {
  width: min(560px, 40vw);
}

.sub-add {
  padding: 2px 4px;
}

.tree-empty {
  padding: var(--space-lg);
  text-align: center;
  color: var(--el-text-color-secondary);
}
</style>
