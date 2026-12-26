# Design

## Context

Checked before planning:

- **mpv 0.40** takes commands over a connection passed to it at start, without a socket file. It fetched the next track 0.1s after the first one started, played silent tracks through without a pause between them, and ended at once when the connection closed. Audible sound is not tested yet.
- **Navidrome 0.60** speaks Subsonic API 1.16.1. It counts a play only when told to, not when a track is streamed.
- **TagLib for Go** (`go.senan.xyz/taglib`, maintained) reads tags and lengths without a C compiler: about 2,700 small files a second on one core.

## Goals / Non-Goals

**Goals:** servers and folders as equals; something to try early; quick with thousands of albums.

**Non-Goals:** replacing Navidrome's web interface, managing files, and parity with graphical players.

## Decisions

1. **One interface for libraries.** Servers and folders both answer: artists, albums, tracks, search, and "what should mpv open". The UI, queue and player never ask which kind it is. Each library is loaded once; the separate and mixed views are made from the loaded lists, so switching needs no loading.

2. **mpv plays; idelia owns the queue.** Decoding audio in Go would mean weaker format support and our own gapless code. mpv only gets the current and next track, so changing the queue is simple. Its own config and scripts are left out, so it behaves the same everywhere.

3. **Same album: artist, title and number of tracks.** Works without special tags, and different editions stay apart. MusicBrainz IDs would be more exact but many files lack them. By default a lossless copy wins over a lossy one, and local files win between equals because they need no network; a setting changes this. "Lossless" is a yes or no: a higher sample rate or bit depth doesn't count as better.

   Servers don't tell the format in the list of albums, only with an album's tracks. So idelia compares copies when an album is opened or played, and only asks the server when the local copy isn't lossless. It waits a few seconds at most, then uses the local files.

4. **Local index as one file in the cache folder**, with each file's size and time to notice changes. It can always be rebuilt, so no database is needed.

5. **Password.** The Subsonic API accepts a salted hash instead of the password, so the config keeps that. It still opens the account's music to anyone who reads it, so the file is private, but it doesn't reveal a password used elsewhere. mpv gets stream addresses over the private connection, never as arguments.

6. **A copy of soulterm's UI parts.** Lists, dialogs, bars, panels and themes are copied once and then belong to idelia. A shared library would tie the releases of two projects together. soulterm's code is the same author's.

7. **Linux and macOS.** The connection to mpv works differently on Windows; that can come later.

## Risks / Trade-offs

- [The flow turns out wrong] → Stage 1 is only "pick an album and it plays", and the user tries each stage before the next.
- [Merging hides an album] → The row names every library that has it, and the separate views never merge.
- [Fixes to the copied parts have to be made twice] → Accepted: they are small and stable.
- [Slow network folders make scanning slow] → It runs in the background, and later starts read only changes.
- [Public from the start] → No addresses, names or paths of a real setup in code, tests, documents or history.
