package taskflow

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
	g := rg.Group("/taskflow")

	g.POST("/types/list", listTypesAction)

	g.POST("/projects/list", listProjectsAction)
	g.POST("/projects/tree", projectTreeAction)
	g.POST("/projects/get", getProjectAction)
	g.POST("/projects/create", createProjectAction)
	g.POST("/projects/update", updateProjectAction)
	g.POST("/projects/delete", deleteProjectAction)

	g.POST("/tasks/list", listTasksAction)
	g.POST("/tasks/get", getTaskAction)
	g.POST("/tasks/create", createTaskAction)
	g.POST("/tasks/update", updateTaskAction)
	g.POST("/tasks/delete", deleteTaskAction)
	g.POST("/tasks/transition", transitionTaskAction)
	g.POST("/tasks/start", startTaskAction)
	g.POST("/tasks/pause", pauseTaskAction)
	g.POST("/tasks/resume", resumeTaskAction)
	g.POST("/tasks/complete", completeTaskAction)
	g.POST("/tasks/cancel", cancelTaskAction)
	g.POST("/tasks/archive", archiveTaskAction)
	g.POST("/tasks/getRaw", getTaskRawAction)
	g.POST("/tasks/updateMastery", updateMasteryAction)
	g.POST("/tasks/events", taskEventsAction)

	occ := g.Group("/occurrences")
	occ.POST("/pending", func(c *web.Context) { envelope.MetaToQuery(c); pendingOccurrencesAction(c) })
	occ.POST("/upcoming", func(c *web.Context) { envelope.MetaToQuery(c); upcomingOccurrencesAction(c) })
	occ.POST("/list", listOccurrencesAction)
	occ.POST("/start", startOccurrenceAction)
	occ.POST("/complete", completeOccurrenceAction)
	occ.POST("/postpone", postponeOccurrenceAction)
	occ.POST("/batchPostpone", batchPostponeAction)
	occ.POST("/cancel", cancelOccurrenceAction)
	occ.POST("/skip", skipOccurrenceAction)

	g.POST("/stats/daily", func(c *web.Context) { envelope.MetaToQuery(c); dailyStatsAction(c) })
	g.POST("/stats/active", func(c *web.Context) { envelope.MetaToQuery(c); activeStatsAction(c) })
	g.POST("/stats/contribution", func(c *web.Context) { envelope.MetaToQuery(c); contributionStatsAction(c) })

	g.POST("/review/score", reviewScoreAction)

	g.POST("/migrate/preview", migratePreviewAction)
	g.POST("/migrate/run", migrateRunAction)
}

var errRules = []httpx.ErrRule{
	{Err: ErrProjectNotFound, Status: http.StatusNotFound, Msg: "项目不存在"},
	{Err: ErrTaskNotFound, Status: http.StatusNotFound, Msg: "任务不存在"},
	{Err: ErrOccurrenceNotFound, Status: http.StatusNotFound, Msg: "执行实例不存在"},
	{Err: ErrScheduleNotFound, Status: http.StatusNotFound, Msg: "排期不存在"},
	{Err: ErrTypeUnknown, Status: http.StatusBadRequest},
	{Err: ErrInvalidState, Status: http.StatusBadRequest},
	{Err: ErrNoRawLink, Status: http.StatusNotFound, Msg: "该任务没有原文引用"},
}

func queryInt(c *web.Context, key string) int {
	v, _ := strconv.Atoi(strings.TrimSpace(c.Query(key)))
	return v
}

// ---------- 类型元数据 ----------

func listTypesAction(c *web.Context) {
	renv.Success(c, ListTypes())
}

// ---------- 项目 ----------

func listProjectsAction(c *web.Context) {
	rows, err := ListProjectViews(c.Request.Context())
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	renv.Success(c, rows)
}

func projectTreeAction(c *web.Context) {
	tree, err := ProjectTreeViews(c.Request.Context())
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	renv.Success(c, tree)
}

func getProjectAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	p, err := FindProject(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, projectToView(*p))
}

