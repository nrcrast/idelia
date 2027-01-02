# Design

## Context

Checked on 1 January 2027 against a server with version 1.43.6 and two music libraries of about 2,500
albums each:

| | Result |
| --- | --- |
| Signing in with a code of 4 characters | works, also together with a key |
| All albums of a library | 2 to 3 seconds in one answer, with years, genres, dates, plays and mostly MusicBrainz IDs, but without the number of tracks |
| Albums asked for by number | with the number of tracks; 200 in 0.4 seconds |
| All tracks of a library | 7 to 10 seconds, 15 to 28 MB |
| Original files, also parts of them | work |
| Loudness | for all tracks that were looked at; equal to a measurement of 3 files within 0.1 dB |
| `gain` of a track | always the album's, in 225 of 225 tracks |
| `albumGain` | -18 minus the loudness of the album's loudest track, in 20 of 20 albums |
| Similar artists | 3 that are in the library, 12 names in the artist's tags |
| "Sounds similar" | nothing |
| Lyrics | listed for 92 of 200 tracks, mostly without times; the server answers 404 to most of them, as it gets none from Plex's service |
| Playlists | normal and smart ones |
| Other websites | allowed once signed in |
| The access that ends after 7 days | works at plex.tv, also renewed with the key; the server answers 401 to it |
| The access in plex.tv's list of servers | the server accepts it, also in the address of a file; 20 characters, and nothing says when it ends |
| Reporting what plays now | doesn't count as a play; marking it as played counts one |
| Search | tracks match by title; artists are a list of their own, in which real matches have a score from 0.5 and guesses about 0.3 |
| Files that are gone | in one library, half of 60 tracks answered 404, as it hadn't been scanned for long |
| Four files at once | 3 of 120 answered 503 |

## Goals / Non-Goals

**Goals:** Plex works like any other library. The screens don't know which kind of server they show.

**Non-Goals:** what only Plex has, such as its recommendations.

## Decisions

**A package of its own, `internal/plex`,** with the same methods as `internal/subsonic`, so that the optional
interfaces for playlists, radio, covers and scans fit without changes.

**The access that ends after 7 days,** which Plex recommends, not the lasting one that it calls legacy. The user chose
this. idelia makes an Ed25519 key when the user signs in and gives Plex the public half. With the private half it gets
new access from plex.tv, also after the old one has ended.

**Two steps to the music.** The access of 7 days opens only plex.tv. idelia gets it with the key, asks plex.tv for the
list of servers, and takes the access to the chosen server from there. Only that one is used for music. Plex doesn't say
how long it is valid, and it looks like the lasting kind: the server at home accepted no other. Removing the device in
Plex is the way to end it.

**Renewed in the background.** After 3 days, idelia asks plex.tv for it again, at most once an hour until that works,
and goes on with the old one meanwhile. If the server refuses it, idelia asks at once. So music at home doesn't depend
on plex.tv as long as the server accepts what idelia has.

**The key is in the config, the access isn't.** The access to the server is in the cache folder, readable by its owner
only. If it is lost, the key gets a new one. The access to plex.tv isn't kept at all.

**Every device signs in by itself.** A key belongs to one device in the user's Plex account. The idelia server doesn't
get a device's key; it makes its own and shows its own code, in the settings of a paired device.

**A code, not a link that leads back.** The same way works in a terminal over SSH and in a browser. idelia shows the
code, opens plex.tv/link, and asks every 2 seconds whether it was entered.

**The server comes from plex.tv's list,** which has its addresses and its own access. Only servers that the user owns
are offered. The address at home with HTTPS (`*.plex.direct`) comes first. Some routers don't resolve that name; then
the user can type an address.

**The access is sent only to plex.tv and the chosen server,** and follows no redirects to others.

**One library for all music of the server,** unless the user chooses one of Plex's libraries. `folder` in the config
does that already.

**Albums show at once, and the number of tracks follows** in batches of 200. idelia needs it to find the same album in
another library.

**Loudness reaches mpv as its fallback.** mpv reads the values in a file's tags. It gets Plex's for each track as what to
use for a file without any, already limited so that nothing clips.

**Loudness:** the track's value is -18 minus its loudness, as ReplayGain 2 has it. `gain` is not used for it. The
album's value is Plex's, which goes by the loudest track, so albums can play a little quieter than with values in the
files. That keeps the differences inside an album, which is what matters.

**Search adds the tracks of artists.** Plex lists artists apart from tracks. idelia adds the tracks of up to 3 artists who
match.

**Playlists change by single tracks.** Plex can add, move and take out tracks, but not replace a list. idelia adds
first, moves as few as possible, and takes out last. If it stops on the way, nothing is lost.

**Plex has a track only once in a playlist, and makes no empty playlist.** Adding one again does nothing, and idelia says
so if a change needs it. A new, empty playlist begins with a track that idelia takes out at once.

**Shuffling draws from each library by its size,** so that every track is as likely as any other.

**The order by last change is the order by date added.** Plex's own date also moves when it reads descriptions again.

**Plays:** Plex marks a track as played without a time. What is reported late therefore counts, but with the time of
the report.

**The browser still speaks Subsonic to the idelia server.** For Plex, the server answers these calls itself from the
library, in place of passing them on. The page stays as it is, and the list of allowed calls stays the limit.

**The web player signs in with a code** if the server plays from Plex. Checking a Plex login there would need another
way through plex.tv.

## Risks / Trade-offs

- **Access is for the whole Plex account** → the config is readable by its owner only, as today; the docs say how to
  take it back.
- **Plex could change or end its API** → only documented calls, and a stand-in server that fails on any other one.
- **Files that are gone** → skipped with a message, as today. Three in a row stop the music, so the message also says
  that a scan in Plex helps.
- **503 when many files are read at once or during maintenance** → try again after the time that the answer names.
- **The user's playlists and plays are real** → tests use the stand-in. Tries on a real server change only a playlist
  made for it.

## Open Questions

- Does `scannedAt` change with every scan, also if nothing is new? It matters for noticing scans, in the second part.
- When does a server stop accepting its access? Renewing it every 3 days and when it is refused should cover any answer.
