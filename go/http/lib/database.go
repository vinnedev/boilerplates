package lib

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vinnedev/boilerplates/go/http/config"
	"github.com/vinnedev/boilerplates/go/http/domain/repositories"
)

var (
	ErrDatabaseNotConnected      = errors.New("database is not connected")
	ErrDatabaseURLMalformed      = errors.New("database url cannot be parsed")
	ErrDatabaseTransportImplicit = errors.New("database url must set sslmode to disable, require, verify-ca or verify-full")
	ErrDatabaseAlreadyConnected  = errors.New("database is already connected")
)

type databaseState struct {
	pools        []*pgxpool.Pool
	repositories *repositories.Container
}

var database atomic.Pointer[databaseState]

func ConnectDatabase(ctx context.Context, configuration config.Database) error {
	state, err := openDatabase(ctx, configuration)
	if err != nil {
		return err
	}

	if !database.CompareAndSwap(nil, state) {
		state.close()

		return ErrDatabaseAlreadyConnected
	}

	return nil
}

func Repositories() (*repositories.Container, error) {
	state := database.Load()
	if state == nil {
		return nil, ErrDatabaseNotConnected
	}

	return state.repositories, nil
}

func UseRepositories(container *repositories.Container) {
	previous := database.Swap(&databaseState{repositories: container})
	if previous == nil {
		return
	}

	previous.close()
}

func CloseDatabase() {
	state := database.Swap(nil)
	if state == nil {
		return
	}

	state.close()
}

func OpenPool(ctx context.Context, url string, configuration config.Database) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, ErrDatabaseURLMalformed
	}

	if downgradesTransport(poolConfig.ConnConfig) {
		return nil, ErrDatabaseTransportImplicit
	}

	poolConfig.MaxConns = configuration.MaxConnections
	poolConfig.MinConns = configuration.MinConnections
	poolConfig.MaxConnLifetime = configuration.MaxConnLifetime
	poolConfig.MaxConnIdleTime = configuration.MaxConnIdleTime
	poolConfig.ConnConfig.ConnectTimeout = configuration.ConnectTimeout
	poolConfig.ConnConfig.RuntimeParams["application_name"] = configuration.ApplicationName

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, configuration.ConnectTimeout)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()

		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil
}

func downgradesTransport(connection *pgx.ConnConfig) bool {
	encrypted := connection.TLSConfig != nil

	return slices.ContainsFunc(connection.Fallbacks, func(fallback *pgconn.FallbackConfig) bool {
		return (fallback.TLSConfig != nil) != encrypted
	})
}

func openDatabase(ctx context.Context, configuration config.Database) (*databaseState, error) {
	writer, err := OpenPool(ctx, configuration.URL, configuration)
	if err != nil {
		return nil, fmt.Errorf("writer: %w", err)
	}

	state := &databaseState{pools: []*pgxpool.Pool{writer}}
	reader := writer

	if configuration.ReaderURL != "" {
		reader, err = OpenPool(ctx, configuration.ReaderURL, configuration)
		if err != nil {
			state.close()

			return nil, fmt.Errorf("reader: %w", err)
		}

		state.pools = append(state.pools, reader)
	}

	state.repositories = repositories.New(repositories.Options{Writer: writer, Reader: reader})

	return state, nil
}

func (state *databaseState) close() {
	for _, pool := range state.pools {
		pool.Close()
	}
}
