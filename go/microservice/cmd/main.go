package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/microservice/config"
	"example.com/microservice/helpers"
	"example.com/microservice/lib"
	"example.com/microservice/middleware"
	"example.com/microservice/routes"
	"github.com/gorilla/handlers"
	"github.com/gorilla/mux"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 15 * time.Second
	idleTimeout       = 60 * time.Second
	maxHeaderBytes    = 1 << 20
)

type versionResponse struct {
	Service string `json:"service"`
	Version string `json:"version"`
	API     string `json:"api"`
}

func main() {
	configuration, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid configuration: %v\n", err)
		os.Exit(1)
	}

	lib.InitializeLogger(configuration)
	if err := run(configuration); err != nil {
		lib.Logger.Error().Err(err).Msg("service stopped")
		os.Exit(1)
	}
}

func run(configuration config.Config) error {
	router := mux.NewRouter()
	router.StrictSlash(true)
	notFoundHandler := errorHandler(http.StatusNotFound, "route not found", "not_found")
	methodNotAllowedHandler := errorHandler(http.StatusMethodNotAllowed, "method not allowed", "method_not_allowed")
	router.NotFoundHandler = notFoundHandler
	router.MethodNotAllowedHandler = methodNotAllowedHandler
	router.HandleFunc("/", redirectToV1).Methods(http.MethodGet)

	v1 := router.PathPrefix("/api/v1").Subrouter()
	v1.NotFoundHandler = notFoundHandler
	v1.MethodNotAllowedHandler = methodNotAllowedHandler
	v1.HandleFunc("/", versionHandler(configuration, "v1")).Methods(http.MethodGet)

	v2 := router.PathPrefix("/api/v2").Subrouter()
	v2.NotFoundHandler = notFoundHandler
	v2.MethodNotAllowedHandler = methodNotAllowedHandler
	v2.HandleFunc("/", versionHandler(configuration, "v2")).Methods(http.MethodGet)

	routes.SetupRoutes(v1, v2)

	cors := handlers.CORS(
		handlers.AllowedHeaders([]string{"Content-Type", "X-Request-ID", "X-Correlation-ID"}),
		handlers.AllowedMethods([]string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions}),
		handlers.AllowedOrigins(configuration.AllowedOrigins),
		handlers.MaxAge(600),
	)

	server := &http.Server{
		Addr:              ":" + configuration.Port,
		Handler:           middleware.LoggingMiddleware(cors(router)),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
	}

	serviceContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErrors := make(chan error, 1)

	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	lib.Logger.Info().Str("address", server.Addr).Msg("service started")

	select {
	case <-serviceContext.Done():
		return shutdown(server, configuration.ShutdownTimeout)
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}

		return fmt.Errorf("listen and serve: %w", err)
	}
}

func redirectToV1(writer http.ResponseWriter, request *http.Request) {
	http.Redirect(writer, request, "/api/v1/", http.StatusMovedPermanently)
}

func versionHandler(configuration config.Config, apiVersion string) http.HandlerFunc {
	response := versionResponse{
		Service: configuration.ServiceName,
		Version: configuration.Version,
		API:     apiVersion,
	}

	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		if err := json.NewEncoder(writer).Encode(response); err != nil {
			lib.Logger.Error().Err(err).Msg("write version response")
		}
	}
}

func errorHandler(status int, message, errorCode string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) {
		helpers.RespondError(writer, status, message, errorCode)
	}
}

func shutdown(server *http.Server, timeout time.Duration) error {
	shutdownContext, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	shutdownError := server.Shutdown(shutdownContext)
	if shutdownError != nil {
		_ = server.Close()
	}

	closeError := lib.Close()
	if shutdownError != nil {
		return fmt.Errorf("shutdown server: %w", shutdownError)
	}

	if closeError != nil {
		return fmt.Errorf("close database: %w", closeError)
	}

	lib.Logger.Info().Msg("service stopped")

	return nil
}
