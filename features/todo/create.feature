@todo @US-T1
Feature: Create todo
  As a user
  I want to create a todo with a title, description, due date, priority and tags
  So that I can track what I need to do

  Background:
    Given I am logged in

  Scenario: Create a todo with all fields
    When I send a "POST" request to "/v1/todos" with body:
      """
      {
        "title": "  Buy milk  ",
        "description": "2 litres",
        "priority": "high",
        "due_date": "2027-01-15T18:00:00Z",
        "tags": ["Home", "shopping", "home"]
      }
      """
    Then the response status should be 201
    And the response should have field "id"
    And the response field "title" should be "Buy milk"
    And the response field "description" should be "2 litres"
    And the response field "status" should be "pending"
    And the response field "priority" should be "high"
    And the response field "due_date" should be "2027-01-15T18:00:00Z"
    And the response field "tags" should have 2 items
    And the response field "tags.0" should be "home"
    And the response field "tags.1" should be "shopping"
    And the response field "completed_at" should be "null"

  Scenario: Defaults for optional fields
    When I send a "POST" request to "/v1/todos" with body:
      """
      {"title": "Call mom"}
      """
    Then the response status should be 201
    And the response field "priority" should be "medium"
    And the response field "description" should be ""
    And the response field "due_date" should be "null"
    And the response field "tags" should have 0 items

  Scenario: A due date in the past is allowed
    When I send a "POST" request to "/v1/todos" with body:
      """
      {"title": "Pay last month's bill", "due_date": "2020-01-01T00:00:00Z"}
      """
    Then the response status should be 201

  Scenario Outline: Invalid todo input
    When I send a "POST" request to "/v1/todos" with body:
      """
      <body>
      """
    Then the response status should be 422
    And the error code should be "validation_failed"

    Examples:
      | body                                                   |
      | {}                                                     |
      | {"title": "   "}                                       |
      | {"title": "ok", "priority": "urgent"}                  |
      | {"title": "ok", "due_date": "15-01-2027"}              |
      | {"title": "ok", "tags": ["has space"]}                 |
      | {"title": "ok", "tags": ["a","b","c","d","e","f","g","h","i","j","k"]} |

  Scenario: Title longer than 200 characters
    When I create a todo with a title of 201 characters
    Then the response status should be 422

  Scenario: Malformed JSON
    When I send a "POST" request to "/v1/todos" with body:
      """
      {"title":
      """
    Then the response status should be 400
    And the error code should be "bad_request"

  Scenario: Creating without a token
    When I send it without a token
    And I send a "POST" request to "/v1/todos" with body:
      """
      {"title": "Sneaky"}
      """
    Then the response status should be 401
