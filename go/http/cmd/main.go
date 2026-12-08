package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/vinnedev/boilerplates/go/http/config"
	"github.com/vinnedev/boilerplates/go/http/contracts"
	"github.com/vinnedev/boilerplates/go/http/helpers"
	"github.com/vinnedev/boilerplates/go/http/lib"
	"github.com/vinnedev/boilerplates/go/http/middleware"
	"github.com/vinnedev/boilerplates/go/http/routes"
	"github.com/vinnedev/boilerplates/go/http/services/health"
)

const (
	defaultCommand    = "serve"
	defaultVersion    = "/api/v1/"
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeMargin       = 5 * time.Second
	idleTimeout       = 60 * time.Second
	maxHeaderBytes    = 16 << 10
)

type command func(ctx context.Context, configuration config.Config) error

var commands = map[string]command{
	"serve":    runServe,
	"migrate":  runMigrate,
	"rollback": runRollback,
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("service stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(arguments []string) error {
	if err := config.LoadDotenv(".env"); err != nil {
		return err
	}

	configuration, err := config.Load()
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	lib.InitializeLogger(configuration)

	name := defaultCommand
	if len(arguments) > 0 {
		name = arguments[0]
	}

	selected, ok := commands[name]
	if !ok {
		return fmt.Errorf("unknown command %q", name)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	context.AfterFunc(ctx, stop)

	return selected(ctx, configuration)
}

func runServe(ctx context.Context, configuration config.Config) error {
	if err := lib.ConnectDatabase(ctx, configuration.Database); err != nil {
		return err
	}

	defer lib.CloseDatabase()

	server := &http.Server{
		Addr:              net.JoinHostPort(configuration.Host, strconv.Itoa(configuration.Port)),
		Handler:           newHandler(ctx, configuration),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      configuration.RequestTimeout + writeMargin,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}

	return serve(ctx, server, configuration.ShutdownDelay, configuration.ShutdownTimeout)
}

func newHandler(ctx context.Context, configuration config.Config) http.Handler {
	router := lib.NewRouter(
		errorHandler(http.StatusNotFound, "route not found"),
		errorHandler(http.StatusMethodNotAllowed, "method not allowed"),
	)

	router.HandleFunc(http.MethodGet, "/{$}", redirectToDefaultVersion)
	health.Probes(ctx, router)

	v1 := router.Group("/api/v1")
	v1.HandleFunc(http.MethodGet, "/{$}", versionHandler(configuration, "v1"))

	v2 := router.Group("/api/v2")
	v2.HandleFunc(http.MethodGet, "/{$}", versionHandler(configuration, "v2"))

	routes.SetupRoutes(v1, v2)

	return middleware.Chain(router,
		middleware.LoggingMiddleware,
		middleware.Recover,
		middleware.SecurityHeaders,
		middleware.CORS(config.CorsAllowedOrigins()),
		middleware.Timeout(configuration.RequestTimeout),
		middleware.BodyLimit(configuration.MaxBodyBytes),
	)
}

func serve(ctx context.Context, server *http.Server, delay, grace time.Duration) error {
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", server.Addr, err)
	}

	failed := make(chan error, 1)

	go func() {
		failed <- server.Serve(listener)
	}()

	slog.InfoContext(ctx, "service started", slog.String("address", listener.Addr().String()))

	select {
	case err := <-failed:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	slog.Info("shutdown started", slog.Duration("delay", delay), slog.Duration("grace", grace))

	select {
	case err := <-failed:
		return fmt.Errorf("http server: %w", err)
	case <-time.After(delay):
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return errors.Join(fmt.Errorf("shutdown http server: %w", err), server.Close())
	}

	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server: %w", err)
	}

	slog.Info("service stopped")

	return nil
}

func redirectToDefaultVersion(writer http.ResponseWriter, request *http.Request) {
	http.Redirect(writer, request, defaultVersion, http.StatusTemporaryRedirect)
}

func versionHandler(configuration config.Config, api string) http.HandlerFunc {
	version := contracts.VersionResponse{
		Service: configuration.ServiceName,
		Version: configuration.Version,
		API:     api,
	}

	return func(writer http.ResponseWriter, request *http.Request) {
		helpers.RespondJSON(writer, request, http.StatusOK, version)
	}
}

func errorHandler(status int, message string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		helpers.RespondError(writer, request, status, message)
	}
}
