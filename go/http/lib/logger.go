package lib

import (
	"context"
	"io"
	"log/slog"
	"os"
	"slices"

	"github.com/vinnedev/boilerplates/go/http/config"
)

type handlerFactory func(output io.Writer, options *slog.HandlerOptions) slog.Handler

var handlerFactories = map[string]handlerFactory{
	"development": textHandler,
	"dev":         textHandler,
	"local":       textHandler,
}

type requestAttributesKey struct{}

func InitializeLogger(configuration config.Config) *slog.Logger {
	logger := NewLogger(os.Stdout, configuration)
	slog.SetDefault(logger)

	return logger
}

func NewLogger(output io.Writer, configuration config.Config) *slog.Logger {
	factory, ok := handlerFactories[configuration.Environment]
	if !ok {
		factory = jsonHandler
	}

	handler := factory(output, &slog.HandlerOptions{Level: configuration.LogLevel})

	return slog.New(requestHandler{Handler: handler}).With(
		slog.String("service", configuration.ServiceName),
		slog.String("environment", configuration.Environment),
		slog.String("version", configuration.Version),
	)
}

func WithRequestContext(ctx context.Context, attributes ...slog.Attr) context.Context {
	inherited, _ := ctx.Value(requestAttributesKey{}).([]slog.Attr)

	return context.WithValue(ctx, requestAttributesKey{}, append(slices.Clip(inherited), attributes...))
}

type requestHandler struct {
	slog.Handler
}

func (handler requestHandler) Handle(ctx context.Context, record slog.Record) error {
	attributes, _ := ctx.Value(requestAttributesKey{}).([]slog.Attr)
	record.AddAttrs(attributes...)

	return handler.Handler.Handle(ctx, record)
}

func (handler requestHandler) WithAttrs(attributes []slog.Attr) slog.Handler {
	return requestHandler{Handler: handler.Handler.WithAttrs(attributes)}
}

func (handler requestHandler) WithGroup(name string) slog.Handler {
	return requestHandler{Handler: handler.Handler.WithGroup(name)}
}

func jsonHandler(output io.Writer, options *slog.HandlerOptions) slog.Handler {
	return slog.NewJSONHandler(output, options)
}

func textHandler(output io.Writer, options *slog.HandlerOptions) slog.Handler {
	return slog.NewTextHandler(output, options)
}
