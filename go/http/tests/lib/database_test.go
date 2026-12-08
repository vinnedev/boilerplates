package lib_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vinnedev/boilerplates/go/http/config"
	"github.com/vinnedev/boilerplates/go/http/domain/repositories"
	ping_rep "github.com/vinnedev/boilerplates/go/http/domain/repositories/ping"
	"github.com/vinnedev/boilerplates/go/http/lib"
	"github.com/vinnedev/boilerplates/go/http/tests/testdatabase"
)

func TestRepositoriesLifecycle(t *testing.T) {
	t.Cleanup(lib.CloseDatabase)

	if _, err := lib.Repositories(); !errors.Is(err, lib.ErrDatabaseNotConnected) {
		t.Errorf("Repositories() before connecting error = %v, want %v", err, lib.ErrDatabaseNotConnected)
	}

	container := &repositories.Container{}
	lib.UseRepositories(container)

	got, err := lib.Repositories()
	if err != nil {
		t.Fatalf("Repositories() error = %v, want nil", err)
	}

	if got != container {
		t.Errorf("Repositories() = %p, want the installed container %p", got, container)
	}

	lib.CloseDatabase()

	if _, err := lib.Repositories(); !errors.Is(err, lib.ErrDatabaseNotConnected) {
		t.Errorf("Repositories() after closing error = %v, want %v", err, lib.ErrDatabaseNotConnected)
	}
}

func TestOpenPoolRejectsUnsafeURL(t *testing.T) {
	const (
		head   = "S3cr3t"
		tail   = "Value"
		secret = head + tail
	)

	tests := []struct {
		name    string
		url     string
		wantErr error
	}{
		{name: "invalid_port", url: "postgres://app:" + secret + "@localhost:not-a-port/app", wantErr: lib.ErrDatabaseURLMalformed},
		{name: "keyword_form_with_spaces", url: "host=127.0.0.1 user=app password = " + secret + " sslmode=verify_full", wantErr: lib.ErrDatabaseURLMalformed},
		{name: "unescaped_at_sign", url: "postgres://app:" + head + "@" + tail + "@127.0.0.1:5432/app?sslmode=verify_full", wantErr: lib.ErrDatabaseURLMalformed},
		{name: "single_slash", url: "postgres:/app:" + head + ":" + tail + "@127.0.0.1:5432/app", wantErr: lib.ErrDatabaseURLMalformed},
		{name: "truncated_at_comment", url: "postgres://app:" + head, wantErr: lib.ErrDatabaseURLMalformed},
		{name: "sslmode_omitted", url: "postgres://app:" + secret + "@127.0.0.1:5432/app", wantErr: lib.ErrDatabaseTransportImplicit},
		{name: "sslmode_prefer", url: "postgres://app:" + secret + "@127.0.0.1:5432/app?sslmode=prefer", wantErr: lib.ErrDatabaseTransportImplicit},
		{name: "sslmode_allow", url: "postgres://app:" + secret + "@127.0.0.1:5432/app?sslmode=allow", wantErr: lib.ErrDatabaseTransportImplicit},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PGSSLMODE", "")

			_, err := lib.OpenPool(t.Context(), tt.url, config.Database{MaxConnections: 1, ConnectTimeout: time.Second})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("OpenPool() error = %v, want %v", err, tt.wantErr)
			}

			for _, fragment := range []string{head, tail} {
				if strings.Contains(err.Error(), fragment) {
					t.Errorf("OpenPool() error = %q, want no part of the password", err)
				}
			}
		})
	}
}

func TestOpenPoolAcceptsExplicitTransport(t *testing.T) {
	for _, mode := range []string{"disable", "require", "verify-ca", "verify-full"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()

			_, err := lib.OpenPool(ctx, "postgres://app@127.0.0.1:1/app?sslmode="+mode, config.Database{MaxConnections: 1, ConnectTimeout: time.Second})
			if err == nil || errors.Is(err, lib.ErrDatabaseTransportImplicit) || errors.Is(err, lib.ErrDatabaseURLMalformed) {
				t.Errorf("OpenPool() with sslmode=%s error = %v, want only the connection failure", mode, err)
			}
		})
	}
}

func TestPingCoalescesConcurrentChecks(t *testing.T) {
	const callers = 50

	pool := testdatabase.Connect(t, testdatabase.Start(t))
	repository := ping_rep.NewRepository(pool, pool)
	before := pool.Stat().AcquireCount()

	failures := make(chan error, callers)

	for range callers {
		go func() {
			failures <- repository.Check(t.Context())
		}()
	}

	for range callers {
		if err := <-failures; err != nil {
			t.Errorf("Check() error = %v, want nil", err)
		}
	}

	if got := pool.Stat().AcquireCount() - before; got != 1 {
		t.Errorf("Check() from %d callers acquired %d connections, want 1", callers, got)
	}
}

func TestConnectDatabase(t *testing.T) {
	url := testdatabase.Start(t)
	configuration := testdatabase.Config(url)
	configuration.ReaderURL = url

	t.Cleanup(lib.CloseDatabase)

	if err := lib.ConnectDatabase(t.Context(), configuration); err != nil {
		t.Fatalf("ConnectDatabase() error = %v, want nil", err)
	}

	if err := lib.ConnectDatabase(t.Context(), configuration); !errors.Is(err, lib.ErrDatabaseAlreadyConnected) {
		t.Errorf("ConnectDatabase() twice error = %v, want %v", err, lib.ErrDatabaseAlreadyConnected)
	}

	container, err := lib.Repositories()
	if err != nil {
		t.Fatalf("Repositories() error = %v, want nil", err)
	}

	if err := container.Ping.Check(t.Context()); err != nil {
		t.Errorf("Ping.Check() error = %v, want nil", err)
	}

	lib.UseRepositories(&repositories.Container{})

	if _, err := container.Items.ListAfter(t.Context(), 0, 1); err == nil {
		t.Error("Items.ListAfter() after replacing the container error = nil, want the released pools to refuse")
	}
}
