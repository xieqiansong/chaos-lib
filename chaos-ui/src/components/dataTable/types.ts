// DataTable 配置驱动表格的列定义与接口约定。
// 设计思想借鉴 jezetek-common-framework 的 TablePage/SearchForm（配置驱动 + 列派生多视图），
// 但技术栈改为 Vue3 + Element Plus，并简化为「列上标 searchable 即自动出搜索框」的直觉模型。

/** 下拉选项值（搜索项 / 表单 select） */
export type OptionValue = string | number | boolean

/** 表单字段运行期值的允许类型（DataFormDialog / DataTable 内置 CRUD 共用） */
export type FormValue = string | number | boolean | null | undefined

export interface DataTableSearchConfig {
  /** 搜索控件类型，默认 input */
  type?: 'input' | 'select'
  /** 搜索框前的标签，默认用列标题 */
  label?: string
  placeholder?: string
  /** type=select 时的选项 */
  options?: { label: string; value: OptionValue }[]
}

export interface DataTableColumn {
  /** 字段名，同时作为表格 prop 与搜索 state 的 key */
  field: string
  /** 列标题 */
  title: string
  width?: number | string
  minWidth?: number | string
  align?: 'left' | 'center' | 'right'
  fixed?: 'left' | 'right' | boolean
  /** 是否可排序（服务端模式自动转为 custom 排序并向 api 透传 sort） */
  sortable?: boolean
  /** 文本格式化（优先级低于具名插槽 #field）。方法签名保持参数双变，兼容具体行类型回调 */
  formatter?(row: unknown, value: unknown): string
  /** 为 true 时自动在工具栏生成对应搜索项 */
  searchable?: boolean
  /** 搜索项细节 */
  search?: DataTableSearchConfig
  /** 标记为操作列，渲染 #actions 插槽 */
  type?: 'actions' | 'switch' | 'datetime'
  /** type=switch 时由消费方通过 switchHandler 回调处理（如调用业务自定义 setStatus 接口）；该字段应为行内的布尔状态字段 */
  /** type=datetime 时单元格按标准格式序列化（默认 yyyy-MM-dd HH:mm:ss，可用 datetimeFormat 覆盖，遵循 date-fns token） */
  datetimeFormat?: string
}

/** 服务端模式：请求参数 */
export interface DataTableApiParams {
  page: number
  pageSize: number
  /** 仅含 searchable 列中已填写的字段 */
  search: Record<string, unknown>
  sort?: { field: string; order: 'ascending' | 'descending' | null }
}

/** 服务端模式：响应约定 */
export interface DataTableApiResult<T = unknown> {
  rows: T[]
  total: number
}

/** 内置 CRUD 动作标识（英文，避免魔法字符串），用于 enabledActions 逐项显隐 */
export const CRUD_ACTION = {
  CREATE: 'create',
  VIEW: 'view',
  EDIT: 'edit',
  DELETE: 'delete',
} as const
export type CrudAction = (typeof CRUD_ACTION)[keyof typeof CRUD_ACTION]

// DataFormDialog 的字段配置，与 DataTableColumn 对齐：field（字段名）/ title（标签）。
// 由 DataTable 透传给 DataFormDialog，驱动「新建 / 编辑 / 查看」表单。
export interface FormField {
  field: string
  title: string
  type: 'text' | 'textarea' | 'json' | 'number' | 'switch' | 'datetime' | 'select' | 'password' | 'binary'
  required?: boolean
  placeholder?: string
  rows?: number
  min?: number
  max?: number
  precision?: number
  step?: number
  /** 自定义校验：返回错误文案则阻止提交，返回 null 表示通过（DataTable 内置表单提交前调用） */
  validate?: (value: unknown) => string | null
  /** type=select 时的选项 */
  options?: { label: string; value: OptionValue }[]
  /** type=select：是否可清空（默认 true） */
  clearable?: boolean
  /** type=select：是否可搜索过滤（默认跟随 allowCreate） */
  filterable?: boolean
  /** type=select：是否允许输入创建新选项 */
  allowCreate?: boolean
  /** 新建时的初始值；未指定则按类型取空值（switch→true、number→0、其余→''） */
  defaultValue?: unknown
  // 时间列默认 RFC3339 带时区（与后端 time.Time 解析约定一致），可覆盖
  valueFormat?: string
  // 布局：基于 24 栅格，默认占满整行（24），可指定如 12 实现两列并排
  span?: number
  /** 条件显隐：仅当 form[showIf.field] equals/notEquals 指定值时才渲染该字段（如按认证方式切换凭据字段） */
  showIf?: { field: string; equals?: unknown; notEquals?: unknown }
  /**
   * 仅 type='binary' 时使用。
   * 提供 MIME 的类型字段名（缺省 'DataType'）：用于图片预览判定与下载的 Content-Type。
   * 视图中该字段不应再单独渲染，否则与 binary 预览重复。
   */
  binaryDataTypeField?: string
  /** 仅 type='binary' 时使用。提供下载文件名的字段名（缺省 'Key'）；否则用 'download'。 */
  binaryFilename?: string
}
