# US-03 View profile / validate token | BR-06, BR-07, BR-22
Feature: Token-protected identity endpoints
  As a user or client service
  I want to see the identity behind a token, or be told it is invalid
  So that I know who is signed in and invalid tokens are rejected everywhere

  Background:
    Given the auth service is running at "http://localhost:8081"
    And the todo service is running at "http://localhost:8082"
    And a user "alice@example.com" with password "alicepass1" is registered
    And I hold a valid access token for "alice@example.com"

  @AC-005 @happy
  Scenario: View my profile
    When I send GET "/v1/auth/me" with header "Authorization: Bearer {token}"
    Then the response status is 200
    And the response body has "id" equal to Alice's user id and "email" equal to "alice@example.com"
    And "created_at" is an RFC 3339 timestamp

  @AC-005 @happy
  Scenario: Validate a token
    When I send GET "/v1/auth/validate" with header "Authorization: Bearer {token}"
    Then the response status is 200
    And the response body has "user_id" equal to Alice's user id and "email" equal to "alice@example.com"

  @AC-006 @authentication
  Scenario Outline: Reject a bad token on every protected endpoint of both services
    When I send <method> "<url>" with an Authorization header that is <token_case>
    Then the response status is 401
    And the error code is "unauthorized"

    Examples:
      | method | url                                  | token_case                              |
      | GET    | http://localhost:8081/v1/auth/me       | missing                                 |
      | GET    | http://localhost:8081/v1/auth/me       | "Basic dXNlcjpwYXNz" (not Bearer)       |
      | GET    | http://localhost:8081/v1/auth/validate | "Bearer not.a.jwt" (malformed)          |
      | GET    | http://localhost:8081/v1/auth/validate | signed with a different secret          |
      | GET    | http://localhost:8081/v1/auth/me       | expired (exp in the past)               |
      | GET    | http://localhost:8081/v1/auth/me       | signed with alg "none"                  |
      | GET    | http://localhost:8081/v1/auth/me       | valid signature but iss "someone-else"  |
      | POST   | http://localhost:8082/v1/todos         | missing                                 |
      | GET    | http://localhost:8082/v1/todos         | "Bearer not.a.jwt" (malformed)          |
      | GET    | http://localhost:8082/v1/todos/1       | signed with a different secret          |
      | PATCH  | http://localhost:8082/v1/todos/1       | expired (exp in the past)               |
      | DELETE | http://localhost:8082/v1/todos/1       | missing                                 |

  @AC-006 @boundary
  Scenario: A token stops working once it expires
    Given the auth service issues tokens with JWT_TTL "2s"
    And I log in as "alice@example.com"
    When I send GET "/v1/auth/me" with that token immediately
    Then the response status is 200
    When I wait until the token's exp has passed
    And I send GET "/v1/auth/me" with that token
    Then the response status is 401
    And the error code is "unauthorized"
