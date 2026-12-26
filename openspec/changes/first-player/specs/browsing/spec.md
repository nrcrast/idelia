## ADDED Requirements

### Requirement: Browse
The user SHALL be able to go from artists to their albums and from an album to its tracks, and to list albums by name, by year and by most recently added. It SHALL work the same in every view.

#### Scenario: Album by a mixed artist
- **WHEN** an artist has albums on the server and in a local folder and all libraries are shown
- **THEN** the artist is listed once, with the albums of both

#### Scenario: Large library
- **WHEN** a library has 2,000 albums
- **THEN** the list can be moved through while the rest loads

### Requirement: Search
A search SHALL look for artists, albums and tracks in the libraries shown and combine the results. Slow or failing libraries SHALL NOT hold back the results of the others.

#### Scenario: Results from two libraries
- **WHEN** all libraries are shown and the user searches for a word found in both
- **THEN** the results of both are listed, each with its library

### Requirement: Play from a list
Enter SHALL play what is under the cursor: an album from its first track, or a track followed by the rest of its album. Other keys SHALL add it to the end of the queue or play it next.

#### Scenario: Third track
- **WHEN** the user presses Enter on the third track of an album
- **THEN** it plays, and the fourth follows
