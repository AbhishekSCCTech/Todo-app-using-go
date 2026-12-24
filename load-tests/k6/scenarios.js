// Load-test scenarios for the todo platform (auth :8081 + todo :8082).
//
// Run every scenario one after another (~5 min):
//   k6 run -e AUTH_URL=http://localhost:8081 -e TODO_URL=http://localhost:8082 load-tests/k6/scenarios.js
// Run one scenario:
//   k6 run -e SCENARIO=mixed load-tests/k6/scenarios.js
//   make k6 SCRIPT=scenarios.js            (all; add K6 env through the k6 command for one)
// Several:  -e SCENARIO=crud,mixed
//
// Scenarios: health, registration, auth, crud, mixed, invalid, sustained, spike, stress.
// VUs and durations can be changed with -e (see README.md for the full list).
import http from 'k6/http';
import { check, sleep } from 'k6';
import {
  AUTH_URL,
  TODO_URL,
  LATENCY,
  SUMMARY_TREND_STATS,
  envInt,
  envStr,
  globalThresholds,
  scenarioThresholds,
} from './lib/config.js';
import {
  params,
  safeJson,
  expectStatus,
  uniqueEmail,
  register,
  login,
  validate,
  me,
  registerAndLogin,
  createTodo,
  listTodos,
  getTodo,
  patchTodo,
  deleteTodo,
  deleteAllTodos,
  isTodo,
  isPage,
  pick,
} from './lib/helpers.js';

// ---------- scenario catalogue ----------

const GRACE = '5s';
const THINK_MS = envInt('THINK_MS', 300); // max random think time between iterations

const CATALOGUE = {
  // Liveness/readiness probes on both services (no auth, no writes).
  health: {
    budget: LATENCY.fast,
    def: {
      executor: 'constant-vus',
      exec: 'healthScenario',
      vus: envInt('HEALTH_VUS', 10),
      duration: envStr('HEALTH_DURATION', '20s'),
      gracefulStop: GRACE,
    },
  },
  // New accounts: bcrypt hash + SQLite INSERT per request; some duplicates (409).
  registration: {
    budget: LATENCY.bcrypt,
    def: {
      executor: 'constant-vus',
      exec: 'registrationScenario',
      vus: envInt('REG_VUS', 4),
      duration: envStr('REG_DURATION', '20s'),
      gracefulStop: GRACE,
    },
  },
  // Login (bcrypt compare) followed by token validation on /validate and /me.
  auth: {
    budget: LATENCY.bcrypt,
    def: {
      executor: 'constant-vus',
      exec: 'authScenario',
      vus: envInt('AUTH_VUS', 5),
      duration: envStr('AUTH_DURATION', '20s'),
      gracefulStop: GRACE,
    },
  },
  // Full todo life cycle per iteration: create, get, list, patch x2, delete.
  crud: {
    budget: LATENCY.api,
    def: {
      executor: 'constant-vus',
      exec: 'crudScenario',
      vus: envInt('CRUD_VUS', 10),
      duration: envStr('CRUD_DURATION', '30s'),
      gracefulStop: GRACE,
    },
  },
  // Realistic traffic: ~80% reads / ~20% writes, many users at once.
  mixed: {
    budget: LATENCY.api,
    opThresholds: true,
    def: {
      executor: 'constant-vus',
      exec: 'mixedScenario',
      vus: envInt('MIXED_VUS', 20),
      duration: envStr('MIXED_DURATION', '30s'),
      gracefulStop: GRACE,
    },
  },
  // Invalid input / missing auth, every response is an expected 4xx.
  invalid: {
    budget: LATENCY.api,
    def: {
      executor: 'constant-vus',
      exec: 'invalidScenario',
      vus: envInt('INVALID_VUS', 5),
      duration: envStr('INVALID_DURATION', '20s'),
      gracefulStop: GRACE,
    },
  },
  // Mixed workload held at a constant level for longer (looks for drift).
  sustained: {
    budget: LATENCY.api,
    opThresholds: true,
    def: {
      executor: 'constant-vus',
      exec: 'mixedScenario',
      vus: envInt('SUSTAINED_VUS', 25),
      duration: envStr('SUSTAINED_DURATION', '45s'),
      gracefulStop: GRACE,
    },
  },
  // Sudden jump from a few users to many and back.
  spike: {
    budget: LATENCY.overload,
    opThresholds: true,
    def: {
      executor: 'ramping-vus',
      exec: 'mixedScenario',
      startVUs: envInt('SPIKE_BASE_VUS', 5),
      stages: [
        { duration: '10s', target: envInt('SPIKE_BASE_VUS', 5) },
        { duration: '5s', target: envInt('SPIKE_VUS', 100) },
        { duration: envStr('SPIKE_HOLD', '20s'), target: envInt('SPIKE_VUS', 100) },
        { duration: '5s', target: envInt('SPIKE_BASE_VUS', 5) },
        { duration: '10s', target: envInt('SPIKE_BASE_VUS', 5) },
      ],
      gracefulRampDown: GRACE,
      gracefulStop: GRACE,
    },
  },
  // Step up well beyond the comfortable level to find where it degrades.
  stress: {
    budget: LATENCY.overload,
    opThresholds: true,
    def: {
      executor: 'ramping-vus',
      exec: 'mixedScenario',
      startVUs: 0,
      stages: [
        { duration: '10s', target: Math.round(envInt('STRESS_MAX_VUS', 200) / 4) },
        { duration: '15s', target: Math.round(envInt('STRESS_MAX_VUS', 200) / 2) },
        { duration: '15s', target: envInt('STRESS_MAX_VUS', 200) },
        { duration: envStr('STRESS_HOLD', '10s'), target: envInt('STRESS_MAX_VUS', 200) },
        { duration: '10s', target: 0 },
      ],
      gracefulRampDown: GRACE,
      gracefulStop: GRACE,
    },
  },
};

