# database/migrations

SQL migrations of the service as pairs of `NNNN_<description>.up.sql` and `NNNN_<description>.down.sql`, embedded into the binary by `database/migrations.go`. Naming, reversibility and who runs them are defined in [database](../README.md#migrations). The first pair creates the table of the example domain, [items](../../services/item/README.md#repositorygo).
