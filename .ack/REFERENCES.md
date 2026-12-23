# References

Each entry gives a name and URL, says what it is, and gives **the take**: what we draw from it for this project.

## Architecture
- **go-kit examples (stringsvc, addsvc, profilesvc)**: https://github.com/go-kit/examples
  The official go-kit examples.
  **Take:** the Service → Endpoint → Transport layering, and middleware as decorators around the Service interface. `profilesvc` is the closest match to a REST CRUD service.
- **go-kit docs / FAQ**: https://gokit.io/faq/
  **Take:** why the endpoint layer exists, and how transport stays separate from business logic.
- **Database per service pattern**: https://microservices.io/patterns/data/database-per-service.html
  **Take:** auth and todo each own their own SQLite file; the todo service trusts `user_id` from the JWT.

## Data stores
- **SQLite docs: WAL, busy_timeout**: https://www.sqlite.org/wal.html
  **Take:** enable WAL and a busy timeout so concurrent reads don't block writes; keep a single writer per service.
- **modernc.org/sqlite**: https://pkg.go.dev/modernc.org/sqlite
  **Take:** pure-Go driver, so no CGO is needed on Windows or in distroless images.
- **Valkey docs**: https://valkey.io/topics/
  **Take:** commands for TTL keys (SET EX), INCR + EXPIRE rate limiting, and versioned cache keys.
- **valkey-go**: https://github.com/valkey-io/valkey-go
  **Take:** the official client and its command builder API.

## Testing
- **godog (Cucumber for Go)**: https://github.com/cucumber/godog
  **Take:** run the `.feature` files directly as e2e tests against a running stack.
- **k6 test types**: https://grafana.com/docs/k6/latest/testing-guides/test-types/
  **Take:** smoke, average-load, stress, spike, soak and breakpoint scenarios, with thresholds.

## DevOps
- **k3d docs**: https://k3d.io/
  **Take:** a cluster config file, a built-in local registry, and Traefik ingress out of the box.
- **Kustomize**: https://kubectl.docs.kubernetes.io/references/kustomize/
  **Take:** plain YAML base manifests, applied with `kubectl apply -k` (no extra tools).
- **Conventional Commits 1.0**: https://www.conventionalcommits.org/en/v1.0.0/
  **Take:** the commit message format enforced by `.githooks/commit-msg`.
