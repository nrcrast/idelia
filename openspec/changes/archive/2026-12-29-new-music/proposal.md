# New music

## Why

`idelia suggest` finds good music, but a command is easily forgotten, and nothing can be done with what it prints.

## What Changes

- **A screen for new music:** the week's tracks, new releases, new artists, each with its reason, and some of it on Home.
- **Answers:** wishlist, known already, not interested; each can be taken back.
- **Opening** in Qobuz, in the browser.
- **Settings** for the lists, shared with the command.

## Capabilities

### New Capabilities

- `new-music`: lists of music the user doesn't have, and what can be done with it.

## Impact

- The command and the interface share answers, weekly lists, settings and reactions.
- New files in the state folder: `reactions.json`.
- With a ListenBrainz user name in the config, idelia asks ListenBrainz once a day by itself.
