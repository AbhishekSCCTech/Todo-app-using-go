// Smoke test: 1-2 VUs for ~20 s. Proves both services are up and every
// endpoint answers correctly under minimal load before a bigger test runs.
//
//   k6 run -e AUTH_URL=http://localhost:8081 -e TODO_URL=http://localhost:8082 load-tests/k6/smoke.js
//   make k6                      (SCRIPT defaults to smoke.js)
import http from 'k6/http';
import { check, group, sleep } from 'k6';
import { AUTH_URL, TODO_URL, LATENCY, SUMMARY_TREND_STATS, envInt, envStr, globalThresholds } from './lib/config.js';
import {
  params,
  safeJson,
  expectStatus,
  uniqueEmail,
  register,
  login,
  validate,
  me,
  createTodo,
  listTodos,
  getTodo,
  patchTodo,
  deleteTodo,
  deleteAllTodos,
  registerAndLogin,
  isTodo,
  isPage,
} from './lib/helpers.js';

export const options = {
  scenarios: {
    smoke: {
      executor: 'constant-vus',
      vus: envInt('VUS', 2),
      duration: envStr('DURATION', '20s'),
    },
  },
  thresholds: Object.assign(globalThresholds(), {
    'http_req_duration{scenario:smoke}': [`p(95)<${LATENCY.bcrypt.p95}`],
    // Non-bcrypt requests must be fast even in the smoke run.
    'http_req_duration{scenario:smoke,kind:api}': [`p(95)<${LATENCY.api.p95}`, `p(99)<${LATENCY.api.p99}`],
    checks: ['rate==1.0'], // a smoke test tolerates no failed check
  }),
  summaryTrendStats: SUMMARY_TREND_STATS,
};

const API = { kind: 'api' };
const BCRYPT = { kind: 'bcrypt' };

// setup verifies both services are reachable before any VU starts and creates
// one shared account (users cannot be deleted - there is no endpoint).
export function setup() {
  for (const base of [AUTH_URL, TODO_URL]) {
    const h = http.get(`${base}/healthz`);
    if (h.status !== 200) throw new Error(`${base}/healthz returned ${h.status}; are the services running?`);
  }
  return { user: registerAndLogin('k6-smoke-setup', true) };
}

