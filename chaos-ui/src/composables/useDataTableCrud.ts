// DataTable 内置 CRUD 弹窗的状态与动作（从 DataTable.vue 抽出的 composable）：
// 新建 / 编辑 / 查看表单、保存校验、删除确认、行内开关与时间格式化。
import {reactive, ref} from 'vue'
import {format, parseISO} from 'date-fns'
import {useCrudAction} from '@/composables/useCrudAction'
import {showError} from '@/utils/message'
import {defaultForm, validateFormFields} from '@/composables/useFormDefaults'
import type {FormField, FormValue} from '@/components/dataTable/types'

/** 内置 CRUD 需要的 RestApi 方法子集（DataTable 在边界处把 props.api 适配到此形状） */
export interface CrudApiAdapter {
    create(data: Record<string, unknown>): Promise<unknown>
    update(id: number, data: Record<string, unknown>): Promise<unknown>
    remove(id: number): Promise<unknown>
}

export interface DataTableCrudOptions {
    fields: () => FormField[] | undefined
    rowKey: () => string
    nameField: () => string
    switchHandler: () => ((row: never, next: boolean) => unknown) | undefined
    crudApi: () => CrudApiAdapter | undefined
    refresh: () => void
}

export function useDataTableCrud(options: DataTableCrudOptions) {
    const dialogMode = ref<'create' | 'edit'>('create')
    const showDialog = ref(false)
    const showView = ref(false)
    const editingId = ref<number | null>(null)
    // 内置 查看/编辑/删除 统一走动作控制器：确认 → 请求 → 提示 → 刷新
    const {running: saving, run} = useCrudAction()
    const form = reactive<Record<string, FormValue>>({})

    function fillForm(row: unknown) {
        const record = (row ?? {}) as Record<string, unknown>
        for (const field of options.fields() ?? []) {
            form[field.field] = record[field.field] as FormValue
        }
    }

    function openCreate() {
        dialogMode.value = 'create'
        editingId.value = null
        Object.assign(form, defaultForm(options.fields() ?? []))
        showDialog.value = true
    }

    function openEdit(row: unknown) {
        const record = (row ?? {}) as Record<string, unknown>
        dialogMode.value = 'edit'
        const rawId = record[options.rowKey()]
        editingId.value = typeof rawId === 'number' ? rawId : Number(rawId)
        fillForm(row)
        showDialog.value = true
    }

    function openView(row: unknown) {
        fillForm(row)
        showView.value = true
    }

    async function save() {
        const crudApi = options.crudApi()
        if (!crudApi) return
        // 必填（空串 / null / undefined 未填，0 合法）+ 字段自定义 validate 统一校验
        const validateError = validateFormFields(options.fields() ?? [], form)
        if (validateError) {
            showError(validateError)
            return
        }
        await run(async () => {
            if (dialogMode.value === 'create') {
                await crudApi.create({...form})
            } else if (editingId.value != null) {
                await crudApi.update(editingId.value, {...form})
            }
            showDialog.value = false
        }, {
            success: dialogMode.value === 'create' ? '创建成功' : '更新成功',
            error: '保存失败',
            onDone: options.refresh,
        })
    }

    async function remove(row: unknown) {
        const crudApi = options.crudApi()
        if (!crudApi) return
        const record = (row ?? {}) as Record<string, unknown>
        const name = record[options.nameField()] ?? record[options.rowKey()]
        const rawId = record[options.rowKey()]
        const id = typeof rawId === 'number' ? rawId : Number(rawId)
        await run(() => crudApi.remove(id), {
            confirm: `确认删除「${name}」？删除后可在库中恢复（逻辑删除）。`,
            confirmTitle: '警告',
            confirmButtonText: '确认删除',
            type: 'warning',
            success: '删除成功',
            error: '删除失败',
            onDone: options.refresh,
        })
    }

    // 行内开关（type=switch 列）：
    //  - 提供了 switch-handler（自定义副作用，如专属状态路由）→ 走它；
    //  - 否则若 api 是完整 RestApi（含 update）→ 直接调 api.update(row.ID, {[field]: next})，
    //    无副作用的布尔字段零样板，无需各资源再写回调与后端专属路由。
    // 两者皆无（本地数据 / 纯取数函数）时开关禁用。
    async function onSwitchChange(row: unknown, field: string, next: boolean) {
        const handler = options.switchHandler()
        const crudApi = options.crudApi()
        // 既无自定义 handler 也无完整 api（本地数据 / 纯取数函数）时开关禁用，不提示不刷新
        if (!handler && !crudApi) return
        const record = (row ?? {}) as Record<string, unknown>
        await run(async () => {
            if (handler) {
                await handler(row as never, next)
            } else if (crudApi) {
                const rawId = record[options.rowKey()]
                const id = typeof rawId === 'number' ? rawId : Number(rawId)
                await crudApi.update(id, {[field]: next})
            }
        }, {
            success: '状态已更新',
            error: '更新状态失败',
            onDone: options.refresh,
        })
    }

    // 行内时间：type=datetime 的列按标准格式序列化显示（fmt 遵循 date-fns 的 token）
    function formatDateTime(value: unknown, fmt = 'yyyy-MM-dd HH:mm:ss'): string {
        if (value === null || value === undefined || value === '') return ''
        const d = value instanceof Date ? value : parseISO(String(value))
        if (isNaN(d.getTime())) return String(value)
        return format(d, fmt)
    }

    return {
        dialogMode,
        showDialog,
        showView,
        saving,
        form,
        openCreate,
        openEdit,
        openView,
        save,
        remove,
        onSwitchChange,
        formatDateTime,
    }
}