# A hub for several computers

## Why

Wishes, "not interested", stations, settings for suggestions and the week's list are kept on the computer where they were made. With two computers there are two wishlists and two lists for the same week, and a new list only comes when idelia is opened.

## What Changes

- **`idelia hub`:** the same program without screens, on a computer that is always on, such as a NAS. It keeps what the user's computers share, and makes the week's list on a schedule.
- **Syncing over SSH:** each idelia sends its changes and gets the shared state back. It keeps a copy, and works without the hub.
- **Joining:** what a computer already has is added to what the hub has.

Not included: a server that listens on the network, several users on one hub, and sharing the queue, volume or theme.

## Capabilities

### New Capabilities

- `hub`: shared wishes, reactions, stations, settings and lists.

## Impact

- New commands `idelia hub sync` and `idelia hub run`; new setting `hub` with the command that reaches it.
- `internal/app` (saving reactions, stations and weeks), `internal/suggest`, `internal/config`, `internal/ui/discover.go`, `internal/ui/stations.go`.
- The hub's computer needs a config with the libraries, and so a login to the music server.
- Without the setting nothing changes.
