# web-access Specification

## Purpose

Lets a browser use everything that the idelia server offers, without knowing the music server's login.

## Requirements

### Requirement: The server has the web player
The idelia server SHALL serve the web player at its own address.

#### Scenario: Opening it
- **WHEN** the user opens the server's address in a browser
- **THEN** idelia starts, and asks the user to sign in if this browser isn't paired

### Requirement: Music through the server
A paired page SHALL play the server's libraries without getting the music server's login. Only calls that idelia needs SHALL be passed on, and only for devices with access.

#### Scenario: Seeking
- **WHEN** the page asks for a part of a track
- **THEN** it gets that part only

#### Scenario: Access is withdrawn
- **WHEN** a device's access is taken away
- **THEN** its next call for music is refused

#### Scenario: A call that isn't needed
- **WHEN** a paired device asks to delete a user
- **THEN** the server refuses, and the music server isn't asked

### Requirement: Other sites
Pages of other sites SHALL NOT be able to use the server, apart from idelia.cra.st.

#### Scenario: Another site
- **WHEN** a page from another site calls the server
- **THEN** it is refused

### Requirement: The same suggestions
A paired page SHALL show and change the same wishlist, reactions, stations and lists as the user's other devices.

#### Scenario: A wish in the browser
- **WHEN** the user puts an album on the wishlist in the page
- **THEN** it is on the wishlist in the terminal after its next sync

### Requirement: What the browser keeps
Settings and the queue SHALL still be there when the page is opened again. A key or login SHALL be kept after the tab is closed only if the user chose "Stay signed in".

#### Scenario: Not staying signed in
- **WHEN** the user closes the tab without that choice and opens the page again
- **THEN** the theme is as before, and idelia asks the user to sign in

#### Scenario: Signing out
- **WHEN** the user signs out
- **THEN** the key is gone from the browser and has no access any more
