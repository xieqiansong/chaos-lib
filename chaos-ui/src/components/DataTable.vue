<script setup lang="ts">
// 配置驱动的通用表格 + 增删改查组件。
// 由 columns 派生表格列；searchable 列自动生成搜索栏；支持服务端(api)/本地(data)两种分页模式。
// 自定义单元格优先用具名插槽 #field，其次 formatter，否则纯文本。
// 操作列：传入完整 RestApi（含 create/update/remove）+ fields 时，自动渲染「查看/编辑/删除」并内置弹窗；
//         业务扩展动作经 #actions 插槽追加在同格（如定时任务的「运行 / 历史」），
//         非 CRUD 场景可仅用 { type: 'actions' } + #actions 插槽自行定义全部按钮。
import {computed, onMounted, ref, useSlots} from 'vue'
import {useRoute} from 'vue-router'
import {useDataTableCrud, type CrudApiAdapter} from '@/composables/useDataTableCrud'

// 选择变化事件：透传 el-table 的 selection-change，便于业务层做批量操作。
// 回调参数中的 never 是占位（DataTable 内部始终传入实际行对象），用于在消除宽泛类型的同时保持回调双变兼容。
const emit = defineEmits<{
  (e: 'selection-change', rows: unknown[]): void
  (e: 'reset'): void
  (e: 'row-click', row: never, column: unknown, event: Event): void
  (e: 'loaded', rows: unknown[]): void
}>()
import {useDataTable} from '@/composables/useDataTable'
import type {DataTableApiParams, DataTableApiResult, DataTableColumn, CrudAction, FormField} from '@/components/dataTable/types'
import {CRUD_ACTION} from '@/components/dataTable/types'
import DataFormDialog from '@/components/DataFormDialog.vue'
import ErrorState from '@/components/ErrorState.vue'
import CompactEmpty from '@/components/CompactEmpty.vue'
import {resolveErrorMessage} from '@/api/error'

const props = withDefaults(
    defineProps<{
      columns: DataTableColumn[]
      /** 本地模式：直接传入数组 */
      data?: unknown[]
      /** 服务端模式：传入取数函数，或完整的 RestApi 对象（同时启用内置增删改查） */
      api?: {
        fetch: (params: DataTableApiParams) => Promise<DataTableApiResult>
        create?: (...args: never[]) => unknown
        update?: (...args: never[]) => unknown
        remove?: (...args: never[]) => unknown
      } | ((params: DataTableApiParams) => Promise<DataTableApiResult>)
      rowKey?: string
      pageSize?: number
      pageSizeOptions?: number[]
      selection?: boolean
      treeProps?: { children: string; hasChildren?: string }
      /** 资源名，用于内置弹窗/按钮文案，如「标准数据」 */
      title?: string
      /** 表单字段配置；与 api 为 RestApi 时启用内置增删改查弹窗 */
      fields?: FormField[]
      /** 删除确认时用于展示的记录名称字段，默认 Name */
      nameField?: string
      /**
       * 启用（显示）的内置 CRUD 动作，默认全开：[CREATE, VIEW, EDIT, DELETE]。
       * 业务只需子集时传入，如 [VIEW, EDIT, DELETE]（平铺表单隐藏「新建」）。
       * 取值见 dataTable/types 的 CRUD_ACTION。
       */
      enabledActions?: CrudAction[]
      stripe?: boolean
      border?: boolean
      /**
       * 表格样式：'list'（GitHub 列表式：外框 + 横线 + hover 浅灰，适合信息少的列表）
       * 或 'boxed'（带外框/表头底色/斑马纹的密集表格，适合信息量大、含长文本/多列的表）。
       * 默认 list。
       */
      tableVariant?: 'list' | 'boxed'
      /**
       * type=switch 列切换回调：返回 Promise，成功后自动刷新并提示。
       * 未提供且 api 为完整 RestApi 时，开关默认直接调 api.update(row.ID, {[field]: next})（无副作用布尔字段零样板）；
       * 二者皆无则开关禁用。
       */
      switchHandler?: (row: never, next: boolean) => unknown
      /** 初始排序：首次取数即带 sort 参数（后端默认按 id 排，需要按业务字段排时由此指定） */
      defaultSort?: { field: string; order: 'ascending' | 'descending' }
      /** 行 class 回调（透传 el-table 的 row-class-name），用于按行状态高亮，如逾期/已到点 */
      rowClassName?: (row: never, index: number) => string
      /** 勾选列可勾选判定（透传 el-table-column selection 的 :selectable） */
      selectable?: (row: never, index: number) => boolean
      /** 勾选列是否跨分页保留选中（透传 :reserve-selection） */
      reserveSelection?: boolean
      /** 是否启用自动取数：默认 true。为 false 时跳过挂载时的初始请求，
       *  适用于「依赖外部条件（如先选中左侧项目组）才取数」的场景，避免无意义的初始空请求。 */
      enabled?: boolean
      /**
       * 每页条数持久化：默认 true，按当前路由路径记住用户选择（各页面各自独立）。
       * - false：不持久化（保持原每次进入默认 10）；
       * - string：以该字符串为 key（如共享同组件多入口、动态路由忽略参数、同页多表格区分）。
       */
      persistPageSize?: boolean | string,
      /** 空态文案（默认「暂无数据」），也可用 #empty 插槽自定义 */
      emptyText?: string,
    }>(),
    {
      data: undefined,
      api: undefined,
      rowKey: 'ID',
      pageSize: 10,
      pageSizeOptions: () => [10, 15, 20, 100, 1000],
      selection: false,
      stripe: false,
      border: false,
      tableVariant: 'list',
      title: '',
      fields: undefined,
      nameField: 'Name',
      enabledActions: () => [CRUD_ACTION.CREATE, CRUD_ACTION.VIEW, CRUD_ACTION.EDIT, CRUD_ACTION.DELETE],
      enabled: true,
      emptyText: '暂无数据',
    },
)

