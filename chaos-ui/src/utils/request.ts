import axios, {
    type AxiosError,
    type AxiosInstance,
    type AxiosRequestConfig,
    type AxiosResponse,
    type InternalAxiosRequestConfig,
} from 'axios'
import router from '@/router'
import {showError} from '@/utils/message'
import {ApiError, resolveErrorMessage} from '@/api/error'
import type {ActionEnvelope, ApiResponse} from '@/api/types'

export type {ActionEnvelope, ApiResponse} from '@/api/types'
export {ApiError, isApiError, isCanceledError, resolveErrorMessage} from '@/api/error'

/** 生成请求唯一 ID（用于幂等、链路追踪）：优先原生 crypto.randomUUID，降级到随机数 */
function genRequestId(): string {
    try {
        if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
            return crypto.randomUUID()
        }
    } catch {
        // 忽略，走降级
    }
    return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
        const r = (Math.random() * 16) | 0
        const v = c === 'x' ? r : (r & 0x3) | 0x8
        return v.toString(16)
    })
}

const baseURL = import.meta.env.VITE_API_BASE_URL ?? '/api'

const request: AxiosInstance = axios.create({
    baseURL,
    timeout: 15000,
    headers: {
        'Content-Type': 'application/json',
    },
})

// 请求拦截器：统一附加鉴权 token
request.interceptors.request.use(
    (config: InternalAxiosRequestConfig) => {
        const token = localStorage.getItem('token')
        if (token) {
            config.headers.Authorization = `Bearer ${token}`
        }
        return config
    },
    (error) => Promise.reject(error),
)

// 响应拦截器：只负责「解包前的契约校验」与「错误归一化」，不在这里弹业务错误提示。
// 唯一例外：401 必须立刻清 token、跳登录并提示一次（标记 notified，调用方据此跳过重复提示）。
request.interceptors.response.use(
    (response: AxiosResponse<ApiResponse>) => {
        const res = response.data
        // 约定 code === 0 为成功；业务失败统一抛 ApiError，由调用方 / useCrudAction 单点提示
        if (res && typeof res === 'object' && typeof res.code === 'number' && res.code !== 0) {
            return Promise.reject(new ApiError({
                message: res.message || '请求失败',
                code: res.code,
                requestId: res.requestId,
                status: response.status,
            }))
        }
        return response
    },
    (error: unknown) => {
        if (axios.isCancel(error)) {
            return Promise.reject(new ApiError({message: '请求已取消', code: 'CANCELED', notified: true}))
        }
        if (!axios.isAxiosError(error)) {
            return Promise.reject(new ApiError({message: resolveErrorMessage(error, '请求失败'), cause: error}))
        }
        const axiosError = error as AxiosError<{message?: unknown; requestId?: unknown}>
        const status = axiosError.response?.status
        if (status === 401) {
            localStorage.removeItem('token')
            showError('登录已过期，请重新登录')
            if (router.currentRoute.value.path !== '/login') {
                router.push('/login')
            }
            return Promise.reject(new ApiError({
                message: '登录已过期，请重新登录',
                code: 401,
                status: 401,
                notified: true,
                cause: error,
            }))
        }
        if (axiosError.response) {
            const body = axiosError.response.data
            const message = typeof body?.message === 'string' && body.message
                ? body.message
                : `请求失败（${status}）`
            return Promise.reject(new ApiError({
                message,
                code: status ?? 'UNKNOWN',
                status,
                requestId: typeof body?.requestId === 'string' ? body.requestId : undefined,
                cause: error,
            }))
        }
        if (axiosError.code === 'ECONNABORTED' || axiosError.code === 'ETIMEDOUT') {
            return Promise.reject(new ApiError({message: '请求超时，请稍后重试', code: 'TIMEOUT', cause: error}))
        }
        return Promise.reject(new ApiError({message: '网络错误，请检查连接', code: 'NETWORK', cause: error}))
    },
)

/**
 * action 调用：新接口「POST + Action」统一入口（详见《接口规范.md》）。
 * 向 POST /api/v1/{module}/{action} 发送带信封的请求体，自动注入 requestId 与 timestamp。
 * 成功时只返回 data 业务字段（信封外层、错误判定已在拦截器处理）。
 * 失败时统一 reject ApiError（见 src/api/error.ts），业务错误不会自动弹 toast。
 *
 * 取消：通过第 5 个参数传 `{ signal }`，组件卸载 / 重新查询时由调用方 abort。
 *
 * 示例：await action('user', 'create', { username: 'zhangsan' })
 * 对应后端：POST /api/v1/user/create，body 为 { requestId, action: 'user.create', data: {...}, timestamp }
 */
export function action<T = unknown>(
    module: string,
    act: string,
    data?: unknown,
    meta?: unknown,
    config?: AxiosRequestConfig,
): Promise<T> {
    const envelope: ActionEnvelope = {
        requestId: genRequestId(),
        action: `${module}.${act}`,
        data: data ?? {},
        meta,
        timestamp: Date.now(),
    }
    return request
        .post<ApiResponse<T>>(`/v1/${module}/${act}`, envelope, config)
        .then((r) => r.data.data)
}

/**
 * buildEnvelope 构造统一请求信封，供需要读取响应头 / 自定义 axios 配置的特殊场景复用，
 * 避免各处手写 requestId / timestamp / action 拼接（如 MobileBoard 的时钟校准需读 Date 头）。
 */
export function buildEnvelope(
    module: string,
    act: string,
    data?: unknown,
    meta?: unknown,
): ActionEnvelope {
    return {
        requestId: genRequestId(),
        action: `${module}.${act}`,
        data: data ?? {},
        meta,
        timestamp: Date.now(),
    }
}

export default request