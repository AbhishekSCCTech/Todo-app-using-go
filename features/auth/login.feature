@auth @US-A2 @US-A3
Feature: Login
  As a user
  I want to log in
  So that I get a token for using the todo API

  Background:
    Given I am a registered user

  Scenario: Login with correct credentials
    When I send a "POST" request to "/v1/auth/login" with body:
      """
      {"email": "{email}", "password": "{password}"}
      """
    Then the response status should be 200
    And the response should have field "access_token"
    And the response should have field "refresh_token"
    And the response field "token_type" should be "Bearer"
    And the response field "expires_in" should be "900"

  Scenario: Login with the email in different case
    When I send a "POST" request to "/v1/auth/login" with body:
      """
      {"email": "{EMAIL}", "password": "{password}"}
      """
    Then the response status should be 200

  Scenario: Wrong password and unknown email give the same answer
    When I send a "POST" request to "/v1/auth/login" with body:
      """
      {"email": "{email}", "password": "WrongPass99"}
      """
    Then the response status should be 401
    And the error code should be "unauthorized"
    And the response field "error.message" should be "invalid email or password"
    When I send a "POST" request to "/v1/auth/login" with body:
      """
      {"email": "nobody-{email}", "password": "WrongPass99"}
      """
    Then the response status should be 401
    And the response field "error.message" should be "invalid email or password"

  @US-A3
  Scenario: Too many failed logins are blocked
    Given I fail to log in 5 times
    When I send a "POST" request to "/v1/auth/login" with body:
      """
      {"email": "{email}", "password": "{password}"}
      """
    Then the response status should be 429
    And the error code should be "too_many_requests"

  @US-A3
  Scenario: A successful login resets the failure counter
    Given I fail to log in 4 times
    And I log in successfully
    And I fail to log in 4 times
    When I send a "POST" request to "/v1/auth/login" with body:
      """
      {"email": "{email}", "password": "{password}"}
      """
    Then the response status should be 200
