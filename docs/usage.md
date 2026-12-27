---
title: Using idelia
nav_order: 2
---

# Using idelia

`?` shows the keys in the app.

## Playing

| Key | |
| --- | --- |
| Space | pause, or go on |
| `n` `p` | next, previous; `p` goes to the start of the track first |
| `[` `]` | 10 seconds back, forward |
| `-` `+` | quieter, louder |

These work on every screen, except while you type.

## Albums, artists and tracks

| Key | |
| --- | --- |
| Enter | play the album, or the album from this track |
| `a` | add to the end of Up next |
| `A` | add to the start of Up next |
| `→` `←` or Tab | to the tracks and back |
| `c` | another copy of the album |
| `o` | order of the albums |
| `/` | filter; Esc clears it |

`o` changes between: by artist, by title, newest first, recently added, and
recently changed.

**Recently changed** has albums that were added or whose files changed, such as
an album you replaced with a FLAC copy. For a folder, idelia goes by the dates of
the files. For Navidrome, it goes by the server's own list of newest albums, up to
500. That list follows changes only if `RecentlyAddedByModTime` is on in
Navidrome's settings; otherwise it has the order in which albums were added.

With several libraries, the name of a library stands beside an album only if that
tells you something. If nearly everything is on your server, only the albums that
are elsewhere, or in both places, have a name beside them.

## Search

| Key | |
| --- | --- |
| Tab or Enter | from the field to the results; Tab goes back to the field |
| Esc | to the results, then to the screen you came from |

Numbers are part of the text while you are in the field. After Tab or Esc, `1` to
`4` change the screen.

## Queue

The queue has two parts. **Up next** is what you added with `a` or `A`. The rest
comes from the album you started. When the current track ends, Up next plays
first, then the rest of the album.

Playing another album replaces only the rest: what you added stays, and plays
after the album's first track.

| Key | |
| --- | --- |
| Enter | play from here |
| `J` `K` | move down, up |
| `x` | remove |
| `X` | remove everything, which stops the music |

The queue is kept when you quit. idelia never starts playing by itself.

## Everywhere

| Key | |
| --- | --- |
| `1` `2` `3` `4` | albums, artists, search, queue |
| `↑` `↓` `PgUp` `PgDn` `g` `G` | move in a list |
| `v` | show the next library, or all |
| `s` | settings; add and remove libraries |
| `r` | read the libraries again |
| `q` | quit |

## When something goes wrong

- **A track can't be played:** idelia says so and plays the next one. After three
  in a row it stops.
- **The server or drive is gone, or the sound output fails:** the music stops and
  keeps its place. Space goes on from there.
- **Plays that couldn't be counted** are kept and sent when the server is back,
  with the time they were played.

## Files

| Where | What |
| --- | --- |
| `~/.config/idelia/config.yaml` | settings; gives access to your music |
| `~/.local/state/idelia/` | the queue, plays not yet counted, weekly track lists |
| `~/.cache/idelia/` | what was read from folders; can be deleted |
