// 个人物品页面（Items.vue）的状态与动作：列表配置、编辑/购入/补货/装配/详情抽屉/派生查询。
// 页面只保留模板绑定；接口契约在 api.ts，表单校验复用 useFormDefaults。
import {computed, onMounted, reactive, ref} from 'vue'
import type {DataTableColumn, FormField, FormValue} from '@/components/dataTable/types'
import {prompt, showError} from '@/utils/message'
import {useCrudAction} from '@/composables/useCrudAction'
import {validateFormFields} from '@/composables/useFormDefaults'
import {
    itemsApi,
    itemActions,
    itemQueries,
    listItemRecords,
    ITEM_TYPE_OPTIONS,
    STATUS_OPTIONS,
    STATUS_LABEL,
    type Item,
    type ItemPurchasePayload,
    type ItemRecord,
    type ComponentView,
    type AssemblyHistory,
    type CategoryStat,
    type ReplenishCycle,
} from './api'
import {listDictOptions} from '@/plugins/datadict/api'

export function useItems() {
    const tableRef = ref<{ refresh: () => void } | null>(null)
    // 修改弹窗单独一个控制器：其 running 只驱动弹窗保存按钮；其余动作共用 run
    const {running: editSaving, run: runEdit} = useCrudAction()
    const {run} = useCrudAction()

    // 分类 / 位置 / 来源下拉选项（统一从数据字典加载）
    const categoryOptions = ref<{label: string; value: number}[]>([])
    const locationOptions = ref<{label: string; value: number}[]>([])
    const sourceOptions = ref<{label: string; value: string}[]>([])

    const columns: DataTableColumn[] = [
        {field: 'Name', title: '名称', minWidth: 160, searchable: true},
        {field: 'ItemType', title: '类型', width: 90, formatter: (r: Item) => (r.ItemType === 1 ? '耐用品' : '消耗品')},
        {field: 'CategoryID', title: '分类', width: 110, formatter: (r: Item) => {
            const opt = categoryOptions.value.find(o => o.value === r.CategoryID)
            return opt ? opt.label : ''
        }},
        {field: 'Quantity', title: '数量', width: 100, sortable: true, formatter: (r: Item) => `${r.Quantity} ${r.Unit || ''}`},
        {field: 'Status', title: '状态', width: 90, formatter: (r: Item) => STATUS_LABEL[r.Status] || r.Status},
        {field: 'PurchasePrice', title: '价格', width: 100, formatter: (r: Item) => (r.PurchasePrice != null ? `¥${r.PurchasePrice}` : '')},
        {field: 'PurchaseChannel', title: '来源', width: 100},
        {field: 'PurchaseDate', title: '购买日期', minWidth: 120, type: 'datetime', datetimeFormat: 'yyyy-MM-dd'},
        {field: 'actions', title: '操作', width: 130, fixed: 'right', type: 'actions'},
    ]

    // 内置增改查表单字段（数量受后端保护，禁止在此直接编辑；状态变更建议走抽屉里的业务动作）
    const fields = computed<FormField[]>(() => [
        {field: 'Name', title: '名称', type: 'text', span: 12, required: true},
        {field: 'ItemType', title: '类型', type: 'select', span: 12, options: ITEM_TYPE_OPTIONS},
        {field: 'CategoryID', title: '分类', type: 'select', span: 12, options: categoryOptions.value, defaultValue: null, clearable: true},
        {field: 'LocationID', title: '位置', type: 'select', span: 12, options: locationOptions.value, defaultValue: null, clearable: true},
        {field: 'Brand', title: '品牌', type: 'text', span: 12},
        {field: 'Model', title: '型号', type: 'text', span: 12},
        {field: 'Spec', title: '规格', type: 'text', span: 12},
        {field: 'Color', title: '颜色', type: 'text', span: 12},
        {field: 'Unit', title: '单位', type: 'text', span: 12, defaultValue: '个'},
        {field: 'MinQuantity', title: '低库存阈值', type: 'number', span: 12, min: 0, defaultValue: null},
        {field: 'Status', title: '状态', type: 'select', span: 12, options: STATUS_OPTIONS},
        {field: 'SerialNo', title: '序列号', type: 'text', span: 12},
        {field: 'PurchaseChannel', title: '购入来源', type: 'select', span: 12, options: sourceOptions.value, clearable: true, allowCreate: true},
        {field: 'PurchasePrice', title: '购买价', type: 'number', span: 12, min: 0, precision: 2, step: 0.01, defaultValue: null},
        {field: 'PurchaseDate', title: '购买日期', type: 'datetime', span: 12},
        {field: 'WarrantyEnd', title: '保修到期', type: 'datetime', span: 12},
        {field: 'ExpireDate', title: '保质期', type: 'datetime', span: 12},
        {field: 'Tags', title: '标签', type: 'text', span: 12, placeholder: '逗号分隔'},
        {field: 'Remark', title: '备注', type: 'textarea', span: 24, rows: 2},
    ])

    // 修改物品：复用内置表单字段配置（fields），只提交表单内的字段。
    // quantity 不在 fields 中，后端也做了保护，不会误改库存。
    const editVisible = ref(false)
    const editForm = reactive<Record<string, FormValue>>({})
    let editingId = 0

    function openEdit(row: Item) {
        editingId = row.ID
        for (const f of fields.value) {
            const v = row[f.field as keyof Item]
            editForm[f.field] = (v === undefined || v === '' ? (f.defaultValue ?? null) : v) as FormValue
        }
        editVisible.value = true
    }

    function submitEdit() {
        const message = validateFormFields(fields.value, editForm)
        if (message) {
            showError(message)
            return
        }
        runEdit(async () => {
            await itemsApi.update(editingId, {...editForm} as Partial<Item>)
            editVisible.value = false
        }, {
            success: '修改成功',
            error: '修改失败',
            onDone: () => tableRef.value?.refresh(),
        })
    }

    // ── 详情抽屉 ──
    const drawerVisible = ref(false)
    const current = ref<Item | null>(null)
    const recordRows = ref<ItemRecord[]>([])
    const hostConfigRows = ref<ComponentView[]>([])
    const componentHistoryRows = ref<AssemblyHistory[]>([])
    const activeTab = ref('records')

    async function openDetail(row: Item) {
        current.value = row
        drawerVisible.value = true
        activeTab.value = 'records'
        await loadRecords()
        await loadAssemblies()
    }

    async function loadRecords() {
        if (!current.value) return
        recordRows.value = await listItemRecords(current.value.ID)
    }

    async function loadAssemblies() {
        if (!current.value) return
        const [host, hist] = await Promise.all([
            itemQueries.hostConfig(current.value.ID),
            itemQueries.componentHistory(current.value.ID),
        ])
        hostConfigRows.value = host || []
        componentHistoryRows.value = hist || []
    }

    // ── 购入新物品 ──
    const purchaseVisible = ref(false)
    const purchaseForm = reactive({
        Name: '', ItemType: 1, CategoryID: null as number | null, LocationID: null as number | null,
        Brand: '', Model: '', Spec: '', Color: '', SerialNo: '', Unit: '个', Quantity: 1, Status: 'in_use',
        MinQuantity: null as number | null, PurchaseChannel: null as string | null, PurchasePrice: null as number | null,
        PurchaseDate: null as string | null, WarrantyEnd: null as string | null, ExpireDate: null as string | null,
        Tags: '', Remark: '',
        RecordDate: new Date().toISOString(), Note: '',
    })

    function resetPurchase() {
        Object.assign(purchaseForm, {
            Name: '', ItemType: 1, CategoryID: null, LocationID: null, Brand: '', Model: '',
            Spec: '', Color: '', SerialNo: '', Unit: '个', Quantity: 1, Status: 'in_use', MinQuantity: null,
            PurchaseChannel: null, PurchasePrice: null, PurchaseDate: null, WarrantyEnd: null, ExpireDate: null, Tags: '', Remark: '',
            RecordDate: new Date().toISOString(), Note: '',
        })
    }

    function submitPurchase() {
        run(async () => {
            const payload: ItemPurchasePayload = {
                item: {
                    Name: purchaseForm.Name, ItemType: purchaseForm.ItemType, CategoryID: purchaseForm.CategoryID,
                    LocationID: purchaseForm.LocationID, Brand: purchaseForm.Brand || null, Model: purchaseForm.Model || null,
                    Spec: purchaseForm.Spec || null, Color: purchaseForm.Color || null, SerialNo: purchaseForm.SerialNo || null,
                    Unit: purchaseForm.Unit, Quantity: purchaseForm.Quantity, Status: purchaseForm.Status,
                    MinQuantity: purchaseForm.MinQuantity, PurchaseChannel: purchaseForm.PurchaseChannel || null,
                    PurchasePrice: purchaseForm.PurchasePrice,
                    PurchaseDate: purchaseForm.PurchaseDate, WarrantyEnd: purchaseForm.WarrantyEnd, ExpireDate: purchaseForm.ExpireDate,
                    Tags: purchaseForm.Tags || null, Remark: purchaseForm.Remark || null,
                },
                recordDate: purchaseForm.RecordDate, note: purchaseForm.Note || null,
            }
            await itemActions.purchase(payload)
        }, {
            success: '购入成功',
            error: '购入失败',
            onDone: () => { purchaseVisible.value = false; resetPurchase(); tableRef.value?.refresh() },
        })
    }

    // ── 补货 ──
    const replenishVisible = ref(false)
    const replenishForm = reactive({Qty: 1, Amount: null as number | null, RecordDate: new Date().toISOString(), Note: '', ConsumeOld: true})

    function openReplenish() {
        replenishForm.Qty = 1; replenishForm.Amount = null; replenishForm.RecordDate = new Date().toISOString(); replenishForm.Note = ''; replenishForm.ConsumeOld = true
        replenishVisible.value = true
    }

    function submitReplenish() {
        if (!current.value) return
        run(async () => {
            await itemActions.replenish({
                itemId: current.value!.ID, qty: replenishForm.Qty, amount: replenishForm.Amount,
                recordDate: replenishForm.RecordDate, note: replenishForm.Note || null, consumeOld: replenishForm.ConsumeOld,
            })
        }, {success: '补货成功', error: '补货失败', onDone: () => { replenishVisible.value = false; tableRef.value?.refresh(); loadRecords() }})
    }

    // ── 简单动作：消耗 / 借出 / 归还 / 维修 / 处置 / 盘点 ──
    async function simpleAction(kind: 'consume' | 'lend' | 'return' | 'repair' | 'dispose' | 'inventory') {
        if (!current.value) return
        const id = current.value.ID
        const common = {itemId: id, recordDate: new Date().toISOString()}
        if (kind === 'consume') {
            const {value} = await prompt('本次消耗数量', {inputValue: '1'})
            const qty = Number(value)
            if (!(qty > 0)) return
            await run(() => itemActions.consume({...common, qty, note: null}), {success: '消耗成功', error: '消耗失败', onDone: () => { tableRef.value?.refresh(); loadRecords() }})
        } else if (kind === 'inventory') {
            const {value} = await prompt('实际盘点数量', {inputValue: String(current.value.Quantity)})
            const actual = Number(value)
            if (isNaN(actual)) return
            await run(() => itemActions.inventory({...common, actualQty: actual, note: null}), {success: '盘点已修正', error: '盘点失败', onDone: () => { tableRef.value?.refresh(); loadRecords() }})
        } else if (kind === 'repair') {
            const {value} = await prompt('维修费用（可空）', {inputValue: ''})
            const amount = value ? Number(value) : null
            await run(() => itemActions.repair({...common, amount, note: null}), {success: '已记录维修', error: '操作失败', onDone: () => { tableRef.value?.refresh(); loadRecords() }})
        } else {
            const map = {lend: ['借出', itemActions.lend], return: ['归还', itemActions.return], dispose: ['处置', itemActions.dispose]} as const
            const [label, fn] = map[kind]
            await run(() => fn({...common, note: null}), {confirm: `确认${label}该物品？`, success: `${label}成功`, error: '操作失败', onDone: () => { tableRef.value?.refresh(); loadRecords() }})
        }
    }

    // ── 装配 / 拆下（当前物品作为配件，主机从下拉选择）──
    const itemOptions = ref<{label: string; value: number}[]>([])

    async function loadItemOptions() {
        try {
            const res = await itemsApi.fetch({page: 1, pageSize: 500, search: {}})
            itemOptions.value = res.rows
                .filter(it => !current.value || it.ID !== current.value.ID)
                .map(it => ({label: it.Brand ? `${it.Name}（${it.Brand}）` : it.Name, value: it.ID}))
        } catch {
            // 加载失败不阻塞，仅退化为无选项下拉
        }
    }

    const asmVisible = ref(false)
    const asmMode = ref<'install' | 'remove'>('install')
    const asmForm = reactive({HostID: null as number | null, Slot: '', Qty: 1})

    function openAsm(mode: 'install' | 'remove') {
        asmMode.value = mode
        asmForm.HostID = null
        asmForm.Slot = ''
        asmForm.Qty = 1
        loadItemOptions()
        asmVisible.value = true
    }

    function submitAsm() {
        if (!current.value) return
        if (asmMode.value === 'install' && !(asmForm.HostID && asmForm.HostID > 0)) {
            showError('请选择主机')
            return
        }
        const mode = asmMode.value
        const hostId = asmForm.HostID ?? null
        run(async () => {
            if (mode === 'install') {
                await itemActions.install({
                    hostId, componentId: current.value!.ID, slot: asmForm.Slot || null, qty: asmForm.Qty,
                    installedAt: new Date().toISOString(), note: null,
                })
            } else {
                await itemActions.remove({
                    componentId: current.value!.ID, hostId, removedAt: new Date().toISOString(), note: null,
                })
            }
        }, {
            success: mode === 'install' ? '装配成功' : '拆下成功',
            error: mode === 'install' ? '装配失败' : '拆下失败',
            onDone: () => {
                asmVisible.value = false
                tableRef.value?.refresh()
                loadRecords()
                loadAssemblies()
            },
        })
    }

    // ── 派生查询弹窗 ──
    const queryVisible = ref(false)
    const queryTitle = ref('')
    const lowStockRows = ref<Item[]>([])
    const warrantyRows = ref<Item[]>([])
    const statRows = ref<CategoryStat[]>([])
    const forecastRows = ref<ReplenishCycle[]>([])
    const queryTab = ref('low')

    async function openQuery(tab: string) {
        queryTab.value = tab
        queryVisible.value = true
        if (tab === 'low') { queryTitle.value = '消耗品库存告急'; lowStockRows.value = await itemQueries.lowStock() }
        else if (tab === 'warranty') { queryTitle.value = '保修到期提醒(30天)'; warrantyRows.value = await itemQueries.warrantySoon(30) }
        else if (tab === 'stat') { queryTitle.value = '分类统计'; statRows.value = await itemQueries.categoryStats() }
        else if (tab === 'forecast') { queryTitle.value = '补货周期预测'; forecastRows.value = await itemQueries.replenishForecast() }
    }

    onMounted(async () => {
        try {
            const [cats, locs, srcs] = await Promise.all([
                listDictOptions('item_category'),
                listDictOptions('item_location'),
                listDictOptions('purchase_source'),
            ])
            categoryOptions.value = cats.map(c => ({label: c.Label, value: c.ID}))
            locationOptions.value = locs.map(l => ({label: l.Label, value: l.ID}))
            sourceOptions.value = srcs.map(s => ({label: s.Label, value: s.Value}))
            await loadItemOptions()
        } catch {
            // 字典加载失败不阻塞页面，仅退化为无选项下拉
        }
    })

    return {
        tableRef,
        columns,
        fields,
        categoryOptions,
        locationOptions,
        sourceOptions,
        itemOptions,
        editVisible,
        editSaving,
        editForm,
        openEdit,
        submitEdit,
        drawerVisible,
        current,
        recordRows,
        hostConfigRows,
        componentHistoryRows,
        activeTab,
        openDetail,
        purchaseVisible,
        purchaseForm,
        submitPurchase,
        replenishVisible,
        replenishForm,
        openReplenish,
        submitReplenish,
        simpleAction,
        asmVisible,
        asmMode,
        asmForm,
        openAsm,
        submitAsm,
        queryVisible,
        queryTitle,
        queryTab,
        lowStockRows,
        warrantyRows,
        statRows,
        forecastRows,
        openQuery,
    }
}