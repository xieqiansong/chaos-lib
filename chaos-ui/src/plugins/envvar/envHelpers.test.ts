import {describe, expect, it} from 'vitest'
import {filterEnvEntries, splitEnvItems} from './envHelpers'

describe('envHelpers（拆分 / 过滤 / 排序）', () => {
    it('splitEnvItems 按分号拆分，空串返回空数组', () => {
        expect(splitEnvItems('C:\\a;C:\\b')).toEqual(['C:\\a', 'C:\\b'])
        expect(splitEnvItems('')).toEqual([])
    })

    it('filterEnvEntries 按名称/值不区分大小写过滤', () => {
        const section = {JAVA_HOME: '/opt/jdk', GOPATH: 'D:/go', PATH: 'C:/bin'}
        expect(filterEnvEntries(section, 'java').map(([k]) => k)).toEqual(['JAVA_HOME'])
        expect(filterEnvEntries(section, 'd:/go').map(([k]) => k)).toEqual(['GOPATH'])
        expect(filterEnvEntries(section, '')).toHaveLength(3)
        expect(filterEnvEntries(undefined, 'x')).toEqual([])
    })

    it('filterEnvEntries 排序：Path 置顶，其次按值/名称排序', () => {
        const section = {B: 'b', A: 'a', Path: 'z'}
        expect(filterEnvEntries(section, '').map(([k]) => k)).toEqual(['Path', 'A', 'B'])
    })
})