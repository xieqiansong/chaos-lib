package taskflow

import "time"

// 本模块 DTO 统一 camelCase（请求与响应一致），不再混用 PascalCase / map[string]any。

// ---------- 请求 ----------

type ScheduleRequest struct {
	Strategy   string         `json:"strategy"`
	Params     map[string]any `json:"params"`
	Lookahead  int            `json:"lookahead"`
	MissPolicy string         `json:"missPolicy"`
}

type CreateTaskRequest struct {
	ProjectID     *int             `json:"projectId"`
	ParentID      *int             `json:"parentId"`
	Kind          string           `json:"kind"`
	Title         string           `json:"title"`
	Notes         string           `json:"notes"`
	Priority      string           `json:"priority"`
	DueAt         *time.Time       `json:"dueAt"`
	Link          string           `json:"link"`
	RawLink       string           `json:"rawLink"`
	Meta          map[string]any   `json:"meta"`
	WorkflowState string           `json:"workflowState"`
	OrderNum      *int             `json:"orderNum"`
	Schedule      *ScheduleRequest `json:"schedule"`
	ScheduledAt   *time.Time       `json:"scheduledAt"` // manual 首实例时间，缺省立即
	StartNow      bool             `json:"startNow"`    // 创建即开启并排期；缺省为未开启(created)
}

type UpdateTaskRequest struct {
	Title       *string          `json:"title"`
	Notes       *string          `json:"notes"`
	Priority    *string          `json:"priority"`
	DueAt       *time.Time       `json:"dueAt"`
	Link        *string          `json:"link"`
	RawLink     *string          `json:"rawLink"`
	Meta        map[string]any   `json:"meta"` // 按字段合并
	OrderNum    *int             `json:"orderNum"`
	ProjectID   *int             `json:"projectId"`
	ParentID    *int             `json:"parentId"`
	ContentSize *int             `json:"contentSize"`
	Schedule    *ScheduleRequest `json:"schedule"`
}

type CreateProjectRequest struct {
	ParentID *int   `json:"parentId"`
	Name     string `json:"name"`
	OrderNum *int   `json:"orderNum"`
	Remark   string `json:"remark"`
}

type UpdateProjectRequest struct {
	Name     *string `json:"name"`
	ParentID *int    `json:"parentId"`
	OrderNum *int    `json:"orderNum"`
	Remark   *string `json:"remark"`
	Archived *bool   `json:"archived"`
}

type TransitionRequest struct {
	To string `json:"to"`
}

type ArchiveRequest struct {
	Archived bool `json:"archived"`
}

type CompleteOccurrenceRequest struct {
	Outcome map[string]any `json:"outcome"`
}

type PostponeRequest struct {
	Days int `json:"days"`
}

type BatchPostponeRequest struct {
	IDs  []int `json:"ids"`
	Days int   `json:"days"`
}

// MasteryRequest 掌握度更新：必须人工确认并给出依据，禁止 Agent 自动写入。
type MasteryRequest struct {
	Mastery     int    `json:"mastery"`
	AnalysisRef string `json:"analysisRef"`
	Reason      string `json:"reason"`
	Confirm     bool   `json:"confirm"`
}

type ReviewScoreRequest struct {
	Question string `json:"question"`
	Original string `json:"original"`
	Answer   string `json:"answer"`
	TaskID   *int   `json:"taskId"`
}

type MigrateRequest struct {
	Domain     string `json:"domain"`     // 按旧分域分批：general/work/learning，空=全部
	RootPlanID int    `json:"rootPlanId"` // 按旧计划子树分批，0=全部
	DryRun     bool   `json:"dryRun"`
}

// ---------- 视图 ----------

type ProjectView struct {
	ID        int           `json:"id"`
	ParentID  *int          `json:"parentId"`
	Name      string        `json:"name"`
	OrderNum  int           `json:"orderNum"`
	Remark    string        `json:"remark"`
	Archived  bool          `json:"archived"`
	CreatedAt time.Time     `json:"createdAt"`
	UpdatedAt time.Time     `json:"updatedAt"`
	Children  []ProjectView `json:"children,omitempty"`
}

type ScheduleView struct {
	Strategy   string         `json:"strategy"`
	Params     map[string]any `json:"params"`
	Lookahead  int            `json:"lookahead"`
	MissPolicy string         `json:"missPolicy"`
}

type CardView struct {
	Reps         int        `json:"reps"`
	Lapses       int        `json:"lapses"`
	State        int        `json:"state"`
	Stability    float64    `json:"stability"`
	Difficulty   float64    `json:"difficulty"`
	Due          *time.Time `json:"due,omitempty"`
	LastReviewAt *time.Time `json:"lastReviewAt,omitempty"`
}

type TaskStatsView struct {
	Total           int64      `json:"total"`
	Completed       int64      `json:"completed"`
	Cancelled       int64      `json:"cancelled"`
	Skipped         int64      `json:"skipped"`
	Pending         int64      `json:"pending"`
	Streak          int        `json:"streak"`
	LastCompletedAt *time.Time `json:"lastCompletedAt,omitempty"`
}

