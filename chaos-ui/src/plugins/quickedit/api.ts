// 快速编辑（quickedit）接口门户：集中承载类型与请求函数。
// 后端对应 internal/domain/quickedit（POST /api/v1/quick-edits/*）。
// 字段名按后端 JSON 契约：文件/快照列表为 PascalCase（DTO 无 json tag），内容与保存结果按 tag 为 camelCase。
import {action} from '@/utils/request'
import type {PageResult} from '@/api/types'

export interface QuickEditFile {
    ID: number
    Name: string
    FilePath: string
    Remark: string
    CreatedAt: string
    UpdatedAt: string
    LastSnapshotID: number
    LastSnapshotTime: string
}

export interface QuickEditSnapshot {
    ID: number
    FileID: number
    SizeBytes: number
    CreatedAt: string
}

export interface QuickEditFileDraft {
    Name: string
    FilePath: string
    Remark: string
}

/** GET /quick-edits/getContent 返回（tag 为 camelCase） */
export interface QuickEditContent {
    content: string
    filePath: string
    sizeBytes: number
}

/** 保存 / 回滚共用结果（saveResultToMap） */
export interface QuickEditSaveResult {
    message: string
    data: QuickEditFile | null
    snapshotId: number
    snapshotTime: string
    warnings?: string[]
    /** 仅回滚接口返回 */
    fromSnapshotId?: number
}

/** 登记文件返回（create 专属结构） */
export interface QuickEditCreateResult {
    message: string
    data: QuickEditFile
    firstSnapshotId: number
}

/** getSnapshot 返回 */
export interface QuickEditSnapshotDetail {
    id: number
    fileId: number
    content: string
    sizeBytes: number
    createdAt: string
}

export async function listQuickEditFiles(): Promise<QuickEditFile[]> {
    const res = await action<QuickEditFile[]>('quick-edits', 'list')
    return Array.isArray(res) ? res : []
}

export function createQuickEditFile(draft: QuickEditFileDraft): Promise<QuickEditCreateResult> {
    // 后端 create 的 JSON tag 为 name / filePath / remark
    return action<QuickEditCreateResult>('quick-edits', 'create', {
        name: draft.Name,
        filePath: draft.FilePath,
        remark: draft.Remark,
    })
}

export function deleteQuickEditFile(id: number): Promise<void> {
    return action<void>('quick-edits', 'delete', {id})
}

export function getQuickEditContent(id: number): Promise<QuickEditContent> {
    return action<QuickEditContent>('quick-edits', 'getContent', {id})
}

export function updateQuickEditContent(id: number, content: string): Promise<QuickEditSaveResult> {
    return action<QuickEditSaveResult>('quick-edits', 'updateContent', {id, content})
}

export function listQuickEditSnapshots(
    id: number,
    page: number,
    pageSize: number,
): Promise<PageResult<QuickEditSnapshot>> {
    return action<PageResult<QuickEditSnapshot>>(
        'quick-edits', 'listSnapshots', {id}, {page, pageSize},
    )
}

export function getQuickEditSnapshot(fileId: number, snapshotId: number): Promise<QuickEditSnapshotDetail> {
    return action<QuickEditSnapshotDetail>('quick-edits', 'getSnapshot', {fileId, snapshotId})
}

export function restoreQuickEditSnapshot(fileId: number, snapshotId: number): Promise<QuickEditSaveResult> {
    return action<QuickEditSaveResult>('quick-edits', 'restore', {fileId, snapshotId})
}