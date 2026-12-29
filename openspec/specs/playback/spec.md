# playback Specification

## Purpose

Plays music: the queue, the controls, playing without gaps, and reporting plays to the servers.

## Requirements

### Requirement: Queue
One queue SHALL hold tracks from any library, in any order. The user SHALL be able to see it, move and remove tracks, jump to a track and clear it. Tracks added by hand SHALL be a part of their own, "Up next", which plays before the rest and which starting another album SHALL NOT remove. The queue SHALL be kept when idelia is closed, and SHALL NOT start playing by itself on the next start.

#### Scenario: Mixed queue
- **WHEN** a local album is queued after a server album
- **THEN** the local one starts when the server one ends

#### Scenario: Another album
- **WHEN** the user added two tracks and then starts another album
- **THEN** the album plays at once, the two tracks follow its first track, and then the rest of the album

### Requirement: Controls
Pause, next, previous, seeking and volume SHALL work from every screen while no text field has focus. The track, artist, position, length and library SHALL always be visible while something plays.

#### Scenario: Pause while browsing
- **WHEN** the user pauses while looking through albums
- **THEN** the music stops, and the list stays where it was

### Requirement: Gapless
Tracks that follow each other SHALL play without a gap when their files have none, also between libraries.

#### Scenario: Live album
- **WHEN** one track of a live album ends and the next begins
- **THEN** there is no silence between them

### Requirement: Tracks that can't be played
A track that can't be played SHALL be skipped with a message naming it. After three in a row, playing SHALL stop. If the track's library can't be reached or refuses the login, or the sound output fails, playing SHALL stop at that track instead, and SHALL go on from the same place when the user plays again. A slow or silent library SHALL NOT hold up the screen.

#### Scenario: Deleted file
- **WHEN** a queued local file no longer exists
- **THEN** a message says so and the next track plays

#### Scenario: Server gone in the middle
- **WHEN** the server goes away while one of its tracks plays
- **THEN** the music stops at that track with a message, and Space goes on from there once the server is back

### Requirement: Report plays
idelia SHALL tell the server which of its tracks is playing, and report it as played once half of it or 4 minutes have been heard. Seeking ahead SHALL NOT count as hearing. A local track SHALL count for the same track of the server's copy, if a server has the album too, and otherwise not be reported. A play that can't be reported SHALL be kept, also after idelia ends, and reported later with its time, once.

#### Scenario: Local copy of an album on the server
- **WHEN** the local files of an album play that the server has too
- **THEN** the server counts the plays

#### Scenario: Skipped early
- **WHEN** the user skips a server track after 10 seconds
- **THEN** its play count stays the same

### Requirement: Nothing left running
When idelia ends, however it ends, the music SHALL stop.

#### Scenario: Killed
- **WHEN** the idelia process is killed
- **THEN** no player is left running
