package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// Client 抽象 daemon 侧可调用的 HTTP 能力，便于测试注入假实现；*DaemonClient 实现该接口。
type Client interface {
	Healthz(ctx context.Context) error
	Sync(ctx context.Context, req SyncRequest) (SyncResponse, error)
	Status(ctx context.Context) (StatusResponse, error)
}

// DaemonClient talks to chaos-daemon over local HTTP (default 127.0.0.1:31100).
// Local-only bind keeps this secure without extra auth.
type DaemonClient struct {
	baseURL string
	hc      *http.Client
}

// NewDaemonClient constructs a client. baseURL like "http://127.0.0.1:31100".
func NewDaemonClient(baseURL string) *DaemonClient {
	return &DaemonClient{
		baseURL: baseURL,
		hc:      &http.Client{Timeout: 10 * time.Second},
	}
}

// Healthz probes whether the daemon is alive and reachable.
func (c *DaemonClient) Healthz(ctx context.Context) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/healthz", nil)
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("daemon healthz: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("daemon healthz: unexpected status %d", resp.StatusCode)
	}
	return nil
}

// Sync pushes the authoritative rule list and returns the reconciliation result.
func (c *DaemonClient) Sync(ctx context.Context, req SyncRequest) (SyncResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return SyncResponse{}, fmt.Errorf("marshal: %w", err)
	}
	httpReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/sync", bytes.NewReader(body))
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.hc.Do(httpReq)
	if err != nil {
		return SyncResponse{}, fmt.Errorf("sync request: %w", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		slog.Warn("daemon sync returned non-200", "status", resp.StatusCode, "body", string(raw))
		return SyncResponse{}, fmt.Errorf("daemon sync: status %d", resp.StatusCode)
	}

	var out SyncResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return SyncResponse{}, fmt.Errorf("unmarshal sync response: %w", err)
	}
	return out, nil
}

// Status fetches the daemon's runtime observation of every running rule.
func (c *DaemonClient) Status(ctx context.Context) (StatusResponse, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/status", nil)
	resp, err := c.hc.Do(req)
	if err != nil {
		return StatusResponse{}, fmt.Errorf("status request: %w", err)
	}
	defer resp.Body.Close()

	var out StatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return StatusResponse{}, fmt.Errorf("unmarshal status: %w", err)
	}
	return out, nil
}
