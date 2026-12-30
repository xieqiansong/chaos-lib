import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn(), post: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action, default: {post: hoisted.post}}))

import {
    accountsApi,
    assetsApi,
    autoPairLinks,
    createInstallment,
    createObserve,
    createTransaction,
    getAssetSummary,
    getDashboardOverview,
    getTransactionLink,
    importBills,
    listAccounts,
    listCategories,
    listInstallments,
    listReconcile,
    listTransactionLinkCandidates,
    listTransactions,
    observeAnalysis,
    pairTransactions,
    payInstallment,
    removeInstallment,
    removeObserve,
    removeTransaction,
    unpairTransaction,
    updateTransaction,
} from './api'
import type {DataTableApiParams} from '@/components/dataTable/types'

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 20, search: {}, ...overrides}
}

describe('finance api 契约', () => {
    beforeEach(() => {
        hoisted.action.mockReset()
        hoisted.post.mockReset()
    })

    it('listTransactions 把筛选条件透传到 meta，并归一化分类 / 账户名称与 total', async () => {
        hoisted.action.mockResolvedValue({
            list: [{ID: 1, Amount: -12}, {ID: 2, Amount: 30, CategoryName: '工资薪酬'}],
            pagination: {total: 25},
        })
        const res = await listTransactions(params({page: 2}), {
            keyword: ' 美团 ',
            start: '2026-01-01',
            end: '2026-01-31',
            source: '微信',
            categoryId: 3,
            accountId: 7,
            isEffective: true,
        })
        expect(hoisted.action).toHaveBeenCalledWith('finance-transactions', 'list', {}, {
            page: 2,
            pageSize: 20,
            keyword: '美团',
            start: '2026-01-01',
            end: '2026-01-31',
            source: '微信',
            categoryId: 3,
            accountId: 7,
            isEffective: true,
        })
        expect(res.rows[0].CategoryName).toBe('')
        expect(res.rows[0].AccountName).toBe('')
        expect(res.rows[1].CategoryName).toBe('工资薪酬')
        expect(res.total).toBe(25)
    })

    it('listTransactions 空筛选不写多余 meta，缺 pagination 时以行数兜底', async () => {
        hoisted.action.mockResolvedValueOnce({list: [{ID: 1}], pagination: {total: 1}})
        await listTransactions(params(), {keyword: '   '})
        expect(hoisted.action).toHaveBeenCalledWith('finance-transactions', 'list', {}, {page: 1, pageSize: 20})

        hoisted.action.mockResolvedValueOnce({})
        expect(await listTransactions(params())).toEqual({rows: [], total: 0})
    })

    it('create / update / remove 负载符合契约', async () => {
        hoisted.action.mockResolvedValue({ID: 1})
        const payload = {
            TxDate: '2026-12-25T00:00:00Z',
            Direction: 'expense' as const,
            Amount: -12.5,
            CategoryID: 2,
            AccountID: null,
            Counterpart: '美团',
            Description: '午餐',
            Source: '手动',
            IsEffective: true,
            Note: '',
        }
        await createTransaction(payload)
        expect(hoisted.action).toHaveBeenCalledWith('finance-transactions', 'create', payload)

        await updateTransaction(4, {Amount: -20})
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-transactions', 'update', {id: 4, Amount: -20})

        await removeTransaction(4)
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-transactions', 'delete', {id: 4})
    })

    it('listCategories / listAccounts 解包分页结果并容错空响应', async () => {
        hoisted.action.mockResolvedValueOnce({list: [{ID: 1, Name: '餐饮美食', Kind: 'expense'}]})
        expect(await listCategories()).toEqual([{ID: 1, Name: '餐饮美食', Kind: 'expense'}])
        expect(hoisted.action).toHaveBeenCalledWith('finance-categories', 'list', {}, {page: 1, pageSize: 1000})

        hoisted.action.mockResolvedValueOnce({})
        expect(await listAccounts()).toEqual([])
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-accounts', 'list', {}, {page: 1, pageSize: 200})
    })

    it('importBills 用 multipart 提交 files 与 source，并返回信封内的 data', async () => {
        const result = {Total: 1, Imported: 1, Ineffective: 0, Skipped: 0, NeutralSkipped: 0, Errors: 0, Failed: 0, Files: []}
        hoisted.post.mockResolvedValue({data: {code: 0, message: 'ok', data: result}})
        const files = [new File(['a,b'], 'wechat.csv'), new File(['x'], 'alipay.csv')]
        const out = await importBills(files, '支付宝')
        expect(out).toEqual(result)
        expect(hoisted.post).toHaveBeenCalledTimes(1)
        const [url, body, config] = hoisted.post.mock.calls[0]
        expect(url).toBe('/v1/finance-import/importBills')
        expect(body).toBeInstanceOf(FormData)
        expect((body as FormData).getAll('files')).toHaveLength(2)
        expect((body as FormData).get('source')).toBe('支付宝')
        expect(config).toEqual(expect.objectContaining({timeout: 180000}))
    })

    it('listReconcile 与观察点接口（create/remove/analysis）负载符合契约', async () => {
        hoisted.action.mockResolvedValueOnce([{ID: 1, Name: '微信零钱'}])
        expect(await listReconcile()).toEqual([{ID: 1, Name: '微信零钱'}])
        expect(hoisted.action).toHaveBeenCalledWith('finance-accounts', 'reconcile')

        hoisted.action.mockResolvedValueOnce({ID: 3, Balance: 88.5})
        await createObserve({accountId: 1, observedAt: '2026-12-25', balance: 88.5, lqtYield: 12.3, note: '月末'})
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-observes', 'create', {
            accountId: 1,
            observedAt: '2026-12-25',
            balance: 88.5,
            lqtYield: 12.3,
            note: '月末',
        })

        await removeObserve(3)
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-observes', 'delete', {id: 3})

        hoisted.action.mockResolvedValueOnce({AccountID: 1, Points: [], ComputedBalance: 88.5})
        expect(await observeAnalysis(1)).toEqual({AccountID: 1, Points: [], ComputedBalance: 88.5})
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-observes', 'analysis', {accountId: 1})
    })

    it('accountsApi.fetch 把搜索值透传为 meta.keyword 并解包分页，空响应兜底', async () => {
        hoisted.action.mockResolvedValueOnce({list: [{ID: 1, Name: '微信零钱'}], pagination: {total: 3}})
        const res = await accountsApi.fetch(params({page: 2, search: {Name: ' 招商 '}}))
        expect(hoisted.action).toHaveBeenCalledWith('finance-accounts', 'list', {}, {page: 2, pageSize: 20, keyword: '招商'})
        expect(res).toEqual({rows: [{ID: 1, Name: '微信零钱'}], total: 3})

        hoisted.action.mockResolvedValueOnce({})
        expect(await accountsApi.fetch(params())).toEqual({rows: [], total: 0})
    })

    it('accountsApi create / update / remove 负载符合契约', async () => {
        hoisted.action.mockResolvedValue({ID: 5})
        const payload = {
            Name: '招商银行信用卡',
            Bank: '招商银行',
            Type: 'credit',
            Last4: '8888',
            CreditLimit: 30000,
            BillingDay: 5,
            DueDay: 25,
            Note: '',
            Archived: false,
        }
        await accountsApi.create(payload)
        expect(hoisted.action).toHaveBeenCalledWith('finance-accounts', 'create', payload)

        await accountsApi.update(5, {Archived: true})
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-accounts', 'update', {id: 5, Archived: true})

        await accountsApi.remove(5)
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-accounts', 'delete', {id: 5})
    })

    it('分期接口负载符合契约：list 按 account_id 过滤，pay 传 id，Status 留空由后端默认', async () => {
        hoisted.action.mockResolvedValueOnce({list: [{ID: 9, Title: 'iPhone', RemainingPeriods: 6, RemainingAmount: 6000, NextDueDate: '2027-01-05'}]})
        expect(await listInstallments(3)).toEqual([{ID: 9, Title: 'iPhone', RemainingPeriods: 6, RemainingAmount: 6000, NextDueDate: '2027-01-05'}])
        expect(hoisted.action).toHaveBeenCalledWith('finance-installments', 'list', {}, {
            page: 1,
            pageSize: 200,
            filter: {account_id: 3},
        })

        hoisted.action.mockResolvedValueOnce({ID: 9})
        const payload = {
            AccountID: 3,
            Title: 'iPhone',
            TotalAmount: 12000,
            TotalPeriods: 12,
            PaidPeriods: 0,
            FeeRate: 0,
            PeriodAmount: 0,
            StartDate: '2026-12-25T00:00:00Z',
            Status: '',
            Note: '',
        }
        await createInstallment(payload)
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-installments', 'create', payload)

        await payInstallment(9)
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-installments', 'pay', {id: 9})

        await removeInstallment(9)
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-installments', 'delete', {id: 9})
    })

    it('看板接口：省略年月时 data 为空对象，指定时透传 year/month', async () => {
        hoisted.action.mockResolvedValueOnce({Period: {Year: 2026, Month: 11}})
        await getDashboardOverview()
        expect(hoisted.action).toHaveBeenCalledWith('finance-dashboard', 'overview', {})

        hoisted.action.mockResolvedValueOnce({Period: {Year: 2026, Month: 11}})
        await getDashboardOverview(2026, 12)
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-dashboard', 'overview', {year: 2026, month: 12})

        // 非法年月不发送
        hoisted.action.mockResolvedValueOnce({Period: {Year: 2026, Month: 11}})
        await getDashboardOverview(0, 13)
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-dashboard', 'overview', {})
    })

    it('划转关联接口负载符合契约：detail/candidates/pair/unpair/autoPair', async () => {
        hoisted.action.mockResolvedValueOnce(null)
        expect(await getTransactionLink(7)).toBeNull()
        expect(hoisted.action).toHaveBeenCalledWith('finance-links', 'detail', {txId: 7})

        hoisted.action.mockResolvedValueOnce([{ID: 9, Amount: 500}])
        expect(await listTransactionLinkCandidates(7)).toEqual([{ID: 9, Amount: 500}])
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-links', 'candidates', {txId: 7})

        hoisted.action.mockResolvedValueOnce({Link: {ID: 1}, Counterpart: {ID: 9}})
        await pairTransactions(7, 9, '手动')
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-links', 'pair', {txA: 7, txB: 9, note: '手动'})

        await unpairTransaction(7)
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-links', 'unpair', {txId: 7})

        hoisted.action.mockResolvedValueOnce({Paired: 3})
        expect(await autoPairLinks()).toEqual({Paired: 3})
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-links', 'autoPair', {})
    })

    it('assetsApi.fetch 透传关键词 / 类目 / 状况 / 排序，并默认含已归档；空响应兜底', async () => {
        hoisted.action.mockResolvedValueOnce({list: [{ID: 1, Name: 'iPhone'}], pagination: {total: 5}})
        const res = await assetsApi.fetch(params({
            page: 2,
            search: {Name: ' iPhone ', Category: '电子产品', Condition: 'in_use'},
            sort: {field: 'PurchasePrice', order: 'descending'},
        }))
        expect(hoisted.action).toHaveBeenCalledWith('finance-assets', 'list', {}, {
            page: 2,
            pageSize: 20,
            keyword: 'iPhone',
            filter: {archived: true, category: '电子产品', condition: 'in_use'},
            sort: 'PurchasePrice',
            order: 'desc',
        })
        expect(res).toEqual({rows: [{ID: 1, Name: 'iPhone'}], total: 5})

        hoisted.action.mockResolvedValueOnce({})
        expect(await assetsApi.fetch(params())).toEqual({rows: [], total: 0})
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-assets', 'list', {}, {
            page: 1,
            pageSize: 20,
            filter: {archived: true},
        })
    })

    it('assetsApi create / update 归一空日期与空账户，remove 与 summary 负载符合契约', async () => {
        hoisted.action.mockResolvedValue({ID: 7})
        const payload = {
            Name: '笔记本',
            Category: '电子产品',
            PurchaseDate: '',
            PurchasePrice: 6000,
            UsedSince: '',
            CurrentValue: 4500,
            Condition: 'in_use',
            Location: '书房',
            AccountID: '',
            SerialNo: '',
            Note: '',
            Archived: false,
        }
        await assetsApi.create(payload)
        const createCall = hoisted.action.mock.calls[0]
        expect(createCall[0]).toBe('finance-assets')
        expect(createCall[1]).toBe('create')
        const createData = createCall[2] as Record<string, unknown>
        expect(createData.AccountID).toBeNull()
        expect(createData.UsedSince).toBeNull()
        expect(String(createData.PurchaseDate)).toMatch(/^\d{4}-\d{2}-\d{2}T00:00:00Z$/)

        await assetsApi.update(7, {Archived: true})
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-assets', 'update', {id: 7, Archived: true})

        await assetsApi.update(7, {AccountID: '', UsedSince: '', PurchaseDate: ''})
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-assets', 'update', {
            id: 7,
            AccountID: null,
            UsedSince: null,
            PurchaseDate: expect.stringMatching(/^\d{4}-\d{2}-\d{2}T00:00:00Z$/),
        })

        await assetsApi.remove(7)
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-assets', 'delete', {id: 7})

        hoisted.action.mockResolvedValueOnce({TotalCount: 3, TotalPurchase: 100, TotalCurrent: 80, TotalDepreciation: 20, ByCategory: {}, ByCondition: {}})
        expect(await getAssetSummary()).toEqual({TotalCount: 3, TotalPurchase: 100, TotalCurrent: 80, TotalDepreciation: 20, ByCategory: {}, ByCondition: {}})
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-assets', 'summary', {})
    })
})