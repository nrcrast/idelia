---
title: Plugins
nav_order: 21
tab: Server
---

# Plugins

A plugin is a program of your own that works with the [idelia server](server.md). It has its own key, and
permissions that say what it can do. idelia shows both the plugin and its permissions in the settings.

idelia doesn't come with a plugin. This page is for people who write one. You can try each call with `curl`.

## Permissions

| Permission | What the plugin can do |
| --- | --- |
| `wanted` | read [This week and the wishlist, and report how far it is](#wishlist-and-this-week) |

This is the only permission. A plugin can't read your settings or devices, and it can't play your music. If you
have an idea for a plugin that needs more, [open an issue](https://github.com/nrcrast/idelia/issues).

## Get access

1. In idelia, press `s` and choose "idelia server".
2. Choose "Pair a plugin". idelia shows a code. It works once, for 10 minutes.
3. Exchange the code for a key. `may` lists the permissions that the plugin needs:

   ```
   curl http://nas:4534/api/pair -d '{"code":"ABCD-EFGH","name":"my program","may":["wanted"]}'
   {"key":"…"}
   ```

4. Save the key. The server doesn't show it again.

This command on the server also shows a code:

```
docker exec idelia-server idelia pair --plugin
```

Send the key with every call, as `Authorization: Bearer KEY`.

To remove a plugin, choose it in the same menu, then "Remove its access".

## Wishlist and This week

These two calls need the permission `wanted`. A plugin asks for the lists, gets the music in its own way, and reports
how far it is. idelia shows the reports beside your wishes and the tracks in This week.

![This week's tracks: one is downloading, and one was not found](assets/screens/plugin.svg)

### Read the lists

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

Each answer has the complete lists. [Send suggestions to a program](suggestions.md#send-to-a-program) explains the fields.

**To wait for changes,** add the last tag: `/api/wanted?after=TAG`. The server answers as soon as the lists are
different. Thus a new wish arrives within seconds.

If nothing changes for about 45 seconds, the server answers `204` without content. Ask again immediately. The server
also answers `204` while it has no list yet.

### Report how far it is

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

While the Suggestions screen is open, the reports in idelia are at most about a minute old. idelia ignores items that it
didn't ask for. It shows no report for music that is already in your library. A wish leaves the wishlist when its
album is in your library.

## Errors

| Answer | Meaning | What to do |
| --- | --- | --- |
| `400` | The report isn't valid. `error` gives the reason. | Correct the report. |
| `401` | The key isn't valid any more. | Pair the plugin again. |
| `403` | When you pair: the code is wrong, or the server doesn't know a permission. Later: the plugin has no permission for this call. | Read `error`. Get a new code if you need one. |
| `422`, `5xx` | The server has a problem. | Try again later. |
