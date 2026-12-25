<script setup lang="ts" generic="T extends { ID: number }">
// GitHub 风格条目列表（DataList）：面向数据量不大、字段适合「两行展示」的模块。
// 与 DataTable 共享同一套取数/分页/搜索/CRUD 逻辑（useDataTable + useDataTableCrud + DataFormDialog），
// 差异只在展示层：边框 Box + 横线分隔 + hover 浅灰的条目行，而不是带表头/列对齐的表格。
// 行内容由 #row 插槽自定义（主标题行 + 次要信息行，样式可用全局 .gh-item-* 类）；
// 内置 CRUD 动作（编辑/查看/删除）由组件统一渲染在行尾，业务扩展动作（测试/运行/历史等）放 #actions 插槽。
import {computed, onMounted, reactive, ref, useSlots} from 'vue'
import {useRoute} from 'vue-router'
import {useDataTable} from '@/composables/useDataTable'
import {useDataTableCrud, type CrudApiAdapter} from '@/composables/useDataTableCrud'
import type {CrudAction, DataTableApiParams, DataTableApiResult, DataTableColumn, FormField} from '@/components/dataTable/types'
import {CRUD_ACTION} from '@/components/dataTable/types'
import DataFormDialog from '@/components/DataFormDialog.vue'
import ErrorState from '@/components/ErrorState.vue'
import CompactEmpty from '@/components/CompactEmpty.vue'
import {resolveErrorMessage} from '@/api/error'

const props = withDefaults(
    defineProps<{
      /** 列配置：DataList 仅使用 searchable / sortable / formatter 字段（不渲染表头与列） */
      columns: DataTableColumn[]
      /** 本地模式：直接传入数组 */
      data?: T[]
      /** 服务端模式：取数函数，或完整 RestApi 对象（同时启用内置增删改查）；从中推断行类型 T */
      api?: {
        fetch: (params: DataTableApiParams) => Promise<DataTableApiResult<T>>
        create?: (...args: never[]) => unknown
        update?: (...args: never[]) => unknown
        remove?: (...args: never[]) => unknown
      } | ((params: DataTableApiParams) => Promise<DataTableApiResult<T>>)
      rowKey?: string | ((row: T) => string | number)
      pageSize?: number
      pageSizeOptions?: number[]
      /** 行首勾选框（跨分页保留由 reserveSelection 控制） */
      selection?: boolean
      title?: string
      /** 表单字段配置；与 api 为 RestApi 时启用内置增删改查弹窗 */
      fields?: FormField[]
      nameField?: string
      /** 启用（显示）的内置 CRUD 动作，默认全开 */
      enabledActions?: CrudAction[]
      switchHandler?: (row: never, next: boolean) => unknown
      defaultSort?: { field: string; order: 'ascending' | 'descending' }
      rowClassName?: (row: never, index: number) => string
      selectable?: (row: never, index: number) => boolean
      reserveSelection?: boolean
      enabled?: boolean
      persistPageSize?: boolean | string
      emptyText?: string
      /** 高亮行（master-detail 选中态，与 rowKey 对应） */
      activeKey?: string | number | null
      /** 行可点击（点击非交互区域触发 row-click） */
      clickable?: boolean
      /** 筛选条默认是否展开 */
      defaultFiltersOpen?: boolean
    }>(),
    {
      data: undefined,
      api: undefined,
      rowKey: 'ID',
      pageSize: 10,
      pageSizeOptions: () => [10, 15, 20, 100, 1000],
      selection: false,
      title: '',
      fields: undefined,
      nameField: 'Name',
      enabledActions: () => [CRUD_ACTION.CREATE, CRUD_ACTION.VIEW, CRUD_ACTION.EDIT, CRUD_ACTION.DELETE],
      enabled: true,
      reserveSelection: false,
      emptyText: '暂无数据',
      activeKey: undefined,
      clickable: false,
      defaultFiltersOpen: true,
    },
)

const emit = defineEmits<{
  (e: 'selection-change', rows: unknown[]): void
  (e: 'row-click', row: T): void
  (e: 'reset'): void
  (e: 'loaded', rows: unknown[]): void
}>()

const slots = useSlots()
const route = useRoute()

