---
title: Architecture proposal
nav_order: 9
tab: Inside
---

# Architecture: a small core, plugins and a replaceable sound engine

Status: a proposal from December 2026, kept for its reasons. In it, "today" is the time before playlists, radio,
suggestions, the web player and the idelia server. The code has moved on since then:

- **Engine:** the web player needed a second one. It takes mpv's place behind a small interface in `player`, not
  behind the one proposed here.
- **Plays** that can't be sent are kept and sent later, as proposed.
- **Playlists, radio and suggestions** are built.
- **Catalogue:** the screens still do this work.
- **Plugins** now means something else in idelia: [programs of your own](plugins.md) that ask the idelia server.

[Components today](components.md) has diagrams of the current code.

## The idea

idelia's core plays music, draws the screens and makes the decisions.
Everything that knows about a particular service is a plugin behind a small Go
interface. The program that makes the sound is behind another one.

```
 screens      Home · Albums · Artists · Playlists · Search · Queue
    │
 core         catalogue        plays             player
              libraries,       what was heard,   queue, next, radio,
              merging,         where it counts,  what to do when
              search           unsent plays      something fails
    │             │                │                 │
 behind it    Library          Plays             Engine
              Navidrome,       Navidrome         mpv today,
              folders                            another later
```

An interface is added when a second thing needs it, not before.

## Plugins

| Interface | Question it answers | When | Who |
| --- | --- | --- | --- |
| **Library** | Which albums and tracks are there, and what does the engine open? | exists today | Navidrome, folders |
| **Plays** | This track is playing, or was heard. | now; today it is an unnamed part of `internal/app` | Navidrome |
| **Playlists** | Which playlists are there? Change one. | with playlists (stage 4) | Navidrome |
| **Similar** | What is like this artist, album or track? | with radio (stage 5) | Navidrome, then ListenBrainz |

Playlists and Similar are optional: a library either has them or it doesn't.

Weekly suggestions (ListenBrainz), connections between artists (MusicBrainz)
and links to Qobuz are ordinary packages. Each has a single source, so an
interface would only be guesswork. They get one when a second source appears.

One table lists the kinds of library: how to open one, what to ask when adding
it, and what to keep in the settings. Today this is spread over the setup
screen, `internal/app` and `internal/config`. A kind that this version doesn't
know is kept in the settings and marked, instead of stopping idelia at the
start as it does today.

Plugins by others, as WebAssembly modules, stay possible. They wait until
someone wants to write one: a public interface is hard to change afterwards.

### Rules

1. **Plugins propose, the core decides.** They name music. The core finds it in
   the catalogue, leaves out what was dismissed or just played, and spreads
   out artists.
2. **Every suggestion carries its reason** as data. The core writes the
   sentence. If nothing is known, it says only where the suggestion is from.
3. **The screen never waits for a plugin.** Every call has a time limit and
   can be cancelled. An answer that comes too late is dropped.
4. **A library is never switched off because of failures.** It is marked as
   unreachable, keeps its list, and is tried again. Similar music and
   suggestions may be left alone for a while after failing, each on its own.
5. **Secrets stay with their plugin.** They never appear in messages, logs or
   the arguments of a process. For built-in plugins this is a convention, not a
   barrier: the address of a track contains a login token and has to reach the
   engine, so engines must not log addresses.
6. **Nothing is sent to a new service until it is switched on**, with the
   service and the data named beforehand.

## When something fails

Failures have a kind, from the library or the engine, and the kind decides. This
is built, except where it says otherwise:

| What happened | What idelia does |
| --- | --- |
| **The track is bad:** missing, damaged, unknown format | Say so and play the next one. Stop after three in a row. |
| **The library can't be reached:** server or drive gone | Stop at this track and say which library. Playing again starts here. |
| **The login is refused** | Stop at this track and point to the settings. |
| **The sound output failed** | Stop at this track, keep the position, say which output. |
| **The engine died** | Stop at this track, keep the position. Playing again starts it anew. |

- **A stream that is cut off is not a finished track.** mpv reports a normal
  end in that case (checked with 0.40). So the player compares the position
  with the track's length. After an early end it asks the library whether it
  works. If not, it stops there. If so, it tries once more from the same place.
- **Another copy may help.** If the same album is also in a library that can be
  reached, idelia offers it but doesn't switch by itself. (Not built yet.)
- mpv would wait 60 seconds for a silent server. idelia makes that 15; a NAS
  waking its disks may need more.

## Sound engine

mpv is the first engine. Nothing outside the engine knows about mpv.

**Commands:** play a track from a position · prepare the next one, or none ·
pause · seek · volume · stop · close.

**Events**, each with the ID of the track it belongs to:

| Event | Why the player needs it |
| --- | --- |
| opened, then audible | They are different moments. Only "audible" reports that a track is playing. |
| waiting for data | Shown on the screen. |
| moved on by itself | mpv starts the prepared track without asking; that is what makes it gapless. |
| position, and jumped | Without knowing about jumps, skipping would count as listening. |
| ended, with the kind of failure if there was one | See the table above. |
| everything has been heard | The end of the last file is earlier than the end of the sound. |
| output is now: device and format | Shown on the screen. |

