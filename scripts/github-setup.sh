#!/bin/sh
# One-time GitHub setup: labels, milestones (one per slice), and one issue per user story.
# Needs: gh CLI, logged in (gh auth login). Run from the repo root:  sh scripts/github-setup.sh
# Issue bodies reference docs/stories.md and the feature files (derive-and-reference).
set -e

repo=$(gh repo view --json nameWithOwner -q .nameWithOwner)
blob="https://github.com/$repo/blob/main"
echo "Setting up $repo"

# ---------- labels ----------
label() { gh label create "$1" --color "$2" --description "$3" --force >/dev/null; }
label "type:story"    "1d76db" "User story with acceptance criteria"
label "type:task"     "c5def5" "Technical task"
label "type:bug"      "d73a4a" "Something is wrong"
label "svc:auth"      "5319e7" "Auth service"
label "svc:todo"      "0e8a16" "Todo service"
label "area:platform" "fbca04" "Shared platform code / ops"
label "area:test"     "bfd4f2" "e2e / load tests"
label "area:deploy"   "f9d0c4" "Docker / k3d / manifests"
label "area:docs"     "0075ca" "Documentation"

# ---------- milestones ----------
milestone() {
  gh api "repos/$repo/milestones" -f title="$1" -f description="$2" >/dev/null 2>&1 || true
}
milestone "S0 Project setup"     "Project loop: docs, stories, features, repo hygiene"
milestone "S1 Auth service"      "Register, login, refresh, logout, me, rate limit, health"
milestone "S2 Todo service"      "CRUD, status, filters, sort, tags, privacy, cache"
milestone "S3 Docs & e2e"        "Swagger UI and godog e2e for all features"
milestone "S4 Load testing"      "k6 scenarios and results"
milestone "S5 Deploy"            "Docker images, k3d cluster, kustomize manifests"
milestone "S6 Final validation"  "Project-level reconciliation and README"

# ---------- issues ----------
# issue <title> <labels> <milestone> <story-anchor> <feature-path-or-dash>
issue() {
  body="Acceptance criteria: [$4 in docs/stories.md]($blob/docs/stories.md)"
  if [ "$5" != "-" ]; then body="$body
Executable AC: [\`$5\`]($blob/$5)"; fi
  body="$body

Definition of done: AC scenarios pass (unit + e2e), OpenAPI updated, conventional commit references this issue."
  gh issue create --title "$1" --label "$2" --milestone "$3" --body "$body" >/dev/null
  echo "  + $1"
}

issue "chore: project loop docs, stories and Gherkin features" "type:task,area:docs" "S0 Project setup" "all stories" "-"
issue "ci: commit-msg hook and GitHub Actions (vet, test, build)" "type:task,area:platform" "S0 Project setup" "US-P6" "-"

issue "US-A1 Register"            "type:story,svc:auth" "S1 Auth service" "US-A1" "features/auth/register.feature"
issue "US-A2 Login"               "type:story,svc:auth" "S1 Auth service" "US-A2" "features/auth/login.feature"
issue "US-A3 Login rate limit"    "type:story,svc:auth" "S1 Auth service" "US-A3" "features/auth/login.feature"
issue "US-A4 Refresh token"       "type:story,svc:auth" "S1 Auth service" "US-A4" "features/auth/refresh.feature"
issue "US-A5 Logout"              "type:story,svc:auth" "S1 Auth service" "US-A5" "features/auth/logout.feature"
issue "US-A6 My profile"          "type:story,svc:auth" "S1 Auth service" "US-A6" "features/auth/me.feature"
issue "US-P1 Health checks"       "type:story,area:platform" "S1 Auth service" "US-P1" "features/platform/health.feature"

issue "US-T1 Create todo"         "type:story,svc:todo" "S2 Todo service" "US-T1" "features/todo/create.feature"
issue "US-T2 View a todo"         "type:story,svc:todo" "S2 Todo service" "US-T2" "features/todo/crud.feature"
issue "US-T3 Update a todo"       "type:story,svc:todo" "S2 Todo service" "US-T3" "features/todo/crud.feature"
issue "US-T4 Delete a todo"       "type:story,svc:todo" "S2 Todo service" "US-T4" "features/todo/crud.feature"
issue "US-T5 Complete / reopen"   "type:story,svc:todo" "S2 Todo service" "US-T5" "features/todo/status.feature"
issue "US-T6 List with pagination" "type:story,svc:todo" "S2 Todo service" "US-T6" "features/todo/list.feature"
issue "US-T7 Filter and search"   "type:story,svc:todo" "S2 Todo service" "US-T7" "features/todo/list.feature"
issue "US-T8 Sort"                "type:story,svc:todo" "S2 Todo service" "US-T8" "features/todo/list.feature"
issue "US-T9 My tags"             "type:story,svc:todo" "S2 Todo service" "US-T9" "features/todo/tags.feature"
issue "US-T10 Privacy"            "type:story,svc:todo" "S2 Todo service" "US-T10" "features/todo/privacy.feature"
issue "US-T11 Fast repeated lists (cache)" "type:story,svc:todo" "S2 Todo service" "US-T11" "features/todo/list.feature"

issue "US-P2 API documentation (Swagger UI)" "type:story,area:docs" "S3 Docs & e2e" "US-P2" "features/platform/health.feature"
issue "US-P3 End-to-end tests (godog)"       "type:story,area:test" "S3 Docs & e2e" "US-P3" "-"
issue "US-P4 Load tests (k6)"                "type:story,area:test" "S4 Load testing" "US-P4" "-"
issue "US-P5 Local Kubernetes deploy (k3d)"  "type:story,area:deploy" "S5 Deploy" "US-P5" "-"
issue "chore: final project validation and README" "type:task,area:docs" "S6 Final validation" "all stories" "-"

echo "Done. Optional board: gh project create --owner @me --title 'Todo App'  (then link issues in the UI)"
