@auth @US-A6
Feature: My profile
  As a user
  I want to see my account details
  So that I know which account I'm using

  Scenario: Get my profile
    Given I am logged in
    When I send a "GET" request to "/v1/auth/me"
    Then the response status should be 200
    And the response field "email" should be "{email}"
    And the response should have field "id"
    And the response should have field "created_at"

  Scenario: Missing token
    When I send it without a token
    And I send a "GET" request to "/v1/auth/me"
    Then the response status should be 401
    And the error code should be "unauthorized"

  Scenario: Invalid token
    When I send it with token "not.a.jwt"
    And I send a "GET" request to "/v1/auth/me"
    Then the response status should be 401
