// 书签归档插件：后端冷门书签接口 + 经浏览器扩展执行归档的编排。
// 数据查询走后端 action；目录查找 / 创建 / 移动走扩展即时命令（见 utils/extension.ts）。
import {action} from '@/utils/request'
import {resolveErrorMessage} from '@/api/error'
import type {PageResult} from '@/api/types'
import {sendExtensionCommand} from '@/utils/extension'
import type {DataTableApiParams} from '@/components/dataTable/types'

export interface StaleBookmark {
    id: string
    parentId: string
    title: string
    url: string
    dateAdded: number
    lastVisitTime: number
    visitCount: number
    lastUsedAt: number
    lastUsedTime: string
    archiveFolder: string
}

export interface StaleBookmarkApi {
    fetch: (days: number) => (params: DataTableApiParams) => Promise<{rows: StaleBookmark[]; total: number}>
}

/** 冷门书签查询参数（信封 meta）：分页 + 未使用天数 + 设备/搜索 */
interface StaleBookmarkQuery {
    page: number
    page_size: number
    days: number
    device?: string
    search?: string
}

/** 本浏览器设备 id（扩展侧持久生成）；旧版扩展不支持该指令时返回空。 */
let cachedDeviceId: string | null = null

async function getExtensionDeviceId(): Promise<string> {
    if (cachedDeviceId !== null) return cachedDeviceId
    try {
        const res = await sendExtensionCommand<{deviceId: string}>({type: 'bookmarks:deviceId'})
        cachedDeviceId = res?.deviceId || ''
    } catch {
        cachedDeviceId = '' // 旧版扩展：不带 device，由后端按最近同步设备兜底
    }
    return cachedDeviceId
}

export const staleBookmarkApi: StaleBookmarkApi = {
    fetch(days: number) {
        return async (params: DataTableApiParams) => {
            const meta: StaleBookmarkQuery = {
                page: params.page,
                page_size: params.pageSize,
                days,
            }
            const device = await getExtensionDeviceId()
            if (device) meta.device = device
            const search = params.search?.title || params.search?.url
            if (typeof search === 'string' && search) meta.search = search
            const res = await action<PageResult<StaleBookmark>>('proxy', 'bookmarks/stale', {}, meta)
            return {
                rows: res?.list ?? [],
                total: res?.pagination?.total ?? 0,
            }
        }
    },
}

interface BookmarkNode {
    id: string
    title?: string
    url?: string
    children?: BookmarkNode[]
}

/** 递归查找标题匹配的文件夹节点。 */
function findFolder(nodes: BookmarkNode[] | undefined, title: string): BookmarkNode | undefined {
    for (const n of nodes || []) {
        if (!n.url && n.title === title) return n
        const hit = findFolder(n.children, title)
        if (hit) return hit
    }
    return undefined
}

/** 递归按 id 查找节点。getTree 顶层是虚拟根 "0"，书签栏 "1" 在其 children 中。 */
function findNodeById(nodes: BookmarkNode[] | undefined, id: string): BookmarkNode | undefined {
    for (const n of nodes || []) {
        if (n.id === id) return n
        const hit = findNodeById(n.children, id)
        if (hit) return hit
    }
    return undefined
}

/** 只在直接子节点里找同名文件夹，避免误命中更深层目录。 */
function findChildFolder(parent: BookmarkNode | undefined, title: string): BookmarkNode | undefined {
    return (parent?.children || []).find((n) => !n.url && n.title === title)
}

/**
 * 可写父目录：优先书签栏 "1"，其次其他书签 "2"。
 * 绝不返回虚拟根 "0" —— Chrome 禁止在根目录下创建/修改节点。
 */
function resolveWritableParent(tree: BookmarkNode[]): string {
    const bar = findNodeById(tree, '1') || findNodeById(tree, '2')
    if (!bar) throw new Error('未找到书签栏/其他书签目录，无法创建归档目录')
    return bar.id
}

/** 确保归档根目录存在（建在书签栏下），返回其 id。 */
async function ensureRootFolder(tree: BookmarkNode[], title: string): Promise<string> {
    const found = findFolder(tree, title)
    if (found) return found.id
    const created = await sendExtensionCommand<BookmarkNode>({
        type: 'bookmarks:create',
        parentId: resolveWritableParent(tree),
        title,
    })
    return created.id
}

/**
 * 把单条书签归档到「归档/YYYY-MM」。
 * 先确保两级文件夹存在，再移动书签，最后立即把书签树写回后端。
 */
