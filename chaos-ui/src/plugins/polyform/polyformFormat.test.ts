import {describe, expect, it} from 'vitest'
import {guessFormat} from './polyformFormat'

describe('polyformFormat.guessFormat', () => {
    it('按扩展名匹配可读来源格式（大小写不敏感）', () => {
        expect(guessFormat('config.JSON')).toBe('json')
        expect(guessFormat('data.cbor')).toBe('cbor')
        expect(guessFormat('/tmp/a.yaml')).toBe('yaml')
    })

    it('只写格式（java/go）与未知扩展名返回 null', () => {
        expect(guessFormat('User.java')).toBeNull()
        expect(guessFormat('main.go')).toBeNull()
        expect(guessFormat('noext')).toBeNull()
    })
})