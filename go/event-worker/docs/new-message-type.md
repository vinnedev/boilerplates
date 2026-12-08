# Recipe: new message type

Steps to consume a new message type end to end. The example adds `order.placed` with a new `order` domain. For a type in an existing domain, skip the steps that create files that already exist.

Back to [docs](README.md).

## 1. Agree on the contract

Write down, with the producer team, the envelope `type`, the `data` fields with types and units, which field identifies the aggregate, and which field orders versions (`updated_at` or `version`). The envelope rules are in [services/broker](../services/broker/README.md#router-and-envelope).

```json
{
  "id": "5f7c...",
  "type": "order.placed",
  "occurred_at": "2026-12-07T18:30:00Z",
  "data": { "id": "ord-1", "customer_id": "cus-9", "total_cents": 15990, "placed_at": "2026-12-07T18:29:59Z" }
}
```

## 2. Pick the idempotency pattern

Use the table in [database](../database/README.md#idempotent-writes). An order placed once and never updated fits the insert with a natural key: `ON CONFLICT (id) DO NOTHING` and `ErrOrderAlreadyExists` treated as success.

## 3. Write the migration

Add `database/migrations/NNNN_create_orders.up.sql` and `.down.sql`, following the [migration rules](../database/README.md#migrations), and apply it locally with `make migrate`.

## 4. Create the domain package

Create `services/order/` with the five files described in [services/item](../services/item/README.md):

| File | Content for `order.placed` |
| --- | --- |
| `entity.go` | `Order` with `ID`, `CustomerID`, `TotalCents`, `PlacedAt`. |
| `errors.go` | `ErrInvalidOrder` (permanent), `ErrOrderAlreadyExists` (logical success), `IsPermanent`. |
| `message.go` | `const MessageTypePlaced = "order.placed"`, `PlacedMessage` DTO and `ToOrder()` with validation. |
| `repository.go` | `Repository` with `Insert` and `FindByID`, and `PostgresRepository`. |
| `service.go` | `Service.Place(ctx, PlacedMessage) error`, turning `ErrOrderAlreadyExists` into `nil`. |

## 5. Wire it in cmd

Add the service, one route and one classifier in `runWorker`, in `cmd/worker.go` ([composition order](../cmd/README.md#composition-order)). A handler that needs the envelope `id`, for the inbox pattern, uses `broker.EnvelopeRoute` instead of `broker.JSONRoute`:

```go
orders := order.NewService(order.NewPostgresRepository(pool), logger)

router := broker.NewRouter(map[string]broker.Route{
	item.MessageTypeSynced:  broker.JSONRoute(items.Sync),
	order.MessageTypePlaced: broker.JSONRoute(orders.Place),
})

worker, err := broker.NewWorker(source, router.Handle, workerConfig, logger, item.IsPermanent, order.IsPermanent)
```

## 6. Route the messages to the worker

Make the transport deliver the new type: bind the routing key on AMQP, subscribe to the topic on Kafka, or point the producer at the queue or topic the worker reads. Record the change in the driver variables in `.env.example`.

## 7. Test

Copy [tests/item](../tests/item/README.md) to `tests/order/` and adapt: every invalid field in `message_test.go`, duplicate handling in `service_test.go`, the real insert in `repository_test.go`, and one flow test through the memory driver. Run the [commands](../tests/README.md#commands).

## 8. Check

- [ ] `order` imports neither `services/broker` nor a driver.
- [ ] A duplicate delivery produces no second effect and no error.
- [ ] An invalid payload is dead-lettered on the first attempt.
- [ ] A database outage is retried, then dead-lettered after `RETRY_MAX_ATTEMPTS`.
- [ ] `make check` passes: lint with `0 issues`, `govulncheck` clean and every test green with `-race`.
