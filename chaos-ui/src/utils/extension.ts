// 浏览器扩展即时命令通道：网页经 externally_connectable 直连 chaos-browser-extension。
// 扩展 ID 是本机配置，只存 localStorage，不写入仓库。
// 扩展侧监听 runtime.onMessageExternal，指令格式 {id, type, ...}，回执 {id, type, ok, echo}。

const EXTENSION_ID_KEY = 'chaos:browserExtensionId'

interface ExtensionResult<T = unknown> {
    id: string
    type: string
    ok: boolean
    echo?: T
    error?: string
}

interface ChromeRuntime {
    sendMessage?: (
        extensionId: string,
        message: unknown,
        callback: (response: ExtensionResult<unknown>) => void,
    ) => void
    lastError?: { message?: string }
}

interface ChromeGlobal {
    chrome?: { runtime?: ChromeRuntime }
}

function getChrome(): ChromeRuntime | undefined {
    if (typeof window === 'undefined') return undefined
    return (window as Window & ChromeGlobal).chrome?.runtime
}

function getExtensionId(): string {
    return (localStorage.getItem(EXTENSION_ID_KEY) || '').trim()
}

function setExtensionId(id: string): void {
    localStorage.setItem(EXTENSION_ID_KEY, id.trim())
}

function genId(): string {
    try {
        if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) return crypto.randomUUID()
    } catch {
        /* 降级到随机数 */
    }
    return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
        const r = (Math.random() * 16) | 0
        const v = c === 'x' ? r : (r & 0x3) | 0x8
        return v.toString(16)
    })
}

/** 当前浏览器是否暴露了扩展消息 API（Chrome / Edge 可用）。 */
function isExtensionApiAvailable(): boolean {
    return typeof getChrome()?.sendMessage === 'function'
}

/** 是否已配置扩展 ID。 */
function hasExtensionId(): boolean {
    return getExtensionId().length > 0
}

/**
 * 向浏览器扩展发送一条即时命令，返回扩展回执里的 echo。
 * 需先在页面上配置扩展 ID，且扩展已启用并声明 externally_connectable。
 */
function sendExtensionCommand<T = unknown>(
    cmd: Record<string, unknown> & {type: string},
    timeoutMs = 8000,
): Promise<T> {
    const extId = getExtensionId()
    if (!extId) {
        return Promise.reject(new Error('未配置扩展 ID，请先在页面顶部填写'))
    }
    if (!isExtensionApiAvailable()) {
        return Promise.reject(new Error('当前浏览器不支持扩展直连（需 Chrome / Edge）'))
    }

    const message = {id: genId(), ...cmd}
    return new Promise<T>((resolve, reject) => {
        let settled = false
        const timer = window.setTimeout(() => {
            if (settled) return
            settled = true
            reject(new Error('扩展未响应，请确认扩展已启用、ID 正确，且页面为 localhost'))
        }, timeoutMs)

        const finish = (err: Error | null, value?: T) => {
            if (settled) return
            settled = true
            window.clearTimeout(timer)
            if (err) reject(err)
            else resolve(value as T)
        }

        try {
            const runtime = getChrome()
            runtime?.sendMessage?.(
                extId,
                message,
                (resp) => {
                    const lastError = runtime.lastError
                    if (lastError) {
                        finish(new Error(lastError.message || '扩展通信失败'))
                        return
                    }
                    if (!resp) {
                        finish(new Error('扩展未返回响应'))
                        return
                    }
                    if (!resp.ok) {
                        finish(new Error(resp.error || '扩展执行失败'))
                        return
                    }
                    finish(null, resp.echo as T | undefined)
                },
            )
        } catch (err: unknown) {
            finish(new Error(err instanceof Error ? err.message : String(err)))
        }
    })
}

export {
    getExtensionId,
    setExtensionId,
    isExtensionApiAvailable,
    hasExtensionId,
    sendExtensionCommand,
}