const isCrud = computed(() => !!props.api && typeof props.api !== 'function')
const crudApi = computed<CrudApiAdapter | undefined>(() =>
    isCrud.value ? (props.api as unknown as CrudApiAdapter) : undefined,
)
const fetchFn = computed<((params: DataTableApiParams) => Promise<DataTableApiResult<T>>) | undefined>(() =>
    typeof props.api === 'function' ? props.api : props.api ? props.api.fetch : undefined,
)
const crudMode = computed(() => isCrud.value && !!props.fields)

const pageSizeKey = computed<string | undefined>(() => {
  if (props.persistPageSize === false) return undefined
  if (typeof props.persistPageSize === 'string') return props.persistPageSize
  return route.path
})

function hasAction(action: CrudAction): boolean {
  return props.enabledActions.includes(action)
}

// ── 取数（与 DataTable 完全一致） ─────────────────────────────────────────
// 勾选状态：独立于分页缓存，reserveSelection=true 时跨页保留（onLoaded 需引用，故先声明）
const selected = reactive(new Map<unknown, unknown>())

const {
  page,
  pageSize,
  total,
  loading,
  error,
  searchState,
  searchableColumns,
  tableData,
  getData,
  handleSearch,
  handleReset,
  handlePageChange,
  handleSizeChange,
  handleSortChange,
  refresh,
} = useDataTable({
  columns: props.columns,
  data: props.data,
  api: props.api
    ? (p: DataTableApiParams) =>
        fetchFn.value ? fetchFn.value(p) : Promise.resolve({rows: [], total: 0})
    : undefined,
  pageSize: props.pageSize,
  pageSizeOptions: props.pageSizeOptions,
  pageSizeStorageKey: pageSizeKey.value,
  defaultSort: props.defaultSort,
  onLoaded: (rows) => {
    // 非跨页保留模式：每次重新取数清空勾选（与表格组件行为一致）
    if (props.selection && !props.reserveSelection && selected.size > 0) {
      selected.clear()
      emitSelection()
    }
    emit('loaded', rows)
  },
})

function fieldValue(row: unknown, field: string): unknown {
  if (row && typeof row === 'object') return (row as Record<string, unknown>)[field]
  return undefined
}

// ── 勾选状态辅助 ──────────────────────────────────────────────────────────
function rowId(row: unknown): unknown {
  if (typeof props.rowKey === 'function') return props.rowKey(row as T)
  return fieldValue(row, props.rowKey)
}

function isSelected(row: unknown): boolean {
  return selected.has(rowId(row))
}

function isRowSelectable(row: unknown, index: number): boolean {
  if (!props.selectable) return true
  return (props.selectable as (r: unknown, i: number) => boolean)(row, index)
}

function emitSelection() {
  emit('selection-change', [...selected.values()])
}

function toggleRow(row: unknown, checked: boolean) {
  const id = rowId(row)
  if (checked) selected.set(id, row)
  else selected.delete(id)
  emitSelection()
}

const selectableRows = computed<T[]>(() =>
    (tableData.value as T[]).filter((row, index) => isRowSelectable(row, index)),
)
const allSelected = computed(() =>
    selectableRows.value.length > 0 && selectableRows.value.every((row) => selected.has(rowId(row))),
)
const someSelected = computed(() =>
    selectableRows.value.some((row) => selected.has(rowId(row))) && !allSelected.value,
)

function toggleAll(checked: boolean) {
  if (checked) {
    selectableRows.value.forEach((row) => selected.set(rowId(row), row))
  } else {
    selectableRows.value.forEach((row) => selected.delete(rowId(row)))
  }
  emitSelection()
}

// ── 排序下拉（列表没有表头，可排序列以工具栏下拉承载） ─────────────────────
interface SortState {
  field: string
  order: 'ascending' | 'descending'
}

const sortableColumns = computed(() =>
    props.columns.filter((c) => c.sortable && c.type !== 'actions' && c.type !== 'switch'),
)
const sortState = ref<SortState | null>(
    props.defaultSort ? {field: props.defaultSort.field, order: props.defaultSort.order} : null,
)
const sortKey = ref(sortState.value ? `${sortState.value.field}|${sortState.value.order}` : '')
const sortOptions = computed(() => {
  const opts: { label: string; value: string }[] = []
  for (const col of sortableColumns.value) {
    opts.push({label: `${col.title}：升序`, value: `${col.field}|ascending`})
    opts.push({label: `${col.title}：降序`, value: `${col.field}|descending`})
  }
  return opts
})

function onSortChange(value: string) {
  if (!value) {
    sortState.value = null
    sortKey.value = ''
    handleSortChange({prop: '', order: null})
    return
  }
  const [field, order] = value.split('|')
  sortState.value = {field, order: order as 'ascending' | 'descending'}
  sortKey.value = value
  handleSortChange({prop: field, order: sortState.value.order})
}

