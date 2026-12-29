# Proposal

## Why

There is no maintained terminal player that plays both a Navidrome (Subsonic) server and local files. People with both have to switch programs, and can't queue a local album after a streamed one.

## What Changes

A first version of idelia (named after an Edison phonograph), small enough to judge after a few days of use:

- **Libraries:** any number of them, each a Navidrome server or a folder of music files.
- **One view or several:** show all libraries mixed together, or one at a time, and switch with a key.
- **Browse and search** artists, albums and tracks, the same way for every library.
- **Play** through mpv, with one queue that can hold tracks from every library, gapless albums, seeking and volume.
- **Play counts:** plays of server tracks are reported to the server.

Built in stages, each of which can be tried: first "pick an album and it plays", then local files and mixing, then the rest.

Not included: playlists, favourites, lyrics, cover art, internet radio, editing tags, downloading from the server, media keys, and Windows.

## Capabilities

### New Capabilities

- `libraries`: servers and folders, showing them separately or mixed, albums found in several, and local scanning.
- `browsing`: moving through artists, albums and tracks, and searching.
- `playback`: the queue, controls, gapless playing and reporting plays.
- `setup`: first start, the config file and the password.

### Modified Capabilities

None.

## Impact

- New Go program in its own repository, with no code shared at build time with other projects. The lists, dialogs, bars, panels and themes start as a copy of soulterm's.
- Needs mpv on the user's machine.
- New dependencies: Bubble Tea and its companions, a YAML library, and TagLib for reading tags.