export default function (data) {
  group('health', () => {
    for (const [svc, base] of [
      ['auth', AUTH_URL],
      ['todo', TODO_URL],
    ]) {
      const h = http.get(`${base}/healthz`, { tags: Object.assign({ name: `GET ${svc} /healthz` }, API) });
      check(h, { [`${svc} healthz 200 ok`]: (r) => r.status === 200 && (safeJson(r) || {}).status === 'ok' });
      const rd = http.get(`${base}/readyz`, { tags: Object.assign({ name: `GET ${svc} /readyz` }, API) });
      check(rd, {
        [`${svc} readyz 200 ready`]: (r) => r.status === 200 && (safeJson(r) || {}).status === 'ready',
        [`${svc} readyz sqlite ok`]: (r) => ((safeJson(r) || {}).checks || {}).sqlite === 'ok',
      });
    }
  });

  let token;
  group('auth: register, login, validate, me', () => {
    const email = uniqueEmail('k6-smoke');
    const r = register(email, undefined, { tags: BCRYPT });
    const rb = safeJson(r);
    check(r, {
      'register 201': (x) => x.status === 201,
      'register returns id+email, no password': () => !!rb && rb.id > 0 && rb.email === email && !('password' in rb) && !('password_hash' in rb),
    });
    const dup = register(email, undefined, { status: 409, tags: BCRYPT });
    expectStatus(dup, 409, 'duplicate register', 'email_taken');

    const l = login(email, undefined, { tags: BCRYPT });
    const lb = safeJson(l);
    check(l, {
      'login 200': (x) => x.status === 200,
      'login token_type Bearer, expires_in > 0': () => !!lb && lb.token_type === 'Bearer' && lb.expires_in > 0 && !!lb.access_token,
    });
    token = lb && lb.access_token;

    const v = validate(token, { tags: API });
    check(v, { 'validate 200 with same email': (x) => x.status === 200 && (safeJson(x) || {}).email === email });
    const m = me(token, { tags: API });
    check(m, { 'me 200 with same id': (x) => x.status === 200 && rb && (safeJson(x) || {}).id === rb.id });
  });
  if (!token) token = data.user.token;

  group('todo: create, list, get, patch, delete', () => {
    const c = createTodo(token, '  k6 smoke todo  ', 'created by smoke.js', { tags: API });
    const t = safeJson(c);
    check(c, {
      'create 201': (x) => x.status === 201,
      'create returns Todo, trimmed title, not completed': () => isTodo(t) && t.title === 'k6 smoke todo' && t.completed === false && t.completed_at === null,
    });
    if (!isTodo(t)) return;

    const ls = listTodos(token, 'page=1&page_size=10&sort=-created_at', { tags: API });
    const lb = safeJson(ls);
    check(ls, {
      'list 200': (x) => x.status === 200,
      'list contains the new todo': () => isPage(lb) && lb.items.some((i) => i.id === t.id),
    });

    const g = getTodo(token, t.id, { tags: API });
    check(g, { 'get 200 same todo': (x) => x.status === 200 && (safeJson(x) || {}).id === t.id });

    const p = patchTodo(token, t.id, { completed: true, title: 'k6 smoke done' }, { tags: API });
    const pb = safeJson(p);
    check(p, {
      'patch 200': (x) => x.status === 200,
      'patch completed with completed_at': () => isTodo(pb) && pb.completed === true && pb.completed_at !== null && pb.title === 'k6 smoke done',
    });

    const f = listTodos(token, 'completed=true&q=smoke%20done', { tags: API });
    check(f, { 'filtered list finds the completed todo': (x) => x.status === 200 && isPage(safeJson(x)) && safeJson(x).items.some((i) => i.id === t.id) });

    const d = deleteTodo(token, t.id, { tags: API });
    check(d, { 'delete 204 empty body': (x) => x.status === 204 && (!x.body || x.body.length === 0) });
    const g2 = getTodo(token, t.id, { status: 404, tags: API });
    expectStatus(g2, 404, 'get after delete', 'not_found');
  });

  group('invalid requests (expected 4xx)', () => {
    const badJson = http.post(`${AUTH_URL}/v1/auth/register`, '{"email":', params({ name: 'POST /v1/auth/register', status: 400, tags: API }));
    expectStatus(badJson, 400, 'register malformed JSON', 'validation_failed');
    const shortPw = register(uniqueEmail('k6-smoke-short'), 'short', { status: 400, tags: API });
    expectStatus(shortPw, 400, 'register short password', 'validation_failed');
    const badLogin = login(uniqueEmail('k6-smoke-nobody'), 'wrong-password', { status: 401, tags: BCRYPT });
    expectStatus(badLogin, 401, 'login unknown user', 'invalid_credentials');

    const noTok = http.get(`${TODO_URL}/v1/todos`, params({ name: 'GET /v1/todos', status: 401, tags: API }));
    expectStatus(noTok, 401, 'list without token', 'unauthorized');
    const badTok = listTodos('not.a.jwt', '', { status: 401, tags: API });
    expectStatus(badTok, 401, 'list with garbage token', 'unauthorized');
    const meNoTok = http.get(`${AUTH_URL}/v1/auth/me`, params({ name: 'GET /v1/auth/me', status: 401, tags: API }));
    expectStatus(meNoTok, 401, 'me without token', 'unauthorized');

    const empty = createTodo(token, '   ', undefined, { status: 400, tags: API });
    expectStatus(empty, 400, 'create blank title', 'validation_failed');
    const badBody = http.post(`${TODO_URL}/v1/todos`, 'not json', params({ token, name: 'POST /v1/todos', status: 400, tags: API }));
    expectStatus(badBody, 400, 'create malformed JSON', 'validation_failed');
    const badPage = listTodos(token, 'page=0', { status: 400, tags: API });
    expectStatus(badPage, 400, 'list page=0', 'validation_failed');
    const badId = getTodo(token, 'abc', { status: 400, tags: API });
    expectStatus(badId, 400, 'get id=abc', 'validation_failed');
    const missing = getTodo(token, 999999999, { status: 404, tags: API });
    expectStatus(missing, 404, 'get missing id', 'not_found');
  });

  sleep(1);
}

// teardown removes the todos the shared setup account may still own.
export function teardown(data) {
  if (data && data.user) deleteAllTodos(data.user.token);
}
