## ADDED Requirements

### Requirement: Playlists of the server
The user SHALL be able to see, play and shuffle the server's playlists, and to create, rename, reorder and delete them and add tracks. Deleting SHALL ask first. Playlists that the server doesn't allow to be changed SHALL be marked, and SHALL only be played.

#### Scenario: Read-only playlist
- **WHEN** the user opens a playlist that can't be changed
- **THEN** it can be played, and no changes are offered
