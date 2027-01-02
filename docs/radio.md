---
title: Radio and stations
nav_order: 13
tab: Guide
---

# Radio and stations

A **radio** plays music like something you choose. A **station** plays a genre and years, and stays on Home.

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
