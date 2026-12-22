// 全局未捕获错误兜底：配合请求层「不自动弹业务错误」约定，保证漏网的异步错误仍有且只有一次提示。
// 使用方：main.ts 的 app.config.errorHandler 与 window unhandledrejection。
import {showError} from '@/utils/message'
import {isApiError, isCanceledError} from '@/api/error'

/**
 * 处理一个未捕获错误并返回 true（已消费）。
 * - 请求取消（AbortController）：静默忽略；
 * - ApiError：已提示过（401）跳过，其余按 message 提示一次；
 * - 其他异常：控制台保留原始错误，界面给出通用提示（避免白屏且不泄露堆栈给用户）。
 */
export function handleUncaughtError(error: unknown, context = '页面'): boolean {
    if (isCanceledError(error)) return true
    if (isApiError(error)) {
        if (!error.notified) {
            showError(error.message || `${context}操作失败`)
        }
        return true
    }
    console.error(`[chaos-ui] ${context}未捕获异常:`, error)
    showError(`${context}发生异常，请重试`)
    return true
}