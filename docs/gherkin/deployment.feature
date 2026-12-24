# US-16 Deploy locally with persistent data | BR-23, BR-24
Feature: Local deployment with persistent data
  As an operator
  I want to start the platform with one command on Docker Compose or k3d, with data that survives restarts
  So that I can run, test and demo it reproducibly

  @AC-021 @compose
  Scenario: Docker Compose starts the full stack
    When I run "docker compose up --build -d"
    Then containers for auth, todo and valkey are running
    And GET "http://localhost:8081/readyz" and GET "http://localhost:8082/readyz" return 200

  @AC-021 @AC-007 @compose @persistence
  Scenario: Data survives docker compose restart
    Given the stack is up, "alice@example.com" is registered and has a todo "Persist me"
    When I run "docker compose restart"
    And both /readyz endpoints return 200
    Then "alice@example.com" can log in
    And her GET "/v1/todos" contains "Persist me"

  @AC-022 @k8s
  Scenario: Deploy to a local k3d cluster
    When I run "scripts/deploy.sh"
    Then the auth, todo and valkey Deployments are available in the cluster
    And the auth and todo Deployments define liveness (/healthz) and readiness (/readyz) probes
    And every container defines CPU and memory requests and limits
    And non-secret settings come from a ConfigMap and JWT_SECRET comes from a Secret
    And the auth and todo pods mount a PersistentVolumeClaim at their SQLite data path

  @AC-022 @k8s @persistence
  Scenario Outline: SQLite data survives a pod delete
    Given the cluster is deployed, "alice@example.com" is registered and has a todo "Survive pod loss"
    When I run "kubectl delete pod -l app=<app>"
    And the replacement pod becomes Ready
    Then "alice@example.com" can log in
    And her GET "/v1/todos" contains "Survive pod loss"

    Examples:
      | app  |
      | auth |
      | todo |

  @AC-022 @k8s
  Scenario: Teardown removes everything
    Given the cluster is deployed
    When I run "scripts/teardown.sh"
    Then the k3d cluster and all its resources no longer exist
