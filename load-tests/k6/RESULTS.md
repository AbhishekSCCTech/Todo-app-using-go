# k6 load-test results

Recorded 2026-12-24 by the tester (T-008), with k6 v2.4.0. All numbers below are
copied from the k6 end-of-test summaries. The raw data is in `results/<name>.json`
(`--summary-export`) and `results/<name>.txt` (console output). Nothing is estimated
except the "RPS" column, which is explained under the table.

## Environment

| Item | Value |
|---|---|
| Machine | Windows 11 Pro (10.0.26300), 8 logical CPUs, single developer laptop |
| Services | Native Windows binaries built from the working tree at `522d5ee` (+ uncommitted todo-service edits in progress), `go build` |
| Addresses | auth `127.0.0.1:18081`, todo `127.0.0.1:18082` (loopback, no container network) |
| Storage | SQLite (modernc.org/sqlite, pure Go), WAL mode, `busy_timeout=5000`, fresh temp DB files per session |
| Cache | **miniredis** (in-process RESP server, Valkey protocol) on `127.0.0.1:16379`, **not a real Valkey**. Docker on this machine cannot start containers |
| Config | `JWT_SECRET` shared, `JWT_TTL=2h`, `CACHE_TTL=5m`, `LOG_LEVEL=warn` |
| Load generator | k6 on the **same machine**, so it competes with the services for CPU |
| Think time | random 0-300 ms per iteration (`THINK_MS=300`) unless stated otherwise |

These numbers describe this laptop setup. They are not a capacity statement for
the k3d deployment or for production. Loopback removes network latency, and k6
shares the CPU with the services under test.

## Results per scenario (each scenario run on its own)

Command: `k6 run -e SCENARIO=<name> -e AUTH_URL=http://127.0.0.1:18081 -e TODO_URL=http://127.0.0.1:18082 --summary-export load-tests/k6/results/<name>.json load-tests/k6/scenarios.js`
(smoke: `load-tests/k6/smoke.js`). Latency columns are for the scenario's own
requests (`http_req_duration{scenario:<name>}`), in milliseconds.

| Scenario | VUs | Duration | Requests | RPS | p50 | p95 | p99 | max | Errors | Checks | Thresholds |
|---|---|---|---|---|---|---|---|---|---|---|---|
| smoke | 2 | 20 s | 864 | 41.6 | 0.53 | 67.93 | 79.74 | 110.0 | 0 / 869 (0.00%) | 1508/1508 | PASS (5/5) |
| health | 10 | 20 s | 5,364 | 265.0 | 0.53 | 1.14 | 1.30 | 21.9 | 0 (0.00%) | 5364/5364 | PASS (6/6) |
| registration | 4 | 20 s | 370 | 18.4 | 91.55 | 132.87 | 158.11 | 189.2 | 0 (0.00%) | 740/740 | PASS (6/6) |
| auth | 5 | 20 s | 2,180 | 108.9 | 0.51 | 87.84 | 120.15 | 152.8 | 0 (0.00%) | 2616/2616 | PASS (6/6) |
| crud | 10 | 30 s | 13,041 | 404.7 | 1.07 | 3.16 | 10.29 | 63.5 | 0 (0.00%) | 14904/14904 | PASS (6/6) |
| mixed | 20 | 30 s | 3,969 | 136.7 | 1.58 | 8.24 | 20.08 | 50.7 | 0 (0.00%) | 3969/3969 | PASS (8/8) |
| invalid | 5 | 20 s | 6,342 | 291.5 | ~0 | 62.23 | 69.00 | 125.3 | 0 (0.00%) | 12684/12684 | PASS (6/6) |
| sustained | 25 | 45 s | 7,472 | 167.5 | 1.44 | 3.21 | 16.06 | 56.1 | 0 (0.00%) | 7472/7472 | PASS (8/8) |
| spike | 5 → 100 → 5 | 50 s | 16,940 | 330.7 | 0.96 | 8.03 | 81.49 | 797.7 | 0 (0.00%) | 16940/16940 | PASS (8/8) |
| stress | 0 → 50 → 100 → 200 | 60 s | 41,030 | 649.0 | 1.10 | 17.40 | 83.65 | 2008.4 | 0 (0.00%) | 41030/41030 | PASS (8/8) |
| **stress, breakpoint** (`STRESS_MAX_VUS=400 THINK_MS=0`) | 0 → 100 → 200 → 400 | 60 s | 146,211 | 2,239.7 | 2.17 | 234.27 | **2,165.44** | **5,464.0** | **396 (0.27%)** | 145815/146211 (99.73%) | **FAIL (1 of 8)** |

