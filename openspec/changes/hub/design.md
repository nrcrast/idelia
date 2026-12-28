# Design

```mermaid
flowchart LR
    a["idelia<br/>desktop"] -- "changes, SSH" --> hub
    b["idelia<br/>laptop"] -- "changes, SSH" --> hub
    hub["idelia hub<br/>wishes, reactions, stations,<br/>settings, week's list"]
    hub -- "what is owned" --> server["Navidrome"]
    hub -- "lists" --> lb["ListenBrainz"]
    hub -- "hand over" --> cmd["a command<br/>of the user's"]
```

## Decisions

- **No server.** idelia starts `ssh nas idelia hub sync` and talks JSON with it. The login exists already, nothing listens on the network, and there is no further password.
- **Each thing has one owner.** The hub owns what is shared and is the only one to write it. The queue, volume, theme and which copy to prefer stay with each computer; play counts and playlists are Navidrome's.
- **Changes, not everything.** A computer sends "add this wish", so an empty wishlist can't erase another's.
- **The later change to one thing wins,** by its time. Each change has an ID, so that sending it twice does nothing. The hub refuses times more than five minutes ahead of its own clock, by using its own time for them.
- **Removed things are remembered** for a year. A computer that was off for months can't bring back an old wish with an old change.
- **Waiting changes are on the disk** until the hub has confirmed them.
- **One at a time.** The hub locks its state while it reads and writes, and replaces files as a whole.

```json
{ "version": 1, "computer": "desktop", "have": "2026-12-27T05:00:12Z",
  "changes": [{ "id": "7f3a…", "at": "2026-12-27T20:14:05Z", "do": "wish", "wish": { "Artist": "…", "Album": "…" } }] }
```

```json
{ "version": 1, "done": ["7f3a…"],
  "shared": { "Reactions": {}, "Stations": [], "Suggestions": {} },
  "made": "2026-12-27T05:00:12Z", "lists": {}, "trouble": "" }
```

Changes: `wish`, `unwish`, `hide`, `unhide`, `know`, `unknow`, `skip-release`, `unskip-release`, `station`, `remove-station`, `setting`. An unknown one is kept by the computer and reported, as the hub may be older. `lists` are only sent if the computer has others, which it tells with `have`.

- **Joining** sends what a computer has as changes from long ago: they add what the hub doesn't know, and win over nothing. The computer's lists of earlier weeks go along, so that no song comes twice.
- **Lists right away** if a computer changes the settings, joins an empty hub, or asks for it. Otherwise only `run` makes them.

```yaml
hub: [ssh, nas, idelia, hub, sync]
```

- **`idelia hub run`** makes the lists if they are due, removes wishes that are owned, and hands over without anything owned. A scheduled task starts it every hour. The services are asked once a day, and again an hour later if that failed. After a sync that changed something, the hub hands over as well.
- **With a hub, idelia doesn't make lists.** It would ask ListenBrainz twice and get a different week.

## Risks

- **A wrong clock** on a computer can make its changes win or lose wrongly. The limit above catches clocks that are ahead.
- **Different versions** of idelia on the computers and the hub. The message has a version, and the error says which side to update.
- **The login on the hub's computer:** its config is readable by its owner only, as everywhere.
