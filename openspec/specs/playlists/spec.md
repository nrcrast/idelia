# playlists Specification

## Purpose

Plays and changes the playlists of the user's music server, without losing any of them.

## Requirements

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

### Requirement: Several at once
The user SHALL be able to mark albums and tracks in any list, and to add everything marked to one playlist or to the queue, in the order it was marked. Marks SHALL stay when another list is shown, until what is marked was added or the user removes them.

#### Scenario: From several albums
- **WHEN** the user marks two tracks of one album and another whole album, and adds them to a playlist
- **THEN** the playlist gets the two tracks and all tracks of the other album

#### Scenario: Failure
- **WHEN** an album's tracks can't be read
- **THEN** nothing is added, and the marks stay

### Requirement: No unwanted repeats
Tracks that a playlist already has SHALL be left out when music is added to it, and the user SHALL be told how many. If it has all of them, nothing SHALL be added unless the user makes the same choice again.

#### Scenario: Album that is partly there
- **WHEN** the user adds an album of which the playlist has two tracks
- **THEN** only the other tracks are added, and idelia says that two were already in it
