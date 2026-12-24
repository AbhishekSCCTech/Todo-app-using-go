# Todo platform - developer tasks.
#
# make is optional (it is often missing on Windows). Equivalent commands, run
# from the repo root in bash / Git Bash:
#   fmt          gofmt -l -w .
#   vet          go vet ./...
#   test         go test ./...
#   run-auth     JWT_SECRET=dev-secret go run ./services/auth/cmd/auth
#   run-todo     JWT_SECRET=dev-secret VALKEY_ADDR=localhost:6379 go run ./services/todo/cmd/todo
#   compose-up   docker compose up -d --build
#   compose-down docker compose down          (add -v to delete the SQLite volumes)
#   e2e          go test -tags e2e ./tests/e2e/...   (needs the services running)
#   k6           k6 run load-tests/k6/<script>.js
#   deploy       bash scripts/deploy.sh
#   teardown     bash scripts/teardown.sh     (--all also runs docker compose down -v)

JWT_SECRET ?= dev-only-insecure-jwt-secret-change-me
VALKEY_ADDR ?= localhost:6379
AUTH_URL ?= http://localhost:8081
TODO_URL ?= http://localhost:8082
SCRIPT ?= smoke.js

.PHONY: fmt vet test run-auth run-todo compose-up compose-down e2e k6 deploy teardown

fmt:
	gofmt -l -w .

vet:
	go vet ./...

test:
	go test ./...

run-auth:
	JWT_SECRET=$(JWT_SECRET) AUTH_DB_PATH=./data/auth.db go run ./services/auth/cmd/auth

run-todo:
	JWT_SECRET=$(JWT_SECRET) TODO_DB_PATH=./data/todo.db VALKEY_ADDR=$(VALKEY_ADDR) go run ./services/todo/cmd/todo

compose-up:
	JWT_SECRET=$(JWT_SECRET) docker compose up -d --build

compose-down:
	docker compose down

e2e:
	AUTH_URL=$(AUTH_URL) TODO_URL=$(TODO_URL) go test -count=1 -tags e2e ./tests/e2e/...

k6:
	k6 run -e AUTH_URL=$(AUTH_URL) -e TODO_URL=$(TODO_URL) load-tests/k6/$(SCRIPT)

deploy:
	bash scripts/deploy.sh

teardown:
	bash scripts/teardown.sh
