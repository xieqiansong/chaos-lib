<script setup lang="ts">
// 快速编辑页面：只负责模板绑定与生命周期，状态与动作收敛在 useQuickEdit（./useQuickEdit.ts）。
import {defineAsyncComponent, onMounted} from 'vue'
import CompactEmpty from '@/components/CompactEmpty.vue'
import {useQuickEdit} from './useQuickEdit'

// Monaco 仅在本路由按需加载（不进首屏）
const MonacoDiffEditor = defineAsyncComponent(() => import('@/components/MonacoDiffEditor.vue'))

const props = defineProps<{
  searchText: string
}>()

const {
error, loading, showCreateModal, newFile, activeFileId, content,
  isDirty, saving, contentLoading, snapshots, snapshotPage, snapshotTotal, snapshotLoading,
  selectedSnapshotId, snapshotContentLoading, activeFile, diffOriginal,
  codeLanguage, filteredFiles, fetchFiles, createFile, deleteFile, openFile,
  handleContentChange, saveContent, resetContent, fetchSnapshots, onSnapshotSelect,
  restoreSnapshot, formatTime,
} = useQuickEdit({searchText: () => props.searchText})

onMounted(() => {
  void fetchFiles()
})
</script>

<template>
  <div class="quickedit-root">
    <div class="page-head">
      <div>
        <h1 class="page-title">快速编辑</h1>
        <p class="page-subtitle">登记文件后可在线编辑，保存时自动生成历史快照并支持回滚</p>
      </div>
      <div class="section-actions">
        <el-button size="small" @click="fetchFiles" :loading="loading">刷新</el-button>
        <el-button size="small" type="primary" @click="showCreateModal = true">+ 登记</el-button>
      </div>
    </div>

    <!-- 文件标签栏：GitHub 下划线 tabs -->
    <div class="quickedit-filebar">
      <el-skeleton v-if="loading" :rows="1" animated class="quickedit-loading"/>
      <template v-else-if="filteredFiles.length > 0">
        <button
            v-for="file in filteredFiles"
            :key="file.ID"
            type="button"
            class="quickedit-file-tab"
            :class="{active: activeFileId === file.ID}"
            @click="openFile(file)"
        >
          <span class="quickedit-file-tab-name">{{ file.Name }}</span>
          <span
              class="quickedit-file-tab-close"
              role="button"
              :aria-label="`删除文件 ${file.Name}`"
              title="删除文件"
              @click.stop="deleteFile(file.ID)"
          >×</span>
        </button>
      </template>
      <span v-else class="quickedit-file-empty text-secondary text-xs">暂无登记文件</span>
    </div>

    <el-alert
        v-if="error"
        type="error"
        :message="error"
        show-icon
        class="mb-sm"
        @close="error = ''"
    />

    <div v-if="activeFile === null" class="quickedit-empty">
      <CompactEmpty description="从上方选择一个文件进行编辑"/>
    </div>
    <div v-else class="quickedit-editor-wrap">
      <div class="quickedit-editor-header">
        <div class="quickedit-snapshot-bar">
          <span class="text-sm quickedit-section-label">历史快照</span>
          <el-select
              v-model="selectedSnapshotId"
              placeholder="选择快照"
              filterable
              size="small"
              class="quickedit-snapshot-select"
              @change="onSnapshotSelect"
              :loading="snapshotLoading"
              clearable
          >
            <el-option
                v-for="snap in snapshots"
                :key="snap.ID"
                :label="`#${snap.ID} · ${formatTime(snap.CreatedAt)}`"
                :value="snap.ID"
            />
          </el-select>
          <div v-if="snapshotTotal > 20" class="flex items-center gap-sm">
            <el-button size="small" :disabled="snapshotPage <= 1" @click="snapshotPage--; fetchSnapshots()" class="quickedit-page-btn">‹</el-button>
            <span class="text-secondary text-xs">{{ snapshotPage }}/{{ Math.ceil(snapshotTotal / 20) }}</span>
            <el-button size="small" :disabled="snapshotPage >= Math.ceil(snapshotTotal / 20)" @click="snapshotPage++; fetchSnapshots()"
                       class="quickedit-page-btn">›
            </el-button>
          </div>
          <el-button size="small" @click="fetchSnapshots" :loading="snapshotLoading">刷新</el-button>
          <el-button size="small" :disabled="selectedSnapshotId === null" @click="restoreSnapshot">回滚到此版本</el-button>
        </div>
        <div class="quickedit-file-info">
          <div class="flex-1 min-w-0">
            <div class="text-sm truncate quickedit-file-name">{{ activeFile.Name }}</div>
            <div class="text-secondary text-xs truncate quickedit-file-path">{{ activeFile.FilePath }}</div>
          </div>
          <div class="quickedit-file-actions">
            <el-button size="small" @click="resetContent" :disabled="!isDirty">还原</el-button>
            <el-button type="primary" size="small" @click="saveContent" :loading="saving" :disabled="!isDirty">保存</el-button>
          </div>
        </div>
      </div>

      <div class="quickedit-diff-container">
        <el-skeleton v-if="contentLoading || snapshotContentLoading" :rows="15" animated class="quickedit-diff-skeleton"/>
        <MonacoDiffEditor
            v-else
            v-model="content"
            :original="diffOriginal"
            :language="codeLanguage"
            @update:model-value="handleContentChange"
        />
      </div>
      <div class="quickedit-status-bar">
        <span class="quickedit-sync-state" :class="{ 'is-dirty': isDirty }">
          <span class="quickedit-sync-dot" aria-hidden="true"></span>
          {{ isDirty ? '未保存的更改' : '已同步' }}
        </span>
        <span class="text-secondary text-xs">字符数: {{ content.length }}</span>
      </div>
    </div>

    <el-dialog v-model="showCreateModal" title="登记文件" width="600px">
      <el-form :model="newFile" label-width="100px">
        <el-form-item label="文件路径" required>
          <el-input
              v-model="newFile.FilePath"
              placeholder="例如 C:\Users\me\config.json 或 /etc/nginx/nginx.conf"/>
        </el-form-item>
        <el-form-item label="名称">
          <el-input v-model="newFile.Name" placeholder="可选，留空自动使用文件名"/>
        </el-form-item>
        <el-form-item label="备注">
          <el-input
              v-model="newFile.Remark"
              type="textarea"
              :rows="2"
              placeholder="可选备注"/>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showCreateModal = false">取消</el-button>
        <el-button type="primary" @click="createFile">登记</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
