# User stories

Source of truth for behavior: `.ack/ACCEPTANCE.md` (AC-001…AC-023), `docs/architecture/CONTRACTS.md`, `.ack/DECISIONS.md`.
Rules referenced as BR-xx are in [BUSINESS-RULES.md](BUSINESS-RULES.md); expanded scenarios are in [ACCEPTANCE-CRITERIA.md](ACCEPTANCE-CRITERIA.md); the full map is in [TRACEABILITY.md](TRACEABILITY.md).

## Actors
| Actor | Description |
|---|---|
| Visitor | Not yet authenticated; can register and log in. |
| User | Holds a valid JWT; manages only their own todos. |
| Client service | Another service or tool that needs to check a token. |
| Operator | Runs and monitors the platform (Docker Compose, k3d). |
| API consumer | Developer integrating with the API. |

## Identity (auth service, :8081)

### US-01 Register
As a **visitor**, I want to **register with my email and a password**, so that **I get a personal account for my todos**.
- AC: AC-001, AC-002, AC-003 · BR-01…BR-04
- Feature: [auth_registration.feature](../gherkin/auth_registration.feature)

### US-02 Log in
As a **registered user**, I want to **log in with my email and password and receive an access token**, so that **I can call the todo API**.
- AC: AC-004, AC-007 · BR-05, BR-06, BR-23
- Feature: [auth_login.feature](../gherkin/auth_login.feature)

### US-03 View my profile and validate a token
As a **user** (or **client service**), I want to **see the identity behind a token, or be told it is invalid**, so that **I know who is signed in and invalid tokens are rejected everywhere**.
- AC: AC-005, AC-006 · BR-06, BR-07
- Feature: [auth_token.feature](../gherkin/auth_token.feature)

## Todos (todo service, :8082; every endpoint requires a Bearer token)

### US-04 Create a todo
As a **user**, I want to **create a todo with a title and an optional description**, so that **I can record something I need to do**.
- AC: AC-008, AC-009, AC-006 · BR-08…BR-11
- Feature: [todo_create.feature](../gherkin/todo_create.feature)

### US-05 List my todos page by page
As a **user**, I want to **list my todos in pages**, so that **long lists stay fast and readable**.
- AC: AC-013 · BR-15
- Feature: [todo_read_list.feature](../gherkin/todo_read_list.feature)

### US-06 Filter and search my todos
As a **user**, I want to **filter my todos by completion state and search title or description text**, so that **I find the right todos quickly**.
- AC: AC-014 · BR-16
- Feature: [todo_read_list.feature](../gherkin/todo_read_list.feature)

### US-07 Sort my todos
As a **user**, I want to **sort my todos by creation time, update time or title**, so that **I see them in the order that suits me**.
- AC: AC-015 · BR-17
- Feature: [todo_read_list.feature](../gherkin/todo_read_list.feature)

### US-08 View one todo
As a **user**, I want to **open a single todo by its id**, so that **I can see all its details**.
- AC: AC-010 · BR-14
- Feature: [todo_read_list.feature](../gherkin/todo_read_list.feature)

### US-09 Update a todo
As a **user**, I want to **change the title or description of a todo**, so that **it stays accurate**.
- AC: AC-011, AC-009 · BR-09, BR-10, BR-12
- Feature: [todo_update_complete.feature](../gherkin/todo_update_complete.feature)

### US-10 Complete or reopen a todo
As a **user**, I want to **mark a todo complete, or reopen it**, so that **I can track what is done and when**.
- AC: AC-011 · BR-13
- Feature: [todo_update_complete.feature](../gherkin/todo_update_complete.feature)

### US-11 Delete a todo
As a **user**, I want to **delete a todo**, so that **my list holds only what is relevant**.
- AC: AC-012 · BR-14
- Feature: [todo_delete.feature](../gherkin/todo_delete.feature)

### US-12 Keep my todos private
As a **user**, I want **no other user to read, change, delete or even detect my todos**, so that **my data stays private**.
- AC: AC-016, AC-006 · BR-07, BR-08, BR-14
- Feature: [todo_isolation.feature](../gherkin/todo_isolation.feature)

### US-13 Reliable change history
As an **operator**, I want **every todo change recorded in a change history atomically with the change itself**, so that **history and data never disagree**.
- AC: AC-017 · BR-18
- Feature: [todo_create.feature](../gherkin/todo_create.feature), [todo_update_complete.feature](../gherkin/todo_update_complete.feature), [todo_delete.feature](../gherkin/todo_delete.feature)

### US-14 Fast reads that are never stale
As a **user**, I want **repeated reads of my todos to be served quickly from a cache without ever showing outdated data, and to keep working if the cache is down**, so that **the app feels fast and stays correct and available**.
- AC: AC-018, AC-019 · BR-19, BR-20
- Feature: [todo_cache.feature](../gherkin/todo_cache.feature)

## Operations

### US-15 Health and readiness
As an **operator**, I want **liveness and readiness endpoints on both services**, so that **the orchestrator restarts dead pods and only routes traffic to services that can reach their database**.
- AC: AC-020 · BR-21
- Feature: [health.feature](../gherkin/health.feature)

### US-16 Deploy locally with persistent data
As an **operator**, I want **to start the whole platform with one command on Docker Compose or a local k3d cluster, with data that survives restarts**, so that **I can run, test and demo it reproducibly**.
- AC: AC-021, AC-022, AC-007 · BR-23, BR-24
- Feature: [deployment.feature](../gherkin/deployment.feature)

### US-17 Discoverable API documentation
As an **API consumer**, I want **an interactive OpenAPI/Swagger UI that matches the implementation**, so that **I can learn and try every endpoint without reading code**.
- AC: AC-023 · BR-22
- Feature: [api_docs.feature](../gherkin/api_docs.feature)