type TaskView struct {
	ID            int            `json:"id"`
	ProjectID     *int           `json:"projectId"`
	ParentID      *int           `json:"parentId"`
	Kind          string         `json:"kind"`
	KindName      string         `json:"kindName"`
	Title         string         `json:"title"`
	Notes         string         `json:"notes"`
	Status        string         `json:"status"`
	WorkflowState string         `json:"workflowState"`
	Priority      string         `json:"priority"`
	DueAt         *time.Time     `json:"dueAt,omitempty"`
	Link          string         `json:"link"`
	RawLink       string         `json:"rawLink"`
	ContentSize   int            `json:"contentSize"`
	Mastery       *int           `json:"mastery,omitempty"`
	Meta          map[string]any `json:"meta,omitempty"`
	OrderNum      int            `json:"orderNum"`
	Archived      bool           `json:"archived"`
	CreatedAt     time.Time      `json:"createdAt"`
	UpdatedAt     time.Time      `json:"updatedAt"`
	Schedule      *ScheduleView  `json:"schedule,omitempty"`
	Card          *CardView      `json:"card,omitempty"`
	Stats         *TaskStatsView `json:"stats,omitempty"`
}

type OccurrenceView struct {
	ID               int            `json:"id"`
	TaskID           int            `json:"taskId"`
	Status           string         `json:"status"`
	ScheduledAt      time.Time      `json:"scheduledAt"`
	StartedAt        *time.Time     `json:"startedAt,omitempty"`
	CompletedAt      *time.Time     `json:"completedAt,omitempty"`
	Deadline         *time.Time     `json:"deadline,omitempty"`
	Rating           *int           `json:"rating,omitempty"`
	Outcome          map[string]any `json:"outcome,omitempty"`
	TaskTitle        string         `json:"taskTitle,omitempty"`
	Kind             string         `json:"kind,omitempty"`
	TaskStatus       string         `json:"taskStatus,omitempty"`
	Priority         string         `json:"priority,omitempty"`
	WorkflowState    string         `json:"workflowState,omitempty"`
	ProjectID        *int           `json:"projectId,omitempty"`
	ProjectName      string         `json:"projectName,omitempty"`
	DueAt            *time.Time     `json:"dueAt,omitempty"`
	Mastery          *int           `json:"mastery,omitempty"`
	Meta             map[string]any `json:"meta,omitempty"`
	Link             string         `json:"link,omitempty"`
	RawLink          string         `json:"rawLink,omitempty"`
	ContentSize      int            `json:"contentSize,omitempty"`
	FsrsReps         int            `json:"fsrsReps,omitempty"`
	FsrsLastReviewAt *time.Time     `json:"fsrsLastReviewAt,omitempty"`
	IsOverdue        bool           `json:"isOverdue"`
}

type CompleteResult struct {
	Occurrence     OccurrenceView  `json:"occurrence"`
	NextOccurrence *OccurrenceView `json:"nextOccurrence,omitempty"`
	Task           TaskView        `json:"task"`
}

type CreateTaskResult struct {
	Task            TaskView        `json:"task"`
	FirstOccurrence *OccurrenceView `json:"firstOccurrence,omitempty"`
}

type PostponeItemResult struct {
	ID     int    `json:"id"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

type BatchPostponeResult struct {
	Postponed int                  `json:"postponed"`
	Skipped   int                  `json:"skipped"`
	Results   []PostponeItemResult `json:"results"`
}

type MasteryResponse struct {
	TaskID      int       `json:"taskId"`
	Mastery     int       `json:"mastery"`
	AnalysisRef string    `json:"analysisRef,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	ConfirmedAt time.Time `json:"confirmedAt"`
}

type TaskRaw struct {
	RawLink string `json:"rawLink"`
	Content string `json:"content"`
}

type DailyPoint struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type ContributionItem struct {
	ID    int          `json:"id"`
	Name  string       `json:"name"`
	Total int          `json:"total"`
	Days  []DailyPoint `json:"days"`
}

type ContributionStats struct {
	Start string             `json:"start"`
	End   string             `json:"end"`
	Items []ContributionItem `json:"items"`
}

type EventView struct {
	ID           int            `json:"id"`
	TaskID       int            `json:"taskId"`
	OccurrenceID *int           `json:"occurrenceId,omitempty"`
	Type         string         `json:"type"`
	Payload      map[string]any `json:"payload,omitempty"`
	Actor        string         `json:"actor,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
}

type MigrateReport struct {
	DryRun             bool     `json:"dryRun"`
	ProjectsCreated    int      `json:"projectsCreated"`
	TasksCreated       int      `json:"tasksCreated"`
	OccurrencesCreated int      `json:"occurrencesCreated"`
	CardsCreated       int      `json:"cardsCreated"`
	Skipped            int      `json:"skipped"`
	Suspended          int      `json:"suspended"`
	Details            []string `json:"details,omitempty"`
}

// ---------- AI 评分（沿用旧模块打磨过的契约） ----------

type ReviewScore struct {
	Points           []ReviewPoint     `json:"points"`
	Coverage         int               `json:"coverage"`
	WeightedCoverage int               `json:"weightedCoverage"`
	SuggestedRating  int               `json:"suggestedRating"`
	OverallReason    string            `json:"overallReason"`
	Dimensions       *ScoreDims        `json:"dimensions,omitempty"`
	Cache            *ReviewCacheUsage `json:"cache,omitempty"`
}

type ReviewCacheUsage struct {
	PromptTokens int     `json:"promptTokens"`
	HitTokens    int     `json:"hitTokens"`
	MissTokens   int     `json:"missTokens"`
	HitRate      float64 `json:"hitRate"`
}

type ScoreDims struct {
	Structure float64 `json:"structure"`
	Accuracy  float64 `json:"accuracy"`
	Depth     float64 `json:"depth"`
	Weight    float64 `json:"weight"`
}

type ReviewPoint struct {
	Text     string `json:"text"`
	Kind     string `json:"kind"`
	Weight   int    `json:"weight"`
	Covered  bool   `json:"covered"`
	Reason   string `json:"reason"`
	HasError bool   `json:"hasError"`
}

const (
	PointKindRequired = "required"
	PointKindBonus    = "bonus"
)