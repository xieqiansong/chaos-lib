package taskplan

import (
	"errors"
	"time"

	"gorm.io/plugin/soft_delete"
)

var (
	ErrPlanNotFound = errors.New("taskplan: 任务计划不存在")
	ErrTaskNotFound = errors.New("taskplan: 任务不存在")
	ErrNoRawLink    = errors.New("taskplan: 该计划没有 raw_link，无法获取原文")

	ErrInvalidState = errors.New("taskplan: 业务前置条件不满足")
)

type InvalidStateError struct{ Msg string }

func (e *InvalidStateError) Error() string { return e.Msg }

func (e *InvalidStateError) Is(target error) bool { return target == ErrInvalidState }

type TaskStatus string

const (
	TaskStatusPending   TaskStatus = "pending"
	TaskStatusActive    TaskStatus = "active"
	TaskStatusDone      TaskStatus = "done"
	TaskStatusCancelled TaskStatus = "cancelled"
)

type Task struct {
	ID            int                   `gorm:"primaryKey"`
	PlanID        int                   ``
	Status        TaskStatus            `gorm:"default:pending"`
	ScheduledDate *time.Time            ``
	StartedAt     *time.Time            ``
	CompletedAt   *time.Time            ``
	Deadline      *time.Time            ``
	Rating        *int                  ``
	Remark        *string               ``
	IsDeleted     soft_delete.DeletedAt `gorm:"softDelete:flag"`
	CreatedAt     time.Time             `gorm:"default:CURRENT_TIMESTAMP"`
	UpdatedAt     time.Time             `gorm:"default:CURRENT_TIMESTAMP"`
}

type PendingTask struct {
	Task
	PlanName       string         ``
	PlanStatus     TaskPlanStatus ``
	PlanType       TaskPlanType   ``
	Domain         TaskPlanDomain ``
	WorkflowState  *string        ``
	PriorityLevel  *string        ``
	DueAt          *time.Time     ``
	Mastery        *int           ``
	Meta           *PlanMeta      ``
	Link           *string        ``
	RawLink        *string        ``
	ContentSize    int            ``
	FsrsReps       int            ``
	FsrsLastReview *time.Time     ``
	IsOverdue      bool           ``
}

type TaskPlanStatus string

const (
	TaskPlanStatusCreated   TaskPlanStatus = "created"
	TaskPlanStatusStarted   TaskPlanStatus = "started"
	TaskPlanStatusSuspended TaskPlanStatus = "suspended"
	TaskPlanStatusCompleted TaskPlanStatus = "completed"
	TaskPlanStatusArchived  TaskPlanStatus = "archived"
)

// TaskPlanDomain 分域：general(通用) / work(工作) / learning(学习)。
// 执行态统一由 taskplan 管理，domain 只决定业务字段与视图，不拆表、不另建调度源。
type TaskPlanDomain string

const (
	TaskPlanDomainGeneral  TaskPlanDomain = "general"
	TaskPlanDomainWork     TaskPlanDomain = "work"
	TaskPlanDomainLearning TaskPlanDomain = "learning"
)

// WorkState 工作八态，与 Status 正交：Status 管执行生命周期，WorkState 管业务流转看板。
type WorkState string

const (
	WorkStateInbox           WorkState = "inbox"
	WorkStateThisWeek        WorkState = "this_week"
	WorkStateDeveloping      WorkState = "developing"
	WorkStatePendingDeploy   WorkState = "pending_deploy"
	WorkStateWaitingFrontend WorkState = "waiting_frontend"
	WorkStateWaitingTest     WorkState = "waiting_test"
	WorkStateWaitingOther    WorkState = "waiting_other"
	WorkStateDone            WorkState = "done"
)

// LearningState 学习四态，仅显式流转；FSRS 评分不会自动改写掌握度或学习状态。
type LearningState string

const (
	LearningStateQueued     LearningState = "queued"
	LearningStatePracticing LearningState = "practicing"
	LearningStateReviewing  LearningState = "reviewing"
	LearningStateMastered   LearningState = "mastered"
)

// PriorityLevel 工作优先级 P0–P3，与数值 priority 同步供排序使用。
type PriorityLevel string

const (
	PriorityP0 PriorityLevel = "P0"
	PriorityP1 PriorityLevel = "P1"
	PriorityP2 PriorityLevel = "P2"
	PriorityP3 PriorityLevel = "P3"
)