/* 编辑器需要确定高度：内容区可用高度 ≈ 视口 - 顶栏 - 内容留白 - 页面头/tabs */
.quickedit-root {
  display: flex;
  flex-direction: column;
  height: max(520px, calc(100vh - var(--header-h) - 240px));
  min-height: 520px;
}

.quickedit-loading {
  width: 160px;
}

/* 文件标签栏：GitHub 下划线 tabs（替代旧版胶囊标签） */
.quickedit-filebar {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 2px;
  min-height: 38px;
  margin-bottom: var(--space-md);
  border-bottom: 1px solid var(--borderColor-default);
  overflow-x: auto;
  scrollbar-width: none;
}

.quickedit-filebar::-webkit-scrollbar {
  display: none;
}

.quickedit-file-tab {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  gap: var(--space-05);
  height: 36px;
  padding: 0 var(--space-md);
  border: none;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--fgColor-muted);
  font-family: inherit;
  font-size: var(--font-sm);
  font-weight: 500;
  cursor: pointer;
  transition: color var(--ease-fast), border-color var(--ease-fast), background var(--ease-fast);
}

.quickedit-file-tab:hover {
  color: var(--fgColor-default);
  background: var(--bgColor-neutral-muted);
}

.quickedit-file-tab.active {
  color: var(--fgColor-default);
  font-weight: 600;
  border-bottom-color: var(--fgColor-accent);
}

.quickedit-file-tab:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: -2px;
}

.quickedit-file-tab-name {
  white-space: nowrap;
}

.quickedit-file-tab-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  border-radius: var(--radius-sm);
  color: var(--fgColor-muted);
  font-size: var(--font-base);
  line-height: 1;
}

.quickedit-file-tab-close:hover {
  background: var(--bgColor-neutral-muted);
  color: var(--fgColor-danger);
}

.quickedit-file-empty {
  padding: 0 var(--space-sm);
}

.quickedit-empty {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 1px dashed var(--borderColor-default);
  border-radius: var(--radius-md);
  background: var(--bgColor-muted);
  padding: 80px 0;
  text-align: center;
  color: var(--el-text-color-secondary);
}

.quickedit-editor-wrap {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  border: 1px solid var(--borderColor-default);
  border-radius: var(--radius-md);
  background: var(--el-bg-color);
  overflow: hidden;
}

.quickedit-editor-header {
  display: flex;
  flex-wrap: wrap;
  border-bottom: 1px solid var(--borderColor-muted);
  background: var(--bgColor-muted);
  min-height: 44px;
}

.quickedit-snapshot-bar {
  flex: 1;
  padding: var(--space-05) var(--space-md);
  display: flex;
  align-items: center;
  gap: var(--space-05);
  flex-wrap: wrap;
  border-right: 1px solid var(--borderColor-muted);
}

.quickedit-section-label {
  font-weight: 600;
  color: var(--fgColor-default);
  white-space: nowrap;
}

.quickedit-snapshot-select {
  flex: 1;
  min-width: 120px;
  max-width: 260px;
}

.quickedit-page-btn {
  padding: var(--space-xs) var(--space-05);
}

.quickedit-file-info {
  flex: 1;
  padding: var(--space-05) var(--space-md);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-md);
  min-width: 0;
}

.quickedit-file-name {
  font-weight: 600;
  color: var(--fgColor-default);
}

.quickedit-file-path {
  margin-top: 2px;
}

.quickedit-file-actions {
  flex-shrink: 0;
  margin-left: var(--space-md);
  display: flex;
  gap: var(--space-05);
}

.quickedit-diff-container {
  flex: 1;
  min-height: 0;
}

.quickedit-diff-skeleton {
  height: 100%;
}

.quickedit-status-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-sm);
  min-height: 32px;
  padding: 0 var(--space-md);
  border-top: 1px solid var(--borderColor-muted);
  background: var(--bgColor-muted);
}

.quickedit-sync-state {
  display: inline-flex;
  align-items: center;
  gap: var(--space-05);
  color: var(--el-text-color-secondary);
  font-size: var(--font-xs);
}

.quickedit-sync-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--el-color-success);
}

.quickedit-sync-state.is-dirty {
  color: var(--el-color-warning);
}

.quickedit-sync-state.is-dirty .quickedit-sync-dot {
  background: var(--el-color-warning);
}

@media (max-width: 900px) {
  .quickedit-editor-header {
    flex-direction: column;
  }

  .quickedit-snapshot-bar {
    border-right: none;
    border-bottom: 1px solid var(--el-border-color-lighter);
  }

  .quickedit-file-info {
    width: 100%;
    box-sizing: border-box;
  }
}
</style>