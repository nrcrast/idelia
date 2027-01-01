---
title: Components
nav_order: 7
tab: Inside
---

# Components

This page shows the inside of idelia. [How it fits together](overview.md) shows it from the outside.

## Three programs from the same packages

```mermaid
flowchart TD
    subgraph terminal["cmd/idelia, in a terminal"]
        app["app<br/>connects the parts,<br/>commands"]
    end
    subgraph browser["cmd/idelia-page, in a browser"]
        page["page<br/>connects the parts,<br/>browser storage"]
    end
    subgraph serve["cmd/idelia serve"]
        server["server<br/>devices, plugins,<br/>music for browsers"]
    end

    ui["ui<br/>screens, keys, settings"]
    player["player<br/>queue, failures, play counting"]
    member["member<br/>a device's copy of<br/>what is shared"]
    share["share<br/>what is shared,<br/>how changes combine"]
    subsonic["subsonic<br/>music servers"]
    plex["plex<br/>Plex servers, plex.tv"]
    local["local<br/>folders"]
    suggest["suggest<br/>suggestions, weekly list"]
    lb["listenbrainz"]

    app --> ui
    app --> player
    app --> member
    app --> subsonic
    app --> plex
    app --> local
    app --> suggest
    app -- "serve, pair" --> server
    page --> ui
    page --> member
    page --> subsonic
    browser --> player
    ui --> player
    member --> share
    server --> share
    server --> subsonic
    share --> suggest
    suggest --> lb
```

An arrow means "imports". The diagram leaves out some arrows and these packages:

| Package | What it has |
| --- | --- |
| `music` | albums, tracks, merging, and the `Library` interface; almost every package imports it |
| `config` | the settings file |
| `server/api` | the messages between a device and the server, and the client for them |
| `radio` | which track a radio plays next |
| `lyrics`, `cover` | reading lyrics; drawing covers in a terminal |
| `file` | writing a file so that a crash can't damage it |
| `ui/…` | the parts of a screen: lists, panels, themes |
| `subsonictest`, `plextest` | a small music server and a small Plex for the tests |

The page can't start programs or read folders, so `app`, `local` and mpv aren't in it. `ui` uses `local` only
to check a folder in the setup screen.

## Main types

The screens, and where music comes from:

```mermaid
classDiagram
    class App["ui.App"] {
        -shelves: one for each library
        -albums: merged list
        +Update(msg)
        +View()
    }
    class Player["player.Player"]
    class Library["music.Library"] {
        <<interface>>
        +Albums(ctx, show) error
        +Tracks(ctx, albumID) list
        +Search(ctx, text) list
        +Source(track) string
        +Check(ctx) error
    }
    class Client["subsonic.Client"]
    class Plex["plex.Client"]
    class Folder["local.Library"]
    class Member["member.Member"] {
        -copy of what is shared
        -changes not sent yet
    }

    App --> Player
    App "1" o-- "many" Library
    App --> Member : with an idelia server
    Library <|.. Client
    Library <|.. Plex
    Library <|.. Folder
```

The player, and what makes the sound:

```mermaid
classDiagram
    class Player["player.Player"] {
        -queue: list of item
        -cur: item
        +Play(queue, start) error
        +State() / Queue() / Changed()
        +Saved() / Close()
    }
    class Link["player.link"] {
        <<interface>>
        load(track, source, how)
        send(command)
        messages()
        close()
    }
    class process["process: mpv"]
    class standIn["standIn: takes mpv's place"]
    class Deck["player.Deck"] {
        <<interface>>
        +Open(source) Sound
        +Pause(on) / Volume(v)
    }

    Player "1" *-- "0..1" Link
    Link <|.. process
    Link <|.. standIn
    standIn --> Deck : the browser's sound
```

- `player` knows nothing about libraries. It gets three functions: `Source` finds a track's file or address, `Check`
  tells whether a library works, and `Report` counts a play.
- `player` gives mpv's commands to both kinds of `link`. In a browser, `standIn` does what mpv would do.

## What runs at the same time

```mermaid
flowchart TD
    loop["Screen loop<br/>Update and View"]
    state[("Player<br/>one lock")]
    sound["mpv, or the browser"]
    listen["listener"]
    rep["play reporter"]
    tasks["short tasks<br/>albums, tracks, search, sync"]
    look["lookups with a time limit<br/>source, check"]
    srv["music server,<br/>idelia server"]

    loop -- "Play, Next, State" --> state
    state -- "Changed" --> loop
    state -- "commands" --> sound
    sound -- "events" --> listen
    listen -- "updates" --> state
    state -- "starts" --> look
    look -- "answer" --> state
    look --> srv
    state -- "waiting reports" --> rep
    rep -- "playing, played" --> srv
    loop -- "starts" --> tasks
    tasks -- "results" --> loop
    tasks --> srv
```

