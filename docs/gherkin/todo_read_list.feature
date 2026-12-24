# US-05 List, US-06 Filter/search, US-07 Sort, US-08 View one | BR-14, BR-15, BR-16, BR-17, BR-22
Feature: Read and list todos
  As a user
  I want to view a todo and list my todos with pagination, filters and sorting
  So that I find what I need quickly

  Background:
    Given the todo service is running at "http://localhost:8082"
    And I am logged in as "alice@example.com" and send my token as "Authorization: Bearer {token}"

  # ---------- Get one (AC-010) ----------

  @AC-010 @happy
  Scenario: Get one of my todos
    Given I have created a todo "Buy milk"
    When I send GET "/v1/todos/{id}" with its id
    Then the response status is 200
    And the response body is that Todo, with title "Buy milk" and my user_id

  @AC-010 @not-found
  Scenario: Get a todo that does not exist
    When I send GET "/v1/todos/999999"
    Then the response status is 404
    And the error code is "not_found"

  # ---------- Pagination (AC-013) ----------

  @AC-013 @happy
  Scenario: List with default pagination
    Given I have 25 todos
    When I send GET "/v1/todos"
    Then the response status is 200
    And "page" is 1, "page_size" is 20 and "total" is 25
    And "items" contains 20 todos, all with my user_id

  @AC-013 @boundary
  Scenario Outline: Page through my todos
    Given I have 25 todos
    When I send GET "/v1/todos?page=<page>&page_size=<page_size>"
    Then the response status is 200
    And "items" contains <count> todos and "total" is 25

    Examples:
      | page | page_size | count |
      | 1    | 20        | 20    |
      | 2    | 20        | 5     |
      | 3    | 20        | 0     |
      | 1    | 1         | 1     |
      | 1    | 100       | 25    |

  @AC-013 @validation
  Scenario Outline: Reject out-of-range pagination
    When I send GET "/v1/todos?<query>"
    Then the response status is 400
    And the error code is "validation_failed"

    Examples:
      | query         |
      | page=0        |
      | page=-1       |
      | page_size=0   |
      | page_size=101 |

  # ---------- Filter and search (AC-014) ----------

  @AC-014 @happy
  Scenario Outline: Filter by completion state
    Given I have 3 open todos and 2 completed todos
    When I send GET "/v1/todos?completed=<completed>"
    Then the response status is 200
    And every item has "completed" equal to <completed>
    And "total" is <total>

    Examples:
      | completed | total |
      | true      | 2     |
      | false     | 3     |

  @AC-014 @happy
  Scenario: Search title and description case-insensitively
    Given I have these todos:
      | title       | description       |
      | Buy milk    |                   |
      | Shopping    | eggs and MILK     |
      | Walk dog    | park              |
    When I send GET "/v1/todos?q=Milk"
    Then the response status is 200
    And the item titles are exactly "Buy milk" and "Shopping"
    And "total" is 2

  @AC-014 @boundary
  Scenario: Combine the completion filter and search
    Given I have an open todo "Buy milk" and a completed todo "Milk the cow"
    When I send GET "/v1/todos?completed=true&q=milk"
    Then the item titles are exactly "Milk the cow"

  @AC-014 @boundary
  Scenario: Search with no matches
    When I send GET "/v1/todos?q=zzz-no-match"
    Then the response status is 200
    And "items" is empty and "total" is 0

  # ---------- Sort (AC-015) ----------

  @AC-015 @happy
  Scenario Outline: Sort my todos
    Given I created todos "banana", "apple", "cherry" in that order
    And I then updated "banana"
    When I send GET "/v1/todos?sort=<sort>"
    Then the response status is 200
    And the item titles are in the order <order>

    Examples:
      | sort        | order                       |
      | created_at  | banana, apple, cherry       |
      | -created_at | cherry, apple, banana       |
      | title       | apple, banana, cherry       |
      | -title      | cherry, banana, apple       |
      | updated_at  | apple, cherry, banana       |
      | -updated_at | banana, cherry, apple       |

  @AC-015
  Scenario: Default sort is newest first
    Given I created todos "first", "second", "third" in that order
    When I send GET "/v1/todos"
    Then the item titles are in the order third, second, first

  @AC-015 @validation
  Scenario Outline: Reject an unsupported sort value
    When I send GET "/v1/todos?sort=<sort>"
    Then the response status is 400
    And the error code is "validation_failed"

    Examples:
      | sort     |
      | priority |
      | id       |
      | +title   |
      | TITLE    |

  @AC-015 @boundary
  Scenario: Equal sort keys are ordered by id
    Given I have 4 todos with the same title "same"
    When I send GET "/v1/todos?sort=title&page_size=2&page=1" and then with "page=2"
    Then the two pages together contain each of the 4 todos exactly once
    And within equal titles the items are in ascending id order
    And with "sort=-title" they are in descending id order

  @AC-013 @AC-014 @AC-015 @validation
  Scenario Outline: Reject non-numeric or unknown query values
    When I send GET "/v1/todos?<query>"
    Then the response status is 400
    And the error code is "validation_failed"

    Examples:
      | query            |
      | page=abc         |
      | page_size=x      |
      | completed=maybe  |
      | completed=1      |

  @AC-015 @validation
  Scenario Outline: Reject a non-numeric todo id
    When I send <method> "/v1/todos/abc"
    Then the response status is 400
    And the error code is "validation_failed"

    Examples:
      | method |
      | GET    |
      | DELETE |
