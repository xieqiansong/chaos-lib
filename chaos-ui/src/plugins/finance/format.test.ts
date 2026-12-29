import {describe, expect, it} from 'vitest'
import {
    accountTypeLabel,
    amountDisplay,
    directionLabel,
    formatDateTimeValue,
    formatDateValue,
    formatYuan,
    importSummary,
    installmentStatusLabel,
    isYieldAccountName,
    moneyRound,
    moneyTone,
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

    it('isYieldAccountName 识别零钱通与朝朝宝等收益型账户', () => {
        expect(isYieldAccountName('微信零钱通')).toBe(true)
        expect(isYieldAccountName('朝朝宝')).toBe(true)
        expect(isYieldAccountName('招商银行储蓄卡')).toBe(false)
        expect(isYieldAccountName('')).toBe(false)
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

    it('formatYuan 千分位金额与符号，moneyTone 判符号，moneyRound 保留两位', () => {
        expect(formatYuan(1234.5)).toBe('¥1,234.50')
        expect(formatYuan(-25)).toBe('-¥25.00')
        expect(formatYuan(50, true)).toBe('+¥50.00')
        expect(formatYuan(0)).toBe('¥0.00')
        expect(formatYuan(null)).toBe('¥0.00')
        expect(formatYuan(undefined, true)).toBe('¥0.00')

        expect(moneyTone(1.5)).toBe(1)
        expect(moneyTone(-0.01)).toBe(-1)
        expect(moneyTone(0)).toBe(0)
        expect(moneyTone(Number.NaN)).toBe(0)

        expect(moneyRound(1.005)).toBe(1.01)
        expect(moneyRound(-2.345)).toBe(-2.35)
        expect(moneyRound(Number.NaN)).toBe(0)
    })

    it('accountTypeLabel 账户类型代码映射中文标签，未知值原样返回', () => {
        expect(accountTypeLabel('debit')).toBe('借记卡')
        expect(accountTypeLabel('credit')).toBe('信用卡')
        expect(accountTypeLabel('savings')).toBe('定期存款')
        expect(accountTypeLabel('investment')).toBe('理财')
        expect(accountTypeLabel('other')).toBe('other')
    })

    it('installmentStatusLabel 分期状态映射中文标签，未知值原样返回', () => {
        expect(installmentStatusLabel('active')).toBe('进行中')
        expect(installmentStatusLabel('done')).toBe('已结清')
        expect(installmentStatusLabel('')).toBe('')
    })
})