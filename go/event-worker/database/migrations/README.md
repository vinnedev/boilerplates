# database/migrations

SQL migrations of the service as pairs of `NNNN_<description>.up.sql` and `NNNN_<description>.down.sql`, embedded into the binary by `database/migrations.go`. The first pair creates the table of the example domain, [items](../../services/item/README.md#repositorygo).

`./app migrate` (`make migrate` locally) applies the pending `.up.sql` files in name order, in one transaction under an advisory lock, and records each version in `schema_migrations`. Running it twice or from several replicas is safe. A statement that cannot run inside a transaction needs its own tooling. Naming, reversibility and who runs them are defined in [database](../README.md#migrations).
