// 项目（project）的接口门户：本文件集中承载该资源的「接口契约」。
// 视图只从这里导入类型与 api 对象，搜索该业务时一键定位。
// 标准 CRUD 由通用 useRestApi 提供；列表查询 / 移动 / 访问 / 认领（创建）属基线之外的扩展能力，本文件自行追加。
import {action} from '@/utils/request'
import {useRestApi} from '@/composables/useRestApi'

export interface Project {
    ID: number
    GroupID: number
    Name: string
    AbsolutePath: string
    RelativePath: string
    GitURL: string | null
    Remark: string | null
    LastAccessedAt: string | null
    CreatedAt: string
    /** 列表派生：已认领 / 未认领（磁盘未入库目录） */
    Claimed?: boolean
}

/** 项目列表查询（信封 meta）：分页 + 所属组 + 搜索字段（snake_case） */
export interface ProjectQuery {
    page: number
    pageSize: number
    groupId: number
    [key: string]: unknown
}

/** 后端列表响应兼容多种历史形状（list / items / rows，pagination.total / total） */
export interface ProjectListResult {
    list?: Project[]
    items?: Project[]
    rows?: Project[]
    pagination?: { total?: number }
    total?: number
}

const rest = useRestApi<Project>('projects')

export const projectApi = {
    ...rest,
    // 列表（合并已认领 + 磁盘未认领）：对应后端 POST /api/v1/projects/list
    listProjects: (query: ProjectQuery): Promise<ProjectListResult> =>
        action<ProjectListResult>('projects', 'list', {}, query),
    // 移动：同卷 rename / 跨卷 copy（对应后端 POST /api/v1/projects/move）
    move: (id: number, TargetGroupID: number, TargetRelativePath?: string): Promise<void> =>
        action<void>('projects', 'move', {id, TargetGroupID, TargetRelativePath}),
    // 访问：记录访问时间（对应后端 POST /api/v1/projects/access）
    access: (id: number): Promise<void> => action<void>('projects', 'access', {id}),
    // 认领：把磁盘未入库目录登记为项目（即带绝对路径的创建）
    claim: (item: Pick<Project, 'GroupID' | 'Name' | 'AbsolutePath' | 'RelativePath'>) =>
        rest.create(item),
}