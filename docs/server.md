---
title: A server at home
nav_order: 4
tab: Server
---

# A server for all your devices

The idelia server is an optional program for a computer that is always on, such as a NAS. It shares your wishes,
stations and suggestions between your devices. It also has the [web player](#in-the-browser).

| Shared | Stays on each device |
| --- | --- |
| wishlist, "not interested", "I know this artist" | queue and volume |
| stations | theme, order, preferred copy |
| weekly list, new releases, and the settings for them | libraries and logins |

Without the server, each computer has its own wishes, stations and lists. It makes new lists only while idelia is
open.

The idelia server doesn't replace your music server. idelia in a terminal still plays straight from there.
[How it fits together](overview.md) has a picture.

## Set it up

You need Docker with Compose, and a [music server](usage.md#music-servers) or [Plex](usage.md#plex).

1. **Get the file.** Save [compose.yaml](https://github.com/nrcrast/idelia/blob/main/compose.yaml) in an empty folder
   on the server.
2. **Set the time zone.** Change `TZ` in the file, for example to `Europe/Paris`.
3. **Start the server.** Run this command in the folder:

   ```
   docker compose up -d
   ```

   On a Synology, you can create a project in Container Manager with this file instead.
4. **Give it an address.** Choose one of the ways [below](#give-it-an-address).
5. **Get a code.** Run this command on the server:

   ```
   docker exec idelia-server idelia pair
   ```

   The code works once, for 10 minutes.
6. **Pair your first device.** In idelia, press `s` and choose "idelia server". Type the address, then the code.

The first device also sends the login of your music server and your ListenBrainz name to the idelia server. For Plex,
the idelia server [signs in by itself](#play-from-plex).

**If idelia says that the server can't reach your music server,** the idelia server needs another address for it:

1. Press `s` and choose "idelia server".
2. Choose "Let it use …" with the name of your library.
3. Type the address that the idelia server can reach, such as `http://192.168.1.5:4533`. Don't use `localhost`. In a
   container, `localhost` is the container itself.

### Play from Plex

The idelia server needs its own access to Plex. It never gets the access of your devices.

1. On a paired device, press `s` and choose "idelia server".
2. Choose "Let it use Plex", then "Get a code".
3. Open [plex.tv/link](https://plex.tv/link) on any device, and type the code there.
4. If you have several servers or music libraries, choose one.

The idelia server must be able to reach your Plex server. If it can't, type an address that it can reach, such as
`192.168.1.5:32400`.

If Plex doesn't accept the idelia server any more, choose "Uses …" in the same menu, and sign in again.
[Plex](usage.md#plex) explains what Plex learns, and how to take the access back.

## Add more devices

1. On a paired device, press `s` and choose "idelia server".
2. Choose "Pair another device". idelia shows a code.

   ![The menu of the idelia server: pair a device or a plugin, and what has access](assets/screens/server.svg)

3. On the new device, press `s` and choose "idelia server". Type the address, then the code.

## Give it an address

At first, the server answers only on its own computer. Use HTTPS to make it available to your devices. Without
HTTPS, others on the network can read everything, including the keys of your devices.

**Tailscale** is the easiest way if your devices are in a tailnet. Run this command on the server:

```
tailscale serve --bg --https=8443 http://localhost:4534
```

The address is then `https://NAME.TAILNET.ts.net:8443`. Only your own devices can reach it. Other programs can keep
their addresses, because each port is separate. `tailscale serve status` shows all of them.

**A reverse proxy** also works, such as Caddy. On a Synology, it is in Control Panel, Login Portal, Advanced. The
idelia server needs its own host name or port there.

**Without HTTPS, only at home:** change the port in `compose.yaml` to `"4534:4534"`. Do this only in a network where
you trust everyone. Never open this port to the internet.

## In the browser

1. Open the address of your idelia server in a desktop browser.
2. Sign in with the user name and password of your music server. If the idelia server plays only from Plex, the page
   asks for a [code](#add-more-devices) instead.

![The first screen in the browser, with the address of the idelia server filled in](assets/screens/web.svg)

- **First device:** a new idelia server doesn't know your music server yet. Choose "Code" instead of the login.
  The page then asks where your music is. For Plex, it shows the code for plex.tv there.
- **Plex:** the music goes through the idelia server. The browser never gets the access to Plex.
- **Who can sign in with a login:** only the user whose music the idelia server plays.
- **Your password:** the idelia server checks it with the music server and doesn't keep it. The browser gets its own
  key.
- **Wrong logins:** after ten of them, only codes work for ten minutes.
- **"Stay signed in":** without it, the browser forgets the key when you close the tab. Theme, volume and queue stay
  in the browser.
- **"Sign out"** is in the settings, under "idelia server". It also makes the key invalid.

You can also use your server with [idelia.cra.st](https://idelia.cra.st). Choose "idelia server" on its first screen.
Your server then needs HTTPS. Without it, only Chrome and Edge can reach the server, and they ask you first. No other
website can use your server.

## Daily use

- idelia syncs when it starts, a few seconds after a change, and every 15 minutes. While the New screen is open, it
  syncs every minute.
- Without a connection, idelia uses its own copy. It sends your changes later.
- If two devices change the same thing, the later change wins.
- `r` on the New screen makes new lists.
- idelia shows the problems of the server. `docker logs idelia-server` shows more details.

**If you lose a device:** press `s`, choose "idelia server", then the device, then "Remove its access".

**To stop using the server on a device:** choose "Stop using the server" in the same menu. The device keeps its copy.

## Plugins

A plugin is a program of your own that works with the server. It can do only what its permissions allow. For example,
a plugin can see what music you want and get it. The New screen then shows how far it is with each item, and `i` shows
why one is missing. [Plugins](plugins.md) explains how to write one.

## Updates and backups

To update the server, run this command in the folder with `compose.yaml`:

```
docker compose pull && docker compose up -d
```

All data is in the volume `idelia`, at `/data` in the container. It contains the login of your music server, the
access to Plex, and the keys of your devices. Keep backups where nobody else can read them.

If you lose the data, pair your devices again. Each device sends back what it has.

**To keep the data in a folder instead of a volume:**

1. Run `id` as the user who owns the folder. It shows the numbers of the user and the group.
2. In `compose.yaml`, replace `idelia` before `:/data` with the path of the folder.
3. Add `user: "UID:GID"` with these numbers.

## Without Docker

`idelia serve` starts the server. It answers on `localhost:4534` and keeps its data in `~/.local/state/idelia/server`.
`idelia pair` shows a code. `idelia serve --help` lists the options.
