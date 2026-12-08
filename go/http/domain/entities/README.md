# Domain Entities

Return to the [module architecture](../../README.md). Related layers: [contracts](../../contracts/README.md), [services](../../services/README.md), and [repositories](../repositories/README.md).

## Role and naming

`domain/entities` contains persisted models used by database repositories. The observed convention is `<resource>.entity.go`, all in the `entities` package. Related entities can have their own files when they represent distinct records.

Map each persisted field to its storage representation. For a relational store, use column tags if the selected adapter reads them. The template uses `db` tags, which `pgx.RowToStructByName` matches against the selected columns. A `json` tag may exist for internal interoperability, but it does not make the entity an API contract. Nullable types use pointers. Dates use `time.Time` or a `time.Time` pointer according to nullability. Sensitive fields must be omitted from public serialization.

## Observed projections

The reference contains projections in the same entity file, such as a password-free variant and a required-field structure used to validate insertion. These projections are acceptable when they represent the same persisted resource and reduce data exposure. Give them explicit names, such as `<Resource>Without<Field>` or `<Resource>NotNull`, only when there is a real need.

Do not put `http.Request`, `http.ResponseWriter`, route rules, database statements, or integration clients in entities. For a different public shape, create or update a [contract](../../contracts/README.md). For reads and writes, declare the interface in [repositories](../repositories/README.md).

## Choices when starting from zero

Use the entity to reflect the schema that actually exists. Do not repeat historical spelling, fields from an unrelated domain, or unnecessary tags simply because they appeared in the reference. Always preserve the distinction between a zero value and absence when it matters for insert, update, or response behavior.
