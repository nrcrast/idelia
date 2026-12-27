---
title: Components today
nav_order: 2
---

# Components today

What is in the code now. [Planned components](planned.md) shows where it should
go.

1. TOC
{:toc}

## Packages

An arrow means "imports". `subsonictest`, a small server for the tests, isn't
shown.

```mermaid
flowchart TD
    main["cmd/idelia<br/>starts the program"]
    app["app<br/>puts the parts together"]
    ui["ui<br/>screens, keys, settings, setup"]
    widgets["ui/treelist · panel · actionbar · theme"]
    player["player<br/>queue, mpv, play counting"]
    subsonic["subsonic<br/>Navidrome and others"]
    local["local<br/>folders"]
    config["config<br/>settings file"]
    music["music<br/>albums, tracks, merging,<br/>the Library interface"]

    main --> app
    main --> config
    app --> ui
    app --> player
    app --> subsonic
    app --> local
    app --> config
    app --> music
    ui --> widgets
    ui --> player
    ui --> subsonic
    ui --> local
    ui --> config
    ui --> music
    player --> music
    subsonic --> music
    local --> music
```

`ui` imports `subsonic` and `local` only for the setup screen, which checks an
address or a folder.

## Main types

```mermaid
classDiagram
    direction TB
    class App {
        ui package
        -shelves: list of shelf
        -albums: merged list
        -twins: server copies of local albums
        -tracks: by album and copy
        +Update(msg)
        +View()
    }
    class shelf {
        -albums: list of Album
        -loading, err
    }
    class PlayerInterface["ui.Player"] {
        <<interface>>
        +Play(queue, start) error
        +Jump(i) error
        +Add(tracks, next)
        +Move(i, by) int
        +Remove(i)
        +TogglePause() error
        +Next() / Previous()
        +Seek(by) / ChangeVolume(by)
        +State() / Queue() / Changed()
    }
    class Player["player.Player"] {
        -queue: list of item
        -cur: item
        -entries: item by mpv's ID
        -meter: how much was heard
        +Saved() / Close()
    }
    class process {
        mpv and its connection
        -send(reply, command)
        -messages()
        -close()
    }
    class sources {
        app package
        -libs: Library by name
        -source(track) string
        -report(track, played) error
    }
    class Library["music.Library"] {
        <<interface>>
        +Name() / Local()
        +Albums(ctx, show) error
        +Tracks(ctx, albumID) list
        +Search(ctx, text) list
        +Source(track) string
    }
    class Client["subsonic.Client"] {
        +Ping(ctx)
        +Playing(ctx, trackID) error
        +Played(ctx, trackID) error
    }
    class Folder["local.Library"] {
        -files: index
        +Forget()
    }

    App "1" *-- "many" shelf
    App --> PlayerInterface
    PlayerInterface <|.. Player
    shelf --> Library
    Library <|.. Client
    Library <|.. Folder
    Player "1" *-- "0..1" process
    Player --> sources : functions Source and Report
    sources --> Library
```

- The screens and `sources` each keep their own list of libraries.
- `player` knows nothing about libraries. `app` gives it two functions.

## What runs at the same time

```mermaid
flowchart TD
    loop["Screen loop<br/>Update and View"]
    state[("Player<br/>one lock")]
    mpv["mpv<br/>its own process"]
    listen["mpv listener"]
    rep["play reporter"]
    tasks["loaders, one per library,<br/>and short tasks: tracks, search"]
    srv["Navidrome"]

    loop -- "Play, Next, State" --> state
    state -- "Changed" --> loop
    state -- "commands" --> mpv
    mpv -- "events" --> listen
    listen -- "updates" --> state
    state -- "waiting reports" --> rep
    rep -- "playing, played" --> srv
    loop -- "starts" --> tasks
    tasks -- "albums, tracks" --> loop
    tasks --> srv
```

Every box except mpv and Navidrome is part of idelia. Everything that touches
the queue takes the player's one lock. Looking up a file's path happens under it
too, which is how a hanging network drive can freeze the screen.

## Playing an album

```mermaid
sequenceDiagram
    actor User
    participant UI as ui.App
    participant Pick as music.Pick
    participant Lib as Library
    participant P as Player
    participant M as mpv
    participant R as reporter

    User->>UI: Enter
    UI->>Pick: copies of the album, preference
    Pick->>Lib: Tracks(albumID)
    Lib-->>Pick: tracks
    Pick-->>UI: tracks of the best copy
    UI->>P: Play(tracks, 0)
    P->>M: start, unless it runs
    P->>Lib: Source(track 1), through app
    Lib-->>P: path or address
    P->>M: loadfile, replace
    M-->>P: start-file
    P->>Lib: Source(track 2)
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
    Note over P,M: mpv went on by itself, without a gap
```

## When a track fails

```mermaid
flowchart TD
    e["mpv: end-file, error"] --> f["count it as a failed track"]
    s["no path or address"] --> f
    f --> q{"third in a row?"}
    q -- no --> n["say so, go on with the next track"]
    q -- yes --> stop["stop at this track"]
    c["stream cut off"] --> eof["mpv: end-file, eof"] --> next["treated as finished:<br/>next track, no message"]
```

A server that is down and a broken sound output look the same as a damaged
file here. That is the main thing the plan changes.
