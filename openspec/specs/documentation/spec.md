# documentation Specification

## Purpose

People can learn idelia from a site that looks like it, and find that site from idelia.

## Requirements

### Requirement: Reading
The site SHALL be readable without a mouse, without JavaScript, on a phone, and in light and dark. Its keys SHALL
NOT get in the way of the browser's.

#### Scenario: Typing in the search
- **WHEN** the reader types 1 or / into the search field
- **THEN** the character is typed, and the page stays

#### Scenario: No JavaScript
- **WHEN** scripts are off
- **THEN** all pages, their contents and their pictures can be read and reached

### Requirement: Only from itself
The site SHALL NOT load anything from another site.

#### Scenario: A page with diagrams
- **WHEN** a page with a diagram is opened
- **THEN** every request goes to the site itself

### Requirement: True pictures
Pictures of idelia SHALL come from the program itself, with an invented library.

#### Scenario: A screen changes
- **WHEN** a change makes a screen look different and its picture isn't made again
- **THEN** the checks fail

### Requirement: Found from idelia
The help screen and the first-run setup SHALL show where the documentation is and be able to open it.

#### Scenario: Help on playlists
- **WHEN** the user opens the help on the screen Playlists and presses Enter
- **THEN** the browser opens the part about playlists

#### Scenario: No browser
- **WHEN** there is no browser to open
- **THEN** idelia shows the address
