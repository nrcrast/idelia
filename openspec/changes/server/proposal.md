# A server instead of the hub

## Why

The hub is started over SSH and by a scheduled task. A browser can't do that, setting it up takes keys, a
copied program and a config written by hand, and nothing can ask it how things are going. A program that is
always on in a container solves all three, and is what the web player and programs that fetch music need next.

## What Changes

- `idelia serve` keeps what the user's devices share and makes the lists every hour as needed. It does what
  `idelia hub` does, over HTTP.
- `idelia pair` shows a code. With it, a device gets a key of its own, which can be withdrawn.
- In idelia: Settings has a row for the server, to pair, to tell it about Navidrome and ListenBrainz, to pair
  more devices, and to stop using it. No file is edited and nothing has to be started again.
- A container image for amd64 and arm64, with an example for Docker Compose.
- **BREAKING**: `idelia hub`, the `hub:` setting and sharing over SSH are gone, without a way to move over. The
  hub was never in use on the NAS, and the user wants no compatibility here.

Not in this change: the web player, music through the server, and telling other programs what is wanted.

## Capabilities

### New Capabilities

- `server`: sharing between devices through a server at home: pairing, access, syncing, lists, setup.

### Modified Capabilities

None. The change `hub` wasn't archived; its proposal is taken out, too.

## Impact

- New `internal/server` (HTTP, pairing, devices, the schedule) and `internal/server/api` (messages, and the
  client that idelia uses).
- `internal/app`: the hub's work becomes the server's. `internal/hub` is `internal/share` now.
- `internal/config`: `server: {url, key}`. `internal/ui`: settings and texts.
- `Dockerfile`, `compose.yaml`, a workflow for the image, `docs/server.md` in place of `docs/hub.md`.
- Something listens on the network now, so `docs/server.md` says how to reach it safely.
