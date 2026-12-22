// 数据库监控（dbMonitor）的接口门户：本文件集中承载该资源的「接口契约」。
// 视图只从这里导入类型与 api 函数，搜索本业务接口一键定位（与标准参考表 baseline 一致）。
// 接口重构后统一走 action()（POST + Action，/api/v1/db-monitors/*）。
import {action} from '@/utils/request'
import type {PageResult} from '@/api/types'

export interface DbOverview {
    dbType: string
    version: string
    totalBytes: number
    tableCount: number
    totalRows: number
    sizeSupported: boolean
}

export interface TableStat {
    name: string
    rows: number
    rowsEstimated: boolean
    tableBytes: number
    indexBytes: number
    totalBytes: number
    indexCount: number
    sizeSupported: boolean
    seqScan?: number | null
    idxScan?: number | null
    lastVacuum?: string | null
    lastAnalyze?: string | null
}

export interface ColumnInfo {
    name: string
    type: string
    nullable: boolean
    isPk: boolean
    default?: string | null
}

export interface IndexInfo {
    name: string
    unique: boolean
    columns: string
}

export interface TableDetail extends TableStat {
    columns: ColumnInfo[]
    indexes: IndexInfo[]
}

export function getDbOverview(): Promise<DbOverview> {
    return action<DbOverview>('db-monitors', 'overview')
}

/** 表列表查询参数（后端 listTables 以 query 读取：page / page_size / sort / order / name） */
export interface TableQueryParams {
    page?: number
    page_size?: number
    sort?: string
    order?: 'asc' | 'desc'
    name?: string
}

// 分页列表（真实分页接口）：透传 page/page_size/sort/order/name，响应为统一信封的 data { list, pagination }。
export function getTables(params?: TableQueryParams): Promise<PageResult<TableStat>> {
    return action<PageResult<TableStat>>('db-monitors', 'listTables', {}, params)
}

export function getTableDetail(name: string): Promise<TableDetail> {
    return action<TableDetail>('db-monitors', 'getTable', {name})
}
