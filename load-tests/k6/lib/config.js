// Shared configuration for the k6 load tests.
//
// Every value can be overridden with `k6 run -e NAME=value ...`.
// Defaults target the services started with `make run-auth` / `make run-todo`
// (or docker compose): auth on :8081, todo on :8082.

export const AUTH_URL = (__ENV.AUTH_URL || 'http://localhost:8081').replace(/\/+$/, '');
export const TODO_URL = (__ENV.TODO_URL || 'http://localhost:8082').replace(/\/+$/, '');

// Password used for every load-test account. 8-72 bytes (AC-001).
export const PASSWORD = __ENV.LOAD_PASSWORD || 'k6-load-test-pw';

// Domain for generated e-mail addresses. Every run uses unique addresses, so a
// run never collides with a previous run against the same database.
export const EMAIL_DOMAIN = __ENV.EMAIL_DOMAIN || 'k6.example.com';

// Integer / string helpers for __ENV overrides.
export function envInt(name, def) {
  const v = __ENV[name];
  if (v === undefined || v === '') return def;
  const n = parseInt(v, 10);
  if (Number.isNaN(n) || n < 0) throw new Error(`${name} must be a non-negative integer, got "${v}"`);
  return n;
}

export function envStr(name, def) {
  const v = __ENV[name];
  return v === undefined || v === '' ? def : v;
}

// Trend stats printed in the end-of-test summary and written by
// --summary-export (p(50) is "med").
export const SUMMARY_TREND_STATS = ['avg', 'min', 'med', 'max', 'p(90)', 'p(95)', 'p(99)', 'count'];

// Latency budgets in milliseconds, per workload class. They are targets for a
// single developer machine running both services natively (see README.md,
// "Threshold rationale"):
//  - fast: health/readiness probes, no DB write, no bcrypt.
//  - api: authenticated todo CRUD/list; SQLite (WAL) + Valkey cache.
//  - bcrypt: register/login, dominated by bcrypt cost 10 (~50-100 ms of CPU per
//    call on one core), so they queue up when many VUs hit them at once.
//  - overload: spike/stress, where queueing is expected; the budget is what
//    "degraded but usable" means for this project.
export const LATENCY = {
  fast: { p95: envInt('P95_FAST_MS', 50), p99: envInt('P99_FAST_MS', 100) },
  api: { p95: envInt('P95_API_MS', 200), p99: envInt('P99_API_MS', 500) },
  bcrypt: { p95: envInt('P95_BCRYPT_MS', 1000), p99: envInt('P99_BCRYPT_MS', 2000) },
  overload: { p95: envInt('P95_OVERLOAD_MS', 1500), p99: envInt('P99_OVERLOAD_MS', 3000) },
};

// Error budget: fewer than 1% of requests may fail. Expected 4xx responses are
// marked as expected with responseCallback (see helpers.js), so they do not
// count as failures.
export const MAX_FAILED_RATE = 0.01;
// More than 99% of checks must pass.
export const MIN_CHECKS_RATE = 0.99;

// Thresholds for one scenario, filtered by the built-in `scenario` tag.
export function scenarioThresholds(name, budget) {
  return {
    [`http_req_duration{scenario:${name}}`]: [`p(95)<${budget.p95}`, `p(99)<${budget.p99}`],
    [`http_req_failed{scenario:${name}}`]: [`rate<${MAX_FAILED_RATE}`],
    [`checks{scenario:${name}}`]: [`rate>${MIN_CHECKS_RATE}`],
  };
}

// Global thresholds that apply to every run.
export function globalThresholds() {
  return {
    http_req_failed: [`rate<${MAX_FAILED_RATE}`],
    checks: [`rate>${MIN_CHECKS_RATE}`],
  };
}
