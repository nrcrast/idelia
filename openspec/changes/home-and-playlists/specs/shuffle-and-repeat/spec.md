## ADDED Requirements

### Requirement: Shuffle
The user SHALL be able to play an album, or everything by an artist, in random order, and to shuffle what remains of the queue. Tracks added by hand SHALL keep their place and order.

#### Scenario: Artist
- **WHEN** the user shuffles an artist with three albums
- **THEN** the tracks of all three play in random order, each once

### Requirement: Repeat
The user SHALL be able to repeat the whole queue or the current track. The choice SHALL be shown while something plays, and SHALL be remembered.

#### Scenario: Next while a track repeats
- **WHEN** a track is repeated and the user presses next
- **THEN** the next track plays
