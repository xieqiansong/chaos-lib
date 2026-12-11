package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"chaos-daemon/protocol"
	"chaos-daemon/runtime"
)

func main() {
	listen := flag.String("listen", envOr("PF_LISTEN", "127.0.0.1:31100"), "listen address")
	logLevel := flag.String("log-level", envOr("PF_LOG_LEVEL", "info"), "log level: debug|info|warn|error")
	logFile := flag.String("log-file", os.Getenv("PF_LOG_FILE"), "optional log file path (also writes console)")
	flag.Parse()

	initLogging(*logLevel, *logFile)
	slog.Info("chaos-daemon starting", "listen", *listen)

	eng := runtime.NewEngine()
	srv := buildServer(*listen, eng)

	go func() {
		slog.Info("HTTP server listening", "addr", *listen)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("HTTP server exited with error", "err", err)
			os.Exit(1)
		}
	}()

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-sigCtx.Done()

	slog.Info("received shutdown signal, draining")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("HTTP server shutdown error", "err", err)
	}

	eng.Forwarder.StopAll()
	slog.Info("chaos-daemon exited cleanly")
}

// buildServer wires the Engine's public methods onto HTTP endpoints.
// All endpoints are local-only (listen on 127.0.0.1 by default) — no extra auth needed.
func buildServer(listenAddr string, eng *runtime.Engine) *http.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	mux.HandleFunc("/sync", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var req protocol.SyncRequest
		if err := readJSON(r, &req); err != nil {
			slog.Warn("/sync: decode failed", "err", err)
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		resp := eng.Reconcile(req)
		writeJSON(w, http.StatusOK, resp)
	})

	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		resp := eng.CollectStatuses()
		writeJSON(w, http.StatusOK, resp)
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			writeError(w, http.StatusNotFound, "not found: "+r.URL.Path)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"service":   "chaos-daemon",
			"version":   1,
			"endpoints": []string{"GET /healthz", "POST /sync", "GET /status"},
		})
	})

	return &http.Server{Addr: listenAddr, Handler: mux}
}

// initLogging configures slog's level and output destinations.
func initLogging(level, file string) {
	var slogLevel slog.Level
	switch strings.ToLower(level) {
	case "debug":
		slogLevel = slog.LevelDebug
	case "warn", "warning":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	default:
		slogLevel = slog.LevelInfo
	}

	var writers []io.Writer
	writers = append(writers, os.Stderr)

	if file != "" {
		f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			slog.Warn("log file open failed, falling back to console only", "path", file, "err", err)
		} else {
			writers = append(writers, f)
		}
	}

	handler := slog.NewTextHandler(io.MultiWriter(writers...), &slog.HandlerOptions{
		Level: slogLevel,
	})
	slog.SetDefault(slog.New(handler))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("http: writeJSON failed", "err", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		return fmt.Errorf("read body: %v", err)
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("parse json: %v", err)
	}
	return nil
}

var _ = strconv.Itoa
var _ = fmt.Sprint
