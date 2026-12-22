import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {getActiveStats, getContributionStats, getDailyStats, getDeepSeekBalance} from './api'

describe('dashboard api 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('getDeepSeekBalance 走 proxy/balance/deepseek', async () => {
        hoisted.action.mockResolvedValue({balance_infos: [{total_balance: '12.34'}]})
        const res = await getDeepSeekBalance()
        expect(hoisted.action).toHaveBeenCalledWith('proxy', 'balance/deepseek')
        expect(res.balance_infos?.[0]?.total_balance).toBe('12.34')
    })

    it('getContributionStats 走 task-plans/tasks/contributionStats', async () => {
        hoisted.action.mockResolvedValue({rootName: '每日任务', items: []})
        const res = await getContributionStats()
        expect(hoisted.action).toHaveBeenCalledWith('task-plans', 'tasks/contributionStats')
        expect(res.rootName).toBe('每日任务')
    })

    it('getDailyStats / getActiveStats 把时间参数放进 meta', async () => {
        hoisted.action.mockResolvedValue([{date: '2026-12-22', count: 1}])
        await getDailyStats(7)
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'tasks/dailyStats', {}, {days: 7})
        await getActiveStats('2026-12-16', '2027-01-30')
        expect(hoisted.action).toHaveBeenLastCalledWith('task-plans', 'tasks/activeStats', {}, {
            start: '2026-12-16',
            end: '2027-01-30',
        })
    })
})