# loudness Specification

## Purpose

Evens out how loud tracks are, if the user wants that.

## Requirements

### Requirement: Equal loudness
The user SHALL be able to have loudness evened out by the ReplayGain values in the files: by track, by album, or automatically by album when tracks of an album follow each other and by track otherwise. It SHALL be off by default, and the sound SHALL then not be changed. The user SHALL be able to make everything louder or quieter with it. Changes SHALL apply at once.

#### Scenario: Album and shuffle
- **WHEN** the automatic setting is on
- **THEN** the tracks of an album keep their differences, and shuffled tracks are equally loud

#### Scenario: No values
- **WHEN** a track has no values
- **THEN** it is turned down about as much as most others are
