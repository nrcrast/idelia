# idelia

A music player for the terminal. It plays from [Navidrome](https://www.navidrome.org)
and other servers with the Subsonic API, and from folders on your computer. Show
each library by itself, or all of them as one.

It is at an early stage.

How it is built, with diagrams: [cra.st/idelia](https://cra.st/idelia/).

## Install

idelia runs on Linux and macOS, and needs [mpv](https://mpv.io) to play.

    git clone https://github.com/nrcrast/idelia
    cd idelia
    make build
    bin/idelia

The first start asks for a server or a folder. The password itself isn't saved, but
`~/.config/idelia/config.yaml` then gives access to your music: keep it to
yourself.

## Albums in several places

With more than one library, an album that is in several of them is listed once.
The settings (`s`) say which copy plays:

- **Lossless first** (default): a lossless copy, such as FLAC, before a lossy
  one, such as MP3. Between equals, the files on this computer.
- **This computer first**
- **Server first**

`c` changes to another copy of the album you are looking at.

## Suggestions

    idelia suggest --user NAME   # your ListenBrainz user name, only the first time
    idelia suggest               # artists you may like and don't have
    idelia suggest --new         # new releases by artists you like, and similar ones
    idelia suggest --tracks      # 25 tracks for this week, by artists you don't know

This needs an account at [ListenBrainz](https://listenbrainz.org) that your plays
go to; Navidrome can send them there. No token is needed. ListenBrainz learns the
user name and which artists are looked up, and nothing is asked before you give
the name.

`--taste 1` to `5` goes from what you played lately to what you played in the
past, `--fame 1` to `5` from famous artists to rare ones. `idelia suggest --help`
lists the rest. [How it works](https://cra.st/idelia/recommendations).

## Keys

| Key | |
| --- | --- |
| Enter | play the album, or the album from this track |
| → ← | to the tracks and back |
| Space, n, p | pause, next, previous |
| v | show the next library, or all |
| c | another copy of the album |
| / | filter the albums |
| s | settings; add and remove libraries |
| r | reload |
| q | quit |

## Licence

[GPL-3.0](LICENSE)
