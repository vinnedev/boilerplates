# helpers/

Place small operations used by more than one resource here. In the target project, `helpers/utils.go` groups utilities such as JSON response writing. `helpers/validations.go` groups reusable validation and the HTTP error representation. The reference also contains file and value-conversion utilities. Add one only when it has a real caller.

**Error contract.** The reference `RestError` shape contains `message`, `status`, and `error`. When using it, make the HTTP response status match the body field. An invalid ID and a missing record are distinct cases. The controller selects the corresponding error and the helper serializes the response. Validate data before writing headers and handle encoding failures.

**Package boundary.** A validation that requires querying the database or interpreting a resource's state belongs to the operation in `services/<resource>/`. Helpers can receive values to validate directly and must be testable in isolation.

[Controllers that use helpers](../services/README.md) · [Helper tests](../tests/helpers/README.md) · [Map](../README.md)
