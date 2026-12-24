# Acceptance criteria (expanded)

This file expands each AC in `.ack/ACCEPTANCE.md` (the source of truth) into the scenario types **success**, **validation**, **authentication**, **authorization**, **boundary** and **error**. A row exists only where the type applies. AC IDs are unchanged, so every row traces to its Gherkin scenario (tagged `@AC-0xx`) and to the test location in [TRACEABILITY.md](TRACEABILITY.md).

Conventions: auth = `http://localhost:8081`, todo = `http://localhost:8082`. "Error `code`" means the body is `{"error":{"code":"code","message":"..."}}` (BR-22). "Alice" and "Bob" are two registered users with valid tokens.

## US-01 Register
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-001 | Given `new@example.com` is not registered, when `POST /v1/auth/register {"email":"new@example.com","password":"s3cretpass"}`, then 201 with `{id,email,created_at}` and no password field. The `users` row holds a bcrypt hash (`$2a$`/`$2b$` prefix) and never the plaintext. |
| Validation | AC-003 | An invalid email (`""`, `not-an-email`, `a@`, `@b.com`), a missing email or password, or a malformed JSON body: 400 `validation_failed`, and no user is created. |
| Validation | AC-003 | A password of 0 or 7 bytes, or 73 bytes or more: 400 `validation_failed`. The limit counts bytes, so 37 two-byte characters (74 bytes) are rejected. |
| Boundary | AC-001, AC-003 | A password of exactly 8 or exactly 72 bytes: 201. 7 or 73 bytes: 400. |
| Error (conflict) | AC-002 | Given `alice@example.com` exists, registering `alice@example.com` or `ALICE@Example.COM` returns 409 `email_taken`, and the original account still logs in with its original password. |

## US-02 Log in
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-004 | Given Alice is registered, when `POST /v1/auth/login` with her credentials, then 200 `{access_token, token_type:"Bearer", expires_in}`, with `expires_in` = `JWT_TTL` in seconds (3600 by default) and a token accepted by `GET /v1/auth/me`. |
| Authentication | AC-004 | A wrong password, or an unknown email: 401 `invalid_credentials`. Both responses have the **same message**. |
| Validation | AC-003, AC-004 | A malformed JSON body on login: 400 `validation_failed` (D-017). |
| Boundary | AC-004 | Login with a different-case email (`ALICE@example.com`) behaves like the registered email (case-insensitive identity, BR-02). |
| Error (persistence) | AC-007 | Given Alice registered and the auth service restarts, when she logs in again, then 200: the account survived in SQLite. |

## US-03 View profile / validate token
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-005 | With a valid token, `GET /v1/auth/me` returns 200 `{id,email,created_at}` and `GET /v1/auth/validate` returns 200 `{user_id,email}` for the token's user. |
| Authentication | AC-006 | With no `Authorization` header, a non-Bearer scheme, a malformed token, a token signed with another secret, an `alg` other than HS256, a wrong `iss`, or an expired token, any protected endpoint on either service (`/v1/auth/me`, `/v1/auth/validate`, all `/v1/todos*`) returns 401 `unauthorized`. |
| Boundary | AC-006 | A token whose `exp` has just passed is rejected (401). The same token before `exp` is accepted. |

## US-04 Create a todo
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-008 | `POST /v1/todos {"title":"Buy milk","description":"2 litres"}` returns 201 Todo with `completed:false`, `completed_at:null`, `user_id` = caller, and `created_at`/`updated_at` set. |
| Success | AC-008 | The description can be omitted: 201. |
| Success | AC-008 | The title `"  Buy milk  "` is stored and returned as `"Buy milk"` (trimmed). |
| Validation | AC-009 | A missing title, `""`, `"   "`, a title of 201 characters, a description of 2001 characters, or a malformed JSON body: 400 `validation_failed`, and no todo or event row is created. |
| Boundary | AC-008, AC-009 | Title of 1 or 200 characters (after trim): 201. 201 characters: 400. Description of 2000 characters: 201. 2001 characters: 400. |
| Authentication | AC-006 | Without a valid token: 401 `unauthorized`, and nothing is created. |
| Error (atomicity) | AC-017 | On success, exactly one `todo_events` row exists for the new todo. If the event insert fails, the API returns 500 `internal_error` and **no** todo row exists (rollback). |

