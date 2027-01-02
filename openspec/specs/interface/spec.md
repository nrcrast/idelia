# interface Specification

## Purpose

How idelia looks and is used: lists, menus, the Playing screen, covers, lyrics, themes, mouse and window sizes.

## Requirements

### Requirement: Home in parts
Home SHALL show each part under a heading of its own at every width from 60 columns. A part with more rows than shown SHALL say how many more there are, and the user SHALL be able to see all of them.

#### Scenario: Narrow window
- **WHEN** Home is shown at 60 columns
- **THEN** the user can tell for each row which part it belongs to

### Requirement: Playing
One screen SHALL show the current track with its artist, album, year, format, cover and position, together with the queue. All actions of the queue SHALL work there.

#### Scenario: What comes next
- **WHEN** a track plays and the user opens the screen
- **THEN** the track, its cover and the tracks after it are visible without scrolling at 80 by 24

### Requirement: Weight
Titles SHALL stand out from details, and only the list that has the focus SHALL have a bright cursor. Nothing SHALL be told by colour alone.

#### Scenario: Two lists
- **WHEN** albums and tracks are side by side
- **THEN** it is visible at a glance which one the keys act on

### Requirement: Actions in place
The menu of actions, choices and questions SHALL open over the list, with the item they are about still visible if the window has at least 80 by 24 characters. Every action SHALL be in the menu with its key.

#### Scenario: Add to a playlist
- **WHEN** the user presses `P` on an album
- **THEN** the playlists are offered while the album stays visible

### Requirement: Use of width
Every screen SHALL be usable from 60 columns by 16 rows. From 100 columns artists SHALL be beside their albums, and from 160 columns what plays SHALL have a column of its own.

#### Scenario: Window made larger
- **WHEN** the window grows from 90 to 170 columns
- **THEN** more is shown at once, and the cursor stays on the same item

### Requirement: Covers
idelia SHALL show the cover of what plays in the best way the terminal is known to support, and without it if there is none. Loading a cover SHALL NOT delay music, lists or keys. The user SHALL be able to choose in the settings between automatic, real pictures, coarse and off.

#### Scenario: Terminal without pictures
- **WHEN** the terminal can't show pictures but has many colours
- **THEN** the cover is drawn with coloured characters, and no stray characters appear

#### Scenario: Slow server
- **WHEN** a cover takes long
- **THEN** its room stays empty, and everything else works

### Requirement: Lyrics
The user SHALL be able to see the lyrics of what plays, if the server or the file has them. Lyrics with times SHALL follow the music. idelia SHALL NOT ask other services for them.

#### Scenario: No lyrics
- **WHEN** the current track has none
- **THEN** idelia says so in one line, and the queue is one key away

### Requirement: Themes
The user SHALL be able to choose a colour theme in the settings and see it at once.

#### Scenario: Not kept
- **WHEN** the user goes through the themes and leaves with Esc
- **THEN** the theme from before is back

### Requirement: Mouse
Screens, the keys in the bottom row and the progress bar SHALL react to a click.

#### Scenario: Jump in a track
- **WHEN** the user clicks in the middle of the progress bar
- **THEN** the track goes on from its middle

### Requirement: Guitar tabs
The user SHALL be able to open a search for guitar tabs of what plays in the browser, on a site chosen in the settings. Nothing SHALL be sent to the site before that.

#### Scenario: A remaster
- **WHEN** the title of the current track ends in "(2011 Remaster)"
- **THEN** the search is for the track without it
