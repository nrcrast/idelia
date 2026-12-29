# Bubble Tea v2

## Why

idelia's screens are built with version 1 of Bubble Tea, Bubbles and Lip Gloss. Version 2 is where they are developed further, and it runs in a browser officially. The trial of idelia in the browser needs a patched copy of version 1 for that. soulterm needs the same move, and shares much of its interface code, so what is solved here is solved there too.

## What Changes

- Bubble Tea, Bubbles and Lip Gloss go from version 1 to version 2, all at once: they can't be mixed.
- idelia looks and works as before: the same screens, colours, keys, mouse, covers and speed.
- Whether the terminal is dark or light, and how many colours it has, is found out once at the start and handed on. Now the libraries look it up from anywhere.
- Notes on what had to change, for soulterm.
- Afterwards, the branch `web-trial` moves onto this and drops its patched copy of Bubble Tea.

Not part of this: new features of version 2, and the move of soulterm, which gets a change in its own repository.

## Capabilities

None. Nothing changes for the user, so the change has no specs (`skip_specs`).

### New Capabilities

### Modified Capabilities

## Impact

- 41 files with Go code, 10 of them tests: most of `internal/ui`, `internal/cover` and the end-to-end tests in `internal/app`.
- Dependencies: `charm.land/bubbletea/v2`, `bubbles/v2` and `lipgloss/v2` in place of the ones on GitHub, and `colorprofile` in place of `termenv`.
- `web-trial`: `third_party/bubbletea` goes. The small patch of the clipboard library stays, as Bubbles v2 still uses it.
