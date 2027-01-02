# Plex as a music server

## Why

Some people keep their music in Plex, and idelia can't play it. Everything that idelia needs is in Plex's official
API, and a library is already one small interface with optional extras, so Plex can stand beside the Subsonic servers.

## What Changes

- **A Plex library:** albums, search, the original files, covers, play counts and equal loudness, in the terminal.
- **Signing in** on Plex's own page with a short code. idelia never sees the password.
- **Playlists, radio, lyrics and looking for new files,** as with other music servers.
- **The idelia server** plays from Plex too: in the web player, for the lists of new music, and for plugins.

Not in this change: signing in to the web player with Plex in place of a code, Plex on idelia.cra.st without an idelia
server, servers that somebody else shares, changing smart playlists, and "sounds similar".

## Capabilities

### New Capabilities

- `plex`: signing in to Plex, and what is different from other music servers.

### Modified Capabilities

- `libraries`: a library can be a Plex server.
- `setup`: the first library can be a Plex server.

## Impact

- New `internal/plex`, and a stand-in for a Plex server for the tests.
- `internal/config`: a third type of library. `internal/ui/setup.go`: signing in with a code.
- `internal/server`, `internal/server/api`, `internal/app/serve.go`: they assume a Subsonic server today.
- idelia contacts plex.tv to sign in. The docs have to say so.
- No new dependency.
