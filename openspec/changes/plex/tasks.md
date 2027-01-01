# Tasks

Each part works by itself and is tried by the user before the next one starts.

## 1. In the terminal

- [ ] 1.1 The open questions of the design, on the user's server with their consent. Verify: the answers are in the design.
- [ ] 1.2 A stand-in for a Plex server and plex.tv. Verify: it refuses calls that aren't documented, and its answers have the shape of the real ones.
- [ ] 1.3 The key, the code and renewing. Verify: tests of renewing early, after the end, without plex.tv, by several requests at once, and after the user took the access back; the signature is checked by the stand-in.
- [ ] 1.4 `internal/plex`: albums, tracks, search, files, covers, plays. Verify: tests with 5,000 albums, pages, files that are gone, 503 with a time to wait, and no access in any error.
- [ ] 1.5 Loudness. Verify: tests of the values by track and album; levels compared with a measurement of the same files.
- [ ] 1.6 Signing in: the screen with the code, choosing a server and a library, an address typed by hand. Verify: end-to-end tests, also with a code that runs out, no server, several servers, and plex.tv not answering.
- [ ] 1.7 A Plex library beside others. Verify: an end-to-end test with an album that is also in a Subsonic library and a folder.
- [ ] 1.8 The user tries it.

## 2. The extras

- [ ] 2.1 Playlists; smart ones only play. Verify: the tests that the Subsonic client has, and one that was changed elsewhere meanwhile.
- [ ] 2.2 Similar artists for radio and the lists of new music. Verify: tests, also with an artist that Plex doesn't know.
- [ ] 2.3 Lyrics, random tracks, looking for new files, and noticing scans. Verify: tests, and the end-to-end tests of these with Plex.
- [ ] 2.4 The user tries it.

## 3. The idelia server

- [ ] 3.1 The server signs in to Plex with a key of its own; a paired device shows its code. Verify: the key and the access are in no answer and no output, and isn't used at another address.
- [ ] 3.2 The page's calls answered from a library. Verify: each allowed call with Plex, a part of a file, and the existing tests unchanged for Subsonic.
- [ ] 3.3 The first screen of the page asks for a code if the server plays from Plex. Verify: a test.
- [ ] 3.4 Lists and plugins with a Plex library. Verify: tests.
- [ ] 3.5 A security review, with its findings dealt with.

## 4. Result

- [ ] 4.1 The docs: Plex in Start, Using, Server and Architecture; what plex.tv learns; taking the access back. Verify: links and pictures are checked.
- [ ] 4.2 The user tries it from the NAS and in the browser.
