// Request helpers shared by smoke.js and scenarios.js.
import http from 'k6/http';
import { check, fail } from 'k6';
import exec from 'k6/execution';
import { AUTH_URL, TODO_URL, PASSWORD, EMAIL_DOMAIN } from './config.js';

// Per-process run id: e-mails stay unique across runs against the same DB.
const RUN_ID = `${Date.now().toString(36)}${Math.floor(Math.random() * 1e6).toString(36)}`;
let emailSeq = 0;

// uniqueEmail returns an address no other VU, iteration or run uses.
export function uniqueEmail(prefix) {
  emailSeq += 1;
  let vu = 0;
  try {
    vu = exec.vu.idInTest; // 0 in setup()/teardown()
  } catch (_) {
    vu = 0;
  }
  return `${prefix}-${RUN_ID}-${vu}-${emailSeq}@${EMAIL_DOMAIN}`.toLowerCase();
}

export const JSON_HEADERS = { 'Content-Type': 'application/json' };

export function authHeaders(token) {
  return { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` };
}

// expect builds request params. `status` is the status this request is
// supposed to return; when it is a 4xx it is registered as expected through
// responseCallback, so http_req_failed does not count it as a failure.
// `name` groups URLs with ids under one metric name (avoids high cardinality).
export function params({ token, name, status, tags } = {}) {
  const p = {
    headers: token ? authHeaders(token) : JSON_HEADERS,
    tags: Object.assign({}, tags || {}, name ? { name } : {}),
  };
  if (status && status >= 400) {
    p.responseCallback = http.expectedStatuses(status);
  }
  return p;
}

// safeJson returns the parsed body or null (never throws inside a check).
export function safeJson(res) {
  try {
    return res.json();
  } catch (_) {
    return null;
  }
}

// errorCode returns error.code from the standard error body, or ''.
export function errorCode(res) {
  const b = safeJson(res);
  return b && b.error && typeof b.error.code === 'string' ? b.error.code : '';
}

// expectStatus checks the status (and optionally the error code) and returns
// true when everything matched.
export function expectStatus(res, status, label, code) {
  const checks = {};
  checks[`${label}: status ${status}`] = (r) => r.status === status;
  if (code) {
    checks[`${label}: error code ${code}`] = (r) => errorCode(r) === code;
  }
  return check(res, checks);
}

// ---------- auth ----------

export function register(email, password = PASSWORD, opts = {}) {
  return http.post(
    `${AUTH_URL}/v1/auth/register`,
    JSON.stringify({ email, password }),
    params({ name: 'POST /v1/auth/register', status: opts.status || 201, tags: opts.tags }),
  );
}

export function login(email, password = PASSWORD, opts = {}) {
  return http.post(
    `${AUTH_URL}/v1/auth/login`,
    JSON.stringify({ email, password }),
    params({ name: 'POST /v1/auth/login', status: opts.status || 200, tags: opts.tags }),
  );
}

export function validate(token, opts = {}) {
  return http.get(
    `${AUTH_URL}/v1/auth/validate`,
    params({ token, name: 'GET /v1/auth/validate', status: opts.status || 200, tags: opts.tags }),
  );
}

export function me(token, opts = {}) {
  return http.get(`${AUTH_URL}/v1/auth/me`, params({ token, name: 'GET /v1/auth/me', status: opts.status || 200, tags: opts.tags }));
}

// registerAndLogin creates a fresh account and returns {email, token, id}.
// When `hard` is true (setup()), any failure aborts the test.
export function registerAndLogin(prefix, hard = false) {
  const email = uniqueEmail(prefix);
  const r = register(email);
  const okReg = expectStatus(r, 201, 'register');
  if (!okReg) {
    if (hard) fail(`register ${email} failed: ${r.status} ${r.body}`);
    return null;
  }
  const l = login(email);
  const body = safeJson(l);
  const okLogin = check(l, {
    'login: status 200': (x) => x.status === 200,
    'login: has access_token': () => !!(body && body.access_token),
    'login: token_type Bearer': () => !!(body && body.token_type === 'Bearer'),
  });
  if (!okLogin) {
    if (hard) fail(`login ${email} failed: ${l.status} ${l.body}`);
    return null;
  }
  const reg = safeJson(r);
  return { email, token: body.access_token, id: reg ? reg.id : 0 };
}

// ---------- todo ----------

export function createTodo(token, title, description, opts = {}) {
  const payload = { title };
  if (description !== undefined) payload.description = description;
  return http.post(
    `${TODO_URL}/v1/todos`,
    JSON.stringify(payload),
    params({ token, name: 'POST /v1/todos', status: opts.status || 201, tags: opts.tags }),
  );
}

export function listTodos(token, query = '', opts = {}) {
  const url = query ? `${TODO_URL}/v1/todos?${query}` : `${TODO_URL}/v1/todos`;
  return http.get(url, params({ token, name: 'GET /v1/todos', status: opts.status || 200, tags: opts.tags }));
}

export function getTodo(token, id, opts = {}) {
  return http.get(`${TODO_URL}/v1/todos/${id}`, params({ token, name: 'GET /v1/todos/{id}', status: opts.status || 200, tags: opts.tags }));
}

export function patchTodo(token, id, patch, opts = {}) {
  return http.patch(
    `${TODO_URL}/v1/todos/${id}`,
    JSON.stringify(patch),
    params({ token, name: 'PATCH /v1/todos/{id}', status: opts.status || 200, tags: opts.tags }),
  );
}

export function deleteTodo(token, id, opts = {}) {
  return http.del(`${TODO_URL}/v1/todos/${id}`, null, params({ token, name: 'DELETE /v1/todos/{id}', status: opts.status || 204, tags: opts.tags }));
}

// isTodo checks the Todo shape from CONTRACTS.md.
export function isTodo(b) {
  return (
    !!b &&
    typeof b.id === 'number' &&
    typeof b.user_id === 'number' &&
    typeof b.title === 'string' &&
    typeof b.completed === 'boolean' &&
    'completed_at' in b &&
    typeof b.created_at === 'string' &&
    typeof b.updated_at === 'string'
  );
}

// isPage checks the list envelope {items,page,page_size,total}.
export function isPage(b) {
  return !!b && Array.isArray(b.items) && typeof b.page === 'number' && typeof b.page_size === 'number' && typeof b.total === 'number';
}

// deleteAllTodos removes every todo owned by token (used by teardown()).
// Returns the number of todos deleted.
export function deleteAllTodos(token) {
  let deleted = 0;
  // Always read page 1: deleting shifts the remaining items forward.
  for (let guard = 0; guard < 1000; guard++) {
    const res = listTodos(token, 'page=1&page_size=100', { tags: { phase: 'teardown' } });
    const b = safeJson(res);
    if (res.status !== 200 || !isPage(b) || b.items.length === 0) break;
    for (const t of b.items) {
      const d = deleteTodo(token, t.id, { tags: { phase: 'teardown' } });
      if (d.status === 204) deleted++;
    }
  }
  return deleted;
}

// pick returns a random element of arr.
export function pick(arr) {
  return arr[Math.floor(Math.random() * arr.length)];
}
