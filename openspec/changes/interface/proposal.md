# A better interface

## Why

idelia grew one screen at a time. The lists work, but everything in them looks equally important, what plays gets two lines, and wide windows only have wider gaps. A review of all screens at 80, 120 and 200 columns found this; its plain mistakes are corrected already.

## What Changes

- **Playing:** screen 6 shows what plays, with cover, and the queue beside it. Lyrics take the queue's place on request.
- **Home** has headings, and shows a few rows of each part.
- **Weight:** titles stand out, details step back, and only one cursor is bright.
- **Actions** open in a small window over the list. The bottom row names only the most useful keys.
- **Width:** wide windows show more, narrow ones drop what matters least.
- **Covers and lyrics,** where the terminal and the music have them.
- **Colour themes** can be chosen in the settings, and screens, keys and the progress bar can be clicked.

Keys stay as they are.

## Capabilities

### New Capabilities

- `interface`: how idelia looks and leads through its screens.

## Impact

- `internal/ui` and its parts; most end-to-end tests look at the screen, so some need new texts.
- Covers need a decoder for WebP (`golang.org/x/image`), and a cache on disk.
- `internal/subsonic` and `internal/local` get covers and lyrics. Nothing is asked from other services.
