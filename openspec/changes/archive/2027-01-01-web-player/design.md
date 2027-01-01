# Design

## Decisions

**The server speaks Subsonic to the page.** `/rest/` takes the few calls that idelia uses, checks the device and
asks Navidrome with the server's own login. `internal/subsonic.Client` and `<audio>` then work unchanged. The
user name in these calls is the library's name on the server, and the password is the device's key, sent as
salt and hash. Everything else in the call that could be a login is dropped.

**A fixed list of calls.** What isn't on it is refused, so a stolen key can't change users or delete music. An
address that a device sets up keeps its path as typed, and only answers that look like the API's are passed on,
so that a device can't read other things in the server's network. Navidrome's user name isn't part of the setup's
answer; its playlists still name their owner.

**An address with a hash can be copied** out of the browser. It only opens `/rest/`, not `/api/`, and ends when
the device's access is withdrawn.

**Streams have no time limit,** unlike the server's other answers. `Range` is passed on, for seeking.

**Other sites:** idelia.cra.st may call, and nobody else. A key is needed all the same.

**The page's files are in a folder** that the image brings along and `--web` names. They are generated, so having
them in the program would complicate every plain `go build`. Without them, the server says that it has no web
player.

**Syncing in a package of its own.** `member` moves out of `internal/app`, with a small interface for where its
copy is kept: a file, or the browser's storage.

**What a browser keeps.** Theme, volume, tuning, queue and the server's address are in `localStorage`. Key and
logins are in `sessionStorage`, or in `localStorage` with "Stay signed in". Signing out withdraws the key.

## Risks

- **All music goes through one more program** → it only copies; the image test plays a part of a file.
- **A page over plain HTTP at home** can be read by others there → as with Navidrome; the docs say so.
- **`localStorage` is readable by any script on the page** → the page allows scripts from itself only, and the
  key can be withdrawn.