// api 为完整 RestApi 对象时启用内置 CRUD；仅传取数函数则仅做表格。
const isCrud = computed(() => !!props.api && typeof props.api !== 'function')
const crudApi = computed<CrudApiAdapter | undefined>(() =>
    isCrud.value ? (props.api as unknown as CrudApiAdapter) : undefined,
)
const fetchFn = computed(() =>
    typeof props.api === 'function' ? props.api : props.api ? props.api.fetch : undefined,
)
const crudMode = computed(() => isCrud.value && !!props.fields)
const errorMessage = computed(() => (error.value ? resolveErrorMessage(error.value, '加载失败') : ''))

// 每页条数持久化 key：默认按路由路径（各页面独立），可显式覆盖或关闭
const route = useRoute()
const pageSizeKey = computed<string | undefined>(() => {
  if (props.persistPageSize === false) return undefined
  if (typeof props.persistPageSize === 'string') return props.persistPageSize
  return route.path
})

// 内置 CRUD 动作是否启用（被 template 逐项显隐使用），取值见 CRUD_ACTION 枚举
function hasAction(action: CrudAction): boolean {
  return props.enabledActions.includes(action)
}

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
  onLoaded: (rows) => emit('loaded', rows),
})

onMounted(async () => {
  if (!props.enabled) return
  await getData()
})

const slots = useSlots()
const filtersOpen = ref(true)
const hasSearch = computed(() => searchableColumns.value.length > 0 || !!slots['search-extra'])
const showFilterToggle = computed(() => searchableColumns.value.length > 2 || !!slots['search-extra'])
const activeFilterCount = computed(() =>
    Object.values(searchState as Record<string, unknown>)
        .filter((v) => v !== '' && v !== null && v !== undefined).length
)
const showToolbar = computed(() =>
    !!slots.toolbar || (crudMode.value && hasAction(CRUD_ACTION.CREATE)) || hasSearch.value
)

// 重置：先通知父级清空自定义筛选（如提前查询/计划树），再清空搜索栏内置项并刷新
function onReset() {
  emit('reset')
  handleReset()
}

// 内置 CRUD 模式且未显式声明 actions 列时，自动追加操作列
const finalColumns = computed<DataTableColumn[]>(() => {
  if (!crudMode.value) return props.columns
  if (props.columns.some((c) => c.type === 'actions')) return props.columns
  return [
    ...props.columns,
    {field: '__actions', title: '操作', width: 140, type: 'actions', fixed: 'right'} as DataTableColumn,
  ]
})

