@auth @US-A5
Feature: Logout
  As a user
  I want to log out
  So that my tokens can't be used any more

  Background:
    Given I am logged in

  Scenario: Logout revokes the access token in both services
    When I send a "POST" request to "/v1/auth/logout" with body:
      """
      {"refresh_token": "{refresh_token}"}
      """
    Then the response status should be 204
    When I send a "GET" request to "/v1/auth/me"
    Then the response status should be 401
    When I send a "GET" request to "/v1/todos"
    Then the response status should be 401

  Scenario: Logout revokes the refresh token
    Given I log out
    When I send a "POST" request to "/v1/auth/refresh" with body:
      """
      {"refresh_token": "{refresh_token}"}
      """
    Then the response status should be 401

  Scenario: Logout without a token
    When I send it without a token
    And I send a "POST" request to "/v1/auth/logout"
    Then the response status should be 401
