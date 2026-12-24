# k6 load tests

k6 scripts for the todo platform: auth (`:8081`) and todo (`:8082`).
Measured results are in [RESULTS.md](RESULTS.md). Raw summaries are in `results/`.

```
load-tests/k6/
  lib/config.js     AUTH_URL / TODO_URL, latency budgets, shared thresholds
  lib/helpers.js    register/login helpers (unique e-mails), auth headers, API wrappers, checks
  smoke.js          1-2 VUs, ~20 s, every endpoint once per iteration
  scenarios.js      9 load scenarios (health ... stress), run one, several or all
  results/          --summary-export JSON + console output of the recorded runs
```

## Prerequisites
- k6 v0.50 or newer. Recorded with k6 v2.4.0. On Windows: `winget install k6`, then add `C:\Program Files\k6` to PATH.
- Both services running. `make run-auth` + `make run-todo`, or `docker compose up -d --build`, or `make deploy` with port-forwards. The todo service also needs Valkey (it keeps working without it, see AC-019).
- Run from the repo root.

## Running

| What | k6 command | Makefile form |
|---|---|---|
| Smoke | `k6 run load-tests/k6/smoke.js` | `make k6` (SCRIPT defaults to `smoke.js`) |
| All scenarios, in sequence (~5.5 min) | `k6 run load-tests/k6/scenarios.js` | `make k6 SCRIPT=scenarios.js` |
| One scenario | `k6 run -e SCENARIO=mixed load-tests/k6/scenarios.js` | `SCENARIO` is not forwarded by the Makefile target; use the k6 form |
| Several | `k6 run -e SCENARIO=crud,mixed load-tests/k6/scenarios.js` | k6 form |
| Other hosts | add `-e AUTH_URL=http://host:8081 -e TODO_URL=http://host:8082` | `make k6 AUTH_URL=... TODO_URL=...` |
| Save results | add `--summary-export load-tests/k6/results/<name>.json` | k6 form |

`make` is often missing on Windows. The Makefile target simply runs
`k6 run -e AUTH_URL=$(AUTH_URL) -e TODO_URL=$(TODO_URL) load-tests/k6/$(SCRIPT)`.

The exit code is `0` when every threshold passes and `99` when a threshold is crossed.
That makes the scripts usable as a CI gate.

## Scenarios (`scenarios.js`)

With `SCENARIO=all` (the default), the scenarios run one after another, each
started with `startTime`, 2 s apart (`GAP_S`). Every request is tagged with the
built-in `scenario` tag, so the thresholds and the summary report each scenario separately.

| Scenario | Executor, defaults | Workload | What it measures |
|---|---|---|---|
| `health` | constant-vus 10 VUs, 20 s | `GET /healthz` + `/readyz` on both services | Baseline HTTP and readiness latency (readyz pings SQLite) |
| `registration` | constant-vus 4 VUs, 20 s | `POST /v1/auth/register` with unique e-mails. Every 5th iteration repeats the e-mail and expects 409 `email_taken` | bcrypt hashing (cost 10) + SQLite INSERT throughput |
| `auth` | constant-vus 5 VUs, 20 s | login (bcrypt compare), then 3x `GET /v1/auth/validate` + 1x `GET /v1/auth/me` | Login throughput and JWT verification cost |
| `crud` | constant-vus 10 VUs, 30 s | create, get, list, patch title, patch completed, delete, get again (expects 404) | Full todo life cycle: write transactions with a history row, cache invalidation |
| `mixed` | constant-vus 20 VUs, 30 s | ~80% reads (list with varied filter/sort/page queries 70%, get by id 30%) and ~20% writes (patch 40%, create 30%, delete 30%) for the `USERS` setup accounts | Realistic concurrent traffic. Reads and writes are tagged `op:read` / `op:write` |
| `invalid` | constant-vus 5 VUs, 20 s | malformed JSON, bad e-mail, short password, unknown login, no/bad token, blank/201-char title, empty patch, bad query params, non-numeric id, missing id | Error paths under load. Every response must be the expected 4xx with the right `error.code` |
| `sustained` | constant-vus 25 VUs, 45 s | same as `mixed` | Steady load held longer. Looks for latency drift and resource growth |
| `spike` | ramping-vus 5 → 100 in 5 s, hold 20 s, back to 5 | same as `mixed` | Behaviour on a sudden burst and recovery afterwards |
| `stress` | ramping-vus 0 → 50 → 100 → 200, hold 10 s, ramp down | same as `mixed` | Degradation beyond the comfortable level (SQLite single-writer lock, CPU) |

Each VU waits a random 0-`THINK_MS` ms (default 300) between iterations.
`-e THINK_MS=0` removes the pause and turns any scenario into a maximum-throughput test.

### setup() / teardown()
- `setup()` checks `/healthz` on both services and aborts the test if one is down.
  When an authenticated scenario is selected, it then registers `USERS` (20)
  accounts and logs them in, and seeds `SEED_TODOS` (10) todos per account
  (every 2nd one completed, every 3rd one has "milk" in the description so `q=milk` matches).
