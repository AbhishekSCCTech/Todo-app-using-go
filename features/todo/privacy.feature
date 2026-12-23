@todo @US-T10
Feature: Privacy between users
  As a user
  I want my todos to be invisible to other users
  So that my data is private

  Background:
    Given I am logged in as "alice"
    And I have a todo "Alice's secret plan"
    And I am logged in as "bob"
    And I have a todo "Bob's groceries"

  Scenario: Bob only sees his own todos
    When I switch to "bob"
    And I send a "GET" request to "/v1/todos"
    Then the response field "total" should be "1"
    And the todo titles should be "Bob's groceries"

  Scenario Outline: Bob cannot touch Alice's todo
    When I switch to "bob"
    And I send a "<method>" request to "/v1/todos/{todo_id:alice}<suffix>"
    Then the response status should be 404

    Examples:
      | method | suffix    |
      | GET    |           |
      | PATCH  |           |
      | DELETE |           |
      | POST   | /complete |
      | POST   | /reopen   |

  Scenario: Alice's todo is untouched after Bob's attempts
    Given I switch to "bob"
    And I send a "DELETE" request to "/v1/todos/{todo_id:alice}"
    When I switch to "alice"
    And I send a "GET" request to "/v1/todos/{todo_id:alice}"
    Then the response status should be 200
