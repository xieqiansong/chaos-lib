// 环境变量页面（Environment.vue）的状态与动作：读取/同步/行内编辑/展开子项/拖拽排序/防抖自动保存。
// 页面只保留模板绑定；接口契约在 api.ts，纯函数（拆分/过滤排序）在 envHelpers.ts。
import {onMounted, onUnmounted, ref} from 'vue'
import {useCrudAction} from '@/composables/useCrudAction'
import {showSuccess, showWarning} from '@/utils/message'
import {getEnvVariables, syncEnvVariables, patchEnvVariables, buildPatch, type EnvResponse} from './api'
import {filterEnvEntries, splitEnvItems} from './envHelpers'

type Scope = 'system' | 'user'

interface PendingSave {
    timer: ReturnType<typeof setTimeout>
    scope: Scope
    key: string
}

export function useEnvVars(options: {searchText: () => string}) {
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
        return splitEnvItems(value)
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
        return filterEnvEntries(sectionOf(scope), options.searchText())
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

    /** 子项改动后写回整值：按变量分别防抖，合并连续输入与拖拽（记录 scope/key 以便卸载时冲刷） */
    const saveTimers = new Map<string, PendingSave>()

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
        if (existing) clearTimeout(existing.timer)
        const timer = setTimeout(() => {
            saveTimers.delete(id)
            void autoSave(scope, key)
        }, 150)
        saveTimers.set(id, {timer, scope, key})
    }

    async function flushAutoSave(scope: Scope, key: string) {
        const id = editId(scope, key)
        const pending = saveTimers.get(id)
        if (pending) {
            clearTimeout(pending.timer)
            saveTimers.delete(id)
        }
        await autoSave(scope, key)
    }

    /** 卸载时把仍在防抖窗口内的保存立即发出，避免丢失最后 150ms 的编辑 */
    async function flushAllPendingSaves() {
        const pending = [...saveTimers.values()]
        saveTimers.clear()
        for (const item of pending) clearTimeout(item.timer)
        await Promise.all(pending.map((item) => autoSave(item.scope, item.key)))
    }

    onUnmounted(() => {
        void flushAllPendingSaves()
    })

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
        void fetchEnv()
    })

    return {
        data,
        loading,
        addSaving,
        scopes,
        scopeTitles,
        expandedKeys,
        selectedKey,
        editArrays,
        inlineEdit,
        inlineValue,
        dragging,
        showAddDialog,
        addTargetScope,
        newKey,
        newValue,
        vFocusSelect,
        editId,
        isExpanded,
        filteredVariables,
        toggleExpand,
        selectVar,
        fetchEnv,
        syncEnv,
        blurSubInput,
        startInlineEdit,
        cancelInlineEdit,
        commitInlineEdit,
        autoSave,
        flushAutoSave,
        addArrayItem,
        removeSubItem,
        onDragStart,
        onDragOver,
        onDrop,
        onDragEnd,
        deleteVar,
        openAddDialog,
        addVariable,
    }
}