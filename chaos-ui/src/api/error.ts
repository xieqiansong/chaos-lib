// 统一错误对象：请求层把所有失败（业务 code !== 0 / HTTP 非 2xx / 超时 / 网络 / 取消）
// 统一包装为 ApiError，调用方只需读取 message / code / notified，不再依赖 axios 错误结构。
//
// 提示约定（P1 起执行）：
// - 拦截器只在 401 时直接提示并标记 notified=true；
// - 其他错误一律不弹 toast，由调用方（useCrudAction / 页面 catch / 全局兜底）单点提示一次。

export type ApiErrorCode = number | 'CANCELED' | 'TIMEOUT' | 'NETWORK' | 'UNKNOWN'

export interface ApiErrorOptions {
    message: string
    code?: ApiErrorCode
    /** HTTP 状态码（业务错误为 200，不填） */
    status?: number
    requestId?: string
    /** 是否已经向用户提示过（拦截器 401 / 取消），调用方应跳过重复提示 */
    notified?: boolean
    /** 原始错误，仅用于排查 */
    cause?: unknown
}

export class ApiError extends Error {
    readonly code: ApiErrorCode
    readonly status?: number
    readonly requestId?: string
    readonly notified: boolean
    readonly cause?: unknown

    constructor(options: ApiErrorOptions) {
        super(options.message)
        this.name = 'ApiError'
        this.code = options.code ?? 'UNKNOWN'
        this.status = options.status
        this.requestId = options.requestId
        this.notified = options.notified ?? false
        this.cause = options.cause
    }
}

export function isApiError(value: unknown): value is ApiError {
    return value instanceof ApiError
}

/** 请求被主动取消（AbortController），不应作为错误提示 */
export function isCanceledError(value: unknown): boolean {
    return isApiError(value) && value.code === 'CANCELED'
}

/** 从任意错误中提取可读文案；优先级：ApiError.message → Error.message → 字符串 → 兜底 */
export function resolveErrorMessage(value: unknown, fallback = '操作失败'): string {
    if (isApiError(value)) return value.message || fallback
    if (value instanceof Error) return value.message || fallback
    if (typeof value === 'string' && value) return value
    return fallback
}