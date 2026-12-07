# tests/helpers/

Mirror the production files you need to exercise, for example `tests/helpers/utils_test.go` and `tests/helpers/validations_test.go`. Use a table of inputs and expected results when only the data changes between cases.

For a JSON response, use an HTTP response recorder and check the status, content type, and public fields. For validation, cover an accepted value, an invalid value, and cases where a missing value differs from an explicit zero. These tests can exercise the exported functions in `helpers/` directly.

[Helper implementation guide](../../helpers/README.md) · [Test suite](../README.md)
