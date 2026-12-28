---
title: Planned components
nav_order: 4
---

# Planned components

Nothing on this page is built yet. Names and signatures are proposals. The
reasons are in the [architecture proposal](architecture.md), the current state
in [components today](components.md).

1. TOC
{:toc}

## What comes next

In this order:

1. **A review of the whole interface.** Every screen at several sizes: what is unclear,
   inconsistent or bare.
2. **A design for the layout**, as a proposal with mockups. Among its questions: a view of
   its own for what is playing, how keys are found, how wide and small windows are used,
   and what is shown while loading, when a list is empty, and when something fails.
3. **The new layout**, then **lyrics and cover art** in the places designed for them, then
   smaller polish. Terminals differ in how they show pictures, so covers have to be
   optional.

The review comes before lyrics and covers because both need room on the screen.

Later: **media keys**, to play, pause and skip while another window is in front. On Linux
this goes through MPRIS and needs a desktop that passes the keys on; macOS needs code of
its own.

## Packages

An arrow means "imports". Dashed boxes are new.

```mermaid
flowchart TD
    app["app<br/>puts the parts together,<br/>table of library kinds"]
    ui["ui<br/>one part per screen"]
    catalog["catalog<br/>libraries, merging, search"]
    plays["plays<br/>counting, unsent plays"]
    player["player<br/>queue, failure rules"]
    engine["engine<br/>the Engine interface"]
    mpv["engine/mpv"]
    subsonic["subsonic"]
    local["local"]
    music["music<br/>types, merging, interfaces"]

    app --> ui
    app --> mpv
    app --> subsonic
    app --> local
    ui --> catalog
    ui --> player
    plays --> catalog
    catalog --> music
    player --> engine
    player --> music
    mpv --> engine
    subsonic --> music
    local --> music
    app --> plays

    classDef new stroke-dasharray: 5 5,stroke-width:2px
    class catalog,plays,engine,mpv new
```

- `app` also imports the packages in the middle, to connect them; those arrows
  are left out.
- `ui` no longer knows which kinds of library exist, and `player` no longer
  knows about mpv.

## Libraries and their optional parts

```mermaid
classDiagram
    direction TB
    class Catalog {
        +Albums(view, order) list
        +Tracks(ctx, album) list
        +Search(ctx, text) list
        +Copies(track) list
        +Status(library)
        +Changed()
    }
    class Library {
        <<interface>>
        +Name() / Local()
        +Albums(ctx, show) error
        +Tracks(ctx, albumID) list
        +Search(ctx, text) list
        +Source(ctx, track) string
    }
    class Plays {
        <<interface>>
        +Playing(ctx, trackID) error
        +Played(ctx, trackID, at) error
    }
    class Playlists {
        <<interface>>
        +Playlists(ctx) list
        +PlaylistTracks(ctx, id) list
        +CreatePlaylist(ctx, name, tracks) error
        +AddToPlaylist(ctx, id, tracks) error
        +ReplacePlaylist(ctx, id, was, now, gone) error
        +RenamePlaylist(ctx, id, name) error
        +DeletePlaylist(ctx, id) error
    }
    class Similar {
        <<interface, stage 5>>
        +Similar(ctx, seed, count) list
    }
    class Subsonic["subsonic.Client"]
    class Folder["local.Library"]
    class ListenBrainz["listenbrainz, stage 6"]

    Catalog "1" o-- "many" Library
    Library <|.. Subsonic
    Library <|.. Folder
    Plays <|.. Subsonic
    Playlists <|.. Subsonic
    Similar <|.. Subsonic
    Similar <|.. ListenBrainz
```

A library that can't be reached returns an error that says so, apart from
"refused" and "not found".

## Player and engine

