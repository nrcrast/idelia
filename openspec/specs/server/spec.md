# server Specification

## Purpose

A server at home that is always on keeps what the user's devices share, and makes the lists of new music.

## Requirements

### Requirement: Pairing
A device SHALL get access with a code that the user reads on the server or on a paired device. A code SHALL
work once, for 10 minutes, and SHALL be worthless after 5 wrong attempts. Each device SHALL get a key of its
own.

#### Scenario: A new computer
- **WHEN** the user runs `idelia pair` on the server and types the address and the code into idelia's settings
- **THEN** idelia uses the server at once, without a new start

#### Scenario: Guessing
- **WHEN** five wrong codes were sent
- **THEN** the right one isn't accepted any more

#### Scenario: A code is used twice
- **WHEN** a code has paired a device
- **THEN** it pairs no other

### Requirement: Access
Except for pairing and a check whether it is running, the server SHALL answer only devices with a valid key.
It SHALL refuse requests that a browser sends for another site. Keys, codes and logins SHALL NOT appear in
its output, nor logins in its answers.

#### Scenario: A lost laptop
- **WHEN** the user withdraws the laptop's access on another device
- **THEN** the laptop's next request is refused, and the other devices work on

#### Scenario: Reading the settings
- **WHEN** a paired device asks which libraries the server uses
- **THEN** the answer has their names and addresses, but no salt and no token

### Requirement: Shared state
With a server, wishes, reactions, stations, settings for suggestions and the lists SHALL be the same on all
paired devices. Of two changes to the same thing, the later one SHALL win, whichever arrives first. A change
that arrives twice SHALL count once.

#### Scenario: Two computers
- **WHEN** the user puts an album on the wishlist on one computer and then opens idelia on another
- **THEN** the wish is there

### Requirement: Works without the server
The screen SHALL NOT wait for the server. If it can't be reached, idelia SHALL work with its copy, keep the
changes also over a new start, and send them later.

#### Scenario: On the way
- **WHEN** the user makes three changes without a connection, closes idelia, and starts it at home
- **THEN** the server gets all three

#### Scenario: Access was withdrawn
- **WHEN** the server doesn't accept the key any more
- **THEN** idelia says that this device has to be paired again, and its own copy stays

### Requirement: Joining
A device that uses a server for the first time SHALL add what it has to what the server has. The same SHALL
happen when it finds another server than the one its copy is from, such as when the server has lost its data.

#### Scenario: The data is lost
- **WHEN** a device is paired again with a server that has lost everything
- **THEN** the server has the device's wishes, stations and settings

#### Scenario: Taken off meanwhile
- **WHEN** a device joins with a wish that was taken off on the server's side
- **THEN** it stays off

### Requirement: Lists
The server SHALL make the lists when they are due, whether or not a device is on, and after a change to the
settings that they depend on. A device SHALL get its answer without waiting for them, and the lists soon after
they are ready. If a library or service can't be reached, the last lists SHALL stay, and idelia SHALL say why
there are no new ones.

#### Scenario: Nobody opened idelia
- **WHEN** a new week begins and no device has been on
- **THEN** the server has the new list

#### Scenario: Asking for new lists
- **WHEN** the user presses `r` on the screen for new music
- **THEN** the server makes them, and they appear without another key

### Requirement: Setup from idelia
The server SHALL learn the login for the music server and the ListenBrainz name from idelia, which SHALL say so
before it sends them. The server SHALL try a login before it keeps it. It SHALL NOT use a kept login at another
address.

#### Scenario: The first device
- **WHEN** a computer with a library on a music server is paired with a server that has none
- **THEN** the server uses the same library, without the user typing a password

#### Scenario: Another address on the NAS
- **WHEN** the server can't reach the music server under the computer's address
- **THEN** idelia says so, and the user can type the address that the server is to use

#### Scenario: Only the address
- **WHEN** a device sends a new address for a library without a login
- **THEN** the server refuses it

### Requirement: Leaving
The user SHALL be able to stop using the server in the settings. The device SHALL keep what was shared.

#### Scenario: Stopping
- **WHEN** the user stops using the server
- **THEN** the wishlist and stations are still there, and the key no longer works
