<script setup lang="ts">
// 环境变量页：模板绑定与布局；状态与动作收敛在 useEnvVars（./useEnvVars.ts）。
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
