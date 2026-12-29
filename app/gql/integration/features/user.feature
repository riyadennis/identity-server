Feature: user registration and authentication
  In order to use the identity server
  As a new user
  I need to be able to register, log in, and read my own profile

  Scenario: a user registers, logs in, and reads their profile
    When I register with email "jane@doe.com"
    And I log in with that email
    Then I can read my profile and the email is "jane@doe.com"
