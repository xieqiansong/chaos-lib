import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {
    createSdkDef,
    deleteSdkDef,
    getSdkDefs,
    getSdkVersions,
    updateSdkDef,
    updateSdkVersion,
} from './api'

describe('sdk api 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('版本列表 / 切换动作与负载', async () => {
        hoisted.action.mockResolvedValue({jdk: {CurrentVersion: '17', VersionList: ['17', '21']}})
        const res = await getSdkVersions()
        expect(hoisted.action).toHaveBeenCalledWith('sdks', 'list')
        expect(res.jdk.CurrentVersion).toBe('17')

        hoisted.action.mockResolvedValue(null)
        await updateSdkVersion('jdk', '21')
        expect(hoisted.action).toHaveBeenLastCalledWith('sdks', 'switch', {type: 'jdk', version: '21'})
    })

    it('来源列表 / 创建 / 更新 / 删除动作与负载', async () => {
        hoisted.action.mockResolvedValue([{ID: 1, Name: 'jdk', Sources: [], Enabled: true, Note: '', Current: '', IsDeleted: false}])
        expect(await getSdkDefs()).toHaveLength(1)
        expect(hoisted.action).toHaveBeenLastCalledWith('sdks', 'listSources')

        const payload = {Name: 'maven', Sources: [{kind: 'repo' as const, root: '/opt/maven'}], Enabled: true, Note: ''}
        hoisted.action.mockResolvedValue({ID: 2, ...payload, Current: '', IsDeleted: false})
        await createSdkDef(payload)
        expect(hoisted.action).toHaveBeenLastCalledWith('sdks', 'createSource', payload)

        await updateSdkDef('maven', {Sources: payload.Sources, Enabled: false, Note: 'n'})
        expect(hoisted.action).toHaveBeenLastCalledWith('sdks', 'updateSource', {
            name: 'maven',
            SourcePatch: {Sources: payload.Sources, Enabled: false, Note: 'n'},
        })

        hoisted.action.mockResolvedValue(null)
        await deleteSdkDef('maven')
        expect(hoisted.action).toHaveBeenLastCalledWith('sdks', 'deleteSource', {name: 'maven'})
    })
})