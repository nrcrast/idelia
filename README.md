# idelia

A music player for the terminal. It plays from [Navidrome](https://www.navidrome.org)
and other servers with the Subsonic API. Playing local files is planned.

It is at an early stage.

## Install

idelia runs on Linux and macOS, and needs [mpv](https://mpv.io) to play.

    git clone https://github.com/nrcrast/idelia
    cd idelia
    make build
    bin/idelia

The first start asks for your server. The password itself isn't saved, but
`~/.config/idelia/config.yaml` then gives access to your music: keep it to
yourself.

## Keys

| Key | |
| --- | --- |
| Enter | play the album, or the album from this track |
| → ← | to the tracks and back |
| Space, n, p | pause, next, previous |
| / | filter the albums |
| r | reload |
| q | quit |

## Licence

[GPL-3.0](LICENSE)
