// taskflow 接口门户：新任务管理模块（项目 / 任务 / 排期 / 实例 / 记忆卡 / 事件）。
// 后端对应 internal/domain/taskflow（POST /api/v1/taskflow/*）。
// 本模块 DTO 统一 camelCase（请求与响应一致），与旧 taskplan 的 PascalCase 混用刻意区分。
import {action} from '@/utils/request'
import type {PageResult} from '@/api/types'

// ---------- 类型元数据（后端注册表下发，前端据此渲染） ----------

export interface WorkflowStateSpec {
    key: string
    label: string
    terminal?: boolean
}

export interface WorkflowSpec {
    initial: string
    states: WorkflowStateSpec[]
    transitions: Record<string, string[]>
}

export interface OutcomeFieldSpec {
    name: string
    type: 'text' | 'rating' | 'ai' | 'bool'
    label: string
    required?: boolean
}

export interface TaskTypeMeta {
    kind: string
    name: string
    description: string
    defaultStrategy: string
    workflow?: WorkflowSpec | null
    outcome: {fields: OutcomeFieldSpec[]}
    completesTask: boolean
}

// ---------- 视图 ----------

export interface ProjectView {
    id: number
    parentId: number | null
    name: string
    orderNum: number
    remark: string
    archived: boolean
    createdAt: string
    updatedAt: string
    children?: ProjectView[]
}

export interface ScheduleView {
    strategy: string
    params: Record<string, unknown>
    lookahead: number
    missPolicy: string
}

export interface CardView {
    reps: number
    lapses: number
    state: number
    stability: number
    difficulty: number
    due?: string | null
    lastReviewAt?: string | null
}

export interface TaskStatsView {
    total: number
    completed: number
    cancelled: number
    skipped: number
    pending: number
    streak: number
    lastCompletedAt?: string | null
}

export interface TaskView {
    id: number
    projectId: number | null
    parentId: number | null
    kind: string
    kindName: string
    title: string
    notes: string
    status: string
    workflowState: string
    priority: string
    dueAt?: string | null
    link: string
    rawLink: string
    contentSize: number
    mastery?: number | null
    meta?: Record<string, unknown> | null
    orderNum: number
    archived: boolean
    createdAt: string
    updatedAt: string
    schedule?: ScheduleView | null
    card?: CardView | null
    stats?: TaskStatsView | null
}

export interface OccurrenceView {
    id: number
    taskId: number
    status: string
    scheduledAt: string
    startedAt?: string | null
    completedAt?: string | null
    deadline?: string | null
    rating?: number | null
    outcome?: Record<string, unknown> | null
    taskTitle?: string
    kind?: string
    taskStatus?: string
    priority?: string
    workflowState?: string
    projectId?: number | null
    projectName?: string
    dueAt?: string | null
    mastery?: number | null
    meta?: Record<string, unknown> | null
    link?: string
    rawLink?: string
    contentSize?: number
    fsrsReps?: number
    fsrsLastReviewAt?: string | null
    isOverdue: boolean
}

export interface CreateTaskResult {
    task: TaskView
    firstOccurrence?: OccurrenceView | null
}

export interface CompleteResult {
    occurrence: OccurrenceView
    nextOccurrence?: OccurrenceView | null
    task: TaskView
}

export interface BatchPostponeResult {
    postponed: number
    skipped: number
    results: {id: number; status: string; reason?: string}[]
}

export interface EventView {
    id: number
    taskId: number
    occurrenceId?: number | null
    type: string
    payload?: Record<string, unknown> | null
    actor?: string
    createdAt: string
}

export interface DailyPoint {
    date: string
    count: number
}

export interface ContributionStats {
    start: string
    end: string
    items: {id: number; name: string; total: number; days: DailyPoint[]}[]
}

export interface TaskRaw {
    rawLink: string
    content: string
}

export interface MasteryResult {
    taskId: number
    mastery: number
    analysisRef?: string
    reason?: string
    confirmedAt: string
}

export interface MigrateReport {
    dryRun: boolean
    projectsCreated: number
    tasksCreated: number
    occurrencesCreated: number
    cardsCreated: number
    skipped: number
    suspended: number
    details?: string[]
}

// AI 评分契约与旧模块同形（ReviewAiPanel 结构兼容）
export interface ReviewPoint {
    text: string
    kind?: string
    weight: number
    covered: boolean
    reason: string
    hasError?: boolean
}

export interface ReviewScoreResult {
    points: ReviewPoint[]
    coverage: number
    weightedCoverage?: number
    suggestedRating: number
    overallReason?: string
    dimensions?: {structure: number; accuracy: number; depth: number; weight: number}
    cache?: {promptTokens: number; hitTokens: number; missTokens: number; hitRate: number}
}

// ---------- 请求 ----------

export interface SchedulePayload {
    strategy?: string
    params?: Record<string, unknown>
    lookahead?: number
    missPolicy?: string
}

export interface CreateTaskPayload {
    projectId?: number | null
    parentId?: number | null
    kind: string
    title: string
    notes?: string
    priority?: string
    dueAt?: string | null
    link?: string
    rawLink?: string
    meta?: Record<string, unknown>
    workflowState?: string
    orderNum?: number
    schedule?: SchedulePayload
    scheduledAt?: string | null
    startNow?: boolean
}

export interface UpdateTaskPayload {
    title?: string
    notes?: string
    priority?: string
    dueAt?: string | null
    link?: string
    rawLink?: string
    meta?: Record<string, unknown>
    orderNum?: number
    projectId?: number | null
    parentId?: number | null
    contentSize?: number
    schedule?: SchedulePayload
}

