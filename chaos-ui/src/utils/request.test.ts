import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({
    post: vi.fn(),
    responseUse: vi.fn(),
    requestUse: vi.fn(),
    showError: vi.fn(),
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
    },
}))

vi.mock('@/utils/message', () => ({showError: hoisted.showError}))
vi.mock('@/router', () => ({
    default: {
        currentRoute: {value: {path: '/'}},
        push: vi.fn(),
    },
}))

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

describe('请求层 request', () => {
    beforeEach(() => {
        vi.resetModules()
        hoisted.post.mockReset()
        hoisted.responseUse.mockReset()
        hoisted.requestUse.mockReset()
        hoisted.showError.mockReset()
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

    it('响应拦截器对业务错误提示一次并 reject', async () => {
        await import('./request')
        const onFulfilled = hoisted.responseUse.mock.calls[0][0] as (resp: unknown) => unknown
        await expect(
            onFulfilled({data: {code: 1, message: '参数错误'}}),
        ).rejects.toThrow('参数错误')
        expect(hoisted.showError).toHaveBeenCalledTimes(1)
        expect(hoisted.showError).toHaveBeenCalledWith('参数错误')
    })

    it('响应拦截器透传成功响应给调用方', async () => {
        await import('./request')
        const onFulfilled = hoisted.responseUse.mock.calls[0][0] as (resp: unknown) => unknown
        const response = {data: {code: 0, message: '', data: {ok: true}}}
        expect(onFulfilled(response)).toBe(response)
        expect(hoisted.showError).not.toHaveBeenCalled()
    })
})