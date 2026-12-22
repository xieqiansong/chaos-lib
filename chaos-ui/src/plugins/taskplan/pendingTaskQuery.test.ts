import {describe, expect, it} from 'vitest'
import {buildPendingQuery, toPlanTreeOptions} from './pendingTaskQuery'
import type {DataTableApiParams} from '@/components/dataTable/types'
import type {TaskPlanTree} from './api'

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 10, search: {}, ...overrides}
}

describe('pendingTaskQuery', () => {
    it('默认拼接 early / page / page_size', () => {
        expect(buildPendingQuery(params(), {earlyMode: true, filterPlanId: null, filterLastReview: 0})).toEqual({
            early: 1,
            page: 1,
            page_size: 10,
        })
        expect(buildPendingQuery(params({page: 2, pageSize: 20}), {
            earlyMode: false,
            filterPlanId: null,
            filterLastReview: 0,
        })).toEqual({early: 0, page: 2, page_size: 20})
    })

    it('带上计划名称 / 计划筛选 / 上次复习筛选', () => {
        const q = buildPendingQuery(
            params({search: {PlanName: '每日任务'}}),
            {earlyMode: true, filterPlanId: 7, filterLastReview: -1},
        )
        expect(q).toEqual({
            early: 1,
            page: 1,
            page_size: 10,
            name: '每日任务',
            planId: 7,
            lastReviewDaysAgo: -1,
        })
    })

    it('排序字段走白名单映射，非白名单列忽略', () => {
        const asc = buildPendingQuery(
            params({sort: {field: 'StartedAt', order: 'ascending'}}),
            {earlyMode: true, filterPlanId: null, filterLastReview: 0},
        )
        expect(asc.sort).toBe('started_at')
        expect(asc.order).toBe('asc')

        const ignored = buildPendingQuery(
            params({sort: {field: 'PlanName', order: 'descending'}}),
            {earlyMode: true, filterPlanId: null, filterLastReview: 0},
        )
        expect(ignored.sort).toBeUndefined()
        expect(ignored.order).toBeUndefined()
    })

    it('toPlanTreeOptions 只保留根 + 直接子计划，更深层级交给后端筛选包含', () => {
        const nodes: TaskPlanTree[] = [
            {
                ID: 1, ParentID: null, Name: '根', Status: 'started', PlanType: 'todo', CronExpr: null,
                Remark: null, Link: null, OrderNum: null, Priority: null, CreatedAt: '', UpdatedAt: '',
                IsSuspended: false,
                Children: [{
                    ID: 2, ParentID: 1, Name: '子', Status: 'created', PlanType: 'todo', CronExpr: null,
                    Remark: null, Link: null, OrderNum: null, Priority: null, CreatedAt: '', UpdatedAt: '',
                    IsSuspended: false,
                    Children: [{
                        ID: 3, ParentID: 2, Name: '孙', Status: 'created', PlanType: 'todo', CronExpr: null,
                        Remark: null, Link: null, OrderNum: null, Priority: null, CreatedAt: '', UpdatedAt: '',
                        IsSuspended: false,
                    }],
                }],
            },
            {
                ID: 4, ParentID: null, Name: '独立根', Status: 'created', PlanType: 'todo', CronExpr: null,
                Remark: null, Link: null, OrderNum: null, Priority: null, CreatedAt: '', UpdatedAt: '',
                IsSuspended: false,
            },
        ]
        expect(toPlanTreeOptions(nodes)).toEqual([
            {value: 1, label: '根', children: [{value: 2, label: '子'}]},
            {value: 4, label: '独立根'},
        ])
    })
})

