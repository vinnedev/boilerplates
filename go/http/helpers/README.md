# helpers/

Place small operations used by more than one resource here. In the target project, `helpers/utils.go` groups utilities such as JSON response writing. `helpers/validations.go` groups reusable validation and the HTTP error representation. The reference also contains file and value-conversion utilities. Add one only when it has a real caller.

**Error contract.** The reference `RestError` shape contains `message`, `status`, and `error`. When using it, make the HTTP response status match the body field. An invalid ID and a missing record are distinct cases. The controller selects the corresponding error and the helper serializes the response. Validate data before writing headers and handle encoding failures.

| Function | Use |
| --- | --- |
| `RespondJSON(writer, request, status, value)` | Writes a JSON body. A value that cannot be encoded becomes a 500 with the standard error body. |
| `RespondError(writer, request, status, message)` | Writes a `RestError` whose `error` code comes from a status lookup table. |
| `RespondFailure(writer, request, err, known...)` | Answers a `*RequestError` with its own status, a listed `Failure` with its mapped status, an expired deadline with 504, a canceled request with 499, and anything else with 500 and a fixed message after logging the cause. |
| `DecodeJSON(request, destination)` | Requires `application/json`, rejects unknown fields, malformed input, and trailing data, and reports a body above the limit as 413. It decodes with `encoding/json/v2`, so a repeated member, a member name in another case, and invalid UTF-8 are also rejected. |
| `ParseID`, `ParseLimit`, `RequireText` | Return a `*RequestError` with status 400 and a message safe to show. `RequireText` rejects text that is blank or made only of invisible characters, text above the maximum, and control or direction-override characters, which PostgreSQL `TEXT`, log lines, and screens cannot hold safely. |

**Package boundary.** A validation that requires querying the database or interpreting a resource's state belongs to the operation in `services/<resource>/`. Helpers can receive values to validate directly and must be testable in isolation.

[Controllers that use helpers](../services/README.md) · [Helper tests](../tests/helpers/README.md) · [Map](../README.md)
