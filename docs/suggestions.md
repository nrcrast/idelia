---
title: Suggestions
nav_order: 14
tab: Guide
---

# Suggestions

`7` suggests music you don't have, with the reason for each. [How suggestions work](how-suggestions-work.md)
explains how idelia chooses. Press Enter there once and
type your [ListenBrainz](https://listenbrainz.org) user name; your plays have to go
there. Many music servers can do that; Plex needs another program for it. Before that, nothing is asked. After it, ListenBrainz
learns the name and which artists are looked up, once a day. The first time takes up
to a minute, in the background.

![A track from This week, why it is suggested, and how it goes on the wishlist](assets/screens/discover.svg)

## Lists

- **This week:** 25 tracks by artists you don't own or know. The list stays for the
  week; its artists then rest for four weeks. A track is never suggested twice.
- **New releases** by artists you like, and by similar artists. Probable reissues
  come after them.
- **New artists:** those that fit best and that you don't own or know.
- **Wishlist:** what you put there. Something is taken off once it is in your library.

A track from This week that is in a library already is marked, and Enter plays it.

With an [idelia server](server.md), the lists and the wishlist are the same on all your devices, and new lists come
without idelia being opened.

## Keys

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

## Settings

`t` opens the settings for suggestions. A change chooses This week anew. The settings also count for the command
`idelia suggest`. For another country's Qobuz, put for example `qobuz_store: gb-en` in the config file.

## Send to a program

idelia can send This week and your wishlist to a program of yours, for example
to note them down or to use them on another device:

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

With an idelia server, a [plugin](plugins.md) can do this, and can also show how far it is.
