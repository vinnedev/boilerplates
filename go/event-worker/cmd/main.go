package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/vinnedev/boilerplates/go/event-worker/config"
)

const defaultCommand = "worker"

type command func(ctx context.Context, logger *slog.Logger) error

var commands = map[string]command{
	"worker":  runWorker,
	"migrate": runMigrate,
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

	logger, err := newLogger()
	if err != nil {
		return err
	}

	slog.SetDefault(logger)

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

	return selected(ctx, logger)
}
