# US-11 Delete, US-13 Change history | BR-14, BR-18, BR-22
Feature: Delete a todo
  As a user
  I want to delete a todo
  So that my list holds only what is relevant

  Background:
    Given the todo service is running at "http://localhost:8082"
    And I am logged in as "alice@example.com" and send my token as "Authorization: Bearer {token}"
    And I have a todo T with title "Old task"

  @AC-012 @happy
  Scenario: Delete my todo
    When I send DELETE "/v1/todos/{T.id}"
    Then the response status is 204
    And the response body is empty
    And GET "/v1/todos/{T.id}" returns 404 with error code "not_found"
    And GET "/v1/todos" does not contain T

  @AC-012 @not-found
  Scenario Outline: Delete a todo that does not exist
    When I send DELETE "/v1/todos/<target>"
    Then the response status is 404
    And the error code is "not_found"

    Examples:
      | case                 | target   |
      | never existed        | 999999   |
      | already deleted (T)  | {T.id}   |

  @AC-006 @authentication
  Scenario: Deleting without a token is rejected
    When I send DELETE "/v1/todos/{T.id}" without an Authorization header
    Then the response status is 401
    And the error code is "unauthorized"
    And T still exists

  @AC-017 @transaction @integration
  Scenario: Delete removes the todo and its history atomically
    Given T has todo_events rows "created" and "completed" in todo.db
    When I send DELETE "/v1/todos/{T.id}"
    Then the response status is 204
    And todo.db has no todos row and no todo_events rows for T
    # D-017: todo_events.todo_id is an FK with ON DELETE CASCADE, so the
    # history goes in the same statement and no "deleted" event is kept.
