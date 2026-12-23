<script setup lang="ts">
// 书签整理页：模板绑定与弹窗布局；状态与动作收敛在 useBookmarkCleanup（./useBookmarkCleanup.ts）。
import DataTable from '@/components/DataTable.vue'
import {useBookmarkCleanup} from './useBookmarkCleanup'

const {
  days, dayOptions, extId, extConfigured, extApiAvailable, testing, testOk, extDialogVisible,
  folderDialogVisible, tableRef, archiving, clearing, saveExtId, testConnection, emptyFolders,
  selectedFolderIds, loadingFolders, loadFolders, selectAllEmptyFolders, openFolderDialog,
  doDeleteEmptyFolders, columns, fetchData, onSelectionChange, refresh, onDaysChange, doArchive,
  doBatchArchive,
} = useBookmarkCleanup()
</script>


<template>
  <div class="bookmark-cleanup-wrapper">
    <div class="page-head">
      <div>
        <h1 class="page-title">书签整理</h1>
        <p class="page-subtitle">清理长期未使用的书签与空文件夹，并批量归档到指定文件夹</p>
      </div>
      <div class="bm-toolbar">
        <el-button size="small" plain @click="extDialogVisible = true">
          扩展连接
          <el-tag v-if="testOk" size="small" type="success" effect="light" class="bm-btn-tag">已连通</el-tag>
          <el-tag v-else-if="extConfigured" size="small" type="info" effect="light" class="bm-btn-tag">已配置</el-tag>
          <el-tag v-else size="small" type="warning" effect="light" class="bm-btn-tag">未配置</el-tag>
        </el-button>
        <el-button size="small" plain @click="openFolderDialog">
          空文件夹清理
          <span v-if="emptyFolders.length" class="bm-badge">{{ emptyFolders.length }}</span>
        </el-button>
        <span class="bm-hint">未使用时长</span>
        <el-select v-model="days" size="small" class="bm-days-select" @change="onDaysChange">
          <el-option v-for="o in dayOptions" :key="o.value" :label="o.label" :value="o.value"/>
        </el-select>
        <el-button size="small" type="danger" plain :loading="archiving" @click="doBatchArchive">
          批量归档
        </el-button>
        <el-button size="small" @click="refresh">刷新</el-button>
      </div>
    </div>

    <el-alert
        v-if="!extApiAvailable"
        type="warning"
        show-icon
        :closable="false"
        title="当前浏览器不支持扩展直连：请安装 chaos-browser-extension，并在 Chrome / Edge 中打开本页面"
        class="bm-alert"
    />

    <DataTable
        ref="tableRef"
        :columns="columns"
        :api="fetchData"
        :selection="true"
        :enabled-actions="[]"
        row-key="id"
        title="长期未使用的书签"
        @selection-change="onSelectionChange"
    >
      <template #url="{row}">
        <a :href="row.url" target="_blank" rel="noopener" :title="row.url">{{ row.url }}</a>
      </template>

      <template #lastUsedTime="{row}">
        <el-tag size="small" :type="row.lastVisitTime > 0 ? 'success' : 'info'" effect="plain">
          {{ row.lastUsedTime }}
        </el-tag>
        <span v-if="row.lastVisitTime > 0" class="bm-sub">历史访问</span>
        <span v-else class="bm-sub">加入时间</span>
      </template>

      <template #actions="{row}">
        <el-button size="small" text type="primary" :loading="archiving" @click="doArchive(row)">
          归档
        </el-button>
      </template>
    </DataTable>

    <!-- 扩展连接设置：从工具栏按钮打开，避免常驻占用表格空间 -->
    <el-dialog v-model="extDialogVisible" title="扩展连接" width="480px" destroy-on-close>
      <p class="bm-dialog-hint">扩展 ID 保存在本机浏览器，用于向扩展发送书签操作指令。可在 chrome://extensions 中查看。</p>
      <div class="bm-dialog-row">
        <el-input
            v-model="extId"
            size="small"
            clearable
            placeholder="填写浏览器扩展 ID"
            class="bm-ext-input"
            @keyup.enter="saveExtId"
        />
        <el-button size="small" type="primary" plain :disabled="!extId.trim()" @click="saveExtId">
          保存
        </el-button>
      </div>
      <div class="bm-dialog-row mt-sm">
        <el-button
            size="small"
            :loading="testing"
            :disabled="!extConfigured"
            @click="testConnection"
        >
          测试连接
        </el-button>
        <el-tag v-if="testOk" size="small" type="success" effect="light">已连通</el-tag>
        <el-tag v-else-if="extConfigured" size="small" type="info" effect="light">已配置</el-tag>
        <el-tag v-else size="small" type="warning" effect="light">未配置</el-tag>
      </div>
      <template #footer>
        <el-button size="small" @click="extDialogVisible = false">关闭</el-button>
      </template>
    </el-dialog>

    <!-- 空文件夹清理：从工具栏按钮打开 -->
    <el-dialog v-model="folderDialogVisible" title="空文件夹清理" width="560px" destroy-on-close>
      <p class="bm-dialog-hint">自动找出不含任何书签的文件夹，勾选后删除；内置目录不会列入。此操作不可撤销。</p>
      <el-select
          v-model="selectedFolderIds"
          size="small"
          multiple
          filterable
          collapse-tags
          :placeholder="emptyFolders.length ? '选择要删除的空文件夹' : '暂无空文件夹'"
          :loading="loadingFolders"
          class="bm-folder-select"
      >
        <el-option
            v-for="f in emptyFolders"
            :key="f.id"
            :label="`${f.label.trim()}${f.childCount ? `（含 ${f.childCount} 个空子目录）` : ''}`"
            :value="f.id"
        />
      </el-select>
      <div class="bm-dialog-row mt-sm">
        <el-button
            size="small"
            type="danger"
            plain
            :loading="clearing"
            :disabled="!selectedFolderIds.length"
            @click="doDeleteEmptyFolders"
        >
          删除选中
        </el-button>
        <el-button
            size="small"
            :disabled="!extConfigured || !emptyFolders.length"
            @click="selectAllEmptyFolders"
        >
          全选
        </el-button>
        <el-button size="small" :loading="loadingFolders" :disabled="!extConfigured" @click="loadFolders">
          刷新
        </el-button>
        <span v-if="emptyFolders.length" class="bm-sub">检测到 {{ emptyFolders.length }} 个</span>
      </div>
      <template #footer>
        <el-button size="small" @click="folderDialogVisible = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.bookmark-cleanup-wrapper {
  display: flex;
  flex-direction: column;
  gap: var(--space-md);
}

.bm-alert {
  margin-bottom: 0;
}

.bm-hint {
  color: var(--el-text-color-secondary);
  font-size: var(--font-sm);
}

.bm-dialog-hint {
  margin: 0 0 var(--space-md);
  color: var(--el-text-color-secondary);
  font-size: var(--font-sm);
  line-height: 1.5;
}

.bm-dialog-row {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  flex-wrap: wrap;
}

.bm-ext-input {
  flex: 1;
  min-width: 240px;
}

.bm-badge {
  display: inline-block;
  min-width: 16px;
  padding: 0 4px;
  border-radius: 8px;
  background: var(--el-color-danger);
  color: #fff;
  font-size: var(--font-xs);
  line-height: 16px;
  text-align: center;
}

.bm-folder-select {
  width: 100%;
}

.bm-toolbar {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--space-sm);
  flex-wrap: wrap;
  min-width: 0;
}

.bm-btn-tag {
  margin-left: var(--space-xs);
}

.bm-days-select {
  width: 110px;
}

.bm-sub {
  margin-left: var(--space-05);
  color: var(--el-text-color-secondary);
  font-size: var(--font-xs);
}
</style>
