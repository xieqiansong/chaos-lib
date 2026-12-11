package runtime

import (
	"context"
	"log/slog"
	"net"
	"strconv"
	"sync"

	"chaos-daemon/protocol"
)

// Engine is the daemon's top-level coordinator.
// It owns the GlobalPortForwarder and handles the full-reconcile / status
// endpoints called by chaos-go over HTTP.
type Engine struct {
	Forwarder *PortForwarder
	mu        sync.Mutex   // serializes Reconcile (not CollectStatuses — read-only)
}

func NewEngine() *Engine {
	return &Engine{Forwarder: NewPortForwarder()}
}

// Reconcile diffs the incoming authoritative rule list from chaos-go against
// the in-memory ForwardTask snapshot and mutates the forwarder accordingly.
//
// Strategy:
//  1. Any rule in memory but NOT in incoming → tear down
//  2. Any rule in incoming but NOT running → start
//  3. Any rule in both but with field changes → tear down then restart
//
// All decisions are made by comparing full rule descriptors — no reliance on
// prior state (idempotent, safe to call repeatedly).
func (e *Engine) Reconcile(req protocol.SyncRequest) protocol.SyncResponse {
	e.mu.Lock()
	defer e.mu.Unlock()

	resp := protocol.SyncResponse{}

	incoming := make(map[int]protocol.SyncRule, len(req.Rules))
	for _, r := range req.Rules {
		incoming[r.ID] = r
	}
	current := e.Forwarder.Snapshot()

	// Phase 1: remove stale rules
	for id, task := range current {
		if _, keep := incoming[id]; !keep {
			e.Forwarder.RemoveForward(id)
			resp.Removed++
			slog.Info("reconcile: removed stale", "ruleId", id, "dir", task.direction)
		}
	}

	// Phase 2: add or update incoming rules
	for id, rule := range incoming {
		resp.Accepted++

		running, _ := e.Forwarder.Status(id)
		if !running {
			// Fresh add
			if err := e.Forwarder.AddForward(context.Background(), rule, nil); err != nil {
				resp.Skipped = append(resp.Skipped, protocol.SkippedRule{RuleID: id, Reason: err.Error()})
				slog.Warn("reconcile: add failed", "ruleId", id, "err", err)
				continue
			}
			resp.Added++
			continue
		}

		// Already running — check if anything meaningful changed
		task := current[id]
		if task == nil {
			// Status() reported true but snapshot lookup missed — defensive restart
			if err := e.Forwarder.AddForward(context.Background(), rule, nil); err != nil {
				resp.Skipped = append(resp.Skipped, protocol.SkippedRule{RuleID: id, Reason: err.Error()})
			} else {
				resp.Added++
			}
			continue
		}

		if ruleChanged(task, rule) {
			slog.Info("reconcile: rule changed, restarting",
				"ruleId", id, "dir", task.direction,
				"was", summarizeTask(task), "now", summarizeRule(rule))
			e.Forwarder.RemoveForward(id)
			if err := e.Forwarder.AddForward(context.Background(), rule, nil); err != nil {
				resp.Skipped = append(resp.Skipped, protocol.SkippedRule{RuleID: id, Reason: err.Error()})
				slog.Warn("reconcile: restart failed", "ruleId", id, "err", err)
			} else {
				resp.Updated++
			}
		}
	}

	return resp
}

// CollectStatuses snapshots every running rule's observed state.
// chaos-go polls this periodically to mirror last_error back to the DB.
func (e *Engine) CollectStatuses() protocol.StatusResponse {
	tasks := e.Forwarder.Snapshot()
	out := protocol.StatusResponse{Rules: make([]protocol.RuleStatus, 0, len(tasks))}
	for _, t := range tasks {
		t.clientMu.Lock()
		out.Rules = append(out.Rules, protocol.RuleStatus{
			RuleID:            t.ruleID,
			Running:           true,
			LastError:         t.lastErr,
			SSHReconnectCount: t.reconnects,
			StartedAt:         t.startedAt,
		})
		t.clientMu.Unlock()
	}
	return out
}

// ruleChanged reports whether a running ForwardTask differs from the incoming
// SyncRule in any field that would require a listener / SSH client rebuild.
func ruleChanged(task *ForwardTask, rule protocol.SyncRule) bool {
	if task.name != rule.Name {
		return true
	}
	if task.direction != rule.Direction {
		return true
	}
	if task.port != rule.Port {
		return true
	}
	if task.bindAddr != rule.BindAddress {
		return true
	}
	expectedTarget := net.JoinHostPort(rule.TargetHost, strconv.Itoa(rule.TargetPort))
	if task.targetAddr != expectedTarget {
		return true
	}
	return !sshEqual(task.ssh, rule.SSH)
}

func sshEqual(a, b *protocol.SSHCredential) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Host == b.Host &&
		a.Port == b.Port &&
		a.Username == b.Username &&
		a.AuthType == b.AuthType &&
		a.Password == b.Password &&
		a.PrivateKey == b.PrivateKey &&
		a.Passphrase == b.Passphrase
}

// summarize helpers for debug-level log lines only
func summarizeTask(t *ForwardTask) string {
	dir := t.direction
	target := t.targetAddr
	if t.ssh != nil {
		target = sshAddr(t.ssh) + "→" + target
	}
	return dir + ":" + t.listenAddr + "→" + target
}

func summarizeRule(r protocol.SyncRule) string {
	target := net.JoinHostPort(r.TargetHost, strconv.Itoa(r.TargetPort))
	ssh := ""
	if r.SSH != nil {
		ssh = sshAddr(r.SSH) + "→"
	}
	return r.Direction + ":" + net.JoinHostPort(r.BindAddress, strconv.Itoa(r.Port)) + "→" + ssh + target
}
