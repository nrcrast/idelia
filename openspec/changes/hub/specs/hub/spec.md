## ADDED Requirements

### Requirement: Shared state
With a hub in the config, wishes, reactions, stations, settings for suggestions and the lists SHALL be the same on all computers that use it. idelia SHALL sync at the start, soon after a change, and every 15 minutes. Without a hub, idelia SHALL work alone as before.

#### Scenario: Two computers
- **WHEN** the user puts an album on the wishlist on one computer and then starts idelia on another
- **THEN** the wish is there

#### Scenario: Nothing to add
- **WHEN** a computer with an empty wishlist syncs
- **THEN** the hub's wishes stay

### Requirement: Works without the hub
The screen SHALL NOT wait for the hub. If it can't be reached, idelia SHALL use its copy, keep the changes also over a new start, and send them later. It SHALL say once that the hub can't be reached.

#### Scenario: On the way
- **WHEN** the user makes three changes without a connection, closes idelia, and starts it at home
- **THEN** the hub gets all three

### Requirement: Conflicts
Of two changes to the same thing, the later one SHALL win, whichever arrives first. A change that arrives twice SHALL count once. Two computers syncing at the same time SHALL NOT lose a change.

#### Scenario: Late arrival
- **WHEN** a wish made yesterday on a laptop arrives after the same wish was taken off today on the desktop
- **THEN** it stays off

### Requirement: Joining
When a computer uses a hub for the first time, its wishes, reactions and stations SHALL be added to the hub's. Its settings for suggestions SHALL be taken only if the hub has none.

#### Scenario: Both have something
- **WHEN** a computer with 4 wishes joins a hub with 6, one of them the same
- **THEN** both have 9

#### Scenario: Songs of earlier weeks
- **WHEN** a computer that has made lists joins
- **THEN** the hub suggests none of their songs again

### Requirement: Lists on a schedule
`idelia hub run` SHALL make the week's list and the other lists when they are due, remove wishes that are owned, hand over if a command is set, and end. If a library or service can't be reached, the last lists SHALL stay.

#### Scenario: Nobody opened idelia
- **WHEN** a new week begins and no computer has been on
- **THEN** the hub has the new list and has handed it over

#### Scenario: A wish for something owned
- **WHEN** a computer syncs a wish for an album that is in the library
- **THEN** the hub doesn't hand it over

#### Scenario: Navidrome is down
- **WHEN** the hub can't read what is owned
- **THEN** no list is made that suggests owned music, and the next run tries again

### Requirement: The hub hands over
If a hub is used, only the hub SHALL run its command for handing suggestions over.

#### Scenario: With a hub
- **WHEN** a computer that uses a hub has a command in its own config as well
- **THEN** that command isn't run, and idelia says so in the settings

### Requirement: Nothing listens
The hub SHALL only work when started, SHALL NOT open a network port, and SHALL NOT show logins in output or errors.

#### Scenario: After a sync
- **WHEN** a sync has ended
- **THEN** no process of the hub is left
