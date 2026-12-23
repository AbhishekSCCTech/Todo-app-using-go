@platform @US-P1
Feature: Health checks
  As an operator
  I want liveness and readiness endpoints
  So that Kubernetes can restart and route correctly

  Scenario Outline: Service is alive and ready
    When I call "<service>" at "<path>"
    Then the response status should be 200

    Examples:
      | service | path     |
      | auth    | /healthz |
      | auth    | /readyz  |
      | todo    | /healthz |
      | todo    | /readyz  |

  Scenario Outline: API docs are served
    When I call "<service>" at "<path>"
    Then the response status should be 200

    Examples:
      | service | path          |
      | auth    | /docs         |
      | auth    | /openapi.yaml |
      | todo    | /docs         |
      | todo    | /openapi.yaml |
