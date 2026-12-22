// SDK 版本与来源管理接口门户：本文件集中承载该资源的「接口契约」。
// 后端对应 internal/domain/sdk（POST /api/v1/sdks/*）。
import {action} from '@/utils/request'

export interface SdkInfo {
    CurrentVersion: string
    VersionList: string[]
}

export interface SdkSourceItem {
    kind: 'repo' | 'single'
    root: string
}

export interface SdkSource {
    ID: number
    Name: string
    Sources: SdkSourceItem[]
    Current: string
    Enabled: boolean
    Note: string
    IsDeleted: boolean
}

export interface CreateSdkSourcePayload {
    Name: string
    Sources: SdkSourceItem[]
    Enabled?: boolean
    Note?: string
}

export interface UpdateSdkSourcePayload {
    Sources?: SdkSourceItem[]
    Current?: string
    Enabled?: boolean
    Note?: string
}

export function getSdkVersions(): Promise<Record<string, SdkInfo>> {
    return action<Record<string, SdkInfo>>('sdks', 'list')
}

/** 切换某类型 SDK 版本；后端成功返回 data=null */
export function updateSdkVersion(type: string, version: string): Promise<void> {
    return action<void>('sdks', 'switch', {type, version})
}

export function getSdkDefs(): Promise<SdkSource[]> {
    return action<SdkSource[]>('sdks', 'listSources')
}

export function createSdkDef(payload: CreateSdkSourcePayload): Promise<SdkSource> {
    return action<SdkSource>('sdks', 'createSource', payload)
}

/** 后端 updateSource 接收 { name, SourcePatch }（SourcePatch 字段无 json tag，沿用 PascalCase） */
export function updateSdkDef(name: string, payload: UpdateSdkSourcePayload): Promise<SdkSource> {
    return action<SdkSource>('sdks', 'updateSource', {name, SourcePatch: payload})
}

export function deleteSdkDef(name: string): Promise<void> {
    return action<void>('sdks', 'deleteSource', {name})
}