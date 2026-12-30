# A trial of idelia in the browser

## Why

idelia has to be built and needs mpv, so nobody can try it quickly. A page that runs it would need no download. Most of the Go code already compiles for browsers, but nobody has yet used idelia in one, or heard it there. This trial finds out whether it is worth building properly, before the larger work of moving to Bubble Tea v2.

## What Changes

- **idelia in a page:** the same screens in a terminal inside a desktop browser, from static files. The browser talks to the user's own server; nothing goes through ours.
- **Sound from the browser** instead of mpv, with ReplayGain and two ways of going from one track to the next, to compare.
- **Reaching a server at home:** over HTTPS, such as with Tailscale Serve, and over plain HTTP with the permission that Chrome and Edge ask for.
- **A written result:** what worked, what didn't, and whether to go on.

The code is for trying out. It stays on a branch of its own and isn't released.

Not included: the move to Bubble Tea v2, a public site, a container, help pages for users, phones, folders on the computer, the hub, handing over, suggestions, other kinds of server such as Plex, and formats that the browser can't play.

## Capabilities

### New Capabilities

- `web-player`: idelia in a desktop browser: signing in, playing, loudness, and what happens to the login.

### Modified Capabilities

None.

## Impact

- New: a program for the browser, a page, and the code between them. New dependency of the page: xterm.js.
- `internal/player`: something in place of mpv in browser builds. `internal/subsonic`: reads ReplayGain values.
- Patched copies of Bubble Tea v1 and the clipboard library, only on the trial's branch.
- The terminal version doesn't change.
