---
title: Plugins
nav_order: 5
---

# Plugins

A plugin is a program of your own that gets the music you want. It asks the [idelia server](server.md) what is
wanted, and reports how far it is. idelia shows these reports beside your wishes and the tracks of the week.

idelia doesn't come with a plugin. This page is for people who write one. You can try each call with `curl`.

## Get access

1. In idelia, press `s` and choose "idelia server".
2. Choose "Pair a plugin". idelia shows a code. It works once, for 10 minutes.
3. Exchange the code for a key:

   ```
   curl http://nas:4534/api/pair -d '{"code":"ABCD-EFGH","name":"my program","fetcher":true}'
   {"key":"…"}
   ```

4. Save the key. The server doesn't show it again.

This command on the server also shows a code:

```
docker exec idelia-server idelia pair --fetcher
```

Send the key with every call, as `Authorization: Bearer KEY`. It opens only the two calls below. It doesn't open your
settings, devices or music.

To remove a plugin, choose it in the same menu, then "Remove its access".

## Ask what is wanted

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

Each answer has the complete lists. [Handing suggestions over](usage.md#handing-suggestions-over) explains the fields.

**To wait for changes,** add the last tag: `/api/wanted?after=TAG`. The server answers as soon as the lists are
different. Thus a new wish arrives within seconds.

If nothing changes for about 45 seconds, the server answers `204` without content. Ask again immediately. The server
also answers `204` while it has no list yet.

## Report how far it is

```
curl -X PUT http://nas:4534/api/fetched -H "Authorization: Bearer $KEY" -d '{"items":[
  {"artist": "…", "title": "…", "state": "downloading"},
  {"artist": "…", "album": "…", "state": "not-found", "why": "only in poor quality"}
]}'
```

- **Send all items each time,** up to 2000. A report replaces the previous one. `{"items":[]}` removes all reports.
- **For a track,** send `artist` and `title`. **For a wish,** send `artist` and `album`. Leave out `album` if the wish
  has none.
- **Use the names from the lists.** Case, accents and punctuation don't matter.
- **`state`** is `waiting`, `searching`, `downloading`, `fetched` or `not-found`.
- **`why`** is optional. idelia shows it when you press `i`.

While the New screen is open, the reports in idelia are at most about a minute old. idelia ignores items that it
didn't ask for. It shows no report for music that is already in your library. A wish leaves the wishlist when its
album is in your library.

## Errors

| Answer | Meaning | What to do |
| --- | --- | --- |
| `400` | The report isn't valid. `error` gives the reason. | Correct the report. |
| `401` | The key isn't valid any more. | Pair the plugin again. |
| `403` | The key isn't for this call. | Use only the two calls above. |
| `422`, `5xx` | The server has a problem. | Try again later. |
