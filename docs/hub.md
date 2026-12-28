# A hub for several computers

Without a hub, each computer has its own wishlist, stations and list of the week, and
a new list only comes when idelia is opened. A hub is the same program on a computer
that is always on, such as a NAS. It keeps these things for all your computers and
makes the lists on a schedule. You reach it over SSH; nothing listens on the network.

| Shared | Stays on each computer |
| --- | --- |
| wishlist, "not interested", "I know this artist" | queue and volume |
| stations | theme, order, which copy to prefer |
| settings of new music, and its lists | libraries and logins |

## Setting up

1. **SSH without a password** from each computer to the hub's, with a key. Try it:
   `ssh nas true` has to end without a question.
2. **The program** on the hub's computer. `make linux` builds `bin/idelia-linux-amd64` for
   a 64-bit Intel or AMD computer. Copy it there, for example to `~/.local/bin/idelia`.
3. **A config** there, in `~/.config/idelia/config.yaml`, with your libraries as on your
   computer, and your ListenBrainz user name. It has a login, so nobody else may read
   it: `chmod 600 ~/.config/idelia/config.yaml`.

   ```yaml
   listenbrainz: NAME
   libraries:
     - name: Music
       type: subsonic
       url: http://localhost:4533
       user: ...
       salt: ...
       token: ...
   # suggestions:
   #   hand_over: [/path/to/a/program, argument]
   ```

   If something is [handed over](usage.md#handing-suggestions-over), the hub does it. The command in the
   computers' configs isn't used any more.
4. **A first run** there: `~/.local/bin/idelia hub run`. It takes a minute or two.
5. **A scheduled task** for the same command, every hour, as the user who has the
   config. ListenBrainz is still asked only once a day; the other runs are for when
   something couldn't be reached. On a Synology: Control Panel, Task Scheduler, Create,
   Scheduled Task, User-defined script. With cron: `0 * * * * $HOME/.local/bin/idelia hub run`.
6. **On each computer,** quit idelia, add this to its config, and start it again:

   ```yaml
   hub: [ssh, nas, .local/bin/idelia, hub, sync]
   ```

What a computer already has is added to what the hub has. Settings of new music are
taken from the first computer that changed them.

## In use

- idelia syncs at the start, a few seconds after a change, and every 15 minutes.
- Without a connection it goes on with its copy, and sends your changes later.
- If two computers changed the same thing, the later change wins.
- `r` on the screen for new music has the hub make new lists.
- What the hub has trouble with is shown in idelia.

The hub keeps its things in `~/.local/state/idelia/`, in files that begin with `hub`. To
stop using it, take `hub:` out of the config. Your computer keeps what it had last.
