# Handing suggestions over, and libraries kept apart

## Why

The week's tracks are only names until the user gets them somewhere. Some people have a program of their own that could fetch or note them, and need the list for it. What comes in to be tried shouldn't mix with the music they chose to keep.

## What Changes

- **Handing over:** idelia can give the week's list, the wishlist and hidden artists to a command from the config. With a hub (change `hub`), the hub does it.
- **Libraries of a server:** a library in idelia can be one of the libraries of a Navidrome server.
- **Apart:** a library can be kept out of everything mixed, and doesn't count as owned.
- **On the New screen,** a track that has arrived in such a library plays.

## Capabilities

### New Capabilities

- `hand-over`: giving suggestions to another program.
- `libraries-apart`: libraries with music to try.

## Impact

- `internal/config`, `internal/subsonic` and its fake server, `internal/ui`, `internal/app`, `internal/listenbrainz` (lengths of tracks).
- Without the new settings nothing changes, and no command is run.