- **RPS** is k6's `http_reqs` rate for the whole test. It includes the setup/teardown requests and the setup time in the denominator, so it is slightly lower than the rate during the scenario window.
- **Errors** counts `http_req_failed`: unexpected statuses only. The intended 4xx responses in `invalid`, the duplicate-registration 409s and the get-after-delete 404s are registered with `expectedStatuses` and are not counted.
- On Windows the k6 timer often reports sub-millisecond loopback calls as `0s`, so a p50 shows as `~0` when most requests are local 4xx rejections (`invalid`).

### Read vs write latency (op tags, ms)

| Scenario | read p95 | read p99 | write p95 | write p99 | write max |
|---|---|---|---|---|---|
| mixed (20 VUs) | 7.84 | 19.82 | 8.70 | 20.26 | 27.7 |
| sustained (25 VUs) | 2.85 | 14.98 | 4.10 | 18.28 | 47.8 |
| spike (100 VUs peak) | 7.51 | 79.03 | 11.55 | 103.90 | 797.7 |
| stress (200 VUs peak) | 16.62 | 83.62 | 20.11 | 82.88 | 2,008.4 |
| stress breakpoint (400 VUs, no think time) | 152.90 | 230.80 | **2,152.32** | **5,075.17** | **5,464.0** |

## Full run: all nine scenarios in one k6 process

Command: `k6 run -e AUTH_URL=... -e TODO_URL=... --summary-export load-tests/k6/results/all.json load-tests/k6/scenarios.js`.
Wall time: 12:35:08 → 12:40:24, about 5 min 17 s plus setup and teardown.
**Total 98,420 requests, 0 failed (0.00%), 104,933/104,933 checks, all 46 thresholds passed, exit code 0.**
Teardown deleted 1,236 todos.

| Scenario | Requests | p50 | p95 | p99 | max | Errors |
|---|---|---|---|---|---|---|
| health | 5,392 | 0.55 | 1.20 | 1.68 | 20.5 | 0 |
| registration | 352 | 90.18 | 139.65 | 200.81 | 362.6 | 0 |
| auth | 1,925 | 0.52 | 109.31 | 133.61 | 161.6 | 0 |
| crud | 11,998 | 1.63 | 13.22 | 44.78 | 577.4 | 0 |
| mixed | 3,921 | 2.33 | 3.88 | 11.52 | 28.5 | 0 |
| invalid | 5,600 | 0.52 | 85.33 | 128.70 | 175.6 | 0 |
| sustained | 7,353 | 1.79 | 4.07 | 31.24 | 128.5 | 0 |
| spike | 16,960 | 1.71 | 17.78 | 72.79 | 197.3 | 0 |
| stress | 43,301 | 0.61 | 9.14 | 40.68 | 274.9 | 0 |

## Interpretation

