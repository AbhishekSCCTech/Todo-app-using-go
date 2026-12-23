# Gherkin features

These files are the **acceptance criteria** from `docs/stories.md` in executable form. godog runs them from `e2e/` against `BASE_URL`.

## Shared step vocabulary
| Step | Meaning |
|---|---|
| `Given I am a new user` | generates a unique email + password; nothing is registered yet |
| `Given I am a registered user` | a new user that is already registered |
| `Given I am logged in` / `Given I am logged in as "alice"` | registered + logged in; the tokens are remembered for that name |
| `When I switch to "bob"` | following requests use bob's tokens |
| `Given I have a todo "<title>"` | creates a todo; its id is remembered as `{todo_id}` |
| `Given I have the following todos:` | creates todos from a table (title, priority, status, due_date, tags) |
| `When I send a "<METHOD>" request to "<path>"` | request without a body (with my token if I am logged in) |
| `When I send a "<METHOD>" request to "<path>" with body:` | JSON doc-string body |
| `When I send it without a token` / `with token "<value>"` | overrides the Authorization header for the next request |
| `Then the response status should be <code>` | checks the HTTP status |
| `Then the error code should be "<code>"` | checks `error.code` |
| `Then the response field "<path>" should be "<value>"` | JSON path (dot notation; `items.0.title`); `null` means JSON null |
| `Then the response should have field "<path>"` / `should not have field` | checks the field exists / does not exist |
| `Then the response field "<path>" should have <n> items` | array length |
| `Then the todo titles should be "<a>, <b>, …"` | the order of `items[].title` in a list response |
| `Then the response field "<path>" should not be "<value>"` | negative check |
| `Given I remember the response field "<path>"` / `Then the response field "<path>" should equal the remembered value` | compares values across requests |
| `When I create a todo with a title of <n> characters` | boundary helper |
| `Given I fail to log in <n> times` / `Given I log in successfully` | rate-limit helpers |
| `Given I refresh my tokens` / `Given I log out` | auth helpers (keep the old refresh token as `{old_refresh_token}`) |
| `When I call "<auth\|todo>" at "<path>"` | plain GET on a specific service (health, docs) |

## Routing
The e2e client sends `/v1/auth/*` to `AUTH_URL` and everything else to `TODO_URL`. Both default to `BASE_URL`, which is the ingress on k3d. With docker compose, set `AUTH_URL=http://localhost:8081` and `TODO_URL=http://localhost:8082`.

## Placeholders (replaced in paths and bodies)
| Placeholder | Replaced with |
|---|---|
| `{email}` | the current user's generated email (`{EMAIL}` is the upper-case version) |
| `{password}` | the current user's password |
| `{todo_id}` | the last created todo's id (`{todo_id:alice}` is the last one created by alice) |
| `{refresh_token}`, `{old_refresh_token}` | the current and previous refresh tokens |
| `{access_token}` | the current access token |
