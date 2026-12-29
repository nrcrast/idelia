# browsing Specification

## Purpose

Lets the user move through artists, albums and tracks, and search all of them.

## Requirements

### Requirement: Browse
The user SHALL be able to go from artists to their albums and from an album to its tracks, and to list albums by name, by year, by most recently added and by most recently changed. It SHALL work the same in every view.

#### Scenario: Album by a mixed artist
- **WHEN** an artist has albums on the server and in a local folder and all libraries are shown
- **THEN** the artist is listed once, with the albums of both

#### Scenario: Large library
- **WHEN** a library has 2,000 albums
- **THEN** the list can be moved through while the rest loads

#### Scenario: Replaced album
- **WHEN** an album's files are replaced with better ones, and the server lists newest albums by the date of their files
- **THEN** the album is among the first when listing by most recently changed

### Requirement: Search
A search SHALL look for artists, albums and tracks in the libraries shown and combine the results. Slow or failing libraries SHALL NOT hold back the results of the others. Case, accents and punctuation SHALL NOT matter, and names that are the same as the search SHALL come first.

#### Scenario: Name with periods
- **WHEN** the user searches for "R.E.M." or "rem"
- **THEN** the artist R.E.M. is the first result

#### Scenario: Results from two libraries
- **WHEN** all libraries are shown and the user searches for a word found in both
- **THEN** the results of both are listed, with their libraries, unless nearly all music is in the same one

### Requirement: Play from a list
Enter SHALL play what is under the cursor: an album from its first track, or a track followed by the rest of its album. Other keys SHALL add it to the end or the start of Up next. If an album arrives late, it SHALL NOT replace music started after it.

#### Scenario: Third track
- **WHEN** the user presses Enter on the third track of an album
- **THEN** it plays, and the fourth follows
