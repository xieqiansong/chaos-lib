// 项目列表查询拼装（纯函数，便于单测）。
import type {DataTableApiParams} from '@/components/dataTable/types'
import {toSnake} from '@/composables/useRestApi'
import type {ProjectQuery} from './api'

/** 把 DataTable 分页参数 + 当前选中项目组 + 搜索条件拼成后端 projects/list 的 meta。 */
export function buildProjectQuery(params: DataTableApiParams, groupId: number): ProjectQuery {
    const query: ProjectQuery = {
        page: params.page,
        pageSize: params.pageSize,
        groupId,
    }
    for (const [k, v] of Object.entries(params.search ?? {})) {
        if (v !== '' && v != null) query[toSnake(k)] = v
    }
    return query
}