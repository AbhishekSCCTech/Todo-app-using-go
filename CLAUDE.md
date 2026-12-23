# CLAUDE.md — project rules

Project context: @.ack/PROJECT.md · Architecture: @docs/architecture.md · Stories: @docs/stories.md

## Workflow (ack loop)
Every piece of work goes through **Idea → Brainstorm → Prep → Implement → Validate**.
- Notes for each slice live in `docs/slices/<slice>/{brainstorm,prep,validate}.md`.
- Do not write code that Prep did not plan. If scope changes, update `prep.md` first or go back to Brainstorm.
- At the end of a slice, add an entry to `.ack/reconciliation-log.md`.

## Non-negotiable
- **Conventional commits only**: `type(scope): subject (#issue)`. Types: feat, fix, docs, test, refactor, chore, build, ci, perf. Scopes: auth, todo, platform, e2e, load, deploy, docs.
- **Stack is fixed**: Go, go-kit, SQLite (`modernc.org/sqlite`), Valkey (`valkey-go`). Never introduce another language or runtime (no Python, no Node) without asking. Shell scripts and k6 JS (required by k6) are the only exceptions.
- **Gherkin features are the acceptance criteria.** If behaviour changes, update the `.feature` file and `docs/stories.md` in the same change.
- **The OpenAPI spec (`api/*.openapi.yaml`) is the contract.** Keep it in sync with the handlers.

## Strong defaults
- go-kit layering per service: `service.go` (business logic, no HTTP) → `endpoint.go` → `transport_http.go` → middleware.
- No defensive code for cases that cannot happen, no speculative interfaces, no unused config flags.
- Validation happens once, in the service layer. Errors map to HTTP codes in exactly one place (`internal/platform/httpx`).
- Another user's todo returns **404**, never 403, so we don't leak that it exists.
- Tests: table-driven unit tests for services; godog e2e for behaviour.
- Library research order: official docs → repo wiki/examples → source code. Blogs last.
