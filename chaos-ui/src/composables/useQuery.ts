// 轻量查询组合式：统一「取数 / 加载态 / 错误态 / 缓存 / 取消 / 轮询」约定，不引入第三方状态库。
//
// 约定（P1 起执行）：
// - 组件卸载、重新取数时自动 abort 上一次请求（fetcher 必须把 signal 透传给 action / request）；
// - 传 key 时结果写入模块级缓存，下次同名查询直接作为初始数据（可设 immediate:false 纯读缓存）；
// - 轮询默认在 document.hidden 时暂停，恢复可见时立即补一次并重新计时；
// - 错误只写入 error，不弹 toast（调用方按需展示；避免后台轮询反复打扰）。
import {getCurrentInstance, onUnmounted, ref, type Ref} from 'vue'
import {isCanceledError, resolveErrorMessage} from '@/api/error'

const cache = new Map<string, unknown>()

/** 读取缓存（测试 / 特殊情况用；返回 undefined 表示未命中） */
export function getQueryCache<T = unknown>(key: string): T | undefined {
    return cache.get(key) as T | undefined
}

/** 手动失效：传 key 失效单个，不传清空全部 */
export function invalidateQuery(key?: string): void {
    if (key === undefined) {
        cache.clear()
        return
    }
    cache.delete(key)
}

export interface UseQueryOptions<T> {
    /** 缓存键；传入后结果写入模块级缓存并可作为后续同名查询的初始数据 */
    key?: string
    /** 取数函数：必须接收并透传 AbortSignal */
    fetcher: (signal: AbortSignal) => Promise<T>
    /** 初始数据（优先级高于缓存） */
    initialData?: T
    /** 是否在创建时立即取数，默认 true */
    immediate?: boolean
    /** 轮询间隔（ms）；设置后按间隔刷新，页面隐藏时默认暂停 */
    refetchInterval?: number
    /** 页面隐藏时是否暂停轮询，默认 true */
    pauseWhenHidden?: boolean
}

export interface UseQueryResult<T> {
    data: Ref<T | undefined>
    loading: Ref<boolean>
    /** 最近一次失败原因（取消不算失败，不写入） */
    error: Ref<Error | null>
    /** 立即重新取数（会取消上一次未完成的请求） */
    refresh: () => Promise<void>
    /** 使该 key 的缓存失效并重新取数 */
    invalidate: () => Promise<void>
    /** 停止轮询并 abort 未完成请求（通常由组件卸载自动调用） */
    stop: () => void
}

export function useQuery<T>(options: UseQueryOptions<T>): UseQueryResult<T> {
    const {key, fetcher, immediate = true, refetchInterval, pauseWhenHidden = true} = options
    const data = ref<T | undefined>(
        options.initialData !== undefined
            ? options.initialData
            : key !== undefined
                ? (cache.get(key) as T | undefined)
                : undefined,
    ) as Ref<T | undefined>
    const loading = ref(false)
    const error = ref<Error | null>(null)

    let controller: AbortController | null = null
    let timer: ReturnType<typeof setInterval> | null = null
    let stopped = false
    const hasDocument = typeof document !== 'undefined'
    let hidden = hasDocument ? document.hidden : false

    async function refresh(): Promise<void> {
        if (stopped) return
        controller?.abort()
        const ctrl = new AbortController()
        controller = ctrl
        loading.value = true
        error.value = null
        try {
            const result = await fetcher(ctrl.signal)
            if (controller !== ctrl || ctrl.signal.aborted) return
            data.value = result
            if (key !== undefined) cache.set(key, result)
        } catch (e: unknown) {
            if (controller !== ctrl || ctrl.signal.aborted || isCanceledError(e)) return
            error.value = e instanceof Error ? e : new Error(resolveErrorMessage(e, '加载失败'))
        } finally {
            if (controller === ctrl) loading.value = false
        }
    }

    function stopTimer() {
        if (timer !== null) {
            clearInterval(timer)
            timer = null
        }
    }

    function startTimer() {
        if (!refetchInterval || timer !== null || stopped) return
        if (pauseWhenHidden && hidden) return
        timer = setInterval(() => {
            void refresh()
        }, refetchInterval)
    }

    function onVisibilityChange() {
        if (!hasDocument) return
        const nextHidden = document.hidden
        if (nextHidden === hidden) return
        hidden = nextHidden
        if (!refetchInterval) return
        if (hidden) {
            if (pauseWhenHidden) stopTimer()
        } else if (pauseWhenHidden) {
            // 恢复可见立即补一次，再重新开始计时
            void refresh()
            startTimer()
        }
    }

    if (hasDocument && refetchInterval && pauseWhenHidden) {
        document.addEventListener('visibilitychange', onVisibilityChange)
    }

    async function invalidate(): Promise<void> {
        if (key !== undefined) cache.delete(key)
        await refresh()
    }

    function stop() {
        if (stopped) return
        stopped = true
        stopTimer()
        if (hasDocument && refetchInterval && pauseWhenHidden) {
            document.removeEventListener('visibilitychange', onVisibilityChange)
        }
        controller?.abort()
        controller = null
        loading.value = false
    }

    if (getCurrentInstance()) {
        onUnmounted(stop)
    }

    if (immediate) {
        void refresh()
    }
    if (refetchInterval) {
        startTimer()
    }

    return {data, loading, error, refresh, invalidate, stop}
}