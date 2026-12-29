// 任务计划（taskplan）接口门户：集中承载类型与请求函数。
// 后端对应 internal/domain/taskplan（POST /api/v1/task-plans/*）。
// 树 / 单条 / 待办列表字段为 PascalCase（后端模型无 json tag）；create 响应与统计为 camelCase。
import {action} from '@/utils/request'
import type {PageResult} from '@/api/types'

export interface TaskPlan {
    ID: number
    ParentID: number | null
    Name: string
    Status: string
    PlanType: string
    Domain?: string
    WorkflowState?: string | null
    PriorityLevel?: string | null
    DueAt?: string | null
    Mastery?: number | null
    /** GET 返回原始 JSON 字符串；pending 返回已解析对象 */
    Meta?: string | TaskPlanMeta | null
    CronExpr: string | null
    StartedAt?: string | null
    IntervalDays?: number | null
    IntervalHour?: number | null
    IntervalMinute?: number | null
    Remark: string | null
    Link: string | null
    OrderNum: number | null
    Priority: number | null
    CreatedAt: string
    UpdatedAt: string
    IsSuspended: boolean
    ContentSize?: number | null
}

/** 分域扩展属性（公开库只放脱敏摘要与相对引用） */
export interface TaskPlanMeta {
    sourceType?: string
    nextAction?: string
    blocker?: string
    workload?: string
    archiveRef?: string
    proposedAt?: string
    boardNote?: string
    dueText?: string
    topic?: string
    questionRef?: string
    answerRef?: string
    analysisRef?: string
    masteryNote?: string
    reviewIntervalsDays?: number[]
    confirmedAt?: string | null
}

export interface TaskPlanTree extends TaskPlan {
    Children?: TaskPlanTree[]
    hasChildren?: boolean
    HasLink?: boolean
}

export interface CreateTaskPlanPayload {
    Name: string
    PlanType: string
    Domain?: string
    WorkflowState?: string
    PriorityLevel?: string
    DueAt?: string
    Meta?: TaskPlanMeta
    ParentId?: number
    CronExpr?: string
    StartedAt?: string
    IntervalDays?: number
    IntervalHour?: number
    IntervalMinute?: number
    Remark?: string
    Link?: string
    OrderNum?: number
    Priority?: number
}

export interface UpdateTaskPlanPayload {
    id: number
    Name: string
    PlanType: string
    Domain?: string
    WorkflowState?: string
    PriorityLevel?: string
    DueAt?: string
    Meta?: TaskPlanMeta
    CronExpr?: string
    StartedAt?: string
    IntervalDays?: number
    IntervalHour?: number
    IntervalMinute?: number
    Remark?: string
    Link?: string
    ParentId?: number
    OrderNum?: number
    Priority?: number
}

/** create 响应（PlanResponse，camelCase tag） */
export interface TaskPlanCreateResult {
    id: number
    parentId: number | null
    name: string
    status: string
    planType: string
    domain?: string
    workflowState?: string | null
    priorityLevel?: string | null
    dueAt?: string | null
    mastery?: number | null
    meta?: TaskPlanMeta | null
}

/** start 响应（PlanStateResponse） */
export interface TaskPlanStateResult {
    id: number
    name: string
    status: string
    planType: string
    domain?: string
    workflowState?: string | null
    updatedAt: string
}

export interface TaskPlanDeleteResult {
    message: string
    cascade: boolean
    deletedPlanCount?: number
}

export interface TaskPlanRaw {
    rawLink: string
    content: string
}

export interface PendingTask {
    ID: number
    PlanID: number
    Status: string
    Domain?: string
    WorkflowState?: string | null
    PriorityLevel?: string | null
    DueAt?: string | null
    Mastery?: number | null
    Meta?: TaskPlanMeta | null
    StartedAt: string | null
    CompletedAt: string | null
    Deadline: string | null
    Remark: string | null
    Link: string | null
    RawLink: string | null
    ContentSize: number
    CreatedAt: string
    PlanName: string
    PlanType: string
    FsrsReps: number
    FsrsLastReview: string | null
    IsOverdue: boolean
}

/** 待办列表查询参数（后端 GetPendingTasks 以 query 读取；page_size 直接传 snake_case） */
export interface PendingTaskQuery {
    early: number
    page: number
    page_size: number
    name?: string
    planId?: number
    lastReviewDaysAgo?: number
    domain?: string
    workflowState?: string
    priorityLevel?: string
    masteryMin?: number
    masteryMax?: number
    sort?: string
    order?: 'asc' | 'desc'
}

export interface BatchPostponeItemResult {
    id: number
    status: string
    reason?: string
}

export interface BatchPostponeResult {
    postponed: number
    skipped: number
    results: BatchPostponeItemResult[]
}

/** 任务完成 / 取消等返回的 TaskView（map[string]interface{}） */
export type TaskView = Record<string, unknown>

// ---------- 任务计划 ----------

export async function getTaskPlanTree(search?: string): Promise<TaskPlanTree[]> {
    const res = await action<TaskPlanTree[]>(
        'task-plans', 'tree', {}, search ? {search} : undefined,
    )
    return Array.isArray(res) ? res : []
}