// PlanMeta 域特有结构化属性，以 JSON 存于 task_plans.meta。
// 隐私约束：公开仓库只写脱敏摘要与相对引用，人名/公司/未脱敏细节留在私有知识库，通过 Link 关联。
type PlanMeta struct {
	SourceType          string     `json:"sourceType,omitempty"`          // 工作：正式需求 / 会议待办 / 等待他人
	NextAction          string     `json:"nextAction,omitempty"`          // 工作：下一步
	Blocker             string     `json:"blocker,omitempty"`             // 工作：阻塞点
	Workload            string     `json:"workload,omitempty"`            // 工作：工作量，如 2h
	ArchiveRef          string     `json:"archiveRef,omitempty"`          // 工作：旧 tasks.yaml 编号，如 T-057
	ProposedAt          string     `json:"proposedAt,omitempty"`          // 工作：提出日期（旧任务迁移用）
	BoardNote           string     `json:"boardNote,omitempty"`           // 工作：最近一次看板备注
	DueText             string     `json:"dueText,omitempty"`             // 工作：无法解析为时间的期望完成原文（如 待定）
	Topic               string     `json:"topic,omitempty"`               // 学习：知识点
	QuestionRef         string     `json:"questionRef,omitempty"`         // 学习：题目文件相对路径
	AnswerRef           string     `json:"answerRef,omitempty"`           // 学习：原始回答文件相对路径
	AnalysisRef         string     `json:"analysisRef,omitempty"`         // 学习：批改结论文件相对路径（掌握度依据）
	MasteryNote         string     `json:"masteryNote,omitempty"`         // 学习：掌握度变更依据摘要
	ReviewIntervalsDays []int      `json:"reviewIntervalsDays,omitempty"` // 学习：复习间隔（天），如 [1,3,7,14,30]
	ConfirmedAt         *time.Time `json:"confirmedAt,omitempty"`         // 学习：人工确认时间
}

// PendingTaskFilter 待办查询过滤条件（空值表示不过滤）。
type PendingTaskFilter struct {
	Early             bool
	PlanID            int
	Name              string
	LastReviewDaysAgo int
	Sort              string
	Order             string
	Domain            TaskPlanDomain
	WorkflowState     string
	PriorityLevel     string
	MasteryMin        *int
	MasteryMax        *int
}

type TaskPlanType string

const (
	TaskPlanTypeTodo     TaskPlanType = "todo"
	TaskPlanTypeCron     TaskPlanType = "cron"
	TaskPlanTypeInterval TaskPlanType = "interval"
	// TaskPlanTypeRevisit 固定间隔重读（文章/文档类）：完成后按 IntervalDays/Hour/Minute
	// 生成下一次任务，不评分、不写 FSRS 状态。与 interval（FSRS 记忆卡）刻意分开。
	TaskPlanTypeRevisit TaskPlanType = "revisit"
)

type TaskPlan struct {
	ID                int                   `gorm:"primaryKey"`
	ParentID          *int                  ``
	Name              string                ``
	Code              *string               ``
	Status            TaskPlanStatus        `gorm:"default:created"`
	PlanType          TaskPlanType          `gorm:"default:todo"`
	Priority          int                   `gorm:"default:5"`
	OrderNum          int                   `gorm:"default:0"`
	Link              *string               ``
	RawLink           *string               ``
	Remark            *string               ``
	ContentSize       *int                  ``
	CronExpr          *string               ``
	IntervalDays      *int                  ``
	IntervalHour      *int                  ``
	IntervalMinute    *int                  ``
	TaskCount         int                   `gorm:"default:0"`
	CompletedCount    int                   `gorm:"default:0"`
	IsSuspended       bool                  `gorm:"default:false"`
	TotalStudyTime    *int                  `gorm:"default:0"`
	LastCompletedAt   *time.Time            ``
	Domain            TaskPlanDomain        `gorm:"default:general"`
	WorkflowState     *string               ``
	PriorityLevel     *string               ``
	DueAt             *time.Time            ``
	Mastery           *int                  ``
	Meta              *string               ``
	FsrsStability     float64               `gorm:"default:0"`
	FsrsDifficulty    float64               `gorm:"default:0"`
	FsrsReps          int                   `gorm:"default:0"`
	FsrsLapses        int                   `gorm:"default:0"`
	FsrsState         int                   `gorm:"default:0"`
	FsrsLearningSteps int                   `gorm:"default:0"`
	FsrsLastReviewAt  *time.Time            ``
	IsDeleted         soft_delete.DeletedAt `gorm:"softDelete:flag"`
	CreatedAt         time.Time             `gorm:"default:CURRENT_TIMESTAMP"`
	UpdatedAt         time.Time             `gorm:"default:CURRENT_TIMESTAMP"`
}

type TaskPlanTree struct {
	TaskPlan
	Children []TaskPlanTree ``
	HasLink  bool           ``
}