Answers that belong to an earlier track are dropped inside the engine. The
address of a track is looked up before the engine is called, never while the
player is locked, so a network drive that hangs can't freeze the screen.

If idelia is paused for a long time, the next track is prepared again before
playing goes on, in case its address has expired.

**Tests.** The queue and the failure rules are tested with a simple engine in
memory. A second set runs against every real engine: order, gaps, seeking,
missing files, nothing left running, and samples that come out unchanged.

### Playing through a DAC

Measured with mpv 0.40, written to a file: 16 bit at 44.1 kHz and 24 bit at 96
and 192 kHz come out with identical samples at 100% volume, and two tracks join
without a gap or a changed sample. mpv itself is good enough to start with.

What is planned:

- A setting for the **sound output**: the system's (default), or one device.
- **The path on the screen**, such as `FLAC 24/96 → device 24/96`. It says
  "unchanged" or "exclusive" only when idelia knows that, not because it was
  asked for.
- **Changing to 100% volume is dangerous with a headphone amplifier.** When an
  output with fixed volume is chosen, the music stops, idelia asks to turn the
  amplifier down first, and nothing starts by itself.
- If the chosen device is missing or busy, the music stops. This can only be
  promised for a device that idelia opens directly. PulseAudio and PipeWire
  may move the sound to other speakers without telling mpv.

How a device is used exclusively differs:

| System | Way | State |
| --- | --- | --- |
| macOS | mpv's exclusive mode (CoreAudio) | not tested |
| Linux, PipeWire | mpv's exclusive mode | not tested |
| Linux, ALSA | open the device directly; mpv ignores its exclusive setting here | not tested |

None of this can be tested without the DAC, so it waits for that and holds up
nothing else.

### Another engine later

Reasons would be DSD, crossfades, own processing, stronger proof of what
reached the device, or no mpv to install. It would best be a separate program,
as mpv is: a pause or crash in the interface can't interrupt the music then,
and it can be written in a language suited to audio.
[chilpa](https://github.com/vicrodh/chilpa) (Rust, MIT) has an engine that
could be a starting point.

ReplayGain is a setting of the player (`SetGain`), which mpv applies. Whether the
value of the track or of the album counts is given with each track. Other
processing, such as an equalizer, isn't designed here. It gets its place in the
interface when it is planned.

## Two jobs that leave the screens

**Catalogue.** Today the screen code loads the libraries, merges them, picks
copies and searches. Radio and suggestions would have to ask a screen for an
album. The catalogue does this work instead, and the screens show its results.

**Plays.** Which server counts a local track is decided today when the track is
queued. If the server's list isn't there yet, the play is lost. In future, one
place gets "this track was heard" and finds the server then.

Plays that can't be sent are kept on disk with their time and sent later, because
suggestions depend on this history. If a server counted a play but its answer got
lost, sending it again would count it twice. So before a second try, idelia asks
when the track was last played, and leaves it at that if the time is the same.

## What has to be added for the planned features

- **Albums need** genres, play count, last played and MusicBrainz ID. None of
  them reach the core today.
- **The folder index needs** genres and the MusicBrainz ID, so it gets a new
  version and is read again once.
- **Matching** goes by name today. It should use the MusicBrainz ID first.
- **Folders alone** have no play history, so "Rediscover" needs a server at
  first.

## What was learned from chilpa about suggestions

- Try sources of similar music in order and stop at the first that helps.
- Add about 25 tracks when 2 are left. Leave out the last 200 played. Don't ask
  twice about a track that brought nothing. Check dismissed items again just
  before adding.
- **Differently from chilpa:** go on from the first starting point, not from
  the last track in the queue. Otherwise a radio slowly drifts away.
- Group genres with the lists from MusicBrainz (CC0) and beets (MIT). In a test
  library they cover 75% of the genre tags on albums. About ten more entries,
  such as "Alternative" and "Indie", should bring that to about 90%.

## Order

1. **Small bugs, the kinds of failure, and the queue in two parts.** Done.
2. **Engine interface** with mpv behind it.
3. **Plays and catalogue** move out of the screens. The table of library kinds.
4. **Home and playlists**, then radio, then new music, as already planned.

Sound output is separate, once a DAC is at hand.

## Risks and unknowns

- **mpv versions.** Tested with 0.40 only. The oldest version that works has to
  be found out, written down and checked at the start.
- **wazero**, which the tag reader brings along, is a development version. That
  is one more reason not to build on it yet.
- **Step 2 changes the part that works best today.** The tests with the real
  mpv have to pass before and after, unchanged where possible.

## Decided against for now

| Idea from the first version | Why not |
| --- | --- |
| Seven plugin interfaces | Three of them would have had a single source |
| Pausing a plugin after three failures | Could have switched off the music library |
| A list of processing steps and engine abilities | Nothing planned needs them |
| Track addresses with headers and expiry for a possible Qobuz plugin | Links only is decided |
