import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {sshConnApi} from './api'
import type {DataTableApiParams} from '@/components/dataTable/types'

function params(overrides: Partial<DataTableApiParams> = {}): DataTableApiParams {
    return {page: 1, pageSize: 10, search: {}, ...overrides}
}

describe('sshconn api 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('fetch 走 ssh-conns/list 并归一化 ID', async () => {
        hoisted.action.mockResolvedValue({list: [{Id: 2, Name: '跳板机'}], pagination: {total: 1}})
        const res = await sshConnApi.fetch(params({search: {Host: '10.0.0.1'}}))
        expect(hoisted.action).toHaveBeenCalledWith('ssh-conns', 'list', {}, {
            page: 1,
            pageSize: 10,
            like: {host: '10.0.0.1'},
        })
        expect(res.rows[0].ID).toBe(2)
    })

    it('update 剔除空凭据（留空 = 保持原值），保留其它字段', async () => {
        hoisted.action.mockResolvedValue({ID: 3})
        await sshConnApi.update(3, {
            Name: '跳板机',
            Host: '10.0.0.1',
            Port: 22,
            Username: 'root',
            AuthType: 'password',
            Password: '',
            PrivateKey: undefined,
            Passphrase: undefined,
        })
        expect(hoisted.action).toHaveBeenCalledWith('ssh-conns', 'update', {
            id: 3,
            Name: '跳板机',
            Host: '10.0.0.1',
            Port: 22,
            Username: 'root',
            AuthType: 'password',
        })

        hoisted.action.mockReset()
        hoisted.action.mockResolvedValue({ID: 3})
        await sshConnApi.update(3, {Name: 'n', Password: 'secret'})
        expect(hoisted.action).toHaveBeenCalledWith('ssh-conns', 'update', {id: 3, Name: 'n', Password: 'secret'})
    })

    it('test 返回后端 SshTestResult（serverVersion 直接在顶层，不是 res.data）', async () => {
        hoisted.action.mockResolvedValue({
            sshAddr: '10.0.0.1:22',
            serverVersion: 'SSH-2.0-OpenSSH_9.6',
            remoteAddr: '10.0.0.1:22',
        })
        const res = await sshConnApi.test(3)
        expect(hoisted.action).toHaveBeenCalledWith('ssh-conns', 'test', {id: 3})
        expect(res.serverVersion).toBe('SSH-2.0-OpenSSH_9.6')
        expect(res.sshAddr).toBe('10.0.0.1:22')
    })
})