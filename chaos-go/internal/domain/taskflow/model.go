// Package taskflow 是新一代任务管理模块：项目树 / 任务 / 排期策略 / 执行实例 / 记忆卡 / 活动日志。
// 与旧 taskplan 平行运行，数据经 migrate 工具单向迁入；概念分层见 docs/taskflow.md。
package taskflow

import (
	"errors"
	"time"

	"chaos-go/internal/framework/crud"
)

var (
	ErrProjectNotFound    = errors.New("taskflow: 项目不存在")
	ErrTaskNotFound       = errors.New("taskflow: 任务不存在")
	ErrOccurrenceNotFound = errors.New("taskflow: 执行实例不存在")
	ErrScheduleNotFound   = errors.New("taskflow: 排期不存在")
	ErrTypeUnknown        = errors.New("taskflow: 未知任务类型")
	ErrInvalidState       = errors.New("taskflow: 业务前置条件不满足")
	ErrDBUnavailable      = errors.New("taskflow: database unavailable")
)

// InvalidStateError 携带具体原因的业务前置条件错误，Is 匹配 ErrInvalidState。
type InvalidStateError struct{ Msg string }

func (e *InvalidStateError) Error() string { return e.Msg }
func (e *InvalidStateError) Is(target error) bool { return target == ErrInvalidState }

// ---------- 枚举 ----------

// TaskStatus 任务生命周期：active / paused / completed / cancelled。
// 「待办 / 今日 / 逾期」不是存储状态，而是执行实例上的查询视图。
type TaskStatus string

const (
	TaskCreated   TaskStatus = "created" // 未开启：不排期、不进待办，显式 start 后才活跃
	TaskActive    TaskStatus = "active"
	TaskPaused    TaskStatus = "paused"
	TaskCompleted TaskStatus = "completed"
	TaskCancelled TaskStatus = "cancelled"
)

// OccurrenceStatus 执行实例状态机：scheduled → in_progress → done / cancelled / skipped。
type OccurrenceStatus string

const (
	OccScheduled  OccurrenceStatus = "scheduled"
	OccInProgress OccurrenceStatus = "in_progress"
	OccDone       OccurrenceStatus = "done"
	OccCancelled  OccurrenceStatus = "cancelled"
	OccSkipped    OccurrenceStatus = "skipped"
)

// Priority 单一权威优先级字段（P0–P3），排序权重派生，不再双字段手工同步。
type Priority string

const (
	PriorityP0 Priority = "P0"
	PriorityP1 Priority = "P1"
	PriorityP2 Priority = "P2"
	PriorityP3 Priority = "P3"
)

// PriorityWeight 排序权重（越大越靠前）。
func PriorityWeight(p Priority) int {
	switch p {
	case PriorityP0:
		return 9
	case PriorityP1:
		return 7
	case PriorityP3:
		return 3
	default:
		return 5
	}
}

func ValidPriority(p Priority) bool {
	switch p {
	case PriorityP0, PriorityP1, PriorityP2, PriorityP3:
		return true
	}
	return false
}

// StrategyKind 排期策略：manual(一次性) / cron(周期) / interval(固定间隔) / fsrs(记忆算法)。
type StrategyKind string

const (
	StrategyManual   StrategyKind = "manual"
	StrategyCron     StrategyKind = "cron"
	StrategyInterval StrategyKind = "interval"
	StrategyFSRS     StrategyKind = "fsrs"
)

// MissPolicy 过期未做实例的处理：skip=自动跳过（按天粒度），catch_up=保留为逾期。
type MissPolicy string

const (
	MissSkip    MissPolicy = "skip"
	MissCatchUp MissPolicy = "catch_up"
)

// ---------- 实体 ----------

// Project 纯容器树（分组 / 项目），不承载执行语义。
type Project struct {
	crud.BaseModel
	ParentID *int   `json:"ParentID" gorm:"index"`
	Name     string `json:"Name" gorm:"size:200;not null"`
	OrderNum int    `json:"OrderNum" gorm:"default:0"`
	Remark   string `json:"Remark" gorm:"type:text"`
	Archived bool   `json:"Archived" gorm:"default:false"`
	LegacyRef string `json:"LegacyRef" gorm:"size:64;index"` // 迁移幂等键，如 project:123
}

func (Project) TableName() string { return "tf_projects" }

