# US-17 Discoverable API documentation | BR-22
Feature: OpenAPI specification and Swagger UI
  As an API consumer
  I want an interactive OpenAPI/Swagger UI that matches the implementation
  So that I can learn and try every endpoint without reading code

  Background:
    Given the todo service is running at "http://localhost:8082"

  @AC-023 @happy
  Scenario: Swagger UI renders the embedded spec without a token
    When I open GET "/docs" without an Authorization header
    Then the response status is 200
    And the page is Swagger UI configured to load "/docs/openapi.yaml"
    And GET "/docs/openapi.yaml" returns 200 with the content of docs/api/openapi.yaml

  @AC-023 @completeness
  Scenario: The spec documents the whole contract
    When I read docs/api/openapi.yaml
    Then it is a valid OpenAPI 3 document
    And it documents every endpoint listed in docs/architecture/CONTRACTS.md for auth and todo
    And every operation lists its request schema, success schema and status codes
    And every protected operation declares the Bearer (JWT) security scheme
    And every error response uses the Error schema {"error":{"code","message"}} with the codes from CONTRACTS.md

  @AC-023 @conformance
  Scenario: The spec matches the implementation
    Given both services are running
    When every documented operation is called with valid and invalid input
    Then each response status code is one documented for that operation
    And each response body matches the documented schema
