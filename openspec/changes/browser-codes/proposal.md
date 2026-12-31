# Signing in and codes without the server's command line

## Why

The first code, and each code for a program that fetches music, needs `docker exec` on the server. On a NAS that
means SSH and a password for `sudo`.

## What Changes

- The web player's first screen takes the login of the user's music server instead of a code. The browser gets a key of its
  own, as with a code.
- The server's menu in idelia also shows codes for programs that fetch music.

`idelia pair` stays, for a server that doesn't know a music server yet. Terminals still pair with a code, which a
browser can show now.

## Capabilities

### New Capabilities

- `signing-in`: access to the server with the music server's login, and codes from a paired device.

### Modified Capabilities

None.

## Impact

- `internal/server`: `POST /api/signin`; `POST /api/code` can be for a program.
- `internal/ui`: the first screen in a page, and the server's menu. `docs/server.md`, `docs/fetchers.md`.