```mermaid
classDiagram
    direction TB
    class Player {
        -queue: list of item
        -cur: item
        +Play(queue, start) error
        +Next() / Previous() / Seek(by)
        +State() / Changed()
    }
    class Engine {
        <<interface>>
        +Play(id, source, from) error
        +Prepare(id, source)
        +PrepareNothing()
        +Pause(on) / Seek(to) / Volume(v)
        +Stop() / Close()
        +Events() channel
    }
    class Event {
        id: which track
        kind: opened, audible, waiting,
        moved on, position, jumped,
        ended, all heard, output, died
        position, length
        failure: Failure
        output: device, format
    }
    class Failure {
        <<enumeration>>
        None
        BadTrack
        Unreachable
        Refused
        OutputFailed
        Died
    }
    class MPV["mpv.Engine"] {
        -entries, early starts
        -process and connection
    }
    class Memory["memory engine, for tests"]
    class Own["own engine, maybe later"]
    class Recorder["plays.Recorder"] {
        +Playing(track)
        +Heard(track, at)
        -unsent: on disk
    }

    Player --> Engine
    Player --> Recorder : a track is playing, was heard
    Engine ..> Event
    Event --> Failure
    Engine <|.. MPV
    Engine <|.. Memory
    Engine <|.. Own
```

## Going from one track to the next

```mermaid
sequenceDiagram
    participant C as Library
    participant P as Player
    participant E as Engine
    participant M as mpv

    P->>C: Source(track 1), without holding the lock
    C-->>P: address
    P->>E: Play(1, address, from 0)
    E->>M: loadfile, replace
    M-->>E: start-file
    E-->>P: opened 1
    P->>C: Source(track 2)
    C-->>P: address
    P->>E: Prepare(2, address)
    E->>M: loadfile, append-play
    M-->>E: playback-restart
    E-->>P: audible 1
    M-->>E: end-file, eof
    E-->>P: ended 1, no failure
    M-->>E: start-file
    E-->>P: moved on to 2
    Note over E,M: only the engine knows mpv's IDs and messages
```

If the queue changes while an address is looked up, the answer is dropped and
the new next track is prepared.

## Navidrome disappears in the middle of an album

```mermaid
sequenceDiagram
    actor User
    participant UI as Screens
    participant P as Player
    participant E as Engine
    participant N as Navidrome

    P->>E: Play(4), Prepare(5)
    E->>N: read track 4
    N--xE: connection lost
    E-->>P: ended 4 at 1:10 of 4:02
    Note over P: far too early, so not finished:<br/>unreachable
    P-->>UI: stopped at track 4, 1:10,<br/>Navidrome can't be reached
    alt the album is also in a folder
        UI-->>User: offer the local copy
    else
        User->>UI: Space, when the server is back
        UI->>P: TogglePause()
        P->>E: Play(4, address, from 1:10)
    end
```

## What the player does with a failure

```mermaid
flowchart TD
    ended["Engine: ended or died"] --> q{"which failure?"}
    q -- none --> early{"far from the end<br/>of the track?"}
    early -- no --> next["next track, or stop<br/>after the last one"]
    early -- "yes, cut off" --> halt
    q -- "bad track" --> three{"third in a row?"}
    three -- no --> skip["say so,<br/>play the next track"]
    three -- yes --> halt
    q -- "unreachable, refused,<br/>output failed, died" --> halt["stop here,<br/>keep track and position,<br/>say what went wrong"]
    halt -- "Space" --> again["play from the same place"]
```

A track without an address goes the same way: the library's error says whether
it is a bad track, unreachable or refused.

## Counting a play

```mermaid
flowchart TD
    heard["Player: half of it<br/>or 4 minutes heard"] --> rec["plays.Recorder"]
    rec --> disk[("unsent plays<br/>track and time")]
    disk --> from{"where is the<br/>track from?"}
    from -- "a server" --> send["Plays.Played<br/>with the time"]
    from -- "a folder" --> twin{"Catalog: does a<br/>server have it?"}
    twin -- yes --> send
    twin -- no --> drop["nothing to count,<br/>remove it"]
    twin -- "list not loaded yet" --> wait["keep it, try later"]
    send -- counted --> done["remove it"]
    send -- "can't be reached" --> wait
    wait --> disk
```

A play is written down first and sent afterwards, so closing idelia or losing
the server doesn't lose it.