## US-05 List my todos page by page
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-013 | `GET /v1/todos` returns 200 `{items,page,page_size,total}` with only the caller's todos. Without parameters, `page=1` and `page_size=20`. |
| Boundary | AC-013 | Given Alice has 25 todos: `page=1&page_size=20` returns 20 items with total 25. `page=2` returns 5. `page=3` returns `[]` with total 25. `page_size=1` and `page_size=100` are accepted. |
| Validation | AC-013 | `page=0`, `page=-1`, `page_size=0`, `page_size=101`, and non-numeric values such as `page=abc` or `page_size=x`: 400 `validation_failed`. |
| Authentication | AC-006 | Without a valid token: 401 `unauthorized`. |

## US-06 Filter and search
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-014 | `completed=true` returns only completed todos, and `completed=false` only open ones. `total` matches the filter. |
| Success | AC-014 | `q=MILK` matches the title "Buy milk" and the description "...milk..." case-insensitively. Todos matching in neither field are excluded. |
| Boundary | AC-014 | `q` with no matches returns `items: []` with `total: 0`. `completed` and `q` together are combined with AND. `%` and `_` in `q` match literally. |
| Validation | AC-015 | Any `completed` value other than `true` or `false` (e.g. `completed=maybe`): 400 `validation_failed`. |
| Authorization | AC-014, AC-016 | Bob's todos never appear, even when they match `q`. |

## US-07 Sort
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-015 | Each of `created_at`, `-created_at`, `title`, `-title`, `updated_at`, `-updated_at` returns the items in that order. Without `sort`, the order is `-created_at` (newest first). |
| Validation | AC-015 | `sort=priority`, `sort=+title`, `sort=TITLE` or `sort=id`: 400 `validation_failed`. |
| Boundary | AC-015 | Todos with equal sort keys are ordered by `id` in the same direction, so consecutive pages never overlap or skip a todo. |

## US-08 View one todo
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-010 | `GET /v1/todos/{id}` for the caller's todo returns 200 with the full Todo. |
| Error | AC-010 | A nonexistent id (for example `999999`) returns 404 `not_found`. |
| Validation | AC-015 | A non-numeric id (`/v1/todos/abc`) on GET, PATCH or DELETE: 400 `validation_failed`. |
| Authorization | AC-016 | Bob's todo id returns 404 `not_found`, never 403 (see US-12). |
| Authentication | AC-006 | Without a valid token: 401 `unauthorized`. |

## US-09 Update a todo / US-10 Complete or reopen
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-011 | `PATCH /v1/todos/{id} {"title":"New"}` returns 200. The title changes, the description and `completed` are unchanged, `updated_at` is refreshed, and `created_at` is unchanged. |
| Success | AC-011 | `{"description":"..."}` alone changes only the description. |
| Success | AC-011 | `{"completed":true}` returns 200 with `completed:true` and `completed_at` set to a timestamp ≥ `created_at`. Timestamps have fractional seconds. |
| Boundary | AC-011 | `{"completed":true}` on a todo that is already complete returns 200, keeps the original `completed_at`, and refreshes `updated_at`. |
| Success | AC-011 | Reopening with `{"completed":false}` returns 200 with `completed:false` and `completed_at:null`. |
| Validation | AC-009 | A title that is `""`, blank, or 201 characters, a description of 2001 characters, or malformed JSON: 400 `validation_failed`, and the todo is unchanged. |
| Error | AC-010, AC-011 | PATCH on a nonexistent id: 404 `not_found`. |
| Authorization | AC-016 | PATCH on Bob's todo: 404 `not_found`, and Bob's todo is unchanged. |
| Authentication | AC-006 | Without a valid token: 401 `unauthorized`, and the todo is unchanged. |
| Error (atomicity) | AC-017 | A successful PATCH adds exactly one `todo_events` row. If the event insert fails: 500 `internal_error`, and the todo keeps its previous values. |

