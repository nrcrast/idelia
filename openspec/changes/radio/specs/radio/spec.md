## ADDED Requirements

### Requirement: Radio like an artist
The user SHALL be able to start a radio from an artist, an album or a track. It SHALL play music by that artist and by similar ones, only from the user's libraries, without an end and also after a new start. An artist SHALL NOT return within 5 tracks and a track not within 200, unless there is too little music.

#### Scenario: From an artist
- **WHEN** the user starts a radio from an artist
- **THEN** a track by that artist plays, followed by tracks of similar artists

#### Scenario: From what plays
- **WHEN** the user starts a radio from the track that plays
- **THEN** it plays on without interruption, what was added by hand comes next, and the radio follows

### Requirement: Services
ListenBrainz SHALL only get the MusicBrainz ID of the artist, when a radio starts or goes on after a new start. Without an answer, the radio SHALL use the server's list alone and say so.

#### Scenario: Unknown artist
- **WHEN** no server knows the artist
- **THEN** idelia says so, and the track that was chosen plays
