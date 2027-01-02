---
title: Settings
nav_order: 16
tab: Guide
---

# Settings

`s` shows the settings. `←` and `→` change one, and the text below explains it.

![The settings, in groups, with an explanation at the bottom](assets/screens/settings.svg)

## Colours

`s`, then "Colours", shows the themes. Each is shown at once when the cursor is on it;
Enter keeps it, Esc goes back to the one before.

## Covers

Covers come from the music server. For folders they are `cover`, `folder` or `front` with
`.jpg`, `.png`, `.webp` or `.gif`, or else the picture in the file itself. How they are
drawn is up to the terminal, or to "Covers" in the settings (`s`):

| Choice | |
| --- | --- |
| Automatic | the best that the terminal is known to support |
| Real pictures | for kitty and Ghostty |
| Coarse | two coloured pixels in each character; for any terminal with many colours, such as Apple's Terminal |
| Off | the room goes to the names |

`idelia covers` draws an example in each way, so that you can compare terminals. To
choose for one terminal only, set `IDELIA_COVERS` there to `pictures`, `coarse` or
`off`, for example with `export IDELIA_COVERS=coarse` in its profile. Inside tmux
covers are always coarse unless you choose otherwise.

## Window size

idelia works from 60 columns by 16 rows, and shows more in larger windows:

| Columns | |
| --- | --- |
| under 80 | one list; the other screens only by number, albums without their year |
| 80 to 99 | one list |
| 100 and more | albums beside their tracks, artists beside their albums, the cover beside the queue |
| 160 and more, with 24 rows | what plays, its cover and what is next in a column of its own, once there is something in the queue |

## Files

| Where | What |
| --- | --- |
| `~/.config/idelia/config.yaml` | settings; gives access to your music |
| `~/.local/state/idelia/` | the queue and your place in it, plays not yet counted, stations, suggestions, your wishlist and your answers, what was last sent to your own program |
| `~/.cache/idelia/` | what was read from folders, and up to 300 covers; can be deleted |
