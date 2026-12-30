# Spec Delta

## Purpose

Lets people use idelia with their own Subsonic server in a desktop browser, without installing anything.

## ADDED Requirements

### Requirement: The same screens in a page
idelia SHALL run in a page in current desktop versions of Chrome, Edge, Firefox and Safari, with the screens, keys and mouse of the terminal version. What a browser can't do SHALL NOT be offered.

#### Scenario: From sign-in to an album
- **WHEN** the user opens the page, signs in to a Navidrome server, picks an album and presses Enter
- **THEN** the album plays

#### Scenario: Another size
- **WHEN** the user makes the window larger or smaller
- **THEN** the screens fit the new size

#### Scenario: A folder
- **WHEN** the user adds a library in the page
- **THEN** only a server can be chosen, not a folder

### Requirement: Only the user's server gets the login and the music
The browser SHALL talk to the user's server directly. The login and the music SHALL NOT be sent to whoever hosts the page or to anyone else, and the page SHALL NOT load anything from other sites.

#### Scenario: What is sent
- **WHEN** the user signs in and plays an album
- **THEN** the browser's list of requests has only the page's own files and the user's server

### Requirement: The login is forgotten
In the trial, the login SHALL be kept for the tab only.

#### Scenario: The tab is closed
- **WHEN** the user closes the tab and opens the page again
- **THEN** idelia asks for the server again

### Requirement: Servers with plain HTTP
For an address without HTTPS, idelia SHALL say before connecting what will happen in this browser: that it will ask for permission, or that it blocks the connection and what the user can do instead.

#### Scenario: Chrome
- **WHEN** the page is open over HTTPS in Chrome and the user enters the address of a server at home that has only HTTP
- **THEN** idelia says that Chrome will ask for permission, and connects once the user has given it

#### Scenario: Firefox
- **WHEN** the user does the same in Firefox
- **THEN** idelia says that the browser blocks this, and that HTTPS on the server helps

#### Scenario: Permission denied
- **WHEN** the user refuses the permission
- **THEN** idelia says so, and not that the server is off

### Requirement: Playing
Pausing, seeking, volume, the queue and repeat SHALL work as in the terminal version, and plays SHALL count on the server.

#### Scenario: A play counts
- **WHEN** a track was heard for half of its length
- **THEN** the server counts it once

#### Scenario: A track that the browser can't play
- **WHEN** the queue comes to a track in a format that the browser doesn't know
- **THEN** idelia says so and plays the next one

### Requirement: Without a gap
When tracks of up to 10 minutes play in order and the next one was loaded in time, the change SHALL have no gap and no overlap. The change from the first track after a start or a jump MAY be less exact.

#### Scenario: An album that runs together
- **WHEN** an album in FLAC whose tracks run into each other plays from its first track
- **THEN** from the second change on, no change can be heard

#### Scenario: A long track
- **WHEN** a track is longer than 10 minutes
- **THEN** it plays, and the change to or from it may be heard

### Requirement: ReplayGain
The settings for ReplayGain SHALL do the same as in the terminal version: off, automatic, by track and by album, and louder or quieter by some decibels. A track SHALL be turned down further if it would clip. One without values SHALL be played 6 decibels quieter before the user's own change.

#### Scenario: Automatic
- **WHEN** ReplayGain is automatic and an album plays, then a shuffle
- **THEN** the album uses the album's value, and each track of the shuffle its own

#### Scenario: No values
- **WHEN** the server gives no values for a track, or 0 dB with a peak of 1, as Navidrome seems to do without tags
- **THEN** the track plays 6 decibels quieter
