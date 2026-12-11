// 系统配置（sys-configs）接口门户：纯 KV 表，驱动通用 DataTable。
// 敏感字段（is_secret=true）在 GET 时后端返回掩码 ******；
// 更新时若前端提交新值为 ****** 或空串，后端保留原值不覆盖。
import {useRestApi} from '@/composables/useRestApi'
import {action} from '@/utils/request'

export interface SysConfigRow {
  ID: number
  Section: string
  ConfigKey: string
  Value: string
  DataType: string
  IsSecret: boolean
  Description: string
  Remark: string
  CreatedAt: string
  UpdatedAt: string
}

export const DATA_TYPE_OPTIONS = [
  {label: 'string', value: 'string'},
  {label: 'bool', value: 'bool'},
  {label: 'int', value: 'int'},
  {label: 'json', value: 'json'},
  {label: 'url', value: 'url'},
] as const

const rest = useRestApi<SysConfigRow>('sys-configs')

export const sysConfigApi = {
  ...rest,

  /** 返回所有不重复的 section 名（给前端做下拉过滤 / Tab） */
  async listSections(): Promise<string[]> {
    return action<string[]>('sys-configs', 'sections', {})
  },
}
