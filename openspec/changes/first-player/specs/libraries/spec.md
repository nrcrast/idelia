## ADDED Requirements

### Requirement: Libraries
idelia SHALL support any number of libraries, each with a name, and each either a Subsonic server such as Navidrome or a folder of music files on this machine. A library that can't be reached SHALL be marked with the reason, and the others SHALL keep working.

#### Scenario: Server down
- **WHEN** the server can't be reached and a local folder is also set up
- **THEN** the server is marked as unreachable, and local albums can be browsed and played

### Requirement: Separate and mixed views
The user SHALL be able to show all libraries together or any one of them, and switch at any time with a key. The choice SHALL apply to browsing and search, SHALL always be visible, and SHALL be remembered. Switching SHALL NOT affect the queue or what is playing.

#### Scenario: Mixed
- **WHEN** all libraries are shown
- **THEN** their artists and albums are in one sorted list, and each album shows which library it is in

#### Scenario: One library
- **WHEN** the user switches to a local folder while a server album plays
- **THEN** only that folder's music is listed, and the album plays on

### Requirement: The same album in several libraries
In the mixed view, albums with the same artist, title and number of tracks SHALL be shown once, naming every library that has them. Upper and lower case, accents and punctuation SHALL NOT matter. Playing one SHALL use the local files, unless the user picks another library's copy.

#### Scenario: Local and on the server
- **WHEN** an album is in a local folder and on the server
- **THEN** it is listed once with both names, and Enter plays the local files

#### Scenario: Different editions
- **WHEN** the server has a 12-track edition and the folder a 23-track one
- **THEN** both are listed

### Requirement: Local folders
idelia SHALL find FLAC, MP3, M4A, Ogg, Opus and WAV files in a folder and those below it, and group them into albums by their tags. It SHALL remember what it read, and on later starts read only new and changed files. It SHALL NOT change any music file. Scanning SHALL NOT hold up the rest of the app.

#### Scenario: Files without tags
- **WHEN** a file has no tags
- **THEN** it is listed under the names of its folder and file

#### Scenario: Compilation
- **WHEN** an album's tracks have different artists and the same album artist
- **THEN** it is one album, by the album artist

#### Scenario: Second start
- **WHEN** idelia starts again and one file was added
- **THEN** the library appears at once, and only the added file is read
