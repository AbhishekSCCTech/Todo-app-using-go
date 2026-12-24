# US-12 Keep my todos private | BR-08, BR-14, BR-16
Feature: Per-user todo isolation
  As a user
  I want no other user to read, change, delete or even detect my todos
  So that my data stays private

  Background:
    Given the todo service is running at "http://localhost:8082"
    And users "alice@example.com" and "bob@example.com" are registered and logged in
    And Bob has a todo B with title "Bob secret milk" and completed false

  @AC-016 @authorization
  Scenario Outline: Alice cannot access Bob's todo, and its existence is not revealed
    When Alice sends <method> "/v1/todos/{B.id}" with body <body>
    Then the response status is 404
    And the error code is "not_found"
    And the error body is identical to the one for "/v1/todos/999999"
    And Bob's GET "/v1/todos/{B.id}" returns title "Bob secret milk" and completed false

    Examples:
      | method | body                                   |
      | GET    | none                                   |
      | PATCH  | {"title":"hacked","completed":true}    |
      | DELETE | none                                   |

  @AC-016 @authorization
  Scenario Outline: Alice's list never contains Bob's todos
    Given Alice has 2 todos with titles containing "milk"
    When Alice sends GET "/v1/todos<query>"
    Then the response status is 200
    And no item has Bob's user_id
    And "total" counts only Alice's todos

    Examples:
      | query                         |
      |                               |
      | ?q=milk                       |
      | ?completed=false              |
      | ?page=1&page_size=100         |

  @AC-008 @AC-016 @authorization
  Scenario: A new todo always belongs to the caller
    When Alice sends POST "/v1/todos" with body:
      """json
      {"title":"Mine"}
      """
    Then the response status is 201
    And "user_id" equals Alice's user id
    And Bob's GET "/v1/todos" does not contain "Mine"
