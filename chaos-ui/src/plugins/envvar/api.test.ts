import {beforeEach, describe, expect, it, vi} from 'vitest'

const hoisted = vi.hoisted(() => ({action: vi.fn()}))
vi.mock('@/utils/request', () => ({action: hoisted.action}))

import {buildPatch, getEnvVariables, patchEnvVariables, syncEnvVariables} from './api'

describe('envvar api 契约', () => {
    beforeEach(() => hoisted.action.mockReset())

    it('getEnvVariables 全量 / 指定 scope', async () => {
        hoisted.action.mockResolvedValue({System: {}, User: {}, Warnings: []})
        await getEnvVariables()
        expect(hoisted.action).toHaveBeenLastCalledWith('env-variables', 'get', {})
        await getEnvVariables('user')
        expect(hoisted.action).toHaveBeenLastCalledWith('env-variables', 'get', {scope: 'user'})
    })

    it('syncEnvVariables / patchEnvVariables 动作与负载', async () => {
        hoisted.action.mockResolvedValue(null)
        await syncEnvVariables()
        expect(hoisted.action).toHaveBeenLastCalledWith('env-variables', 'sync')
        await patchEnvVariables({user: {set: {A: '1'}}})
        expect(hoisted.action).toHaveBeenLastCalledWith('env-variables', 'patch', {user: {set: {A: '1'}}})
    })

    it('buildPatch：只包含传入的 set/unset 段', () => {
        expect(buildPatch('user', {JAVA_HOME: '/opt/jdk'})).toEqual({user: {set: {JAVA_HOME: '/opt/jdk'}}})
        expect(buildPatch('system', undefined, ['OLD'])).toEqual({system: {unset: ['OLD']}})
        expect(buildPatch('user', {A: '1'}, ['B'])).toEqual({user: {set: {A: '1'}, unset: ['B']}})
    })
})