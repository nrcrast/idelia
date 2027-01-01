---
title: Programs that fetch music
nav_order: 8
---

# Programs that fetch music

An [idelia server](server.md) can tell a program of yours what music you want, and show in idelia how far that
program is. idelia calls such a program a plugin, and doesn't come with one. This page is for those who write their own; `curl` is enough to try it.

## Access

In idelia, open the settings with `s`, then the server's row, and choose "Pair a plugin". Or get a
code on the server:

```
docker exec idelia-server idelia pair --fetcher
```

It works once, for 10 minutes. The program trades it for a key of its own, which it has to keep:

```
curl http://nas:4534/api/pair -d '{"code":"ABCD-EFGH","name":"my program","fetcher":true}'
{"key":"…"}
```

It sends the key with everything else, as `Authorization: Bearer KEY`. The key opens only the two calls below, not
your settings, devices or music. The program is listed in idelia's settings, in the server's row; there you can
also take its access away.

## What is wanted

```
curl http://nas:4534/api/wanted -H "Authorization: Bearer $KEY"
```

```json
{
  "tag": "5b1c…",
  "version": 1,
  "week": "2026-12-28",
  "tracks": [{"artist": "…", "title": "…", "album": "…", "year": 1996, "seconds": 262, "recording": "MusicBrainz ID"}],
  "wishes": [{"artist": "…", "album": "…", "date": "2027-01-22"}],
  "hidden": ["artist"],
  "owned": [{"artist": "…", "title": "…", "album": "…"}]
}
```

The lists are always complete, and the same as [those for a command](usage.md#handing-suggestions-over).

**Waiting for news:** with `/api/wanted?after=TAG`, the server answers once the list is another one than that with
this tag. If nothing changes for some 45 seconds, it answers `204` without content. Then ask again at once. This way
a wish arrives within seconds. `204` also comes as long as the server has no list yet.

## How far it is

```
curl -X PUT http://nas:4534/api/fetched -H "Authorization: Bearer $KEY" -d '{"items":[
  {"artist": "…", "title": "…", "state": "downloading"},
  {"artist": "…", "album": "…", "state": "not-found", "why": "only in poor quality"}
]}'
```

- An item with a **title** is one of the tracks, one without is a wish. Repeat the names from the list; case, accents
  and punctuation don't matter. A wish without an album is reported without one.
- **state** is `waiting`, `searching`, `downloading`, `fetched` or `not-found`.
- **why** is optional, and shown with `i`.
- Each report replaces the program's last one, so always send everything, up to 2000 items. What isn't in it has no
  state, and what idelia didn't ask for isn't shown. `{"items":[]}` clears all.

idelia shows the states beside tracks and wishes. While its New screen is open, they are at most a minute or so old.
What is in your library by now shows no state, and a wish leaves the wishlist by itself then.

## Errors

| Answer | |
| --- | --- |
| `400` | the report makes no sense; `error` says why |
| `401` | the key isn't valid any more; pair again |
| `403` | the key isn't for this call |
| `422`, `5xx` | the server has trouble; try again later |
