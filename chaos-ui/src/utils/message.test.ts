import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({
    error: vi.fn(),
    success: vi.fn(),
    warning: vi.fn(),
    info: vi.fn(),
    confirm: vi.fn(),
    prompt: vi.fn(),
    notifyError: vi.fn(),
    notifySuccess: vi.fn(),
    notifyWarning: vi.fn(),
    notifyInfo: vi.fn(),
}))

vi.mock('element-plus', () => ({
    ElMessage: {
        error: hoisted.error,
        success: hoisted.success,
        warning: hoisted.warning,
        info: hoisted.info,
    },
    ElMessageBox: {confirm: hoisted.confirm, prompt: hoisted.prompt},
    ElNotification: {
        error: hoisted.notifyError,
        success: hoisted.notifySuccess,
        warning: hoisted.notifyWarning,
        info: hoisted.notifyInfo,
    },
}))

describe('message.showError 去重', () => {
    beforeEach(() => {
        vi.useFakeTimers()
        vi.setSystemTime(1000)
        vi.resetModules()
        hoisted.error.mockReset()
    })

    afterEach(() => {
        vi.useRealTimers()
    })

    it('800ms 内相同文案只提示一次，不同文案照常提示，超时后可再次提示', async () => {
        const {showError} = await import('./message')
        showError('登录已过期，请重新登录')
        showError('登录已过期，请重新登录')
        expect(hoisted.error).toHaveBeenCalledTimes(1)

        showError('另一条错误')
        expect(hoisted.error).toHaveBeenCalledTimes(2)

        vi.setSystemTime(1000 + 900)
        showError('登录已过期，请重新登录')
        expect(hoisted.error).toHaveBeenCalledTimes(3)
    })
})