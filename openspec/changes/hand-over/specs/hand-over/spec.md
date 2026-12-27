## ADDED Requirements

### Requirement: Hand suggestions over
If the config names a command, idelia SHALL run it when the week's list, the wishlist or the hidden artists have changed, and write all of them to its input as JSON. It SHALL NOT use a shell. Without a command, nothing SHALL be run. If a hub is used, only the hub SHALL run its command.

#### Scenario: A wish
- **WHEN** the user puts an album on the wishlist
- **THEN** the command gets the list with that wish within a minute

#### Scenario: Several changes
- **WHEN** the user marks five suggestions in a row
- **THEN** the command is run once with all of them

#### Scenario: With a hub
- **WHEN** a computer that uses a hub has a command in its own config as well
- **THEN** that command isn't run, and idelia says so in the settings

### Requirement: Nothing that is owned
Tracks and albums that are in a library not kept apart SHALL be left out of what is handed over, checked anew each time, with tracks on compilations. Tracks that are in a library kept apart and in another one SHALL be named as owned. If a library can't be read, nothing SHALL be handed over until it can.

#### Scenario: Added since Monday
- **WHEN** the user adds an album to their library after the week's list was made
- **THEN** its track is no longer handed over, and stays on the New screen as there

#### Scenario: On a compilation
- **WHEN** the user has a track of the week only on a compilation
- **THEN** it isn't handed over

#### Scenario: A wish for an owned album
- **WHEN** the user wishes for an album they own
- **THEN** the wish isn't handed over

### Requirement: Failures wait
The command SHALL NOT hold up the screen, and SHALL be ended after 30 seconds. If it fails, idelia SHALL say so once with the reason, and try again later and at the next start.

#### Scenario: The other computer is off
- **WHEN** the command fails because it can't connect
- **THEN** idelia works as usual, and hands over the latest state when it can

### Requirement: Arrived tracks play
On the New screen and on Home, a track of the week that is in any library SHALL be marked as there, and Enter SHALL play it. Otherwise Enter SHALL open the search as before.

#### Scenario: Some have arrived
- **WHEN** 10 of 25 tracks are in a library
- **THEN** those 10 are marked and play, and the list of the week doesn't change
