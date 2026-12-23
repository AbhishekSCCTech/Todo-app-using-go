# Todo-app-using-go

A Todo API in Go, split into an **auth** service and a **todo** service, built with **go-kit**, **SQLite** and **Valkey**, and deployed locally on **k3d**.

| | |
|---|---|
| Goal & scope | [.ack/PROJECT.md](.ack/PROJECT.md) |
| Architecture | [docs/architecture.md](docs/architecture.md) |
| User stories & acceptance criteria | [docs/stories.md](docs/stories.md) |
| Gherkin features (executable AC) | [features/](features/) |
| Design decisions (why) | [docs/slices/00-project/brainstorm.md](docs/slices/00-project/brainstorm.md) |
| Reconciliation log | [.ack/reconciliation-log.md](.ack/reconciliation-log.md) |

## How we work
Every slice follows the ack loop: **Idea → Brainstorm → Prep → Implement → Validate**. The notes for each slice are in `docs/slices/`. Issues and milestones are tracked in GitHub Issues, and all commits follow [Conventional Commits](https://www.conventionalcommits.org/).

## Prerequisites (Windows)
```powershell
winget install GoLang.Go Docker.DockerDesktop k3d.k3d Kubernetes.kubectl k6.k6 GitHub.cli Task.Task
```

## First-time setup
```sh
git config core.hooksPath .githooks   # enforce conventional commits
gh auth login
sh scripts/github-setup.sh            # labels, milestones, issues (run once)
```

## Run the services locally
```sh
task setup        # git hook + RSA keys in keys/
task valkey       # Valkey in docker
task run:auth     # http://localhost:8081/docs
task run:todo     # http://localhost:8082/docs   (second terminal)
task test         # vet + gofmt + unit tests
```

## Status
| Slice | State |
|---|---|
| S0 Project setup | 🟡 done; GitHub issues pending `gh auth login` |
| S1 Auth service | 🟢 code + tests done; live run pending Docker |
| S2 Todo service | 🟢 code + tests done; live run pending Docker |
| S3 Docs & e2e | ⚪ |
| S4 Load testing | ⚪ |
| S5 Deploy (k3d) | ⚪ |
| S6 Final validation | ⚪ |
