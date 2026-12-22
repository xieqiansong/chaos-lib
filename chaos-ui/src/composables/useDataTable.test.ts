import {beforeEach, describe, expect, it, vi} from 'vitest'
import {useDataTable} from './useDataTable'
import type {DataTableColumn} from '@/components/dataTable/types'

const columns: DataTableColumn[] = [
    {field: 'Name', title: '名称', searchable: true},
    {field: 'Status', title: '状态'},
]

function makeRows(count: number) {
    return Array.from({length: count}, (_, i) => ({ID: i + 1, Name: `row-${i + 1}`}))
}

describe('useDataTable', () => {
    beforeEach(() => {
        localStorage.clear()
    })

    it('本地模式：搜索过滤 + 分页切片并回写 total', () => {
        const data = makeRows(25)
        const table = useDataTable({columns, data, pageSize: 10})
        expect(table.tableData.value).toHaveLength(10)
        expect(table.total.value).toBe(25)
        expect(table.tableData.value[0]).toEqual({ID: 1, Name: 'row-1'})

        table.handlePageChange(2)
        expect(table.tableData.value[0]).toEqual({ID: 11, Name: 'row-11'})

        table.searchState.Name = 'row-2'
        table.handleSearch()
        // row-2、row-20..row-25
        expect((table.tableData.value as Array<{Name: string}>).map((r) => r.Name)).toEqual([
            'row-2', 'row-20', 'row-21', 'row-22', 'row-23', 'row-24', 'row-25',
        ])
        expect(table.total.value).toBe(7)
    })

    it('服务端模式：翻译分页 / 搜索 / 排序参数并写入 rows 与 total', async () => {
        const api = vi.fn(async () => ({rows: makeRows(2), total: 12}))
        const table = useDataTable({
            columns,
            api,
            defaultSort: {field: 'Name', order: 'ascending'},
            pageSizeStorageKey: '/test',
        })
        await table.getData()
        expect(api).toHaveBeenCalledWith({
            page: 1,
            pageSize: 10,
            search: {Name: ''},
            sort: {field: 'Name', order: 'ascending'},
        })
        expect(table.tableData.value).toHaveLength(2)
        expect(table.total.value).toBe(12)

        table.handleSearch()
        expect(table.page.value).toBe(1)
        expect(api).toHaveBeenCalledTimes(2)
    })

    it('服务端模式：先发后至的旧响应不会覆盖新结果', async () => {
        const pending: Array<(v: {rows: {ID: number}[]; total: number}) => void> = []
        const api = vi.fn(() => new Promise<{rows: {ID: number}[]; total: number}>((resolve) => {
            pending.push(resolve)
        }))
        const table = useDataTable({columns, api})
        const p1 = table.getData()
        const p2 = table.getData()
        // 第二次请求先返回
        pending[1]({rows: [{ID: 99}], total: 1})
        await p2
        expect(table.tableData.value).toEqual([{ID: 99}])
        expect(table.total.value).toBe(1)
        // 第一次请求后到，应被忽略
        pending[0]({rows: [{ID: 1}], total: 100})
        await p1
        expect(table.tableData.value).toEqual([{ID: 99}])
        expect(table.total.value).toBe(1)
    })

    it('服务端模式：当前页取空且非首页时回退一页再取', async () => {
        const api = vi.fn(async ({page}: {page: number}) => ({
            rows: page === 1 ? makeRows(2) : [],
            total: page === 1 ? 2 : 0,
        }))
        const table = useDataTable({columns, api, pageSize: 2})
        await table.getData()
        table.page.value = 2
        await table.getData()
        expect(api).toHaveBeenCalledTimes(3)
        expect(api).toHaveBeenLastCalledWith(expect.objectContaining({page: 1}))
        expect(table.page.value).toBe(1)
        expect(table.tableData.value).toHaveLength(2)
    })

    it('每页条数持久化：按 storageKey 读取并写回', () => {
        localStorage.setItem('chaos:pagesize:/test', '20')
        const table = useDataTable({columns, data: makeRows(30), pageSizeStorageKey: '/test'})
        expect(table.pageSize.value).toBe(20)
        table.handleSizeChange(50)
        expect(localStorage.getItem('chaos:pagesize:/test')).toBe('50')
    })

    it('服务端取数失败：写入 error 不抛出，重试成功后清空错误并恢复数据', async () => {
        let failNext = true
        const api = vi.fn(async () => {
            if (failNext) {
                failNext = false
                throw new Error('服务不可用')
            }
            return {rows: makeRows(1), total: 1}
        })
        const table = useDataTable({columns, api})
        await table.getData()
        expect(table.error.value?.message).toBe('服务不可用')
        expect(table.loading.value).toBe(false)

        await table.getData()
        expect(table.error.value).toBeNull()
        expect(table.tableData.value).toHaveLength(1)
        expect(table.total.value).toBe(1)
    })
})