- VUs are spread over the setup users (`(VU-1) % USERS`), so several VUs share a user at high VU counts.
- `teardown()` deletes every todo owned by the setup users: the seeded ones plus
  the ones `mixed`/`sustained`/`spike`/`stress` created and did not delete.
  `crud` deletes its own todos in each iteration. `smoke.js` does the same for its setup account.
- **Accounts cannot be deleted.** The API has no delete-user endpoint (out of scope),
  so each run leaves its test accounts in `auth.db`. E-mails are unique per run
  (`k6-<prefix>-<run id>-<vu>-<n>@k6.example.com`), so repeated runs never collide.
  To start clean, delete the SQLite files or volumes.

## Configuration (`-e NAME=value`)

| Variable | Default | Used by |
|---|---|---|
| `AUTH_URL`, `TODO_URL` | `http://localhost:8081`, `http://localhost:8082` | all |
| `SCENARIO` | `all` | scenarios.js (`all` or a comma list) |
| `VUS`, `DURATION` | `2`, `20s` | smoke.js |
| `HEALTH_VUS`/`HEALTH_DURATION` | `10` / `20s` | health |
| `REG_VUS`/`REG_DURATION` | `4` / `20s` | registration |
| `AUTH_VUS`/`AUTH_DURATION` | `5` / `20s` | auth |
| `CRUD_VUS`/`CRUD_DURATION` | `10` / `30s` | crud |
| `MIXED_VUS`/`MIXED_DURATION` | `20` / `30s` | mixed |
| `INVALID_VUS`/`INVALID_DURATION` | `5` / `20s` | invalid |
| `SUSTAINED_VUS`/`SUSTAINED_DURATION` | `25` / `45s` | sustained |
| `SPIKE_BASE_VUS`, `SPIKE_VUS`, `SPIKE_HOLD` | `5`, `100`, `20s` | spike |
| `STRESS_MAX_VUS`, `STRESS_HOLD` | `200`, `10s` | stress (stages at 1/4, 1/2 and the full value) |
| `USERS`, `SEED_TODOS` | `20`, `10` | setup() |
| `THINK_MS` | `300` | max random pause per iteration |
| `GAP_S` | `2` | pause between scenarios with `SCENARIO=all` |
| `P95_FAST_MS`/`P99_FAST_MS` | `50`/`100` | latency budget: health |
| `P95_API_MS`/`P99_API_MS` | `200`/`500` | latency budget: crud, mixed, invalid, sustained |
| `P95_BCRYPT_MS`/`P99_BCRYPT_MS` | `1000`/`2000` | latency budget: registration, auth |
| `P95_OVERLOAD_MS`/`P99_OVERLOAD_MS` | `1500`/`3000` | latency budget: spike, stress |
| `LOAD_PASSWORD`, `EMAIL_DOMAIN` | `k6-load-test-pw`, `k6.example.com` | generated accounts |

Example of a heavier stress run to find the breaking point:
`k6 run -e SCENARIO=stress -e STRESS_MAX_VUS=400 -e THINK_MS=0 load-tests/k6/scenarios.js`.

## Thresholds and rationale

Every scenario has these thresholds, filtered by its `scenario` tag:

- `http_req_failed{scenario:X}`: `rate<0.01`. Less than 1% of requests may fail.
  Requests that are *supposed* to return 4xx (invalid input, duplicate e-mail,
  get-after-delete, missing token) pass `responseCallback: http.expectedStatuses(<code>)`.
  They count as expected responses, not failures. An unexpected 4xx or any 5xx still counts as a failure.
- `checks{scenario:X}`: `rate>0.99`. The checks cover status codes, `error.code`, and the response body shape.
- `http_req_duration{scenario:X}`: `p(95)` and `p(99)` limits by workload class.
  Mixed-type scenarios also have `p(95)` limits on `op:read` and `op:write` separately.
- Global `http_req_failed rate<0.01` and `checks rate>0.99` (this includes setup/teardown requests).
- `smoke.js` additionally requires `checks rate==1.0` (a smoke test tolerates no failure).

| Class | p95 / p99 | Why |
|---|---|---|
| fast (health) | 50 / 100 ms | No DB write, no crypto. Anything slower on localhost means the process is starved |
| api (todo CRUD/list, invalid) | 200 / 500 ms | An interactive API should answer within 200 ms for 95% of calls. Local SQLite + cache calls take single-digit ms, so this leaves room for a slower machine or container overhead |
| bcrypt (register, login) | 1000 / 2000 ms | bcrypt cost 10 takes ~50-100 ms of CPU by design. With several VUs on a few cores, requests queue. A one-second login is the usual tolerance |
| overload (spike, stress) | 1500 / 3000 ms | Queueing is expected above the comfortable level. These limits define "degraded but usable": no errors, and most requests still well under 2 s |

The limits are SLO-style targets chosen before the runs, not fitted to the measured numbers.
They can be changed per run with the `P95_*`/`P99_*` variables.
