<img src="docs/assets/logo.svg" width="96" height="96" alt="The logo of idelia: a phonograph horn in the shape of an i">

# idelia

A music player for the terminal and the browser. It plays from
any music server with the Subsonic API, such as [Navidrome](https://www.navidrome.org),
and from [Plex](https://www.plex.tv). In a terminal, it also plays from folders on your computer. Show each library by
itself, or all of them as one.

![idelia: an album is found and played, then its cover, the queue and the lyrics](docs/assets/screens/play.svg)

It is at an early stage.

- **Try it in a browser:** [idelia.cra.st](https://idelia.cra.st) needs no installation.
- **Several devices:** an optional [server](https://idelia.cra.st/docs/server) shares your
  wishes, stations and suggestions between them, and has the web player, too.
- **Documentation:** [architecture](https://idelia.cra.st/docs/architecture), and
  [everything else](https://idelia.cra.st/docs/).

## Install in a terminal

idelia runs on Linux and macOS, and needs [mpv](https://mpv.io) to play.

    git clone https://github.com/nrcrast/idelia
    cd idelia
    make build
    bin/idelia

The first start asks for a server, Plex or a folder. The password itself isn't saved, but
`~/.config/idelia/config.yaml` then gives access to your music: keep it to
yourself.

## Albums in several places

With more than one library, an album that is in several of them is listed once.
"Preferred copy" in the settings (`s`) says which copy plays:

- **Lossless** (default): the lossless copy, such as FLAC. If the copies are equal,
  the one on this computer.
- **This computer**
- **Server**

`c` changes to another copy of the album you are looking at.

## Suggestions

Press `7` for music you don't have, with reasons, a wishlist and links to Qobuz. The same as
commands:

    idelia suggest --user NAME   # your ListenBrainz user name, only the first time
    idelia suggest               # artists you may like and don't have
    idelia suggest --new         # new releases by artists you like, and similar ones
    idelia suggest --tracks      # 25 tracks for this week, by artists you don't know
    idelia suggest --tracks --last-week   # last week's again

This needs an account at [ListenBrainz](https://listenbrainz.org) that your plays
go to. Many music servers can send them there; Plex needs another program for that. No token is needed. ListenBrainz learns the
user name and which artists are looked up, and nothing is asked before you give
the name.

`--taste 1` to `5` goes from what you played lately to what you played in the
past, `--fame 1` to `5` from famous artists to rare ones. `idelia suggest --help`
lists the rest. [How it works](https://idelia.cra.st/docs/how-suggestions-work).

## Keys

Enter plays, Space pauses, `a` adds to the queue, `/` filters, `1` to `7` change
the screen, `.` shows what can be done, and `?` shows all keys. [The guide](https://idelia.cra.st/docs/home)
explains the rest.

## Contributing

Reports, ideas and code are welcome. `make demo` starts idelia with an invented library, without a music server. See
the [guidelines](CONTRIBUTING.md).

## Licence

[GPL-3.0](LICENSE)