const ORDER = ['health', 'registration', 'auth', 'crud', 'mixed', 'invalid', 'sustained', 'spike', 'stress'];
const NEEDS_USERS = ['auth', 'crud', 'mixed', 'invalid', 'sustained', 'spike', 'stress'];

function parseDuration(s) {
  let total = 0;
  const re = /(\d+(?:\.\d+)?)(ms|h|m|s)/g;
  let m;
  let matched = '';
  while ((m = re.exec(s)) !== null) {
    matched += m[0];
    const n = parseFloat(m[1]);
    total += m[2] === 'h' ? n * 3600 : m[2] === 'm' ? n * 60 : m[2] === 's' ? n : n / 1000;
  }
  if (matched !== s) throw new Error(`invalid duration "${s}"`);
  return total;
}

function scenarioLength(def) {
  if (def.duration) return parseDuration(def.duration);
  return def.stages.reduce((acc, st) => acc + parseDuration(st.duration), 0);
}

function selected() {
  const raw = envStr('SCENARIO', 'all').toLowerCase();
  if (raw === 'all') return ORDER.slice();
  const names = raw.split(',').map((s) => s.trim()).filter(Boolean);
  for (const n of names) {
    if (!CATALOGUE[n]) throw new Error(`unknown SCENARIO "${n}"; valid: all, ${ORDER.join(', ')}`);
  }
  return ORDER.filter((n) => names.includes(n)); // keep the canonical order
}

const ACTIVE = selected();
// Pause between consecutive scenarios. Iterations are short (well under 1 s at
// normal load), so the next scenario does not wait for the 5 s gracefulStop.
const GAP_S = envInt('GAP_S', 2);

function buildOptions() {
  const scenarios = {};
  let thresholds = globalThresholds();
  let offset = 0;
  for (const name of ACTIVE) {
    const c = CATALOGUE[name];
    scenarios[name] = Object.assign({}, c.def, { startTime: `${offset}s`, tags: { workload: name } });
    offset += scenarioLength(c.def) + GAP_S;
    thresholds = Object.assign(thresholds, scenarioThresholds(name, c.budget));
    if (c.opThresholds) {
      thresholds[`http_req_duration{scenario:${name},op:read}`] = [`p(95)<${c.budget.p95}`];
      thresholds[`http_req_duration{scenario:${name},op:write}`] = [`p(95)<${c.budget.p95}`];
    }
  }
  return {
    scenarios,
    thresholds,
    summaryTrendStats: SUMMARY_TREND_STATS,
    setupTimeout: '180s',
    teardownTimeout: '300s',
  };
}

export const options = buildOptions();

// ---------- setup / teardown ----------

const USERS = envInt('USERS', 20);
const SEED_TODOS = envInt('SEED_TODOS', 10);

// setup checks both services and, when an authenticated scenario is active,
// registers USERS accounts and seeds SEED_TODOS todos for each.
export function setup() {
  for (const base of [AUTH_URL, TODO_URL]) {
    const h = http.get(`${base}/healthz`, { tags: { phase: 'setup' } });
    if (h.status !== 200) throw new Error(`${base}/healthz returned ${h.status}; are the services running?`);
  }
  const users = [];
  if (!ACTIVE.some((n) => NEEDS_USERS.includes(n))) return { users };
  for (let i = 0; i < USERS; i++) {
    const u = registerAndLogin('k6-load', true);
    u.todoIds = [];
    for (let j = 0; j < SEED_TODOS; j++) {
      const res = createTodo(u.token, `seed todo ${j} for user ${i}`, j % 3 === 0 ? 'milk and bread' : 'seeded by k6 setup', {
        tags: { phase: 'setup' },
      });
      const t = safeJson(res);
      if (res.status !== 201 || !isTodo(t)) throw new Error(`seeding failed: ${res.status} ${res.body}`);
      u.todoIds.push(t.id);
      if (j % 2 === 0) patchTodo(u.token, t.id, { completed: true }, { tags: { phase: 'setup' } });
    }
    users.push(u);
  }
  console.log(`setup: ${users.length} users, ${users.length * SEED_TODOS} seeded todos`);
  return { users };
}

