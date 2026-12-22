// 前后端共享的传输契约类型（单一事实源）：
// - 后端接口统一 POST /api/v1/{prefix}/{action}，响应包在 ApiResponse 中，code === 0 表示成功；
// - 分页响应统一为 { list, pagination }（字段名与 chaos-go/internal/framework/pagination 一致）；
// - 业务模型字段名以各插件 api.ts 为准：后端 snake_case，前端 camelCase，只在 api 层转换。

/** 统一响应信封（与 chaos-go/internal/framework/envelope 对齐） */
export interface ApiResponse<T = unknown> {
    code: number
    message: string
    data: T
    /** 本次请求的唯一 ID，链路追踪与幂等用（存量接口也会由后端补全） */
    requestId?: string
    /** 响应毫秒时间戳 */
    timestamp?: number
}

/** 统一请求信封（POST + Action 模式） */
export interface ActionEnvelope {
    requestId: string
    /** 动作名，形如 `user.create` */
    action: string
    /** 业务数据 */
    data: unknown
    /** 分页/排序/来源等附加信息 */
    meta?: unknown
    /** 请求毫秒时间戳 */
    timestamp: number
}

/** 后端分页信息（snake_case 与后端 JSON 字段保持一致） */
export interface Pagination {
    page: number
    page_size: number
    total: number
    total_pages: number
}

/** 后端分页数据 */
export interface PageResult<T> {
    list: T[]
    pagination: Pagination
}

/**
 * action() 的 meta 约定：分页/排序参数用 camelCase，由各插件 api.ts 翻译为后端 snake_case。
 * 其余业务筛选参数（days、device、search…）经索引签名透传。
 */
export interface ActionMeta {
    page?: number
    pageSize?: number
    sort?: string
    order?: 'asc' | 'desc'
    like?: Record<string, unknown>
    [key: string]: unknown
}

/** 实体主键统一字段名（前端各 api 层把后端 ID/Id 归一为 ID） */
export type EntityID = number