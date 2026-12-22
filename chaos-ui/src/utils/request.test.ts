import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({
    post: vi.fn(),
    responseUse: vi.fn(),
    requestUse: vi.fn(),
    showError: vi.fn(),
    push: vi.fn(),
    isCancel: vi.fn((e: unknown) => Boolean(e && (e as {__CANCEL__?: boolean}).__CANCEL__)),
    isAxiosError: vi.fn((e: unknown) => Boolean(e && (e as {isAxiosError?: boolean}).isAxiosError)),
}))

vi.mock('axios', () => ({
    default: {
        create: vi.fn(() => ({
            post: hoisted.post,
            interceptors: {
                request: {use: hoisted.requestUse},
                response: {use: hoisted.responseUse},
            },
        })),
        isCancel: hoisted.isCancel,
        isAxiosError: hoisted.isAxiosError,
    },
}))

vi.mock('@/utils/message', () => ({showError: hoisted.showError}))
vi.mock('@/router', () => ({
    default: {
        currentRoute: {value: {path: '/items'}},
        push: hoisted.push,
    },
}))

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

type Fulfilled = (response: {data: unknown; status?: number}) => unknown
type Rejected = (error: unknown) => Promise<unknown>

async function loadRequest() {
    await import('./request')
    const calls = hoisted.responseUse.mock.calls[0]
    return {
        onFulfilled: calls[0] as Fulfilled,
        onRejected: calls[1] as Rejected,
    }
}

describe('请求层 request', () => {
    beforeEach(() => {
        vi.resetModules()
        localStorage.clear()
        hoisted.post.mockReset()
        hoisted.responseUse.mockReset()
        hoisted.requestUse.mockReset()
        hoisted.showError.mockReset()
        hoisted.push.mockReset()
    })

    it('buildEnvelope 生成带 requestId / action / timestamp 的信封', async () => {
        const {buildEnvelope} = await import('./request')
        const env = buildEnvelope('user', 'create', {name: 'alice'}, {page: 1})
        expect(env.action).toBe('user.create')
        expect(env.data).toEqual({name: 'alice'})
        expect(env.meta).toEqual({page: 1})
        expect(env.requestId).toMatch(UUID_RE)
        expect(typeof env.timestamp).toBe('number')
    })

    it('buildEnvelope 未传 data 时回退为空对象', async () => {
        const {buildEnvelope} = await import('./request')
        expect(buildEnvelope('user', 'list').data).toEqual({})
    })

    it('action 向 /v1/{module}/{act} 发 POST，并只返回响应 data 业务字段', async () => {
        hoisted.post.mockResolvedValue({
            data: {code: 0, message: '', data: {list: [{ID: 1}], pagination: {total: 1}}},
        })
        const {action} = await import('./request')
        const result = await action('items', 'list', {Name: 'x'}, {page: 1, pageSize: 10})
        expect(result).toEqual({list: [{ID: 1}], pagination: {total: 1}})

        const [url, envelope, config] = hoisted.post.mock.calls[0]
        expect(url).toBe('/v1/items/list')
        expect(envelope).toMatchObject({
            action: 'items.list',
            data: {Name: 'x'},
            meta: {page: 1, pageSize: 10},
        })
        expect(envelope.requestId).toMatch(UUID_RE)
        expect(config).toBeUndefined()
    })

    it('action 透传 axios 配置（如 signal）', async () => {
        hoisted.post.mockResolvedValue({data: {code: 0, message: '', data: null}})
        const {action} = await import('./request')
        const controller = new AbortController()
        await action('items', 'list', undefined, undefined, {signal: controller.signal})
        expect(hoisted.post.mock.calls[0][2]).toEqual({signal: controller.signal})
    })

    it('业务错误（code !== 0）归一化为未提示的 ApiError，不自动弹 toast', async () => {
        const {onFulfilled} = await loadRequest()
        await expect(
            onFulfilled({data: {code: 1, message: '参数错误', requestId: 'rid-1'}, status: 200}),
        ).rejects.toMatchObject({
            name: 'ApiError',
            message: '参数错误',
            code: 1,
            requestId: 'rid-1',
            notified: false,
        })
        expect(hoisted.showError).not.toHaveBeenCalled()
    })

    it('响应拦截器原样透传成功响应给调用方', async () => {
        const {onFulfilled} = await loadRequest()
        const response = {data: {code: 0, message: '', data: {ok: true}}}
        expect(onFulfilled(response)).toBe(response)
        expect(hoisted.showError).not.toHaveBeenCalled()
    })

    it('401：清 token、跳登录、提示一次并标记 notified，调用方不重复提示', async () => {
        localStorage.setItem('token', 'secret')
        const {onRejected} = await loadRequest()
        await expect(onRejected({
            isAxiosError: true,
            response: {status: 401, data: {message: 'unauthorized'}},
        })).rejects.toMatchObject({code: 401, status: 401, notified: true})
        expect(localStorage.getItem('token')).toBeNull()
        expect(hoisted.push).toHaveBeenCalledWith('/login')
        expect(hoisted.showError).toHaveBeenCalledTimes(1)
        expect(hoisted.showError).toHaveBeenCalledWith('登录已过期，请重新登录')
    })

    it('HTTP 非 2xx：沿用响应体 message，无 message 时用状态码兜底，且不弹 toast', async () => {
        const {onRejected} = await loadRequest()
        await expect(onRejected({
            isAxiosError: true,
            response: {status: 403, data: {message: '无权限'}},
        })).rejects.toMatchObject({message: '无权限', status: 403, notified: false})
        await expect(onRejected({
            isAxiosError: true,
            response: {status: 502, data: 'bad gateway'},
        })).rejects.toMatchObject({message: '请求失败（502）', status: 502})
        expect(hoisted.showError).not.toHaveBeenCalled()
    })

    it('超时 / 网络错误 / 取消分别归一化为对应 ApiError', async () => {
        const {onRejected} = await loadRequest()
        await expect(onRejected({isAxiosError: true, code: 'ECONNABORTED'}))
            .rejects.toMatchObject({code: 'TIMEOUT', message: '请求超时，请稍后重试', notified: false})
        await expect(onRejected({isAxiosError: true, code: 'ERR_NETWORK'}))
            .rejects.toMatchObject({code: 'NETWORK', message: '网络错误，请检查连接', notified: false})
        await expect(onRejected({__CANCEL__: true}))
            .rejects.toMatchObject({code: 'CANCELED', notified: true})
        expect(hoisted.showError).not.toHaveBeenCalled()
    })
})