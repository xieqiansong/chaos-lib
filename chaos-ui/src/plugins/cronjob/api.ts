// 定时任务（cronJob）的接口门户：本文件集中承载该资源的「接口契约」。
// 视图只从这里导入类型与 api 对象，搜索该业务时一键定位（与标准数据 baseline 一致）。
// 标准 CRUD（fetch/create/update/remove）已统一走 action()（见 useRestApi）；
// 自定义动作（status/run/runs/preview）亦迁移为 POST + Action，对应后端 /api/v1/cron-jobs/*。
import {action} from '@/utils/request'
import {useRestApi} from '@/composables/useRestApi'
import type {PageResult} from '@/api/types'

export interface CronJob {
    ID: number
    Name: string
    CronExpr: string
    ActionType: string
    ActionConfig: string
    Enabled: boolean
    TimeoutSec: number
    LastRunAt: string | null
    LastStatus: string
    // 派生字段：由后端按 cron 表达式实时计算，不落库
    NextRun: string | null
    CreatedAt: string
    UpdatedAt: string
}

export interface CronJobRun {
    ID: number
    JobID: number
    StartedAt: string
    FinishedAt: string | null
    Success: boolean
    Output: string
    Error: string
}

// 内置任务：由插件在代码中声明，不落 cron_jobs 表，因此只读（无增删改/启停）。
export interface BuiltinTask {
    Name: string
    Cron: string
    Running: boolean
    LastRunAt: string | null
    LastDurationMs: number
    LastStatus: string
    LastError: string
    NextRun: string | null
}

export interface CronRunsParams {
    page?: number
    page_size?: number
}

export interface CronPreviewResult {
    valid: boolean
    error?: string
    nextRuns: string[]
}

const rest = useRestApi<CronJob>('cron-jobs')

export const cronJobApi = {
    ...rest,
    // 自定义接口：启停（对应后端 POST /api/v1/cron-jobs/status，toggle 成功返回更新后的行）
    setStatus: (id: number, status: boolean) => action<CronJob>('cron-jobs', 'status', {id, status}),
    // 立即执行一次，返回本次运行记录
    run: (id: number): Promise<CronJobRun> => action<CronJobRun>('cron-jobs', 'run', {id}),
    // 运行历史（分页）：响应为统一信封的 data，即 { list, pagination }
    runs: (id: number, params?: CronRunsParams): Promise<PageResult<CronJobRun>> =>
        action<PageResult<CronJobRun>>('cron-jobs', 'runs', {id}, params),
    // cron 表达式校验 + 未来若干次触发时间预览
    preview: (cronExpr: string, count = 5): Promise<CronPreviewResult> =>
        action<CronPreviewResult>('cron-jobs', 'preview', {cronExpr, count}),
    // 插件内置任务状态（只读）
    builtinList: (): Promise<BuiltinTask[]> => action<BuiltinTask[]>('cron-jobs', 'builtinList'),
}
