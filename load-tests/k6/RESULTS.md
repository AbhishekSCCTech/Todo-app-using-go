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

## k3d / real Valkey

Recorded 2026-12-24 by the tester in the final QA pass (`.ack/TEST-REPORTS/2026-12-24-R3.md`),
against the k3d deployment built from HEAD `2d709b9`. That build includes the BUG-2-1
fix: the SQLite pool is capped at 8 connections, with `synchronous=NORMAL`. I checked
that the binaries imported into the node contain the fix. Numbers are copied from the
k6 summaries. The raw data is in `results/k3d-<name>.json` / `.txt`, with `setup_data`
(JWTs) removed.

| Item | Value |
|---|---|
| Cluster | k3d `todo-platform` (1 server node) on Docker Desktop. The Docker VM has 8 CPUs and 2 GB RAM |
| Pods | auth, todo: 1 replica each, limits `cpu 500m / memory 256Mi`. valkey `valkey/valkey:8-alpine`: limits `250m / 128Mi`, `--maxmemory 96mb --maxmemory-policy volatile-lru`, no persistence |
| Storage | SQLite on PVCs (`local-path`), WAL, `synchronous=NORMAL`, `busy_timeout=5000`, pool max 8 |
| Access | k6 v2.4.0 on the Windows host → k3d load balancer → NodePort (`localhost:8081` / `localhost:8082`) |
| Config | ConfigMap `CACHE_TTL=5m`, `JWT_TTL=1h`, `LOG_LEVEL=info` (every request is logged) |

| Scenario | VUs | Duration | Requests (scenario / total) | RPS | p50 | p95 | p99 | max | Errors | Checks | Thresholds |
|---|---|---|---|---|---|---|---|---|---|---|---|
| smoke | 2 | 20 s | 486 / 491 | 23.1 | 1.60 | 384.56 (bcrypt), non-bcrypt 3.21 | 402.86, non-bcrypt 4.28 | 483.6 | 0 / 491 (0.00%) | 850/850 | PASS (5/5) |
| mixed 80/20 | 20 | 30 s | 3,679 / 4,336 | 117.2 | 3.36 | 30.09 | 130.93 | 984.7 | 0 (0.00%) | 3759/3759 | PASS (8/8) |
| spike | 5 → 100 → 5 | 50 s | 16,431 / 17,407 | 302.2 | 2.12 | 50.69 | 98.49 | 196.9 | 0 (0.00%) | 16511/16511 | PASS (8/8) |
| **stress, breakpoint** (`STRESS_MAX_VUS=400 THINK_MS=0`) | 0 → 100 → 200 → 400 | 60 s | 33,105 / 34,602 | 511.2 | 299.75 | 1,105.33 | 1,971.66 | 6,397.4 | **0 (0.00%)** | 33185/33185 | **PASS (8/8)** |

| Scenario | read p95 | read p99 | write p95 | write p99 | write max |
|---|---|---|---|---|---|
| mixed (20 VUs) | 26.53 | 68.33 | 57.13 | 468.25 | 984.7 |
| spike (100 VUs peak) | 53.44 | 106.39 | 41.84 | 78.45 | 127.3 |
| stress breakpoint (400 VUs, no think time) | 1,110.99 | 1,981.32 | 1,086.91 | 1,900.51 | 5,412.6 |

What these numbers show:

1. **BUG-2-1 is fixed on the deployment.** The same 400-VU breakpoint that produced
   396 HTTP 500s (`SQLITE_BUSY`) natively now has 0 failed requests. The todo pod log
   for the run has 0 `SQLITE_BUSY` lines and 0 ERROR lines. Its statuses were
   29,215 × 200, 2,683 × 201 and 2,683 × 204, plus 2 × 503 from `/readyz` (see point 4).
   All 8 thresholds pass. The write p95 fell from 2,152 ms to 1,087 ms.
2. **Throughput here is set by the CPU limit, not by SQLite.** The todo pod ran at its
   500m limit (`kubectl top`: 501m) during the breakpoint. That is why the run did
   511 req/s, against 2,240 req/s natively with 8 unrestricted cores. Latency at 400 VUs
   is queueing behind half a CPU. Reads and writes are affected equally (p95 1.11 s and
   1.09 s). Five Valkey calls hit the client timeout under this load, and each one failed
   open to SQLite (WARN `valkey unavailable, falling back to SQLite`) with no error to
   the client.
3. **Normal and spike load are comfortable on real Valkey.** mixed: p95 30 ms. spike:
   p95 51 ms, p99 98 ms, 0 errors. Both are higher than the native loopback numbers
   because of the extra network hops (host → k3d LB → NodePort → pod), the 500m CPU
   limit and per-request info logging. A second mixed run while sampling Valkey
   `INFO stats` recorded 6,853 keyspace hits and 2,420 misses (74% hits), so the read
   path really is served from Valkey. That second run: read p95 7.76 ms, write p95
   6.70 ms, 0 failed in 4,470 requests. Valkey used 4.9 MB of its 96 MB.
4. **Observation: readiness under saturation.** During the breakpoint, the kubelet
   readiness probe (`timeoutSeconds: 1`) timed out twice in a row, and the todo log
   shows `/readyz` → 503 at ~1 s. The pod stayed Ready because `failureThreshold` is 3.
   If the overload had lasted longer, the pod could have been removed from the Service,
   which turns overload into an outage. A longer probe timeout, or a readiness check that
   does not queue behind the 8-connection pool, would avoid this. This is not an AC
   failure.

Teardown deleted 1,115 (breakpoint), 275 (mixed) and 594 (spike) todos. The test
accounts remain.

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
