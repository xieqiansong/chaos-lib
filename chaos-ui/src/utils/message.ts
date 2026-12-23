import {
  ElMessage,
  ElMessageBox,
  ElNotification,
  type MessageOptions,
  type MessageBoxData,
  type NotificationOptions,
} from 'element-plus'

/**
 * 全局消息提示统一封装。
 * 避免各业务文件散落 import，统一从这里导出语义化方法。
 */

// 同一错误文案在极短时间内重复弹出视为「同一操作被多处捕获」，展示一次即可。
// 典型场景：请求层 401 已提示，页面 catch 又按同一 message 调用 showError。
const ERROR_DEDUPE_MS = 800
let lastErrorText = ''
let lastErrorAt = 0

// 顶部提示默认落在 64px 顶栏下方，避免遮挡顶栏搜索与操作区
const MESSAGE_OFFSET = 76

export function showSuccess(message: string, options?: MessageOptions) {
  return ElMessage.success({message, offset: MESSAGE_OFFSET, ...options})
}

export function showError(message: string, options?: MessageOptions) {
  const now = Date.now()
  if (message === lastErrorText && now - lastErrorAt < ERROR_DEDUPE_MS) {
    return
  }
  lastErrorText = message
  lastErrorAt = now
  return ElMessage.error({message, offset: MESSAGE_OFFSET, ...options})
}

export function showWarning(message: string, options?: MessageOptions) {
  return ElMessage.warning({message, offset: MESSAGE_OFFSET, ...options})
}

export function showInfo(message: string, options?: MessageOptions) {
  return ElMessage.info({message, offset: MESSAGE_OFFSET, ...options})
}

export interface ConfirmOptions {
  /** 弹窗标题，默认「提示」 */
  title?: string
  /** 图标类型，默认 warning */
  type?: 'success' | 'warning' | 'info' | 'error'
  confirmButtonText?: string
  cancelButtonText?: string
  /** 确认按钮追加 class，危险操作传 'el-button--danger' */
  confirmButtonClass?: string
}

/**
 * 二次确认框，返回 Promise。
 * - 点击「确定」：resolve
 * - 点击「取消」/ 关闭：reject
 *
 * 调用处统一用 `try { await confirm(...) } catch { return }` 即可。
 */
export function confirm(message: string, options?: ConfirmOptions): Promise<MessageBoxData> {
  return ElMessageBox.confirm(message, options?.title ?? '提示', {
    type: options?.type ?? 'warning',
    confirmButtonText: options?.confirmButtonText ?? '确定',
    cancelButtonText: options?.cancelButtonText ?? '取消',
    confirmButtonClass: options?.confirmButtonClass ?? '',
  })
}

/** 危险操作快捷确认（警告图标 + 红色确认按钮） */
export function confirmDanger(
    message: string,
    title = '提示',
    confirmButtonText = '确定',
): Promise<MessageBoxData> {
  return confirm(message, {title, type: 'warning', confirmButtonText, confirmButtonClass: 'el-button--danger'})
}

export interface PromptOptions extends ConfirmOptions {
  inputValue?: string
  inputPlaceholder?: string
  inputPattern?: RegExp
  inputValidator?: (value: string) => boolean | string
}

/**
 * 带输入框的弹窗，返回 Promise。
 * - 点击「确定」：resolve，其 value 为输入内容
 * - 点击「取消」/ 关闭：reject
 */
export function prompt(message: string, options?: PromptOptions): Promise<MessageBoxData> {
  return ElMessageBox.prompt(message, options?.title ?? '提示', {
    type: options?.type ?? 'info',
    confirmButtonText: options?.confirmButtonText ?? '确定',
    cancelButtonText: options?.cancelButtonText ?? '取消',
    confirmButtonClass: options?.confirmButtonClass ?? '',
    inputValue: options?.inputValue,
    inputPlaceholder: options?.inputPlaceholder,
    inputPattern: options?.inputPattern,
    inputValidator: options?.inputValidator,
  })
}

export function notifySuccess(message: string, title = '成功', options?: NotificationOptions) {
  return ElNotification.success({ title, message, ...options })
}

export function notifyError(message: string, title = '错误', options?: NotificationOptions) {
  return ElNotification.error({ title, message, ...options })
}

export function notifyWarning(message: string, title = '警告', options?: NotificationOptions) {
  return ElNotification.warning({ title, message, ...options })
}

export function notifyInfo(message: string, title = '提示', options?: NotificationOptions) {
  return ElNotification.info({ title, message, ...options })
}
