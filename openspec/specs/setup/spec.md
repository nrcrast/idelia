# setup Specification

## Purpose

Leads the user through the first start, and keeps the settings and the password.

## Requirements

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

### Requirement: mpv missing
If mpv is missing or too old, idelia SHALL say so and how to install it, and browsing SHALL still work.

#### Scenario: Not installed
- **WHEN** the user presses Enter on an album and mpv isn't installed
- **THEN** a message says that idelia needs mpv

### Requirement: The password stays private
The password itself SHALL NOT be stored. The config file SHALL be readable by its owner only. Credentials SHALL NOT appear in process arguments, on screen, in messages or in the files idelia keeps, other than the config. An address without HTTPS SHALL be accepted with a warning, except on a private network.

#### Scenario: Look at the processes
- **WHEN** a server track plays and another user lists the running processes
- **THEN** no address with credentials is among them

#### Scenario: Error from the server
- **WHEN** a stream fails
- **THEN** the message names the track and the reason, and has no credentials in it
