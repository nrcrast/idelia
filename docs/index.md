---
title: idelia
label: Start
nav_order: 1
tab: Start
---

![The logo of idelia: a phonograph horn in the shape of an i](assets/logo.svg)

# idelia

**Your music collection, at the speed of your keyboard.** idelia plays the music you own, from your
[music server](libraries.md#music-servers), [Plex](libraries.md#plex) or folders on your computer, and finds you more
to love. It runs in a terminal and in a browser.

![idelia: an album is found and played, then its cover, the queue and the lyrics](assets/screens/play.svg)

**[Open it in your browser](https://idelia.cra.st)**, or [install it in a terminal](#install). It is free and open
source.

## Goals

### Keyboard first

Your hands stay on the keys. `/` finds an album, Enter plays it, `a` adds it to the queue, and `1` to `7` change the
screen. You don't have to learn them all: the bottom row shows the keys that matter now, `.` lists everything you can do
with the selected item, and `?` shows the rest. [The mouse](keys.md#mouse) works, too.

### Always responsive

idelia answers at once and lets you go on. Loading, scanning and searching for suggestions happen in the background.
If one library can't be reached, the others still play. The screen adapts to its window, from a small corner of 60
columns to a full display with covers and lyrics.

### Native performance

In a terminal, idelia is one native program, without a browser inside. [mpv](https://mpv.io) plays the sound. With a library of 5,000
albums, we measured:

| | |
| --- | --- |
| First screen after the start | less than 0.1 seconds |
| Answer to a key | about 5 milliseconds |
| Memory | about 35 MB, without mpv |

This was on a Linux computer with 8 processor cores, with a music server on the same computer, and before any music
played.

### Effortless discovery

Good music should come to you. Type your ListenBrainz user name once, and idelia [suggests](suggestions.md) 25 tracks by
new artists each week, and new releases by artists you like. Each comes with its reason, so you know why it is there.

It also looks at what you own. [Radio](radio.md) plays on from any artist, album or track, and [Home](home.md) brings
back albums that you haven't played for a while.

### Made to extend

idelia fits into what you have, and you can build on it. It works with any music server that has the Subsonic API. The
optional [idelia server](server.md) keeps your devices the same, and gives [plugins](plugins.md) of your own a simple
HTTP interface. Without a server, idelia can still [send its suggestions](suggestions.md#send-to-a-program) to any
program you write.

## Install

**In a browser** there is nothing to install: open [idelia.cra.st](https://idelia.cra.st) and type the address of your
music server. For Plex in the browser, you need an [idelia server](server.md#web-player).

**In a terminal**, idelia runs on Linux and macOS. It needs [Go](https://go.dev) to build, and [mpv](https://mpv.io) to
play:

```
git clone https://github.com/nrcrast/idelia
cd idelia
make build
bin/idelia
```

idelia is at an early stage. [Tell us](contributing.md#report-a-problem) what doesn't work.

## Also in idelia

- **All libraries as one:** an album that is in [several libraries](libraries.md#several-libraries) is listed once, and
  the best copy plays.
- **[Lyrics](playing.md#lyrics)** follow the music.
- **[Playlists](playlists.md)** are the ones on your music server, so your other apps see them, too.
- **[Equal loudness](playing.md#equal-loudness)** can bring quiet and loud albums to the same level.

## Next steps

- [Libraries](libraries.md): connect your music.
- [Home](home.md): the first page of the guide, which explains each screen.
- [Architecture](architecture.md): which parts you need.
