@todo @US-T9
Feature: My tags
  As a user
  I want to see which tags I use
  So that I can filter by them

  Scenario: List tags in use with counts
    Given I am logged in
    And I have the following todos:
      | title        | tags          |
      | Buy milk     | home,shopping |
      | Fix bike     | home          |
      | Write report | work          |
    When I send a "GET" request to "/v1/tags"
    Then the response status should be 200
    And the response field "" should have 3 items
    And the response field "0.name" should be "home"
    And the response field "0.count" should be "2"
    And the response field "1.name" should be "shopping"
    And the response field "2.name" should be "work"

  Scenario: Tags no longer used disappear
    Given I am logged in
    And I have the following todos:
      | title    | tags |
      | Fix bike | bike |
    When I send a "DELETE" request to "/v1/todos/{todo_id}"
    And I send a "GET" request to "/v1/tags"
    Then the response field "" should have 0 items
