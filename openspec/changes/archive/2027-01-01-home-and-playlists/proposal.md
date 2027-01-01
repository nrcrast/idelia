# Home and playlists

## Why

idelia starts with a list of every album. That is fine for finding one you have in mind, but it doesn't help you choose, doesn't go on where you stopped, and can't play your playlists.

## What Changes

- A Home screen at the start: go on where the music stopped, albums to rediscover, and albums that changed lately.
- Shuffle for an album, an artist and the rest of the queue; repeat for the queue or a track.
- Playlists of the server: play, shuffle, add to, create, rename, reorder and delete.
- A menu with everything that can be done with the selected item.
- The screens get new numbers: Home is 1.

## Capabilities

### New Capabilities

- `home`: what is on the Home screen and why
- `shuffle-and-repeat`: playing in any order, and again
- `playlists`: the server's playlists
- `actions`: the menu for the selected item

### Modified Capabilities

None.

## Impact

`internal/music` chooses what to rediscover. `internal/player` repeats, shuffles and keeps its position. `internal/subsonic` reads play counts and playlists. `internal/ui` gets two screens and a menu.
