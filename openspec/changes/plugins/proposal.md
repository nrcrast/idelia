# Plugins

## Why

What the user wants reaches other programs only by a command that the server starts, and nothing comes back.
In a container that command can't be SSH any more, and idelia can't say whether a wish is being looked for, on
its way, or can't be found.

## What Changes

- `idelia pair --plugin` pairs a plugin, a program of the user's own. It names the permissions that it needs, and its key
  opens only the calls for those. There is one permission so far, `wanted`, for the two calls below.
- `GET /api/wanted` says what is wanted: what `hand_over` gives a command today. It can wait for news.
- `PUT /api/fetched` takes how far each thing is.
- The New screen and Home show that beside tracks and wishes, on all devices and in the web player.
- `docs/plugins.md` describes both calls for anyone who writes such a program.

`hand_over` stays as it is. Not in this change: a program that fetches. idelia names none and comes with none.

## Capabilities

### New Capabilities

- `plugins`: telling other programs what is wanted, and showing how far they are.

### Modified Capabilities

None.

## Impact

- `internal/server`: the two calls, and keys with permissions. `internal/app/keeper.go` keeps both sides.
- `internal/suggest`: the states. `internal/share`, `internal/member`: they come with a sync.
- `internal/ui`: notes on rows, and syncing every minute while the New screen is open.
- Devices and servers of different versions still understand each other; an older one shows no states.
