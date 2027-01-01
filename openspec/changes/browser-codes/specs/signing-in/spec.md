## Purpose

Lets the user into their idelia server without its command line.

## ADDED Requirements

### Requirement: Signing in with the music server's login
The web player SHALL accept the login of the user whose music the server plays, in place of a code. The server SHALL
have the music server check it, and SHALL give the browser a key as after pairing. It SHALL NOT keep what was sent.

#### Scenario: A new browser
- **WHEN** the user opens the server's page and types their music server's user name and password
- **THEN** idelia starts with their music, and the browser is among the devices

#### Scenario: Another user
- **WHEN** somebody else with an account on the same music server signs in
- **THEN** they are refused, as with a wrong password

#### Scenario: A new server
- **WHEN** the server has no library yet
- **THEN** it says that it needs a code

#### Scenario: Guessing
- **WHEN** ten wrong passwords were tried within ten minutes
- **THEN** the right one isn't accepted either until ten minutes have passed, and codes still work

### Requirement: Codes for programs from a device
A paired device SHALL be able to show a code for a program that fetches music.

#### Scenario: From the menu
- **WHEN** the user chooses "Pair a program"
- **THEN** a code is shown that only pairs such a program
