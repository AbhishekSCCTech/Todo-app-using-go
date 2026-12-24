# US-04 Create a todo, US-13 Change history | BR-08, BR-09, BR-10, BR-11, BR-18, BR-22
Feature: Create a todo
  As a user
  I want to create a todo with a title and an optional description
  So that I can record something I need to do

  Background:
    Given the todo service is running at "http://localhost:8082"
    And I am logged in as "alice@example.com" and send my token as "Authorization: Bearer {token}"

  @AC-008 @happy
  Scenario: Create a todo with title and description
    When I send POST "/v1/todos" with body:
      """json
      {"title":"Buy milk","description":"2 litres"}
      """
    Then the response status is 201
    And the response body has an integer "id"
    And "user_id" equals Alice's user id
    And "title" is "Buy milk" and "description" is "2 litres"
    And "completed" is false and "completed_at" is null
    And "created_at" and "updated_at" are RFC 3339 UTC timestamps

  @AC-008 @happy
  Scenario: Create a todo without a description
    When I send POST "/v1/todos" with body:
      """json
      {"title":"Call mum"}
      """
    Then the response status is 201
    And "title" is "Call mum"

  @AC-008
  Scenario: The title is trimmed
    When I send POST "/v1/todos" with body:
      """json
      {"title":"   Buy milk   "}
      """
    Then the response status is 201
    And "title" is "Buy milk"

  @AC-008 @AC-009 @boundary
  Scenario Outline: Title and description length boundaries
    When I send POST "/v1/todos" with a title of <title_len> characters and a description of <desc_len> characters
    Then the response status is <status>

    Examples:
      | title_len | desc_len | status |
      | 1         | 0        | 201    |
      | 200       | 0        | 201    |
      | 201       | 0        | 400    |
      | 10        | 2000     | 201    |
      | 10        | 2001     | 400    |

  @AC-009 @validation
  Scenario Outline: Reject invalid todo input
    When I send POST "/v1/todos" with body:
      """
      <body>
      """
    Then the response status is 400
    And the error code is "validation_failed"
    And no todo and no todo_events row is created

    Examples:
      | case             | body                        |
      | missing title    | {"description":"x"}         |
      | empty title      | {"title":""}                |
      | blank title      | {"title":"     "}           |
      | malformed JSON   | {"title":"Buy milk"         |

  @AC-006 @authentication
  Scenario: Creating without a token is rejected
    When I send POST "/v1/todos" without an Authorization header and body:
      """json
      {"title":"Buy milk"}
      """
    Then the response status is 401
    And the error code is "unauthorized"
    And no todo is created

  @AC-017 @transaction
  Scenario: Create writes its change event in the same transaction
    When I send POST "/v1/todos" with body:
      """json
      {"title":"Audited"}
      """
    Then the response status is 201
    And todo.db has exactly one todo_events row for the new todo id

  @AC-017 @transaction @integration
  Scenario: A failed event write rolls back the create
    Given inserting into todo_events will fail
    When I send POST "/v1/todos" with body:
      """json
      {"title":"Must not persist"}
      """
    Then the response status is 500
    And the error code is "internal_error"
    And todo.db has no todo titled "Must not persist"