## US-11 Delete a todo
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-012 | `DELETE /v1/todos/{id}` returns 204 with an empty body. A later `GET /v1/todos/{id}` returns 404, and the todo is no longer in the list. |
| Error | AC-012 | A second DELETE of the same id, or a DELETE of a nonexistent id: 404 `not_found`. |
| Authorization | AC-016 | DELETE on Bob's todo: 404 `not_found`, and Bob can still GET it. |
| Authentication | AC-006 | Without a valid token: 401 `unauthorized`, and the todo still exists. |
| Success (atomicity) | AC-017 | The delete removes the todo and all its `todo_events` rows in one transaction (FK `ON DELETE CASCADE`). No event row survives the delete (D-017). |

## US-12 Keep my todos private
| Type | AC | Given / When / Then |
|---|---|---|
| Authorization | AC-016 | Given Bob owns todo X, when Alice does GET, PATCH or DELETE on X, then 404 `not_found`, the same body as for a nonexistent id, and X is unchanged for Bob. |
| Authorization | AC-016 | Alice's list (with any filter, search or page) never contains Bob's todos, and `total` counts only Alice's. |
| Authorization | AC-008 | The owner of a new todo is the token's user. No request field can set another owner. |

## US-13 Reliable change history
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-017 | Create and update each write one `todo_events` row (`created`, `updated`, `completed` or `reopened`) in the same transaction as the todo change. Delete removes the todo and its events atomically. |
| Error | AC-017 | Integration test (injected failure): when the event insert fails, the todo change is rolled back, and when the todo write fails, no event is stored. |

## US-14 Fast reads that are never stale
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-018 | Given Alice's `GET /v1/todos/{id}` and `GET /v1/todos` responses are cached, when she creates, updates (including complete/reopen) or deletes a todo, then her next GET of the item and the list returns the new state. |
| Boundary | AC-018 | A write by Alice does not change Bob's results, and Bob's cached results are not affected. |
| Error (dependency down) | AC-019 | With Valkey stopped or unreachable, every todo endpoint (create, list, get, patch, delete) still returns its normal status and data from SQLite, a warning is logged, and `/readyz` stays 200 with `"valkey":"down"`. After Valkey returns, no data has been lost. |

## US-15 Health and readiness
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-020 | `GET /healthz` on :8081 and :8082 returns 200 `{"status":"ok"}`, with no token needed. |
| Success | AC-020 | `GET /readyz` returns 200 `{"status":"ready","checks":{"sqlite":"ok",...}}` when SQLite is reachable. |
| Error | AC-020 | When SQLite is unreachable, `/readyz` returns 503. |
| Boundary | AC-020 | Todo service with Valkey down: `/readyz` is still 200, with `checks.valkey = "down"`. |

## US-16 Deploy locally with persistent data
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-021 | `docker compose up --build` starts auth, todo and valkey, and both `/readyz` return 200. |
| Error (restart) | AC-021 | Data created before `docker compose restart` is still there afterwards. |
| Success | AC-022 | `scripts/deploy.sh` deploys to k3d. The Deployments define liveness and readiness probes and CPU/memory requests and limits, take configuration from a ConfigMap and `JWT_SECRET` from a Secret, and mount a PVC for SQLite. |
| Error (pod loss) | AC-022 | After `kubectl delete pod` on auth or todo, the replacement pod serves the data created before. |
| Success | AC-022 | `scripts/teardown.sh` removes the cluster and all its resources. |

## US-17 API documentation
| Type | AC | Given / When / Then |
|---|---|---|
| Success | AC-023 | `GET http://localhost:8082/docs` renders Swagger UI loaded from `/docs/openapi.yaml`, with no token needed. |
| Success | AC-023 | The spec documents every endpoint in CONTRACTS.md with its schemas, every status code, the Bearer requirement and the error body for each error code. |
| Error (drift) | AC-023 | For each documented operation, the real status code and response shape match the spec (checked in T-008). |
