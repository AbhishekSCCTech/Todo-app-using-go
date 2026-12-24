# US-15 Health and readiness | BR-21
Feature: Liveness and readiness probes
  As an operator
  I want liveness and readiness endpoints on both services
  So that the orchestrator restarts dead pods and routes traffic only to ready ones

  @AC-020 @happy
  Scenario Outline: Liveness on both services needs no token
    When I send GET "<base>/healthz" without an Authorization header
    Then the response status is 200
    And the response body is {"status":"ok"}

    Examples:
      | base                  |
      | http://localhost:8081 |
      | http://localhost:8082 |

  @AC-020 @happy
  Scenario Outline: Ready when SQLite is reachable
    Given the <service> service's SQLite database is reachable
    When I send GET "<base>/readyz"
    Then the response status is 200
    And "status" is "ready" and "checks.sqlite" is "ok"

    Examples:
      | service | base                  |
      | auth    | http://localhost:8081 |
      | todo    | http://localhost:8082 |

  @AC-020 @error @integration
  Scenario Outline: Not ready when SQLite is unreachable
    Given the <service> service's SQLite database is closed or unreachable
    When I send GET "/readyz" to the <service> service
    Then the response status is 503
    And "checks.sqlite" is not "ok"

    Examples:
      | service |
      | auth    |
      | todo    |

  @AC-020 @boundary
  Scenario: Valkey down is reported but does not fail todo readiness
    Given the todo service's SQLite is reachable and Valkey is stopped
    When I send GET "http://localhost:8082/readyz"
    Then the response status is 200
    And "checks.sqlite" is "ok" and "checks.valkey" is "down"