// teardown deletes every todo owned by the setup users: the seeded ones and
// any the mixed/spike/stress scenarios created and did not delete.
// Accounts cannot be removed (the API has no delete-user endpoint), so the
// test users stay in auth.db; their e-mails are unique per run.
export function teardown(data) {
  let deleted = 0;
  for (const u of data.users || []) deleted += deleteAllTodos(u.token);
  console.log(`teardown: deleted ${deleted} todos of ${(data.users || []).length} users (accounts remain: no delete endpoint)`);
}

// ---------- helpers ----------

function think() {
  if (THINK_MS > 0) sleep(Math.random() * (THINK_MS / 1000));
}

function userFor(data) {
  // Spread VUs over the setup users; several VUs share a user under high load.
  return data.users[(__VU - 1) % data.users.length];
}

// ---------- scenario functions ----------

export function healthScenario() {
  for (const [svc, base] of [
    ['auth', AUTH_URL],
    ['todo', TODO_URL],
  ]) {
    const h = http.get(`${base}/healthz`, { tags: { name: `GET ${svc} /healthz` } });
    check(h, { 'healthz 200 ok': (r) => r.status === 200 && (safeJson(r) || {}).status === 'ok' });
    const r = http.get(`${base}/readyz`, { tags: { name: `GET ${svc} /readyz` } });
    check(r, { 'readyz 200 ready': (x) => x.status === 200 && (safeJson(x) || {}).status === 'ready' });
  }
  think();
}

export function registrationScenario() {
  const email = uniqueEmail('k6-reg');
  const r = register(email);
  const b = safeJson(r);
  check(r, {
    'register 201': (x) => x.status === 201,
    'register body has id+email': () => !!b && b.id > 0 && b.email === email,
  });
  // Every 5th iteration retries the same e-mail: expected 409 email_taken.
  if (__ITER % 5 === 4) {
    const dup = register(email, undefined, { status: 409 });
    expectStatus(dup, 409, 'duplicate register', 'email_taken');
  }
  think();
}

export function authScenario(data) {
  const u = userFor(data);
  const l = login(u.email);
  const lb = safeJson(l);
  const ok = check(l, {
    'login 200': (x) => x.status === 200,
    'login returns Bearer token': () => !!lb && lb.token_type === 'Bearer' && !!lb.access_token,
  });
  if (!ok) return;
  const token = lb.access_token;
  for (let i = 0; i < 3; i++) {
    const v = validate(token);
    check(v, { 'validate 200 same email': (x) => x.status === 200 && (safeJson(x) || {}).email === u.email });
  }
  const m = me(token);
  check(m, { 'me 200': (x) => x.status === 200 && (safeJson(x) || {}).email === u.email });
  think();
}

export function crudScenario(data) {
  const { token } = userFor(data);
  const c = createTodo(token, `crud ${__VU}-${__ITER}`, 'k6 crud scenario');
  const t = safeJson(c);
  if (!check(c, { 'create 201 Todo': (x) => x.status === 201 && isTodo(t) })) return;

  const g = getTodo(token, t.id);
  check(g, { 'get 200': (x) => x.status === 200 && (safeJson(x) || {}).id === t.id });

  const ls = listTodos(token, 'page=1&page_size=20');
  check(ls, { 'list 200 page': (x) => x.status === 200 && isPage(safeJson(x)) });

  const p1 = patchTodo(token, t.id, { title: `crud ${__VU}-${__ITER} renamed` });
  check(p1, { 'patch title 200': (x) => x.status === 200 && (safeJson(x) || {}).title === `crud ${__VU}-${__ITER} renamed` });

  const p2 = patchTodo(token, t.id, { completed: true });
  check(p2, { 'patch complete 200': (x) => x.status === 200 && (safeJson(x) || {}).completed === true });

  const d = deleteTodo(token, t.id);
  check(d, { 'delete 204': (x) => x.status === 204 });

  const gone = getTodo(token, t.id, { status: 404 });
  expectStatus(gone, 404, 'get after delete', 'not_found');
  think();
}

// Per-VU list of todos this VU created and has not deleted yet.
const created = [];

