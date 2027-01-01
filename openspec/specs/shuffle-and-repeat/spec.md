# shuffle-and-repeat Specification

## Purpose

Plays albums, artists or everything in random order, and repeats a track or the queue.

## Requirements

### Requirement: Shuffle
The user SHALL be able to play an album, or everything by an artist, in random order, and to shuffle what remains of the queue. Tracks added by hand SHALL keep their place and order.

#### Scenario: Artist
- **WHEN** the user shuffles an artist with three albums
- **THEN** the tracks of all three play in random order, each once

### Requirement: Shuffle everything
The user SHALL be able to shuffle all music of the libraries shown. It SHALL go on without end, adding tracks before the queue runs out, also after a new start. No track SHALL come twice until all have been played or a new shuffle starts. An album that is in several libraries SHALL count once, and its preferred copy SHALL play. Tracks shorter than a minute SHALL be left out; the user SHALL be able to change that length in the settings, or to turn it off.

#### Scenario: Near the end of the queue
- **WHEN** everything is shuffled and few tracks are left in the queue
- **THEN** more are added that weren't in it yet

#### Scenario: Another album
- **WHEN** the user plays an album while everything is shuffled
- **THEN** the album plays, and nothing is added after it

### Requirement: Repeat
The user SHALL be able to repeat the whole queue or the current track. The choice SHALL be shown while something plays, and SHALL be remembered.

#### Scenario: Next while a track repeats
- **WHEN** a track is repeated and the user presses next
- **THEN** the next track plays
