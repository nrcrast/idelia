re # Tasks

## 1. Pick an album and it plays

- [x] 1.1 Project: Go module, copied UI parts, checks on GitHub-style CI. Verify: `go vet`, `gofmt` and tests pass on Linux and macOS builds.
- [x] 1.2 Subsonic client: sign in, albums, tracks, search, stream address, reporting plays. Verify: tests against a fake server, including refused passwords, and that no error contains credentials.
- [x] 1.3 Player: start and control mpv. Verify: tests with a real mpv and silent files for next, seek, gapless order, a missing file, and no mpv left after a kill.
- [x] 1.4 UI: setup for one server, album list, tracks, now-playing bar, pause and next. Verify: end-to-end test from first start to a playing track.
- [x] 1.5 The user plays an album from Navidrome. Verify: the user hears it without gaps and says what to change before stage 2.

## 2. Local files and mixing

- [x] 2.1 Local library: scan, index, albums, search. Verify: tests for each scenario under "Local folders", and a scan of 10,000 generated files.
- [x] 2.2 Mixed library: merging, sorting, one library failing. Verify: tests for each scenario under "Separate and mixed views" and "The same album in several libraries".
- [x] 2.3 UI: switch views, library names on rows, add and remove libraries. Verify: end-to-end test with a fake server and a folder.
- [x] 2.4 The user tries both views with their own music. Verify: the user says what to change before stage 3.

## 3. The rest of the first version

- [x] 3.1 Artists, sorting albums, and search. Verify: tests for each scenario under "browsing".
- [x] 3.2 Queue: view, reorder, play next, keep between starts. Verify: tests for each scenario under "Queue" and "Tracks that can't be played".
- [x] 3.3 Report plays, seeking and volume. Verify: tests with a controlled clock for half, 4 minutes, seeking and skipping.
- [ ] 3.4 README and usage page. (The licence is GPL-3.0, added in stage 1.) Verify: keys and settings match the app.
- [ ] 3.5 Whole app. Verify: race tests, both platforms build, `openspec validate first-player --strict` passes, and a search of files and history finds no personal details.