const LIST_QUERIES = [
  '',
  'page=1&page_size=20',
  'page=2&page_size=5',
  'completed=true',
  'completed=false',
  'q=milk',
  'sort=title',
  'sort=-updated_at&page_size=50',
];

// mixedScenario: ~80% reads, ~20% writes (used by mixed, sustained, spike, stress).
export function mixedScenario(data) {
  const u = userFor(data);
  const token = u.token;
  const read = { op: 'read' };
  const write = { op: 'write' };
  const roll = Math.random();

  if (roll < 0.8) {
    if (roll < 0.56) {
      // 70% of reads: list with a varied query
      const res = listTodos(token, pick(LIST_QUERIES), { tags: read });
      check(res, { 'list 200': (x) => x.status === 200 && isPage(safeJson(x)) });
    } else {
      // 30% of reads: get a seeded todo
      const res = getTodo(token, pick(u.todoIds), { tags: read });
      check(res, { 'get 200': (x) => x.status === 200 && isTodo(safeJson(x)) });
    }
  } else {
    const w = Math.random();
    if (w < 0.4) {
      // patch a seeded todo: toggle completion or rename
      const id = pick(u.todoIds);
      const body = Math.random() < 0.5 ? { completed: Math.random() < 0.5 } : { title: `seed renamed ${__VU}-${__ITER}` };
      const res = patchTodo(token, id, body, { tags: write });
      check(res, { 'patch 200': (x) => x.status === 200 && isTodo(safeJson(x)) });
    } else if (w < 0.7 || created.length === 0) {
      const res = createTodo(token, `mixed ${__VU}-${__ITER}`, 'k6 mixed workload', { tags: write });
      const t = safeJson(res);
      if (check(res, { 'create 201': (x) => x.status === 201 && isTodo(t) })) created.push({ id: t.id, token });
    } else {
      const t = created.pop();
      const res = deleteTodo(t.token, t.id, { tags: write });
      check(res, { 'delete 204': (x) => x.status === 204 });
    }
  }
  think();
}

export function invalidScenario(data) {
  const { token } = userFor(data);

  const badJson = http.post(`${AUTH_URL}/v1/auth/register`, '{"email":', params({ name: 'POST /v1/auth/register', status: 400 }));
  expectStatus(badJson, 400, 'register malformed JSON', 'validation_failed');

  const badEmail = register('not-an-email', 'longenough1', { status: 400 });
  expectStatus(badEmail, 400, 'register invalid email', 'validation_failed');

  const shortPw = register(uniqueEmail('k6-inv'), 'short', { status: 400 });
  expectStatus(shortPw, 400, 'register short password', 'validation_failed');

  const wrong = login(uniqueEmail('k6-nobody'), 'wrong-password', { status: 401 });
  expectStatus(wrong, 401, 'login unknown user', 'invalid_credentials');

  const noTok = http.get(`${TODO_URL}/v1/todos`, params({ name: 'GET /v1/todos', status: 401 }));
  expectStatus(noTok, 401, 'list without token', 'unauthorized');

  const badTok = listTodos('eyJhbGciOiJIUzI1NiJ9.e30.invalid', '', { status: 401 });
  expectStatus(badTok, 401, 'list with bad token', 'unauthorized');

  const meNo = http.get(`${AUTH_URL}/v1/auth/validate`, params({ name: 'GET /v1/auth/validate', status: 401 }));
  expectStatus(meNo, 401, 'validate without token', 'unauthorized');

  const blank = createTodo(token, '', undefined, { status: 400 });
  expectStatus(blank, 400, 'create empty title', 'validation_failed');

  const long = createTodo(token, 'x'.repeat(201), undefined, { status: 400 });
  expectStatus(long, 400, 'create 201-char title', 'validation_failed');

  const notJson = http.post(`${TODO_URL}/v1/todos`, 'not json', params({ token, name: 'POST /v1/todos', status: 400 }));
  expectStatus(notJson, 400, 'create malformed JSON', 'validation_failed');

  const emptyPatch = patchTodo(token, pick(userFor(data).todoIds), {}, { status: 400 });
  expectStatus(emptyPatch, 400, 'patch empty body', 'validation_failed');

  const badQuery = listTodos(token, pick(['page=0', 'page_size=101', 'sort=priority', 'completed=maybe']), { status: 400 });
  expectStatus(badQuery, 400, 'list invalid query', 'validation_failed');

  const badId = getTodo(token, 'abc', { status: 400 });
  expectStatus(badId, 400, 'get non-numeric id', 'validation_failed');

  const missing = getTodo(token, 999999999, { status: 404 });
  expectStatus(missing, 404, 'get missing id', 'not_found');

  think();
}
