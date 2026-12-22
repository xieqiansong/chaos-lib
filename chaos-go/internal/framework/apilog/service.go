package apilog

import (
	"errors"
	"log/slog"
	"strings"
	"time"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/web"
)

func Middleware() web.HandlerFunc {
	return func(c *web.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Next()
			return
		}
		start := time.Now()
		c.Next()
		rec := &ApiLog{
			RequestID:  envelope.RequestID(c),
			Path:       c.Request.URL.Path,
			Method:     c.Request.Method,
			StatusCode: c.Writer.Status(),
			LatencyMs:  time.Since(start).Milliseconds(),
			ClientIP:   c.ClientIP(),
			UserAgent:  c.Request.UserAgent(),
			BodySize:   c.Writer.Size(),
		}
		if errs := c.Errors(); len(errs) > 0 {
			rec.ErrorMsg = errs[0].Error()
		}
		if shouldWarnSlow(rec.LatencyMs) {
			slog.Warn("慢请求",
				"requestId", rec.RequestID,
				"method", rec.Method,
				"path", rec.Path,
				"status", rec.StatusCode,
				"latencyMs", rec.LatencyMs,
			)
		}
		select {
		case logCh <- rec:
		default:

		}
	}
}

// shouldWarnSlow 根据 server.slow_request_ms 判定是否记录慢请求告警。
func shouldWarnSlow(latencyMs int64) bool {
	return latencyMs >= int64(config.GetConfig().Server.EffectiveSlowRequestMs())
}

var logCh = make(chan *ApiLog, 2000)

func Start() {
	go flushLoop()
}

func flushLoop() {
	const batchSize = 100
	batch := make([]*ApiLog, 0, batchSize)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := insertLogs(batch); err != nil {
			if !errors.Is(err, config.ErrDBUnavailable) {
				slog.Error("api 日志批量落库失败", "err", err)
			}
		}
		batch = batch[:0]
	}

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case rec := <-logCh:
			batch = append(batch, rec)
			if len(batch) >= batchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}
