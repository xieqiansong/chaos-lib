import {ref} from 'vue'
import {confirm as confirmBox, showError, showSuccess} from '@/utils/message'
import {isApiError, resolveErrorMessage} from '@/api/error'

export interface CrudActionOptions {
  /** 二次确认文案；不传则直接执行 */
  confirm?: string
  /** 确认框标题，默认「提示」 */
  confirmTitle?: string
  /** 确认按钮文案，默认「确定」 */
  confirmButtonText?: string
  /** 确认框图标类型，默认 warning */
  type?: 'success' | 'warning' | 'info' | 'error'
  /** 确认按钮追加 class，危险操作传 'el-button--danger' */
  confirmButtonClass?: string
  /** 成功提示文案；不传则不提示 */
  success?: string
  /**
   * 失败提示：传字符串时为「兜底文案」（服务端 / ApiError 的 message 优先）；
   * 传函数则完全自定义（返回空串表示不提示）。
   * 请求层（拦截器）不再弹业务错误 toast，因此这里是用户操作失败的主要提示入口。
   */
  error?: string | ((err: unknown) => string)
  /** 成功后回调：关弹窗 / 刷新列表，支持异步 */
  onDone?: () => void | Promise<void>
  /** 失败时是否打印到控制台，默认 true */
  log?: boolean
}

/**
 * 创建一个动作控制器。
 * - running：执行中标志，可绑到弹窗的 :loading 或按钮的 :disabled
 * - run(task, opts)：执行一个写操作；失败只提示不抛出，调用处无需 try/catch
 *
 * 错误提示语义（P1 约定）：
 * - 请求层只对 401 / 取消直接提示并标记 notified，此时这里跳过，保证一次操作只提示一次；
 * - 其他错误优先展示 ApiError / Error 的 message，其次 opts.error 兜底文案。
 */
export function useCrudAction() {
  const running = ref(false)

  async function run(task: () => Promise<unknown>, opts: CrudActionOptions = {}): Promise<void> {
    if (opts.confirm) {
      try {
        await confirmBox(opts.confirm, {
          title: opts.confirmTitle,
          type: opts.type,
          confirmButtonText: opts.confirmButtonText,
          confirmButtonClass: opts.confirmButtonClass,
        })
      } catch {
        return // 用户取消 / 关闭确认框
      }
    }

    running.value = true
    try {
      await task()
      if (opts.success) showSuccess(opts.success)
      await opts.onDone?.()
    } catch (e: unknown) {
      if (opts.log !== false) console.error(e)
      // 401 / 取消等已由请求层提示过的错误，不再重复弹 toast
      if (isApiError(e) && e.notified) return
      if (opts.error) {
        const msg = typeof opts.error === 'function'
          ? opts.error(e)
          : resolveErrorMessage(e, opts.error)
        if (msg) showError(msg)
      }
    } finally {
      running.value = false
    }
  }

  return {running, run}
}