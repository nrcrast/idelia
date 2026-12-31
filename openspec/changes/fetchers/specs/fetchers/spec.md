## Purpose

Other programs of the user's can learn what music is wanted and say how far they are, so that idelia can show it.

## ADDED Requirements

### Requirement: Access for fetchers
A program SHALL get access as a fetcher with a code made for that. Its key SHALL open only the calls for what is
wanted and for reports. A device's key SHALL NOT open those.

#### Scenario: A curious fetcher
- **WHEN** a fetcher's key is used to sync, to list devices, to read the setup or to play music
- **THEN** the server refuses

#### Scenario: Withdrawn
- **WHEN** the user withdraws a fetcher's access on a device
- **THEN** its next request is refused, and what it reported is no longer shown

### Requirement: What is wanted
The server SHALL give a fetcher the week's tracks, the wishes, hidden artists, and tracks to try whose album is
owned by now, always complete. It SHALL be able to hold the answer until that differs from what the fetcher has.

#### Scenario: A new wish
- **WHEN** a fetcher waits and the user puts an album on the wishlist
- **THEN** the fetcher gets the list with it without asking again

#### Scenario: Nothing new
- **WHEN** nothing changes while a fetcher waits
- **THEN** it gets an empty answer within a minute

#### Scenario: Libraries can't be read
- **WHEN** the server can't read the user's libraries
- **THEN** fetchers don't get a new list, as owned music might be on it

### Requirement: How far it is
A fetcher SHALL be able to report for each thing whether it is waiting, searched for, downloading, fetched or not
found, with a reason. A report SHALL replace the fetcher's last one. All devices SHALL show the state beside the
track or wish, and the reason with `i`.

#### Scenario: Not found
- **WHEN** a fetcher reports that a wish wasn't found, with a reason
- **THEN** its row says "not found", and `i` shows the reason

#### Scenario: Watching
- **WHEN** the New screen is open while a fetcher goes on
- **THEN** the states follow within about a minute, without a key

#### Scenario: In the library
- **WHEN** a track is in the library or there to try
- **THEN** its row says that and no state

#### Scenario: Two fetchers
- **WHEN** one reports a wish as not found and another one as downloading
- **THEN** its row says "downloading"
