# Design

## Decisions

**Fetchers ask; the server never calls.** It needs no address of theirs, and they may be off.

**A key of its own kind.** Code and program both have to say that it is a fetcher, so that none gets a device's
access by mistake. Fetchers are kept apart in the file, as an older server would take them for devices. A fetcher's key doesn't
open `/api/sync`, `/api/devices`, `/api/setup` or `/rest/`, and a device's key doesn't open the fetchers' calls.

**Complete lists both ways,** as with `hand_over`. What isn't in a report has no state, so nothing has to be taken
back, and a lost request does no harm. Each fetcher replaces only its own report. When its access is withdrawn,
its report goes.

**The words of the things name them.** A report repeats artist and title of a track, or artist and album of a
wish. They are compared as elsewhere in idelia, without case, accents and punctuation. Extra IDs would change the
message that `hand_over` commands get.

**Waiting for news.** The answer has a `tag`. With `?after=TAG` the server answers when it has something else, or
after some 45 seconds with 204. That is below the server's own limit and that of usual proxies.

**Five states:** `waiting`, `searching`, `downloading`, `fetched`, `not-found`, each with an optional reason. If
several fetchers report the same thing, the one that is furthest counts.

**"fetched" isn't "owned".** Wishes still leave the list when the album is in the library. What is in the
library already shows no state.

**What is wanted is worked out only if somebody asks:** reading the libraries after each change is work, so it is
only done with a fetcher paired or a command set.

## Risks

- **A fetcher sends rubbish or very much** → limits on size and number, no control characters, unknown states refused,
  and devices only get what is about the lists.
- **Old states** → a report has no end date; docs ask fetchers to report after each round, and withdrawing one clears it.
