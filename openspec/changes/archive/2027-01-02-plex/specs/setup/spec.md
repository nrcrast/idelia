## MODIFIED Requirements

### Requirement: First start
Without a config, idelia SHALL ask for a first library: a server's address, user name and password, a Plex server, or a folder. It SHALL check that it works before saving. More libraries SHALL be added in the app the same way.

#### Scenario: Wrong password
- **WHEN** the server refuses the password
- **THEN** the message says so and what was typed stays, except the password

#### Scenario: Only local files
- **WHEN** the user gives a folder and no server
- **THEN** idelia works without any network connection

#### Scenario: Only Plex
- **WHEN** the user chooses Plex and signs in there
- **THEN** idelia starts with that music, without asking for an address or a password
