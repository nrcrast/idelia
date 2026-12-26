## ADDED Requirements

### Requirement: Queue
One queue SHALL hold tracks from any library, in any order. The user SHALL be able to see it, move and remove tracks, jump to a track and clear it. It SHALL be kept when idelia is closed, and SHALL NOT start playing by itself on the next start.

#### Scenario: Mixed queue
- **WHEN** a local album is queued after a server album
- **THEN** the local one starts when the server one ends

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
A track that can't be played SHALL be skipped with a message naming it. After three in a row, playing SHALL stop.

#### Scenario: Deleted file
- **WHEN** a queued local file no longer exists
- **THEN** a message says so and the next track plays

### Requirement: Report plays
idelia SHALL tell the server which of its tracks is playing, and report it as played once half of it or 4 minutes have been heard. Seeking ahead SHALL NOT count as hearing. A local track SHALL count for the same track of the server's copy, if a server has the album too, and otherwise not be reported.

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
