---
title: A server at home
nav_order: 7
---

# A server for all your devices

Without a server, each computer has its own wishlist, stations and list of the week, and a new list
only comes when idelia is opened. The idelia server is a small program on a machine that is always
on, such as a NAS. It keeps these things for all your devices and makes the lists by itself.

| Shared | Stays on each device |
| --- | --- |
| wishlist, "not interested", "I know this artist" | queue and volume |
| stations | theme, order, which copy to prefer |
| settings of new music, and its lists | libraries and logins |

It also has [idelia for the browser](#in-the-browser), with your music and everything above.

It doesn't replace Navidrome. idelia in a terminal still plays straight from there.

## Setting up

1. **Start it** with Docker Compose. Take
   [compose.yaml](https://github.com/nrcrast/idelia/blob/main/compose.yaml), set your time zone in
   it, and run `docker compose up -d` beside it. On a Synology, it goes into Container Manager as a
   project.
2. **Give it an address** that your devices reach; see [below](#an-address).
3. **Get a code** on the server:

   ```
   docker exec idelia-server idelia pair
   ```

   It works once, for 10 minutes.
4. **In idelia,** open the settings with `s`, go to "Connect to an idelia server", and type the
   address and the code.

The first computer also tells the server where your music is: it sends its login for Navidrome and
your ListenBrainz name. If the server can't reach Navidrome under the same address, idelia says so.
Open the server's row in the settings again and choose "Let it use …" to give another one. In a container,
`localhost` is the container itself, so use the NAS's name or address, such as `http://192.168.1.5:4533`.

More devices are paired the same way. You don't need the command line for their codes: a paired device or
browser shows them, too, under settings, the server's row, "Pair another device".

## An address

The example answers only on the NAS itself. What makes it reachable should also add HTTPS, because
everything, including your devices' keys, is readable on the way without it.

**Tailscale** is the easiest, if your devices are in a tailnet. On the NAS:

```
tailscale serve --bg --https=8443 http://localhost:4534
```

The address is then `https://NAME.TAILNET.ts.net:8443`, only for your own devices. `tailscale serve` can
have several of these, so Navidrome can keep the address without a port. `tailscale serve status`
shows what there is.

**A reverse proxy,** such as Caddy or the one of a Synology (Control Panel, Login Portal, Advanced), works
as well. It needs a host name or port of its own.

**Only at home, without HTTPS:** change the port in `compose.yaml` to `"4534:4534"`. Do that only in a network
where you trust everyone, and never open the port to the internet.

## In the browser

Open the server's address in a desktop browser and sign in with the user name and password of your music
server. The idelia server has it check them, and gives the browser a key of its own; the login isn't kept. A new
idelia server doesn't know your music server yet, so the first device needs a code. "Sign in with" also has a choice for codes.

Only the user whose music the idelia server plays can sign in, not others on the same music server. After ten wrong
logins, only codes work for ten minutes. The music comes through the idelia server.

Without "Stay signed in", the key is gone once the tab is closed. Theme, volume and queue
stay in the browser either way. "Sign out", in the server's row in the settings, also ends the key.

[idelia.cra.st](https://idelia.cra.st) can use your server, too: choose "idelia server" on its first screen. That
page has HTTPS, so your server needs it as well. Otherwise only Chrome and Edge can reach it, after asking you.
No other website can use your server.

## In use

- idelia syncs at the start, a few seconds after a change, and every 15 minutes, or every minute
  while the screen for new music is open.
- Without a connection it goes on with its copy, and sends your changes later.
- If two devices changed the same thing, the later change wins.
- `r` on the screen for new music has the server make new lists.
- What the server has trouble with is shown in idelia. `docker logs idelia-server` has more.

**A lost device:** open the server's row in the settings, choose the device, and take its access away.

**Stopping:** choose "Stop using the server" there. The device keeps what it has.

## Programs that fetch music

The server can tell a program of yours what is on your wishlist and in the week's list. The New screen then shows
beside each one whether it is being searched for, downloading, fetched or not found, and `i` says why.
[Programs that fetch music](fetchers.md) describes how such a program works.

## Updating and backups

`docker compose pull && docker compose up -d` gets the newest version.

Everything is in the volume `idelia`, mounted at `/data`. It has your Navidrome login and the devices' keys, so
keep copies of it where nobody else can read them. If it is lost, pair your devices again: each one brings
back what it knows.

To keep the data in a folder of the NAS instead, put the folder's path in place of `idelia` before `:/data`,
and add `user: "UID:GID"` with the numbers of the user it belongs to (`id` shows them).

## Without Docker

`idelia serve` is part of idelia. It answers on `localhost:4534` and keeps its data in
`~/.local/state/idelia/server`; `idelia serve --help` shows how to change that. `idelia pair` shows a code.
