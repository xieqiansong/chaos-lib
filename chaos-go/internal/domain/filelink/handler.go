package filelink

import (
	"context"
	"net/http"

	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/httpx"
	"chaos-go/internal/framework/resp"

	"chaos-go/internal/framework/web"
)

var linkErrRules = []httpx.ErrRule{
	{Err: ErrLinkNotFound, Status: http.StatusNotFound, Msg: "文件连接不存在"},
	{Err: ErrJobNotFound, Status: http.StatusNotFound, Msg: "搬迁任务不存在"},
	{Err: ErrJobRunning, Status: http.StatusBadRequest},
	{Err: ErrAlreadyEnabled, Status: http.StatusBadRequest},
	{Err: ErrAlreadyDisabled, Status: http.StatusBadRequest},
	{Err: ErrSourceMissing, Status: http.StatusBadRequest},
	{Err: ErrTargetExists, Status: http.StatusBadRequest},
}

var fileLinkOpts = crud.Opts[FileLink]{
	Searchable: []string{"source_path", "target_path", "remark"},
	Sortable:   []string{"id", "sort"},

	Protected:    []string{"status"},
	BeforeCreate: ValidateForCreate,
}
var fileLinkToggle = &crud.ToggleOpts{
	SetterCtx: func(ctx context.Context, id int, status bool) (any, error) {
		return ToggleStatus(ctx, id, status)
	},
	ErrRules: linkErrRules,
}

func RegisterV1(rg *web.RouterGroup) {
	fl := crud.RegisterActions[FileLink](rg, "file-links", fileLinkOpts, fileLinkToggle)
	fl.POST("/statusOf", statusOfV1)
	fl.POST("/relocate/precheck", relocatePrecheckV1)
	fl.POST("/relocate", relocateV1)
	fl.POST("/relocate/status", relocateStatusV1)
	fl.POST("/relocate/cancel", relocateCancelV1)
}

func bindRelocate(c *web.Context) (RelocateRequest, bool) {
	var req RelocateRequest
	if err := envelope.Bind(c, &req); err != nil {
		resp.Error(c, http.StatusBadRequest, err.Error())
		return req, false
	}
	return req, true
}

func relocatePrecheckV1(c *web.Context) {
	req, ok := bindRelocate(c)
	if !ok {
		return
	}
	out, err := PrecheckRelocate(c.Request.Context(), req)
	if err != nil {
		httpx.MapError(c, err, linkErrRules, http.StatusBadRequest)
		return
	}
	resp.Success(c, out)
}

func relocateV1(c *web.Context) {
	req, ok := bindRelocate(c)
	if !ok {
		return
	}
	out, err := StartRelocate(c.Request.Context(), req)
	if err != nil {
		httpx.MapError(c, err, linkErrRules, http.StatusBadRequest)
		return
	}
	resp.Success(c, out)
}

func relocateStatusV1(c *web.Context) {
	var req struct {
		JobID string `json:"jobId"`
	}
	if err := envelope.Bind(c, &req); err != nil {
		resp.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	out, err := RelocateStatus(req.JobID)
	if err != nil {
		httpx.MapError(c, err, linkErrRules, http.StatusBadRequest)
		return
	}
	resp.Success(c, out)
}

func relocateCancelV1(c *web.Context) {
	var req struct {
		JobID string `json:"jobId"`
	}
	if err := envelope.Bind(c, &req); err != nil {
		resp.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := CancelRelocate(req.JobID); err != nil {
		httpx.MapError(c, err, linkErrRules, http.StatusBadRequest)
		return
	}
	resp.Success(c, map[string]any{"JobID": req.JobID})
}

func statusOfV1(c *web.Context) {
	var req struct {
		ID int `json:"id"`
	}
	if err := envelope.Bind(c, &req); err != nil {
		resp.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	status, err := GetLinkStatus(c.Request.Context(), req.ID)
	if err != nil {
		httpx.MapError(c, err, linkErrRules, http.StatusBadRequest)
		return
	}
	resp.Success(c, map[string]any{"LinkStatus": status})
}
