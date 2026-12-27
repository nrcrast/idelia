## ADDED Requirements

### Requirement: Playlists of the server
The user SHALL be able to see, play and shuffle the server's playlists, and to create, rename, reorder and delete them and add tracks. Deleting SHALL ask first. Playlists that the server doesn't allow to be changed SHALL be marked, and SHALL only be played.

#### Scenario: Read-only playlist
- **WHEN** the user opens a playlist that can't be changed
- **THEN** it can be played, and no changes are offered

### Requirement: Nothing is lost unnoticed
Before a change that drops tracks whose files are gone, the user SHALL be asked. A change SHALL NOT overwrite one that was made somewhere else meanwhile. A change SHALL be saved before idelia quits.

#### Scenario: Tracks without a file
- **WHEN** the user moves a track in a playlist that has tracks without a file
- **THEN** nothing changes until the user agrees to lose them

#### Scenario: Changed elsewhere
- **WHEN** the user removes a track, and another app has changed the playlist since it was read
- **THEN** the playlist on the server stays as the other app left it, and idelia says so

### Requirement: Adding music
The user SHALL be able to add an album or a track to a playlist from any screen. If it is in a folder and on the server, the server's copy SHALL be added. Music that is only in a folder SHALL be refused with the reason.

#### Scenario: Copy in a folder
- **WHEN** the user adds a folder's track whose album is also on the server
- **THEN** the server's track is added
