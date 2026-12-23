<script setup lang="ts">
// 环境变量页（GitHub 风格重构）：模板绑定与布局；状态与动作收敛在 useEnvVars（./useEnvVars.ts）。
// 左右两栏改为「系统变量 / 用户变量」并列；变量行改为键名等宽 + 值省略号，点击选中、双击编辑，
// 展开子项保留（数组型变量）；次要操作仅在 hover 出现，减少视觉噪音。
import {Rank, Close} from '@element-plus/icons-vue'
import {useEnvVars} from './useEnvVars'

const props = defineProps<{
  searchText: string
}>()

const {
  data, loading, addSaving, scopes, scopeTitles, selectedKey, editArrays, inlineEdit, inlineValue,
  dragging, showAddDialog, addTargetScope, newKey, newValue, vFocusSelect, editId, isExpanded,
  filteredVariables, toggleExpand, selectVar, fetchEnv, syncEnv, blurSubInput, startInlineEdit,
  cancelInlineEdit, commitInlineEdit, flushAutoSave, addArrayItem, removeSubItem, onDragStart,
  onDragOver, onDrop, onDragEnd, deleteVar, openAddDialog, addVariable,
} = useEnvVars({searchText: () => props.searchText})
</script>

<template>
  <div class="env-view">
    <div class="page-head">
      <div>
        <h1 class="page-title">环境变量</h1>
        <p class="page-subtitle">本机 · {{ data?.Meta?.Hostname || '本机' }}</p>
      </div>
      <div class="section-actions">
        <el-button size="small" :loading="loading" @click="fetchEnv">刷新</el-button>
        <el-button size="small" :loading="loading" @click="syncEnv">同步到快照</el-button>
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

    <div v-if="loading && !data" class="env-skeleton"/>

    <div v-if="data" class="env-columns">
      <div v-for="scope in scopes" :key="scope" class="env-column">
        <div class="column-header">
          <span class="column-title">{{ scopeTitles[scope] }}</span>
          <span class="column-count">{{ filteredVariables(scope).length }} 个变量</span>
          <el-button size="small" text class="column-add" @click="openAddDialog(scope)">+ 添加</el-button>
        </div>
        <div class="column-body">
          <div class="env-rows">
            <div v-for="[key, value] in filteredVariables(scope)" :key="key" class="env-row">
              <div
                  class="env-row-main"
                  :class="{ selected: selectedKey[scope] === key }"
                  @click="selectVar(scope, key)"
              >
                <span class="tree-expander" @click.stop="toggleExpand(scope, key, value)">
                  {{ isExpanded(scope, key) ? '−' : '+' }}
                </span>
                <span class="env-key">{{ key }}</span>
                <span class="env-eq">=</span>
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
                    class="env-value"
                    :title="`双击编辑：${value}`"
                    @dblclick="startInlineEdit(scope, key, value)"
                >{{ value }}</span>
                <span class="env-ops">
                  <el-button size="small" text type="danger" @click.stop="deleteVar(scope, key)">删除</el-button>
                </span>
              </div>

              <div v-if="isExpanded(scope, key)" class="env-sub">
                <div
                    v-for="(item, idx) in (editArrays[editId(scope, key)] ?? [])"
                    :key="idx"
                    class="env-sub-row"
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
                      @blur="flushAutoSave(scope, key)"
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
  gap: var(--space-md);
}

.env-column {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--radius-lg);
  background: var(--el-bg-color);
  overflow: hidden;
}

.column-header {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  padding: var(--space-sm) var(--space-md);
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

.env-rows {
  padding: var(--space-xs) var(--space-md);
  font-size: var(--font-sm);
}

/* ===== 变量行：KEY = VALUE ===== */
.env-row {
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.env-row:last-child {
  border-bottom: none;
}

.env-row-main {
  display: flex;
  align-items: center;
  gap: var(--space-xs);
  padding: var(--space-xs) var(--space-sm);
  white-space: nowrap;
  cursor: default;
  transition: background var(--ease-fast);
}

.env-row-main:hover {
  background: var(--el-fill-color-light);
}

.env-row-main.selected {
  background: var(--el-color-primary-light-9);
}

.env-key {
  color: var(--term-cyan);
  font-family: var(--font-mono);
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.env-eq {
  color: var(--el-text-color-secondary);
}

.env-value {
  color: var(--el-text-color-regular);
  cursor: text;
  overflow: hidden;
  text-overflow: ellipsis;
  min-width: 120px;
  max-width: 46vw;
}

.inline-value-input {
  width: min(560px, 40vw);
}

/* 删除按钮仅在整行 hover（或键盘聚焦到按钮）时显示；保留占位，避免布局跳动 */
.env-ops {
  display: flex;
  gap: 2px;
  margin-left: var(--space-md);
  opacity: 0;
  pointer-events: none;
  transition: opacity 0.12s ease;
}

.env-row-main:hover .env-ops,
.env-ops:focus-within {
  opacity: 1;
  pointer-events: auto;
}

.env-ops .el-button {
  margin-left: 0;
  padding: 2px 4px;
}

/* ===== 展开器（方框 +/−） ===== */
.tree-expander {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--el-border-color);
  background: var(--el-fill-color-blank);
  color: var(--el-text-color-regular);
  font-family: monospace;
  font-size: var(--font-xs);
  line-height: 1;
  cursor: pointer;
}

.tree-expander:hover {
  border-color: var(--el-color-primary);
  color: var(--el-color-primary);
}

/* ===== 展开后的值子项：展开即可编辑 ===== */
.env-sub {
  padding: var(--space-xs) var(--space-sm) var(--space-xs) calc(var(--space-md) + 24px);
}

.env-sub-row {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 2px 4px;
  white-space: nowrap;
  cursor: grab;
}

.env-sub-row:active {
  cursor: grabbing;
}

.env-sub-row.sub-dragging {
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

.env-skeleton {
  flex: 1;
}

.tree-empty {
  padding: var(--space-lg);
  text-align: center;
  color: var(--el-text-color-secondary);
}
</style>
