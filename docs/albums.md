---
title: Albums and artists
nav_order: 11
tab: Guide
---

# Albums and artists

![The albums beside the tracks of the selected one](assets/screens/albums.svg)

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

## Order

`o` changes between: by artist, by title, newest first, recently added, and
recently changed.

**Recently changed** has albums that were added or whose files changed, such as
an album you replaced with a FLAC copy. For a folder, idelia goes by the dates of
the files. For a music server, it goes by the server's own list of newest albums, up to
500. Often that is only the order in which albums were added. In Navidrome, the list
also follows changes if `RecentlyAddedByModTime` is on in its settings.

## Search

| Key | |
| --- | --- |
| Tab or Enter | from the field to the results; Tab goes back to the field |
| Esc | to the results, then to the screen you came from |

Numbers are part of the text while you are in the field. After Tab or Esc, `1` to
`7` change the screen.

## Mark several

| Key | |
| --- | --- |
| `m` | mark the album or track and go to the next row; on a marked one, unmark it |
| `M` | mark everything in the list; if all of it is marked, unmark it |
| `U` | take all marks away |

Marked rows have a `*`, and the top line says how many there are. Marks stay when
you go to another album, filter, search or change the screen, so you can collect
from everywhere. `P` then adds everything marked to one playlist, in the order you
marked it, and `a` and `A` add it to the queue. After that the marks are gone; if
something fails, they stay.

Marking an album marks its tracks. To leave some out, unmark them in its list of
tracks.

## Menu

`.` opens a menu of everything you can do with the selected album, artist, track or
playlist, with what is marked, and with the list. Choose with the arrows and Enter,
or press the key that stands beside an entry. Esc closes it.

The bottom row names only the most useful keys; the menu has all of them.

Some entries have no key of their own, such as "show its album" on a track, or
"shuffle this album" on Home.
