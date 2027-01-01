# Tasks

## 1. Home and shuffle

- [x] 1.1 Play counts, choosing albums to rediscover. Verify: tests without network for each rule.
- [x] 1.2 Home screen, and going on in the middle of a track after a new start. Verify: end-to-end test, also with a silent server.
- [x] 1.3 Shuffle and repeat. Verify: player tests with the real mpv.
- [x] 1.4 Shuffle everything. Verify: end-to-end test with a server and a folder, across a new start, that no track comes twice.
- [x] 1.5 The user tries it. Verify: the user says what to change before the playlists.

## 2. Playlists

- [x] 2.1 Read, change and delete playlists, also in the fake server. Verify: client tests, including a read-only one.
- [x] 2.2 Playlist screen. Verify: end-to-end test; one with 10,000 tracks opens quickly and is shuffled as a whole.
- [x] 2.3 Mark several albums and tracks and add them together. Verify: end-to-end test across albums and the search, also with a server that fails.
- [x] 2.4 The user tries it.

## 3. Action menu

- [x] 3.1 Menu for albums, artists, tracks, queue and playlists. Verify: end-to-end test that it has every key of the help that applies.
- [x] 3.2 Make the server look for new files. Verify: end-to-end test with a new album, and with a user who isn't allowed to.
- [x] 3.3 Notice scans of the server. Verify: end-to-end test that the place in the list and the marks stay.
- [x] 3.4 ReplayGain. Verify: player test that measures how loud mpv plays each setting.
- [ ] 3.5 The user tries it.

## Closed

The user closed this change on 1 January 2027. What is not ticked was not confirmed by then.
