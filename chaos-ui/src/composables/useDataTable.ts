// DataTable 的组合式逻辑：统一管理分页、搜索、排序与服务端/本地两种数据模式。
// 视图组件（DataTable.vue）只负责渲染，状态与取数逻辑全部收敛在此。
import {computed, reactive, ref} from 'vue'
import type {
  DataTableApiParams,
  DataTableApiResult,
  DataTableColumn,
} from '@/components/dataTable/types'
import {getPageSize, setPageSize} from '@/utils/pageSizeStorage'
import {isCanceledError, resolveErrorMessage} from '@/api/error'

type TableRow = unknown

interface UseDataTableProps {
  columns: DataTableColumn[]
  data?: TableRow[]
  api?: (params: DataTableApiParams) => Promise<DataTableApiResult>
  pageSize?: number
  pageSizeOptions?: number[]
  /** 初始排序：首次取数即带上 sort 参数，无需用户点表头 */
  defaultSort?: { field: string; order: 'ascending' | 'descending' }
  /** 取数完成回调（每次 getData / 翻页 / 搜索 / 排序 / 刷新后均触发），参数为当前页行 */
  onLoaded?: (rows: TableRow[]) => void
  /**
   * 每页条数持久化 key：传入后，初始 pageSize 从浏览器读取、用户改每页数量时写回。
   * 由调用方决定 key（如路由路径 = 每页各自记忆），不传则不持久化。
   */
  pageSizeStorageKey?: string
}

function fieldValue(row: TableRow, field: string): unknown {
  if (row && typeof row === 'object') {
    return (row as Record<string, unknown>)[field]
  }
  return undefined
}

export function useDataTable(props: UseDataTableProps) {
  const page = ref(1)
  const pageSize = ref(
    props.pageSizeStorageKey
      ? getPageSize(props.pageSizeStorageKey, props.pageSize ?? 10)
      : props.pageSize ?? 10,
  )
  const total = ref(0)
  const rows = ref<TableRow[]>([])
  const loading = ref(false)
  /** 服务端模式取数失败时的错误（本地模式恒为 null）；视图据此展示错误态 + 重试 */
  const error = ref<Error | null>(null)
  const searchState = reactive<Record<string, unknown>>({})
  const sortState = ref<{ field: string; order: 'ascending' | 'descending' | null } | null>(
      props.defaultSort ? {field: props.defaultSort.field, order: props.defaultSort.order} : null,
  )

  const apiMode = computed(() => !!props.api)
  const searchableColumns = computed(() => props.columns.filter((c) => c.searchable))

  // 初始化搜索字段默认值
  searchableColumns.value.forEach((c) => {
    if (!(c.field in searchState)) searchState[c.field] = ''
  })

  const tableData = computed<TableRow[]>(() => {
    if (apiMode.value) return rows.value
    // 本地模式：先按搜索过滤，再分页（排序交给 el-table 内置处理）
    let list = props.data ?? []
    const active = searchableColumns.value.filter((c) => {
      const v = searchState[c.field]
      return v !== '' && v !== null && v !== undefined
    })
    if (active.length) {
      list = list.filter((row) =>
        active.every((c) =>
          String(fieldValue(row, c.field) ?? '')
            .toLowerCase()
            .includes(String(searchState[c.field]).toLowerCase()),
        ),
      )
    }
    total.value = list.length
    const start = (page.value - 1) * pageSize.value
    return list.slice(start, start + pageSize.value)
  })

  // 请求序号：并发取数时仅采纳最新一次请求的结果（last-write-wins），
  // 防止「先发后至」的响应覆盖更新的结果（如初始空请求冲掉真实数据）。
  let reqId = 0

  async function getData() {
    if (!apiMode.value) return
    const my = ++reqId
    loading.value = true
    error.value = null
    try {
      const res = await props.api!({
        page: page.value,
        pageSize: pageSize.value,
        search: {...searchState},
        sort: sortState.value ?? undefined,
      })
      if (my !== reqId) return
      rows.value = res.rows ?? []
      total.value = res.total ?? 0
      // 当前页被取空且非首页（删除后数据变少），回退一页再拉取
      if (rows.value.length === 0 && page.value > 1) {
        page.value -= 1
        return getData()
      }
      props.onLoaded?.(rows.value)
    } catch (e: unknown) {
      if (my !== reqId) return
      // 主动取消不视为错误；其他错误转为组件内错误态（不再抛出，避免触发全局未捕获异常提示）
      if (isCanceledError(e)) return
      error.value = e instanceof Error ? e : new Error(resolveErrorMessage(e, '加载失败'))
    } finally {
      if (my === reqId) loading.value = false
    }
  }

  function handleSearch() {
    page.value = 1
    getData()
  }

  function handleReset() {
    searchableColumns.value.forEach((c) => (searchState[c.field] = ''))
    page.value = 1
    getData()
  }

  function handlePageChange(p: number) {
    page.value = p
    getData()
  }

  function handleSizeChange(s: number) {
    pageSize.value = s
    if (props.pageSizeStorageKey) setPageSize(props.pageSizeStorageKey, s)
    page.value = 1
    getData()
  }

  function handleSortChange({
    prop,
    order,
  }: {
    prop: string
    order: 'ascending' | 'descending' | null
  }) {
    sortState.value = order ? {field: prop, order} : null
    if (apiMode.value) getData()
  }

  function refresh() {
    getData()
  }

  return {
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
  }
}