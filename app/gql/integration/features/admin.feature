Feature: admin access to user listings
  In order to administer the system
  As an admin
  I need to list all users and filter them by role, while non-admins are denied

  Background:
    Given an admin is logged in
    And a member user has registered and logged in

  Scenario: an admin lists all users
    When the admin lists all users
    Then the results include the member user
    And the results include the admin

  Scenario: an admin lists users with the USER role
    When the admin lists users with role "USER"
    Then the results include the member user
    And the results do not include the admin

  Scenario: an admin lists users with the ADMIN role
    When the admin lists users with role "ADMIN"
    Then the results include the admin
    And the results do not include the member user

  Scenario: a non-admin cannot list users
    When the member user tries to list all users
    Then the request is forbidden
