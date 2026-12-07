# .github/workflows

CI and deploy pipelines of the service. They run the same commands a developer runs locally through the `Makefile`, so a green local run predicts a green pipeline.

| Workflow | Trigger | Jobs |
| --- | --- | --- |
| `ci.yml` | Pull request and push to the default branch | `lint`, `test`, `integration`, `build` |
| `security.yml` | Pull request, push and a weekly schedule | `govulncheck`, `gosec` |
| `deploy-<environment>.yml` | Push to the environment branch or tag | Build and push the image, run migrations, roll out |
| `deploy-<platform>.yml` | Same as above, when a platform needs its own tooling | Platform-specific steps, such as `wrangler` for Cloudflare Containers in `sync-service` |

Back to the [base README](../../README.md#root-files).

## ci.yml

| Job | Steps |
| --- | --- |
| `lint` | `actions/setup-go` with `go-version-file: go.mod`, `test -z "$(gofmt -l .)"`, `go vet ./...`, `golangci-lint run ./...` with the repository `.golangci.yml`. |
| `test` | `go test -race -short ./...`. No Docker needed. |
| `integration` | `go test -race -count=1 ./...` on `ubuntu-latest`, which has Docker for Testcontainers. |
| `build` | `docker build` of the `Dockerfile`, without pushing. |

Rules:

1. `permissions: contents: read` at the top. Jobs that push images or comment get only the extra permission they need.
2. Third-party actions pinned to a full commit SHA.
3. No secrets in the CI workflow. Integration tests use containers with throwaway credentials.
4. `concurrency` with `cancel-in-progress: true` per branch, so a new push cancels the outdated run.

## Deploy

1. The image tag is the commit SHA. `latest` is never deployed.
2. Migrations run as their own step before the rollout, using the [migration rules](../../database/README.md#migrations).
3. Cloud credentials come from OIDC federation (`id-token: write`), never from long-lived keys stored as secrets.
4. The rollout waits for the new revision to be healthy and keeps the previous one available for rollback.
