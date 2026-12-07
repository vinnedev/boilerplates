# HTTP Contracts

Return to the [module architecture](../README.md). Related layers: [services](../services/README.md), [entities](../domain/entities/README.md), [repositories](../domain/repositories/README.md), and [helpers](../helpers/README.md).

## Responsibility

`contracts` contains public input and output structures used by HTTP controllers and clients. In the reference, one file groups typed states, nested structures, create and update requests, and list responses for the same subject. Apply the same practice to a new resource in `contracts/<resource>.go`.

A contract can model a request, response, state enum, pagination, or integration payload. JSON tags define the public shape. For partial updates, use pointers when absence has a meaning different from zero, false, or empty text. The `omitempty` tag controls serialization omission. The controller decodes and validates the request. The service receives an already interpreted structure and returns a form that the controller can convert into a response.

## Separation from entities

A contract is not a database entity. Do not automatically expose `domain/entities` over HTTP: internal fields, credentials, audit data, and column names do not necessarily belong to the client. The safe, minimal projection is its own contract even when fields look alike.

The observed error shape lives in `helpers.RestError`, with `message`, `status`, and `error`, and is sent by response helpers. New success contracts must not change that error shape without a compatible API decision.

## Versioning

v1 uses the existing compatible contracts. If v2 genuinely requires an incompatible body, create a sibling contract in `contracts`, such as `contracts/<resource>.v2.go`, and have the v2 controller transform the shared result into it. This file is optional. Do not create it when the public shape does not change. v2 composition is documented in [services](../services/README.md) and [routes](../routes/README.md).

Do not create version directories for contracts when their only purpose is duplicating identical types. Do not include a secret, token, password, persistent signed URL, or infrastructure detail in a public response by default.