1. **The todo API is fast at normal load.** At 10-25 concurrent users (crud, mixed, sustained), p95 is 3-8 ms and p99 is 10-31 ms, roughly 25x inside the 200 ms budget. Reads and writes are close (sustained: read p95 2.85 ms, write p95 4.10 ms). Every write is a SQLite transaction with a history row plus a cache invalidation.
2. **bcrypt sets the auth service's limits, by design.** A register takes ~90 ms at p50 (bcrypt cost 10 + INSERT), so 4 VUs reach only ~18 registrations/s. In the `auth` scenario the median is 0.5 ms (JWT validate and `/me`), and the p95/p99 of 88/120 ms are the login calls (1 request in 5). In `invalid`, the 62-85 ms p95 comes from the unknown-user login: the service runs a dummy bcrypt compare there so unknown and wrong-password logins take the same time (timing-attack protection, AC-004). None of this is a defect. It means login and register capacity grows with CPU cores, not with DB tuning.
3. **Spike: absorbed without errors.** Going from 5 to 100 VUs in 5 s raised p99 to ~80 ms, with a single 798 ms write outlier, and caused 0 errors. p95 stayed at 8 ms.
4. **Stress (200 VUs, default think time): no errors, but write tail latency starts to show.** p95 is 17 ms and p99 84 ms, and the slowest write took 2.0 s. That is the first sign of writers queueing on SQLite's single write lock. In the combined run the same stress level showed a 275 ms max, so the tail varies from run to run.
5. **Breakpoint (400 VUs, no think time, ~2,240 req/s): SQLite write locking becomes visible and some writes fail.** Reads stayed usable (p95 153 ms, p99 231 ms). Writes degraded sharply: p95 2.15 s, p99 5.08 s, max 5.46 s. **396 writes (1.3% of 29,598 writes, 0.27% of all requests) failed with HTTP 500 `internal_error`.** The todo log has exactly 396 matching `database is locked (5) (SQLITE_BUSY)` lines. The failed requests averaged ~5.1 s, so they waited out the whole `busy_timeout=5000` before giving up. Cause:
   - `database/sql` opens an unbounded number of connections, so hundreds of goroutines each hold a connection and compete for SQLite's single writer lock.
   - SQLite's busy handler polls with sleeps rather than queueing fairly, so a few unlucky writers starve past 5 s.
   - Transactions start as `BEGIN` (deferred).

   The `op:write` p95 < 1500 ms threshold failed. The overall error rate (0.27%) and checks (99.73%) still passed their thresholds. Reported as finding BUG-2-1 in `.ack/TEST-REPORTS/2026-12-24-R2.md`. Typical mitigations, for the developers to decide: serialize writes through one connection (`SetMaxOpenConns(1)` on a write pool, or a separate read pool), `_txlock=immediate`, `PRAGMA synchronous=NORMAL` in WAL mode, and/or retry `SQLITE_BUSY` before returning 500, or map it to 503 + `Retry-After` instead of 500.
6. **Steady state is stable.** Over 45 s at 25 VUs, nothing drifted: p95 3.2 ms, max 56 ms, 0 errors. Process memory after every run in this session, including the 400-VU breakpoint run: todo 58 MB, auth 30 MB.
7. **Caveats.**
   - Cache: the runs used miniredis, not Valkey. miniredis does not expire keys in real time (TTL advances only in tests), so its 384 MB of memory at the end is a stand-in artefact and says nothing about Valkey memory use.
   - Placement: k6 ran on the same 8 CPUs as the services. At 400 VUs part of the read latency is CPU contention with k6 itself.
   - Next step: re-run in the k3d deployment with real Valkey, where container CPU limits apply.

## Thresholds used (see README.md for the rationale)

| Class | Scenarios | p95 / p99 |
|---|---|---|
| fast | health | 50 / 100 ms |
| api | crud, mixed, invalid, sustained (+ `op:read`/`op:write` p95) | 200 / 500 ms |
| bcrypt | registration, auth | 1000 / 2000 ms |
| overload | spike, stress (+ `op:read`/`op:write` p95) | 1500 / 3000 ms |
| all scenarios | `http_req_failed{scenario}` | rate < 1% |
| all scenarios | `checks{scenario}` | rate > 99% |
| smoke | `checks` | rate = 100% |

## Data hygiene
- Each run's `setup()` creates 20 accounts and 200 todos. `teardown()` deleted all todos the run left behind (200 to 2,252 per run, as logged). Test accounts remain because there is no delete-user endpoint.
- The `setup_data` field (test-user JWTs) was removed from the `results/*.json` exports so no tokens are stored in the repository.
