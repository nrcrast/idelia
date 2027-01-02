# plugins Specification

## Purpose

Other programs of the user's can learn what music is wanted and say how far they are, so that idelia can show it.

## Requirements

### Requirement: Access for plugins
A program SHALL get access as a plugin with a code made for that, and SHALL name the permissions that it needs. Its
key SHALL open only the calls for those permissions. A device's key SHALL NOT open the plugins' calls. idelia SHALL
show what each plugin can do.

#### Scenario: An unknown permission
- **WHEN** a plugin asks for a permission that the server doesn't know
- **THEN** the server refuses and says which one, and the code can still be used

#### Scenario: A curious plugin
- **WHEN** a plugin's key is used to sync, to list devices, to read the setup or to play music
- **THEN** the server refuses

#### Scenario: Withdrawn
- **WHEN** the user withdraws a plugin's access on a device
- **THEN** its next request is refused, and what it reported is no longer shown

### Requirement: What is wanted
The server SHALL give a plugin the week's tracks, the wishes, hidden artists, and tracks to try whose album is
owned by now, always complete. It SHALL be able to hold the answer until that differs from what the plugin has.

#### Scenario: A new wish
- **WHEN** a plugin waits and the user puts an album on the wishlist
- **THEN** the plugin gets the list with it without asking again

#### Scenario: Nothing new
- **WHEN** nothing changes while a plugin waits
- **THEN** it gets an empty answer within a minute

#### Scenario: Libraries can't be read
- **WHEN** the server can't read the user's libraries
- **THEN** plugins don't get a new list, as owned music might be on it

### Requirement: How far it is
A plugin SHALL be able to report for each thing whether it is waiting, searched for, downloading, fetched or not
found, with a reason. A report SHALL replace the plugin's last one. All devices SHALL show the state beside the
track or wish, and the reason with `i`.

#### Scenario: Not found
- **WHEN** a plugin reports that a wish wasn't found, with a reason
- **THEN** its row says "not found", and `i` shows the reason

#### Scenario: Watching
- **WHEN** the Suggestions screen is open while a plugin goes on
- **THEN** the states follow within about a minute, without a key

#### Scenario: In the library
- **WHEN** a track is in the library or there to try
- **THEN** its row says that and no state

#### Scenario: Two plugins
- **WHEN** one reports a wish as not found and another one as downloading
- **THEN** its row says "downloading"