export interface TaskQuery {
    projectId?: number
    kind?: string
    status?: string
    workflowState?: string
    priority?: string
    title?: string
    parentId?: number
    topLevel?: number
    archived?: boolean
}

export interface OccurrenceQuery {
    page?: number
    page_size?: number
    early?: number
    taskId?: number
    projectId?: number
    kind?: string
    priority?: string
    workflowState?: string
    title?: string
    overdue?: number
    sort?: string
    order?: 'asc' | 'desc'
}

const M = 'taskflow'

export const taskflowApi = {
    types: () => action<TaskTypeMeta[]>(M, 'types/list'),

    projects: {
        list: () => action<ProjectView[]>(M, 'projects/list'),
        tree: () => action<ProjectView[]>(M, 'projects/tree'),
        create: (data: {name: string; parentId?: number | null; remark?: string; orderNum?: number}): Promise<ProjectView> =>
            action<ProjectView>(M, 'projects/create', data),
        update: (id: number, data: {name?: string; parentId?: number | null; remark?: string; orderNum?: number; archived?: boolean}): Promise<ProjectView> =>
            action<ProjectView>(M, 'projects/update', {id, ...data}),
        remove: (id: number): Promise<void> => action<void>(M, 'projects/delete', {id}),
    },

    tasks: {
        list: (query: TaskQuery = {}): Promise<TaskView[]> => action<TaskView[]>(M, 'tasks/list', {}, query),
        get: (id: number): Promise<TaskView> => action<TaskView>(M, 'tasks/get', {id}),
        create: (data: CreateTaskPayload): Promise<CreateTaskResult> => action<CreateTaskResult>(M, 'tasks/create', data),
        update: (id: number, data: UpdateTaskPayload): Promise<TaskView> => action<TaskView>(M, 'tasks/update', {id, ...data}),
        remove: (id: number, cascade = false): Promise<void> => action<void>(M, 'tasks/delete', {id}, {cascade}),
        transition: (id: number, to: string): Promise<TaskView> => action<TaskView>(M, 'tasks/transition', {id, to}),
        start: (id: number): Promise<TaskView> => action<TaskView>(M, 'tasks/start', {id}),
        pause: (id: number): Promise<TaskView> => action<TaskView>(M, 'tasks/pause', {id}),
        resume: (id: number): Promise<TaskView> => action<TaskView>(M, 'tasks/resume', {id}),
        complete: (id: number): Promise<TaskView> => action<TaskView>(M, 'tasks/complete', {id}),
        cancel: (id: number): Promise<TaskView> => action<TaskView>(M, 'tasks/cancel', {id}),
        archive: (id: number, archived: boolean): Promise<TaskView> => action<TaskView>(M, 'tasks/archive', {id, archived}),
        getRaw: (id: number): Promise<TaskRaw> => action<TaskRaw>(M, 'tasks/getRaw', {id}),
        updateMastery: (data: {id: number; mastery: number; analysisRef?: string; reason?: string; confirm: boolean}): Promise<MasteryResult> =>
            action<MasteryResult>(M, 'tasks/updateMastery', data),
        events: (id: number, limit = 50): Promise<EventView[]> => action<EventView[]>(M, 'tasks/events', {id}, {limit}),
    },

    occurrences: {
        pending: (query: OccurrenceQuery): Promise<PageResult<OccurrenceView>> =>
            action<PageResult<OccurrenceView>>(M, 'occurrences/pending', {}, query),
        upcoming: (query: OccurrenceQuery): Promise<PageResult<OccurrenceView>> =>
            action<PageResult<OccurrenceView>>(M, 'occurrences/upcoming', {}, query),
        list: (taskId: number, limit = 50): Promise<OccurrenceView[]> =>
            action<OccurrenceView[]>(M, 'occurrences/list', {id: taskId}, {limit}),
        start: (id: number): Promise<OccurrenceView> => action<OccurrenceView>(M, 'occurrences/start', {id}),
        complete: (id: number, outcome: Record<string, unknown>): Promise<CompleteResult> =>
            action<CompleteResult>(M, 'occurrences/complete', {id, outcome}),
        postpone: (id: number, days: number): Promise<void> => action<void>(M, 'occurrences/postpone', {id, days}),
        batchPostpone: (ids: number[], days: number): Promise<BatchPostponeResult> =>
            action<BatchPostponeResult>(M, 'occurrences/batchPostpone', {ids, days}),
        cancel: (id: number): Promise<OccurrenceView> => action<OccurrenceView>(M, 'occurrences/cancel', {id}),
        skip: (id: number): Promise<OccurrenceView> => action<OccurrenceView>(M, 'occurrences/skip', {id}),
    },

    stats: {
        daily: (days = 45): Promise<DailyPoint[]> => action<DailyPoint[]>(M, 'stats/daily', {}, {days}),
        active: (start: string, end: string): Promise<DailyPoint[]> => action<DailyPoint[]>(M, 'stats/active', {}, {start, end}),
        contribution: (params: {projectId?: number; taskId?: number; days?: number} = {}): Promise<ContributionStats> =>
            action<ContributionStats>(M, 'stats/contribution', {}, params),
    },

    review: {
        score: (data: {question: string; original: string; answer: string; taskId?: number}): Promise<ReviewScoreResult> =>
            action<ReviewScoreResult>(M, 'review/score', data),
    },

    migrate: {
        preview: (params: {domain?: string; rootPlanId?: number} = {}): Promise<MigrateReport> =>
            action<MigrateReport>(M, 'migrate/preview', params),
        run: (params: {domain?: string; rootPlanId?: number; dryRun?: boolean} = {}): Promise<MigrateReport> =>
            action<MigrateReport>(M, 'migrate/run', params),
    },
}