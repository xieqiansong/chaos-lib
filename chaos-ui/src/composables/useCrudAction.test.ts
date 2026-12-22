import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({
    confirm: vi.fn(),
    showSuccess: vi.fn(),
    showError: vi.fn(),
}))

vi.mock('@/utils/message', () => ({
    confirm: hoisted.confirm,
    showSuccess: hoisted.showSuccess,
    showError: hoisted.showError,
}))

import {useCrudAction} from './useCrudAction'
import {ApiError} from '@/api/error'

describe('useCrudAction', () => {
    beforeEach(() => {
        hoisted.confirm.mockReset()
        hoisted.showSuccess.mockReset()
        hoisted.showError.mockReset()
    })

    it('确认框取消时不执行任务且不提示', async () => {
        hoisted.confirm.mockRejectedValue(new Error('cancel'))
        const task = vi.fn()
        const {running, run} = useCrudAction()
        await run(task, {confirm: '确认执行？', success: '完成'})
        expect(task).not.toHaveBeenCalled()
        expect(hoisted.showSuccess).not.toHaveBeenCalled()
        expect(running.value).toBe(false)
    })

    it('确认通过后执行任务：running 覆盖执行期，成功后提示并回调 onDone', async () => {
        hoisted.confirm.mockResolvedValue('confirm')
        let runningDuringTask = false
        const onDone = vi.fn()
        const {running, run} = useCrudAction()
        const task = vi.fn(async () => {
            runningDuringTask = running.value
        })
        await run(task, {confirm: '确认执行？', success: '已保存', onDone})
        expect(runningDuringTask).toBe(true)
        expect(hoisted.confirm).toHaveBeenCalledWith('确认执行？', expect.objectContaining({
            confirmButtonText: undefined,
        }))
        expect(hoisted.showSuccess).toHaveBeenCalledWith('已保存')
        expect(onDone).toHaveBeenCalledTimes(1)
        expect(running.value).toBe(false)
    })

    it('失败时优先使用 ApiError / Error message 提示一次，并复位 running', async () => {
        const {running, run} = useCrudAction()
        const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => undefined)
        await run(() => Promise.reject(new Error('服务端拒绝')), {error: '兜底文案'})
        expect(hoisted.showError).toHaveBeenCalledTimes(1)
        expect(hoisted.showError).toHaveBeenCalledWith('服务端拒绝')
        expect(running.value).toBe(false)
        errorSpy.mockRestore()
    })

    it('ApiError 未提示时展示其 message，已提示（401/取消）时跳过不重复弹 toast', async () => {
        const {run} = useCrudAction()
        await run(
            () => Promise.reject(new ApiError({message: '字段缺失', code: 400})),
            {error: '操作失败', log: false},
        )
        expect(hoisted.showError).toHaveBeenCalledTimes(1)
        expect(hoisted.showError).toHaveBeenCalledWith('字段缺失')

        hoisted.showError.mockReset()
        await run(
            () => Promise.reject(new ApiError({message: '登录已过期，请重新登录', code: 401, notified: true})),
            {error: '操作失败', log: false},
        )
        expect(hoisted.showError).not.toHaveBeenCalled()

        await run(
            () => Promise.reject(new ApiError({message: '请求已取消', code: 'CANCELED', notified: true})),
            {error: '操作失败', log: false},
        )
        expect(hoisted.showError).not.toHaveBeenCalled()
    })

    it('error 传函数时按自定义文案提示，返回空串则不提示', async () => {
        const {run} = useCrudAction()
        await run(() => Promise.reject(new Error('x')), {error: () => '自定义失败', log: false})
        expect(hoisted.showError).toHaveBeenLastCalledWith('自定义失败')
        hoisted.showError.mockReset()
        await run(() => Promise.reject(new Error('x')), {error: () => '', log: false})
        expect(hoisted.showError).not.toHaveBeenCalled()
    })

    it('不传 error 选项时失败不弹全局错误', async () => {
        const {run} = useCrudAction()
        await run(() => Promise.reject(new Error('x')), {log: false})
        expect(hoisted.showError).not.toHaveBeenCalled()
    })
})