# Tasks

"By hand" needs a desktop browser, which the machine used for development doesn't have. The user does these, or they run on another machine.

## 1. A page that starts

- [x] 1.1 A branch with the patched copies of Bubble Tea v1 and the clipboard library. Verify: idelia's screens compile for the browser, and all tests of the terminal version still pass.
- [x] 1.2 A program for the browser and a page with xterm.js, served from `localhost` by one command. Verify by hand: the first screen, typing, the mouse and another window size, in Chrome and Firefox.
- [x] 1.3 Settings and login in the tab only, no choice of folders, and the content security policy. Verify: test that a folder isn't offered; by hand, that the login is gone in a new tab.

## 2. Reaching a server

- [x] 2.1 Signing in and listing albums over HTTPS. Verify by hand: with Navidrome's demo server, then with the user's NAS over Tailscale Serve.
- [ ] 2.2 A transport for plain HTTP at home, and what is said before connecting. Verify: tests of the advice for each kind of address and browser; by hand, with the page over HTTPS and a server with only HTTP, in Chrome, Edge and Firefox, also with the permission refused.

## 3. Sound

- [x] 3.1 A stand-in for mpv with two `<audio>` elements. Verify: the player's tests for the queue, failures and counted plays pass against a fake of the browser's side; by hand, playing, pausing, seeking and volume.
- [x] 3.2 Tracks decoded beforehand, with the limit of 10 minutes. Verify: tests of what is loaded and dropped when the queue changes; by hand, an album that runs together, in FLAC and in MP3, in both ways, also with the tab hidden.
- [x] 3.3 ReplayGain values from the server. Verify: tests with values, without them, and with 0 dB and a peak of 1.
- [x] 3.4 ReplayGain in the browser. Verify: tests that each setting gives the expected volume, also with a peak that would clip; by hand, against the terminal version with the same tracks.

## 4. Result

- [ ] 4.1 An hour of playing with the user's real library. Verify: memory after 10 and 60 minutes, for both ways of changing tracks, is written down.
- [ ] 4.2 The user tries it for a few days.
- [x] 4.3 The result: an answer to each question in the design, the keys that don't work, and what the `Engine` interface needs. Verify: `result.md` in this change ends with a decision to go on or not.

## Closed

The user closed this change on 1 January 2027. What is not ticked was not confirmed by then.