export function getTaskPlan(id: number): Promise<TaskPlan> {
    return action<TaskPlan>('task-plans', 'get', {id})
}

export function createTaskPlan(payload: CreateTaskPlanPayload): Promise<TaskPlanCreateResult> {
    return action<TaskPlanCreateResult>('task-plans', 'create', payload)
}

export function updateTaskPlan(payload: UpdateTaskPlanPayload): Promise<TaskPlan> {
    return action<TaskPlan>('task-plans', 'update', payload)
}

export function setTaskPlanPriority(id: number, priority: number): Promise<void> {
    return action<void>('task-plans', 'setPriority', {id, priority})
}

/** 批量设置：递归应用到该计划及全部后代，类型与优先级可任选其一或同时设置 */
export interface BatchUpdateTaskPlanPayload {
    id: number
    PlanType?: string
    Priority?: number
}

export function batchUpdateTaskPlan(payload: BatchUpdateTaskPlanPayload): Promise<void> {
    return action<void>('task-plans', 'batchUpdate', payload)
}

export function startTaskPlan(id: number): Promise<TaskPlanStateResult> {
    return action<TaskPlanStateResult>('task-plans', 'start', {id})
}

export function completeTaskPlan(id: number): Promise<TaskPlan> {
    return action<TaskPlan>('task-plans', 'complete', {id})
}

export function archiveTaskPlan(id: number): Promise<TaskPlan> {
    return action<TaskPlan>('task-plans', 'archive', {id})
}

export function suspendTaskPlan(id: number): Promise<void> {
    return action<void>('task-plans', 'suspend', {id})
}

export function resumeTaskPlan(id: number): Promise<void> {
    return action<void>('task-plans', 'resume', {id})
}

export function deleteTaskPlan(id: number): Promise<TaskPlanDeleteResult> {
    return action<TaskPlanDeleteResult>('task-plans', 'delete', {id})
}

export function getTaskPlanRaw(id: number): Promise<TaskPlanRaw> {
    return action<TaskPlanRaw>('task-plans', 'getRaw', {id})
}

// ---------- 待办任务 ----------

export function listPendingTasks(query: PendingTaskQuery): Promise<PageResult<PendingTask>> {
    return action<PageResult<PendingTask>>('task-plans', 'tasks/pending', {}, query)
}

export function completePendingTask(id: number, rating?: number): Promise<TaskView> {
    const data: {id: number; rating?: number} = {id}
    if (rating !== undefined) data.rating = rating
    return action<TaskView>('task-plans', 'tasks/complete', data)
}

export function cancelPendingTask(id: number): Promise<TaskView> {
    return action<TaskView>('task-plans', 'tasks/cancel', {id})
}

export function postponePendingTask(id: number, days: number): Promise<void> {
    return action<void>('task-plans', 'tasks/postpone', {id, days})
}

export function batchPostponeTasks(ids: number[], days: number): Promise<BatchPostponeResult> {
    return action<BatchPostponeResult>('task-plans', 'tasks/batchPostpone', {ids, days})
}

// ---------- 复习 / AI 评分 ----------

export interface ReviewPoint {
    text: string
    kind?: string
    weight: number
    covered: boolean
    reason: string
    hasError?: boolean
}

export interface ReviewScoreDims {
    structure: number
    accuracy: number
    depth: number
    weight: number
}

export interface ReviewCacheUsage {
    promptTokens: number
    hitTokens: number
    missTokens: number
    hitRate: number
}

/** ai/reviewScore 返回（ReviewScore，camelCase tag） */
export interface ReviewScoreResult {
    points: ReviewPoint[]
    coverage: number
    weightedCoverage?: number
    suggestedRating: number
    overallReason?: string
    dimensions?: ReviewScoreDims
    cache?: ReviewCacheUsage
}

export interface AiReviewScorePayload {
    question: string
    original: string
    answer: string
    planId?: number
}

/** 提交复习结果（ReviewResponse，camelCase tag） */
export interface TaskPlanReviewResult {
    planId: number
    name: string
    fsrsState: number
    fsrsStability: number
    fsrsDifficulty: number
    fsrsReps: number
    fsrsLapses: number
    nextReviewAt?: string
}

export interface LearningMasteryPayload {
    id: number
    mastery: number
    analysisRef?: string
    reason?: string
    /** 必须经人工确认后才为 true */
    confirm: boolean
}

export interface LearningMasteryResult {
    planId: number
    mastery: number
    analysisRef?: string
    reason?: string
    confirmedAt: string
}

export interface SubmitReviewPayload {
    id: number
    rating: number
    answer: string
    ai: ReviewScoreResult | null
}

export function reviewScore(payload: AiReviewScorePayload): Promise<ReviewScoreResult> {
    return action<ReviewScoreResult>('task-plans', 'ai/reviewScore', payload)
}

export function submitReview(payload: SubmitReviewPayload): Promise<TaskPlanReviewResult> {
    return action<TaskPlanReviewResult>('task-plans', 'review', payload)
}

/** 学习域掌握度更新：必须人工确认并提供依据（analysisRef 或 reason） */
export function updateLearningMastery(payload: LearningMasteryPayload): Promise<LearningMasteryResult> {
    return action<LearningMasteryResult>('task-plans', 'updateMastery', payload)
}
