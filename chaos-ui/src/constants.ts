// 跨视图共享的常量：单一可信源，任何文案/取值调整只需改这里。
// 任务类型 / 工作流 / 优先级等映射已改由 taskflow 后端类型元数据下发（见 plugins/taskflow/useTypes.ts）。

/**
 * FSRS 评分四档。
 * - label：标准 FSRS 术语，亦为后端 rating 取值（1=Again 2=Hard 3=Good 4=Easy）
 * - desc：中文释义，供按钮/选项展示
 * - type：Element Plus 语义色，供按钮使用
 */
export const FSRS_RATING_OPTIONS = [
  { value: 1, label: 'Again', desc: '完全想不起来 / 忘记了', type: 'danger' },
  { value: 2, label: 'Hard', desc: '记得但很吃力', type: 'warning' },
  { value: 3, label: 'Good', desc: '正常记得', type: 'primary' },
  { value: 4, label: 'Easy', desc: '太简单 / 毫不费力', type: 'success' },
] as const

/** 复习评分弹窗统一说明 */
export const FSRS_RATING_TIP =
  '阅读场景：提示下次重读的紧迫度。Easy→已烂熟，Good→按节奏，Hard→值得回顾，Again→完全没印象。不影响学习难度，只影响下次出现时间。'