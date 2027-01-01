# home Specification

## Purpose

Greets the user with music: where it stopped, what to hear again, and what is new.

## Requirements

### Requirement: Home screen
idelia SHALL start on Home, which SHALL list, for the libraries shown: where the music stopped, albums to rediscover, and albums that were added or changed last. Every album SHALL have a short reason that is a fact. Home SHALL NOT wait more than a few seconds for a silent library.

#### Scenario: Going on
- **WHEN** the user quits in the middle of a track and starts idelia again
- **THEN** Home begins with that track, and Enter goes on at the same place

#### Scenario: Silent server
- **WHEN** the server doesn't answer and a folder is also set up
- **THEN** Home shows the folder's albums after a few seconds

### Requirement: Albums to rediscover
Home SHALL suggest albums that were played well but not in the last 90 days, and albums that have been in the library for a month and were never played. It SHALL name each artist once and choose anew every day. Albums whose plays nobody counts SHALL be left out.

#### Scenario: Same day
- **WHEN** the user comes back to Home on the same day
- **THEN** the same albums are suggested
