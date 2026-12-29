# libraries Specification

## Purpose

Where the music comes from: servers and folders, shown separately or mixed, with albums that are in several of them, and the scanning of local folders.

## Requirements

### Requirement: Libraries
idelia SHALL support any number of libraries, each with a name, and each either a Subsonic server such as Navidrome or a folder of music files on this machine. A library that can't be reached SHALL be marked with the reason, and the others SHALL keep working.

#### Scenario: Server down
- **WHEN** the server can't be reached and a local folder is also set up
- **THEN** the server is marked as unreachable, and local albums can be browsed and played

### Requirement: Separate and mixed views
The user SHALL be able to show all libraries together or any one of them, and switch at any time with a key. The choice SHALL apply to browsing and search, SHALL always be visible, and SHALL be remembered. Switching SHALL NOT affect the queue or what is playing.

#### Scenario: Mixed
- **WHEN** all libraries are shown
- **THEN** their artists and albums are in one sorted list, and albums show which library they are in, unless nearly all are in the same one

#### Scenario: One library
- **WHEN** the user switches to a local folder while a server album plays
- **THEN** only that folder's music is listed, and the album plays on

### Requirement: The same album in several libraries
In the mixed view, albums with the same artist, title and number of tracks SHALL be shown once, naming every library that has them. Upper and lower case, accents and punctuation SHALL NOT matter.

#### Scenario: In both
- **WHEN** an album is in a local folder and on the server
- **THEN** it is listed once, with both names

#### Scenario: Different editions
- **WHEN** the server has a 12-track edition and the folder a 23-track one
- **THEN** both are listed

### Requirement: Which copy plays
A copy without tracks, or in a library that can't be reached, SHALL be passed over. The tracks SHALL show which library and format they come from, and the user SHALL be able to change to another copy of the album shown.

Which copy is used SHALL be a setting with these choices, changed in the app and remembered:

- **Lossless first** (the default): a lossless copy before a lossy one; between equals, the local files
- **This computer first**: the local files
- **Server first**: the server's copy

#### Scenario: Equal quality
- **WHEN** an album is in a local folder and on the server, both lossless or both lossy, and the setting is "lossless first"
- **THEN** Enter plays the local files

#### Scenario: Better on the server
- **WHEN** the local copy is MP3, the server's is FLAC, and the setting is "lossless first"
- **THEN** Enter plays the server's copy

#### Scenario: Better on the server, local preferred
- **WHEN** the same album is played with the setting "this computer first"
- **THEN** the local files play

#### Scenario: Server gone
- **WHEN** the server's copy would be used and the server doesn't answer
- **THEN** the local files play within a few seconds

#### Scenario: Leftover on the server
- **WHEN** the server lists an album twice and one of them has no tracks
- **THEN** the mixed view lists the album once and plays a copy that has tracks

### Requirement: Local folders
idelia SHALL find FLAC, MP3, M4A, Ogg, Opus and WAV files in a folder and those below it, and group them into albums by their tags. It SHALL remember what it read, and on later starts read only new and changed files. It SHALL NOT change any music file. Scanning SHALL NOT hold up the rest of the app. A folder that is empty or can't be read SHALL NOT make it forget what it read.

#### Scenario: Files without tags
- **WHEN** a file has no tags
- **THEN** it is listed under the names of its folder and file

#### Scenario: Compilation
- **WHEN** an album's tracks have different artists and the same album artist
- **THEN** it is one album, by the album artist

#### Scenario: Second start
- **WHEN** idelia starts again and one file was added
- **THEN** the library appears at once, and only the added file is read
