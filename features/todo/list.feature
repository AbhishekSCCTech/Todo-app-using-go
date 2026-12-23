@todo @US-T6 @US-T7 @US-T8 @US-T11
Feature: List, filter, search and sort todos
  As a user
  I want to list my todos with filters, sorting and pages
  So that I can find what matters now

  Background:
    Given I am logged in
    And I have the following todos:
      | title          | priority | status    | due_date             | tags          |
      | Buy milk       | high     | pending   | 2027-01-10T10:00:00Z | home,shopping |
      | Write report   | medium   | completed | 2027-01-05T10:00:00Z | work          |
      | Book dentist   | low      | pending   |                      | health        |
      | Fix bike       | high     | completed | 2027-01-20T10:00:00Z | home          |
      | Prepare slides | medium   | pending   | 2027-01-15T10:00:00Z | work          |

  @US-T6
  Scenario: Default list is newest first with page info
    When I send a "GET" request to "/v1/todos"
    Then the response status should be 200
    And the response field "page" should be "1"
    And the response field "page_size" should be "20"
    And the response field "total" should be "5"
    And the todo titles should be "Prepare slides, Fix bike, Book dentist, Write report, Buy milk"

  @US-T6
  Scenario: Pagination
    When I send a "GET" request to "/v1/todos?page=2&page_size=2"
    Then the response status should be 200
    And the response field "total" should be "5"
    And the todo titles should be "Book dentist, Write report"

  @US-T6
  Scenario: Page past the end
    When I send a "GET" request to "/v1/todos?page=10&page_size=2"
    Then the response status should be 200
    And the response field "items" should have 0 items
    And the response field "total" should be "5"

  @US-T6
  Scenario Outline: Invalid paging
    When I send a "GET" request to "/v1/todos?<query>"
    Then the response status should be 400
    And the error code should be "bad_request"

    Examples:
      | query         |
      | page=0        |
      | page_size=0   |
      | page_size=101 |
      | page=abc      |

  @US-T7
  Scenario Outline: Filter
    When I send a "GET" request to "/v1/todos?<query>"
    Then the response status should be 200
    And the todo titles should be "<titles>"

    Examples:
      | query                                         | titles                             |
      | status=pending                                | Prepare slides, Book dentist, Buy milk |
      | status=completed                              | Fix bike, Write report             |
      | priority=high                                 | Fix bike, Buy milk                 |
      | tag=home                                      | Fix bike, Buy milk                 |
      | tag=work&status=pending                       | Prepare slides                     |
      | due_before=2027-01-12T00:00:00Z               | Write report, Buy milk             |
      | due_after=2027-01-12T00:00:00Z                | Prepare slides, Fix bike           |
      | q=MILK                                        | Buy milk                           |

  @US-T7
  Scenario Outline: Invalid filter values
    When I send a "GET" request to "/v1/todos?<query>"
    Then the response status should be 400

    Examples:
      | query                 |
      | status=done           |
      | priority=urgent       |
      | due_before=yesterday  |

  @US-T8
  Scenario Outline: Sort
    When I send a "GET" request to "/v1/todos?<query>"
    Then the response status should be 200
    And the todo titles should be "<titles>"

    Examples:
      | query                          | titles                                                         |
      | sort=created_at&order=asc      | Buy milk, Write report, Book dentist, Fix bike, Prepare slides |
      | sort=due_date&order=asc        | Write report, Buy milk, Prepare slides, Fix bike, Book dentist |
      | sort=due_date&order=desc       | Fix bike, Prepare slides, Buy milk, Write report, Book dentist |
      | sort=priority&order=desc       | Fix bike, Buy milk, Prepare slides, Write report, Book dentist |

  @US-T8
  Scenario: Unknown sort field
    When I send a "GET" request to "/v1/todos?sort=colour"
    Then the response status should be 400

  @US-T11
  Scenario: List reflects changes immediately (no stale cache)
    Given I send a "GET" request to "/v1/todos?status=pending"
    And the response field "total" should be "3"
    When I have a todo "New urgent thing"
    And I send a "GET" request to "/v1/todos?status=pending"
    Then the response field "total" should be "4"
    When I send a "POST" request to "/v1/todos/{todo_id}/complete"
    And I send a "GET" request to "/v1/todos?status=pending"
    Then the response field "total" should be "3"
