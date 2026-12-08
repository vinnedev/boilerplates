package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	livenessPath  = "/live"
	readinessPath = "/ready"
	probeTimeout  = 3 * time.Second
	probeInterval = 2 * time.Second
)

var readinessStatuses = map[bool]int{
	true:  http.StatusOK,
	false: http.StatusServiceUnavailable,
}

type prober interface {
	Ping(ctx context.Context) error
}

type pushHandler interface {
	http.Handler
	Path() string
}

type readiness struct {
	Service   string `json:"service"`
	Ready     bool   `json:"ready"`
	Mode      string `json:"mode"`
	Transport string `json:"transport"`
	Database  bool   `json:"database"`
	Broker    bool   `json:"broker"`
}

type health struct {
	process  settings
	database prober
	broker   prober
	mu       sync.Mutex
	checked  time.Time
	status   readiness
}

func newServer(process settings, database prober, source subscriber) *http.Server {
	probes := &health{process: process, database: database, broker: source}
	mux := http.NewServeMux()

	mux.HandleFunc("GET "+livenessPath, probes.live)
	mux.HandleFunc("GET "+readinessPath, probes.ready)

	if handler, ok := source.(pushHandler); ok {
		mux.Handle("POST "+handler.Path(), handler)
	}

	return &http.Server{
		Addr:              net.JoinHostPort("", strconv.Itoa(process.HTTPPort)),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      process.ShutdownGrace + 15*time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
}

func serve(ctx context.Context, server *http.Server, grace time.Duration) error {
	failed := make(chan error, 1)

	go func() {
		failed <- server.ListenAndServe()
	}()

	select {
	case err := <-failed:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}

	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server: %w", err)
	}

	return nil
}

func (h *health) live(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(http.StatusNoContent)
}

func (h *health) ready(writer http.ResponseWriter, request *http.Request) {
	status := h.probe(request.Context())

	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(readinessStatuses[status.Ready])

	_ = json.NewEncoder(writer).Encode(status)
}

func (h *health) probe(ctx context.Context) readiness {
	h.mu.Lock()
	defer h.mu.Unlock()

	if !h.checked.IsZero() && time.Since(h.checked) < probeInterval {
		return h.status
	}

	probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), probeTimeout)
	defer cancel()

	database := make(chan bool, 1)

	go func() {
		database <- h.database.Ping(probeCtx) == nil
	}()

	status := readiness{
		Service:   h.process.Service,
		Mode:      h.process.mode(),
		Transport: h.process.Driver,
		Broker:    h.broker.Ping(probeCtx) == nil,
	}
	status.Database = <-database
	status.Ready = status.Database && status.Broker

	h.status = status
	h.checked = time.Now()

	return status
}
