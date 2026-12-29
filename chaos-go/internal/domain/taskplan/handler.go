package taskplan

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/httpx"
	"chaos-go/internal/framework/pagination"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

func RegisterV1(rg *web.RouterGroup) {
	g := rg.Group("/task-plans")

	g.POST("/get", GetTaskPlan)
	g.POST("/start", StartTaskPlan)
	g.POST("/complete", CompleteTaskPlan)
	g.POST("/archive", ArchiveTaskPlan)
	g.POST("/suspend", SuspendTaskPlan)
	g.POST("/resume", ResumeTaskPlan)
	g.POST("/delete", func(c *web.Context) { envelope.MetaToQuery(c); DeleteTaskPlan(c) })
	g.POST("/listTasks", ListPlanTasks)
	g.POST("/getRaw", GetTaskPlanRaw)

	g.POST("/list", func(c *web.Context) { envelope.MetaToQuery(c); ListTaskPlans(c) })
	g.POST("/tree", func(c *web.Context) { envelope.MetaToQuery(c); GetTaskPlanTree(c) })

	tasks := g.Group("/tasks")
	tasks.POST("/pending", func(c *web.Context) { envelope.MetaToQuery(c); GetPendingTasks(c) })
	tasks.POST("/dailyStats", func(c *web.Context) { envelope.MetaToQuery(c); GetTaskDailyStats(c) })
	tasks.POST("/activeStats", func(c *web.Context) { envelope.MetaToQuery(c); GetTaskActiveStats(c) })
	tasks.POST("/contributionStats", func(c *web.Context) { envelope.MetaToQuery(c); GetTaskContributionStats(c) })
	tasks.POST("/cancel", CancelTask)
	tasks.POST("/complete", completeTaskAction)
	tasks.POST("/postpone", postponeTaskAction)
	tasks.POST("/batchPostpone", batchPostponeTasksAction)

	ai := g.Group("/ai")
	ai.POST("/reviewScore", aiReviewScoreAction)

	g.POST("/create", createPlanAction)
	g.POST("/update", updatePlanAction)
	g.POST("/setPriority", setPlanPriorityAction)
	g.POST("/batchUpdate", batchUpdatePlansAction)
	g.POST("/review", reviewPlanAction)
	g.POST("/updateMastery", updateMasteryAction)
	g.POST("/mastery", updateMasteryAction)
}

// ---------- 计划 ----------

func createPlanAction(c *web.Context) {
	var req CreatePlanRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := CreatePlan(c.Request.Context(), req)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, resp)
}

func ListTaskPlans(c *web.Context) {
	plans, err := ListPlansByDomain(c.Request.Context(), c.Query("planType"), c.Query("status"), c.Query("domain"))
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	renv.Success(c, plans)
}

func GetTaskPlanTree(c *web.Context) {
	tree, err := PlanTree(c.Request.Context(), c.Query("search"))
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	renv.Success(c, tree)
}

func GetTaskPlan(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	plan, err := FindActiveTaskPlan(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, plan)
}

func updatePlanAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req UpdatePlanRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	plan, err := UpdatePlan(c.Request.Context(), id, req)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, plan)
}

func StartTaskPlan(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	resp, err := StartPlan(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, resp)
}

func CompleteTaskPlan(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	plan, err := CompletePlan(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, plan)
}

func ArchiveTaskPlan(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	plan, err := ArchivePlan(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, plan)
}

func DeleteTaskPlan(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	resp, err := DeletePlan(c.Request.Context(), id, c.Query("cascade") == "true")
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, resp)
}

func SuspendTaskPlan(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	if err := SuspendPlans(c.Request.Context(), id); err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, nil)
}

func ResumeTaskPlan(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	if err := ResumePlans(c.Request.Context(), id); err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, nil)
}

func setPlanPriorityAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req struct {
		Priority int `json:"priority"`
	}
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "优先级必须为整数")
		return
	}
	if req.Priority < 0 {
		renv.Error(c, http.StatusBadRequest, "优先级不能为负数")
		return
	}
	if err := SetPlanPriority(c.Request.Context(), id, req.Priority); err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, nil)
}

func batchUpdatePlansAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req struct {
		PlanType *TaskPlanType `json:"planType"`
		Priority *int          `json:"priority"`
	}
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := BatchUpdatePlans(c.Request.Context(), id, req.PlanType, req.Priority); err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, nil)
}

func ListPlanTasks(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	tasks, err := PlanTasks(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, tasks)
}

func GetTaskPlanRaw(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	raw, err := FetchPlanRaw(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNoRawLink) {
			renv.Error(c, http.StatusNotFound, err.Error())
			return
		}
		httpx.UpstreamError(c, err)
		return
	}
	renv.Success(c, raw)
}

func reviewPlanAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req ReviewRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := ReviewPlan(c.Request.Context(), id, req)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, resp)
}

// ---------- 任务 ----------

func GetPendingTasks(c *web.Context) {
	now := time.Now()
	early := c.Query("early") == "1"

	planID := 0
	if raw := strings.TrimSpace(c.Query("planId")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			planID = v
		}
	}
	name := strings.TrimSpace(c.Query("name"))

	// 上次复习时间筛选：
	//   不传入 或 <=0 → 不筛选
	//   -1 → 仅未复习（fsrs_last_review_at IS NULL）
	//   正整数 N → 早于 N 天前复习过的（含未复习）
	lastReviewDaysAgo := 0
	if raw := strings.TrimSpace(c.Query("lastReviewDaysAgo")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			lastReviewDaysAgo = v
		}
	}

	q := pagination.Parse(c)

	var domain TaskPlanDomain
	if rawDomain := strings.TrimSpace(c.Query("domain")); rawDomain != "" {
		d, err := normalizeDomain(TaskPlanDomain(rawDomain))
		if err != nil {
			renv.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		domain = d
	}
	filter := PendingTaskFilter{
		Early:             early,
		PlanID:            planID,
		Name:              name,
		LastReviewDaysAgo: lastReviewDaysAgo,
		Sort:              c.Query("sort"),
		Order:             c.Query("order"),
		Domain:            domain,
		WorkflowState:     strings.TrimSpace(c.Query("workflowState")),
		PriorityLevel:     strings.TrimSpace(c.Query("priorityLevel")),
	}
	if raw := strings.TrimSpace(c.Query("masteryMin")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			filter.MasteryMin = &v
		}
	}
	if raw := strings.TrimSpace(c.Query("masteryMax")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			filter.MasteryMax = &v
		}
	}
	result, total, err := QueryPendingTasksFiltered(c.Request.Context(), now, filter, q)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	renv.Success(c, pagination.New(result, total, q))
}

func completeTaskAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req struct {
		Rating *int `json:"rating"`
	}
	_ = envelope.Bind(c, &req)
	resp, err := CompleteTaskByID(c.Request.Context(), id, req.Rating)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, resp)
}

func updateMasteryAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req MasteryUpdateRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := UpdateMastery(c.Request.Context(), id, req)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, resp)
}

func postponeTaskAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req struct {
		Days int `json:"days"`
	}
	if err := envelope.Bind(c, &req); err != nil || req.Days <= 0 {
		renv.Error(c, http.StatusBadRequest, "延期天数必须为正整数")
		return
	}
	if err := PostponeTaskByID(c.Request.Context(), id, req.Days); err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, nil)
}

func batchPostponeTasksAction(c *web.Context) {
	var req struct {
		IDs  []int `json:"ids"`
		Days int   `json:"days"`
	}
	if err := envelope.Bind(c, &req); err != nil || req.Days <= 0 {
		renv.Error(c, http.StatusBadRequest, "延期天数必须为正整数")
		return
	}
	if len(req.IDs) == 0 {
		renv.Error(c, http.StatusBadRequest, "请选择至少一个任务")
		return
	}
	resp, err := PostponeTasks(c.Request.Context(), req.IDs, req.Days)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, resp)
}

func CancelTask(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	resp, err := CancelTaskByID(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, resp)
}

// ---------- AI 评分 ----------

func aiReviewScoreAction(c *web.Context) {
	var req struct {
		Question string `json:"question"`
		Original string `json:"original"`
		Answer   string `json:"answer"`
		PlanID   *int   `json:"planId,omitempty"`
	}
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}

	// 如果传了 planId，构建评分上下文
	var scoreCtx *ScoreReviewContext
	if req.PlanID != nil {
		scoreCtx = buildScoreContext(c.Request.Context(), *req.PlanID)
	}

	// 题目界定必答范围；前端未显式提供时退回使用计划名称
	question := strings.TrimSpace(req.Question)
	if question == "" && scoreCtx != nil {
		question = strings.TrimSpace(scoreCtx.PlanName)
	}

	score, err := ScoreReview(question, req.Original, req.Answer, scoreCtx)
	if err != nil {
		if errors.Is(err, ErrInvalidState) {
			renv.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		httpx.UpstreamError(c, err)
		return
	}
	renv.Success(c, score)
}

var errRules = []httpx.ErrRule{
	{Err: ErrPlanNotFound, Status: http.StatusNotFound, Msg: "任务计划不存在"},
	{Err: ErrTaskNotFound, Status: http.StatusNotFound, Msg: "任务不存在"},
	{Err: ErrInvalidState, Status: http.StatusBadRequest},
}
