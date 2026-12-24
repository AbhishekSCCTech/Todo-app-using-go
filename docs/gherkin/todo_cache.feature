# US-14 Fast reads that are never stale | BR-19, BR-20, BR-21
Feature: Cached reads with invalidation and fail-open
  As a user
  I want repeated reads served from a cache that is never stale and never a single point of failure
  So that the app is fast, correct and available

  Background:
    Given the todo service is running at "http://localhost:8082" with VALKEY_ADDR set and Valkey reachable
    And I am logged in as "alice@example.com" and send my token as "Authorization: Bearer {token}"
    And I have a todo T with title "Buy milk"
    And I have read GET "/v1/todos/{T.id}" and GET "/v1/todos" once, so both are cached

  @AC-018 @happy
  Scenario Outline: A write invalidates my cached item and list
    When I <write>
    Then the next GET "/v1/todos/{T.id}" returns <item_result>
    And the next GET "/v1/todos" returns <list_result>

    Examples:
      | write                                                    | item_result                    | list_result                          |
      | send PATCH "/v1/todos/{T.id}" with {"title":"Buy bread"}   | 200 with title "Buy bread"     | T with title "Buy bread"             |
      | send PATCH "/v1/todos/{T.id}" with {"completed":true}      | 200 with completed true        | T with completed true                |
      | send POST "/v1/todos" with {"title":"New one"}             | 200 with title "Buy milk"      | "New one" included, total +1         |
      | send DELETE "/v1/todos/{T.id}"                             | 404 not_found                  | T absent, total -1                   |

  @AC-018 @boundary
  Scenario: One user's write does not affect another user's results
    Given "bob@example.com" is logged in and has read his GET "/v1/todos"
    When I send POST "/v1/todos" with body:
      """json
      {"title":"Alice only"}
      """
    Then Bob's next GET "/v1/todos" does not contain "Alice only"

  @AC-019 @AC-020 @resilience
  Scenario: Todo endpoints keep working from SQLite when Valkey is down
    Given Valkey is stopped
    When I send POST "/v1/todos" with body:
      """json
      {"title":"Offline cache"}
      """
    Then the response status is 201
    And GET "/v1/todos/{new.id}" returns 200
    And GET "/v1/todos" returns 200 and contains "Offline cache"
    And PATCH "/v1/todos/{new.id}" with {"completed":true} returns 200
    And DELETE "/v1/todos/{T.id}" returns 204
    And the todo service logs a warning about the cache
    And GET "/readyz" returns 200 with "checks.valkey" equal to "down"

  @AC-019 @resilience
  Scenario: No data is lost after Valkey comes back
    Given Valkey is stopped
    And I send POST "/v1/todos" with body:
      """json
      {"title":"Written while down"}
      """
    When Valkey is started again
    Then GET "/v1/todos" returns 200 and contains "Written while down"
