# Reconciliation log

Write an entry at the end of each loop's **Validate** step. Each entry compares *what we said we'd do* against *what actually happened*.

Format:
```
## <date> — <loop / slice>
- Result: pass | pass-with-gaps | fail
- Gaps / drift:
- Decision: loop back | accept | defer to backlog (#issue)
```

---

## 2026-12-23 — S0 Project loop
- Result: pass-with-gaps
- Gaps / drift: GitHub issues not created yet (gh CLI was missing; installed, but login pending). Go module, Taskfile and CI moved into S1 because they need Go code.
- Decision: accept. Run `scripts/github-setup.sh` once `gh auth login` is done.

## 2026-12-23 — S1 Auth service
- Result: pass-with-gaps (details: @docs/slices/01-auth/validate.md)
- Gaps / drift: stdlib ServeMux instead of gorilla/mux (accepted). Migrations live inside the package (accepted). No live run against Valkey because Docker Desktop can't start containers on this machine.
- Decision: defer the live checks (Valkey token store, /docs in a browser, rate-limit TTL) to S3 e2e. Fixing Docker is now a blocker for S3–S5.

## 2026-12-23 — S2 Todo service
- Result: pass-with-gaps (details: @docs/slices/02-todo/validate.md)
- Gaps / drift: tags model simplified to one `todo_tags` table (accepted). The Valkey cache is not yet exercised live.
- Decision: accept the simplification; defer the live cache check to S3/S4. Brainstorm #11 (stale-cache race) is confirmed by a mutation test.