// 展示行：API 模式直接用返回顺序；本地模式补上排序（useDataTable 本地分页后由视图排序）
const displayRows = computed<T[]>(() => {
  const list = tableData.value as T[]
  if (props.api || !sortState.value) return list
  const {field, order} = sortState.value
  const dir = order === 'ascending' ? 1 : -1
  return [...list].sort((a, b) => {
    const av = fieldValue(a, field)
    const bv = fieldValue(b, field)
    if (av === bv) return 0
    if (av === null || av === undefined) return 1
    if (bv === null || bv === undefined) return -1
    if (typeof av === 'number' && typeof bv === 'number') return (av - bv) * dir
    return String(av).localeCompare(String(bv)) * dir
  })
})

// ── 行内展示辅助 ──────────────────────────────────────────────────────────
const metaColumns = computed(() =>
    props.columns.filter((c) => c.type !== 'actions' && c.type !== 'switch'),
)
const primaryColumn = computed(() => metaColumns.value[0])

function rowClass(row: unknown, index: number): string {
  if (!props.rowClassName) return ''
  return (props.rowClassName as (r: unknown, i: number) => string)(row, index)
}

function isActiveRow(row: unknown): boolean {
  return props.activeKey !== null && props.activeKey !== undefined && rowId(row) === props.activeKey
}

// 行点击：排除勾选框、开关、按钮、下拉等交互控件，避免选中/操作时误切换选中项
function onRowClick(event: MouseEvent, row: T) {
  if (!props.clickable) return
  const target = event.target as HTMLElement | null
  if (target?.closest('button, a, input, textarea, select, .el-checkbox, .el-switch, .el-dropdown')) return
  emit('row-click', row)
}

// 工具栏与三态（同 DataTable 约定）
const filtersOpen = ref(props.defaultFiltersOpen)
const hasSearch = computed(() => searchableColumns.value.length > 0 || !!slots['search-extra'])
const showFilterToggle = computed(() => searchableColumns.value.length > 2 || !!slots['search-extra'])
const activeFilterCount = computed(() =>
    Object.values(searchState as Record<string, unknown>)
        .filter((v) => v !== '' && v !== null && v !== undefined).length,
)
const showToolbar = computed(() =>
    !!slots.toolbar || (crudMode.value && hasAction(CRUD_ACTION.CREATE)) || hasSearch.value,
)
const errorMessage = computed(() => (error.value ? resolveErrorMessage(error.value, '加载失败') : ''))

function onReset() {
  emit('reset')
  handleReset()
}

// ── 内置 CRUD（useDataTableCrud 原样复用） ────────────────────────────────
const {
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
} = useDataTableCrud({
  fields: () => props.fields,
  rowKey: () => typeof props.rowKey === 'string' ? props.rowKey : 'ID',
  nameField: () => props.nameField,
  switchHandler: () => props.switchHandler,
  crudApi: () => crudApi.value,
  refresh,
})

const hasRowActions = computed(() =>
    !!slots.actions ||
    (crudMode.value && (hasAction(CRUD_ACTION.EDIT) || hasAction(CRUD_ACTION.VIEW) || hasAction(CRUD_ACTION.DELETE))),
)

function cellText(row: T, col: DataTableColumn): string {
  const value = fieldValue(row as unknown, col.field)
  if (col.formatter) return col.formatter(row as unknown, value)
  if (col.type === 'datetime') return formatDateTime(value, col.datetimeFormat)
  if (value === null || value === undefined || value === '') return '—'
  return String(value)
}

onMounted(async () => {
  if (!props.enabled) return
  await getData()
})

defineExpose({refresh, getData, handleSearch, onSwitchChange})
</script>

