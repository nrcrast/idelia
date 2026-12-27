---
title: Using idelia
nav_order: 2
---

# Using idelia

`?` shows the keys in the app.

## Home

What you see at the start:

- **Continue:** where the music stopped, also after a new start. Enter goes on
  at the same place in the track.
- **Rediscover:** in turn an album you played a lot, but not in the last 90 days,
  and one you have had for a while and never played. The choice changes every
  day. It needs a server that counts plays; albums that are only in a folder
  aren't in it, and neither are singles with fewer than four tracks.
- **Recently changed:** albums that were added or whose files changed, see
  [below](#albums-artists-and-tracks).

Enter plays an album, `→` opens it, and `/` searches everything.

`S` shuffles everything: all your libraries, or the one you chose with `v`. New
tracks are added before the queue runs out, also after a new start. No track comes
twice until you start a new shuffle, and no artist follows themself if it can be
avoided. Tracks under a minute are left out; the settings (`s`) change that to 30
seconds, 2 minutes, or no limit. Playing something else ends it.

## Playing

| Key | |
| --- | --- |
| Space | pause, or go on |
| `n` `p` | next, previous; `p` goes to the start of the track first |
| `[` `]` | 10 seconds back, forward |
| `-` `+` | quieter, louder |
| `L` | repeat the whole queue, then only the track, then nothing |

These work on every screen, except while you type.

## Albums, artists and tracks

| Key | |
| --- | --- |
| Enter | play the album, or the album from this track |
| `a` | add to the end of Up next |
| `A` | add to the start of Up next |
| `→` `←` or Tab | to the tracks and back |
| `S` | shuffle the album, or everything by the artist; on Home, everything |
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
`5` change the screen.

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
| `S` | shuffle the rest; Up next stays as it is |
| `x` | remove |
| `X` | remove everything, which stops the music |

The queue and your place in it are kept when you quit. idelia never starts playing by itself.

## Everywhere

| Key | |
| --- | --- |
| `1` `2` `3` `4` `5` | home, albums, artists, search, queue |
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
| `~/.local/state/idelia/` | the queue and your place in it, plays not yet counted, weekly track lists |
| `~/.cache/idelia/` | what was read from folders; can be deleted |
