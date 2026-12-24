# US-02 Log in | BR-02, BR-05, BR-06, BR-23
Feature: User login
  As a registered user
  I want to log in with my email and password and receive an access token
  So that I can call the todo API

  Background:
    Given the auth service is running at "http://localhost:8081"
    And a user "alice@example.com" with password "alicepass1" is registered

  @AC-004 @happy
  Scenario: Log in with correct credentials
    When I send POST "/v1/auth/login" with body:
      """json
      {"email":"alice@example.com","password":"alicepass1"}
      """
    Then the response status is 200
    And the response body has a non-empty string "access_token"
    And "token_type" is "Bearer"
    And "expires_in" equals JWT_TTL in seconds (3600 by default)
    And GET "/v1/auth/me" with that token returns 200

  @AC-004 @boundary
  Scenario: Email is matched case-insensitively at login
    When I send POST "/v1/auth/login" with body:
      """json
      {"email":"ALICE@example.com","password":"alicepass1"}
      """
    Then the response status is 200

  @AC-004 @authentication
  Scenario Outline: Reject bad credentials without revealing which part is wrong
    When I send POST "/v1/auth/login" with body:
      """json
      {"email":"<email>","password":"<password>"}
      """
    Then the response status is 401
    And the error code is "invalid_credentials"
    And the error message equals the message returned for the other case in this table

    Examples:
      | case           | email               | password    |
      | wrong password | alice@example.com   | wrongpass1  |
      | unknown email  | nobody@example.com  | alicepass1  |

  @AC-007 @persistence
  Scenario: The account survives an auth service restart
    Given the auth service is restarted with the same AUTH_DB_PATH
    When I send POST "/v1/auth/login" with body:
      """json
      {"email":"alice@example.com","password":"alicepass1"}
      """
    Then the response status is 200
    And the response body has a non-empty string "access_token"
