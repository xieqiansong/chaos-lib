// 快速编辑页面的状态与动作（从 QuickEdit.vue 抽出的 composable，便于测试与复用）。
// 约定：请求全部走 ./api；失败写入页面 error（不弹 toast），由 QuickEdit.vue 的内联 el-alert 展示。
import {computed, ref} from 'vue'
import {resolveErrorMessage} from '@/api/error'
import {
    createQuickEditFile,
    deleteQuickEditFile,
    getQuickEditContent,
    getQuickEditSnapshot,
    listQuickEditFiles,
    listQuickEditSnapshots,
    restoreQuickEditSnapshot,
    updateQuickEditContent,
    type QuickEditFile,
    type QuickEditSnapshot,
} from './api'

interface UseQuickEditOptions {
    /** 顶部全局搜索词（响应式取值函数） */
    searchText: () => string
}

export function useQuickEdit(options: UseQuickEditOptions) {
    const files = ref<QuickEditFile[]>([])
    const error = ref('')
    const loading = ref(false)

    const showCreateModal = ref(false)
    const newFile = ref({
        Name: '',
        FilePath: '',
        Remark: '',
    })

    const activeFileId = ref<number | null>(null)
    const content = ref('')
    const originalContent = ref('')
    const isDirty = ref(false)
    const saving = ref(false)
    const contentLoading = ref(false)

    const snapshots = ref<QuickEditSnapshot[]>([])
    const snapshotPage = ref(1)
    const snapshotTotal = ref(0)
    const snapshotLoading = ref(false)
    const selectedSnapshotId = ref<number | null>(null)
    const snapshotContent = ref('')
    const snapshotContentLoading = ref(false)

    async function fetchFiles() {
        loading.value = true
        error.value = ''
        try {
            files.value = await listQuickEditFiles()
            autoSelectLatest()
        } catch (e) {
            error.value = '获取文件列表失败'
            console.error(e)
        } finally {
            loading.value = false
        }
    }

    function autoSelectLatest() {
        if (files.value.length === 0) return
        const latest = files.value.reduce((a, b) => {
            const ta = new Date(a.UpdatedAt || a.CreatedAt).getTime()
            const tb = new Date(b.UpdatedAt || b.CreatedAt).getTime()
            return ta > tb ? a : b
        })
        if (activeFileId.value !== latest.ID) {
            void openFile(latest)
        }
    }

    async function createFile() {
        if (!newFile.value.FilePath.trim()) {
            error.value = '请填写文件路径'
            return
        }
        try {
            await createQuickEditFile({
                Name: newFile.value.Name,
                FilePath: newFile.value.FilePath,
                Remark: newFile.value.Remark,
            })
            showCreateModal.value = false
            newFile.value = {Name: '', FilePath: '', Remark: ''}
            await fetchFiles()
        } catch (e) {
            error.value = resolveErrorMessage(e, '创建文件失败')
            console.error(e)
        }
    }

    async function deleteFile(id: number) {
        try {
            await deleteQuickEditFile(id)
            if (activeFileId.value === id) {
                activeFileId.value = null
                content.value = ''
                originalContent.value = ''
                isDirty.value = false
            }
            await fetchFiles()
        } catch (e) {
            error.value = resolveErrorMessage(e, '删除失败')
            console.error(e)
        }
    }

    async function openFile(file: QuickEditFile) {
        if (activeFileId.value === file.ID) return
        activeFileId.value = file.ID
        contentLoading.value = true
        error.value = ''
        try {
            const result = await getQuickEditContent(file.ID)
            content.value = result.content
            originalContent.value = result.content
            isDirty.value = false
            // 同时加载快照列表
            snapshotPage.value = 1
            snapshots.value = []
            snapshotTotal.value = 0
            selectedSnapshotId.value = null
            snapshotContent.value = ''
            await fetchSnapshots()
        } catch (e) {
            error.value = '获取文件内容失败'
            console.error(e)
        } finally {
            contentLoading.value = false
        }
    }

    function handleContentChange(val: string) {
        content.value = val
        isDirty.value = val !== originalContent.value
        if (error.value) error.value = ''
    }

    async function saveContent() {
        if (!isDirty.value || activeFileId.value === null) return
        saving.value = true
        error.value = ''
        try {
            await updateQuickEditContent(activeFileId.value, content.value)
            originalContent.value = content.value
            isDirty.value = false
            await fetchFiles()
        } catch (e) {
            error.value = resolveErrorMessage(e, '保存失败')
            console.error(e)
        } finally {
            saving.value = false
        }
    }

    function resetContent() {
        if (!isDirty.value) return
        content.value = originalContent.value
        isDirty.value = false
        error.value = ''
    }

    async function fetchSnapshots() {
        if (activeFileId.value === null) return
        snapshotLoading.value = true
        try {
            const result = await listQuickEditSnapshots(activeFileId.value, snapshotPage.value, 20)
            snapshots.value = result.list ?? []
            snapshotTotal.value = result.pagination?.total ?? 0
            if (snapshots.value.length > 0 && selectedSnapshotId.value === null) {
                void viewSnapshot(snapshots.value[0])
            }
        } catch (e) {
            error.value = '获取快照失败'
            console.error(e)
        } finally {
            snapshotLoading.value = false
        }
    }

    async function viewSnapshot(snap: QuickEditSnapshot) {
        if (activeFileId.value === null) return
        selectedSnapshotId.value = snap.ID
        snapshotContentLoading.value = true
        try {
            const result = await getQuickEditSnapshot(activeFileId.value, snap.ID)
            snapshotContent.value = result.content ?? ''
        } catch (e) {
            console.error(e)
            snapshotContent.value = ''
        } finally {
            snapshotContentLoading.value = false
        }
    }

    function onSnapshotSelect(snapshotId: number) {
        const snap = snapshots.value.find(s => s.ID === snapshotId)
        if (snap) {
            void viewSnapshot(snap)
        }
    }

    async function restoreSnapshot() {
        if (activeFileId.value === null || selectedSnapshotId.value === null) return
        try {
            await restoreQuickEditSnapshot(activeFileId.value, selectedSnapshotId.value)
            activeFileId.value = null
            await fetchFiles()
        } catch (e) {
            error.value = resolveErrorMessage(e, '回滚失败')
            console.error(e)
        }
    }

    function formatTime(t: string): string {
        if (!t) return ''
        try {
            const d = new Date(t)
            return d.toLocaleString('zh-CN', {hour12: false})
        } catch {
            return t
        }
    }

    const activeFile = computed(() =>
        files.value.find((f) => f.ID === activeFileId.value) || null
    )

    const diffOriginal = computed(() =>
        selectedSnapshotId.value ? snapshotContent.value : originalContent.value
    )

    const codeLanguage = computed(() => {
        const name = activeFile.value?.Name || activeFile.value?.FilePath || ''
        const ext = name.split('.').pop()?.toLowerCase()
        const map: Record<string, string> = {
            js: 'javascript', ts: 'typescript', vue: 'html', jsx: 'javascript', tsx: 'typescript',
            json: 'json', xml: 'xml', html: 'html', css: 'css', scss: 'scss', less: 'less',
            py: 'python', go: 'go', rs: 'rust', java: 'java', c: 'c', cpp: 'cpp', h: 'c',
            sh: 'bash', bash: 'bash', zsh: 'bash', yml: 'yaml', yaml: 'yaml', toml: 'ini',
            md: 'markdown', sql: 'sql', php: 'php', rb: 'ruby', swift: 'swift', kt: 'kotlin',
            dockerfile: 'dockerfile', makefile: 'makefile',
        }
        return ext && map[ext] ? map[ext] : 'plaintext'
    })

    const filteredFiles = computed(() => {
        const q = options.searchText().trim().toLowerCase()
        if (!q) return files.value
        return files.value.filter(
            (f) =>
                f.Name.toLowerCase().includes(q) ||
                f.FilePath.toLowerCase().includes(q) ||
                f.Remark.toLowerCase().includes(q)
        )
    })

    return {
        files,
        error,
        loading,
        showCreateModal,
        newFile,
        activeFileId,
        content,
        originalContent,
        isDirty,
        saving,
        contentLoading,
        snapshots,
        snapshotPage,
        snapshotTotal,
        snapshotLoading,
        selectedSnapshotId,
        snapshotContent,
        snapshotContentLoading,
        activeFile,
        diffOriginal,
        codeLanguage,
        filteredFiles,
        fetchFiles,
        createFile,
        deleteFile,
        openFile,
        handleContentChange,
        saveContent,
        resetContent,
        fetchSnapshots,
        viewSnapshot,
        onSnapshotSelect,
        restoreSnapshot,
        formatTime,
    }
}