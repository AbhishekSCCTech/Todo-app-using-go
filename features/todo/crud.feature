@todo @US-T2 @US-T3 @US-T4
Feature: View, update and delete a todo
  As a user
  I want to view, edit and delete my todos
  So that my list stays correct and clean

  Background:
    Given I am logged in
    And I have a todo "Write report"

  @US-T2
  Scenario: View my todo
    When I send a "GET" request to "/v1/todos/{todo_id}"
    Then the response status should be 200
    And the response field "id" should be "{todo_id}"
    And the response field "title" should be "Write report"

  @US-T2
  Scenario: View a todo that does not exist
    When I send a "GET" request to "/v1/todos/0190a1b2-0000-7000-8000-000000000000"
    Then the response status should be 404
    And the error code should be "not_found"

  @US-T3
  Scenario: Update some fields only
    When I send a "PATCH" request to "/v1/todos/{todo_id}" with body:
      """
      {"priority": "low", "due_date": "2027-02-01T09:00:00Z"}
      """
    Then the response status should be 200
    And the response field "title" should be "Write report"
    And the response field "priority" should be "low"
    And the response field "due_date" should be "2027-02-01T09:00:00Z"

  @US-T3
  Scenario: Clear the due date and tags
    Given I send a "PATCH" request to "/v1/todos/{todo_id}" with body:
      """
      {"due_date": "2027-02-01T09:00:00Z", "tags": ["work"]}
      """
    When I send a "PATCH" request to "/v1/todos/{todo_id}" with body:
      """
      {"due_date": null, "tags": []}
      """
    Then the response status should be 200
    And the response field "due_date" should be "null"
    And the response field "tags" should have 0 items

  @US-T3
  Scenario: Invalid update
    When I send a "PATCH" request to "/v1/todos/{todo_id}" with body:
      """
      {"title": ""}
      """
    Then the response status should be 422

  @US-T3
  Scenario: Status cannot be changed with PATCH
    When I send a "PATCH" request to "/v1/todos/{todo_id}" with body:
      """
      {"status": "completed"}
      """
    Then the response status should be 422
    And the error code should be "validation_failed"

  @US-T4
  Scenario: Delete my todo
    When I send a "DELETE" request to "/v1/todos/{todo_id}"
    Then the response status should be 204
    When I send a "GET" request to "/v1/todos/{todo_id}"
    Then the response status should be 404

  @US-T4
  Scenario: Delete twice
    Given I send a "DELETE" request to "/v1/todos/{todo_id}"
    When I send a "DELETE" request to "/v1/todos/{todo_id}"
    Then the response status should be 404
