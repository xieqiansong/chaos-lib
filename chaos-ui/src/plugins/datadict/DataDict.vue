<script setup lang="ts">
// 数据字典（GitHub master-detail 风格）：左侧字典类型条目列表，右侧当前类型下的数据项条目列表。
// 先建「字典类型」（如 存放位置 / 物品分类 / 购入来源），再在类型下维护「字典数据项」（可父子级）。
// 其他业务模块统一通过 TypeCode + Value 引用。两栏共用 DataList（取数/搜索/分页/CRUD 弹窗/开关统一复用）。
import {computed, ref} from 'vue'
import DataList from '@/components/DataList.vue'
import CompactEmpty from '@/components/CompactEmpty.vue'
import type {CrudAction, DataTableColumn, FormField} from '@/components/dataTable/types'
import {
    dictTypeApi,
    createDictDataApi,
    listDictDataAll,
    type DictType,
    type DictData,
} from './api'

interface DataListRef {
    onSwitchChange: (row: unknown, field: string, next: boolean) => Promise<void>
}

const typeListRef = ref<DataListRef | null>(null)
const dataListRef = ref<DataListRef | null>(null)

// ── 字典类型（左栏） ─────────────────────────────────────
// 列表不渲染表头/列，这里只保留搜索需要的字段配置（与原搜索项一致）
const typeColumns: DataTableColumn[] = [
    {field: 'Name', title: '类型名称', searchable: true, search: {placeholder: '搜索类型名称'}},
    {field: 'Code', title: '类型编码', searchable: true, search: {placeholder: '搜索类型编码'}},
    {field: 'Remark', title: '备注', searchable: true, search: {placeholder: '搜索备注'}},
]

const typeFields: FormField[] = [
    {field: 'Name', title: '类型名称', type: 'text', span: 12, required: true, placeholder: '如 存放位置'},
    {field: 'Code', title: '类型编码', type: 'text', span: 12, required: true, placeholder: '如 item_location（唯一引用键）'},
    {field: 'Sort', title: '排序', type: 'number', span: 12, min: 0, defaultValue: 0},
    {field: 'Status', title: '启用', type: 'switch', span: 12, defaultValue: true},
    {field: 'Remark', title: '备注', type: 'textarea', rows: 2, placeholder: '可选说明'},
]

// 左栏较窄：不提供「查看」，保留 新建 / 编辑 / 删除，减少行尾动作宽度
const typeEnabledActions: CrudAction[] = ['create', 'edit', 'delete']

function onTypeStatusChange(row: DictType, next: boolean) {
    return dictTypeApi.setStatus(row.ID, next)
}

function onTypeStatusSwitch(row: DictType, next: boolean) {
    return typeListRef.value?.onSwitchChange(row, 'Status', next)
}

const typeRows = ref<DictType[]>([])
const typeOptions = ref<{ label: string; value: string }[]>([])
const selectedCode = ref('')

const selectedType = computed(() => typeRows.value.find(t => t.Code === selectedCode.value) ?? null)
const selectedTypeId = computed(() => selectedType.value?.ID ?? null)
const selectedTypeName = computed(() => selectedType.value?.Name || '')

// 类型加载完成后回填下拉选项；当前选中类型不存在（首次加载 / 编码被改 / 被删）时默认选第一个
function onTypesLoaded(rows: unknown[]) {
    const list = rows as DictType[]
    typeRows.value = list
    typeOptions.value = list.map(t => ({label: t.Name, value: t.Code}))
    if (!selectedCode.value || !typeOptions.value.some(o => o.value === selectedCode.value)) {
        selectedCode.value = typeOptions.value[0]?.value ?? ''
    }
}

function onTypeRowClick(row: DictType) {
    selectedCode.value = row.Code
}

// ── 字典数据项（右栏） ───────────────────────────────────
const dataColumns: DataTableColumn[] = [
    {field: 'Label', title: '显示名称', searchable: true, search: {placeholder: '搜索显示名称'}},
    {field: 'Value', title: '值/编码', searchable: true, search: {placeholder: '搜索值/编码'}},
]

const dataFieldsBase: FormField[] = [
    {field: 'Label', title: '显示名称', type: 'text', span: 12, required: true, placeholder: '如 家'},
    {field: 'Value', title: '值/编码', type: 'text', span: 12, required: true, placeholder: '如 home（存业务表的取值）'},
    {field: 'Sort', title: '排序', type: 'number', span: 12, min: 0, defaultValue: 0},
    {field: 'Status', title: '启用', type: 'switch', span: 12, defaultValue: true},
    {field: 'Remark', title: '备注', type: 'textarea', rows: 2, placeholder: '可选说明'},
    {field: 'Ext', title: '扩展(JSON)', type: 'json', rows: 3, placeholder: '可选，如 {"icon":"home"}'},
]

// 当前类型下的全部数据项（用于父级下拉与父级名称解析）。
const allData = ref<DictData[]>([])
const parentOptions = computed(() => {
    const opts = allData.value.map(d => ({label: d.Label, value: d.ID}))
    return [{label: '（顶级）', value: 0}, ...opts]
})
const parentMap = computed<Record<number, string>>(() => {
    const m: Record<number, string> = {}
    for (const d of allData.value) m[d.ID] = d.Label
    return m
})

