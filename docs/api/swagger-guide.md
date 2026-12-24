# Swagger UI guide

The OpenAPI 3 document for **both** services is `docs/api/openapi.yaml`. It is embedded in the todo binary and served by the todo service:

| URL | What |
|---|---|
| `http://localhost:8082/docs` | Swagger UI (HTML page; the UI assets load from the unpkg CDN, so the browser needs internet access) |
| `http://localhost:8082/docs/openapi.yaml` | The raw spec (`application/yaml`) |

Both are public (no token).

## 1. Start the stack
Any of these exposes auth on `localhost:8081` and todo on `localhost:8082`:
- `docker compose up -d --build`
- `make deploy` (k3d)
- locally: `go run ./services/auth/cmd/auth` and `go run ./services/todo/cmd/todo` with `JWT_SECRET` set to the same value for both.

Open `http://localhost:8082/docs`.

## 2. Get a token
Every operation has its own server, so **Try it out** sends auth calls to `:8081` and todo calls to `:8082` (CORS is open on both).

1. **auth → POST /v1/auth/register** → Try it out → body `{"email":"alice@example.com","password":"s3cret-pass"}` → Execute → `201`.
2. **auth → POST /v1/auth/login** → same body → Execute → `200`. Copy `access_token`.
3. Click **Authorize** (top right), paste the token **without** the `Bearer ` prefix, then Authorize and Close. The token is kept across page reloads (`persistAuthorization`).

## 3. Try the todo API
| Operation | Try | Expect |
|---|---|---|
| POST /v1/todos | `{"title":"Buy milk","description":"2 litres"}` | `201` Todo, `completed:false`, `completed_at:null` |
| GET /v1/todos | `page=1`, `page_size=20`, `completed`, `q=milk`, `sort=-created_at` | `200 {items,page,page_size,total}` |
| GET /v1/todos/{id} | the id from create | `200` Todo; an unknown id or another user's id gives `404` |
| PATCH /v1/todos/{id} | `{"completed":true}` | `200`, `completed_at` set; `{"completed":false}` clears it |
| DELETE /v1/todos/{id} | the id | `204`; again gives `404` |
| auth GET /v1/auth/me, /v1/auth/validate | (token from step 2) | `200` |
| ops GET /healthz, /readyz | choose the service in the server dropdown | `200` (`/readyz` `503` if SQLite is down) |

Errors to try: no token gives `401`, a blank title gives `400 validation_failed`, `page_size=101` gives `400`, registering the same email twice gives `409 email_taken`. Every error has the body `{"error":{"code","message"}}`. Each operation's examples list the exact messages.

## Validating the spec
The repository has no YAML library, so `go test ./docs/api` only checks that every implemented route is present. For full OpenAPI validation, use a linter, for example:
```
docker run --rm -v "$PWD/docs/api:/spec" redocly/cli lint /spec/openapi.yaml
```
