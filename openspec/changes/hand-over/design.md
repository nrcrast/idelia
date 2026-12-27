# Design

## Decisions

- **A command and JSON on its input.** The user decides where it goes: a script, or another computer by SSH. idelia needs no knowledge of either. The command is a list of words, and no shell is involved.
- **One way.** idelia gets no answer. What has arrived shows in the libraries, which it reads anyway.
- **Everything each time.** A message has the whole state, so a lost or repeated one does no harm. It is sent when it differs from the last one that succeeded.
- **What is owned is left out just before handing over,** not only when the list is made: the user may have added the album since, or own the track on a compilation, which the choice by album artists doesn't see. The other program then needs no access to the library.
- **One sender.** With a [hub](../hub/proposal.md) only the hub runs the command, so that two computers don't hand over different lists. Without one, idelia does it.
- **Apart is a property of the library, not of tracks.** That keeps the rule simple: what is mixed or counted as owned leaves such libraries out, in one place.
- **Server libraries by name,** as the user sees them there. Without a name all of them are read, as today.

```yaml
libraries:
  - name: Navidrome
    folder: Main      # a library on the server
  - name: To try
    folder: New
    apart: true
suggestions:
  hand_over: [my-script, --week]
```

```json
{
  "version": 1,
  "week": "2026-12-21",
  "tracks": [{"artist": "…", "title": "…", "album": "…", "year": 1996, "seconds": 262, "recording": "MusicBrainz ID"}],
  "wishes": [{"artist": "…", "album": "…", "date": "2027-01-22"}],
  "hidden": ["artist"],
  "owned": [{"artist": "…", "title": "…", "album": "…"}]
}
```

`hidden` has the artists the user isn't interested in, in lower case without accents and punctuation. Those they know already aren't in it. `owned` has tracks that are in a library kept apart and in another one as well.

## Risks

- **Other apps mix the libraries** in their own way; idelia can't change that.
- **A server without libraries** ignores the limit. idelia therefore checks the name first, and marks the library as unreachable if it doesn't exist.
