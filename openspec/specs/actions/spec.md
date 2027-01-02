# actions Specification

## Purpose

Offers what can be done with the selected item, and scans for new files.

## Requirements

### Requirement: Action menu
A key SHALL open a menu of everything that can be done with the selected item, each with its own key if it has one.

#### Scenario: Album
- **WHEN** the user opens the menu on an album
- **THEN** it offers to play, shuffle and queue it, and names the keys for that

#### Scenario: Key of an entry
- **WHEN** the menu is open and the user presses the key named beside an entry
- **THEN** the menu closes and the same happens as with that key outside the menu

#### Scenario: Marked items
- **WHEN** albums or tracks are marked and the user opens the menu
- **THEN** it offers first what can be done with all of them

### Requirement: Scanning for new files
The user SHALL be able to make a server look for new files. idelia SHALL stay usable meanwhile, SHALL read the library again when the server is done, and SHALL say how many albums are new, or why it didn't work.

#### Scenario: New album
- **WHEN** an album was added to the server's files and the user scans for new files
- **THEN** the album shows once the server has found it, without restarting idelia

#### Scenario: Not allowed
- **WHEN** the server lets only administrators do that
- **THEN** idelia says so, and the library stays as it is

### Requirement: New files show by themselves
While idelia runs, it SHALL notice when a server has scanned its files, and show new and changed albums without a key. The selection, what is marked and what plays SHALL stay. Without a scan, the list of albums SHALL NOT be read again.

#### Scenario: Import while idelia is open
- **WHEN** the server has found an album that was just added
- **THEN** idelia shows it within about a minute and names it, and the cursor stays on the same album and track
