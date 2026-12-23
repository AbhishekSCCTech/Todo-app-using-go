@auth @US-A1
Feature: Register
  As a user
  I want to create an account with my email and password
  So that I can keep my own todos

  Scenario: Register with valid details
    Given I am a new user
    When I send a "POST" request to "/v1/auth/register" with body:
      """
      {"email": "{email}", "password": "{password}"}
      """
    Then the response status should be 201
    And the response should have field "id"
    And the response field "email" should be "{email}"
    And the response should have field "created_at"
    And the response should not have field "password"
    And the response should not have field "password_hash"

  Scenario: Email is case-insensitive
    Given I am a registered user
    When I send a "POST" request to "/v1/auth/register" with body:
      """
      {"email": "{EMAIL}", "password": "{password}"}
      """
    Then the response status should be 409
    And the error code should be "conflict"

  Scenario: Email already registered
    Given I am a registered user
    When I send a "POST" request to "/v1/auth/register" with body:
      """
      {"email": "{email}", "password": "AnotherPass1"}
      """
    Then the response status should be 409
    And the error code should be "conflict"

  Scenario Outline: Invalid registration input
    Given I am a new user
    When I send a "POST" request to "/v1/auth/register" with body:
      """
      {"email": "<email>", "password": "<password>"}
      """
    Then the response status should be 422
    And the error code should be "validation_failed"

    Examples:
      | email           | password                                                                  |
      | not-an-email    | Secret123                                                                 |
      |                 | Secret123                                                                 |
      | {email}         | short                                                                     |
      | {email}         | aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa |

  Scenario: Malformed JSON
    When I send a "POST" request to "/v1/auth/register" with body:
      """
      {"email":
      """
    Then the response status should be 400
    And the error code should be "bad_request"