export async function archiveBookmark(row: StaleBookmark, sync = true): Promise<string> {
    const tree = await sendExtensionCommand<BookmarkNode[]>({type: 'bookmarks:getTree'})
    const parts = (row.archiveFolder || '归档').split('/').filter(Boolean)
    const rootTitle = parts[0] || '归档'
    const monthTitle = parts.slice(1).join('/') || '未分类'

    const rootId = await ensureRootFolder(tree, rootTitle)
    // 重新取树：新建根目录后本地 tree 里还没有它，月份目录需在新的树中查找。
    const freshTree = await sendExtensionCommand<BookmarkNode[]>({type: 'bookmarks:getTree'})
    const rootNode = findFolder(freshTree, rootTitle)
    let monthNode = findChildFolder(rootNode, monthTitle)
    if (!monthNode) {
        monthNode = await sendExtensionCommand<BookmarkNode>({
            type: 'bookmarks:create',
            parentId: rootId,
            title: monthTitle,
        })
    }

    await sendExtensionCommand({
        type: 'bookmarks:move',
        nodeId: row.id,
        parentId: monthNode.id,
    })
    // 同步写库，使该书签立即从「冷门列表」中消失（后端会排除归档树内节点）。
    if (sync) await syncBookmarks()
    return `${rootTitle}/${monthTitle}`
}

/** 把浏览器书签树立即写回后端；批量归档时只需在末尾调用一次。 */
export async function syncBookmarks(): Promise<void> {
    await sendExtensionCommand({type: 'bookmarks:sync'})
}

export interface EmptyFolderOption {
    id: string
    /** 带层级缩进的可读名称，供下拉展示 */
    label: string
    /** 子树内节点总数（仅含空子文件夹），提示用 */
    childCount: number
}

// Chrome 内置且不可删除的文件夹：虚拟根 "0"、书签栏 "1"、其他书签 "2"、移动书签 "3"。
const BUILTIN_FOLDER_IDS = new Set(['0', '1', '2', '3'])

/** 子树内是否含有任意书签（url 节点）。 */
function containsBookmark(node: BookmarkNode): boolean {
    if (node.url) return true
    return (node.children || []).some(containsBookmark)
}

/**
 * 找出「空文件夹」：子树内不含任何书签的文件夹。
 * 只返回最上层的空文件夹——其下的空子文件夹会随 removeTree 一并删除，避免重复。
 * 内置文件夹不删除，但仍会继续检查其内部。
 */
export async function listEmptyFolders(): Promise<EmptyFolderOption[]> {
    const tree = await sendExtensionCommand<BookmarkNode[]>({type: 'bookmarks:getTree'})
    const options: EmptyFolderOption[] = []
    const walk = (nodes: BookmarkNode[] | undefined, depth: number) => {
        for (const n of nodes || []) {
            if (n.url) continue
            const builtin = BUILTIN_FOLDER_IDS.has(n.id)
            if (!builtin && !containsBookmark(n)) {
                const countNodes = (x: BookmarkNode): number =>
                    1 + (x.children || []).reduce((sum, c) => sum + countNodes(c), 0)
                options.push({
                    id: n.id,
                    label: `${'　'.repeat(depth)}${n.title || '(未命名文件夹)'}`,
                    childCount: countNodes(n) - 1,
                })
                continue // 不深入：空子文件夹会随父文件夹一起被删除
            }
            walk(n.children, depth + 1)
        }
    }
    walk(tree, 0)
    return options
}

/** 删除选中的空文件夹（removeTree）；返回成功删除的数量。 */
export async function deleteEmptyFolders(ids: string[]): Promise<number> {
    if (!ids.length) return 0
    let removed = 0
    const failed: string[] = []
    for (const id of ids) {
        if (BUILTIN_FOLDER_IDS.has(id)) {
            failed.push(`${id}: 内置文件夹不可删除`)
            continue
        }
        try {
            await sendExtensionCommand({type: 'bookmarks:remove', nodeId: id, isFolder: true})
            removed++
        } catch (e: unknown) {
            failed.push(`${id}: ${resolveErrorMessage(e, String(e))}`)
        }
    }
    await syncBookmarks()
    if (failed.length) {
        throw new Error(`${removed} 个已删除，${failed.length} 个失败：${failed[0]}`)
    }
    return removed
}

/** 测试扩展连通性：取书签树并返回节点数。 */
export async function testExtensionConnection(): Promise<number> {
    const tree = await sendExtensionCommand<BookmarkNode[]>({type: 'bookmarks:getTree'})
    let count = 0
    const walk = (nodes: BookmarkNode[] | undefined) => {
        for (const n of nodes || []) {
            count++
            walk(n.children)
        }
    }
    walk(tree)
    return count
}
