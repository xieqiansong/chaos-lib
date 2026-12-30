package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"chaos-go/internal/domain/taskflow"
	"chaos-go/internal/framework/pagination"
	"chaos-go/internal/framework/web"
)

// ---------- JSON-RPC 2.0 信封 ----------

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id,omitempty"`
	Result  any    `json:"result,omitempty"`
	Error   *rpcErr `json:"error,omitempty"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcErr) Error() string { return e.Message }

// ---------- 工具定义 ----------

type toolSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

var tools = []toolSpec{
	{
		Name:        "health_check",
		Description: "检查 taskflow 服务是否可用",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
	},
	{
		Name:        "task_pending",
		Description: "查询今日/当前待办执行实例（scheduled + in_progress），含逾期标记",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"page":     map[string]any{"type": "integer", "default": 1},
				"pageSize": map[string]any{"type": "integer", "default": 20},
			},
		},
	},
	{
		Name:        "task_list",
		Description: "列出任务（可按项目/状态过滤）",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"projectId": map[string]any{"type": "integer"},
				"status":    map[string]any{"type": "string", "description": "created/active/paused/completed/cancelled"},
				"pageSize":  map[string]any{"type": "integer", "default": 100},
			},
		},
	},
	{
		Name:        "task_create",
		Description: "创建任务。kind: todo/work/card/reading/habit/report；priority: P0/P1/P2/P3；startNow=true 创建即活跃",
		InputSchema: map[string]any{
			"type": "object",
			"required": []string{"title", "kind"},
			"properties": map[string]any{
				"projectId":     map[string]any{"type": "integer"},
				"kind":          map[string]any{"type": "string"},
				"title":         map[string]any{"type": "string"},
				"notes":         map[string]any{"type": "string"},
				"priority":      map[string]any{"type": "string"},
				"workflowState": map[string]any{"type": "string"},
				"startNow":      map[string]any{"type": "boolean", "default": true},
				"dueAt":         map[string]any{"type": "string", "description": "RFC3339 时间"},
			},
		},
	},
	{
		Name:        "task_transition",
		Description: "流转任务业务状态（work 类型：inbox/this_week/developing/pending_deploy/waiting_frontend/waiting_test/waiting_other/done；card 类型：queued/practicing/reviewing/mastered）",
		InputSchema: map[string]any{
			"type": "object",
			"required": []string{"id", "to"},
			"properties": map[string]any{
				"id": map[string]any{"type": "integer"},
				"to": map[string]any{"type": "string"},
			},
		},
	},
	{
		Name:        "task_complete",
		Description: "一次性完成任务（投影到终态）",
		InputSchema: map[string]any{
			"type": "object",
			"required": []string{"id"},
			"properties": map[string]any{
				"id": map[string]any{"type": "integer"},
			},
		},
	},
	{
		Name:        "occurrence_complete",
		Description: "完成一次执行实例。card 类型必须传 outcome.rating(1-4)；work 类型可传 outcome.note",
		InputSchema: map[string]any{
			"type": "object",
			"required": []string{"id"},
			"properties": map[string]any{
				"id":      map[string]any{"type": "integer"},
				"outcome": map[string]any{"type": "object", "description": "完成载荷，如 {\"rating\":3,\"answer\":\"...\"}"},
			},
		},
	},
	{
		Name:        "review_score",
		Description: "AI 评分回忆质量（card 类型）。返回 coverage/suggestedRating 与逐条关键点判定",
		InputSchema: map[string]any{
			"type": "object",
			"required": []string{"question", "original", "answer"},
			"properties": map[string]any{
				"taskId":   map[string]any{"type": "integer"},
				"question": map[string]any{"type": "string"},
				"original": map[string]any{"type": "string"},
				"answer":   map[string]any{"type": "string"},
			},
		},
	},
	{
		Name:        "stats_contribution",
		Description: "贡献热力图统计（近 N 天每日完成数）",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"projectId": map[string]any{"type": "integer", "default": 0},
				"days":      map[string]any{"type": "integer", "default": 30},
			},
		},
	},
}

// ---------- HTTP 入口 ----------

func handleMCP(c *web.Context) {
	var req rpcRequest
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusOK, rpcResponse{JSONRPC: "2.0", Error: &rpcErr{Code: -32700, Message: "parse error: " + err.Error()}})
		return
	}

	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}

	switch req.Method {
	case "initialize":
		resp.Result = map[string]any{
			"protocolVersion": "2024-11-05",
			"serverInfo":      map[string]any{"name": "chaos-taskflow", "version": "1.0.0"},
			"capabilities":    map[string]any{"tools": map[string]any{}},
		}
	case "tools/list":
		resp.Result = map[string]any{"tools": tools}
	case "tools/call":
		result, err := callTool(c.Request.Context(), req.Params)
		if err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
		} else {
			resp.Result = map[string]any{
				"content": []map[string]any{{"type": "text", "text": mustJSON(result)}},
			}
		}
	case "ping":
		resp.Result = map[string]any{}
	default:
		resp.Error = &rpcErr{Code: -32601, Message: "method not found: " + req.Method}
	}

	c.JSON(http.StatusOK, resp)
}

// ---------- 工具分发 ----------

type toolCallParams struct {
	Name      string                 `json:"name"`
	Arguments map[string]any         `json:"arguments"`
}

func callTool(ctx context.Context, raw json.RawMessage) (any, error) {
	var p toolCallParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	args := p.Arguments
	if args == nil {
		args = map[string]any{}
	}

	switch p.Name {
	case "health_check":
		return map[string]any{"status": "ok", "service": "taskflow"}, nil

	case "task_pending":
		rows, _, err := taskflow.QueryOccurrences(ctx, time.Now(), taskflow.OccurrenceFilter{}, pagination.Query{Page: 1, PageSize: 50})
		if err != nil {
			return nil, err
		}
		return rows, nil

	case "task_list":
		f := taskflow.TaskFilter{}
		if v, ok := args["projectId"]; ok {
			f.ProjectID = intFrom(v)
		}
		if v, ok := args["status"]; ok {
			f.Status = strFrom(v)
		}
		return taskflow.ListTasks(ctx, f)

	case "task_create":
		req := taskflow.CreateTaskRequest{
			Kind:    strFrom(args["kind"]),
			Title:   strFrom(args["title"]),
			Notes:   strFrom(args["notes"]),
			Priority: strFrom(args["priority"]),
			StartNow: true,
		}
		if v, ok := args["projectId"]; ok {
			pid := intFrom(v)
			req.ProjectID = &pid
		}
		if v, ok := args["workflowState"]; ok {
			req.WorkflowState = strFrom(v)
		}
		return taskflow.CreateTask(ctx, req)

	case "task_transition":
		return taskflow.TransitionTask(ctx, intFrom(args["id"]), strFrom(args["to"]))

	case "task_complete":
		return taskflow.CompleteTask(ctx, intFrom(args["id"]))

	case "occurrence_complete":
		req := taskflow.CompleteOccurrenceRequest{}
		if v, ok := args["outcome"]; ok {
			if m, ok := v.(map[string]any); ok {
				req.Outcome = m
			}
		}
		return taskflow.CompleteOccurrence(ctx, intFrom(args["id"]), req)

	case "review_score":
		return taskflow.ScoreReview(
			strFrom(args["question"]),
			strFrom(args["original"]),
			strFrom(args["answer"]),
			nil,
		)

	case "stats_contribution":
		pid := intFrom(args["projectId"])
		days := 30
		if v, ok := args["days"]; ok {
			days = intFrom(v)
		}
		return taskflow.BuildContributionStats(ctx, pid, 0, days)
	}

	return nil, &rpcErr{Code: -32601, Message: "unknown tool: " + p.Name}
}

// ---------- 小工具 ----------

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func intFrom(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

func strFrom(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
