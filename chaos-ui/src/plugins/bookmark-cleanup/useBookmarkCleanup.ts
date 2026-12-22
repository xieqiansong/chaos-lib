// 书签整理页面（BookmarkCleanup.vue）的状态与动作：筛选天数、扩展连接配置、空文件夹清理、归档/批量归档。
import {computed, onMounted, ref} from 'vue'
import type {DataTableColumn} from '@/components/dataTable/types'
import {useCrudAction} from '@/composables/useCrudAction'
import {resolveErrorMessage} from '@/api/error'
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

export function useBookmarkCleanup() {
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
    const tableRef = ref<{ refresh: () => void } | null>(null)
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
        } catch (e: unknown) {
            testOk.value = false
            showError(resolveErrorMessage(e))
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
        } catch (e: unknown) {
            showError('读取文件夹失败：' + resolveErrorMessage(e))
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
        try {
            await confirmDanger(
                `确认删除选中的 ${ids.length} 个空文件夹？这些文件夹内没有任何书签，删除后不可撤销。`,
                '删除空文件夹',
                '确认删除',
            )
        } catch {
            return
        }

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
    function onSelectionChange(rows: unknown[]) {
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
                } catch (e: unknown) {
                    failed.push(`${row.title || row.url}: ${resolveErrorMessage(e)}`)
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
            error: (e: unknown) => resolveErrorMessage(e, '批量归档失败'),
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

    return {
        days,
        dayOptions,
        extId,
        extConfigured,
        extApiAvailable,
        testing,
        testOk,
        extDialogVisible,
        folderDialogVisible,
        tableRef,
        archiving,
        clearing,
        saveExtId,
        testConnection,
        emptyFolders,
        selectedFolderIds,
        loadingFolders,
        loadFolders,
        selectAllEmptyFolders,
        openFolderDialog,
        doDeleteEmptyFolders,
        columns,
        fetchData,
        onSelectionChange,
        refresh,
        onDaysChange,
        doArchive,
        doBatchArchive,
    }
}