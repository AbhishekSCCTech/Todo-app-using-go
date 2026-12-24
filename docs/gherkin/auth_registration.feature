# US-01 Register | BR-01, BR-02, BR-03, BR-04, BR-22
Feature: User registration
  As a visitor
  I want to register with my email and a password
  So that I get a personal account for my todos

  Background:
    Given the auth service is running at "http://localhost:8081"

  @AC-001 @happy
  Scenario: Register a new account
    Given no user with email "new@example.com" exists
    When I send POST "/v1/auth/register" with body:
      """json
      {"email":"new@example.com","password":"s3cretpass"}
      """
    Then the response status is 201
    And the response body has an integer "id", "email" equal to "new@example.com" and an RFC 3339 "created_at"
    And the response body has no "password" or "password_hash" field
    And the stored password for "new@example.com" is a bcrypt hash, not "s3cretpass"

  @AC-001 @AC-003 @boundary
  Scenario Outline: Password length boundaries
    # The limit counts bytes (bcrypt), not characters (D-017).
    When I send POST "/v1/auth/register" with email "<email>" and an ASCII password of <length> characters
    Then the response status is <status>

    Examples:
      | email               | length | status |
      | len7@example.com    | 7      | 400    |
      | len8@example.com    | 8      | 201    |
      | len72@example.com   | 72     | 201    |
      | len73@example.com   | 73     | 400    |

  @AC-003 @boundary
  Scenario: A multi-byte password over 72 bytes is rejected
    When I send POST "/v1/auth/register" with email "utf8@example.com" and a password of 37 "é" characters (74 bytes)
    Then the response status is 400
    And the error code is "validation_failed"

  @AC-003 @validation
  Scenario Outline: Reject invalid registration input
    When I send POST "/v1/auth/register" with body:
      """json
      <body>
      """
    Then the response status is 400
    And the error code is "validation_failed"
    And no user is created

    Examples:
      | case               | body                                              |
      | empty email        | {"email":"","password":"s3cretpass"}              |
      | missing email      | {"password":"s3cretpass"}                         |
      | no at sign         | {"email":"not-an-email","password":"s3cretpass"}  |
      | no domain          | {"email":"a@","password":"s3cretpass"}            |
      | no local part      | {"email":"@b.com","password":"s3cretpass"}        |
      | missing password   | {"email":"x1@example.com"}                        |
      | short password     | {"email":"x2@example.com","password":"short"}     |
      | malformed JSON     | {"email":"x3@example.com","password":             |

  @AC-002 @conflict
  Scenario Outline: Reject a duplicate email regardless of case
    Given a user "alice@example.com" with password "alicepass1" is registered
    When I send POST "/v1/auth/register" with body:
      """json
      {"email":"<email>","password":"otherpass1"}
      """
    Then the response status is 409
    And the error code is "email_taken"
    And "alice@example.com" can still log in with password "alicepass1"

    Examples:
      | email             |
      | alice@example.com |
      | ALICE@Example.COM |
