# Design

## Context

`idelia hub` already combines changes (`internal/hub`), makes lists and keeps its state in `hub*.json`
(`internal/app/hub.go`). Computers keep a copy and waiting changes (`internal/app/shared.go`). Only the way in
between is SSH. The plan for all steps is a server that also serves the web player and tells other programs
what is wanted; this is the first step.

## Decisions

**The hub's code does the work.** `internal/server` has HTTP, pairing, devices and the schedule. What it keeps
and how lists are made is behind an interface, and is the hub's code in `internal/app/keeper.go`. The hub
itself goes. A database was considered; one user's wishes fit in a small file that is written
in one step.

**The same messages.** `POST /api/sync` has the hub's request and reply, with two more fields: the server's ID,
and whether lists are being made.

**Lists are made after the answer.** They take minutes, and proxies such as a Synology's end a request after
one. One worker makes them, hourly and when asked. While it does, the replies say so, and idelia asks again
after a few seconds.

**Another ID means joining again.** The device then sends all it has, marked as "from before", which never wins
over what the server knows. That makes a lost volume harmless.

**Codes** have 8 characters without look-alikes, about 40 bits, with 5 attempts. `idelia pair` writes the
code's hash into the data folder, and the running server reads it there; no second port or socket is needed.

**Keys are kept as they are,** not hashed, in a file only the server can read. The web player will sign in to
the server as to Navidrome, with a hash of key and salt, and checking that needs the key. The file next to it
has Navidrome's login, so hashing would protect little.

**A login belongs to its address.** A device can change a library's address only by sending the login again.
Otherwise any paired browser could have the server send Navidrome's login to an address of its choice.

**Devices don't trust each other's data.** Texts lose control characters when they arrive, on both sides. A link
from another device opens only if it is a Qobuz page. Asked where the server finds Navidrome, idelia suggests
its own address, not the one that the server has.

**The address as the server sees it.** Inside a container, `localhost` is the container. idelia first tries its
own address there, and asks for another only if that fails.

**Changing over while idelia runs.** All that differs between working alone and with a server is a handful of
functions that the screens call. Pairing and leaving swap them.

**No HTTPS in the server.** `tailscale serve` or a reverse proxy does it better. idelia warns about an address
without HTTPS, as it does for Navidrome.

**The image** has nothing but the program, certificates and time zones, and doesn't run as root. It has no mpv.

## Risks

- **It listens on the network.** Few calls are open, sizes and times are limited, and everything else needs a
  key. A security review comes before publishing.
- **A user reads "server" as Navidrome.** The screens say "idelia server".
- **Two programs on one data folder.** The hub's file locks stay.
- **Handing over.** Until programs can ask the server what is wanted, a `hand_over` in its `config.yaml` works.
  The next change replaces it, so it isn't in the docs.