<template>
  <section v-if="showToolbar" class="datalist-toolbar">
    <div class="toolbar-head">
      <div class="toolbar-left">
        <slot name="toolbar"/>
      </div>
      <div class="toolbar-actions">
        <el-select
            v-if="sortableColumns.length > 0"
            :model-value="sortKey"
            placeholder="排序"
            size="small"
            clearable
            class="sort-select"
            @change="onSortChange"
        >
          <el-option v-for="o in sortOptions" :key="o.value" :label="o.label" :value="o.value"/>
        </el-select>
        <el-button
            v-if="hasSearch && showFilterToggle"
            size="small"
            text
            :aria-expanded="filtersOpen"
            @click="filtersOpen = !filtersOpen"
        >
          {{ filtersOpen ? '收起筛选' : (activeFilterCount ? `筛选 (${activeFilterCount})` : '筛选') }}
        </el-button>
        <el-button v-if="crudMode && hasAction(CRUD_ACTION.CREATE)" size="small" type="primary" @click="openCreate">
          + 新建{{ title }}
        </el-button>
      </div>
    </div>
    <div v-if="hasSearch && filtersOpen" class="datalist-filters">
      <el-form :inline="true" @submit.prevent>
        <slot name="search-extra"/>
        <el-form-item
            v-for="col in searchableColumns"
            :key="col.field"
            :label="col.search?.label ?? col.title"
        >
          <el-select
              v-if="col.search?.type === 'select'"
              v-model="searchState[col.field]"
              :placeholder="col.search?.placeholder ?? '请选择'"
              clearable
              size="small"
              style="width: 160px"
          >
            <el-option
                v-for="o in (col.search?.options ?? [])"
                :key="o.value"
                :label="o.label"
                :value="o.value"
            />
          </el-select>
          <el-input
              v-else
              v-model="searchState[col.field]"
              :placeholder="col.search?.placeholder ?? '请输入'"
              clearable
              style="width: 200px"
              size="small"
              @keyup.enter="handleSearch"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" size="small" @click="handleSearch">查询</el-button>
          <el-button size="small" @click="onReset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>
  </section>

  <ErrorState
      v-if="error"
      title="数据加载失败"
      :message="errorMessage"
      @retry="getData"
  />

  <div v-else v-loading="loading" class="datalist-box">
    <div v-if="selection && displayRows.length > 0" class="datalist-box-head">
      <el-checkbox
          :model-value="allSelected"
          :indeterminate="someSelected"
          :disabled="selectableRows.length === 0"
          @update:model-value="(v: boolean) => toggleAll(v)"
      >
        全选本页
      </el-checkbox>
      <span v-if="selected.size > 0" class="datalist-selected-count">已选 {{ selected.size }} 项</span>
    </div>

    <ul v-if="displayRows.length > 0" class="datalist-list">
      <slot name="list-header"/>
      <li
          v-for="(row, index) in displayRows"
          :key="String(rowId(row))"
          :class="['datalist-row', rowClass(row, index), {'is-selected': selection && isSelected(row), 'is-active': isActiveRow(row), 'is-clickable': clickable}]"
          @click="onRowClick($event, row)"
      >
        <el-checkbox
            v-if="selection"
            class="datalist-row-check"
            :model-value="isSelected(row)"
            :disabled="!isRowSelectable(row, index)"
            @update:model-value="(v: boolean) => toggleRow(row, v)"
        />
        <div class="datalist-row-main">
          <slot
              name="row"
              :row="row"
              :index="index"
          >
            <div v-if="primaryColumn" class="gh-item-title-line">
              <span class="gh-item-name">{{ cellText(row, primaryColumn) }}</span>
            </div>
            <div v-if="metaColumns.length > 1" class="gh-item-meta">
              <span v-for="col in metaColumns.slice(1)" :key="col.field">
                {{ col.title }}：{{ cellText(row, col) }}
              </span>
            </div>
          </slot>
        </div>
        <div v-if="hasRowActions" class="datalist-row-actions">
          <slot
              name="actions"
              :row="row"
              :index="index"
          />
          <template v-if="crudMode">
            <el-button v-if="hasAction(CRUD_ACTION.EDIT)" size="small" text @click="openEdit(row)">编辑</el-button>
            <el-button v-if="hasAction(CRUD_ACTION.VIEW)" size="small" text @click="openView(row)">查看</el-button>
            <el-button v-if="hasAction(CRUD_ACTION.DELETE)" size="small" text type="danger" @click="remove(row)">
              删除
            </el-button>
          </template>
        </div>
      </li>
    </ul>
    <template v-else>
      <ul v-if="slots['list-header']" class="datalist-list">
        <slot name="list-header"/>
      </ul>
      <CompactEmpty :description="emptyText"/>
    </template>
  </div>

  <div v-if="!error && total > 0" class="datalist-footer">
    <span class="datalist-total">共 {{ total }} 项</span>
    <el-pagination
        v-if="total > pageSize"
        :current-page="page"
        :page-size="pageSize"
        :total="total"
        :page-sizes="pageSizeOptions"
        size="small"
        layout="sizes, prev, pager, next"
        @current-change="handlePageChange"
        @size-change="handleSizeChange"
    />
  </div>

  <DataFormDialog
      v-if="crudMode"
      v-model="showDialog"
      :title="dialogMode === 'create' ? `新建${title}` : `编辑${title}`"
      :mode="dialogMode"
      :fields="fields ?? []"
      :form="form"
      :saving="saving"
      @save="save"
  />
  <DataFormDialog
      v-if="crudMode && hasAction(CRUD_ACTION.VIEW)"
      v-model="showView"
      :title="`查看${title}`"
      mode="view"
      :fields="fields ?? []"
      :form="form"
  />
