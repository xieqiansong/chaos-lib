package taskplan

import (
	"chaos-go/internal/framework/httpx"
	"errors"
	"net/http"

	"chaos-go/internal/framework/envelope"
	renv "chaos-go/internal/framework/resp"

	"chaos-go/internal/framework/web"
)

func GetTaskPlanRaw(c *web.Context) {
	id, ok := envelope.ID(c)
	if !ok {
		return
	}
	raw, err := FetchPlanRaw(id)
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