const dataFields = computed<FormField[]>(() => [
    ...dataFieldsBase,
    {
        field: 'ParentID',
        title: '父级(0=顶级)',
        type: 'select',
        span: 12,
        options: parentOptions.value,
        defaultValue: 0,
    },
])

const dataApi = computed(() => createDictDataApi(selectedCode.value))

async function reloadAllData() {
    const code = selectedCode.value
    const res = code ? await listDictDataAll(code) : []
    if (code === selectedCode.value) allData.value = res
}

function parentLabel(parentId: number): string {
    return parentMap.value[parentId] ?? `#${parentId}`
}

function onDataStatusChange(row: DictData, next: boolean) {
    return createDictDataApi(selectedCode.value).setStatus(row.ID, next)
}

function onDataStatusSwitch(row: DictData, next: boolean) {
    return dataListRef.value?.onSwitchChange(row, 'Status', next)
}
</script>

<template>
    <div class="dict-page">
        <div class="page-head">
            <div>
                <h1 class="page-title">数据字典</h1>
                <p class="page-subtitle">左侧维护字典类型，右侧维护当前类型下的数据项（支持父子级）；业务模块通过类型编码 + 值引用</p>
            </div>
        </div>

        <div class="dict-layout">
            <!-- 左：字典类型 -->
            <section class="dict-pane dict-types">
                <DataList
                    ref="typeListRef"
                    :api="dictTypeApi"
                    :columns="typeColumns"
                    :fields="typeFields"
                    title="字典类型"
                    row-key="ID"
                    persist-page-size="dict-types"
                    :enabled-actions="typeEnabledActions"
                    :default-filters-open="false"
                    :switch-handler="onTypeStatusChange"
                    clickable
                    :active-key="selectedTypeId"
                    @row-click="onTypeRowClick"
                    @loaded="onTypesLoaded"
                >
                    <template #row="{ row }">
                        <div class="gh-item-title-line">
                            <span class="status-dot" :class="row.Status ? 'is-success' : 'is-muted'"></span>
                            <span class="gh-item-name">{{ row.Name }}</span>
                        </div>
                        <div class="gh-item-meta">
                            <span class="gh-item-code font-mono">{{ row.Code }}</span>
                            <span v-if="row.Remark" class="gh-item-desc">{{ row.Remark }}</span>
                        </div>
                    </template>

                    <template #actions="{ row }">
                        <el-switch
                            :model-value="row.Status"
                            size="small"
                            @update:model-value="(v: boolean) => onTypeStatusSwitch(row, v)"
                        />
                    </template>
                </DataList>
            </section>

            <!-- 右：当前类型下的字典数据项 -->
            <section class="dict-pane dict-items">
                <DataList
                    v-if="selectedCode"
                    :key="selectedCode"
                    ref="dataListRef"
                    :api="dataApi"
                    :columns="dataColumns"
                    :fields="dataFields"
                    title="字典数据项"
                    row-key="ID"
                    persist-page-size="dict-data"
                    :switch-handler="onDataStatusChange"
                    @loaded="reloadAllData"
                >
                    <template #toolbar>
                        <span class="dict-type-caption">当前类型</span>
                        <span class="dict-type-name">{{ selectedTypeName || selectedCode }}</span>
                        <span class="gh-item-code font-mono">{{ selectedCode }}</span>
                    </template>

                    <template #row="{ row }">
                        <div class="gh-item-title-line">
                            <span class="status-dot" :class="row.Status ? 'is-success' : 'is-muted'"></span>
                            <span class="gh-item-name">{{ row.Label }}</span>
                            <span class="gh-item-code font-mono">{{ row.Value }}</span>
                            <el-tag v-if="row.ParentID" size="small" effect="plain" type="info">
                                父级：{{ parentLabel(row.ParentID) }}
                            </el-tag>
                        </div>
                        <div v-if="row.Remark" class="gh-item-meta">
                            <span class="gh-item-desc">{{ row.Remark }}</span>
                        </div>
                    </template>

                    <template #actions="{ row }">
                        <el-switch
                            :model-value="row.Status"
                            size="small"
                            @update:model-value="(v: boolean) => onDataStatusSwitch(row, v)"
                        />
                    </template>
                </DataList>

                <div v-else class="dict-empty">
                    <CompactEmpty description="请先在左侧创建字典类型，再在其中维护数据项"/>
                </div>
            </section>
        </div>
    </div>
</template>

<style scoped>
.dict-layout {
    display: grid;
    grid-template-columns: minmax(300px, 360px) minmax(0, 1fr);
    gap: var(--space-lg);
    align-items: start;
}

.dict-pane {
    min-width: 0;
}

.dict-type-caption {
    font-size: var(--font-sm);
    color: var(--fgColor-muted);
}

.dict-type-name {
    font-size: var(--font-md);
    font-weight: 600;
    color: var(--fgColor-default);
}

.dict-empty {
    border: 1px dashed var(--borderColor-default);
    border-radius: var(--radius-md);
    background: var(--bgColor-default);
}

.dict-empty :deep(.compact-empty) {
    min-height: 160px;
}

@media (max-width: 960px) {
    .dict-layout {
        grid-template-columns: minmax(0, 1fr);
    }
}
</style>