</template>

<style scoped>
.datalist-toolbar {
  display: flex;
  flex-direction: column;
  gap: var(--space-sm);
  margin-bottom: var(--space-md);
}

.toolbar-head {
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  flex-wrap: wrap;
}

.toolbar-left {
  flex: 1 1 200px;
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  flex-wrap: wrap;
  min-width: 0;
}

.toolbar-actions {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: var(--space-sm);
  flex-shrink: 0;
}

.sort-select {
  width: 150px;
}

/* 筛选条：GitHub 风格浅色描边条，而非整块灰底面板 */
.datalist-filters {
  width: 100%;
  padding: var(--space-sm) var(--space-md);
  border: 1px solid var(--borderColor-default);
  border-radius: var(--radius-md);
  background: var(--bgColor-muted);
}

.datalist-filters :deep(.el-form) {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  row-gap: var(--space-sm);
}

.datalist-filters :deep(.el-form-item) {
  margin-bottom: 0;
  margin-right: var(--space-lg);
}

.datalist-filters :deep(.el-form-item__label) {
  color: var(--fgColor-muted);
  font-size: var(--font-sm);
  font-weight: 600;
}

/* GitHub Box：1px 边框、6px 圆角、无阴影；行之间用细横线分隔 */
.datalist-box {
  border: 1px solid var(--borderColor-default);
  border-radius: var(--radius-md);
  background: var(--bgColor-default);
  overflow: hidden;
}

.datalist-box-head {
  display: flex;
  align-items: center;
  gap: var(--space-md);
  min-height: 40px;
  padding: 4px var(--space-lg);
  border-bottom: 1px solid var(--borderColor-muted);
  background: var(--bgColor-muted);
  font-size: var(--font-sm);
}

.datalist-selected-count {
  color: var(--fgColor-muted);
  font-size: var(--font-xs);
}

.datalist-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.datalist-row {
  display: flex;
  align-items: flex-start;
  gap: var(--space-md);
  padding: var(--space-md) var(--space-lg);
  border-bottom: 1px solid var(--borderColor-muted);
  transition: background var(--ease-fast);
}

.datalist-row:last-child {
  border-bottom: none;
}

.datalist-row:hover {
  background: var(--bgColor-neutral-muted);
}

.datalist-row.is-clickable {
  cursor: pointer;
}

.datalist-row.is-active {
  background: var(--bgColor-accent-muted);
  box-shadow: inset 2px 0 0 var(--fgColor-accent);
}

.datalist-row.is-active:hover {
  background: var(--bgColor-accent-muted);
}

.datalist-row.is-selected {
  background: var(--bgColor-accent-muted);
}

.datalist-row-check {
  flex-shrink: 0;
  height: 20px;
  margin-top: 1px;
}

.datalist-row-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.datalist-row-actions {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: var(--space-xs);
  max-width: 60%;
}

.datalist-row-actions :deep(.el-button) {
  margin-left: 0;
  padding: 2px 6px;
  font-size: var(--font-sm);
}

.datalist-row-actions :deep(.el-switch) {
  margin-right: var(--space-xs);
}

.datalist-box :deep(.compact-empty) {
  min-height: 120px;
  padding: var(--space-lg);
}

.datalist-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-md);
  margin-top: var(--space-md);
  flex-wrap: wrap;
}

.datalist-total {
  font-size: var(--font-sm);
  color: var(--fgColor-muted);
}

@media (max-width: 720px) {
  .datalist-row {
    flex-wrap: wrap;
    padding: var(--space-md);
  }

  .datalist-row-actions {
    max-width: none;
    width: 100%;
    justify-content: flex-start;
    padding-left: 28px;
  }

  .datalist-row-actions:first-child {
    padding-left: 0;
  }
}
</style>