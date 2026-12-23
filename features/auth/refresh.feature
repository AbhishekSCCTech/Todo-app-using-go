@auth @US-A4
Feature: Refresh token
  As a user
  I want to get a new access token without logging in again
  So that my session continues

  Background:
    Given I am logged in

  Scenario: Refresh with a valid refresh token
    When I send a "POST" request to "/v1/auth/refresh" with body:
      """
      {"refresh_token": "{refresh_token}"}
      """
    Then the response status should be 200
    And the response should have field "access_token"
    And the response field "refresh_token" should not be "{old_refresh_token}"

  Scenario: A used refresh token cannot be used again
    Given I refresh my tokens
    When I send a "POST" request to "/v1/auth/refresh" with body:
      """
      {"refresh_token": "{old_refresh_token}"}
      """
    Then the response status should be 401
    And the error code should be "unauthorized"

  Scenario: Unknown refresh token
    When I send a "POST" request to "/v1/auth/refresh" with body:
      """
      {"refresh_token": "this-token-does-not-exist"}
      """
    Then the response status should be 401
