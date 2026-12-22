import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))

vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {
    createQuickEditFile,
    deleteQuickEditFile,
    getQuickEditContent,
    getQuickEditSnapshot,
    listQuickEditFiles,
    listQuickEditSnapshots,
    restoreQuickEditSnapshot,
    updateQuickEditContent,
} from './api'

describe('quickedit api 契约', () => {
    beforeEach(() => {
        hoisted.action.mockReset()
    })

    it('listQuickEditFiles 返回数组；后端异常形态兜底为空数组', async () => {
        hoisted.action.mockResolvedValueOnce([{ID: 1, Name: 'a.json'}])
        expect(await listQuickEditFiles()).toEqual([{ID: 1, Name: 'a.json'}])
        expect(hoisted.action).toHaveBeenCalledWith('quick-edits', 'list')

        hoisted.action.mockResolvedValueOnce(null)
        expect(await listQuickEditFiles()).toEqual([])
    })

    it('createQuickEditFile 按后端 JSON tag 发送 name / filePath / remark', async () => {
        hoisted.action.mockResolvedValue({message: '创建成功', data: {ID: 1}, firstSnapshotId: 10})
        await createQuickEditFile({Name: 'config.json', FilePath: '/tmp/config.json', Remark: '备注'})
        expect(hoisted.action).toHaveBeenCalledWith('quick-edits', 'create', {
            name: 'config.json',
            filePath: '/tmp/config.json',
            remark: '备注',
        })
    })

    it('delete / getContent / updateContent 动作与负载契约', async () => {
        hoisted.action.mockResolvedValue(undefined)
        await deleteQuickEditFile(3)
        expect(hoisted.action).toHaveBeenCalledWith('quick-edits', 'delete', {id: 3})

        hoisted.action.mockResolvedValue({content: 'hello', filePath: '/a.txt', sizeBytes: 5})
        expect(await getQuickEditContent(3)).toEqual({content: 'hello', filePath: '/a.txt', sizeBytes: 5})
        expect(hoisted.action).toHaveBeenLastCalledWith('quick-edits', 'getContent', {id: 3})

        hoisted.action.mockResolvedValue({message: 'ok', snapshotId: 9, snapshotTime: 't'})
        await updateQuickEditContent(3, 'new')
        expect(hoisted.action).toHaveBeenLastCalledWith('quick-edits', 'updateContent', {id: 3, content: 'new'})
    })

    it('listSnapshots 使用分页信封（page/pageSize 放进 meta）', async () => {
        hoisted.action.mockResolvedValue({
            list: [{ID: 11, FileID: 3, SizeBytes: 100, CreatedAt: 't'}],
            pagination: {page: 2, page_size: 20, total: 45, total_pages: 3},
        })
        const res = await listQuickEditSnapshots(3, 2, 20)
        expect(hoisted.action).toHaveBeenCalledWith('quick-edits', 'listSnapshots', {id: 3}, {page: 2, pageSize: 20})
        expect(res.pagination.total).toBe(45)
        expect(res.list[0].ID).toBe(11)
    })

    it('getSnapshot / restore 使用 fileId + snapshotId', async () => {
        hoisted.action.mockResolvedValue({id: 11, fileId: 3, content: 'old', sizeBytes: 3, createdAt: 't'})
        expect((await getQuickEditSnapshot(3, 11)).content).toBe('old')
        expect(hoisted.action).toHaveBeenLastCalledWith('quick-edits', 'getSnapshot', {fileId: 3, snapshotId: 11})

        hoisted.action.mockResolvedValue({message: 'restored', snapshotId: 12, snapshotTime: 't', fromSnapshotId: 11})
        await restoreQuickEditSnapshot(3, 11)
        expect(hoisted.action).toHaveBeenLastCalledWith('quick-edits', 'restore', {fileId: 3, snapshotId: 11})
    })
})