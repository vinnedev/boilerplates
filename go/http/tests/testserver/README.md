# tests/testserver/

Helper package that builds `./cmd` and runs the binary, so a test reaches the prefixes, middleware, configuration, and shutdown that production uses.

| Function | Use |
| --- | --- |
| `Build(t)` | Compiles the binary into a temporary directory. Skips the test under `go test -short`. |
| `Start(t, binary, environment)` | Runs `serve` on a free port with only the given environment, waits for `GET /ready` by polling, and stops the process when the test ends. |
| `server.Request(t, method, path, body, header)` | Sends one request without following redirects and returns status, headers, and body. |
| `server.Stop(t)` | Sends `SIGTERM` and returns the exit error, to assert a clean shutdown. `server.Terminate(t)` and `server.Wait(t)` are its two halves, for a test that calls the service while it drains. |
| `server.Logs()` | Returns everything the process wrote, to assert what is and is not logged. |
| `Run(t, binary, environment, arguments...)` | Runs a command such as `migrate` to completion and returns its output. |

The process starts in an empty directory with an explicit environment, so a local `.env` or shell variable cannot change the result.

[Test suite](../README.md) · [Entry point](../../cmd/README.md)
