# services/item

Example domain package. It receives `item.synced` and keeps an `items` table in sync with the source system. Replace `item` with your aggregate and keep the five files, their names and their responsibilities. This is the same file set as `services/user` and `services/transcription` in `sync-service`.

| File | Responsibility | Depends on |
| --- | --- | --- |
| `entity.go` | The domain type as the service stores and reasons about it. | Standard library only |
| `errors.go` | Sentinel errors and `IsPermanent`. | `errors` |
| `message.go` | Message type constant, payload DTO with JSON tags, validation and conversion to the entity. | `entity.go`, `errors.go` |
| `repository.go` | `Repository` interface and the PostgreSQL implementation with its SQL. | `pgx/v5` |
| `service.go` | `Service`: the use case, called by the router through `broker.JSONRoute`. | `Repository`, `*slog.Logger` |

Back to [services](../README.md). Wired by [cmd](../../cmd/README.md#composition-order). Tested in [tests/item](../../tests/item/README.md). Persistence patterns in [database](../../database/README.md#idempotent-writes).

The package never imports `services/broker`. It exposes a method with the signature `func(context.Context, SyncMessage) error` and an `IsPermanent(error) bool`, and `cmd` connects both to the worker.

## entity.go

```go
type Item struct {
	ID         string
	Name       string
	PriceCents int64
	UpdatedAt  time.Time
}
```

No JSON or database tags: the entity is not the wire contract. Money is an integer in the smallest unit. Times are UTC.

## errors.go

```go
var (
	ErrInvalidItem  = errors.New("invalid item")
	ErrItemNotFound = errors.New("item not found")
	ErrStaleItem    = errors.New("stale item")
)

var permanentErrors = []error{
	ErrInvalidItem,
}

func IsPermanent(err error) bool {
	for _, permanent := range permanentErrors {
		if errors.Is(err, permanent) {
			return true
		}
	}

	return false
}
```

| Kind | Sentinels | Worker outcome |
| --- | --- | --- |
| Permanent: retrying cannot succeed | `ErrInvalidItem` | Dead-lettered with the reason |
| Logical success: the effect already exists | `ErrStaleItem`, or `ErrItemAlreadyExists` with the insert pattern | Never returned: `service.go` turns it into `nil` |
| Transient: everything else (database down, timeout, deadlock) | none needed | Retried with backoff |

Error strings are lowercase without punctuation ([error strings](https://google.github.io/styleguide/go/decisions#error-strings)). The `permanentErrors` slice is the lookup table: adding a permanent case is one line.

## message.go

```go
const MessageTypeSynced = "item.synced"

const (
	maxIDLength   = 128
	maxNameLength = 200
	maxClockSkew  = 5 * time.Minute
)

type SyncMessage struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	PriceCents int64     `json:"price_cents"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (m SyncMessage) ToItem() (Item, error) {
	id := strings.TrimSpace(m.ID)
	name := strings.TrimSpace(m.Name)

	if id == "" || len(id) > maxIDLength {
		return Item{}, fmt.Errorf("%w: id must have 1 to %d bytes", ErrInvalidItem, maxIDLength)
	}

	if strings.ContainsFunc(id, unicode.IsControl) || strings.ContainsFunc(name, unicode.IsControl) {
		return Item{}, fmt.Errorf("%w: id and name must not contain control characters", ErrInvalidItem)
	}

	if name == "" || utf8.RuneCountInString(name) > maxNameLength {
		return Item{}, fmt.Errorf("%w: name must have 1 to %d characters", ErrInvalidItem, maxNameLength)
	}

	if m.PriceCents < 0 {
		return Item{}, fmt.Errorf("%w: price_cents must not be negative", ErrInvalidItem)
	}

	if m.UpdatedAt.IsZero() {
		return Item{}, fmt.Errorf("%w: updated_at is required", ErrInvalidItem)
	}

	if time.Until(m.UpdatedAt) > maxClockSkew {
		return Item{}, fmt.Errorf("%w: updated_at is more than %s in the future", ErrInvalidItem, maxClockSkew)
	}

	return Item{
		ID:         id,
		Name:       name,
		PriceCents: m.PriceCents,
		UpdatedAt:  m.UpdatedAt.UTC(),
	}, nil
}
```

1. The DTO mirrors the `data` field of the [envelope](../broker/README.md#router-and-envelope) with `snake_case` JSON tags. JSON decoding happens in `broker.JSONRoute`, and a decoding error is already permanent.
2. Validation is the system boundary: every rule that makes the payload unusable returns `ErrInvalidItem` wrapped with the field that failed.
3. Each limit protects something downstream. The id is a primary key and a log value, so it is capped at 128 bytes. Control characters in the id or the name could forge log lines or break the consumers of the table, so they are rejected. The name limit counts characters with `utf8.RuneCountInString`, so a name in a non-Latin script is not cut short by its byte length.
4. `updated_at` more than `maxClockSkew` (5 minutes) in the future is rejected. The repository upserts with a [version guard](../../database/README.md#idempotent-writes) on `updated_at`, so a forged or badly skewed far-future timestamp would win against every later update and freeze the record. The tolerance absorbs ordinary clock drift between the producer and the worker.
5. When a producer sends an identifier as either a number or a string, declare the field as `json.Number` or a small type with `UnmarshalJSON`. Do not decode into `map[string]any`, as `sync-service` did.
6. One DTO per message type and version: `item.synced.v2` gets `SyncMessageV2` and its own `ToItem`.

## repository.go

```go
type Repository interface {
	Upsert(ctx context.Context, value Item) error
	FindByID(ctx context.Context, id string) (Item, error)
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func (r *PostgresRepository) Upsert(ctx context.Context, value Item) error {
	tag, err := r.pool.Exec(ctx, upsertItem, value.ID, value.Name, value.PriceCents, value.UpdatedAt)
	if err != nil {
		return fmt.Errorf("upsert item %s: %w", value.ID, err)
	}

	if tag.RowsAffected() == 0 {
		return ErrStaleItem
	}

	return nil
}
```

1. The interface lists only what `service.go` calls, and it lives in the package that consumes it ([interfaces](https://google.github.io/styleguide/go/decisions#interfaces)). It exists because the service has two implementations in practice: PostgreSQL in production and an in-memory fake in unit tests.
2. SQL lives in package-level `const` strings next to the method, with explicit columns and positional parameters. Never build SQL with `fmt.Sprintf` from input.
3. `upsertItem` is the version-guarded upsert from [database](../../database/README.md#idempotent-writes). `pgx.ErrNoRows` becomes `ErrItemNotFound`.
4. Multi-statement writes use `pgx.BeginFunc`, so commit and rollback cannot be forgotten.
5. The repository never logs. It returns wrapped errors and the worker logs once.

## service.go

```go
type Service struct {
	repository Repository
	logger     *slog.Logger
}

func NewService(repository Repository, logger *slog.Logger) *Service {
	return &Service{repository: repository, logger: logger}
}

func (s *Service) Sync(ctx context.Context, message SyncMessage) error {
	value, err := message.ToItem()
	if err != nil {
		return err
	}

	err = s.repository.Upsert(ctx, value)
	if errors.Is(err, ErrStaleItem) {
		s.logger.InfoContext(ctx, "stale item ignored", slog.String("item_id", value.ID))

		return nil
	}

	return err
}
```

1. One exported method per message type, named after the use case (`Sync`, `Create`, `Delete`), never `Handle` or `Process`.
2. The order is validate, load, decide, act, respond. Logical success becomes `nil` here and nowhere else.
3. External calls (HTTP, storage) go through a small interface injected by the constructor, with their own timeout under the handler context.
4. `NewService` returns the concrete `*Service`. The constructor receives dependencies, never reads configuration.

## Adapting to a new domain

Follow [docs/new-message-type.md](../../docs/new-message-type.md). In short: rename the package and the five files' types, write the migration, pick the [idempotent write pattern](../../database/README.md#idempotent-writes), add the route and the classifier in `cmd`, and copy the tests from [tests/item](../../tests/item/README.md).
