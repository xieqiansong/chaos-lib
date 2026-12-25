import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {fileLinkApi} from './api'
import type {DataTableApiParams} from '@/components/dataTable/types'

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 10, search: {}, ...overrides}
}

describe('filelink api 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('fetch 走 file-links/list 并归一化 ID', async () => {
        hoisted.action.mockResolvedValue({
            list: [{Id: 5, SourcePath: '/a', TargetPath: '/b', LinkStatus: 'normal'}],
            pagination: {total: 1},
        })
        const res = await fileLinkApi.fetch(params({search: {SourcePath: '/a'}}))
        expect(hoisted.action).toHaveBeenCalledWith('file-links', 'list', {}, {
            page: 1,
            pageSize: 10,
            like: {source_path: '/a'},
        })
        expect(res.rows[0].ID).toBe(5)
        expect(res.rows[0].LinkStatus).toBe('normal')
        expect(res.total).toBe(1)
    })

    it('setStatus / getStatus 负载与动作名符合后端契约', async () => {
        hoisted.action.mockResolvedValue({LinkStatus: 'normal'})
        await fileLinkApi.setStatus(5, true)
        expect(hoisted.action).toHaveBeenLastCalledWith('file-links', 'status', {id: 5, status: true})
        const res = await fileLinkApi.getStatus(5)
        expect(hoisted.action).toHaveBeenLastCalledWith('file-links', 'statusOf', {id: 5})
        expect(res.LinkStatus).toBe('normal')
    })

    it('搬迁预检 / 启动 / 状态 / 取消负载与动作名符合后端契约', async () => {
        const payload = {OriginPath: 'C:\\work\\BigFolder', DestinationPath: 'D:\\BigFolder', Remark: 'demo'}
        hoisted.action.mockResolvedValue({SourceBytes: 100, FileCount: 2, FreeBytes: 500, SameVolume: false, ReparsePoints: []})
        const pre = await fileLinkApi.precheckRelocate(payload)
        expect(hoisted.action).toHaveBeenLastCalledWith('file-links', 'relocate/precheck', payload)
        expect(pre.SourceBytes).toBe(100)

        hoisted.action.mockResolvedValue({JobID: 'job-1'})
        const started = await fileLinkApi.startRelocate(payload)
        expect(hoisted.action).toHaveBeenLastCalledWith('file-links', 'relocate', payload)
        expect(started.JobID).toBe('job-1')

        hoisted.action.mockResolvedValue({JobID: 'job-1', Status: 'running', Percent: 30, Occupied: []})
        const st = await fileLinkApi.relocateStatus('job-1')
        expect(hoisted.action).toHaveBeenLastCalledWith('file-links', 'relocate/status', {jobId: 'job-1'})
        expect(st.Percent).toBe(30)

        hoisted.action.mockResolvedValue({JobID: 'job-1'})
        await fileLinkApi.cancelRelocate('job-1')
        expect(hoisted.action).toHaveBeenLastCalledWith('file-links', 'relocate/cancel', {jobId: 'job-1'})
    })
})