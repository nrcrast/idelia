---
title: Using idelia
nav_order: 2
tab: Using
---

# Using idelia

`?` shows the keys in the app. Enter then opens the part of this page about the screen you came from.

## The first start

idelia asks where your music is: on a server, on [Plex](#plex), or in a folder. You can add more libraries in the
[settings](#settings).

![The first screen: a server, Plex or a folder, its address, and the login](assets/screens/setup.svg)

## Music servers

idelia works with any music server that has the Subsonic API, version 1.13 or later. Many servers have it, such as
[Navidrome](https://www.navidrome.org), with which idelia is tested. Type the address of the server, your user name
and your password.

Some servers don't have lyrics, similar artists or loudness values. idelia then does without them.

## Plex

idelia plays from a Plex server of your own. Servers that others share with you don't work. You sign in on Plex's own
page, so idelia never sees your password:

1. Choose "Plex", then "Get a code".
2. Open [plex.tv/link](https://plex.tv/link) on any device, and type the code there.
3. If you have several servers or music libraries, choose one. You can add the others later.

If idelia can't reach your server at the addresses that Plex knows, it asks for one, such as `192.168.1.5:32400`.

Some things are different with Plex:

- **Playlists:** Plex keeps each track only once in a playlist. Smart playlists are read-only.
- **Equal loudness:** idelia uses the values that Plex has measured.
- **Plays:** Plex gives each play the time at which it arrives, also if idelia sends it later.
- **Lyrics:** sometimes Plex lists lyrics but can't load them. idelia then says so.

**What Plex learns:** idelia asks plex.tv for your servers when you sign in, and for new access every few days.
Plex then sees your internet address and a device with the name "idelia". idelia sends plex.tv nothing about what you
play. Your own Plex server gets your plays, and what it does with them depends on its settings.

**Without the internet,** your music at home still plays as long as your Plex server accepts the access that idelia
has.

**To take the access back,** open the settings of your Plex account, then "Authorized Devices", and remove "idelia".
Each computer with idelia, and the idelia server, is a device of its own there. The access is for your whole Plex
account, so keep `config.yaml` to yourself.

## Home

![Home, with this week's tracks, albums to rediscover, stations, and what changed recently](assets/screens/home.svg)

What you see at the start:

- **Continue:** where the music stopped, also after a new start. Enter goes on
  at the same place in the track.
- **Out now:** something from your wishlist that came out in the last two weeks.
- **This week:** the first of this week's [new tracks](#new-music), once switched on.
- **Rediscover:** in turn an album you played a lot, but not in the last 90 days,
  and one you have had for a while and never played. The choice changes every
  day. It needs a server that counts plays; albums that are only in a folder
  aren't in it, and neither are singles with fewer than four tracks.
- **Recently changed:** albums that were added or whose files changed, see
  [below](#albums-artists-and-tracks).

Enter plays an album, `→` opens it, and `/` searches everything.

Each part shows as many rows as fit. Enter on "… 6 more" shows the rest.

`S` shuffles everything: all your libraries, or the one you chose with `v`. New
tracks are added before the queue runs out, also after a new start. No track comes
twice until you start a new shuffle, and no artist follows themself if it can be
avoided. Shuffle and radio leave out tracks under a minute. "Skip short tracks" in the
settings (`s`) changes that to 30 seconds, 2 minutes, or no limit. Playing something else ends it.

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

`o` changes between: by artist, by title, newest first, recently added, and
recently changed.

**Recently changed** has albums that were added or whose files changed, such as
an album you replaced with a FLAC copy. For a folder, idelia goes by the dates of
the files. For a music server, it goes by the server's own list of newest albums, up to
500. Often that is only the order in which albums were added. In Navidrome, the list
also follows changes if `RecentlyAddedByModTime` is on in its settings.

With several libraries, the name of a library stands beside an album only if that
tells you something. If nearly everything is on your server, only the albums that
are elsewhere, or in both places, have a name beside them.

## Menu of actions

`.` opens a menu of everything you can do with the selected album, artist, track or
playlist, with what is marked, and with the list. Choose with the arrows and Enter,
or press the key that stands beside an entry. Esc closes it.

The bottom row names only the most useful keys; the menu has all of them.

Some entries have no key of their own, such as "show its album" on a track, or
"shuffle this album" on Home.

## Radio

`R` on an artist, album or track plays music like it, without an end. It starts with
that artist or track and goes on with similar artists that you own. On the track that
plays now, the music isn't interrupted: only what comes after it changes, and Up next
stays. "Go on with music like what plays" in the menu (`.`) does that from anywhere.

![A radio starts from an album; the queue fills with similar artists](assets/screens/radio.svg)

- No artist returns within five tracks, and no track within 200, unless you have too
  little music for that.
- The artist you started from returns now and then, so that it doesn't drift away.
- Playing something else ends it. After a new start it goes on.
- At least 25 tracks are there after the current one, and 50 are added at a time. "Tracks
  ahead" and "Tracks per refill" in the settings (`s`) change both to 10, 25, 50 or 100,
  also for shuffling everything. In
  the config file, `mix_ahead` and `mix_batch` can be any number up to 200.

Who is similar comes from your server and from ListenBrainz. ListenBrainz gets the
artist's MusicBrainz ID, nothing about you or your music, and only when you start a
radio or go on with one after a new start. Without it, your server's answer is used
alone. An artist your server doesn't know, such as one that is only in a folder, can't
have a radio.

## Stations

A station plays a genre, and years if you like, without an end. On Home, press `N` or
choose "New station", then a genre and a decade, any time, or years of your own, such
as `1978-1986`, `1990-` or `80s`. idelia shows how many albums each has. The station
plays and stays on Home: Enter plays it again, and `x` twice removes it.

To keep a radio there, too, open the menu (`.`) while it plays and choose "keep on
Home".

- **Genres** come from the tags in your files, sorted into 26 groups: "Hip Hop",
  "Hip-Hop" and "Rap" are one. An album can be in several.
- An album that only says "Rock" or "Pop", or nothing, also gets the genres that at
  least a third of the artist's other albums have.
- Christmas music and comedy only play in their own stations.
- Albums without a year aren't in stations with years.
- Stations use the libraries that are shown, and nothing is sent anywhere.

## New music

`7` shows music you don't have, with the reason for each. Press Enter there once and
type your [ListenBrainz](https://listenbrainz.org) user name; your plays have to go
there. Many music servers can do that; Plex needs another program for it. Before that, nothing is asked. After it, ListenBrainz
learns the name and which artists are looked up, once a day. The first time takes up
to a minute, in the background.

![A track of the week, why it is suggested, and how it goes on the wishlist](assets/screens/discover.svg)

- **This week:** 25 tracks by artists you don't own or know. The list stays for the
  week; its artists then rest for four weeks. A song is never suggested twice.
- **New releases** by artists you play a lot, and by similar ones. Probable reissues
  come after them.
- **New artists.**
- **Wishlist:** what you put there. Something is taken off once it is in your library.

| Key | |
| --- | --- |
| Enter | search for it on Qobuz in your browser; plays the album if you have it by now |
| `w` | on the wishlist, or off it |
| `y` | I know this artist already: not suggested again |
| `x` | not interested: neither the artist, nor this one release |
| `u` | take back the last of these |
| `i` | why it is suggested, and the link |
| `t` | settings: lately or in the past, famous or rare, genres to leave out, kinds of releases |
| `r` | ask the services again now |

A track of the week that is in a library already is marked, and Enter plays it.

Changing the settings chooses this week's tracks anew. They count for `idelia suggest`
as well. For another country's Qobuz, put for example `qobuz_store: gb-en` in the
config file.

### Music to try, apart from yours

A library can be kept apart, for music you only want to try:

```yaml
libraries:
  - name: Server
    folder: Main        # one of the libraries on the server
    # type, url, user, salt and token as before
  - name: To try
    folder: New
    apart: true
    # the same type, url, user, salt and token
```

It isn't in lists with other music, on Home, in searches, or in what is shuffled, and
its albums don't count as yours. `v` shows it by itself. If you like something there,
`w` puts its album on the wishlist. `folder` names a library as the server's web page
shows it; without it, all of them are read.

### Handing suggestions over

idelia can give the week's tracks and your wishlist to a program of yours, for example
to note them down or to use them on another computer:

```yaml
suggestions:
  hand_over: [ssh, my-server, my-script]
```

The command runs when something has changed, without a shell, and gets this on its
input. Lists are always complete. If it fails or takes longer than 30 seconds, idelia
says so and tries again later.

```json
{
  "version": 1,
  "week": "2026-12-21",
  "tracks": [{"artist": "…", "title": "…", "album": "…", "year": 1996, "seconds": 262, "recording": "MusicBrainz ID"}],
  "wishes": [{"artist": "…", "album": "…", "date": "2027-01-22"}],
  "hidden": ["artist"],
  "owned": [{"artist": "…", "title": "…", "album": "…"}]
}
```

- **tracks:** without those you own by now, also on compilations.
- **wishes:** `album` is missing if you want anything by the artist, `date` unless it
  is a new release.
- **hidden:** artists you aren't interested in, in lower case, without accents and
  punctuation.
- **owned:** tracks in a library kept apart whose album is in another one by now.

### Several computers

With an [idelia server](server.md), the wishlist, stations, and lists are the same on all your
computers, and new lists come without idelia being opened. It can also tell your own
[plugins](plugins.md) what you want, and show how far they are.

## Playlists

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

`P` on an album or a track, on any screen, adds it to a playlist or to a new one.
If you have the album in a folder and on the server, the server's copy is added.
Music that is only in a folder can't be added.

Tracks that the playlist already has are left out, and idelia says how many. If it
has all of them, choosing it once more with `P` adds them again, except on Plex. The same song from
another album counts as another track.

### Several at once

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

Playlists marked "read-only" are made by the server from rules, or belong to
someone else. They can only be played.

Moves and removals are saved after a second. If the playlist was changed somewhere
else meanwhile, idelia doesn't overwrite it: it says so and shows the new one.

A playlist can have tracks whose files are gone. The server hides them, and they
come back if the files do. Moving or removing a track drops them for good, so
idelia asks first. Adding and renaming keep them.

## Search

| Key | |
| --- | --- |
| Tab or Enter | from the field to the results; Tab goes back to the field |
| Esc | to the results, then to the screen you came from |

Numbers are part of the text while you are in the field. After Tab or Esc, `1` to
`7` change the screen.

## What plays, and the queue

`6` shows the current track with its cover, beside the queue or, in windows under
100 columns, above it.

![The cover of what plays beside the queue](assets/screens/queue.svg)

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

## Everywhere

| Key | |
| --- | --- |
| `1` to `7` | home, albums, artists, playlists, search, what plays and the queue, new music |
| `↑` `↓` `PgUp` `PgDn` `g` `G` | move in a list |
| `v` | show the next library, or all |
| `s` | settings; add and remove libraries |
| `f` | find new music: the server scans its files, then idelia reads it again |
| `r` | read the libraries again, without a scan |
| `q` | quit |

## Settings

`s` shows the settings. `←` and `→` change one, and the text below explains it.

![The settings, in groups, with an explanation at the bottom](assets/screens/settings.svg)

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

## Mouse

Click on the name of a screen, on a key in the bottom row, or on the progress bar to
jump in the track. In lists, a click selects and the wheel scrolls.

## Colours

`s`, then "Colours", shows the themes. Each is shown at once when the cursor is on it;
Enter keeps it, Esc goes back to the one before.

## Size of the window

idelia works from 60 columns by 16 rows, and shows more in larger windows:

| Columns | |
| --- | --- |
| under 80 | one list; the other screens only by number, albums without their year |
| 80 to 99 | one list |
| 100 and more | albums beside their tracks, artists beside their albums, the cover beside the queue |
| 160 and more, with 24 rows | what plays, its cover and what is next in a column of its own, once there is something in the queue |

## Covers

Covers come from the music server. For folders they are `cover`, `folder` or `front` with
`.jpg`, `.png`, `.webp` or `.gif`, or else the picture in the file itself. How they are
drawn is up to the terminal, or to "Covers" in the settings (`s`):

| Choice | |
| --- | --- |
| Automatic | the best that the terminal is known to support |
| Real pictures | for kitty and Ghostty |
| Coarse | two coloured pixels in each character; for any terminal with many colours, such as Apple's Terminal |
| Off | the room goes to the names |

`idelia covers` draws an example in each way, so that you can compare terminals. To
choose for one terminal only, set `IDELIA_COVERS` there to `pictures`, `coarse` or
`off`, for example with `export IDELIA_COVERS=coarse` in its profile. Inside tmux
covers are always coarse unless you choose otherwise.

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

## New music on the server

Once a minute, idelia asks the server whether it has scanned its files. If so, new
and changed albums show by themselves, and your place in the lists stays. Folders
on this computer are only read when idelia starts and with `r` or `f`.

`f` makes the server look for new and changed files first. You can go on using idelia
until it is done; then it says how many albums are new. Some servers allow this only
for administrators. Folders are read again at once. With `v` you choose which
libraries that is for.

## When something goes wrong

- **A track can't be played:** idelia says so and plays the next one. After three
  in a row it stops.
- **The server or drive is gone, or the sound output fails:** the music stops and
  keeps its place. Space goes on from there.
- **Plays that couldn't be counted** are kept and sent when the server is back,
  with the time they were played. Plex notes the time when they arrive.

## Files

| Where | What |
| --- | --- |
| `~/.config/idelia/config.yaml` | settings; gives access to your music |
| `~/.local/state/idelia/` | the queue and your place in it, plays not yet counted, stations, weekly track lists, your wishlist and what you said about suggestions, what was handed over last |
| `~/.cache/idelia/` | what was read from folders, and up to 300 covers; can be deleted |
