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

/** 账户类型代码 → 中文标签 */
export const ACCOUNT_TYPE_LABELS: Record<string, string> = {
    debit: '借记卡',
    credit: '信用卡',
    savings: '定期存款',
    investment: '理财',
}

export function accountTypeLabel(type: string): string {
    return ACCOUNT_TYPE_LABELS[type] ?? type
}

/** 分期状态代码 → 中文标签 */
export const INSTALLMENT_STATUS_LABELS: Record<string, string> = {
    active: '进行中',
    done: '已结清',
}

export function installmentStatusLabel(status: string): string {
    return INSTALLMENT_STATUS_LABELS[status] ?? status
}

/** 物品状况代码 → 中文标签（看板 / 物品视图共用） */
export const ASSET_CONDITION_LABELS: Record<string, string> = {
    in_use: '使用中',
    idle: '闲置',
    stored: '封存',
    sold: '已出售',
    scrapped: '已报废',
    lost: '已遗失',
}

export function assetConditionLabel(condition: string): string {
    return ASSET_CONDITION_LABELS[condition] ?? condition
}

/** 存款 / 理财类型代码 → 中文标签 */
export const DEPOSIT_TYPE_LABELS: Record<string, string> = {
    fixed: '定期',
    wealth: '理财',
}

export function depositTypeLabel(type: string): string {
    return DEPOSIT_TYPE_LABELS[type] ?? type
}

/** 收益型账户（收益不入账单，对账时需加回累计收益增量）：零钱通、朝朝宝 */
export function isYieldAccountName(name: string): boolean {
    return name.includes('零钱通') || name.includes('朝朝宝')
}

/** 四舍五入保留两位小数（半值远离零，与后端 round2 一致；容错非有限值返回 0） */
export function moneyRound(value: number): number {
    const v = Number(value)
    if (!Number.isFinite(v)) return 0
    const scaled = v * 100
    // 按相对幅度补偿浮点误差（如 1.005*100 实为 100.499999…），再加绝对 EPSILON 兜底零值
    const corrected = Math.abs(scaled) * (1 + Number.EPSILON) + Number.EPSILON
    return Math.round(corrected) * Math.sign(scaled) / 100 + 0
}

/** 千分位金额（¥1,234.50）；forceSign 时正数带 + 号 */
export function formatYuan(value: number | null | undefined, forceSign = false): string {
    const v = Number(value) || 0
    const abs = Math.abs(v).toLocaleString('zh-CN', {minimumFractionDigits: 2, maximumFractionDigits: 2})
    if (v > 0 && forceSign) return `+¥${abs}`
    if (v < 0) return `-¥${abs}`
    return `¥${abs}`
}

/** 数值符号：正=1 负=-1 零=0，用于着色 */
export function moneyTone(value: number): 1 | -1 | 0 {
    const v = Number(value) || 0
    if (v > 0) return 1
    if (v < 0) return -1
    return 0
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