# .github/workflows

CI of the service. It runs the same commands a developer runs locally through the `Makefile`, so a green `make check` predicts a green pipeline.

`ci.yml` and `../dependabot.yml` ship with the template. Deploy workflows depend on the platform and are added by the service, following the [deploy guidance](#deploy) below.

| Workflow | Trigger | Jobs |
| --- | --- | --- |
| `ci.yml` | Push to `main`, every pull request, manual dispatch and a weekly schedule (`17 6 * * 1`, Monday 06:17 UTC) | `lint`, `vulnerabilities`, `test`, `image` |

Back to the [base README](../../README.md#root-files).

## ci.yml

| Job | Steps |
| --- | --- |
| `lint` | `actions/setup-go` with `go-version-file: go.mod`, then `golangci/golangci-lint-action` with golangci-lint `v2.15.0` and the repository `.golangci.yml`. |
| `vulnerabilities` | `go mod verify`, then `go tool govulncheck ./...`, the version pinned by the `tool` directive in `go.mod`. |
| `test` | `go build ./...`, then `go test -race -count=1 ./...` on `ubuntu-latest`, which has Docker for Testcontainers. Unit and integration tests run together. |
| `image` | `docker build` of the `Dockerfile` with `APP_VERSION` set to the commit SHA, without pushing. |

The weekly schedule reruns everything on an unchanged branch, so a newly published vulnerability in a dependency shows up without waiting for the next change.

## dependabot.yml

`.github/dependabot.yml` opens weekly update pull requests for four ecosystems, each from the repository root:

| Ecosystem | Updates |
| --- | --- |
| `gomod` | Go modules, grouped into one pull request (`go-modules`). |
| `docker` | Base images and digests in the `Dockerfile`. |
| `docker-compose` | Images and digests in the `docker-compose*.yml` files. |
| `github-actions` | Action commit SHAs in the workflows. |

Pinning by digest or SHA keeps builds reproducible, and Dependabot keeps those pins from going stale. The CI run on each update pull request is what accepts it. The digest in `tests/testdatabase/postgres.go` and the default images of the driver tests are Go constants that Dependabot does not read, so update them together with the compose file of the same image.

Rules the workflow follows:

1. `permissions: contents: read` at the top. A job that pushes images or comments gets only the extra permission it needs.
2. Every action pinned to a full commit SHA, never to a tag.
3. `actions/checkout` with `persist-credentials: false`, so later steps cannot reuse the token.
4. No secrets in the CI workflow. Integration tests use containers with throwaway credentials.
5. `concurrency` grouped by ref with `cancel-in-progress: true`, so a new push cancels the outdated run.
6. A `timeout-minutes` on every job.

## Deploy

Guidance for the `deploy-<environment>.yml` or `deploy-<platform>.yml` workflows the service adds, such as one that runs `wrangler` for Cloudflare Containers as `sync-service` does.

1. The image tag is the commit SHA. `latest` is never deployed.
2. Migrations run as their own step before the rollout, with the same image and the `migrate` command, following the [migration rules](../../database/README.md#migrations).
3. Cloud credentials come from OIDC federation (`id-token: write`), never from long-lived keys stored as secrets.
4. The rollout waits for the new revision to be healthy and keeps the previous one available for rollback.
