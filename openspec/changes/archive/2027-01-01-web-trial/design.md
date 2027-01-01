# Design

## Context

What was tried on 29 December 2026, in scratch copies:

| | Result |
|---|---|
| Packages without a screen or a player | compile for browsers as they are |
| Bubble Tea 1.3.11 | needs four small functions and a constant for browsers |
| The clipboard library of the text fields | needs two functions |
| idelia's own screens with these, without mpv | compile; the first screen is drawn in a WebAssembly runtime; 5 MB compressed |
| Navidrome's demo server | allows calls from other sites, also for parts of a stream |

No real browser was used yet.

## Goals / Non-Goals

**Goals:** answers to the questions below, with as little code as possible.

- Does it feel good to use, also with the keys that the browser keeps for itself?
- Can a track change without a gap, and does ReplayGain sound right?
- Does it reach a server at home, over Tailscale's HTTPS and over plain HTTP in Chrome?
- How much memory does it need after an hour?

**Non-Goals:** code to keep. The exception is reading ReplayGain values from the server, which the real version needs as well.

## Decisions

```text
+------------------------ page ------------------------+
|  xterm.js  -- keys, mouse, size -->  idelia (Go)     |
|            <-- text and colours ---                  |
|                                         |            |
|  browser audio  <-- load, pause, seek --+            |
+-----------------------------------------|------------+
                                          v
                                   the user's server
```

- **Bubble Tea v1 with patches, not v2.** v2 supports browsers since 30 November 2026, but moving to it touches about 30 source files. That is only worth it if the trial goes well. The patched copies are on the trial's branch. (Since the move to v2 in `bubbletea-v2`, the trial uses v2 without a patch; only the clipboard library is still a patched copy.)
- **xterm.js, not booba.** booba connects Bubble Tea to a browser already, but is small and young. The code between xterm.js and idelia is short: a pipe for keys and mouse, a writer for the screen, and a message for the size. xterm.js is served with the page.
- **A stand-in for mpv.** In browser builds, the player's connection to mpv leads to code that understands the same few commands and answers with the same events. The queue and its rules stay as they are. The planned `Engine` interface is cleaner, but belongs to the real version; the trial shows what it needs.
- **Two ways to change tracks,** chosen with a parameter in the page's address:
  - *Elements:* two `<audio>` elements take turns, as in Feishin. Simple, but not exact.
  - *Decoded:* the first track starts at once in an `<audio>` element. The next ones are fetched and decoded as a whole beforehand, and start at an exact time. This takes about 85 MB for 4 minutes of stereo, so at most the current and the next track are kept, and tracks over 10 minutes stay with the element.
  - Decoding while loading would need less memory, but FLAC support for that differs between browsers.
- **ReplayGain is a volume of its own** between the track and the user's volume. Go decides between track and album as now, and calculates `min(10^((gain + boost) / 20), 1 / peak)`. The values come from the server's `replayGain`.
- **Plain HTTP at home:** Chrome and Edge allow it if a request says that it is for the local network, and the user agrees. Go's client can't say that, so a transport of our own calls `fetch`. An `<audio>` element can't say it either: for names such as `nas`, the first track is fetched as a whole too.
- **Which browser does what is decided before connecting,** because a blocked request looks like a server that is off.
- **The login is in `sessionStorage`,** so it ends with the tab. The page has a content security policy that allows no scripts from elsewhere.
- **The trial is on GitHub Pages, at idelia.cra.st.** An address of its own keeps other pages from reading the login. The docs of `main` are in `/docs`. Pages can't send headers of our own, so the page has its content security policy in itself.
- **Covers are real pictures, laid over the terminal.** idelia leaves room with spaces in a colour that is the picture's number, much as in the kitty protocol. The page finds them and puts the server's own file there as an `<img>`, with a hole where a menu is in front. The picture add-on for xterm.js isn't needed.

## Risks / Trade-offs

- **Keys that the browser keeps,** such as Ctrl-W → list which ones idelia uses, and note them in the result.
- **Go in a browser has one thread,** so loading a large library may make the screen stutter → try it with the user's real library.
- **Sound needs a key or click first** → signing in is one; after a reload, playing starts only with Space.
- **Timers are slowed down in tabs in the background** → try both ways of changing tracks with the tab hidden.
- **A login proxy in front of the server** can refuse calls from other sites → named in the error message.
- **Plain HTTP in Chrome is only read about, not tried** → one of the first tasks. If it fails, HTTPS remains.
- **Throwaway code that stays** → the last task ends with the result and a decision, and the branch isn't merged.
