// 家庭财务明细的纯展示格式化函数（金额符号 / 方向标签 / 时间 / 导入摘要）。
import {format, isValid, parseISO} from 'date-fns'
import type {ImportBatchResult, TransactionDirection} from './api'

export const DIRECTION_LABELS: Record<TransactionDirection, string> = {
    expense: '支出',
    income: '收入',
    neutral: '中性',
}

export function directionLabel(direction: string): string {
    return DIRECTION_LABELS[direction as TransactionDirection] ?? '—'
}

export interface AmountDisplay {
    text: string
    tone: TransactionDirection
}

/** 金额展示：按方向决定正负号与颜色基调；方向缺失时按金额符号兜底。 */
export function amountDisplay(row: {Amount: number; Direction: string}): AmountDisplay {
    const abs = Math.abs(Number(row.Amount) || 0)
        .toLocaleString('zh-CN', {minimumFractionDigits: 2, maximumFractionDigits: 2})
    let tone: TransactionDirection = 'neutral'
    if (row.Direction === 'expense' || row.Direction === 'income' || row.Direction === 'neutral') {
        tone = row.Direction
    } else if (row.Amount < 0) {
        tone = 'expense'
    } else if (row.Amount > 0) {
        tone = 'income'
    }
    if (tone === 'expense') return {text: `-¥${abs}`, tone}
    if (tone === 'income') return {text: `+¥${abs}`, tone}
    return {text: `¥${abs}`, tone}
}

export function formatDateValue(value: string | null | undefined): string {
    if (!value) return '—'
    const d = parseISO(value)
    return isValid(d) ? format(d, 'yyyy-MM-dd') : value
}

export function formatDateTimeValue(value: string | null | undefined): string {
    if (!value) return '—'
    const d = parseISO(value)
    return isValid(d) ? format(d, 'yyyy-MM-dd HH:mm') : value
}

/** 将后端 RFC3339 时间转为 el-date-picker（value-format=YYYY-MM-DDTHH:mm:ssZ）可回填的字符串 */
export function toDatePickerValue(value: string | null | undefined): string {
    if (!value) return ''
    const d = parseISO(value)
    if (!isValid(d)) return ''
    return `${format(d, 'yyyy-MM-dd')}T00:00:00Z`
}

/** 新建明细时日期字段的默认值（今天） */
export function todayPickerValue(): string {
    return `${format(new Date(), 'yyyy-MM-dd')}T00:00:00Z`
}

/** 导入结果摘要文案 */
export function importSummary(result: ImportBatchResult): string {
    let text = `共 ${result.Total} 条，成功 ${result.Imported} 条（其中不生效 ${result.Ineffective} 条），跳过重复 ${result.Skipped} 条`
    if (result.Failed > 0) text += `，失败 ${result.Failed} 个文件`
    return text
}