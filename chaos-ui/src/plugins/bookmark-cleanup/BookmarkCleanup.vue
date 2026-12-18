<script setup lang="ts">
// 书签整理：列出长期未使用的书签并归档到「归档/YYYY-MM」，另支持删除空文件夹。
import {computed, onMounted, ref} from 'vue'
import DataTable from '@/components/DataTable.vue'
import {type DataTableColumn} from '@/components/dataTable/types'
import {useCrudAction} from '@/composables/useCrudAction'
import {confirmDanger, showError, showInfo, showSuccess, showWarning} from '@/utils/message'
import {
    getExtensionId,
    hasExtensionId,
    isExtensionApiAvailable,
    setExtensionId,
} from '@/utils/extension'
import {
    archiveBookmark,
    deleteEmptyFolders,
    listEmptyFolders,
    staleBookmarkApi,
    syncBookmarks,
    testExtensionConnection,
    type EmptyFolderOption,
    type StaleBookmark,
} from './api'

const days = ref(90)
const dayOptions = [
    {label: '30 天', value: 30},
    {label: '90 天', value: 90},
    {label: '180 天', value: 180},
    {label: '365 天', value: 365},
]

// ---- 扩展连接配置 ----
const extId = ref(getExtensionId())
const extConfigured = ref(hasExtensionId())
const extApiAvailable = isExtensionApiAvailable()
const testing = ref(false)
const testOk = ref(false)
const extDialogVisible = ref(false)
const folderDialogVisible = ref(false)
const tableRef = ref<InstanceType<typeof DataTable> | null>(null)
const {running: archiving, run} = useCrudAction()
const {running: clearing, run: runClear} = useCrudAction()

function saveExtId() {
    const value = extId.value.trim()
    if (!value) {
        showWarning('请填写扩展 ID')
        return
    }
    setExtensionId(value)
    extConfigured.value = true
    testOk.value = false
    showSuccess('扩展 ID 已保存到本机浏览器')
    void loadFolders()
}

async function testConnection() {
    if (!extConfigured.value) {
        showWarning('请先填写并保存扩展 ID')
        return
    }
    testing.value = true
    try {
        const count = await testExtensionConnection()
        testOk.value = true
        showSuccess(`已连接扩展，读取到 ${count} 个书签节点`)
        void loadFolders()
    } catch (e: any) {
        testOk.value = false
        showError(String(e?.message || e))
    } finally {
        testing.value = false
    }
}

// ---- 删除空文件夹 ----
const emptyFolders = ref<EmptyFolderOption[]>([])
const selectedFolderIds = ref<string[]>([])
const loadingFolders = ref(false)

async function loadFolders() {
    if (!extConfigured.value) return
    loadingFolders.value = true
    try {
        emptyFolders.value = await listEmptyFolders()
        const valid = new Set(emptyFolders.value.map((f) => f.id))
        selectedFolderIds.value = selectedFolderIds.value.filter((id) => valid.has(id))
    } catch (e: any) {
        showError('读取文件夹失败：' + String(e?.message || e))
    } finally {
        loadingFolders.value = false
    }
}

function selectAllEmptyFolders() {
    selectedFolderIds.value = emptyFolders.value.map((f) => f.id)
}

function openFolderDialog() {
    folderDialogVisible.value = true
    void loadFolders()
}

async function doDeleteEmptyFolders() {
    if (!extConfigured.value) {
        showWarning('请先在上方填写扩展 ID')
        return
    }
    if (!selectedFolderIds.value.length) {
        showInfo('请先勾选要删除的空文件夹（可点「全选」）')
        return
    }
    const ids = [...selectedFolderIds.value]
    let ok = false
    try {
        await confirmDanger(
            `确认删除选中的 ${ids.length} 个空文件夹？这些文件夹内没有任何书签，删除后不可撤销。`,
            '删除空文件夹',
            '确认删除',
        )
        ok = true
    } catch {
        return
    }
    if (!ok) return

    await runClear(() => deleteEmptyFolders(ids), {
        success: `已删除 ${ids.length} 个空文件夹`,
        error: '删除失败',
        onDone: () => {
            selectedFolderIds.value = []
            void loadFolders()
            refresh()
        },
    })
}

// ---- 表格 ----
const columns: DataTableColumn[] = [
    {field: 'title', title: '标题', minWidth: 160, searchable: true},
    {field: 'url', title: '网址', minWidth: 220, searchable: true},
    {field: 'lastUsedTime', title: '最后使用', width: 170, type: 'datetime'},
    {field: 'visitCount', title: '访问次数', width: 90, align: 'center'},
    {field: 'archiveFolder', title: '归档目标', width: 150},
    {field: '__actions', title: '操作', width: 100, type: 'actions', fixed: 'right'},
]

const selected = ref<StaleBookmark[]>([])
function onSelectionChange(rows: any[]) {
    selected.value = rows as StaleBookmark[]
}

const fetchData = computed(() => staleBookmarkApi.fetch(days.value))

function refresh() {
    tableRef.value?.refresh()
}

function onDaysChange() {
    selected.value = []
    refresh()
}

async function doArchive(row: StaleBookmark) {
    if (!extConfigured.value) {
        showWarning('请先在上方填写扩展 ID')
        return
    }
    await run(() => archiveBookmark(row), {
        confirm: `确认将「${row.title || row.url}」归档到 ${row.archiveFolder}？`,
        confirmTitle: '归档书签',
        confirmButtonText: '归档',
        type: 'warning',
        success: `已归档到 ${row.archiveFolder}`,
        error: '归档失败',
        onDone: refresh,
    })
}

async function doBatchArchive() {
    if (!selected.value.length) {
        showInfo('请先勾选要归档的书签')
        return
    }
    if (!extConfigured.value) {
        showWarning('请先在上方填写扩展 ID')
        return
    }
    const rows = [...selected.value]
    await run(async () => {
        let done = 0
        const failed: string[] = []
        for (const row of rows) {
            try {
                await archiveBookmark(row, false)
                done++
            } catch (e: any) {
                failed.push(`${row.title || row.url}: ${String(e?.message || e)}`)
            }
        }
        if (done > 0) await syncBookmarks()
        if (failed.length) {
            throw new Error(`${done} 条成功，${failed.length} 条失败：${failed[0]}`)
        }
        return done
    }, {
        confirm: `确认将选中的 ${rows.length} 条书签归档？各条目按最后使用月份进入对应目录。`,
        confirmTitle: '批量归档',
        confirmButtonText: '开始归档',
        type: 'warning',
        success: `已归档 ${rows.length} 条书签`,
        error: (e: any) => String(e?.message || '批量归档失败'),
        onDone: () => {
            selected.value = []
            refresh()
        },
    })
}

onMounted(() => {
    if (!extApiAvailable) {
        showInfo('当前浏览器未提供扩展直连 API，请在 Chrome / Edge 中打开本页面')
    }
    void loadFolders()
})
</script>

<template>
  <div class="bookmark-cleanup-wrapper">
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
      <template #toolbar>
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
      </template>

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
  gap: var(--space-sm);
  flex-wrap: wrap;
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