func createProjectAction(c *web.Context) {
	var req CreateProjectRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	v, err := CreateProject(c.Request.Context(), req)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func updateProjectAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req UpdateProjectRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	v, err := UpdateProject(c.Request.Context(), id, req)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func deleteProjectAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	if err := DeleteProject(c.Request.Context(), id); err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, nil)
}

// ---------- 任务 ----------

func listTasksAction(c *web.Context) {
	envelope.MetaToQuery(c)
	archived := false
	if c.Query("archived") == "true" {
		archived = true
	}
	f := TaskFilter{
		ProjectID:     queryInt(c, "projectId"),
		Kind:          strings.TrimSpace(c.Query("kind")),
		Status:        strings.TrimSpace(c.Query("status")),
		WorkflowState: strings.TrimSpace(c.Query("workflowState")),
		Priority:      strings.TrimSpace(c.Query("priority")),
		Title:         strings.TrimSpace(c.Query("title")),
		Archived:      &archived,
	}
	if c.Query("topLevel") == "1" {
		f.TopLevelOnly = true
	}
	if raw := strings.TrimSpace(c.Query("parentId")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			f.ParentID = &v
		}
	}
	rows, err := ListTaskViews(c.Request.Context(), f)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	renv.Success(c, rows)
}

func getTaskAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	v, err := GetTaskDetail(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func createTaskAction(c *web.Context) {
	var req CreateTaskRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	v, err := CreateTask(c.Request.Context(), req)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func updateTaskAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req UpdateTaskRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	v, err := UpdateTask(c.Request.Context(), id, req)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func deleteTaskAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	if err := DeleteTask(c.Request.Context(), id, c.Query("cascade") == "true"); err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, nil)
}

func transitionTaskAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req TransitionRequest
	if err := envelope.Bind(c, &req); err != nil || strings.TrimSpace(req.To) == "" {
		renv.Error(c, http.StatusBadRequest, "缺少目标状态 to")
		return
	}
	v, err := TransitionTask(c.Request.Context(), id, strings.TrimSpace(req.To))
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func startTaskAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	v, err := StartTask(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func pauseTaskAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	v, err := PauseTask(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func resumeTaskAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	v, err := ResumeTask(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func completeTaskAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	v, err := CompleteTask(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func cancelTaskAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	v, err := CancelTask(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func archiveTaskAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req ArchiveRequest
	_ = envelope.Bind(c, &req)
	v, err := ArchiveTask(c.Request.Context(), id, req.Archived)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func getTaskRawAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	raw, err := FetchTaskRaw(c.Request.Context(), id)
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

func updateMasteryAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req MasteryRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	v, err := UpdateMastery(c.Request.Context(), id, req)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func taskEventsAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	limit := queryInt(c, "limit")
	rows, err := ListEvents(c.Request.Context(), id, limit)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	out := make([]EventView, 0, len(rows))
	for _, e := range rows {
		out = append(out, eventToView(e))
	}
	renv.Success(c, out)
}

// ---------- 实例 ----------

func occurrenceFilterFromQuery(c *web.Context) OccurrenceFilter {
	return OccurrenceFilter{
		Early:         c.Query("early") == "1",
		TaskID:        queryInt(c, "taskId"),
		ProjectID:     queryInt(c, "projectId"),
		Kind:          strings.TrimSpace(c.Query("kind")),
		Priority:      strings.TrimSpace(c.Query("priority")),
		WorkflowState: strings.TrimSpace(c.Query("workflowState")),
		Title:         strings.TrimSpace(c.Query("title")),
		OverdueOnly:   c.Query("overdue") == "1",
		Sort:          strings.TrimSpace(c.Query("sort")),
		Order:         strings.TrimSpace(c.Query("order")),
	}
}

func pendingOccurrencesAction(c *web.Context) {
	now := time.Now()
	f := occurrenceFilterFromQuery(c)
	q := pagination.Parse(c)
	rows, total, err := QueryOccurrences(c.Request.Context(), now, f, q)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	out := make([]OccurrenceView, 0, len(rows))
	for _, r := range rows {
		out = append(out, rowToView(r, now))
	}
	renv.Success(c, pagination.New(out, total, q))
}

func upcomingOccurrencesAction(c *web.Context) {
	now := time.Now()
	f := occurrenceFilterFromQuery(c)
	f.Upcoming = true
	q := pagination.Parse(c)
	rows, total, err := QueryOccurrences(c.Request.Context(), now, f, q)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	out := make([]OccurrenceView, 0, len(rows))
	for _, r := range rows {
		out = append(out, rowToView(r, now))
	}
	renv.Success(c, pagination.New(out, total, q))
}

func listOccurrencesAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	limit := queryInt(c, "limit")
	rows, err := ListOccurrencesByTask(c.Request.Context(), id, limit)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	now := time.Now()
	out := make([]OccurrenceView, 0, len(rows))
	for i := range rows {
		out = append(out, occToView(&rows[i], now))
	}
	renv.Success(c, out)
}

func startOccurrenceAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	v, err := StartOccurrence(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func completeOccurrenceAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req CompleteOccurrenceRequest
	_ = envelope.Bind(c, &req)
	v, err := CompleteOccurrence(c.Request.Context(), id, req)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func postponeOccurrenceAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	var req PostponeRequest
	if err := envelope.Bind(c, &req); err != nil || req.Days <= 0 {
		renv.Error(c, http.StatusBadRequest, "延期天数必须为正整数")
		return
	}
	if err := PostponeOccurrence(c.Request.Context(), id, req.Days); err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, nil)
}

func batchPostponeAction(c *web.Context) {
	var req BatchPostponeRequest
	if err := envelope.Bind(c, &req); err != nil || req.Days <= 0 {
		renv.Error(c, http.StatusBadRequest, "延期天数必须为正整数")
		return
	}
	if len(req.IDs) == 0 {
		renv.Error(c, http.StatusBadRequest, "请选择至少一个实例")
		return
	}
	v, err := PostponeOccurrences(c.Request.Context(), req.IDs, req.Days)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func cancelOccurrenceAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	v, err := CancelOccurrence(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

func skipOccurrenceAction(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	v, err := SkipOccurrence(c.Request.Context(), id)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, v)
}

// ---------- 统计 ----------

func dailyStatsAction(c *web.Context) {
	days := queryInt(c, "days")
	points, err := DailyStats(c.Request.Context(), days)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	renv.Success(c, points)
}

func activeStatsAction(c *web.Context) {
	start, err1 := time.Parse("2006-01-02", c.Query("start"))
	end, err2 := time.Parse("2006-01-02", c.Query("end"))
	if err1 != nil || err2 != nil || end.Before(start) {
		renv.Error(c, http.StatusBadRequest, "start / end 必须为 YYYY-MM-DD 且 end 不早于 start")
		return
	}
	points, err := ActiveStats(c.Request.Context(), start, end)
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	renv.Success(c, points)
}

func contributionStatsAction(c *web.Context) {
	v, err := BuildContributionStats(c.Request.Context(), queryInt(c, "projectId"), queryInt(c, "taskId"), queryInt(c, "days"))
	if err != nil {
		httpx.InternalError(c, err)
		return
	}
	renv.Success(c, v)
}

// ---------- AI 评分 ----------

func reviewScoreAction(c *web.Context) {
	var req ReviewScoreRequest
	if err := envelope.Bind(c, &req); err != nil {
		renv.Error(c, http.StatusBadRequest, "请求格式错误: "+err.Error())
		return
	}
	var scoreCtx *ScoreReviewContext
	if req.TaskID != nil {
		scoreCtx = buildScoreContext(c.Request.Context(), *req.TaskID)
	}
	question := strings.TrimSpace(req.Question)
	if question == "" && scoreCtx != nil {
		question = scoreCtx.TaskTitle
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

// ---------- 迁移 ----------

func migratePreviewAction(c *web.Context) {
	var req MigrateRequest
	_ = envelope.Bind(c, &req)
	req.DryRun = true
	report, err := MigrateFromTaskplan(c.Request.Context(), req)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, report)
}

func migrateRunAction(c *web.Context) {
	var req MigrateRequest
	_ = envelope.Bind(c, &req)
	report, err := MigrateFromTaskplan(c.Request.Context(), req)
	if err != nil {
		httpx.MapError(c, err, errRules)
		return
	}
	renv.Success(c, report)
}