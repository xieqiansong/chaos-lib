// shareddata 前端插件：接口契约层。
// 与后端 internal/platform/shareddata/handler.go 严格对应（4 个业务接口）。
// 不走 CRUD 框架（后端未注册 RegisterActions），api 对象由本文件手动封装，
// 但保持与 useRestApi 兼容的 fetch 签名，DataTable 可直接消费。
import {action} from '@/utils/request'
import type {DataTableApiParams} from '@/components/dataTable/types'

// ---------- 类型 ----------

export interface SharedMessageDTO {
    ID: number
    MsgID: string
    NodeID: string
    Topic: string
    Payload: string
    Provider: string
    Count: number
    IsSelf: boolean
    CreatedAt: string
    UpdatedAt: string
}

export interface ProviderStatus {
    enabled: boolean
    connected: boolean
    encrypt: boolean
    last_error?: string
    node_id: string
    detail?: string
}

export interface ShareddataStatus {
    enabled: boolean
    node_id: string
    providers: Record<string, ProviderStatus>
}

// ---------- API 对象 ----------

export interface ShareddataApi {
    /** DataTable 消费：包装 listLatest 为标准 {rows, total} */
    fetch: (params: DataTableApiParams) => Promise<{rows: SharedMessageDTO[]; total: number}>
    /** 出站广播：POST /api/v1/shareddata/broadcast */
    broadcast: (topic: string, payload: string) => Promise<SharedMessageDTO>
    /** 每个 Topic 最新一条：POST /api/v1/shareddata/listLatest */
    listLatest: (prefix?: string) => Promise<SharedMessageDTO[]>
    /** 集群状态：POST /api/v1/shareddata/status（可选传入 AbortSignal 以便轮询/卸载时取消） */
    status: (signal?: AbortSignal) => Promise<ShareddataStatus>
    /** 按 Topic 软删：POST /api/v1/shareddata/deleteTopic */
    deleteTopic: (topic: string) => Promise<{Topic: string; Deleted: number}>
}

const MODULE = 'shareddata'

export const shareddataApi: ShareddataApi = {
    async fetch(_params: DataTableApiParams) {
        const rows = await shareddataApi.listLatest()
        return {rows, total: rows.length}
    },

    broadcast(topic: string, payload: string) {
        return action<SharedMessageDTO>(MODULE, 'broadcast', {Topic: topic, Payload: payload})
    },

    listLatest(prefix?: string) {
        return action<SharedMessageDTO[]>(MODULE, 'listLatest', {Prefix: prefix ?? ''})
    },

    status(signal?: AbortSignal) {
        return action<ShareddataStatus>(MODULE, 'status', {}, undefined, signal ? {signal} : undefined)
    },

    deleteTopic(topic: string) {
        return action<{Topic: string; Deleted: number}>(MODULE, 'deleteTopic', {Topic: topic})
    },
}
