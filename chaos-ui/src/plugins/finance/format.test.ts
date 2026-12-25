import {describe, expect, it} from 'vitest'
import {
    amountDisplay,
    directionLabel,
    formatDateTimeValue,
    formatDateValue,
    importSummary,
    toDatePickerValue,
} from './format'

describe('finance 展示格式化', () => {
    it('amountDisplay 按方向生成带符号金额与色调，方向缺失时按金额符号兜底', () => {
        expect(amountDisplay({Amount: -12.5, Direction: 'expense'})).toEqual({text: '-¥12.50', tone: 'expense'})
        expect(amountDisplay({Amount: 1200, Direction: 'income'})).toEqual({text: '+¥1,200.00', tone: 'income'})
        expect(amountDisplay({Amount: 500, Direction: 'neutral'})).toEqual({text: '¥500.00', tone: 'neutral'})
        expect(amountDisplay({Amount: -8, Direction: ''})).toEqual({text: '-¥8.00', tone: 'expense'})
        expect(amountDisplay({Amount: 8, Direction: ''})).toEqual({text: '+¥8.00', tone: 'income'})
        expect(amountDisplay({Amount: 0, Direction: ''})).toEqual({text: '¥0.00', tone: 'neutral'})
    })

    it('directionLabel 映射英文方向代码，未知值返回破折号', () => {
        expect(directionLabel('expense')).toBe('支出')
        expect(directionLabel('income')).toBe('收入')
        expect(directionLabel('neutral')).toBe('中性')
        expect(directionLabel('')).toBe('—')
    })

    it('日期格式化与回填', () => {
        expect(formatDateValue('2026-12-25T00:00:00Z')).toBe('2026-12-25')
        expect(formatDateValue(null)).toBe('—')
        expect(formatDateTimeValue('2026-12-25T09:30:00Z')).toMatch(/^2026-12-25 \d\d:\d\d$/)
        expect(formatDateTimeValue(undefined)).toBe('—')
        expect(toDatePickerValue('2026-12-25T00:00:00Z')).toBe('2026-12-25T00:00:00Z')
        expect(toDatePickerValue('bad-value')).toBe('')
    })

    it('importSummary 输出导入统计并追加失败文件数', () => {
        const base = {Total: 10, Imported: 8, Ineffective: 1, Skipped: 2, NeutralSkipped: 0, Errors: 0, Failed: 0, Files: []}
        expect(importSummary(base)).toBe('共 10 条，成功 8 条（其中不生效 1 条），跳过重复 2 条')
        expect(importSummary({...base, Failed: 1})).toBe('共 10 条，成功 8 条（其中不生效 1 条），跳过重复 2 条，失败 1 个文件')
    })
})