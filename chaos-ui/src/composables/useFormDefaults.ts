// 表单字段默认值：根据 FormField 类型推导新建时的初始值，供 DataTable 初始化 form。
// 逻辑与 DataFormDialog 的字段类型契约保持一致（switch→true、number→0、datetime→null、其余→''）。
import type {FormField} from '@/components/dataTable/types'

export function defaultFieldValue(field: FormField): unknown {
  if (field.defaultValue !== undefined) return field.defaultValue
  if (field.type === 'switch') return true
  if (field.type === 'number') return 0
  if (field.type === 'datetime') return null
  return ''
}

/** 按字段配置生成一份新建表单的初始值集合（DataTable 内置弹窗与页面自定义弹窗共用） */
export function defaultForm(fields: FormField[]): Record<string, unknown> {
  const f: Record<string, unknown> = {}
  for (const field of fields) {
    f[field.field] = defaultFieldValue(field)
  }
  return f
}

/**
 * 提交前校验表单字段：必填（空串 / null / undefined 视为未填，0 合法）→ 自定义 validate。
 * 返回第一条错误文案；全部通过返回 null。
 */
export function validateFormFields(
    fields: FormField[],
    form: Record<string, unknown>,
): string | null {
    for (const field of fields) {
        const value = form[field.field]
        if (field.required && (value === '' || value === null || value === undefined)) {
            return `${field.title}不能为空`
        }
        if (field.validate) {
            const msg = field.validate(value)
            if (msg) return msg
        }
    }
    return null
}