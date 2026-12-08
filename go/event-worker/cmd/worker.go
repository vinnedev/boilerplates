package main

import (
	"context"
	"log/slog"

	"golang.org/x/sync/errgroup"

	"github.com/vinnedev/boilerplates/go/event-worker/database"
	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
	"github.com/vinnedev/boilerplates/go/event-worker/services/item"
)

func runWorker(ctx context.Context, logger *slog.Logger) error {
	process, err := loadSettings()
	if err != nil {
		return err
	}

	databaseConfig, err := database.DefaultConfig()
	if err != nil {
		return err
	}

	workerConfig, err := broker.DefaultWorkerConfig()
	if err != nil {
		return err
	}

	process.ShutdownGrace = workerConfig.HandlerTimeout + workerConfig.SettleTimeout

	pool, err := database.Connect(ctx, databaseConfig)
	if err != nil {
		return err
	}

	defer pool.Close()

	source, err := newSubscriber(ctx, process.Driver, logger)
	if err != nil {
		return err
	}

	defer closeWithLog(source, "subscriber", logger)

	items := item.NewService(item.NewPostgresRepository(pool), logger)

	router := broker.NewRouter(map[string]broker.Route{
		item.MessageTypeSynced: broker.JSONRoute(items.Sync),
	})

	worker, err := broker.NewWorker(source, router.Handle, workerConfig, logger, item.IsPermanent)
	if err != nil {
		return err
	}

	server := newServer(process, pool, source)
	group, groupCtx := errgroup.WithContext(ctx)

	group.Go(func() error {
		return serve(groupCtx, server, process.ShutdownGrace)
	})

	group.Go(func() error {
		if !process.WorkerEnabled {
			<-groupCtx.Done()

			return nil
		}

		return worker.Run(groupCtx)
	})

	logger.Info("service started",
		slog.String("mode", process.mode()),
		slog.String("driver", process.Driver),
		slog.Int("http_port", process.HTTPPort),
	)

	if err := group.Wait(); err != nil {
		return err
	}

	logger.Info("service stopped")

	return nil
}
