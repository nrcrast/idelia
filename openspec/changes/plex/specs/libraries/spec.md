## MODIFIED Requirements

### Requirement: Libraries
idelia SHALL support any number of libraries, each with a name, and each a Subsonic server such as Navidrome, a Plex server or a folder of music files on this machine. A library that can't be reached SHALL be marked with the reason, and the others SHALL keep working.

#### Scenario: Server down
- **WHEN** the server can't be reached and a local folder is also set up
- **THEN** the server is marked as unreachable, and local albums can be browsed and played
