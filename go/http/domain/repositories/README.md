# Repositories

Return to the [module architecture](../../README.md). Related layers: [entities](../entities/README.md), [services](../../services/README.md), [configuration](../../config/README.md), and [shared library](../../lib/README.md).

## Central container

`domain/repositories/repositories.go` gathers interfaces in `Container`. `Options` carries the `Writer` and `Reader` handles, which are `*pgxpool.Pool` values in the template. `New(opts Options)` instantiates each database adapter and assigns it to the corresponding container field. `lib.Repositories()` is the composition point that prepares database access and returns this container to services.

Reads use `Reader` and writes use `Writer`. When topology has one connection, both can point to the same database. Keeping separate options still allows evolution without changing the service.

## Repository per resource

Each persisted resource has the `domain/repositories/<resource>/` directory, with `<resource>.interface.go` and `<resource>.repository.go`. The package ends in `_rep`, as in the reference, for example `<resource>_rep`. The interface accepts `context.Context` for every I/O operation and exposes `domain/entities` types.

The concrete database adapter is private and named `repository`. The public factory is `NewRepository(writer, reader)`, receives the separate connections, and returns the interface consumed by the container. The interface is the service dependency. The private adapter does not cross this boundary.

Observed operations include creation, lookup by identifier, collection lookup, update, and deletion. Historical names are not fully uniform, including older spelling in some lookups. For a new resource, choose correct, consistent names. Preserve an existing name only when compatibility requires it.

## Database access and errors

Queries receive values through parameters, never by concatenating client input. If an update accepts selected fields, the service or repository must restrict keys to a known list before forming a statement. A query with no result must retain its cause so the service and controller can distinguish absence from infrastructure failure. The interface file declares the sentinels of the resource, and the adapter wraps both the sentinel and the driver error, as in `fmt.Errorf("select item %d: %w: %w", id, ErrNotFound, err)`. A unique violation is recognized by its SQLSTATE through `errors.As`, never by message text. Collection queries are ordered and take a limit. In the template, `ListAfter` reads from the reader and `GetByID` reads from the writer, because a client follows the `Location` of a created item before a replica is guaranteed to have it. Send a read to the reader only when a stale answer is acceptable. The `ping` repository keeps the result of its check for one second and lets one check run at a time, so probe traffic cannot occupy the pool.

The repository does not decide HTTP responses or open a connection per operation. It propagates errors with enough diagnostic context without including secrets or sensitive data. [lib](../../lib/README.md) and [config](../../config/README.md) own configuration, transport security, pools, and lifecycle.

## Relationship to versions

v1 and v2 share the entity, interface, and adapter when persistence has not changed. An HTTP contract change does not justify duplicating a repository. A real storage change must be reflected first in the entity and interface, then registered in `Container` and composed by `New`.
