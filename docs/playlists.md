---
title: Playlists
nav_order: 15
tab: Guide
---

# Playlists

These are the playlists of your server, so other apps see your changes. Folders
have none.

![Four playlists, one of them read-only](assets/screens/playlists.svg)

| Key | |
| --- | --- |
| Enter | play the playlist; in an open one, play from that track |
| `→` `←` | show its tracks, go back |
| `S` | shuffle all of it |
| `a` `A` | add it to Up next, at the end or first |
| `N` | new playlist |
| `e` | rename |
| `D` | delete; press it twice. The music stays |
| `J` `K` | in an open playlist: move the track down, up |
| `x` | in an open playlist: remove the track |
| `u` | undo the last move or removal |

## Add to a playlist

`P` on an album or a track, on any screen, adds it to a playlist or to a new one.
If you have the album in a folder and on the server, the server's copy is added.
Music that is only in a folder can't be added.

Tracks that the playlist already has are left out, and idelia says how many. If it
has all of them, choosing it once more with `P` adds them again, except on Plex.
The same track from
another album counts as another track.

[Mark several](albums.md#mark-several) albums or tracks to add them at once.

## Read-only playlists

Playlists marked "read-only" are made by the server from rules, or belong to
someone else. They can only be played.

## Changes from elsewhere

Moves and removals are saved after a second. If the playlist was changed somewhere
else meanwhile, idelia doesn't overwrite it: it says so and shows the new one.

A playlist can have tracks whose files are gone. The server hides them, and they
come back if the files do. Moving or removing a track drops them for good, so
idelia asks first. Adding and renaming keep them.
