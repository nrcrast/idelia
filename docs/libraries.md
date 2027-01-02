---
title: Libraries
nav_order: 2
tab: Start
---

# Libraries

A library is a place with your music: a music server, Plex, or a folder. idelia can use several, and shows them as one.

## First start

idelia asks where your music is: on a server, on [Plex](#plex), or in a folder. You can add more libraries in the
[settings](settings.md).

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
Each of your devices, and the idelia server, is listed there by itself. The access is for your whole Plex
account, so keep `config.yaml` to yourself.

## Several libraries

An album that is in several libraries is listed once. "Preferred copy" in the [settings](settings.md) says which copy plays. `v` shows the
next library by itself, or all of them.

The name of a library stands beside an album only if that tells you something. If nearly everything is on your
server, only the albums that are elsewhere, or in both places, have a name beside them.

## Keep a library apart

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

## Scan for new files

Once a minute, idelia asks the server whether it has scanned its files. If so, new
and changed albums show by themselves, and your place in the lists stays. Folders
on this device are only read when idelia starts and with `r` or `f`.

`f` makes the server look for new and changed files first. You can go on using idelia
until it is done; then it says how many albums are new. Some servers allow this only
for administrators. Folders are read again at once. With `v` you choose which
libraries that is for.