// 内置 CRUD 弹窗与行内动作（抽到 useDataTableCrud，减少组件体积）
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
  rowKey: () => props.rowKey,
  nameField: () => props.nameField,
  switchHandler: () => props.switchHandler,
  crudApi: () => crudApi.value,
  refresh,
})

defineExpose({refresh, getData, handleSearch})
</script>

<template>
  <section v-if="showToolbar" class="datatable-toolbar">
    <div class="toolbar-head">
      <div class="toolbar-left">
        <slot name="toolbar"/>
      </div>
      <div class="toolbar-actions">
        <el-button
            v-if="hasSearch && showFilterToggle"
            size="small"
            text
            :aria-expanded="filtersOpen"
            @click="filtersOpen = !filtersOpen"
        >
          {{ filtersOpen ? '收起筛选' : (activeFilterCount ? `筛选 (${activeFilterCount})` : '筛选') }}
        </el-button>
        <el-button v-if="crudMode && hasAction(CRUD_ACTION.CREATE)" size="small" type="primary" @click="openCreate">+ 新建{{ title }}</el-button>
      </div>
    </div>
    <div v-if="hasSearch && filtersOpen" class="toolbar-search">
      <el-form :inline="true" @submit.prevent>
        <slot name="search-extra" />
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

  <!-- 三态约定：错误态（ErrorState + 重试）/ 加载态（v-loading）/ 空态（#empty 插槽） -->
  <ErrorState
    v-if="error"
    title="数据加载失败"
    :message="errorMessage"
    @retry="getData"
  />
  <el-table
    v-else
    v-loading="loading"
    :data="tableData"
    :row-key="rowKey"
    :tree-props="treeProps"
    :stripe="stripe"
    :border="border"
    :class="['datatable', `datatable--${tableVariant}`]"
    :default-sort="defaultSort ? {prop: defaultSort.field, order: defaultSort.order} : undefined"
    :row-class-name="rowClassName"
    @sort-change="handleSortChange"
    @selection-change="(rows: unknown[]) => emit('selection-change', rows)"
    @row-click="(row: unknown, column: unknown, event: Event) => emit('row-click', row as never, column, event)"
  >
    <template #empty>
      <slot name="empty">
        <div v-if="loading" class="datatable-loading-placeholder" aria-hidden="true"></div>
        <CompactEmpty v-else :description="emptyText"/>
      </slot>
    </template>

    <el-table-column
      v-if="selection"
      type="selection"
      width="48"
      :selectable="selectable"
      :reserve-selection="reserveSelection"
    />

    <el-table-column
      v-for="col in finalColumns"
      :key="col.field"
      :prop="col.field"
      :label="col.title"
      :width="col.width"
      :min-width="col.minWidth"
      :align="col.align"
      :fixed="col.fixed === true ? 'left' : col.fixed"
      :sortable="col.sortable ? (api ? 'custom' : true) : false"
    >
      <template #default="scope">
        <slot v-if="$slots[col.field]" :name="col.field" :row="scope.row" :value="scope.row[col.field]"/>
        <template v-else-if="col.type === 'actions'">
          <!-- 内置增删改按钮 + 业务自定义按钮（#actions 插槽）共存：
               插槽只负责「扩展动作」，标准动作仍由组件统一提供，避免业务页重复实现。 -->
          <div class="op-actions">
            <template v-if="crudMode">
              <el-button v-if="hasAction(CRUD_ACTION.EDIT)" type="primary" size="small" text @click="openEdit(scope.row)">编辑</el-button>
              <el-button v-else-if="hasAction(CRUD_ACTION.VIEW)" type="primary" size="small" text @click="openView(scope.row)">查看</el-button>
              <el-dropdown
                  v-if="(hasAction(CRUD_ACTION.EDIT) && hasAction(CRUD_ACTION.VIEW)) || hasAction(CRUD_ACTION.DELETE)"
                  trigger="click"
              >
                <el-button size="small" text>更多</el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item
                        v-if="hasAction(CRUD_ACTION.EDIT) && hasAction(CRUD_ACTION.VIEW)"
                        @click="openView(scope.row)"
                    >
                      查看
                    </el-dropdown-item>
                    <el-dropdown-item
                        v-if="hasAction(CRUD_ACTION.DELETE)"
                        type="danger"
                        :divided="hasAction(CRUD_ACTION.EDIT) && hasAction(CRUD_ACTION.VIEW)"
                        @click="remove(scope.row)"
                    >
                      删除
                    </el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </template>
            <slot name="actions" :row="scope.row"/>
          </div>
        </template>
        <el-switch
            v-else-if="col.type === 'switch'"
            :model-value="scope.row[col.field]"
            :disabled="!props.switchHandler && !crudApi"
            size="small"
            @update:model-value="(val: boolean) => onSwitchChange(scope.row, col.field, val)"
        />
        <span v-else-if="col.formatter">{{ col.formatter(scope.row, scope.row[col.field]) }}</span>
        <span v-else-if="col.type === 'datetime'">{{ formatDateTime(scope.row[col.field], col.datetimeFormat) }}</span>
        <span v-else>{{ scope.row[col.field] }}</span>
      </template>
    </el-table-column>
  </el-table>

  <div v-if="!error && total > 0" class="pager">
    <el-pagination
      :current-page="page"
      :page-size="pageSize"
      :total="total"
      :page-sizes="pageSizeOptions"
      size="small"
      layout="total, sizes, prev, pager, next"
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
/* 工具栏：首行「左侧工具栏/标题 + 右侧筛选开关/新建(primary)」，次行搜索表单（可折叠）；
   表格默认去全边框，只保留横向分隔线 + 表头背景 + 悬停高亮。 */
