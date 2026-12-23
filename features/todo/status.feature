@todo @US-T5
Feature: Complete and reopen
  As a user
  I want to mark a todo as done or not done
  So that I can track progress

  Background:
    Given I am logged in
    And I have a todo "Clean the kitchen"

  Scenario: Complete a todo
    When I send a "POST" request to "/v1/todos/{todo_id}/complete"
    Then the response status should be 200
    And the response field "status" should be "completed"
    And the response should have field "completed_at"
    And the response field "completed_at" should not be "null"

  Scenario: Reopen a completed todo
    Given I send a "POST" request to "/v1/todos/{todo_id}/complete"
    When I send a "POST" request to "/v1/todos/{todo_id}/reopen"
    Then the response status should be 200
    And the response field "status" should be "pending"
    And the response field "completed_at" should be "null"

  Scenario: Completing twice keeps the first completion time
    Given I send a "POST" request to "/v1/todos/{todo_id}/complete"
    And I remember the response field "completed_at"
    When I send a "POST" request to "/v1/todos/{todo_id}/complete"
    Then the response status should be 200
    And the response field "completed_at" should equal the remembered value
