---
title: Playing
nav_order: 12
tab: Guide
---

# Playing

`6` shows the current track with its cover, beside the queue or, in windows under
100 columns, above it.

![The cover of what plays beside the queue](assets/screens/queue.svg)

## Keys

| Key | |
| --- | --- |
| Space | pause, or go on |
| `n` `p` | next, previous; `p` goes to the start of the track first |
| `[` `]` | 10 seconds back, forward |
| `-` `+` | quieter, louder |
| `L` | repeat the whole queue, then only the track, then nothing |

These work on every screen, except while you type.

## Queue

The queue has two parts. **Up next** is what you added with `a` or `A`. The rest
comes from the album you started. When the current track ends, Up next plays
first, then the rest of the album.

Playing another album replaces only the rest: what you added stays, and plays
after the album's first track.

| Key | |
| --- | --- |
| Enter | play from here |
| Tab | lyrics instead of the queue, and back |
| `J` `K` | move down, up |
| `S` | shuffle the rest; Up next stays as it is |
| `x` | remove |
| `X` | remove everything, which stops the music |

The queue and your place in it are kept when you quit. idelia never starts playing by itself.

## Lyrics

![Lyrics beside the cover, with the current line marked](assets/screens/playing.svg)

Tab on screen `6` shows the lyrics of what plays. Lyrics with times follow the music;
scroll with `↑` `↓` or the wheel, and they follow again after five seconds. They come
from your server, or for local files from a file beside the track with the same name
and the ending `.lrc`, or from its tags. idelia asks no other service for them.

## Guitar tabs

`T` searches for guitar tabs of what plays and shows them in your browser, on Ultimate
Guitar or, if you choose so in the settings, on Songsterr. Only then does the site get
to know the artist and title. The search leaves out things like "2011 Remaster".

## Equal loudness

Some albums are much louder than others. If your files have ReplayGain values, or Plex has measured them, idelia
can even that out. It is off at first. "Equal loudness" in the settings (`s`) has:

| | |
| --- | --- |
| Off | everything plays as it is in the files |
| Automatic | by album when an album plays, by track in a shuffle or a mixed playlist |
| By track | every track is equally loud |
| By album | every album is equally loud, and its quiet tracks stay quieter |

Most music gets quieter this way. "Loudness change" makes everything louder or quieter, up to
12 dB. A track that would distort is turned up less. Tracks without values are turned
down by 6 dB, about as much as most others. The files aren't changed.
