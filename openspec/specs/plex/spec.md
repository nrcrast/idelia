# plex Specification

## Purpose

Plays the music of a Plex server like that of any other music server.

## Requirements

### Requirement: Signing in to Plex
The user SHALL sign in on Plex's own page with a code that idelia shows. idelia SHALL NOT ask for the Plex password.
It SHALL send the access only to plex.tv and to the chosen server, and SHALL NOT show it.

#### Scenario: With a code
- **WHEN** the user enters the code at plex.tv/link
- **THEN** idelia goes on by itself and offers the user's own servers, or uses the only one

#### Scenario: The code runs out
- **WHEN** nobody enters the code in time
- **THEN** idelia says so and offers a new one

#### Scenario: plex.tv can't be reached for a while
- **WHEN** there is no internet connection, and the server still accepts the access that idelia has
- **THEN** the music at home still plays

#### Scenario: After a long break
- **WHEN** the user starts idelia after a month, with an internet connection
- **THEN** it plays from Plex without signing in again

#### Scenario: A long break without internet
- **WHEN** the server refuses the access and plex.tv can't be reached
- **THEN** idelia says that it needs plex.tv once, and not that the login is wrong

#### Scenario: Access was taken back
- **WHEN** the user removes idelia from their Plex account
- **THEN** idelia says that they have to sign in again, and other libraries still work

### Requirement: Music from Plex
Browsing, search, playing, covers, play counts, playlists, radio and lyrics SHALL work with Plex as with other music
servers. idelia SHALL play the original files.

#### Scenario: On Plex and elsewhere
- **WHEN** an album is on Plex and in another library
- **THEN** the mixed view lists it once, with both names

#### Scenario: A file is gone
- **WHEN** Plex lists a track whose file is gone
- **THEN** idelia skips it and says that a scan in Plex helps

#### Scenario: A smart playlist
- **WHEN** the user opens a smart playlist
- **THEN** it can be played, and no changes are offered

### Requirement: Loudness from Plex
Equal loudness SHALL work with the values that Plex has measured, by track and by album.

#### Scenario: Shuffled tracks
- **WHEN** loudness is evened out by track and two tracks of one album differ in loudness
- **THEN** both play equally loud

### Requirement: Plex in the web player
An idelia server SHALL play from Plex for the web player. The browser SHALL NOT get the Plex access.

#### Scenario: A new browser
- **WHEN** the user opens the page of an idelia server that plays from Plex
- **THEN** it asks for a code, and then plays that music