.datatable-toolbar {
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

.toolbar-search {
  width: 100%;
  padding: var(--space-md);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--radius-md);
  background: var(--canvas-subtle);
}

.toolbar-search :deep(.el-form-item__label) {
  color: var(--el-text-color-secondary);
  font-size: var(--font-sm);
}

/* 搜索项自带 18px 下边距，会与工具栏 row-gap 叠加成过宽的间隙；
   改为 flex 布局 + row-gap，行间距统一由 row-gap 控制。 */
.toolbar-search :deep(.el-form) {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  row-gap: var(--space-sm);
}

.toolbar-search :deep(.el-form-item) {
  margin-bottom: 0;
}

/* GitHub 列表式表格：无外框、无竖线、无斑马纹；仅用 1px 横向分隔线分row，
   表头为 muted 小字，行 hover 浅灰（仓库文件列表 / Issues 列表风格） */
.datatable {
  width: 100%;
  border: none;
  border-radius: 0;
  background: transparent;
  overflow: visible;
}

.datatable :deep(.el-table__header th.el-table__cell) {
  padding: 8px 0;
  font-size: var(--font-sm);
  font-weight: 600;
  color: var(--fgColor-muted);
  background: transparent;
  border-bottom: 1px solid var(--borderColor-default);
}

.datatable :deep(.el-table__body td.el-table__cell) {
  padding: 10px 0;
  border-bottom: 1px solid var(--borderColor-muted);
}

.datatable :deep(.el-table__body tr:hover > td.el-table__cell) {
  background: var(--bgColor-neutral-muted);
}

.datatable :deep(.el-table__body tr:last-child td.el-table__cell) {
  border-bottom: none;
}

/* 密集表格（boxed）：恢复外框、表头底色与斑马纹，适合信息量大 / 含长文本的表 */
.datatable--boxed {
  border: 1px solid var(--el-border-color);
  border-radius: var(--radius-md);
  overflow: hidden;
}

.datatable--boxed :deep(.el-table__header th.el-table__cell) {
  padding: 10px 0;
  color: var(--el-table-header-text-color);
  background: var(--el-table-header-bg-color);
  border-bottom: 1px solid var(--el-border-color);
}

.datatable--boxed :deep(.el-table__body td.el-table__cell) {
  padding: 8px 0;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.datatable--boxed :deep(.el-table__body tr:hover > td.el-table__cell) {
  background: var(--el-table-row-hover-bg-color);
}

.datatable--boxed.stripe :deep(.el-table__body tr.el-table__row--striped td.el-table__cell) {
  background: var(--el-fill-color-light);
}

/* 加载中占位与空态保持同一高度，避免表格高度跳动 */
.datatable-loading-placeholder {
  height: 140px;
}

.datatable :deep(.compact-empty) {
  min-height: 140px;
  box-sizing: border-box;
}

.datatable :deep(.op-actions .el-dropdown) {
  display: inline-flex;
  align-items: center;
}

.pager {
  margin-top: var(--space-md);
  display: flex;
  justify-content: flex-end;
}
</style>
