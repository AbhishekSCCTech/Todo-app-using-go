# US-09 Update, US-10 Complete/reopen, US-13 Change history | BR-09, BR-10, BR-12, BR-13, BR-18, BR-22
Feature: Update, complete and reopen a todo
  As a user
  I want to change a todo and mark it complete or reopen it
  So that it stays accurate and I can track what is done and when

  Background:
    Given the todo service is running at "http://localhost:8082"
    And I am logged in as "alice@example.com" and send my token as "Authorization: Bearer {token}"
    And I have an open todo T with title "Buy milk" and description "2 litres"

  @AC-011 @happy
  Scenario: Update only the title
    When I send PATCH "/v1/todos/{T.id}" with body:
      """json
      {"title":"Buy oat milk"}
      """
    Then the response status is 200
    And "title" is "Buy oat milk"
    And "description" is still "2 litres" and "completed" is still false
    And "created_at" is unchanged
    And "updated_at" is refreshed to the update time and is not earlier than "created_at"

  @AC-011 @happy
  Scenario: Update only the description
    When I send PATCH "/v1/todos/{T.id}" with body:
      """json
      {"description":"3 litres, semi-skimmed"}
      """
    Then the response status is 200
    And "description" is "3 litres, semi-skimmed" and "title" is still "Buy milk"

  @AC-011 @happy
  Scenario: Complete a todo
    When I send PATCH "/v1/todos/{T.id}" with body:
      """json
      {"completed":true}
      """
    Then the response status is 200
    And "completed" is true
    And "completed_at" is an RFC 3339 timestamp not earlier than "created_at"
    And GET "/v1/todos/{T.id}" returns the same "completed" and "completed_at"

  @AC-011 @boundary
  Scenario: Completing an already completed todo keeps completed_at
    Given T was completed at time C
    When I send PATCH "/v1/todos/{T.id}" with body:
      """json
      {"completed":true}
      """
    Then the response status is 200
    And "completed_at" is still C
    And "updated_at" is refreshed and has fractional seconds

  @AC-011 @happy
  Scenario: Reopen a completed todo
    Given T is completed
    When I send PATCH "/v1/todos/{T.id}" with body:
      """json
      {"completed":false}
      """
    Then the response status is 200
    And "completed" is false
    And "completed_at" is null

  @AC-009 @validation
  Scenario Outline: Reject an invalid update and leave the todo unchanged
    When I send PATCH "/v1/todos/{T.id}" with body:
      """
      <body>
      """
    Then the response status is 400
    And the error code is "validation_failed"
    And GET "/v1/todos/{T.id}" still returns title "Buy milk" and description "2 litres"

    Examples:
      | case                   | body                         |
      | empty title            | {"title":""}                 |
      | blank title            | {"title":"   "}              |
      | malformed JSON         | {"title":                    |
      | wrong type             | {"completed":"yes"}          |

  @AC-009 @boundary
  Scenario Outline: Length limits apply to updates
    When I send PATCH "/v1/todos/{T.id}" with a <field> of <length> characters
    Then the response status is <status>

    Examples:
      | field       | length | status |
      | title       | 200    | 200    |
      | title       | 201    | 400    |
      | description | 2000   | 200    |
      | description | 2001   | 400    |

  @AC-015 @validation
  Scenario: Reject a non-numeric id on update
    When I send PATCH "/v1/todos/abc" with body:
      """json
      {"title":"x"}
      """
    Then the response status is 400
    And the error code is "validation_failed"

  @AC-010 @AC-011 @not-found
  Scenario: Update a todo that does not exist
    When I send PATCH "/v1/todos/999999" with body:
      """json
      {"title":"x"}
      """
    Then the response status is 404
    And the error code is "not_found"

  @AC-017 @transaction
  Scenario: An update writes its change event in the same transaction
    When I send PATCH "/v1/todos/{T.id}" with body:
      """json
      {"completed":true}
      """
    Then the response status is 200
    And todo.db has one more todo_events row for T than before

  @AC-017 @transaction @integration
  Scenario: A failed event write rolls back the update
    Given inserting into todo_events will fail
    When I send PATCH "/v1/todos/{T.id}" with body:
      """json
      {"title":"Must not persist"}
      """
    Then the response status is 500
    And the error code is "internal_error"
    And T in todo.db still has title "Buy milk"