// Task 工作项：类型(kind)决定排期默认值、业务工作流与完成载荷；
// 生命周期 Status 与业务 WorkflowState 分层，投影规则集中在 service_task.go。
type Task struct {
	crud.BaseModel
	ProjectID     *int       `json:"ProjectID" gorm:"index"`
	ParentID      *int       `json:"ParentID" gorm:"index"` // 子任务
	Kind          string     `json:"Kind" gorm:"size:32;not null;index;default:todo"`
	Title         string     `json:"Title" gorm:"size:300;not null"`
	Notes         string     `json:"Notes" gorm:"type:text"`
	Status        TaskStatus `json:"Status" gorm:"size:16;default:active;index"`
	WorkflowState string     `json:"WorkflowState" gorm:"size:32"`
	Priority      Priority   `json:"Priority" gorm:"size:8;default:P2"`
	DueAt         *time.Time `json:"DueAt"`
	Link          string     `json:"Link" gorm:"size:500"`
	RawLink       string     `json:"RawLink" gorm:"size:500"`
	ContentSize   int        `json:"ContentSize" gorm:"default:0"`
	Mastery       *int       `json:"Mastery"`
	Meta          string     `json:"Meta" gorm:"type:text"` // JSON，按 kind 扩展
	OrderNum      int        `json:"OrderNum" gorm:"default:0"`
	Archived      bool       `json:"Archived" gorm:"default:false"`
	LegacyRef     string     `json:"LegacyRef" gorm:"size:64;index"` // 迁移幂等键，如 plan:123
}

func (Task) TableName() string { return "tf_tasks" }

// Schedule 排期策略，与任务 1:1。Params 为按策略校验的 JSON：
// cron: {"cronExpr":"0 9 * * *"}；interval: {"days":30,"hours":0,"minutes":0}；manual/fsrs: {}。
type Schedule struct {
	crud.BaseModel
	TaskID     int          `json:"TaskID" gorm:"uniqueIndex;not null"`
	Strategy   StrategyKind `json:"Strategy" gorm:"size:16;not null"`
	Params     string       `json:"Params" gorm:"type:text"`
	Lookahead  int          `json:"Lookahead" gorm:"default:1"`
	MissPolicy MissPolicy   `json:"MissPolicy" gorm:"size:16;default:catch_up"`
}

func (Schedule) TableName() string { return "tf_schedules" }

// Occurrence 一次执行实例。ScheduledAt 语义唯一（排期时间），
// StartedAt / CompletedAt 记录实际执行；Outcome 为按类型校验的 JSON 结果。
type Occurrence struct {
	crud.BaseModel
	TaskID      int              `json:"TaskID" gorm:"index:idx_tf_occ_task_sched;not null"`
	ScheduledAt time.Time        `json:"ScheduledAt" gorm:"index:idx_tf_occ_task_sched;not null"`
	StartedAt   *time.Time       `json:"StartedAt"`
	CompletedAt *time.Time       `json:"CompletedAt"`
	Deadline    *time.Time       `json:"Deadline"`
	Status      OccurrenceStatus `json:"Status" gorm:"size:16;default:scheduled;index"`
	Outcome     string           `json:"Outcome" gorm:"type:text"`
	Rating      *int             `json:"Rating"`
}

func (Occurrence) TableName() string { return "tf_occurrences" }

// Card FSRS 记忆卡，与任务 1:1（仅 fsrs 策略）。全量持久化 go-fsrs Card 状态，
// 修复旧系统丢失 Due / ElapsedDays / ScheduledDays 导致学习步数重置的问题。
type Card struct {
	crud.BaseModel
	TaskID        int        `json:"TaskID" gorm:"uniqueIndex;not null"`
	Due           time.Time  `json:"Due"`
	Stability     float64    `json:"Stability"`
	Difficulty    float64    `json:"Difficulty"`
	ElapsedDays   int        `json:"ElapsedDays"`
	ScheduledDays int        `json:"ScheduledDays"`
	Reps          int        `json:"Reps"`
	Lapses        int        `json:"Lapses"`
	State         int        `json:"State"`
	LastReviewAt  *time.Time `json:"LastReviewAt"`
}

func (Card) TableName() string { return "tf_cards" }

// Event append-only 活动日志：统计、审计、streak 均由此派生，不做软删。
type Event struct {
	ID           int       `gorm:"primaryKey" json:"ID"`
	TaskID       int       `json:"TaskID" gorm:"index;not null"`
	OccurrenceID *int      `json:"OccurrenceID" gorm:"index"`
	Type         string    `json:"Type" gorm:"size:32;not null;index"`
	Payload      string    `json:"Payload" gorm:"type:text"`
	Actor        string    `json:"Actor" gorm:"size:64"`
	CreatedAt    time.Time `json:"CreatedAt" gorm:"index;default:CURRENT_TIMESTAMP"`
}

func (Event) TableName() string { return "tf_events" }

// 事件类型常量。
const (
	EventCreated         = "created"
	EventStarted         = "started"
	EventUpdated         = "updated"
	EventWorkflowChanged = "workflow_changed"
	EventPaused          = "paused"
	EventResumed         = "resumed"
	EventTaskCompleted   = "task_completed"
	EventTaskCancelled   = "task_cancelled"
	EventArchived        = "archived"
	EventOccStarted      = "occurrence_started"
	EventOccCompleted    = "occurrence_completed"
	EventOccPostponed    = "occurrence_postponed"
	EventOccCancelled    = "occurrence_cancelled"
	EventOccSkipped      = "occurrence_skipped"
	EventMasteryChanged  = "mastery_changed"
	EventMigrated        = "migrated"
)

// ProjectTree 项目树节点。
type ProjectTree struct {
	Project
	Children []ProjectTree `json:"Children"`
}