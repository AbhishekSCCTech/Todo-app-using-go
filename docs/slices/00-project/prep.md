# Project loop — Prep

Brainstorm: @docs/slices/00-project/brainstorm.md · Stories: @docs/stories.md

## Done in this loop (S0)
- [x] `.ack/PROJECT.md`, `.ack/REFERENCES.md`, `.ack/reconciliation-log.md`
- [x] `CLAUDE.md` (project rules)
- [x] `docs/architecture.md`, `docs/stories.md` (6 auth + 11 todo + 6 platform stories)
- [x] Gherkin: `features/auth/*` (5), `features/todo/*` (6), `features/platform/health.feature`
- [x] `.githooks/commit-msg` (conventional commits), `.gitignore`
- [x] `scripts/github-setup.sh` (labels, 7 milestones, 25 issues)
- [ ] Tools installed (user, winget) → `go mod init`, `Taskfile.yml`, CI workflow (first thing in S1, since CI needs Go code to check)
- [ ] `sh scripts/github-setup.sh` run → issues exist

## Boundaries (do NOT change without going back to Brainstorm)
- 2 services, a database per service, JWT RS256 verified locally.
- Status changes only through complete/reopen.
- `.feature` files are the AC. Implementation follows them, not the other way round.

## Slice order and dependencies
```
S1 auth ──► S2 todo (needs JWT verify + denylist) ──► S3 docs & e2e ──► S4 load ──► S5 deploy ──► S6 validate
```
S3's Swagger work can start inside S1/S2 (each service serves its own spec as it is built). S3 is where the e2e suite is completed.

## Implementation notes decided now
- Module path: `github.com/AbhishekSCCTech/Todo-app-using-go`.
- Config only from env vars:
  - `HTTP_ADDR`, `DB_PATH`, `VALKEY_ADDR`
  - `JWT_PRIVATE_KEY_FILE` (auth), `JWT_PUBLIC_KEY_FILE` (both)
- Deterministic list order: `ORDER BY <field>, created_at DESC, id DESC` (UUID v7 ids are time-ordered).
- `created_at` is stored with millisecond precision so creates in a fast sequence keep their order.
