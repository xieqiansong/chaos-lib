// 统计图表通用工具：主题取色 + 数值封顶（避免极端值压扁坐标轴）

export const MAX_VISUAL = 99

export type CappedItem = { visual: number; raw: number }

function cssVar(name: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim()
}

/** 从当前主题读取图表用色，随主题切换实时取色，避免游离硬编码 */
export function themeColors() {
  return {
    accent: cssVar('--accent'),
    red: cssVar('--term-red'),
    amber: cssVar('--term-amber'),
    areaTop: cssVar('--term-area-top'),
    areaBottom: cssVar('--term-area-bottom'),
    text: cssVar('--el-text-color-secondary'),
    grid: cssVar('--el-border-color-lighter'),
    tooltipBg: cssVar('--el-bg-color-overlay'),
    tooltipBorder: cssVar('--el-border-color'),
    tooltipText: cssVar('--el-text-color-primary'),
  }
}

/** 本地时区的 yyyy-MM-dd（避免 toISOString 在 UTC+8 凌晨跨天偏差） */
export function localDateKey(d: Date = new Date()): string {
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

export function capValues(counts: number[]): CappedItem[] {
  return counts.map(c => ({visual: Math.min(c, MAX_VISUAL), raw: c}))
}

export function capYAxis(textColor?: string) {
  return {
    max: MAX_VISUAL,
    axisLabel: {
      color: textColor,
      formatter: (v: number) => (v >= MAX_VISUAL ? `${MAX_VISUAL}+` : v),
    },
  }
}

export interface TooltipParam {
  dataIndex: number
  name?: string
  marker?: string
  value?: unknown
}

export interface LabelParam {
  dataIndex: number
}

export function capTooltip(prefix: string, capped: CappedItem[]) {
  return (params: TooltipParam[]) => {
    const d = params[0]
    const item = capped[d.dataIndex]
    const extra = item && item.raw > MAX_VISUAL ? `（实际: ${item.raw}）` : ''
    return `${d.name}<br/>${d.marker} ${prefix}: ${d.value}${extra}`
  }
}