Everything that changes the queue takes the player's lock. Lookups don't hold it, so a network drive that hangs
doesn't freeze the screen.

## Inside the idelia server

```mermaid
flowchart LR
    device["device"] -- "POST /api/sync" --> keeper
    browser["browser"] -- "GET /rest/…<br/>with its own key" --> music["music<br/>a fixed list of calls"]
    music -- "with the real login" --> ms["music server"]
    music -- "answers from the library" --> plex["Plex"]
    plugin["plugin"] -- "GET /api/wanted<br/>PUT /api/fetched" --> keeper
    new["new device"] -- "POST /api/pair<br/>POST /api/signin" --> devices[("devices<br/>and their keys")]
    keeper["Keeper"] <--> data[("wishes, stations,<br/>settings, lists")]
    work["worker<br/>every hour, and<br/>after some changes"] -- "makes lists" --> keeper
    work --> lb["ListenBrainz"]
```

- Each device, browser and plugin has its own key. A plugin's key opens only the calls that its permissions allow.
- The page always speaks the Subsonic API. The server passes these calls on to a music server that has this API. For
  Plex, it answers them itself, so the browser never gets the access.
- `server` defines the `Keeper` interface, and `app` implements it with files.

## How devices share

```mermaid
sequenceDiagram
    actor User
    participant A as Device A
    participant S as idelia server
    participant B as Device B

    User->>A: adds a wish
    A->>A: keeps the change in its copy
    A->>S: sync: the change, with an ID and a time
    S-->>A: everything that is shared
    B->>S: sync, at the latest after 15 minutes
    S-->>B: everything that is shared, with the wish
```

A device sends changes, not its whole list. Thus an empty device can't delete the wishes of another one. If two
devices change the same thing, the later change wins.

## Playing an album

```mermaid
sequenceDiagram
    actor User
    participant UI as ui.App
    participant Pick as music.Pick
    participant Lib as Library
    participant P as Player
    participant M as mpv, or the browser
    participant R as reporter

    User->>UI: Enter
    UI->>Pick: copies of the album, preference
    Pick->>Lib: Tracks(albumID)
    Lib-->>Pick: tracks
    Pick-->>UI: tracks of the best copy
    UI->>P: Play(tracks, 0)
    P->>M: start, unless it runs
    P->>Lib: Source(track 1)
    Lib-->>P: path or address
    P->>M: loadfile, replace
    M-->>P: start-file
    P->>Lib: Source(track 2)
    Lib-->>P: path or address
    P->>M: loadfile, append-play
    M-->>P: playback-restart
    P->>R: track 1 is playing
    loop while playing
        M-->>P: time-pos
        P-->>UI: Changed
    end
    Note over P: half of it or 4 minutes heard
    P->>R: track 1 was played
    M-->>P: end-file, eof
    M-->>P: start-file, track 2
    Note over P,M: the next track starts without a gap
```

## When a track fails

```mermaid
flowchart TD
    e["end-file, error"] --> out{"sound output?"}
    out -- yes --> stop["stop here,<br/>keep track and position"]
    out -- no --> ask{"does its library work?"}
    c["end-file, eof,<br/>long before the end"] --> ask
    s["no path or address"] --> kind{"library gone<br/>or login refused?"}
    kind -- yes --> stop
    kind -- no --> bad
    ask -- no --> stop
    ask -- "yes, cut off" --> once["try once more<br/>from the same place"]
    ask -- "yes, error" --> bad["count it as a failed track"]
    bad --> q{"third in a row?"}
    q -- no --> n["say so, play the next track"]
    q -- yes --> halt["stop"]
```

If the user chooses something else before a lookup ends, the player ignores its answer.

- **A stream that is cut off isn't a finished track.** mpv reports a normal end in that case, so the player compares the
  position with the length of the track.
- **A library is never switched off because of failures.** It keeps its list, and idelia tries it again.
- **A silent server** counts as unreachable after 15 seconds.

## Rules

1. **Services propose, idelia decides.** They name music. idelia finds it in the libraries, leaves out what the user
   dismissed, and spreads out the artists.
2. **Every suggestion carries its reason** as data.
3. **The screen never waits** for a library or a service.
4. **Nothing goes to a new service** until the user switches it on.
5. **An interface needs two users.** `music.Library` has music servers and folders behind it. A package with a single
   source gets no interface.
