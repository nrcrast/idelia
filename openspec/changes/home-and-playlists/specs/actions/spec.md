## ADDED Requirements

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
