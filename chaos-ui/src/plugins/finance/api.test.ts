import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn(), post: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action, default: {post: hoisted.post}}))

import {
    createTransaction,
    importBills,
    listAccounts,
    listCategories,
    listReconcile,
    listTransactions,
    removeTransaction,
    saveAccountBalance,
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

    it('listReconcile / saveAccountBalance 负载符合契约', async () => {
        hoisted.action.mockResolvedValueOnce([{ID: 1, Name: '微信零钱'}])
        expect(await listReconcile()).toEqual([{ID: 1, Name: '微信零钱'}])
        expect(hoisted.action).toHaveBeenCalledWith('finance-accounts', 'reconcile')

        hoisted.action.mockResolvedValueOnce({ID: 1, Balance: 88.5})
        await saveAccountBalance(1, 88.5, 12.3)
        expect(hoisted.action).toHaveBeenLastCalledWith('finance-accounts', 'balance', {
            id: 1,
            balance: 88.5,
            lqtYield: 12.3,
        })
    })
})