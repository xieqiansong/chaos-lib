import {afterEach, describe, expect, it, vi} from 'vitest'
import {getQueryCache, invalidateQuery, useQuery} from './useQuery'

afterEach(() => {
    vi.useRealTimers()
    Object.defineProperty(document, 'hidden', {configurable: true, value: false})
    invalidateQuery()
})

describe('useQuery', () => {
    it('取数成功：写入 data、清除 loading/error，并按 key 写缓存', async () => {
        const fetcher = vi.fn(async () => 42)
        const q = useQuery<number>({key: 'k-success', fetcher, immediate: false})
        expect(q.loading.value).toBe(false)
        const p = q.refresh()
        expect(q.loading.value).toBe(true)
        await p
        expect(q.loading.value).toBe(false)
        expect(q.data.value).toBe(42)
        expect(q.error.value).toBeNull()
        expect(getQueryCache<number>('k-success')).toBe(42)
        q.stop()
    })

    it('取数失败：写入 error，不抛出异常，保留上次 data', async () => {
        const fetcher = vi.fn()
            .mockResolvedValueOnce('first')
            .mockRejectedValueOnce(new Error('网络错误，请检查连接'))
        const q = useQuery<string>({fetcher, immediate: false})
        await q.refresh()
        expect(q.data.value).toBe('first')
        await q.refresh()
        expect(q.error.value?.message).toBe('网络错误，请检查连接')
        expect(q.data.value).toBe('first')
        expect(q.loading.value).toBe(false)
        q.stop()
    })

    it('新请求会 abort 旧请求，且旧请求后到不会覆盖新结果', async () => {
        const signals: AbortSignal[] = []
        const resolvers: Array<(v: number) => void> = []
        const fetcher = (signal: AbortSignal) => {
            signals.push(signal)
            return new Promise<number>((resolve) => {
                resolvers.push(resolve)
            })
        }
        const q = useQuery<number>({fetcher, immediate: false})
        const p1 = q.refresh()
        const p2 = q.refresh()
        expect(signals[0].aborted).toBe(true)
        expect(signals[1].aborted).toBe(false)

        resolvers[1](2)
        await p2
        expect(q.data.value).toBe(2)

        resolvers[0](1)
        await p1
        expect(q.data.value).toBe(2)

        q.stop()
        expect(signals[1].aborted).toBe(true)
    })

    it('相同 key 命中缓存作为初始数据；invalidate 后缓存失效', async () => {
        const q1 = useQuery<number>({key: 'k-cache', fetcher: async () => 7, immediate: false})
        await q1.refresh()
        q1.stop()

        const fetcher2 = vi.fn(async () => 99)
        const q2 = useQuery<number>({key: 'k-cache', fetcher: fetcher2, immediate: false})
        expect(q2.data.value).toBe(7)
        expect(fetcher2).not.toHaveBeenCalled()

        invalidateQuery('k-cache')
        expect(getQueryCache('k-cache')).toBeUndefined()
        await q2.refresh()
        expect(q2.data.value).toBe(99)
        q2.stop()
    })

    it('轮询：默认在页面隐藏时暂停，恢复可见立即补一次并重新计时', async () => {
        vi.useFakeTimers()
        let hidden = false
        Object.defineProperty(document, 'hidden', {configurable: true, get: () => hidden})
        let n = 0
        const fetcher = vi.fn(async () => ++n)
        const q = useQuery<number>({fetcher, refetchInterval: 1000})
        await vi.advanceTimersByTimeAsync(0)
        expect(fetcher).toHaveBeenCalledTimes(1)

        await vi.advanceTimersByTimeAsync(1000)
        expect(fetcher).toHaveBeenCalledTimes(2)

        hidden = true
        document.dispatchEvent(new Event('visibilitychange'))
        await vi.advanceTimersByTimeAsync(3000)
        expect(fetcher).toHaveBeenCalledTimes(2)

        hidden = false
        document.dispatchEvent(new Event('visibilitychange'))
        await vi.advanceTimersByTimeAsync(0)
        expect(fetcher).toHaveBeenCalledTimes(3)

        await vi.advanceTimersByTimeAsync(1000)
        expect(fetcher).toHaveBeenCalledTimes(4)
        q.stop()
        await vi.advanceTimersByTimeAsync(5000)
        expect(fetcher).toHaveBeenCalledTimes(4)
    })
})