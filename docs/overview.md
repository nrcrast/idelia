---
title: How it fits together
nav_order: 3
tab: Architecture
---

# How it fits together

idelia has three parts. Only one of them is necessary: a player. The server is optional.

```mermaid
flowchart LR
    subgraph players["Players"]
        term["<b>idelia</b><br/>in a terminal"]
        web["<b>Web player</b><br/>in a browser"]
    end
    subgraph home["Always on, such as a NAS"]
        server["<b>idelia server</b><br/>optional"]
        music["<b>Music server</b><br/>Subsonic API or Plex"]
        plugin["<b>Plugins</b><br/>your own programs"]
    end
    files[("Folders with music")]
    lb["ListenBrainz"]

    term -- "music, playlists, plays" --> music
    term -- "reads" --> files
    term -- "wishes, stations, lists" --> server
    web -- "the same, and music" --> server
    web -. "music, without an idelia server" .-> music
    server -- "music for the web player" --> music
    server -- "what to suggest" --> lb
    plugin -- "what is wanted?<br/>how far it is" --> server

    classDef own stroke-width:4px
    class term,web,server own
```

An arrow points from the part that asks to the part that answers. Parts with a thick border belong to idelia.

| Part | What it does | Where it runs |
| --- | --- | --- |
| **idelia in a terminal** | plays from music servers and folders | Linux and macOS, with [mpv](https://mpv.io) |
| **Web player** | the same screens in a desktop browser, without folders | [idelia.cra.st](https://idelia.cra.st), or your idelia server |
| **idelia server** | shares wishes, stations and suggestions between your devices, and makes the weekly list | a container or a program on a computer that is always on |
| **Music server** | has your music and playlists, and counts plays | where you have it now. It needs the [Subsonic API](usage.md#music-servers), or it is [Plex](usage.md#plex). |
| **Plugin** | adds something of your own, such as a way to get the music you want | where you like |

## Which parts do you need?

- **One computer:** idelia in a terminal. It needs a music server or a folder with music.
- **No installation:** the web player at [idelia.cra.st](https://idelia.cra.st). It needs a music server that the
  browser can reach. Plex works only through an idelia server.
- **Several devices, or suggestions in the browser:** add the [idelia server](server.md).
- **Programs of your own:** add the idelia server and a [plugin](plugins.md).

## What happens if a part is missing

- **The idelia server doesn't answer.** idelia in a terminal continues with its own copy and sends your changes
  later. A web player that gets its music through the server can't play.
- **The music server doesn't answer.** Music in folders still plays.
- **A plugin stops.** Nothing else changes.

[Components](components.md) shows the inside of each part.
