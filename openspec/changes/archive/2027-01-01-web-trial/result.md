# Result

**Go on.** It did: the changes `bubbletea-v2`, `web-player` and `browser-codes` made the trial into the web player,
which is on `main`, at idelia.cra.st and in the idelia server.

## Answers to the questions in the design

| Question | Answer |
| --- | --- |
| Does it feel good to use? | The user went on with it. They didn't name any keys that get in the way. Of the keys with Ctrl, idelia itself only binds Ctrl-C. |
| Can a track change without a gap? | Yes, decoded beforehand. Chrome: the first change is off by less than 1 ms, later ones are exact. Firefox: the first can have a short gap (23 ms with MP3), later ones are exact. |
| And with two `<audio>` elements? | No: about 16 ms of silence in Chrome, 50 to 73 ms in Firefox. So decoding beforehand is the default. |
| Does ReplayGain sound right? | The levels are within 0.1 dB of mpv's for every setting that was compared. |
| Does it reach a server at home? | Over Tailscale's HTTPS, yes, with the user's NAS. Over plain HTTP from a page with HTTPS, Chrome can once the user allows it. Firefox blocks it, and idelia says so. |
| How much memory does it need after an hour? | Not measured. |

## What the `Engine` interface needs

Nothing, as there is none. The player speaks mpv's commands to a `link`: to mpv, or to `standIn` in a browser. That was
enough, and the rules of the queue are the same code for both.

## Never tried

The user closed the trial without these:

- an hour of playing, and the memory it needs
- Microsoft Edge
- refusing Chrome's permission by hand; only the text for it has a test
- a list of the keys that browsers keep for themselves
