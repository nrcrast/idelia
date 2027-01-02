---
title: idelia
label: Start
nav_order: 1
tab: Start
---

![The logo of idelia: a phonograph horn in the shape of an i](assets/logo.svg)

# idelia

A music player for the terminal and the browser. It plays from any
[music server with the Subsonic API](libraries.md#music-servers), from [Plex](libraries.md#plex), and in a terminal also from folders on your computer.

![idelia: an album is found and played, then its cover, the queue and the lyrics](assets/screens/play.svg)

**[Open it in your browser](https://idelia.cra.st)** to try it with your music server. There is nothing to install.
For Plex in the browser, you need an [idelia server](server.md#web-player).

**Or install it in a terminal**, on Linux or macOS. It needs Go to build, and [mpv](https://mpv.io) to play:

```
git clone https://github.com/nrcrast/idelia
cd idelia
make build
bin/idelia
```

## What it does

- **All libraries as one:** an album that is in several places is listed once, and the best copy plays.
- **[Radio and stations](radio.md):** music like what you play, or a genre and years, without an end.
- **[Suggestions](suggestions.md):** music you don't have, new each week, with the reason for each.
- **[Lyrics](playing.md#lyrics):** they follow the music.
- **[Playlists](playlists.md):** the ones on your server, also for your other apps.
- **[All your devices](server.md):** an optional server shares wishes, stations and lists between them.

idelia is at an early stage.

## Where to go next

- [Libraries](libraries.md) explains how to connect your music.
- The guide explains each screen, from [Home](home.md) on.
- [Architecture](architecture.md) shows which parts you need.
- [Contributing](contributing.md) is for reports, ideas and code.
- [The source is on GitHub](https://github.com/nrcrast/idelia).
