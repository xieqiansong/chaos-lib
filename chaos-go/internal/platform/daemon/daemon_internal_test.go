package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEffectiveBindAddressAndPort(t *testing.T) {
	if got := effectiveBindAddress("  ", DirectionRemote); got != "127.0.0.1" {
		t.Fatalf("remote 默认地址不正确: %q", got)
	}
	if got := effectiveBindAddress("", DirectionDirect); got != "0.0.0.0" {
		t.Fatalf("direct 默认地址不正确: %q", got)
	}
	if got := effectiveBindAddress("", DirectionLocal); got != "0.0.0.0" {
		t.Fatalf("local 默认地址不正确: %q", got)
	}
	if got := effectiveBindAddress(" 10.0.0.1 ", DirectionLocal); got != " 10.0.0.1 " {
		t.Fatalf("显式地址应优先: %q", got)
	}
	if normalizeSshPort(0) != 22 || normalizeSshPort(-1) != 22 || normalizeSshPort(2222) != 2222 {
		t.Fatalf("SSH 默认端口归一化不正确")
	}
}

func TestDaemonClientHTTPContract(t *testing.T) {
	var gotReq SyncRequest
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/sync", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("sync method = %s", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			t.Errorf("decode sync request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(SyncResponse{Accepted: 2, Added: 1, Updated: 1, Skipped: []SkippedRule{{RuleID: 9, Reason: "port in use"}}})
	})
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(StatusResponse{Rules: []RuleStatus{{RuleID: 7, Running: true, LastError: "warn", SSHReconnectCount: 2, StartedAt: 123}}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cli := NewDaemonClient(srv.URL)
	ctx := context.Background()
	if err := cli.Healthz(ctx); err != nil {
		t.Fatalf("Healthz: %v", err)
	}

	syncResp, err := cli.Sync(ctx, SyncRequest{
		Version: 1,
		SentAt:  100,
		Rules:   []SyncRule{{ID: 7, Name: "r", Direction: DirectionLocal, Port: 8080, BindAddress: "0.0.0.0", TargetHost: "10.0.0.2", TargetPort: 80}},
	})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if gotReq.Version != 1 || len(gotReq.Rules) != 1 || gotReq.Rules[0].ID != 7 {
		t.Fatalf("sync 请求体不正确: %+v", gotReq)
	}
	if syncResp.Accepted != 2 || syncResp.Added != 1 || syncResp.Updated != 1 || len(syncResp.Skipped) != 1 || syncResp.Skipped[0].RuleID != 9 {
		t.Fatalf("sync 响应解析不正确: %+v", syncResp)
	}

	st, err := cli.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(st.Rules) != 1 || st.Rules[0].RuleID != 7 || !st.Rules[0].Running || st.Rules[0].SSHReconnectCount != 2 {
		t.Fatalf("status 响应解析不正确: %+v", st)
	}
}
